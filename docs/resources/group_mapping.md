# mazevault_group_mapping

Maps an external IdP group (Entra, LDAP) to a MazeVault RBAC role.

`provider_id` (Required) is the identity provider the group belongs to; the backend rejects a mapping without it, so a configuration without it fails at plan time. Changing it, `group_name` or `role_id` re-creates the mapping (the API cannot update a mapping); adding it to a state written by an older provider version does not (the value is read from the backend). IDs are compared case-insensitively. `group_name` is the external identifier of the identity provider group; it is sent as the backend's `group_external_id` (and `group_display_name`) and read back from `group_external_id`.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/group_mapping) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/group_mapping) for the full list of supported arguments and attributes.

## Import

Most `mazevault_group_mapping` resources can be imported by UUID:

```
terraform import mazevault_group_mapping.example <uuid>
```
