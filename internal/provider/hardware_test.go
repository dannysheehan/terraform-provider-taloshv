package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/types"
	"math"
	"reflect"
	"testing"
)

func TestExtraDevices(t *testing.T) {
	v, f := sample(t), sim(t)
	v.Data = []dataDisk{{"db", 2}, {"logs", 3}}
	v.NICs = []extraNIC{{"backup", "eth1"}, {"internal", "eth2"}}
	if files := v.volumes(); len(files) != 3 || !files["demo__db.qcow2"] || !files["demo__logs.qcow2"] || !files["demo__root.img"] {
		t.Fatal("unexpected Talos volume paths", files)
	}
	if total, err := v.diskAllocation(); err != nil || total != 13 {
		t.Fatal(total, err)
	}
	if err := change(t.Context(), f, &v, false, false); err != nil {
		t.Fatal(err)
	}
	if len(f.s.current.Disks()) != 3 || len(f.s.current.Networking().Interfaces()) != 3 || !f.s.current.Disks()[2].Provision().Blank() {
		t.Fatal("incorrect topology")
	}
	imported := vm{Node: v.Node, Hostname: v.Hostname, Name: v.Name, ID: v.ID}
	if err := refresh(t.Context(), f, &imported, true); err != nil || !reflect.DeepEqual(v, imported) {
		t.Fatal("topology import", err)
	}
	edited := v
	edited.Data = nil
	if powerEdit(v, edited) {
		t.Fatal("disk removal accepted")
	}
	edited = v
	edited.NICs = nil
	if powerEdit(v, edited) {
		t.Fatal("NIC removal accepted")
	}
	f.s.current.DisksConfig[1].DiskPool = "another"
	if err := refresh(t.Context(), f, &imported, true); err == nil {
		t.Fatal("foreign data disk accepted")
	}
}
func TestInvalidDevices(t *testing.T) {
	v := sample(t)
	for _, disks := range [][]dataDisk{{}, {{"root", 1}}, {{"bad/name", 1}}, {{"a", 0}}, {{"a", math.MaxInt64}}, {{"a", 1}, {"a", 2}}} {
		v.Data = disks
		if v.validate() == nil {
			t.Fatal("invalid disk set", disks)
		}
	}
	v.Data = nil
	for _, nics := range [][]extraNIC{{}, {{"lan", "eth0"}}, {{"extra", "/dev/foo"}}, {{"a", "eth1"}, {"a", "eth2"}}} {
		v.NICs = nics
		if v.validate() == nil {
			t.Fatal("invalid NIC set", nics)
		}
	}
}
func TestOfflineResize(t *testing.T) {
	ctx := t.Context()
	v, f := sample(t), sim(t)
	if err := change(ctx, f, &v, false, false); err != nil {
		t.Fatal(err)
	}
	enlarged := v
	enlarged.CPUs = 2
	if err := transition(ctx, f, &enlarged, &v, false, false); err == nil || f.stops != 0 {
		t.Fatal("online resize")
	}
	stopped := v
	stopped.Desired = "stopped"
	if err := transition(ctx, f, &stopped, &v, false, false); err != nil {
		t.Fatal(err)
	}
	enlarged = stopped
	enlarged.CPUs = 2
	enlarged.Memory = 1024
	enlarged.Power = types.StringUnknown()
	f.s.power = "running"
	if err := transition(ctx, f, &enlarged, &stopped, false, false); err == nil || f.stops != 1 {
		t.Fatal("resize with running override")
	}
	f.s.power = "stopped"
	if err := transition(ctx, f, &enlarged, &stopped, false, false); err != nil {
		t.Fatal(err)
	}
	if enlarged.ID != v.ID || enlarged.Power.ValueString() != "stopped" || f.s.current.CPU().Count() != 2 || f.s.current.Memory().Size() != 1024*mib {
		t.Fatal("offline resize did not preserve identity and power")
	}
}
