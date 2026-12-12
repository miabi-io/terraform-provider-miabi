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
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// A redacted "***" in state would diff on every plan and be sent back as the password on the next apply.
func TestRuleJSONKeepsConfiguredSecretsOverRedaction(t *testing.T) {
	prior := types.StringValue(`{"realm":"Admin","users":[{"username":"ops","password":"s3cret"}]}`)
	live := map[string]any{
		"realm": "Admin",
		"users": []any{map[string]any{"username": "ops", "password": "***"}},
	}
	got := mergeRuleJSON(live, prior).ValueString()
	if strings.Contains(got, "***") {
		t.Fatalf("the redaction sentinel reached state: %s", got)
	}
	if !strings.Contains(got, "s3cret") {
		t.Errorf("the configured password was lost: %s", got)
	}
}

func TestRuleJSONSurfacesNonSecretDrift(t *testing.T) {
	prior := types.StringValue(`{"realm":"Admin","users":[{"username":"ops","password":"s3cret"}]}`)
	live := map[string]any{
		"realm": "Staff",
		"users": []any{map[string]any{"username": "ops", "password": "***"}},
	}
	got := mergeRuleJSON(live, prior).ValueString()
	if !strings.Contains(got, "Staff") {
		t.Errorf("an out-of-band realm change did not reach state: %s", got)
	}
}

func TestRuleJSONIsByteStable(t *testing.T) {
	live := map[string]any{
		"a": 1, "b": map[string]any{"z": true, "y": "x"}, "c": []any{"p", "q"},
	}
	first := mergeRuleJSON(live, types.StringNull()).ValueString()
	for i := 0; i < 50; i++ {
		if got := mergeRuleJSON(live, types.StringNull()).ValueString(); got != first {
			t.Fatalf("run %d gave %s, want %s", i, got, first)
		}
	}
	var check map[string]any
	if err := json.Unmarshal([]byte(first), &check); err != nil {
		t.Fatalf("rendered rule is not valid JSON: %v", err)
	}
}

func TestRuleJSONNullStaysNull(t *testing.T) {
	if got := mergeRuleJSON(nil, types.StringNull()); !got.IsNull() {
		t.Errorf("empty rule = %q, want null", got.ValueString())
	}
}

func TestRuleJSONRestoresNestedSecrets(t *testing.T) {
	prior := types.StringValue(`{"oidc":{"client":{"secret":"abc123"}}}`)
	live := map[string]any{"oidc": map[string]any{"client": map[string]any{"secret": "***"}}}
	if got := mergeRuleJSON(live, prior).ValueString(); !strings.Contains(got, "abc123") {
		t.Errorf("nested secret was not restored: %s", got)
	}
}

func TestRuleJSONOnImportKeepsWhatTheAPIGave(t *testing.T) {
	live := map[string]any{"users": []any{map[string]any{"username": "ops", "password": "***"}}}
	got := mergeRuleJSON(live, types.StringNull()).ValueString()
	if !strings.Contains(got, "***") {
		t.Errorf("import should carry the API's answer verbatim, got %s", got)
	}
}

func TestRuleJSONKeepsConfiguredFormatting(t *testing.T) {
	prior := types.StringValue("{\n  \"unit\": \"minute\",\n  \"requestsPerUnit\": 60\n}\n")
	live := map[string]any{"requestsPerUnit": float64(60), "unit": "minute"}
	if got := mergeRuleJSON(live, prior); !got.Equal(prior) {
		t.Errorf("an equivalent document was rewritten: %s", got.ValueString())
	}
}
