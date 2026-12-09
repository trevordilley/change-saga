package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
)

func coverageContextEdit(t *testing.T, repo, kind string) (edit, restore func()) {
	t.Helper()
	attr := filepath.Join(repo, ".gitattributes")
	switch kind {
	case "attributes":
		return func() { writeServerFile(t, attr, "queue.go -diff\n") }, func() {
			if err := os.Remove(attr); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	case "config":
		writeServerFile(t, attr, "queue.go diff=queue\n")
		return func() { serverGit(t, repo, "config", "diff.queue.binary", "true") }, func() { serverGit(t, repo, "config", "--unset", "diff.queue.binary") }
	case "unknown":
		return func() { serverGit(t, repo, "config", "core.repositoryformatversion", "999") }, func() {
			// The original repository deliberately cannot be discovered now. Repair
			// this fixture's config through its explicit file from outside Git.
			serverGit(t, t.TempDir(), "config", "--file", filepath.Join(repo, ".git", "config"), "core.repositoryformatversion", "0")
		}
	default:
		t.Fatalf("unknown fixture context %s", kind)
		return nil, nil
	}
}

func driftingSnapshotFixture(t *testing.T, kind string) (*CoverageSurfaceProducer, func(), **reviewSnapshot) {
	t.Helper()
	fixture := newServerReviewFixture(t)
	edit, restore := coverageContextEdit(t, fixture.repo, kind)
	document := mustSelectedDocument(t, fixture.root)
	p := NewCoverageSurfaceProducer(document, fixture.repo, gitdiff.Range{Against: "main", Head: fixture.head}, serverTemplate(t))
	var raw *reviewSnapshot
	var once sync.Once
	p.native.comparisonLoader = func(ctx context.Context) (*reviewSnapshot, error) {
		built, err := p.native.buildSnapshot(ctx)
		if err == nil {
			raw = built
			once.Do(edit)
		}
		return built, err
	}
	return p, restore, &raw
}

func TestCoverageSurfaceSnapshotRejectsInBuildContextEdit(t *testing.T) {
	for _, kind := range []string{"attributes", "config", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			p, restore, raw := driftingSnapshotFixture(t, kind)
			var restored bool
			defer func() {
				if !restored {
					restore()
				}
			}()
			ctx := context.Background()
			spec, err := p.DescribeSurface(ctx, CapturedViewContext{}, CoverageTotalsSurfaceRequest())
			if err != nil {
				t.Fatal(err)
			}
			input := spec.OwnedInputs.(CoverageSurfaceInputs)
			if !input.Provisional || *raw == nil || (*raw).provisional {
				t.Fatal("changed/unknown context was accepted or provider report mutated")
			}
			if p.native.cache.current != nil || p.native.cache.source != "" {
				t.Fatal("old report was published under the later source context")
			}
			prepared, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err == nil || prepared.Completion != SurfaceFailed || prepared.descriptor != nil || prepared.Status != 200 || len(prepared.Body) == 0 {
				t.Fatalf("provisional native bytes/completion: %v %+v", err, prepared)
			}
			if _, err = (SurfacePreparer{Producer: p}).EnsurePersist(ctx, fragmentcache.ContextKey(""), prepared); !errors.Is(err, ErrSurfaceNotCompleted) {
				t.Fatalf("drifted report publication=%v", err)
			}
			oldTotal := input.Comparison.Report.Summary.Total
			if kind == "unknown" {
				restore()
				restored = true
			}
			fresh, err := p.DescribeSurface(ctx, CapturedViewContext{}, CoverageTotalsSurfaceRequest())
			if err != nil {
				t.Fatal(err)
			}
			freshInput := fresh.OwnedInputs.(CoverageSurfaceInputs)
			if freshInput.Provisional || p.native.cache.current == nil {
				t.Fatal("subsequent stable build did not become current")
			}
			if kind != "unknown" && freshInput.Comparison.Report.Summary.Total == oldTotal {
				t.Fatal("new attribute/config context reused old report geometry")
			}
			stable, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, fresh)
			if err != nil || stable.descriptor == nil {
				t.Fatalf("stable result: %v", err)
			}
			if !restored {
				restore()
				restored = true
			}
		})
	}
}

func TestCoverageSurfaceSnapshotInBuildContextEditKeepsLiveBytes(t *testing.T) {
	for _, kind := range []string{"attributes", "config", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			p, restore, raw := driftingSnapshotFixture(t, kind)
			defer restore()
			response := httptest.NewRecorder()
			newMux(p.native).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/totals", nil))
			if response.Code != 200 || *raw == nil || p.native.cache.current != nil {
				t.Fatalf("native in-build response=%d %s", response.Code, response.Body.String())
			}
			var expected bytes.Buffer
			if err := p.Template.ExecuteTemplate(&expected, "coverage-totals", snapshotCoverageTotals(*raw)); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(expected.Bytes(), response.Body.Bytes()) {
				t.Fatal("source context refusal discarded native report bytes")
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("native report cache policy changed")
			}
		})
	}
}

type editingCoverageResolver struct {
	base coverage.Resolver
	once sync.Once
	edit func()
}

func (r *editingCoverageResolver) Resolve(ctx context.Context, reference coderef.Reference, head string) coderesolve.Resolution {
	result := r.base.Resolve(ctx, reference, head)
	r.once.Do(r.edit)
	return result
}

func TestReviewCoverageRejectsInBuildContextEditAndMismatchedCachedReport(t *testing.T) {
	for _, kind := range []string{"attributes", "config", "unknown"} {
		t.Run(kind, func(t *testing.T) {
			fixture := newServerReviewFixture(t)
			edit, restore := coverageContextEdit(t, fixture.repo, kind)
			var edited bool
			defer func() {
				if edited {
					restore()
				}
			}()
			ctx := context.Background()
			document, _, err := saga.Load(fixture.root)
			if err != nil {
				t.Fatal(err)
			}
			review := document.FindReview("pr-7")
			rng, err := reviewstate.ResolveRange(ctx, fixture.repo, review)
			if err != nil {
				t.Fatal(err)
			}
			resolver, err := coderesolve.New(ctx, fixture.repo)
			if err != nil {
				t.Fatal(err)
			}
			defer resolver.Close()
			a := NewCoverageSurfaceProducer(document, fixture.repo, gitdiff.Range{}, serverTemplate(t)).native
			repository := document.Manifest.Source.Repository
			var newer *reviewstate.Coverage
			var newAttributes string
			if kind != "unknown" {
				edit()
				edited = true
				newer, err = a.reviewCoverageWithResolver(ctx, review, rng, repository, resolver)
				if err != nil {
					t.Fatal(err)
				}
				newAttributes, err = gitdiff.ComparisonIdentity(ctx, fixture.repo, rng.BaseOID, rng.HeadOID)
				if err != nil {
					t.Fatal(err)
				}
				restore()
				edited = false
			}
			before, err := gitdiff.ComparisonIdentity(ctx, fixture.repo, rng.BaseOID, rng.HeadOID)
			if err != nil {
				t.Fatal(err)
			}
			oldKey, err := reviewCoverageKey(review, rng, repository, before)
			if err != nil {
				t.Fatal(err)
			}
			mutating := &editingCoverageResolver{base: resolver, edit: func() { edit(); edited = true }}
			older, err := a.reviewCoverageWithResolver(ctx, review, rng, repository, mutating)
			if err != nil || older == nil || !edited {
				t.Fatalf("native in-build read: %v", err)
			}
			if _, found := a.reviewCoverages.entries[oldKey]; found {
				t.Fatal("changed/unknown context report entered native cache")
			}
			if kind == "unknown" {
				if len(a.reviewCoverages.entries) != 0 {
					t.Fatal("unknown source context was cached")
				}
				if _, err = gitdiff.ComparisonIdentity(ctx, fixture.repo, rng.BaseOID, rng.HeadOID); err == nil {
					t.Fatal("fixture did not make source context unknown")
				}
				restore()
				edited = false
				return
			}
			if older.Summary.Total == newer.Summary.Total {
				t.Fatal("fixture did not distinguish old/new report geometry")
			}
			// A valid new-context entry already exists. Its presence alone must not
			// authorize the different report returned by the drifted old-context read.
			matches, err := a.cachedReviewCoverageMatches(review, rng, repository, newAttributes, older)
			if err != nil || matches {
				t.Fatal("old report was associated with a newer cached context")
			}
			matches, err = a.cachedReviewCoverageMatches(review, rng, repository, newAttributes, newer)
			if err != nil || !matches {
				t.Fatal("actual matching native cache entry was rejected")
			}
			fresh, err := a.reviewCoverageWithResolver(ctx, review, rng, repository, resolver)
			if err != nil || fresh != newer {
				t.Fatalf("valid newer native entry was overwritten: %v", err)
			}
			restore()
			edited = false
		})
	}
}
