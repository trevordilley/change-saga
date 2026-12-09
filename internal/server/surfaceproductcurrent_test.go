package server

import (
	"context"
	"encoding/json"
	"github.com/twentyideas/changesaga/internal/applayout"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// This checks native authored serialization, independently of the capture
// aliases: the fixture must exercise synthesized metadata that JSON omits.
func productCurrentMetadataOmitted(t *testing.T, label, id string, value any) {
	t.Helper()
	if !strings.HasPrefix(id, "sha256-") && id != "current" {
		t.Fatalf("%s is not native current-record metadata: %q", label, id)
	}
	encoded, e := json.Marshal(value)
	if e != nil {
		t.Fatal(e)
	}
	var authored map[string]json.RawMessage
	if e = json.Unmarshal(encoded, &authored); e != nil {
		t.Fatal(e)
	}
	if _, ok := authored["id"]; ok {
		t.Fatalf("%s did not exercise native authored metadata omission", label)
	}
}
func TestPreparedProductRealCurrentRecordMetadataAndNativeProjection(t *testing.T) {
	ctx := context.Background()
	root, repo := termSaga(t)
	personaTarget := "urn:change-saga:test:persona:candidate"
	flagTarget := "urn:change-saga:test:flag:pilot"
	storyTarget := "urn:change-saga:test:story:sit"
	if _, e := requirements.AddPersona(root, "test", requirements.AddPersonaInput{ID: "candidate", Name: "Candidate", Description: "A person sitting the assessment"}); e != nil {
		t.Fatal(e)
	}

	if _, e := requirements.AddFlag(root, "test", requirements.AddFlagInput{ID: "pilot", Description: "A real current-record flag", Targets: []string{"urn:change-saga:test:feature:core"}, State: requirements.FlagOn}); e != nil {
		t.Fatal(e)
	}
	if _, e := requirements.ReviseStory(root, "test", requirements.ReviseStoryInput{Story: storyTarget, Title: "Sit an assessment", Statement: "As a candidate, I sit an assessment", Overview: "## Assessment intent\n\nKeep exact requirement metadata.", Priority: "high", Personas: []string{personaTarget}, AcceptanceCriteria: []requirements.Criterion{{ID: "saved", Statement: "The assessment is retained", Overview: "## Retention\n\nThe exact criterion."}}}); e != nil {
		t.Fatal(e)
	}
	if _, e := requirements.SetStoryState(root, "test", requirements.SetStoryStateInput{Story: storyTarget, State: requirements.StateAccepted, Reason: "Accepted fixture requirement"}); e != nil {
		t.Fatal(e)
	}
	if _, e := requirements.SetStoryState(root, "test", requirements.SetStoryStateInput{Story: storyTarget, State: requirements.StateRetired, Reason: "Historical requirement remains readable"}); e != nil {
		t.Fatal(e)
	}
	records, e := requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	old := records.FindTerm("testtaker").CurrentRevision
	if _, e = requirements.ReviseTerm(root, "test", requirements.ReviseTermInput{Term: "urn:change-saga:test:term:testtaker", TermDefinition: requirements.TermDefinition{Name: old.Name, Definition: old.Definition, DefinitionMaturity: old.EffectiveDefinitionMaturity(), ImplementationEvidence: old.EffectiveImplementationEvidence(), Aliases: old.Aliases, Stories: old.Stories, Records: []string{personaTarget, flagTarget}, Code: old.Code}}); e != nil {
		t.Fatal(e)
	}
	if _, e = requirements.SetTermState(root, "test", requirements.SetTermStateInput{Term: "urn:change-saga:test:term:testtaker", State: requirements.TermRetired, Reason: "Historical vocabulary remains readable"}); e != nil {
		t.Fatal(e)
	}
	records, e = requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	fragmentDir := filepath.Join(applayout.FeatureDir(root, "core"), "deprecated-note.fragment")
	writeServerFile(t, filepath.Join(fragmentDir, "fragment.json"), `{"version":2,"id":"deprecated-note","title":"Historical note","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(fragmentDir, "content.md"), "A retained authored explanation.\n")
	pin, e := (&requirements.DeprecationTargets{Root: root, SagaID: "test"}).Pin(saga.FragmentTarget("test", "deprecated-note"), "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "historical-note", DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Use the current workflow", Scope: "content", Target: pin}}); e != nil {
		t.Fatal(e)
	}

	if _, e := requirements.SetPersonaState(root, "test", requirements.SetPersonaStateInput{Persona: personaTarget, State: requirements.PersonaRetired, Reason: "Historical persona remains readable"}); e != nil {
		t.Fatal(e)
	}
	commitServerDocumentation(t, root)
	doc, v, e := saga.LoadNarrative(root)
	if e != nil || !v.Valid {
		t.Fatalf("native narrative: %v %+v", e, v)
	}
	records, e = requirements.Load(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	tests, e := quality.Load(root)
	if e != nil {
		t.Fatal(e)
	}
	st := records.FindStory("sit")
	term := records.FindTerm("testtaker")
	persona := records.FindPersona("candidate")
	flag := records.Flags[0]
	dep := records.Deprecations[0]
	productCurrentMetadataOmitted(t, "story revision", st.CurrentRevision.ID, *st.CurrentRevision)
	productCurrentMetadataOmitted(t, "story state", st.CurrentLifecycle.ID, *st.CurrentLifecycle)
	productCurrentMetadataOmitted(t, "term revision", term.CurrentRevision.ID, *term.CurrentRevision)
	productCurrentMetadataOmitted(t, "term state", term.CurrentLifecycle.ID, *term.CurrentLifecycle)
	productCurrentMetadataOmitted(t, "persona revision", persona.CurrentRevision.ID, *persona.CurrentRevision)
	productCurrentMetadataOmitted(t, "persona state", persona.CurrentLifecycle.ID, *persona.CurrentLifecycle)
	productCurrentMetadataOmitted(t, "flag revision", flag.CurrentRevision.ID, *flag.CurrentRevision)
	productCurrentMetadataOmitted(t, "flag state", flag.CurrentLifecycle.ID, *flag.CurrentLifecycle)
	productCurrentMetadataOmitted(t, "deprecation revision", dep.CurrentRevision.ID, *dep.CurrentRevision)
	productCurrentMetadataOmitted(t, "deprecation state", dep.CurrentLifecycle.ID, *dep.CurrentLifecycle)
	g := newAppGraph(doc, records, tests)
	nativeRequirements := func(criterion string) *requirementsPageView {
		t.Helper()
		p, _, e := makeRequirementsSurface(records, requirementRoute{active: true, storyID: "sit", criterionID: criterion})
		if e != nil {
			t.Fatal(e)
		}
		g.decorateRequirements(p)
		for _, s := range p.Stories {
			s.Plans = plansTouching(doc, map[string]bool{s.Target: true})
		}
		return p
	}
	storyWant, criterionWant := nativeRequirements(""), nativeRequirements("saved")
	termWant, e := (&app{root: root, sourceDir: repo}).makeTermsPage(ctx, records, map[string]string{storyTarget: st.CurrentRevision.Title}, termHref("testtaker"), "testtaker", "")
	if e != nil {
		t.Fatal(e)
	}
	personaWant, e := g.personaPage("candidate")
	if e != nil {
		t.Fatal(e)
	}
	metadata, e := requirements.LoadWhiteboardMetadata(root, "test")
	if e != nil {
		t.Fatal(e)
	}
	bannerWant := makeDeprecationDirectory(records, g, metadata, url.Values{"page": {featureHref("core")}}).Total
	if bannerWant != 1 {
		t.Fatal("native deprecation banner fixture missing")
	}
	var d *ProductDataset
	var borrowed string
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
	e = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = selected.SagaRoot
		dirs, e := CaptureSelectedDirectories(ctx, selected)
		if e != nil {
			return e
		}
		d, e = CaptureSelectedProductPages(ctx, selected, dirs, &relatedReviewIndex{})
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(borrowed); !os.IsNotExist(e) {
		t.Fatal("selected root survived callback")
	}
	content, e := d.Content(ProductPageRequest(ProductPageArgs{Kind: DirectoryStory, ID: "sit"}))
	if e != nil {
		t.Fatal(e)
	}
	raw, e := content.decode()
	if e != nil {
		t.Fatal(e)
	}
	gotStory := raw.Records.FindStory("sit")
	if !reflect.DeepEqual(gotStory.CurrentRevision, st.CurrentRevision) || !reflect.DeepEqual(gotStory.CurrentLifecycle, st.CurrentLifecycle) || !reflect.DeepEqual(gotStory.Revisions, st.Revisions) || !reflect.DeepEqual(gotStory.Events, st.Events) || !reflect.DeepEqual(gotStory.RevisionHeads, st.RevisionHeads) || !reflect.DeepEqual(gotStory.LifecycleHeads, st.LifecycleHeads) {
		t.Fatal("product-owned story current/history metadata or heads changed")
	}
	if !reflect.DeepEqual(raw.Records.Deprecations[0].Revisions, dep.Revisions) || !reflect.DeepEqual(raw.Records.Deprecations[0].RevisionHeads, dep.RevisionHeads) {
		t.Fatal("product-owned deprecation metadata or heads changed")
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	storyGot := productData(t, d, ProductPageArgs{Kind: DirectoryStory, ID: "sit"})
	criterionGot := productData(t, d, ProductPageArgs{Kind: DirectoryCriterion, ID: "sit", CriterionID: "saved"})
	termGot := productData(t, d, ProductPageArgs{Kind: DirectoryTerm, ID: "testtaker"})
	personaGot := productData(t, d, ProductPageArgs{Kind: DirectoryPersona, ID: "candidate"})
	if !reflect.DeepEqual(storyGot.Requirements, storyWant) || !reflect.DeepEqual(criterionGot.Requirements, criterionWant) {
		t.Fatal("current-record story/criterion projection lost metadata")
	}
	if !reflect.DeepEqual(termGot.Terms, termWant) || !reflect.DeepEqual(personaGot.Persona, personaWant) {
		t.Fatal("current-record term/persona projection changed")
	}
	featureGot := productData(t, d, ProductPageArgs{Kind: DirectoryFeature, ID: "core"})
	if featureGot.PageDeprecations != bannerWant {
		t.Fatal("current-record deprecation banner changed")
	}
	if len(termGot.Terms.Term.Records) != 2 || termGot.Terms.Term.Records[1].Title != "Feature flag: pilot" || !termGot.Terms.Term.Retired || !personaGot.Persona.Retired {
		t.Fatal("native current persona/flag links or lifecycle projection changed")
	}
}
