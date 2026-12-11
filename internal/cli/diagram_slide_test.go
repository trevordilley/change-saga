package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/saga"
)

func testDiagram() diagram.Document {
	d := diagram.New()
	d.Elements = []diagram.Element{
		{ID: "title", Kind: "text", Label: "Atomic flow", X: 60, Y: 28, Width: 600, Height: 48, Style: "title", Decorative: true},
		{ID: "worker", Kind: "node", Shape: "service", Label: "Worker", Icon: "lucide:server", X: 80, Y: 120, Width: 260, Height: 100, Style: "primary"},
		{ID: "store", Kind: "node", Shape: "datastore", Label: "Store", X: 520, Y: 120, Width: 240, Height: 110, Style: "normal"},
		{ID: "write", Kind: "edge", From: "worker", To: "store", Points: []diagram.Point{{X: 340, Y: 170}, {X: 520, Y: 170}}, Head: "arrow", Label: "write", LabelBox: &diagram.Box{X: 380, Y: 132, Width: 100, Height: 26}, Style: "secondary"},
	}
	return d
}

// diagramSlideRequest converts the shared fixture request to a diagram-sourced
// slide whose single Item selects the worker node.
func diagramSlideRequest(t *testing.T, repo, base, commit, sagaID, requestID, operation, expected string, d diagram.Document) SlideTransactionRequest {
	t.Helper()
	request := slideTransactionRequest(t, repo, base, commit, sagaID, requestID, operation, expected, "worker")
	request.Asset = SlideTransactionAsset{}
	request.Slide.MediaType = ""
	request.Diagram = &d
	return request
}

func TestApplySlideRendersDiagramSourceAtomically(t *testing.T) {
	t.Parallel()
	root, repo, base, commit, sagaID := newSlideTransactionFixture(t)
	deckDir := filepath.Join(testFeatureDir(root), saga.EmbeddedSlidesDir, "implementation"+saga.EmbeddedDeckSuffix)
	create := diagramSlideRequest(t, repo, base, commit, sagaID, "diagram-create", "create", "absent", testDiagram())

	dry, err := ApplySlideTransaction(context.Background(), root, base, repo, create, true)
	if err != nil || !dry.Diff.DiagramChanged {
		t.Fatalf("dry-run = %#v err=%v", dry, err)
	}
	if matches, _ := filepath.Glob(filepath.Join(deckDir, "24-a-*")); len(matches) != 0 {
		t.Fatalf("dry-run left sidecars %v", matches)
	}
	created, err := ApplySlideTransaction(context.Background(), root, base, repo, create, false)
	if err != nil {
		t.Fatal(err)
	}
	document, validation, err := saga.Load(root)
	if err != nil || !validation.Valid {
		t.Fatalf("load: err=%v issues=%#v", err, validation.Issues)
	}
	slide := document.Decks[0].Slides[0]
	if slide.Diagram == nil || slide.MediaType != "image/svg+xml" || slide.Diagram.Renderer != diagram.Renderer {
		t.Fatalf("slide diagram pin = %#v media=%s", slide.Diagram, slide.MediaType)
	}
	asset, err := os.ReadFile(filepath.Join(deckDir, slide.Entrypoint))
	if err != nil {
		t.Fatal(err)
	}
	want, err := diagram.Render(testDiagram(), diagram.Options{Title: "Atomic flow", Description: "The complete visual changes together."})
	if err != nil || !bytes.Equal(asset, want) {
		t.Fatalf("published asset is not the deterministic rendering: %v", err)
	}
	source, err := os.ReadFile(filepath.Join(deckDir, slide.Diagram.Source))
	if err != nil {
		t.Fatal(err)
	}
	if stored, err := diagram.Decode(source); err != nil || len(stored.Elements) != 4 {
		t.Fatalf("stored source = %v", err)
	}
	if retry, err := ApplySlideTransaction(context.Background(), root, base, repo, create, false); err != nil || !retry.Replayed || retry.Snapshot != created.Snapshot {
		t.Fatalf("diagram retry = %#v err=%v", retry, err)
	}

	moved, _, err := diagram.Edit(testDiagram(), []diagram.Operation{{Op: "move", ID: "store", DX: 40}})
	if err != nil {
		t.Fatal(err)
	}
	update := diagramSlideRequest(t, repo, base, commit, sagaID, "diagram-move", "update", created.Snapshot, moved)
	updated, err := ApplySlideTransaction(context.Background(), root, base, repo, update, false)
	if err != nil || !updated.Diff.DiagramChanged || !updated.Diff.AssetChanged || len(updated.Diff.UpdatedItems) != 0 {
		t.Fatalf("diagram update = %#v err=%v", updated, err)
	}
	if _, validation, err := saga.Load(root); err != nil || !validation.Valid {
		t.Fatalf("history with two diagram revisions: err=%v issues=%#v", err, validation.Issues)
	}
}

func TestApplySlideRefusesInvalidDiagramRequests(t *testing.T) {
	t.Parallel()
	root, repo, base, commit, sagaID := newSlideTransactionFixture(t)
	cases := map[string]func(*SlideTransactionRequest){
		"either asset or diagram": func(r *SlideTransactionRequest) { r.Asset = SlideTransactionAsset{ContentBase64: "PHN2Zy8+"} },
		"renders image/svg+xml":   func(r *SlideTransactionRequest) { r.Slide.MediaType = "text/html" },
		"decorative diagram element": func(r *SlideTransactionRequest) {
			r.Items[0].Selector.ElementID = "title"
		},
		"text overflow": func(r *SlideTransactionRequest) {
			r.Diagram.Elements[1].Label = "A worker label that cannot possibly fit its box"
		},
		"semantic element inside decorative group": func(r *SlideTransactionRequest) {
			r.Diagram.Elements = append(r.Diagram.Elements, diagram.Element{ID: "frame", Kind: "group", Style: "normal", Decorative: true})
			r.Diagram.Elements[2].Parent = "frame"
		},
	}
	for want, mutate := range cases {
		request := diagramSlideRequest(t, repo, base, commit, sagaID, "diagram-invalid", "create", "absent", testDiagram())
		mutate(&request)
		if _, err := ApplySlideTransaction(context.Background(), root, base, repo, request, false); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", want, err)
		}
	}
	deckDir := filepath.Join(testFeatureDir(root), saga.EmbeddedSlidesDir, "implementation"+saga.EmbeddedDeckSuffix)
	if matches, _ := filepath.Glob(filepath.Join(deckDir, "2[45]-*")); len(matches) != 0 {
		t.Fatalf("refused requests left files %v", matches)
	}
}

func TestLoaderRejectsTamperedDiagramSource(t *testing.T) {
	t.Parallel()
	root, repo, base, commit, sagaID := newSlideTransactionFixture(t)
	if _, err := ApplySlideTransaction(context.Background(), root, base, repo, diagramSlideRequest(t, repo, base, commit, sagaID, "diagram-create", "create", "absent", testDiagram()), false); err != nil {
		t.Fatal(err)
	}
	document, _, err := saga.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	slide := document.Decks[0].Slides[0]
	path := filepath.Join(slide.Directory, slide.Diagram.Source)
	if err := os.WriteFile(path, []byte(`{"version":1,"width":1,"height":1,"elements":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, validation, _ := saga.Load(root); validation.Valid || !strings.Contains(issueText(validation), "source_digest does not match") {
		t.Fatalf("tampered source accepted: %#v", validation.Issues)
	}
}

func issueText(validation saga.Validation) string {
	var parts []string
	for _, issue := range validation.Issues {
		parts = append(parts, issue.Message)
	}
	return strings.Join(parts, "\n")
}

func runDiagram(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	if stdin != "" {
		file := filepath.Join(t.TempDir(), "ops.json")
		writeFile(t, file, stdin)
		for index, arg := range args {
			if arg == "OPS" {
				args[index] = file
			}
		}
	}
	var out bytes.Buffer
	err := Diagram(context.Background(), args, &out)
	return out.String(), err
}

func TestDiagramEditRepublishesTargetedChanges(t *testing.T) {
	t.Parallel()
	root, repo, base, commit, sagaID := newSlideTransactionFixture(t)
	created, err := ApplySlideTransaction(context.Background(), root, base, repo, diagramSlideRequest(t, repo, base, commit, sagaID, "diagram-create", "create", "absent", testDiagram()), false)
	if err != nil {
		t.Fatal(err)
	}
	move := `[{"op":"move","id":"store","dx":40},{"op":"update","id":"write","set":{"points":[{"x":340,"y":170},{"x":560,"y":170}]}}]`
	args := []string{"edit", "--slide", "flow", "--expected", created.Snapshot, "--request-id", "move-store", "--from", "OPS", "--repo", repo, "--json", root}
	output, err := runDiagram(t, move, append([]string{}, args...)...)
	if err != nil {
		t.Fatalf("diagram edit: %v\n%s", err, output)
	}
	var result DiagramEditResult
	if err := json.Unmarshal([]byte(output), &result); err != nil || result.PreviousSnapshot != created.Snapshot || strings.Join(result.ChangedElements, ",") != "store,write" || !result.Diff.DiagramChanged {
		t.Fatalf("edit result = %#v err=%v", result, err)
	}
	document, validation, err := saga.Load(root)
	if err != nil || !validation.Valid {
		t.Fatalf("load: %v %#v", err, validation.Issues)
	}
	slide := document.Decks[0].Slides[0]
	if slide.AuthoringSnapshot != result.Snapshot || len(slide.Items) != 1 || len(slide.Items[0].Code) != 1 || len(slide.Items[0].CriterionLinks) != 1 {
		t.Fatalf("items, evidence, and criterion links must carry over: %#v", slide.Items)
	}
	retry, err := runDiagram(t, move, append([]string{}, args...)...)
	if err == nil || !strings.Contains(err.Error(), "expected_snapshot mismatch") {
		t.Fatalf("repeating a delta against an old base must refuse: %v\n%s", err, retry)
	}
	afterRetry, retryValidation, retryErr := saga.Load(root)
	if retryErr != nil || !retryValidation.Valid || afterRetry.Decks[0].Slides[0].AuthoringSnapshot != result.Snapshot {
		t.Fatal("a repeated delta changed the current document")
	}
	if _, err := runDiagram(t, `[{"op":"move","id":"store","dx":1}]`, "edit", "--slide", "flow", "--expected", created.Snapshot, "--request-id", "stale-move", "--from", "OPS", "--repo", repo, root); err == nil || !strings.Contains(err.Error(), "expected_snapshot mismatch") {
		t.Fatalf("stale edit error = %v", err)
	}
	if _, err := runDiagram(t, `[{"op":"remove","id":"worker","cascade":true}]`, "edit", "--slide", "flow", "--expected", result.Snapshot, "--request-id", "drop-worker", "--from", "OPS", "--repo", repo, root); err == nil || !strings.Contains(err.Error(), "worker") {
		t.Fatalf("removing an Item's element must refuse: %v", err)
	}
	rerender, err := runDiagram(t, `[]`, "edit", "--slide", "flow", "--expected", result.Snapshot, "--request-id", "rerender", "--from", "OPS", "--repo", repo, "--dry-run", "--json", root)
	if err != nil || !strings.Contains(rerender, `"changed_ids": []`) {
		t.Fatalf("an unchanged re-render is a no-op: %v\n%s", err, rerender)
	}
	check, err := runDiagram(t, "", "check", "--json", root)
	if err != nil || !strings.Contains(check, `"current": true`) || !strings.Contains(check, `"ok": true`) {
		t.Fatalf("diagram check: %v\n%s", err, check)
	}
}

func TestDiagramEditRefusesHandAuthoredSlides(t *testing.T) {
	t.Parallel()
	root, repo, base, commit, sagaID := newSlideTransactionFixture(t)
	created, err := ApplySlideTransaction(context.Background(), root, base, repo, slideTransactionRequest(t, repo, base, commit, sagaID, "svg-create", "create", "absent", "node-a"), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runDiagram(t, `[]`, "edit", "--slide", "flow", "--expected", created.Snapshot, "--request-id", "edit", "--from", "OPS", root); err == nil || !strings.Contains(err.Error(), "has no diagram source") {
		t.Fatalf("hand-authored slide error = %v", err)
	}
}

func TestDiagramIconsLists(t *testing.T) {
	t.Parallel()
	output, err := runDiagram(t, "", "icons", "--query", "shelving")
	if err != nil || output != "lucide:shelving-unit\n" {
		t.Fatalf("icons = %q err=%v", output, err)
	}
}

func TestDiagramDescribeReadsDiagramAndHandAuthoredSlides(t *testing.T) {
	t.Parallel()
	root, repo, base, commit, sagaID := newSlideTransactionFixture(t)
	created, err := ApplySlideTransaction(context.Background(), root, base, repo, diagramSlideRequest(t, repo, base, commit, sagaID, "diagram-create", "create", "absent", testDiagram()), false)
	if err != nil {
		t.Fatal(err)
	}
	text, err := runDiagram(t, "", "describe", "--slide", "flow", root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`Slide: urn:change-saga:` + sagaID + `:slide:flow "Atomic flow"`, "Snapshot: " + created.Snapshot, "Takeaway: The complete visual changes together.",
		"Source: diagram rendered to image/svg+xml", "  1. worker [node] \"Worker\" element=worker code_files=1 criterion_links=1\n",
		"     description: The worker performs the operation.\n", "  worker \"Worker\" shape=service icon=lucide:server\n",
		"  write: worker -> store \"write\"\n", "Showing elements 1-3 of 3.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("describe lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "<svg") || strings.Contains(text, "title") {
		t.Errorf("describe must omit asset bytes and decorative elements:\n%s", text)
	}
	asJSON, err := runDiagram(t, "", "describe", "--slide", "flow", "--format", "json", root)
	var value SlideDescription
	if err != nil || json.Unmarshal([]byte(asJSON), &value) != nil || value.Source != "diagram" || value.Diagram == nil || value.Diagram.Total != 3 || len(value.Items) != 1 {
		t.Fatalf("json describe = %s err=%v", asJSON, err)
	}
	if len(text) >= len(asJSON) {
		t.Errorf("text (%d bytes) should be smaller than JSON (%d bytes)", len(text), len(asJSON))
	}
	got, err := runDiagram(t, "", "get", "--slide", "flow", "--id", "write", root)
	if err != nil || !strings.Contains(got, `"snapshot": "`+created.Snapshot) || !strings.Contains(got, `"label_box"`) || !strings.Contains(got, `"selector": "#write"`) {
		t.Fatalf("get = %s err=%v", got, err)
	}

	legacyRoot, legacyRepo, legacyBase, legacyCommit, legacyID := newSlideTransactionFixture(t)
	if _, err := ApplySlideTransaction(context.Background(), legacyRoot, legacyBase, legacyRepo, slideTransactionRequest(t, legacyRepo, legacyBase, legacyCommit, legacyID, "svg-create", "create", "absent", "node-a"), false); err != nil {
		t.Fatal(err)
	}
	legacy, err := runDiagram(t, "", "describe", "--slide", "flow", legacyRoot)
	if err != nil || !strings.Contains(legacy, "Source: hand-authored image/svg+xml") || !strings.Contains(legacy, "worker [node] \"Worker\" element=node-a") || strings.Contains(legacy, "Nodes:") {
		t.Fatalf("hand-authored describe = %s err=%v", legacy, err)
	}
}

// describe lists each Item's code references under it, capped so a large
// Item stays compact, and marks references pinned to a review's base as old.
func TestDiagramDescribeListsItemEvidence(t *testing.T) {
	t.Parallel()
	base, head := strings.Repeat("a", 40), strings.Repeat("b", 40)
	removed := saga.CodeFile{References: []coderef.Reference{
		{Commit: base, Path: "gate.go", Start: 4, End: 9, Note: "The old gate is removed."},
		{Commit: base, Path: "gate.go", Start: 12, End: 12, Note: "The old gate is removed."},
	}}
	added := saga.CodeFile{}
	for line := 1; line <= 9; line++ {
		added.References = append(added.References, coderef.Reference{Commit: head, Path: "check.go", Start: line * 10, End: line*10 + 2, Note: "Validation rejects the release."})
	}
	slide := &saga.Slide{Target: "urn:change-saga:app:review:pr-1:slide:gate", Directory: t.TempDir()}
	slide.Title, slide.MediaType = "Gate", "image/svg+xml"
	gate := &saga.Item{Code: []saga.CodeFile{removed, added}}
	gate.ID, gate.Kind, gate.Label = "gate", "node", "Gate"
	whole := &saga.Item{Code: []saga.CodeFile{{References: []coderef.Reference{{Commit: head, Path: "README.md"}}}}}
	whole.ID, whole.Kind, whole.Label = "docs", "node", "Docs"
	bare := &saga.Item{}
	bare.ID, bare.Kind, bare.Label = "claim", "callout", "Claim"
	slide.Items = []*saga.Item{gate, whole, bare}

	value, err := describeSlide(slide, base, "change.saga", 0, 60)
	if err != nil {
		t.Fatal(err)
	}
	listed := value.Items[0]
	if listed.CodeFiles != 2 || listed.CodeReferences != 11 || len(listed.Code) != describeCodeLimit || listed.CodeMore != 3 ||
		listed.Code[0] != (SlideDescriptionReference{Path: "gate.go", Start: 4, End: 9, Side: "old", Note: "The old gate is removed."}) || listed.Code[2].Side != "" {
		t.Fatalf("gate Item = %+v", listed)
	}
	if value.Items[2].Code == nil || len(value.Items[2].Code) != 0 || value.CodeQuery != "change-saga query slide --saga change.saga --target "+slide.Target {
		t.Fatalf("description = %+v", value)
	}
	data, err := json.Marshal(value)
	if err != nil || !strings.Contains(string(data), `"code":[{"path":"gate.go","start":4,"end":9,"side":"old","note":"The old gate is removed."}`) ||
		!strings.Contains(string(data), `"code_references":11,"code_more":3`) || !strings.Contains(string(data), `"code":[],"code_references":0}`) {
		t.Fatalf("json = %s err=%v", data, err)
	}

	var text bytes.Buffer
	if err := value.writeText(&text); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"  1. gate [node] \"Gate\" code_files=2 criterion_links=0\n" +
			"     code: gate.go:4-9 (old), 12 (old) — The old gate is removed.\n" +
			"     code: check.go:10-12, 20-22, 30-32, 40-42, 50-52, 60-62 — Validation rejects the release.\n" +
			"     code: and 3 more; `change-saga query slide --saga change.saga --target " + slide.Target + "` lists them\n",
		"  2. docs [node] \"Docs\" code_files=1 criterion_links=0\n     code: README.md\n",
		"  3. claim [callout] \"Claim\" code_files=0 criterion_links=0\n",
	} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("describe lacks %q:\n%s", want, text.String())
		}
	}
}

func TestDescribeSlideReadsLeveledDiagramsAsAnOutline(t *testing.T) {
	t.Parallel()
	d := diagram.New()
	d.Width, d.Height = 2000, 1000
	d.Abstraction = &diagram.Abstraction{Version: 1, Levels: []diagram.AbstractionLevel{{ID: "overview", Name: "Overview", Zoom: 1}, {ID: "detail", Name: "Detail", Zoom: 2}}}
	d.Elements = []diagram.Element{
		{ID: "summary", Kind: "node", Shape: "rect", Label: "Checkout", X: 0, Y: 0, Width: 1000, Height: 600, Style: "normal", Abstraction: &diagram.ElementAbstraction{Through: "overview"}},
		{ID: "frame", Kind: "node", Shape: "rect", Label: "Checkout", X: 0, Y: 0, Width: 1000, Height: 600, Style: "normal", Abstraction: &diagram.ElementAbstraction{From: "detail", Expands: "summary"}},
		{ID: "pay", Kind: "node", Shape: "rect", Label: "Pay", X: 100, Y: 200, Width: 300, Height: 200, Style: "normal", Abstraction: &diagram.ElementAbstraction{From: "detail"}},
	}
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	slide := &saga.Slide{Target: "urn:change-saga:app:review:pr-1:slide:levels", Directory: t.TempDir(), Diagram: &saga.DiagramSource{Source: "diagram.json"}}
	slide.Title, slide.MediaType = "Levels", "image/svg+xml"
	if err := os.WriteFile(filepath.Join(slide.Directory, "diagram.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	value, err := describeSlide(slide, "", "change.saga", 0, 60)
	if err != nil {
		t.Fatal(err)
	}
	if value.Diagram != nil || value.Outline == nil || value.Outline.Level != "overview" || len(value.Outline.Concepts) != 1 || value.Outline.Concepts[0].MoreInside != 1 {
		t.Fatalf("a leveled slide opens as an outline at its first level: %+v", value.Outline)
	}
	value.readCommand = "diagram describe --slide " + slide.Target + " --review pr-1"
	var text bytes.Buffer
	if err := value.writeText(&text); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "Diagram outline:") || !strings.Contains(text.String(), "Next: diagram describe --slide "+slide.Target+" --review pr-1 --level detail") {
		t.Fatalf("outline text lacks its heading or slide drill-down: %s", text.String())
	}
	full, err := describeSlide(slide, "", "change.saga", 0, 60, slideOutline{view: "full"})
	if err != nil || full.Outline != nil || full.Diagram == nil {
		t.Fatalf("--view full keeps the paged element list: %+v %v", full.Outline, err)
	}
	inside, err := describeSlide(slide, "", "change.saga", 0, 60, slideOutline{inside: "frame"})
	if err != nil || inside.Outline == nil || len(inside.Outline.Concepts) != 1 || len(inside.Outline.Concepts[0].Children) != 1 {
		t.Fatalf("--inside reads one concept's subtree: %+v %v", inside.Outline, err)
	}
}
