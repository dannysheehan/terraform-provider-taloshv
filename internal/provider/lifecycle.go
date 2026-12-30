package provider

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"slices"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/textdiff"
)

type admission uint8

const (
	provision admission = iota
	existingVolume
	persistRunning
)

type backend interface {
	snapshot(context.Context, vm) (snapshot, error)
	preflight(context.Context, vm, []config.Document, admission) error
	start(context.Context, string) error
	apply(context.Context, []byte, string) error
	stop(context.Context, string) error
}

func refresh(ctx context.Context, b backend, v *vm, importing bool) error {
	s, e := b.snapshot(ctx, *v)
	if e != nil {
		return e
	}
	if importing {
		if e = v.recover(s.current, s.hostID); e != nil {
			return e
		}
	}
	if s.current != nil {
		v.Desired = s.current.PowerState().String()
	}
	if !v.matches(s.current, s.hostID) {
		return errOwnership
	}
	if s.power == "" {
		return errors.New("definition present but runtime status unavailable. Retry refresh")
	}
	v.HostFingerprint = hostFingerprint(s.hostID)
	v.IP = guestIPv4(s.power, s.addresses)
	v.Power = types.StringValue(s.power)
	v.Stage = types.StringValue(s.stage)
	return nil
}

func next(ctx context.Context, b backend, s snapshot, v vm, remove bool, old *vm) ([]byte, error) {
	docs := slices.Clone(s.docs)
	if old != nil {
		if !old.matches(s.current, s.hostID) || s.stage != "ready" || (s.power != "running" && s.power != "stopped") {
			return nil, errOwnership
		}
		m, e := v.document(s.hostID)
		if e != nil {
			return nil, e
		}
		found := false
		for i, d := range docs {
			if d == s.current {
				docs[i] = m
				found = true
			}
		}
		if !found {
			return nil, errOwnership
		}
		if resized(*old, v) && s.power != "stopped" {
			return nil, errors.New("resize requires a stopped guest")
		}
		if resized(*old, v) || v.Desired == "running" {
			mode := existingVolume
			if v.Desired == "running" && s.power == "running" {
				mode = persistRunning
			}
			if e = b.preflight(ctx, v, docs, mode); e != nil {
				return nil, e
			}
		}
	} else if remove {
		if !v.matches(s.current, s.hostID) {
			return nil, errOwnership
		}
		docs = slices.DeleteFunc(docs, func(d config.Document) bool { return d == s.current })
		if len(docs) != len(s.docs)-1 {
			return nil, errOwnership
		}
	} else {
		if v.Desired != "running" {
			return nil, errors.New("first create the guest running to provision its disk")
		}
		if s.current != nil || s.power != "" {
			return nil, errors.New("VM name already in use. No implicit adoption")
		}
		m, e := v.document(s.hostID)
		if e != nil {
			return nil, e
		}
		docs = append(docs, m)
		if e = b.preflight(ctx, v, docs, provision); e != nil {
			return nil, e
		}
	}
	data, e := encode(docs)
	if e != nil {
		return nil, e
	}
	// Reject any round-trip changes before sending a full host configuration.
	parsed, e := configloader.NewFromBytes(data)
	if e != nil {
		return nil, errors.New("cannot reload proposed machine documents")
	}
	canonical, e := encode(parsed.Documents())
	if e != nil || !bytes.Equal(canonical, data) {
		return nil, errors.New("machine configuration failed round-trip verification")
	}
	return data, nil
}

func preview(ctx context.Context, b backend, s snapshot, data []byte) error {
	diff, e := textdiff.Diff(string(s.raw), string(data))
	if e != nil || diff == "" {
		return errors.New("unexpected empty or invalid configuration diff")
	}
	return b.apply(ctx, data, diff)
}

func same(a, z snapshot) bool {
	return a.revision == z.revision && a.hostID == z.hostID && bytes.Equal(a.raw, z.raw)
}

func wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return errors.New("timed out waiting for Talos. Inspect inventory before retrying")
	case <-time.After(2 * time.Second):
		return nil
	}
}

func change(ctx context.Context, b backend, v *vm, remove, planOnly bool) error {
	return transition(ctx, b, v, nil, remove, planOnly)
}

func transition(ctx context.Context, b backend, v *vm, old *vm, remove, planOnly bool) error {
	if old != nil && !powerEdit(*old, *v) {
		return errors.New("only power changes and separate offline CPU or memory changes are supported")
	}
	s, e := b.snapshot(ctx, *v)
	if e != nil {
		return e
	}
	if old == nil && !remove {
		if s.hostID == "" {
			return errOwnership
		}
		observed := hostFingerprint(s.hostID)
		if planOnly && (v.HostFingerprint.IsUnknown() || v.HostFingerprint.IsNull()) {
			v.HostFingerprint = observed
		}
		if !observed.Equal(v.HostFingerprint) {
			return errors.New("create plan lacks a matching host identity. Verify the target and replan")
		}
	}
	data, e := next(ctx, b, s, *v, remove, old)
	if e != nil {
		return e
	}
	if e = preview(ctx, b, s, data); e != nil || planOnly {
		return e
	}
	cur, e := b.snapshot(ctx, *v)
	if e != nil {
		return e
	}
	if !same(s, cur) {
		return errors.New("host changed during preview. Replan")
	}
	if old != nil && resized(*old, *v) && cur.power != "stopped" {
		return errors.New("power changed before resize")
	}
	if remove || v.Desired == "stopped" {
		if cur.stage != "ready" || (cur.power != "running" && cur.power != "stopped") {
			return errors.New("guest is not ready for graceful retirement")
		}
		if cur.power == "running" {
			if e = b.stop(ctx, v.Name); e != nil {
				return e
			}
			for {
				cur, e = b.snapshot(ctx, *v)
				if e != nil {
					return e
				}
				if !same(s, cur) {
					return errors.New("configuration changed during stop. Definition retained")
				}
				if cur.power == "stopped" && cur.stage == "ready" {
					break
				}
				if e = wait(ctx); e != nil {
					return e
				}
			}
		}
	} else if old != nil {
		if cur.power != s.power || cur.stage != "ready" {
			return errors.New("power changed during preview")
		}
	} else if cur.power != "" {
		return errors.New("runtime status appeared during preview")
	}
	if e = b.apply(ctx, data, ""); e != nil {
		return e
	}
	started := false
	var addressDeadline time.Time
	for {
		cur, e = b.snapshot(ctx, *v)
		if e != nil {
			return e
		}
		if cur.hostID != s.hostID {
			return errOwnership
		}
		if bytes.Equal(cur.raw, data) {
			if remove && cur.current == nil && cur.power == "" {
				return nil
			}
			// A graceful stop override can outlive the deleted guest until host reboot.
			// Clear it only after the new owned definition is active and ready.
			if !remove && cur.override == "stopped" && v.Desired == "running" && cur.power == "stopped" && cur.stage == "ready" && !started && v.matches(cur.current, cur.hostID) {
				if e = b.start(ctx, v.Name); e != nil {
					return e
				}
				started = true
				continue
			}
			if !remove && v.matches(cur.current, cur.hostID) && cur.power == v.Desired && cur.stage == "ready" {
				v.IP = guestIPv4(cur.power, cur.addresses)
				if cur.power == "running" && v.IP.IsNull() && slices.Contains(v.Init.Packages, "qemu-guest-agent") {
					if addressDeadline.IsZero() {
						addressDeadline = time.Now().Add(90 * time.Second)
					}
					deadline, _ := ctx.Deadline()
					if time.Now().Before(addressDeadline) && (deadline.IsZero() || time.Until(deadline) > 10*time.Second) {
						if e = wait(ctx); e != nil {
							return e
						}
						continue
					}
				}
				v.Power = types.StringValue(cur.power)
				v.Stage = types.StringValue(cur.stage)
				return nil
			}
		} else if !bytes.Equal(cur.raw, s.raw) {
			return errors.New("unexpected post-apply configuration. Inspect the node before further changes")
		}
		if e = wait(ctx); e != nil {
			return e
		}
	}
}

func powerEdit(old, next vm) bool {
	if resized(old, next) {
		if old.Desired != "stopped" || next.Desired != "stopped" || old.Power.ValueString() != "stopped" {
			return false
		}
		next.CPUs, next.Memory = old.CPUs, old.Memory
	}
	next.Power, next.Stage = old.Power, old.Stage
	next.Desired = old.Desired
	next.IP = old.IP
	return reflect.DeepEqual(old, next)
}
