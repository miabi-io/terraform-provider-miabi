terraform {
  required_providers {
    miabi = {
      source  = "miabi-io/miabi"
      version = "~> 0.2"
    }
  }
}

# Token from MIABI_TOKEN.
provider "miabi" {
  server    = "https://miabi.example.com"
  workspace = "my-team"
}

# Created in the console or by another configuration: read here, never changed or destroyed.
data "miabi_database_instance" "shared" {
  name = "shared-pg"
}

data "miabi_volume" "uploads" {
  name = "uploads"
}

data "miabi_secret" "admin_token" {
  name = "GUESTBOOK_ADMIN_TOKEN"
}

data "miabi_middleware" "ratelimit" {
  name = "ratelimit"
}

# This app gets its own database on the shared instance.
resource "miabi_database" "reports" {
  instance_id = data.miabi_database_instance.shared.id
  name        = "reports"
}

resource "miabi_application" "reports" {
  name  = "reports"
  image = "miabi/guestbook"
  tag   = "3.4.0"

  env = {
    ADMIN_TOKEN = "$${{ secrets.${data.miabi_secret.admin_token.name} }}"
  }

  port {
    container_port = 8080
  }

  mount {
    volume_id = data.miabi_volume.uploads.id
    path      = "/data"
  }
}

resource "miabi_database_link" "reports" {
  application_id = miabi_application.reports.id
  instance_id    = data.miabi_database_instance.shared.id
  database_id    = miabi_database.reports.id
}

resource "miabi_route" "reports" {
  name           = "reports"
  application_id = miabi_application.reports.id
  hosts          = ["reports.example.com"]
  middlewares    = [data.miabi_middleware.ratelimit.name]
}
