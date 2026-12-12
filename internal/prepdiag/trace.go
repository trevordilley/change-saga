// Package prepdiag records one opt-in preparation pass. It never changes admission
// or cache decisions. Reports are local operator artifacts, not public status.
package prepdiag

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"
)

type contextKey struct{}
type frame struct {
	trace  *Trace
	parent *frame
	Stage  string `json:"stage"`
	ID     string `json:"id,omitempty"`
	start  time.Time
	child  time.Duration
}
type metric struct {
	Calls       int64 `json:"calls"`
	InclusiveNS int64 `json:"inclusive_ns"`
	ExclusiveNS int64 `json:"exclusive_ns"`
}
type unit struct {
	Attempts int    `json:"attempts"`
	Local    bool   `json:"local"`
	Origin   bool   `json:"origin"`
	Ready    bool   `json:"ready"`
	Reason   string `json:"reason,omitempty"`
}
type block struct {
	Parent      string `json:"parent"`
	Key         string `json:"key"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Reason      string `json:"reason"`
}
type Trace struct {
	ledger  map[string]any
	mu      sync.Mutex
	path    string
	started time.Time
	metrics map[string]metric
	counts  map[string]int64
	active  map[*frame]bool
	units   map[string]unit
	blocks  []block
	dropped int
}

func Enabled() bool { return os.Getenv("CHANGE_SAGA_PREP_DIAGNOSTIC") != "" }
func NewFromEnv() *Trace {
	if !Enabled() {
		return nil
	}
	return New(os.Getenv("CHANGE_SAGA_PREP_DIAGNOSTIC"))
}

// New owns diagnostics for a finite sync without changing process environment.
func New(path string) *Trace {
	return &Trace{path: path, started: time.Now(), metrics: map[string]metric{}, counts: map[string]int64{}, active: map[*frame]bool{}, units: map[string]unit{}}
}
func With(ctx context.Context, t *Trace) context.Context {
	if t == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, &frame{trace: t})
}
func from(ctx context.Context) *frame { f, _ := ctx.Value(contextKey{}).(*frame); return f }
func Span(ctx context.Context, stage, id string) (context.Context, func()) {
	p := from(ctx)
	if p == nil {
		return ctx, func() {}
	}
	f := &frame{trace: p.trace, parent: p, Stage: stage, ID: id, start: time.Now()}
	t := f.trace
	t.mu.Lock()
	t.active[f] = true
	t.mu.Unlock()
	var once sync.Once
	return context.WithValue(ctx, contextKey{}, f), func() {
		once.Do(func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			elapsed := time.Since(f.start)
			m := t.metrics[stage]
			m.Calls++
			m.InclusiveNS += int64(elapsed)
			m.ExclusiveNS += int64(elapsed - f.child)
			t.metrics[stage] = m
			p.child += elapsed
			delete(t.active, f)
		})
	}
}
func Count(ctx context.Context, key string, n int64) {
	if f := from(ctx); f != nil {
		t := f.trace
		t.mu.Lock()
		t.counts[key] += n
		t.mu.Unlock()
	}
}
func parentID(f *frame) string {
	for ; f != nil; f = f.parent {
		if f.ID != "" {
			return f.ID
		}
	}
	return ""
}
func Block(ctx context.Context, key, fingerprint, reason string) {
	if f := from(ctx); f != nil {
		t := f.trace
		t.mu.Lock()
		defer t.mu.Unlock()
		if len(t.blocks) < 2048 {
			t.blocks = append(t.blocks, block{parentID(f), key, fingerprint, reason})
		} else {
			t.dropped++
		}
	}
}
func Unit(ctx context.Context, id string, local, origin bool, reason string) {
	if f := from(ctx); f != nil {
		t := f.trace
		t.mu.Lock()
		defer t.mu.Unlock()
		if len(t.units) >= 2048 {
			t.dropped++
			return
		}
		u := t.units[id]
		u.Attempts++
		u.Local = local
		u.Origin = origin
		u.Ready = reason == ""
		u.Reason = reason
		t.units[id] = u
	}
}
func (t *Trace) Write(phase string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	active := []map[string]any{}
	now := time.Now()
	for f := range t.active {
		active = append(active, map[string]any{"stage": f.Stage, "id": f.ID, "elapsed_ns": now.Sub(f.start).Nanoseconds()})
	}
	b, err := json.MarshalIndent(map[string]any{"schema": 1, "ledger": t.ledger, "phase": phase, "started": t.started, "at": now, "elapsed_ns": now.Sub(t.started).Nanoseconds(), "metrics": t.metrics, "counts": t.counts, "active": active, "units": t.units, "blocking": t.blocks, "dropped": t.dropped, "notes": "Inclusive times nest; sum exclusive times only. Board history labels include complete native load/composition. Units are this fresh diagnostic process, not the prior 132 retry cohort."}, "", "  ")
	if err == nil {
		_ = os.WriteFile(t.path+"."+phase+".json", b, 0600)
	}
}

func (t *Trace) SetLedger(ledger map[string]any) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ledger = ledger
}

type Activity struct {
	Stage          string  `json:"stage"`
	ElapsedSeconds float64 `json:"elapsed_seconds"`
}
type Progress struct {
	Active []Activity       `json:"active"`
	Counts map[string]int64 `json:"counts"`
}

// Progress copies bounded live activity without walking the discovery graph or
// writing the full diagnostic ledger. IDs and source paths stay out of this feed.
func (t *Trace) Progress() Progress {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := Progress{Counts: make(map[string]int64, len(t.counts))}
	for key, n := range t.counts {
		p.Counts[key] = n
	}
	now := time.Now()
	for f := range t.active {
		p.Active = append(p.Active, Activity{f.Stage, now.Sub(f.start).Seconds()})
	}
	sort.Slice(p.Active, func(i, j int) bool { return p.Active[i].ElapsedSeconds > p.Active[j].ElapsedSeconds })
	if len(p.Active) > 16 {
		p.Active = p.Active[:16]
	}
	return p
}

var evidenceMu sync.Mutex
var evidenceCounts = map[string]int{}

// Evidence emits at most128 bounded reason records per opt-in process/report.
func Evidence(kind string, fields map[string]any) {
	path := os.Getenv("CHANGE_SAGA_PREP_DIAGNOSTIC")
	if path == "" {
		return
	}
	evidenceMu.Lock()
	defer evidenceMu.Unlock()
	if evidenceCounts[path] >= 128 {
		return
	}
	evidenceCounts[path]++
	b, err := json.Marshal(map[string]any{"at": time.Now(), "kind": kind, "fields": fields})
	if err != nil {
		return
	}
	f, err := os.OpenFile(path+".observations.jsonl", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}
