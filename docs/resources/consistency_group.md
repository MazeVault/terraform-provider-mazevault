# mazevault_consistency_group

Cross-environment secret parity monitor — alerts on drift between environments.

Changing `project_id` plans a replacement of the group (the API cannot move a group to another project).

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/consistency_group) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/consistency_group) for the full list of supported arguments and attributes.

## Import

Most `mazevault_consistency_group` resources can be imported by UUID:

```
terraform import mazevault_consistency_group.example <uuid>
```
