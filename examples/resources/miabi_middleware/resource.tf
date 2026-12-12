# A rate limit shared by every public route. A middleware belongs to the
# workspace, not to one route, so it is written once and referenced by name.
resource "miabi_middleware" "api_ratelimit" {
  name  = "api-ratelimit"
  type  = "rateLimit"
  paths = ["/api"]

  rule_json = jsonencode({
    unit            = "minute"
    requestsPerUnit = 60
    burst           = 10
  })
}

variable "ops_password" {
  type      = string
  sensitive = true
}

# Credentials inside a rule are encrypted at rest and read back redacted.
# Terraform keeps the configured value for those fields, so they do not show as
# drift on every plan.
resource "miabi_middleware" "admin_auth" {
  name = "admin-auth"
  type = "basicAuth"

  rule_json = jsonencode({
    realm = "Admin"
    users = [
      { username = "ops", password = var.ops_password },
    ]
  })
}
