# mazevault_agents

Lists the registered MazeVault agents, optionally filtered by hostname and status.

Agents register themselves on their host from the bootstrap token of a `mazevault_deployment` (`mazevault-agent enroll --server … --token …`); Terraform cannot create one. Use this data source to pick up the id of the agent that enrolled on a host and hand it to a deployment target (`mazevault_certificate_rotation_target` of type `agent_file` or `agent_keystore`, `mazevault_secret_rotation_target` of type `agent_sync`) or to a `mazevault_agent_project_binding`.

The token needs the `agent:admin` permission (`admin`, `certificate_manager` and `secret_manager` hold it); there is no read-only agent permission.

## Example Usage

```hcl
data "mazevault_agents" "web01" {
  hostname = "web01.corp.example"
  status   = "active"
}

locals {
  web01_agent_id = one(data.mazevault_agents.web01.agents).id
}

resource "mazevault_certificate_rotation_target" "web01_pem" {
  certificate_id = mazevault_certificate.web.id
  target_type    = "agent_file"
  agent_id       = local.web01_agent_id
  content_mode   = "full_chain_with_key"
  target_config_json = jsonencode({
    file = {
      cert_path            = "/etc/nginx/ssl/web.crt"
      key_path             = "/etc/nginx/ssl/web.key"
      post_install_command = "nginx -s reload"
    }
  })
}
```

`one()` fails the plan when no agent (or more than one) matches — the intended behaviour for a host that has not enrolled yet. The seed's `seed.sh wait-agent <hostname>` waits for an enrolling agent before `terraform apply`.

## Argument Reference

- `hostname` - (Optional) Only agents with this hostname (exact, case-insensitive). An agent reports its hostname when it registers.
- `status` - (Optional) Only agents in this status: `pending`, `active`, `inactive` or `revoked`.

## Attribute Reference

- `agents` - The matching agents, ordered by hostname then id. Each item has `id`, `name`, `hostname`, `os_type`, `os_version`, `agent_version`, `status`, `update_channel`, `last_seen` (RFC 3339, empty when the agent never checked in), `discovered_certificates_count` and `organization_id`.
