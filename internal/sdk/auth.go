package mazevault

import (
	"net/http"
)

// Login authenticates with the API and sets the client token
func (c *Client) Login(email, password string) (*LoginResponse, error) {
	reqBody := LoginRequest{
		Email:    email,
		Password: password,
	}

	req, err := c.newRequest(http.MethodPost, "/api/v1/auth/login", reqBody)
	if err != nil {
		return nil, err
	}

	var resp LoginResponse
	if err := c.Do(req, &resp); err != nil {
		return nil, err
	}

	c.SetToken(resp.AccessToken)
	return &resp, nil
}

// RefreshToken refreshes the access token
func (c *Client) RefreshToken() (*LoginResponse, error) {
	req, err := c.newRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	if err != nil {
		return nil, err
	}

	var resp LoginResponse
	if err := c.Do(req, &resp); err != nil {
		return nil, err
	}

	c.SetToken(resp.AccessToken)
	return &resp, nil
}
