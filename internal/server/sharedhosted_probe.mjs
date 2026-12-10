// Actual Go-produced native pages and adapters; server selects concrete files
// by path only. Release modifies the test file table, never a hosted API.
import assert from 'node:assert/strict';
import {readFile,writeFile} from 'node:fs/promises';
import {createRequire} from 'node:module';
import {createServer} from 'node:http';
import {join} from 'node:path';
import {writeFileSync} from 'node:fs';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE),{chromium}=require('playwright');
const fixture=JSON.parse(await readFile(process.argv[2],'utf8')),output=process.argv[3];
const table=source=>new Map(Object.entries(source).map(([path,file])=>[path,{body:Buffer.from(file.body,'base64'),media:file.media_type}]));
let files=new Map(),browser,browserServer;
function phase(name){evidence.phase=name;writeFileSync(join(output,'phase.json'),JSON.stringify({phase:name,at:new Date().toISOString()}));}
async function bounded(promise,ms,label){let timer;try{return await Promise.race([promise,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error(label)),ms))]);}finally{clearTimeout(timer);}}
const evidence={scope:'Native Plan/page-shell/asset/deprecation capture fixture; static concrete origin only, no full export or watcher acceptance.',requests:[],samples:[],errors:[]};
const server=createServer((request,response)=>{
 const path=new URL(request.url,'http://fixture').pathname;
 const file=files.get(path)||files.get(path.replace(/\/$/,'')+'/index.html');
 evidence.requests.push({url:request.url,status:file?200:404,hx:request.headers['hx-request'],method:request.method});
 response.writeHead(file?200:404,{'Content-Type':file?.media||'text/plain','Cache-Control':'no-store'});response.end(file?.body||'Not ready');
});
const watchdog=setTimeout(()=>{
 evidence.passed=false;evidence.failure='Browser probe exceeded 90s in '+evidence.phase;writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));
 void browserServer?.kill().catch(()=>{});server.closeAllConnections?.();server.close();setTimeout(()=>process.exit(1),1000);
},90000);
try{
 phase('concrete-server');
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const origin='http://127.0.0.1:'+server.address().port;
 phase('browser-launch');browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 phase('browser-connect');browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});
 phase('browser-page');const page=await bounded(browser.newPage(),15000,'Browser page creation timed out');page.setDefaultTimeout(10000);
 await page.addInitScript(()=>{
  window.originalFetch=fetch;window.originalXHR=XMLHttpRequest;window.hostedEvents=[];
  document.addEventListener('htmx:afterSwap',event=>{const m=globalThis.ChangeSagaStaticHTMX?.metadata(event.detail);hostedEvents.push({logical:m?.logicalURL,rep:m?.representation,path:event.detail.pathInfo?.requestPath,cache:globalThis.ChangeSagaStaticHTMX?.responseHeader(event.detail,'Cache-Control')});});
 });
 page.on('pageerror',error=>evidence.errors.push(error.stack));
 for(const c of fixture.cases){
  phase('native-prefix '+c.Base);files=table(c.Files);const start=evidence.requests.length;
  await page.goto(origin+c.Base+'plans?view=saga#initial');
  await page.waitForFunction(()=>!!document.querySelector('[data-saga-static-notice]')||!!document.querySelector('[data-saga-static-error]'));
  assert.equal(await page.locator('[data-saga-static-error]').count(),0,'ready full native page must open');
  assert.equal(new URL(page.url()).pathname,c.Base+'plans');assert.equal(new URL(page.url()).search,'?view=saga');assert.equal(new URL(page.url()).hash,'#initial');
  await page.waitForFunction(()=>!!globalThis.htmx&&!!document.querySelector('body')?.['htmx-internal-data']);
  assert(await page.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));
  assert(await page.evaluate(()=>{const d=ChangeSagaStaticNavigation.requests.delivery();return Object.isFrozen(d)&&Object.isFrozen(d.shells)&&Object.isFrozen(d.resources)&&Object.isFrozen(d.styles)}));
  assert(await page.locator('#page').innerText());
  assert(!evidence.requests.slice(start).some(r=>r.url.includes('tasks-state')),'no browser polling');
  // A held native route has no ready receipt, while the initial page and its
  // shell assets already browse. The first click never attempts a native API.
  const held=c.Config.hosted.routes.find(r=>r.key==='native-hx-replacement-shell /plans/work');
  await page.locator(`a[href="${origin+c.Base}plans/work"]`).first().click();
  await page.getByRole('button',{name:'Retry this captured request'}).waitFor();
  assert.match(await page.locator('[data-saga-static-error]').last().innerText(),/not ready/);
  assert.equal(await page.locator('[data-saga-static-error] a').count(),1,'held HX route retains captured full-page fallback');
  assert.equal(new URL(page.url()).pathname,c.Base+'plans');
  assert(evidence.requests.slice(start).some(r=>r.url===held.receipt_url&&r.status===404));
  assert(!evidence.requests.slice(start).some(r=>r.hx&&r.status===404),'held route never reaches an API or missing body');
  evidence.samples.push({base:c.Base,case:'bootstrap and initial native page before required held route',held:held.receipt_url});
  for(const [path,file]of table(c.Held))files.set(path,file);
  await page.getByRole('button',{name:'Retry this captured request'}).click();
  await page.waitForURL(url=>url.pathname===c.Base+'plans/work');
  await page.waitForFunction(()=>hostedEvents.some(e=>e.logical?.includes('/plans/work')));
  assert.match(await page.locator('#page').innerText(),/Read the whole Plan/);
  assert(await page.evaluate(()=>hostedEvents.every(e=>!e.path||!e.path.includes('/objects/'))));
  await page.evaluate(base=>{const link=document.createElement('a');link.id='hosted-alias';link.href=location.origin+base+'records/example';link.textContent='Captured native alias';document.querySelector('#page').append(link);htmx.process(link);},c.Base);
  const aliasEvents=await page.evaluate(()=>hostedEvents.length);
  await page.locator('#hosted-alias').click();await page.waitForFunction(count=>hostedEvents.length>count,aliasEvents);
  assert.equal(new URL(page.url()).pathname,c.Base+'plans/work');
  assert(!evidence.requests.slice(start).some(r=>r.url.includes('/records/example')),'native alias resolves before XHR');
  // Native read-only lazy route goes through the same htmx XHR, envelope and
  // digest checks. Only the request's immutable receipt is acquired lazily.
  await page.evaluate(base=>{
   const button=document.createElement('button');button.id='hosted-lazy';button.textContent='Load captured lazy panel';button.setAttribute('hx-get',location.origin+base+'api/deprecations?compact=1');button.setAttribute('hx-target','#hosted-lazy-output');
   const target=document.createElement('div');target.id='hosted-lazy-output';document.body.append(button,target);htmx.process(button);
  },c.Base);
  await page.locator('#hosted-lazy').click();
  await page.waitForFunction(()=>hostedEvents.some(e=>e.logical?.includes('/api/deprecations?compact=1')));
  assert(await page.evaluate(()=>hostedEvents.some(e=>e.rep==='native-async'&&e.cache==='no-store')));
  // A canceled receipt request must not install or execute anything.
  assert(await page.evaluate(async()=>{
   const transport=ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests),controller=new AbortController();controller.abort();
   try{await transport.preparedFetch({path:'/plans/work',representation:'native-full'},{signal:controller.signal});return false}catch(e){return e.name==='AbortError'}
  }));
  // A different context or altered descriptor cannot become a prepared body.
  const full=c.Config.hosted.routes.find(r=>r.key===c.FullKey),saved=files.get(full.receipt_url);
  const bad=JSON.parse(saved.body.toString());bad.context='context:v1:sha256:'+'b'.repeat(64);files.set(full.receipt_url,{...saved,body:Buffer.from(JSON.stringify(bad))});
  assert(await page.evaluate(async()=>{try{await ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests).preparedFetch({path:'/plans',representation:'native-full'});return false}catch(e){return /context/.test(e.message)}}));
  files.set(full.receipt_url,saved);
  const tampered=JSON.parse(saved.body.toString());tampered.entries[0].descriptor.renderer.id='foreign';files.set(full.receipt_url,{...saved,body:Buffer.from(JSON.stringify(tampered))});
  assert(await page.evaluate(async()=>{try{await ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests).preparedFetch({path:'/plans',representation:'native-full'});return false}catch(e){return /renderer/.test(e.message)}}));files.set(full.receipt_url,saved);
  // Direct native URL refresh uses concrete entry-v3 and the same launcher.
  await page.reload();await page.waitForFunction(()=>!!document.querySelector('[data-saga-static-notice]'));
  assert.equal(new URL(page.url()).pathname,c.Base+'plans/work');
  assert.equal(await page.locator('[data-saga-static-error]').count(),0);
  assert(await page.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));
  evidence.samples.push({base:c.Base,case:'release/retry, native HX navigation and lazy response, cancellation/context/renderer rejection, direct reopen',events:await page.evaluate(()=>hostedEvents)});
 }
 assert.deepEqual(evidence.errors,[]);
 assert(evidence.requests.every(r=>r.method==='GET'));
 assert(!evidence.requests.some(r=>/^\/(?:repo\/|org\/repo\/)?api\//.test(r.url)),'static origin never receives native API endpoints');
 evidence.passed=true;await page.screenshot({path:join(output,'hosted-native.png'),fullPage:true});
 console.log(JSON.stringify({passed:true,samples:evidence.samples.length,requests:evidence.requests.length,output}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;throw error;}
finally{await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await bounded(browser?.close()||Promise.resolve(),5000,'Browser close timed out').catch(()=>{});await browserServer?.kill().catch(()=>{});server.closeAllConnections?.();await new Promise(resolve=>server.close(resolve));clearTimeout(watchdog);}
