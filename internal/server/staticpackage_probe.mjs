// Standalone probe of actual Go-emitted package bytes. The fixture owns its
// ephemeral HTTP server and browser and closes both; no live app is involved.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {join} from 'node:path';
import {createHash} from 'node:crypto';

const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
let chromium;
try {({chromium}=require('@playwright/test'));} catch {({chromium}=require('playwright'));}
const fixture=JSON.parse(await readFile(process.argv[2],'utf8'));
const output=process.argv[3];
const files=new Map(Object.entries(fixture.files).map(([path,file])=>[decodeURIComponent(path),file]));
for(const [path,file] of Object.entries(fixture.references)) files.set(path,file);
const requests=[],samples=[];
const evidence={scope:'Focused native package projection on a temporary headerless HTTP host; Chromium only. Actual captured fixture bytes and native asset producer results, no live app or complete bundle acceptance.',requests,samples,files:Object.entries(fixture.files).map(([path,file])=>({path,sha256:createHash('sha256').update(Buffer.from(file.body,'base64')).digest('hex')}))};
const server=createServer((request,response)=>{
 requests.push(request.url);
 const pathname=decodeURIComponent(new URL(request.url,'http://fixture.test').pathname);
 if(pathname==='/host.html') {response.setHeader('Content-Type','text/html');response.end('<!doctype html><title>Trusted host</title>');return;}
 const file=files.get(pathname);
 if(!file){response.writeHead(404);response.end('missing');return;}
 response.setHeader('Content-Type',file.media_type);
 response.end(Buffer.from(file.body,'base64'));
});
let browser;
try {
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const origin='http://127.0.0.1:'+server.address().port;
 browser=await chromium.launch({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'});
 evidence.browser=browser.version();
 const page=await browser.newPage();
 const frameFor=async(page)=>{await page.waitForFunction(()=>document.querySelector('iframe'));const frame=page.frames().find(frame=>frame.parentFrame()===page.mainFrame());assert(frame);await frame.waitForFunction(()=>window.classic===true);return frame;};
 const checkFrame=async(frame)=>{
  await frame.waitForFunction(()=>document.getElementById('image.png')?.naturalWidth===1&&document.getElementById('vector.svg')?.naturalWidth===80);
  const sample=await frame.evaluate(()=>({origin:self.origin,parentBlocked:window.parentBlocked,svgRan:window.svgRan,attributeEscape:window.attributeEscape,path:location.pathname,search:location.search,hash:location.hash,base:document.baseURI,width:document.getElementById('vector.svg').naturalWidth,height:document.getElementById('vector.svg').naturalHeight,frames:document.querySelectorAll('iframe').length}));
  assert.equal(sample.origin,'null');assert.equal(sample.parentBlocked,true);assert.equal(sample.svgRan,undefined);assert.equal(sample.attributeEscape,undefined);assert.equal(sample.width,80);assert.equal(sample.height,40);assert.equal(sample.frames,0);
  samples.push(sample);
 };
 const response=await page.goto(origin+'/org/repo/pkg/index.html?mode=original#start');
 assert.equal(response.status(),200);assert.equal(response.headers()['content-security-policy'],undefined);assert.equal(response.headers()['access-control-allow-origin'],undefined);
 let frame=await frameFor(page);
 await checkFrame(frame);
 assert.equal(await frame.evaluate(()=>getComputedStyle(document.body).color),'rgb(12, 34, 56)');
 assert.match(await frame.evaluate(()=>getComputedStyle(document.body).backgroundImage),/\/org\/repo\/pkg\/assets\/vector.svg\?css=1#preview/);
 assert.equal(await page.evaluate(()=>window.classic),undefined);
 assert.equal(await page.evaluate(()=>document.body.dataset.escaped),undefined);
 await frame.locator('#next').click();await frame.waitForURL('**/pages/two.html?mode=1#part');await frame.waitForFunction(()=>window.classic===true);await checkFrame(frame);
 assert.equal(await frame.evaluate(()=>location.search),'?mode=1');assert.equal(await frame.evaluate(()=>location.hash),'#part');
 await frame.locator('#unicode').click();await frame.waitForURL('**/caf%C3%A9%20%23%3F%25%20literal%252e.html?x=1#part');
 assert.equal(await frame.locator('#message').textContent(),'café 😺');assert.equal(await frame.evaluate(()=>self.origin),'null');assert.equal(await frame.evaluate(()=>document.querySelectorAll('iframe').length),0);
 // The browser owns nested history and reload. No URL setters, global fetch
 // facade or document router are installed inside authored documents.
 await page.evaluate(()=>history.back());await frame.waitForURL('**/pages/two.html?mode=1#part');await frame.waitForFunction(()=>window.classic===true);await checkFrame(frame);
 await frame.evaluate(()=>{window.beforeReload=true;location.reload();});
 await frame.waitForFunction(()=>window.classic===true&&!window.beforeReload);await checkFrame(frame);
 await page.evaluate(()=>history.forward());await frame.waitForURL('**/caf%C3%A9%20%23%3F%25%20literal%252e.html?x=1#part');
 assert.equal(await frame.locator('#message').textContent(),'café 😺');
 const denied=await frame.evaluate(async()=>{
  const parentBlocked=(()=>{try{parent.document.body.dataset.escaped='yes';return false}catch{return true}})();
  const fetchAllowed=await fetch(new URL('/denied-connect',document.baseURI)).then(()=>true,()=>false);
  const formPolicyEvent=await new Promise(resolve=>{
   document.addEventListener('securitypolicyviolation',event=>{if(event.effectiveDirective==='form-action')resolve(true)},{once:true});
   const form=document.createElement('form');form.method='post';form.action=new URL('/denied-form',document.baseURI);document.body.append(form);form.submit();
   setTimeout(()=>resolve(false),250);
  });
  return {parentBlocked,fetchAllowed,formPolicyEvent,path:location.pathname,search:location.search,hash:location.hash};
 });
 assert.equal(denied.parentBlocked,true);assert.equal(denied.fetchAllowed,false);
 assert.equal(denied.path,'/org/repo/pkg/pages/caf%C3%A9%20%23%3F%25%20literal%252e.html');assert.equal(denied.search,'?x=1');assert.equal(denied.hash,'#part');
 assert(!requests.some(url=>url.includes('/denied-connect')||url.includes('/denied-form')),'sandbox/CSP prevent actual connection and form submission');
 samples.push({case:'native nested history/reload/query/hash and denied parent/network/forms',...denied});
 const svg=fixture.resources.find(resource=>resource.asset.selection.file==='assets/vector.svg');assert(svg);
 await page.goto(origin+svg.passive_preview_path+'?direct=1#image');
 assert.equal(await page.evaluate(()=>window.svgRan),undefined);assert.equal(await page.evaluate(()=>window.attributeEscape),undefined);assert.equal(await page.locator('svg > image').count(),1);assert.equal(await page.locator('script').count(),0);
 await page.goto(origin+'/host.html');
 await page.evaluate(async url=>{const image=new Image();image.id='preview';image.src=url;document.body.append(image);await image.decode();},origin+svg.passive_preview_path);
 const pixels=await page.evaluate(()=>{const image=document.getElementById('preview');const canvas=document.createElement('canvas');canvas.width=80;canvas.height=40;const context=canvas.getContext('2d');context.drawImage(image,0,0);return{width:image.naturalWidth,height:image.naturalHeight,pixel:Array.from(context.getImageData(40,20,1,1).data),svgRan:window.svgRan,attributeEscape:window.attributeEscape};});
 assert.equal(pixels.width,80);assert.equal(pixels.height,40);assert.deepEqual(pixels.pixel,[18,52,86,255]);assert.equal(pixels.svgRan,undefined);assert.equal(pixels.attributeEscape,undefined);samples.push(pixels);
 for(const resource of fixture.resources.filter(resource=>resource.kind==='trusted-svg-image-envelope')) {
  const comparison=await page.evaluate(async({preview,reference})=>{
   const capture=async(url)=>{const image=new Image();image.src=url;await image.decode();const canvas=document.createElement('canvas');canvas.width=image.naturalWidth;canvas.height=image.naturalHeight;const context=canvas.getContext('2d');context.drawImage(image,0,0);return{width:image.naturalWidth,height:image.naturalHeight,pixels:Array.from(context.getImageData(0,0,canvas.width,canvas.height).data)};};
   return{preview:await capture(preview),reference:await capture(reference)};
  },{preview:origin+resource.path,reference:origin+'/reference/'+resource.asset.selection.file});
  assert.equal(comparison.preview.width,comparison.reference.width,resource.path+' intrinsic width');assert.equal(comparison.preview.height,comparison.reference.height,resource.path+' intrinsic height');assert.equal(comparison.preview.pixels.filter((value,index)=>value!==comparison.reference.pixels[index]).length,0,'envelope preserves native SVG raster geometry: '+resource.path);
 }
 await page.goto(origin+svg.active_open_path+'?interactive=1#rect');
 await page.waitForFunction(()=>document.querySelector('iframe'));
 frame=page.frames().find(frame=>frame.parentFrame()===page.mainFrame());await frame.waitForFunction(()=>window.svgRan===true);
 const active=await frame.evaluate(()=>({origin:self.origin,parentBlocked:window.parentBlocked,ran:window.svgRan,attribute:window.attributeEscape,width:document.querySelector('svg').getBoundingClientRect().width,height:document.querySelector('svg').getBoundingClientRect().height,base:document.baseURI}));
 assert.equal(active.origin,'null');assert.equal(active.parentBlocked,true);assert.equal(active.ran,true);assert.equal(active.attribute,true);assert.equal(active.width,80);assert.equal(active.height,40);assert.equal(active.base,origin+svg.path+'?interactive=1#rect');assert.equal(await page.evaluate(()=>document.body.dataset.escaped),undefined);samples.push(active);
 await page.screenshot({path:join(output,'active-svg.png')});
 // Every passive file survives, including the unreferenced binary/chunk and
 // literal percent/Unicode path names; query/hash never change captured bytes.
 for(const resource of fixture.resources.filter(resource=>resource.kind==='captured-passive-resource')){
  const response=await fetch(origin+resource.path+'?equivalence=1#literal');assert.equal(response.status,200);assert.deepEqual(Buffer.from(await response.arrayBuffer()),Buffer.from(fixture.files[resource.path].body,'base64'));
 }
 assert(requests.some(url=>url.includes('vector.svg?dynamic=1')));assert(requests.some(url=>url.includes('image.png?dynamic=1')));assert(requests.some(url=>url.includes('styles/nested/colors.css')));
 evidence.passed=true;
 console.log(JSON.stringify({passed:true,browser:evidence.browser,samples:samples.length,requests:requests.length,output}));
} catch(error){evidence.passed=false;evidence.failure=error.stack;throw error;}
finally {await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await browser?.close();await new Promise(resolve=>server.close(resolve));}
