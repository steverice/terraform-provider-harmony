package harmony

import (
	"fmt"
	"strings"
	"time"
)

// defaultSyncPollInterval paces GetSyncStatus polling while the hub pulls a compiled config.
const defaultSyncPollInterval = 2 * time.Second

// syncPollMaxAttempts bounds the wait for the hub to report a completed pull before giving up.
const syncPollMaxAttempts = 30

// Sync status markers. GetSyncStatus returns a status token; the exact vocabulary is one of
// the byte-level unknowns (design spec §7) — these are best-derived and MUST be validated
// against the live service at PoC time. They are matched case-insensitively so the loop
// mechanics hold regardless of the precise casing the service uses.
const SyncStatusComplete = "Synced"

var (
	syncCompleteMarkers = []string{SyncStatusComplete, "Sync_Complete", "Completed"}
	syncFailedMarkers   = []string{"Failed", "Sync_Failed", "Error"}
)

func matchesAny(status string, markers []string) bool {
	for _, m := range markers {
		if strings.EqualFold(status, m) {
			return true
		}
	}
	return false
}

func isSyncComplete(status string) bool { return matchesAny(status, syncCompleteMarkers) }
func isSyncFailed(status string) bool   { return matchesAny(status, syncFailedMarkers) }

// StartCompileAndSync compiles the cloud-side config and pushes it to the hub, following the
// official client's sequence and guarding each non-idempotent step on a server-side flag:
//
//	IsUserConfigChanged → (StartCompile) → IsRemoteSyncRequired →
//	  SetRemoteSyncRequired(true) → poll GetSyncStatus → RegisterSuccessfulSync
//
// A clean config (nothing changed, no sync required) issues no writes. It is a write op:
// requireWrites gates it up front (ErrWritesGated) before any network call.
func (c *Client) StartCompileAndSync() error {
	if err := c.requireWrites(); err != nil {
		return err
	}
	changed, err := c.remoteIDBoolOp(EndpointCompileManager, ActionIsUserConfigChanged, "IsUserConfigChanged")
	if err != nil {
		return err
	}
	if changed {
		if err := c.fireRemoteIDOp(EndpointCompileManager, ActionStartCompile, "StartCompile"); err != nil {
			return fmt.Errorf("start compile: %w", err)
		}
	}

	required, err := c.IsRemoteSyncRequired()
	if err != nil {
		return err
	}
	if !required {
		return nil // config already in sync with the hub; nothing to push
	}

	if err := c.setRemoteSyncRequired(true); err != nil {
		return fmt.Errorf("set remote sync required: %w", err)
	}
	if err := c.pollSyncStatus(); err != nil {
		return err
	}
	if err := c.registerSuccessfulSync(); err != nil {
		return fmt.Errorf("register successful sync: %w", err)
	}
	return nil
}

// registerSuccessfulSync records the completed sync. Unlike the other ops it takes the account
// and remote ids as plain strings (not RemoteId wrappers) — recovered from the decompiled client.
func (c *Client) registerSuccessfulSync() error {
	h, err := c.household()
	if err != nil {
		return err
	}
	_, err = c.soapCall(EndpointRemoteManager, ActionRegisterSuccessSync, buildRegisterSuccessfulSyncRequest(h.AccountID, h.RemoteID))
	return err
}

// fireRemoteIDOp runs a RemoteId-wrapped operation whose return value is not needed (a fire
// op like StartCompile / RegisterSuccessfulSync): build the request, POST it, surface only
// transport/fault errors.
func (c *Client) fireRemoteIDOp(endpoint, action, op string) error {
	rid, err := c.remoteID()
	if err != nil {
		return err
	}
	body, err := buildRemoteIDRequest(op, rid)
	if err != nil {
		return err
	}
	_, err = c.soapCall(endpoint, action, body)
	return err
}

// setRemoteSyncRequired flips the hub's server-side sync-required flag so it pulls the
// freshly compiled config on its next check-in.
func (c *Client) setRemoteSyncRequired(required bool) error {
	rid, err := c.remoteID()
	if err != nil {
		return err
	}
	body, err := buildSetRemoteSyncRequest(rid, required)
	if err != nil {
		return err
	}
	_, err = c.soapCall(EndpointRemoteManager, ActionSetRemoteSyncRequired, body)
	return err
}

// getSyncStatus reads the hub's current sync status token.
func (c *Client) getSyncStatus() (string, error) {
	rid, err := c.remoteID()
	if err != nil {
		return "", err
	}
	body, err := buildRemoteIDRequest("GetSyncStatus", rid)
	if err != nil {
		return "", err
	}
	resp, err := c.soapCall(EndpointRemoteManager, ActionGetSyncStatus, body)
	if err != nil {
		return "", err
	}
	return extractResult(resp)
}

// pollSyncStatus polls GetSyncStatus until the hub reports the pull complete (success),
// reports a failure, or the attempt budget is exhausted. Sync is server-paced and
// eventually-consistent (design spec §5/§7); the hub must be online to pull.
func (c *Client) pollSyncStatus() error {
	for attempt := 0; attempt < syncPollMaxAttempts; attempt++ {
		status, err := c.getSyncStatus()
		if err != nil {
			return err
		}
		switch {
		case isSyncComplete(status):
			return nil
		case isSyncFailed(status):
			return fmt.Errorf("harmony: hub reported sync failure (status %q)", status)
		}
		time.Sleep(c.cfg.SyncPollInterval)
	}
	return fmt.Errorf("harmony: hub sync did not complete within %d polls", syncPollMaxAttempts)
}
