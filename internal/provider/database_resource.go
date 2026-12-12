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
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*databaseResource)(nil)
	_ resource.ResourceWithConfigure   = (*databaseResource)(nil)
	_ resource.ResourceWithImportState = (*databaseResource)(nil)
)

func NewDatabaseResource() resource.Resource { return &databaseResource{} }

type databaseResource struct {
	client *client.Client
}

type databaseModel struct {
	ID            types.String `tfsdk:"id"`
	UID           types.String `tfsdk:"uid"`
	InstanceID    types.Int64  `tfsdk:"instance_id"`
	Name          types.String `tfsdk:"name"`
	ApplicationID types.Int64  `tfsdk:"application_id"`
	Username      types.String `tfsdk:"username"`
	EnvPrefix     types.String `tfsdk:"env_prefix"`
	Status        types.String `tfsdk:"status"`
}

func (r *databaseResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database"
}

func (r *databaseResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A logical database created on a `miabi_database_instance`. Changing the name or " +
			"instance replaces the database and its data. To attach it to an application, prefer " +
			"`miabi_database_link`, which also controls the injected variable names.\n\n" +
			"Import with `instance_id/database_id`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Stable numeric database id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"uid": schema.StringAttribute{
				MarkdownDescription: "Portable database uid.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"instance_id": schema.Int64Attribute{
				MarkdownDescription: "Id of the owning database instance. Immutable.",
				Required:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Logical database name. Immutable.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"application_id": schema.Int64Attribute{
				MarkdownDescription: "Application the database is attached to. Setting it attaches the database at " +
					"create (or moves it on change); left unset, it reports the attachment a `miabi_database_link` made.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"username": schema.StringAttribute{
				MarkdownDescription: "Generated database user. The password is reveal-only; not exposed here.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"env_prefix": schema.StringAttribute{
				MarkdownDescription: "Prefix used for the injected connection env vars when attached to an app.",
				Computed:            true,
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "Current status.",
				Computed:            true,
			},
		},
	}
}

func (r *databaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *databaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan databaseModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.DatabaseCreate{Name: plan.Name.ValueString()}
	if !plan.ApplicationID.IsNull() && plan.ApplicationID.ValueInt64() > 0 {
		appID := uint(plan.ApplicationID.ValueInt64())
		in.ApplicationID = &appID
	}
	d, err := r.client.CreateDatabase(ctx, uint(plan.InstanceID.ValueInt64()), in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create database", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, databaseToModel(d))...)
}

func (r *databaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state databaseModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.GetDatabase(ctx, uint(state.InstanceID.ValueInt64()), id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read database", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, databaseToModel(d))...)
}

func (r *databaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state databaseModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	instID, id := uint(state.InstanceID.ValueInt64()), parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if want := plan.ApplicationID; !want.IsUnknown() && !want.IsNull() && !want.Equal(state.ApplicationID) {
		if old := optionalUint(state.ApplicationID); old != nil {
			if err := r.client.UnlinkDatabase(ctx, *old, instID, id); err != nil && !client.IsNotFound(err) {
				resp.Diagnostics.AddError("Unable to detach database", err.Error())
				return
			}
		}
		if err := r.client.LinkDatabase(ctx, uint(want.ValueInt64()), instID, id, client.DatabaseLink{}); err != nil {
			resp.Diagnostics.AddError("Unable to attach database", err.Error())
			return
		}
	}
	d, err := r.client.GetDatabase(ctx, instID, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read database", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, databaseToModel(d))...)
}

func (r *databaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state databaseModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteDatabase(ctx, uint(state.InstanceID.ValueInt64()), id); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Unable to delete database", err.Error())
	}
}

// ImportState takes "instance_id/database_id": a logical database has no GET-one, so the instance id is needed.
func (r *databaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	inst, db, ok := strings.Cut(req.ID, "/")
	if !ok || inst == "" || db == "" {
		resp.Diagnostics.AddError("Invalid import id",
			fmt.Sprintf("Expected \"instance/database\" (ids or names), got %q.", req.ID))
		return
	}
	instID, err := resolveRef(ctx, inst, func(n string) (uint, error) { return r.client.LookupID(ctx, client.KindDatabaseInstance, n) })
	if err != nil {
		resp.Diagnostics.AddError("Cannot import", err.Error())
		return
	}
	dbID, err := resolveRef(ctx, db, func(n string) (uint, error) { return r.client.LookupDatabaseID(ctx, instID, n) })
	if err != nil {
		resp.Diagnostics.AddError("Cannot import", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("instance_id"), int64(instID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), uintToString(dbID))...)
}

func databaseToModel(d *client.Database) databaseModel {
	m := databaseModel{
		ID:            types.StringValue(uintToString(d.ID)),
		UID:           types.StringValue(d.UID),
		InstanceID:    types.Int64Value(int64(d.InstanceID)),
		Name:          types.StringValue(d.Name),
		ApplicationID: types.Int64Null(),
		Username:      types.StringValue(d.Username),
		EnvPrefix:     types.StringValue(d.EnvPrefix),
		Status:        types.StringValue(d.Status),
	}
	if d.ApplicationID != nil && *d.ApplicationID > 0 {
		m.ApplicationID = types.Int64Value(int64(*d.ApplicationID))
	}
	return m
}
