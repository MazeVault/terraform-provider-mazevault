package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &CertificateRotationTargetResource{}
var _ resource.ResourceWithImportState = &CertificateRotationTargetResource{}
var _ resource.ResourceWithValidateConfig = &CertificateRotationTargetResource{}
var _ resource.ResourceWithModifyPlan = &CertificateRotationTargetResource{}

func NewCertificateRotationTargetResource() resource.Resource {
	return &CertificateRotationTargetResource{}
}

// CertificateRotationTargetResource manages a deployment target of a certificate: where the renewed
// certificate (and, by content_mode, its chain and private key) is delivered after every renewal and on a
// manual sync — a Key Vault or another MazeVault project (secret_manager), a Kubernetes Secret, a keystore or
// PEM files on an agent host, an Oracle wallet or a WebLogic server. It is the certificate counterpart of
// mazevault_secret_rotation_target and the only delivery mechanism the renewal runs: post_rotation_actions of
// mazevault_certificate_rotation_config are notifications, not deliveries.
//
// Terraform example (renewed certificate into the project's Key Vault integration):
//
//	resource "mazevault_certificate_rotation_target" "kv" {
//	  certificate_id = mazevault_certificate.web.id
//	  target_type    = "secret_manager"
//	  integration_id = mazevault_integration.kv.id
//	  content_mode   = "full_chain_with_key"
//	  target_config_json = jsonencode({
//	    secret_manager = { target_secret_name = "web-tls" }
//	  })
//	}
type CertificateRotationTargetResource struct {
	client *mazevault.Client
}

// CertificateRotationTargetModel is the Terraform state model of a certificate deployment target.
type CertificateRotationTargetModel struct {
	ID                    types.String `tfsdk:"id"`
	CertificateID         types.String `tfsdk:"certificate_id"`
	TargetType            types.String `tfsdk:"target_type"`
	IntegrationID         types.String `tfsdk:"integration_id"`
	AgentID               types.String `tfsdk:"agent_id"`
	DatabaseIntegrationID types.String `tfsdk:"database_integration_id"`
	ContentMode           types.String `tfsdk:"content_mode"`
	TargetConfigJSON      types.String `tfsdk:"target_config_json"`
	FormatMode            types.String `tfsdk:"format_mode"`
	ConflictStrategy      types.String `tfsdk:"conflict_strategy"`
	Enabled               types.Bool   `tfsdk:"enabled"`
	SyncOnRenewal         types.Bool   `tfsdk:"sync_on_renewal"`
	Priority              types.Int64  `tfsdk:"priority"`
	RotationResourceID    types.String `tfsdk:"rotation_resource_id"`
	LastSyncStatus        types.String `tfsdk:"last_sync_status"`
	LastSyncAt            types.String `tfsdk:"last_sync_at"`
	LastSyncError         types.String `tfsdk:"last_sync_error"`
}

// certificateTargetTypes are the target types the backend accepts (ValidateDeploymentTarget); load_balancer exists in
// the model but is refused with the working alternative.
var certificateTargetTypes = []string{"secret_manager", "kubernetes_secret", "agent_keystore", "agent_file", "database", "weblogic", "web_server"}

var certificateContentModes = []string{"public_only", "public_chain", "full_chain_with_key", "key_only", "custom"}

func (r *CertificateRotationTargetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificate_rotation_target"
}

func (r *CertificateRotationTargetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a deployment target of a certificate: where the renewed certificate (and, by `content_mode`, its chain " +
			"and private key) is delivered after every renewal and on a manual sync — a Key Vault integration or another MazeVault " +
			"project (`secret_manager`), a Kubernetes Secret, a keystore or PEM files on an agent host, an Oracle wallet or a WebLogic " +
			"server. This is the delivery mechanism the renewal runs; the `post_rotation_actions` of " +
			"`mazevault_certificate_rotation_config` are notifications (webhook, Spring actuator, agent command, IIS recycle) and " +
			"cannot carry certificate material. A `secret_manager` target with `integration_id` must reference an integration of the " +
			"certificate's own project; without `integration_id` it writes a secret into the MazeVault project named by " +
			"`target_config_json.secret_manager.target_project_id` (same organization, caller needs `secret:write` there). " +
			"An automatic renewal moves the target (same `id`) to the successor certificate; a refresh follows it and stores " +
			"the successor in `certificate_id`, so the plan stays empty while `certificate_id` references `mazevault_certificate.<name>.id`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "UUID of the deployment target.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"certificate_id": schema.StringAttribute{
				Required: true,
				Description: "UUID of the certificate this target belongs to. A refresh stores the current certificate of the " +
					"renewal lineage the target moved to. Changing it to a certificate of another lineage forces replacement; " +
					"an id of the same lineage (e.g. a predecessor) is an in-place change.",
			},
			"target_type": schema.StringAttribute{
				Required: true,
				Description: "Delivery mechanism: `secret_manager`, `kubernetes_secret`, `agent_keystore`, `agent_file`, `database` " +
					"(Oracle wallet), `weblogic` or `web_server` (IIS binding switch). The backend cannot change it in place, so a change forces replacement.",
				Validators:    []validator.String{OneOfString(certificateTargetTypes...)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"integration_id": schema.StringAttribute{
				Optional: true,
				Description: "UUID of the `secret_manager` integration (Azure Key Vault) that receives the certificate. It must belong to " +
					"the certificate's project. Changing it forces replacement.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"agent_id": schema.StringAttribute{
				Optional: true,
				Description: "UUID of the agent on the destination host; required by `agent_keystore`, `agent_file`, `database`, " +
					"`weblogic` and `web_server`. Changing it forces replacement.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"database_integration_id": schema.StringAttribute{
				Optional:      true,
				Description:   "UUID of the database integration of a `database` (Oracle wallet) target. Changing it forces replacement.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"content_mode": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString("full_chain_with_key"),
				Description: "What is delivered: `full_chain_with_key` (default), `public_chain`, `public_only`, `key_only` or `custom`. " +
					"A certificate whose private key MazeVault does not hold (custody `none`, e.g. issued from an uploaded CSR) can only " +
					"use the public modes.",
				Validators: []validator.String{OneOfString(certificateContentModes...)},
			},
			"target_config_json": schema.StringAttribute{
				Required: true,
				Description: "Type-specific configuration as a JSON object (use `jsonencode()`), keyed by section: `secret_manager` " +
					"(`target_secret_name`, `target_project_id`, `target_environment`, `sync_private_key`, ...), `kubernetes` (`namespace`, " +
					"`secret_name`, `secret_type`, `cert_key`, `key_key`, `chain_key`, `create_if_missing`), `keystore` (`keystore_path`, " +
					"`keystore_type`, `alias`, `password_ref`, ...), `file` (`cert_path`, `key_path`, `chain_path`, `file_permissions`, " +
					"`post_install_command`, ...), `database` (`wallet_path`, ...) or `weblogic`. The backend answers every field of the " +
					"section it stores; fields you did not write and it left at their zero value are not drift. A key the backend " +
					"does not store (a typo) fails the apply. Password references (`password_ref`, `wallet_password_ref`, ...) must " +
					"not use `source = \"static\"`: its `secret_path` is the password in plain text and would end up in plan and state.",
				Validators: []validator.String{JSONObjectString()},
			},
			"format_mode": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString("auto"),
				Description: "Format handling of the delivered material. Only `auto` (default: the format follows the destination) " +
					"is accepted; the backend has no explicit format conversion.",
				Validators: []validator.String{OneOfString("auto")},
			},
			"conflict_strategy": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("inherit"),
				Description: "What to do when the destination already holds different material: `inherit` (default, the project's policy), `overwrite`, `skip` or `fail`.",
			},
			"enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the target is active. Defaults to `true`.",
			},
			"sync_on_renewal": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether every renewal delivers to this target. Defaults to `true`; `false` leaves only manual syncs.",
			},
			"priority": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(0),
				Description: "Delivery order among the certificate's targets; lower runs first. Defaults to 0.",
			},
			"rotation_resource_id": schema.StringAttribute{
				Computed:      true,
				Description:   "UUID of the target's rotation resource (kind `certificate_deployment`), the handle the rotation dashboards and `mazevault_rotation_resources` use.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"last_sync_status": schema.StringAttribute{
				Computed:    true,
				Description: "Outcome of the last delivery (`success`, `failed`, or empty before the first one).",
			},
			"last_sync_at": schema.StringAttribute{
				Computed:    true,
				Description: "RFC 3339 time of the last delivery, empty before the first one.",
			},
			"last_sync_error": schema.StringAttribute{
				Computed:    true,
				Description: "Error of the last delivery when it failed.",
			},
		},
	}
}

func (r *CertificateRotationTargetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*mazevault.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *mazevault.Client, got: %T", req.ProviderData))
		return
	}
	r.client = client
}

func optionalID(v types.String) *string {
	if v.IsNull() || v.IsUnknown() || v.ValueString() == "" {
		return nil
	}
	s := v.ValueString()
	return &s
}

func (r *CertificateRotationTargetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data CertificateRotationTargetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	cfg, err := parseJSONObject("target_config_json", data.TargetConfigJSON.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid target_config_json", err.Error())
		return
	}

	enabled := data.Enabled.ValueBool()
	syncOnRenewal := data.SyncOnRenewal.ValueBool()
	createReq := &mazevault.CreateCertificateRotationTargetRequest{
		TargetType:            data.TargetType.ValueString(),
		IntegrationID:         optionalID(data.IntegrationID),
		AgentID:               optionalID(data.AgentID),
		DatabaseIntegrationID: optionalID(data.DatabaseIntegrationID),
		ContentMode:           data.ContentMode.ValueString(),
		TargetConfig:          cfg,
		FormatMode:            data.FormatMode.ValueString(),
		ConflictStrategy:      data.ConflictStrategy.ValueString(),
		Enabled:               &enabled,
		SyncOnRenewal:         &syncOnRenewal,
		Priority:              int(data.Priority.ValueInt64()),
	}
	// A superseded certificate accepts no targets: the target goes to the current certificate of its lineage.
	var created *mazevault.CertificateRotationTarget
	_, err = r.client.WithCurrentCertificate(data.CertificateID.ValueString(), func(certID string) error {
		var createErr error
		created, createErr = r.client.CreateCertificateRotationTarget(certID, createReq)
		return createErr
	})
	if err != nil {
		resp.Diagnostics.AddError("Create CertificateRotationTarget Error", err.Error())
		return
	}

	data.ID = types.StringValue(created.ID)
	r.applyRemote(&data, created)
	// With an error and a state the target is kept as tainted: the next apply replaces it.
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	reportDroppedTargetKeys(cfg, created, &resp.Diagnostics)
}

func (r *CertificateRotationTargetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data CertificateRotationTargetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	target, certID, err := findCertificateTarget(r.client, data.CertificateID.ValueString(), data.ID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read CertificateRotationTarget Error", err.Error())
		return
	}

	data.CertificateID = types.StringValue(certID)
	data.TargetType = types.StringValue(target.TargetType)
	data.IntegrationID = readString(data.IntegrationID, derefString(target.IntegrationID))
	data.AgentID = readString(data.AgentID, derefString(target.AgentID))
	data.DatabaseIntegrationID = readString(data.DatabaseIntegrationID, derefString(target.DatabaseIntegrationID))
	data.ContentMode = types.StringValue(target.ContentMode)
	data.FormatMode = types.StringValue(target.FormatMode)
	data.ConflictStrategy = types.StringValue(target.ConflictStrategy)
	data.Enabled = types.BoolValue(target.Enabled)
	data.SyncOnRenewal = types.BoolValue(target.SyncOnRenewal)
	data.Priority = types.Int64Value(int64(target.Priority))
	r.applyRemote(&data, target)

	// The backend stores target_config in a typed struct and answers every field of it; the keys the user never
	// wrote come back as zero values and are not drift (reconcileJSONStateLenient).
	if target.TargetConfig != nil {
		reconciled, reconcileErr := reconcileJSONStateLenient(data.TargetConfigJSON.ValueString(), target.TargetConfig)
		if reconcileErr != nil {
			resp.Diagnostics.AddError("Read CertificateRotationTarget Error", fmt.Sprintf("target_config cannot be encoded: %v", reconcileErr))
			return
		}
		data.TargetConfigJSON = types.StringValue(reconciled)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *CertificateRotationTargetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data CertificateRotationTargetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var prior CertificateRotationTargetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only the changed fields are sent: the backend validates the whole target when the configuration, the agent,
	// enabled=true or sync_on_renewal=true arrive, so re-sending them would keep an invalid legacy target from being
	// disabled. target_type and the ids force replacement and never change here.
	updateReq := &mazevault.UpdateCertificateRotationTargetRequest{}
	changed := false
	var cfg map[string]interface{}
	if !data.TargetConfigJSON.Equal(prior.TargetConfigJSON) {
		parsed, err := parseJSONObject("target_config_json", data.TargetConfigJSON.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Invalid target_config_json", err.Error())
			return
		}
		cfg, updateReq.TargetConfig, changed = parsed, parsed, true
	}
	if !data.ContentMode.Equal(prior.ContentMode) {
		updateReq.ContentMode, changed = data.ContentMode.ValueString(), true
	}
	if !data.FormatMode.Equal(prior.FormatMode) {
		updateReq.FormatMode, changed = data.FormatMode.ValueString(), true
	}
	if !data.ConflictStrategy.Equal(prior.ConflictStrategy) {
		updateReq.ConflictStrategy, changed = data.ConflictStrategy.ValueString(), true
	}
	if !data.Enabled.Equal(prior.Enabled) {
		enabled := data.Enabled.ValueBool()
		updateReq.Enabled, changed = &enabled, true
	}
	if !data.SyncOnRenewal.Equal(prior.SyncOnRenewal) {
		syncOnRenewal := data.SyncOnRenewal.ValueBool()
		updateReq.SyncOnRenewal, changed = &syncOnRenewal, true
	}
	if !data.Priority.Equal(prior.Priority) {
		priority := int(data.Priority.ValueInt64())
		updateReq.Priority, changed = &priority, true
	}

	var updated *mazevault.CertificateRotationTarget
	var err error
	if changed {
		_, err = r.client.WithCurrentCertificate(data.CertificateID.ValueString(), func(certID string) error {
			var updateErr error
			updated, updateErr = r.client.UpdateCertificateRotationTarget(certID, prior.ID.ValueString(), updateReq)
			return updateErr
		})
	} else {
		// only certificate_id moved within its renewal lineage: nothing to send
		updated, _, err = findCertificateTarget(r.client, data.CertificateID.ValueString(), prior.ID.ValueString())
	}
	if err != nil {
		resp.Diagnostics.AddError("Update CertificateRotationTarget Error", err.Error())
		return
	}

	data.ID = prior.ID
	r.applyRemote(&data, updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	if cfg != nil {
		reportDroppedTargetKeys(cfg, updated, &resp.Diagnostics)
	}
}

func (r *CertificateRotationTargetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data CertificateRotationTargetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The target lives on the current certificate of its lineage (a renewal moved it there), or on the certificate
	// in state when the renewal did not transfer targets.
	certID, targetID := data.CertificateID.ValueString(), data.ID.ValueString()
	ranOn, err := r.client.WithCurrentCertificate(certID, func(current string) error {
		return r.client.DeleteCertificateRotationTarget(current, targetID)
	})
	if mazevault.IsNotFoundError(err) && ranOn != certID {
		err = r.client.DeleteCertificateRotationTarget(certID, targetID)
	}
	switch {
	case err == nil, mazevault.IsNotFoundError(err):
	case mazevault.ErrorCode(err) == mazevault.ErrCodeCertificateSuperseded:
		resp.Diagnostics.AddWarning("Target stays on a superseded certificate",
			fmt.Sprintf("Deployment target %s belongs to certificate %s, which a renewal superseded without moving its targets; the "+
				"backend accepts no changes on it. The target is no longer delivered to and is removed from the Terraform state.", targetID, certID))
	default:
		resp.Diagnostics.AddError("Delete CertificateRotationTarget Error", err.Error())
	}
}

// ImportState implements resource.ResourceWithImportState.
// Import ID format: "<certificate_id>/<target_id>"
func (r *CertificateRotationTargetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := splitImportID(req.ID)
	if parts == nil {
		resp.Diagnostics.AddError("Import Error",
			"Import ID must be in the format \"<certificate_id>/<target_id>\"")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("certificate_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

// applyRemote stores the computed, server-owned attributes of a target.
func (r *CertificateRotationTargetResource) applyRemote(data *CertificateRotationTargetModel, target *mazevault.CertificateRotationTarget) {
	data.RotationResourceID = types.StringValue("")
	if target.Resource != nil {
		data.RotationResourceID = types.StringValue(target.Resource.ID)
	}
	data.LastSyncStatus = types.StringValue(target.LastSyncStatus)
	data.LastSyncError = types.StringValue(target.LastSyncError)
	data.LastSyncAt = types.StringValue("")
	if target.LastSyncAt != nil {
		data.LastSyncAt = types.StringValue(target.LastSyncAt.UTC().Format("2006-01-02T15:04:05Z07:00"))
	}
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// findCertificateTarget reads a target on the certificate in state and, when it is not there (a renewal moved it to
// the successor), on the current certificate of that certificate's renewal lineage. It returns the certificate the
// target was found on; a target found nowhere is a 404 (IsNotFoundError).
func findCertificateTarget(c *mazevault.Client, certificateID, targetID string) (*mazevault.CertificateRotationTarget, string, error) {
	target, err := c.GetCertificateRotationTarget(certificateID, targetID)
	if err == nil || !mazevault.IsNotFoundError(err) {
		return target, certificateID, err
	}
	current, resolveErr := currentCertificateID(c, certificateID)
	if resolveErr != nil {
		return nil, "", resolveErr
	}
	if current == certificateID {
		return nil, "", err
	}
	target, err = c.GetCertificateRotationTarget(current, targetID)
	return target, current, err
}

// ModifyPlan: a certificate_id of the same renewal lineage (e.g. the predecessor id a configuration still names) is an
// in-place change as long as the target is found there; anything else replaces the target.
func (r *CertificateRotationTargetResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var targetID types.String
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &targetID)...)
	}
	lineageReplace(ctx, req, resp, "certificate_id", func(prior, planned string) (bool, error) {
		if r.client == nil {
			return false, nil
		}
		same, err := sameCertificateLineage(r.client, prior, planned)
		if err != nil || !same {
			return false, err
		}
		_, _, err = findCertificateTarget(r.client, planned, targetID.ValueString())
		if mazevault.IsNotFoundError(err) {
			return false, nil // the renewal did not move the target: a new one goes to the planned certificate
		}
		return err == nil, err
	})
}

// requiresAgentTargetTypes are the target types the backend refuses without an agent on the destination host.
var requiresAgentTargetTypes = map[string]bool{"agent_keystore": true, "agent_file": true, "database": true, "weblogic": true, "web_server": true}

// ValidateConfig mirrors the backend's save-time checks (ValidateDeploymentTarget, the secret_manager step rules) so a
// target that can never deliver fails at plan time, and refuses plaintext password references.
func (r *CertificateRotationTargetResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data CertificateRotationTargetModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var cfg map[string]interface{}
	if !data.TargetConfigJSON.IsNull() && !data.TargetConfigJSON.IsUnknown() {
		if json.Unmarshal([]byte(data.TargetConfigJSON.ValueString()), &cfg) != nil {
			return // JSONObjectString reports it
		}
		for _, ref := range staticSecretReferences(cfg, "") {
			resp.Diagnostics.AddAttributeError(path.Root("target_config_json"), "Plaintext password in target_config_json",
				fmt.Sprintf("%s uses source \"static\": its secret_path is the password itself, which would be stored in the Terraform "+
					"plan and state. Reference a MazeVault secret (source \"mazevault\", secret_id) or a Key Vault secret "+
					"(source \"keyvault\", integration_id, secret_path) instead.", ref))
		}
	}
	if data.TargetType.IsNull() || data.TargetType.IsUnknown() {
		return
	}
	targetType := data.TargetType.ValueString()
	if requiresAgentTargetTypes[targetType] && !data.AgentID.IsUnknown() && data.AgentID.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(path.Root("agent_id"), "Missing agent_id",
			fmt.Sprintf("Deployment target type %q requires an agent on the destination host: set agent_id.", targetType))
	}
	if cfg == nil {
		return
	}
	integrationID := data.IntegrationID.ValueString()
	if targetType == "secret_manager" && data.IntegrationID.IsUnknown() {
		return
	}
	if problem := deploymentTargetConfigProblem(targetType, integrationID, cfg); problem != "" {
		resp.Diagnostics.AddAttributeError(path.Root("target_config_json"), "Invalid deployment target", problem)
	}
}

// deploymentTargetConfigProblem is the backend's refusal of a target configuration (ValidateDeploymentTarget and the
// secret_manager step), "" when the configuration is accepted. Values that are not strings count as unset.
func deploymentTargetConfigProblem(targetType, integrationID string, cfg map[string]interface{}) string {
	section := func(name string) map[string]interface{} {
		m, _ := cfg[name].(map[string]interface{})
		return m
	}
	str := func(m map[string]interface{}, key string) string {
		v, _ := m[key].(string)
		return strings.TrimSpace(v)
	}
	switch targetType {
	case "secret_manager":
		sm := section("secret_manager")
		if sm == nil {
			return "A secret_manager target needs a secret_manager section in target_config_json."
		}
		if integrationID == "" && str(sm, "target_project_id") == "" {
			return "A secret_manager target needs integration_id (a Key Vault integration of the certificate's project) or secret_manager.target_project_id (a MazeVault project)."
		}
		if integrationID != "" && str(sm, "target_secret_name") == "" {
			return "A secret_manager target with integration_id needs secret_manager.target_secret_name (target_secret_id addresses MazeVault secrets only)."
		}
		if str(sm, "target_secret_name") == "" && str(sm, "target_secret_id") == "" {
			return "A secret_manager target needs secret_manager.target_secret_name or secret_manager.target_secret_id."
		}
	case "agent_keystore":
		ks := section("keystore")
		if ks == nil {
			return "An agent_keystore target needs a keystore section in target_config_json."
		}
		switch keystoreType := strings.ToLower(str(ks, "keystore_type")); keystoreType {
		case "", "jks", "pkcs12":
			if str(ks, "keystore_path") == "" {
				return "An agent_keystore target needs keystore.keystore_path for JKS / PKCS12 keystores."
			}
		case "windows", "windows_my", "windows_root", "windows_ca":
		default:
			return fmt.Sprintf("keystore.keystore_type %q is not supported (jks, pkcs12, windows_my, windows_root, windows_ca).", str(ks, "keystore_type"))
		}
	case "database":
		db := section("database")
		if db == nil || str(db, "wallet_path") == "" {
			return "A database (Oracle wallet) target needs database.wallet_path."
		}
		switch provider := strings.ToLower(str(db, "db_provider")); provider {
		case "", "oracle":
		case "mssql":
			return "SQL Server has no wallet; use an agent_keystore target with keystore_type windows_my on the SQL Server host."
		default:
			return fmt.Sprintf("Database provider %q has no wallet; use an agent_file (PEM) target that writes the certificate and key where %s expects them.", str(db, "db_provider"), provider)
		}
		if v, _ := db["update_tns_names"].(bool); v {
			return "Automatic tnsnames.ora updates are not supported; set database.update_tns_names to false and manage TNS entries explicitly."
		}
	case "weblogic":
		return weblogicTargetProblem(section("weblogic"), str)
	case "web_server":
		ws := section("web_server")
		if ws == nil {
			return "A web_server target needs a web_server section in target_config_json (server_type iis)."
		}
		if !strings.EqualFold(str(ws, "server_type"), "iis") {
			return fmt.Sprintf("web_server.server_type %q is not supported; use an agent_file (PEM) target with a reload command for nginx and Apache.", str(ws, "server_type"))
		}
	}
	return ""
}

// weblogicTargetProblem mirrors the backend's validateWebLogicTarget.
func weblogicTargetProblem(wl map[string]interface{}, str func(map[string]interface{}, string) string) string {
	if wl == nil {
		return "A weblogic target needs a weblogic section in target_config_json."
	}
	if str(wl, "keystore_path") == "" {
		return "A weblogic target needs weblogic.keystore_path (the custom identity keystore)."
	}
	switch strings.ToLower(str(wl, "keystore_type")) {
	case "", "jks", "pkcs12":
	default:
		return "weblogic.keystore_type must be JKS or PKCS12."
	}
	if str(wl, "trust_store_path") != "" && wl["trust_store_password_ref"] == nil {
		return "weblogic.trust_store_path requires weblogic.trust_store_password_ref (keytool needs the trust store password to import the issuer chain)."
	}
	restartMode := strings.ToLower(str(wl, "restart_mode"))
	switch restartMode {
	case "", "none", "graceful", "force", "rolling":
	default:
		return fmt.Sprintf("weblogic.restart_mode %q is invalid (none, graceful, force or rolling).", str(wl, "restart_mode"))
	}
	if restartMode != "" && restartMode != "none" {
		if str(wl, "wlst_script_path") == "" {
			return fmt.Sprintf("weblogic.restart_mode %q requires weblogic.wlst_script_path (MazeVault does not drive Node Manager directly).", restartMode)
		}
		if str(wl, "admin_url") == "" {
			return fmt.Sprintf("weblogic.restart_mode %q requires weblogic.admin_url.", restartMode)
		}
	}
	for _, name := range []string{"admin_url", "cluster_name", "server_name", "trust_store_path", "wlst_script_path"} {
		if strings.ContainsAny(str(wl, name), ";&|<>$`\"' ") {
			return fmt.Sprintf("weblogic.%s contains characters that are not allowed in a command line.", name)
		}
	}
	return ""
}

// staticSecretReferences lists the JSON paths of secret references (objects under a *_ref key) with source "static".
func staticSecretReferences(value interface{}, at string) []string {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return nil
	}
	var out []string
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p := k
		if at != "" {
			p = at + "." + k
		}
		if ref, isObj := obj[k].(map[string]interface{}); isObj && strings.HasSuffix(k, "_ref") {
			if source, _ := ref["source"].(string); strings.EqualFold(strings.TrimSpace(source), "static") {
				out = append(out, p)
				continue
			}
		}
		out = append(out, staticSecretReferences(obj[k], p)...)
	}
	return out
}

// reportDroppedTargetKeys fails the apply for keys of the planned target_config the backend's typed sections do not
// have: the backend silently drops them, so the configuration would differ from the state forever.
func reportDroppedTargetKeys(planned map[string]interface{}, target *mazevault.CertificateRotationTarget, d *diag.Diagnostics) {
	if target == nil || target.TargetConfig == nil {
		return
	}
	if dropped := droppedJSONKeys(planned, target.TargetConfig, ""); len(dropped) > 0 {
		d.AddAttributeError(path.Root("target_config_json"), "Unknown keys in target_config_json",
			fmt.Sprintf("The backend does not store %s (a typo, or a field of another section?) and saved the target without it. "+
				"Fix target_config_json; the target is updated (or, after a create, replaced) on the next apply.", strings.Join(dropped, ", ")))
	}
}
