// tests/e2e/feed-baby-food-choices.spec.js
// A type can have a list to pick from when logging it: Feed Baby's solids
// pick a food ("banana"), which Manage edits as text separated by commas.
// The feed records the food beside its amount, and recent feeds and Activity
// name it.

import { test, expect } from '@playwright/test';

function uniqueEmail() {
  return `e2e-foods-${Date.now()}-${Math.random().toString(36).slice(2, 6)}@test.com`;
}

async function setupWithChores(page) {
  await page.goto('/register');
  await page.waitForSelector('#register-form');
  await page.fill('#reg-email', uniqueEmail());
  await page.fill('#reg-password', 'test123456');
  await page.click('button[type="submit"]');
  await page.waitForSelector('#hh-indicator:not([hidden])', { timeout: 10000 });
  const csrf = (await page.context().cookies()).find(c => c.name === 'nabu_csrf')?.value || '';
  await page.request.post('/api/household', { data: { name: `Foods ${Date.now()}` }, headers: { 'X-CSRF-Token': csrf } });
  await page.request.post('/api/chores/seed-defaults', { headers: { 'X-CSRF-Token': csrf } });
  await page.reload();
  await page.waitForSelector('.home-grid', { timeout: 15000 });
  const chores = (await (await page.request.get('/api/chores')).json()).chores || [];
  return { csrf, feed: chores.find(c => c.name === 'Feed Baby') };
}

const FORMULA = '🍼 formula';
const SOLIDS = '🥣 solids';

const chip = (page, label) => page.locator(`.bottom-sheet [data-action="toggle-indicator"][data-label="${label}"]`);
const ownAmount = (page, label) => page.locator(`.indicator-own-amount[data-indicator="${label}"]`);
const food = (page, label = SOLIDS) => page.locator(`.indicator-choice-select[data-indicator="${label}"]`);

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

async function cancelManage(page) {
  await page.click('.chore-edit-sheet [data-action="close-sheet"]');
  await expect(page.locator('.chore-edit-sheet')).toHaveCount(0);
}

// Adds solids to Feed Baby with an amount setting and a list of foods.
async function addSolids(page, feed, unit, foods) {
  await openManage(page, feed);
  await page.click('[data-action="add-indicator-label"]');
  const added = page.locator('#indicator-labels-list .indicator-chip-row').last();
  await added.locator('.indicator-label-input').fill(SOLIDS);
  await added.locator('.indicator-unit-select').selectOption(unit);
  // A type without choices offers to add them.
  await expect(added.locator('.indicator-choices-input')).toHaveCount(0);
  await added.locator('[data-action="show-type-choices"]').click();
  await expect(added.locator('.indicator-choices-input')).toBeFocused();
  await added.locator('.indicator-choices-input').fill(foods);
  await saveManage(page);
}

async function saveLog(page) {
  const saved = page.waitForResponse(r => /\/api\/logs(\/\d+)?$/.test(new URL(r.url()).pathname) && ['POST', 'PATCH'].includes(r.request().method()));
  await page.click('[data-action="save-log"]');
  const response = await saved;
  expect(response.ok()).toBe(true);
  return response;
}

async function closeSheet(page) {
  await page.click('.bottom-sheet .sheet-cancel-btn');
  await expect(page.locator('.bottom-sheet')).toHaveCount(0);
}

async function latestFeed(page, feed) {
  const body = await (await page.request.get('/api/logs/latest-per-chore')).json();
  return body.latestLogs[feed.id];
}

async function feedChore(page, feed) {
  return (await (await page.request.get('/api/chores')).json()).chores.find(c => c.id === feed.id);
}

test.describe('Feed Baby food choices', () => {
  test('solids pick a food from the list Manage keeps, beside their amount', async ({ page }) => {
    const { feed } = await setupWithChores(page);
    await addSolids(page, feed, 'bites', ' banana, avocado,, Banana, oatmeal ');
    expect((await feedChore(page, feed)).indicatorOptions[SOLIDS]).toEqual({ unit: 'bites', choices: ['banana', 'avocado', 'oatmeal'] });

    // Manage shows the list as the text it keeps.
    await openManage(page, feed);
    await expect(typeRow(page, SOLIDS).locator('.indicator-choices-input')).toHaveValue('banana, avocado, oatmeal');
    await cancelManage(page);

    // The food is off until solids is on.
    await openFeedSheet(page, feed);
    await expect(food(page)).toBeDisabled();
    await expect(food(page).locator('option')).toHaveText(['Choose…', 'banana', 'avocado', 'oatmeal']);
    await expect(food(page, FORMULA)).toHaveCount(0);
    // A solids-only feed: formula, preselected by default, goes off.
    await expect(chip(page, FORMULA)).toHaveAttribute('aria-pressed', 'true');
    await chip(page, FORMULA).click();
    await chip(page, SOLIDS).click();
    await expect(food(page)).toBeEnabled();
    await food(page).selectOption('avocado');
    await ownAmount(page, SOLIDS).fill('3');
    const post = await saveLog(page);
    expect(post.request().postDataJSON().indicatorChoices).toEqual({ [SOLIDS]: 'avocado' });
    const saved = await latestFeed(page, feed);
    expect(saved.indicatorChoices).toEqual({ [SOLIDS]: 'avocado' });
    expect(saved.indicatorAmounts).toEqual({ [SOLIDS]: { amount: 3, unit: 'bites' } });

    // After a reload, the next feed starts from it, and the recent feed names it.
    await page.reload();
    await page.waitForSelector('.home-grid', { timeout: 15000 });
    await openFeedSheet(page, feed);
    await expect(food(page)).toHaveValue('avocado');
    await expect(page.locator('.recent-entry-chip').first()).toHaveText(`${SOLIDS} avocado 3 bites`);
    await closeSheet(page);

    // Activity names the food, and editing the feed changes it.
    await page.click('[data-nav="activity"]');
    const row = page.locator(`.hist-row[data-log-id="${saved.id}"]`);
    await expect(row).toContainText('🥣 avocado 3 bites');
    await row.click();
    await expect(food(page)).toHaveValue('avocado');
    await food(page).selectOption('banana');
    await saveLog(page);
    await expect(row).toContainText('🥣 banana 3 bites');
    expect((await latestFeed(page, feed)).indicatorChoices).toEqual({ [SOLIDS]: 'banana' });
  });

  test('a type without an amount takes only its food, and leaving it off records none', async ({ page }) => {
    const { feed } = await setupWithChores(page);
    await addSolids(page, feed, 'none', 'pear, rice cereal');

    await openFeedSheet(page, feed);
    const solidsRow = page.locator('.indicator-row').filter({ has: food(page) });
    await expect(solidsRow.locator('input')).toHaveCount(0);
    await chip(page, SOLIDS).click();
    await food(page).selectOption('rice cereal');
    // Changing your mind: solids off again takes the food with it.
    await chip(page, SOLIDS).click();
    await expect(food(page)).toBeDisabled();
    if (await chip(page, FORMULA).getAttribute('aria-pressed') !== 'true') await chip(page, FORMULA).click();
    const post = await saveLog(page);
    expect(post.request().postDataJSON().indicatorChoices).toBeUndefined();
    const saved = await latestFeed(page, feed);
    expect(saved.indicators).toEqual([FORMULA]);
    expect(saved.indicatorChoices).toBeUndefined();

    await openFeedSheet(page, feed);
    await chip(page, FORMULA).click();
    await chip(page, SOLIDS).click();
    await food(page).selectOption('pear');
    await saveLog(page);
    expect((await latestFeed(page, feed)).indicatorChoices).toEqual({ [SOLIDS]: 'pear' });
    await page.click('[data-nav="activity"]');
    await expect(page.locator('.hist-row').first()).toContainText('🥣 pear');
  });

  test('Manage cancels unsaved foods, and the server rejects a bad one', async ({ page }) => {
    const { csrf, feed } = await setupWithChores(page);
    await addSolids(page, feed, 'bites', 'banana');
    await openManage(page, feed);
    await typeRow(page, SOLIDS).locator('.indicator-choices-input').fill('banana, kiwi');
    await cancelManage(page);
    expect((await feedChore(page, feed)).indicatorOptions[SOLIDS].choices).toEqual(['banana']);

    const bad = await page.request.patch(`/api/chores/${feed.id}`, {
      data: { indicatorOptions: { [SOLIDS]: { choices: ['x'.repeat(31)] } } }, headers: { 'X-CSRF-Token': csrf },
    });
    expect(bad.status()).toBe(400);
    const badLog = await page.request.post('/api/logs', {
      data: { choreId: feed.id, indicators: [SOLIDS], indicatorChoices: { [SOLIDS]: 'ban\nana' } }, headers: { 'X-CSRF-Token': csrf },
    });
    expect(badLog.status()).toBe(400);
  });
});
