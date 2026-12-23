package mazevault

import (
	"net/http"
	"time"
)

// Agent is a registered MazeVault agent (GET /api/v1/agents/, permission agent:admin). Agents belong to an
// organization; a certificate or secret deployment target may name any agent of the resource's organization,
// a project binding (ProjectAgentBinding) is what the project's Integrations page and discovery use.
type Agent struct {
	ID                          string                 `json:"id"`
	Name                        string                 `json:"name"`
	Hostname                    string                 `json:"hostname"`
	OSType                      string                 `json:"os_type"`
	OSVersion                   string                 `json:"os_version"`
	AgentVersion                string                 `json:"agent_version"`
	Status                      string                 `json:"status"` // pending, active, inactive, revoked
	UpdateChannel               string                 `json:"update_channel"`
	LastSeen                    *time.Time             `json:"last_seen,omitempty"`
	LastHeartbeatAt             *time.Time             `json:"last_heartbeat_at,omitempty"`
	LastDiscoveryAt             *time.Time             `json:"last_discovery_at,omitempty"`
	DiscoveredCertificatesCount int                    `json:"discovered_certificates_count"`
	OrganizationID              string                 `json:"organization_id,omitempty"`
	HealthStatus                map[string]interface{} `json:"health_status,omitempty"`
	CreatedAt                   time.Time              `json:"created_at"`
	UpdatedAt                   time.Time              `json:"updated_at"`
}

// ProjectAgentBinding binds an agent to a project (project_agent_integrations): the project's Integrations page
// lists it and discovery may auto-assign the certificates the agent finds. One binding per (project, agent).
type ProjectAgentBinding struct {
	ID                    string    `json:"id"`
	ProjectID             string    `json:"project_id"`
	AgentID               string    `json:"agent_id"`
	IntegrationName       string    `json:"integration_name"`
	Description           string    `json:"description"`
	AutoAssignDiscoveries bool      `json:"auto_assign_discoveries"`
	AllowDeployment       bool      `json:"allow_deployment"`
	Environment           string    `json:"environment"`
	IsActive              bool      `json:"is_active"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
	Agent                 *Agent    `json:"agent,omitempty"`
}

// BindProjectAgentRequest is the body of POST /api/v1/projects/{id}/integrations/agents.
type BindProjectAgentRequest struct {
	AgentID               string `json:"agent_id"`
	IntegrationName       string `json:"integration_name,omitempty"`
	Description           string `json:"description,omitempty"`
	AutoAssignDiscoveries bool   `json:"auto_assign_discoveries"`
	AllowDeployment       bool   `json:"allow_deployment"`
	// Environment is canonicalized by the backend (dev, staging, production, …); empty = unbound.
	Environment string `json:"environment,omitempty"`
}

// ListAgents lists the registered agents (agent:admin).
func (c *Client) ListAgents() ([]Agent, error) {
	r, err := c.newRequest(http.MethodGet, "/api/v1/agents/", nil)
	if err != nil {
		return nil, err
	}
	var resp []Agent
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// ListProjectAgents lists the agents bound to a project.
func (c *Client) ListProjectAgents(projectID string) ([]ProjectAgentBinding, error) {
	r, err := c.newRequest(http.MethodGet, "/api/v1/projects/"+projectID+"/integrations/agents", nil)
	if err != nil {
		return nil, err
	}
	var resp []ProjectAgentBinding
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// GetProjectAgentBinding returns the binding of one agent in a project (the backend has no GET by id).
func (c *Client) GetProjectAgentBinding(projectID, agentID string) (*ProjectAgentBinding, error) {
	all, err := c.ListProjectAgents(projectID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].AgentID == agentID {
			return &all[i], nil
		}
	}
	return nil, notFound("project agent binding", projectID+"/"+agentID)
}

// BindProjectAgent binds an agent of the project's organization to the project. The backend stores exactly
// one binding per (project, agent): binding an already bound agent fails.
func (c *Client) BindProjectAgent(projectID string, req *BindProjectAgentRequest) (*ProjectAgentBinding, error) {
	r, err := c.newRequest(http.MethodPost, "/api/v1/projects/"+projectID+"/integrations/agents", req)
	if err != nil {
		return nil, err
	}
	var resp ProjectAgentBinding
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// UpdateProjectAgentBindingRequest is the body of PUT /api/v1/agent-integrations/{id}. The backend replaces every
// field: an omitted integration_name or description is stored empty, an empty environment unbinds it.
type UpdateProjectAgentBindingRequest struct {
	IntegrationName       string `json:"integration_name"`
	Description           string `json:"description"`
	AutoAssignDiscoveries bool   `json:"auto_assign_discoveries"`
	AllowDeployment       bool   `json:"allow_deployment"`
	Environment           string `json:"environment"`
}

// UpdateProjectAgentBinding changes the options of a binding in place (project:write on the binding's project).
func (c *Client) UpdateProjectAgentBinding(bindingID string, req *UpdateProjectAgentBindingRequest) (*ProjectAgentBinding, error) {
	r, err := c.newRequest(http.MethodPut, "/api/v1/agent-integrations/"+bindingID, req)
	if err != nil {
		return nil, err
	}
	var resp ProjectAgentBinding
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// UnbindProjectAgent removes the binding of an agent from a project. The agent itself stays registered.
func (c *Client) UnbindProjectAgent(projectID, agentID string) error {
	r, err := c.newRequest(http.MethodDelete, "/api/v1/projects/"+projectID+"/integrations/agents/"+agentID, nil)
	if err != nil {
		return err
	}
	return c.Do(r, nil)
}
