---
description: |-
  Manage a native Talos UEFI virtual machine and its persistent power state.
---

# taloshv_virtual_machine

One native Talos VM with a UEFI boot disk named `root`, a primary interface named
`lan`, a serial console and key-only cloud-init for the image's default user or a custom login.
Start with a disposable guest. Read the [single-writer requirement](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/SECURITY.md)
before planning. This resource uses the privileged Talos Go client.

See the [OpenTofu and Terraform walkthrough](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/docs/getting-started.md) for installation
from a signed prerelease and [recovery guidance](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/docs/recovery.md) for interrupted writes.

## First run

Follow the [local build instructions](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/README.md) in a fresh shell.
Keep the development override, `TALOSCONFIG`, `TF_VAR_node` and
`TF_VAR_expected_hostname` from that example. Copy the
[VM example](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/examples/virtual-machine/main.tf) into a **separate empty
directory** and run Terraform there. Use one absolute Talos client config
path and verify the active context. Set the following values for your host.

```zsh
export TF_VAR_name=demo-01 TF_VAR_link=eth0
export TF_VAR_pool=guests TF_VAR_library=images
export TF_VAR_image=ubuntu-24.04.img
export TF_VAR_digest="sha256:REPLACE_WITH_VERIFIED_LOWERCASE_SHA256"
export TF_VAR_public_key="$(awk 'NR == 1 {print $1, $2}' "$HOME/.ssh/demo_ed25519.pub")"

# Example ceilings for all defined guests and the selected pool.
export TALOSHV_MAX_CPUS=4 TALOSHV_MAX_MEMORY_MIB=4096 TALOSHV_MAX_POOL_GIB=48

terraform validate
terraform plan -out=create.tfplan
```

Review the complete plan. Verify that the selected operator has exclusive
access to host configuration and guest power controls for the operation.
Opt in to writes for that single command.

```zsh
TALOSHV_EXCLUSIVE_WRITER=1 terraform apply create.tfplan
terraform plan -detailed-exitcode
```

Expect the second plan to exit zero. A server-side dry run is part of the
plan when all inputs are known. Apply repeats the preflight with the real
guest generation. Terraform readiness means a running, ready domain.
Guest networking, cloud-init completion and SSH may take longer.

### Host identity since alpha.5

After alpha.4, create plans require known values for `node`, `expected_hostname`
and `name`, even if another input such as the guest key is deferred. The
provider records a sensitive `host_fingerprint` derived from the Talos system
UUID. Apply rejects a missing or different fingerprint. Verify the host before
replanning. Protect saved plans and state because masking does not encrypt them.

When upgrading from alpha.4, discard old plans and run a normal plan with
refresh enabled. Existing owned guests acquire the fingerprint on refresh
without replacement. The fingerprint cannot distinguish cloned systems that
share a UUID. Continue to coordinate all writers.

## Planning more than one guest

Each resource checks its own proposed change against live Talos definitions.
A plan does not reserve CPU, memory or pool space for pending changes in
other resources. For example, with three vCPUs committed against a limit
of four, two separate one-vCPU creates can both pass planning. With one
coordinated writer, apply rechecks the current definitions before each
write. One guest may be created before the other fails admission.

Check the combined demand first. Near a limit, add one guest to the
configuration, plan and apply, then review remaining capacity before adding
the next guest. After a partial apply, inspect state and live inventory,
adjust the configuration and make a fresh plan. Preserve successful guests
and their state.

With alpha.5, concurrent previews on one node can fail with an RPC error.
Use `terraform plan -parallelism=1` or `tofu plan -parallelism=1` for that
release. Starting with alpha.6, the provider serializes configuration sessions
that share one local cache. Serial planning still checks one guest at a time.
Follow the [single-writer rules](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/SECURITY.md) across clients.

## Guest login and IPv4 discovery

The [example](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/examples/virtual-machine/main.tf) keeps the original
image login and key-only initialization by default. For an Ubuntu guest
with access to its package repositories, optionally set these inputs in a
private tfvars file before the first plan.

```hcl
username = "labguest"
packages = ["qemu-guest-agent"]
startup_script = <<-SH
  set -eu
  systemctl start qemu-guest-agent
  echo ready > /var/tmp/first-boot
SH
```

After applying, use the example output. Verify the SSH host fingerprint
using the trusted guest console before accepting a new host key.

```zsh
terraform output -raw vm_ip
```

The provider reads CIDR addresses from Talos VM status. The guest agent must
be running. Only one distinct usable IPv4 address is returned. A stopped VM,
missing agent, link-local addresses or multiple candidates can leave
`ipv4_address` null. Terraform omits null root outputs. Addresses are
reported by the guest itself and do not authenticate an SSH endpoint.

When the package list includes `qemu-guest-agent`, creation and start wait
up to 90 seconds after domain readiness for an address, within the overall
operation timeout. Otherwise discovery is immediate. If the agent starts
later, inspect and apply a `terraform plan -refresh-only` using a saved plan
to refresh outputs. An address does not imply SSH or cloud-init readiness.

### Optional initialization fields

- `username` selects one non-root login instead of the image default account.
  Use a fresh lowercase Linux username. The account receives the required
  Ed25519 key and a locked password. No sudo rule is added.
- `packages` is an ordered list of 1 to 64 unique package names, installed
  by cloud-init through the guest's package manager. Omit it to skip installs.
- `startup_script` is a first-boot script passed to `/bin/sh -c` as root
  by cloud-init. Use trusted UTF-8 text with LF endings up to 16 KiB.
  Terraform masks the input in normal plans. State, saved plans and the host
  configuration contain the script in plaintext. Never include credentials.

Initialization stays immutable after creation. Migrate to a new guest to
change it. Inspect guest cloud-init status and logs for package or script
failures. The provider never runs the script on the Terraform workstation.

## Additional disks and interfaces

The `disk` argument still defines the boot disk and `network_interface`
defines the primary interface. These optional inputs work with the
[VM example](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/examples/virtual-machine/main.tf) from version 0.1.0-alpha.3 onward.

```hcl
data_disks = [
  { name = "data", size_gib = 8 },
  { name = "logs", size_gib = 4 }
]
additional_network_interfaces = [
  { name = "backup", link = "eth1" }
]
```

Choose existing parent links on the target. Use unique lowercase DNS labels
within each list. The names `root` for disks and `lan` for interfaces are
reserved. Omit unused lists. All data disks start blank in the boot disk's
pool. The guest is responsible for partitioning, mounting and networking.
Check device identities inside the guest before formatting anything.
Multiple usable IPv4 addresses make `ipv4_address` null.

Disk and NIC order, names, sizes and links are fixed at creation. Changes
require migration to a new VM. Import preserves the complete ordered device
lists. Start and offline resize check the expected volume names in the pool.
Retirement retains **all** disks, including blank data volumes. Any retained
volume for the VM name blocks creation.

## Offline CPU and memory changes

Schedule downtime. Review each saved plan and apply it separately using the
same exclusive writer procedure as creation. Each plan should update the
existing VM in place.

1. Set `power_state = "stopped"` with the original CPU and memory values.
   Apply and check for a stopped, ready guest.
2. Keep the guest stopped, change `num_cpus` or `memory_mib` and apply.
   The provider checks allocations, available capacity and volumes again.
3. Keep the new size, set `power_state = "running"` and apply. Verify the
   guest sees the intended resources.

A resize never initiates a shutdown. A running override or an attempt to
combine power and sizing changes causes an error. Keep the applied sizes
in configuration for future operations, including retirement.

## Schema

The table lists required arguments. Power changes and offline CPU and memory changes are supported in place.

| Argument | Meaning |
| --- | --- |
| `node`, `expected_hostname` | Target IPv4 address and exact short hostname |
| `name` | Unique lowercase DNS label |
| `num_cpus`, `memory_mib` | Positive vCPU count and at least 256 MiB RAM |
| `disk.pool`, `disk.size_gib` | Existing dedicated pool and whole GiB allocation at least as large as the image virtual size |
| `disk.library`, `disk.image`, `disk.digest` | Existing library, file alias and trusted SHA-256 digest with `sha256:` prefix |
| `network_interface.link` | Existing parent link suitable for guest networking |
| `initialization.ssh_public_key` | One Ed25519 public key without comment or options |
| `power_state` | First create with `running`. Change to `stopped` for graceful stop and back to `running` for start. |

Other computed attributes are `id`, `stage`, `observed_power_state` and `ipv4_address`. A runtime
override can differ from the persistent setting until host reboot. Refresh
reports the observation. A no-change plan does not clear an operator's
temporary override. A create or start can clear a stale stop override after
the new matching definition is active and the domain is stopped and ready.

Creation and start count stopped guests towards the CPU, memory and selected
pool budgets. The host and VM group must have room for the guest and a
512 MiB allowance. For a finite VM group, the allocated VM RAM plus that
allowance must fit the ceiling. The group requires 256 MiB immediately free.
The provider can credit up to half the estimated clean inactive file cache,
capped at 1 GiB. Reclaim is an estimate. Disk capacity includes 1 GiB of
free space beyond the new allocation. Use a dedicated pool with a verified
mount. Image upload, image virtual-size inspection and permanent deletion
are outside this resource.

From alpha.5 the provider also checks budgets and every managed disk
when making a temporary start persistent. The guest counts once towards the
configured memory budget. Only the reserve needs to be available in addition
to RAM already used by the running guest. The pool must resolve to a ready
volume with one matching writable mount. If the mount is missing or another
mount covers the pool, inspect Talos volume and mount status before retrying.
Free space on a parent filesystem cannot satisfy this check.

## Import and recovery

Record the original resource ID privately. The format is
`node/expected_hostname/name/generation`. The generation is 32 lowercase
hex characters. Only provider-created definitions matching the original
host UUID, generation marker and supported model are importable. Import
reads the existing guest and leaves it untouched.

```zsh
terraform import taloshv_virtual_machine.demo "$ORIGINAL_VM_ID"
terraform plan -detailed-exitcode
```

Use import only for recovery after ensuring no other state controls the
guest. If a create response was lost, inspect the host first. The error
diagnostic includes the attempted ID. If the client was interrupted,
the cloud-init instance ID has the form `taloshv-<generation>-<fingerprint>`.
Check that marker privately against the original guest. Never publish raw
machine configuration. An absent definition, unavailable status or changed
hardware halts reconciliation for inspection. No automatic takeover or
replacement occurs. A failed power change can leave a runtime override.
Check both the persistent document and live status before retrying.

## Retirement

Preview a destroy in the dedicated example directory. Verify exactly one
expected removal. Set the exclusive writer flag on the saved-plan apply.
The provider requests graceful shutdown, waits for stopped and ready status,
and removes only the matching document. The operation has a four-minute
timeout and no forced power-off fallback. Any retained guest disk blocks
same-name recreation. Inspect all attachments before separately reclaiming
or preserving the disk. Add `lifecycle { prevent_destroy = true }` to
important VM configurations and keep independent backups.

## Validation scope

Terraform 1.16.2 installed `dannysheehan/taloshv` **0.1.0-beta.2** directly
from the Terraform Registry on Linux amd64. The live test used Talos 1.15.0,
Ubuntu 24.04, one vCPU and an 8 GiB boot disk in a local directory pool.

| Step | Observed result |
| --- | --- |
| Create | The VM booted with 768 MiB configured. Cloud-init completed and SSH worked after the Ed25519 host key was checked against the Talos serial console. |
| Resize | Planning a live resize failed as expected. After a graceful stop, an in-place update changed RAM to 704 MiB. |
| Restart | SSH verified the same host key. The boot ID changed, a test file persisted and guest-visible memory fell by 64 MiB. |
| Check drift | Repeat plans after creation, stop, resize and restart each returned exit code 0. |
| Destroy | One VM was removed and its Terraform state was empty. The retained boot disk blocked same-name recreation. The operator separately reclaimed the detached disk and verified the pool was empty. |

The active and persistent host configurations and the original guest definitions
matched their pre-test hashes. The original guests remained running.

Earlier tests separately covered isolated import, conflict refusal and name
reuse after disk cleanup. Concurrent edits were simulated. Live host reboot,
concurrent writers and a full NFS lifecycle remain untested.
