package harmony

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

// soapCall POSTs a SOAP 1.1 envelope to endpoint with the given SOAPAction and returns the
// raw response body. Session cookies established by Login ride via c.http's jar. Gated:
// refuses unless AllowLive, so no live call can happen without explicit opt-in + a backup.
//
// NOTE: WCF DataContract serialization is namespace- and order-sensitive (congruity needed a
// suds fixup plugin). The bodyXML for complex Save* ops must be exact; validate against the
// live service at PoC time.
func (c *Client) soapCall(endpoint, action, bodyXML string) ([]byte, error) {
	if !c.cfg.AllowLive {
		return nil, ErrLiveGated
	}
	if err := c.ensureLogin(); err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	env := soapEnvelope(bodyXML)
	req, err := http.NewRequest(http.MethodPost, c.url(endpoint), strings.NewReader(env))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("SOAPAction", `"`+action+`"`)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("soap %s: %w", action, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return body, fmt.Errorf("soap %s: HTTP %d: %s", action, resp.StatusCode, soapFault(body))
	}
	// WCF returns some faults with HTTP 200, so status alone isn't enough — detect a Fault
	// element in the body and surface it, else the typed parsers silently see zero results.
	if isSOAPFault(body) {
		return body, fmt.Errorf("soap %s: fault: %s", action, soapFault(body))
	}
	return body, nil
}

// isSOAPFault reports whether the response body carries a SOAP Fault element.
func isSOAPFault(body []byte) bool {
	return strings.Contains(string(body), "Fault>")
}

// soapEnvelope wraps a body fragment in a SOAP 1.1 envelope.
func soapEnvelope(bodyXML string) string {
	return `<?xml version="1.0" encoding="utf-8"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		bodyXML +
		`</s:Body></s:Envelope>`
}

// soapFault extracts a SOAP faultstring if present, else a truncated body (best-effort).
func soapFault(body []byte) string {
	s := string(body)
	if i := strings.Index(s, "<faultstring"); i >= 0 {
		rest := s[i:]
		if j := strings.Index(rest, ">"); j >= 0 {
			rest = rest[j+1:]
			if k := strings.Index(rest, "</faultstring>"); k >= 0 {
				return strings.TrimSpace(rest[:k])
			}
		}
	}
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}
