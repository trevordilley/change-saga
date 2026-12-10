package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func exampleDocument(t *testing.T) diagram.Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "examples", "levels-of-abstraction", "checkout.json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := diagram.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func TestAbstractionExamplesSharedOperationsAndDigest(t *testing.T) {
	root, _, _ := abstractionCLIFixture(t)
	ctx := context.Background()
	d := exampleDocument(t)
	published, err := requirements.PublishWhiteboard(ctx, root, "atomic", "example", "", "", "Checkout", d)
	if err != nil {
		t.Fatal(err)
	}
	observed, _ := requirements.WhiteboardContentDigest(*published)
	ops := filepath.Join("..", "..", "examples", "levels-of-abstraction", "edit.json")
	run := func(digest string, dry bool) error {
		var out bytes.Buffer
		args := []string{"abstraction", "edit", "--id", "example", "--expected-content-digest", digest, "--from", ops, "--json"}
		if dry {
			args = append(args, "--dry-run")
		}
		return Whiteboard(ctx, append(args, root), &out)
	}
	before := sagaFileHashes(t, root)
	if err := run(observed, true); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, sagaFileHashes(t, root)) {
		t.Fatal("documented dry run wrote data")
	}
	if err := run(observed, false); err != nil {
		t.Fatal(err)
	}
	after := sagaFileHashes(t, root)
	if err := run(observed, false); err == nil {
		t.Fatal("documented stale digest conflict accepted")
	}
	if !reflect.DeepEqual(after, sagaFileHashes(t, root)) {
		t.Fatal("stale edit wrote data")
	}
	saved, err := requirements.LoadWhiteboard(root, "atomic", "example", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Document.Abstraction.Levels) != 2 || saved.Document.Abstraction.Levels[1].ID != "detail" || saved.Document.Abstraction.Levels[1].Name != "Service detail" || saved.Document.Abstraction.Levels[1].Zoom != 4 {
		t.Fatal("documented stable-ID rename/move/remove did not apply")
	}
	raw, err := os.ReadFile(ops)
	if err != nil {
		t.Fatal(err)
	}
	operations, err := diagram.DecodeOperations(raw)
	if err != nil {
		t.Fatal(err)
	}
	shared, _, err := diagram.Edit(d, operations)
	if err != nil || !reflect.DeepEqual(shared, saved.Document) {
		t.Fatal("documented array diverged from shared engine", err)
	}
	clearData, err := os.ReadFile(filepath.Join("..", "..", "examples", "levels-of-abstraction", "clear-and-repair.json"))
	if err != nil {
		t.Fatal(err)
	}
	clearOps, err := diagram.DecodeOperations(clearData)
	if err != nil {
		t.Fatal(err)
	}
	repaired, _, err := diagram.Edit(saved.Document, clearOps)
	if err != nil || !reflect.DeepEqual(repaired, saved.Document) {
		t.Fatal("documented clear/repair did not preserve final intent", err)
	}
	var out bytes.Buffer
	if err := Whiteboard(ctx, []string{"describe", "--id", "example", "--format", "json", root}, &out); err != nil {
		t.Fatal(err)
	}
	var description map[string]any
	if err := json.Unmarshal(out.Bytes(), &description); err != nil {
		t.Fatal("documented digest discovery missing", err)
	}
	if digest, ok := description["content_digest"].(string); !ok || digest == "" {
		t.Fatal("documented digest field is absent")
	}
}
func TestAbstractionExamplesRichSourceMapAndFreeze(t *testing.T) {
	root, repo, _ := abstractionCLIFixture(t)
	ctx := context.Background()
	resolver, err := coderesolve.New(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	manifest, err := saga.ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.AdoptInventoryFormat(root, "atomic", 2); err != nil {
		t.Fatal(err)
	}
	entity, err := requirements.WriteTechnicalRevision(ctx, root, "atomic", requirements.TechnicalWrite{Kind: requirements.KindDataEntity, ID: "example-record", Create: true, Repository: manifest.Source.Repository, Resolver: resolver, Definition: requirements.TechnicalDefinition{Name: "Example record", Explanation: "Exact source directory member.", Intent: requirements.IntentProposed, Baseline: requirements.BaselineNone}})
	if err != nil {
		t.Fatal(err)
	}
	child := exampleDocument(t)
	child.Abstraction.InitialLevel = "detail"
	pin := requirements.DocumentationLink{Target: entity.URN, Revision: entity.ContentDigest}
	source, err := requirements.WriteTechnicalRevision(ctx, root, "atomic", requirements.TechnicalWrite{Kind: requirements.KindERD, ID: "rich-example", Create: true, Definition: requirements.TechnicalDefinition{Name: "Rich example", Explanation: "Independent local registry.", Directory: []requirements.DocumentationLink{pin}, Diagram: &child}})
	if err != nil {
		t.Fatal(err)
	}
	host := diagram.Document{Version: 1, Width: 1600, Height: 900, Abstraction: &diagram.Abstraction{Version: 1, Levels: []diagram.AbstractionLevel{{ID: "landscape", Name: "Landscape", Zoom: 1}, {ID: "systems", Name: "Systems", Zoom: 2}, {ID: "services", Name: "Services", Zoom: 4}, {ID: "internals", Name: "Internals", Zoom: 8}}}, Elements: []diagram.Element{
		{ID: "summary", Kind: "node", Shape: "rect", Label: "Summary", X: 100, Y: 80, Width: 600, Height: 420, Style: "normal", Abstraction: &diagram.ElementAbstraction{Through: "landscape"}},
		{ID: "source-frame", Kind: "frame", Label: "Exact source", X: 100, Y: 80, Width: 600, Height: 420, Style: "normal", Source: &diagram.SourceReference{Target: source.URN, Revision: source.ContentDigest}, Abstraction: &diagram.ElementAbstraction{From: "systems", Expands: "summary"}},
	}}
	current, err := requirements.PublishWhiteboard(ctx, root, "atomic", "frames", "", "", "Frames", host)
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := requirements.WhiteboardContentDigest(*current)
	ops := `[{"op":"level-map-set","id":"source-frame","set":{"level_map":{"overview":"systems","detail":"services"}}}]`
	file := filepath.Join(t.TempDir(), "map.json")
	writeFile(t, file, ops)
	var out bytes.Buffer
	if err := Whiteboard(ctx, []string{"abstraction", "edit", "--id", "frames", "--expected-content-digest", digest, "--from", file, "--json", root}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	resolved, err := requirements.LoadResolvedWhiteboard(root, "atomic", "frames", "")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Composition.Abstraction().LocalDepths(3)["source-frame"] != 1 {
		t.Fatal("mapped source did not clamp through frame end")
	}
	digest, _ = requirements.WhiteboardContentDigest(resolved.Revision)
	writeFile(t, file, `[{"op":"level-map-clear","id":"source-frame"}]`)
	out.Reset()
	if err := Whiteboard(ctx, []string{"abstraction", "edit", "--id", "frames", "--expected-content-digest", digest, "--from", file, "--json", root}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	frozen, err := requirements.LoadResolvedWhiteboard(root, "atomic", "frames", "")
	if err != nil {
		t.Fatal(err)
	}
	if frozen.Composition.Abstraction().LocalDepths(1)["source-frame"] != 1 || frozen.Revision.Document.Elements[1].Source.Revision != source.ContentDigest {
		t.Fatal("map clear did not freeze exact pinned opening")
	}
	for _, scope := range frozen.Composition.Abstraction().Scopes {
		if scope.Path == "source-frame" && !strings.Contains(scope.Mode, "frozen") {
			t.Fatal("inspection did not disclose frozen mode")
		}
	}
}

func TestAbstractionExamplesSavedSlideUsesExactArray(t *testing.T) {
	root, repo, base, commit, sagaID := newSlideTransactionFixture(t)
	ctx := context.Background()
	d := exampleDocument(t)
	request := diagramSlideRequest(t, repo, base, commit, sagaID, "example-create", "create", "absent", d)
	request.Items[0].Selector.ElementID = "summary"
	created, err := ApplySlideTransaction(ctx, root, base, repo, request, false)
	if err != nil {
		t.Fatal(err)
	}
	ops := filepath.Join("..", "..", "examples", "levels-of-abstraction", "edit.json")
	var out bytes.Buffer
	if err := Diagram(ctx, []string{"edit", "--slide", "flow", "--expected", created.Snapshot, "--request-id", "example-edit", "--from", ops, "--repo", repo, "--json", root}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	var result DiagramEditResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	state, err := loadDiagramRevision(root, "", "flow", result.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(ops)
	if err != nil {
		t.Fatal(err)
	}
	operations, err := diagram.DecodeOperations(raw)
	if err != nil {
		t.Fatal(err)
	}
	want, _, err := diagram.Edit(d, operations)
	if err != nil || !reflect.DeepEqual(want, state.source) {
		t.Fatal("saved slide did not use documented shared array", err)
	}
}
