# mazevault_secret_link

Links a secret to an external integration for write-back (Azure KV, AWS SM, GitHub Actions, …).

The API cannot update a secret link: changing any argument re-creates the link (delete and create).

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/secret_link) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/secret_link) for the full list of supported arguments and attributes.

- `database` (optional): the database the MongoDB user `database_username` is defined in. Required for a link to a MongoDB integration: the API refuses the link without it. Other integrations ignore it. A MongoDB link created before this argument existed has no database, and its rotation is refused until the link is re-created with one.

```hcl
resource "mazevault_secret_link" "orders_app" {
  secret_id         = mazevault_secret.orders_app.id
  integration_id    = mazevault_integration.orders_mongo.id
  database_username = "orders_app"
  database          = "orders"
}
```

## Import

Most `mazevault_secret_link` resources can be imported by UUID:

```
terraform import mazevault_secret_link.example <uuid>
```
