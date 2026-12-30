# VM lifecycle roadmap

The first VM resource supports one UEFI guest per resource, a pinned
image, a boot disk, optional data disks and multiple NICs, key-only initialization, import, persistent power
changes and graceful retirement. See the [resource guide](resources/virtual_machine.md).

| Reference | Design to evaluate |
| --- | --- |
| [vSphere](https://github.com/vmware/terraform-provider-vsphere/blob/main/docs/resources/virtual_machine.md) | One VM resource with stable disk names and network interfaces |
| [ESXi](https://github.com/josenk/terraform-provider-esxi) | Explicit placement and separately managed storage |
| [Proxmox](https://github.com/bpg/terraform-provider-proxmox/blob/main/docs/resources/virtual_environment_vm.md) | Node selection, cloud-init and observed addresses |
| [libvirt](https://github.com/dmacvicar/terraform-provider-libvirt) | Independent compute and volume lifecycles |

## Next work

1. Investigate cross-controller locking and conditional writes before
   supporting simultaneous writers. The current design requires exclusive access.
2. Extend [simulated interruption coverage](recovery.md) to a dedicated
   host for network loss and reboot during power changes.
3. Evaluate explicit data volume lifecycle management and guest address selection.
   Keep permanent disk deletion separate.
4. Expand [acceptance coverage](acceptance.md) to more images and remote pools.
   Vagrant compatibility results do not validate this provider.

See [Talos VM configuration and power semantics](https://docs.siderolabs.com/hypervisor/virtual-machines/create-and-configure-a-virtual-machine).
