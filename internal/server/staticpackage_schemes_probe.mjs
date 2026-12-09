import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {join} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
const {chromium}=require('playwright');
const fixture=JSON.parse(await readFile(process.argv[2],'utf8')),output=process.argv[3];
const files=new Map(Object.entries(fixture.files));
const evidence={scope:'Focused native themeBoot/slideSchemeBoot/appJavaScript frame reveal controls and image delivery on a query-insensitive headerless host; no full-export acceptance.',requests:[],samples:[],errors:[]};
const server=createServer(async(request,response)=>{
 const url=new URL(request.url,'http://fixture.test');
 evidence.requests.push(request.url);
 // Reference-only proxy invokes the actual Go serveSlideVisual HTTP handler.
 // All exported physical files below ignore query strings entirely.
 if(url.pathname==='/reference.svg'){
  const live=await fetch(fixture.live_url+'/f/themed/themed.svg'+url.search);
  response.setHeader('Content-Type',live.headers.get('content-type'));
  response.end(Buffer.from(await live.arrayBuffer()));return;
 }
 const file=files.get(url.pathname);
 if(!file){response.writeHead(404);response.end('missing concrete file');return;}
 response.setHeader('Content-Type',file.media_type);response.end(Buffer.from(file.body,'base64'));
});
let browser,page;
const watchdog=setTimeout(()=>{console.error('theme probe exceeded 65s');void browser?.close();server.closeAllConnections?.();server.close();},65000);
try{
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const origin='http://127.0.0.1:'+server.address().port;
 browser=await chromium.launch({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:12000});
 evidence.browser=browser.version();
 const live=await browser.newPage({colorScheme:'light'});
 const liveStyles={};
 for(const scheme of ['light','dark']) {
  await live.goto(fixture.live_url+'/f/themed/themed.svg?saga_scheme='+scheme);
  liveStyles[scheme]=await live.evaluate(()=>({fill:getComputedStyle(document.getElementById('ink')).fill,width:document.querySelector('svg').getBoundingClientRect().width,height:document.querySelector('svg').getBoundingClientRect().height}));
 }
 await live.close();evidence.nativeLiveStyles=liveStyles;
 page=await browser.newPage({colorScheme:'light'});page.setDefaultTimeout(7000);
 page.on('pageerror',error=>evidence.errors.push(error.message));page.on('console',message=>{if(message.type()==='error')(evidence.consoleErrors||=[]).push(message.text())});
 await page.goto(origin+fixture.base+'host.html');
 const path='/f/themed/themed.svg?visitor=keep&saga_aspect=2#ink';
 await page.evaluate(path=>{
  const main=document.createElement('main');main.id='page';
  main.innerHTML=`<div data-deck-viewer data-deck-face="back"><button data-slide-previous>Previous</button><button data-slide-next>Next</button><section data-deck-slide data-deck-target="deck" data-slide-target="one" class="active"><article class="fragment" id="one"><div class="fragment-stage"><iframe id="visual" data-fragment-frame data-slide-visual sandbox="allow-scripts" src="${path}" style="width:80px;height:40px;border:0"></iframe></div></article></section><section data-deck-slide data-deck-target="deck" data-slide-target="two" hidden><article class="fragment" id="two"><div class="fragment-stage"><iframe id="deferred" data-fragment-frame data-slide-visual sandbox="allow-scripts" data-frame-src="${path}" style="width:80px;height:40px;border:0"></iframe></div></article></section></div><img id="preview" data-slide-visual src="${path}" alt="Native theme thumbnail">`;
  ChangeSagaStaticNavigation.mount(main);document.body.append(main);
 },path);
 async function authored(id){await page.frameLocator('#'+id).locator('#ink').waitFor({state:'attached'});const iframe=await page.locator('#'+id).elementHandle();const frame=await iframe.contentFrame();assert(frame,'authored frame installed');await frame.waitForFunction(()=>window.svgRan===true);return frame;}
 async function capture(id,scheme){
  const frame=await authored(id),ink=scheme==='dark'?'rgb(230, 237, 243)':'rgb(31, 35, 40)';
  await frame.waitForFunction(ink=>getComputedStyle(document.getElementById('ink')).fill===ink,ink);
  const sample=await frame.evaluate(()=>({origin:self.origin,parentBlocked:window.parentBlocked,fill:getComputedStyle(document.getElementById('ink')).fill,width:document.querySelector('svg').getBoundingClientRect().width,height:document.querySelector('svg').getBoundingClientRect().height,search:location.search,hash:location.hash,base:document.baseURI}));
  assert.equal(sample.fill,liveStyles[scheme].fill);assert.equal(sample.width,liveStyles[scheme].width);assert.equal(sample.height,liveStyles[scheme].height);
  assert.equal(sample.origin,'null');assert.equal(sample.parentBlocked,true);assert.equal(sample.width,80);assert.equal(sample.height,40);assert.match(sample.search,/visitor=keep/);assert.match(sample.search,/saga_aspect=2/);assert.equal(await page.evaluate(()=>window.svgRan),undefined);assert.equal(await page.evaluate(()=>document.body.dataset.escaped),undefined);
  evidence.samples.push({case:id,scheme,...sample});return sample;
 }
 const pixels=async(url)=>page.evaluate(async url=>{const image=new Image();image.src=url;await image.decode();const canvas=document.createElement('canvas');canvas.width=image.naturalWidth;canvas.height=image.naturalHeight;const context=canvas.getContext('2d');context.drawImage(image,0,0);return{width:image.naturalWidth,height:image.naturalHeight,pixel:[...context.getImageData(40,20,1,1).data]};},url);
 async function preview(scheme){
  const expected=scheme==='dark'?[230,237,243,255]:[31,35,40,255];
  const src=await page.locator('#preview').getAttribute('src');assert(src.startsWith(origin+'/'));
  const actual=await pixels(src),reference=await pixels(origin+'/reference.svg?saga_scheme='+scheme);
  assert.deepEqual(actual,reference);assert.deepEqual(actual.pixel,expected);assert.equal(actual.width,80);assert.equal(actual.height,40);evidence.samples.push({case:'passive image parity',scheme,src,...actual});
 }
 await capture('visual','light');await preview('light');
 await page.locator('[data-theme-toggle]').click();
 await capture('visual','dark');await preview('dark');
 const aliases=await page.locator('#visual').evaluate(el=>({src:el.getAttribute('src'),source:el.dataset.sagaLogicalSrc}));
 const measured=await page.evaluate(async()=>await (await ChangeSagaStaticNavigation.fetch(document.getElementById('visual').dataset.sagaLogicalSrc,undefined,'asset')).text());
 assert.equal(measured,Buffer.from(fixture.native.find(n=>n.asset.selection.scheme==='dark').Body,'base64').toString());
 assert(aliases.src.startsWith(origin+'/'));assert.match(aliases.source,/\/f\/themed\/themed\.svg\?/);assert.match(aliases.source,/saga_scheme=dark/);
 const deferredSource=await page.locator('#deferred').getAttribute('data-frame-src');assert.match(deferredSource,/\/f\/themed\/themed\.svg\?/);assert.match(deferredSource,/saga_scheme=dark/);
 // Actual native next/previous buttons trigger loadFrame, setFrameHash, and
 // reveal replay after the manual theme toggle, including a deferred frame.
 await page.locator('[data-slide-next]').click();
 const revealed=await capture('deferred','dark');assert.match(revealed.hash,/diagram-reveal/);
 await page.locator('[data-slide-previous]').click();
 await capture('visual','dark');
 const bases=await page.locator('#visual').evaluate(el=>({src:el.src,source:el.dataset.sagaLogicalSrc,base:el.dataset.landmarkBase}));
 for(const value of Object.values(bases))assert.match(value,/saga_scheme=dark/);
 assert.match(bases.base,/\/f\/themed\/themed\.svg\?/);
 // Manual return to OS selection must remove the explicit scheme and recover
 // the captured native OS-following rendition for both frame and thumbnail.
 await page.locator('[data-theme-toggle]').click();await capture('visual','light');await preview('light');
 assert(!new URL(await page.locator('#visual').getAttribute('src')).searchParams.has('saga_scheme'));
 // The OS change event also moves exact native selections; pinned light now
 // differs from the OS and must be delivered as an explicit light rendition.
 await page.emulateMedia({colorScheme:'dark'});await capture('visual','light');await preview('light');
 assert.equal(new URL(await page.locator('#visual').getAttribute('src')).searchParams.get('saga_scheme'),'light');
 // Direct active wrappers are safe source documents and choose a captured
 // rendition only after their own actual sandboxed opaque child exists.
 const primary=fixture.resources[0];
 const response=await page.goto(origin+primary.active_open_path+'?mode=direct&saga_scheme=dark#ink');
 assert.equal(response.headers()['content-security-policy'],undefined);assert.equal(response.headers()['access-control-allow-origin'],undefined);
 await page.waitForFunction(()=>document.querySelector('iframe'));
 const frame=page.frames().find(f=>f.parentFrame()===page.mainFrame());await frame.waitForFunction(()=>window.svgRan===true);
 assert.equal(await page.evaluate(()=>window.svgRan),undefined);
 assert.equal(await frame.evaluate(()=>getComputedStyle(document.getElementById('ink')).fill),'rgb(230, 237, 243)');
 assert.equal(await frame.evaluate(()=>self.origin),'null');assert.equal(await frame.evaluate(()=>window.parentBlocked),true);
 assert.equal(await frame.evaluate(()=>document.baseURI),origin+fixture.base+'f/themed/themed.svg?mode=direct&saga_scheme=dark#ink');
 await page.goto(origin+fixture.resources.find(r=>r.asset.selection.scheme==='dark').path+'?saga_scheme=light#ink');
 assert.equal(await page.locator('script').count(),0);assert.equal(await page.evaluate(()=>window.svgRan),undefined);assert.equal(await page.locator('svg > image').count(),1);
 assert.deepEqual(evidence.errors,[]);
 evidence.passed=true;console.log(JSON.stringify({passed:true,browser:evidence.browser,samples:evidence.samples.length,requests:evidence.requests.length,output}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;evidence.frames=[];for(const frame of page?.frames()||[]) {try{evidence.frames.push(await frame.evaluate(()=>({url:location.href,origin:self.origin,body:document.documentElement.outerHTML.slice(0,1600)})))}catch{}}throw error}
finally{clearTimeout(watchdog);await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await browser?.close();await new Promise(resolve=>server.close(resolve));}
