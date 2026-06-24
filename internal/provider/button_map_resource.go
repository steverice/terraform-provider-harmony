package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

var (
	_ resource.Resource                     = (*buttonMapResource)(nil)
	_ resource.ResourceWithConfigure        = (*buttonMapResource)(nil)
	_ resource.ResourceWithImportState      = (*buttonMapResource)(nil)
	_ resource.ResourceWithConfigValidators = (*buttonMapResource)(nil)
)

// NewButtonMapResource constructs the harmony_button_map resource.
func NewButtonMapResource() resource.Resource { return &buttonMapResource{} }

type buttonMapResource struct {
	client *harmony.Client
}

type buttonMapModel struct {
	ID         types.String  `tfsdk:"id"`
	ActivityID types.String  `tfsdk:"activity_id"`
	DeviceID   types.String  `tfsdk:"device_id"`
	SurfaceID  types.String  `tfsdk:"surface_id"`
	Buttons    []buttonModel `tfsdk:"button"`
}

type buttonModel struct {
	Group   types.String `tfsdk:"group"`
	Name    types.String `tfsdk:"name"`
	Device  types.String `tfsdk:"device"`
	Command types.String `tfsdk:"command"`
}

func (r *buttonMapResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_button_map"
}

func (r *buttonMapResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A button map for one activity (or device) + surface. Pull-modify-save: buttons not listed " +
			"are carried through from current state, never wiped. v1 models the primary-press device-command case.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Cloud button-map identifier (ButtonMapIdentifier, e.g. `device_46091040`).",
			},
			"activity_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Activity this map belongs to (ActivityButtonMap). Mutually exclusive with device_id.",
			},
			"device_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Device this map belongs to (DeviceButtonMap). Mutually exclusive with activity_id.",
			},
			"surface_id": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Remote surface id (SurfaceId) — used by activity button maps; empty for device maps. " +
					"Typically `data.harmony_config.current.surface_id`.",
			},
		},
		Blocks: map[string]schema.Block{
			"button": schema.ListNestedBlock{
				MarkdownDescription: "A button binding (primary press = a device command).",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"group": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Function group (FunctionGroupType), e.g. ColoredButtons, Volume.",
						},
						"name": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Button name within the group, e.g. Red, VolumeUp.",
						},
						"device": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Target device id the command is sent to.",
						},
						"command": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Command name on the device, e.g. Direct.",
						},
					},
				},
			},
		},
	}
}

func (r *buttonMapResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*harmony.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *harmony.Client, got %T", req.ProviderData))
		return
	}
	r.client = client
}

func (r *buttonMapResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan buttonMapModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.writeButtons(plan); err != nil {
		resp.Diagnostics.AddError("button map write failed", err.Error())
		return
	}
	// A saved device map is keyed by the device id (its ButtonMapIdentifier goes nil).
	plan.ID = types.StringValue("device_" + plan.DeviceID.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *buttonMapResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state buttonMapModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	maps, err := r.client.GetButtonMaps()
	if err != nil {
		// Live read gated/unavailable — keep prior state rather than fail the refresh.
		resp.Diagnostics.AddWarning("GetButtonMaps unavailable", err.Error())
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	bm, ok := findButtonMap(maps, state.ActivityID.ValueString(), state.DeviceID.ValueString())
	if !ok {
		resp.State.RemoveResource(ctx) // map gone from the hub
		return
	}
	applyButtonMap(&state, bm)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *buttonMapResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan buttonMapModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.writeButtons(plan); err != nil {
		resp.Diagnostics.AddError("button map write failed", err.Error())
		return
	}
	// id is Computed, so it is unknown in the update plan — set it (as Create does) before saving,
	// else Terraform errors that a computed value is still unknown after apply.
	plan.ID = types.StringValue("device_" + plan.DeviceID.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *buttonMapResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state buttonMapModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Restore the managed map to its system default: read the current maps, find this map's
	// persisted ButtonMapId (set once it was saved as a user override), and restore it. If the
	// map carries no ButtonMapId it is already at default — nothing to undo.
	maps, err := r.client.GetButtonMaps()
	if err != nil {
		resp.Diagnostics.AddError("button map delete: read failed", err.Error())
		return
	}
	bm, ok := findButtonMap(maps, state.ActivityID.ValueString(), state.DeviceID.ValueString())
	if !ok || bm.ButtonMapID == "" {
		return // already gone / already default — un-manage cleanly
	}
	if err := r.client.RestoreButtonMapsToDefault([]string{bm.ButtonMapID}); err != nil {
		resp.Diagnostics.AddError("button map restore-to-default failed", err.Error())
	}
}

// ConfigValidators enforces that a button map is bound to exactly one of activity_id / device_id —
// the two are mutually exclusive (an ActivityButtonMap vs a DeviceButtonMap) and one is required.
func (r *buttonMapResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(path.MatchRoot("activity_id"), path.MatchRoot("device_id")),
	}
}

// ImportState imports a device button map by its identifier ("device_<deviceId>"): it seeds both
// the id and the device_id so the subsequent Read can locate the map. (Activity button maps are not
// yet importable.)
func (r *buttonMapResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id := req.ID
	deviceID, ok := strings.CutPrefix(id, "device_")
	if !ok || deviceID == "" {
		resp.Diagnostics.AddError(
			"Unsupported import id",
			fmt.Sprintf("button map import id %q must be of the form \"device_<deviceId>\" (e.g. device_46091040)", id),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("device_id"), deviceID)...)
}

// writeButtons persists the managed button bindings via the full-fidelity raw round-trip
// (UpdateButtonCommands), not the lossy DTO. v1 supports device button maps (keyed by device_id),
// the command binding, and cross-device retarget: when a button's `device` differs from the map's
// device_id, the target device id is retargeted too (otherwise only the command is changed).
func (r *buttonMapResource) writeButtons(m buttonMapModel) error {
	deviceID := m.DeviceID.ValueString()
	if deviceID == "" {
		return fmt.Errorf("write requires device_id (activity button-map writes are not yet supported)")
	}
	edits := make([]harmony.ButtonEdit, 0, len(m.Buttons))
	for _, b := range m.Buttons {
		edit := harmony.ButtonEdit{ButtonKey: b.Name.ValueString(), Command: b.Command.ValueString()}
		if target := b.Device.ValueString(); target != "" && target != deviceID {
			edit.Device = target // cross-device retarget (splice the action's target DeviceId)
		}
		edits = append(edits, edit)
	}
	return r.client.UpdateButtonCommands(deviceID, edits)
}
