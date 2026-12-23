# mazevault_rotation_workflow

Simple rotation schedule for a secret with gateway-targeted post-rotation actions.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/rotation_workflow) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/rotation_workflow) for the full list of supported arguments and attributes.

## Notes

`mazevault_rotation_workflow` and `mazevault_rotation_config` manage the same rotation configuration of a secret. Use only one of them per secret: two resources on one secret overwrite each other's settings.

The `post_rotation_actions` blocks are the whole list: leaving them out of the configuration clears the actions in MazeVault at the next apply, including actions added outside Terraform.

`ttl_hours` must be a positive multiple of 24: the backend stores the rotation interval in whole days (sent as `rotation_interval_days`). `environment` is stored as the rotation's target environment (sent with an update right after the create) and read back from the rotation resource's environment scope.

## Import

Most `mazevault_rotation_workflow` resources can be imported by UUID:

```
terraform import mazevault_rotation_workflow.example <uuid>
```
