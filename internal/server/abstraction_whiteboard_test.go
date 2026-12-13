package server

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func TestAbstractionNamedWhiteboardInteractiveMetadata(t *testing.T) {
	root, repo := termSaga(t)
	if _, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo); err != nil {
		t.Fatal(err)
	}
	current, err := requirements.LoadWhiteboard(root, "test", "data-model", "")
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := requirements.WhiteboardContentDigest(*current)
	ops, _ := diagram.DecodeOperations([]byte(`[{"op":"level-add","id":"only","set":{"name":"One level","zoom":1}}]`))
	if _, err := requirements.EditWhiteboardAbstraction(context.Background(), root, "test", "data-model", digest, ops, false); err != nil {
		t.Fatal(err)
	}
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	a := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	view := a.makeNamedWhiteboardView(context.Background(), inventory, "data-model", "")
	if view == nil || view.Note != "" {
		t.Fatal("opted-in board unavailable", view)
	}
	var meta struct {
		Abstraction *diagram.Abstraction      `json:"abstraction"`
		Scene       *diagram.AbstractionScene `json:"scene"`
	}
	if err = json.Unmarshal([]byte(view.Abstraction), &meta); err != nil || meta.Abstraction == nil || meta.Scene == nil {
		t.Fatal("missing runtime contract", err)
	}
	if !strings.Contains(string(view.Visual), "data-abstraction-representation") || strings.Contains(string(view.Visual), `data-diagram-detail="field" display="none"`) {
		t.Fatal("source enhancement hid fixed detail")
	}
	var out bytes.Buffer
	if err := reviewTemplates.ExecuteTemplate(&out, "whiteboard-start", view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "data-whiteboard-abstraction=") || !strings.Contains(out.String(), "One level") {
		t.Fatal("runtime metadata not delivered")
	}
}
func TestAbstractionPlanModelInteractiveMetadata(t *testing.T) {
	d := diagram.New()
	d.Abstraction = &diagram.Abstraction{Version: 1, InitialLevel: "detail", Levels: []diagram.AbstractionLevel{{ID: "overview", Name: "Overview", Zoom: 1}, {ID: "detail", Name: "Detail", Zoom: 2}}}
	d.Elements = []diagram.Element{
		{ID: "summary", Kind: "node", Shape: "rect", Label: "Summary", Width: 400, Height: 200, Style: "normal", Visibility: "overview", Abstraction: &diagram.ElementAbstraction{Through: "overview"}},
		{ID: "child", Kind: "node", Shape: "rect", Label: "Child", Width: 200, Height: 100, Style: "normal", Abstraction: &diagram.ElementAbstraction{From: "detail", Expands: "summary"}},
	}
	model := &saga.PlanDataModel{Summary: "Reveal ownership", Changes: []saga.PlanDataRelationChange{{ID: "detail", Operation: "create", Relation: "Detail", After: "A reveals B", Rationale: "Preserve context"}}, Diagram: &d, Bindings: []saga.PlanDataModelBinding{{Change: "detail", Element: "child"}}}
	plan := &saga.Plan{PlanManifest: saga.PlanManifest{ID: "p", Title: "P", DataModel: model}, Target: saga.PlanTarget("app", "p")}
	view, err := makePlanModelView(plan)
	if err != nil {
		t.Fatal(err)
	}
	if view.Whiteboard.Abstraction == "" {
		t.Fatal("Plan Data Model omitted the shared runtime scene")
	}
	var out bytes.Buffer
	if err = reviewTemplates.ExecuteTemplate(&out, "plan-data-model", &planPageView{Plan: plan, Model: view}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"data-whiteboard-abstraction=", `data-abstraction-representation="child"`, `pointer-events="none"`} {
		if !strings.Contains(out.String(), want) {
			t.Fatal("missing Plan metadata", want)
		}
	}
}
