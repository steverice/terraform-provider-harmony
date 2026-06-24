package harmony

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// soapResultResponse writes a minimal WCF response envelope carrying <opResult>value.
func soapResultResponse(w io.Writer, op, value string) {
	io.WriteString(w, fmt.Sprintf(
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>`+
			`<%sResponse xmlns="http://tempuri.org/"><%sResult>%s</%sResult></%sResponse>`+
			`</s:Body></s:Envelope>`, op, op, value, op, op))
}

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

// TestStartCompileAndSync drives the whole compile+push sequence against a local httptest
// router (AllowLive but pointed at 127.0.0.1 — no live service contact). It asserts the
// ordered set of operations and that GetSyncStatus is polled until it reports complete.
func TestStartCompileAndSync(t *testing.T) {
	var actions []string
	syncReqCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := strings.Trim(r.Header.Get("SOAPAction"), `"`)
		actions = append(actions, action)
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		switch action {
		case ActionIsUserConfigChanged:
			soapResultResponse(w, "IsUserConfigChanged", "true")
		case ActionStartCompileLocale:
			soapResultResponse(w, "StartCompileWithLocale", "ok")
		case ActionIsRemoteSyncRequired:
			// guard + first poll see "required"; the hub then pulls -> false (sync complete).
			syncReqCalls++
			v := "false"
			if syncReqCalls <= 2 {
				v = "true"
			}
			soapResultResponse(w, "IsRemoteSyncRequired", v)
		case ActionSetRemoteSyncRequired:
			soapResultResponse(w, "SetRemoteSyncRequired", "true")
		case ActionGetMyHousehold:
			io.WriteString(w, sampleHouseholdXML) // registerSuccessfulSync needs the accountId
		case ActionRegisterSuccessSync:
			soapResultResponse(w, "RegisterSuccessfulSync", "true")
		default:
			t.Errorf("unexpected SOAPAction %q", action)
		}
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, AllowWrites: true, RemoteID: "222", SyncPollInterval: time.Millisecond})
	if err := c.StartCompileAndSync(); err != nil {
		t.Fatalf("StartCompileAndSync: %v", err)
	}

	want := []string{
		ActionIsUserConfigChanged, ActionStartCompileLocale, ActionIsRemoteSyncRequired,
		ActionSetRemoteSyncRequired, ActionIsRemoteSyncRequired, ActionIsRemoteSyncRequired,
		ActionGetMyHousehold, ActionRegisterSuccessSync,
	}
	if strings.Join(actions, "\n") != strings.Join(want, "\n") {
		t.Errorf("call sequence mismatch:\n got: %v\nwant: %v", actions, want)
	}
	if syncReqCalls != 3 {
		t.Errorf("IsRemoteSyncRequired called %d times, want 3 (guard + poll until false)", syncReqCalls)
	}
}

// TestStartCompileAndSyncCleanNoOps verifies the guard: a clean config (nothing changed,
// no sync required) issues no compile/push writes.
func TestStartCompileAndSyncCleanNoOps(t *testing.T) {
	var actions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := strings.Trim(r.Header.Get("SOAPAction"), `"`)
		actions = append(actions, action)
		switch action {
		case ActionIsUserConfigChanged:
			soapResultResponse(w, "IsUserConfigChanged", "false")
		case ActionIsRemoteSyncRequired:
			soapResultResponse(w, "IsRemoteSyncRequired", "false")
		default:
			t.Errorf("clean config should not call %q", action)
		}
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, AllowWrites: true, RemoteID: "222", SyncPollInterval: time.Millisecond})
	if err := c.StartCompileAndSync(); err != nil {
		t.Fatalf("StartCompileAndSync: %v", err)
	}
	want := []string{ActionIsUserConfigChanged, ActionIsRemoteSyncRequired}
	if strings.Join(actions, "\n") != strings.Join(want, "\n") {
		t.Errorf("clean-config sequence = %v, want %v", actions, want)
	}
}
