package harmony

import (
	"fmt"
	"os"
	"testing"
)

// deviceButtons / buttonCmd summarize a device's bindings, matched by the stable DeviceId
// (ButtonMapIdentifier goes nil once a device map is saved as a user override).
func deviceButtons(maps []ButtonMap, deviceID string) string {
	for _, m := range maps {
		if m.DeviceID != deviceID {
			continue
		}
		s := ""
		for _, b := range m.Buttons {
			s += fmt.Sprintf("%s/%s->%s:%s;", b.Group, b.Name, b.Action.DeviceID, b.Action.Command)
		}
		return s
	}
	return ""
}

func buttonCmd(maps []ButtonMap, deviceID, name string) string {
	for _, m := range maps {
		if m.DeviceID != deviceID {
			continue
		}
		for _, b := range m.Buttons {
			if b.Name == name {
				return b.Action.Command
			}
		}
	}
	return ""
}

// TestLiveWritePoC runs the full write PoC against a PLAYGROUND hub (set HARMONY_REMOTE_ID to the
// playground remote id). Skipped unless HARMONY_ALLOW_WRITES=1. It (1) reposts the target device's
// button map unchanged (no-op) and confirms the bindings are unchanged, then (2) flips one button's
// command, re-reads to confirm it PERSISTED, and reverts. The write op is SaveButtonMaps with the
// surface ids filled. NEVER point this at a hub you care about — it mutates the config.
func TestLiveWritePoC(t *testing.T) {
	if os.Getenv("HARMONY_ALLOW_WRITES") != "1" {
		t.Skip("set HARMONY_ALLOW_WRITES=1 (+ HARMONY_ALLOW_LIVE, creds, HARMONY_REMOTE_ID=playground) to run the write PoC")
	}
	email, pw := os.Getenv("HARMONY_EMAIL"), os.Getenv("HARMONY_PASSWORD")
	if email == "" || pw == "" {
		t.Fatal("HARMONY_EMAIL/HARMONY_PASSWORD required")
	}
	deviceID := os.Getenv("HARMONY_POC_DEVICE")
	if deviceID == "" {
		deviceID = "46091044" // DirecTV on the parents' playground hub
	}

	c := NewClient(Config{Email: email, Password: pw, RemoteID: os.Getenv("HARMONY_REMOTE_ID"), AllowLive: true, AllowWrites: true})
	if err := c.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}
	hh, err := c.household()
	if err != nil {
		t.Fatalf("household: %v", err)
	}
	surface := hh.SurfaceID

	read := func() []ButtonMap {
		raw, err := c.getButtonMapsRaw()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		m, _ := parseButtonMaps(raw)
		return m
	}
	// save reposts the device's map (optionally edited) via SaveButtonMaps, surface ids filled.
	save := func(editCmd, command string) {
		raw, err := c.getButtonMapsRaw()
		if err != nil {
			t.Fatalf("read for save: %v", err)
		}
		inner, itype, err := extractButtonMap(raw, deviceID)
		if err != nil {
			t.Fatalf("extract device %s: %v", deviceID, err)
		}
		if editCmd != "" {
			if inner, err = editCommandInMap(inner, editCmd, command); err != nil {
				t.Fatalf("edit %s=%s: %v", editCmd, command, err)
			}
		}
		if _, err := c.soapCall(EndpointButtonMapping, ActionSaveButtonMaps, buildSaveButtonMapsRequest(setSurfaceIDs(inner, surface), itype)); err != nil {
			t.Fatalf("SaveButtonMaps: %v", err)
		}
	}

	before := deviceButtons(read(), deviceID)
	t.Logf("BEFORE device %s: %s", deviceID, before)

	// STEP 1 — no-op write, verify bindings unchanged.
	save("", "")
	if got := deviceButtons(read(), deviceID); got != before {
		t.Fatalf("no-op write CHANGED bindings!\nbefore: %s\nafter:  %s", before, got)
	}
	t.Logf("STEP 1 OK: no-op SaveButtonMaps left device %s bindings unchanged", deviceID)

	// STEP 2 — flip a button command, verify it persisted, revert.
	const btn = "Blue"
	orig := buttonCmd(read(), deviceID, btn)
	if orig == "" {
		t.Skipf("no %q button on device %s", btn, deviceID)
	}
	const tmp = "Yellow"
	t.Logf("STEP 2: %s command %s -> %s", btn, orig, tmp)

	save(btn, tmp)
	if got := buttonCmd(read(), deviceID, btn); got != tmp {
		t.Fatalf("change did NOT persist: %s = %q, want %q", btn, got, tmp)
	}
	t.Logf("STEP 2a OK: %s is now %q (persisted, verified via re-read)", btn, tmp)

	save(btn, orig)
	if got := buttonCmd(read(), deviceID, btn); got != orig {
		t.Fatalf("revert FAILED: %s = %q, want %q (restore from backup!)", btn, got, orig)
	}
	t.Logf("STEP 2b OK: reverted %s back to %q — config restored", btn, orig)
}
