package resources

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &RoleResource{}
var _ resource.ResourceWithImportState = &RoleResource{}
var _ resource.ResourceWithModifyPlan = &RoleResource{}

func NewRoleResource() resource.Resource {
	return &RoleResource{}
}

type RoleResource struct {
	client *mazevault.Client
}

type RoleResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	DisplayName types.String `tfsdk:"display_name"`
	Description types.String `tfsdk:"description"`
	Permissions types.List   `tfsdk:"permissions"`
}

func (r *RoleResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role"
}

func (r *RoleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a MazeVault RBAC role with a set of permissions. Note: roles cannot be deleted via the API; removing this resource removes it from Terraform state only.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the role.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Machine-readable name (e.g. `read-only`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"display_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Human-readable display name. The API cannot change a role: changing it while keeping `name` fails at plan time.",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Optional description of the role's purpose. Changing it while keeping `name` fails at plan time.",
			},
			"permissions": schema.ListAttribute{
				ElementType:         types.StringType,
				Required:            true,
				MarkdownDescription: "List of permission strings granted by this role. Changing it while keeping `name` fails at plan time.",
			},
		},
	}
}

func (r *RoleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *RoleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data RoleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var permissions []string
	resp.Diagnostics.Append(data.Permissions.ElementsAs(ctx, &permissions, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	role, err := r.client.CreateRole(&mazevault.CreateRoleRequest{
		Name:        data.Name.ValueString(),
		DisplayName: data.DisplayName.ValueString(),
		Description: data.Description.ValueString(),
		Permissions: permissions,
	})
	if err != nil {
		// Only attempt state-adoption if the backend signals a conflict (409, or the 400 "role already exists").
		// Any other error (5xx, auth failure, network) is a real failure and must
		// propagate so the operator is not silently surprised.
		if isRoleConflict(err) {
			all, listErr := r.client.ListRoles()
			if listErr != nil {
				resp.Diagnostics.AddError("Create Role Error", fmt.Sprintf("Unable to create role: %s", err))
				return
			}
			for _, existing := range all {
				if existing.Name == data.Name.ValueString() {
					// The API cannot change a role, so adopting one that differs would report a change that never happened.
					if existing.DisplayName != data.DisplayName.ValueString() || existing.Description != data.Description.ValueString() ||
						!slices.Equal(existing.Permissions, permissions) {
						resp.Diagnostics.AddError("Create Role Error", fmt.Sprintf("Role %q already exists with a different display_name, "+
							"description or permissions, and the MazeVault API cannot change a role. Change it in MazeVault or use another name.", existing.Name))
						return
					}
					data.ID = types.StringValue(existing.ID)
					resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
					return
				}
			}
		}
		resp.Diagnostics.AddError("Create Role Error", fmt.Sprintf("Unable to create role: %s", err))
		return
	}

	data.ID = types.StringValue(role.ID)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *RoleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data RoleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The MazeVault API exposes only GET /rbac/roles (list); there is no
	// GET /rbac/roles/:id endpoint. We list all roles and find by ID.
	roles, err := r.client.ListRoles()
	if err != nil {
		resp.Diagnostics.AddError("Read Role Error", fmt.Sprintf("Unable to list roles: %s", err))
		return
	}
	var found *mazevault.Role
	for i := range roles {
		if roles[i].ID == data.ID.ValueString() {
			found = &roles[i]
			break
		}
	}
	if found == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	data.Name = types.StringValue(found.Name)
	data.DisplayName = types.StringValue(found.DisplayName)
	// An unset description comes back as "", and older provider versions stored that "". Keep it null so an unchanged
	// configuration plans nothing. shortcut: a configured description = "" shows as a diff on every plan; nobody sets it.
	if found.Description == "" && (data.Description.IsNull() || data.Description.ValueString() == "") {
		data.Description = types.StringNull()
	} else {
		data.Description = types.StringValue(found.Description)
	}

	permsList, diags := types.ListValueFrom(ctx, types.StringType, found.Permissions)
	resp.Diagnostics.Append(diags...)
	data.Permissions = permsList

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// ModifyPlan rejects changes the API cannot make. A replacement is no answer either: the role cannot be deleted, so a
// new one with the same name collides with it, and its dependents (group mappings, role assignments) would be replaced.
func (r *RoleResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var state, plan RoleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if !resp.Diagnostics.HasError() {
		rejectRoleChange(plan, state, &resp.Diagnostics)
	}
}

// Update is reached only when a value was unknown at plan time; it fails if that value turned out to be a change.
func (r *RoleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan RoleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if rejectRoleChange(plan, state, &resp.Diagnostics); !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	}
}

// emptyAsNull: the backend stores no description as "", so "" and null are the same description.
func emptyAsNull(v types.String) types.String {
	if v.ValueString() == "" && !v.IsUnknown() {
		return types.StringNull()
	}
	return v
}

func rejectRoleChange(plan, state RoleResourceModel, diags *diag.Diagnostics) {
	if !plan.Name.Equal(state.Name) {
		return // a new name re-creates the role
	}
	for _, a := range []struct {
		name           string
		planned, prior attr.Value
	}{{"display_name", plan.DisplayName, state.DisplayName}, {"description", emptyAsNull(plan.Description), emptyAsNull(state.Description)},
		{"permissions", plan.Permissions, state.Permissions}} {
		if !a.planned.IsUnknown() && !a.planned.Equal(a.prior) {
			diags.AddAttributeError(path.Root(a.name), "Role cannot be changed",
				"The MazeVault API cannot change a role. Change it in MazeVault (and here to match), or give it a new name, which creates a new role.")
		}
	}
}

func (r *RoleResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// The MazeVault API does not expose a role-delete endpoint.
	// Removing from Terraform state only; the role remains in MazeVault.
}

// ImportState implements resource.ResourceWithImportState.
func (r *RoleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// isRoleConflict decides by the status: the error text carries a request ID, which can contain "409".
func isRoleConflict(err error) bool {
	var apiErr *mazevault.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.StatusCode == 409 || (apiErr.StatusCode == 400 && strings.Contains(apiErr.Message, "already exists"))
}
