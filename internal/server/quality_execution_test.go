package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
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

func TestProjectQualityDirectoryBankAndSharedCaseReader(t *testing.T) {
	root := writeAppNavSaga(t)
	bank := quality.TestBank{Schema: quality.BankSchemaURL, Version: 5, ID: "ios", Title: "iOS automation", Template: "{{.Bank.Platform}}:{{range .Tests}}{{.Selector}}{{end}}", Platform: "ios", Runtime: "Xcode", Tests: []quality.AutomatedTest{{ID: "checkout", Title: "Checkout suite", Selector: "CheckoutSmoke", Level: "e2e", Cases: []quality.ExecutionMapping{{TestCase: "urn:change-saga:shop:test-case:missing", TestRevision: "sha256:" + strings.Repeat("a", 64)}}, Code: []coderef.Reference{{Commit: strings.Repeat("b", 40), Path: "ios/CheckoutTests.swift", Digest: "sha256:" + strings.Repeat("c", 64)}}}}, Blocks: []quality.ExecutionBlock{{ID: "requirements", Kind: "instructions", Prose: "Install **Xcode** and a simulator."}, {ID: "suite", Kind: "invocation", Cwd: "ios", Shell: "./test.sh --suite checkout", AutomatedTests: []string{"checkout"}}}}
	if _, err := quality.SetBank(root, bank, false); err != nil {
		t.Fatal(err)
	}
	application := &app{root: root, sourceDir: root, template: serverTemplate(t)}
	for _, path := range []string{"/quality", "/quality/test-cases", "/quality/automated-testing", "/quality/banks/ios"} {
		r := httptest.NewRecorder()
		newMux(application).ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		if r.Code != 200 {
			t.Fatalf("%s: %d %s", path, r.Code, r.Body.String())
		}
		if !strings.Contains(r.Body.String(), `href="/quality"`) {
			t.Fatal("global Quality missing from sidebar")
		}
		if path == "/quality/banks/ios" {
			for _, text := range []string{"Output template", "{{.Bank.Platform}}", "CheckoutSmoke", "Automated implementations", "iOS automation", "e2e", "Xcode", "Canonical test cases", "missing or conflicted test definition"} {
				if !strings.Contains(r.Body.String(), text) {
					t.Fatalf("missing %s", text)
				}
			}
		}
	}
	r := httptest.NewRecorder()
	newMux(application).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/records/"+quality.AutomatedTestTarget("shop", "ios", "checkout"), nil))
	if r.Code != http.StatusFound || r.Header().Get("Location") != "/quality/banks/ios#test-checkout" {
		t.Fatalf("bank record route: %d %s", r.Code, r.Header())
	}
}

func TestProjectQualitySidebarKeepsCatalogInDirectory(t *testing.T) {
	doc := quality.Document{SagaID: "test"}
	for _, id := range []string{"one", "two", "three"} {
		doc.TestCases = append(doc.TestCases, quality.TestCase{Identity: quality.TestCaseIdentity{ID: id}})
	}
	nav := projectQualityNav(doc, "two")
	if len(nav.Children[0].Children) != 1 || nav.Children[0].Children[0].Href != "/tests/two" {
		t.Fatalf("sidebar expanded unrelated cases: %+v", nav.Children[0])
	}
	if nav = projectQualityNav(doc, ""); len(nav.Children[0].Children) != 0 {
		t.Fatal("directory sidebar contains the whole catalog")
	}
}

func TestProjectQualityMappingScopeAndStepLinksInBothDirections(t *testing.T) {
	root := writeAppNavSaga(t)
	result, err := quality.AddTestCase(root, quality.AddTestCaseInput{ID: "mapping-scope", Definition: quality.Definition{Title: "Mapping scope", CoverageKinds: []quality.CoverageKind{quality.CoveragePositive}, Automation: quality.AutomationAutomated, Steps: []quality.Step{{ID: "one", Action: "One", ExpectedResult: "Valid"}, {ID: "two", Action: "Two", ExpectedResult: "Valid"}, {ID: "three", Action: "Three", ExpectedResult: "Valid"}}, ExpectedResult: "Valid"}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := quality.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var pin string
	for _, c := range doc.TestCases {
		if c.Identity.ID == "mapping-scope" {
			pin = c.RevisionHeads[0]
		}
	}
	bank := quality.TestBank{Schema: quality.BankSchemaURL, Version: 5, ID: "scope", Title: "Scope bank", Platform: "web", Template: "{{join .Selectors \",\"}}", Tests: []quality.AutomatedTest{{ID: "partial", Title: "Partial implementation", Level: "e2e", Selector: "partial", Cases: []quality.ExecutionMapping{{TestCase: result.URN, TestRevision: pin, Steps: []string{"one", "three"}}}, Code: []coderef.Reference{{Commit: strings.Repeat("b", 40), Path: "test.go", Digest: "sha256:" + strings.Repeat("c", 64)}}}, {ID: "whole", Title: "Whole implementation", Level: "e2e", Selector: "whole", Cases: []quality.ExecutionMapping{{TestCase: result.URN, TestRevision: pin}}, Code: []coderef.Reference{{Commit: strings.Repeat("b", 40), Path: "test.go", Digest: "sha256:" + strings.Repeat("c", 64)}}}}}
	if _, err := quality.SetBank(root, bank, false); err != nil {
		t.Fatal(err)
	}
	application := &app{root: root, sourceDir: root, template: serverTemplate(t)}
	for _, path := range []string{"/quality/banks/scope", "/tests/mapping-scope"} {
		r := httptest.NewRecorder()
		newMux(application).ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		body := r.Body.String()
		if r.Code != 200 {
			t.Fatalf("%s: %d %s", path, r.Code, body)
		}
		for _, text := range []string{"Mapped steps (2 of 3 current steps)", "Whole case (all steps)", `href="/tests/mapping-scope#step-one"`, `href="/tests/mapping-scope#step-three"`} {
			if !strings.Contains(body, text) {
				t.Fatalf("%s missing %s", path, text)
			}
		}
		if strings.Contains(body, `href="/tests/mapping-scope#step-two"`) {
			t.Fatalf("%s invented a mapped step", path)
		}
	}
}
