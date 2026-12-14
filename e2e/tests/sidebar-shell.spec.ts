import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { expect, expectNoSeriousAccessibilityViolations, test, waitForSettledSaga } from "../support/test.js";
import { runCLI, startSagaServer, stopSagaServer } from "../support/fixture-builder.js";

test("sidebar owns one set of workspace controls through decks, code, history and empty reviews", async ({ page, sagaRepositories: repo }) => {
  const cli = (...args: string[]) => {
    const result = runCLI(repo, [...args, repo.sagaRoot]);
    expect(result.status, result.stdout + result.stderr).toBe(0);
  };
  for (const id of ["sidebar", "empty"]) cli("review", "create", "--id", id, "--base", "main", "--head", "feature/wave-one", "--title", id === "sidebar" ? "Sidebar review" : "Empty review");
  cli("plan", "create", "--id", "sidebar", "--title", "Sidebar plan");
  for (const owner of ["review", "plan"]) {
    const request = join(repo.root, owner + "-sidebar.json");
    writeFileSync(request, JSON.stringify({ version: 1, operation: "create", request_id: owner + "-sidebar", [owner]: "sidebar", expected_snapshot: "absent",
      slide: { id: "context", title: "Context", rank: 10, intent: "explain", layout: "diagram", takeaway: "Controls stay in the sidebar.", reading_order: ["navigation"] },
      diagram: { version: 1, width: 1280, height: 720, elements: [{ id: "navigation", kind: "node", shape: "rect", style: "normal", label: "Sidebar navigation", x: 100, y: 150, width: 420, height: 120 }] },
      items: [{ id: "navigation", rank: 10, kind: "node", label: "Navigation", description: "The sidebar owns navigation and view controls.", selector: { type: "element", element_id: "navigation" } }] }));
    cli("apply-slide", "--from", request);
    if (owner === "review") {
      const original = JSON.parse(readFileSync(request, "utf8"));
      for (const [index, id] of ["details", "edge", "last"].entries()) {
        const extra = { ...original, request_id: "review-" + id, slide: { ...original.slide, id, title: id === "last" ? "Last slide" : id, rank: 20 + index * 10 } };
        writeFileSync(request, JSON.stringify(extra));
        cli("apply-slide", "--from", request);
      }
    }
  }
  const server = await startSagaServer(repo);
  const go = async (path: string) => { await page.goto(server.baseURL + path); await waitForSettledSaga(page); };
  const controls = page.locator("#workspace-controls");
  const uniqueControls = async () => {
    await expect(controls).toHaveCount(1);
    await expect(page.locator("#page-tabs")).toHaveCount(1);
    await expect(controls).toBeVisible();
    await expect(page.locator(".topbar")).toHaveCount(0);
    const duplicates = await page.locator("[id]").evaluateAll(nodes => nodes.map(node => node.id).filter((id, index, ids) => ids.indexOf(id) !== index));
    expect(duplicates).toEqual([]);
  };
  try {
    await go("/features");
    await uniqueControls();
    expect((await page.locator(".sidebar").boundingBox())!.y).toBe(0);
    await expect(page.getByRole("tablist", { name: "Documentation" })).toHaveAttribute("aria-orientation", "vertical");
    await page.getByRole("tab", { name: "Saga", exact: true }).focus();
    await page.keyboard.press("ArrowDown");
    await expect(page.getByRole("tab", { name: "Documented code", exact: true })).toBeFocused();
    await page.getByRole("tab", { name: "Saga", exact: true }).click();
    await page.getByRole("navigation", { name: "Workspace sections" }).getByRole("link", { name: "Reviews", exact: true }).click();
    await waitForSettledSaga(page);
    await page.locator("#page").getByRole("link", { name: "Sidebar review", exact: true }).first().click();
    await waitForSettledSaga(page);
    await uniqueControls();
    await expect(page.locator(".review-deck-rail #workspace-controls")).toBeVisible();
    await page.setViewportSize({ width: 1024, height: 650 });
    await page.getByRole("button", { name: "Show slide: Last slide", exact: true }).click();
    await expect(page.locator('[data-deck-slide].active')).toHaveAttribute("data-slide-title", "Last slide");
    await page.setViewportSize({ width: 1440, height: 1000 });
    await page.getByRole("tab", { name: "Code Diff", exact: true }).click();
    await expect(page.locator(".sidebar #workspace-controls")).toBeVisible();
    await uniqueControls();
    await page.getByRole("tab", { name: "Deck", exact: true }).click();
    await expect(page.locator(".review-deck-rail #workspace-controls")).toBeVisible();
    await page.getByRole("navigation", { name: "Workspace sections" }).getByRole("link", { name: "Documentation", exact: true }).click();
    await waitForSettledSaga(page);
    await expect(page.locator(".sidebar #workspace-controls")).toBeVisible();
    await page.goBack(); await waitForSettledSaga(page);
    await uniqueControls();
    await expect(page.locator(".review-deck-rail #workspace-controls")).toBeVisible();
    await go("/plans/sidebar/walkthrough");
    await uniqueControls();
    await expect(page.locator("[data-plan-deck] #workspace-controls")).toBeVisible();
    await expectNoSeriousAccessibilityViolations(page);
    await go("/reviews/empty");
    await uniqueControls();
    await expect(page.locator(".sidebar #workspace-controls")).toBeVisible();
    await expectNoSeriousAccessibilityViolations(page);
    await page.setViewportSize({ width: 390, height: 844 });
    await go("/features");
    await uniqueControls();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await expectNoSeriousAccessibilityViolations(page);
  } finally { await stopSagaServer(server); }
});
