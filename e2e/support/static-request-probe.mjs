// Bounded Chromium probe of exact Go-emitted transport artifacts. No live app,
// installed services, route rewrites or response-header assistance are used.
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile,writeFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {join} from 'node:path';
const require=createRequire(process.env.STATIC_REQUEST_PLAYWRIGHT_PACKAGE);
let chromium;
try {({chromium}=require('@playwright/test'));} catch {({chromium}=require('playwright'));}
const fixture=JSON.parse(await readFile(process.argv[2],'utf8'));
const output=process.argv[3], requests=[], samples=[], modes=new Map();
const server=createServer((req,res)=>{
  requests.push({url:req.url,method:req.method,headers:req.headers});
  if(req.url==='/host.html') {res.setHeader('Content-Type','text/html');res.end('<!doctype html><title>Static transport fixture</title>');return;}
  if(req.url==='/live-probe?value=1') {res.end(req.headers['x-live-probe']||'missing');return;}
  const file=fixture.files[req.url], mode=modes.get(req.url)||{};
  const respond=()=>{
    res.statusCode=mode.status||(file?200:404);
    // Intentionally headerless objects: native MIME/status/pagination must
    // come from the manifest envelope, never the host's generic file response.
    res.end(mode.body??(file?Buffer.from(file.body,'base64'):Buffer.from('missing object')));
  };
  if(mode.delay)setTimeout(respond,mode.delay);else respond();
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const origin=`http://127.0.0.1:${server.address().port}`;
let browser;
try {
  browser=await chromium.launch({headless:true,...(process.env.STATIC_REQUEST_CHROMIUM_EXECUTABLE?{executablePath:process.env.STATIC_REQUEST_CHROMIUM_EXECUTABLE}:{})});
  const page=await browser.newPage();
  const errors=[];page.on('pageerror',e=>errors.push(String(e)));
  await page.goto(origin+'/host.html');
  // Loading exact emitted scripts as source text isolates the network assertion
  // to preparedFetch reads, independent of fixture runner/script loading.
  await page.addScriptTag({content:Buffer.from(fixture.files[fixture.initializer].body,'base64').toString()});
  await page.addScriptTag({content:Buffer.from(fixture.files[fixture.bootstrap].body,'base64').toString()});
  await page.evaluate(f=>{globalThis.fixture=f;globalThis.api=ChangeSagaStaticRequests;globalThis.fetch=()=>{throw Error('fetch was overwritten after bootstrap');};},fixture);
  const narrative=fixture.config.entries.find(e=>JSON.parse(e.selector).Kind==='narrative');
  const logical=e=>({path:e.request.path,query:e.request.query||{},representation:e.request.representation});
  const successful=await page.evaluate(async request=>{
    const resolved=api.resolvePreparedRequest(request), response=await api.preparedFetch(request), clone=response.clone();
    return {kind:resolved.kind,key:resolved.key,url:response.url,logical:response.logicalRequest===request,cloneLogical:clone.logicalRequest===request,status:response.status,ok:response.ok,media:response.headers.get('content-type'),cache:response.headers.get('cache-control'),text:await response.text(),cloneText:await clone.text()};
  },logical(narrative));
  assert.equal(successful.text,Buffer.from(fixture.files[narrative.object_url].body,'base64').toString());
  assert.equal(successful.text,successful.cloneText);assert.equal(successful.status,200);assert.equal(successful.ok,true);assert.equal(successful.logical,true);assert.equal(successful.cloneLogical,true);
  assert.equal(successful.cache,'no-store');assert.equal(successful.media,'text/html; charset=utf-8');
  assert(successful.url.startsWith(origin+'/org/repo/api/fragment'));
  samples.push({case:'native-narrative-envelope',...successful});
  await page.addScriptTag({content:fixture.directories});
  const directory=fixture.config.entries.find(e=>e.request.path==='/plans'&&e.request.representation==='read-only-core');
  assert(directory,'actual native directory entry missing');
  const mappedDirectory=await page.evaluate(async()=>{
    const mapped=api.createTransport(fixture.config,{mapLogicalRequest:SagaStaticDirectories.mapLogicalRequest});
    const request={url:'/org/repo/plans?q=caf%C3%A9&q=ignored&archived=show#kept',representation:'read-only-core'};
    const response=await mapped.preparedFetch(request);
    let detailRefused=false;
    try {mapped.resolvePreparedRequest({url:'/plans/work?q=not-a-directory',representation:'read-only-core'});}catch{detailRefused=true;}
    return {text:await response.text(),url:response.url,mapped:response.preparedRequest.mappedRequest,detailRefused};
  });
  assert.equal(mappedDirectory.text,Buffer.from(fixture.files[directory.object_url].body,'base64').toString());
  assert(mappedDirectory.url.endsWith('/org/repo/plans?q=caf%C3%A9&q=ignored&archived=show#kept'));
  assert.deepEqual(mappedDirectory.mapped.query,{});
  assert.equal(mappedDirectory.detailRefused,true,'local filtering must not alias a detail page');
  samples.push({case:'actual-directory-mapper',...mappedDirectory});

  const keys=await page.evaluate(()=>{
    const cfg=structuredClone(fixture.config);Object.assign(cfg.query_names,fixture.query_names);
    const transport=api.createTransport(cfg);
    return fixture.cases.map(test=>{
      try {return {key:transport.resolvePreparedRequest({url:test.url,representation:test.representation}).key};}
      catch(error) {return {error:String(error),missing:String(error).startsWith('TypeError: Static request: missing prepared variant ')};}
    });
  });
  fixture.cases.forEach((test,i)=>{
    const actual=keys[i];
    if(test.invalid)assert(actual.error&&!actual.missing,`${test.url}: should reject invalid native syntax; ${JSON.stringify(actual)}`);
    else if(actual.key)assert.equal(actual.key,test.key,test.url);
    else assert.equal(actual.error,'TypeError: Static request: missing prepared variant '+test.key,test.url);
  });
  samples.push({case:'go-key-parity',cases:fixture.cases.length});

  const full=fixture.config.entries.find(e=>e.request.representation==='native-full');
  const hx=fixture.config.entries.find(e=>e.request.representation==='native-hx-kept-shell');
  assert(full&&hx);
  const variants=await page.evaluate(async ({full,hx})=>{
    const read=async e=>{const r=await api.preparedFetch({url:'/org/repo'+e.request.path+'?view=code&visitor=ignored#original',representation:e.request.representation});return {text:await r.text(),key:r.preparedRequest.key,url:r.url};};
    return {full:await read(full),hx:await read(hx),once:(()=>{try{api.resolvePreparedRequest({url:'/org/repo/org/repo'+full.request.path,representation:'native-full'});}catch(e){return String(e);}})()};
  },{full,hx});
  assert.equal(variants.full.text,Buffer.from(fixture.files[full.object_url].body,'base64').toString());
  assert.equal(variants.hx.text,Buffer.from(fixture.files[hx.object_url].body,'base64').toString());
  assert.notEqual(variants.full.text,variants.hx.text);assert.match(variants.once,/missing prepared variant native-full \/org\/repo\/plans\/work/);
  assert(variants.full.url.endsWith('#original'));
  samples.push({case:'full-hx-once-prefix',fullKey:variants.full.key,hxKey:variants.hx.key});
  const root=await page.evaluate(entry=>{
    const cfg=structuredClone(fixture.config);cfg.base_path='/';cfg.native_absences=[];cfg.record_redirects=[];
    for(const e of cfg.entries)e.object_url=e.object_url.replace('/org/repo/','/');
    const r=api.createTransport(cfg).resolvePreparedRequest({path:entry.request.path,representation:entry.request.representation});return {key:r.key,objectURL:r.objectURL};
  },full);
  assert.equal(root.key,full.key);assert(root.objectURL.startsWith('/objects/'));
  const escapedPrefix=await page.evaluate(entry=>{
    const cfg=structuredClone(fixture.config);cfg.base_path='/caf%C3%A9/repo/';
    for(const e of cfg.entries)e.object_url=e.object_url.replace('/org/repo/','/caf%C3%A9/repo/');
    const r=api.createTransport(cfg).resolvePreparedRequest({url:'/café/%72epo'+entry.request.path,representation:entry.request.representation});return {key:r.key,objectURL:r.objectURL};
  },full);
  assert.equal(escapedPrefix.key,full.key);assert(escapedPrefix.objectURL.startsWith('/caf%C3%A9/repo/objects/'));

  const mapper=await page.evaluate(async entry=>{
    const original={url:'/org/repo'+entry.request.path+'?local_fixture=first&local_fixture=second#original',representation:entry.request.representation};
    let defaultRejected=false;try{api.resolvePreparedRequest(original);}catch{defaultRejected=true;}
    let calls=0,immutable=false,originalContext=false;
    const transport=api.createTransport(fixture.config,{mapLogicalRequest:(request,context)=>{
      calls++;immutable=Object.isFrozen(request)&&Object.isFrozen(request.query)&&Object.isFrozen(request.query.local_fixture);
      originalContext=context.logicalRequest===original;
      if(request.path!==entry.request.path)throw Error('mapper must receive a prefix-stripped path');
      if(request.query.local_fixture.join(',')!=='first,second')throw Error('mapper must receive ordered values');
      const query={...request.query};delete query.local_fixture;return {...request,query};
    }});
    const response=await transport.preparedFetch(original);
    const clone=response.clone();
    const result={defaultRejected,calls,immutable,originalContext,original:response.logicalRequest===original,cloneOriginal:clone.logicalRequest===original,key:response.preparedRequest.key,mapped:response.preparedRequest.mappedRequest,url:response.url,text:await response.text()};
    let excludedCalls=0;
    const excluded=api.createTransport(fixture.config,{mapLogicalRequest:()=>{excludedCalls++;throw Error('excluded URL must bypass mapper');}});
    result.excluded=excluded.resolvePreparedRequest({url:'https://outside.invalid/path',representation:'native-full'})===null&&excludedCalls===0;
    const failures=[];
    for(const mapLogicalRequest of [()=>null,()=>Promise.resolve({}),request=>({...request,path:'/org/repo'+request.path,query:{}}),request=>({...request,path:'/not-prepared',query:{}}),request=>({...request,object_url:entry.object_url})]){
      try{await api.createTransport(fixture.config,{mapLogicalRequest}).preparedFetch(original);failures.push(false);}catch{failures.push(true);}
    }
    result.failures=failures;
    return result;
  },full);
  assert.equal(mapper.defaultRejected,true);assert.equal(mapper.calls,1);assert.equal(mapper.immutable,true);assert.equal(mapper.originalContext,true);assert.equal(mapper.original,true);assert.equal(mapper.cloneOriginal,true);assert.equal(mapper.key,full.key);assert.equal(mapper.mapped.path,full.request.path);assert.deepEqual(mapper.mapped.query,{});assert(mapper.url.endsWith('?local_fixture=first&local_fixture=second#original'));assert.equal(mapper.text,Buffer.from(fixture.files[full.object_url].body,'base64').toString());assert.equal(mapper.excluded,true);assert(mapper.failures.every(Boolean));
  samples.push({case:'explicit-assembly-mapper-preserves-original-metadata',...mapper});

  const unicode=fixture.config.entries.find(e=>e.request.path.includes('caf'));
  const encoded=await page.evaluate(async e=>{const r=await api.preparedFetch({url:e.request.path.replace('caf%C3%A9','café'),representation:'asset'});return {key:r.preparedRequest.key,text:await r.text()};},unicode);
  assert.equal(encoded.key,unicode.key);assert.equal(encoded.text,Buffer.from(fixture.files[unicode.object_url].body,'base64').toString());

  const beforeExcluded=requests.length;
  const excluded=await page.evaluate(async()=>{
    const result=[];
    for(const url of ['#section','data:text/plain,hello','blob:http://example.test/123','https://outside.invalid/api/fragment','//outside.invalid/api/fragment']){
      const request={url,representation:'read-only-core'};
      result.push(api.resolvePreparedRequest(request)===null);
      try{await api.preparedFetch(request);result.push(false);}catch{result.push(true);}
    }
    return result;
  });
  assert(excluded.every(Boolean));assert.equal(requests.length,beforeExcluded);

  const pagination=await page.evaluate(async entry=>{
    const cfg=structuredClone(fixture.config),e=cfg.entries.find(e=>e.key===entry.key);
    e.descriptor.headers=[{name:'X-Change-Saga-Total',value:'9'},{name:'X-Change-Saga-Returned',value:'2'},{name:'X-Change-Saga-Has-More',value:'true'},{name:'X-Change-Saga-Next-Cursor',value:'cursor/é+'}];e.response.headers=structuredClone(e.descriptor.headers);
    const r=await api.createTransport(cfg).preparedFetch({path:e.request.path,representation:e.request.representation});
    return Object.fromEntries(r.headers);
  },full);
  assert.equal(pagination['x-change-saga-total'],'9');assert.equal(pagination['x-change-saga-returned'],'2');assert.equal(pagination['x-change-saga-has-more'],'true');assert.equal(pagination['x-change-saga-next-cursor'],'cursor/é+');
  samples.push({case:'recorded-pagination',headers:pagination});

  const finite=await page.evaluate(async()=>{
    const read=async request=>{const r=await api.preparedFetch(request);return {status:r.status,ok:r.ok,headers:Object.fromEntries(r.headers),text:await r.text()};};
    const owner=fixture.config.anchor_index.entries[0].anchor;
    const request={path:'/records/example',representation:'native-hx',hxBoosted:true};
    const redirect=api.resolvePreparedRequest(request);
    let redirectFetch;try{await api.preparedFetch(request);}catch(error){redirectFetch=String(error);}
    return {absence:await read({path:'/api/change',representation:'native-async'}),missing:await read({path:'/api/locate',representation:'json'}),unknown:await read({url:'/api/locate?anchor=unknown',representation:'json'}),owner:await read({url:'/api/locate?anchor='+encodeURIComponent(owner),representation:'json'}),suffix:await read({url:'/api/locate?anchor='+encodeURIComponent(owner+'--heading--footnote'),representation:'json'}),redirect,redirectFetch};
  });
  assert.equal(finite.absence.status,404);assert.equal(finite.absence.ok,false);assert.equal(finite.absence.text,fixture.config.native_absences[0].body);
  assert.equal(finite.missing.status,400);assert.equal(finite.missing.text,'missing anchor\n');assert.equal(finite.unknown.status,404);assert.equal(finite.unknown.text,'unknown anchor\n');
  assert.equal(finite.suffix.text,finite.owner.text);assert.equal(finite.redirect.kind,'native-redirect');assert.equal(finite.redirect.redirect.status,204);assert.equal(finite.redirect.redirect.hx_redirect,'/records/example');assert.match(finite.redirectFetch,/redirect requires the navigation adapter/);
  samples.push({case:'finite-native-errors-locate-redirect',...finite});

  modes.set(full.object_url,{delay:150});
  const start=requests.length;
  const dedup=await page.evaluate(async entry=>{
    const request={path:entry.request.path,representation:entry.request.representation}, a=new AbortController(),b=new AbortController();
    const first=api.preparedFetch(request,{signal:a.signal}).then(()=>false,e=>e.name==='AbortError');
    const second=api.preparedFetch(request,{signal:b.signal}).then(async r=>await r.text());
    setTimeout(()=>a.abort(),20);
    return {aborted:await first,survivor:await second};
  },full);
  assert.equal(dedup.aborted,true);assert.equal(dedup.survivor,Buffer.from(fixture.files[full.object_url].body,'base64').toString());
  assert.equal(requests.slice(start).filter(r=>r.url===full.object_url).length,1);
  const canceled=await page.evaluate(async entry=>{
    const request={path:entry.request.path,representation:entry.request.representation},c=new AbortController();
    c.abort('before-start');let before;try{await api.preparedFetch(request,{signal:c.signal});}catch(e){before=e;}
    const d=new AbortController();const pending=api.preparedFetch(request,{signal:d.signal}).then(()=>false,e=>e.name==='AbortError');setTimeout(()=>d.abort(),20);
    const aborted=await pending;const after=await api.preparedFetch(request);return {before,aborted,after:after.status};
  },full);
  assert.equal(canceled.before,'before-start');assert.equal(canceled.aborted,true);assert.equal(canceled.after,200);
  samples.push({case:'identical-inflight-dedup-independent-abort',...canceled});

  for(const status of [404,409]){
    modes.set(full.object_url,{status});
    const message=await page.evaluate(async entry=>{try{await api.preparedFetch({path:entry.request.path,representation:entry.request.representation});return 'incorrect success';}catch(e){return String(e);}},full);
    assert.match(message,new RegExp('immutable object fetch failed \\('+status+'\\)'));samples.push({case:'object-network-'+status,message});
  }
  modes.set(full.object_url,{body:Buffer.from('corrupt bytes')});
  assert.match(await page.evaluate(async entry=>{try{await api.preparedFetch({path:entry.request.path,representation:entry.request.representation});return 'incorrect success';}catch(e){return String(e);}},full),/digest mismatch/);
  modes.delete(full.object_url);

  const malformedStart=requests.length;
  const malformed=await page.evaluate(async entry=>{
    const changes={input:c=>c.entries[0].expected_input='input:v1:sha256:'+'0'.repeat(64),key:c=>c.entries[0].key='bad',output:c=>c.entries[0].descriptor.output='bad',selector:c=>c.entries[0].selector='{}',outside:c=>c.entries[0].object_url='/elsewhere/object',external:c=>c.entries[0].object_url='https://outside.invalid/object',response:c=>c.entries[0].response.status=409,policy:c=>c.entries[0].response.policy='unknown',header:c=>c.entries[0].response.headers=[{name:'Set-Cookie',value:'token'}],duplicate:c=>c.entries.push(c.entries[0]),version:c=>c.adapter='unknown',absent:c=>delete c.entries,query:c=>c.query_names={'/api/fragment':'target'}};
    Object.assign(changes,{
      ancestorFirst:c=>{c.entries[0].object_url='/org/repo/objects/tree';c.entries[1].object_url='/org/repo/objects/tree/child';},
      descendantFirst:c=>{c.entries[0].object_url='/org/repo/objects/tree/child';c.entries[1].object_url='/org/repo/objects/tree';},
      ancestorSharedDigest:c=>{c.entries[0].object_url='/org/repo/objects/tree';c.entries[1].object_url='/org/repo/objects/tree/child';c.entries[1].descriptor.output=c.entries[0].descriptor.output;}
    });
    const results=[];
    for(const [name,change] of Object.entries(changes)){
      const cfg=structuredClone(fixture.config);change(cfg);
      try{await api.createTransport(cfg).preparedFetch({path:entry.request.path,representation:entry.request.representation});results.push({name,rejected:false});}catch(e){results.push({name,rejected:true,error:String(e)});}
    }
    try{await api.preparedFetch({path:'/not-prepared',representation:'native-full'});results.push({name:'missing',rejected:false});}catch{results.push({name:'missing',rejected:true});}
    try{await api.preparedFetch({path:'/plans/work',representation:'future-rep'});results.push({name:'representation',rejected:false});}catch{results.push({name:'representation',rejected:true});}
    return results;
  },full);
  assert(malformed.every(r=>r.rejected),JSON.stringify(malformed));assert.equal(requests.length,malformedStart);samples.push({case:'malformed-receipts-no-network',results:malformed});

  const live=await page.evaluate(async()=>{const request=new Request(location.origin+'/live-probe?value=1'), options={headers:{'X-Live-Probe':'unchanged'}};const response=await api.createTransport(null,{mapLogicalRequest:()=>{throw Error('live fetch must bypass mapper');}}).preparedFetch(request,options);return {status:response.status,text:await response.text()};});
  assert.deepEqual(live,{status:200,text:'unchanged'});assert.equal(errors.length,0,JSON.stringify(errors));
  const objectRequests=requests.filter(r=>!['/host.html','/favicon.ico','/live-probe?value=1'].includes(r.url));
  assert(objectRequests.every(r=>own(fixture.files,r.url)&&r.url.startsWith('/org/repo/objects/')&&r.method==='GET'),JSON.stringify(objectRequests));
  const report={scope:'Exact Go-emitted configuration/bootstrap on ephemeral headerless localhost, Chromium only; native 409 is not an accepted completed manifest response, so HTTP409 is tested as object-read failure.',browser:browser.version(),samples,requests,errors};
  await writeFile(join(output,'report.json'),JSON.stringify(report,null,2));
  console.log(JSON.stringify({ok:true,cases:samples.length,requests:objectRequests.length,browser:browser.version(),report:join(output,'report.json')}));
} finally {if(browser)await browser.close();await new Promise(resolve=>server.close(resolve));}
function own(object,key){return Object.prototype.hasOwnProperty.call(object,key);}
