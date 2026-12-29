# VM lifecycle roadmap

The current milestone exposes observed host inventory only.
The next feasibility work is stable host and guest identity, immutable
image selection and conflict detection for Talos machine configuration.

| Reference | Design to evaluate |
| --- | --- |
| [vSphere](https://github.com/vmware/terraform-provider-vsphere/blob/main/docs/resources/virtual_machine.md) | One VM resource with stable disk names and network interfaces |
| [ESXi](https://github.com/josenk/terraform-provider-esxi) | Explicit placement and separately managed storage |
| [Proxmox](https://github.com/bpg/terraform-provider-proxmox/blob/main/docs/resources/virtual_environment_vm.md) | Node selection, cloud-init and observed addresses |
| [libvirt](https://github.com/dmacvicar/terraform-provider-libvirt) | Independent compute and volume lifecycles |

Before enabling writes, demonstrate all of the following on disposable hosts.

1. Preview a single named VM document patch and reject competing changes,
   including full host configuration applies from other Terraform states.
2. Check all guest commitments and pool capacity. Refuse existing names and
   retained disk collisions. Require explicit import and detect replacements.
3. Test interrupted creates, repeat plans, drift and unavailable hosts.
   Distinguish desired power from temporary runtime overrides.
4. Verify graceful shutdown before document removal, retain disks by default
   and prove that unrelated guests survive. Never take ownership implicitly.
5. Test Terraform and OpenTofu separately before claiming support.

See [Talos VM configuration and power semantics](https://docs.siderolabs.com/hypervisor/virtual-machines/create-and-configure-a-virtual-machine).
