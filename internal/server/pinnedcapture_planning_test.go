package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/snapshotcache"
)

// Mask the planner without sharing a resolver with the planned evaluation.
// Preserve the native locator used for comparison provenance in selected reads.
type codePlanningFullOracle struct {
	codeCaptureResolver
	nativeRoot string
}

func (r codePlanningFullOracle) resolutionRepository() string { return r.nativeRoot }

type codePlanningFixture struct {
	serverReviewFixture
	base, head string
	refs       []coderef.Reference
}

func newCodePlanningFixture(t *testing.T) codePlanningFixture {
	t.Helper()
	f := newServerReviewFixture(t)
	paths := []string{"src/move.go", "src/change.go", "src/rename.go", "src/delete.go", "binary.dat", "typed"}
	originals := map[string]string{}
	for _, p := range paths {
		var original strings.Builder
		for i := range 40 {
			fmt.Fprintf(&original, "%s unique source line %02d\n", p, i)
		}
		originals[p] = original.String()
		writeServerFile(t, filepath.Join(f.repo, p), originals[p])
	}
	writeServerFile(t, filepath.Join(f.repo, "binary.dat"), "\x00binary before\n")
	writeServerFile(t, filepath.Join(f.repo, "src/.gitattributes"), "*.go diff=planning\n")
	for i := range 6 {
		writeServerFile(t, filepath.Join(f.repo, fmt.Sprintf("unrelated-%d.txt", i)), strings.Repeat(fmt.Sprintf("before %d\n", i), 2000))
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "planning pins")
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	author, err := coderesolve.New(t.Context(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer author.Close()
	var refs []coderef.Reference
	for _, p := range paths {
		loc := coderef.Location{Commit: base, Path: p, Start: 20, End: 20}
		if p == "binary.dat" || p == "typed" {
			loc.Start, loc.End = 0, 0
		}
		ref, err := author.Author(t.Context(), loc, "planning evidence")
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, ref)
	}
	writeServerFile(t, filepath.Join(f.repo, "src/move.go"), "inserted\n"+originals["src/move.go"])
	writeServerFile(t, filepath.Join(f.repo, "src/change.go"), strings.ReplaceAll(originals["src/change.go"], "unique source line 19", "changed source line 19"))
	serverGit(t, f.repo, "mv", "src/rename.go", "src/renamed.go")
	writeServerFile(t, filepath.Join(f.repo, "src/renamed.go"), "inserted\n"+originals["src/rename.go"])
	serverGit(t, f.repo, "rm", "src/delete.go")
	writeServerFile(t, filepath.Join(f.repo, "binary.dat"), "\x00binary after\n")
	if err := os.Remove(filepath.Join(f.repo, "typed")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("src/move.go", filepath.Join(f.repo, "typed")); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		writeServerFile(t, filepath.Join(f.repo, fmt.Sprintf("unrelated-%d.txt", i)), strings.Repeat(fmt.Sprintf("after %d\n", i), 2000))
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "planning moved changed rename delete binary type")
	return codePlanningFixture{f, base, strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD")), refs}
}
func codePlanningSpec(t *testing.T, captured CapturedCode) SurfaceSpec {
	t.Helper()
	input := PinnedCodeSurfaceInputs{Code: captured, Target: "urn:change-saga:app:story:planning"}
	internCapturedBlobs(&input)
	spec, err := NewSurfaceSpec(PinnedCodeSurfaceRequest("/api/reference-code", PinnedCodeArgs{Target: input.Target}), input, narrativeRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}
func assertCodePlanningParity(t *testing.T, ctx context.Context, full, planned codeCaptureResolver, root, head string, refs []coderef.Reference, required bool) SurfaceSpec {
	t.Helper()
	var saved SurfaceSpec
	for _, pinned := range []bool{false, true} {
		want, we := captureCode(ctx, codePlanningFullOracle{full, root}, head, refs, "record", pinned, true, required)
		got, ge := captureCode(ctx, planned, head, refs, "record", pinned, true, required)
		if fmt.Sprint(we) != fmt.Sprint(ge) || !reflect.DeepEqual(want, got) {
			t.Fatalf("capture parity pinned=%v: full=%+v (%v), planned=%+v (%v)", pinned, want, we, got, ge)
		}
		if we != nil {
			continue
		}
		a, b := codePlanningSpec(t, want), codePlanningSpec(t, got)
		ar, _ := a.OwnedInputs.canonicalSurfaceInputs()
		br, _ := b.OwnedInputs.canonicalSurfaceInputs()
		if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(ar, br) || !reflect.DeepEqual(projectCapturedCode(want), projectCapturedCode(got)) {
			t.Fatal("raw inputs, fingerprint or native projection differs")
		}
		p := PinnedCodeSurfaceProducer{Template: serverTemplate(t)}
		aw, ae := p.RenderSurface(ctx, a)
		bg, be := p.RenderSurface(ctx, b)
		if fmt.Sprint(ae) != fmt.Sprint(be) || !reflect.DeepEqual(aw, bg) {
			t.Fatal("native body, media, headers, status or completion differs")
		}
		if provisional := pinnedInputsProvisional(a.OwnedInputs.(PinnedCodeSurfaceInputs)); provisional && !errors.Is(ae, ErrPinnedCodeProvisional) || !provisional && ae != nil {
			t.Fatalf("unexpected native render result: %v", ae)
		}
		saved = b
	}
	return saved
}

func TestCodeCapturePlanningFullNativeParity(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	f := newCodePlanningFixture(t)
	// Fresh independent native resolvers on each side; no oracle preplanning.
	full, err := coderesolve.New(t.Context(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()
	planned, err := coderesolve.New(t.Context(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer planned.Close()
	spec := assertCodePlanningParity(t, t.Context(), full, planned, f.repo, f.head, f.refs[:5], true)
	assertCodePlanningParity(t, t.Context(), full, planned, f.repo, f.head, f.refs[5:], true)
	captured := spec.OwnedInputs.(PinnedCodeSurfaceInputs).Code
	if !captured.References[0].At.Current() || !captured.References[0].At.Moved || captured.References[0].At.Location.Start != 21 || captured.References[1].At.Current() || captured.References[2].At.Location.Path != "src/renamed.go" || captured.References[3].At.Current() {
		t.Fatalf("fixture did not cover moved/stale/rename/delete: %+v", captured.References)
	}
	missing := f.refs[0]
	missing.Commit = strings.Repeat("e", 40)
	for _, test := range []struct {
		head string
		refs []coderef.Reference
	}{
		{f.head, []coderef.Reference{missing}}, {strings.Repeat("d", 40), f.refs[:1]},
	} {
		if refused := assertCodePlanningParity(t, t.Context(), full, planned, f.repo, test.head, test.refs, true); refused.Kind != "" {
			t.Fatal("missing required commit accepted")
		}
		provisional := assertCodePlanningParity(t, t.Context(), full, planned, f.repo, test.head, test.refs, false)
		if !pinnedInputsProvisional(provisional.OwnedInputs.(PinnedCodeSurfaceInputs)) {
			t.Fatal("missing commit became immutable")
		}
	}
	// Reoccupying an old name follows ordinary native Git rename policy; do
	// not substitute an assumed rename result for the independent full oracle.
	writeServerFile(t, filepath.Join(f.repo, "src/rename.go"), "replacement at original name\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "reoccupy original source path")
	reoccupied := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	assertCodePlanningParity(t, t.Context(), full, planned, f.repo, reoccupied, f.refs[2:3], true)
}

func TestCodeCapturePlanningSelectedPairingAttributesAndStore(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	f := newCodePlanningFixture(t)
	for _, kind := range []string{"baseline", "root", "nested", "info", "global", "config"} {
		t.Run(kind, func(t *testing.T) {
			switch kind {
			case "root":
				writeServerFile(t, filepath.Join(f.repo, ".gitattributes"), "src/move.go -diff\n")
			case "nested":
				writeServerFile(t, filepath.Join(f.repo, "src/.gitattributes"), "*.go -diff\n")
			case "info":
				writeServerFile(t, filepath.Join(f.repo, ".git/info/attributes"), "src/rename.go -diff\n")
			case "global":
				attrs := filepath.Join(t.TempDir(), "attributes")
				writeServerFile(t, attrs, "src/renamed.go -diff\n")
				serverGit(t, f.repo, "config", "core.attributesFile", attrs)
			case "config":
				serverGit(t, f.repo, "config", "diff.planning.binary", "true")
			}
			if kind == "root" || kind == "nested" {
				serverGit(t, f.repo, "add", ".")
				serverGit(t, f.repo, "commit", "-qm", "planning attributes")
				f.head = strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
			}
			selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: f.base, Head: f.head, Exact: true}}
			var saved SurfaceSpec
			var ready PrepareResult
			var borrowed string
			err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
				borrowed = s.SourceRoot
				p := PinnedCodeSurfaceProducer{SourceRoot: s.SourceRoot, Template: serverTemplate(t)}
				if _, _, close, err := p.codeContext(context.Background(), s.View); err == nil {
					close()
					return errors.New("unpaired native context accepted")
				}
				full, head, closeFull, err := p.codeContext(ctx, s.View)
				if err != nil {
					return err
				}
				defer closeFull()
				planned, _, closePlanned, err := p.codeContext(ctx, s.View)
				if err != nil {
					return err
				}
				defer closePlanned()
				if _, ok := planned.(selectedCodeResolver); !ok {
					return errors.New("fixture did not exercise separate native resolver")
				}
				saved = assertCodePlanningParity(t, ctx, full, planned, s.SourceRoot, head, f.refs[:5], true)
				assertCodePlanningParity(t, ctx, full, planned, s.SourceRoot, head, f.refs[5:], true)
				store, err := fragmentcache.Open(t.TempDir(), s.View.Owner)
				if err != nil {
					return err
				}
				renders, discovers := 0, 0
				counted := pinnedCountingProducer{PinnedCodeSurfaceProducer: p, renders: &renders, discovers: &discovers}
				prep := SurfacePreparer{Producer: counted, Store: store, ValidateContext: s.ValidateSourceInputs}
				ready, err = prep.PrepareSurface(ctx, saved)
				if err != nil {
					return err
				}
				key, err := s.View.Snapshot.Key()
				if err != nil {
					return err
				}
				if _, err = prep.EnsurePersist(ctx, key, ready); err != nil {
					return err
				}
				hit, err := prep.PrepareSurface(ctx, saved)
				if err != nil {
					return err
				}
				if renders != 1 || !reflect.DeepEqual(ready.SurfaceResponse, hit.SurfaceResponse) || ready.OutputDigest != hit.OutputDigest {
					return errors.New("same-owner store hit changed bytes or projected")
				}
				return s.ValidateSourceInputs(ctx)
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(borrowed); !os.IsNotExist(err) {
				t.Fatalf("selected source survived: %v", err)
			}
			owned, err := (PinnedCodeSurfaceProducer{Template: serverTemplate(t)}).RenderSurface(t.Context(), saved)
			if err != nil || !reflect.DeepEqual(owned, ready.SurfaceResponse) {
				t.Fatalf("owned render after callback lifetime: %v", err)
			}
			raw, _ := json.Marshal(saved.OwnedInputs)
			if bytes.Contains(raw, []byte(borrowed)) {
				t.Fatal("borrowed source path escaped")
			}
			// Restore through new commits/local fixture settings only, never branch reset.
			if kind == "root" || kind == "nested" {
				writeServerFile(t, filepath.Join(f.repo, ".gitattributes"), "")
				writeServerFile(t, filepath.Join(f.repo, "src/.gitattributes"), "*.go diff=planning\n")
				serverGit(t, f.repo, "add", ".")
				serverGit(t, f.repo, "commit", "-qm", "restore planning attributes")
				f.head = strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
			}
			if kind == "info" {
				writeServerFile(t, filepath.Join(f.repo, ".git/info/attributes"), "")
			}
			if kind == "global" {
				serverGit(t, f.repo, "config", "--unset", "core.attributesFile")
			}
			if kind == "config" {
				serverGit(t, f.repo, "config", "--unset", "diff.planning.binary")
			}
		})
	}
}

func TestCodeCapturePlanningSourceDriftStillRefused(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	f := newCodePlanningFixture(t)
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: f.base, Head: f.head, Exact: true}}
	refusal := errors.New("expected source drift refusal")
	err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		p := PinnedCodeSurfaceProducer{SourceRoot: s.SourceRoot, Template: serverTemplate(t)}
		resolver, head, close, err := p.codeContext(ctx, s.View)
		if err != nil {
			return err
		}
		defer close()
		captured, err := captureCode(ctx, resolver, head, f.refs[:1], "record", false, false, true)
		if err != nil {
			return err
		}
		before, err := gitdiff.ComparisonIdentity(ctx, s.SourceRoot, f.base, head)
		if err != nil {
			return err
		}
		writeServerFile(t, filepath.Join(f.repo, ".git/info/attributes"), "src/move.go -diff\n")
		after, err := gitdiff.ComparisonIdentity(ctx, s.SourceRoot, f.base, head)
		if err != nil {
			return err
		}
		if before == after {
			return errors.New("comparison identity was memoized across attributes drift")
		}
		if err = s.ValidateSourceInputs(ctx); err == nil {
			return errors.New("source guard accepted drift after planning")
		}
		store, err := fragmentcache.Open(t.TempDir(), s.View.Owner)
		if err != nil {
			return err
		}
		prep := SurfacePreparer{Producer: p, Store: store, ValidateContext: s.ValidateSourceInputs}
		ready, err := prep.PrepareSurface(ctx, codePlanningSpec(t, captured))
		if err != nil {
			return err
		}
		key, _ := s.View.Snapshot.Key()
		if _, err = prep.EnsurePersist(ctx, key, ready); err == nil {
			return errors.New("planned capture published after source drift")
		}
		return refusal
	})
	if !errors.Is(err, refusal) {
		t.Fatal(err)
	}
}

// The trace and persisted geometry measure real Git work rather than a planner
// spy. Exclude type changes here: their intentional native fallback is above.
func TestCodeCapturePlanningRequestedPatchWork(t *testing.T) {
	cache := t.TempDir()
	t.Setenv(snapshotcache.DirEnv, cache)
	trace := filepath.Join(t.TempDir(), "git-trace")
	t.Setenv("GIT_TRACE", trace)
	f := newCodePlanningFixture(t)
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: f.base, Head: f.head, Exact: true}}
	err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		p := PinnedCodeSurfaceProducer{SourceRoot: selected.SourceRoot}
		full, _, closeFull, err := p.codeContext(ctx, selected.View)
		if err != nil {
			return err
		}
		defer closeFull()
		planned, _, closePlanned, err := p.codeContext(ctx, selected.View)
		if err != nil {
			return err
		}
		defer closePlanned()
		if err = os.WriteFile(trace, nil, 0600); err != nil {
			t.Fatal(err)
		}
		want, err := captureCode(ctx, codePlanningFullOracle{full, selected.SourceRoot}, f.head, f.refs[:1], "record", false, false, true)
		if err != nil {
			t.Fatal(err)
		}
		fullTrace, _ := os.ReadFile(trace)
		if err = os.WriteFile(trace, nil, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := captureCode(ctx, planned, f.head, f.refs[:1], "record", false, false, true)
		if err != nil {
			t.Fatal(err)
		}
		selectedTrace, _ := os.ReadFile(trace)
		if !reflect.DeepEqual(want, got) {
			t.Fatal("requested-path capture differs from full oracle")
		}
		patchCount, rawCount := 0, 0
		for _, line := range strings.Split(string(selectedTrace), "\n") {
			if strings.Contains(line, " --raw ") {
				rawCount++
			}
			if strings.Contains(line, " --unified=0 ") {
				patchCount++
				if !strings.Contains(line, " --no-renames ") || !strings.Contains(line, ":(literal)src/move.go") || strings.Contains(line, "unrelated-") {
					t.Fatalf("unrestricted or unrelated patch generated: %s", line)
				}
			}
		}
		if rawCount != 1 || patchCount != 1 || !strings.Contains(string(fullTrace), " --unified=0 ") {
			t.Fatalf("work counts full/selected invalid: raw=%d patches=%d\n%s", rawCount, patchCount, selectedTrace)
		}
		fullRecords, selectedRecords, unrelatedHunks := 0, 0, 0
		err = filepath.WalkDir(cache, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Name() != "changes.json" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var saved struct{ Changes []gitdiff.FileChange }
			if err = json.Unmarshal(data, &saved); err != nil {
				return err
			}
			if len(saved.Changes) == 1 && saved.Changes[0].OldPath == "src/move.go" {
				selectedRecords++
				return nil
			}
			fullRecords += len(saved.Changes)
			for _, c := range saved.Changes {
				if strings.HasPrefix(c.OldPath, "unrelated-") {
					unrelatedHunks += len(c.Hunks)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if selectedRecords != 1 || fullRecords < 12 || unrelatedHunks != 6 {
			t.Fatalf("cached geometry full=%d selected=%d unrelated hunks=%d", fullRecords, selectedRecords, unrelatedHunks)
		}
		t.Logf("real Git: selected raw scans=%d selected patch commands=%d selected cached records=%d; independent full cached records=%d unrelated hunks=%d (6 x 2000 changed lines)", rawCount, patchCount, selectedRecords, fullRecords, unrelatedHunks)
		// A new capture uses the existing selected generation without any patch work.
		fresh, _, closeFresh, err := p.codeContext(ctx, selected.View)
		if err != nil {
			return err
		}
		defer closeFresh()
		if err = os.WriteFile(trace, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = captureCode(ctx, fresh, f.head, f.refs[:1], "record", false, false, true); err != nil {
			t.Fatal(err)
		}
		hitTrace, _ := os.ReadFile(trace)
		if strings.Contains(string(hitTrace), " --unified=0 ") || strings.Contains(string(hitTrace), " --raw ") {
			t.Fatal("selected generation hit regenerated comparison")
		}
		return selected.ValidateSourceInputs(ctx)
	})
	if err != nil {
		t.Fatal(err)
	}
}

type codePlanningCancellationProbe struct {
	codeCaptureResolver
	planned bool
}

func (r *codePlanningCancellationProbe) PrepareReferences([]coderef.Reference, ...string) {
	r.planned = true
}
func TestCodeCapturePlanningCancellationBeforePlanner(t *testing.T) {
	probe := &codePlanningCancellationProbe{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := captureCode(ctx, probe, "head", nil, "record", false, false, true); !errors.Is(err, context.Canceled) || probe.planned {
		t.Fatalf("canceled capture entered planner: %v planned=%v", err, probe.planned)
	}
	// A canceled attempt must not poison a later live resolver evaluation.
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	f := newCodePlanningFixture(t)
	resolver, err := coderesolve.New(t.Context(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	if _, err = captureCode(ctx, resolver, f.head, f.refs, "record", false, false, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	full, err := coderesolve.New(t.Context(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()
	assertCodePlanningParity(t, t.Context(), full, resolver, f.repo, f.head, f.refs[:1], true)
}
