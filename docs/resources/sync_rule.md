# mazevault_sync_rule

Manages a synchronization rule between MazeVault and an external secret provider (Azure Key Vault, GitHub Actions, GitLab, etc.).

## Example Usage

```hcl
resource "mazevault_sync_rule" "akv_pull" {
  name              = "prod-akv-pull"
  project_id        = var.project_id
  integration_id    = var.akv_integration_id
  target_environment     = "production"
  source_path            = "secrets/myapp/"
  key_transform_template = "app-{{key}}"
  conflict_strategy      = "mazevault_wins"
  sync_direction    = "pull"
  sync_mode         = "incremental"
}
```

## Argument Reference

- `name` - (Required) Human-readable name for the sync rule.
- `project_id` - (Required) The project this sync rule belongs to. Immutable (forces replacement).
- `integration_id` - (Required) The integration (Azure KV, GitHub Actions, etc.) used for synchronization.
- `target_environment` - (Optional) The MazeVault environment to synchronize secrets into (e.g. `production`, `staging`).
- `source_path` - (Optional) Path prefix in the external system (e.g. `/secret/data/myapp` or `secrets/APP_`).
- `key_transform_template` - (Optional) Template for transforming key names, sent as the backend's `key_transform.template`. It must contain exactly one `{{key}}` placeholder (e.g. `app-{{key}}`; `{{secret_key}}` and `{{source_key}}` are accepted as aliases). Removing the attribute clears the transform on the backend.
- `conflict_strategy` - (Optional) How to resolve conflicts: `manual_resolution`, `mazevault_wins`, `external_wins`, `most_recent_wins`. Defaults to `manual_resolution`. Removing the argument keeps the current value.
- `sync_direction` - (Optional) Direction of synchronization: `pull` (external → MazeVault), `push` (MazeVault → external), `bidirectional`. Defaults to `pull`. Removing the argument keeps the current value.
- `sync_mode` - (Optional) Sync granularity: `incremental` (changes only) or `full_sync` (reconcile all). Defaults to `incremental`. Removing the argument keeps the current value.

## Attribute Reference

- `id` - The unique identifier of the sync rule.

## Import

Sync rules can be imported using their UUID:

```
terraform import mazevault_sync_rule.akv_pull <sync-rule-uuid>
```
