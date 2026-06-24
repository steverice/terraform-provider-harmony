package harmony

import (
	"encoding/xml"
	"fmt"
)

// idWrapper is the MyHarmony Id DataContract carried by every entity (account, remote,
// surface, activity, device): <Id><IsPersisted/><Value>NNN</Value></Id>, the Value typed long.
// Parsing matches on the local name "Value" so it is namespace-prefix agnostic.
type idWrapper struct {
	Value string `xml:"Value"`
}

// Household is the bootstrap result: the ids that scope every other read. Validated live via
// AccountManager.GetMyHousehold (the account's own household; no parameters needed).
type Household struct {
	AccountID   string
	RemoteID    string
	SkinID      string
	SurfaceID   string
	ActivityIDs []string
	DeviceIDs   []string
}

type remoteXML struct {
	ID       idWrapper `xml:"Id"`
	SkinID   string    `xml:"SkinId"`
	Surfaces struct {
		Surface []struct {
			ID idWrapper `xml:"Id"`
		} `xml:"Surface"`
	} `xml:"Surfaces"`
}

type accountXML struct {
	ID         idWrapper `xml:"Id"`
	Activities struct {
		Activity []struct {
			ID idWrapper `xml:"Id"`
		} `xml:"Activity"`
	} `xml:"Activities"`
	Devices struct {
		Device []struct {
			ID idWrapper `xml:"Id"`
		} `xml:"Device"`
	} `xml:"Devices"`
	Remotes struct {
		Remote []remoteXML `xml:"Remote"`
	} `xml:"Remotes"`
}

// parseHousehold extracts the bootstrap ids from a GetMyHousehold response. A household can hold
// MULTIPLE accounts, each with multiple hubs/remotes (e.g. several Harmony Hubs on one login). If
// targetRemoteID is set, it selects the account+remote with that remote id (so the provider can
// pin a specific hub); otherwise it falls back to the first account's first (non-empty) remote.
// Empty placeholder <Remote> entries (no id) are skipped.
func parseHousehold(body []byte, targetRemoteID string) (*Household, error) {
	var env struct {
		Accounts []accountXML `xml:"Body>GetMyHouseholdResponse>GetMyHouseholdResult>Accounts>Account"`
	}
	if err := xml.Unmarshal(body, &env); err != nil {
		return nil, err
	}

	type pair struct {
		acc *accountXML
		rem *remoteXML
	}
	var pairs []pair
	for ai := range env.Accounts {
		a := &env.Accounts[ai]
		for ri := range a.Remotes.Remote {
			r := &a.Remotes.Remote[ri]
			if r.ID.Value == "" {
				continue // placeholder / empty remote
			}
			pairs = append(pairs, pair{a, r})
		}
	}
	if len(pairs) == 0 {
		return nil, fmt.Errorf("harmony: no account with a remote in GetMyHousehold response")
	}

	sel := pairs[0]
	if targetRemoteID != "" {
		found := false
		for _, p := range pairs {
			if p.rem.ID.Value == targetRemoteID {
				sel, found = p, true
				break
			}
		}
		if !found {
			ids := make([]string, len(pairs))
			for i, p := range pairs {
				ids[i] = p.rem.ID.Value
			}
			return nil, fmt.Errorf("harmony: remote %q not found in household (hubs present: %v)", targetRemoteID, ids)
		}
	}

	h := &Household{
		AccountID: sel.acc.ID.Value,
		RemoteID:  sel.rem.ID.Value,
		SkinID:    sel.rem.SkinID,
	}
	if len(sel.rem.Surfaces.Surface) > 0 {
		h.SurfaceID = sel.rem.Surfaces.Surface[0].ID.Value
	}
	for _, act := range sel.acc.Activities.Activity {
		h.ActivityIDs = append(h.ActivityIDs, act.ID.Value)
	}
	for _, d := range sel.acc.Devices.Device {
		h.DeviceIDs = append(h.DeviceIDs, d.ID.Value)
	}
	return h, nil
}

// remoteID resolves the hub remote id: the explicitly configured Config.RemoteID if set,
// else the one discovered by the GetMyHousehold bootstrap. So a caller need not hand-set the
// remote id (the old REPLACE_WITH_REMOTE_ID) — it is discovered from the account.
func (c *Client) remoteID() (string, error) {
	if c.cfg.RemoteID != "" {
		return c.cfg.RemoteID, nil
	}
	h, err := c.household()
	if err != nil {
		return "", err
	}
	return h.RemoteID, nil
}

// household returns the bootstrap ids, fetching GetMyHousehold once and memoizing the result
// (it is stable for a session). The account-scoped reads call this to obtain accountId etc.
func (c *Client) household() (*Household, error) {
	if c.hh == nil {
		h, err := c.GetHousehold()
		if err != nil {
			return nil, err
		}
		c.hh = h
	}
	return c.hh, nil
}

// GetHousehold fetches the account's household (AccountManager.GetMyHousehold) and returns the
// bootstrap ids (accountId, remoteId, skinId, surfaceId + activity/device ids) that scope the
// account-scoped reads. No parameters — the session cookie identifies the household.
func (c *Client) GetHousehold() (*Household, error) {
	body, err := buildEmptyRequest("GetMyHousehold")
	if err != nil {
		return nil, err
	}
	resp, err := c.soapCall(EndpointAccountManager, ActionGetMyHousehold, body)
	if err != nil {
		return nil, err
	}
	// Config.RemoteID pins which hub to target when the household has several (e.g. Dover Den
	// vs the parents' hub); empty selects the first.
	return parseHousehold(resp, c.cfg.RemoteID)
}
