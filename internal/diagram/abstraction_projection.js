// Pure domain math. No DOM, saved state, evidence mutation or input listeners.
// Browser integration consumes this namespace in the camera/runtime Tasks.
const ChangeSagaAbstraction = (() => {
  const positive = n => Number.isFinite(n) && n > 0;
  const clamp = (n, low, high) => Math.max(low, Math.min(high, n));
  const referenceWidth = doc => doc.viewport ? doc.viewport.width : doc.width;
  function logRatio(a, b) {
    const ratio = a / b;
    return ratio >= .5 && ratio <= 2 ? Math.log1p((a - b) / b) : Math.log(a) - Math.log(b);
  }
  function depthForCamera(levels, reference, width) {
    if (levels.length < 2 || !positive(reference) || !positive(width)) return 0;
    let previous = reference / levels[0].zoom;
    if (width >= previous) return 0;
    for (let i = 1; i < levels.length; i++) {
      const next = reference / levels[i].zoom;
      if (width >= next) return i - 1 + logRatio(previous, width) / logRatio(previous, next);
      previous = next;
    }
    return levels.length - 1;
  }
  function levelCameraWidth(doc, id) {
    const level = doc.abstraction?.levels.find(l => l.id === id);
    const width = level && referenceWidth(doc) / level.zoom;
    return positive(width) ? width : null;
  }
  function cameraLimits(doc, currentWidth = 0, fitWidth = 0) {
    let min = Math.max(1, doc.width / 512), max = doc.width * 2;
    for (const w of [currentWidth, fitWidth, ...(doc.abstraction?.levels || []).map(l => referenceWidth(doc) / l.zoom)]) {
      if (positive(w)) { min = Math.min(min, w); max = Math.max(max, w); }
    }
    return {min, max};
  }
  const validBox = v => positive(v.width) && positive(v.height) && Number.isFinite(v.x) && Number.isFinite(v.y);
  const noInsets = {left:0, right:0, top:0, bottom:0};
  function normalizeCamera(v, vw, vh) {
    if (!validBox(v) || !positive(vw) || !positive(vh)) return null;
    const height = v.width * (vh / vw);
    const out = {x:v.x, y:v.y + (v.height - height) / 2, width:v.width, height};
    return validBox(out) ? out : null;
  }
  function cameraAt(center, width, vw, vh, insets = noInsets) {
    if (!positive(vw) || !positive(vh) || !positive(width)) return null;
    const height = width * (vh / vw);
    const out = {x:center.x - width * ((insets.left + vw - insets.right) / 2 / vw), y:center.y - height * ((insets.top + vh - insets.bottom) / 2 / vh), width, height};
    return validBox(out) ? out : null;
  }
  function fitCamera(box, vw, vh, insets = noInsets) {
    const uw = vw - insets.left - insets.right, uh = vh - insets.top - insets.bottom;
    if (!validBox(box) || !positive(uw) || !positive(uh)) return null;
    return cameraAt({x:box.x + box.width / 2, y:box.y + box.height / 2}, Math.max(box.width * vw / uw, box.height * vw / uh), vw, vh, insets);
  }
  function homeCamera(doc, vw, vh, insets = noInsets) {
    const opening = doc.viewport || {x:0, y:0, width:doc.width, height:doc.height};
    if (!doc.abstraction) return fitCamera(opening, vw, vh, insets);
    const level = doc.abstraction.levels.find(l => l.id === doc.abstraction.initial_level) || doc.abstraction.levels[0];
    if (!level) return null;
    return cameraAt({x:opening.x + opening.width / 2, y:opening.y + opening.height / 2}, referenceWidth(doc) / level.zoom, vw, vh, insets);
  }
  function jumpCamera(doc, v, id, vw, vh) {
    const width = levelCameraWidth(doc, id);
    return validBox(v) && width ? cameraAt({x:v.x + v.width / 2, y:v.y + v.height / 2}, width, vw, vh) : null;
  }
  function zoomCamera(doc, v, factor, ax, ay, vw, vh, fitWidth = 0) {
    if (!positive(factor) || !Number.isFinite(ax) || !Number.isFinite(ay)) return null;
    v = normalizeCamera(v, vw, vh); if (!v) return null;
    const limits = cameraLimits(doc, v.width, fitWidth), width = clamp(v.width * factor, limits.min, limits.max), ratio = width / v.width;
    const out = {x:v.x + (v.width - width) * ax, y:v.y + (v.height - v.height * ratio) * ay, width, height:v.height * ratio};
    return validBox(out) ? out : null;
  }
  function rangeOpacity(range, depth, reduced = false) {
    if (reduced) { const n = Math.floor(depth + .5); return n >= range.from && n <= range.through ? 1 : 0; }
    const smooth = t => { t = clamp(t, 0, 1); return t * t * (3 - 2 * t); };
    return Math.min(smooth((depth - (range.from - .5 - .2)) / .4), 1 - smooth((depth - (range.through + .5 - .2)) / .4));
  }
  function mappedDepth(host, anchors) {
    if (anchors.length < 2 || host <= anchors[0]) return 0;
    for (let i = 1; i < anchors.length; i++) if (host <= anchors[i]) return i - 1 + (host - anchors[i - 1]) / (anchors[i] - anchors[i - 1]);
    return anchors.length - 1;
  }
  function localDepths(scene, rootDepth) {
    const out = Object.create(null);
    scene.scopes.forEach((s, i) => {
      let depth = i === 0 ? rootDepth : s.host_levels?.length ? mappedDepth(out[s.parent], s.host_levels) : s.initial;
      out[s.path] = s.levels?.length ? clamp(depth, 0, s.levels.length - 1) : 0;
    });
    return out;
  }
  function compileProjector(scene) {
    const index = new Map(scene.instances.map((v, i) => [v.path, i]));
    return function(depth, reduced = false) {
    const local = localDepths(scene, depth), out = [];
    function one(i) {
      if (out[i]) return out[i];
      const v = scene.instances[i], p = {path:v.path, opacity:v.suppressed ? 0 : 1, interactive:!v.suppressed && !v.decorative};
      if (v.range) { const n = Math.floor(local[v.scope] + .5); p.opacity = Math.min(p.opacity, rangeOpacity(v.range, local[v.scope], reduced)); p.interactive = p.interactive && n >= v.range.from && n <= v.range.through; }
      for (const path of [...(v.gates || []), v.from, v.to]) if (path) { const other = out[index.get(path)]; p.opacity = Math.min(p.opacity, other.opacity); p.interactive = p.interactive && other.interactive; }
      return out[i] = p;
    }
    for (const i of scene.order) one(i);
    return out;
    };
  }
  function project(scene, depth, reduced = false) { return compileProjector(scene)(depth, reduced); }
  return {referenceWidth, depthForCamera, levelCameraWidth, cameraLimits, normalizeCamera, fitCamera, homeCamera, jumpCamera, zoomCamera, rangeOpacity, mappedDepth, localDepths, compileProjector, project};
})();
