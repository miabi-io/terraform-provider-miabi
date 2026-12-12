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
	"bytes"
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*middlewareResource)(nil)
	_ resource.ResourceWithConfigure   = (*middlewareResource)(nil)
	_ resource.ResourceWithImportState = (*middlewareResource)(nil)
)

func NewMiddlewareResource() resource.Resource { return &middlewareResource{} }

type middlewareResource struct {
	client *client.Client
}

// middlewareModel carries the rule as JSON, not a typed object, since a typed copy of the gateway catalogue would go stale.
type middlewareModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	DisplayName types.String `tfsdk:"display_name"`
	Type        types.String `tfsdk:"type"`
	Paths       types.List   `tfsdk:"paths"`
	RuleJSON    types.String `tfsdk:"rule_json"`
}

func (r *middlewareResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_middleware"
}

func (r *middlewareResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Goma Gateway middleware — a rate limit, basic auth, an access policy — " +
			"owned by the workspace and referenced by routes. A middleware belongs to the workspace, " +
			"not to one route, so the same policy can guard several routes and be tuned in one place.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Stable numeric middleware id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Middleware name (`^[a-z0-9][a-z0-9-]*$`). This is the name routes " +
					"reference, and the name the gateway config carries.",
				Required: true,
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Free-text label shown in the console. Defaults to `name`. Set at creation: changing it replaces the middleware.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "The middleware type, e.g. `rateLimit`, `basicAuth`, `accessPolicy`. " +
					"See the [middleware reference](https://miabi.io/docs/middlewares/reference) for every " +
					"type and its rule fields.",
				Required: true,
			},
			"paths": schema.ListAttribute{
				MarkdownDescription: "Request paths the middleware applies to (regular expressions, matched " +
					"case-insensitively and unanchored). Omit to apply it to everything the route serves.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"rule_json": schema.StringAttribute{
				MarkdownDescription: "The type's own configuration, as a JSON document — use `jsonencode({…})`. " +
					"It is free-form because the shape belongs to the middleware type. Secret fields " +
					"(a basic-auth password, an OIDC client secret) are encrypted at rest and read back " +
					"redacted, so Terraform keeps the configured value for those rather than reporting " +
					"perpetual drift; every other field still surfaces out-of-band changes.",
				Optional:  true,
				Sensitive: true,
			},
		},
	}
}

func (r *middlewareResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *middlewareResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan middlewareModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	rule := decodeRuleJSON(plan.RuleJSON, &resp.Diagnostics)
	paths := stringList(ctx, plan.Paths, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	m, err := r.client.CreateMiddleware(ctx, client.MiddlewareCreate{
		Name:        plan.Name.ValueString(),
		DisplayName: plan.DisplayName.ValueString(),
		Type:        plan.Type.ValueString(),
		Paths:       paths,
		Rule:        rule,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create middleware", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, middlewareToModel(ctx, m, plan, &resp.Diagnostics))...)
}

func (r *middlewareResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state middlewareModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	m, err := r.client.GetMiddleware(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read middleware", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, middlewareToModel(ctx, m, state, &resp.Diagnostics))...)
}

func (r *middlewareResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state middlewareModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	rule := decodeRuleJSON(plan.RuleJSON, &resp.Diagnostics)
	paths := stringList(ctx, plan.Paths, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	m, err := r.client.UpdateMiddleware(ctx, id, client.MiddlewareUpdate{
		Name:  plan.Name.ValueString(),
		Type:  plan.Type.ValueString(),
		Paths: paths,
		Rule:  rule,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update middleware", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, middlewareToModel(ctx, m, plan, &resp.Diagnostics))...)
}

func (r *middlewareResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state middlewareModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteMiddleware(ctx, id); err != nil {
		if client.IsNotFound(err) {
			return
		}
		if client.IsInUse(err) {
			resp.Diagnostics.AddError("Middleware is in use",
				"The middleware is attached to one or more routes and cannot be deleted: "+err.Error())
			return
		}
		resp.Diagnostics.AddError("Unable to delete middleware", err.Error())
	}
}

func (r *middlewareResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindMiddleware, req, resp)
}

// middlewareToModel restores redacted secrets from prior (config on write, state on read) so "***" never lands in state.
func middlewareToModel(ctx context.Context, m *client.Middleware, prior middlewareModel, diags *diag.Diagnostics) middlewareModel {
	model := middlewareModel{
		ID:          types.StringValue(uintToString(m.ID)),
		Name:        types.StringValue(m.Name),
		DisplayName: types.StringValue(m.DisplayName),
		Type:        types.StringValue(m.Type),
		Paths:       pathsListValue(ctx, m.Paths, prior.Paths, diags),
		RuleJSON:    mergeRuleJSON(m.Rule, prior.RuleJSON),
	}
	return model
}

func mergeRuleJSON(live map[string]any, prior types.String) types.String {
	if len(live) == 0 {
		if prior.IsNull() {
			return types.StringNull()
		}
		return types.StringValue("{}")
	}
	var priorRule map[string]any
	if !prior.IsNull() && prior.ValueString() != "" {
		_ = json.Unmarshal([]byte(prior.ValueString()), &priorRule)
	}
	// encoding/json sorts map keys, keeping rule_json byte-stable so an untouched middleware never plans a change.
	b, err := json.Marshal(restoreRedacted(live, priorRule))
	if err != nil {
		return prior
	}
	// Same document, different formatting (a heredoc, file()): keep the configured text so the apply is consistent.
	if priorRule != nil {
		if pb, err := json.Marshal(priorRule); err == nil && bytes.Equal(pb, b) {
			return prior
		}
	}
	return types.StringValue(string(b))
}

// restoreRedacted works at any depth: a basicAuth password sits inside a list of user objects.
func restoreRedacted(live, prior map[string]any) map[string]any {
	out := make(map[string]any, len(live))
	for k, v := range live {
		var pv any
		if prior != nil {
			pv = prior[k]
		}
		out[k] = restoreRedactedValue(v, pv)
	}
	return out
}

func restoreRedactedValue(live, prior any) any {
	switch t := live.(type) {
	case string:
		if t == client.RedactedSentinel && prior != nil {
			return prior
		}
		return t
	case map[string]any:
		pm, _ := prior.(map[string]any)
		return restoreRedacted(t, pm)
	case []any:
		pl, _ := prior.([]any)
		out := make([]any, len(t))
		for i := range t {
			var pv any
			if i < len(pl) {
				pv = pl[i]
			}
			out[i] = restoreRedactedValue(t[i], pv)
		}
		return out
	default:
		return live
	}
}

// pathsListValue returns null for an empty list so an omitted `paths` never diffs against `[]`.
// pathsListValue keeps an explicit empty list as configured; the API answers null for both.
func pathsListValue(ctx context.Context, paths []string, prior types.List, diags *diag.Diagnostics) types.List {
	if len(paths) == 0 {
		if !prior.IsNull() && !prior.IsUnknown() && len(prior.Elements()) == 0 {
			return prior
		}
		return types.ListNull(types.StringType)
	}
	l, d := types.ListValueFrom(ctx, types.StringType, paths)
	diags.Append(d...)
	return l
}

func decodeRuleJSON(s types.String, diags *diag.Diagnostics) map[string]any {
	if s.IsNull() || s.ValueString() == "" {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(s.ValueString()), &out); err != nil {
		diags.AddAttributeError(path.Root("rule_json"), "Invalid rule JSON",
			"rule_json must be a JSON object — build it with jsonencode({…}): "+err.Error())
		return nil
	}
	return out
}
