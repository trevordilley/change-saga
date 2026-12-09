// Exact native directory DOM/function and generated adapter, served without
// Change Saga, rewrite rules or custom host headers. No dependency installation.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile, writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {join} from 'node:path';
const require = createRequire(process.env.STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE);
let chromium;
try { ({chromium} = require('@playwright/test')); }
catch { ({chromium} = require('playwright')); }
const fixture = JSON.parse(await readFile(process.argv[2], 'utf8'));
const output = process.argv[3];
const requests = [], samples = [], errors = [];
const prefix = '/org/repo/';
// The host only serves concrete files. This small fixture bootstrap supplies
// the logical URL to the adapter, the same explicit seam the later production
// route/bootstrap Task must call; no server chooses HTML by query values.
const documents = new Map(), files = new Map();
for (const [key,native] of Object.entries(fixture.pages)) {
  const file = prefix + 'objects/directory-' + documents.size + '.html';
  documents.set(key,file);
  files.set(file,{native,logicalPath:key.split('?')[0]});
}
function fileFor(logical) {
  const url = new URL(logical,'http://fixture.invalid');
  const group = url.searchParams.get('group');
  const key = url.pathname + (group && group !== 'all' ? '?group=' + encodeURIComponent(group) : url.searchParams.get('details') === 'all' ? '?details=all' : '');
  assert(documents.has(key),'finite native variant missing: '+key);
  return documents.get(key) + url.search;
}
const server = createServer((request, response) => {
  requests.push(request.url);
  const url = new URL(request.url, 'http://fixture.invalid');
  if (url.pathname === prefix + 'adapter.js') { response.setHeader('Content-Type', 'text/javascript'); response.end(fixture.script); return; }
  if (url.pathname === prefix + 'bindings.js') { response.setHeader('Content-Type', 'text/javascript'); response.end(fixture.bindings); return; }
  const file = files.get(url.pathname);
  if (!file) { response.writeHead(404); response.end('unprepared'); return; }
  response.setHeader('Content-Type', 'text/html; charset=utf-8');
  response.end('<!doctype html><title>Native directory</title><main id="page">' + file.native + '</main><script src="' + prefix + 'adapter.js"></script><script src="' + prefix + 'bindings.js"></script><script>const root=document.getElementById("page"),logicalURL=' + JSON.stringify(file.logicalPath) + '+location.search;history.replaceState({},"",' + JSON.stringify(prefix) + '+logicalURL.slice(1));nativeDirectoryPrepare(root);SagaStaticDirectories.activate({root,logicalURL,representation:"read-only-core"});window.ready=true;</script>');
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const origin = `http://127.0.0.1:${server.address().port}`;
let browser;
try {
  const launch = {headless:true};
  if (process.env.STATIC_DOCUMENT_CHROMIUM_EXECUTABLE) launch.executablePath = process.env.STATIC_DOCUMENT_CHROMIUM_EXECUTABLE;
  browser = await chromium.launch(launch);
  const page = await browser.newPage();
  page.on('pageerror', error => errors.push(String(error)));
  const visibleKeys = () => page.evaluate(() => [...document.querySelectorAll('[data-directory-row],[data-deprecation-result]')].filter(row => !row.hidden).map(row => row.dataset.directoryRow || row.dataset.deprecationResult));
  for (const expected of fixture.cases) {
    await page.goto(origin + fileFor(expected.url));
    await page.waitForFunction(() => window.ready);
    const keys = await visibleKeys();
    assert.deepEqual(keys, expected.keys, expected.url);
    if (expected.url.startsWith('/reviews')) {
      const linked = await page.evaluate(() => [...document.querySelectorAll('[data-directory-linked]')].filter(row=>!row.hidden).map(row=>row.dataset.directoryLinked));
      assert.deepEqual(linked,keys,'native linked review details follow rows');
    }
    if (expected.caption) assert.equal(await page.locator('[data-directory-caption]').textContent(), expected.caption, expected.url);
    samples.push({url:expected.url, shown:keys.length});
  }
  await page.goto(origin + fileFor('/terms'));
  await page.waitForFunction(() => window.ready);
  const before = requests.length;
  await page.locator('[data-directory-filter]').fill('café');
  assert.equal((await visibleKeys()).length,150);
  assert.equal(new URL(page.url()).searchParams.get('q'),'café');
  await page.locator('[data-directory-filter]').fill('no such term');
  assert.equal((await visibleKeys()).length,0);
  await page.goBack();
  await page.waitForFunction(() => document.querySelector('[data-directory-filter]').value === 'café');
  assert.equal((await visibleKeys()).length,150);
  await page.goForward();
  await page.waitForFunction(() => document.querySelector('[data-directory-filter]').value === 'no such term');
  assert.equal((await visibleKeys()).length,0);
  await page.locator('.directory-filter-clear').click();
  assert.equal((await visibleKeys()).length,152,'clearing restores all rows beyond native initial limits');
  assert.equal(requests.length,before,'local search/history must not fetch backend data');
  await page.goto(origin + fileFor('/deprecations?page=%2Ffeatures%2Fcheckout'));
  await page.waitForFunction(() => window.ready);
  const deprecationRequests = requests.length;
  assert.equal((await visibleKeys()).length,0);
  await page.locator('[data-deprecation-page-clear]').click();
  assert.equal((await visibleKeys()).length,55);
  assert.equal(requests.length,deprecationRequests,'clearing page filter uses complete native rows');
  await page.goto(origin + fileFor('/features'));
  await page.waitForFunction(() => window.ready);
  await page.locator('[data-directory-filter]').fill('Billing');
  await page.locator('[data-directory-filter]').fill('Archived');
  const grouping = await page.locator('[data-feature-group-control] a').evaluateAll(links => links.map(link=>link.getAttribute('href')));
  assert(grouping.every(href=>href.startsWith(prefix+'features?') && new URL(href,origin).searchParams.get('q')==='Archived'),'group controls retain latest query with prefix once');
  await page.goto(origin + fileFor('/features?group=theme&q=Archived'));
  await page.waitForFunction(() => window.ready);
  assert.equal(await page.locator('[data-directory-filter]').inputValue(),'Archived');
  await page.goto(origin + fileFor('/terms'));
  await page.waitForFunction(() => window.ready);
  const mapping = await page.evaluate(() => {
    const resolve = SagaStaticDirectories.resolveRequest;
    const out = {mapped:resolve('/features?group=persona&q=café&archived=show','read-only-core'), untouched:resolve('/terms/charge?q=do-not-drop','read-only-core')};
    out.typed = SagaStaticDirectories.mapLogicalRequest(Object.freeze({path:'/features',query:Object.freeze({group:['persona'],q:['café','ignored'],archived:['show'],view:['code'],file:['a/é.go','ignored']}),representation:'read-only-core',hxBoosted:true}));
    for (const [name,url,rep] of [['unknown','/terms?invented=x','read-only-core'],['group','/features?group=future','read-only-core'],['details','/terms?details=all','read-only-core'],['offset','/deprecations?offset=50','read-only-core']]) {
      try { resolve(url,rep); out[name]=false; } catch { out[name]=true; }
    }
    return out;
  });
  assert.equal(mapping.mapped,'/features?group=persona');
  assert.equal(mapping.untouched,'/terms/charge?q=do-not-drop');
  assert.deepEqual(mapping.typed,{path:'/features',query:{group:['persona'],view:['code'],file:['a/é.go','ignored']},representation:'read-only-core',hxBoosted:true});
  for (const key of ['unknown','group','details','offset']) assert.equal(mapping[key],true,key);
  assert.deepEqual(errors,[]);
  await writeFile(join(output,'browser-evidence.json'),JSON.stringify({browser:browser.version(),scope:'Concrete native HTML files and exact native filter with thin fixture logical-URL bootstrap on headerless HTTP. Server does not choose content by query. No production bundle/entry/navigation transport certification.',samples,requests,mapping,errors},null,2));
  console.log(`PASS ${samples.length} native parity samples; local search/history/clear and strict variant mapping; ${requests.length} bounded fixture requests`);
} finally {
  await browser?.close();
  await new Promise(resolve => server.close(resolve));
}
