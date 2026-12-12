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
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestKeepEquivalentServerNormalisation(t *testing.T) {
	ctx := context.Background()

	cfg := types.StringValue("https://ghcr.io/")
	if got := keepEquivalentString(cfg, "ghcr.io", normalizeRegistryServer); !got.Equal(cfg) {
		t.Errorf("registry server: got %s, want the configured value", got)
	}
	if got := keepEquivalentString(cfg, "quay.io", normalizeRegistryServer); got.ValueString() != "quay.io" {
		t.Errorf("registry server drift hidden: got %s", got)
	}

	hosts, _ := types.ListValueFrom(ctx, types.StringType, []string{"App.example.com", "app.example.com"})
	if got := listValue(ctx, []string{"app.example.com"}, hosts, lowerDedupe, nil); !got.Equal(hosts) {
		t.Errorf("hosts: got %s, want the configured value", got)
	}

	empty, _ := types.ListValueFrom(ctx, types.StringType, []string{})
	if got := listValue(ctx, nil, empty, identity, nil); !got.Equal(empty) {
		t.Errorf("empty list: got %s, want []", got)
	}

	caps, _ := types.SetValueFrom(ctx, types.StringType, []string{"Compute", "utility"})
	if got := gpuCapsValue(ctx, []string{"utility", "compute"}, caps, nil); !got.Equal(caps) {
		t.Errorf("gpu capabilities: got %s, want the configured value", got)
	}
}
