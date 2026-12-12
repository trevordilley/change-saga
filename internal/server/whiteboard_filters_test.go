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
	// Story moves change feature selection without rewriting any diagram links.
	records.Stories[0].Feature = "tracking"
	moved := &whiteboardView{}
	populateWhiteboardStoryFilters(moved, "test", records, metadata)
	if len(moved.Features) != 1 || moved.Features[0].Title != "Order tracking" || moved.Features[0].Stories != first+" "+second {
		t.Fatal(moved.Features)
	}
}

func TestWhiteboardScriptNarrowsStoriesWithinSelectedFeature(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	end := strings.Index(whiteboardJavaScript, "  // Each visible node")
	script := `const assert=require('node:assert/strict');
 const one='urn:change-saga:test:story:one',two='urn:change-saga:test:story:two',three='urn:change-saga:test:story:three';
 const input=(value)=>({value,checked:false,row:{hidden:false},closest(){return this.row},addEventListener(event,fn){this[event]=fn}});
 const first=input(one),second=input(two),third=input(three),clear={addEventListener(event,fn){this[event]=fn}},count={textContent:''},legend={textContent:''};
 const node=(path,stories)=>({dataset:{instancePath:path,intent:'implemented',stories},closest(){return null}}),a=node('a',one),b=node('b',two),c=node('c',three);
 const pageScope={signal:undefined};let queries=0;
 const q=(selector)=>{queries++;return selector.includes('filter-count')?count:selector.includes('story-scope')?legend:clear};
 const qa=(selector)=>{queries++;return selector==='[data-intent]'?[a,b,c]:selector==='[data-whiteboard-story]'?[first,second,third]:[]};
 ` + whiteboardJavaScript[:end] + `
 let picker;
 prepareWhiteboardFeaturePicker=(board,notify)=>{
  let feature='',members=new Set();picker={selected:()=>feature,label:()=>feature==='checkout'?'Checkout':'Tracking',members:()=>members,
   choose(value,stories){feature=value;members=new Set(stories);notify()},reset(){this.choose('',[])}};return picker;
 };
 let filters;const board={dispatchEvent(){filters.paint()}};filters=prepareWhiteboardFilters(board,{});
 queries=0;filters.paint();assert.equal(count.textContent,'3 of 3 elements match');
 picker.choose('checkout',[one,three]);assert.equal(count.textContent,'2 of 3 elements match');assert.equal(second.row.hidden,true);assert.equal(legend.textContent,'Stories in Checkout');
 first.checked=true;first.change();assert.equal(count.textContent,'1 of 3 elements match');assert.equal(c.dataset.filterMatch,'false');
 third.checked=true;third.change();assert.equal(count.textContent,'2 of 3 elements match');
 picker.choose('tracking',[two]);assert.equal(count.textContent,'1 of 3 elements match');assert.equal(first.checked,false);assert.equal(third.checked,false);assert.equal(first.row.hidden,true);assert.equal(second.row.hidden,false);
 // A feature with no referenced stories must not accidentally broaden to everything.
 picker.choose('empty',[]);assert.equal(count.textContent,'0 of 3 elements match');
 clear.click();assert.equal(count.textContent,'3 of 3 elements match');assert.equal(first.row.hidden,false);assert.equal(picker.selected(),'');assert.equal(legend.textContent,'Stories in all features');assert.equal(queries,0);
 `
	path := filepath.Join(t.TempDir(), "feature-filters.cjs")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}

func TestWhiteboardFeaturePickerSearchAndKeyboard(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	end := strings.Index(whiteboardJavaScript, "  // Filters change paint only;")
	script := `const assert=require('node:assert/strict');
 class Control {
  constructor(text=''){this.textContent=text;this.value='';this.hidden=false;this.dataset={};this.attrs={};this.listeners={};}
  addEventListener(event,fn){this.listeners[event]=fn}
  setAttribute(key,value){this.attrs[key]=value} removeAttribute(key){delete this.attrs[key]}
  fire(event,extra={}){this.listeners[event]?.({preventDefault(){},stopPropagation(){},...extra})}
  focus(){if(focused!==this){focused=this;this.fire('focus')}} select(){} scrollIntoView(){}
 }
 let focused=null,queries=0;
 const input=new Control(),toggle=new Control(),list=new Control(),empty=new Control(),picker=new Control();
 picker.contains=node=>[input,toggle,list,empty,...options].includes(node);
 const option=(id,text,feature,stories)=>{const c=new Control(text);c.id=id;c.dataset={whiteboardFeature:feature,featureStories:stories};return c};
 const options=[option('all','All features','',''),option('checkout','Checkout','checkout','one three'),option('tracking','Order tracking','tracking','two')];
 const controls={'[data-whiteboard-feature-picker]':picker,'[data-whiteboard-feature-search]':input,'[data-whiteboard-feature-toggle]':toggle,'[data-whiteboard-feature-options]':list,'[data-whiteboard-feature-empty]':empty};
 const q=selector=>{queries++;return controls[selector]},qa=()=>{queries++;return options};
 const pageScope={signal:undefined},document={addEventListener(event,fn){this[event]=fn}};
 ` + whiteboardJavaScript[:end] + `
 let changes=0;const api=prepareWhiteboardFeaturePicker({},()=>changes++);queries=0;
 assert.equal(input.value,'All features');assert.equal(input.attrs['aria-expanded'],'false');
 input.focus();input.value='track';input.fire('input');assert.equal(options[1].hidden,true);assert.equal(options[2].hidden,false);assert.equal(changes,0);
 input.fire('keydown',{key:'ArrowDown'});input.fire('keydown',{key:'Enter'});
 assert.equal(api.selected(),'tracking');assert.deepEqual([...api.members()],['two']);assert.equal(input.value,'Order tracking');assert.equal(input.attrs['aria-expanded'],'false');assert.equal(options[2].attrs['aria-selected'],'true');
 input.value='does not exist';input.fire('input');assert.equal(empty.hidden,false);assert.equal(input.attrs['aria-activedescendant'],undefined);
 input.fire('keydown',{key:'Escape'});assert.equal(input.value,'Order tracking');assert.equal(api.selected(),'tracking');
 toggle.fire('click');input.fire('keydown',{key:'Home'});input.fire('keydown',{key:'ArrowDown'});input.fire('keydown',{key:'Enter'});
 assert.equal(api.selected(),'checkout');assert.deepEqual([...api.members()],['one','three']);
 input.value='track';input.fire('input');input.fire('keydown',{key:'Tab'});assert.equal(input.value,'Checkout');assert.equal(list.hidden,true);
 toggle.fire('click');document.pointerdown({target:{}});assert.equal(list.hidden,true);
 api.reset();assert.equal(api.selected(),'');assert.equal(input.value,'All features');assert.equal(queries,0);
 `
	path := filepath.Join(t.TempDir(), "feature-picker.cjs")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(node, path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}
