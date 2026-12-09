import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {join} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
const {chromium}=require('playwright');
const fixture=JSON.parse(await readFile(process.argv[2],'utf8')),output=process.argv[3];
const fileTable=source=>new Map(Object.entries(source).map(([path,file])=>[path,{body:Buffer.from(file.body,'base64'),media:file.media_type}]));
let files=fileTable(fixture.cases[0].Files);
const evidence={scope:'Real native cached full pages/assets/appJS/htmx and lazy code/coverage/review reads; concrete path-only files, no API host.',requests:[],samples:[],errors:[],consoleErrors:[]};
const server=createServer((request,response)=>{
 let path=new URL(request.url,'http://fixture.test').pathname;
 const file=files.get(path)||files.get(path.replace(/\/$/,'')+'/index.html');
 evidence.requests.push({url:request.url,method:request.method,hx:request.headers['hx-request'],shell:request.headers['x-saga-shell'],history:request.headers['hx-history-restore-request'],captured:!!file});
 if(!file){response.writeHead(404);response.end('missing concrete file');return;}
 response.setHeader('Content-Type',file.media);response.end(file.body);
});
let browser,browserServer,page;
function phase(name){evidence.phase=name;writeFileSync(join(output,'phase.json'),JSON.stringify({phase:name,at:new Date().toISOString()}));}
async function bounded(promise,ms,label){let timer;try{return await Promise.race([promise,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error(label)),ms))]);}finally{clearTimeout(timer);}}
const watchdog=setTimeout(()=>{
 evidence.passed=false;evidence.failure='Browser probe exceeded 120s in '+evidence.phase;writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));console.error(evidence.failure);
 void browserServer?.kill().catch(()=>{});server.closeAllConnections?.();server.close();setTimeout(()=>process.exit(1),1000);
},120000);
try{
 phase('fixture-server');
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const origin='http://127.0.0.1:'+server.address().port;
 phase('browser-launch');
 browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 phase('browser-connect');browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});
 phase('browser-page');evidence.browser=browser.version();page=await bounded(browser.newPage(),15000,'Browser page creation timed out');page.setDefaultTimeout(8000);
 const historySession=await page.context().newCDPSession(page);
 await historySession.send('Page.enable');
 evidence.navigationTrace=[];
 historySession.on('Page.frameRequestedNavigation',event=>evidence.navigationTrace.push(event));
 historySession.on('Page.navigatedWithinDocument',event=>evidence.navigationTrace.push(event));
 page.on('pageerror',error=>evidence.errors.push(error.stack));
 page.on('console',msg=>{if(msg.type()==='error')evidence.consoleErrors.push(msg.text());});
 await page.addInitScript(()=>{
  window.nativeFetchIdentity=fetch;window.nativeXHRIdentity=XMLHttpRequest;window.nativeEvents=[];
  document.addEventListener('saga:staticRequestError',event=>nativeEvents.push({name:'static-error',logical:event.detail.logicalURL,message:event.detail.error.message}));
  for(const name of ['beforeRequest','beforeOnLoad','beforeSwap','afterSwap','afterSettle','sendAbort','historyCacheMiss'])document.addEventListener('htmx:'+name,event=>{const m=globalThis.ChangeSagaStaticHTMX?.metadata(event.detail);nativeEvents.push({name,logical:m?.logicalURL,representation:m?.representation,path:event.detail.pathInfo?.requestPath,target:event.detail.target?.id,shell:event.detail.requestConfig?.headers['X-Saga-Shell'],prevented:event.defaultPrevented});});
 });
 for(const c of fixture.cases){
  phase('native-prefix '+c.Base);
  files=fileTable(c.Files);
  const firstRequest=evidence.requests.length;
  await page.goto(origin+c.Base+'reviews/pr-7?view=code#direct');
  await page.waitForFunction(()=>!!document.querySelector('[data-page-root]')||!!document.querySelector('[data-saga-static-error]'));
  await page.screenshot({path:join(output,c.Base.replaceAll('/','_')+'initial.png'),fullPage:true});
  evidence.samples.push({base:c.Base,url:page.url(),title:await page.title(),body:(await page.locator('body').innerText()).slice(0,1600),events:await page.evaluate(()=>nativeEvents)});
  evidence.samples.push({errors:await page.locator('[data-saga-static-error]').allTextContents()});
  const knownErrors=await page.evaluate(()=>nativeEvents.filter(e=>e.name==='static-error'));
  assert.deepEqual(knownErrors,[],'native lazy read closure must be complete');
  await page.waitForFunction(()=>document.body.dataset.pageReady==='true'||document.querySelector('[data-review-surface="code"]')?.dataset.surfaceLoaded);
  const visual=page.locator('iframe[data-slide-visual]').first();
  await visual.waitFor({state:'attached'});
  assert.match(await visual.getAttribute('src'),new RegExp(c.Base.replaceAll('/','\\/')+'_saga/static-packages/[^/]+\\.html'));
  const visualFrame=await visual.contentFrame();
  await visualFrame.locator('svg').waitFor({state:'attached'});
  assert.equal(await visualFrame.locator('iframe').count(),0,'native sandbox installs the wrapper without another nested frame');
  assert.equal(await visualFrame.locator('svg').evaluate(()=>self.origin),'null');
  const rawVisual=await page.evaluate(async()=>{
   const entry=__changeSagaStaticRequests.entries.find(entry=>entry.asset_payload&&entry.response.media_type.startsWith('image/svg+xml'));
   if(!entry)throw Error('actual selected visual needs an inert native source receipt');
   const before=document.querySelectorAll('svg').length;
   const response=await ChangeSagaStaticRequests.preparedFetch(entry.request);
   const changed=structuredClone(__changeSagaStaticRequests);
   changed.entries.find(candidate=>candidate.key===entry.key).asset_payload.bytes=btoa('<svg>tampered</svg>');
   let tampered=false;try{await ChangeSagaStaticRequests.createTransport(changed).preparedFetch(entry.request)}catch(error){tampered=/digest mismatch/.test(error.message)}
   return{source:await response.text(),url:entry.object_url,status:response.status,before,after:document.querySelectorAll('svg').length,tampered};
  });
  assert.match(rawVisual.source,/<svg/);assert.equal(rawVisual.status,200);assert.equal(rawVisual.before,rawVisual.after);
  assert.equal(rawVisual.tampered,true,'inert bytes still require the original native output digest');
  assert(!files.has(rawVisual.url),'raw active source must not be published as an executable HTTP object');
  assert(!evidence.requests.some(request=>new URL(request.url,origin).pathname===rawVisual.url),'native source fetch uses verified inert bytes');
  evidence.samples.push({base:c.Base,case:'native visual uses selected isolated package document',src:await visual.getAttribute('src')});
  assert(await page.evaluate(()=>fetch===nativeFetchIdentity&&XMLHttpRequest===nativeXHRIdentity));
  assert.equal(new URL(page.url()).pathname,c.Base+'reviews/pr-7');
  assert.equal(new URL(page.url()).search,'?view=code');assert.equal(new URL(page.url()).hash,'#direct');
  assert.equal(await page.locator('[data-saga-static-notice]').count(),1);
  assert(await page.evaluate(base=>{
    const nav=ChangeSagaStaticNavigation;
    const physical=location.origin+base;
    if(nav.logicalURL('/features')!==physical+'features'||nav.logicalURL(physical+'features')!==physical+'features')return false;
    const native=nav.requests.resolvePreparedRequest({path:'/reviews/pr-7',representation:'native-full'});
    const prefixed=nav.requests.resolvePreparedRequest({url:physical+'reviews/pr-7',representation:'native-full'});
    if(native.key!==prefixed.key||native.mappedRequest.path!=='/reviews/pr-7')return false;
    for(const value of ['#saved','https://example.test/doc','data:image/png;base64,AA==','blob:https://example.test/id'])if(nav.logicalURL(value)!==value)return false;
    const node=document.createElement('div');node.innerHTML='<a href="/features">Feature</a><div data-href="/reviews/pr-7" data-lazy-href="/api/fragment?target=missing"></div>';
    nav.mount(node);nav.mount(node);
    return node.querySelector('a').getAttribute('href')===physical+'features'&&node.querySelector('[data-href]').dataset.href===physical+'reviews/pr-7';
  },c.Base));
  assert(await page.evaluate(async()=>{try{await ChangeSagaStaticNavigation.fetch('/api/../api/layers',{headers:{Accept:'application/json'}});return false;}catch(error){return /noncanonical/.test(error.message);}}));
  await page.waitForFunction(()=>!!document.querySelector('[data-review-surface="code"] [data-file-diff-loaded]'));
  const fileDiffEntries=c.Config.entries.filter(e=>e.request.path==='/reviews/pr-7/file-diff');
  const nativeTotal=Number(fileDiffEntries.find(e=>!e.request.query?.cursor)?.response.headers.find(h=>h.name==='X-Change-Saga-Total')?.value);
  assert(nativeTotal>500);
  assert.equal(await page.locator('[data-review-surface="code"] [data-file-diff-rows] .diff-row').count(),nativeTotal);
  assert(new Set(evidence.requests.filter(r=>fileDiffEntries.some(e=>e.object_url===r.url)).map(r=>r.url)).size>4,'real caller follows native response continuation cursor');
  evidence.samples.push({base:c.Base,case:'native bounded file diff continuation via response headers',rows:nativeTotal});
  evidence.samples.push({base:c.Base,case:'native direct code query/hash bootstrap',html:await page.locator('[data-review-surface="code"]').innerHTML()});
  await page.locator('[data-view-tab="manifest"]').click();
  await page.waitForFunction(()=>!!document.querySelector('[data-review-surface="manifest"]')?.dataset.surfaceLoaded);
  assert.equal(new URL(page.url()).searchParams.get('view'),'manifest');
  assert.equal(await page.locator('[data-review-surface="manifest"] [data-surface-state="error"]').count(),0);
  evidence.samples.push({base:c.Base,case:'actual native coverage tab'});
  await page.locator('[data-view-tab="saga"]').click();
  await page.locator('[data-deck-face-button="back"]:visible').first().click();
  await page.locator('[data-landmark-menu-toggle]:visible').first().click();
  await page.locator('[data-open-diffs]:visible').first().click();
  await page.waitForFunction(()=>!!document.querySelector('.diff-drawer.open .review-item-panel'));
  assert.match(await page.locator('.diff-drawer.open').innerText(),/Enqueue|queue.go/);
  evidence.samples.push({base:c.Base,case:'actual native linked-code drawer and saved line thread'});
  await page.locator('.diff-drawer.open [data-close-drawer]').click();
  // Native boosted links exercise the real leave/arrived bookkeeping and OOB.
  await page.locator('[data-view-tab="code"]').click();
  await page.locator('#sidebar-tabs a[data-side="review"]').click();
  await page.waitForURL(url=>url.pathname===c.Base+'reviews');
  await page.waitForFunction(()=>!!document.querySelector('[data-reviews-page]')||document.body.dataset.shellReady==='true');
  assert.match(await page.title(),/Reviews/);
  assert(await page.evaluate(()=>nativeEvents.some(e=>e.target==='page'&&e.representation==='native-hx-kept-shell')));
  await page.evaluate(()=>document.querySelector('#changed-files-panel').dataset.sagaShell='stale');
  await page.locator('a[href="'+origin+c.Base+'reviews/pr-7"]').first().click();
  await page.waitForURL(url=>url.pathname===c.Base+'reviews/pr-7');
  await page.waitForFunction(()=>document.querySelector('#changed-files-panel')?.dataset.sagaShell!=='stale');
  assert(await page.evaluate(()=>nativeEvents.some(e=>e.target==='page'&&e.representation==='native-hx-replacement-shell')));
  evidence.samples.push({base:c.Base,case:'actual native kept/replacement shell,title,OOB/page lifecycle',events:await page.evaluate(()=>nativeEvents)});
  // The browser already popped the target entry when htmx reports a miss.
  // Replacing it with the launcher must preserve the forward entry and the
  // original query/hash, rather than append a duplicate history navigation.
  await page.locator('[data-view-tab="code"]').click();
  await page.waitForFunction(()=>!!document.querySelector('[data-review-surface="code"]')?.dataset.surfaceLoaded);
  await page.evaluate(()=>history.replaceState(history.state,'',location.pathname+location.search+'#history'));
  await page.locator('#sidebar-tabs a[data-side="review"]').click();
  await page.waitForURL(url=>url.pathname===c.Base+'reviews');
  await page.waitForFunction(()=>document.body.dataset.shellReady==='true');
  const beforeBack=await historySession.send('Page.getNavigationHistory');
  await page.evaluate(()=>{window.historyProbeMarker='before-back';});
  await page.goBack();
  await page.waitForFunction(()=>!('historyProbeMarker' in window)&&!!document.querySelector('[data-review-surface="code"]')?.dataset.surfaceLoaded);
  assert.equal(new URL(page.url()).pathname,c.Base+'reviews/pr-7');assert.equal(new URL(page.url()).search,'?view=code');assert.equal(new URL(page.url()).hash,'#history');
  const afterBack=await historySession.send('Page.getNavigationHistory');
  evidence.samples.push({base:c.Base,case:'history restoration frames',beforeBack,afterBack,frames:await historySession.send('Page.getFrameTree')});
  assert.equal(afterBack.entries.length,beforeBack.entries.length);assert.equal(afterBack.currentIndex,beforeBack.currentIndex-1);
  await page.evaluate(()=>{window.historyProbeMarker='before-forward';});
  await page.goForward();
  await page.waitForURL(url=>url.pathname===c.Base+'reviews');
  await page.waitForFunction(()=>!('historyProbeMarker' in window)&&document.body.dataset.shellReady==='true'&&document.title.startsWith('Reviews'));
  assert.equal(await page.locator('[data-saga-static-error]').count(),0);
  const afterForward=await historySession.send('Page.getNavigationHistory');
  assert.equal(afterForward.entries.length,beforeBack.entries.length);assert.equal(afterForward.currentIndex,beforeBack.currentIndex);
  evidence.samples.push({base:c.Base,case:'actual launcher back/forward preserves logical query/hash and forward entry',history:{beforeBack,afterBack,afterForward}});
  await page.goto(origin+c.Base+'?view=saga#root');
  await page.waitForFunction(()=>!!document.querySelector('[data-page-root]')||!!document.querySelector('[data-saga-static-error]'));
  assert.equal(await page.locator('[data-saga-static-error]').count(),0);
  assert.equal(new URL(page.url()).pathname,c.Base);assert.equal(new URL(page.url()).search,'?view=saga');assert.equal(new URL(page.url()).hash,'#root');
  evidence.samples.push({base:c.Base,case:'native root directory entry preserves query/hash'});
  assert.deepEqual(evidence.requests.slice(firstRequest).filter(r=>{
   const path=new URL(r.url,origin).pathname;
   return /\/(?:api|assets)\//.test(path)&&!path.startsWith(c.Base);
  }),[],'native resource requests remain under the selected prefix');
 }
 const c=fixture.cases.at(-1);
 const start=async(view='code')=>{await page.goto(origin+c.Base+'reviews/pr-7?view='+view);await page.waitForFunction(()=>!!document.querySelector('[data-page-root]'));await page.waitForFunction(()=>!!document.querySelector('[data-review-surface="code"]')?.dataset.surfaceLoaded);};
 const manifest=c.Config.entries.find(e=>e.request.path==='/reviews/pr-7/coverage'&&!e.request.query);
 assert(manifest);
 // Delay a real native lazy caller, then navigate away. leavePage aborts its
 // original controller; the immutable object fetch receives that same signal.
 await start();let release,seen;const blocked=new Promise(r=>release=r),requested=new Promise(r=>seen=r);
 await page.route(origin+manifest.object_url,async route=>{seen();await blocked;await route.continue().catch(()=>{});});
 const aborted=page.waitForEvent('requestfailed',{predicate:r=>r.url()===origin+manifest.object_url});
 await page.locator('[data-view-tab="manifest"]').click();await requested;
 await page.locator('#sidebar-tabs a[data-side="review"]').click();
 await page.waitForURL(url=>url.pathname===c.Base+'reviews');await aborted;release();await page.unrouteAll();
 assert.equal(await page.locator('#page [data-surface-state="error"]').count(),0);
 evidence.samples.push({case:'actual native lazy caller signal survives page leave abort'});
 // A tampered immutable response reaches the existing native surface error
 // presentation, with no endpoint retry or direct live navigation.
 await start();
 await page.route(origin+manifest.object_url,route=>route.fulfill({status:200,contentType:'text/html',body:'<p>tampered</p>'}));
 await page.locator('[data-view-tab="manifest"]').click();
 await page.locator('[data-review-surface="manifest"] .surface-placeholder.error').waitFor();
 assert.match(await page.locator('[data-review-surface="manifest"]').innerText(),/digest mismatch/);
 assert.equal(new URL(page.url()).pathname,c.Base+'reviews/pr-7');await page.unrouteAll();
 evidence.samples.push({case:'actual native lazy caller digest/error state'});
 // The trusted launcher fails before mounting a native body when raw digest
 // verification fails; raw native objects never receive bootstrap bytes.
 const full=c.Config.entries.find(e=>e.request.path==='/reviews/pr-7'&&e.request.representation==='native-full');
 await page.route(origin+full.object_url,route=>route.fulfill({status:200,contentType:'text/html',body:'<h1>tampered native body</h1>'}));
 await page.goto(origin+c.Base+'reviews/pr-7?view=code#tampered');await page.locator('[data-saga-static-error]').waitFor();
 assert.match(await page.locator('[data-saga-static-error]').innerText(),/digest mismatch/);assert.equal(await page.locator('[data-page-root]').count(),0);await page.unrouteAll();
 evidence.samples.push({case:'trusted launcher verifies native body before mount'});
 const staticLeaks=evidence.requests.filter(r=>{const path=new URL(r.url,origin).pathname;return /\/api\//.test(path)||/\/assets\//.test(path)&&!r.captured;});assert.deepEqual(staticLeaks,[],'all resources are concrete captured files; no application API host');
 assert(evidence.requests.every(r=>r.method==='GET'));
 // A separate real native app server verifies live mode and native headers.
 const liveRequests=[];page.on('request',r=>{if(r.url().startsWith(fixture.live_url))liveRequests.push({url:r.url(),headers:r.headers(),method:r.method()});});
 await page.goto(fixture.live_url+'/reviews/pr-7?view=code');
 await page.waitForFunction(()=>!!document.querySelector('[data-review-surface="code"]')?.dataset.surfaceLoaded);
 assert(await page.evaluate(()=>!globalThis.ChangeSagaStaticNavigation&&fetch===nativeFetchIdentity&&XMLHttpRequest===nativeXHRIdentity));
 assert.equal(await page.locator('[data-saga-static-notice]').count(),0);
 assert(liveRequests.some(r=>r.url.includes('/reviews/pr-7/code')&&r.headers['x-change-saga-async']==='true'&&r.headers.accept==='text/html'));
 await page.locator('[data-view-tab="saga"]').click();
 assert(await page.locator('form.review-decision-quick button:enabled').count()>0,'native live review controls remain enabled');
 evidence.samples.push({case:'real native live URL/header/control behavior unchanged',requests:liveRequests});
 assert.deepEqual(evidence.errors,[]);
 evidence.passed=true;
 console.log(JSON.stringify({passed:true,browser:evidence.browser,samples:evidence.samples.length,output}));
}catch(error){evidence.passed=false;evidence.failure=error.stack; if(page){evidence.finalBody=await page.locator('body').innerText().catch(()=>null);await page.screenshot({path:join(output,'failure.png'),fullPage:true}).catch(()=>{});}throw error;}
finally{phase('cleanup');await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await bounded(browser?.close(),5000,'Browser disconnect timed out').catch(()=>{});if(browserServer)await bounded(browserServer.close(),5000,'Owned browser close timed out').catch(()=>browserServer.kill());server.closeAllConnections?.();await new Promise(resolve=>server.close(resolve));clearTimeout(watchdog);}
