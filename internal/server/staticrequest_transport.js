/* A manifest/Response adapter only. It never replaces fetch or mounts content. */
(function () {
  'use strict';
  const nativeFetch = globalThis.fetch.bind(globalThis);
  const representations = new Set(['native-full', 'native-hx', 'native-hx-kept-shell', 'native-hx-replacement-shell', 'native-async', 'read-only-core', 'code-inspector-html', 'json', 'asset']);
  const pageRepresentations = new Set(['native-full', 'native-hx', 'native-hx-kept-shell', 'native-hx-replacement-shell', 'read-only-core']);
  const fail = message => { throw new TypeError('Static request: ' + message); };
  const inputKey = value => typeof value === 'string' && /^input:v1:sha256:[a-f0-9]{64}$/.test(value);
  const outputKey = value => typeof value === 'string' && /^sha256:[a-f0-9]{64}$/.test(value);
  // Go QueryEscape, rather than URLSearchParams' subtly different escaping.
  const queryEscape = value => encodeURIComponent(value).replace(/[!'()*]/g, c => '%' + c.charCodeAt(0).toString(16).toUpperCase()).replace(/%20/g, '+');
  const compare = (a, b) => {
    const aa = new TextEncoder().encode(a), bb = new TextEncoder().encode(b);
    for (let i = 0; i < Math.min(aa.length, bb.length); i++) if (aa[i] !== bb[i]) return aa[i] - bb[i];
    return aa.length - bb.length;
  };
  const encodeQuery = q => Object.keys(q).sort(compare).flatMap(k => q[k].map(v => queryEscape(k) + '=' + queryEscape(v))).join('&');
  const parseQuery = value => {
    const q = Object.create(null);
    for (const field of value.split('&')) {
      if (!field) continue;
      if (field.includes(';')) fail('unescaped semicolon in query');
      const at = field.indexOf('='), k = decodeURIComponent((at < 0 ? field : field.slice(0, at)).replace(/\+/g, ' '));
      const v = decodeURIComponent((at < 0 ? '' : field.slice(at + 1)).replace(/\+/g, ' '));
      (q[k] ||= []).push(v);
    }
    return q;
  };
  const canonicalPath = value => {
    if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//') || /[?#\\\x00\r\n]/.test(value)) fail('invalid logical path');
    // Match Go URL.EscapedPath segment escaping; encoded slash stays a segment.
    const decodedPath = value.split('/').map(segment => decodeURIComponent(segment)).join('/');
    if (decodedPath !== '/' && (decodedPath.endsWith('/') || decodedPath.includes('//') || decodedPath.split('/').some(s => s === '.' || s === '..'))) fail('noncanonical path');
    const segments = value.split('/').map(segment => {
      const decoded = decodeURIComponent(segment);
      if (decoded === '.' || decoded === '..' || /[\\\x00]/.test(decoded)) fail('invalid path segment');
      return encodeURIComponent(decoded).replace(/[!'()*]/g, c => '%' + c.charCodeAt(0).toString(16).toUpperCase()).replace(/%([0-9A-F]{2})/g, (escape, hex) => {
        const c = String.fromCharCode(parseInt(hex, 16));
        return /[$&+,;=:@]/.test(c) ? c : escape;
      });
    });
    if (segments.slice(1).some(s => s === '') && value !== '/') fail('noncanonical path');
    return segments.join('/');
  };
  const deepFreeze = value => {
    if (value && typeof value === 'object') { Object.values(value).forEach(deepFreeze); Object.freeze(value); }
    return value;
  };
  function createTransport(source, options = {}) {
    if (!options || typeof options !== 'object' || Object.keys(options).some(name => name !== 'mapLogicalRequest') || options.mapLogicalRequest !== undefined && typeof options.mapLogicalRequest !== 'function') fail('invalid transport options');
    const mapLogicalRequest = options.mapLogicalRequest;
    // A missing config is the only live mode. A supplied invalid config never
    // degrades to live endpoint requests on a headerless host.
    const live = source == null;
    let config, configError, provider;
    const entries = new Map(), absences = new Map(), redirects = new Map(), anchors = new Map(), flights = new Map();
    function key(path, query, representation) {
      if (!representations.has(representation)) fail('unsupported representation');
      const originalPath = path;
      path = canonicalPath(path);
      const known = config.query_names[path] || globalThis.ChangeSagaSharedHosted?.queryNames(config.hosted,path) || [];
      const firstNames = config.query_names[originalPath] || globalThis.ChangeSagaSharedHosted?.queryNames(config.hosted,originalPath) || [];
      const page = pageRepresentations.has(representation) && !originalPath.startsWith('/api/');
      const assetHint = representation === 'asset' && (originalPath.startsWith('/f/') || originalPath.includes('/visual/'));
      const q = Object.create(null);
      for (const [name, values] of Object.entries(query)) {
        if (!name || !Array.isArray(values) || !values.length || values.some(v => typeof v !== 'string')) fail('invalid semantic query');
        let v = values.slice();
        if (originalPath !== '/api/deprecations' && (firstNames.includes(name) || page && ['view','mode','file','ref'].includes(name) || assetHint && name === 'saga_aspect')) v = v.slice(0, 1);
        if (page && ['view','mode','file','ref'].includes(name)) {
          if (name === 'view' && !['saga','code','manifest','slides','change','all'].includes(v[0]) || name === 'mode' && !['code','saga'].includes(v[0])) fail('unknown native page state');
          continue;
        }
        if (assetHint && name === 'saga_aspect') {
          if (!/^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$/.test(v[0]) || !Number.isFinite(Number(v[0])) || Number(v[0]) <= 0) fail('invalid aspect hint');
          continue;
        }
        if (['_','visitor','token'].includes(name)) continue;
        q[name] = v;
      }
      if (path === '/api/deprecations') {
        if (Object.keys(q).some(name => !known.includes(name))) fail('unknown deprecation query');
        const first = name => q[name]?.[0] || '';
        if (first('compact') !== '1') {
          const normalized = Object.create(null);
          for (const name of ['target','ref','file','content_digest','deprecation']) if (first(name) && !(name === 'file' && first('ref'))) normalized[name] = [first(name)];
          if (first('children') === '1') normalized.children = ['1'];
          for (const name of Object.keys(q)) delete q[name];
          Object.assign(q, normalized);
        } else {
          const deprecation = !first('ref') && !first('file') && first('target') ? '' : first('deprecation');
          delete q.compact; delete q.deprecation;
          q.compact = ['1'];
          if (deprecation) q.deprecation = [deprecation];
        }
      } else {
        for (const [name,v] of Object.entries(q)) {
          if (v.length === 1 && (known.includes(name) && v[0] === '' || name === 'group' && ['/features','/roadmap'].includes(path) && v[0] === 'all' || name === 'mode' && path === '/api/coverage' && v[0] === 'code' || name === 'offset' && path.endsWith('/item-diffs') && v[0] === '0')) delete q[name];
        }
      }
      const encoded = encodeQuery(q);
      return representation + ' ' + path + (encoded ? '?' + encoded : '');
    }
    function headers(response) {
      if (!response || !Number.isInteger(response.status) || response.status < 200 || response.status > 599 || typeof response.media_type !== 'string' || !response.media_type || !Array.isArray(response.headers) || response.headers.length > 10) fail('malformed response envelope');
      const h = new Headers({'Content-Type':response.media_type}), seen = new Set();
      const admitted = ['x-change-saga-total','x-change-saga-returned','x-change-saga-has-more','x-change-saga-next-cursor','vary','retry-after','cache-control','content-security-policy','access-control-allow-origin','x-content-type-options'];
      for (const item of response.headers) {
        if (!item || typeof item.name !== 'string' || typeof item.value !== 'string' || !item.value || item.value.length > 4096 || /[\r\n\x00]/.test(item.value) || seen.has(item.name.toLowerCase()) || !admitted.includes(item.name.toLowerCase())) fail('malformed native response header');
        const name = item.name.toLowerCase(), value = item.value;
        if (['x-change-saga-total','x-change-saga-returned','retry-after'].includes(name) && !/^(?:0|[1-9]\d*)$/.test(value) || name === 'x-change-saga-has-more' && !['true','false'].includes(value) || name === 'cache-control' && !['no-cache','no-store','public, max-age=31536000, immutable','public, max-age=86400'].includes(value) || name === 'access-control-allow-origin' && value !== '*' || name === 'x-content-type-options' && value !== 'nosniff' || name === 'vary' && value.split(', ').some(n => !['HX-Request','HX-Target','HX-History-Restore-Request','X-Saga-Shell'].includes(n))) fail('invalid native header value');
        seen.add(item.name.toLowerCase()); h.set(item.name,item.value);
      }
      return h;
    }
    function validateEntry(entry) {
      const d = entry?.descriptor;
      if (!entry || !d || typeof entry.selector !== 'string' || !entry.selector || !inputKey(entry.expected_input) || entry.expected_input !== d.input || !outputKey(d.output) || d.version !== 1 || !Array.isArray(d.dependencies) || d.dependencies.some(v => !outputKey(v)) || !d.surface || !d.renderer || !d.content_type) fail('malformed native input/object receipt');
      const selector = JSON.parse(entry.selector);
      if (!selector || !selector.Kind || !selector.Args || selector.LogicalPath !== entry.request?.path || selector.Representation !== entry.request?.representation && entry.request?.representation !== 'json') fail('selector differs from request');
      const narrative = selector.Kind === 'narrative';
      if (d.surface.version !== 1 || d.surface.target !== (narrative ? selector.Args.target : entry.selector) || d.surface.representation !== (narrative ? 'narrative-html' : selector.Representation) || typeof d.renderer.id !== 'string' || !d.renderer.id || !Number.isInteger(d.renderer.format_version) || d.renderer.format_version <= 0) fail('descriptor differs from native surface identity');
      if (key(entry.request.path, entry.request.query || {}, entry.request.representation) !== entry.key) fail('entry key differs from native request: '+entry.key+' != '+key(entry.request.path, entry.request.query || {}, entry.request.representation));
      if (entry.response?.status !== (d.status || 200) || entry.response?.media_type !== d.content_type) fail('response differs from native descriptor');
      if (entry.response.policy === 'native-fragment-http-envelope-v1') {
        if (selector.Kind !== 'narrative' || selector.LogicalPath !== '/api/fragment' || d.headers?.length || entry.response.status !== 200 || entry.response.media_type !== 'text/html; charset=utf-8' || JSON.stringify(entry.response.headers) !== JSON.stringify([{name:'Cache-Control',value:'no-store'}])) fail('malformed legacy narrative HTTP envelope');
      } else if (entry.response.policy !== 'native-descriptor-http-envelope-v1' || JSON.stringify(entry.response.headers) !== JSON.stringify(d.headers || [])) fail('unsupported native response policy');
      headers(entry.response);
      if (entry.asset_payload !== undefined && (!entry.asset_payload || Object.keys(entry.asset_payload).some(name=>name!=='bytes') || typeof entry.asset_payload.bytes !== 'string' || !/^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(entry.asset_payload.bytes) || entry.request.representation !== 'asset' || !['native-asset','native-visual'].includes(selector.Kind) || !/^(?:text\/html|image\/svg\+xml|application\/xhtml\+xml|text\/xml|application\/xml)(?:;|$)/i.test(entry.response.media_type))) fail('invalid inert active-asset receipt');
      if (entry.response.status >= 300 || entry.response.status === 202) fail('noncompleted native object');
      const objectBase=config.object_base_path||config.base_path;
      if (canonicalPath(entry.object_url) !== entry.object_url || !entry.object_url.startsWith(objectBase) || entry.object_url === objectBase || entry.object_url.startsWith(config.base_path+'_saga/static-requests/')) fail('object outside immutable package placement');
    }
    try {
      if (!live) {
        config = JSON.parse(JSON.stringify(source));
        if (config.adapter !== 'static-request-v1' || typeof config.base_path !== 'string' || !config.base_path.endsWith('/') || (config.base_path !== '/' && canonicalPath(config.base_path.slice(0,-1)) !== config.base_path.slice(0,-1)) || !Array.isArray(config.entries) || !config.query_names || !Array.isArray(config.native_absences) || !Array.isArray(config.record_redirects)) fail('malformed configuration');
        if (config.object_base_path !== undefined && config.object_base_path !== '') {
          const objectBase=config.object_base_path;
          if(typeof objectBase!=='string'||!objectBase.endsWith('/')||(objectBase!=='/'&&canonicalPath(objectBase.slice(0,-1))!==objectBase.slice(0,-1)))fail('invalid same-origin object directory');
          const collision=(a,b)=>a.startsWith(b)||b.startsWith(a.replace(/\/$/,'')+'/');
          if(objectBase!==config.base_path&&['_saga/static-requests/','_saga/static-navigation/','_saga/static-htmx/','_saga/static-directories/'].some(ns=>collision(objectBase,config.base_path+ns)))fail('object directory overlaps trusted bootstrap namespace');
        }
        for (const names of Object.values(config.query_names)) if (!Array.isArray(names) || names.some(n => typeof n !== 'string') || new Set(names).size !== names.length) fail('malformed query contract');
        const placements = new Map();
        for (const entry of config.entries) {
          validateEntry(entry);
          if (entries.has(entry.key) || placements.has(entry.object_url) && placements.get(entry.object_url) !== entry.descriptor.output) fail('ambiguous manifest entry');
          entries.set(entry.key,entry); placements.set(entry.object_url,entry.descriptor.output);
        }
        for (const url of placements.keys()) {
          for (let cut = url.lastIndexOf('/'); cut > 0; cut = url.lastIndexOf('/',cut-1)) {
            if (placements.has(url.slice(0,cut))) fail('immutable object placement is also a file ancestor');
          }
        }
        for (const absence of config.native_absences) {
          const selector = JSON.parse(absence.selector);
          if (!inputKey(absence.expected_input) || absence.request?.path !== '/api/change' || absence.request?.representation !== 'native-async' || selector.Kind !== 'history-change' || selector.LogicalPath !== '/api/change' || selector.Representation !== 'native-async' || selector.Args?.Target !== '' || absence.mode !== 'none' || absence.status !== 404 || absence.media_type !== 'text/plain; charset=utf-8' || absence.body !== 'Observing has no change; open the Saga with --against to compare.\n' || absence.reason !== absence.body.slice(0,-1) || JSON.stringify(absence.headers) !== JSON.stringify([{name:'X-Content-Type-Options',value:'nosniff'}])) fail('malformed native absence');
          headers(absence);
          const k = key(absence.request.path,absence.request.query || {},absence.request.representation);
          if (entries.has(k) || absences.has(k)) fail('ambiguous absence'); absences.set(k,absence);
        }
        for (const redirect of config.record_redirects) {
          if (canonicalPath(redirect.path) !== redirect.path || typeof redirect.target !== 'string' || !redirect.target.startsWith('/') || redirect.target.startsWith('//') || !Array.isArray(redirect.responses) || redirects.has(redirect.path)) fail('malformed redirect receipt');
          for (const response of redirect.responses) if (!['native-full','native-hx'].includes(response.representation) || ![204,302].includes(response.status) || response.location !== undefined && response.location !== redirect.target || response.hx_redirect !== undefined && ![redirect.path,redirect.target].includes(response.hx_redirect)) fail('malformed redirect variant');
          redirects.set(redirect.path,redirect);
        }
        if (config.hosted) {
          if (!globalThis.ChangeSagaSharedHosted || config.entries.length) fail('hosted transport requires its trusted provider and uncompleted catalog');
          provider = ChangeSagaSharedHosted.createProvider(config.hosted,config.base_path,{
            path:value=>typeof value==='string'&&canonicalPath(value)===value,key,validateEntry,
            checkEntry:entry=>{const prior=entries.get(entry.key);if(prior&&JSON.stringify(prior)!==JSON.stringify(entry))fail('conflicting immutable entry');},
            install:entry=>entries.set(entry.key,entry)
          });
        }
        if (config.anchor_index) {
          const index = config.anchor_index;
          if (index.version !== 1 || index.rule !== 'native-anchor-exact-then-owner-suffix-v1' || !outputKey(index.input_digest) || !Array.isArray(index.entries)) fail('unsupported anchor receipt');
          for (const anchor of index.entries) {
            if (!anchor.anchor || anchors.has(anchor.anchor)) fail('ambiguous anchor');
            const anchorKey=key('/api/locate',{anchor:[anchor.anchor]},'json');
            const entry = entries.get(anchorKey) || provider?.reference(anchorKey);
            if (!entry || entry.selector !== anchor.selector) fail('anchor missing concrete native object');
            anchors.set(anchor.anchor,entry);
          }
        }
        deepFreeze(config);
      }
    } catch (error) { configError = error; }

    function resolvePreparedRequest(logicalRequest) {
      if (live) return null;
      if (configError) throw configError;
      if (!logicalRequest || typeof logicalRequest !== 'object' || !representations.has(logicalRequest.representation)) fail('explicit logical request representation required');
      if (logicalRequest.url !== undefined && logicalRequest.path !== undefined) fail('ambiguous native path and physical URL');
      const nativePath = logicalRequest.url === undefined;
      const raw = logicalRequest.url ?? logicalRequest.path;
      if (typeof raw !== 'string') fail('logical URL required');
      if (nativePath && (!raw.startsWith('/') || raw.startsWith('//'))) fail('native path must be root relative');
      if (raw.startsWith('#') || /^(?:data|blob):/i.test(raw)) return null;
      if (/[\r\n\x00\\]/.test(raw)) fail('invalid logical URL');
      // Inspect raw path before URL() can erase dot segments.
      let value = raw;
      if (/^[a-z][a-z0-9+.-]*:/i.test(value) || value.startsWith('//')) {
        const url = new URL(value,location.href);
        if (url.origin !== location.origin || !['http:','https:'].includes(url.protocol)) return null;
        if (url.username || url.password) fail('credentials in logical URL');
        value = value.replace(/^(?:[a-z][a-z0-9+.-]*:)?\/\/[^/?#]*/i,'') || '/';
        if (value.startsWith('?') || value.startsWith('#')) value = '/' + value;
      }
      if (!value.startsWith('/')) fail('absolute logical path required');
      const hashAt = value.indexOf('#');
      const fragment = hashAt < 0 ? '' : value.slice(hashAt);
      if (hashAt >= 0) value = value.slice(0, hashAt);
      const queryAt = value.indexOf('?');
      let path = queryAt < 0 ? value : value.slice(0,queryAt);
      let query = parseQuery(queryAt < 0 ? '' : value.slice(queryAt+1));
      if (logicalRequest.query !== undefined) {
        if (queryAt >= 0 || !logicalRequest.query || typeof logicalRequest.query !== 'object') fail('ambiguous query source');
        for (const [name, values] of Object.entries(logicalRequest.query)) query[name] = values;
      }
      const prefix = config.base_path.slice(0,-1);
      // The configured directory itself is the physical root entry. Accept its
      // one trailing slash before validating the remaining native logical path.
      const normalizedPath = canonicalPath(!nativePath && path === config.base_path ? path.slice(0,-1) || '/' : path);
      if (!nativePath && prefix && (normalizedPath === prefix || normalizedPath.startsWith(prefix+'/'))) {
        // Compare escaped canonical prefixes, but retain the original endpoint
        // spelling for native Key's first-value/default semantics.
        const prefixSegments = prefix.split('/').length - 1;
        path = '/' + path.split('/').slice(prefixSegments+1).join('/');
      }
      const rawQuery = logicalRequest.query === undefined ? (queryAt < 0 ? '' : value.slice(queryAt+1)) : encodeQuery(query);
      const logicalURL = location.origin + prefix + canonicalPath(path) + (rawQuery ? '?' + rawQuery : '') + fragment;
      const cloneQuery = value => {
        if (!value || typeof value !== 'object' || Array.isArray(value)) fail('invalid mapped semantic query');
        const copy = Object.create(null);
        for (const [name,values] of Object.entries(value)) {
          if (!name || !Array.isArray(values) || !values.length || values.some(v => typeof v !== 'string')) fail('invalid mapped semantic query');
          copy[name] = values.slice();
        }
        return copy;
      };
      // Assembly may explicitly separate local controls from a finite native
      // variant. Its immutable prefix-stripped DTO stays distinct from original
      // metadata, and cannot bypass entry/input/body validation.
      const nativeRequest = deepFreeze({path,query:cloneQuery(query),representation:logicalRequest.representation,hxBoosted:!!logicalRequest.hxBoosted});
      const mapped = mapLogicalRequest ? mapLogicalRequest(nativeRequest, Object.freeze({logicalRequest,logicalURL})) : nativeRequest;
      if (!mapped || typeof mapped !== 'object' || Object.keys(mapped).some(name => !['path','query','representation','hxBoosted'].includes(name)) || mapped.hxBoosted !== undefined && typeof mapped.hxBoosted !== 'boolean') fail('mapper must synchronously return a native request');
      let mappedRequest = deepFreeze({path:mapped.path,query:cloneQuery(mapped.query || {}),representation:mapped.representation,hxBoosted:!!mapped.hxBoosted});
      let requestKey = key(mappedRequest.path,mappedRequest.query,mappedRequest.representation);
      path = canonicalPath(mappedRequest.path); // mapped paths are logical; no second prefix removal
      query = mappedRequest.query;
      const resolved = extra => Object.freeze({key:requestKey,logicalRequest,logicalURL,mappedRequest,...extra});
      let entry = entries.get(requestKey);
      if (!entry && ['native-full','native-hx-kept-shell','native-hx-replacement-shell','read-only-core'].includes(mappedRequest.representation)) {
        const parts=path.split('/'), candidate=cloneQuery(query);
        if (parts.length===4 && parts[1]==='technical' && parts[3]) {
          let changed=false;
          if (parts[2]==='whiteboards' && candidate.focus?.[0]) {delete candidate.focus;changed=true;}
          if (['system','component'].includes(parts[2]) && /^sha256[:-][a-f0-9]{64}$/.test(candidate.content_digest?.[0]||'')) {const value=candidate.content_digest[0];candidate.content_digest=[(value[6]===':'?'sha256-':'sha256:')+value.slice(7)];changed=true;}
          if(changed){const alternate=key(path,candidate,mappedRequest.representation), selected=entries.get(alternate), reference=selected||provider?.reference(alternate);if(reference){entry=selected;requestKey=alternate;mappedRequest=deepFreeze({path:reference.request.path,query:cloneQuery(reference.request.query||{}),representation:reference.request.representation,hxBoosted:!!mapped.hxBoosted});}}
        }
      }
      if (entry) return resolved({kind:'object',entry,objectURL:entry.object_url,response:entry.response});
      const nativeOutcome = provider?.nativeOutcome(mappedRequest);
      if (nativeOutcome) return resolved(nativeOutcome);
      const absence = absences.get(requestKey);
      if (absence) return resolved({kind:'native-absence',entry:absence,response:absence,body:absence.body});
      const redirect = redirects.get(path);
      if (redirect) {
        if (encodeQuery(query)) fail('unsupported redirect query');
        const variant = redirect.responses.find(r => r.representation === mappedRequest.representation && !!r.hx_boosted === mappedRequest.hxBoosted);
        if (!variant) fail('unsupported redirect representation');
        // These are native navigation receipts, not completed body descriptors.
        // The navigation adapter owns following them and consuming entry-v3's
        // __saga_static_request handoff. Do not invent a 302 body or 204 MIME.
        return resolved({kind:'native-redirect',entry:redirect,redirect:variant});
      }
      if (path === '/api/locate' && mappedRequest.representation === 'json' && config.anchor_index) {
        if (Object.keys(query).some(k => !['anchor','_','visitor','token'].includes(k))) fail('unsupported anchor query');
        const anchor = query.anchor?.[0] || '';
        let owner = anchor;
        while (owner) {
          const found = anchors.get(owner);
          if (found) {const selected=entries.get(found.key);if(!selected&&provider)throw provider.pending(found.key);return resolved({kind:'object',entry:selected||found,objectURL:(selected||found).object_url,response:(selected||found).response});}
          const cut = owner.lastIndexOf('--');
          if (cut <= 0) break;
          owner = owner.slice(0,cut);
        }
        if(anchor&&provider&&config.hosted?.adapter==='shared-hosted-v3')throw provider.pending(requestKey);
        return resolved({kind:'native-anchor-error',response:{status:anchor ? 404 : 400,media_type:'text/plain; charset=utf-8',headers:[{name:'X-Content-Type-Options',value:'nosniff'}]},body:(anchor ? 'unknown anchor' : 'missing anchor')+'\n'});
      }
      if (provider) {const error=provider.pending(requestKey);error.logicalResolution=resolved({kind:'pending'});throw error;}
      fail('missing prepared variant ' + requestKey);
    }
    function nativeResponse(resolved, bytes) {
      const response = new Response([204,205,304].includes(resolved.response.status) ? null : bytes, {status:resolved.response.status,headers:headers(resolved.response)});
      function annotate(r) {
        const clone = r.clone.bind(r);
        Object.defineProperties(r,{logicalRequest:{value:resolved.logicalRequest},preparedRequest:{value:resolved},url:{value:resolved.logicalURL},clone:{value:() => annotate(clone())}});
        return r;
      }
      return annotate(response);
    }
    function readObject(resolved, signal, deduplicate) {
      if (signal?.aborted) return Promise.reject(signal.reason ?? new DOMException('Aborted','AbortError'));
      const id = resolved.objectURL+'\x00'+resolved.entry.descriptor.output;
      let flight = deduplicate && flights.get(id);
      if (!flight) {
        const controller = new AbortController();
        flight = {controller,users:0,done:false};
        const current = flight;
        current.promise = (async () => {
          let body;
          if (resolved.entry.asset_payload !== undefined) {
            const binary = atob(resolved.entry.asset_payload.bytes);
            body = Uint8Array.from(binary,character=>character.charCodeAt(0)).buffer;
          } else {
            const result = await nativeFetch(resolved.objectURL,{method:'GET',credentials:'same-origin',redirect:'error',signal:controller.signal});
            if (result.status !== 200 || result.redirected) fail('immutable object fetch failed ('+result.status+')');
            body = await result.arrayBuffer();
          }
          const digest = await crypto.subtle.digest('SHA-256',body);
          const actual = 'sha256:'+Array.from(new Uint8Array(digest),n=>n.toString(16).padStart(2,'0')).join('');
          if (actual !== resolved.entry.descriptor.output) fail('immutable object digest mismatch');
          return body;
        })().finally(() => { current.done = true; if (flights.get(id) === current) flights.delete(id); });
        if (deduplicate) flights.set(id,current);
      }
      flight.users++;
      return new Promise((resolve,reject) => {
        let done = false;
        const settle = (callback,value) => {
          if (done) return; done = true;
          signal?.removeEventListener('abort',abort);
          flight.users--;
          if (!flight.users && !flight.done) { if (flights.get(id) === flight) flights.delete(id); flight.controller.abort(); }
          callback(value);
        };
        const abort = () => settle(reject,signal.reason ?? new DOMException('Aborted','AbortError'));
        signal?.addEventListener('abort',abort,{once:true});
        flight.promise.then(bytes => settle(resolve,bytes),error => settle(reject,error));
      });
    }
    async function preparedFetch(logicalRequest, options) {
      if (live) return nativeFetch(logicalRequest,options);
      const init = options || {};
      if (Object.keys(init).some(k => !['signal','method','deduplicate'].includes(k)) || init.method !== undefined && init.method !== 'GET' || init.deduplicate !== undefined && typeof init.deduplicate !== 'boolean') fail('unsupported static fetch options');
      if (init.signal !== undefined && init.signal !== null && !(init.signal instanceof AbortSignal)) fail('invalid AbortSignal');
      if (init.signal?.aborted) throw init.signal.reason ?? new DOMException('Aborted','AbortError');
      const resolved = await prepareRequest(logicalRequest,options?.signal);
      if (!resolved) fail('URL is not a logical native endpoint');
      if (resolved.kind === 'native-redirect') fail('redirect requires the navigation adapter');
      const body = resolved.kind === 'object' ? await readObject(resolved,init.signal,init.deduplicate !== false) : resolved.body;
      if (init.signal?.aborted) throw init.signal.reason ?? new DOMException('Aborted','AbortError');
      return nativeResponse(resolved,body);
    }
    async function prepareRequest(logicalRequest,signal) {
      try { return resolvePreparedRequest(logicalRequest); }
      catch(error) {
        if (error.name !== 'SharedHostedNotReady' || typeof error.prepare !== 'function') throw error;
        await error.prepare(signal);
        return resolvePreparedRequest(logicalRequest);
      }
    }
    return Object.freeze({resolvePreparedRequest,preparedFetch,prepareRequest,
      preparedEntries:()=>[...entries.values()],
      routeCatalog:()=>provider?.routes||config?.entries||[],
      delivery:()=>provider?.delivery()||null});
  }
  globalThis.ChangeSagaStaticRequests = Object.freeze({...createTransport(globalThis.__changeSagaStaticRequests),createTransport});
})();
