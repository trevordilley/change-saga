package server

import (
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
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

func TestWhiteboardFilterScriptSkipsPlanBoardsAndCachesPaintQueries(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	end := strings.Index(whiteboardJavaScript, "  // Each visible node")
	script := `const assert=require('node:assert/strict');
 let queries=0, plan=true;
 const count={textContent:''},clear={addEventListener(){}};
 const panel={dataset:{whiteboardPrototype:'draft'}};
 const element={dataset:{instancePath:'draft',intent:'proposed',stories:'urn:change-saga:test:story:read'},closest(){return null}};
 const q=(selector)=>{queries++;return plan?null:selector.includes('filter-count')?count:clear};
 const qa=(selector)=>{queries++;return selector==='[data-intent]'?[element]:selector==='[data-whiteboard-prototype]'?[panel]:[]};
 const pageScope={signal:undefined};
 ` + whiteboardJavaScript[:end] + `
 const absent=prepareWhiteboardFilters({},{});absent.paint(new Map());
 assert.equal(queries,1,'Plan boards return before reading filter-only controls');
 plan=false;const filters=prepareWhiteboardFilters({},{});queries=0;
 filters.paint();filters.paint();assert.equal(queries,0,'painting never queries the DOM');
 assert.equal(count.textContent,'1 of 1 elements match');assert.equal(panel.dataset.filterMatch,'true');
 `
	path := filepath.Join(t.TempDir(), "filters.cjs")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}
