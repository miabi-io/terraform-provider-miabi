# A certificate issued or uploaded in the console.
data "miabi_certificate" "corporate" {
  name = "corporate-wildcard"
}

resource "miabi_domain_certificate" "example" {
  domain         = "example.com"
  certificate_id = data.miabi_certificate.corporate.id
}
