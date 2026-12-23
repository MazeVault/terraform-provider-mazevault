package mazevault

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// RotationResourceDetail is the embedded rotation resource read model returned
// alongside rotation config API responses.
type RotationResourceDetail struct {
	ID                   string     `json:"id"`
	ResourceKind         string     `json:"resource_kind,omitempty"`
	Enabled              bool       `json:"enabled"`
	ManualOnly           bool       `json:"manual_only"`
	ScheduleExpression   string     `json:"schedule_expression"`
	RotationIntervalDays *int       `json:"rotation_interval_days"`
	StatusSummary        string     `json:"status_summary"`
	NextDueAt            *time.Time `json:"next_due_at"`
	EnvironmentScope     string     `json:"environment_scope"`
	// Metadata is the kind-specific projection (for entra_credential: successor_credential_id, app_registration_id).
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// RotationConfigDetail represents a full rotation config as returned by the API.
// NOTE: The backend SecretRotationConfigResponse uses camelCase for several fields;
// JSON tags here match the actual wire format exactly.
type RotationConfigDetail struct {
	ID       string `json:"id"`
	SecretID string `json:"secret_id"`
	Enabled  bool   `json:"enabled"`
	Schedule string `json:"schedule"`
	// RotationIntervalDays is serialised as camelCase by the backend.
	RotationIntervalDays int `json:"rotationIntervalDays"`
	// NotificationEmails is serialised as camelCase by the backend.
	NotificationEmails []string `json:"notificationEmails"`
	// PostActions is serialised as camelCase by the backend.
	PostActions       []PostRotationActionWF `json:"postActions,omitempty"`
	TargetEnvironment string                 `json:"target_environment"`
	BackupStrategy    string                 `json:"backup_strategy"`
	TransactionMode   string                 `json:"transaction_mode"`
	Status            string                 `json:"status"`
	LastError         string                 `json:"last_error,omitempty"`
	LastRotatedAt     *time.Time             `json:"lastRotatedAt,omitempty"`
	NextRotationAt    *time.Time             `json:"nextRotationAt,omitempty"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
	// Resource holds the canonical RotationResource read model embedded in the response.
	Resource *RotationResourceDetail `json:"resource,omitempty"`
}

// CreateRotationConfigRequest represents the request body for creating a rotation config.
type CreateRotationConfigRequest struct {
	SecretID             string                 `json:"secret_id"`
	Enabled              bool                   `json:"enabled"`
	Schedule             string                 `json:"schedule,omitempty"`
	RotationIntervalDays int                    `json:"rotation_interval_days,omitempty"`
	NotificationEmails   []string               `json:"notification_emails,omitempty"`
	PostActions          []PostRotationActionWF `json:"post_actions,omitempty"`
	SecretCustodyMode    string                 `json:"secret_custody_mode,omitempty"`
}

// UpdateRotationConfigRequest represents the request body for updating a rotation config.
type UpdateRotationConfigRequest struct {
	Enabled              bool   `json:"enabled"`
	Schedule             string `json:"schedule,omitempty"`
	RotationIntervalDays int    `json:"rotation_interval_days,omitempty"`
	// NotificationEmails and PostActions: nil keeps the stored list, an empty slice clears it. Without omitempty, so
	// an empty slice reaches the backend as [] (#120522).
	NotificationEmails []string               `json:"notification_emails"`
	PostActions        []PostRotationActionWF `json:"post_actions"`
	SecretCustodyMode  string                 `json:"secret_custody_mode,omitempty"`
	// Environment is the slug of the target environment; without it a manual trigger fails the preflight
	// (target_environment_missing).
	Environment string `json:"environment,omitempty"`
}

// CreateRotationConfig creates a new rotation config for a secret.
func (c *Client) CreateRotationConfig(req *CreateRotationConfigRequest) (*RotationConfigDetail, error) {
	httpReq, err := c.newRequest(http.MethodPost, "/api/v1/rotation/configs", req)
	if err != nil {
		return nil, err
	}
	var result RotationConfigDetail
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetRotationConfig retrieves a rotation config by ID.
func (c *Client) GetRotationConfig(id string) (*RotationConfigDetail, error) {
	httpReq, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/v1/rotation/configs/%s", id), nil)
	if err != nil {
		return nil, err
	}
	var result RotationConfigDetail
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateRotationConfig updates an existing rotation config.
func (c *Client) UpdateRotationConfig(id string, req *UpdateRotationConfigRequest) (*RotationConfigDetail, error) {
	httpReq, err := c.newRequest(http.MethodPut, fmt.Sprintf("/api/v1/rotation/configs/%s", id), req)
	if err != nil {
		return nil, err
	}
	var result RotationConfigDetail
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteRotationConfig deletes a rotation config by ID.
func (c *Client) DeleteRotationConfig(id string) error {
	httpReq, err := c.newRequest(http.MethodDelete, fmt.Sprintf("/api/v1/rotation/configs/%s", id), nil)
	if err != nil {
		return err
	}
	return c.Do(httpReq, nil)
}

// RotationWorkflowDetail represents a rotation workflow (backed by same RotationConfig on the server side,
// but exposed with richer workflow step and integration data for the Terraform provider).
//
// The backend answers with SecretRotationConfigResponse, which serialises some fields camelCase.
type RotationWorkflowDetail struct {
	ID       string `json:"id"`
	SecretID string `json:"secret_id"`
	Enabled  bool   `json:"enabled"`
	Schedule string `json:"schedule"`
	// RotationIntervalDays is serialised as camelCase by the backend.
	RotationIntervalDays int `json:"rotationIntervalDays"`
	// NotificationEmails is serialised as camelCase by the backend.
	NotificationEmails []string `json:"notificationEmails,omitempty"`
	// PostRotationActions is the backend's camelCase "postActions".
	PostRotationActions []PostRotationActionWF `json:"postActions,omitempty"`
	// Resource is the canonical rotation resource; its EnvironmentScope is the workflow's environment.
	Resource RotationResourceDetail `json:"resource"`
	// Deprecated: the backend does not return a top-level environment; read Resource.EnvironmentScope.
	Environment string `json:"environment"`
	// Deprecated: the backend has no rotation strategy; RotationStrategy is always empty.
	RotationStrategy string `json:"rotation_strategy,omitempty"`
	// Deprecated: the backend does not return target_environment; TargetEnvironment is always empty.
	TargetEnvironment string `json:"target_environment,omitempty"`
	// Deprecated: the backend has no grace period; GracePeriodMinutes is always 0.
	GracePeriodMinutes int `json:"grace_period_minutes,omitempty"`
	// Deprecated: the backend does not return resource_kind here; read Resource from GetRotationConfig.
	ResourceKind string `json:"resource_kind,omitempty"`
	// Deprecated: the backend has no linked integrations; LinkedIntegrations is always empty.
	LinkedIntegrations []string `json:"linked_integrations,omitempty"`
	// Deprecated: the backend does not return created_at; CreatedAt is always zero.
	CreatedAt time.Time `json:"created_at"`
	// Deprecated: the backend does not return updated_at; UpdatedAt is always zero.
	UpdatedAt time.Time `json:"updated_at"`
}

// PostRotationActionWF represents a single post-rotation action in a workflow.
type PostRotationActionWF struct {
	Type      string            `json:"type"`
	Config    map[string]string `json:"config,omitempty"`
	Order     int               `json:"order,omitempty"`
	OnFailure string            `json:"on_failure,omitempty"`
	// GatewayID pins this action to a specific gateway instead of using environment-based routing.
	GatewayID string `json:"gateway_id,omitempty"`
	// TargetEnvironment overrides the environment context used when resolving the target gateway.
	TargetEnvironment string `json:"target_environment,omitempty"`
}

// CreateRotationWorkflowRequest creates a rotation workflow via the rotation/configs endpoint.
type CreateRotationWorkflowRequest struct {
	SecretID             string   `json:"secret_id,omitempty"`
	Enabled              bool     `json:"enabled"`
	Schedule             string   `json:"schedule,omitempty"`
	RotationIntervalDays int      `json:"rotation_interval_days,omitempty"`
	NotificationEmails   []string `json:"notification_emails,omitempty"`
	// PostRotationActions is sent as the backend's "post_actions". On update nil keeps the stored actions and an empty
	// slice clears them, so it has no omitempty (#120522).
	PostRotationActions []PostRotationActionWF `json:"post_actions"`
	// Environment is the slug of the environment the workflow writes back to. Only the update (PUT) binds it, so
	// CreateRotationWorkflow sends it with a follow-up update.
	Environment string `json:"environment,omitempty"`
	// Deprecated: the backend has no rotation strategy and ignores it.
	RotationStrategy string `json:"rotation_strategy,omitempty"`
	// Deprecated: the backend ignores target_environment here; set the environment with UpdateRotationConfig.
	TargetEnvironment string `json:"target_environment,omitempty"`
	// Deprecated: the backend has no grace period and ignores it.
	GracePeriodMinutes int `json:"grace_period_minutes,omitempty"`
	// Deprecated: the backend ignores resource_kind (rotation configs are always secret configs).
	ResourceKind string `json:"resource_kind,omitempty"`
	// Deprecated: the backend has no linked integrations and ignores them.
	LinkedIntegrations []string `json:"linked_integrations,omitempty"`
}

// CreateRotationWorkflow creates a new rotation workflow.
//
// POST /rotation/configs does not bind environment, so a request with Environment is sent as POST (without it) and
// then PUT (with it). Both write the same values: if the PUT fails, retrying the whole call is safe (the backend
// updates the secret's single rotation config instead of creating a second one).
func (c *Client) CreateRotationWorkflow(req *CreateRotationWorkflowRequest) (*RotationWorkflowDetail, error) {
	post := *req
	post.Environment = ""
	httpReq, err := c.newRequest(http.MethodPost, "/api/v1/rotation/configs", &post)
	if err != nil {
		return nil, err
	}
	var result RotationWorkflowDetail
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	if req.Environment == "" {
		return &result, nil
	}
	return c.UpdateRotationWorkflow(result.ID, req)
}

// GetRotationWorkflow retrieves a rotation workflow by ID.
func (c *Client) GetRotationWorkflow(id string) (*RotationWorkflowDetail, error) {
	httpReq, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/v1/rotation/configs/%s", id), nil)
	if err != nil {
		return nil, err
	}
	var result RotationWorkflowDetail
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateRotationWorkflow updates a rotation workflow.
func (c *Client) UpdateRotationWorkflow(id string, req *CreateRotationWorkflowRequest) (*RotationWorkflowDetail, error) {
	httpReq, err := c.newRequest(http.MethodPut, fmt.Sprintf("/api/v1/rotation/configs/%s", id), req)
	if err != nil {
		return nil, err
	}
	var result RotationWorkflowDetail
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteRotationWorkflow deletes a rotation workflow by ID.
func (c *Client) DeleteRotationWorkflow(id string) error {
	httpReq, err := c.newRequest(http.MethodDelete, fmt.Sprintf("/api/v1/rotation/configs/%s", id), nil)
	if err != nil {
		return err
	}
	return c.Do(httpReq, nil)
}

// ─────────────────────────────────────────────────────────────────────────────
// Certificate Rotation Config
// ─────────────────────────────────────────────────────────────────────────────

// CertificateRotationConfigDetail is the full rotation config for a certificate
// as returned by GET /api/v1/certificates/:id/rotation/config.
type CertificateRotationConfigDetail struct {
	ID                  string                  `json:"id"`
	CertificateID       string                  `json:"certificate_id"`
	ConfigInitialized   bool                    `json:"config_initialized"`
	Enabled             bool                    `json:"enabled"`
	Schedule            string                  `json:"schedule"`
	RenewalLeadDays     int                     `json:"renewal_lead_days"`
	MaxRetryAttempts    int                     `json:"max_retry_attempts"`
	RetryDelaySeconds   int                     `json:"retry_delay_seconds"`
	TimeoutMinutes      int                     `json:"timeout_minutes"`
	NotificationEmails  []string                `json:"notification_emails,omitempty"`
	PostRotationActions []PostRotationActionWF  `json:"post_rotation_actions,omitempty"`
	LastRotatedAt       *time.Time              `json:"last_rotated_at,omitempty"`
	NextRotationAt      *time.Time              `json:"next_rotation_at,omitempty"`
	Resource            *RotationResourceDetail `json:"resource,omitempty"`
}

// UpdateCertRotationConfigRequest is the request body for
// PUT /api/v1/certificates/:id/rotation/config.
type UpdateCertRotationConfigRequest struct {
	Enabled           *bool  `json:"enabled"`
	Schedule          string `json:"schedule,omitempty"`
	RenewalLeadDays   *int   `json:"renewal_lead_days,omitempty"`
	MaxRetryAttempts  *int   `json:"max_retry_attempts,omitempty"`
	RetryDelaySeconds *int   `json:"retry_delay_seconds,omitempty"`
	TimeoutMinutes    *int   `json:"timeout_minutes,omitempty"`
	// NotificationEmails and PostRotationActions: nil keeps the stored list, an empty slice clears it. Without
	// omitempty, so an empty slice reaches the backend as [] (#120522).
	NotificationEmails  []string               `json:"notification_emails"`
	PostRotationActions []PostRotationActionWF `json:"post_rotation_actions"`
}

// GetCertificateRotationConfig retrieves the rotation config for a certificate.
func (c *Client) GetCertificateRotationConfig(certID string) (*CertificateRotationConfigDetail, error) {
	httpReq, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/v1/certificates/%s/rotation/config", certID), nil)
	if err != nil {
		return nil, err
	}
	var result CertificateRotationConfigDetail
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateCertificateRotationConfig upserts the rotation config for a certificate.
func (c *Client) UpdateCertificateRotationConfig(certID string, req *UpdateCertRotationConfigRequest) (*CertificateRotationConfigDetail, error) {
	httpReq, err := c.newRequest(http.MethodPut, fmt.Sprintf("/api/v1/certificates/%s/rotation/config", certID), req)
	if err != nil {
		return nil, err
	}
	var result CertificateRotationConfigDetail
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Entra Credential Rotation Config
// ─────────────────────────────────────────────────────────────────────────────

// EntraRotationConfigDetail is the full rotation config for an Entra credential
// as returned by GET /api/v1/entra/credentials/:id/rotation-config.
type EntraRotationConfigDetail struct {
	CredentialID             string                  `json:"credential_id"`
	RotationEnabled          bool                    `json:"rotation_enabled"`
	RotationDaysBeforeExpiry int                     `json:"rotation_days_before_expiry"`
	GracePeriodDays          int                     `json:"grace_period_days"`
	KVIntegrationIDs         []string                `json:"kv_integration_ids,omitempty"`
	SecretName               string                  `json:"secret_name,omitempty"`
	SpringEndpoints          []string                `json:"spring_endpoints,omitempty"`
	WebhookURLs              []string                `json:"webhook_urls,omitempty"`
	PostRotationActions      []PostRotationActionWF  `json:"post_rotation_actions,omitempty"`
	StagedRotationEnabled    bool                    `json:"staged_rotation_enabled"`
	SoakWindowHours          int                     `json:"soak_window_hours,omitempty"`
	LastRotatedAt            *time.Time              `json:"last_rotated_at,omitempty"`
	Resource                 *RotationResourceDetail `json:"resource,omitempty"`
}

// SuccessorCredentialID is the credential a rotation replaced this one with (resource metadata), "" when none.
func (d *EntraRotationConfigDetail) SuccessorCredentialID() string {
	if d == nil || d.Resource == nil {
		return ""
	}
	id, _ := d.Resource.Metadata["successor_credential_id"].(string)
	return id
}

// AppRegistrationID is the MazeVault ID of the credential's application registration (resource metadata).
func (d *EntraRotationConfigDetail) AppRegistrationID() string {
	if d == nil || d.Resource == nil {
		return ""
	}
	id, _ := d.Resource.Metadata["app_registration_id"].(string)
	return id
}

// LineageID is the rotation lineage of the credential (resource metadata), "" from a backend that does not record it.
func (d *EntraRotationConfigDetail) LineageID() string {
	if d == nil || d.Resource == nil {
		return ""
	}
	id, _ := d.Resource.Metadata["lineage_id"].(string)
	return id
}

// ResolveEntraRotationConfig returns the rotation configuration of the current credential of credentialID's
// rotation lineage: a rotation replaces the credential by a successor (with a new id) that carries the rotation
// configuration on. A credential that is gone (cleaned up after its grace period) is bridged through the application's
// credentials: appRegistrationID and lineageID are what the caller recorded (EntraRotationConfigDetail
// AppRegistrationID, LineageID), or what an earlier hop answered. The result's CredentialID is the current credential;
// a lineage that cannot be found is an *APIError 404 (IsNotFoundError).
func (c *Client) ResolveEntraRotationConfig(credentialID, appRegistrationID, lineageID string) (*EntraRotationConfigDetail, error) {
	seen := map[string]bool{}
	current := credentialID
	var cfg *EntraRotationConfigDetail
	for hop := 0; hop <= MaxLineageHops; hop++ {
		if seen[current] {
			return nil, fmt.Errorf("entra credential %s: rotation lineage loops at %s", credentialID, current)
		}
		seen[current] = true
		next, err := c.GetEntraRotationConfig(current)
		if err != nil && IsNotFoundError(err) && appRegistrationID != "" {
			// the credential was cleaned up already: the current one is found through the application
			cred, credErr := c.ResolveCurrentEntraCredential(appRegistrationID, current, lineageID)
			if IsNotFoundError(credErr) || (credErr == nil && seen[cred.ID]) {
				if cfg != nil {
					return cfg, nil
				}
				return nil, err
			}
			if credErr != nil {
				return nil, credErr
			}
			current = cred.ID
			continue
		}
		if err != nil {
			return nil, err
		}
		cfg = next
		if app := cfg.AppRegistrationID(); app != "" {
			appRegistrationID = app
		}
		if lineage := cfg.LineageID(); lineage != "" {
			lineageID = lineage
		}
		successor := cfg.SuccessorCredentialID()
		if successor == "" {
			return cfg, nil
		}
		current = successor
	}
	return nil, fmt.Errorf("entra credential %s: rotation lineage is longer than %d rotations", credentialID, MaxLineageHops)
}

// ConfigureEntraRotationRequest is the shared request body for both
// POST /api/v1/entra/credentials/:id/rotation-config  (create) and
// PUT  /api/v1/entra/credentials/:id/rotation-config  (update).
type ConfigureEntraRotationRequest struct {
	RotationEnabled          bool     `json:"rotation_enabled"`
	RotationDaysBeforeExpiry int      `json:"rotation_days_before_expiry,omitempty"`
	GracePeriodDays          int      `json:"grace_period_days,omitempty"`
	KVIntegrationIDs         []string `json:"kv_integration_ids,omitempty"`
	SecretName               string   `json:"secret_name,omitempty"`
	SpringEndpoints          []string `json:"spring_endpoints,omitempty"`
	WebhookURLs              []string `json:"webhook_urls,omitempty"`
	// PostRotationActions is intentionally NOT omitempty: the backend distinguishes
	// "field absent" (fall back to deriving actions from the flat legacy fields) from
	// "field present but empty" (no post-rotation actions). Callers that treat
	// post_rotation_actions as the source of truth must always send an explicit
	// (possibly empty) array so the legacy-derivation path is never triggered.
	PostRotationActions   []PostRotationActionWF `json:"post_rotation_actions"`
	StagedRotationEnabled *bool                  `json:"staged_rotation_enabled,omitempty"`
	SoakWindowHours       *int                   `json:"soak_window_hours,omitempty"`
}

// GetEntraRotationConfig retrieves the rotation config for an Entra credential.
func (c *Client) GetEntraRotationConfig(credentialID string) (*EntraRotationConfigDetail, error) {
	httpReq, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/v1/entra/credentials/%s/rotation-config", credentialID), nil)
	if err != nil {
		return nil, err
	}
	var result EntraRotationConfigDetail
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// ConfigureEntraRotation creates a rotation config for an Entra credential (POST).
func (c *Client) ConfigureEntraRotation(credentialID string, req *ConfigureEntraRotationRequest) (*EntraRotationConfigDetail, error) {
	httpReq, err := c.newRequest(http.MethodPost, fmt.Sprintf("/api/v1/entra/credentials/%s/rotation-config", credentialID), req)
	if err != nil {
		return nil, err
	}
	// POST returns {"status": "rotation configured", "config": {...}}
	var wrapper struct {
		Config EntraRotationConfigDetail `json:"config"`
	}
	if err := c.Do(httpReq, &wrapper); err != nil {
		return nil, err
	}
	return &wrapper.Config, nil
}

// UpdateEntraRotationConfig updates the rotation config for an Entra credential (PUT).
func (c *Client) UpdateEntraRotationConfig(credentialID string, req *ConfigureEntraRotationRequest) (*EntraRotationConfigDetail, error) {
	httpReq, err := c.newRequest(http.MethodPut, fmt.Sprintf("/api/v1/entra/credentials/%s/rotation-config", credentialID), req)
	if err != nil {
		return nil, err
	}
	// PUT returns {"status": "rotation configuration updated"}; re-fetch to get current state.
	if err := c.Do(httpReq, nil); err != nil {
		return nil, err
	}
	return c.GetEntraRotationConfig(credentialID)
}

// ─────────────────────────────────────────────────────────────────────────────
// Rotation Resources (canonical platform read model)
// ─────────────────────────────────────────────────────────────────────────────

// RotationResourceItem is one entry from the rotation resources list endpoint.
type RotationResourceItem struct {
	ID               string     `json:"id"`
	ResourceKind     string     `json:"resource_kind"`
	ResourceID       string     `json:"resource_id"`
	ProjectID        string     `json:"project_id,omitempty"`
	EnvironmentScope string     `json:"environment_scope,omitempty"`
	DisplayName      string     `json:"display_name"`
	Enabled          bool       `json:"enabled"`
	ManualOnly       bool       `json:"manual_only"`
	StatusSummary    string     `json:"status_summary"`
	NextDueAt        *time.Time `json:"next_due_at,omitempty"`
	LastExecutionID  string     `json:"last_execution_id,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// ListRotationResourcesResponse wraps the rotation resources list response.
type ListRotationResourcesResponse struct {
	Resources []RotationResourceItem `json:"resources"`
}

// ListRotationResources lists rotation resources, optionally filtered by kind and
// environment scope.  Pass empty strings to omit the respective filter.
func (c *Client) ListRotationResources(kind, environmentScope string) ([]RotationResourceItem, error) {
	path := "/api/v1/rotation/resources"
	sep := "?"
	if kind != "" {
		path += sep + "kind=" + url.QueryEscape(kind)
		sep = "&"
	}
	if environmentScope != "" {
		path += sep + "environment_scope=" + url.QueryEscape(environmentScope)
	}

	httpReq, err := c.newRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var result ListRotationResourcesResponse
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return result.Resources, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Rotation Resource History
// ─────────────────────────────────────────────────────────────────────────────

// RotationResourceHistoryItem is a single execution record in the rotation history.
type RotationResourceHistoryItem struct {
	ID          string     `json:"id"`
	ConfigID    string     `json:"config_id,omitempty"`
	Status      string     `json:"status"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Error       string     `json:"error_message,omitempty"`
}

// ListRotationResourceHistoryResponse wraps the history list response.
//
// Deprecated: the backend returns a bare array of executions; GetRotationResourceHistory no longer uses this type.
type ListRotationResourceHistoryResponse struct {
	Executions []RotationResourceHistoryItem `json:"executions"`
}

// GetRotationResourceHistory fetches the execution history for a rotation resource: the backend's default page of
// the 20 most recent executions. Use GetRotationResourceHistoryWithLimit for more.
func (c *Client) GetRotationResourceHistory(kind, resourceID string) ([]RotationResourceHistoryItem, error) {
	return c.GetRotationResourceHistoryWithLimit(kind, resourceID, 0)
}

// GetRotationResourceHistoryWithLimit fetches up to limit most recent executions; limit <= 0 uses the backend
// default (20).
func (c *Client) GetRotationResourceHistoryWithLimit(kind, resourceID string, limit int) ([]RotationResourceHistoryItem, error) {
	path := fmt.Sprintf("/api/v1/rotation/resources/%s/%s/history", kind, resourceID)
	if limit > 0 {
		path += "?limit=" + strconv.Itoa(limit)
	}
	httpReq, err := c.newRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var result []RotationResourceHistoryItem
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return result, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Project Rotation Configs
// ─────────────────────────────────────────────────────────────────────────────

// ProjectRotationConfigItem is one entry from the project rotation configs list.
type ProjectRotationConfigItem struct {
	ID                   string     `json:"id"`
	SecretID             string     `json:"secret_id"`
	Enabled              bool       `json:"enabled"`
	Schedule             string     `json:"schedule,omitempty"`
	RotationIntervalDays int        `json:"rotation_interval_days,omitempty"`
	Status               string     `json:"status,omitempty"`
	LastRotatedAt        *time.Time `json:"last_rotated_at,omitempty"`
	NextRotationAt       *time.Time `json:"next_rotation_at,omitempty"`
}

// ListProjectRotationConfigsResponse wraps the project rotation configs list.
type ListProjectRotationConfigsResponse struct {
	Configs []ProjectRotationConfigItem `json:"configs"`
}

// ListProjectRotationConfigs lists rotation configs for a project.
func (c *Client) ListProjectRotationConfigs(projectID string) ([]ProjectRotationConfigItem, error) {
	httpReq, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/v1/projects/%s/rotation-configs", projectID), nil)
	if err != nil {
		return nil, err
	}
	var result ListProjectRotationConfigsResponse
	if err := c.Do(httpReq, &result); err != nil {
		return nil, err
	}
	return result.Configs, nil
}
