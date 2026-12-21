# Terraform Provider for Miabi

The Terraform and OpenTofu provider for [Miabi](https://github.com/miabi-io/miabi), the open-source
platform for building and operating your own cloud. Declare a workspace's applications, databases,
volumes, secrets and routes as code, then plan and apply them like any other infrastructure.

The provider talks to Miabi's public `/api/v1` API. OpenTofu works out of the box.

- Guide: [Terraform & OpenTofu](https://docs.miabi.io/docs/cicd/terraform) in the Miabi docs
- Reference: [every resource and data source](https://registry.terraform.io/providers/miabi-io/miabi/latest/docs) on the Terraform Registry

## Requirements

- Terraform 1.11 or later, or OpenTofu 1.11 or later. Write-only secret arguments need these versions.
- Miabi v1.10.37 or later (provider v0.2.0 needs v1.10.36), and an API key with the `write` and `deploy` scopes.
- Go 1.27 or later, only to build from source.

## Usage

```hcl
terraform {
  required_providers {
    miabi = {
      source  = "miabi-io/miabi"
      version = "~> 0.2"
    }
  }
}

provider "miabi" {
  server    = "https://miabi.example.com"
  workspace = "my-team"
}

resource "miabi_database_instance" "pg" {
  engine  = "postgres"
  name    = "pg"
  version = "17-alpine"
}

resource "miabi_database" "app" {
  instance_id = miabi_database_instance.pg.id
  name        = "app"
}

resource "miabi_application" "web" {
  name  = "web"
  image = "miabi/guestbook"
  tag   = "3.4.0"

  env = {
    LOG_LEVEL = "info"
  }

  port {
    container_port = 8080
  }
}

resource "miabi_database_link" "app" {
  application_id = miabi_application.web.id
  instance_id    = miabi_database_instance.pg.id
  database_id    = miabi_database.app.id
}

resource "miabi_route" "web" {
  name           = "web"
  application_id = miabi_application.web.id
  hosts          = ["app.example.com"]
}
```

Export the API key as `MIABI_TOKEN` and run `terraform apply`. The application is deployed, the
database link injects `DB_URL`, `DB_HOST` and the rest and redeploys it, and the route publishes it
on `app.example.com`. See [`examples/complete`](./examples/complete/main.tf) for a fuller
configuration, [`examples/existing`](./examples/existing/main.tf) for building on resources found
by name, and [`docs/`](./docs/) for every resource.

## Configuration

The provider reads the same settings as the `miabi` CLI.

| Argument    | Environment variable | Description |
|-------------|----------------------|-------------|
| `server`    | `MIABI_SERVER`       | Base URL of the Miabi server. |
| `token`     | `MIABI_TOKEN`        | API key. Prefer the environment variable so the key stays out of configuration. |
| `workspace` | `MIABI_WORKSPACE`    | Workspace slug, id or uid. `current` (the default) uses the workspace the key is bound to. |

## Resources

| Resource | Manages |
|----------|---------|
| `miabi_application` | An application from an image or a Git repository: deploys on create and on every change that affects the container. Covers env vars, ports, volumes, limits, GPUs, runtime and replicas, entrypoint and command, and Git build options (source path, Dockerfile, target, build args). |
| `miabi_stack` | A group of applications sharing a network and environment variables; members join with `stack_id`. |
| `miabi_git_repository` | A Git repository and its clone credential (write-only), attached to Git apps with `git_repository_id`. |
| `miabi_route` | Publishes an application through the gateway on one or more hostnames, with middlewares and TLS. |
| `miabi_certificate` | A TLS certificate issued by Miabi over DNS-01 (`acme`), or one you bring (`import`) with its key in a workspace secret. |
| `miabi_domain_certificate` | Serves a certificate on every route under a domain that sets no TLS of its own. |
| `miabi_database_instance` | A Postgres, MySQL, MariaDB, Redis, MongoDB or libSQL server. Changing `version` upgrades it in place. |
| `miabi_database` | A logical database on an instance. |
| `miabi_database_link` | Links a database to an application and injects its connection variables. |
| `miabi_volume` | A persistent volume. Growing `size_mb` expands it in place. |
| `miabi_secret` | A workspace secret, set through a write-only argument. |
| `miabi_registry` | A container registry credential. |
| `miabi_middleware` | A gateway policy (rate limit, basic auth, OIDC and others) that routes reference by name. |
| `miabi_cronjob` | A schedule that runs a command in an application's context. |
| `miabi_job` | A one-off job that runs according to its run policy. |

Data sources: `miabi_workspace`, plus `miabi_application`, `miabi_database_instance`, `miabi_volume`,
`miabi_secret` (metadata only), `miabi_middleware` and `miabi_certificate`, each looked up by `name` or `id`.

## Secrets without leaking them into state

- `miabi_secret.value_wo`, `miabi_registry.secret_wo` and `miabi_git_repository.secret_wo` are
  [write-only arguments](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments):
  they are sent to Miabi but never stored in state. To rotate one, change it and bump its
  `_version` argument.
- Reference a secret from an application with `env = { KEY = "$${{ secrets.NAME }}" }`. Miabi
  resolves the reference at deploy time, so the value never passes through Terraform.
- An imported `miabi_certificate` takes its private key from a workspace secret (`key_secret`), so the
  key never sits in the certificate's state. Only the public chain does.
- `miabi_application.secret_env` stores the variables encrypted in Miabi, but the values do sit in
  Terraform state (marked sensitive). Prefer a secret reference.

## Behaviour worth knowing

- **Deploys.** `miabi_application` deploys on create and after each change that affects the
  running container, then waits up to `deploy_timeout` seconds (default 600). A failed deployment
  fails the apply, except on create: the app is kept with status `failed`, a warning is shown, and
  every later apply retries the deployment until it succeeds. Set `deploy = false` to only save the
  settings.
- **Partial env management.** Only the keys listed in `env` and `secret_env` are managed. Variables
  injected by a database link or set in the console are left alone.
- **Ports and mounts.** Once a `port` or `mount` block is declared, that list is authoritative. With
  none, ports detected from the image and volumes attached elsewhere are left alone.
- **Destroy.** A running application or database instance is stopped before it is deleted.
- **Replacement.** Changing a resource's name, or an application's or database's placement,
  replaces it. For a database instance or volume that destroys its data.
- **Imports.** Import a resource by its name or its numeric id; a name made only of digits is read
  as an id. Import a logical database as `instance/database`, a database link as
  `application/instance[/database]`, and a job as `application/name`, each part a name or an id.
  An imported application's env vars, ports and mounts are unmanaged until you declare them. The
  first apply after an import adopts create-only arguments the API does not report (`location`,
  `size_mb`, a volume's `driver`) instead of replacing the resource.

## Development

```bash
make build      # compile
make test       # unit tests
make testacc    # acceptance tests against a live server (see below)
make docs       # regenerate docs/ with tfplugindocs
```

The acceptance tests create and destroy real resources. Set `MIABI_SERVER` and `MIABI_TOKEN`, plus
`MIABI_WORKSPACE` when the key isn't bound to a workspace. The route test also needs
`MIABI_ACC_DOMAIN`, a domain already added to that workspace; it is skipped without one.

To try a local build, add a `dev_overrides` entry for `miabi-io/miabi` pointing at your `$GOBIN` in
`~/.terraformrc`, then run `make install`.

## License

Apache 2.0. See [LICENSE](./LICENSE).
