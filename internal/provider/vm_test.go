package provider

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	hv "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"golang.org/x/crypto/ssh"
)

func sample(t *testing.T) vm {
	t.Helper()
	pub, _, e := ed25519.GenerateKey(nil)
	if e != nil {
		t.Fatal(e)
	}
	key, e := ssh.NewPublicKey(pub)
	if e != nil {
		t.Fatal(e)
	}
	v := vm{HostFingerprint: hostFingerprint("uuid"), Desired: "running", Node: "192.0.2.10", Hostname: "host", Name: "demo", CPUs: 1, Memory: 768, Disk: disk{"guests", 8, "images", "ubuntu.img", "sha256:" + strings.Repeat("a", 64)}, Network: nic{"eth0"}, Init: seed{Key: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))}}
	v.ID = types.StringValue(v.prefix() + strings.Repeat("1", 32))
	return v
}

type simulation struct {
	s                                             snapshot
	conflict, stopFail, lostResponse, previewFail bool
	previews, stops, writes                       int
}

func sim(t *testing.T) *simulation {
	other := sample(t)
	other.Name = "other"
	other.ID = types.StringValue(other.prefix() + strings.Repeat("2", 32))
	doc, e := other.document("uuid")
	if e != nil {
		t.Fatal(e)
	}
	s := snapshot{hostID: "uuid", docs: []config.Document{doc}}
	s.raw, e = encode(s.docs)
	if e != nil {
		t.Fatal(e)
	}
	return &simulation{s: s}
}

func (f *simulation) snapshot(context.Context, vm) (snapshot, error) { return f.s, nil }

func (f *simulation) preflight(context.Context, vm, []config.Document, admission) error { return nil }

func (f *simulation) start(context.Context, string) error {
	f.s.power = "running"
	f.s.override = ""
	return nil
}

func (f *simulation) stop(context.Context, string) error {
	f.stops++
	if f.stopFail {
		return errors.New("stop failed")
	}
	f.s.power = "stopped"
	f.s.override = "stopped"
	return nil
}

func (f *simulation) apply(_ context.Context, data []byte, diff string) error {
	if diff != "" {
		f.previews++
		if f.conflict {
			f.s.revision += "x"
		}
		if f.previewFail {
			return errors.New("preview rejected")
		}
		return nil
	}
	f.writes++
	c, e := configloader.NewFromBytes(data)
	if e != nil {
		return e
	}
	f.s.docs = c.Documents()
	f.s.raw = data
	f.s.current = nil
	f.s.power = ""
	f.s.stage = ""
	for _, doc := range f.s.docs {
		m := doc.(*hv.VirtualMachineConfigV1Alpha1)
		if m.Name() == "demo" {
			f.s.current = m
			f.s.power = m.PowerState().String()
			if f.s.override != "" {
				f.s.power = f.s.override
			}
			f.s.stage = "ready"
		}
	}
	if f.lostResponse {
		return errors.New("lost response")
	}
	return nil
}

func TestLifecycle(t *testing.T) {
	f, v := sim(t), sample(t)
	original := f.s.raw
	if e := change(t.Context(), f, &v, false, true); e != nil || f.writes != 0 || f.previews != 1 {
		t.Fatalf("preview %v", e)
	}
	if e := change(t.Context(), f, &v, false, false); e != nil {
		t.Fatal(e)
	}
	if e := change(t.Context(), f, &v, false, false); e == nil || f.writes != 1 {
		t.Fatal("implicit adoption")
	}
	if e := refresh(t.Context(), f, &v, false); e != nil {
		t.Fatal(e)
	}
	imported := vm{Node: v.Node, Hostname: v.Hostname, Name: v.Name, ID: v.ID}
	if e := refresh(t.Context(), f, &imported, true); e != nil || !reflect.DeepEqual(imported, v) {
		t.Fatalf("import %v", e)
	}
	if e := change(t.Context(), f, &v, true, true); e != nil || f.stops != 0 {
		t.Fatalf("destroy preview %v", e)
	}
	if e := change(t.Context(), f, &v, true, false); e != nil {
		t.Fatal(e)
	}
	if f.writes != 2 || f.stops != 1 || !bytes.Equal(original, f.s.raw) {
		t.Fatal("unrelated host documents changed")
	}
}

func TestConflictAndFailedPreview(t *testing.T) {
	for _, conflict := range []bool{true, false} {
		f, v := sim(t), sample(t)
		f.conflict = conflict
		f.previewFail = !conflict
		if change(t.Context(), f, &v, false, false) == nil || f.writes != 0 {
			t.Fatal("unsafe write")
		}
	}
}

func TestFailedStopRetainsGuest(t *testing.T) {
	f, v := sim(t), sample(t)
	if e := change(t.Context(), f, &v, false, false); e != nil {
		t.Fatal(e)
	}
	f.stopFail = true
	if change(t.Context(), f, &v, true, false) == nil || f.writes != 1 || f.s.current == nil {
		t.Fatal("unsafe retirement")
	}
}

func TestLostResponseAndReplacement(t *testing.T) {
	f, v := sim(t), sample(t)
	f.lostResponse = true
	if change(t.Context(), f, &v, false, false) == nil {
		t.Fatal("lost response ignored")
	}
	if e := refresh(t.Context(), f, &v, true); e != nil {
		t.Fatal(e)
	}
	if v.matches(f.s.current, "another-host") {
		t.Fatal("accepted different host")
	}
	v.ID = types.StringValue(v.prefix() + strings.Repeat("3", 32))
	if refresh(t.Context(), f, &v, true) == nil || change(t.Context(), f, &v, true, false) == nil || f.stops != 0 {
		t.Fatal("reused name accepted")
	}
}

func TestInvalidInput(t *testing.T) {
	for _, edit := range []func(*vm){
		func(v *vm) { v.Init.Key += "\nruncmd: []" }, func(v *vm) { v.Name = "../other" }, func(v *vm) { v.Disk.Image = "../cloud.img" }, func(v *vm) { v.Disk.Digest = "latest" }, func(v *vm) { v.Memory = -1 },
	} {
		v := sample(t)
		edit(&v)
		if v.validate() == nil {
			t.Fatal("invalid input allowed")
		}
	}
}

func TestCacheAndBudgets(t *testing.T) {
	n := func(size int64) string { return strconv.FormatInt(size*mib, 10) }
	stats := "file 1900000000\ninactive_file 1890000000\nfile_dirty 0\nfile_writeback 0\nshmem 0\nfile_mapped 0\nunevictable 0"
	if e := checkRAM(768*mib, 3840*mib, n(5120), n(4375), stats); e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{"", strings.Replace(stats, "file_dirty 0", "file_dirty 1800000000", 1)} {
		if checkRAM(768*mib, 3840*mib, n(5120), n(4375), s) == nil {
			t.Fatal("unsafe cache credit")
		}
	}
	if checkRAM(768*mib, 3840*mib, n(5120), n(4900), stats) == nil {
		t.Fatal("free reserve ignored")
	}
	f, v := sim(t), sample(t)
	m, _ := v.document(f.s.hostID)
	t.Setenv("TALOSHV_MAX_CPUS", "2")
	t.Setenv("TALOSHV_MAX_MEMORY_MIB", "1536")
	t.Setenv("TALOSHV_MAX_POOL_GIB", "16")
	docs := append(f.s.docs, m)
	if _, e := commitments(v, docs); e != nil {
		t.Fatal(e)
	}
	for _, k := range []string{"TALOSHV_MAX_CPUS", "TALOSHV_MAX_MEMORY_MIB", "TALOSHV_MAX_POOL_GIB"} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, "1")
			if _, e := commitments(v, docs); e == nil {
				t.Fatal("budget ignored")
			}
		})
	}
}

func TestWriterLock(t *testing.T) {
	t.Setenv("LocalAppData", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TALOSHV_EXCLUSIVE_WRITER", "")
	if _, e := lock(t.Context(), writeConfig); e == nil {
		t.Fatal("implicit writes allowed")
	}
	t.Setenv("TALOSHV_EXCLUSIVE_WRITER", "1")
	unlock, e := lock(t.Context(), writeConfig)
	if e != nil {
		t.Fatal(e)
	}
	defer unlock()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = lock(ctx, writeConfig); e == nil {
		t.Fatal("second writer acquired lock")
	}
}

func TestPowerUpdate(t *testing.T) {
	f, v := sim(t), sample(t)
	if e := change(t.Context(), f, &v, false, false); e != nil {
		t.Fatal(e)
	}
	next := v
	next.Desired = "stopped"
	next.Memory++
	if transition(t.Context(), f, &next, &v, false, false) == nil || f.stops != 0 {
		t.Fatal("hardware edit accepted")
	}
	next.Memory--
	if e := transition(t.Context(), f, &next, &v, false, false); e != nil || f.stops != 1 || f.s.power != "stopped" {
		t.Fatalf("stop: %v", e)
	}
	if e := transition(t.Context(), f, &v, &next, false, false); e != nil || f.s.power != "running" {
		t.Fatalf("start: %v", e)
	}
}

func TestStopOverrideSurvivesNameReuse(t *testing.T) {
	f, v := sim(t), sample(t)
	f.s.override = "stopped"
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := change(ctx, f, &v, false, false); err != nil {
		t.Fatal(err)
	}
	if f.s.override != "" || f.s.power != "running" {
		t.Fatal("inherited override was not cleared")
	}
}

func TestMissingStatusAndDrift(t *testing.T) {
	f, v := sim(t), sample(t)
	if err := change(t.Context(), f, &v, false, false); err != nil {
		t.Fatal(err)
	}
	f.s.power = ""
	if refresh(t.Context(), f, &v, false) == nil {
		t.Fatal("missing status accepted")
	}
	f.s.power = "running"
	v.Memory++
	if refresh(t.Context(), f, &v, false) == nil || change(t.Context(), f, &v, true, false) == nil || f.stops != 0 {
		t.Fatal("modified VM accepted")
	}
}

func TestRejectOversizedGuestCommitments(t *testing.T) {
	t.Setenv("TALOSHV_MAX_CPUS", "4")
	t.Setenv("TALOSHV_MAX_MEMORY_MIB", "4096")
	t.Setenv("TALOSHV_MAX_POOL_GIB", "48")
	for _, field := range []string{"memory", "disk"} {
		t.Run(field, func(t *testing.T) {
			v := sample(t)
			m, err := v.document("host")
			if err != nil {
				t.Fatal(err)
			}
			size := &m.MemoryConfig.MemorySize
			if field == "disk" {
				size = &m.DisksConfig[0].DiskSize
			}
			if err := size.UnmarshalText([]byte("8EiB")); err != nil {
				t.Fatal(err)
			}
			if _, err := commitments(v, []config.Document{m}); err == nil {
				t.Fatal("accepted out-of-range byte count")
			}
			original := v
			if err := v.recover(m, "host"); err == nil || !reflect.DeepEqual(v, original) {
				t.Fatal("unsafe size imported into state")
			}
		})
	}
}
