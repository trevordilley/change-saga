package cli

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

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/livingapp"
	"github.com/twentyideas/changesaga/internal/quality"
)

func TestSourceLookupCLICommitLinesStoriesCasesAndEmission(t *testing.T) {
	repo, base := sourceRepo(t, map[string]string{"src/Checkout.cs": "// header\nreturn 1;\n// tail\n// stable context one\n// stable context two\n// stable context three\n// stable context four\n", "tests/CheckoutTests.cs": "// existing automated checkout suite\n"})
	git(t, repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	root := filepath.Join(t.TempDir(), "app.saga")
	run(t, Init, "--repo", repo, "--id", "app", root)
	addTestApp(t, root)
	for _, id := range []string{"checkout", "receipt"} {
		run(t, Story, "add", "--feature", testFeature, "--id", id, "--title", id, "--persona", personaURNFor("app"), "--statement", "As a user I can inspect "+id, "--criterion", "value=The value is correct", root)
		runQuality(t, "", "test-case", "add", root, "--id", id, "--title", id, "--kind", "positive", "--step", `{"id":"assert","action":"Check value","expected_result":"Correct"}`, "--expected-result", "Correct")
		run(t, Relation, "add", "--feature", testFeature, "--id", id+"-verifies", "--type", "verifies", "--from", "urn:change-saga:app:test-case:"+id, "--to", "urn:change-saga:app:story:"+id+":criterion:value", "--rationale", "Checks value", root)
	}
	// A third case belongs to one affected story, but not to the automated entry.
	runQuality(t, "", "test-case", "add", root, "--id", "manual-sibling", "--title", "manual sibling", "--automation", "manual", "--kind", "edge", "--step", `{"id":"inspect","action":"Inspect manually","expected_result":"Correct"}`, "--expected-result", "Correct")
	run(t, Relation, "add", "--feature", testFeature, "--id", "manual-verifies", "--type", "verifies", "--from", "urn:change-saga:app:test-case:manual-sibling", "--to", "urn:change-saga:app:story:checkout:criterion:value", "--rationale", "Manual boundary", root)
	resolver, err := coderesolve.New(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	ref := func(path string, start, end int) coderef.Reference {
		r, err := resolver.Author(context.Background(), coderef.Location{Commit: base, Path: path, Start: start, End: end}, "")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	doc, err := quality.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	bank := quality.TestBank{Schema: quality.BankSchemaURL, Version: 5, ID: "dotnet", Title: ".NET E2E", Platform: "server", Template: "dotnet test --filter {{shquote (join .Selectors \"|\")}}\n", Tests: []quality.AutomatedTest{{ID: "checkout-flow", Title: "Checkout and receipt", Level: "e2e", Selector: "Category=Checkout", Code: []coderef.Reference{ref("tests/CheckoutTests.cs", 0, 0)}, ImplementationUnderTest: []coderef.Reference{ref("src/Checkout.cs", 2, 2)}}}}
	for _, c := range doc.TestCases {
		if c.Identity.ID != "manual-sibling" {
			bank.Tests[0].Cases = append(bank.Tests[0].Cases, quality.ExecutionMapping{TestCase: c.CurrentRevision.TestCase, TestRevision: c.RevisionHeads[0], Steps: []string{"assert"}})
		}
	}
	raw, _ := json.Marshal(bank)
	runQuality(t, string(raw), "bank", "set", root, "--from", "-")
	read := func(story bool, location string) livingapp.ReviewTestPlan {
		t.Helper()
		var out bytes.Buffer
		var err error
		args := []string{"list", "--ref", location, "--repo", repo, "--json", root}
		if story {
			err = Story(context.Background(), args, &out)
		} else {
			err = Quality(context.Background(), args, &out)
		}
		var status *StatusError
		if err != nil && (!errors.As(err, &status) || status.Code != 3) {
			t.Fatalf("lookup: %v %s", err, out.String())
		}
		var plan livingapp.ReviewTestPlan
		if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
			t.Fatal(err, out.String())
		}
		return plan
	}
	product := read(false, "HEAD:src/Checkout.cs#L2")
	if len(product.Stories) != 2 || len(product.Tests) != 3 || product.Source.Location.Commit != base || len(product.Source.Matches) != 2 {
		t.Fatalf("product lookup %+v", product)
	}
	stories := read(true, base[:10]+":src/Checkout.cs#L2")
	if stories.Schema != "change-saga.story-code/v1" || !reflect.DeepEqual(stories.Stories, product.Stories) || !reflect.DeepEqual(stories.Tests, product.Tests) {
		t.Fatalf("story/quality disagree: %+v", stories)
	}
	testSource := read(false, "HEAD:tests/CheckoutTests.cs#L1")
	if len(testSource.Tests) != 2 || len(testSource.Stories) != 2 || !testSource.Complete {
		t.Fatalf("test-local lookup %+v", testSource)
	}
	unmatched := read(false, "HEAD:src/Checkout.cs#L1")
	if len(unmatched.Tests) != 0 || len(unmatched.Stories) != 0 || unmatched.Complete {
		t.Fatalf("unmapped %+v", unmatched)
	}
	partial := read(false, "HEAD:src/Checkout.cs#L1-L3")
	if partial.Complete || len(partial.Tests) != 3 {
		t.Fatal(partial)
	}
	var emitted bytes.Buffer
	if err := Quality(context.Background(), []string{"exec", "--ref", base + ":tests/CheckoutTests.cs#L1", "--repo", repo, root}, &emitted); err != nil {
		t.Fatal(err)
	}
	if emitted.String() != "dotnet test --filter 'Category=Checkout'\n" {
		t.Fatal(emitted.String())
	}
	// Moves/renames preserve source evidence; a later edit makes it stale.
	git(t, repo, "mv", "src/Checkout.cs", "src/CheckoutRenamed.cs")
	writeFile(t, filepath.Join(repo, "src/CheckoutRenamed.cs"), "// inserted\n// header\nreturn 1;\n// tail\n// stable context one\n// stable context two\n// stable context three\n// stable context four\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-m", "Move source without changing selection")
	moved := read(false, "HEAD:src/CheckoutRenamed.cs#L3")
	if len(moved.Stories) != 2 || len(moved.Tests) != 3 {
		t.Fatal(moved)
	}
	for _, match := range moved.Source.Matches {
		if !match.SourceCurrent || match.Location.Start != 3 {
			t.Fatal(match)
		}
	}
	writeFile(t, filepath.Join(repo, "src/CheckoutRenamed.cs"), "// inserted\n// header\nreturn 2;\n// tail\n// stable context one\n// stable context two\n// stable context three\n// stable context four\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-m", "Change selected source")
	stale := read(false, "HEAD:src/CheckoutRenamed.cs#L3")
	if len(stale.Tests) != 3 || stale.Complete {
		t.Fatalf("stale candidates %+v", stale)
	}
	for _, match := range stale.Source.Matches {
		if match.SourceCurrent {
			t.Fatal("stale source current", match)
		}
	}
	for _, tc := range stale.Tests {
		for _, impl := range tc.Implementations {
			if impl.Current {
				t.Fatal("stale product established current automation", impl)
			}
		}
	}
	historical := read(false, base+":src/Checkout.cs#L2")
	for _, match := range historical.Source.Matches {
		if !match.SourceCurrent {
			t.Fatal(match)
		}
	}
	// A valid emitted shell command would create this marker if ever executed.
	marker := filepath.Join(t.TempDir(), "must-not-execute")
	bank.Template = "touch " + marker + "\n"
	raw, _ = json.Marshal(bank)
	runQuality(t, string(raw), "bank", "set", root, "--from", "-")
	emitted.Reset()
	_ = Quality(context.Background(), []string{"exec", "--ref", base + ":tests/CheckoutTests.cs#L1", "--repo", repo, root}, &emitted)
	if _, err := os.Stat(marker); !os.IsNotExist(err) || !strings.Contains(emitted.String(), "touch ") {
		t.Fatal("emission executed or lost authored command", err, emitted.String())
	}
	for _, args := range [][]string{
		{"list", "--ref", "not-a-location", "--repo", repo, "--json", root},
		{"list", "--ref", "badcommit:src/Checkout.cs#L2", "--repo", repo, "--json", root},
		{"list", "--ref", base + ":src/Checkout.cs#L99", "--repo", repo, "--json", root},
		{"list", "--ref", base + ":src/Checkout.cs#L2", "--story", "checkout", "--repo", repo, "--json", root},
		{"list", "--ref", base + ":src/Checkout.cs#L2", "--head", "HEAD", "--repo", repo, "--json", root},
	} {
		var out bytes.Buffer
		if err := Quality(context.Background(), args, &out); err == nil || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), `"ok": false`) {
			t.Fatalf("invalid scope: %v %s", err, out.String())
		}
	}
	for _, args := range [][]string{{"list", "--json", root}, {"list", "--ref", "bad-location", "--repo", repo, "--json", root}} {
		var out bytes.Buffer
		if err := Story(context.Background(), args, &out); err == nil || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), `"schema": "change-saga.story-code/v1"`) {
			t.Fatalf("story invalid lookup: %v %s", err, out.String())
		}
	}

}
