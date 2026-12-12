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
	"slices"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

// importByRef accepts an id or a name; state always records the id.
func importByRef(ctx context.Context, c *client.Client, kind string, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := resolveRef(ctx, req.ID, func(name string) (uint, error) { return c.LookupID(ctx, kind, name) })
	if err != nil {
		resp.Diagnostics.AddError("Cannot import", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), uintToString(id))...)
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, []byte("true"))...)
}

// importedKey marks state that came from an import and has not been applied since: create-only arguments the API does not echo are unknown until then.
const importedKey = "imported"

type privateData interface {
	GetKey(ctx context.Context, key string) ([]byte, diag.Diagnostics)
}

func imported(ctx context.Context, p privateData) bool {
	v, _ := p.GetKey(ctx, importedKey)
	return len(v) > 0
}

const adoptDescription = "Changing it replaces the resource, except on the first apply after an import, which adopts the configured value."

func stringReplaceUnlessImported() planmodifier.String {
	return stringplanmodifier.RequiresReplaceIf(func(ctx context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
		resp.RequiresReplace = !imported(ctx, req.Private)
	}, adoptDescription, adoptDescription)
}

func int64ReplaceUnlessImported() planmodifier.Int64 {
	return int64planmodifier.RequiresReplaceIf(func(ctx context.Context, req planmodifier.Int64Request, resp *int64planmodifier.RequiresReplaceIfFuncResponse) {
		resp.RequiresReplace = !imported(ctx, req.Private)
	}, adoptDescription, adoptDescription)
}

// resolveRef reads a positive number as an id and anything else as a name, so an all-digit name cannot be used.
func resolveRef(_ context.Context, ref string, byName func(string) (uint, error)) (uint, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0, fmt.Errorf("empty id or name")
	}
	if n, err := strconv.ParseUint(ref, 10, 64); err == nil && n > 0 {
		return uint(n), nil
	}
	return byName(ref)
}

// clientFromProviderData returns nil without a diagnostic during early validation, when providerData is nil.
func clientFromProviderData(providerData any, diags *diag.Diagnostics) *client.Client {
	if providerData == nil {
		return nil
	}
	c, ok := providerData.(*client.Client)
	if !ok {
		diags.AddError(
			"Unexpected provider data",
			fmt.Sprintf("Expected *client.Client, got %T. This is a bug in the provider.", providerData),
		)
		return nil
	}
	return c
}

func parseUint(s string, diags *diag.Diagnostics) uint {
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		diags.AddError("Invalid id", fmt.Sprintf("could not parse %q as an unsigned integer: %s", s, err))
		return 0
	}
	return uint(v)
}

func uintToString(v uint) string { return strconv.FormatUint(uint64(v), 10) }

// optionalUint treats null, unknown and 0 as unset, so clearing the attribute sends null rather than id 0.
func optionalUint(v types.Int64) *uint {
	if v.IsNull() || v.IsUnknown() || v.ValueInt64() <= 0 {
		return nil
	}
	u := uint(v.ValueInt64())
	return &u
}

func optionalUintValue(v *uint) types.Int64 {
	if v == nil || *v == 0 {
		return types.Int64Null()
	}
	return types.Int64Value(int64(*v))
}

func idAttribute(what string) dsschema.StringAttribute {
	return dsschema.StringAttribute{
		MarkdownDescription: "Numeric id of the " + what + ". Set this or `name`.",
		Optional:            true,
		Computed:            true,
	}
}

func nameAttribute(what string) dsschema.StringAttribute {
	return dsschema.StringAttribute{
		MarkdownDescription: "Name of the " + what + ", unique in the workspace. Set this or `id`.",
		Optional:            true,
		Computed:            true,
	}
}

// lookupDataID resolves a data source's id-or-name argument to an id.
func lookupDataID(ctx context.Context, c *client.Client, kind string, id, name types.String, diags *diag.Diagnostics) uint {
	hasID, hasName := !id.IsNull() && id.ValueString() != "", !name.IsNull() && name.ValueString() != ""
	if hasID == hasName {
		diags.AddError("Invalid lookup", "Set exactly one of `id` or `name`.")
		return 0
	}
	if hasID {
		return parseUint(id.ValueString(), diags)
	}
	v, err := c.LookupID(ctx, kind, name.ValueString())
	if err != nil {
		diags.AddError("Lookup failed", err.Error())
		return 0
	}
	return v
}

// keepEquivalentString returns the configured value when the server stored it in canonical form, so the echo is no change.
func keepEquivalentString(cfg types.String, api string, norm func(string) string) types.String {
	if !cfg.IsNull() && !cfg.IsUnknown() && norm(cfg.ValueString()) == api {
		return cfg
	}
	return types.StringValue(api)
}

func equivalentStrings(ctx context.Context, cfg attr.Value, api []string, norm func([]string) []string) bool {
	var in []string
	switch v := cfg.(type) {
	case types.List:
		if v.IsNull() || v.IsUnknown() || v.ElementsAs(ctx, &in, false).HasError() {
			return false
		}
	case types.Set:
		if v.IsNull() || v.IsUnknown() || v.ElementsAs(ctx, &in, false).HasError() {
			return false
		}
	default:
		return false
	}
	return slices.Equal(norm(in), api)
}

// lowerDedupe mirrors the server's host and GPU capability normalisation.
func lowerDedupe(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func sortedLowerDedupe(in []string) []string {
	out := lowerDedupe(in)
	slices.Sort(out)
	return out
}

func identity[T any](v T) T { return v }
