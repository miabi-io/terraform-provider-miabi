terraform {
  required_version = ">= 1.11"

  required_providers {
    miabi = {
      source  = "miabi-io/miabi"
      version = "~> 0.1"
    }
  }
}

# Token from MIABI_TOKEN.
provider "miabi" {
  server    = "https://miabi.example.com"
  workspace = "my-team"
}

variable "admin_token" {
  type      = string
  sensitive = true
}

resource "miabi_volume" "app_data" {
  name = "app-data"
}

# Write-only: the value never lands in state. Bump value_wo_version to rotate.
resource "miabi_secret" "admin_token" {
  name             = "GUESTBOOK_ADMIN_TOKEN"
  value_wo         = var.admin_token
  value_wo_version = 1
}

resource "miabi_database_instance" "pg" {
  engine  = "postgres"
  name    = "pg"
  version = "17-alpine"
}

resource "miabi_database" "app" {
  instance_id = miabi_database_instance.pg.id
  name        = "app"
}

resource "miabi_application" "web" {
  name         = "web"
  image        = "miabi/guestbook"
  tag          = "3.4.0"
  memory_bytes = 512 * 1024 * 1024

  env = {
    ADMIN_TOKEN = "$${{ secrets.GUESTBOOK_ADMIN_TOKEN }}"
  }

  port {
    container_port = 8080
  }

  mount {
    volume_id = miabi_volume.app_data.id
    path      = "/data"
  }

  depends_on = [miabi_secret.admin_token]
}

# Injects DB_URL, DB_HOST, ... and redeploys the app so it picks them up.
resource "miabi_database_link" "app" {
  application_id = miabi_application.web.id
  instance_id    = miabi_database_instance.pg.id
  database_id    = miabi_database.app.id
}

resource "miabi_middleware" "ratelimit" {
  name      = "ratelimit"
  type      = "rateLimit"
  rule_json = jsonencode({ unit = "minute", requestsPerUnit = 60 })
}

# The host must belong to a verified domain of the workspace.
resource "miabi_route" "web" {
  name           = "web"
  application_id = miabi_application.web.id
  hosts          = ["app.example.com"]
  middlewares    = [miabi_middleware.ratelimit.name]
}

data "miabi_workspace" "current" {}

output "workspace_name" {
  value = data.miabi_workspace.current.name
}
