import { mkdirSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test, waitForSettledSaga, expectNoSeriousAccessibilityViolations } from "../support/test.js";
import { currentRecordPin, git, runCLI, startSagaServer, stopSagaServer, type SagaRepositories } from "../support/fixture-builder.js";

function author(saga: SagaRepositories) {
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
  const node=(id:string,x:number,y:number,title:string,revision:string)=>({id,kind:"prototype",label:title,summary:"Focus, then activate the saved counter. Open prototype shows its story annotations.",x,y,width:800,height:550,style:"primary",source:{target:`urn:change-saga:wave-one:prototype:${id}`,revision}});
  const board={version:1,width:3000,height:1900,elements:[
    {id:"title",kind:"text",label:"A design you can try",x:80,y:80,width:2000,height:80,style:"title"},
    {id:"client",kind:"group",x:80,y:200,style:"normal"},
    {...node("counter",20,40,"Packaged counter",counterPin),parent:"client"},
    node("repository",1100,240,"Repository counter",repositoryPin),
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

test("prototype nodes activate in the canvas, preserve navigation and open annotated pages @critical",async({page,sagaRepositories:saga},testInfo)=>{
  author(saga);
  const server=await startSagaServer(saga,null);
  try {
    const requests:string[]=[];page.on("request",request=>{if(new URL(request.url()).pathname.startsWith("/p/")) requests.push(request.url());});
    for(const scheme of ["light","dark"] as const){
      await page.emulateMedia({colorScheme:scheme});
      await page.goto(server.baseURL+"/technical/whiteboards/architecture");await waitForSettledSaga(page);
      const board=page.locator("[data-whiteboard-view]"),viewport=board.locator("[data-whiteboard-viewport]"),svg=viewport.locator(":scope > svg");
      const panel=board.locator('[data-whiteboard-prototype="client/counter"]');
      await expect(board.locator("iframe")).toHaveCount(0);expect(requests).toHaveLength(0);
      await page.screenshot({path:testInfo.outputPath(`prototype-overview-${scheme}.png`)});
      await board.locator("[data-whiteboard-focus]").selectOption("client/counter");
      await expect(panel).toBeVisible();await expect(board).not.toHaveAttribute("data-whiteboard-moving","true");
      await expect(board.locator("iframe")).toHaveCount(0);
      // The HTML panel and SVG node share the exact nested, transformed box.
      const visual=await board.locator('[data-instance-path="client/counter"]').boundingBox(),overlay=await panel.boundingBox();
      expect(Math.abs(visual!.x-overlay!.x)).toBeLessThan(2);expect(Math.abs(visual!.width-overlay!.width)).toBeLessThan(2);
      await panel.getByRole("button",{name:"Activate prototype",exact:true}).click();
      const frame=panel.frameLocator("iframe");await frame.getByRole("button",{name:"Count: 0"}).click();await expect(frame.getByRole("button",{name:"Count: 1"})).toBeVisible();
      await expect(panel.locator("iframe")).toHaveAttribute("sandbox","allow-scripts");
      const before=await svg.getAttribute("viewBox");
      await frame.locator("body").hover();await page.mouse.wheel(0,160);expect(await svg.getAttribute("viewBox")).toBe(before);
      await page.screenshot({path:testInfo.outputPath(`prototype-active-${scheme}.png`)});
      await frame.getByRole("button").focus();await page.keyboard.press("Tab");
      await expect(panel.getByRole("button",{name:"Return to board",exact:true})).toBeFocused();
      await page.keyboard.press("Enter");await expect(board.locator("iframe")).toHaveCount(0);await expect(viewport).toBeFocused();
      await panel.getByRole("button",{name:"Activate prototype",exact:true}).click();
      await panel.getByRole("button",{name:"Exit prototype",exact:true}).focus();await page.keyboard.press("Escape");
      await expect(board.locator("iframe")).toHaveCount(0);await expect(viewport).toBeFocused();
      await panel.getByRole("button",{name:"Activate prototype",exact:true}).click();
      await board.getByRole("button",{name:"Zoom out whiteboard",exact:true}).click();await expect(board.locator("iframe")).toHaveCount(0);
      // Navigation during the activation preflight must not mount a late frame.
      let release!: () => void, began!: () => void;
      const held = new Promise<void>(resolve => {release=resolve;});
      const started = new Promise<void>(resolve => {began=resolve;});
      await page.route("**/p/**",async route=>{if(route.request().method()==="HEAD"){began();await held;}await route.continue();});
      await panel.getByRole("button",{name:"Activate prototype",exact:true}).click();await started;
      await board.getByRole("button",{name:"Fit board",exact:true}).click();release();
      await expect(panel.locator("[data-prototype-activate]")).toBeEnabled();
      await expect(board.locator("iframe")).toHaveCount(0);await page.unroute("**/p/**");
      await board.locator("[data-whiteboard-focus]").selectOption("client/counter");
      await expectNoSeriousAccessibilityViolations(page,"[data-whiteboard-view]");
      const [popup]=await Promise.all([page.waitForEvent("popup"),panel.getByRole("link",{name:"Open prototype"}).click()]);
      await popup.waitForLoadState();await expect(popup.locator("[data-prototype-annotations]")).toContainText("Try the recorded counter interaction.");await expect(popup.locator("[data-prototype-annotations]")).toContainText("The recorded criterion remains on the full prototype page.");await popup.close();
      // Ordinary evidence and story actions remain in the same canvas.
      await board.locator("[data-whiteboard-focus]").selectOption("");
      await page.goto(server.baseURL+"/technical/whiteboards/architecture?focus=service");await waitForSettledSaga(page);
      await board.locator('[data-instance-path="service"]').focus();await page.keyboard.press("Enter");
      await page.locator(".diagram-affordance [data-target-code-href]").click();await expect(page.locator(".drawer-body")).toContainText("src/app.go");await page.locator("button[data-close-drawer]").click();
      await board.locator('[data-instance-path="service"]').focus();await page.keyboard.press("Enter");await page.locator(".diagram-affordance [data-open-stories]").click();await expect(page.locator(".drawer-body")).toContainText("The skipper can read the tide.");await page.locator("button[data-close-drawer]").click();
      requests.length=0;
    }
  }finally{await stopSagaServer(server);}
});

test("prototype nodes retain old sources and disclose stale, missing, retired and provider references",async({page,sagaRepositories:saga})=>{
  const fixture=author(saga);
  writeFileSync(join(fixture.source,"index.html"),fixture.html("Replacement counter"));
  fixture.run("prototype","revise","--prototype","urn:change-saga:wave-one:prototype:counter","--title","Replacement counter","--state","retired","--source",fixture.source,saga.sagaRoot);
  writeFileSync(join(saga.sourceRepo,"prototype/index.html"),fixture.html("Replacement repository counter"));git(saga.sourceRepo,"add","prototype");git(saga.sourceRepo,"commit","-m","Change repository prototype");
  const server=await startSagaServer(saga,null);
  try{
    await page.goto(server.baseURL+"/technical/whiteboards/architecture?focus=client/counter");await waitForSettledSaga(page);
    const board=page.locator("[data-whiteboard-view]"),panel=board.locator('[data-whiteboard-prototype="client/counter"]');
    await expect(panel).toContainText("Stale reference");await expect(panel).toContainText("retired");await expect(panel).toHaveAttribute("data-prototype-content-digest",fixture.counterPin);
    await panel.getByRole("button",{name:"Activate prototype",exact:true}).click();await expect(panel.frameLocator("iframe").getByRole("heading")).toHaveText("Saved counter");
    await panel.getByRole("button",{name:"Exit prototype",exact:true}).click();
    // A source removed after page load is checked again before mounting.
    rmSync(join(saga.sagaRoot,"___features/wave-one.feature/___requirements/prototypes/counter.prototype/assets",fixture.packageDigest.slice(7)),{recursive:true});
    await panel.getByRole("button",{name:"Activate prototype",exact:true}).click();
    await expect(panel).toContainText("The exact saved prototype source is unavailable");await expect(panel.locator("iframe")).toHaveCount(0);
    await board.locator("[data-whiteboard-focus]").selectOption("repository");const repoPanel=board.locator('[data-whiteboard-prototype="repository"]');await expect(repoPanel).toContainText("changed since");
    await repoPanel.getByRole("button",{name:"Activate prototype",exact:true}).click();await expect(repoPanel.frameLocator("iframe").getByRole("heading")).toHaveText("Repository counter");
    await board.locator("[data-whiteboard-focus]").selectOption("provider");await expect(board.locator("iframe")).toHaveCount(0);
    const provider=board.locator('[data-whiteboard-prototype="provider"]');await expect(provider).toContainText("in-canvas play is unavailable");await expect(provider.locator("[data-prototype-activate]")).toHaveCount(0);
    rmSync(join(saga.sagaRoot,"___features/wave-one.feature/___requirements/prototypes/counter.prototype"),{recursive:true});
    await page.reload();await waitForSettledSaga(page);await board.locator("[data-whiteboard-focus]").selectOption("client/counter");
    await expect(panel).toContainText("Missing saved prototype source");await expect(panel.locator("[data-prototype-activate]")).toHaveCount(0);await expect(board.locator("[data-instance-path=service]")).toHaveCount(1);
  }finally{await stopSagaServer(server);}
});
