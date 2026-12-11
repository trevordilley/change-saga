import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import type { Page } from "@playwright/test";
import { currentRecordPin, git, runCLI, type SagaRepositories } from "./fixture-builder.js";

/** Leveled boards open with the level independent of zoom. Tests written for
 * zoom-driven levels turn on Follow zoom first, keeping keyboard focus where it was. */
export async function followZoom(page: Page) {
  await page.evaluate(() => {
    const button = document.querySelector<HTMLButtonElement>("[data-abstraction-lock]");
    if (!button || button.getAttribute("aria-pressed") === "true") return;
    const previous = document.activeElement as HTMLElement | null;
    button.click();
    previous?.focus?.({ preventScroll: true });
  });
}

export const abstractionBoardIDs = { ordinary: "abstraction-ordinary", one: "abstraction-one", many: "abstraction-many" } as const;
export const abstractionLevels = [
  { id: "landscape", name: "Landscape", zoom: .5 },
  { id: "systems", name: "Systems", zoom: 1 },
  { id: "services", name: "Services", zoom: 2 },
  { id: "internals", name: "Internals", zoom: 4 }
];

/** Production data for reader Tasks, not the earlier interaction prototype.
 * Every source pin comes from the real CLI; repeated instances retain one pin.
 */
export function authorAbstractionFixture(saga: SagaRepositories) {
  const run = (...args: string[]) => {
    const result = runCLI(saga, args, saga.sagaRepo);
    if (result.status !== 0) throw new Error(args.join(" ") + "\n" + result.stdout + result.stderr);
    return result.stdout;
  };
  const file = (name: string, value: unknown) => {
    const path = join(saga.root, "abstraction-" + name + ".json");
    writeFileSync(path, JSON.stringify(value, null, 2)); return path;
  };
  const pin = (kind: string, id: string) => currentRecordPin(saga, kind, id);
  run("inventory", "adopt-format", "--format", "2", saga.sagaRoot);
  run("data-entity", "add", "--id", "abstraction-record", "--from", file("entity", {
    name: "Saved identity", explanation: "A persistent record in the reader fixture.", intent: "proposed", baseline: "none",
    fields: [{ id: "id", name: "id", type: "uuid" }]
  }), "--repo", saga.sourceRepo, saga.sagaRoot);
  const entity = pin("data-entity", "abstraction-record");
  const legacy = { version: 1, width: 300, height: 180, elements: [
    { id: "leaf-record", kind: "node", shape: "entity", label: "Saved record", x: 10, y: 10, width: 280, height: 150, style: "normal", source: entity, visibility: "detail", summary: "Legacy summary", fields: [{ name: "id", type: "uuid" }] }
  ] };
  run("erd", "add", "--id", "abstraction-leaf", "--from", file("leaf", { name: "Legacy leaf", explanation: "An exact legacy source, fixed to detail inside an opted-in appearance.", directory: [entity], diagram: legacy }), "--repo", saga.sourceRepo, saga.sagaRoot);
  const leaf = pin("erd", "abstraction-leaf");
  const prototype = join(saga.root, "abstraction-counter"); mkdirSync(prototype);
  writeFileSync(join(prototype, "index.html"), '<!doctype html><meta name="viewport" content="width=device-width"><style>body{font:20px system-ui;padding:24px}button{font:inherit;padding:12px}</style><h1>Persistent counter</h1><button id="increment">Count: 0</button><script>let n=0;document.querySelector("button").onclick=e=>e.target.textContent="Count: "+(++n)</script>');
  run("prototype", "add-html", "--feature", "wave-one", "--id", "abstraction-counter", "--title", "Persistent counter", "--state", "ready", "--source", prototype, saga.sagaRoot);
  const counter = JSON.parse(run("query", "prototype", "--saga", saga.sagaRoot, "--prototype", "abstraction-counter")).data.prototype;
  const rich = { version: 1, width: 900, height: 600, abstraction: { version: 1, initial_level: "child-detail", levels: [
    { id: "child-overview", name: "Child overview", zoom: 1 }, { id: "child-detail", name: "Child detail", zoom: 2 }
  ] }, elements: [
    { id: "child-summary", kind: "node", shape: "rect", label: "Child summary", x: 0, y: 0, width: 900, height: 600, style: "normal", abstraction: { through: "child-overview" } },
    { id: "rich-detail", kind: "node", shape: "rect", label: "Rich detail", x: 20, y: 30, width: 220, height: 200, style: "normal", abstraction: { from: "child-detail", expands: "child-summary" } },
    { id: "child-counter", kind: "prototype", label: "Child counter", x: 600, y: 40, width: 280, height: 500, style: "primary", source: { target: counter.target, revision: counter.content_digest }, abstraction: { from: "child-detail", expands: "child-summary" } },
    { id: "nested", kind: "frame", label: "Legacy leaf", x: 280, y: 120, width: 300, height: 180, style: "normal", source: leaf, detail_scale: 99, abstraction: { from: "child-detail", expands: "child-summary" } },
    { id: "local-link", kind: "connection", from: "rich-detail", to: "nested/leaf-record", x: 0, y: 0, style: "normal", abstraction: { from: "child-detail" } },
    { id: "shared", kind: "node", shape: "rect", label: "Shared local context", x: 20, y: 330, width: 300, height: 60, style: "normal" }
  ] };
  run("erd", "add", "--id", "abstraction-rich", "--from", file("rich", { name: "Rich source", explanation: "Two local levels with a nested pinned legacy frame.", directory: [entity], diagram: rich }), "--repo", saga.sourceRepo, saga.sagaRoot);
  const source = pin("erd", "abstraction-rich");
  const boards = {
    ordinary: { version: 1, width: 1600, height: 1000, elements: [
      { id: "ordinary-frame", kind: "frame", label: "Ordinary frame", x: 100, y: 100, width: 900, height: 540, style: "normal", source: leaf },
      { id: "ordinary-plain", kind: "node", shape: "rect", label: "Ordinary board", x: 100, y: 750, width: 600, height: 150, style: "normal" }
    ] },
    one: { version: 1, width: 1600, height: 1100, viewport: { x: 50, y: 50, width: 1400, height: 950 }, abstraction: { version: 1, levels: [{ id: "only", name: "One level", zoom: 1 }] }, elements: [
      { id: "frozen-one", kind: "frame", label: "Frozen rich source", x: 100, y: 100, width: 900, height: 600, style: "normal", source },
      { id: "one-plain", kind: "node", shape: "rect", label: "One level still zooms", x: 100, y: 800, width: 600, height: 150, style: "normal" }
    ] },
    many: { version: 1, width: 3200, height: 2000, viewport: { x: 300, y: 100, width: 2200, height: 1700 }, abstraction: { version: 1, initial_level: "systems", levels: abstractionLevels.map(level=>({...level})) }, elements: [
      { id: "checkout-summary", kind: "node", shape: "rect", label: "Checkout summary", x: 400, y: 200, width: 900, height: 600, style: "normal", abstraction: { through: "landscape" } },
      { id: "mapped", kind: "frame", label: "Mapped checkout", x: 400, y: 200, width: 900, height: 600, style: "normal", source, detail_scale: 99, abstraction: { from: "systems", expands: "checkout-summary", level_map: { "child-overview": "systems", "child-detail": "services" } } },
      { id: "frozen", kind: "frame", label: "Frozen checkout", x: 1550, y: 200, width: 900, height: 600, style: "normal", source },
      { id: "identity", kind: "node", shape: "entity", label: "Identity", x: 400, y: 1000, width: 480, height: 240, style: "normal", fields: [{ name: "id", type: "uuid" }] },
      { id: "plain", kind: "node", shape: "rect", label: "Plain element, no evidence", x: 1550, y: 1100, width: 500, height: 200, style: "normal" },
      { id: "context", kind: "group", label: "Unbounded context group", x: 2500, y: 1000, style: "normal" },
      { id: "context-mark", parent: "context", kind: "node", shape: "rect", label: "Context mark", x: 0, y: 0, width: 300, height: 100, style: "normal" },
      { id: "plain-edge", kind: "edge", from: "identity", to: "plain", x: 0, y: 0, points: [{ x: 880, y: 1120 }, { x: 1550, y: 1200 }], style: "normal" },
      { id: "overview-policy", kind: "connection", from: "identity", to: "checkout-summary", x: 0, y: 0, style: "normal", abstraction: { through: "landscape" } },
      { id: "detail-policy", kind: "connection", from: "identity", to: "mapped/rich-detail", x: 0, y: 0, style: "normal", abstraction: { from: "services" } },
      { id: "counter", kind: "prototype", label: "Persistent counter", x: 400, y: 1250, width: 900, height: 500, style: "primary", source: { target: counter.target, revision: counter.content_digest } }
    ] }
  };
  for (const key of ["ordinary", "one", "many"] as const) {
    const id = abstractionBoardIDs[key];
    run("whiteboard", "publish", "--id", id, "--name", "Abstraction fixture: " + key, "--from", file(key, boards[key]), "--repo", saga.sourceRepo, saga.sagaRoot);
    run("whiteboard", "check", "--id", id, saga.sagaRoot);
  }
  git(saga.sagaRepo, "add", "."); git(saga.sagaRepo, "commit", "-m", "Publish exact abstraction reader fixture");
  return { run, boards, pins: { entity, leaf, source, counter: { target: counter.target as string, revision: counter.content_digest as string } } };
}
