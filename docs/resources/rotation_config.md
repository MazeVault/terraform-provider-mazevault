# mazevault_rotation_config

Full rotation pipeline configuration for a secret (v2: interval, schedule, post-actions).

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/rotation_config) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/rotation_config) for the full list of supported arguments and attributes.

## Notes

`mazevault_rotation_config` and `mazevault_rotation_workflow` manage the same rotation configuration of a secret. Use only one of them per secret: two resources on one secret overwrite each other's settings.

`notification_emails` and the `post_actions` blocks are the whole list: leaving them out of the configuration (or `notification_emails = []`) clears them in MazeVault at the next apply, including addresses or actions added outside Terraform. A list emptied outside Terraform shows up as a difference in the next plan.

## Import

Most `mazevault_rotation_config` resources can be imported by UUID:

```
terraform import mazevault_rotation_config.example <uuid>
```
