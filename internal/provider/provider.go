package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

var _ provider.Provider = (*harmonyProvider)(nil)

type harmonyProvider struct {
	version string
}

// New returns a provider factory for the given version.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &harmonyProvider{version: version}
	}
}

type providerModel struct {
	Email       types.String `tfsdk:"email"`
	Password    types.String `tfsdk:"password"`
	RemoteID    types.String `tfsdk:"remote_id"`
	HubIP       types.String `tfsdk:"hub_ip"`
	BaseURL     types.String `tfsdk:"base_url"`
	AllowLive   types.Bool   `tfsdk:"allow_live"`
	AllowWrites types.Bool   `tfsdk:"allow_writes"`
}

func (p *harmonyProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "harmony"
	resp.Version = p.version
}

func (p *harmonyProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage an existing Logitech Harmony Hub configuration via the owner's own MyHarmony cloud account.",
		Attributes: map[string]schema.Attribute{
			"email": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "MyHarmony account email. Falls back to `HARMONY_EMAIL`.",
			},
			"password": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "MyHarmony account password. Falls back to `HARMONY_PASSWORD`.",
			},
			"remote_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The hub's remote id (see the `harmony_config` data source). Falls back to `HARMONY_REMOTE_ID`.",
			},
			"hub_ip": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Hub LAN IP, used only for read-only local verification after a sync. Falls back to `HARMONY_HUB_IP`.",
			},
			"base_url": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "MyHarmony services base URL. Defaults to `https://svcs.myharmony.com`.",
			},
			"allow_live": schema.BoolAttribute{
				Optional: true,
				MarkdownDescription: "Read gate. Must be true (or `HARMONY_ALLOW_LIVE=1`) before the provider makes any live cloud call, including the non-destructive read/refresh ops. " +
					"`allow_writes` implies this. Default false.",
			},
			"allow_writes": schema.BoolAttribute{
				Optional: true,
				MarkdownDescription: "Write gate. Must be true (or `HARMONY_ALLOW_WRITES=1`) before the provider will make a mutating cloud call (`Save*`, compile/sync). " +
					"Implies `allow_live`. Default false so a stray `plan`/`apply` cannot touch a precious, un-rebuildable hub. Take a config backup (`runbooks/pre-apply-backup.md`) before enabling.",
			},
		},
	}
}

func (p *harmonyProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pick := func(v types.String, env string) string {
		if !v.IsNull() && !v.IsUnknown() && v.ValueString() != "" {
			return v.ValueString()
		}
		return os.Getenv(env)
	}

	allowWrites := (!cfg.AllowWrites.IsNull() && cfg.AllowWrites.ValueBool()) || os.Getenv("HARMONY_ALLOW_WRITES") == "1"
	// Writes imply live; the read gate can also be set on its own for a read-only validation pass.
	allowLive := allowWrites || (!cfg.AllowLive.IsNull() && cfg.AllowLive.ValueBool()) || os.Getenv("HARMONY_ALLOW_LIVE") == "1"

	client := harmony.NewClient(harmony.Config{
		Email:       pick(cfg.Email, "HARMONY_EMAIL"),
		Password:    pick(cfg.Password, "HARMONY_PASSWORD"),
		RemoteID:    pick(cfg.RemoteID, "HARMONY_REMOTE_ID"),
		HubIP:       pick(cfg.HubIP, "HARMONY_HUB_IP"),
		BaseURL:     pick(cfg.BaseURL, "HARMONY_BASE_URL"),
		Locale:      os.Getenv("HARMONY_LOCALE"), // localeId for StartCompileWithLocale; defaults to en-US
		AllowLive:   allowLive,
		AllowWrites: allowWrites,
	})

	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *harmonyProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewActivityResource,
		NewButtonMapResource,
		NewSyncResource,
	}
}

func (p *harmonyProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewConfigDataSource,
	}
}
