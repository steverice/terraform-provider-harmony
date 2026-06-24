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
		t.Logf("GetSyncStatus (current) = %q  [recognized complete=%v failed=%v]", status, isSyncComplete(status), isSyncFailed(status))
	}

	if os.Getenv("HARMONY_DO_SYNC") != "1" {
		t.Log("read-only probe done; set HARMONY_DO_SYNC=1 to run the actual compile + physical push")
		return
	}

	// --- controlled compile + push to the physical hub (gated, deliberate, logged) ---
	// Runs the write ops one at a time with logging, then polls GetSyncStatus a bounded number of
	// times printing each token (so the real status progression/vocabulary is visible), instead of
	// the blind 60s StartCompileAndSync poll. RegisterSuccessfulSync is only sent on a real complete.
	if changed {
		locale := os.Getenv("HARMONY_LOCALE")
		if locale == "" {
			locale = "en-US" // the household's RemoteLanguage/DefaultLanguage
		}
		t.Logf("StartCompileWithLocale(localeId=%q)…", locale)
		if _, e := c.soapCall(EndpointCompileManager, ActionStartCompileLocale, buildStartCompileWithLocaleRequest(rid, locale)); e != nil {
			t.Logf("StartCompileWithLocale faulted: %v", e)
			t.Skip("compile not completed; halting before the push (and the physical hub must be online to pull anyway)")
		}
		t.Log("StartCompileWithLocale OK (server-side compile)")
	}
	t.Log("SetRemoteSyncRequired(true)…")
	if e := c.setRemoteSyncRequired(true); e != nil {
		t.Fatalf("SetRemoteSyncRequired: %v", e)
	}
	t.Log("SetRemoteSyncRequired OK — hub flagged to pull on next check-in")

	for i := 0; i < 6; i++ {
		s, e := c.getSyncStatus()
		if e != nil {
			t.Fatalf("GetSyncStatus poll %d: %v", i, e)
		}
		t.Logf("poll %d: GetSyncStatus = %q (complete=%v failed=%v)", i, s, isSyncComplete(s), isSyncFailed(s))
		if isSyncComplete(s) || isSyncFailed(s) {
			break
		}
		time.Sleep(3 * time.Second)
	}
}
