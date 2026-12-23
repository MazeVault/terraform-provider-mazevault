# mazevault_api_token

Scoped, long-lived API token bound to a user.

`duration` (default `24h`) may be at most the server maximum `API_TOKEN_MAX_TTL`, `2160h` (90 days) by default; a longer one fails with `400`.

The backend cannot update a token: changing `name`, `scopes` or `duration` plans a replacement, which revokes the old token and issues a new `token` value. Every consumer of the old token must get the new one. `lifecycle { create_before_destroy = true }` issues the new token before the old one is revoked.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/api_token) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/api_token) for the full list of supported arguments and attributes.

## Import

Most `mazevault_api_token` resources can be imported by UUID:

```
terraform import mazevault_api_token.example <uuid>
```
