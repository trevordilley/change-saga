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
 let queries=0, plan=true, storyReads=0;
 const count={textContent:''},clear={addEventListener(){}};
 const panel={dataset:{whiteboardPrototype:'draft'}};
 const element={dataset:{instancePath:'draft',intent:'proposed',stories:'urn:change-saga:test:story:read'},closest(){return null}};
 Object.defineProperty(element.dataset,'stories',{get(){storyReads++;return 'urn:change-saga:test:story:read'}});
 const q=(selector)=>{queries++;return plan?null:selector.includes('filter-count')?count:selector.includes('filter-clear')?clear:null};
 const qa=(selector)=>{queries++;return selector==='[data-intent]'?[element]:selector==='[data-whiteboard-prototype]'?[panel]:[]};
 const pageScope={signal:undefined};
 ` + whiteboardJavaScript[:end] + `
 const absent=prepareWhiteboardFilters({},{});absent.paint(new Map());
 assert.equal(queries,1,'Plan boards return before reading filter-only controls');
 plan=false;const filters=prepareWhiteboardFilters({},{});queries=0;
 filters.paint();filters.paint();assert.equal(queries,0,'painting never queries the DOM');assert.equal(storyReads,1,'camera frames reuse cached story metadata');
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
	if len(view.Features) != 2 || view.Features[0].Title != "Checkout" || view.Features[0].Stories != first || view.Features[1].Stories != second {
		t.Fatalf("%+v", view.Features)
	}
	// Story moves change feature selection without rewriting any diagram links.
	records.Stories[0].Feature = "tracking"
	moved := &whiteboardView{}
	populateWhiteboardStoryFilters(moved, "test", records, metadata)
	if len(moved.Features) != 1 || moved.Features[0].Title != "Order tracking" || moved.Features[0].Stories != first+" "+second {
		t.Fatal(moved.Features)
	}
}

func TestWhiteboardComboboxSearchSelectionAndFiltering(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	end := strings.Index(whiteboardJavaScript, "  // Each visible node")
	script := `const assert=require('node:assert/strict');
 class Control {
  constructor(text='',dataset={}){this.textContent=text;this.dataset=dataset;this.value='';this.hidden=false;this.attrs={};this.listeners={};this.id=text;}
  addEventListener(event,fn){this.listeners[event]=fn}
  setAttribute(key,value){this.attrs[key]=value} removeAttribute(key){delete this.attrs[key]}
  fire(event,extra={}){this.listeners[event]?.({preventDefault(){},stopPropagation(){},...extra})}
  focus(){if(focused!==this){focused?.fire('focusout',{relatedTarget:this});focused=this;this.fire('focus')}}
  scrollIntoView(){} closest(){return null}
 }
 let focused=null,queries=0;
 const one='urn:change-saga:test:story:one',two='urn:change-saga:test:story:two',three='urn:change-saga:test:story:three';
 const option=(key,title,stories)=>new Control(title,{whiteboardScopeOption:key,scopeTitle:title,scopeStories:stories});
 const checkout=option('checkout','Checkout',one+' '+three),tracking=option('tracking','Order tracking',two),emptyFeature=option('empty','Empty','');
 const options=[checkout,tracking,emptyFeature];
 const chips=options.map(option=>new Control('',{whiteboardSelectedFeature:option.dataset.whiteboardScopeOption}));
 const removals=options.map(option=>new Control('',{whiteboardFeatureRemove:option.dataset.whiteboardScopeOption}));
 const input=new Control(),list=new Control(),empty=new Control(),summary=new Control(),picker=new Control(),count=new Control(),clear=new Control(),proposed=new Control();
 proposed.value='proposed';proposed.checked=false;
 picker.contains=node=>[picker,input,list,empty,summary,...options].includes(node);
 const element=(path,stories)=>new Control('',{instancePath:path,intent:'implemented',stories});
 const nodes=[element('a',one),element('b',two),element('c',three),element('unlinked','')];
 const controls={'[data-whiteboard-filter-count]':count,'[data-whiteboard-scope-picker]':picker,'[data-whiteboard-scope-search]':input,'[data-whiteboard-scope-options]':list,'[data-whiteboard-scope-empty]':empty,'[data-whiteboard-scope-summary]':summary,'[data-whiteboard-filter-clear]':clear};
 const q=selector=>{queries++;return controls[selector]},qa=selector=>{queries++;return selector==='[data-intent]'?nodes:selector==='[data-whiteboard-intent]'?[proposed]:selector==='[data-whiteboard-scope-option]'?options:selector==='[data-whiteboard-selected-feature]'?chips:selector==='[data-whiteboard-feature-remove]'?removals:[]};
 const pageScope={signal:undefined},document={addEventListener(event,fn){this[event]=fn}};
 ` + whiteboardJavaScript[:end] + `
 let filters;const board={dispatchEvent(){filters.paint()}};filters=prepareWhiteboardFilters(board,{});queries=0;filters.paint();
 assert.equal(count.textContent,'4 of 4 elements match');assert.equal(input.attrs['aria-expanded'],'false');
 input.focus();assert.equal(list.hidden,false);assert.equal(input.attrs['aria-expanded'],'true');
 input.value='track';input.fire('input');assert.equal(checkout.hidden,true);assert.equal(tracking.hidden,false);assert.equal(count.textContent,'4 of 4 elements match');
 input.fire('keydown',{key:'Enter'});assert.equal(tracking.attrs['aria-selected'],'true');assert.equal(count.textContent,'1 of 4 elements match');assert.equal(chips[1].hidden,false);assert.equal(chips[0].hidden,true);
 // A second feature adds its currently owned referenced stories to the filter.
 input.value='';input.fire('input');input.fire('keydown',{key:'Home'});input.fire('keydown',{key:'Enter'});
 assert.equal(checkout.attrs['aria-selected'],'true');assert.equal(count.textContent,'3 of 4 elements match');
 input.value='checkout';input.fire('input');assert.equal(tracking.hidden,true);assert.equal(count.textContent,'3 of 4 elements match');
 input.value='does not exist';input.fire('input');assert.equal(empty.hidden,false);assert.equal(input.attrs['aria-activedescendant'],undefined);
 input.fire('keydown',{key:'Escape'});assert.equal(list.hidden,true);assert.equal(empty.hidden,true);assert.equal(count.textContent,'3 of 4 elements match');
 input.fire('click');assert.equal(list.hidden,false);input.fire('keydown',{key:'Tab'});assert.equal(list.hidden,true);
 input.fire('click');document.pointerdown({target:{}});assert.equal(list.hidden,true);
 // Removing a selected feature by its x preserves the others and keeps a closed dropdown closed.
 removals[0].fire('click');assert.equal(checkout.attrs['aria-selected'],'false');assert.equal(chips[0].hidden,true);assert.equal(chips[1].hidden,false);assert.equal(count.textContent,'1 of 4 elements match');assert.equal(list.hidden,true);
 proposed.checked=true;proposed.fire('change');assert.equal(count.textContent,'0 of 4 elements match');
 clear.fire('click');assert.equal(count.textContent,'4 of 4 elements match');assert.equal(input.value,'');assert.equal(summary.hidden,true);assert.equal(list.hidden,true);assert.equal(proposed.checked,false);
 input.fire('click');emptyFeature.fire('click');assert.equal(count.textContent,'0 of 4 elements match');clear.fire('click');
 assert.equal(queries,0,'selection and paint use only cached DOM references');
 `
	path := filepath.Join(t.TempDir(), "combobox-filters.cjs")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}

func TestWhiteboardFilterPanelClosesWithoutClearingSelection(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	end := strings.Index(whiteboardJavaScript, "  // Each visible node")
	script := `const assert=require('node:assert/strict');
 const control=()=>({listeners:{},addEventListener(event,fn){this.listeners[event]=fn},fire(event,extra={}){this.listeners[event]?.({preventDefault(){},stopPropagation(){},...extra})}});
 let focuses=0,closes=0,resets=0;
 const trigger={focus(){focuses++}},dismiss=control(),clear=control(),panel=control(),count={textContent:''};panel.open=true;panel.contains=target=>target===dismiss||target===trigger||target===clear;
 const q=selector=>selector.includes('filter-count')?count:selector==='.whiteboard-filters'?panel:selector===':scope > summary'?trigger:selector.includes('filter-close')?dismiss:selector.includes('filter-clear')?clear:null;
 const qa=()=>[],pageScope={signal:undefined},document={addEventListener(event,fn){this[event]=fn}};
 ` + whiteboardJavaScript[:end] + `
 prepareWhiteboardScopePicker=()=>({close(){closes++},reset(){resets++}});
 const filters=prepareWhiteboardFilters({dispatchEvent(){}},{});filters.paint();
 dismiss.fire('click');assert.equal(panel.open,false);assert.equal(focuses,1);assert.equal(closes,1);assert.equal(resets,0);
 let stopped=0;panel.fire('keydown',{key:'Escape',preventDefault(){stopped++},stopPropagation(){stopped++}});assert.equal(stopped,0,'closed Filters must let Escape reach app handlers');assert.equal(focuses,1);
 panel.open=true;panel.fire('keydown',{key:'Escape'});assert.equal(panel.open,false);assert.equal(focuses,2);assert.equal(resets,0);
 panel.open=true;document.pointerdown({target:clear});assert.equal(panel.open,true);
 document.pointerdown({target:{}});assert.equal(panel.open,false);assert.equal(focuses,2,'outside clicks keep their own focus');assert.equal(resets,0);
 panel.fire('toggle');assert.equal(closes,4);assert.equal(resets,0,'closing never clears selected features');
 `
	path := filepath.Join(t.TempDir(), "filter-panel.cjs")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}
