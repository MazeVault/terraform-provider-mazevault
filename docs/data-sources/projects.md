# mazevault_projects

Lists the projects the provider token can read (`GET /api/v1/projects/`, needs `project:read`), optionally narrowed to one organization. The list is ordered by name, then id.

## Example Usage

```hcl
data "mazevault_projects" "org" {
  organization_id = var.organization_id
}

output "project_names" {
  value = [for p in data.mazevault_projects.org.projects : p.name]
}
```

## Argument Reference

- `organization_id` - (Optional) Only projects of this organization.

## Attribute Reference

- `projects` - List of projects:
  - `id` - Project ID.
  - `name` - Project name.
  - `type` - Project type (`secret`, `certificate`, …).
  - `organization_id` - Organization of the project.
