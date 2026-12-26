variable "project_id" { type = string }

variable "expected_user_id" {
  type        = string
  description = "Optional application user ID to require for this project."
  default     = null
}

data "catalyst_current_user" "example" {
  project_id = var.project_id

  lifecycle {
    postcondition {
      condition     = var.expected_user_id == null || (self.user_available && self.user_id == var.expected_user_id)
      error_message = "Catalyst did not return the expected project user for these credentials."
    }
  }
}

output "user_available" {
  value = data.catalyst_current_user.example.user_available
}

output "current_user_id" {
  value = data.catalyst_current_user.example.user_id
}
