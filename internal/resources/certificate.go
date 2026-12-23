package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &CertificateResource{}
var _ resource.ResourceWithImportState = &CertificateResource{}
var _ resource.ResourceWithValidateConfig = &CertificateResource{}

// ValidateConfig enforces the private key custody contract at plan time.
func (r *CertificateResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data CertificateResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	mode := data.KeyStorageMode.ValueString()
	if !data.KeyStorageMode.IsNull() && !data.KeyStorageMode.IsUnknown() && mode != "local" && mode != "external" {
		resp.Diagnostics.AddAttributeError(path.Root("key_storage_mode"), "Invalid key_storage_mode",
			fmt.Sprintf("%q is not supported; use \"local\" or \"external\"", mode))
	}
	hasCSR := !data.CSRPEM.IsNull() && !data.CSRPEM.IsUnknown() && data.CSRPEM.ValueString() != ""
	if hasCSR {
		for _, attr := range []struct {
			name  string
			value types.String
		}{{"key_storage_mode", data.KeyStorageMode}, {"key_integration_id", data.KeyIntegrationID}, {"key_secret_name", data.KeySecretName}} {
			if !attr.value.IsNull() && !attr.value.IsUnknown() && attr.value.ValueString() != "" {
				resp.Diagnostics.AddAttributeError(path.Root(attr.name), "Conflicts with csr_pem",
					"Private key custody attributes apply only to server-side generated key pairs; remove them when csr_pem is supplied.")
			}
		}
	}
	if !data.KeyStorageMode.IsUnknown() && mode != "external" {
		for _, attr := range []struct {
			name  string
			value types.String
		}{{"key_integration_id", data.KeyIntegrationID}, {"key_secret_name", data.KeySecretName}} {
			if !attr.value.IsNull() && !attr.value.IsUnknown() && attr.value.ValueString() != "" {
				resp.Diagnostics.AddAttributeError(path.Root(attr.name), "Requires key_storage_mode = \"external\"",
					fmt.Sprintf("%s is only meaningful when the private key is offloaded to an external secret manager.", attr.name))
			}
		}
	}
}

func NewCertificateResource() resource.Resource {
	return &CertificateResource{}
}

type CertificateResource struct {
	client *mazevault.Client
}

type CertificateResourceModel struct {
	ID                      types.String `tfsdk:"id"`
	OriginalID              types.String `tfsdk:"original_id"`
	CommonName              types.String `tfsdk:"common_name"`
	ProjectID               types.String `tfsdk:"project_id"`
	TemplateID              types.String `tfsdk:"template_id"`
	CSRPEM                  types.String `tfsdk:"csr_pem"`
	TTL                     types.String `tfsdk:"ttl"`
	KeySize                 types.Int64  `tfsdk:"key_size"`
	SerialNumber            types.String `tfsdk:"serial_number"`
	CertificatePEM          types.String `tfsdk:"certificate_pem"`
	PrivateKeyPEM           types.String `tfsdk:"private_key_pem"`
	Status                  types.String `tfsdk:"status"`
	ExpiresAt               types.String `tfsdk:"expires_at"`
	OrganizationCAAccountID types.String `tfsdk:"organization_ca_account_id"`
	DCVMethod               types.String `tfsdk:"dcv_method"`
	CAProductID             types.String `tfsdk:"ca_product_id"`
	OrderYears              types.Int64  `tfsdk:"order_years"`
	RequestedValidityDays   types.Int64  `tfsdk:"requested_validity_days"`
	TechContact             types.Map    `tfsdk:"tech_contact"`
	Voucher                 types.String `tfsdk:"voucher"`
	KeyStorageMode          types.String `tfsdk:"key_storage_mode"`
	KeyIntegrationID        types.String `tfsdk:"key_integration_id"`
	KeySecretName           types.String `tfsdk:"key_secret_name"`
	PrivateKeyReference     types.String `tfsdk:"private_key_reference"`
}

// externalKeySecretName extracts the secret name from a key-offload reference such as
// `azure_keyvault://https://kv.vault.azure.net/secrets/<name>`. References of other shapes
// (Azure Key Vault generated certificates store `/certificates/<name>`) yield "".
func externalKeySecretName(reference string) string {
	const marker = "/secrets/"
	i := strings.LastIndex(reference, marker)
	if i < 0 {
		return ""
	}
	name := reference[i+len(marker):]
	if j := strings.IndexAny(name, "/?#"); j >= 0 {
		name = name[:j]
	}
	return name
}

// applyKeyCustody reflects the backend's private key custody into the model. The key_* attributes
// describe the request Terraform made: a configured value is never overwritten by what the backend
// stored (it may differ, e.g. a collision suffix on the secret name), and an unset one is filled from
// the backend exactly once (creation, import) so that it stays stable across refreshes.
// private_key_reference always carries the backend's full reference. fallbackMode is used when the
// backend reports no storage mode and the attribute is still unknown (creation).
func applyKeyCustody(data *CertificateResourceModel, cert *mazevault.Certificate, fallbackMode string) {
	if mode := cert.PrivateKeyStorageMode; mode != "" {
		data.KeyStorageMode = types.StringValue(mode)
	} else if data.KeyStorageMode.IsUnknown() {
		if fallbackMode != "" {
			data.KeyStorageMode = types.StringValue(fallbackMode)
		} else {
			data.KeyStorageMode = types.StringNull()
		}
	}
	if data.KeyIntegrationID.IsNull() || data.KeyIntegrationID.IsUnknown() || data.KeyIntegrationID.ValueString() == "" {
		if cert.PrivateKeyIntegrationID != nil && *cert.PrivateKeyIntegrationID != "" {
			data.KeyIntegrationID = types.StringValue(*cert.PrivateKeyIntegrationID)
		} else {
			data.KeyIntegrationID = types.StringNull()
		}
	}
	if data.KeySecretName.IsNull() || data.KeySecretName.IsUnknown() || data.KeySecretName.ValueString() == "" {
		if name := externalKeySecretName(cert.PrivateKeyExternalPath); name != "" {
			data.KeySecretName = types.StringValue(name)
		} else {
			data.KeySecretName = types.StringNull()
		}
	}
	if cert.PrivateKeyExternalPath != "" {
		data.PrivateKeyReference = types.StringValue(cert.PrivateKeyExternalPath)
	} else {
		data.PrivateKeyReference = types.StringNull()
	}
}

func (r *CertificateResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificate"
}

func (r *CertificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Issues a certificate via a CSR submission. Deletion revokes the current certificate, " +
			"or archives it with a warning when MazeVault cannot revoke it (no CA issued it, or it was issued through an external CA account). " +
			"An automatic renewal replaces the certificate with a successor (new `id`, serial and expiry) that takes over its " +
			"rotation configuration and deployment targets; a refresh follows that renewal lineage, so the plan stays empty.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				MarkdownDescription: "Identifier of the current certificate. A refresh after an automatic renewal sets it to the " +
					"successor certificate, so references such as `certificate_id = mazevault_certificate.x.id` follow the renewal.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"original_id": schema.StringAttribute{
				Computed: true,
				MarkdownDescription: "Identifier of the certificate this resource issued (or imported). It stays the same across " +
					"renewals, unlike `id`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"common_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Common Name (CN) for the certificate.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"project_id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "ID of the project to assign the issued certificate to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"template_id": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "ID of the certificate template to apply. Read back from the backend (the template the " +
					"certificate was issued with), so an imported certificate plans no replacement; changing a configured value forces a new certificate.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"csr_pem": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "PEM-encoded Certificate Signing Request. Required when using an externally generated key pair.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"key_storage_mode": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Private key custody for server-side generated key pairs (ignored when `csr_pem` is set). " +
					"`local` (default) encrypts the key with the MazeVault master key; `external` offloads it to a " +
					"secret-manager integration and keeps only a reference. **Orchestrator Mode requires `external`.** " +
					"Read back from the backend (`local`, `external` or `none` for an uploaded CSR); changing a configured value forces a new certificate.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"key_integration_id": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "ID of the `mazevault_integration` (e.g. Azure Key Vault) that receives the private key when " +
					"`key_storage_mode = \"external\"`. When omitted the project's default secret-manager integration is used and " +
					"its ID is read back. Changing a configured value forces a new certificate.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"key_secret_name": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "Requested name of the secret created in the external secret manager for the private key (`external` mode only). " +
					"When omitted the backend derives a name and it is read back. The backend may store the key under a different name " +
					"(e.g. with a collision suffix): the name actually used is in `private_key_reference`. Changing a configured value forces a new certificate.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"private_key_reference": schema.StringAttribute{
				Computed: true,
				MarkdownDescription: "Full reference of the offloaded private key as stored by the backend " +
					"(e.g. `azure_keyvault://https://kv.vault.azure.net/secrets/<name>`); null while the key is held locally.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"ttl": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Requested certificate TTL (e.g. `8760h`). May be constrained by template settings.",
			},
			"key_size": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Key size in bits for server-side key generation (if `csr_pem` is omitted). Read back from the issued certificate; changing a configured value forces a new certificate.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown(), int64planmodifier.RequiresReplaceIfConfigured()},
			},
			"serial_number": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "X.509 serial number of the issued certificate.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"certificate_pem": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "PEM-encoded certificate chain.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"private_key_pem": schema.StringAttribute{
				Computed:  true,
				Sensitive: true,
				MarkdownDescription: "PEM-encoded private key, when the backend returned one at issuance. It is cleared once a " +
					"renewal replaced the certificate: the provider never receives the successor's key.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status": schema.StringAttribute{
				Computed: true,
				MarkdownDescription: "Status of the current certificate (`active`, `revoked`, `expired`; `superseded` only when a " +
					"renewal is not linked to its successor).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"expires_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "ISO-8601 expiry timestamp.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_ca_account_id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "ID of the organization-level CA account to sign with, overriding the template's CA resolution. Use `mazevault_ca.account_id` to issue from the organization internal CA, or an external `mazevault_ca_account` id. When omitted, the template's CA (or the active internal CA fallback) is used.",
			},
			"dcv_method": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Domain validation method for commercial CAs (`email`, `dns`, `file`). Overrides the template; empty inherits template, then CA account. Changing it forces a new certificate.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"ca_product_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "CA account product to order (commercial CAs). Overrides the template product. Changing it forces a new certificate.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"order_years": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Subscription length in years for multi-year commercial CA orders (SSLMarket, 1–6). Length of the paid order, not of the certificate. Changing it forces a new certificate.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"requested_validity_days": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Requested certificate validity in days for CAs that honour it. Changing it forces a new certificate.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"tech_contact": schema.MapAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Technical contact forwarded with the commercial CA order. Keys: `title`, `firstname`, `lastname`, `email`, `tel`. Overrides the template contact.",
				PlanModifiers:       []planmodifier.Map{mapplanmodifier.RequiresReplace()},
			},
			"voucher": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Voucher code applied to the commercial CA order. Inherited from the CA account when empty.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *CertificateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *CertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data CertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	csr := &mazevault.SubmitCSRRequest{
		RequestedCN: data.CommonName.ValueString(),
	}
	if !data.TemplateID.IsNull() && !data.TemplateID.IsUnknown() && data.TemplateID.ValueString() != "" {
		csr.TemplateID = data.TemplateID.ValueString()
	}
	if !data.ProjectID.IsNull() && !data.ProjectID.IsUnknown() && data.ProjectID.ValueString() != "" {
		csr.ProjectID = data.ProjectID.ValueString()
	}
	if !data.OrganizationCAAccountID.IsNull() && !data.OrganizationCAAccountID.IsUnknown() && data.OrganizationCAAccountID.ValueString() != "" {
		csr.OrganizationCAAccountID = data.OrganizationCAAccountID.ValueString()
	}
	if !data.KeySize.IsNull() && !data.KeySize.IsUnknown() {
		csr.RequestedKeySize = int(data.KeySize.ValueInt64())
	}
	// Commercial-CA order overrides (request -> template -> CA account precedence).
	if v := data.DCVMethod.ValueString(); v != "" && !data.DCVMethod.IsUnknown() {
		csr.DCVMethod = v
	}
	if v := data.CAProductID.ValueString(); v != "" && !data.CAProductID.IsUnknown() {
		csr.CAProductID = v
	}
	if !data.OrderYears.IsNull() && !data.OrderYears.IsUnknown() && data.OrderYears.ValueInt64() > 0 {
		years := int(data.OrderYears.ValueInt64())
		csr.OrderYears = &years
	}
	if !data.RequestedValidityDays.IsNull() && !data.RequestedValidityDays.IsUnknown() && data.RequestedValidityDays.ValueInt64() > 0 {
		days := int(data.RequestedValidityDays.ValueInt64())
		csr.RequestedValidityDays = &days
	}
	if !data.TechContact.IsNull() && !data.TechContact.IsUnknown() {
		contact := map[string]string{}
		resp.Diagnostics.Append(data.TechContact.ElementsAs(ctx, &contact, false)...)
		if len(contact) > 0 {
			csr.TechContact = contact
		}
	}
	if v := data.Voucher.ValueString(); v != "" && !data.Voucher.IsUnknown() {
		csr.Voucher = v
	}
	// When a CSR is supplied use it as-is; otherwise ask the backend to generate
	// the key pair and CSR server-side so a certificate can be issued from
	// Terraform without an external key/CSR toolchain.
	fallbackMode := "none"
	if !data.CSRPEM.IsNull() && data.CSRPEM.ValueString() != "" {
		csr.CSRPEM = data.CSRPEM.ValueString()
		csr.CSRSourceMode = "uploaded_csr"
	} else {
		csr.CSRSourceMode = "mazevault_generated"
		fallbackMode = "local"
		if v := data.KeyStorageMode.ValueString(); v != "" && !data.KeyStorageMode.IsUnknown() {
			csr.KeyStorageMode = v
			fallbackMode = v
		}
		if v := data.KeyIntegrationID.ValueString(); v != "" && !data.KeyIntegrationID.IsUnknown() {
			csr.KeyIntegrationID = v
		}
		if v := data.KeySecretName.ValueString(); v != "" && !data.KeySecretName.IsUnknown() {
			csr.KeySecretName = v
		}
	}

	cert, err := r.client.SubmitCSR(csr)
	if err != nil {
		resp.Diagnostics.AddError("Create Certificate Error", fmt.Sprintf("Unable to issue certificate: %s", err))
		return
	}

	data.ID = types.StringValue(cert.ID)
	data.OriginalID = types.StringValue(cert.ID)
	data.SerialNumber = types.StringValue(cert.SerialNumber)
	data.CertificatePEM = types.StringValue(cert.CertificatePEM)
	if cert.PrivateKeyPEM != "" {
		data.PrivateKeyPEM = types.StringValue(cert.PrivateKeyPEM)
	} else {
		// No server-side key returned (e.g. CSR-based or externally-held key) —
		// the value must still be known after apply.
		data.PrivateKeyPEM = types.StringNull()
	}
	data.Status = types.StringValue(cert.Status)
	data.ExpiresAt = types.StringValue(cert.ExpiresAt)
	// Reflect the project the certificate was assigned to.
	if data.ProjectID.IsNull() || data.ProjectID.IsUnknown() {
		if cert.ProjectID != nil && *cert.ProjectID != "" {
			data.ProjectID = types.StringValue(*cert.ProjectID)
		} else {
			data.ProjectID = types.StringNull()
		}
	}
	if data.KeySize.IsNull() || data.KeySize.IsUnknown() {
		if cert.KeySize > 0 {
			data.KeySize = types.Int64Value(int64(cert.KeySize))
		} else {
			data.KeySize = types.Int64Null()
		}
	}
	// Reflect the template the backend issued with when none was configured.
	if data.TemplateID.IsNull() || data.TemplateID.IsUnknown() {
		if cert.TemplateID != nil && *cert.TemplateID != "" {
			data.TemplateID = types.StringValue(*cert.TemplateID)
		} else {
			data.TemplateID = types.StringNull()
		}
	}
	// Reflect the CA account actually used. Preserve an explicitly configured
	// value; otherwise adopt whatever the backend resolved (may be empty for the
	// internal-CA fallback path).
	if data.OrganizationCAAccountID.IsNull() || data.OrganizationCAAccountID.IsUnknown() {
		if cert.OrganizationCAAccountID != nil && *cert.OrganizationCAAccountID != "" {
			data.OrganizationCAAccountID = types.StringValue(*cert.OrganizationCAAccountID)
		} else {
			data.OrganizationCAAccountID = types.StringNull()
		}
	}
	applyKeyCustody(&data, cert, fallbackMode)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *CertificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data CertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An automatic renewal supersedes the certificate and moves its rotation configuration and deployment targets
	// to a successor; the resource follows that lineage to the current certificate.
	prior := data.ID.ValueString()
	cert, err := r.client.ResolveCurrentCertificate(prior)
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read Certificate Error", fmt.Sprintf("Unable to read certificate: %s", err))
		return
	}
	if data.OriginalID.IsNull() || data.OriginalID.IsUnknown() || data.OriginalID.ValueString() == "" {
		data.OriginalID = types.StringValue(prior) // import, or state written before original_id existed
	}
	renewed := cert.ID != prior
	data.ID = types.StringValue(cert.ID)
	if renewed {
		// The backend returns a private key only at issuance: the key in state belongs to the predecessor.
		data.PrivateKeyPEM = types.StringNull()
	}

	data.CommonName = types.StringValue(cert.CommonName)
	data.SerialNumber = types.StringValue(cert.SerialNumber)
	data.CertificatePEM = types.StringValue(cert.CertificatePEM)
	data.Status = types.StringValue(cert.Status)
	data.ExpiresAt = types.StringValue(cert.ExpiresAt)
	if cert.ProjectID != nil && *cert.ProjectID != "" {
		data.ProjectID = types.StringValue(*cert.ProjectID)
	}
	// Issuance inputs the backend reports back; filled so that an imported certificate plans no replacement. A
	// successor may be issued with other values (template or key policy changed since): they are not drift of the
	// request this resource made and stay as they were.
	if cert.KeySize > 0 && (!renewed || data.KeySize.IsNull() || data.KeySize.IsUnknown()) {
		data.KeySize = types.Int64Value(int64(cert.KeySize))
	}
	if cert.TemplateID != nil && *cert.TemplateID != "" && (!renewed || data.TemplateID.IsNull() || data.TemplateID.IsUnknown()) {
		data.TemplateID = types.StringValue(*cert.TemplateID)
	}
	if (data.OrganizationCAAccountID.IsNull() || data.OrganizationCAAccountID.ValueString() == "") &&
		cert.OrganizationCAAccountID != nil && *cert.OrganizationCAAccountID != "" {
		data.OrganizationCAAccountID = types.StringValue(*cert.OrganizationCAAccountID)
	}
	// Key custody: the storage mode follows the backend; integration and secret name are filled only
	// when the state has none (import), so a refresh never turns a configured request into a diff and
	// the full backend reference lives in private_key_reference.
	applyKeyCustody(&data, cert, "")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *CertificateResource) Update(_ context.Context, _ resource.UpdateRequest, _ *resource.UpdateResponse) {
	// Certificates are immutable; all fields use RequiresReplace.
}

// Delete revokes the current certificate of the renewal lineage where the issuing CA supports it (superseded
// predecessors expire on their own). Certificates issued through an external CA account carry no internal CA link,
// so the backend cannot revoke them; those are archived instead so the record leaves the active inventory and
// destroy completes. Already-removed records are treated as gone.
func (r *CertificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data CertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	current, err := r.client.ResolveCurrentCertificate(data.ID.ValueString())
	if mazevault.IsNotFoundError(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Revoke Certificate Error", fmt.Sprintf("Unable to find the current certificate: %s", err))
		return
	}
	id := current.ID
	err = r.client.RevokeCertificate(id)
	switch {
	case err == nil, mazevault.IsNotFoundError(err):
		return
	case revocationArchives(err) != "":
		reason := revocationArchives(err)
		if archiveErr := r.client.ArchiveCertificate(id); archiveErr != nil && !mazevault.IsNotFoundError(archiveErr) {
			resp.Diagnostics.AddError("Archive Certificate Error",
				fmt.Sprintf("Certificate cannot be revoked (%s) and archiving failed: %s", err, archiveErr))
			return
		}
		resp.Diagnostics.AddWarning("Certificate archived instead of revoked",
			fmt.Sprintf("Certificate %s %s; the record was archived.", id, reason))
	default:
		resp.Diagnostics.AddError("Revoke Certificate Error", fmt.Sprintf("Unable to revoke certificate: %s", err))
	}
}

// revocationArchives returns the warning text for a revoke error after which destroy archives the certificate
// instead, "" for every other error. The backend's error code decides; an older backend sends none, so the text
// check stays as the fallback for answers without a code. The fallback can go once no supported backend answers
// without a code.
func revocationArchives(err error) string {
	switch {
	case mazevault.IsCertificateAlreadyRevokedError(err):
		return "is already revoked in MazeVault"
	case mazevault.IsCertificateNoCAError(err):
		return "has no CA that issued it, so MazeVault cannot revoke it"
	case mazevault.IsCARevocationUnsupportedError(err):
		return "was issued through an external CA account without revocation support in MazeVault; revoke it at the issuing CA if required"
	case mazevault.ErrorCode(err) != "":
		return ""
	case strings.Contains(err.Error(), "no associated CA"):
		return "was issued through an external CA account without revocation support in MazeVault; revoke it at the issuing CA if required"
	case strings.Contains(err.Error(), "already revoked"):
		return "is already revoked in MazeVault"
	}
	return ""
}

// ImportState implements resource.ResourceWithImportState.
func (r *CertificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
