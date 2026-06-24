package harmony

import (
	"fmt"
	"os"
	"strconv"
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

// TestLiveButtonRetargetRoundTrip validates cross-device retarget on a PLAYGROUND hub: it takes a
// button on a clean device A and retargets its primary action to a DIFFERENT device B (with one of
// B's real commands), confirms the live action's DeviceId + CommandName both changed, reverts, and
// restores A to default. Skipped unless HARMONY_ALLOW_WRITES=1.
func TestLiveButtonRetargetRoundTrip(t *testing.T) {
	if os.Getenv("HARMONY_ALLOW_WRITES") != "1" {
		t.Skip("set HARMONY_ALLOW_WRITES=1 (+ creds, HARMONY_REMOTE_ID=playground) to run the retarget round-trip")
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
	maps := read()
	// Device A: a clean device map with a button whose primary action targets A itself.
	// Device B: any other device with a command we can borrow as a valid retarget target.
	var devA, btn, origCmd, devB, cmdB string
	for _, m := range maps {
		if m.ID == "" || m.ButtonMapID != "" {
			continue // skip existing overrides
		}
		for _, b := range m.Buttons {
			if b.Action.DeviceID == m.DeviceID && b.Action.Command != "" {
				devA, btn, origCmd = m.DeviceID, b.Name, b.Action.Command
				break
			}
		}
		if devA != "" {
			break
		}
	}
	for _, m := range maps {
		if m.DeviceID != devA {
			for _, b := range m.Buttons {
				if b.Action.Command != "" {
					devB, cmdB = m.DeviceID, b.Action.Command
					break
				}
			}
		}
		if devB != "" {
			break
		}
	}
	if devA == "" || devB == "" {
		t.Skip("could not find a clean device A + a distinct device B with commands on this hub")
	}
	t.Logf("retarget device %s button %q: (%s,%s) -> (%s,%s)", devA, btn, devA, origCmd, devB, cmdB)

	actionOf := func(ms []ButtonMap, dev, name string) ButtonAction {
		for _, m := range ms {
			if m.DeviceID == dev {
				for _, b := range m.Buttons {
					if b.Name == name {
						return b.Action
					}
				}
			}
		}
		return ButtonAction{}
	}

	// Retarget the button's action to device B + B's command.
	if err := c.UpdateButtonCommands(devA, []ButtonEdit{{ButtonKey: btn, Command: cmdB, Device: devB}}); err != nil {
		t.Fatalf("retarget: %v", err)
	}
	if got := actionOf(read(), devA, btn); got.DeviceID != devB || got.Command != cmdB {
		t.Fatalf("retarget did NOT persist: action=%+v, want device %s cmd %s", got, devB, cmdB)
	}
	t.Logf("retarget persisted: button %q now -> device %s / %s", btn, devB, cmdB)

	// Revert the binding, then restore the device map to default to leave the hub clean.
	if err := c.UpdateButtonCommands(devA, []ButtonEdit{{ButtonKey: btn, Command: origCmd, Device: devA}}); err != nil {
		t.Fatalf("revert: %v", err)
	}
	if got := actionOf(read(), devA, btn); got.DeviceID != devA || got.Command != origCmd {
		t.Fatalf("revert FAILED: action=%+v, want device %s cmd %s", got, devA, origCmd)
	}
	var bmID string
	for _, m := range read() {
		if m.DeviceID == devA {
			bmID = m.ButtonMapID
		}
	}
	if bmID != "" {
		if err := c.RestoreButtonMapsToDefault([]string{bmID}); err != nil {
			t.Fatalf("restore-to-default cleanup: %v (device %s left as override)", err, devA)
		}
	}
	t.Logf("✅ retarget round-trip OK: device %s reverted and restored to default", devA)
}

func activityName(acts []Activity, id string) string {
	for _, a := range acts {
		if a.ID == id {
			return a.Name
		}
	}
	return ""
}

func roleOf(acts []Activity, activityID, roleType string) (ActivityRole, bool) {
	for _, a := range acts {
		if a.ID == activityID {
			for _, r := range a.Roles {
				if r.Type == roleType {
					return r, true
				}
			}
		}
	}
	return ActivityRole{}, false
}

// TestLiveActivityRoleWrite validates the activity ROLE write path on a PLAYGROUND hub: it bumps a
// role's PowerOnOrder via UpdateActivity's role edits (the same nested splice that retargets a
// role's device/input), confirms it persisted, and reverts. Skipped unless HARMONY_ALLOW_WRITES=1.
func TestLiveActivityRoleWrite(t *testing.T) {
	if os.Getenv("HARMONY_ALLOW_WRITES") != "1" {
		t.Skip("set HARMONY_ALLOW_WRITES=1 (+ creds, HARMONY_REMOTE_ID=playground) to run the role write")
	}
	email, pw := os.Getenv("HARMONY_EMAIL"), os.Getenv("HARMONY_PASSWORD")
	if email == "" || pw == "" {
		t.Fatal("creds required")
	}
	c := NewClient(Config{Email: email, Password: pw, RemoteID: os.Getenv("HARMONY_REMOTE_ID"), AllowLive: true, AllowWrites: true})
	if err := c.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}
	read := func() []Activity { a, _ := c.GetActivities(); return a }

	// Find any activity role that currently carries a PowerOnOrder.
	var actID, roleType string
	var origOn int
	for _, a := range read() {
		for _, r := range a.Roles {
			if r.PowerOnOrder != nil {
				actID, roleType, origOn = a.ID, r.Type, *r.PowerOnOrder
				break
			}
		}
		if actID != "" {
			break
		}
	}
	if actID == "" {
		t.Skip("no activity role with a PowerOnOrder found on this hub")
	}
	bumped := origOn + 10
	t.Logf("activity %s role %s PowerOnOrder %d -> %d", actID, roleType, origOn, bumped)

	if err := c.UpdateActivity(actID, ActivityEdit{}, RoleEdit{Type: roleType, PowerOnOrder: &bumped}); err != nil {
		t.Fatalf("role write: %v", err)
	}
	if r, _ := roleOf(read(), actID, roleType); r.PowerOnOrder == nil || *r.PowerOnOrder != bumped {
		t.Fatalf("role PowerOnOrder did NOT persist: %v, want %d", r.PowerOnOrder, bumped)
	}
	t.Logf("role write persisted (verified via re-read)")

	if err := c.UpdateActivity(actID, ActivityEdit{}, RoleEdit{Type: roleType, PowerOnOrder: &origOn}); err != nil {
		t.Fatalf("revert: %v", err)
	}
	if r, _ := roleOf(read(), actID, roleType); r.PowerOnOrder == nil || *r.PowerOnOrder != origOn {
		t.Fatalf("revert FAILED: %v, want %d (restore from backup!)", r.PowerOnOrder, origOn)
	}
	t.Logf("✅ role PowerOnOrder reverted to %d — restored", origOn)
}

func activityOrder(acts []Activity, id string) (int, bool) {
	for _, a := range acts {
		if a.ID == id {
			return a.Order, true
		}
	}
	return 0, false
}

// TestLiveActivityOrderWrite validates the ActivityOrder write path (SaveActivities) on a
// PLAYGROUND hub: bump an activity's order, confirm it persisted, revert. Skipped unless
// HARMONY_ALLOW_WRITES=1. (Name was already validated; this closes the order gap.)
func TestLiveActivityOrderWrite(t *testing.T) {
	if os.Getenv("HARMONY_ALLOW_WRITES") != "1" {
		t.Skip("set HARMONY_ALLOW_WRITES=1 (+ creds, HARMONY_REMOTE_ID=playground) to run the order write")
	}
	email, pw := os.Getenv("HARMONY_EMAIL"), os.Getenv("HARMONY_PASSWORD")
	if email == "" || pw == "" {
		t.Fatal("creds required")
	}
	activityID := os.Getenv("HARMONY_POC_ACTIVITY")
	if activityID == "" {
		activityID = "30279416"
	}
	c := NewClient(Config{Email: email, Password: pw, RemoteID: os.Getenv("HARMONY_REMOTE_ID"), AllowLive: true, AllowWrites: true})
	if err := c.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}
	read := func() []Activity { a, _ := c.GetActivities(); return a }

	orig, ok := activityOrder(read(), activityID)
	if !ok {
		t.Skipf("activity %s not found", activityID)
	}
	bumped := orig + 50
	t.Logf("activity %s order %d -> %d", activityID, orig, bumped)

	if err := c.UpdateActivity(activityID, ActivityEdit{"ActivityOrder": strconv.Itoa(bumped)}); err != nil {
		t.Fatalf("order write: %v", err)
	}
	if got, _ := activityOrder(read(), activityID); got != bumped {
		t.Fatalf("order did NOT persist: %d, want %d", got, bumped)
	}
	t.Logf("order write persisted (verified via re-read)")

	if err := c.UpdateActivity(activityID, ActivityEdit{"ActivityOrder": strconv.Itoa(orig)}); err != nil {
		t.Fatalf("revert: %v", err)
	}
	if got, _ := activityOrder(read(), activityID); got != orig {
		t.Fatalf("revert FAILED: %d, want %d (restore from backup!)", got, orig)
	}
	t.Logf("✅ order reverted to %d — restored", orig)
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
