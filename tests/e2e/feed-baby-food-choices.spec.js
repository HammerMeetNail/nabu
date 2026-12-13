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
// A type's foods are one field that opens a list to tick them in: on a touch
// screen (as these tests run, but for the mouse block below) the phone's own,
// from a multiple select over the field; with a mouse, one under it. The
// select holds the picks either way.
const foods = (page, label = SOLIDS) => page.locator(`.indicator-choices[data-indicator="${label}"]`);
const foodField = (page, label = SOLIDS) => foods(page, label).locator('.choice-field');
const foodText = (page, label = SOLIDS) => foods(page, label).locator('.choice-field-text');
const foodSelect = (page, label = SOLIDS) => foods(page, label).locator('select.indicator-choice-select');
const picked = (page, label = SOLIDS) => foodSelect(page, label).locator('option:checked');
// Ticks or unticks a food, in whichever list the sheet has.
const food = (page, name, label = SOLIDS) => ({
  click: async () => {
    const group = foods(page, label);
    if (await group.locator('.choice-menu').count()) {
      if (await group.locator('.choice-menu').isHidden()) await foodField(page, label).click();
      await group.locator(`.choice-menu input[value="${name}"]`).click();
      return;
    }
    const now = await foodSelect(page, label).evaluate(el => [...el.selectedOptions].map(o => o.value));
    await foodSelect(page, label).selectOption(now.includes(name) ? now.filter(v => v !== name) : [...now, name]);
  },
});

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
    await expect(foodSelect(page).locator('option')).toHaveText(['carrot', 'chicken', 'oatmeal']);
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
    await expect(foodText(page)).toHaveText('carrot, chicken');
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
    await expect(foodText(page)).toHaveText('carrot, chicken');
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
    await expect(foodText(page)).toHaveText('chicken, oatmeal');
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
// On a touch screen the phone's own list picks the foods: the select lies over
// the field, and the field shows what it picked.
// With a mouse the list drops down from the field, over the sheet.
test.describe('Feed Baby food choices with a mouse', () => {
  test.use({ hasTouch: false });

  // However many foods solids offers, they take one line of the sheet; the
  // list drops down over the sheet and scrolls.
  test('a long list of foods is one field, and its list scrolls', async ({ page }) => {
    const { feed } = await setupWithChores(page);
    const many = Array.from({ length: 24 }, (_, i) => `food ${i + 1}`);
    await addSolids(page, feed, 'bites', many.join(', '));
    await openFeedSheet(page, feed);
    await chip(page, SOLIDS).click();
    const sheet = page.locator('.bottom-sheet');
    const before = await sheet.evaluate(el => el.scrollHeight);
    expect((await foodField(page).boundingBox()).height).toBeLessThanOrEqual(46);
    await expect(foodText(page)).toHaveText('Choose…');
    await foodField(page).click();
    await expect(foodField(page)).toHaveAttribute('aria-expanded', 'true');
    const menu = foods(page).locator('.choice-menu');
    await expect(menu).toBeVisible();
    // It fits in the sheet's visible part, above its Log row.
    const [sheetBox, menuBox, logBox] = [await sheet.boundingBox(), await menu.boundingBox(), await page.locator('.bottom-sheet .sheet-actions').boundingBox()];
    expect(menuBox.y).toBeGreaterThanOrEqual(sheetBox.y);
    expect(menuBox.y + menuBox.height).toBeLessThanOrEqual(logBox.y + 1);
    // Tab out of the list closes it too.
    await menu.locator('input').last().focus();
    await page.keyboard.press('Tab');
    await expect(menu).toBeHidden();
    await foodField(page).click();
    await expect(menu).toBeVisible();
    expect(await menu.evaluate(el => el.scrollHeight > el.clientHeight)).toBe(true);
    await menu.locator('input[value="food 20"]').click();
    await menu.locator('input[value="food 2"]').click();
    // Safari doesn't focus a checkbox it clicks: focus going nowhere keeps the
    // list open, so the next tick lands in it.
    await page.evaluate(() => document.activeElement.blur());
    await expect(menu).toBeVisible();
    // Picks show in the order solids offers them.
    await expect(foodText(page)).toHaveText('food 2, food 20');
    // Escape closes it, back on the field, and leaves the sheet open.
    await page.keyboard.press('Escape');
    await expect(menu).toBeHidden();
    await expect(foodField(page)).toBeFocused();
    await expect(sheet).toBeVisible();
    await foodField(page).click();
    await expect(menu).toBeVisible();
    // A tap elsewhere closes it; the sheet is no longer than before.
    await page.locator('.bottom-sheet .sheet-title, .bottom-sheet h2').first().click();
    await expect(menu).toBeHidden();
    await expect(foodField(page)).toHaveAttribute('aria-expanded', 'false');
    expect(await sheet.evaluate(el => el.scrollHeight)).toBe(before);
    const post = await saveLog(page);
    expect(post.request().postDataJSON().indicatorChoiceLists).toEqual({ [SOLIDS]: ['food 2', 'food 20'] });
  });
});

test.describe('Feed Baby food choices on a touch screen', () => {
  test.use({ hasTouch: true, isMobile: true, viewport: { width: 402, height: 874 } });

  test("the phone's own list picks several foods", async ({ page }) => {
    const { feed } = await setupWithChores(page);
    await addSolids(page, feed, 'bites', 'carrot, chicken, pear');
    await openFeedSheet(page, feed);
    if (await chip(page, FORMULA).getAttribute('aria-pressed') === 'true') await chip(page, FORMULA).click();
    await chip(page, SOLIDS).click();
    const select = foods(page).locator('select.indicator-choice-select');
    await expect(foods(page)).toHaveClass(/indicator-choices--native/);
    await expect(foods(page).locator('.choice-menu')).toHaveCount(0);
    // The select covers the field, so a tap on the field reaches it.
    const [field, over] = [await foodField(page).boundingBox(), await select.boundingBox()];
    expect(over).toEqual(field);
    expect(await select.evaluate(el => {
      const r = el.getBoundingClientRect();
      return el.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2));
    })).toBe(true);
    await select.selectOption(['carrot', 'pear']);
    await expect(foodText(page)).toHaveText('carrot, pear');
    await ownAmount(page, SOLIDS).fill('2');
    const post = await saveLog(page);
    expect(post.request().postDataJSON().indicatorChoiceLists).toEqual({ [SOLIDS]: ['carrot', 'pear'] });
    expect((await latestFeed(page, feed)).indicatorChoiceLists).toEqual({ [SOLIDS]: ['carrot', 'pear'] });
  });
});

