package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

func intPtr(i int) *int { return &i }

func TestApplyActivity(t *testing.T) {
	// Carry-through (like button maps): only roles the config manages are refreshed from live;
	// unmanaged live roles are NOT added, so an activity managing just name/order shows no role drift.
	m := &activityModel{
		ID: types.StringValue("30278677"),
		Roles: []roleModel{{
			Type:          types.StringValue("DisplayActivityRole"),
			Device:        types.StringValue("00000000"), // stale -> refreshed
			SelectedInput: types.StringValue("00000000"), // managed (set) -> refreshed
			PowerOnOrder:  types.Int64Value(9),           // managed -> refreshed
			// PowerOffOrder left null -> unmanaged, must stay null (field-level carry-through)
		}},
	}
	applyActivity(m, harmony.Activity{
		ID: "30278677", Name: "Watch TV", Order: 2,
		Roles: []harmony.ActivityRole{
			{Type: "DisplayActivityRole", DeviceID: "46091043", SelectedInput: "117337871", PowerOnOrder: intPtr(1), PowerOffOrder: intPtr(5)},
			{Type: "VolumeActivityRole", DeviceID: "50153037"}, // unmanaged role -> not added
		},
	})

	if m.Name.ValueString() != "Watch TV" || m.Order.ValueInt64() != 2 {
		t.Errorf("name/order = %q/%d, want Watch TV/2", m.Name.ValueString(), m.Order.ValueInt64())
	}
	if len(m.Roles) != 1 {
		t.Fatalf("carry-through: managed roles should stay 1 (unmanaged VolumeActivityRole not added), got %d", len(m.Roles))
	}
	if m.Roles[0].Device.ValueString() != "46091043" || m.Roles[0].SelectedInput.ValueString() != "117337871" || m.Roles[0].PowerOnOrder.ValueInt64() != 1 {
		t.Errorf("managed role fields not refreshed from live: %+v", m.Roles[0])
	}
	if !m.Roles[0].PowerOffOrder.IsNull() {
		t.Errorf("unmanaged PowerOffOrder should stay null (field carry-through), got %v", m.Roles[0].PowerOffOrder)
	}
}

// TestApplyActivityNoRoles: an activity managing only name/order tracks no roles, so the live
// roles are carried through untouched (no perpetual plan diff against unmanaged roles).
func TestApplyActivityNoRoles(t *testing.T) {
	m := &activityModel{ID: types.StringValue("1")}
	applyActivity(m, harmony.Activity{
		ID: "1", Name: "X", Order: 0,
		Roles: []harmony.ActivityRole{{Type: "DisplayActivityRole", DeviceID: "9"}},
	})
	if len(m.Roles) != 0 {
		t.Errorf("no managed roles -> none added (carry-through), got %d", len(m.Roles))
	}
}

func TestApplyButtonMap(t *testing.T) {
	m := &buttonMapModel{
		DeviceID: types.StringValue("46091040"),
		Buttons: []buttonModel{
			{Group: types.StringValue("Default"), Name: types.StringValue("Menu")},
			{Group: types.StringValue("Default"), Name: types.StringValue("Exit")},
		},
	}
	applyButtonMap(m, harmony.ButtonMap{
		ID: "device_46091040", DeviceID: "46091040",
		Buttons: []harmony.RemoteButton{
			{Group: "Default", Name: "Menu", Action: harmony.ButtonAction{DeviceID: "46091040", Command: "Menu"}},
			{Group: "Default", Name: "Exit", Action: harmony.ButtonAction{DeviceID: "46091040", Command: "Clear"}},
			{Group: "Numeric", Name: "One", Action: harmony.ButtonAction{DeviceID: "46091040", Command: "1"}}, // unmanaged -> ignored
		},
	})

	if m.ID.ValueString() != "device_46091040" {
		t.Errorf("id = %q, want device_46091040", m.ID.ValueString())
	}
	if m.Buttons[0].Command.ValueString() != "Menu" || m.Buttons[1].Command.ValueString() != "Clear" {
		t.Errorf("commands = %q/%q, want Menu/Clear", m.Buttons[0].Command.ValueString(), m.Buttons[1].Command.ValueString())
	}
	if len(m.Buttons) != 2 {
		t.Errorf("managed buttons should stay 2 (unmanaged not added), got %d", len(m.Buttons))
	}
}

func TestFindActivityAndButtonMap(t *testing.T) {
	acts := []harmony.Activity{{ID: "1"}, {ID: "2"}}
	if _, ok := findActivity(acts, "2"); !ok {
		t.Error("findActivity should find id 2")
	}
	if _, ok := findActivity(acts, "9"); ok {
		t.Error("findActivity should miss id 9")
	}
	maps := []harmony.ButtonMap{{DeviceID: "d1"}, {ActivityID: "a1"}}
	if _, ok := findButtonMap(maps, "", "d1"); !ok {
		t.Error("findButtonMap should match device d1")
	}
	if _, ok := findButtonMap(maps, "a1", ""); !ok {
		t.Error("findButtonMap should match activity a1")
	}
	if _, ok := findButtonMap(maps, "", "zz"); ok {
		t.Error("findButtonMap should miss device zz")
	}
}
