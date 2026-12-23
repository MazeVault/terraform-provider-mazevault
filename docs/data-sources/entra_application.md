# mazevault_entra_application (Data Source)

Finds an application registration in the Microsoft Entra ID directory by its exact display name. The MazeVault backend searches Entra with its own managed identity (or the workload identity on AKS), which needs the Microsoft Graph permission `Application.Read.All`; no Entra credentials are sent from Terraform unless `client_id`/`client_secret` name a service principal for an instance without a managed identity.

The application does not have to be known to MazeVault yet: use the result in [`mazevault_entra_integration_scope`](../resources/entra_integration_scope.md) to select it into a project. The MazeVault record of the application exists once that scope was synchronised; [`data.mazevault_entra_app_registration`](entra_app_registration.md) with this `app_id` then gives the MazeVault application registration ID that [`mazevault_entra_credential`](../resources/entra_credential.md) takes.

## Example Usage

```hcl
data "mazevault_entra_application" "payments" {
  project_id   = mazevault_project.payments.id
  display_name = "APP_PAYMENTS_PROD"
}

resource "mazevault_entra_integration_scope" "payments" {
  integration_id = mazevault_integration.entra.id
  selected_apps = [{
    app_id       = data.mazevault_entra_application.payments.app_id
    object_id    = data.mazevault_entra_application.payments.object_id
    display_name = data.mazevault_entra_application.payments.display_name
  }]
}
```

## Argument Reference

- `project_id` - (Required) Project whose Entra integration will select the application. The caller needs `entra:read` in it.
- `display_name` - (Required) Exact display name of the application registration (case-sensitive).
- `tenant_id` - (Optional) Entra tenant ID, sent with the lookup. Read back from Entra when omitted. Required with `client_secret`.
- `client_id`, `client_secret` - (Optional, set together with `tenant_id`) A service principal with the Graph permission `Application.Read.All` that the backend searches with instead of its managed identity, for an instance that has none (a local stack, an environment outside Azure). The secret is sent only in the lookup request and not stored by the backend; as an argument of a data source it is kept in the Terraform state, marked sensitive.

## Attribute Reference

- `id` - Equals `object_id`.
- `app_id` - Application (client) ID.
- `object_id` - Object ID of the application registration.
- `tenant_id` - Entra tenant ID.

The lookup fails when no application registration or more than one has the display name (Entra does not enforce unique names); the error lists the applications whose names start with it, or the application IDs of the duplicates.
