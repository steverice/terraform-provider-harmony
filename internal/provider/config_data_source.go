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
	ID        types.String `tfsdk:"id"`
	AccountID types.String `tfsdk:"account_id"`
	RemoteID  types.String `tfsdk:"remote_id"`
	SkinID    types.String `tfsdk:"skin_id"`
	SurfaceID types.String `tfsdk:"surface_id"`
}

func (d *configDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_config"
}

func (d *configDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads the account's bootstrap ids (account, remote, skin, surface) from the MyHarmony " +
			"household. These scope every other resource, so the remote/surface ids no longer need to be hand-set.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Identity for this config read (the hub remote id).",
			},
			"account_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The MyHarmony account id (scopes activities/devices/button maps).",
			},
			"remote_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The hub's remote id.",
			},
			"skin_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The remote's skin id (product type).",
			},
			"surface_id": schema.StringAttribute{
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
	h, err := d.client.GetHousehold()
	if err != nil {
		// Live read is gated/unavailable; warn rather than fail the whole plan so offline work
		// (formatting, schema validation) can proceed. Computed ids are left unknown/empty.
		resp.Diagnostics.AddWarning("Live config read unavailable", err.Error())
		state := configModel{ID: types.StringValue(d.client.RemoteID())}
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	state := configModel{
		ID:        types.StringValue(h.RemoteID),
		AccountID: types.StringValue(h.AccountID),
		RemoteID:  types.StringValue(h.RemoteID),
		SkinID:    types.StringValue(h.SkinID),
		SurfaceID: types.StringValue(h.SurfaceID),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
