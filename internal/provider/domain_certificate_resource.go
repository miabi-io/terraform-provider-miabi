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
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*domainCertificateResource)(nil)
	_ resource.ResourceWithConfigure   = (*domainCertificateResource)(nil)
	_ resource.ResourceWithImportState = (*domainCertificateResource)(nil)
)

func NewDomainCertificateResource() resource.Resource { return &domainCertificateResource{} }

type domainCertificateResource struct {
	client *client.Client
}

type domainCertificateModel struct {
	ID              types.String `tfsdk:"id"`
	Domain          types.String `tfsdk:"domain"`
	CertificateID   types.Int64  `tfsdk:"certificate_id"`
	CertificateName types.String `tfsdk:"certificate_name"`
}

func (r *domainCertificateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain_certificate"
}

func (r *domainCertificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Serves a certificate on every route under a workspace domain, unless the route sets TLS of its " +
			"own. A route whose hosts the certificate does not cover, or that is not issued yet, keeps a gateway ACME " +
			"certificate. Attaching sets the domain's TLS mode to custom; destroying this resource detaches the " +
			"certificate and leaves the domain otherwise as it is. A domain has at most one certificate.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Numeric id of the domain.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "The workspace domain, e.g. `example.com`. Changing it moves the attachment.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"certificate_id": schema.Int64Attribute{
				MarkdownDescription: "The certificate to serve, e.g. `miabi_certificate.wildcard.id`. It must be for the domain " +
					"or a name under it.",
				Required: true,
			},
			"certificate_name": schema.StringAttribute{
				MarkdownDescription: "Name of the attached certificate.",
				Computed:            true,
			},
		},
	}
}

func (r *domainCertificateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *domainCertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan domainCertificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := r.client.LookupID(ctx, client.KindDomain, strings.ToLower(strings.TrimSpace(plan.Domain.ValueString())))
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("domain"), "Unable to find domain", err.Error())
		return
	}
	r.attach(ctx, id, plan, &resp.State, &resp.Diagnostics)
}

func (r *domainCertificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state domainCertificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	r.attach(ctx, id, plan, &resp.State, &resp.Diagnostics)
}

type stateSetter interface {
	Set(ctx context.Context, val any) diag.Diagnostics
}

func (r *domainCertificateResource) attach(ctx context.Context, domainID uint, plan domainCertificateModel, st stateSetter, diags *diag.Diagnostics) {
	d, err := r.client.SetDomainCertificate(ctx, domainID, optionalUint(plan.CertificateID))
	if err != nil {
		diags.AddError("Unable to attach certificate", err.Error())
		return
	}
	diags.Append(st.Set(ctx, domainCertificateToModel(d, plan.Domain))...)
}

func (r *domainCertificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state domainCertificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.client.GetDomain(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read domain", err.Error())
		return
	}
	if d.CertificateID == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, domainCertificateToModel(d, state.Domain))...)
}

func (r *domainCertificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state domainCertificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if _, err := r.client.SetDomainCertificate(ctx, id, nil); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to detach certificate", err.Error())
	}
}

// Imported by the domain's name or id.
func (r *domainCertificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := resolveRef(ctx, strings.ToLower(req.ID), func(name string) (uint, error) {
		return r.client.LookupID(ctx, client.KindDomain, name)
	})
	if err != nil {
		resp.Diagnostics.AddError("Cannot import", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), uintToString(id))...)
}

func domainCertificateToModel(d *client.Domain, prior types.String) domainCertificateModel {
	return domainCertificateModel{
		ID:              types.StringValue(uintToString(d.ID)),
		Domain:          keepEquivalentString(prior, d.Name, strings.ToLower),
		CertificateID:   optionalUintValue(d.CertificateID),
		CertificateName: types.StringValue(d.CertificateName),
	}
}
