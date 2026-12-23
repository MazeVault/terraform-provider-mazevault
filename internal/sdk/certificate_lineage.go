package mazevault

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// MaxLineageHops bounds how many renewals (certificates) or rotations (Entra credentials) a lineage lookup follows.
const MaxLineageHops = 32

// SuccessorID is the certificate a renewal created to replace this one (metadata renewed_to), "" when none.
func (c *Certificate) SuccessorID() string {
	if c == nil {
		return ""
	}
	id, _ := c.Metadata["renewed_to"].(string)
	return strings.TrimSpace(id)
}

// CertificateRenewal is one entry of GET /certificates/{id}/renewal-history (models.CertificateRenewalHistory):
// CertificateID is the renewed certificate, NewCertificateID its successor.
type CertificateRenewal struct {
	ID               string     `json:"id"`
	CertificateID    string     `json:"certificate_id"`
	NewCertificateID *string    `json:"new_certificate_id,omitempty"`
	Status           string     `json:"status"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
}

// ListCertificateRenewalHistory returns the renewals of a certificate, newest first. It answers for archived
// certificates too, which GetCertificate does not.
func (c *Client) ListCertificateRenewalHistory(certificateID string) ([]CertificateRenewal, error) {
	r, err := c.newRequest(http.MethodGet, "/api/v1/certificates/"+certificateID+"/renewal-history", nil)
	if err != nil {
		return nil, err
	}
	var resp []CertificateRenewal
	if err := c.Do(r, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// renewalSuccessor is the successor of the newest completed renewal of certificateID, "" when there is none.
func (c *Client) renewalSuccessor(certificateID string) (string, error) {
	history, err := c.ListCertificateRenewalHistory(certificateID)
	if IsNotFoundError(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, h := range history { // the backend orders by completed_at DESC
		if h.Status == "completed" && h.NewCertificateID != nil && *h.NewCertificateID != "" {
			return *h.NewCertificateID, nil
		}
	}
	return "", nil
}

// ResolveCurrentCertificate returns the current certificate of id's renewal lineage: a renewal supersedes a
// certificate and hands its rotation configuration and deployment targets to the successor, which may be renewed
// again. Each hop follows the successor link of the certificate (metadata renewed_to); a predecessor that was
// archived on renewal (GET answers 404) is followed through its renewal history. The result is id's own certificate
// when it was never renewed; an id that is gone without a successor is an *APIError 404 (IsNotFoundError).
func (c *Client) ResolveCurrentCertificate(id string) (*Certificate, error) {
	seen := map[string]bool{}
	current := id
	for hop := 0; hop <= MaxLineageHops; hop++ {
		if seen[current] {
			return nil, fmt.Errorf("certificate %s: renewal lineage loops at %s", id, current)
		}
		seen[current] = true
		cert, err := c.GetCertificate(current)
		if err != nil && !IsNotFoundError(err) {
			return nil, err
		}
		next := cert.SuccessorID()
		if err != nil || (next == "" && strings.EqualFold(cert.Status, "superseded")) {
			successor, histErr := c.renewalSuccessor(current)
			if histErr != nil {
				return nil, histErr
			}
			if successor == "" {
				if err != nil {
					return nil, err
				}
				return cert, nil
			}
			next = successor
		}
		if next == "" {
			return cert, nil
		}
		current = next
	}
	return nil, fmt.Errorf("certificate %s: renewal lineage is longer than %d renewals", id, MaxLineageHops)
}

// WithCurrentCertificate runs op on the current certificate of id's renewal lineage and returns the id it ran on.
// When op is answered 409 certificate_superseded (a renewal finished in between) it runs again on the successor
// the answer names, up to MaxLineageHops times. An id the backend does not know, or a certificate the caller may not
// read (403: op needs other permissions), is passed to op as it is, so that op's own answer decides.
func (c *Client) WithCurrentCertificate(id string, op func(certificateID string) error) (string, error) {
	current := id
	cert, err := c.ResolveCurrentCertificate(id)
	switch {
	case err == nil:
		current = cert.ID
	case !IsNotFoundError(err) && !IsForbiddenError(err):
		return id, err
	}
	for hop := 0; ; hop++ {
		err := op(current)
		next := SuccessorCertificateID(err)
		if next == "" || next == current || hop >= MaxLineageHops {
			return current, err
		}
		current = next
	}
}
