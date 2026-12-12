resource "miabi_database" "app" {
  instance_id = miabi_database_instance.pg.id
  name        = "app"
}
