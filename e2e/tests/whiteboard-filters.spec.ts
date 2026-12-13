import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { test, expect, waitForSettledSaga, expectNoSeriousAccessibilityViolations } from '../support/test.js';
import { runCLI, startSagaServer, stopSagaServer } from '../support/fixture-builder.js';

test('search the feature combobox and combine with intent without moving the diagram', async ({ page, sagaRepositories: saga, browserEvents }) => {
  test.setTimeout(120_000);
  const run = (...args: string[]) => {
    const result = runCLI(saga, args);
    if (result.status !== 0) throw new Error(args.join(' ') + '\n' + result.stdout + result.stderr);
    return result.stdout;
  };
  run('feature', 'add', '--id', 'filter-other', '--title', 'Other feature', saga.sagaRoot);
  for (const [id, feature, title] of [
    ['filter-one', 'wave-one', 'Read the proposal'],
    ['filter-two', 'filter-other', 'Inspect implementation'],
    ['filter-three', 'wave-one', 'Review delivery']
  ]) run('story', 'add', '--feature', feature, '--id', id, '--title', title, '--statement', 'The reader can focus the design.', saga.sagaRoot);
  const first = 'urn:change-saga:wave-one:story:filter-one', second = 'urn:change-saga:wave-one:story:filter-two', third = 'urn:change-saga:wave-one:story:filter-three';
  const node = (id: string, x: number, extra: object = {}) => ({ id, kind: 'node', shape: 'rect', label: id, x, y: 100, width: 190, height: 90, style: 'normal', ...extra });
  const doc = { version: 1, width: 1200, height: 700,
    abstraction: { version: 1, levels: [{ id: 'overview', name: 'Overview', zoom: 1 }, { id: 'detail', name: 'Detail', zoom: 2 }] },
    elements: [
      { id: 'scope', kind: 'group', style: 'normal', x: 0, y: 0, intent: 'proposed' },
      node('draft', 40, { parent: 'scope', stories: [first] }),
      node('built', 270, { parent: 'scope', intent: 'implemented', stories: [third] }),
      node('record', 500, { record: second }),
      node('future-detail', 740, { intent: 'proposed', stories: [second], abstraction: { from: 'detail' } }),
      { id: 'link', kind: 'connection', intent: 'proposed', stories: [first], from: 'scope/draft', to: 'scope/built', x: 0, y: 0, style: 'normal' }
    ] };
  const file = join(saga.root, 'filter-board.json'); writeFileSync(file, JSON.stringify(doc));
  run('whiteboard', 'publish', '--id', 'filters', '--name', 'Story filters', '--from', file, saga.sagaRoot);
  const server = await startSagaServer(saga, null);
  try {
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await page.goto(server.baseURL + '/technical/whiteboards/filters'); await waitForSettledSaga(page);
    const board = page.locator('[data-whiteboard-view]');
    await expect(board).toHaveAttribute('data-whiteboard-ready', 'true');
    const draft = board.locator('[data-instance-path="scope/draft"]'), built = board.locator('[data-instance-path="scope/built"]');
    const record = board.locator('[data-instance-path="record"]'), link = board.locator('[data-instance-path="link"]');
    const scopeOption = (urn: string) => board.locator('[data-whiteboard-scope-option="' + urn + '"]');
    await expect(draft).toHaveAttribute('data-intent', 'proposed');
    await expect(built.locator('[data-intent-badge]')).toHaveText('Implemented');
    const count = board.locator('[data-whiteboard-filter-count]'); await expect(count).toHaveText('5 of 5 elements match');
    const geometry = await draft.boundingBox();
    const camera = await board.locator('[data-whiteboard-viewport] > svg').getAttribute('viewBox');
    await board.locator('.whiteboard-filters > summary').click();
    const search = board.getByRole('combobox', { name: 'Search features', exact: true });
    await expect(board.getByRole('combobox', { name: 'Group by', exact: true })).toHaveCount(0);
    await expect(scopeOption(first)).toHaveCount(0);
    const wave = scopeOption('urn:change-saga:wave-one:feature:wave-one');
    const other = scopeOption('urn:change-saga:wave-one:feature:filter-other');
    const list = board.getByRole('listbox', { name: 'Features', exact: true });
    await expect(search).toHaveAttribute('aria-expanded', 'false');
    await expect(list).toBeHidden();
    await search.focus();
    await expect(search).toHaveAttribute('aria-expanded', 'true');
    await expect(wave).toBeVisible();
    await search.fill('wave');
    await expect(other).toBeHidden();
    await search.press('Enter');
    await expect(wave).toHaveAttribute('aria-selected', 'true');
    await expect(count).toHaveText('3 of 5 elements match');
    await expect(record).toHaveAttribute('data-filter-match', 'false');
    await expect(link).toHaveAttribute('data-filter-match', 'true');
    await expect(record.locator('rect').first()).toHaveCSS('opacity', '0.18');
    await expect(draft.locator('rect').first()).toHaveCSS('opacity', '1');
    const proposed = board.getByRole('checkbox', { name: 'Proposed', exact: true });
    await proposed.focus();
    await expect(list).toBeHidden();
    await page.keyboard.press('Space');
    await expect(count).toHaveText('1 of 5 elements match');
    await board.getByRole('checkbox', { name: 'Implemented', exact: true }).check();
    await expect(count).toHaveText('3 of 5 elements match');
    await search.fill('other');
    await other.click();
    await expect(count).toHaveText('3 of 5 elements match');
    await board.getByRole('checkbox', { name: 'Unspecified', exact: true }).check();
    await expect(count).toHaveText('4 of 5 elements match');
    await search.press('Escape');
    await board.getByRole('button', { name: 'Remove Wave One', exact: true }).click();
    await expect(count).toHaveText('1 of 5 elements match');
    await expect(wave).toHaveAttribute('aria-selected', 'false');
    await expect(board.getByRole('button', { name: 'Remove Other feature', exact: true })).toBeVisible();
    await expect(list).toBeHidden();
    await search.fill('wave'); await wave.click();
    await expect(count).toHaveText('4 of 5 elements match');
    // Close keeps the chosen features and intent active, and returns keyboard focus.
    const filters = board.locator('.whiteboard-filters');
    const filterToggle = filters.locator(':scope > summary');
    await board.getByRole('button', { name: 'Close filters', exact: true }).click();
    await expect(filters).not.toHaveAttribute('open', '');
    await expect(filterToggle).toBeFocused();
    await expect(count).toHaveText('4 of 5 elements match');
    await filterToggle.click();
    await expect(board.getByRole('button', { name: 'Remove Wave One', exact: true })).toBeVisible();
    expect(await draft.boundingBox()).toEqual(geometry);
    await expect(board.locator('[data-whiteboard-viewport] > svg')).toHaveAttribute('viewBox', camera!);
    await board.getByRole('button', { name: 'Clear filters', exact: true }).click();
    await expect(count).toHaveText('5 of 5 elements match');
    await expect(record.locator('rect').first()).toHaveCSS('opacity', '1');
    await expect(board.locator('[data-filter-match="false"]')).toHaveCount(0);
    await expect(search).toHaveValue('');
    await expect(list).toBeHidden();
    await search.focus();
    await search.fill('no such feature');
    await expect(board.getByText('No matches.', { exact: true })).toBeVisible();
    await search.press('Escape');
    await expect(search).toHaveAttribute('aria-expanded', 'false');
    await expect(list).toBeHidden();
    // Clicking an already focused input reopens its normal dropdown.
    await search.click(); await search.fill('other');
    await search.press('ArrowDown'); await search.press('Enter');
    await expect(count).toHaveText('1 of 5 elements match');
    await expectNoSeriousAccessibilityViolations(page, '[data-whiteboard-view]');
    await search.press('Escape'); await expect(list).toBeHidden();
    await search.press('Escape'); await expect(filters).not.toHaveAttribute('open', '');
    await expect(count).toHaveText('1 of 5 elements match');
    await expect(filterToggle).toBeFocused();
    await filterToggle.click();
    await board.getByRole('button', { name: 'Remove Other feature', exact: true }).focus();
    await page.keyboard.press('Enter');
    await expect(count).toHaveText('5 of 5 elements match');
    await expect(board.getByRole('list', { name: 'Selected features', exact: true })).toBeHidden();
    // Clicking outside closes the filter without clearing its state.
    await board.getByRole('button', { name: 'Fit board', exact: true }).click();
    await expect(filters).not.toHaveAttribute('open', '');
    await filterToggle.click();
    await board.getByRole('button', { name: 'Clear filters', exact: true }).click();
    await board.locator('.whiteboard-filters > summary').click();
    await board.locator('[data-abstraction-level-request]').selectOption('detail');
    await expect(count).toHaveText('6 of 6 elements match');
    expect(browserEvents.filter(event => event.startsWith('pageerror:'))).toEqual([]);
  } finally { await stopSagaServer(server); }
});
