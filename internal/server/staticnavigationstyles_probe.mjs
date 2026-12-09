import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {writeFileSync} from 'node:fs';
import {createServer} from 'node:http';
import {join} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
const {chromium}=require('playwright');
const cases=JSON.parse(await readFile(process.argv[2],'utf8')),output=process.argv[3];
let files=new Map(),browser,browserServer;
const evidence={scope:'Native inline-style and whiteboard navigation boundary; real diagram renderer/inline helper, native compositor/appJS/htmx/fonts; no ExportStatic certification.',requests:[],samples:[],errors:[],blocked:[]};
const server=createServer((request,response)=>{
 const path=new URL(request.url,'http://fixture.test').pathname,file=files.get(path);
 evidence.requests.push({url:request.url,captured:!!file,headers:request.headers});
 if(!file){response.writeHead(404);response.end('missing file');return;}
 response.setHeader('Content-Type',file.media_type);response.end(Buffer.from(file.body,'base64'));
});
const watchdog=setTimeout(()=>{
 evidence.passed=false;evidence.failure='90s browser watchdog';writeFileSync(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));
 void browserServer?.kill().catch(()=>{});server.closeAllConnections?.();server.close();setTimeout(()=>process.exit(1),1000);
},90000);
try {
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const origin='http://127.0.0.1:'+server.address().port;
 browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});
 browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});
 evidence.browser=browser.version();
 for(const c of cases) {
  files=new Map(Object.entries(c.files));
  const page=await browser.newPage({reducedMotion:'reduce'});page.setDefaultTimeout(8000);
  page.on('pageerror',error=>evidence.errors.push(String(error)));
  await page.route('**/*',route=>{
   const u=new URL(route.request().url());
   if(u.origin!==origin && !['data:','blob:'].includes(u.protocol)) {evidence.blocked.push(u.href);return route.abort();}
   return route.continue();
  });
  const cdp=await page.context().newCDPSession(page);await cdp.send('Page.enable');
  const native='/technical/whiteboards/inline?focus=second#original';
  const initial=origin+c.launcher+'?__saga_static_request='+encodeURIComponent(native);
  const from=evidence.requests.length;
  await page.goto(initial);
  await page.waitForFunction(()=>document.querySelector('[data-whiteboard-view]')?.dataset.whiteboardReady==='true'||!!document.querySelector('[data-saga-static-error]'));
  assert.equal(await page.locator('[data-saga-static-error]').count(),0,await page.locator('[data-saga-static-error]').allTextContents());
  await page.waitForFunction(()=>document.querySelector('[data-whiteboard-view]')?.dataset.whiteboardFocused==='second');
  assert.equal(page.url(),origin+c.base+'technical/whiteboards/inline?focus=second#original');
  const board=page.locator('[data-whiteboard-view]');
  assert.equal(await board.getAttribute('data-saga-native-whiteboard-url'),'/technical/whiteboards/inline');
  assert.equal(await board.getAttribute('data-whiteboard-url'),origin+c.base+'technical/whiteboards/inline');
  assert.equal(await page.locator('#collision-coordinate').getAttribute('data-whiteboard-url'),origin+c.base+'reviews/pr-7');
  await page.evaluate(()=>document.fonts.ready);
  const fontState=await page.evaluate(()=>({regular:[...document.fonts].some(f=>f.family.includes('Change Saga Diagram')&&f.status==='loaded'),mono:[...document.fonts].some(f=>f.family.includes('Change Saga Code')&&f.status==='loaded'),code:getComputedStyle(document.querySelector('text.diagram-code')).fontFamily}));
  assert(fontState.regular&&fontState.mono);assert(fontState.code.includes('Change Saga Code'));
  for(const font of ['go-regular.ttf','go-mono.ttf']) assert(evidence.requests.slice(from).some(r=>r.url===c.base+'_diagram/fonts/'+font&&r.captured),'actual captured '+font+' fetched under prefix');
  const styles=await page.locator('style').allTextContents();
  assert(styles.includes(c.config.styles[0].delivery));
  const literals=await page.locator('#css-literals').textContent();
  assert.equal(literals,`/* url('/_diagram/fonts/go-regular.ttf') */.literal::after{content:"url('/_diagram/fonts/go-mono.ttf')"}.literal{background-image:url('/unused-authored.png')}`);
  const before=await cdp.send('Page.getNavigationHistory');
  await page.evaluate(()=>{for(let i=0;i<5;i++)ChangeSagaStaticNavigation.mount(document.body);});
  await page.waitForTimeout(100);
  const after=await cdp.send('Page.getNavigationHistory');
  assert.equal(after.entries.length,before.entries.length);assert.equal(after.currentIndex,before.currentIndex);
  assert.equal(await board.getAttribute('data-whiteboard-focused'),'second');
  // Actual native whiteboard select and popstate restore its focus/highlight.
  await page.locator('[data-whiteboard-focus]').selectOption('first');
  await page.waitForFunction(()=>document.querySelector('[data-whiteboard-view]')?.dataset.whiteboardFocused==='first');
  assert.equal(new URL(page.url()).pathname,c.base+'technical/whiteboards/inline');
  assert.equal(new URL(page.url()).searchParams.get('focus'),'first');
  const current=await page.locator('.doc-tree [aria-current="page"]').allTextContents();
  assert(current.some(text=>text.includes('First')),'native sidebar highlights selected focus');
  await page.goBack();
  await page.waitForFunction(()=>document.querySelector('[data-whiteboard-view]')?.dataset.whiteboardFocused==='second');
  assert.equal(page.url(),origin+c.base+'technical/whiteboards/inline?focus=second#original');
  // Actual htmx request transports the captured replacement/kept shell, then
  // beforeSwap adapts inline style text before connecting its native DOM.
  const old=await board.elementHandle();
  await page.evaluate(async base=>{await htmx.ajax('GET',location.origin+base+'technical/whiteboards/inline?focus=second',{target:'#page',swap:'innerHTML'});},c.base);
  await page.waitForFunction(node=>!node.isConnected,old);
  await page.waitForFunction(()=>document.querySelector('[data-whiteboard-view]')?.dataset.whiteboardReady==='true');
  assert((await page.locator('style').allTextContents()).includes(c.config.styles[0].delivery));
  assert.equal(await page.locator('[data-whiteboard-view]').getAttribute('data-whiteboard-focused'),'second');
  // The native lazy caller uses this same detached-template mount contract.
  const lazy=await page.evaluate(({original,delivery})=>{
   const t=document.createElement('template');t.innerHTML='<svg xmlns="http://www.w3.org/2000/svg"><style></style><text>Lazy native font</text></svg>';
   t.content.querySelector('style').textContent=original;ChangeSagaStaticNavigation.mount(t.content);
   const before=t.content.querySelector('style').textContent;const root=document.createElement('div');root.id='lazy-inline';root.append(t.content);document.body.append(root);ChangeSagaStaticNavigation.mount(root);
   return {before,after:root.querySelector('style').textContent,delivery};
  },c.config.styles[0]);
  assert.equal(lazy.before,lazy.delivery);assert.equal(lazy.after,lazy.delivery);
  assert.equal(await page.locator('#css-literals').textContent(),literals);
  assert.deepEqual(evidence.requests.slice(from).filter(r=>r.url!=='/favicon.ico'&&!r.captured),[],'all reading requests use concrete captured files');
  evidence.samples.push({base:c.base,initial:page.url(),styles:c.config.styles.length,fontState,fontRequests:evidence.requests.slice(from).filter(r=>r.url.includes('/_diagram/fonts/')),history:{before,after},highlight:current});
  await page.close();
 }
 assert.deepEqual(evidence.errors,[]);
 assert.deepEqual(evidence.blocked,[]);
 evidence.passed=true;
 console.log(JSON.stringify({passed:true,browser:evidence.browser,cases:evidence.samples.length}));
} catch(error) {evidence.passed=false;evidence.failure=String(error.stack||error);console.error(evidence.failure);process.exitCode=1;}
finally {
 if(browser)await browser.close().catch(()=>{});
 if(browserServer)await browserServer.close().catch(()=>{});
 server.closeAllConnections?.();await new Promise(resolve=>server.close(resolve));
 await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));clearTimeout(watchdog);
}
