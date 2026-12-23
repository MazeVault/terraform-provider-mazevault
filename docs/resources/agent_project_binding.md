# mazevault_agent_project_binding

Binds a registered agent to a project. The project's *Integrations* page then lists the agent and, with `auto_assign_discoveries`, discovery assigns the certificates the agent finds to the project.

A binding is **not** required for deploying to the agent's host: `mazevault_certificate_rotation_target` (`agent_file`, `agent_keystore`) and `mazevault_secret_rotation_target` (`agent_sync`) accept any agent of the resource's organization.

## Example Usage

```hcl
data "mazevault_agents" "web01" {
  hostname = "web01.corp.example"
  status   = "active"
}

resource "mazevault_agent_project_binding" "web01" {
  project_id              = mazevault_project.web.id
  agent_id                = one(data.mazevault_agents.web01.agents).id
  integration_name        = "web01 (nginx)"
  auto_assign_discoveries = true
  environment             = "production"

  # Test data: never detach an agent operators rely on when the seed is destroyed.
  keep_on_destroy = true
}
```

## Argument Reference

- `project_id` - (Required, ForceNew) The project.
- `agent_id` - (Required, ForceNew) The agent; it must be registered in the project's organization (`data.mazevault_agents`).
- `integration_name` - (Optional) Name shown on the project's Integrations page. The backend stores it as given; when it is empty the page shows the agent's name instead. Not set: a new binding gets `""`.
- `description` - (Optional) Free text. Not set: a new binding gets `""`; set `""` to clear it.
- `auto_assign_discoveries` - (Optional) Assign the certificates the agent discovers to this project automatically. Not set: a new binding gets `false`.
- `allow_deployment` - (Optional) Informational flag of the binding; the backend does not enforce it on deployment targets. Not set: a new binding gets `true`.
- `environment` - (Optional) Environment the binding is scoped to, stored exactly as written: case-sensitive, 2–32 letters, digits, `-` or `_`, starting with a letter; `default`, `all`, `system` and `none` are rejected. `""` = unbound. Not set: a new binding is unbound; set `""` to unbind.
- `adopt_existing` - (Optional) When the agent is already bound to the project, take that binding over instead of failing on the backend's one-binding-per-agent rule. Only the options set in the configuration are changed (a warning names them); the others keep their values, and destroy leaves the binding in place (see `adopted`). Default `true`.
- `keep_on_destroy` - (Optional) Leave the binding on the backend when the resource is destroyed, also when Terraform created it; only the state entry is removed (a warning says so). Default `false`.

An option left out of the configuration is not managed: a new binding gets the default named above, afterwards the option keeps whatever value it has (for example one set in the UI), and removing an option from the configuration keeps its current value. A value changed or cleared on the backend for an option the configuration sets shows as drift, and the next apply puts the configured value back.

Options change in place (`PUT /api/v1/agent-integrations/{id}`, permission `project:write`). The backend stores every option, so the provider sends all of them: the configured values and the binding's current value for the others. Only a different `project_id` or `agent_id` replaces the binding.

Two configurations that adopt the same binding each change only the options they set; when both set the same option they overwrite each other on every apply. Neither destroy removes the binding.

## Attribute Reference

- `id` - Identifier of the binding.
- `adopted` - `true` when the binding already existed and was adopted (`adopt_existing`). Terraform did not create it, so destroy leaves it in place and only removes the state entry. `false` for a binding Terraform created or that was imported, and for state written by provider versions before this attribute (destroy deletes those as before). To let Terraform own (and on destroy delete) an existing binding, import it instead of adopting it.

## Import

```shell
terraform import mazevault_agent_project_binding.web01 <project_id>/<agent_id>
```
