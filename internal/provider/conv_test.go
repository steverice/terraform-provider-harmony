package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

func intPtr(i int) *int { return &i }

func TestApplyActivity(t *testing.T) {
	m := &activityModel{ID: types.StringValue("30278677")}
	applyActivity(m, harmony.Activity{
		ID: "30278677", Name: "Watch TV", Order: 2,
		Roles: []harmony.ActivityRole{
			{Type: "DisplayActivityRole", DeviceID: "46091043", SelectedInput: "117337871", PowerOnOrder: intPtr(1)},
			{Type: "VolumeActivityRole", DeviceID: "50153037"}, // no input / power orders -> null
		},
	})

	if m.Name.ValueString() != "Watch TV" || m.Order.ValueInt64() != 2 {
		t.Errorf("name/order = %q/%d, want Watch TV/2", m.Name.ValueString(), m.Order.ValueInt64())
	}
	if len(m.Roles) != 2 {
		t.Fatalf("roles = %d, want 2", len(m.Roles))
	}
	if m.Roles[0].Type.ValueString() != "DisplayActivityRole" || m.Roles[0].Device.ValueString() != "46091043" ||
		m.Roles[0].SelectedInput.ValueString() != "117337871" || m.Roles[0].PowerOnOrder.ValueInt64() != 1 {
		t.Errorf("role[0] = %+v", m.Roles[0])
	}
	if !m.Roles[1].SelectedInput.IsNull() || !m.Roles[1].PowerOnOrder.IsNull() {
		t.Errorf("role[1] empty input / nil power order should map to null, got %+v", m.Roles[1])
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
