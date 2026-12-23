package mazevault

import (
	"errors"
	"time"
)

// APIError is a structured HTTP error returned by the MazeVault API.
// It carries the HTTP status code so callers can distinguish 404 Not Found
// from transient 5xx / auth errors without parsing error message strings.
type APIError struct {
	StatusCode int
	Message    string
	// Code is the machine-readable error code the backend sent (ErrorResponse.code), "" when absent.
	// Callers decide on it, never on the human-readable Message.
	Code string
	// SuccessorCertificateID is the certificate that superseded the addressed one (409 certificate_superseded).
	SuccessorCertificateID string
}

func (e *APIError) Error() string { return e.Message }

// ErrorCode returns the backend error code carried by err ("" for non-API errors or responses without one).
func ErrorCode(err error) string {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

// ErrCodeCertificateSuperseded is sent (409) when a rotation or deployment change targets a certificate the
// backend has already renewed; the successor certificate carries the configuration now.
const ErrCodeCertificateSuperseded = "certificate_superseded"

// SuccessorCertificateID returns the successor a 409 certificate_superseded answer names ("" otherwise).
func SuccessorCertificateID(err error) string {
	var ae *APIError
	if errors.As(err, &ae) && ae.Code == ErrCodeCertificateSuperseded {
		return ae.SuccessorCertificateID
	}
	return ""
}

// Codes of the revoke endpoints (409, 409, 422). Their messages keep "already revoked" / "no associated CA" so that
// older provider versions, which decide by text, still archive the certificate.
const (
	ErrCodeCertificateAlreadyRevoked = "CERTIFICATE_ALREADY_REVOKED"
	ErrCodeCertificateNoCA           = "CERTIFICATE_NO_CA"
	ErrCodeCARevocationUnsupported   = "CA_REVOCATION_UNSUPPORTED"
)

// IsCertificateAlreadyRevokedError reports whether err is the API's CERTIFICATE_ALREADY_REVOKED answer.
func IsCertificateAlreadyRevokedError(err error) bool {
	return ErrorCode(err) == ErrCodeCertificateAlreadyRevoked
}

// IsCertificateNoCAError reports whether err is the API's CERTIFICATE_NO_CA answer (no CA issued the certificate).
func IsCertificateNoCAError(err error) bool {
	return ErrorCode(err) == ErrCodeCertificateNoCA
}

// IsCARevocationUnsupportedError reports whether err is the API's CA_REVOCATION_UNSUPPORTED answer (issued through
// an external CA account whose CA MazeVault cannot revoke at).
func IsCARevocationUnsupportedError(err error) bool {
	return ErrorCode(err) == ErrCodeCARevocationUnsupported
}

// ErrNotSupported is returned (wrapped) by SDK methods the server has no route for; they send no request.
var ErrNotSupported = errors.New("not supported by the server")

// IsNotFoundError reports whether err is an API 404 Not Found error.
// Use this in Terraform provider Read() to safely remove stale state
// without accidentally removing resources on transient 5xx or auth errors.
func IsNotFoundError(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.StatusCode == 404
}

// IsForbiddenError reports whether err is an API 403 Forbidden error (the caller lacks the permission).
func IsForbiddenError(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.StatusCode == 403
}

// notFound is the 404 that getters synthesised from a list return for an id the list does not contain.
func notFound(kind, id string) error {
	return &APIError{StatusCode: 404, Message: kind + " " + id + " not found"}
}

// LoginRequest represents the login credentials
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResponse represents the login response
type LoginResponse struct {
	AccessToken string       `json:"access_token"`
	User        UserResponse `json:"user"`
}

// UserResponse represents the user information
type UserResponse struct {
	Email            string `json:"email"`
	FullName         string `json:"full_name"`
	MustChangePasswd bool   `json:"must_change_password"`
	Role             string `json:"role"`
}

// Project represents a project
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	// Deprecated: the backend project has no environment field; use DefaultEnvironment.
	Environment        string    `json:"environment"`
	DefaultEnvironment string    `json:"default_environment"`
	OrganizationID     string    `json:"organization_id"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// CreateProjectRequest represents the request to create a project
type CreateProjectRequest struct {
	Name           string `json:"name"`
	Type           string `json:"type,omitempty"`
	Environment    string `json:"environment,omitempty"`
	OrganizationID string `json:"organization_id,omitempty"`
}

// UpdateProjectRequest represents the request to update a project's mutable
// fields via PUT /api/v1/projects/:id. Project type is immutable server-side.
type UpdateProjectRequest struct {
	Name string `json:"name,omitempty"`
}

// Organization represents an organization
type Organization struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateOrganizationRequest represents the request to create an organization
type CreateOrganizationRequest struct {
	Name string `json:"name"`
}

// Secret represents a secret (decrypted)
type Secret struct {
	ID          string            `json:"id"`
	ProjectID   string            `json:"project_id"`
	Key         string            `json:"key"`
	Value       string            `json:"value"`
	Environment string            `json:"environment"`
	TTLHours    int               `json:"ttl_hours"`
	Metadata    map[string]string `json:"metadata"`
	Version     int               `json:"version"`
	Status      string            `json:"status"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

// RotationConfig represents rotation settings
type RotationConfig struct {
	Enabled              bool     `json:"enabled"`
	Schedule             string   `json:"schedule"`
	RotationIntervalDays int      `json:"rotation_interval_days"`
	NotificationEmails   []string `json:"notification_emails"`
}

// CreateSecretRequest represents the request to create a secret
type CreateSecretRequest struct {
	Key         string            `json:"key"`
	Value       string            `json:"value,omitempty"`
	ProjectID   string            `json:"project_id"`
	Environment string            `json:"environment,omitempty"`
	TTLHours    int               `json:"ttl_hours,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	Rotation    *RotationConfig   `json:"rotation,omitempty"`
	Generate    *SecretGenerate   `json:"generate,omitempty"`
}

// UpdateSecretRequest updates a secret. Value is optional so metadata/TTL-only
// callers can avoid replaying plaintext secret material.
type UpdateSecretRequest struct {
	Value    *string           `json:"value,omitempty"`
	TTLHours int               `json:"ttl_hours,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

// SecretGenerate requests cryptographically-secure server-side value generation.
// When set, Value must be empty; the plaintext is generated in the vault and never
// returned by the create call.
type SecretGenerate struct {
	Length         int    `json:"length,omitempty"`
	IncludeUpper   *bool  `json:"include_upper,omitempty"`
	IncludeLower   *bool  `json:"include_lower,omitempty"`
	IncludeDigits  *bool  `json:"include_digits,omitempty"`
	IncludeSymbols *bool  `json:"include_symbols,omitempty"`
	ExcludedChars  string `json:"excluded_chars,omitempty"`
	AllowedSpecial string `json:"allowed_special,omitempty"`
}

// CreateSecretResponse represents the response after creating a secret
type CreateSecretResponse struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	Version       int    `json:"version"`
	OffloadStatus string `json:"offload_status,omitempty"`
	Missing       bool   `json:"missing,omitempty"`
	StorageMode   string `json:"storage_mode,omitempty"`
}

// APIToken represents an API token
type APIToken struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Token     string    `json:"token,omitempty"` // Only returned on creation
	Scopes    []string  `json:"scopes"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateAPITokenRequest represents the request to create an API token
type CreateAPITokenRequest struct {
	Name     string   `json:"name"`
	Scopes   []string `json:"scopes"`
	Duration string   `json:"duration"`
}

// ErrorResponse represents a standard API error
type ErrorResponse struct {
	Error string `json:"error"`
	// Message is the text of errors rendered by the backend's HandleError ({code, message}); used when Error is empty.
	Message   string `json:"message"`
	Details   string `json:"details,omitempty"`
	Code      string `json:"code,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	// SuccessorCertificateID is set on 409 certificate_superseded (CertificateOperationalStateErrorResponse).
	SuccessorCertificateID string `json:"successor_certificate_id,omitempty"`
}

// Environment represents an org environment (production, staging, dev, etc.)
type Environment struct {
	ID                     string    `json:"id"`
	OrganizationID         string    `json:"organization_id"`
	Name                   string    `json:"name"`
	Slug                   string    `json:"slug"`
	IsProduction           bool      `json:"is_production"`
	IncidentAutoEscalation bool      `json:"incident_auto_escalation"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

// CreateEnvironmentRequest represents the request to add an environment
type CreateEnvironmentRequest struct {
	Name                   string `json:"name"`
	Slug                   string `json:"slug,omitempty"`
	IsProduction           bool   `json:"is_production,omitempty"`
	IncidentAutoEscalation bool   `json:"incident_auto_escalation,omitempty"`
}

// UpdateEnvironmentRequest is used to patch an environment
type UpdateEnvironmentRequest struct {
	Name                   string `json:"name,omitempty"`
	IsProduction           *bool  `json:"is_production,omitempty"`
	IncidentAutoEscalation *bool  `json:"incident_auto_escalation,omitempty"`
}

// RenewalPolicy represents a certificate renewal policy
type RenewalPolicy struct {
	ID               string    `json:"id"`
	OrganizationID   string    `json:"organization_id"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	LeadDays         int       `json:"lead_days"`
	KeyReuseEnabled  bool      `json:"key_reuse_enabled"`
	AutoApprove      bool      `json:"auto_approve"`
	NotifyEmails     string    `json:"notify_emails"`
	ValidityDuration int       `json:"validity_duration"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// CreateRenewalPolicyRequest is the request body for creating a renewal policy
type CreateRenewalPolicyRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	LeadDays    int    `json:"lead_days"`
	// KeyReuseEnabled and AutoApprove are always sent, so an update can switch them off.
	KeyReuseEnabled  bool   `json:"key_reuse_enabled"`
	AutoApprove      bool   `json:"auto_approve"`
	NotifyEmails     string `json:"notify_emails,omitempty"`
	ValidityDuration int    `json:"validity_duration,omitempty"`
}

// IdentityProvider represents an LDAP or Entra ID identity provider
type IdentityProvider struct {
	ID           string                 `json:"id"`
	Type         string                 `json:"type"`
	Name         string                 `json:"name"`
	Config       map[string]interface{} `json:"config"`
	SyncSchedule string                 `json:"sync_schedule"`
	Status       string                 `json:"status"`
	CreatedAt    time.Time              `json:"created_at"`
	UpdatedAt    time.Time              `json:"updated_at"`
}

// CreateIdentityProviderRequest is the request body for creating an IDP
type CreateIdentityProviderRequest struct {
	Type         string                 `json:"type"`
	Name         string                 `json:"name"`
	Config       map[string]interface{} `json:"config,omitempty"`
	SyncSchedule string                 `json:"sync_schedule,omitempty"`
}

// Keytab represents a Kerberos keytab
type Keytab struct {
	ID              string   `json:"id"`
	OrganizationID  string   `json:"organization_id,omitempty"`
	ProjectID       string   `json:"project_id,omitempty"`
	Name            string   `json:"name"`
	Principal       string   `json:"principal"`
	Realm           string   `json:"realm,omitempty"`
	KVNO            int      `json:"kvno,omitempty"`
	EncryptionTypes []string `json:"encryption_types,omitempty"`
	// Description holds the keytab's notes (backend field "notes").
	Description string     `json:"notes,omitempty"`
	Status      string     `json:"status"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ImportKeytabRequest is the request body for importing a keytab
type ImportKeytabRequest struct {
	Name string `json:"name"`
	// Deprecated: the backend reads the principal from the keytab itself; Principal is never sent.
	Principal string `json:"-"`
	// Description is sent as the keytab's notes.
	Description string `json:"notes,omitempty"`
	// KeytabB64 is the base64-encoded keytab file (backend field "keytab_data", required).
	KeytabB64 string     `json:"keytab_data"`
	ProjectID string     `json:"project_id,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// UpdateKeytabRequest is the request body for updating a keytab
type UpdateKeytabRequest struct {
	Name string `json:"name,omitempty"`
	// Description is sent as the keytab's notes.
	Description string     `json:"notes,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	Status      string     `json:"status,omitempty"`
}

// ApprovalPolicy represents a project-level approval policy for secret/cert access
type ApprovalPolicy struct {
	ID                   string                 `json:"id"`
	ProjectID            string                 `json:"project_id"`
	Name                 string                 `json:"name"`
	TriggerType          string                 `json:"trigger_type,omitempty"`
	Conditions           map[string]interface{} `json:"conditions,omitempty"`
	RequiredApprovals    int                    `json:"required_approvers"`
	AllowedApproverRoles []string               `json:"allowed_approver_roles,omitempty"`
	AllowedApproverUsers []string               `json:"allowed_approver_users,omitempty"`
	AutoExpireHours      int                    `json:"auto_expire_hours,omitempty"`
	Enabled              bool                   `json:"enabled"`
	CreatedAt            time.Time              `json:"created_at"`
	UpdatedAt            time.Time              `json:"updated_at"`
	// Deprecated: the backend has no environments on a policy; scope it with TriggerType/Conditions.
	Environments []string `json:"-"`
	// Deprecated: the backend has no approvers group; use AllowedApproverRoles/AllowedApproverUsers.
	ApproversGroupID string `json:"-"`
}

// CreateApprovalPolicyRequest is the request body for creating an approval policy (and for updating it).
// TriggerType is always sent: the backend's PUT changes only the keys it receives, so an omitted "" would keep the
// old trigger and a policy's trigger could never be cleared.
type CreateApprovalPolicyRequest struct {
	Name                 string                 `json:"name"`
	TriggerType          string                 `json:"trigger_type"`
	Conditions           map[string]interface{} `json:"conditions,omitempty"`
	RequiredApprovals    *int                   `json:"required_approvers,omitempty"`
	AllowedApproverRoles []string               `json:"allowed_approver_roles,omitempty"`
	AllowedApproverUsers []string               `json:"allowed_approver_users,omitempty"`
	AutoExpireHours      int                    `json:"auto_expire_hours,omitempty"`
	// Deprecated: the backend has no environments on a policy and is never sent.
	Environments []string `json:"-"`
	// Deprecated: the backend has no approvers group and is never sent; use AllowedApproverRoles.
	ApproversGroupID string `json:"-"`
}

// User represents a MazeVault user account
type User struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
	// Deprecated: the backend user has no status; Status is always empty.
	Status string `json:"status"`
	// OrganizationIDs: the organizations the user belongs to; empty for an instance user (backend 1.1.0+).
	OrganizationIDs []string `json:"organization_ids,omitempty"`
}

// CreateUserRequest is the request body for creating a user. The backend sets no password: the user sets it through
// the activation link of the response (ActivateUser).
type CreateUserRequest struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role,omitempty"`
	// OrganizationID: the organization the user joins (the caller needs role:write in it). Empty: the only
	// organization where the caller holds role:write, or an instance user for a global caller.
	OrganizationID string `json:"organization_id,omitempty"`
}

// CreateUserResponse is the created user and its one-time activation link.
type CreateUserResponse struct {
	User
	ActivationURL       string `json:"activation_url"`
	ActivationExpiresAt string `json:"activation_expires_at"`
	ActivationEmailed   bool   `json:"activation_emailed"`
}

// UserRole represents a role assignment for a user
type UserRole struct {
	ID             string `json:"id"`
	UserID         string `json:"user_id"`
	RoleID         string `json:"role_id"`
	OrganizationID string `json:"organization_id,omitempty"`
	ProjectID      string `json:"project_id,omitempty"`
	// Deprecated: role assignments have no environment; a role applies in every environment of its scope and the
	// backend no longer returns one, so Environment is always empty.
	Environment string `json:"environment,omitempty"`
	// ExpiresAt is when a time-limited assignment ends; the backend still lists it afterwards. nil = no end.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// IsGlobal reports whether the assignment is unscoped (neither organization nor project).
func (a UserRole) IsGlobal() bool {
	return a.OrganizationID == "" && a.ProjectID == ""
}

// AssignRoleRequest assigns a role to a user
type AssignRoleRequest struct {
	RoleID string           `json:"role_id"`
	Scope  *RoleAssignScope `json:"scope,omitempty"`
}

// RoleAssignScope is the nested "scope" object the backend reads for a role assignment
type RoleAssignScope struct {
	ProjectID string `json:"project_id,omitempty"`
	// Deprecated: role assignments have no environment; a role applies in every environment of its scope. The
	// backend rejects a non-empty Environment with 400 rather than widen the assignment silently.
	Environment    string `json:"environment,omitempty"`
	OrganizationID string `json:"organization_id,omitempty"`
}

// Role represents an RBAC role
type Role struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	DisplayName  string   `json:"display_name"`
	Description  string   `json:"description"`
	Permissions  []string `json:"permissions"`
	IsSystemRole bool     `json:"is_system_role"`
}

// CreateRoleRequest is the request body for creating a role
type CreateRoleRequest struct {
	Name        string   `json:"name"`
	DisplayName string   `json:"display_name,omitempty"`
	Description string   `json:"description,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

// CAAccount represents an organization-level CA account (DigiCert, Venafi, ADCS, ACME…)
type CAAccount struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organization_id"`
	DisplayName    string `json:"display_name"`
	ProviderType   string `json:"provider_type"`
	Status         string `json:"status"`
	// IsDefault marks the organization's default CA (issues its system certificates, such as agent mTLS).
	IsDefault           bool      `json:"is_default"`
	AutoDiscover        bool      `json:"auto_discover"`
	AutoRenew           bool      `json:"auto_renew"`
	RenewalLeadDays     int       `json:"renewal_lead_days"`
	SyncIntervalMinutes int       `json:"sync_interval_minutes"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	// Deprecated: the backend returns the account name as display_name; Name is always empty.
	Name string `json:"name"`
	// Deprecated: the backend never returns the account configuration; Config is always empty.
	Config map[string]interface{} `json:"config"`
	// Warnings explain the effect of a change an update made (a change of the default CA); empty otherwise.
	Warnings []string `json:"warnings,omitempty"`
}

// CreateCAAccountRequest is the request body for connecting a CA account.
// The backend expects credentials (encrypted at rest) and non-secret settings
// separately; display_name identifies the account.
type CreateCAAccountRequest struct {
	Name         string                 `json:"name,omitempty"`
	DisplayName  string                 `json:"display_name,omitempty"`
	ProviderType string                 `json:"provider_type"`
	Credentials  map[string]string      `json:"credentials,omitempty"`
	Settings     map[string]interface{} `json:"settings,omitempty"`
	// Nil keeps the backend default (auto discovery and renewal on, 30 lead days, 60-minute sync).
	AutoDiscover        *bool `json:"auto_discover,omitempty"`
	AutoRenew           *bool `json:"auto_renew,omitempty"`
	RenewalLeadDays     *int  `json:"renewal_lead_days,omitempty"`
	SyncIntervalMinutes *int  `json:"sync_interval_minutes,omitempty"`
	// IsDefault (update only): true makes the account the organization's default CA, false clears it; nil
	// leaves it as it is.
	IsDefault *bool `json:"is_default,omitempty"`
}

// ConfigTemplate represents an organization-level Configuration Management
// template (GET/POST /organizations/:id/config-templates). The backend stores a
// typed policy: template_type selects the validator and definition carries the
// type-specific JSON document (naming_convention, secret_pattern,
// secret_naming_policy, discovery_policy, exclusion_rule,
// resource_visibility_policy, parser).
type ConfigTemplate struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organization_id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	TemplateType   string `json:"template_type"`
	// Definition is the template content; the backend stores and returns a JSON object.
	Definition interface{} `json:"definition"`
	IsActive   bool        `json:"is_active"`
	IsDefault  bool        `json:"is_default"`
	Priority   int         `json:"priority"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
	// Deprecated: the backend has no format; use TemplateType.
	Format string `json:"-"`
	// Deprecated: the backend has no template string; use Definition.
	Template string `json:"-"`
	// Deprecated: the backend has no variables; they are part of Definition.
	Variables map[string]interface{} `json:"-"`
}

// CreateConfigTemplateRequest is the request body for creating or updating a
// Configuration Management template. Pointer fields are only sent when set so
// that updates can leave backend defaults untouched.
type CreateConfigTemplateRequest struct {
	Name string `json:"name"`
	// Description is always sent (no omitempty) so that clearing it to "" reaches the backend's
	// Updates(map); with omitempty an empty value is dropped and the old description is kept (#119869).
	Description  string `json:"description"`
	TemplateType string `json:"template_type,omitempty"`
	// Definition is the template content, a JSON object (map[string]interface{}) for the backend.
	Definition interface{} `json:"definition,omitempty"`
	// IsActive, IsDefault and Priority are pointers so an unset plan value is distinguished from
	// an explicit false/0: the backend applies gorm defaults (is_active=true, priority=100) only
	// when the key is absent, so sending a zero value is intentional, not a plan drift.
	IsActive  *bool `json:"is_active,omitempty"`
	IsDefault *bool `json:"is_default,omitempty"`
	Priority  *int  `json:"priority,omitempty"`
	// Deprecated: never sent (the backend has no format); use TemplateType.
	Format string `json:"-"`
	// Deprecated: never sent (the backend has no template string); use Definition.
	Template string `json:"-"`
	// Deprecated: never sent (the backend has no variables); put them in Definition.
	Variables map[string]interface{} `json:"-"`
}

// ConfigTemplateValidationIssue is a single validation finding returned by
// POST /organizations/:id/config-templates/validate.
type ConfigTemplateValidationIssue struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ConfigTemplateValidationResult is the response of the definition validator.
type ConfigTemplateValidationResult struct {
	Valid    bool                            `json:"valid"`
	Errors   []ConfigTemplateValidationIssue `json:"errors"`
	Warnings []ConfigTemplateValidationIssue `json:"warnings"`
}

// Deployment represents an agent deployment package
type Deployment struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	OrganizationID string     `json:"organization_id"`
	OSType         string     `json:"os_type"`
	AgentMode      string     `json:"agent_mode"`
	DeploymentType string     `json:"deployment_type"`
	GatewayURL     string     `json:"gateway_url"`
	Token          string     `json:"token,omitempty"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	MaxUses        int        `json:"max_uses"`
	AutoUpdate     bool       `json:"auto_update"`
	CreatedAt      time.Time  `json:"created_at"`
}

// CreateDeploymentRequest is the request body for creating a deployment
type CreateDeploymentRequest struct {
	Name string `json:"name"`
	// OrganizationID is the organization the deployment belongs to (required by the backend).
	OrganizationID string `json:"organization_id"`
	OSType         string `json:"os_type"`
	AgentMode      string `json:"agent_mode,omitempty"`
	DeploymentType string `json:"deployment_type,omitempty"`
	GatewayURL     string `json:"gateway_url,omitempty"`
	AutoUpdate     *bool  `json:"auto_update,omitempty"`
	// ExpiresInDays: nil = backend default (30 days), 0 = the bootstrap token never expires.
	ExpiresInDays *int `json:"expires_in_days,omitempty"`
	// MaxUses limits registrations with the bootstrap token; 0 = unlimited.
	MaxUses int `json:"max_uses,omitempty"`
}

// SharedSecret represents a time-limited one-way secret share
type SharedSecret struct {
	ID             string    `json:"id"`
	ContentType    string    `json:"content_type"`
	RecipientEmail string    `json:"recipient_email"`
	ExpiresAt      time.Time `json:"expires_at"`
	HasPassword    bool      `json:"has_password"`
	SourceType     string    `json:"source_type,omitempty"`
	// Deprecated: the backend does not return the view limit; MaxViews is always 0.
	MaxViews int `json:"max_views"`
	// Deprecated: the backend does not return the view count; ViewCount is always 0.
	ViewCount int `json:"view_count"`
	// Deprecated: the backend does not return the creation time; CreatedAt is always zero.
	CreatedAt time.Time `json:"created_at"`
}

// CreateSharedSecretRequest is the request body for sharing a secret
type CreateSharedSecretRequest struct {
	// Value is the content to share; the backend requires it.
	Value string `json:"value"`
	// Deprecated: the backend does not share a stored secret by id and ignores source_id; read the secret and pass
	// its value in Value (CreateSharedSecret rejects a request without Value).
	SecretID       string `json:"source_id,omitempty"`
	ContentType    string `json:"content_type,omitempty"`
	RecipientEmail string `json:"recipient_email,omitempty"`
	TTLHours       int    `json:"ttl_hours,omitempty"`
	MaxViews       int    `json:"max_views,omitempty"`
	Password       string `json:"password,omitempty"`
}

// CreateSharedSecretResponse includes the share URL returned on creation
type CreateSharedSecretResponse struct {
	SharedSecret
	// ShareURL is the backend's "link": the path /share/<id>, relative to the MazeVault web UI.
	ShareURL string `json:"link"`
}

// ProjectSettings represents configurable project-level settings
type ProjectSettings struct {
	// ProjectID is the project's "id": the endpoint returns the project itself.
	ProjectID            string   `json:"id"`
	RetentionDays        int      `json:"retention_days"`
	NotificationWebhooks []string `json:"notification_webhooks"`
	SlackChannel         string   `json:"slack_channel"`
	Tags                 []string `json:"tags"`
	OwnerEmail           string   `json:"owner_email"`
	SyncEnabled          *bool    `json:"sync_enabled,omitempty"`
}

// UpdateProjectSettingsRequest is the request body for updating project settings
type UpdateProjectSettingsRequest struct {
	Description          string   `json:"description,omitempty"`
	DefaultEnvironment   string   `json:"default_environment,omitempty"`
	RetentionDays        int      `json:"retention_days,omitempty"`
	NotificationWebhooks []string `json:"notification_webhooks,omitempty"`
	SlackChannel         string   `json:"slack_channel,omitempty"`
	Tags                 []string `json:"tags,omitempty"`
	OwnerEmail           string   `json:"owner_email,omitempty"`
	// Deprecated: the settings endpoint does not update sync_enabled; the value is ignored.
	SyncEnabled *bool `json:"sync_enabled,omitempty"`
}

// AuditLog represents an audit log entry
type AuditLog struct {
	ID         string                 `json:"id"`
	UserID     string                 `json:"user_id"`
	ProjectID  string                 `json:"project_id,omitempty"`
	Action     string                 `json:"action"`
	EntityType string                 `json:"entity_type"`
	EntityID   string                 `json:"entity_id"`
	IPAddress  string                 `json:"ip_address"`
	Severity   string                 `json:"severity"`
	Details    string                 `json:"details"`
	CreatedAt  time.Time              `json:"created_at"`
	EventData  map[string]interface{} `json:"event_data,omitempty"`
}

// ListAuditLogsResponse wraps the paginated audit log response
type ListAuditLogsResponse struct {
	Logs []AuditLog `json:"logs"`
	// Deprecated: the audit-log endpoints return no total count, so Total is always 0. Page with limit/offset
	// until a page holds fewer than limit entries.
	Total int `json:"total"`
}

// RotationExecution represents a rotation execution record
type RotationExecution struct {
	ID          string     `json:"id"`
	ConfigID    string     `json:"config_id"`
	Status      string     `json:"status"`
	StartedAt   time.Time  `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Error       string     `json:"error_message,omitempty"`
}

// RenewalQueueItem represents an item in the certificate renewal queue
type RenewalQueueItem struct {
	ID            string     `json:"id"`
	CertificateID string     `json:"certificate_id"`
	Status        string     `json:"status"`
	ScheduledFor  time.Time  `json:"scheduled_for"`
	CreatedAt     time.Time  `json:"created_at"`
	ApprovedAt    *time.Time `json:"approved_at,omitempty"`
	// Deprecated: the backend has no requested_at; use CreatedAt (queued) or ScheduledFor.
	RequestedAt time.Time `json:"-"`
}
