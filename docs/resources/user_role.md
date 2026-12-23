# mazevault_user_role

Assigns an RBAC role to a user globally, in one organization (`organization_id`) or in one project (`project_id`). The role applies in every environment of its scope; the former `environment` argument has been removed.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/user_role) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/user_role) for the full list of supported arguments and attributes.

## Import

Most `mazevault_user_role` resources can be imported by UUID:

```
terraform import mazevault_user_role.example <uuid>
```
