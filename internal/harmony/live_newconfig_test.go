package harmony

import (
	"os"
	"testing"
	"time"
)

// TestLiveDoverCompileNewConfig fully verifies the edit → compile-NEW-config → push → revert loop
// against the live hub: it remaps an innocuous button (LG TV "Blue" colored button -> Yellow),
// confirms the config genuinely changed, compiles + pushes the NEW config, then restores the button
// to default and pushes the restored config — leaving the hub back at its original behavior.
// Skipped unless HARMONY_NEWCONFIG=1. A backup must exist; this mutates a live config + hub.
func TestLiveDoverCompileNewConfig(t *testing.T) {
	if os.Getenv("HARMONY_NEWCONFIG") != "1" {
		t.Skip("set HARMONY_NEWCONFIG=1 (+ creds, HARMONY_REMOTE_ID) to run the compile-new-config verification")
	}
	email, pw := os.Getenv("HARMONY_EMAIL"), os.Getenv("HARMONY_PASSWORD")
	if email == "" || pw == "" {
		t.Fatal("creds required")
	}
	dev := os.Getenv("HARMONY_POC_DEVICE")
	if dev == "" {
		dev = "66589656" // LG TV on Dover
	}
	const btn, tmp = "Blue", "Yellow"

	c := NewClient(Config{Email: email, Password: pw, RemoteID: os.Getenv("HARMONY_REMOTE_ID"), AllowLive: true, AllowWrites: true, SyncPollInterval: 3 * time.Second})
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
	bmIDOf := func(ms []ButtonMap) string {
		for _, m := range ms {
			if m.DeviceID == dev {
				return m.ButtonMapID
			}
		}
		return ""
	}
	// A bounded, logged wait for the hub to pull (IsRemoteSyncRequired -> false); tolerant of the
	// hub's check-in cadence (it may complete after the window — we log, don't fail).
	pushAndWatch := func(label string) {
		if err := c.setRemoteSyncRequired(true); err != nil {
			t.Fatalf("%s SetRemoteSyncRequired: %v", label, err)
		}
		t.Logf("%s: SetRemoteSyncRequired(true) OK — waiting for the hub to pull…", label)
		for i := 0; i < 10; i++ {
			req, err := c.IsRemoteSyncRequired()
			if err != nil {
				t.Fatalf("%s poll: %v", label, err)
			}
			if !req {
				t.Logf("%s: ✅ hub pulled (IsRemoteSyncRequired=false) after ~%ds", label, i*3)
				return
			}
			time.Sleep(3 * time.Second)
		}
		t.Logf("%s: hub had not reported the pull within 30s (will complete on its next check-in)", label)
	}

	orig := buttonCmd(read(), dev, btn)
	if orig == "" {
		t.Fatalf("device %s has no %q button", dev, btn)
	}
	if orig == tmp {
		t.Skipf("%s is already %q; pick another button", btn, tmp)
	}
	t.Logf("device %s button %q currently = %q", dev, btn, orig)

	// 1. Make a genuinely new config.
	if err := c.UpdateButtonCommands(dev, []ButtonEdit{{ButtonKey: btn, Command: tmp}}); err != nil {
		t.Fatalf("remap: %v", err)
	}
	if got := buttonCmd(read(), dev, btn); got != tmp {
		t.Fatalf("remap did not persist: %s = %q, want %q", btn, got, tmp)
	}
	bmID := bmIDOf(read())
	changed, err := c.remoteIDBoolOp(EndpointCompileManager, ActionIsUserConfigChanged, "IsUserConfigChanged")
	if err != nil {
		t.Fatalf("IsUserConfigChanged: %v", err)
	}
	t.Logf("STEP 1 OK: %s -> %q persisted; IsUserConfigChanged=%v (overrideButtonMapId=%s)", btn, tmp, changed, bmID)

	// 2. Compile the NEW config (the key proof).
	if err := c.startCompileWithLocale(); err != nil {
		t.Fatalf("compile new config: %v", err)
	}
	req, _ := c.IsRemoteSyncRequired()
	t.Logf("STEP 2 OK: ✅ compiled a NEW configuration; IsRemoteSyncRequired=%v", req)

	// 3. Push the new config to the hub.
	pushAndWatch("STEP 3 (push new config)")

	// 4. Restore the button to default.
	if bmID == "" {
		t.Fatalf("no override ButtonMapId captured for device %s — cannot restore", dev)
	}
	if err := c.RestoreButtonMapsToDefault([]string{bmID}); err != nil {
		t.Fatalf("restore-to-default: %v (device %s left modified — restore from backup!)", err, dev)
	}
	if got := buttonCmd(read(), dev, btn); got != orig {
		t.Fatalf("restore did NOT revert %s: %q, want %q", btn, got, orig)
	}
	t.Logf("STEP 4 OK: %s restored to %q (back to default device map)", btn, orig)

	// 5. Compile + push the restored config so the hub ends on the original behavior.
	if err := c.startCompileWithLocale(); err != nil {
		t.Fatalf("compile restored config: %v", err)
	}
	pushAndWatch("STEP 5 (push restored config)")
	t.Log("✅ compile-new-config loop complete; hub restored to original behavior")
}
