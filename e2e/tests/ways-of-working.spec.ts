import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { createHash } from "node:crypto";
import { expect, test, waitForSettledSaga } from "../support/test.js";
import { git, runCLI, startSagaServer, stopSagaServer, type SagaRepositories } from "../support/fixture-builder.js";

function cli(repo: SagaRepositories, ...args: string[]): void {
  const result = runCLI(repo, args);
  expect(result.status, `${args.join(" ")}\n${result.stdout}\n${result.stderr}`).toBe(0);
}

test("Ways of Working keeps defined pages, native decks and exact evidence across navigation and history", async ({ page, sagaRepositories: repo }) => {
  cli(repo, "overview", "set-standards-of-quality", "--text", "## Verify behavior {#verify}\n\nUse focused checks and human judgment.", "--subtext", "Check behavior.", "--abstract", "Evidence supports judgment.", repo.sagaRoot);
  const essay = "urn:change-saga:app:fragment:app-ways-of-working-standards-of-quality";
  // Discover the actual Saga identity instead of depending on this fixture's name.
  const overviewResult = runCLI(repo, ["query", "overview", "--saga", repo.sagaRoot, "--repo", repo.sourceRepo]);
  expect(overviewResult.status, overviewResult.stderr).toBe(0);
  const sagaID = JSON.parse(overviewResult.stdout).data.saga.id as string;
  const standards = essay.replaceAll(":app:", `:${sagaID}:`).replace("fragment:app-", `fragment:${sagaID}-`);
  cli(repo, "add-landmark", "--target", standards, "--heading-id", "verify", "--label", "Verify behavior", repo.sagaRoot);
  writeFileSync(join(repo.sourceRepo, "process.md"), "# Checks\nInspect behavior before approval.\n");
  git(repo.sourceRepo, "add", "process.md");
  git(repo.sourceRepo, "commit", "-m", "Document example review guidance");
  const commit = git(repo.sourceRepo, "rev-parse", "HEAD").trim();
  cli(repo, "cover", "--target", `${standards}:landmark:verify`, "--ref", `${commit}:process.md#L2`, "--repo", repo.sourceRepo, repo.sagaRoot);
  const digest = `sha256:${createHash("sha256").update("Inspect behavior before approval.\n").digest("hex")}`;
  for (const id of ["version-control-strategy", "reviewing-work", "releasing-work"]) {
    cli(repo, "add-deck", "--role", "ways-of-working", "--objective", "Explain the actual workflow.", repo.sagaRoot, id);
    const slideID = `process-${id}`;
    const file = join(repo.root, `${id}.json`);
    writeFileSync(file, JSON.stringify({ version: 1, operation: "create", request_id: slideID, deck: id, expected_snapshot: "absent",
      slide: { id: slideID, title: "Inspect before approval", rank: 10, section: "Human judgment", intent: "explain", layout: "diagram", takeaway: "Evidence supports judgment.", front: ["Inspect the behavior."], reading_order: ["guidance"] },
      diagram: { version: 1, width: 1280, height: 720, elements: [{ id: "guidance", kind: "node", shape: "rect", label: "Inspect behavior before approval", x: 200, y: 240, width: 800, height: 180, style: "normal" }] },
      items: [{ id: "guidance", rank: 10, kind: "node", label: "Documented review guidance", description: "The exact documentation source.", selector: { type: "element", element_id: "guidance" }, evidence: [{ version: 2, references: [{ commit, path: "process.md", start: 2, end: 2, digest, note: "The documented review step." }] }], criterion_links: [] }]
    }));
    cli(repo, "apply-slide", "--from", file, "--repo", repo.sourceRepo, repo.sagaRoot);
    const report = join(repo.root, `${id}-overview.json`);
    writeFileSync(report, JSON.stringify({ subtext: "Follow the process.", abstract: "Guidance with exact evidence.", body: "Read [the review step](annotation:step).", annotations: [{ id: "step", label: "Review step", slide: slideID }] }));
    cli(repo, "deck", "overview", "--deck", id, "--file", report, repo.sagaRoot);
  }
  const server = await startSagaServer(repo, null);
  try {
    await page.goto(server.baseURL);
    await waitForSettledSaga(page);
    const navigation = page.getByRole("navigation", { name: "Contents" });
    const area = page.locator('[data-overview-part="Ways of Working"] a');
    await area.click();
    await expect(page).toHaveURL(`${server.baseURL}/ways-of-working`);
    await expect(page.locator("[data-ways-of-working-part]")).toHaveCount(4);
    const documentIdentity = await page.evaluate(() => { (window as unknown as { wowDocument: Document }).wowDocument = document; return true; });
    expect(documentIdentity).toBe(true);
    await page.locator('[data-ways-of-working-part="Standards of Quality"] a').click();
    await expect(page.getByRole("heading", { name: "Standards of Quality", exact: true })).toBeVisible();
    await expect(page.locator("[data-essay-abstract]")).toContainText("Evidence supports judgment.");
    await expect(page.getByText("Use focused checks and human judgment.", { exact: true })).toBeVisible();
    expect(await page.evaluate(() => (window as unknown as { wowDocument: Document }).wowDocument === document)).toBe(true);
    await page.goBack();
    await expect(page.locator("[data-ways-of-working-part]")).toHaveCount(4);
    for (const title of ["Version Control Strategy", "Reviewing Work", "Releasing Work"]) {
      await page.locator(`[data-ways-of-working-part="${title}"] a`).click();
      const viewer = page.locator("#view-slides [data-deck-viewer]");
      await expect(viewer.locator("[data-deck-overview]:visible")).toContainText("Guidance with exact evidence.");
      await viewer.getByRole("button", { name: "Back", exact: true }).click();
      const active = viewer.locator("[data-deck-slide].active");
      await expect(active).toHaveAttribute("data-deck-role", "ways-of-working");
      await active.locator(".landmark-menu [data-landmark-menu-toggle]").click();
      await active.locator(".landmark-list [data-open-diffs]").first().click();
      await expect(page.locator(".diff-drawer .drawer-body")).toContainText("process.md");
      await expect(page.locator(".diff-drawer .drawer-body")).toContainText("Inspect behavior before approval.");
      await page.keyboard.press("Escape");
      await page.locator("[data-theme-toggle]").click();
      await page.locator("[data-theme-toggle]").click();
      await page.goto(server.baseURL + "/ways-of-working");
    }
    await page.goto(server.baseURL + "/ways-of-working/standards-of-quality");
    await expect(page.getByRole("heading", { name: "Standards of Quality", exact: true })).toBeVisible();
    await expect(navigation.getByRole("link", { name: "Standards of Quality", exact: true })).toHaveAttribute("aria-current", "page");
  } finally { await stopSagaServer(server); }
});
