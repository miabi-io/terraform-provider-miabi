resource "miabi_database_instance" "pg" {
  name    = "pg"
  engine  = "postgres" # postgres | mysql | mariadb | redis | mongodb | libsql
  version = "17-alpine"
}
