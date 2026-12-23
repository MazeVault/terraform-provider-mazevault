package resources

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &UserResource{}
var _ resource.ResourceWithImportState = &UserResource{}

func NewUserResource() resource.Resource { return &UserResource{} }

type UserResource struct{ client *mazevault.Client }

type UserModel struct {
	ID             types.String `tfsdk:"id"`
	Email          types.String `tfsdk:"email"`
	FullName       types.String `tfsdk:"full_name"`
	Role           types.String `tfsdk:"role"`
	Password       types.String `tfsdk:"password"`
	OrganizationID types.String `tfsdk:"organization_id"`
}

// emptyOrganization reports an organization_id set to "": it has no meaning (omit the attribute instead).
func emptyOrganization(v types.String) bool {
	return !v.IsNull() && !v.IsUnknown() && v.ValueString() == ""
}

// organizationOf is the user's organization in state: the first (in version 1 the only) one, null for an instance user.
func organizationOf(ids []string) types.String {
	if len(ids) == 0 {
		return types.StringNull()
	}
	return types.StringValue(ids[0])
}

func (r *UserResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (r *UserResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a MazeVault user account.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the user.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"email": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Email address (login credential). The backend stores it in lower case; a change of letter case only does not replace the user.",
				PlanModifiers:       replaceIfIDChanged,
			},
			"full_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Full display name of the user.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"role": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Initial role assignment (`admin`, `member`, `viewer`). Omitted, the backend assigns `viewer`; removing it from the configuration keeps the current role.",
				PlanModifiers:       append([]planmodifier.String{stringplanmodifier.UseStateForUnknown()}, replaceIfValueChanged...),
			},
			"organization_id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Organization the user belongs to. Omitted at creation, the backend uses the only organization where the provider token holds `role:write` (a token with a global role creates an instance user without an organization; an API token bound to an organization creates the user in its organization). A change moves the user (needs `role:write` globally; the user must hold no role assignment in the organization it leaves); removing it from the configuration keeps the current organization.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"password": schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				MarkdownDescription: "Password the provider sets when it activates the user: the backend creates local users without a password and returns a one-time activation link. If activation fails, the provider deletes the just-created user.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *UserResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *UserResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data UserModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if emptyOrganization(data.OrganizationID) {
		resp.Diagnostics.AddError("Create User Error", "organization_id must not be empty: name an organization or omit the attribute")
		return
	}
	created, err := r.client.CreateUser(&mazevault.CreateUserRequest{
		Email:    data.Email.ValueString(),
		FullName: data.FullName.ValueString(),
		Role:     data.Role.ValueString(),
		// Unknown (omitted) sends "": the backend picks the organization.
		OrganizationID: data.OrganizationID.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Create User Error", fmt.Sprintf("Unable to create user: %s", err))
		return
	}
	// The backend creates the user without a password (A19); the provider activates it with `password`. A user that
	// could not be activated is deleted, so the next apply does not hit "email already exists".
	token, err := mazevault.ActivationToken(created.ActivationURL)
	if err == nil {
		err = r.client.ActivateUser(token, data.Password.ValueString())
	}
	if err != nil {
		if derr := ignoreNotFound(r.client.DeleteUser(created.ID)); derr != nil {
			resp.Diagnostics.AddError("Create User Error", fmt.Sprintf("Unable to activate user %s: %s; deleting the unactivated user also failed: %s", created.Email, err, derr))
			return
		}
		resp.Diagnostics.AddError("Create User Error", fmt.Sprintf("Unable to activate user %s: %s", created.Email, err))
		return
	}
	data.ID = types.StringValue(created.ID)
	data.Role = applyDefaulted(data.Role, created.Role, "viewer")
	data.OrganizationID = organizationOf(created.OrganizationIDs)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *UserResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data UserModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	users, err := r.client.ListUsers()
	if err != nil {
		resp.Diagnostics.AddError("Read User Error", fmt.Sprintf("Unable to list users: %s", err))
		return
	}
	for _, u := range users {
		if u.ID == data.ID.ValueString() {
			data.Email = sameFold(data.Email, u.Email)
			data.FullName = types.StringValue(u.FullName)
			data.OrganizationID = organizationOf(u.OrganizationIDs)
			role, err := r.globalRole(u, data.Role.ValueString())
			if err != nil {
				resp.Diagnostics.AddError("Read User Error", fmt.Sprintf("Unable to determine the global role of user %s: %s. "+
					"The provider token needs permission to list role assignments and roles; without them the backend's role summary "+
					"(which includes project-scoped assignments) would plan a replacement of the user.", u.Email, err))
				return
			}
			data.Role = readDefaulted(data.Role, role, "viewer")
			// password is write-only; preserve from state
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

// globalRole returns the name of the user's global (unscoped), unexpired role assignment — what `role` set at
// creation. users.role is the backend's summary over ALL assignments (a project-scoped
// secret_manager turns it into "secret_manager"); reading that back would replace the user on
// every refresh after a mazevault_user_role. The summary is used only when no assignment is global or
// the backend has no assignments endpoint (404: an older release). Any other failure to list the
// assignments or roles is returned: silently falling back to the summary would plan the very
// replacement this derivation avoids. Several global roles: the one the state holds wins, then the
// summary, then the first.
func (r *UserResource) globalRole(u mazevault.User, prior string) (string, error) {
	assignments, err := r.client.GetUserRoles(u.ID)
	if mazevault.IsNotFoundError(err) {
		return u.Role, nil
	}
	if err != nil {
		return "", fmt.Errorf("listing role assignments: %w", err)
	}
	now := time.Now()
	var globalRoleIDs []string
	for _, a := range assignments {
		// The backend lists expired assignments too; like its permission engine, they no longer grant the role.
		if a.IsGlobal() && (a.ExpiresAt == nil || a.ExpiresAt.After(now)) {
			globalRoleIDs = append(globalRoleIDs, a.RoleID)
		}
	}
	if len(globalRoleIDs) == 0 {
		return u.Role, nil
	}
	globalNames, err := roleNamesOf(r.client).lookup(r.client, globalRoleIDs)
	if err != nil {
		return "", fmt.Errorf("listing roles: %w", err)
	}
	switch {
	case len(globalNames) == 0:
		return u.Role, nil
	case len(globalNames) == 1:
		return globalNames[0], nil
	}
	for _, want := range []string{prior, u.Role} {
		for _, n := range globalNames {
			if n == want {
				return n, nil
			}
		}
	}
	return globalNames[0], nil
}

// roleNameCaches holds one roleNameCache per configured client, i.e. per provider instance (one Terraform run): the
// framework builds a new resource value for every call, so the cache cannot live on UserResource.
var roleNameCaches sync.Map // *mazevault.Client -> *roleNameCache

// roleNameCache maps role ids to names. The role list is the same for every user, so it is fetched once and not on
// every mazevault_user refresh; an id it does not hold (a role created since) fetches it again.
type roleNameCache struct {
	mu    sync.Mutex // also serialises the fetch: parallel refreshes wait for one list instead of each fetching it
	names map[string]string
}

func roleNamesOf(c *mazevault.Client) *roleNameCache {
	rc, _ := roleNameCaches.LoadOrStore(c, &roleNameCache{})
	return rc.(*roleNameCache)
}

// lookup returns the names of the roles with the given ids, in order; an id the backend does not list is left out.
func (rc *roleNameCache) lookup(c *mazevault.Client, ids []string) ([]string, error) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	stale := rc.names == nil
	for _, id := range ids {
		if _, ok := rc.names[id]; !ok {
			stale = true
		}
	}
	if stale {
		roles, err := c.ListRoles()
		if err != nil {
			return nil, err
		}
		rc.names = make(map[string]string, len(roles))
		for _, role := range roles {
			rc.names[role.ID] = role.Name
		}
	}
	var out []string
	for _, id := range ids {
		if n := rc.names[id]; n != "" {
			out = append(out, n)
		}
	}
	return out, nil
}

// Update moves the user to another organization; any other change the backend sees as the same value (email letter
// case, null vs ""), as every real change replaces the user, so the plan is stored.
func (r *UserResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state UserModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if emptyOrganization(plan.OrganizationID) {
		resp.Diagnostics.AddError("Update User Error", "organization_id must not be empty: name an organization or omit the attribute")
		return
	}
	if !plan.OrganizationID.IsUnknown() && !plan.OrganizationID.Equal(state.OrganizationID) {
		var orgs []string
		if org := plan.OrganizationID.ValueString(); org != "" {
			orgs = []string{org}
		}
		if err := r.client.SetUserOrganizations(state.ID.ValueString(), orgs); err != nil {
			resp.Diagnostics.AddError("Update User Error", fmt.Sprintf("Unable to change the organization of user %s: %s", state.Email.ValueString(), err))
			return
		}
		plan.OrganizationID = organizationOf(orgs)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *UserResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data UserModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := ignoreNotFound(r.client.DeleteUser(data.ID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Delete User Error", fmt.Sprintf("Unable to delete user: %s", err))
	}
}

// ImportState implements resource.ResourceWithImportState.
func (r *UserResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
