/* Static-only htmx 2.0.11 hooks. No fetch/XHR replacement and no renderer. */
(function () {
  'use strict';
  const fail = message => { throw new TypeError('Static htmx: ' + message); };
  const freeze = value => { if (value && typeof value === 'object') { Object.values(value).forEach(freeze); Object.freeze(value); } return value; };
  // beforeOnLoad is synchronous. Verify UTF-8 native HTML before allowing htmx
  // to continue its OWN response handling, history choice, OOB and swap code.
  // WebCrypto cannot suspend this cancelable event; it remains used by the
  // separate preparedFetch transport, never by replacing htmx's real XHR.
  function sha256(text) {
    const bytes = new TextEncoder().encode(text), length = bytes.length;
    const data = new Uint8Array(((length + 9 + 63) >> 6) << 6);
    data.set(bytes); data[length] = 128;
    const view = new DataView(data.buffer);
    view.setUint32(data.length - 8, Math.floor(length / 0x20000000));
    view.setUint32(data.length - 4, length * 8);
    const constants = [], initial = [];
    for (let candidate = 2; constants.length < 64; candidate++) {
      let prime = true;
      for (let divisor = 2; divisor * divisor <= candidate; divisor++) if (candidate % divisor === 0) { prime = false; break; }
      if (!prime) continue;
      if (initial.length < 8) initial.push((Math.sqrt(candidate) % 1 * 0x100000000) | 0);
      constants.push((Math.cbrt(candidate) % 1 * 0x100000000) | 0);
    }
    const rotate = (x, n) => (x >>> n) | (x << (32 - n));
    const words = new Int32Array(64), hash = initial.slice();
    for (let offset = 0; offset < data.length; offset += 64) {
      for (let i = 0; i < 64; i++) {
        if (i < 16) words[i] = view.getInt32(offset + i * 4);
        else {
          const x = words[i-15], y = words[i-2];
          words[i] = words[i-16] + (rotate(x,7)^rotate(x,18)^(x>>>3)) + words[i-7] + (rotate(y,17)^rotate(y,19)^(y>>>10));
        }
      }
      let [a,b,c,d,e,f,g,h] = hash;
      for (let i = 0; i < 64; i++) {
        const t1 = (h + (rotate(e,6)^rotate(e,11)^rotate(e,25)) + ((e&f)^(~e&g)) + constants[i] + words[i]) | 0;
        const t2 = ((rotate(a,2)^rotate(a,13)^rotate(a,22)) + ((a&b)^(a&c)^(b&c))) | 0;
        h=g; g=f; f=e; e=(d+t1)|0; d=c; c=b; b=a; a=(t1+t2)|0;
      }
      [a,b,c,d,e,f,g,h].forEach((value,i) => { hash[i] = (hash[i] + value)|0; });
    }
    return 'sha256:' + hash.map(value => (value>>>0).toString(16).padStart(8,'0')).join('');
  }
  function createTransport(source, options = {}) {
    const live = source == null, handlers = [], records = new WeakMap(), continuations = new WeakMap(), failures = new WeakMap(), preflights = new Set();
    let config, requests, configError, installed = false;
    const shells = new Map();
    try {
      if (Object.keys(options).some(name => !['requests','mapLogicalRequest','fullDocumentURL'].includes(name)) || options.requests && options.mapLogicalRequest) fail('ambiguous resolver options');
      if (options.requests !== undefined && typeof options.requests?.resolvePreparedRequest !== 'function' || options.fullDocumentURL !== undefined && typeof options.fullDocumentURL !== 'function') fail('invalid navigation integration');
      if (!live) {
        config = freeze(JSON.parse(JSON.stringify(source)));
        if (config.adapter !== 'static-htmx-v1' || !Array.isArray(config.shells) || !globalThis.ChangeSagaStaticRequests) fail('missing typed configuration/request transport');
        requests = options.requests || ChangeSagaStaticRequests.createTransport(config.requests, options.mapLogicalRequest ? {mapLogicalRequest:options.mapLogicalRequest} : {});
        if (typeof requests.resolvePreparedRequest !== 'function') fail('missing prepared request resolver');
        for (const shell of config.shells) {
          const entry = config.requests.entries.find(entry => entry.key === shell.key);
          if (!entry || !['native-hx-kept-shell','native-hx-replacement-shell'].includes(entry.request.representation) || shell.input !== entry.expected_input || shell.output !== entry.descriptor.output || typeof shell.version !== 'string' || entry.request.representation === 'native-hx-kept-shell' && !shell.version || shells.has(shell.key)) fail('invalid exact shell receipt');
          shells.set(shell.key,shell);
        }
        for (const entry of config.requests.entries) if (['native-hx-kept-shell','native-hx-replacement-shell'].includes(entry.request.representation) && !shells.has(entry.key)) fail('missing exact shell receipt');
      }
    } catch (error) { configError = error; }
    function metadata(detail) { return records.get(detail?.requestConfig || detail) || null; }
    function logicalURL(detail) { return metadata(detail)?.logicalURL || detail?.pathInfo?.requestPath || detail?.path; }
    function responseHeader(detail, name) {
      const record = metadata(detail);
      if (!record) return detail?.xhr?.getResponseHeader(name) ?? null;
      if (name.toLowerCase() === 'content-type') return record.resolved.response.media_type;
      return record.resolved.response.headers.find(header => header.name.toLowerCase() === name.toLowerCase())?.value ?? null;
    }
    function resolve(url, representation, boosted = false) {
      if (configError) throw configError;
      return requests.resolvePreparedRequest({url,representation,hxBoosted:boosted});
    }
    function follow(url, representation, boosted = false) {
      const visited = new Set();
      for (let count = 0; count < 16; count++) {
        if (visited.has(url)) fail('native redirect cycle');
        visited.add(url);
        let resolved;
        // Alias receipts own only native-hx/native-full, not a fabricated body
        // in a kept/replacement shell representation.
        if (representation !== 'native-full') {
          try { resolved = resolve(url,'native-hx',boosted); } catch (_) { /* exact body representation follows */ }
        }
        resolved ||= resolve(url,representation,boosted);
        if (!resolved) fail('URL is outside the native static request contract');
        if (resolved.kind !== 'native-redirect') return resolved;
        // A boosted record alias's HX-Redirect can point back to itself. The
        // validated receipt's target is the native final destination, not a
        // reason to issue the forbidden alias XHR or invent a 204 response.
        url = location.origin + config.requests.base_path.slice(0,-1) + resolved.entry.target;
        if (!url.includes('#')) url += new URL(resolved.logicalURL).hash;
      }
      fail('native redirect chain exceeds bound');
    }
    function documentURL(url) {
      let resolved;
      try {resolved=follow(url,'native-full');}
      catch(error){if(error.name!=='SharedHostedNotReady'||!config.requests.hosted||!error.logicalResolution)throw error;resolved=error.logicalResolution;}
      if (resolved.kind !== 'pending' && (resolved.kind !== 'object' || resolved.response.status !== 200 || !/^text\/html(?:;|$)/i.test(resolved.response.media_type))) fail('no completed full-document fallback');
      const logical = new URL(resolved.logicalURL);
      const nativePath = logical.pathname.slice(config.requests.base_path.length-1) || '/';
      let placement = resolved.objectURL;
      if (options.fullDocumentURL) {
        // The navigation owner supplies only its trusted launcher's concrete
        // path. Native objects remain byte-identical, fetched and verified by
        // that launcher; they never receive injected bootstrap bytes.
        placement = options.fullDocumentURL(resolved);
        if (typeof placement !== 'string' || !placement.startsWith(config.requests.base_path) || placement.startsWith('//') || /[?#\\\x00\r\n]/.test(placement)) fail('invalid full-document launcher placement');
        const segments = placement.split('/').slice(1).map(segment => decodeURIComponent(segment));
        if (segments.some(segment => !segment || segment === '.' || segment === '..' || /[/\\\x00\r\n]/.test(segment))) fail('invalid full-document launcher path');
      }
      const concrete = new URL(placement,location.href);
      if (concrete.origin !== location.origin || concrete.pathname !== placement) fail('noncanonical full-document placement');
      // The next bootstrap owns consuming this existing entry-v3 handoff.
      // Append without URLSearchParams re-encoding the native query bytes.
      concrete.search = logical.search + (logical.search ? '&' : '?') +
        '__saga_static_request=' + encodeURIComponent(nativePath + logical.search + logical.hash);
      concrete.hash = logical.hash;
      return concrete.href;
    }
    function showError(error, url, target) {
      const host = target?.isConnected ? target : document.body;
      failures.get(host)?.remove();
      const box = document.createElement('div');
      box.setAttribute('role','alert'); box.tabIndex = -1; box.dataset.sagaStaticError = '';
      box.style.cssText = 'color:#1f2328;background:#fff;border:1px solid #8c959f;border-radius:6px;padding:12px 16px;margin:12px';
      const text = document.createElement('p'); text.textContent = 'This prepared view could not be loaded. ' + error.message;
      text.style.margin = '0 0 12px';
      box.append(text);
      let fallback = null;
      try { fallback = documentURL(url); } catch (_) { /* no fake logical route */ }
      if (fallback) {
        const link = document.createElement('a'); link.href = fallback; link.setAttribute('hx-boost','false'); link.textContent = 'Open the full prepared page'; box.append(link);
        link.style.color = '#0969da';
      }
      // A refused boosted navigation leaves the current page on screen. Its
      // explanation must be in view, not appended below a long native page.
      host.prepend(box);
      failures.set(host,box);
      requestAnimationFrame(()=>{
        if(!box.isConnected||failures.get(host)!==box)return;
        box.focus({preventScroll:true});
        box.scrollIntoView({block:'center',behavior:'instant'});
      });
      document.dispatchEvent(new CustomEvent('saga:staticRequestError',{detail:{error,logicalURL:url,fallback,target:host}}));
      return box;
    }
    function preservePaths(detail) {
      const record = metadata(detail);
      if (!record || !detail.pathInfo) return;
      detail.pathInfo.requestPath = record.logicalURL;
      detail.pathInfo.finalRequestPath = record.logicalURL;
      detail.pathInfo.responsePath = record.logicalURL;
      detail.pathInfo.anchor = new URL(record.logicalURL).hash.slice(1);
    }
    function shellFor(key) { return shells.get(key) || requests.delivery?.()?.shells.find(shell=>shell.key===key); }
    function pending(error,detail,url,continuation) {
      const run=()=>{
        if (!continuation || continuations.get(detail.elt)!==continuation || continuation.controller.signal.aborted) return;
        preflights.add(continuation.controller);
        void error.prepare(continuation.controller.signal).then(()=>{
          if(continuations.get(detail.elt)===continuation&&!continuation.controller.signal.aborted) continuation.issueRequest(true);
        }).catch(async failure=>{
          if(continuation.controller.signal.aborted)return;
          // Full and partial native publications are independent. A validated
          // Full page can open normally while its replacement shell is pending.
          // Never hide an invalid binding/object behind this fallback.
          if(failure.name==='SharedHostedNotReady'&&detail.target?.id==='page') {
            try {
              const full=await requests.prepareRequest({url,representation:'native-full'},continuation.controller.signal);
              if(continuation.controller.signal.aborted)return;
              if(full.kind==='object'&&full.response.status===200&&/^text\/html(?:;|$)/i.test(full.response.media_type)) {
                location.assign(documentURL(url));return;
              }
            } catch(fullError) {
              if(continuation.controller.signal.aborted)return;
              if(fullError.name!=='SharedHostedNotReady')failure=fullError;
            }
          }
          const box=showError(failure,url,detail.target);
          const retry=document.createElement('button');retry.type='button';retry.textContent='Retry this captured request';
          retry.onclick=()=>{box.remove();run();};box.append(retry);
        }).finally(()=>preflights.delete(continuation.controller));
      };
      run();
    }
    function configure(event) {
      if (live) return;
      const detail = event.detail;
      let url = detail.path;
      try {
        if (configError) throw configError;
        if (detail.verb.toLowerCase() !== 'get' || !detail.useUrlParams) fail('only native read-only GET requests can be prepared');
        // Keep raw URL spelling until the accepted resolver validates it.
        // URL() here would erase dot segments before that validation.
        if (typeof detail.path !== 'string') fail('native logical URL required');
        const hashAt = detail.path.indexOf('#');
        const fragment = hashAt < 0 ? '' : detail.path.slice(hashAt);
        const rawPath = hashAt < 0 ? detail.path : detail.path.slice(0,hashAt);
        // Match pinned htmx's GET serialization of configRequest.parameters.
        // Preserve path query and ordered repeated values; every cleared value
        // is first included in the explicit logical request sent to resolver.
        const query = Object.create(null), encoded = [];
        const fields = detail.parameters instanceof FormData ? [...detail.parameters] :
          Object.entries(detail.parameters).flatMap(([name,value]) => (Array.isArray(value) ? value : [value]).map(item => [name,item]));
        for (const [name,item] of fields) {
          if (typeof item !== 'string') fail('non-text GET parameter');
          encoded.push(encodeURIComponent(name) + '=' + encodeURIComponent(item));
          (query[name] ||= []).push(item);
        }
        // htmx uses encodeURIComponent (%20), not URLSearchParams (+), and
        // appends without re-encoding an existing native URL's raw query.
        url = rawPath + (encoded.length ? (rawPath.includes('?') ? '&' : '?') + encoded.join('&') : '') + fragment;
        const keptShell = document.querySelector('#changed-files-panel')?.dataset.sagaShell;
        let resolved, representation;
        const page = detail.target?.id === 'page' || detail.headers['HX-History-Restore-Request'] === 'true';
        if (page) {
          // Snapshot the actual native shell before any resolver/mapper runs.
          // appjs adds this header later in its own document listener.
          detail.headers['X-Saga-Shell'] = keptShell ?? '';
          resolved = follow(url,'native-hx-replacement-shell',!!detail.boosted);
          const shell = shellFor(resolved.key);
          if (!shell) fail('page has no captured replacement-shell receipt');
          if (shell.version && keptShell === shell.version) {
            resolved = follow(url,'native-hx-kept-shell',!!detail.boosted);
            if (shellFor(resolved.key)?.version !== keptShell) fail('kept shell differs from captured target shell');
          }
          representation = resolved.mappedRequest.representation;
        } else {
          // Hosted owners are admitted before they have completed entries.
          // Consult their closed Go rules without normalizing the raw path;
          // follow() still owns all request/query/mapping validation below.
          let nativePath = url.split(/[?#]/,1)[0];
          if (nativePath.startsWith(location.origin+'/')) nativePath=nativePath.slice(location.origin.length);
          const prefix=config.requests.base_path.slice(0,-1);
          if (prefix && (nativePath===prefix || nativePath.startsWith(prefix+'/'))) nativePath=nativePath.slice(prefix.length)||'/';
          const admitted=globalThis.ChangeSagaSharedHosted?.representations?.(config.requests.hosted,nativePath);
          const explicit = detail.elt?.getAttribute('data-saga-static-representation');
          const representations=admitted ?? (requests.routeCatalog?.() || config.requests.entries).map(entry=>entry.request.representation);
          const candidates = explicit ? [explicit] : [...new Set(representations.filter(rep=>!['native-full','native-hx','native-hx-kept-shell','native-hx-replacement-shell','json','asset'].includes(rep)))];
          const matches = []; let waiting;
          for (const candidate of candidates) { try { const match = follow(url,candidate,!!detail.boosted); if (match?.kind === 'object' && /^text\/html(?:;|$)/i.test(match.response.media_type)) matches.push(match); } catch (error) { if(error.name==='SharedHostedNotReady')waiting ||= error; } }
          if (waiting) throw waiting;
          if (matches.length !== 1) fail('missing or ambiguous prepared lazy HTML variant');
          resolved = matches[0]; representation = resolved.mappedRequest.representation;
        }
        if (resolved.kind !== 'object' || resolved.response.status !== 200 || !/^text\/html;\s*charset=utf-8$/i.test(resolved.response.media_type)) fail('htmx requires completed native UTF-8 HTML');
        const record = Object.freeze({originalPath:detail.path,parameters:freeze(query),representation,keptShell:keptShell ?? null,logicalURL:resolved.logicalURL,resolved});
        records.set(detail,record);
        detail.path = resolved.objectURL;
        detail.parameters = {};
      } catch (error) {
        event.preventDefault();
        if (error.name === 'SharedHostedNotReady' && config.requests.hosted) {
          event.stopImmediatePropagation();
          pending(error,detail,url,continuations.get(detail.elt));
        } else showError(error,url,detail.target);
      }
    }
    function beforeLoad(event) {
      if (live) return;
      preservePaths(event.detail);
      const record = metadata(event.detail);
      if (!record) return;
      try {
        const xhr = event.detail.xhr;
        if (xhr.status !== 200 || new URL(xhr.responseURL).href !== new URL(record.resolved.objectURL,location.href).href) fail('immutable object request failed or redirected');
        if (sha256(xhr.responseText) !== record.resolved.entry.descriptor.output) fail('immutable HTML digest mismatch');
      } catch (error) { event.preventDefault(); showError(error,record.logicalURL,event.detail.target); }
    }
    function restoreHistory(event) {
      if (live) return false;
      event.preventDefault();
      let url = event.detail.path;
      if (typeof url === 'string' && !url.includes('#')) url += location.hash;
      try { location.replace(documentURL(url)); }
      catch (error) { showError(error,url,event.detail.historyElt); }
      return true;
    }
    function install() {
      if (installed || live) return;
      installed = true;
      const on = (name,handler) => { document.addEventListener(name,handler); handlers.push([name,handler]); };
      if (config?.requests?.hosted && !configError) {
        on('htmx:confirm',event=>{
          const detail=event.detail;
          continuations.get(detail.elt)?.controller.abort();
          continuations.set(detail.elt,{issueRequest:detail.issueRequest,controller:new AbortController()});
        });
        for (const name of ['htmx:abort','htmx:beforeCleanupElement']) on(name,event=>continuations.get(event.detail?.elt||event.target)?.controller.abort());
      }
      on('htmx:configRequest',configure);
      on('htmx:beforeRequest',event => preservePaths(event.detail));
      on('htmx:beforeOnLoad',beforeLoad);
      on('htmx:beforeHistoryUpdate',event => { const record = metadata(event.detail); if (record) event.detail.history.path = record.logicalURL; });
      on('htmx:historyCacheMiss',restoreHistory);
      // Stop the native app's live direct-error navigation only for our mapped
      // requests; the visible error provides a validated full-document link.
      for (const name of ['htmx:sendError','htmx:responseError','htmx:timeout']) on(name,event => {
        const record = metadata(event.detail);
        if (!record) return;
        preservePaths(event.detail); event.preventDefault(); event.stopImmediatePropagation();
        showError(new Error('The prepared object request failed.'),record.logicalURL,event.detail.target);
      });
    }
    function uninstall() { for(const controller of preflights)controller.abort();preflights.clear();for (const [name,handler] of handlers) document.removeEventListener(name,handler); handlers.length = 0; installed = false; }
    return Object.freeze({metadata,logicalURL,responseHeader,documentURL,restoreHistory,install,uninstall});
  }
  const navigation = globalThis.ChangeSagaStaticNavigation;
  const adapter = createTransport(globalThis.__changeSagaStaticHTMX, navigation
    ? {requests:navigation.requests ?? null,fullDocumentURL:navigation.fullDocumentURL ?? null}
    : globalThis.SagaStaticDirectories ? {mapLogicalRequest:SagaStaticDirectories.mapLogicalRequest} : {});
  globalThis.ChangeSagaStaticHTMX = Object.freeze({...adapter,createTransport});
  adapter.install();
})();
