// tests/e2e/feed-baby-type-options.spec.js
// Feed Baby's types can be hidden from new logs without losing the logs that
// used them, can count their amount in a unit of their own ("bites" of
// solids) or take no amount, and the log sheet offers whole recent feeds.

import { test, expect } from '@playwright/test';
import { rerender } from './review-fixtures.js';

function uniqueEmail() {
  return `e2e-types-${Date.now()}-${Math.random().toString(36).slice(2, 6)}@test.com`;
}

async function setupWithChores(page) {
  await page.goto('/register');
  await page.waitForSelector('#register-form');
  await page.fill('#reg-email', uniqueEmail());
  await page.fill('#reg-password', 'test123456');
  await page.click('button[type="submit"]');
  await page.waitForSelector('#hh-indicator:not([hidden])', { timeout: 10000 });
  const csrf = (await page.context().cookies()).find(c => c.name === 'nabu_csrf')?.value || '';
  await page.request.post('/api/household', { data: { name: `Types ${Date.now()}` }, headers: { 'X-CSRF-Token': csrf } });
  await page.request.post('/api/chores/seed-defaults', { headers: { 'X-CSRF-Token': csrf } });
  await page.reload();
  await page.waitForSelector('.home-grid', { timeout: 15000 });
  const chores = (await (await page.request.get('/api/chores')).json()).chores || [];
  return { csrf, feed: chores.find(c => c.name === 'Feed Baby') };
}

const FORMULA = '🍼 formula';
const BREAST = '🤱 breast';
const SOLIDS = '🥣 solids';

const chip = (page, label) => page.locator(`.bottom-sheet [data-action="toggle-indicator"][data-label="${label}"]`);
const volume = (page, label) => page.locator(`.indicator-volume-select[data-indicator="${label}"]`);
const ownAmount = (page, label) => page.locator(`.indicator-own-amount[data-indicator="${label}"]`);

async function openFeedSheet(page, feed) {
  await page.locator(`.home-chore-card[data-home-chore-id="${feed.id}"]`).click();
  await expect(page.locator('.bottom-sheet [data-action="save-log"]')).toBeVisible({ timeout: 5000 });
}

async function openManage(page, feed) {
  await openFeedSheet(page, feed);
  await page.click(`.sheet-manage-btn[data-chore-id="${feed.id}"]`);
  await expect(page.locator('.chore-edit-sheet')).toBeVisible({ timeout: 5000 });
}

function typeRow(page, label) {
  return page.locator('#indicator-labels-list .indicator-chip-row').filter({
    has: page.locator(`.indicator-label-input[value="${label}"]`),
  });
}

async function saveManage(page) {
  const saved = page.waitForResponse(r => /\/api\/chores\/\d+$/.test(new URL(r.url()).pathname) && r.request().method() === 'PATCH');
  await page.click('[data-action="save-chore"]');
  expect((await saved).ok()).toBe(true);
  await expect(page.locator('.chore-edit-sheet')).toHaveCount(0, { timeout: 5000 });
}

async function addSolidsInBites(page, feed) {
  await openManage(page, feed);
  await page.click('[data-action="add-indicator-label"]');
  const added = page.locator('#indicator-labels-list .indicator-chip-row').last();
  await added.locator('.indicator-label-input').fill(SOLIDS);
  await added.locator('.indicator-unit-select').selectOption('bites');
  await saveManage(page);
}

// Saves the open log sheet and waits for the server to take it.
async function saveLog(page) {
  const saved = page.waitForResponse(r => /\/api\/logs(\/\d+)?$/.test(new URL(r.url()).pathname) && ['POST', 'PATCH'].includes(r.request().method()));
  await page.click('[data-action="save-log"]');
  expect((await saved).ok()).toBe(true);
}

async function closeSheet(page) {
  await page.click('.bottom-sheet .sheet-cancel-btn');
  await expect(page.locator('.bottom-sheet')).toHaveCount(0);
}

async function latestFeed(page, feed) {
  const body = await (await page.request.get('/api/logs/latest-per-chore')).json();
  return body.latestLogs[feed.id];
}

test.describe('Feed Baby types', () => {
  test('hiding a type leaves it off new logs but keeps the logs that used it', async ({ page }) => {
    const { csrf, feed } = await setupWithChores(page);
    // An older breast feed.
    const old = await (await page.request.post('/api/logs', {
      data: { choreId: feed.id, indicators: [BREAST], indicatorVolumes: { [BREAST]: 60 }, completedAt: new Date(Date.now() - 3600e3).toISOString() },
      headers: { 'X-CSRF-Token': csrf },
    })).json();

    await openManage(page, feed);
    const breastRow = typeRow(page, BREAST);
    await breastRow.locator('.indicator-shown-toggle').uncheck();
    await expect(breastRow.locator('[data-action="toggle-indicator-default"]')).toBeDisabled();
    await saveManage(page);

    const chores = (await (await page.request.get('/api/chores')).json()).chores;
    expect(chores.find(c => c.id === feed.id).indicatorOptions).toEqual({ [BREAST]: { hidden: true } });

    // A new log offers formula only, even though the last log was breast.
    await openFeedSheet(page, feed);
    await expect(chip(page, FORMULA)).toBeVisible();
    await expect(chip(page, BREAST)).toHaveCount(0);
    await closeSheet(page);

    // The old breast feed is still there, and editing it keeps breast.
    await page.click('[data-nav="activity"]');
    const row = page.locator(`.hist-row[data-log-id="${old.log.id}"]`);
    await expect(row).toContainText('🤱 60 mL');
    await row.click();
    await expect(chip(page, BREAST)).toHaveAttribute('aria-pressed', 'true');
    await expect(volume(page, BREAST)).toHaveValue('60');
    await page.fill('#log-note', 'still breast');
    await saveLog(page);
    const edited = await (await page.request.get('/api/logs/history?q=still')).json();
    expect(edited.logs[0].indicators).toEqual([BREAST]);
    expect(edited.logs[0].indicatorVolumes).toEqual({ [BREAST]: 60 });

    // Showing it again brings it back.
    await page.click('[data-nav="today"]');
    await page.waitForSelector('.home-grid', { timeout: 15000 });
    await openManage(page, feed);
    await typeRow(page, BREAST).locator('.indicator-shown-toggle').check();
    await saveManage(page);
    await openFeedSheet(page, feed);
    await expect(chip(page, BREAST)).toBeVisible();
  });

  test('a type with its own unit logs its amount in that unit, or without one', async ({ page }) => {
    const { feed } = await setupWithChores(page);
    await addSolidsInBites(page, feed);

    await openFeedSheet(page, feed);
    // Formula is the default; solids is off and its amount hidden.
    await expect(ownAmount(page, SOLIDS)).toBeHidden();
    await chip(page, SOLIDS).click();
    await expect(ownAmount(page, SOLIDS)).toBeVisible();
    await expect(page.locator('.indicator-own-field .indicator-own-unit')).toHaveText('bites');
    await expect(page.locator('.indicator-log-unit')).toHaveText(['mL', 'mL']);
    await volume(page, FORMULA).fill('200');
    await ownAmount(page, SOLIDS).fill('4');
    await saveLog(page);

    let log = await latestFeed(page, feed);
    expect(log.indicators).toEqual([FORMULA, SOLIDS]);
    expect(log.indicatorVolumes).toEqual({ [FORMULA]: 200 });
    expect(log.indicatorAmounts).toEqual({ [SOLIDS]: { amount: 4, unit: 'bites' } });

    // It survives a reload, shows on Activity, and edits in bites.
    await page.click('[data-nav="activity"]');
    const row = page.locator(`.hist-row[data-log-id="${log.id}"]`);
    await expect(row).toContainText('🍼 200 mL');
    await expect(row).toContainText('🥣 4 bites');
    await row.click();
    await expect(ownAmount(page, SOLIDS)).toHaveValue('4');
    await ownAmount(page, SOLIDS).fill('6');
    await saveLog(page);
    log = await latestFeed(page, feed);
    expect(log.indicatorAmounts).toEqual({ [SOLIDS]: { amount: 6, unit: 'bites' } });

    // Solids alone, with no amount at all, saves too.
    await page.click('[data-nav="today"]');
    await page.waitForSelector('.home-grid', { timeout: 15000 });
    await openFeedSheet(page, feed);
    for (const label of [FORMULA, SOLIDS]) {
      if (await chip(page, label).getAttribute('aria-pressed') === 'true') await chip(page, label).click();
    }
    await chip(page, SOLIDS).click();
    // A new log starts from the last solids amount; clearing it leaves none.
    await expect(ownAmount(page, SOLIDS)).toHaveValue('6');
    await ownAmount(page, SOLIDS).fill('');
    await saveLog(page);
    log = await latestFeed(page, feed);
    expect(log.indicatorAmounts ?? {}).toEqual({});
    expect(log.indicatorVolumes ?? {}).toEqual({});
  });

  test('a type set to "No amount" has no amount field', async ({ page }) => {
    const { feed } = await setupWithChores(page);
    await openManage(page, feed);
    await typeRow(page, BREAST).locator('.indicator-unit-select').selectOption('none');
    await saveManage(page);
    await openFeedSheet(page, feed);
    await chip(page, BREAST).click();
    const breastRow = page.locator('.indicator-row', { has: chip(page, BREAST) });
    await expect(breastRow.locator('input')).toHaveCount(0);
    await expect(volume(page, FORMULA)).toBeVisible();
  });

  test('recent feeds set the types and amounts of a past feed', async ({ page }) => {
    const { csrf, feed } = await setupWithChores(page);
    await addSolidsInBites(page, feed);
    const post = (data, minutesAgo) => page.request.post('/api/logs', {
      data: { choreId: feed.id, completedAt: new Date(Date.now() - minutesAgo * 60e3).toISOString(), ...data },
      headers: { 'X-CSRF-Token': csrf },
    });
    await post({ indicators: [FORMULA], indicatorVolumes: { [FORMULA]: 120 } }, 90);
    await post({ indicators: [SOLIDS], indicatorAmounts: { [SOLIDS]: { amount: 3, unit: 'bites' } } }, 60);
    await post({ indicators: [FORMULA], indicatorVolumes: { [FORMULA]: 90 } }, 30);

    await openFeedSheet(page, feed);
    const chips = page.locator('.recent-entry-chip');
    // The two latest feeds; the oldest (formula 120 mL) isn't offered.
    await expect(chips).toHaveText([`${FORMULA} 90 mL`, `${SOLIDS} 3 bites`]);
    // Bare numbers are gone from a type activity.
    await expect(page.locator('[data-action="set-recent-volume"]')).toHaveCount(0);

    // The last feed was formula, so formula is on; the solids entry swaps it.
    await expect(chip(page, FORMULA)).toHaveAttribute('aria-pressed', 'true');
    await chips.nth(1).click();
    await expect(chip(page, SOLIDS)).toHaveAttribute('aria-pressed', 'true');
    await expect(chip(page, FORMULA)).toHaveAttribute('aria-pressed', 'false');
    await expect(ownAmount(page, SOLIDS)).toHaveValue('3');
    await expect(volume(page, FORMULA)).toBeHidden();
    await saveLog(page);
    expect((await latestFeed(page, feed)).indicators).toEqual([SOLIDS]);
    expect((await latestFeed(page, feed)).indicatorAmounts).toEqual({ [SOLIDS]: { amount: 3, unit: 'bites' } });

    // A formula entry fills formula's amount in the sheet's unit.
    await openFeedSheet(page, feed);
    await expect(chips).toHaveText([`${SOLIDS} 3 bites`, `${FORMULA} 90 mL`]);
    await page.locator('.recent-entry-chip', { hasText: '90 mL' }).click();
    await expect(chip(page, FORMULA)).toHaveAttribute('aria-pressed', 'true');
    await expect(chip(page, SOLIDS)).toHaveAttribute('aria-pressed', 'false');
    await expect(volume(page, FORMULA)).toHaveValue('90');
    await closeSheet(page);
  });

  // Manage used to render again when reminder settings arrived, and every
  // field went back to what was saved, so an early change was lost.
  test('Manage keeps unsaved changes when it renders again', async ({ page }) => {
    const { feed } = await setupWithChores(page);
    await openManage(page, feed);
    await page.fill('#chore-edit-name', 'Feed Ada');
    await typeRow(page, BREAST).locator('.indicator-shown-toggle').uncheck();
    await page.click('[data-action="add-indicator-label"]');
    const added = page.locator('#indicator-labels-list .indicator-chip-row').last();
    await added.locator('.indicator-label-input').fill(SOLIDS);
    await added.locator('.indicator-unit-select').selectOption('bites');
    await rerender(page);
    await expect(page.locator('#chore-edit-name')).toHaveValue('Feed Ada');
    await expect(typeRow(page, BREAST).locator('.indicator-shown-toggle')).not.toBeChecked();
    await expect(typeRow(page, BREAST).locator('[data-action="toggle-indicator-default"]')).toBeDisabled();
    await expect(typeRow(page, SOLIDS).locator('.indicator-unit-select')).toHaveValue('bites');
    await saveManage(page);
    const saved = (await (await page.request.get('/api/chores')).json()).chores.find(c => c.id === feed.id);
    expect(saved.name).toBe('Feed Ada');
    expect(saved.indicatorOptions).toEqual({ [BREAST]: { hidden: true }, [SOLIDS]: { unit: 'bites' } });
  });

  test('cancelling Manage changes nothing', async ({ page }) => {
    const { feed } = await setupWithChores(page);
    await openManage(page, feed);
    await typeRow(page, BREAST).locator('.indicator-shown-toggle').uncheck();
    await page.click('.chore-edit-sheet button[data-action="close-sheet"]');
    await expect(page.locator('.chore-edit-sheet')).toHaveCount(0);
    const chores = (await (await page.request.get('/api/chores')).json()).chores;
    expect(chores.find(c => c.id === feed.id).indicatorOptions).toEqual({});
    await openFeedSheet(page, feed);
    await expect(chip(page, BREAST)).toBeVisible();
  });
});
