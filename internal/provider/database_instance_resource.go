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
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*databaseInstanceResource)(nil)
	_ resource.ResourceWithConfigure   = (*databaseInstanceResource)(nil)
	_ resource.ResourceWithImportState = (*databaseInstanceResource)(nil)
)

func NewDatabaseInstanceResource() resource.Resource { return &databaseInstanceResource{} }

type databaseInstanceResource struct {
	client *client.Client
}

type databaseInstanceModel struct {
	ID        types.String `tfsdk:"id"`
	UID       types.String `tfsdk:"uid"`
	Name      types.String `tfsdk:"name"`
	Engine    types.String `tfsdk:"engine"`
	Version   types.String `tfsdk:"version"`
	ServerID  types.Int64  `tfsdk:"server_id"`
	Location  types.String `tfsdk:"location"`
	Node      types.String `tfsdk:"node"`
	SizeMB    types.Int64  `tfsdk:"size_mb"`
	Status    types.String `tfsdk:"status"`
	Host      types.String `tfsdk:"host"`
	Port      types.Int64  `tfsdk:"port"`
	AdminUser types.String `tfsdk:"admin_user"`
}

func (r *databaseInstanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_instance"
}

func (r *databaseInstanceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A managed database server (a container running Postgres, MySQL, MariaDB, " +
			"Redis, MongoDB, or libSQL). Create waits until the instance is running. Changing `version` " +
			"upgrades it in place; changing the name, engine or placement replaces the instance and destroys " +
			"its data. Destroy stops the instance first.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Stable numeric instance id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"uid": schema.StringAttribute{
				MarkdownDescription: "Portable instance uid.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Instance name. Changing it replaces the instance.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"engine": schema.StringAttribute{
				MarkdownDescription: "Database engine: `postgres`, `mysql`, `mariadb`, `redis`, " +
					"`mongodb`, or `libsql`. Immutable.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"version": schema.StringAttribute{
				MarkdownDescription: "Engine version/tag, e.g. `17-alpine`. Defaults to the engine's " +
					"default image. Changing it runs Miabi's in-place upgrade (a backup is taken first) and waits " +
					"for it; downgrades are refused.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"server_id": schema.Int64Attribute{
				MarkdownDescription: "Node to place the instance on (`0`/unset = the local node). Immutable.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace(), int64planmodifier.UseStateForUnknown()},
			},
			"location": schema.StringAttribute{
				MarkdownDescription: "Location to create the instance in (unset = the workspace's default location). Immutable.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringReplaceUnlessImported()},
			},
			"node": schema.StringAttribute{
				MarkdownDescription: "Node to place the instance on, by its fixed name, inside the location. Read back when unset. Immutable: the data does not move between nodes.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"size_mb": schema.Int64Attribute{
				MarkdownDescription: "Data-volume capacity in MB (`0`/unset = unspecified). Immutable.",
				Optional:            true,
				PlanModifiers:       []planmodifier.Int64{int64ReplaceUnlessImported()},
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "Current lifecycle status (e.g. running, stopped).",
				Computed:            true,
			},
			"host": schema.StringAttribute{
				MarkdownDescription: "In-cluster hostname other workloads connect to.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"port": schema.Int64Attribute{
				MarkdownDescription: "Service port.",
				Computed:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"admin_user": schema.StringAttribute{
				MarkdownDescription: "Admin username. The password is reveal-only and is not exposed here.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *databaseInstanceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *databaseInstanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan databaseInstanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.CreateDatabaseInstance(ctx, client.DatabaseInstanceCreate{
		Name:     plan.Name.ValueString(),
		Engine:   plan.Engine.ValueString(),
		Version:  plan.Version.ValueString(),
		ServerID: uint(plan.ServerID.ValueInt64()),
		Location: plan.Location.ValueString(),
		Node:     plan.Node.ValueString(),
		SizeMB:   int(plan.SizeMB.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create database instance", err.Error())
		return
	}
	m := dbInstanceToModel(d, plan.SizeMB)
	m.Location = plan.Location
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err = r.waitRunning(ctx, d.ID, "")
	if err != nil {
		resp.Diagnostics.AddError("Database instance did not become ready", err.Error())
		return
	}
	m = dbInstanceToModel(d, plan.SizeMB)
	m.Location = plan.Location
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

// waitRunning waits for provisioning, or an upgrade to version, to finish.
func (r *databaseInstanceResource) waitRunning(ctx context.Context, id uint, version string) (*client.DatabaseInstance, error) {
	var last *client.DatabaseInstance
	err := client.Poll(ctx, 3*time.Second, 30*time.Minute, func() (bool, error) {
		d, err := r.client.GetDatabaseInstance(ctx, id)
		if err != nil {
			return false, err
		}
		last = d
		if d.Upgrade != nil && d.Upgrade.Phase == "failed" && d.Upgrade.ToVersion == version {
			return false, fmt.Errorf("upgrade to %s failed: %s", version, d.Upgrade.Error)
		}
		switch d.Status {
		case "failed":
			return false, fmt.Errorf("instance status is failed")
		case "running":
			return version == "" || d.Upgrade == nil || d.Upgrade.Phase == "done", nil
		}
		return false, nil
	})
	return last, err
}

func (r *databaseInstanceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state databaseInstanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.GetDatabaseInstance(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read database instance", err.Error())
		return
	}
	m := dbInstanceToModel(d, state.SizeMB)
	m.Location = state.Location
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *databaseInstanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, nil)...)
	var plan, state databaseInstanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.GetDatabaseInstance(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read database instance", err.Error())
		return
	}
	if v := plan.Version.ValueString(); !plan.Version.IsUnknown() && v != "" && v != d.Version {
		if err := r.client.UpgradeDatabaseInstance(ctx, id, v); err != nil {
			resp.Diagnostics.AddError("Unable to upgrade database instance", err.Error())
			return
		}
		if d, err = r.waitRunning(ctx, id, v); err != nil {
			resp.Diagnostics.AddError("Database instance upgrade did not finish", err.Error())
			return
		}
	}
	m := dbInstanceToModel(d, plan.SizeMB)
	m.Location = plan.Location
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *databaseInstanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state databaseInstanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	err := client.Poll(ctx, 3*time.Second, 5*time.Minute, func() (bool, error) {
		err := r.client.DeleteDatabaseInstance(ctx, id)
		if err == nil || client.IsNotFound(err) {
			return true, nil
		}
		if !client.IsInUse(err) {
			return false, err
		}
		d, gerr := r.client.GetDatabaseInstance(ctx, id)
		if gerr != nil {
			return false, gerr
		}
		switch d.Status {
		case "running":
			if serr := r.client.StopDatabaseInstance(ctx, id); serr != nil {
				return false, fmt.Errorf("stop before delete: %w", serr)
			}
			return false, nil
		case "stopped", "failed":
			return false, err
		}
		return false, nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete database instance", err.Error())
	}
}

func (r *databaseInstanceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindDatabaseInstance, req, resp)
}

func dbInstanceToModel(d *client.DatabaseInstance, sizeMB types.Int64) databaseInstanceModel {
	return databaseInstanceModel{
		ID:        types.StringValue(uintToString(d.ID)),
		UID:       types.StringValue(d.UID),
		Name:      types.StringValue(d.Name),
		Engine:    types.StringValue(d.Engine),
		Version:   types.StringValue(d.Version),
		ServerID:  types.Int64Value(int64(d.ServerID)),
		Node:      types.StringValue(d.Node),
		SizeMB:    sizeMB,
		Status:    types.StringValue(d.Status),
		Host:      types.StringValue(d.Host),
		Port:      types.Int64Value(int64(d.Port)),
		AdminUser: types.StringValue(d.AdminUser),
	}
}
