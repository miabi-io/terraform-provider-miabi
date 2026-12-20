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
	"maps"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*cronJobResource)(nil)
	_ resource.ResourceWithConfigure   = (*cronJobResource)(nil)
	_ resource.ResourceWithImportState = (*cronJobResource)(nil)
)

func NewCronJobResource() resource.Resource { return &cronJobResource{} }

type cronJobResource struct {
	client *client.Client
}

type cronJobModel struct {
	ID                types.String `tfsdk:"id"`
	UID               types.String `tfsdk:"uid"`
	ApplicationID     types.Int64  `tfsdk:"application_id"`
	Name              types.String `tfsdk:"name"`
	DisplayName       types.String `tfsdk:"display_name"`
	Schedule          types.String `tfsdk:"schedule"`
	Command           types.List   `tfsdk:"command"`
	Entrypoint        types.List   `tfsdk:"entrypoint"`
	Image             types.String `tfsdk:"image"`
	RegistryID        types.Int64  `tfsdk:"registry_id"`
	RunAsUser         types.String `tfsdk:"run_as_user"`
	TimeoutSecs       types.Int64  `tfsdk:"timeout_secs"`
	ConcurrencyPolicy types.String `tfsdk:"concurrency_policy"`
	HistoryLimit      types.Int64  `tfsdk:"history_limit"`
	Enabled           types.Bool   `tfsdk:"enabled"`
	Env               types.Map    `tfsdk:"env"`
	SecretEnv         types.Map    `tfsdk:"secret_env"`
	InheritEnv        types.Bool   `tfsdk:"inherit_env"`
}

func (r *cronJobResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cronjob"
}

func (r *cronJobResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := schema.Schema{
		MarkdownDescription: "A schedule that runs a command in an application's runtime context (same image, env, " +
			"networks and volumes) on a cron expression, evaluated in UTC.\n\nImport with the numeric cronjob id.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Stable numeric cronjob id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"uid": schema.StringAttribute{
				MarkdownDescription: "Portable cronjob uid.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"application_id": schema.Int64Attribute{
				MarkdownDescription: "Application the command runs in. Immutable.",
				Required:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Workspace-unique slug (lowercase letters, digits and hyphens).",
				Required:            true,
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Label shown in the console.",
				Optional:            true,
				Computed:            true,
			},
			"schedule": schema.StringAttribute{
				MarkdownDescription: "Standard 5-field cron expression, in UTC.",
				Required:            true,
			},
			"command": schema.ListAttribute{
				MarkdownDescription: "Command to run, as a list of arguments (no shell).",
				ElementType:         types.StringType,
				Required:            true,
			},
			"entrypoint": schema.ListAttribute{
				MarkdownDescription: "Overrides the entrypoint. Unset uses the app's `entrypoint`, or the image's own when `image` is set.",
				ElementType:         types.StringType,
				Optional:            true,
			},
			"image": schema.StringAttribute{
				MarkdownDescription: "Runs a different image in the app's runtime context; empty runs the app's active release.",
				Optional:            true,
			},
			"registry_id": schema.Int64Attribute{
				MarkdownDescription: "Registry credential that pulls `image`.",
				Optional:            true,
			},
			"run_as_user": schema.StringAttribute{
				MarkdownDescription: "Account runs use (`uid`, `uid:gid`, `name`, `name:group`); empty inherits the app's.",
				Optional:            true,
			},
			"timeout_secs": schema.Int64Attribute{
				MarkdownDescription: "Stops a run that takes longer; 0 uses the platform default.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
			},
			"concurrency_policy": schema.StringAttribute{
				MarkdownDescription: "What a fire does while the previous run is active: `allow`, `forbid` or `replace`.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("allow"),
			},
			"history_limit": schema.Int64Attribute{
				MarkdownDescription: "Finished runs to keep; 0 keeps the default 20.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "False pauses the schedule.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
		},
	}
	maps.Copy(s.Attributes, jobEnvAttributes("cronjob"))
	resp.Schema = s
}

func (r *cronJobResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *cronJobResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan cronJobModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := cronJobInput(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	cj, err := r.client.CreateCronJob(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create cronjob", err.Error())
		return
	}
	// The server's insert drops enabled=false (a GORM default:true column), so a paused schedule is saved again.
	if cj.Enabled && !in.Enabled {
		if cj, err = r.client.UpdateCronJob(ctx, cj.ID, in); err != nil {
			resp.Diagnostics.AddError("Unable to pause the new cronjob", err.Error())
			return
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, cronJobToModel(ctx, cj, plan, &resp.Diagnostics))...)
}

func (r *cronJobResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state cronJobModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	cj, err := r.client.GetCronJob(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read cronjob", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, cronJobToModel(ctx, cj, state, &resp.Diagnostics))...)
}

func (r *cronJobResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state cronJobModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	cur, err := r.client.GetCronJob(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read cronjob", err.Error())
		return
	}
	in := cronJobInput(ctx, plan, &resp.Diagnostics)
	// Removing env from config clears the schedule's variables; never-managed ones are sent back as read.
	if !jobEnvManaged(plan.Env, plan.SecretEnv) && !jobEnvManaged(state.Env, state.SecretEnv) {
		in.Env = cur.Env
	}
	cj, err := r.client.UpdateCronJob(ctx, id, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update cronjob", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, cronJobToModel(ctx, cj, plan, &resp.Diagnostics))...)
}

func (r *cronJobResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state cronJobModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteCronJob(ctx, id); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete cronjob", err.Error())
	}
}

func (r *cronJobResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindCronJob, req, resp)
}

func cronJobInput(ctx context.Context, m cronJobModel, diags *diag.Diagnostics) client.CronJob {
	in := client.CronJob{
		ApplicationID:     uint(m.ApplicationID.ValueInt64()),
		Name:              m.Name.ValueString(),
		DisplayName:       m.DisplayName.ValueString(),
		Schedule:          m.Schedule.ValueString(),
		Command:           stringList(ctx, m.Command, diags),
		Entrypoint:        stringList(ctx, m.Entrypoint, diags),
		Image:             m.Image.ValueString(),
		RunAsUser:         m.RunAsUser.ValueString(),
		TimeoutSecs:       int(m.TimeoutSecs.ValueInt64()),
		ConcurrencyPolicy: m.ConcurrencyPolicy.ValueString(),
		HistoryLimit:      int(m.HistoryLimit.ValueInt64()),
		Enabled:           m.Enabled.ValueBool(),
		InheritEnv:        m.InheritEnv.ValueBoolPointer(),
	}
	if jobEnvManaged(m.Env, m.SecretEnv) {
		in.Env = jobEnvInput(ctx, m.Env, m.SecretEnv, diags)
	}
	if !m.RegistryID.IsNull() && !m.RegistryID.IsUnknown() {
		id := uint(m.RegistryID.ValueInt64())
		in.RegistryID = &id
	}
	return in
}

func cronJobToModel(ctx context.Context, cj *client.CronJob, prior cronJobModel, diags *diag.Diagnostics) cronJobModel {
	m := cronJobModel{
		ID:                types.StringValue(uintToString(cj.ID)),
		UID:               types.StringValue(cj.UID),
		ApplicationID:     types.Int64Value(int64(cj.ApplicationID)),
		Name:              types.StringValue(cj.Name),
		DisplayName:       types.StringValue(cj.DisplayName),
		Schedule:          types.StringValue(cj.Schedule),
		Command:           pathsListValue(ctx, cj.Command, prior.Command, diags),
		Entrypoint:        pathsListValue(ctx, cj.Entrypoint, prior.Entrypoint, diags),
		Image:             optionalString(cj.Image, prior.Image),
		RegistryID:        types.Int64Null(),
		RunAsUser:         optionalString(cj.RunAsUser, prior.RunAsUser),
		TimeoutSecs:       types.Int64Value(int64(cj.TimeoutSecs)),
		ConcurrencyPolicy: types.StringValue(cj.ConcurrencyPolicy),
		HistoryLimit:      types.Int64Value(int64(cj.HistoryLimit)),
		Enabled:           types.BoolValue(cj.Enabled),
		InheritEnv:        inheritEnvValue(cj.InheritEnv),
	}
	m.Env, m.SecretEnv = jobEnvState(ctx, cj.Env, prior.Env, prior.SecretEnv, diags)
	if cj.RegistryID != nil {
		m.RegistryID = types.Int64Value(int64(*cj.RegistryID))
	}
	return m
}

// optionalString keeps an unset optional attribute null when the server echoes it back empty, so it doesn't diff.
func optionalString(live string, prior types.String) types.String {
	if live == "" && (prior.IsNull() || prior.IsUnknown()) {
		return types.StringNull()
	}
	return types.StringValue(live)
}
