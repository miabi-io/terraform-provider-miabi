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

var _ datasource.DataSourceWithConfigure = (*middlewareDataSource)(nil)

func NewMiddlewareDataSource() datasource.DataSource { return &middlewareDataSource{} }

type middlewareDataSource struct {
	client *client.Client
}

type middlewareDataModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	DisplayName types.String `tfsdk:"display_name"`
	Type        types.String `tfsdk:"type"`
	Paths       types.List   `tfsdk:"paths"`
}

func (d *middlewareDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_middleware"
}

func (d *middlewareDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up an existing middleware by id or name, e.g. to attach it to a `miabi_route`.",
		Attributes: map[string]schema.Attribute{
			"id":           idAttribute("middleware"),
			"name":         nameAttribute("middleware"),
			"display_name": schema.StringAttribute{MarkdownDescription: "Label shown in the console.", Computed: true},
			"type":         schema.StringAttribute{MarkdownDescription: "Middleware type, e.g. `rateLimit`.", Computed: true},
			"paths":        schema.ListAttribute{MarkdownDescription: "Paths the policy is limited to.", ElementType: types.StringType, Computed: true},
		},
	}
}

func (d *middlewareDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *middlewareDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg middlewareDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := lookupDataID(ctx, d.client, client.KindMiddleware, cfg.ID, cfg.Name, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	m, err := d.client.GetMiddleware(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read middleware", err.Error())
		return
	}
	paths, diags := types.ListValueFrom(ctx, types.StringType, m.Paths)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, middlewareDataModel{
		ID:          types.StringValue(uintToString(m.ID)),
		Name:        types.StringValue(m.Name),
		DisplayName: types.StringValue(m.DisplayName),
		Type:        types.StringValue(m.Type),
		Paths:       paths,
	})...)
}
