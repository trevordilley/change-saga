function(config) {
  'use strict';
  const rules = new Map(config.directories.map(rule => [rule.path + '\n' + rule.representation, rule]));
  let current = null;
  let nativeFilter = null;
  const prepared = new WeakSet();
  const nativeGroupLinks = new WeakMap();
  const origin = 'https://saga.invalid';
  function logicalURL(value) {
    if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//')) throw new Error('Directory request must be a logical root-relative URL');
    const url = new URL(value, origin);
    if (url.origin !== origin) throw new Error('External directory request');
    if (url.pathname !== value.split(/[?#]/, 1)[0]) throw new Error('Directory URL path must already be canonical');
    return url;
  }
  function selection(value, representation) {
    const url = logicalURL(value);
    const rule = rules.get(url.pathname + '\n' + representation);
    if (!rule) return null;
    const allowed = new Set(['q', 'archived', 'view', 'mode', 'file', 'ref', '_', 'visitor', 'token']);
    if (rule.path === '/features' || rule.path === '/roadmap') allowed.add('group');
    if (rule.path === '/reviews') allowed.add('details');
    if (rule.path === '/deprecations') for (const key of ['state', 'scope', 'page']) allowed.add(key);
    for (const key of url.searchParams.keys()) if (!allowed.has(key)) throw new Error('Unsupported directory query: ' + key);
    let group = url.searchParams.get('group') || '';
    if (group === 'all') group = '';
    const details = url.searchParams.get('details') || '';
    if (details && details !== 'all') throw new Error('Unsupported review details');
    const variant = rule.variants.find(item => item.group === group && item.details_all === (details === 'all'));
    if (!variant) throw new Error('Directory variant was not prepared');
    return {url, rule, variant};
  }
  function resolveRequest(value, representation) {
    const selected = selection(value, representation);
    if (!selected) return value;
    const url = new URL(selected.url);
    // These values are applied to complete native DOM, never to a substitute
    // filtered response. Structural group/details choices stay finite requests.
    for (const key of ['q', 'archived']) url.searchParams.delete(key);
    if (selected.rule.path === '/deprecations') for (const key of ['state', 'scope', 'page']) url.searchParams.delete(key);
    if (selected.variant.group === '') url.searchParams.delete('group');
    else url.searchParams.set('group', selected.variant.group);
    return url.pathname + url.search + url.hash;
  }
  // Transport passes this fixed DTO only after its one prefix normalization.
  // Do not feed the original absolute publication URL back through this mapper.
  function mapLogicalRequest(request) {
    if (!rules.has(request.path + '\n' + request.representation)) return request;
    const url = logicalURL(request.path);
    for (const [name, values] of Object.entries(request.query || {})) {
      if (!Array.isArray(values) || values.some(value => typeof value !== 'string')) throw new Error('Directory query requires ordered string arrays');
      for (const value of values) url.searchParams.append(name, value);
    }
    const mapped = logicalURL(resolveRequest(url.pathname + url.search, request.representation));
    const query = Object.create(null);
    for (const [name, value] of mapped.searchParams) (query[name] ||= []).push(value);
    return {...request, path: mapped.pathname, query};
  }
  function deprecationFilter(root, url) {
    const form = root.querySelector('.deprecation-filters');
    if (!form) return;
    for (const key of ['q', 'state', 'scope', 'page']) {
      const input = form.elements.namedItem(key);
      if (input) input.value = url.searchParams.get(key) || (key === 'state' ? 'all' : '');
    }
    const needle = (url.searchParams.get('q') || '').toLowerCase();
    const state = url.searchParams.get('state') || '';
    const scope = url.searchParams.get('scope') || '';
    const page = url.searchParams.get('page') || '';
    const pageNotice = root.querySelector('[data-deprecation-page]');
    if (pageNotice) {
      pageNotice.hidden = !page;
      pageNotice.querySelector('[data-deprecation-page-label]').textContent = 'On ' + page;
      pageNotice.querySelector('[data-deprecation-page-clear]').href = config.base_path + 'deprecations';
    }
    let shown = 0;
    for (const row of root.querySelectorAll('[data-deprecation-result]')) {
      const pages = JSON.parse(row.dataset.deprecationPages);
      const matches = (!state || state === 'all' || row.dataset.deprecationState === state) &&
        (!scope || row.dataset.deprecationScope === scope || row.dataset.deprecationScope === 'mixed') &&
        (!page || pages.includes(page)) && row.dataset.deprecationSearch.toLowerCase().includes(needle);
      row.hidden = !matches;
      if (matches) shown++;
    }
    const count = root.querySelector('[data-deprecation-count]');
    if (count) count.textContent = shown + ' recorded ' + (shown === 1 ? 'deprecation' : 'deprecations');
    const none = root.querySelector('[data-deprecation-none]');
    if (none) none.hidden = shown !== 0;
  }
  function apply(root, url) {
    for (const directory of root.querySelectorAll('[data-directory]')) {
      const input = directory.querySelector('[data-directory-filter]');
      if (input) input.value = url.searchParams.get('q') || '';
      const archived = directory.querySelector('[data-directory-archived]');
      if (archived) archived.checked = url.searchParams.get('archived') === 'show';
      nativeFilter(directory);
      const clear = directory.querySelector('.directory-filter-clear');
      if (clear) {
        clear.hidden = !(url.searchParams.get('q') || url.searchParams.get('archived') === 'show');
        const reset = new URL(url);
        reset.searchParams.delete('q'); reset.searchParams.delete('archived');
        clear.href = locationFor(reset);
      }
    }
    deprecationFilter(root, url);
    // Native grouping stays native markup; carry local filter state to the
    // selected prepared grouping rather than resetting the user's search.
    for (const link of (root.ownerDocument || root).querySelectorAll('[data-feature-group-control] a')) {
      if (!nativeGroupLinks.has(link)) nativeGroupLinks.set(link, link.getAttribute('data-saga-native-group-href') || link.getAttribute('href'));
      const target = logicalURL(nativeGroupLinks.get(link));
      if (target.pathname !== url.pathname) continue;
      for (const key of ['q', 'archived']) {
        target.searchParams.delete(key);
        if (url.searchParams.has(key)) target.searchParams.set(key, url.searchParams.get(key));
      }
      link.href = config.base_path + target.pathname.slice(1) + target.search;
    }
  }
  function locationFor(url) { return config.base_path + url.pathname.slice(1) + url.search + url.hash; }
  function update(url, push) {
    selection(url.pathname + url.search + url.hash, current.representation);
    current.url = url;
    if (push) history.pushState({...history.state, sagaDirectory: true}, '', locationFor(url));
    apply(current.root, url);
  }
  function mount(root, filter) {
    nativeFilter = filter || nativeFilter;
    if (!current || !nativeFilter) return;
    current.root = root;
    apply(root, current.url);
    if (prepared.has(root)) return;
    prepared.add(root);
    function change(event) {
      const form = event.target.closest?.('.directory-filter,.deprecation-filters');
      if (!form || !root.contains(form) || current.root !== root) return;
      const url = new URL(current.url);
      const keys = form.matches('.deprecation-filters') ? ['q', 'state', 'scope', 'page'] : ['q', 'archived'];
      for (const key of keys) {
        const input = form.elements.namedItem(key);
        // A page filter can come from an incoming link although the captured
        // unfiltered form has no hidden page input; preserve it until cleared.
        if (!input) continue;
        const value = input.type === 'checkbox' ? (input.checked ? input.value : '') : input.value;
        url.searchParams.delete(key);
        if (value) url.searchParams.set(key, value);
      }
      update(url, true);
    }
    root.addEventListener('input', change);
    root.addEventListener('submit', event => {
      if (event.target.matches('.directory-filter,.deprecation-filters')) { event.preventDefault(); change(event); }
    });
    root.addEventListener('click', event => {
      const allPages = event.target.closest?.('[data-deprecation-page-clear]');
      if (allPages && root.contains(allPages)) {
        event.preventDefault(); update(logicalURL('/deprecations'), true); return;
      }
      const clear = event.target.closest?.('.directory-filter-clear');
      if (!clear || !root.contains(clear)) return;
      event.preventDefault();
      const url = new URL(current.url);
      for (const key of ['q', 'archived']) url.searchParams.delete(key);
      update(url, true);
    });
  }
  function activate(options) {
    const selected = selection(options.logicalURL, options.representation);
    current = selected ? {url: selected.url, representation: options.representation, root: options.root || document, navigate: options.navigate} : null;
    if (current && nativeFilter) mount(current.root);
    return Boolean(current);
  }
  addEventListener('popstate', () => {
    if (!current) return;
    const prefix = config.base_path;
    if (!location.pathname.startsWith(prefix)) return;
    const next = '/' + location.pathname.slice(prefix.length) + location.search + location.hash;
    const selected = selection(next, current.representation);
    if (!selected) return;
    const before = resolveRequest(current.url.pathname + current.url.search, current.representation);
    const after = resolveRequest(next, current.representation);
    if (before !== after) {
      // Structural changes require a different prepared native variant. The
      // navigation adapter may mount it; ordinary browser reload is the fallback,
      // never filtering the previous group's DOM as though it were equivalent.
      if (current.navigate) current.navigate(next); else location.reload();
      return;
    }
    update(selected.url, false);
  });
  return Object.freeze({resolveRequest, mapLogicalRequest, activate, mount});
}
