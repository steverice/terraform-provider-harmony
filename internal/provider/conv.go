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

// applyActivity refreshes a TF activity model from the cloud activity (Read/drift): name,
// order, and the roles are set to the live values so a plan diffs config against reality.
func applyActivity(m *activityModel, a harmony.Activity) {
	m.Name = optStr(a.Name)
	m.Order = types.Int64Value(int64(a.Order))
	m.Roles = nil
	for _, role := range a.Roles {
		m.Roles = append(m.Roles, roleModel{
			Type:          types.StringValue(role.Type),
			Device:        types.StringValue(role.DeviceID),
			SelectedInput: optStr(role.SelectedInput),
			PowerOnOrder:  optInt(role.PowerOnOrder),
			PowerOffOrder: optInt(role.PowerOffOrder),
		})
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
