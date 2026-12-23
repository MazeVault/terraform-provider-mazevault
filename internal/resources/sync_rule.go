package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &SyncRuleResource{}
var _ resource.ResourceWithImportState = &SyncRuleResource{}

// NewSyncRuleResource returns a new mazevault_sync_rule resource.
func NewSyncRuleResource() resource.Resource { return &SyncRuleResource{} }

type SyncRuleResource struct{ client *mazevault.Client }

type SyncRuleModel struct {
	ID                   types.String `tfsdk:"id"`
	Name                 types.String `tfsdk:"name"`
	ProjectID            types.String `tfsdk:"project_id"`
	IntegrationID        types.String `tfsdk:"integration_id"`
	TargetEnvironment    types.String `tfsdk:"target_environment"`
	SourcePath           types.String `tfsdk:"source_path"`
	KeyTransformTemplate types.String `tfsdk:"key_transform_template"`
	ConflictStrategy     types.String `tfsdk:"conflict_strategy"`
	SyncDirection        types.String `tfsdk:"sync_direction"`
	SyncMode             types.String `tfsdk:"sync_mode"`
}

func (r *SyncRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sync_rule"
}

func (r *SyncRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a synchronization rule between MazeVault and an external secret provider (KV, GitHub, GitLab, Azure KV, etc.).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The unique identifier of the sync rule.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Human-readable name for the sync rule.",
			},
			"project_id": schema.StringAttribute{
				Required:      true,
				Description:   "The project this sync rule belongs to. Changing it replaces the rule: the backend never moves a rule to another project.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"integration_id": schema.StringAttribute{
				Required:    true,
				Description: "The integration (Azure KV, GitHub Actions, etc.) used for synchronization.",
			},
			"target_environment": schema.StringAttribute{
				Optional:    true,
				Description: "The MazeVault environment to synchronize secrets into (e.g. production, staging).",
			},
			"source_path": schema.StringAttribute{
				Optional:    true,
				Description: "Path prefix in the external system (e.g. /secret/data/myapp or secrets/APP_).",
			},
			"key_transform_template": schema.StringAttribute{
				Optional:    true,
				Description: "Template for transforming key names, sent as the backend's `key_transform.template`. It must contain exactly one `{{key}}` placeholder (e.g. app-{{key}}).",
			},
			"conflict_strategy": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "How to resolve conflicts: manual_resolution, mazevault_wins, external_wins, most_recent_wins. Defaults to manual_resolution. Removing it from the configuration keeps the current value.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"sync_direction": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Direction of synchronization: pull (external → MazeVault), push (MazeVault → external), bidirectional. Defaults to pull. Removing it from the configuration keeps the current value.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"sync_mode": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Sync granularity: incremental (changes only) or full_sync (reconcile all). Defaults to incremental. Removing it from the configuration keeps the current value.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *SyncRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*mazevault.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *mazevault.Client, got: %T", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *SyncRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data SyncRuleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rule, err := r.client.CreateSyncRule(&mazevault.CreateSyncRuleRequest{
		Name:              data.Name.ValueString(),
		IntegrationID:     data.IntegrationID.ValueString(),
		ProjectID:         data.ProjectID.ValueString(),
		TargetEnvironment: data.TargetEnvironment.ValueString(),
		SourcePath:        data.SourcePath.ValueString(),
		KeyTransform:      keyTransform(data.KeyTransformTemplate.ValueString()),
		ConflictStrategy:  data.ConflictStrategy.ValueString(),
		SyncDirection:     data.SyncDirection.ValueString(),
		SyncMode:          data.SyncMode.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create sync rule: %s", err))
		return
	}

	data.ID = types.StringValue(rule.ID)
	data.ConflictStrategy = applyDefaulted(data.ConflictStrategy, rule.ConflictStrategy, "manual_resolution")
	data.SyncDirection = applyDefaulted(data.SyncDirection, rule.SyncDirection, "pull")
	data.SyncMode = applyDefaulted(data.SyncMode, rule.SyncMode, "incremental")
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SyncRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data SyncRuleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rule, err := r.client.GetSyncRule(data.ProjectID.ValueString(), data.ID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read sync rule %s: %s", data.ID.ValueString(), err))
		return
	}
	if rule == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	data.Name = types.StringValue(rule.Name)
	data.IntegrationID = types.StringValue(rule.IntegrationID)
	data.TargetEnvironment = readString(data.TargetEnvironment, rule.TargetEnvironment)
	data.SourcePath = readString(data.SourcePath, rule.SourcePath)
	data.KeyTransformTemplate = readString(data.KeyTransformTemplate, keepKeyTemplate(data.KeyTransformTemplate.ValueString(), keyTransformTemplate(rule.KeyTransform)))
	data.ConflictStrategy = readDefaulted(data.ConflictStrategy, rule.ConflictStrategy, "manual_resolution")
	data.SyncDirection = readDefaulted(data.SyncDirection, rule.SyncDirection, "pull")
	data.SyncMode = readDefaulted(data.SyncMode, rule.SyncMode, "incremental")
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SyncRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data SyncRuleModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rule, err := r.client.UpdateSyncRule(data.ProjectID.ValueString(), data.ID.ValueString(), &mazevault.CreateSyncRuleRequest{
		Name:              data.Name.ValueString(),
		IntegrationID:     data.IntegrationID.ValueString(),
		ProjectID:         data.ProjectID.ValueString(),
		TargetEnvironment: data.TargetEnvironment.ValueString(),
		SourcePath:        data.SourcePath.ValueString(),
		KeyTransform:      keyTransform(data.KeyTransformTemplate.ValueString()),
		ConflictStrategy:  data.ConflictStrategy.ValueString(),
		SyncDirection:     data.SyncDirection.ValueString(),
		SyncMode:          data.SyncMode.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update sync rule %s: %s", data.ID.ValueString(), err))
		return
	}

	data.Name = types.StringValue(rule.Name)
	data.ConflictStrategy = applyDefaulted(data.ConflictStrategy, rule.ConflictStrategy, "manual_resolution")
	data.SyncDirection = applyDefaulted(data.SyncDirection, rule.SyncDirection, "pull")
	data.SyncMode = applyDefaulted(data.SyncMode, rule.SyncMode, "incremental")
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SyncRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data SyncRuleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := ignoreNotFound(r.client.DeleteSyncRule(data.ProjectID.ValueString(), data.ID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete sync rule %s: %s", data.ID.ValueString(), err))
	}
}

// ImportState implements resource.ResourceWithImportState.
// Import ID format: "<project_id>/<resource_id>"
func (r *SyncRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := splitImportID(req.ID)
	if parts == nil {
		resp.Diagnostics.AddError("Import Error",
			"Import ID must be in the format \"<project_id>/<resource_id>\"")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

// keyTransform wraps the key template into the backend's key_transform object; nil when no template is set.
func keyTransform(template string) map[string]interface{} {
	if template == "" {
		return nil
	}
	return map[string]interface{}{"template": template}
}

// keepKeyTemplate keeps the configured template when the backend stored its canonical form: it trims it and
// spells {{secret_key}} / {{source_key}} as {{key}}.
func keepKeyTemplate(configured, stored string) string {
	canonical := strings.NewReplacer("{{secret_key}}", "{{key}}", "{{source_key}}", "{{key}}").Replace(strings.TrimSpace(configured))
	if canonical == stored {
		return configured
	}
	return stored
}

// keyTransformTemplate reads the template back from the backend's key_transform (template, target_template or
// name_template, the same precedence as the backend).
func keyTransformTemplate(kt map[string]interface{}) string {
	for _, field := range []string{"template", "target_template", "name_template"} {
		if v, ok := kt[field].(string); ok {
			return v
		}
	}
	return ""
}
