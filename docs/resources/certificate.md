# mazevault_certificate

Issues a certificate through MazeVault via a CSR submission.

The certificate is signed by the organization's internal CA or an external CA
account, depending on how issuance is resolved (see below). When `csr_pem` is
omitted, MazeVault generates the key pair and CSR **server-side** — no external
key/CSR tooling is required. Destroying this resource **revokes** the current
certificate, or archives it with a warning when MazeVault cannot revoke it (see [Automatic renewal](#automatic-renewal)).

## Example Usage

### Issue from the organization internal CA (server-side key generation)

```hcl
resource "mazevault_ca" "org_root" {
  organization_id = var.org_id
  name            = "Example Internal CA"
  valid_years     = 10
  key_size        = 4096
}

resource "mazevault_certificate_template" "web_tls" {
  project_id      = mazevault_project.pki.id
  name            = "Web TLS"
  type            = "ssl_tls"
  validity_period = "8760h"
  key_usage       = ["digitalSignature", "keyEncipherment"]
}

resource "mazevault_certificate" "app_tls" {
  common_name                = "app.internal.example.com"
  project_id                 = mazevault_project.pki.id
  template_id                = mazevault_certificate_template.web_tls.certificate_template_id
  organization_ca_account_id = mazevault_ca.org_root.account_id
  key_size                   = 2048
}
```

### Issue from an externally generated key (upload a CSR)

```hcl
resource "mazevault_certificate" "external_key" {
  common_name = "api.example.com"
  template_id = mazevault_certificate_template.web_tls.certificate_template_id
  csr_pem     = file("${path.module}/api.example.com.csr")
}
```

### Server-side key pair with the private key held in Azure Key Vault (Orchestrator Mode)

```hcl
resource "mazevault_certificate" "kv_custody" {
  common_name        = "app.example.com"
  project_id         = mazevault_project.pki.id
  template_id        = mazevault_certificate_template.web_tls.certificate_template_id
  key_storage_mode   = "external"
  key_integration_id = mazevault_integration.kv.id
  key_secret_name    = "app-example-com-key"
}
```

## Argument Reference

- `common_name` - (Required, ForceNew) Common Name (CN) for the certificate.
- `project_id` - (Optional, Computed, ForceNew) ID of the project to assign the issued certificate to.
- `template_id` - (Optional, Computed, ForceNew when configured) ID of the certificate template to apply. Use the **certificate** template id (`mazevault_certificate_template.<name>.certificate_template_id`). Read back from the issued certificate, so an imported certificate plans no replacement.
- `csr_pem` - (Optional, ForceNew) PEM-encoded Certificate Signing Request. When omitted, MazeVault generates the key pair and CSR server-side.
- `ttl` - (Optional) Requested certificate TTL (e.g. `"8760h"`). May be constrained by the template.
- `key_size` - (Optional, Computed) Key size in bits for server-side key generation (used when `csr_pem` is omitted). Read back from the issued certificate; changing a configured value forces a new certificate.
- `key_storage_mode` - (Optional, Computed, ForceNew when configured) Private key custody for server-side generated key pairs: `local` (default, encrypted with the MazeVault master key) or `external` (offloaded to a secret-manager integration; only a reference is kept). **Required to be `external` when the instance runs in Orchestrator Mode.** Conflicts with `csr_pem`. Read back from the backend (`local`, `external`, or `none` for an uploaded CSR).
- `key_integration_id` - (Optional, Computed, ForceNew when configured) `mazevault_integration` (e.g. Azure Key Vault) that receives the private key in `external` mode. When omitted the project's default secret-manager integration is used and its ID is read back.
- `key_secret_name` - (Optional, Computed, ForceNew when configured) Requested secret name for the private key in `external` mode. When omitted the backend derives a name and it is read back. The backend may store the key under a different name (collision suffix); the name actually used is in `private_key_reference`.
- `organization_ca_account_id` - (Optional, Computed) ID of the organization CA account to sign with, overriding the template's CA resolution. Set to `mazevault_ca.<name>.account_id` to issue from the organization internal CA, or to an external `mazevault_ca_account` id. When omitted, the template's CA — or the active internal CA fallback — is used.
- `dcv_method` - (Optional, ForceNew) Domain validation method for commercial CAs (`email`, `dns`, `file`). Overrides the template; empty inherits the template, then the CA account.
- `ca_product_id` - (Optional, ForceNew) CA account product to order (commercial CAs). Overrides the template product.
- `order_years` - (Optional, ForceNew) Subscription length in years for multi-year commercial CA orders (SSLMarket, 1–6). Length of the paid order, not of the certificate.
- `requested_validity_days` - (Optional, ForceNew) Requested certificate validity in days for CAs that honour it.
- `tech_contact` - (Optional, ForceNew) Map with the technical contact forwarded with the order (`title`, `firstname`, `lastname`, `email`, `tel`). Overrides the template contact.
- `voucher` - (Optional, ForceNew, Sensitive) Voucher code applied to the commercial CA order. Inherited from the CA account when empty.

Settings are layered: the request wins, the template fills in what the request leaves empty, and the CA account supplies the business defaults (owner, authorised contact, invoice). The resolved settings are validated against the account's product catalog **before** anything is ordered (unsupported validation method, too many SANs, wildcard on a non-wildcard product, subscription longer than the product allows), so a request the CA would reject fails at `terraform apply` — never as a paid order.

### Issue through SSLMarket with per-request overrides

```hcl
resource "mazevault_certificate" "shop_tls" {
  common_name = "shop.example.cz"
  project_id  = mazevault_project.pki.id
  template_id = mazevault_certificate_template.sslmarket_dv.certificate_template_id

  dcv_method  = "dns"   # MazeVault places the _dnsauth TXT record itself or opens a ticket with it
  order_years = 3
  tech_contact = {
    firstname = "Petr"
    lastname  = "Svoboda"
    email     = "petr.svoboda@example.cz"
  }
}
```

Commercial CA orders are asynchronous: `terraform apply` returns once the CA accepted the order and the resource points at the **pending** certificate (`status = "pending"`, empty `certificate_pem`). MazeVault validates the domain and downloads the certificate when the CA issues it; read the material later with `data "mazevault_certificate"`.

### CA resolution order

The signing CA is resolved in this order:

1. `organization_ca_account_id` (explicit override), if set.
2. The CA account configured on the certificate template, if any.
3. Fallback to the organization's active internal CA.

## Automatic renewal

MazeVault renews a certificate before it expires by issuing a **successor** certificate (a new backend record with a new `id`, serial number and expiry). The successor takes over the rotation configuration and the deployment targets of its predecessor, which becomes `superseded` (and is archived when the renewal asks for it).

The resource follows that renewal lineage: a refresh reads the current certificate and stores its `id`, `serial_number`, `certificate_pem`, `expires_at`, `status` and key custody, while `original_id` keeps the id of the certificate the resource issued. Resources that reference `mazevault_certificate.<name>.id` (`mazevault_certificate_rotation_config`, `mazevault_certificate_rotation_target`) follow the same lineage, so `terraform plan` stays empty after a renewal and the next `terraform apply` works on the successor.

- The issuance inputs (`key_size`, `template_id`, ...) keep the values Terraform requested even when the successor was issued with others (the template changed meanwhile); a renewal is not drift.
- `private_key_pem` is cleared when the refresh moves to a successor: the backend returns a private key only at issuance, and the predecessor's key is not the key of the current certificate.
- `terraform destroy` revokes the current certificate, or archives it with a warning when MazeVault cannot revoke it (the backend answers `CERTIFICATE_ALREADY_REVOKED`, `CERTIFICATE_NO_CA` or `CA_REVOCATION_UNSUPPORTED`, e.g. for certificates issued through an external CA account). Superseded predecessors are not revoked; they expire on their own.

## Attribute Reference

In addition to all arguments above, the following computed attributes are exported:

- `id` - Identifier of the current certificate. After an automatic renewal a refresh sets it to the successor.
- `original_id` - Identifier of the certificate this resource issued (or imported); it does not change on renewal.
- `serial_number` - X.509 serial number of the issued certificate.
- `certificate_pem` - PEM-encoded certificate chain.
- `private_key_pem` - (Sensitive) PEM-encoded private key, when the backend returned one at issuance; `null` otherwise. Cleared once a renewal replaced the certificate.
- `private_key_reference` - Full reference of the offloaded private key as stored by the backend (e.g. `azure_keyvault://https://kv.vault.azure.net/secrets/<name>`); `null` while the key is held locally. Reflects the backend truth even when `key_secret_name` was adjusted on collision.
- `status` - Status of the current certificate (`active`, `revoked`, `expired`). `superseded` appears only when the backend does not link a renewed certificate to its successor.
- `expires_at` - ISO-8601 expiry timestamp.

## Import

Certificates can be imported by UUID:

```
terraform import mazevault_certificate.example <uuid>
```

Importing a superseded certificate imports the current certificate of its renewal lineage; `original_id` keeps the imported UUID.
