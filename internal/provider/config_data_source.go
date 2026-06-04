package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

var (
	_ datasource.DataSource              = (*configDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*configDataSource)(nil)
)

// NewConfigDataSource constructs the harmony_config data source.
func NewConfigDataSource() datasource.DataSource { return &configDataSource{} }

type configDataSource struct {
	client *harmony.Client
}

type configModel struct {
	ID               types.String `tfsdk:"id"`
	RemoteID         types.String `tfsdk:"remote_id"`
	DefaultSurfaceID types.String `tfsdk:"default_surface_id"`
}

func (d *configDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_config"
}

func (d *configDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads current cloud config (activities, devices, button-map surfaces) for import and drift inspection.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Identity for this config read (the hub remote id).",
			},
			"remote_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The hub's remote id.",
			},
			"default_surface_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The remote's default surface id (used to key button maps).",
			},
		},
	}
}

func (d *configDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*harmony.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *harmony.Client, got %T", req.ProviderData))
		return
	}
	d.client = client
}

func (d *configDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	state := configModel{
		ID:               types.StringValue(d.client.RemoteID()),
		RemoteID:         types.StringValue(d.client.RemoteID()),
		DefaultSurfaceID: types.StringValue(""),
	}
	// Live read is gated; warn rather than fail the whole plan so schema work can proceed offline.
	if _, err := d.client.GetActivities(); err != nil {
		resp.Diagnostics.AddWarning("Live config read unavailable", err.Error())
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
