package provider

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	machine "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

func TestSavedCreateHost(t *testing.T) {
	f, v := sim(t), sample(t)
	v.HostFingerprint = types.StringUnknown()
	if err := change(t.Context(), f, &v, false, true); err != nil || !v.HostFingerprint.Equal(hostFingerprint("uuid")) {
		t.Fatalf("plan: %v", err)
	}
	for _, fp := range []types.String{types.StringUnknown(), types.StringNull(), hostFingerprint("different")} {
		bad := v
		bad.HostFingerprint = fp
		if change(t.Context(), f, &bad, false, false) == nil || f.writes != 0 || f.previews != 1 {
			t.Fatal("unbound create reached Talos")
		}
	}
	f.s.hostID = "replacement"
	if change(t.Context(), f, &v, false, false) == nil || f.writes != 0 {
		t.Fatal("replacement host accepted")
	}
	f.s.hostID = "uuid"
	if err := change(t.Context(), f, &v, false, false); err != nil {
		t.Fatal(err)
	}
	v.HostFingerprint = types.StringNull()
	if err := refresh(t.Context(), f, &v, false); err != nil || !v.HostFingerprint.Equal(hostFingerprint("uuid")) {
		t.Fatalf("legacy state refresh: %v", err)
	}
}

type deniedAdmission struct {
	*simulation
	seen []admission
}

func (f *deniedAdmission) preflight(_ context.Context, _ vm, _ []config.Document, m admission) error {
	f.seen = append(f.seen, m)
	return errors.New("over budget")
}

func TestPersistOverrideAdmission(t *testing.T) {
	f, v := sim(t), sample(t)
	if err := change(t.Context(), f, &v, false, false); err != nil {
		t.Fatal(err)
	}
	old := v
	v.Desired = "stopped"
	if err := transition(t.Context(), f, &v, &old, false, false); err != nil {
		t.Fatal(err)
	}
	f.s.power, f.s.override = "running", "running"
	if err := refresh(t.Context(), f, &v, false); err != nil {
		t.Fatal(err)
	}
	b := &deniedAdmission{simulation: f}
	n := v
	n.Desired = "running"
	for i, plan := range []bool{true, false} {
		if transition(t.Context(), b, &n, &v, false, plan) == nil || len(b.seen) != i+1 || b.seen[i] != persistRunning || f.writes != 2 {
			t.Fatal("override bypassed admission")
		}
	}
	if err := transition(t.Context(), f, &n, &v, false, false); err != nil || f.writes != 3 {
		t.Fatalf("allowed override: %v", err)
	}
}

func TestPoolSpace(t *testing.T) {
	const target = "/var/mnt/guests"
	for _, tc := range []struct {
		name  string
		valid bool
	}{
		{"partition", true},
		{"directory", true},
		{"nfs", true},
		{"ancestor", false},
		{"shadow", false},
		{"duplicate", false},
		{"source", false},
		{"volume", false},
		{"detached", false},
		{"readonly", false},
		{"relative", false},
		{"windows", false},
		{"sibling", false},
		{"unready", false},
		{"missing", false},
		{"traversal", false},
		{"bad spec", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := storage.StoragePoolStatusSpec{VolumeID: "u-guests", TargetPath: target + "/vm"}
			v := block.VolumeStatusSpec{Phase: block.VolumePhaseReady, Type: block.VolumeTypePartition, MountLocation: "/dev/test"}
			v.MountSpec.ParentID = "/var/mnt"
			v.MountSpec.TargetPath = "guests"
			m := block.MountStatusSpec{Target: target, Source: v.MountLocation}
			m.Spec.VolumeID = p.VolumeID
			m.Spec.ParentMountID = v.MountSpec.ParentID
			s := []*machine.MountStat{{MountedOn: "/var/mnt", Filesystem: "/dev/parent", Available: 999}, {MountedOn: target, Filesystem: m.Source, Available: 17}}
			switch tc.name {
			case "directory":
				v.Type = block.VolumeTypeDirectory
				m.Source = ""
				v.MountLocation = ""
			case "nfs":
				v.Type = block.VolumeTypeExternal
				m.Source = "nas:/guests"
				v.MountLocation = m.Source
				s[1].Filesystem = m.Source
			case "ancestor":
				s = s[:1]
			case "shadow":
				s = append(s, &machine.MountStat{MountedOn: p.TargetPath, Filesystem: "other"})
			case "duplicate":
				s = append(s, s[1])
			case "source":
				s[1].Filesystem = "other"
			case "volume":
				m.Spec.VolumeID = "other"
			case "detached":
				m.Detached = true
			case "readonly":
				m.Spec.ReadOnly = true
			case "relative":
				p.TargetPath = "guests"
			case "windows":
				p.TargetPath = target + "/vm\\sub"
			case "sibling":
				p.TargetPath = target + "2"
			case "unready":
				v.Phase = block.VolumePhase(0)
			case "missing":
				s = nil
			case "bad spec":
				v.MountSpec.TargetPath = "sub/../guests"
			case "traversal":
				p.TargetPath = target + "/../guests"
			}
			got, err := poolSpace(&p, &v, &m, s)
			if tc.valid && (err != nil || got != 17) || !tc.valid && (!errors.Is(err, errMount) || got != 0) {
				t.Fatalf("space %d, error %v", got, err)
			}
		})
	}
}

func TestAdmissionVolumes(t *testing.T) {
	v := sample(t)
	v.Data = []dataDisk{{"db", 1}}
	for _, tc := range []struct {
		mode  admission
		names []string
		valid bool
	}{
		{provision, []string{"other__root.img"}, true},
		{provision, []string{"demo__db.qcow2"}, false},
		{existingVolume, []string{"demo__root.img"}, false},
		{persistRunning, []string{"demo__root.img"}, false},
		{persistRunning, []string{"demo__db.qcow2"}, false},
		{persistRunning, []string{"demo__db.qcow2", "demo__root.img"}, true},
		{persistRunning, []string{"demo__db.qcow2", "demo__root.img", "demo__extra.img"}, false},
	} {
		names := tc.names
		err := checkVolumes(v, tc.mode, func() (*machine.StoragePoolServiceListResponse, error) {
			if len(names) == 0 {
				return nil, io.EOF
			}
			name := names[0]
			names = names[1:]
			return &machine.StoragePoolServiceListResponse{Name: name}, nil
		})
		if (err == nil) != tc.valid {
			t.Errorf("mode %d, files %v: %v", tc.mode, tc.names, err)
		}
	}
}

func TestUnknownCreateTarget(t *testing.T) {
	ctx := t.Context()
	r := &virtualMachine{}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	for _, key := range []string{"node", "expected_hostname", "name"} {
		t.Run(key, func(t *testing.T) {
			plan := tfsdk.Plan{Schema: schema.Schema}
			if d := plan.Set(ctx, sample(t)); d.HasError() {
				t.Fatal(d)
			}
			if d := plan.SetAttribute(ctx, path.Root(key), types.StringUnknown()); d.HasError() {
				t.Fatal(d)
			}
			req := resource.ModifyPlanRequest{Config: tfsdk.Config{Raw: plan.Raw, Schema: schema.Schema}, Plan: plan}
			resp := resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(ctx, req, &resp)
			if !resp.Diagnostics.HasError() || resp.Diagnostics[0].Summary() != "Unknown VM target" {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
		})
	}
}
