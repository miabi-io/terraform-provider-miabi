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

var (
	_ datasource.DataSource              = (*applicationDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*applicationDataSource)(nil)
)

func NewApplicationDataSource() datasource.DataSource { return &applicationDataSource{} }

type applicationDataSource struct {
	client *client.Client
}

type applicationDataModel struct {
	ID            types.String `tfsdk:"id"`
	UID           types.String `tfsdk:"uid"`
	Name          types.String `tfsdk:"name"`
	SourceType    types.String `tfsdk:"source_type"`
	Image         types.String `tfsdk:"image"`
	Tag           types.String `tfsdk:"tag"`
	Status        types.String `tfsdk:"status"`
	ExternalLabel types.String `tfsdk:"external_label"`
}

func (d *applicationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application"
}

func (d *applicationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up an existing application by id or name.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("application"),

			"uid":            schema.StringAttribute{MarkdownDescription: "Portable application uid.", Computed: true},
			"name":           nameAttribute("application"),
			"source_type":    schema.StringAttribute{MarkdownDescription: "Image source: image or git.", Computed: true},
			"image":          schema.StringAttribute{MarkdownDescription: "Container image reference.", Computed: true},
			"tag":            schema.StringAttribute{MarkdownDescription: "Image tag.", Computed: true},
			"status":         schema.StringAttribute{MarkdownDescription: "Current lifecycle status.", Computed: true},
			"external_label": schema.StringAttribute{MarkdownDescription: "External-access subdomain label.", Computed: true},
		},
	}
}

func (d *applicationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *applicationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg applicationDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := lookupDataID(ctx, d.client, client.KindApplication, cfg.ID, cfg.Name, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	a, err := d.client.GetApp(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read application", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, applicationDataModel{
		ID:            types.StringValue(uintToString(a.ID)),
		UID:           types.StringValue(a.UID),
		Name:          types.StringValue(a.Name),
		SourceType:    types.StringValue(a.SourceType),
		Image:         types.StringValue(a.Image),
		Tag:           types.StringValue(a.Tag),
		Status:        types.StringValue(a.Status),
		ExternalLabel: types.StringValue(a.ExternalLabel),
	})...)
}
