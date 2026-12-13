// tests/e2e/log-sheet-footer.spec.js
// A log sheet keeps Cancel and Log (or Update) in view at its foot while what
// is above them scrolls, so a feed with several types, a food and recent
// entries never needs a scroll to log. Recent entries take one line.

import { test, expect } from '@playwright/test';

const FORMULA = '🍼 formula';
const SOLIDS = '🥣 solids';

function uniqueEmail() {
  return `e2e-footer-${Date.now()}-${Math.random().toString(36).slice(2, 6)}@test.com`;
}

// A Feed Baby with solids in bites from a list of foods, and two recent feeds.
async function setupFeed(page) {
  await page.goto('/register');
  await page.waitForSelector('#register-form');
  await page.fill('#reg-email', uniqueEmail());
  await page.fill('#reg-password', 'test123456');
  await page.click('button[type="submit"]');
  await page.waitForSelector('#hh-indicator:not([hidden])', { timeout: 10000 });
  const csrf = (await page.context().cookies()).find(c => c.name === 'nabu_csrf')?.value || '';
  const headers = { 'X-CSRF-Token': csrf };
  await page.request.post('/api/household', { data: { name: `Footer ${Date.now()}` }, headers });
  await page.request.post('/api/chores/seed-defaults', { headers });
  const feed = (await (await page.request.get('/api/chores')).json()).chores.find(c => c.name === 'Feed Baby');
  const patched = await page.request.patch(`/api/chores/${feed.id}`, { headers, data: {
    indicatorLabels: [...feed.indicatorLabels, SOLIDS],
    indicatorOptions: { [SOLIDS]: { unit: 'bites', choices: ['banana', 'avocado', 'sweet potato'] } },
  } });
  expect(patched.ok()).toBe(true);
  const post = (data, minutesAgo) => page.request.post('/api/logs', { headers, data: {
    choreId: feed.id, metricUnit: 'mL', completedAt: new Date(Date.now() - minutesAgo * 60e3).toISOString(), ...data,
  } });
  expect((await post({ indicators: [FORMULA], indicatorVolumes: { [FORMULA]: 120 } }, 300)).ok()).toBe(true);
  expect((await post({
    indicators: [FORMULA, SOLIDS], indicatorVolumes: { [FORMULA]: 90 },
    indicatorAmounts: { [SOLIDS]: { amount: 3, unit: 'bites' } }, indicatorChoices: { [SOLIDS]: 'banana' },
  }, 120)).ok()).toBe(true);
  await page.reload();
  await page.waitForSelector('.home-grid', { timeout: 15000 });
  return feed;
}

// Whether a tap at the middle of the button reaches it: it's on screen and
// nothing (the tab bar, the sheet's edge) covers it.
async function tappable(locator) {
  return locator.evaluate(el => {
    const r = el.getBoundingClientRect();
    const x = r.left + r.width / 2, y = r.top + r.height / 2;
    return r.top >= 0 && r.bottom <= innerHeight && el.contains(document.elementFromPoint(x, y));
  });
}

test('a feed logs without a scroll, and Log stays in view as the sheet scrolls', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 667 });
  const feed = await setupFeed(page);
  await page.locator(`.home-chore-card[data-home-chore-id="${feed.id}"]`).click();
  const sheet = page.locator('.bottom-sheet');
  const log = sheet.locator('[data-action="save-log"]');
  await expect(sheet.locator('.recent-entry-chip')).toHaveCount(2);

  // On a small phone the sheet scrolls, but Log and Cancel are in view.
  expect(await sheet.evaluate(el => el.scrollHeight > el.clientHeight)).toBe(true);
  expect(await tappable(log)).toBe(true);
  expect(await tappable(sheet.locator('.sheet-cancel-btn'))).toBe(true);
  await sheet.evaluate(el => { el.scrollTop = el.scrollHeight; });
  expect(await tappable(log)).toBe(true);
  await sheet.evaluate(el => { el.scrollTop = 0; });

  // Recent feeds take one line, scrolling sideways.
  const tops = await sheet.locator('.recent-entry-chip').evaluateAll(chips => chips.map(c => Math.round(c.getBoundingClientRect().top)));
  expect(new Set(tops).size).toBe(1);

  // The foods are in solids' amount column, hidden until solids is on.
  const food = sheet.locator(`.indicator-choices[data-indicator="${SOLIDS}"]`);
  await expect(food.locator('.choice-field-text')).toHaveText('banana');
  await sheet.locator(`[data-action="toggle-indicator"][data-label="${SOLIDS}"]`).click();
  await expect(food).toBeHidden();
  await sheet.locator(`[data-action="toggle-indicator"][data-label="${SOLIDS}"]`).click();
  await expect(food).toBeVisible();
  const amount = sheet.locator(`.indicator-own-amount[data-indicator="${SOLIDS}"]`);
  const [amountBox, foodBox] = [await amount.boundingBox(), await food.boundingBox()];
  expect(Math.abs(foodBox.x - amountBox.x)).toBeLessThanOrEqual(1);
  expect(foodBox.y).toBeGreaterThanOrEqual(amountBox.y + amountBox.height);
  // The phone's own list (this runs with a touch screen) picks avocado too.
  await food.locator('select.indicator-choice-select').selectOption(['banana', 'avocado']);
  await expect(food.locator('.choice-field-text')).toHaveText('banana, avocado');

  // Logging from where the sheet opened.
  const saved = page.waitForResponse(r => new URL(r.url()).pathname === '/api/logs' && r.request().method() === 'POST');
  await log.click();
  const body = (await saved).request().postDataJSON();
  expect(body.indicatorChoiceLists).toEqual({ [SOLIDS]: ['banana', 'avocado'] });
  expect(body.indicatorAmounts).toEqual({ [SOLIDS]: { amount: 3, unit: 'bites' } });
  await expect(sheet).toHaveCount(0);
});

test('editing a feed keeps Update and Cancel in view, and Remove log above them', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 667 });
  await setupFeed(page);
  await page.click('[data-nav="activity"]');
  await page.locator('[data-action="view-log"]').first().click();
  const sheet = page.locator('.bottom-sheet');
  const update = sheet.locator('[data-action="save-log"]');
  await expect(update).toHaveText('Update');
  expect(await tappable(update)).toBe(true);
  // Remove log is with the fields, above the foot. The sheet lays its types
  // out after it opens, so scroll again until that has settled.
  const remove = sheet.getByRole('button', { name: 'Remove log' });
  await expect.poll(async () => {
    await sheet.evaluate(el => { el.scrollTop = el.scrollHeight; });
    return tappable(remove);
  }).toBe(true);
  expect((await remove.boundingBox()).y).toBeLessThan((await update.boundingBox()).y);

  // Cancel closes it without a change.
  await sheet.locator('.sheet-cancel-btn').click();
  await expect(sheet).toHaveCount(0);
});

test('on an iPhone 17 Pro the sheet lines up: one column of types, and fields share their edges', async ({ page }) => {
  await page.setViewportSize({ width: 402, height: 874 });
  const feed = await setupFeed(page);
  await page.locator(`.home-chore-card[data-home-chore-id="${feed.id}"]`).click();
  const sheet = page.locator('.bottom-sheet');
  await expect(sheet.locator('.recent-entry-chip')).toHaveCount(2);
  const box = selector => sheet.locator(selector).evaluateAll(els => els.map(el => {
    const r = el.getBoundingClientRect();
    return { left: Math.round(r.left), right: Math.round(r.right) };
  }));
  // Every type is as wide as the widest.
  const types = await box('.indicator-row .log-chip');
  expect(types).toHaveLength(3);
  expect(new Set(types.map(t => `${t.left}-${t.right}`)).size).toBe(1);
  // When, each amount, the food and the follow-up start at one left edge,
  // just right of the types.
  const lefts = [
    ...(await box('#log-when')), ...(await box('.indicator-row .number-input:not([hidden])')),
    ...(await box('.indicator-choices')), (await box('#followup-days'))[0],
  ].map(b => b.left);
  expect(new Set(lefts).size).toBe(1);
  expect(lefts[0]).toBeGreaterThan(types[0].right);
  // The unit choice, the food, the last follow-up choice and the note end at
  // one right edge, and each amount's unit is under the unit choice.
  const unit = (await box('#log-metric-unit'))[0];
  const rights = [unit, ...(await box('.indicator-choices')), ...(await box('#followup-mins')), ...(await box('#log-note'))].map(b => b.right);
  expect(new Set(rights).size).toBe(1);
  for (const label of (await box('.indicator-own-unit')).filter(b => b.right > b.left)) {
    expect(label.left).toBeGreaterThanOrEqual(unit.left);
    expect(label.right).toBeLessThanOrEqual(unit.right);
  }
});
