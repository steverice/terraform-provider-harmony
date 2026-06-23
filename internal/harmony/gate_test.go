package harmony

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The gate is two-level: AllowLive enables the non-destructive read ops (and auth); AllowWrites
// is additionally required for the mutating ops. This lets a read-only validation pass run live
// without granting write authority — defense in depth matching the reads' non-destructiveness.

func TestWritesGatedWithoutAllowWrites(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, AllowWrites: false, RemoteID: "R"})

	if err := c.SaveActivities(nil); err != ErrWritesGated {
		t.Errorf("SaveActivities: got %v, want ErrWritesGated", err)
	}
	if err := c.SaveButtonMaps(nil); err != ErrWritesGated {
		t.Errorf("SaveButtonMaps: got %v, want ErrWritesGated", err)
	}
	if err := c.StartCompileAndSync(); err != ErrWritesGated {
		t.Errorf("StartCompileAndSync: got %v, want ErrWritesGated", err)
	}
	if hit {
		t.Errorf("a write op contacted the server despite AllowWrites=false")
	}
}

// A write attempted while fully gated (not even live) reports the live gate, not the write gate.
func TestWritesReportLiveGateFirst(t *testing.T) {
	c := NewClient(Config{AllowLive: false, AllowWrites: false})
	if err := c.SaveButtonMaps(nil); err != ErrLiveGated {
		t.Errorf("SaveButtonMaps with AllowLive=false: got %v, want ErrLiveGated", err)
	}
}

func TestReadsAllowedWithoutAllowWrites(t *testing.T) {
	resp := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<GetActivitiesResponse xmlns="http://tempuri.org/"><GetActivitiesResult/></GetActivitiesResponse>` +
		`</s:Body></s:Envelope>`
	srv, _, _ := serveSOAP(t, resp)

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, AllowWrites: false})
	if _, err := c.GetActivities(); err != nil {
		t.Errorf("GetActivities should succeed with AllowLive only (no AllowWrites): %v", err)
	}
}
