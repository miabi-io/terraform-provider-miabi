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

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var mountObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"volume_id": types.Int64Type,
	"path":      types.StringType,
}}

var portObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"container_port": types.Int64Type,
	"protocol":       types.StringType,
	"scheme":         types.StringType,
	"name":           types.StringType,
}}

func stringList(ctx context.Context, l types.List, diags *diag.Diagnostics) []string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	var out []string
	diags.Append(l.ElementsAs(ctx, &out, false)...)
	return out
}

// mountSet keys mounts by volume_id, which is unique because a volume may be mounted only once.
func mountSet(ctx context.Context, s types.Set, diags *diag.Diagnostics) map[uint]string {
	out := map[uint]string{}
	if s.IsNull() || s.IsUnknown() {
		return out
	}
	var mounts []appMountModel
	diags.Append(s.ElementsAs(ctx, &mounts, false)...)
	for _, m := range mounts {
		out[uint(m.VolumeID.ValueInt64())] = m.Path.ValueString()
	}
	return out
}

func mountsToSet(ctx context.Context, mounts []client.AppMount, diags *diag.Diagnostics) types.Set {
	elems := make([]attr.Value, 0, len(mounts))
	for _, m := range mounts {
		// Config and host mounts share the list with volume_id 0; they are not managed here.
		if m.VolumeID == 0 {
			continue
		}
		obj, d := types.ObjectValue(mountObjectType.AttrTypes, map[string]attr.Value{
			"volume_id": types.Int64Value(int64(m.VolumeID)),
			"path":      types.StringValue(m.Path),
		})
		diags.Append(d...)
		elems = append(elems, obj)
	}
	set, d := types.SetValue(mountObjectType, elems)
	diags.Append(d...)
	return set
}

func stringSet(ctx context.Context, s types.Set, diags *diag.Diagnostics) []string {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	var out []string
	diags.Append(s.ElementsAs(ctx, &out, false)...)
	return out
}

// An unset attribute stays null while the API reports none, so omitting it never reads as drift.
func gpuCapsValue(ctx context.Context, api []string, cfg types.Set, diags *diag.Diagnostics) types.Set {
	if equivalentStrings(ctx, cfg, sortedLowerDedupe(api), sortedLowerDedupe) {
		return cfg
	}
	if len(api) == 0 && cfg.IsNull() {
		return types.SetNull(types.StringType)
	}
	v, d := types.SetValueFrom(ctx, types.StringType, api)
	diags.Append(d...)
	return v
}

func stringMap(ctx context.Context, m types.Map, diags *diag.Diagnostics) map[string]string {
	out := map[string]string{}
	if m.IsNull() || m.IsUnknown() {
		return out
	}
	diags.Append(m.ElementsAs(ctx, &out, false)...)
	return out
}

func portList(ctx context.Context, s types.Set, diags *diag.Diagnostics) []client.AppPort {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	var ports []appPortModel
	diags.Append(s.ElementsAs(ctx, &ports, false)...)
	out := make([]client.AppPort, 0, len(ports))
	for _, p := range ports {
		out = append(out, client.AppPort{
			ContainerPort: p.ContainerPort.ValueInt64(),
			Protocol:      p.Protocol.ValueString(),
			Scheme:        p.Scheme.ValueString(),
			Name:          p.Name.ValueString(),
		})
	}
	return out
}

func portsToSet(ctx context.Context, ports []client.AppPort, diags *diag.Diagnostics) types.Set {
	elems := make([]attr.Value, 0, len(ports))
	for _, p := range ports {
		obj, d := types.ObjectValue(portObjectType.AttrTypes, map[string]attr.Value{
			"container_port": types.Int64Value(p.ContainerPort),
			"protocol":       types.StringValue(cmp.Or(p.Protocol, "tcp")),
			"scheme":         types.StringValue(cmp.Or(p.Scheme, "http")),
			"name":           types.StringValue(p.Name),
		})
		diags.Append(d...)
		elems = append(elems, obj)
	}
	set, d := types.SetValue(portObjectType, elems)
	diags.Append(d...)
	return set
}

// envFromAPI keeps the managed keys that still exist; a secret's value is never returned, so the known one is kept.
func envFromAPI(ctx context.Context, api []client.AppEnvVar, plain, secret types.Map, diags *diag.Diagnostics) (types.Map, types.Map) {
	byKey := map[string]client.AppEnvVar{}
	for _, v := range api {
		byKey[v.Key] = v
	}
	filter := func(managed types.Map, wantSecret bool) types.Map {
		if managed.IsNull() || managed.IsUnknown() {
			return types.MapNull(types.StringType)
		}
		out := map[string]string{}
		for k, v := range stringMap(ctx, managed, diags) {
			cur, ok := byKey[k]
			if !ok || cur.IsSecret != wantSecret {
				continue
			}
			if wantSecret {
				out[k] = v
			} else {
				out[k] = cur.Value
			}
		}
		m, d := types.MapValueFrom(ctx, types.StringType, out)
		diags.Append(d...)
		return m
	}
	return filter(plain, false), filter(secret, true)
}

// keepUnlessSourceChanges keeps an unset source field's state value while the source type stays the same.
type keepUnlessSourceChanges struct{}

func (keepUnlessSourceChanges) Description(context.Context) string {
	return "Keeps the current value unless source_type changes."
}

func (m keepUnlessSourceChanges) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (keepUnlessSourceChanges) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.State.Raw.IsNull() || !req.ConfigValue.IsNull() || !resp.PlanValue.IsUnknown() {
		return
	}
	var planned, current types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("source_type"), &planned)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("source_type"), &current)...)
	if planned.IsUnknown() || planned.Equal(current) {
		resp.PlanValue = req.StateValue
	}
}

// keepUnlessPortsChange keeps primary_port while the port blocks are unchanged, since the server picks it from them.
type keepUnlessPortsChange struct{}

func (keepUnlessPortsChange) Description(context.Context) string {
	return "Keeps the current value unless the port blocks change."
}

func (m keepUnlessPortsChange) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (keepUnlessPortsChange) PlanModifyInt64(ctx context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	if req.State.Raw.IsNull() || !req.ConfigValue.IsNull() || !resp.PlanValue.IsUnknown() {
		return
	}
	var planned, current types.Set
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("port"), &planned)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("port"), &current)...)
	if !planned.IsUnknown() && planned.Equal(current) {
		resp.PlanValue = req.StateValue
	}
}

func undeployed(status types.String) bool {
	return status.ValueString() == "created" || status.ValueString() == "failed"
}

// retryUndeployed plans a status change for an app that never deployed successfully, so the next apply retries.
type retryUndeployed struct{}

func (retryUndeployed) Description(context.Context) string {
	return "Retries the deployment of an app whose last deployment failed or never ran."
}

func (m retryUndeployed) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (retryUndeployed) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || !undeployed(req.StateValue) {
		return
	}
	var deploy types.Bool
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("deploy"), &deploy)...)
	if deploy.ValueBool() {
		resp.PlanValue = types.StringUnknown()
	}
}
