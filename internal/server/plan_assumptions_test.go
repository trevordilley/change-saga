package server

import (
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPlanAssumptionsKeepUncollectedNoneAndRefutedDistinct(t *testing.T) {
	fixture := newServerReviewFixture(t)
	root := fixture.root
	addServerPlan(t, root, "premises")
	id := serverSagaID(t, root)
	addServerTask(t, root, "premises", "work", "urn:change-saga:"+id+":story:missing")
	document, _, err := saga.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	plan := document.FindPlan("premises")
	mux := newMux(&app{root: root, sourceDir: fixture.repo, template: serverTemplate(t)})
	status, body := technicalGet(t, mux, "/plans/premises/assumptions")
	if status != 200 || !strings.Contains(body, `data-plan-assumptions-uncollected`) {
		t.Fatalf("uncollected: %d %s", status, body)
	}
	plan.Assumptions = &saga.PlanAssumptions{HumanInput: "Synthetic human response in this test", Initial: []saga.PlanAssumption{}, Outcome: []saga.PlanAssumption{}}
	path := filepath.Join(plan.Directory, saga.PlanManifestName)
	writeServerJSON(t, path, plan.PlanManifest)
	status, body = technicalGet(t, mux, "/plans/premises/assumptions")
	if status != 200 || strings.Contains(body, `data-plan-assumptions-uncollected`) || !strings.Contains(body, "identified no Assumptions") || !strings.Contains(body, "identified no Expectations") {
		t.Fatalf("explicit none: %d %s", status, body)
	}
	plan.Assumptions.Initial = []saga.PlanAssumption{{ID: "premise", Title: "Existing premise", Statement: "<script>unsafe()</script>", Tasks: []string{"work"}, Check: "Run the scoped probe", IfFalse: "Revisit the chosen approach", Status: "refuted", Evidence: "The probe contradicted the premise"}}
	plan.Assumptions.Outcome = []saga.PlanAssumption{{ID: "outcome", Title: "Expected consequence", Statement: "The human-agreed result holds", Check: "Compare to the agreed baseline", IfFalse: "Further implementation is needed"}}
	writeServerJSON(t, path, plan.PlanManifest)
	status, body = technicalGet(t, mux, "/plans/premises/assumptions")
	for _, want := range []string{`<h2>Assumptions</h2>`, `<h2>Expectations</h2>`, `Assumption: Existing premise`, `data-plan-assumption="premise"`, `data-assumption-status="refuted"`, `data-assumption-status="unverified"`, `data-plan-assumption-warning`, `href="/plans/premises/tasks/work"`, `&lt;script&gt;unsafe()`} {
		if status != 200 || !strings.Contains(body, want) {
			t.Fatalf("missing %q at %d", want, status)
		}
	}
	if strings.Contains(body, "<script>unsafe()") {
		t.Fatal("assumption text interpreted as HTML")
	}
	redirect := httptest.NewRecorder()
	target := plan.Target + ":assumption:premise"
	mux.ServeHTTP(redirect, httptest.NewRequest("GET", "/records/"+url.PathEscape(target), nil))
	if redirect.Code != 302 || redirect.Header().Get("Location") != planAssumptionHref(plan.ID, target) {
		t.Fatal("assumption URN did not open its own card")
	}
	status, body = technicalGet(t, mux, "/plans/premises/tasks/work")
	if status != 200 || !strings.Contains(body, `data-task-assumptions`) || !strings.Contains(body, "/plans/premises/assumptions#") || !strings.Contains(body, "Expectation: Expected consequence") {
		t.Fatal("missing Task backlinks or Plan-wide outcome")
	}
	status, body = technicalGet(t, mux, "/plans/premises")
	if status != 200 || !strings.Contains(body, `data-plan-assumption-warning`) {
		t.Fatal("overview hid refutation")
	}
}
