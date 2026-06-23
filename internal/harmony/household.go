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

// parseHousehold extracts the bootstrap ids from a GetMyHousehold response. It selects the
// first account that has a remote (the active one).
func parseHousehold(body []byte) (*Household, error) {
	var env struct {
		Accounts []struct {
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
				Remote []struct {
					ID       idWrapper `xml:"Id"`
					SkinID   string    `xml:"SkinId"`
					Surfaces struct {
						Surface []struct {
							ID idWrapper `xml:"Id"`
						} `xml:"Surface"`
					} `xml:"Surfaces"`
				} `xml:"Remote"`
			} `xml:"Remotes"`
		} `xml:"Body>GetMyHouseholdResponse>GetMyHouseholdResult>Accounts>Account"`
	}
	if err := xml.Unmarshal(body, &env); err != nil {
		return nil, err
	}

	for _, a := range env.Accounts {
		if len(a.Remotes.Remote) == 0 {
			continue // skip accounts with no remote — not the active one
		}
		r := a.Remotes.Remote[0]
		h := &Household{
			AccountID: a.ID.Value,
			RemoteID:  r.ID.Value,
			SkinID:    r.SkinID,
		}
		if len(r.Surfaces.Surface) > 0 {
			h.SurfaceID = r.Surfaces.Surface[0].ID.Value
		}
		for _, act := range a.Activities.Activity {
			h.ActivityIDs = append(h.ActivityIDs, act.ID.Value)
		}
		for _, d := range a.Devices.Device {
			h.DeviceIDs = append(h.DeviceIDs, d.ID.Value)
		}
		return h, nil
	}
	return nil, fmt.Errorf("harmony: no account with a remote in GetMyHousehold response")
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
	return parseHousehold(resp)
}
