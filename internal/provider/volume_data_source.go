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

var _ datasource.DataSourceWithConfigure = (*volumeDataSource)(nil)

func NewVolumeDataSource() datasource.DataSource { return &volumeDataSource{} }

type volumeDataSource struct {
	client *client.Client
}

type volumeDataModel struct {
	ID         types.String `tfsdk:"id"`
	UID        types.String `tfsdk:"uid"`
	Name       types.String `tfsdk:"name"`
	DockerName types.String `tfsdk:"docker_name"`
	Node       types.String `tfsdk:"node"`
	Driver     types.String `tfsdk:"driver"`
	SizeBytes  types.Int64  `tfsdk:"size_bytes"`
}

func (d *volumeDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_volume"
}

func (d *volumeDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up an existing volume by id or name, e.g. to mount it into a `miabi_application`.",
		Attributes: map[string]schema.Attribute{
			"id":          idAttribute("volume"),
			"name":        nameAttribute("volume"),
			"uid":         schema.StringAttribute{MarkdownDescription: "Portable volume uid.", Computed: true},
			"docker_name": schema.StringAttribute{MarkdownDescription: "Underlying Docker volume name.", Computed: true},
			"node":        schema.StringAttribute{MarkdownDescription: "Node the volume lives on.", Computed: true},
			"driver":      schema.StringAttribute{MarkdownDescription: "Live Docker driver (`local` for nfs and cifs volumes).", Computed: true},
			"size_bytes":  schema.Int64Attribute{MarkdownDescription: "Declared capacity in bytes (`0` = uncapped).", Computed: true},
		},
	}
}

func (d *volumeDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *volumeDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg volumeDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := lookupDataID(ctx, d.client, client.KindVolume, cfg.ID, cfg.Name, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	v, err := d.client.GetVolume(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read volume", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, volumeDataModel{
		ID:         types.StringValue(uintToString(v.ID)),
		UID:        types.StringValue(v.UID),
		Name:       types.StringValue(v.Name),
		DockerName: types.StringValue(v.DockerName),
		Node:       types.StringValue(v.Node),
		Driver:     types.StringValue(v.Driver),
		SizeBytes:  types.Int64Value(v.SizeBytes),
	})...)
}
