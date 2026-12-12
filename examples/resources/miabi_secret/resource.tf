variable "db_password" {
  type      = string
  sensitive = true
}

resource "miabi_secret" "db_pw" {
  name = "DB_PASSWORD"

  # Write-only: sent to Miabi but never stored in Terraform state.
  value_wo = var.db_password

  # Bump this whenever you change value_wo to trigger a rotation (write-only
  # values are otherwise invisible to the plan).
  value_wo_version = 1
}
