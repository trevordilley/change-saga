// Actual selected native package receipts, copied at exact URLs on a headerless
// fixture-owned host. No CORS/CSP headers, live app or dependency installation.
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
const requests = [], messages = [];
const server = createServer((request, response) => {
  requests.push(request.url);
  const pathname = new URL(request.url, 'http://fixture.test').pathname;
  const file = fixture.files[pathname];
  if (!file) { response.writeHead(404); response.end('missing'); return; }
  response.setHeader('Content-Type', file.media_type);
  response.end(Buffer.from(file.body, 'base64'));
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const origin = `http://127.0.0.1:${server.address().port}`;
let browser;
try {
  const launch = {headless: true};
  if (process.env.STATIC_DOCUMENT_CHROMIUM_EXECUTABLE) {
    launch.executablePath = process.env.STATIC_DOCUMENT_CHROMIUM_EXECUTABLE;
  }
  browser = await chromium.launch(launch);
  const page = await browser.newPage({viewport: {width: 800, height: 500}});
  page.on('console', message => messages.push(message.text()));
  const response = await page.goto(origin + fixture.entry + '?native=1#exact');
  assert.equal(response.status(), 200);
  assert.equal(response.headers()['access-control-allow-origin'], undefined);
  assert.equal(response.headers()['content-security-policy'], undefined);
  assert(!fixture.entry.endsWith('.html'), 'actual native entry must be extensionless');
  await page.waitForFunction(() => document.querySelector('iframe')?.contentWindow != null);
  const frame = page.frames().find(frame => frame.parentFrame() === page.mainFrame());
  await frame.waitForFunction(() => window.nativeEntryReady === true);
  const sample = await frame.evaluate(async () => {
    const loaded = await document.fonts.load('24px "Opaque Fixture"', 'Measured native diagram');
    await document.fonts.ready;
    let parentBlocked = false;
    try { parent.document.body.dataset.escape = 'yes'; }
    catch { parentBlocked = true; }
    return {
      origin: self.origin, path: location.pathname, base: document.baseURI,
      search: location.search, hash: location.hash, parentBlocked,
      fonts: loaded.length, color: getComputedStyle(document.querySelector('#sample')).color,
      text: document.querySelector('#sample').textContent,
    };
  });
  assert.equal(sample.origin, 'null');
  assert.equal(sample.parentBlocked, true);
  assert.equal(sample.path, fixture.entry);
  assert.equal(sample.base, origin + fixture.entry + '?native=1#exact');
  assert.equal(sample.search, '?native=1');
  assert.equal(sample.hash, '#exact');
  assert.equal(sample.fonts, 1);
  assert.equal(sample.color, 'rgb(12, 34, 56)');
  assert.equal(sample.text, 'Measured native diagram');
  assert.equal(await page.evaluate(() => document.body.dataset.escape), undefined);
  assert(requests.some(path => path.includes('/styles/nested/colors.css?condition=1')));
  assert(!requests.some(path => path.includes('/fonts/')), 'data font must require no HTTP font/CORS');
  await frame.locator('#sample').screenshot({path: join(output, 'extensionless-native-font.png')});
  await writeFile(join(output, 'evidence.json'), JSON.stringify({
    scope: 'Installed Chromium; actual selected complete native inventory, extensionless package HTML at its unchanged native URL, copied CSS font projection, headerless opaque wrapper. Shared caller/full bundle acceptance remains separate.',
    browser: browser.version(), sample, requests, messages,
  }, null, 2));
  console.log('actual native extensionless font probe passed');
} finally {
  if (browser) await browser.close();
  await new Promise(resolve => server.close(resolve));
}
