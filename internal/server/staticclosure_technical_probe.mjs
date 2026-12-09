import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,stat,writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {resolve,join,extname,sep} from 'node:path';
const require=createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE),{chromium}=require('playwright');
const root=resolve(process.argv[2]),output=process.argv[3],prefix='/published/';
const evidence={requests:[],errors:[],httpFailures:[],checks:[]};
const types={'.html':'text/html','.js':'text/javascript','.css':'text/css','.json':'application/json','.svg':'image/svg+xml','.ttf':'font/ttf'};
const server=createServer(async(req,res)=>{evidence.requests.push(req.url);try{const path=decodeURIComponent(new URL(req.url,'http://fixture.test').pathname);assert(path.startsWith(prefix));let file=resolve(root,path.slice(prefix.length));assert(file===root||file.startsWith(root+sep));if((await stat(file)).isDirectory())file=join(file,'index.html');const body=await readFile(file);res.setHeader('Content-Type',types[extname(file)]||'application/octet-stream');res.end(body)}catch{res.writeHead(404);res.end('missing standalone file')}});
let browser,browserServer,page;
async function bounded(p,ms){let timer;try{return await Promise.race([p,new Promise((_,reject)=>timer=setTimeout(()=>reject(new Error('cleanup timeout')),ms))]);}finally{clearTimeout(timer)}}
const watchdog=setTimeout(()=>{console.error('technical focus browser timeout');void browserServer?.kill().catch(()=>{});server.closeAllConnections();server.close();setTimeout(()=>process.exit(1),1000)},60000);
try{
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));const origin='http://127.0.0.1:'+server.address().port;
 browserServer=await chromium.launchServer({headless:true,executablePath:process.env.STATIC_DOCUMENT_CHROME||'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',timeout:15000});browser=await chromium.connect(browserServer.wsEndpoint(),{timeout:15000});evidence.browser=browser.version();evidence.phase='creating native browser page';page=await bounded(browser.newPage(),15000);evidence.phase='reading standalone native pages';page.setDefaultTimeout(15000);page.on('pageerror',e=>evidence.errors.push(e.stack));page.on('response',r=>{if(r.status()>=400&&new URL(r.url()).pathname!=='/favicon.ico')evidence.httpFailures.push({url:r.url(),status:r.status()})});
 await page.goto(origin+prefix+'technical/whiteboards/architecture?focus=second#native-focus');
 await page.waitForFunction(()=>document.querySelector('[data-whiteboard-view]')?.dataset.whiteboardFocused==='second');
 assert.equal(new URL(page.url()).searchParams.get('focus'),'second');assert.equal(new URL(page.url()).hash,'#native-focus');
 evidence.checks.push('actual native whiteboard selected second appearance from original prefixed URL');
 evidence.lookup=await page.evaluate(async()=>{
  const config=__changeSagaStaticRequests,transport=ChangeSagaStaticRequests;
  const exact=transport.resolvePreparedRequest({path:'/technical/whiteboards/architecture?focus=second&content_digest='+encodeURIComponent(config.entries.find(e=>e.request.path==='/technical/whiteboards/architecture'&&e.request.query?.focus?.[0]==='second'&&e.request.representation==='native-full').request.query.content_digest[0]),representation:'native-full'});
  if(exact.mappedRequest.query.focus?.[0]!=='second')throw new Error('captured exact focused owner lost');
  const fallback=transport.resolvePreparedRequest({path:'/technical/whiteboards/architecture?focus=never-captured',representation:'native-hx-replacement-shell'});
  if(fallback.mappedRequest.query.focus||!fallback.logicalURL.includes('focus=never-captured')||!fallback.logicalRequest.path.includes('focus=never-captured')||fallback.key!==fallback.entry.key)throw new Error('fallback lost original query or actual resolved shell key');
  const response=await transport.preparedFetch({path:'/technical/whiteboards/architecture?focus=never-captured',representation:'native-hx-replacement-shell'});if(response.status!==200)throw new Error('fallback HX body missing');
  return {exact:exact.key,fallback:fallback.key,logicalURL:fallback.logicalURL};
 });
 evidence.checks.push('exact focused owner wins; missing focus maps existing HX shell while retaining original query and actual selected key');
 await page.evaluate(async()=>{await document.fonts.load('16px "Change Saga Diagram"');await document.fonts.ready});
 evidence.fonts=await page.evaluate(()=>({faces:[...document.fonts].map(f=>({family:f.family,status:f.status})),css:[...document.querySelectorAll('link[rel=stylesheet]')].filter(l=>l.href.endsWith('/app.css')).map(l=>({href:l.href,integrity:l.integrity,loaded:!!l.sheet,fontURLs:[...l.sheet.cssRules].filter(r=>r.type===CSSRule.FONT_FACE_RULE).map(r=>r.style.getPropertyValue('src').slice(0,64))})),delivery:__changeSagaStaticNavigation.resources.find(r=>r.path===new URL([...document.querySelectorAll('link[rel=stylesheet]')].find(l=>l.href.endsWith('/app.css')).href).pathname)}));
 assert(evidence.fonts.faces.some(f=>f.family.includes('Change Saga Diagram')&&f.status==='loaded'));
 assert.equal(evidence.fonts.css.length,1);assert(evidence.fonts.css[0].loaded);assert(evidence.fonts.css[0].fontURLs.some(src=>src.includes('data:font/ttf;base64,')));assert.equal(evidence.fonts.css[0].integrity,'sha256-'+Buffer.from(evidence.fonts.delivery.output.slice(7),'hex').toString('base64'));assert.deepEqual(evidence.httpFailures,[]);
 evidence.checks.push('actual delivered app.css loaded with its derived SRI and embedded font bytes; native diagram font loaded on source-free host');
 assert.equal(await page.locator('[data-saga-static-error]').count(),0);assert.deepEqual(evidence.errors,[]);evidence.implicitBrowserRequests=evidence.requests.filter(r=>r==='/favicon.ico');assert(evidence.requests.filter(r=>r!=='/favicon.ico').every(r=>r.startsWith(prefix)));await page.screenshot({path:join(output,'static-technical-focus.png'),fullPage:true});evidence.passed=true;console.log(JSON.stringify({passed:true,browser:evidence.browser,checks:evidence.checks}));
}catch(error){evidence.passed=false;evidence.failure=error.stack;if(page){evidence.page=await page.evaluate(()=>({url:location.href,title:document.title,errors:[...document.querySelectorAll('[role="alert"],[data-saga-static-error]')].map(n=>n.textContent),boards:[...document.querySelectorAll('[data-whiteboard-view]')].map(n=>({id:n.dataset.whiteboardId,focused:n.dataset.whiteboardFocused,ready:n.dataset.whiteboardReady,paths:[...n.querySelectorAll('[data-instance-path]')].map(n=>n.dataset.instancePath)}))})).catch(()=>null);await page.screenshot({path:join(output,'static-technical-focus-debug.png'),fullPage:true}).catch(()=>{});}throw error}
finally{await writeFile(join(output,'static-technical-focus-evidence.json'),JSON.stringify(evidence,null,2));await bounded(browser?.close(),5000).catch(()=>{});if(browserServer)await bounded(browserServer.close(),5000).catch(()=>bounded(browserServer.kill(),5000));server.closeAllConnections();await bounded(new Promise(resolve=>server.close(resolve)),5000);clearTimeout(watchdog)}
