package harmony

import (
	"os"
	"testing"
	"time"
)

// TestLiveSyncProbe validates the compile/sync flow against a PLAYGROUND hub. It ALWAYS runs the
// read-only status ops first (IsUserConfigChanged, IsRemoteSyncRequired, GetSyncStatus) — these
// reveal the real GetSyncStatus vocabulary (a known unknown) and the dirty state without any write.
// Only when HARMONY_DO_SYNC=1 does it run the actual StartCompileAndSync (compile + push to the
// PHYSICAL hub) and report the outcome. Skipped unless HARMONY_ALLOW_WRITES=1. NEVER point at Dover.
func TestLiveSyncProbe(t *testing.T) {
	if os.Getenv("HARMONY_ALLOW_WRITES") != "1" {
		t.Skip("set HARMONY_ALLOW_WRITES=1 (+ creds, HARMONY_REMOTE_ID=playground) to probe the sync flow")
	}
	email, pw := os.Getenv("HARMONY_EMAIL"), os.Getenv("HARMONY_PASSWORD")
	if email == "" || pw == "" {
		t.Fatal("creds required")
	}
	c := NewClient(Config{Email: email, Password: pw, RemoteID: os.Getenv("HARMONY_REMOTE_ID"), AllowLive: true, AllowWrites: true, SyncPollInterval: 2 * time.Second})
	if err := c.Login(); err != nil {
		t.Fatalf("login: %v", err)
	}
	rid, err := c.remoteID()
	if err != nil {
		t.Fatalf("remoteID: %v", err)
	}
	t.Logf("remote=%s", rid)

	// Reset path: clear a sync-required flag we set during a push probe, to leave the hub as found
	// (valid only because the cloud config is unchanged, so cloud == hub == in sync).
	if os.Getenv("HARMONY_RESET_SYNCFLAG") == "1" {
		t.Log("SetRemoteSyncRequired(false) — restoring the clean (in-sync) flag state…")
		if e := c.setRemoteSyncRequired(false); e != nil {
			t.Fatalf("reset: %v", e)
		}
		req, _ := c.IsRemoteSyncRequired()
		chg, _ := c.remoteIDBoolOp(EndpointCompileManager, ActionIsUserConfigChanged, "IsUserConfigChanged")
		t.Logf("after reset: IsRemoteSyncRequired=%v IsUserConfigChanged=%v", req, chg)
		return
	}

	// --- read-only status (safe) ---
	changed, err := c.remoteIDBoolOp(EndpointCompileManager, ActionIsUserConfigChanged, "IsUserConfigChanged")
	if err != nil {
		t.Errorf("IsUserConfigChanged: %v", err)
	} else {
		t.Logf("IsUserConfigChanged = %v", changed)
	}
	required, err := c.IsRemoteSyncRequired()
	if err != nil {
		t.Errorf("IsRemoteSyncRequired: %v", err)
	} else {
		t.Logf("IsRemoteSyncRequired = %v", required)
	}
	status, err := c.getSyncStatus()
	if err != nil {
		t.Errorf("GetSyncStatus: %v", err)
	} else {
		t.Logf("GetSyncStatus (current) = %q  [diagnostic only — not the completion signal]", status)
	}

	if os.Getenv("HARMONY_DO_SYNC") != "1" {
		t.Log("read-only probe done; HARMONY_DO_SYNC=1 = server-side compile (safe), HARMONY_DO_PUSH=1 = also push to the hub")
		return
	}

	// --- compile step (SERVER-SIDE ONLY; does NOT push to the physical hub) ---
	// StartCompile produces a compiled artifact in the cloud; the hub only pulls it once
	// SetRemoteSyncRequired flags it (the push step below). Forced regardless of IsUserConfigChanged
	// so we can validate the op even on a clean config.
	locale := os.Getenv("HARMONY_LOCALE")
	if locale == "" {
		locale = "en-US" // the household's RemoteLanguage/DefaultLanguage
	}
	t.Logf("StartCompileWithLocale(localeId=%q)…", locale)
	if _, e := c.soapCall(EndpointCompileManager, ActionStartCompileLocale, buildStartCompileWithLocaleRequest(rid, locale)); e != nil {
		t.Logf("StartCompileWithLocale faulted: %v", e)
		t.Skip("compile not completed; halting")
	}
	t.Log("StartCompileWithLocale OK (server-side compile; the hub has NOT been pushed to)")
	if req2, e := c.IsRemoteSyncRequired(); e == nil {
		t.Logf("after compile: IsRemoteSyncRequired = %v", req2)
	}
	if s, e := c.getSyncStatus(); e == nil {
		t.Logf("after compile: GetSyncStatus = %q", s)
	}

	if os.Getenv("HARMONY_DO_PUSH") != "1" {
		t.Log("compile done; HOLDING the physical push (set HARMONY_DO_PUSH=1 to SetRemoteSyncRequired + poll + RegisterSuccessfulSync)")
		return
	}

	// --- push step (flags the hub to pull + waits for it; this changes the PHYSICAL hub) ---
	t.Log("SetRemoteSyncRequired(true)…")
	if e := c.setRemoteSyncRequired(true); e != nil {
		t.Fatalf("SetRemoteSyncRequired: %v", e)
	}
	t.Log("SetRemoteSyncRequired OK — hub flagged to pull on next check-in")

	var done bool
	for i := 0; i < 20; i++ {
		req, e := c.IsRemoteSyncRequired()
		if e != nil {
			t.Fatalf("IsRemoteSyncRequired poll %d: %v", i, e)
		}
		s, _ := c.getSyncStatus()
		t.Logf("poll %d: IsRemoteSyncRequired=%v  GetSyncStatus=%q", i, req, s)
		if !req { // hub pulled the compiled config — the real completion signal
			done = true
			break
		}
		time.Sleep(3 * time.Second)
	}
	if done {
		if e := c.registerSuccessfulSync(); e != nil {
			t.Logf("RegisterSuccessfulSync: %v", e)
		} else {
			t.Log("RegisterSuccessfulSync OK")
		}
	}
}
