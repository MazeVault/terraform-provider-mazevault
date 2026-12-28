# mazevault_environment

Named environment definition scoping secrets and integrations (e.g. production, staging).

## Example Usage

```hcl
# See the [Terraform Registry documentation](https://registry.terraform.io/providers/MazeVault/mazevault/latest/docs/resources/environment) for a complete example.
```

## Argument Reference

- `organization_id` - (Required, ForceNew) Organization that owns the environment.
- `name` - (Required, ForceNew) Name of the environment (e.g. `production`).
- `slug` - (Optional, ForceNew) Identifier of the environment. Not set: derived from `name` in lowercase, with every run of other characters than letters `a`-`z` and digits replaced by a hyphen.
- `is_production` - (Optional) Whether the environment is a production one. Not set: a new environment gets `true` when its slug is `production`, otherwise `false`.
- `incident_auto_escalation` - (Optional) Whether incidents in the environment are escalated automatically. Not set: a new environment gets `true`.

## Attribute Reference

- `id` - Identifier of the environment.

## Import

An environment is imported by the ID of its organization and its name, joined by a slash:

```
terraform import mazevault_environment.example <organization_id>/<environment_name>
```
