package harmony

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// These tests drive the full client method against a local httptest server. AllowLive is
// true, but the client is pointed at 127.0.0.1 via Config.BaseURL — it never contacts the
// live svcs.myharmony.com, so the live-call pause is respected. They verify the wiring
// (endpoint path, SOAPAction, request body) and response interpretation end to end.

func TestIsRemoteSyncRequiredTrue(t *testing.T) {
	var gotPath, gotAction, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAction = r.Header.Get("SOAPAction")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>`+
			`<IsRemoteSyncRequiredResponse xmlns="http://tempuri.org/">`+
			`<IsRemoteSyncRequiredResult>true</IsRemoteSyncRequiredResult>`+
			`</IsRemoteSyncRequiredResponse></s:Body></s:Envelope>`)
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, RemoteID: "REMOTE-1"})
	got, err := c.IsRemoteSyncRequired()
	if err != nil {
		t.Fatalf("IsRemoteSyncRequired: %v", err)
	}
	if !got {
		t.Errorf("IsRemoteSyncRequired = false, want true")
	}
	if gotPath != EndpointCompileManager {
		t.Errorf("request path = %q, want %q", gotPath, EndpointCompileManager)
	}
	if want := `"` + ActionIsRemoteSyncRequired + `"`; gotAction != want {
		t.Errorf("SOAPAction = %q, want %q", gotAction, want)
	}
	if !strings.Contains(gotBody, "REMOTE-1") {
		t.Errorf("request body missing remote id:\n%s", gotBody)
	}
	if !strings.Contains(gotBody, "IsRemoteSyncRequired") {
		t.Errorf("request body missing operation element:\n%s", gotBody)
	}
}

func TestIsRemoteSyncRequiredFalse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>`+
			`<IsRemoteSyncRequiredResponse xmlns="http://tempuri.org/">`+
			`<IsRemoteSyncRequiredResult>false</IsRemoteSyncRequiredResult>`+
			`</IsRemoteSyncRequiredResponse></s:Body></s:Envelope>`)
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, RemoteID: "REMOTE-1"})
	got, err := c.IsRemoteSyncRequired()
	if err != nil {
		t.Fatalf("IsRemoteSyncRequired: %v", err)
	}
	if got {
		t.Errorf("IsRemoteSyncRequired = true, want false")
	}
}
