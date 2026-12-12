variable "ghcr_token" {
  type      = string
  sensitive = true
}

resource "miabi_registry" "ghcr" {
  name     = "ghcr"
  server   = "ghcr.io" # omit for Docker Hub
  username = "my-org"

  # Write-only: sent to Miabi but never stored in Terraform state.
  secret_wo = var.ghcr_token

  # Bump this whenever you change secret_wo to rotate the credential (write-only
  # values are otherwise invisible to the plan).
  secret_wo_version = 1
}

# Pull a private image with it.
resource "miabi_application" "api" {
  name        = "api"
  image       = "ghcr.io/my-org/api"
  tag         = "v1.4.0"
  registry_id = miabi_registry.ghcr.id
}
