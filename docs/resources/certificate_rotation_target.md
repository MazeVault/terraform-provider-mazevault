# mazevault_certificate_rotation_target

Deployment target of a certificate: where the renewed certificate (and, by `content_mode`, its chain and private key) is delivered after every renewal and on a manual sync. This is the certificate counterpart of `mazevault_secret_rotation_target` and the **only delivery mechanism the renewal runs** — the `post_rotation_actions` of `mazevault_certificate_rotation_config` are notifications (webhook, Spring actuator, agent command, IIS recycle) and cannot carry certificate material.

Each target projects a rotation resource of kind `certificate_deployment` (`rotation_resource_id`), the handle the rotation dashboards, approval policies (`trigger_type = "certificate_deployment"`) and `data.mazevault_rotation_resources` use.

## Example Usage

```hcl
# Renewed certificate (full chain + key) into the project's Azure Key Vault integration.
resource "mazevault_certificate_rotation_target" "kv" {
  certificate_id = mazevault_certificate.web.id
  target_type    = "secret_manager"
  integration_id = mazevault_integration.kv.id # must be an integration of the certificate's project
  content_mode   = "full_chain_with_key"

  target_config_json = jsonencode({
    secret_manager = {
      target_secret_name = "web-tls"
    }
  })
}

# Public chain of a certificate issued from an uploaded CSR (MazeVault never held its key) into another MazeVault
# project as a secret. The caller needs secret:write in the target project.
resource "mazevault_certificate_rotation_target" "cross_project" {
  certificate_id = mazevault_certificate.uploaded_csr.id
  target_type    = "secret_manager"
  content_mode   = "public_chain"

  target_config_json = jsonencode({
    secret_manager = {
      target_project_id  = mazevault_project.payments.id
      target_environment = "dev"
      target_secret_name = "PARTNER_TLS_CHAIN"
    }
  })
}

# PEM files on an agent host, with a reload.
resource "mazevault_certificate_rotation_target" "nginx" {
  certificate_id = mazevault_certificate.web.id
  target_type    = "agent_file"
  agent_id       = var.agent_id

  target_config_json = jsonencode({
    file = {
      cert_path            = "/etc/nginx/tls/web.crt"
      key_path             = "/etc/nginx/tls/web.key"
      file_permissions     = "0640"
      post_install_command = "systemctl reload nginx"
    }
  })
}
```

## Argument Reference

- `certificate_id` - (Required) Certificate the target belongs to. A refresh stores the current certificate of its renewal lineage (see [Automatic renewal](#automatic-renewal)). Changing it to a certificate of another lineage forces a new target; an id of the same lineage (a predecessor) is an in-place change.
- `target_type` - (Required, ForceNew) Delivery mechanism: `secret_manager`, `kubernetes_secret`, `agent_keystore`, `agent_file`, `database` (Oracle wallet), `weblogic` or `web_server` (switches the https binding of an IIS site on the agent host). The backend refuses `load_balancer` with the working alternative (an agent file / keystore target), so the provider rejects it at plan time.
- `integration_id` - (Optional, ForceNew) `secret_manager` integration (Azure Key Vault) that receives the certificate. It must belong to the certificate's own project; the backend refuses a foreign one.
- `agent_id` - (Optional, ForceNew) Agent on the destination host; required by `agent_keystore`, `agent_file`, `database`, `weblogic` and `web_server` (checked at plan time).
- `database_integration_id` - (Optional, ForceNew) Database integration of a `database` target.
- `content_mode` - (Optional) `full_chain_with_key` (default), `public_chain`, `public_only`, `key_only` or `custom`. A certificate whose private key MazeVault does not hold (custody `none`, for example issued from an uploaded CSR) can only use the public modes — the renewal fails the target otherwise.
- `target_config_json` - (Required) Type-specific configuration as a JSON object (`jsonencode()`), keyed by section:
  - `secret_manager`: `target_secret_name` (the Key Vault secret / MazeVault secret key), `target_project_id` and `target_environment` (MazeVault project destination when `integration_id` is not set), `sync_certificate`, `sync_private_key`, `sync_ca_bundle`, `auto_sync_on_renewal`.
  - `kubernetes`: `namespace`, `secret_name`, `secret_type`, `cert_key`, `key_key`, `chain_key`, `create_if_missing`.
  - `keystore`: `keystore_path`, `keystore_type` (`jks`, `pkcs12`, `windows_my`, `windows_root`, `windows_ca`), `alias`, `password_ref`, `backup_enabled`, `backup_retention_days`, `post_install_command`.
  - `file`: `cert_path`, `key_path`, `chain_path`, `bundle_path`, `file_permissions`, `owner_user`, `owner_group`, `post_install_command`.
  - `database`: `wallet_path` and the Oracle wallet options; `weblogic`: the admin server options; `web_server`: `server_type = "iis"` with `iis_site_name`, optional `iis_binding` and `iis_sni_hostname`.

  The plan refuses what the backend would refuse when the target is saved: an `agent_keystore` target without a `keystore` section (or without `keystore_path` for JKS / PKCS12), a `secret_manager` target without `integration_id` or `secret_manager.target_project_id`, or without a secret name (`target_secret_name`; `target_secret_id` only for a MazeVault project destination), a `database` target without `wallet_path` or for another engine than Oracle, a `weblogic` target the backend's WebLogic checks refuse, and a `web_server` target without a `web_server` section or with a `server_type` other than `iis` (nginx and Apache use an `agent_file` target with a reload command; the site name and binding formats are checked by the backend on apply). A password reference (`password_ref`, `wallet_password_ref`, `admin_password_ref`, `trust_store_password_ref`, ...) with `source = "static"` is refused as well: its `secret_path` is the password itself and would be stored in the plan and the state — reference a MazeVault secret (`source = "mazevault"`, `secret_id`) or a Key Vault secret (`source = "keyvault"`, `integration_id`, `secret_path`). A key the backend's typed sections do not have (a typo) is dropped by the backend; the apply then fails and names it (a created target is kept as tainted and replaced by the next apply).
- `format_mode` - (Optional) Only `auto` (default: the format follows the destination). The backend has no explicit format conversion.
- `conflict_strategy` - (Optional) `inherit` (default), `overwrite`, `skip` or `fail`.
- `enabled` - (Optional) Defaults to `true`. An update sends only the changed fields, so a legacy target with a configuration the backend no longer accepts can still be disabled.
- `sync_on_renewal` - (Optional) Defaults to `true`; `false` leaves only manual syncs.
- `priority` - (Optional) Delivery order among the certificate's targets, lower first. Defaults to 0.

## Attribute Reference

- `id` - Target UUID.
- `rotation_resource_id` - UUID of the target's rotation resource (kind `certificate_deployment`).
- `last_sync_status`, `last_sync_at`, `last_sync_error` - Outcome of the last delivery (empty before the first one).

## Automatic renewal

A renewal moves the target (same `id`) to the successor certificate. A refresh finds it there and stores the successor in `certificate_id` — the same value `mazevault_certificate.<name>.id` holds after the certificate's own refresh — so the plan stays empty, the next apply updates the target on the successor, and `terraform destroy` deletes it there (also when the state still names the predecessor). A create or update that meets a certificate superseded in the meantime (`409 certificate_superseded`) is repeated on the successor the backend names.

When the renewal was told not to transfer deployment targets, the target stays on the superseded certificate: a refresh keeps it there, a configuration naming the successor creates a new target on the successor, and destroying the old one finishes with a warning (the superseded certificate accepts no changes and no longer delivers to it).

Reference the certificate resource (`certificate_id = mazevault_certificate.<name>.id`). A literal id of a predecessor stays an in-place change on every plan, because the refresh stores the current certificate.

## Drift

The backend stores `target_config` in a typed structure and answers every field of the section you configured; the fields you did not write come back as their zero values (`""`, `false`) and are **not** reported as drift. A field changed on the server (in the UI, by a sync) is: the plan then restores your document. An imported target stores the document without the zero-valued fields, so the first plan after an import changes `target_config_json` in place only when your configuration spells out such a field.

## Import

```
terraform import mazevault_certificate_rotation_target.example <certificate_id>/<target_id>
```
