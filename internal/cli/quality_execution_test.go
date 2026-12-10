package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/livingapp"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/saga"
)

// The comparison contains C# source, not a Go package or named review. Runner
// syntax, cwd, output language and selection granularity belong to each bank.
func TestQualityDiffEmitsAuthoredDotnetNodeAndJavaTemplates(t *testing.T) {
	files := map[string]string{
		"src/Checkout.cs":                              "public class Checkout { public int Total() => 1; }\n",
		"src/Unrelated.cs":                             "public class Unrelated {}\n",
		"tests/Checkout.Tests/CheckoutTests.cs":        "public class CheckoutTests { /* authored suite */ }\n",
		"apps/web/checkout.spec.ts":                    "// authored Playwright suite\n",
		"services/api/src/test/java/CheckoutTest.java": "class CheckoutTest {}\n",
	}
	repo, base := sourceRepo(t, files)
	git(t, repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	files["src/Checkout.cs"] = "public class Checkout { public int Total() => 2; }\n"
	writeFile(t, filepath.Join(repo, "src/Checkout.cs"), files["src/Checkout.cs"])
	git(t, repo, "add", "src/Checkout.cs")
	git(t, repo, "commit", "-m", "Change C# checkout")
	head := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))
	root := filepath.Join(repo, "app.saga")
	run(t, Init, "--repo", repo, "--id", "app", root)
	addTestApp(t, root)
	for _, id := range []string{"checkout", "unrelated"} {
		story := "urn:change-saga:app:story:" + id
		caseID := "urn:change-saga:app:test-case:" + id
		run(t, Story, "add", "--feature", testFeature, "--id", id, "--title", id, "--persona", personaURNFor("app"), "--statement", "As a user I can verify "+id, "--criterion", "value=The value is correct", root)
		runQuality(t, "", "test-case", "add", root, "--id", id, "--title", id, "--kind", "positive", "--step", `{"id":"assert","action":"Check value","expected_result":"Correct"}`, "--expected-result", "Correct")
		run(t, Relation, "add", "--feature", testFeature, "--id", id+"-verifies", "--type", "verifies", "--from", caseID, "--to", story+":criterion:value", "--rationale", "Checks the value", root)
	}
	runQuality(t, "", "evidence", "add", root, "--test", "urn:change-saga:app:test-case:checkout", "--role", "test_implementation", "--repo", repo, "--code", head+":tests/Checkout.Tests/CheckoutTests.cs")
	doc, err := quality.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	pins := map[string]string{}
	for _, c := range doc.TestCases {
		pins[c.Identity.ID] = c.RevisionHeads[0]
	}
	ref := func(path string) coderef.Reference {
		return coderef.Reference{Commit: head, Path: path, Digest: sha256Digest(files[path])}
	}
	for _, example := range []struct{ id, runtime, source, selector, template, want string }{
		{"dotnet", ".NET / xUnit", "tests/Checkout.Tests/CheckoutTests.cs", "FullyQualifiedName~CheckoutTests|Category=Smoke",
			"#!/bin/sh\nset -e\ncd 'tests/Checkout.Tests'\ndotnet restore\ndotnet test --no-restore --filter {{shquote (join .Selectors \"|\")}}\n",
			"#!/bin/sh\nset -e\ncd 'tests/Checkout.Tests'\ndotnet restore\ndotnet test --no-restore --filter 'FullyQualifiedName~CheckoutTests|Category=Smoke'\n"},
		{"node", "Node / Playwright", "apps/web/checkout.spec.ts", "@checkout's smoke",
			"cd 'apps/web'\nnpx playwright test --grep {{shquote (join .Selectors \"|\")}}\n",
			"cd 'apps/web'\nnpx playwright test --grep '@checkout'\"'\"'s smoke'\n"},
		{"java", "Java / Gradle", "services/api/src/test/java/CheckoutTest.java", "com.example.CheckoutTest",
			"cd 'services/api'\n./gradlew test{{range .Selectors}} --tests {{shquote .}}{{end}}\n",
			"cd 'services/api'\n./gradlew test --tests 'com.example.CheckoutTest'\n"},
		{"manifest", "Custom wrapper input", "tests/Checkout.Tests/CheckoutTests.cs", `tests\Checkout.Tests\CheckoutTests.cs`,
			"{{json .Selectors}}\n", "[\"tests\\\\Checkout.Tests\\\\CheckoutTests.cs\"]\n"},
		{"powershell", ".NET / PowerShell", "tests/Checkout.Tests/CheckoutTests.cs", "FullyQualifiedName~CheckoutTests",
			"$selectors = ConvertFrom-Json -InputObject @'\n{{json .Selectors}}\n'@\ndotnet test './tests/Checkout.Tests/Checkout.Tests.csproj' --filter ($selectors -join '|')\n",
			"$selectors = ConvertFrom-Json -InputObject @'\n[\"FullyQualifiedName~CheckoutTests\"]\n'@\ndotnet test './tests/Checkout.Tests/Checkout.Tests.csproj' --filter ($selectors -join '|')\n"},
	} {
		bank := quality.TestBank{Schema: quality.BankSchemaURL, Version: 5, ID: example.id, Title: example.id, Platform: "server", Runtime: example.runtime, Template: example.template,
			Tests: []quality.AutomatedTest{
				{ID: "checkout-suite", Title: "Checkout suite", Selector: example.selector, Level: "integration", Cases: []quality.ExecutionMapping{{TestCase: "urn:change-saga:app:test-case:checkout", TestRevision: pins["checkout"]}}, Code: []coderef.Reference{ref(example.source)}, ImplementationUnderTest: []coderef.Reference{ref("src/Checkout.cs")}},
				{ID: "unrelated-suite", Title: "Unrelated suite", Selector: "DO-NOT-SELECT", Level: "unit", Cases: []quality.ExecutionMapping{{TestCase: "urn:change-saga:app:test-case:unrelated", TestRevision: pins["unrelated"]}}, Code: []coderef.Reference{ref("src/Unrelated.cs")}, ImplementationUnderTest: []coderef.Reference{ref("src/Unrelated.cs")}},
			}}
		raw, _ := json.Marshal(bank)
		runQuality(t, string(raw), "bank", "set", root, "--from", "-")
		var out bytes.Buffer
		if err := Quality(context.Background(), []string{"exec", "--against", base, "--head", head, "--repo", repo, "--bank", example.id, root}, &out); err != nil {
			t.Fatalf("%s: %v %s", example.id, err, out.String())
		}
		if out.String() != example.want {
			t.Fatalf("%s output:\n got %q\nwant %q", example.id, out.String(), example.want)
		}
	}
	var out bytes.Buffer
	if err := Quality(context.Background(), []string{"list", "--against", base, "--head", head, "--repo", repo, "--json", root}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	var plan livingapp.ReviewTestPlan
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.Complete || len(plan.Tests) != 1 || len(plan.Execution) != 5 || plan.Tests[0].TestCase != "urn:change-saga:app:test-case:checkout" {
		t.Fatalf("framework-neutral selection: %s", out.String())
	}
	for _, row := range plan.Execution {
		if len(row.TemplateTests) != 1 || row.TemplateTests[0].ID != "checkout-suite" {
			t.Fatalf("unrelated suite selected: %+v", row)
		}
	}
	// A test-only edit selects its implementing entries, rather than every bank
	// sharing the canonical case. An excluded known bank is not an unmapped gap.
	writeFile(t, filepath.Join(repo, "tests/Checkout.Tests/CheckoutTests.cs"), "public class CheckoutTests { /* revised assertions */ }\n")
	git(t, repo, "add", "tests/Checkout.Tests/CheckoutTests.cs")
	git(t, repo, "commit", "-m", "Revise .NET tests only")
	testHead := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))
	for _, bank := range []string{"", "node"} {
		out.Reset()
		args := []string{"list", "--against", head, "--head", testHead, "--repo", repo, "--json"}
		if bank != "" {
			args = append(args, "--bank", bank)
		}
		err := Quality(context.Background(), append(args, root), &out)
		var status *StatusError
		if err != nil && (!errors.As(err, &status) || status.Code != 3) {
			t.Fatal(err, out.String())
		}
		if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
			t.Fatal(err)
		}
		if bank == "" {
			if plan.Complete || len(plan.Tests) != 1 || len(plan.Execution) != 3 {
				t.Fatalf("test-only selection: %s", out.String())
			}
			for _, e := range plan.Execution {
				if e.Bank == "node" || e.Bank == "java" {
					t.Fatalf("unrelated implementation selected: %+v", e)
				}
			}
		} else if !plan.Complete || len(plan.Tests) != 0 || len(plan.Gaps) != 0 {
			t.Fatalf("excluded known source reported unmapped: %s", out.String())
		}
	}
	// A committed recipe edit conservatively selects that bank, despite the
	// product diff's intentional exclusion of Saga-owned documentation.
	git(t, repo, "add", "app.saga")
	git(t, repo, "commit", "-m", "Author Quality metadata")
	recipeBase := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))
	doc, err = quality.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range doc.Banks {
		if b.ID != "node" {
			continue
		}
		b.Template = "# revised recipe\n" + b.Template
		raw, _ := json.Marshal(b)
		runQuality(t, string(raw), "bank", "set", root, "--from", "-")
	}
	git(t, repo, "add", "app.saga/"+quality.BankPath("node"))
	git(t, repo, "commit", "-m", "Revise Node recipe")
	out.Reset()
	if err := Quality(context.Background(), []string{"list", "--against", recipeBase, "--repo", repo, "--json", root}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.Complete || len(plan.Execution) != 1 || plan.Execution[0].Bank != "node" || len(plan.Execution[0].TemplateTests) != 2 {
		t.Fatalf("recipe edit omitted: %s", out.String())
	}
	// Conditions depending on real selection values cannot all be validated at
	// authoring time. Such an execution error is fatal and produces no partial text.
	b := doc.Banks[0]
	b.Template = "{{if .Head}}{{.Unknown}}{{end}}"
	raw, _ := json.Marshal(b)
	runQuality(t, string(raw), "bank", "set", root, "--from", "-")
	out.Reset()
	err = Quality(context.Background(), []string{"exec", "--all", "--bank", b.ID, "--repo", repo, root}, &out)
	var status *StatusError
	if err == nil || errors.As(err, &status) || out.Len() != 0 || !strings.Contains(err.Error(), "cannot emit Quality instructions") {
		t.Fatalf("broken template looked partial: %v %q", err, out.String())
	}

}

func TestQualityDirectSelectionEmissionCoverageAndNoExecution(t *testing.T) {
	f := newReviewFixture(t)
	git(t, f.repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	story := "urn:change-saga:app:story:queue"
	test := "urn:change-saga:app:test-case:queue"
	run(t, Story, "add", "--feature", testFeature, "--id", "queue", "--persona", personaURNFor("app"), "--title", "Durable jobs", "--statement", "As a user I can submit durable jobs", "--priority", "must", "--criterion", "durable=Jobs survive restart", f.root)
	run(t, Story, "set-state", "--story", story, "--state", "accepted", f.root)
	item := saga.ReviewItemTarget("app", "pr-7", "queue", "node")
	run(t, ReviseItem, "--review", "pr-7", "--slide", "queue", "--item", item, "--record", story, f.root)
	run(t, Cover, "--target", item, "--path", "queue.go", "--changed-lines", "--repo", f.repo, f.root)
	writeFile(t, filepath.Join(f.repo, "queue_test.go"), "package queue\n// durability test\n")
	git(t, f.repo, "add", "queue_test.go")
	git(t, f.repo, "commit", "-m", "Test implementation")
	head := strings.TrimSpace(git(t, f.repo, "rev-parse", "HEAD"))
	base := strings.TrimSpace(git(t, f.repo, "rev-parse", "HEAD~1"))
	runQuality(t, "", "test-case", "add", f.root, "--id", "queue", "--title", "Queue durability", "--kind", "positive", "--automation", "automated", "--level", "e2e", "--step", `{"id":"assert","action":"Restart","expected_result":"Job remains"}`, "--expected-result", "Job remains")
	run(t, Relation, "add", f.root, "--feature", testFeature, "--id", "queue-verifies", "--type", "verifies", "--from", test, "--to", story+":criterion:durable", "--rationale", "Exercises durability")
	runQuality(t, "", "evidence", "add", f.root, "--test", test, "--role", "test_implementation", "--repo", f.repo, "--code", head+":queue_test.go#L1-L2")
	doc, err := quality.Load(f.root)
	if err != nil {
		t.Fatal(err)
	}
	pin := doc.TestCases[0].RevisionHeads[0]
	marker := filepath.Join(t.TempDir(), "must-not-exist")
	value := quality.Execution{Schema: quality.ExecutionSchemaURL, Version: 5, Title: "Queue suite", Blocks: []quality.ExecutionBlock{
		{ID: "setup", Kind: "setup", Shell: "export APP_ENV=test"},
		{ID: "suite", Kind: "invocation", Cwd: ".", Shell: "touch '" + marker + "'\n./scripts/queue-suite.sh --label durable", Tests: []quality.ExecutionMapping{{TestCase: test, TestRevision: pin}}},
	}}
	bank := quality.TestBank{Template: "#!/bin/sh\n{{range .Blocks}}{{if .Current}}{{.Shell}}\n{{end}}{{end}}", Schema: quality.BankSchemaURL, Version: 5, ID: "web", Title: value.Title, Platform: "web", Runtime: "Node", Tests: []quality.AutomatedTest{{ID: "queue", Title: "Durability suite", Level: "e2e", Cases: value.Blocks[1].Tests, Code: doc.TestCases[0].Evidence[0].Code}}, Blocks: value.Blocks}
	bank.Blocks[1].Tests = nil
	bank.Blocks[1].AutomatedTests = []string{"queue"}

	raw, _ := json.Marshal(bank)
	runQuality(t, string(raw), "bank", "set", f.root, "--from", "-")
	for _, scope := range [][]string{{"--story", story}, {"--criterion", story + ":criterion:durable"}, {"--all"}, {"--review", "pr-7"}, {"--against", base, "--head", head}} {
		var out bytes.Buffer
		args := append([]string{"list", "--repo", f.repo, "--json"}, scope...)
		args = append(args, f.root)
		err := Quality(context.Background(), args, &out)
		// A direct exact range with no recorded owner remains partial, but changed
		// test evidence must still select the case without a named review.
		var status *StatusError
		if err != nil && (!errors.As(err, &status) || status.Code != 3) {
			t.Fatalf("%v: %v %s", scope, err, out.String())
		}
		var plan livingapp.ReviewTestPlan
		if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
			t.Fatal(err, out.String())
		}
		if len(plan.Tests) != 1 || len(plan.Execution) != 1 || plan.Tests[0].Commands[0].Source == "" {
			t.Fatalf("scope %v: %+v", scope, plan)
		}
		if scope[0] == "--against" && (plan.Range.BaseOID != base || plan.Range.HeadOID != head) {
			t.Fatal("comparison was not exact", plan.Range)
		}
	}
	var out bytes.Buffer
	if err := Quality(context.Background(), []string{"exec", "--story", story, "--repo", f.repo, f.root}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	if !strings.HasPrefix(out.String(), "#!/bin/sh\n") || !strings.Contains(out.String(), marker) || strings.Contains(out.String(), "selected cases") {
		t.Fatal("unclean script stdout", out.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("emission executed authored command: %v", err)
	}
	out.Reset()
	if err := Quality(context.Background(), []string{"coverage", "--repo", f.repo, "--json", f.root}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	var report livingapp.QualityCoverageReport
	_ = json.Unmarshal(out.Bytes(), &report)
	if report.E2E.Covered != 1 || report.Stories.Fully != 1 {
		t.Fatalf("coverage: %s", out.String())
	}
	out.Reset()
	if err := Query(context.Background(), []string{"quality-banks", "--bank", "web", "--platform", "web", "--saga", f.root}, &out); err != nil || !strings.Contains(out.String(), "Queue suite") {
		t.Fatalf("query: %v %s", err, out.String())
	}
}

func TestQualitySelectionErrorsProduceSingleJSON(t *testing.T) {
	for _, args := range [][]string{{"list", "--json", "missing.saga"}, {"coverage", "--json", "missing.saga"}} {
		var out bytes.Buffer
		err := Quality(context.Background(), args, &out)
		var status *StatusError
		if !errors.As(err, &status) || status.Code != 1 {
			t.Fatalf("status: %v %s", err, out.String())
		}
		var result map[string]any
		if json.Unmarshal(out.Bytes(), &result) != nil || result["ok"] != false {
			t.Fatal(out.String())
		}
	}
}

func TestQualityPlannedManualCasesRemainDiscoverableWithoutSource(t *testing.T) {
	root := newQualityFixture(t)
	runQuality(t, "", "test-case", "add", root, "--feature", testFeature, "--id", "planned", "--title", "Planned manual inspection", "--kind", "positive", "--automation", "manual", "--step", `{"id":"inspect","action":"Inspect","expected_result":"Expected"}`, "--expected-result", "Expected")
	var out bytes.Buffer
	err := Quality(context.Background(), []string{"list", "--all", "--json", root}, &out)
	var status *StatusError
	if !errors.As(err, &status) || status.Code != 3 {
		t.Fatalf("status %v %s", err, out.String())
	}
	var plan livingapp.ReviewTestPlan
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil || len(plan.Tests) != 1 {
		t.Fatalf("planned case hidden: %v %s", err, out.String())
	}
	found := false
	for _, g := range plan.Gaps {
		found = found || g.Code == "source_unavailable"
	}
	if !found {
		t.Fatal(plan.Gaps)
	}
}

func TestQualityExecRejectsFormatOverridesWithCleanStdout(t *testing.T) {
	for _, flags := range [][]string{{"--format", "sh"}, {"--format", "json"}, {"--json"}} {
		var out bytes.Buffer
		args := append([]string{"exec", "--all"}, flags...)
		args = append(args, "missing.saga")
		err := Quality(context.Background(), args, &out)
		if err == nil || out.Len() != 0 {
			t.Fatalf("format override accepted or polluted stdout: %v %q", err, out.String())
		}
	}
}

func TestAuthoredProjectBankGapCommentsCannotBecomeShellLines(t *testing.T) {
	for _, id := range []string{"go-quality", "playwright-chromium"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "change.saga", "___quality", "banks", id+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var bank quality.TestBank
		if err := json.Unmarshal(raw, &bank); err != nil {
			t.Fatal(err)
		}
		output, err := quality.RenderBankTemplate(bank.Template, quality.TemplateData{Bank: quality.TemplateBank{ID: bank.ID, Title: bank.Title}, Selectors: []string{"TestExample"}, Gaps: []quality.TemplateGap{{Code: "unmapped_change", Target: "docs/a\ntouch /tmp/not-executed #.md", Message: "A gap\nwith another line"}}})
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(output, "\n") {
			if strings.Contains(line, "not-executed") || strings.Contains(line, "with another line") {
				if !strings.HasPrefix(line, "# ") {
					t.Fatalf("%s emitted active shell from a gap: %q", id, line)
				}
			}
		}
	}
}
