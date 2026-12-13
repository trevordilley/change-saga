import {expect,test,waitForSettledSaga} from '../support/test.js';
import {authorAbstractionFixture,abstractionBoardIDs,followZoom} from '../support/abstraction-fixture.js';
import {startSagaServer,stopSagaServer,runCLI,type SagaRepositories} from '../support/fixture-builder.js';
import {writeFileSync} from 'node:fs';
import {join} from 'node:path';

const camera=async(page:import('@playwright/test').Page)=>page.locator('[data-whiteboard-viewport] > svg').evaluate((svg:SVGSVGElement)=>{
 const v=svg.viewBox.baseVal;return {x:v.x,y:v.y,width:v.width,height:v.height};
});
for(const aspect of [{name:'wide',width:1600,height:700},{name:'tall',width:940,height:1100}]){
 test('abstraction navigation matrix '+aspect.name,async({page,sagaRepositories:saga,browserEvents})=>{
  test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);
  await page.setViewportSize(aspect);await page.emulateMedia({reducedMotion:'reduce'});
  try{
   for(const key of ['ordinary','one','many'] as const){
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs[key]);await waitForSettledSaga(page);await followZoom(page);
    const board=page.locator('[data-whiteboard-view]'),viewport=board.locator('[data-whiteboard-viewport]');
    await expect(board).toHaveAttribute('data-whiteboard-ready','true');
    const limits=async()=>board.evaluate(board=>{
     const rect=board.querySelector('[data-whiteboard-viewport]')!.getBoundingClientRect(),heading=board.querySelector('.whiteboard-description > summary')!.getBoundingClientRect();
     const toolbar=board.querySelector('[data-whiteboard-toolbar]')!.getBoundingClientRect(),gauge=board.querySelector('[data-abstraction-gauge]')?.getBoundingClientRect();
     return {width:rect.width,height:rect.height,left:20,right:gauge?gauge.width+40:20,top:Math.max(20,heading.bottom-rect.top+24),bottom:Math.max(20,rect.bottom-toolbar.top+20)};
    });
    if(key!=='ordinary'){
     await expect.poll(async()=>(await camera(page)).width).toBe(key==='one'?1400:2200);
     const v=await camera(page),r=await limits(),cx=key==='one'?750:1400,cy=key==='one'?525:950;
     expect(v.x+v.width*(r.left+r.width-r.right)/2/r.width).toBeCloseTo(cx,2);expect(v.y+v.height*(r.top+r.height-r.bottom)/2/r.height).toBeCloseTo(cy,2);
     await expect(board).toHaveAttribute('data-abstraction-depth',key==='one'?'0':'1');
    }
    const paints=()=>board.locator('[data-abstraction-representation]').evaluateAll(nodes=>nodes.map(n=>[n.getAttribute('data-abstraction-representation'),n.getAttribute('opacity')]));
    const sole=key==='one'?await paints():null;
    // Resize at Home preserves world zoom/center on all three document classes.
    const home=await camera(page);await page.setViewportSize({width:aspect.width+110,height:aspect.height-100});await expect.poll(async()=>(await camera(page)).height).not.toBe(home.height);
    const resized=await camera(page);expect(resized.width).toBeCloseTo(home.width,2);expect(resized.x+resized.width/2).toBeCloseTo(home.x+home.width/2,2);expect(resized.y+resized.height/2).toBeCloseTo(home.y+home.height/2,2);
    const w=key==='many'?3200:1600,h=key==='many'?2000:key==='one'?1100:1000;
    await board.locator('[data-whiteboard-fit]').click();
    await expect.poll(async()=>{const v=await camera(page),r=await limits();return v.width/Math.max(w*r.width/(r.width-r.left-r.right),h*r.width/(r.height-r.top-r.bottom))}).toBeCloseTo(1,5);
    const fitted=await camera(page),insets=await limits();
    expect(fitted.x+fitted.width*insets.left/insets.width).toBeLessThanOrEqual(.01);expect(fitted.x+fitted.width*(insets.width-insets.right)/insets.width).toBeGreaterThanOrEqual(w-.01);
    expect(fitted.y+fitted.height*insets.top/insets.height).toBeLessThanOrEqual(.01);expect(fitted.y+fitted.height*(insets.height-insets.bottom)/insets.height).toBeGreaterThanOrEqual(h-.01);
    await page.setViewportSize(aspect);await expect.poll(async()=>(await camera(page)).height).not.toBe(fitted.height);const afterFitResize=await camera(page);expect(afterFitResize.width).toBeCloseTo(fitted.width,2);
    expect(afterFitResize.x+afterFitResize.width/2).toBeCloseTo(fitted.x+fitted.width/2,2);expect(afterFitResize.y+afterFitResize.height/2).toBeCloseTo(fitted.y+fitted.height/2,2);
    await viewport.focus();await page.keyboard.press('+');await expect.poll(async()=>(await camera(page)).width).toBeCloseTo(fitted.width*.8,2);
    const prior=await camera(page),r=(await viewport.boundingBox())!;
    const point=await viewport.evaluate(node=>{const r=node.getBoundingClientRect();for(const [ax,ay] of [[.1,.3],[.8,.5],[.5,.3],[.05,.7]]){const hit=document.elementFromPoint(r.x+r.width*ax,r.y+r.height*ay);if(hit?.closest('[data-whiteboard-viewport]')&&!hit.closest('.whiteboard-prototype'))return {ax,ay}}throw new Error('No non-embedded canvas point')});
    const {ax,ay}=point;await page.mouse.move(r.x+r.width*ax,r.y+r.height*ay);await page.keyboard.down('Control');await page.mouse.wheel(0,-90);await page.keyboard.up('Control');
    await expect.poll(async()=>(await camera(page)).width).toBeLessThan(prior.width);const zoomed=await camera(page);expect(zoomed.x+zoomed.width*ax).toBeCloseTo(prior.x+prior.width*ax,2);expect(zoomed.y+zoomed.height*ay).toBeCloseTo(prior.y+prior.height*ay,2);
    if(key==='one'){await expect(board).toHaveAttribute('data-abstraction-depth','0');expect(await paints()).toEqual(sole)}
    if(key==='many'){
     await board.locator('[data-whiteboard-focus]').selectOption('frozen');await expect(board.locator('[data-whiteboard-mode]')).toHaveText(/^Focus:/);const focused=await camera(page);await board.locator('[data-abstraction-level-request]').selectOption('internals');await expect.poll(async()=>(await camera(page)).width).toBe(550);
     const named=await camera(page);expect(named.x+named.width/2).toBeCloseTo(focused.x+focused.width/2,2);expect(named.y+named.height/2).toBeCloseTo(focused.y+focused.height/2,2);await expect(board.locator('[data-whiteboard-focus]')).toHaveValue('frozen');
     await board.getByRole('button',{name:'Zoom in whiteboard',exact:true}).click();await expect.poll(async()=>(await camera(page)).width).toBe(440);await expect(board).toHaveAttribute('data-abstraction-depth','3');await expect(board.locator('[data-abstraction-meter]')).toHaveAttribute('aria-valuetext','Internals');
    }
    await page.setViewportSize(aspect);
   }
   expect(browserEvents.filter(e=>e.startsWith('pageerror:'))).toEqual([]);
  }finally{await stopSagaServer(server)}
 });
}

function publishCameraBoard(saga:SagaRepositories,id:string,adopted=false,height=800){
 const doc={version:1,width:1000,height,...(adopted?{abstraction:{version:1,initial_level:'detail',levels:[{id:'overview',name:'Overview',zoom:1},{id:'detail',name:'Detail',zoom:2}]}}:{}),elements:[{id:'mark',kind:'node',shape:'rect',label:'Camera probe',x:100,y:100,width:300,height:200,style:'normal'}]};
 const file=join(saga.root,id+'.json');writeFileSync(file,JSON.stringify(doc));
 const result=runCLI(saga,['whiteboard','publish','--id',id,'--name',id,'--from',file,'--repo',saga.sourceRepo,saga.sagaRoot],saga.sagaRepo);
 if(result.status!==0)throw new Error(result.stdout+result.stderr);
 return doc;
}

test('camera initializes Home after a zero-size first layout and preserves later hidden cameras',async({page,sagaRepositories:saga})=>{
 for(const adopted of [true,false])publishCameraBoard(saga,'camera-zero-'+adopted,adopted);
 const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'reduce'});
 await page.route('**/technical/whiteboards/camera-zero-*',async route=>{const response=await route.fetch();await route.fulfill({response,body:(await response.text()).replace('</head>','<style id="zero-camera">[data-whiteboard-viewport]{display:none!important}</style></head>')})});
 try{
  for(const adopted of [true,false]){
   await page.goto(server.baseURL+'/technical/whiteboards/camera-zero-'+adopted);
   const board=page.locator('[data-whiteboard-view]'),viewport=board.locator('[data-whiteboard-viewport]');
   await expect(board).toHaveAttribute('data-whiteboard-ready','true');await followZoom(page);await expect(viewport).toBeHidden();
   await page.evaluate(()=>document.querySelector('#zero-camera')!.remove());await expect(viewport).toBeVisible();
   if(adopted){await expect.poll(async()=>(await camera(page)).width).toBe(500);await expect(board).toHaveAttribute('data-abstraction-level','detail')}
   else{
    const expected=await board.evaluate(board=>{const r=board.querySelector('[data-whiteboard-viewport]')!.getBoundingClientRect(),h=board.querySelector('.whiteboard-description > summary')!.getBoundingClientRect(),t=board.querySelector('[data-whiteboard-toolbar]')!.getBoundingClientRect();return Math.max(1000*r.width/(r.width-40),800*r.width/(r.height-Math.max(20,h.bottom-r.top+24)-Math.max(20,r.bottom-t.top+20)))});
    await expect.poll(async()=>(await camera(page)).width).toBeCloseTo(expected,3);
   }
   const home=await camera(page);await board.getByRole('button',{name:'Zoom in whiteboard',exact:true}).click();
   await expect.poll(async()=>(await camera(page)).width).toBeCloseTo(home.width*.8,3);const before=await camera(page);
   await viewport.evaluate(n=>n.style.display='none');await expect(viewport).toBeHidden();await viewport.evaluate(n=>n.style.removeProperty('display'));await expect(viewport).toBeVisible();
   await expect.poll(async()=>(await camera(page)).width).toBeCloseTo(before.width,3);const after=await camera(page);expect(after.x+after.width/2).toBeCloseTo(before.x+before.width/2,3);expect(after.y+after.height/2).toBeCloseTo(before.y+before.height/2,3);
  }
 }finally{await stopSagaServer(server)}
});

test('camera can zoom back out to an aspect-derived wide Fit',async({page,sagaRepositories:saga})=>{
 publishCameraBoard(saga,'camera-tall',false,5000);const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'reduce'});
 try{
  await page.goto(server.baseURL+'/technical/whiteboards/camera-tall');await waitForSettledSaga(page);await followZoom(page);const board=page.locator('[data-whiteboard-view]');
  await board.locator('[data-whiteboard-fit]').click();const fitted=await camera(page);expect(fitted.width).toBeGreaterThan(2000);
  const zoomIn=board.getByRole('button',{name:'Zoom in whiteboard',exact:true});
  const reads=await zoomIn.evaluate(node=>{const original=Element.prototype.getBoundingClientRect;let reads=0;Element.prototype.getBoundingClientRect=function(){reads++;return original.call(this)};try{(node as HTMLButtonElement).click()}finally{Element.prototype.getBoundingClientRect=original}return reads});
  expect(reads).toBe(0); // The Fit bound is cached at layout/resize, not measured by each zoom event.
  for(let i=0;i<2;i++)await zoomIn.click();await expect.poll(async()=>(await camera(page)).width).toBeLessThan(fitted.width*.6);
  for(let i=0;i<6;i++)await board.getByRole('button',{name:'Zoom out whiteboard',exact:true}).click();await expect.poll(async()=>(await camera(page)).width).toBeGreaterThanOrEqual(fitted.width-.01);
 }finally{await stopSagaServer(server)}
});

test('short gesture end suppresses a duplicate trailing modified wheel before the first frame',async({page,sagaRepositories:saga})=>{
 publishCameraBoard(saga,'camera-short');await page.addInitScript(()=>Object.defineProperty(window,'ongesturestart',{value:null,configurable:true}));const server=await startSagaServer(saga,null);await page.emulateMedia({reducedMotion:'reduce'});
 try{
  await page.goto(server.baseURL+'/technical/whiteboards/camera-short');await waitForSettledSaga(page);await followZoom(page);const before=await camera(page);
  await page.locator('[data-whiteboard-viewport]').evaluate(node=>{const r=node.getBoundingClientRect();for(const [type,scale] of [['gesturestart',1],['gesturechange',2],['gestureend',2]] as const){const e=new Event(type,{bubbles:true,cancelable:true});Object.defineProperties(e,{scale:{value:scale},clientX:{value:r.x+r.width/2},clientY:{value:r.y+r.height/2}});node.dispatchEvent(e)}node.dispatchEvent(new WheelEvent('wheel',{bubbles:true,cancelable:true,ctrlKey:true,deltaY:-100,clientX:r.x+r.width/2,clientY:r.y+r.height/2}))});
  await expect.poll(async()=>(await camera(page)).width).toBeCloseTo(before.width*.5,3);
 }finally{await stopSagaServer(server)}
});
