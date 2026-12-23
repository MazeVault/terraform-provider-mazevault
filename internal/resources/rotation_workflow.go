package resources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &RotationWorkflowResource{}
var _ resource.ResourceWithImportState = &RotationWorkflowResource{}

type RotationWorkflowResource struct {
	client *mazevault.Client
}

type RotationWorkflowResourceModel struct {
	ID                  types.String              `tfsdk:"id"`
	SecretID            types.String              `tfsdk:"secret_id"`
	Environment         types.String              `tfsdk:"environment"`
	TTLHours            types.Int64               `tfsdk:"ttl_hours"`
	RotationStrategy    types.String              `tfsdk:"rotation_strategy"`
	LinkedIntegrations  types.List                `tfsdk:"linked_integrations"`
	PostRotationActions []PostRotationActionModel `tfsdk:"post_rotation_actions"`
	// Extended attributes for target environment and resource kind.
	// NOTE: `scope` and `grace_period_minutes` have been removed — the backend API
	// does not accept them on the rotation/configs endpoint.
	TargetEnvironment types.String `tfsdk:"target_environment"`
	ResourceKind      types.String `tfsdk:"resource_kind"`
}

type PostRotationActionModel struct {
	Type              types.String `tfsdk:"type"`
	Config            types.Map    `tfsdk:"config"`
	Order             types.Int64  `tfsdk:"order"`
	OnFailure         types.String `tfsdk:"on_failure"`
	GatewayID         types.String `tfsdk:"gateway_id"`
	TargetEnvironment types.String `tfsdk:"target_environment"`
}

// readPostActions rebuilds the post-rotation actions from the response, an empty answer included, so actions removed
// on the backend leave the state. Unset optional fields stay null (readString); each action is compared with the first
// unused prior action of the same type and order, so a reordered answer does not mix them up. on_failure the backend
// fills with "continue" stays unset.
func readPostActions(ctx context.Context, prior []PostRotationActionModel, remote []mazevault.PostRotationActionWF, d *diag.Diagnostics) []PostRotationActionModel {
	used := make([]bool, len(prior))
	actions := make([]PostRotationActionModel, 0, len(remote))
	for _, a := range remote {
		var p PostRotationActionModel
		for j, q := range prior {
			if !used[j] && q.Type.ValueString() == a.Type && q.Order.ValueInt64() == int64(a.Order) {
				used[j], p = true, q
				break
			}
		}
		cfgMap, diags := types.MapValueFrom(ctx, types.StringType, unmaskedConfig(ctx, p.Config, a.Config))
		d.Append(diags...)
		order := types.Int64Value(int64(a.Order))
		if a.Order == 0 && p.Order.IsNull() {
			order = types.Int64Null()
		}
		onFailure := readDefaulted(p.OnFailure, a.OnFailure, "continue")
		if a.OnFailure == "continue" && p.OnFailure.IsNull() {
			onFailure = p.OnFailure
		}
		actions = append(actions, PostRotationActionModel{
			Type:              types.StringValue(a.Type),
			Config:            cfgMap,
			Order:             order,
			OnFailure:         onFailure,
			GatewayID:         readString(p.GatewayID, a.GatewayID),
			TargetEnvironment: readString(p.TargetEnvironment, a.TargetEnvironment),
		})
	}
	return actions
}

// maskedCredential is what the backend returns instead of a stored webhook, API notification or Spring Actuator
// credential (auth_token, basic_auth_password, secret); sent back unchanged it keeps the stored value.
const maskedCredential = "********"

// unmaskedConfig returns remote with each masked credential replaced by the prior state's value, so a refresh
// plans no change for a credential the backend no longer returns.
func unmaskedConfig(ctx context.Context, prior types.Map, remote map[string]string) map[string]string {
	priorConfig := map[string]string{}
	if !prior.IsNull() && !prior.IsUnknown() {
		_ = prior.ElementsAs(ctx, &priorConfig, false) // a string map always converts
	}
	config := make(map[string]string, len(remote))
	for key, value := range remote {
		if previous, ok := priorConfig[key]; ok && value == maskedCredential {
			value = previous
		}
		config[key] = value
	}
	return config
}

func NewRotationWorkflowResource() resource.Resource {
	return &RotationWorkflowResource{}
}

func (r *RotationWorkflowResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_rotation_workflow"
}

func (r *RotationWorkflowResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a rotation workflow for a secret.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The unique identifier of the rotation workflow.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"secret_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the secret to rotate.",
			},
			"environment": schema.StringAttribute{
				Required:    true,
				Description: "The environment this workflow applies to.",
			},
			"ttl_hours": schema.Int64Attribute{
				Required:    true,
				Description: "Rotation interval in hours. The backend stores whole days, so it must be a positive multiple of 24.",
				Validators:  []validator.Int64{WholeDaysInHours()},
			},
			"rotation_strategy": schema.StringAttribute{
				Optional:    true,
				Description: "Strategy for rotation (e.g., atomic, blue_green).",
			},
			"target_environment": schema.StringAttribute{
				Optional:    true,
				Description: "Override the target environment for secret write-back. Defaults to the workflow's own environment.",
			},
			"resource_kind": schema.StringAttribute{
				Optional:    true,
				Description: "Kind of rotation resource: 'secret', 'certificate', 'entra', 'keytab', 'system_key'. Defaults to 'secret'.",
			},
			"linked_integrations": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "List of integration IDs to include in rotation.",
			},
		},
		Blocks: map[string]schema.Block{
			"post_rotation_actions": schema.ListNestedBlock{
				Description: "List of actions to perform after rotation.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Required:    true,
							Description: "Type of action. Supported values: spring_actuator_refresh, webhook, agent_command, shell_script (runs only on a gateway: set gateway_id), azure_keyvault, kubernetes_secret, iis_recycle.",
						},
						"config": schema.MapAttribute{
							Optional:    true,
							ElementType: types.StringType,
							Description: "Configuration for the action.",
						},
						"order": schema.Int64Attribute{
							Optional:    true,
							Description: "Execution order.",
						},
						"on_failure": schema.StringAttribute{
							Optional:    true,
							Description: postActionOnFailureDescription,
							Validators:  []validator.String{OneOfString(postActionOnFailureValues...)},
						},
						"gateway_id": schema.StringAttribute{
							Optional:    true,
							Description: "Pin this action to a specific gateway ID instead of using environment-based routing. Takes precedence over target_environment.",
						},
						"target_environment": schema.StringAttribute{
							Optional:    true,
							Description: "Override the environment context used when resolving which gateway executes this action.",
						},
					},
				},
			},
		},
	}
}

func (r *RotationWorkflowResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *RotationWorkflowResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data RotationWorkflowResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var linkedIntegrations []string
	resp.Diagnostics.Append(data.LinkedIntegrations.ElementsAs(ctx, &linkedIntegrations, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := &mazevault.CreateRotationWorkflowRequest{
		SecretID:             data.SecretID.ValueString(),
		Enabled:              true,
		RotationIntervalDays: int(data.TTLHours.ValueInt64() / 24),
		Environment:          data.Environment.ValueString(),
		RotationStrategy:     data.RotationStrategy.ValueString(),
		TargetEnvironment:    data.TargetEnvironment.ValueString(),
		ResourceKind:         data.ResourceKind.ValueString(),
		LinkedIntegrations:   linkedIntegrations,
	}

	for _, action := range data.PostRotationActions {
		cfg := make(map[string]string)
		resp.Diagnostics.Append(action.Config.ElementsAs(ctx, &cfg, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		createReq.PostRotationActions = append(createReq.PostRotationActions, mazevault.PostRotationActionWF{
			Type:              action.Type.ValueString(),
			Config:            cfg,
			Order:             int(action.Order.ValueInt64()),
			OnFailure:         action.OnFailure.ValueString(),
			GatewayID:         action.GatewayID.ValueString(),
			TargetEnvironment: action.TargetEnvironment.ValueString(),
		})
	}

	wf, err := r.client.CreateRotationWorkflow(createReq)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create rotation workflow: %s", err))
		return
	}

	data.ID = types.StringValue(wf.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *RotationWorkflowResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data RotationWorkflowResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	wf, err := r.client.GetRotationWorkflow(data.ID.ValueString())
	if err != nil {
		if mazevault.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read rotation workflow %s: %s", data.ID.ValueString(), err))
		return
	}
	if wf == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	data.SecretID = types.StringValue(wf.SecretID)
	// The backend returns the environment as the rotation resource's scope and the interval in whole days.
	if wf.Resource.EnvironmentScope != "" {
		data.Environment = types.StringValue(wf.Resource.EnvironmentScope)
	}
	if wf.RotationIntervalDays > 0 {
		data.TTLHours = types.Int64Value(int64(wf.RotationIntervalDays) * 24)
	}
	// rotation_strategy, target_environment and resource_kind are not stored by the backend (F-TF-091): the state
	// keeps what was configured.

	linkedList, diags := types.ListValueFrom(ctx, types.StringType, wf.LinkedIntegrations)
	resp.Diagnostics.Append(diags...)
	if !resp.Diagnostics.HasError() {
		data.LinkedIntegrations = linkedList
	}

	data.PostRotationActions = readPostActions(ctx, data.PostRotationActions, wf.PostRotationActions, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *RotationWorkflowResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data RotationWorkflowResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var linkedIntegrations []string
	resp.Diagnostics.Append(data.LinkedIntegrations.ElementsAs(ctx, &linkedIntegrations, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateReq := &mazevault.CreateRotationWorkflowRequest{
		SecretID:             data.SecretID.ValueString(),
		Enabled:              true,
		RotationIntervalDays: int(data.TTLHours.ValueInt64() / 24),
		Environment:          data.Environment.ValueString(),
		RotationStrategy:     data.RotationStrategy.ValueString(),
		TargetEnvironment:    data.TargetEnvironment.ValueString(),
		ResourceKind:         data.ResourceKind.ValueString(),
		LinkedIntegrations:   linkedIntegrations,
	}

	// No post_rotation_actions block clears the stored actions: an empty slice goes out as [], nil would keep them (#120522).
	updateReq.PostRotationActions = make([]mazevault.PostRotationActionWF, 0, len(data.PostRotationActions))
	for _, action := range data.PostRotationActions {
		cfg := make(map[string]string)
		resp.Diagnostics.Append(action.Config.ElementsAs(ctx, &cfg, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		updateReq.PostRotationActions = append(updateReq.PostRotationActions, mazevault.PostRotationActionWF{
			Type:              action.Type.ValueString(),
			Config:            cfg,
			Order:             int(action.Order.ValueInt64()),
			OnFailure:         action.OnFailure.ValueString(),
			GatewayID:         action.GatewayID.ValueString(),
			TargetEnvironment: action.TargetEnvironment.ValueString(),
		})
	}

	wf, err := r.client.UpdateRotationWorkflow(data.ID.ValueString(), updateReq)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update rotation workflow %s: %s", data.ID.ValueString(), err))
		return
	}

	data.SecretID = types.StringValue(wf.SecretID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *RotationWorkflowResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data RotationWorkflowResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := ignoreNotFound(r.client.DeleteRotationWorkflow(data.ID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete rotation workflow %s: %s", data.ID.ValueString(), err))
	}
}

// ImportState implements resource.ResourceWithImportState.
func (r *RotationWorkflowResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
