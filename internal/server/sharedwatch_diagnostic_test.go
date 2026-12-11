package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestSharedWatchDiagnosticRunsExactlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pass")
	t.Setenv("CHANGE_SAGA_PREP_DIAGNOSTIC", path)
	var calls atomic.Int32
	a := &app{shared: fragmentcache.SharedOptions{UploadBucket: "test"}, sharedWatch: &sharedWatchHooks{
		observe: func(context.Context) (sharedWatchSelection, error) {
			return sharedWatchSelection{Identity: "test"}, nil
		},
		prepare: func(context.Context, SnapshotSelection) error { calls.Add(1); return errSharedReconcileYield },
	}}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	a.watchSharedCommits(ctx)
	if ctx.Err() != nil || calls.Load() != 1 {
		t.Fatalf("watcher did not stop after one pass: calls=%d error=%v", calls.Load(), ctx.Err())
	}
	b, err := os.ReadFile(path + ".complete.json")
	if err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err = json.Unmarshal(b, &report); err != nil {
		t.Fatal(err)
	}
	if report["phase"] != "complete" || report["ledger"] == nil {
		t.Fatal("missing completion ledger")
	}
}
