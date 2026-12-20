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
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/miabi-io/terraform-provider-miabi/internal/client"
)

var (
	_ resource.Resource                = (*gitRepositoryResource)(nil)
	_ resource.ResourceWithConfigure   = (*gitRepositoryResource)(nil)
	_ resource.ResourceWithImportState = (*gitRepositoryResource)(nil)
)

func NewGitRepositoryResource() resource.Resource { return &gitRepositoryResource{} }

type gitRepositoryResource struct {
	client *client.Client
}

type gitRepositoryModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	DisplayName      types.String `tfsdk:"display_name"`
	URL              types.String `tfsdk:"url"`
	AuthType         types.String `tfsdk:"auth_type"`
	Username         types.String `tfsdk:"username"`
	SecretWO         types.String `tfsdk:"secret_wo"`
	SecretWOVersion  types.Int64  `tfsdk:"secret_wo_version"`
	HasSecret        types.Bool   `tfsdk:"has_secret"`
	SecretRef        types.String `tfsdk:"secret_ref"`
	ConnectionStatus types.String `tfsdk:"connection_status"`
	ConnectionError  types.String `tfsdk:"connection_error"`
}

func (r *gitRepositoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_git_repository"
}

func (r *gitRepositoryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Git repository and the credential that clones it. Point a Git application at it " +
			"with `miabi_application.git_repository_id`; changing the URL here moves every attached application. " +
			"The secret is **write-only**: it is sent to Miabi but never read back or stored in state. To rotate " +
			"it, change `secret_wo` and bump `secret_wo_version`. Destroy is refused while applications use the repository.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Numeric repository id.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Repository handle, unique in the workspace. Changing it replaces the repository.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Label shown in the console. Defaults to `name`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"url": schema.StringAttribute{
				MarkdownDescription: "Clone URL, e.g. `https://github.com/org/web` or `git@github.com:org/web.git`.",
				Required:            true,
			},
			"auth_type": schema.StringAttribute{
				MarkdownDescription: "`token` (default: HTTPS with a token or password), `ssh` (a private key) or " +
					"`public` (anonymous clone; any stored secret is dropped).",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"username": schema.StringAttribute{
				MarkdownDescription: "User the token authenticates as; unset uses `x-access-token`.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
			},
			"secret_wo": schema.StringAttribute{
				MarkdownDescription: "The token or SSH private key. Write-only: read from config on create and whenever " +
					"`secret_wo_version` changes; never stored in state. May instead reference a workspace secret, " +
					"`\"${{ secrets.NAME }}\"`, read at every clone so rotating that secret rotates this credential.",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
			},
			"secret_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Rotation trigger. Increment it whenever you change `secret_wo` so Terraform sends the new value.",
				Optional:            true,
			},
			"has_secret": schema.BoolAttribute{
				MarkdownDescription: "True when a secret is stored or referenced.",
				Computed:            true,
			},
			"secret_ref": schema.StringAttribute{
				MarkdownDescription: "Name of the workspace secret `secret_wo` references, if any.",
				Computed:            true,
			},
			"connection_status": schema.StringAttribute{
				MarkdownDescription: "Result of Miabi's last clone check: `ok`, `failed` or `unknown`.",
				Computed:            true,
			},
			"connection_error": schema.StringAttribute{
				MarkdownDescription: "Why the last clone check failed.",
				Computed:            true,
			},
		},
	}
}

func (r *gitRepositoryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *gitRepositoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config gitRepositoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := gitRepositoryInput(plan)
	in.Secret = config.SecretWO.ValueString()
	g, err := r.client.CreateGitRepository(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create Git repository", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, gitRepositoryToModel(g, plan))...)
}

func (r *gitRepositoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state gitRepositoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.client.GetGitRepository(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read Git repository", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, gitRepositoryToModel(g, state))...)
}

func (r *gitRepositoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config gitRepositoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	in := gitRepositoryInput(plan)
	// A blank secret keeps the stored one, so a URL or username edit never disturbs the credential.
	if !plan.SecretWOVersion.Equal(state.SecretWOVersion) {
		if config.SecretWO.ValueString() == "" {
			resp.Diagnostics.AddAttributeError(path.Root("secret_wo"),
				"Missing Git secret", "secret_wo must be set when secret_wo_version changes (to rotate the credential).")
			return
		}
		in.Secret = config.SecretWO.ValueString()
	}
	g, err := r.client.UpdateGitRepository(ctx, id, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update Git repository", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, gitRepositoryToModel(g, plan))...)
}

func (r *gitRepositoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state gitRepositoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := parseUint(state.ID.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.client.GetGitRepository(ctx, id)
	if err != nil {
		if !client.IsNotFound(err) {
			resp.Diagnostics.AddError("Unable to read Git repository", err.Error())
		}
		return
	}
	// The server would delete it and leave its applications without a credential, so a repository in use is refused.
	if len(g.UsedBy) > 0 {
		users := make([]string, 0, len(g.UsedBy))
		for _, u := range g.UsedBy {
			users = append(users, fmt.Sprintf("%s %q", u.Kind, u.Name))
		}
		resp.Diagnostics.AddError("Git repository still in use",
			fmt.Sprintf("%q is used by %s. Point them at another repository or delete them first.", g.Name, strings.Join(users, ", ")))
		return
	}
	if err := r.client.DeleteGitRepository(ctx, id); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete Git repository", err.Error())
	}
}

func (r *gitRepositoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByRef(ctx, r.client, client.KindGitRepository, req, resp)
}

func gitRepositoryInput(plan gitRepositoryModel) client.GitRepositoryInput {
	in := client.GitRepositoryInput{
		Name:     plan.Name.ValueString(),
		URL:      plan.URL.ValueString(),
		Username: plan.Username.ValueString(),
	}
	if !plan.DisplayName.IsUnknown() {
		in.DisplayName = plan.DisplayName.ValueString()
	}
	if !plan.AuthType.IsUnknown() {
		in.AuthType = plan.AuthType.ValueString()
	}
	return in
}

func gitRepositoryToModel(g *client.GitRepository, prior gitRepositoryModel) gitRepositoryModel {
	return gitRepositoryModel{
		ID:               types.StringValue(uintToString(g.ID)),
		Name:             types.StringValue(g.Name),
		DisplayName:      types.StringValue(g.DisplayName),
		URL:              keepEquivalentGitURL(prior.URL, g.URL),
		AuthType:         types.StringValue(g.AuthType),
		Username:         types.StringValue(g.Username),
		SecretWO:         types.StringNull(),
		SecretWOVersion:  prior.SecretWOVersion,
		HasSecret:        types.BoolValue(g.HasSecret),
		SecretRef:        types.StringValue(g.SecretRef),
		ConnectionStatus: types.StringValue(g.ConnectionStatus),
		ConnectionError:  types.StringValue(g.ConnectionError),
	}
}
