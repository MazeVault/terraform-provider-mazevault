package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var (
	_ resource.Resource                = &AgentProjectBindingResource{}
	_ resource.ResourceWithImportState = &AgentProjectBindingResource{}
)

func NewAgentProjectBindingResource() resource.Resource { return &AgentProjectBindingResource{} }

// AgentProjectBindingResource binds an agent to a project (POST /projects/{id}/integrations/agents) and changes its
// options in place (PUT /agent-integrations/{id}). The backend keeps exactly one binding per (project, agent): only a
// different project or agent replaces it, and an agent that is already bound is adopted instead of failing on the
// unique constraint: the configured options are changed, the others keep their values, and destroy leaves it.
type AgentProjectBindingResource struct{ client *mazevault.Client }

type AgentProjectBindingModel struct {
	ID                    types.String `tfsdk:"id"`
	ProjectID             types.String `tfsdk:"project_id"`
	AgentID               types.String `tfsdk:"agent_id"`
	IntegrationName       types.String `tfsdk:"integration_name"`
	Description           types.String `tfsdk:"description"`
	AutoAssignDiscoveries types.Bool   `tfsdk:"auto_assign_discoveries"`
	AllowDeployment       types.Bool   `tfsdk:"allow_deployment"`
	Environment           types.String `tfsdk:"environment"`
	AdoptExisting         types.Bool   `tfsdk:"adopt_existing"`
	KeepOnDestroy         types.Bool   `tfsdk:"keep_on_destroy"`
	Adopted               types.Bool   `tfsdk:"adopted"`
}

func (r *AgentProjectBindingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent_project_binding"
}

func (r *AgentProjectBindingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Binds a registered agent to a project: the project's *Integrations* page lists the agent and discovery " +
			"may auto-assign the certificates it finds to the project. A binding is **not** required for deployment targets " +
			"(`agent_file`, `agent_keystore`, `agent_sync`): those accept any agent of the resource's organization.\n\n" +
			"The backend keeps exactly one binding per project and agent. Its options change in place; a different " +
			"`project_id` or `agent_id` replaces the binding. An option left out of the configuration is not managed: a new " +
			"binding gets the default, afterwards it keeps whatever value it has (e.g. set in the UI). An agent that is " +
			"already bound to the project is adopted (`adopt_existing`): only the configured options are changed, and " +
			"destroy leaves the binding in place (`adopted`); `keep_on_destroy` also leaves a binding Terraform created.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Identifier of the binding (project_agent_integrations).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The project.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"agent_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The agent (`data.mazevault_agents`); it must be registered in the project's organization.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"integration_name": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Name shown on the project's Integrations page. The backend stores it as given; when it is " +
					"empty the page shows the agent's name instead. Not set: a new binding gets `\"\"`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"description": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Free text. Not set: a new binding gets `\"\"`; set `\"\"` to clear it.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"auto_assign_discoveries": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Assign the certificates the agent discovers to this project automatically. Not set: a new binding gets `false`.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"allow_deployment": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Informational flag of the binding (the backend does not enforce it on deployment targets). " +
					"Not set: a new binding gets `true`.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"environment": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Environment the binding is scoped to, stored exactly as written (case-sensitive; 2-32 letters, " +
					"digits, `-` or `_`, starting with a letter; not `default`, `all`, `system` or `none`); `\"\"` = unbound. " +
					"Not set: a new binding is unbound; set `\"\"` to unbind.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"adopt_existing": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
				MarkdownDescription: "When the agent is already bound to the project, take that binding over instead of failing: " +
					"only the options set in the configuration are changed (a warning names them), the others keep their " +
					"values, and destroy leaves the binding in place. Default `true`.",
			},
			"keep_on_destroy": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				MarkdownDescription: "Leave the binding on the backend when the resource is destroyed (only the state entry is removed), " +
					"also when Terraform created it. An adopted binding is always left. Default `false`.",
			},
			"adopted": schema.BoolAttribute{
				Computed: true,
				MarkdownDescription: "`true` when the binding already existed and was adopted (`adopt_existing`): Terraform did not " +
					"create it, so destroy leaves it in place. `false` for a binding Terraform created or that was imported, " +
					"and for state written by provider versions before this attribute.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *AgentProjectBindingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*mazevault.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *mazevault.Client, got: %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *AgentProjectBindingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data AgentProjectBindingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// An option the configuration leaves out is unknown in the plan: adoption keeps the binding's value, a new
	// binding gets the default below.
	projectID, agentID := data.ProjectID.ValueString(), data.AgentID.ValueString()
	if data.AdoptExisting.ValueBool() {
		existing, err := r.client.GetProjectAgentBinding(projectID, agentID)
		if err != nil && !mazevault.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Read Agent Project Binding Error", fmt.Sprintf("Unable to list the agents of project %s: %s", projectID, err))
			return
		}
		if existing != nil {
			if drift := bindingDrift(&data, existing); len(drift) > 0 {
				updated, err := r.client.UpdateProjectAgentBinding(existing.ID, desiredBinding(&data, existing))
				if err != nil {
					resp.Diagnostics.AddError("Update Agent Binding Error",
						fmt.Sprintf("Agent %s is already bound to project %s (binding %s); bringing it to the configured options (%s) failed: %s",
							agentID, projectID, existing.ID, strings.Join(drift, ", "), err))
					return
				}
				resp.Diagnostics.AddWarning("Existing agent binding adopted and updated",
					fmt.Sprintf("Agent %s was already bound to project %s (binding %s); its options were changed to the configuration: %s. "+
						"Options the configuration does not set keep their values; destroy leaves the binding in place.",
						agentID, projectID, existing.ID, strings.Join(drift, ", ")))
				existing = updated
			} else {
				resp.Diagnostics.AddWarning("Existing agent binding adopted",
					fmt.Sprintf("Agent %s was already bound to project %s (binding %s) with the configured options; destroy leaves it in place.",
						agentID, projectID, existing.ID))
			}
			r.apply(&data, existing)
			data.Adopted = types.BoolValue(true)
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}
	created, err := r.client.BindProjectAgent(projectID, &mazevault.BindProjectAgentRequest{
		AgentID:               agentID,
		IntegrationName:       data.IntegrationName.ValueString(),
		Description:           data.Description.ValueString(),
		AutoAssignDiscoveries: boolOr(data.AutoAssignDiscoveries, false),
		AllowDeployment:       boolOr(data.AllowDeployment, true),
		Environment:           data.Environment.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Bind Agent Error", fmt.Sprintf("Unable to bind agent %s to project %s: %s", agentID, projectID, err))
		return
	}
	r.apply(&data, created)
	data.Adopted = types.BoolValue(false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AgentProjectBindingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AgentProjectBindingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	binding, err := r.client.GetProjectAgentBinding(data.ProjectID.ValueString(), data.AgentID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read Agent Project Binding Error", fmt.Sprintf("Unable to read the agent binding: %s", err))
		return
	}
	r.apply(&data, binding)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Update changes the binding's options in place (PUT /agent-integrations/{id}); adopt_existing and keep_on_destroy
// are provider-side switches and adopted is kept, so they are only stored.
func (r *AgentProjectBindingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state AgentProjectBindingModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = state.ID
	current := &mazevault.ProjectAgentBinding{
		ID:                    state.ID.ValueString(),
		ProjectID:             state.ProjectID.ValueString(),
		AgentID:               state.AgentID.ValueString(),
		IntegrationName:       state.IntegrationName.ValueString(),
		Description:           state.Description.ValueString(),
		AutoAssignDiscoveries: state.AutoAssignDiscoveries.ValueBool(),
		AllowDeployment:       state.AllowDeployment.ValueBool(),
		Environment:           state.Environment.ValueString(),
	}
	if len(bindingDrift(&plan, current)) > 0 {
		updated, err := r.client.UpdateProjectAgentBinding(state.ID.ValueString(), desiredBinding(&plan, current))
		if err != nil {
			resp.Diagnostics.AddError("Update Agent Binding Error", fmt.Sprintf("Unable to update agent binding %s: %s", state.ID.ValueString(), err))
			return
		}
		current = updated
	}
	planned := plan
	r.apply(&plan, current)
	// State of an older provider version can hold null here (description, adopted, an unset name), and so does the
	// plan when it was made without a refresh: it must stay null; the next refresh reads the backend's values.
	for _, v := range []struct{ planned, got *types.String }{
		{&planned.IntegrationName, &plan.IntegrationName}, {&planned.Description, &plan.Description}, {&planned.Environment, &plan.Environment},
	} {
		if v.planned.IsNull() {
			*v.got = *v.planned
		}
	}
	if planned.Adopted.IsNull() {
		plan.Adopted = planned.Adopted
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// desiredBinding is the full PUT body (the backend stores every field): the configured options, and the binding's
// current value for every option the configuration leaves out (unknown in the plan).
func desiredBinding(data *AgentProjectBindingModel, current *mazevault.ProjectAgentBinding) *mazevault.UpdateProjectAgentBindingRequest {
	return &mazevault.UpdateProjectAgentBindingRequest{
		IntegrationName:       stringOr(data.IntegrationName, current.IntegrationName),
		Description:           stringOr(data.Description, current.Description),
		AutoAssignDiscoveries: boolOr(data.AutoAssignDiscoveries, current.AutoAssignDiscoveries),
		AllowDeployment:       boolOr(data.AllowDeployment, current.AllowDeployment),
		Environment:           stringOr(data.Environment, current.Environment),
	}
}

// bindingDrift names the options in which the binding differs from the plan (unknown = not configured, never drift).
func bindingDrift(data *AgentProjectBindingModel, current *mazevault.ProjectAgentBinding) []string {
	var drift []string
	str := func(name string, v types.String, cur string) {
		if !v.IsUnknown() && v.ValueString() != cur {
			drift = append(drift, name)
		}
	}
	boolean := func(name string, v types.Bool, cur bool) {
		if !v.IsUnknown() && v.ValueBool() != cur {
			drift = append(drift, name)
		}
	}
	str("integration_name", data.IntegrationName, current.IntegrationName)
	str("description", data.Description, current.Description)
	str("environment", data.Environment, current.Environment)
	boolean("auto_assign_discoveries", data.AutoAssignDiscoveries, current.AutoAssignDiscoveries)
	boolean("allow_deployment", data.AllowDeployment, current.AllowDeployment)
	return drift
}

func stringOr(v types.String, def string) string {
	if v.IsUnknown() || v.IsNull() {
		return def
	}
	return v.ValueString()
}

func boolOr(v types.Bool, def bool) bool {
	if v.IsUnknown() || v.IsNull() {
		return def
	}
	return v.ValueBool()
}

func (r *AgentProjectBindingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AgentProjectBindingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if data.Adopted.ValueBool() {
		resp.Diagnostics.AddWarning("Adopted agent binding kept",
			fmt.Sprintf("Agent %s was already bound to project %s when Terraform adopted the binding, so it stays bound; only the "+
				"Terraform state entry was removed. To let Terraform delete a binding, import it instead of adopting it.",
				data.AgentID.ValueString(), data.ProjectID.ValueString()))
		return
	}
	if data.KeepOnDestroy.ValueBool() {
		resp.Diagnostics.AddWarning("Agent binding kept",
			fmt.Sprintf("keep_on_destroy is set: agent %s stays bound to project %s; only the Terraform state entry was removed.",
				data.AgentID.ValueString(), data.ProjectID.ValueString()))
		return
	}
	if err := ignoreNotFound(r.client.UnbindProjectAgent(data.ProjectID.ValueString(), data.AgentID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Unbind Agent Error", fmt.Sprintf("Unable to unbind the agent: %s", err))
	}
}

// ImportState takes "<project_id>/<agent_id>".
func (r *AgentProjectBindingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := splitImportID(req.ID)
	if parts == nil {
		resp.Diagnostics.AddError("Import Error", "Import ID must be in the format \"<project_id>/<agent_id>\"")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("agent_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("adopt_existing"), true)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("keep_on_destroy"), false)...)
	// An imported binding is managed like one Terraform created: destroy removes it.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("adopted"), false)...)
}

// apply reads a binding into the state: the backend's values as they are, so a value cleared on the backend shows as
// drift. The provider-side switches keep their values (their defaults for state of older versions).
func (r *AgentProjectBindingResource) apply(data *AgentProjectBindingModel, b *mazevault.ProjectAgentBinding) {
	data.ID = types.StringValue(b.ID)
	if b.ProjectID != "" {
		data.ProjectID = types.StringValue(b.ProjectID)
	}
	if b.AgentID != "" {
		data.AgentID = types.StringValue(b.AgentID)
	}
	data.IntegrationName = types.StringValue(b.IntegrationName)
	data.Description = types.StringValue(b.Description)
	data.AutoAssignDiscoveries = types.BoolValue(b.AutoAssignDiscoveries)
	data.AllowDeployment = types.BoolValue(b.AllowDeployment)
	data.Environment = types.StringValue(b.Environment)
	if data.AdoptExisting.IsNull() || data.AdoptExisting.IsUnknown() {
		data.AdoptExisting = types.BoolValue(true)
	}
	if data.KeepOnDestroy.IsNull() || data.KeepOnDestroy.IsUnknown() {
		data.KeepOnDestroy = types.BoolValue(false)
	}
	if data.Adopted.IsNull() || data.Adopted.IsUnknown() {
		data.Adopted = types.BoolValue(false)
	}
}
