// tests/e2e/feed-baby-food-choices.spec.js
// A type can have a list to pick from when logging it: Feed Baby's solids
// pick foods ("carrot" and "chicken"), which Manage edits as text separated
// by commas. The feed records the foods beside the one amount, and recent
// feeds and Activity name them.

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
const foods = (page, label = SOLIDS) => page.locator(`.indicator-choices[data-indicator="${label}"]`);
const food = (page, name, label = SOLIDS) => foods(page, label).locator(`.choice-chip[data-choice="${name}"]`);
const picked = (page, label = SOLIDS) => foods(page, label).locator('.choice-chip[aria-pressed="true"]');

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
  test('solids pick any of the foods Manage keeps, beside one amount', async ({ page }) => {
    const { feed } = await setupWithChores(page);
    await addSolids(page, feed, 'bites', ' carrot, chicken,, Carrot, oatmeal ');
    expect((await feedChore(page, feed)).indicatorOptions[SOLIDS]).toEqual({ unit: 'bites', choices: ['carrot', 'chicken', 'oatmeal'] });

    // Manage shows the list as the text it keeps.
    await openManage(page, feed);
    await expect(typeRow(page, SOLIDS).locator('.indicator-choices-input')).toHaveValue('carrot, chicken, oatmeal');
    await cancelManage(page);

    // The foods are hidden until solids is on, and none is picked.
    await openFeedSheet(page, feed);
    await expect(foods(page)).toBeHidden();
    await expect(foods(page).locator('.choice-chip')).toHaveText(['carrot', 'chicken', 'oatmeal']);
    await expect(foods(page, FORMULA)).toHaveCount(0);
    // A solids-only feed: formula, preselected by default, goes off.
    await expect(chip(page, FORMULA)).toHaveAttribute('aria-pressed', 'true');
    await chip(page, FORMULA).click();
    await chip(page, SOLIDS).click();
    await expect(foods(page)).toBeVisible();
    await expect(picked(page)).toHaveCount(0);
    // Carrot and chicken; oatmeal tapped by mistake goes off again.
    await food(page, 'carrot').click();
    await food(page, 'oatmeal').click();
    await food(page, 'chicken').click();
    await food(page, 'oatmeal').click();
    await expect(picked(page)).toHaveText(['carrot', 'chicken']);
    await ownAmount(page, SOLIDS).fill('5');
    const post = await saveLog(page);
    expect(post.request().postDataJSON().indicatorChoiceLists).toEqual({ [SOLIDS]: ['carrot', 'chicken'] });
    const saved = await latestFeed(page, feed);
    expect(saved.indicatorChoiceLists).toEqual({ [SOLIDS]: ['carrot', 'chicken'] });
    // Apps from before a type could have several read them as one text.
    expect(saved.indicatorChoices).toEqual({ [SOLIDS]: 'carrot, chicken' });
    expect(saved.indicatorAmounts).toEqual({ [SOLIDS]: { amount: 5, unit: 'bites' } });

    // After a reload, the next feed starts from them, and the recent feed
    // names them.
    await page.reload();
    await page.waitForSelector('.home-grid', { timeout: 15000 });
    await openFeedSheet(page, feed);
    await expect(picked(page)).toHaveText(['carrot', 'chicken']);
    await expect(page.locator('.recent-entry-chip').first()).toHaveText(`${SOLIDS} carrot, chicken 5 bites`);
    await closeSheet(page);

    // Activity names the foods, and editing the feed changes them.
    await page.click('[data-nav="activity"]');
    const row = page.locator(`.hist-row[data-log-id="${saved.id}"]`);
    await expect(row).toContainText('🥣 carrot, chicken 5 bites');
    await row.click();
    await expect(picked(page)).toHaveText(['carrot', 'chicken']);
    await food(page, 'carrot').click();
    await food(page, 'oatmeal').click();
    await saveLog(page);
    await expect(row).toContainText('🥣 chicken, oatmeal 5 bites');
    expect((await latestFeed(page, feed)).indicatorChoiceLists).toEqual({ [SOLIDS]: ['chicken', 'oatmeal'] });

    // A recent feed puts its foods back.
    await page.click('[data-nav="today"]');
    await openFeedSheet(page, feed);
    await food(page, 'carrot').click();
    await expect(picked(page)).toHaveText(['carrot', 'chicken', 'oatmeal']);
    await page.locator('.recent-entry-chip').filter({ hasText: 'chicken, oatmeal' }).click();
    await expect(picked(page)).toHaveText(['chicken', 'oatmeal']);
  });

  test('a type without an amount takes only its foods, and leaving it off records none', async ({ page }) => {
    const { feed } = await setupWithChores(page);
    await addSolids(page, feed, 'none', 'pear, rice cereal');

    await openFeedSheet(page, feed);
    const solidsRow = page.locator('.indicator-row').filter({ has: foods(page) });
    await expect(solidsRow.locator('input')).toHaveCount(0);
    await chip(page, SOLIDS).click();
    await food(page, 'rice cereal').click();
    // Changing your mind: solids off again takes the foods with it.
    await chip(page, SOLIDS).click();
    await expect(foods(page)).toBeHidden();
    if (await chip(page, FORMULA).getAttribute('aria-pressed') !== 'true') await chip(page, FORMULA).click();
    const post = await saveLog(page);
    expect(post.request().postDataJSON().indicatorChoiceLists).toBeUndefined();
    const saved = await latestFeed(page, feed);
    expect(saved.indicators).toEqual([FORMULA]);
    expect(saved.indicatorChoiceLists).toBeUndefined();
    expect(saved.indicatorChoices).toBeUndefined();

    await openFeedSheet(page, feed);
    await chip(page, FORMULA).click();
    await chip(page, SOLIDS).click();
    await food(page, 'pear').click();
    await food(page, 'rice cereal').click();
    await saveLog(page);
    expect((await latestFeed(page, feed)).indicatorChoiceLists).toEqual({ [SOLIDS]: ['pear', 'rice cereal'] });
    await page.click('[data-nav="activity"]');
    await expect(page.locator('.hist-row').first()).toContainText('🥣 pear, rice cereal');
  });

  // The iPhone app from before lists sends one food per type, and sends back
  // the text it was given when it edits something else.
  test('an app that knows one food per type still logs and edits', async ({ page }) => {
    const { csrf, feed } = await setupWithChores(page);
    await addSolids(page, feed, 'bites', 'carrot, chicken, pear');
    const headers = { 'X-CSRF-Token': csrf };
    const created = await page.request.post('/api/logs', {
      data: { choreId: feed.id, indicators: [SOLIDS], indicatorChoices: { [SOLIDS]: 'pear' } }, headers,
    });
    expect(created.status()).toBe(201);
    let after = await latestFeed(page, feed);
    expect(after.indicatorChoiceLists).toEqual({ [SOLIDS]: ['pear'] });
    expect(after.indicatorChoices).toEqual({ [SOLIDS]: 'pear' });

    const listed = await page.request.post('/api/logs', {
      data: { choreId: feed.id, indicators: [SOLIDS], indicatorChoiceLists: { [SOLIDS]: ['carrot', 'chicken'] } }, headers,
    });
    expect(listed.status()).toBe(201);
    const log = await latestFeed(page, feed);
    expect(log.indicatorChoices).toEqual({ [SOLIDS]: 'carrot, chicken' });
    const edit = await page.request.patch(`/api/logs/${log.id}`, {
      data: { note: 'ate it all', indicators: [SOLIDS], indicatorChoices: { [SOLIDS]: 'carrot, chicken' } }, headers,
    });
    expect(edit.ok()).toBe(true);
    after = await latestFeed(page, feed);
    expect(after.note).toBe('ate it all');
    expect(after.indicatorChoiceLists).toEqual({ [SOLIDS]: ['carrot', 'chicken'] });
    const pick = await page.request.patch(`/api/logs/${log.id}`, {
      data: { indicatorChoices: { [SOLIDS]: 'pear' } }, headers,
    });
    expect(pick.ok()).toBe(true);
    after = await latestFeed(page, feed);
    expect(after.indicatorChoiceLists).toEqual({ [SOLIDS]: ['pear'] });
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
    for (const data of [
      { indicatorChoices: { [SOLIDS]: 'ban\nana' } },
      { indicatorChoiceLists: { [SOLIDS]: ['banana', 'ban\nana'] } },
      { indicatorChoiceLists: { [SOLIDS]: Array.from({ length: 31 }, (_, i) => `food ${i}`) } },
    ]) {
      const badLog = await page.request.post('/api/logs', {
        data: { choreId: feed.id, indicators: [SOLIDS], ...data }, headers: { 'X-CSRF-Token': csrf },
      });
      expect(badLog.status()).toBe(400);
    }
  });
});
