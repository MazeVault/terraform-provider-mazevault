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
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &ApprovalPolicyResource{}
var _ resource.ResourceWithImportState = &ApprovalPolicyResource{}

func NewApprovalPolicyResource() resource.Resource { return &ApprovalPolicyResource{} }

type ApprovalPolicyResource struct{ client *mazevault.Client }

type ApprovalPolicyModel struct {
	ID                types.String `tfsdk:"id"`
	ProjectID         types.String `tfsdk:"project_id"`
	Name              types.String `tfsdk:"name"`
	TriggerType       types.String `tfsdk:"trigger_type"`
	Environments      types.List   `tfsdk:"environments"`
	RequiredApprovals types.Int64  `tfsdk:"required_approvals"`
	ApproversGroupID  types.String `tfsdk:"approvers_group_id"`
}

var _ resource.ResourceWithValidateConfig = &ApprovalPolicyResource{}

// approvalPolicyTriggerTypes are the trigger types the backend's rotation publish gate evaluates
// (rotation_publish_gate_service: ApprovalTriggers per resource kind).
var approvalPolicyTriggerTypes = []string{"secret_rotation", "certificate_rotation", "entra_rotation",
	"certificate_deployment", "rotation_publish", "rotation"}

func (r *ApprovalPolicyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data ApprovalPolicyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || data.TriggerType.IsUnknown() {
		return
	}
	if data.TriggerType.IsNull() || data.TriggerType.ValueString() == "" {
		// The gate matches policies by trigger_type only: a policy without one is stored and never applied.
		resp.Diagnostics.AddAttributeWarning(path.Root("trigger_type"), "Approval policy without trigger_type is never applied",
			fmt.Sprintf("The rotation publish gate looks policies up by trigger_type; a new policy without one (or an existing one set to \"\") is stored but gates nothing, an existing policy with trigger_type omitted keeps the trigger it has. Set one of %s.",
				strings.Join(approvalPolicyTriggerTypes, ", ")))
		return
	}
	for _, known := range approvalPolicyTriggerTypes {
		if data.TriggerType.ValueString() == known {
			return
		}
	}
	resp.Diagnostics.AddAttributeError(path.Root("trigger_type"), "Invalid trigger_type",
		fmt.Sprintf("%q is not a trigger the rotation publish gate evaluates; use one of %s", data.TriggerType.ValueString(), strings.Join(approvalPolicyTriggerTypes, ", ")))
}

func (r *ApprovalPolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_approval_policy"
}

func (r *ApprovalPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an approval policy for secret-rotation or certificate-issuance workflows within a project.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the approval policy.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the project that owns this policy.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Policy name.",
			},
			"environments": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Deprecated: the backend has no environments on an approval policy; the value is neither sent nor read back.",
				DeprecationMessage:  "The MazeVault backend has no environments on an approval policy; this attribute is ignored and will be removed.",
			},
			"trigger_type": schema.StringAttribute{
				Optional: true,
				Computed: true,
				// Omitted keeps what the backend has: a trigger set in the UI (or before an import) is never cleared by
				// accident, which would switch the gate off for that workflow. `""` clears it explicitly.
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				MarkdownDescription: "Workflow the policy gates. The rotation publish gate looks for `secret_rotation`, `certificate_rotation`, " +
					"`entra_rotation`, `certificate_deployment`, `rotation_publish` or the generic `rotation`; a policy " +
					"without a trigger type is stored but never applied (the plan warns). Omitted: a new policy gets none, an " +
					"existing one keeps the trigger it has (e.g. set in the UI); `\"\"` clears it.",
			},
			"required_approvals": schema.Int64Attribute{
				Required: true,
				// The backend refuses 0 on create and update (#120459); fail at plan time instead of apply time.
				Validators:          []validator.Int64{AtLeast(1)},
				MarkdownDescription: "Minimum number of approvals required before the request is executed (backend `required_approvers`). At least 1.",
			},
			"approvers_group_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Deprecated: the backend has no approvers group; the value is neither sent nor read back.",
				DeprecationMessage:  "The MazeVault backend has no approvers group on an approval policy; this attribute is ignored and will be removed.",
			},
		},
	}
}

func (r *ApprovalPolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ApprovalPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ApprovalPolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var environments []string
	resp.Diagnostics.Append(data.Environments.ElementsAs(ctx, &environments, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	requiredApprovals := int(data.RequiredApprovals.ValueInt64())
	created, err := r.client.CreateApprovalPolicy(data.ProjectID.ValueString(), &mazevault.CreateApprovalPolicyRequest{
		Name:              data.Name.ValueString(),
		TriggerType:       data.TriggerType.ValueString(),
		Environments:      environments,
		RequiredApprovals: &requiredApprovals,
		ApproversGroupID:  data.ApproversGroupID.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Create Approval Policy Error", fmt.Sprintf("Unable to create approval policy: %s", err))
		return
	}
	data.ID = types.StringValue(created.ID)
	// an omitted trigger_type is unknown in the plan: store what the backend created
	applyApprovalPolicy(&data, created)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ApprovalPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ApprovalPolicyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	policy, err := r.client.GetApprovalPolicy(data.ProjectID.ValueString(), data.ID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read Approval Policy Error", fmt.Sprintf("Unable to read approval policy: %s", err))
		return
	}
	if policy == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	applyApprovalPolicy(&data, policy)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ApprovalPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state ApprovalPolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var environments []string
	resp.Diagnostics.Append(plan.Environments.ElementsAs(ctx, &environments, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// trigger_type is always sent (also ""): the backend changes only the keys it receives. An omitted one is the state's
	// value (UseStateForUnknown), so it is sent back unchanged.
	requiredApprovals := int(plan.RequiredApprovals.ValueInt64())
	updated, err := r.client.UpdateApprovalPolicy(state.ID.ValueString(), &mazevault.CreateApprovalPolicyRequest{
		Name:              plan.Name.ValueString(),
		TriggerType:       plan.TriggerType.ValueString(),
		Environments:      environments,
		RequiredApprovals: &requiredApprovals,
		ApproversGroupID:  plan.ApproversGroupID.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Update Approval Policy Error", fmt.Sprintf("Unable to update approval policy: %s", err))
		return
	}
	plan.ID = state.ID
	// What the backend answered, not the plan: a change it did not apply is reported now, not planned again forever.
	applyApprovalPolicy(&plan, updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// applyApprovalPolicy reads the backend's fields into the model; environments and approvers_group_id have no backend
// counterpart and keep what the model holds.
func applyApprovalPolicy(data *ApprovalPolicyModel, p *mazevault.ApprovalPolicy) {
	data.Name = types.StringValue(p.Name)
	data.TriggerType = types.StringValue(p.TriggerType)
	data.RequiredApprovals = types.Int64Value(int64(p.RequiredApprovals))
}

func (r *ApprovalPolicyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ApprovalPolicyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteApprovalPolicy(data.ID.ValueString()); err != nil && !mazevault.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Delete Approval Policy Error", fmt.Sprintf("Unable to delete approval policy: %s", err))
	}
}

// ImportState implements resource.ResourceWithImportState.
// Import ID format: "<project_id>/<resource_id>"
func (r *ApprovalPolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := splitImportID(req.ID)
	if parts == nil {
		resp.Diagnostics.AddError("Import Error",
			"Import ID must be in the format \"<project_id>/<resource_id>\"")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}
