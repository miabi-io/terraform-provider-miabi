# Issued and renewed by Miabi over DNS-01, through the domain's DNS provider.
# While the domain is unverified or has no provider, it waits and is issued
# once the domain is ready.
resource "miabi_certificate" "wildcard" {
  name = "example-wildcard"
  acme = {
    domain   = "example.com"
    wildcard = true # also *.example.com
  }
}

# A certificate you bring. The private key lives in a workspace secret, never
# in this resource.
variable "partner_key_pem" {
  type      = string
  sensitive = true
}

resource "miabi_secret" "partner_key" {
  name             = "partner-key"
  value_wo         = var.partner_key_pem
  value_wo_version = 1 # bump together with the certificate to rotate the key
}

resource "miabi_certificate" "partner" {
  name = "partner"
  import = {
    certificate = file("${path.module}/partner.crt") # leaf first, then intermediates
    key_secret  = miabi_secret.partner_key.name
  }
}

# Serve it on one route.
resource "miabi_route" "partner" {
  name           = "partner"
  application_id = miabi_application.web.id
  hosts          = ["partner.example.com"]
  tls_mode       = "custom"
  certificate_id = miabi_certificate.partner.id
}
