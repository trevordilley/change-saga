package requirements

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/store"
)

func deprecationTargetFixture(t *testing.T) (string, currentrecord.GitSource, DeprecationTarget, string) {
	t.Helper()
	root, pin, _ := whiteboardFixture(t)
	component := rawTechnical(t, root, "component", "worker", TechnicalDefinition{Name: "Worker", Explanation: "Exact native evidence", Intent: IntentProposed, Baseline: BaselineNone, Code: []Evidence{testEvidence("code", 1)}})
	if _, e := PublishWhiteboard(context.Background(), root, "test", "work", "", "", "Work", boardDocument(pin)); e != nil {
		t.Fatal(e)
	}
	target := "urn:change-saga:test:whiteboard:work"
	native := &DeprecationTargets{Root: root, SagaID: "test"}
	assertion, e := native.Pin(target, "cloud/jobs/job")
	if e != nil {
		t.Fatal(e)
	}
	head := commitCurrencyFixture(t, root)
	return root, currentrecord.GitSource{Repository: filepath.Dir(root), SagaPath: filepath.Base(root), Commit: head}, assertion, component
}

func TestDeprecationTargetCaptureNativeHealthAndRelatedCodeParity(t *testing.T) {
	root, source, appearance, component := deprecationTargetFixture(t)
	native := &DeprecationTargets{Root: root, SagaID: "test"}
	technical, e := native.Pin(component, "")
	if e != nil {
		t.Fatal(e)
	}
	stale := technical
	stale.ContentDigest = "sha256:" + strings.Repeat("f", 64)
	stale.Revision = ""
	missingAppearance := appearance
	missingAppearance.Element = "cloud/jobs/missing"
	for _, pin := range []DeprecationTarget{appearance, technical, stale, missingAppearance, {Target: "urn:change-saga:test:component:missing"}, {Target: "urn:change-saga:test:whiteboard:missing"}, {Target: "urn:change-saga:test:fragment:missing"}, {Target: "not-a-target"}} {
		n := &DeprecationTargets{Root: root, SagaID: "test"}
		capture := NewDeprecationTargetCaptureContext(context.Background(), root, "test", source)
		want, got := n.Observe(pin), capture.Observe(pin)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("native health differs for %+v: got %+v want %+v", pin, got, want)
		}
		if _, e := capture.Inputs(); e != nil {
			t.Fatal(e)
		}
	}
	// RelatedCode alone must use the same lazy inventory read and retain checks.
	capture := NewDeprecationTargetCaptureContext(context.Background(), root, "test", source)
	want, e := native.RelatedCode(component)
	if e != nil {
		t.Fatal(e)
	}
	got, e := capture.RelatedCode(component)
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("native direct evidence differs: %+v / %+v / %v", got, want, e)
	}
	inputs, e := capture.Inputs()
	if e != nil || len(inputs.Visuals) != 1 {
		t.Fatal("RelatedCode lost consumed native inventory checks", e, len(inputs.Visuals))
	}
	if _, ok := any(capture).(interface {
		Pin(string, string) (DeprecationTarget, error)
	}); ok {
		t.Fatal("deferred health reader exposed a metadata-only Pin authoring path")
	}
	if _, e = native.Pin(component, ""); e != nil {
		t.Fatal("ordinary Pin changed", e)
	}
	if e = ValidateDeprecationPins(root, "test", DeprecationRevision{Target: technical}); e != nil {
		t.Fatal("ordinary authored pin validation changed", e)
	}
}

func TestDeprecationTargetCaptureRetainsNativeConflictedHealth(t *testing.T) {
	root, source, _, component := deprecationTargetFixture(t)
	dir := filepath.Join(root, TechnicalPath("component", "worker"), "revisions")
	b, e := os.ReadFile(filepath.Join(dir, "r1.json"))
	if e != nil {
		t.Fatal(e)
	}
	var base TechnicalRevision
	if e = json.Unmarshal(b, &base); e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"left", "right"} {
		v := base
		v.ID = id
		v.Parents = []string{component + ":revision:r1"}
		v.Name = id
		if e = store.WriteJSON(filepath.Join(dir, id+".json"), v, true); e != nil {
			t.Fatal(e)
		}
	}
	for _, revision := range []struct{ id, parent string }{{"base", ""}, {"left", "base"}, {"right", "base"}} {
		if _, e = publishLegacyWhiteboardFixture(context.Background(), root, "test", "fork", revision.id, revision.parent, "Fork", diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "node", Kind: "node", Shape: "rect", Label: revision.id, Width: 200, Height: 100, Style: "normal"}}}); e != nil {
			t.Fatal(e)
		}
	}
	source.Commit = commitCurrencyFixture(t, root)
	for _, target := range []string{component, "urn:change-saga:test:whiteboard:fork"} {
		n := &DeprecationTargets{Root: root, SagaID: "test"}
		c := NewDeprecationTargetCaptureContext(context.Background(), root, "test", source)
		pin := DeprecationTarget{Target: target}
		want, got := n.Observe(pin), c.Observe(pin)
		if want.Status != "conflicted" || !reflect.DeepEqual(got, want) {
			t.Fatalf("native competing heads changed: %+v / %+v", got, want)
		}
		if _, e = c.Inputs(); e != nil {
			t.Fatal("authored conflicted health became a failed read", e)
		}
	}
}

func alterDeprecationTargetDiagram(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, TechnicalPath(KindERD, "jobs"))
	record, e := currentrecord.Read(dir)
	if e != nil {
		t.Fatal(e)
	}
	var content TechnicalRevision
	if e = json.Unmarshal(record.Content, &content); e != nil {
		t.Fatal(e)
	}
	content.Diagram.Elements[0].Label = "Changed without regenerating visual"
	record.Content, e = currentrecord.Content(content)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.WriteJSON(filepath.Join(dir, currentrecord.Name), record, false); e != nil {
		t.Fatal(e)
	}
}
func TestDeprecationTargetCaptureDefersRenderAndOrdinaryReadersStayStrict(t *testing.T) {
	root, source, appearance, component := deprecationTargetFixture(t)
	alterDeprecationTargetDiagram(t, root)
	if _, e := LoadInventory(root, "test"); e == nil {
		t.Fatal("ordinary inventory accepted mismatching visual")
	}
	native := &DeprecationTargets{Root: root, SagaID: "test"}
	if _, e := native.RelatedCode(component); e == nil {
		t.Fatal("ordinary RelatedCode skipped full validation")
	}
	if _, e := native.Pin(component, ""); e == nil {
		t.Fatal("ordinary Pin skipped validation")
	}
	if e := ValidateDeprecationPins(root, "test", DeprecationRevision{Target: appearance}); e == nil {
		t.Fatal("ordinary authored pins skipped validation")
	}
	capture := NewDeprecationTargetCaptureContext(context.Background(), root, "test", source)
	if _, e := capture.RelatedCode(component); e != nil {
		t.Fatal("RelatedCode rendered SVG before key", e)
	}
	// Appearance existence uses the restored native composition index. The saved
	// frame retains its exact old source; current inventory consistency is deferred.
	_ = capture.Observe(appearance)
	inputs, e := capture.Inputs()
	if e != nil {
		t.Fatal("capture rendered before key", e)
	}
	if len(inputs.Visuals) == 0 {
		t.Fatal("capture dropped required inventory visual checks")
	}
	failed := false
	for _, visual := range inputs.Visuals {
		failed = failed || visual.ValidateRendered() != nil
	}
	if !failed {
		t.Fatal("deferred source/visual mismatch disappeared")
	}
}

func TestDeprecationTargetCapturePreservesUnresolvedMetadataHealth(t *testing.T) {
	root, source, appearance, component := deprecationTargetFixture(t)
	// A stable authored syntax failure is native unresolved health, distinct from
	// a missing required visual closure or an OS/Git/context read failure.
	if e := os.WriteFile(filepath.Join(root, TechnicalPath(KindERD, "jobs"), currentrecord.Name), []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	native := &DeprecationTargets{Root: root, SagaID: "test"}
	capture := NewDeprecationTargetCaptureContext(context.Background(), root, "test", source)
	pin := DeprecationTarget{Target: component}
	want, got := native.Observe(pin), capture.Observe(pin)
	if want.Status != "unresolved" || !reflect.DeepEqual(want, got) {
		t.Fatalf("native unresolved health changed: %+v / %+v", got, want)
	}
	// Native evidence keeps its warning, rather than claiming no authored code.
	_, wantError := native.RelatedCode(component)
	_, gotError := capture.RelatedCode(component)
	if wantError == nil || gotError == nil || wantError.Error() != gotError.Error() {
		t.Fatal("native evidence read diagnostic changed", wantError, gotError)
	}
	inputs, e := capture.Inputs()
	if e != nil || len(inputs.Failures) != 1 || len(inputs.Visuals) != 0 {
		t.Fatal("semantic metadata health was dropped or fabricated successful checks", inputs, e)
	}
	if _, e = native.Pin(component, ""); e == nil {
		t.Fatal("ordinary authoring accepted unresolved metadata")
	}
	// Current whiteboard health is independently readable even with malformed
	// unrelated inventory when no appearance/source read is needed.
	plain := appearance
	plain.Element = ""
	n := (&DeprecationTargets{Root: root, SagaID: "test"}).Observe(plain)
	c := NewDeprecationTargetCaptureContext(context.Background(), root, "test", source)
	if got := c.Observe(plain); !reflect.DeepEqual(got, n) {
		t.Fatal("unconsumed inventory changed plain board health")
	}
	if in, e := c.Inputs(); e != nil || len(in.Visuals) != 0 || len(in.Failures) != 0 {
		t.Fatal("plain board acquired unrelated inventory reads", e)
	}
}

func TestDeprecationTargetCaptureDetachesAllNativeInputs(t *testing.T) {
	root, source, appearance, component := deprecationTargetFixture(t)
	capture := NewDeprecationTargetCaptureContext(context.Background(), root, "test", source)
	if capture.Observe(appearance).Status != "current" {
		t.Fatal("appearance fixture is not current")
	}
	if _, e := capture.RelatedCode(component); e != nil {
		t.Fatal(e)
	}
	inputs, e := capture.Inputs()
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(inputs)
	if e != nil || bytes.Contains(b, []byte(source.Repository)) {
		t.Fatal("native input DTO retained a source locator", e)
	}
	if len(inputs.Compositions) != 1 || len(inputs.Visuals) == 0 {
		t.Fatal("native source/check closure missing")
	}
	capture.inputs.Compositions[0].Document.Elements[0].Label = "Borrowed mutation"
	capture.inputs.Visuals[0].Bytes[0] = '!'
	capture.targets.inventory.Records[0].Identity.ID = "Borrowed native metadata mutation"
	if e = os.RemoveAll(source.Repository); e != nil {
		t.Fatal(e)
	}
	for _, visual := range inputs.Visuals {
		if e = visual.ValidateRendered(); e != nil {
			t.Fatal("owned check reopened or shared source", e)
		}
	}
	composition, e := inputs.Compositions[0].Resolve()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = composition.Render(diagram.Options{}); e != nil {
		t.Fatal("owned composition reopened source", e)
	}
	if inputs.Compositions[0].Document.Elements[0].Label == "Borrowed mutation" {
		t.Fatal("borrowed composition mutation changed detached inputs")
	}
}

func TestDeprecationTargetCaptureContextAndReadFailuresRefuseInputs(t *testing.T) {
	root, source, appearance, component := deprecationTargetFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	capture := NewDeprecationTargetCaptureContext(ctx, root, "test", source)
	if _, e := capture.RelatedCode(component); !errors.Is(e, context.Canceled) {
		t.Fatal("cancelled reader performed work", e)
	}
	if _, e := capture.Inputs(); !errors.Is(e, context.Canceled) {
		t.Fatal("cancelled reader produced successful inputs", e)
	}
	ctx, cancel = context.WithCancel(context.Background())
	capture = NewDeprecationTargetCaptureContext(ctx, root, "test", source)
	_ = capture.Observe(appearance)
	cancel()
	if _, e := capture.Inputs(); !errors.Is(e, context.Canceled) {
		t.Fatal("late cancellation gained inputs", e)
	}
	moving := source
	moving.Commit = "HEAD"
	capture = NewDeprecationTargetCaptureContext(context.Background(), root, "test", moving)
	if _, e := capture.Inputs(); e == nil {
		t.Fatal("moving ref was accepted as captured GitSource")
	}
	capture = NewDeprecationTargetCaptureContext(context.Background(), root, "test", source)
	if e := os.RemoveAll(root); e != nil {
		t.Fatal(e)
	}
	if capture.Observe(appearance).Status != "unresolved" {
		t.Fatal("vanished callback root became missing authored content")
	}
	if _, e := capture.Inputs(); e == nil {
		t.Fatal("transient root read failure gained inputs")
	}
}

func TestDeprecationTargetCaptureOriginalSavedSourcesAndLocalAliases(t *testing.T) {
	root, source, appearance, _ := deprecationTargetFixture(t)
	original := &DeprecationTargets{Root: root, SagaID: "test"}
	board, e := LoadWhiteboard(root, "test", "work", "")
	if e != nil {
		t.Fatal(e)
	}
	oldPin := DocumentationLink{Target: board.Document.Elements[1].Source.Target, Revision: board.Document.Elements[1].Source.Revision}
	if _, e = publishLegacyWhiteboardFixture(context.Background(), root, "test", "legacy", "r1", "", "Legacy current files", board.Document); e != nil {
		t.Fatal(e)
	}
	legacyPin, e := original.Pin("urn:change-saga:test:whiteboard:legacy", "cloud/jobs/job")
	if e != nil {
		t.Fatal(e)
	}
	inventory, e := LoadInventory(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	definition := inventory.Pinned(oldPin).TechnicalDefinition
	definition.Name = "Selected current jobs"
	if _, e = WriteTechnicalRevision(context.Background(), root, "test", TechnicalWrite{Kind: KindERD, ID: "jobs", Definition: definition}); e != nil {
		t.Fatal(e)
	}
	source.Commit = commitCurrencyFixture(t, root)
	expected := map[string]DeprecationTargetHealth{}
	for _, pin := range []DeprecationTarget{appearance, legacyPin} {
		expected[pin.Target] = (&DeprecationTargets{Root: root, SagaID: "test"}).Observe(pin)
	}
	archive := filepath.Join(t.TempDir(), "selected.saga")
	if e = os.CopyFS(archive, os.DirFS(root)); e != nil {
		t.Fatal(e)
	}
	if board, e := LoadResolvedWhiteboard(archive, "test", "work", ""); e == nil || board != nil {
		t.Fatal("archive unexpectedly rediscovered original Git history")
	}
	// Original HEAD advances after extraction. Every saved source lookup remains
	// bounded to the supplied original GitSource, while current/legacy metadata
	// and AuditPins aliases stay in the selected current-file tree.
	definition.Name = "Future-only jobs"
	doc := *definition.Diagram
	doc.Elements = append([]diagram.Element{}, doc.Elements...)
	doc.Elements[0].Note = "Future source note"
	definition.Diagram = &doc
	future, e := WriteTechnicalRevision(context.Background(), root, "test", TechnicalWrite{Kind: KindERD, ID: "jobs", Definition: definition})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = PublishWhiteboard(context.Background(), root, "test", "work", "", "", "Future current board", board.Document); e != nil {
		t.Fatal(e)
	}
	commitCurrencyFixture(t, root)
	var detached []DeprecationTargetInputs
	for _, pin := range []DeprecationTarget{appearance, legacyPin} {
		capture := NewDeprecationTargetCaptureContext(context.Background(), archive, "test", source)
		got := capture.Observe(pin)
		if !reflect.DeepEqual(got, expected[pin.Target]) {
			t.Fatalf("selected current/alias health followed original HEAD: %+v / %+v", got, expected[pin.Target])
		}
		inputs, e := capture.Inputs()
		if e != nil {
			t.Fatal(e)
		}
		if len(inputs.Visuals) < 2 || len(inputs.Compositions) != 1 {
			t.Fatal("current and exact saved check closure omitted")
		}
		old := false
		for _, composition := range inputs.Compositions {
			for _, entry := range composition.Sources {
				if entry.Reference.Target == oldPin.Target && entry.Reference.Revision == oldPin.Revision {
					old = true
					if entry.Source.Document == nil || entry.Source.Document.Elements[0].Note != "Original detail" {
						t.Fatal("saved source substituted future/current content")
					}
				}
			}
		}
		if !old {
			t.Fatal("exact saved source pin was discarded")
		}
		detached = append(detached, inputs)
	}
	record, e := currentrecord.Read(filepath.Join(archive, WhiteboardDir, "work"))
	if e != nil {
		t.Fatal(e)
	}
	var invalid WhiteboardRevision
	if e = currentrecord.Project(record.Content, &invalid); e != nil {
		t.Fatal(e)
	}
	invalid.Document.Elements[1].Source.Revision = future.ContentDigest
	record.Content, e = currentrecord.Content(invalid)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.WriteJSON(filepath.Join(archive, WhiteboardDir, "work", currentrecord.Name), record, false); e != nil {
		t.Fatal(e)
	}
	capture := NewDeprecationTargetCaptureContext(context.Background(), archive, "test", source)
	if capture.Observe(appearance).Status != "unresolved" {
		t.Fatal("future-only source selected current replacement")
	}
	if _, e = capture.Inputs(); e == nil {
		t.Fatal("missing required bounded saved source gained inputs")
	}
	if e = os.RemoveAll(archive); e != nil {
		t.Fatal(e)
	}
	if e = os.RemoveAll(source.Repository); e != nil {
		t.Fatal(e)
	}
	for _, inputs := range detached {
		for _, visual := range inputs.Visuals {
			if e = visual.ValidateRendered(); e != nil {
				t.Fatal("saved detached check reopened source", e)
			}
		}
		for _, composition := range inputs.Compositions {
			restored, e := composition.Resolve()
			if e != nil {
				t.Fatal(e)
			}
			if _, e = restored.Render(diagram.Options{}); e != nil {
				t.Fatal("saved detached composition reopened source", e)
			}
		}
	}
}
