package server

import "github.com/twentyideas/changesaga/internal/diagram"

// Domain math and the adapter stay in the application/page lifetime. Saved
// documents and exact pins are never changed by camera or projection updates.
var whiteboardAbstractionJavaScript = diagram.AbstractionProjectionScript + `
  function prepareAbstractionGauge(board,data,signal) {
    const levels=data?.abstraction?.levels||[], gauge=q('[data-abstraction-gauge]',board);
    if (!gauge||!levels.length) return;
    const name=q('[data-abstraction-level-name]',gauge), meter=q('[data-abstraction-meter]',gauge);
    const select=q('[data-abstraction-level-request]',board);
    meter?.setAttribute('aria-valuemax',String(levels.length-1));
    const announcement=q('[data-abstraction-announcement]',board);
    q('[data-whiteboard-level]',board).removeAttribute('aria-live');
    let lastLevel=null;
    const request=()=>board.dispatchEvent(new CustomEvent('whiteboard:level-request',{detail:{id:select.value}}));
    select.addEventListener('change',request,{signal});
    q('[data-abstraction-level-go]',board).addEventListener('click',request,{signal});
    for (const tick of qa('[data-abstraction-tick]',gauge)) tick.addEventListener('click',()=>{
      board.dispatchEvent(new CustomEvent('whiteboard:level-request',{detail:{id:tick.dataset.abstractionTick}}));
    },{signal});
    board.addEventListener('whiteboard:depth',event=>{
      const {depth,level}=event.detail;if (!level) return;
      if (name.textContent!==level.name) name.textContent=level.name;
      if (lastLevel!==null&&lastLevel!==level.id) announcement.textContent='Level: '+level.name;
      lastLevel=level.id;
      select.value=level.id;
      if (meter) {
        gauge.style.setProperty('--abstraction-position',String(depth/(levels.length-1)*100)+'%');
        meter.setAttribute('aria-valuenow',String(depth));meter.setAttribute('aria-valuetext',level.name);
      }
    },{signal});
  }
  function prepareAbstractionScene(board, svg, data) {
    if (!data?.scene) return null;
    const A = ChangeSagaAbstraction, scene = data.scene, levels = data.abstraction?.levels || [];
    const project = A.compileProjector(scene);
    const scopes=new Map(scene.scopes.map(scope=>[scope.path,scope]));
    const rootNames=new Map(levels.map(level=>[level.id,level.name]));
    const membership=new Map(scene.instances.filter(instance=>!instance.decorative).map(instance=>{
      const scope=scopes.get(instance.scope), local=scope.levels||[];
      const authored=local.filter((_,i)=>!instance.range||(i>=instance.range.from&&i<=instance.range.through)).map(level=>level.name);
      const lines=['Levels of abstraction'];
      if (authored.length) lines.push('Authored levels: '+authored.join(', ')+'.');
      else lines.push('Fixed detailed presentation; no local level registry.');
      if (levels.length) lines.push('Effective board levels: '+(instance.membership.map(id=>rootNames.get(id)).join(', ')||'none')+'.');
      if (scope.mode==='frozen') lines.push('Source depth frozen at '+local[scope.initial].name+'.');
      if (scope.mode==='mapped') lines.push('Source depth follows its authored host mapping.');
      if (instance.from&&instance.to) lines.push('Connection membership is limited by both endpoints.');
      if (instance.gates?.length) lines.push('Source content is also limited by its containing frame.');
      return [instance.path,lines];
    }));
    const paints = qa('[data-abstraction-representation]',svg).map(node=>({node,path:node.dataset.abstractionRepresentation}));
    const sources = qa('[data-abstraction-source]',svg).map(node=>({node,path:node.dataset.abstractionSource}));
    const reduced = matchMedia('(prefers-reduced-motion: reduce)');
    let states = new Map(), depth = 0, locked = null;
    return {
      membership,
      get states() { return states; },
      get depth() { return depth; },
      get locked() { return locked; },
      // A locked depth holds the projection at one named level while the
      // camera keeps zooming; null lets the camera width choose the depth.
      get levelCount() { return levels.length; },
      // exact keeps a fractional depth so a level change can cross-fade.
      lock(value,exact=false) { locked = value===null||!levels.length ? null : Math.max(0,Math.min(levels.length-1,exact?value:Math.round(value))); },
      levelIndex(id) { return levels.findIndex(level=>level.id===id); },
      paint(view) {
        depth = locked ?? A.depthForCamera(levels,A.referenceWidth(data),view.width);
        const values = project(depth,reduced.matches); states = new Map(values.map(v=>[v.path,v]));
        let changed = false;
        for (const {node,path} of [...paints,...sources]) {
          const state = states.get(path); if (!state) continue;
          const opacity = String(state.opacity), active = String(state.interactive);
          if (node.getAttribute('opacity')!==opacity) node.setAttribute('opacity',opacity);
          // Trace emphasis composes with semantic opacity instead of replacing
          // the SVG presentation attribute (including zero and partial fades).
          if (node.style.getPropertyValue('--diagram-abstraction-opacity')!==opacity) node.style.setProperty('--diagram-abstraction-opacity',opacity);
          if (node.hasAttribute('inert')===state.interactive) node.toggleAttribute('inert',!state.interactive);
          if (node.dataset.abstractionInteractive!==active) {
            changed = true;
            if (!state.interactive && node.contains(document.activeElement)) q('[data-whiteboard-viewport]',board).focus({preventScroll:true});
            node.dataset.abstractionInteractive=active;
            node.setAttribute('aria-hidden',String(!state.interactive));
            node.setAttribute('pointer-events',state.interactive?'auto':'none');
          }
        }
        board.dataset.abstractionDepth=String(depth);
        const nearest=levels[Math.min(levels.length-1,Math.floor(depth+.5))];
        if (nearest) board.dataset.abstractionLevel=nearest.id;
        board.dispatchEvent(new CustomEvent('whiteboard:depth',{detail:{depth,level:nearest,states}}));
        return changed;
      }
    };
  }
  // Safari may deliver GestureEvents instead of Ctrl+wheel. Pick one input
  // stream per gesture: wheel wins before the first gesture animation frame;
  // otherwise the fallback owns it and duplicate wheel signals are ignored.
  function prepareWhiteboardGestures(viewport, zoom, signal) {
    let state=null, frame=0, recentWheel=-Infinity, endedGesture=-Infinity;
    const wheel = event => {
      const now=performance.now();
      if (state?.mode==='gesture'||now-endedGesture<100) return false;
      recentWheel=now;
      if (state) {state.mode='wheel';cancelAnimationFrame(frame);frame=0;}
      return true;
    };
    if ('ongesturestart' in window || typeof window.GestureEvent!=='undefined') {
      viewport.addEventListener('gesturestart',event=>{
        if (event.target.closest('.whiteboard-prototype')) return;
        event.preventDefault();
        state={scale:event.scale||1,factor:1,x:event.clientX,y:event.clientY,mode:performance.now()-recentWheel<80?'wheel':null};
      },{passive:false,signal});
      viewport.addEventListener('gesturechange',event=>{
        if (!state) return;event.preventDefault();
        const scale=event.scale;
        if (!(scale>0&&Number.isFinite(scale))) return;
        state.factor*=state.scale/scale;state.scale=scale;state.x=event.clientX;state.y=event.clientY;
        if (state.mode==='wheel'||frame) return;
        frame=requestAnimationFrame(()=>{frame=0;if(!state||state.mode==='wheel')return;state.mode='gesture';const factor=state.factor;state.factor=1;zoom(factor,state.x,state.y);});
      },{passive:false,signal});
      viewport.addEventListener('gestureend',event=>{
        if (!state)return;event.preventDefault();cancelAnimationFrame(frame);frame=0;
        const appliesGesture=state.mode!=='wheel'&&state.factor!==1;
        if (appliesGesture)zoom(state.factor,state.x,state.y);
        if (state.mode==='gesture'||appliesGesture)endedGesture=performance.now();state=null;
      },{passive:false,signal});
    }
    signal.addEventListener('abort',()=>{cancelAnimationFrame(frame);state=null;},{once:true});
    return {wheel};
  }
`
