package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Return a transport error only after the simulated API accepted the operation.
type interruptedBackend struct {
	*simulation
	lostStop  bool
	lostStart bool
}

func (b *interruptedBackend) stop(ctx context.Context, name string) error {
	if err := b.simulation.stop(ctx, name); err != nil {
		return err
	}
	if b.lostStop {
		return context.DeadlineExceeded
	}
	return nil
}

func (b *interruptedBackend) start(ctx context.Context, name string) error {
	if err := b.simulation.start(ctx, name); err != nil {
		return err
	}
	if b.lostStart {
		return context.Canceled
	}
	return nil
}

func TestInterruptedPowerRecovery(t *testing.T) {
	ctx := t.Context()
	b := &interruptedBackend{simulation: sim(t), lostStop: true}
	v := sample(t)
	if err := change(ctx, b, &v, false, false); err != nil {
		t.Fatal(err)
	}
	stopped := v
	stopped.Desired = "stopped"
	if err := transition(ctx, b, &stopped, &v, false, false); !errors.Is(err, context.DeadlineExceeded) || b.writes != 1 {
		t.Fatal("stop acknowledgement loss must halt before persistence", err)
	}
	if err := refresh(ctx, b, &v, false); err != nil || v.Desired != "running" || v.Power.ValueString() != "stopped" {
		t.Fatal("missing runtime override", err)
	}
	b.lostStop = false
	if err := transition(ctx, b, &stopped, &v, false, false); err != nil || b.stops != 1 || b.writes != 2 {
		t.Fatal("retry did not preserve stopped guest", err)
	}
	b.lostStart = true
	if err := transition(ctx, b, &v, &stopped, false, false); !errors.Is(err, context.Canceled) || b.writes != 3 {
		t.Fatal("start acknowledgement loss", err)
	}
	if err := refresh(ctx, b, &stopped, false); err != nil || stopped.Desired != "running" || stopped.Power.ValueString() != "running" || b.writes != 3 {
		t.Fatal("refresh should observe committed start without replay", err)
	}
}

func TestInterruptedResizeAndRetirement(t *testing.T) {
	ctx := t.Context()
	f, v := sim(t), sample(t)
	if err := change(ctx, f, &v, false, false); err != nil {
		t.Fatal(err)
	}
	old := v
	v.Desired = "stopped"
	if err := transition(ctx, f, &v, &old, false, false); err != nil {
		t.Fatal(err)
	}
	resizedVM := v
	resizedVM.Memory += 128
	f.lostResponse = true
	if err := transition(ctx, f, &resizedVM, &v, false, false); err == nil || f.writes != 3 {
		t.Fatal("resize response loss ignored")
	}
	if err := refresh(ctx, f, &v, false); !errors.Is(err, errOwnership) {
		t.Fatal("silent adoption of hardware drift", err)
	}
	recovered := vm{ID: v.ID, Node: v.Node, Name: v.Name, Hostname: v.Hostname}
	if err := refresh(ctx, f, &recovered, true); err != nil || recovered.Memory != resizedVM.Memory || recovered.Power != types.StringValue("stopped") {
		t.Fatal("isolated recovery by original generation failed", err)
	}
	if err := change(ctx, f, &recovered, true, false); err == nil || f.writes != 4 || f.s.current != nil {
		t.Fatal("retirement acknowledgement loss ignored")
	}
	if err := refresh(ctx, f, &recovered, false); !errors.Is(err, errOwnership) {
		t.Fatal("missing guest not reported", err)
	}
	if err := change(ctx, f, &recovered, true, false); err == nil || f.writes != 4 {
		t.Fatal("replayed retirement")
	}
}
