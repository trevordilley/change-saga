import { mkdirSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test, waitForSettledSaga, expectNoSeriousAccessibilityViolations } from "../support/test.js";
import { currentRecordPin, git, runCLI, startSagaServer, stopSagaServer, type SagaRepositories } from "../support/fixture-builder.js";

function author(saga: SagaRepositories, remote = false) {
  const run = (...args: string[]) => {
    const result = runCLI(saga, args, saga.sagaRepo);
    expect(result.status, args.join(" ") + "\n" + result.stdout + result.stderr).toBe(0);
    return result.stdout;
  };
  const html = (label: string) => `<!doctype html><meta name="viewport" content="width=device-width"><link rel="stylesheet" href="app.css"><h1>${label}</h1><button id="increment">Count: 0</button><script>let count=0;document.querySelector('button').onclick=e=>e.target.textContent='Count: '+(++count)</script>`;
  const source = join(saga.root, "prototype"); mkdirSync(source);
  writeFileSync(join(source,"index.html"),html("Saved counter"));
  writeFileSync(join(source,"app.css"),"body{font:18px system-ui;padding:24px;background:#f4f6fc;color:#182235}button{font:inherit;padding:12px}");
  run("prototype","add-html","--feature","wave-one","--id","counter","--title","Saved counter","--state","ready","--source",source,saga.sagaRoot);
  mkdirSync(join(saga.sourceRepo,"prototype"));
  writeFileSync(join(saga.sourceRepo,"prototype/index.html"),html("Repository counter"));
  writeFileSync(join(saga.sourceRepo,"prototype/app.css"),"body{font:20px system-ui;padding:20px}");
  git(saga.sourceRepo,"add","prototype");git(saga.sourceRepo,"commit","-m","Add repository prototype");
  run("prototype","add","--feature","wave-one","--id","repository","--title","Repository counter","--path","prototype/index.html","--root","prototype","--repo",saga.sourceRepo,saga.sagaRoot);
  run("prototype","add-external","--feature","wave-one","--id","provider","--title","Provider concept","--url","https://example.test/concept",saga.sagaRoot);
  const pin = (id: string) => JSON.parse(run("query","prototype","--saga",saga.sagaRoot,"--repo",saga.sourceRepo,"--prototype",id)).data.prototype.content_digest as string;
  const counterPin=pin("counter"), repositoryPin=pin("repository");
  run("prototype","annotate","--prototype","urn:change-saga:wave-one:prototype:counter","--id","counter-story","--target","urn:change-saga:wave-one:story:read-the-tide","--story-content-digest",currentRecordPin(saga,"story","read-the-tide").revision,"--prototype-definition-digest",counterPin,"--element-id","increment","--rationale","Try the recorded counter interaction.",saga.sagaRoot);
  run("criterion","add","--story","urn:change-saga:wave-one:story:read-the-tide","--id","readable","--statement","The skipper can read the tide.",saga.sagaRoot);
  run("prototype","annotate","--prototype","urn:change-saga:wave-one:prototype:counter","--id","counter-criterion","--target","urn:change-saga:wave-one:story:read-the-tide:criterion:readable","--story-content-digest",currentRecordPin(saga,"story","read-the-tide").revision,"--prototype-definition-digest",counterPin,"--element-id","increment","--rationale","The recorded criterion remains on the full prototype page.",saga.sagaRoot);
  const node=(id:string,x:number,y:number,title:string,revision:string)=>({id,kind:"prototype",label:title,summary:"The saved counter runs automatically. Open prototype shows its story annotations.",x,y,width:800,height:550,style:"primary",source:{target:`urn:change-saga:wave-one:prototype:${id}`,revision}});
  const board={version:1,width:remote ? 7000 : 3000,height:1900,...(remote ? {viewport:{x:40,y:180,width:880,height:640}} : {}),elements:[
    {id:"title",kind:"text",label:"A design you can try",x:80,y:80,width:2000,height:80,style:"title"},
    {id:"client",kind:"group",x:80,y:200,style:"normal"},
    {...node("counter",20,40,"Packaged counter",counterPin),parent:"client"},
    node("repository",remote ? 5000 : 1100,240,"Repository counter",repositoryPin),
    node("provider",1100,1000,"Provider concept",pin("provider")),
    {id:"service",kind:"node",shape:"rect",label:"Counter service",x:100,y:1100,width:500,height:220,style:"normal",note:"A native node keeps its code and story actions.",evidence:[{commit:saga.identity.head,path:"src/app.go",start:3,end:5,note:"Saved greeting implementation."}],criterion_links:[{id:"counter-readable",criterion:"urn:change-saga:wave-one:story:read-the-tide:criterion:readable",story_revision:currentRecordPin(saga,"story","read-the-tide").revision,rationale:"A native story control."}]},
    {id:"calls",kind:"connection",from:"client/counter",to:"service",label:"calls",label_box:{x:650,y:900,width:200,height:60},style:"normal",note:"The prototype sits in the same architecture."}
  ]};
  const input=join(saga.root,"board.json");writeFileSync(input,JSON.stringify(board));
  run("whiteboard","publish","--id","architecture","--name","Interactive architecture","--from",input,"--repo",saga.sourceRepo,saga.sagaRoot);
  const read=JSON.parse(run("whiteboard","get","--id","architecture",saga.sagaRoot));
  expect(read.elements.find((e:{id:string})=>e.id==="counter").source.revision).toBe(counterPin);
  git(saga.sagaRepo,"add",".");git(saga.sagaRepo,"commit","-m","Publish exact prototype board");
  const packageDigest=JSON.parse(run("query","prototype","--saga",saga.sagaRoot,"--prototype","counter")).data.prototype.source.content_digest as string;
  return {run,source,html,counterPin,repositoryPin,packageDigest};
}

test("visible prototype nodes run together immediately and retain state during navigation @critical", async ({page,sagaRepositories:saga},testInfo) => {
  author(saga);
  const server=await startSagaServer(saga,null);
  try {
    for (const scheme of ["light","dark"] as const) {
      await page.emulateMedia({colorScheme:scheme});
      await page.goto(server.baseURL+"/technical/whiteboards/architecture");
      await waitForSettledSaga(page);
      const board=page.locator("[data-whiteboard-view]");
      const viewport=board.locator("[data-whiteboard-viewport]"), svg=viewport.locator(":scope > svg");
      const panel=board.locator('[data-whiteboard-prototype="client/counter"]');
      const repository=board.locator('[data-whiteboard-prototype="repository"]');
      await expect(board.locator("iframe")).toHaveCount(2);
      await expect(board.locator("[data-prototype-activate]")).toHaveCount(0);
      expect(await page.evaluate(()=>document.activeElement?.tagName)).not.toBe("IFRAME");
      // First interaction is with the actual apps, at the opening overview scale.
      await panel.frameLocator("iframe").getByRole("button",{name:"Count: 0"}).click();
      await repository.frameLocator("iframe").getByRole("button",{name:"Count: 0"}).click();
      await expect(panel.frameLocator("iframe").getByRole("button")).toHaveText("Count: 1");
      await expect(repository.frameLocator("iframe").getByRole("button")).toHaveText("Count: 1");
      await expect(panel.locator("iframe")).toHaveAttribute("sandbox","allow-scripts");
      const originalFrame=await panel.locator("iframe").elementHandle();
      const repoFrame=await repository.locator("iframe").elementHandle();
      await page.screenshot({path:testInfo.outputPath(`prototype-overview-${scheme}.png`)});
      await board.getByRole("button",{name:"Zoom in whiteboard",exact:true}).click();
      await viewport.focus(); await page.keyboard.press("ArrowRight");
      await expect.poll(()=>svg.getAttribute("viewBox")).not.toBeNull();
      await expect(board.locator("iframe")).toHaveCount(2);
      expect(await originalFrame!.evaluate(node=>node.isConnected)).toBe(true);
      expect(await repoFrame!.evaluate(node=>node.isConnected)).toBe(true);
      await expect(panel.frameLocator("iframe").getByRole("button")).toHaveText("Count: 1");
      // Both the nested SVG node and HTML surface follow the same camera.
      const visual=await board.locator('[data-instance-path="client/counter"]').boundingBox();
      const overlay=await panel.boundingBox();
      expect(Math.abs(visual!.x-overlay!.x)).toBeLessThan(2);
      expect(Math.abs(visual!.width-overlay!.width)).toBeLessThan(2);
      const navigation=board.locator("[data-prototype-navigation]");
      await navigation.click(); await expect(navigation).toHaveAttribute("aria-pressed","true");
      await expect(panel.locator("iframe")).toHaveAttribute("inert","");
      const frameBox=await repository.locator("iframe").boundingBox();
      const before=await svg.getAttribute("viewBox");
      await page.mouse.move(frameBox!.x+frameBox!.width/2,frameBox!.y+frameBox!.height/2);
      await page.mouse.down(); await page.mouse.move(frameBox!.x+frameBox!.width/2+35,frameBox!.y+frameBox!.height/2+25,{steps:5}); await page.mouse.up();
      await expect(svg).not.toHaveAttribute("viewBox",before!);
      expect(await originalFrame!.evaluate(node=>node.isConnected)).toBe(true);
      await board.getByRole("button",{name:"Fit board",exact:true}).click();
      await navigation.click(); await expect(navigation).toHaveAttribute("aria-pressed","false");
      await panel.frameLocator("iframe").getByRole("button",{name:"Count: 1"}).click();
      await expect(panel.frameLocator("iframe").getByRole("button")).toHaveText("Count: 2");
      const beforeWheel=await svg.getAttribute("viewBox");
      await panel.frameLocator("iframe").locator("body").hover(); await page.mouse.wheel(0,120);
      expect(await svg.getAttribute("viewBox")).toBe(beforeWheel);
      await panel.frameLocator("iframe").getByRole("button").focus(); await page.keyboard.press("Tab");
      await expect(panel.getByRole("button",{name:"Navigate canvas",exact:true})).toBeFocused();
      await page.keyboard.press("Enter"); await expect(viewport).toBeFocused();
      await expect(navigation).toHaveAttribute("aria-pressed","true");
      await expect(board.locator("iframe")).toHaveCount(2);
      await expectNoSeriousAccessibilityViolations(page,"[data-whiteboard-view]");
      await navigation.click();
      await page.screenshot({path:testInfo.outputPath(`prototype-live-${scheme}.png`)});
      const [popup]=await Promise.all([page.waitForEvent("popup"),panel.getByRole("link",{name:"Open prototype"}).click()]);
      await popup.waitForLoadState();
      await expect(popup.locator("[data-prototype-annotations]")).toContainText("Try the recorded counter interaction.");
      await expect(popup.locator("[data-prototype-annotations]")).toContainText("The recorded criterion remains on the full prototype page."); await popup.close();
      // Ordinary native evidence and story controls remain available.
      await page.goto(server.baseURL+"/technical/whiteboards/architecture?focus=service"); await waitForSettledSaga(page);
      await board.locator('[data-instance-path="service"]').focus(); await page.keyboard.press("Enter");
      await page.locator(".diagram-affordance [data-target-code-href]").click(); await expect(page.locator(".drawer-body")).toContainText("src/app.go"); await page.locator("button[data-close-drawer]").click();
      await board.locator('[data-instance-path="service"]').focus(); await page.keyboard.press("Enter");
      await page.locator(".diagram-affordance [data-open-stories]").click(); await expect(page.locator(".drawer-body")).toContainText("The skipper can read the tide."); await page.locator("button[data-close-drawer]").click();
    }
  } finally {await stopSagaServer(server);}
});

test("viewport entry runs prototypes automatically and cancels offscreen work and page sessions", async ({page,sagaRepositories:saga}) => {
  author(saga,true);
  const server=await startSagaServer(saga,null);
  let release!:()=>void, began!:()=>void;
  const held=new Promise<void>(resolve=>{release=resolve;});
  const started=new Promise<void>(resolve=>{began=resolve;});
  let delayed=true;
  const requests:string[]=[];
  page.on("request",request=>{if(new URL(request.url()).pathname.startsWith("/p/")) requests.push(request.url());});
  await page.route("**/p/counter/**",async route=>{
    if(delayed && route.request().method()==="HEAD") {delayed=false;began();await held;}
    try {await route.continue();} catch { /* Viewport exit may have aborted it. */ }
  });
  try {
    await page.goto(server.baseURL+"/technical/whiteboards/architecture"); await waitForSettledSaga(page); await started;
    const board=page.locator("[data-whiteboard-view]");
    const panel=board.locator('[data-whiteboard-prototype="client/counter"]');
    const repository=board.locator('[data-whiteboard-prototype="repository"]');
    expect(requests.some(url=>url.includes("/p/repository/"))).toBe(false);
    await expect(repository).toBeHidden();
    await board.locator("[data-whiteboard-focus]").selectOption("repository"); await expect(panel).toBeHidden();
    release();
    await expect(repository.frameLocator("iframe").getByRole("button",{name:"Count: 0"})).toBeVisible();
    await expect(panel.locator("iframe")).toHaveCount(0);
    await board.locator("[data-whiteboard-focus]").selectOption("client/counter");
    await panel.frameLocator("iframe").getByRole("button",{name:"Count: 0"}).click();
    await expect(panel.frameLocator("iframe").getByRole("button")).toHaveText("Count: 1");
    await expect(repository.locator("iframe")).toHaveCount(0);
    // Hidden canvas surfaces release browsing contexts and resume automatically.
    await board.evaluate(node=>{(node as HTMLElement).style.display="none";});
    await expect(board.locator("iframe")).toHaveCount(0);
    await board.evaluate(node=>{(node as HTMLElement).style.removeProperty("display");});
    await expect(panel.frameLocator("iframe").getByRole("button",{name:"Count: 0"})).toBeVisible();
    const frame=await panel.locator("iframe").elementHandle();
    await page.locator(".sidebar").getByRole("link",{name:"Technical design",exact:true}).click();
    await expect(page.locator("[data-whiteboard-view]")).toHaveCount(0);
    expect(await frame!.evaluate(node=>node.isConnected)).toBe(false);
    expect(page.frames().filter(frame=>frame.url().includes("/p/"))).toHaveLength(0);
  } finally {release();await stopSagaServer(server);}
});

test("automatic playback preserves saved pins and discloses stale, missing, retired and provider sources", async ({page,sagaRepositories:saga}) => {
  const fixture=author(saga,true);
  writeFileSync(join(fixture.source,"index.html"),fixture.html("Replacement counter"));
  fixture.run("prototype","revise","--prototype","urn:change-saga:wave-one:prototype:counter","--title","Replacement counter","--state","retired","--source",fixture.source,saga.sagaRoot);
  writeFileSync(join(saga.sourceRepo,"prototype/index.html"),fixture.html("Replacement repository counter")); git(saga.sourceRepo,"add","prototype"); git(saga.sourceRepo,"commit","-m","Change repository prototype");
  const server=await startSagaServer(saga,null);
  try {
    await page.goto(server.baseURL+"/technical/whiteboards/architecture"); await waitForSettledSaga(page);
    const board=page.locator("[data-whiteboard-view]");
    const panel=board.locator('[data-whiteboard-prototype="client/counter"]');
    await expect(panel).toContainText("Stale reference"); await expect(panel).toContainText("retired");
    await expect(panel).toHaveAttribute("data-prototype-content-digest",fixture.counterPin);
    await expect(panel.frameLocator("iframe").getByRole("heading")).toHaveText("Saved counter");
    await expect(panel.locator("iframe")).toHaveAttribute("sandbox","allow-scripts");
    rmSync(join(saga.sagaRoot,"___features/wave-one.feature/___requirements/prototypes/counter.prototype/assets",fixture.packageDigest.slice(7)),{recursive:true});
    // A still-visible session stays intact; re-entry verifies its exact package.
    await expect(panel.frameLocator("iframe").getByRole("heading")).toHaveText("Saved counter");
    await board.locator("[data-whiteboard-focus]").selectOption("repository");
    const repository=board.locator('[data-whiteboard-prototype="repository"]');
    await expect(repository).toContainText("changed since");
    await expect(repository.frameLocator("iframe").getByRole("heading")).toHaveText("Repository counter");
    await board.locator("[data-whiteboard-focus]").selectOption("client/counter");
    await expect(panel).toContainText("The exact saved prototype source is unavailable"); await expect(panel.locator("iframe")).toHaveCount(0);
    await board.locator("[data-whiteboard-focus]").selectOption("provider");
    const provider=board.locator('[data-whiteboard-prototype="provider"]');
    await expect(provider).toContainText("in-canvas play is unavailable"); await expect(provider.locator("iframe")).toHaveCount(0);
    rmSync(join(saga.sagaRoot,"___features/wave-one.feature/___requirements/prototypes/counter.prototype"),{recursive:true});
    await page.reload(); await waitForSettledSaga(page); await board.locator("[data-whiteboard-focus]").selectOption("client/counter");
    await expect(panel).toContainText("Missing saved prototype source"); await expect(panel.locator("iframe")).toHaveCount(0);
    await expect(board.locator("[data-instance-path=service]")).toHaveCount(1);
  } finally {await stopSagaServer(server);}
});
