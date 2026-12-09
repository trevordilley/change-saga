// Exact Go-generated font projections on a fixture-owned ephemeral host.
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
const requests = [], messages = [], samples = [];
const server = createServer((req, res) => {
  requests.push(req.url);
  const url = new URL(req.url, 'http://fixture.test');
  const file = fixture.files[url.pathname];
  if (!file) { res.writeHead(404); res.end('missing'); return; }
  res.setHeader('Content-Type', file.media_type);
  // Explicitly labeled native-server baseline only. Raw/adapted CSS fonts and
  // all wrapper/import/image/style responses remain genuinely headerless.
  if (url.pathname.startsWith('/_diagram/fonts/') || url.pathname.startsWith('/reference/pkg/fonts/')) {
    res.setHeader('Access-Control-Allow-Origin', '*');
  }
  res.end(Buffer.from(file.body, 'base64'));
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
  const page = await browser.newPage({viewport: {width: 800, height: 600}});
  page.on('console', message => messages.push(message.text()));
  for (const variant of ['raw', 'reference', 'embedded']) {
    const start = requests.length;
    const response = await page.goto(`${origin}/${variant}/pkg/index.html?exact=1#part`);
    assert.equal(response.headers()['access-control-allow-origin'], undefined);
    assert.equal(response.headers()['content-security-policy'], undefined);
    await page.waitForFunction(() => document.querySelector('iframe')?.contentWindow != null);
    const frame = page.frames().find(frame => frame.parentFrame() === page.mainFrame());
    await frame.waitForFunction(() => window.fixtureReady === true);
    const sample = await frame.evaluate(async () => {
      let loaded = false, error;
      try {
        loaded = (await document.fonts.load('24px "Opaque Fixture"', 'Measured native diagram')).length > 0;
      } catch (failure) { error = String(failure); }
      try {
        await document.fonts.load('18px "Change Saga Diagram"');
        await document.fonts.load('18px "Change Saga Code"');
      } catch {}
      await document.fonts.ready;
      const svg = document.querySelector('#diagram svg');
      const texts = [...svg.querySelectorAll('text')].map(element => ({
        text: element.textContent,
        length: element.getComputedTextLength(),
        box: {
          x: element.getBBox().x, y: element.getBBox().y,
          width: element.getBBox().width, height: element.getBBox().height,
        },
        font: getComputedStyle(element).fontFamily,
      }));
      let parentBlocked = false;
      try { parent.document.body.dataset.escape = 'yes'; }
      catch { parentBlocked = true; }
      return {
        loaded, error, origin: self.origin, path: location.pathname,
        search: location.search, hash: location.hash, base: document.baseURI,
        color: getComputedStyle(document.body).color,
        border: getComputedStyle(document.querySelector('#sample')).borderTopColor,
        background: getComputedStyle(document.body).backgroundImage,
        viewBox: svg.getAttribute('viewBox'), texts, parentBlocked,
      };
    });
    assert.equal(sample.origin, 'null');
    assert.equal(sample.parentBlocked, true);
    assert.equal(sample.path, `/${variant}/pkg/index.html`);
    assert.equal(sample.search, '?exact=1');
    assert.equal(sample.hash, '#part');
    assert.equal(sample.color, 'rgb(12, 34, 56)');
    assert.equal(sample.border, 'rgb(78, 90, 12)');
    assert.match(sample.background, new RegExp(`/${variant}/pkg/images/pixel.svg\\?image=1#pixel`));
    assert.equal(sample.loaded, variant !== 'raw',
      'raw URL must fail and data font succeed under opaque headerless hosting');
    if (variant === 'raw') assert.match(sample.error, /NetworkError/);
    if (variant === 'embedded') {
      assert(!requests.slice(start).some(path => path.includes('/fonts/')),
        'embedded HTML/SVG fonts must require no HTTP font request');
      const baseline = samples.find(sample => sample.variant === 'reference');
      assert.deepEqual(sample.texts, baseline.texts,
        'native regular and mono text metrics/geometry must match CORS-enabled native baseline');
      assert.equal(sample.viewBox, baseline.viewBox);
      await frame.locator('#diagram svg').screenshot({path: join(output, 'native-embedded-svg.png')});
      // Real generated native SVG in image mode: required fonts must survive the
      // passive image boundary. Canvas readback supplies actual pixel comparison.
      const pixels = await frame.evaluate(async ({native, adapted}) => {
        const raster = async data => {
          const image = new Image();
          image.src = 'data:image/svg+xml;base64,' + data;
          await image.decode();
          const canvas = document.createElement('canvas');
          canvas.width = 640; canvas.height = 240;
          const context = canvas.getContext('2d');
          context.drawImage(image, 0, 0, 640, 240);
          return [...context.getImageData(0, 0, 640, 240).data];
        };
        const raw = await raster(native), embedded = await raster(adapted);
        let differences = 0, ink = 0;
        for (let index = 0; index < raw.length; index += 4) {
          if (raw[index] !== embedded[index] || raw[index + 1] !== embedded[index + 1] ||
              raw[index + 2] !== embedded[index + 2] || raw[index + 3] !== embedded[index + 3]) differences++;
          if (embedded[index + 3] && embedded[index] + embedded[index + 1] + embedded[index + 2] < 500) ink++;
        }
        return {differences, ink};
      }, {native: fixture.native_svg, adapted: fixture.adapted_svg});
      assert(pixels.differences > 100, 'image-mode external fonts must differ from embedded actual fonts');
      assert(pixels.ink > 500, 'embedded SVG must retain visible text/geometry');
      sample.imageMode = pixels;
    }
    samples.push({variant, ...sample});
    assert.equal(await page.evaluate(() => document.body.dataset.escape), undefined);
  }
  const activeStart = requests.length;
  await page.goto(`${origin}/embedded/active/native.html?exact=1#part`);
  await page.waitForFunction(() => document.querySelector('iframe')?.contentWindow != null);
  const active = page.frames().find(frame => frame.parentFrame() === page.mainFrame());
  await active.waitForFunction(() => document.querySelector('svg text'));
  const activeSample = await active.evaluate(async () => {
    await document.fonts.load('18px "Change Saga Diagram"');
    await document.fonts.load('18px "Change Saga Code"');
    await document.fonts.ready;
    let parentBlocked=false;
    try { parent.document.body.dataset.escape='yes'; } catch { parentBlocked=true; }
    return {origin:self.origin,parentBlocked,base:document.baseURI,texts:[...document.querySelectorAll('svg text')].map(element => ({text:element.textContent,length:element.getComputedTextLength(),box:{x:element.getBBox().x,y:element.getBBox().y,width:element.getBBox().width,height:element.getBBox().height},font:getComputedStyle(element).fontFamily}))};
  });
  assert.equal(activeSample.origin,'null');
  assert.equal(activeSample.parentBlocked,true);
  assert.deepEqual(activeSample.texts,samples.find(sample=>sample.variant==='reference').texts,'typed adapted SVG document retains actual native font geometry');
  assert.equal(activeSample.base,`${origin}/embedded/pkg/diagrams/native.svg?exact=1#part`);
  assert(!requests.slice(activeStart).some(path=>path.includes('/fonts/')),'sealed SVG payload requires no headerless font CORS request');
  samples.push({variant:'typed-active-svg',...activeSample});
  for (const name of fixture.svg_layouts) {
    const geometry = () => {
      const box = element => {const r=element.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height};};
      return {svg:box(document.querySelector('svg')),shape:box(document.querySelector('rect'))};
    };
    await page.goto(`${origin}/reference/layout/${name}.svg`);
    const native = await page.evaluate(geometry);
    await page.goto(`${origin}/embedded/layout/${name}.html`);
    const isolated = page.frames().find(frame => frame.parentFrame() === page.mainFrame());
    await isolated.waitForFunction(() => document.querySelector('svg rect'));
    const wrapped = await isolated.evaluate(geometry);
    assert.deepEqual(wrapped,native,`isolated SVG ${name} preserves standalone viewport and authored geometry`);
    samples.push({variant:'svg-layout',name,native,wrapped});
  }
  assert(requests.some(path => path.includes('/styles/nested/base.css?exact=1')));
  assert(requests.some(path => path.includes('/common.css?second=1')));
  assert(requests.some(path => path.includes('/images/pixel.svg?image=1')));
  await writeFile(join(output, 'evidence.json'), JSON.stringify({
    scope: 'Installed Chromium only; fixture-owned headerless host; opaque wrappers and exact Go font projections. Native CORS baseline is explicitly labeled. Integrated passive envelope and full bundle remain separate acceptance work.',
    browser: browser.version(), samples, requests, messages,
  }, null, 2));
  console.log('static CSS headerless probe passed');
} finally {
  if (browser) await browser.close();
  await new Promise(resolve => server.close(resolve));
}
