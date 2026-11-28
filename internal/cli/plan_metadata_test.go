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

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func TestPlanSetEditsMetadataTogetherAndPreservesContent(t *testing.T) {
	root := newPlanFixture(t).root
	run(t, Plan, "add-phase", "--plan", "first", "--id", "gate", "--title", "Design review", "--checkpoint", root)
	run(t, Plan, "expect", "--plan", "first", "--checkpoint", "gate", "--id", "access", "--statement", "Access is approved", root)
	beforePlan := loadedPlan(t, root, "first")
	before := entityFiles(t, root)
	args := []string{"set", "--plan", beforePlan.Target, "--title", "Updated scope", "--objective", "Explain the approved access levels.", "--checkpoint-passer", "person", "--json"}
	var out bytes.Buffer
	if err := Plan(context.Background(), append(append([]string{}, args...), "--dry-run", root), &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, entityFiles(t, root)) {
		t.Fatal("dry-run changed files")
	}
	out.Reset()
	if err := Plan(context.Background(), append(args, root), &out); err != nil {
		t.Fatal(err)
	}
	var result contentEditOutput
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || !result.OK || len(result.Paths) != 2 {
		t.Fatalf("result: %s (%v)", &out, err)
	}
	after := loadedPlan(t, root, "first")
	want := beforePlan.PlanManifest
	want.Title, want.CheckpointPasser = "Updated scope", "person"
	if !reflect.DeepEqual(after.PlanManifest, want) || after.Deck.Title != want.Title || after.Deck.Objective != "Explain the approved access levels." {
		t.Fatalf("metadata not updated coherently: %+v / %+v", after.PlanManifest, after.Deck.DeckManifest)
	}
	delete(before, filepath.Join(saga.PlansDir, "first.plan", "plan.json"))
	delete(before, filepath.FromSlash(beforePlan.Deck.Path))
	remaining := entityFiles(t, root)
	delete(remaining, filepath.Join(saga.PlansDir, "first.plan", "plan.json"))
	delete(remaining, filepath.FromSlash(beforePlan.Deck.Path))
	if !reflect.DeepEqual(before, remaining) {
		t.Fatal("metadata edit changed unrelated authored data")
	}
	unchanged := entityFiles(t, root)
	out.Reset()
	if err := Plan(context.Background(), append(args, root), &out); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || !result.Replayed || !reflect.DeepEqual(unchanged, entityFiles(t, root)) {
		t.Fatalf("same-value edit should not write: %s (%v)", &out, err)
	}
}

func TestPlanSetRejectsInvalidMetadataWithoutWrites(t *testing.T) {
	root := newPlanFixture(t).root
	for _, flags := range [][]string{
		{}, {"--title", " "}, {"--objective", ""}, {"--objective", strings.Repeat("界", 241)},
		{"--title", "New", "--checkpoint-passer", "anyone"},
		{"--plan", "urn:change-saga:other:plan:first", "--title", "Cross Saga"},
	} {
		before := entityFiles(t, root)
		args := append([]string{"set", "--plan", "first"}, flags...)
		var out bytes.Buffer
		if err := Plan(context.Background(), append(args, "--json", root), &out); err == nil {
			t.Fatalf("accepted %v", flags)
		}
		if !json.Valid(out.Bytes()) || !reflect.DeepEqual(before, entityFiles(t, root)) {
			t.Fatalf("invalid edit changed data or emitted invalid JSON: %v / %s", flags, &out)
		}
	}
}

func TestPlanSetPreservesOmittedFieldsAndRefusesDelivered(t *testing.T) {
	root := newPlanFixture(t).root
	before := loadedPlan(t, root, "first")
	run(t, Plan, "set", "--plan", "first", "--objective", "A revised objective", root)
	after := loadedPlan(t, root, "first")
	if !reflect.DeepEqual(before.PlanManifest, after.PlanManifest) || before.Deck.Title != after.Deck.Title {
		t.Fatal("objective-only edit changed Plan fields")
	}
	run(t, Plan, "set", "--plan", "first", "--title", "A revised title", root)
	if loadedPlan(t, root, "first").Deck.Objective != "A revised objective" {
		t.Fatal("title-only edit changed objective")
	}
	// A delivered Plan stays immutable even for display metadata.
	path := filepath.Join(root, saga.PlansDir, "first.plan", "plan.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["delivered_at"] = "2026-11-01T00:00:00Z"
	data, _ := json.Marshal(manifest)
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	files := entityFiles(t, root)
	if msg := refused(t, planCommand, "set", "--plan", "first", "--title", "Too late", root); !strings.Contains(msg, "delivered") {
		t.Fatal(msg)
	}
	if !reflect.DeepEqual(files, entityFiles(t, root)) {
		t.Fatal("delivered edit wrote data")
	}
}

func TestPlanDataModelRoundTripAndPublicationGuards(t *testing.T) {
	root := newPlanFixture(t).root
	run(t, Plan, "add-phase", "--plan", "first", "--id", "gate", "--title", "Review", "--checkpoint", root)
	input := filepath.Join(t.TempDir(), "relationships.json")
	body := `{"summary":"Make ownership explicit.","changes":[{"id":"ownership","operation":"create","relation":"Account owns Project","after":"One Account owns many Projects","rationale":"Keep ownership consistent."}]}`
	if err := os.WriteFile(input, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	before := entityFiles(t, root)
	run(t, Plan, "set", "--plan", "first", "--data-model-source", input, "--dry-run", "--json", root)
	if !reflect.DeepEqual(before, entityFiles(t, root)) {
		t.Fatal("preview wrote data")
	}
	run(t, Plan, "set", "--plan", "first", "--data-model-source", input, "--json", root)
	found := loadedPlan(t, root, "first")
	if found.DataModel == nil || len(found.DataModel.Changes) != 1 || len(found.Phases) != 1 || found.Phases[0].Checkpoint == nil {
		t.Fatalf("lost assessment or gate: %+v", found.PlanManifest)
	}
	stable := entityFiles(t, root)
	run(t, Plan, "set", "--plan", "first", "--data-model-source", input, "--json", root)
	if !reflect.DeepEqual(stable, entityFiles(t, root)) {
		t.Fatal("same assessment rewrote files")
	}
	run(t, Plan, "set", "--plan", "first", "--title", "New title", root)
	if !reflect.DeepEqual(found.DataModel, loadedPlan(t, root, "first").DataModel) {
		t.Fatal("title edit lost assessment")
	}
	native := strings.TrimSuffix(body, "}") + `,"diagram":{"version":1,"width":1280,"height":720,"elements":[{"id":"account","kind":"node","shape":"rect","label":"Account","x":20,"y":30,"width":220,"height":100,"style":"normal"},{"id":"project","kind":"node","shape":"rect","label":"Project","x":500,"y":30,"width":220,"height":100,"style":"normal"},{"id":"owns","kind":"edge","from":"account","to":"project","points":[{"x":240,"y":80},{"x":500,"y":80}],"style":"secondary","head":"arrow"}]},"bindings":[{"change":"ownership","element":"owns"}]}`
	if err := os.WriteFile(input, []byte(native), 0600); err != nil {
		t.Fatal(err)
	}
	before = entityFiles(t, root)
	run(t, Plan, "set", "--plan", "first", "--data-model-source", input, "--dry-run", root)
	if !reflect.DeepEqual(before, entityFiles(t, root)) {
		t.Fatal("whiteboard preview published source")
	}
	run(t, Plan, "set", "--plan", "first", "--data-model-source", input, root)
	authored := loadedPlan(t, root, "first").DataModel
	if authored.Diagram == nil || len(authored.Bindings) != 1 || authored.Bindings[0].Element != "owns" {
		t.Fatal("whiteboard and bindings did not publish together")
	}
	var nativeQuery bytes.Buffer
	if err := queryPlan([]string{"--saga", root, "--plan", "first"}, &nativeQuery); err != nil || !strings.Contains(nativeQuery.String(), `"diagram"`) || !strings.Contains(nativeQuery.String(), `"bindings"`) {
		t.Fatalf("query omitted the authored board: %v %s", err, &nativeQuery)
	}
	broken := strings.Replace(native, `"element":"owns"`, `"element":"absent"`, 1)
	if err := os.WriteFile(input, []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	before = entityFiles(t, root)
	refused(t, planCommand, "set", "--plan", "first", "--data-model-source", input, root)
	if !reflect.DeepEqual(before, entityFiles(t, root)) {
		t.Fatal("invalid binding damaged the published whiteboard")
	}
	for _, bad := range []string{`null`, `{"changes":[]}`, `{"changes":[],"summary":"None","extra":true}`} {
		if err := os.WriteFile(input, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		before := entityFiles(t, root)
		refused(t, planCommand, "set", "--plan", "first", "--data-model-source", input, root)
		if !reflect.DeepEqual(before, entityFiles(t, root)) {
			t.Fatal("invalid assessment changed files")
		}
	}
	if err := os.WriteFile(input, []byte(`{"summary":"Only presentation changes.","changes":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	run(t, Plan, "set", "--plan", "first", "--data-model-source", input, root)
	if len(loadedPlan(t, root, "first").DataModel.Changes) != 0 {
		t.Fatal("explicit no-change assessment did not replace list")
	}
	var output bytes.Buffer
	if err := queryPlan([]string{"--saga", root, "--plan", "first"}, &output); err != nil || !strings.Contains(output.String(), `"data_model"`) || !strings.Contains(output.String(), "Only presentation") {
		t.Fatalf("query lost model: %v %s", err, &output)
	}
}

func TestPlanDataModelCanonicalSourcesResolveBeforePreviewOrPublication(t *testing.T) {
	fixture := newPlanFixture(t)
	inventory, err := testfixture.WriteInventoryFixture(context.Background(), fixture.root, fixture.repo)
	if err != nil {
		t.Fatal(err)
	}
	pin := inventory.Pins["job"]
	d := diagram.New()
	d.Elements = []diagram.Element{{ID: "existing", Kind: "node", Shape: "rect", Label: "Existing context", X: 20, Y: 20, Width: 400, Height: 150, Style: "normal", Source: &diagram.SourceReference{Target: pin.Target, Revision: pin.Revision}}}
	model := saga.PlanDataModel{Summary: "Show assessed context without changing relationships.", Changes: []saga.PlanDataRelationChange{}, Diagram: &d}
	input := filepath.Join(t.TempDir(), "model.json")
	save := func() {
		t.Helper()
		data, _ := json.Marshal(model)
		if err := os.WriteFile(input, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save()
	before := entityFiles(t, fixture.root)
	run(t, Plan, "set", "--plan", "first", "--data-model-source", input, "--dry-run", fixture.root)
	if !reflect.DeepEqual(before, entityFiles(t, fixture.root)) {
		t.Fatal("preview wrote sources")
	}
	run(t, Plan, "set", "--plan", "first", "--data-model-source", input, fixture.root)
	if loadedPlan(t, fixture.root, "first").DataModel.Diagram.Elements[0].Source.Revision != pin.Revision {
		t.Fatal("lost assessed baseline")
	}
	published := entityFiles(t, fixture.root)
	for _, source := range []diagram.SourceReference{
		{Target: pin.Target, Revision: "sha256:" + strings.Repeat("f", 64)},
		{Target: strings.Replace(pin.Target, ":data-entity:", ":data-entity:absent-", 1), Revision: pin.Revision},
	} {
		model.Diagram.Elements[0].Source = &source
		save()
		for _, preview := range []bool{true, false} {
			args := []string{"set", "--plan", "first", "--data-model-source", input}
			if preview {
				args = append(args, "--dry-run")
			}
			args = append(args, fixture.root)
			if msg := refused(t, planCommand, args...); !strings.Contains(msg, "baseline") {
				t.Fatal(msg)
			}
			if !reflect.DeepEqual(published, entityFiles(t, fixture.root)) {
				t.Fatal("invalid source changed authored records")
			}
		}
	}
	model.Diagram.Elements[0].Source = &diagram.SourceReference{Target: pin.Target, Revision: pin.Revision}
	model.Diagram.Elements = append(model.Diagram.Elements,
		diagram.Element{ID: "endpoint", Kind: "node", Shape: "rect", Label: "Destination", X: 600, Y: 20, Width: 200, Height: 150, Style: "normal"},
		diagram.Element{ID: "edge", Kind: "edge", From: "existing", To: "endpoint", Points: []diagram.Point{{X: 420, Y: 95}, {X: 600, Y: 95}}, Style: "normal", Source: &diagram.SourceReference{Target: pin.Target, Revision: pin.Revision, Relationship: "absent"}},
	)
	save()
	if msg := refused(t, planCommand, "set", "--plan", "first", "--data-model-source", input, fixture.root); !strings.Contains(msg, "relationship absent") {
		t.Fatal(msg)
	}
	if !reflect.DeepEqual(published, entityFiles(t, fixture.root)) {
		t.Fatal("unknown relationship changed Plan")
	}

}
