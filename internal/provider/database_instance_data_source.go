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
	_ datasource.DataSource              = (*databaseInstanceDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*databaseInstanceDataSource)(nil)
)

func NewDatabaseInstanceDataSource() datasource.DataSource { return &databaseInstanceDataSource{} }

type databaseInstanceDataSource struct {
	client *client.Client
}

type databaseInstanceDataModel struct {
	ID        types.String `tfsdk:"id"`
	UID       types.String `tfsdk:"uid"`
	Name      types.String `tfsdk:"name"`
	Engine    types.String `tfsdk:"engine"`
	Version   types.String `tfsdk:"version"`
	Status    types.String `tfsdk:"status"`
	Host      types.String `tfsdk:"host"`
	Port      types.Int64  `tfsdk:"port"`
	AdminUser types.String `tfsdk:"admin_user"`
}

func (d *databaseInstanceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_instance"
}

func (d *databaseInstanceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up an existing database instance by id or name.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute("database instance"),

			"uid":        schema.StringAttribute{MarkdownDescription: "Portable instance uid.", Computed: true},
			"name":       nameAttribute("database instance"),
			"engine":     schema.StringAttribute{MarkdownDescription: "Database engine.", Computed: true},
			"version":    schema.StringAttribute{MarkdownDescription: "Engine version.", Computed: true},
			"status":     schema.StringAttribute{MarkdownDescription: "Current lifecycle status.", Computed: true},
			"host":       schema.StringAttribute{MarkdownDescription: "In-cluster hostname.", Computed: true},
			"port":       schema.Int64Attribute{MarkdownDescription: "Service port.", Computed: true},
			"admin_user": schema.StringAttribute{MarkdownDescription: "Admin username.", Computed: true},
		},
	}
}

func (d *databaseInstanceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *databaseInstanceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg databaseInstanceDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := lookupDataID(ctx, d.client, client.KindDatabaseInstance, cfg.ID, cfg.Name, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	inst, err := d.client.GetDatabaseInstance(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read database instance", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, databaseInstanceDataModel{
		ID:        types.StringValue(uintToString(inst.ID)),
		UID:       types.StringValue(inst.UID),
		Name:      types.StringValue(inst.Name),
		Engine:    types.StringValue(inst.Engine),
		Version:   types.StringValue(inst.Version),
		Status:    types.StringValue(inst.Status),
		Host:      types.StringValue(inst.Host),
		Port:      types.Int64Value(int64(inst.Port)),
		AdminUser: types.StringValue(inst.AdminUser),
	})...)
}
