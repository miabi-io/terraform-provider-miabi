# Runs in each deploy's new image before the release starts; a failure fails the deploy.
resource "miabi_job" "migrate" {
  application_id  = miabi_application.api.id
  name            = "migrate"
  command         = ["./api", "migrate", "up"]
  run_policy      = "beforeRelease"
  timeout_seconds = 600
  backoff_limit   = 1
}

# Runs once; rename it to run a new one.
resource "miabi_job" "seed" {
  application_id = miabi_application.api.id
  name           = "seed-catalog"
  command        = ["./api", "seed", "catalog"]
  run_policy     = "once"

  # Only these variables, not the app's or stack's.
  inherit_env = false
  env = {
    DATABASE_URL = "$${{ secrets.CATALOG_DATABASE_URL }}"
    SEED_SIZE    = "1000"
  }
}
