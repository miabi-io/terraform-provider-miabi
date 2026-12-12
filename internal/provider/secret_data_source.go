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

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var _ datasource.DataSourceWithConfigure = (*secretDataSource)(nil)

func NewSecretDataSource() datasource.DataSource { return &secretDataSource{} }

type secretDataSource struct {
	client *client.Client
}

type secretDataModel struct {
	ID          types.String `tfsdk:"id"`
	UID         types.String `tfsdk:"uid"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Version     types.Int64  `tfsdk:"version"`
	Managed     types.Bool   `tfsdk:"managed"`
}

func (d *secretDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (d *secretDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up an existing secret's metadata by id or name. The value is never returned; " +
			"reference it from an application as `${{ secrets.NAME }}`.",
		Attributes: map[string]schema.Attribute{
			"id":          idAttribute("secret"),
			"name":        nameAttribute("secret"),
			"uid":         schema.StringAttribute{MarkdownDescription: "Portable secret uid.", Computed: true},
			"description": schema.StringAttribute{MarkdownDescription: "Description.", Computed: true},
			"version":     schema.Int64Attribute{MarkdownDescription: "Bumped on every rotation.", Computed: true},
			"managed":     schema.BoolAttribute{MarkdownDescription: "Whether Miabi manages the secret (e.g. a database credential).", Computed: true},
		},
	}
}

func (d *secretDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *secretDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg secretDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := lookupDataID(ctx, d.client, client.KindSecret, cfg.ID, cfg.Name, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	s, err := d.client.GetSecret(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read secret", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, secretDataModel{
		ID:          types.StringValue(uintToString(s.ID)),
		UID:         types.StringValue(s.UID),
		Name:        types.StringValue(s.Name),
		Description: types.StringValue(s.Description),
		Version:     types.Int64Value(int64(s.Version)),
		Managed:     types.BoolValue(s.Managed),
	})...)
}
