# mazevault_project

Project grouping secrets, certificates, and integrations under a single RBAC boundary.

A project cannot move to another organization: changing `organization_id` fails at plan time (a replacement would delete the project with every secret in it). To move secrets, create a new `mazevault_project` in the other organization, migrate them, and remove the old project explicitly. The ID is compared case-insensitively.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/project) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/project) for the full list of supported arguments and attributes.

## Import

Most `mazevault_project` resources can be imported by UUID:

```
terraform import mazevault_project.example <uuid>
```
