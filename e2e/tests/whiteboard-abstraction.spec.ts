import { cpSync, existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { test, expect, waitForSettledSaga, expectNoSeriousAccessibilityViolations } from "../support/test.js";
import { authorAbstractionFixture, abstractionBoardIDs, followZoom } from "../support/abstraction-fixture.js";
import { startSagaServer, stopSagaServer } from "../support/fixture-builder.js";

test("abstraction fixture publishes zero/one/many levels and loads shared interactive metadata", async ({ page, browserEvents, sagaRepositories: saga }, testInfo) => {
  test.setTimeout(120_000);
  const fixture = authorAbstractionFixture(saga);
  const preview = process.env.CHANGE_SAGA_ABSTRACTION_PREVIEW;
  if (preview) {
    const directory = resolve(preview);
    if (existsSync(directory)) throw new Error("Preview destination already exists: " + directory);
    mkdirSync(directory, { recursive: true });
    cpSync(saga.sourceRepo, join(directory, "source"), { recursive: true });
    cpSync(saga.sagaRepo, join(directory, "saga"), { recursive: true });
    writeFileSync(join(directory, "preview.json"), JSON.stringify({ saga: "saga/wave-one.saga", source: "source", boards: abstractionBoardIDs, pins: fixture.pins }, null, 2));
  }
  const server = await startSagaServer(saga, null);
  try {
    for (const key of ["ordinary", "one", "many"] as const) {
      await page.goto(server.baseURL + "/technical/whiteboards/" + abstractionBoardIDs[key]);
      await waitForSettledSaga(page);await followZoom(page);
      const board = page.locator("[data-whiteboard-view]");
      await expect(board).toHaveAttribute("data-whiteboard-id", abstractionBoardIDs[key]);
      await expect(board.locator("[data-whiteboard-viewport] > svg")).toHaveCount(1);
      const raw = await board.locator("[data-whiteboard-metadata]").getAttribute("data-whiteboard-abstraction");
      if (key === "ordinary") {
        expect(raw).toBeNull();
        await expect(board.locator("[data-abstraction-representation]")).toHaveCount(0);
      } else {
        const meta = JSON.parse(raw!);
        expect(meta.abstraction.levels).toHaveLength(key === "one" ? 1 : 4);
        expect(meta.scene.scopes.some((scope: { mode: string }) => scope.mode === "frozen")).toBe(true);
        await expect(board.locator("[data-abstraction-representation]").first()).toHaveAttribute("data-abstraction-fixed-detail", "true");
        await expect(board.locator("[data-frame-overview]")).toHaveCount(0);
        if (key === "many") {
          expect(meta.abstraction.initial_level).toBe("systems");
          expect(meta.viewport.width).toBe(2200);
          expect(meta.scene.scopes.find((scope: { path: string }) => scope.path === "mapped").host_levels).toEqual([1, 2]);
          expect(meta.scene.instances.find((instance: { path: string }) => instance.path === "plain").membership).toEqual(["landscape", "systems", "services", "internals"]);
          await expect(board.locator('[data-instance-path="identity"] [data-field="id"]')).toBeVisible();
          await expect(board.locator('[data-instance-path="mapped/child-summary"]')).toHaveAttribute("opacity", "1");
          await expect(board.locator('[data-instance-path="frozen/rich-detail"]')).toHaveAttribute("opacity", "1");
          await expect(board.locator('[data-whiteboard-prototype="counter"] iframe')).toHaveCount(1);
          const counter = board.locator('[data-whiteboard-prototype="counter"]').frameLocator("iframe");
          await counter.getByRole("button", { name: "Count: 0" }).click();
          await expect(counter.getByRole("button")).toHaveText("Count: 1");
        }
      }
      await page.screenshot({ path: testInfo.outputPath("abstraction-fixture-" + key + ".png") });
    }
    expect(browserEvents.filter(event => event.startsWith("pageerror:"))).toEqual([]);
    const stored = JSON.parse(readFileSync(join(saga.sagaRoot, "___whiteboards", abstractionBoardIDs.ordinary, "current.json"), "utf8"));
    expect(stored.content.document.abstraction).toBeUndefined();
  } finally { await stopSagaServer(server); }
});

const cameraView = async (page: import('@playwright/test').Page) => page.locator('[data-whiteboard-viewport] > svg').evaluate((node: SVGSVGElement) => {
  const v=node.viewBox.baseVal;return {x:v.x,y:v.y,width:v.width,height:v.height};
});
const jumpLevel = async (page: import('@playwright/test').Page,id:string) => {
  await page.locator('[data-whiteboard-view]').evaluate((node,id)=>node.dispatchEvent(new CustomEvent('whiteboard:level-request',{detail:{id}})),id);
};

test('abstraction camera preserves world zoom, anchors input and separates named levels from frame focus',async({page,sagaRepositories:saga,browserEvents})=>{
  test.setTimeout(120_000);const fixture=authorAbstractionFixture(saga);
  const noOpening={...fixture.boards.one,viewport:undefined};const noOpeningFile=join(saga.sourceRepo,'abstraction-no-opening.json');writeFileSync(noOpeningFile,JSON.stringify(noOpening));
  fixture.run('whiteboard','publish','--id','abstraction-no-opening','--name','No opening region','--from',noOpeningFile,'--repo',saga.sourceRepo,saga.sagaRoot);
  const server=await startSagaServer(saga,null);
  await page.emulateMedia({reducedMotion:'reduce'});
  try{
    for(const key of ['ordinary','one','many'] as const){
      await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs[key]);await waitForSettledSaga(page);await followZoom(page);
      const board=page.locator('[data-whiteboard-view]'),viewport=board.locator('[data-whiteboard-viewport]');await expect(board).toHaveAttribute('data-whiteboard-ready','true');
      if(key!=='ordinary') await expect.poll(async()=>(await cameraView(page)).width).toBe(key==='one'?1400:2200);
      const home=await cameraView(page);await board.getByRole('button',{name:'Zoom in whiteboard',exact:true}).click();await expect.poll(async()=>(await cameraView(page)).width).toBeCloseTo(home.width*.8,3);
      if(key==='one')await expect(board).toHaveAttribute('data-abstraction-depth','0');
      const before=await cameraView(page),rect=(await viewport.boundingBox())!;const ax=.25,ay=.3;
      await page.mouse.move(rect.x+rect.width*ax,rect.y+rect.height*ay);await page.keyboard.down('Control');await page.mouse.wheel(0,-100);await page.keyboard.up('Control');
      await expect.poll(async()=>(await cameraView(page)).width).toBeLessThan(before.width);const zoomed=await cameraView(page);
      expect(zoomed.x+zoomed.width*ax).toBeCloseTo(before.x+before.width*ax,2);expect(zoomed.y+zoomed.height*ay).toBeCloseTo(before.y+before.height*ay,2);
      const depth=await board.getAttribute('data-abstraction-depth');await page.mouse.wheel(30,60);await expect.poll(async()=>(await cameraView(page)).x).not.toBe(zoomed.x);
      expect((await cameraView(page)).width).toBeCloseTo(zoomed.width,3);expect(await board.getAttribute('data-abstraction-depth')).toBe(depth);
      const panned=await cameraView(page);await page.setViewportSize({width:920,height:900});await expect.poll(async()=>(await cameraView(page)).height).not.toBe(panned.height);
      const resized=await cameraView(page);expect(resized.width).toBeCloseTo(panned.width,2);expect(resized.x+resized.width/2).toBeCloseTo(panned.x+panned.width/2,2);expect(resized.y+resized.height/2).toBeCloseTo(panned.y+panned.height/2,2);
      expect(await board.getAttribute('data-abstraction-depth')).toBe(depth);
      await page.setViewportSize({width:1280,height:720});await expect.poll(async()=>(await cameraView(page)).height).not.toBe(resized.height);
    }
    await page.goto(server.baseURL+'/technical/whiteboards/abstraction-no-opening');await waitForSettledSaga(page);await followZoom(page);
    await expect.poll(async()=>(await cameraView(page)).width).toBe(1600);await page.getByRole('button',{name:'Zoom in whiteboard',exact:true}).click();await expect.poll(async()=>(await cameraView(page)).width).toBe(1280);
    await page.locator('[data-whiteboard-home]').click();await expect.poll(async()=>(await cameraView(page)).width).toBe(1600);
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);await followZoom(page);
    const board=page.locator('[data-whiteboard-view]');await board.locator('[data-whiteboard-focus]').selectOption('frozen');
    await expect(board.locator('[data-whiteboard-focus]')).toHaveValue('frozen');const focused=await cameraView(page);await jumpLevel(page,'services');await expect.poll(async()=>(await cameraView(page)).width).toBe(1100);
    const jumped=await cameraView(page);expect(jumped.x+jumped.width/2).toBeCloseTo(focused.x+focused.width/2,2);expect(jumped.y+jumped.height/2).toBeCloseTo(focused.y+focused.height/2,2);await expect(board.locator('[data-whiteboard-focus]')).toHaveValue('frozen');
    await board.locator('[data-whiteboard-home]').click();await expect.poll(async()=>(await cameraView(page)).width).toBe(2200);const original=await cameraView(page);
    await page.setViewportSize({width:800,height:1100});await expect.poll(async()=>(await cameraView(page)).height).not.toBe(original.height);const resized=await cameraView(page);
    expect(resized.width).toBe(original.width);expect(resized.x+resized.width/2).toBeCloseTo(original.x+original.width/2,2);expect(resized.y+resized.height/2).toBeCloseTo(original.y+original.height/2,2);
    await page.setViewportSize({width:1600,height:400});await board.getByRole('button',{name:'Fit board',exact:true}).click();await expect.poll(async()=>(await cameraView(page)).width).toBeGreaterThan(6400);const fit=await cameraView(page);
    await board.getByRole('button',{name:'Zoom in whiteboard',exact:true}).click();await expect.poll(async()=>(await cameraView(page)).width).toBeCloseTo(fit.width*.8,2);
    const prior=await cameraView(page);await page.setViewportSize({width:1200,height:900});await expect.poll(async()=>(await cameraView(page)).height).not.toBe(prior.height);expect((await cameraView(page)).width).toBeCloseTo(prior.width,2);
    await jumpLevel(page,'internals');await expect.poll(async()=>(await cameraView(page)).width).toBe(550);await board.getByRole('button',{name:'Zoom in whiteboard',exact:true}).click();await expect.poll(async()=>(await cameraView(page)).width).toBe(440);await expect(board).toHaveAttribute('data-abstraction-depth','3');
    expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
});

test('abstraction projection reverses replacements, clamps maps and keeps persistent instances',async({page,sagaRepositories:saga,browserEvents})=>{
  test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'no-preference'});
  try{
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);await followZoom(page);
    const board=page.locator('[data-whiteboard-view]'),svg=board.locator('[data-whiteboard-viewport] > svg');
    const node=(path:string)=>svg.locator('[data-instance-path="'+path+'"]');
    await node('identity').evaluate(n=>n.setAttribute('data-retained','yes'));
    for(const id of ['landscape','systems','services','internals','services','systems','landscape']){
      await jumpLevel(page,id);await expect(board).toHaveAttribute('data-abstraction-level',id);
      await expect(node('checkout-summary')).toHaveAttribute('opacity',id==='landscape'?'1':'0');
      await expect(node('mapped')).toHaveAttribute('opacity',id==='landscape'?'0':'1');
      await expect(node('mapped/rich-detail')).toHaveAttribute('opacity',['services','internals'].includes(id)?'1':'0');
      await expect(node('detail-policy')).toHaveAttribute('opacity',['services','internals'].includes(id)?'1':'0');
      await expect(node('identity')).toHaveAttribute('opacity','1');await expect(node('identity')).toHaveAttribute('data-retained','yes');
      await expect(node('frozen/rich-detail')).toHaveAttribute('opacity','1');
    }
    // Delivered wheel deltas can be quantized by the browser. Cross slightly
    // beyond the boundary; shared Go/JS vectors separately cover the exact tie.
    await jumpLevel(page,'systems');await expect(board).toHaveAttribute('data-abstraction-level','systems');
    const rect=(await board.locator('[data-whiteboard-viewport]').boundingBox())!;
    await page.mouse.move(rect.x+rect.width*.3,rect.y+rect.height*.2);await page.keyboard.down('Control');await page.mouse.wheel(0,-Math.log(2)*.505/.002);await page.keyboard.up('Control');
    await expect.poll(async()=>Number(await node('mapped/rich-detail').getAttribute('opacity'))).toBeGreaterThan(.5);
    const outgoing=Number(await node('mapped/child-summary').getAttribute('opacity')),incoming=Number(await node('mapped/rich-detail').getAttribute('opacity'));
    expect(outgoing).toBeGreaterThan(.45);expect(incoming).toBeLessThan(.55);expect(outgoing+incoming).toBeCloseTo(1,4);
    expect(Number(await node('detail-policy').getAttribute('opacity'))).toBeCloseTo(incoming,4);
    await expect(node('mapped/rich-detail')).toHaveAttribute('data-abstraction-interactive','true');await expect(node('mapped/child-summary')).toHaveAttribute('data-abstraction-interactive','false');
    await page.emulateMedia({reducedMotion:'reduce'});await expect(node('mapped/child-summary')).toHaveAttribute('opacity','0');await expect(node('mapped/rich-detail')).toHaveAttribute('opacity','1');
    await expect(svg.locator('[data-frame-overview],[data-connection-overview]')).toHaveCount(0);
    expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
});

test('abstraction camera gesture fallback chooses one stream when gesture and wheel events overlap',async({page,sagaRepositories:saga})=>{
  test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);
  await page.addInitScript(()=>Object.defineProperty(window,'ongesturestart',{value:null,configurable:true}));
  try{
    for(const wheelFirst of [false,true]){
      await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.one);await waitForSettledSaga(page);await followZoom(page);await expect.poll(async()=>(await cameraView(page)).width).toBe(1400);
      await page.locator('[data-whiteboard-viewport]').evaluate(async(node,wheelFirst)=>{
        const rect=node.getBoundingClientRect();const fire=(type:string,scale:number)=>{const e=new Event(type,{bubbles:true,cancelable:true});Object.defineProperties(e,{scale:{value:scale},clientX:{value:rect.x+rect.width/2},clientY:{value:rect.y+rect.height/2}});node.dispatchEvent(e)};
        fire('gesturestart',1);fire('gesturechange',2);
        const wheel=()=>node.dispatchEvent(new WheelEvent('wheel',{bubbles:true,cancelable:true,ctrlKey:true,deltaY:-100,clientX:rect.x+rect.width/2,clientY:rect.y+rect.height/2}));
        if(wheelFirst)wheel();await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));if(!wheelFirst)wheel();fire('gestureend',2);
      },wheelFirst);
      await expect.poll(async()=>(await cameraView(page)).width).toBeCloseTo(1400*(wheelFirst?Math.exp(-.2):.5),2);
    }
  }finally{await stopSagaServer(server)}
});

test('abstraction never shows a level-membership card; semantic instances stay keyboard-selectable',async({page,sagaRepositories:saga,browserEvents},testInfo)=>{
  test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);
  await page.emulateMedia({reducedMotion:'reduce'});
  try{
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);
    const board=page.locator('[data-whiteboard-view]'),svg=board.locator('[data-whiteboard-viewport] > svg');
    const node=(path:string)=>svg.locator('[data-instance-path="'+path+'"]'),card=page.locator('[data-abstraction-membership-info],.diagram-level-membership');
    await node('plain').hover();await expect(card).toHaveCount(0);
    await expect(node('plain')).toHaveAttribute('tabindex','0');await expect(node('plain')).toHaveAttribute('data-whiteboard-selectable','true');
    await node('plain').focus();await expect(card).toHaveCount(0);await expect(node('plain')).not.toHaveAttribute('aria-describedby');
    await jumpLevel(page,'services');await expect(board).toHaveAttribute('data-abstraction-level','services');
    for(const path of ['mapped/rich-detail','frozen/rich-detail','detail-policy','frozen','context']){await node(path).focus();await expect(card).toHaveCount(0);}
    await node('plain').dispatchEvent('pointerdown',{pointerType:'touch',button:0});await node('plain').dispatchEvent('pointerup',{pointerType:'touch',button:0});await node('plain').dispatchEvent('click');await expect(card).toHaveCount(0);
    await page.screenshot({path:testInfo.outputPath('no-membership-card.png')});
    expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
});

test('abstraction level follows zoom until the reader changes it by hand',async({page,sagaRepositories:saga,browserEvents})=>{
  test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);
  await page.emulateMedia({reducedMotion:'reduce'});
  try{
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);
    const board=page.locator('[data-whiteboard-view]'),viewport=board.locator('[data-whiteboard-viewport]'),gauge=board.locator('[data-abstraction-gauge]'),follow=gauge.locator('[data-abstraction-lock]');
    const opening=await board.getAttribute('data-abstraction-level');
    await expect(follow).toHaveText('Following zoom');await expect(follow).toHaveAttribute('aria-pressed','true');await expect(board).toHaveAttribute('data-abstraction-locked','false');
    const zoomIn=async()=>{const r=(await viewport.boundingBox())!;await page.mouse.move(r.x+r.width/2,r.y+r.height/2);await page.keyboard.down('Control');await page.mouse.wheel(0,-600);await page.keyboard.up('Control')};
    // Following: zooming in reaches a more concrete level.
    await zoomIn();await expect(board).not.toHaveAttribute('data-abstraction-level',opening as string);
    await board.locator('[data-whiteboard-home]').click();await expect(board).toHaveAttribute('data-abstraction-level',opening as string);
    // Changing the level by hand stops following; zoom then only changes scale.
    await viewport.focus();await page.keyboard.press(']');await expect(board).not.toHaveAttribute('data-abstraction-level',opening as string);
    await expect(follow).toHaveText('Follow zoom');await expect(follow).toHaveAttribute('aria-pressed','false');
    const stepped=await board.getAttribute('data-abstraction-level');
    const before=await cameraView(page);await zoomIn();await expect.poll(async()=>(await cameraView(page)).width).toBeLessThan(before.width/2);
    await expect(board).toHaveAttribute('data-abstraction-level',stepped as string);
    await viewport.focus();await page.keyboard.press('[');await expect(board).toHaveAttribute('data-abstraction-level',opening as string);
    const r=(await viewport.boundingBox())!;await page.mouse.move(r.x+r.width/2,r.y+r.height/2);await page.keyboard.down('Alt');await page.mouse.wheel(0,-120);await page.keyboard.up('Alt');
    await expect(board).toHaveAttribute('data-abstraction-level',stepped as string);
    await page.keyboard.press('l');await expect(follow).toHaveAttribute('aria-pressed','true');await expect(board).toHaveAttribute('data-abstraction-locked','false');
    await expect(gauge.locator('[data-abstraction-tick]')).toHaveCount(4);
    expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
});

test('abstraction gauge marks every level and separate named navigation follows the camera in light, dark and narrow views',async({page,sagaRepositories:saga,browserEvents},testInfo)=>{
  test.setTimeout(120_000);const fixture=authorAbstractionFixture(saga);
  fixture.boards.many.abstraction.levels[2].name='Services & delivery interfaces';
  const renamed=join(saga.sourceRepo,'renamed-board.json');writeFileSync(renamed,JSON.stringify(fixture.boards.many));
  fixture.run('whiteboard','publish','--id',abstractionBoardIDs.many,'--name','Renamed level fixture','--from',renamed,'--repo',saga.sourceRepo,saga.sagaRoot);
  const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'reduce'});
  try{
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.ordinary);await waitForSettledSaga(page);await followZoom(page);await expect(page.locator('[data-abstraction-gauge]')).toHaveCount(0);
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);await followZoom(page);
    const board=page.locator('[data-whiteboard-view]'),gauge=board.locator('[data-abstraction-gauge]'),meter=gauge.getByRole('meter'),nav=board.locator('[data-abstraction-level-request]');
    await expect(meter).toHaveAttribute('aria-valuenow','1');await expect(meter).toHaveAttribute('aria-valuemax','3');await expect(gauge).toContainText('abstract');await expect(gauge).toContainText('concrete');
    await expect(gauge.locator('select,input,a,[role="slider"]')).toHaveCount(0);await expect(gauge.locator('[data-abstraction-tick]')).toHaveCount(4);
    await expect(gauge.locator('[data-abstraction-tick="services"]')).toHaveAttribute('data-level-name','Services & delivery interfaces');await expect(gauge.getByRole('button',{name:'Following zoom'})).toHaveAttribute('aria-pressed','true');
    await expect(gauge.locator('[data-abstraction-level-name]')).toHaveText('Systems');await expect(nav).toHaveValue('systems');
    await board.locator('[data-whiteboard-focus]').selectOption('frozen');const focused=await cameraView(page);
    await nav.selectOption('services');await expect(meter).toHaveAttribute('aria-valuenow','2');await expect(meter).toHaveAttribute('aria-valuetext','Services & delivery interfaces');
    await expect(board.locator('[data-whiteboard-focus]')).toHaveValue('frozen');const jumped=await cameraView(page);
    expect(jumped.width).toBe(1100);expect(jumped.x+jumped.width/2).toBeCloseTo(focused.x+focused.width/2,2);expect(jumped.y+jumped.height/2).toBeCloseTo(focused.y+focused.height/2,2);
    const rect=(await gauge.boundingBox())!;await page.mouse.move(rect.x+rect.width/2,rect.y+rect.height/2);await page.keyboard.down('Control');await page.mouse.wheel(0,-80);await page.keyboard.up('Control');
    await expect.poll(async()=>Number(await meter.getAttribute('aria-valuenow'))).toBeGreaterThan(2);await expect(nav).toHaveValue('services');
    await board.locator('[data-whiteboard-home]').click();await expect(meter).toHaveAttribute('aria-valuenow','1');await board.locator('[data-whiteboard-fit]').click();await expect.poll(async()=>Number(await meter.getAttribute('aria-valuenow'))).toBeLessThan(1);await expect(meter).toHaveAttribute('aria-valuetext','Landscape');
    await nav.selectOption('services');await page.screenshot({path:testInfo.outputPath('gauge-light.png')});
    await page.setViewportSize({width:480,height:800});await page.emulateMedia({colorScheme:'dark'});
    await expect(gauge.locator('[data-abstraction-level-name]')).toHaveText('Services & delivery interfaces');
    await expect.poll(async()=>{const b=(await gauge.boundingBox())!;return b.x>=0&&b.x+b.width<=480&&b.y+b.height<=800}).toBe(true);
    const source=(await board.locator('.whiteboard-sources').boundingBox())!, toolbar=(await board.locator('[data-whiteboard-toolbar]').boundingBox())!;
    expect(source.y+source.height).toBeLessThanOrEqual(toolbar.y);
    await page.screenshot({path:testInfo.outputPath('gauge-narrow-dark.png')});
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.one);await waitForSettledSaga(page);await followZoom(page);
    const sole=page.locator('[data-abstraction-gauge]');await expect(sole).toContainText('One level');await expect(sole.locator('[data-abstraction-marker],[role="meter"]')).toHaveCount(0);
    await page.getByRole('button',{name:'Zoom in whiteboard',exact:true}).click();await expect.poll(async()=>(await cameraView(page)).width).toBe(1120);
    await page.locator('[data-abstraction-level-go]').click();await expect.poll(async()=>(await cameraView(page)).width).toBe(1400);
    expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
});

test('abstraction interaction transfers focus at the midpoint, announces each level once and retains persistent iframe state',async({page,sagaRepositories:saga,browserEvents})=>{
  test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'no-preference'});
  try{
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);await followZoom(page);
    const board=page.locator('[data-whiteboard-view]'),viewport=board.locator('[data-whiteboard-viewport]'),svg=viewport.locator(':scope > svg');
    const node=(path:string)=>svg.locator('[data-instance-path="'+path+'"]'),status=board.locator('[data-abstraction-announcement]');
    await expect(node('mapped/rich-detail')).toHaveAttribute('inert','');await expect(node('mapped/rich-detail')).toHaveAttribute('tabindex','-1');
    // Focus must start on the outgoing representation to exercise its transfer.
    await node('mapped/child-summary').focus();await expect(node('mapped/child-summary')).toBeFocused();
    await status.evaluate(n=>{(window as any).levelAnnouncements=[];new MutationObserver(()=>{(window as any).levelAnnouncements.push(n.textContent)}).observe(n,{childList:true,subtree:true,characterData:true})});
    const wheelToDepth=async(delta:number)=>{const r=(await viewport.boundingBox())!;await page.mouse.move(r.x+r.width*.45,r.y+r.height*.3);await page.keyboard.down('Control');await page.mouse.wheel(0,-Math.log(2)*delta/.002);await page.keyboard.up('Control')};
    await wheelToDepth(.505);await expect(node('mapped/rich-detail')).toHaveAttribute('data-abstraction-interactive','true');await expect(node('mapped/child-summary')).toHaveAttribute('inert','');await expect(viewport).toBeFocused();
    await expect(node('mapped/child-summary')).toHaveAttribute('tabindex','-1');await expect(node('mapped/rich-detail')).toHaveAttribute('tabindex','0');await expect(status).toHaveText('Level: Services');
    await node('mapped/child-summary').dispatchEvent('click');await expect(page.locator('[data-abstraction-membership-info]')).toHaveCount(0);
    await wheelToDepth(.03);await expect.poll(async()=>Number(await board.getAttribute('data-abstraction-depth'))).toBeGreaterThan(1.52);
    expect(await page.evaluate(()=>(window as any).levelAnnouncements)).toEqual(['Level: Services']);
    await page.emulateMedia({reducedMotion:'reduce'});await expect(node('mapped/child-summary')).toHaveAttribute('opacity','0');await expect(node('mapped/rich-detail')).toHaveAttribute('opacity','1');
    await board.locator('[data-whiteboard-focus]').selectOption('counter');
    const panel=board.locator('[data-whiteboard-prototype="counter"]'),counter=panel.frameLocator('iframe');await expect(panel.locator('iframe')).toHaveCount(1);
    await panel.locator('[data-prototype-focus]').click();await expect(viewport).toBeFocused();
    await counter.getByRole('button',{name:'Count: 0'}).click();await expect(counter.getByRole('button')).toHaveText('Count: 1');const original=await panel.locator('iframe').elementHandle();
    for(const id of ['services','internals','systems','landscape','systems','internals','systems']){
      await jumpLevel(page,id);await expect(board).toHaveAttribute('data-abstraction-level',id);await expect(panel.locator('iframe')).toHaveCount(1);expect(await original!.evaluate(n=>n.isConnected)).toBe(true);await expect(counter.getByRole('button')).toHaveText('Count: 1');
    }
    const before=await cameraView(page);await counter.locator('body').hover();await page.mouse.wheel(0,-80);expect(await cameraView(page)).toEqual(before);
    const navigation=board.locator('[data-prototype-navigation]');await navigation.click();await expect(panel.locator('iframe')).toHaveAttribute('inert','');
    const surface=(await panel.locator('[data-prototype-body]').boundingBox())!;await page.mouse.move(surface.x+surface.width/2,surface.y+surface.height/2);await page.keyboard.down('Control');await page.mouse.wheel(0,-50);await page.keyboard.up('Control');await expect.poll(async()=>(await cameraView(page)).width).toBeLessThan(before.width);
    expect(await original!.evaluate(n=>n.isConnected)).toBe(true);await navigation.click();await expect(panel.locator('iframe')).not.toHaveAttribute('inert','');await expect(counter.getByRole('button')).toHaveText('Count: 1');
    await expectNoSeriousAccessibilityViolations(page,'[data-whiteboard-view]');
    expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
});

test('abstraction prototype source gates preserve positive-opacity sessions and release inactive appearances',async({page,sagaRepositories:saga,browserEvents})=>{
  test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'reduce'});
  try{
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);await followZoom(page);
    const board=page.locator('[data-whiteboard-view]'),mapped=board.locator('[data-whiteboard-prototype="mapped/child-counter"]');
    await expect(mapped).toBeHidden();await expect(mapped.locator('iframe')).toHaveCount(0);
    await board.locator('[data-whiteboard-focus]').selectOption('mapped');await jumpLevel(page,'services');await expect(mapped.locator('iframe')).toHaveCount(1);
    const counter=mapped.frameLocator('iframe');await counter.getByRole('button',{name:'Count: 0'}).click();await expect(counter.getByRole('button')).toHaveText('Count: 1');const original=await mapped.locator('iframe').elementHandle();
    await jumpLevel(page,'internals');await expect(board).toHaveAttribute('data-abstraction-level','internals');expect(await original!.evaluate(n=>n.isConnected)).toBe(true);await expect(counter.getByRole('button')).toHaveText('Count: 1');
    await jumpLevel(page,'services');await page.emulateMedia({reducedMotion:'no-preference'});
    // Fade toward Systems without reaching zero opacity. The outgoing iframe
    // remains mounted but loses all input ownership after the midpoint.
    const viewport=board.locator('[data-whiteboard-viewport]'),r=(await viewport.boundingBox())!;await counter.getByRole('button').focus();
    await page.mouse.move(r.x+r.width*.1,r.y+r.height*.4);await page.keyboard.down('Control');await page.mouse.wheel(0,Math.log(2)*.6/.002);await page.keyboard.up('Control');
    await expect(mapped).toHaveAttribute('inert','');await expect(viewport).toBeFocused();expect(await original!.evaluate(n=>n.isConnected)).toBe(true);await expect.poll(async()=>Number(await mapped.evaluate(n=>getComputedStyle(n).opacity))).toBeGreaterThan(0);
    const navigation=board.locator('[data-prototype-navigation]');await navigation.click();await navigation.click();await expect(mapped.locator('iframe')).toHaveAttribute('inert','');
    await jumpLevel(page,'services');await expect(mapped).not.toHaveAttribute('inert','');await expect(counter.getByRole('button')).toHaveText('Count: 1');
    await counter.getByRole('button').focus();await jumpLevel(page,'landscape');await expect(mapped).toBeHidden();await expect(mapped.locator('iframe')).toHaveCount(0);await expect(viewport).toBeFocused();expect(await original!.evaluate(n=>n.isConnected)).toBe(false);
    expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
});

test('abstraction scene preserves world regions and static exports agree with reader anchors without resurrecting inactive paint',async({page,sagaRepositories:saga,browserEvents},testInfo)=>{
 test.setTimeout(120_000);const fixture=authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'reduce'});
 try{
  await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);await followZoom(page);
  const board=page.locator('[data-whiteboard-view]'),svg=board.locator('[data-whiteboard-viewport] > svg');
  const worldBox=async(path:string)=>svg.locator('[data-instance-path="'+path+'"]').evaluate((node:SVGGraphicsElement)=>{
   const root=node.closest('[data-whiteboard-viewport]')!.querySelector(':scope > svg') as SVGSVGElement;
   const b=node.getBBox(),m=root.getScreenCTM()!.inverse().multiply(node.getScreenCTM()!);const p=new DOMPoint(b.x,b.y).matrixTransform(m),q=new DOMPoint(b.x+b.width,b.y+b.height).matrixTransform(m);
   return {x:p.x,y:p.y,width:q.x-p.x,height:q.y-p.y};
  });
  const summary=await worldBox('checkout-summary'),identity=await worldBox('identity');
  const original=await svg.locator('[data-instance-path="identity"]').elementHandle();
  for(const level of ['landscape','systems','services','internals','services','systems','landscape']){
   await jumpLevel(page,level);await expect(board).toHaveAttribute('data-abstraction-level',level);
   const frame=await worldBox('mapped');for(const key of ['x','y','width','height'] as const)expect(frame[key]).toBeCloseTo(summary[key],2);
   const persisted=await worldBox('identity');for(const key of ['x','y','width','height'] as const)expect(persisted[key]).toBeCloseTo(identity[key],2);
   expect(await original!.evaluate(n=>n.isConnected)).toBe(true);
   if(['services','internals'].includes(level)){
    const child=await worldBox('mapped/rich-detail');expect(child.x).toBeGreaterThanOrEqual(summary.x-.01);expect(child.y).toBeGreaterThanOrEqual(summary.y-.01);expect(child.x+child.width).toBeLessThanOrEqual(summary.x+summary.width+.01);expect(child.y+child.height).toBeLessThanOrEqual(summary.y+summary.height+.01);
   }
   const file=join(saga.root,'anchor-'+level+'.svg');fixture.run('whiteboard','export','--id',abstractionBoardIDs.many,'--level',level,'--output',file,saga.sagaRoot);
   const staticRows=await page.evaluate(source=>Array.from(new DOMParser().parseFromString(source,'image/svg+xml').querySelectorAll('[data-abstraction-representation]')).map(n=>({path:n.getAttribute('data-abstraction-representation'),from:n.getAttribute('data-from'),to:n.getAttribute('data-to')})).sort((a,b)=>a.path!.localeCompare(b.path!)),readFileSync(file,'utf8'));
   const liveRows=await svg.locator('[data-abstraction-representation]').evaluateAll(nodes=>nodes.filter(n=>Number(n.getAttribute('opacity'))>0).map(n=>({path:n.getAttribute('data-abstraction-representation'),from:n.getAttribute('data-from'),to:n.getAttribute('data-to')})).sort((a,b)=>a.path!.localeCompare(b.path!)));
   expect(staticRows).toEqual(liveRows);
   if(level==='services'){
    await board.locator('[data-whiteboard-fields]').click();await expect(svg.locator('[data-instance-path="checkout-summary"]')).toHaveAttribute('opacity','0');await expect(svg.locator('[data-instance-path="overview-policy"]')).toHaveAttribute('opacity','0');
    await expect(svg.locator('[data-instance-path="identity"] [data-field="id"]')).toBeVisible();
   }
  }
  await page.emulateMedia({colorScheme:'dark'});await page.screenshot({path:testInfo.outputPath('scene-dark.png')});
  const stored=JSON.parse(readFileSync(join(saga.sagaRoot,'___whiteboards',abstractionBoardIDs.many,'current.json'),'utf8'));expect(stored.content.document.abstraction.initial_level).toBe('systems');
  expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
 }finally{await stopSagaServer(server)}
});

test('abstraction hover never reveals hidden connections or inspects hidden representations',async({page,sagaRepositories:saga,browserEvents})=>{
 test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'reduce'});
 try{
  await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);await followZoom(page);
  const board=page.locator('[data-whiteboard-view]'),svg=board.locator('[data-whiteboard-viewport] > svg');
  const node=(path:string)=>svg.locator('[data-instance-path="'+path+'"]');
  const opacity=(path:string)=>node(path).evaluate(n=>Number(getComputedStyle(n).opacity));
  await expect(board).toHaveAttribute('data-abstraction-level','systems');
  for(const path of ['overview-policy','detail-policy'])await expect(node(path)).toHaveAttribute('opacity','0');
  // A real pointer over a visible persistent node previously gave every hidden
  // edge CSS opacity .07, overriding its projected zero SVG opacity.
  await node('plain').hover();await expect(node('plain-edge')).toHaveAttribute('data-diagram-trace','active');
  for(const path of ['overview-policy','detail-policy']){
   await expect.poll(()=>opacity(path)).toBe(0);await expect(node(path)).not.toHaveAttribute('data-diagram-trace');
  }
  // Keyboard inspection of their persistent endpoint must not resurrect them.
  await node('identity').focus();
  for(const path of ['overview-policy','detail-policy'])await expect.poll(()=>opacity(path)).toBe(0);
  // Synthetic stale clicks are rejected as well as ordinary hit testing.
  for(const path of ['checkout-summary','mapped/rich-detail','mapped/nested/leaf-record','detail-policy']){
   await node(path).dispatchEvent('pointerover',{pointerType:'mouse'});await node(path).dispatchEvent('click');
   await expect(node(path)).not.toHaveClass(/diagram-interaction-active/);await expect(node(path)).not.toHaveAttribute('aria-describedby');
  }
  await expect(page.locator('.diff-drawer.open')).toHaveCount(0);
  await jumpLevel(page,'services');await expect(node('detail-policy')).toHaveAttribute('opacity','1');await node('identity').focus();
  await expect(node('detail-policy')).toHaveAttribute('data-diagram-trace','active');await expect.poll(()=>opacity('detail-policy')).toBe(1);await expect.poll(()=>opacity('overview-policy')).toBe(0);
  // A trace must multiply the semantic fade, never raise a half-visible edge to
  // full opacity. Use a camera event so the focus remains on the canvas.
  await page.emulateMedia({reducedMotion:'no-preference'});
  const viewport=board.locator('[data-whiteboard-viewport]'),r=(await viewport.boundingBox())!;
  await page.mouse.move(r.x+r.width*.1,r.y+r.height*.4);await page.keyboard.down('Control');await page.mouse.wheel(0,Math.log(2)*.4/.002);await page.keyboard.up('Control');
  await expect.poll(async()=>Number(await node('detail-policy').getAttribute('opacity'))).toBeLessThan(.99);await node('identity').focus();
  const projected=Number(await node('detail-policy').getAttribute('opacity'));expect(projected).toBeGreaterThan(0);expect(projected).toBeLessThan(1);
  await expect.poll(()=>opacity('detail-policy')).toBeCloseTo(projected,3);
  await node('plain').focus();await expect(node('detail-policy')).toHaveAttribute('data-diagram-trace','muted');
  await expect.poll(()=>opacity('detail-policy')).toBeCloseTo(projected*.07,3);
  await page.emulateMedia({reducedMotion:'reduce'});await jumpLevel(page,'landscape');await expect(node('mapped')).toHaveAttribute('opacity','0');
  const focus=board.locator('[data-whiteboard-focus]'),selected=await focus.inputValue();
  await node('mapped').dispatchEvent('click');await expect(focus).toHaveValue(selected);
  expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
 }finally{await stopSagaServer(server)}
});
