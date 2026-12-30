package provider

import (
	"errors"
	"path"
	"strings"

	machine "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/storage"
)

var errMount = errors.New("cannot verify a unique writable mount for the pool backing volume")

func remoteDir(p string) bool {
	return path.IsAbs(p) && p != "/" && path.Clean(p) == p && !strings.Contains(p, "\\")
}

// Talos paths are POSIX paths even when Terraform runs on Windows.
// A pool can be a subdirectory of its volume. An ancestor's capacity is
// never a substitute for a missing mount.
func poolSpace(pool *storage.StoragePoolStatusSpec, volume *block.VolumeStatusSpec, mount *block.MountStatusSpec, stats []*machine.MountStat) (uint64, error) {
	target := mount.Target
	spec := volume.MountSpec
	if pool.VolumeID == "" || mount.Spec.VolumeID != pool.VolumeID || volume.Phase != block.VolumePhaseReady ||
		mount.Detached || mount.ReadOnly || mount.Spec.ReadOnly || mount.Spec.Detached ||
		!remoteDir(target) || !remoteDir(pool.TargetPath) || !under(pool.TargetPath, target) ||
		spec.ParentID != mount.Spec.ParentMountID || !remoteDir(spec.ParentID) ||
		!under(target, spec.ParentID) || target != spec.ParentID+"/"+spec.TargetPath {
		return 0, errMount
	}
	// A Talos directory volume is a bind mount without a block source.
	if volume.Type != block.VolumeTypeDirectory && (mount.Source == "" || volume.MountLocation != mount.Source) {
		return 0, errMount
	}
	var backing *machine.MountStat
	for _, stat := range stats {
		if stat == nil {
			return 0, errMount
		}
		dir := path.Clean(stat.MountedOn)
		if !under(pool.TargetPath, dir) || !under(dir, target) {
			continue
		}
		if stat.MountedOn != dir || dir != target || backing != nil || stat.Filesystem == "" || (mount.Source != "" && stat.Filesystem != mount.Source) {
			return 0, errMount
		}
		backing = stat
	}
	if backing == nil {
		return 0, errMount
	}
	return backing.Available, nil
}

func under(child, dir string) bool {
	return child == dir || strings.HasPrefix(child, dir+"/")
}
