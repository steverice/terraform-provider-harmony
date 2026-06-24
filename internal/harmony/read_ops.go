package harmony

import (
	"encoding/xml"
	"strings"
)

// Read ops pull the cloud-canonical config for import + drift detection. The element names and
// structures below are validated against the live MyHarmony service (see TestLiveReadValidation
// + the per-parser sanitized goldens). Parsing matches on XML local names (ignoring namespace
// prefixes) and tolerates unknown elements, so it is robust to namespace details and to fields
// the provider does not model. All reads are account-scoped via the GetMyHousehold bootstrap.

// parseActivities extracts the editable activity surface from a SimpleGetActivities response
// (validated live): id, name, order, and the polymorphic roles (the role subtype comes from
// the xsi:type discriminator; each id is the Id{Value} wrapper). SelectedInput is captured as
// the input's stable id.
func parseActivities(body []byte) ([]Activity, error) {
	var env struct {
		Activities []struct {
			ID    idWrapper `xml:"Id"`
			Name  string    `xml:"Name"`
			Order int       `xml:"ActivityOrder"`
			Roles struct {
				Role []struct {
					Type          string    `xml:"http://www.w3.org/2001/XMLSchema-instance type,attr"`
					DeviceID      idWrapper `xml:"DeviceId"`
					PowerOnOrder  *int      `xml:"PowerOnOrder"`
					PowerOffOrder *int      `xml:"PowerOffOrder"`
					SelectedInput struct {
						ID idWrapper `xml:"Id"`
					} `xml:"SelectedInput"`
				} `xml:"AbstractActivityRole"`
			} `xml:"Roles"`
		} `xml:"Body>SimpleGetActivitiesResponse>SimpleGetActivitiesResult>Activity"`
	}
	if err := xml.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	out := make([]Activity, len(env.Activities))
	for i, a := range env.Activities {
		act := Activity{ID: a.ID.Value, Name: a.Name, Order: a.Order}
		for _, r := range a.Roles.Role {
			act.Roles = append(act.Roles, ActivityRole{
				Type:          stripNSPrefix(r.Type),
				DeviceID:      r.DeviceID.Value,
				SelectedInput: r.SelectedInput.ID.Value,
				PowerOnOrder:  r.PowerOnOrder,
				PowerOffOrder: r.PowerOffOrder,
			})
		}
		out[i] = act
	}
	return out, nil
}

// parseDevices extracts the account's devices (id, manufacturer, model) from a GetDevices
// response (validated live): each id is the Id{Value} wrapper. Per-device command sets are
// fetched separately via GetCommands (not in v1 read).
func parseDevices(body []byte) ([]Device, error) {
	var env struct {
		Devices []struct {
			ID           idWrapper `xml:"Id"`
			Manufacturer string    `xml:"Manufacturer"`
			Model        string    `xml:"Model"`
		} `xml:"Body>GetDevicesResponse>GetDevicesResult>Device"`
	}
	if err := xml.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	out := make([]Device, len(env.Devices))
	for i, d := range env.Devices {
		out[i] = Device{ID: d.ID.Value, Manufacturer: d.Manufacturer, Model: d.Model}
	}
	return out, nil
}

// GetMyDevices reads the account's devices (DeviceManager.GetDevices, keyed by the device ids
// from the GetMyHousehold bootstrap) for import and drift inspection. The live call is gated
// inside soapCall (refuses unless AllowLive).
func (c *Client) GetMyDevices() ([]Device, error) {
	h, err := c.household()
	if err != nil {
		return nil, err
	}
	body, err := buildGetDevicesRequest(h.DeviceIDs)
	if err != nil {
		return nil, err
	}
	resp, err := c.soapCall(EndpointDeviceManager, ActionGetDevices, body)
	if err != nil {
		return nil, err
	}
	return parseDevices(resp)
}

// stripNSPrefix drops a leading XML qualified-name prefix ("a:ButtonCommandAction" ->
// "ButtonCommandAction"), used to normalize an xsi:type discriminator to its local name.
func stripNSPrefix(s string) string {
	if i := strings.LastIndex(s, ":"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// parseButtonMaps extracts the editable button-binding surface from a GetButtonMaps response
// (validated live). Maps and buttons are polymorphic (AbstractButtonMap{Device,Activity} /
// AbstractRemoteButton{Hard,Soft}); the button's primary-press binding is ButtonAction (its
// subtype, e.g. ButtonCommandAction, comes from the xsi:type discriminator). Each id is the
// Id{Value} wrapper; the button is keyed by FunctionGroupType + ButtonKey.
func parseButtonMaps(body []byte) ([]ButtonMap, error) {
	var env struct {
		Maps []struct {
			// On a default device map: ButtonMapId nil, ButtonMapIdentifier="device_NNN". A saved
			// user override is the inverse — ButtonMapId persisted, ButtonMapIdentifier nil. The
			// override's ButtonMapId is what RestoreToDefaultButtonMaps keys on.
			Identifier  string    `xml:"ButtonMapIdentifier"`
			ButtonMapID idWrapper `xml:"ButtonMapId"`
			SurfaceID   string    `xml:"SurfaceId"`
			DeviceID    idWrapper `xml:"DeviceId"`
			ActivityID  idWrapper `xml:"ActivityId"` // present on ActivityButtonMap only
			Buttons     struct {
				Button []struct {
					Group  string `xml:"FunctionGroupType"`
					Key    string `xml:"ButtonKey"`
					Action struct {
						Type     string    `xml:"http://www.w3.org/2001/XMLSchema-instance type,attr"`
						DeviceID idWrapper `xml:"DeviceId"`
						Command  string    `xml:"CommandName"`
					} `xml:"ButtonAction"`
				} `xml:"AbstractRemoteButton"`
			} `xml:"Buttons"`
		} `xml:"Body>GetButtonMapsResponse>GetButtonMapsResult>AbstractButtonMap"`
	}
	if err := xml.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	out := make([]ButtonMap, len(env.Maps))
	for i, m := range env.Maps {
		bm := ButtonMap{ID: m.Identifier, ButtonMapID: m.ButtonMapID.Value, ActivityID: m.ActivityID.Value, DeviceID: m.DeviceID.Value, SurfaceID: m.SurfaceID}
		for _, b := range m.Buttons.Button {
			bm.Buttons = append(bm.Buttons, RemoteButton{
				Group: b.Group,
				Name:  b.Key,
				Action: ButtonAction{
					Type:     stripNSPrefix(b.Action.Type),
					DeviceID: b.Action.DeviceID.Value,
					Command:  b.Action.Command,
				},
			})
		}
		out[i] = bm
	}
	return out, nil
}

// GetButtonMaps reads the account's button maps (UserButtonMappingManager.GetButtonMaps, keyed
// by the device ids + skin/account/surface from the GetMyHousehold bootstrap) for import +
// drift inspection and as the read half of the pull-modify-save write path. The live call is
// gated inside soapCall (refuses unless AllowLive).
func (c *Client) GetButtonMaps() ([]ButtonMap, error) {
	resp, err := c.getButtonMapsRaw()
	if err != nil {
		return nil, err
	}
	return parseButtonMaps(resp)
}

// getButtonMapsRaw returns the raw GetButtonMaps SOAP response — the full-fidelity source the
// write path edits and reposts (the parsed DTOs are lossy, so writes must use the raw bytes).
func (c *Client) getButtonMapsRaw() ([]byte, error) {
	h, err := c.household()
	if err != nil {
		return nil, err
	}
	body, err := buildGetButtonMapsRequest(h.DeviceIDs, h.SkinID, h.AccountID, h.SurfaceID)
	if err != nil {
		return nil, err
	}
	return c.soapCall(EndpointButtonMapping, ActionGetButtonMaps, body)
}

// GetActivities reads the account's activities (UserAccountDirector.SimpleGetActivities,
// account-scoped via the memoized GetMyHousehold bootstrap) for import and drift inspection.
// The live call is gated inside soapCall (refuses unless AllowLive).
func (c *Client) GetActivities() ([]Activity, error) {
	resp, err := c.getActivitiesRaw()
	if err != nil {
		return nil, err
	}
	return parseActivities(resp)
}

// getActivitiesRaw returns the raw SimpleGetActivities response — the full-fidelity source the
// activity write path edits and reposts.
func (c *Client) getActivitiesRaw() ([]byte, error) {
	h, err := c.household()
	if err != nil {
		return nil, err
	}
	body, err := buildSimpleGetActivitiesRequest(h.AccountID)
	if err != nil {
		return nil, err
	}
	return c.soapCall(EndpointUserAccountDirector, ActionSimpleGetActivities, body)
}
