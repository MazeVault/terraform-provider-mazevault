package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &ConfigTemplateResource{}
var _ resource.ResourceWithImportState = &ConfigTemplateResource{}

func NewConfigTemplateResource() resource.Resource { return &ConfigTemplateResource{} }

type ConfigTemplateResource struct{ client *mazevault.Client }

// supportedConfigTemplateTypes mirrors the Configuration Management template types accepted by the backend;
// naming_convention and secret_naming_policy are stored through the same endpoint but validated by their
// dedicated services, so they are accepted here as well.
var supportedConfigTemplateTypes = []string{
	"naming_convention",
	"secret_pattern",
	"secret_naming_policy",
	"discovery_policy",
	"exclusion_rule",
	"resource_visibility_policy",
	"parser",
}

func isSupportedConfigTemplateType(value string) bool {
	for _, t := range supportedConfigTemplateTypes {
		if t == value {
			return true
		}
	}
	return false
}

type ConfigTemplateModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Name           types.String `tfsdk:"name"`
	Description    types.String `tfsdk:"description"`
	TemplateType   types.String `tfsdk:"template_type"`
	Definition     types.String `tfsdk:"definition"`
	IsActive       types.Bool   `tfsdk:"is_active"`
	IsDefault      types.Bool   `tfsdk:"is_default"`
	Priority       types.Int64  `tfsdk:"priority"`
}

func (r *ConfigTemplateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_config_template"
}

func (r *ConfigTemplateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an organization config-management template (the backend's `ConfigManagementTemplate`): a typed JSON definition such as a secret pattern, parser, exclusion rule, discovery policy or resource visibility policy.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the config template.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the organization that owns this template.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Template name.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Description of the template's purpose.",
			},
			"definition": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Template definition as a JSON object, validated by the backend against `template_type`. Use `jsonencode({...})`.",
				Validators:          []validator.String{JSONObjectString()},
			},
			"template_type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Template type: `naming_convention`, `secret_pattern`, `secret_naming_policy`, `parser`, `exclusion_rule`, `discovery_policy` or `resource_visibility_policy`.",
				Validators:          []validator.String{OneOfString(supportedConfigTemplateTypes...)},
			},
			"is_active": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether the template is active. Defaults to the backend value (`true`) when omitted.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"is_default": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether the template is the organization default for its `template_type`. Defaults to the backend value (`false`) when omitted.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"priority": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Evaluation priority; lower numbers win. Defaults to the backend value (`100`) when omitted. A zero value is skipped by the backend on create (its default applies instead).",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *ConfigTemplateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ConfigTemplateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ConfigTemplateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	payload, err := r.buildRequest(data)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Config Template", err.Error())
		return
	}
	created, err := r.client.CreateConfigTemplate(data.OrganizationID.ValueString(), payload)
	if err != nil {
		resp.Diagnostics.AddError("Create Config Template Error", fmt.Sprintf("Unable to create config template: %s", err))
		return
	}
	data.ID = types.StringValue(created.ID)
	r.applyComputed(&data, created)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ConfigTemplateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ConfigTemplateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tmpl, err := r.client.GetConfigTemplate(data.OrganizationID.ValueString(), data.ID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read Config Template Error", fmt.Sprintf("Unable to read config template: %s", err))
		return
	}
	if tmpl == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	data.Name = types.StringValue(tmpl.Name)
	data.Description = readString(data.Description, tmpl.Description)
	data.Definition = types.StringValue(configContent(tmpl.Definition, data.Definition.ValueString()))
	data.TemplateType = types.StringValue(tmpl.TemplateType)
	r.applyComputed(&data, tmpl)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ConfigTemplateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state ConfigTemplateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	payload, err := r.buildRequest(plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Config Template", err.Error())
		return
	}
	updated, err := r.client.UpdateConfigTemplate(state.OrganizationID.ValueString(), state.ID.ValueString(), payload)
	if err != nil {
		resp.Diagnostics.AddError("Update Config Template Error", fmt.Sprintf("Unable to update config template: %s", err))
		return
	}
	plan.ID = state.ID
	r.applyComputed(&plan, updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ConfigTemplateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ConfigTemplateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := ignoreNotFound(r.client.DeleteConfigTemplate(data.OrganizationID.ValueString(), data.ID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Delete Config Template Error", fmt.Sprintf("Unable to delete config template: %s", err))
	}
}

// ImportState implements resource.ResourceWithImportState.
// Import ID format: "<organization_id>/<resource_id>"
func (r *ConfigTemplateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := splitImportID(req.ID)
	if parts == nil {
		resp.Diagnostics.AddError("Import Error",
			"Import ID must be in the format \"<organization_id>/<resource_id>\"")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

// buildRequest validates the definition against the backend definition validator and maps the model to the backend
// payload. is_active, is_default and priority are sent as pointers only when the plan sets them, so an unset
// attribute keeps the backend defaults (is_active=true, priority=100) instead of being forced to a zero value.
func (r *ConfigTemplateResource) buildRequest(data ConfigTemplateModel) (*mazevault.CreateConfigTemplateRequest, error) {
	templateType := data.TemplateType.ValueString()
	definition, err := parseJSONObject("definition", data.Definition.ValueString())
	if err != nil {
		return nil, err
	}
	result, err := r.client.ValidateConfigTemplateDefinition(data.OrganizationID.ValueString(), templateType, definition)
	if err != nil {
		return nil, fmt.Errorf("unable to validate definition: %w", err)
	}
	if result != nil && !result.Valid {
		issues := make([]string, 0, len(result.Errors))
		for _, issue := range result.Errors {
			issues = append(issues, fmt.Sprintf("%s: %s", issue.Field, issue.Message))
		}
		return nil, fmt.Errorf("definition rejected by backend validator for template_type %q: %s", templateType, strings.Join(issues, "; "))
	}
	payload := &mazevault.CreateConfigTemplateRequest{
		Name:         data.Name.ValueString(),
		Description:  data.Description.ValueString(),
		TemplateType: templateType,
		Definition:   definition,
	}
	if !data.IsActive.IsNull() && !data.IsActive.IsUnknown() {
		v := data.IsActive.ValueBool()
		payload.IsActive = &v
	}
	if !data.IsDefault.IsNull() && !data.IsDefault.IsUnknown() {
		v := data.IsDefault.ValueBool()
		payload.IsDefault = &v
	}
	if !data.Priority.IsNull() && !data.Priority.IsUnknown() {
		v := int(data.Priority.ValueInt64())
		payload.Priority = &v
	}
	return payload, nil
}

// applyComputed reflects the backend-owned fields of a config template into the model.
func (r *ConfigTemplateResource) applyComputed(data *ConfigTemplateModel, tmpl *mazevault.ConfigTemplate) {
	data.IsActive = types.BoolValue(tmpl.IsActive)
	data.IsDefault = types.BoolValue(tmpl.IsDefault)
	data.Priority = types.Int64Value(int64(tmpl.Priority))
}

// configDefinition turns the definition attribute into the backend's definition: a JSON object is sent as an object,
// anything else as the raw string (the backend rejects a non-object definition with a 400).
func configDefinition(content string) interface{} {
	var obj map[string]interface{}
	if json.Unmarshal([]byte(content), &obj) == nil && obj != nil {
		return obj
	}
	return content
}

// configContent renders the backend's definition as the definition attribute, keeping the configured text when it
// encodes the same object (so key order and whitespace do not cause a diff).
func configContent(def interface{}, current string) string {
	if s, ok := def.(string); ok {
		return s
	}
	if def == nil {
		return ""
	}
	if reflect.DeepEqual(configDefinition(current), def) {
		return current
	}
	b, err := json.Marshal(def)
	if err != nil {
		return current
	}
	return string(b)
}
