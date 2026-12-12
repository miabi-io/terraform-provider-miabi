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
