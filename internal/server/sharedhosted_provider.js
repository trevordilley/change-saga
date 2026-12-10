/* Exact captured route receipts; no polling, renderer, or live endpoint fallback. */
(function () {
 'use strict';
 const nativeFetch=globalThis.fetch.bind(globalThis);
 const fail=message=>{throw new TypeError('Hosted readiness: '+message);};
 const freeze=value=>{if(value&&typeof value==='object'){Object.values(value).forEach(freeze);Object.freeze(value);}return value;};
 const equal=(a,b)=>JSON.stringify(a)===JSON.stringify(b);
 const matches=(pattern,path)=>{
  const expected=pattern.split('/'),actual=path.split('/');
  for(let i=0;i<expected.length;i++){
   const part=expected[i];
   if(/^\{[a-z]+\.\.\.\}$/.test(part))return i<actual.length&&!!actual[i];
   if(i>=actual.length)return false;
   if(/^\{[a-z]+\}$/.test(part)){if(!actual[i])return false;}else if(part!==actual[i])return false;
  }
  return expected.length===actual.length;
 };
 const queryNames=(source,path)=>source?.adapter==='shared-hosted-v3' ? source.admission?.find(rule=>matches(rule.pattern,path))?.query_names : undefined;
 function createProvider(source,base,hooks){
  const dynamic=source.adapter==='shared-hosted-v3',declared=dynamic||source.adapter==='shared-hosted-v2';
  if(!['shared-hosted-v1','shared-hosted-v2','shared-hosted-v3'].includes(source.adapter)||!/^context:v1:sha256:[a-f0-9]{64}$/.test(source.context)||!Array.isArray(source.routes))fail('invalid captured context');
  if(dynamic&&(!Array.isArray(source.admission)||!source.admission.length||source.admission.some(rule=>!rule||typeof rule.pattern!=='string'||!rule.pattern.startsWith('/')||!Array.isArray(rule.query_names)||rule.query_names.some(n=>typeof n!=='string')||!Array.isArray(rule.owners)||!rule.owners.length||rule.owners.some(owner=>!owner.kind||!owner.representation||!owner.renderer?.id||!Number.isInteger(owner.renderer.format_version)||owner.renderer.format_version<=0))))fail('invalid native admission contract');
  const root=base+'_saga/shared-hosted/'+source.context.slice(-64)+'/';
  const refs=new Map(),bound=new Map(),completed=new Set(),delivery={revision:0,shells:[],resources:[],styles:[]};
  const snapshot=()=>Object.freeze({revision:delivery.revision,shells:Object.freeze([...delivery.shells]),resources:Object.freeze([...delivery.resources]),styles:Object.freeze([...delivery.styles])});
  let currentDelivery=snapshot();
  for(const ref of source.routes){
   if(!ref||typeof ref.key!=='string'||refs.has(ref.key)||!ref.selector||(!declared&&!/^input:v1:sha256:[a-f0-9]{64}$/.test(ref.expected_input))||(declared&&(ref.expected_input!==undefined&&ref.expected_input!==''||!hooks.path(ref.binding_url)||!ref.binding_url.startsWith(base+'_saga/shared-hosted/'+source.context.slice(-64)+'/bindings/')))||!ref.surface||!ref.renderer||!hooks.path(ref.receipt_url)||!ref.receipt_url.startsWith(base+'_saga/shared-hosted/'+source.context.slice(-64)+'/routes/'))fail('invalid captured route binding');
   if(hooks.key(ref.request.path,ref.request.query||{},ref.request.representation)!==ref.key)fail('captured request key differs');
   refs.set(ref.key,freeze(ref));
  }
  function pending(key){
   if(!refs.has(key)){if(!dynamic)fail('request is outside captured context: '+key);admit(key);}
   const error=new Error('This captured route is not ready. Retry this request after publication.');
   error.name='SharedHostedNotReady';error.prepare=signal=>ensure(key,signal);return error;
  }
  const aborted=signal=>{if(signal?.aborted)throw signal.reason??new DOMException('Aborted','AbortError');};
  async function readRecord(url,signal,limit,label){
   aborted(signal);
   const response=await nativeFetch(url,{method:'GET',credentials:'same-origin',redirect:'error',cache:'no-store',signal});
   if(response.status===404)return null;
   if(response.status!==200||response.redirected||!/^application\/json(?:;|$)/i.test(response.headers.get('Content-Type')||''))fail(label+' fetch failed ('+response.status+')');
   const text=await response.text();if((dynamic?new TextEncoder().encode(text).byteLength:text.length)>limit)fail('oversized '+label);aborted(signal);return JSON.parse(text);
  }
  function admit(key){
   if(typeof key!=='string'||!key.includes(' '))fail('invalid native request key');
   const at=key.indexOf(' '),representation=key.slice(0,at),raw=key.slice(at+1),url=new URL(raw,'https://native.invalid');
   if(!raw.startsWith('/')||raw.startsWith('//')||url.origin!=='https://native.invalid'||url.hash||!hooks.path(url.pathname))fail('invalid native request key');
   const query=Object.fromEntries([...new Set(url.searchParams.keys())].map(name=>[name,url.searchParams.getAll(name)]));
   const rules=source.admission.filter(rule=>matches(rule.pattern,url.pathname)&&rule.owners.some(owner=>owner.representation===representation));
   if(!rules.length||!rules.some(rule=>Object.keys(query).every(name=>rule.query_names.includes(name))))fail('request is outside closed native admission contract: '+key);
   const request={path:url.pathname,query,representation};
   if(hooks.key(request.path,query,representation)!==key)fail('noncanonical admitted request key');
   return {request,rules};
  }
  async function selectionURLs(key){
   const digest=await crypto.subtle.digest('SHA-256',new TextEncoder().encode(key));
   const hash=Array.from(new Uint8Array(digest),n=>n.toString(16).padStart(2,'0')).join('');
   return {selection:root+'selections/'+hash+'.json',binding:root+'bindings/'+hash+'.json',receipt:root+'routes/'+hash+'.json'};
  }
  const announced=new Set();
  async function ensureSelection(key,signal){
   if(!dynamic){const ref=refs.get(key);if(!ref)fail('request is outside captured context: '+key);return ref;}
   if(announced.has(key))return refs.get(key);
   const admitted=admit(key),urls=await selectionURLs(key);aborted(signal);
   const declaration=await readRecord(urls.selection,signal,1024*1024,'selection declaration');
   if(!declaration)throw pending(key);
   const ref=declaration.route;
   if(declaration.adapter!=='shared-hosted-selection-v1'||declaration.context!==source.context||!ref||ref.key!==key||!ref.selector||ref.expected_input!==undefined&&ref.expected_input!==''||ref.binding_url!==urls.binding||ref.receipt_url!==urls.receipt||hooks.key(ref.request?.path,ref.request?.query||{},ref.request?.representation)!==key)fail('selection declaration differs from captured context/request');
   let selector;try{selector=JSON.parse(ref.selector);}catch{fail('selection declaration has invalid native selector');}
   const surface=ref.surface;
   if(!selector||!selector.Args||selector.LogicalPath!==admitted.request.path||selector.LogicalPath!==ref.request.path||selector.Representation!==ref.request.representation&&!(ref.request.representation==='json'&&['history-change','saved-review-feedback'].includes(selector.Kind))||!surface||surface.version!==1||surface.target!==(selector.Kind==='narrative'?selector.Args.target:ref.selector)||surface.representation!==(selector.Kind==='narrative'?'narrative-html':selector.Representation)||!admitted.rules.some(rule=>rule.owners.some(owner=>owner.kind===selector.Kind&&owner.representation===ref.request.representation&&equal(owner.renderer,ref.renderer))))fail('selection declaration differs from native selector/renderer');
   if(selector.Kind==='page-shell'&&selector.Args.Capability!=='static-read-only')fail('selection declares live shell');
   const prior=refs.get(key);if(prior&&!equal(prior,ref))fail('selection differs from immutable native declaration');
   aborted(signal);refs.set(key,freeze(ref));announced.add(key);return ref;
  }
  async function ensureBinding(key,signal){
   aborted(signal);
   const ref=await ensureSelection(key,signal);
   if(!declared)return ref;
   if(bound.has(key))return bound.get(key);
   const binding=await readRecord(ref.binding_url,signal,1024*1024,'input binding');
   if(!binding)throw pending(key);
   if(binding.adapter!=='shared-hosted-input-binding-v1'||binding.context!==source.context||binding.key!==key||binding.selector!==ref.selector||!equal(binding.surface,ref.surface)||!equal(binding.renderer,ref.renderer)||!/^input:v1:sha256:[a-f0-9]{64}$/.test(binding.expected_input))fail('input binding differs from captured context/selector/renderer');
   const owner=freeze({...ref,expected_input:binding.expected_input}),prior=bound.get(key);
   if(prior&&!equal(prior,owner))fail('conflicting immutable input binding');
   aborted(signal);bound.set(key,owner);return owner;
  }
  async function ensure(key,signal){
   if(signal?.aborted)throw signal.reason??new DOMException('Aborted','AbortError');
   if(completed.has(key))return;
   const ref=await ensureSelection(key,signal);
   // Missing declaration/binding/ready records are never retained. Both remain exact
   // context-scoped immutable objects on the trusted publication origin.
   await ensureBinding(key,signal);
   const receipt=await readRecord(ref.receipt_url,signal,dynamic?1024*1024:64*1024*1024,'ready receipt');
   if(!receipt)throw pending(key);
   if(receipt.adapter!==source.adapter||receipt.context!==source.context||receipt.key!==key||!Array.isArray(receipt.entries)||!receipt.entries.length||!Array.isArray(receipt.shells)||!Array.isArray(receipt.resources)||!Array.isArray(receipt.styles))fail('receipt differs from captured context/request');
   // Only this requested unit's mandatory closure is bound. An unrelated
   // declared owner may still be undescribed while this page opens.
   await Promise.all(receipt.entries.map(entry=>ensureBinding(entry?.key,signal)));
   const batch=new Map();
   for(const entry of receipt.entries){
    const owner=declared?bound.get(entry?.key):refs.get(entry?.key);
    if(!owner||batch.has(entry.key)||owner.selector!==entry.selector||owner.expected_input!==entry.expected_input||!equal(owner.surface,entry.descriptor?.surface)||!equal(owner.renderer,entry.descriptor?.renderer))fail('receipt differs from native selector/input/renderer');
    hooks.validateEntry(entry);hooks.checkEntry(entry);batch.set(entry.key,entry);
   }
   if(!batch.has(key))fail('receipt omits requested route');
   for(const shell of receipt.shells){
    const entry=batch.get(shell?.key);
    if(!entry||!['native-hx-kept-shell','native-hx-replacement-shell'].includes(entry.request.representation)||shell.input!==entry.expected_input||shell.output!==entry.descriptor.output||typeof shell.version!=='string'||entry.request.representation==='native-hx-kept-shell'&&!shell.version)fail('invalid captured shell receipt');
   }
   for(const entry of batch.values())if(['native-hx-kept-shell','native-hx-replacement-shell'].includes(entry.request.representation)&&!receipt.shells.some(shell=>shell.key===entry.key))fail('missing captured shell');
   for(const resource of receipt.resources){
    if(!resource||![...batch.values()].some(entry=>entry.expected_input===resource.native_input&&entry.request.representation==='asset'&&entry.request.path===resource.resource_url)||!hooks.path(resource.path)||!resource.path.startsWith(base)||resource.active_open_path&&(!hooks.path(resource.active_open_path)||!resource.active_open_path.startsWith(base))||!/^sha256:[a-f0-9]{64}$/.test(resource.output))fail('invalid owned resource delivery');
   }
   for(const style of receipt.styles){
    if(!style||typeof style.original!=='string'||typeof style.delivery!=='string'||!Array.isArray(style.sources)||!style.sources.length||!Array.isArray(style.fonts))fail('invalid native style delivery');
    for(const source of style.sources)if(![...batch.values()].some(entry=>entry.selector===source.selector&&equal(entry.descriptor,source.descriptor)))fail('style lacks native source owner');
   }
   if(signal?.aborted)throw signal.reason??new DOMException('Aborted','AbortError');
   // Validate the entire receipt before exposing any part to synchronous code.
   for(const name of ['shells','resources','styles'])for(const item of receipt[name]){
    const identity=name==='shells'?'key':name==='resources'?'path':'original';
    const prior=delivery[name].find(old=>old[identity]===item[identity]);
    if(prior&&!(name==='styles' ? prior.delivery===item.delivery&&equal(prior.fonts,item.fonts) : equal(prior,item)))fail('conflicting immutable delivery receipt');
   }
   for(const entry of batch.values())hooks.install(freeze(entry));
   for(const name of ['shells','resources','styles'])for(const item of receipt[name]){
    const identity=name==='shells'?'key':name==='resources'?'path':'original';
    if(!delivery[name].some(old=>old[identity]===item[identity]))delivery[name].push(freeze(item));
   }
   completed.add(key);delivery.revision++;currentDelivery=snapshot();
  }
  return Object.freeze({pending,ensure,reference:key=>bound.get(key)||refs.get(key),delivery:()=>currentDelivery,routes:source.routes});
 }
 globalThis.ChangeSagaSharedHosted=Object.freeze({createProvider,queryNames});
})();
