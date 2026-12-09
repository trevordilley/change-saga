package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func pinnedTaskFixture(t *testing.T) (serverReviewFixture, *saga.Saga, []coderef.Reference) {
	t.Helper()
	fixture := newServerReviewFixture(t)
	addServerPlan(t, fixture.root, "pins")
	addServerTask(t, fixture.root, "pins", "read", "urn:change-saga:app:story:missing")
	resolver, err := coderesolve.New(context.Background(), fixture.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	var refs []coderef.Reference
	base := strings.TrimSpace(serverGit(t, fixture.repo, "rev-parse", "main"))
	for _, location := range []coderef.Location{{Commit: fixture.head, Path: "queue.go", Start: 3, End: 3}, {Commit: fixture.head, Path: "queue.go", Start: 1, End: 3}, {Commit: base, Path: "queue.go", Start: 3, End: 3}} {
		ref, err := resolver.Author(context.Background(), location, "Exact saved evidence")
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, ref)
	}
	duplicate := refs[0]
	duplicate.Note = "Different authored note"
	refs = append(refs, duplicate)
	if err := planstore.UpdateTask(fixture.root, "pins", "read", func(task *saga.TaskManifest) error { task.Code = refs; return nil }, nil); err != nil {
		t.Fatal(err)
	}
	serverGit(t, fixture.repo, "mv", "queue.go", "moved.go")
	serverGit(t, fixture.repo, "add", ".")
	serverGit(t, fixture.repo, "commit", "-qm", "move source after saved pins")
	document, validation, err := saga.Load(fixture.root)
	if err != nil || !validation.Valid {
		t.Fatalf("load: %v %+v", err, validation)
	}
	return fixture, document, refs
}

func TestPinnedCodeTaskOwnsOldMovedEvidenceAndNativeDTO(t *testing.T) {
	fixture, document, refs := pinnedTaskFixture(t)
	producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: fixture.repo, Template: serverTemplate(t)}
	var specs []SurfaceSpec
	for index, reference := range refs {
		request := PinnedCodeSurfaceRequest("/api/task-code", PinnedCodeArgs{Plan: "pins", Task: "read", Reference: index})
		spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if err != nil {
			t.Fatal(err)
		}
		input := spec.OwnedInputs.(PinnedCodeSurfaceInputs)
		if len(input.Blobs) != 1 || input.Blobs[0].OID == "" || input.Blobs[0].Digest != fragmentcache.DigestOutput(input.Blobs[0].Bytes) {
			t.Fatalf("blob identity: %+v", input.Blobs)
		}
		captured := input.Code
		captured.Blobs = input.Blobs
		native := (&app{sourceDir: fixture.repo}).pinnedDocumentationCode(context.Background(), []requirements.Evidence{{Reference: reference}}, "task")
		if !reflect.DeepEqual(projectCapturedCode(captured), native) {
			t.Fatalf("native projection differs: %#v %#v", projectCapturedCode(captured), native)
		}
		entry := input.Code.References[0]
		if entry.Requested != reference || entry.Displayed != reference.Location() || entry.Integrity != "verified" {
			t.Fatalf("pin changed: %+v", entry)
		}
		if index != 2 && (entry.At.Location.Path != "moved.go" || entry.Resolution != "current") {
			t.Fatalf("move not resolved: %+v", entry)
		}
		if index == 2 && (!entry.Stale || entry.Resolution != "stale") {
			t.Fatalf("older changed evidence lost native stale state: %+v", entry)
		}
		var want bytes.Buffer
		task := document.FindPlan("pins").FindTask("read")
		if err := reviewTemplates.ExecuteTemplate(&want, "task-code", taskCodeView{taskCodeRow: taskCodeRows(document.FindPlan("pins"), task)[index], Title: task.Title, Target: task.Target, Commit: reference.Commit, Observed: native}); err != nil {
			t.Fatal(err)
		}
		ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(ready.Body, want.Bytes()) {
			t.Fatal("Task native handler DTO/template changed")
		}
		encoded, _ := json.Marshal(input)
		if bytes.Contains(encoded, []byte(fixture.repo)) || bytes.Contains(ready.Body, []byte(fixture.repo)) {
			t.Fatal("absolute source path escaped capture")
		}
		specs = append(specs, spec)
	}
	// Borrowed source and Saga roots are unusable after Describe. Rendering the
	// complete owned inputs still works, with no consumer Git or source lookup.
	offline := filepath.Join(t.TempDir(), "offline")
	if err := os.Rename(fixture.repo, offline); err != nil {
		t.Fatal(err)
	}
	producer.Document = nil
	producer.SourceRoot = "/unavailable"
	producer.Template = template.Must(template.New("unused").Parse("unused"))
	for _, spec := range specs {
		ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
		if err != nil || !strings.Contains(string(ready.Body), "Exact saved evidence") && !strings.Contains(string(ready.Body), "Different authored note") {
			t.Fatalf("source-free render: %v %s", err, ready.Body)
		}
	}
}

func TestPinnedCodeCaptureDeduplicatesCompleteBlobsAndSeparatesInputs(t *testing.T) {
	fixture, document, _ := pinnedTaskFixture(t)
	writeServerFile(t, filepath.Join(fixture.repo, "large.txt"), strings.Repeat("saved complete line\n", 100))
	serverGit(t, fixture.repo, "add", "large.txt")
	serverGit(t, fixture.repo, "commit", "-qm", "large whole file")
	head := strings.TrimSpace(serverGit(t, fixture.repo, "rev-parse", "HEAD"))
	resolver, err := coderesolve.New(context.Background(), fixture.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	ref, err := resolver.Author(context.Background(), coderef.Location{Commit: head, Path: "large.txt"}, "whole file")
	if err != nil {
		t.Fatal(err)
	}
	other := ref
	other.Start, other.End = 3, 4
	other.Digest, _ = coderef.DigestRange([]byte(strings.Repeat("saved complete line\n", 100)), 3, 4)
	other.Note = "selected lines"
	captured, err := captureCode(context.Background(), resolver, head, []coderef.Reference{ref, ref, other}, "record", false, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(captured.Blobs) != 1 || bytes.Count(captured.Blobs[0].Bytes, []byte("\n")) != 100 {
		t.Fatal("complete repeated bytes not shared")
	}
	projected := projectCapturedCode(captured)
	if len(projected[0].Lines) != maxTermCodeLines || projected[2].Note != "selected lines " {
		t.Fatalf("native wholefile/selection projection: %+v", projected)
	}
	input := PinnedCodeSurfaceInputs{Code: captured, Selections: &CapturedItemSelections{Selected: []CapturedCode{captured}, Containing: []CapturedCode{captured}}}
	internCapturedBlobs(&input)
	if len(input.Blobs) != 1 || len(input.Code.Blobs) != 0 || len(input.Selections.Selected[0].Blobs) != 0 {
		t.Fatal("selection repeated bytes not interned")
	}
	request := PinnedCodeSurfaceRequest("/api/reference-code", PinnedCodeArgs{Target: "urn:change-saga:app:story:code"})
	original, err := NewSurfaceSpec(request, input, narrativeRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	variants := []func(*PinnedCodeSurfaceInputs){
		func(i *PinnedCodeSurfaceInputs) { i.Code.References[0].Requested.Note = "new note" },
		func(i *PinnedCodeSurfaceInputs) { i.Code.References[0].Resolution = "stale" },
		func(i *PinnedCodeSurfaceInputs) { i.Code.References[0].Displayed.Start = 1 },
	}
	// Note, status and exact selected range are separate input dimensions.
	for _, change := range variants {
		var copy PinnedCodeSurfaceInputs
		encoded, _ := json.Marshal(input)
		_ = json.Unmarshal(encoded, &copy)
		change(&copy)
		spec, err := NewSurfaceSpec(request, copy, narrativeRenderer(), nil)
		if err != nil || spec.InputFingerprint == original.InputFingerprint {
			t.Fatal("changed code inputs collided")
		}
	}
	_ = document
}

func TestPinnedCodeMissingRequiredCommitFailsBeforeLookup(t *testing.T) {
	fixture, document, refs := pinnedTaskFixture(t)
	task := document.FindPlan("pins").FindTask("read")
	task.Code[0].Commit = strings.Repeat("a", 40)
	producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: fixture.repo}
	lookups := 0
	preparer := SurfacePreparer{Producer: producer, Cache: narrativeLookupFunc(func(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
		lookups++
		return fragmentcache.Fragment{}, false
	})}
	request := PinnedCodeSurfaceRequest("/api/task-code", PinnedCodeArgs{Plan: "pins", Task: "read"})
	if _, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request); err == nil || !strings.Contains(err.Error(), "required code commit") {
		t.Fatalf("required exact object silently substituted: %v", err)
	}
	if lookups != 0 {
		t.Fatal("lookup before capture")
	}
	producer.AllowUnavailable = true
	spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	if !pinnedInputsProvisional(spec.OwnedInputs.(PinnedCodeSurfaceInputs)) {
		t.Fatal("missing exact pin became immutable")
	}
	ready, err := producer.RenderSurface(context.Background(), spec)
	if !errors.Is(err, ErrPinnedCodeProvisional) || ready.Completion != SurfaceFailed || !strings.Contains(string(ready.Body), "could not be read from this checkout") {
		t.Fatalf("native missing diagnostic lost: %v %s", err, ready.Body)
	}
	task.Code[0] = refs[0]
	producer.AllowUnavailable = false
	// Missing file at an available exact commit is an authored diagnostic, rather
	// than an unavailable repository/commit or an invented HEAD substitution.
	task.Code[0].Path = "absent.go"
	spec, err = producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	ready, err = producer.RenderSurface(context.Background(), spec)
	if err != nil || !strings.Contains(string(ready.Body), "absent.go") {
		t.Fatalf("missing authored source diagnostic: %v", err)
	}
}

func TestPinnedCodeCatalogIncrementalAndCacheHitSkipsProjection(t *testing.T) {
	fixture, document, _ := pinnedTaskFixture(t)
	producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: fixture.repo, Template: serverTemplate(t)}
	stop := errors.New("bounded stop")
	calls := 0
	err := producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(CatalogSurface) error { calls++; return stop })
	if !errors.Is(err, stop) || calls != 1 {
		t.Fatalf("not incremental: %d %v", calls, err)
	}
	var requests []SurfaceRequest
	err = producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error { requests = append(requests, surface.Request); return nil })
	if err != nil {
		t.Fatal(err)
	}
	tasks := 0
	for _, request := range requests {
		if request.LogicalPath == "/api/task-code" {
			tasks++
		}
	}
	if tasks != 4 {
		t.Fatalf("task catalog omitted authored pins: %d", tasks)
	}
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: document.Root})
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Producer: producer, Store: cache}
	selected := PinnedCodeSurfaceRequest("/api/task-code", PinnedCodeArgs{Plan: "pins", Task: "read"})
	renders, discovers := 0, 0
	counted := pinnedCountingProducer{PinnedCodeSurfaceProducer: producer, renders: &renders, discovers: &discovers}
	preparer.Producer = counted
	spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, selected)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	key, err := surfaceContext("pinned").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = preparer.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	// This template cannot render native reference-code; successful repeated demand
	// must come from the shared cache after the inputs are captured again.
	producer.Template = template.Must(template.New("empty").Parse("unused"))
	counted.PinnedCodeSurfaceProducer = producer
	preparer.Producer = counted
	again, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, selected)
	if err != nil {
		t.Fatal(err)
	}
	hit, err := preparer.PrepareSurface(context.Background(), again)
	if err != nil || !bytes.Equal(hit.Body, ready.Body) {
		t.Fatalf("shared hit rendered again: %v", err)
	}
	if renders != 1 || discovers != 2 {
		t.Fatalf("hit must skip render and discover reads: render=%d discover=%d", renders, discovers)
	}
	if !reflect.DeepEqual(hit.Dependencies, ready.Dependencies) {
		t.Fatal("hit omitted finite read dependencies")
	}
	// Capture cancellation never admits lookup/render.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = preparer.DescribeSurface(canceled, CapturedViewContext{}, selected); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type pinnedCountingProducer struct {
	PinnedCodeSurfaceProducer
	renders, discovers *int
}

func (p pinnedCountingProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	*p.renders++
	if *p.renders > 1 {
		return SurfaceResponse{}, errors.New("cache hit rendered")
	}
	return p.PinnedCodeSurfaceProducer.RenderSurface(ctx, spec)
}
func (p pinnedCountingProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, body []byte) ([]SurfaceRequest, error) {
	*p.discovers++
	return p.PinnedCodeSurfaceProducer.DiscoverReadDependencies(ctx, spec, body)
}

func TestPinnedCodeSelectedSnapshotRetainsOriginalResolverAndNormalKey(t *testing.T) {
	fixture, document, _ := pinnedTaskFixture(t)
	writeServerFile(t, filepath.Join(fixture.repo, "moved.go"), "// moved context\npackage queue\n\nfunc Enqueue() string { return \"postgres\" }\n")
	serverGit(t, fixture.repo, "commit", "-am", "add source context after pin")
	selectedCommit := strings.TrimSpace(serverGit(t, fixture.repo, "rev-parse", "HEAD"))
	request := PinnedCodeSurfaceRequest("/api/task-code", PinnedCodeArgs{Plan: "pins", Task: "read"})
	producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: fixture.repo}
	ordinary, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	selection := SnapshotSelection{SagaRoot: fixture.root, SagaRevision: selectedCommit, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}}
	var spec SurfaceSpec
	var borrowedRoot string
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		borrowedRoot = selected.SourceRoot
		doc, validation, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil || !validation.Valid {
			return fmt.Errorf("selected narrative: %v %+v", err, validation)
		}
		captured := PinnedCodeSurfaceProducer{Document: doc, SourceRoot: selected.SourceRoot}
		// Future mutable source contents and HEAD must not replace selected objects.
		writeServerFile(t, filepath.Join(fixture.repo, "moved.go"), "DIRTY owning checkout\n")
		writeServerFile(t, filepath.Join(fixture.repo, ".gitattributes"), "*.go -diff\n")
		spec, err = captured.DescribeSurface(ctx, selected.View, request)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if ordinary.InputFingerprint != spec.InputFingerprint {
		t.Fatal("selected exact capture cannot reuse normal cache key")
	}
	if _, err = os.Stat(borrowedRoot); !os.IsNotExist(err) {
		t.Fatalf("borrowed source root survived: %v", err)
	}
	ready, err := (SurfacePreparer{Producer: PinnedCodeSurfaceProducer{}}).PrepareSurface(context.Background(), spec)
	if err != nil || !strings.Contains(string(ready.Body), "postgres") || strings.Contains(string(ready.Body), "DIRTY") {
		t.Fatalf("owned render after capture close: %v %s", err, ready.Body)
	}
	encoded, _ := json.Marshal(spec.OwnedInputs)
	if bytes.Contains(encoded, []byte(borrowedRoot)) || bytes.Contains(ready.Body, []byte(borrowedRoot)) {
		t.Fatal("temporary source locator leaked")
	}
}

func TestPinnedCodeDiagramAndWhiteboardPanelsMatchNativeAndOwnBytes(t *testing.T) {
	root, repo, pins := dataModelFixture(t)
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("load: %v %+v", err, validation)
	}
	producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: repo, Template: serverTemplate(t)}
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	pin := pins["reporting"]
	revision := inventory.Pinned(pin)
	scope := diagramERDEvidence(inventory, revision)
	var evidence []requirements.Evidence
	for _, group := range scope.Groups {
		evidence = append(evidence, requirements.Evidence{Reference: group.reference})
	}
	native := (&app{sourceDir: repo}).pinnedDocumentationCode(context.Background(), evidence, "data model member")
	for index := range scope.Groups {
		scope.Groups[index].Code = native[index : index+1]
	}
	expected := diagramAnnotationCodeView{targetCodeView: targetCodeView{DOMID: domID(pin.Revision + ":relationship:"), Target: pin.Target, Title: revision.Name, ReferenceCount: len(scope.Groups)}, Scope: scope}
	var want bytes.Buffer
	if err := producer.Template.ExecuteTemplate(&want, "diagram-annotation-code", expected); err != nil {
		t.Fatal(err)
	}
	request := PinnedCodeSurfaceRequest("/api/diagram-annotation", PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision, Panel: "code"})
	spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
	if err != nil || !bytes.Equal(want.Bytes(), result.Body) {
		t.Fatalf("ERD code panel differs from native DTO: %v", err)
	}
	if len(spec.OwnedInputs.(PinnedCodeSurfaceInputs).Blobs) != 1 {
		t.Fatal("ERD repeated evidence did not share blob")
	}
	// A separately authored board owner has the same native code drawer, without
	// adding a synthetic Item to the Saga or changing definition evidence.
	doc := diagram.Document{Version: 1, Width: 800, Height: 500, Elements: []diagram.Element{{ID: "saved", Kind: "node", Shape: "rect", X: 20, Y: 20, Width: 300, Height: 100, Style: "normal", Label: "Exact board source", Evidence: []coderef.Reference{evidence[0].Reference}}}}
	board, err := requirements.PublishWhiteboard(context.Background(), root, "test", "pinned", "", "", "Pinned", doc)
	if err != nil {
		t.Fatal(err)
	}
	boardRequest := PinnedCodeSurfaceRequest("/api/whiteboard-element", PinnedCodeArgs{Board: "pinned", ContentDigest: whiteboardContentDigest(*board), Element: "saved", Panel: "code"})
	boardSpec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, boardRequest)
	if err != nil {
		t.Fatal(err)
	}
	boardResult, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), boardSpec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(boardResult.Body, []byte("Exact board source")) || !bytes.Contains(boardResult.Body, []byte(evidence[0].Reference.Location().String())) {
		t.Fatal("board label or exact evidence lost")
	}
	// Incremental catalog includes both native lazy panel routes.
	paths := map[string]int{}
	directBoardOwner := false
	if err := producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		paths[surface.Request.LogicalPath]++
		if surface.Request.LogicalPath == "/api/reference-code" && surface.Request.CanonicalArgs.(PinnedCodeArgs).Target == requirements.WhiteboardElementTarget("test", "pinned", "saved") {
			directBoardOwner = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !directBoardOwner || paths["/api/diagram-annotation"] == 0 || paths["/api/whiteboard-element"] != 1 {
		t.Fatalf("missing native code panels: %+v", paths)
	}
	offline := filepath.Join(t.TempDir(), "offline")
	if err := os.Rename(repo, offline); err != nil {
		t.Fatal(err)
	}
	producer.Document = nil
	producer.SourceRoot = "/not-a-repository"
	for _, owned := range []SurfaceSpec{spec, boardSpec} {
		if _, err := producer.RenderSurface(context.Background(), owned); err != nil {
			t.Fatalf("panel requires live Git: %v", err)
		}
	}
}

func TestPinnedCodeNarrativeMetadataCatalogAndBothDiffSides(t *testing.T) {
	fixture, _, refs := pinnedTaskFixture(t)
	directory := filepath.Join(serverFeatureDir(fixture.root), "story.fragment")
	writeServerFile(t, filepath.Join(directory, "fragment.json"), `{"version":2,"id":"story","title":"Exact source","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(directory, "content.md"), "The source owner.\n")
	writeServerJSON(t, filepath.Join(directory, saga.CodeDirName, "source.json"), saga.CodeFile{Version: saga.CurrentVersion, References: []coderef.Reference{refs[0], refs[2]}})
	document, validation, err := saga.LoadNarrative(fixture.root)
	if err != nil || !validation.Valid {
		t.Fatalf("narrative: %v %+v", err, validation)
	}
	target := saga.FragmentTarget("app", "story")
	fragment := findFragmentByTarget(document, target)
	if fragment == nil || !fragment.HasCode || len(fragment.Code) != 0 {
		t.Fatal("fixture must exercise metadata-only authored evidence")
	}
	producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: fixture.repo, Range: gitdiff.Range{Against: "main", Head: fixture.head}, Template: serverTemplate(t)}
	var referenceFound, targetFound bool
	if err := producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		args := surface.Request.CanonicalArgs.(PinnedCodeArgs)
		if args.Target == target {
			referenceFound = referenceFound || surface.Request.LogicalPath == "/api/reference-code"
			targetFound = targetFound || surface.Request.LogicalPath == "/api/target-code"
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !referenceFound || !targetFound {
		t.Fatal("metadata-only native owners omitted from catalog")
	}
	refSpec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, PinnedCodeSurfaceRequest("/api/reference-code", PinnedCodeArgs{Target: target}))
	if err != nil {
		t.Fatal(err)
	}
	if len(refSpec.OwnedInputs.(PinnedCodeSurfaceInputs).Code.References) != 2 {
		t.Fatal("reference owner did not load exact native evidence")
	}
	spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, PinnedCodeSurfaceRequest("/api/target-code", PinnedCodeArgs{Target: target}))
	if err != nil {
		t.Fatal(err)
	}
	input := spec.OwnedInputs.(PinnedCodeSurfaceInputs)
	sides := map[string]bool{}
	for _, atom := range input.Comparison.Matched {
		sides[atom.Side] = true
	}
	if !sides["old"] || !sides["new"] {
		t.Fatalf("lost old/new exact selections: %+v", input.Comparison.Matched)
	}
	a := &app{root: fixture.root, sourceDir: fixture.repo, rng: producer.Range}
	selected, err := a.selectTargetCode(context.Background(), document, target, "")
	if err != nil {
		t.Fatal(err)
	}
	attached := makeAttachedCodeView(input.Title, target, selected.matched, selected.changes.Atoms, selected.evidence)
	var want bytes.Buffer
	if err := producer.Template.ExecuteTemplate(&want, "target-code", targetCodeView{DOMID: domID(target), Target: target, Title: input.Title, ChangeCount: attached.ChangeCount, Attached: attached}); err != nil {
		t.Fatal(err)
	}
	ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
	if err != nil || !bytes.Equal(ready.Body, want.Bytes()) {
		t.Fatalf("native attached-code summary changed: %v", err)
	}
}

func TestPinnedCodeSelectionsPreserveIndependentNativeStatusAndDiagnostics(t *testing.T) {
	root, repo := termSaga(t)
	resolver, err := coderesolve.New(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	commit := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	containing, err := resolver.Author(context.Background(), coderef.Location{Commit: commit, Path: "kinds.go", Start: 4, End: 8}, "Containing declaration")
	if err != nil {
		t.Fatal(err)
	}
	selected, err := resolver.Author(context.Background(), coderef.Location{Commit: commit, Path: "kinds.go", Start: 6, End: 6}, "Selected declaration")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.AdoptInventoryFormat(root, "test", 2); err != nil {
		t.Fatal(err)
	}
	definition := requirements.TechnicalDefinition{Name: "Kinds", Explanation: "The kinds declaration.", Intent: requirements.IntentProposed, Baseline: requirements.BaselineNone, Code: []requirements.Evidence{{ID: "declaration", Reference: containing}}}
	manifest, err := saga.ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	written, err := requirements.WriteTechnicalRevision(context.Background(), root, "test", requirements.TechnicalWrite{Kind: "component", ID: "kinds", Create: true, Definition: definition, Repository: manifest.Source.Repository, Resolver: resolver})
	if err != nil {
		t.Fatal(err)
	}
	pin := saga.DocumentationLink{Target: written.URN, Revision: written.ContentDigest}
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	item := &saga.Item{ItemManifest: saga.ItemManifest{ID: "saved", Label: "Exact subset", Documentation: &pin, Selections: []saga.ItemSelection{{ID: "subset", Path: []saga.DocumentationLink{pin}, Evidence: "declaration", Code: selected}}}, Target: "urn:change-saga:test:whiteboard:architecture:element:saved"}
	// The containing reference changes while the selected bytes remain exact.
	lines := strings.Split(serverKinds, "\n")
	lines[7] += " // later containing change"
	writeServerFile(t, filepath.Join(repo, "kinds.go"), strings.Join(lines, "\n"))
	serverGit(t, repo, "add", "kinds.go")
	serverGit(t, repo, "commit", "-qm", "change containing evidence")
	producer := PinnedCodeSurfaceProducer{SourceRoot: repo, Template: serverTemplate(t)}
	captured, err := producer.captureSelectionsForItem(context.Background(), CapturedViewContext{}, inventory, pin, item)
	if err != nil {
		t.Fatal(err)
	}
	view := projectCapturedSelections(*captured)
	if len(view.Selections) != 1 || !view.Selections[0].ContainingStale || view.Selections[0].Selected[0].Stale || view.Selections[0].Integrity != "matches" || view.Selections[0].ProblemCode != "" {
		t.Fatalf("native independent statuses collapsed: %+v", view.Selections)
	}
	// A missing declared evidence path must preserve the actual selected bytes
	// and diagnostic instead of hiding the selection or substituting new code.
	item.Selections[0].Evidence = "no-longer-present"
	broken, err := producer.captureSelectionsForItem(context.Background(), CapturedViewContext{}, inventory, pin, item)
	if err != nil {
		t.Fatal(err)
	}
	brokenView := projectCapturedSelections(*broken)
	if brokenView.Selections[0].ProblemCode == "" || len(brokenView.Selections[0].Selected[0].Lines) == 0 || brokenView.Selections[0].Integrity != "matches" {
		t.Fatalf("missing evidence path masked native content: %+v", brokenView)
	}
	request := PinnedCodeSurfaceRequest("/api/documentation", PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision, Item: item.Target})
	inputs := PinnedCodeSurfaceInputs{Selections: captured}
	internCapturedBlobs(&inputs)
	original, err := NewSurfaceSpec(request, inputs, narrativeRenderer(), nil)
	if err != nil {
		t.Fatal(err)
	}
	changed := PinnedCodeSurfaceInputs{Selections: broken}
	internCapturedBlobs(&changed)
	diagnostic, err := NewSurfaceSpec(request, changed, narrativeRenderer(), nil)
	if err != nil || diagnostic.InputFingerprint == original.InputFingerprint {
		t.Fatal("changed native diagnostic collided")
	}
	ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), diagnostic)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"This selection does not resolve", "Selected declaration", "Selected lines at their commit: matches", "Nothing was substituted"} {
		if !bytes.Contains(ready.Body, []byte(want)) {
			t.Fatalf("lost selection diagnostic %q: %s", want, ready.Body)
		}
	}
}

func TestPinnedCodeForegroundDeliveryDoesNotWaitForPersistence(t *testing.T) {
	fixture, document, _ := pinnedTaskFixture(t)
	response := &narrativeResponse{header: http.Header{}}
	started := make(chan fragmentcache.Descriptor, 1)
	owner := newFragmentPersistence(context.Background(), document.Root, func(ctx context.Context, _ fragmentcache.ContextKey, descriptor fragmentcache.Descriptor, body []byte) error {
		response.mutex.Lock()
		events := append([]string(nil), response.events...)
		response.mutex.Unlock()
		if len(events) < 2 || events[0] != "write" || events[1] != "flush" {
			t.Errorf("pinned code persistence preceded foreground delivery: %v", events)
		}
		if descriptor.Output != fragmentcache.DigestOutput(body) {
			t.Error("descriptor does not describe delivered body bytes")
		}
		started <- descriptor
		<-ctx.Done()
		return ctx.Err()
	}, 1, nil)
	defer owner.stop()
	application := &app{root: document.Root, sourceDir: fixture.repo, template: serverTemplate(t), fragmentPersistence: owner}
	request := httptest.NewRequest(http.MethodGet, "/api/task-code", nil)
	args := PinnedCodeArgs{Plan: "pins", Task: "read"}
	application.writePinnedCode(response, request, document, args)
	descriptor := waitNarrative(t, started)
	if descriptor.Surface.Representation != string(RepresentationInspector) {
		t.Fatal("pinned code bypassed shared surface descriptor")
	}
	application.writePinnedCode(response, request, document, args)
	if len(owner.queue) != 1 {
		t.Fatal("fixture did not fill writer queue")
	}
	done := make(chan struct{})
	go func() { defer close(done); application.writePinnedCode(response, request, document, args) }()
	waitNarrative(t, done)
	if len(owner.queue) != 1 {
		t.Fatal("full queue did not drop optional publication")
	}
}

func TestPinnedCodeDocumentationDependenciesSurviveCacheHit(t *testing.T) {
	root, repo, pins := dataModelFixture(t)
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("load: %v %+v", err, validation)
	}
	producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: root, Template: serverTemplate(t)}
	pin := pins["report"]
	request := PinnedCodeSurfaceRequest("/api/documentation", PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision})
	cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Producer: producer, Store: cache}
	spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(ready.Dependencies) == 0 {
		t.Fatal("definition's exact lazy relationship panel omitted")
	}
	for _, dependency := range ready.Dependencies {
		if dependency.Kind == SurfaceAsset {
			if _, ok := dependency.CanonicalArgs.(AssetArgs); !ok {
				t.Fatal("visual check lost typed asset identity")
			}
			continue
		}
		args, ok := dependency.CanonicalArgs.(PinnedCodeArgs)
		if !ok || dependency.Kind != SurfacePinnedCode || args.Target != pin.Target || args.ContentDigest != pin.Revision || args.Relationship == "" {
			t.Fatalf("dependency lost typed saved selection: %+v", dependency)
		}
	}
	key, err := surfaceContext("documentation").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := preparer.EnsurePersist(context.Background(), key, ready); err != nil {
		t.Fatal(err)
	}
	producer.Template = template.Must(template.New("missing-documentation-code").Parse("cannot render"))
	preparer.Producer = producer
	again, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	hit, err := preparer.PrepareSurface(context.Background(), again)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(hit.Body, ready.Body) || !reflect.DeepEqual(hit.Dependencies, ready.Dependencies) {
		t.Fatal("cache hit lost exact code bytes or lazy requests")
	}
	_ = repo
}

func TestPinnedCodeUnrelatedSourceCommitReusesNativeProjectionAndStrictLiveKey(t *testing.T) {
	for _, family := range []string{"task", "direct-item"} {
		t.Run(family, func(t *testing.T) {
			fixture, document, _ := pinnedTaskFixture(t)
			request := PinnedCodeSurfaceRequest("/api/task-code", PinnedCodeArgs{Plan: "pins", Task: "read"})
			if family == "direct-item" {
				target := saga.ReviewItemTarget("app", "pr-7", "queue", "node")
				item := findItem(document, target)
				if item == nil || item.Documentation != nil || len(item.Selections) != 0 {
					t.Fatal("fixture must have direct Item evidence without a definition pin")
				}
				request = PinnedCodeSurfaceRequest("/api/reference-code", PinnedCodeArgs{Target: target})
				found := false
				producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: fixture.repo}
				if err := producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
					if surface.Request.LogicalPath == request.LogicalPath && surface.Request.CanonicalArgs == request.CanonicalArgs {
						found = true
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				if !found {
					t.Fatal("direct Item evidence omitted without Documentation pin")
				}
				application := &app{root: fixture.root, sourceDir: fixture.repo, template: serverTemplate(t)}
				response := httptest.NewRecorder()
				application.referenceCodePage(response, httptest.NewRequest(http.MethodGet, "/api/reference-code?target="+target, nil))
				if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "postgres") {
					t.Fatalf("metadata-only direct Item drawer is not reachable: %d %s", response.Code, response.Body.String())
				}
			}
			producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: fixture.repo, Template: serverTemplate(t)}
			strict, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			live := producer
			live.AllowUnavailable = true
			liveSpec, err := live.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			if liveSpec.InputFingerprint != strict.InputFingerprint {
				t.Fatal("successful strict/live policy split the normal drawer key")
			}
			cache, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: fixture.root})
			if err != nil {
				t.Fatal(err)
			}
			renders, discovers, hits := 0, 0, 0
			counted := pinnedCountingProducer{PinnedCodeSurfaceProducer: producer, renders: &renders, discovers: &discovers}
			preparer := SurfacePreparer{Producer: counted, Store: cache, Cache: narrativeLookupFunc(func(key fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
				value, found := cache.Lookup(key, surface, renderer)
				if found {
					hits++
				}
				return value, found
			})}
			ready, err := preparer.PrepareSurface(context.Background(), strict)
			if err != nil {
				t.Fatal(err)
			}
			key, err := surfaceContext("unrelated-source").Key()
			if err != nil {
				t.Fatal(err)
			}
			if _, err = preparer.EnsurePersist(context.Background(), key, ready); err != nil {
				t.Fatal(err)
			}
			writeServerFile(t, filepath.Join(fixture.repo, "unrelated.txt"), "unrelated source change\n")
			serverGit(t, fixture.repo, "add", "unrelated.txt")
			serverGit(t, fixture.repo, "commit", "-qm", "unrelated source commit")
			changed, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			before := strict.OwnedInputs.(PinnedCodeSurfaceInputs)
			after := changed.OwnedInputs.(PinnedCodeSurfaceInputs)
			if before.Code.ViewCommit == after.Code.ViewCommit || before.Code.References[0].At.Location.Commit == after.Code.References[0].At.Location.Commit {
				t.Fatal("fixture did not advance actual captured source provenance")
			}
			if changed.InputFingerprint != strict.InputFingerprint {
				t.Fatal("unrelated source commit invalidated identical native drawer inputs")
			}
			hit, err := preparer.PrepareSurface(context.Background(), changed)
			if err != nil {
				t.Fatal(err)
			}
			if hits != 1 || renders != 1 || discovers != 2 || !bytes.Equal(hit.Body, ready.Body) {
				t.Fatalf("unchanged drawer did extra code/template projection: hits=%d renders=%d discovers=%d", hits, renders, discovers)
			}
			// A source OID present in a native stale reason remains byte-affecting.
			writeServerFile(t, filepath.Join(fixture.repo, "moved.go"), "package queue\n\nfunc Enqueue() string { return \"redis\" }\n")
			serverGit(t, fixture.repo, "add", "moved.go")
			serverGit(t, fixture.repo, "commit", "-qm", "change referenced bytes")
			stale, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			if stale.InputFingerprint == strict.InputFingerprint || !stale.OwnedInputs.(PinnedCodeSurfaceInputs).Code.References[0].Stale {
				t.Fatal("native stale status/reason omitted from key")
			}
			writeServerFile(t, filepath.Join(fixture.repo, "unrelated.txt"), "another unrelated source change\n")
			serverGit(t, fixture.repo, "add", "unrelated.txt")
			serverGit(t, fixture.repo, "commit", "-qm", "new source view for stale diagnostic")
			staleLater, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			if staleLater.OwnedInputs.(PinnedCodeSurfaceInputs).Code.References[0].Note == stale.OwnedInputs.(PinnedCodeSurfaceInputs).Code.References[0].Note || staleLater.InputFingerprint == stale.InputFingerprint {
				t.Fatal("source OID genuinely rendered in stale reason was dropped")
			}
		})
	}
}

func TestPinnedCodeOnboardingItemsParticipateInSemanticClosure(t *testing.T) {
	root, repo, pins := dataModelFixture(t)
	deckTarget := saga.DeckTarget("test", "welcome")
	slideTarget := saga.SlideTarget("test", "tour")
	target := saga.ItemTarget("test", "tour", "entry")
	bundle := filepath.Join(root, "___onboarding", "welcome"+saga.EmbeddedDeckSuffix)
	deckFile, _ := saga.FlatDeckFilename(deckTarget, 0)
	slideFile, _ := saga.FlatSlideFilename(deckTarget, slideTarget, 0)
	asset, _ := saga.FlatSlideAssetFilename(slideFile, ".svg")
	itemFile, _ := saga.FlatItemFilename(slideTarget, target, 0)
	writeServerJSON(t, filepath.Join(bundle, deckFile), saga.DeckManifest{Version: saga.DeckRecordVersion, ID: "welcome", Title: "Welcome", Role: saga.DeckRoleOnboarding, Objective: "Orient the reader."})
	writeServerJSON(t, filepath.Join(bundle, slideFile), saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "tour", DeckID: "welcome", Title: "Tour", Intent: "explain", Layout: "diagram", MediaType: "image/svg+xml", Entrypoint: asset, Takeaway: "Read the existing definitions.", ReadingOrder: []string{"entry"}})
	writeServerFile(t, filepath.Join(bundle, asset), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 200"><rect id="entry" width="200" height="100"/></svg>`)
	writeServerJSON(t, filepath.Join(bundle, itemFile), saga.ItemManifest{Version: saga.DeckRecordVersion, ID: "entry", SlideID: "tour", Kind: "node", Label: "Entry", Description: "Open the record.", Record: "urn:change-saga:test:feature:core", Selector: saga.LandmarkSelector{Type: "element", ElementID: "entry"}})
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("valid authored onboarding: %v %+v", err, validation)
	}
	if len(document.Onboarding) != 1 {
		t.Fatal("fixture did not load the separate onboarding field")
	}
	var item *saga.Item
	for _, candidate := range allCodeItems(document) {
		if candidate.Target == target {
			item = candidate
		}
	}
	if item == nil || findItem(document, target) != item {
		t.Fatal("authored onboarding Item omitted from shared Item lookup")
	}
	producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: repo, Template: serverTemplate(t)}
	if err := producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(CatalogSurface) error { return nil }); err != nil {
		t.Fatal(err)
	}
	// Current on-disk onboarding admission forbids documentation/evidence. This
	// semantic unit fixture exercises the shared traversal independently of that
	// validator; no invalid content is written or admitted as a native Saga.
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	pin := pins["report"]
	revision := inventory.Pinned(pin)
	if revision == nil || len(revision.Code) == 0 {
		t.Fatal("fixture has no exact selected evidence")
	}
	evidence := revision.Code[0]
	item.Documentation = &pin
	item.Selections = []saga.ItemSelection{{ID: "subset", Path: []saga.DocumentationLink{pin}, Evidence: evidence.ID, Code: evidence.Reference}}
	expected := PinnedCodeSurfaceRequest("/api/documentation", PinnedCodeArgs{Target: pin.Target, ContentDigest: pin.Revision, Item: target})
	found := false
	if err := producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		if surface.Request.LogicalPath == expected.LogicalPath && surface.Request.CanonicalArgs == expected.CanonicalArgs {
			found = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("onboarding documentation/selection closure omitted")
	}
	spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, expected)
	if err != nil {
		t.Fatal(err)
	}
	input := spec.OwnedInputs.(PinnedCodeSurfaceInputs)
	if input.Selections == nil || input.Selections.View.Item != target || len(input.Selections.Selected) != 1 {
		t.Fatal("onboarding selection was not captured")
	}
	ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(ready.Body, []byte(`data-item-selections="`+target+`"`)) {
		t.Fatal("onboarding semantic selection missing from native projection")
	}
}

func TestPinnedCodeArchivedBoardDeepLinkRetainsExactCodeSurface(t *testing.T) {
	root, repo, pins := dataModelFixture(t)
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	ref := inventory.Pinned(pins["report"]).Code[0].Reference
	drawing := diagram.Document{Version: 1, Width: 800, Height: 500, Elements: []diagram.Element{{ID: "owner", Kind: "node", Shape: "rect", X: 20, Y: 20, Width: 300, Height: 100, Style: "normal", Label: "Archived source owner", Evidence: []coderef.Reference{ref}}}}
	board, err := requirements.PublishWhiteboard(context.Background(), root, "test", "saved-code", "", "", "Saved code", drawing)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.UpdateWhiteboardMetadata(context.Background(), root, "test", requirements.WhiteboardMetadataWrite{Operation: "archive", ID: "saved-code"}); err != nil {
		t.Fatal(err)
	}
	metadata, err := requirements.LoadWhiteboardMetadata(root, "test")
	if err != nil || !metadata.Boards["saved-code"].Archived {
		t.Fatalf("fixture not archived: %v", err)
	}
	application := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	mux := newMux(application)
	status, body := technicalGet(t, mux, "/technical/whiteboards/saved-code")
	if status != http.StatusOK || !strings.Contains(body, "Archived source owner") {
		t.Fatalf("native archived deep link not readable: %d %s", status, body)
	}
	digest := whiteboardContentDigest(*board)
	path := "/api/whiteboard-element?board=saved-code&content_digest=" + digest + "&element=owner&panel=code"
	status, native := technicalGet(t, mux, path)
	if status != http.StatusOK || !strings.Contains(native, ref.Location().String()) {
		t.Fatalf("native archived code panel not readable: %d %s", status, native)
	}
	document, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("load: %v %+v", err, validation)
	}
	producer := PinnedCodeSurfaceProducer{Document: document, SourceRoot: repo, Template: serverTemplate(t)}
	request := PinnedCodeSurfaceRequest("/api/whiteboard-element", PinnedCodeArgs{Board: "saved-code", ContentDigest: digest, Element: "owner", Panel: "code"})
	found := false
	if err := producer.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		if surface.Request.LogicalPath == request.LogicalPath && surface.Request.CanonicalArgs == request.CanonicalArgs {
			found = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("archived board code surface omitted despite native deep link")
	}
	spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if string(ready.Body) != native {
		t.Fatal("prepared archived code differs from exact native panel")
	}
}
