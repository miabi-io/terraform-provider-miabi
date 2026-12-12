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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*routeResource)(nil)
	_ resource.ResourceWithConfigure   = (*routeResource)(nil)
	_ resource.ResourceWithImportState = (*routeResource)(nil)
)

func NewRouteResource() resource.Resource { return &routeResource{} }

type routeResource struct {
	client *client.Client
}

type routeModel struct {
	ID                types.String `tfsdk:"id"`
	Name              types.String `tfsdk:"name"`
	ApplicationID     types.Int64  `tfsdk:"application_id"`
	Hosts             types.List   `tfsdk:"hosts"`
	Path              types.String `tfsdk:"path"`
	Methods           types.List   `tfsdk:"methods"`
	Middlewares       types.List   `tfsdk:"middlewares"`
	Rewrite           types.String `tfsdk:"rewrite"`
	TargetPort        types.Int64  `tfsdk:"target_port"`
	TLSMode           types.String `tfsdk:"tls_mode"`
	CertificateID     types.Int64  `tfsdk:"certificate_id"`
	Enabled           types.Bool   `tfsdk:"enabled"`
	ExploitProtection types.Bool   `tfsdk:"exploit_protection"`
	Status            types.String `tfsdk:"status"`
}

func (r *routeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_route"
}

func (r *routeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Publishes an application through the gateway on one or more hostnames. Each host " +
			"must belong to a domain added to the workspace, and the gateway serves it once that domain is " +
			"verified; until then the apply warns that the route is offline.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Numeric route id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Route handle, a lowercase slug unique in the workspace.",
				Required:            true,
			},
			"application_id": schema.Int64Attribute{
				MarkdownDescription: "Application the route sends traffic to. Changing it replaces the route.",
				Required:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"hosts": schema.ListAttribute{
				MarkdownDescription: "Hostnames the route answers on, e.g. `[\"app.example.com\"]`.",
				Required:            true,
				ElementType:         types.StringType,
			},
			"path": schema.StringAttribute{
				MarkdownDescription: "Path prefix to match (default `/`).",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"methods": schema.ListAttribute{
				MarkdownDescription: "HTTP methods to match; unset matches all.",
				Optional:            true,
				ElementType:         types.StringType,
			},
			"middlewares": schema.ListAttribute{
				MarkdownDescription: "Names of `miabi_middleware` policies to apply, in order.",
				Optional:            true,
				ElementType:         types.StringType,
			},
			"rewrite": schema.StringAttribute{
				MarkdownDescription: "Path the matched prefix is rewritten to before reaching the app.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
			},
			"target_port": schema.Int64Attribute{
				MarkdownDescription: "Container port to send traffic to (`0` = the app's primary port).",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(0),
			},
			"tls_mode": schema.StringAttribute{
				MarkdownDescription: "`acme` (automatic certificate), `custom` (with `certificate_id`) or `none`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"certificate_id": schema.Int64Attribute{
				MarkdownDescription: "Workspace certificate to serve when `tls_mode` is `custom`.",
				Optional:            true,
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the gateway serves the route (default `true`).",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"exploit_protection": schema.BoolAttribute{
				MarkdownDescription: "Block common exploit probes at the gateway. Unset keeps the workspace default.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "Gateway sync status.",
				Computed:            true,
			},
		},
	}
}

func (r *routeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *routeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan routeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := routeInput(ctx, plan, &resp.Diagnostics)
	in.ApplicationID = uint(plan.ApplicationID.ValueInt64())
	if resp.Diagnostics.HasError() {
		return
	}
	rt, err := r.client.CreateRoute(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create route", err.Error())
		return
	}
	routeWarning(rt, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, routeToModel(ctx, rt, plan, &resp.Diagnostics))...)
}

func (r *routeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state routeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	rt, err := r.client.GetRoute(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read route", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, routeToModel(ctx, rt, state, &resp.Diagnostics))...)
}

func (r *routeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state routeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	in := routeInput(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	rt, err := r.client.UpdateRoute(ctx, id, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update route", err.Error())
		return
	}
	routeWarning(rt, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, routeToModel(ctx, rt, plan, &resp.Diagnostics))...)
}

func (r *routeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state routeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteRoute(ctx, id); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete route", err.Error())
	}
}

func (r *routeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindRoute, req, resp)
}

func routeInput(ctx context.Context, m routeModel, diags *diag.Diagnostics) client.RouteInput {
	in := client.RouteInput{
		Name:          m.Name.ValueString(),
		Hosts:         stringList(ctx, m.Hosts, diags),
		Methods:       stringList(ctx, m.Methods, diags),
		Middlewares:   stringList(ctx, m.Middlewares, diags),
		Rewrite:       m.Rewrite.ValueString(),
		TargetPort:    m.TargetPort.ValueInt64(),
		CertificateID: optionalUint(m.CertificateID),
	}
	if !m.Path.IsUnknown() {
		in.Path = m.Path.ValueString()
	}
	if !m.TLSMode.IsUnknown() {
		in.TLSMode = m.TLSMode.ValueString()
	}
	if !m.Enabled.IsUnknown() && !m.Enabled.IsNull() {
		v := m.Enabled.ValueBool()
		in.Enabled = &v
	}
	if !m.ExploitProtection.IsUnknown() && !m.ExploitProtection.IsNull() {
		v := m.ExploitProtection.ValueBool()
		in.ExploitProtection = &v
	}
	return in
}

func routeToModel(ctx context.Context, rt *client.Route, cfg routeModel, diags *diag.Diagnostics) routeModel {
	return routeModel{
		ID:                types.StringValue(uintToString(rt.ID)),
		Name:              types.StringValue(rt.Name),
		ApplicationID:     types.Int64Value(int64(rt.ApplicationID)),
		Hosts:             listValue(ctx, rt.Hosts, cfg.Hosts, lowerDedupe, diags),
		Path:              types.StringValue(rt.Path),
		Methods:           listValue(ctx, rt.Methods, cfg.Methods, identity, diags),
		Middlewares:       listValue(ctx, rt.Middlewares, cfg.Middlewares, identity, diags),
		Rewrite:           types.StringValue(rt.Rewrite),
		TargetPort:        types.Int64Value(rt.TargetPort),
		TLSMode:           types.StringValue(rt.TLSMode),
		CertificateID:     optionalUintValue(rt.CertificateID),
		Enabled:           types.BoolValue(rt.Enabled),
		ExploitProtection: types.BoolValue(rt.ExploitProtection),
		Status:            types.StringValue(rt.Status),
	}
}

// listValue keeps an unset list null while the API reports it empty, so omitting it never reads as drift.
func listValue(ctx context.Context, api []string, cfg types.List, norm func([]string) []string, diags *diag.Diagnostics) types.List {
	if api == nil {
		api = []string{}
	}
	if equivalentStrings(ctx, cfg, api, norm) {
		return cfg
	}
	if len(api) == 0 && cfg.IsNull() {
		return types.ListNull(types.StringType)
	}
	v, d := types.ListValueFrom(ctx, types.StringType, api)
	diags.Append(d...)
	return v
}

func routeWarning(rt *client.Route, diags *diag.Diagnostics) {
	if rt.Status == "offline" && rt.StatusReason != "" {
		diags.AddWarning("Route saved but not served", rt.StatusReason)
	}
}
