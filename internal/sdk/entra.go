package mazevault

import (
	"fmt"
	"net/http"
	"time"
)

// EntraScopeMode values accepted by the project Entra integration scope.
const (
	EntraScopeModeLegacyAll    = "legacy_all"
	EntraScopeModeSelectedApps = "selected_apps"
)

// EntraBindingKind values accepted for selected application bindings.
const (
	EntraBindingKindAppRegistration  = "app_registration"
	EntraBindingKindServicePrincipal = "service_principal"
)

// EntraSelectedAppBinding describes one Entra application selected into a
// project-scoped Entra integration (PUT /entra/:integrationId/scope).
type EntraSelectedAppBinding struct {
	BindingKind string `json:"binding_kind"`
	AppID       string `json:"app_id"`
	ObjectID    string `json:"object_id"`
	TenantID    string `json:"tenant_id,omitempty"`
	DisplayName string `json:"display_name"`
}

// EntraIntegrationScopeRequest replaces the selected application bindings of
// an Entra integration.
type EntraIntegrationScopeRequest struct {
	ScopeMode           string                    `json:"scope_mode"`
	SelectedAppBindings []EntraSelectedAppBinding `json:"selected_app_bindings"`
}

// EntraSelectedAppBindingView is a persisted binding as returned by the backend.
type EntraSelectedAppBindingView struct {
	ID              string `json:"id"`
	ProjectID       string `json:"project_id"`
	IntegrationID   string `json:"integration_id"`
	BindingKind     string `json:"binding_kind"`
	AppID           string `json:"app_id"`
	ObjectID        string `json:"object_id"`
	TenantID        string `json:"tenant_id"`
	DisplayName     string `json:"display_name"`
	SelectionSource string `json:"selection_source"`
	SelectedAt      string `json:"selected_at"`
}

// EntraIntegrationScopeState is the current scope of an Entra integration.
type EntraIntegrationScopeState struct {
	IntegrationID       string                        `json:"integration_id"`
	ProjectID           string                        `json:"project_id"`
	ScopeMode           string                        `json:"scope_mode"`
	SelectedAppBindings []EntraSelectedAppBindingView `json:"selected_app_bindings"`
}

// EntraAppRegistration is an Entra application synchronised into a project.
type EntraAppRegistration struct {
	ID                 string     `json:"id"`
	ProjectID          string     `json:"project_id"`
	IntegrationID      string     `json:"integration_id"`
	AppID              string     `json:"app_id"`
	ObjectID           string     `json:"object_id"`
	TenantID           string     `json:"tenant_id"`
	DisplayName        string     `json:"display_name"`
	Description        string     `json:"description"`
	SignInAudience     string     `json:"sign_in_audience"`
	ManagedByMazeVault bool       `json:"managed_by_mazevault"`
	SyncStatus         string     `json:"sync_status"`
	SyncError          string     `json:"sync_error"`
	LastSyncedAt       *time.Time `json:"last_synced_at"`
}

// EntraCredential is a client secret or certificate credential of an Entra
// application. Secret values are never returned by the API.
type EntraCredential struct {
	ID                string     `json:"id"`
	AppRegistrationID string     `json:"app_registration_id"`
	CredentialType    string     `json:"credential_type"`
	KeyID             string     `json:"key_id"`
	DisplayName       string     `json:"display_name"`
	ValueHint         string     `json:"value_hint"`
	StartDate         time.Time  `json:"start_date"`
	EndDate           time.Time  `json:"end_date"`
	Status            string     `json:"status"`
	IsPrimary         bool       `json:"is_primary"`
	LifecycleState    string     `json:"lifecycle_state"`
	RotationEnabled   bool       `json:"rotation_enabled"`
	LastRotatedAt     *time.Time `json:"last_rotated_at"`
	// SuccessorCredentialID is the credential a rotation replaced this one with (set once the successor is primary);
	// PredecessorCredentialID the one this credential replaces.
	SuccessorCredentialID   *string `json:"successor_credential_id"`
	PredecessorCredentialID *string `json:"predecessor_credential_id"`
	// LineageID is the first credential of the rotation chain; every successor carries it, also after its
	// predecessors were cleaned up. Empty from a backend that does not record it.
	LineageID string `json:"lineage_id,omitempty"`
}

// GetEntraIntegrationScope returns the selected application scope of a
// project-scoped Entra integration.
func (c *Client) GetEntraIntegrationScope(integrationID string) (*EntraIntegrationScopeState, error) {
	r, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/v1/entra/%s/scope", integrationID), nil)
	if err != nil {
		return nil, err
	}
	var resp EntraIntegrationScopeState
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// UpdateEntraIntegrationScope replaces the selected application bindings of an
// Entra integration. The backend validates that selected applications are not
// already bound in another project.
func (c *Client) UpdateEntraIntegrationScope(integrationID string, req *EntraIntegrationScopeRequest) (*EntraIntegrationScopeState, error) {
	r, err := c.newRequest(http.MethodPut, fmt.Sprintf("/api/v1/entra/%s/scope", integrationID), req)
	if err != nil {
		return nil, err
	}
	var resp EntraIntegrationScopeState
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// SyncEntraAppRegistrations pulls application registrations and their
// credentials for an Entra integration from Microsoft Graph into MazeVault.
func (c *Client) SyncEntraAppRegistrations(integrationID string) error {
	r, err := c.newRequest(http.MethodPost, fmt.Sprintf("/api/v1/entra/%s/sync", integrationID), nil)
	if err != nil {
		return err
	}
	return c.Do(r, nil)
}

// ListEntraAppRegistrations lists synchronised application registrations of an
// Entra integration.
func (c *Client) ListEntraAppRegistrations(integrationID string) ([]EntraAppRegistration, error) {
	r, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/v1/entra/%s/apps", integrationID), nil)
	if err != nil {
		return nil, err
	}
	var resp []EntraAppRegistration
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// ListEntraAppCredentials lists credentials of a synchronised application
// registration (MazeVault app registration ID, not the Entra app/client ID).
func (c *Client) ListEntraAppCredentials(appRegistrationID string) ([]EntraCredential, error) {
	r, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/v1/entra/apps/%s/credentials", appRegistrationID), nil)
	if err != nil {
		return nil, err
	}
	var resp []EntraCredential
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// AddEntraCredentialRequest is the body of POST /entra/apps/{id}/credentials. MazeVault creates the secret in Entra
// and keeps the value encrypted; the answer never contains it. ValidityDays <= 0 means one year.
type AddEntraCredentialRequest struct {
	CredentialType string `json:"credential_type"`
	DisplayName    string `json:"display_name"`
	ValidityDays   int    `json:"validity_days,omitempty"`
}

// AddEntraCredential creates a credential (client_secret) on a synchronised application registration; it becomes
// the application's primary credential in MazeVault.
func (c *Client) AddEntraCredential(appRegistrationID string, req *AddEntraCredentialRequest) (*EntraCredential, error) {
	r, err := c.newRequest(http.MethodPost, fmt.Sprintf("/api/v1/entra/apps/%s/credentials", appRegistrationID), req)
	if err != nil {
		return nil, err
	}
	var resp EntraCredential
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// DeleteEntraCredential removes a credential from Entra ID and from MazeVault.
func (c *Client) DeleteEntraCredential(credentialID string) error {
	r, err := c.newRequest(http.MethodDelete, fmt.Sprintf("/api/v1/entra/credentials/%s", credentialID), nil)
	if err != nil {
		return err
	}
	return c.Do(r, nil)
}

// MarkEntraAppManaged opts a synchronised application registration into MazeVault management (rotation preflight
// refuses applications that are not managed). It is idempotent; the backend has no way back.
func (c *Client) MarkEntraAppManaged(appRegistrationID string) (*EntraAppRegistration, error) {
	r, err := c.newRequest(http.MethodPost, fmt.Sprintf("/api/v1/entra/apps/%s/mark-managed", appRegistrationID), nil)
	if err != nil {
		return nil, err
	}
	var resp EntraAppRegistration
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ResolveCurrentEntraCredential returns the current credential of credentialID's rotation lineage among the
// credentials of the application: it follows successor_credential_id. A credential that is gone (cleaned up after its
// grace period) is bridged by the credential that names it as predecessor or, when that one is gone as well, by the
// first surviving credential of lineageID, the lineage the caller recorded (EntraCredential.LineageID; "" from a
// backend without lineages). A staged secondary is not the current credential until it is promoted. A lineage that
// cannot be found is an *APIError 404 (IsNotFoundError).
func (c *Client) ResolveCurrentEntraCredential(appRegistrationID, credentialID, lineageID string) (*EntraCredential, error) {
	creds, err := c.ListEntraAppCredentials(appRegistrationID)
	if err != nil {
		return nil, err
	}
	byID := func(id string) *EntraCredential {
		for i := range creds {
			if creds[i].ID == id {
				return &creds[i]
			}
		}
		return nil
	}
	seen := map[string]bool{}
	// find returns the credential id, or the one that took its place when it is gone: the credential naming it as
	// predecessor, else the first unvisited survivor of the lineage (a member whose predecessor is gone).
	find := func(id string) *EntraCredential {
		if cred := byID(id); cred != nil {
			return cred
		}
		for i := range creds {
			if p := creds[i].PredecessorCredentialID; p != nil && *p == id {
				return &creds[i]
			}
		}
		if lineageID == "" {
			return nil
		}
		for i := range creds {
			p := creds[i].PredecessorCredentialID
			if creds[i].LineageID == lineageID && !seen[creds[i].ID] && (p == nil || *p == "" || byID(*p) == nil) {
				return &creds[i]
			}
		}
		return nil
	}
	cur := find(credentialID)
	if cur == nil {
		return nil, notFound("entra credential", credentialID)
	}
	for hop := 0; ; hop++ {
		if seen[cur.ID] || hop > MaxLineageHops {
			return nil, fmt.Errorf("entra credential %s: rotation lineage loops or exceeds %d rotations", credentialID, MaxLineageHops)
		}
		seen[cur.ID] = true
		if cur.SuccessorCredentialID == nil || *cur.SuccessorCredentialID == "" {
			return cur, nil
		}
		next := find(*cur.SuccessorCredentialID)
		if next == nil || seen[next.ID] {
			return cur, nil
		}
		cur = next
	}
}

// EntraScopePreviewRequest is the body of POST /entra/projects/{id}/scope-preview: a draft integration configuration
// the backend searches Entra with (Config "auth_method": "managed_identity" uses the backend's own identity) and a
// display name prefix or application (client) ID in Search.
type EntraScopePreviewRequest struct {
	Environment          string                 `json:"environment"`
	BackgroundAuthMethod string                 `json:"background_auth_method,omitempty"`
	Config               map[string]interface{} `json:"config"`
	Search               string                 `json:"search,omitempty"`
	Page                 int                    `json:"page,omitempty"`
	PageSize             int                    `json:"page_size,omitempty"`
}

// EntraSelectableApp is one application registration found in Entra by the scope preview.
type EntraSelectableApp struct {
	BindingKind                string `json:"binding_kind"`
	AppID                      string `json:"app_id"`
	ObjectID                   string `json:"object_id"`
	TenantID                   string `json:"tenant_id"`
	DisplayName                string `json:"display_name"`
	AlreadyBoundInProject      bool   `json:"already_bound_in_project"`
	AlreadyBoundInOtherProject bool   `json:"already_bound_in_other_project"`
	ManagedByMazeVaultExisting bool   `json:"managed_by_mazevault_existing"`
}

// EntraScopePreview is one page of the scope preview.
type EntraScopePreview struct {
	TenantID   string               `json:"tenant_id"`
	Items      []EntraSelectableApp `json:"items"`
	TotalCount int                  `json:"total_count"`
	Page       int                  `json:"page"`
	PageSize   int                  `json:"page_size"`
}

// PreviewEntraScope searches Entra for application registrations that can be selected into a project.
func (c *Client) PreviewEntraScope(projectID string, req *EntraScopePreviewRequest) (*EntraScopePreview, error) {
	r, err := c.newRequest(http.MethodPost, fmt.Sprintf("/api/v1/entra/projects/%s/scope-preview", projectID), req)
	if err != nil {
		return nil, err
	}
	var resp EntraScopePreview
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}
