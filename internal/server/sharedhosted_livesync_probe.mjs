import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {join} from 'node:path';
const out=process.argv[2], origin='http://127.0.0.1:18080';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
const {chromium}=require('playwright');
const evidence={passed:false,checks:[],pageErrors:[],requests:[]};
let browser,page;
const watchdog=setTimeout(()=>{void writeFile(join(out,'browser-failed'),'browser watchdog exceeded').finally(()=>process.exit(1));},540000);
async function file(name){for(let i=0;i<5400;i++){try{return JSON.parse(await readFile(join(out,name),'utf8'));}catch{}await new Promise(r=>setTimeout(r,100));}throw Error('No '+name);}
async function loaded(){await page.waitForFunction(()=>document.body.dataset.shellReady==='true'&&document.querySelector('#page')?.textContent?.includes('Unchanged second story.'),null,{timeout:30000});}
try{
 const baseline=await file('baseline.json');
 browser=await chromium.launch({headless:true,executablePath:'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 page=await browser.newPage({viewport:{width:1440,height:900}});
 page.on('pageerror',e=>evidence.pageErrors.push(e.message));
 page.on('request',r=>evidence.requests.push({url:r.url(),method:r.method(),type:r.resourceType()}));
 const original=origin+baseline.base+'features/core';
 assert.equal((await page.goto(original)).status(),200);await loaded();
 assert.match(await page.locator('#page').innerText(),/A captured\s+story\./);
 const oldContext=await page.evaluate(()=>__changeSagaStaticRequests.hosted.context);
 assert.equal(oldContext,baseline.context);
 evidence.checks.push('Initial committed page and both native fragments visible from static origin');
 await writeFile(join(out,'baseline-browsed'),'actual old content visible');
 const newer=await file('new-view.json');const commit=await file('commit.json');
 evidence.commit_finished_ms=commit.commit_finished_ms;
 evidence.new_view_open_started_ms=Date.now();
 assert.equal((await page.goto(origin+newer.base+'features/core')).status(),200);await loaded();
 await page.waitForFunction(marker=>document.querySelector('#page')?.textContent?.includes(marker),commit.marker,{timeout:30000});
 evidence.changed_visible_ms=Date.now();evidence.commit_to_visible_ms=evidence.changed_visible_ms-commit.commit_finished_ms;
 evidence.new_view_pending_alerts=await page.locator('[data-saga-static-error]').allTextContents();
 if(process.env.LIVE_SYNC_REQUIRE_CLEAN==='1')assert.equal(evidence.new_view_pending_alerts.length,0,'New complete view still has pending alerts');
 assert((await page.locator('body').innerText()).includes(commit.new_commit),'Rendered source header does not name the committed update');
 assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.hosted.context),newer.context);
 evidence.checks.push('Automatically published new commit displays changed content and unchanged sibling');
 await page.screenshot({path:join(out,'new-commit.png')});
 const updatedURL=page.url();assert.equal((await page.reload()).status(),200);await loaded();
 await page.waitForFunction(marker=>document.querySelector('#page')?.textContent?.includes(marker),commit.marker);
 assert.equal(page.url(),updatedURL);evidence.checks.push('New immutable commit reload retains new content');
 assert.equal((await page.goto(original)).status(),200);await loaded();
 assert(!(await page.locator('#page').innerText()).includes(commit.marker));assert.equal(await page.evaluate(()=>__changeSagaStaticRequests.hosted.context),oldContext);
 assert.equal((await page.reload()).status(),200);await loaded();assert(!(await page.locator('#page').innerText()).includes(commit.marker));
 evidence.checks.push('Original immutable link and reload retain original committed content');
 await page.screenshot({path:join(out,'old-commit-retained.png')});
 assert.deepEqual(evidence.pageErrors,[]);
 assert(evidence.requests.every(r=>r.method==='GET'&&(r.url.startsWith(origin+'/hosted/')||r.url===origin+'/favicon.ico')),'Browser attempted live backend or mutation');
 assert.equal(await page.locator('[data-saga-static-error]').count(),0);
 evidence.passed=true;evidence.current_tab_auto_updated=false;evidence.new_view_discovered_by='Test reads the new immutable view announced by the running watcher; existing snapshot does not change automatically.';
 console.log(JSON.stringify({passed:true,commit_to_visible_ms:evidence.commit_to_visible_ms,checks:evidence.checks.length,requests:evidence.requests.length}));
}catch(error){evidence.error=error.stack;process.exitCode=1;await writeFile(join(out,'browser-failed'),error.stack);}
finally{await writeFile(join(out,'browser-evidence.json'),JSON.stringify(evidence,null,2));await browser?.close();clearTimeout(watchdog);}
