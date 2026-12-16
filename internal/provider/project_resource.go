// Copyright (c) CircleCI
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-circleci/internal/circleci/common"
	"terraform-provider-circleci/internal/circleci/project"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &projectResource{}
	_ resource.ResourceWithConfigure   = &projectResource{}
	_ resource.ResourceWithImportState = &projectResource{}
	_ resource.ResourceWithModifyPlan  = &projectResource{}
)

// projectResourceModel maps the output schema.
type projectResourceModel struct {
	Id                         types.String `tfsdk:"id"`
	Name                       types.String `tfsdk:"name"`
	Slug                       types.String `tfsdk:"slug"`
	OrganizationName           types.String `tfsdk:"organization_name"`
	OrganizationSlug           types.String `tfsdk:"organization_slug"`
	OrganizationId             types.String `tfsdk:"organization_id"`
	VcsInfoUrl                 types.String `tfsdk:"vcs_info_url"`
	VcsInfoProvider            types.String `tfsdk:"vcs_info_provider"`
	VcsInfoDefaultBranch       types.String `tfsdk:"vcs_info_default_branch"`
	AutoCancelBuilds           types.Bool   `tfsdk:"auto_cancel_builds"`
	BuildForkPrs               types.Bool   `tfsdk:"build_fork_prs"`
	DisableSSH                 types.Bool   `tfsdk:"disable_ssh"`
	ForksReceiveSecretEnvVars  types.Bool   `tfsdk:"forks_receive_secret_env_vars"`
	OSS                        types.Bool   `tfsdk:"oss"`
	SetGithubStatus            types.Bool   `tfsdk:"set_github_status"`
	SetupWorkflows             types.Bool   `tfsdk:"setup_workflows"`
	WriteSettingsRequiresAdmin types.Bool   `tfsdk:"write_settings_requires_admin"`
	PROnlyBranchOverrides      types.Set    `tfsdk:"pr_only_branch_overrides"`
}

// NewProjectResource is a helper function to simplify the provider implementation.
func NewProjectResource() resource.Resource {
	return &projectResource{}
}

// projectResource is the resource implementation.
type projectResource struct {
	client *project.ProjectService
}

// Metadata returns the resource type name.
func (r *projectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

// Schema defines the schema for the resource.
func (r *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a CircleCI project and its advanced settings.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The unique identifier of the project.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the project repository. Changing this value forces a new resource to be created.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"slug": schema.StringAttribute{
				MarkdownDescription: "The project slug in the format `vcs-type/org-name/repo-name`.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"organization_name": schema.StringAttribute{
				MarkdownDescription: "The name of the owning organization.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"organization_slug": schema.StringAttribute{
				MarkdownDescription: "The slug of the owning organization.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"organization_id": schema.StringAttribute{
				MarkdownDescription: "The ID of the organization that owns this project. Changing this value forces a new resource to be created.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"vcs_info_url": schema.StringAttribute{
				MarkdownDescription: "The VCS URL of the project repository.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"vcs_info_provider": schema.StringAttribute{
				MarkdownDescription: "The VCS provider (e.g., `github`, `bitbucket`).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"vcs_info_default_branch": schema.StringAttribute{
				MarkdownDescription: "The default branch of the project repository.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"auto_cancel_builds": schema.BoolAttribute{
				MarkdownDescription: "Whether to automatically cancel redundant builds.",
				Optional:            true,
				Computed:            true,
			},
			"build_fork_prs": schema.BoolAttribute{
				MarkdownDescription: "Whether to build pull requests from forked repositories.",
				Optional:            true,
				Computed:            true,
			},
			"disable_ssh": schema.BoolAttribute{
				MarkdownDescription: "Whether to disable SSH access to builds.",
				Optional:            true,
				Computed:            true,
			},
			"forks_receive_secret_env_vars": schema.BoolAttribute{
				MarkdownDescription: "Whether forked pull requests can access secret environment variables.",
				Optional:            true,
				Computed:            true,
			},
			"oss": schema.BoolAttribute{
				MarkdownDescription: "Organizations on our free plan get an amount of free credits per month to use for Linux open source builds. Enabling this will allow this project's builds to use them and let others see your builds, both through the web UI and the API. CircleCI only applies `true` when the project's repository is open source; otherwise the flag is left unchanged and applying the change returns an error. `false` applies to any project, whatever the visibility of its repository. Changing `oss` can leave `forks_receive_secret_env_vars` with a different value on CircleCI's side, so set that attribute explicitly whenever `oss` is managed; the provider only writes what the configuration sets, and an attribute the configuration omits is never reported as a change.",
				Optional:            true,
				Computed:            true,
			},
			"set_github_status": schema.BoolAttribute{
				MarkdownDescription: "Whether to set GitHub commit status on builds.",
				Optional:            true,
				Computed:            true,
			},
			"setup_workflows": schema.BoolAttribute{
				MarkdownDescription: "Whether setup workflows are enabled.",
				Optional:            true,
				Computed:            true,
			},
			"write_settings_requires_admin": schema.BoolAttribute{
				MarkdownDescription: "Whether admin permissions are required to change project settings.",
				Optional:            true,
				Computed:            true,
			},
			"pr_only_branch_overrides": schema.SetAttribute{
				MarkdownDescription: "Set of branches that override the PR-only build setting.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
			},
		},
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan projectResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create new context
	newCreatedProject, err := r.client.Create(
		ctx,
		plan.Name.ValueString(),
		plan.OrganizationId.ValueString(),
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating CircleCI project",
			"Could not create CircleCI project, unexpected error: "+err.Error(),
		)
		return
	}

	// Omit unknown values. ValueBoolPointer turns unknown into false, so a
	// setting the configuration never mentions would otherwise be created with
	// a value the practitioner did not choose.
	newAdvancedSettings := project.AdvanceSettings{
		AutocancelBuilds:           optionalBool(plan.AutoCancelBuilds),
		OSS:                        optionalBool(plan.OSS),
		SetupWorkflows:             optionalBool(plan.SetupWorkflows),
		WriteSettingsRequiresAdmin: optionalBool(plan.WriteSettingsRequiresAdmin),

		// These four are created as false when the configuration leaves them
		// out. CircleCI defaults forks_receive_secret_env_vars to true, so
		// leaving it out would hand a forked pull request the new project's
		// secrets. The other three keep the create default they have always
		// had, because dropping one is a behaviour change in its own right.
		BuildForkPrs:              boolOrFalse(plan.BuildForkPrs),
		DisableSSH:                boolOrFalse(plan.DisableSSH),
		ForksReceiveSecretEnvVars: boolOrFalse(plan.ForksReceiveSecretEnvVars),
		SetGithubStatus:           boolOrFalse(plan.SetGithubStatus),
	}

	if !plan.PROnlyBranchOverrides.IsNull() && !plan.PROnlyBranchOverrides.IsUnknown() {
		var branches []string
		resp.Diagnostics.Append(plan.PROnlyBranchOverrides.ElementsAs(ctx, &branches, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		newAdvancedSettings.PROnlyBranchOverrides = branches
	}

	// Map response body to schema and populate Computed attribute values
	plan.Id = types.StringValue(newCreatedProject.Id)
	plan.Name = types.StringValue(newCreatedProject.Name)
	plan.Slug = types.StringValue(newCreatedProject.Slug)
	plan.OrganizationName = types.StringValue(newCreatedProject.OrganizationName)
	plan.OrganizationSlug = types.StringValue(newCreatedProject.OrganizationSlug)
	plan.OrganizationId = types.StringValue(newCreatedProject.OrganizationId)
	plan.VcsInfoUrl = types.StringValue(newCreatedProject.VcsInfo.VcsUrl)
	plan.VcsInfoProvider = types.StringValue(newCreatedProject.VcsInfo.Provider)
	plan.VcsInfoDefaultBranch = types.StringValue(newCreatedProject.VcsInfo.DefaultBranch)

	slug := strings.Split(newCreatedProject.Slug, "/")
	newProjectSettings, err := r.client.UpdateSettings(
		ctx,
		project.ProjectSettings{Advanced: newAdvancedSettings},
		slug[0],
		slug[1],
		slug[2],
	)

	if err != nil {
		resp.Diagnostics.AddError(
			"Error updating CircleCI project settings",
			fmt.Sprintf("Could not update recently created CircleCI project settings:\n\nsettings: %+v\norg: %s\nproject_id: %s\nproject_name: %s\nslug: %s\n\nUnexpected error: %s\n", newAdvancedSettings, plan.OrganizationId.ValueString(), newCreatedProject.Id, newCreatedProject.Name, newCreatedProject.Slug, err.Error()),
		)
		return
	}

	if ossEnableIgnored(plan.OSS, newProjectSettings.Advanced.OSS) {
		resp.Diagnostics.AddError(
			"CircleCI did not enable open source builds",
			"Setting oss to true only takes effect when the project's repository is open source. CircleCI left oss disabled.",
		)
		return
	}

	plan.AutoCancelBuilds = types.BoolPointerValue(newProjectSettings.Advanced.AutocancelBuilds)
	plan.BuildForkPrs = types.BoolPointerValue(newProjectSettings.Advanced.BuildForkPrs)
	plan.DisableSSH = types.BoolPointerValue(newProjectSettings.Advanced.DisableSSH)
	plan.ForksReceiveSecretEnvVars = types.BoolPointerValue(newProjectSettings.Advanced.ForksReceiveSecretEnvVars)
	plan.OSS = types.BoolPointerValue(newProjectSettings.Advanced.OSS)
	plan.SetGithubStatus = types.BoolPointerValue(newProjectSettings.Advanced.SetGithubStatus)
	plan.SetupWorkflows = types.BoolPointerValue(newProjectSettings.Advanced.SetupWorkflows)
	plan.WriteSettingsRequiresAdmin = types.BoolPointerValue(newProjectSettings.Advanced.WriteSettingsRequiresAdmin)

	nBranchLength := len(newProjectSettings.Advanced.PROnlyBranchOverrides)
	listStringValuesBanches := make([]attr.Value, nBranchLength)
	for index, elem := range newProjectSettings.Advanced.PROnlyBranchOverrides {
		listStringValuesBanches[index] = types.StringValue(elem)
	}
	plan.PROnlyBranchOverrides, diags = types.SetValue(
		types.StringType,
		listStringValuesBanches,
	)

	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Set state to fully populated data
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Read refreshes the Terraform state with the latest data.
func (r *projectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var projectState projectResourceModel
	diags := req.State.Get(ctx, &projectState)

	if diags != nil {
		resp.Diagnostics.Append(diags...)
		return
	}

	if projectState.Slug.IsNull() {
		resp.Diagnostics.AddError(
			"Missing slug",
			"Missing slug",
		)
		return
	}

	apiProject, err := r.client.Get(ctx, projectState.Slug.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read CircleCI project with Slug "+projectState.Slug.ValueString(),
			err.Error(),
		)
		return
	}

	// Map response body to model
	projectState.Id = types.StringValue(apiProject.Id)
	projectState.Name = types.StringValue(apiProject.Name)
	projectState.Slug = types.StringValue(apiProject.Slug)
	projectState.OrganizationId = types.StringValue(apiProject.OrganizationId)
	projectState.OrganizationName = types.StringValue(apiProject.OrganizationName)
	projectState.OrganizationSlug = types.StringValue(apiProject.OrganizationSlug)
	projectState.VcsInfoDefaultBranch = types.StringValue(apiProject.VcsInfo.DefaultBranch)
	projectState.VcsInfoProvider = types.StringValue(apiProject.VcsInfo.Provider)
	projectState.VcsInfoUrl = types.StringValue(apiProject.VcsInfo.VcsUrl)

	slug := strings.Split(projectState.Slug.ValueString(), "/")
	projectSettings, err := r.client.GetSettings(
		ctx,
		slug[0],
		slug[1],
		slug[2],
	)

	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read CircleCI project settings",
			err.Error(),
		)
		return
	}
	projectState.AutoCancelBuilds = types.BoolPointerValue(projectSettings.Advanced.AutocancelBuilds)
	projectState.BuildForkPrs = types.BoolPointerValue(projectSettings.Advanced.BuildForkPrs)
	projectState.DisableSSH = types.BoolPointerValue(projectSettings.Advanced.DisableSSH)
	projectState.ForksReceiveSecretEnvVars = types.BoolPointerValue(projectSettings.Advanced.ForksReceiveSecretEnvVars)
	projectState.OSS = types.BoolPointerValue(projectSettings.Advanced.OSS)
	projectState.SetGithubStatus = types.BoolPointerValue(projectSettings.Advanced.SetGithubStatus)
	projectState.SetupWorkflows = types.BoolPointerValue(projectSettings.Advanced.SetupWorkflows)
	projectState.WriteSettingsRequiresAdmin = types.BoolPointerValue(projectSettings.Advanced.WriteSettingsRequiresAdmin)

	pROnlyBranchOverridesAttributeValues := make([]attr.Value, len(projectSettings.Advanced.PROnlyBranchOverrides))
	for index, elem := range projectSettings.Advanced.PROnlyBranchOverrides {
		pROnlyBranchOverridesAttributeValues[index] = types.StringValue(elem)
	}
	PROnlyBranchOverridesSetValue, _ := types.SetValue(types.StringType, pROnlyBranchOverridesAttributeValues)
	projectState.PROnlyBranchOverrides = PROnlyBranchOverridesSetValue

	// Set state
	diags = resp.State.Set(ctx, &projectState)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *projectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// ModifyPlan carries the state value into the plan for every setting the
	// configuration omits, so the plan is not where "was this set?" can be
	// read from. Only the configuration says what the practitioner manages.
	var config projectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var prOnlybranchOverrides []string
	if !config.PROnlyBranchOverrides.IsNull() && !config.PROnlyBranchOverrides.IsUnknown() {
		resp.Diagnostics.Append(config.PROnlyBranchOverrides.ElementsAs(ctx, &prOnlybranchOverrides, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	// Omit unset and unknown values. ValueBoolPointer turns unknown into false,
	// so an update that only changes oss would otherwise disable every unset
	// toggle.
	advanceSettings := project.AdvanceSettings{
		AutocancelBuilds:           optionalBool(config.AutoCancelBuilds),
		BuildForkPrs:               optionalBool(config.BuildForkPrs),
		DisableSSH:                 optionalBool(config.DisableSSH),
		ForksReceiveSecretEnvVars:  optionalBool(config.ForksReceiveSecretEnvVars),
		OSS:                        optionalBool(config.OSS),
		SetGithubStatus:            optionalBool(config.SetGithubStatus),
		SetupWorkflows:             optionalBool(config.SetupWorkflows),
		WriteSettingsRequiresAdmin: optionalBool(config.WriteSettingsRequiresAdmin),
		PROnlyBranchOverrides:      prOnlybranchOverrides,
	}
	slug := strings.Split(state.Slug.ValueString(), "/")
	projectSettings := project.ProjectSettings{
		Advanced: advanceSettings,
	}
	updatedProject, err := r.client.UpdateSettings(ctx, projectSettings, slug[0], slug[1], slug[2])
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Update CircleCI project settings for project: "+state.Slug.String(),
			err.Error(),
		)
		return
	}

	if ossEnableIgnored(config.OSS, updatedProject.Advanced.OSS) {
		resp.Diagnostics.AddError(
			"CircleCI did not enable open source builds",
			"Setting oss to true only takes effect when the project's repository is open source. CircleCI left oss disabled.",
		)
		return
	}

	state.AutoCancelBuilds = types.BoolPointerValue(updatedProject.Advanced.AutocancelBuilds)
	state.BuildForkPrs = types.BoolPointerValue(updatedProject.Advanced.BuildForkPrs)
	state.DisableSSH = types.BoolPointerValue(updatedProject.Advanced.DisableSSH)
	state.ForksReceiveSecretEnvVars = types.BoolPointerValue(updatedProject.Advanced.ForksReceiveSecretEnvVars)
	state.OSS = types.BoolPointerValue(updatedProject.Advanced.OSS)
	state.SetGithubStatus = types.BoolPointerValue(updatedProject.Advanced.SetGithubStatus)
	state.SetupWorkflows = types.BoolPointerValue(updatedProject.Advanced.SetupWorkflows)
	state.WriteSettingsRequiresAdmin = types.BoolPointerValue(updatedProject.Advanced.WriteSettingsRequiresAdmin)

	if len(projectSettings.Advanced.PROnlyBranchOverrides) > 0 {
		pROnlyBranchOverridesAttributeValues := make([]attr.Value, len(updatedProject.Advanced.PROnlyBranchOverrides))
		for index, elem := range projectSettings.Advanced.PROnlyBranchOverrides {
			pROnlyBranchOverridesAttributeValues[index] = types.StringValue(elem)
		}
		PROnlyBranchOverridesSetValue, _ := types.SetValue(types.StringType, pROnlyBranchOverridesAttributeValues)
		state.PROnlyBranchOverrides = PROnlyBranchOverridesSetValue
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// ModifyPlan keeps the advanced settings the configuration omits at their
// state values on an in-place update.
//
// They are Optional and Computed, so the framework plans every one the
// configuration leaves out as unknown whenever anything else on the project
// changes. That is how `oss = false -> (known after apply)` appeared on every
// settings diff once oss became an attribute: configurations written before
// it existed never name it. The provider does not write an omitted setting,
// so CircleCI keeps its value and the state value is the right plan.
//
// The exception is forks_receive_secret_env_vars while oss changes: CircleCI
// can change it as a side effect, so when the configuration leaves it out it
// stays unknown rather than being promised a value the apply may not return.
func (r *projectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Create and destroy have no prior settings to carry over.
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var config, plan, state projectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An unknown oss may turn out to differ from state, so it counts as a change.
	ossChanges := config.OSS.IsUnknown() || (!config.OSS.IsNull() && !config.OSS.Equal(state.OSS))

	keepBool := func(cfg types.Bool, planned *types.Bool, prior types.Bool) {
		if cfg.IsNull() && planned.IsUnknown() && !prior.IsNull() {
			*planned = prior
		}
	}
	keepBool(config.AutoCancelBuilds, &plan.AutoCancelBuilds, state.AutoCancelBuilds)
	keepBool(config.BuildForkPrs, &plan.BuildForkPrs, state.BuildForkPrs)
	keepBool(config.DisableSSH, &plan.DisableSSH, state.DisableSSH)
	keepBool(config.OSS, &plan.OSS, state.OSS)
	keepBool(config.SetGithubStatus, &plan.SetGithubStatus, state.SetGithubStatus)
	keepBool(config.SetupWorkflows, &plan.SetupWorkflows, state.SetupWorkflows)
	keepBool(config.WriteSettingsRequiresAdmin, &plan.WriteSettingsRequiresAdmin, state.WriteSettingsRequiresAdmin)
	if !ossChanges {
		keepBool(config.ForksReceiveSecretEnvVars, &plan.ForksReceiveSecretEnvVars, state.ForksReceiveSecretEnvVars)
	}
	if config.PROnlyBranchOverrides.IsNull() && plan.PROnlyBranchOverrides.IsUnknown() && !state.PROnlyBranchOverrides.IsNull() {
		plan.PROnlyBranchOverrides = state.PROnlyBranchOverrides
	}

	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *projectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Retrieve values from state
	var state projectResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Delete existing project
	err := r.client.Delete(ctx, state.Slug.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting CircleCi Project",
			"Could not delete project, unexpected error: "+err.Error(),
		)
		return
	}
}

// Configure adds the provider configured client to the resource.
func (r *projectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Add a nil check when handling ProviderData because Terraform
	// sets that data after it calls the ConfigureProvider RPC.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*CircleCiClientWrapper)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *circleciClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client.ProjectService
}

// knownBool reports a configured boolean. Null and unknown are not configured.
// Unknown must not fall through to ValueBoolPointer, which returns false.
func knownBool(v types.Bool) (bool, bool) {
	if v.IsNull() || v.IsUnknown() {
		return false, false
	}
	return v.ValueBool(), true
}

func optionalBool(v types.Bool) *bool {
	value, ok := knownBool(v)
	if !ok {
		return nil
	}
	return common.Bool(value)
}

// boolOrFalse reports a configured boolean, falling back to false. It supplies
// the create defaults the provider writes whether or not the configuration
// asks for them, so that dropping one stays a deliberate decision.
func boolOrFalse(v types.Bool) *bool {
	value, _ := knownBool(v)
	return common.Bool(value)
}

// ossEnableIgnored reports whether the practitioner asked to enable oss and
// CircleCI left it disabled. The settings API still returns success in that
// case when the repository is not open source.
func ossEnableIgnored(requested types.Bool, applied *bool) bool {
	if requested.IsNull() || requested.IsUnknown() || !requested.ValueBool() {
		return false
	}

	return applied == nil || !*applied
}

func (r *projectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(
		ctx, path.Root("slug"), req.ID,
	)...)

	if resp.Diagnostics.HasError() {
		return
	}
}
