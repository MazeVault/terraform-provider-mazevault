# mazevault_organization

Top-level organization settings (name, plan, contact).

MazeVault has a single organization. Creating this resource never adds another one: it takes over the existing organization and sets its name.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/organization) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/organization) for the full list of supported arguments and attributes.

## Delete

The MazeVault API cannot delete organizations. `terraform destroy` removes the resource from Terraform state with a warning and sends no request; the organization remains in MazeVault.

## Import

Most `mazevault_organization` resources can be imported by UUID:

```
terraform import mazevault_organization.example <uuid>
```
