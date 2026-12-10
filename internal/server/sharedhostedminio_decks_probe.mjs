// Actual native controls, SDK-published bytes and existing localhost nginx only.
// No response interception, global transport replacement or synthetic events.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import {join} from 'node:path';
import {createHash} from 'node:crypto';
assert.equal(process.env.CHANGE_SAGA_HOSTED_MINIO_ACCEPTANCE,'1');
const output=process.argv[2],origin='http://127.0.0.1:18080';
const fixture=JSON.parse(await readFile(join(output,'initial.json'),'utf8'));
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE),{chromium}=require('playwright');
const evidence={scope:'Detached actual native Onboarding, independently pending decks and authored package, existing MinIO/nginx only; not canonical/complete-site acceptance.',fixture,checks:[],snapshots:[],requests:[],pageErrors:[],consoleErrors:[],requestFailures:[],scripts:[]};
let browser,server,page,originalHTMLFrame;
const responses=[];
function phase(name){evidence.phase=name;writeFileSync(join(output,'phase.json'),JSON.stringify({phase:name,at:new Date().toISOString()}));}
async function bounded(p,ms,label){let timer;try{return await Promise.race([p,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error(label)),ms))]);}finally{clearTimeout(timer);}}
async function waitFile(name){return bounded((async()=>{for(;;){try{return JSON.parse(await readFile(join(output,name),'utf8'));}catch(e){if(e.code!=='ENOENT')throw e;}await new Promise(r=>setTimeout(r,100));}})(),30000,'Missing actual publication milestone '+name);}
async function snapshot(name){if(!page)return;const state=await page.evaluate(()=>({url:location.href,title:document.title,shellReady:document.body.dataset.shellReady||'',view:document.querySelector('[data-view].active')?.dataset.view,context:globalThis.__changeSagaStaticRequests?.hosted?.context,errors:[...document.querySelectorAll('[data-saga-static-error]')].map(n=>n.textContent),retries:[...document.querySelectorAll('button')].filter(n=>n.textContent==='Retry this captured request').length,hosts:[...document.querySelectorAll('[data-deck-host]')].map(n=>({id:n.id,get:n.getAttribute('hx-get'),target:n.getAttribute('hx-target'),preserve:n.hasAttribute('hx-preserve'),trigger:n.getAttribute('hx-trigger'),viewers:n.querySelectorAll('[data-deck-viewer]').length})),slides:[...document.querySelectorAll('[data-deck-slide]')].map(n=>({target:n.dataset.slideTarget,hidden:n.hidden,active:n.classList.contains('active'),fragment:n.querySelector('.fragment')?.id,frames:[...n.querySelectorAll('iframe')].map(f=>({src:f.getAttribute('src'),logical:f.dataset.sagaLogicalSrc,pending:f.dataset.frameSrc,sandbox:f.getAttribute('sandbox'),hash:f.dataset.frameHash}))})),events:globalThis.nativeDeckEvents||[],unchangedGlobals:fetch===originalFetch&&XMLHttpRequest===originalXHR}));evidence.snapshots.push({name,...state});await writeFile(join(output,name+'-dom.html'),await page.content());return state;}
async function check(name,fn){phase(name);try{await bounded(fn(),30000,'Phase exceeded 30s: '+name);evidence.checks.push({name,passed:true});}catch(error){evidence.checks.push({name,passed:false,error:error.stack});console.error(name+': '+error.message);}await snapshot(name);}
const watchdog=setTimeout(()=>{evidence.passed=false;evidence.failure='180s owned browser watchdog in '+evidence.phase;writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));writeFileSync(join(output,'browser-failed.json'),JSON.stringify({phase:evidence.phase,failure:evidence.failure}));void server?.kill().catch(()=>{});setTimeout(()=>process.exit(1),1000);},180000);
for(const signal of ['SIGINT','SIGTERM'])process.once(signal,()=>{evidence.passed=false;evidence.failure='Owned browser cancelled in '+evidence.phase;writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));void bounded(browser?.close()||Promise.resolve(),5000,'cancel close').catch(()=>{}).then(()=>server?.kill()).catch(()=>{}).finally(()=>process.exit(1));});
try{
 server=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 browser=await chromium.connect(server.wsEndpoint(),{timeout:15000});evidence.browser=browser.version();
 const context=await browser.newContext({colorScheme:'light'});
 await context.addInitScript(()=>{window.originalFetch=fetch;window.originalXHR=XMLHttpRequest;window.nativeDeckEvents=[];for(const type of ['htmx:configRequest','htmx:beforeRequest','htmx:afterSwap','htmx:load','htmx:afterSettle','saga:staticRequestError','deck-slide-activated'])document.addEventListener(type,event=>nativeDeckEvents.push({type,target:{id:event.target?.id,tag:event.target?.tagName,deckHost:!!event.target?.matches?.('[data-deck-host]')},elt:{id:event.detail?.elt?.id,tag:event.detail?.elt?.tagName,deckHost:!!event.detail?.elt?.matches?.('[data-deck-host]')},prevented:event.defaultPrevented,path:event.detail?.path,error:event.detail?.error?.message,logicalURL:event.detail?.logicalURL,errorTarget:{id:event.detail?.target?.id,tag:event.detail?.target?.tagName,deckHost:!!event.detail?.target?.matches?.('[data-deck-host]')},at:performance.now()}));});
 context.on('request',r=>evidence.requests.push({url:r.url(),method:r.method(),type:r.resourceType()}));
 context.on('response',r=>responses.push((async()=>{const record=evidence.requests.findLast(q=>q.url===r.url()&&q.status===undefined);if(record){record.status=r.status();record.media=r.headers()['content-type'];}if(r.request().resourceType()==='script'){try{const body=await r.body();evidence.scripts.push({url:r.url(),bytes:body.length,sha256:createHash('sha256').update(body).digest('hex')});}catch(error){evidence.scripts.push({url:r.url(),error:error.message});}}})()));
 page=await context.newPage();page.setDefaultTimeout(8000);
 page.on('pageerror',e=>evidence.pageErrors.push(e.stack));page.on('console',m=>{if(m.type()==='error')evidence.consoleErrors.push({text:m.text(),location:m.location()});});page.on('requestfailed',r=>evidence.requestFailures.push({url:r.url(),failure:r.failure()}));
 const retry=()=>page.getByRole('button',{name:'Retry this captured request',exact:true}).last();
 const thumbnail=target=>page.locator(`[data-slide-thumbnail][data-slide-target="${target}"]`).first();
 async function authoredHTML(){for(const frame of page.frames()){try{if(await frame.evaluate(()=>!!window.deckHTMLLoaded))return frame;}catch{}}return null;}
 async function awaitHTML(){return bounded((async()=>{for(;;){const f=await authoredHTML();if(f)return f;await new Promise(r=>setTimeout(r,100));}})(),20000,'Same actual HTML slide did not recover after its package became ready');}
 await check('native-home-bootstrap',async()=>{
  const response=await page.goto(origin+fixture.Base+'?view=saga');assert.equal(response.status(),200);
  await page.waitForFunction(()=>document.body.dataset.shellReady==='true'&&!!globalThis.htmx);
  assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.hosted.context),fixture.Context);
 });
 await check('mounted-native-deck-host-contract',async()=>{
  assert.equal(await page.locator('[data-deck-host]').count(),1);
  const host=page.locator('[data-deck-host]');assert.equal(await host.getAttribute('hx-get'),origin+fixture.Base+'decks');assert.equal(await host.getAttribute('hx-target'),'this');assert.equal(await host.getAttribute('hx-trigger'),'saga:open-decks once');assert(await host.getAttribute('hx-preserve')!==null);
 });
 await check('actual-native-onboarding-trigger-pending',async()=>{
  const onboarding=page.getByRole('link',{name:'Onboarding',exact:true}).first();evidence.originalOnboardingHref=await onboarding.getAttribute('href');await onboarding.click();evidence.originalSlidesURL=page.url();
  await retry().waitFor();assert.equal(await page.locator('[data-deck-host] [data-saga-static-error]').count(),1);assert.match(await page.locator('[data-deck-host]').innerText(),/not ready|not completed/i);
  assert.equal(new URL(page.url()).searchParams.get('view'),'slides');assert.equal(await page.locator('[data-deck-viewer]').count(),0);
 });
 await check('repeated-pending-error-does-not-stack',async()=>{await retry().click();await retry().waitFor();assert.equal(await page.locator('[data-deck-host] [data-saga-static-error]').count(),1,'one owned continuation must replace its prior pending error');assert.equal(await page.getByRole('button',{name:'Retry this captured request',exact:true}).count(),1);});
 await check('pending-slides-reload-settles-native-shell',async()=>{
  assert(evidence.originalSlidesURL,'native Onboarding navigation did not produce a URL');const response=await page.reload();assert.equal(response.status(),200);await retry().waitFor();
  assert.equal(page.url(),evidence.originalSlidesURL);assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.hosted.context),fixture.Context);
  await page.waitForFunction(()=>document.body.dataset.shellReady==='true',null,{timeout:25000});
 });
 phase('release-real-native-deck');await writeFile(join(output,'release-decks'),'actual pending native clicks and reload observed');await waitFile('decks-ready.json');
 await check('same-native-decks-continuation-swaps-once',async()=>{
  await retry().click();await page.locator('[data-deck-host] [data-deck-viewer]').waitFor({state:'attached'});
  assert.equal(await page.locator('[data-deck-host] [data-deck-viewer]').count(),1);assert.equal(await page.locator('[data-deck-slide]').count(),2);
  assert.equal(await page.evaluate(()=>nativeDeckEvents.filter(e=>e.type==='htmx:afterSwap'&&e.target.deckHost).length),1,'actual native /decks must swap exactly once');
  assert.equal(page.url(),evidence.originalSlidesURL);assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.hosted.context),fixture.Context);
  await page.waitForFunction(()=>document.body.dataset.shellReady==='true',null,{timeout:10000});
 });
 await check('independent-pending-authored-frame-retains-retry',async()=>{
  const disclosure=page.getByRole('button',{name:'Toggle Onboarding',exact:true}).first();if(await disclosure.getAttribute('aria-expanded')==='false')await disclosure.click();await thumbnail(fixture.HTMLTarget).click();
  const slide=page.locator(`[data-deck-slide][data-slide-target="${fixture.HTMLTarget}"]`);await slide.getByRole('button',{name:'Retry this slide',exact:true}).waitFor();assert.equal(await slide.locator('[data-prepared-frame-error]').count(),1);assert.equal(await slide.getByRole('button',{name:'Retry this slide',exact:true}).count(),1);originalHTMLFrame=await slide.locator('iframe').elementHandle();
  const state=await snapshot('first-asset-still-pending');evidence.originalFrame=state.slides.find(s=>s.target===fixture.HTMLTarget)?.frames[0];evidence.htmlSlideURL=page.url();evidence.htmlSlideHash=state.slides.find(s=>s.target===fixture.HTMLTarget)?.fragment;assert(evidence.originalFrame,'actual first HTML iframe absent');
  assert(state.slides.find(s=>s.target===fixture.HTMLTarget)?.active,'native deck callback must activate its real first slide');assert.equal(await authoredHTML(),null,'unadvertised first authored package cannot appear loaded');
  const pending=evidence.originalFrame.pending;assert(pending?.includes(fixture.HTMLPath),'native original authored data-frame-src must be retained until success');assert.equal(evidence.originalFrame.logical,pending,'pending logical resource must retain the exact same original source');assert.match(await slide.locator('[data-prepared-frame-error]').innerText(),/This slide is not ready yet/);
  assert(!evidence.originalFrame.src||evidence.originalFrame.src==='about:blank','no unready raw authored route may be assigned');
 });
 phase('release-real-authored-package');await writeFile(join(output,'release-asset'),'independent actual first frame pending observed');await waitFile('asset-ready.json');
 await check('same-slide-recovers-isolated-real-HTML-and-font',async()=>{
  // Ordinary native controls retry the original slide. No data attribute,
  // transport cache or event is altered by this probe.
  const slide=page.locator(`[data-deck-slide][data-slide-target="${fixture.HTMLTarget}"]`);await slide.getByRole('button',{name:'Retry this slide',exact:true}).click();const frame=await awaitHTML();assert(originalHTMLFrame,'actual pending iframe handle missing');assert(await originalHTMLFrame.evaluate((node,target)=>node.isConnected&&node===document.querySelector(`[data-deck-slide][data-slide-target="${target}"] iframe`),fixture.HTMLTarget),'recovery must use SAME actual native iframe');assert.equal(await slide.locator('iframe').getAttribute('data-frame-src'),null);assert.equal(await slide.locator('[data-prepared-frame-error]').count(),0);await thumbnail(fixture.HTMLTarget).click();await slide.locator('iframe').waitFor({state:'visible'});
  const sample=await frame.evaluate(async()=>{await document.fonts.load('16px ActualFixture');await document.fonts.ready;return{origin:self.origin,parentBlocked:window.deckParentBlocked,text:document.getElementById('premise')?.textContent,font:getComputedStyle(document.body).fontFamily,fonts:[...document.fonts].map(f=>({family:f.family,status:f.status})),ink:getComputedStyle(document.body).color,paper:getComputedStyle(document.body).backgroundColor,scheme:getComputedStyle(document.documentElement).colorScheme,url:location.href,search:location.search,hash:location.hash};});
  evidence.html=sample;assert.equal(sample.origin,'null');assert.equal(sample.parentBlocked,true);assert.equal(sample.text,'Actual authored HTML slide');assert.match(sample.font,/ActualFixture/);assert(sample.fonts.some(f=>f.family==='ActualFixture'&&f.status==='loaded'));
  assert.equal(await page.evaluate(()=>window.deckHTMLLoaded),undefined);assert.equal(await page.locator(`[data-deck-slide][data-slide-target="${fixture.HTMLTarget}"] iframe`).getAttribute('sandbox'),'allow-scripts');
  assert.equal(new URL(page.url()).search,new URL(evidence.originalSlidesURL).search);assert.equal(new URL(page.url()).hash,'#'+encodeURIComponent(evidence.htmlSlideHash));assert.equal(new URL(page.url()).pathname,fixture.Base);assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.hosted.context),fixture.Context);
  const frameLogical=await page.locator(`[data-deck-slide][data-slide-target="${fixture.HTMLTarget}"] iframe`).getAttribute('data-saga-logical-src');assert(frameLogical?.includes(fixture.HTMLPath));
 });
 await check('native-SVG-and-theme-fonts-no-backend',async()=>{
  await thumbnail(fixture.SVGTarget).click();const svgFrame=await bounded((async()=>{for(;;){for(const f of page.frames()){try{if(await f.locator('svg #label').count())return f;}catch{}}await new Promise(r=>setTimeout(r,100));}})(),18000,'Actual native SVG frame did not load');
  evidence.svg=await svgFrame.evaluate(async()=>{await document.fonts.ready;const text=document.getElementById('label'),glyph=text.querySelector('text')||text;await document.fonts.load('16px '+getComputedStyle(glyph).fontFamily);return{origin:self.origin,text:text.textContent,font:getComputedStyle(glyph).fontFamily,fonts:[...document.fonts].map(f=>({family:f.family,status:f.status})),scheme:getComputedStyle(document.documentElement).colorScheme,search:location.search,hash:location.hash};});
  assert.equal(evidence.svg.origin,'null');assert.match(evidence.svg.text,/Measured native diagram/);assert.match(evidence.svg.font,/Change Saga Diagram/);assert(evidence.svg.fonts.some(f=>f.status==='loaded'));
  const svgLogical=await page.locator(`[data-deck-slide][data-slide-target="${fixture.SVGTarget}"] iframe`).getAttribute('data-saga-logical-src');assert(svgLogical,'native SVG original logical URL retained');const originalSVG=new URL(svgLogical,origin);for(const [name,value] of originalSVG.searchParams)assert(new URLSearchParams(evidence.svg.search).getAll(name).includes(value),'native SVG query lost: '+name);assert.equal(evidence.svg.hash,originalSVG.hash);
  const theme=page.locator('[data-theme-toggle]').first();await theme.click();await thumbnail(fixture.HTMLTarget).click();const themed=await awaitHTML();await themed.waitForFunction(()=>getComputedStyle(document.documentElement).colorScheme==='dark',null,{timeout:8000});evidence.darkHTML=await themed.evaluate(()=>({scheme:getComputedStyle(document.documentElement).colorScheme,ink:getComputedStyle(document.body).color,paper:getComputedStyle(document.body).backgroundColor}));assert.equal(evidence.darkHTML.scheme,'dark');assert.notEqual(evidence.darkHTML.ink,evidence.html.ink);
  const styles=await page.locator('link[rel=stylesheet]').evaluateAll(ns=>ns.map(n=>({href:n.href,integrity:n.integrity,loaded:!!n.sheet})));evidence.styles=styles;assert(styles.some(s=>s.loaded&&s.integrity.startsWith('sha256-')));
  assert.equal(await page.locator('[data-deck-viewer]').count(),1);assert.equal(await page.locator('form[action],[hx-post],[hx-put],[hx-patch],[hx-delete]').count(),0);
 });
 await check('no-unhandled-native-errors-or-transport-replacement',async()=>{
  await Promise.all(responses);assert(await page.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));assert(evidence.requests.every(r=>r.method==='GET'));assert(evidence.requests.every(r=>r.url.startsWith(origin+'/hosted/')||r.url===origin+'/favicon.ico'));assert(!evidence.requests.some(r=>r.url.includes('tasks-state')||r.url.includes('/_diagram/fonts/')));assert.equal(await page.locator('form[action],[hx-post],[hx-put],[hx-patch],[hx-delete]').count(),0);assert.deepEqual(evidence.pageErrors,[]);
 });
 evidence.passed=evidence.checks.every(c=>c.passed);if(!evidence.passed)process.exitCode=1;
}catch(error){evidence.passed=false;evidence.failure=error.stack;console.error(error.stack);process.exitCode=1;}
finally{
 try{await snapshot('final');await bounded(page?.screenshot({path:join(output,'native-decks-final.png'),fullPage:true})||Promise.resolve(),3000,'screenshot close');}catch(error){evidence.finalCaptureError=error.message;}
 await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));if(!evidence.passed)await writeFile(join(output,'browser-failed.json'),JSON.stringify({phase:evidence.phase,failed:evidence.checks.filter(c=>!c.passed),failure:evidence.failure}));
 await bounded(browser?.close()||Promise.resolve(),5000,'owned Chrome close').catch(()=>{});await server?.kill().catch(()=>{});clearTimeout(watchdog);
 console.log(JSON.stringify({passed:evidence.passed,checks:evidence.checks.map(c=>({name:c.name,passed:c.passed})),requests:evidence.requests.length,pageErrors:evidence.pageErrors.length}));
}
