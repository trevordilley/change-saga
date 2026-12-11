import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {join} from 'node:path';
const out=process.argv[2];
const fixture=JSON.parse(await readFile(join(out,'complete.json'),'utf8'));
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
const {chromium}=require('playwright');
const evidence={fixture,requests:[],pageErrors:[],checks:[]};
const browser=await chromium.launch({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
try{
 const context=await browser.newContext({viewport:{width:1440,height:900}});
 const page=await context.newPage();
 page.on('request',r=>evidence.requests.push({url:r.url(),method:r.method(),type:r.resourceType()}));
 page.on('pageerror',e=>evidence.pageErrors.push(e.message));
 const origin='http://127.0.0.1:18080',base=origin+fixture.base;
 const check=async(name,fn)=>{await fn();evidence.checks.push({name,passed:true});};
 await check('real-origin-home',async()=>{
  const response=await page.goto(base);
  assert.equal(response.status(),200);
  await page.waitForFunction(()=>document.body.dataset.shellReady==='true');
 });
 await check('native-feature-navigation',async()=>{
  await page.locator('a[href*="/features/core"]:visible').first().click();
  await page.waitForURL(u=>u.pathname.endsWith('/features/core'));
  await page.waitForFunction(()=>document.body.dataset.shellReady==='true');
  assert.match(await page.locator('body').innerText(),/Generated story/);
 });
 await check('native-story-and-criterion-navigation',async()=>{
  await page.locator('a[href*="/requirements/generated-00"]:visible').first().click();
  await page.waitForURL(u=>u.pathname.endsWith('/requirements/generated-00'));
  const link=page.locator('a[href*="/requirements/generated-00/criteria/check-a"]:visible').first();
  await link.click();
  await page.waitForURL(u=>u.pathname.endsWith('/requirements/generated-00/criteria/check-a'));
  assert.match(await page.locator('body').innerText(),/First criterion for generated-00/);
 });
 await check('criterion-reload-and-late-branch',async()=>{
  assert.equal((await page.reload()).status(),200);
  await page.waitForFunction(()=>document.body.dataset.shellReady==='true');
  assert.equal((await page.goto(base+'requirements/generated-23/criteria/check-c')).status(),200);
  await page.waitForFunction(()=>document.body.dataset.shellReady==='true');
  assert.match(await page.locator('body').innerText(),/Third criterion for generated-23/);
  assert.equal(await page.locator('[data-saga-static-error]').count(),0);
 });
 assert.deepEqual(evidence.pageErrors,[]);
 assert(evidence.requests.every(r=>r.url.startsWith(origin+'/hosted/')),'Only immutable object-origin requests are allowed');
 await page.screenshot({path:join(out,'late-criterion.png'),fullPage:false});
 evidence.passed=true;
} catch(error){evidence.passed=false;evidence.error=error.stack;process.exitCode=1;}
finally {await browser.close();await writeFile(join(out,'browser-evidence.json'),JSON.stringify(evidence,null,2));}
