# --- Required, no defaults. Set them in the gitignored terraform.tfvars ---

variable "state_gcs_bucket" {
  description = "GCS bucket holding the OpenTofu state"
  type        = string
  nullable    = false
}

variable "aws_account_id" {
  description = "The only AWS account this stack is allowed to run against"
  type        = string
  nullable    = false
}

variable "garden_kubeconfig_path" {
  description = "Path to the Garden kubeconfig, ~ is expanded. Its current context must set the project namespace."
  type        = string
  nullable    = false

  validation {
    condition     = fileexists(pathexpand(var.garden_kubeconfig_path))
    error_message = "The specified Garden kubeconfig file does not exist at '${var.garden_kubeconfig_path}'."
  }
}

# --- With defaults ---

variable "state_gcs_prefix" {
  description = "Object prefix of the state in the GCS bucket"
  type        = string
  nullable    = false
  default     = "tf/aws"
}

variable "garden_audience" {
  description = "Token audience: OIDC provider client id, trust policy aud condition and WorkloadIdentity audience"
  type        = string
  nullable    = false
  default     = "kyma-phx-cloud-manager"
}

variable "role_name" {
  description = "Name of the IAM role assumed through Gardener workload identity"
  type        = string
  nullable    = false
  default     = "Gardener-Workload-Identity"
}

variable "policy_name" {
  description = "Name of the shared IAM policy attached to the role"
  type        = string
  nullable    = false
  default     = "Gardener"
}

variable "workload_identity_name" {
  description = "Name of the Garden WorkloadIdentity"
  type        = string
  nullable    = false
  default     = "aws"
}

variable "credentials_binding_name" {
  description = "Name of the Garden CredentialsBinding"
  type        = string
  nullable    = false
  default     = "aws"
}

variable "github_repository" {
  description = "GitHub repository (<owner>/<repo>) whose workflow runs may assume the peering target role"
  type        = string
  nullable    = false
  default     = "kyma-project/cloud-manager"
}

variable "github_role_name" {
  description = "Name of the IAM role assumed by GitHub Actions to run e2e/tf/aws-peering-target"
  type        = string
  nullable    = false
  default     = "github-com-cloud-manager-peering-target"
}

variable "github_policy_name" {
  description = "Name of the IAM policy attached to the GitHub peering target role"
  type        = string
  nullable    = false
  default     = "GitHub-Cloud-Manager-Peering-Target"
}

variable "github_max_session_duration" {
  description = "Max session duration in seconds of the GitHub peering target role, must cover the e2e run from apply to destroy"
  type        = number
  nullable    = false
  default     = 14400

  validation {
    condition     = var.github_max_session_duration >= 3600 && var.github_max_session_duration <= 43200
    error_message = "github_max_session_duration must be between 3600 and 43200 seconds."
  }
}
