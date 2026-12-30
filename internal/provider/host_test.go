package provider

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

type fixture struct {
	fail  string
	empty bool
	lists int
}

func (f *fixture) Get(_ context.Context, p resource.Pointer, _ ...state.GetOption) (resource.Resource, error) {
	if p.Type() != network.HostnameStatusType || p.ID() != network.HostnameID || f.fail == p.Type() {
		return nil, errors.New("private detail")
	}
	h := network.NewHostnameStatus(network.NamespaceName, network.HostnameID)
	h.TypedSpec().Hostname = "worker"
	return h, nil
}
func (f *fixture) List(_ context.Context, k resource.Kind, _ ...state.ListOption) (resource.List, error) {
	f.lists++
	if f.fail == k.Type() {
		return resource.List{}, errors.New("private detail")
	}
	if f.empty {
		return resource.List{}, nil
	}
	var item resource.Resource
	switch k.Type() {
	case hypervisor.VirtualMachineStatusType:
		v := hypervisor.NewVirtualMachineStatus(hypervisor.NamespaceName, "demo")
		v.TypedSpec().PowerState = hypervisorhelpers.VirtualMachinePowerStateRunning
		v.TypedSpec().Stage = hypervisorhelpers.VirtualMachineStageReady
		v.TypedSpec().Addresses = []string{"192.0.2.14/24"}
		v.TypedSpec().RestartPending = true
		v.TypedSpec().Error = "private detail"
		item = v
	case storage.StoragePoolStatusType:
		item = storage.NewStoragePoolStatus(storage.NamespaceName, "pool")
	case hypervisor.ContentLibraryStatusType:
		item = hypervisor.NewContentLibraryStatus(hypervisor.NamespaceName, "images")
	default:
		panic("unexpected resource query")
	}
	return resource.List{Items: []resource.Resource{item}}, nil
}
func TestInventory(t *testing.T) {
	i := inventory{Hostname: "worker"}
	if err := i.read(t.Context(), &fixture{}); err != nil {
		t.Fatal(err)
	}
	if i.VMs["demo"] != (guest{IP: types.StringValue("192.0.2.14"), Power: "running", Stage: "ready", Restart: true}) {
		t.Fatal("wrong VM observation")
	}
	if _, ok := i.Pools["pool"]; !ok {
		t.Fatal("missing pool")
	}
	if _, ok := i.Libraries["images"]; !ok {
		t.Fatal("missing library")
	}
}
func TestEmptyInventory(t *testing.T) {
	i := inventory{Hostname: "worker"}
	if err := i.read(t.Context(), &fixture{empty: true}); err != nil {
		t.Fatal(err)
	}
	if i.VMs == nil || len(i.VMs) != 0 || i.Libraries == nil || i.Pools == nil {
		t.Fatal("expected empty maps")
	}
}
func TestWrongHostStopsBeforeListing(t *testing.T) {
	i := inventory{Hostname: "wrong"}
	f := &fixture{}
	if i.read(t.Context(), f) == nil || f.lists != 0 {
		t.Fatal("did not stop before inventory")
	}
}
func TestNoPartialResultsOrRawErrors(t *testing.T) {
	for _, kind := range []string{network.HostnameStatusType, hypervisor.VirtualMachineStatusType, storage.StoragePoolStatusType, hypervisor.ContentLibraryStatusType} {
		i := inventory{Hostname: "worker"}
		err := i.read(t.Context(), &fixture{fail: kind})
		if err == nil || strings.Contains(err.Error(), "private detail") || i.VMs != nil || i.Pools != nil || i.Libraries != nil {
			t.Errorf("unsafe response for %s", kind)
		}
	}
}
func TestProviderRegistration(t *testing.T) {
	p := New()
	if len(p.Resources(t.Context())) != 1 || len(p.DataSources(t.Context())) != 1 {
		t.Fatal("expected one VM resource and one host data source")
	}
}
