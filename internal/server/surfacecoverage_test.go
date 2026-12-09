package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func largeCoverageSurfaceFixture(t *testing.T) (*CoverageSurfaceProducer, *reviewSnapshot) {
	t.Helper()
	fixture := newServerReviewFixture(t)
	document := mustSelectedDocument(t, fixture.root)
	base := strings.TrimSpace(serverGit(t, fixture.repo, "rev-parse", "main"))
	changes := gitdiff.ChangeSet{Repository: document.Manifest.Source.Repository, BaseOID: base, HeadOID: fixture.head}
	report := coverage.Report{Complete: false, Summary: coverage.Summary{}, Ownership: map[string][]coverage.Assignment{}}
	shared := "urn:change-saga:app:fragment:shared"
	for i := range 205 {
		path := fmt.Sprintf("file-%03d.go", i)
		target := fmt.Sprintf("urn:change-saga:app:fragment:owner-%03d", i)
		count := 1
		if i == 0 {
			count = 205
		}
		for j := range count {
			atom := gitdiff.Atom{Key: fmt.Sprintf("%s:%d", path, j), Ref: fmt.Sprintf("%s:%s#L%d", fixture.head, path, j+1), Kind: "line", Side: "new", Path: path, Line: j + 1, Content: "changed"}
			changes.Atoms = append(changes.Atoms, atom)
			report.Ownership[atom.Key] = []coverage.Assignment{{Target: target}, {Target: shared, Inherited: &coverage.Inheritance{Item: shared, Selection: "selected"}}}
		}
	}
	report.Summary.Total = len(changes.Atoms)
	report.Summary.Covered = len(changes.Atoms)
	report.Summary.Overlapping = len(changes.Atoms)
	report.Summary.Stale = 1
	report.StaleReferences = []coverage.StaleReference{{Assignment: coverage.Assignment{Target: "urn:change-saga:app:fragment:orphan"}, Reference: coderef.Reference{Commit: base, Path: "lost.go"}, Reason: "saved evidence is missing"}}
	s := &reviewSnapshot{document: document, changes: changes, report: report, identity: sourceCatalogIdentity(gitdiff.Catalog{Repository: changes.Repository, BaseOID: base, HeadOID: fixture.head})}
	s.indexComparison()
	p := NewCoverageSurfaceProducer(document, fixture.repo, gitdiff.Range{Against: base, Head: fixture.head}, serverTemplate(t))
	p.native.comparisonLoader = func(context.Context) (*reviewSnapshot, error) { return s, nil }
	p.native.catalogLoader = func(context.Context, saga.Manifest) (gitdiff.Catalog, error) {
		c := gitdiff.Catalog{Repository: changes.Repository, BaseOID: base, HeadOID: fixture.head}
		for _, path := range s.fileOrder {
			c.Files = append(c.Files, gitdiff.FileSummary{Path: path})
		}
		return c, nil
	}
	return p, s
}
func coverageDescribe(t *testing.T, p *CoverageSurfaceProducer, r SurfaceRequest) SurfaceSpec {
	t.Helper()
	s, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, r)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func TestCoverageSurfaceFinitePagesReconstructNativeReport(t *testing.T) {
	p, native := largeCoverageSurfaceFixture(t)
	ctx := context.Background()
	for _, mode := range []string{"code", "saga"} {
		args := CoverageArgs{Mode: mode, Limit: 200}
		var files, targets []string
		orphans, atoms := 0, 0
		pages := 0
		for {
			spec := coverageDescribe(t, p, CoverageSurfaceRequest("/api/coverage", args))
			input := spec.OwnedInputs.(CoverageSurfaceInputs)
			result, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err != nil {
				t.Fatal(err)
			}
			w := input.Window.native()
			view := projectCoveragePage(input.Comparison.snapshot(), mode, w)
			for _, row := range view.Code {
				files = append(files, row.File.Path)
				atoms += row.File.AtomCount
			}
			for _, row := range view.Saga {
				targets = append(targets, row.Target.Target)
			}
			orphans += len(view.Orphans)
			pages++
			if !reflect.DeepEqual(result.Headers, coverageWindowHeaders(w)) {
				t.Fatal("native metadata differs")
			}
			if input.Window.Next == "" {
				break
			}
			if len(result.Dependencies) < 1 || result.Dependencies[0].CanonicalArgs.(CoverageArgs).Cursor == "" {
				t.Fatal("continuation not exposed")
			}
			args = result.Dependencies[0].CanonicalArgs.(CoverageArgs)
		}
		if pages != 2 {
			t.Fatalf("pages=%d", pages)
		}
		if mode == "code" && (!reflect.DeepEqual(files, native.fileOrder) || atoms != native.report.Summary.Total) {
			t.Fatal("file rows/order/totals differ")
		}
		if mode == "saga" && (!reflect.DeepEqual(targets, native.targetOrder) || orphans != len(native.report.StaleReferences)) {
			t.Fatal("target/orphan order differs")
		}
	}
	for _, request := range []SurfaceRequest{CoverageSurfaceRequest("/api/coverage-file", CoverageArgs{File: native.fileOrder[0]}), CoverageSurfaceRequest("/api/coverage-target", CoverageArgs{Target: "urn:change-saga:app:fragment:shared", Limit: 200})} {
		total, pages := 0, 0
		for {
			spec := coverageDescribe(t, p, request)
			input := spec.OwnedInputs.(CoverageSurfaceInputs)
			result, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err != nil {
				t.Fatal(err)
			}
			total += input.Window.End - input.Window.Start
			pages++
			if input.Window.Next == "" {
				break
			}
			request = result.Dependencies[0]
		}
		if total != 205 || pages != 2 {
			t.Fatalf("detail continuation total=%d pages=%d", total, pages)
		}
	}
	spec := coverageDescribe(t, p, CoverageSurfaceRequest("/api/coverage-file", CoverageArgs{File: native.fileOrder[0]}))
	result, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
	if err != nil || !bytes.Contains(result.Body, []byte("data-owner-inherited")) {
		t.Fatalf("inherited owner lost: %v %s", err, result.Body)
	}
	for _, request := range []SurfaceRequest{CoverageSurfaceRequest("/api/coverage-file", CoverageArgs{File: "missing.go"}), CoverageSurfaceRequest("/api/coverage-target", CoverageArgs{Target: "missing"})} {
		_, err := p.DescribeSurface(ctx, CapturedViewContext{}, request)
		var selection *selectionError
		if !errors.As(err, &selection) || selection.status != 404 {
			t.Fatalf("missing selection=%v", err)
		}
	}
	var catalog []SurfaceRequest
	if err := p.EnumerateReadSurfaces(ctx, CapturedViewContext{}, func(row CatalogSurface) error { catalog = append(catalog, row.Request); return nil }); err != nil {
		t.Fatal(err)
	}
	fileDetails, targetDetails, continuations := map[string]bool{}, map[string]bool{}, 0
	for _, r := range catalog {
		a := r.CanonicalArgs.(CoverageArgs)
		if r.LogicalPath == "/api/coverage-file" {
			fileDetails[a.File] = true
		}
		if r.LogicalPath == "/api/coverage-target" {
			targetDetails[a.Target] = true
		}
		if a.Cursor != "" {
			continuations++
		}
	}
	if len(fileDetails) != 205 || len(targetDetails) != 206 || continuations < 6 {
		t.Fatalf("finite catalog incomplete: files=%d targets=%d cursors=%d", len(fileDetails), len(targetDetails), continuations)
	}
}

func TestCoverageSurfaceOwnedCaptureNormalStoreAndConsumedInputs(t *testing.T) {
	p, s := largeCoverageSurfaceFixture(t)
	ctx := context.Background()
	request := CoverageSurfaceRequest("/api/coverage-file", CoverageArgs{File: s.fileOrder[0]})
	spec := coverageDescribe(t, p, request)
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: p.Document.Root})
	if err != nil {
		t.Fatal(err)
	}
	key, err := surfaceContext("coverage").Key()
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Producer: p, Store: cache}
	result, err := preparer.PrepareSurface(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = preparer.EnsurePersist(ctx, key, result); err != nil {
		t.Fatal(err)
	}
	again := coverageDescribe(t, p, request)
	if again.InputFingerprint != spec.InputFingerprint {
		t.Fatal("matching context missed")
	}
	encoded, _ := json.Marshal(again.OwnedInputs)
	if bytes.Contains(encoded, []byte(p.Document.Root)) || bytes.Contains(encoded, []byte(p.native.sourceDir)) {
		t.Fatal("absolute paths captured")
	}
	for name, mutate := range map[string]func(*CoverageSurfaceInputs){
		"attrs":  func(i *CoverageSurfaceInputs) { i.AttributesIdentity += "changed" },
		"range":  func(i *CoverageSurfaceInputs) { i.Comparison.Changes.HeadOID = "other" },
		"report": func(i *CoverageSurfaceInputs) { i.Comparison.Report.Summary.Covered++ },
		"owner":  func(i *CoverageSurfaceInputs) { i.Comparison.Ownership[s.changes.Atoms[0].Key] = nil },
	} {
		var input CoverageSurfaceInputs
		_ = json.Unmarshal(encoded, &input)
		mutate(&input)
		other, err := NewSurfaceSpec(request, input, narrativeRenderer(), nil)
		if err != nil || other.InputFingerprint == spec.InputFingerprint {
			t.Fatalf("%s did not miss: %v", name, err)
		}
	}
	p.Document = nil
	p.native = nil
	// Any miss would execute an absent native template; this proves lookup skips
	// projection/template work while still discovering the continuation.
	p.Template = template.Must(template.New("poison").Parse("unused"))
	hit, err := preparer.PrepareSurface(ctx, again)
	if err != nil || !bytes.Equal(hit.Body, result.Body) || len(hit.Dependencies) != 1 {
		t.Fatalf("shared-store hit: %v", err)
	}
	p.Template = serverTemplate(t)
	offline, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
	if err != nil || !bytes.Equal(offline.Body, result.Body) {
		t.Fatalf("source-free render: %v", err)
	}
}

func TestCoverageSurfacePendingContinuationAndFailedBuild(t *testing.T) {
	p, _ := largeCoverageSurfaceFixture(t)
	started, release := make(chan struct{}), make(chan struct{})
	original := p.native.comparisonLoader
	p.native.comparisonLoader = func(ctx context.Context) (*reviewSnapshot, error) {
		close(started)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
		}
		return original(ctx)
	}
	if !p.native.startSnapshotBuild(context.Background(), nil) {
		t.Fatal("build did not start")
	}
	<-started
	preparer := SurfacePreparer{Producer: p}
	spec := coverageDescribe(t, p, CoverageTotalsSurfaceRequest())
	pending, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil || pending.Completion != SurfacePending || pending.Status != 202 || pending.descriptor != nil {
		t.Fatalf("pending: %+v %v", pending, err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = pending.Readiness.AwaitSurface(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel=%v", err)
	}
	done := make(chan error, 1)
	go func() { _, err := pending.Readiness.AwaitSurface(context.Background()); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("readiness did not wait: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	p.native.cache.current = nil
	p.native.comparisonLoader = func(context.Context) (*reviewSnapshot, error) { return nil, fmt.Errorf("required coverage failed") }
	if _, err = p.DescribeSurface(context.Background(), CapturedViewContext{}, CoverageTotalsSurfaceRequest()); err == nil {
		t.Fatal("failed report became complete")
	}
}

func TestCoverageSurfaceOwnersNativeHTMLAndSourceFreeProjection(t *testing.T) {
	fixture, a, _ := boundedFixture(t)
	document := mustSelectedDocument(t, fixture.Root)
	p := &CoverageSurfaceProducer{Document: document, Template: a.template, native: a}
	catalog, err := a.sourceCatalog(context.Background(), document.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var specs []SurfaceSpec
	for _, file := range catalog.Files {
		spec := coverageDescribe(t, p, CoverageSurfaceRequest("/api/file-owners", CoverageArgs{File: file.Path}))
		native, err := a.catalogFileNarrativeOwners(document, catalog, file.Path)
		if err != nil {
			t.Fatal(err)
		}
		terms := a.fileTerms(context.Background(), document.Manifest.ID, []string{catalog.BaseOID, catalog.HeadOID}, file.Path)
		var want bytes.Buffer
		if err = a.template.ExecuteTemplate(&want, "file-owners", fileOwnersView{Groups: native, RelatedEmpty: "Nothing in the story explains this file yet.", Terms: terms}); err != nil {
			t.Fatal(err)
		}
		result, err := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
		if err != nil || !bytes.Equal(want.Bytes(), result.Body) {
			t.Fatalf("owner native bytes differ: %v", err)
		}
		specs = append(specs, spec)
	}
	root := a.sourceDir
	if err = os.Rename(root, filepath.Join(t.TempDir(), "offline")); err != nil {
		t.Fatal(err)
	}
	p.Document = nil
	p.native = nil
	for _, spec := range specs {
		if _, err := p.RenderSurface(context.Background(), spec); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCoverageSurfaceDocumentedScopeRemainsIndependentOfComparison(t *testing.T) {
	fixture, a, _ := boundedFixture(t)
	document := mustSelectedDocument(t, fixture.Root)
	p := &CoverageSurfaceProducer{Document: document, Template: a.template, native: a}
	for _, mode := range []string{"code", "saga"} {
		native, err := a.observeCoverage(context.Background(), mode)
		if err != nil {
			t.Fatal(err)
		}
		spec := coverageDescribe(t, p, CoverageSurfaceRequest("/api/coverage", CoverageArgs{Mode: mode, Scope: "documented"}))
		input := spec.OwnedInputs.(CoverageSurfaceInputs)
		if !input.Observing || input.Comparison != nil || a.cache.builds != 0 {
			t.Fatal("documented coverage started a comparison")
		}
		if !reflect.DeepEqual(projectObservedCoverage(input.Observed, mode), native) {
			t.Fatal("observed projection differs")
		}
		var want bytes.Buffer
		if err = a.template.ExecuteTemplate(&want, "observe-coverage-page", native); err != nil {
			t.Fatal(err)
		}
		ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), spec)
		if err != nil || !bytes.Equal(want.Bytes(), ready.Body) {
			t.Fatalf("documented native HTML differs: %v", err)
		}
		if len(ready.Dependencies) != len(input.Observed) {
			t.Fatal("documented drawers missing")
		}
	}
}

func TestCoverageSurfaceSelectedOriginalContextExactIndependentReviewAndWarmStore(t *testing.T) {
	fixture := newServerReviewFixture(t)
	base := strings.TrimSpace(serverGit(t, fixture.repo, "rev-parse", "main"))
	// A recorded exact base can be outside the head ancestry. Its tree is the
	// original base, but substituting merge-base would lose the required OID.
	base = strings.TrimSpace(serverGit(t, fixture.repo, "commit-tree", "main^{tree}", "-p", base, "-m", "divergent exact base"))
	document, validation, err := saga.Load(fixture.root)
	if err != nil || !validation.Valid {
		t.Fatal(err)
	}
	namespace := fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}
	selection := SnapshotSelection{SagaRoot: fixture.root, SagaRevision: fixture.head, Repository: namespace, Comparison: &SelectedRange{Base: fixture.head, Head: fixture.head, Exact: true}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: fixture.head, Exact: true}}}
	ordinary := NewCoverageSurfaceProducer(document, fixture.repo, gitdiff.Range{Against: fixture.head, Head: fixture.head}, serverTemplate(t))
	totals := coverageDescribe(t, ordinary, CoverageTotalsSurfaceRequest())
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	var captured, reviewSpec SurfaceSpec
	var borrowed string
	var owner fragmentcache.CacheOwner
	var key fragmentcache.ContextKey
	var ready PrepareResult
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		doc, validation, err := saga.Load(selected.SagaRoot)
		if err != nil || !validation.Valid {
			return fmt.Errorf("load selected: %v", err)
		}
		p := NewSelectedCoverageSurfaceProducer(selected, doc, serverTemplate(t))
		borrowed, owner = selected.SourceRoot, selected.View.Owner
		// Move the followed branch and dirty original files after capture. Native
		// commands must keep the selected index and retained original settings.
		next := strings.TrimSpace(serverGit(t, fixture.repo, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "future"))
		serverGit(t, fixture.repo, "update-ref", "refs/heads/feature/pg", next)
		writeServerFile(t, filepath.Join(fixture.repo, "queue.go"), "DIRTY\n")
		writeServerFile(t, filepath.Join(fixture.repo, ".gitattributes"), "*.go -diff\n")
		captured, err = p.DescribeSurface(ctx, selected.View, CoverageTotalsSurfaceRequest())
		if err != nil {
			return err
		}
		if captured.InputFingerprint != totals.InputFingerprint {
			a, _ := json.Marshal(totals.OwnedInputs)
			b, _ := json.Marshal(captured.OwnedInputs)
			t.Fatalf("selected normal key mismatch\n%s\n%s", a, b)
		}
		request := CoverageSurfaceRequest("/reviews/pr-7/coverage", CoverageArgs{Review: "pr-7"})
		reviewSpec, err = p.DescribeSurface(ctx, selected.View, request)
		if err != nil {
			return err
		}
		input := reviewSpec.OwnedInputs.(CoverageSurfaceInputs)
		if input.Review.Range.BaseOID != base || input.Review.Range.HeadOID != fixture.head || input.Review.Coverage.Summary.Total != 2 {
			t.Fatal("review used opening/moving range")
		}
		missing := selected.View
		missing.ReviewRanges = nil
		if _, err = p.DescribeSurface(ctx, missing, request); err == nil {
			t.Fatal("required review range silently resolved live refs")
		}
		cache, err := fragmentcache.Default(owner)
		if err != nil {
			return err
		}
		key, err = selected.View.Snapshot.Key()
		if err != nil {
			return err
		}
		preparer := SurfacePreparer{Producer: p, Store: cache, ValidateContext: selected.ValidateSourceInputs}
		ready, err = preparer.PrepareSurface(ctx, captured)
		if err != nil {
			return err
		}
		_, err = preparer.EnsurePersist(ctx, key, ready)
		if err != nil {
			return err
		}
		// Changed real consumed settings must refuse publication, even though all
		// source OIDs and authored records remain fixed.
		serverGit(t, fixture.repo, "config", "diff.algorithm", "histogram")
		if _, err = p.DescribeSurface(ctx, selected.View, request); err == nil {
			t.Fatal("changed native config accepted")
		}
		if _, err = preparer.EnsurePersist(ctx, key, ready); err == nil {
			t.Fatal("drifted coverage counted complete")
		}
		serverGit(t, fixture.repo, "config", "--unset", "diff.algorithm")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(borrowed); !os.IsNotExist(err) {
		t.Fatalf("borrowed root survived: %v", err)
	}
	cache, err := fragmentcache.Default(owner)
	if err != nil {
		t.Fatal(err)
	}
	poison := &CoverageSurfaceProducer{Template: template.Must(template.New("poison").Parse("unused"))}
	hit, err := (SurfacePreparer{Producer: poison, Store: cache}).PrepareSurface(context.Background(), totals)
	if err != nil || !bytes.Equal(hit.Body, ready.Body) {
		t.Fatalf("normal owner did not reuse selected capture: %v", err)
	}
	render := &CoverageSurfaceProducer{Template: serverTemplate(t)}
	for _, spec := range []SurfaceSpec{captured, reviewSpec} {
		result, err := (SurfacePreparer{Producer: render}).PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(spec.OwnedInputs)
		if bytes.Contains(encoded, []byte(fixture.repo)) || bytes.Contains(encoded, []byte(borrowed)) || bytes.Contains(result.Body, []byte(borrowed)) {
			t.Fatal("absolute captured path escaped")
		}
	}
}

func TestCoverageSurfaceNativeAttributesAndConfigurationInvalidateReport(t *testing.T) {
	fixture := newServerReviewFixture(t)
	document, validation, err := saga.Load(fixture.root)
	if err != nil || !validation.Valid {
		t.Fatal(err)
	}
	p := NewCoverageSurfaceProducer(document, fixture.repo, gitdiff.Range{Against: "main", Head: fixture.head}, serverTemplate(t))
	original := coverageDescribe(t, p, CoverageTotalsSurfaceRequest())
	before := p.native.cache.builds
	writeServerFile(t, filepath.Join(fixture.repo, ".gitattributes"), "*.go -diff\n")
	attributes := coverageDescribe(t, p, CoverageTotalsSurfaceRequest())
	if attributes.InputFingerprint == original.InputFingerprint || p.native.cache.builds <= before {
		t.Fatal("changed attributes reused native report or HTML")
	}
	if len(attributes.OwnedInputs.(CoverageSurfaceInputs).Comparison.Changes.Atoms) == len(original.OwnedInputs.(CoverageSurfaceInputs).Comparison.Changes.Atoms) {
		t.Fatal("native attribute effect was not observed")
	}
	before = p.native.cache.builds
	serverGit(t, fixture.repo, "config", "diff.algorithm", "histogram")
	config := coverageDescribe(t, p, CoverageTotalsSurfaceRequest())
	if config.InputFingerprint == attributes.InputFingerprint || p.native.cache.builds <= before {
		t.Fatal("changed native configuration reused report or HTML")
	}
}

func TestCoverageSurfaceOwnerTermsAndChangedRecords(t *testing.T) {
	root, repo := termSaga(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	base := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	writeServerFile(t, filepath.Join(repo, "kinds.go"), serverKinds+"\n// An unrelated addition.\n")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "terms and change")
	document := mustSelectedDocument(t, root)
	p := NewCoverageSurfaceProducer(document, repo, gitdiff.Range{Against: base}, serverTemplate(t))
	request := CoverageSurfaceRequest("/api/file-owners", CoverageArgs{File: "kinds.go"})
	original := coverageDescribe(t, p, request)
	result, err := (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), original)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Testtaker", `href="/terms/testtaker"`, `data-file-term`} {
		if !bytes.Contains(result.Body, []byte(want)) {
			t.Fatalf("term explanation missing %s: %s", want, result.Body)
		}
	}
	records, err := requirements.Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	term := records.FindTerm("testtaker")
	revision := term.CurrentRevision
	_, err = requirements.ReviseTerm(root, "test", requirements.ReviseTermInput{Term: "urn:change-saga:test:term:testtaker", ID: "renamed", CreatedAt: time.Now().UTC(), TermDefinition: requirements.TermDefinition{Name: "Assessment sitting", Definition: revision.Definition, Code: revision.Code}})
	if err != nil {
		t.Fatal(err)
	}
	changed := coverageDescribe(t, p, request)
	if original.InputFingerprint == changed.InputFingerprint {
		t.Fatal("changed consumed term record reused HTML")
	}
	result, err = (SurfacePreparer{Producer: p}).PrepareSurface(context.Background(), changed)
	if err != nil || !bytes.Contains(result.Body, []byte("Assessment sitting")) {
		t.Fatalf("changed name not projected: %v", err)
	}
}

func TestCoverageSurfaceOwnerEvidenceIndexTracksRecordEdits(t *testing.T) {
	fixture, a, _ := boundedFixture(t)
	document := mustSelectedDocument(t, fixture.Root)
	p := &CoverageSurfaceProducer{Document: document, Template: a.template, native: a}
	catalog, err := a.sourceCatalog(context.Background(), document.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var original SurfaceSpec
	var selected string
	for _, file := range catalog.Files {
		candidate := coverageDescribe(t, p, CoverageSurfaceRequest("/api/file-owners", CoverageArgs{File: file.Path}))
		if len(candidate.OwnedInputs.(CoverageSurfaceInputs).Owners.Locations) > 0 {
			original = candidate
			selected = file.Path
			break
		}
	}
	if selected == "" {
		t.Fatal("fixture has no owners")
	}
	var edits int
	err = filepath.WalkDir(fixture.Root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.Contains(path, string(filepath.Separator)+saga.CodeDirName+string(filepath.Separator)) || filepath.Ext(path) != ".json" {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var file saga.CodeFile
		if json.Unmarshal(body, &file) != nil {
			return nil
		}
		for index := range file.References {
			if file.References[index].Path == selected {
				file.References[index].Path = "no-longer-selected.go"
				edits++
			}
		}
		encoded, err := json.Marshal(file)
		if err != nil {
			return err
		}
		return os.WriteFile(path, encoded, 0600)
	})
	if err != nil || edits == 0 {
		t.Fatalf("evidence edit: %d %v", edits, err)
	}
	changed := coverageDescribe(t, p, CoverageSurfaceRequest("/api/file-owners", CoverageArgs{File: selected}))
	if changed.InputFingerprint == original.InputFingerprint || len(changed.OwnedInputs.(CoverageSurfaceInputs).Owners.Locations) != 0 {
		t.Fatal("native owner index reused changed evidence")
	}
}

func TestCoverageSurfaceDefersInventoryVisualChecksUntilAfterFingerprint(t *testing.T) {
	root, repo, pins := dataModelFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	entity := pins["report"]
	drawing := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "report", Kind: "node", Shape: "rect", X: 20, Y: 20, Width: 180, Height: 100, Style: "normal", Label: "Report"}}}
	_, err := requirements.WriteTechnicalRevision(context.Background(), root, "test", requirements.TechnicalWrite{Kind: requirements.KindERD, ID: "structured", Create: true, Definition: requirements.TechnicalDefinition{Name: "Structured reports", Explanation: "Owned native drawing", Directory: []saga.DocumentationLink{entity}, Bindings: []requirements.Binding{{ID: "report", Element: "report", Entity: &entity}}, Diagram: &drawing}})
	if err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "structured coverage fixture")
	head := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	document, validation, err := saga.Load(root)
	if err != nil || !validation.Valid {
		t.Fatal(err)
	}
	p := NewCoverageSurfaceProducer(document, repo, gitdiff.Range{Against: head, Head: head}, serverTemplate(t))
	original := coverageDescribe(t, p, CoverageTotalsSurfaceRequest())
	input := original.OwnedInputs.(CoverageSurfaceInputs)
	if len(input.Comparison.Visuals) < 1 {
		t.Fatal("deferred visual closure missing")
	}
	preparer := SurfacePreparer{Producer: p}
	ready, err := preparer.PrepareSurface(context.Background(), original)
	if err != nil {
		t.Fatal(err)
	}
	var declared bool
	for _, visual := range input.Comparison.Visuals {
		expected, _ := InventoryVisualRequest(visual).canonical()
		for _, dependency := range ready.Dependencies {
			actual, _ := dependency.canonical()
			if bytes.Equal(expected, actual) {
				declared = true
			}
		}
	}
	if !declared {
		t.Fatal("canonical inventory visual dependency missing")
	}
	// Native derived report persistence must retain the same deferred checks.
	built := p.native.cache.current
	path := filepath.Join(t.TempDir(), "report.json.gz")
	if err = writeDerivedSnapshot(path, built); err != nil {
		t.Fatal(err)
	}
	restored := &reviewSnapshot{document: document}
	if err = readDerivedSnapshot(path, restored); err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(built.coverageVisuals)
	b, _ := json.Marshal(restored.coverageVisuals)
	if !bytes.Equal(a, b) {
		t.Fatal("native report persistence dropped visual checks")
	}
	dir := filepath.Join(root, requirements.TechnicalPath(requirements.KindERD, "structured"))
	record, err := currentrecord.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var content requirements.TechnicalRevision
	if err = json.Unmarshal(record.Content, &content); err != nil {
		t.Fatal(err)
	}
	content.Diagram.Elements[0].Label = "Changed source with old saved drawing"
	record.Content, err = currentrecord.Content(content)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, currentrecord.Name), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = requirements.LoadInventory(root, "test"); err == nil {
		t.Fatal("fixture did not break native render consistency")
	}
	// If Describe secretly rendered SVG it would fail here. The owned mismatch
	// survives into the key and then fails on the normal cache-miss render path.
	mismatch := coverageDescribe(t, p, CoverageTotalsSurfaceRequest())
	if mismatch.InputFingerprint == original.InputFingerprint {
		t.Fatal("changed structured source reused coverage HTML")
	}
	failed, err := preparer.PrepareSurface(context.Background(), mismatch)
	if err == nil || failed.descriptor != nil || failed.Completion == SurfaceCompleted {
		t.Fatalf("failed required visual counted complete: %v %+v", err, failed)
	}
	// Previously captured inputs still render after source/callback cleanup.
	if err = os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	offline := &CoverageSurfaceProducer{Template: serverTemplate(t)}
	if _, err = offline.RenderSurface(context.Background(), original); err != nil {
		t.Fatalf("deferred check reopened its source: %v", err)
	}
}

func TestCoverageSurfaceBatchWaitsOnceAndRejectsProvisionalReports(t *testing.T) {
	p, s := largeCoverageSurfaceFixture(t)
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: p.Document.Root})
	if err != nil {
		t.Fatal(err)
	}
	key, err := surfaceContext("native-batch").Key()
	if err != nil {
		t.Fatal(err)
	}
	release, started := make(chan struct{}), make(chan struct{})
	p.native.comparisonLoader = func(ctx context.Context) (*reviewSnapshot, error) {
		close(started)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
		}
		return s, nil
	}
	p.native.startSnapshotBuild(context.Background(), nil)
	<-started
	preparer := SurfacePreparer{Producer: p, Store: cache}
	spec := coverageDescribe(t, p, CoverageTotalsSurfaceRequest())
	pending, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil || pending.Completion != SurfacePending {
		t.Fatalf("pending: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = preparer.EnsurePersist(ctx, key, pending); !errors.Is(err, context.Canceled) {
		t.Fatalf("batch cancellation=%v", err)
	}
	result := make(chan PrepareResult, 1)
	fail := make(chan error, 1)
	go func() {
		ready, err := preparer.EnsurePersist(context.Background(), key, pending)
		result <- ready
		fail <- err
	}()
	select {
	case <-result:
		t.Fatal("batch did not await native completion")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	ready := <-result
	if err = <-fail; err != nil || ready.Completion != SurfaceCompleted || ready.descriptor == nil {
		t.Fatalf("batch did not persist final native bytes: %v", err)
	}
	if ready.OutputDigest != fragmentcache.DigestOutput(ready.Body) {
		t.Fatal("batch digest includes metadata")
	}
	p.native.cache.current = nil
	s.provisional = true
	p.native.comparisonLoader = func(context.Context) (*reviewSnapshot, error) { return s, nil }
	provisional := coverageDescribe(t, p, CoverageTotalsSurfaceRequest())
	failed, err := preparer.PrepareSurface(context.Background(), provisional)
	if err == nil || failed.descriptor != nil || failed.Completion == SurfaceCompleted {
		t.Fatal("provisional report became immutable success")
	}
	if state, _ := p.native.snapshotState(); state != "error" {
		t.Fatalf("provisional native readiness state=%s", state)
	}
	if _, err = preparer.EnsurePersist(context.Background(), key, failed); !errors.Is(err, ErrSurfaceNotCompleted) {
		t.Fatalf("provisional publication=%v", err)
	}
}

func TestCoverageSurfaceReviewLoadsActualEvidenceFromNarrativeMetadata(t *testing.T) {
	fixture := newServerReviewFixture(t)
	// Directory callers naturally already have metadata without coverage bodies.
	document := mustSelectedDocument(t, fixture.root)
	p := NewCoverageSurfaceProducer(document, fixture.repo, gitdiff.Range{}, serverTemplate(t))
	spec := coverageDescribe(t, p, CoverageSurfaceRequest("/reviews/pr-7/coverage", CoverageArgs{Review: "pr-7"}))
	report := spec.OwnedInputs.(CoverageSurfaceInputs).Review
	if report.Coverage == nil || report.Coverage.Summary.Covered != 1 || report.Coverage.Summary.Uncovered != 1 {
		t.Fatal("metadata-only document dropped native Item evidence")
	}
	encoded, _ := json.Marshal(spec.OwnedInputs)
	if bytes.Contains(encoded, []byte(fixture.repo)) {
		t.Fatal("review report captured original absolute paths")
	}
}

func TestCoverageSurfaceSelectedMetadataKeepsActualNativeComparisonEvidence(t *testing.T) {
	fixture, a, _ := boundedFixture(t)
	metadata := mustSelectedDocument(t, fixture.Root)
	ordinary := &CoverageSurfaceProducer{Document: metadata, Template: a.template, native: a}
	native := coverageDescribe(t, ordinary, CoverageTotalsSurfaceRequest())
	summary := native.OwnedInputs.(CoverageSurfaceInputs).Comparison.Report.Summary
	if summary.Covered == 0 {
		t.Fatal("fixture has no actual evidence")
	}
	// This is a companion Saga: its own Git history is separate from source.
	docsRepo := t.TempDir()
	movedRoot := filepath.Join(docsRepo, "large.saga")
	if err := os.Rename(fixture.Root, movedRoot); err != nil {
		t.Fatal(err)
	}
	fixture.Root = movedRoot
	serverGit(t, docsRepo, "init", "-q", "-b", "main")
	serverGit(t, docsRepo, "config", "user.name", "Coverage")
	serverGit(t, docsRepo, "config", "user.email", "coverage@example.test")
	serverGit(t, docsRepo, "add", ".")
	serverGit(t, docsRepo, "commit", "-qm", "selected Saga")
	sagaHead := strings.TrimSpace(serverGit(t, docsRepo, "rev-parse", "HEAD"))
	sourceHead := strings.TrimSpace(serverGit(t, fixture.Repository, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: fixture.Root, SagaRevision: sagaHead, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/docs.git"}, SourceRepository: fixture.Repository, SourceNamespace: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: metadata.Manifest.Source.Repository}, SourceRevision: sourceHead, Comparison: &SelectedRange{Base: fixture.Base, Head: sourceHead, Exact: true}}
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		borrowedMetadata := mustSelectedDocument(t, selected.SagaRoot)
		p := NewSelectedCoverageSurfaceProducer(selected, borrowedMetadata, a.template)
		captured, err := p.DescribeSurface(ctx, selected.View, CoverageTotalsSurfaceRequest())
		if err != nil {
			return err
		}
		actual := captured.OwnedInputs.(CoverageSurfaceInputs).Comparison.Report.Summary
		if !reflect.DeepEqual(summary, actual) {
			t.Fatalf("selected metadata dropped actual native evidence: native=%+v captured=%+v", summary, actual)
		}
		if captured.InputFingerprint != native.InputFingerprint {
			t.Fatal("companion selected report cannot reuse matching native key")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
