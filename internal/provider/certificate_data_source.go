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
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var _ datasource.DataSourceWithConfigure = (*certificateDataSource)(nil)

func NewCertificateDataSource() datasource.DataSource { return &certificateDataSource{} }

type certificateDataSource struct {
	client *client.Client
}

type certificateDataModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	Source     types.String `tfsdk:"source"`
	Status     types.String `tfsdk:"status"`
	Domain     types.String `tfsdk:"domain"`
	Wildcard   types.Bool   `tfsdk:"wildcard"`
	AutoRenew  types.Bool   `tfsdk:"auto_renew"`
	CommonName types.String `tfsdk:"common_name"`
	DNSNames   types.List   `tfsdk:"dns_names"`
	Issuer     types.String `tfsdk:"issuer"`
	NotAfter   types.String `tfsdk:"not_after"`
	LastError  types.String `tfsdk:"last_error"`
}

func (d *certificateDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificate"
}

func (d *certificateDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	str := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{MarkdownDescription: desc, Computed: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up a certificate by id or name, for example one issued or uploaded in the console, to serve " +
			"it from `miabi_route.certificate_id` or `miabi_domain_certificate`. The PEM and the key are never returned.",
		Attributes: map[string]schema.Attribute{
			"id":          idAttribute("certificate"),
			"name":        nameAttribute("certificate"),
			"source":      str("`acme` or `imported`."),
			"status":      str("`active`, `issuing` or `failed`."),
			"domain":      str("For an `acme` certificate, the domain it is issued for."),
			"wildcard":    schema.BoolAttribute{MarkdownDescription: "For an `acme` certificate, whether it also covers `*.<domain>`.", Computed: true},
			"auto_renew":  schema.BoolAttribute{MarkdownDescription: "Whether Miabi renews it before expiry.", Computed: true},
			"common_name": str("The served certificate's common name."),
			"dns_names": schema.ListAttribute{
				MarkdownDescription: "The served certificate's DNS names.",
				ElementType:         types.StringType,
				Computed:            true,
			},
			"issuer":     str("The served certificate's issuer."),
			"not_after":  str("Expiry (RFC 3339); empty until issued."),
			"last_error": str("Why the last issuance failed, or why it is waiting."),
		},
	}
}

func (d *certificateDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *certificateDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg certificateDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := lookupDataID(ctx, d.client, client.KindCertificate, cfg.ID, cfg.Name, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	cert, err := d.client.GetCertificate(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read certificate", err.Error())
		return
	}
	names, diags := types.ListValueFrom(ctx, types.StringType, nonNilStrings(cert.DNSNames))
	resp.Diagnostics.Append(diags...)
	m := certificateDataModel{
		ID:         types.StringValue(uintToString(cert.ID)),
		Name:       types.StringValue(cert.Name),
		Source:     types.StringValue(cert.Source),
		Status:     types.StringValue(cert.Status),
		Domain:     types.StringValue(""),
		Wildcard:   types.BoolValue(false),
		AutoRenew:  types.BoolValue(cert.AutoRenew),
		CommonName: types.StringValue(cert.CommonName),
		DNSNames:   names,
		Issuer:     types.StringValue(cert.Issuer),
		NotAfter:   types.StringValue(""),
		LastError:  types.StringValue(cert.LastError),
	}
	if cert.Source == "acme" {
		domain, wildcard := acmeNames(cert)
		m.Domain, m.Wildcard = types.StringValue(domain), types.BoolValue(wildcard)
	}
	if !cert.NotAfter.IsZero() {
		m.NotAfter = types.StringValue(cert.NotAfter.UTC().Format(time.RFC3339))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}
