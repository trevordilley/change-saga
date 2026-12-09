// Exact package assembler outputs on an ephemeral fixture-owned HTTP host.
// Only the explicitly named native font baseline receives CORS response headers.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {join} from 'node:path';

const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
let chromium;
try {({chromium}=require('@playwright/test'));}catch{({chromium}=require('playwright'));}
const fixture=JSON.parse(await readFile(process.argv[2],'utf8'));
const output=process.argv[3];
const files=new Map(Object.entries(fixture.files).map(([path,file])=>[decodeURIComponent(path),file]));
const requests=[],samples=[],messages=[];
const evidence={scope:'Native package/font composition from exact Go-generated artifacts. Temporary HTTP host is headerless except explicitly named native-font CORS baseline. Intrinsic dimensions are compared directly; exact pixel comparison uses native SVG coordinates to avoid nested-image resampling as a false oracle. Chromium only; full bundle/checkpoint acceptance remains separate.',requests,samples,messages};
const server=createServer((request,response)=>{
 requests.push(request.url);
 const pathname=decodeURIComponent(new URL(request.url,'http://fixture.test').pathname);
 const file=files.get(pathname);
 if(!file){response.writeHead(404);response.end('missing');return;}
 if(pathname.startsWith('/_diagram/fonts/'))response.setHeader('Access-Control-Allow-Origin','*');
 response.setHeader('Content-Type',file.media_type);
 response.end(Buffer.from(file.body,'base64'));
});
let browser;
try{
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const origin='http://127.0.0.1:'+server.address().port;
 browser=await chromium.launch({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'});
 evidence.browser=browser.version();
 const page=await browser.newPage({viewport:{width:800,height:500}});
 page.on('console',message=>messages.push(message.text()));
 for(const [entry,adapted] of [[fixture.raw_entry,false],[fixture.adapted_entry,true]]){
  const start=requests.length;
  const response=await page.goto(origin+entry+'?font=1#face');
  assert.equal(response.status(),200);assert.equal(response.headers()['access-control-allow-origin'],undefined);assert.equal(response.headers()['content-security-policy'],undefined);
  await page.waitForFunction(()=>document.querySelector('iframe'));
  const frame=page.frames().find(frame=>frame.parentFrame()===page.mainFrame());
  await frame.locator('#font-sample').waitFor();
  const sample=await frame.evaluate(async()=>{
   let loaded=false,error;
   try{loaded=(await document.fonts.load('24px "Package Fixture"','Measured native diagram')).length===1;}catch(failure){error=String(failure);}
   await document.fonts.ready;
   let blocked=false;try{parent.document.body.dataset.escape='yes';}catch{blocked=true;}
   return{origin:self.origin,loaded,error,blocked,path:location.pathname,search:location.search,hash:location.hash,base:document.baseURI,color:getComputedStyle(document.body).color};
  });
  assert.equal(sample.origin,'null');assert.equal(sample.blocked,true);assert.equal(sample.path,entry);assert.equal(sample.base,origin+entry+'?font=1#face');assert.equal(sample.search,'?font=1');assert.equal(sample.hash,'#face');assert.equal(sample.loaded,adapted);assert.equal(sample.color,'rgb(12, 34, 56)');
  if(!adapted)assert.match(sample.error,/NetworkError/);
  else{assert(!requests.slice(start).some(url=>url.includes('/fonts/')),'adapted package fonts require no font HTTP/CORS');await frame.waitForFunction(()=>document.getElementById('native-preview').naturalWidth>0);}
  samples.push(sample);
 }
 await page.goto(origin+'/reference/native.svg');
 const measure=async target=>target.evaluate(async()=>{
  await document.fonts.load('18px "Change Saga Diagram"');await document.fonts.load('18px "Change Saga Code"');await document.fonts.ready;
  const svg=document.querySelector('svg');
  return{width:svg.getBoundingClientRect().width,height:svg.getBoundingClientRect().height,viewBox:svg.getAttribute('viewBox'),texts:[...svg.querySelectorAll('text')].map(element=>({text:element.textContent,length:element.getComputedTextLength(),x:element.getBBox().x,y:element.getBBox().y,width:element.getBBox().width,height:element.getBBox().height,font:getComputedStyle(element).fontFamily}))};
 });
 const baseline=await measure(page);
 const start=requests.length;
 await page.goto(origin+fixture.active+'?interactive=1#native');await page.waitForFunction(()=>document.querySelector('iframe'));
 const frame=page.frames().find(frame=>frame.parentFrame()===page.mainFrame());await frame.locator('svg').waitFor();
 const active=await measure(frame);
 samples.push({baseline,active});assert.deepEqual(active.texts,baseline.texts,'active adapted native regular/mono metrics match original native HTTP baseline');assert.equal(active.viewBox,baseline.viewBox);assert.equal(active.width,baseline.width);
 assert.equal(await frame.evaluate(()=>self.origin),'null');assert.equal(await frame.evaluate(()=>{try{return parent.document.body.dataset.escape='yes';}catch{return 'blocked';}}),'blocked');assert.equal(await frame.evaluate(()=>document.baseURI),origin+fixture.preview+'?interactive=1#native');
 assert(!requests.slice(start).some(url=>url.includes('/fonts/')),'active adapted SVG requires no font HTTP request');
 await page.screenshot({path:join(output,'active-font-native.png')});
 // Compare actual passive-envelope pixels with the exact adapted native SVG
 // loaded directly as an image. Both render embedded fonts in image mode.
 await page.goto(origin+fixture.adapted_entry);
 const image=await page.evaluate(async({preview,reference})=>{
  const capture=async url=>{const image=new Image();image.src=url;await image.decode();const canvas=document.createElement('canvas');canvas.width=image.naturalWidth;canvas.height=image.naturalHeight;const context=canvas.getContext('2d');context.drawImage(image,0,0);return{width:image.naturalWidth,height:image.naturalHeight,pixels:context.getImageData(0,0,canvas.width,canvas.height).data};};
  const actual=await capture(preview),expected=await capture(reference);let mismatch=0,painted=0;for(let i=0;i<actual.pixels.length;i++){if(actual.pixels[i]!==expected.pixels[i])mismatch++;if(i%4===3&&actual.pixels[i])painted++;}return{width:actual.width,height:actual.height,expectedWidth:expected.width,expectedHeight:expected.height,mismatch,painted};
 },{preview:origin+fixture.preview,reference:origin+'/reference/adapted.svg'});
 assert(image.width>0);assert(image.height>0);assert.equal(image.width,image.expectedWidth);assert.equal(image.height,image.expectedHeight);assert(image.painted>1000);samples.push(image);
 const raster=await page.evaluate(async({preview,reference,width,height})=>{const capture=async url=>{const image=new Image();image.src=url;await image.decode();const canvas=document.createElement('canvas');canvas.width=width;canvas.height=height;const context=canvas.getContext('2d');context.drawImage(image,0,0,width,height);return context.getImageData(0,0,width,height).data;};const actual=await capture(preview),expected=await capture(reference),native=await capture('/reference/native.svg');let differences=0,versusNative=0,adaptedVersusNative=0;for(let i=0;i<actual.length;i++){if(actual[i]!==expected[i])differences++;if(actual[i]!==native[i])versusNative++;if(expected[i]!==native[i])adaptedVersusNative++;}return{width,height,differences,versusNative,adaptedVersusNative};},{preview:origin+fixture.preview,reference:origin+'/reference/adapted.svg',width:Number(baseline.viewBox.split(/\s+/)[2]),height:Number(baseline.viewBox.split(/\s+/)[3])});samples.push({nativeCoordinateRaster:raster});
 assert.equal(raster.differences,0,'passive envelope preserves adapted native fonts and geometry at native coordinates');assert(raster.versusNative>100,'embedded passive fonts differ from raw image-mode font fallback');
 assert.deepEqual(active,baseline,'active adapted native viewport matches original native HTTP baseline');
 evidence.passed=true;
 console.log(JSON.stringify({passed:true,browser:evidence.browser,samples:samples.length,requests:requests.length,output}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;throw error;}
finally{await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));await browser?.close();await new Promise(resolve=>server.close(resolve));}
