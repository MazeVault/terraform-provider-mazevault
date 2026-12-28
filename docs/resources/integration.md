# mazevault_integration

External secrets store or deployment target (Azure KV, Kubernetes, …).

`project_id` and `environment` cannot be changed by the API; changing either plans a replacement of the integration.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/integration) for a complete example.
```

## Argument Reference

- `project_id` - (Required, ForceNew) Project that owns the integration.
- `name` - (Required) Name of the integration, unique within the project and environment.
- `type` - (Required) Integration type, e.g. `azure_key_vault` or `identity_provider`. The API ignores a changed type on an existing integration; re-create the integration to change it.
- `provider_name` - (Required) Provider of the integration, e.g. `azure_keyvault` or `entra_id`. The API ignores a changed provider on an existing integration; re-create the integration to change it.
- `environment` - (Required, ForceNew) Environment of the project the integration belongs to.
- `config` - (Optional) Map of non-secret configuration values, all strings (e.g. `vault_url`, `auth_method`, `tenant_id`, `client_id`). Not refreshed from the server, so a change made outside Terraform does not show as drift.
- `sensitive_config` - (Optional, Sensitive) Map of secret configuration values, all strings (e.g. `client_secret`). Merged with `config`; a key set in both takes the value from `sensitive_config`. Not refreshed from the server. Terraform stores the values in its state.
- `interactive_auth_method` - (Optional) Authentication method for operations a signed-in user starts (e.g. `on_behalf_of`). With `on_behalf_of` the server fills in the tenant and client credentials from the SSO configuration.
- `azure_org`, `azure_project`, `azure_mode`, `azure_variable_group_id`, `azure_repo`, `azure_branch`, `azure_file_path` - (Optional, Deprecated) Azure DevOps settings. Azure DevOps integrations are no longer supported and the API refuses them; the arguments will be removed in the next major version of the provider.
- `azure_pat` - (Optional, Sensitive, Deprecated) Azure DevOps personal access token; the same applies.

## Attribute Reference

- `id` - Identifier of the integration.

## Import

Most `mazevault_integration` resources can be imported by UUID:

```
terraform import mazevault_integration.example <uuid>
```
