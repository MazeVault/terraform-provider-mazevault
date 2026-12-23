package resources

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ resource.Resource = &EntraIntegrationScopeResource{}
var _ resource.ResourceWithValidateConfig = &EntraIntegrationScopeResource{}
var _ resource.ResourceWithModifyPlan = &EntraIntegrationScopeResource{}
var _ resource.ResourceWithImportState = &EntraIntegrationScopeResource{}

func NewEntraIntegrationScopeResource() resource.Resource { return &EntraIntegrationScopeResource{} }

type EntraIntegrationScopeResource struct{ client *mazevault.Client }

type EntraIntegrationScopeModel struct {
	ID             types.String `tfsdk:"id"`
	IntegrationID  types.String `tfsdk:"integration_id"`
	ProjectID      types.String `tfsdk:"project_id"`
	ScopeMode      types.String `tfsdk:"scope_mode"`
	SyncAfterApply types.Bool   `tfsdk:"sync_after_apply"`
	Synced         types.Bool   `tfsdk:"synced"`
	SelectedApps   types.List   `tfsdk:"selected_apps"`
}

type EntraSelectedAppModel struct {
	AppID       types.String `tfsdk:"app_id"`
	ObjectID    types.String `tfsdk:"object_id"`
	DisplayName types.String `tfsdk:"display_name"`
	TenantID    types.String `tfsdk:"tenant_id"`
	BindingKind types.String `tfsdk:"binding_kind"`
}

var entraSelectedAppAttrTypes = map[string]attr.Type{
	"app_id":       types.StringType,
	"object_id":    types.StringType,
	"display_name": types.StringType,
	"tenant_id":    types.StringType,
	"binding_kind": types.StringType,
}

func (r *EntraIntegrationScopeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_entra_integration_scope"
}

func (r *EntraIntegrationScopeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Selects which Microsoft Entra ID application registrations a project-scoped Entra integration " +
			"(`mazevault_integration` with `provider_name = \"entra_id\"`) manages. In `selected_apps` mode only the listed " +
			"applications are synchronised into the project and become eligible for client-secret lifecycle management; " +
			"an application can be bound to one project at a time. After the scope is written the integration is " +
			"synchronised from Microsoft Graph (see `sync_after_apply`) so that `data.mazevault_entra_app_registration` " +
			"can resolve credential IDs for `mazevault_entra_rotation_config`. Destroying the resource only removes it from " +
			"Terraform state: the backend cannot hold an empty `selected_apps` scope and the provider never widens the scope " +
			"to `legacy_all` implicitly; destroy the integration to drop all bindings. Entra ID itself is never modified.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Equals `integration_id` (one scope per integration).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"integration_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID of the project Entra integration whose scope is managed.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"project_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "ID of the project that owns the integration (resolved by the backend).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"scope_mode": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(mazevault.EntraScopeModeSelectedApps),
				MarkdownDescription: "`selected_apps` (default) manages only `selected_apps`; `legacy_all` manages every application the " +
					"integration identity can see and ignores `selected_apps`.",
			},
			"sync_after_apply": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "Run an application/credential synchronisation from Microsoft Graph after the scope is created or updated. Defaults to `true`.",
			},
			"synced": schema.BoolAttribute{
				Computed: true,
				MarkdownDescription: "`true` once a Microsoft Graph synchronisation succeeded after the last scope change. " +
					"`false` after a failed (or skipped) synchronisation: the scope itself is saved and tracked, and the next apply " +
					"runs the synchronisation again (planned as `synced = false -> (known after apply)`) while `sync_after_apply` is true.",
			},
			"selected_apps": schema.ListNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Applications selected into the project. Required (non-empty) when `scope_mode = \"selected_apps\"`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"app_id": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Entra application (client) ID.",
						},
						"object_id": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Entra object ID of the application registration (or service principal, see `binding_kind`).",
						},
						"display_name": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Display name shown in MazeVault until the first synchronisation refreshes it.",
						},
						"tenant_id": schema.StringAttribute{
							Optional:            true,
							Computed:            true,
							Default:             stringdefault.StaticString(""),
							MarkdownDescription: "Tenant ID; defaults to the integration tenant.",
						},
						"binding_kind": schema.StringAttribute{
							Optional:            true,
							Computed:            true,
							Default:             stringdefault.StaticString(mazevault.EntraBindingKindAppRegistration),
							MarkdownDescription: "`app_registration` (default) or `service_principal`.",
						},
					},
				},
			},
		},
	}
}

func (r *EntraIntegrationScopeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data EntraIntegrationScopeModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	mode := data.ScopeMode.ValueString()
	if !data.ScopeMode.IsNull() && !data.ScopeMode.IsUnknown() && mode != mazevault.EntraScopeModeSelectedApps && mode != mazevault.EntraScopeModeLegacyAll {
		resp.Diagnostics.AddAttributeError(path.Root("scope_mode"), "Invalid scope_mode",
			fmt.Sprintf("%q is not supported; use %q or %q", mode, mazevault.EntraScopeModeSelectedApps, mazevault.EntraScopeModeLegacyAll))
	}
	if mode == mazevault.EntraScopeModeLegacyAll && !data.SelectedApps.IsNull() && !data.SelectedApps.IsUnknown() {
		if apps, diags := r.selectedApps(ctx, data.SelectedApps); !diags.HasError() && len(apps) > 0 {
			resp.Diagnostics.AddAttributeError(path.Root("selected_apps"), "selected_apps not allowed with legacy_all",
				"scope_mode \"legacy_all\" manages every application the integration can see and ignores selected_apps; "+
					"remove selected_apps or use scope_mode \"selected_apps\".")
		}
	}
	if data.SelectedApps.IsNull() || data.SelectedApps.IsUnknown() {
		return
	}
	apps, diags := r.selectedApps(ctx, data.SelectedApps)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	seen := map[string]struct{}{}
	for i, app := range apps {
		if kind := app.BindingKind.ValueString(); !app.BindingKind.IsNull() && !app.BindingKind.IsUnknown() && kind != "" &&
			kind != mazevault.EntraBindingKindAppRegistration && kind != mazevault.EntraBindingKindServicePrincipal {
			resp.Diagnostics.AddAttributeError(path.Root("selected_apps").AtListIndex(i).AtName("binding_kind"), "Invalid binding_kind",
				fmt.Sprintf("%q is not supported; use %q or %q", kind, mazevault.EntraBindingKindAppRegistration, mazevault.EntraBindingKindServicePrincipal))
		}
		// The backend trims these identifiers before storing them, so a padded value would come back
		// different from the configuration ("inconsistent result after apply"); refuse it at plan time.
		for _, id := range []struct {
			name  string
			value types.String
		}{{"app_id", app.AppID}, {"object_id", app.ObjectID}, {"tenant_id", app.TenantID}} {
			if !id.value.IsNull() && !id.value.IsUnknown() && id.value.ValueString() != strings.TrimSpace(id.value.ValueString()) {
				resp.Diagnostics.AddAttributeError(path.Root("selected_apps").AtListIndex(i).AtName(id.name), "Surrounding whitespace",
					fmt.Sprintf("%s %q has leading or trailing whitespace; the backend stores it trimmed.", id.name, id.value.ValueString()))
			}
		}
		if app.AppID.IsUnknown() {
			continue
		}
		key := strings.ToLower(app.AppID.ValueString())
		if _, dup := seen[key]; dup {
			resp.Diagnostics.AddAttributeError(path.Root("selected_apps").AtListIndex(i).AtName("app_id"), "Duplicate application",
				fmt.Sprintf("application %s is listed more than once", app.AppID.ValueString()))
		}
		seen[key] = struct{}{}
	}
}

func (r *EntraIntegrationScopeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *EntraIntegrationScopeResource) selectedApps(ctx context.Context, list types.List) ([]EntraSelectedAppModel, diag.Diagnostics) {
	var apps []EntraSelectedAppModel
	if list.IsNull() || list.IsUnknown() {
		return apps, nil
	}
	diags := list.ElementsAs(ctx, &apps, false)
	return apps, diags
}

func (r *EntraIntegrationScopeResource) buildRequest(ctx context.Context, data EntraIntegrationScopeModel) (*mazevault.EntraIntegrationScopeRequest, diag.Diagnostics) {
	apps, diags := r.selectedApps(ctx, data.SelectedApps)
	if diags.HasError() {
		return nil, diags
	}
	mode := data.ScopeMode.ValueString()
	if mode == "" {
		mode = mazevault.EntraScopeModeSelectedApps
	}
	if mode == mazevault.EntraScopeModeSelectedApps && len(apps) == 0 {
		diags.AddAttributeError(path.Root("selected_apps"), "No applications selected",
			"scope_mode \"selected_apps\" requires at least one entry in selected_apps")
		return nil, diags
	}
	req := &mazevault.EntraIntegrationScopeRequest{
		ScopeMode:           mode,
		SelectedAppBindings: make([]mazevault.EntraSelectedAppBinding, 0, len(apps)),
	}
	for _, app := range apps {
		kind := app.BindingKind.ValueString()
		if kind == "" {
			kind = mazevault.EntraBindingKindAppRegistration
		}
		req.SelectedAppBindings = append(req.SelectedAppBindings, mazevault.EntraSelectedAppBinding{
			BindingKind: kind,
			AppID:       app.AppID.ValueString(),
			ObjectID:    app.ObjectID.ValueString(),
			TenantID:    app.TenantID.ValueString(),
			DisplayName: app.DisplayName.ValueString(),
		})
	}
	return req, diags
}

// applyState maps the backend scope state onto the model. Bindings are ordered
// by app_id so repeated reads are deterministic; display names configured by the
// user are preserved when the backend only differs in casing/whitespace.
func (r *EntraIntegrationScopeResource) applyState(ctx context.Context, data *EntraIntegrationScopeModel, state *mazevault.EntraIntegrationScopeState) diag.Diagnostics {
	// The integration id is the identity of this resource and comes from the configuration (or the import
	// id); the backend view only confirms it, so a response without it must not blank the state.
	integrationID := data.IntegrationID.ValueString()
	if integrationID == "" {
		integrationID = state.IntegrationID
	}
	data.ID = types.StringValue(integrationID)
	data.IntegrationID = types.StringValue(integrationID)
	data.ProjectID = types.StringValue(state.ProjectID)
	if state.ScopeMode != "" {
		data.ScopeMode = types.StringValue(state.ScopeMode)
	} else if data.ScopeMode.IsNull() || data.ScopeMode.IsUnknown() {
		data.ScopeMode = types.StringValue(mazevault.EntraScopeModeSelectedApps)
	}

	prior, diags := r.selectedApps(ctx, data.SelectedApps)
	if diags.HasError() {
		return diags
	}
	priorByApp := map[string]EntraSelectedAppModel{}
	priorOrder := map[string]int{}
	for i, app := range prior {
		key := strings.ToLower(app.AppID.ValueString())
		priorByApp[key] = app
		priorOrder[key] = i
	}

	bindings := append([]mazevault.EntraSelectedAppBindingView(nil), state.SelectedAppBindings...)
	sort.SliceStable(bindings, func(i, j int) bool {
		oi, iok := priorOrder[strings.ToLower(bindings[i].AppID)]
		oj, jok := priorOrder[strings.ToLower(bindings[j].AppID)]
		switch {
		case iok && jok:
			return oi < oj
		case iok:
			return true
		case jok:
			return false
		default:
			return bindings[i].AppID < bindings[j].AppID
		}
	})

	elements := make([]attr.Value, 0, len(bindings))
	for _, b := range bindings {
		displayName := b.DisplayName
		tenantID := b.TenantID
		if p, ok := priorByApp[strings.ToLower(b.AppID)]; ok {
			if strings.EqualFold(strings.TrimSpace(p.DisplayName.ValueString()), strings.TrimSpace(b.DisplayName)) {
				displayName = p.DisplayName.ValueString()
			}
			if p.TenantID.ValueString() == "" {
				tenantID = ""
			}
		}
		obj, objDiags := types.ObjectValue(entraSelectedAppAttrTypes, map[string]attr.Value{
			"app_id":       types.StringValue(b.AppID),
			"object_id":    types.StringValue(b.ObjectID),
			"display_name": types.StringValue(displayName),
			"tenant_id":    types.StringValue(tenantID),
			"binding_kind": types.StringValue(b.BindingKind),
		})
		diags.Append(objDiags...)
		elements = append(elements, obj)
	}
	list, listDiags := types.ListValue(types.ObjectType{AttrTypes: entraSelectedAppAttrTypes}, elements)
	diags.Append(listDiags...)
	data.SelectedApps = list
	return diags
}

// put sends the scope to the backend and maps the response onto data. It is the only mutating call
// of this resource; the synchronisation is a separate, non-mutating step (see sync).
func (r *EntraIntegrationScopeResource) put(ctx context.Context, data *EntraIntegrationScopeModel) diag.Diagnostics {
	req, diags := r.buildRequest(ctx, *data)
	if diags.HasError() {
		return diags
	}
	state, err := r.client.UpdateEntraIntegrationScope(data.IntegrationID.ValueString(), req)
	if err != nil {
		diags.AddError("Update Entra Integration Scope Error", fmt.Sprintf("Unable to update Entra scope: %s", err))
		return diags
	}
	diags.Append(r.applyState(ctx, data, state)...)
	return diags
}

// syncWanted reports whether sync_after_apply asks for a Graph synchronisation (default true).
func syncWanted(data EntraIntegrationScopeModel) bool {
	return data.SyncAfterApply.IsNull() || data.SyncAfterApply.IsUnknown() || data.SyncAfterApply.ValueBool()
}

// sync runs the Graph synchronisation and refreshes the model with the display names it brought in.
// A failure is reported as an error; the caller has already persisted the scope in state, so the
// resource stays tracked and the next apply simply retries.
func (r *EntraIntegrationScopeResource) sync(ctx context.Context, data *EntraIntegrationScopeModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if err := r.client.SyncEntraAppRegistrations(data.IntegrationID.ValueString()); err != nil {
		data.Synced = types.BoolValue(false)
		diags.AddError("Entra Synchronisation Error",
			fmt.Sprintf("Scope was saved but synchronising applications from Microsoft Graph failed: %s. "+
				"The scope is tracked in state; re-run apply to retry the synchronisation or set sync_after_apply = false to skip it.", err))
		return diags
	}
	data.Synced = types.BoolValue(true)
	if refreshed, err := r.client.GetEntraIntegrationScope(data.IntegrationID.ValueString()); err == nil && refreshed != nil {
		diags.Append(r.applyState(ctx, data, refreshed)...)
	}
	return diags
}

// ModifyPlan asks for an Update when the last synchronisation failed and sync_after_apply still wants
// one, so the retry is visible in the plan and actually runs (an unchanged configuration would
// otherwise never reach Update again).
func (r *EntraIntegrationScopeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state EntraIntegrationScopeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !state.Synced.IsNull() && !state.Synced.IsUnknown() && !state.Synced.ValueBool() && syncWanted(plan) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("synced"), types.BoolUnknown())...)
	}
}

// scopeChanged reports whether plan and state differ in what the backend stores: the scope mode or the
// set of selected applications (app_id, object_id, binding_kind, tenant_id). display_name and
// sync_after_apply are not part of the backend scope, so a change to them must not re-PUT it (the
// backend replaces all bindings on PUT and resets their sync status to pending).
func (r *EntraIntegrationScopeResource) scopeChanged(ctx context.Context, plan, state EntraIntegrationScopeModel) (bool, diag.Diagnostics) {
	planMode, stateMode := plan.ScopeMode.ValueString(), state.ScopeMode.ValueString()
	if planMode == "" {
		planMode = mazevault.EntraScopeModeSelectedApps
	}
	if stateMode == "" {
		stateMode = mazevault.EntraScopeModeSelectedApps
	}
	if planMode != stateMode {
		return true, nil
	}
	planApps, diags := r.selectedApps(ctx, plan.SelectedApps)
	if diags.HasError() {
		return false, diags
	}
	stateApps, d2 := r.selectedApps(ctx, state.SelectedApps)
	diags.Append(d2...)
	if diags.HasError() {
		return false, diags
	}
	if planMode != mazevault.EntraScopeModeSelectedApps {
		return false, diags
	}
	if len(planApps) != len(stateApps) {
		return true, diags
	}
	key := func(a EntraSelectedAppModel) string {
		kind := a.BindingKind.ValueString()
		if kind == "" {
			kind = mazevault.EntraBindingKindAppRegistration
		}
		return strings.ToLower(a.AppID.ValueString()) + "|" + strings.ToLower(a.ObjectID.ValueString()) + "|" + kind + "|" + strings.ToLower(a.TenantID.ValueString())
	}
	inState := make(map[string]struct{}, len(stateApps))
	for _, a := range stateApps {
		inState[key(a)] = struct{}{}
	}
	for _, a := range planApps {
		if _, ok := inState[key(a)]; !ok {
			return true, diags
		}
	}
	return false, diags
}

func (r *EntraIntegrationScopeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data EntraIntegrationScopeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.put(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The scope exists on the backend from here on: record it before the synchronisation so that a sync
	// failure leaves a tracked (tainted) resource instead of an untracked backend object.
	data.Synced = types.BoolValue(false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	if !syncWanted(data) || resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.sync(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *EntraIntegrationScopeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data EntraIntegrationScopeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state, err := r.client.GetEntraIntegrationScope(data.IntegrationID.ValueString())
	if removedOnNotFound(ctx, err, resp) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Read Entra Integration Scope Error", fmt.Sprintf("Unable to read Entra scope: %s", err))
		return
	}
	resp.Diagnostics.Append(r.applyState(ctx, &data, state)...)
	if data.Synced.IsNull() || data.Synced.IsUnknown() {
		// imported or written by an older provider: no failed synchronisation is known
		data.Synced = types.BoolValue(true)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Update re-sends the scope only when the backend-relevant part changed; otherwise it just records
// the new sync_after_apply / display names. The synchronisation runs when the scope was re-sent.
func (r *EntraIntegrationScopeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state EntraIntegrationScopeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	changed, diags := r.scopeChanged(ctx, plan, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !changed {
		// keep backend-computed values from the prior state; only the configuration-side fields move
		plan.ID = state.ID
		plan.ProjectID = state.ProjectID
		if plan.ScopeMode.IsNull() || plan.ScopeMode.IsUnknown() {
			plan.ScopeMode = state.ScopeMode
		}
		// legacy_all has no selected_apps in config, so the plan marks the computed list unknown
		if plan.SelectedApps.IsUnknown() {
			plan.SelectedApps = state.SelectedApps
		}
		plan.Synced = state.Synced
		retry := plan.Synced.IsUnknown() || (!plan.Synced.IsNull() && !plan.Synced.ValueBool() && syncWanted(plan))
		if !retry {
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			return
		}
		// retry of a failed synchronisation (ModifyPlan marked synced unknown); the scope itself is unchanged
		resp.Diagnostics.Append(r.sync(ctx, &plan)...)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	resp.Diagnostics.Append(r.put(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.Synced = types.BoolValue(false)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if !syncWanted(plan) || resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.sync(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete removes the resource from state only. The backend cannot represent a
// `selected_apps` scope without applications, and silently switching to
// `legacy_all` would widen the managed set instead of narrowing it. The last
// applied selection therefore stays active until the integration itself is
// destroyed (which removes all bindings) or a new scope is applied.
func (r *EntraIntegrationScopeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data EntraIntegrationScopeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.AddWarning("Entra scope retained on backend",
		fmt.Sprintf("mazevault_entra_integration_scope for integration %s was removed from Terraform state; the last applied "+
			"application selection remains active in MazeVault. Destroy the mazevault_integration to remove all bindings.",
			data.IntegrationID.ValueString()))
}

// ImportState implements resource.ResourceWithImportState. The import ID is
// the integration ID.
func (r *EntraIntegrationScopeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("integration_id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("sync_after_apply"), true)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("synced"), true)...)
}
