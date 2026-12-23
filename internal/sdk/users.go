package mazevault

import (
	"fmt"
	"net/http"
	"strings"
)

// ListUsers lists the users the caller may see: every user with a global role:read, else the members of the
// organizations (and of its projects' organizations) where it holds role:read.
func (c *Client) ListUsers() ([]User, error) {
	r, err := c.newRequest(http.MethodGet, "/api/v1/rbac/users", nil)
	if err != nil {
		return nil, err
	}
	var resp []User
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateUser creates a local user account without a password; activate it with ActivateUser.
func (c *Client) CreateUser(req *CreateUserRequest) (*CreateUserResponse, error) {
	r, err := c.newRequest(http.MethodPost, "/api/v1/rbac/users", req)
	if err != nil {
		return nil, err
	}
	var resp CreateUserResponse
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ActivateUser sets the password of a local account with the token of its activation link.
func (c *Client) ActivateUser(token, password string) error {
	r, err := c.newRequest(http.MethodPost, "/api/v1/auth/activate", map[string]string{"token": token, "password": password})
	if err != nil {
		return err
	}
	return c.Do(r, nil)
}

// ActivationToken extracts the token from an activation link (<base>/activate#token=<token>).
func ActivationToken(activationURL string) (string, error) {
	_, token, ok := strings.Cut(activationURL, "#token=")
	if !ok || token == "" {
		return "", fmt.Errorf("the backend returned no activation link")
	}
	return token, nil
}

// SetUserOrganizations sets the organizations a user belongs to (at most one; none makes an instance user). Needs
// role:write globally.
func (c *Client) SetUserOrganizations(id string, organizationIDs []string) error {
	if organizationIDs == nil {
		organizationIDs = []string{}
	}
	r, err := c.newRequest(http.MethodPut, "/api/v1/rbac/users/"+id+"/organizations", map[string][]string{"organization_ids": organizationIDs})
	if err != nil {
		return err
	}
	return c.Do(r, nil)
}

// DeleteUser deletes a user account
func (c *Client) DeleteUser(id string) error {
	r, err := c.newRequest(http.MethodDelete, "/api/v1/rbac/users/"+id, nil)
	if err != nil {
		return err
	}
	return c.Do(r, nil)
}

// AssignRole assigns a role to a user
func (c *Client) AssignRole(userID string, req *AssignRoleRequest) (*UserRole, error) {
	r, err := c.newRequest(http.MethodPost, fmt.Sprintf("/api/v1/rbac/users/%s/roles", userID), req)
	if err != nil {
		return nil, err
	}
	var resp UserRole
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetUserRoles returns the role assignments for a user
func (c *Client) GetUserRoles(userID string) ([]UserRole, error) {
	r, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/v1/rbac/users/%s/roles", userID), nil)
	if err != nil {
		return nil, err
	}
	var resp []UserRole
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// RemoveRoleAssignment removes a specific role assignment from a user
func (c *Client) RemoveRoleAssignment(userID, assignmentID string) error {
	r, err := c.newRequest(http.MethodDelete, fmt.Sprintf("/api/v1/rbac/users/%s/roles/%s", userID, assignmentID), nil)
	if err != nil {
		return err
	}
	return c.Do(r, nil)
}

// ListRoles lists all roles in the system
func (c *Client) ListRoles() ([]Role, error) {
	r, err := c.newRequest(http.MethodGet, "/api/v1/rbac/roles", nil)
	if err != nil {
		return nil, err
	}
	var resp []Role
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateRole creates a new RBAC role
func (c *Client) CreateRole(req *CreateRoleRequest) (*Role, error) {
	r, err := c.newRequest(http.MethodPost, "/api/v1/rbac/roles", req)
	if err != nil {
		return nil, err
	}
	var resp Role
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}
