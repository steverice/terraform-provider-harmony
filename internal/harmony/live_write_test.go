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

// TestLiveButtonMapDeleteRoundTrip validates the resource Delete path end-to-end on a PLAYGROUND
// hub: it creates a FRESH device override the same way the resource does (UpdateButtonCommands),
// then restores it to default via RestoreButtonMapsToDefault (the Delete handler's op) and confirms
// the device map returns to its system default. Skipped unless HARMONY_ALLOW_WRITES=1. This proves
// whether a properly-created override is restorable (unlike the earlier hand-abused residue).
func TestLiveButtonMapDeleteRoundTrip(t *testing.T) {
	if os.Getenv("HARMONY_ALLOW_WRITES") != "1" {
		t.Skip("set HARMONY_ALLOW_WRITES=1 (+ creds, HARMONY_REMOTE_ID=playground) to run the delete round-trip")
	}
	email, pw := os.Getenv("HARMONY_EMAIL"), os.Getenv("HARMONY_PASSWORD")
	if email == "" || pw == "" {
		t.Fatal("creds required")
	}
	c := NewClient(Config{Email: email, Password: pw, RemoteID: os.Getenv("HARMONY_REMOTE_ID"), AllowLive: true, AllowWrites: true})
	if err := c.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}

	read := func() []ButtonMap {
		m, err := c.GetButtonMaps()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return m
	}
	// Find a CLEAN device map (still at default: ButtonMapIdentifier set, no persisted ButtonMapId)
	// with two buttons carrying distinct commands, so we can flip one to the other (a valid command).
	var dev, btn, orig, tmp string
	for _, m := range read() {
		if m.ID == "" || m.ButtonMapID != "" {
			continue // already a user override — skip
		}
		for i := range m.Buttons {
			for j := range m.Buttons {
				if m.Buttons[i].Action.Command != "" && m.Buttons[j].Action.Command != "" &&
					m.Buttons[i].Action.Command != m.Buttons[j].Action.Command {
					dev, btn, orig, tmp = m.DeviceID, m.Buttons[i].Name, m.Buttons[i].Action.Command, m.Buttons[j].Action.Command
					break
				}
			}
			if dev != "" {
				break
			}
		}
		if dev != "" {
			break
		}
	}
	if dev == "" {
		t.Skip("no clean default device map with two distinct commands found on this hub")
	}
	t.Logf("clean device %s: flip button %q %s -> %s", dev, btn, orig, tmp)

	// CREATE the override exactly as the resource does.
	if err := c.UpdateButtonCommands(dev, []ButtonEdit{{ButtonKey: btn, Command: tmp}}); err != nil {
		t.Fatalf("create override: %v", err)
	}
	var bmID string
	for _, m := range read() {
		if m.DeviceID == dev {
			bmID = m.ButtonMapID
			if m.ID != "" {
				t.Fatalf("after save, device %s still shows default identifier %q (expected an override)", dev, m.ID)
			}
		}
	}
	if bmID == "" {
		t.Fatalf("device %s has no ButtonMapId after the override save", dev)
	}
	t.Logf("override created: ButtonMapId=%s, %s now %q", bmID, btn, buttonCmd(read(), dev, btn))

	// DELETE: restore the override to default (the resource Delete handler's op).
	if err := c.RestoreButtonMapsToDefault([]string{bmID}); err != nil {
		t.Fatalf("RestoreButtonMapsToDefault: %v (override left on device %s — clean up)", err, dev)
	}
	// Verify: the map is back to default (identifier restored, no persisted id) and the binding reverted.
	var restored bool
	for _, m := range read() {
		if m.DeviceID == dev {
			restored = m.ID != "" && m.ButtonMapID == ""
			if got := buttonCmd([]ButtonMap{m}, dev, btn); got != orig {
				t.Errorf("button %q = %q after restore, want original %q", btn, got, orig)
			}
		}
	}
	if !restored {
		t.Fatalf("device %s did NOT return to default after RestoreButtonMapsToDefault", dev)
	}
	t.Logf("✅ delete round-trip OK: device %s restored to default (identifier back, override removed)", dev)
}

func activityName(acts []Activity, id string) string {
	for _, a := range acts {
		if a.ID == id {
			return a.Name
		}
	}
	return ""
}

// TestLiveActivityWritePoC validates the activity write (SaveActivities) on a PLAYGROUND hub:
// rename an activity, confirm it persisted, revert. Skipped unless HARMONY_ALLOW_WRITES=1.
func TestLiveActivityWritePoC(t *testing.T) {
	if os.Getenv("HARMONY_ALLOW_WRITES") != "1" {
		t.Skip("set HARMONY_ALLOW_WRITES=1 (+ creds, HARMONY_REMOTE_ID=playground) to run the activity write PoC")
	}
	email, pw := os.Getenv("HARMONY_EMAIL"), os.Getenv("HARMONY_PASSWORD")
	if email == "" || pw == "" {
		t.Fatal("creds required")
	}
	activityID := os.Getenv("HARMONY_POC_ACTIVITY")
	if activityID == "" {
		activityID = "30279416" // "Watch Blu-Ray" on the parents' playground hub
	}
	c := NewClient(Config{Email: email, Password: pw, RemoteID: os.Getenv("HARMONY_REMOTE_ID"), AllowLive: true, AllowWrites: true})
	if err := c.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}
	read := func() []Activity { a, _ := c.GetActivities(); return a }

	orig := activityName(read(), activityID)
	if orig == "" {
		t.Skipf("activity %s not found", activityID)
	}
	const tmp = "PoC Test Name"
	t.Logf("renaming activity %s: %q -> %q", activityID, orig, tmp)

	if err := c.UpdateActivity(activityID, ActivityEdit{"Name": tmp}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if got := activityName(read(), activityID); got != tmp {
		t.Fatalf("rename did NOT persist: %q, want %q", got, tmp)
	}
	t.Logf("OK: rename persisted (verified via re-read)")

	if err := c.UpdateActivity(activityID, ActivityEdit{"Name": orig}); err != nil {
		t.Fatalf("revert: %v", err)
	}
	if got := activityName(read(), activityID); got != orig {
		t.Fatalf("revert FAILED: %q, want %q (restore from backup!)", got, orig)
	}
	t.Logf("OK: reverted to %q — restored", orig)
}
