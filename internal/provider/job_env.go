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
	"maps"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

func jobEnvAttributes(what string) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"env": schema.MapAttribute{
			MarkdownDescription: "Variables of the " + what + "'s own runs, on top of the app's and stack's. Once " +
				"`env` or `secret_env` is set they are authoritative: other variables of the " + what + " are removed, and " +
				"removing both clears them. While neither has been set, variables added elsewhere are left alone. " +
				"A value may reference a workspace secret as `${{ secrets.NAME }}` or another resource as " +
				"`${{ applications.NAME.public_url }}`.",
			Optional:    true,
			ElementType: types.StringType,
		},
		"secret_env": schema.MapAttribute{
			MarkdownDescription: "Variables stored encrypted. The API never returns their values, so only removal " +
				"is detected as drift.",
			Optional:    true,
			Sensitive:   true,
			ElementType: types.StringType,
		},
		"inherit_env": schema.BoolAttribute{
			MarkdownDescription: "Give runs the app's and stack's variables (default `true`); `false` runs with only `env` and `secret_env`.",
			Optional:            true,
			Computed:            true,
			Default:             booldefault.StaticBool(true),
		},
	}
}

func jobEnvManaged(env, secret types.Map) bool {
	return !env.IsNull() || !secret.IsNull()
}

// jobEnvInput merges both maps into the API's single list, plain keys first and in key order.
func jobEnvInput(ctx context.Context, env, secret types.Map, diags *diag.Diagnostics) []client.JobEnvVar {
	plain, sealed := stringMap(ctx, env, diags), stringMap(ctx, secret, diags)
	out := make([]client.JobEnvVar, 0, len(plain)+len(sealed))
	for _, k := range slices.Sorted(maps.Keys(plain)) {
		out = append(out, client.JobEnvVar{Key: k, Value: plain[k]})
	}
	for _, k := range slices.Sorted(maps.Keys(sealed)) {
		if hasKey(plain, k) {
			diags.AddAttributeError(path.Root("secret_env"), "Variable set twice", fmt.Sprintf("%q is in both env and secret_env; keep it in one.", k))
			return nil
		}
		out = append(out, client.JobEnvVar{Key: k, Value: sealed[k], IsSecret: true})
	}
	return out
}

// jobEnvState reports the live list once managed; a secret's value never comes back, so the configured one is kept and an unknown one shows the mask.
func jobEnvState(ctx context.Context, api []client.JobEnvVar, env, secret types.Map, diags *diag.Diagnostics) (types.Map, types.Map) {
	if !jobEnvManaged(env, secret) {
		return env, secret
	}
	known := stringMap(ctx, secret, diags)
	plain, sealed := map[string]string{}, map[string]string{}
	for _, v := range api {
		switch {
		case !v.IsSecret:
			plain[v.Key] = v.Value
		case hasKey(known, v.Key):
			sealed[v.Key] = known[v.Key]
		default:
			sealed[v.Key] = client.JobEnvMask
		}
	}
	toMap := func(vals map[string]string, cfg types.Map) types.Map {
		if len(vals) == 0 && cfg.IsNull() {
			return types.MapNull(types.StringType)
		}
		m, d := types.MapValueFrom(ctx, types.StringType, vals)
		diags.Append(d...)
		return m
	}
	return toMap(plain, env), toMap(sealed, secret)
}

func inheritEnvValue(v *bool) types.Bool {
	return types.BoolValue(v == nil || *v)
}

func hasKey(m map[string]string, k string) bool {
	_, ok := m[k]
	return ok
}

// jobEnvManifest renders the manifest's env (both maps) and secretEnv (the sealed keys).
func jobEnvManifest(ctx context.Context, env, secret types.Map, diags *diag.Diagnostics) (map[string]string, []string) {
	all := map[string]string{}
	var sealed []string
	for _, v := range jobEnvInput(ctx, env, secret, diags) {
		all[v.Key] = v.Value
		if v.IsSecret {
			sealed = append(sealed, v.Key)
		}
	}
	return all, sealed
}
