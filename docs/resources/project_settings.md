# mazevault_project_settings

Per-project operational settings: retention policy, sync preferences, notifications.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/project_settings) for a complete example.
```

## Argument Reference

- `project_id` - (Required, ForceNew) Project the settings belong to (one settings object per project; create upserts).
- `retention_days` - (Optional) Secret version retention.
- `slack_channel` - (Optional) Slack channel for notifications.
- `owner_email` - (Optional) Owner used for escalation notifications.
- `sync_enabled` - (Deprecated) The backend neither stores nor evaluates a per-project synchronisation override — synchronisation is configured on the organization. The value is kept in state only and never causes a diff; it will be removed.

`sync_interval_minutes` was removed: no synchronisation ever used it. Delete it from your configuration, otherwise Terraform stops with `Unsupported argument`.

## Import

Most `mazevault_project_settings` resources can be imported by UUID:

```
terraform import mazevault_project_settings.example <uuid>
```
