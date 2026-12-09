package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/reviewstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

func historyChecksFixture(t *testing.T) (string, string, string) {
	t.Helper()
	root, repo := directoryStructuredInventoryFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	// Any native whiteboard item consumes inventory status, including unrelated
	// structured ERDs. This forces the formerly eager status_load.go path.
	board := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "n", Kind: "node", Shape: "rect", Label: "Board", Width: 200, Height: 100, Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "checks", "", "", "Checks", board); err != nil {
		t.Fatal(err)
	}
	head := commitServerDocumentation(t, root)
	return root, repo, head
}
func historyChecksSelection(root, head, base string) SnapshotSelection {
	return SnapshotSelection{SagaRoot: root, SagaRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}, Comparison: &SelectedRange{Base: base, Head: head, Exact: true}}
}
func editHistoryCheckDiagram(t *testing.T, root, label string) {
	t.Helper()
	dir := filepath.Join(root, requirements.TechnicalPath(requirements.KindERD, "jobs"))
	record, err := currentrecord.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var content requirements.TechnicalRevision
	if err = json.Unmarshal(record.Content, &content); err != nil {
		t.Fatal(err)
	}
	content.Diagram.Elements[0].Label = label
	record.Content, err = currentrecord.Content(content)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, filepath.Join(dir, currentrecord.Name), string(data))
}
func historyCheckDependencies(spec SurfaceSpec, ready PrepareResult) error {
	in := spec.OwnedInputs.(HistorySurfaceInputs)
	if len(in.Visuals) == 0 {
		return fmt.Errorf("consumed inventory checks omitted from history inputs")
	}
	seen := map[string]bool{}
	for _, dependency := range ready.Dependencies {
		canonical, err := dependency.canonical()
		if err != nil {
			return err
		}
		if seen[string(canonical)] {
			return fmt.Errorf("duplicate canonical native check request")
		}
		seen[string(canonical)] = true
	}
	for _, visual := range in.Visuals {
		expected, _ := InventoryVisualRequest(visual).canonical()
		if !seen[string(expected)] {
			return fmt.Errorf("consumed native expectation lost its check dependency")
		}
	}
	return nil
}
func TestHistoryDefersAndRetainsEveryNativeVisualCheck(t *testing.T) {
	root, _, valid := historyChecksFixture(t)
	storeRoot := t.TempDir()
	requests := []SurfaceRequest{HistorySurfaceRequest("urn:change-saga:test:whiteboard:checks"), LayersSurfaceRequest(), ChangeSurfaceRequest()}
	oldKeys := map[string]fragmentcache.InputKey{}
	if err := ReadSelectedSnapshot(context.Background(), historyChecksSelection(root, valid, valid), func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustSelectedDocument(t, s.SagaRoot)
		p := NewSelectedHistorySurfaceProducer(s, doc, serverTemplate(t), NewSelectedCoverageSurfaceProducer(s, doc, serverTemplate(t)))
		store, err := fragmentcache.Open(storeRoot, s.View.Owner)
		if err != nil {
			return err
		}
		preparer := SurfacePreparer{Producer: p, Store: store}
		key, err := s.View.Snapshot.Key()
		if err != nil {
			return err
		}
		for _, request := range requests {
			spec, err := preparer.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			oldKeys[request.LogicalPath] = spec.InputFingerprint
			ready, err := preparer.PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			if err = historyCheckDependencies(spec, ready); err != nil {
				return err
			}
			if _, err = preparer.EnsurePersist(ctx, key, ready); err != nil {
				return err
			}
			reopened, err := fragmentcache.Open(storeRoot, s.View.Owner)
			if err != nil {
				return err
			}
			calls := 0
			hit, err := (SurfacePreparer{Producer: failSavedRender{SurfaceProducer: p, calls: &calls}, Store: reopened}).PrepareSurface(ctx, spec)
			if err != nil || calls != 0 {
				return fmt.Errorf("normal history check hit rerendered: %v", err)
			}
			if err = historyCheckDependencies(spec, hit); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	editHistoryCheckDiagram(t, root, "Changed without refreshing saved SVG")
	broken := commitServerDocumentation(t, root)
	if _, err := requirements.LoadInventory(root, "test"); err == nil {
		t.Fatal("native live fixture must reject inconsistent source/visual")
	}
	if err := ReadSelectedSnapshot(context.Background(), historyChecksSelection(root, broken, valid), func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustSelectedDocument(t, s.SagaRoot)
		p := NewSelectedHistorySurfaceProducer(s, doc, serverTemplate(t), NewSelectedCoverageSurfaceProducer(s, doc, serverTemplate(t)))
		var declared []SurfaceRequest
		// A mismatched native SVG would fail if catalog/Describe rendered it.
		if err := p.EnumerateReadSurfaces(ctx, s.View, func(row CatalogSurface) error {
			if row.Request.Kind == SurfaceAsset {
				declared = append(declared, row.Request)
			}
			return nil
		}); err != nil {
			return fmt.Errorf("catalog rendered SVG: %w", err)
		}
		if len(declared) == 0 {
			return fmt.Errorf("catalog discarded captured native checks")
		}
		for _, request := range requests {
			spec, err := p.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return fmt.Errorf("Describe rendered SVG: %w", err)
			}
			if spec.InputFingerprint == oldKeys[request.LogicalPath] {
				return fmt.Errorf("changed consumed check reused old surface key")
			}
			ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err == nil || ready.descriptor != nil || ready.Completion == SurfaceCompleted {
				return fmt.Errorf("failed native check became immutable success")
			}
			dependencies, err := p.DiscoverReadDependencies(ctx, spec, nil)
			if err != nil {
				return err
			}
			if err := historyCheckDependencies(spec, PrepareResult{Dependencies: dependencies}); err != nil {
				return err
			}
		}
		// Default native wrappers continue to validate rather than accepting a raw
		// input without its checks at ordinary live entry points.
		if _, err := changeview.NodeHistory(ctx, s.SagaRoot, "urn:change-saga:test:whiteboard:checks"); err == nil {
			return fmt.Errorf("native live history validation bypassed")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Repair current metadata; the selected comparison must still retain and
	// reject the inconsistent BASE snapshot rather than substituting current.
	editHistoryCheckDiagram(t, root, "Job")
	repaired := commitServerDocumentation(t, root)
	if _, err := requirements.LoadInventory(root, "test"); err != nil {
		t.Fatal(err)
	}
	if err := ReadSelectedSnapshot(context.Background(), historyChecksSelection(root, repaired, broken), func(ctx context.Context, s SelectedSnapshot) error {
		doc := mustSelectedDocument(t, s.SagaRoot)
		p := NewSelectedHistorySurfaceProducer(s, doc, serverTemplate(t), NewSelectedCoverageSurfaceProducer(s, doc, serverTemplate(t)))
		for _, request := range []SurfaceRequest{LayersSurfaceRequest(), ChangeSurfaceRequest()} {
			spec, err := p.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			var brokenCheck bool
			for _, v := range spec.OwnedInputs.(HistorySurfaceInputs).Visuals {
				if v.ValidateRendered() != nil {
					brokenCheck = true
				}
			}
			if !brokenCheck {
				return fmt.Errorf("historical base check discarded")
			}
			ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err == nil || ready.descriptor != nil {
				return fmt.Errorf("historical base mismatch accepted")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSavedFeedbackUsesSelectedNativeRemappingAndLegalFilenames(t *testing.T) {
	f := newServerReviewFixture(t)
	ctx := context.Background()
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
	writeServerFile(t, filepath.Join(f.repo, "outdated.go"), "package queue\n\nfunc Old() string { return \"before\" }\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Source before saved threads")
	beforeCode := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	resolver, err := coderesolve.New(ctx, f.repo)
	if err != nil {
		t.Fatal(err)
	}
	anchor, err := reviewstate.AuthorCodeLine(ctx, resolver, reviewstate.Range{BaseOID: base, HeadOID: beforeCode}, "queue.go", "new", 3, 3)
	if err != nil {
		resolver.Close()
		t.Fatal(err)
	}
	outdatedAnchor, err := reviewstate.AuthorCodeLine(ctx, resolver, reviewstate.Range{BaseOID: base, HeadOID: beforeCode}, "outdated.go", "new", 3, 3)
	resolver.Close()
	if err != nil {
		t.Fatal(err)
	}
	comment, err := reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", Target: "queue/node", Body: "Keep the selected line.", CodeLine: &anchor, Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: beforeCode})
	if err != nil {
		t.Fatal(err)
	}
	outdatedComment, err := reviewstore.Comment(f.root, reviewstore.Remark{Review: "pr-7", Target: "queue/node", Body: "Saved outdated context.", CodeLine: &outdatedAnchor, Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: beforeCode})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reviewstore.Decide(f.root, reviewstore.Decision{Review: "pr-7", Slide: "queue", State: saga.ApprovalApproved, Reviewer: saga.ReviewerIdentity{Kind: "human"}, Commit: beforeCode}); err != nil {
		t.Fatal(err)
	}
	// Native filenames containing LF and CR remain selector data, never routes.
	filename := "renamed\nselected\r.go"
	serverGit(t, f.repo, "mv", "queue.go", filename)
	writeServerFile(t, filepath.Join(f.repo, filename), "// selected context\npackage queue\n\nfunc Enqueue() string { return \"postgres\" }\n")
	writeServerFile(t, filepath.Join(f.repo, "outdated.go"), "package queue\n\nfunc Old() string { return \"after\" }\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Selected moved line and saved feedback")
	selectedHead := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	states := nativeSavedReviewStates(t, f.root, f.repo)
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: selectedHead, SourceRevision: selectedHead, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: selectedHead, Exact: true}}}
	requests := []SurfaceRequest{
		ReviewLineThreadsSurfaceRequest("pr-7", FeedbackArgs{Path: filename, Base: base, Head: selectedHead, Side: "new", Line: 4, End: 4, Thread: comment.ID}),
		ReviewLineThreadsSurfaceRequest("pr-7", FeedbackArgs{Path: "outdated.go", Base: base, Head: selectedHead, Side: "new", Line: 3, End: 3, Thread: outdatedComment.ID}),
	}
	var cleanSpecs []SurfaceSpec
	var cleanResults []PrepareResult
	if err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, s SelectedSnapshot) error {
		p := NewSelectedFeedbackSurfaceProducer(s, mustSelectedDocument(t, s.SagaRoot), states...)
		for _, request := range requests {
			spec, err := p.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			ready, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			cleanSpecs = append(cleanSpecs, spec)
			cleanResults = append(cleanResults, ready)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Advance the owning branch, stage binary attrs, and keep a dirty original
	// source file. These must not control the old selected native remapping.
	writeServerFile(t, filepath.Join(f.repo, "future.txt"), "future\n")
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Future branch advancement")
	writeServerFile(t, filepath.Join(f.repo, ".gitattributes"), "*.go -diff\n")
	serverGit(t, f.repo, "add", ".gitattributes")
	writeServerFile(t, filepath.Join(f.repo, filename), "DIRTY original source\n")
	before := []string{serverGit(t, f.repo, "status", "--porcelain"), serverGit(t, f.repo, "diff", "--cached"), serverGit(t, f.repo, "diff"), serverGit(t, f.repo, "config", "--list")}

	var specs []SurfaceSpec
	var wanted reviewstate.LineThread
	if err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, s SelectedSnapshot) error {
		document := mustSelectedDocument(t, s.SagaRoot)
		native, err := coderesolve.New(ctx, s.SourceRoot)
		if err != nil {
			return err
		}
		defer native.Close()
		rng := &reviewstate.Range{BaseOID: base, HeadOID: selectedHead}
		wanted = reviewstate.ViewCodeLine(ctx, native, rng, anchor)
		if wanted.Currency != reviewstate.Current || wanted.Path != filename || wanted.Start != 4 {
			return fmt.Errorf("fixture selected native geometry: %+v", wanted)
		}
		original := reviewstate.ViewCodeLine(ctx, s.View.CodeResolver, rng, anchor)
		if original.Currency == wanted.Currency && original.Start == wanted.Start && original.Path == wanted.Path {
			return fmt.Errorf("fixture did not distinguish dirty original native attrs")
		}
		p := NewSelectedFeedbackSurfaceProducer(s, document, states...)
		report, _, err := captureSavedReviewReport(ctx, s, document, document.FindReview("pr-7"), states...)
		if err != nil {
			return err
		}
		if len(report.LineThreads) != 2 || report.LineThreads[0].Currency != wanted.Currency || report.LineThreads[0].Path != wanted.Path || report.LineThreads[0].Start != wanted.Start || report.LineThreads[1].Currency != reviewstate.Outdated {
			return fmt.Errorf("saved report used original attrs: %+v", report.LineThreads)
		}
		if len(report.Slides[0].Decisions) != 1 || report.Slides[0].Decisions[0].Currency != reviewstate.Current {
			return fmt.Errorf("decision currency bypassed selected remapping: %+v", report.Slides)
		}
		for index, request := range requests {
			spec, err := p.DescribeSurface(ctx, s.View, request)
			if err != nil {
				return err
			}
			lines := spec.OwnedInputs.(FeedbackSurfaceInputs).Lines
			if len(lines) != 1 {
				return fmt.Errorf("saved exact selection lost a thread")
			}
			wantCurrency, wantLine := reviewstate.Current, 4
			if index == 1 {
				wantCurrency, wantLine = reviewstate.Outdated, 3
			}
			if lines[0].Line.Currency != wantCurrency || lines[0].Line.Start != wantLine {
				return fmt.Errorf("saved line status/placement used original attrs")
			}
			dirty, err := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			clean := cleanResults[index]
			if spec.InputFingerprint != cleanSpecs[index].InputFingerprint || !bytes.Equal(dirty.Body, clean.Body) || dirty.MediaType != clean.MediaType || dirty.Status != clean.Status || !reflect.DeepEqual(dirty.Headers, clean.Headers) {
				return fmt.Errorf("dirty original attrs/advanced HEAD changed selected key/body/status")
			}
			specs = append(specs, spec)
		}
		var catalogued, outdatedCatalogued bool
		if err = p.EnumerateReadSurfaces(ctx, s.View, func(row CatalogSurface) error {
			args := row.Request.CanonicalArgs.(FeedbackArgs)
			if args.Path == filename && args.Thread == comment.ID && args.Line == 4 {
				catalogued = true
			}
			if args.Path == "outdated.go" && args.Thread == outdatedComment.ID && args.Line == 3 {
				outdatedCatalogued = true
			}
			return nil
		}); err != nil {
			return err
		}
		if !catalogued || !outdatedCatalogued {
			return fmt.Errorf("finite saved selection omitted LF/CR filename")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	after := []string{serverGit(t, f.repo, "status", "--porcelain"), serverGit(t, f.repo, "diff", "--cached"), serverGit(t, f.repo, "diff"), serverGit(t, f.repo, "config", "--list")}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("capture changed dirty original files/index/config")
	}
	if err = os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	for index, spec := range specs {
		ready, err := (SurfacePreparer{Producer: &FeedbackSurfaceProducer{}}).PrepareSurface(ctx, spec)
		if err != nil || !bytes.Equal(ready.Body, cleanResults[index].Body) || ready.MediaType != cleanResults[index].MediaType || ready.Status != cleanResults[index].Status || !reflect.DeepEqual(ready.Headers, cleanResults[index].Headers) {
			t.Fatalf("owned selected output changed after roots removed: %v", err)
		}
		if index == 1 && (!strings.Contains(string(ready.Body), "Outdated") || !strings.Contains(string(ready.Body), "before")) {
			t.Fatalf("outdated original source context lost: %s", ready.Body)
		}
		if strings.Contains(string(ready.Body), "DIRTY") {
			t.Fatal("dirty source replaced captured context")
		}
		assertSavedReadonly(t, string(ready.Body))
	}
}
