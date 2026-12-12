import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { test, expect, waitForSettledSaga, expectNoSeriousAccessibilityViolations } from '../support/test.js';
import { runCLI, startSagaServer, stopSagaServer } from '../support/fixture-builder.js';

test('story and intent filters dim paint, preserve layout and clear at the current abstraction', async ({ page, sagaRepositories: saga, browserEvents }) => {
  test.setTimeout(120_000);
  const run = (...args: string[]) => {
    const result = runCLI(saga, args);
    if (result.status !== 0) throw new Error(args.join(' ') + '\n' + result.stdout + result.stderr);
    return result.stdout;
  };
  run('feature', 'add', '--id', 'filter-other', '--title', 'Other feature', saga.sagaRoot);
  for (const id of ['filter-one', 'filter-two']) run('story', 'add', '--feature', id === 'filter-one' ? 'wave-one' : 'filter-other', '--id', id,
    '--title', id === 'filter-one' ? 'Read the proposal' : 'Inspect implementation', '--statement', 'The reader can focus the design.', saga.sagaRoot);
  const first = 'urn:change-saga:wave-one:story:filter-one', second = 'urn:change-saga:wave-one:story:filter-two';
  const node = (id: string, x: number, extra: object = {}) => ({ id, kind: 'node', shape: 'rect', label: id, x, y: 100, width: 190, height: 90, style: 'normal', ...extra });
  const doc = { version: 1, width: 1200, height: 700,
    abstraction: { version: 1, levels: [{ id: 'overview', name: 'Overview', zoom: 1 }, { id: 'detail', name: 'Detail', zoom: 2 }] },
    elements: [
      { id: 'scope', kind: 'group', style: 'normal', x: 0, y: 0, intent: 'proposed' },
      node('draft', 40, { parent: 'scope', stories: [first] }),
      node('built', 270, { parent: 'scope', intent: 'implemented', stories: [first] }),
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
    await expect(draft).toHaveAttribute('data-intent', 'proposed');
    await expect(built.locator('[data-intent-badge]')).toHaveText('Implemented');
    const count = board.locator('[data-whiteboard-filter-count]'); await expect(count).toHaveText('5 of 5 elements match');
    const geometry = await draft.boundingBox();
    const camera = await board.locator('[data-whiteboard-viewport] > svg').getAttribute('viewBox');
    await board.locator('.whiteboard-filters > summary').click();
    await board.getByRole('checkbox', { name: 'Wave One', exact: true }).check();
    await expect(count).toHaveText('3 of 5 elements match');
    await expect(record).toHaveAttribute('data-filter-match', 'false');
    await board.getByRole('checkbox', { name: 'Inspect implementation', exact: true }).check();
    await expect(count).toHaveText('4 of 5 elements match');
    await board.getByRole('button', { name: 'Clear filters', exact: true }).click();
    await expect(board.getByRole('checkbox', { name: 'Wave One', exact: true })).not.toBeChecked();
    await board.getByRole('checkbox', { name: 'Read the proposal', exact: true }).check();
    await expect(draft).toHaveAttribute('data-filter-match', 'true'); await expect(built).toHaveAttribute('data-filter-match', 'true');
    await expect(record).toHaveAttribute('data-filter-match', 'false'); await expect(link).toHaveAttribute('data-filter-match', 'true');
    await expect(record.locator('rect').first()).toHaveCSS('opacity', '0.18');
    await expect(draft.locator('rect').first()).toHaveCSS('opacity', '1'); // unmatched group never dims its matching child
    await expect(count).toHaveText('3 of 5 elements match');
    const proposed = board.getByRole('checkbox', { name: 'Proposed', exact: true });
    await proposed.focus(); await page.keyboard.press('Space');
    await expect(built).toHaveAttribute('data-filter-match', 'false'); await expect(link).toHaveAttribute('data-filter-match', 'false');
    await expect(count).toHaveText('1 of 5 elements match');
    await board.getByRole('checkbox', { name: 'Implemented', exact: true }).check();
    await expect(count).toHaveText('3 of 5 elements match');
    await board.getByRole('checkbox', { name: 'Inspect implementation', exact: true }).check();
    await board.getByRole('checkbox', { name: 'Unspecified', exact: true }).check();
    await expect(count).toHaveText('4 of 5 elements match');
    expect(await draft.boundingBox()).toEqual(geometry);
    await expect(board.locator('[data-whiteboard-viewport] > svg')).toHaveAttribute('viewBox', camera!);
    await board.getByRole('button', { name: 'Clear filters', exact: true }).click();
    await expect(count).toHaveText('5 of 5 elements match');
    await expect(record.locator('rect').first()).toHaveCSS('opacity', '1');
    await expect(board.locator('[data-filter-match="false"]')).toHaveCount(0);
    await board.locator('.whiteboard-filters > summary').click();
    await board.locator('[data-abstraction-level-request]').selectOption('detail');
    await expect(count).toHaveText('6 of 6 elements match');
    await expectNoSeriousAccessibilityViolations(page, '[data-whiteboard-view]');
    expect(browserEvents.filter(event => event.startsWith('pageerror:'))).toEqual([]);
  } finally { await stopSagaServer(server); }
});
