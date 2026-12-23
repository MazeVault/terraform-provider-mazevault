# mazevault_role

Custom RBAC role with a named permission set.

The MazeVault API can neither change nor delete a role. Changing `display_name`, `description` or `permissions` while keeping `name` therefore fails at plan time: change the role in MazeVault (and the configuration to match), or give it a new `name`, which creates a new role (the old one stays in MazeVault). A create that finds a role with the same `name` adopts it only when its values match the configuration.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/role) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/role) for the full list of supported arguments and attributes.

## Import

Most `mazevault_role` resources can be imported by UUID:

```
terraform import mazevault_role.example <uuid>
```
