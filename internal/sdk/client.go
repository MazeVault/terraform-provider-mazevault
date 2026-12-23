package mazevault

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"time"
)

// Client is the MazeVault API client
type Client struct {
	BaseURL string
	// HTTPClient carries a cookie jar: RefreshToken replays the HttpOnly refresh_token cookie set by Login.
	// A replacement client needs its own Jar for RefreshToken to work.
	HTTPClient *http.Client
	Token      string
}

// NewClient creates a new MazeVault API client
func NewClient(baseURL string) *Client {
	jar, _ := cookiejar.New(nil) // never fails with nil options
	return &Client{
		BaseURL: baseURL,
		HTTPClient: &http.Client{
			Timeout: time.Minute,
			Jar:     jar,
		},
	}
}

// SetToken sets the authentication token
func (c *Client) SetToken(token string) {
	c.Token = token
}

// Do performs an HTTP request
func (c *Client) Do(req *http.Request, v interface{}) error {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}

	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}

	if res.StatusCode >= 400 {
		msg := fmt.Sprintf("api error: status code %d, body: %s", res.StatusCode, string(body))
		var errResp ErrorResponse
		if jsonErr := json.Unmarshal(body, &errResp); jsonErr == nil {
			text := errResp.Error
			if text == "" {
				text = errResp.Message
			}
			if text != "" {
				// The status and request ID let an operator find the failure in the backend log.
				msg = fmt.Sprintf("api error: %s (status code %d", text, res.StatusCode)
				if errResp.Details != "" {
					msg += ", details: " + errResp.Details
				}
				if errResp.RequestID != "" {
					msg += ", request_id: " + errResp.RequestID
				}
				msg += ")"
			}
		}
		return &APIError{StatusCode: res.StatusCode, Message: msg, Code: errResp.Code, SuccessorCertificateID: errResp.SuccessorCertificateID}
	}

	if v != nil {
		if len(body) == 0 {
			// No content (e.g. 204 No Content) — nothing to decode.
			return nil
		}
		if err := json.Unmarshal(body, v); err != nil {
			return err
		}
	}

	return nil
}

// newRequest creates a new HTTP request
func (c *Client) newRequest(method, path string, body interface{}) (*http.Request, error) {
	var buf io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		buf = bytes.NewBuffer(jsonBody)
	}

	return http.NewRequest(method, c.BaseURL+path, buf)
}

// listAllPages reads every page of a backend PaginatedResponse ({"data":[…],"total","page","limit"}).
// The walk stops once total items are read or a page comes back empty, so a shrinking list cannot loop forever.
func listAllPages[T any](c *Client, path string) ([]T, error) {
	all := []T{}
	for page := 1; ; page++ {
		r, err := c.newRequest(http.MethodGet, path+"?page="+itoa(page)+"&limit=100", nil)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Data  []T `json:"data"`
			Total int `json:"total"`
		}
		if err := c.Do(r, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Data...)
		if len(resp.Data) == 0 || len(all) >= resp.Total {
			return all, nil
		}
	}
}
