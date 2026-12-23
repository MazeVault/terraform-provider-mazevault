package resources

import (
	"context"
	"fmt"
	"regexp"
	"time"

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

var _ resource.Resource = &EntraCredentialResource{}
var _ resource.ResourceWithImportState = &EntraCredentialResource{}

// NewEntraCredentialResource returns a new mazevault_entra_credential resource.
func NewEntraCredentialResource() resource.Resource { return &EntraCredentialResource{} }

// EntraCredentialResource manages a client secret MazeVault creates on a synchronised Entra application registration
// (POST /entra/apps/:id/credentials, DELETE /entra/credentials/:id). Its id is known after create, so a
// mazevault_entra_rotation_config can reference it without iterating over credential ids known only after apply.
// The secret value never leaves the backend: the create answer does not carry it and nothing of it is stored in state.
//
// A rotation replaces the credential by a successor with a new id; Read follows successor_credential_id (and the
// lineage across cleaned-up credentials), so the plan stays empty, and destroy deletes the current credential.
type EntraCredentialResource struct{ client *mazevault.Client }

// EntraCredentialModel is the Terraform state of mazevault_entra_credential.
type EntraCredentialModel struct {
	ID                types.String `tfsdk:"id"`
	OriginalID        types.String `tfsdk:"original_id"`
	AppRegistrationID types.String `tfsdk:"app_registration_id"`
	DisplayName       types.String `tfsdk:"display_name"`
	ValidityDays      types.Int64  `tfsdk:"validity_days"`
	MarkAppManaged    types.Bool   `tfsdk:"mark_app_managed"`
	KeyID             types.String `tfsdk:"key_id"`
	EndDate           types.String `tfsdk:"end_date"`
	Status            types.String `tfsdk:"status"`
	LineageID         types.String `tfsdk:"lineage_id"`
}

func (r *EntraCredentialResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_entra_credential"
}

func (r *EntraCredentialResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Creates a client secret on a Microsoft Entra ID application registration that a project Entra " +
			"integration synchronised (see `mazevault_entra_integration_scope` and `data.mazevault_entra_app_registration`). " +
			"MazeVault generates the secret in Entra and keeps the value encrypted; it is never returned to Terraform. The new " +
			"secret becomes the application's primary credential in MazeVault, so `mazevault_entra_rotation_config` can rotate it. " +
			"A rotation replaces the credential by a successor with a new `id`: a refresh follows it (the plan stays empty) and " +
			"destroy deletes the current credential in Entra ID and MazeVault. Predecessors still in their grace period are " +
			"removed by MazeVault when the grace period ends. Create and destroy call Microsoft Graph under the Entra ID " +
			"identity of the API token's owner (On-Behalf-Of): the owner needs a valid Entra ID sign-in, otherwise the API " +
			"answers `403` `ENTRA_SIGN_IN_REQUIRED`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				MarkdownDescription: "MazeVault ID of the current credential. A refresh after a rotation sets it to the successor, " +
					"so `credential_id = mazevault_entra_credential.x.id` follows the rotation.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"original_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "MazeVault ID of the credential this resource created (or imported); it does not change on rotation.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"lineage_id": schema.StringAttribute{
				Computed: true,
				MarkdownDescription: "Rotation lineage of the credential: the MazeVault ID of the first credential of its rotation chain, " +
					"which every successor carries. A refresh finds the current credential through it even when the credentials " +
					"in between were cleaned up after their grace period.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"app_registration_id": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "MazeVault ID of the application registration (`data.mazevault_entra_app_registration.<name>.id`, " +
					"not the Entra application ID). Changing it forces a new credential.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"display_name": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "Description of the secret in Entra ID. It describes the secret this resource created: a rotation " +
					"names the successor after it (`<name>-rotated-<time>`, `<name>-staged-<time>`), which is not a change. An import " +
					"reads it without those suffixes. Changing it forces a new credential.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"validity_days": schema.Int64Attribute{
				Optional: true,
				MarkdownDescription: "Lifetime of the secret in days; the backend uses one year when omitted (or not positive). Rotations set the " +
					"lifetime of the successors themselves. Changing it forces a new credential; setting it where the state has none " +
					"(after an import) only records it.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplaceIf(replaceUnlessStateNullInt64,
					"Changing it forces a new credential, setting it after an import does not.", "Changing it forces a new credential, setting it after an import does not.")},
			},
			"mark_app_managed": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				MarkdownDescription: "Mark the application registration as managed by MazeVault before the secret is created " +
					"(`POST /entra/apps/{id}/mark-managed`). Rotation preflight blocks every rotation of an application that synchronisation " +
					"discovered but nobody opted in. One-way: the backend cannot unmark an application, so setting it back to `false` or " +
					"destroying the resource leaves the application managed. Defaults to `false`.",
			},
			"key_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Entra key ID of the current secret.",
			},
			"end_date": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "RFC 3339 expiry of the current secret.",
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "MazeVault status of the current secret (`active`, `pending_verification`, ...).",
			},
		},
	}
}

func (r *EntraCredentialResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*mazevault.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *mazevault.Client, got: %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *EntraCredentialResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data EntraCredentialModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	appID := data.AppRegistrationID.ValueString()
	if data.MarkAppManaged.ValueBool() {
		if _, err := r.client.MarkEntraAppManaged(appID); err != nil {
			resp.Diagnostics.AddError("Mark Entra Application Managed Error", fmt.Sprintf("Unable to mark application registration %s as managed: %s", appID, err))
			return
		}
	}
	cred, err := r.client.AddEntraCredential(appID, &mazevault.AddEntraCredentialRequest{
		CredentialType: "client_secret",
		DisplayName:    data.DisplayName.ValueString(),
		ValidityDays:   int(data.ValidityDays.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Create Entra Credential Error", fmt.Sprintf("Unable to create a client secret on application registration %s: %s", appID, err))
		return
	}
	data.ID = types.StringValue(cred.ID)
	data.OriginalID = types.StringValue(cred.ID)
	data.LineageID = types.StringValue(cred.ID) // the backend may not answer one: a created credential starts its lineage
	applyEntraCredential(&data, cred)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *EntraCredentialResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data EntraCredentialModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	prior := data.ID.ValueString()
	cred, err := r.client.ResolveCurrentEntraCredential(data.AppRegistrationID.ValueString(), prior, data.LineageID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read Entra Credential Error", err.Error())
		return
	}
	if data.OriginalID.IsNull() || data.OriginalID.IsUnknown() || data.OriginalID.ValueString() == "" {
		data.OriginalID = types.StringValue(prior)
	}
	data.ID = types.StringValue(cred.ID)
	if data.DisplayName.IsNull() || data.DisplayName.ValueString() == "" {
		// import: the name the lineage started with, as the configuration has it
		data.DisplayName = types.StringValue(rotationBaseName(cred.DisplayName))
	}
	// validity_days stays as the state has it: the backend does not answer it, so after an import it is null and the
	// configuration records it without a replacement (replaceUnlessStateNullInt64).
	applyEntraCredential(&data, cred)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Update is reached for mark_app_managed, and for validity_days set after an import (it only describes how the
// credential was created, so it is recorded); any other change forces a new credential.
func (r *EntraCredentialResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, prior EntraCredentialModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	switch {
	case data.MarkAppManaged.ValueBool() && !prior.MarkAppManaged.ValueBool():
		if _, err := r.client.MarkEntraAppManaged(data.AppRegistrationID.ValueString()); err != nil {
			resp.Diagnostics.AddError("Mark Entra Application Managed Error", err.Error())
			return
		}
	case !data.MarkAppManaged.ValueBool() && prior.MarkAppManaged.ValueBool():
		resp.Diagnostics.AddWarning("Application stays managed by MazeVault",
			fmt.Sprintf("The backend cannot unmark application registration %s; it stays managed by MazeVault.", data.AppRegistrationID.ValueString()))
	}
	data.ID, data.OriginalID, data.KeyID, data.EndDate, data.Status = prior.ID, prior.OriginalID, prior.KeyID, prior.EndDate, prior.Status
	data.LineageID = prior.LineageID
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Delete removes the current credential of the lineage from Entra ID and MazeVault; mark_app_managed stays (the
// backend cannot unmark an application).
func (r *EntraCredentialResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data EntraCredentialModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := data.ID.ValueString()
	cred, err := r.client.ResolveCurrentEntraCredential(data.AppRegistrationID.ValueString(), id, data.LineageID.ValueString())
	if mazevault.IsNotFoundError(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Delete Entra Credential Error", err.Error())
		return
	}
	if err := ignoreNotFound(r.client.DeleteEntraCredential(cred.ID)); err != nil {
		resp.Diagnostics.AddError("Delete Entra Credential Error", fmt.Sprintf("Unable to delete credential %s: %s", cred.ID, err))
	}
}

// ImportState: "<app_registration_id>/<credential_id>".
func (r *EntraCredentialResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := splitImportID(req.ID)
	if parts == nil {
		resp.Diagnostics.AddError("Import Error", "Import ID must be in the format \"<app_registration_id>/<credential_id>\"")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("app_registration_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("mark_app_managed"), false)...)
}

// applyEntraCredential stores the server-owned attributes of the current credential.
func applyEntraCredential(data *EntraCredentialModel, cred *mazevault.EntraCredential) {
	data.KeyID = types.StringValue(cred.KeyID)
	data.Status = types.StringValue(cred.Status)
	data.LineageID = keepIfEmpty(data.LineageID, cred.LineageID)
	data.EndDate = types.StringValue("")
	if !cred.EndDate.IsZero() {
		data.EndDate = types.StringValue(cred.EndDate.UTC().Format(time.RFC3339))
	}
}

// replaceUnlessStateNullInt64 forces a new credential when validity_days changes. After an import the state has none
// (the backend does not answer the lifetime a credential was created with): the configured value is recorded in
// place, so adopting an existing secret never deletes it.
func replaceUnlessStateNullInt64(_ context.Context, req planmodifier.Int64Request, resp *int64planmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !req.StateValue.IsNull()
}

// rotationSuffix is what a rotation appends to the display name of the credential it replaces (entra_service_rotation.go
// "%s-rotated-%s", entra_service_staged.go "%s-staged-%s", time 20060102-150405); every rotation appends one more.
var rotationSuffix = regexp.MustCompile(`(-(rotated|staged)-\d{8}-\d{6})+$`)

// rotationBaseName is the display name a rotation lineage started with.
func rotationBaseName(name string) string {
	return rotationSuffix.ReplaceAllString(name, "")
}
