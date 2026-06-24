package harmony

import (
	"fmt"
	"time"
)

// defaultSyncPollInterval paces IsRemoteSyncRequired polling while the hub pulls a compiled config.
const defaultSyncPollInterval = 3 * time.Second

// syncPollMaxAttempts bounds the wait for the hub to pull the compiled config. The hub pulls on its
// own check-in cadence (observed >60s against a live hub), so the budget is generous (~3min default).
const syncPollMaxAttempts = 60

// defaultLocale is the localeId for StartCompileWithLocale (validated live: "en-US").
const defaultLocale = "en-US"

// StartCompileAndSync compiles the cloud-side config and pushes it to the hub, following the
// official client's sequence (op shapes + completion signal validated live against the Dover hub):
//
//	IsUserConfigChanged → (StartCompileWithLocale) → IsRemoteSyncRequired →
//	  SetRemoteSyncRequired(true) → poll IsRemoteSyncRequired==false → RegisterSuccessfulSync
//
// Notes from live validation: the bare StartCompile(remoteId) overload faults 1000, so the
// locale-aware StartCompileWithLocale is used; and GetSyncStatus stays "Unknown" throughout, so the
// completion signal is IsRemoteSyncRequired flipping back to false once the hub pulls the compile.
// A clean config (nothing changed, no sync required) issues no writes. requireWrites gates it up
// front (ErrWritesGated) before any network call.
func (c *Client) StartCompileAndSync() error {
	if err := c.requireWrites(); err != nil {
		return err
	}
	changed, err := c.remoteIDBoolOp(EndpointCompileManager, ActionIsUserConfigChanged, "IsUserConfigChanged")
	if err != nil {
		return err
	}
	if changed {
		if err := c.startCompileWithLocale(); err != nil {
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
	if err := c.pollUntilSynced(); err != nil {
		return err
	}
	if err := c.registerSuccessfulSync(); err != nil {
		return fmt.Errorf("register successful sync: %w", err)
	}
	return nil
}

// startCompileWithLocale compiles the cloud config server-side via the locale-aware op.
func (c *Client) startCompileWithLocale() error {
	rid, err := c.remoteID()
	if err != nil {
		return err
	}
	_, err = c.soapCall(EndpointCompileManager, ActionStartCompileLocale, buildStartCompileWithLocaleRequest(rid, c.cfg.Locale))
	return err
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

// getSyncStatus reads the hub's current sync status token. NOTE: against a live hub this stays
// "Unknown" before/during/after a sync, so it is NOT used as the completion signal (see
// pollUntilSynced); kept for diagnostics.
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

// pollUntilSynced waits for the hub to pull the compiled config, signalled by IsRemoteSyncRequired
// flipping back to false (validated live against the Dover hub — GetSyncStatus is unreliable). The
// hub pulls on its own check-in cadence, so the budget is generous; a timeout is returned if the
// hub never reports the pull (e.g., it is offline).
func (c *Client) pollUntilSynced() error {
	for attempt := 0; attempt < syncPollMaxAttempts; attempt++ {
		required, err := c.IsRemoteSyncRequired()
		if err != nil {
			return err
		}
		if !required {
			return nil // the hub pulled the compiled config; cloud and hub are in sync
		}
		time.Sleep(c.cfg.SyncPollInterval)
	}
	return fmt.Errorf("harmony: hub did not pull the compiled config within %d polls (is it online?)", syncPollMaxAttempts)
}
