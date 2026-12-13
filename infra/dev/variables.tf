variable "region" {
  type        = string
  default     = "us-east-2"
  description = "Primary region."
  validation {
    condition     = contains(["us-east-2", "us-west-2", "us-east-1"], var.region)
    error_message = "Nulldevice runs only in us-east-2, us-west-2 and us-east-1."
  }
}

variable "env" {
  type    = string
  default = "dev"
}

variable "alarm_email" {
  type        = string
  sensitive   = true
  description = "Where budget alarms are sent. Set through TF_VAR_alarm_email; never committed."
  validation {
    condition     = can(regex("^[^@\\s]+@[^@\\s]+$", var.alarm_email))
    error_message = "alarm_email must be an email address."
  }
}

variable "budget_limits_usd" {
  type        = list(number)
  default     = [100, 500, 1000, 2500]
  description = "One monthly budget and alarm per amount. These are alarms, not limits."
}

variable "github_repository" {
  type        = string
  description = "owner/name of the GitHub repository whose Actions may assume the CI role."
  validation {
    condition     = can(regex("^[^/\\s]+/[^/\\s]+$", var.github_repository))
    error_message = "github_repository must look like owner/name."
  }
}

variable "vpc_cidr" {
  type    = string
  default = "10.64.0.0/16"
}

variable "az_count" {
  type    = number
  default = 2
}

variable "state_bucket_name" {
  type        = string
  description = "The OpenTofu state bucket (found by scripts/tf.sh; never committed)."
}

variable "agent_port" {
  type        = number
  default     = 7070
  description = "Port the guest agent listens on inside a device instance."
}

variable "device_instance_types" {
  type        = list(string)
  default     = ["t4g.nano", "t4g.micro", "t4g.small", "t4g.medium"]
  description = "Instance types the control plane may launch for devices."
}

variable "daily_budget_limits_usd" {
  type        = list(number)
  default     = [25, 75, 150, 300]
  description = "One daily budget and alarm per amount. Two Mac hosts alone are about 60 USD a day."
}
