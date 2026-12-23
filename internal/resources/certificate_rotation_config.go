package resources

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &CertificateRotationConfigResource{}
var _ resource.ResourceWithImportState = &CertificateRotationConfigResource{}
var _ resource.ResourceWithValidateConfig = &CertificateRotationConfigResource{}
var _ resource.ResourceWithModifyPlan = &CertificateRotationConfigResource{}

// certificateHookActionTypes and certificateDeliveryActionTypes are the backend's lists (postrotation.CertificateHookActionTypes
// and CertificateDeliveryActionTypes): a certificate renewal runs only hooks after its deployment targets, and they
// receive the certificate id only. A delivery step type needs material and belongs to mazevault_certificate_rotation_target.
var (
	certificateHookActionTypes     = []string{"webhook", "api_notification", "spring_actuator", "spring_actuator_refresh", "agent_command", "iis_recycle", "shell_script"}
	certificateDeliveryActionTypes = []string{"azure_keyvault", "kubernetes_secret", "certificate_to_keyvault", "fetch_keyvault_secret",
		"aws_secrets_manager", "gcp_secret_manager", "oci_vault",
		"agent_secret_sync", "agent_file_sync", "agent_keystore_sync", "oracle_wallet_deploy", "weblogic_deploy"}
)

// ValidateConfig refuses the action types the backend refuses (ValidateCertificatePostRotationActions), with its wording.
func (r *CertificateRotationConfigResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data CertRotationConfigModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	for i, action := range data.PostRotationActions {
		if action.Type.IsNull() || action.Type.IsUnknown() {
			continue
		}
		at := path.Root("post_rotation_actions").AtListIndex(i).AtName("type")
		switch actionType := strings.TrimSpace(action.Type.ValueString()); {
		case slices.Contains(certificateDeliveryActionTypes, actionType):
			resp.Diagnostics.AddAttributeError(at, "Delivery action on a certificate rotation config",
				fmt.Sprintf("%q delivers certificate material and cannot run as a post-rotation action (it receives only the certificate id); "+
					"deliver the renewed certificate with a mazevault_certificate_rotation_target instead.", actionType))
		case !slices.Contains(certificateHookActionTypes, actionType):
			resp.Diagnostics.AddAttributeError(at, "Unknown certificate post-rotation action type",
				fmt.Sprintf("%q is not a certificate post-rotation action type; use one of %s.", actionType, strings.Join(certificateHookActionTypes, ", ")))
		}
	}
}

// ModifyPlan: a certificate_id of the same renewal lineage addresses the same configuration (it moves with the
// renewals) and changes in place; another certificate replaces the resource.
func (r *CertificateRotationConfigResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	lineageReplace(ctx, req, resp, "certificate_id", func(prior, planned string) (bool, error) {
		if r.client == nil {
			return false, nil
		}
		return sameCertificateLineage(r.client, prior, planned)
	})
}

// NewCertificateRotationConfigResource returns a new mazevault_certificate_rotation_config resource.
func NewCertificateRotationConfigResource() resource.Resource {
	return &CertificateRotationConfigResource{}
}

// CertificateRotationConfigResource manages certificate rotation settings via
// GET/PUT /api/v1/certificates/:id/rotation/config. A renewal moves the record (same id) to the successor
// certificate; every operation addresses the current certificate of certificate_id's renewal lineage.
//
// Because the backend has no hard-delete endpoint for certificate rotation configs,
// destroying this resource disables rotation (sets enabled = false) and removes the
// resource from Terraform state.  The rotation config record itself persists in the
// backend and can be re-imported with terraform import.
type CertificateRotationConfigResource struct {
	client *mazevault.Client
}

// CertRotationConfigModel is the Terraform state model for mazevault_certificate_rotation_config.
type CertRotationConfigModel struct {
	ID                  types.String              `tfsdk:"id"`
	CertificateID       types.String              `tfsdk:"certificate_id"`
	Enabled             types.Bool                `tfsdk:"enabled"`
	Schedule            types.String              `tfsdk:"schedule"`
	RenewalLeadDays     types.Int64               `tfsdk:"renewal_lead_days"`
	MaxRetryAttempts    types.Int64               `tfsdk:"max_retry_attempts"`
	RetryDelaySeconds   types.Int64               `tfsdk:"retry_delay_seconds"`
	TimeoutMinutes      types.Int64               `tfsdk:"timeout_minutes"`
	NotificationEmails  types.List                `tfsdk:"notification_emails"`
	PostRotationActions []PostRotationActionModel `tfsdk:"post_rotation_actions"`
	// Computed.
	ConfigInitialized types.Bool   `tfsdk:"config_initialized"`
	LastRotatedAt     types.String `tfsdk:"last_rotated_at"`
	NextRotationAt    types.String `tfsdk:"next_rotation_at"`
}

func (r *CertificateRotationConfigResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificate_rotation_config"
}

func (r *CertificateRotationConfigResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages the rotation (renewal) configuration for a certificate.\n\n" +
			"This resource controls when and how a certificate is automatically renewed: " +
			"lead time before expiry, retry behaviour, post-renewal notifications and actions.\n\n" +
			"> **No hard-delete:** Destroying this resource disables automatic rotation and " +
			"removes it from Terraform state.  The backend record is not deleted.\n\n" +
			"An automatic renewal moves the configuration (same `id`) to the successor certificate; a refresh follows it " +
			"and stores the successor in `certificate_id`, so the plan stays empty while `certificate_id` references " +
			"`mazevault_certificate.<name>.id`, and destroy disables the configuration on the current certificate.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The unique identifier of the rotation config record.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"certificate_id": schema.StringAttribute{
				Required: true,
				Description: "The ID of the certificate whose renewal is being configured. A refresh stores the current certificate " +
					"of its renewal lineage. Changing it to a certificate of another lineage forces resource replacement.",
			},
			"enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether automatic renewal is enabled.  Defaults to `true`.",
			},
			"schedule": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Cron expression for scheduled renewal (e.g. `\"0 3 * * *\"` for daily at 03:00 UTC). When set, takes precedence over `renewal_lead_days`-based scheduling.",
			},
			"renewal_lead_days": schema.Int64Attribute{
				Optional:           true,
				Computed:           true,
				Default:            int64default.StaticInt64(30),
				Description:        "Deprecated: stored, but the renewal scheduler does not read it. Set the lead days with `mazevault_renewal_policy.lead_days`, on the certificate or on the CA account. Defaults to 30.",
				DeprecationMessage: "The renewal scheduler does not read renewal_lead_days of the rotation config; set the lead days with mazevault_renewal_policy (lead_days), on the certificate or on the CA account. The attribute will be removed.",
			},
			"max_retry_attempts": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(3),
				Description: "Maximum number of retry attempts on failure.  Defaults to 3.",
			},
			"retry_delay_seconds": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(60),
				Description: "Delay in seconds between retry attempts.  Defaults to 60.",
			},
			"timeout_minutes": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(10),
				Validators:  []validator.Int64{Int64Between(1, 60)},
				Description: "Maximum time in minutes one attempt of the renewal workflow may run on a gateway before it is considered timed out, 1 to 60.  Defaults to 10.",
			},
			"notification_emails": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "E-mail addresses to notify after a renewal event.",
			},
			// Computed status fields.
			"config_initialized": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the rotation config has been fully initialised by the backend.",
			},
			"last_rotated_at": schema.StringAttribute{
				Computed:    true,
				Description: "RFC 3339 timestamp of the last successful renewal.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"next_rotation_at": schema.StringAttribute{
				Computed:    true,
				Description: "RFC 3339 timestamp of the next scheduled renewal.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
		Blocks: map[string]schema.Block{
			"post_rotation_actions": schema.ListNestedBlock{
				Description: "Ordered list of actions to execute after a successful renewal.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Required:    true,
							Description: "Action type: `webhook`, `api_notification`, `spring_actuator_refresh` (or `spring_actuator`), `agent_command`, `iis_recycle`, `shell_script`; any other type is refused at plan time and by the backend. These are hooks run after the deployment targets with the certificate id only; the delivery step types (`azure_keyvault`, `kubernetes_secret`, `certificate_to_keyvault`, `fetch_keyvault_secret`, the cloud vaults, `agent_*_sync`, `oracle_wallet_deploy`, `weblogic_deploy`) deliver certificate material and cannot run here — deliver the renewed certificate with `mazevault_certificate_rotation_target`. `agent_command` / `iis_recycle` need `config.agent_id`; `shell_script` needs `gateway_id` (scripts run only on a gateway). Host actions run on the gateway serving the certificate's environment.",
						},
						"config": schema.MapAttribute{
							Optional:    true,
							Computed:    true,
							ElementType: types.StringType,
							Description: "String key/value configuration map for the action.",
						},
						"order": schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Description: "Execution order (lower numbers run first).",
						},
						"on_failure": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Description: postActionOnFailureDescription,
							Validators:  []validator.String{OneOfString(postActionOnFailureValues...)},
						},
						"gateway_id": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Description: "Run this action on a specific gateway instead of the one serving the certificate's environment. Required for shell_script. Must be a registered remote gateway that serves the certificate's environment (or target_environment).",
						},
						"target_environment": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Description: "Override the environment context used when resolving which gateway executes this action.",
						},
					},
				},
			},
		},
	}
}

func (r *CertificateRotationConfigResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *CertificateRotationConfigResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data CertRotationConfigModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateReq := buildCertRotationRequest(ctx, &data, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	cfg, err := r.putOnCurrentCertificate(data.CertificateID.ValueString(), updateReq)
	if err != nil {
		resp.Diagnostics.AddError("Client Error",
			fmt.Sprintf("Unable to create certificate rotation config for %s: %s", data.CertificateID.ValueString(), err))
		return
	}

	planned := data.CertificateID
	populateCertRotationState(ctx, &data, cfg, &resp.Diagnostics)
	data.CertificateID = planned // the configured value; a refresh stores the current certificate
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// putOnCurrentCertificate writes the configuration of the current certificate of certificateID's renewal lineage.
func (r *CertificateRotationConfigResource) putOnCurrentCertificate(certificateID string, req *mazevault.UpdateCertRotationConfigRequest) (*mazevault.CertificateRotationConfigDetail, error) {
	var cfg *mazevault.CertificateRotationConfigDetail
	_, err := r.client.WithCurrentCertificate(certificateID, func(current string) error {
		var putErr error
		cfg, putErr = r.client.UpdateCertificateRotationConfig(current, req)
		return putErr
	})
	return cfg, err
}

func (r *CertificateRotationConfigResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data CertRotationConfigModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A renewal moved the configuration to the successor: read it on the current certificate of the lineage.
	current, err := currentCertificateID(r.client, data.CertificateID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error",
			fmt.Sprintf("Unable to resolve the current certificate of %s: %s", data.CertificateID.ValueString(), err))
		return
	}
	cfg, err := r.client.GetCertificateRotationConfig(current)
	if err != nil {
		if mazevault.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error",
			fmt.Sprintf("Unable to read certificate rotation config for %s: %s", data.CertificateID.ValueString(), err))
		return
	}
	if cfg == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	populateCertRotationState(ctx, &data, cfg, &resp.Diagnostics)
	if cfg.CertificateID == "" {
		data.CertificateID = types.StringValue(current)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *CertificateRotationConfigResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data CertRotationConfigModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateReq2 := buildCertRotationRequest(ctx, &data, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	cfg2, err := r.putOnCurrentCertificate(data.CertificateID.ValueString(), updateReq2)
	if err != nil {
		resp.Diagnostics.AddError("Client Error",
			fmt.Sprintf("Unable to update certificate rotation config for %s: %s", data.CertificateID.ValueString(), err))
		return
	}

	planned := data.CertificateID
	populateCertRotationState(ctx, &data, cfg2, &resp.Diagnostics)
	data.CertificateID = planned
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Delete disables automatic rotation on the current certificate of the lineage (no hard-delete endpoint exists on
// the backend).
func (r *CertificateRotationConfigResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data CertRotationConfigModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	disabled := false
	disableReq := &mazevault.UpdateCertRotationConfigRequest{Enabled: &disabled}
	if _, err := r.putOnCurrentCertificate(data.CertificateID.ValueString(), disableReq); err != nil {
		switch {
		case mazevault.IsNotFoundError(err):
			// already gone
			return
		case mazevault.ErrorCode(err) == mazevault.ErrCodeCertificateSuperseded:
			// Superseded without a successor the backend names: the configuration went with the renewal, and the
			// superseded record accepts no rotation changes, so there is nothing left to disable on it.
			resp.Diagnostics.AddWarning("Rotation config follows the renewed certificate",
				fmt.Sprintf("Certificate %s was superseded by an automatic renewal and the backend does not name its successor; its "+
					"rotation configuration stays active on the successor. Import the successor to keep managing it.", data.CertificateID.ValueString()))
			return
		}
		resp.Diagnostics.AddError("Client Error",
			fmt.Sprintf("Unable to disable certificate rotation config for %s: %s", data.CertificateID.ValueString(), err))
	}
}

// ─── helpers ─────────────────────────────────────────────────────────────────

// buildCertRotationRequest converts the Terraform model to the SDK request struct.
func buildCertRotationRequest(ctx context.Context, data *CertRotationConfigModel, d *diag.Diagnostics) *mazevault.UpdateCertRotationConfigRequest {
	enabled := data.Enabled.ValueBool()
	renewalLeadDays := int(data.RenewalLeadDays.ValueInt64())
	maxRetry := int(data.MaxRetryAttempts.ValueInt64())
	retryDelay := int(data.RetryDelaySeconds.ValueInt64())
	timeout := int(data.TimeoutMinutes.ValueInt64())

	req := &mazevault.UpdateCertRotationConfigRequest{
		Enabled:           &enabled,
		Schedule:          data.Schedule.ValueString(),
		RenewalLeadDays:   &renewalLeadDays,
		MaxRetryAttempts:  &maxRetry,
		RetryDelaySeconds: &retryDelay,
		TimeoutMinutes:    &timeout,
	}

	// notification_emails is Optional+Computed: null or unknown keeps the backend's list (nil goes out as null), an
	// explicit [] clears it (ElementsAs gives an empty, non-nil slice). No post_rotation_actions block clears the
	// actions (#120522).
	var emails []string
	if !data.NotificationEmails.IsNull() && !data.NotificationEmails.IsUnknown() {
		d.Append(data.NotificationEmails.ElementsAs(ctx, &emails, false)...)
	}
	req.NotificationEmails = emails

	req.PostRotationActions = make([]mazevault.PostRotationActionWF, 0, len(data.PostRotationActions))
	for _, a := range data.PostRotationActions {
		cfg := make(map[string]string)
		if !a.Config.IsNull() && !a.Config.IsUnknown() {
			d.Append(a.Config.ElementsAs(ctx, &cfg, false)...)
		}
		req.PostRotationActions = append(req.PostRotationActions, mazevault.PostRotationActionWF{
			Type:              a.Type.ValueString(),
			Config:            cfg,
			Order:             int(a.Order.ValueInt64()),
			OnFailure:         a.OnFailure.ValueString(),
			GatewayID:         a.GatewayID.ValueString(),
			TargetEnvironment: a.TargetEnvironment.ValueString(),
		})
	}

	return req
}

// populateCertRotationState reads the API response back into the TF state model.
func populateCertRotationState(ctx context.Context, data *CertRotationConfigModel, cfg *mazevault.CertificateRotationConfigDetail, d *diag.Diagnostics) {
	data.ID = types.StringValue(cfg.ID)
	data.CertificateID = types.StringValue(cfg.CertificateID)
	data.ConfigInitialized = types.BoolValue(cfg.ConfigInitialized)
	data.Enabled = types.BoolValue(cfg.Enabled)
	data.Schedule = types.StringValue(cfg.Schedule)
	data.RenewalLeadDays = types.Int64Value(int64(cfg.RenewalLeadDays))
	data.MaxRetryAttempts = types.Int64Value(int64(cfg.MaxRetryAttempts))
	data.RetryDelaySeconds = types.Int64Value(int64(cfg.RetryDelaySeconds))
	data.TimeoutMinutes = types.Int64Value(int64(cfg.TimeoutMinutes))

	emails, diags := types.ListValueFrom(ctx, types.StringType, cfg.NotificationEmails)
	d.Append(diags...)
	if !d.HasError() {
		data.NotificationEmails = emails
	}

	data.PostRotationActions = readPostActions(ctx, data.PostRotationActions, cfg.PostRotationActions, d)
	if d.HasError() {
		return
	}

	if cfg.LastRotatedAt != nil {
		data.LastRotatedAt = types.StringValue(cfg.LastRotatedAt.Format("2006-01-02T15:04:05Z07:00"))
	} else {
		data.LastRotatedAt = types.StringNull()
	}
	if cfg.NextRotationAt != nil {
		data.NextRotationAt = types.StringValue(cfg.NextRotationAt.Format("2006-01-02T15:04:05Z07:00"))
	} else if cfg.Resource != nil && cfg.Resource.NextDueAt != nil {
		data.NextRotationAt = types.StringValue(cfg.Resource.NextDueAt.Format("2006-01-02T15:04:05Z07:00"))
	} else {
		data.NextRotationAt = types.StringNull()
	}
}

// ImportState implements resource.ResourceWithImportState.
// Import by the certificate UUID: terraform import mazevault_certificate_rotation_config.x <certificate-uuid>
func (r *CertificateRotationConfigResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("certificate_id"), req, resp)
}
