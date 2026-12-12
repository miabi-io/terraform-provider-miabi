data "miabi_middleware" "auth" {
  name = "admin-auth"
}

resource "miabi_route" "admin" {
  name           = "admin"
  application_id = miabi_application.web.id
  hosts          = ["admin.example.com"]
  middlewares    = [data.miabi_middleware.auth.name]
}
