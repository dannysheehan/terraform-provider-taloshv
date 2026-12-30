package provider

import (
	"errors"
	"fmt"

	hv "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
)

type dataDisk struct {
	Name string `tfsdk:"name"`
	Size int64  `tfsdk:"size_gib"`
}

type extraNIC struct {
	Name string `tfsdk:"name"`
	Link string `tfsdk:"link"`
}

func (v vm) diskAllocation() (int64, error) {
	total := v.Disk.Size
	if total < 1 || total > 1<<20 || (v.Data != nil && len(v.Data) == 0) {
		return 0, errors.New("invalid disk allocation. Omit unused data_disks")
	}
	used := map[string]bool{"root": true}
	for _, d := range v.Data {
		if !label.MatchString(d.Name) || used[d.Name] || d.Size < 1 || d.Size > (1<<20)-total {
			return 0, errors.New("data disks require unique DNS labels other than root and positive sizes within the VM disk limit")
		}
		used[d.Name] = true
		total += d.Size
	}
	return total, nil
}

func (v vm) validateHardware() error {
	if _, err := v.diskAllocation(); err != nil {
		return err
	}
	if v.NICs != nil && len(v.NICs) == 0 {
		return errors.New("omit unused additional_network_interfaces")
	}
	names := map[string]bool{"lan": true}
	for _, nic := range v.NICs {
		if !label.MatchString(nic.Name) || names[nic.Name] || !identifier.MatchString(nic.Link) || len(nic.Link) > 15 {
			return errors.New("additional interfaces require a unique DNS label other than lan and a valid parent link")
		}
		names[nic.Name] = true
	}
	return nil
}

func (v vm) addDevices(m *hv.VirtualMachineConfigV1Alpha1) error {
	for _, d := range v.Data {
		disk := hv.VirtualMachineDisk{DiskName: d.Name, DiskPool: v.Disk.Pool, ProvisionConfig: hv.VirtualMachineDiskProvision{BlankConfig: &hv.VirtualMachineDiskBlank{}}}
		if err := disk.DiskSize.UnmarshalText([]byte(fmt.Sprintf("%dGiB", d.Size))); err != nil {
			return errors.New("invalid data disk size")
		}
		m.DisksConfig = append(m.DisksConfig, disk)
	}
	for _, nic := range v.NICs {
		m.NetworkingConfig.InterfacesConfig = append(m.NetworkingConfig.InterfacesConfig, hv.VirtualMachineInterface{InterfaceName: nic.Name, InterfaceLink: nic.Link})
	}
	return nil
}

func (v *vm) recoverDevices(m *hv.VirtualMachineConfigV1Alpha1) error {
	v.Data = nil
	v.NICs = nil
	for _, d := range m.Disks()[1:] {
		size := d.Size() / gib
		if d.Pool() != v.Disk.Pool || !d.Provision().Blank() || size < 1 || size > 1<<20 || d.Size()%gib != 0 {
			return errOwnership
		}
		v.Data = append(v.Data, dataDisk{Name: d.Name(), Size: int64(size)})
	}
	for _, nic := range m.Networking().Interfaces()[1:] {
		v.NICs = append(v.NICs, extraNIC{Name: nic.Name(), Link: nic.Link()})
	}
	return nil
}

func (v vm) volumes() map[string]bool {
	files := map[string]bool{v.Name + "__root.img": true}
	for _, d := range v.Data {
		files[v.Name+"__"+d.Name+".qcow2"] = true
	}
	return files
}

func resized(old, next vm) bool { return old.CPUs != next.CPUs || old.Memory != next.Memory }
