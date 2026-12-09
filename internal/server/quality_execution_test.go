package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/quality"
)

func TestNativeExecutionPageNavigationProseCodeMappingsAndStaleness(t *testing.T) {
	root := writeAppNavSaga(t)
	doc, err := quality.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	feature := doc.Features[0].ID
	value := quality.Execution{Schema: quality.ExecutionSchemaURL, Version: 5, Title: "Run the smoke suite", Blocks: []quality.ExecutionBlock{
		{ID: "requirements", Kind: "instructions", Prose: "Use **Node 24** and a local fixture.\n\nNever put credentials here."},
		{ID: "prepare", Kind: "setup", Shell: "export APP_ENV=test"},
		{ID: "smoke", Kind: "invocation", Cwd: "apps/web", Shell: "./smoke.sh --label 'checkout'\nprintf '<script>'", Tests: []quality.ExecutionMapping{{TestCase: "urn:change-saga:shop:test-case:missing", TestRevision: "sha256:" + strings.Repeat("a", 64)}}},
	}}
	if _, err := quality.SetExecution(root, feature, value, false); err != nil {
		t.Fatal(err)
	}
	application := &app{root: root, sourceDir: root, template: serverTemplate(t)}
	recorder := httptest.NewRecorder()
	newMux(application).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, executionHref(feature), nil))
	body := recorder.Body.String()
	if recorder.Code != 200 {
		t.Fatalf("%d: %s", recorder.Code, body)
	}
	for _, want := range []string{"data-quality-execution-page", "Run the smoke suite", "<strong>Node 24</strong>", "./smoke.sh", "apps/web", "missing or conflicted test definition", "Canonical test cases"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s", want)
		}
	}
	if strings.Contains(body, "printf '<script>'") {
		t.Fatal("shell interpreted as HTML")
	}
	if !strings.Contains(body, `href="`+executionHref(feature)+`"`) {
		t.Fatal("execution missing from Quality navigation")
	}
	// Canonical execution URNs must open their own native page.
	recorder = httptest.NewRecorder()
	newMux(application).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/records/"+quality.ExecutionTarget(doc.SagaID, feature), nil))
	if recorder.Code != http.StatusFound {
		t.Fatalf("record route: %d %s", recorder.Code, recorder.Body.String())
	}
}
