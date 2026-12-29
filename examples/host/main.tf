terraform {
  required_providers {
    taloshv = {
      source = "dannysheehan/taloshv"
    }
  }
}

variable "node" {
  type = string
}

variable "expected_hostname" {
  type = string
}

data "taloshv_host" "worker" {
  node              = var.node
  expected_hostname = var.expected_hostname
}

output "inventory" {
  value = data.taloshv_host.worker
}
