package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

// optStr maps a possibly-empty cloud string to a TF value: empty -> null (so a field the user
// did not set in config doesn't show a perpetual diff against an absent cloud value).
func optStr(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

// optInt maps a possibly-nil cloud *int to a TF value: nil -> null.
func optInt(p *int) types.Int64 {
	if p == nil {
		return types.Int64Null()
	}
	return types.Int64Value(int64(*p))
}

// applyActivity refreshes a TF activity model from the cloud activity (Read/drift): name and
// order are set to the live values. Roles are carried through like button maps — only the roles
// the config manages (matched by role Type) are refreshed from live; unmanaged live roles are not
// added, so an activity managing just name/order shows no perpetual role diff.
func applyActivity(m *activityModel, a harmony.Activity) {
	m.Name = optStr(a.Name)
	m.Order = types.Int64Value(int64(a.Order))
	for i := range m.Roles {
		for _, role := range a.Roles {
			if role.Type != m.Roles[i].Type.ValueString() {
				continue
			}
			// Device is required (always managed); the optional fields carry through — only the
			// ones the config sets are refreshed, so an unset field doesn't show a perpetual diff.
			m.Roles[i].Device = types.StringValue(role.DeviceID)
			if !m.Roles[i].SelectedInput.IsNull() {
				m.Roles[i].SelectedInput = optStr(role.SelectedInput)
			}
			if !m.Roles[i].PowerOnOrder.IsNull() {
				m.Roles[i].PowerOnOrder = optInt(role.PowerOnOrder)
			}
			if !m.Roles[i].PowerOffOrder.IsNull() {
				m.Roles[i].PowerOffOrder = optInt(role.PowerOffOrder)
			}
			break
		}
	}
}

// applyButtonMap refreshes the managed buttons of a TF button-map model from the cloud map
// (Read/drift): pull-modify-save means only the buttons the config lists are tracked, so each
// managed (group, name) binding is updated to its live target device + command.
func applyButtonMap(m *buttonMapModel, bm harmony.ButtonMap) {
	if bm.ID != "" {
		m.ID = types.StringValue(bm.ID)
	}
	for i := range m.Buttons {
		for _, cb := range bm.Buttons {
			if cb.Group == m.Buttons[i].Group.ValueString() && cb.Name == m.Buttons[i].Name.ValueString() {
				m.Buttons[i].Device = types.StringValue(cb.Action.DeviceID)
				m.Buttons[i].Command = types.StringValue(cb.Action.Command)
				break
			}
		}
	}
}

// findActivity returns the activity with the given id, or false if it is gone from the cloud.
func findActivity(acts []harmony.Activity, id string) (harmony.Activity, bool) {
	for _, a := range acts {
		if a.ID == id {
			return a, true
		}
	}
	return harmony.Activity{}, false
}

// findButtonMap returns the button map for the given activity or device id (whichever the
// resource is keyed by), or false if absent.
func findButtonMap(maps []harmony.ButtonMap, activityID, deviceID string) (harmony.ButtonMap, bool) {
	for _, bm := range maps {
		if activityID != "" && bm.ActivityID == activityID {
			return bm, true
		}
		if deviceID != "" && bm.DeviceID == deviceID {
			return bm, true
		}
	}
	return harmony.ButtonMap{}, false
}
