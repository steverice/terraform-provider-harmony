package harmony

import (
	"encoding/xml"
	"strings"
	"testing"
)

// buildRemoteIDRequest builds the SOAP body for the RemoteId-wrapped scalar operations
// (IsRemoteSyncRequired, IsUserConfigChanged, GetSyncStatus, StartCompile, ...): an
// operation element in the tempuri.org namespace wrapping a <remoteId> parameter whose
// <Id> member carries the hub's remote id. Tested semantically (parse the output back),
// not by exact bytes, so it is robust to the XML prefix encoding/xml happens to assign.

func TestBuildRemoteIDRequest(t *testing.T) {
	out, err := buildRemoteIDRequest("IsRemoteSyncRequired", "AB12-CD34")
	if err != nil {
		t.Fatalf("buildRemoteIDRequest: %v", err)
	}

	var parsed struct {
		XMLName xml.Name
		ID      string `xml:"remoteId>Id"`
	}
	if err := xml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not well-formed XML: %v\n%s", err, out)
	}

	if parsed.XMLName.Local != "IsRemoteSyncRequired" {
		t.Errorf("operation element = %q, want IsRemoteSyncRequired", parsed.XMLName.Local)
	}
	if parsed.XMLName.Space != TempuriNS {
		t.Errorf("operation namespace = %q, want %q", parsed.XMLName.Space, TempuriNS)
	}
	if parsed.ID != "AB12-CD34" {
		t.Errorf("remoteId>Id = %q, want AB12-CD34", parsed.ID)
	}
}

func TestBuildSetRemoteSyncRequest(t *testing.T) {
	out, err := buildSetRemoteSyncRequest("REMOTE-9", true)
	if err != nil {
		t.Fatalf("buildSetRemoteSyncRequest: %v", err)
	}

	var parsed struct {
		XMLName  xml.Name
		ID       string `xml:"remoteId>Id"`
		Required bool   `xml:"syncRequired"`
	}
	if err := xml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not well-formed XML: %v\n%s", err, out)
	}
	if parsed.XMLName.Local != "SetRemoteSyncRequired" || parsed.XMLName.Space != TempuriNS {
		t.Errorf("operation element = {%s}%s, want {%s}SetRemoteSyncRequired", parsed.XMLName.Space, parsed.XMLName.Local, TempuriNS)
	}
	if parsed.ID != "REMOTE-9" {
		t.Errorf("remoteId>Id = %q, want REMOTE-9", parsed.ID)
	}
	if !parsed.Required {
		t.Errorf("syncRequired = false, want true")
	}
}

func TestBuildRemoteIDRequestEscapes(t *testing.T) {
	out, err := buildRemoteIDRequest("StartCompile", "a&b<c")
	if err != nil {
		t.Fatalf("buildRemoteIDRequest: %v", err)
	}
	if strings.Contains(out, "a&b<c") {
		t.Errorf("id was not XML-escaped in output:\n%s", out)
	}
	// And it must round-trip back to the original value.
	var parsed struct {
		ID string `xml:"remoteId>Id"`
	}
	if err := xml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("escaped output is not well-formed XML: %v", err)
	}
	if parsed.ID != "a&b<c" {
		t.Errorf("round-tripped id = %q, want a&b<c", parsed.ID)
	}
}
