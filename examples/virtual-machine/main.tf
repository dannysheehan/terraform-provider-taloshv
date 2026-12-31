terraform {
  required_providers {
    taloshv = {
      source  = "dannysheehan/taloshv"
      version = "= 0.1.0-beta.2"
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

variable "disk_size_gib" {
  type    = number
  default = 8
}
variable "num_cpus" {
  type    = number
  default = 1
}
variable "memory_mib" {
  type    = number
  default = 768
}
variable "power_state" {
  type    = string
  default = "running"
}
variable "data_disks" {
  type    = list(object({ name = string, size_gib = number }))
  default = null
}
variable "additional_network_interfaces" {
  type    = list(object({ name = string, link = string }))
  default = null
}

resource "taloshv_virtual_machine" "demo" {
  node                          = var.node
  expected_hostname             = var.expected_hostname
  name                          = var.name
  num_cpus                      = var.num_cpus
  memory_mib                    = var.memory_mib
  power_state                   = var.power_state
  data_disks                    = var.data_disks
  additional_network_interfaces = var.additional_network_interfaces

  disk = {
    pool     = var.pool
    size_gib = var.disk_size_gib
    library  = var.library
    image    = var.image
    digest   = var.digest
  }

  network_interface = { link = var.link }
  initialization = {
    ssh_public_key = var.public_key
    username       = var.username
    packages       = var.packages
    startup_script = var.startup_script
  }
}

variable "username" {
  type    = string
  default = null
}
variable "packages" {
  type    = list(string)
  default = null
}
variable "startup_script" {
  type      = string
  sensitive = true
  default   = null
}

output "vm_ip" {
  value = taloshv_virtual_machine.demo.ipv4_address
}
