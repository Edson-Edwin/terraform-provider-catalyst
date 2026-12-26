data "catalyst_crons" "example" {
  project_id = var.project_id
}

output "crons" {
  value = data.catalyst_crons.example.crons
}
