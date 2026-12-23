# mazevault_config_template

Organization config-management template: a typed JSON definition (secret pattern, parser, exclusion rule, discovery policy or resource visibility policy) used by agent config discovery.

- `template_type` (Required): `naming_convention`, `secret_pattern`, `secret_naming_policy`, `parser`, `exclusion_rule`, `discovery_policy` or `resource_visibility_policy`.
- `definition` (Required) must be a JSON object (use `jsonencode({...})`). The backend validates it against `template_type` before every write.
- `is_active` (optional, computed), `is_default` (optional, computed) and `priority` (optional, computed) are the template's lifecycle fields. When omitted they keep the backend defaults (`is_active = true`, `priority = 100`). A zero `priority` is skipped by the backend on create, so its default applies instead.

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/config_template) for a complete example.
```

## Argument Reference

Refer to the [Terraform Registry](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/config_template) for the full list of supported arguments and attributes.

## Import

Most `mazevault_config_template` resources can be imported by UUID:

```
terraform import mazevault_config_template.example <uuid>
```
