package provider

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	machine "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestPreviewLock(t *testing.T) {
	cache := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(key, cache)
	}
	t.Setenv("TALOSHV_EXCLUSIVE_WRITER", "")
	release, err := lock(t.Context(), planConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TALOSHV_EXCLUSIVE_WRITER", "1")
	for _, mode := range []sessionMode{planConfig, writeConfig} {
		ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
		unlock, err := lock(ctx, mode)
		cancel()
		if err == nil {
			unlock()
			t.Fatal("overlapping configuration sessions")
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	}
	release()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := lock(ctx, planConfig); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled preview acquired lock")
	}
	ctx2, cancel2 := context.WithTimeout(t.Context(), time.Second)
	defer cancel2()
	unlock, err := lock(ctx2, writeConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
}

func TestConfigurationDiagnostics(t *testing.T) {
	err := checkConfigurationReply(nil, status.Error(codes.FailedPrecondition, "private response"), "private diff")
	if err == nil || !strings.Contains(err.Error(), "FailedPrecondition") || strings.Contains(err.Error(), "private") {
		t.Fatalf("unexpected RPC diagnostic %v", err)
	}
	for _, r := range []*machine.ApplyConfigurationResponse{nil, {}, {Messages: []*machine.ApplyConfiguration{nil}}, {Messages: []*machine.ApplyConfiguration{{}, {}}}} {
		if err := checkConfigurationReply(r, nil, ""); err == nil || !strings.Contains(err.Error(), "expected one") {
			t.Fatalf("bad reply accepted: %v", err)
		}
	}
	ok := &machine.ApplyConfigurationResponse{Messages: []*machine.ApplyConfiguration{{Mode: machine.ApplyConfigurationRequest_NO_REBOOT, ModeDetails: "Config diff:\n\nexpected"}}}
	if err := checkConfigurationReply(ok, nil, "expected"); err != nil {
		t.Fatal(err)
	}
	if err := checkConfigurationReply(ok, nil, "other"); err == nil {
		t.Fatal("ignored diff mismatch")
	}
}

type budgetSimulation struct{ *simulation }

func (b budgetSimulation) preflight(_ context.Context, v vm, docs []config.Document, _ admission) error {
	_, err := commitments(v, docs)
	return err
}

func TestBatchRechecksCapacity(t *testing.T) {
	for _, key := range []string{"TALOSHV_MAX_CPUS", "TALOSHV_MAX_MEMORY_MIB", "TALOSHV_MAX_POOL_GIB"} {
		t.Run(key, func(t *testing.T) {
			// The simulator starts with one 1-CPU, 768 MiB, 8 GiB guest.
			t.Setenv("TALOSHV_MAX_CPUS", "3")
			t.Setenv("TALOSHV_MAX_MEMORY_MIB", "2304")
			t.Setenv("TALOSHV_MAX_POOL_GIB", "24")
			t.Setenv(key, map[string]string{"TALOSHV_MAX_CPUS": "2", "TALOSHV_MAX_MEMORY_MIB": "1536", "TALOSHV_MAX_POOL_GIB": "16"}[key])
			b := budgetSimulation{sim(t)}
			first, second := sample(t), sample(t)
			second.Name = "second"
			second.ID = types.StringValue(second.prefix() + strings.Repeat("3", 32))
			for _, v := range []*vm{&first, &second} {
				if err := change(t.Context(), b, v, false, true); err != nil {
					t.Fatal(err)
				}
			}
			if err := change(t.Context(), b, &first, false, false); err != nil {
				t.Fatal(err)
			}
			// Select the absent second guest while retaining the first in the live documents.
			b.s.current = nil
			b.s.power, b.s.stage = "", ""
			before := string(b.s.raw)
			err := change(t.Context(), b, &second, false, false)
			if err == nil || !strings.Contains(err.Error(), "budget exceeded") || b.writes != 1 || string(b.s.raw) != before {
				t.Fatalf("second guest should fail without a write: %v", err)
			}
		})
	}
}
