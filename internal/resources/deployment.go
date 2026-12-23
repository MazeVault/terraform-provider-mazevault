package resources

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &DeploymentResource{}
var _ resource.ResourceWithImportState = &DeploymentResource{}
var _ resource.ResourceWithModifyPlan = &DeploymentResource{}

func NewDeploymentResource() resource.Resource { return &DeploymentResource{} }

type DeploymentResource struct{ client *mazevault.Client }

type DeploymentModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Name           types.String `tfsdk:"name"`
	OSType         types.String `tfsdk:"os_type"`
	AgentMode      types.String `tfsdk:"agent_mode"`
	DeploymentType types.String `tfsdk:"deployment_type"`
	GatewayURL     types.String `tfsdk:"gateway_url"`
	AutoUpdate     types.Bool   `tfsdk:"auto_update"`
	Token          types.String `tfsdk:"token"`
	CreatedAt      types.String `tfsdk:"created_at"`
	ExpiresInDays  types.Int64  `tfsdk:"expires_in_days"`
	MaxUses        types.Int64  `tfsdk:"max_uses"`
	ExpiresAt      types.String `tfsdk:"expires_at"`
}

func (r *DeploymentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_deployment"
}

func (r *DeploymentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Creates a MazeVault agent deployment package. This generates the bootstrap token and configuration needed to register an agent in a specific project/environment.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the deployment.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the organization this deployment belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Name of the deployment (e.g. hostname or workload identifier).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"os_type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Target OS type: `linux` or `windows`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"agent_mode": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Agent operating mode: `daemon` (default) or `cron`. Removing it from the configuration keeps the current mode.",
				PlanModifiers:       append([]planmodifier.String{stringplanmodifier.UseStateForUnknown()}, replaceIfValueChanged...),
			},
			"deployment_type": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Deployment type: `agent` (default), `k8s`, or `docker`. Removing it from the configuration keeps the current type.",
				PlanModifiers:       append([]planmodifier.String{stringplanmodifier.UseStateForUnknown()}, replaceIfValueChanged...),
			},
			"gateway_url": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Gateway URL for tunnel-mode agents.",
				PlanModifiers:       replaceIfValueChanged,
			},
			"auto_update": schema.BoolAttribute{
				Optional: true,
				// The backend stores true when the request leaves it out; a null in state then never matched the
				// refreshed true and the next plan failed with "auto_update cannot be changed" (#120459).
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "Whether the agent should automatically update itself. Default `true`.",
			},
			"token": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "Bootstrap token used by the agent to register with the server.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "ISO-8601 timestamp when the deployment was created.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"expires_in_days": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Lifetime of the bootstrap token in days (1-3650); `0` = never expires. Unset: 30 days.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"max_uses": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "How many agents may register with the bootstrap token (1-1000000); `0` or unset = unlimited. A token without expiry and use limit is a standing credential for anyone who holds it.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown(), int64planmodifier.RequiresReplace()},
			},
			"expires_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "ISO-8601 expiry of the bootstrap token; empty when it never expires.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *DeploymentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *DeploymentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data DeploymentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	createReq := &mazevault.CreateDeploymentRequest{
		Name:           data.Name.ValueString(),
		OrganizationID: data.OrganizationID.ValueString(),
		OSType:         data.OSType.ValueString(),
		AgentMode:      data.AgentMode.ValueString(),
		DeploymentType: data.DeploymentType.ValueString(),
		GatewayURL:     data.GatewayURL.ValueString(),
		MaxUses:        int(data.MaxUses.ValueInt64()),
	}
	if !data.AutoUpdate.IsNull() && !data.AutoUpdate.IsUnknown() {
		autoUpdate := data.AutoUpdate.ValueBool()
		createReq.AutoUpdate = &autoUpdate
	}
	if !data.ExpiresInDays.IsNull() && !data.ExpiresInDays.IsUnknown() {
		days := int(data.ExpiresInDays.ValueInt64())
		createReq.ExpiresInDays = &days
	}
	created, err := r.client.CreateDeployment(createReq)
	if err != nil {
		resp.Diagnostics.AddError("Create Deployment Error", fmt.Sprintf("Unable to create deployment: %s", err))
		return
	}
	data.ID = types.StringValue(created.ID)
	data.Token = types.StringValue(created.Token)
	data.CreatedAt = types.StringValue(created.CreatedAt.Format(time.RFC3339))
	data.MaxUses = types.Int64Value(int64(created.MaxUses))
	data.ExpiresAt = expiresAtValue(created.ExpiresAt)
	data.AgentMode = applyDefaulted(data.AgentMode, created.AgentMode, "daemon")
	data.DeploymentType = applyDefaulted(data.DeploymentType, created.DeploymentType, "agent")
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *DeploymentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data DeploymentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	dep, err := r.client.GetDeployment(data.ID.ValueString(), data.OrganizationID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read Deployment Error", fmt.Sprintf("Unable to read deployment: %s", err))
		return
	}
	if dep == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	data.Name = types.StringValue(dep.Name)
	data.OSType = types.StringValue(dep.OSType)
	data.AgentMode = readDefaulted(data.AgentMode, dep.AgentMode, "daemon")
	data.DeploymentType = readDefaulted(data.DeploymentType, dep.DeploymentType, "agent")
	data.GatewayURL = readString(data.GatewayURL, dep.GatewayURL)
	data.AutoUpdate = readBool(data.AutoUpdate, dep.AutoUpdate)
	data.CreatedAt = types.StringValue(dep.CreatedAt.Format(time.RFC3339))
	data.MaxUses = types.Int64Value(int64(dep.MaxUses))
	data.ExpiresAt = expiresAtValue(dep.ExpiresAt)
	// expires_in_days is input only (the API returns expires_at): kept from state.
	// Restore the owning organization so an imported deployment can be destroyed
	// (Delete sends organization_id; an empty value would be rejected with 400).
	if dep.OrganizationID != "" {
		data.OrganizationID = types.StringValue(dep.OrganizationID)
	}
	// Token is returned only on creation; preserve from state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// ModifyPlan rejects an auto_update change at plan time: the API has no update for it, and a replacement would issue a
// new bootstrap token.
func (r *DeploymentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state DeploymentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if !resp.Diagnostics.HasError() && !plan.AutoUpdate.IsUnknown() {
		rejectAutoUpdateChange(plan, state, &resp.Diagnostics)
	}
}

// Update is reached for a change the backend sees as the same value (null vs "", auto_update null vs false) and for an
// auto_update that was unknown at plan time; it fails if that turned out to be a change.
func (r *DeploymentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state DeploymentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if rejectAutoUpdateChange(plan, state, &resp.Diagnostics); !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

func rejectAutoUpdateChange(plan, state DeploymentModel, diags *diag.Diagnostics) {
	if plan.AutoUpdate.ValueBool() != state.AutoUpdate.ValueBool() {
		diags.AddAttributeError(path.Root("auto_update"), "Deployment Cannot Be Changed",
			"auto_update cannot be changed on an existing deployment (the API has no update for it). Recreate the deployment (terraform apply -replace) to change it.")
	}
}

func (r *DeploymentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data DeploymentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Soft-deletes the deployment record and invalidates its bootstrap token.
	// Already-registered agents are unaffected. Absent records are treated as
	// already deleted.
	if err := ignoreNotFound(r.client.DeleteDeployment(data.ID.ValueString(), data.OrganizationID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Delete Deployment Error", fmt.Sprintf("Unable to delete deployment: %s", err))
	}
}

// ImportState implements resource.ResourceWithImportState.
// The backend lists deployments per organization, so the import ID names it: "<organization_id>/<deployment_id>".
func (r *DeploymentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := splitImportID(req.ID)
	if parts == nil {
		resp.Diagnostics.AddError("Import Error", "Import ID must be in the format \"<organization_id>/<deployment_id>\"")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

// expiresAtValue is the bootstrap token's expiry, or "" when it never expires.
func expiresAtValue(t *time.Time) types.String {
	if t == nil {
		return types.StringValue("")
	}
	return types.StringValue(t.UTC().Format(time.RFC3339))
}
