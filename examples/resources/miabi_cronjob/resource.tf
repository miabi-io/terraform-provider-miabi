resource "miabi_cronjob" "nightly_report" {
  application_id     = miabi_application.api.id
  name               = "nightly-report"
  schedule           = "0 2 * * *" # UTC
  command            = ["./api", "report", "send"]
  concurrency_policy = "forbid"
  timeout_secs       = 900
}
