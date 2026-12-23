package mazevault

import (
	"fmt"
	"net/http"
	"time"
)

// CertificateRotationTarget is a deployment target of a certificate: where the certificate (and, by
// content_mode, its chain and private key) is delivered after every renewal and on a manual sync. Mirrors
// models.CertificateRotationTarget on the backend; its rotation resource kind is certificate_deployment.
//
// TargetConfig is the type-specific configuration keyed by target type section (secret_manager, kubernetes,
// keystore, file, database, weblogic; models.TargetConfiguration). The cross-project target_project_id lives in the
// secret_manager section, there is no top-level one. It is kept as a generic map so the SDK carries exactly what the
// API holds; the backend answers every field of the sections it stores (zero values included) and drops keys its
// typed sections do not have.
type CertificateRotationTarget struct {
	ID                    string                  `json:"id"`
	CertificateID         string                  `json:"certificate_id"`
	TargetType            string                  `json:"target_type"`
	IntegrationID         *string                 `json:"integration_id,omitempty"`
	AgentID               *string                 `json:"agent_id,omitempty"`
	DatabaseIntegrationID *string                 `json:"database_integration_id,omitempty"`
	ContentMode           string                  `json:"content_mode"`
	TargetConfig          map[string]interface{}  `json:"target_config"`
	FormatMode            string                  `json:"format_mode"`
	ExplicitFormat        map[string]interface{}  `json:"explicit_format,omitempty"`
	DetectedFormat        map[string]interface{}  `json:"detected_format,omitempty"`
	ConflictStrategy      string                  `json:"conflict_strategy"`
	Enabled               bool                    `json:"enabled"`
	SyncOnRenewal         bool                    `json:"sync_on_renewal"`
	Priority              int                     `json:"priority"`
	LastSyncAt            *time.Time              `json:"last_sync_at,omitempty"`
	LastSyncStatus        string                  `json:"last_sync_status,omitempty"`
	LastSyncError         string                  `json:"last_sync_error,omitempty"`
	LastSyncVersion       string                  `json:"last_sync_version,omitempty"`
	CreatedAt             time.Time               `json:"created_at"`
	UpdatedAt             time.Time               `json:"updated_at"`
	Resource              *RotationResourceDetail `json:"resource,omitempty"`
}

// CreateCertificateRotationTargetRequest is the request body for POST /certificates/{id}/targets.
// Enabled and SyncOnRenewal are pointers because the backend defaults both to true when they are absent.
type CreateCertificateRotationTargetRequest struct {
	TargetType            string                 `json:"target_type"`
	IntegrationID         *string                `json:"integration_id,omitempty"`
	AgentID               *string                `json:"agent_id,omitempty"`
	DatabaseIntegrationID *string                `json:"database_integration_id,omitempty"`
	ContentMode           string                 `json:"content_mode"`
	TargetConfig          map[string]interface{} `json:"target_config"`
	FormatMode            string                 `json:"format_mode,omitempty"`
	ExplicitFormat        map[string]interface{} `json:"explicit_format,omitempty"`
	ConflictStrategy      string                 `json:"conflict_strategy,omitempty"`
	Enabled               *bool                  `json:"enabled,omitempty"`
	SyncOnRenewal         *bool                  `json:"sync_on_renewal,omitempty"`
	Priority              int                    `json:"priority,omitempty"`
}

// UpdateCertificateRotationTargetRequest is the request body for PUT /certificates/{id}/targets/{targetId}.
// Every field is optional (partial update); an empty string leaves a string field unchanged.
type UpdateCertificateRotationTargetRequest struct {
	ContentMode           string                 `json:"content_mode,omitempty"`
	TargetConfig          map[string]interface{} `json:"target_config,omitempty"`
	FormatMode            string                 `json:"format_mode,omitempty"`
	ExplicitFormat        map[string]interface{} `json:"explicit_format,omitempty"`
	ConflictStrategy      string                 `json:"conflict_strategy,omitempty"`
	IntegrationID         *string                `json:"integration_id,omitempty"`
	AgentID               *string                `json:"agent_id,omitempty"`
	DatabaseIntegrationID *string                `json:"database_integration_id,omitempty"`
	Enabled               *bool                  `json:"enabled,omitempty"`
	SyncOnRenewal         *bool                  `json:"sync_on_renewal,omitempty"`
	Priority              *int                   `json:"priority,omitempty"`
}

// CertificateTargetSyncStatus is the answer of GET /certificates/{id}/targets/{targetId}/status.
type CertificateTargetSyncStatus struct {
	Status     string     `json:"status"`
	LastSyncAt *time.Time `json:"last_sync_at,omitempty"`
	Error      string     `json:"error,omitempty"`
	Version    string     `json:"version,omitempty"`
	Enabled    bool       `json:"enabled"`
}

// ListCertificateRotationTargets returns the deployment targets of a certificate.
func (c *Client) ListCertificateRotationTargets(certificateID string) ([]CertificateRotationTarget, error) {
	req, err := c.newRequest(http.MethodGet,
		fmt.Sprintf("/api/v1/certificates/%s/targets", certificateID), nil)
	if err != nil {
		return nil, err
	}
	var targets []CertificateRotationTarget
	if err := c.Do(req, &targets); err != nil {
		return nil, err
	}
	return targets, nil
}

// GetCertificateRotationTarget returns one deployment target of a certificate; a missing one is an *APIError
// with StatusCode 404 (IsNotFoundError).
func (c *Client) GetCertificateRotationTarget(certificateID, targetID string) (*CertificateRotationTarget, error) {
	req, err := c.newRequest(http.MethodGet,
		fmt.Sprintf("/api/v1/certificates/%s/targets/%s", certificateID, targetID), nil)
	if err != nil {
		return nil, err
	}
	var target CertificateRotationTarget
	if err := c.Do(req, &target); err != nil {
		return nil, err
	}
	return &target, nil
}

// CreateCertificateRotationTarget adds a deployment target to a certificate.
func (c *Client) CreateCertificateRotationTarget(certificateID string, payload *CreateCertificateRotationTargetRequest) (*CertificateRotationTarget, error) {
	req, err := c.newRequest(http.MethodPost,
		fmt.Sprintf("/api/v1/certificates/%s/targets", certificateID), payload)
	if err != nil {
		return nil, err
	}
	var target CertificateRotationTarget
	if err := c.Do(req, &target); err != nil {
		return nil, err
	}
	return &target, nil
}

// UpdateCertificateRotationTarget partially updates a deployment target.
func (c *Client) UpdateCertificateRotationTarget(certificateID, targetID string, payload *UpdateCertificateRotationTargetRequest) (*CertificateRotationTarget, error) {
	req, err := c.newRequest(http.MethodPut,
		fmt.Sprintf("/api/v1/certificates/%s/targets/%s", certificateID, targetID), payload)
	if err != nil {
		return nil, err
	}
	var target CertificateRotationTarget
	if err := c.Do(req, &target); err != nil {
		return nil, err
	}
	return &target, nil
}

// DeleteCertificateRotationTarget removes a deployment target from a certificate.
func (c *Client) DeleteCertificateRotationTarget(certificateID, targetID string) error {
	req, err := c.newRequest(http.MethodDelete,
		fmt.Sprintf("/api/v1/certificates/%s/targets/%s", certificateID, targetID), nil)
	if err != nil {
		return err
	}
	return c.Do(req, nil)
}

// SyncCertificateRotationTarget delivers the certificate's current material to the target now (the same
// run a renewal performs). The delivery itself happens synchronously inside the call; the answer is the
// target's rotation resource, and the outcome is on the target (GetCertificateTargetSyncStatus).
func (c *Client) SyncCertificateRotationTarget(certificateID, targetID string) (*RotationResourceDetail, error) {
	req, err := c.newRequest(http.MethodPost,
		fmt.Sprintf("/api/v1/certificates/%s/targets/%s/sync", certificateID, targetID), nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Status   string                  `json:"status"`
		Resource *RotationResourceDetail `json:"resource"`
	}
	if err := c.Do(req, &resp); err != nil {
		return nil, err
	}
	return resp.Resource, nil
}

// GetCertificateTargetSyncStatus returns the outcome of the target's last delivery.
func (c *Client) GetCertificateTargetSyncStatus(certificateID, targetID string) (*CertificateTargetSyncStatus, error) {
	req, err := c.newRequest(http.MethodGet,
		fmt.Sprintf("/api/v1/certificates/%s/targets/%s/status", certificateID, targetID), nil)
	if err != nil {
		return nil, err
	}
	var status CertificateTargetSyncStatus
	if err := c.Do(req, &status); err != nil {
		return nil, err
	}
	return &status, nil
}
