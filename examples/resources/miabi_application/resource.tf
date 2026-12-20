resource "miabi_application" "web" {
  name  = "web"
  image = "miabi/guestbook"
  tag   = "3.4.0"

  memory_bytes = 512 * 1024 * 1024

  env = {
    APP_NAME = "Guestbook"
    # Resolved from the workspace vault at deploy time; the value never enters Terraform state.
    ADMIN_TOKEN = "$${{ secrets.GUESTBOOK_ADMIN_TOKEN }}"
  }

  port {
    container_port = 8080
  }

  mount {
    volume_id = miabi_volume.app_data.id
    path      = "/data"
  }

  # Wait up to 10 minutes for each deployment to settle (the default).
  deploy_timeout = 600
}

# A GPU app: the workspace's plan must allow GPUs.
resource "miabi_application" "transcoder" {
  name  = "transcoder"
  image = "jellyfin/jellyfin"

  gpu_count        = 1
  gpu_kind         = "nvidia"
  gpu_capabilities = ["video"]
}

# Built from a folder of a monorepo. Miabi saves the repository once and reuses it for every app with the same URL.
resource "miabi_application" "api" {
  name         = "api"
  source_type  = "git"
  git_repo     = "https://github.com/acme/platform"
  git_ref      = "main"
  build_method = "dockerfile"

  source_path  = "services/api"
  dockerfile   = "Dockerfile.prod"
  build_target = "runtime"
  build_args = {
    GO_VERSION = "1.25"
    # Passed to BuildKit as a build secret, so it never lands in an image layer.
    NPM_TOKEN = "$${{ secrets.NPM_TOKEN }}"
  }

  port {
    container_port = 8080
  }
}

# Replaces the image's ENTRYPOINT; jobs of the app inherit it.
resource "miabi_application" "worker" {
  name       = "worker"
  image      = "python"
  tag        = "3.13-slim"
  entrypoint = ["python", "-u"]
  command    = ["-m", "http.server", "8000"]

  # Skip the MIABI_* variables (release, node, public URL, limits) injected at each deploy.
  miabi_env = false
}
