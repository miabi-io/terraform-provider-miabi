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
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*registryResource)(nil)
	_ resource.ResourceWithConfigure   = (*registryResource)(nil)
	_ resource.ResourceWithImportState = (*registryResource)(nil)
)

func NewRegistryResource() resource.Resource { return &registryResource{} }

type registryResource struct {
	client *client.Client
}

// registryModel's secret is write-only, so rotation is driven by bumping secret_wo_version, not by a diff.
type registryModel struct {
	ID              types.String `tfsdk:"id"`
	UID             types.String `tfsdk:"uid"`
	Name            types.String `tfsdk:"name"`
	Server          types.String `tfsdk:"server"`
	Username        types.String `tfsdk:"username"`
	SecretWO        types.String `tfsdk:"secret_wo"`
	SecretWOVersion types.Int64  `tfsdk:"secret_wo_version"`
	HasSecret       types.Bool   `tfsdk:"has_secret"`
}

func (r *registryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_registry"
}

func (r *registryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A container-registry credential used to pull private images. Reference it from " +
			"`miabi_application.registry_id`. The secret is **write-only**: it is sent to Miabi but never read " +
			"back or stored in Terraform state. To rotate it, change `secret_wo` and bump `secret_wo_version`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Stable numeric registry id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"uid": schema.StringAttribute{
				MarkdownDescription: "Portable registry uid.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Credential name (workspace-scoped handle). Editable in place.",
				Required:            true,
			},
			"server": schema.StringAttribute{
				MarkdownDescription: "Registry host, e.g. `ghcr.io` or `registry.example.com:5000`. " +
					"Omit for Docker Hub (`registry-1.docker.io`). Any scheme is stripped server-side.",
				Optional: true,
				Computed: true,
			},
			"username": schema.StringAttribute{
				MarkdownDescription: "Username the credential authenticates as.",
				Optional:            true,
				Computed:            true,
			},
			"secret_wo": schema.StringAttribute{
				MarkdownDescription: "The password or access token. Write-only: required on create and re-read " +
					"from config whenever `secret_wo_version` changes; never stored in state. " +
					"May instead be a reference to a workspace secret — `\"${{ secrets.NAME }}\"` — in which case " +
					"Miabi reads the value from the vault on every pull and rotating that secret rotates this " +
					"credential (no `secret_wo_version` bump needed).",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
			},
			"secret_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Rotation trigger. Increment this whenever you change `secret_wo` so " +
					"Terraform sends the new value (write-only values are otherwise invisible to the plan).",
				Optional: true,
			},
			"has_secret": schema.BoolAttribute{
				MarkdownDescription: "True when a secret is stored for this credential.",
				Computed:            true,
			},
		},
	}
}

func (r *registryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *registryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan registryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Write-only values live only in the config, never in plan/state.
	var config registryModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.SecretWO.IsNull() || config.SecretWO.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(path.Root("secret_wo"),
			"Missing registry secret", "secret_wo is required when creating a registry credential.")
		return
	}

	reg, err := r.client.CreateRegistry(ctx, client.RegistryCreate{
		Name:     plan.Name.ValueString(),
		Server:   plan.Server.ValueString(),
		Username: plan.Username.ValueString(),
		Secret:   config.SecretWO.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create registry", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, registryToModel(reg, plan.Server, plan.SecretWOVersion))...)
}

func (r *registryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state registryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	reg, err := r.client.GetRegistry(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read registry", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, registryToModel(reg, state.Server, state.SecretWOVersion))...)
}

func (r *registryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state registryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var config registryModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	in := client.RegistryUpdate{
		Name:     plan.Name.ValueString(),
		Server:   plan.Server.ValueString(),
		Username: plan.Username.ValueString(),
	}
	// A blank secret keeps the stored one, so a server/username edit never disturbs the credential.
	if !plan.SecretWOVersion.Equal(state.SecretWOVersion) {
		if config.SecretWO.IsNull() || config.SecretWO.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(path.Root("secret_wo"),
				"Missing registry secret", "secret_wo must be set when secret_wo_version changes (to rotate the credential).")
			return
		}
		in.Secret = config.SecretWO.ValueString()
	}

	reg, err := r.client.UpdateRegistry(ctx, id, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update registry", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, registryToModel(reg, plan.Server, plan.SecretWOVersion))...)
}

func (r *registryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state registryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteRegistry(ctx, id); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Unable to delete registry", err.Error())
	}
}

func (r *registryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindRegistry, req, resp)
}

func registryToModel(reg *client.Registry, prior types.String, secretWOVersion types.Int64) registryModel {
	return registryModel{
		ID:              types.StringValue(uintToString(reg.ID)),
		UID:             types.StringValue(reg.UID),
		Name:            types.StringValue(reg.Name),
		Server:          keepEquivalentString(prior, reg.Server, normalizeRegistryServer),
		Username:        types.StringValue(reg.Username),
		SecretWO:        types.StringNull(),
		SecretWOVersion: secretWOVersion,
		HasSecret:       types.BoolValue(reg.HasSecret),
	}
}

// normalizeRegistryServer mirrors the server, which stores the host without scheme or trailing slash.
func normalizeRegistryServer(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	return strings.TrimSuffix(s, "/")
}
