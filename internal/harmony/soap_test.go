package harmony

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSoapEnvelope(t *testing.T) {
	got := soapEnvelope(`<Ping xmlns="http://tempuri.org/"/>`)
	want := `<?xml version="1.0" encoding="utf-8"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<Ping xmlns="http://tempuri.org/"/>` +
		`</s:Body></s:Envelope>`
	if got != want {
		t.Errorf("envelope mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestSoapFault(t *testing.T) {
	body := []byte(`<s:Envelope><s:Body><s:Fault>` +
		`<faultstring xml:lang="en-US">Access is denied.</faultstring>` +
		`</s:Fault></s:Body></s:Envelope>`)
	if got := soapFault(body); got != "Access is denied." {
		t.Errorf("soapFault = %q, want %q", got, "Access is denied.")
	}
}

// TestSoapCallDetectsInBodyFault: WCF can return a SOAP Fault with HTTP 200. soapCall must
// surface that as an error (with the faultstring) rather than passing the fault body through as
// success — otherwise the typed parsers silently see zero results. (Found live: GetActivities
// returned <s:Fault><faultstring>1000</faultstring></s:Fault> at HTTP 200 and parsed to empty.)
func TestSoapCallDetectsInBodyFault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>`+
			`<s:Fault><faultcode>s:Client</faultcode><faultstring xml:lang="en-US">1000</faultstring></s:Fault>`+
			`</s:Body></s:Envelope>`)
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true})
	if _, err := c.soapCall(EndpointActivityManager, ActionGetActivities, "<x/>"); err == nil {
		t.Fatal("soapCall returned nil error for an in-body SOAP fault (HTTP 200)")
	} else if !strings.Contains(err.Error(), "1000") {
		t.Errorf("error should include the faultstring; got: %v", err)
	}
}

// TestGatedCallsRefuse verifies the safety gate: with AllowLive=false (the default), no
// networked method may proceed. This is the guard that keeps plan/apply off a precious hub.
func TestGatedCallsRefuse(t *testing.T) {
	c := NewClient(Config{AllowLive: false})

	if err := c.Login(); err != ErrLiveGated {
		t.Errorf("Login(): got %v, want ErrLiveGated", err)
	}
	if _, err := c.soapCall(EndpointRemoteManager, ActionGetSyncStatus, "<x/>"); err != ErrLiveGated {
		t.Errorf("soapCall(): got %v, want ErrLiveGated", err)
	}
	if _, err := c.GetButtonMaps("123"); err != ErrLiveGated {
		t.Errorf("GetButtonMaps(): got %v, want ErrLiveGated", err)
	}
}
