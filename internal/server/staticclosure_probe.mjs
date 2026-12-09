import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,stat,writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {resolve,join,extname,sep} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
const {chromium}=require('playwright');
const root=resolve(process.argv[2]),out=process.argv[3],mode=process.argv[4]||'files',prefix='/published/';
const evidence={scope:'Actual native closure on a headerless static host after both Saga/source roots were removed',requests:[],failures:[],checks:[]};
const types={'.html':'text/html','.js':'text/javascript','.css':'text/css','.json':'application/json','.svg':'image/svg+xml','.ttf':'font/ttf','.png':'image/png'};
const server=createServer(async(req,res)=>{
 evidence.requests.push(req.url);
 try{const path=decodeURIComponent(new URL(req.url,'http://fixture.test').pathname);assert(path.startsWith(prefix));let file=resolve(root,path.slice(prefix.length));assert(file===root||file.startsWith(root+sep));if((await stat(file)).isDirectory())file=join(file,'index.html');const bytes=await readFile(file);res.setHeader('Content-Type',types[extname(file)]||'application/octet-stream');res.end(bytes)}catch{res.writeHead(404);res.end('Missing standalone artifact')}
});
let browser,browserServer;
async function bounded(p,ms){let timer;try{return await Promise.race([p,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error('bounded cleanup timeout')),ms))]);}finally{clearTimeout(timer)}}
const watchdog=setTimeout(()=>{console.error('closure browser watchdog '+evidence.phase);void browserServer?.kill().catch(()=>{});server.closeAllConnections();server.close();setTimeout(()=>process.exit(1),1000)},90000);
try{
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));const origin='http://127.0.0.1:'+server.address().port;
 browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});evidence.browser=browser.version();
 const page=await browser.newPage();page.setDefaultTimeout(15000);
 page.on('pageerror',e=>evidence.failures.push(e.stack));
 await page.route('**/*',route=>{const u=new URL(route.request().url());if(u.protocol==='http:'&&u.origin!==origin){evidence.failures.push('Unexpected external runtime request '+u);return route.abort()}return route.continue()});
 evidence.phase='native direct code entry';await page.goto(origin+prefix+'reviews/pr-7?view=code&file=large.txt#closure');
 await page.locator('[data-page-root]').waitFor();await page.waitForFunction(()=>!!document.querySelector('[data-file-diff-loaded]'));
 assert.equal(new URL(page.url()).hash,'#closure');assert.equal(await page.locator('[data-saga-static-error]').count(),0);
 evidence.checks.push('native direct navigation query/hash and actual lazy code hydration');
 evidence.phase='all native lazy payloads';
 evidence.lazy=await page.evaluate(async mode=>{
  const entries=__changeSagaStaticRequests.entries;
  const results=[];const bodies=new Map();
  // Walk exact captured lazy requests, including hidden inspector panels and
  // late cursor/offset windows. Actual preparedFetch performs native lookup and
  // concrete static HTTP object reads; no synthetic endpoint server exists.
  for(const entry of entries.filter(e=>['native-async','read-only-core','code-inspector-html','json'].includes(e.request.representation))){
   const response=await ChangeSagaStaticRequests.preparedFetch(entry.request);if(response.status!==entry.response.status)throw new Error('native status '+entry.key);
   const bytes=await response.arrayBuffer();const digest='sha256:'+Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',bytes)),n=>n.toString(16).padStart(2,'0')).join('');
   if(digest!==entry.descriptor.output)throw new Error('native digest '+entry.key);
   const text=new TextDecoder().decode(bytes);bodies.set(entry.key,text);results.push({key:entry.key,digest});
  }
  const itemChains={};
  const filesFirst=entries.find(e=>e.request.path==='/api/code'&&!e.request.query?.file?.length&&!e.request.query?.target?.length&&!e.request.query?.cursor?.length&&!e.request.query?.ref?.length&&!e.request.query?.view?.length);
  if(mode==='files'&&!filesFirst)throw new Error('file catalog first page missing');
  let fileEntry=filesFirst,filePages=0;const fileNames=[];const fileSeen=new Set();
  while(mode==='files'&&fileEntry){if(fileSeen.has(fileEntry.key))throw new Error('file cursor cycle');fileSeen.add(fileEntry.key);const body=bodies.get(fileEntry.key);if(body===undefined)throw new Error('file catalog lazy page omitted');const doc=new DOMParser().parseFromString(body,'text/html');fileNames.push(...[...doc.querySelectorAll('[data-tree-path]')].map(n=>n.dataset.treePath).filter(n=>n.startsWith('tree/f')));filePages++;const next=fileEntry.response.headers.find(h=>h.name==='X-Change-Saga-Next-Cursor')?.value;fileEntry=next?entries.find(e=>e.request.path==='/api/code'&&e.request.query?.cursor?.[0]===next&&!e.request.query?.file?.length&&!e.request.query?.target?.length):null;if(next&&!fileEntry)throw new Error('late file catalog omitted')}
  if(mode==='files'&&JSON.stringify(fileNames)!==JSON.stringify(Array.from({length:205},(_,i)=>'tree/f'+String(i).padStart(3,'0')+'.txt')))throw new Error('file cursor reconstruction '+fileNames.length);

  for(const entry of entries.filter(e=>e.request.path.endsWith('/item-diffs'))){const target=entry.request.query?.target[0];(itemChains[target]||=[]).push(Number(entry.request.query.offset?.[0]||0))}
  for(const offsets of Object.values(itemChains)){offsets.sort((a,b)=>a-b);if(mode==='items'&&offsets.length<2)throw new Error('independent item chain omitted')}
  const first=entries.find(e=>e.request.path==='/api/file-diff'&&e.request.query?.file?.[0]==='large.txt'&&!e.request.query?.cursor?.length);
  if(!first)throw new Error('large code first page missing');
  let entry=first,pages=0;const rows=[];const visited=new Set();
  while(entry){if(visited.has(entry.key))throw new Error('cursor cycle');visited.add(entry.key);const body=bodies.get(entry.key);if(body===undefined)throw new Error('lazy page not read');
   // Recover actual source row labels in order from each native page. Each row
   // appears once in the source cell; the final expected sequence is authored.
   const doc=new DOMParser().parseFromString(body,'text/html');const labels=doc.body.textContent.match(/native row \d{3}/g)||[];rows.push(...labels);pages++;
   const next=entry.response.headers.find(h=>h.name==='X-Change-Saga-Next-Cursor')?.value;
   entry=next?entries.find(e=>e.request.path===first.request.path&&e.request.query?.file?.[0]==='large.txt'&&e.request.query?.cursor?.[0]===next):null;if(next&&!entry)throw new Error('late cursor omitted');
  }
  const expected=Array.from({length:430},(_,i)=>'native row '+String(i).padStart(3,'0'));
  if(JSON.stringify(rows)!==JSON.stringify(expected))throw new Error('cursor reconstruction order/count '+rows.length);
  return {reads:results.length,itemChains,codePages:pages,sourceRows:rows.length,filePages,sourceFiles:fileNames.length,tail:rows.slice(-3)};
 },mode);
 assert.equal(Object.keys(evidence.lazy.itemChains).length,2);assert.equal(evidence.lazy.sourceRows,430);assert(evidence.lazy.codePages>=3);
 evidence.checks.push(mode==='items'?'all native lazy payloads, two independent multi-page item offset chains and complete430-row cursor order':'all native lazy payloads with exact digests/status, complete205-file and430-row cursor order');
 if(mode==='items'){evidence.phase='native item drawer';await page.goto(origin+prefix+'reviews/pr-7');await page.locator('[data-page-root]').waitFor();
 const thumbnail=page.locator('[data-slide-thumbnail]:visible').first();if(await thumbnail.count())await thumbnail.click();const menu=page.locator('[data-landmark-menu-toggle]:visible').first();if(await menu.count())await menu.click();const opener=page.locator('[data-open-diffs]:visible').first();await opener.click();await page.waitForFunction(()=>document.querySelector('.diff-drawer.open [data-review-more-diffs]'));
 let clicks=0;while(await page.locator('.diff-drawer.open [data-review-more-diffs] .review-more-diffs').count()){assert(clicks++<5);const more=page.locator('.diff-drawer.open [data-review-more-diffs] .review-more-diffs').first();const href=await more.locator('..').getAttribute('data-review-item-diffs-href');await more.click();await page.waitForFunction(old=>![...document.querySelectorAll('.diff-drawer.open [data-review-more-diffs]')].some(n=>n.dataset.reviewItemDiffsHref===old),href)}
 evidence.itemDrawerContinuationClicks=clicks;assert(clicks>=1);evidence.checks.push('actual native review Item drawer and all more-code controls');}
 assert.deepEqual(evidence.failures,[]);assert(evidence.requests.every(raw=>raw.startsWith(prefix)));
 await page.screenshot({path:join(out,'static-closure-native-lazy-reading.png'),fullPage:true});evidence.passed=true;
 console.log(JSON.stringify({passed:true,browser:evidence.browser,...evidence.lazy,drawerClicks:evidence.itemDrawerContinuationClicks||0,checks:evidence.checks}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;throw error}
finally{
 evidence.phase='cleanup';await writeFile(join(out,'static-closure-browser-evidence.json'),JSON.stringify(evidence,null,2));
 await bounded(browser?.close(),5000).catch(()=>{});if(browserServer)await bounded(browserServer.close(),5000).catch(()=>bounded(browserServer.kill(),5000));server.closeAllConnections();await bounded(new Promise(resolve=>server.close(resolve)),5000);clearTimeout(watchdog);
}
