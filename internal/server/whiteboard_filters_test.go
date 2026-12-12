package server

import (
	"html/template"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
)

func TestWhiteboardFilterMetadataEnhancesLegacySVG(t *testing.T) {
	const urn = "urn:change-saga:test:story:read"
	visual := template.HTML(`<svg xmlns="http://www.w3.org/2000/svg"><g data-instance-path="frame"><rect width="100" height="80"/><g data-instance-path="frame/child"><rect width="20" height="20"/></g></g></svg>`)
	enhanced := enhanceWhiteboardFilters(visual, map[string]diagram.SemanticMetadata{
		"frame":       {Intent: "proposed", Stories: []string{}},
		"frame/child": {Intent: "implemented", Stories: []string{urn}},
	})
	for _, want := range []string{`data-intent="proposed"`, `data-intent="implemented"`, `data-stories="` + urn + `"`, `data-stories=""`} {
		if !strings.Contains(string(enhanced), want) {
			t.Fatal(enhanced)
		}
	}
	if strings.Contains(string(visual), "data-intent") {
		t.Fatal("changed source")
	}
	inline, err := inlineWhiteboardSVG([]byte(enhanced))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inline, `data-stories="`+urn+`"`) {
		t.Fatal("sanitizer dropped filter metadata", inline)
	}
}
