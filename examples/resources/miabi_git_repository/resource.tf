# A private repository whose token is read from the workspace vault at every clone.
resource "miabi_git_repository" "platform" {
  name      = "platform"
  url       = "https://github.com/acme/platform"
  auth_type = "token"
  secret_wo = "$${{ secrets.GITHUB_TOKEN }}"
}

resource "miabi_application" "api" {
  name              = "api"
  source_type       = "git"
  git_repository_id = miabi_git_repository.platform.id
  git_ref           = "main"
  source_path       = "services/api"
}
