package server

import (
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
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

func TestWhiteboardFeatureFiltersUseReferencedStoriesAndCurrentMembership(t *testing.T) {
	const first = "urn:change-saga:test:story:first"
	const second = "urn:change-saga:test:story:second"
	const missing = "urn:change-saga:test:story:missing"
	records := requirements.Document{Features: []applayout.Feature{
		{FeatureManifest: applayout.FeatureManifest{ID: "checkout", Title: "Checkout"}},
		{FeatureManifest: applayout.FeatureManifest{ID: "tracking", Title: "Order tracking"}},
	}, Stories: []requirements.Story{
		{Identity: requirements.StoryIdentity{ID: "first"}, Feature: "checkout", CurrentRevision: &requirements.Revision{Title: "Pay by card"}},
		{Identity: requirements.StoryIdentity{ID: "second"}, Feature: "tracking", CurrentRevision: &requirements.Revision{Title: "Track a shipment"}},
		{Identity: requirements.StoryIdentity{ID: "off-board"}, Feature: "checkout", CurrentRevision: &requirements.Revision{Title: "Off board"}},
	}}
	metadata := map[string]diagram.SemanticMetadata{"a": {Stories: []string{first, second, missing}}, "b": {Stories: []string{first}}}
	view := &whiteboardView{}
	populateWhiteboardStoryFilters(view, "test", records, metadata)
	if len(view.Stories) != 3 || len(view.Features) != 2 || view.Features[0].Title != "Checkout" || view.Features[0].Stories != first || view.Features[1].Stories != second {
		t.Fatalf("%+v / %+v", view.Features, view.Stories)
	}
	// Story moves change feature selection without rewriting any diagram links.
	records.Stories[0].Feature = "tracking"
	moved := &whiteboardView{}
	populateWhiteboardStoryFilters(moved, "test", records, metadata)
	if len(moved.Features) != 1 || moved.Features[0].Title != "Order tracking" || moved.Features[0].Stories != first+" "+second {
		t.Fatal(moved.Features)
	}
}

func TestWhiteboardScriptUnionsFeatureAndStorySelections(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	end := strings.Index(whiteboardJavaScript, "  // Each visible node")
	script := `const assert=require('node:assert/strict');
 const one='urn:change-saga:test:story:one',two='urn:change-saga:test:story:two';
 const input=(extra)=>({checked:false,...extra,addEventListener(event,fn){this[event]=fn}});
 const feature=input({dataset:{featureStories:one}}),story=input({value:two}),clear={addEventListener(event,fn){this[event]=fn}},count={textContent:''};
 const node=(path,stories)=>({dataset:{instancePath:path,intent:'implemented',stories},closest(){return null}}),a=node('a',one),b=node('b',two);
 const pageScope={signal:undefined};let queries=0;
 const q=(selector)=>{queries++;return selector.includes('filter-count')?count:clear};
 const qa=(selector)=>{queries++;return selector==='[data-intent]'?[a,b]:selector==='[data-whiteboard-feature]'?[feature]:selector==='[data-whiteboard-story]'?[story]:[]};
 ` + whiteboardJavaScript[:end] + `
 let filters;const board={dispatchEvent(){filters.paint()}};filters=prepareWhiteboardFilters(board,{});
 queries=0;filters.paint();assert.equal(count.textContent,'2 of 2 elements match');
 feature.checked=true;feature.change();assert.equal(count.textContent,'1 of 2 elements match');assert.equal(b.dataset.filterMatch,'false');
 story.checked=true;story.change();assert.equal(count.textContent,'2 of 2 elements match');
 feature.checked=false;feature.change();assert.equal(a.dataset.filterMatch,'false');
 clear.click();assert.equal(count.textContent,'2 of 2 elements match');assert.equal(story.checked,false);assert.equal(feature.checked,false);assert.equal(queries,0);
 `
	path := filepath.Join(t.TempDir(), "feature-filters.cjs")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}
