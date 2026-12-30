package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	machine "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	hv "github.com/siderolabs/talos/pkg/machinery/config/types/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	cfg "github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/hardware"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
	"google.golang.org/grpc/status"
)

type snapshot struct {
	addresses              []string
	hostID, revision       string
	docs                   []config.Document
	raw                    []byte
	current                *hv.VirtualMachineConfigV1Alpha1
	power, stage, override string
}

type api struct{ c *client.Client }

func (a api) snapshot(ctx context.Context, v vm) (snapshot, error) {
	var s snapshot
	h, e := safe.StateGetByID[*network.HostnameStatus](ctx, a.c.State(), network.HostnameID)
	if e != nil || h.TypedSpec().Hostname != v.Hostname {
		return s, errors.New("cannot verify target hostname")
	}
	info, e := safe.StateGetByID[*hardware.SystemInformation](ctx, a.c.State(), hardware.SystemInformationID)
	if e != nil || info.TypedSpec().UUID == "" {
		return s, errors.New("cannot verify host UUID")
	}
	s.hostID = info.TypedSpec().UUID
	p, e := safe.StateGetByID[*cfg.MachineConfig](ctx, a.c.State(), cfg.PersistentID)
	if e != nil {
		return s, errors.New("cannot read persistent machine configuration")
	}
	active, e := safe.StateGetByID[*cfg.MachineConfig](ctx, a.c.State(), cfg.ActiveID)
	if e != nil {
		return s, errors.New("cannot read active machine configuration")
	}
	s.docs = p.Container().Documents()
	if len(s.docs) == 0 || p.Container().RawV1Alpha1() == nil {
		return s, errors.New("missing base machine configuration")
	}
	s.raw, e = encode(s.docs)
	if e != nil {
		return s, e
	}
	b, e := encode(active.Container().Documents())
	if e != nil || !bytes.Equal(s.raw, b) {
		return s, errors.New("active and persistent configuration differ. Resolve pending host changes first")
	}
	s.revision = p.Metadata().Version().String() + "/" + active.Metadata().Version().String()
	for _, doc := range s.docs {
		if m, ok := doc.(*hv.VirtualMachineConfigV1Alpha1); ok && m.Name() == v.Name {
			if s.current != nil {
				return s, errOwnership
			}
			s.current = m
		}
	}
	status, e := safe.StateGetByID[*hypervisor.VirtualMachineStatus](ctx, a.c.State(), v.Name)
	if e == nil {
		s.power = status.TypedSpec().PowerState.String()
		s.stage = status.TypedSpec().Stage.String()
		s.addresses = status.TypedSpec().Addresses
	} else if !state.IsNotFoundError(e) {
		return s, errors.New("cannot read VM runtime status")
	}
	override, e := safe.StateGetByID[*hypervisor.VirtualMachinePowerOverride](ctx, a.c.State(), v.Name)
	if e == nil {
		s.override = override.TypedSpec().PowerState
	} else if !state.IsNotFoundError(e) {
		return s, errors.New("cannot verify runtime power override")
	}
	return s, nil
}

func (a api) apply(ctx context.Context, data []byte, diff string) error {
	preview := diff != ""
	r, e := a.c.ApplyConfiguration(ctx, &machine.ApplyConfigurationRequest{Data: data, Mode: machine.ApplyConfigurationRequest_NO_REBOOT, DryRun: preview})
	return checkConfigurationReply(r, e, diff)
}

func checkConfigurationReply(r *machine.ApplyConfigurationResponse, e error, diff string) error {
	preview := diff != ""
	if e != nil {
		return fmt.Errorf("configuration RPC to Talos failed (dry run %t, code %s). Inspect the node before retrying", preview, status.Code(e))
	}
	if len(r.GetMessages()) != 1 || r.Messages[0] == nil {
		return fmt.Errorf("expected one Talos configuration reply (dry run %t). Inspect the node before retrying", preview)
	}
	msg := r.Messages[0]
	_, actual, found := strings.Cut(msg.ModeDetails, "Config diff:\n\n")
	if preview && (!found || actual != diff) {
		return errors.New("server preview differs from the expected document change")
	}
	if msg.Mode != machine.ApplyConfigurationRequest_NO_REBOOT {
		return errors.New("talos did not confirm no-reboot mode")
	}
	return nil
}

func (a api) stop(ctx context.Context, name string) error {
	_, e := a.c.HypervisorService().Stop(ctx, &machine.VirtualMachineStopRequest{Name: name, Force: false})
	if e != nil {
		return errors.New("graceful stop request failed. Definition retained")
	}
	return nil
}

func (a api) file(ctx context.Context, path string) (string, error) {
	f, e := a.c.Read(ctx, path)
	if e != nil {
		return "", errors.New("cannot read host memory accounting")
	}

	b, e := io.ReadAll(io.LimitReader(f, 65536))
	if closeErr := f.Close(); e != nil || closeErr != nil {
		return "", errors.New("cannot read memory counters")
	}
	return strings.TrimSpace(string(b)), nil
}

func counter(raw, key string) (int64, error) {
	for line := range strings.Lines(raw) {
		fields := strings.Fields(line)
		if len(fields) > 1 && fields[0] == key {
			n, e := strconv.ParseInt(fields[1], 10, 64)
			if e == nil && n >= 0 {
				return n, nil
			}
		}
	}
	return 0, errors.New("invalid memory counter")
}

func checkRAM(request, total int64, ceiling, current, stats string) error {
	if ceiling == "max" {
		return nil
	}
	limit, e := strconv.ParseInt(ceiling, 10, 64)
	used, e2 := strconv.ParseInt(current, 10, 64)
	if e != nil || e2 != nil || used < 0 || limit < 0 || total > limit-512*mib {
		return errors.New("VM allocations plus 512 MiB exceed the group limit or counters are invalid")
	}
	free := limit - used
	needed := request + 512*mib
	if free >= needed {
		return nil
	}
	cache := used
	for _, key := range []string{"file", "inactive_file", "file_dirty", "file_writeback", "file_mapped", "shmem", "unevictable"} {
		n, e := counter(stats, key)
		if e != nil {
			return e
		}
		if key == "file" || key == "inactive_file" {
			cache = min(cache, n)
		} else {
			cache = max(0, cache-n)
		}
	}
	credit := min(cache/2, int64(gib))
	if free < 256*mib || free+credit < needed {
		return fmt.Errorf("VM group has %d MiB free and %d MiB cache credit. Need %d MiB with 256 MiB free", free/mib, credit/mib, needed/mib)
	}
	return nil
}

func commitments(v vm, docs []config.Document) (int64, error) {
	limits := map[string]int64{}
	for _, key := range []string{"TALOSHV_MAX_CPUS", "TALOSHV_MAX_MEMORY_MIB", "TALOSHV_MAX_POOL_GIB"} {
		n, e := strconv.ParseInt(os.Getenv(key), 10, 31)
		if e != nil || n < 1 {
			return 0, fmt.Errorf("set a positive %s budget", key)
		}
		limits[key] = n
	}
	cpus, ram, diskBytes := limits["TALOSHV_MAX_CPUS"], limits["TALOSHV_MAX_MEMORY_MIB"]*mib, limits["TALOSHV_MAX_POOL_GIB"]*gib
	total := int64(0)
	for _, d := range docs {
		m, ok := d.(*hv.VirtualMachineConfigV1Alpha1)
		if !ok {
			continue
		}
		guestBytes := m.Memory().Size()
		if guestBytes > math.MaxInt64 || int64(m.CPU().Count()) > cpus || int64(guestBytes) > ram {
			return 0, errors.New("configured guest CPU or RAM budget exceeded")
		}
		cpus -= int64(m.CPU().Count())
		ram -= int64(guestBytes)
		total += int64(guestBytes)
		for _, disk := range m.Disks() {
			if disk.Pool() == v.Disk.Pool {
				size := disk.Size()
				if size > math.MaxInt64 || int64(size) > diskBytes {
					return 0, errors.New("configured pool disk budget exceeded")
				}
				diskBytes -= int64(size)
			}
		}
	}
	return total, nil
}

func (a api) start(ctx context.Context, name string) error {
	_, e := a.c.HypervisorService().Start(ctx, &machine.VirtualMachineStartRequest{Name: name})
	if e != nil {
		return errors.New("could not clear the runtime power override. Check VM status")
	}
	return nil
}

func (a api) preflight(ctx context.Context, v vm, docs []config.Document, mode admission) error {
	total, e := commitments(v, docs)
	if e != nil {
		return e
	}
	request := v.Memory
	if mode == persistRunning {
		request = 0
	}
	mem, e := a.file(ctx, "/proc/meminfo")
	if e != nil {
		return e
	}
	available, e := counter(mem, "MemAvailable:")
	if e != nil || available < (request+512)*1024 {
		return errors.New("insufficient available host RAM")
	}
	var values []string
	for _, key := range []string{"max", "current", "stat"} {
		raw, e := a.file(ctx, "/sys/fs/cgroup/virtualmachines.partition/memory."+key)
		if e != nil {
			return e
		}
		values = append(values, raw)
	}
	if e = checkRAM(request*mib, total, values[0], values[1], values[2]); e != nil {
		return e
	}
	d := v.Disk
	pool, e := safe.StateGetByID[*storage.StoragePoolStatus](ctx, a.c.State(), d.Pool)
	if e != nil || pool.TypedSpec().Phase.String() != "ready" {
		return errors.New("storage pool unavailable")
	}
	id := pool.TypedSpec().VolumeID
	if id == "" {
		return errMount
	}
	volume, e := safe.StateGetByID[*block.VolumeStatus](ctx, a.c.State(), id)
	if e != nil {
		return errMount
	}
	mount, e := safe.StateGetByID[*block.MountStatus](ctx, a.c.State(), id)
	if e != nil {
		return errMount
	}
	mounts, e := a.c.Mounts(ctx)
	if e != nil || len(mounts.GetMessages()) != 1 {
		return errors.New("cannot verify storage mounts")
	}
	space, e := poolSpace(pool.TypedSpec(), volume.TypedSpec(), mount.TypedSpec(), mounts.Messages[0].Stats)
	if e != nil {
		return e
	}
	allocation, err := v.diskAllocation()
	if err != nil || allocation < 1 || allocation > 1<<20 {
		return errors.New("invalid disk allocation")
	}
	required := (uint64(allocation) + 1) * gib
	if mode != provision {
		required = gib
	}
	if space < required {
		return errors.New("cannot verify dedicated pool mount with requested disk space plus 1 GiB")
	}
	files, e := a.c.StoragePoolService().List(ctx, &machine.StoragePoolServiceListRequest{PoolId: d.Pool})
	if e != nil {
		return errors.New("cannot inspect retained files")
	}
	if e = checkVolumes(v, mode, files.Recv); e != nil || mode != provision {
		return e
	}
	list, e := a.c.ContentLibraryService().List(ctx, &machine.ContentLibraryServiceListRequest{LibraryId: d.Library})
	if e != nil {
		return errors.New("cannot inspect content library")
	}
	found := 0
	for {
		f, e := list.Recv()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			return errors.New("incomplete library inventory")
		}
		if slices.Contains(f.Names, d.Image) {
			if f.Sha256 != d.Digest {
				return errors.New("image digest mismatch")
			}
			found++
		}
	}
	if found != 1 {
		return errors.New("expected one pinned library image")
	}
	return nil
}

// Talos can reject concurrent ApplyConfiguration calls even for dry runs.
// Take the shared lock once per session. A write includes its own preview.
// A stale lock requires manual inspection after a crash.
func lock(ctx context.Context, mode sessionMode) (func(), error) {
	if mode != planConfig && mode != writeConfig {
		return nil, errors.New("unexpected configuration session")
	}
	if mode == writeConfig && os.Getenv("TALOSHV_EXCLUSIVE_WRITER") != "1" {
		return nil, errors.New("coordinate all host configuration writers, then set TALOSHV_EXCLUSIVE_WRITER=1 for this run")
	}
	dir, e := os.UserCacheDir()
	if e != nil {
		return nil, errors.New("no user cache directory")
	}
	dir = filepath.Join(dir, "terraform-provider-taloshv")
	if os.MkdirAll(dir, 0700) != nil {
		return nil, errors.New("cannot create provider cache directory")
	}
	path := filepath.Join(dir, "writer.lock")
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		e = os.Mkdir(path, 0700)
		if e == nil {
			return func() { _ = os.Remove(path) }, nil
		}
		if !os.IsExist(e) {
			return nil, errors.New("cannot acquire local writer lock")
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("configuration lock busy. Check for ongoing previews and writes before inspecting the cache lock: %w", ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func checkVolumes(v vm, mode admission, recv func() (*machine.StoragePoolServiceListResponse, error)) error {
	expected := v.volumes()
	for {
		f, e := recv()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil || f == nil {
			return errors.New("incomplete pool inventory")
		}
		if mode != provision && expected[f.Name] {
			delete(expected, f.Name)
			continue
		}
		if strings.HasPrefix(f.Name, v.Name+"__") {
			return errors.New("retained disk collision. Choose another name or inspect the pool")
		}
	}
	if mode != provision && len(expected) != 0 {
		return errors.New("all managed volumes must exist before start or resize")
	}
	return nil
}
