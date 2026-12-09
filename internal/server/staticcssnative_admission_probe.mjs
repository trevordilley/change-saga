import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {join} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE),{chromium}=require('playwright');
const cases=JSON.parse(await readFile(process.argv[2],'utf8')),output=process.argv[3];
const evidence={scope:'Compiled native app.css admission only: real whiteboard inline helper, no inline font-face override; sealed package/navigation/SRI pipeline on headerless files. No ExportStatic certification.',requests:[],errors:[],blocked:[],samples:[]};
let files=new Map(),browser,browserServer;
const server=createServer((request,response)=>{
 const file=files.get(new URL(request.url,'http://fixture.test').pathname);
 evidence.requests.push({url:request.url,captured:!!file});
 if(!file){response.writeHead(404);response.end('missing captured file');return;}
 response.setHeader('Content-Type',file.media_type);response.end(Buffer.from(file.body,'base64'));
});
const watchdog=setTimeout(()=>{
 evidence.passed=false;evidence.failure='75s browser watchdog';writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));
 void browserServer?.kill().catch(()=>{});server.closeAllConnections?.();server.close();setTimeout(()=>process.exit(1),1000);
},75000);
try {
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));const origin='http://127.0.0.1:'+server.address().port;
 browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});evidence.browser=browser.version();
 for(const c of cases) {
  files=new Map(Object.entries(c.files));
  const from=evidence.requests.length,page=await browser.newPage({reducedMotion:'reduce'});page.setDefaultTimeout(8000);
  page.on('pageerror',error=>evidence.errors.push(String(error)));
  await page.route('**/*',route=>{
   const u=new URL(route.request().url());if(u.origin!==origin&&!['data:','blob:'].includes(u.protocol)){evidence.blocked.push(u.href);return route.abort();}return route.continue();
  });
  const initial=origin+c.launcher+'?__saga_static_request='+encodeURIComponent('/technical/whiteboards/inline?focus=second#css-only');
  await page.goto(initial);
  await page.waitForFunction(()=>document.querySelector('[data-whiteboard-view]')?.dataset.whiteboardFocused==='second'||!!document.querySelector('[data-saga-static-error]'));
  assert.equal(await page.locator('[data-saga-static-error]').count(),0,await page.locator('[data-saga-static-error]').allTextContents());
  assert.equal(page.url(),origin+c.base+'technical/whiteboards/inline?focus=second#css-only');
  assert.equal(await page.evaluate(()=>Boolean(__changeSagaStaticNavigation.styles?.length)),false);
  assert(!(await page.locator('style').allTextContents()).some(text=>text.includes('@font-face')),'no inline font-face override');
  await page.evaluate(()=>document.fonts.ready);
  await page.waitForFunction(()=>[...document.fonts].some(f=>f.family.includes('Change Saga Diagram')&&f.status==='loaded'));
  const state=await page.evaluate(()=>({
   faces:[...document.fonts].map(f=>({family:f.family,status:f.status})),
   sample:getComputedStyle(document.querySelector('[data-whiteboard-viewport] svg text')).fontFamily,
   stylesheet:[...document.querySelectorAll('link[rel=stylesheet]')].filter(l=>l.href.endsWith('/app.css')).map(l=>({href:l.href,integrity:l.integrity,loaded:!!l.sheet,rules:[...l.sheet.cssRules].filter(r=>r.type===CSSRule.FONT_FACE_RULE).map(r=>({family:r.style.getPropertyValue('font-family'),srcPrefix:r.style.getPropertyValue('src').slice(0,64)}))}))
  }));
  assert(state.sample.includes('Change Saga Diagram'));
  assert(state.faces.some(f=>f.family.includes('Change Saga Diagram')&&f.status==='loaded'),'compiled CSS face rendered and loaded');
  assert.equal(state.stylesheet.length,1);assert(state.stylesheet[0].loaded);
  const expected='sha256-'+Buffer.from(c.css.output.slice(7),'hex').toString('base64');
  assert.equal(state.stylesheet[0].integrity,expected);assert(state.stylesheet[0].rules.some(rule=>rule.srcPrefix.includes('data:font/ttf;base64,')));
  assert.deepEqual(evidence.requests.slice(from).filter(r=>r.url.includes('/_diagram/fonts/')),[],'native stylesheet font is self-contained');
  assert.deepEqual(evidence.requests.slice(from).filter(r=>r.url!=='/favicon.ico'&&!r.captured),[]);
  await page.close();
  // SRI must still reject original native bytes substituted for selected
  // derived CSS at the same delivery path. A fresh context avoids cache reuse.
  const selected=files.get(c.css.path);files.set(c.css.path,{...selected,body:c.raw_css});
  const rejected=await browser.newPage({reducedMotion:'reduce'});rejected.setDefaultTimeout(8000);
  rejected.on('pageerror',error=>evidence.errors.push(String(error)));
  await rejected.addInitScript(()=>addEventListener('error',event=>{
   if(event.target?.matches?.('link[rel=stylesheet]')&&event.target.href.endsWith('/app.css')) globalThis.compiledCSSRejected=true;
  },true));
  await rejected.route('**/*',route=>{
   const u=new URL(route.request().url());if(u.origin!==origin&&!['data:','blob:'].includes(u.protocol)){evidence.blocked.push(u.href);return route.abort();}return route.continue();
  });
  await rejected.goto(initial);
  await rejected.waitForFunction(()=>document.querySelector('[data-whiteboard-view]')?.dataset.whiteboardReady==='true');
  await rejected.waitForFunction(()=>globalThis.compiledCSSRejected===true);
  const sri=await rejected.evaluate(()=>[...document.querySelectorAll('link[rel=stylesheet]')].filter(l=>l.href.endsWith('/app.css')).map(l=>({integrity:l.integrity,loaded:!!l.sheet})));
  assert.deepEqual(sri,[{integrity:expected,loaded:false}],'selected CSS output digest remains enforced by browser SRI');
  evidence.samples.push({base:c.base,rendered:state,sriRejection:sri});await rejected.close();files.set(c.css.path,selected);
 }
 assert.deepEqual(evidence.errors,[]);assert.deepEqual(evidence.blocked,[]);
 assert.deepEqual(evidence.requests.filter(r=>r.url!=='/favicon.ico'&&!r.captured),[]);
 assert.deepEqual(evidence.requests.filter(r=>r.url.includes('/_diagram/fonts/')),[]);evidence.passed=true;
 console.log(JSON.stringify({passed:true,browser:evidence.browser,cases:evidence.samples.length}));
}catch(error){evidence.passed=false;evidence.failure=String(error.stack||error);console.error(evidence.failure);process.exitCode=1;}
finally {
 if(browser)await browser.close().catch(()=>{});if(browserServer)await browserServer.close().catch(()=>{});
 server.closeAllConnections?.();await new Promise(resolve=>server.close(resolve));await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));clearTimeout(watchdog);
}
