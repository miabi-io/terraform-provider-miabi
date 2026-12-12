resource "miabi_database_link" "app" {
  application_id = miabi_application.web.id
  instance_id    = miabi_database_instance.pg.id
  database_id    = miabi_database.app.id

  # Spring reads its own variable name; skip the deprecated DATABASE_URL.
  env_map = {
    url          = "SPRING_DATASOURCE_URL"
    database_url = ""
  }
}

# Redis links the whole instance; injects REDIS_URL, REDIS_HOST, REDIS_PORT, REDIS_PASSWORD.
resource "miabi_database_link" "cache" {
  application_id = miabi_application.web.id
  instance_id    = miabi_database_instance.redis.id
  env_prefix     = "SESSIONS"
}
