# mazevault_certificate_rotation_config

Manages the automatic renewal configuration for a certificate managed by MazeVault.

This resource controls when and how a certificate is automatically renewed: lead time before expiry, retry behaviour, post-renewal notifications, and actions to run after a successful renewal.

> **No hard-delete:** Destroying this resource disables automatic rotation (`enabled = false`) and removes it from Terraform state. The backend record is **not** deleted. To re-enable rotation, re-apply or re-import the resource.

## Example Usage

### Minimal — enable renewal with default settings

```hcl
resource "mazevault_certificate_rotation_config" "web_tls" {
  certificate_id = var.web_tls_cert_id
}
```

### Full configuration with notifications and a post-renewal webhook

```hcl
resource "mazevault_certificate_rotation_config" "web_tls" {
  certificate_id     = var.web_tls_cert_id
  enabled            = true
  max_retry_attempts = 5
  retry_delay_seconds = 120
  timeout_minutes    = 15
  notification_emails = ["ops@example.com", "pki@example.com"]

  post_rotation_actions {
    type       = "webhook"
    order      = 1
    on_failure = "warn"
    config = {
      url     = "https://hooks.example.com/cert-renewed"
      method  = "POST"
    }
  }

  post_rotation_actions {
    type       = "agent_command"
    order      = 2
    on_failure = "continue"
    config = {
      agent_id = var.web01_agent_id # the agent of the host that received the certificate
      command  = "nginx -s reload"
    }
  }
}
```

### Cron-scheduled renewal

```hcl
resource "mazevault_certificate_rotation_config" "internal_ca" {
  certificate_id = var.internal_ca_cert_id
  enabled        = true
  schedule       = "0 2 * * 0"  # Every Sunday at 02:00 UTC
}
```

### Deliver the renewed certificate into an Azure Key Vault

Delivery is **not** a post-rotation action: the certificate post-rotation context carries no
material, so a `type = "azure_keyvault"` (or `kubernetes_secret`) action would fail after
every renewal — the provider refuses it at plan time. Declare a
[`mazevault_certificate_rotation_target`](certificate_rotation_target.md) on the certificate
instead; the renewal runs every enabled target (`sync_on_renewal = true`) and a manual sync is
available from the certificate's **Rotation Targets** tab.

```hcl
resource "mazevault_certificate_rotation_config" "app_tls" {
  certificate_id    = mazevault_certificate.app_tls.id
  enabled           = true
}

resource "mazevault_certificate_rotation_target" "app_tls_kv" {
  certificate_id = mazevault_certificate.app_tls.id
  target_type    = "secret_manager"
  integration_id = mazevault_integration.kv.id # an integration of the certificate's project
  content_mode   = "full_chain_with_key"
  target_config_json = jsonencode({
    secret_manager = { target_secret_name = "app-tls" }
  })
}
```

## Argument Reference

- `certificate_id` - (Required) The UUID of the certificate to configure. A refresh stores the current certificate of its renewal lineage (see the note below the attribute reference). Changing it to a certificate of another lineage destroys and recreates the resource.
- `enabled` - (Optional) Whether automatic renewal is enabled. Defaults to `true`.
- `schedule` - (Optional) Cron expression for scheduled renewal (e.g. `"0 3 * * *"`). When set, takes precedence over `renewal_lead_days`-based trigger timing.
- `renewal_lead_days` - (Optional, **Deprecated**) Stored, but the renewal scheduler does not read it. Set the lead days with `mazevault_renewal_policy.lead_days`, on the certificate or on the CA account. Defaults to `30`.
- `max_retry_attempts` - (Optional) Maximum number of retry attempts on failure. Defaults to `3`.
- `retry_delay_seconds` - (Optional) Delay in seconds between retry attempts. Defaults to `60`.
- `timeout_minutes` - (Optional) Maximum time in minutes one attempt of the renewal workflow may run on a gateway before it is considered timed out, from `1` to `60`. Defaults to `10`.
- `notification_emails` - (Optional) List of e-mail addresses to notify after a renewal event. Computed: leaving it out keeps the addresses stored in MazeVault; `notification_emails = []` clears them.
- `post_rotation_actions` - (Optional) Ordered list of actions to execute after a successful renewal. See [Post-Rotation Actions](#post-rotation-actions) below. The blocks are the whole list: leaving them out clears the actions in MazeVault at the next apply, including actions added outside Terraform.

### Post-Rotation Actions

Post-rotation actions are **hooks** that run after the certificate's deployment targets succeeded; they receive only the certificate id, never key material. Deliver the renewed certificate (Key Vault, Kubernetes Secret, keystores, PEM files on a host) with the certificate's deployment targets (`POST /certificates/{id}/targets`) — the backend refuses delivery step types here with HTTP 400. Actions that need the host (`agent_command`, `iis_recycle`, `shell_script`) run on the gateway that serves the certificate's environment (the agent is connected to that gateway) or on the gateway named by `gateway_id`; notifications run on the primary unless pinned.

Each `post_rotation_actions` block supports:

- `type` - (Required) Action type: `webhook`, `api_notification`, `spring_actuator_refresh` (or `spring_actuator`), `agent_command`, `iis_recycle`, `shell_script`. Any other type is refused at plan time and by the backend. The delivery step types (`azure_keyvault`, `kubernetes_secret`, `certificate_to_keyvault`, `fetch_keyvault_secret`, `aws_secrets_manager`, `gcp_secret_manager`, `oci_vault`, `agent_secret_sync`, `agent_file_sync`, `agent_keystore_sync`, `oracle_wallet_deploy`, `weblogic_deploy`) deliver certificate material and cannot run as a post-rotation action (it receives only the certificate id) — deliver the renewed certificate with `mazevault_certificate_rotation_target`.
- `config` - (Optional) String key/value map with action-specific configuration: `webhook` → `url`; `spring_actuator*` → `actuator_url`; `api_notification` → `url`, `method`; `agent_command` → `agent_id`, `command` (optional `args`); `iis_recycle` → `agent_id`, `app_pool`; `shell_script` → `script_path` or `script_inline`. The agent of `agent_id` must be registered in the certificate's organization.
- `order` - (Optional) Execution order. Lower numbers run first.
- `on_failure` - (Optional) Behaviour when this action fails after its retries: `abort` (stop the remaining actions and mark the execution for operator attention), `warn` (log and continue) or `continue` (default). Other values are rejected at plan time.
- `gateway_id` - (Optional) Run this action on a specific gateway instead of the one serving the certificate's environment. Required for `shell_script` (scripts run only on a gateway, never on the MazeVault server or on an agent; the gateway runs them as an unprivileged user and only when it is started with `MAZEVAULT_GATEWAY_ALLOW_SCRIPTS=true`, otherwise the action fails when it runs). It must be a registered remote gateway that serves the certificate's environment, or `target_environment` when set; otherwise apply fails with 400. A pinned gateway that is not ready when the action runs fails the action at once.
- `target_environment` - (Optional) Override the environment used to resolve the gateway that runs this action.

## Attribute Reference

In addition to all arguments above, the following computed attributes are exported:

- `id` - The unique identifier of the rotation config record.
- `config_initialized` - Whether the rotation config has been fully initialised by the backend.
- `last_rotated_at` - RFC 3339 timestamp of the last successful renewal.
- `next_rotation_at` - RFC 3339 timestamp of the next scheduled renewal.

~> **After an automatic renewal** the backend marks the certificate `superseded` and moves the rotation configuration (same `id`) to the successor certificate. A refresh follows it and stores the successor in `certificate_id` — the value `mazevault_certificate.<name>.id` holds after the certificate's own refresh — so the plan stays empty, the next apply updates the configuration of the successor, and `terraform destroy` disables it there (also when the state still names the predecessor). A write that meets a certificate superseded in the meantime (`409 certificate_superseded`) is repeated on the successor the backend names. Changing `certificate_id` to a certificate of another lineage replaces the resource; an id of the same lineage is an in-place change.

## Import

Certificate rotation configs can be imported using the **certificate UUID**:

```
terraform import mazevault_certificate_rotation_config.web_tls <certificate-uuid>
```

The import ID is the `certificate_id`, **not** the rotation config record `id`.
