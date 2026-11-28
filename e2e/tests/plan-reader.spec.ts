import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { currentRecordPin, git, runCLI, type SagaFixture } from "../support/fixture-builder.js";
import { expect, test, waitForSettledSaga } from "../support/test.js";

function run(saga: SagaFixture, ...args: string[]) {
  const result = runCLI(saga, [...args, saga.sagaRoot], saga.sagaRepo);
  expect(result.status, `${result.stdout}\n${result.stderr}`).toBe(0);
}
function createPlan(saga: SagaFixture) {
  run(saga, "plan", "create", "--id", "reader", "--title", "Clarify relationships");
  run(saga, "task", "add", "--plan", "reader", "--id", "work", "--title", "Read the tide table", "--story", "urn:change-saga:wave-one:story:read-the-tide");
}

test("Plan entity baselines link exact repeated appearances in the overall ERD", async ({page,saga},testInfo) => {
  createPlan(saga);
  const file=(name:string,data:unknown)=>{const p=join(saga.tempDir,name);writeFileSync(p,JSON.stringify(data));return p;};
  run(saga,"inventory","adopt-format","--format","2");
  const definition={name:"Account",explanation:"The existing account is the assessed baseline.",intent:"proposed",baseline:"none",fields:[{id:"id",name:"id",type:"uuid",keys:["primary"]}]};
  run(saga,"data-entity","add","--id","account","--from",file("entity.json",definition),"--repo",saga.sourceRepo);
  const source=currentRecordPin(saga,"data-entity","account");
  const node=(id:string,x:number)=>({id,kind:"node",shape:"entity",label:"Account",x,y:120,width:360,height:150,style:"normal",source,fields:[{name:"id",type:"uuid",key:"pk"}]});
  const overall={version:1,width:1400,height:800,elements:[node("primary-account",80),node("reporting-account",850)]};
  run(saga,"whiteboard","publish","--id","overall","--name","Application data","--from",file("overall.json",overall));
  run(saga,"whiteboard","assign-role","--id","overall","--role","erd","--expect","none");
  git(saga.sagaRepo,"add",".");git(saga.sagaRepo,"commit","-m","Record assessed canonical entity and ERD");
  const model={summary:"Inspect the existing entity while planning presentation changes.",changes:[],diagram:{version:1,width:1000,height:700,elements:[{...node("context-account",150),label:"Proposed account presentation"}]}};
  run(saga,"plan","set","--plan","reader","--data-model-source",file("plan-model.json",model));
  await page.goto(saga.baseURL+"/plans/reader/data-model");
  const entity=page.locator('[data-plan-model-element="context-account"]');
  await entity.focus();await entity.press("Enter");
  const inspector=page.locator('.diff-drawer.open [data-plan-model-source]');
  await expect(inspector).toHaveAttribute('data-plan-model-source-state','current');
  await expect(inspector).toContainText(source.revision);
  const links=inspector.locator('[data-plan-model-erd]');await expect(links).toHaveCount(2);
  const href=await links.first().getAttribute('href');
  expect(href).toContain('content_digest=sha256');expect(href).toContain('focus=primary-account');
  await page.screenshot({path:testInfo.outputPath('plan-entity-baseline.png'),fullPage:true});
  await links.first().click();await waitForSettledSaga(page);
  const board=page.locator('[data-whiteboard-id="overall"]');
  await expect(board).toHaveAttribute('data-whiteboard-focused','primary-account');
  await expect(page).toHaveURL(/content_digest=sha256.*focus=primary-account/);
  await page.screenshot({path:testInfo.outputPath('overall-erd-focus.png'),fullPage:true});
  await page.goBack();await waitForSettledSaga(page);await expect(page).toHaveURL(/plans\/reader\/data-model/);
  run(saga,"data-entity","revise","--id","account","--from",file("updated-entity.json",{...definition,explanation:"A changed canonical description."}),"--repo",saga.sourceRepo);
  await page.reload();await entity.focus();await entity.press("Enter");
  await expect(inspector).toHaveAttribute('data-plan-model-source-state','stale');
  await expect(inspector).toContainText(source.revision);
  await expect(inspector.locator('[data-plan-model-erd]')).toHaveCount(2);
  run(saga,"whiteboard","publish","--id","overall","--name","Unbound current drawing","--from",file("unbound.json",{...overall,elements:[{...node("primary-account",80),source:undefined}]}));
  await page.reload();await entity.focus();await entity.press("Enter");
  await expect(inspector.locator('[data-plan-model-erd]')).toHaveCount(0);
  await expect(inspector).toContainText('not depicted');
  await expect(inspector.locator('[data-plan-model-definition]')).toHaveCount(1);
});
function addSlide(saga: SagaFixture, id: string, rank: number) {
  const input = join(saga.tempDir, id + ".json");
  writeFileSync(input, JSON.stringify({ version: 1, operation: "create", request_id: id, plan: "reader", expected_snapshot: "absent",
    slide: { id, title: id, rank, intent: "explain", layout: "diagram", takeaway: "Two steps carry out one Task.", reading_order: ["one", "two"] },
    diagram: { version: 1, width: 1280, height: 720, styles: { node: { fill: "@diagram-blue-tint", stroke: "@diagram-blue-accent", ink: "@diagram-blue-ink", font_size: 18 } }, elements: ["one", "two"].map((id, index) => ({ id, kind: "node", shape: "rect", style: "node", label: id, x: 100 + index * 450, y: 150, width: 350, height: 120 })) },
    items: ["one", "two"].map((id, index) => ({ id, rank: (index + 1) * 10, kind: "node", label: id, description: "A step in the same Task.", selector: { type: "element", element_id: id }, record: "urn:change-saga:wave-one:plan:reader:task:work" })) }));
  run(saga, "apply-slide", "--from", input);
}

function relationshipWhiteboard() {
  const styles = Object.fromEntries(["green", "blue", "red"].map(color => [color, { fill: "none", stroke: color === "red" ? "@red" : "@diagram-" + color + "-accent", ink: "@ink", stroke_width: 3, font_size: 18 }]));
  return {
    version: 1, width: 1500, height: 1000, styles,
    elements: [
      { id: "model", kind: "group", shape: "section", color: "blue", label: "Relationship changes", x: 30, y: 60, width: 1400, height: 870, style: "normal" },
      { id: "account", kind: "node", shape: "entity", label: "Account", parent: "model", x: 60, y: 150, width: 300, height: 130, fields: [{name: "id", type: "uuid", key: "pk"}], style: "normal" },
      ...[["project", "Project", 150], ["member", "Member", 430], ["legacy", "Legacy owner", 700]].map(([id,label,y]) => ({ id, kind: "node", shape: "entity", label, parent: "model", x: 960, y, width: 300, height: 130, fields: [{ name: "id", type: "uuid", key: "pk" }], style: "normal" })),
      { id: "owns", kind: "edge", from: "account", to: "project", parent: "model", points: [{x:360,y:215},{x:960,y:215}], head: "zero-or-many", tail:"only-one", label: "CREATE ownership", label_box:{x:500,y:150,width:340,height:40}, style:"green" },
      { id: "members", kind: "edge", from: "account", to: "member", parent: "model", points: [{x:360,y:240},{x:700,y:240},{x:700,y:495},{x:960,y:495}], head:"zero-or-many", tail:"only-one", label:"CHANGE membership", label_box:{x:720,y:430,width:240,height:40}, style:"blue" },
      { id: "old-owner", kind: "edge", from: "account", to: "legacy", parent:"model", points:[{x:360,y:265},{x:500,y:265},{x:500,y:765},{x:960,y:765}], head:"only-one", tail:"only-one", line:"dashed", label:"DELETE legacy link", label_box:{x:570,y:700,width:300,height:40}, style:"red" }
    ]
  };
}

test("Data Model shows assessed changes and distinguishes unassessed from no changes", async ({ page, saga }, testInfo) => {
  createPlan(saga);
  await page.goto(`${saga.baseURL}/plans/reader/data-model`);
  await expect(page.locator('[data-plan-data-model-unassessed]')).toBeVisible();
  const input = join(saga.tempDir, "model.json");
  writeFileSync(input, JSON.stringify({ summary: "Clarify ownership before implementation.", diagram: relationshipWhiteboard(), bindings: [{change:"owner",element:"owns"},{change:"member",element:"members"},{change:"legacy",element:"old-owner"}], changes: [
    { id: "owner", operation: "create", relation: "Account owns Project", after: "One Account owns many Projects", rationale: "Keep ownership consistent." },
    { id: "member", operation: "change", relation: "Membership", before: "One member", after: "Several members", rationale: "Allow collaboration." },
    { id: "legacy", operation: "delete", relation: "Legacy ownership", before: "Workspace owns Project", rationale: "Avoid two sources of truth." },
  ] }));
  run(saga, "plan", "set", "--plan", "reader", "--data-model-source", input, "--dry-run");
  await page.reload();
  await expect(page.locator('[data-plan-data-model-unassessed]')).toBeVisible();
  run(saga, "plan", "set", "--plan", "reader", "--data-model-source", input);
  await page.reload();
  const board = page.locator('[data-plan-data-model] [data-whiteboard-view]');
  await expect(board).toHaveAttribute('data-whiteboard-ready', 'true');
  await expect(board.locator('[data-plan-model-element]')).toHaveCount(3);
  await expect(page.locator('[data-plan-data-model] .essay-body')).toHaveCount(0);
  const svg = board.locator('[data-whiteboard-viewport] > svg');
  const oldView = await svg.getAttribute('viewBox');
  await board.getByRole('button', {name:'Zoom in whiteboard',exact:true}).click();
  await expect(svg).not.toHaveAttribute('viewBox',oldView!);
  await board.getByRole('button', {name:'Fit board',exact:true}).click();
  await board.getByRole('combobox', {name:'Focus section',exact:true}).selectOption('model');
  await expect(board.locator('[data-whiteboard-mode]')).toContainText('Focus');
  const changed = board.locator('[data-plan-model-element="members"]');
  await changed.focus(); await changed.press('Enter');
  const inspector = page.locator('.diff-drawer.open [data-plan-relation-change="member"]');
  await expect(inspector).toContainText('One member');
  await expect(inspector).toContainText('Several members');
  await expect(inspector).toContainText('Allow collaboration.');
  await page.keyboard.press('Escape');
  await page.locator('.plan-model-change-index > summary').click();
  for (const label of ["Create", "Change", "Delete"]) await expect(page.locator('.plan-model-change-index .plan-model-operation', { hasText: label })).toBeVisible();
  await page.getByRole('button', {name:'Delete Legacy ownership',exact:true}).click();
  await expect(page.locator('.diff-drawer.open [data-plan-relation-change="legacy"]')).toContainText('Avoid two sources of truth.');
  await page.keyboard.press('Escape');
  await page.locator('.plan-model-change-index > summary').click();
  await board.getByRole('button', {name:'Fit board',exact:true}).click();
  await page.screenshot({ path: testInfo.outputPath("data-model-light.png"), fullPage: true });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.screenshot({ path: testInfo.outputPath("data-model-dark.png"), fullPage: true });
  await page.setViewportSize({ width: 414, height: 896 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  writeFileSync(input, JSON.stringify({ summary: "Presentation only; data relationships are unchanged.", changes: [] }));
  run(saga, "plan", "set", "--plan", "reader", "--data-model-source", input);
  await page.reload();
  await expect(page.locator('[data-plan-relation-change]')).toHaveCount(0);
  await expect(page.locator('[data-plan-data-model]')).toContainText("Presentation only");
  await expect(page.locator('[data-plan-data-model-unassessed]')).toHaveCount(0);
});

test("an existing prose assessment stays intact and asks for an authored whiteboard", async ({page,saga}) => {
  createPlan(saga);
  const input=join(saga.tempDir,"legacy-model.json");
  writeFileSync(input,JSON.stringify({changes:[{id:"owner",operation:"create",relation:"Account owns Project",after:"One Account owns many Projects",rationale:"Keep ownership explicit."}]}));
  run(saga,"plan","set","--plan","reader","--data-model-source",input);
  await page.goto(saga.baseURL+"/plans/reader/data-model");
  await expect(page.locator('[data-plan-model-missing-visual]')).toBeVisible();
  await expect(page.locator('[data-whiteboard-view]')).toHaveCount(0);
  await page.locator('.plan-model-change-index > summary').click();
  await page.getByRole('button',{name:'Create Account owns Project',exact:true}).click();
  await expect(page.locator('.diff-drawer.open [data-plan-relation-change="owner"]')).toContainText('Keep ownership explicit.');
});

test("Stories use a green column in both themes and retain keyboard interaction", async ({ page, saga }, testInfo) => {
  createPlan(saga);
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto(`${saga.baseURL}/plans/reader/tasks`);
  const band = page.locator('.plan-board-stories');
  await expect(band).toHaveCSS('fill', 'rgb(231, 248, 235)');
  await page.screenshot({ path: testInfo.outputPath('stories-light.png'), fullPage: true });
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(band).toHaveCSS('fill', 'rgb(18, 38, 30)');
  const story = page.locator('[data-plan-node^="story:"]').first();
  await story.focus(); await story.press('Enter');
  await expect(page.locator('.diff-drawer.open [data-plan-story-detail]')).toBeVisible();
  await page.screenshot({ path: testInfo.outputPath('stories-dark.png'), fullPage: true });
});

test("slide Task references deduplicate and both Task surfaces link to every slide", async ({ page, saga }) => {
  createPlan(saga); addSlide(saga, 'First', 10); addSlide(saga, 'Second', 20);
  await page.goto(`${saga.baseURL}/plans/reader/tasks/work`);
  const links = page.locator('.plan-side a').filter({ hasText: /First|Second/ });
  await expect(links).toHaveCount(2);
  await links.filter({ hasText: 'Second' }).click();
  await expect(page).toHaveURL(/\/walkthrough#/);
  await expect(page.locator('.review-deck-slide.active')).toHaveAttribute('data-slide-title', 'Second');
  const control = page.locator('.review-deck-slide.active [data-plan-drawer^="plan-tasks-"]');
  await expect(control).toContainText('0 of 1 tasks done');
  await control.click();
  await expect(page.locator('.diff-drawer.open [data-plan-slide-tasks] [data-plan-task-row]')).toHaveCount(1);
  await expect(page.locator('.diff-drawer.open [data-plan-task-slides] a')).toHaveCount(2);
  const hash = new URL(page.url()).hash;
  await page.goto(`${saga.baseURL}/plans/reader${hash}`);
  await waitForSettledSaga(page);
  await expect(page).toHaveURL(/\/walkthrough#/);
  await expect(page.locator('.review-deck-slide.active')).toHaveAttribute('data-slide-title', 'Second');
});

test("Assumptions and Expectations collect human premises and consequences without inferring answers or success",async({page,saga},testInfo)=>{
  createPlan(saga);
  await page.goto(saga.baseURL+"/plans/reader/assumptions");
  await expect(page.locator('[data-plan-assumptions-uncollected]')).toContainText('Ask the human');
  await expect(page.locator('[data-plan-assumption]')).toHaveCount(0);
  const file=join(saga.tempDir,'assumptions.json');
  const source={human_input:'Synthetic test scenario: human supplied and confirmed both statements.',initial:[{id:'contract',title:'Existing contract',statement:'The existing contract supports this approach.',tasks:['work'],check:'Run the scoped contract probe.',if_false:'Revisit the affected design before continuing.'}],outcome:[{id:'behavior',title:'Expected behavior',statement:'The expected behavior holds under the human-agreed conditions.',check:'Compare against the human-agreed baseline.',if_false:'Further implementation is needed.'}]};
  writeFileSync(file,JSON.stringify(source));
  run(saga,'plan','set','--plan','reader','--assumptions-source',file,'--dry-run');
  await page.reload();await expect(page.locator('[data-plan-assumptions-uncollected]')).toBeVisible();
  run(saga,'plan','set','--plan','reader','--assumptions-source',file);
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Assumptions', exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Expectations', exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Assumptions & Expectations', exact: true })).toBeVisible();
  const initial=page.locator('[data-plan-assumption="contract"]');
  const outcome=page.locator('[data-plan-assumption="behavior"]');
  await expect(initial).toHaveAttribute('data-assumption-status','unverified');
  await expect(outcome).toHaveAttribute('data-assumption-status','unverified');
  await expect(page.locator('[data-plan-assumptions-human-input]')).toContainText('Synthetic test scenario');
  await initial.getByRole('link',{name:'Read the tide table',exact:true}).click();
  await expect(page.locator('[data-task="work"] [data-task-assumptions]')).toContainText('Assumption: Existing contract');
  await page.locator('[data-task="work"] [data-task-assumptions]').getByRole('link',{name:'Expectation: Expected behavior',exact:true}).click();
  await expect(page).toHaveURL(/assumptions#/);await expect(outcome).toBeVisible();
  run(saga,'task','done','--plan','reader','--task','work');
  await page.reload();await expect(outcome).toHaveAttribute('data-assumption-status','unverified');
  const assessed={...source,initial:[{...source.initial[0],status:'refuted',evidence:'The scoped probe contradicted the premise.'}]};
  writeFileSync(file,JSON.stringify(assessed));run(saga,'plan','set','--plan','reader','--assumptions-source',file);
  await page.reload();await expect(initial).toHaveAttribute('data-assumption-status','refuted');
  await expect(page.locator('[data-plan-assumption-warning]')).toContainText('Existing contract');
  await page.screenshot({path:testInfo.outputPath('assumptions-light.png'),fullPage:true});
  await page.emulateMedia({colorScheme:'dark'});await page.screenshot({path:testInfo.outputPath('assumptions-dark.png'),fullPage:true});
  await page.setViewportSize({width:414,height:896});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  const before=runCLI(saga,['query','plan','--saga',saga.sagaRoot,'--plan','reader'],saga.sagaRepo);
  writeFileSync(file,JSON.stringify({...assessed,initial:[{...assessed.initial[0],tasks:['unknown']}]}));
  const refused=runCLI(saga,['plan','set','--plan','reader','--assumptions-source',file,saga.sagaRoot],saga.sagaRepo);expect(refused.status).not.toBe(0);
  const after=runCLI(saga,['query','plan','--saga',saga.sagaRoot,'--plan','reader'],saga.sagaRepo);
  expect(JSON.parse(after.stdout).data.plan).toEqual(JSON.parse(before.stdout).data.plan);
  writeFileSync(file,JSON.stringify({human_input:'Synthetic test scenario: human explicitly identified none in either set.',initial:[],outcome:[]}));
  run(saga,'plan','set','--plan','reader','--assumptions-source',file);await page.reload();
  await expect(page.locator('[data-plan-assumption]')).toHaveCount(0);
  await expect(page.locator('[data-plan-assumptions-initial]')).toContainText('identified no Assumptions');
  await expect(page.locator('[data-plan-assumptions-outcome]')).toContainText('identified no Expectations');
  await expect(page.locator('[data-plan-assumptions-uncollected]')).toHaveCount(0);
});
