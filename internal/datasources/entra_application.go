package datasources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ datasource.DataSource = &EntraApplicationDataSource{}

// NewEntraApplicationDataSource returns the mazevault_entra_application data source.
func NewEntraApplicationDataSource() datasource.DataSource { return &EntraApplicationDataSource{} }

// EntraApplicationDataSource finds an application registration in the Entra directory by its display name, through
// the backend (POST /entra/projects/:id/scope-preview with the backend's own managed identity, or with the client
// credentials given here where the backend has none: a local stack, a review environment). It answers what
// mazevault_entra_integration_scope needs to select the application; the MazeVault record of the application exists
// only after that selection was synchronised (data.mazevault_entra_app_registration).
type EntraApplicationDataSource struct{ client *mazevault.Client }

// EntraApplicationDataModel is the state of mazevault_entra_application.
type EntraApplicationDataModel struct {
	ProjectID    types.String `tfsdk:"project_id"`
	DisplayName  types.String `tfsdk:"display_name"`
	TenantID     types.String `tfsdk:"tenant_id"`
	ClientID     types.String `tfsdk:"client_id"`
	ClientSecret types.String `tfsdk:"client_secret"`
	ID           types.String `tfsdk:"id"`
	AppID        types.String `tfsdk:"app_id"`
	ObjectID     types.String `tfsdk:"object_id"`
}

// entraPreviewPageSize is the backend's largest scope-preview page (maxEntraPreviewPageSize); maxEntraPreviewPages
// bounds the walk over a prefix that matches very many applications.
const (
	entraPreviewPageSize = 100
	maxEntraPreviewPages = 50
)

func (d *EntraApplicationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_entra_application"
}

func (d *EntraApplicationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Finds an application registration in the Microsoft Entra ID directory by its exact display name. " +
			"The MazeVault backend searches Entra with its own managed (or workload) identity, which needs `Application.Read.All` " +
			"on Microsoft Graph. Use the result in `mazevault_entra_integration_scope.selected_apps`; once the scope is " +
			"synchronised, `data.mazevault_entra_app_registration` (with this `app_id`) gives the MazeVault application " +
			"registration ID that `mazevault_entra_credential` takes. The lookup fails when no application or more than one " +
			"has the display name.",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{Required: true,
				MarkdownDescription: "Project whose Entra integration will select the application (the caller needs `entra:read` in it)."},
			"display_name": schema.StringAttribute{Required: true,
				MarkdownDescription: "Exact display name of the application registration (case-sensitive)."},
			"tenant_id": schema.StringAttribute{Optional: true, Computed: true,
				MarkdownDescription: "Entra tenant ID. Sent with the lookup when set; read back from Entra otherwise. Required with `client_secret`."},
			"client_id": schema.StringAttribute{Optional: true,
				MarkdownDescription: "Client ID of a service principal (Graph `Application.Read.All`) the backend searches with instead of its managed identity — for an instance without one. Set together with `client_secret` and `tenant_id`."},
			"client_secret": schema.StringAttribute{Optional: true, Sensitive: true,
				MarkdownDescription: "Client secret of `client_id`. Sent to the backend for the lookup only (never stored by it); as an argument of a data source it is kept in the Terraform state, marked sensitive."},
			"id":        schema.StringAttribute{Computed: true, MarkdownDescription: "Equals `object_id`."},
			"app_id":    schema.StringAttribute{Computed: true, MarkdownDescription: "Application (client) ID."},
			"object_id": schema.StringAttribute{Computed: true, MarkdownDescription: "Object ID of the application registration."},
		},
	}
}

func (d *EntraApplicationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*mazevault.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected *mazevault.Client, got: %T", req.ProviderData))
		return
	}
	d.client = c
}

func (d *EntraApplicationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data EntraApplicationDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, name := data.ProjectID.ValueString(), strings.TrimSpace(data.DisplayName.ValueString())
	project, err := d.client.GetProject(projectID)
	if err != nil {
		resp.Diagnostics.AddError("Read Project Error", fmt.Sprintf("Unable to read project %s: %s", projectID, err))
		return
	}
	// The backend binds environment as required but does not use it for the lookup.
	environment := project.DefaultEnvironment
	if environment == "" {
		environment = "production"
	}
	authMethod := "managed_identity"
	config := map[string]interface{}{"auth_method": authMethod}
	if secret := data.ClientSecret.ValueString(); secret != "" || data.ClientID.ValueString() != "" {
		if secret == "" || data.ClientID.ValueString() == "" || data.TenantID.ValueString() == "" {
			resp.Diagnostics.AddError("Incomplete Entra Credentials", "client_id, client_secret and tenant_id are set together (or none of them: the backend's managed identity).")
			return
		}
		authMethod = "client_secret"
		config = map[string]interface{}{"auth_method": authMethod, "client_id": data.ClientID.ValueString(), "client_secret": secret}
	}
	if tenant := data.TenantID.ValueString(); tenant != "" {
		config["tenant_id"] = tenant
	}

	var matches []mazevault.EntraSelectableApp
	var near []string
	tenant := data.TenantID.ValueString()
	for page, seen := 1, 0; ; page++ {
		preview, err := d.client.PreviewEntraScope(projectID, &mazevault.EntraScopePreviewRequest{
			Environment:          environment,
			BackgroundAuthMethod: authMethod,
			Config:               config,
			Search:               name, // Graph: startswith(displayName, ...)
			Page:                 page,
			PageSize:             entraPreviewPageSize,
		})
		if err != nil {
			resp.Diagnostics.AddError("Entra Lookup Error", fmt.Sprintf("Unable to search Entra for %q: %s", name, err))
			return
		}
		if tenant == "" {
			tenant = preview.TenantID
		}
		for _, app := range preview.Items {
			if app.DisplayName == name {
				matches = append(matches, app)
			} else if len(near) < 5 {
				near = append(near, app.DisplayName)
			}
		}
		seen += len(preview.Items)
		if len(preview.Items) == 0 || seen >= preview.TotalCount || page >= maxEntraPreviewPages {
			break
		}
	}
	switch len(matches) {
	case 0:
		hint := ""
		if len(near) > 0 {
			hint = " Applications starting with that name: " + strings.Join(near, ", ") + "."
		}
		resp.Diagnostics.AddError("Entra Application Not Found",
			fmt.Sprintf("No application registration named %q is visible to the MazeVault backend's identity.%s", name, hint))
		return
	case 1:
	default:
		ids := make([]string, 0, len(matches))
		for _, m := range matches {
			ids = append(ids, m.AppID)
		}
		resp.Diagnostics.AddError("Ambiguous Entra Application",
			fmt.Sprintf("%d application registrations are named %q (app IDs %s); select the application by app_id with "+
				"mazevault_entra_integration_scope instead.", len(matches), name, strings.Join(ids, ", ")))
		return
	}
	app := matches[0]
	if app.TenantID != "" {
		tenant = app.TenantID
	}
	data.ID = types.StringValue(app.ObjectID)
	data.AppID = types.StringValue(app.AppID)
	data.ObjectID = types.StringValue(app.ObjectID)
	if data.TenantID.IsNull() || data.TenantID.IsUnknown() {
		data.TenantID = types.StringValue(tenant)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
