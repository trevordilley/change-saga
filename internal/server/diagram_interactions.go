package server

// Inline diagrams reuse the slide note renderer without manufacturing slide
// Items or interpreting arbitrary artwork as entity/evidence metadata.
const diagramInteractionsJavaScript = `
  const diagramNoteTemplates = new WeakMap();
  const diagramMemberships = new WeakMap();
  function prepareDiagramInteractions(root, {interactionRoot = root, signal, affordance, templates, membership} = {}) {
    if (!root || signal?.aborted) return;
    const controls = new Set();
    const notes = [];
    const paused = () => interactionRoot.dataset.whiteboardInteracting === 'true';
    for (const node of qa('[tabindex]', root)) {
      const bound = node.hasAttribute('data-documentation-target') && node.hasAttribute('data-documentation-revision')
        && (node.dataset.binding === 'true' || node.hasAttribute('data-source-element') || node.dataset.diagramEntity === 'true' || (node.hasAttribute('data-diagram-kind') && !node.hasAttribute('data-frame-path')));
      // Only the shared grammar promises that a direct desc is an authored
      // note. Opaque source SVG descriptions are not silently reclassified.
      const authored = templates?.get(node.dataset.instancePath);
      const member = membership?.get(node.dataset.instancePath);
      const text = !templates && node.hasAttribute('data-diagram-kind') ? q(':scope > desc', node)?.textContent?.trim() : '';
      if (!bound && !node.hasAttribute('data-whiteboard-element') && !text && !authored && !member) continue;
      controls.add(node);
      if (member) diagramMemberships.set(node,member);
      node.classList.add('diagram-interaction');
      if (authored) { diagramNoteTemplates.set(node,authored); notes.push(node); continue; }
      if (!text) continue;
      const template = document.createElement('template');
      const body = document.createElement('div'); body.className = 'element-note';
      const label = document.createElement('div'); label.className = 'element-note-label';
      label.textContent = node.getAttribute('aria-label') || 'Element note';
      const content = document.createElement('div'); content.className = 'element-note-body diagram-note-text';
      content.textContent = text;
      body.append(label, content); template.content.append(body);
      diagramNoteTemplates.set(node, template); notes.push(node);
    }
    let hovered = null, focused = null;
    const controlFor = target => {
      const node = target?.closest?.('.diagram-interaction');
      return controls.has(node) && !node.closest('[aria-hidden="true"],[hidden],[inert],[data-abstraction-interactive="false"]') ? node : null;
    };
    const paint = node => node?.classList.toggle('diagram-interaction-active', !paused() && (node === hovered || node === focused));
    const reveal = (node, pointer = null) => {
      if (!node || paused()) return;
      if (affordance) { affordance.show(node, pointer); return; }
      if (!diagramNoteTemplates.has(node)) return;
      if (noteOwner && noteOwner !== node && notePopover?.classList.contains('pinned')) return;
      showNote(node);
    };
    const enter = event => {
      if (event.pointerType === 'touch' || paused()) return;
      const node = controlFor(event.target);
      if (node === hovered) return;
      const previous = hovered; hovered = node; paint(previous); paint(node); reveal(node, event);
    };
    const leave = event => {
      if (!hovered || hovered.contains(event.relatedTarget)) return;
      const previous = hovered; hovered = null; paint(previous);
      affordance?.leave(event);
      delete previous.dataset.noteDismissed;
      if (noteOwner === previous && focused !== previous && !notePopover?.contains(event.relatedTarget)) scheduleHideNote();
    };
    const focus = event => {
      const previous = focused; focused = controlFor(event.target); paint(previous); paint(focused); reveal(focused);
    };
    const blur = event => {
      if (!focused || focused.contains(event.relatedTarget)) return;
      const previous = focused; focused = null; paint(previous);
      affordance?.leave(event);
      delete previous.dataset.noteDismissed;
      if (noteOwner === previous && hovered !== previous && !notePopover?.contains(event.relatedTarget)) hideNote();
    };
    const clear = () => {
      affordance?.clear();
      const oldHovered = hovered, oldFocused = focused; hovered = focused = null;
      paint(oldHovered); paint(oldFocused);
      if (controls.has(noteOwner)) hideNote();
    };
    const listeners = [['pointerover', enter], ['pointermove', enter], ['pointerout', leave], ['focusin', focus], ['focusout', blur]];
    for (const [type, handler] of listeners) root.addEventListener(type, handler);
    let lastCamera='', cameraTimer=0;
    const cameraPaint = event => {
      const {view,rect}=event.detail;
      const key=[view.x,view.y,view.width,view.height,rect.width,rect.height].join(',');
      if (key===lastCamera) return;
      const previous=lastCamera;lastCamera=key;
      if (!previous) return;
      clear();clearTimeout(cameraTimer);
      // Reposition keyboard feedback after camera work settles. Hover feedback
      // waits for a fresh pointer inspection at the new position.
      cameraTimer=setTimeout(()=>{
        if (paused()) return;
        focused=controlFor(document.activeElement);paint(focused);
        if (focused) affordance?.resume(focused);
      },100);
    };
    if (membership) interactionRoot.addEventListener('whiteboard:paint',cameraPaint);
    const observer = new MutationObserver(() => {
      if (paused()) clear();
      else {
        // A camera change hides the actions only while it runs, and one change
        // can pause more than once. The focused element gets them back.
        focused = controlFor(document.activeElement); paint(focused);
        if (focused) affordance?.resume(focused);
      }
    });
    observer.observe(interactionRoot, {attributes:true, attributeFilter:['data-whiteboard-interacting']});
    const cleanup = () => {
      clear(); observer.disconnect();
      clearTimeout(cameraTimer);interactionRoot.removeEventListener('whiteboard:paint',cameraPaint);
      for (const [type, handler] of listeners) root.removeEventListener(type, handler);
      for (const node of controls) { node.classList.remove('diagram-interaction', 'diagram-interaction-active'); diagramMemberships.delete(node); }
      for (const node of notes) { diagramNoteTemplates.delete(node); delete node.dataset.noteDismissed; }
      signal?.removeEventListener('abort', cleanup);
    };
    signal?.addEventListener('abort', cleanup, {once:true});
    return cleanup;
  }
  // One action strip per board; only the hovered pin is materialized. The
  // controls and panels are the same server templates and delegated actions
  // used by implementation slides. No camera loop calls this helper.
  const diagramAffordanceOwners = new WeakMap();
  const diagramAffordanceLifetimes = new WeakMap();
  let diagramAffordanceSerial=0;
  function diagramAffordanceActionIsCurrent(node) {
    const bar = node?.closest?.('[data-diagram-affordance]');
    if (!bar) return () => true;
    const lifetime = diagramAffordanceLifetimes.get(bar);
    return () => bar.isConnected && lifetime && diagramAffordanceLifetimes.get(bar) === lifetime;
  }
  function diagramAffordanceOwner(node) {
    return diagramAffordanceOwners.get(node?.closest?.('[data-diagram-affordance]')) || node;
  }
  function diagramAffordanceNext(owner) {
    const board = owner?.closest?.('[data-whiteboard-view]');
    if (!board) return null;
    return qa(tabbableSelector,board).find(node => tabbable(node) && !owner.contains(node)
      && Boolean(owner.compareDocumentPosition(node)&Node.DOCUMENT_POSITION_FOLLOWING)) || q('[data-whiteboard-viewport]',board);
  }
  function prepareDiagramAffordance(root, {signal, position}) {
    const bar = document.createElement('div');
    bar.className = 'diagram-affordance'; bar.dataset.diagramAffordance = '';
    bar.setAttribute('role','group'); bar.hidden = true;
    document.body.append(bar);
    const cache = new Map(), inflight = new Map();
    let owner = null, hideTimer = 0, pending = 0, touch = false, quietFocus = false, dismissed = null;
    const membershipID='diagram-membership-'+(++diagramAffordanceSerial);
    let describedBy=null;
    const viewport = root.closest('[data-whiteboard-viewport]');
    const inside = target => target instanceof Node && (owner?.contains(target) || bar.contains(target) || notePopover?.contains(target));
    function clear(focusTarget = null) {
      clearTimeout(hideTimer); pending++;
      const ownsNote = noteOwner && bar.contains(noteOwner);
      const losesFocus = bar.contains(document.activeElement) || (ownsNote && notePopover?.contains(document.activeElement));
      if (ownsNote) hideNote();
      if (owner&&describedBy!==null) {
        if (describedBy) owner.setAttribute('aria-describedby',describedBy);else owner.removeAttribute('aria-describedby');
      }
      describedBy=null;
      bar.hidden = true; bar.replaceChildren(); owner = null;
      diagramAffordanceOwners.delete(bar); diagramAffordanceLifetimes.delete(bar);
      const destination = focusTarget || (losesFocus ? viewport : null);
      if (destination?.isConnected && !signal.aborted) {
        // Returning to the SVG owner fires focusin synchronously. Dismissal
        // must not recreate the strip through that focus event.
        quietFocus = true;
        try { destination.focus({preventScroll:true}); } finally { quietFocus = false; }
      }
    }
    function leave(event) {
      if (inside(event.relatedTarget)) return;
      clearTimeout(hideTimer);
      hideTimer = setTimeout(() => {
        if (!inside(document.activeElement) && !bar.matches(':hover') && !owner?.matches(':hover') && !notePopover?.matches(':hover')) clear();
      },180);
    }
    function materialize(node) {
      const element = node.dataset.whiteboardElement;
      if (!element && (!node.dataset.documentationTarget || !node.dataset.documentationRevision)) return Promise.resolve('');
      const query = new URLSearchParams({target:node.dataset.documentationTarget,content_digest:node.dataset.documentationRevision});
      if (node.dataset.sourceRelationship) query.set('relationship',node.dataset.sourceRelationship);
      if (element) { query.delete('target'); query.delete('content_digest'); query.set('board',node.dataset.whiteboardBoard); query.set('content_digest',node.dataset.whiteboardContentDigest); query.set('element',element); }
      if (element && node.closest('[data-whiteboard-historical="true"]')) query.set('saved','1');
      const endpoint = element ? '/api/whiteboard-element?' : '/api/diagram-annotation?';
      const key = endpoint+query.toString();
      if (cache.has(key)) return Promise.resolve(cache.get(key));
      if (!inflight.has(key)) inflight.set(key,fetch(key,{credentials:'same-origin',signal}).then(async response => {
        const html = await response.text(); if (!response.ok) throw new Error(html.trim()); cache.set(key,html); return html;
      }).finally(() => inflight.delete(key)));
      return inflight.get(key);
    }
    function addNote(node) {
      const template = diagramNoteTemplates.get(node);
      if (!template) return;
      const button = document.createElement('button'); button.type = 'button';
      button.className = 'element-note-trigger'; button.setAttribute('aria-expanded','false');
      button.setAttribute('aria-label','More information: '+(node.getAttribute('aria-label') || 'Element'));
      button.title = button.getAttribute('aria-label');
      button.innerHTML = '<svg class="i" aria-hidden="true" focusable="false"><use href="#i-info"></use></svg>';
      diagramNoteTemplates.set(button,template); bar.append(button);
    }
    function place(node, pointer) {
      const atPointer = Number.isFinite(pointer?.clientX) && Number.isFinite(pointer?.clientY);
      const box = atPointer ? null : position(node);
      if (!atPointer && !box) return false;
      // Keep hover actions beside the point the reader is inspecting, rather
      // than a distant label or card corner. The strip stays put while entered.
      // Keyboard focus keeps the cached authored geometry; neither reads SVG.
      // Keyboard placement keeps the strip's 160/180px reserve at the authored
      // geometry, so a narrow strip does not slide once its actions load; only
      // a wider strip (such as level membership) reserves its own width.
      const size=bar.getBoundingClientRect(), width=size.width||180, height=size.height||40;
      const limit=innerWidth-(atPointer ? width+8 : Math.max(width+8,180)), anchor=Math.max(width,160);
      const flip = atPointer && pointer.clientX > innerWidth-width-8;
      bar.style.transform = '';
      bar.style.left = Math.max(8,Math.min(limit,atPointer ? pointer.clientX+(flip ? -width-4 : 4) : box.right-anchor))+'px';
      bar.style.top = Math.max(8,Math.min(innerHeight-height-8,atPointer ? pointer.clientY-14 : box.top+3))+'px';
      return true;
    }
    async function show(node, pointer = null) {
      if (quietFocus) return;
      clearTimeout(hideTimer);
      if (noteOwner && bar.contains(noteOwner) && notePopover?.classList.contains('pinned')) return;
      if (owner === node && !bar.hidden) {
        if (pointer && !bar.contains(document.activeElement)) place(node, pointer);
        return;
      }
      if (!place(node, pointer)) return;
      dismissed = null;
      clear(); owner = node; const request = ++pending;
      diagramAffordanceOwners.set(bar,node); diagramAffordanceLifetimes.set(bar,{});
      bar.setAttribute('aria-label','Actions for '+(node.getAttribute('aria-label') || 'element'));
      const membership=diagramMemberships.get(node);
      if (membership) {
        const body=document.createElement('div');body.className='diagram-level-membership';body.dataset.abstractionMembershipInfo='';
        body.id=membershipID;describedBy=node.getAttribute('aria-describedby')||'';
        node.setAttribute('aria-describedby',[describedBy,membershipID].filter(Boolean).join(' '));
        for (const [i,line] of membership.entries()) { const part=document.createElement(i===0?'strong':'p');part.textContent=line;body.append(part); }
        bar.append(body);
      }
      addNote(node);
      bar.hidden = false;
      place(node,pointer);
      if (node.dataset.documentationTarget || node.dataset.whiteboardElement) { bar.setAttribute('aria-busy','true'); }
      try {
        const html = await materialize(node);
        if (request !== pending || signal.aborted) return;
        const content = document.createElement('template'); content.innerHTML = html;
        bar.prepend(content.content.cloneNode(true));
        // The shared story control carries its inert, ID-addressable panel
        // template; it lives only as long as this active strip.
        bar.removeAttribute('aria-busy');
        place(node,pointer);
      } catch (error) {
        if (request !== pending || signal.aborted) return;
        bar.removeAttribute('aria-busy');
        const retry = document.createElement('button'); retry.type='button'; retry.className='icon-button';
        retry.textContent='Retry'; retry.title=error.message || 'Element actions could not be loaded';
        retry.addEventListener('click',()=>{clear(); void show(node);}); bar.prepend(retry);
      }
    }
    bar.addEventListener('pointerenter',()=>clearTimeout(hideTimer));
    bar.addEventListener('pointerleave',leave);
    bar.addEventListener('focusout',leave);
    const keydown = event => {
      if (event.defaultPrevented || !owner || bar.hidden) return;
      if (event.key === 'Escape' && !noteOwner) { dismissed = owner; clear(owner); event.preventDefault(); return; }
      if (event.key !== 'Tab') return;
      const buttons = qa('button,a[href]',bar);
      if (event.target === owner && !event.shiftKey && buttons.length) { event.preventDefault(); buttons[0].focus(); }
      else if (event.target === buttons[0] && event.shiftKey) { event.preventDefault(); owner.focus({preventScroll:true}); }
      else if (event.target === buttons[buttons.length-1] && !event.shiftKey) {
        event.preventDefault(); const next = diagramAffordanceNext(owner);
        clear(); next?.focus({preventScroll:true});
      }
    };
    root.addEventListener('keydown',keydown); bar.addEventListener('keydown',keydown);
    // Unbound notes expose the info action on touch and click. Bound elements
    // retain their direct inspection action as well as the hover strip.
    const click = event => {
      const node = event.target.closest?.('.diagram-interaction');
      const tapped = touch; touch = false;
      if (!node || !root.contains(node) || node.closest('[aria-hidden="true"],[hidden],[inert],[data-abstraction-interactive="false"]') || (!tapped && node.hasAttribute('data-documentation-target') && !node.hasAttribute('data-whiteboard-element'))) return;
      event.preventDefault(); event.stopPropagation(); void show(node);
    };
    const pointerdown = event => {touch = event.pointerType === 'touch';};
    root.addEventListener('pointerdown',pointerdown);
    root.addEventListener('click',click,true);
    signal.addEventListener('abort',()=>{clear(); bar.remove(); cache.clear(); root.removeEventListener('keydown',keydown); root.removeEventListener('click',click,true); root.removeEventListener('pointerdown',pointerdown);},{once:true});
    // Brings back the actions a camera change hid, unless the reader dismissed them.
    const resume = node => { if (node !== dismissed) void show(node); };
    return {show,leave,clear,resume};
  }
`
