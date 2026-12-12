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
 const q=(selector)=>{queries++;return plan?null:selector.includes('filter-count')?count:selector.includes('filter-clear')?clear:null};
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
	if len(view.Features[0].StoryOptions) != 1 || view.Features[0].StoryOptions[0].Title != "Pay by card" {
		t.Fatal(view.Features[0].StoryOptions)
	}
	// Story moves change feature selection without rewriting any diagram links.
	records.Stories[0].Feature = "tracking"
	moved := &whiteboardView{}
	populateWhiteboardStoryFilters(moved, "test", records, metadata)
	if len(moved.Features) != 1 || moved.Features[0].Title != "Order tracking" || moved.Features[0].Stories != first+" "+second {
		t.Fatal(moved.Features)
	}
}

func TestWhiteboardScriptRequiresFeaturesAndNarrowsEachStoryGroup(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	end := strings.Index(whiteboardJavaScript, "  // Each visible node")
	script := `const assert=require('node:assert/strict');
 const one='urn:change-saga:test:story:one',two='urn:change-saga:test:story:two',three='urn:change-saga:test:story:three';
 const input=(value)=>({value,checked:false,addEventListener(event,fn){this[event]=fn}});
 const first=input(one),second=input(two),third=input(three),checkout=input('checkout'),tracking=input('tracking'),emptyFeature=input('empty');
 const row=(textContent)=>({hidden:false,textContent});checkout.row=row('Checkout');tracking.row=row('Order tracking');emptyFeature.row=row('Empty feature');
 for(const feature of [checkout,tracking,emptyFeature]) feature.closest=()=>feature.row;
 const group=(id,stories)=>({dataset:{whiteboardStoryGroup:id},hidden:true,stories});
 const groups=[group('checkout',[first,third]),group('tracking',[second]),group('empty',[])];
 const clear={addEventListener(event,fn){this[event]=fn}},search={value:'',addEventListener(event,fn){this[event]=fn}},count={textContent:''},prompt={hidden:false},empty={hidden:true};
 const node=(path,stories)=>({dataset:{instancePath:path,intent:'implemented',stories},closest(){return null}}),a=node('a',one),b=node('b',two),c=node('c',three),unlinked=node('unlinked','');
 const pageScope={signal:undefined};let queries=0;
 const q=(selector)=>{queries++;return selector.includes('filter-count')?count:selector.includes('feature-search')?search:selector.includes('feature-empty')?empty:selector.includes('story-prompt')?prompt:clear};
 const qa=(selector,root)=>{queries++;return selector==='[data-intent]'?[a,b,c,unlinked]:selector==='[data-whiteboard-feature]'?[checkout,tracking,emptyFeature]:selector==='[data-whiteboard-story-group]'?groups:selector==='[data-whiteboard-story]'?root.stories:[]};
 ` + whiteboardJavaScript[:end] + `
 let filters;const board={dispatchEvent(){filters.paint()}};filters=prepareWhiteboardFilters(board,{});
 queries=0;filters.paint();assert.equal(count.textContent,'4 of 4 elements match');assert.ok(groups.every(g=>g.hidden));assert.equal(prompt.hidden,false);
 checkout.checked=true;checkout.change();assert.equal(count.textContent,'2 of 4 elements match');assert.equal(groups[0].hidden,false);assert.equal(groups[1].hidden,true);assert.equal(prompt.hidden,true);
 first.checked=true;first.change();assert.equal(count.textContent,'1 of 4 elements match');assert.equal(c.dataset.filterMatch,'false');
 // Adding a feature includes all of its stories, while retaining the first feature's subset.
 tracking.checked=true;tracking.change();assert.equal(count.textContent,'2 of 4 elements match');assert.equal(first.checked,true);assert.equal(third.checked,false);assert.equal(groups[1].hidden,false);
 third.checked=true;third.change();assert.equal(count.textContent,'3 of 4 elements match');
 // Searching only limits the feature choices; checked features and their story groups remain active.
 search.value='track';search.input();assert.equal(checkout.row.hidden,true);assert.equal(tracking.row.hidden,false);assert.equal(groups[0].hidden,false);assert.equal(count.textContent,'3 of 4 elements match');
 search.value='no match';search.input();assert.equal(empty.hidden,false);
 search.keydown({key:'Escape',preventDefault(){},stopPropagation(){}});assert.equal(search.value,'');assert.equal(empty.hidden,true);assert.equal(checkout.row.hidden,false);
 checkout.checked=false;checkout.change();assert.equal(count.textContent,'1 of 4 elements match');assert.equal(first.checked,false);assert.equal(third.checked,false);assert.equal(groups[0].hidden,true);
 checkout.checked=true;checkout.change();assert.equal(count.textContent,'3 of 4 elements match');
 tracking.checked=false;checkout.checked=false;emptyFeature.checked=true;emptyFeature.change();assert.equal(count.textContent,'0 of 4 elements match');
 search.value='track';search.input();clear.click();assert.equal(count.textContent,'4 of 4 elements match');assert.ok(groups.every(g=>g.hidden));assert.equal(prompt.hidden,false);assert.equal(search.value,'');assert.equal(checkout.row.hidden,false);assert.equal(queries,0);
 `
	path := filepath.Join(t.TempDir(), "feature-filters.cjs")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}
