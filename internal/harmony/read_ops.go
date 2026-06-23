package harmony

import (
	"encoding/xml"
	"strings"
)

// Read ops pull the cloud-canonical config for import + drift detection. Response parsing
// matches on XML local names (ignoring namespace prefixes) and tolerates unknown elements,
// so it is robust to namespace details and to fields the provider does not model. The
// specific member element names below are best-derived from the local config dump + the
// DataContract conventions and are flagged for live validation at PoC time (design spec §7);
// a wrong guess parses as a zero value rather than an error, so confirm against a live read.

// parseActivities extracts the editable activity surface (id, name, order) from a
// GetActivities response. Roles are parsed by parseActivityRoles in a later pass.
func parseActivities(body []byte) ([]Activity, error) {
	var env struct {
		Activities []struct {
			ID    string `xml:"Id"`
			Name  string `xml:"Name"`
			Order int    `xml:"ActivityOrder"`
		} `xml:"Body>GetActivitiesResponse>GetActivitiesResult>Activity"`
	}
	if err := xml.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	out := make([]Activity, len(env.Activities))
	for i, a := range env.Activities {
		out[i] = Activity{ID: a.ID, Name: a.Name, Order: a.Order}
	}
	return out, nil
}

// parseDevices extracts the account's devices (id, manufacturer, model) from a GetMyDevices
// response. Per-device command sets are fetched separately via GetCommands (not in v1 read).
func parseDevices(body []byte) ([]Device, error) {
	var env struct {
		Devices []struct {
			ID           string `xml:"Id"`
			Manufacturer string `xml:"Manufacturer"`
			Model        string `xml:"Model"`
		} `xml:"Body>GetMyDevicesResponse>GetMyDevicesResult>Device"`
	}
	if err := xml.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	out := make([]Device, len(env.Devices))
	for i, d := range env.Devices {
		out[i] = Device{ID: d.ID, Manufacturer: d.Manufacturer, Model: d.Model}
	}
	return out, nil
}

// GetMyDevices reads the account's devices (DeviceManager.GetMyDevices) for import and drift
// inspection. The live call is gated inside soapCall (refuses unless AllowLive).
func (c *Client) GetMyDevices() ([]Device, error) {
	body, err := buildEmptyRequest("GetMyDevices")
	if err != nil {
		return nil, err
	}
	resp, err := c.soapCall(EndpointDeviceManager, ActionGetMyDevices, body)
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

// parseButtonMaps extracts the editable button-binding surface from a GetButtonMaps response.
// Maps and buttons are polymorphic (AbstractButtonMap / AbstractRemoteButton with xsi:type
// subtypes); the action subtype is normalized from its xsi:type to a local name. Element
// names (FunctionGroup, the collection item names, the Action nesting) are best-derived and
// flagged for live validation at PoC time (design spec §7).
func parseButtonMaps(body []byte) ([]ButtonMap, error) {
	var env struct {
		Maps []struct {
			ID         string `xml:"Id"`
			ActivityID string `xml:"ActivityId"`
			DeviceID   string `xml:"DeviceId"`
			SurfaceID  string `xml:"SurfaceId"`
			Buttons    []struct {
				Group  string `xml:"FunctionGroup"`
				Name   string `xml:"Name"`
				Action struct {
					Type     string `xml:"http://www.w3.org/2001/XMLSchema-instance type,attr"`
					DeviceID string `xml:"DeviceId"`
					Command  string `xml:"Command"`
				} `xml:"Action"`
			} `xml:"Buttons>AbstractRemoteButton"`
		} `xml:"Body>GetButtonMapsResponse>GetButtonMapsResult>AbstractButtonMap"`
	}
	if err := xml.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	out := make([]ButtonMap, len(env.Maps))
	for i, m := range env.Maps {
		bm := ButtonMap{ID: m.ID, ActivityID: m.ActivityID, DeviceID: m.DeviceID, SurfaceID: m.SurfaceID}
		for _, b := range m.Buttons {
			bm.Buttons = append(bm.Buttons, RemoteButton{
				Group: b.Group,
				Name:  b.Name,
				Action: ButtonAction{
					Type:     stripNSPrefix(b.Action.Type),
					DeviceID: b.Action.DeviceID,
					Command:  b.Action.Command,
				},
			})
		}
		out[i] = bm
	}
	return out, nil
}

// GetButtonMaps reads the button maps for an activity (UserButtonMappingManager.GetButtonMaps)
// for import + drift inspection and as the read half of the pull-modify-save write path. The
// live call is gated inside soapCall (refuses unless AllowLive).
func (c *Client) GetButtonMaps(activityID string) ([]ButtonMap, error) {
	body, err := buildGetButtonMapsRequest(activityID)
	if err != nil {
		return nil, err
	}
	resp, err := c.soapCall(EndpointButtonMapping, ActionGetButtonMaps, body)
	if err != nil {
		return nil, err
	}
	return parseButtonMaps(resp)
}

// GetActivities reads the account's activities (ActivityManager.GetActivities) for import and
// drift inspection. The live call is gated inside soapCall (refuses unless AllowLive).
func (c *Client) GetActivities() ([]Activity, error) {
	body, err := buildEmptyRequest("GetActivities")
	if err != nil {
		return nil, err
	}
	resp, err := c.soapCall(EndpointActivityManager, ActionGetActivities, body)
	if err != nil {
		return nil, err
	}
	return parseActivities(resp)
}
