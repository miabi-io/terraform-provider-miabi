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

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*stackResource)(nil)
	_ resource.ResourceWithConfigure   = (*stackResource)(nil)
	_ resource.ResourceWithImportState = (*stackResource)(nil)
)

func NewStackResource() resource.Resource { return &stackResource{} }

type stackResource struct {
	client *client.Client
}

type stackModel struct {
	ID             types.String `tfsdk:"id"`
	UID            types.String `tfsdk:"uid"`
	Name           types.String `tfsdk:"name"`
	DisplayName    types.String `tfsdk:"display_name"`
	Description    types.String `tfsdk:"description"`
	Location       types.String `tfsdk:"location"`
	Env            types.Map    `tfsdk:"env"`
	SecretEnv      types.Map    `tfsdk:"secret_env"`
	DeployOutdated types.Bool   `tfsdk:"deploy_outdated"`
}

func (r *stackResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_stack"
}

func (r *stackResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A group of applications that share a private network, environment variables and " +
			"lifecycle actions. Add an application with `miabi_application.stack_id`. Destroying a stack detaches " +
			"its applications and keeps them.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Numeric stack id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"uid": schema.StringAttribute{
				MarkdownDescription: "Portable stack uid.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Stack handle, unique in the workspace. Changing it replaces the stack.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Label shown in the console. Defaults to `name`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Free-text description.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
			},
			"location": schema.StringAttribute{
				MarkdownDescription: "Location the stack's applications run in (unset = the workspace's default location). Immutable.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringReplaceUnlessImported()},
			},
			"env": schema.MapAttribute{
				MarkdownDescription: "Environment variables shared by every member. A member's own variable with the " +
					"same key wins. Only the keys listed here are managed. A value may reference a workspace secret " +
					"as `${{ secrets.NAME }}`.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"secret_env": schema.MapAttribute{
				MarkdownDescription: "Shared variables stored encrypted. The API never returns their values, so only " +
					"removal is detected as drift.",
				Optional:    true,
				Sensitive:   true,
				ElementType: types.StringType,
			},
			"deploy_outdated": schema.BoolAttribute{
				MarkdownDescription: "After a change to the shared variables, start a deployment of every member whose " +
					"release no longer matches (default `true`). `false` leaves them for their next deploy.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
		},
	}
}

func (r *stackResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *stackResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan stackModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	st, err := r.client.CreateStack(ctx, client.StackCreate{
		Name:        plan.Name.ValueString(),
		DisplayName: plan.DisplayName.ValueString(),
		Description: plan.Description.ValueString(),
		Location:    plan.Location.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create stack", err.Error())
		return
	}
	// Saved before the variables so a failure leaves a tainted resource instead of an orphan.
	r.setState(ctx, st, plan, nil, &resp.Diagnostics, &resp.State)
	if resp.Diagnostics.HasError() {
		return
	}
	r.syncEnv(ctx, st.ID, stackModel{}, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	r.setState(ctx, st, plan, nil, &resp.Diagnostics, &resp.State)
}

func (r *stackResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state stackModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	st, err := r.client.GetStack(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read stack", err.Error())
		return
	}
	env, err := r.client.ListStackEnv(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read stack environment", err.Error())
		return
	}
	r.setState(ctx, st, state, env, &resp.Diagnostics, &resp.State)
}

func (r *stackResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, nil)...)
	var plan, state stackModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.StackUpdate{}
	if !plan.DisplayName.IsUnknown() && !plan.DisplayName.Equal(state.DisplayName) {
		v := plan.DisplayName.ValueString()
		in.DisplayName = &v
	}
	if !plan.Description.Equal(state.Description) {
		v := plan.Description.ValueString()
		in.Description = &v
	}
	st, err := r.client.UpdateStack(ctx, id, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update stack", err.Error())
		return
	}
	r.syncEnv(ctx, id, state, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	envChanged := !plan.Env.Equal(state.Env) || !plan.SecretEnv.Equal(state.SecretEnv)
	if envChanged && plan.DeployOutdated.ValueBool() {
		if err := r.client.DeployOutdatedStack(ctx, id); err != nil {
			resp.Diagnostics.AddWarning("Members not redeployed",
				"The shared variables were saved, but the outdated members could not be deployed: "+err.Error())
		}
	}
	r.setState(ctx, st, plan, nil, &resp.Diagnostics, &resp.State)
}

func (r *stackResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state stackModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteStack(ctx, id); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete stack", err.Error())
	}
}

func (r *stackResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindStack, req, resp)
}

func (r *stackResource) syncEnv(ctx context.Context, id uint, prev, next stackModel, diags *diag.Diagnostics) {
	syncEnvVars(ctx, prev.Env, prev.SecretEnv, next.Env, next.SecretEnv, diags,
		func(v client.AppEnvVar) error { return r.client.SetStackEnv(ctx, id, v) },
		func(k string) error { return r.client.DeleteStackEnv(ctx, id, k) })
}

// setState writes the API stack into state; env is nil after a write, when the configured maps are authoritative.
func (r *stackResource) setState(ctx context.Context, st *client.Stack, cfg stackModel, env []client.AppEnvVar, diags *diag.Diagnostics, state *tfsdk.State) {
	m := stackModel{
		ID:             types.StringValue(uintToString(st.ID)),
		UID:            types.StringValue(st.UID),
		Name:           types.StringValue(st.Name),
		DisplayName:    types.StringValue(st.DisplayName),
		Description:    types.StringValue(st.Description),
		Location:       cfg.Location,
		Env:            cfg.Env,
		SecretEnv:      cfg.SecretEnv,
		DeployOutdated: cfg.DeployOutdated,
	}
	if m.DeployOutdated.IsNull() || m.DeployOutdated.IsUnknown() {
		m.DeployOutdated = types.BoolValue(true)
	}
	if env != nil {
		m.Env, m.SecretEnv = envFromAPI(ctx, env, cfg.Env, cfg.SecretEnv, diags)
	}
	diags.Append(state.Set(ctx, m)...)
}
