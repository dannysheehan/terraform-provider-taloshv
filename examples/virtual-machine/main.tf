terraform {
  required_providers {
    taloshv = {
      source = "dannysheehan/taloshv"
    }
  }
}

variable "node" { type = string }
variable "expected_hostname" { type = string }
variable "name" { type = string }
variable "pool" { type = string }
variable "library" { type = string }
variable "image" { type = string }
variable "digest" { type = string }
variable "link" { type = string }
variable "public_key" { type = string }

resource "taloshv_virtual_machine" "demo" {
  node              = var.node
  expected_hostname = var.expected_hostname
  name              = var.name
  num_cpus          = 1
  memory_mib        = 768
  power_state       = "running"

  disk = {
    pool     = var.pool
    size_gib = 8
    library  = var.library
    image    = var.image
    digest   = var.digest
  }

  network_interface = { link = var.link }
  initialization    = { ssh_public_key = var.public_key }
}
