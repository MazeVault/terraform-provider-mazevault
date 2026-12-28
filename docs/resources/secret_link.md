# mazevault_secret_link

Links a secret to an external integration for write-back (Azure KV, …).

The API cannot update a secret link: changing any argument re-creates the link (delete and create).

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/secret_link) for a complete example.
```

## Argument Reference

Every argument forces a replacement of the link when it changes.

- `secret_id` (required): the secret to link.
- `integration_id` (required): the integration to link it to. It must belong to the secret's project and environment.
- `database_username` (optional): for a database integration, the database user whose password the secret holds. It may not be the integration's own admin account.
- `target_path` (optional): for an agent integration, path of the file on the agent's host that receives the value.
- `file_format` (optional): for an agent integration, format of that file: `json`, `yaml` or `env`.
- `secret_key` (optional): for an agent integration, name of the key in that file.
- `variable_name` (optional): name of the secret in the external store, used when MazeVault checks it for changes made outside MazeVault. When it is not set, `secret_key` is used.
- `environment` (optional): environment label stored with the link. It does not change which environment the integration belongs to.
- `database` (optional): the database the MongoDB user `database_username` is defined in. Required for a link to a MongoDB integration: the API refuses the link without it. Other integrations ignore it. A MongoDB link created before this argument existed has no database, and its rotation is refused until the link is re-created with one.

```hcl
resource "mazevault_secret_link" "orders_app" {
  secret_id         = mazevault_secret.orders_app.id
  integration_id    = mazevault_integration.orders_mongo.id
  database_username = "orders_app"
  database          = "orders"
}
```

## Attribute Reference

- `id` - Identifier of the link.

## Import

`mazevault_secret_link` does not support import.
