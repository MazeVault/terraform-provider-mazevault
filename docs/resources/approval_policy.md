# mazevault_approval_policy

Approval workflow policy requiring one or more approvers before sensitive operations execute.

`required_approvals` is sent as the backend's `required_approvers`. The `environments` and `approvers_group_id` arguments are **deprecated**: the backend approval policy has no such fields, so they are neither sent nor read back.

## Example Usage

```hcl
# Every secret rotation in the project needs one approval before it runs.
resource "mazevault_approval_policy" "hr_rotation" {
  project_id         = mazevault_project.hr.id
  name               = "hr-secret-rotation"
  trigger_type       = "secret_rotation"
  required_approvals = 1
}
```

## Argument Reference

- `project_id` - (Required, ForceNew) Project the policy belongs to.
- `name` - (Required) Policy name.
- `trigger_type` - (Optional) Workflow the policy gates: `secret_rotation`, `certificate_rotation`, `entra_rotation`, `certificate_deployment`, `rotation_publish` or the generic `rotation`. **A policy without a trigger type is stored but never applied** — the rotation publish gate only evaluates policies whose trigger matches the resource kind being rotated; the plan warns when it is omitted or empty. Other values are rejected at plan time. Omitted: a new policy gets none; an existing policy keeps the trigger it has (set in the UI or before an import), so Terraform never switches a gate off by accident. Set `""` to clear it.
- `required_approvals` - (Required) Minimum number of approvals before the request executes (backend `required_approvers`). At least 1; `0` is rejected at plan time.
- `environments`, `approvers_group_id` - (Deprecated) Ignored, see above.

## Attribute Reference

- `id` - Policy UUID.

## Import

Import takes the project and the policy UUID:

```
terraform import mazevault_approval_policy.example <project_id>/<policy_id>
```
