package server

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func nativeCallerFunction(t *testing.T, script, start, next string) string {
	t.Helper()
	a := strings.Index(script, start)
	if a < 0 {
		t.Fatal("native caller function missing", start)
	}
	b := strings.Index(script[a:], next)
	if b < 0 {
		t.Fatal("native caller boundary missing", next)
	}
	return script[a : a+b]
}

// Exercise actual native functions, including exact live arguments and the
// static asset receipt boundary. No transport, producer or renderer is copied.
func TestStaticNativeEmbeddedReadCallers(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	functions := map[string]string{
		"diagram":     nativeCallerFunction(t, diagramInteractionsJavaScript, "function materialize(node)", "function addNote(node)"),
		"deprecation": nativeCallerFunction(t, deprecationJavaScript, "async function openDeprecation(button)", "function showDeprecationList(button)"),
		"prototype":   nativeCallerFunction(t, whiteboardJavaScript, "function prepareWhiteboardPrototypes(", "function prepareWhiteboards(root)"),
	}
	encoded, err := json.Marshal(functions)
	if err != nil {
		t.Fatal(err)
	}
	script := `
const assert=require('node:assert/strict');
const functions=FUNCTIONS;
(async()=>{
  // The existing app fetch seam must receive unmodified native coordinates,
  // credentials and lifetime signal; native fetch is forbidden in these reads.
  {
    const cache=new Map(),inflight=new Map(),signal=new AbortController().signal,calls=[];
    const fetch=()=>{throw new Error('diagram bypassed prepared read seam')};
    const fetchNative=(url,init)=>{calls.push({url,init});return Promise.resolve({ok:true,text:async()=>'<button>Native action</button>'})};
    const materialize=eval('('+functions.diagram+')');
    const bound={dataset:{documentationTarget:'urn:change-saga:test:component:store',documentationRevision:'r1',sourceRelationship:'edge'}};
    assert.equal(await materialize(bound),'<button>Native action</button>');
    let u=new URL(calls[0].url,'https://native.test');
    assert.equal(u.pathname,'/api/diagram-annotation');assert.equal(u.searchParams.get('target'),bound.dataset.documentationTarget);
    assert.equal(u.searchParams.get('content_digest'),'r1');assert.equal(u.searchParams.get('relationship'),'edge');
    const whiteboard={dataset:{whiteboardElement:'use-000',whiteboardBoard:'usage-owners',whiteboardContentDigest:'sha256:exact'},closest:()=>true};
    const before=calls.length;
    await Promise.all([materialize(whiteboard),materialize(whiteboard)]);await materialize(whiteboard);
    assert.equal(calls.length,before+1,'coalesced/cached action read changed');
    u=new URL(calls[1].url,'https://native.test');assert.equal(u.pathname,'/api/whiteboard-element');
    assert.equal(u.searchParams.get('board'),'usage-owners');assert.equal(u.searchParams.get('content_digest'),'sha256:exact');
    assert.equal(u.searchParams.get('element'),'use-000');assert.equal(u.searchParams.get('saved'),'1');assert(!u.searchParams.has('target'));
    for(const call of calls){assert.equal(call.init.credentials,'same-origin');assert.equal(call.init.signal,signal)}
  }
  {
    let deprecationRequest=0;const pageScope={signal:new AbortController().signal},drawerOpener={},body={},drawer={dataset:{drawerMode:'deprecations'}},calls=[],installed=[];
    const q=selector=>selector==='.drawer-body'?body:drawer;
    const hideDeprecationPreview=()=>{},restoreDrawerContent=()=>{},configureDrawer=()=>{},showDrawer=()=>{};
    const fetch=()=>{throw new Error('deprecation bypassed prepared read seam')};
    const fetchNative=async(url,init)=>{calls.push({url,init});return {ok:true,text:async()=>'<article>Native deprecation</article>'}};
    const installNativeHTML=(target,html)=>installed.push({target,html});
    const open=eval('('+functions.deprecation+')'),url='/api/deprecations?target=urn%3Achange-saga%3Atest%3Acomponent%3Astore&children=0&children=1&deprecation=exact';
    await open({dataset:{deprecationDetail:url}});
    assert.equal(calls.length,1);assert.equal(calls[0].url,url);assert.equal(calls[0].init.signal,pageScope.signal);assert.equal(calls[0].init.credentials,'same-origin');
    assert.deepEqual(installed,[{target:body,html:'<article>Native deprecation</article>'}]);
  }
  for(const mode of ['live','static']){
    const controller=new AbortController(),pageScope={signal:controller.signal},calls=[],frames=[],resources=[];
    const original='/features/core/prototypes/example/revisions/exact/index.html';
    const focusButton={addEventListener(){}},content={childNodes:[],replaceChildren(...nodes){this.childNodes=nodes}};
    const panel={dataset:{whiteboardPrototype:'preview',prototypeFrameUrl:original},style:{},isConnected:true,getAttribute:()=> 'Native preview',contains:()=>false};
    const board={dataset:{},addEventListener(){}},viewport={focus(){}};
    const q=(selector)=>selector==='[data-prototype-body]'?content:selector==='[data-prototype-focus]'?focusButton:null;
    const qa=()=>[panel];
    const document={activeElement:null,createElement(tag){assert.equal(tag,'iframe');const frame={setAttribute(){},addEventListener(){},remove(){}};frames.push(frame);return frame}};
    const fetch=async(url,init)=>{assert.equal(mode,'live');calls.push({kind:'live',url,init});return {ok:true}};
    const fetchNative=async(url,init,representation)=>{assert.equal(mode,'static');calls.push({kind:'prepared',url,init,representation});return {ok:true}};
    if(mode==='static')globalThis.ChangeSagaStaticNavigation={resourceURL(url,active){resources.push({url,active});return '/published/_saga/static-documents/exact.html'}};
    else delete globalThis.ChangeSagaStaticNavigation;
    const prepare=eval('('+functions.prototype+')');
    const view=prepare(board,viewport,new Map([['preview',{bounds:{x:0,y:0,width:10,height:10}}]]),()=>{});
    view.paint({x:0,y:0,width:100,height:100},{width:100,height:100},1);
    await new Promise(resolve=>setImmediate(resolve));
    assert.equal(calls.length,1);assert.equal(calls[0].url,original);assert(calls[0].init.signal instanceof AbortSignal);
    assert.equal(frames.length,1);assert.equal(content.childNodes[0],frames[0]);
    if(mode==='live'){assert.equal(calls[0].init.method,'HEAD');assert.equal(frames[0].src,original);assert.equal(resources.length,0)}
    else{assert.equal(calls[0].init.method,undefined);assert.equal(calls[0].representation,'asset');assert.equal(frames[0].src,'/published/_saga/static-documents/exact.html');assert.deepEqual(resources,[{url:original,active:true}])}
    view.dispose();controller.abort();delete globalThis.ChangeSagaStaticNavigation;
  }
})().catch(error=>{console.error(error);process.exitCode=1});
`
	script = strings.Replace(script, "FUNCTIONS", string(encoded), 1)
	file := filepath.Join(t.TempDir(), "native-callers.cjs")
	if err := os.WriteFile(file, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.CommandContext(t.Context(), node, file).CombinedOutput(); err != nil {
		t.Fatalf("native embedded read callers: %v\n%s", err, output)
	}
}
