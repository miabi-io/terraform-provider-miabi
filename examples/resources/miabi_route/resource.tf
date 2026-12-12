resource "miabi_route" "web" {
  name           = "web"
  application_id = miabi_application.web.id
  hosts          = ["app.example.com"]

  middlewares = [miabi_middleware.ratelimit.name]
}
