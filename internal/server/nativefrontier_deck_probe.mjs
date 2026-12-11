import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {join} from 'node:path';
const out=process.argv[2];
const fixture=JSON.parse(await readFile(join(out,'deck-complete.json'),'utf8'));
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
const {chromium}=require('playwright');
const evidence={fixture,requests:[],pageErrors:[],checks:[]};
const browser=await chromium.launch({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
try{
 const page=await browser.newPage({viewport:{width:1440,height:900}});
 page.on('request',r=>evidence.requests.push({url:r.url(),type:r.resourceType()}));
 page.on('pageerror',e=>evidence.pageErrors.push(e.message));
 const origin='http://127.0.0.1:18080';
 // This fixture has no assigned Onboarding navigation item: its overview
 // placeholder has an empty href. Exercise the real native slides entry.
 assert.equal((await page.goto(origin+fixture.base+'?view=slides')).status(),200);
 await page.waitForFunction(()=>document.body.dataset.shellReady==='true'&&!!document.querySelector('[data-deck-viewer]'));
 const thumbnail=page.locator(`[data-slide-thumbnail][data-slide-target="${fixture.target}"]:visible`).first();
 if(await thumbnail.count())await thumbnail.click();
 else {
  const link=page.locator(`a[href*="target-urn-change-saga-visual-slide-change"]:visible`).first();
  if(await link.count())await link.click();
 }
 const awaitSVG=async()=>{
 let frame;
 for(let i=0;i<150;i++){
  for(const f of page.frames()){try{if(await f.locator('svg #premise').count()){frame=f;break;}}catch{}}
  if(frame)return frame;await new Promise(r=>setTimeout(r,100));
 }
 return undefined;
 };
 const frame=await awaitSVG();
 assert(frame,'Actual authored SVG frame was not rendered');
 assert.match(await frame.locator('svg').textContent(),/Owned/);
 assert.equal(await frame.evaluate(()=>self.origin),'null');
 evidence.checks.push({name:'actual-native-SVG-frame',passed:true});
 assert.equal((await page.reload()).status(),200);
 await page.waitForFunction(()=>document.body.dataset.shellReady==='true');
 assert(await awaitSVG(),'Native SVG did not recover after reload');
 assert.equal(await page.locator('[data-saga-static-error]').count(),0);
 evidence.checks.push({name:'native-slides-reload-without-pending',passed:true});
 assert.deepEqual(evidence.pageErrors,[]);
 await page.screenshot({path:join(out,'native-slide.png')});
 evidence.passed=true;
}catch(error){evidence.passed=false;evidence.error=error.stack;process.exitCode=1;}
finally{await browser.close();await writeFile(join(out,'browser-evidence.json'),JSON.stringify(evidence,null,2));}
