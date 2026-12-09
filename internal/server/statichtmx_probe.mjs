// Actual Go-emitted adapter + pinned vendored htmx against concrete files only.
// No logical route renderer, request-dependent body or application headers.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {join} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
let chromium;try {({chromium}=require('@playwright/test'));}catch {({chromium}=require('playwright'));}
const fixture=JSON.parse(await readFile(process.argv[2],'utf8')), output=process.argv[3];
const files=new Map(Object.entries(fixture.files).map(([path,file])=>[path,{body:Buffer.from(file.body,'base64'),media:file.media_type}]));
const evidence={scope:'Focused htmx transport/native compositor boundary; later native app fetch/navigation integration remains separate.',requests:[],samples:[]};
function home(c) {
 return `<!doctype html><meta charset="utf-8"><title>Fixture home</title><meta name="htmx-config" content='{"allowEval":false,"allowScriptTags":false,"historyCacheSize":0,"refreshOnHistoryMiss":false}'><script>window.originalFetch=fetch;window.originalXHR=XMLHttpRequest;</script><script src="${c.request_bootstrap}"></script><script src="${c.directories}"></script><script src="${c.initializer}"></script><script src="${c.bootstrap}"></script><script src="/fixture-htmx.js" defer></script><body hx-boost="true" hx-target="#page" hx-swap="innerHTML" hx-history="false"><aside id="changed-files-panel" data-saga-shell="transport-fixture"><span id="kept-marker">Kept sidebar</span><div id="sidebar-tabs"></div><div id="code-side"></div><div id="nav-state"></div></aside><div id="page-tabs"></div><div id="page" hx-history-elt><a id="go" href="${c.base}plans/work?view=saga#saved">Target</a><a id="alias" href="${c.base}records/example">Alias</a><form id="query" method="get" action="${c.base}plans"><input name="q" value="café &amp; 😺"><input name="archived" value=""><button>Filter</button></form><button id="missing" hx-get="${c.base}plans/work?unknown=1" hx-target="#page">Missing</button></div><script>
 window.events=[];window.staticErrors=[];
 document.addEventListener('saga:staticRequestError',event=>staticErrors.push({logical:event.detail.logicalURL,fallback:event.detail.fallback}));
 // Same later-listener shell contract as appjs; metadata must be ready first.
 document.addEventListener('htmx:configRequest',event=>{const shell=document.querySelector('#changed-files-panel')?.dataset.sagaShell;const metadata=ChangeSagaStaticHTMX.metadata(event.detail);events.push({name:'laterConfigRequest',shell,retainedShell:metadata?.keptShell,header:event.detail.headers['X-Saga-Shell'],rep:metadata?.representation});if(shell!==undefined)event.detail.headers['X-Saga-Shell']=shell;});
 for(const name of ['beforeRequest','beforeOnLoad','afterRequest','afterSwap','afterSettle','sendAbort'])document.addEventListener('htmx:'+name,event=>{const m=ChangeSagaStaticHTMX.metadata(event.detail);events.push({name,path:event.detail.pathInfo?.requestPath,logical:m?.logicalURL,rep:m?.representation,shell:event.detail.requestConfig?.headers['X-Saga-Shell'],type:ChangeSagaStaticHTMX.responseHeader(event.detail,'Content-Type'),cache:ChangeSagaStaticHTMX.responseHeader(event.detail,'Cache-Control'),cursor:ChangeSagaStaticHTMX.responseHeader(event.detail,'X-Change-Saga-Next-Cursor'),total:ChangeSagaStaticHTMX.responseHeader(event.detail,'X-Change-Saga-Total'),returned:ChangeSagaStaticHTMX.responseHeader(event.detail,'X-Change-Saga-Returned'),more:ChangeSagaStaticHTMX.responseHeader(event.detail,'X-Change-Saga-Has-More'),target:event.detail.target?.id});});
 document.addEventListener('htmx:historyCacheMiss',event=>{sessionStorage.nativeHistoryEvent=JSON.stringify({path:event.detail.path,prevented:event.defaultPrevented});if(event.defaultPrevented)return;window.unhandledLiveHistory=true;});
 </script>`;
}
for(const c of fixture.cases) files.set(c.base+'start.html',{body:Buffer.from(home(c)),media:'text/html; charset=utf-8'});
files.set('/live.html',{body:Buffer.from(`<!doctype html><script>window.originalFetch=fetch;window.originalXHR=XMLHttpRequest;</script><script src="${fixture.cases[0].request_bootstrap}"></script><script src="${fixture.cases[0].bootstrap}"></script><script src="/fixture-htmx.js" defer></script><button hx-get="/live-target.html" hx-target="#live" id="live-go">Live</button><div id="live"></div>`),media:'text/html; charset=utf-8'});
files.set('/live-target.html',{body:Buffer.from('<p>Live unchanged</p>'),media:'text/html; charset=utf-8'});
const server=createServer((request,response)=>{
 const path=new URL(request.url,'http://fixture.test').pathname;
 evidence.requests.push({url:request.url,hx:request.headers['hx-request'],shell:request.headers['x-saga-shell'],history:request.headers['hx-history-restore-request']});
 const file=files.get(path);
 if(!file){response.writeHead(404);response.end('missing concrete file');return;}
 response.setHeader('Content-Type',file.media);response.end(file.body);
});
let browser;
try {
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const origin='http://127.0.0.1:'+server.address().port;
 browser=await chromium.launch({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'});
 evidence.browser=browser.version();
 const page=await browser.newPage();page.setDefaultTimeout(8000);
 const errors=[];page.on('pageerror',error=>errors.push(error.message));
 const start=async(c)=>{await page.goto(origin+c.base+'start.html');await page.waitForFunction(()=>document.getElementById('go')?.['htmx-internal-data']?.initHash!==undefined);assert(await page.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));};
 const settled=async()=>page.waitForFunction(()=>events.some(event=>event.name==='afterSettle'&&event.target==='page')&&events.some(event=>event.name==='afterSettle'&&event.target==='lazy')&&events.some(event=>event.name==='afterSettle'&&event.target==='cursor'));
 for(const c of fixture.cases) {
  await start(c);await page.locator('#go').click();await settled();
  assert.equal(await page.locator('#kept-marker').count(),1,'matching native shell stays kept');
  assert.equal(await page.locator('#saved').textContent(),'Captured native content — café 😺');
  assert.match(await page.title(),/^Captured target · Prepared shell/);
  assert.equal(new URL(page.url()).pathname,c.base+'plans/work');assert.equal(new URL(page.url()).search,'?view=saga');assert.equal(new URL(page.url()).hash,'#saved');
  let events=await page.evaluate(()=>window.events);
  assert(events.some(event=>event.name==='laterConfigRequest'&&event.shell==='transport-fixture'&&event.retainedShell==='transport-fixture'&&event.header==='transport-fixture'&&event.rep==='native-hx-kept-shell'));
  assert(events.some(event=>event.name==='beforeRequest'&&event.rep==='native-hx-kept-shell'&&event.path===origin+c.base+'plans/work?view=saga#saved'&&event.shell==='transport-fixture'));
  assert(events.some(event=>event.name==='beforeOnLoad'&&event.logical?.includes('/api/deprecations?compact=1')&&event.cache==='no-store'&&event.type==='text/html; charset=utf-8'));
  assert(events.some(event=>event.name==='beforeOnLoad'&&event.logical?.includes('/api/code?limit=1')&&event.cursor==='captured-native-cursor'&&event.total==='2'&&event.returned==='1'&&event.more==='true'));
  assert(events.every(event=>!event.path||!event.path.includes('/objects/')),'native listeners see logical URLs');
  evidence.samples.push({base:c.base,case:'kept/native lazy/title/afterSwap',events});
  await start(c);await page.evaluate(()=>document.querySelector('#changed-files-panel').dataset.sagaShell='stale');await page.locator('#go').click();await settled();
  assert.equal(await page.locator('#kept-marker').count(),0,'stale shell replaced through native OOB');
  assert.equal(await page.locator('#changed-files-panel').getAttribute('data-saga-shell'),'transport-fixture');
  assert(await page.evaluate(()=>events.some(event=>event.name==='beforeRequest'&&event.rep==='native-hx-replacement-shell'&&event.shell==='stale')));
  assert(await page.evaluate(()=>events.some(event=>event.name==='laterConfigRequest'&&event.shell==='stale'&&event.retainedShell==='stale'&&event.header==='stale'&&event.rep==='native-hx-replacement-shell')));
  evidence.samples.push({base:c.base,case:'replacement native OOB'});
  await start(c);await page.locator('#query button').click();await settled();
  let url=new URL(page.url());assert.equal(url.pathname,c.base+'plans');assert.equal(url.searchParams.get('q'),'café & 😺');assert.equal(url.search,'?q=caf%C3%A9%20%26%20%F0%9F%98%BA&archived=');
  assert(await page.evaluate(()=>events.some(event=>event.name==='beforeRequest'&&event.logical?.includes('q=caf'))));
  evidence.samples.push({base:c.base,case:'boosted query form with directory mapper',url:page.url()});
  await start(c);await page.locator('#alias').click();await settled();
  assert.equal(new URL(page.url()).pathname,c.base+'plans/work');assert.equal(new URL(page.url()).hash,'#saved');
  evidence.samples.push({base:c.base,case:'captured alias resolved before XHR'});
  // Unknown semantic query cannot reach an endpoint or offer a fake fallback.
  await start(c);const count=evidence.requests.length;await page.locator('#missing').click();await page.locator('[data-saga-static-error]').waitFor();
  assert.equal(evidence.requests.slice(count).filter(request=>request.hx).length,0);
  assert.equal(await page.locator('[data-saga-static-error] a').count(),0);
  // An unavailable partial can still offer an exact validated full document.
  await start(c);
  await page.evaluate(()=>{
   const source=JSON.parse(JSON.stringify(__changeSagaStaticHTMX));
   source.requests.entries=source.requests.entries.filter(entry=>entry.request.representation==='native-full');source.shells=[];
   ChangeSagaStaticHTMX.uninstall();const adapter=ChangeSagaStaticHTMX.createTransport(source);adapter.install();window.partialMissingAdapter=adapter;
  });
  await page.locator('#go').click();await page.locator('[data-saga-static-error] a').waitFor();
  const fallback=new URL(await page.locator('[data-saga-static-error] a').getAttribute('href'));
  assert(fallback.pathname.startsWith(c.base+'objects/'));assert.equal(fallback.searchParams.get('view'),'saga');assert.equal(fallback.hash,'#saved');assert.equal(fallback.searchParams.get('__saga_static_request'),c.base+'plans/work?view=saga#saved');
  evidence.samples.push({base:c.base,case:'visible missing variant and validated full fallback'});
 }
 const c=fixture.cases.at(-1);
 // Full navigation chooses a separate trusted launcher without changing any
 // native object bytes/placement or allowing that callback to choose a query.
 await start(c);
 const launcher=await page.evaluate(base=>{
  const calls=[];
  const requests=ChangeSagaStaticRequests.createTransport(__changeSagaStaticHTMX.requests,{mapLogicalRequest:SagaStaticDirectories.mapLogicalRequest});
  const adapter=ChangeSagaStaticHTMX.createTransport(__changeSagaStaticHTMX,{requests,fullDocumentURL:resolved=>{calls.push({kind:resolved.kind,path:resolved.mappedRequest.path,rep:resolved.mappedRequest.representation});return base+'_saga/static-navigation/reader.html';}});
  const url=adapter.documentURL(base+'plans/work?view=code#anchor');
  const errors=[];
  for(const path of ['https://outside.invalid/reader.html','/outside/reader.html',base+'../reader.html',base+'%2e%2e/reader.html',base+'reader.html?other=1']){
   try{ChangeSagaStaticHTMX.createTransport(__changeSagaStaticHTMX,{fullDocumentURL:()=>path}).documentURL(base+'plans/work');errors.push(false);}catch{errors.push(true);}
  }
  return {url,calls,errors};
 },c.base);
 const launcherURL=new URL(launcher.url);
 assert.equal(launcherURL.pathname,c.base+'_saga/static-navigation/reader.html');assert.equal(launcherURL.searchParams.get('view'),'code');assert.equal(launcherURL.hash,'#anchor');assert.equal(launcherURL.searchParams.get('__saga_static_request'),c.base+'plans/work?view=code#anchor');
 assert.deepEqual(launcher.calls,[{kind:'object',path:'/plans/work',rep:'native-full'}]);assert(launcher.errors.every(Boolean));
 evidence.samples.push({case:'separate contained full-document launcher with native handoff',launcher});
 // A static mutation attempt cannot become either a native endpoint POST or
 // an immutable-object GET. The native htmx config event is canceled first.
 await start(c);const beforeWrite=evidence.requests.length;
 await page.evaluate(base=>{const button=document.createElement('button');button.id='write';button.setAttribute('hx-post',base+'plans/work');button.setAttribute('hx-target','#page');document.body.append(button);htmx.process(button);},c.base);
 await page.locator('#write').click();await page.locator('[data-saga-static-error]').waitFor();
 assert.equal(evidence.requests.slice(beforeWrite).filter(request=>request.hx).length,0);
 assert.equal(await page.locator('#go').count(),1);
 evidence.samples.push({case:'non-GET refused before native XHR'});
 // Raw dot segments reach the one accepted resolver; the htmx adapter must
 // not normalize them into an existing prepared endpoint before validation.
 await start(c);let before=evidence.requests.length;
 await page.evaluate(base=>{const button=document.createElement('button');button.id='raw-path';button.setAttribute('hx-get',base+'plans/./work');button.setAttribute('hx-target','#page');document.body.append(button);htmx.process(button);},c.base);
 await page.locator('#raw-path').click();await page.locator('[data-saga-static-error]').waitFor();assert.equal(evidence.requests.slice(before).filter(request=>request.hx).length,0);
 evidence.samples.push({case:'raw dot-segment request rejected by accepted resolver before XHR'});
 // A deliberately non-idempotent mapper catches an accidental second mapping
 // of the returned native request. Every resolver call must see the original
 // prefix-stripped path; representations may require distinct resolver calls.
 await start(c);
 await page.evaluate(()=>{
  ChangeSagaStaticHTMX.uninstall();window.mappingInputs=[];
  const mapper=request=>{mappingInputs.push(request.path);if(request.path==='/plans/work')throw new Error('directory mapper applied twice');const mapped=SagaStaticDirectories.mapLogicalRequest(request);return request.path==='/plans'?{...mapped,path:'/plans/work'}:mapped;};
  window.mappedAdapter=ChangeSagaStaticHTMX.createTransport(__changeSagaStaticHTMX,{mapLogicalRequest:mapper});mappedAdapter.install();
 });
 await page.locator('#query button').click();await settled();
 assert.equal(await page.locator('#saved').textContent(),'Captured native content — café 😺');
 assert(await page.evaluate(()=>mappingInputs.includes('/plans')&&!mappingInputs.includes('/plans/work')));
 assert.equal(new URL(page.url()).pathname,c.base+'plans');
 evidence.samples.push({case:'optional mapper receives original logical DTO exactly once per resolver call',inputs:await page.evaluate(()=>mappingInputs)});
 // Supplying an already mapped resolver and another mapper is ambiguous and
 // must stop before any object or logical request, rather than compose them.
 await start(c);before=evidence.requests.length;
 await page.evaluate(()=>{ChangeSagaStaticHTMX.uninstall();const adapter=ChangeSagaStaticHTMX.createTransport(__changeSagaStaticHTMX,{requests:ChangeSagaStaticRequests,mapLogicalRequest:SagaStaticDirectories.mapLogicalRequest});adapter.install();});
 await page.locator('#go').click();await page.locator('[data-saga-static-error]').waitFor();assert.equal(evidence.requests.slice(before).filter(request=>request.hx).length,0);
 evidence.samples.push({case:'ambiguous double-mapper composition rejected before XHR'});
 // Corruption stays out of native swaps even though the host returns 200.
 await start(c);const kept=c.config.requests.entries.find(entry=>entry.request.path==='/plans/work'&&entry.request.representation==='native-hx-kept-shell');
 await page.route(origin+kept.object_url,route=>route.fulfill({status:200,contentType:'text/html',body:'<p id="corrupt">Wrong bytes</p>'}));
 await page.locator('#go').click();await page.locator('[data-saga-static-error]').waitFor();assert.equal(await page.locator('#corrupt').count(),0);assert.equal(await page.locator('#go').count(),1);await page.unrouteAll();
 evidence.samples.push({case:'digest mismatch stops native swap'});
 // Real XHR network failure: the original native source listener and later
 // afterRequest listener both see the logical request, not an object locator.
 const logicalFailure=origin+c.base+'plans/work?view=saga#saved';
 await start(c);
 await page.evaluate(()=>document.getElementById('go').addEventListener('htmx:sendError',event=>{window.nativeSendError={path:event.detail.pathInfo.requestPath,logical:ChangeSagaStaticHTMX.logicalURL(event.detail)};}));
 await page.route(origin+kept.object_url,route=>route.abort('connectionrefused'));
 await page.locator('#go').click();await page.locator('[data-saga-static-error] a').waitFor();
 let failure=await page.evaluate(()=>({native:nativeSendError,errors:staticErrors,events}));
 assert.equal(failure.native.path,logicalFailure);assert.equal(failure.native.logical,logicalFailure);
 assert.equal(failure.errors.at(-1).logical,logicalFailure);assert.equal(new URL(failure.errors.at(-1).fallback).searchParams.get('__saga_static_request'),c.base+'plans/work?view=saga#saved');
 assert(failure.events.some(event=>event.name==='afterRequest'&&event.target==='page'&&event.path===logicalFailure));
 assert.equal(new URL(page.url()).pathname,c.base+'start.html');await page.unrouteAll();
 evidence.samples.push({case:'real sendError retains original logical failure URL and full fallback',failure});
 // A missing concrete file returns 404; beforeOnLoad cancels native response
 // processing, then afterRequest and the visible error retain logical metadata.
 await start(c);await page.route(origin+kept.object_url,route=>route.fulfill({status:404,contentType:'text/html',body:'missing concrete file'}));
 await page.locator('#go').click();await page.locator('[data-saga-static-error] a').waitFor();
 failure=await page.evaluate(()=>({errors:staticErrors,events}));assert.equal(failure.errors.at(-1).logical,logicalFailure);
 assert(failure.events.some(event=>event.name==='beforeOnLoad'&&event.target==='page'&&event.path===logicalFailure));
 assert(failure.events.some(event=>event.name==='afterRequest'&&event.target==='page'&&event.path===logicalFailure));
 assert.equal(new URL(page.url()).pathname,c.base+'start.html');await page.unrouteAll();
 evidence.samples.push({case:'real object404 retains original logical failure URL through afterRequest',failure});
 // Explicit supported responseError hook coverage: restore even if a caller
 // carries stale concrete pathInfo into that event. The static visible error
 // owns recovery; the later live direct-navigation listener is suppressed.
 await start(c);await page.locator('#go').click();await settled();
 const responseError=await page.evaluate(objectURL=>{
  let detail;const capture=event=>{detail=event.detail;};
  document.addEventListener('htmx:beforeRequest',capture);
  // Reuse a real completed requestConfig through a new htmx request.
  return new Promise(resolve=>{
   document.addEventListener('htmx:afterRequest',function done(event){if(event.detail.target?.id!=='page')return;document.removeEventListener('htmx:afterRequest',done);detail=event.detail;detail.pathInfo.requestPath=objectURL;detail.pathInfo.finalRequestPath=objectURL;detail.pathInfo.responsePath=objectURL;let later=false;const live=()=>{later=true;};document.addEventListener('htmx:responseError',live);htmx.trigger(detail.elt,'htmx:responseError',detail);document.removeEventListener('htmx:responseError',live);document.removeEventListener('htmx:beforeRequest',capture);resolve({path:detail.pathInfo.requestPath,logical:ChangeSagaStaticHTMX.logicalURL(detail),later,errors:staticErrors});});
   htmx.ajax('GET',location.href,{target:'#page',swap:'innerHTML'});
  });
 },kept.object_url);
 assert.equal(responseError.path,logicalFailure);assert.equal(responseError.logical,logicalFailure);assert.equal(responseError.later,false);assert.equal(responseError.errors.at(-1).logical,logicalFailure);
 evidence.samples.push({case:'supported responseError hook restores stale concrete pathInfo to logical URL',responseError});
 // Native abort lifecycle stays native; no fallback navigation on sendAbort.
 await start(c);let release;const blocked=new Promise(resolve=>release=resolve);let seen;const requested=new Promise(resolve=>seen=resolve);
 await page.route(origin+kept.object_url,async route=>{seen();await blocked;await route.continue().catch(()=>{});});
 await page.locator('#go').click();await requested;await page.evaluate(()=>htmx.trigger(document.getElementById('go'),'htmx:abort'));release();
 await page.waitForFunction(()=>events.some(event=>event.name==='sendAbort'));assert.equal(new URL(page.url()).pathname,c.base+'start.html');assert.equal(await page.locator('[data-saga-static-error]').count(),0);await page.unrouteAll();
 evidence.samples.push({case:'native XHR abort preserved'});
 // Separate historyCacheMiss XHR path is opened by htmx but never sent.
 await start(c);await page.locator('#go').click();await settled();
 await page.evaluate(()=>{history.pushState({htmx:true},'',location.pathname+'?view=code#history');});
 await page.goBack();
 await page.waitForURL(url=>url.pathname.includes('/objects/')&&url.searchParams.has('__saga_static_request'));
 let historyURL=new URL(page.url());assert.equal(historyURL.searchParams.get('__saga_static_request'),c.base+'plans/work?view=saga#saved');assert.equal(historyURL.searchParams.get('view'),'saga');assert.equal(historyURL.hash,'#saved');
 assert.match(await page.title(),/^Captured target · Prepared shell/);
 const nativeHistory=await page.evaluate(()=>JSON.parse(sessionStorage.nativeHistoryEvent));assert.equal(nativeHistory.prevented,true);assert.equal(nativeHistory.path,c.base+'plans/work?view=saga');
 evidence.samples.push({case:'native history miss retains logical event path and concrete full handoff',nativeHistory,url:page.url()});
 // Missing config means live mode; all hooks and global transports stay intact.
 await page.goto(origin+'/live.html');await page.waitForFunction(()=>document.getElementById('live-go')?.['htmx-internal-data']?.initHash!==undefined);
 await page.locator('#live-go').click();await page.locator('#live p').waitFor();assert.equal(await page.locator('#live').textContent(),'Live unchanged');assert(await page.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));
 const leaks=evidence.requests.filter(request=>request.hx&&request.url!=='/live-target.html'&&!new URL(request.url,origin).pathname.includes('/objects/'));
 assert.deepEqual(leaks,[],'no logical endpoint XHR escapes');assert(!evidence.requests.some(request=>request.history),'native history miss sends no XHR');
 assert.deepEqual(errors,[]);evidence.passed=true;
 console.log(JSON.stringify({passed:true,browser:evidence.browser,samples:evidence.samples.length,requests:evidence.requests.length,output}));
} catch(error){evidence.passed=false;evidence.failure=error.stack;throw error;}
finally {await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await browser?.close();await new Promise(resolve=>server.close(resolve));}
