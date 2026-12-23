# mazevault_integration

External secrets store or deployment target (Azure KV, AWS SM, Kubernetes, HashiCorp Vault, …).

`project_id` and `environment` cannot be changed by the API; changing either plans a replacement of the integration.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/integration) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/integration) for the full list of supported arguments and attributes.

## Import

Most `mazevault_integration` resources can be imported by UUID:

```
terraform import mazevault_integration.example <uuid>
```
