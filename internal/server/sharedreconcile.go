package server

import (
	"context"
	"errors"
	"log"
	"sort"
	"sync"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

const (
	sharedReconcileLimit  = 100000
	sharedReconcileUnits  = 64
	sharedReconcileVerify = time.Minute
	// Includes strict selected-context acquisition, which can exceed two
	// minutes in a real Saga with many saved review ranges. Unit count, network
	// deadlines and immediate shutdown cancellation stay independently bounded.
	sharedReconcilePassBudget = 10 * time.Minute
)

var errSharedReconcileYield = errors.New("selected reconciliation yielded between units")

// Only the outer selected-pass deadline interrupts a sweep. A publication's
// own deadline is an ordinary unit failure and must not prevent verification
// after the catalog has actually been traversed.
var errSharedReconcilePassBudget = errors.New("selected reconciliation pass budget exhausted")

type sharedUnitProgress struct {
	next                 time.Time
	sweep                uint64
	failures             uint8
	local, origin, ready bool
	failure              string
}

// This is disposable current-selection bookkeeping, never a body queue or a
// durable delivery receipt. Each retry still uses the conditional publisher.
type sharedReconcileState struct {
	frontier *nativeFrontier // worker-owned identities/checkpoints only; no callback handles
	mu       sync.Mutex
	status   sharedReconcileStatus
	key      fragmentcache.ContextKey
	units    map[string]sharedUnitProgress
	now      func() time.Time
	current  func() bool
	// Worker-owned, lifetime-free observer coordination. No producer/source handles.
	sameSelection     func() bool
	acceptObservation func(string) bool
	attempted         int
	sweep             uint64
	captured          bool
}

type sharedReconcileStatus struct {
	Context              fragmentcache.ContextKey `json:"context,omitempty"`
	Stage                string                   `json:"stage"`
	LocalReady           int                      `json:"local_ready"`
	OriginAccepted       int                      `json:"origin_accepted"`
	Missing              int                      `json:"missing"`
	ReadSourceVisibility string                   `json:"read_source_visibility"`
	LastError            string                   `json:"last_error,omitempty"`
	CredentialFailures   int                      `json:"credential_failures"`
	UploadFailures       int                      `json:"upload_failures"`
	PublicationConflicts int                      `json:"publication_conflicts"`
	BootstrapPending     bool                     `json:"bootstrap_pending,omitempty"`
	HostedBasePath       string                   `json:"hosted_base_path,omitempty"`
	MissingOwners        []string                 `json:"missing_owners,omitempty"`
	SkippedHandoffs      uint32                   `json:"skipped_foreground_handoffs"`
	Discovery            *nativeFrontierStatus    `json:"discovery,omitempty"`
}

type sharedReconcileContextKey struct{}

func sharedRetryDelay(failures uint8) time.Duration {
	delay := sharedWatchInterval
	for i := uint8(1); i < failures && delay < time.Minute; i++ {
		delay *= 2
	}
	if delay > time.Minute {
		return time.Minute
	}
	return delay
}

func (r *sharedReconcileState) begin(key fragmentcache.ContextKey) {
	if r.now == nil {
		r.now = time.Now
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.key != key {
		r.key = key
		r.frontier = nil
		r.status.Discovery = nil
		r.units = map[string]sharedUnitProgress{}
		r.sweep = 1
		r.status.HostedBasePath = ""
	}
	r.attempted = 0
	r.captured = true
	r.status.Context = key
	r.status.Stage = "preparing"
	r.status.ReadSourceVisibility = "unobserved"
	r.status.LastError = ""
	r.status.MissingOwners = nil
	r.status.BootstrapPending = false
	r.counts()
}

func (r *sharedReconcileState) hostedPath(base string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.HostedBasePath = base
}

// called only between units; a superseding selection cannot relabel or abort
// already-owned current bytes. The next observation owns the next pass.
func (r *sharedReconcileState) due(id string) (bool, error) {
	return r.dueUnit(id, false)
}

// Early HTML roots may have completed native bytes while awaiting independent
// delivery prerequisites. Retry their normal preparation after backoff without
// waiting for an entire catalog sweep. No bodies or separate retry work exist.
func (r *sharedReconcileState) dueDelivery(id string) (bool, error) {
	return r.dueUnit(id, true)
}

func (r *sharedReconcileState) dueUnit(id string, retryDelivery bool) (bool, error) {
	return r.dueScheduled(id, retryDelivery, false)
}
func (r *sharedReconcileState) dueQueued(id string) (bool, error) {
	return r.dueScheduled(id, false, true)
}
func (r *sharedReconcileState) eligibleQueued(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, exists := r.units[id]
	return !exists || !r.now().Before(u.next)
}
func (r *sharedReconcileState) dueScheduled(id string, retryDelivery, queued bool) (bool, error) {
	if r.current != nil && !r.current() {
		return false, errSharedReconcileYield
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	u, exists := r.units[id]
	if !exists && len(r.units) >= sharedReconcileLimit {
		return false, errSharedReconcileYield
	}
	sameSweep := !queued && exists && u.sweep == r.sweep
	if retryDelivery && u.local && u.origin && !u.ready && u.failure == sharedSafeError(ErrSurfaceNotCompleted) {
		sameSweep = false
	}
	if exists && (sameSweep || r.now().Before(u.next)) {
		return false, nil
	}
	if r.attempted >= sharedReconcileUnits {
		r.units[id] = u
		return false, errSharedReconcileYield
	}
	if !exists {
		r.status.Missing++
	}
	r.attempted++
	u.sweep = r.sweep
	r.units[id] = u
	return true, nil
}

func (r *sharedReconcileState) complete(id string, local, origin bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u := r.units[id]
	before := u
	u.local = local
	u.origin = origin
	u.ready = err == nil
	u.failure = sharedSafeError(err)
	if err == nil {
		u.failures = 0
		u.next = r.now().Add(sharedReconcileVerify)
	} else {
		if u.failures < 255 {
			u.failures++
		}
		u.next = r.now().Add(sharedRetryDelay(u.failures))
	}
	r.units[id] = u
	if before.local {
		r.status.LocalReady--
	}
	if before.origin {
		r.status.OriginAccepted--
	}
	if !before.ready {
		r.status.Missing--
	}
	if u.local {
		r.status.LocalReady++
	}
	if u.origin {
		r.status.OriginAccepted++
	}
	if !u.ready {
		r.status.Missing++
	}
}
func (r *sharedReconcileState) counts() {
	r.status.LocalReady, r.status.OriginAccepted, r.status.Missing = 0, 0, len(r.status.MissingOwners)
	r.status.CredentialFailures, r.status.UploadFailures, r.status.PublicationConflicts = 0, 0, 0
	if r.status.BootstrapPending {
		r.status.Missing++
	}
	for _, u := range r.units {
		switch u.failure {
		case "credential resolution unavailable":
			r.status.CredentialFailures++
		case "origin publication unavailable":
			r.status.UploadFailures++
		case "immutable publication conflict":
			r.status.PublicationConflicts++
		}
		if u.local {
			r.status.LocalReady++
		}
		if u.origin {
			r.status.OriginAccepted++
		}
		if !u.ready {
			r.status.Missing++
		}
	}
}
func (r *sharedReconcileState) finish(err error) {
	var discovery *nativeFrontierStatus
	if r.frontier != nil {
		state := r.frontier.status()
		discovery = &state
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !errors.Is(err, errSharedReconcileYield) && !errors.Is(err, errSharedReconcilePassBudget) {
		r.sweep++
	}
	r.counts()
	r.status.Discovery = discovery
	r.status.Stage = "entries-ready"
	if err != nil || r.status.Missing > 0 || discovery != nil && (!discovery.Enumerated || discovery.Queued+discovery.Failed+discovery.Waiting > 0) {
		r.status.Stage = "incomplete"
	}
	if err != nil && !r.captured {
		r.status.Stage = "error"
	}
	if err != nil && !errors.Is(err, errSharedReconcileYield) {
		// Fixed stage names prevent paths, signed URLs, SDK/provider messages and
		// user-controlled bodies from entering logs or runtime status.
		r.status.LastError = sharedSafeError(err)
	}
	log.Printf("change-saga: shared_reconcile context=%s stage=%s local_ready=%d origin_accepted=%d missing=%d read_source_visibility=unobserved error=%q", r.status.Context, r.status.Stage, r.status.LocalReady, r.status.OriginAccepted, r.status.Missing, r.status.LastError)
}
func (a *app) sharedStatus() *sharedReconcileStatus {
	if a.shared.UploadBucket == "" {
		return nil
	}
	r := &a.sharedReconcile
	r.mu.Lock()
	status := r.status
	status.MissingOwners = append([]string(nil), status.MissingOwners...)
	r.mu.Unlock()
	if status.Stage == "" {
		status.Stage = "preparing"
		status.ReadSourceVisibility = "unobserved"
	}
	if a.fragmentPersistence != nil {
		status.SkippedHandoffs = a.fragmentPersistence.skipped.Load()
	}
	return &status
}
func reconcileFrom(ctx context.Context) *sharedReconcileState {
	r, _ := ctx.Value(sharedReconcileContextKey{}).(*sharedReconcileState)
	return r
}

func (r *sharedReconcileState) missingOwner(family string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.status.MissingOwners) < 16 {
		r.status.MissingOwners = append(r.status.MissingOwners, family)
	}
}

func sharedSafeError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, fragmentcache.ErrSharedPublishConflict):
		return "immutable publication conflict"
	case errors.Is(err, fragmentcache.ErrSharedUploadCredentials):
		return "credential resolution unavailable"
	case errors.Is(err, fragmentcache.ErrSharedUploadConfig), errors.Is(err, fragmentcache.ErrSharedUploadRegion):
		return "upload configuration unavailable"
	case errors.Is(err, fragmentcache.ErrSharedPublishRemote):
		return "origin publication unavailable"
	case errors.Is(err, context.DeadlineExceeded):
		return "selected preparation budget exhausted"
	case errors.Is(err, ErrSurfaceNotCompleted):
		return "selected units awaiting retry"
	default:
		return "selected preparation or publication incomplete"
	}
}
func (r *sharedReconcileState) incomplete() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, unit := range r.units {
		if !unit.ready {
			return true
		}
	}
	return len(r.status.MissingOwners) != 0 || r.status.BootstrapPending
}

func (r *sharedReconcileState) bootstrap(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.BootstrapPending = err != nil
}

func (r *sharedReconcileState) start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.captured = false
	r.status.Stage = "preparing"
	r.status.LastError = ""
}
func (r *sharedReconcileState) observationFailed() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.Stage = "error"
	r.status.LastError = "selected context observation unavailable"
	log.Printf("change-saga: shared_reconcile stage=error error=%q", r.status.LastError)
}

// Checked before an owner or selection is acquired, as well as at ready-unit
// handoff. Supersession and pass bounds must not start expensive next inputs.
func (r *sharedReconcileState) boundary() error {
	if r.current != nil && !r.current() {
		return errSharedReconcileYield
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.attempted >= sharedReconcileUnits {
		return errSharedReconcileYield
	}
	return nil
}

func (r *sharedReconcileState) captureFailed(id string, err error) {
	if due, dueErr := r.due(id); due && dueErr == nil {
		r.complete(id, false, false, err)
	}
}

// diagnosticLedger copies bounded disposable state without exposing it publicly.
func (r *sharedReconcileState) diagnosticLedger() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	units := map[string]any{}
	for id, u := range r.units {
		if len(units) >= 2048 {
			break
		}
		units[id] = map[string]any{"local": u.local, "origin": u.origin, "ready": u.ready, "reason": u.failure, "failures": u.failures, "next": u.next, "sweep": u.sweep}
	}
	return map[string]any{"context": r.key, "status": r.status, "attempted": r.attempted, "sweep": r.sweep, "units": units, "total_units": len(r.units)}
}

// attemptCount is observation only; the existing global pass bound still owns
// admission. Navigation gets a small share without starving ordinary work.
func (r *sharedReconcileState) attemptCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.attempted
}

// Verification happens only after finite unfinished work has had its turn.
// Saved local completion never grants perpetual authority over remote objects.
func (r *sharedReconcileState) verificationIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for id, u := range r.units {
		if u.ready && !r.now().Before(u.next) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
