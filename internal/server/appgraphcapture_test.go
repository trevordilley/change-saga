package server

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPreparedProductNativeCarriedHistoryObservations(t *testing.T) {
	ctx := context.Background()
	root, repo := termSaga(t)
	story := "urn:change-saga:test:story:sit"
	testTarget := "urn:change-saga:test:test-case:retention"
	revise := func(changed string) {
		t.Helper()
		if _, e := requirements.ReviseStory(root, "test", requirements.ReviseStoryInput{Story: story, Title: "Sit an assessment", Statement: "As a candidate, I sit an assessment", AcceptanceCriteria: []requirements.Criterion{{ID: "kept", Statement: "The assessment remains readable"}, {ID: "changed", Statement: changed}}}); e != nil {
			t.Fatal(e)
		}
	}
	revise("Original additional obligation")
	if _, e := quality.AddTestCase(root, quality.AddTestCaseInput{Feature: "core", ID: "retention", Definition: quality.Definition{Title: "Retains the assessment", CoverageKinds: []quality.CoverageKind{quality.CoveragePositive}, Automation: quality.AutomationManual, Steps: []quality.Step{{ID: "read", Action: "Open saved assessment", ExpectedResult: "Readable", Criteria: []string{story + ":criterion:kept", story + ":criterion:changed"}}}, ExpectedResult: "Readable assessment"}}); e != nil {
		t.Fatal(e)
	}
	records, e := requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	confirmed := requirements.ContentPin(story, records.FindStory("sit").CurrentRevision.ID)
	tests, e := quality.Load(root)
	if e != nil {
		t.Fatal(e)
	}
	testPin := tests.TestCases[0].RevisionHeads[0]
	commitServerDocumentation(t, root)
	for _, criterion := range []string{"kept", "changed"} {
		if _, e = requirements.AddRelation(root, "test", requirements.AddRelationInput{Feature: "core", ID: "verifies-" + criterion, Type: requirements.RelationVerifies, From: testTarget, To: story + ":criterion:" + criterion, FromRevision: testPin, ToRevision: confirmed, Rationale: "Native rationale for " + criterion}); e != nil {
			t.Fatal(e)
		}
	}
	commitServerDocumentation(t, root)
	revise("A different additional obligation")
	commitServerDocumentation(t, root)
	records, e = requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	doc, v, e := saga.LoadNarrative(root)
	if e != nil || !v.Valid {
		t.Fatal(e)
	}
	tests, e = quality.Load(root)
	if e != nil {
		t.Fatal(e)
	}
	native := newAppGraph(doc, records, tests)
	_, observations := captureAppGraph(doc, records, tests)
	current := requirements.ContentPin(story, records.FindStory("sit").CurrentRevision.ID)
	sawCarried, sawStale := false, false
	for _, observation := range observations {
		currency := observation.Currency
		if currency == nil {
			t.Fatal("native verifies currency missing")
		}
		switch observation.Input.Relation.ID {
		case "verifies-kept":
			sawCarried = currency.Current() && !observation.Stale && len(currency.CarriedForward) == 1 && currency.CarriedForward[0].Code == requirements.CarriedCriterionUnchanged && currency.CarriedForward[0].Confirmed == confirmed && currency.CarriedForward[0].Current == current
		case "verifies-changed":
			sawStale = !currency.Current() && observation.Stale && len(currency.Reasons) > 0 && currency.Reasons[0].Code == requirements.ReasonCriterionStatementChanged
		}
	}
	if !sawCarried || !sawStale {
		t.Fatalf("native historical fixture did not carry and stale independently: %+v", observations)
	}
	wantTest, e := (&app{root: root, sourceDir: repo}).testCasePage(ctx, native, "retention")
	if e != nil {
		t.Fatal(e)
	}
	wantStory, _, e := makeRequirementsSurface(records, requirementRoute{active: true, storyID: "sit"})
	if e != nil {
		t.Fatal(e)
	}
	native.decorateRequirements(wantStory)
	for _, s := range wantStory.Stories {
		s.Plans = plansTouching(doc, map[string]bool{s.Target: true})
	}
	var storyContent, testContent ProductPageContent
	var selectedRoot, sourceRoot string
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
	e = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		selectedRoot, sourceRoot = selected.SagaRoot, selected.SourceRoot
		var e error
		storyContent, e = CaptureSelectedProductPage(ctx, selected, ProductPageRequest(ProductPageArgs{Kind: DirectoryStory, ID: "sit"}), &relatedReviewIndex{})
		if e != nil {
			return e
		}
		testContent, e = CaptureSelectedProductPage(ctx, selected, ProductPageRequest(ProductPageArgs{Kind: ProductTest, ID: "retention"}), nil)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(selectedRoot); !os.IsNotExist(e) {
		t.Fatal("selected authored root survived")
	}
	if _, e = os.Stat(sourceRoot); !os.IsNotExist(e) {
		t.Fatal("selected source root survived")
	}
	// Editing a borrowed postcapture relation cannot change frozen observations.
	records.Relations[0].Rationale = "Changed after capture"
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	raw, e := storyContent.decode()
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(raw.RelationObservations, observations) {
		t.Fatal("native carried/stale observations changed after ownership")
	}
	gotStory, e := storyContent.pageContent(ctx, PageStaticReadOnly)
	if e != nil {
		t.Fatal(e)
	}
	gotTest, e := testContent.pageContent(ctx, PageStaticReadOnly)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(gotStory.Requirements, wantStory) || !reflect.DeepEqual(gotTest.TestCase, wantTest) {
		t.Fatal("root-free captured graph differs from native historical projection")
	}
	// Structural binding checks do no history lookup. Every required result and
	// its exact input must be present even when the claimed output is current.
	cases := []struct {
		name string
		edit func(*productRaw)
	}{
		{"missing", func(r *productRaw) { r.RelationObservations = nil }},
		{"missing currency", func(r *productRaw) { r.RelationObservations[0].Currency = nil }},
		{"mismatched endpoint", func(r *productRaw) { r.Records.Relations[0].To = story + ":criterion:other" }},
		{"mismatched rationale", func(r *productRaw) { r.Records.Relations[0].Rationale = "Changed captured rationale" }},
		{"mismatched pin", func(r *productRaw) {
			r.Records.Relations[0].ToRevision = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		}},
		{"wrong currency", func(r *productRaw) {
			r.RelationObservations[0].Currency.Relation = "urn:change-saga:test:relation:other"
		}},
		{"invented current", func(r *productRaw) {
			for i := range r.RelationObservations {
				if r.RelationObservations[i].Stale {
					r.RelationObservations[i].Stale = false
					r.RelationObservations[i].Reasons = nil
				}
			}
		}},
		{"duplicate", func(r *productRaw) { r.RelationObservations[1] = r.RelationObservations[0] }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, e := storyContent.decode()
			if e != nil {
				t.Fatal(e)
			}
			tc.edit(&r)
			if _, e = newAppGraphFromObservations(r.Document, r.Records, r.Quality, r.RelationObservations); e == nil {
				t.Fatal("mismatched observation silently accepted")
			}
		})
	}
	// The bound input retains the native rendered rationale and canonical link.
	if bytes.Contains(storyContent.raw, []byte("Changed after capture")) {
		t.Fatal("borrowed relation edit entered owned inputs")
	}
	b, e := json.Marshal(gotStory.Requirements)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(b, []byte("Native rationale for kept")) || !bytes.Contains(b, []byte(testCaseHref("retention"))) {
		t.Fatal("captured rendered relation fields or canonical links missing")
	}
}
