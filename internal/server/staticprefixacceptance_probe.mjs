import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,stat,writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {resolve,join,extname,sep} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE),{chromium}=require('playwright');
const deployments=JSON.parse(await readFile(process.argv[2],'utf8')),output=process.argv[3];
const evidence={scope:'Real ExportStatic + VerifyStaticExport outputs; original Saga/source and temporary selected roots removed before browser; GET path-only file host, no app headers/backend/rewrite rules.',requests:[],browserRequests:[],httpFailures:[],pageErrors:[],requestFailures:[],checks:[],cases:[]};
const types={'.html':'text/html','.js':'text/javascript','.css':'text/css','.json':'application/json','.svg':'image/svg+xml','.ttf':'font/ttf','.png':'image/png'};
let deployment=deployments[0],browser,browserServer,page;
const server=createServer(async(req,res)=>{
 const record={prefix:deployment.prefix,url:req.url,method:req.method};evidence.requests.push(record);
 try{
  assert.equal(req.method,'GET');
  const pathname=decodeURIComponent(new URL(req.url,'http://fixture.test').pathname);
  assert(pathname.startsWith(deployment.prefix));
  const root=resolve(deployment.root);let file=resolve(root,pathname.slice(deployment.prefix.length));
  assert(file===root||file.startsWith(root+sep));
  if((await stat(file)).isDirectory())file=join(file,'index.html');
  const body=await readFile(file);record.status=200;res.setHeader('Content-Type',types[extname(file)]||'application/octet-stream');record.headers=res.getHeaders();res.end(body);
 }catch{record.status=404;res.writeHead(404);res.end('Missing concrete publication file')}
});
async function bounded(p,ms=5000){let timer;try{return await Promise.race([p,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error('operation timeout: '+evidence.phase)),ms))]);}finally{clearTimeout(timer)}}
const watchdog=setTimeout(()=>{console.error('prefix acceptance timeout during '+evidence.phase);void browserServer?.kill().catch(()=>{});server.closeAllConnections();server.close();setTimeout(()=>process.exit(1),1000)},240000);
function phase(name){evidence.phase=deployment.prefix+' '+name;}
function check(name,data={}){evidence.checks.push({prefix:deployment.prefix,name,...data})}
async function ready(){await page.locator('[data-page-root]').waitFor();await page.waitForFunction(()=>document.body.dataset.shellReady==='true');assert.equal(await page.locator('[data-saga-static-error]').count(),0)}
async function closeDrawer(){await page.locator('.diff-drawer.open [data-close-drawer]').click()}
try{
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));const origin='http://127.0.0.1:'+server.address().port;
 phase('launch');browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});evidence.browser=browser.version();
 for(deployment of deployments){
  const context=await browser.newContext({colorScheme:'light'});context.on('request',r=>evidence.browserRequests.push({prefix:deployment.prefix,url:r.url(),method:r.method()}));context.on('page',p=>{p.setDefaultTimeout(12000);p.on('pageerror',e=>evidence.pageErrors.push({phase:evidence.phase,error:e.stack}))});
  context.on('requestfailed',r=>evidence.requestFailures.push({phase:evidence.phase,url:r.url(),failure:r.failure()}));
  context.on('response',r=>{if(r.status()>=400&&new URL(r.url()).pathname!=='/favicon.ico')evidence.httpFailures.push({phase:evidence.phase,url:r.url(),status:r.status()})});page=await context.newPage();
  const start=evidence.requests.length,base=origin+deployment.prefix;
  async function direct(path){await page.goto(base+path);await ready()}
  async function link(path){await page.locator('a[href="'+base+path+'"]').first().click();await page.waitForURL(u=>u.pathname===deployment.prefix+path.split('?')[0].split('#')[0]);await ready()}
  phase('Plan native controls');await direct('plans/reading');
  assert.match(await page.locator('[data-page-root]').innerText(),/Read the selected Plan/);
  await link('plans/reading/tasks');assert.match(await page.locator('[data-page-root]').innerText(),/Person review/);
  await link('plans/reading/tasks/inspect');assert.match(await page.locator('[data-task-essay]').innerText(),/exact evidence/);
  await page.locator('[data-target-code-href]:visible').first().click();await page.locator('.diff-drawer.open [data-task-code-view]').waitFor();assert.match(await page.locator('.diff-drawer.open').innerText(),/queue.go|Enqueue/);await closeDrawer();
  check('native Plan task board, Task essay, saved exact code inspector and held person checkpoint');
  for(const path of ['plans/reading/data-model','plans/reading/assumptions','plans/reading/walkthrough']){
   phase(path);const query='?visitor=first&visitor=second';await direct(path+query);let anchor='';
   if(!path.endsWith('data-model')){anchor=await page.locator(path.endsWith('assumptions')?'[data-page-root] [id*="-assumption-"]':'article.fragment[id]').first().getAttribute('id');assert(anchor);await direct(path+query+'#'+encodeURIComponent(anchor));assert.equal(new URL(page.url()).hash,'#'+encodeURIComponent(anchor))}
   assert.deepEqual(new URL(page.url()).searchParams.getAll('visitor'),['first','second']);
   if(path.endsWith('assumptions'))assert.match(await page.locator('[data-page-root]').innerText(),/Task completion does not pass/);
   if(path.endsWith('data-model')){await page.locator('.whiteboard-description > summary').click();assert.match(await page.locator('.whiteboard-description[open]').innerText(),/Reading does not change/)}
   if(path.endsWith('walkthrough')){await page.locator('iframe[data-slide-visual]').first().waitFor({state:'attached'});await page.locator('[data-deck-face-button="back"]:visible').first().click();await page.locator('[data-plan-drawer]:visible').first().click();await page.locator('.diff-drawer.open [data-plan-slide-tasks]').waitFor();assert.match(await page.locator('.diff-drawer.open').innerText(),/Inspect saved evidence/);await closeDrawer()}
   await page.reload();await ready();if(anchor)assert.equal(new URL(page.url()).hash,'#'+encodeURIComponent(anchor));assert.deepEqual(new URL(page.url()).searchParams.getAll('visitor'),['first','second']);
  }
  check('fresh Plan model/assumptions/walkthrough, real flip/slide Task drawer controls, repeated values/anchor and reload');

  phase('native directory filter');await direct('features?q=nomatch&q=second#directory');
  const filter=page.locator('[data-directory-filter]').first();await filter.fill('');await filter.press('Enter');await page.waitForURL(u=>!u.searchParams.get('q'));await ready();
  await filter.fill('Core');await filter.press('Enter');await page.waitForURL(u=>u.searchParams.get('q')==='Core');await ready();
  await page.reload();await ready();assert.equal(await page.locator('[data-directory-filter]').first().inputValue(),'Core');assert.match(await page.locator('[data-page-root]').innerText(),/Core/);
  check('actual directory filter listener updates URL and survives reload');

  phase('review continuation');await direct('reviews/pr-7?view=code&file=queue.go#saved');
  await page.waitForFunction(()=>!!document.querySelector('[data-review-surface="code"] [data-file-diff-loaded]'));
  const rows=await page.locator('[data-review-surface="code"] [data-file-diff-rows] .diff-row').count();assert(rows>400);
  const continuation=await page.evaluate(()=>__changeSagaStaticRequests.entries.filter(e=>e.request.path==='/reviews/pr-7/file-diff').map(e=>({url:e.object_url,cursor:e.request.query?.cursor?.[0],headers:e.response.headers})));
  assert(continuation.some(e=>e.cursor));assert(new Set(evidence.requests.slice(start).filter(r=>continuation.some(e=>e.url===new URL(r.url,origin).pathname)).map(r=>r.url)).size>1);
  check('actual native code tab follows captured response continuation headers',{rows});
  await page.locator('[data-view-tab="manifest"]').click();await page.waitForFunction(()=>document.querySelector('[data-review-surface="manifest"]')?.dataset.surfaceLoaded);assert.equal(new URL(page.url()).searchParams.get('view'),'manifest');assert.equal(new URL(page.url()).searchParams.get('file'),'queue.go');await page.locator('[data-review-coverage]').waitFor();check('native review Coverage report opens from Code Diff while retaining selected file state');
  phase('comparison coverage continuation');await direct('reviews?view=manifest');
  const coverageFile=page.locator('[data-coverage-file-href]').filter({has:page.locator('summary',{hasText:'queue.go'})}).first();await coverageFile.locator('summary').click();await page.waitForFunction(()=>[...document.querySelectorAll('[data-coverage-file-href]')].some(n=>n.dataset.coverageFileLoaded==='true'&&n.dataset.coverageFileHref.includes('queue.go')));
  const coverageWindows=await page.evaluate(()=>__changeSagaStaticRequests.entries.filter(e=>e.request.path==='/api/coverage-file'&&e.request.query?.file?.[0]==='queue.go').map(e=>({url:e.object_url,cursor:e.request.query?.cursor?.[0]})));assert(coverageWindows.some(e=>e.cursor));assert(new Set(evidence.requests.slice(start).filter(r=>coverageWindows.some(e=>e.url===new URL(r.url,origin).pathname)).map(r=>r.url)).size>=3);check('native coverage file summary follows all three captured coverage cursor windows');
  phase('saved review discussion and item code');await direct('reviews/pr-7?view=saga');
  await page.locator('.review-slide-comment > summary:visible').first().click();await page.locator('[data-review-thread]:visible').first().waitFor();assert.match(await page.locator('.review-slide-comment[open]').first().innerText(),/Saved discussion|Saved annotation/);
  assert.equal(await page.locator('form[action*="/comment"],form[action*="/decision"],form[action*="/reply"]').count(),0);
  await page.locator('.review-slide-comment[open] > summary').first().click();
  await page.locator('[data-deck-face-button="back"]:visible').first().click();await page.locator('[data-landmark-menu-toggle]:visible').first().click();await page.locator('[data-open-diffs]:visible').first().click();await page.locator('.diff-drawer.open .review-item-panel').waitFor();await page.locator('.diff-drawer.open .review-item-panel .review-line').first().waitFor();assert.equal(await page.locator('.diff-drawer.open .review-diff > table > tbody > tr.review-line').count(),400);const itemText=await page.locator('.diff-drawer.open').innerText();assert.match(itemText,/35 more lines of this diff are not shown here; the Code Diff tab shows the whole file/);assert.match(itemText,/Enqueue/);assert.match(itemText,/Outdated.*resolved/);assert.match(itemText,/A saved reply/);await closeDrawer();
  check('actual native coverage tab, saved readonly discussion and landmark linked-code drawer',{nativeItemRows:400,nativeItemOmittedRows:35});
  phase('native theme');await direct('reviews/pr-7');await page.locator('[data-deck-face-button="back"]:visible').first().click();
  const visual=page.locator('iframe[data-slide-visual]').first();await visual.waitFor({state:'visible'});
  async function color(expected,label){const frame=await (await visual.elementHandle()).contentFrame();await frame.waitForFunction(c=>getComputedStyle(document.getElementById('node')).fill===c,expected);assert.equal(await frame.evaluate(()=>self.origin),'null');check(label,{fill:expected,src:await visual.getAttribute('src')})}
  await color('rgb(18, 52, 86)','OS-following light SVG in opaque native frame');
  await page.emulateMedia({colorScheme:'dark'});await color('rgb(171, 205, 239)','OS-following dark SVG');
  await page.locator('[data-theme-toggle]').click();await color('rgb(18, 52, 86)','native explicit light');
  await page.locator('[data-theme-toggle]').click();await color('rgb(171, 205, 239)','native explicit dark');await page.emulateMedia({colorScheme:'light'});await color('rgb(171, 205, 239)','native pinned dark after OS change');
  await page.locator('[data-slide-next]:visible').first().click();await page.locator('[data-deck-face-button="back"]:visible').first().click();const htmlElement=page.locator('iframe[data-slide-visual]').nth(1);assert(new URL(await htmlElement.getAttribute('src')).pathname.endsWith('/reviews/pr-7/visual/html/index.html'));const html=page.frameLocator('iframe[data-slide-visual]').nth(1);await html.locator('h1').filter({hasText:'Native HTML slide'}).waitFor();assert.equal(await html.locator('h1').evaluate(()=>self.origin),'null');
  check('native HTML slide remains sandboxed');
  const passive=await page.evaluate(()=>{const entry=__changeSagaStaticRequests.entries.find(e=>e.request.path==='/reviews/pr-7/visual/queue'&&e.request.representation==='asset'&&!e.request.query?.saga_scheme);return __changeSagaStaticNavigation.resources.find(r=>r.native_input===entry?.expected_input&&r.active_open_path&&r.path!==r.active_open_path)});
  assert(passive);const passivePage=await context.newPage();await passivePage.goto(origin+passive.path+'?tag=one&tag=two#passive');assert.equal(await passivePage.locator('svg > image').count(),1);assert.equal(await passivePage.locator('script').count(),0);assert.equal(await passivePage.locator('iframe').count(),0);await passivePage.close();check('passive SVG direct-open is an inert image envelope with no script/frame');

  phase('native history and source');await direct('features/'+await page.evaluate(()=>__changeSagaStaticRequests.entries.find(e=>e.request.path.startsWith('/features/')&&e.request.representation==='native-full').request.path.split('/').at(-1)));
  await page.locator('[data-open-history]:visible').first().click();await page.locator('.diff-drawer.open [data-history-introduced]').waitFor();assert.match(await page.locator('.diff-drawer.open').innerText(),/History/);await closeDrawer();
  check('actual native history button reads selected committed history');
  const fragment=page.locator('[data-target="urn:change-saga:app:fragment:bounded"]');await fragment.scrollIntoViewIfNeeded();await fragment.locator('[data-open-diffs],[data-target-code-href]').first().click();await page.locator('.diff-drawer.open [data-file-diff-href] > summary').first().click();await page.waitForFunction(()=>document.querySelector('.diff-drawer.open [data-file-diff-loaded]'));assert(await page.locator('.diff-drawer.open .diff-row').count()>400);check('actual narrative linked-code drawer reads all bounded source/diff windows');await closeDrawer();

  phase('technical imports/inspector/UsedBy');await direct('technical/whiteboards/architecture?focus=pipeline#source');
  await page.waitForFunction(()=>document.querySelector('[data-whiteboard-view]')?.dataset.whiteboardReady==='true');
  assert(await page.locator('[data-instance-path]').count()>1);
  await page.locator('[data-whiteboard-focus]').selectOption('');await page.locator('[data-whiteboard-focus]').selectOption('pipeline');await page.locator('button[data-whiteboard-evidence][data-documentation-target="urn:change-saga:app:erd:application"]:visible').first().click();await page.locator('.diff-drawer.open .documentation-usages > summary').click();await page.waitForFunction(()=>document.querySelector('.diff-drawer.open .documentation-usages')?.dataset.lazyLoaded==='true');assert.match(await page.locator('.diff-drawer.open .documentation-usages').innerText(),/No declared use/);await closeDrawer();
  await direct('technical/system/pdf-pipeline');const interaction=page.locator('details[data-lazy-href]').filter({has:page.locator('summary',{hasText:'Interaction code'})}).first();await interaction.locator('summary').click();await page.waitForFunction(()=>[...document.querySelectorAll('details[data-lazy-href]')].some(n=>n.open&&n.dataset.lazyLoaded==='true'&&n.querySelector('[data-code]')));
  await direct('technical/component/job-queue');assert.equal(await page.locator('[data-technical-usage]').count(),4);const savedUsage=page.locator('[data-technical-usage] a[href*="/technical/erd-overlay/pdf-jobs?"]').first();await savedUsage.click();await ready();assert(new URL(page.url()).searchParams.get('content_digest')?.startsWith('sha256:'));assert.match(await page.locator('[data-page-root]').innerText(),/PDF jobs design/);
  check('actual imported technical source, native diagram documentation overlay, lazy Used by and interaction-code inspector');

  phase('history back forward');await direct('reviews/pr-7?view=code#return');await page.locator('#sidebar-tabs a[data-side="review"]').click();await page.waitForURL(u=>u.pathname===deployment.prefix+'reviews');await ready();
  await page.goBack();await page.waitForURL(u=>u.pathname===deployment.prefix+'reviews/pr-7');await ready();assert.equal(new URL(page.url()).search,'?view=code');assert.equal(new URL(page.url()).hash,'#return');
  await page.goForward();await page.waitForURL(u=>u.pathname===deployment.prefix+'reviews');await ready();await page.reload();await ready();check('native boosted navigation back/forward and reload preserve direct code query/anchor');

  phase('prototype package');await direct('prototypes/prefix-demo');const host=page.locator('iframe').first();await host.waitFor({state:'attached'});let child=await (await host.elementHandle()).contentFrame();await child.locator('h1').filter({hasText:'Prefix prototype'}).waitFor();
  assert.equal(await child.evaluate(()=>self.origin),'null');assert.equal(await child.evaluate(()=>window.parentDenied),true);assert.equal(await page.locator('html').getAttribute('data-child-escaped'),null);assert.equal(await child.locator('h1').evaluate(n=>getComputedStyle(n).color),'rgb(12, 34, 56)');await child.waitForFunction(()=>document.querySelector('img')?.naturalWidth===12);
  await child.locator('#next').click();await child.waitForURL('**/nested/next.html?tag=one&tag=two#saved');await child.locator('#saved').waitFor();
  const nestedURL=child.url();assert(nestedURL.startsWith(base));assert.deepEqual(new URL(nestedURL).searchParams.getAll('tag'),['one','two']);assert.equal(new URL(nestedURL).hash,'#saved');assert.equal(await child.evaluate(()=>self.origin),'null');
  await child.evaluate(()=>location.reload());await child.locator('#saved').waitFor();assert.equal(child.url(),nestedURL);
  const nestedPage=await context.newPage();await nestedPage.goto(nestedURL);await nestedPage.frameLocator('iframe').locator('#saved').waitFor();assert.equal(await nestedPage.frameLocator('iframe').locator('#saved').evaluate(()=>self.origin),'null');await nestedPage.close();
  check('multi-file prototype real nested link, repeated values/anchor, reload/fresh direct open, CSS, passive SVG and opaque child isolation',{nestedURL});
  await direct('prototypes/prefix-demo');const wrapper=await page.locator('iframe').first().getAttribute('src');const fresh=await context.newPage();await fresh.goto(wrapper);await fresh.frameLocator('iframe').locator('h1').filter({hasText:'Prefix prototype'}).waitFor();assert.equal(await fresh.frameLocator('iframe').locator('h1').evaluate(()=>self.origin),'null');await fresh.close();check('trusted active wrapper directly opened in fresh page still isolates child');
  // Read every admitted native object through the existing verified transport.
  phase('complete admitted read receipts');const receipts=await page.evaluate(async()=>{const counts={};for(const entry of __changeSagaStaticRequests.entries){const response=await ChangeSagaStaticRequests.preparedFetch(entry.request);if(response.status!==entry.response.status)throw Error('native status changed '+entry.key);for(const header of entry.response.headers||[]){if(response.headers.get(header.name)!==header.value)throw Error('native header changed '+entry.key+' '+header.name)}const bytes=await response.arrayBuffer();const digest='sha256:'+Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',bytes)),n=>n.toString(16).padStart(2,'0')).join('');if(digest!==entry.descriptor.output)throw Error('native body changed '+entry.key);counts[entry.request.representation]=(counts[entry.request.representation]||0)+1}return counts});
  check('all captured original native statuses, headers and body digests read through public accepted transport',{receipts});
  assert.equal(await page.locator('[data-saga-static-error]').count(),0);await page.screenshot({path:join(output,deployment.prefix.replaceAll('/','_')+'prototype.png'),fullPage:true});
  const requests=evidence.requests.slice(start).filter(r=>r.url!=='/favicon.ico');assert(requests.every(r=>r.method==='GET'&&r.status===200&&r.url.startsWith(deployment.prefix)&&Object.keys(r.headers).join(',')==='content-type'));assert(!requests.some(r=>/^\/(api|reviews|technical|plans)\//.test(r.url)));
  evidence.cases.push({prefix:deployment.prefix,requests:requests.length,passed:true});await context.close();
 }
 assert(evidence.browserRequests.filter(r=>r.url.startsWith('http')).every(r=>{const u=new URL(r.url);return r.method==='GET'&&u.origin===origin&&(u.pathname==='/favicon.ico'||u.pathname.startsWith(r.prefix))&&!u.pathname.startsWith(r.prefix+'api/')}));assert.deepEqual(evidence.pageErrors,[]);assert.deepEqual(evidence.httpFailures,[]);assert.deepEqual(evidence.requestFailures,[]);evidence.passed=true;console.log(JSON.stringify({browser:evidence.browser,cases:evidence.cases,checks:evidence.checks.length,passed:true}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;if(page){evidence.debug=await page.evaluate(()=>({url:location.href,text:document.body.innerText.slice(0,12000),frames:[...document.querySelectorAll('iframe')].map(f=>({src:f.src,native:f.dataset.sagaLogicalSrc,face:f.closest('[data-deck-viewer]')?.dataset.deckFace})),errors:[...document.querySelectorAll('[data-saga-static-error],[data-surface-state="error"]')].map(n=>n.textContent)})).catch(()=>null);await page.screenshot({path:join(output,'failure.png'),fullPage:true}).catch(()=>{})}throw error}
finally{await writeFile(join(output,'prefix-browser-evidence.json'),JSON.stringify(evidence,null,2));await bounded(browser?.close()).catch(()=>{});if(browserServer)await bounded(browserServer.close()).catch(()=>bounded(browserServer.kill()));server.closeAllConnections();await bounded(new Promise(resolve=>server.close(resolve)));clearTimeout(watchdog)}
