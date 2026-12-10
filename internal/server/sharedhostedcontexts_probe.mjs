// Two captured native fixture contexts, one static project/object namespace.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {createServer} from 'node:http';
import {readFile,writeFile} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import {join} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE),{chromium}=require('playwright');
const fixture=JSON.parse(await readFile(process.argv[2],'utf8')),output=process.argv[3];
const table=source=>new Map(Object.entries(source).map(([path,file])=>[path,{body:Buffer.from(file.body,'base64'),media:file.media_type}]));
let files=table(fixture.Initial),browser,browserServer;
const evidence={scope:'Two owned native capture fixture contexts; accepted conditional publisher into one concrete file-only project. No MinIO or literal selected-repository claim.',requests:[],samples:[],errors:[],contexts:[fixture.A.Context,fixture.B.Context],reusedObjects:fixture.ReusedObjects,rawObjectPuts:fixture.RawObjectPuts};
function phase(name){evidence.phase=name;writeFileSync(join(output,'phase.json'),JSON.stringify({phase:name,at:new Date().toISOString()}));}
async function bounded(promise,ms,label){let timer;try{return await Promise.race([promise,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error(label)),ms))]);}finally{clearTimeout(timer);}}
const server=createServer((request,response)=>{
 const path=new URL(request.url,'http://fixture').pathname,file=files.get(path)||files.get(path.replace(/\/$/,'')+'/index.html');
 evidence.requests.push({url:request.url,method:request.method,status:file?200:404});
 response.writeHead(file?200:404,{'Content-Type':file?.media||'text/plain','Cache-Control':'no-store'});response.end(file?.body||'Missing concrete object');
});
const watchdog=setTimeout(()=>{evidence.passed=false;evidence.failure='Exceeded90s in '+evidence.phase;writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));void browserServer?.kill().catch(()=>{});server.closeAllConnections?.();server.close();setTimeout(()=>process.exit(1),1000);},90000);
try{
 phase('concrete-origin');await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));const origin='http://127.0.0.1:'+server.address().port;
 phase('browser-launch');browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 phase('browser-connect');browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});
 phase('browser-page');const page=await bounded(browser.newPage(),15000,'Browser page creation timed out');page.setDefaultTimeout(10000);evidence.browser=browser.version();
 page.on('pageerror',error=>evidence.errors.push(error.stack));
 await page.addInitScript(()=>{window.originalFetch=fetch;window.originalXHR=XMLHttpRequest;});
 async function settled(c){
  await page.waitForFunction(()=>!!document.querySelector('[data-saga-static-notice]')||!!document.querySelector('[data-saga-static-error]'));
  assert.equal(await page.locator('[data-saga-static-error]').count(),0);
  assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.hosted.context),c.Context);
  assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.object_base_path),fixture.ObjectBase);
  assert(new URL(page.url()).pathname.startsWith(c.Base),'replaceState retained immutable view prefix');
  assert.match(await page.locator('#page').innerText(),new RegExp(c.Title));
  assert(await page.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));
 }
 const oldDirect=origin+fixture.A.Base+'plans/work?view=saga#old-context';
 phase('context-A-initial-entry');await page.goto(oldDirect);await settled(fixture.A);
 assert.equal(new URL(page.url()).pathname,fixture.A.Base+'plans/work');assert.equal(new URL(page.url()).search,'?view=saga');assert.equal(new URL(page.url()).hash,'#old-context');
 await page.waitForFunction(()=>!!globalThis.htmx&&!!document.querySelector('body')?.['htmx-internal-data']);
 await page.locator(`a[href="${origin+fixture.A.Base}plans"]`).first().click();await page.waitForURL(url=>url.pathname===fixture.A.Base+'plans');
 await page.locator(`a[href="${origin+fixture.A.Base}plans/work"]`).first().click();await page.waitForURL(url=>url.pathname===fixture.A.Base+'plans/work');await settled(fixture.A);
 evidence.samples.push({case:'A entry-v3/full adoption and native HX history retain context',url:page.url(),context:fixture.A.Context});
 phase('publish-context-B');files=table(fixture.Final);
 await page.goto(origin+fixture.B.Base+'plans/work?view=saga#new-context');await settled(fixture.B);
 const configB=await page.evaluate(()=>JSON.parse(JSON.stringify(__changeSagaStaticRequests)));
 evidence.samples.push({case:'B browses after publication in same project',url:page.url(),context:fixture.B.Context});
 const oldStart=evidence.requests.length;
 phase('old-direct-link-after-B');await page.goto(oldDirect);await settled(fixture.A);await page.reload();await settled(fixture.A);
 assert.equal(new URL(page.url()).pathname,fixture.A.Base+'plans/work');assert.equal(new URL(page.url()).search,'?view=saga');assert.equal(new URL(page.url()).hash,'#old-context');
 assert(!evidence.requests.slice(oldStart).some(r=>r.url.startsWith(fixture.B.Base)),'old reload cannot select B bootstrap/receipts');
 assert(!await page.locator('#page').innerText().then(text=>text.includes(fixture.B.Title)));
 // An outside-view raw URL is physical only after exact native binding. A
 // second mount must retain that declared object URL instead of adding Base.
 const mounts=await page.evaluate(()=>{
  const nodes=[...document.querySelectorAll('link[rel="stylesheet"]')],before=nodes.map(n=>n.href);
  ChangeSagaStaticNavigation.mount(document.documentElement);
  return{before,after:nodes.map(n=>n.href)};
 });
 assert.deepEqual(mounts.after,mounts.before);assert(mounts.before.some(url=>new URL(url).pathname.startsWith(fixture.ObjectBase)));
 evidence.samples.push({case:'old direct link/reload retain A after B; shared resource remount stays physical',url:page.url(),styles:mounts.after});
 const invoke=()=>page.evaluate(async()=>{try{await ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests).preparedFetch({path:'/plans/work',representation:'native-full'});return ''}catch(e){return e.message}});
 const receipt=files.get(fixture.A.Receipt),payload=JSON.parse(receipt.body),entry=payload.entries.find(e=>e.key==='native-full /plans/work');
 assert(entry.object_url.startsWith(fixture.ObjectBase));
 phase('shared-object-validation');const original=files.get(entry.object_url),corrupt=Buffer.from(original.body);corrupt[0]^=1;files.set(entry.object_url,{...original,body:corrupt});
 assert.match(await invoke(),/digest mismatch/);files.set(entry.object_url,original);
 const outside=JSON.parse(receipt.body);outside.entries.find(e=>e.key===entry.key).object_url=fixture.A.Base+'outside-object-root.bin';files.set(fixture.A.Receipt,{...receipt,body:Buffer.from(JSON.stringify(outside))});
 assert.match(await invoke(),/outside immutable package placement/);files.set(fixture.A.Receipt,receipt);
 const bReceipt=files.get(fixture.B.Receipt);files.set(fixture.B.Receipt,receipt);
 assert(await page.evaluate(async source=>{try{await ChangeSagaStaticRequests.createTransport(source).preparedFetch({path:'/plans/work',representation:'native-full'});return false}catch(e){return /context/.test(e.message)}},configB));files.set(fixture.B.Receipt,bReceipt);
 assert(await page.evaluate(()=>{const bad=JSON.parse(JSON.stringify(__changeSagaStaticRequests));bad.object_base_path='https://example.invalid/objects/';try{ChangeSagaStaticRequests.createTransport(bad).resolvePreparedRequest({path:'/plans/work',representation:'native-full'});return false}catch(e){return /object directory|invalid logical path/.test(e.message)}}));
 evidence.samples.push({case:'shared body SHA/prefix and cross-context receipt replay rejected'});
 assert(evidence.requests.every(r=>r.method==='GET'));
 assert(!evidence.requests.some(r=>r.url.includes('/api/')),'no native API backend requests');
 assert(!evidence.requests.some(r=>r.url.includes('outside-object-root.bin')),'invalid object prefix rejected before fetch');
 assert.deepEqual(evidence.errors,[]);await page.screenshot({path:join(output,'old-context-after-new.png'),fullPage:true});
 evidence.passed=true;console.log(JSON.stringify({passed:true,samples:evidence.samples.length,requests:evidence.requests.length,reusedObjects:fixture.ReusedObjects,rawObjectPuts:fixture.RawObjectPuts,output}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;throw error;}
finally{await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await bounded(browser?.close()||Promise.resolve(),5000,'Browser close timed out').catch(()=>{});await browserServer?.kill().catch(()=>{});server.closeAllConnections?.();await new Promise(resolve=>server.close(resolve));clearTimeout(watchdog);}
