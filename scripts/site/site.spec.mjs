import { expect, test } from '@playwright/test';

const terminalLimit = 6_200_000;

let problems;
let measured;

test.beforeEach(async ({ page }) => {
  problems = [];
  measured = [];
  page.on('pageerror', (error) => problems.push(error.message));
  page.on('console', (message) => message.type() === 'error' && problems.push(message.text()));
  await page.route('https://static.cloudflareinsights.com/**', (route) => {
    measured.push(route.request().url());
    return route.fulfill({ contentType: 'text/javascript', headers: { 'access-control-allow-origin': '*' }, body: '' });
  });
  await page.goto('/');
});

test.afterEach(() => {
  expect(problems).toEqual([]);
});

const choose = (page, name) => page.getByRole('button', { name, exact: true }).click();

test('the page fits the screen', async ({ page }) => {
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  const spare = await page.evaluate(() => document.documentElement.clientWidth - document.documentElement.scrollWidth);
  expect(spare).toBeGreaterThanOrEqual(0);
});

test('the script that measures visitors loads once', async ({ page }) => {
  await expect.poll(() => measured.length).toBe(1);
  await page.waitForTimeout(1000);
  expect(measured).toHaveLength(1);
});

test('the terminal takes a broken install to a running pod', async ({ page }) => {
  const pod = page.locator('#pod');
  await choose(page, 'Install without checking');
  await expect(pod).toHaveText('CreateContainerConfigError', { timeout: 30_000 });
  await choose(page, 'Fill in what is missing');
  await choose(page, 'Type a password');
  await choose(page, 'Paste the right key');
  await expect(pod).toHaveText('Running');
  await expect(page.locator('#log')).toContainText('••••••••');
  await expect(page.locator('#log')).not.toContainText('demo-mail-key');
});

test('a visitor can type a command', async ({ page }) => {
  await page.locator('#command').fill('wellhead version');
  await page.locator('#command').press('Enter');
  await expect(page.locator('#log')).toContainText(/wellhead version\n\S+/, { timeout: 30_000 });
});

test('the terminal window moves', async ({ page, isMobile }) => {
  test.skip(isMobile, 'the windows are stacked on a phone');
  const frame = page.locator('#terminal');
  const before = await frame.boundingBox();
  await page.mouse.move(before.x + 60, before.y + 18);
  await page.mouse.down();
  await page.mouse.move(before.x + 20, before.y + 48, { steps: 5 });
  await page.mouse.up();
  const after = await frame.boundingBox();
  expect(Math.round(after.x - before.x)).toBe(-40);
  expect(Math.round(after.y - before.y)).toBe(30);
});

test('the terminal download stays small', async ({ request }) => {
  const response = await request.get('/terminal/wellhead.wasm.bin');
  expect(response.status()).toBe(200);
  expect((await response.body()).length).toBeLessThan(terminalLimit);
});
