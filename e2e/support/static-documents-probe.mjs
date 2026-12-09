// Bounded, standalone headerless probe of the EXACT Go-generated artifacts.
// Called by TestStaticDocumentsHeaderlessBrowser; no live app or global setup.
// STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE points to an already installed Playwright
// package.json. No dependency download/install or existing service is needed.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile, writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {join} from 'node:path';
import {createHash} from 'node:crypto';

const require = createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
let chromium;
try { ({chromium} = require('@playwright/test')); }
catch { ({chromium} = require('playwright')); }
const fixture = JSON.parse(await readFile(process.argv[2], 'utf8'));
const output = process.argv[3];
const files = new Map(Object.entries(fixture.files).map(([path, file]) => [decodeURIComponent(path), file]));
const requests = [], consoleMessages = [], samples = [];
const evidence = {scope:'Generated static document wrappers on an ephemeral headerless localhost host; Chromium only. No full native app, integrated bundle or universal security certification.', timestamp:new Date().toISOString(), artifacts:Object.entries(fixture.files).filter(([path])=>path.includes('_saga') || path.endsWith('.html')).map(([path,file])=>({path,sha256:createHash('sha256').update(Buffer.from(file.body,'base64')).digest('hex')})), samples, requests, consoleMessages};
const server = createServer((request, response) => {
  requests.push({url:request.url, method:request.method});
  if (request.url === '/host.html') {
    response.setHeader('Content-Type', 'text/html');
    response.end('<!doctype html><title>Trusted host</title><button id="open">Open isolated document</button>');
    return;
  }
  let key;
  try { key = decodeURIComponent(new URL(request.url, 'http://headerless.test').pathname); }
  catch { response.writeHead(400); response.end(); return; }
  const file = files.get(key);
  if (!file) { response.writeHead(404); response.end('missing'); return; }
  // Deliberately no CSP/ACAO or other isolation headers.
  response.setHeader('Content-Type', file.media_type);
  response.end(Buffer.from(file.body, 'base64'));
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const origin = `http://127.0.0.1:${server.address().port}`;
let browser;
try {
  const launch = {headless:true};
  if (process.env.STATIC_DOCUMENT_CHROMIUM_EXECUTABLE) launch.executablePath = process.env.STATIC_DOCUMENT_CHROMIUM_EXECUTABLE;
  browser = await chromium.launch(launch);
  evidence.browser = browser.version();
  const context = await browser.newContext({viewport:{width:1000,height:700}});
  const page = await context.newPage();
  page.on('console', message=>consoleMessages.push({type:message.type(),text:message.text()}));
  page.on('pageerror', error=>consoleMessages.push({type:'pageerror',text:String(error)}));
  const frameFor = async (page, flag='probeReady') => {
    await page.waitForFunction(()=>document.querySelector('iframe')?.contentWindow != null);
    const frame = page.frames().find(frame=>frame.parentFrame()===page.mainFrame());
    assert(frame, 'outer wrapper must create an iframe');
    await frame.waitForFunction(flag=>globalThis[flag]===true, flag, {timeout:7000});
    return frame;
  };
  const checkOuter = async page => {
    const outer = await page.evaluate(()=>({origin:self.origin,iframe:document.querySelector('iframe')?.getAttribute('sandbox'),escaped:document.body.dataset.escaped,malicious:window.maliciousRan,namespace:window.namespaceEscape,initializerEscape:window.initializerEscape,src:document.querySelector('iframe')?.src,href:location.href}));
    assert.equal(outer.origin, origin);
    assert.equal(outer.iframe, 'allow-scripts');
    assert.equal(outer.src, outer.href, 'sandbox uses the same real URL with query/hash');
    assert.equal(outer.escaped, undefined);
    assert.equal(outer.malicious, undefined);
    assert.equal(outer.namespace, undefined);
    assert.equal(outer.initializerEscape, undefined);
    return outer;
  };
  const checkProbe = async (frame, path, search, hash) => {
    await frame.waitForFunction(()=>window.probe?.fetchDenied===true);
    const probe = await frame.evaluate(()=>({...window.probe,classic:window.nativeClassic,childFrames:document.querySelectorAll('iframe').length}));
    assert.equal(probe.origin,'null');
    assert.equal(probe.path,path);
    assert.equal(probe.search,search);
    assert.equal(probe.hash,hash);
    assert.equal(probe.href,origin+path+search+hash);
    assert.equal(probe.baseAfterMutation,probe.base,'authored base mutation must be denied');
    for (const capability of ['parentDOM','parentStorage','topDOM','openerDOM','localStorage','sessionStorage','cookie','topNavigation','parentNavigation','indexedDB']) assert.equal(probe[capability],true, capability+' must be blocked');
    assert.equal(probe.childFrames,0,'inherited opaque wrappers install without another iframe');
    samples.push(probe);
    return probe;
  };
  for (const suffix of ['?sandbox=1&opaque=true#direct','?__sandbox=allow-same-origin#%3C/script%3E','?x=%E2%98%83#part']) {
    const url = origin+'/org/repo/pkg/index.html'+suffix;
    const response = await page.goto(url);
    assert.equal(response.status(),200);
    assert.equal(response.headers()['content-security-policy'],undefined);
    const frame = await frameFor(page);
    await checkOuter(page);
    const parsed = new URL(url);
    const probe = await checkProbe(frame,parsed.pathname,parsed.search,parsed.hash);
    assert.equal(probe.base,url);
    assert.equal(probe.classic,true,'relative classic script');
    await frame.locator('#picture').waitFor();
    await frame.waitForFunction(()=>document.querySelector('#picture').naturalWidth===1);
    assert.equal(await frame.evaluate(()=>getComputedStyle(document.body).color),'rgb(12, 34, 56)','relative stylesheet and nested CSS import');
    assert.match(await frame.evaluate(()=>getComputedStyle(document.body).backgroundImage),/\/org\/repo\/pkg\/assets\/image.png/);
  }
  let frame = page.frames().find(frame=>frame.parentFrame()===page.mainFrame());
  await frame.locator('#next').click();
  await frame.waitForURL('**/pages/two.html?mode=1#part');
  await frame.waitForFunction(()=>window.probeReady===true);
  await checkProbe(frame,'/org/repo/pkg/pages/two.html','?mode=1','#part');
  assert.equal(await frame.evaluate(()=>window.nativeClassic),true);
  await frame.waitForFunction(()=>document.querySelector('#picture').naturalWidth===1);
  await frame.locator('#back').click();
  await frame.waitForURL('**/index.html?return=1#back');
  await frame.waitForFunction(()=>window.probeReady===true);
  await checkProbe(frame,'/org/repo/pkg/index.html','?return=1','#back');

  await page.goto(origin+'/org/repo/pkg/pages/two.html?__sandbox=1#directNested');
  frame = await frameFor(page);
  await checkOuter(page);
  await checkProbe(frame,'/org/repo/pkg/pages/two.html','?__sandbox=1','#directNested');

  const exact = '/org/repo/pkg/pages/caf%C3%A9%20%23%3F%25%20literal%252e.html';
  await page.goto(origin+exact+'?exact=%252e#café');
  frame = await frameFor(page);
  await checkProbe(frame,exact,'?exact=%252e','#caf%C3%A9');
  assert.equal(await frame.locator('#unicode').textContent(),'café 😺 \\u2028 \\u2029');
  // Equivalent escaping still selects the same filename once; location retains
  // the actual request spelling rather than rewriting the browser's address.
  const lowerEscapes = exact.replaceAll('%C3','%c3').replaceAll('%A9','%a9');
  await page.goto(origin+lowerEscapes+'?lower=1#literal%252e');
  frame = await frameFor(page);
  await checkProbe(frame,lowerEscapes,'?lower=1','#literal%252e');

  await page.goto(origin+'/org/repo/pkg/malicious.html?escape=1#payload');
  frame = await frameFor(page);
  await checkOuter(page);
  await checkProbe(frame,'/org/repo/pkg/malicious.html','?escape=1','#payload');
  assert.equal(await frame.evaluate(()=>window.maliciousRan),true,'malicious source executes only inside sandbox');
  assert.equal(await frame.evaluate(()=>window.initializerEscape),undefined);
  assert.match(await frame.locator('#malicious').textContent(),/😺/);

  await page.goto(origin+'/org/repo/pkg/encoded.html');
  frame = await frameFor(page);
  assert.equal(await frame.locator('#encoded').textContent(),'café','native charset is decoded from owned bytes');
  await page.goto(origin+'/org/repo/pkg/utf16.html');
  frame = await frameFor(page);
  assert.equal(await frame.locator('#encoded').textContent(),'café 😺','native UTF-16 BOM is decoded from owned bytes');

  await page.goto(origin+'/org/repo/active/vector.html?svg=1#rect');
  frame = await frameFor(page,'svgWorked');
  await checkOuter(page);
  const svg = await frame.evaluate(()=>({origin:self.origin,blocked:svgParentBlocked,base:document.baseURI,path:location.pathname,width:document.querySelector('svg').getBoundingClientRect().width,height:document.querySelector('svg').getBoundingClientRect().height,fill:getComputedStyle(document.querySelector('#svgRect')).fill}));
  assert.equal(svg.origin,'null');assert.equal(svg.blocked,true);
  assert.equal(svg.path,'/org/repo/active/vector.html');
  assert.equal(svg.base,origin+'/org/repo/pkg/assets/original.svg?svg=1#rect');
  assert.equal(svg.width,80);assert.equal(svg.height,40);assert.equal(svg.fill,'rgb(18, 52, 86)');
  samples.push(svg);
  await page.screenshot({path:join(output,'active-svg.png')});

  // A trusted opener must remain inaccessible from the authored popup frame.
  await page.goto(origin+'/host.html');
  await page.locator('#open').evaluate((button,url)=>button.onclick=()=>window.open(url),origin+'/org/repo/pkg/index.html?popup=1#open');
  const [popup] = await Promise.all([page.waitForEvent('popup'),page.locator('#open').click()]);
  frame = await frameFor(popup);
  assert.equal(await popup.evaluate(()=>opener!==null),true);
  await checkOuter(popup);
  await checkProbe(frame,'/org/repo/pkg/index.html','?popup=1','#open');
  assert.equal(page.url(),origin+'/host.html');
  assert.equal(await page.evaluate(()=>document.body.dataset.escaped),undefined);
  await popup.close();

  // Opening JavaScript directly displays inert assignment/source. It never
  // installs authored content, even when the initializer is manually executed.
  await page.goto(origin+fixture.initializer+'?direct=1#inert');
  assert.equal(await page.evaluate(()=>window.maliciousRan),undefined);
  assert.equal(await page.evaluate(()=>window.initializerEscape),undefined);
  assert.match(await page.locator('body').textContent(),/^globalThis\.__changeSagaStaticDocuments = /);
  await page.goto(origin+'/host.html');
  await page.addScriptTag({url:origin+fixture.initializer});
  assert.equal(await page.evaluate(()=>typeof window.__changeSagaStaticDocuments),'object');
  assert.equal(await page.evaluate(()=>window.maliciousRan),undefined);
  assert.equal(await page.evaluate(()=>window.initializerEscape),undefined);

  await page.waitForTimeout(150);
  assert.deepEqual(requests.filter(request=>request.url.startsWith('/denied/')),[],'forms/connect/object/top navigation must make no server request');
  assert.deepEqual(requests.filter(request=>/\/pkg\/(payload|wrapper)\.js/.test(request.url)),[],'authored names cannot replace trusted scripts');
  assert(requests.filter(request=>request.url.includes('.initializer.js')).length>=10,'nested wrappers load classic initializer');
  assert(consoleMessages.some(message=>message.text.includes('connect-src')),'observed connect policy denial');
  assert(consoleMessages.some(message=>message.text.includes('object-src')),'observed object policy denial');
  assert(consoleMessages.some(message=>/form-action|form submission/.test(message.text)),'observed form denial');
  evidence.passed = true;
  console.log(JSON.stringify({passed:true,browser:evidence.browser,samples:samples.length,requests:requests.length,output}));
} catch (error) {
  evidence.passed = false;
  evidence.failure = error.stack;
  throw error;
} finally {
  await writeFile(join(output,'browser-evidence.json'),JSON.stringify(evidence,null,2));
  await browser?.close();
  await new Promise(resolve=>server.close(resolve));
}
