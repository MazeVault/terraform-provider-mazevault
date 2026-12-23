package resources

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &SharedSecretResource{}
var _ resource.ResourceWithImportState = &SharedSecretResource{}

func NewSharedSecretResource() resource.Resource { return &SharedSecretResource{} }

type SharedSecretResource struct{ client *mazevault.Client }

type SharedSecretModel struct {
	ID             types.String `tfsdk:"id"`
	SecretID       types.String `tfsdk:"secret_id"`
	ContentType    types.String `tfsdk:"content_type"`
	RecipientEmail types.String `tfsdk:"recipient_email"`
	TTLHours       types.Int64  `tfsdk:"ttl_hours"`
	MaxViews       types.Int64  `tfsdk:"max_views"`
	ExpiresAt      types.String `tfsdk:"expires_at"`
	ShareURL       types.String `tfsdk:"share_url"`
}

func (r *SharedSecretResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_shared_secret"
}

func (r *SharedSecretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Creates a one-time secret share link. The provider reads the value of the existing secret at create time and hands it to the share (it is not stored in Terraform state); secrets whose value the server cannot read (zero-knowledge, names-only, external) cannot be shared. The value is encrypted and stored temporarily; the share URL can be sent to a recipient to retrieve it once.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique share token.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"secret_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the existing MazeVault secret to share.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"content_type": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "MIME type for the shared content (e.g. `text/plain`, `application/json`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"recipient_email": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Email address of the intended recipient for audit trail purposes.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"ttl_hours": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Time-to-live in hours. After this period the share link expires. Changing it creates a new share link; the old link stays valid until it expires or is claimed.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"max_views": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Maximum number of times the secret can be viewed, at least 1. Defaults to 1. Changing it creates a new share link; the old link stays valid until it expires or is claimed.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
				Validators:          []validator.Int64{AtLeast(1)},
			},
			"expires_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "ISO-8601 expiry timestamp as computed by the backend from `ttl_hours`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"share_url": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "Full URL that can be sent to the recipient to retrieve the secret. Anyone holding it can read the secret, so it is sensitive: Terraform does not print it in plan or apply output (use `nonsensitive()` or `terraform output -raw` to read it).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *SharedSecretResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *SharedSecretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data SharedSecretModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The backend shares the value it is given, so load it here; it is never logged nor stored in state.
	sec, err := r.client.GetSecretByID(data.SecretID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Read Secret Error", fmt.Sprintf("Unable to read secret %s to share it: %s", data.SecretID.ValueString(), err))
		return
	}
	if sec.Value == "" {
		resp.Diagnostics.AddError("Secret Value Not Readable",
			fmt.Sprintf("The value of secret %s cannot be read by the server (zero-knowledge, names-only or external secret), so it cannot be shared by ID.", data.SecretID.ValueString()))
		return
	}
	created, err := r.client.CreateSharedSecret(&mazevault.CreateSharedSecretRequest{
		Value:          sec.Value,
		ContentType:    data.ContentType.ValueString(),
		RecipientEmail: data.RecipientEmail.ValueString(),
		TTLHours:       int(data.TTLHours.ValueInt64()),
		MaxViews:       int(data.MaxViews.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Create Shared Secret Error", fmt.Sprintf("Unable to create shared secret: %s", err))
		return
	}
	data.ID = types.StringValue(created.ID)
	data.ShareURL = types.StringValue(created.ShareURL)
	data.ExpiresAt = types.StringValue(created.ExpiresAt.Format(time.RFC3339))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SharedSecretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data SharedSecretModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	meta, err := r.client.GetSharedSecretMetadata(data.ID.ValueString())
	// a consumed or expired share answers 404
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read shared secret", err.Error())
		return
	}
	if meta == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	data.ExpiresAt = types.StringValue(meta.ExpiresAt.Format(time.RFC3339))
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SharedSecretResource) Update(_ context.Context, _ resource.UpdateRequest, _ *resource.UpdateResponse) {
	// Shared secrets are immutable; changes require destroy + recreate.
}

func (r *SharedSecretResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data SharedSecretModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// 404: the share is already gone (expired, claimed or revoked)
	if err := r.client.DeleteSharedSecret(data.ID.ValueString()); err != nil && !mazevault.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Failed to revoke shared secret", err.Error())
	}
}

// ImportState implements resource.ResourceWithImportState. The share metadata is public and does not name the shared
// secret, so the import ID carries it: "<share_id>/<secret_id>".
func (r *SharedSecretResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := splitImportID(req.ID)
	if parts == nil {
		resp.Diagnostics.AddError("Import Error", "Import ID must be in the format \"<share_id>/<secret_id>\"")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("secret_id"), parts[1])...)
}
