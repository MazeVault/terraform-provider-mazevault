package resources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &GroupMappingResource{}
var _ resource.ResourceWithImportState = &GroupMappingResource{}

func NewGroupMappingResource() resource.Resource {
	return &GroupMappingResource{}
}

type GroupMappingResource struct {
	client *mazevault.Client
}

type GroupMappingResourceModel struct {
	ID         types.String `tfsdk:"id"`
	ProviderID types.String `tfsdk:"provider_id"`
	GroupName  types.String `tfsdk:"group_name"`
	RoleID     types.String `tfsdk:"role_id"`
}

func (r *GroupMappingResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_group_mapping"
}

func (r *GroupMappingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Maps an identity provider group to a MazeVault RBAC role.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the group mapping.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"provider_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the identity provider the group belongs to (required by the backend). Changing it re-creates the mapping; setting it on a state that has none (older provider versions) does not.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(providerIDChanged,
					"Replace when provider_id changes from a known value.", "Replace when `provider_id` changes from a known value.")},
			},
			"group_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "External identifier of the identity provider group (e.g. Entra ID group object ID or LDAP CN), sent as `group_external_id` and `group_display_name`. Changing it re-creates the mapping.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"role_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the MazeVault RBAC role to assign to the group. Changing it re-creates the mapping.",
				PlanModifiers:       replaceIfIDChanged,
			},
		},
	}
}

func (r *GroupMappingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *GroupMappingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data GroupMappingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mapping, err := r.client.CreateGroupMapping(&mazevault.CreateGroupMappingRequest{
		ProviderID:       data.ProviderID.ValueString(),
		GroupExternalID:  data.GroupName.ValueString(),
		GroupDisplayName: data.GroupName.ValueString(),
		RoleID:           data.RoleID.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Create Group Mapping Error", fmt.Sprintf("Unable to create group mapping: %s", err))
		return
	}

	data.ID = types.StringValue(mapping.ID)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *GroupMappingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data GroupMappingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	mapping, err := r.client.GetGroupMapping(data.ID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read Group Mapping Error", fmt.Sprintf("Unable to read group mapping: %s", err))
		return
	}
	if mapping == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	// Entra IDs are UUIDs the backend may return in another case: keep the configured spelling when equal.
	data.GroupName = sameFold(data.GroupName, mapping.GroupExternalID)
	if mapping.ProviderID != "" {
		data.ProviderID = sameFold(data.ProviderID, mapping.ProviderID)
	}
	data.RoleID = sameFold(data.RoleID, mapping.RoleID)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *GroupMappingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Every attribute forces replacement; the only in-place change is provider_id filled in on a state that had none
	// (see providerIDChanged), which is already the backend's value, so the plan is the new state.
	var plan GroupMappingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// providerIDChanged replaces the mapping only when a known provider_id changes; a null one (state from an older
// provider version) is filled in without destroying the mapping.
func providerIDChanged(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !req.StateValue.IsNull() && !strings.EqualFold(req.StateValue.ValueString(), req.PlanValue.ValueString())
}

// replaceIfIDChanged forces replacement when an ID changes, but not when only its letter case does (states written by
// older provider versions hold the backend's lower-case spelling).
var replaceIfIDChanged = []planmodifier.String{stringplanmodifier.RequiresReplaceIf(
	func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
		resp.RequiresReplace = req.PlanValue.IsUnknown() || !strings.EqualFold(req.StateValue.ValueString(), req.PlanValue.ValueString())
	}, "Replace when the ID changes (ignoring letter case).", "Replace when the ID changes (ignoring letter case).")}

// sameFold returns the current value when it equals remote ignoring case, else remote.
func sameFold(current types.String, remote string) types.String {
	if !current.IsNull() && strings.EqualFold(current.ValueString(), remote) {
		return current
	}
	return types.StringValue(remote)
}

func (r *GroupMappingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data GroupMappingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := ignoreNotFound(r.client.DeleteGroupMapping(data.ID.ValueString())); err != nil {
		resp.Diagnostics.AddError("Delete Group Mapping Error", fmt.Sprintf("Unable to delete group mapping: %s", err))
		return
	}
}

// ImportState implements resource.ResourceWithImportState.
func (r *GroupMappingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
