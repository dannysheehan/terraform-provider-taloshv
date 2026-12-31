---
page_title: "Talos Hypervisor Provider"
description: |-
  Inspect Talos hosts and manage native UEFI guests through the Talos API.
---

# Talos Hypervisor provider

Use `dannysheehan/taloshv` to inspect storage pools, content libraries and
guests on a Talos 1.15 node. The VM resource manages the guest definition,
power state and offline CPU and memory changes. This independent community
provider is experimental. Start with read-only inventory.

## Example usage

Save the following as `main.tf` in a new directory and run `terraform init`
and `terraform validate`. Terraform downloads the exact prerelease from the
public Registry. For OpenTofu, follow the
[verified mirror installation guide](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/docs/getting-started.md#install-the-github-zip).

```hcl
terraform {
  required_providers {
    taloshv = {
      source  = "dannysheehan/taloshv"
      version = "= 0.1.0-beta.2"
    }
  }
}

data "taloshv_host" "worker" {
  node              = "192.0.2.10"
  expected_hostname = "worker-1"
}

output "guests" {
  value = data.taloshv_host.worker.virtual_machines
}
```

## Authentication and configuration

Set `TALOSCONFIG` to one absolute file path. Verify the active context,
endpoints and target before running `terraform plan`. Substitute the target
IPv4 address and exact short hostname above. The provider has no configuration
arguments. Use a separate least-privileged inventory context where possible.

## Before managing a virtual machine

- Review the [safety model](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/SECURITY.md).
  Planning reads privileged machine configuration and sends a server dry run.
  Talos accepts whole configurations. Coordinate a single writer across all
  controllers and accounts. Local previews require a writable user cache.
- Prepare a pool with a verified mount, an existing network link, a pinned
  UEFI cloud image and a guest SSH public key. Keep credentials outside HCL,
  state, startup scripts and saved plans.
- Set `TALOSHV_MAX_CPUS`, `TALOSHV_MAX_MEMORY_MIB` and `TALOSHV_MAX_POOL_GIB`
  for the host and selected pool. Individual plans cannot reserve capacity
  for sibling resources. Near a limit, apply one guest at a time.
- Set `TALOSHV_EXCLUSIVE_WRITER=1` only for a reviewed apply. New guests
  start running. Stop the guest before resizing. Destroy retains the disks.

See the [complete VM example](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/examples/virtual-machine/main.tf)
and [recovery guide](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/docs/recovery.md).
