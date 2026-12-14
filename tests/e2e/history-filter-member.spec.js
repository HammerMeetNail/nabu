// tests/e2e/history-filter-member.spec.js
// Filtering Activity by who logged it: the filter lists the household's
// people, narrows the rows to the ones selected, combines with the chore
// filter, and "All activity" clears both. People and Activities are sections
// that fold (People starts folded); a folded section counts its selections.
// A household of one lists no one and has no sections.

import { test, expect } from '@playwright/test';

function uniqueEmail(tag) {
  return `e2e-filt-member-${tag}-${Date.now()}-${Math.random().toString(36).slice(2, 6)}@test.com`;
}

async function getCSRF(page) {
  return (await page.context().cookies()).find(c => c.name === 'nabu_csrf')?.value || '';
}

async function register(page, email) {
  await page.goto('/register');
  await page.waitForSelector('#register-form');
  await page.fill('#reg-email', email);
  await page.fill('#reg-password', 'test123456');
  await page.click('button[type="submit"]');
  await page.waitForSelector('#hh-indicator:not([hidden])', { timeout: 10000 });
  return getCSRF(page);
}

async function post(page, url, csrf, data) {
  const res = await page.request.post(url, { data, headers: { 'X-CSRF-Token': csrf } });
  if (!res.ok()) throw new Error(`${url} failed: ${res.status()} ${await res.text()}`);
  return res.json();
}

async function logChore(page, csrf, choreId) {
  return post(page, '/api/logs', csrf, { choreId, note: '', indicators: [], completedAt: new Date().toISOString() });
}

async function openActivityFilter(page) {
  await page.click('[data-nav="activity"]');
  await page.waitForSelector('.history-view', { timeout: 10000 });
  await page.locator('.hist-filter-btn').click();
  await expect(page.locator('.hist-filter-chips')).toHaveClass(/hist-filter-chips--open/);
}

async function setUpHousehold(browser) {
  const ownerContext = await browser.newContext();
  const owner = await ownerContext.newPage();
  const ownerCsrf = await register(owner, uniqueEmail('owner'));
  await post(owner, '/api/household', ownerCsrf, { name: `Member Filter ${Date.now()}` });
  await post(owner, '/api/chores/seed-defaults', ownerCsrf);
  const invite = await post(owner, '/api/household/invites', ownerCsrf);

  const memberContext = await browser.newContext();
  const member = await memberContext.newPage();
  const memberCsrf = await register(member, uniqueEmail('member'));
  await post(member, '/api/household/join', memberCsrf, { inviteCode: invite.invite.code });

  const ownerId = (await (await owner.request.get('/api/me')).json()).user.id;
  const memberId = (await (await member.request.get('/api/me')).json()).user.id;
  const chores = (await (await owner.request.get('/api/chores')).json()).chores;
  return { owner, ownerCsrf, member, memberCsrf, ownerId, memberId, chores };
}

test.describe('Activity filter by member', () => {
  test('shows only the selected member, combines with chores, and All activity clears both', async ({ browser }) => {
    const { owner, ownerCsrf, member, memberCsrf, ownerId, memberId, chores } = await setUpHousehold(browser);
    const ownerLog = (await logChore(owner, ownerCsrf, chores[0].id)).log;
    const memberLog = (await logChore(member, memberCsrf, chores[1].id)).log;

    await owner.reload();
    await owner.waitForSelector('.home-grid', { timeout: 15000 });
    await openActivityFilter(owner);
    await expect(owner.locator('.hist-row')).toHaveCount(2);

    // People starts folded, Activities unfolded.
    const peopleSection = owner.locator('.hist-filter-section[data-section="people"]');
    await expect(peopleSection).toHaveAttribute('aria-expanded', 'false');
    await expect(owner.locator('.hist-filter-section[data-section="chores"]')).toHaveAttribute('aria-expanded', 'true');
    const people = owner.locator('.hist-filter-chip[data-action="history-filter-user"]');
    await expect(people.first()).toBeHidden();
    await expect(owner.locator(`.hist-filter-chip[data-chore-id="${chores[0].id}"]`)).toBeVisible();

    await peopleSection.click();
    await expect(peopleSection).toHaveAttribute('aria-expanded', 'true');
    await expect(people).toHaveCount(2);
    await expect(people.first()).toBeVisible();

    const memberChip = owner.locator(`.hist-filter-chip[data-user-id="${memberId}"]`);
    await memberChip.click();
    await expect(memberChip).toHaveClass(/active/);
    await expect(memberChip).toHaveAttribute('aria-pressed', 'true');
    await expect(owner.locator('.hist-filter-all')).not.toHaveClass(/active/);
    await expect(owner.locator('.hist-row')).toHaveCount(1);
    await expect(owner.locator(`.hist-row[data-log-id="${memberLog.id}"]`)).toBeVisible();

    // Both people selected: additive, like the chore chips.
    await owner.locator(`.hist-filter-chip[data-user-id="${ownerId}"]`).click();
    await expect(owner.locator('.hist-row')).toHaveCount(2);

    // Narrow to the member again, then to the owner's chore: nothing matches both.
    await owner.locator(`.hist-filter-chip[data-user-id="${ownerId}"]`).click();
    await owner.locator(`.hist-filter-chip[data-chore-id="${chores[0].id}"]`).click();
    await expect(owner.locator('.hist-row')).toHaveCount(0);
    await expect(owner.locator('text=No activity matches the selected filters.')).toBeVisible();

    // Deselecting the member leaves the chore filter: the owner's log shows.
    await memberChip.click();
    await expect(owner.locator('.hist-row')).toHaveCount(1);
    await expect(owner.locator(`.hist-row[data-log-id="${ownerLog.id}"]`)).toBeVisible();

    await memberChip.click();

    // Folding People keeps its selection: the header counts it and the rows
    // stay filtered.
    await peopleSection.click();
    await expect(memberChip).toBeHidden();
    await expect(peopleSection.locator('.hist-filter-section-count')).toHaveText('1 selected');
    await expect(owner.locator('.hist-row')).toHaveCount(0);

    // Closing and reopening the panel keeps how the sections were folded.
    await owner.locator('.hist-filter-btn').click();
    await owner.locator('.hist-filter-btn').click();
    await expect(peopleSection).toHaveAttribute('aria-expanded', 'false');

    // Folding Activities hides the chores and counts the chore selection.
    const choresSection = owner.locator('.hist-filter-section[data-section="chores"]');
    await choresSection.click();
    await expect(owner.locator(`.hist-filter-chip[data-chore-id="${chores[0].id}"]`)).toBeHidden();
    await expect(choresSection.locator('.hist-filter-section-count')).toHaveText('1 selected');

    await owner.locator('.hist-filter-all').click();
    await expect(peopleSection.locator('.hist-filter-section-count')).toHaveCount(0);
    await expect(choresSection.locator('.hist-filter-section-count')).toHaveCount(0);
    await choresSection.click();
    await expect(owner.locator('.hist-filter-all')).toHaveClass(/active/);
    await expect(owner.locator('.hist-filter-chip.active')).toHaveCount(1);
    await expect(owner.locator('.hist-row')).toHaveCount(2);
  });

  test('a member with no logs shows the people empty state', async ({ browser }) => {
    const { owner, ownerCsrf, memberId, chores } = await setUpHousehold(browser);
    await logChore(owner, ownerCsrf, chores[0].id);

    await owner.reload();
    await owner.waitForSelector('.home-grid', { timeout: 15000 });
    await openActivityFilter(owner);
    await owner.locator('.hist-filter-section[data-section="people"]').click();
    await owner.locator(`.hist-filter-chip[data-user-id="${memberId}"]`).click();
    await expect(owner.locator('.hist-row')).toHaveCount(0);
    await expect(owner.locator('text=No activity matches the selected people.')).toBeVisible();
  });

  test('a household of one lists no people', async ({ page }) => {
    const csrf = await register(page, uniqueEmail('solo'));
    await post(page, '/api/household', csrf, { name: `Solo ${Date.now()}` });
    await post(page, '/api/chores/seed-defaults', csrf);
    const chores = (await (await page.request.get('/api/chores')).json()).chores;
    await logChore(page, csrf, chores[0].id);

    await page.reload();
    await page.waitForSelector('.home-grid', { timeout: 15000 });
    await openActivityFilter(page);
    await expect(page.locator('.hist-filter-chip[data-action="history-filter-chore"]').first()).toBeVisible();
    await expect(page.locator('.hist-filter-chip[data-action="history-filter-user"]')).toHaveCount(0);
    await expect(page.locator('.hist-filter-section')).toHaveCount(0);
  });
});
