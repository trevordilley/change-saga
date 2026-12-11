// Late Go-announced native selection at the original progressive link.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {createServer} from 'node:http';
import {readFile,writeFile} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import {join} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE),{chromium}=require('playwright');
const fixture=JSON.parse(await readFile(process.argv[2],'utf8')),output=process.argv[3];
const table=source=>new Map(Object.entries(source).map(([path,file])=>[path,{body:Buffer.from(file.body,'base64'),media:file.media_type}]));
let files=table(fixture.Initial),browser,browserServer,holdPath='',held=[];
const evidence={scope:'Real native owner fails Describe three times before bootstrap; bootstrap contains NO late selector, and later Go declarations recover original link through immutable bindings. Source-free concrete origin; no live API/MinIO/literal repository claim.',requests:[],samples:[],errors:[],failedDescribes:fixture.FailedDescribes,successfulDescribes:fixture.SuccessfulDescribes,bootstrapUnchanged:fixture.BootstrapUnchanged};
function phase(name){evidence.phase=name;writeFileSync(join(output,'phase.json'),JSON.stringify({phase:name,at:new Date().toISOString()}));}
async function bounded(promise,ms,label){let timer;try{return await Promise.race([promise,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error(label)),ms))]);}finally{clearTimeout(timer);}}
function send(response,file){if(response.destroyed)return;response.writeHead(file?200:404,{'Content-Type':file?.media||'text/plain','Cache-Control':'no-store'});response.end(file?.body||'Not ready');}
const server=createServer((request,response)=>{
 const path=new URL(request.url,'http://fixture').pathname,file=files.get(path)||files.get(path.replace(/\/$/,'')+'/index.html');
 evidence.requests.push({url:request.url,method:request.method,status:file?200:404,held:path===holdPath});
 if(path===holdPath){held.push([response,file]);return;}send(response,file);
});
const watchdog=setTimeout(()=>{evidence.passed=false;evidence.failure='Exceeded90s in '+evidence.phase;writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));void browserServer?.kill().catch(()=>{});server.closeAllConnections?.();server.close();setTimeout(()=>process.exit(1),1000);},90000);
try{
 assert.equal(fixture.FailedDescribes,3);assert.equal(fixture.SuccessfulDescribes,3);assert(fixture.BootstrapUnchanged);
 phase('concrete-origin');await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));const origin='http://127.0.0.1:'+server.address().port;
 phase('browser-launch');browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 phase('browser-connect');browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});
 phase('browser-page');const page=await bounded(browser.newPage(),15000,'Browser page creation timed out');page.setDefaultTimeout(10000);evidence.browser=browser.version();
 page.on('pageerror',error=>evidence.errors.push(error.stack));await page.addInitScript(()=>{window.originalFetch=fetch;window.originalXHR=XMLHttpRequest;});
 phase('initial-ready-page');await page.goto(origin+fixture.InitialURL);await page.waitForFunction(()=>!!document.querySelector('[data-saga-static-notice]')||!!document.querySelector('[data-saga-static-error]'));
 assert.equal(await page.locator('[data-saga-static-error]').count(),0);
 assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.hosted.adapter),'shared-hosted-v3');
 assert(await page.evaluate(()=>__changeSagaStaticRequests.hosted.routes.length===0));
 const immutableConfig=await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests));
 phase('independent-pending-resource');
 const pendingResource=await page.evaluate(async()=>{const value='/f/not-yet-owned/pending.svg?saga_scheme=dark#diagram-reveal',source=ChangeSagaStaticNavigation.resourceSourceURL(value),count=ChangeSagaStaticNavigation.requests.preparedEntries().length;try{await ChangeSagaStaticNavigation.prepareResourceURL(value);return {unexpected:true};}catch(error){return {source,name:error.name,unchanged:count===ChangeSagaStaticNavigation.requests.preparedEntries().length};}});
 assert.equal(pendingResource.name,'SharedHostedNotReady');assert.equal(pendingResource.source,origin+fixture.Base+'f/not-yet-owned/pending.svg?saga_scheme=dark#diagram-reveal');assert(pendingResource.unchanged);
 assert(await page.evaluate(async()=>{const value='/_diagram/fonts/go-regular.ttf',url=await ChangeSagaStaticNavigation.prepareResourceURL(value);return new URL(url).origin===location.origin;}));
 evidence.samples.push({case:'pending resource retains logical theme/reveal source, installs no fabricated entry; owned ready resource verifies through existing transport'});
 phase('implicit-native-htmx-lazy');
 await page.waitForFunction(()=>!!globalThis.htmx&&!!document.querySelector('body')?.['htmx-internal-data']);
 await page.evaluate(request=>{const query=new URLSearchParams();for(const [name,values]of Object.entries(request.query||{}))for(const value of values)query.append(name,value);const target=document.createElement('div');target.id='native-lazy-probe';target.textContent='Waiting for native lazy HTML';const button=document.createElement('button');button.id='native-lazy-probe-load';button.textContent='Load native lazy probe';button.setAttribute('hx-get',request.path+(query.size?'?'+query:''));button.setAttribute('hx-target','#native-lazy-probe');document.body.append(target,button);globalThis.nativeLazySwaps=0;document.addEventListener('htmx:afterSwap',event=>{if(event.detail.target?.id==='native-lazy-probe')nativeLazySwaps++;});htmx.process(button);},fixture.Lazy.request);
 await page.locator('#native-lazy-probe-load').click();await page.waitForFunction(()=>nativeLazySwaps===1);
 assert(await page.evaluate(body=>{const native=document.createElement('template');native.innerHTML=body;return document.querySelector('#native-lazy-probe').innerHTML===native.innerHTML;},fixture.Lazy.body));
 assert.equal(await page.locator('#native-lazy-probe [data-saga-static-error]').count(),0);
 await page.evaluate(()=>{document.querySelector('#native-lazy-probe').remove();document.querySelector('#native-lazy-probe-load').remove();});
 evidence.samples.push({case:'native htmx lazy HTML chooses admitted representation before any completed catalog entry, then performs native swap'});
 phase('implicit-native-lazy-fetch');
 const lazy=await page.evaluate(async request=>{const query=new URLSearchParams();for(const [name,values]of Object.entries(request.query||{}))for(const value of values)query.append(name,value);const response=await ChangeSagaStaticNavigation.fetch(request.path+(query.size?'?'+query:''),{headers:{Accept:'text/html'}});return {body:await response.text(),status:response.status,media:response.headers.get('Content-Type')};},fixture.Lazy.request);
 assert.equal(lazy.body,fixture.Lazy.body);assert.equal(lazy.status,fixture.Lazy.status);assert.equal(lazy.media,fixture.Lazy.media);
 assert.equal(await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests)),immutableConfig);
 evidence.samples.push({case:'actual native caller without representation resolves ready lazy HTML from empty immutable catalog',request:fixture.Lazy.request,status:lazy.status});
 await page.waitForFunction(()=>!!globalThis.htmx&&!!document.querySelector('body')?.['htmx-internal-data']);
 const original=await page.locator(`a[href="${origin+fixture.Base}plans/work"]`).first().getAttribute('href');
 phase('missing-selection-declaration');const first=evidence.requests.length;
 await page.locator('#page').evaluate(host=>{host.style.background='#111';host.style.color='#1f2328';const tail=document.createElement('div');tail.dataset.longPendingPage='';tail.style.height='2200px';tail.textContent='Native page content below the navigation';host.append(tail);});
 await page.locator(`a[href="${original}"]`).first().click();await page.getByRole('button',{name:'Retry this captured request'}).waitFor();
 await page.waitForFunction(()=>{const box=document.querySelector('[data-saga-static-error]');if(!box)return false;const r=box.getBoundingClientRect();return document.activeElement===box&&r.top>=0&&r.bottom<=innerHeight;});
 const pendingVisibility=await page.locator('[data-saga-static-error]').last().evaluate(box=>({focused:document.activeElement===box,top:box.getBoundingClientRect().top,bottom:box.getBoundingClientRect().bottom,height:innerHeight}));
 assert(pendingVisibility.focused&&pendingVisibility.top>=0&&pendingVisibility.bottom<=pendingVisibility.height,JSON.stringify(pendingVisibility));evidence.pendingVisibility=pendingVisibility;
 const alertContrast=await page.locator('[data-saga-static-error]').last().evaluate(box=>{
  const background=getComputedStyle(box).backgroundColor,foreground=getComputedStyle(box.querySelector('p')).color;
  const luminance=value=>value.match(/\d+/g).slice(0,3).map(Number).map(v=>{v/=255;return v<=.04045?v/12.92:((v+.055)/1.055)**2.4;}).reduce((sum,v,i)=>sum+v*[.2126,.7152,.0722][i],0);
  const a=luminance(background),b=luminance(foreground);return {background,foreground,ratio:(Math.max(a,b)+.05)/(Math.min(a,b)+.05)};
 });
 assert.match(alertContrast.background,/^rgb\(/,'pending alert needs an opaque surface on the native black slide canvas');assert(alertContrast.ratio>=7,JSON.stringify(alertContrast));evidence.alertContrast=alertContrast;
 assert.match(await page.locator('[data-saga-static-error]').last().innerText(),/not ready/);
 assert(evidence.requests.slice(first).some(r=>r.url===fixture.HeldSelection&&r.status===404));
 assert(!evidence.requests.slice(first).some(r=>r.url===fixture.HeldBinding||r.url===fixture.HeldReceipt),'unannounced request cannot fetch binding/readiness');
 assert.equal(new URL(page.url()).pathname,fixture.Base+'plans');
 evidence.samples.push({case:'no late selector in bootstrap; original link honestly awaits Go selection declaration',original});
 phase('missing-input-binding');files=table(fixture.Selected);const selectedStart=evidence.requests.length;await page.getByRole('button',{name:'Retry this captured request'}).click();await page.getByRole('button',{name:'Retry this captured request'}).waitFor();
 assert(evidence.requests.slice(selectedStart).some(r=>r.url===fixture.HeldSelection&&r.status===200));
 assert(evidence.requests.slice(selectedStart).some(r=>r.url===fixture.HeldBinding&&r.status===404));
 assert(!evidence.requests.slice(selectedStart).some(r=>r.url===fixture.HeldReceipt),'unbound input cannot fetch readiness');
 evidence.samples.push({case:'later normal native selection announced while Describe/input remains absent'});
 phase('bound-not-ready');files=table(fixture.Bound);await page.getByRole('button',{name:'Retry this captured request'}).click();await page.getByRole('button',{name:'Retry this captured request'}).waitFor();
 assert(evidence.requests.some(r=>r.url===fixture.HeldBinding&&r.status===200));assert(evidence.requests.some(r=>r.url===fixture.HeldReceipt&&r.status===404));
 assert.equal(await page.locator('[data-saga-static-error]').count(),1,'repeated pending attempts must replace their owned error');
 assert.equal(await page.getByRole('button',{name:'Retry this captured request'}).count(),1);
 assert.equal(new URL(page.url()).pathname,fixture.Base+'plans');
 evidence.samples.push({case:'exact input binding exists while native body remains unadvertised'});
 phase('independent-full-page');files=table(fixture.Final);const pendingHX=files.get(fixture.HeldReceipt);files.delete(fixture.HeldReceipt);
 const fullOnlyPage=await browser.newPage();fullOnlyPage.on('pageerror',error=>evidence.errors.push(error.stack));
 await fullOnlyPage.goto(origin+fixture.InitialURL);await fullOnlyPage.locator('#page').waitFor();
 await fullOnlyPage.locator(`a[href="${original}"]`).first().click();await fullOnlyPage.waitForURL(u=>u.pathname===fixture.Base+'plans/work');
 assert.match(await fullOnlyPage.locator('#page').innerText(),/Read the whole Plan/);
 assert.equal(await fullOnlyPage.locator('[data-saga-static-error]').count(),0);await fullOnlyPage.close();
 evidence.samples.push({case:'validated native Full page opens while HX replacement receipt remains absent; no fabricated partial response'});
 const heldBinding=files.get(fixture.HeldBinding),foreign=JSON.parse(heldBinding.body);foreign.expected_input='input:v1:sha256:'+'b'.repeat(64);files.set(fixture.HeldBinding,{...heldBinding,body:Buffer.from(JSON.stringify(foreign))});
 const invalidPage=await browser.newPage();await invalidPage.goto(origin+fixture.InitialURL);await invalidPage.locator('#page').waitFor();await invalidPage.locator(`a[href="${original}"]`).first().click();await invalidPage.locator('[data-saga-static-error]').waitFor();
 assert.equal(new URL(invalidPage.url()).pathname,fixture.Base+'plans');assert.match(await invalidPage.locator('[data-saga-static-error]').innerText(),/binding differs|selector\/input\/renderer/);await invalidPage.close();files.set(fixture.HeldBinding,heldBinding);
 evidence.samples.push({case:'invalid partial binding remains an error despite a valid Full receipt; fallback cannot bypass admission'});
 files.set(fixture.HeldReceipt,pendingHX);
 phase('reconcile-original-link');files=table(fixture.Final);await page.getByRole('button',{name:'Retry this captured request'}).click();await page.waitForURL(url=>url.pathname===fixture.Base+'plans/work');
 assert.equal(page.url(),original);assert.match(await page.locator('#page').innerText(),/Read the whole Plan/);
 assert.equal(await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests)),immutableConfig,'reconciliation cannot mutate bootstrap/catalog');
 assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.hosted.context),fixture.Context);
 await page.reload();await page.waitForFunction(()=>!!document.querySelector('[data-saga-static-notice]'));assert.equal(page.url(),original);assert.equal(await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests)),immutableConfig);
 evidence.samples.push({case:'same original link resumes real native HX, then direct reload uses unchanged bootstrap',url:page.url()});
 // Abort an actual in-flight binding fetch, before any ready/body installation.
 for(const [stage,path]of [['selection',fixture.HeldSelection],['binding',fixture.HeldBinding]]){
  phase('cancel-'+stage);holdPath=path;const cancelStart=evidence.requests.length;
  await page.evaluate(()=>{window.bindingController=new AbortController();window.bindingTransport=ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests);window.bindingOutcome=null;void bindingTransport.preparedFetch({path:'/plans/work',representation:'native-hx-replacement-shell'},{signal:bindingController.signal}).then(()=>bindingOutcome='unexpected-success',error=>bindingOutcome=error.name);});
  await bounded((async()=>{while(!evidence.requests.slice(cancelStart).some(r=>r.held))await new Promise(resolve=>setTimeout(resolve,10));})(),3000,stage+' request not held');
  await page.evaluate(()=>bindingController.abort());await page.waitForFunction(()=>bindingOutcome!==null);assert.equal(await page.evaluate(()=>bindingOutcome),'AbortError');assert.equal(await page.evaluate(()=>bindingTransport.preparedEntries().length),0);
  holdPath='';for(const [response,file]of held)send(response,file);held=[];
  assert(await page.evaluate(async()=>{const response=await bindingTransport.preparedFetch({path:'/plans/work',representation:'native-hx-replacement-shell'});return response.status===200}));
  evidence.samples.push({case:stage+' cancellation installs no native entry; explicit retry succeeds'});
 }
 phase('foreign-binding-and-input');const full=fixture.LateRoutes.find(r=>r.key==='native-full /plans/work'),bindingFile=files.get(full.binding_url),readyFile=files.get(full.receipt_url);
 async function outcome(){return page.evaluate(async()=>{try{await ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests).preparedFetch({path:'/plans/work',representation:'native-full'});return ''}catch(e){return e.message}});}
 const fullSelection=fixture.HeldSelection.replace(/[^/]+$/,await page.evaluate(async key=>Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',new TextEncoder().encode(key))),n=>n.toString(16).padStart(2,'0')).join(''),full.key)+'.json');
 const selectionFile=files.get(fullSelection);
 for(const field of ['context','key','selector','surface','renderer','binding_url','receipt_url','request']){
  const declaration=JSON.parse(selectionFile.body),ref=declaration.route;
  if(field==='context')declaration.context='context:v1:sha256:'+'b'.repeat(64);
  else if(field==='renderer')ref.renderer.id='foreign-renderer';
  else if(field==='surface')ref.surface.target='foreign';
  else if(field==='request')ref.request.path='/plans';
  else ref[field]='foreign';
  files.set(fullSelection,{...selectionFile,body:Buffer.from(JSON.stringify(declaration))});assert.match(await outcome(),/selection declaration|native request|invalid logical/);files.set(fullSelection,selectionFile);
 }
 const invalidStart=evidence.requests.length;
 for(const request of [{path:'/api/code?unreviewed=1',representation:'native-async'},{path:'/plans',representation:'asset'},{path:'/api/runtime',representation:'json'},{path:'/plans/work/tasks-state',representation:'json'},{path:'/unknown-family',representation:'native-full'}]){
  assert.match(await page.evaluate(async request=>{try{await ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests).preparedFetch(request);return ''}catch(e){return e.message}},request),/outside closed native admission/);
 }
 assert.equal(evidence.requests.length,invalidStart,'unadmitted request caused network IO');
 evidence.samples.push({case:'foreign selection context/key/selector/surface/renderer/placement rejected; unknown family/query rejected before IO'});
 for(const field of ['context','selector','renderer','expected_input']){
  const binding=JSON.parse(bindingFile.body);if(field==='context')binding.context='context:v1:sha256:'+'b'.repeat(64);else if(field==='selector')binding.selector='foreign-selector';else if(field==='renderer')binding.renderer.id='foreign-renderer';else binding.expected_input='input:v1:sha256:'+'b'.repeat(64);
  files.set(full.binding_url,{...bindingFile,body:Buffer.from(JSON.stringify(binding))});assert.match(await outcome(),/binding differs|selector\/input\/renderer/);files.set(full.binding_url,bindingFile);
 }
 const wrongReady=JSON.parse(readyFile.body),entry=wrongReady.entries.find(e=>e.key===full.key);entry.expected_input='input:v1:sha256:'+'b'.repeat(64);entry.descriptor.input=entry.expected_input;
 files.set(full.receipt_url,{...readyFile,body:Buffer.from(JSON.stringify(wrongReady))});assert.match(await outcome(),/selector\/input\/renderer/);files.set(full.receipt_url,readyFile);
 files.set(full.receipt_url,{...readyFile,body:Buffer.concat([readyFile.body,Buffer.alloc(1024*1024,32)])});assert.match(await outcome(),/oversized ready receipt/);files.set(full.receipt_url,readyFile);
 files.set(full.receipt_url,{...readyFile,body:Buffer.from(JSON.stringify({...JSON.parse(readyFile.body),padding:'é'.repeat(600*1024)}))});assert.match(await outcome(),/oversized ready receipt/);files.set(full.receipt_url,readyFile);
 const nativeReady=JSON.parse(readyFile.body),nativeEntry=nativeReady.entries.find(e=>e.key===full.key),rawFile=files.get(nativeEntry.object_url);
 assert.equal(rawFile.media,'application/octet-stream');
 const changedBody=Buffer.from(rawFile.body);changedBody[0]^=1;
 files.set(nativeEntry.object_url,{...rawFile,body:changedBody});assert.match(await outcome(),/digest mismatch/);files.set(nativeEntry.object_url,rawFile);
 for(const field of ['status','media_type','headers']){
  const record=JSON.parse(readyFile.body),entry=record.entries.find(e=>e.key===full.key);
  if(field==='status')entry.response.status=201;else if(field==='media_type')entry.response.media_type='text/plain';else entry.response.headers=[];
  // Full native shell has headers; use an unmistakably foreign header if empty.
  if(field==='headers')entry.response.headers=[{name:'Cache-Control',value:'foreign'}];
  files.set(full.receipt_url,{...readyFile,body:Buffer.from(JSON.stringify(record))});assert.match(await outcome(),/response differs|response policy|native header/);files.set(full.receipt_url,readyFile);
 }
 evidence.samples.push({case:'native raw container is octet-stream; corrupt body and changed native status/media/headers rejected'});
 evidence.samples.push({case:'foreign binding context/selector/renderer and foreign ready input rejected'});
 assert(await page.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));assert(evidence.requests.every(r=>r.method==='GET'));assert(!evidence.requests.some(r=>r.url.includes('/api/')));assert.deepEqual(evidence.errors,[]);
 await page.screenshot({path:join(output,'reconciled-original-link.png'),fullPage:true});evidence.passed=true;console.log(JSON.stringify({passed:true,samples:evidence.samples.length,requests:evidence.requests.length,failedDescribes:fixture.FailedDescribes,successfulDescribes:fixture.SuccessfulDescribes,bootstrapUnchanged:true,output}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;throw error;}
finally{await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await bounded(browser?.close()||Promise.resolve(),5000,'Browser close timed out').catch(()=>{});await browserServer?.kill().catch(()=>{});server.closeAllConnections?.();await new Promise(resolve=>server.close(resolve));clearTimeout(watchdog);}
