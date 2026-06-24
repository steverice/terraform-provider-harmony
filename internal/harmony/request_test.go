package harmony

import (
	"encoding/xml"
	"strings"
	"testing"
)

// The RemoteId-wrapped scalar ops (IsRemoteSyncRequired, IsUserConfigChanged, GetSyncStatus,
// StartCompile, ...) wrap a <remoteId> parameter whose <Value> member carries the hub's remote id
// (RemoteId is an AbstractId in Common.Contracts.Data, wired like accountId). Tested semantically
// (parse the output back), not by exact bytes, so it is robust to the XML prefix encoding assigns.

func TestBuildRemoteIDRequest(t *testing.T) {
	out, err := buildRemoteIDRequest("IsRemoteSyncRequired", "AB12-CD34")
	if err != nil {
		t.Fatalf("buildRemoteIDRequest: %v", err)
	}
	var parsed struct {
		XMLName xml.Name
		Value   string `xml:"remoteId>Value"`
	}
	if err := xml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not well-formed XML: %v\n%s", err, out)
	}
	if parsed.XMLName.Local != "IsRemoteSyncRequired" || parsed.XMLName.Space != TempuriNS {
		t.Errorf("operation element = {%s}%s, want {%s}IsRemoteSyncRequired", parsed.XMLName.Space, parsed.XMLName.Local, TempuriNS)
	}
	if parsed.Value != "AB12-CD34" {
		t.Errorf("remoteId>Value = %q, want AB12-CD34", parsed.Value)
	}
}

func TestBuildSetRemoteSyncRequest(t *testing.T) {
	out, err := buildSetRemoteSyncRequest("REMOTE-9", true)
	if err != nil {
		t.Fatalf("buildSetRemoteSyncRequest: %v", err)
	}
	var parsed struct {
		XMLName  xml.Name
		Value    string `xml:"remoteId>Value"`
		Required bool   `xml:"isRemoteSyncRequired"`
	}
	if err := xml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not well-formed XML: %v\n%s", err, out)
	}
	if parsed.XMLName.Local != "SetRemoteSyncRequired" || parsed.XMLName.Space != TempuriNS {
		t.Errorf("operation element = {%s}%s, want {%s}SetRemoteSyncRequired", parsed.XMLName.Space, parsed.XMLName.Local, TempuriNS)
	}
	if parsed.Value != "REMOTE-9" {
		t.Errorf("remoteId>Value = %q, want REMOTE-9", parsed.Value)
	}
	if !parsed.Required {
		t.Errorf("isRemoteSyncRequired = false, want true")
	}
}

// TestBuildRegisterSuccessfulSyncRequest: accountId + remoteId are plain string params.
func TestBuildRegisterSuccessfulSyncRequest(t *testing.T) {
	out := buildRegisterSuccessfulSyncRequest("9850325", "10862593")
	var parsed struct {
		XMLName   xml.Name
		AccountID string `xml:"accountId"`
		RemoteID  string `xml:"remoteId"`
	}
	if err := xml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not well-formed XML: %v\n%s", err, out)
	}
	if parsed.XMLName.Local != "RegisterSuccessfulSync" || parsed.XMLName.Space != TempuriNS {
		t.Errorf("operation element = {%s}%s", parsed.XMLName.Space, parsed.XMLName.Local)
	}
	if parsed.AccountID != "9850325" || parsed.RemoteID != "10862593" {
		t.Errorf("accountId/remoteId = %q/%q, want 9850325/10862593", parsed.AccountID, parsed.RemoteID)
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
	var parsed struct {
		Value string `xml:"remoteId>Value"`
	}
	if err := xml.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("escaped output is not well-formed XML: %v", err)
	}
	if parsed.Value != "a&b<c" {
		t.Errorf("round-tripped id = %q, want a&b<c", parsed.Value)
	}
}
