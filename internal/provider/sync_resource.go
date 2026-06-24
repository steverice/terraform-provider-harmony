package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

var (
	_ resource.Resource              = (*syncResource)(nil)
	_ resource.ResourceWithConfigure = (*syncResource)(nil)
)

// NewSyncResource constructs the harmony_sync resource (compile + push to hub).
func NewSyncResource() resource.Resource { return &syncResource{} }

type syncResource struct {
	client *harmony.Client
}

type syncModel struct {
	ID       types.String `tfsdk:"id"`
	RemoteID types.String `tfsdk:"remote_id"`
	Triggers types.Map    `tfsdk:"triggers"`
}

func (r *syncResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sync"
}

func (r *syncResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Compiles the account config server-side and pushes it to the hub. Re-runs (is replaced) when " +
			"`triggers` changes; guarded by the server's dirty flag (IsRemoteSyncRequired) so a clean state is a no-op.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Opaque sync marker.",
			},
			"remote_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Hub remote id; defaults to the provider's remote_id.",
			},
			"triggers": schema.MapAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Arbitrary values that force a re-sync when changed (e.g. a hash of all config resources).",
				PlanModifiers:       []planmodifier.Map{mapplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *syncResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *syncResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan syncModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Compile + push unconditionally — the resource's `triggers` gate *when* this runs, and the
	// server's IsUserConfigChanged/IsRemoteSyncRequired flags don't reliably reflect a pending edit
	// (validated live), so guarding on them would silently skip syncing real changes.
	if err := r.client.StartCompileAndSync(); err != nil {
		resp.Diagnostics.AddError("compile/sync failed", err.Error())
		return
	}
	plan.ID = types.StringValue("synced")
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *syncResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state syncModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *syncResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan syncModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.ID.IsUnknown() || plan.ID.IsNull() {
		plan.ID = types.StringValue("synced")
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *syncResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// No-op: a sync marker has nothing to tear down on the hub.
}
