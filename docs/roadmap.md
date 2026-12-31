# VM lifecycle roadmap

## Current scope

The first VM resource supports one UEFI guest per resource, a pinned
image, a boot disk, optional data disks and multiple NICs, key-only initialization, import, persistent power
changes and graceful retirement. See the [resource guide](resources/virtual_machine.md).

| Reference | Design to evaluate |
| --- | --- |
| [vSphere](https://github.com/vmware/terraform-provider-vsphere/blob/main/docs/resources/virtual_machine.md) | One VM resource with stable disk names and network interfaces |
| [ESXi](https://github.com/josenk/terraform-provider-esxi) | Explicit placement and separately managed storage |
| [Proxmox](https://github.com/bpg/terraform-provider-proxmox/blob/main/docs/resources/virtual_environment_vm.md) | Node selection, cloud-init and observed addresses |
| [libvirt](https://github.com/dmacvicar/terraform-provider-libvirt) | Independent compute and volume lifecycles |

## Proposed path to v1.0

Keep the first stable contract focused on managing native guests on an
existing host with **one coordinated configuration writer**. Keep destroy
non-destructive to storage. The [beta.2 Registry test](resources/virtual_machine.md#validation-scope)
establishes the normal lifecycle on local storage. It leaves three release
questions open.

### 1. Can an existing guest survive a provider upgrade?

Start with a disposable beta.2 guest and its original Terraform state.
Save a private backup and record its resource ID. Upgrade only the provider
to the candidate in the same working directory. Discard old saved plans.
Require a fresh `terraform plan -detailed-exitcode` to exit 0 with the same
ID, disks and NICs. Verify an in-place power change and a second clean plan.
Repeat the [isolated import check](acceptance.md#upgrade-and-admission-checks)
as a separate recovery test. Import alone skips reading the previous state.

Before freezing the schema, review the resource ID, ownership checks,
defaults and fields that cannot change after creation. Test state migration
for any incompatible schema change and document the supported upgrade path.

### 2. Can operators recover safely after an interrupted write?

On a dedicated test host, interrupt the client after a configuration write
and during a power transition. Exercise the [recovery guide](recovery.md)
with a lost response and a host reboot. Check active and persistent
configuration, power overrides, disk attachments and guest identity.
Require a clean plan after reconciliation or a clear diagnostic that stops
writes. Verify unrelated documents are unchanged and no disk is deleted.
Do not run disruptive cases on a shared cluster.

### 3. Can the release process ship a stable version?

The [package script](../scripts/package.sh) and [release checks](../scripts/check-release.sh)
require a prerelease suffix. The [workflow](../.github/workflows/prerelease.yml)
also publishes with `--prerelease`. Add a tested stable path before tagging
v1.0.0. Rehearse a stable version without publishing, including malformed
version rejection, the manifest, six ZIPs and both signatures. Preserve the
protected environment and maintainer review.

Adapt the [acceptance checks](acceptance.md) to run without a development
override, then test a candidate installed from the Registry. Publish the
tested platform and storage matrix. Keep
Windows, Linux arm64 and remote storage limitations explicit until native
installation tests and an NFS create-through-retirement test pass. Verify a
clean Registry install again after publication.

## Features to evaluate separately

- **Remote storage and guest discovery.** Test NFS boot, restart and disk
  retention. Evaluate explicit address selection for guests with multiple NICs.
- **Independent volumes.** Design attach, detach and import semantics before
  offering separate volume ownership. Keep permanent deletion explicit.
- **Multiple writers.** Investigate conditional host writes or coordination
  shared by every controller. The local provider lock cannot serialize other
  machines or tools. Keep the [single-writer requirement](../SECURITY.md#single-writer-requirement)
  until cross-controller behavior is proven.

See [Talos VM configuration and power semantics](https://docs.siderolabs.com/hypervisor/virtual-machines/create-and-configure-a-virtual-machine).
