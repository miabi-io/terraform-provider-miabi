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
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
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
	_ resource.Resource                = (*jobResource)(nil)
	_ resource.ResourceWithConfigure   = (*jobResource)(nil)
	_ resource.ResourceWithImportState = (*jobResource)(nil)
)

func NewJobResource() resource.Resource { return &jobResource{} }

type jobResource struct {
	client *client.Client
}

// jobModel is written through the declarative apply API, so it follows the same rules as `kind: Job` in a manifest.
type jobModel struct {
	ID             types.String `tfsdk:"id"`
	ApplicationID  types.Int64  `tfsdk:"application_id"`
	Name           types.String `tfsdk:"name"`
	Command        types.List   `tfsdk:"command"`
	Entrypoint     types.List   `tfsdk:"entrypoint"`
	Image          types.String `tfsdk:"image"`
	Registry       types.String `tfsdk:"registry"`
	RunAsUser      types.String `tfsdk:"run_as_user"`
	TimeoutSeconds types.Int64  `tfsdk:"timeout_seconds"`
	RunPolicy      types.String `tfsdk:"run_policy"`
	WaitForDeploy  types.Bool   `tfsdk:"wait_for_deploy"`
	HistoryLimit   types.Int64  `tfsdk:"history_limit"`
	BackoffLimit   types.Int64  `tfsdk:"backoff_limit"`
	SkipInitialRun types.Bool   `tfsdk:"skip_initial_run"`
	LastStatus     types.String `tfsdk:"last_status"`
	Env            types.Map    `tfsdk:"env"`
	SecretEnv      types.Map    `tfsdk:"secret_env"`
	InheritEnv     types.Bool   `tfsdk:"inherit_env"`
}

func (r *jobResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_job"
}

func (r *jobResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	s := schema.Schema{
		MarkdownDescription: "A declared one-off run in an application's runtime context (`kind: Job`). It runs " +
			"according to `run_policy`: `onChange` when its command, entrypoint, image, registry, user, timeout or " +
			"environment change; `once` per name; `onRelease` each time a new release of the app becomes active; `beforeRelease` " +
			"inside each deploy, in the new image, before the release starts, failing the deploy when it fails " +
			"(`timeout_seconds` is then required). Re-applying " +
			"an unchanged job never runs it again, and a failed run is retried only up to `backoff_limit`.\n\n" +
			"Import with `application_id/name`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Stable numeric job definition id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"application_id": schema.Int64Attribute{
				MarkdownDescription: "Application the command runs in. Immutable.",
				Required:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Workspace-unique slug. Immutable: renaming runs a new job.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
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
			"registry": schema.StringAttribute{
				MarkdownDescription: "Name of the Registry credential that pulls `image`.",
				Optional:            true,
			},
			"run_as_user": schema.StringAttribute{
				MarkdownDescription: "Account runs use; empty inherits the app's.",
				Optional:            true,
			},
			"timeout_seconds": schema.Int64Attribute{
				MarkdownDescription: "Stops a run that takes longer; 0 uses the platform default.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
			},
			"run_policy": schema.StringAttribute{
				MarkdownDescription: "`onChange` (default), `once`, `onRelease` or `beforeRelease`.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("onChange"),
			},
			"wait_for_deploy": schema.BoolAttribute{
				MarkdownDescription: "`onChange` only: hold a run while the app deploys, then run on the new release.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"history_limit": schema.Int64Attribute{
				MarkdownDescription: "Finished runs to keep; 0 keeps the default 20.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
			},
			"backoff_limit": schema.Int64Attribute{
				MarkdownDescription: "Retries of a failed run (0-10); 0 never retries.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
			},
			"skip_initial_run": schema.BoolAttribute{
				MarkdownDescription: "Create the job without running it, to adopt one that already ran. Only read on create.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"last_status": schema.StringAttribute{
				MarkdownDescription: "State of the latest run: `pending`, `running`, `succeeded`, `failed`, `canceled` or `skipped`.",
				Computed:            true,
			},
		},
	}
	maps.Copy(s.Attributes, jobEnvAttributes("job"))
	resp.Schema = s
}

func (r *jobResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *jobResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan jobModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, false, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *jobResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state jobModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, jobEnvManaged(state.Env, state.SecretEnv), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// wasManaged is true when the prior state managed env, so removing it from config clears the job's variables.
func (r *jobResource) apply(ctx context.Context, m *jobModel, wasManaged bool, diags *diag.Diagnostics) {
	var carried []client.JobEnvVar
	if !wasManaged {
		carried = r.unmanagedEnv(ctx, m, diags)
	}
	if diags.HasError() {
		return
	}
	manifest, err := r.manifest(ctx, m, carried, diags)
	if err != nil || diags.HasError() {
		if err != nil {
			diags.AddError("Unable to build job manifest", err.Error())
		}
		return
	}
	if err := r.client.ApplyManifest(ctx, manifest, false); err != nil {
		diags.AddError("Unable to apply job", err.Error())
		return
	}
	def, err := r.client.FindJobDefinition(ctx, uint(m.ApplicationID.ValueInt64()), m.Name.ValueString())
	if err != nil {
		diags.AddError("Unable to read job", err.Error())
		return
	}
	m.ID = types.StringValue(uintToString(def.ID))
	m.LastStatus = types.StringValue(def.LastStatus)
}

// manifest renders JSON, which the apply API's YAML parser accepts.
// unmanagedEnv returns the variables set outside Terraform, which a manifest without env would remove.
func (r *jobResource) unmanagedEnv(ctx context.Context, m *jobModel, diags *diag.Diagnostics) []client.JobEnvVar {
	if jobEnvManaged(m.Env, m.SecretEnv) {
		return nil
	}
	def, err := r.client.FindJobDefinition(ctx, uint(m.ApplicationID.ValueInt64()), m.Name.ValueString())
	if err != nil {
		if !client.IsNotFound(err) {
			diags.AddError("Unable to read job", err.Error())
		}
		return nil
	}
	for _, v := range def.Env {
		// Its value never comes back, and sending the mask would change the job's fingerprint and run it again.
		if v.IsSecret {
			diags.AddAttributeError(path.Root("secret_env"), "Job has secret variables set outside Terraform",
				fmt.Sprintf("Job %q has the secret variable %s. List the job's variables in env and secret_env to manage them here.", m.Name.ValueString(), v.Key))
			return nil
		}
	}
	return def.Env
}

func (r *jobResource) manifest(ctx context.Context, m *jobModel, carried []client.JobEnvVar, diags *diag.Diagnostics) (string, error) {
	app, err := r.client.GetApp(ctx, uint(m.ApplicationID.ValueInt64()))
	if err != nil {
		return "", fmt.Errorf("application %d: %w", m.ApplicationID.ValueInt64(), err)
	}
	spec := map[string]any{
		"app":            app.Name,
		"command":        stringList(ctx, m.Command, diags),
		"runPolicy":      m.RunPolicy.ValueString(),
		"timeoutSeconds": m.TimeoutSeconds.ValueInt64(),
		"historyLimit":   m.HistoryLimit.ValueInt64(),
		"backoffLimit":   m.BackoffLimit.ValueInt64(),
	}
	if ep := stringList(ctx, m.Entrypoint, diags); len(ep) > 0 {
		spec["entrypoint"] = ep
	}
	if v := m.Image.ValueString(); v != "" {
		spec["image"] = v
	}
	if v := m.Registry.ValueString(); v != "" {
		spec["registry"] = v
	}
	if v := m.RunAsUser.ValueString(); v != "" {
		spec["security"] = map[string]string{"runAsUser": v}
	}
	if jobEnvManaged(m.Env, m.SecretEnv) {
		env, sealed := jobEnvManifest(ctx, m.Env, m.SecretEnv, diags)
		spec["env"] = env
		if len(sealed) > 0 {
			spec["secretEnv"] = sealed
		}
	} else if len(carried) > 0 {
		env := map[string]string{}
		for _, v := range carried {
			env[v.Key] = v.Value
		}
		spec["env"] = env
	}
	if !m.InheritEnv.ValueBool() {
		spec["inheritEnv"] = false
	}
	if m.RunPolicy.ValueString() == "onChange" {
		spec["waitForDeploy"] = m.WaitForDeploy.ValueBool()
	}
	meta := map[string]any{"name": m.Name.ValueString()}
	if m.SkipInitialRun.ValueBool() {
		meta["annotations"] = map[string]string{"miabi.io/skip-initial-run": "true"}
	}
	doc, err := json.Marshal(map[string]any{"apiVersion": "miabi.io/v1", "kind": "Job", "metadata": meta, "spec": spec})
	return string(doc), err
}

func (r *jobResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state jobModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	def, err := r.client.FindJobDefinition(ctx, uint(state.ApplicationID.ValueInt64()), state.Name.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read job", err.Error())
		return
	}
	state.ID = types.StringValue(uintToString(def.ID))
	state.Command = pathsListValue(ctx, def.Command, state.Command, &resp.Diagnostics)
	state.Entrypoint = pathsListValue(ctx, def.Entrypoint, state.Entrypoint, &resp.Diagnostics)
	state.Image = optionalString(def.Image, state.Image)
	state.RunAsUser = optionalString(def.RunAsUser, state.RunAsUser)
	state.TimeoutSeconds = types.Int64Value(int64(def.TimeoutSecs))
	state.RunPolicy = types.StringValue(def.RunPolicy)
	if def.RunPolicy == "onChange" {
		state.WaitForDeploy = types.BoolValue(def.WaitForDeploy)
	}
	state.HistoryLimit = types.Int64Value(int64(def.HistoryLimit))
	state.BackoffLimit = types.Int64Value(int64(def.BackoffLimit))
	state.LastStatus = types.StringValue(def.LastStatus)
	state.InheritEnv = inheritEnvValue(def.InheritEnv)
	state.Env, state.SecretEnv = jobEnvState(ctx, def.Env, state.Env, state.SecretEnv, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *jobResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state jobModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	manifest, err := r.manifest(ctx, &state, nil, &resp.Diagnostics)
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Unable to build job manifest", err.Error())
		return
	}
	if err := r.client.ApplyManifest(ctx, manifest, true); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete job", err.Error())
	}
}

func (r *jobResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	app, name, ok := strings.Cut(req.ID, "/")
	if !ok || app == "" || name == "" {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("Expected \"application/job_name\", got %q.", req.ID))
		return
	}
	appID, err := resolveRef(ctx, app, func(n string) (uint, error) { return r.client.LookupID(ctx, client.KindApplication, n) })
	if err != nil {
		resp.Diagnostics.AddError("Cannot import", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("application_id"), int64(appID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("skip_initial_run"), false)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("wait_for_deploy"), true)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("inherit_env"), true)...)
}
