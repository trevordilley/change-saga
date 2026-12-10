package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPreparedTechnicalDeprecationPinsFollowNativeFamilies(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	sources := DirectoryPageSources{Document: &saga.Saga{Manifest: saga.Manifest{ID: "test"}}}
	kinds := []string{"component", "system", "data-entity", "erd", "erd-overlay", "whiteboard", "deck", "slide", "fragment", "story"}
	for _, kind := range kinds {
		sources.Records.Deprecations = append(sources.Records.Deprecations, requirements.Deprecation{Revisions: []requirements.DeprecationRevision{{Target: requirements.DeprecationTarget{Target: "urn:change-saga:test:" + kind + ":sample", ContentDigest: digest}}}})
	}
	before, err := json.Marshal(sources.Records)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, selection := range technicalDetailSelections(sources) {
		if selection.ContentDigest != digest {
			continue
		}
		if selection.Kind == DirectoryTechnicalRecord {
			request := TechnicalPageRequest(TechnicalPageArgs{Kind: selection.Kind, RecordKind: selection.RecordKind, ID: selection.ID, ContentDigest: selection.ContentDigest})
			if _, err := request.canonical(); err != nil {
				t.Fatal("catalog promoted a nontechnical deprecation into an invalid native request", selection, err)
			}
			found[selection.RecordKind] = true
		} else if selection.Kind == DirectoryWhiteboardDetail {
			found["whiteboard"] = true
		}
	}
	for _, kind := range kinds[:6] {
		if !found[kind] {
			t.Fatal("native technical pin omitted", kind)
		}
	}
	if len(found) != 6 {
		t.Fatal("unrelated reader acquired a technical pin", found)
	}
	after, err := json.Marshal(sources.Records)
	if err != nil || string(after) != string(before) {
		t.Fatal("catalog selection changed or dropped original deprecation facts", err)
	}
}
