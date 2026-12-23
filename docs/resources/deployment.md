# mazevault_deployment

Agent deployment bootstrap package (OS type, mode, gateway URL, auto-update).

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/deployment) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/deployment) for the full list of supported arguments and attributes.

- `auto_update` (Optional) – whether the agent updates itself. Default `true` (the backend stores `true` when it is left out); it cannot be changed on an existing deployment.

Bootstrap token lifetime and use limit (changing either creates a new deployment and token):

- `expires_in_days` (Optional) – days until the bootstrap token expires (1–3650); `0` = never. Unset: 30 days.
- `max_uses` (Optional) – how many agents may register with the token (1–1000000); `0` or unset = unlimited.
- `expires_at` (Computed) – the token's expiry (RFC 3339), empty when it never expires.

One token for many hosts (mass rollout through deb, rpm or msi packages) works with `max_uses = 0`; give it an expiry or a use limit unless it has to stay valid indefinitely.

```hcl
resource "mazevault_deployment" "fleet" {
  organization_id = mazevault_organization.main.id
  name            = "linux-fleet"
  os_type         = "linux"
  expires_in_days = 14
  max_uses        = 500
}
```

## Import

Deployments are listed per organization, so the import ID names the organization and the deployment:

```
terraform import mazevault_deployment.example <organization_id>/<deployment_id>
```
