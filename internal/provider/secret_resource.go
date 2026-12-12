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

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*secretResource)(nil)
	_ resource.ResourceWithConfigure   = (*secretResource)(nil)
	_ resource.ResourceWithImportState = (*secretResource)(nil)
)

func NewSecretResource() resource.Resource { return &secretResource{} }

type secretResource struct {
	client *client.Client
}

// secretModel's value is write-only and invisible to the diff, so rotation is driven by bumping value_wo_version.
type secretModel struct {
	ID             types.String `tfsdk:"id"`
	UID            types.String `tfsdk:"uid"`
	Name           types.String `tfsdk:"name"`
	Description    types.String `tfsdk:"description"`
	ValueWO        types.String `tfsdk:"value_wo"`
	ValueWOVersion types.Int64  `tfsdk:"value_wo_version"`
	Version        types.Int64  `tfsdk:"version"`
	Managed        types.Bool   `tfsdk:"managed"`
}

func (r *secretResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (r *secretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A workspace secret (an encrypted, named value). The value is **write-only**: " +
			"it is sent to Miabi but never read back or stored in Terraform state. To rotate the value, " +
			"change `value_wo` and bump `value_wo_version`. The computed `version` reflects server-side " +
			"rotations so out-of-band changes surface as drift.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Stable numeric secret id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"uid": schema.StringAttribute{
				MarkdownDescription: "Portable secret uid.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Secret name (env-var style, `^[A-Za-z][A-Za-z0-9_-]{0,62}$`). " +
					"Changing it replaces the secret.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Optional human-readable description. Editable in place.",
				Optional:            true,
				Computed:            true,
			},
			"value_wo": schema.StringAttribute{
				MarkdownDescription: "The secret value. Write-only: required on create and re-read from " +
					"config whenever `value_wo_version` changes; never stored in state.",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
			},
			"value_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Rotation trigger. Increment this whenever you change `value_wo` so " +
					"Terraform sends the new value (write-only values are otherwise invisible to the plan).",
				Optional: true,
			},
			"version": schema.Int64Attribute{
				MarkdownDescription: "Server-side rotation counter; bumps on every value change.",
				Computed:            true,
			},
			"managed": schema.BoolAttribute{
				MarkdownDescription: "True when the secret was auto-created by another platform resource.",
				Computed:            true,
			},
		},
	}
}

func (r *secretResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *secretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan secretModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Write-only values live only in the config, never in plan/state.
	var config secretModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.ValueWO.IsNull() || config.ValueWO.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(path.Root("value_wo"),
			"Missing secret value", "value_wo is required when creating a secret.")
		return
	}

	s, err := r.client.CreateSecret(ctx, client.SecretCreate{
		Name:        plan.Name.ValueString(),
		Value:       config.ValueWO.ValueString(),
		Description: plan.Description.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create secret", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, secretToModel(s, plan.ValueWOVersion))...)
}

func (r *secretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state secretModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	s, err := r.client.GetSecret(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read secret", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, secretToModel(s, state.ValueWOVersion))...)
}

func (r *secretResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state secretModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var config secretModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// A blank value keeps the stored secret, so a description-only edit never rotates it.
	in := client.SecretUpdate{Description: plan.Description.ValueString()}
	if !plan.ValueWOVersion.Equal(state.ValueWOVersion) {
		if config.ValueWO.IsNull() || config.ValueWO.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(path.Root("value_wo"),
				"Missing secret value", "value_wo must be set when value_wo_version changes (to rotate the value).")
			return
		}
		in.Value = config.ValueWO.ValueString()
	}

	s, err := r.client.UpdateSecret(ctx, id, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update secret", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, secretToModel(s, plan.ValueWOVersion))...)
}

func (r *secretResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state secretModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteSecret(ctx, id); err != nil {
		if client.IsNotFound(err) {
			return
		}
		if client.IsInUse(err) {
			resp.Diagnostics.AddError("Secret is in use",
				"The secret is referenced by one or more applications and cannot be deleted: "+err.Error())
			return
		}
		resp.Diagnostics.AddError("Unable to delete secret", err.Error())
	}
}

func (r *secretResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindSecret, req, resp)
}

func secretToModel(s *client.Secret, valueWOVersion types.Int64) secretModel {
	desc := types.StringValue(s.Description)
	return secretModel{
		ID:             types.StringValue(uintToString(s.ID)),
		UID:            types.StringValue(s.UID),
		Name:           types.StringValue(s.Name),
		Description:    desc,
		ValueWO:        types.StringNull(),
		ValueWOVersion: valueWOVersion,
		Version:        types.Int64Value(int64(s.Version)),
		Managed:        types.BoolValue(s.Managed),
	}
}
