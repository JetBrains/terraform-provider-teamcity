package teamcity

import (
	"context"
	"errors"
	"fmt"
	"terraform-provider-teamcity/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &contextParamsResource{}
	_ resource.ResourceWithConfigure   = &contextParamsResource{}
	_ resource.ResourceWithImportState = &contextParamsResource{}
)

func NewContextParamsResource() resource.Resource {
	return &contextParamsResource{}
}

type contextParamsResource struct {
	client *client.Client
}

type contextParamsResourceModel struct {
	Project types.String `tfsdk:"project_id"`
	Params  types.Map    `tfsdk:"params"`
}

func (r *contextParamsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_context_parameters"
}

func (r *contextParamsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "With context parameters, it is possible to maintain a single Kotlin DSL code and use it in different projects on the same TeamCity server. Each of these projects can have own values of context parameters. Versioned settings must be enabled on the target project before setting context parameters. More details [here](https://www.jetbrains.com/help/teamcity/kotlin-dsl.html#Use+Context+Parameters+in+DSL)",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{
				Description: "Project ID. Versioned settings must be enabled on this project before setting context parameters.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"params": schema.MapAttribute{
				Description: "Map of context parameter names to values.",
				Required:    true,
				ElementType: types.StringType,
			},
		},
	}
}

func (r *contextParamsResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*client.Client)
}

func (r *contextParamsResource) ensureVersionedSettingsEnabled(projectID string, diags *diag.Diagnostics) bool {
	vs, err := r.client.GetVersionedSettings(projectID)
	if err != nil {
		diags.AddError(
			"Error reading versioned settings",
			err.Error(),
		)
		return false
	}
	if vs == nil {
		diags.AddError(
			"Project not found",
			fmt.Sprintf("Project %q was not found.", projectID),
		)
		return false
	}
	if vs.SynchronizationMode != "enabled" {
		diags.AddError(
			"Versioned settings are not enabled",
			fmt.Sprintf(
				"Cannot set context parameters on project %q because its versioned settings synchronization mode is %q (must be \"enabled\"). "+
					"TeamCity requires versioned settings to be enabled directly on the project for context parameters to take effect and be reliably persisted. "+
					"Enable versioned settings first (for example, using a teamcity_versioned_settings resource and setting project_id = teamcity_versioned_settings.<name>.project_id or depends_on).",
				projectID,
				vs.SynchronizationMode,
			),
		)
		return false
	}
	return true
}

func (r *contextParamsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan contextParamsResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var params map[string]string
	diags = plan.Params.ElementsAs(ctx, &params, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := plan.Project.ValueString()
	if !r.ensureVersionedSettingsEnabled(projectID, &resp.Diagnostics) {
		return
	}

	result, err := r.client.SetContextParams(projectID, params)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error setting context parameters",
			err.Error(),
		)
		return
	}
	v, diags := types.MapValueFrom(ctx, types.StringType, result)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var newState contextParamsResourceModel
	newState.Project = plan.Project
	newState.Params = v

	diags = resp.State.Set(ctx, newState)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *contextParamsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state contextParamsResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := state.Project.ValueString()
	vs, err := r.client.GetVersionedSettings(projectID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error reading versioned settings",
			err.Error(),
		)
		return
	}
	if vs == nil || vs.SynchronizationMode != "enabled" {
		resp.State.RemoveResource(ctx)
		return
	}

	result, err := r.client.GetContextParams(projectID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error reading context parameters",
			err.Error(),
		)
		return
	}
	if result == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	v, diags := types.MapValueFrom(ctx, types.StringType, result)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var newState contextParamsResourceModel
	newState.Project = state.Project
	newState.Params = v

	diags = resp.State.Set(ctx, newState)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *contextParamsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan contextParamsResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var params map[string]string
	diags = plan.Params.ElementsAs(ctx, &params, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := plan.Project.ValueString()
	if !r.ensureVersionedSettingsEnabled(projectID, &resp.Diagnostics) {
		return
	}

	result, err := r.client.SetContextParams(projectID, params)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error setting context parameters",
			err.Error(),
		)
		return
	}
	v, diags := types.MapValueFrom(ctx, types.StringType, result)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var newState contextParamsResourceModel
	newState.Project = plan.Project
	newState.Params = v

	diags = resp.State.Set(ctx, newState)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *contextParamsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state contextParamsResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var params map[string]string
	_, err := r.client.SetContextParams(state.Project.ValueString(), params)
	if err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError(
			"Error deleting context parameters",
			err.Error(),
		)
		return
	}
}

func (r *contextParamsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("project_id"), req, resp)
}
