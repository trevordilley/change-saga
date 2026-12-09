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
