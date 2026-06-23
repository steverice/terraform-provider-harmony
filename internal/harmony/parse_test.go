package harmony

import "testing"

// extractResult pulls the text content of a WCF operation's <*Result> element out of a
// SOAP response envelope, regardless of namespace prefixes. It is the parse primitive for
// the scalar-returning ops (IsRemoteSyncRequired, IsUserConfigChanged, GetSyncStatus).

func TestExtractResultBool(t *testing.T) {
	body := []byte(`<?xml version="1.0"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<IsRemoteSyncRequiredResponse xmlns="http://tempuri.org/">` +
		`<IsRemoteSyncRequiredResult>true</IsRemoteSyncRequiredResult>` +
		`</IsRemoteSyncRequiredResponse>` +
		`</s:Body></s:Envelope>`)

	got, err := extractResult(body)
	if err != nil {
		t.Fatalf("extractResult: unexpected error: %v", err)
	}
	if got != "true" {
		t.Errorf("extractResult = %q, want %q", got, "true")
	}
}

func TestExtractResultMissing(t *testing.T) {
	body := []byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<SomethingElse xmlns="http://tempuri.org/"><Nope>x</Nope></SomethingElse>` +
		`</s:Body></s:Envelope>`)

	if _, err := extractResult(body); err == nil {
		t.Errorf("extractResult: expected error for missing *Result element, got nil")
	}
}
