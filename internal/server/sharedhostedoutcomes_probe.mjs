// Component evidence only: selected native facts and immutable pending entry.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {createServer} from 'node:http';
import {readFile,writeFile} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import {join} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE),{chromium}=require('playwright');
const fixture=JSON.parse(await readFile(process.argv[2],'utf8')),output=process.argv[3],n=fixture.Native,p=fixture.Pending;
const table=source=>new Map(Object.entries(source).map(([path,file])=>[path,{body:Buffer.from(file.body,'base64'),media:file.media_type}]));
let files=new Map([...table(n.Files),...table(p.Selected)]),browser,browserServer,holdPath='',held=[];
files.set('/native-probe.html',{body:Buffer.from('<!doctype html><body>'+n.Scripts.map(path=>`<script src="${path}"></script>`).join('')),media:'text/html; charset=utf-8'});
const evidence={scope:'Fixture component only; actual selected native History absence, document anchor data and alias decisions compared with actual newMux; source-free HTTP origin. No literal Saga, MinIO or canonical/human acceptance claim.',requests:[],samples:[],errors:[]};
function phase(name){evidence.phase=name;writeFileSync(join(output,'phase.json'),JSON.stringify({phase:name,at:new Date().toISOString()}));}
async function bounded(promise,ms,label){let timer;try{return await Promise.race([promise,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error(label)),ms))]);}finally{clearTimeout(timer);}}
function send(response,file){if(response.destroyed)return;response.writeHead(file?200:404,{'Content-Type':file?.media||'text/plain','Cache-Control':'no-store'});response.end(file?.body||'Not ready');}
const server=createServer((request,response)=>{const path=new URL(request.url,'http://fixture').pathname,file=files.get(path)||files.get(path.replace(/\/$/,'')+'/index.html');evidence.requests.push({url:request.url,method:request.method,status:file?200:404,held:path===holdPath});if(path===holdPath){held.push([response,file]);return;}send(response,file);});
const watchdog=setTimeout(()=>{evidence.passed=false;evidence.failure='Exceeded90s in '+evidence.phase;writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));void browserServer?.kill().catch(()=>{});server.closeAllConnections?.();server.close();setTimeout(()=>process.exit(1),1000);},90000);
try{
 phase('concrete-origin');await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));const origin='http://127.0.0.1:'+server.address().port;
 phase('browser-launch');browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});
 const page=await bounded(browser.newPage(),15000,'Browser page creation timed out');page.setDefaultTimeout(10000);evidence.browser=browser.version();assert.match(evidence.browser,/^159\./);
 page.on('pageerror',error=>evidence.errors.push(error.stack));await page.addInitScript(()=>{window.originalFetch=fetch;window.originalXHR=XMLHttpRequest;});
 phase('native-parity');await page.goto(origin+'/native-probe.html');await page.waitForFunction(()=>!!globalThis.ChangeSagaStaticRequests?.createTransport);
 const original=await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests));
 for(const expected of n.Expected){
  const result=await page.evaluate(async request=>{const response=await ChangeSagaStaticRequests.preparedFetch(request);return {body:await response.text(),status:response.status,media:response.headers.get('Content-Type'),headers:Object.fromEntries(response.headers)};},expected.request);
  assert.equal(result.body,expected.body);assert.equal(result.status,expected.status);assert.equal(result.media,expected.media);
  for(const [name,values]of Object.entries(expected.headers))assert.equal(result.headers[name.toLowerCase()],values.join(', '));
  evidence.samples.push({case:'exact actual newMux response',request:expected.request,status:result.status,body:result.body});
 }
 for(const redirect of n.Redirects)for(const variant of redirect.responses){
  const resolved=await page.evaluate(async request=>{const result=await ChangeSagaStaticRequests.prepareRequest(request);return {kind:result.kind,redirect:result.redirect,body:result.body,response:result.response};},{path:redirect.path,representation:variant.representation,hxBoosted:!!variant.hx_boosted});
  assert.equal(resolved.kind,'native-redirect');assert.deepEqual(resolved.redirect,variant);assert.equal(resolved.body,undefined);assert.equal(resolved.response,undefined);
 }
 assert.equal(await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests)),original);assert.equal(await page.evaluate(()=>ChangeSagaStaticRequests.preparedEntries().length),0);
 evidence.samples.push({case:'all actual native Full/HX alias variants remain metadata; no manufactured body/descriptor; bootstrap unchanged'});
 const anchorPath=n.OutcomePaths.find(path=>path.endsWith('/anchors.json')),anchorFile=files.get(anchorPath),absencePath=n.OutcomePaths.find(path=>path.endsWith('/observing-absence.json')),absenceFile=files.get(absencePath);
 const anchorRequest=n.Expected.find(item=>item.request.path==='/api/locate'&&item.status===200).request;
 async function outcome(request=anchorRequest){return page.evaluate(async request=>{try{const t=ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests);await t.preparedFetch(request);return ''}catch(error){return error.message}},request);}
 phase('malformed-and-foreign-native');
 for(const mutation of ['context','kind','digest','location','selector']){
  const record=JSON.parse(anchorFile.body);
  if(mutation==='context')record.context='context:v1:sha256:'+'b'.repeat(64);else if(mutation==='kind')record.kind='redirect';else if(mutation==='digest')record.anchors.input_digest='sha256:'+'b'.repeat(64);else if(mutation==='location')record.locations[0].target='foreign';else record.anchors.entries[0].selector='{}';
  files.set(anchorPath,{...anchorFile,body:Buffer.from(JSON.stringify(record))});assert.match(await outcome(),/native outcome|native anchor|anchor differs/);files.set(anchorPath,anchorFile);
 }
 const invalidStart=evidence.requests.length;
 for(const request of [{path:'/api/locate?unreviewed=1',representation:'json'},{path:'/api/locate',representation:'asset'},{path:'/chapters/alpha?unreviewed=1',representation:'native-full'},{path:'/plans/../api/locate',representation:'json'},{path:'/api/runtime',representation:'json'}])assert.match(await outcome(request),/outside closed native admission|noncanonical path|invalid path/);
 assert.equal(evidence.requests.length,invalidStart,'invalid request caused IO');
 for(const body of [Buffer.concat([anchorFile.body,Buffer.alloc(1024*1024,32)]),Buffer.from(JSON.stringify({...JSON.parse(anchorFile.body),padding:'é'.repeat(600*1024)}))]){
  files.set(anchorPath,{...anchorFile,body});assert.match(await outcome(),/oversized native outcome/);files.set(anchorPath,anchorFile);
 }
 const absence=JSON.parse(absenceFile.body);absence.absence.status=200;files.set(absencePath,{...absenceFile,body:Buffer.from(JSON.stringify(absence))});assert.match(await outcome({path:'/api/change',representation:'native-async'}),/observing absence/);files.set(absencePath,absenceFile);
 evidence.samples.push({case:'foreign context/type/digest/selector/location, edited absence and UTF8 >1MiB rejected; raw dot/query/representation rejected before IO'});
 phase('canceled-native-before-io');
 const beforeCancel=evidence.requests.length;assert.equal(await page.evaluate(async request=>{const c=new AbortController();c.abort();try{await ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests).preparedFetch(request,{signal:c.signal});return 'success'}catch(e){return e.name}},anchorRequest),'AbortError');assert.equal(evidence.requests.length,beforeCancel);
 phase('cancel-inflight-native');holdPath=anchorPath;const cancelStart=evidence.requests.length;
 await page.evaluate(request=>{window.nativeController=new AbortController();window.nativeTransport=ChangeSagaStaticRequests.createTransport(__changeSagaStaticRequests);window.nativeResult=null;void nativeTransport.preparedFetch(request,{signal:nativeController.signal}).then(()=>nativeResult='unexpected-success',e=>nativeResult=e.name);},anchorRequest);
 await bounded((async()=>{while(!evidence.requests.slice(cancelStart).some(r=>r.held))await new Promise(resolve=>setTimeout(resolve,10));})(),3000,'native outcome not held');
 await page.evaluate(()=>nativeController.abort());await page.waitForFunction(()=>nativeResult!==null);assert.equal(await page.evaluate(()=>nativeResult),'AbortError');assert.equal(await page.evaluate(()=>nativeTransport.preparedEntries().length),0);
 holdPath='';for(const [response,file]of held)send(response,file);held=[];
 assert.equal(await page.evaluate(async request=>(await nativeTransport.preparedFetch(request)).status,anchorRequest),200);
 evidence.samples.push({case:'pre-canceled request has no IO; in-flight native cancellation installs no entry and explicit retry succeeds'});
 phase('native-missing-no-negative-cache');files.delete(anchorPath);assert.match(await outcome(),/not ready/);files.set(anchorPath,anchorFile);assert.equal(await outcome(),'');
 phase('direct-declared-pending');assert.equal((await fetch(origin+p.Base+'plans/unannounced')).status,404);const direct=origin+p.Base+'plans/work?view=saga#original';await page.goto(direct);await page.getByRole('button',{name:'Retry this captured page'}).waitFor();
 assert.match(await page.locator('[data-saga-static-error]').last().innerText(),/not ready/);assert.equal(await page.locator('#page').count(),0);
 const pendingConfig=await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests));
 await page.reload();await page.getByRole('button',{name:'Retry this captured page'}).waitFor();assert.equal(await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests)),pendingConfig);
 const entryPath=p.Base+'plans/work/index.html',pendingEntry=files.get(entryPath),futureEntry=table(p.Final).get(entryPath);assert(pendingEntry);assert.deepEqual(pendingEntry,futureEntry);
 assert(p.BootstrapUnchanged);files=new Map([...files,...table(p.Final)]);
 phase('same-entry-release');await page.getByRole('button',{name:'Retry this captured page'}).click();await page.waitForURL(url=>url.pathname===p.Base+'plans/work');assert.equal(page.url(),direct);assert.match(await page.locator('#page').innerText(),/Read the whole Plan/);assert.equal(await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests)),pendingConfig);
 await page.reload();await page.waitForFunction(()=>!!document.querySelector('[data-saga-static-notice]'));assert.equal(page.url(),direct);
 evidence.samples.push({case:'direct declared Full pending link + reload recover after release with identical entry/bootstrap, query/hash retained',url:page.url()});
 assert(await page.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));assert(evidence.requests.every(r=>r.method==='GET'));assert(!evidence.requests.some(r=>r.url.startsWith('/api/')));assert.deepEqual(evidence.errors,[]);
 await page.screenshot({path:join(output,'pending-released.png'),fullPage:true});evidence.passed=true;console.log(JSON.stringify({passed:true,browser:evidence.browser,samples:evidence.samples.length,requests:evidence.requests.length,output}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;throw error;}
finally{await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await bounded(browser?.close()||Promise.resolve(),5000,'Browser close timed out').catch(()=>{});await browserServer?.kill().catch(()=>{});server.closeAllConnections?.();await new Promise(resolve=>server.close(resolve));clearTimeout(watchdog);}
