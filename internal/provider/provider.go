/*
 * Copyright 2026 Jonas Kaninda
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

package provider

import (
	"context"
	"os"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var _ provider.Provider = (*miabiProvider)(nil)

type miabiProvider struct {
	version string
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &miabiProvider{version: version}
	}
}

func (p *miabiProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "miabi"
	resp.Version = p.version
}

type providerModel struct {
	Server    types.String `tfsdk:"server"`
	Token     types.String `tfsdk:"token"`
	Workspace types.String `tfsdk:"workspace"`
}

func (p *miabiProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the resources of a [Miabi](https://miabi.io) workspace: applications, " +
			"routes, databases, volumes, secrets and more. Configure it with the server address and an API key.",
		Attributes: map[string]schema.Attribute{
			// Named after the CLI's --server / MIABI_SERVER so both tools address a control plane the same way.
			"server": schema.StringAttribute{
				MarkdownDescription: "Base URL of the Miabi server, e.g. `https://miabi.example.com`. " +
					"May also be set with the `MIABI_SERVER` environment variable.",
				Optional: true,
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "Miabi API key with the `write` and `deploy` scopes (`deploy` covers deploying " +
					"and stopping apps and databases). Prefer the `MIABI_TOKEN` environment variable so the key is " +
					"never written to configuration.",
				Optional:  true,
				Sensitive: true,
			},
			"workspace": schema.StringAttribute{
				MarkdownDescription: "Workspace to manage: a slug, numeric id, or uid. The literal " +
					"`current` (the default) resolves to the workspace the token is bound to. May also " +
					"be set with the `MIABI_WORKSPACE` environment variable.",
				Optional: true,
			},
		},
	}
}

func (p *miabiProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for _, f := range []struct {
		attr string
		v    types.String
	}{{"server", cfg.Server}, {"token", cfg.Token}, {"workspace", cfg.Workspace}} {
		if attr := f.attr; f.v.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(attr),
				"Provider "+attr+" not known until apply",
				"The provider must reach Miabi while planning, so `"+attr+"` cannot come from a resource created in the same run. "+
					"Use a variable, a literal or the matching MIABI_ environment variable, or apply the resource that produces it first.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	// Config wins over environment (the recommended path for the token); an empty workspace means "current".
	server := firstNonEmpty(stringValue(cfg.Server), os.Getenv("MIABI_SERVER"))
	token := firstNonEmpty(stringValue(cfg.Token), os.Getenv("MIABI_TOKEN"))
	workspace := firstNonEmpty(stringValue(cfg.Workspace), os.Getenv("MIABI_WORKSPACE"), "current")

	if server == "" {
		resp.Diagnostics.AddAttributeError(path.Root("server"),
			"Missing Miabi server address",
			"Set the provider `server` argument or the MIABI_SERVER environment variable.")
	}
	if token == "" {
		resp.Diagnostics.AddAttributeError(path.Root("token"),
			"Missing Miabi API token",
			"Set the provider `token` argument or the MIABI_TOKEN environment variable.")
	}
	if resp.Diagnostics.HasError() {
		return
	}

	client.Version = p.version
	c, err := client.New(ctx, client.Config{Server: server, Token: token, Workspace: workspace})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Miabi API client", err.Error())
		return
	}

	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *miabiProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewVolumeResource,
		NewSecretResource,
		NewRegistryResource,
		NewDatabaseInstanceResource,
		NewDatabaseResource,
		NewDatabaseLinkResource,
		NewCronJobResource,
		NewJobResource,
		NewApplicationResource,
		NewMiddlewareResource,
		NewRouteResource,
		NewStackResource,
		NewGitRepositoryResource,
		NewCertificateResource,
		NewDomainCertificateResource,
	}
}

func (p *miabiProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewWorkspaceDataSource,
		NewApplicationDataSource,
		NewDatabaseInstanceDataSource,
		NewVolumeDataSource,
		NewSecretDataSource,
		NewMiddlewareDataSource,
		NewCertificateDataSource,
	}
}

func stringValue(s types.String) string {
	if s.IsNull() || s.IsUnknown() {
		return ""
	}
	return strings.TrimSpace(s.ValueString())
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
