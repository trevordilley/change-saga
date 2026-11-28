package server

import (
	"bytes"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPlanDataModelRendersEmptyCanvasStates(t *testing.T) {
	for _, model := range []*saga.PlanDataModel{nil, {Summary: "No relationships change.", Changes: []saga.PlanDataRelationChange{}}, {Changes: []saga.PlanDataRelationChange{{ID: "x", Operation: "create", Relation: "Ownership", After: "A owns B", Rationale: "Scope access."}}}} {
		plan := &saga.Plan{PlanManifest: saga.PlanManifest{ID: "p", Title: "P", DataModel: model}, Target: saga.PlanTarget("app", "p")}
		view, err := makePlanModelView(plan)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := reviewTemplates.ExecuteTemplate(&out, "plan-data-model", &planPageView{Plan: plan, Model: view}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPlanDataModelUsesSharedWhiteboardAndBoundInspectors(t *testing.T) {
	d := diagram.New()
	d.Elements = []diagram.Element{
		{ID: "ownership", Kind: "group", Shape: "section", Label: "Ownership", X: 20, Y: 30, Width: 1000, Height: 500, Style: "normal", Color: "blue"},
		{ID: "account", Kind: "node", Shape: "rect", Label: "Account", Parent: "ownership", X: 40, Y: 100, Width: 220, Height: 100, Style: "normal"},
		{ID: "project", Kind: "node", Shape: "rect", Label: "Project", Parent: "ownership", X: 600, Y: 100, Width: 220, Height: 100, Style: "normal"},
		{ID: "owns", Kind: "edge", From: "account", To: "project", Parent: "ownership", Points: []diagram.Point{{X: 260, Y: 150}, {X: 600, Y: 150}}, Style: "secondary", Head: "arrow"},
	}
	model := &saga.PlanDataModel{Changes: []saga.PlanDataRelationChange{{ID: "owner", Operation: "create", Relation: "Ownership", After: "Account owns Project", Rationale: "<script>unsafe()</script>"}}, Diagram: &d, Bindings: []saga.PlanDataModelBinding{{Change: "owner", Element: "owns"}}}
	if err := saga.ValidatePlanDataModel(model); err != nil {
		t.Fatal(err)
	}
	plan := &saga.Plan{PlanManifest: saga.PlanManifest{ID: "p", Title: "P", DataModel: model}, Target: saga.PlanTarget("app", "p")}
	view, err := makePlanModelView(plan)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := reviewTemplates.ExecuteTemplate(&out, "plan-data-model", &planPageView{Plan: plan, Model: view}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"data-whiteboard-view", "data-whiteboard-viewport", "data-whiteboard-toolbar", "data-plan-model-element=\"owns\"", "data-instance-path=\"ownership/owns\"", "data-from=\"ownership/account\"", "data-to=\"ownership/project\"", "Account owns Project", "&lt;script&gt;"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(out.String(), "<script>unsafe()") {
		t.Fatal("rationale was interpreted as HTML")
	}
	if view.Changes[0].Focus != "ownership" {
		t.Fatal("change index does not focus its authored section")
	}
}
