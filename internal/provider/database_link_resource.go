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
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*databaseLinkResource)(nil)
	_ resource.ResourceWithConfigure   = (*databaseLinkResource)(nil)
	_ resource.ResourceWithImportState = (*databaseLinkResource)(nil)
)

func NewDatabaseLinkResource() resource.Resource { return &databaseLinkResource{} }

type databaseLinkResource struct {
	client *client.Client
}

type databaseLinkModel struct {
	ID            types.String `tfsdk:"id"`
	ApplicationID types.Int64  `tfsdk:"application_id"`
	InstanceID    types.Int64  `tfsdk:"instance_id"`
	DatabaseID    types.Int64  `tfsdk:"database_id"`
	EnvPrefix     types.String `tfsdk:"env_prefix"`
	EnvMap        types.Map    `tfsdk:"env_map"`
	EnvVars       types.List   `tfsdk:"env_vars"`
	Redeploy      types.Bool   `tfsdk:"redeploy"`
}

func (r *databaseLinkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_link"
}

func (r *databaseLinkResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Links a database to an application and injects its connection as environment " +
			"variables (`DB_URL`, `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`, and the deprecated " +
			"`DATABASE_URL`; Redis injects `REDIS_URL`, `REDIS_HOST`, `REDIS_PORT`, `REDIS_PASSWORD`). A deployed " +
			"app is redeployed so it picks them up. SQL, MongoDB and libSQL link one logical database (`database_id`); Redis links " +
			"the whole instance (omit `database_id`) and can be linked by several apps.\n\n" +
			"Import with `application_id/instance_id` (Redis) or `application_id/instance_id/database_id`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "`application_id/instance_id[/database_id]`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"application_id": schema.Int64Attribute{
				MarkdownDescription: "Application to link to. Immutable.",
				Required:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"instance_id": schema.Int64Attribute{
				MarkdownDescription: "Database instance. Immutable.",
				Required:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"database_id": schema.Int64Attribute{
				MarkdownDescription: "Logical database on the instance (e.g. `miabi_database.x.id`). Omit for Redis. Immutable.",
				Optional:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"env_prefix": schema.StringAttribute{
				MarkdownDescription: "Upper-snake prefix namespacing the injected vars, e.g. `ANALYTICS` gives `ANALYTICS_DB_URL`.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
				Validators:          []validator.String{envPrefixValidator{}},
			},
			"env_map": schema.MapAttribute{
				MarkdownDescription: "Renames a connection field's variable, keyed by field: `url`, `database_url`, " +
					"`host`, `port`, `name`, `user`, `password`. An empty name skips the field.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"env_vars": schema.ListAttribute{
				MarkdownDescription: "The variable names injected into the app.",
				ElementType:         types.StringType,
				Computed:            true,
			},
			"redeploy": schema.BoolAttribute{
				MarkdownDescription: "Redeploy an already deployed app after linking or changing the variables, and wait " +
					"for it (default `true`). With `false` the app picks them up at its next deploy.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
		},
	}
}

func (r *databaseLinkResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *databaseLinkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan databaseLinkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if !resp.Diagnostics.HasError() {
		r.redeploy(ctx, plan, &resp.Diagnostics)
	}
}

func (r *databaseLinkResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan databaseLinkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if !resp.Diagnostics.HasError() {
		r.redeploy(ctx, plan, &resp.Diagnostics)
	}
}

// apply serves both create and update, since the link PUT is the same call.
func (r *databaseLinkResource) apply(ctx context.Context, m *databaseLinkModel, diags *diag.Diagnostics) {
	in := client.DatabaseLink{EnvPrefix: m.EnvPrefix.ValueString()}
	if !m.EnvMap.IsNull() && !m.EnvMap.IsUnknown() {
		diags.Append(m.EnvMap.ElementsAs(ctx, &in.EnvMap, false)...)
		if diags.HasError() {
			return
		}
	}
	appID, instID, dbID := uint(m.ApplicationID.ValueInt64()), uint(m.InstanceID.ValueInt64()), uint(m.DatabaseID.ValueInt64())
	if err := r.client.LinkDatabase(ctx, appID, instID, dbID, in); err != nil {
		diags.AddError("Unable to link database", err.Error())
		return
	}
	m.ID = types.StringValue(linkID(appID, instID, dbID))
	link, err := r.find(ctx, appID, instID, dbID)
	if err != nil {
		diags.AddError("Unable to read database link", err.Error())
		return
	}
	vars, d := types.ListValueFrom(ctx, types.StringType, link.EnvVars)
	diags.Append(d...)
	m.EnvVars = vars
}

// redeploy rolls a deployed app so it sees the new variables; an app never deployed picks them up at its first deploy.
func (r *databaseLinkResource) redeploy(ctx context.Context, m databaseLinkModel, diags *diag.Diagnostics) {
	if !m.Redeploy.ValueBool() {
		return
	}
	appID := uint(m.ApplicationID.ValueInt64())
	app, err := r.client.GetApp(ctx, appID)
	if err != nil {
		diags.AddError("Unable to read application", err.Error())
		return
	}
	if app.Status != "created" {
		deployApp(ctx, r.client, appID, 600, diags)
	}
}

func (r *databaseLinkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state databaseLinkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	appID, instID, dbID := uint(state.ApplicationID.ValueInt64()), uint(state.InstanceID.ValueInt64()), uint(state.DatabaseID.ValueInt64())
	link, err := r.find(ctx, appID, instID, dbID)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read database link", err.Error())
		return
	}
	state.ID = types.StringValue(linkID(appID, instID, dbID))
	state.EnvPrefix = types.StringValue(link.EnvPrefix)
	if len(link.EnvMap) > 0 {
		mv, d := types.MapValueFrom(ctx, types.StringType, link.EnvMap)
		resp.Diagnostics.Append(d...)
		state.EnvMap = mv
	} else {
		state.EnvMap = types.MapNull(types.StringType)
	}
	vars, d := types.ListValueFrom(ctx, types.StringType, link.EnvVars)
	resp.Diagnostics.Append(d...)
	state.EnvVars = vars
	if state.Redeploy.IsNull() {
		state.Redeploy = types.BoolValue(true)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *databaseLinkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state databaseLinkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.UnlinkDatabase(ctx, uint(state.ApplicationID.ValueInt64()), uint(state.InstanceID.ValueInt64()), uint(state.DatabaseID.ValueInt64()))
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to unlink database", err.Error())
	}
}

func (r *databaseLinkResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) < 2 || len(parts) > 3 {
		resp.Diagnostics.AddError("Invalid import id",
			fmt.Sprintf("Expected \"application/instance[/database]\" (ids or names), got %q.", req.ID))
		return
	}
	appID, err := resolveRef(ctx, parts[0], func(n string) (uint, error) { return r.client.LookupID(ctx, client.KindApplication, n) })
	if err != nil {
		resp.Diagnostics.AddError("Cannot import", err.Error())
		return
	}
	instID, err := resolveRef(ctx, parts[1], func(n string) (uint, error) { return r.client.LookupID(ctx, client.KindDatabaseInstance, n) })
	if err != nil {
		resp.Diagnostics.AddError("Cannot import", err.Error())
		return
	}
	var dbID uint
	if len(parts) == 3 {
		if dbID, err = resolveRef(ctx, parts[2], func(n string) (uint, error) { return r.client.LookupDatabaseID(ctx, instID, n) }); err != nil {
			resp.Diagnostics.AddError("Cannot import", err.Error())
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("database_id"), int64(dbID))...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("application_id"), int64(appID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("instance_id"), int64(instID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), linkID(appID, instID, dbID))...)
}

// find matches the instance link when dbID is 0.
func (r *databaseLinkResource) find(ctx context.Context, appID, instID, dbID uint) (*client.AppDatabase, error) {
	list, err := r.client.AppDatabases(ctx, appID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		l := &list[i]
		if dbID == 0 && l.Kind == "instance" && l.ID == instID {
			return l, nil
		}
		if dbID != 0 && l.Kind != "instance" && l.ID == dbID {
			return l, nil
		}
	}
	return nil, &client.APIError{StatusCode: 404, Code: "not_found", Message: "database link not found"}
}

func linkID(appID, instID, dbID uint) string {
	if dbID == 0 {
		return fmt.Sprintf("%d/%d", appID, instID)
	}
	return fmt.Sprintf("%d/%d/%d", appID, instID, dbID)
}

var envPrefixRe = regexp.MustCompile(`^([A-Z0-9]+(_[A-Z0-9]+)*)?$`)

// envPrefixValidator requires the upper-snake form the server normalizes to, so the stored prefix never drifts.
type envPrefixValidator struct{}

func (envPrefixValidator) Description(context.Context) string {
	return "must be upper-snake case, e.g. ANALYTICS"
}

func (v envPrefixValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v envPrefixValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !envPrefixRe.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid env prefix", v.Description(ctx))
	}
}
