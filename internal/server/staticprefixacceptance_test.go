package server

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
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
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

// The ordinary writers make one combined committed document. No native body is
// rewritten and no ready/open/merged review state is fabricated by the test.
func staticPrefixAcceptanceFixture(t *testing.T) savedSurfaceFixture {
	t.Helper()
	f := savedHistoryFixture(t)
	documentTheFixture(t, f.serverReviewFixture)
	var source strings.Builder
	source.WriteString("package queue\n\nfunc Enqueue() string { return \"updated\" }\n")
	for n := range 430 {
		fmt.Fprintf(&source, "// native prefix line %03d\n", n)
	}
	writeServerFile(t, filepath.Join(f.repo, "queue.go"), source.String())
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Bounded prefix acceptance source")
	sourceCommit := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	inventory, err := testfixture.WriteInventoryFixture(t.Context(), f.root, f.repo)
	if err != nil {
		t.Fatal(err)
	}

	addServerPlan(t, f.root, "reading")
	for _, phase := range []saga.PlanPhase{{ID: "read", Title: "Read"}, {ID: "human", Title: "Person review", Checkpoint: &saga.PlanCheckpoint{}}} {
		if err := planstore.AddPhase(f.root, "reading", phase, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := planstore.AddTask(f.root, "reading", saga.TaskManifest{ID: "inspect", Title: "Inspect saved evidence", Phase: "read", Story: "urn:change-saga:app:story:place-an-order"}, nil, "# Saved Task essay\n\nRead **exact evidence**, then ask a person to judge it."); err != nil {
		t.Fatal(err)
	}
	resolver, err := coderesolve.New(t.Context(), f.repo)
	if err != nil {
		t.Fatal(err)
	}
	reference, err := resolver.Author(t.Context(), coderef.Location{Commit: sourceCommit, Path: "queue.go", Start: 3, End: 3}, "Exact saved queue declaration")
	resolver.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := planstore.UpdateTask(f.root, "reading", "inspect", func(task *saga.TaskManifest) error { task.Code = []coderef.Reference{reference}; return nil }, nil); err != nil {
		t.Fatal(err)
	}
	plan := mustReviewDocument(t, f.root).FindPlan("reading")
	model := diagram.New()
	model.Elements = []diagram.Element{{ID: "account", Kind: "node", Shape: "rect", Label: "Account", Width: 240, Height: 100, Style: "normal"}}
	plan.DataModel = &saga.PlanDataModel{Summary: "Reading does not change stored relationships.", Changes: []saga.PlanDataRelationChange{}, Diagram: &model}
	plan.Assumptions = &saga.PlanAssumptions{HumanInput: "Fixture author supplies these test premises; this is not a production checkpoint.", Initial: []saga.PlanAssumption{{ID: "read", Title: "Read exact saved material", Statement: "Saved evidence remains readable without a source checkout.", Check: "Read it on a static host", IfFalse: "Repair the exporter", Tasks: []string{"inspect"}, Status: "unverified"}}, Outcome: []saga.PlanAssumption{{ID: "person", Title: "Person judges publication", Statement: "Task completion does not pass the person review.", Check: "Person review", IfFalse: "Keep the checkpoint held", Status: "unverified"}}}
	writeServerJSON(t, filepath.Join(plan.Directory, saga.PlanManifestName), plan.PlanManifest)
	deck := plan.Deck
	deck.Overview = &saga.DeckOverview{Body: "# Read the selected Plan\n\n![Saved walkthrough](slide:flow)\n\nThe person checkpoint remains held."}
	deckName, _ := saga.FlatDeckFilename(deck.Target, 0)
	writeServerJSON(t, filepath.Join(deck.Directory, deckName), deck.DeckManifest)
	slideTarget := saga.PlanSlideTarget("app", "reading", "flow")
	slideName, _ := saga.FlatSlideFilename(deck.Target, slideTarget, 0)
	asset, _ := saga.FlatSlideAssetFilename(slideName, ".svg")
	writeServerJSON(t, filepath.Join(deck.Directory, slideName), saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "flow", DeckID: "reading", Title: "Read evidence", Intent: "explain", Layout: "diagram", MediaType: "image/svg+xml", Entrypoint: asset, Takeaway: "Keep human judgment visible.", ReadingOrder: []string{"inspect"}})
	writeServerFile(t, filepath.Join(deck.Directory, asset), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 120"><rect id="inspect" width="240" height="100" fill="var(--ink)"/></svg>`)
	itemName, _ := saga.FlatItemFilename(slideTarget, saga.PlanItemTarget("app", "reading", "flow", "inspect"), 0)
	writeServerJSON(t, filepath.Join(deck.Directory, itemName), saga.ItemManifest{Version: saga.DeckRecordVersion, ID: "inspect", SlideID: "flow", Kind: "node", Label: "Inspect saved evidence", Description: "Read the saved Task and its exact source pin.", Record: saga.TaskTarget("app", "reading", "inspect"), Selector: saga.LandmarkSelector{Type: "element", ElementID: "inspect"}})

	// This exact authored pin forces native source-row continuation (200/200/33).
	fragment := filepath.Join(serverFeatureDir(f.root), "bounded.fragment")
	writeServerFile(t, filepath.Join(fragment, "fragment.json"), `{"version":2,"id":"bounded","title":"Bounded source evidence","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(fragment, "content.md"), "Read all saved source rows.\n")
	writeServerFile(t, filepath.Join(fragment, saga.CodeDirName, "queue.json"), codeRecordJSON(t, f.repo, [2]string{(coderef.Location{Commit: sourceCommit, Path: "queue.go", Start: 1, End: 433}).String(), "All 433 native rows."}))

	// A real imported whiteboard source and technical documentation inspector.
	board := diagram.Document{Version: 1, Width: 900, Height: 500, Elements: []diagram.Element{{ID: "pipeline", Kind: "frame", Label: "Imported pipeline", Width: 800, Height: 400, Style: "normal", Source: &diagram.SourceReference{Target: inventory.Pins["erd"].Target, Revision: inventory.Pins["erd"].Revision}}}}
	if _, err := requirements.PublishWhiteboard(t.Context(), f.root, "app", "architecture", "", "", "Imported architecture", board); err != nil {
		t.Fatal(err)
	}

	prototypeSource := t.TempDir()
	writeServerFile(t, filepath.Join(prototypeSource, "index.html"), `<!doctype html><link rel="stylesheet" href="nested/style.css"><h1>Prefix prototype</h1><a id="next" href="nested/next.html?tag=one&tag=two#saved">Read nested page</a><img src="nested/passive.svg"><script>window.prefixChild=true;try{parent.document.documentElement.dataset.childEscaped='true'}catch{window.parentDenied=true}</script>`)
	writeServerFile(t, filepath.Join(prototypeSource, "nested/next.html"), `<!doctype html><h1 id="saved">Nested saved page</h1><a href="../index.html">Return</a>`)
	writeServerFile(t, filepath.Join(prototypeSource, "nested/style.css"), `h1{color:rgb(12,34,56)}`)
	writeServerFile(t, filepath.Join(prototypeSource, "nested/passive.svg"), `<svg xmlns="http://www.w3.org/2000/svg" width="12" height="12"><rect width="12" height="12" fill="green"/></svg>`)
	if _, err := prototypes.AddHTML(f.root, "app", prototypes.AddHTMLInput{Feature: serverFeature, ID: "prefix-demo", Title: "Prefix prototype", State: prototypes.StateReady, SourcePath: prototypeSource}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(prototypeSource); err != nil {
		t.Fatal(err)
	}
	review := mustReviewDocument(t, f.root).FindReview("pr-7")
	visual := review.Deck.Slides[0]
	writeServerFile(t, filepath.Join(visual.Directory, visual.Entrypoint), `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="120" viewBox="0 0 320 120"><rect id="node" width="240" height="100" fill="var(--ink)"/></svg>`)
	htmlTarget := saga.ReviewSlideTarget("app", "pr-7", "html")
	htmlName, _ := saga.FlatSlideFilename(review.Deck.Target, htmlTarget, 1)
	htmlAsset, _ := saga.FlatSlideAssetFilename(htmlName, ".html")
	writeServerJSON(t, filepath.Join(review.Deck.Directory, htmlName), saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "html", Rank: 1, DeckID: "pr-7", Title: "HTML reading", Intent: "explain", Layout: "diagram", MediaType: "text/html", Entrypoint: htmlAsset, Takeaway: "HTML stays isolated."})
	writeServerFile(t, filepath.Join(review.Deck.Directory, htmlAsset), `<!doctype html><h1>Native HTML slide</h1><script>window.htmlSlide=true</script>`)
	writeServerFile(t, filepath.Join(f.root, "theme.css"), `:root{--ink:#123456}:root[data-theme="dark"]{--ink:#abcdef}`)
	mustReviewDocument(t, f.root)
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Combined native prefix acceptance fixture")
	selected := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	f.selection.SagaRevision = selected
	f.selection.SourceRevision = selected
	f.selection.Comparison = &SelectedRange{Base: f.base, Head: selected, Exact: true}
	f.selection.ReviewRanges[0].Head = selected
	return f
}

func TestStaticPrefixAcceptanceExport(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json for combined source-free acceptance")
	}
	evidence := os.Getenv("STATIC_PREFIX_ACCEPTANCE_OUTPUT")
	if evidence == "" {
		evidence = t.TempDir()
	}
	if err := os.MkdirAll(evidence, 0700); err != nil {
		t.Fatal(err)
	}
	f := staticPrefixAcceptanceFixture(t)
	var borrowed []string
	var native StaticCaptureFacts
	type originalReceipt struct {
		Request  StaticRequest
		Response SurfaceResponse
		Digest   fragmentcache.OutputDigest
	}
	var originals []originalReceipt
	resolved, err := staticExportSelection(t.Context(), f.selection)
	if err != nil {
		t.Fatal(err)
	}
	err = ReadSelectedSnapshot(t.Context(), resolved, func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = append(borrowed, selected.SagaRoot, selected.SourceRoot)
		var e error
		native, e = captureStaticExportNativeFacts(ctx, selected)
		if e != nil {
			return e
		}
		document := mustSelectedDocument(t, selected.SagaRoot)
		coverage := NewSelectedCoverageSurfaceProducer(selected, document, serverTemplate(t))
		history := NewSelectedHistorySurfaceProducer(selected, document, serverTemplate(t), coverage)
		feedback := NewSelectedFeedbackSurfaceProducer(selected, document)
		pinned := PinnedCodeSurfaceProducer{Document: document, SourceRoot: selected.SourceRoot, Template: serverTemplate(t)}
		for _, capture := range []struct {
			producer SurfaceProducer
			request  SurfaceRequest
		}{
			{history, HistorySurfaceRequest("urn:change-saga:app:feature:" + serverFeature)},
			{feedback, ReviewFeedbackSurfaceRequest("pr-7", saga.ReviewSlideTarget("app", "pr-7", "queue"))},
			{feedback, ReviewLineThreadsSurfaceRequest("pr-7", FeedbackArgs{Target: saga.ReviewItemTarget("app", "pr-7", "queue", "node"), Base: selected.View.ReviewRanges[0].Base, Head: selected.View.ReviewRanges[0].Head})},
			{pinned, PinnedCodeSurfaceRequest("/api/task-code", PinnedCodeArgs{Plan: "reading", Task: "inspect", Reference: 0})},
		} {
			preparer := SurfacePreparer{Producer: capture.producer}
			spec, err := preparer.DescribeSurface(ctx, selected.View, capture.request)
			if err != nil {
				return fmt.Errorf("original native receipt %s %+v: %w", capture.request.LogicalPath, capture.request.CanonicalArgs, err)
			}
			result, err := preparer.PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			request, err := NativeStaticRequest(capture.request)
			if err != nil {
				return err
			}
			if capture.request.Kind == SurfaceFeedback {
				assertSavedReadonly(t, string(result.Body))
			}
			for _, root := range []string{selected.SagaRoot, selected.SourceRoot} {
				if bytes.Contains(result.Body, []byte(root)) {
					t.Fatal("borrowed selected root escaped native response")
				}
			}
			originals = append(originals, originalReceipt{request, result.SurfaceResponse, fragmentcache.DigestOutput(result.Body)})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	writeServerJSON(t, filepath.Join(evidence, "native-facts.json"), native.Landing)
	writeServerJSON(t, filepath.Join(evidence, "original-native-reads.json"), originals)
	type deployment struct {
		Prefix string `json:"prefix"`
		Root   string `json:"root"`
	}
	var cases []deployment
	cache := t.TempDir()
	for index, prefix := range []string{"/repo/", "/org/repo/"} {
		output := filepath.Join(evidence, fmt.Sprintf("site-%d", index))
		report, err := ExportStatic(t.Context(), f.selection, StaticExportOptions{Output: output, BasePath: prefix, CacheRoot: cache})
		if err != nil {
			t.Fatal(err)
		}
		closureVerify(t, output)
		publication := closurePublication(t, output)
		for _, original := range originals {
			key, err := original.Request.Key()
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, entry := range publication.Requests.Entries {
				if entry.Key != key {
					continue
				}
				found = true
				if entry.Descriptor.Output != original.Digest || entry.Response.Status != original.Response.Status || entry.Response.MediaType != original.Response.MediaType || !reflect.DeepEqual(entry.Response.Headers, original.Response.Headers) {
					t.Fatalf("original native read metadata/body changed: %s", key)
				}
			}
			if !found {
				t.Fatalf("original native read omitted: %s", key)
			}
		}
		writeServerJSON(t, filepath.Join(evidence, fmt.Sprintf("export-%d.json", index)), report)
		t.Logf("prefix=%s prepared=%d reused=%d Saga=%s source=%s", prefix, report.Prepared, report.Reused, report.Context.Snapshot.Commit, report.Context.Source.Snapshot.Commit)
		cases = append(cases, deployment{prefix, output})
	}
	if err := os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	removed := append(borrowed, f.repo, f.root)
	for _, root := range removed {
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatalf("source root survived: %s (%v)", root, err)
		}
	}
	writeServerJSON(t, filepath.Join(evidence, "removed-source-roots.json"), removed)
	for _, c := range cases {
		closureVerify(t, c.Root)
	}
	writeServerJSON(t, filepath.Join(evidence, "deployments.json"), cases)
	command := exec.CommandContext(t.Context(), "node", "staticprefixacceptance_probe.mjs", filepath.Join(evidence, "deployments.json"), evidence)
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("combined prefix acceptance: %v\n%s", err, log)
	}
	t.Log(string(log))
}

// Keep the authored facts and original native page reads independently testable
// without requiring Chrome or assembling another publication.
func TestStaticPrefixAcceptanceNativeFacts(t *testing.T) {
	f := staticPrefixAcceptanceFixture(t)
	document := mustReviewDocument(t, f.root)
	plan := document.FindPlan("reading")
	if plan == nil || len(plan.Tasks) != 1 || len(plan.Tasks[0].Code) != 1 || plan.Assumptions.Initial[0].Status != "unverified" || plan.Phases[1].Checkpoint.Passed != nil {
		t.Fatal("fixture altered its explicit authored policy")
	}
	owner, _ := reviewApp(t, f.serverReviewFixture, gitdiff.Range{Against: f.base, Head: f.selection.SourceRevision})
	native := newMux(owner)
	for _, path := range []string{"/plans/reading/tasks/inspect", "/plans/reading/assumptions", "/plans/reading/data-model", "/plans/reading/walkthrough", "/technical/system/pdf-pipeline", "/technical/whiteboards/architecture", "/prototypes/prefix-demo"} {
		response := httptest.NewRecorder()
		native.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 200 {
			t.Fatalf("native %s: %d %s", path, response.Code, response.Body.String())
		}
	}
}
