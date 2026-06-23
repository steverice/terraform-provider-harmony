package harmony

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLiveReadValidation runs the three NON-DESTRUCTIVE read ops against the real MyHarmony
// cloud to validate auth + the flagged byte-level guesses (element names, namespaces, param
// sets) against ground truth. It is the safe first live step (design spec §8 step 3).
//
// It is SKIPPED unless HARMONY_ALLOW_LIVE=1, so a normal `go test` (and the pre-commit hook)
// never contacts the live service. It makes reads only — AllowWrites stays false, so the
// write gate would refuse any mutating op even if one were reached. Invoke explicitly,
// reading creds back via the home-IT `op` wrapper (read-only service account, non-interactive;
// `op item get … --fields label=… --reveal`, NOT `op read op://…` which breaks on the parens):
//
//	V="Home Infrastructure"; I="MyHarmony (home-harmony)"
//	export HARMONY_EMAIL="$(op item get "$I" --vault "$V" --fields label=username --reveal)"
//	export HARMONY_PASSWORD="$(op item get "$I" --vault "$V" --fields label=password --reveal)"
//	HARMONY_ALLOW_LIVE=1 go test ./internal/harmony/ -run TestLiveReadValidation -v
//
// Optionally set HARMONY_REMOTE_ID and HARMONY_ACTIVITY_ID (else the first activity is used).
func TestLiveReadValidation(t *testing.T) {
	if os.Getenv("HARMONY_ALLOW_LIVE") != "1" {
		t.Skip("set HARMONY_ALLOW_LIVE=1 (+ HARMONY_EMAIL/HARMONY_PASSWORD) to run the live read validation")
	}
	email, pw := os.Getenv("HARMONY_EMAIL"), os.Getenv("HARMONY_PASSWORD")
	if email == "" || pw == "" {
		t.Fatal("HARMONY_EMAIL and HARMONY_PASSWORD are required for the live read validation")
	}

	c := NewClient(Config{
		Email:     email,
		Password:  pw,
		RemoteID:  os.Getenv("HARMONY_REMOTE_ID"),
		AllowLive: true, // reads only — AllowWrites deliberately left false
	})

	t.Log("== Login (martiniweb LIP -> Security.svc cookie sign-in) ==")
	if err := c.Login(); err != nil {
		t.Fatalf("Login failed (auth flow / credentials): %v", err)
	}
	t.Log("login OK — session cookies acquired")

	t.Log("== GetHousehold (bootstrap) ==")
	h, err := c.GetHousehold()
	if err != nil {
		t.Fatalf("GetHousehold: %v", err)
	}
	t.Logf("account=%s remote=%s skin=%s surface=%s | %d activities, %d devices",
		h.AccountID, h.RemoteID, h.SkinID, h.SurfaceID, len(h.ActivityIDs), len(h.DeviceIDs))

	t.Log("== GetActivities (typed) ==")
	acts, err := c.GetActivities()
	if err != nil {
		t.Errorf("GetActivities: %v", err)
	}
	t.Logf("parsed %d activities", len(acts))
	for _, a := range acts {
		t.Logf("  [order %d] %q (id=%s, %d roles)", a.Order, a.Name, a.ID, len(a.Roles))
	}

	t.Log("== GetMyDevices (typed) ==")
	devs, err := c.GetMyDevices()
	if err != nil {
		t.Errorf("GetMyDevices: %v", err)
	}
	t.Logf("parsed %d devices", len(devs))
	for _, d := range devs {
		t.Logf("  %q %q (id=%s)", d.Manufacturer, d.Model, d.ID)
	}

	t.Log("== GetButtonMaps (typed) ==")
	maps, err := c.GetButtonMaps()
	if err != nil {
		t.Errorf("GetButtonMaps: %v", err)
	}
	t.Logf("parsed %d button maps", len(maps))
	for _, m := range maps {
		t.Logf("  map id=%s device=%s buttons=%d", m.ID, m.DeviceID, len(m.Buttons))
		for j, b := range m.Buttons {
			if j >= 2 {
				break
			}
			t.Logf("    button group=%s key=%s -> %s device=%s cmd=%s", b.Group, b.Name, b.Action.Type, b.Action.DeviceID, b.Action.Command)
		}
	}

	// HARMONY_DUMP_RAW=1 dumps the raw account-scoped response bodies (in-package, via soapCall)
	// so the real element names / namespaces can be read off ground truth and the parsers built.
	// Off by default — the bodies contain the account's own config.
	if os.Getenv("HARMONY_DUMP_RAW") == "1" {
		rawDir := os.Getenv("HARMONY_RAW_DIR") // if set, full raw bodies are written here (local only)
		dump := func(label, endpoint, action, body string) {
			raw, err := c.soapCall(endpoint, action, body)
			if err != nil {
				t.Logf("RAW %s: soapCall error: %v", label, err)
				return
			}
			if rawDir != "" {
				_ = os.WriteFile(filepath.Join(rawDir, label+".xml"), raw, 0o600)
			}
			s := string(raw)
			if len(s) > 6000 {
				s = s[:6000] + "\n…(truncated)"
			}
			t.Logf("RAW %s (%d bytes):\n%s", label, len(raw), s)
		}
		sga, _ := buildSimpleGetActivitiesRequest(h.AccountID)
		dump("SimpleGetActivities", EndpointUserAccountDirector, ActionSimpleGetActivities, sga)
		gd, _ := buildGetDevicesRequest(h.DeviceIDs)
		dump("GetDevices", EndpointDeviceManager, ActionGetDevices, gd)
		gbm, _ := buildGetButtonMapsRequest(h.DeviceIDs, h.SkinID, h.AccountID, h.SurfaceID)
		dump("GetButtonMaps", EndpointButtonMapping, ActionGetButtonMaps, gbm)
	}
}
