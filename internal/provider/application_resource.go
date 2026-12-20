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
	"fmt"
	"reflect"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*applicationResource)(nil)
	_ resource.ResourceWithConfigure   = (*applicationResource)(nil)
	_ resource.ResourceWithImportState = (*applicationResource)(nil)
)

func NewApplicationResource() resource.Resource { return &applicationResource{} }

type applicationResource struct {
	client *client.Client
}

type applicationModel struct {
	ID            types.String `tfsdk:"id"`
	UID           types.String `tfsdk:"uid"`
	Name          types.String `tfsdk:"name"`
	DisplayName   types.String `tfsdk:"display_name"`
	SourceType    types.String `tfsdk:"source_type"`
	Image         types.String `tfsdk:"image"`
	Tag           types.String `tfsdk:"tag"`
	GitRepo       types.String `tfsdk:"git_repo"`
	GitRepoID     types.Int64  `tfsdk:"git_repository_id"`
	StackID       types.Int64  `tfsdk:"stack_id"`
	GitRef        types.String `tfsdk:"git_ref"`
	BuildMethod   types.String `tfsdk:"build_method"`
	SourcePath    types.String `tfsdk:"source_path"`
	Dockerfile    types.String `tfsdk:"dockerfile"`
	BuildTarget   types.String `tfsdk:"build_target"`
	BuildArgs     types.Map    `tfsdk:"build_args"`
	ServerID      types.Int64  `tfsdk:"server_id"`
	Location      types.String `tfsdk:"location"`
	Node          types.String `tfsdk:"node"`
	Command       types.List   `tfsdk:"command"`
	Entrypoint    types.List   `tfsdk:"entrypoint"`
	MiabiEnv      types.Bool   `tfsdk:"miabi_env"`
	MemoryBytes   types.Int64  `tfsdk:"memory_bytes"`
	NanoCPUs      types.Int64  `tfsdk:"nano_cpus"`
	GPUCount      types.Int64  `tfsdk:"gpu_count"`
	GPUKind       types.String `tfsdk:"gpu_kind"`
	GPUCaps       types.Set    `tfsdk:"gpu_capabilities"`
	RunAsUser     types.String `tfsdk:"run_as_user"`
	RestartPolicy types.String `tfsdk:"restart_policy"`
	RuntimeKind   types.String `tfsdk:"runtime_kind"`
	Replicas      types.Int64  `tfsdk:"replicas"`
	PrimaryPort   types.Int64  `tfsdk:"primary_port"`
	Env           types.Map    `tfsdk:"env"`
	SecretEnv     types.Map    `tfsdk:"secret_env"`
	RegistryID    types.Int64  `tfsdk:"registry_id"`
	Deploy        types.Bool   `tfsdk:"deploy"`
	DeployTimeout types.Int64  `tfsdk:"deploy_timeout"`
	ExternalLabel types.String `tfsdk:"external_label"`
	Status        types.String `tfsdk:"status"`
	Mounts        types.Set    `tfsdk:"mount"`
	Ports         types.Set    `tfsdk:"port"`
}

type appMountModel struct {
	VolumeID types.Int64  `tfsdk:"volume_id"`
	Path     types.String `tfsdk:"path"`
}

type appPortModel struct {
	ContainerPort types.Int64  `tfsdk:"container_port"`
	Protocol      types.String `tfsdk:"protocol"`
	Scheme        types.String `tfsdk:"scheme"`
	Name          types.String `tfsdk:"name"`
}

func (r *applicationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application"
}

func (r *applicationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A long-running application. Create and every change that affects the running " +
			"container deploy it and wait for the deployment (set `deploy = false` to only save the settings). " +
			"Switching `source_type` between `image` and `git` keeps the app's domains, environment, volumes, " +
			"databases and history. Expose it with `port` blocks and a `miabi_route`. Destroy stops the app first.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Numeric application id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"uid": schema.StringAttribute{
				MarkdownDescription: "Portable application uid.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Application handle, unique in the workspace. Changing it replaces the application.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Label shown in the console. Defaults to `name`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"source_type": schema.StringAttribute{
				MarkdownDescription: "Where the app's image comes from: `image` (default) or `git`. " +
					"Changing it switches the source **in place**: the app keeps its domains, environment, " +
					"volumes, databases and history. The fields of the source being left are cleared and a " +
					"pipeline adopted from the old repository is removed.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"image": schema.StringAttribute{
				MarkdownDescription: "Container image reference (without tag), e.g. `miabi/guestbook`. Image source only.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{keepUnlessSourceChanges{}},
			},
			"tag": schema.StringAttribute{
				MarkdownDescription: "Image tag, e.g. `1.4.0`. Defaults to `latest`. Image source only.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{keepUnlessSourceChanges{}},
			},
			"git_repo": schema.StringAttribute{
				MarkdownDescription: "Git clone URL, e.g. `https://github.com/org/web`. Git source only. Miabi attaches " +
					"the app to the workspace's saved Git repository with this URL, creating one when none exists; a " +
					"token in the URL moves into that repository's credential. The repository stays when the app is destroyed.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{keepUnlessSourceChanges{repository: true}},
			},
			"git_repository_id": schema.Int64Attribute{
				MarkdownDescription: "Id of the `miabi_git_repository` the app clones, whose credential it uses. Unset, " +
					"Miabi picks the workspace's repository with the `git_repo` URL, or creates one. Git source only.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{keepRepositoryUnlessURLChanges{}},
			},
			"stack_id": schema.Int64Attribute{
				MarkdownDescription: "Id of the `miabi_stack` the app belongs to; it then shares the stack's network and " +
					"variables. Unset keeps the app out of any stack, removing it from one it was added to elsewhere.",
				Optional: true,
			},
			"git_ref": schema.StringAttribute{
				MarkdownDescription: "Git branch or ref to build. Git source only; defaults to the repository's default branch.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{keepUnlessSourceChanges{}},
			},
			"build_method": schema.StringAttribute{
				MarkdownDescription: "How a git app is built: `auto` (default), `dockerfile`, or `buildpack`. Git source only.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{keepUnlessSourceChanges{}},
			},
			"source_path": schema.StringAttribute{
				MarkdownDescription: "Build context inside the repository, e.g. `services/api`; unset builds from the root. Git source only.",
				Optional:            true,
			},
			"dockerfile": schema.StringAttribute{
				MarkdownDescription: "Dockerfile path relative to `source_path`; unset uses `Dockerfile`. Git source, Dockerfile builds only.",
				Optional:            true,
			},
			"build_target": schema.StringAttribute{
				MarkdownDescription: "Multi-stage build target to stop at. Git source, Dockerfile builds only.",
				Optional:            true,
			},
			"build_args": schema.MapAttribute{
				MarkdownDescription: "Dockerfile `ARG` values. A value may reference a workspace secret as " +
					"`${{ secrets.NAME }}`; it reaches the build as a BuildKit secret, never as an image layer. Git source, Dockerfile builds only.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"server_id": schema.Int64Attribute{
				MarkdownDescription: "Node to place the app on (unset = the local node). Platform admins only. Immutable.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace(), int64planmodifier.UseStateForUnknown()},
			},
			"location": schema.StringAttribute{
				MarkdownDescription: "Location to create the app in (unset = the workspace's default location). Immutable.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringReplaceUnlessImported()},
			},
			"node": schema.StringAttribute{
				MarkdownDescription: "Node to pin the app to, by its fixed name, inside its location. A service gets it as a placement constraint at its next deploy; a container app can change node only before its first deploy. Read back when unset.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"command": schema.ListAttribute{
				MarkdownDescription: "Override the container command (argv).",
				Optional:            true,
				ElementType:         types.StringType,
			},
			"entrypoint": schema.ListAttribute{
				MarkdownDescription: "Override the image's `ENTRYPOINT` (argv). `[\"\"]` clears it so `command` runs on its own; " +
					"unset or removed keeps the image's. Jobs of the app inherit it.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"miabi_env": schema.BoolAttribute{
				MarkdownDescription: "Inject the `MIABI_*` variables (release, node, public URL, limits) at each deploy. " +
					"Defaults to `true`.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"memory_bytes": schema.Int64Attribute{
				MarkdownDescription: "Memory limit in bytes (`0` = unlimited).",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
			},
			"nano_cpus": schema.Int64Attribute{
				MarkdownDescription: "CPU limit in nano-CPUs (`1e9` = 1 vCPU; `0` = unlimited).",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
			},
			"gpu_count": schema.Int64Attribute{
				MarkdownDescription: "Whole GPU devices to attach (`0` = none). The workspace's plan must allow GPUs, " +
					"and the restricted security profile refuses them.",
				Optional: true,
				Computed: true,
				Default:  int64default.StaticInt64(0),
			},
			"gpu_kind": schema.StringAttribute{
				MarkdownDescription: "Narrow the GPUs to a vendor or model, e.g. `nvidia` or `A100`. Unset uses any " +
					"enabled card on the app's node.",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(""),
			},
			"gpu_capabilities": schema.SetAttribute{
				MarkdownDescription: "Extra NVIDIA driver capabilities: `video`, `graphics`, `display`, `compat32`. " +
					"`compute` and `utility` are always included; add `video` for NVENC/NVDEC.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"run_as_user": schema.StringAttribute{
				MarkdownDescription: "Account the container runs as: `uid`, `uid:gid`, `name` or `name:group`, " +
					"like `docker run --user`. Unset keeps the image's own user. A workspace under the restricted " +
					"security profile must give a non-root numeric uid.",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(""),
			},
			"restart_policy": schema.StringAttribute{
				MarkdownDescription: "Container restart policy: `no`, `always`, `unless-stopped` (default), or `on-failure`.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("unless-stopped"),
			},
			"runtime_kind": schema.StringAttribute{
				MarkdownDescription: "`container` (default) or `service` (a Swarm service, needed for `replicas` above 1). " +
					"Changing it hands the app over between runtimes.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"replicas": schema.Int64Attribute{
				MarkdownDescription: "Replica count for the `service` runtime.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"primary_port": schema.Int64Attribute{
				MarkdownDescription: "Container port routes and the external URL send traffic to. Defaults to the first `port`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Int64{keepUnlessPortsChange{}},
			},
			"env": schema.MapAttribute{
				MarkdownDescription: "Environment variables. Only the keys listed here are managed; variables set " +
					"elsewhere (a database link, the console) are left alone. A value may reference a workspace " +
					"secret as `${{ secrets.NAME }}`.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"secret_env": schema.MapAttribute{
				MarkdownDescription: "Environment variables stored encrypted. The API never returns their values, so " +
					"only removal is detected as drift. Prefer `env` with a `${{ secrets.NAME }}` reference to a " +
					"`miabi_secret` to keep values out of state.",
				Optional:    true,
				Sensitive:   true,
				ElementType: types.StringType,
			},
			"registry_id": schema.Int64Attribute{
				MarkdownDescription: "Id of the `miabi_registry` credential used to pull the image. " +
					"Unset = an anonymous (public) pull; clearing it reverts to one.",
				Optional: true,
			},
			"deploy": schema.BoolAttribute{
				MarkdownDescription: "Deploy on create and after every change that affects the running container. " +
					"`false` only saves the settings.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"deploy_timeout": schema.Int64Attribute{
				MarkdownDescription: "Seconds to wait for a deployment to settle (default 600); `0` starts it without waiting.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(600),
			},
			"external_label": schema.StringAttribute{
				MarkdownDescription: "Subdomain label used for external access (`<label>.<base-domain>`).",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "Current lifecycle status. While it is `failed` or `created` and `deploy` is true, each apply retries the deployment.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{retryUndeployed{}},
			},
		},
		Blocks: map[string]schema.Block{
			"mount": schema.SetNestedBlock{
				MarkdownDescription: "A managed volume mounted into the container. Repeat for multiple mounts. Once any is " +
					"declared the list is authoritative; with none, volumes attached elsewhere are left alone.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"volume_id": schema.Int64Attribute{
							MarkdownDescription: "Id of the `miabi_volume` to mount.",
							Required:            true,
						},
						"path": schema.StringAttribute{
							MarkdownDescription: "Absolute container path to mount the volume at.",
							Required:            true,
						},
					},
				},
			},
			"port": schema.SetNestedBlock{
				MarkdownDescription: "A container port the app listens on. Once any is declared the list is " +
					"authoritative; with none, ports detected or set elsewhere are left alone.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"container_port": schema.Int64Attribute{
							MarkdownDescription: "Port inside the container.",
							Required:            true,
						},
						"protocol": schema.StringAttribute{
							MarkdownDescription: "`tcp` (default) or `udp`.",
							Optional:            true,
							Computed:            true,
							Default:             stringdefault.StaticString("tcp"),
						},
						"scheme": schema.StringAttribute{
							MarkdownDescription: "`http` (default) or `https`: what the gateway speaks to the container.",
							Optional:            true,
							Computed:            true,
							Default:             stringdefault.StaticString("http"),
						},
						"name": schema.StringAttribute{
							MarkdownDescription: "Optional label for the port.",
							Optional:            true,
							Computed:            true,
							Default:             stringdefault.StaticString(""),
						},
					},
				},
			},
		},
	}
}

func (r *applicationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *applicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan applicationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	cmd := stringList(ctx, plan.Command, &resp.Diagnostics)
	ports := portList(ctx, plan.Ports, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	displayName := plan.DisplayName.ValueString()
	if displayName == "" {
		displayName = plan.Name.ValueString()
	}
	a, err := r.client.CreateApp(ctx, client.AppCreate{
		DisplayName:     displayName,
		Name:            plan.Name.ValueString(),
		SourceType:      plan.SourceType.ValueString(),
		Image:           plan.Image.ValueString(),
		Tag:             plan.Tag.ValueString(),
		GitRepo:         plan.GitRepo.ValueString(),
		GitRef:          plan.GitRef.ValueString(),
		BuildMethod:     plan.BuildMethod.ValueString(),
		SourcePath:      plan.SourcePath.ValueString(),
		Dockerfile:      plan.Dockerfile.ValueString(),
		BuildTarget:     plan.BuildTarget.ValueString(),
		BuildArgs:       stringMapOrNil(ctx, plan.BuildArgs, &resp.Diagnostics),
		ServerID:        uint(plan.ServerID.ValueInt64()),
		Location:        plan.Location.ValueString(),
		Node:            plan.Node.ValueString(),
		Command:         cmd,
		Entrypoint:      stringList(ctx, plan.Entrypoint, &resp.Diagnostics),
		MemoryBytes:     plan.MemoryBytes.ValueInt64(),
		NanoCPUs:        plan.NanoCPUs.ValueInt64(),
		GPUCount:        plan.GPUCount.ValueInt64(),
		GPUKind:         plan.GPUKind.ValueString(),
		GPUCaps:         stringSet(ctx, plan.GPUCaps, &resp.Diagnostics),
		RunAsUser:       plan.RunAsUser.ValueString(),
		RestartPolicy:   plan.RestartPolicy.ValueString(),
		RuntimeKind:     plan.RuntimeKind.ValueString(),
		Replicas:        plan.Replicas.ValueInt64(),
		Ports:           ports,
		Port:            plan.PrimaryPort.ValueInt64(),
		RegistryID:      optionalUint(plan.RegistryID),
		StackID:         optionalUint(plan.StackID),
		GitRepositoryID: optionalUint(plan.GitRepoID),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create application", err.Error())
		return
	}
	for _, w := range a.Warnings {
		resp.Diagnostics.AddWarning("Application saved with a warning", w)
	}
	// Saved before the follow-up calls so a failure leaves a tainted resource instead of an orphan.
	r.setState(ctx, a, plan, nil, &resp.Diagnostics, &resp.State)
	if resp.Diagnostics.HasError() {
		return
	}

	// The create body has no miabi_env, so an opt-out is saved before the first deploy.
	if !plan.MiabiEnv.ValueBool() {
		if err := r.client.SetAppMiabiEnv(ctx, a.ID, false); err != nil {
			resp.Diagnostics.AddError("Unable to turn off the MIABI_* variables", err.Error())
			return
		}
	}
	for volID, mPath := range mountSet(ctx, plan.Mounts, &resp.Diagnostics) {
		if err := r.client.AttachVolume(ctx, a.ID, volID, mPath); err != nil {
			resp.Diagnostics.AddError("Unable to attach volume",
				fmt.Sprintf("volume %d at %q: %s", volID, mPath, err.Error()))
			return
		}
	}
	r.syncEnv(ctx, a.ID, applicationModel{}, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.Deploy.ValueBool() {
		// An error here would taint the app and replace it next time; a warning keeps it, and its status plans the retry.
		var deployDiags diag.Diagnostics
		deployApp(ctx, r.client, a.ID, plan.DeployTimeout.ValueInt64(), &deployDiags)
		for _, d := range deployDiags {
			if d.Severity() == diag.SeverityError {
				resp.Diagnostics.AddWarning(d.Summary(), d.Detail()+"\n\nThe application was created. Fix the cause and apply again: the next apply retries the deployment.")
			} else {
				resp.Diagnostics.Append(d)
			}
		}
	}
	r.refresh(ctx, a.ID, plan, &resp.Diagnostics, &resp.State)
}

func (r *applicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state applicationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	a, err := r.client.GetApp(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read application", err.Error())
		return
	}
	env, err := r.client.ListAppEnv(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read application environment", err.Error())
		return
	}
	r.setState(ctx, a, state, env, &resp.Diagnostics, &resp.State)
}

func (r *applicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, nil)...)
	var plan, state applicationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	cmd := stringList(ctx, plan.Command, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// A source change is a whole-source replacement the PATCH cannot express, so it goes first.
	if sourceChanged(plan, state) {
		src := appSourceFrom(plan)
		// The server replaces the whole source, so the build settings Terraform does not manage are sent back unchanged.
		if src.SourceType == "git" && state.SourceType.ValueString() == "git" {
			cur, err := r.client.GetApp(ctx, id)
			if err != nil {
				resp.Diagnostics.AddError("Unable to read application", err.Error())
				return
			}
			src.Builder, src.Buildpacks, src.BuildEnv = cur.Builder, cur.Buildpacks, cur.BuildEnv
			carryBuildOptions(ctx, &src, plan, cur, &resp.Diagnostics)
			if src.GitRepositoryID == nil && gitURLKey(src.GitRepo) == gitURLKey(cur.GitRepo) {
				src.GitRepositoryID = cur.GitRepositoryID
			}
		}
		if _, err := r.client.SetAppSource(ctx, id, src); err != nil {
			resp.Diagnostics.AddError("Unable to change the application source", err.Error())
			return
		}
	}
	if !plan.StackID.Equal(state.StackID) {
		r.moveStack(ctx, id, optionalUint(state.StackID), optionalUint(plan.StackID), &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if rk := plan.RuntimeKind.ValueString(); !plan.RuntimeKind.IsUnknown() && rk != "" && rk != state.RuntimeKind.ValueString() {
		if err := r.client.ChangeAppRuntime(ctx, id, rk, plan.Replicas.ValueInt64()); err != nil {
			resp.Diagnostics.AddError("Unable to change the application runtime", err.Error())
			return
		}
	}

	in := client.AppUpdate{
		Image:         plan.Image.ValueString(),
		Tag:           plan.Tag.ValueString(),
		MemoryBytes:   plan.MemoryBytes.ValueInt64(),
		NanoCPUs:      plan.NanoCPUs.ValueInt64(),
		GPUCount:      plan.GPUCount.ValueInt64(),
		GPUKind:       plan.GPUKind.ValueString(),
		GPUCaps:       stringSet(ctx, plan.GPUCaps, &resp.Diagnostics),
		RunAsUser:     plan.RunAsUser.ValueString(),
		RestartPolicy: plan.RestartPolicy.ValueString(),
		RegistryID:    optionalUint(plan.RegistryID),
		Node:          changedNode(plan.Node, state.Node),
	}
	if !plan.Command.Equal(state.Command) {
		// An empty list clears the command; a missing key keeps it.
		if cmd == nil {
			cmd = []string{}
		}
		in.Command = &cmd
	}
	if !plan.Entrypoint.Equal(state.Entrypoint) {
		ep := stringList(ctx, plan.Entrypoint, &resp.Diagnostics)
		if ep == nil {
			ep = []string{}
		}
		in.Entrypoint = &ep
	}
	if !plan.MiabiEnv.IsUnknown() && !plan.MiabiEnv.Equal(state.MiabiEnv) {
		v := plan.MiabiEnv.ValueBool()
		in.MiabiEnv = &v
	}
	in.SourcePath = changedString(plan.SourcePath, state.SourcePath)
	in.Dockerfile = changedString(plan.Dockerfile, state.Dockerfile)
	in.BuildTarget = changedString(plan.BuildTarget, state.BuildTarget)
	if !plan.BuildArgs.Equal(state.BuildArgs) {
		args := stringMap(ctx, plan.BuildArgs, &resp.Diagnostics)
		in.BuildArgs = &args
	}
	if !plan.DisplayName.IsUnknown() {
		in.DisplayName = plan.DisplayName.ValueString()
	}
	if !plan.Replicas.IsUnknown() {
		in.Replicas = plan.Replicas.ValueInt64()
	}
	if len(plan.Ports.Elements()) > 0 || len(state.Ports.Elements()) > 0 {
		ports := portList(ctx, plan.Ports, &resp.Diagnostics)
		if ports == nil {
			ports = []client.AppPort{}
		}
		in.Ports = &ports
	}
	if !plan.PrimaryPort.IsUnknown() && !plan.PrimaryPort.IsNull() && plan.PrimaryPort.ValueInt64() > 0 {
		p := plan.PrimaryPort.ValueInt64()
		in.Port = &p
	}
	if resp.Diagnostics.HasError() {
		return
	}
	a, err := r.client.UpdateApp(ctx, id, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update application", err.Error())
		return
	}
	for _, w := range a.Warnings {
		resp.Diagnostics.AddWarning("Application saved with a warning", w)
	}

	desired := mountSet(ctx, plan.Mounts, &resp.Diagnostics)
	current := mountSet(ctx, state.Mounts, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	for volID, curPath := range current {
		if newPath, ok := desired[volID]; !ok || newPath != curPath {
			if err := r.client.DetachVolume(ctx, id, volID); err != nil && !client.IsNotFound(err) {
				resp.Diagnostics.AddError("Unable to detach volume", fmt.Sprintf("volume %d: %s", volID, err.Error()))
				return
			}
		}
	}
	for volID, newPath := range desired {
		if curPath, ok := current[volID]; !ok || curPath != newPath {
			if err := r.client.AttachVolume(ctx, id, volID, newPath); err != nil {
				resp.Diagnostics.AddError("Unable to attach volume", fmt.Sprintf("volume %d at %q: %s", volID, newPath, err.Error()))
				return
			}
		}
	}
	r.syncEnv(ctx, id, state, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.Deploy.ValueBool() && (!state.Deploy.ValueBool() || undeployed(state.Status) || deployRelevantChange(plan, state)) {
		deployApp(ctx, r.client, id, plan.DeployTimeout.ValueInt64(), &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	r.refresh(ctx, id, plan, &resp.Diagnostics, &resp.State)
}

func (r *applicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state applicationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	err := client.Poll(ctx, 3*time.Second, 5*time.Minute, func() (bool, error) {
		err := r.client.DeleteApp(ctx, id)
		if err == nil || client.IsNotFound(err) {
			return true, nil
		}
		if !client.IsInUse(err) {
			return false, err
		}
		// Asked again each round: a deployment still running when the first stop landed starts the app back up.
		if serr := r.client.StopApp(ctx, id); serr != nil && !client.IsInUse(serr) {
			return false, fmt.Errorf("stop before delete: %w", serr)
		}
		return false, nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete application", err.Error())
	}
}

func (r *applicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindApplication, req, resp)
}

func deployApp(ctx context.Context, c *client.Client, id uint, timeout int64, diags *diag.Diagnostics) {
	start := time.Now()
	res, err := c.DeployApp(ctx, id, int(timeout))
	if err != nil {
		diags.AddError("Unable to deploy application", err.Error())
		return
	}
	if res.Kind == "pipeline_run" {
		if res.Run != nil {
			diags.AddWarning("Deployment runs through a pipeline",
				fmt.Sprintf("Pipeline run %d builds and deploys this app; check its status in Miabi.", res.Run.ID))
		}
		return
	}
	dep := res.Deployment
	if remaining := time.Duration(timeout)*time.Second - time.Since(start); remaining > 0 && !dep.Settled() {
		err := client.Poll(ctx, 5*time.Second, remaining, func() (bool, error) {
			d, err := c.GetDeployment(ctx, id, dep.ID)
			if err != nil {
				return false, err
			}
			dep = *d
			return dep.Settled(), nil
		})
		if err != nil {
			diags.AddError("Deployment did not finish",
				fmt.Sprintf("Deployment %d is still %s: %s. Raise deploy_timeout or check the deployment logs.", dep.ID, dep.Status, err))
			return
		}
	}
	if dep.Status == "failed" {
		diags.AddError("Deployment failed", fmt.Sprintf("Deployment %d failed: %s", dep.ID, dep.Error))
	}
}

func (r *applicationResource) refresh(ctx context.Context, id uint, plan applicationModel, diags *diag.Diagnostics, state *tfsdk.State) {
	a, err := r.client.GetApp(ctx, id)
	if err != nil {
		diags.AddError("Unable to read application", err.Error())
		return
	}
	r.setState(ctx, a, plan, nil, diags, state)
}

func (r *applicationResource) syncEnv(ctx context.Context, id uint, prev, next applicationModel, diags *diag.Diagnostics) {
	syncEnvVars(ctx, prev.Env, prev.SecretEnv, next.Env, next.SecretEnv, diags,
		func(v client.AppEnvVar) error { return r.client.SetAppEnv(ctx, id, v) },
		func(k string) error { return r.client.DeleteAppEnv(ctx, id, k) })
}

// setState writes the API application into state; env is nil after a write, when the plan's maps are authoritative.
func (r *applicationResource) setState(ctx context.Context, a *client.Application, cfg applicationModel, env []client.AppEnvVar, diags *diag.Diagnostics, state *tfsdk.State) {
	m := applicationModel{
		ID:            types.StringValue(uintToString(a.ID)),
		UID:           types.StringValue(a.UID),
		Name:          types.StringValue(a.Name),
		DisplayName:   types.StringValue(a.DisplayName),
		SourceType:    types.StringValue(a.SourceType),
		Image:         types.StringValue(a.Image),
		Tag:           types.StringValue(a.Tag),
		GitRepo:       keepEquivalentGitURL(cfg.GitRepo, a.GitRepo),
		GitRepoID:     optionalUintValue(a.GitRepositoryID),
		StackID:       optionalUintValue(a.StackID),
		GitRef:        types.StringValue(a.GitRef),
		BuildMethod:   types.StringValue(a.BuildMethod),
		SourcePath:    managedString(cfg.SourcePath, a.SourcePath, cleanBuildPath),
		Dockerfile:    managedString(cfg.Dockerfile, a.Dockerfile, cleanBuildPath),
		BuildTarget:   managedString(cfg.BuildTarget, a.BuildTarget, identity[string]),
		BuildArgs:     cfg.BuildArgs,
		Entrypoint:    cfg.Entrypoint,
		MiabiEnv:      types.BoolValue(!a.MiabiEnvOff),
		ServerID:      types.Int64Value(int64(a.ServerID)),
		Location:      cfg.Location,
		Node:          types.StringValue(a.Node),
		Command:       cfg.Command,
		MemoryBytes:   types.Int64Value(a.MemoryBytes),
		NanoCPUs:      types.Int64Value(a.NanoCPUs),
		GPUCount:      types.Int64Value(a.GPUCount),
		GPUKind:       types.StringValue(a.GPUKind),
		GPUCaps:       gpuCapsValue(ctx, a.GPUCaps, cfg.GPUCaps, diags),
		RunAsUser:     types.StringValue(a.RunAsUser),
		RestartPolicy: types.StringValue(a.RestartPolicy),
		RuntimeKind:   types.StringValue(a.RuntimeKind),
		Replicas:      types.Int64Value(a.Replicas),
		PrimaryPort:   types.Int64Value(a.Port),
		Env:           cfg.Env,
		SecretEnv:     cfg.SecretEnv,
		RegistryID:    optionalUintValue(a.RegistryID),
		Deploy:        cfg.Deploy,
		DeployTimeout: cfg.DeployTimeout,
		ExternalLabel: types.StringValue(a.ExternalLabel),
		Status:        types.StringValue(a.Status),
	}
	if m.Deploy.IsNull() || m.Deploy.IsUnknown() {
		m.Deploy = types.BoolValue(true)
	}
	if m.DeployTimeout.IsNull() || m.DeployTimeout.IsUnknown() {
		m.DeployTimeout = types.Int64Value(600)
	}
	// The API clears the fields of the source the app is not on; null keeps them from showing as drift.
	for _, f := range []struct {
		val string
		dst *types.String
	}{
		{a.Image, &m.Image}, {a.Tag, &m.Tag},
		{a.GitRepo, &m.GitRepo}, {a.GitRef, &m.GitRef}, {a.BuildMethod, &m.BuildMethod},
	} {
		if f.val == "" {
			*f.dst = types.StringNull()
		}
	}
	if !cfg.Command.IsNull() && !cfg.Command.IsUnknown() {
		cmd, d := types.ListValueFrom(ctx, types.StringType, a.Command)
		diags.Append(d...)
		m.Command = cmd
	}
	if !cfg.Entrypoint.IsNull() && !cfg.Entrypoint.IsUnknown() {
		ep, d := types.ListValueFrom(ctx, types.StringType, a.Entrypoint)
		diags.Append(d...)
		m.Entrypoint = ep
	}
	if !cfg.BuildArgs.IsNull() && !cfg.BuildArgs.IsUnknown() {
		args, d := types.MapValueFrom(ctx, types.StringType, nonNilMap(a.BuildArgs))
		diags.Append(d...)
		m.BuildArgs = args
	}
	if env != nil || (cfg.Env.IsNull() && cfg.SecretEnv.IsNull()) {
		m.Env, m.SecretEnv = envFromAPI(ctx, env, cfg.Env, cfg.SecretEnv, diags)
	}
	// Mounts and ports are authoritative only once declared; an import or a config without blocks leaves the live ones alone.
	m.Mounts, m.Ports = types.SetValueMust(mountObjectType, nil), types.SetValueMust(portObjectType, nil)
	if len(cfg.Mounts.Elements()) > 0 {
		m.Mounts = mountsToSet(ctx, a.Mounts, diags)
	}
	if len(cfg.Ports.Elements()) > 0 {
		m.Ports = portsToSet(ctx, a.Ports, diags)
	}
	diags.Append(state.Set(ctx, m)...)
}

// deployRelevantChange reports whether the plan changes anything the running container sees.
func deployRelevantChange(plan, state applicationModel) bool {
	skip := map[string]bool{"DisplayName": true, "Deploy": true, "DeployTimeout": true, "ID": true, "UID": true, "ExternalLabel": true, "Status": true}
	pv, sv := reflect.ValueOf(plan), reflect.ValueOf(state)
	for i := 0; i < pv.NumField(); i++ {
		if skip[pv.Type().Field(i).Name] {
			continue
		}
		p, ok := pv.Field(i).Interface().(attr.Value)
		if !ok || p.IsUnknown() {
			continue
		}
		if !p.Equal(sv.Field(i).Interface().(attr.Value)) {
			return true
		}
	}
	return false
}

func sourceChanged(plan, state applicationModel) bool {
	if !plan.SourceType.IsNull() && !plan.SourceType.IsUnknown() &&
		plan.SourceType.ValueString() != state.SourceType.ValueString() {
		return true
	}
	changed := func(a, b types.String) bool {
		if a.IsNull() || a.IsUnknown() {
			return false
		}
		return a.ValueString() != b.ValueString()
	}
	repoChanged := !plan.GitRepoID.IsUnknown() && !plan.GitRepoID.IsNull() && !plan.GitRepoID.Equal(state.GitRepoID)
	return repoChanged || changed(plan.GitRepo, state.GitRepo) ||
		changed(plan.GitRef, state.GitRef) ||
		changed(plan.BuildMethod, state.BuildMethod)
}

// appSourceFrom builds a whole-source replacement; only the planned source type's fields are sent.
func appSourceFrom(plan applicationModel) client.AppSource {
	st := plan.SourceType.ValueString()
	if st == "" {
		if !plan.GitRepo.IsNull() && plan.GitRepo.ValueString() != "" {
			st = "git"
		} else {
			st = "image"
		}
	}
	if st == "git" {
		return client.AppSource{
			SourceType:      "git",
			GitRepositoryID: optionalUint(plan.GitRepoID),
			GitRepo:         plan.GitRepo.ValueString(),
			GitRef:          plan.GitRef.ValueString(),
			BuildMethod:     plan.BuildMethod.ValueString(),
			SourcePath:      plan.SourcePath.ValueString(),
			Dockerfile:      plan.Dockerfile.ValueString(),
			BuildTarget:     plan.BuildTarget.ValueString(),
		}
	}
	return client.AppSource{
		SourceType: "image",
		Image:      plan.Image.ValueString(),
		Tag:        plan.Tag.ValueString(),
		RegistryID: optionalUint(plan.RegistryID),
	}
}

// Only a changed, known node is sent, so an unrelated update never re-checks or clears the pin.
func changedNode(plan, state types.String) *string {
	if plan.IsUnknown() || plan.IsNull() || plan.ValueString() == state.ValueString() {
		return nil
	}
	n := plan.ValueString()
	return &n
}

// moveStack leaves the old stack before joining the new one, since Miabi refuses an app that is in another stack.
func (r *applicationResource) moveStack(ctx context.Context, id uint, from, to *uint, diags *diag.Diagnostics) {
	if from != nil {
		if err := r.client.RemoveStackApp(ctx, *from, id); err != nil && !client.IsNotFound(err) {
			diags.AddError("Unable to remove the application from its stack", err.Error())
			return
		}
	}
	if to != nil {
		if err := r.client.AddStackApp(ctx, *to, id); err != nil {
			diags.AddError("Unable to add the application to the stack", err.Error())
		}
	}
}
