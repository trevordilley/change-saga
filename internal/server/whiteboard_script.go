package server

// This runs inside the application shell and shares its page lifecycle and
// pinned-definition drawer. It never persists a pan, focus, or selection.
const whiteboardJavaScript = `
  // A standard multi-select combobox: focus searches, arrows navigate, Enter selects.
  function prepareWhiteboardScopePicker(board, onChange) {
    const picker=q('[data-whiteboard-scope-picker]',board);
    if(!picker) return null;
    const input=q('[data-whiteboard-scope-search]',picker), list=q('[data-whiteboard-scope-options]',picker);
    const empty=q('[data-whiteboard-scope-empty]',picker);
    const summary=q('[data-whiteboard-scope-summary]',picker), options=qa('[data-whiteboard-scope-option]',picker);
    const chips=qa('[data-whiteboard-selected-feature]',picker), removals=qa('[data-whiteboard-feature-remove]',picker);
    const signal=pageScope.signal, selected=new Set();
    let visible=[], active=-1;
    function highlight(index) {
      active=index;
      for(const option of options) option.dataset.active=String(option===visible[active]);
      if(visible[active]) {input.setAttribute('aria-activedescendant',visible[active].id);visible[active].scrollIntoView({block:'nearest'});}
      else input.removeAttribute('aria-activedescendant');
    }
    function search() {
      const term=input.value.trim().toLocaleLowerCase();
      visible=options.filter(option=>option.textContent.trim().toLocaleLowerCase().includes(term));
      for(const option of options) option.hidden=!visible.includes(option);
      empty.hidden=visible.length>0;
      highlight(visible.length?0:-1);
    }
    function open() {list.hidden=false;input.setAttribute('aria-expanded','true');search();}
    function close() {list.hidden=true;empty.hidden=true;input.setAttribute('aria-expanded','false');highlight(-1);}
    function notify() {
      for(const option of options) option.setAttribute('aria-selected',String(selected.has(option.dataset.whiteboardScopeOption)));
      const chosen=options.filter(option=>selected.has(option.dataset.whiteboardScopeOption));
      for(const chip of chips) chip.hidden=!selected.has(chip.dataset.whiteboardSelectedFeature);
      summary.hidden=!chosen.length;
      onChange(chosen);
    }
    function toggle(option) {
      const key=option.dataset.whiteboardScopeOption;
      selected.has(key)?selected.delete(key):selected.add(key);
      notify();input.focus();
    }
    input.addEventListener('focus',open,{signal});
    input.addEventListener('click',()=>{if(list.hidden) open();},{signal});
    input.addEventListener('input',open,{signal});
    input.addEventListener('keydown',event=>{
      if(event.key==='Tab') {close();return;}
      if(event.key==='Escape') {if(!list.hidden){event.preventDefault();event.stopPropagation();close();}return;}
      if(!['ArrowDown','ArrowUp','Enter','Home','End'].includes(event.key)) return;
      if((event.key==='Home'||event.key==='End')&&list.hidden) return;
      if(event.key==='Enter'&&list.hidden) return;
      event.preventDefault();event.stopPropagation();
      if(list.hidden) {open();return;}
      if(event.key==='Enter') {if(visible[active]) toggle(visible[active]);return;}
      if(visible.length) highlight(event.key==='Home'?0:event.key==='End'?visible.length-1:(active+(event.key==='ArrowUp'?-1:1)+visible.length)%visible.length);
    },{signal});
    for(const option of options) {
      option.addEventListener('pointerdown',event=>event.preventDefault(),{signal});
      option.addEventListener('click',()=>toggle(option),{signal});
    }
    for(const button of removals) button.addEventListener('click',()=>{
      const wasClosed=list.hidden;
      selected.delete(button.dataset.whiteboardFeatureRemove);notify();input.focus({preventScroll:true});
      if(wasClosed) close();
    },{signal});
    picker.addEventListener('focusout',event=>{if(!picker.contains(event.relatedTarget)) close();},{signal});
    document.addEventListener('pointerdown',event=>{if(!picker.contains(event.target)) close();},{signal});
    close();
    return {close,reset(){selected.clear();input.value='';close();notify();}};
  }
  // Filters change paint only; camera, layout and abstraction remain independent.
  function prepareWhiteboardFilters(board, svg) {
    const count = q('[data-whiteboard-filter-count]',board);
    // Plan task boards share this canvas but do not expose diagram filters.
    if (!count) return {paint() {}};
    const panels = qa('[data-whiteboard-prototype]',board);
    const nodes = qa('[data-intent]',svg), byPath = new Map(nodes.map(node=>[node.dataset.instancePath,node]));
    const intents = qa('[data-whiteboard-intent]',board);
    const metadata=nodes.map(node=>({node,path:node.dataset.instancePath,intent:node.dataset.intent,stories:(node.dataset.stories||'').split(' '),from:node.dataset.from,to:node.dataset.to}));
    let selectedStories=new Set(), selectedIntents=[], scoped=false, dirty=true;
    let matches=new Map();
    function changed() {
      selectedIntents=intents.filter(input=>input.checked).map(input=>input.value);dirty=true;
      board.dispatchEvent(new CustomEvent('whiteboard:filter'));
    }
    const picker=prepareWhiteboardScopePicker(board,options=>{
      selectedStories=new Set(options.flatMap(option=>(option.dataset.scopeStories||'').split(' ').filter(Boolean)));
      scoped=options.length>0;changed();
    });
    const panel=q('.whiteboard-filters',board);
    if(panel) {
      const trigger=q(':scope > summary',panel), dismiss=q('[data-whiteboard-filter-close]',panel);
      const closePanel=(restoreFocus=true)=>{panel.open=false;picker?.close();if(restoreFocus) trigger.focus({preventScroll:true});};
      dismiss.addEventListener('click',()=>closePanel(),{signal:pageScope.signal});
      panel.addEventListener('keydown',event=>{if(panel.open&&event.key==='Escape'){event.preventDefault();event.stopPropagation();closePanel();}},{signal:pageScope.signal});
      panel.addEventListener('toggle',()=>{if(!panel.open) picker?.close();},{signal:pageScope.signal});
      document.addEventListener('pointerdown',event=>{if(panel.open&&!panel.contains(event.target)) closePanel(false);},{capture:true,signal:pageScope.signal});
    }
    function paint(states) {
      if(dirty) {
        const active=scoped||selectedIntents.length>0;
        matches=new Map(metadata.map(m=>[m.path,!active||((!selectedIntents.length||selectedIntents.includes(m.intent))&&(!scoped||m.stories.some(story=>selectedStories.has(story))))]));
        if(active) for(const m of metadata) if(m.from&&m.to)
          matches.set(m.path,Boolean(matches.get(m.path)&&matches.get(m.from)&&matches.get(m.to)));
        for(const m of metadata) m.node.dataset.filterMatch=String(matches.get(m.path));
        for(const panel of panels) panel.dataset.filterMatch=byPath.get(panel.dataset.whiteboardPrototype)?.dataset.filterMatch||'true';
        dirty=false;
      }
      let total=0, matched=0;
      for(const m of metadata) {
        const node=m.node,match=matches.get(m.path),state=states?.get(m.path);
        // Count one semantic appearance at the current abstraction, even off camera.
        if(state ? state.interactive : !node.closest('[aria-hidden="true"]')) { total++; if(match) matched++; }
      }
      const message=matched+' of '+total+' elements match'; if(count.textContent!==message) count.textContent=message;
    }
    for(const input of intents) input.addEventListener('change',changed,{signal:pageScope.signal});
    q('[data-whiteboard-filter-clear]',board).addEventListener('click',()=>{
      for(const input of intents) input.checked=false;
      if(picker) picker.reset(); else changed();
    },{signal:pageScope.signal});
    return {paint};
  }
  // Each visible node owns its exact sandbox and in-flight request. Camera
  // paints update geometry; only a visibility transition tears a session down.
  function prepareWhiteboardPrototypes(board, viewport, geometry, focus) {
    const signal = pageScope.signal;
    const states = qa('[data-whiteboard-prototype]', board).map(panel => ({
      panel, box:geometry.get(panel.dataset.whiteboardPrototype)?.bounds,
      preview:[...q('[data-prototype-body]',panel).childNodes],
      visible:false, interactive:true, version:0, request:null, frame:null, failed:false
    }));
    const navigation = q('[data-prototype-navigation]',board);
    let navigating = false;
    function setNavigation(value) {
      navigating = value;
      board.dataset.prototypeNavigation = String(value);
      navigation?.setAttribute('aria-pressed',String(value));
      for (const state of states) if (state.frame) {
        state.frame.inert = value || !state.interactive;
        state.frame.tabIndex = value || !state.interactive ? -1 : 0;
      }
    }
    function unmount(state) {
      state.version++;
      state.request?.abort(); state.request = null;
      if (state.panel.contains(document.activeElement)) viewport.focus({preventScroll:true});
      state.frame?.remove(); state.frame = null;
      q('[data-prototype-body]',state.panel).replaceChildren(...state.preview);
      state.panel.dataset.prototypeActive = 'false';
      delete state.panel.dataset.prototypeLoaded;
      state.failed = false;
    }
    function failed(state, message) {
      state.failed = true;
      let notice = q('[data-prototype-load-error]',state.panel);
      if (!notice) {
        notice = document.createElement('p'); notice.className = 'whiteboard-prototype-notice';
        notice.dataset.prototypeLoadError = ''; notice.setAttribute('role','status');
        q('[data-prototype-body]',state.panel).before(notice);
      }
      notice.textContent = message;
    }
    async function mount(state) {
      if (state.frame || state.request || state.failed || !state.panel.dataset.prototypeFrameUrl) return;
      const controller = new AbortController(), version = ++state.version;
      state.request = controller;
      try {
        const response = await fetch(state.panel.dataset.prototypeFrameUrl,{method:'HEAD',signal:controller.signal});
        if (signal.aborted || version !== state.version || !state.visible || !state.panel.isConnected) return;
        if (!response.ok) {
          failed(state,'The exact saved prototype source is unavailable. Nothing was substituted. Reload the board to inspect its current status.');
          return;
        }
        const frame = document.createElement('iframe');
        frame.setAttribute('sandbox','allow-scripts'); frame.title = state.panel.getAttribute('aria-label');
        frame.inert = navigating || !state.interactive; frame.tabIndex = navigating || !state.interactive ? -1 : 0;
        frame.src = state.panel.dataset.prototypeFrameUrl;
        frame.addEventListener('load',()=>{if(state.frame === frame) state.panel.dataset.prototypeLoaded = 'true';},{once:true});
        q('[data-prototype-load-error]',state.panel)?.remove();
        state.frame = frame;
        q('[data-prototype-body]',state.panel).replaceChildren(frame);
        state.panel.dataset.prototypeActive = 'true';
        // Automatic loading never steals the reader's focus.
      } catch (error) {
        if (!controller.signal.aborted && !signal.aborted && version === state.version)
          failed(state,'The saved prototype could not be loaded. Reload the board to try again.');
      } finally { if (state.request === controller) state.request = null; }
    }
    for (const state of states) {
      q('[data-prototype-focus]',state.panel).addEventListener('click',()=>{focus(state.panel.dataset.whiteboardPrototype);viewport.focus({preventScroll:true});},{signal});
      q('[data-prototype-navigate]',state.panel)?.addEventListener('click',()=>{setNavigation(true);viewport.focus({preventScroll:true});},{signal});
    }
    navigation?.addEventListener('click',()=>setNavigation(!navigating),{signal});
    if (states.length) board.addEventListener('keydown',event=>{
      if (event.key === 'Escape' && (event.target === viewport || event.target === navigation || event.target.closest('[data-whiteboard-prototype]'))) {
        event.preventDefault();event.stopPropagation();setNavigation(true);viewport.focus({preventScroll:true});
      }
    },{capture:true,signal});
    setNavigation(false);
    return {
      paint(view, rect, scale, projection) {
        for (const state of states) {
          const {panel,box} = state;
          const semantic=projection?.get(panel.dataset.whiteboardPrototype);
          state.interactive=semantic?.interactive ?? true;
          panel.style.opacity=String(semantic?.opacity ?? 1);
          panel.inert=!state.interactive;
          panel.setAttribute('aria-hidden',String(!state.interactive));
          if (!state.interactive && panel.contains(document.activeElement)) viewport.focus({preventScroll:true});
          if (state.frame) {state.frame.inert=navigating||!state.interactive;state.frame.tabIndex=state.frame.inert?-1:0;}
          const show = (!semantic||semantic.opacity>0) && box && box.x+box.width > view.x && box.x < view.x+view.width && box.y+box.height > view.y && box.y < view.y+view.height;
          if (!show) {
            if (state.visible) unmount(state);
            state.visible = false; panel.hidden = true;
            continue;
          }
          state.visible = true; panel.hidden = false;
          // The page lays out at its authored viewport width (or the box's board
          // width) and the panel scales to the box, so a large board never asks
          // a page to lay out thousands of pixels wide.
          const layout = Number(panel.dataset.prototypeViewportWidth) || box.width, fit = box.width/layout;
          panel.style.width = layout+'px'; panel.style.height = box.height/fit+'px';
          const x = (rect.width-view.width*scale)/2+(box.x-view.x)*scale;
          const y = (rect.height-view.height*scale)/2+(box.y-view.y)*scale;
          panel.style.transform = 'translate('+x+'px,'+y+'px) scale('+scale*fit+')';
          mount(state);
        }
      },
      dispose() { for (const state of states) {state.visible=false;unmount(state);} }
    };
  }

  function prepareWhiteboards(root) {
    for (const board of within(root, '[data-whiteboard-view]')) {
      const viewport = q('[data-whiteboard-viewport]', board), svg = viewport && q('svg', viewport);
      if (!svg || board.dataset.whiteboardReady) continue;
      board.dataset.whiteboardReady = 'true';
      [svg, ...qa('svg', svg)].forEach(drawing => drawing.setAttribute('role', 'group'));
      qa('image', svg).forEach(drawing => drawing.setAttribute('role', 'img'));
      const original = svg.viewBox.baseVal;
      const bounds = {x: original.x, y: original.y, width: original.width, height: original.height};
      const metadataNode=q('[data-whiteboard-metadata]', board);
      const openingJSON = metadataNode.dataset.whiteboardOpening;
      const opening = openingJSON ? JSON.parse(openingJSON) : bounds;
      const abstractionData=metadataNode.dataset.whiteboardAbstraction ? JSON.parse(metadataNode.dataset.whiteboardAbstraction) : null;
      const cameraDocument=abstractionData || {width:bounds.width,height:bounds.height,...(openingJSON?{viewport:opening}:{})};
      const scene=prepareAbstractionScene(board,svg,abstractionData);
      prepareAbstractionGauge(board,abstractionData,pageScope.signal);
      const A=ChangeSagaAbstraction;
      let view = {...bounds}, focused = '', fitted = false, pendingHome = true, atStart = true, fitWidth = 0, motion = 0, render = 0, interactionTimer = 0;
      let viewportRect = viewport.getBoundingClientRect();
      let viewportAvailable=viewportRect.width>0&&viewportRect.height>0;
      const frameRows = qa('[data-whiteboard-frame]', board);
      const geometry = new Map(JSON.parse(q('[data-whiteboard-metadata]', board).dataset.whiteboardMetadata).map(item => [item.path,item]));
      const filters = prepareWhiteboardFilters(board, svg);
      board.addEventListener("whiteboard:filter",paint,{signal:pageScope.signal});
      const prototypeView = prepareWhiteboardPrototypes(board, viewport, geometry, focus);
      const frames = qa('[data-frame-path]', svg);
      const sections = new Set(qa('[data-whiteboard-section]', board).map(row => row.dataset.whiteboardSection));
      // Start compact while measuring the scene; the first paint reveals
      // detail at the current camera or focus, unless the reader overrides it.
      let detailMode = 'auto';
      const detailPresentations = [];
      const fixedDetail = node => Boolean(node.closest('[data-abstraction-fixed-detail="true"]'));
      function registerDetail(node, summary = false) {
        if (fixedDetail(node)) return;
        const entity = node.closest('[data-instance-path]');
        const path = entity?.dataset.instancePath || '';
        detailPresentations.push({node, summary, path,
          owner:node.closest('[data-frame-path]')?.dataset.framePath,
          summarized:Boolean(entity && q('[data-diagram-summary="entity"]',entity)),
          scale:Math.abs(geometry.get(path)?.transform.scale_x || 1),
          field:node.hasAttribute('data-field'), shown:undefined});
      }
      for (const field of qa('[data-field]', svg)) {
        if (fixedDetail(field)) continue;
        field.style.display = 'none'; field.setAttribute('aria-hidden','true');
      }
      for (const node of qa('[data-diagram-detail="entity"]', svg)) {
        if (fixedDetail(node)) continue;
        node.style.display = 'none'; node.setAttribute('aria-hidden','true');
      }
      for (const node of qa('[data-diagram-summary="entity"]', svg)) {
        if (fixedDetail(node)) continue;
        node.style.display = ''; node.setAttribute('aria-hidden','false');
      }
      const select = q('[data-whiteboard-focus]', board);
      const level = q('[data-whiteboard-level]', board);
      const evidence = q('[data-whiteboard-toolbar] [data-whiteboard-evidence]', board);
      const rows = new Map(frameRows.map(row => [row.dataset.whiteboardFrame,row]));
      const rowFor = path => rows.get(path);
      const measured = new Map(qa('[data-binding], [data-diagram-entity]', svg).map(node => [node,node.getBBox()]));
      const entityEntries = qa('[data-diagram-entity="true"]', svg).filter(node => !q('[data-diagram-entity]', node)).map(entity => ({entity, box:measured.get(entity), owner:entity.closest('[data-frame-path]')?.dataset.framePath}));
      // Authored SVG has entity bindings, not field metadata. Summarize each
      // real bound group in its measured native bounds; detail restores the
      // exact authored children. Endpoints and source identity never move.
      function prepareEntitySummaries(path) {
      for (const entry of entityEntries) {
        if (entry.owner !== path || entry.ready || fixedDetail(entry.entity)) continue;
        entry.ready = true;
        const {entity,box} = entry;
        if (!(box.width > 0 && box.height > 0)) continue;
        const make = tag => document.createElementNS('http://www.w3.org/2000/svg', tag);
        const original = make('g'); original.dataset.diagramDetail = 'entity';
        for (const child of [...entity.children]) if (!['title','desc','defs'].includes(child.localName)) original.append(child);
        entity.append(original);
        const summary = make('g'); summary.dataset.diagramSummary = 'entity';
        const rect = make('rect');
        for (const key of ['x','y','width','height']) rect.setAttribute(key, box[key]);
        rect.setAttribute('rx', Math.min(12,box.height/5));
        summary.append(rect);
        const label = entity.dataset.diagramLabel || entity.getAttribute('aria-label') || 'Entity';
        const font = Math.min(42, Math.max(12, box.width / 12), box.height / 3);
        const capacity = Math.max(6,Math.floor((box.width-16)/(font*.58)));
        const words = label.split(/(?<=_)|\s+/), lines = [];
        let line = '';
        for (const word of words) {
          if (line && (line+word).length > capacity) { lines.push(line.trim()); line = ''; }
          line += word + (word.endsWith('_') ? '' : ' ');
        }
        if (line.trim()) lines.push(line.trim());
        const text = make('text'); text.setAttribute('text-anchor','middle'); text.setAttribute('font-size',font);
        lines.forEach((line,index) => {
          const span = make('tspan'); span.textContent = line;
          span.setAttribute('x',box.x+box.width/2);
          span.setAttribute('y',box.y+box.height/2+(index-(lines.length-1)/2)*font*1.2+font*.35);
          text.append(span);
        });
        summary.append(text); entity.append(summary);
        const expanded = board.dataset.whiteboardFields === 'true';
        original.style.display = expanded ? '' : 'none'; original.setAttribute('aria-hidden',String(!expanded));
        summary.style.display = expanded ? 'none' : ''; summary.setAttribute('aria-hidden',String(expanded));
        registerDetail(original);
        registerDetail(summary,true);
      }
      }
      for (const node of qa('[data-field], [data-diagram-detail="entity"], [data-diagram-detail="field"]',svg)) registerDetail(node);
      for (const node of qa('[data-diagram-summary="entity"]',svg)) registerDetail(node,true);
      prepareEntitySummaries(undefined);
      const details = new Map(qa('[data-frame-detail]', svg).map(node => [node.dataset.frameDetail,node]));
      const summaries = new Map(qa('[data-frame-overview]', svg).map(node => [node.dataset.frameOverview,node]));
      // All geometry reads are initialization/resize work, never camera work.
      for (const frame of frames) {
        const border = q(':scope > rect', frame);
        border?.style.removeProperty('fill'); border?.style.removeProperty('stroke');
        const caption = summaries.get(frame.dataset.framePath);
        if (caption) caption.style.display = '';
      }
      const captionBoxes = [...summaries.values()].map(node => ({node, box:node.getBBox()}));
      for (const {node,box} of captionBoxes) node.setAttribute('transform','translate(0 ' + (-box.y-box.height-12) + ')');
      const worldBox = (box,t) => box && t ? {x:t.x+box.x*t.scale_x,y:t.y+box.y*t.scale_y,width:box.width*t.scale_x,height:box.height*t.scale_y} : null;
      const union = (a,b) => !a ? b : !b ? a : {x:Math.min(a.x,b.x),y:Math.min(a.y,b.y),width:Math.max(a.x+a.width,b.x+b.width)-Math.min(a.x,b.x),height:Math.max(a.y+a.height,b.y+b.height)-Math.min(a.y,b.y)};
      const frameStates = frames.map(frame => {
        const path = frame.dataset.framePath, meta = geometry.get(path), detail = details.get(path), summary = summaries.get(path);
        const matrix = detail?.transform.baseVal.consolidate()?.matrix;
        const content = detail && q(':scope > svg, :scope > image', detail);
        const w = Number(content?.getAttribute('width')), h = Number(content?.getAttribute('height'));
        const contentBox = matrix && meta && w > 0 && h > 0 ? worldBox({x:matrix.e,y:matrix.f,width:w*matrix.a,height:h*matrix.d},meta.transform) : meta?.bounds;
        let extent = union(meta?.bounds,worldBox(frame.getBBox(),meta?.transform));
        // Include outlying structured annotations and nested frames even when
        // their authored detail visibility is initially off.
        for (const [child,item] of geometry) if (child.startsWith(path+'/')) extent = union(extent,item.bounds);
        return {frame,path,detail,summary,extent,contentBox,fixed:fixedDetail(frame),scale:Math.abs((meta?.transform.scale_x || 1)*(matrix?.a || 1)),threshold:Number(frame.dataset.detailScale || .6)};
      });
      const byFrame = new Map(frameStates.map(state => [state.path,state]));
      // Cache native entity/section extents with the existing decoration visibility
      // states. Camera updates only compare boxes and update changed visibility.
      const decorations = qa('[data-diagram-kind="prototype"], [data-diagram-kind="node"], [data-diagram-kind="group"], [data-visibility], [data-diagram-kind="annotation"], [data-diagram-kind="sticky"], [data-diagram-kind="text"], [data-diagram-kind="code"], [data-diagram-kind="graphic"]',svg).filter(node => !fixedDetail(node)).map(node => {
        const meta = geometry.get(node.dataset.instancePath);
        let extent = union(meta?.bounds,worldBox(node.getBBox(),meta?.transform));
        if (node.dataset.diagramKind === 'group') for (const [path,item] of geometry) if (path.startsWith(node.dataset.instancePath+'/')) extent = union(extent,item.bounds);
        return {node,owner:byFrame.get(node.parentElement?.closest('[data-frame-path]')?.dataset.framePath),visibility:node.dataset.visibility,bounds:extent};
      });
      const connections = qa('[data-instance-path][data-from][data-to]', svg).filter(node => !fixedDetail(node)).map(node => ({node,detail:q('[data-connection-detail]',node),overview:q('[data-connection-overview]',node),meta:geometry.get(node.dataset.instancePath),line:q('[data-connection-detail] > path',node)}));
      const revealNodes = qa('[data-reveal-step]',svg);
      const revealPaths = revealNodes.map(node => node.closest('[data-instance-path]')?.dataset.instancePath);
      const mode = q('[data-whiteboard-mode]',board), replay = q('[data-whiteboard-replay]',board), fitButton = q('[data-whiteboard-fit]',board);
      const detailButton = q('[data-whiteboard-fields]',board), autoDetails = q('[data-whiteboard-auto-details]',board);
      let controls = [], controlsDirty = true;
      const attribute = (node,name,value) => { if (node && node.getAttribute(name) !== String(value)) node.setAttribute(name,String(value)); };
      const text = (node,value) => { if (node.textContent !== value) node.textContent = value; };
      function visible(node, show, expandedDisplay = '') {
        const display = show ? expandedDisplay : 'none';
        if (node.style.display !== display) {
          if (!show && node.contains(document.activeElement)) viewport.focus({preventScroll:true});
          node.style.display = display;
          controlsDirty = true;
        }
        attribute(node,'aria-hidden',!show);
      }
      function interact(active) {
        if (board.dataset.whiteboardInteracting === String(active)) return;
        attribute(board,'data-whiteboard-interacting',active);
        if (active) for (const node of revealNodes) node.getAnimations().forEach(animation => animation.cancel());
      }
      function paint() {
        // Keyboard pan, zoom buttons, Fit and resize move note owners too.
        // Clear their screen-space popovers before every camera mutation.
        interact(true);
        if (!render) render = requestAnimationFrame(() => {
          render = 0; renderScene();
          if (!motion && !drag?.moved && !interactionTimer) interact(false);
        });
      }
      function renderScene() {
        if (!viewportAvailable) { prototypeView.dispose(); return; }
        attribute(svg,'viewBox',[view.x,view.y,view.width,view.height].join(' '));
        if (scene?.paint(view)) controlsDirty=true;
        const scale = Math.min(viewportRect.width/view.width,viewportRect.height/view.height);
        text(level,Math.round(scale*100)+'%');
        // A screen-space overscan restores content before it enters the view.
        const pad = 180/Math.max(scale,.001);
        const intersects = box => !box || box.x+box.width >= view.x-pad && box.x <= view.x+view.width+pad && box.y+box.height >= view.y-pad && box.y <= view.y+view.height+pad;
        const collapsed = [];
        for (const state of frameStates) {
          const {frame,path,detail,summary} = state;
          if (state.fixed) { state.detailed = true; state.culled = false; continue; }
          if (!detail) continue;
          const detailed = Boolean(focused && (focused === path || focused.startsWith(path+'/'))) || scale*state.scale >= state.threshold;
          const culled = !intersects(state.extent);
          if (state.culled !== culled) {
            state.culled = culled; controlsDirty = true;
            attribute(frame,'data-whiteboard-culled',culled); visible(frame,!culled);
            if (!culled) prepareEntitySummaries(path);
          }
          if (state.detailed !== detailed) {
            state.detailed = detailed; controlsDirty = true;
            attribute(frame,'data-whiteboard-detail',detailed);
            if (!detailed && detail.contains(document.activeElement)) viewport.focus({preventScroll:true});
            detail.style.pointerEvents = detailed ? '' : 'none';
            attribute(detail,'aria-hidden',!detailed);
            if (summary) visible(summary,!detailed);
          }
          if (!detailed) collapsed.push(path);
        }
        let expandedDetails = 0, collapsedDetails = 0;
        for (const state of detailPresentations) {
          const owner = byFrame.get(state.owner);
          const inFocus = focused && (state.path === focused || state.path.startsWith(focused+'/'));
          const expanded = detailMode === 'all' || (detailMode === 'auto' &&
            (!state.summarized || (owner ? owner.detailed : inFocus || scale*state.scale >= .6)));
          const show = state.summary ? !expanded : Boolean(expanded);
          if (state.shown !== show) {
            state.shown = show;
            // Imported structured rows have a presentation display="none".
            visible(state.node,show,state.field ? 'block' : '');
          }
          if (!state.summary) expanded ? expandedDetails++ : collapsedDetails++;
        }
        attribute(board,'data-whiteboard-detail-mode',detailMode);
        attribute(board,'data-whiteboard-fields',expandedDetails > 0);
        attribute(detailButton,'aria-pressed',expandedDetails && collapsedDetails ? 'mixed' : String(expandedDetails > 0));
        if (autoDetails) autoDetails.hidden = detailMode === 'auto';
        const visibleEndpoint = path => collapsed.filter(frame => path === frame || path.startsWith(frame + '/')).sort((a,b) => a.length-b.length)[0] || path;
        for (const state of connections) {
          const {node:connection,detail,overview,meta,line} = state;
          const from = visibleEndpoint(connection.dataset.from), to = visibleEndpoint(connection.dataset.to);
          if (!detail || !overview || state.from === from && state.to === to) continue;
          state.from = from; state.to = to;
          const a = geometry.get(from)?.bounds, b = geometry.get(to)?.bounds;
          if (meta && a && b && line) {
            const center = box => ({x:box.x+box.width/2,y:box.y+box.height/2});
            const boundary = (box, toward) => {
              const c = center(box), dx = toward.x-c.x, dy = toward.y-c.y;
              if (!dx && !dy) return c;
              const scale = Math.min(dx ? box.width/2/Math.abs(dx) : Infinity, dy ? box.height/2/Math.abs(dy) : Infinity);
              return {x:c.x+dx*scale,y:c.y+dy*scale};
            };
            const t = meta.transform;
            const world = point => ({x:t.x+point.x*t.scale_x,y:t.y+point.y*t.scale_y});
            const local = point => ({x:(point.x-t.x)/t.scale_x,y:(point.y-t.y)/t.scale_y});
            const bends = meta.bends || [];
            const points = [local(boundary(a,bends.length ? world(bends[0]) : center(b))), ...bends, local(boundary(b,bends.length ? world(bends[bends.length-1]) : center(a)))];
            let path = 'M' + points[0].x + ' ' + points[0].y;
            if (meta.curve === 'smooth' && points.length >= 3) {
              const at = index => points[Math.max(0,Math.min(points.length-1,index))];
              for (let i=0;i<points.length-1;i++) {
                const [p0,p1,p2,p3] = [at(i-1),at(i),at(i+1),at(i+2)];
                path += ' C' + (p1.x+(p2.x-p0.x)/6) + ' ' + (p1.y+(p2.y-p0.y)/6) + ' ' + (p2.x-(p3.x-p1.x)/6) + ' ' + (p2.y-(p3.y-p1.y)/6) + ' ' + p2.x + ' ' + p2.y;
              }
            } else points.slice(1).forEach(point => {path += ' L' + point.x + ' ' + point.y;});
            line.setAttribute('d',path);
            diagramTraceHits.get(line)?.setAttribute('d',path);
            visible(detail,true); visible(overview,false);
          } else {
            const simplified = from !== connection.dataset.from || to !== connection.dataset.to;
            visible(detail,!simplified); visible(overview,simplified);
          }
          connection.dataset.whiteboardFrom = from; connection.dataset.whiteboardTo = to;
          connection.dataset.whiteboardConnectionMode = from === connection.dataset.from && to === connection.dataset.to ? 'detail' : 'overview';
        }
        const overview = !focused && (collapsed.length > 0 || (!frames.length && scale < .6));
        for (const state of decorations) {
          const localOverview = state.owner ? !state.owner.detailed : overview;
          const culled = Boolean(state.owner?.culled) || !intersects(state.bounds);
          const show = !culled && (!state.visibility || (state.visibility === 'overview' ? localOverview : !localOverview));
          if (state.shown !== show) { state.shown = show; visible(state.node,show); }
          attribute(state.node,'data-whiteboard-culled',culled);
        }
        if (controlsDirty) {
          for (const {node,owners} of controls) {
            const hidden = owners.some(owner => owner.culled || !owner.detailed) || Boolean(node.closest('[aria-hidden="true"]'));
            attribute(node,'tabindex',hidden ? -1 : 0);
          }
          controlsDirty = false;
        }
        prototypeView.paint(view, viewportRect, scale,scene?.states);
        filters.paint(scene?.states);
        const sourceRow = rowFor(focused);
        if (evidence.hidden === Boolean(sourceRow)) evidence.hidden = !sourceRow;
        if (sourceRow) {
          attribute(evidence,'data-documentation-target',sourceRow.dataset.sourceTarget);
          attribute(evidence,'data-documentation-revision',sourceRow.dataset.sourceRevision);
        } else if (evidence.hasAttribute('data-documentation-target')) {
          evidence.removeAttribute('data-documentation-target');
          evidence.removeAttribute('data-documentation-revision');
        }
        text(mode,focused ? 'Focus: '+(select.selectedOptions[0]?.textContent || focused) : overview ? 'Full board · focus a section for detail' : 'Detail');
        const hasReveal = revealPaths.some(path => !focused || path === focused || path?.startsWith(focused+'/'));
        if (replay.hidden === hasReveal) replay.hidden = !hasReveal;
        attribute(fitButton,'aria-pressed',fitted);
 board.dispatchEvent(new CustomEvent('whiteboard:paint', {detail:{view, rect:viewportRect}}));
      }
      // Fit inside the clear area between the floating title and controls,
      // while keeping the SVG and pan surface across the entire canvas.
      function cameraInsets() {
        const rect=viewportRect;
        const heading=q('.whiteboard-description > summary',board)?.getBoundingClientRect();
        const toolbar=q('[data-whiteboard-toolbar]',board).getBoundingClientRect();
        const gauge=q('[data-abstraction-gauge]',board)?.getBoundingClientRect();
        return {left:20,right:gauge?gauge.width+40:20,top:Math.max(20,(heading?.bottom||rect.top)-rect.top+24),bottom:Math.max(20,rect.bottom-toolbar.top+20)};
      }
      function fitBox(box) { return A.fitCamera(box,viewportRect.width,viewportRect.height,cameraInsets()) || view; }
      function refreshFitWidth(insets = cameraInsets()) {
        fitWidth = A.fitCamera(bounds,viewportRect.width,viewportRect.height,insets)?.width || 0;
      }
      function stopMotion() {
        const moving = Boolean(motion); cancelAnimationFrame(motion); motion = 0;
        attribute(board,'data-whiteboard-moving',false);
        if (moving) interact(false);
      }
      function travel(destination) {
        stopMotion();
        if (matchMedia('(prefers-reduced-motion: reduce)').matches) { view = destination; paint(); return; }
        const start = {...view}, started = performance.now();
        attribute(board,'data-whiteboard-moving',true); interact(true);
        const step = now => {
          const progress = Math.min(1, (now-started)/280), eased = 1-Math.pow(1-progress,3);
          for (const key of ['x','y','width','height']) view[key] = start[key]+(destination[key]-start[key])*eased;
          if (render) { cancelAnimationFrame(render); render = 0; }
          renderScene();
          if (progress < 1) motion = requestAnimationFrame(step);
          else stopMotion();
        };
        motion = requestAnimationFrame(step);
      }
      function fit() {
        stopMotion();
        pendingHome = atStart = false; fitted = true; view = fitBox(bounds); fitWidth = view.width; focused = ''; select.value = ''; paint();
        board.dispatchEvent(new CustomEvent('whiteboard:focus', {detail:{path:'', fitted:Boolean(openingJSON)}}));
      }
      function home() {
        stopMotion();
        const insets=cameraInsets();refreshFitWidth(insets);
        const destination = A.homeCamera(cameraDocument,viewportRect.width,viewportRect.height,insets);
        pendingHome = !destination; atStart = true; fitted = !openingJSON && !cameraDocument.abstraction; view = destination || view; focused = ''; select.value = ''; paint();
        // Home also returns an independent level to the opening level.
        if (scene && scene.locked !== null && scene.levelCount > 1) animateDepth(scene.initialIndex);
        board.dispatchEvent(new CustomEvent('whiteboard:focus', {detail:{path:''}}));
      }
      function focus(path, fitAll = false) {
        if (!path && fitAll) return fit();
        const box = byFrame.get(path)?.contentBox || geometry.get(path)?.bounds;
        if (!box) return home();
        const {x,y,width,height} = box;
        if (!(width > 0 && height > 0)) return;
        pendingHome = atStart = false; focused = path; fitted = false; select.value = path;
        travel(fitBox({x: x - 24, y: y - 24, width: width + 48, height: height + 48}));
        board.dispatchEvent(new CustomEvent('whiteboard:focus', {detail:{path}}));
      }
      function zoom(factor, clientX, clientY) {
        stopMotion();
        fitted = false; pendingHome = atStart = false;
        const ax=Number.isFinite(clientX)?(clientX-viewportRect.left)/viewportRect.width:.5;
        const ay=Number.isFinite(clientY)?(clientY-viewportRect.top)/viewportRect.height:.5;
        view=A.zoomCamera(cameraDocument,view,factor,ax,ay,viewportRect.width,viewportRect.height,fitWidth) || view;
        paint();
      }
      const gestures=prepareWhiteboardGestures(viewport,zoom,pageScope.signal);
      const lockButton=q('[data-abstraction-lock]',board);
      // on = the level stays put while zooming (the default); off = it follows zoom.
      function setAbstractionLock(on) {
        if (!scene||!lockButton) return;
        scene.lock(on ? scene.depth : null);
        attribute(lockButton,'aria-pressed',!on);
        text(lockButton,on ? 'Follow zoom' : 'Following zoom');
        attribute(board,'data-abstraction-locked',on);
        const announcement=q('[data-abstraction-announcement]',board);
        if (announcement) announcement.textContent=on ? 'Level of abstraction stays put while zooming' : 'Level of abstraction follows zoom';
        board.dispatchEvent(new CustomEvent('whiteboard:level-mode'));
        paint();
      }
      if (lockButton && scene) attribute(board,'data-abstraction-locked',scene.locked!==null);
      lockButton?.addEventListener('click',()=>setAbstractionLock(scene?.locked===null),{signal:pageScope.signal});
      // The level can move independently of the camera: Option/Alt + scroll and
      // [ / ] step it, cross-fading between levels. Doing so detaches the level
      // from zoom (the lock); L or the lock button re-attaches it.
      let depthMotion=0, lastDepthStep=-Infinity, depthWheel=0;
      pageScope.signal.addEventListener('abort',()=>cancelAnimationFrame(depthMotion),{once:true});
      function animateDepth(target) {
        if (!scene) return;
        cancelAnimationFrame(depthMotion); depthMotion=0;
        const start=scene.locked ?? scene.depth;
        if (matchMedia('(prefers-reduced-motion: reduce)').matches || start===target) { scene.lock(target); paint(); return; }
        const started=performance.now();
        const step=now=>{
          const progress=Math.min(1,(now-started)/220), eased=1-Math.pow(1-progress,3);
          scene.lock(start+(target-start)*eased,true); renderScene();
          depthMotion=progress<1?requestAnimationFrame(step):0;
          if (!depthMotion) scene.lock(target);
        };
        depthMotion=requestAnimationFrame(step);
      }
      function stepLevel(direction) {
        if (!scene||!lockButton||scene.levelCount<2) return false;
        const current=Math.round(scene.locked ?? scene.depth);
        const target=Math.max(0,Math.min(scene.levelCount-1,current+direction));
        if (scene.locked===null) setAbstractionLock(true);
        animateDepth(target);
        return true;
      }
      board.addEventListener('whiteboard:level-request',event=>{
        // A gauge mark changes the level by hand, like [ / ], and stops following zoom.
        if (event.detail?.byHand && scene && lockButton && scene.locked===null) setAbstractionLock(true);
        if (scene && scene.locked!==null) {
          const index=scene.levelIndex(event.detail?.id);
          if (index>=0) animateDepth(index);
          return;
        }
        const destination=A.jumpCamera(cameraDocument,view,event.detail?.id,viewportRect.width,viewportRect.height);
        if (!destination)return;stopMotion();pendingHome=atStart=false;fitted=false;view=destination;paint();
      },{signal:pageScope.signal});
      q('[data-whiteboard-fit]', board).addEventListener('click', fit);
      q('[data-whiteboard-replay]', board).addEventListener('click', () => replayDiagramReveal(board));
      q('[data-whiteboard-home]', board)?.addEventListener('click', home);
      detailButton.addEventListener('click', () => {
        detailMode = board.dataset.whiteboardFields === 'true' ? 'none' : 'all';
        paint();
      });
      autoDetails?.addEventListener('click', () => { detailMode = 'auto'; detailButton.focus(); paint(); });
      qa('[data-whiteboard-zoom]', board).forEach(button => button.addEventListener('click', () => zoom(button.dataset.whiteboardZoom === '1' ? .8 : 1.25)));
      select.addEventListener('change', () => focus(select.value));
      qa('[data-whiteboard-focus-frame]', board).forEach(button => button.addEventListener('click', () => { focus(button.dataset.whiteboardFocusFrame); viewport.focus({preventScroll:true}); }));
      // Level shortcuts also work while a board element inside the viewport has focus.
      viewport.addEventListener('keydown', event => {
        if (event.target === viewport || event.ctrlKey || event.metaKey || event.altKey || event.target.matches?.('input,textarea,select,[contenteditable]')) return;
        if (event.key === ']' || event.key === '[') { if (stepLevel(event.key === ']' ? 1 : -1)) event.preventDefault(); }
        else if ((event.key === 'l' || event.key === 'L') && lockButton) { setAbstractionLock(scene?.locked===null); event.preventDefault(); }
      });
      viewport.addEventListener('keydown', event => {
        if (event.ctrlKey || event.metaKey || event.altKey || event.target !== viewport) return;
        if (event.key === '+' || event.key === '=') zoom(.8);
        else if (event.key === '-' || event.key === '_') zoom(1.25);
        else if (event.key === '0' || event.key === 'Escape') fit();
        else if ((event.key === 'l' || event.key === 'L') && lockButton) setAbstractionLock(scene?.locked===null);
        else if (event.key === ']' || event.key === '[') { if (!stepLevel(event.key === ']' ? 1 : -1)) return; }
        else if (event.key.startsWith('Arrow')) {
          stopMotion();
          fitted = false; pendingHome = atStart = false;
          const dx = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
          const dy = event.key === 'ArrowDown' ? 1 : event.key === 'ArrowUp' ? -1 : 0;
          view.x += dx * view.width * .08; view.y += dy * view.height * .08; paint();
        } else return;
        event.preventDefault();
      });
      // The gauge lights up under the pointer but never blocks board scrolling.
      q('[data-abstraction-gauge]',board)?.addEventListener('wheel',event=>{event.preventDefault();viewport.dispatchEvent(new WheelEvent('wheel',event));},{passive:false,signal:pageScope.signal});
      viewport.addEventListener('wheel', event => {
        if (event.target.closest('.whiteboard-prototype')) return;
        event.preventDefault();
        // Trackpads report pixels, while some mouse wheels report lines/pages.
        const unitX = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? viewportRect.width : 1;
        const unitY = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? viewportRect.height : 1;
        let dx = event.deltaX * unitX, dy = event.deltaY * unitY;
        // Option/Alt + scroll (or pinch) moves the level, not the camera: one
        // level per deliberate scroll, ignoring trackpad momentum in between.
        if (event.altKey && scene && lockButton && scene.levelCount > 1) {
          depthWheel += dy || dx;
          const now = performance.now();
          if (Math.abs(depthWheel) >= 40 && now - lastDepthStep > 280) {
            stepLevel(depthWheel < 0 ? 1 : -1); lastDepthStep = now; depthWheel = 0;
          }
          if (now - lastDepthStep <= 280) depthWheel = 0;
          return;
        }
        if (event.ctrlKey || event.metaKey) { if (gestures.wheel(event)) zoom(Math.exp(dy * .002), event.clientX, event.clientY); }
        else {
          stopMotion(); fitted = false; pendingHome = atStart = false;
          if (event.shiftKey && !dx) { dx = dy; dy = 0; }
          const scale = Math.min(viewportRect.width/view.width,viewportRect.height/view.height);
          if (!(scale > 0)) return;
          view.x += dx/scale; view.y += dy/scale; paint();
        }
        clearTimeout(interactionTimer); interact(true);
        interactionTimer = setTimeout(() => { interactionTimer = 0; if (!motion && !drag?.moved) interact(false); },160);
      }, {passive:false});
      let drag = null, suppressClick = false;
      viewport.addEventListener('pointerdown', event => {
        if (event.button !== 0 || event.target.closest('.whiteboard-prototype')) return;
        stopMotion();
        drag = {x:event.clientX, y:event.clientY, start:{...view}, id:event.pointerId, moved:false};
      });
      viewport.addEventListener('pointermove', event => {
        if (!drag || event.pointerId !== drag.id) return;
        const dx = event.clientX - drag.x, dy = event.clientY - drag.y;
        if (!drag.moved && Math.hypot(dx,dy) < 4) return;
        fitted = false; pendingHome = atStart = false;
        if (!drag.moved) { drag.moved = true; viewport.setPointerCapture(event.pointerId); viewport.classList.add('whiteboard-dragging'); interact(true); }
        const scale = Math.min(viewportRect.width / view.width, viewportRect.height / view.height);
        view.x = drag.start.x - dx / scale; view.y = drag.start.y - dy / scale; paint();
      });
      const endDrag = () => {
        if (drag?.moved) { suppressClick = true; setTimeout(() => { suppressClick = false; }, 0); }
        drag = null; viewport.classList.remove('whiteboard-dragging');
        if (!motion && !interactionTimer) interact(false);
      };
      viewport.addEventListener('pointerup', endDrag);
      viewport.addEventListener('pointercancel', endDrag);
      viewport.addEventListener('click', event => {
        if (suppressClick) { event.preventDefault(); event.stopPropagation(); return; }
        const node = event.target.closest('[data-instance-path]');
        if (!node) return;
        if (node.closest('[aria-hidden="true"],[hidden],[inert],[data-abstraction-interactive="false"]')) {
          event.preventDefault(); event.stopPropagation(); return;
        }
        if (node.hasAttribute('data-whiteboard-action')) {
          event.preventDefault(); event.stopPropagation();
          node.dispatchEvent(new CustomEvent('whiteboard:activate', {bubbles:true})); return;
        }
        if (node.dataset.diagramKind === 'prototype' || node.hasAttribute('data-frame-path') || sections.has(node.dataset.instancePath)) {
          event.preventDefault(); event.stopPropagation(); focus(node.dataset.instancePath); return;
        }
        // A child's unbound mark must not inherit its enclosing ERD source.
        if (!node.hasAttribute('data-documentation-target') && !node.classList.contains('diagram-interaction')) { event.preventDefault(); event.stopPropagation(); }
      }, true);
      for (const node of qa('[data-instance-path]', svg)) {
        // Opaque SVG bindings can preserve provenance without a target region.
        // Such metadata must not become an invisible keyboard control.
        if (node.hasAttribute('data-binding')) {
          const bounds = measured.get(node);
          if (!bounds || !(bounds.width > 0 || bounds.height > 0)) continue;
        }
        if (!scene?.members.has(node.dataset.instancePath) && node.dataset.diagramKind !== 'prototype' && !sections.has(node.dataset.instancePath) && !node.hasAttribute('data-frame-path') && !node.hasAttribute('data-documentation-target') && !node.hasAttribute('data-whiteboard-element') && !node.hasAttribute('data-whiteboard-action') && !node.hasAttribute('data-from') && !node.hasAttribute('data-about') && !q(':scope > desc', node)) continue;
        node.dataset.whiteboardSelectable = 'true';
        const control = scene?.members.has(node.dataset.instancePath) ? node : node.hasAttribute('data-frame-path') ? qa('[data-frame-overview]', node).find(child => child.dataset.frameOverview === node.dataset.framePath) : sections.has(node.dataset.instancePath) ? q(':scope > path', node) : node;
        if (!control) continue;
        if (control !== node) node.setAttribute('role','group');
        control.setAttribute('tabindex','0'); control.setAttribute('role','button');
        const title = node.getAttribute('aria-label') || q(':scope > title', node)?.textContent || node.dataset.instancePath;
        control.setAttribute('aria-label', (node.dataset.diagramKind === 'prototype' || node.hasAttribute('data-frame-path') || sections.has(node.dataset.instancePath) ? 'Focus ' : node.hasAttribute('data-documentation-target') ? 'Inspect ' : 'Inspect ') + title);
        control.addEventListener('keydown', event => {
          if (event.target !== control || control.closest('[aria-hidden="true"]') || (event.key !== 'Enter' && event.key !== ' ')) return;
          event.preventDefault(); event.stopPropagation(); node.dispatchEvent(new MouseEvent('click', {bubbles:true,cancelable:true}));
        });
      }
      prepareDiagramTracing(svg, {interactionRoot:board, signal:pageScope.signal});
      controls = qa('[tabindex]',svg).map(node => {
        const owners = []; let owner = node.closest('[data-frame-detail]');
        while (owner) { const state = byFrame.get(owner.dataset.frameDetail); if (state) owners.push(state); owner = owner.parentElement.closest('[data-frame-detail]'); }
        return {node,owners};
      });
      const annotationBounds = new Map([...geometry].map(([path,meta]) => [path,meta.bounds || worldBox(meta.label_box,meta.transform)]));
      // Unbounded authored groups still need a keyboard inspection location.
      // Canonical paths encode geometric ancestry; cache their child union now.
      for (const [path,box] of annotationBounds) if (!box) {
        let extent=null;
        for (const [child,item] of geometry) if (child.startsWith(path+'/')) extent=union(extent,item.bounds);
        if (extent) annotationBounds.set(path,extent);
      }
      for (const [node,box] of measured) {
        if (annotationBounds.get(node.dataset.instancePath)) continue;
        const frame = byFrame.get(node.closest('[data-frame-path]')?.dataset.framePath);
        if (frame?.contentBox) annotationBounds.set(node.dataset.instancePath,{x:frame.contentBox.x+box.x*frame.scale,y:frame.contentBox.y+box.y*frame.scale,width:box.width*frame.scale,height:box.height*frame.scale});
      }
      const affordance = prepareDiagramAffordance(viewport, {signal:pageScope.signal, position:node => {
        let box = annotationBounds.get(node.dataset.instancePath);
        if (!box && node.dataset.from && node.dataset.to) {
          const from = annotationBounds.get(node.dataset.from), to = annotationBounds.get(node.dataset.to);
          if (from && to) box = {x:(from.x+from.width/2+to.x+to.width/2)/2,y:(from.y+from.height/2+to.y+to.height/2)/2,width:0,height:0};
        }
        if (!box) return null;
        const scale = Math.min(viewportRect.width/view.width,viewportRect.height/view.height);
        const left = viewportRect.left+(viewportRect.width-view.width*scale)/2;
        const top = viewportRect.top+(viewportRect.height-view.height*scale)/2;
        return {right:left+(box.x+box.width-view.x)*scale,top:top+(box.y-view.y)*scale,
          viewport:{left:Math.max(0,viewportRect.left),top:Math.max(0,viewportRect.top),right:Math.min(innerWidth,viewportRect.right),bottom:Math.min(innerHeight,viewportRect.bottom)}};
      }});
      const templates = new Map(qa('[data-diagram-note-template]',board).map(node => [node.dataset.diagramNoteTemplate,node]));
      prepareDiagramInteractions(viewport, {interactionRoot:board, signal:pageScope.signal, affordance, templates, cameraFollow:true});
      const resize = new ResizeObserver(() => {
        const next=viewport.getBoundingClientRect();
        if (!(next.width>0&&next.height>0)) {viewportAvailable=false;prototypeView.dispose();return;}
        viewportAvailable=true;
        // Overlay labels can wrap during a focus flight. Only an actual
        // viewport resize cancels that flight and normalizes its world view.
        const resized=next.width!==viewportRect.width||next.height!==viewportRect.height;
        viewportRect=next;refreshFitWidth();
        // A zero-size first layout has no valid Home camera to preserve yet.
        // Later zero-size observations still leave an initialized camera intact.
        if (pendingHome) {home();return;}
        // A viewport resize keeps the world zoom and center. Fitting reserves
        // space for the overlays, so when only they change size (a wrapping
        // toolbar or heading) an untouched opening camera or Fit is redone.
        if (!resized && atStart) {home();return;}
        if (!resized && fitted) {fit();return;}
        if (resized) {
          stopMotion();view=A.normalizeCamera(view,next.width,next.height) || view;
        }
        paint();
      });
      resize.observe(viewport);
      // Fitting reserves space for these overlays. Their labels can wrap
      // after a camera change even when the viewport itself has not resized.
      resize.observe(q('[data-whiteboard-toolbar]', board));
      resize.observe(q('.whiteboard-description > summary', board));
      pageScope.signal.addEventListener('abort', () => { prototypeView.dispose(); resize.disconnect(); stopMotion(); cancelAnimationFrame(render); clearTimeout(interactionTimer); }, {once:true});
      // Live Plan updates keep this SVG and camera, replacing only its drawing.
      if (board.hasAttribute('data-plan-board')) board.addEventListener('plan:board-updated', event => {
        stopMotion();
        Object.assign(bounds, event.detail);
        Object.assign(opening, bounds);
        if (!abstractionData) Object.assign(cameraDocument, {width:bounds.width,height:bounds.height});
        controls = qa('[tabindex]', svg).map(node => ({node, owners:[]}));
        controlsDirty = true;
        // Resizing after a header/drawer update must also keep the reading position.
        pendingHome = atStart = false; fitted = false; refreshFitWidth();
        paint();
      });
      q('[data-whiteboard-toolbar]', board).hidden = false;
      home();
      matchMedia('(prefers-reduced-motion: reduce)').addEventListener('change',paint,{signal:pageScope.signal});
      prepareWhiteboardNavigation(board, focus);
    }
  }
`
