package server

const appJavaScript = `(() => {
  // The explicit native caller seam preserves live fetch arguments verbatim.
  // Static navigation selects only completed catalog representations.
  const staticNavigation = globalThis.ChangeSagaStaticNavigation;
  const fetchNative = (input, init, representation) => staticNavigation
    ? staticNavigation.fetch(input, init, representation) : fetch(input, init);
  const q = (selector, root = document) => root.querySelector(selector);
  const qa = (selector, root = document) => [...root.querySelectorAll(selector)];
  document.addEventListener('click', event => {
    qa('[data-feature-group-control][open]').forEach(menu => {
      if (!menu.contains(event.target)) menu.open = false;
    });
  });
  document.addEventListener('keydown', event => {
    if (event.key !== 'Escape') return;
    const menu = event.target.closest?.('[data-feature-group-control][open]');
    if (menu) { menu.open = false; q('summary', menu)?.focus(); }
  });
  let activeFragment = null;
  let diffLayout = 'inline';
  let drawerOpener = null;
  let drawerRestore = null;
  let referenceRequest = null;
  // Element note popover state; see "Element notes" below.
  let notePopover = null;
  let noteOwner = null;
  let noteHideTimer = 0;
  let notePointer = null;
  let noteFocusQuiet = false;
  let noteDrawerHotspot = null;
  const slideDiffPreviewReasons = new WeakMap();

  const slideStoryPreviewReasons = new WeakMap();
  function setSlideStoryPreview(target, reason, visible) {
    const button = target?.closest?.('[data-open-stories]');
    const fragment = button?.closest('.fragment');
    if (!fragment?.closest('[data-deck-slide]') || button.closest('.fragment-head')?.parentElement !== fragment) return;
    let reasons = slideStoryPreviewReasons.get(fragment);
    if (!reasons) { reasons = new Set(); slideStoryPreviewReasons.set(fragment, reasons); }
    if (visible) reasons.add(reason); else reasons.delete(reason);
    fragment.classList.toggle('preview-linked-stories', reasons.size > 0);
  }

  function slideDiffSummaryButton(node) {
    const button = node?.closest?.('.diff-button');
    const fragment = button?.closest?.('.fragment');
    if (!button || !fragment?.closest('[data-deck-slide]')) return null;
    return button.closest('.fragment-head')?.parentElement === fragment ? button : null;
  }

  function setSlideDiffPreview(button, reason, visible) {
    const fragment = slideDiffSummaryButton(button)?.closest('.fragment');
    if (!fragment) return;
    let reasons = slideDiffPreviewReasons.get(fragment);
    if (!reasons) {
      reasons = new Set();
      slideDiffPreviewReasons.set(fragment, reasons);
    }
    if (visible) reasons.add(reason);
    else reasons.delete(reason);
    fragment.classList.toggle('preview-linked-items', reasons.size > 0);
  }

  function landmarkOwnsDiffs(target) {
    const template = q('[data-landmark-affordance-template]', target);
    return Boolean(template?.content.querySelector('[data-open-diffs],[data-target-code-href],[data-plan-drawer]'));
  }

  function markLandmarkDiffOwnership(target, visual) {
    if (!visual) return;
    const ownsCode = landmarkOwnsDiffs(target);
    visual.dataset.landmarkHasDiffs = String(ownsCode);
    visual.dataset.landmarkHasDocumentation = String(Boolean(q('[data-landmark-affordance-template]', target)?.content.querySelector('[data-documentation-target]')));
    visual.dataset.landmarkHasStories = String(Boolean(q('[data-landmark-affordance-template]', target)?.content.querySelector('[data-open-stories]')));
  }

  function activateLandmarkCode(visual) {
    const control = q('[data-documentation-target]', visual) || q('[data-open-diffs],[data-target-code-href],[data-plan-drawer]', visual);
    if (!control) return false;
    control.click();
    return true;
  }

  // The deck viewer a reader is looking at: a review's own deck on its page,
  // or the shell's viewer of embedded decks, loaded on demand and kept from
  // page to page.
  function currentDeckViewer() { return q('#page [data-deck-viewer]') || q('#view-slides [data-deck-viewer]'); }

  // slideViewName is the view the current deck viewer is shown in.
  function slideViewName() { return q('#page [data-deck-viewer]') || !q('[data-view="slides"]') ? 'saga' : 'slides'; }

  function deckViewerSlides() {
    const viewer = currentDeckViewer();
    return viewer ? qa('[data-deck-slide]', viewer) : [];
  }

  function viewerDeckSlides(slide) {
    const slides = deckViewerSlides();
    if (!slide?.dataset.deckTarget) return slides;
    return slides.filter(candidate => candidate.dataset.deckTarget === slide.dataset.deckTarget);
  }

  function deckViewerActive() {
    const surface = currentDeckViewer();
    const view = surface?.closest('[data-view]');
    return Boolean(surface && (!view || view.classList.contains('active')));
  }

  function activateDeckSlide(index, updateHash = false, face = null) {
    const slides = deckViewerSlides();
    if (!slides.length) return;
    hideNote();
    qa('.fragment.preview-linked-items').forEach(fragment => fragment.classList.remove('preview-linked-items'));
    qa('.fragment.preview-linked-stories').forEach(fragment => {
      fragment.classList.remove('preview-linked-stories');
      slideStoryPreviewReasons.delete(fragment);
    });
    const bounded = Math.max(0, Math.min(slides.length - 1, index));
    slides.forEach((slide, current) => {
      const active = current === bounded;
      slide.hidden = !active;
      slide.classList.toggle('active', active);
      slide.setAttribute('aria-hidden', String(!active));
    });
    const active = slides[bounded];
    const shell = active.closest('[data-deck-viewer]');
    setDeckFace(face || (shell.dataset.deckFace === 'front' ? 'front' : 'back'), shell);
    document.dispatchEvent(new CustomEvent('deck-slide-activated', {detail:{viewer:shell, slide:active}}));
    const position = q('[data-slide-position]', shell);
    const deckTitle = q('[data-slide-deck-title]', shell);
    const slideTitle = q('[data-current-slide-title]', shell);
    const deckSlides = viewerDeckSlides(active);
    const deckIndex = deckSlides.indexOf(active);
    if (position) position.textContent = (deckIndex + 1) + ' / ' + deckSlides.length;
    if (deckTitle) deckTitle.textContent = active.dataset.deckTitle || '';
    if (slideTitle) slideTitle.textContent = active.dataset.slideTitle || '';
    if (updateHash) q('[data-slide-thumbnail][aria-current="true"]')?.scrollIntoView({block:'nearest'});
    const previous = q('[data-slide-previous]', shell);
    const next = q('[data-slide-next]', shell);
    if (previous) previous.disabled = deckIndex === 0;
    if (next) next.disabled = deckIndex === deckSlides.length - 1;
    if (updateHash) {
      const anchor = q('.fragment', active)?.id;
      if (anchor) history.replaceState(history.state, '', location.pathname + location.search + '#' + encodeURIComponent(anchor));
    }
    replayDiagramReveal(active);
    loadSlideFrames(active);
    const fragment = q('.fragment', active);
    const targetCodeButton = q(':scope > .fragment-head [data-target-code-href]', fragment);
    if (targetCodeButton) void hydrateTargetCodeSummary(targetCodeButton);
    positionLandmarkHotspots();
  }

  function stepDeckSlide(delta) {
    if (currentDeckViewer()?.dataset.deckFace === 'overview') return;
    const slides = deckViewerSlides();
    const active = slides.find(slide => !slide.hidden);
    if (!active) return;
    const deckSlides = viewerDeckSlides(active);
    const current = deckSlides.indexOf(active);
    const target = deckSlides[Math.max(0, Math.min(deckSlides.length - 1, current + delta))];
    const index = slides.indexOf(target);
    if (index >= 0) activateDeckSlide(index, true);
  }

  function syncDeckSlideForHash() {
    if (openDeckOverviewFromHash()) return;
    const slides = deckViewerSlides();
    if (!slides.length) { setDeckFace('overview'); return; }
    const id = decodeURIComponent(location.hash.replace(/^#/, ''));
    const requested = id ? document.getElementById(id)?.closest?.('[data-deck-slide]') : null;
    const view = slides[0].closest('[data-view]');
    if (view && !view.classList.contains('active') && !requested) return;
    activateDeckSlide(requested ? slides.indexOf(requested) : Math.max(0, slides.findIndex(slide => !slide.hidden)), false, requested ? 'back' : null);
  }

  function syncSlidePresentation() {
    const body = document.body;
    if (!body?.classList) return;
    const active = Boolean(document.fullscreenElement) || body.classList.contains('presentation-fallback');
    body.classList.toggle('presentation-mode', active);
    qa('[data-slide-present]').forEach(button => button.setAttribute('aria-pressed', String(active)));
    const exit = q('[data-slide-exit-presentation]');
    if (exit) exit.hidden = !active;
    globalThis.requestAnimationFrame?.(positionLandmarkHotspots);
  }

  async function toggleSlidePresentation() {
    if (document.fullscreenElement) {
      await document.exitFullscreen();
      return;
    }
    if (document.body.classList.contains('presentation-fallback')) {
      document.body.classList.remove('presentation-fallback');
      syncSlidePresentation();
      return;
    }
    if (q('.diff-drawer.open')) closeDrawer();
    try {
      if (!document.documentElement.requestFullscreen) throw new Error('fullscreen unavailable');
      await document.documentElement.requestFullscreen();
    } catch (_) {
      document.body.classList.add('presentation-fallback');
      syncSlidePresentation();
    }
  }

  const languageKeywords = {
    go: new Set('break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var'.split(' ')),
    javascript: new Set('async await break case catch class const continue debugger default delete do else export extends finally for from function get if import in instanceof let new of return set static super switch this throw try typeof var void while with yield'.split(' ')),
    python: new Set('and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield'.split(' ')),
    ruby: new Set('alias and begin break case class def defined do else elsif end ensure false for if in module next nil not or redo rescue retry return self super then true undef unless until when while yield'.split(' ')),
    shell: new Set('case do done elif else esac fi for function if in select then time until while'.split(' ')),
    generic: new Set('class const enum false function interface let new null private public return static struct true type var void'.split(' '))
  };

  async function copyPermalink(button) {
    const url = new URL(location.href);
    url.hash = (button.dataset.copyLink || '').replace(/^#/, '');
    try {
      if (!navigator.clipboard?.writeText) throw new Error('clipboard unavailable');
      await navigator.clipboard.writeText(url.toString());
    } catch (_) {
      const input = document.createElement('textarea');
      input.value = url.toString();
      input.setAttribute('readonly', '');
      input.style.position = 'fixed';
      input.style.opacity = '0';
      document.body.append(input);
      input.select();
      document.execCommand('copy');
      input.remove();
    }
    button.classList.add('copied');
    button.setAttribute('aria-label', 'Link copied');
    setTimeout(() => {
      button.classList.remove('copied');
      button.setAttribute('aria-label', 'Copy link');
    }, 1400);
  }

  function markExactText(target, exact, className = '', prefix = '', suffix = '') {
    if (!target || !exact) return null;
    const walker = document.createTreeWalker(target, NodeFilter.SHOW_TEXT);
    const nodes = [];
    let text = '';
    let node;
    while (node = walker.nextNode()) {
      nodes.push({node, start: text.length, end: text.length + node.data.length});
      text += node.data;
    }
    let offset = 0;
    while ((offset = text.indexOf(exact, offset)) >= 0) {
      const before = text.slice(0, offset);
      const after = text.slice(offset + exact.length);
      if ((!prefix || before.endsWith(prefix)) && (!suffix || after.startsWith(suffix))) {
        const first = nodes.find(item => item.end > offset);
        const last = nodes.find(item => item.end >= offset + exact.length);
        if (!first || !last) return null;
        const range = document.createRange();
        range.setStart(first.node, offset - first.start);
        range.setEnd(last.node, offset + exact.length - last.start);
        const mark = document.createElement('mark');
        if (className) mark.className = className;
        mark.append(range.extractContents());
        range.insertNode(mark);
        return mark;
      }
      offset += exact.length;
    }
    return null;
  }

  function cloneLandmarkAffordance(target) {
    return q('[data-landmark-affordance-template]', target)?.content.cloneNode(true) || null;
  }

  function normalizedMeasuredRegion(rect, rootRect) {
    if (!rect || !rootRect.width || !rootRect.height || (!rect.width && !rect.height)) return null;
    // A thin path or small glyph should still be easy to discover with a
    // pointer. Explicit --hotspot geometry remains the escape hatch when the
    // author's desired interaction area differs from the rendered bounds.
    const minimumX = 24 / rootRect.width;
    const minimumY = 24 / rootRect.height;
    const paddingX = 6 / rootRect.width;
    const paddingY = 6 / rootRect.height;
    const centerX = (rect.left + rect.right) / 2;
    const centerY = (rect.top + rect.bottom) / 2;
    const width = Math.min(1, Math.max(rect.width / rootRect.width + paddingX * 2, minimumX));
    const height = Math.min(1, Math.max(rect.height / rootRect.height + paddingY * 2, minimumY));
    const x = Math.max(0, Math.min(1 - width, (centerX - rootRect.left) / rootRect.width - width / 2));
    const y = Math.max(0, Math.min(1 - height, (centerY - rootRect.top) / rootRect.height - height / 2));
    return {x, y, width, height};
  }

  function appendAutomaticLandmarkHotspot(fragment, target, region) {
    const stage = q('.fragment-stage', fragment);
    if (!stage || q('[data-landmark-visual="' + CSS.escape(target.dataset.landmarkAnchor) + '"]', stage)) return;
    const visual = document.createElement('div');
    visual.className = 'landmark-hotspot';
    // A callout marks a surprise about an element another Item usually
    // explains: its hotspot lets clicks through, and its own badge sits at the
    // element's bottom-left, clear of that Item's controls.
    if (target.dataset.itemKind === 'callout') visual.classList.add('callout-hotspot');
    visual.dataset.landmarkVisual = target.dataset.landmarkAnchor;
    visual.dataset.autoLandmarkHotspot = 'true';
    visual.dataset.elementId = target.dataset.elementId;
    if (target.dataset.planTaskState) visual.dataset.planTaskState = target.dataset.planTaskState;
    visual.dataset.x = String(region.x);
    visual.dataset.y = String(region.y);
    visual.dataset.width = String(region.width);
    visual.dataset.height = String(region.height);
    markLandmarkDiffOwnership(target, visual);
    const affordance = cloneLandmarkAffordance(target);
    if (affordance) visual.append(affordance);
    stage.append(visual);
  }

  // ----- Slide frames -----
  // Only the active slide and its immediate neighbours load frames. Hidden
  // decks must never consume the connections needed by page navigation.
  const frameSource = frame => frame.dataset.sagaLogicalSrc || frame.getAttribute('src') || frame.dataset.frameSrc || '';
  const frameQueue = [];
  const framePreparations = new WeakMap();
  const frameErrors = new WeakMap();
  const maxFramesLoading = 2;
  let framesLoading = 0;
  document.addEventListener('load', event => {
    if (event.target instanceof HTMLIFrameElement) event.target.dataset.frameLoaded = 'true';
  }, true);

  function loadFrame(frame) {
    const source = frame.dataset.frameSrc;
    if (!source || !frame.isConnected) return;
    if (staticNavigation?.prepareResourceURL) {
      void loadPreparedFrame(frame, source);
      return;
    }
    delete frame.dataset.frameSrc;
    framesLoading++;
    let finished = false;
    const finish = () => {
      if (finished) return;
      finished = true;
      framesLoading--;
      pumpFrames();
    };
    frame.addEventListener('load', finish, {once: true});
    // A frame that never finishes does not hold the others back.
    setTimeout(finish, 5000);
    if (staticNavigation) frame.dataset.sagaLogicalSrc = source;
    frame.src = staticNavigation ? staticNavigation.resourceURL(source) : source;
  }

  async function loadPreparedFrame(frame, source) {
    const prior = framePreparations.get(frame);
    if (prior?.source === source && !prior.controller.signal.aborted) return;
    prior?.controller.abort();
    frameErrors.get(frame)?.remove();
    const controller = new AbortController(), scope = pageScope.signal;
    const abort = () => controller.abort(scope.reason);
    scope.addEventListener('abort', abort, {once: true});
    if (scope.aborted) abort();
    const preparation = {source, controller};
    framePreparations.set(frame, preparation);
    frame.dataset.sagaLogicalSrc = source;
    framesLoading++;
    let finished = false, navigating = false;
    const finish = () => {
      if (finished) return;
      finished = true;
      framesLoading--;
      pumpFrames();
    };
    // As with native frame loading, a slow frame cannot hold its neighbours.
    setTimeout(finish, 5000);
    try {
      const delivery = await staticNavigation.prepareResourceURL(source, true, {signal:controller.signal});
      if (controller.signal.aborted || !frame.isConnected || frame.dataset.frameSrc !== source) return;
      delete frame.dataset.frameSrc;
      frame.addEventListener('load', finish, {once: true});
      navigating = true;
      frame.src = delivery;
    } catch (error) {
      if (controller.signal.aborted || !frame.isConnected || frame.dataset.frameSrc !== source) return;
      const box = document.createElement('div');
      box.dataset.preparedFrameError = '';
      box.setAttribute('role', 'alert');
      box.style.cssText = 'color:#1f2328;background:#fff;border:1px solid #8c959f;border-radius:6px;padding:12px 16px;margin:12px';
      const text = document.createElement('p');
      text.style.margin = '0 0 12px';
      text.textContent = error.name === 'SharedHostedNotReady' ? 'This slide is not ready yet. Retry after publication.' : 'This prepared slide could not be loaded.';
      const retry = document.createElement('button');
      retry.type = 'button'; retry.textContent = 'Retry this slide';
      retry.onclick = () => { box.remove(); loadFrame(frame); };
      box.append(text, retry);
      frame.after(box);
      frameErrors.set(frame, box);
    } finally {
      scope.removeEventListener('abort', abort);
      if (framePreparations.get(frame) === preparation) framePreparations.delete(frame);
      if (!navigating) finish();
      if (!controller.signal.aborted && frame.isConnected && frame.dataset.frameSrc && frame.dataset.frameSrc !== source) loadFrame(frame);
    }
  }

  function pumpFrames() {
    while (framesLoading < maxFramesLoading && frameQueue.length) loadFrame(frameQueue.shift());
  }

  // loadSlideFrames puts a slide's frames first, and its neighbours' next.
  function loadSlideFrames(slide) {
    frameQueue.length = 0;
    const slides = viewerDeckSlides(slide);
    const index = slides.indexOf(slide);
    const unqueue = frame => { const at = frameQueue.indexOf(frame); if (at >= 0) frameQueue.splice(at, 1); };
    [slides[index + 1], slides[index - 1]].filter(Boolean).forEach(neighbour => qa('iframe[data-frame-src]', neighbour).forEach(frame => {
      unqueue(frame);
      frameQueue.unshift(frame);
    }));
    qa('iframe[data-frame-src]', slide).forEach(frame => { unqueue(frame); loadFrame(frame); });
    pumpFrames();
  }

  // SVG slides created by the CLI have a .svg entrypoint. The aspect query is
  // also present for viewBox-based SVGs, including renamed assets and review
  // visuals.
  function svgFrame(frame) {
    const source = new URL(frameSource(frame), location.href);
    return source.pathname.toLowerCase().endsWith('.svg') || source.searchParams.has('saga_aspect');
  }

  // setFrameHash points a slide frame at a fragment of its document. The
  // frames are sandboxed on an opaque origin, so the fragment is the only
  // thing this page can change in them.
  function setFrameHash(frame, hash) {
    const base = frame.dataset.landmarkBase || frameSource(frame).split('#')[0];
    frame.dataset.landmarkBase = base;
    const url = new URL(base, location.href);
    url.hash = hash;
    if (frame.dataset.frameSrc) { frame.dataset.frameSrc = url.toString(); loadFrame(frame); }
    else {
      const delivery = staticNavigation ? staticNavigation.resourceURL(url.toString()) : url.toString();
      if (staticNavigation) frame.dataset.sagaLogicalSrc = url.toString();
      if (frame.src !== delivery) frame.src = delivery;
    }
  }

  // A generated diagram with a reveal fades in while its frame targets a
  // reveal anchor, and shows its finished drawing otherwise. Each time a
  // different slide is shown its diagrams replay: targeting the anchor a
  // frame already shows would not restart the animation, so the two anchors
  // alternate. An element landmark activated afterwards retargets the frame,
  // which shows the finished drawing with that element.
  const revealAnchors = ['diagram-reveal', 'diagram-reveal-replay'];
  let revealedSlide = null;
  function replayDiagramReveal(slide) {
    // Inline compositions use the same renderer-authored reveal steps. Keep
    // their finished drawing for reduced motion and cancel stale replays.
    if (slide.matches('[data-whiteboard-view]')) {
      const focused = slide.dataset.whiteboardFocused;
      const scope = focused ? (qa('[data-frame-detail]', slide).find(node => node.dataset.frameDetail === focused)
        || qa('[data-instance-path]', slide).find(node => node.dataset.instancePath === focused)) : q('[data-whiteboard-viewport] > svg', slide);
      for (const node of qa('[data-reveal-step]', slide)) node.getAnimations().forEach(animation => animation.cancel());
      if (!scope || matchMedia('(prefers-reduced-motion: reduce)').matches) return;
      const nodes = qa('[data-reveal-step]', scope);
      const steps = [...new Set(nodes.map(node => Number(node.dataset.revealStep)).filter(step => step > 0))].sort((a,b) => a-b);
      const interval = Math.min(350, 5000 / Math.max(1,steps.length-1));
      for (const node of nodes) {
        const rank = steps.indexOf(Number(node.dataset.revealStep));
        if (rank >= 0) node.animate([{opacity:0},{opacity:1}], {duration:500, delay:rank*interval, fill:'backwards'});
      }
      return;
    }
    if (slide === revealedSlide) return;
    revealedSlide = slide;
    qa('[data-fragment-frame]', slide).filter(svgFrame).forEach(frame => {
      const current = new URL(frameSource(frame), location.href).hash.slice(1);
      setFrameHash(frame, revealAnchors[current === revealAnchors[0] ? 1 : 0]);
    });
  }

  // whenFrameLoaded runs once the frame's document has arrived, so a second
  // read of the same file comes from the browser's cache.
  function whenFrameLoaded(frame, run) {
    if (frame.dataset.frameLoaded) { run(); return; }
    const settle = () => {
      frame.removeEventListener('load', settle);
      removeEventListener('load', settle);
      run();
    };
    frame.addEventListener('load', settle);
    if (document.readyState !== 'complete') addEventListener('load', settle);
  }

  function sanitizeSVGMeasurementClone(svg) {
    // Measurement never needs executable or navigable content. Keeping this
    // clone inert preserves the iframe sandbox while still letting the browser
    // account for groups, paths, text, and transforms via normal SVG layout.
    // querySelectorAll excludes the root, whose attributes need the same policy.
    svg.querySelectorAll('script,foreignObject').forEach(node => node.remove());
    [svg, ...svg.querySelectorAll('*')].forEach(node => [...node.attributes].forEach(attribute => {
      const name = attribute.name.toLowerCase();
      if (name.startsWith('on') || ((name === 'href' || name.endsWith(':href')) && !attribute.value.startsWith('#'))) node.removeAttribute(attribute.name);
    }));
  }

  async function prepareSVGElementHotspots(fragment) {
    const frame = q('[data-fragment-frame]', fragment);
    const targets = qa('[data-landmark-target][data-landmark-type="element"]', fragment)
      .filter(target => target.dataset.elementId && !q('[data-landmark-visual="' + CSS.escape(target.dataset.landmarkAnchor) + '"]', fragment));
    const noteTargets = qa('[data-element-note-target]', fragment)
      .filter(target => target.dataset.elementId && !q('[data-element-note-visual="' + CSS.escape(target.dataset.elementId) + '"]', fragment));
    if (!frame || (targets.length === 0 && noteTargets.length === 0)) return;
    await new Promise(resolve => whenFrameLoaded(frame, resolve));
    if (!fragment.isConnected) return;
    if (!svgFrame(frame)) return;
    const sourceURL = new URL(frameSource(frame), location.href);
    sourceURL.hash = '';
    const response = await fetchNative(sourceURL, {credentials:'same-origin'}, 'asset');
    if (!response.ok) return;
    const parsed = new DOMParser().parseFromString(await response.text(), 'image/svg+xml');
    if (parsed.querySelector('parsererror') || parsed.documentElement.localName !== 'svg') return;
    const svg = document.importNode(parsed.documentElement, true);
    sanitizeSVGMeasurementClone(svg);
    const viewBox = svg.viewBox?.baseVal;
    if (!viewBox || !(viewBox.width > 0) || !(viewBox.height > 0)) return;
    const measure = document.createElement('div');
    measure.setAttribute('aria-hidden', 'true');
    measure.style.cssText = 'position:absolute;left:-100000px;top:0;visibility:hidden;pointer-events:none;overflow:hidden';
    svg.removeAttribute('width');
    svg.removeAttribute('height');
    svg.style.width = '1000px';
    svg.style.height = (1000 * viewBox.height / viewBox.width) + 'px';
    const shadow = measure.attachShadow({mode:'closed'});
    shadow.append(svg);
    document.body.append(measure);
    const rootRect = svg.getBoundingClientRect();
    targets.forEach(target => {
      const element = svg.querySelector('#' + CSS.escape(target.dataset.elementId));
      const region = normalizedMeasuredRegion(element?.getBoundingClientRect(), rootRect);
      if (region) appendAutomaticLandmarkHotspot(fragment, target, region);
    });
    // Larger note hotspots go first, so a node's note stays reachable inside
    // the group around it.
    noteTargets
      .map(target => ({target, region: normalizedMeasuredRegion(svg.querySelector('#' + CSS.escape(target.dataset.elementId))?.getBoundingClientRect(), rootRect)}))
      .filter(entry => entry.region)
      .sort((a, b) => b.region.width * b.region.height - a.region.width * a.region.height)
      .forEach(entry => appendNoteHotspot(fragment, entry.target, entry.region));
    measure.remove();
    positionLandmarkHotspots();
  }

  // A callout that shares its element or region with another Item lets
  // clicks through to that Item's hotspot; only its badge takes the pointer.
  function markSharedCallouts(stage) {
    const place = visual => visual.dataset.elementId || [visual.dataset.x, visual.dataset.y, visual.dataset.width, visual.dataset.height].join(',');
    const others = new Set(qa('.landmark-hotspot[data-landmark-visual]:not(.callout-hotspot)', stage).map(place));
    qa('.landmark-hotspot.callout-hotspot', stage).forEach(visual => visual.classList.toggle('callout-shared', others.has(place(visual))));
  }

  function positionLandmarkHotspots() {
    qa('.fragment-stage').forEach(stage => {
      markSharedCallouts(stage);
      const media = q('.fragment-frame,.fragment-image', stage);
      if (!media) return;
      const stageRect = stage.getBoundingClientRect();
      const mediaRect = media.getBoundingClientRect();
      qa('.landmark-hotspot', stage).forEach(visual => {
        visual.style.left = (mediaRect.left - stageRect.left + Number(visual.dataset.x) * mediaRect.width) + 'px';
        visual.style.top = (mediaRect.top - stageRect.top + Number(visual.dataset.y) * mediaRect.height) + 'px';
        visual.style.width = (Number(visual.dataset.width) * mediaRect.width) + 'px';
        visual.style.height = (Number(visual.dataset.height) * mediaRect.height) + 'px';
      });
      raiseInnerNotes(stage);
      placeNoteControls(stage);
    });
  }

  const contains = (outer, inner) => inner.left >= outer.left - 1 && inner.top >= outer.top - 1 && inner.right <= outer.right + 1 && inner.bottom <= outer.bottom + 1;

  // A note on an element inside a group or region an Item selects would sit
  // beneath that Item's hotspot, reachable only by Tab; it is lifted above.
  function raiseInnerNotes(stage) {
    const items = qa('.landmark-hotspot[data-landmark-visual]', stage).map(visual => visual.getBoundingClientRect());
    qa('.element-note-hotspot', stage).forEach(note => {
      const rect = note.getBoundingClientRect();
      note.classList.toggle('element-note-inner', items.some(item => contains(item, rect) && (item.width > rect.width + 1 || item.height > rect.height + 1)));
    });
  }

  // Only the compact controls receive note interactions. Reading with the
  // pointer across a node or its text never opens a popover.
  function placeNoteControls(stage) {
    const placed = [];
    qa('.landmark-hotspot', stage).forEach(visual => {
      let button = q(':scope > .element-note-trigger', visual);
      if (!button && noteTemplate(visual)) {
        button = document.createElement('button');
        button.type = 'button';
        button.className = 'element-note-trigger';
        const surprise = visual.classList.contains('callout-hotspot');
        button.classList.toggle('surprise-note-trigger', surprise);
        const label = q('.element-note-label', noteTemplate(visual).content)?.textContent || visual.dataset.elementName || visual.dataset.elementNoteVisual;
        button.setAttribute('aria-label', (surprise ? 'Surprise: ' : 'More information: ') + label);
        button.setAttribute('aria-expanded', 'false');
        button.title = (surprise ? 'Surprise: ' : 'More information: ') + label;
        button.innerHTML = '<svg class="i" aria-hidden="true" focusable="false"><use href="#i-' + (surprise ? 'alert' : 'info') + '"></use></svg>';
        visual.append(button);
      }
      if (!button) return;
      button.style.left = '3px';
      button.style.bottom = visual.getBoundingClientRect().height < 54 ? '-25px' : '3px';
      // Notes and surprises may refer to the same element. Give each its own
      // slot along the bottom-left instead of stacking their hit targets.
      let rect = button.getBoundingClientRect();
      for (let slot = 1; placed.some(other => overlapping(other, rect)) && slot <= placed.length; slot++) {
        button.style.left = (3 + slot * 28) + 'px';
        rect = button.getBoundingClientRect();
      }
      placed.push(rect);
    });
  }

  // ----- Element notes -----
  // Authored detail lives in sanitized templates outside the sandboxed frame.
  // Hover or keyboard focus on its info control reveals it; click/tap pins it
  // for links and code controls. Escape dismisses it.

  function appendNoteHotspot(fragment, target, region) {
    const stage = q('.fragment-stage', fragment);
    if (!stage) return;
    const visual = document.createElement('div');
    visual.className = 'landmark-hotspot element-note-hotspot';
    visual.dataset.elementNoteVisual = target.dataset.elementId;
    visual.dataset.elementName = target.dataset.elementName || target.dataset.elementId;
    visual.dataset.x = String(region.x);
    visual.dataset.y = String(region.y);
    visual.dataset.width = String(region.width);
    visual.dataset.height = String(region.height);
    stage.append(visual);
  }

  function landmarkNoteTemplate(fragment, anchor) {
    return anchor ? q('[data-landmark-anchor="' + CSS.escape(anchor) + '"] > [data-landmark-note-template]', fragment || document) : null;
  }

  // drawerNoteTemplate finds the popover of the landmark whose controls open
  // the code drawer templateID names.
  function drawerNoteTemplate(templateID) {
    const control = '[data-open-diffs="' + CSS.escape(templateID) + '"],[data-target-code-template="' + CSS.escape(templateID) + '"]';
    const target = qa('[data-landmark-target]').find(span => q('[data-landmark-affordance-template]', span)?.content.querySelector(control));
    return target ? q(':scope > [data-landmark-note-template]', target) : null;
  }

  function noteTemplate(hotspot) {
    if (diagramNoteTemplates.has(hotspot)) return diagramNoteTemplates.get(hotspot);
    hotspot = hotspot.closest('.landmark-hotspot');
    if (!hotspot) return null;
    const fragment = hotspot.closest('.fragment');
    if (!fragment) return null;
    if (hotspot.dataset.elementNoteVisual) return q('[data-element-note-target][data-element-id="' + CSS.escape(hotspot.dataset.elementNoteVisual) + '"] > [data-landmark-note-template]', fragment);
    return landmarkNoteTemplate(fragment, hotspot.dataset.landmarkVisual);
  }

  function showNote(hotspot, pinned = false) {
    clearTimeout(noteHideTimer);
    if (hotspot.dataset.noteDismissed === 'true') return;
    if (noteOwner !== hotspot) {
      const template = noteTemplate(hotspot);
      if (!template) return;
      hideNote();
      if (!notePopover) {
        notePopover = document.createElement('div');
        notePopover.id = 'element-note-popover';
        notePopover.className = 'element-note-popover';
        notePopover.setAttribute('role', 'note');
        notePopover.setAttribute('aria-label', 'Element note');
        notePopover.hidden = true;
        notePopover.addEventListener('pointerenter', () => clearTimeout(noteHideTimer));
        notePopover.addEventListener('pointerleave', event => { if (event.pointerType !== 'touch') scheduleHideNote(); });
        document.body.append(notePopover);
      }
      notePopover.replaceChildren(template.content.cloneNode(true));
      const visual = hotspot.closest('.landmark-hotspot');
      if (visual?.classList.contains('callout-hotspot')) {
        const actions = q(':scope > .landmark-affordance', visual)?.cloneNode(true);
        if (actions) { actions.classList.add('element-note-actions'); notePopover.append(actions); }
      }
      notePopover.hidden = false;
      noteOwner = hotspot;
      hotspot.setAttribute('aria-describedby', notePopover.id);
      if (hotspot.hasAttribute('aria-expanded')) hotspot.setAttribute('aria-expanded', 'true');
      placeNote();
    }
    if (pinned) notePopover.classList.add('pinned');
  }

  const overlapping = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

  // placeNote puts the popover below the hotspot, or above, right, or left of
  // it: the first side that fits the viewport without covering another
  // hotspot, else the first that fits.
  function placeNote() {
    if (!noteOwner) return;
    const rect = noteOwner.getBoundingClientRect();
    if (!noteOwner.isConnected || (!rect.width && !rect.height)) { hideNote(); return; }
    notePopover.style.left = '0px';
    notePopover.style.top = '0px';
    const box = notePopover.getBoundingClientRect();
    const gap = 8, margin = 8;
    const stage = noteOwner.closest('.fragment-stage');
    const others = (stage ? qa('.landmark-hotspot', stage) : [])
      .filter(hotspot => hotspot !== noteOwner).map(hotspot => hotspot.getBoundingClientRect()).filter(other => other.width && other.height && !overlapping(other, rect));
    const candidates = [
      [rect.left, rect.bottom + gap, 'y'], [rect.left, rect.top - gap - box.height, 'y'],
      [rect.right + gap, rect.top, 'x'], [rect.left - gap - box.width, rect.top, 'x'],
    ].map(([x, y, axis]) => {
      const fits = axis === 'y' ? y >= margin && y + box.height <= innerHeight - margin : x >= margin && x + box.width <= innerWidth - margin;
      const left = Math.max(margin, Math.min(x, innerWidth - box.width - margin));
      const top = Math.max(margin, Math.min(y, innerHeight - box.height - margin));
      const area = {left, top, right: left + box.width, bottom: top + box.height};
      return {left, top, fits, clear: fits && !others.some(other => overlapping(other, area))};
    });
    const chosen = candidates.find(candidate => candidate.clear) || candidates.find(candidate => candidate.fits) || candidates[0];
    notePopover.style.left = chosen.left + 'px';
    notePopover.style.top = chosen.top + 'px';
  }

  function hideNote() {
    clearTimeout(noteHideTimer);
    const owner = noteOwner;
    if (!owner) return;
    // Removing a focused link fires focusout, which may call back in here.
    noteOwner = null;
    notePopover.hidden = true;
    notePopover.classList.remove('pinned');
    notePopover.replaceChildren();
    owner.removeAttribute('aria-describedby');
    if (owner.hasAttribute('aria-expanded')) owner.setAttribute('aria-expanded', 'false');
  }

  // Give the pointer time to cross from the info control into the detail.
  function scheduleHideNote() {
    clearTimeout(noteHideTimer);
    noteHideTimer = setTimeout(hideNote, 250);
  }

  // The last control of the owner, and the first thing Tab reaches after it.
  const tabbableSelector = 'a[href],button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),summary,iframe,[tabindex]';
  const tabbable = element => element.tabIndex >= 0 && !element.closest('[inert],[hidden]') && element.getClientRects().length > 0;
  function ownerLastTabbable() {
    const inside = qa(tabbableSelector, noteOwner).filter(tabbable);
    return inside[inside.length - 1] || noteOwner;
  }
  function tabbableAfterOwner() {
    const diagramOwner = diagramAffordanceOwner(noteOwner);
    if (diagramOwner !== noteOwner) return diagramAffordanceNext(diagramOwner);
    return qa(tabbableSelector).filter(element => tabbable(element) && !noteOwner.contains(element) && !notePopover.contains(element)
      && (noteOwner.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING)).shift() || null;
  }

  const noteHotspot = node => node?.closest?.('.element-note-trigger');
  const withinNote = (hotspot, node) => node instanceof Node && (hotspot.contains(node) || Boolean(notePopover?.contains(node)));

  document.addEventListener('pointerover', event => {
    const hotspot = noteHotspot(event.target);
    // Crossing another hotspot on the way to a pinned popover's links must
    // not swap it for that hotspot's note.
    if (hotspot && noteOwner && noteOwner !== hotspot && notePopover.classList.contains('pinned')) return;
    if (hotspot && event.pointerType !== 'touch') showNote(hotspot);
  });
  document.addEventListener('pointerout', event => {
    const hotspot = noteHotspot(event.target);
    if (!hotspot || event.pointerType === 'touch' || withinNote(hotspot, event.relatedTarget)) return;
    delete hotspot.dataset.noteDismissed;
    // Keyboard focus keeps the popover; focus a click left behind does not.
    if (hotspot === noteOwner && !hotspot.matches(':focus-visible') && !q(':focus-visible', hotspot)) scheduleHideNote();
  });
  document.addEventListener('focusin', event => {
    const hotspot = noteHotspot(event.target);
    if (hotspot && !noteFocusQuiet) showNote(hotspot, event.target.matches(':focus-visible'));
  });
  document.addEventListener('focusout', event => {
    const left = noteHotspot(event.target);
    if (left && !withinNote(left, event.relatedTarget)) delete left.dataset.noteDismissed;
    const owner = noteOwner;
    if (!owner || !(noteHotspot(event.target) === owner || notePopover.contains(event.target)) || withinNote(owner, event.relatedTarget)) return;
    delete owner.dataset.noteDismissed;
    if (!owner.matches(':hover')) hideNote();
  });
  document.addEventListener('pointerdown', event => {
    const hotspot = noteHotspot(event.target);
    notePointer = hotspot ? {hotspot, type: event.pointerType, open: noteOwner === hotspot} : null;
  }, true);
  // A tap or click pins the control's popover. Other element clicks keep
  // their existing drawer behavior; clicking elsewhere dismisses the note.
  document.addEventListener('click', event => {
    const hotspot = noteHotspot(event.target);
    noteDrawerHotspot = event.target.closest?.('.landmark-hotspot') || noteOwner?.closest('.landmark-hotspot') || null;
    const touch = notePointer?.hotspot === hotspot && notePointer.type === 'touch';
    const wasOpen = touch && notePointer.open;
    notePointer = null;
    if (hotspot) {
      event.preventDefault();
      event.stopPropagation();
      if (wasOpen) { hotspot.dataset.noteDismissed = 'true'; hideNote(); return; }
      delete hotspot.dataset.noteDismissed;
      showNote(hotspot, true);
      return;
    }
    if (noteOwner && !notePopover.contains(event.target)) hideNote();
  }, true);
  document.addEventListener('keydown', event => {
    const hotspot = event.target.closest?.('.element-note-trigger');
    if (hotspot && (event.key === 'Enter' || event.key === ' ')) {
      event.preventDefault();
      if (noteOwner === hotspot) { hotspot.dataset.noteDismissed = 'true'; hideNote(); }
      else { delete hotspot.dataset.noteDismissed; showNote(hotspot, true); }
      return;
    }
    if (!noteOwner) return;
    if (event.key === 'Tab') {
      // The popover's links follow its hotspot in the Tab order.
      const links = qa(tabbableSelector, notePopover).filter(tabbable);
      const inPopover = notePopover.contains(event.target);
      if (!inPopover && links.length && !event.shiftKey && event.target === ownerLastTabbable()) {
        event.preventDefault();
        notePopover.classList.add('pinned');
        links[0].focus();
      } else if (inPopover && !event.shiftKey && event.target === links[links.length - 1]) {
        event.preventDefault();
        const next = tabbableAfterOwner();
        hideNote();
        next?.focus();
      } else if (inPopover && event.shiftKey && event.target === links[0]) {
        event.preventDefault();
        ownerLastTabbable().focus();
      }
      return;
    }
    if (event.key === 'Escape') {
      // Escape dismisses the popover before anything else it would close.
      const owner = noteOwner;
      owner.dataset.noteDismissed = 'true';
      const refocus = notePopover.contains(document.activeElement);
      hideNote();
      if (refocus) owner.focus();
      event.preventDefault();
      event.stopPropagation();
    }
  }, true);
  addEventListener('scroll', event => { if (noteOwner && !notePopover.contains(event.target)) placeNote(); }, true);
  addEventListener('resize', () => placeNote());

  // within lets a preparation pass run over one hydrated fragment as well as
  // over the whole page, including when the root is the fragment itself.
  function within(root, selector) {
    const scope = root || document;
    const self = scope.matches?.(selector) ? [scope] : [];
    return [...self, ...qa(selector, scope)];
  }

  function prepareLandmarks(root = document) {
    within(root, '.fragment-frame').forEach(frame => {
      const aspect = Number(new URL(frameSource(frame), location.href).searchParams.get('saga_aspect'));
      if (aspect > 0) {
        frame.style.minHeight = '0';
        frame.style.aspectRatio = String(aspect);
      }
      frame.addEventListener('load', positionLandmarkHotspots);
    });
    within(root, '.fragment-image').forEach(image => image.addEventListener('load', positionLandmarkHotspots));
    within(root, '[data-landmark-target]').forEach(target => {
      const anchor = target.dataset.landmarkAnchor;
      const fragment = target.closest('.fragment');
      if (!anchor || !fragment) return;
      if (target.dataset.landmarkType === 'heading') {
        const heading = document.getElementById(anchor);
        if (!heading) return;
        markLandmarkDiffOwnership(target, heading);
        heading.querySelector('.heading-permalink')?.remove();
        const affordance = cloneLandmarkAffordance(target);
        if (affordance) heading.append(affordance);
      } else if (target.dataset.landmarkType === 'text') {
        const mark = markExactText(q('[data-selectable]', fragment), target.dataset.exact, 'content-landmark-text', target.dataset.prefix, target.dataset.suffix);
        if (!mark) return;
        target.removeAttribute('id');
        mark.id = anchor;
        mark.dataset.landmarkVisual = anchor;
        markLandmarkDiffOwnership(target, mark);
        const affordance = cloneLandmarkAffordance(target);
        if (affordance) mark.append(affordance);
      }
      markLandmarkDiffOwnership(target, q('[data-landmark-visual="' + CSS.escape(anchor) + '"]', fragment));
    });
    within(root, '.fragment').forEach(fragment => { void prepareSVGElementHotspots(fragment).catch(() => {}); });
    globalThis.requestAnimationFrame?.(positionLandmarkHotspots);
  }

  // Markdown citations are ordinary footnotes until their reference entry is
  // made into an exact-text landmark. When that landmark owns code evidence,
  // promote every inline citation marker into a direct diff-drawer control.
  // Footnotes without evidence keep their normal jump-to-reference behavior.
  function prepareDiffCitations(root = document) {
    within(root, 'a.footnote-ref').forEach(reference => {
      const href = reference.getAttribute('href') || '';
      if (!href.startsWith('#')) return;
      const definition = document.getElementById(decodeURIComponent(href.slice(1)));
      const diff = definition?.querySelector('[data-open-diffs]');
      if (!diff?.dataset.openDiffs) return;
      reference.dataset.openDiffs = diff.dataset.openDiffs;
      reference.classList.add('diff-citation');
      reference.setAttribute('aria-label', 'Open cited code');
      reference.setAttribute('title', 'Open cited code');
    });
  }

  async function activateLandmark() {
    // Hash-only slide and Item permalinks predate the explicit slides view.
    const hashID = decodeURIComponent(location.hash.slice(1));
    const slideAnchor = hashID && qa('[data-slide-anchor]').some(link => hashID === link.dataset.slideAnchor || hashID.startsWith(link.dataset.slideAnchor + '--'));
    const deckAnchor = hashID && qa('.doc-tree a[href]').some(link => link.hash === '#' + hashID && new URL(link.href).searchParams.get('view') === 'slides');
    if ((requestedView() === 'slides' || slideAnchor || deckAnchor) && !document.getElementById(hashID)) await ensureDecks();
    if (openDeckOverviewFromHash()) return;
    qa('[data-landmark-visual].active').forEach(element => element.classList.remove('active'));
    qa('.content-landmark-active').forEach(element => element.classList.remove('content-landmark-active'));
    const id = decodeURIComponent(location.hash.replace(/^#/, ''));
    // The anchor may name something inside a chapter or an explanation that has
    // not been fetched yet, so it is resolved before it is scrolled to.
    const destination = await revealAnchor(id);
    // Direct links can name a disclosure itself or any retained anchor inside it.
    for (let node = destination; node; node = node.parentElement) {
      if (node.tagName === 'DETAILS') node.open = true;
    }
    const destinationSlide = destination?.closest('[data-deck-slide]');
    if (destinationSlide) {
      const index = deckViewerSlides().indexOf(destinationSlide);
      if (index >= 0) activateDeckSlide(index, false, 'back');
    }
    const destinationView = destination?.closest('[data-view]')?.dataset.view;
    if (destinationView === 'saga' || destinationView === 'slides') setView(destinationView, false);
    const target = id ? q('[data-landmark-anchor="' + CSS.escape(id) + '"]') : null;
    if (!target) {
      destination?.scrollIntoView({block:'start'});
      return;
    }
    const fragment = target.closest('.fragment');
    if (!fragment) return;
    setActiveFragment(fragment);
    const visual = q('[data-landmark-visual="' + CSS.escape(id) + '"]', fragment);
    if (visual) {
      visual.classList.add('active');
      visual.classList.add('content-landmark-active');
    }
    if (target.dataset.landmarkType === 'element') {
      const frame = q('[data-fragment-frame]', fragment);
      if (!frame || !target.dataset.elementId) return;
      setFrameHash(frame, target.dataset.elementId);
    }
    document.getElementById(id)?.scrollIntoView({block:'center'});
  }

  // Prose and licence files are not code. Running them through the tokeniser
  // painted every capitalised word as a type, which is exactly the decorative
  // noise a diff should not add to a sentence.
  const proseNames = new Set(['license','licence','notice','readme','contributing','changelog','authors','codeowners']);

  function languageForPath(path) {
    const name = (path || '').toLowerCase();
    const base = name.split('/').pop() || '';
    const extension = name.includes('.') ? name.split('.').pop() : '';
    if (['md','mdx','markdown','txt','text','rst','adoc'].includes(extension)) return 'prose';
    if (!name.includes('.') && proseNames.has(base)) return 'prose';
    if (extension === 'go') return 'go';
    if (['js','jsx','mjs','cjs','ts','tsx'].includes(extension)) return 'javascript';
    if (extension === 'py') return 'python';
    if (extension === 'rb') return 'ruby';
    if (['sh','bash','zsh'].includes(extension)) return 'shell';
    if (['json','yaml','yml','toml','xml','html','css','scss','sql','c','h','cc','cpp','java','rs','swift','kt'].includes(extension)) return extension;
    return 'generic';
  }

  function tokenClass(token, language) {
    if (/^(\/\/|\/\*|\*|--)/.test(token) || (token.startsWith('#') && ['python','ruby','shell','yaml','yml'].includes(language))) return 'tok-comment';
    if (/^["'\x60]/.test(token)) return 'tok-string';
    if (/^\d/.test(token)) return 'tok-number';
    if (/^[{}()[\].,:;]+$/.test(token)) return 'tok-punctuation';
    const words = languageKeywords[language] || languageKeywords.generic;
    if (words.has(token) || languageKeywords.generic.has(token)) return 'tok-keyword';
    if (/^[A-Z][A-Za-z0-9_]*$/.test(token)) return 'tok-type';
    if (/^[A-Za-z_$][\w$-]*(?=\s*:)/.test(token)) return 'tok-property';
    return '';
  }

  function highlightCode(root = document) {
    qa('[data-code]', root).forEach(code => {
      if (code.dataset.highlighted) return;
      const path = (code.closest('[data-file-path]') || {}).dataset?.filePath || '';
      const language = languageForPath(path);
      if (language === 'prose') { code.dataset.highlighted = language; return; }
      const source = code.textContent;
      const pattern = /(\/\/.*$|\/\*[\s\S]*?\*\/|--.*$|#.*$|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\x60(?:\\.|[^\x60\\])*\x60|\b\d+(?:\.\d+)?\b|[A-Za-z_$][\w$-]*|[{}()[\].,:;]+)/gm;
      let offset = 0;
      const fragment = document.createDocumentFragment();
      for (const match of source.matchAll(pattern)) {
        if (match.index > offset) fragment.append(document.createTextNode(source.slice(offset, match.index)));
        const span = document.createElement('span');
        span.className = tokenClass(match[0], language);
        span.textContent = match[0];
        fragment.append(span);
        offset = match.index + match[0].length;
      }
      if (offset < source.length) fragment.append(document.createTextNode(source.slice(offset)));
      code.replaceChildren(fragment);
      code.dataset.highlighted = language;
    });
  }

  function prepareContext(root = document) {
    within(root, '[data-diff-body]').forEach(body => {
      qa(':scope > .context-expander', body).forEach(button => button.remove());
      qa(':scope > [data-context-row]', body).forEach(row => { row.hidden = false; });
      const rows = [...body.children].filter(row => row.matches('.diff-row'));
      const firstChange = rows.findIndex(row => !row.matches('[data-context-row]'));
      const lastChange = rows.findLastIndex(row => !row.matches('[data-context-row]'));
      const hidden = rows.map((row, index) => {
        if (!row.matches('[data-context-row]')) return false;
        let before = Infinity, after = Infinity;
        for (let i = index - 1; i >= 0; i--) if (!rows[i].matches('[data-context-row]')) { before = index - i; break; }
        for (let i = index + 1; i < rows.length; i++) if (!rows[i].matches('[data-context-row]')) { after = i - index; break; }
        return before > 3 && after > 3;
      });
      for (let index = 0; index < rows.length;) {
        if (!hidden[index]) { index++; continue; }
        const start = index;
        const group = [];
        while (index < rows.length && hidden[index]) { rows[index].hidden = true; group.push(rows[index]); index++; }
        installContextExpander(group, firstChange >= 0 && start > firstChange, lastChange >= 0 && index <= lastChange);
      }
    });
  }

  // GitHub-style context controls keep changed hunks visible while allowing a
  // reviewer to reveal unchanged lines from either edge of a collapsed gap.
  // The middle action opens the whole gap; directional actions reveal ten
  // lines at a time without discarding the reviewer's place in the diff.
  function installContextExpander(group, hasChangeBefore, hasChangeAfter) {
    let remaining = [...group];
    const step = 10;
    const control = document.createElement('div');
    control.className = 'context-expander';

    const action = (direction, glyph) => {
      const button = document.createElement('button');
      button.type = 'button';
      button.dataset.contextExpand = direction;
      button.textContent = glyph;
      button.addEventListener('click', () => reveal(direction));
      control.append(button);
      return button;
    };
    const down = hasChangeBefore ? action('down', '↓') : null;
    const all = action('all', '');
    all.className = 'context-expand-all';
    const up = hasChangeAfter ? action('up', '↑') : null;

    const refresh = () => {
      if (!remaining.length) {
        control.remove();
        return;
      }
      const count = remaining.length;
      const amount = Math.min(step, count);
      all.textContent = 'Expand all ' + count + ' unchanged lines';
      all.title = 'Expand the collapsed gap';
      if (down) {
        const label = 'Show next ' + amount + ' unchanged lines';
        down.setAttribute('aria-label', label);
        down.title = label;
      }
      if (up) {
        const label = 'Show previous ' + amount + ' unchanged lines';
        up.setAttribute('aria-label', label);
        up.title = label;
      }
      if (control.nextElementSibling !== remaining[0]) remaining[0].before(control);
    };
    const reveal = direction => {
      const acted = document.activeElement;
      const revealed = direction === 'all' ? remaining
        : direction === 'up' ? remaining.slice(-step)
        : remaining.slice(0, step);
      const revealedSet = new Set(revealed);
      revealed.forEach(row => { row.hidden = false; });
      remaining = remaining.filter(row => !revealedSet.has(row));
      refresh();
      applyDiffLayout(diffLayout);
      if (acted instanceof HTMLElement && [down, all, up].includes(acted)) {
        globalThis.requestAnimationFrame?.(() => {
          if (acted.isConnected) {
            acted.focus({preventScroll:true});
            return;
          }
          const towardPrevious = direction === 'down' || direction === 'all' && !hasChangeAfter;
          const edge = towardPrevious ? revealed[0] : revealed[revealed.length - 1];
          let neighbor = towardPrevious ? edge?.previousElementSibling : edge?.nextElementSibling;
          while (neighbor && !neighbor.matches('[data-diff-row]')) {
            neighbor = towardPrevious ? neighbor.previousElementSibling : neighbor.nextElementSibling;
          }
          neighbor?.querySelector('button,[href],[tabindex]')?.focus({preventScroll:true});
        });
      }
    };
    refresh();
  }

  // Unified or side-by-side is how a reader reads a diff, not a fact about one
  // page: Code Diff is on the Review side and linked code beside the
  // documentation, so a choice made in either has to survive the crossing.
  const diffLayoutKey = 'change-saga-diff-layout';

  function rememberedDiffLayout() {
    try { return localStorage.getItem(diffLayoutKey) === 'split' ? 'split' : 'inline'; } catch { return 'inline'; }
  }

  function applyDiffLayout(mode, options = {}) {
    diffLayout = mode === 'split' ? 'split' : 'inline';
    if (options.remember) {
      try { localStorage.setItem(diffLayoutKey, diffLayout); } catch {}
    }
    if (innerWidth <= 1050) diffLayout = 'inline';
    qa('[data-diff-surface]').forEach(surface => {
      surface.dataset.layout = diffLayout;
      const body = q('[data-diff-body]', surface);
      if (!body) return;
      qa(':scope > *', body).forEach(row => { row.style.gridRow = ''; });
      if (diffLayout !== 'split') return;
      const items = [...body.children].filter(item => !item.hidden);
      let gridRow = 1;
      for (let index = 0; index < items.length;) {
        const item = items[index];
        if (!item.matches('.diff-row.old')) {
          item.style.gridRow = String(gridRow++);
          index++;
          continue;
        }
        const oldRows = [];
        while (index < items.length && items[index].matches('.diff-row.old')) oldRows.push(items[index++]);
        const newRows = [];
        while (index < items.length && items[index].matches('.diff-row.new')) newRows.push(items[index++]);
        const count = Math.max(oldRows.length, newRows.length);
        oldRows.forEach((row, i) => { row.style.gridRow = String(gridRow + i); });
        newRows.forEach((row, i) => { row.style.gridRow = String(gridRow + i); });
        gridRow += count;
      }
    });
    // Scoped to the toolbar buttons: the diff surface also carries data-layout,
    // and aria-pressed is not a valid attribute on that container.
    qa('button[data-layout]').forEach(button => button.setAttribute('aria-pressed', String(button.dataset.layout === diffLayout)));
  }

  function setTreeVisible(visible) {
    const shell = q('[data-shell]');
    if (shell) shell.classList.toggle('tree-hidden', !visible);
    qa('[data-toggle-tree]').forEach(button => button.setAttribute('aria-pressed', String(visible)));
  }

  function setRelatedVisible(visible) {
    const workspace = q('[data-code-workspace]');
    if (workspace) workspace.classList.toggle('related-hidden', !visible);
    qa('[data-toggle-related]').forEach(button => button.setAttribute('aria-pressed', String(visible)));
  }

  // ----- Directories -----
  // A directory is the table of what a section holds, and the server renders
  // every row of it. Without this the filter is a form: it submits ?q= and the
  // server sends the table back filtered. With it, the same field hides the
  // rows that do not match as the reader types, and the submit button steps
  // out of the way. Both paths compare the same thing, the text the row shows,
  // so a reader who turns JavaScript off sees exactly the rows they had.
  //
  // Some rows are set aside, such as reviews whose change has merged: with
  // nothing typed they stay hidden unless the reader asks for them, and any
  // typed filter searches them too. The current row is never set aside.
  function filterDirectory(directory) {
    const input = q('[data-directory-filter]', directory);
    const needle = (input?.value || '').trim().toLowerCase();
    const showArchived = Boolean(q('[data-directory-archived]', directory)?.checked);
    const rows = qa('[data-directory-row]', directory);
    let shown = 0;
    let setAside = 0;
    rows.forEach(row => {
      const archived = row.hasAttribute('data-directory-archived-row') && !row.classList.contains('current');
      const matches = needle ? (row.dataset.directoryText || '').toLowerCase().includes(needle) : !archived || showArchived;
      row.hidden = !matches;
      if (matches) shown += 1;
      else if (!needle) setAside += 1;
    });
    const none = q('[data-directory-none]', directory);
    if (none) none.hidden = shown > 0 || !needle;
    // Detail a directory summarises, such as a review's per-slide decisions,
    // is marked with the row's own key and follows the table's filter. A page
    // has one directory, so this is scoped by key rather than by container.
    const matched = new Set(rows.filter(row => !row.hidden).map(row => row.dataset.directoryRow));
    qa('[data-directory-linked]').forEach(detail => {
      detail.hidden = !matched.has(detail.dataset.directoryLinked);
    });
    const caption = q('[data-directory-caption]', directory);
    if (caption) {
      const total = Number(directory.dataset.directoryTotal || rows.length);
      if (needle) {
        caption.textContent = shown + ' of ' + total + ' ' + directory.dataset.directoryNouns;
      } else {
        const noun = shown === 1 ? directory.dataset.directoryNoun : directory.dataset.directoryNouns;
        caption.textContent = shown + ' ' + noun + (setAside ? ' · ' + setAside + ' ' + directory.dataset.directoryArchivedNoun + ' hidden' : '');
      }
    }
  }

  function prepareDirectories(root = document) {
    within(root, '[data-directory]').forEach(directory => {
      if (!q('[data-directory-filter]', directory)) return;
      // The submit button is the no-JavaScript path; typing has replaced it.
      q('[data-directory-submit]', directory)?.setAttribute('hidden', '');
    });
    // The optional static adapter reuses this exact native row comparison.
    // Live pages do not install it. Activate each prepared page with its
    // original logical URL before applying the native row comparison.
    const directories = globalThis.SagaStaticDirectories;
    if (directories && staticNavigation) {
      const url = new URL(staticNavigation.unprefix(location.href));
      directories.activate({logicalURL:url.pathname + url.search + url.hash, representation:'native-full', root});
    }
    directories?.mount(root, filterDirectory);
  }

  function filterTree() {
    const filter = (q('[data-file-filter]')?.value || '').trim().toLowerCase();
    const files = qa('[data-tree-file]');
    files.forEach(file => { file.hidden = !file.dataset.treePath.toLowerCase().includes(filter); });
    qa('[data-tree-folder]').reverse().forEach(folder => { folder.hidden = !q('[data-tree-file]:not([hidden])', folder); });
    const empty = q('[data-tree-empty]');
    if (empty) empty.hidden = files.some(file => !file.hidden);
  }

  function setDocNodeExpandedByID(id, expanded) {
    const children = document.getElementById(id);
    if (!children) return;
    children.hidden = !expanded;
    qa('[aria-controls]').filter(control => control.getAttribute('aria-controls') === id).forEach(control => {
      control.setAttribute('aria-expanded', String(expanded));
    });
  }

  function toggleDocNode(button) {
    const id = button.getAttribute('aria-controls');
    const children = document.getElementById(id);
    if (!children) return;
    setDocNodeExpandedByID(id, children.hidden);
  }

  // Opening a chapter is what fetches it. The disclosure state is applied at
  // once so the control never feels unresponsive, and the body arrives from
  // /api/section behind the placeholder the shell rendered in its place.
  async function setChapterOpen(chapter, open) {
    if (!chapter) return;
    const body = q('[data-chapter-body]', chapter);
    const toggle = q('[data-chapter-toggle]', chapter);
    if (!body || !toggle) return;
    body.hidden = !open;
    toggle.setAttribute('aria-expanded', String(open));
    toggle.setAttribute('aria-label', (open ? 'Close ' : 'Open ') + (q('.chapter-head h2', chapter)?.textContent.trim() || 'chapter'));
    chapter.classList.toggle('open', open);
    if (!open) return;
    await hydrateChapter(chapter);
    positionLandmarkHotspots();
  }

  function toggleChapter(button) {
	const chapter = button.closest('[data-chapter]');
	void setChapterOpen(chapter, button.getAttribute('aria-expanded') !== 'true');
  }

  // Code Diff, Coverage, Change, and History are deliberately absent from the root document.
  // Their endpoints return bounded HTML fragments, and a cold comparison may
  // answer 202 while its snapshot is still being built. Per-surface request
  // generations keep a late response for one file from replacing a newer deep
  // link, while the URL remains the source of truth throughout retries.
  const reviewSurfaceRequests = new Map();
  const reviewSurfaceRetries = new Map();
  const reviewFileRequests = new WeakMap();
  const continuousCoverageLoads = new WeakMap();
  let relatedOwnersRequest = null;

  function reviewSurfaceURL(name, explicitHref = '') {
    const surface = q('[data-review-surface="'+name+'"]');
    const url = new URL(explicitHref || surface?.dataset.surfaceHref || '', location.href);
    if (!explicitHref) {
      const current = new URL(location.href);
      // Keep Code Diff's selected file in the page URL when changing tabs,
      // but forward only state consumed by the requested native endpoint.
      const logical = new URL(staticNavigation?.unprefix(url.href) || url.href);
      const keys = name === 'code' ? ['file', 'ref'] : name === 'manifest' && logical.pathname === '/api/coverage' ? ['mode'] : [];
      keys.forEach(key => {
        if (current.searchParams.has(key)) url.searchParams.set(key, current.searchParams.get(key));
      });
    }
    return url;
  }

  function surfaceStatus(surface, state, title, detail, retry = false) {
    if (!surface) return;
    surface.dataset.surfaceState = state;
    surface.replaceChildren();
    const status = document.createElement('div');
    status.className = 'surface-placeholder ' + state;
    status.dataset.surfaceStatus = '';
    status.setAttribute('role', state === 'error' ? 'alert' : 'status');
    status.setAttribute('aria-live', 'polite');
    if (state === 'loading' || state === 'building') {
      const spinner = document.createElement('span');
      spinner.className = 'surface-spinner';
      spinner.setAttribute('aria-hidden', 'true');
      status.append(spinner);
    }
    const heading = document.createElement('strong');
    heading.textContent = title;
    status.append(heading);
    if (detail) {
      const message = document.createElement('span');
      message.textContent = detail;
      status.append(message);
    }
    if (retry) {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'btn-primary';
      button.dataset.retrySurface = surface.dataset.reviewSurface;
      button.textContent = 'Try again';
      status.append(button);
    }
    surface.append(status);
  }

  function retryDelay(response) {
    const value = response.headers.get('Retry-After');
    const seconds = Number(value);
    if (Number.isFinite(seconds) && seconds >= 0) return Math.min(10_000, Math.max(250, seconds * 1000));
    const date = Date.parse(value || '');
    if (Number.isFinite(date)) return Math.min(10_000, Math.max(250, date - Date.now()));
    return 1000;
  }

  function prepareReviewSurface(name, root) {
    if (name !== 'manifest') {
      highlightCode(root);
      prepareContext(root);
      applyDiffLayout(diffLayout);
    }
    if (name === 'manifest') {
      const requested = new URL(location.href).searchParams.get('mode');
      const current = q('[data-manifest-mode][aria-pressed="true"]')?.dataset.manifestMode;
      setManifestMode(requested === 'saga' && q('[data-manifest-panel="saga"]') ? 'saga'
        : requested === 'code' && q('[data-manifest-panel="code"]') ? 'code'
        : current && q('[data-manifest-panel="'+current+'"]') ? current
        : q('[data-manifest-panel="code"]') ? 'code' : 'saga');
    }
    if (name === 'code') {
      const meta = q('[data-code-meta]');
      const content = q('[data-code-meta-content]', root);
      if (meta && content) meta.textContent = content.textContent;
      within(root, '[data-file-diff-href]').forEach(file => { void hydrateReviewFile(file); });
      void hydrateRelatedOwners(root);
    }
    const id = decodeURIComponent(location.hash.replace(/^#/, ''));
    const destination = id ? document.getElementById(id) : null;
    if (destination?.closest('[data-review-surface="'+name+'"]')) {
      globalThis.requestAnimationFrame?.(() => destination.scrollIntoView({block:'center'}));
    }
  }

  async function hydrateRelatedOwners(root) {
    const panel = q('#related-saga-panel', root);
    const file = q('[data-file-diff-href]', root);
    const filePath = file?.dataset.filePath;
    if (!panel || !filePath) return;
    const key = filePath;
    if (panel.dataset.relatedOwnersLoaded === key) return;
    relatedOwnersRequest?.controller.abort();
    const controller = new AbortController();
    const request = {key, controller};
    relatedOwnersRequest = request;
    try {
      const response = await fetchNative('/api/file-owners?file=' + encodeURIComponent(filePath), {
        headers:{Accept:'text/html','X-Change-Saga-Async':'true'}, credentials:'same-origin', signal:controller.signal
      });
      if (!response.ok) throw new Error('explanations request failed');
      const content = q('[data-file-owners-response]', parseShellHTML(await response.text()));
      if (!content) throw new Error('explanations response was incomplete');
      if (relatedOwnersRequest !== request || !panel.isConnected || q('[data-file-diff-href]', root)?.dataset.filePath !== filePath) return;
      panel.replaceChildren(...Array.from(content.childNodes));
      panel.dataset.relatedOwnersLoaded = key;
    } catch (error) {
      if (error.name !== 'AbortError' && panel.isConnected) panel.innerHTML = '<p>Explanations could not be loaded.</p>';
    } finally {
      if (relatedOwnersRequest === request) relatedOwnersRequest = null;
    }
  }

  // Code Diff and narrative-linked code are the same review surface. Both use
  // the same markup, row endpoint, cache, and bounded-page stream; only the
  // surrounding navigation differs. Context is prepared after the final page
  // arrives so a collapsed unchanged gap can span an endpoint boundary.
  function reviewFileIsActive(file) {
    return Boolean(file?.isConnected && (!file.matches('details') || file.open));
  }

  function cancelReviewFile(file) {
    reviewFileRequests.get(file)?.controller.abort();
  }

  async function hydrateReviewFile(file, options = {}) {
    const href = file?.dataset.fileDiffHref;
    const destination = q('[data-file-diff-rows]', file);
    const status = q('[data-file-diff-status]', file);
    if (!href || !destination) return file || null;
    const key = new URL(href, location.href).toString();
    const previous = reviewFileRequests.get(file);
    if (!options.force && previous?.key === key && !previous.controller.signal.aborted) return previous.promise;
    if (!options.force && file.dataset.fileDiffLoaded === key) return file;
    previous?.controller.abort();
    const controller = new AbortController();
    delete file.dataset.fileDiffLoaded;
    file.dataset.fileDiffLoading = 'true';
    q('[data-diff-surface]', file)?.classList.add('loading');
    const linkedContext = file.matches('.attached-file');
    if (status) status.textContent = linkedContext ? 'Loading full file diff; linked lines will be highlighted…' : 'Loading every changed hunk…';
    const visited = new Set();
    const promise = (async () => {
      let nextHref = href;
      let first = true;
      let loaded = 0;
      let total = 0;
      while (nextHref && reviewFileIsActive(file)) {
        const pageHref = new URL(nextHref, location.href).toString();
        if (visited.has(pageHref) || visited.size >= 10_000) throw new Error('diff cursor did not advance');
        visited.add(pageHref);
        const result = await fetchFileDiff(nextHref, {signal:controller.signal});
        if (!reviewFileIsActive(file)) {
          controller.abort();
          return file;
        }
        const wrapper = parseShellHTML(result.html);
        const page = q('[data-file-diff-page]', wrapper) || wrapper;
        const items = q('[data-page-items="lines"]', page) || page;
        const rows = qa('.diff-row', items);
        // The discussion composer must use the range that produced these rows,
        // including cached pages, never a later thread request's current head.
        if (page.dataset.reviewDiffHead) {
          if (!first && (destination.dataset.reviewDiffHead !== page.dataset.reviewDiffHead || destination.dataset.reviewDiffBase !== page.dataset.reviewDiffBase)) throw new Error('review range changed between diff pages');
          destination.dataset.reviewDiffHead = page.dataset.reviewDiffHead;
          destination.dataset.reviewDiffBase = page.dataset.reviewDiffBase;
        }
        if (first) destination.replaceChildren(...rows); else destination.append(...rows);
        first = false;
        loaded += rows.length;
        total = result.total || total;
        if (status) status.textContent = total > 0
          ? 'Loaded ' + loaded + ' of ' + total + ' diff lines…'
          : 'Loaded ' + loaded + ' diff lines…';
        highlightCode(destination);
        nextHref = continuedPageURL(href, result.next || page.dataset?.nextCursor);
        if (nextHref) await new Promise(resolve => setTimeout(resolve, 0));
      }
      if (!reviewFileIsActive(file)) return file;
      file.dataset.fileDiffLoaded = key;
      if (status) status.textContent = linkedContext ? 'All changed hunks · linked lines highlighted' : 'All changed hunks';
      prepareContext(destination);
      applyDiffLayout(diffLayout);
      if (!location.hash) {
        const selected = q('.diff-row.selected', destination);
        globalThis.requestAnimationFrame?.(() => selected?.scrollIntoView({block:'center'}));
      }
      return file;
    })().catch(error => {
      if (error.name === 'AbortError') return file;
      visited.forEach(pageHref => fileDiffCache.delete(pageHref));
      destination.innerHTML = '<p class="diff-placeholder">This file could not be loaded. <button type="button" data-retry-file>Try again</button></p>';
      if (status) status.textContent = 'Could not load every changed hunk';
      return file;
    }).finally(() => {
      delete file.dataset.fileDiffLoading;
      q('[data-diff-surface]', file)?.classList.remove('loading');
      if (reviewFileRequests.get(file)?.promise === promise) reviewFileRequests.delete(file);
    });
    reviewFileRequests.set(file, {key, controller, promise});
    return promise;
  }

  function surfaceNextButton(name, cursor, pageKey = '') {
    if (!cursor) return null;
    const url = reviewSurfaceURL(name);
    url.searchParams.set('cursor', cursor);
    const button = document.createElement('button');
    button.type = 'button';
    button.dataset.surfaceNext = staticNavigation ? url.href : url.pathname + url.search;
    if (pageKey) button.dataset.pageTarget = pageKey;
    button.textContent = name === 'manifest' ? 'Loading more coverage…' : 'Load more';
    button.setAttribute('aria-label', name === 'manifest' ? 'Loading more coverage' : 'Load the next page');
    return button;
  }

  async function streamCoveragePages(surface, token) {
    let button = q('[data-surface-next]', surface);
    while (button && button.isConnected && continuousCoverageLoads.get(surface) === token) {
      button.disabled = true;
      button.setAttribute('aria-busy', 'true');
      const next = await loadReviewSurfacePage(button);
      if (!next) break;
      button = next;
      // Yield after every append so the browser paints useful coverage while
      // the following page is in flight instead of presenting one huge swap.
      await new Promise(resolve => setTimeout(resolve, 0));
    }
  }

  function beginContinuousCoverageLoad(surface) {
    if (!surface) return;
    const token = {};
    continuousCoverageLoads.set(surface, token);
    void streamCoveragePages(surface, token);
  }

  function installReviewSurface(name, surface, html, headerCursor = '') {
    const wrapper = parseShellHTML(html);
    const response = q('[data-review-surface-response="'+name+'"]', wrapper) || q('[data-view="'+name+'"]', wrapper);
    if (!response) throw new Error('surface response was incomplete');
    const next = surfaceNextButton(name, headerCursor || response.dataset.nextCursor, response.dataset.pageKey || (name === 'code' ? 'files' : ''));
    if (name === 'code') {
      const sidebarResponse = q('[data-code-sidebar-content]', response);
      const panelResponse = q('[data-code-panel-content]', response) || response;
      const sidebar = q('[data-code-sidebar]');
      if (!sidebarResponse || !sidebar) throw new Error('code response was incomplete');
      within(surface, '[data-file-diff-href]').forEach(cancelReviewFile);
      sidebar.replaceChildren(...Array.from(sidebarResponse.childNodes));
      surface.replaceChildren(...Array.from(panelResponse.childNodes));
    } else {
      surface.replaceChildren(...Array.from(response.childNodes));
    }
    if (next) surface.append(next);
    if (response.dataset.returned) surface.dataset.returned = response.dataset.returned;
    surface.dataset.surfaceState = 'ready';
    prepareReviewSurface(name, surface);
    if (name === 'manifest') beginContinuousCoverageLoad(surface);
  }

  const surfaceLabels = {
    code:{title:'Code Diff', loading:'Loading changed files.'},
    manifest:{title:'Coverage', loading:'Loading files and explanations.'},
    change:{title:'Change', loading:'Loading what this change edited and affected.'},
    history:{title:'History', loading:'Loading the commits that changed this record.'}
  };

  async function hydrateReviewSurface(name, options = {}) {
    const surface = q('[data-review-surface="'+name+'"]');
    if (!surface) return null;
    const url = reviewSurfaceURL(name, options.href || '');
    const requestKey = url.toString();
    if (!options.force && surface.dataset.surfaceLoaded === requestKey) return surface;
    const previous = reviewSurfaceRequests.get(name);
    if (!options.force && previous?.key === requestKey) return previous.promise;
    previous?.controller.abort();
    clearTimeout(reviewSurfaceRetries.get(name));
    const controller = new AbortController();
    const label = surfaceLabels[name] || surfaceLabels.manifest;
    surfaceStatus(surface, 'loading', 'Loading ' + label.title + '…', label.loading);
    const promise = fetchNative(url, {headers:{Accept:'text/html','X-Change-Saga-Async':'true'},credentials:'same-origin',signal:controller.signal}).then(async response => {
      if (!staticNavigation && response.status === 202) {
        const delay = retryDelay(response);
        surfaceStatus(surface, 'building', 'Building the source comparison…', 'This view will update automatically when it is ready.', true);
        const timer = setTimeout(() => {
          if (q('[data-view="'+name+'"]').classList.contains('active')) void hydrateReviewSurface(name, {force:true});
        }, delay);
        reviewSurfaceRetries.set(name, timer);
        return surface;
      }
      if (!response.ok) throw new Error((await response.text()).trim() || 'request failed');
      installReviewSurface(name, surface, await response.text(), response.headers.get('X-Change-Saga-Next-Cursor') || '');
      surface.dataset.surfaceLoaded = requestKey;
      return surface;
    }).catch(error => {
      if (error.name === 'AbortError') return surface;
      surfaceStatus(surface, 'error', label.title + ' could not be loaded.', error.message, true);
      return surface;
    }).finally(() => {
      if (reviewSurfaceRequests.get(name)?.promise === promise) reviewSurfaceRequests.delete(name);
    });
    reviewSurfaceRequests.set(name, {key:requestKey, controller, promise});
    return promise;
  }

  async function loadReviewSurfacePage(button) {
    const surface = button.closest('[data-review-surface]');
    const name = surface?.dataset.reviewSurface;
    const href = button.dataset.surfaceNext || button.getAttribute('href');
    if (!surface || !name || !href || button.dataset.pageLoading === 'true') return null;
    button.dataset.pageLoading = 'true';
    button.setAttribute('aria-busy', 'true');
    try {
      const response = await fetchNative(reviewSurfaceURL(name, href), {headers:{Accept:'text/html','X-Change-Saga-Async':'true'},credentials:'same-origin'});
      if (!response.ok) throw new Error('page request failed');
      if (!button.isConnected || button.closest('[data-review-surface]') !== surface) return null;
      const wrapper = parseShellHTML(await response.text());
      const page = q('[data-review-surface-page]', wrapper) || q('[data-review-surface-response="'+name+'"]', wrapper) || wrapper;
      const key = page.dataset?.pageKey || button.dataset.pageTarget || '';
      const groups = within(page, '[data-page-items]');
      let appended = 0;
      for (const items of groups) {
        const groupKey = items.dataset.pageItems;
        if (!groupKey) continue;
        const sidebar = q('[data-code-sidebar]');
        const destination = q('[data-page-items="'+CSS.escape(groupKey)+'"]', surface) || (sidebar ? q('[data-page-items="'+CSS.escape(groupKey)+'"]', sidebar) : null);
        if (!destination || destination === items) continue;
        destination.append(...Array.from(items.childNodes));
        appended++;
      }
      if (!appended) {
        const destinationRoot = name === 'code' && key === 'files' ? q('[data-code-sidebar]') : surface;
        const destination = key ? q('[data-page-items="'+CSS.escape(key)+'"]', destinationRoot) : q('[data-page-items]', destinationRoot);
        const items = key ? q('[data-page-items="'+CSS.escape(key)+'"]', page) : q('[data-page-items]', page);
        if (!destination || !items) throw new Error('page response was incomplete');
        destination.append(...Array.from(items.childNodes));
      }
      const next = q('[data-surface-next]', page) || surfaceNextButton(name, response.headers.get('X-Change-Saga-Next-Cursor') || page.dataset?.nextCursor, key);
      if (next) button.replaceWith(next); else button.remove();
      prepareReviewSurface(name, surface);
      return next;
    } catch (_) {
      button.textContent = name === 'manifest' ? 'Coverage paused — try again' : 'Could not load more — try again';
      delete button.dataset.pageLoading;
      button.removeAttribute('aria-busy');
      button.disabled = false;
      button.setAttribute('aria-label', name === 'manifest' ? 'Resume loading coverage' : 'Load the next page');
      return null;
    }
  }

  let reviewDeckHash = location.hash;
  function setView(name, updateURL = true) {
    const wasDeckActive = deckViewerActive();
    if (!q('[data-view="'+name+'"]')) name = 'saga';
    const reviewDeck = q('[data-shell][data-review-deck-shell]');
    const returningToReviewDeck = reviewDeck && name === 'saga' && !q('[data-view="saga"].active');
    if (reviewDeck && name !== 'saga' && q('[data-view="saga"].active')) reviewDeckHash = location.hash;
    qa('[data-view]').forEach(view => view.classList.toggle('active', view.dataset.view === name));
    qa('[data-view-tab]').forEach(tab => {
      const selected = tab.dataset.viewTab === name || (name === 'slides' && tab.dataset.viewTab === 'saga');
      tab.classList.toggle('active', selected);
      tab.setAttribute('aria-selected', String(selected));
      // Roving focus: only the selected tab is in the sequential tab order.
      tab.tabIndex = selected ? 0 : -1;
    });
    const sagaSide = q('.saga-side');
    const codeSide = q('.code-side');
    const codeMeta = q('.top-meta');
    if (sagaSide) sagaSide.hidden = name === 'code';
    if (codeSide) codeSide.hidden = name !== 'code';
    if (codeMeta) codeMeta.hidden = name !== 'code';
    const shell = q('[data-shell]');
    if (shell) {
      shell.classList.toggle('code-mode', name === 'code');
      shell.classList.toggle('surface-mode', name === 'manifest' || name === 'change');
      shell.classList.toggle('slide-mode', name === 'slides' || (name === 'saga' && shell.hasAttribute('data-review-deck-shell')));
    }
    const slideView = slideViewName();
    qa('[data-slide-present]').forEach(button => { button.hidden = name !== slideView; });
    // A hidden view measures as zero, so hotspots are placed once the saga
    // view is actually on screen.
    if (name === 'saga' || name === 'slides') globalThis.requestAnimationFrame?.(positionLandmarkHotspots);
    if (updateURL) {
      const url = new URL(location.href);
      if (name === 'saga') url.searchParams.delete('view'); else url.searchParams.set('view', name);
      if (returningToReviewDeck) url.hash = reviewDeckHash;
      history.pushState({htmx: true, view: name}, '', url);
    }
    if (name === 'slides') void ensureDecks();
    if (name === 'code' || name === 'manifest' || name === 'change') void hydrateReviewSurface(name);
    if (deckViewerActive()) syncDeckNavigation();
    else if (wasDeckActive && q('#nav-state')) applyNavState(q('#nav-state'));
  }

  function filterManifest() {
    const input = q('[data-manifest-filter]');
    const query = (input?.value || '').trim().toLowerCase();
    qa('[data-manifest-panel]').forEach(panel => {
      let visible = 0;
      qa('[data-manifest-search]', panel).forEach(group => {
        const match = !query || group.dataset.manifestSearch.toLowerCase().includes(query);
        group.hidden = !match;
        if (match) visible++;
      });
      // Folders are structure, not matches: hide the ones whose files all went
      // away so the tree never leaves an empty branch behind.
      qa('[data-manifest-folder]', panel).reverse().forEach(folder => {
        folder.hidden = !q('[data-manifest-search]:not([hidden])', folder);
        if (query && !folder.hidden) folder.open = true;
      });
      const empty = q('[data-manifest-empty]', panel);
      if (empty) empty.hidden = visible !== 0 || !query;
    });
  }

  function setManifestMode(mode) {
    qa('[data-manifest-mode]').forEach(button => button.setAttribute('aria-pressed', String(button.dataset.manifestMode === mode)));
    qa('[data-manifest-panel]').forEach(panel => panel.hidden = panel.dataset.manifestPanel !== mode);
    filterManifest();
  }

  function activateManifestMode(mode) {
    const current = new URL(location.href);
    current.searchParams.set('mode', mode);
    history.pushState({htmx: true, view:'manifest', mode}, '', current);
    if (q('[data-manifest-panel="'+mode+'"]')) {
      setManifestMode(mode);
      return Promise.resolve();
    }
    const url = reviewSurfaceURL('manifest');
    url.searchParams.set('mode', mode);
    return hydrateReviewSurface('manifest', {force:true, href:url.toString()});
  }

  function setActiveFragment(fragment) {
    if (!fragment || fragment === activeFragment) return;
    if (activeFragment) activeFragment.classList.remove('active-fragment');
    activeFragment = fragment;
    activeFragment.classList.add('active-fragment');
    // Pointing at an explanation is the clearest signal that it is about to be
    // read, so it is fetched now rather than when it scrolls.
    if (fragment.dataset.fragmentHref) void hydrateFragment(fragment);
  }

  function configureDrawer(mode, title) {
    const drawer = q('.diff-drawer');
    if (!drawer) return;
    drawer.dataset.drawerMode = mode;
    const labels = {deprecations:'Deprecations', documentation:'Technical explanation', fragment:'Related explanation', history:'History', reference:'Linked requirement', code:'Linked code', stories:'Linked stories'};
    const icons = {deprecations:'#i-alert', documentation:'#i-book', fragment:'#i-book', history:'#i-clock', reference:'#i-story', code:'#i-diff', stories:'#i-story'};
    const label = labels[mode] || labels.code;
    drawer.setAttribute('aria-label', label);
    const heading = q('.drawer-head strong', drawer);
    if (heading) heading.textContent = title;
    const icon = q('.drawer-head .i use', drawer);
    if (icon) icon.setAttribute('href', icons[mode] || icons.code);
    const close = q('[data-close-drawer]', drawer);
    if (close) {
      close.setAttribute('aria-label', 'Close ' + label.toLowerCase());
      close.title = 'Close';
    }
  }

  function restoreDrawerContent() {
    referenceRequest?.abort();
    referenceRequest = null;
    const body = q('.drawer-body');
    if (body) within(body, '[data-file-diff-href]').forEach(cancelReviewFile);
    if (drawerRestore) {
      if (drawerRestore.placeholder.isConnected) drawerRestore.placeholder.replaceWith(drawerRestore.fragment);
      drawerRestore = null;
    }
    if (body) body.replaceChildren();
  }

  function showDrawer(opener) {
    opener = diagramAffordanceOwner(opener);
    hideNote();
    // A bound ERD element is an SVGElement; it takes focus like a button.
    drawerOpener = (opener instanceof HTMLElement || opener instanceof SVGElement) && opener.isConnected
      ? opener
      : (document.activeElement instanceof HTMLElement ? document.activeElement : null);
    const drawer = q('.diff-drawer');
    drawer.classList.add('open');
    drawer.removeAttribute('inert');
    drawer.setAttribute('aria-hidden', 'false');
    q('.drawer-backdrop').classList.add('open');
    document.body.style.overflow = 'hidden';
    q('[data-close-drawer]', drawer).focus();
  }

  function openDrawer(templateID, opener) {
    const lazy = qa('[data-target-code-template]').find(candidate => candidate.dataset.targetCodeTemplate === templateID);
    if (lazy) { void hydrateTargetCode(lazy); return; }
    const source = document.getElementById(templateID);
    if (!source) return;
    // WebKit does not consistently move document.activeElement to a button
    // before dispatching its click event. Preserve the event's explicit opener
    // so Escape always restores focus to the control the reviewer activated.
    const returnOpener = drawerRestore ? drawerOpener : notePopover?.contains(opener) ? noteOwner : opener;
    const planBack = planDrawerBack();
    restoreDrawerContent();
    const body = q('.drawer-body');
    installNativeHTML(body, source.innerHTML);
    if (planBack) body.prepend(planBack);
    q('.diff-drawer').classList.remove('plan-node-drawer');
    // An implementation Item's note heads its code, so a reader who cannot
    // hover, such as on a touch screen, still reads it.
    // Lazily loaded code replaces the control that was clicked, so the hotspot
    // it was clicked in is remembered.
    const openerHotspot = returnOpener?.closest?.('.landmark-hotspot') || (noteDrawerHotspot?.isConnected ? noteDrawerHotspot : null);
    noteDrawerHotspot = null;
    const note = q('.review-item-panel', body) ? null : openerHotspot ? noteTemplate(openerHotspot) : drawerNoteTemplate(templateID);
    if (note && q('.element-note-markdown', note.content)) {
      const heading = document.createElement('section');
      heading.className = 'drawer-element-note';
      heading.append(note.content.cloneNode(true));
      body.prepend(heading);
    }
    const attached = q('[data-attached-title]', body);
    configureDrawer('code', attached?.dataset.attachedTitle ? 'Linked code · ' + attached.dataset.attachedTitle : 'Linked code');
    highlightCode(body);
    showDrawer(returnOpener);
    void hydrateReviewItemDiffs(body);
  }

  // A review Item's diffs are fetched when its panel opens: a large pull
  // request's deck would otherwise carry every diff in the page. Each
  // Item's diffs are fetched once per page.
  // An Item with many references arrives a page at a time; "Show more"
  // fetches the next page in place of its button. Fetched pages are kept
  // only while the page that linked them is shown: a page swapped in later
  // may follow a newer head or a changed Saga.
  const reviewItemDiffs = new Map();
  document.addEventListener('htmx:afterSwap', event => {
    if (event.detail?.target?.id === 'page') reviewItemDiffs.clear();
  });
  document.addEventListener('htmx:historyRestore', () => reviewItemDiffs.clear());
  async function hydrateReviewItemDiffs(body) {
    const slot = q('[data-review-item-diffs-href]:not([data-review-more-diffs])', body);
    if (slot) await loadReviewItemDiffs(slot);
  }
  async function loadReviewItemDiffs(slot) {
    const href = slot.dataset.reviewItemDiffsHref;
    if (!href || slot.dataset.reviewItemDiffsLoading === 'true') return;
    slot.dataset.reviewItemDiffsLoading = 'true';
    try {
      if (!reviewItemDiffs.has(href)) {
        reviewItemDiffs.set(href, fetchNative(href, {headers:{Accept:'text/html'},credentials:'same-origin'}).then(response => {
          if (!response.ok) throw new Error('request failed');
          return response.text();
        }));
      }
      const html = await reviewItemDiffs.get(href);
      if (!slot.isConnected) return;
      const page = document.createElement('div');
      installNativeHTML(page, html);
      highlightCode(page);
      slot.replaceWith(...page.childNodes);
    } catch (_) {
      reviewItemDiffs.delete(href);
      delete slot.dataset.reviewItemDiffsLoading;
      if (!slot.isConnected) return;
      const retry = q('.review-more-diffs', slot);
      if (retry) { retry.disabled = false; retry.textContent = 'This code could not be loaded. Try again.'; }
      else slot.innerHTML = '<p class="review-note">This code could not be loaded. Close and reopen the element to try again.</p>';
    }
  }
  document.addEventListener('click', event => {
    const more = event.target.closest?.('[data-review-more-diffs] .review-more-diffs');
    if (!more) return;
    event.preventDefault();
    more.disabled = true;
    void loadReviewItemDiffs(more.closest('[data-review-more-diffs]'));
  });

  let documentationRequest = 0;
  let documentationTrail = [];
  async function openDocumentation(button, back = false) {
    // An Item's control also names the Item, so the drawer can show the
    // exact code that Item selects; definitions reached from there do not.
    const pin = {target:button.dataset.documentationTarget, revision:button.dataset.documentationRevision, item:button.dataset.documentationItem || '', relationship:button.dataset.sourceRelationship || button.dataset.erdRelationship || ''};
    const alreadyOpen = q('.diff-drawer.open')?.dataset.drawerMode === 'documentation';
    const opener = alreadyOpen ? drawerOpener : button;
    if (!alreadyOpen) documentationTrail = [];
    if (!back) documentationTrail.push(pin);
    const request = ++documentationRequest;
    restoreDrawerContent();
    configureDrawer('documentation', 'Technical explanation');
    const body = q('.drawer-body');
    body.textContent = 'Loading explanation…';
    showDrawer(opener);
    const url = new URL('/api/documentation', location.origin);
    url.searchParams.set('target', pin.target); url.searchParams.set('content_digest', pin.revision);
    if (pin.item) url.searchParams.set('item', pin.item);
    if (pin.relationship) url.searchParams.set('relationship', pin.relationship);
    try {
      const response = await fetchNative(url, {credentials:'same-origin'});
      const html = await response.text();
      if (request !== documentationRequest || q('.diff-drawer.open')?.dataset.drawerMode !== 'documentation') return;
      if (!response.ok) throw new Error(html.trim());
      installNativeHTML(body, html);
      if (documentationTrail.length > 1) {
        const previous = document.createElement('button');
        previous.type = 'button'; previous.textContent = 'Back to previous explanation';
        previous.dataset.documentationBack = 'true'; body.prepend(previous);
      }
      highlightCode(body);
      if (pin.relationship) {
        const selected = qa('[data-relationship]', body).find(row => row.dataset.relationship === pin.relationship);
        if (selected) { selected.classList.add('whiteboard-selected-relationship'); selected.scrollIntoView({block:'nearest'}); }
      }
    } catch (error) {
      if (request !== documentationRequest || q('.diff-drawer.open')?.dataset.drawerMode !== 'documentation') return;
      body.textContent = error.message || 'Explanation could not be loaded.';
      const retry = document.createElement('button'); retry.type = 'button'; retry.textContent = 'Try again';
      retry.dataset.documentationTarget = pin.target; retry.dataset.documentationRevision = pin.revision;
      if (pin.item) retry.dataset.documentationItem = pin.item;
      if (pin.relationship) retry.dataset.sourceRelationship = pin.relationship;
      body.append(retry);
    }
  }

  // Read the canonical requirement page in the shared drawer, keeping the
  // test and its scroll position on screen. Never install its shell or nav.
  async function openReferenceDrawer(link) {
    const href = new URL(link.href, location.href);
    if (href.origin !== location.origin) return;
    const returnOpener = link.closest('.diff-drawer.open') ? drawerOpener : link;
    restoreDrawerContent();
    const request = new AbortController();
    referenceRequest = request;
    const body = q('.drawer-body');
    const fullPage = document.createElement('a');
    fullPage.href = href.href;
    fullPage.textContent = 'Open full requirement page';
    const status = document.createElement('p');
    status.setAttribute('role', 'status');
    status.textContent = 'Loading linked requirement…';
    body.append(fullPage);
    const context = link.closest('[data-trace-target]');
    if (context) qa('.trace-note,.trace-rationale', context).forEach(note => body.append(note.cloneNode(true)));
    body.append(status);
    configureDrawer('reference', 'Linked requirement');
    showDrawer(returnOpener);
    try {
      const response = await fetchNative(href, {
        headers: {'HX-Request':'true', 'HX-Target':'page'},
        credentials: 'same-origin', signal: request.signal
      });
      if (!response.ok) throw new Error('requirement request failed');
      const content = q('[data-requirements-page]', parseShellHTML(await response.text()));
      if (!content) throw new Error('requirement response was incomplete');
      if (referenceRequest !== request) return;
      status.replaceWith(content);
      highlightCode(content);
    } catch (_) {
      if (referenceRequest !== request) return;
      status.textContent = 'This reference could not be loaded. Open the full page, or close and reopen to retry.';
    }
  }

  function openStoriesDrawer(button) {
    const source = document.getElementById(button.dataset.openStories);
    if (!source) return;
    restoreDrawerContent();
    installNativeHTML(q('.drawer-body'), source.innerHTML);
    configureDrawer('stories', 'Linked stories');
    showDrawer(button);
  }

  // A record's history opens in the review drawer: when it was introduced,
  // what it replaced, and every commit that changed it.
  async function openHistoryDrawer(href, opener) {
    const drawer = q('.diff-drawer');
    const returnOpener = drawer?.classList.contains('open') ? drawerOpener : opener;
    restoreDrawerContent();
    const surface = document.createElement('div');
    surface.className = 'history-drawer-surface';
    surface.dataset.reviewSurface = 'history';
    surface.dataset.surfaceHref = href;
    q('.drawer-body')?.append(surface);
    configureDrawer('history', 'History');
    showDrawer(returnOpener);
    return hydrateReviewSurface('history', {href:new URL(href, location.href).toString(), force:true});
  }

  // Compare mode highlights the records this change edited or affected;
  // everything else stays reachable but quiet. The Saga is documentation, so
  // neither mode offers approvals or comments on it.
  const layerState = {ready:false, changed:new Set(), affected:new Set(), dom:new Map()};
  function applyLayers(root = document) {
    if (!layerState.ready) return;
    const layerOf = id => layerState.changed.has(id) ? 'changed' : layerState.affected.has(id) ? 'affected' : '';
    const byDOM = new Map();
    layerState.dom.forEach((dom, urn) => byDOM.set(dom, layerOf(urn)));
    within(root, '[data-target]').forEach(element => {
      if (element.closest('[data-review-surface]')) return;
      const layer = layerOf(element.dataset.target);
      element.classList.toggle('layer-changed', layer === 'changed');
      element.classList.toggle('layer-affected', layer === 'affected');
      element.classList.toggle('layer-quiet', !layer);
    });
    within(root, 'nav a[href^="#target-"], .nav a[href^="#target-"]').forEach(link => {
      const layer = byDOM.get(link.getAttribute('href').slice(1)) || '';
      link.classList.toggle('layer-changed', layer === 'changed');
      link.classList.toggle('layer-affected', layer === 'affected');
      link.classList.toggle('layer-quiet', !layer);
    });
  }
  async function loadLayers() {
    if (q('[data-opening]')?.dataset.opening !== 'compare') return;
    for (let attempt = 0; attempt < 120; attempt++) {
      const response = await fetchNative('/api/layers', {headers:{Accept:'application/json'}, credentials:'same-origin'});
      if (!staticNavigation && response.status === 202) { await new Promise(resolve => setTimeout(resolve, retryDelay(response))); continue; }
      if (!response.ok) return;
      const layers = await response.json();
      layerState.changed = new Set(layers.changed || []);
      layerState.affected = new Set(layers.affected || []);
      layerState.dom = new Map(Object.entries(layers.dom || {}));
      layerState.ready = true;
      document.body.dataset.layersReady = 'true';
      applyLayers(document);
      new MutationObserver(records => records.forEach(record => record.addedNodes.forEach(node => {
        if (node.nodeType === 1) applyLayers(node);
      }))).observe(document.body, {childList:true, subtree:true});
      return;
    }
  }

  // One changed file's diff body is fetched the first time a reviewer opens it
  // and then reused for the rest of the session. The page deliberately ships no
  // diff bodies: a large comparison would otherwise appear in the document once
  // per narrative target that explains it and again in the coverage audit, as
  // markup that stays inside a closed disclosure until it is asked for.
  const fileDiffCache = new Map();

  async function fetchFileDiff(href, options = {}) {
    const key = new URL(href, location.href).toString();
    const cached = fileDiffCache.get(key);
    if (cached) return cached;
    const signal = options.signal || new AbortController().signal;
    while (true) {
      const response = await fetchNative(href, {headers:{Accept:'text/html'}, signal});
      if (!staticNavigation && response.status === 202) {
        await abortableDelay(retryDelay(response), signal);
        continue;
      }
      if (!response.ok) throw new Error('diff request failed');
      const result = {
        html:await response.text(),
        next:response.headers.get('X-Change-Saga-Next-Cursor') || '',
        total:Number(response.headers.get('X-Change-Saga-Total')) || 0,
        returned:Number(response.headers.get('X-Change-Saga-Returned')) || 0
      };
      fileDiffCache.set(key, result);
      return result;
    }
  }

  // The page ships the saga as a shell: saga identity, coverage totals, the
  // overview's explanations as descriptors, one summary per chapter, and the
  // navigation outline. Chapter bodies and explanation content arrive from
  // /api/section and /api/fragment as a reviewer reaches them, so first load
  // stays proportional to what is on screen rather than to the whole story.
  const shellCache = new Map();

  function fetchShell(href) {
    let request = shellCache.get(href);
    if (!request) {
      const load = () => fetchNative(href, {headers:{Accept:'text/html'}}).then(async response => {
        if (!staticNavigation && response.status === 202) {
          await new Promise(resolve => setTimeout(resolve, retryDelay(response)));
          return load();
        }
        if (!response.ok) throw new Error('shell request failed');
        return response.text();
      });
      request = load();
      shellCache.set(href, request);
      request.catch(() => shellCache.delete(href));
    }
    return request;
  }

  function parseShellHTML(html) {
    const wrapper = document.createElement('div');
    if (staticNavigation) {
      const template = document.createElement('template');
      template.innerHTML = html;
      staticNavigation.mount(template.content);
      wrapper.append(template.content);
    } else wrapper.innerHTML = html;
    return wrapper;
  }

  function installNativeHTML(target, html) {
    if (staticNavigation) target.replaceChildren(...parseShellHTML(html).childNodes);
    else target.innerHTML = html;
  }

  // Linked-code summaries are small enough to anticipate but expensive enough
  // that a pointer sweep must not fan out across the story. Two speculative
  // requests run at once; clicks promote their request above hover work, and a
  // bounded LRU keeps completed summaries useful without retaining the saga.
  const maxConcurrentTargetCodeLoads = 2;
  const targetCodeCacheLimit = 64;
  const targetCodeResponses = new Map();
  const targetCodeJobs = new Map();
  const targetCodeQueue = [];
  let activeTargetCodeLoads = 0;
  let targetCodeJobOrder = 0;

  function cachedTargetCode(href) {
    const html = targetCodeResponses.get(href);
    if (html === undefined) return null;
    targetCodeResponses.delete(href);
    targetCodeResponses.set(href, html);
    return html;
  }

  function rememberTargetCode(href, html) {
    targetCodeResponses.delete(href);
    targetCodeResponses.set(href, html);
    while (targetCodeResponses.size > targetCodeCacheLimit) {
      targetCodeResponses.delete(targetCodeResponses.keys().next().value);
    }
  }

  function requestAbortError() {
    return new DOMException('Request was cancelled', 'AbortError');
  }

  function abortableDelay(milliseconds, signal) {
    return new Promise((resolve, reject) => {
      if (signal.aborted) { reject(requestAbortError()); return; }
      const timer = setTimeout(resolve, milliseconds);
      signal.addEventListener('abort', () => { clearTimeout(timer); reject(requestAbortError()); }, {once:true});
    });
  }

  async function loadTargetCodeJob(job) {
    while (true) {
      const response = await fetchNative(job.href, {headers:{Accept:'text/html'}, credentials:'same-origin', signal:job.controller.signal});
      if (!staticNavigation && response.status === 202) {
        await abortableDelay(retryDelay(response), job.controller.signal);
        continue;
      }
      if (!response.ok) throw new Error('linked-code request failed');
      return response.text();
    }
  }

  function pumpTargetCodeQueue() {
    targetCodeQueue.sort((left, right) => right.priority-left.priority || left.order-right.order);
    while (activeTargetCodeLoads < maxConcurrentTargetCodeLoads && targetCodeQueue.length) {
      const job = targetCodeQueue.shift();
      if (job.state !== 'queued') continue;
      job.state = 'running';
      job.controller = new AbortController();
      activeTargetCodeLoads++;
      void loadTargetCodeJob(job).then(html => {
        if (job.state === 'cancelled') throw requestAbortError();
        rememberTargetCode(job.href, html);
        installTargetCodeResponse(job.href, html);
        job.resolve(html);
      }).catch(error => job.reject(error)).finally(() => {
        if (targetCodeJobs.get(job.href) === job) targetCodeJobs.delete(job.href);
        activeTargetCodeLoads--;
        pumpTargetCodeQueue();
      });
    }
  }

  function preemptForInteractiveTargetCode(interactiveJob) {
    if (interactiveJob.state !== 'queued' || activeTargetCodeLoads < maxConcurrentTargetCodeLoads) return;
    const victim = Array.from(targetCodeJobs.values())
      .filter(job => job !== interactiveJob && job.state === 'running' && !job.interactive)
      .sort((left, right) => left.priority-right.priority || right.order-left.order)[0];
    victim?.controller.abort();
  }

  function requestTargetCode(href, options = {}) {
    const cached = cachedTargetCode(href);
    if (cached !== null) return Promise.resolve(cached);
    let job = targetCodeJobs.get(href);
    if (!job) {
      let resolve, reject;
      const promise = new Promise((accept, decline) => { resolve = accept; reject = decline; });
      job = {href, promise, resolve, reject, state:'queued', controller:null, scopes:new Set(), interactive:false, priority:0, order:targetCodeJobOrder++};
      targetCodeJobs.set(href, job);
      targetCodeQueue.push(job);
    }
    if (options.scope) job.scopes.add(options.scope);
    if (options.interactive) job.interactive = true;
    job.priority = Math.max(job.priority, options.interactive ? 100 : Number(options.priority || 0));
    preemptForInteractiveTargetCode(job);
    pumpTargetCodeQueue();
    return job.promise;
  }

  function cancelTargetCodeScope(scope) {
    targetCodeJobs.forEach(job => {
      if (!job.scopes.delete(scope) || job.interactive || job.scopes.size) return;
      if (job.state === 'running') {
        job.state = 'cancelled';
        targetCodeJobs.delete(job.href);
        job.controller.abort();
      } else if (job.state === 'queued') {
        job.state = 'cancelled';
        targetCodeJobs.delete(job.href);
        job.reject(requestAbortError());
      }
    });
  }

  const fragmentPrefetchScopes = new WeakMap();

  function fragmentPrefetchScope(fragment) {
    let scope = fragmentPrefetchScopes.get(fragment);
    if (!scope) {
      scope = {fragment, reasons:new Set(), timer:null, started:false};
      fragmentPrefetchScopes.set(fragment, scope);
    }
    return scope;
  }

  function fragmentTargetCodeHrefs(fragment) {
    const direct = q(':scope > .fragment-head [data-target-code-href]', fragment)?.dataset.targetCodeHref || '';
    const seen = new Set();
    const hrefs = [];
    const add = href => { if (href && !seen.has(href)) { seen.add(href); hrefs.push(href); } };
    add(direct);
    within(fragment, '[data-target-code-href]').forEach(control => add(control.dataset.targetCodeHref));
    return {direct, hrefs};
  }

  function beginFragmentPrefetch(fragment, reason) {
    if (!fragment) return;
    const scope = fragmentPrefetchScope(fragment);
    scope.reasons.add(reason);
    if (scope.timer || scope.started) return;
    scope.timer = setTimeout(async () => {
      scope.timer = null;
      if (!scope.reasons.size) return;
      scope.started = true;
      if (fragment.dataset.fragmentHref) await hydrateFragment(fragment);
      if (!scope.reasons.size || !fragment.isConnected) { scope.started = false; return; }
      const targets = fragmentTargetCodeHrefs(fragment);
      targets.hrefs.forEach(href => {
        void requestTargetCode(href, {scope, priority:href === targets.direct ? 10 : 1}).catch(() => {});
      });
    }, 160);
  }

  function endFragmentPrefetch(fragment, reason) {
    const scope = fragmentPrefetchScopes.get(fragment);
    if (!scope) return;
    scope.reasons.delete(reason);
    if (scope.reasons.size) return;
    clearTimeout(scope.timer);
    scope.timer = null;
    scope.started = false;
    cancelTargetCodeScope(scope);
  }

  function installTargetCodeResponse(href, html, preferredButton = null) {
    const response = q('[data-target-code-response]', parseShellHTML(html));
    if (!response) throw new Error('linked-code response was incomplete');
    const readyButton = q('[data-open-diffs]', response);
    const readyTemplate = q('template', response);
    const controls = qa('[data-target-code-href]').filter(candidate => candidate.dataset.targetCodeHref === href);
    const templateID = readyTemplate?.id || controls.find(candidate => candidate.dataset.targetCodeTemplate)?.dataset.targetCodeTemplate || '';
    const staleButtons = templateID ? qa('button[data-open-diffs]').filter(candidate =>
      candidate.dataset.openDiffs === templateID && candidate.getAttribute('aria-label') === 'Open related code') : [];
    const landmarkMarker = ':landmark:';
    const landmarkAt = (response.dataset.targetCodeTarget || '').lastIndexOf(landmarkMarker);
    if (landmarkAt >= 0) {
      const fragmentTarget = response.dataset.targetCodeTarget.slice(0, landmarkAt);
      const landmarkID = response.dataset.targetCodeTarget.slice(landmarkAt + landmarkMarker.length);
      const fragment = qa('.fragment').find(candidate => candidate.dataset.target === fragmentTarget);
      if (fragment) within(fragment, '.landmark-list > div').forEach(row => {
        const anchor = q('a[href^="#"]', row)?.getAttribute('href')?.slice(1) || '';
        const button = q('button[data-open-diffs]', row);
        if (button && anchor.endsWith('--' + landmarkID) && !staleButtons.includes(button)) staleButtons.push(button);
      });
    }
    if (!readyButton || !readyTemplate) {
      controls.forEach(candidate => candidate.remove());
      staleButtons.forEach(candidate => candidate.remove());
      prepareDiffCitations();
      return null;
    }
    const existingTemplate = document.getElementById(readyTemplate.id);
    if (existingTemplate) existingTemplate.replaceWith(readyTemplate);
    else document.body.append(readyTemplate);
    let opener = null;
    controls.forEach(candidate => {
      const replacement = readyButton.cloneNode(true);
      if (candidate === preferredButton) opener = replacement;
      candidate.replaceWith(replacement);
    });
    staleButtons.forEach(candidate => {
      const replacement = readyButton.cloneNode(true);
      if (candidate === preferredButton) opener = replacement;
      candidate.replaceWith(replacement);
    });
    prepareDiffCitations();
    opener ||= qa('button[data-open-diffs]').find(candidate => candidate.dataset.openDiffs === readyButton.dataset.openDiffs) || null;
    return {templateID:readyButton.dataset.openDiffs, opener};
  }

  async function hydrateTargetCode(button, returnOpener = null) {
    const href = button?.dataset.targetCodeHref;
    if (!href || button.dataset.targetCodeLoading === 'true') return;
    const isCurrent = diagramAffordanceActionIsCurrent(button);
    // A control inside the drawer goes with its content, so focus returns past it.
    returnOpener ||= button.closest('.diff-drawer.open') ? drawerOpener : null;
    // A Task's reference says so in its row: a tooltip alone is easily missed.
    const rowError = button.closest('[data-task-code-row]')?.querySelector('[data-task-code-error]');
    if (rowError) rowError.hidden = true;
    button.dataset.targetCodeLoading = 'true';
    button.setAttribute('aria-busy', 'true');
    try {
      const html = await requestTargetCode(href, {interactive:true});
      // Diagram strips are ephemeral. A cached response remains useful, but
      // an action dismissed by camera movement or navigation cannot reopen UI.
      if (!isCurrent()) return;
      const installed = installTargetCodeResponse(href, html, button);
      if (installed) openDrawer(installed.templateID, returnOpener || installed.opener);
    } catch (_) {
      delete button.dataset.targetCodeLoading;
      button.removeAttribute('aria-busy');
      button.title = 'Linked code could not be loaded — try again';
      if (rowError) rowError.hidden = false;
    }
  }

  async function hydrateTargetCodeSummary(button) {
    const href = button?.dataset.targetCodeHref;
    if (!href) return;
    try {
      installTargetCodeResponse(href, await requestTargetCode(href, {priority:20}), button);
    } catch (_) {
      button.title = 'Linked code could not be loaded — try again';
    }
  }

  function installAuxiliaryDiffNext(container, href, cursor) {
    q('[data-aux-file-next]', container)?.remove();
    if (!cursor) return;
    const url = new URL(href, location.href);
    url.searchParams.set('cursor', cursor);
    const button = document.createElement('button');
    button.type = 'button';
    button.dataset.auxFileNext = staticNavigation ? url.href : url.pathname + url.search;
    button.textContent = 'Load more lines';
    button.setAttribute('aria-label', 'Load the next file chunk');
    container.append(button);
  }

  async function appendAuxiliaryDiff(button) {
    const container = button.parentElement;
    const href = button.dataset.auxFileNext;
    if (!container || !href || button.dataset.loading === 'true') return;
    button.dataset.loading = 'true';
    try {
      const result = await fetchFileDiff(href);
      const wrapper = parseShellHTML(result.html);
      const items = q('[data-page-items="lines"]', wrapper);
      const rows = items ? qa('.diff-row', items) : [];
      button.before(...rows);
      installAuxiliaryDiffNext(container, href, result.next);
      highlightCode(container);
      prepareContext(container);
      applyDiffLayout(diffLayout);
    } catch (_) {
      button.textContent = 'Could not load more — try again';
      delete button.dataset.loading;
    }
  }

  async function hydrateChapter(chapter) {
    const href = chapter?.dataset.sectionHref;
    const body = chapter ? q('[data-chapter-body]', chapter) : null;
    if (!href || !body) return;
    if (chapter.dataset.sectionLoading === 'true') { await fetchShell(href).catch(() => {}); return; }
    chapter.dataset.sectionLoading = 'true';
    try {
      const wrapper = parseShellHTML(await fetchShell(href));
      body.replaceChildren(...Array.from(wrapper.childNodes));
      delete chapter.dataset.sectionHref;
      observeDeferredFragments(body);
    } catch (_) {
      const placeholder = q('[data-section-placeholder]', body);
      if (placeholder) placeholder.textContent = 'This chapter could not be loaded. Close and reopen to try again.';
    } finally {
      delete chapter.dataset.sectionLoading;
    }
  }

  function installFragmentContents(article, replacement) {
    const wasActive = article.classList.contains('active-fragment');
    for (const attribute of Array.from(article.attributes)) {
      if (!replacement.hasAttribute(attribute.name)) article.removeAttribute(attribute.name);
    }
    for (const attribute of Array.from(replacement.attributes)) article.setAttribute(attribute.name, attribute.value);
    if (wasActive) article.classList.add('active-fragment');
    article.removeAttribute('data-fragment-href');
    delete article.dataset.fragmentLoading;
    article.replaceChildren(...Array.from(replacement.childNodes));
    prepareLandmarks(article);
    prepareDiffCitations(article);
    highlightCode(article);
    positionLandmarkHotspots();
    return article;
  }

  async function hydrateFragment(article) {
    const href = article?.dataset.fragmentHref;
    if (!href) return article || null;
    if (article.dataset.fragmentLoading === 'true') { await fetchShell(href).catch(() => {}); return article; }
    article.dataset.fragmentLoading = 'true';
    try {
      const replacement = q('.fragment', parseShellHTML(await fetchShell(href)));
      if (!replacement) throw new Error('explanation response was incomplete');
      // The article itself is never swapped out. A reviewer can be part way
      // through clicking a descriptor's controls when its content arrives, and
      // replacing the element under the pointer loses that click: the detached
      // node no longer reaches the document that handles it. Filling the article
      // in place keeps its head where it was and every live control attached,
      // and keeps this explanation the active one without re-selecting it.
      return installFragmentContents(article, replacement);
    } catch (_) {
      delete article.dataset.fragmentLoading;
      const placeholder = q('[data-fragment-placeholder]', article);
      if (placeholder) placeholder.textContent = 'This explanation could not be loaded. Reload the page to try again.';
      return article;
    }
  }

  // A fragment is fetched when it is close enough to be read. Chapter bodies
  // stay hidden until they are opened, so nothing inside a closed chapter is
  // observed and nothing inside it is fetched.
  const fragmentObserver = typeof IntersectionObserver === 'function' ? new IntersectionObserver(entries => {
    entries.forEach(entry => {
      if (!entry.isIntersecting) return;
      fragmentObserver.unobserve(entry.target);
      void hydrateFragment(entry.target);
    });
  }, {rootMargin:'400px'}) : null;

  // Returns when everything this call decided to fetch has arrived, so the page
  // can say when it has finished filling itself in.
  function observeDeferredFragments(root = document) {
    const arriving = [];
    within(root, '[data-fragment-href]').forEach(article => {
      if (!fragmentObserver) { arriving.push(hydrateFragment(article)); return; }
      // What is already on screen is fetched now rather than one frame later.
      // The observer's first callback costs a frame the reviewer would spend
      // looking at a placeholder, and reflowing under a pointer that has
      // already arrived is worse than fetching a little too eagerly.
      if (article.getBoundingClientRect().top <= innerHeight + 400) { arriving.push(hydrateFragment(article)); return; }
      fragmentObserver.observe(article);
    });
    return Promise.all(arriving);
  }

  // A permalink can name a heading, a marked place, or a comment inside a
  // chapter nobody has opened yet. The server answers where one anchor lives;
  // shipping the same answer as an index would put every anchor in the document
  // into every first load, which is the cost this shell exists to remove.
  const anchorPlaces = new Map();

  function locateAnchor(id) {
    let request = anchorPlaces.get(id);
    if (!request) {
      request = fetchNative('/api/locate?anchor=' + encodeURIComponent(id), {headers:{Accept:'application/json'}})
        .then(response => response.ok ? response.json() : null)
        .catch(() => null);
      anchorPlaces.set(id, request);
    }
    return request;
  }

  async function revealAnchor(id) {
    if (!id) return null;
    let element = document.getElementById(id);
    const pending = !element ||
      element.closest('[data-section-href]') !== null ||
      element.closest('[data-fragment-href]') !== null;
    if (pending) {
      const place = await locateAnchor(id);
      if (place?.chapter) await hydrateChapter(document.getElementById(place.chapter));
      if (place?.fragment) await hydrateFragment(document.getElementById(place.fragment));
      element = document.getElementById(id);
    }
    const destination = document.getElementById(id);
    const chapter = destination?.closest('[data-chapter]');
    if (chapter) await setChapterOpen(chapter, true);
    return document.getElementById(id);
  }

  // Coverage shows the same bodies to answer a different question, so it uses
  // the same per-file endpoint and the same cache. Only the disclosure that
  // owns a surface hydrates it, so opening one narrative target does not pull
  // in every file underneath it.
  async function hydrateManifestDiff(surface) {
    if (surface.dataset.manifestDiffLoaded === 'true' || surface.dataset.manifestDiffLoading === 'true') return;
    const href = surface.dataset.manifestDiffHref;
    const rows = q('[data-manifest-diff-rows]', surface);
    if (!href || !rows) return;
    surface.dataset.manifestDiffLoading = 'true';
    surface.classList.add('loading');
    try {
      const wrapper = document.createElement('div');
      const result = await fetchFileDiff(href);
      installNativeHTML(wrapper, result.html);
      rows.replaceChildren(...Array.from(wrapper.childNodes));
	  installAuxiliaryDiffNext(rows, href, result.next);
      surface.dataset.manifestDiffLoaded = 'true';
      highlightCode(rows);
    } catch (_) {
      const placeholder = q('[data-diff-placeholder]', rows);
      if (placeholder) placeholder.textContent = 'This file diff could not be loaded. Close and reopen to try again.';
    } finally {
      delete surface.dataset.manifestDiffLoading;
      surface.classList.remove('loading');
    }
  }

  function continuedPageURL(href, cursor) {
    if (!cursor) return '';
    const url = new URL(href, location.href);
    url.searchParams.set('cursor', cursor);
    // Static DOM URLs already carry the deployment prefix. Keep the absolute
    // coordinate through continuation instead of turning it into a native path.
    return staticNavigation ? url.href : url.pathname + url.search;
  }

  async function hydrateCoverageFile(details) {
    if (!details?.open || details.dataset.coverageFileLoaded === 'true' || details.dataset.coverageFileLoading === 'true') return;
    let href = details.dataset.coverageFileHref;
    const destination = q('[data-coverage-file-mappings]', details);
    if (!href || !destination) return;
    details.dataset.coverageFileLoading = 'true';
    let first = true;
    try {
      while (href && details.isConnected) {
        const response = await fetchNative(href, {headers:{Accept:'text/html','X-Change-Saga-Async':'true'},credentials:'same-origin'});
        if (!staticNavigation && response.status === 202) {
          await new Promise(resolve => setTimeout(resolve, retryDelay(response)));
          continue;
        }
        if (!response.ok) throw new Error('file coverage request failed');
        const page = q('[data-coverage-file-response]', parseShellHTML(await response.text()));
        if (!page) throw new Error('file coverage response was incomplete');
        const items = q('[data-page-items="coverage-file"]', page);
        if (!items) throw new Error('file coverage response was incomplete');
        const inserted = Array.from(items.childNodes);
        if (first) destination.replaceChildren(...inserted); else destination.append(...inserted);
        first = false;
        href = continuedPageURL(href, response.headers.get('X-Change-Saga-Next-Cursor') || page.dataset.nextCursor);
        await new Promise(resolve => setTimeout(resolve, 0));
      }
      details.dataset.coverageFileLoaded = 'true';
      if (!destination.childNodes.length) destination.innerHTML = '<p class="diff-placeholder">This file is not explained yet.</p>';
    } catch (_) {
      const placeholder = q('.diff-placeholder', destination);
      if (placeholder) placeholder.textContent = 'Coverage details could not be loaded. Close and reopen to try again.';
    } finally {
      delete details.dataset.coverageFileLoading;
    }
  }

  async function hydrateCoverageTarget(details) {
    if (!details?.open || details.dataset.coverageTargetLoaded === 'true' || details.dataset.coverageTargetLoading === 'true') return;
    let href = details.dataset.coverageTargetHref;
    const destination = q('[data-coverage-target-files]', details);
    if (!href || !destination) return;
    details.dataset.coverageTargetLoading = 'true';
    let first = true;
    try {
      while (href && details.isConnected) {
        const response = await fetchNative(href, {headers:{Accept:'text/html','X-Change-Saga-Async':'true'},credentials:'same-origin'});
        if (!staticNavigation && response.status === 202) {
          await new Promise(resolve => setTimeout(resolve, retryDelay(response)));
          continue;
        }
        if (!response.ok) throw new Error('target coverage request failed');
        const page = q('[data-coverage-target-response]', parseShellHTML(await response.text()));
        if (!page) throw new Error('target coverage response was incomplete');
        const items = q('[data-page-items="target-files"]', page);
        if (!items) throw new Error('target coverage response was incomplete');
        const inserted = Array.from(items.childNodes);
        if (first) destination.replaceChildren(...inserted); else destination.append(...inserted);
        first = false;
        href = continuedPageURL(href, response.headers.get('X-Change-Saga-Next-Cursor') || page.dataset.nextCursor);
        filterManifest();
        await new Promise(resolve => setTimeout(resolve, 0));
      }
      details.dataset.coverageTargetLoaded = 'true';
      if (!destination.childNodes.length) destination.innerHTML = '<p class="diff-placeholder">This part of the story has no linked files.</p>';
    } catch (_) {
      const placeholder = q('.diff-placeholder', destination);
      if (placeholder) placeholder.textContent = 'Linked files could not be loaded. Close and reopen to try again.';
    } finally {
      delete details.dataset.coverageTargetLoading;
    }
  }

  function hydrateOpenedManifestDiffs(details) {
    if (!details?.open) return;
    qa('[data-manifest-diff-href]', details)
      .filter(surface => surface.closest('details') === details)
      .forEach(hydrateManifestDiff);
  }

  async function openFragmentDrawer(anchor, opener) {
	anchor = decodeURIComponent(String(anchor || '').replace(/^#/, ''));
    const destination = await revealAnchor(anchor);
    let fragment = destination?.matches('.fragment') ? destination : destination?.closest('.fragment');
    let borrowed = Boolean(fragment);
    if (!fragment) {
      // The explanation belongs to another page, such as its feature's: fetch it
      // for the drawer instead of moving it out of this page.
      const place = await locateAnchor(anchor);
      if (!place?.target) return;
      try {
        fragment = q('.fragment', parseShellHTML(await fetchShell('/api/fragment?target=' + encodeURIComponent(place.target))));
      } catch (_) { fragment = null; }
      if (!fragment) return;
    }
    restoreDrawerContent();
    if (borrowed) {
      const placeholder = document.createComment('change-saga fragment drawer');
      fragment.replaceWith(placeholder);
      drawerRestore = {fragment, placeholder};
    }
    q('.drawer-body').append(fragment);
    if (!borrowed) { prepareLandmarks(fragment); highlightCode(fragment); }
    configureDrawer('fragment', fragment.dataset.fragmentTitle || 'Related explanation');
    setActiveFragment(fragment);
    showDrawer(opener);
    positionLandmarkHotspots();
    requestAnimationFrame(() => {
      const visual = q('[data-landmark-visual="' + CSS.escape(anchor) + '"]', fragment);
      (visual || destination).scrollIntoView({block:'center'});
    });
  }

  function closeDrawer() {
 deprecationRequest++; hideDeprecationPreview();
    documentationRequest++; documentationTrail = [];
    const drawer = q('.diff-drawer');
    if (!drawer) return;
    const wasOpen = drawer.classList.contains('open');
    drawer.classList.remove('open', 'plan-node-drawer');
    drawer.setAttribute('aria-hidden', 'true');
    // Return focus before the drawer becomes inert. WebKit does not always make
    // a clicked close button active, so do not condition this on activeElement
    // still being inside the drawer.
    if (wasOpen && drawerOpener?.isConnected) {
      // Focus returning to a hotspot's control does not reopen its popover.
      noteFocusQuiet = true;
      drawerOpener.focus();
      noteFocusQuiet = false;
    }
    drawer.setAttribute('inert', '');
    q('.drawer-backdrop').classList.remove('open');
    document.body.style.overflow = '';
    restoreDrawerContent();
    drawerOpener = null;
    configureDrawer('code', 'Linked code');
  }

  document.addEventListener('pointerover', event => {
    if (event.pointerType !== 'touch') setSlideStoryPreview(event.target, 'pointer', true);
    const slideDiffButton = slideDiffSummaryButton(event.target);
    if (event.pointerType !== 'touch' && slideDiffButton && !(event.relatedTarget instanceof Node && slideDiffButton.contains(event.relatedTarget))) {
      setSlideDiffPreview(slideDiffButton, 'pointer', true);
    }
    const fragment = event.target.closest('.fragment');
    if (fragment) setActiveFragment(fragment);
    if (event.pointerType !== 'touch' && fragment && !(event.relatedTarget instanceof Node && fragment.contains(event.relatedTarget))) {
      beginFragmentPrefetch(fragment, 'pointer');
    }
  });

  document.addEventListener('pointerout', event => {
    const storyButton = event.target.closest?.('[data-open-stories]');
    if (event.pointerType !== 'touch' && storyButton && !(event.relatedTarget instanceof Node && storyButton.contains(event.relatedTarget))) setSlideStoryPreview(storyButton, 'pointer', false);
    const slideDiffButton = slideDiffSummaryButton(event.target);
    if (event.pointerType !== 'touch' && slideDiffButton && !(event.relatedTarget instanceof Node && slideDiffButton.contains(event.relatedTarget))) {
      setSlideDiffPreview(slideDiffButton, 'pointer', false);
    }
    const fragment = event.target.closest('.fragment');
    if (event.pointerType !== 'touch' && fragment && !(event.relatedTarget instanceof Node && fragment.contains(event.relatedTarget))) {
      endFragmentPrefetch(fragment, 'pointer');
    }
  });

  document.addEventListener('focusin', event => {
    setSlideStoryPreview(event.target, 'focus', true);
    const slideDiffButton = slideDiffSummaryButton(event.target);
    if (slideDiffButton && !(event.relatedTarget instanceof Node && slideDiffButton.contains(event.relatedTarget))) {
      setSlideDiffPreview(slideDiffButton, 'focus', true);
    }
    const fragment = event.target.closest('.fragment');
    if (fragment) setActiveFragment(fragment);
    if (fragment && !(event.relatedTarget instanceof Node && fragment.contains(event.relatedTarget))) beginFragmentPrefetch(fragment, 'focus');
  });

  document.addEventListener('focusout', event => {
    const storyButton = event.target.closest?.('[data-open-stories]');
    if (storyButton && !(event.relatedTarget instanceof Node && storyButton.contains(event.relatedTarget))) setSlideStoryPreview(storyButton, 'focus', false);
    const slideDiffButton = slideDiffSummaryButton(event.target);
    if (slideDiffButton && !(event.relatedTarget instanceof Node && slideDiffButton.contains(event.relatedTarget))) {
      setSlideDiffPreview(slideDiffButton, 'focus', false);
    }
    const fragment = event.target.closest('.fragment');
    if (fragment && !(event.relatedTarget instanceof Node && fragment.contains(event.relatedTarget))) endFragmentPrefetch(fragment, 'focus');
  });

  document.addEventListener('click', event => {
    const landmarkToggle = event.target.closest?.('[data-landmark-menu-toggle]');
    if (landmarkToggle) {
      const list = q('.landmark-list', landmarkToggle.parentElement);
      list.hidden = !list.hidden;
      landmarkToggle.setAttribute('aria-expanded', String(!list.hidden));
      return;
    }
    if (event.target.closest?.('[data-deck-overview] a')) return;
    const slideThumbnail = event.target.closest?.('[data-slide-thumbnail]');
    if (slideThumbnail) {
      const slides = deckViewerSlides();
      const index = slides.findIndex(slide => slide.dataset.slideTarget === slideThumbnail.dataset.slideTarget);
      if (index >= 0) {
        if (slideViewName() === 'slides') setView('slides');
        activateDeckSlide(index, true);
      } else if (!slides.length && q('[data-deck-host]')) {
        // The viewer is still arriving: show where it will be, and open this
        // slide when it does.
        pendingSlide = slideThumbnail.dataset.slideTarget;
        setView('slides');
      }
      return;
    }
    if (event.target.closest?.('[data-slide-present],[data-slide-exit-presentation]')) {
      void toggleSlidePresentation();
      return;
    }
    const slideDirection = event.target.closest?.('[data-slide-previous],[data-slide-next]');
    if (slideDirection) {
      stepDeckSlide(slideDirection.matches('[data-slide-next]') ? 1 : -1);
      return;
    }
    const retryFile = event.target.closest?.('[data-retry-file]');
    if (retryFile) {
      void hydrateReviewFile(retryFile.closest('[data-file-diff-href]'), {force:true});
      return;
    }
    const nextAuxiliaryPage = event.target.closest?.('[data-aux-file-next]');
    if (nextAuxiliaryPage) {
      void appendAuxiliaryDiff(nextAuxiliaryPage);
      return;
    }
    const retrySurface = event.target.closest?.('[data-retry-surface]');
    if (retrySurface) {
      void hydrateReviewSurface(retrySurface.dataset.retrySurface, {force:true});
      return;
    }
    const nextSurfacePage = event.target.closest?.('[data-surface-next]');
    if (nextSurfacePage) {
      event.preventDefault();
      const surface = nextSurfacePage.closest('[data-review-surface]');
      if (surface?.dataset.reviewSurface === 'manifest') beginContinuousCoverageLoad(surface);
      else void loadReviewSurfacePage(nextSurfacePage);
      return;
    }
    const referenceLink = event.target.closest?.('[data-open-reference]');
    if (referenceLink) {
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return;
      event.preventDefault();
      void openReferenceDrawer(referenceLink);
      return;
    }
    const boundedLink = event.target.closest?.('a[href]');
    if (boundedLink && !boundedLink.hasAttribute('data-open-fragment') && !boundedLink.getAttribute('href')?.startsWith('#') && !event.defaultPrevented && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey && (!boundedLink.target || boundedLink.target === '_self')) {
      const destination = new URL(boundedLink.href, location.href);
      const view = destination.searchParams.get('view');
      if (destination.origin === location.origin && destination.pathname === location.pathname && (view === 'code' || view === 'manifest')) {
        event.preventDefault();
        history.pushState({htmx: true, view}, '', destination);
        setView(view, false);
        if (boundedLink.closest('.diff-drawer.open')) closeDrawer();
        return;
      }
    }
    const fragmentDrawerLink = event.target.closest?.('[data-open-fragment]');
    if (fragmentDrawerLink) {
      event.preventDefault();
      openFragmentDrawer(fragmentDrawerLink.dataset.openFragment, fragmentDrawerLink);
      return;
    }
    const sagaLink = event.target.closest?.('a[href^="#"]');
    // A hydrated Markdown citation is still an in-page link, but linked-code
    // activation takes precedence over its original footnote navigation.
    if (sagaLink && !sagaLink.hasAttribute('data-open-diffs')) {
      event.preventDefault();
      const id = decodeURIComponent(sagaLink.getAttribute('href').slice(1));
      const sagaURL = new URL(location.href);
      ['view', 'file', 'ref', 'mode'].forEach(key => sagaURL.searchParams.delete(key));
      sagaURL.hash = id;
      history.pushState({htmx: true, view:'saga'}, '', sagaURL);
      if (sagaLink.closest('.diff-drawer.open')) closeDrawer();
      // pushState deliberately does not dispatch hashchange or perform native
      // anchor scrolling. Run the same lazy reveal, view switch, highlight,
      // and scroll path used for initial and browser-history navigation.
      if (id) void activateLandmark();
      else setView('saga', false);
      return;
    }
    const permalink = event.target.closest('[data-copy-link]');
    if (permalink) { copyPermalink(permalink); return; }
    const docTwisty = event.target.closest('[data-doc-twisty]');
    if (docTwisty) { toggleDocNode(docTwisty); return; }
    const deckToggle = event.target.closest('[data-deck-toggle]');
    if (deckToggle) { toggleDocNode(deckToggle); return; }
    const docToggle = event.target.closest('[data-doc-toggle]');
    if (docToggle) { toggleDocNode(docToggle); return; }
    const chapterToggle = event.target.closest('[data-chapter-toggle]');
    if (chapterToggle) { toggleChapter(chapterToggle); return; }
    const viewTab = event.target.closest('[data-view-tab]');
    if (viewTab) { setView(viewTab.dataset.viewTab); return; }
    const historyButton = event.target.closest('[data-open-history]');
    if (historyButton) { event.preventDefault(); void openHistoryDrawer(historyButton.dataset.historyHref, historyButton); return; }
    const manifestMode = event.target.closest('[data-manifest-mode]');
    if (manifestMode) { void activateManifestMode(manifestMode.dataset.manifestMode); return; }
    const treeToggle = event.target.closest('[data-toggle-tree]');
    if (treeToggle) {
      const hidden = q('[data-shell]')?.classList.contains('tree-hidden');
      setTreeVisible(Boolean(hidden));
      if (hidden) setTimeout(() => q('[data-file-filter]')?.focus(), 0);
      else q('.code-toolbar [data-toggle-tree]')?.focus();
      return;
    }
    const relatedToggle = event.target.closest('[data-toggle-related]');
    if (relatedToggle) {
      const hidden = q('[data-code-workspace]')?.classList.contains('related-hidden');
      setRelatedVisible(Boolean(hidden));
      if (!hidden) q('.code-toolbar [data-toggle-related]')?.focus();
      return;
    }
    // Scoped to the toolbar buttons: a diff surface also carries data-layout.
    const layout = event.target.closest('button[data-layout]');
    if (layout) { applyDiffLayout(layout.dataset.layout, {remember:true}); return; }
    const targetCodeButton = event.target.closest('[data-target-code-href]');
    const storiesButton = event.target.closest('[data-open-stories]');
    if (storiesButton) { event.preventDefault(); openStoriesDrawer(storiesButton); return; }
    if (targetCodeButton) { event.preventDefault(); void hydrateTargetCode(targetCodeButton); return; }
    const documentationButton = event.target.closest('[data-documentation-target]');
    if (documentationButton) {event.preventDefault(); void openDocumentation(documentationButton); return;}
    if (event.target.closest('[data-documentation-back]')) {event.preventDefault(); documentationTrail.pop(); const pin = documentationTrail[documentationTrail.length-1]; if(pin) void openDocumentation({dataset:{documentationTarget:pin.target,documentationRevision:pin.revision,documentationItem:pin.item,sourceRelationship:pin.relationship}},true); return;}
    const drawerButton = event.target.closest('[data-open-diffs]');
    if (drawerButton) { event.preventDefault(); openDrawer(drawerButton.dataset.openDiffs, drawerButton); return; }
    // A Plan Item's control opens its slide-out from the Plan script's listener.
    if (event.target.closest('.landmark-hotspot [data-plan-drawer]')) return;
    // An unbound note needs pointer events to reveal its info control. Its
    // body still opens the enclosing Item, just as clicking through it did.
    const noteVisual = event.target.closest?.('.element-note-hotspot');
    const landmarkVisual = event.target.closest?.('[data-landmark-visual]') || (noteVisual && document.elementsFromPoint(event.clientX, event.clientY).find(element => element.matches('[data-landmark-visual]:not(.callout-hotspot)')));
    if (noteVisual && landmarkVisual) noteDrawerHotspot = landmarkVisual;
    if (landmarkVisual && activateLandmarkCode(landmarkVisual)) { event.preventDefault(); return; }
    if (event.target.closest('[data-close-drawer]')) { closeDrawer(); return; }
    const fragment = event.target.closest('.fragment');
    if (fragment) setActiveFragment(fragment);
  });

  // An observed Coverage row renders its record's code only when opened.
  async function hydrateLazyDetails(details) {
    if (details.dataset.lazyLoaded === 'true' || details.dataset.lazyLoading === 'true') return;
    const body = q('[data-lazy-body]', details);
    if (!body) return;
    details.dataset.lazyLoading = 'true';
    try {
      const response = await fetchNative(details.dataset.lazyHref, {headers:{Accept:'text/html'},credentials:'same-origin'});
      if (!response.ok) throw new Error('request failed');
      installNativeHTML(body, await response.text());
      details.dataset.lazyLoaded = 'true';
      highlightCode(body);
    } catch (_) {
      body.innerHTML = '<p class="diff-placeholder">This code could not be loaded. Close and reopen to try again.</p>';
    } finally {
      delete details.dataset.lazyLoading;
    }
  }

  // The overview's coverage line starts as a placeholder and is replaced by
  // the totals once they can be read. A comparison that is still building
  // answers 202, and the line asks again; a failure leaves a quiet pointer
  // to the Coverage tab instead of a spinner that never ends.
  async function loadCoverageTotals() {
    const line = q('[data-coverage-loading]');
    const href = line?.dataset.totalsHref;
    if (!line || !href) return;
    for (let attempt = 0; attempt < 120 && line.isConnected; attempt++) {
      let response;
      try {
        response = await fetchNative(href, {headers:{Accept:'text/html','X-Change-Saga-Async':'true'},credentials:'same-origin'});
      } catch (_) { break; }
      if (!staticNavigation && response.status === 202) {
        await new Promise(resolve => setTimeout(resolve, retryDelay(response)));
        continue;
      }
      if (!response.ok) break;
      const replacement = q('[data-coverage-totals]', parseShellHTML(await response.text()));
      if (replacement) { line.replaceWith(replacement); return; }
      break;
    }
    if (line.isConnected) {
      line.classList.remove('loading');
      line.removeAttribute('data-coverage-loading');
      line.textContent = 'Coverage is on the Coverage tab.';
    }
  }

  document.addEventListener('toggle', event => {
    const details = event.target.closest?.('details');
    if (!details) return;
    if (!details.open) {
      if (details.dataset.fileDiffHref) cancelReviewFile(details);
      return;
    }
    if (details.dataset.fileDiffHref) void hydrateReviewFile(details);
    if (details.dataset.coverageFileHref) void hydrateCoverageFile(details);
    if (details.dataset.coverageTargetHref) void hydrateCoverageTarget(details);
    if (details.dataset.lazyHref) void hydrateLazyDetails(details);
    hydrateOpenedManifestDiffs(details);
  }, true);

  document.addEventListener('input', event => {
    if (event.target.matches?.('[data-file-filter]')) filterTree();
    if (event.target.matches?.('[data-manifest-filter]')) filterManifest();
    const directory = event.target.matches?.('[data-directory-filter],[data-directory-archived]') ? event.target.closest('[data-directory]') : null;
    if (directory) filterDirectory(directory);
  });

  document.addEventListener('keydown', event => {
    if (event.key === 'Escape' && document.body.classList.contains('presentation-fallback')) {
      document.body.classList.remove('presentation-fallback');
      syncSlidePresentation();
      return;
    }
    const reviewDisclosure = event.target.closest?.('details.review-slide-menu[open],details.review-compose[open],details.review-decision-editor[open],details.review-source[open]');
    if (event.key === 'Escape' && reviewDisclosure) {
      event.preventDefault();
      reviewDisclosure.open = false;
      q('summary', reviewDisclosure)?.focus();
      return;
    }
    if (['ArrowLeft', 'ArrowRight', 'PageUp', 'PageDown'].includes(event.key) && !q('.diff-drawer.open') && deckViewerActive() && deckViewerSlides().length && !event.target.matches?.('input,textarea,select,[contenteditable="true"]')) {
      event.preventDefault();
      stepDeckSlide(event.key === 'ArrowRight' || event.key === 'PageDown' ? 1 : -1);
      return;
    }
    const workspaceTab = event.target.closest?.('[data-view-tab]');
    if (workspaceTab && ['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) {
      const tabs = qa('[data-view-tab]');
      const index = tabs.indexOf(workspaceTab);
      const step = event.key === 'ArrowLeft' ? -1 : 1;
      const next = event.key === 'Home' ? tabs[0]
        : event.key === 'End' ? tabs[tabs.length - 1]
        : tabs[(index + step + tabs.length) % tabs.length];
      event.preventDefault();
      setView(next.dataset.viewTab);
      next.focus();
      return;
    }
    const treeItem = event.target.closest('.file-tree [role=treeitem]');
    if (treeItem && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
      const items = qa('.file-tree [role=treeitem]').filter(item => !item.hidden && !item.closest('[hidden]'));
      const index = items.indexOf(treeItem);
      const next = items[index + (event.key === 'ArrowDown' ? 1 : -1)];
      if (next) next.focus();
      event.preventDefault();
      return;
    }
    if (event.key === 'Escape') closeDrawer();
  });

` + reviewAsyncJavaScript + reviewLinesJavaScript + `
  async function prepareReviewAnnotations() {
    const deck = q('#page [data-review-deck]');
    if (!deck) return;
    const signal = pageScope.signal;
    const reviewID = deck.dataset.review;
    const token = deck.dataset.reviewToken || '';
    const status = document.createElement('p');
    status.className = 'review-annotation-status';
    status.style.pointerEvents='none';
    status.setAttribute('role', 'status');
    status.hidden = true;
    deck.append(status);
    let statusTimer = 0;
    const announce = (message, failed = false) => {
      clearTimeout(statusTimer);
      status.textContent = message;
      const openComposer=q('.review-annotation-compose:not([hidden])');
      status.style.bottom=openComposer ? (openComposer.offsetHeight+32)+'px' : '18px';
      status.classList.toggle('failed', failed);
      status.hidden = false;
      if (!failed) statusTimer = setTimeout(() => { status.hidden = true; }, 1600);
    };
    const layers = new Map();
    qa('.review-deck-slide').forEach(slide => {
      const stage = q('.fragment-stage', slide);
      if (!stage) return;
      const layer = document.createElement('div');
      layer.className = 'review-annotation-layer';
      layer.dataset.annotationTarget = slide.dataset.slideTarget;
      stage.append(layer);
      layers.set(slide.dataset.slideTarget, layer);
    });
    const response = await fetchNative('/reviews/' + encodeURIComponent(reviewID) + '/annotations', {headers:{Accept:'application/json'}});
    if (!response.ok) { announce('Annotations are unavailable. The review deck is still readable.', true); return; }
    const payload = await response.json();
    let selected = null;
    let tool = 'pointer';
    let draft = null;
    const undo = [], redo = [], latestAnchors = new Map();
    const clone = value => JSON.parse(JSON.stringify(value));
    const clamp = value => Math.max(0, Math.min(1, value));
    const point = (event, layer) => {
      const rect = layer.getBoundingClientRect();
      return {x:clamp((event.clientX-rect.left)/rect.width), y:clamp((event.clientY-rect.top)/rect.height)};
    };
    const currentSlide = () => q('.review-deck-slide.active');
    const currentLayer = () => q('.review-annotation-layer', currentSlide());
    let annotationSaving = false;
    const entries = new Map();
    const refreshAnnotations = async () => {
      const response = await fetchNative('/reviews/' + encodeURIComponent(reviewID) + '/annotations', {headers:{Accept:'application/json'},cache:'no-store'});
      if (!response.ok) throw new Error('Saved annotations could not be checked.');
      const current = await response.json(); payload.Frozen=current.Frozen;
      for (const incoming of current.Annotations || []) {
        const entry=entries.get(incoming.ID);
        if (!entry) { render(incoming); continue; }
        if (JSON.stringify([entry.Anchor,entry.Messages,entry.Deleted]) === JSON.stringify([incoming.Anchor,incoming.Messages,incoming.Deleted])) continue;
        const oldForm=q('form',entry.element), oldField=oldForm && q('textarea',oldForm);
        const text=oldField?.value || '', focused=oldField===document.activeElement, open=q('details',entry.element)?.open;
        entry.element?.remove(); Object.assign(entry,incoming); entry.anchor=clone(incoming.Anchor); render(entry);
        const field=entry.element && q('textarea',entry.element);
        if(field) { field.value=text; if(focused) field.focus({preventScroll:true}); }
        const details=entry.element && q('details',entry.element); if(details) details.open=Boolean(open);
      }
      if(selected) select(selected.Deleted ? null : selected);
      if(current.Frozen) { deck.dataset.reviewFrozen='true'; qa('button,input,textarea',toolbar).forEach(control=>control.disabled=true); qa('.review-annotation-reply button,.review-annotation-reply textarea,[data-review-annotation-toggle]',deck).forEach(control=>control.disabled=true); }
    };
    deck.addEventListener('review-feedback-checked',()=>void refreshAnnotations().catch(()=>announce('Saved annotations could not be checked.',true)));
    const post = async (fields, refresh = true) => {
      if(annotationSaving) return false;
      annotationSaving=true; toolbar.setAttribute('aria-busy','true');
      const toolControls=qa('button,input',toolbar).map(control=>({control,disabled:control.disabled}));
      toolControls.forEach(({control})=>control.disabled=true);
      const buttons=qa('button,textarea',composer); buttons.forEach(button=>button.disabled=true);
      announce('Saving annotation…');
      try {
        const target=fields.target || entries.get(fields.reply_to)?.Target;
        const result=await reviewAsync.post('/reviews/' + encodeURIComponent(reviewID) + '/comment',fields,target);
        if(!result.saved) { status.hidden=true; reviewAsync.announce(result.message || 'The save was refused. Your draft is retained.',target,Boolean(result.ambiguous)); return false; }
        try { await refreshAnnotations(); announce('Annotation saved.'); }
        catch(_) { status.hidden=true; reviewAsync.announce('Annotation saved. Its display could not be refreshed.',target,true); }
        return true;
      } finally { annotationSaving=false; toolbar.removeAttribute('aria-busy'); toolControls.forEach(({control,disabled})=>control.disabled=disabled||Boolean(deck.dataset.reviewFrozen)); buttons.forEach(button=>button.disabled=Boolean(deck.dataset.reviewFrozen)); }
    };
    const bounds = anchor => {
      if (anchor.type === 'note') return {x:anchor.note.x,y:anchor.note.y,w:.16,h:.12};
      const shapes = anchor.shapes || [];
      const points = shapes.flatMap(shape => shape.points || []);
      const xs = shapes.flatMap(shape => [shape.x || 0,(shape.x || 0)+(shape.width || 0)]).concat(points.map(p=>p.x));
      const ys = shapes.flatMap(shape => [shape.y || 0,(shape.y || 0)+(shape.height || 0)]).concat(points.map(p=>p.y));
      return {x:Math.min(...xs),y:Math.min(...ys),w:Math.max(...xs)-Math.min(...xs),h:Math.max(...ys)-Math.min(...ys)};
    };
    const shapeNode = shape => {
      const ns='http://www.w3.org/2000/svg';
      let node;
      if (shape.type === 'path') {
        node=document.createElementNS(ns,'polyline');
        node.setAttribute('points',(shape.points||[]).map(p=>(p.x*1000)+','+(p.y*562.5)).join(' '));
        node.setAttribute('fill','none');
      } else {
        node=document.createElementNS(ns,shape.type === 'ellipse' ? 'ellipse' : 'rect');
        if (shape.type === 'ellipse') {
          node.setAttribute('cx',(shape.x+shape.width/2)*1000);node.setAttribute('cy',(shape.y+shape.height/2)*562.5);
          node.setAttribute('rx',shape.width*500);node.setAttribute('ry',shape.height*281.25);
        } else {
          node.setAttribute('x',shape.x*1000);node.setAttribute('y',shape.y*562.5);
          node.setAttribute('width',shape.width*1000);node.setAttribute('height',shape.height*562.5);
        }
        node.setAttribute('fill',shape.type === 'highlight' ? (shape.color || '#f2bd4b') : 'transparent');
        if (shape.type === 'highlight') node.setAttribute('fill-opacity','.28');
      }
      node.setAttribute('stroke',shape.color || '#d04832');
      node.setAttribute('stroke-width',Math.max(2,(shape.stroke_width||.004)*1000));
      node.setAttribute('vector-effect','non-scaling-stroke');
      return node;
    };
    let draftVisual=null;
    const clearDraftVisual=()=>{draftVisual?.remove();draftVisual=null;};
    const showDraftVisual=(layer,anchor)=>{
      clearDraftVisual();
      const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
      svg.classList.add('review-annotation-draft');svg.setAttribute('viewBox','0 0 1000 562.5');svg.setAttribute('preserveAspectRatio','none');
      (anchor.shapes||[]).forEach(shape=>svg.append(shapeNode(shape)));layer.append(svg);draftVisual=svg;
    };
    const select = entry => {
      qa('.review-annotation.selected').forEach(node=>node.classList.remove('selected'));
      qa('.review-annotation-resize-handle').forEach(node=>node.remove());
      selected=entry;
      entry?.element?.classList.add('selected');
      selection.hidden=!entry;
      if (entry) {
        color.value=(entry.anchor.note?.color || entry.anchor.shapes?.[0]?.color || '#d04832');
        if (!entry.anchor.note) {
          const box=bounds(entry.anchor), handle=document.createElement('button');
          handle.type='button';handle.className='review-annotation-resize-handle';handle.setAttribute('aria-label','Resize annotation');
          handle.style.left=(clamp(box.x+box.w)*100)+'%';handle.style.top=(clamp(box.y+box.h)*100)+'%';
          handle.addEventListener('pointerdown',event=>startResize(event,entry));entry.element.append(handle);
        }
      }
      syncHistoryButtons();
    };
    const render = entry => {
      entries.set(entry.ID,entry);
      const layer=layers.get(entry.Target); if(!layer || entry.Deleted || !entry.Anchor) return;
      // The server payload uses Anchor. Keep one mutable client-side anchor
      // after initial hydration: edits render and persist that new value
      // instead of snapping back to the original projection.
      if(!entry.anchor) entry.anchor=clone(latestAnchors.get(entry.ID)||entry.Anchor);
      latestAnchors.set(entry.ID,clone(entry.anchor));
      const article=document.createElement('article'); article.className='review-annotation'; article.dataset.reviewAnnotation=entry.ID;
      const svg=document.createElementNS('http://www.w3.org/2000/svg','svg'); svg.setAttribute('viewBox','0 0 1000 562.5'); svg.setAttribute('preserveAspectRatio','none');
      svg.classList.add('review-annotation-svg');
      (entry.anchor.shapes||[]).forEach(shape=>svg.append(shapeNode(shape)));
      article.append(svg);
      if(entry.anchor.note){const note=document.createElement('button');note.type='button';note.className='review-sticky-note';note.textContent=entry.anchor.note.text;note.style.left=(entry.anchor.note.x*100)+'%';note.style.top=(entry.anchor.note.y*100)+'%';note.style.background=entry.anchor.note.color||'#f2bd4b';note.title='Double-click to edit';note.addEventListener('dblclick',event=>{event.preventDefault();event.stopPropagation();openComposer(clone(entry.anchor),entry.Target,entry);});article.append(note);}
      const box=bounds(entry.anchor); const details=document.createElement('details');details.className='review-annotation-bubble';details.style.left=(clamp(box.x+box.w)*100)+'%';details.style.top=(clamp(box.y+box.h)*100)+'%';
      const summary=document.createElement('summary');summary.textContent=String(entry.Messages?.length||0);summary.setAttribute('aria-label','Open annotation discussion');details.append(summary);
      const panel=document.createElement('div');panel.className='review-annotation-discussion';
      (entry.Messages||[]).forEach(message=>{const item=document.createElement('div');item.className='review-annotation-message';const meta=document.createElement('small');meta.textContent=message.Author+' · '+new Date(message.CreatedAt).toLocaleString();const body=document.createElement('p');body.textContent=message.Body;item.append(meta,body);panel.append(item);});
      if(!payload.Frozen){const form=document.createElement('form');form.className='review-annotation-reply';form.innerHTML='<label><span>Reply</span><textarea name="body" required rows="2"></textarea></label><button type="submit">Reply</button>';form.addEventListener('submit',async event=>{event.preventDefault();if(annotationSaving)return;const button=q('button',form);button.disabled=true;const saved=await post({reply_to:entry.ID,body:new FormData(form).get('body')});if(saved){const field=q('textarea',entry.element);if(field)field.value='';}button.disabled=false;});panel.append(form);}
      details.append(panel);article.append(details);layer.append(article);entry.element=article;
      if(!payload.Frozen){
        svg.addEventListener('pointerdown',event=>startMove(event,entry));
        q('.review-sticky-note',article)?.addEventListener('pointerdown',event=>startMove(event,entry));
        article.addEventListener('click',event=>{if(!event.target.closest('details'))select(entry);});
      }
    };
    if(payload.Frozen){(payload.Annotations||[]).forEach(render);return;}
    const icon = name => '<svg class="i" aria-hidden="true" focusable="false"><use href="#i-'+name+'"></use></svg>';
    const toolbar=document.createElement('div');toolbar.id='review-annotation-toolbox';toolbar.className='review-annotation-toolbox';toolbar.setAttribute('role','toolbar');toolbar.setAttribute('aria-label','Annotation tools');toolbar.hidden=true;
    toolbar.innerHTML='<button type="button" data-undo disabled aria-label="Nothing to undo" title="Undo">'+icon('undo')+'</button><button type="button" data-redo disabled aria-label="Nothing to redo" title="Redo">'+icon('redo')+'</button><span class="tool-divider" aria-hidden="true"></span><button type="button" data-tool="pointer" aria-pressed="true" aria-label="Select" title="Select">'+icon('cursor')+'</button><button type="button" data-tool="comment" aria-pressed="false" aria-label="Comment" title="Comment">'+icon('comment')+'</button><button type="button" data-tool="highlight" aria-pressed="false" aria-label="Highlight" title="Highlight">'+icon('marker')+'</button><button type="button" data-tool="rect" aria-pressed="false" aria-label="Rectangle" title="Rectangle">'+icon('square')+'</button><button type="button" data-tool="freehand" aria-pressed="false" aria-label="Freehand" title="Freehand">'+icon('pen')+'</button><button type="button" data-tool="note" aria-pressed="false" aria-label="Sticky note" title="Sticky note">'+icon('note')+'</button><label title="Annotation color"><span class="sr-only">Annotation color</span><input type="color" value="#d04832" aria-label="Annotation color"></label><span data-selection hidden><button type="button" data-delete aria-label="Delete selected annotation" title="Delete">'+icon('trash')+'</button></span>';
    deck.append(toolbar); const selection=q('[data-selection]',toolbar),color=q('input[type=color]',toolbar),undoButton=q('[data-undo]',toolbar),redoButton=q('[data-redo]',toolbar);
    function syncHistoryButtons(){const undoKind=undo.at(-1)?.kind||'',redoKind=redo.at(-1)?.kind||'';undoButton.disabled=!undoKind;redoButton.disabled=!redoKind;undoButton.dataset.undoKind=undoKind;redoButton.dataset.redoKind=redoKind;undoButton.setAttribute('aria-label',undoKind?'Undo '+undoKind:'Nothing to undo');redoButton.setAttribute('aria-label',redoKind?'Redo '+redoKind:'Nothing to redo');}
    const composer=document.createElement('form');composer.className='review-annotation-compose';composer.hidden=true;composer.innerHTML='<label><span>Comment on annotation</span><textarea name="body" required rows="3"></textarea></label><div><button type="submit">Save annotation</button><button type="button" data-cancel>Cancel</button></div>';deck.append(composer);
    let toolboxOpener=null;
    function setTool(next){tool=next;qa('[data-tool]',toolbar).forEach(button=>button.setAttribute('aria-pressed',String(button.dataset.tool===tool)));layers.forEach(layer=>layer.classList.toggle('drawing',tool!=='pointer'));if(tool!=='pointer')select(null);}
    function closeToolbox(restore=false){toolbar.hidden=true;setTool('pointer');qa('[data-review-annotation-toggle]').forEach(button=>button.setAttribute('aria-expanded','false'));if(restore&&toolboxOpener?.isConnected)toolboxOpener.focus();}
    qa('[data-review-annotation-toggle]').forEach(button=>button.addEventListener('click',()=>{
      const closing=!toolbar.hidden&&toolboxOpener===button;
      if(closing){closeToolbox(true);return;}
      toolboxOpener=button;
      qa('[data-review-annotation-toggle]').forEach(toggle=>toggle.setAttribute('aria-expanded',String(toggle===button)));
      button.closest('.fragment-actions').append(toolbar);toolbar.hidden=false;setTool('pointer');q('[data-tool="pointer"]',toolbar)?.focus();
    }));
    qa('[data-tool]',toolbar).forEach(button=>button.addEventListener('click',()=>setTool(button.dataset.tool)));
    // Keep the editor beside the normalized annotation point as the slide fits,
    // scrolls, or the visible viewport changes (including the mobile keyboard).
    function positionComposer(){
      if(composer.hidden || !draft?.anchor)return;
      const layer=layers.get(draft.target),rect=layer?.getBoundingClientRect();
      if(!rect?.width || !rect.height)return;
      const viewport=window.visualViewport,margin=12,gap=12;
      const left=(viewport?.offsetLeft||0)+margin,top=(viewport?.offsetTop||0)+margin;
      const right=left+(viewport?.width||innerWidth)-2*margin;
      const bottom=top+(viewport?.height||innerHeight)-2*margin;
      composer.style.maxWidth=Math.max(0,right-left)+'px';
      composer.style.maxHeight=Math.max(0,bottom-top)+'px';
      const size=composer.getBoundingClientRect();
      const x=rect.left+draft.composerPoint.x*rect.width,y=rect.top+draft.composerPoint.y*rect.height;
      const preferredX=x+gap+size.width<=right ? x+gap : x-gap-size.width;
      const preferredY=y+gap+size.height<=bottom ? y+gap : y-gap-size.height;
      composer.style.left=Math.max(left,Math.min(preferredX,right-size.width))+'px';
      composer.style.top=Math.max(top,Math.min(preferredY,bottom-size.height))+'px';
    }
    let composerFrame=0;
    function scheduleComposerPosition(){
      if(composer.hidden || composerFrame)return;
      composerFrame=requestAnimationFrame(()=>{composerFrame=0;positionComposer();});
    }
    const composerResize=new ResizeObserver(scheduleComposerPosition);
    composerResize.observe(composer);layers.forEach(layer=>composerResize.observe(layer));
    window.addEventListener('resize',scheduleComposerPosition,{signal});
    document.addEventListener('scroll',scheduleComposerPosition,{capture:true,signal});
    window.visualViewport?.addEventListener('resize',scheduleComposerPosition,{signal});
    window.visualViewport?.addEventListener('scroll',scheduleComposerPosition,{signal});
    signal.addEventListener('abort',()=>{composerResize.disconnect();cancelAnimationFrame(composerFrame);},{once:true});
    function openComposer(anchor,target,entry=null,at=null){
      const box=bounds(anchor);
      draft={anchor,target,entry,composerPoint:at||{x:clamp(box.x+box.w),y:clamp(box.y+box.h)}};
      composer.hidden=false;const field=q('textarea',composer);field.value=entry?.anchor.note?.text||'';
      positionComposer();field.focus({preventScroll:true});
    }
    q('[data-cancel]',composer).addEventListener('click',()=>{composer.hidden=true;draft=null;clearDraftVisual();setTool('pointer');});
    composer.addEventListener('submit',async event=>{
      event.preventDefault(); if(!draft || annotationSaving)return;
      const pending=draft,body=String(new FormData(composer).get('body')||'').trim();
      const anchor=clone(pending.anchor); if(anchor.type==='note')anchor.note.text=body;
      const fields=pending.entry
        ? {reply_to:pending.entry.ID,body:'Sticky note edited.',annotation_action:'update',anchor:JSON.stringify(anchor)}
        : {target:pending.target,body,annotation_action:'create',anchor:JSON.stringify(anchor)};
      const saved=await post(fields);
      if(saved && draft===pending){composer.hidden=true;composer.reset();draft=null;clearDraftVisual();setTool('pointer');}
    });
    const drawnAnchor=(start,end,points)=>{
      if(tool==='freehand')return {type:'drawing',coordinate_space:'normalized',shapes:[{type:'path',points,color:color.value,stroke_width:.004}]};
      const x=Math.min(start.x,end.x),y=Math.min(start.y,end.y),width=Math.abs(end.x-start.x),height=Math.abs(end.y-start.y);
      if(width<.01||height<.01)return null;
      const kind=tool==='highlight'?'highlight':'rect';
      return {type:tool==='highlight'?'highlight':'region',coordinate_space:'normalized',shapes:[{type:kind,x,y,width,height,color:color.value,stroke_width:.004}]};
    };
    layers.forEach(layer=>{
      layer.addEventListener('pointerdown',event=>{if(annotationSaving||tool==='pointer'||event.target!==layer)return;event.preventDefault();const start=point(event,layer);if(tool==='note'){openComposer({type:'note',coordinate_space:'normalized',note:{text:'Sticky note',x:start.x,y:start.y,color:'#f2bd4b'}},layer.dataset.annotationTarget,null,start);return;}if(tool==='comment'){const anchor={type:'region',coordinate_space:'normalized',shapes:[{type:'ellipse',x:clamp(start.x-.012),y:clamp(start.y-.021),width:.024,height:.042,color:color.value,stroke_width:.004}]};showDraftVisual(layer,anchor);openComposer(anchor,layer.dataset.annotationTarget,null,start);return;}draft={start,points:[start],layer};layer.setPointerCapture(event.pointerId);});
      layer.addEventListener('pointermove',event=>{if(!draft?.layer||draft.layer!==layer)return;const now=point(event,layer);draft.points.push(now);const anchor=drawnAnchor(draft.start,now,draft.points);if(anchor)showDraftVisual(layer,anchor);});
      layer.addEventListener('pointerup',event=>{if(!draft?.layer||draft.layer!==layer)return;const end=point(event,layer),anchor=drawnAnchor(draft.start,end,draft.points),target=layer.dataset.annotationTarget;draft=null;if(!anchor){clearDraftVisual();return;}openComposer(anchor,target,null,end);});
      layer.addEventListener('pointercancel',()=>{draft=null;clearDraftVisual();setTool('pointer');});
    });
    function restore(entry,anchor){entry.anchor=clone(anchor);entry.element.remove();render(entry);select(entry);}
    function startMove(event,entry){if(annotationSaving)return;if(tool!=='pointer'||event.target.closest('details'))return;event.preventDefault();select(entry);const layer=layers.get(entry.Target),start=point(event,layer),before=clone(latestAnchors.get(entry.ID)||entry.anchor);let changed=false;const move=moveEvent=>{const now=point(moveEvent,layer),dx=now.x-start.x,dy=now.y-start.y;if(Math.abs(dx)<.001&&Math.abs(dy)<.001)return;changed=true;entry.anchor=clone(before);if(entry.anchor.note){entry.anchor.note.x=clamp(entry.anchor.note.x+dx);entry.anchor.note.y=clamp(entry.anchor.note.y+dy);}else{entry.anchor.shapes.forEach(shape=>{if(shape.points)shape.points.forEach(p=>{p.x=clamp(p.x+dx);p.y=clamp(p.y+dy);});else{shape.x=clamp(shape.x+dx);shape.y=clamp(shape.y+dy);}});}entry.element.remove();render(entry);select(entry);};const end=()=>{removeEventListener('pointermove',move);removeEventListener('pointerup',end);if(!changed)return;const after=clone(latestAnchors.get(entry.ID)||entry.anchor);undo.push({kind:'move',entry,before,after});redo.length=0;syncHistoryButtons();void post({reply_to:entry.ID,body:'Annotation moved.',annotation_action:'update',anchor:JSON.stringify(after)},false).then(saved=>{if(!saved){undo.pop();restore(entry,before);}});};addEventListener('pointermove',move);addEventListener('pointerup',end,{once:true});}
    function startResize(event,entry){if(annotationSaving)return;event.preventDefault();event.stopPropagation();const layer=layers.get(entry.Target),before=clone(latestAnchors.get(entry.ID)||entry.anchor),box=bounds(before);const move=moveEvent=>{const now=point(moveEvent,layer),sx=Math.max(.05,(now.x-box.x)/Math.max(box.w,.001)),sy=Math.max(.05,(now.y-box.y)/Math.max(box.h,.001));entry.anchor=clone(before);entry.anchor.shapes.forEach(shape=>{if(shape.points)shape.points.forEach(p=>{p.x=clamp(box.x+(p.x-box.x)*sx);p.y=clamp(box.y+(p.y-box.y)*sy);});else{shape.x=clamp(box.x+(shape.x-box.x)*sx);shape.y=clamp(box.y+(shape.y-box.y)*sy);shape.width=clamp(shape.width*sx);shape.height=clamp(shape.height*sy);}});entry.element.remove();render(entry);select(entry);};const end=()=>{removeEventListener('pointermove',move);const after=clone(latestAnchors.get(entry.ID)||entry.anchor);undo.push({kind:'resize',entry,before,after});redo.length=0;syncHistoryButtons();void post({reply_to:entry.ID,body:'Annotation resized.',annotation_action:'update',anchor:JSON.stringify(after)},false).then(saved=>{if(!saved){undo.pop();restore(entry,before);}});};addEventListener('pointermove',move);addEventListener('pointerup',end,{once:true});}
    color.addEventListener('change',()=>{if(annotationSaving||!selected)return;const entry=selected,before=clone(latestAnchors.get(entry.ID)||entry.anchor);entry.anchor=clone(before);if(entry.anchor.note)entry.anchor.note.color=color.value;else entry.anchor.shapes.forEach(shape=>shape.color=color.value);undo.push({kind:'color',entry,before,after:clone(entry.anchor)});redo.length=0;entry.element.remove();render(entry);select(entry);void post({reply_to:entry.ID,body:'Annotation color changed.',annotation_action:'update',anchor:JSON.stringify(entry.anchor)},false).then(saved=>{if(!saved){undo.pop();restore(entry,before);}});});
    q('[data-delete]',selection).addEventListener('click',()=>{if(selected&&!annotationSaving)void post({reply_to:selected.ID,body:'Annotation deleted.',annotation_action:'delete'});});
    const replay=async(from,to,useBefore)=>{if(annotationSaving)return;const command=from.pop();if(!command)return;to.push(command);const previous=clone(latestAnchors.get(command.entry.ID)||command.entry.anchor),anchor=clone(useBefore?command.before:command.after);restore(command.entry,anchor);syncHistoryButtons();const saved=await post({reply_to:command.entry.ID,body:useBefore?'Annotation change undone.':'Annotation change redone.',annotation_action:'update',anchor:JSON.stringify(anchor)},false);if(!saved){to.pop();from.push(command);restore(command.entry,previous);syncHistoryButtons();}};
    undoButton.addEventListener('click',()=>void replay(undo,redo,true));redoButton.addEventListener('click',()=>void replay(redo,undo,false));
    document.addEventListener('keydown',event=>{if(!deck.isConnected)return;if(event.key==='Escape'&&!composer.hidden){event.preventDefault();composer.hidden=true;draft=null;clearDraftVisual();setTool('pointer');}else if(event.key==='Escape'&&!toolbar.hidden){event.preventDefault();closeToolbox(true);}else if((event.key==='Delete'||event.key==='Backspace')&&selected&&!event.target.matches('input,textarea')){event.preventDefault();q('[data-delete]',selection).click();}},{signal});
    (payload.Annotations||[]).forEach(render);
  }

  // An authored ERD is inlined as drawn. Only the elements its bindings name
  // become controls, each opening the same pinned definition its directory
  // row opens. Nothing here reads the drawing's geometry.
  // A drawing wider than the column opens fitted to its width, readable or
  // not; the toolbar, the + - 0 keys and dragging with a mouse zoom and pan
  // it inside its own scroll region, which touch pans natively. Zoom keeps
  // the point at the centre of the region where it was.
  function prepareERDZoom(figure) {
    const viewport = q('[data-erd-viewport]', figure);
    const svg = viewport && q('svg', viewport);
    const bar = q('[data-erd-zoom]', figure);
    if (!svg || !bar || viewport.dataset.erdZoomReady) return;
    viewport.dataset.erdZoomReady = 'true';
    const natural = svg.viewBox?.baseVal?.width || Number(svg.getAttribute('width')) || svg.getBoundingClientRect().width || 1;
    const level = q('[data-erd-zoom-level]', bar);
    const fitButton = q('[data-erd-zoom-fit]', bar);
    const [zoomOut, zoomIn] = [q('[data-erd-zoom-step="-1"]', bar), q('[data-erd-zoom-step="1"]', bar)];
    const minimum = () => Math.min(fit(), 0.5), maximum = 4;
    const fit = () => Math.max(viewport.clientWidth, 1) / natural;
    let scale = null;
    const current = () => scale ?? fit();
    function show() {
      const shown = current();
      level.textContent = Math.round(shown * 100) + '%';
      fitButton.setAttribute('aria-pressed', String(scale === null));
      zoomOut.disabled = shown <= minimum() + 1e-6;
      zoomIn.disabled = shown >= maximum - 1e-6;
    }
    function zoom(next) {
      const before = current();
      const centreX = (viewport.scrollLeft + viewport.clientWidth / 2) / before;
      const centreY = (viewport.scrollTop + viewport.clientHeight / 2) / before;
      scale = next === null ? null : Math.min(maximum, Math.max(minimum(), next));
      svg.style.width = scale === null ? '' : Math.round(natural * scale) + 'px';
      const after = current();
      viewport.scrollLeft = centreX * after - viewport.clientWidth / 2;
      viewport.scrollTop = centreY * after - viewport.clientHeight / 2;
      show();
    }
    const step = direction => zoom(current() * (direction > 0 ? 1.25 : 0.8));
    zoomOut.addEventListener('click', () => step(-1));
    zoomIn.addEventListener('click', () => step(1));
    fitButton.addEventListener('click', () => zoom(null));
    viewport.addEventListener('keydown', event => {
      if (event.ctrlKey || event.metaKey || event.altKey) return;
      if (event.key === '+' || event.key === '=') step(1);
      else if (event.key === '-' || event.key === '_') step(-1);
      else if (event.key === '0') zoom(null);
      else return;
      event.preventDefault();
    });
    // A mouse drags the drawing; a drag never also opens what it started on.
    let drag = null, suppressClick = false;
    viewport.addEventListener('pointerdown', event => {
      if (event.pointerType !== 'mouse' || event.button !== 0) return;
      drag = {x: event.clientX, y: event.clientY, left: viewport.scrollLeft, top: viewport.scrollTop, moved: false, id: event.pointerId};
    });
    viewport.addEventListener('pointermove', event => {
      if (!drag || event.pointerId !== drag.id) return;
      const dx = event.clientX - drag.x, dy = event.clientY - drag.y;
      if (!drag.moved && Math.hypot(dx, dy) < 4) return;
      if (!drag.moved) { drag.moved = true; viewport.classList.add('erd-dragging'); viewport.setPointerCapture(event.pointerId); }
      viewport.scrollLeft = drag.left - dx;
      viewport.scrollTop = drag.top - dy;
    });
    const endDrag = () => {
      if (drag?.moved) { suppressClick = true; setTimeout(() => { suppressClick = false; }, 0); }
      viewport.classList.remove('erd-dragging');
      drag = null;
    };
    viewport.addEventListener('pointerup', endDrag);
    viewport.addEventListener('pointercancel', endDrag);
    viewport.addEventListener('click', event => {
      if (!suppressClick) return;
      event.preventDefault();
      event.stopPropagation();
    }, true);
    addEventListener('resize', show, {signal: pageScope.signal});
    bar.hidden = false;
    show();
  }
  function bindERDVisuals(root = document) {
    for (const figure of within(root, '[data-erd-visual]')) {
      prepareERDZoom(figure);
      for (const binding of within(figure, '[data-erd-bindings] [data-erd-element]')) {
        const element = [...figure.querySelectorAll('svg [id]')].find(candidate => candidate.id === binding.dataset.erdElement);
        if (!element || element.dataset.erdBound) continue;
        element.dataset.erdBound = 'true';
        element.dataset.documentationTarget = binding.dataset.erdTarget;
        element.dataset.documentationRevision = binding.dataset.erdPin;
        if (binding.dataset.erdRelationship) element.dataset.erdRelationship = binding.dataset.erdRelationship;
        element.setAttribute('tabindex', '0');
        element.setAttribute('role', 'button');
        element.setAttribute('aria-label', 'Open ' + binding.textContent.trim() + (binding.dataset.erdIntent ? ' (' + binding.dataset.erdIntent + ')' : ''));
        element.addEventListener('keydown', event => {
          if (event.key !== 'Enter' && event.key !== ' ') return;
          event.preventDefault();
          element.dispatchEvent(new MouseEvent('click', {bubbles: true, cancelable: true}));
        });
      }
    }
    // A directory row and the drawn element it names light up together.
    for (const row of within(root, '[data-erd-directory-row]')) {
      const view = row.closest('[data-erd-view]');
      const drawn = () => within(view || document, '[data-erd-bound]').filter(element => element.dataset.documentationRevision === row.dataset.erdRowPin && !element.dataset.erdRelationship);
      const light = on => drawn().forEach(element => element.classList.toggle('erd-highlight', on));
      row.addEventListener('mouseenter', () => light(true));
      row.addEventListener('mouseleave', () => light(false));
      row.addEventListener('focusin', () => light(true));
      row.addEventListener('focusout', () => light(false));
    }
  }

` + diagramInteractionsJavaScript + diagramTracingJavaScript + whiteboardNavigationJavaScript + whiteboardJavaScript + deprecationJavaScript + planJavaScript + planLiveJavaScript + `
  applyDiffLayout(rememberedDiffLayout());
  // ----- The page lifecycle -----
  // The shell is loaded once per session: this script, the stylesheet, the
  // sidebar, and the deck viewer. Following a link, htmx swaps the new page's
  // content into #page and its tabs, surfaces, and sidebar state out of band.
  // Everything above that listens to the document was registered once, when
  // this script ran; what belongs to one page is prepared below each time a
  // page arrives, and let go when it leaves.
  let pageScope = new AbortController();
  let pendingSlide = null;
  // renderedPage is the page on screen, without the view it is shown in:
  // ?view= and its companions, and the hash, move within a page.
  const viewParams = ['view', 'mode', 'file', 'ref'];
  function pageKey(href) {
    const url = new URL(staticNavigation?.unprefix(href) || href, location.href);
    if (url.pathname === '/technical/erd' || /^\/technical\/whiteboards\/[^/]+$/.test(url.pathname)) {
      url.searchParams.delete('focus');
      if (url.searchParams.get('view') === 'all') url.searchParams.delete('view');
    }
    if (/^\/plans\/[^/]+\/tasks$/.test(url.pathname)) url.searchParams.delete('live');
    viewParams.forEach(key => url.searchParams.delete(key));
    url.searchParams.sort();
    return url.pathname + url.search;
  }
  let renderedPage = pageKey(location.href);
  const onRenderedPage = () => pageKey(location.href) === renderedPage;
  const pageRoot = () => q('#page > [data-page-root]');
  // sagaState is the state of the Saga (and of the source it resolves
  // against) that the responses kept below were read from. The caches used
  // to die with the page; they now live for the session, so a page from
  // another state drops them.
  let sagaState = pageRoot()?.dataset.sagaState || '';
  function forgetResponses() {
    shellCache.clear();
    fileDiffCache.clear();
    targetCodeResponses.clear();
    anchorPlaces.clear();
  }

  function requestedView() {
    const view = new URL(location.href).searchParams.get('view');
    return view === 'code' || view === 'manifest' || view === 'slides' || view === 'change' ? view : 'saga';
  }

  // preparePage readies one page's content and resolves when what it
  // decided to fetch has arrived.
  function preparePage(root) {
    staticNavigation?.mount(document.body);
    const state = root.dataset.sagaState || '';
    if (!state || state !== sagaState) forgetResponses();
    sagaState = state;
    renderedPage = pageKey(location.href);
    // The shell is kept, so the page says how it is laid out: a review's
    // deck takes the whole pane.
    const shell = q('[data-shell]');
    const reviewDeck = root.hasAttribute('data-review-deck-page');
    shell?.toggleAttribute('data-review-deck-shell', reviewDeck);
    shell?.classList.toggle('review-deck-shell', reviewDeck);
    reviewDeckHash = location.hash;
    prepareLandmarks(root);
    prepareDiffCitations(root);
    const arriving = observeDeferredFragments(root);
    const firstFragment = q('.fragment', root);
    if (firstFragment) setActiveFragment(firstFragment);
    prepareDirectories(root);
    prepareContext(root);
    highlightCode(root);
    bindERDVisuals(root);
    prepareWhiteboards(root);
    preparePlanLive(root);
    applyDiffLayout(diffLayout);
    syncSlidePresentation();
    reviewAsync = makeReviewAsync(pageScope.signal);
    reviewLines = makeReviewLines(pageScope.signal);
    const view = requestedView();
    setView(view, false);
    setManifestMode('code');
    const resolving = view === 'saga' || view === 'slides' ? activateLandmark() : hydrateReviewSurface(view);
    syncDeckSlideForHash();
    void loadCoverageTotals();
    positionLandmarkHotspots();
    void prepareReviewAnnotations();
    globalThis.requestAnimationFrame?.(positionLandmarkHotspots);
    return Promise.all([arriving, resolving]);
  }

  // leavePage lets go of what the page on screen started, before the next
  // one replaces it.
  function leavePage() {
    closeDrawer();
    pageScope.abort();
    pageScope = new AbortController();
    reviewSurfaceRequests.forEach(request => request.controller.abort());
    reviewSurfaceRequests.clear();
    reviewSurfaceRetries.forEach(timer => clearTimeout(timer));
    reviewSurfaceRetries.clear();
    relatedOwnersRequest?.controller.abort();
    activeFragment = null;
    reviewAsync = null;
    reviewLines = null;
    q('[data-shell]')?.classList.remove('tree-hidden');
    delete document.body.dataset.shellReady;
  }

  // A retained deck host stays empty until a slide, essay or deep link asks
  // for it. Ordinary pages settle without downloading the hidden viewer.
  let decksArrival = null;
  function ensureDecks() {
    const host = q('[data-deck-host]');
    if (!host || q('[data-deck-viewer]', host) || !globalThis.htmx) return Promise.resolve();
    if (decksArrival?.host === host) return decksArrival.promise;
    let resolve;
    const promise = new Promise(accept => { resolve = accept; });
    decksArrival?.resolve();
    decksArrival = {host, promise, resolve};
    htmx.process(host);
    htmx.trigger(host, 'saga:open-decks');
    return promise;
  }

  function prepareDecks(viewer) {
    prepareLandmarks(viewer);
    prepareDiffCitations(viewer);
    highlightCode(viewer);
    void observeDeferredFragments(viewer);
    if (pendingSlide) {
      const index = deckViewerSlides().findIndex(slide => slide.dataset.slideTarget === pendingSlide);
      pendingSlide = null;
      if (index >= 0) activateDeckSlide(index, true);
    } else {
      syncDeckSlideForHash();
      const id = decodeURIComponent(location.hash.replace(/^#/, ''));
      if (id && document.getElementById(id)?.closest('[data-deck-viewer]') === viewer) void activateLandmark();
    }
    positionLandmarkHotspots();
    globalThis.requestAnimationFrame?.(positionLandmarkHotspots);
    if (decksArrival?.host === viewer.closest('[data-deck-host]')) decksArrival.resolve();
  }

  // The sidebar is the same on every page; a page says which of its rows are
  // current, which places are open, and which side's section is shown.
  function applyNavState(state) {
    const listed = name => new Set((state.dataset[name] || '').split(' ').filter(Boolean));
    const current = listed('navCurrent'), expanded = listed('navExpanded'), hidden = listed('navHidden');
    const home = q('[data-project-home]');
    if (current.has('nav-overview') && !hidden.has('nav-overview')) home?.setAttribute('aria-current', 'page');
    else home?.removeAttribute('aria-current');
    const projectLabel = q('[data-project-label]');
    if (projectLabel) projectLabel.hidden = hidden.has('nav-overview');
    qa('.doc-tree [data-nav-row]').forEach(row => {
      const id = row.dataset.navRow;
      const active = current.has(id);
      row.classList.toggle('current', active);
      const link = q(':scope > a.doc-link', row);
      if (link && active) link.setAttribute('aria-current', 'page');
      else link?.removeAttribute('aria-current');
      const node = row.parentElement;
      if (node) node.hidden = hidden.has(id);
      const children = row.nextElementSibling;
      if (!children?.matches('.doc-children') || !children.id) return;
      const open = expanded.has(children.id);
      children.hidden = !open;
      qa('[aria-controls]', row).forEach(control => control.setAttribute('aria-expanded', String(open)));
    });
    // The server cannot see the hash. A deck deep link refines its page state,
    // including when an out-of-band sidebar update arrives after the viewer.
    syncDeckNavigation();
  }

  // A reader who follows a link lands at the top of the new page, or at its
  // anchor; one who steps back or forward returns to where they were. The
  // new page's heading takes focus and is announced, as a new document's
  // would be.
  const scrollPositions = new Map();
  let recordingScroll = true, scrollFrame = 0;
  addEventListener('scroll', () => {
    if (!recordingScroll || scrollFrame) return;
    scrollFrame = requestAnimationFrame(() => { scrollFrame = 0; if (recordingScroll) scrollPositions.set(location.href, scrollY); });
  }, {passive: true});

  function announcePage(root) {
    const heading = q('h1', root) || q('.view.active', root) || root;
    if (!heading.hasAttribute('tabindex')) heading.setAttribute('tabindex', '-1');
    heading.focus({preventScroll: true});
    const announcer = q('#page-announcer');
    if (!announcer) return;
    announcer.textContent = '';
    globalThis.requestAnimationFrame?.(() => { announcer.textContent = (q('h1', root)?.textContent || document.title).trim(); });
  }

  let arrival = 'link';
  function arrived(root, how) {
    const settled = preparePage(root);
    openPlanEssay(root);
    if (how !== 'first') {
      if (how === 'history' && scrollPositions.has(location.href)) scrollTo(0, scrollPositions.get(location.href));
      else if (!location.hash) scrollTo(0, 0);
      recordingScroll = true;
      announcePage(root);
    }
    // The page arrives as a shell and fills in what is on screen. Saying when
    // that has finished is the difference between a reviewer who can see the
    // page has settled and automation that would otherwise have to guess.
    void Promise.all([settled, requestedView() === 'slides' ? ensureDecks() : null]).then(() => {
      if (root.isConnected) document.body.dataset.shellReady = 'true';
    });
  }

  // followWithinPage moves to another view or anchor of the page on screen
  // without asking for the page again.
  function followWithinPage(destination, link) {
    history.pushState({htmx: true}, '', destination);
    if (link?.closest('.diff-drawer.open')) closeDrawer();
    const view = requestedView();
    if (view !== 'saga' && view !== 'slides') { setView(view, false); return; }
    if (!location.hash) { setView(view, false); return; }
    setView(view, false);
    syncDeckSlideForHash();
    void activateLandmark();
  }

  // A slide's annotations load when that slide or essay becomes visible,
  // including face changes. Offscreen annotations on ordinary pages still
  // load: a long canvas must not conceal its recorded deprecations.
  const startedDeprecations = new WeakSet();
  function loadVisibleDeckDeprecations() {
    if (!globalThis.htmx) return;
    qa('[data-deck-viewer] [data-deprecation-load]').forEach(loader => {
      if (loader.getClientRects().length && !startedDeprecations.has(loader)) htmx.trigger(loader, 'saga:deprecations');
    });
  }
  for (const event of ['deck-slide-activated', 'deck-face-changed']) {
    document.addEventListener(event, () => requestAnimationFrame(loadVisibleDeckDeprecations));
  }

  // Anchors this script acts on rather than follows.
  const pageActionLinks = '[data-open-reference],[data-open-fragment],[data-documentation-target],[data-open-diffs],[data-open-stories],[data-target-code-href],[data-open-history],[data-surface-next],[data-copy-link],[data-aux-file-next]';

  const boostedPage = detail => detail.target?.id === 'page';

  if (globalThis.htmx) {
    htmx.onLoad(element => {
      if (element === document.body) return;
      if (element.matches('[data-page-root]')) {
        const how = arrival;
        arrival = 'link';
        arrived(element, how);
      } else if (element.matches('[data-deck-viewer]')) prepareDecks(element);
      else if (element.id === 'nav-state') applyNavState(element);
      // A deck host from another state of the Saga loads its viewer; one
      // hx-preserve kept is already loaded.
      else if (element.id === 'view-slides' && requestedView() === 'slides') void ensureDecks();
    });
    // What this script inserts itself, into the drawer, a chapter, an
    // explanation, or a review surface, holds links too; they are boosted
    // like the ones htmx swapped in, so following one keeps the shell. Only
    // links and read-only deprecation loaders: the forms this script builds
    // submit themselves.
    new MutationObserver(records => {
      for (const record of records) for (const node of record.addedNodes) {
        if (node.nodeType !== 1 || node['htmx-internal-data']) continue;
        within(node, 'a[href],[data-deprecation-load]').forEach(link => { if (!link['htmx-internal-data']) htmx.process(link); });
      }
    }).observe(document.body, {childList: true, subtree: true});
    // Every request says which state of the Saga the kept sidebar and deck
    // viewer show, so a page from another state brings them again.
    const keptShell = () => q('#changed-files-panel')?.dataset.sagaShell;
    document.addEventListener('htmx:configRequest', event => {
      if (staticNavigation) return; // prepared htmx owns exact target shell selection
      const shell = keptShell();
      if (shell !== undefined) event.detail.headers['X-Saga-Shell'] = shell;
    });
    document.addEventListener('htmx:confirm', event => {
      const link = event.detail.elt;
      if (!(link instanceof HTMLAnchorElement)) return;
      if (link.matches(pageActionLinks)) { event.preventDefault(); return; }
      const destination = new URL(link.href, location.href);
      // htmx boosts any link to this host name, even on another port or
      // scheme, and then refuses to request it from another origin, having
      // already kept the browser from following it. Such a link is followed
      // the ordinary way instead of doing nothing.
      if (destination.origin !== location.origin) {
        event.preventDefault();
        location.assign(destination.href);
        return;
      }
      if (pageKey(destination.href) !== renderedPage) return;
      event.preventDefault();
      followWithinPage(destination, link);
    });
    // A page that takes a moment to arrive says so. The spinner waits a
    // beat before it shows, so a quick page never flashes one, and goes as
    // soon as the page is swapped in or the request ends.
    let pageLoadingTimer = 0;
    const startPageLoading = () => {
      clearTimeout(pageLoadingTimer);
      pageLoadingTimer = setTimeout(() => {
        const indicator = q('#page-loading');
        if (indicator) indicator.hidden = false;
        q('#page')?.setAttribute('aria-busy', 'true');
      }, 150);
    };
    const stopPageLoading = () => {
      clearTimeout(pageLoadingTimer);
      const indicator = q('#page-loading');
      if (indicator) indicator.hidden = true;
      q('#page')?.removeAttribute('aria-busy');
    };
    document.addEventListener('htmx:afterRequest', event => { if (boostedPage(event.detail)) stopPageLoading(); });
    document.addEventListener('saga:staticRequestError', stopPageLoading);
    // From the moment another page is asked for, this one is no longer the
    // settled page.
    document.addEventListener('htmx:beforeRequest', event => {
      const loader = event.detail.elt;
      if (loader?.matches('[data-deprecation-load]')) {
        if (startedDeprecations.has(loader) || (loader.closest('[data-deck-viewer]') && !loader.getClientRects().length)) {
          event.preventDefault();
          return;
        }
        startedDeprecations.add(loader);
      }
      if (!boostedPage(event.detail)) return;
      startPageLoading();
      delete document.body.dataset.shellReady;
      recordingScroll = true;
      scrollPositions.set(location.href, scrollY);
    });
    document.addEventListener('htmx:beforeSwap', event => {
      if (boostedPage(event.detail) && event.detail.shouldSwap) leavePage();
    });
    // A page that cannot be swapped in is loaded the ordinary way, so the
    // reader sees what the server said about it.
    const loadDirectly = event => {
      if (boostedPage(event.detail)) location.assign(event.detail.pathInfo?.requestPath || location.href);
    };
    document.addEventListener('htmx:responseError', loadDirectly);
    document.addEventListener('htmx:sendError', loadDirectly);
    const deckLoadError = event => {
      const host = event.detail.elt?.matches?.('[data-deck-host]') ? event.detail.elt : null;
      if (!host) return;
      surfaceStatus(host, 'error', 'The slides could not be loaded.', 'Reload the page to try again.');
      if (decksArrival?.host === host) decksArrival.resolve();
    };
    document.addEventListener('htmx:responseError', deckLoadError);
    document.addEventListener('htmx:sendError', deckLoadError);
    // A prepared request can fail before XHR exists. Its adapter owns the
    // visible error and retry; settle the native arrival without replacing it.
    document.addEventListener('saga:staticRequestError', event => {
      const host = event.detail?.target;
      if (!host?.matches?.('[data-deck-host]')) return;
      q(':scope > .surface-placeholder[role="status"]', host)?.remove();
      if (decksArrival?.host === host) decksArrival.resolve();
    });
    // No page is snapshotted, so every step back or forward is a miss. One
    // that stays on the page on screen, moving between its views or anchors,
    // needs nothing from the server: the popstate and hashchange listeners
    // below restore it. Any other asks for the page's parts.
    document.addEventListener('htmx:historyCacheMiss', event => {
      if (event.defaultPrevented) return;
      if (pageKey(event.detail.path) === renderedPage) { event.preventDefault(); return; }
      const shell = keptShell();
      if (shell !== undefined) event.detail.xhr.setRequestHeader('X-Saga-Shell', shell);
      delete document.body.dataset.shellReady;
      recordingScroll = false;
      arrival = 'history';
      startPageLoading();
    });
    document.addEventListener('htmx:historyCacheMissLoad', () => { stopPageLoading(); leavePage(); });
    document.addEventListener('htmx:historyCacheMissLoadError', () => location.reload());
  } else {
    decksArrival?.resolve();
  }

  addEventListener('resize', () => { applyDiffLayout(diffLayout); positionLandmarkHotspots(); });
  document.addEventListener('fullscreenchange', syncSlidePresentation);
  addEventListener('hashchange', () => {
    if (!onRenderedPage()) return;
    syncDeckSlideForHash();
    const view = new URL(location.href).searchParams.get('view');
    if (view === 'code' || view === 'manifest') void hydrateReviewSurface(view);
    else void activateLandmark();
  });
  addEventListener('popstate', event => {
    if (!onRenderedPage()) {
      // htmx restores its own entries. One it did not make, such as a native
      // anchor jump on another page, is restored the same way.
      recordingScroll = false;
      if (!event.state?.htmx && globalThis.htmx) {
        arrival = 'history';
        leavePage();
        void htmx.ajax('GET', location.href, {target: '#page', swap: 'innerHTML', headers: {'HX-History-Restore-Request': 'true'}});
      }
      return;
    }
    setView(requestedView(), false);
  });

` + deckOverviewJavaScript + `
  const firstPage = pageRoot();
  if (firstPage) arrived(firstPage, 'first');
  void loadLayers();
})();` + slideViewedJavaScript
