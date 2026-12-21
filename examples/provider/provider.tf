terraform {
  required_providers {
    miabi = {
      source  = "miabi-io/miabi"
      version = "~> 0.2"
    }
  }
}

# Keep the token out of configuration: export MIABI_TOKEN (the miabi CLI reads the same variables).
provider "miabi" {
  server    = "https://miabi.example.com"
  workspace = "my-team"
}
