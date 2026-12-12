# Reads metadata only: a secret's value is never returned.
data "miabi_secret" "db_pw" {
  name = "DB_PASSWORD"
}
