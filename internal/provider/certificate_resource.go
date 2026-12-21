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
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                   = (*certificateResource)(nil)
	_ resource.ResourceWithConfigure      = (*certificateResource)(nil)
	_ resource.ResourceWithImportState    = (*certificateResource)(nil)
	_ resource.ResourceWithModifyPlan     = (*certificateResource)(nil)
	_ resource.ResourceWithValidateConfig = (*certificateResource)(nil)
)

func NewCertificateResource() resource.Resource { return &certificateResource{} }

type certificateResource struct {
	client *client.Client
}

// certificateModel is written through the declarative apply API, so it follows the same rules as `kind: Certificate` in a manifest.
type certificateModel struct {
	ID         types.String            `tfsdk:"id"`
	Name       types.String            `tfsdk:"name"`
	ACME       *certificateACMEModel   `tfsdk:"acme"`
	Import     *certificateImportModel `tfsdk:"import"`
	Source     types.String            `tfsdk:"source"`
	Status     types.String            `tfsdk:"status"`
	CommonName types.String            `tfsdk:"common_name"`
	DNSNames   types.List              `tfsdk:"dns_names"`
	Issuer     types.String            `tfsdk:"issuer"`
	NotAfter   types.String            `tfsdk:"not_after"`
	LastError  types.String            `tfsdk:"last_error"`
}

type certificateACMEModel struct {
	Domain    types.String `tfsdk:"domain"`
	Wildcard  types.Bool   `tfsdk:"wildcard"`
	AutoRenew types.Bool   `tfsdk:"auto_renew"`
}

type certificateImportModel struct {
	Certificate types.String `tfsdk:"certificate"`
	KeySecret   types.String `tfsdk:"key_secret"`
}

func (r *certificateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificate"
}

func (r *certificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{MarkdownDescription: desc, Computed: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A TLS certificate in the workspace: issued and renewed by Miabi over DNS-01 (`acme`), or one you " +
			"bring (`import`) with its private key kept in a workspace secret. Serve it from a route with " +
			"`miabi_route.certificate_id`, or from every route under a domain with `miabi_domain_certificate`. " +
			"Set exactly one of `acme` and `import`; switching between them replaces the certificate.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Numeric certificate id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Certificate name, a lowercase slug unique in the workspace. Changing it replaces the certificate.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"acme": schema.SingleNestedAttribute{
				MarkdownDescription: "Have Miabi issue the certificate through the domain's DNS provider. While the domain is " +
					"unverified or has no DNS provider, the certificate waits (`status = \"failed\"` with the reason in " +
					"`last_error`) and is issued once the domain is ready. Changing `domain` or `wildcard` reissues it in place.",
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"domain": schema.StringAttribute{
						MarkdownDescription: "The workspace domain to issue for, e.g. `example.com`.",
						Required:            true,
					},
					"wildcard": schema.BoolAttribute{
						MarkdownDescription: "Also issue for `*.<domain>`.",
						Optional:            true,
						Computed:            true,
						Default:             booldefault.StaticBool(false),
					},
					"auto_renew": schema.BoolAttribute{
						MarkdownDescription: "Renew before expiry. Changing it does not reissue.",
						Optional:            true,
						Computed:            true,
						Default:             booldefault.StaticBool(true),
					},
				},
			},
			"import": schema.SingleNestedAttribute{
				MarkdownDescription: "Serve a certificate you bring. Changing `certificate` rotates it in place; the key " +
					"secret must already hold the matching key. Needs a verified domain covering its names.",
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"certificate": schema.StringAttribute{
						MarkdownDescription: "The public chain in PEM, leaf first. Only `CERTIFICATE` blocks are accepted.",
						Required:            true,
					},
					"key_secret": schema.StringAttribute{
						MarkdownDescription: "Name of the workspace secret holding the PEM private key, e.g. " +
							"`miabi_secret.tls_key.name`. Rotate the key there before applying the new certificate.",
						Required: true,
					},
				},
			},
			"source": schema.StringAttribute{
				MarkdownDescription: "`acme` or `imported`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status":      computed("`active`, `issuing` or `failed`."),
			"common_name": computed("The served certificate's common name; empty until issued."),
			"dns_names": schema.ListAttribute{
				MarkdownDescription: "The served certificate's DNS names; empty until issued.",
				ElementType:         types.StringType,
				Computed:            true,
			},
			"issuer":     computed("The served certificate's issuer."),
			"not_after":  computed("Expiry of the served certificate (RFC 3339); empty until issued."),
			"last_error": computed("Why the last issuance failed, or why it is waiting."),
		},
	}
}

func (r *certificateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *certificateResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var acme, imp types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("acme"), &acme)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("import"), &imp)...)
	if resp.Diagnostics.HasError() || acme.IsUnknown() || imp.IsUnknown() {
		return
	}
	if acme.IsNull() == imp.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("acme"), "Invalid certificate",
			"Set exactly one of `acme` (issued by Miabi) and `import` (a certificate you bring).")
	}
}

// Miabi refuses to turn an issued certificate into an imported one, or back.
func (r *certificateResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var state, plan certificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if (state.ACME != nil) != (plan.ACME != nil) && (state.ACME != nil || state.Import != nil) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("acme"), path.Root("import"))
	}
}

func (r *certificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan certificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	cert := r.apply(ctx, &plan, &resp.Diagnostics)
	if cert == nil {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, certificateToModel(ctx, cert, plan, &resp.Diagnostics))...)
}

func (r *certificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan certificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	cert := r.apply(ctx, &plan, &resp.Diagnostics)
	if cert == nil {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, certificateToModel(ctx, cert, plan, &resp.Diagnostics))...)
}

func (r *certificateResource) apply(ctx context.Context, m *certificateModel, diags *diag.Diagnostics) *client.Certificate {
	manifest, err := certificateManifest(m)
	if err != nil {
		diags.AddError("Unable to build certificate manifest", err.Error())
		return nil
	}
	if err := r.client.ApplyManifest(ctx, manifest, false); err != nil {
		diags.AddError("Unable to apply certificate", err.Error())
		return nil
	}
	id, err := r.client.LookupID(ctx, client.KindCertificate, m.Name.ValueString())
	if err != nil {
		diags.AddError("Unable to find the applied certificate", err.Error())
		return nil
	}
	cert, err := r.client.GetCertificate(ctx, id)
	if err != nil {
		diags.AddError("Unable to read certificate", err.Error())
		return nil
	}
	return cert
}

// certificateManifest renders JSON, which the apply API's YAML parser accepts.
func certificateManifest(m *certificateModel) (string, error) {
	spec := map[string]any{}
	if a := m.ACME; a != nil {
		spec["acme"] = map[string]any{
			"domain":    a.Domain.ValueString(),
			"wildcard":  a.Wildcard.ValueBool(),
			"autoRenew": a.AutoRenew.ValueBool(),
		}
	}
	if im := m.Import; im != nil {
		spec["import"] = map[string]any{
			"certificate":  im.Certificate.ValueString(),
			"keySecretRef": im.KeySecret.ValueString(),
		}
	}
	doc, err := json.Marshal(map[string]any{
		"apiVersion": "miabi.io/v1",
		"kind":       "Certificate",
		"metadata":   map[string]any{"name": m.Name.ValueString()},
		"spec":       spec,
	})
	return string(doc), err
}

func (r *certificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state certificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	cert, err := r.client.GetCertificate(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read certificate", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, certificateToModel(ctx, cert, state, &resp.Diagnostics))...)
}

func (r *certificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state certificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteCertificate(ctx, id); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete certificate", err.Error())
	}
}

func (r *certificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindCertificate, req, resp)
}

// certificateToModel keeps the configured spelling of what the API normalises, and blanks an imported chain whose leaf is no longer the one served.
func certificateToModel(ctx context.Context, cert *client.Certificate, prior certificateModel, diags *diag.Diagnostics) certificateModel {
	m := certificateModel{
		ID:         types.StringValue(uintToString(cert.ID)),
		Name:       types.StringValue(cert.Name),
		Source:     types.StringValue(cert.Source),
		Status:     types.StringValue(cert.Status),
		CommonName: types.StringValue(cert.CommonName),
		Issuer:     types.StringValue(cert.Issuer),
		NotAfter:   types.StringValue(""),
		LastError:  types.StringValue(cert.LastError),
	}
	if !cert.NotAfter.IsZero() {
		m.NotAfter = types.StringValue(cert.NotAfter.UTC().Format(time.RFC3339))
	}
	names, d := types.ListValueFrom(ctx, types.StringType, nonNilStrings(cert.DNSNames))
	diags.Append(d...)
	m.DNSNames = names

	if cert.Source == "acme" {
		domain, wildcard := acmeNames(cert)
		a := &certificateACMEModel{
			Domain:    types.StringValue(domain),
			Wildcard:  types.BoolValue(wildcard),
			AutoRenew: types.BoolValue(cert.AutoRenew),
		}
		if prior.ACME != nil {
			a.Domain = keepEquivalentString(prior.ACME.Domain, domain, strings.ToLower)
		}
		m.ACME = a
		return m
	}
	im := &certificateImportModel{Certificate: types.StringValue(""), KeySecret: types.StringValue("")}
	if prior.Import != nil {
		im.KeySecret = prior.Import.KeySecret
		if leafSerial(prior.Import.Certificate.ValueString()) == strings.ToLower(cert.SerialHex) {
			im.Certificate = prior.Import.Certificate
		}
	}
	m.Import = im
	return m
}

func acmeNames(cert *client.Certificate) (domain string, wildcard bool) {
	names := cert.RequestedNames
	if len(names) == 0 {
		names = cert.DNSNames
	}
	var fromWildcard string
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		if base, ok := strings.CutPrefix(n, "*."); ok {
			wildcard = true
			if fromWildcard == "" {
				fromWildcard = base
			}
		} else if domain == "" {
			domain = n
		}
	}
	if domain == "" {
		domain = fromWildcard
	}
	if domain == "" {
		domain = strings.ToLower(cert.CommonName)
	}
	return domain, wildcard
}

// leafSerial matches the server's serial_hex: the first CERTIFICATE block's serial in lowercase hex.
func leafSerial(chain string) string {
	rest := []byte(chain)
	for {
		block, next := pem.Decode(rest)
		if block == nil {
			return ""
		}
		if block.Type == "CERTIFICATE" {
			leaf, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return ""
			}
			return leaf.SerialNumber.Text(16)
		}
		rest = next
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
