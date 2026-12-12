data "miabi_workspace" "current" {}

output "workspace_id" {
  value = data.miabi_workspace.current.id
}
