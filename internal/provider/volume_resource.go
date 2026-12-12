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
	"cmp"
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*volumeResource)(nil)
	_ resource.ResourceWithConfigure   = (*volumeResource)(nil)
	_ resource.ResourceWithImportState = (*volumeResource)(nil)
)

func NewVolumeResource() resource.Resource { return &volumeResource{} }

type volumeResource struct {
	client *client.Client
}

type volumeModel struct {
	ID         types.String `tfsdk:"id"`
	UID        types.String `tfsdk:"uid"`
	Name       types.String `tfsdk:"name"`
	DockerName types.String `tfsdk:"docker_name"`
	ServerID   types.Int64  `tfsdk:"server_id"`
	Location   types.String `tfsdk:"location"`
	Node       types.String `tfsdk:"node"`
	SizeMB     types.Int64  `tfsdk:"size_mb"`
	Driver     types.String `tfsdk:"driver"`
	SizeBytes  types.Int64  `tfsdk:"size_bytes"`
}

func (r *volumeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_volume"
}

func (r *volumeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A managed persistent volume. Growing `size_mb` expands it in place; changing " +
			"any other argument, or shrinking it, replaces the volume and its data. A volume that is still " +
			"mounted by an application cannot be deleted.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Stable numeric volume id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"uid": schema.StringAttribute{
				MarkdownDescription: "Portable volume uid.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Volume name. Changing it replaces the volume.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"docker_name": schema.StringAttribute{
				MarkdownDescription: "Underlying Docker volume name (immutable).",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"server_id": schema.Int64Attribute{
				MarkdownDescription: "Node to place the volume on (`0`/unset = the local node). Immutable.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace(), int64planmodifier.UseStateForUnknown()},
			},
			"location": schema.StringAttribute{
				MarkdownDescription: "Location to create the volume in (unset = the workspace's default location). Immutable.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringReplaceUnlessImported()},
			},
			"node": schema.StringAttribute{
				MarkdownDescription: "Node to place the volume on, by its fixed name, inside the location. Read back when unset. Immutable: the data does not move between nodes.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"size_mb": schema.Int64Attribute{
				MarkdownDescription: "Declared capacity in MB (unset = uncapped). Growing it expands the volume in place; " +
					"shrinking it, or adding or removing a cap, replaces the volume.",
				Optional:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplaceIf(sizeChangeNeedsReplace, "Only growing an existing cap is done in place.", "Only growing an existing cap is done in place.")},
			},
			"driver": schema.StringAttribute{
				MarkdownDescription: "Volume driver: `local` (default), `nfs`, `cifs` or `host`. Immutable.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringReplaceUnlessImported(), stringplanmodifier.UseStateForUnknown()},
			},
			"size_bytes": schema.Int64Attribute{
				MarkdownDescription: "Declared capacity in bytes (`0` = uncapped).",
				Computed:            true,
			},
		},
	}
}

func (r *volumeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *volumeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan volumeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := client.VolumeCreate{
		Name:     plan.Name.ValueString(),
		ServerID: uint(plan.ServerID.ValueInt64()),
		Location: plan.Location.ValueString(),
		Node:     plan.Node.ValueString(),
		SizeMB:   int(plan.SizeMB.ValueInt64()),
		Driver:   plan.Driver.ValueString(),
	}
	v, err := r.client.CreateVolume(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create volume", err.Error())
		return
	}
	model := volumeToModel(v)
	model.SizeMB, model.Location = plan.SizeMB, plan.Location
	if !plan.Driver.IsUnknown() && !plan.Driver.IsNull() {
		model.Driver = plan.Driver
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *volumeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state volumeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := r.client.GetVolume(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read volume", err.Error())
		return
	}
	model := volumeToModel(v)
	model.SizeMB, model.Location = state.SizeMB, state.Location
	if state.SizeMB.IsNull() && v.SizeBytes > 0 {
		model.SizeMB = types.Int64Value(v.SizeBytes / (1024 * 1024))
	}
	// The server reports the live Docker driver, which is "local" for nfs/cifs and absent for host volumes.
	if !state.Driver.IsNull() && state.Driver.ValueString() != "" {
		model.Driver = state.Driver
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *volumeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, nil)...)
	var plan, state volumeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !state.SizeMB.IsNull() && plan.SizeMB.ValueInt64() > state.SizeMB.ValueInt64() {
		if err := r.client.ExpandVolume(ctx, id, int(plan.SizeMB.ValueInt64())); err != nil {
			resp.Diagnostics.AddError("Unable to expand volume", err.Error())
			return
		}
	}
	v, err := r.client.GetVolume(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read volume after update", err.Error())
		return
	}
	model := volumeToModel(v)
	model.SizeMB, model.Location, model.Driver = plan.SizeMB, plan.Location, state.Driver
	if !plan.Driver.IsUnknown() && !plan.Driver.IsNull() {
		model.Driver = plan.Driver
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func sizeChangeNeedsReplace(ctx context.Context, req planmodifier.Int64Request, resp *int64planmodifier.RequiresReplaceIfFuncResponse) {
	old, planned := req.StateValue, req.PlanValue
	if old.IsNull() && imported(ctx, req.Private) {
		return
	}
	resp.RequiresReplace = old.IsNull() || planned.IsNull() || planned.IsUnknown() || planned.ValueInt64() < old.ValueInt64()
}

func (r *volumeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state volumeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteVolume(ctx, id); err != nil {
		if client.IsNotFound(err) {
			return
		}
		if client.IsInUse(err) {
			resp.Diagnostics.AddError("Volume is in use",
				fmt.Sprintf("The volume is still mounted by an application and cannot be deleted: %s", err.Error()))
			return
		}
		resp.Diagnostics.AddError("Unable to delete volume", err.Error())
	}
}

func (r *volumeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindVolume, req, resp)
}

func volumeToModel(v *client.Volume) volumeModel {
	m := volumeModel{
		ID:         types.StringValue(uintToString(v.ID)),
		UID:        types.StringValue(v.UID),
		Name:       types.StringValue(v.Name),
		DockerName: types.StringValue(v.DockerName),
		ServerID:   types.Int64Value(int64(v.ServerID)),
		Node:       types.StringValue(v.Node),
		Driver:     types.StringValue(cmp.Or(v.Driver, "local")),
		SizeBytes:  types.Int64Value(v.SizeBytes),
		SizeMB:     types.Int64Null(),
	}
	return m
}
