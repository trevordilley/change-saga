import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,stat,writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {resolve,join,extname,sep} from 'node:path';

const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
const {chromium}=require('playwright');
const root=resolve(process.argv[2]),output=process.argv[3],prefix='/published/';
const nativeDigests=JSON.parse(await readFile(join(output,'actual-export-native-assets.json'),'utf8'));
const evidence={scope:'Actual ExportStatic disk output after source repository removal; path-only static host.',requests:[],errors:[],checks:[]};
const types={'.html':'text/html','.js':'text/javascript','.css':'text/css','.json':'application/json','.svg':'image/svg+xml','.ttf':'font/ttf','.png':'image/png'};
const server=createServer(async(request,response)=>{
 evidence.requests.push(request.url);
 try{
  const path=decodeURIComponent(new URL(request.url,'http://fixture.test').pathname);
  assert(path.startsWith(prefix));
  let file=resolve(root,path.slice(prefix.length));
  assert(file===root||file.startsWith(root+sep));
  if((await stat(file)).isDirectory())file=join(file,'index.html');
  const body=await readFile(file);
  response.setHeader('Content-Type',types[extname(file)]||'application/octet-stream');
  response.end(body);
 }catch{response.writeHead(404);response.end('Missing concrete export file');}
});
let browser,browserServer;
async function bounded(promise,ms,label){let timer;try{return await Promise.race([promise,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error(label)),ms))]);}finally{clearTimeout(timer);}}
const watchdog=setTimeout(()=>{
 console.error('actual export browser timed out during '+(evidence.phase||'checks'));
 void browserServer?.kill().catch(()=>{});server.closeAllConnections();server.close();
 setTimeout(()=>process.exit(1),1000);
},60000);
try{
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const origin='http://127.0.0.1:'+server.address().port;
 browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});
 evidence.browser=browser.version();
 const page=await browser.newPage({colorScheme:'light'});page.setDefaultTimeout(12000);
 page.on('pageerror',error=>evidence.errors.push(error.stack));
 await page.goto(origin+prefix+'reviews/pr-7?view=code#export');
 await page.locator('[data-page-root]').waitFor();
 await page.waitForFunction(()=>!!document.querySelector('[data-review-surface="code"] [data-file-diff-loaded]'));
 assert.equal(new URL(page.url()).pathname,prefix+'reviews/pr-7');
 assert.equal(new URL(page.url()).search,'?view=code');assert.equal(new URL(page.url()).hash,'#export');
 evidence.checks.push('native direct code entry, query/hash, and lazy native diff');
 const visual=page.locator('iframe[data-slide-visual]').first();
 await visual.waitFor({state:'attached'});
 const frame=await visual.contentFrame();await frame.locator('svg').waitFor({state:'attached'});
 assert.equal(await frame.locator('svg').evaluate(()=>self.origin),'null');
 evidence.checks.push('native authored visual reads through isolated package wrapper');
 const originals=await page.evaluate(async expected=>{
  const results=[];
  for(const scheme of ['', 'light','dark']){
   const entry=__changeSagaStaticRequests.entries.find(e=>e.request.path==='/reviews/pr-7/visual/queue'&&e.request.representation==='asset'&&(e.request.query?.saga_scheme?.[0]||'')===scheme);
   if(!entry?.asset_payload)throw new Error('actual export omitted inert native asset scheme '+scheme);
   const response=await ChangeSagaStaticRequests.preparedFetch(entry.request),body=await response.arrayBuffer();
   const digest='sha256:'+Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',body)),value=>value.toString(16).padStart(2,'0')).join('');
   if(digest!==expected[scheme])throw new Error('export changed original native HTTP scheme '+scheme);
   results.push({scheme,object:entry.object_url,digest});
  }
  return results;
 },nativeDigests);
 for(const result of originals)assert(!evidence.requests.includes(result.object));
 evidence.nativeSources=originals;
 evidence.checks.push('all three original native HTTP asset renditions use verified inert payloads, no raw active HTTP object');
 await page.locator('[data-view-tab="saga"]').click();
 async function captureScheme(expected,label){
  const handle=await visual.elementHandle(),current=await handle.contentFrame();
  await current.waitForFunction(color=>getComputedStyle(document.getElementById('node')).fill===color,expected);
  const sample=await current.evaluate(()=>({origin:self.origin,fill:getComputedStyle(document.getElementById('node')).fill}));
  assert.equal(sample.origin,'null');
  const aliases=await visual.evaluate(element=>({src:element.getAttribute('src'),source:element.dataset.sagaLogicalSrc}));
  assert(aliases.src.startsWith(origin+prefix));assert.match(aliases.source,/\/reviews\/pr-7\/visual\/queue/);
  (evidence.themeSamples||=[]).push({label,...sample,...aliases});
  return aliases;
 }
 await captureScheme('rgb(18, 52, 86)','native light');
 await page.locator('[data-theme-toggle]').click();
 assert.match((await captureScheme('rgb(171, 205, 239)','native manual dark')).source,/saga_scheme=dark/);
 await page.locator('[data-theme-toggle]').click();
 await captureScheme('rgb(18, 52, 86)','native return to light');
 await page.emulateMedia({colorScheme:'dark'});
 assert.match((await captureScheme('rgb(18, 52, 86)','native pinned light after OS change')).source,/saga_scheme=light/);
 evidence.checks.push('actual native theme toggle and OS-change caller select captured non-paper scheme bodies in the opaque visual');
 await page.locator('[data-view-tab="manifest"]').click();
 await page.waitForFunction(()=>!!document.querySelector('[data-review-surface="manifest"]')?.dataset.surfaceLoaded);
 assert.equal(new URL(page.url()).searchParams.get('view'),'manifest');
 assert.equal(await page.locator('[data-saga-static-error]').count(),0);
 evidence.checks.push('actual native coverage tab via static htmx');
 await page.goto(origin+prefix+'features');
 await page.locator('[data-page-root]').waitFor();
 assert.equal(new URL(page.url()).pathname,prefix+'features');
 assert.equal(await page.locator('[data-saga-static-error]').count(),0);
 await page.screenshot({path:join(output,'actual-export-features.png'),fullPage:true});
 evidence.checks.push('native directory entry under prefix without extra on-disk prefix directory');
 assert.deepEqual(evidence.errors,[]);
 evidence.passed=true;
 console.log(JSON.stringify({browser:evidence.browser,checks:evidence.checks.length,requests:evidence.requests.length,passed:true}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;throw error;}
finally{
 evidence.phase='cleanup';
 await writeFile(join(output,'actual-export-browser-evidence.json'),JSON.stringify(evidence,null,2));
 await bounded(browser?.close(),5000,'Browser disconnect timed out').catch(()=>{});
 if(browserServer)await bounded(browserServer.close(),5000,'Owned browser close timed out').catch(()=>bounded(browserServer.kill(),5000,'Owned browser kill timed out'));
 server.closeAllConnections();await bounded(new Promise(resolve=>server.close(resolve)),5000,'Owned fixture server close timed out');
 clearTimeout(watchdog);
}
