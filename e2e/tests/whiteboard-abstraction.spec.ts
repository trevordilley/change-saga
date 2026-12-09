import { cpSync, existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { test, expect, waitForSettledSaga } from "../support/test.js";
import { authorAbstractionFixture, abstractionBoardIDs } from "../support/abstraction-fixture.js";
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
      await waitForSettledSaga(page);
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
      await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs[key]);await waitForSettledSaga(page);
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
    await page.goto(server.baseURL+'/technical/whiteboards/abstraction-no-opening');await waitForSettledSaga(page);
    await expect.poll(async()=>(await cameraView(page)).width).toBe(1600);await page.getByRole('button',{name:'Zoom in whiteboard',exact:true}).click();await expect.poll(async()=>(await cameraView(page)).width).toBe(1280);
    await page.locator('[data-whiteboard-home]').click();await expect.poll(async()=>(await cameraView(page)).width).toBe(1600);
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);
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
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);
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
    // Cross the midpoint through real wheel delivery (deltaY is float32 in Chromium).
    // Pure domain vectors separately cover the exact tie.
    await jumpLevel(page,'systems');await expect(board).toHaveAttribute('data-abstraction-level','systems');
    const rect=(await board.locator('[data-whiteboard-viewport]').boundingBox())!;
    await page.mouse.move(rect.x+rect.width*.3,rect.y+rect.height*.2);await page.keyboard.down('Control');await page.mouse.wheel(0,-Math.log(2)*.50001/.002);await page.keyboard.up('Control');
    await expect.poll(async()=>Number(await node('mapped/child-summary').getAttribute('opacity'))).toBeCloseTo(.5,3);
    await expect.poll(async()=>Number(await node('mapped/rich-detail').getAttribute('opacity'))).toBeCloseTo(.5,3);
    await expect.poll(async()=>Number(await node('detail-policy').getAttribute('opacity'))).toBeCloseTo(.5,3);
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
      await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.one);await waitForSettledSaga(page);await expect.poll(async()=>(await cameraView(page)).width).toBe(1400);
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

test('abstraction membership reaches plain, repeated, mapped and endpoint-limited instances through native affordances',async({page,sagaRepositories:saga,browserEvents},testInfo)=>{
  test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);
  await page.emulateMedia({reducedMotion:'reduce'});
  try{
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);
    const board=page.locator('[data-whiteboard-view]'),svg=board.locator('[data-whiteboard-viewport] > svg');
    const node=(path:string)=>svg.locator('[data-instance-path="'+path+'"]'),info=page.locator('[data-abstraction-membership-info]');
    await node('plain').hover();await expect(info).toContainText('Authored levels: Landscape, Systems, Services, Internals.');
    await page.screenshot({path:testInfo.outputPath('plain-element-membership.png')});
    await expect(node('plain')).toHaveClass(/diagram-interaction/);await expect(node('plain')).not.toHaveAttribute('data-documentation-target');
    await expect(page.locator('[data-diagram-affordance] [data-documentation-target]')).toHaveCount(0);
    await jumpLevel(page,'services');await expect(board).toHaveAttribute('data-abstraction-level','services');
    await node('mapped/rich-detail').focus();await expect(info).toContainText('Authored levels: Child detail.');await expect(info).toContainText('Effective board levels: Services, Internals.');await expect(info).toContainText('follows its authored host mapping');
    await node('frozen/rich-detail').focus();await expect(info).toContainText('Source depth frozen at Child detail.');await expect(info).toContainText('Effective board levels: Landscape, Systems, Services, Internals.');
    await node('detail-policy').focus();await expect(info).toContainText('Effective board levels: Services, Internals.');await expect(info).toContainText('limited by both endpoints');
    await expect(node('detail-policy').locator('[data-diagram-hit]')).toHaveCount(1);
    await node('frozen').focus();await expect(info).toContainText('Levels of abstraction');await expect(node('frozen')).toHaveAttribute('tabindex','0');
    await node('context').focus();await expect(page.locator('[data-diagram-affordance]')).toHaveAttribute('aria-label',/Unbounded context group/);await expect(info).toContainText('Levels of abstraction');
    await node('plain').dispatchEvent('pointerdown',{pointerType:'touch',button:0});await node('plain').dispatchEvent('pointerup',{pointerType:'touch',button:0});await node('plain').dispatchEvent('click');await expect(info).toContainText('Authored levels: Landscape, Systems, Services, Internals.');
    const view=await cameraView(page),viewport=board.locator('[data-whiteboard-viewport]'),rect=(await viewport.boundingBox())!;
    await page.mouse.move(rect.x+rect.width*.95,rect.y+rect.height*.6);await page.keyboard.down('Control');await page.mouse.wheel(0,-50);await page.keyboard.up('Control');await expect.poll(async()=>(await cameraView(page)).width).toBeLessThan(view.width);
    // Camera motion clears the transient strip; source pins and SVG instances survive.
    await expect(node('plain')).toHaveAttribute('data-instance-path','plain');
    await page.setViewportSize({width:480,height:800});await page.emulateMedia({colorScheme:'dark'});
    await page.locator('[data-whiteboard-viewport]').focus();await node('plain').focus();await expect(info).toContainText('Levels of abstraction');
    const box=(await page.locator('[data-diagram-affordance]').boundingBox())!;expect(box.x).toBeGreaterThanOrEqual(0);expect(box.x+box.width).toBeLessThanOrEqual(480);expect(box.y+box.height).toBeLessThanOrEqual(800);
    await page.screenshot({path:testInfo.outputPath('narrow-dark-membership.png')});
    expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
});

test('abstraction gauge is read-only and separate named navigation follows the camera in light, dark and narrow views',async({page,sagaRepositories:saga,browserEvents},testInfo)=>{
  test.setTimeout(120_000);const fixture=authorAbstractionFixture(saga);
  fixture.boards.many.abstraction.levels[2].name='Services & delivery interfaces';
  const renamed=join(saga.sourceRepo,'renamed-board.json');writeFileSync(renamed,JSON.stringify(fixture.boards.many));
  fixture.run('whiteboard','publish','--id',abstractionBoardIDs.many,'--name','Renamed level fixture','--from',renamed,'--repo',saga.sourceRepo,saga.sagaRoot);
  const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'reduce'});
  try{
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.ordinary);await waitForSettledSaga(page);await expect(page.locator('[data-abstraction-gauge]')).toHaveCount(0);
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.many);await waitForSettledSaga(page);
    const board=page.locator('[data-whiteboard-view]'),gauge=board.locator('[data-abstraction-gauge]'),meter=gauge.getByRole('meter'),nav=board.locator('[data-abstraction-level-request]');
    await expect(meter).toHaveAttribute('aria-valuenow','1');await expect(meter).toHaveAttribute('aria-valuemax','3');await expect(gauge).toContainText('abstract');await expect(gauge).toContainText('concrete');
    await expect(gauge.locator('button,select,input,[tabindex],a,[role="slider"]')).toHaveCount(0);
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
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs.one);await waitForSettledSaga(page);
    const sole=page.locator('[data-abstraction-gauge]');await expect(sole).toContainText('One level');await expect(sole.locator('[data-abstraction-marker],[role="meter"]')).toHaveCount(0);
    await page.getByRole('button',{name:'Zoom in whiteboard',exact:true}).click();await expect.poll(async()=>(await cameraView(page)).width).toBe(1120);
    await page.locator('[data-abstraction-level-go]').click();await expect.poll(async()=>(await cameraView(page)).width).toBe(1400);
    expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
});
