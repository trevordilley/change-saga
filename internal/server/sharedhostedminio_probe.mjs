// Real localhost nginx/MinIO only: no custom server, routing interception,
// response replacement, global fetch/XHR replacement or synthetic deployment.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import {join} from 'node:path';
const output=process.argv[2], origin='http://127.0.0.1:18080';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE),{chromium}=require('playwright');
const fixture=JSON.parse(await readFile(join(output,'initial.json'),'utf8'));
let browser,browserServer;
const evidence={scope:'Actual selected native fixture -> accepted SDK -> existing MinIO -> ordinary nginx -> Chrome. No backend/export/canonical acceptance.',requests:[],errors:[],samples:[],contexts:[fixture.Context],sourceCommits:[fixture.Commit]};
const pendingResponses=[];
function phase(value){evidence.phase=value;writeFileSync(join(output,'phase.json'),JSON.stringify({phase:value,at:new Date().toISOString()}));}
async function bounded(promise,ms,label){let timer;try{return await Promise.race([promise,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error(label)),ms))]);}finally{clearTimeout(timer);}}
async function waitFile(name){return bounded((async()=>{for(;;){try{return JSON.parse(await readFile(join(output,name),'utf8'));}catch(error){if(error.code!=='ENOENT')throw error;}await new Promise(r=>setTimeout(r,100));}})(),120000,'Missing native milestone '+name);}
const watchdog=setTimeout(()=>{evidence.passed=false;evidence.failure='Exceeded180s in '+evidence.phase;writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));writeFileSync(join(output,'release-first'),'watchdog');writeFileSync(join(output,'release-technical'),'watchdog');void browserServer?.kill().catch(()=>{});setTimeout(()=>process.exit(1),1000);},180000);
for(const signal of ['SIGINT','SIGTERM'])process.once(signal,()=>{evidence.passed=false;evidence.failure='Owned probe cancelled in '+evidence.phase;writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));void bounded(browser?.close()||Promise.resolve(),5000,'signal close timeout').catch(()=>{}).then(()=>browserServer?.kill()).catch(()=>{}).finally(()=>process.exit(1));});
try{
 phase('existing-origin-browser');
 browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});
 const context=await browser.newContext();await context.addInitScript(()=>{window.originalFetch=fetch;window.originalXHR=XMLHttpRequest;});
 context.on('request',q=>evidence.requests.push({url:q.url(),method:q.method(),resource:q.resourceType()}));
 context.on('response',response=>{pendingResponses.push((async()=>{const record=evidence.requests.findLast(r=>r.url===response.url()&&r.status===undefined);if(record){record.status=response.status();record.media=response.headers()['content-type'];}})());});
 const page=await context.newPage();page.setDefaultTimeout(12000);page.on('pageerror',e=>evidence.errors.push(e.stack));evidence.browser=browser.version();
 async function settled(p,c){await p.waitForFunction(()=>!!document.querySelector('[data-saga-static-notice]')||!!document.querySelector('[data-saga-static-error]'));assert.equal(await p.locator('[data-saga-static-error]').count(),0,await p.locator('body').innerText());assert.equal(await p.evaluate(()=>__changeSagaStaticRequests.hosted.context),c.Context);assert(await p.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));}
 async function htmxReady(){await page.waitForFunction(()=>!!globalThis.htmx&&!!document.querySelector('body')?.['htmx-internal-data']);}
 async function clickPath(path){const link=page.locator(`a[href="${origin+fixture.Base+path.replace(/^\//,'')}"]`).first();assert(await link.count(),'native link absent: '+path);await link.click();}
 phase('native-HOME-before-product');await page.goto(origin+fixture.Base);await settled(page,fixture);await htmxReady();
 const config=await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests));
 assert.match(await page.locator('#page').innerText(),/Capture/);
 evidence.samples.push({case:'actual native HOME browses while actual product owner is held',url:page.url()});
 const original=origin+fixture.Base+fixture.HeldPath.slice(1);phase('original-held-product-link');await clickPath(fixture.HeldPath);await page.getByRole('button',{name:'Retry this captured request'}).waitFor();
 assert.match(await page.locator('[data-saga-static-error]').last().innerText(),/not ready|not completed/i);assert.equal(new URL(page.url()).pathname,fixture.Base);
 evidence.samples.push({case:'original product link honestly pending at unchanged bootstrap',original});
 // Direct/reload absence is retained as a separate observation at this accepted
 // parent; no alternate entry fixture is invented. Root owns its pending fix.
 const direct=await context.newPage();const directResponse=await direct.goto(original);evidence.pendingDirectStatus=directResponse.status();await direct.reload();evidence.pendingReloadStatus=(await direct.request.get(original)).status();await direct.close();
 // Actual installed derived native CSS must carry SRI and load a packaged font.
 const styles=await page.locator('link[rel="stylesheet"]').evaluateAll(nodes=>nodes.map(n=>({href:n.href,integrity:n.integrity,sheet:!!n.sheet})));
 assert(styles.some(s=>s.href.startsWith(origin+'/hosted/')&&s.integrity.startsWith('sha256-')&&s.sheet),'derived CSS/SRI not loaded');
 const fonts=await page.evaluate(async()=>{await document.fonts.ready;const rules=[...document.styleSheets].flatMap(s=>{try{return [...s.cssRules];}catch{return [];}});const faces=rules.filter(r=>r.type===CSSRule.FONT_FACE_RULE).map(r=>({family:r.style.fontFamily,src:r.style.src}));for(const face of faces)await document.fonts.load('16px '+face.family);await document.fonts.ready;return{faces,loaded:[...document.fonts].map(f=>({family:f.family,status:f.status}))};});
 assert(fonts.faces.length>0&&fonts.loaded.some(f=>f.status==='loaded'),'actual derived native font not loaded');assert(fonts.faces.every(f=>!f.src.includes('/_diagram/fonts/')&&!f.src.includes('http')),'native/backend font URL leak');
 evidence.samples.push({case:'actual native derived CSS + SRI and packaged fonts loaded',styles,fonts});
 await page.screenshot({path:join(output,'held-native-product.png'),fullPage:true});
 await writeFile(join(output,'release-first'),'browser independently browsed real origin');phase('await-real-native-release');const ready=await waitFile('first-ready.json');
 phase('retry-original-native-product');await page.getByRole('button',{name:'Retry this captured request'}).click();await page.waitForURL(u=>u.pathname===fixture.Base+fixture.HeldPath.slice(1));await settled(page,fixture);assert.equal(page.url(),original);assert.equal(await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests)),config);
 await page.waitForFunction(()=>document.querySelector('#page')?.textContent?.includes('A captured story.'));assert(!await page.locator('#page').innerText().then(x=>x.includes('SECOND COMMITTED CONTEXT')));
 evidence.samples.push({case:'same original product link resumes actual native body and lazy narrative after release',url:page.url()});
 phase('native-HX-knownready-features');await htmxReady();await clickPath('/features');await page.waitForURL(u=>u.pathname===fixture.Base+'features');await settled(page,fixture);assert.match(await page.locator('#page').innerText(),/Core/);assert.equal(await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests)),config);
 const title=await page.title();assert(title.length>0);evidence.samples.push({case:'actual ready native HX/title/OOB callbacks with unrelated technical owner held',title,url:page.url()});
 await clickPath(fixture.HeldPath);await page.waitForURL(u=>u.pathname===fixture.Base+fixture.HeldPath.slice(1));await settled(page,fixture);await page.waitForFunction(()=>document.querySelector('#page')?.textContent?.includes('A captured story.'));
 await writeFile(join(output,'release-technical'),'native HX and lazy body browsed before technical release');
 await page.reload();await settled(page,ready);await page.waitForFunction(()=>document.querySelector('#page')?.textContent?.includes('A captured story.'));
 const oldText=await page.locator('#page').innerText();const oldConfig=await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests));
 phase('await-second-real-commit');const newer=await waitFile('second-ready.json');evidence.contexts.push(newer.Context);evidence.sourceCommits.push(newer.Commit);
 phase('new-committed-context');await page.goto(origin+newer.Base+fixture.HeldPath.slice(1));await settled(page,newer);await page.waitForFunction(()=>document.querySelector('#page')?.textContent?.includes('SECOND COMMITTED CONTEXT'));
 phase('retained-original-link-and-reload');await page.goto(original);await settled(page,fixture);await page.waitForFunction(()=>document.querySelector('#page')?.textContent?.includes('A captured story.'));await page.reload();await settled(page,fixture);await page.waitForFunction(()=>document.querySelector('#page')?.textContent?.includes('A captured story.'));assert.equal(page.url(),original);assert.equal(await page.locator('#page').innerText(),oldText);assert.equal(await page.evaluate(()=>JSON.stringify(__changeSagaStaticRequests)),oldConfig);
 evidence.samples.push({case:'two actual committed contexts; original link and reload retain old source and bootstrap after new source',original,newer:newer.Base});
 const mutations=await page.locator('form[action], [hx-post], [hx-put], [hx-patch], [hx-delete]').count();assert.equal(mutations,0,'native read-only controls retained mutation capability');
 assert(await page.evaluate(()=>fetch===originalFetch&&XMLHttpRequest===originalXHR));await Promise.all(pendingResponses);
 assert(evidence.requests.every(r=>r.method==='GET'),'non-GET browser request');assert(evidence.requests.every(r=>r.url.startsWith(origin+'/hosted/')||r.url===origin+'/favicon.ico'),'backend or non-hosted browser URL');assert(!evidence.requests.some(r=>r.url.includes('tasks-state')));assert.deepEqual(evidence.errors,[]);
 await page.screenshot({path:join(output,'retained-native-context.png'),fullPage:true});evidence.passed=true;console.log(JSON.stringify({passed:true,samples:evidence.samples.length,requests:evidence.requests.length,pendingDirectStatus:evidence.pendingDirectStatus,contexts:evidence.contexts}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;console.error(error.stack);process.exitCode=1;}
finally{
 // The watchdog remains armed through bounded close and owned kill fallback.
 await writeFile(join(output,'release-first'),'release even on browser failure');await writeFile(join(output,'release-technical'),'release even on browser failure');await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await bounded(browser?.close()||Promise.resolve(),5000,'browser close timeout').catch(()=>{});await browserServer?.kill().catch(()=>{});clearTimeout(watchdog);
}
