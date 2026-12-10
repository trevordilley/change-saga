/* Native DOM delivery and explicit caller integration; never a global fetch hook. */
(function () {
  'use strict';
  const source = globalThis.__changeSagaStaticNavigation;
  if (source == null) return;
  const fail = message => { throw new TypeError('Static navigation: ' + message); };
  if (source.adapter !== 'static-navigation-v1' || !globalThis.ChangeSagaStaticRequests || source.base_path !== globalThis.__changeSagaStaticRequests?.base_path) fail('invalid completed projection');
  const config = Object.freeze({...source});
  const requests = ChangeSagaStaticRequests.createTransport(globalThis.__changeSagaStaticRequests,
    globalThis.SagaStaticDirectories ? {mapLogicalRequest:SagaStaticDirectories.mapLogicalRequest} : {});
  const prefix = config.base_path.slice(0,-1);
  const entries = requests.routeCatalog();
  const placements = new Map(globalThis.__changeSagaStaticRequests.entries.filter(e => e.request.representation === 'asset').map(e => [e.object_url,e]));
  const packages = new Map();
  for (const resource of config.resources || []) {
    const path = prefix + resource.resource_url;
    if (!packages.has(path)) packages.set(path, []);
    packages.get(path).push(resource);
  }
  const delivered = new Map();
  for (const resource of config.resources || []) {
    const entry = entries.find(entry => entry.request.representation === 'asset' && entry.expected_input === resource.native_input);
    if (!entry) fail('package resource lacks native owner');
    delivered.set(resource.path,{resource,entry});
    if (resource.active_open_path) delivered.set(resource.active_open_path,{resource,entry});
  }
  const notice = 'Read-only snapshot. Feedback, runtime controls and automatic refresh are disabled.';
  const styles = new Map((config.styles || []).map(style => [style.original,style.delivery]));
  let deliveryRevision = -1;
  function refreshDelivery() {
    const delivery = requests.delivery();
    if (!delivery || deliveryRevision === delivery.revision) return;
    for (const resource of delivery.resources) {
      const path = prefix + resource.resource_url;
      if (!packages.has(path)) packages.set(path,[]);
      // Several exact native renditions can use one isolated document wrapper.
      // Keep each owner so query selection still binds its own native input.
      if (!packages.get(path).some(item=>item.path===resource.path&&item.native_input===resource.native_input)) packages.get(path).push(resource);
      const entry = requests.preparedEntries().find(entry=>entry.expected_input===resource.native_input);
      if (!entry) fail('hosted resource lacks ready native owner');
      delivered.set(resource.path,{resource,entry});
      if (resource.active_open_path) delivered.set(resource.active_open_path,{resource,entry});
    }
    for (const entry of requests.preparedEntries()) if(entry.request.representation==='asset') placements.set(entry.object_url,entry);
    for (const style of delivery.styles) styles.set(style.original,style.delivery);
    deliveryRevision = delivery.revision;
  }
  function logicalURL(value) {
    if (typeof value !== 'string') value = String(value);
    if (!value || value.startsWith('#') || /^(?:data|blob|mailto|tel|javascript):/i.test(value)) return value;
    if (/[\\\x00\r\n]/.test(value)) fail('invalid native URL');
    const url = new URL(value, location.href);
    if (url.origin !== location.origin) return value;
    if (url.username || url.password) fail('credentials in native URL');
    // Preserve a native absolute path's raw spelling. URL.pathname would erase
    // traversal before the shared request resolver has a chance to reject it.
    const nativePath = value.startsWith('/') && !value.startsWith('//');
    let raw = value.replace(/^(?:[a-z][a-z0-9+.-]*:)?\/\/[^/?#]*/i,'');
    if (!raw.startsWith('/')) {
      if (raw.startsWith('?')) raw=location.pathname+raw;
      else {
        if (raw.split(/[/?#]/).some(segment=>['.','..'].includes(decodeURIComponent(segment)))) fail('noncanonical relative native URL');
        raw=location.pathname.slice(0,location.pathname.lastIndexOf('/')+1)+raw;
      }
    }
    const path=raw.split(/[?#]/,1)[0];
    // Only an already-bound concrete object placement can be outside the view
    // base without being interpreted as a native logical URL. This keeps
    // repeated mounts inert when an explicit shared object root is used.
    if (prefix && !placements.has(path) && (nativePath || path !== prefix && !path.startsWith(prefix+'/'))) raw=prefix+raw;
    return location.origin+raw;
  }
  const rawPath = value => value.replace(/^(?:[a-z][a-z0-9+.-]*:)?\/\/[^/?#]*/i,'').split(/[?#]/,1)[0];
  function unprefix(value) {
    const url = new URL(value,location.href);
    if (url.origin === location.origin && prefix && (url.pathname === prefix || url.pathname.startsWith(prefix+'/'))) url.pathname = url.pathname.slice(prefix.length) || '/';
    return url.href;
  }
  function resource(value, active = false) {
    refreshDelivery();
    const logical = logicalURL(value);
    if (logical === value && (!value || value.startsWith('#') || new URL(value,location.href).origin !== location.origin || /^(?:data|blob):/i.test(value))) return {url:value};
    const url = new URL(logical,location.href), path = rawPath(logical);
    const delivery = delivered.get(path);
    const candidates = packages.get(path) || (delivery && packages.get(prefix + delivery.resource.resource_url));
    const packaged = candidates?.[0];
    if (packaged) {
      // Validate original logical resource selection through the shared native
      // resolver; physical wrappers are only aliases of that captured owner.
      const native = packaged.resource_url + url.search + url.hash;
      const resolved = requests.resolvePreparedRequest({path:native,representation:'asset'});
      if (resolved?.kind !== 'object') fail('missing captured package resource '+value);
      const selected = candidates.find(candidate => candidate.native_input === resolved.entry.expected_input);
      if (!selected) fail('package delivery does not match the requested native variant');
      return {url:location.origin+(active && selected.active_open_path || selected.path)+url.search+url.hash,sourceURL:location.origin+prefix+selected.resource_url+url.search+url.hash,entry:resolved.entry,output:selected.output};
    }
    const placed = placements.get(path);
    if (placed) return {url:logical,entry:placed};
    const resolved = requests.resolvePreparedRequest({url:logical,representation:'asset'});
    if (!resolved || resolved.kind !== 'object') fail('missing captured native resource '+value);
    return {url:new URL(resolved.objectURL,location.href).href + url.hash,entry:resolved.entry};
  }
  function integrity(entry, output = entry.descriptor.output) {
    return 'sha256-' + btoa(String.fromCharCode(...output.slice(7).match(/../g).map(v=>parseInt(v,16))));
  }
  function resourceSourceURL(value) {
    try { return resource(value).sourceURL || logicalURL(value); }
    catch (error) {
      // Theme/reveal bookkeeping needs the original logical source even while
      // its independent hosted unit is pending. No delivery URL is invented.
      if (error.name === 'SharedHostedNotReady' && error.logicalResolution) return error.logicalResolution.logicalURL;
      throw error;
    }
  }
  async function prepareResourceURL(value, active = true, options = {}) {
    if (options.signal?.aborted) throw options.signal.reason ?? new DOMException('Aborted','AbortError');
    let mapped;
    try { mapped = resource(value,active); }
    catch (error) {
      if (error.name !== 'SharedHostedNotReady' || !error.logicalResolution) throw error;
      await requests.preparedFetch(error.logicalResolution.logicalRequest,{signal:options.signal});
      return resource(value,active).url;
    }
    if (mapped.entry) await requests.preparedFetch({...mapped.entry.request},{signal:options.signal});
    return mapped.url;
  }
  function fullDocumentURL(resolved) {
    if (resolved?.kind !== 'object' && !(globalThis.__changeSagaStaticRequests.hosted && resolved?.kind === 'pending') || resolved.mappedRequest.representation !== 'native-full') fail('full native receipt required');
    return config.launcher;
  }
  async function fetchNative(input, init, representation) {
    refreshDelivery();
    if ((init?.method || (input instanceof Request ? input.method : 'GET')).toUpperCase() !== 'GET') fail(notice);
    let value = input instanceof Request ? input.url : String(input);
    if (/^(?:data|blob):/i.test(value) || new URL(value,location.href).origin !== location.origin) return globalThis.fetch(input,init);
    const nativePath = value.startsWith('/') && !value.startsWith('//');
    const placement = rawPath(logicalURL(value));
    const delivery = packages.has(placement) || delivered.has(placement) ? resource(value) : null;
    const placed = delivery?.entry || placements.get(placement);
    if (placed) { const query=new URLSearchParams(); for (const [name,values] of Object.entries(placed.request.query||{})) for (const value of values) query.append(name,value); value=placed.request.path+(query.size?'?'+query:''); representation ||= 'asset'; }
    const headers = new Headers(init?.headers || (input instanceof Request ? input.headers : undefined));
    let candidates;
    if (representation) candidates = [representation];
    else if (headers.get('Accept')?.includes('application/json')) candidates = ['json'];
    else if (headers.get('HX-Request') === 'true') candidates = ['native-hx-replacement-shell'];
    else {
      let path=new URL(value,location.href).pathname;
      if (!nativePath && !placed && prefix && (path===prefix || path.startsWith(prefix+'/'))) path=path.slice(prefix.length)||'/';
      // Use completed native receipts or the hosted provider's closed native
      // owner rules. Selection/input/readiness still resolve once below; this
      // does not create a second endpoint taxonomy or mapper pipeline.
      const captured=[...entries,...requests.preparedEntries(),...globalThis.__changeSagaStaticRequests.native_absences]
        .filter(entry=>entry.request.path===path).map(entry=>entry.request.representation)
        .concat(globalThis.ChangeSagaSharedHosted?.representations?.(globalThis.__changeSagaStaticRequests.hosted,path)||[]);
      candidates=[...new Set(captured.filter(rep=>!['native-full','native-hx','native-hx-kept-shell','native-hx-replacement-shell','json','asset'].includes(rep)))];
    }
    if (candidates.length !== 1) fail('missing or ambiguous captured caller response '+value);
    const request = nativePath || placed ? {path:value} : {url:/^[a-z][a-z0-9+.-]*:/i.test(value) ? value : logicalURL(value)};
    return requests.preparedFetch({...request,representation:candidates[0]}, {signal:init && 'signal' in init ? init.signal : input instanceof Request ? input.signal : undefined});
  }

  const lazyAttributes = ['data-whiteboard-url','data-href','data-surface-href','data-surface-next','data-aux-file-next','data-file-diff-href','data-fragment-href','data-section-href','data-history-href','data-target-code-href','data-totals-href','data-review-item-diffs-href','data-coverage-file-href','data-coverage-target-href','data-manifest-diff-href','data-lazy-href','data-frame-src','data-landmark-base','hx-get','data-hx-get'];
  function mount(root) {
    refreshDelivery();
    const nodes = root.nodeType === 1 ? [root,...root.querySelectorAll('*')] : [...root.querySelectorAll('*')];
    for (const node of nodes) {
      // Authored documents own their own isolated resource contract. Templates
      // are inert and get adapted when their native content is instantiated.
      if (node.matches('script')) continue;
      if (node.matches('style') && styles.has(node.textContent)) {
        const delivery = styles.get(node.textContent);
        if (node.textContent !== delivery) node.textContent = delivery;
      }
      // Retain native provenance separately from the absolute delivery URL.
      // Absolute values also make a serialized htmx mount idempotent when a
      // publication prefix collides with a native path such as /reviews/.
      if (node.hasAttribute('data-whiteboard-url') && !node.hasAttribute('data-saga-native-whiteboard-url')) node.setAttribute('data-saga-native-whiteboard-url',node.getAttribute('data-whiteboard-url'));
      for (const attr of lazyAttributes) if (node.hasAttribute(attr)) node.setAttribute(attr,logicalURL(node.getAttribute(attr)));
      if (node.matches('a[href],area[href]')) {
        const value = node.getAttribute('href');
        if (node.matches('[data-feature-group-control] a') && !node.hasAttribute('data-saga-native-group-href')) node.setAttribute('data-saga-native-group-href',value);
        const logical = logicalURL(value), path = rawPath(logical);
        const isPackage = packages.has(path) || delivered.has(path);
        node.setAttribute('href',isPackage ? resource(value,true).url : logical);
        if (isPackage) node.setAttribute('hx-boost','false');
      }
      if (node.matches('form[action]')) node.setAttribute('action',logicalURL(node.getAttribute('action')));
      const attr = node.matches('link[href]') ? 'href' : node.matches('img[src],iframe[src],source[src],video[src],audio[src],input[type="image"][src]') ? 'src' : node.matches('object[data]') ? 'data' : null;
      if (attr) {
        if (node.matches('iframe[src]') && !placements.has(new URL(node.getAttribute('src'),location.href).pathname) && !delivered.has(new URL(node.getAttribute('src'),location.href).pathname)) node.dataset.sagaLogicalSrc=logicalURL(node.getAttribute('src'));
        const mapped = resource(node.getAttribute(attr),node.matches('iframe,object'));
        if (mapped.entry && node.matches('link[rel="stylesheet"]')) {
          const expected = integrity(mapped.entry,mapped.output);
          if (node.integrity !== expected) node.integrity = expected;
        }
        // Reassigning an identical iframe src still navigates it and can add a
        // joint browser-history entry. Repeated native DOM mounts are inert.
        if (node.getAttribute(attr) !== mapped.url) node.setAttribute(attr,mapped.url);
      }
      if (node.matches('form') && ((node.getAttribute('method') || 'get').toLowerCase() !== 'get' || node.matches('.review-annotation-compose,.review-annotation-reply')) || node.matches('[data-runtime-control],[data-review-annotation-toggle],.review-annotation-toolbox button,.review-annotation-toolbox input')) {
        if (node.matches('form')) node.querySelectorAll('button,input,textarea,select').forEach(control=>{control.disabled=true;control.title=notice;});
        else { node.disabled=true; node.title=notice; }
      }
    }
    if (root === document.body && !document.querySelector('[data-saga-static-notice]')) {
      const status = document.createElement('p'); status.dataset.sagaStaticNotice=''; status.setAttribute('role','status'); status.textContent=notice; document.body.prepend(status);
    }
  }
  function showError(error) {
    const status = document.createElement('p'); status.setAttribute('role','alert'); status.dataset.sagaStaticError=''; status.textContent='This prepared page could not be opened. '+error.message; document.body.append(status);
  }
  async function launch() {
    const current = new URL(location.href);
    if (current.pathname !== config.launcher) return;
    try {
      const handoffs = current.searchParams.getAll('__saga_static_request');
      if (handoffs.length !== 1 || !handoffs[0].startsWith('/') || handoffs[0].startsWith('//')) fail('one logical entry handoff required');
      let url = handoffs[0], resolved;
      for (let count=0; count<16; count++) {
        resolved = await requests.prepareRequest({path:url,representation:'native-full'});
        if (resolved?.kind !== 'native-redirect') break;
        url = resolved.entry.target + (resolved.entry.target.includes('#') ? '' : new URL(resolved.logicalURL).hash);
      }
      if (resolved?.kind !== 'object' || resolved.response.status !== 200 || !/^text\/html(?:;|$)/i.test(resolved.response.media_type)) fail('missing completed native document');
      const response = await requests.preparedFetch({url:resolved.logicalURL,representation:'native-full'});
      const parsed = new DOMParser().parseFromString(await response.text(),'text/html');
      if (!parsed.querySelector('#page') || !parsed.body?.dataset.sagaId) fail('native page shell required');
      const scripts = [...parsed.querySelectorAll('script')];
      for (const script of scripts) {
        if (!script.hasAttribute('src') || script.textContent.trim()) fail('native shell requires captured external scripts');
        const mapped = resource(script.getAttribute('src'));
        if (!mapped.entry || JSON.parse(mapped.entry.selector).Args?.package !== 'native-shell') fail('native shell script receipt required');
        script.setAttribute('src',mapped.url); script.integrity=integrity(mapped.entry,mapped.output); script.remove();
      }
      // These are delivery DOM changes after raw native body verification.
      // Neither the native object nor its descriptor/digest is modified.
      mount(parsed);
      history.replaceState({htmx:true},'',resolved.logicalURL);
      document.documentElement.lang = parsed.documentElement.lang;
      document.head.replaceChildren(...parsed.head.childNodes);
      for (const attr of [...document.body.attributes]) document.body.removeAttribute(attr.name);
      for (const attr of [...parsed.body.attributes]) document.body.setAttribute(attr.name,attr.value);
      document.body.replaceChildren(...parsed.body.childNodes);
      mount(document.body);
      for (const original of scripts) await new Promise((resolve,reject)=>{
        const script=document.createElement('script');
        for (const attr of original.attributes) if (!['defer','async'].includes(attr.name)) script.setAttribute(attr.name,attr.value);
        script.async=false; script.onload=resolve; script.onerror=()=>reject(new Error('Captured native script failed to load.')); document.head.append(script);
      });
    } catch (error) {
      showError(error);
      if (globalThis.__changeSagaStaticRequests.hosted) {
        const retry=document.createElement('button');retry.type='button';retry.textContent='Retry this captured page';
        retry.onclick=()=>{retry.remove();void launch();};document.body.append(retry);
      }
    }
  }
  globalThis.ChangeSagaStaticNavigation = Object.freeze({requests,logicalURL,unprefix,resourceURL:(value,active=true)=>resource(value,active).url,resourceSourceURL,prepareResourceURL,fullDocumentURL,fetch:fetchNative,mount,notice,launch});
  document.addEventListener('submit',event=>{
    if ((event.target.getAttribute?.('method') || 'get').toLowerCase() === 'get') return;
    event.preventDefault(); event.stopImmediatePropagation();
  },true);
  document.addEventListener('htmx:beforeSwap',event=>{
    if (!globalThis.ChangeSagaStaticHTMX?.metadata(event.detail)) return;
    const template=document.createElement('template'); template.innerHTML=event.detail.serverResponse;
    mount(template.content); event.detail.serverResponse=template.innerHTML;
  });
  document.addEventListener('htmx:beforeProcessNode',event=>mount(event.detail.elt));
  const observer = new MutationObserver(records=>{ for (const record of records) for (const node of record.addedNodes) if (node.nodeType===1) { try { mount(node); } catch(error) { showError(error); } } });
  observer.observe(document.documentElement,{childList:true,subtree:true});
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded',launch,{once:true}); else void launch();
})();
