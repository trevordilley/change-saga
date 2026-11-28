package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func TestPlanModelLinksOnlyExactEntityAppearancesInOverallERD(t *testing.T) {
	root, repo := termSaga(t)
	pins, err := testfixture.WriteERDWhiteboardFixture(context.Background(), root, repo)
	if err != nil {
		t.Fatal(err)
	}
	addServerPlan(t, root, "baseline")
	document, _, err := saga.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	plan := document.FindPlan("baseline")
	pin := pins["local-edit"]
	d := diagram.New()
	// A misleading display name must never change the explicitly selected entity.
	d.Elements = []diagram.Element{{ID: "entity", Kind: "node", Shape: "rect", Label: "Cloud record", X: 20, Y: 20, Width: 400, Height: 160, Style: "normal", Source: &diagram.SourceReference{Target: pin.Target, Revision: pin.Revision}}}
	plan.DataModel = &saga.PlanDataModel{Summary: "Inspect existing context; no relationships change.", Changes: []saga.PlanDataRelationChange{}, Diagram: &d}
	writeServerJSON(t, plan.Directory+"/"+saga.PlanManifestName, plan.PlanManifest)
	a := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	mux := newMux(a)
	status, body := technicalGet(t, mux, "/plans/baseline/data-model")
	if status != 200 {
		t.Fatalf("%d %s", status, body)
	}
	for _, want := range []string{`data-plan-model-element="entity"`, `data-plan-model-source="` + pin.Target + `"`, `data-plan-model-source-state="current"`, "View assessed definition", "View in overall ERD", "focus=local%2Flocal-edit", "content_digest=sha256"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(body, "focus=cloud%2Fpostgres%2Fcloud-record") || strings.Contains(body, "focus=local%2Flocal-note") {
		t.Fatal("matched labels or annotations rather than the exact entity")
	}
	resolver := a.planModelSources(httptest.NewRequest("GET", "/plans/baseline/data-model", nil), plan, "test")
	edge := diagram.SourceReference{Target: pins["cloud-record"].Target, Revision: pins["cloud-record"].Revision, Relationship: "sync"}
	resolved := resolver(edge)
	if len(resolved.ERD) != 1 || resolved.ERD[0].Title != "sync" || resolved.State != "current" {
		t.Fatalf("relationship did not retain its owner and ID: %+v", resolved)
	}
	edge.Relationship = "missing"
	if missing := resolver(edge); missing.State != "unresolved" || missing.Href != "" || len(missing.ERD) != 0 {
		t.Fatal("invented missing relationship")
	}
	// Replacing the overall board cannot reinterpret an earlier exact link.
	board, err := requirements.LoadWhiteboard(root, "test", "data-model", "")
	if err != nil {
		t.Fatal(err)
	}
	digest := whiteboardContentDigest(*board)
	commitServerDocumentation(t, root)
	replacement := diagram.New()
	replacement.Elements = []diagram.Element{{ID: "other", Kind: "node", Shape: "rect", Label: "Local edit", X: 20, Y: 20, Width: 400, Height: 160, Style: "normal"}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "data-model", "", "", "Different drawing", replacement); err != nil {
		t.Fatal(err)
	}
	exact := whiteboardFocusHref(whiteboardHref("data-model", digest), "local/local-edit")
	status, body = technicalGet(t, mux, exact)
	if status != 200 || !strings.Contains(body, `data-frame-path="local"`) {
		t.Fatalf("exact old ERD lost: %d", status)
	}
	status, body = technicalGet(t, mux, "/plans/baseline/data-model")
	if status != 200 || strings.Contains(body, `data-plan-model-erd href=`) || !strings.Contains(body, "not depicted") {
		t.Fatal("missing appearance silently matched another source")
	}
	// An unavailable digest stays explicit, and never links to a different entity value.
	plan.DataModel.Diagram.Elements[0].Source.Revision = "sha256:" + strings.Repeat("f", 64)
	writeServerJSON(t, plan.Directory+"/"+saga.PlanManifestName, plan.PlanManifest)
	status, body = technicalGet(t, mux, "/plans/baseline/data-model")
	if status != 200 || !strings.Contains(body, `data-plan-model-source-state="unresolved"`) || strings.Contains(body, `data-plan-model-definition href=`) {
		t.Fatal("unavailable source was substituted")
	}
}
