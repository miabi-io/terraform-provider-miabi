resource "miabi_certificate" "wildcard" {
  name = "example-wildcard"
  acme = {
    domain   = "example.com"
    wildcard = true
  }
}

# Every route under example.com serves the wildcard unless it sets TLS of its
# own; a route it does not cover keeps a gateway ACME certificate.
resource "miabi_domain_certificate" "example" {
  domain         = "example.com"
  certificate_id = miabi_certificate.wildcard.id
}
