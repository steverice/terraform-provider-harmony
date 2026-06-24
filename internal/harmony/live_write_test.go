package harmony

import (
	"fmt"
	"os"
	"testing"
)

// deviceButtons returns a "group/name->device:command" summary for the device's map, for
// comparing config before/after a write.
func deviceButtons(maps []ButtonMap, mapID string) string {
	for _, m := range maps {
		if m.ID == mapID {
			s := ""
			for _, b := range m.Buttons {
				s += fmt.Sprintf("%s/%s->%s:%s;", b.Group, b.Name, b.Action.DeviceID, b.Action.Command)
			}
			return s
		}
	}
	return ""
}

// TestLiveWritePoC runs the write PoC against a PLAYGROUND hub (set HARMONY_REMOTE_ID to the
// playground remote id). Skipped unless HARMONY_ALLOW_WRITES=1. Step 1 here is the NO-OP write:
// repost the target device's button map UNCHANGED, then re-read and confirm the config is
// unchanged — proving the write path (UpdateDeviceModeButtonMaps) is harmless before any real
// edit. The wrapper namespaces are validated live (iterate if it faults). NEVER point this at a
// hub you care about.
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
	mapID := "device_" + deviceID

	c := NewClient(Config{
		Email: email, Password: pw,
		RemoteID:    os.Getenv("HARMONY_REMOTE_ID"),
		AllowLive:   true,
		AllowWrites: true,
	})
	if err := c.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}

	// Read current config.
	raw1, err := c.getButtonMapsRaw()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	before, _ := parseButtonMaps(raw1)
	beforeSummary := deviceButtons(before, mapID)
	t.Logf("BEFORE %s: %s", mapID, beforeSummary)

	inner, itype, err := extractButtonMap(raw1, mapID)
	if err != nil {
		t.Fatalf("extract %s: %v", mapID, err)
	}
	t.Logf("extracted %s: itype=%q, %d bytes inner", mapID, itype, len(inner))

	// NO-OP write: repost the map unchanged.
	body := buildSaveButtonMapsRequest(inner, itype)
	resp, err := c.soapCall(EndpointButtonMapping, ActionSaveButtonMaps, body)
	if err != nil {
		t.Fatalf("NO-OP write failed (wrapper needs another live iteration): %v", err)
	}
	rs := string(resp)
	if len(rs) > 500 {
		rs = rs[:500]
	}
	t.Logf("NO-OP write returned HTTP 200; body: %s", rs)

	// Re-read and confirm the device's bindings are unchanged.
	raw2, err := c.getButtonMapsRaw()
	if err != nil {
		t.Fatalf("re-read: %v", err)
	}
	after, _ := parseButtonMaps(raw2)
	afterSummary := deviceButtons(after, mapID)
	if afterSummary != beforeSummary {
		t.Fatalf("NO-OP write CHANGED the config!\nbefore: %s\nafter:  %s", beforeSummary, afterSummary)
	}
	t.Logf("STEP 1 OK: no-op write left %s unchanged", mapID)

	// ---- STEP 2: a reversible change — flip one button's command, verify, revert. ----
	const btn = "Blue"
	orig := buttonCmd(after, mapID, btn)
	if orig == "" {
		t.Skipf("no %q button on %s to test with", btn, mapID)
	}
	const tmp = "Yellow"
	t.Logf("STEP 2: changing %s/%s command %s -> %s", mapID, btn, orig, tmp)

	writeEdit := func(raw []byte, command string) []byte {
		edited, err := editButtonCommand(raw, mapID, btn, command)
		if err != nil {
			t.Fatalf("editButtonCommand %s=%s: %v", btn, command, err)
		}
		in, it, err := extractButtonMap(edited, mapID)
		if err != nil {
			t.Fatalf("extract after edit: %v", err)
		}
		if _, err := c.soapCall(EndpointButtonMapping, ActionSaveButtonMaps, buildSaveButtonMapsRequest(in, it)); err != nil {
			t.Fatalf("write %s=%s: %v", btn, command, err)
		}
		reread, err := c.getButtonMapsRaw()
		if err != nil {
			t.Fatalf("re-read: %v", err)
		}
		return reread
	}

	// change -> verify
	r := writeEdit(raw2, tmp)
	got, _ := parseButtonMaps(r)
	if c := buttonCmd(got, mapID, btn); c != tmp {
		t.Fatalf("after change: %s/%s = %q, want %q", mapID, btn, c, tmp)
	}
	t.Logf("STEP 2a OK: %s/%s is now %q (verified via re-read)", mapID, btn, tmp)

	// revert -> verify
	r = writeEdit(r, orig)
	got, _ = parseButtonMaps(r)
	if c := buttonCmd(got, mapID, btn); c != orig {
		t.Fatalf("after revert: %s/%s = %q, want %q (NOT REVERTED — restore from backup!)", mapID, btn, c, orig)
	}
	t.Logf("STEP 2b OK: reverted %s/%s back to %q — config restored", mapID, btn, orig)
}

// buttonCmd returns the command bound to group-agnostic button name on the given map, or "".
func buttonCmd(maps []ButtonMap, mapID, name string) string {
	for _, m := range maps {
		if m.ID != mapID {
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
