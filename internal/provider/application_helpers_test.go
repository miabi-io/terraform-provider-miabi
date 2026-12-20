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
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestGitURLKeyMatchesTheServer(t *testing.T) {
	same := [][2]string{
		{"https://github.com/acme/api", "https://GitHub.com/acme/api.git/"},
		{"https://bot:tok@github.com/acme/api", "https://github.com/acme/api"},
		{"https://github.com:443/acme/api", "https://github.com/acme/api"},
		{"git@github.com:acme/infra.git", "ssh://github.com/acme/infra"},
	}
	for _, c := range same {
		if gitURLKey(c[0]) != gitURLKey(c[1]) {
			t.Errorf("%q and %q should match: %q vs %q", c[0], c[1], gitURLKey(c[0]), gitURLKey(c[1]))
		}
	}
	differ := [][2]string{
		{"https://github.com/acme/api", "https://gitlab.com/acme/api"},
		{"https://github.com/acme/api", "https://github.com/acme/web"},
		{"https://git.example.com:8443/a/b", "https://git.example.com/a/b"},
	}
	for _, c := range differ {
		if gitURLKey(c[0]) == gitURLKey(c[1]) {
			t.Errorf("%q and %q should differ", c[0], c[1])
		}
	}
}

func TestKeepEquivalentGitURL(t *testing.T) {
	cfg := types.StringValue("https://bot:tok@github.com/acme/api")
	if got := keepEquivalentGitURL(cfg, "https://github.com/acme/api.git"); !got.Equal(cfg) {
		t.Errorf("got %s, want the configured URL", got)
	}
	if got := keepEquivalentGitURL(cfg, "https://github.com/acme/web"); got.ValueString() != "https://github.com/acme/web" {
		t.Errorf("drift hidden: got %s", got)
	}
	if got := keepEquivalentGitURL(types.StringNull(), "https://github.com/acme/api"); got.ValueString() != "https://github.com/acme/api" {
		t.Errorf("import: got %s", got)
	}
}

func TestManagedBuildPath(t *testing.T) {
	for in, want := range map[string]string{"": "", ".": "", "./": "", "./svc/api/": "svc/api", "svc//api": "svc/api"} {
		if got := cleanBuildPath(in); got != want {
			t.Errorf("cleanBuildPath(%q) = %q, want %q", in, got, want)
		}
	}
	cfg := types.StringValue("./svc/api/")
	if got := managedString(cfg, "svc/api", cleanBuildPath); !got.Equal(cfg) {
		t.Errorf("got %s, want the configured path", got)
	}
	if got := managedString(types.StringNull(), "svc/api", cleanBuildPath); !got.IsNull() {
		t.Errorf("an unset path must stay unmanaged, got %s", got)
	}
}

func TestChangedString(t *testing.T) {
	if got := changedString(types.StringNull(), types.StringNull()); got != nil {
		t.Errorf("unmanaged: got %q", *got)
	}
	if got := changedString(types.StringNull(), types.StringValue("svc")); got == nil || *got != "" {
		t.Errorf("removed: want a clear")
	}
	if got := changedString(types.StringValue("svc"), types.StringValue("svc")); got != nil {
		t.Errorf("unchanged: got %q", *got)
	}
}
