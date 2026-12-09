import {expect,test,waitForSettledSaga} from '../support/test.js';
import {authorAbstractionFixture,abstractionBoardIDs} from '../support/abstraction-fixture.js';
import {startSagaServer,stopSagaServer} from '../support/fixture-builder.js';

const camera=async(page:import('@playwright/test').Page)=>page.locator('[data-whiteboard-viewport] > svg').evaluate((svg:SVGSVGElement)=>{
 const v=svg.viewBox.baseVal;return {x:v.x,y:v.y,width:v.width,height:v.height};
});
for(const aspect of [{name:'wide',width:1600,height:700},{name:'tall',width:940,height:1100}]){
 test('abstraction navigation matrix '+aspect.name,async({page,sagaRepositories:saga,browserEvents})=>{
  test.setTimeout(120_000);authorAbstractionFixture(saga);const server=await startSagaServer(saga,null);
  await page.setViewportSize(aspect);await page.emulateMedia({reducedMotion:'reduce'});
  try{
   for(const key of ['ordinary','one','many'] as const){
    await page.goto(server.baseURL+'/technical/whiteboards/'+abstractionBoardIDs[key]);await waitForSettledSaga(page);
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
