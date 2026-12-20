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

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// GetProviderSchema runs ValidateImplementation on every resource and data source, so invalid schemas fail without a Terraform binary.
func TestProviderSchema(t *testing.T) {
	server, err := providerserver.NewProtocol6WithError(New("test")())()
	if err != nil {
		t.Fatalf("create provider server: %s", err)
	}

	resp, err := server.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("GetProviderSchema: %s", err)
	}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Errorf("schema diagnostic: %s — %s", d.Summary, d.Detail)
		}
	}

	wantResources := []string{
		"miabi_volume",
		"miabi_secret",
		"miabi_database_instance",
		"miabi_database",
		"miabi_database_link",
		"miabi_cronjob",
		"miabi_job",
		"miabi_application",
		"miabi_registry",
		"miabi_middleware",
		"miabi_route",
		"miabi_stack",
		"miabi_git_repository",
	}
	for _, name := range wantResources {
		if _, ok := resp.ResourceSchemas[name]; !ok {
			t.Errorf("missing resource schema: %s", name)
		}
	}

	wantDataSources := []string{
		"miabi_workspace",
		"miabi_application",
		"miabi_database_instance",
		"miabi_volume",
		"miabi_secret",
		"miabi_middleware",
	}
	for _, name := range wantDataSources {
		if _, ok := resp.DataSourceSchemas[name]; !ok {
			t.Errorf("missing data source schema: %s", name)
		}
	}
}
