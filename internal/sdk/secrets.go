package mazevault

import (
	"fmt"
	"net/http"
	"net/url"
)

// GetSecret retrieves a secret by project ID, key and environment. The environment is required: the server
// answers 400 ENVIRONMENT_REQUIRED without one.
func (c *Client) GetSecret(projectID, key, environment string) (*Secret, error) {
	path := "/api/v1/secrets/?project_id=" + url.QueryEscape(projectID) + "&key=" + url.QueryEscape(key) +
		"&environment=" + url.QueryEscape(environment)
	req, err := c.newRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}

	var resp Secret
	if err := c.Do(req, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

// GetSecretByID retrieves a secret by ID
func (c *Client) GetSecretByID(id string) (*Secret, error) {
	path := fmt.Sprintf("/api/v1/secrets/%s", id)
	req, err := c.newRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}

	var resp Secret
	if err := c.Do(req, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

// CreateSecret creates a secret
func (c *Client) CreateSecret(projectID, key, value, environment string, ttlHours int, metadata map[string]string, rotation *RotationConfig) (*CreateSecretResponse, error) {
	reqBody := CreateSecretRequest{
		ProjectID:   projectID,
		Key:         key,
		Value:       value,
		Environment: environment,
		TTLHours:    ttlHours,
		Metadata:    metadata,
		Rotation:    rotation,
	}

	req, err := c.newRequest(http.MethodPost, "/api/v1/secrets/", reqBody)
	if err != nil {
		return nil, err
	}

	var resp CreateSecretResponse
	if err := c.Do(req, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

// CreateSecretGenerated creates a secret whose value is generated server-side.
// The plaintext is generated inside the vault (crypto/rand) and is NOT returned
// by this call; in Orchestrator Mode it is offloaded to the external provider.
func (c *Client) CreateSecretGenerated(projectID, key, environment string, ttlHours int, metadata map[string]string, rotation *RotationConfig, generate *SecretGenerate) (*CreateSecretResponse, error) {
	reqBody := CreateSecretRequest{
		ProjectID:   projectID,
		Key:         key,
		Environment: environment,
		TTLHours:    ttlHours,
		Metadata:    metadata,
		Rotation:    rotation,
		Generate:    generate,
	}

	req, err := c.newRequest(http.MethodPost, "/api/v1/secrets/", reqBody)
	if err != nil {
		return nil, err
	}

	var resp CreateSecretResponse
	if err := c.Do(req, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

// UpdateSecret updates a secret
func (c *Client) UpdateSecret(id, value string, ttlHours int, metadata map[string]string) (*Secret, error) {
	return c.UpdateSecretWithRequest(id, UpdateSecretRequest{
		Value:    &value,
		TTLHours: ttlHours,
		Metadata: metadata,
	})
}

// UpdateSecretWithRequest updates a secret and can omit Value for metadata/TTL-only changes.
func (c *Client) UpdateSecretWithRequest(id string, reqBody UpdateSecretRequest) (*Secret, error) {
	path := fmt.Sprintf("/api/v1/secrets/%s", id)
	req, err := c.newRequest(http.MethodPut, path, reqBody)
	if err != nil {
		return nil, err
	}

	var resp Secret
	if err := c.Do(req, &resp); err != nil {
		return nil, err
	}

	return &resp, nil
}

// DeleteSecret deletes a secret by ID
func (c *Client) DeleteSecret(id string) error {
	path := fmt.Sprintf("/api/v1/secrets/%s", id)
	req, err := c.newRequest(http.MethodDelete, path, nil)
	if err != nil {
		return err
	}

	return c.Do(req, nil)
}
