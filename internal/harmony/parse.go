package harmony

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// extractResult returns the text content of a WCF operation's <*Result> element from a SOAP
// response envelope. WCF wraps a scalar return value in an element named <OpNameResult>; this
// scans for the first element whose local name ends in "Result" and returns its char data,
// ignoring namespace prefixes (so it is robust to the response's xmlns details). It is the
// parse primitive for the scalar-returning ops (IsRemoteSyncRequired, IsUserConfigChanged,
// GetSyncStatus). Returns an error if no such element is present.
func extractResult(body []byte) (string, error) {
	dec := xml.NewDecoder(strings.NewReader(string(body)))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok || !strings.HasSuffix(start.Name.Local, "Result") {
			continue
		}
		var text string
		if err := dec.DecodeElement(&text, &start); err != nil {
			return "", fmt.Errorf("decode %s: %w", start.Name.Local, err)
		}
		return strings.TrimSpace(text), nil
	}
	return "", fmt.Errorf("harmony: no <*Result> element in response (fault or unexpected shape)")
}
