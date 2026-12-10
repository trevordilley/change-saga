package saga

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/twentyideas/changesaga/internal/applayout"
)

func TestWaysOfWorkingOptionalAndDefinedPages(t *testing.T) {
	root := filepath.Join(t.TempDir(), "shop.saga")
	writeTestFile(t, filepath.Join(root, ManifestName), appTestManifest)
	document, v, err := Load(root)
	if err != nil || !v.Valid || document.WaysOfWorking != nil {
		t.Fatalf("old saga: %v %+v", err, v)
	}
	dir := filepath.Join(root, applayout.WaysOfWorkingDir)
	writeTestFile(t, filepath.Join(dir, applayout.WorkStandards, "fragment.json"), `{"version":2,"id":"standards","title":"Definition of Done","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeTestFile(t, filepath.Join(dir, applayout.WorkStandards, "content.md"), "## Check behavior\n\nExplain what changed.\n")
	for i, id := range applayout.WorkKindIDs {
		title, _ := applayout.WorkKindTitle(id)
		writeTestFile(t, filepath.Join(dir, "definition-of-done", id+".fragment", "fragment.json"), fmt.Sprintf(`{"version":2,"id":%q,"title":%q,"media_type":"text/markdown","entrypoint":"content.md","order":%d}`, "workflow-"+id, title, 30-i*10))
		writeTestFile(t, filepath.Join(dir, "definition-of-done", id+".fragment", "content.md"), "Workflow rules await context.\n")
	}
	for i, id := range applayout.WaysOfWorkingDeckIDs {
		title, _ := applayout.WaysOfWorkingDeckTitle(id)
		name, _ := FlatDeckFilename(DeckTarget("shop", id), 30-i*10)
		writeTestFile(t, filepath.Join(dir, EmbeddedSlidesDir, id+EmbeddedDeckSuffix, name), fmt.Sprintf(`{"version":4,"id":%q,"title":%q,"role":"ways-of-working","rank":%d,"objective":"Explain the actual process."}`, id, title, 30-i*10))
	}
	document, v, err = Load(root)
	if err != nil || !v.Valid {
		t.Fatalf("authored: %v %+v", err, v)
	}
	if len(document.Decks) != 0 || len(document.DocumentationDecks()) != 3 || document.WaysOfWorking.Standards.ID != "standards" {
		t.Fatal("guidance became a feature implementation deck")
	}
	for i, deck := range document.WaysOfWorking.Decks {
		if deck.ID != applayout.WaysOfWorkingDeckIDs[i] {
			t.Fatal("page order followed rank")
		}
	}
	for i, fragment := range document.WaysOfWorking.WorkKinds {
		if fragment.Title != []string{"Features", "Tasks", "Bugs"}[i] {
			t.Fatal("workflow order followed author rank")
		}
	}
	if len(document.WaysOfWorking.WorkKinds) != 3 {
		t.Fatal("missing work-kind workflows")
	}
	index, v, err := LoadMutationIndex(root)
	if err != nil || !v.Valid || index.Targets[FragmentTarget("shop", "standards")] == "" || index.Targets[DeckTarget("shop", "reviewing-work")] == "" {
		t.Fatalf("index: %v %+v", err, v)
	}
	for _, id := range applayout.WorkKindIDs {
		if index.Targets[FragmentTarget("shop", "workflow-"+id)] == "" {
			t.Fatal("workflow absent from mutation index")
		}
	}
	writeTestFile(t, filepath.Join(dir, "definition-of-done", "notes.fragment", "fragment.json"), `{}`)
	_, invalid, err := Load(root)
	if err != nil || invalid.Valid {
		t.Fatalf("arbitrary work kind accepted: %v %+v", err, invalid)
	}
	if err := os.RemoveAll(filepath.Join(dir, "definition-of-done", "notes.fragment")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "notes.fragment", "fragment.json"), `{}`)
	_, v, err = Load(root)
	if err != nil || v.Valid {
		t.Fatalf("arbitrary page accepted: %v %+v", err, v)
	}
}

func TestWaysOfWorkingRefusesImplementationObligations(t *testing.T) {
	deck := &Deck{DeckManifest: DeckManifest{Role: DeckRoleWaysOfWorking}, Slides: []*Slide{{Items: []*Item{{ItemManifest: ItemManifest{Record: "urn:change-saga:shop:story:s"}}}}}}
	v := Validation{Valid: true}
	validateDeckRole(deck, DeckRoleWaysOfWorking, "shop", &v)
	if len(v.Issues) == 0 {
		t.Fatal("process Item accepted an implementation record")
	}
}

func TestWaysOfWorkingPublishedSchemas(t *testing.T) {
	compiler := jsonschema.NewCompiler()
	for _, name := range []string{"v2/fragment.schema.json", "v4/deck.schema.json", "v5/ways-of-working-standards.schema.json", "v5/ways-of-working-deck.schema.json", "v5/definition-of-done-work-kind.schema.json"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "schema", name))
		if err != nil {
			t.Fatal(err)
		}
		value, err := jsonschema.UnmarshalJSON(strings.NewReader(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		if err = compiler.AddResource("https://changesaga.dev/schema/"+name, value); err != nil {
			t.Fatal(err)
		}
	}
	standards, err := compiler.Compile("https://changesaga.dev/schema/v5/ways-of-working-standards.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var essay any
	json.Unmarshal([]byte(`{"version":2,"id":"quality","title":"Definition of Done","media_type":"text/markdown","entrypoint":"content.md"}`), &essay)
	if err = standards.Validate(essay); err != nil {
		t.Fatal(err)
	}
	essay.(map[string]any)["media_type"] = "text/html"
	if standards.Validate(essay) == nil {
		t.Fatal("standards accepted HTML instead of essay")
	}
	workKind, err := compiler.Compile("https://changesaga.dev/schema/v5/definition-of-done-work-kind.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	essay.(map[string]any)["media_type"] = "text/markdown"
	for _, title := range []string{"Features", "Tasks", "Bugs"} {
		essay.(map[string]any)["title"] = title
		if err := workKind.Validate(essay); err != nil {
			t.Fatal(err)
		}
	}
	essay.(map[string]any)["title"] = "Notes"
	if workKind.Validate(essay) == nil {
		t.Fatal("undefined work kind accepted")
	}
	deckSchema, err := compiler.Compile("https://changesaga.dev/schema/v5/ways-of-working-deck.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range applayout.WaysOfWorkingDeckIDs {
		title, _ := applayout.WaysOfWorkingDeckTitle(id)
		var value any
		data, _ := json.Marshal(DeckManifest{Version: 4, ID: id, Title: title, Role: DeckRoleWaysOfWorking, Objective: "Explain.", Rank: 0})
		json.Unmarshal(data, &value)
		if err = deckSchema.Validate(value); err != nil {
			t.Fatal(err)
		}
		value.(map[string]any)["title"] = "Arbitrary notes"
		if deckSchema.Validate(value) == nil {
			t.Fatal("undefined title accepted")
		}
	}
}
