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

	"github.com/twentyideas/changesaga/internal/livingapp"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/saga"
)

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
