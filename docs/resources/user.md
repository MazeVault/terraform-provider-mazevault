# mazevault_user

User account in MazeVault (local, SSO, or LDAP-backed).

## Example Usage

```hcl
# A developer: viewer everywhere, secret operator in one project.
resource "mazevault_user" "dev" {
  email     = "dev@example.com"
  full_name = "Developer"
  password  = var.initial_password # 12-128 characters with an upper-case letter, a lower-case letter, a digit and a special character
  role      = "viewer"
}

resource "mazevault_user_role" "dev_payments" {
  user_id    = mazevault_user.dev.id
  role_id    = mazevault_role.secret_operator.id
  project_id = mazevault_project.payments.id
}
```

## Argument Reference

- `email` - (Required, ForceNew) Login e-mail (compared case-insensitively).
- `full_name` - (Required, ForceNew) Display name.
- `password` - (Required, ForceNew, Sensitive) The password the provider sets when it activates the user; write-only,
  never read back. The backend creates local users without a password and returns a one-time activation link; the
  provider activates the user with this password right away. If activation fails (for example the password breaks
  the complexity rules), the provider deletes the just-created user and the apply fails, so a retry does not hit
  "email already exists". This needs provider 1.1.0 or later together with backend 1.1.0 or later: an older
  provider sends the password in the create request, which the backend now refuses. With Entra ID sign-in on, the
  backend accepts only a `role` carrying `system:admin` (emergency administrators); give everyone else access
  through an Entra group mapping.
- `role` - (Optional, ForceNew) **Global** role the user is created with (default `viewer`). Read back from the user's unscoped role assignment that has not expired (an assignment past its `expires_at` no longer counts), not from the backend's `role` summary — a project- or organization-scoped `mazevault_user_role` of a higher-priority role changes that summary (and the JWT role claim) without changing the global role, and must not plan a replacement of the user. The provider token therefore needs permission to list role assignments (`GET /api/v1/rbac/users/{id}/roles`) and roles; when it cannot, the refresh fails with a diagnostic rather than silently reading the summary back (only a backend without the assignments endpoint — `404` — falls back to the summary). The role list is fetched once per provider run, not for every user. Refresh finds the user in `GET /api/v1/rbac/users`, which lists only the members of the organizations where the token holds `role:read` (every user for a global `role:read`; through an API token bound to an organization, its members and the instance users): a user outside them is dropped from state.
- `organization_id` - (Optional) Organization the user belongs to. Omitted, the backend uses the only organization
  where the provider token holds `role:write` (a token with a global role creates an instance user without an
  organization, typically an emergency administrator; an API token bound to an organization creates the user in
  its organization). A change moves the user without replacing it
  (`PUT /api/v1/rbac/users/{id}/organizations`, needs `role:write` globally; the user must hold no role assignment in
  the organization it leaves). Removing it from the configuration keeps the current organization. A
  `mazevault_user_role` in an organization or its project needs the user to be a member of that organization.

## Attribute Reference

- `id` - User UUID.

## Import

Most `mazevault_user` resources can be imported by UUID:

```
terraform import mazevault_user.example <uuid>
```
