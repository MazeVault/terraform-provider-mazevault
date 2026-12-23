# mazevault_users

List the users the provider token may see: every user with a global `role:read`, otherwise the members of the
organizations where the token holds `role:read` (a project grant: the members of the project's organization). Each
user carries `organization_ids` (empty for an instance user).

## Example Usage

```hcl
data "mazevault_users" "example" {
  # Refer to the Terraform Registry for required arguments.
}
```

## Argument Reference

See the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/data-sources/users) for the full argument and attribute reference.
