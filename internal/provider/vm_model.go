package provider

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/container"
	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	hv "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"golang.org/x/crypto/ssh"
)

const (
	mib       = 1 << 20
	gib       = 1 << 30
	keyPrefix = "#cloud-config\ndisable_root: true\nssh_pwauth: false\nssh_authorized_keys:\n  - "
)

type disk struct {
	Pool    string `tfsdk:"pool"`
	Size    int64  `tfsdk:"size_gib"`
	Library string `tfsdk:"library"`
	Image   string `tfsdk:"image"`
	Digest  string `tfsdk:"digest"`
}

type nic struct {
	Link string `tfsdk:"link"`
}

type seed struct {
	User     types.String `tfsdk:"username"`
	Packages []string     `tfsdk:"packages"`
	Script   types.String `tfsdk:"startup_script"`
	Key      string       `tfsdk:"ssh_public_key"`
}

func hostFingerprint(id string) types.String {
	return types.StringValue(fmt.Sprintf("%x", sha256.Sum256([]byte("taloshv-host/"+id))))
}

type vm struct {
	HostFingerprint types.String `tfsdk:"host_fingerprint"`
	Data            []dataDisk   `tfsdk:"data_disks"`
	NICs            []extraNIC   `tfsdk:"additional_network_interfaces"`
	IP              types.String `tfsdk:"ipv4_address"`
	Node            string       `tfsdk:"node"`
	Hostname        string       `tfsdk:"expected_hostname"`
	Name            string       `tfsdk:"name"`
	CPUs            int64        `tfsdk:"num_cpus"`
	Memory          int64        `tfsdk:"memory_mib"`
	Disk            disk         `tfsdk:"disk"`
	Network         nic          `tfsdk:"network_interface"`
	Init            seed         `tfsdk:"initialization"`
	ID              types.String `tfsdk:"id"`
	Desired         string       `tfsdk:"power_state"`
	Power           types.String `tfsdk:"observed_power_state"`
	Stage           types.String `tfsdk:"stage"`
}

var (
	label         = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
	identifier    = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,254}$")
	digestPattern = regexp.MustCompile("^sha256:[a-f0-9]{64}$")
	ownerPattern  = regexp.MustCompile("^[0-9a-f]{32}$")
	errOwnership  = errors.New("VM definition, host identity or generation differs. Refusing adoption or modification")
)

func (v vm) target() error {
	ip, e := netip.ParseAddr(v.Node)
	if e != nil || !ip.Is4() || !label.MatchString(v.Hostname) || !label.MatchString(v.Name) {
		return errors.New("use one IPv4 address, a short hostname and a lowercase DNS label for the VM")
	}
	return nil
}

func (v vm) validate() error {
	if err := v.target(); err != nil {
		return err
	}
	if v.Desired != "running" && v.Desired != "stopped" {
		return errors.New("set power_state to running or stopped")
	}
	d := v.Disk
	if v.CPUs < 1 || v.CPUs > 1024 || v.Memory < 256 || v.Memory > 1<<30 || d.Size < 1 || d.Size > 1<<20 {
		return errors.New("invalid CPU, memory or disk size. Minimum memory is 256 MiB")
	}
	for _, s := range []string{d.Pool, d.Library, d.Image, v.Network.Link} {
		if !identifier.MatchString(s) {
			return errors.New("invalid pool, library, file or link name")
		}
	}
	if !digestPattern.MatchString(d.Digest) {
		return errors.New("pin the image using sha256: followed by 64 lowercase hex digits")
	}
	k, _, _, _, e := ssh.ParseAuthorizedKey([]byte(v.Init.Key))
	if e != nil || k.Type() != ssh.KeyAlgoED25519 || strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))) != v.Init.Key {
		return errors.New("provide one canonical Ed25519 public key without options or comment")
	}
	if err := v.validateHardware(); err != nil {
		return err
	}
	return v.Init.validate()
}

func (v vm) prefix() string { return v.Node + "/" + v.Hostname + "/" + v.Name + "/" }

func (v vm) document(hostID string) (*hv.VirtualMachineConfigV1Alpha1, error) {
	if err := v.validate(); err != nil {
		return nil, err
	}
	id := v.ID.ValueString()
	if hostID == "" || !strings.HasPrefix(id, v.prefix()) || !ownerPattern.MatchString(strings.TrimPrefix(id, v.prefix())) {
		return nil, errOwnership
	}
	tag := fmt.Sprintf("taloshv-%s-%x", strings.TrimPrefix(id, v.prefix()), sha256.Sum256([]byte(hostID+"/"+id)))
	size := fmt.Sprintf("%dMiB", v.Memory)
	if v.Memory%1024 == 0 {
		size = fmt.Sprintf("%dGiB", v.Memory/1024)
	}
	data, err := v.Init.userData()
	if err != nil {
		return nil, err
	}
	raw := fmt.Sprintf(`apiVersion: v1alpha1
kind: VirtualMachineConfig
name: %q
powerState: %s
cpu: {count: %d}
memory: {size: %s}
firmware: {type: uefi}
console:
  serial: {enabled: true}
networking:
  interfaces:
    - {name: lan, link: %q}
disks:
  - name: root
    pool: %q
    size: %dGiB
    bootOrder: 1
    provision:
      fromImage: {library: %q, file: %q, digest: %q}
guest:
  cloudInit:
    pool: %q
    userData: %q
    metaData: %q
`, v.Name, v.Desired, v.CPUs, size, v.Network.Link, v.Disk.Pool, v.Disk.Size, v.Disk.Library, v.Disk.Image, v.Disk.Digest, v.Disk.Pool, data, "instance-id: "+tag+"\nlocal-hostname: "+v.Name+"\n")
	doc, e := configloader.NewFromBytes([]byte(raw))
	if e != nil || len(doc.Documents()) != 1 {
		return nil, errors.New("invalid VM document")
	}
	m, ok := doc.Documents()[0].(*hv.VirtualMachineConfigV1Alpha1)
	if !ok {
		return nil, errOwnership
	}
	if err := v.addDevices(m); err != nil {
		return nil, err
	}
	return m, nil
}

func encode(docs []config.Document) ([]byte, error) {
	c, err := container.New(docs...)
	if err != nil {
		return nil, errors.New("cannot construct machine documents")
	}
	b, err := c.EncodeBytes(encoder.WithComments(encoder.CommentsDisabled))
	if err != nil {
		return nil, errors.New("cannot encode machine documents")
	}
	return b, nil
}

func (v vm) matches(m *hv.VirtualMachineConfigV1Alpha1, hostID string) bool {
	expected, e := v.document(hostID)
	if e != nil || m == nil {
		return false
	}
	a, e := encode([]config.Document{expected})
	if e != nil {
		return false
	}
	b, e := encode([]config.Document{m})
	return e == nil && bytes.Equal(a, b)
}

// Only recover a provider-created VM with the original ID. Compare the entire
// reconstructed document before allowing any field into Terraform state.
func (v *vm) recover(m *hv.VirtualMachineConfigV1Alpha1, hostID string) error {
	if m == nil || len(m.Disks()) == 0 || len(m.Networking().Interfaces()) == 0 {
		return errOwnership
	}
	d := m.Disks()[0]
	img, ok := d.Provision().FromImage().Get()
	if !ok {
		return errOwnership
	}
	ci, ok := m.Guest().CloudInit().Get()
	if !ok {
		return errOwnership
	}
	diskGiB, memoryMiB := d.Size()/gib, m.Memory().Size()/mib
	if diskGiB > 1<<20 || memoryMiB > 1<<30 || d.Size()%gib != 0 || m.Memory().Size()%mib != 0 {
		return errOwnership
	}
	candidate := *v
	candidate.Desired = m.PowerState().String()
	init, err := decodeSeed(ci.UserData())
	if err != nil {
		return err
	}
	candidate.Init = init
	candidate.Disk = disk{Pool: d.Pool(), Size: int64(diskGiB), Library: img.Library(), Image: img.File(), Digest: img.Digest()}
	if err := candidate.recoverDevices(m); err != nil {
		return err
	}
	candidate.Network.Link = m.Networking().Interfaces()[0].Link()
	candidate.CPUs = int64(m.CPU().Count())
	candidate.Memory = int64(memoryMiB)
	if !candidate.matches(m, hostID) {
		return errOwnership
	}
	*v = candidate
	return nil
}
