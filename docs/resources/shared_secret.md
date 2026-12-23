# mazevault_shared_secret

One-time share link exposing a single secret value to an unauthenticated recipient.

The provider reads the value of the secret named by `secret_id` when the share is created and sends it to the share; the value is never stored in Terraform state. A secret whose value the server cannot read (zero-knowledge, names-only or external) cannot be shared and fails with an error.

A share cannot be changed: changing `secret_id`, `ttl_hours`, `max_views`, `content_type` or `recipient_email` creates a new share link. The old link is not revoked (the API has no delete for shares) and stays valid until it expires or is claimed.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/shared_secret) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/shared_secret) for the full list of supported arguments and attributes.

## Import

A share is imported by its ID and the ID of the shared secret, joined by a slash (the public share metadata does not name the secret):

```
terraform import mazevault_shared_secret.example <share_id>/<secret_id>
```

Destroying the resource revokes the share link (an already expired or claimed share is treated as gone).
