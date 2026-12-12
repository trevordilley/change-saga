package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/twentyideas/changesaga/internal/artifactcache"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

type SyncOptions struct {
	SagaRoot, Repository, Commit, RepositoryID, Output string
	Duration                                           time.Duration
	MaxPasses                                          int
}
type SyncReport struct {
	Version        int                    `json:"version"`
	SagaCommit     string                 `json:"saga_commit"`
	SourceCommit   string                 `json:"source_commit"`
	RepositoryID   string                 `json:"repository_id"`
	Started        time.Time              `json:"started"`
	ElapsedSeconds float64                `json:"elapsed_seconds"`
	Passes         int                    `json:"passes"`
	Complete       bool                   `json:"complete"`
	State          string                 `json:"state"`
	Progress       *sharedReconcileStatus `json:"progress,omitempty"`
	Units          map[string]any         `json:"units,omitempty"`
	Diagnostics    json.RawMessage        `json:"diagnostics,omitempty"`
	Error          string                 `json:"error,omitempty"`
}

// Sync runs the existing progressive preparer to a finite budget. Its directory
// destination receives the exact normal publication records, in normal order.
// It never opens a live app server, watches a branch, or discovers AWS credentials.
func Sync(ctx context.Context, o SyncOptions, out io.Writer) (report SyncReport, resultErr error) {
	report = SyncReport{Version: 1, Started: time.Now().UTC(), RepositoryID: o.RepositoryID, State: "partial"}
	if o.Duration <= 0 || o.MaxPasses < 0 || o.RepositoryID == "" || o.Output == "" {
		return report, fmt.Errorf("sync requires positive duration, output and explicit portable repository ID")
	}
	sagaRoot, e := filepath.Abs(o.SagaRoot)
	if e != nil {
		return report, e
	}
	repo := o.Repository
	if repo == "" {
		repo = filepath.Dir(sagaRoot)
	}
	// Both trees are one exact commit, even if the checkout changes mid-job.
	commit, e := selectedCommit(ctx, repo, o.Commit, "sync commit")
	if e != nil {
		return report, e
	}
	report.SagaCommit = commit
	report.SourceCommit = commit
	output, e := filepath.Abs(o.Output)
	if e != nil {
		return report, e
	}
	if rel, err := filepath.Rel(sagaRoot, output); err != nil || rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return report, fmt.Errorf("sync artifact must be outside the authored Saga")
	}
	artifacts, e := artifactcache.Open(o.Output)
	if e != nil {
		return report, e
	}
	physicalSaga, e := filepath.EvalSymlinks(sagaRoot)
	if e != nil {
		return report, e
	}
	physicalOutput, e := filepath.EvalSymlinks(artifacts.Root())
	if e != nil {
		return report, e
	}
	if rel, err := filepath.Rel(physicalSaga, physicalOutput); err == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return report, fmt.Errorf("sync artifact resolves inside the authored Saga")
	}
	cache, e := fragmentcache.Default(fragmentcache.CacheOwner{SagaRoot: sagaRoot})
	if e != nil {
		return report, e
	}
	for key, data := range artifacts.Frontiers() {
		if e = cache.WritePreparationCheckpoint(ctx, key, data); e != nil {
			return report, e
		}
	}
	shared := fragmentcache.SharedOptions{UploadBucket: "local-artifact", UploadRegion: "us-east-1"}
	reader, e := fragmentcache.NewSharedReader(fragmentcache.SharedOptions{ReadBase: "https://artifact.invalid", ReadTimeout: 30 * time.Second}, artifacts)
	if e != nil {
		return report, e
	}
	a := &app{root: sagaRoot, sourceDir: repo, rng: gitdiff.Range{Head: commit}, shared: shared}
	a.narratives.shared = reader
	a.sharedWatch = &sharedWatchHooks{
		publish: func(ctx context.Context, s fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
			u, e := fragmentcache.NewSharedPublishUnit(s, d, b)
			if e != nil {
				return e
			}
			return u.Publish(ctx, shared, artifacts)
		},
		publishDiscovery: func(ctx context.Context, u *fragmentcache.SharedDiscoveryUnit) error {
			return u.Publish(ctx, shared, artifacts)
		},
		hosted: func(ctx context.Context, v CapturedViewContext, n *selectedNativeCatalog, p SurfacePreparer) (*sharedHostedRuntime, error) {
			return newSharedHostedRuntime(ctx, v, n, p, shared, artifacts)
		},
	}
	namespace := fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: o.RepositoryID}
	selection := SnapshotSelection{SagaRoot: sagaRoot, SagaRevision: commit, Repository: namespace, SourceRepository: repo, SourceNamespace: namespace, SourceRevision: commit}
	run, cancel := context.WithTimeout(ctx, o.Duration)
	defer cancel()
	run, closePolicy := gitexec.BeginCommittedPolicyScope(run)
	defer closePolicy()
	run, endSession := fragmentcache.BeginPublicationSession(run)
	defer endSession()
	trace := prepdiag.New(filepath.Join(artifacts.Root(), "trace"))
	run = prepdiag.With(run, trace)
	state := &a.sharedReconcile
	progressOutput := &syncProgressOutput{out: out, path: filepath.Join(artifacts.Root(), "progress.json")}
	out = progressOutput
	var pass atomic.Int64
	started := report.Started
	emitProgress := func(phase string) {
		progressOutput.emit(struct {
			Version  int                    `json:"version"`
			At       time.Time              `json:"at"`
			Commit   string                 `json:"commit"`
			Elapsed  float64                `json:"elapsed_seconds"`
			Pass     int64                  `json:"pass"`
			State    string                 `json:"state"`
			Progress *sharedReconcileStatus `json:"progress"`
			Activity prepdiag.Progress      `json:"activity"`
		}{1, time.Now().UTC(), commit, time.Since(started).Seconds(), pass.Load(), phase, a.sharedStatus(), trace.Progress()})
	}
	emitProgress("running")
	stopHeartbeat := startSyncHeartbeat(run, 15*time.Second, func() { emitProgress("running") })
	finishReport := func() {
		report.ElapsedSeconds = time.Since(report.Started).Seconds()
		report.Progress = a.sharedStatus()
		ledger := state.diagnosticLedger()
		report.Units, _ = ledger["units"].(map[string]any)
		trace.SetLedger(ledger)
		trace.Write("sync")
		report.Diagnostics, _ = os.ReadFile(filepath.Join(artifacts.Root(), "trace.sync.json"))
	}
	// Snapshot the active diagnostic before source-tree cleanup can take time.
	interrupted := context.AfterFunc(run, func() { trace.Write("interrupted") })
	defer interrupted()
	defer func() {
		stopHeartbeat()
		finishReport()
		frontiers := map[fragmentcache.ContextKey]json.RawMessage{}
		if state.key != "" {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if b, hit, e := cache.ReadPreparationCheckpoint(cleanup, state.key); e == nil && hit {
				frontiers[state.key] = b
			}
		}
		if resultErr != nil {
			report.State = "failed"
			report.Error = resultErr.Error()
		}
		if e := artifacts.Save(report, frontiers); e != nil {
			resultErr = errors.Join(resultErr, e)
		}
		if resultErr != nil {
			report.State = "failed"
		}
		emitProgress(report.State)
	}()
	for run.Err() == nil && !report.Complete && (o.MaxPasses == 0 || report.Passes < o.MaxPasses) {
		pass.Store(int64(report.Passes + 1))
		state.start()
		passCtx := context.WithValue(run, sharedReconcileContextKey{}, state)
		before := report.Passes
		e = a.withSharedPreparation(passCtx, selection, func(session *sharedPreparationSession) error {
			for run.Err() == nil && (o.MaxPasses == 0 || report.Passes < o.MaxPasses) {
				pass.Store(int64(report.Passes + 1))
				state.start()
				e = session.prepare()
				state.finish(e)
				report.Passes++
				status := a.sharedStatus()
				fmt.Fprintf(out, "pass=%d accepted=%d pending=%d state=%s\n", report.Passes, status.OriginAccepted, status.Missing, status.Stage)
				emitProgress("running")
				if status.Stage == "entries-ready" && status.Discovery != nil && status.Discovery.Enumerated && status.Discovery.Queued+status.Discovery.Waiting+status.Discovery.Failed == 0 {
					report.Complete = true
					report.State = "complete"
					return nil
				}
				if run.Err() != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					return nil
				}
				if e != nil && !errors.Is(e, errSharedReconcileYield) && !errors.Is(e, ErrSurfaceNotCompleted) {
					return e
				}
				// Honor existing per-unit backoff without a busy retry loop. Full 64-unit
				// yields can advance immediately; ordinary no-progress retries wait.
				if state.attemptCount() < sharedReconcileUnits {
					timer := time.NewTimer(sharedWatchInterval)
					select {
					case <-run.Done():
						timer.Stop()
					case <-timer.C:
					}
				}
				if session.failedCapture.Load() {
					return nil
				}
			}
			return nil
		})
		if report.Passes == before {
			state.finish(e)
		}
		if e != nil && run.Err() == nil {
			return report, e
		}
	}

	if ctx.Err() != nil {
		return report, ctx.Err()
	}
	return report, nil
}
