resource "miabi_volume" "app_data" {
  name    = "app-data"
  size_mb = 10240 # grows in place; shrinking replaces the volume
}
