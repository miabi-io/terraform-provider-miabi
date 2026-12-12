data "miabi_database_instance" "pg" {
  name = "pg"
}

output "pg_endpoint" {
  value = "${data.miabi_database_instance.pg.host}:${data.miabi_database_instance.pg.port}"
}
