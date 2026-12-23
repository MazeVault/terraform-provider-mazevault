package resources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &SecretLinkResource{}

// secretLinkImmutable: the backend has no update route for secret links.
var secretLinkImmutable = []planmodifier.String{stringplanmodifier.RequiresReplace()}

func NewSecretLinkResource() resource.Resource { return &SecretLinkResource{} }

type SecretLinkResource struct{ client *mazevault.Client }

type SecretLinkModel struct {
	ID            types.String `tfsdk:"id"`
	SecretID      types.String `tfsdk:"secret_id"`
	IntegrationID types.String `tfsdk:"integration_id"`
	DatabaseUser  types.String `tfsdk:"database_username"`
	TargetPath    types.String `tfsdk:"target_path"`
	FileFormat    types.String `tfsdk:"file_format"`
	SecretKey     types.String `tfsdk:"secret_key"`
	VariableName  types.String `tfsdk:"variable_name"`
	Environment   types.String `tfsdk:"environment"`
	Database      types.String `tfsdk:"database"`
}

func (r *SecretLinkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret_link"
}

func (r *SecretLinkResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Links a secret to an integration (database/agent/devops). The API cannot update a link, so changing any attribute re-creates it.",
		Attributes: map[string]schema.Attribute{
			"id":                schema.StringAttribute{Computed: true},
			"secret_id":         schema.StringAttribute{Required: true, PlanModifiers: secretLinkImmutable},
			"integration_id":    schema.StringAttribute{Required: true, PlanModifiers: secretLinkImmutable},
			"database_username": schema.StringAttribute{Optional: true, PlanModifiers: secretLinkImmutable},
			"target_path":       schema.StringAttribute{Optional: true, PlanModifiers: secretLinkImmutable},
			"file_format":       schema.StringAttribute{Optional: true, PlanModifiers: secretLinkImmutable},
			"secret_key":        schema.StringAttribute{Optional: true, PlanModifiers: secretLinkImmutable},
			"variable_name":     schema.StringAttribute{Optional: true, PlanModifiers: secretLinkImmutable},
			"environment":       schema.StringAttribute{Optional: true, PlanModifiers: secretLinkImmutable},
			"database": schema.StringAttribute{
				Optional:      true,
				PlanModifiers: secretLinkImmutable,
				Description:   "The database the MongoDB user database_username is defined in. Required for a link to a MongoDB integration (the API refuses the link without it); other integrations ignore it.",
			},
		},
	}
}

func (r *SecretLinkResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*mazevault.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *mazevault.Client, got: %T", req.ProviderData))
		return
	}
	r.client = client
}

func (r *SecretLinkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data SecretLinkModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	payload := map[string]interface{}{
		"integration_id": data.IntegrationID.ValueString(),
	}
	set := func(k string, v types.String) {
		if !v.IsNull() && v.ValueString() != "" {
			payload[k] = v.ValueString()
		}
	}
	set("database_username", data.DatabaseUser)
	set("target_path", data.TargetPath)
	set("file_format", data.FileFormat)
	set("secret_key", data.SecretKey)
	set("variable_name", data.VariableName)
	set("environment", data.Environment)
	set("database", data.Database)
	created, err := r.client.CreateSecretLink(data.SecretID.ValueString(), payload)
	if err != nil {
		resp.Diagnostics.AddError("Create Secret Link Error", err.Error())
		return
	}
	data.ID = types.StringValue(created.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SecretLinkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data SecretLinkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	links, err := r.client.ListSecretLinks(data.SecretID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read Secret Link Error", err.Error())
		return
	}
	for _, l := range links {
		if l.ID == data.ID.ValueString() {
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}
	// Not found — remove from state so Terraform plans a recreate.
	resp.State.RemoveResource(ctx)
}

func (r *SecretLinkResource) Update(_ context.Context, _ resource.UpdateRequest, _ *resource.UpdateResponse) {
	// The backend has no update route; every attribute uses RequiresReplace, so Terraform never calls Update.
}

func (r *SecretLinkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data SecretLinkModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := ignoreNotFound(r.client.DeleteSecretLink(data.SecretID.ValueString(), data.ID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Delete Secret Link Error", err.Error())
		return
	}
}
