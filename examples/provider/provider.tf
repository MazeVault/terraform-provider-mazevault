terraform {
  required_version = ">= 1.11"

  required_providers {
    mazevault = {
      source  = "MazeVault/mazevault"
      version = "~> 1.1"
    }
  }
}

# Authentication via API token
provider "mazevault" {
  server_url = "https://vault.example.com"
  api_token  = var.mazevault_token
}

variable "mazevault_token" {
  type      = string
  sensitive = true
}

variable "org_id" {
  type = string
}
