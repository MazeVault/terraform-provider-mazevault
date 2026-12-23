# mazevault_entra_credential

Creates a client secret on a Microsoft Entra ID application registration that a project Entra integration synchronised ([`mazevault_entra_integration_scope`](entra_integration_scope.md), [`data.mazevault_entra_app_registration`](../data-sources/entra_app_registration.md)). MazeVault generates the secret in Entra ID and keeps the value encrypted; the value is never returned to Terraform and nothing of it is stored in the state. The new secret becomes the application's primary credential in MazeVault, so [`mazevault_entra_rotation_config`](entra_rotation_config.md) can rotate it.

Create and destroy call Microsoft Graph under the Entra ID identity of the API token's owner (On-Behalf-Of), as a manual change in MazeVault does: the owner needs a valid Entra ID sign-in, otherwise the API answers `403` `ENTRA_SIGN_IN_REQUIRED`, and Graph allows the change only to an owner of the application or a holder of the Entra role Application Administrator or Cloud Application Administrator.

Its `id` is known after create, so a rotation config (and its Key Vault delivery) references it directly — no `for_each` over credential IDs that are known only after apply.

## Example Usage

```hcl
data "mazevault_entra_application" "payments" {
  project_id   = mazevault_project.payments.id
  display_name = "APP_PAYMENTS_PROD"
}

resource "mazevault_entra_integration_scope" "payments" {
  integration_id = mazevault_integration.entra.id
  selected_apps = [{
    app_id       = data.mazevault_entra_application.payments.app_id
    object_id    = data.mazevault_entra_application.payments.object_id
    display_name = data.mazevault_entra_application.payments.display_name
  }]
}

data "mazevault_entra_app_registration" "payments" {
  # the reference makes Terraform read it after the scope was synchronised
  integration_id = mazevault_entra_integration_scope.payments.integration_id
  app_id         = data.mazevault_entra_application.payments.app_id
}

resource "mazevault_entra_credential" "payments" {
  app_registration_id = data.mazevault_entra_app_registration.payments.id
  display_name        = "mazevault-managed"
  validity_days       = 90
  mark_app_managed    = true
}

resource "mazevault_entra_rotation_config" "payments" {
  credential_id               = mazevault_entra_credential.payments.id
  rotation_days_before_expiry = 30
  grace_period_days           = 7

  post_rotation_actions {
    type = "azure_keyvault"
    config = {
      integration_id = mazevault_integration.kv.id
      secret_name    = "payments-client-secret"
    }
  }
}
```

## Argument Reference

- `app_registration_id` - (Required, ForceNew) MazeVault ID of the application registration (`data.mazevault_entra_app_registration.<name>.id`), not the Entra application (client) ID.
- `display_name` - (Required, ForceNew) Description of the secret in Entra ID. It describes the secret this resource created; a rotation names the successor after it (`<name>-rotated-<time>`, `<name>-staged-<time>`), which is not a change.
- `validity_days` - (Optional, ForceNew) Lifetime of the secret in days. The backend uses one year when it is omitted (or not positive). Rotations set the lifetime of the successors themselves. Setting it where the state has none (after an import) only records it.
- `mark_app_managed` - (Optional) Mark the application registration as managed by MazeVault before the secret is created (`POST /entra/apps/{id}/mark-managed`). Rotation preflight blocks every rotation of an application that a synchronisation discovered but nobody opted in. Defaults to `false`. Switching it on later marks the application in place. It is **one-way**: the backend cannot unmark an application, so setting it back to `false` (a warning) or destroying the resource leaves the application managed.

## Attribute Reference

- `id` - MazeVault ID of the current credential. A refresh after a rotation sets it to the successor.
- `original_id` - MazeVault ID of the credential this resource created (or imported); it does not change on rotation.
- `lineage_id` - Rotation lineage: the MazeVault ID of the first credential of the rotation chain, which every successor carries.
- `key_id` - Entra key ID of the current secret.
- `end_date` - RFC 3339 expiry of the current secret.
- `status` - MazeVault status of the current secret (`active`, `pending_verification`, ...).

## Rotation

A rotation replaces the credential by a successor with a new MazeVault ID (`successor_credential_id` on the old credential, set once the successor is the primary — with staged rotation after the promotion). A refresh follows that lineage, also across any number of credentials that MazeVault cleaned up after their grace period between two refreshes (through `lineage_id`), so `terraform plan` stays empty and references such as `credential_id = mazevault_entra_credential.<name>.id` follow the rotation. Only the server-owned attributes change; `display_name` and `validity_days` stay what Terraform requested.

`terraform destroy` deletes the **current** credential in Entra ID and MazeVault. Predecessors still in their grace period are removed by MazeVault when the grace period ends. A staged secondary that has not been promoted yet is not the current credential and is not deleted.

## Import

```
terraform import mazevault_entra_credential.payments <app_registration_id>/<credential_id>
```

`display_name` is read from the backend without the suffixes rotations append, so a configuration with the name the credential was created with plans no change. `validity_days` stays unset (the backend does not answer it) and the configuration's value is recorded in place without replacing the credential; `mark_app_managed` is `false` after an import.
