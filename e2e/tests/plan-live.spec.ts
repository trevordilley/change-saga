import { readFileSync, writeFileSync, renameSync } from "node:fs";
import { join } from "node:path";
import { git, runCLI, type SagaFixture } from "../support/fixture-builder.js";
import { expect, test, waitForSettledSaga } from "../support/test.js";

function run(saga: SagaFixture, ...args: string[]): void {
  const result = runCLI(saga, [...args, saga.sagaRoot], saga.sagaRepo);
  expect(result.status, `${args.join(" ")}\n${result.stdout}\n${result.stderr}`).toBe(0);
}

function setup(saga: SagaFixture): void {
  run(saga, "plan", "create", "--id", "live-plan", "--title", "Follow ordinary Saga edits");
  run(saga, "task", "add", "--plan", "live-plan", "--id", "source", "--title", "Read the source",
    "--story", "urn:change-saga:wave-one:story:read-the-tide");
  run(saga, "task", "add", "--plan", "live-plan", "--id", "display", "--title", "Display the tide",
    "--story", "urn:change-saga:wave-one:story:read-the-tide");
  const essay = join(saga.root, "task-reading-context.md");
  writeFileSync(essay, Array.from({length:40}, (_, i) => `Reading context paragraph ${i + 1}. Keep this context visible while the operator authors updates.`).join("\n\n"));
  run(saga, "task", "set", "--plan", "live-plan", "--task", "display", "--essay-source", essay);
}

for (const theme of ["light", "dark"]) {
  test(`Plan Live follows canonical edits while preserving reading state (${theme})`, async ({ page, saga }, testInfo) => {
    setup(saga);
    await page.emulateMedia({ colorScheme: theme as "light" | "dark" });
    const updates: number[] = [];
    let navigations = 0;
    page.on("response", response => { if (response.url().includes("/tasks-state")) updates.push(response.status()); });
    page.on("framenavigated", frame => { if (frame === page.mainFrame()) navigations++; });
    await page.goto(`${saga.baseURL}/plans/live-plan/tasks?live=1`);
    await waitForSettledSaga(page);
    const toggle = page.getByRole("button", { name: "Live on", exact: true });
    await expect(toggle).toHaveAttribute("aria-pressed", "true");
    await expect.poll(() => updates.includes(304)).toBe(true);
    const node = page.locator('[data-plan-node="task:display"]');
    await node.click();
    const drawer = page.locator(".diff-drawer.open");
    await expect(drawer.locator('[data-plan-node-detail="display"]')).toBeVisible();
    await page.locator('[data-plan-stories] > summary').click();
    await page.locator('.whiteboard-description > summary').click();
    const viewport = page.locator('[data-whiteboard-viewport]');
    await viewport.focus();
    await page.keyboard.press("+");
    await page.keyboard.press("ArrowRight");
    // Keep actual element identities too: unchanged reads must do no DOM work.
    await page.evaluate(() => {
      (window as any).liveBoard = document.querySelector('[data-plan-board-drawing]');
      (window as any).liveTask = document.querySelector('[data-plan-node="task:display"]');
    });
    const drawing = page.locator('[data-plan-board-drawing]');
    const beforeCamera = await drawing.getAttribute("viewBox");
    await node.focus();
    const drawerBody = drawer.locator('.drawer-body');
    await drawerBody.evaluate(element => { element.scrollTop = 180; });
    expect(await drawerBody.evaluate(element => element.scrollTop)).toBe(180);
    const beforeNavigations = navigations;
    const beforeUnchanged = updates.filter(value => value === 304).length;
    await expect.poll(() => updates.filter(value => value === 304).length).toBeGreaterThan(beforeUnchanged);
    expect(await page.evaluate(() => (window as any).liveTask === document.querySelector('[data-plan-node="task:display"]'))).toBe(true);

    run(saga, "plan", "set", "--plan", "live-plan", "--title", "Follow canonical Plan state");
    run(saga, "task", "set", "--plan", "live-plan", "--task", "display", "--title", "Display fresh tide", "--state", "in_progress");
    run(saga, "task", "depend", "--plan", "live-plan", "--task", "display", "--on", "source");
    await expect(node).toContainText("Display fresh tide");
    await expect(node).toHaveClass(/working/);
    await expect(page.locator('.plan-tasks-head h1')).toHaveText("Follow canonical Plan state");
    await expect(page.locator('.sidebar a.doc-link').filter({hasText:"Follow canonical Plan state"})).toHaveCount(1);
    await expect(page).toHaveTitle(/^Follow canonical Plan state work plan/);
    expect(await drawerBody.evaluate(element => element.scrollTop)).toBe(180);
    await expect(drawer).toContainText("Display fresh tide");
    await expect(drawer).toContainText("Read the source");
    await expect(page.locator('[data-plan-edge-from="task:source"][data-plan-edge-to="task:display"]')).toHaveCount(1);
    await expect(node).toHaveClass(/plan-selected/);
    await expect(node).toBeFocused();
    await expect(drawing).toHaveAttribute("viewBox", beforeCamera!);
    expect(await page.evaluate(() => (window as any).liveBoard === document.querySelector('[data-plan-board-drawing]'))).toBe(true);
    await expect(page.locator('[data-plan-stories]')).toHaveAttribute("open", "");
    await expect(page.locator('.whiteboard-description')).toHaveAttribute("open", "");
    expect(navigations).toBe(beforeNavigations);

    // Schema-aware direct edits use the same path, without a notification or commit.
    const taskFile = join(saga.sagaRoot, "___plans", "live-plan.plan", "tasks", "display.task", "task.json");
    const task = JSON.parse(readFileSync(taskFile, "utf8"));
    task.title = "Raw authored title";
    task.depends_on = [];
    writeFileSync(taskFile, JSON.stringify(task, null, 2));
    await expect(node).toContainText("Raw authored title");
    await expect(page.locator('[data-plan-edge-from="task:source"][data-plan-edge-to="task:display"]')).toHaveCount(0);
    await expect(node).toBeFocused();
    await expect(drawing).toHaveAttribute("viewBox", beforeCamera!);

    run(saga, "task", "done", "--plan", "live-plan", "--task", "source", "--summary", "Fixture operator authored completion");
    await expect(page.locator('[data-plan-node="task:source"]')).toHaveClass(/done/);
    await expect(page.locator('.plan-tasks-head')).toContainText("1 done");
    await expect(page.locator('[data-plan-node^="task:"]')).toHaveCount(2);

    // A source commit never marks work done.
    git(saga.sourceRepo, "commit", "--allow-empty", "-m", "Code commit is not a Task assessment");
    await expect.poll(() => updates.filter(value => value === 200).length).toBeGreaterThanOrEqual(4);
    await expect(node).toHaveClass(/working/);
    // Scroll stayed at the reading position; return to its title for the capture.
    expect(await drawerBody.evaluate(element => element.scrollTop)).toBe(180);
    await drawerBody.evaluate(element => { element.scrollTop = 0; });
    // The disclosure stayed open through updates; close it for a clear capture.
    await page.locator('.whiteboard-description > summary').click();
    await page.screenshot({ path: testInfo.outputPath(`plan-live-${theme}.png`), fullPage: true });

    await toggle.click();
    await expect(page.getByRole("button", { name: "Live off", exact: true })).toHaveAttribute("aria-pressed", "false");
    const stopped = updates.length;
    run(saga, "task", "set", "--plan", "live-plan", "--task", "display", "--title", "Paused title");
    await page.waitForTimeout(2300);
    expect(updates.length).toBe(stopped);
    await expect(node).toContainText("Raw authored title");
    await page.getByRole("button", { name: "Live off", exact: true }).click();
    await expect(node).toContainText("Paused title");
    await page.locator('.sidebar').getByRole("link", { name: "Overview", exact: true }).click();
    await expect(page.locator('[data-plan-overview]')).toBeVisible();
    const left = updates.length;
    await page.waitForTimeout(2300);
    expect(updates.length).toBe(left);
  });
}

test("Plan Live keeps last state on errors, retries, and aborts an in-flight read on Off", async ({ page, saga }) => {
  setup(saga);
  await page.goto(`${saga.baseURL}/plans/live-plan/tasks`);
  await waitForSettledSaga(page);
  const status = page.locator('[data-plan-live-status]');
  const path = "**/plans/live-plan/tasks-state";
  await page.route(path, route => route.fulfill({ status: 500, body: "operator is editing" }));
  await page.getByRole("button", { name: "Live off", exact:true }).click();
  await expect(status).toContainText("disconnected");
  await expect(page.locator('[data-plan-node="task:display"]')).toContainText("Display the tide");
  await page.unroute(path);
  run(saga,"task","set","--plan","live-plan","--task","display","--title","Recovered title");
  await expect(page.locator('[data-plan-node="task:display"]')).toContainText("Recovered title");
  await expect(status).not.toContainText("disconnected");
  let release!: () => void;
  const held = new Promise<void>(resolve => {release=resolve;});
  let started = false;
  await page.route(path, async route => { started=true; await held; await route.continue().catch(() => {}); });
  await expect.poll(() => started).toBe(true);
  await page.getByRole("button", {name:"Live on",exact:true}).click();
  run(saga,"task","set","--plan","live-plan","--task","display","--title","Late response" );
  release();
  await page.waitForTimeout(2500);
  await expect(page.locator('[data-plan-node="task:display"]')).toContainText("Recovered title");
  await expect(status).toHaveText("Updates paused");
});

test("Plan Live handles the first and last Task without replacing its camera surface", async ({ page, saga }) => {
  run(saga,"plan","create","--id","live-plan","--title","Initially empty");
  await page.goto(`${saga.baseURL}/plans/live-plan/tasks?live=1`);
  await waitForSettledSaga(page);
  await expect(page.locator('[data-plan-tasks]')).toContainText("no tasks yet");
  run(saga,"task","add","--plan","live-plan","--id","only","--title","First task","--story","urn:change-saga:wave-one:story:read-the-tide");
  await expect(page.locator('[data-plan-node="task:only"]')).toHaveCount(1);
  await expect(page.locator('[data-plan-tasks]')).not.toContainText("no tasks yet");
  run(saga,"task","remove","--plan","live-plan","--task","only");
  await expect(page.locator('[data-plan-node="task:only"]')).toHaveCount(0);
  await expect(page.locator('[data-plan-tasks]')).toContainText("no tasks yet");
});


test("Plan Live invalidates cached Task code after ordinary reference edits", async ({ page, saga }) => {
  setup(saga);
  run(saga, "task", "set", "--plan", "live-plan", "--task", "display", "--repo", saga.sourceRepo,
    "--code", "src/app.go:3-5=Original code pin");
  await page.goto(`${saga.baseURL}/plans/live-plan/tasks?live=1`);
  await waitForSettledSaga(page);
  await page.locator('[data-plan-node="task:display"]').click();
  const drawer = page.locator('.diff-drawer.open');
  await drawer.locator('[data-task-code-list] button').click();
  await expect(drawer.locator('[data-task-code-view]')).toContainText("Original code pin");
  await drawer.getByRole("button", {name:"Back to task"}).click();
  run(saga, "task", "set", "--plan", "live-plan", "--task", "display", "--repo", saga.sourceRepo,
    "--code", "docs/guide.md:1-3=Updated code pin");
  await expect(drawer.locator('[data-task-code-list]')).toContainText("docs/guide.md");
  await drawer.locator('[data-task-code-list] button').click();
  await expect(drawer.locator('[data-task-code-view]')).toContainText("Updated code pin");
  await expect(drawer.locator('[data-task-code-view] figure')).toContainText("docs/guide.md");
  await expect(drawer.locator('[data-task-code-view]')).not.toContainText("Original code pin");
});


test("Plan Live preserves toggle focus through canonical updates", async ({page,saga}) => {
  setup(saga);
  await page.goto(`${saga.baseURL}/plans/live-plan/tasks`);
  await waitForSettledSaga(page);
  const toggle=page.locator('[data-plan-live-toggle]');
  await toggle.click();
  await expect(page.locator('[data-plan-tasks]')).toHaveAttribute('data-plan-live-etag',/\S/);
  await expect(toggle).toBeFocused();
  run(saga,"task","set","--plan","live-plan","--task","display","--title","Updated with toggle focused");
  await expect(page.locator('[data-plan-node="task:display"]')).toContainText("Updated with toggle focused");
  await expect(toggle).toBeFocused();
});

test("Plan Live resumes after persisted page lifecycle restoration", async ({page,saga}) => {
  setup(saga);
  let updates=0;
  page.on('request',request=>{if(request.url().includes('/tasks-state')) updates++;});
  await page.goto(`${saga.baseURL}/plans/live-plan/tasks?live=1`);
  await waitForSettledSaga(page);
  await expect(page.locator('[data-plan-tasks]')).toHaveAttribute('data-plan-live-etag',/\S/);
  await page.evaluate(()=>dispatchEvent(new PageTransitionEvent('pagehide',{persisted:true})));
  const hidden=updates;
  await page.waitForTimeout(2300);
  expect(updates).toBe(hidden);
  run(saga,"task","set","--plan","live-plan","--task","display","--title","Updated while page was hidden");
  // Exercise the persisted lifecycle contract explicitly. The default Chromium
  // harness disables real bfcache, so this does not claim a real bfcache run.
  await page.evaluate(()=>dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true})));
  await expect(page.locator('[data-plan-node="task:display"]')).toContainText("Updated while page was hidden");
  await expect(page.locator('[data-plan-live-toggle]')).toHaveAttribute('aria-pressed','true');
  expect(updates).toBeGreaterThan(hidden);
});

test("Plan Live rapid Off and On does not report an intentional abort as disconnected", async ({page,saga}) => {
  setup(saga);
  let release!:()=>void, started=false, requests=0;
  const held=new Promise<void>(resolve=>{release=resolve;});
  await page.route('**/plans/live-plan/tasks-state',async route=>{
    requests++;
    if(requests===1){started=true;await held;}
    await route.continue().catch(()=>{});
  });
  await page.goto(`${saga.baseURL}/plans/live-plan/tasks`);
  await waitForSettledSaga(page);
  await page.locator('[data-plan-live-toggle]').click();
  await expect.poll(()=>started).toBe(true);
  await page.evaluate(()=>{
    const toggle=document.querySelector('[data-plan-live-toggle]') as HTMLButtonElement;
    toggle.click();toggle.click();
  });
  // Let the intentionally aborted fetch reject before observing its status.
  await page.waitForTimeout(100);
  await expect(page.locator('[data-plan-live-status]')).not.toContainText('disconnected');
  await expect(page.locator('[data-plan-live-toggle]')).toHaveAttribute('aria-pressed','true');
  release();
  run(saga,"task","set","--plan","live-plan","--task","display","--title","Updated after rapid toggle");
  await expect(page.locator('[data-plan-node="task:display"]')).toContainText("Updated after rapid toggle");
  expect(requests).toBeGreaterThanOrEqual(2);
});

test("Plan Live can retry after a temporarily missing Plan", async ({page,saga}) => {
  setup(saga);
  let requests=0;
  page.on('request',request=>{if(request.url().includes('/tasks-state')) requests++;});
  await page.goto(`${saga.baseURL}/plans/live-plan/tasks?live=1`);
  await waitForSettledSaga(page);
  await expect(page.locator('[data-plan-tasks]')).toHaveAttribute('data-plan-live-etag',/\S/);
  await page.evaluate(()=>{(window as any).retryDocument=document;});
  const plan=join(saga.sagaRoot,"___plans","live-plan.plan"), moved=join(saga.root,"live-plan.plan");
  renameSync(plan,moved);
  const status=page.locator('[data-plan-live-status]'), toggle=page.locator('[data-plan-live-toggle]');
  await expect(status).toContainText('Turn Live on to retry');
  await expect(toggle).toBeEnabled();
  await expect(toggle).toHaveAttribute('aria-pressed','false');
  const stopped=requests;
  await page.waitForTimeout(2300);
  expect(requests).toBe(stopped);
  renameSync(moved,plan);
  run(saga,"task","set","--plan","live-plan","--task","display","--title","Restored Plan title");
  const node=page.locator('[data-plan-node="task:display"]');
  await expect(node).toContainText("Display the tide");
  await toggle.click();
  await expect(node).toContainText("Restored Plan title");
  await expect(toggle).toHaveAttribute('aria-pressed','true');
  await expect(status).toContainText('Following');
  expect(await page.evaluate(()=>(window as any).retryDocument===document)).toBe(true);
});

for(const ending of [410,"delivered"] as const){
  test(`Plan Live stops on terminal ${ending}`,async({page,saga})=>{
    setup(saga);
    let requests=0;
    page.on('request',request=>{if(request.url().includes('/tasks-state')) requests++;});
    await page.goto(`${saga.baseURL}/plans/live-plan/tasks?live=1`);
    await waitForSettledSaga(page);
    await expect(page.locator('[data-plan-tasks]')).toHaveAttribute('data-plan-live-etag',/\S/);
    if(ending===410){
      await page.route('**/plans/live-plan/tasks-state',route=>route.fulfill({status:410,body:"Unavailable opening"}));
    }else{
      const file=join(saga.sagaRoot,"___plans","live-plan.plan","plan.json");
      const plan=JSON.parse(readFileSync(file,"utf8"));
      plan.delivered_at=new Date().toISOString();
      writeFileSync(file,JSON.stringify(plan,null,2));
    }
    const status=page.locator('[data-plan-live-status]');
    await expect(status).toContainText('stopped');
    if(ending===410) await expect(status).toContainText('unavailable');
    if(ending==="delivered") await expect(status).toContainText('delivered');
    await expect(page.locator('[data-plan-live-toggle]')).toBeDisabled();
    await expect(page.locator('[data-plan-live-toggle]')).toHaveAttribute('aria-pressed','false');
    const stopped=requests;
    await page.waitForTimeout(2300);
    expect(requests).toBe(stopped);
  });
}
