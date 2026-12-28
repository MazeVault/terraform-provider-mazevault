# MazeVault Provider

The **MazeVault** Terraform provider allows you to manage your [MazeVault](https://mazevault.io) resources as infrastructure-as-code.

## Authentication

The provider authenticates with an API token:

### API Token (recommended for CI/CD)

```hcl
provider "mazevault" {
  server_url = "https://your-mazevault.example.com"
  api_token  = var.mazevault_token  # or MAZEVAULT_API_TOKEN env var
}
```

## Environment Variables

| Variable                  | Description                        |
|---------------------------|------------------------------------|
| `MAZEVAULT_SERVER_URL`    | Base URL of the MazeVault server   |
| `MAZEVAULT_API_TOKEN`     | API token for authentication       |

## Example Usage

```hcl
terraform {
  required_version = ">= 1.11"

  required_providers {
    mazevault = {
      source  = "MazeVault/mazevault"
      version = "~> 1.1"
    }
    random = {
      source = "hashicorp/random"
    }
  }
}

provider "mazevault" {
  server_url = "https://vault.example.com"
  api_token  = var.mazevault_token
}

resource "mazevault_project" "app" {
  organization_id = var.org_id
  name            = "my-application"
  type            = "secret"
}

ephemeral "random_password" "db_password" {
  length           = 40
  special          = true
  override_special = "_-+=@#"
}

resource "mazevault_secret" "db_password" {
  project_id  = mazevault_project.app.id
  key         = "DB_PASSWORD"
  environment = "production"

  # Terraform 1.11+ write-only argument. The password is not stored in plan or state.
  value_wo         = ephemeral.random_password.db_password.result
  value_wo_version = 1
}

resource "mazevault_secret" "api_key" {
  project_id  = mazevault_project.app.id
  key         = "API_KEY"
  environment = "production"

  # Generate the value server-side (never enters Terraform state in Orchestrator Mode).
  generate = {
    length = 48
  }
}
```

## Resources

- [mazevault_organization](resources/organization.md)
- [mazevault_project](resources/project.md)
- [mazevault_project_settings](resources/project_settings.md)
- [mazevault_secret](resources/secret.md)
- [mazevault_secret_link](resources/secret_link.md)
- [mazevault_shared_secret](resources/shared_secret.md)
- [mazevault_api_token](resources/api_token.md)
- [mazevault_ca](resources/ca.md)
- [mazevault_ca_account](resources/ca_account.md)
- [mazevault_certificate](resources/certificate.md)
- [mazevault_certificate_template](resources/certificate_template.md)
- [mazevault_config_template](resources/config_template.md) — Configuration Management policy templates (naming convention, secret pattern, secret naming policy, discovery policy, exclusion rule, resource visibility policy)
- [mazevault_role](resources/role.md)
- [mazevault_group_mapping](resources/group_mapping.md)
- [mazevault_user](resources/user.md)
- [mazevault_user_role](resources/user_role.md)
- [mazevault_integration](resources/integration.md)
- [mazevault_integration_group](resources/integration_group.md)
- [mazevault_consistency_group](resources/consistency_group.md)
- [mazevault_keytab](resources/keytab.md)
- [mazevault_identity_provider](resources/identity_provider.md)
- [mazevault_environment](resources/environment.md)
- [mazevault_renewal_policy](resources/renewal_policy.md)
- [mazevault_approval_policy](resources/approval_policy.md)
- [mazevault_rotation_config](resources/rotation_config.md)
- [mazevault_rotation_workflow](resources/rotation_workflow.md)
- [mazevault_secret_rotation_target](resources/secret_rotation_target.md)
- [mazevault_sync_rule](resources/sync_rule.md)
- [mazevault_deployment](resources/deployment.md)
- [mazevault_agent_project_binding](resources/agent_project_binding.md) — binds a registered agent to a project (Integrations page, discovery); adopts an existing binding without resetting the options the configuration leaves out, keeps an adopted binding on destroy, `keep_on_destroy`
- [mazevault_certificate_rotation_config](resources/certificate_rotation_config.md)
- [mazevault_certificate_rotation_target](resources/certificate_rotation_target.md) — where a renewed certificate is delivered (Key Vault, MazeVault project, Kubernetes, agent host); follows automatic renewals
- [mazevault_entra_rotation_config](resources/entra_rotation_config.md)
- [mazevault_entra_integration_scope](resources/entra_integration_scope.md) — selects the Entra applications a project integration manages
- [mazevault_entra_credential](resources/entra_credential.md) — a client secret MazeVault creates and manages on an Entra application (optionally marks the application as managed by MazeVault); follows rotations
- [mazevault_token](resources/token.md)

## Data Sources

- [mazevault_organization](data-sources/organization.md)
- [mazevault_project](data-sources/project.md)
- [mazevault_projects](data-sources/projects.md) — the projects the token can read, optionally of one organization
- [mazevault_secret](data-sources/secret.md)
- [mazevault_certificate](data-sources/certificate.md) — exposes `certificate_pem` (leaf + effective issuer chain), `chain_pem`, `chain_source` (`stored`/`inventory`/`none`), `chain_complete`, `certificate_type` and `thumbprint_sha256`; the chain is identical to what export and agent deployment use.
- [mazevault_project_certificates](data-sources/project_certificates.md)
- [mazevault_project_cas](data-sources/project_cas.md)
- [mazevault_project_certificate_templates](data-sources/project_certificate_templates.md)
- [mazevault_project_csrs](data-sources/project_csrs.md)
- [mazevault_environments](data-sources/environments.md)
- [mazevault_agents](data-sources/agents.md) — registered agents by hostname/status (needs `agent:admin`), for agent deployment targets and project bindings
- [mazevault_entra_application](data-sources/entra_application.md) — finds an application registration in Entra by its exact display name (through the backend), for `mazevault_entra_integration_scope`
- [mazevault_entra_app_registration](data-sources/entra_app_registration.md) — resolves the MazeVault record and credential IDs of a synchronised Entra application
- [mazevault_ca_accounts](data-sources/ca_accounts.md)
- [mazevault_users](data-sources/users.md)
- [mazevault_roles](data-sources/roles.md)
- [mazevault_integrations](data-sources/integrations.md)
- [mazevault_audit_logs](data-sources/audit_logs.md)
- [mazevault_rotation_executions](data-sources/rotation_executions.md)
- [mazevault_renewal_queue](data-sources/renewal_queue.md)
- [mazevault_consistency_status](data-sources/consistency_status.md)
- [mazevault_rotation_resources](data-sources/rotation_resources.md)
- [mazevault_rotation_resource_history](data-sources/rotation_resource_history.md)
- [mazevault_project_rotation_configs](data-sources/project_rotation_configs.md)
- [mazevault_tokens](data-sources/tokens.md)

## Known Limitations

- `mazevault_role`: Roles cannot be deleted via API. Destroying this resource removes it from Terraform state only.
- `mazevault_user_role`: `organization_id` scopes the assignment to one organization (sent in the assignment `scope`; a change replaces the assignment, and an organization changed on the server shows as drift). Omit both `organization_id` and `project_id` for a global assignment.
- `mazevault_user_role` **(BREAKING)**: The `environment` argument has been removed. A role assignment applies in every environment of its project (or globally); the backend rejects an environment. Remove `environment` from the configuration; existing assignments limited to one environment were widened to the whole project by the backend upgrade (migration 000310).
- `mazevault_ca`: Manages the **single internal root CA of an organization** (`organization_id`), created via `POST /organizations/:id/internal-ca/initialize`. All parameters are immutable — changing any of them replaces the CA. Destroying the resource soft-deletes the internal CA via `DELETE /organizations/:id/internal-ca`; the request is **rejected with HTTP 409** while active (non-revoked, non-expired) certificates were issued by it. The `ocsp_url` / `crl_url` attributes are read-only (`Computed`) and reflect the URLs published for certificates issued by the CA. The computed `account_id` exposes the internal CA account id — pass it as `organization_ca_account_id` on `mazevault_certificate` to issue from this internal CA. `key_algorithm` supports `RSA` (default) and `ECDSA` — pair it with a compatible `key_size` (RSA: 2048/4096; ECDSA: 256/384/521). `scep_enabled` (default `false`, changed in place) turns SCEP enrolment on for the CA via `POST /ca/:id/scep-challenge`; the generated challenge is the sensitive `scep_challenge` (shown once by the API, so kept only in state). Since 1.1.0 SCEP is configured per CA; `SCEP_CHALLENGE_PASSWORD` no longer exists.
- `mazevault_certificate`: Issues a certificate via `POST /certificates/csr`. When `csr_pem` is omitted the key pair and CSR are generated **server-side** (no external tooling / `terraform init` needed); supply `csr_pem` to use an externally generated key. `project_id` assigns the issued certificate to a project. `organization_ca_account_id` pins the signing CA account (e.g. `mazevault_ca.account_id` for the org internal CA); when omitted, the template's CA — or the active internal CA fallback — is used. Commercial-CA overrides (`dcv_method`, `ca_product_id`, `order_years`, `requested_validity_days`, `tech_contact`, `voucher`) follow request → template → CA account precedence and are validated against the product catalog before ordering. Commercial CA orders (SSLMarket) are **asynchronous**: `apply` returns the pending certificate (`status = "pending"`), which is filled in when the CA issues. Destroying the resource **revokes** the certificate where the CA API supports it; SSLMarket TLS certificates are revoked in the SSLmarket portal (the API does not expose TLS revocation).
- `mazevault_ca_account`: Secret credentials (`api_key`, EAB HMAC key, the generic `credentials` map) are stored encrypted by the backend and never returned by the API, but as `Sensitive` attributes they **are stored in the Terraform state**; use `credentials_wo` + `credentials_wo_version` (Terraform 1.11+) to keep them out of it. Non-secret provider policy/configuration belongs in `settings` and is persisted as **plaintext** CA account metadata, for example DigiCert `organization_id`, `server_platform_id`, `dcv_method`, and `certificate_dcv_scope`, or Smallstep `server_url`/`provisioner_name`/`root_fingerprint`. Settings keys that look like secrets are rejected at plan time; self-hosted providers (`smallstep`, `adcs`, `vault`, `est`) must supply their secrets through `credentials` or `credentials_wo`. The `provider_type` argument must use a documented canonical lowercase value with no surrounding whitespace; supported values include external providers, self-hosted providers, and `internal`. Use `mazevault_ca` for normal lifecycle management of the organization's internal root CA.
- `mazevault_certificate` private key custody: `key_storage_mode = "external"` requires a reachable secret-manager integration (`key_integration_id` or the project default). In Orchestrator Mode `local` is rejected by the backend. `private_key_pem` is only populated for `local` custody and is stored in Terraform state (sensitive) — prefer `external` custody whenever the state backend is shared. The `key_*` attributes describe the request and are read back only when unset (import); the name the backend actually used is `private_key_reference`.
- `mazevault_config_template`: Requires the `config_management` license feature. The resource was redefined to the backend contract (`template_type` + `definition`); the former `content`/`format` arguments never worked and are gone.
- `mazevault_entra_integration_scope`: Destroy is state-only — the backend cannot persist an empty `selected_apps` scope and the provider never widens to `legacy_all` implicitly. Bindings disappear when the owning `mazevault_integration` is destroyed. The scope is written only when `scope_mode` or the selected applications change (a write resets all bindings to `pending`); with the default `sync_after_apply = true` a Microsoft Graph synchronisation follows, and a failed synchronisation leaves the scope tracked with `synced = false` and is retried on the next apply.
- `mazevault_agent_project_binding`: The backend keeps one binding per project and agent. `integration_name`, `description`, `auto_assign_discoveries`, `allow_deployment` and `environment` change in place (`PUT /api/v1/agent-integrations/{id}`, `project:write`); a different `project_id` or `agent_id` replaces the binding. An agent already bound to the project is adopted (`adopt_existing`, default `true`): only the options the configuration sets are changed (a warning names them), the others keep their current values, and an adopted binding (`adopted = true`) is left in place on destroy; import the binding instead if Terraform should own and delete it. An option the configuration leaves out is never reset later either; a value cleared on the server shows as drift. `keep_on_destroy = true` removes only the state entry. A binding is not required for `agent_file` / `agent_keystore` / `agent_sync` deployment targets, which accept any agent of the organization. Import: `<project_id>/<agent_id>`.
- `mazevault_agents`: `GET /api/v1/agents/` needs `agent:admin` (there is no read-only agent permission); the data source lists the agents the token may see and filters by `hostname` (case-insensitive) and `status` client-side.
- `mazevault_deployment`: The bootstrap `token` is returned only at creation and stored in Terraform state (sensitive). Destroying the resource soft-deletes the deployment record via `DELETE /api/v1/deployments/{id}`, invalidating the bootstrap token and install script; agents already registered from the deployment are unaffected. A record already deleted externally is treated as absent (idempotent destroy).
- `mazevault_integration`: The `environment` argument is required and forces resource replacement on change (`RequiresReplace`). The backend `UpdateIntegration` endpoint does not accept environment changes; the resource must be recreated. Configurations created with older provider versions that omit `environment` must be updated before applying. Beyond the typed `azure_*` (Azure DevOps) fields, the resource accepts a generic `config` map (non-secret) and `sensitive_config` map (secret, stored in the Terraform state) plus `interactive_auth_method`, so any integration type (Azure Key Vault, Entra, …) can be configured. `sensitive_config` is not refreshed from the server.
- `mazevault_rotation_config` **(BREAKING v2.0)**: The `environment`, `rotation_strategy`, `workflow_steps_json`, `scope`, and `grace_period_minutes` arguments have been removed.  Replace `ttl_hours` with `rotation_interval_days`.  Run `terraform state rm` and re-import if upgrading from v1.x.
- `mazevault_rotation_workflow`: The `scope` and `grace_period_minutes` arguments have been removed; the backend does not accept them on rotation configs.
- `mazevault_certificate`, `mazevault_certificate_rotation_config`, `mazevault_certificate_rotation_target`: an automatic renewal replaces the certificate by a successor with a new id and moves the rotation config and the targets to it. The resources follow the renewal (`metadata.renewed_to`, the renewal history of an archived predecessor): a refresh moves `mazevault_certificate.id` to the current certificate (the issued one stays in `original_id`, `private_key_pem` is cleared because the backend returns a key only at issuance), the config and the targets are read and written on the current certificate, and a `certificate_id` that changed only because of a renewal is no replacement, so `terraform plan` stays empty. Destroy revokes the current certificate. Every refresh makes one extra `GET /certificates/{id}`.
- `mazevault_certificate_rotation_config`: No hard-delete endpoint exists.  Destroying this resource sets `enabled = false` and removes it from Terraform state. Its `post_rotation_actions` are hooks run after the deployment targets with the certificate id only (`webhook`, `api_notification`, `spring_actuator_refresh`/`spring_actuator`, `agent_command`, `iis_recycle`, `shell_script`); any other type, delivery types (`azure_keyvault`, `kubernetes_secret`, …) included, is refused at plan time. Adding or changing a `shell_script`, `agent_command`, `webhook`, `api_notification` or `spring_actuator_refresh` action needs the `postrotation:script` permission (admin only), and such an action runs only when a holder saved it. The backend returns their credentials (`auth_token`, `basic_auth_password`, `secret`) as `********`; the provider keeps the configured value. Certificate delivery on renewal (e.g. writing the renewed certificate into an Azure Key Vault) is a `mazevault_certificate_rotation_target`.
- `mazevault_certificate_rotation_target`: `integration_id` must be an integration of the certificate's own project (the backend refuses a foreign one), `target_type` / `integration_id` / `agent_id` / `database_integration_id` force replacement, `web_server` accepts `server_type` `iis` only (nginx and Apache use an agent file target) and `load_balancer` targets are refused. `target_config_json` is compared leniently: the zero-valued fields the backend adds to the configured section are not drift, a value changed on the server is. A certificate without a private key in MazeVault (custody `none`) can only use the public `content_mode`s. The plan already refuses what the backend would refuse at apply (a missing `agent_id`, keystore / wallet / WebLogic section or secret-manager destination, `password_ref.source = "static"`, whose plaintext would sit in the plan and the state); a key in `target_config_json` the backend does not store (a typo) fails the apply instead of becoming a permanent diff; updates send only the changed fields; `format_mode` accepts only `auto`.
- `mazevault_entra_credential`: the secret value is generated in Entra ID and kept encrypted by MazeVault; it is never returned to Terraform or stored in the state. A rotation replaces the credential by a successor; a refresh follows it (`id` = current, `original_id` = created, `lineage_id` = the first credential of the rotation chain, which finds the current one also after the credentials in between were cleaned up), so the plan stays empty and `credential_id = mazevault_entra_credential.<name>.id` follows too. Destroy deletes the current credential; predecessors in their grace period are removed by MazeVault, an unpromoted staged secondary is not deleted. `mark_app_managed` is one-way: the backend cannot unmark an application.
- `mazevault_entra_application`: searches Entra through the backend with its managed identity (Graph `Application.Read.All`), or with `client_id`/`client_secret` where the backend has none; those are kept in the state as sensitive data source arguments.
- `mazevault_entra_rotation_config`: Follows the rotations of its credential; `credential_id` changes in place within a rotation lineage. No hard-delete endpoint exists.  Destroying this resource sets `rotation_enabled = false` and removes it from Terraform state. `post_rotation_actions` is the single source of truth for post-rotation delivery — if no blocks are defined, nothing is delivered. Key Vault write-back and Spring refresh are expressed as `post_rotation_actions` entries (`type = "azure_keyvault"` / `"spring_actuator_refresh"`), not via separate top-level fields. The `kv_integration_ids`, `secret_name`, `spring_endpoints`, and `webhook_urls` attributes are **read-only computed mirrors** derived from `post_rotation_actions`. Adding or changing a `webhook` or `spring_actuator_refresh` action needs `postrotation:script` (admin only), not only `entra:write`; the backend returns webhook credentials as `********` and the provider keeps the configured value.
- `mazevault_project`: The `type` argument (`secret` or `certificate`) is immutable after creation (`RequiresReplace`); changing it would orphan type-specific resources. Only the `name` is updatable in place (via `PUT /projects/:id`). The former `environment` argument has been removed — projects have per-environment settings, not a single scalar environment.
- `mazevault_certificate_template`: This resource manages a **certificate-category Project Template**. It is created at the organization level (resolved from `project_id`) via `POST /organizations/:id/templates` with category `certificates`, so it appears in the frontend **Project Templates** view. MazeVault automatically creates (or reuses) the underlying certificate template and exposes its ID as the computed `certificate_template_id`. `validity_period` is a whole number of days, written as `<n>d` (e.g. `365d`) or in hours (e.g. `8760h`), and other values are rejected at plan time; `type` maps to the certificate subtype (e.g. `ssl_tls`). `ca_account_id`, `ca_product_id`, `order_years` and `tech_contact` bind the template to a commercial CA account and its order defaults (SSLMarket: `order_years` is the paid subscription length, within which the CA issues follow-up certificates that MazeVault adopts). `id` is the project-template ID.
- `mazevault_environment`: The `name` and `slug` are immutable after creation (`RequiresReplace`). Only `is_production` and `incident_auto_escalation` are updatable in place; the backend PATCH rejects a name-only update.
- `mazevault_secret`: Exactly one of `value`, `value_wo`, or `generate` must be set. `value_wo` requires Terraform 1.11+ and is intended for Terraform ephemeral values; pair it with `value_wo_version` and increment the version to resend a new value. Legacy `value` remains supported but is stored in Terraform state as a sensitive value. With `generate`, the value is produced server-side (crypto/rand, DB/URL-safe charset) and is never returned by the create call — in Orchestrator Mode it is offloaded to the external provider and stored as `names_only`. In standard mode the value is retrievable via the read API.
- `mazevault_secret_rotation_target`: The `config_json` argument must be a valid JSON object encoded as a string (use `jsonencode()` in Terraform). Supplying malformed JSON produces a diagnostic error at apply time and aborts the operation. There is no direct GET-by-ID endpoint; Read uses a list scan which is O(n) in the number of targets. Destroying a target that has already been deleted externally is idempotent and succeeds silently.
- `mazevault_sync_rule`: The backend does not expose a dedicated GET-by-ID endpoint for sync rules. Read() performs a list scan against `/api/v1/projects/:projectId/sync-rules` and locates the matching rule by UUID. This is O(n) in the number of rules per project. Destroy and Update use a separate path `/api/v1/projects/sync-rules/:id` that does not carry the project ID in the URL.
- `mazevault_token`: Manages an external API token (e.g. Jira, Signi) with a **mandatory** `expires_at`. New resources should use Terraform 1.11+ `value_wo` with `value_wo_version`; the write-only value is absent from plan/state and incrementing the version replaces the token. Legacy `value` remains supported but is stored in Terraform state. The provider label is `token_provider` (`provider` is a reserved Terraform root attribute name). Import manages metadata only. `project_id` is immutable. Any replacement deletes the old token and its MazeVault deployment targets, so migration from `value` to `value_wo` must be a controlled operation. In-place value renewal and target redeployment use the MazeVault UI/API renew flow. Requires a **PoC or Enterprise** license (feature `token_management`); without it the API returns HTTP 403.
