package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &CAAccountResource{}
var _ resource.ResourceWithValidateConfig = &CAAccountResource{}
var _ resource.ResourceWithImportState = &CAAccountResource{}
var _ resource.ResourceWithModifyPlan = &CAAccountResource{}

// defaultCAChangeWarning is the backend's warning for a change of the default CA (pki.DefaultCAChangeWarning);
// keep the two texts equal.
const defaultCAChangeWarning = "Changing the default CA changes the CA that issues new agent certificates. " +
	"If agents connect through an ingress that checks their client certificate (agentClientCASecret), that ingress must trust " +
	"the chains of both the previous and the new CA before the change, until every agent has a certificate from the new CA; " +
	"otherwise agents are refused. Certificates that agents already hold stay valid."

// ModifyPlan warns at plan time when the apply would choose, move or clear the organization's default CA.
func (r *CAAccountResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return // destroy: the default account is refused by the backend, nothing changes
	}
	var plan CAAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.IsDefault.IsUnknown() || plan.IsDefault.IsNull() {
		return
	}
	was := false
	if !req.State.Raw.IsNull() {
		var state CAAccountModel
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
		was = !state.IsDefault.IsNull() && !state.IsDefault.IsUnknown() && state.IsDefault.ValueBool()
	}
	if plan.IsDefault.ValueBool() != was {
		resp.Diagnostics.AddAttributeWarning(path.Root("is_default"), "This apply changes the organization's default CA",
			defaultCAChangeWarning+" Only an organization administrator (org:admin) can make this change.")
	}
}

// addAPIWarnings passes on the warnings the backend returned with an update.
func addAPIWarnings(diags *diag.Diagnostics, account *mazevault.CAAccount) {
	if account == nil {
		return
	}
	for _, w := range account.Warnings {
		diags.AddWarning("MazeVault warning", w)
	}
}

var supportedCAProviderTypes = map[string]struct{}{
	"digicert":    {},
	"sslmarket":   {},
	"rapidssl":    {},
	"sectigo":     {},
	"globalsign":  {},
	"entrust":     {},
	"letsencrypt": {},
	"zerossl":     {},
	"acme":        {},
	"internal":    {},
	"adcs":        {},
	"vault":       {},
	"smallstep":   {},
	"est":         {},
	"venafi":      {},
}

const supportedCAProviderTypeList = "digicert, sslmarket, rapidssl, sectigo, globalsign, entrust, letsencrypt, zerossl, acme, internal, adcs, vault, smallstep, est, venafi"

func NewCAAccountResource() resource.Resource { return &CAAccountResource{} }

type CAAccountResource struct{ client *mazevault.Client }

type CAAccountModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Name           types.String `tfsdk:"name"`
	ProviderType   types.String `tfsdk:"provider_type"`
	APIKey         types.String `tfsdk:"api_key"`
	BaseURL        types.String `tfsdk:"base_url"`
	Email          types.String `tfsdk:"email"`
	DirectoryURL   types.String `tfsdk:"directory_url"`
	EABKid         types.String `tfsdk:"eab_kid"`
	EABHMACKey     types.String `tfsdk:"eab_hmac_key"`
	Credentials    types.Map    `tfsdk:"credentials"`
	CredentialsWO  types.Map    `tfsdk:"credentials_wo"`
	CredentialsWOV types.Int64  `tfsdk:"credentials_wo_version"`
	Settings       types.Map    `tfsdk:"settings"`
	Status         types.String `tfsdk:"status"`
	IsDefault      types.Bool   `tfsdk:"is_default"`
}

// buildCredentials assembles the backend credentials map from the non-empty
// provider fields. ACME providers (letsencrypt/zerossl/acme) consume email,
// directory_url and the EAB pair; API-style providers use api_key/base_url.
// Self-hosted providers (smallstep, adcs, vault, est) take their secret material
// from the generic `credentials` map, which is merged last so explicit keys win.
// Write-only material (`credentials_wo`) is not part of the model that Terraform
// stores; callers merge it from the configuration with mergeWriteOnlyCredentials.
func (data CAAccountModel) buildCredentials(ctx context.Context) (map[string]string, diag.Diagnostics) {
	cfg := map[string]string{}
	if v := data.APIKey.ValueString(); v != "" {
		cfg["api_key"] = v
	}
	if v := data.BaseURL.ValueString(); v != "" {
		cfg["base_url"] = v
	}
	if v := data.Email.ValueString(); v != "" {
		cfg["email"] = v
	}
	if v := data.DirectoryURL.ValueString(); v != "" {
		cfg["directory_url"] = v
	}
	if v := data.EABKid.ValueString(); v != "" {
		cfg["eab_kid"] = v
	}
	if v := data.EABHMACKey.ValueString(); v != "" {
		cfg["eab_hmac_key"] = v
	}
	if !data.Credentials.IsNull() && !data.Credentials.IsUnknown() {
		var generic map[string]string
		diagnostics := data.Credentials.ElementsAs(ctx, &generic, false)
		if diagnostics.HasError() {
			return cfg, diagnostics
		}
		for key, value := range generic {
			if value != "" {
				cfg[key] = value
			}
		}
	}
	return cfg, nil
}

// mergeWriteOnlyCredentials adds the write-only credentials of the configuration on top of cfg.
// Terraform never stores write-only values, so they are available only from req.Config, never
// from the plan or the state.
func mergeWriteOnlyCredentials(ctx context.Context, cfg map[string]string, wo types.Map) diag.Diagnostics {
	if wo.IsNull() || wo.IsUnknown() {
		return nil
	}
	var generic map[string]string
	diags := wo.ElementsAs(ctx, &generic, false)
	if diags.HasError() {
		return diags
	}
	for key, value := range generic {
		if value != "" {
			cfg[key] = value
		}
	}
	return nil
}

// writeOnlyCredentialsConfigured reports whether credentials_wo carries at least one non-empty value, and whether that
// cannot be told yet: terraform validate and plan check a value from a variable or another resource before it is known.
func writeOnlyCredentialsConfigured(ctx context.Context, wo types.Map) (configured, unknown bool) {
	if wo.IsNull() || wo.IsUnknown() {
		return false, wo.IsUnknown()
	}
	var generic map[string]types.String
	if wo.ElementsAs(ctx, &generic, false).HasError() {
		return false, false
	}
	for _, value := range generic {
		if value.IsNull() { // apply refuses such a map, so plan has to
			return false, false
		}
		configured = configured || value.ValueString() != ""
		unknown = unknown || value.IsUnknown()
	}
	return configured, unknown
}

// validateWriteOnlyCredentials enforces the write-only contract shared with mazevault_secret:
// `credentials_wo` needs `credentials_wo_version` (the stored trigger that re-sends it), the
// version alone is meaningless, and the stored `credentials` map and the write-only map must not
// both be set for the same account.
func validateWriteOnlyCredentials(ctx context.Context, data CAAccountModel) diag.Diagnostics {
	var diags diag.Diagnostics
	hasWO, unknownWO := writeOnlyCredentialsConfigured(ctx, data.CredentialsWO)
	hasVersion := !data.CredentialsWOV.IsNull() && !data.CredentialsWOV.IsUnknown()
	hasStored := !data.Credentials.IsNull() && !data.Credentials.IsUnknown() && len(data.Credentials.Elements()) > 0
	if hasWO && hasStored {
		diags.AddAttributeError(path.Root("credentials_wo"), "Conflicting credential inputs",
			"Use either `credentials` (stored in Terraform state) or `credentials_wo` (write-only), not both.")
	}
	if hasWO && data.CredentialsWOV.IsNull() { // a version not known yet is not missing
		diags.AddAttributeError(path.Root("credentials_wo_version"), "Missing write-only version",
			"`credentials_wo_version` must be set when `credentials_wo` is configured; increment it to re-send the credentials.")
	}
	if !hasWO && !unknownWO && hasVersion {
		diags.AddAttributeError(path.Root("credentials_wo_version"), "Version without write-only credentials",
			"`credentials_wo_version` only has meaning together with `credentials_wo`.")
	}
	return diags
}

func (data CAAccountModel) buildSettings(ctx context.Context) (map[string]interface{}, diag.Diagnostics) {
	settings := map[string]interface{}{}
	if v := data.BaseURL.ValueString(); v != "" {
		settings["base_url"] = v
	}
	if !data.Settings.IsNull() && !data.Settings.IsUnknown() {
		var configured map[string]string
		diagnostics := data.Settings.ElementsAs(ctx, &configured, false)
		if diagnostics.HasError() {
			return settings, diagnostics
		}
		for key, value := range configured {
			settings[key] = value
		}
	}
	return settings, nil
}

func canonicalCAProviderType(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func validateCanonicalCAProviderType(raw string) error {
	canonical := canonicalCAProviderType(raw)
	if canonical == "" {
		return fmt.Errorf("provider_type must be a non-empty canonical lowercase value without surrounding whitespace")
	}
	if raw == canonical {
		return nil
	}
	return fmt.Errorf("provider_type must be canonical lowercase without surrounding whitespace; use %q", canonical)
}

func validateCAProviderType(raw string) (string, error) {
	if err := validateCanonicalCAProviderType(raw); err != nil {
		return "", err
	}
	providerType := canonicalCAProviderType(raw)
	if _, ok := supportedCAProviderTypes[providerType]; !ok {
		return "", fmt.Errorf("provider_type %q is not supported; must be one of: %s", providerType, supportedCAProviderTypeList)
	}
	return providerType, nil
}

// secretLikeSettingKeys are credential keys that must never travel in
// `settings`, because settings are persisted and returned as plaintext metadata.
var secretLikeSettingKeys = []string{"password", "secret", "token", "api_key", "private_key", "hmac", "provisioner_key", "client_cert_key"}

// validateSettingsHaveNoSecrets rejects settings keys that look like secret
// material so they cannot leak into plaintext metadata.
func (data CAAccountModel) validateSettingsHaveNoSecrets(ctx context.Context) diag.Diagnostics {
	var diags diag.Diagnostics
	if data.Settings.IsNull() || data.Settings.IsUnknown() {
		return diags
	}
	// types.String, not string: validate and plan run before a value from a variable or another resource is known.
	var configured map[string]types.String
	diags.Append(data.Settings.ElementsAs(ctx, &configured, false)...)
	if diags.HasError() {
		return diags
	}
	for key, value := range configured {
		if value.IsNull() {
			diags.AddAttributeError(path.Root("settings").AtMapKey(key), "Null value in settings",
				fmt.Sprintf("settings key %q is null; set a value or leave the key out.", key))
		}
		lower := strings.ToLower(key)
		for _, marker := range secretLikeSettingKeys {
			if strings.Contains(lower, marker) {
				diags.AddAttributeError(path.Root("settings"), "Secret material in settings",
					fmt.Sprintf("settings key %q looks like a credential; settings are stored as plaintext metadata. Move it to the sensitive `credentials` map.", key))
				break
			}
		}
	}
	return diags
}

// validateCredentials ensures non-internal providers carry at least one
// credential. The backend rejects an empty credentials map with a generic
// "Credentials are required for this provider type" 400; validating here yields a
// clear, actionable message (e.g. ACME needs email + directory_url).
// validateCredentials checks the provider-specific credential requirements. wo is the write-only
// map from the configuration (nil when the caller has none), merged on top of the stored inputs.
func (data CAAccountModel) validateCredentials(ctx context.Context, wo types.Map) error {
	if data.ProviderType.IsNull() || data.ProviderType.IsUnknown() {
		return nil
	}
	providerType, err := validateCAProviderType(data.ProviderType.ValueString())
	if err != nil {
		return err
	}
	if providerType == "internal" {
		return nil
	}
	credentials, diags := data.buildCredentials(ctx)
	if diags.HasError() || mergeWriteOnlyCredentials(ctx, credentials, wo).HasError() {
		return fmt.Errorf("credentials map is invalid")
	}
	switch providerType {
	case "letsencrypt", "zerossl", "acme":
		if strings.TrimSpace(credentials["email"]) == "" {
			return fmt.Errorf("provider_type %q requires email for ACME account registration", providerType)
		}
		if providerType == "acme" && strings.TrimSpace(credentials["directory_url"]) == "" {
			return fmt.Errorf("provider_type %q requires directory_url for custom ACME directory discovery", providerType)
		}
		return nil
	case "digicert", "sslmarket", "rapidssl", "sectigo", "globalsign", "entrust", "venafi":
		if strings.TrimSpace(credentials["api_key"]) == "" {
			return fmt.Errorf("provider_type %q requires api_key", providerType)
		}
		return nil
	case "smallstep":
		if strings.TrimSpace(credentials["provisioner_password"]) == "" {
			return fmt.Errorf("provider_type %q requires credentials[\"provisioner_password\"] (JWK provisioner password); put server_url, provisioner_name and root_fingerprint in settings", providerType)
		}
		return nil
	case "adcs":
		if strings.TrimSpace(credentials["password"]) == "" || strings.TrimSpace(credentials["username"]) == "" {
			return fmt.Errorf("provider_type %q requires credentials[\"username\"] and credentials[\"password\"]; put enrollment_url, enrollment_mode, auth_type and template in settings", providerType)
		}
		return nil
	}
	if len(credentials) == 0 {
		return fmt.Errorf("provider_type %q requires credentials: set api_key for commercial providers (e.g. digicert, venafi), email + directory_url (plus eab_kid/eab_hmac_key when the ACME CA requires External Account Binding) for ACME providers (e.g. letsencrypt, zerossl, acme), or the provider-specific keys in the `credentials` map for self-hosted providers", providerType)
	}
	return nil
}

func (r *CAAccountResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data CAAccountModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validateWriteOnlyCredentials(ctx, data)...)
	if data.ProviderType.IsNull() || data.ProviderType.IsUnknown() {
		return
	}
	if _, err := validateCAProviderType(data.ProviderType.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("provider_type"), "Invalid CA Account Provider Type", err.Error())
	}
	resp.Diagnostics.Append(data.validateSettingsHaveNoSecrets(ctx)...)
}
func (r *CAAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ca_account"
}

func (r *CAAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Connects a Certificate Authority (CA) account record or integration to a MazeVault organization. Supports external providers, self-hosted providers, and internal CA account references.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the CA account.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the organization this CA account belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Display name for this CA account.",
			},
			"provider_type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "CA provider type. Accepted canonical lowercase values for Terraform-managed CA account creation are `digicert`, `sslmarket`, `rapidssl`, `sectigo`, `globalsign`, `entrust`, `letsencrypt`, `zerossl`, `acme`, `internal`, `adcs`, `vault`, `smallstep`, `est`, and `venafi`. Values must be lowercase with no surrounding whitespace. Use `mazevault_ca` for normal internal root CA lifecycle management; `internal` here represents an internal CA account record/reference. Non-internal providers require credentials (see `api_key` for commercial providers; `email`/`directory_url`/EAB for ACME). I.CA/PostSignum and PSD2 account creation remain disabled until their backend integrations report a connectable status.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"api_key": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "API key or credential for API-based CA providers (DigiCert, SSLMarket, ZeroSSL EAB, …).",
			},
			"base_url": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Base URL for the CA provider API (required for self-hosted CAs).",
			},
			"email": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "ACME account contact email. Required for ACME providers (`letsencrypt`, `zerossl`, `acme`).",
			},
			"directory_url": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "ACME directory URL. Required for custom `acme` providers; defaulted for `letsencrypt`/`zerossl`.",
			},
			"eab_kid": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "External Account Binding (EAB) key identifier for ACME providers that require it (e.g. ZeroSSL).",
			},
			"eab_hmac_key": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "External Account Binding (EAB) HMAC key for ACME providers that require it. Write-only.",
			},
			"credentials": schema.MapAttribute{
				Optional:    true,
				Sensitive:   true,
				ElementType: types.StringType,
				MarkdownDescription: "Provider-specific secret material, encrypted at rest by the backend and never returned by the API. " +
					"Use it for self-hosted providers: `smallstep` → `provisioner_password` (and optionally `provisioner_key_json`); " +
					"`adcs` → `username`, `password`; `vault` → `token`; `est` → `username`, `password`. " +
					"Keys given here take precedence over the typed attributes (`api_key`, `email`, …). Never put secrets in `settings`. " +
					"Marked sensitive, but Terraform still stores it in state: prefer `credentials_wo` with Terraform 1.11+.",
			},
			"credentials_wo": schema.MapAttribute{
				Optional:    true,
				Sensitive:   true,
				WriteOnly:   true,
				ElementType: types.StringType,
				MarkdownDescription: "Write-only variant of `credentials` for Terraform 1.11+: read from the configuration on create and " +
					"whenever `credentials_wo_version` changes, never stored in plan or state. Mutually exclusive with `credentials`.",
			},
			"credentials_wo_version": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Stored trigger for re-sending `credentials_wo`. Increment it when the write-only credentials should be updated on the backend.",
			},
			"settings": schema.MapAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Non-secret provider settings persisted in the CA account metadata (plaintext), such as `organization_id`, `container_id`, `server_platform_id`, `dcv_method`, `certificate_dcv_scope`, SSLMarket contact defaults, Smallstep `server_url`/`provisioner_name`/`provisioner_type`/`root_fingerprint`/`default_ttl`, or ADCS `enrollment_url`/`enrollment_mode`/`auth_type`/`template`. Keys that look like secrets (password, token, key, …) are rejected; use `credentials` for them.",
			},
			"is_default": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				// No default: an account without this argument keeps whatever was chosen elsewhere (the UI).
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
				MarkdownDescription: "Makes this account the organization's default CA: it issues the organization's system certificates (agent mTLS) instead of the internal MazeVault CA. " +
					"Only the internal CA, AD CS, Smallstep, HashiCorp Vault and EST accounts can be the default, and the account must be `active`. An organization has at most one default; `true` here clears it on the previous account, so set it on one `mazevault_ca_account` only. " +
					"Changing it needs `org:admin` in the organization; the plan warns about what the change needs. " +
					"Without this argument Terraform leaves the choice alone. Set it to `false` before destroying the default account.",
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Current connection status of the CA account.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *CAAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *CAAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data, config CAAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := data.validateCredentials(ctx, config.CredentialsWO); err != nil {
		resp.Diagnostics.AddError("Invalid CA Account Credentials", err.Error())
		return
	}
	credentials, diags := data.buildCredentials(ctx)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(mergeWriteOnlyCredentials(ctx, credentials, config.CredentialsWO)...)
	settings, diags := data.buildSettings(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	providerType := canonicalCAProviderType(data.ProviderType.ValueString())
	created, err := r.client.ConnectCAAccount(data.OrganizationID.ValueString(), &mazevault.CreateCAAccountRequest{
		DisplayName:  data.Name.ValueString(),
		Name:         data.Name.ValueString(),
		ProviderType: providerType,
		Credentials:  credentials,
		Settings:     settings,
	})
	if err != nil {
		resp.Diagnostics.AddError("Create CA Account Error", fmt.Sprintf("Unable to create CA account: %s", err))
		return
	}
	data.ID = types.StringValue(created.ID)
	data.Status = types.StringValue(created.Status)
	// Save the account first: a refused default must not leave it outside the state.
	wantDefault := !data.IsDefault.IsUnknown() && data.IsDefault.ValueBool()
	data.IsDefault = types.BoolValue(false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	if !wantDefault || resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.SetCAAccountDefault(data.OrganizationID.ValueString(), created.ID, true)
	if err != nil {
		resp.Diagnostics.AddError("Create CA Account Error", fmt.Sprintf("The CA account was created, but making it the default CA failed: %s", err))
		return
	}
	addAPIWarnings(&resp.Diagnostics, updated)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("is_default"), true)...)
}

func (r *CAAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data CAAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	acc, err := r.client.GetCAAccount(data.OrganizationID.ValueString(), data.ID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		if mazevault.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Read CA Account Error", fmt.Sprintf("Unable to read CA account: %s", err))
		return
	}
	if acc == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	name := acc.DisplayName
	if name == "" {
		name = acc.Name
	}
	if name != "" {
		data.Name = types.StringValue(name)
	}
	data.ProviderType = types.StringValue(acc.ProviderType)
	data.Status = types.StringValue(acc.Status)
	data.IsDefault = types.BoolValue(acc.IsDefault)
	// api_key, base_url, email, directory_url, eab_kid, eab_hmac_key are
	// write-only credentials. settings are provider metadata; preserve state because
	// the SDK response does not currently expose backend metadata distinctly.
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *CAAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config CAAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Write-only credentials travel again only when their version changed; otherwise the backend keeps
	// the stored ones (it ignores an empty credentials map on update) and only metadata is written, so
	// the provider-specific "requires credentials[...]" rules apply only to what is sent now.
	resendWO := shouldSendWriteOnlyValue(state.CredentialsWOV, plan.CredentialsWOV)
	usesWO, _ := writeOnlyCredentialsConfigured(ctx, config.CredentialsWO)
	if !usesWO || resendWO {
		if err := plan.validateCredentials(ctx, config.CredentialsWO); err != nil {
			resp.Diagnostics.AddError("Invalid CA Account Credentials", err.Error())
			return
		}
	}
	cfgU, diags := plan.buildCredentials(ctx)
	resp.Diagnostics.Append(diags...)
	if resendWO {
		resp.Diagnostics.Append(mergeWriteOnlyCredentials(ctx, cfgU, config.CredentialsWO)...)
	}
	settings, diags := plan.buildSettings(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	providerType := canonicalCAProviderType(plan.ProviderType.ValueString())
	// The default is sent only when the configuration changes it: an update of anything else must not undo a
	// choice made elsewhere.
	var isDefault *bool
	if !plan.IsDefault.IsUnknown() && !plan.IsDefault.IsNull() && !plan.IsDefault.Equal(state.IsDefault) {
		want := plan.IsDefault.ValueBool()
		isDefault = &want
	}
	updated, err := r.client.UpdateCAAccount(state.OrganizationID.ValueString(), state.ID.ValueString(), &mazevault.CreateCAAccountRequest{
		DisplayName:  plan.Name.ValueString(),
		Name:         plan.Name.ValueString(),
		ProviderType: providerType,
		Credentials:  cfgU,
		Settings:     settings,
		IsDefault:    isDefault,
	})
	if err != nil {
		resp.Diagnostics.AddError("Update CA Account Error", fmt.Sprintf("Unable to update CA account: %s", err))
		return
	}
	addAPIWarnings(&resp.Diagnostics, updated)
	if plan.IsDefault.IsUnknown() || plan.IsDefault.IsNull() {
		plan.IsDefault = state.IsDefault
	}
	plan.ID = state.ID
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *CAAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data CAAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := ignoreNotFound(r.client.DeleteCAAccount(data.OrganizationID.ValueString(), data.ID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Delete CA Account Error", fmt.Sprintf("Unable to delete CA account: %s", err))
	}
}

// ImportState implements resource.ResourceWithImportState.
// Import ID format: "<organization_id>/<resource_id>"
func (r *CAAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := splitImportID(req.ID)
	if parts == nil {
		resp.Diagnostics.AddError("Import Error",
			"Import ID must be in the format \"<organization_id>/<resource_id>\"")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}
