package server

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestSharedReconcilePendingEarlyDeliveryAcrossBoundedPass(t *testing.T) {
	now := time.Unix(1000, 0)
	r := &sharedReconcileState{now: func() time.Time { return now }}
	r.begin("selected")
	if due, err := r.due("early-parent"); !due || err != nil {
		t.Fatal(due, err)
	}
	r.complete("early-parent", true, true, ErrSurfaceNotCompleted)
	for i := 1; i < sharedReconcileUnits; i++ {
		id := fmt.Sprintf("other-%d", i)
		if due, err := r.due(id); !due || err != nil {
			t.Fatal(due, err)
		}
		r.complete(id, true, true, nil)
	}
	r.finish(errSharedReconcileYield)
	r.begin("selected")
	if due, _ := r.dueDelivery("early-parent"); due {
		t.Fatal("delivery retry bypassed existing backoff")
	}
	now = now.Add(time.Minute)
	if due, _ := r.due("early-parent"); due {
		t.Fatal("ordinary traversal unexpectedly repeated an attempted sweep unit")
	}
	if due, err := r.dueDelivery("early-parent"); !due || err != nil {
		t.Fatal("completed native parent remained gated by the full catalog sweep", due, err)
	}
	r.complete("early-parent", true, true, nil)
	if due, _ := r.dueDelivery("early-parent"); due {
		t.Fatal("already ready parent repeated within the sweep")
	}
	if due, err := r.due("unstarted"); !due || err != nil {
		t.Fatal("delivery recovery starved unstarted units", due, err)
	}
}

func TestSharedReconcileDeliveryRetryKeepsAdmissionAndBudget(t *testing.T) {
	for _, state := range []struct {
		local, origin bool
		err           error
	}{
		{false, false, ErrSurfaceNotCompleted},
		{true, false, ErrSurfaceNotCompleted},
		{true, true, errors.New("invalid native inputs")},
		{true, true, nil},
	} {
		now := time.Unix(1000, 0)
		r := &sharedReconcileState{now: func() time.Time { return now }}
		r.begin("selected")
		_, _ = r.due("parent")
		r.complete("parent", state.local, state.origin, state.err)
		r.finish(errSharedReconcileYield)
		r.begin("selected")
		now = now.Add(time.Hour)
		if due, err := r.dueDelivery("parent"); due || err != nil {
			t.Fatal("delivery shortcut admitted unowned, failed or already-ready native bytes", state, due, err)
		}
	}
	now := time.Unix(1000, 0)
	r := &sharedReconcileState{now: func() time.Time { return now }}
	r.begin("selected")
	_, _ = r.due("parent")
	r.complete("parent", true, true, ErrSurfaceNotCompleted)
	now = now.Add(time.Hour)
	r.attempted = sharedReconcileUnits
	if _, err := r.dueDelivery("parent"); !errors.Is(err, errSharedReconcileYield) {
		t.Fatal("delivery recovery exceeded the existing unit budget", err)
	}
	r.current = func() bool { return false }
	if _, err := r.dueDelivery("parent"); !errors.Is(err, errSharedReconcileYield) {
		t.Fatal("superseded delivery retry admitted work", err)
	}
}
