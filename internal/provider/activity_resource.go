package provider

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

var (
	_ resource.Resource                = (*activityResource)(nil)
	_ resource.ResourceWithConfigure   = (*activityResource)(nil)
	_ resource.ResourceWithImportState = (*activityResource)(nil)
)

// NewActivityResource constructs the harmony_activity resource.
func NewActivityResource() resource.Resource { return &activityResource{} }

type activityResource struct {
	client *harmony.Client
}

type activityModel struct {
	ID    types.String `tfsdk:"id"`
	Name  types.String `tfsdk:"name"`
	Order types.Int64  `tfsdk:"order"`
	Roles []roleModel  `tfsdk:"role"`
}

type roleModel struct {
	Type          types.String `tfsdk:"type"`
	Device        types.String `tfsdk:"device"`
	SelectedInput types.String `tfsdk:"selected_input"`
	PowerOnOrder  types.Int64  `tfsdk:"power_on_order"`
	PowerOffOrder types.Int64  `tfsdk:"power_off_order"`
}

func (r *activityResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_activity"
}

func (r *activityResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An existing Harmony activity, managed by id. v1 covers rename, reorder, and role " +
			"(device + input) retargeting; enter/leave action sequencing lands in a later pass.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The existing activity's cloud id (ActivityId).",
			},
			"name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Activity display name.",
			},
			"order": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Position in the activity list (ActivityOrder).",
			},
		},
		Blocks: map[string]schema.Block{
			"role": schema.ListNestedBlock{
				MarkdownDescription: "A device's role in this activity (which device + input drives display/volume/etc.).",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Role subtype, e.g. DisplayActivityRole, VolumeActivityRole, PowerInputActivityRole.",
						},
						"device": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Device id filling this role.",
						},
						"selected_input": schema.StringAttribute{
							Optional:            true,
							MarkdownDescription: "Input selected on that device for this activity.",
						},
						"power_on_order": schema.Int64Attribute{
							Optional:            true,
							MarkdownDescription: "Power-on sequence order.",
						},
						"power_off_order": schema.Int64Attribute{
							Optional:            true,
							MarkdownDescription: "Power-off sequence order.",
						},
					},
				},
			},
		},
	}
}

func (r *activityResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *activityResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan activityModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.writeActivity(plan); err != nil {
		resp.Diagnostics.AddError("activity write failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *activityResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state activityModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	acts, err := r.client.GetActivities()
	if err != nil {
		// Live read gated/unavailable — keep prior state rather than fail the refresh.
		resp.Diagnostics.AddWarning("GetActivities unavailable", err.Error())
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	a, ok := findActivity(acts, state.ID.ValueString())
	if !ok {
		resp.State.RemoveResource(ctx) // activity gone from the hub
		return
	}
	applyActivity(&state, a)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *activityResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan activityModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.writeActivity(plan); err != nil {
		resp.Diagnostics.AddError("activity write failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *activityResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Un-manage only: dropping the resource leaves the activity intact on the hub.
	// ResetActivitiesToDefault would be the destructive alternative; not wired.
}

func (r *activityResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// writeActivity persists the managed activity fields via the full-fidelity raw round-trip
// (UpdateActivity), not the lossy DTO: the top-level Name/order plus any managed roles (device,
// selected input, power orders). Each role's optional fields are sent only when set in config.
func (r *activityResource) writeActivity(m activityModel) error {
	edits := harmony.ActivityEdit{}
	if !m.Name.IsNull() && !m.Name.IsUnknown() {
		edits["Name"] = m.Name.ValueString()
	}
	if !m.Order.IsNull() && !m.Order.IsUnknown() {
		edits["ActivityOrder"] = strconv.FormatInt(m.Order.ValueInt64(), 10)
	}
	roles := make([]harmony.RoleEdit, 0, len(m.Roles))
	for _, role := range m.Roles {
		re := harmony.RoleEdit{Type: role.Type.ValueString(), Device: role.Device.ValueString()}
		if !role.SelectedInput.IsNull() && !role.SelectedInput.IsUnknown() {
			re.SelectedInput = role.SelectedInput.ValueString()
		}
		if !role.PowerOnOrder.IsNull() && !role.PowerOnOrder.IsUnknown() {
			v := int(role.PowerOnOrder.ValueInt64())
			re.PowerOnOrder = &v
		}
		if !role.PowerOffOrder.IsNull() && !role.PowerOffOrder.IsUnknown() {
			v := int(role.PowerOffOrder.ValueInt64())
			re.PowerOffOrder = &v
		}
		roles = append(roles, re)
	}
	if len(edits) == 0 && len(roles) == 0 {
		return nil // nothing to write
	}
	return r.client.UpdateActivity(m.ID.ValueString(), edits, roles...)
}
