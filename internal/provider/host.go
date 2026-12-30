package provider

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

type host struct{}
type guest struct {
	IP      types.String `tfsdk:"ipv4_address"`
	Power   string       `tfsdk:"power_state"`
	Stage   string       `tfsdk:"stage"`
	Restart bool         `tfsdk:"restart_pending"`
}
type inventory struct {
	Node      string            `tfsdk:"node"`
	Hostname  string            `tfsdk:"expected_hostname"`
	VMs       map[string]guest  `tfsdk:"virtual_machines"`
	Pools     map[string]string `tfsdk:"storage_pools"`
	Libraries map[string]string `tfsdk:"content_libraries"`
}

func (*host) Metadata(_ context.Context, req datasource.MetadataRequest, r *datasource.MetadataResponse) {
	r.TypeName = req.ProviderTypeName + "_host"
}
func (*host) Schema(_ context.Context, _ datasource.SchemaRequest, r *datasource.SchemaResponse) {
	r.Schema = schema.Schema{Description: "Read observed inventory from one verified Talos node.", Attributes: map[string]schema.Attribute{
		"node":              schema.StringAttribute{Required: true, Description: "IPv4 address of the Talos node."},
		"expected_hostname": schema.StringAttribute{Required: true, Description: "Exact short hostname required before inventory reads."},
		"storage_pools":     schema.MapAttribute{Computed: true, ElementType: types.StringType, Description: "Pool phases by name."},
		"content_libraries": schema.MapAttribute{Computed: true, ElementType: types.StringType, Description: "Library phases by name."},
		"virtual_machines": schema.MapNestedAttribute{Computed: true, Description: "VM status by name.", NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
			"ipv4_address":    schema.StringAttribute{Computed: true},
			"power_state":     schema.StringAttribute{Computed: true},
			"stage":           schema.StringAttribute{Computed: true},
			"restart_pending": schema.BoolAttribute{Computed: true},
		}}},
	}}
}

func (*host) Read(ctx context.Context, req datasource.ReadRequest, r *datasource.ReadResponse) {
	var inv inventory
	r.Diagnostics.Append(req.Config.Get(ctx, &inv)...)
	if r.Diagnostics.HasError() {
		return
	}
	ip, err := netip.ParseAddr(inv.Node)
	if err != nil || !ip.Is4() || strings.TrimSpace(inv.Hostname) == "" {
		r.Diagnostics.AddError("Invalid host", "Provide one IPv4 address and a nonempty expected_hostname.")
		return
	}
	cfg := os.Getenv("TALOSCONFIG")
	if !filepath.IsAbs(cfg) || len(filepath.SplitList(cfg)) != 1 {
		r.Diagnostics.AddError("Invalid TALOSCONFIG", "Set TALOSCONFIG to one absolute client configuration path.")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	c, err := client.New(ctx, client.WithConfigFromFile(cfg))
	if err != nil {
		r.Diagnostics.AddError("Talos client unavailable", "Check the client configuration and current context.")
		return
	}
	defer func() {
		if closeErr := c.Close(); closeErr != nil {
			r.Diagnostics.AddWarning("Talos connection cleanup", "Could not close the inventory client.")
		}
	}()
	if err = inv.read(client.WithNode(ctx, inv.Node), c.State()); err != nil {
		r.Diagnostics.AddError("Talos inventory unavailable", err.Error())
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, &inv)...)
}

// Use only the read interface. Never propagate server messages or machine documents.
func (i *inventory) read(ctx context.Context, st state.CoreStateReader) error {
	h, err := safe.StateGetByID[*network.HostnameStatus](ctx, st, network.HostnameID)
	if err != nil {
		return errors.New("cannot read node hostname. Check the endpoint and access")
	}
	if h.TypedSpec().Hostname != i.Hostname {
		return errors.New("target hostname mismatch")
	}
	vms, err := safe.StateListAll[*hypervisor.VirtualMachineStatus](ctx, st)
	if err != nil {
		return errors.New("cannot list VM statuses")
	}
	pools, err := safe.StateListAll[*storage.StoragePoolStatus](ctx, st)
	if err != nil {
		return errors.New("cannot list storage pool statuses")
	}
	libs, err := safe.StateListAll[*hypervisor.ContentLibraryStatus](ctx, st)
	if err != nil {
		return errors.New("cannot list content library statuses")
	}
	i.VMs = make(map[string]guest)
	i.Pools = make(map[string]string)
	i.Libraries = make(map[string]string)
	for vm := range vms.All() {
		s := vm.TypedSpec()
		i.VMs[vm.Metadata().ID()] = guest{IP: guestIPv4(s.PowerState.String(), s.Addresses), Power: s.PowerState.String(), Stage: s.Stage.String(), Restart: s.RestartPending}
	}
	for p := range pools.All() {
		i.Pools[p.Metadata().ID()] = p.TypedSpec().Phase.String()
	}
	for l := range libs.All() {
		i.Libraries[l.Metadata().ID()] = l.TypedSpec().Phase.String()
	}
	return nil
}
