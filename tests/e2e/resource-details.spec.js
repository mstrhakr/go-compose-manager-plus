import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { test, expect } from '@playwright/test';

let fixtures;
const firstID = 'a'.repeat(64);
const secondID = 'b'.repeat(64);
const csp = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'";

test.beforeAll(() => {
  mkdirSync('test-results', { recursive: true });
  const directory = mkdtempSync(join(process.cwd(), 'test-results', 'cmp-details-preview-'));
  try {
    execFileSync('go', ['test', './internal/web', '-run', '^TestSyntheticResourceDetailsPreview$', '-count=1'], {
      env: { ...process.env, CMP_UI_PREVIEW_DIR: directory }, stdio: 'pipe',
    });
    fixtures = Object.fromEntries([
      'projects', 'projects-selected', 'projects-queued', 'projects-checked', 'projects-inactive', 'projects-activated', 'containers', 'containers-selected',
      'stack', 'stack-inactive', 'container-a', 'container-b', 'container-long',
      'image-check-initial', 'image-check-queued', 'image-check-failed', 'image-check-results',
      'action-output-active', 'action-output-done',
      'action-output-unknown', 'stack-update-job', 'projects-update-job', 'update-result-opened',
      'update-overview-active', 'update-overview-failed', 'update-overview-unknown',
      'update-overview-unavailable', 'update-overview-viewed', 'update-overview-empty', 'update-overview-legacy',
      'update-overview-successor',
      'manual-update-confirm', 'manual-update-reconfirm', 'activity', 'activity-selected', 'activity-list', 'workspace-loading',
      'activity-list-unavailable', 'activity-list-failed', 'activity-list-unknown', 'activity-list-unknown-unavailable', 'activity-list-queued',
    ].map(name => [name, readFileSync(join(directory, `${name}.html`), 'utf8')]));
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
});

function serve(route, override) {
  const request = route.request();
  const url = new URL(request.url());
  if (url.pathname === '/projects/update/overview' || url.pathname === '/projects/update/viewed') {
    return route.fulfill({
      contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
      body: fixtures[url.pathname.endsWith('/viewed') ? 'update-result-opened' : 'update-overview-empty'],
    });
  }
  if (url.pathname === '/projects/action-output') {
    return route.fulfill({
      contentType: 'text/html',
      headers: { 'Content-Security-Policy': csp },
      body: fixtures['action-output-done'],
    });
  }
  const selected = url.searchParams.get('details');
  const fragment = request.headers()['hx-request'] === 'true';
  const projects = url.pathname === '/projects';
  const key = override || (selected && url.searchParams.get('tab') === 'updates' && url.searchParams.has('job_id')
    ? fragment ? 'stack-update-job' : 'projects-update-job' : selected ?
    fragment ? projects ? 'stack' : selected === firstID ? 'container-a' : 'container-b' :
      `${projects ? 'projects' : 'containers'}-selected` : projects ? 'projects' : 'containers');
  return route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': csp }, body: fixtures[key] });
}

async function routeInventory(page) {
  await page.route('**/projects*', route => serve(route));
  await page.route('**/projects/action-output*', route => serve(route));
  await page.route('**/projects/update/overview*', route => serve(route));
  await page.route('**/projects/update/viewed', route => serve(route));
  await page.route('**/projects/check-updates*', route =>
    route.request().method() === 'GET' ? route.fulfill({ status: 204 }) : route.abort());
  await page.route('**/containers*', route => serve(route));
}

async function captureLoading(page, testInfo, loading, label) {
  const viewport = page.viewportSize();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      await loading.scrollIntoViewIfNeeded();
      await expect(loading.locator('.skeleton-block')).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      if (testInfo.project.name === 'chromium') {
        await page.screenshot({ path: `test-results/skeleton-${label}-${width}-${theme}.png` });
      }
    }
  }
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await expect(loading.locator('.skeleton-block')).toHaveCSS('animation-name', 'none');
  await page.emulateMedia({ reducedMotion: 'no-preference', colorScheme: 'light' });
  await page.setViewportSize(viewport);
}

test('foreground Activity loads keep skeletons through nested output requests and clear failures', async ({ page }, testInfo) => {
  test.setTimeout(60_000);
  let releaseNavigation;
  let releaseOutput;
  let failNavigation = true;
  const navigationPending = new Promise(resolve => { releaseNavigation = resolve; });
  const outputPending = new Promise(resolve => { releaseOutput = resolve; });
  await page.route('**/activity*', async route => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.pathname === '/activity/queue') return route.fulfill({ status: 204 });
    if (request.headers()['hx-request'] === 'true') {
      await navigationPending;
      if (failNavigation) return route.fulfill({ status: 503 });
    }
    return route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
      body: fixtures[url.searchParams.has('job') ? 'activity-selected' : 'activity'] });
  });
  await page.route('**/projects/action-output*', async route => {
    await outputPending;
    return route.fulfill({ status: 503 });
  });
  await page.goto('/activity');
  await page.getByLabel('Action', { exact: true }).selectOption('update');
  await page.getByRole('button', { name: 'Apply filters' }).click();
  try {
    const loading = page.locator('#activity-main > [data-request-loading]');
    await expect(loading).toBeVisible();
    await expect(page.locator('#queue-list')).toBeVisible();
    await captureLoading(page, testInfo, loading, 'activity');
  } finally {
    releaseNavigation();
  }
  await expect(page.locator('[data-activity-feedback]')).toBeVisible();
  await expect(page.locator('[data-request-loading]')).toHaveCount(0);
  failNavigation = false;
  await page.locator('[data-queue-job]').first().click();
  try {
    await expect(page.getByRole('heading', { name: 'Selected job' })).toBeVisible();
    const loading = page.locator('#action-output > [data-initial-loading]');
    await expect(loading).toBeVisible();
    await expect(page.locator('[data-request-loading]')).toHaveCount(0);
    await captureLoading(page, testInfo, loading, 'job-output');
  } finally {
    releaseOutput();
  }
  await expect(page.locator('[data-action-output-feedback]')).toBeVisible();
  await expect(page.locator('#action-output .content-loading')).toBeHidden();
});

test('initial drawer status shows skeletons but background refresh preserves known progress', async ({ page }, testInfo) => {
  test.setTimeout(60_000);
  await routeInventory(page);
  let releaseStatus;
  let releaseRefresh;
  const statusPending = new Promise(resolve => { releaseStatus = resolve; });
  const refreshPending = new Promise(resolve => { releaseRefresh = resolve; });
  let requests = 0;
  await page.route('**/projects/update/overview*', async route => {
    requests++;
    await (requests === 1 ? statusPending : refreshPending);
    return route.fulfill({ contentType: 'text/html', body: fixtures['update-overview-active'] });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  try {
    const loading = page.locator('#update-overview > [data-initial-loading]');
    await expect(loading).toBeVisible();
    await captureLoading(page, testInfo, loading, 'update-status');
  } finally {
    releaseStatus();
  }
  await expect(page.locator('#update-overview')).toContainText('48% estimated');
  const before = requests;
  try {
    await expect.poll(() => requests).toBeGreaterThan(before);
    await expect(page.locator('#update-overview .content-loading')).toHaveCount(0);
    await expect(page.locator('#update-overview')).toContainText('48% estimated');
  } finally {
    releaseRefresh();
  }
});

test('workspace loading uses accessible placeholders and retries failures', async ({ page }, testInfo) => {
  test.setTimeout(60_000);
  let releaseLoad;
  const pending = new Promise(resolve => { releaseLoad = resolve; });
  let loads = 0;
  await page.route('**/projects*', async route => {
    if (!new URL(route.request().url()).searchParams.has('_content')) {
      return serve(route, 'workspace-loading');
    }
    if (loads++ === 0) {
      await pending;
      return route.fulfill({ status: 503 });
    }
    return serve(route, 'projects');
  });
  try {
    await page.goto('/projects');
    await expect(page.getByRole('status').filter({ hasText: 'Loading Compose projects' })).toBeVisible();
    for (const [label, width] of [['desktop', 1440], ['compact', 390]]) {
      await page.setViewportSize({ width, height: 900 });
      for (const theme of ['light', 'dark']) {
        await page.emulateMedia({ colorScheme: theme });
        if (testInfo.project.name === 'chromium') await page.screenshot({ path: `test-results/workspace-shell-${label}-${theme}.png` });
      }
    }
    await expect(page.locator('[data-workspace-skeleton]')).toBeVisible();
    expect(await page.locator('.workspace-loading').evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await expect(page.locator('.skeleton-line').first()).toHaveCSS('animation-name', 'none');
  } finally {
    releaseLoad();
  }
  await expect(page.getByText('Unable to load this page. Check the connection and retry.')).toBeVisible();
  await expect(page.locator('[data-workspace-skeleton]')).toBeHidden();
  await expect(page.locator('#workspace-sidebar .content-skeleton')).toBeHidden();
  await page.getByRole('button', { name: 'Retry' }).click();
  await expect(page.getByRole('heading', { name: 'Compose projects' })).toBeVisible();
});

test('activation updates drawer and inventory without navigating, and reports failures', async ({ page }, testInfo) => {
  await routeInventory(page);
  await page.route('**/projects*', route => {
    const url = new URL(route.request().url());
    if (url.pathname !== '/projects') return serve(route);
    return serve(route, url.searchParams.has('details') ? 'stack-inactive' : 'projects-inactive');
  });
  let fail = true;
  await page.route('**/discovery/activate', route => {
    const form = new URLSearchParams(route.request().postData());
    expect(form.get('path')).toBe('/projects/media-services');
    expect(form.get('csrf_token')).toBe('synthetic-csrf-token');
    expect(form.get('tab')).toBe('configuration');
    if (fail) return route.fulfill({ status: 422, body: 'Synthetic unavailable project' });
    return route.fulfill({ contentType: 'text/html', body: fixtures['projects-activated'] });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  await page.getByRole('tab', { name: 'Configuration', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: 'media-services', exact: true });
  if (['chromium', 'mobile-chromium'].includes(testInfo.project.name)) {
    await page.screenshot({ path: `test-results/activation-${testInfo.project.name}-before.png` });
  }
  await page.evaluate(() => { window.activationNavigationSentinel = true; });
  await drawer.getByRole('button', { name: 'Activate' }).focus();
  await page.keyboard.press('Enter');
  await expect(drawer.locator('[data-activation-feedback]')).toContainText('Synthetic unavailable project');
  await expect(drawer.getByRole('button', { name: 'Activate' })).toBeEnabled();
  expect(await page.evaluate(() => window.activationNavigationSentinel)).toBe(true);
  fail = false;
  if (testInfo.project.name === 'mobile-chromium') await drawer.getByRole('button', { name: 'Activate' }).tap();
  else await drawer.getByRole('button', { name: 'Activate' }).click();
  await expect(drawer.locator('[data-activation-notice]')).toContainText('No Compose operation was performed');
  await expect(drawer.locator('[data-activation-notice]')).toBeFocused();
  await expect(drawer.getByRole('tab', { name: 'Configuration', exact: true })).toHaveAttribute('aria-selected', 'true');
  await expect(drawer.getByRole('button', { name: 'Activate' })).toHaveCount(0);
  await expect(page.getByRole('row').filter({ hasText: 'media-services' })).toContainText('Active');
  expect(await page.evaluate(() => window.activationNavigationSentinel)).toBe(true);
  if (['chromium', 'mobile-chromium'].includes(testInfo.project.name)) {
    await page.screenshot({ path: `test-results/activation-${testInfo.project.name}-after.png` });
    await page.emulateMedia({ colorScheme: 'dark' });
    await page.screenshot({ path: `test-results/activation-${testInfo.project.name}-dark.png` });
  }
  await page.keyboard.press('Escape');
  await expect(page.getByRole('link', { name: 'media-services', exact: true })).toBeFocused();
});

test('closing the drawer during activation reports the uncertain result', async ({ page }) => {
  await routeInventory(page);
  await page.route('**/projects*', route => {
    const url = new URL(route.request().url());
    if (url.pathname !== '/projects') return serve(route);
    return serve(route, url.searchParams.has('details') ? 'stack-inactive' : 'projects-inactive');
  });
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  await page.route('**/discovery/activate', async route => {
    await pending;
    await route.fulfill({ contentType: 'text/html', body: fixtures['projects-activated'] });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  await Promise.all([
    page.waitForRequest('**/discovery/activate'),
    page.getByRole('button', { name: 'Activate' }).click(),
  ]);
  await expect(page.locator('[data-activation-form] [data-request-loading] .skeleton-block')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('#resource-details')).toHaveCount(0);
  await expect(page.locator('[data-resource-details-request]')).toContainText('Activation may have completed');
  release();
  await expect(page.locator('#resource-details')).toHaveCount(0);
});

test('switching tabs during activation keeps the current tab', async ({ page }) => {
  await routeInventory(page);
  await page.route('**/projects*', route => {
    const url = new URL(route.request().url());
    if (url.pathname !== '/projects') return serve(route);
    return serve(route, url.searchParams.has('details') ? 'stack-inactive' : 'projects-inactive');
  });
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  await page.route('**/discovery/activate', async route => {
    await pending;
    await route.fulfill({ contentType: 'text/html', body: fixtures['projects-activated'] });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  await page.getByRole('tab', { name: 'Configuration', exact: true }).click();
  await Promise.all([
    page.waitForRequest('**/discovery/activate'),
    page.getByRole('button', { name: 'Activate' }).click(),
  ]);
  await page.getByRole('tab', { name: 'Updates', exact: true }).click();
  release();
  await expect(page.locator('[data-activation-notice]')).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Updates', exact: true })).toHaveAttribute('aria-selected', 'true');
});

test('refreshing details during activation reports the uncertain result', async ({ page }) => {
  await routeInventory(page);
  await page.route('**/projects*', route => {
    const url = new URL(route.request().url());
    if (url.pathname !== '/projects') return serve(route);
    return serve(route, url.searchParams.has('details') ? 'stack-inactive' : 'projects-inactive');
  });
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  await page.route('**/discovery/activate', async route => {
    await pending;
    await route.fulfill({ contentType: 'text/html', body: fixtures['projects-activated'] });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  await Promise.all([
    page.waitForRequest('**/discovery/activate'),
    page.getByRole('button', { name: 'Activate' }).click(),
  ]);
  const previous = await page.locator('#resource-details').elementHandle();
  await page.getByRole('link', { name: 'Refresh details', exact: true }).click();
  await page.waitForFunction(drawer => !drawer.isConnected, previous);
  await expect(page.locator('[data-resource-details-request]')).toContainText('Activation may have completed');
  release();
});

test('Overview Update progress opens the exact result and records only a visible result', async ({ page }, testInfo) => {
  await routeInventory(page);
  let state = 'active';
  let opened = 0;
  let failSave = true;
  let releaseSave;
  const savePending = new Promise(resolve => { releaseSave = resolve; });
  const cspErrors = [];
  page.on('console', message => { if (/content.security.policy|refused to execute/i.test(message.text())) cspErrors.push(message.text()); });
  await page.route('**/projects/update/overview*', route => route.fulfill({
    contentType: 'text/html', headers: { 'Content-Security-Policy': csp }, body: fixtures[`update-overview-${state}`],
  }));
  await page.route('**/projects/action-output*', route => route.fulfill({
    contentType: 'text/html', body: fixtures['action-output-unknown'],
  }));
  await page.route('**/projects/update/viewed', async route => {
    const form = new URLSearchParams(route.request().postData());
    expect(form.get('job_id')).toBe('a'.repeat(32));
    expect(form.get('path')).toBe('/projects/media-services');
    expect(form.get('csrf_token')).toBe('synthetic-csrf-token');
    opened++;
    if (failSave) return route.fulfill({ status: 503, body: 'Synthetic view-recording failure' });
    await savePending;
    state = 'viewed';
    return route.fulfill({ contentType: 'text/html', body: fixtures['update-result-opened'] });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const overview = page.locator('#update-overview');
  await expect(overview).toContainText('48% estimated');
  await expect(overview).toContainText('1 Update waiting');
  await expect(page.locator('#action-output')).toContainText('Synthetic interrupted preview only.');
  expect(opened).toBe(0);
  const openResult = overview.getByRole('link', { name: 'Open Update details', exact: true });
  await openResult.focus();
  await page.waitForResponse(response => response.url().includes('/projects/update/overview'));
  await expect(overview.getByRole('link', { name: 'Open Update details', exact: true })).toBeFocused();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      expect(await overview.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
      expect((await overview.getByRole('link').boundingBox()).height).toBeGreaterThanOrEqual(44);
      if (testInfo.project.name === 'chromium') {
        await page.screenshot({ path: `test-results/overview-update-${testInfo.project.name}-${width}-${theme}.png` });
      }
    }
  }
  state = 'failed';
  await expect(overview).toContainText('Failed');
  await expect(overview).toContainText('48% estimated');
  await expect(overview).toContainText('held at the last served value');
  state = 'unknown';
  await expect(overview).toContainText('Outcome unknown');
  expect(opened).toBe(0);
  if (testInfo.project.name === 'chromium') {
    await page.screenshot({ path: `test-results/overview-update-${testInfo.project.name}-unknown.png` });
  }
  const [request] = await Promise.all([
    page.waitForRequest(request => {
      const url = new URL(request.url());
      return url.pathname === '/projects' && url.searchParams.get('tab') === 'updates';
    }),
    overview.getByRole('link', { name: 'Open Update details', exact: true }).click(),
  ]);
  expect(new URL(request.url()).searchParams.get('job_id')).toBe('a'.repeat(32));
  await expect(page.getByRole('tab', { name: 'Updates', exact: true })).toHaveAttribute('aria-selected', 'true');
  await expect(page.locator('#action-output')).toHaveAttribute('data-output-job', 'a'.repeat(32));
  await expect(page.locator('[data-update-result-feedback]')).toContainText('could not be saved');
  expect(opened).toBe(1);
  failSave = false;
  await page.getByRole('button', { name: 'Retry saving result-open status' }).click();
  try {
    await expect(page.locator('#update-result-opened [data-request-loading] .skeleton-block')).toBeVisible();
  } finally {
    releaseSave();
  }
  await expect(page.locator('#update-result-opened')).toContainText('Recovery pauses are unchanged');
  await expect(page.locator('#update-result-opened [role="status"]')).toBeFocused();
  expect(opened).toBe(2);
  const previousDrawer = await page.locator('#resource-details').elementHandle();
  const [refresh] = await Promise.all([
    page.waitForRequest(request => new URL(request.url()).pathname === '/projects'),
    page.getByRole('link', { name: 'Refresh details', exact: true }).click(),
  ]);
  expect(new URL(refresh.url()).searchParams.get('job_id')).toBe('a'.repeat(32));
  expect(new URL(refresh.url()).searchParams.get('tab')).toBe('updates');
  await page.waitForFunction(drawer => !drawer.isConnected, previousDrawer);
  await expect(page.getByRole('tab', { name: 'Updates', exact: true })).toHaveAttribute('aria-selected', 'true');
  await page.getByRole('tab', { name: 'Updates', exact: true }).focus();
  await page.keyboard.press('Home');
  await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toBeFocused();
  await expect(overview).toContainText('opened for your account');
  await expect(overview).not.toContainText('Outcome unknown');
  await page.keyboard.press('Escape');
  await expect(page.locator('#resource-details')).toHaveCount(0);
  expect(cspErrors).toEqual([]);
});

test('Overview Update status keeps unavailable, legacy and failed refresh states explicit', async ({ page }) => {
  await routeInventory(page);
  let state = 'empty';
  let failed = false;
  await page.route('**/projects/update/overview*', route => failed
    ? route.fulfill({ status: 503, body: 'Synthetic status failure' })
    : route.fulfill({ contentType: 'text/html', body: fixtures[`update-overview-${state}`] }));
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const overview = page.locator('#update-overview');
  await expect(overview).toContainText('No retained Update has started');
  state = 'legacy';
  await expect(overview).toContainText('cannot be identified from older history');
  await expect(overview.getByRole('link')).toHaveCount(0);
  state = 'unavailable';
  await expect(overview).toContainText('Outcome unknown');
  await expect(overview).toContainText('progress is unavailable');
  await expect(overview.locator('progress')).toHaveCount(0);
  failed = true;
  await expect(overview.locator('[data-update-overview-feedback]')).toContainText('may be out of date');
  await expect(overview).toContainText('Outcome unknown');
  failed = false;
  state = 'active';
  await expect(overview).toContainText('48% estimated');
  await expect(overview.locator('[data-update-overview-feedback]')).toBeHidden();
  await overview.getByRole('link').focus();
  state = 'successor';
  await expect(overview.getByRole('link')).toHaveAttribute('data-update-overview-job', 'c'.repeat(32));
  await expect(overview.getByRole('link')).toHaveAttribute('href', new RegExp(`job_id=${'c'.repeat(32)}`));
  await expect(overview.getByRole('link')).toBeFocused();
  state = 'empty';
  await expect(overview).toContainText('No retained Update has started');
  await expect(overview.getByRole('heading', { name: 'Update status' })).toBeFocused();
});

test('Queue Update progress follows exact jobs and preserves outcome semantics', async ({ page }, testInfo) => {
  test.setTimeout(75_000);
  let state = 'activity-list';
  let failRefresh = false;
  const cspErrors = [];
  page.on('console', message => { if (/content.security.policy|refused to execute/i.test(message.text())) cspErrors.push(message.text()); });
  await page.route('**/activity/queue*', route => failRefresh
    ? route.fulfill({ status: 503, body: 'Synthetic status failure' })
    : route.fulfill({ contentType: 'text/html', body: fixtures[state] }));
  await page.route('**/activity*', route => route.fulfill({
    contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
    body: fixtures[new URL(route.request().url()).searchParams.has('job') ? 'activity-selected' : 'activity'],
  }));
  await page.route('**/projects/action-output*', route => serve(route));
  await page.route('**/projects/update/viewed', route => serve(route));
  await page.goto('/activity');
  const queue = page.locator('#queue-list');
  const update = queue.locator(`[data-queue-job="${'a'.repeat(32)}"]`);
  const check = queue.locator(`[data-queue-job="${'b'.repeat(32)}"]`);
  await expect(update).toContainText('Running');
  await expect(update).toContainText('48% estimated');
  await expect(update.getByRole('progressbar')).toHaveAttribute('value', '48');
  await expect(check.locator('progress')).toHaveCount(0);
  await update.focus();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      expect(await queue.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
      expect(await update.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
      if (testInfo.project.name === 'chromium') {
        await page.screenshot({ path: `test-results/queue-progress-${testInfo.project.name}-${width}-${theme}.png` });
      }
    }
  }
  state = 'activity-list-unavailable';
  await expect(update).toContainText('Update progress unavailable', { timeout: 8000 });
  await expect(update.locator('progress')).toHaveCount(0);
  await expect(update).toBeFocused();
  state = 'activity-list-failed';
  await expect(update).toContainText('Failed', { timeout: 8000 });
  await expect(update).toContainText('48% estimated');
  await expect(update).toContainText('Held at last served value');
  await expect(update).toBeFocused();
  state = 'activity-list-unknown';
  await expect(update).toContainText('Outcome unknown', { timeout: 8000 });
  await expect(update).toContainText('Held at last served value');
  state = 'activity-list-unknown-unavailable';
  await expect(update).toContainText('Update progress unavailable', { timeout: 8000 });
  await expect(update.locator('progress')).toHaveCount(0);
  state = 'activity-list-queued';
  const waiting = queue.locator(`[data-queue-job="${'c'.repeat(32)}"]`);
  await expect(waiting).toContainText('Update progress indeterminate', { timeout: 8000 });
  await expect(waiting).toContainText('Queued');
  failRefresh = true;
  await expect(queue.locator('[data-queue-feedback]')).toContainText('may be out of date', { timeout: 8000 });
  await expect(waiting).toContainText('Queued');
  await update.focus();
  const [selectedRequest] = await Promise.all([
    page.waitForRequest(request => request.headers()['hx-request'] === 'true' && new URL(request.url()).searchParams.has('job')),
    update.press('Enter'),
  ]);
  expect(new URL(selectedRequest.url()).searchParams.get('job')).toBe('a'.repeat(32));
  await expect(page.getByRole('heading', { name: 'Selected job' })).toBeVisible();
  expect(cspErrors).toEqual([]);
});

test.describe('Queue progress without JavaScript', () => {
  test.use({ javaScriptEnabled: false });
  test('shows the server-rendered percentage and exact job link', async ({ page }) => {
    await page.route('**/activity*', route => route.fulfill({
      contentType: 'text/html', headers: { 'Content-Security-Policy': csp }, body: fixtures.activity,
    }));
    await page.goto('/activity');
    const update = page.locator(`[data-queue-job="${'a'.repeat(32)}"]`);
    await expect(update).toContainText('48% estimated');
    await expect(update.getByRole('progressbar')).toHaveAttribute('value', '48');
    await expect(update).toHaveAttribute('href', new RegExp(`job=${'a'.repeat(32)}`));
  });
});

test('synthetic shared queue exposes filters and job details', async ({ page }, testInfo) => {
  let failRefresh = false;
  let failActivity = false;
  await page.route('**/projects/action-output*', route => serve(route));
  await page.route('**/activity/queue*', route => failRefresh
    ? route.fulfill({ status: 503, body: 'synthetic failure' })
    : route.fulfill({ contentType: 'text/html', body: fixtures['activity-list'] }));
  await page.route('**/activity*', route => {
    if (failActivity) return route.fulfill({ status: 503 });
    const query = new URL(route.request().url()).searchParams;
    let body = fixtures[query.has('job') ? 'activity-selected' : 'activity'];
    if (query.get('action') === 'update') {
      body = body.replaceAll('/activity?job=', '/activity?action=update&amp;stack=%2Fprojects%2Fmedia-services&amp;state=running&amp;job=');
    }
    return route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': csp }, body });
  });
  await page.goto('/activity');
  await expect(page.getByRole('heading', { name: 'Queue', exact: true })).toBeVisible();
  await expect(page.locator('#queue-list').getByText('Running', { exact: true })).toBeVisible();
  await expect(page.locator('#queue-list').getByText('Succeeded', { exact: true })).toBeVisible();
  const firstJob = page.locator('[data-queue-job]').first();
  await firstJob.focus();
  await expect(firstJob).toBeFocused();
  await page.waitForResponse(response => response.url().includes('/activity/queue'));
  await expect(page.locator('[data-queue-job]').first()).toBeFocused();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    expect(await page.locator('.console-main').evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
    expect(await page.locator('.activity-sidebar').evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
    const sidebar = await page.locator('.activity-sidebar').boundingBox();
    const main = await page.locator('.console-main').boundingBox();
    if (width === 1440) expect(sidebar.x + sidebar.width).toBeLessThanOrEqual(main.x + 0.5);
    else expect(sidebar.y + sidebar.height).toBeLessThanOrEqual(main.y + 0.5);
    if (testInfo.project.name === 'chromium') {
      await page.screenshot({ path: `test-results/queue-synthetic-${width}.png` });
    }
  }
  await page.getByRole('button', { name: 'Switch to dark theme' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  if (testInfo.project.name === 'chromium') {
    await page.screenshot({ path: 'test-results/queue-synthetic-dark-390.png' });
  }
  await page.getByRole('button', { name: 'Switch to light theme' }).click();
  await page.evaluate(() => {
    window.activityDocument = document;
    window.activitySidebar = document.querySelector('.activity-sidebar');
  });
  await page.getByLabel('Action', { exact: true }).selectOption('update');
  await page.getByLabel('Status', { exact: true }).selectOption('running');
  await page.getByLabel('Stack path').fill('/projects/media-services');
  const [request] = await Promise.all([
    page.waitForRequest(request => request.url().includes('/activity?') && request.headers()['hx-request'] === 'true'),
    testInfo.project.use.hasTouch
      ? page.getByRole('button', { name: 'Apply filters' }).tap()
      : page.getByRole('button', { name: 'Apply filters' }).click(),
  ]);
  const query = new URL(request.url()).searchParams;
  expect(query.get('action')).toBe('update');
  expect(query.get('state')).toBe('running');
  expect(query.get('stack')).toBe('/projects/media-services');
  await expect(page).toHaveURL(/action=update/);
  expect(await page.evaluate(() => window.activityDocument === document && window.activitySidebar === document.querySelector('.activity-sidebar'))).toBe(true);
  await page.getByRole('link', { name: /Update.*Running.*View job/ }).click();
  await expect(page.getByRole('heading', { name: 'Selected job' })).toBeVisible();
  await expect(page.locator('#action-output')).toContainText('Synthetic completed preview only.');
  expect(await page.evaluate(() => (localStorage.getItem('htmx-history-cache') || '').includes('Synthetic completed preview only.'))).toBe(false);
  expect(await page.evaluate(() => window.activityDocument === document && window.activitySidebar === document.querySelector('.activity-sidebar'))).toBe(true);
  await page.goBack();
  await expect(page).toHaveURL(/action=update/);
  await expect(page.getByRole('heading', { name: 'Selected job' })).toHaveCount(0);
  await expect(page.getByLabel('Stack path')).toHaveValue('/projects/media-services');
  expect(await page.evaluate(() => (localStorage.getItem('htmx-history-cache') || '').includes('Synthetic completed preview only.'))).toBe(false);
  await page.goForward();
  await expect(page.getByRole('heading', { name: 'Selected job' })).toBeVisible();
  failActivity = true;
  await page.getByRole('link', { name: 'Clear filters' }).click();
  await expect(page.locator('[data-activity-feedback]')).toBeVisible();
  await expect(page.getByLabel('Stack path')).toHaveValue('/projects/media-services');
  failActivity = false;
  await page.getByRole('link', { name: 'Clear filters' }).click();
  await expect(page.getByLabel('Stack path')).toHaveValue('');
  await expect(page.getByLabel('Action', { exact: true })).toHaveValue('');
  await expect(page.getByRole('heading', { name: 'Selected job' })).toHaveCount(0);
  failActivity = true;
  await page.goBack();
  await expect(page.locator('[data-activity-feedback]')).toContainText('Unable to load Activity history');
  failActivity = false;
  await page.reload();
  failRefresh = true;
  await expect(page.locator('[data-queue-feedback]')).toContainText('may be out of date', { timeout: 10000 });
});

test('Activity history returns to login when the session expires', async ({ page }) => {
  await page.route('**/projects/action-output*', route => serve(route));
  await page.route('**/login', route => route.fulfill({ contentType: 'text/html', body: 'Synthetic login' }));
  await page.route('**/activity*', route => {
    if (route.request().headers()['hx-history-restore-request'] === 'true') {
      return route.fulfill({ status: 401, headers: { 'HX-Redirect': '/login' } });
    }
    const selected = new URL(route.request().url()).searchParams.has('job');
    return route.fulfill({ contentType: 'text/html', body: fixtures[selected ? 'activity-selected' : 'activity'] });
  });
  await page.goto('/activity');
  await page.locator('[data-queue-job]').first().click();
  await expect(page.getByRole('heading', { name: 'Selected job' })).toBeVisible();
  await Promise.all([page.waitForURL('**/login'), page.goBack()]);
  await expect(page.getByText('Synthetic login')).toBeVisible();
});

test('synthetic Update entry and confirmation', async ({ page }, testInfo) => {
  await routeInventory(page);
  let confirmations = 0;
  let releasePreparation;
  const preparationPending = new Promise(resolve => { releasePreparation = resolve; });
  await page.route('**/projects/update/prepare', async route => {
    await preparationPending;
    return route.fulfill({
      contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
      body: fixtures['manual-update-confirm'],
    });
  });
  await page.route('**/projects/update/confirm', route => {
    confirmations++;
    const form = new URLSearchParams(route.request().postData());
    expect(form.get('confirmation_id')).toBe('a'.repeat(32));
    expect(form.get('fingerprint')).toBe('synthetic-fingerprint');
    return route.fulfill({ contentType: 'text/html', body: '<div id="manual-update">Synthetic Update queued.</div>' });
  });
  await page.route('**/projects/update/cancel', route =>
    route.fulfill({ contentType: 'text/html', body: '<div id="manual-update">Synthetic confirmation canceled.</div>' }));
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const drawer = page.locator('[data-resource-details]');
  await drawer.getByRole('tab', { name: 'Updates' }).click();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    if (testInfo.project.name === 'chromium' && process.env.CMP_SCREENSHOT_PHASE) {
      await page.screenshot({ path: `test-results/update-entry-${process.env.CMP_SCREENSHOT_PHASE}-${width}.png` });
    }
  }
  await drawer.getByRole('button', { name: 'Update', exact: true }).click();
  try {
    const loading = drawer.locator('#manual-update [data-request-loading]');
    await expect(loading).toBeVisible();
    await captureLoading(page, testInfo, loading, 'update-preparation');
  } finally {
    releasePreparation();
  }
  await expect(drawer.locator('#manual-update')).toContainText('Rebuild images');
  await expect(drawer.locator('[data-request-loading]')).toHaveCount(0);
  await expect(drawer.locator('#manual-update')).toContainText('/projects/media-services');
  await expect(drawer.locator('#manual-update')).toContainText('Stopped services remain stopped');
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    if (testInfo.project.name === 'chromium' && process.env.CMP_SCREENSHOT_PHASE) {
      await page.screenshot({ path: `test-results/update-confirm-${process.env.CMP_SCREENSHOT_PHASE}-${width}.png` });
    }
  }
  expect(confirmations).toBe(0);
  await drawer.getByRole('button', { name: 'Cancel preparation' }).click();
  await expect(drawer.locator('#manual-update')).toHaveText('Synthetic confirmation canceled.');
  expect(confirmations).toBe(0);
  await page.reload();
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  await drawer.getByRole('tab', { name: 'Updates' }).click();
  await drawer.getByRole('button', { name: 'Update', exact: true }).click();
  await drawer.getByRole('button', { name: 'Queue Update' }).click();
  await expect(drawer.locator('#manual-update')).toHaveText('Synthetic Update queued.');
  expect(confirmations).toBe(1);
});

test('manual Update reconfirmation loads a read-only diff under the production CSP', async ({ page }, testInfo) => {
  const errors = [];
  let failConfirmation = false;
  let releaseEditor;
  let releaseConfirmation;
  const editorPending = new Promise(resolve => { releaseEditor = resolve; });
  const confirmationPending = new Promise(resolve => { releaseConfirmation = resolve; });
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', message => {
    if (/content.security.policy|refused to execute/i.test(message.text())) errors.push(message.text());
  });
  await routeInventory(page);
  await page.route('**/static/ace-diff.js', async route => {
    await editorPending;
    await route.continue();
  });
  await page.route('**/projects/update/prepare', route => route.fulfill({
    contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
    body: fixtures['manual-update-reconfirm'],
  }));
  await page.route('**/projects/update/confirm', async route => {
    if (failConfirmation) {
      await confirmationPending;
      return route.fulfill({ status: 500, body: 'synthetic failure' });
    }
    return route.fulfill({
      contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
      body: fixtures['manual-update-reconfirm'],
    });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const dialog = page.locator('[data-resource-details]');
  await dialog.getByRole('tab', { name: 'Updates' }).click();
  await dialog.getByRole('button', { name: 'Update', exact: true }).click();
  const modal = page.getByRole('dialog', { name: 'Review configuration changes' });
  await expect(modal).toBeVisible();
  await expect(modal.getByRole('heading', { name: 'Review configuration changes' })).toBeFocused();
  const diff = modal.locator('[data-configuration-diff]');
  try {
    await expect(diff.locator('[data-configuration-diff-loading]')).toBeVisible();
    await expect(diff.locator('.skeleton-block')).toBeVisible();
    await expect(diff).toHaveAttribute('aria-busy', 'true');
    await expect(modal.getByRole('button', { name: 'Confirm updated configuration' })).toBeDisabled();
    await captureLoading(page, testInfo, diff.locator('[data-configuration-diff-loading]'), 'comparison');
  } finally {
    releaseEditor();
  }
  await expect(diff).toHaveAttribute('data-initialized', 'true');
  await expect(diff.locator('[data-configuration-diff-loading]')).toBeHidden();
  await expect(diff).toHaveAttribute('aria-busy', 'false');
  await expect(modal.getByRole('button', { name: 'Confirm updated configuration' })).toBeEnabled();
  await expect(diff.locator('.ace_editor')).toHaveCount(2);
  expect(await diff.evaluate(element =>
    [...element.querySelectorAll('.ace_editor')].every(editor => window.ace.edit(editor).getReadOnly()))).toBe(true);
  const contents = await diff.evaluate(element =>
    [...element.querySelectorAll('.ace_editor')].map(editor => window.ace.edit(editor).getValue()));
  expect(contents[0]).toContain('synthetic-old');
  expect(contents[1]).toContain('synthetic-new');
  const input = diff.locator('.ace_text-input').first();
  await expect(input).not.toHaveCSS('display', 'none');
  await input.focus();
  await expect(input).toBeFocused();
  await page.keyboard.press('ArrowDown');
  await diff.evaluate(element => {
    window.destroyedDiffEditors = 0;
    for (const editorElement of element.querySelectorAll('.ace_editor')) {
      const editor = window.ace.edit(editorElement);
      const destroy = editor.destroy.bind(editor);
      editor.destroy = () => { window.destroyedDiffEditors++; destroy(); };
    }
  });
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    expect(await modal.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
    const bounds = await modal.boundingBox();
    expect(bounds.width).toBeGreaterThan(width * 0.8);
    if (width === 1440) expect(bounds.width).toBeGreaterThan((await dialog.boundingBox()).width * 2);
    if (width === 390) {
      const labels = await diff.evaluate(element =>
        [...element.querySelectorAll('.configuration-diff-labels span')].map(label => getComputedStyle(label, '::after').content));
      expect(labels).toEqual(['" (top)"', '" (bottom)"']);
    }
    if (testInfo.project.name === 'chromium') {
      await page.screenshot({ path: `test-results/manual-update-diff-${width}.png` });
    }
  }
  await page.keyboard.press('Escape');
  await expect(modal).toBeHidden();
  await expect(dialog).toBeVisible();
  const reopen = dialog.getByRole('button', { name: 'Review configuration changes' });
  await expect(reopen).toBeFocused();
  if (testInfo.project.name === 'mobile-chromium') await reopen.tap();
  else await reopen.click();
  await expect(modal).toBeVisible();
  await expect(diff).toHaveAttribute('data-initialized', 'true');
  failConfirmation = true;
  await modal.getByRole('button', { name: 'Confirm updated configuration' }).click();
  try {
    await expect(modal.locator('[data-request-loading] .skeleton-block')).toBeVisible();
  } finally {
    releaseConfirmation();
  }
  await expect(modal.getByRole('alert')).toContainText('Update request failed');
  await expect(modal.locator('[data-request-loading]')).toHaveCount(0);
  failConfirmation = false;
  await modal.getByRole('button', { name: 'Confirm updated configuration' }).click();
  await expect.poll(() => page.evaluate(() => window.destroyedDiffEditors)).toBe(2);
  await expect(diff).toHaveAttribute('data-initialized', 'true');
  await diff.evaluate(element => {
    for (const editorElement of element.querySelectorAll('.ace_editor')) {
      const editor = window.ace.edit(editorElement);
      const destroy = editor.destroy.bind(editor);
      editor.destroy = () => { window.destroyedDiffEditors++; destroy(); };
    }
  });
  await modal.getByRole('button', { name: 'Close comparison' }).click();
  await dialog.getByRole('link', { name: 'Close details' }).click();
  await expect.poll(() => page.evaluate(() => window.destroyedDiffEditors)).toBe(4);
  expect(errors).toEqual([]);
});

test('comparison asset failure clears skeletons and leaves confirmation disabled', async ({ page }) => {
  await routeInventory(page);
  await page.route('**/static/ace-diff.js', route => route.abort());
  await page.route('**/projects/update/prepare', route => route.fulfill({
    contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
    body: fixtures['manual-update-reconfirm'],
  }));
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const drawer = page.locator('[data-resource-details]');
  await drawer.getByRole('tab', { name: 'Updates' }).click();
  await drawer.getByRole('button', { name: 'Update', exact: true }).click();
  const modal = page.getByRole('dialog', { name: 'Review configuration changes' });
  await expect(modal.locator('[data-configuration-diff-error]')).toContainText('could not be initialized');
  await expect(modal.locator('[data-configuration-diff-loading]')).toBeHidden();
  await expect(modal.locator('[data-configuration-diff]')).toHaveAttribute('aria-busy', 'false');
  await expect(modal.getByRole('button', { name: 'Confirm updated configuration' })).toBeDisabled();
  await expect(modal.getByRole('button', { name: 'Cancel preparation' })).toBeEnabled();
});

test('canceling from the comparison modal does not confirm the Update', async ({ page }) => {
  await routeInventory(page);
  await page.route('**/projects/update/prepare', route => route.fulfill({
    contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
    body: fixtures['manual-update-reconfirm'],
  }));
  let confirmations = 0;
  await page.route('**/projects/update/confirm', route => {
    confirmations++;
    return route.abort();
  });
  await page.route('**/projects/update/cancel', route => {
    expect(new URLSearchParams(route.request().postData()).get('confirmation_id')).toBe('a'.repeat(32));
    return route.fulfill({ contentType: 'text/html', body: '<div id="manual-update">Preparation canceled.</div>' });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const drawer = page.locator('[data-resource-details]');
  await drawer.getByRole('tab', { name: 'Updates' }).click();
  await drawer.getByRole('button', { name: 'Update', exact: true }).click();
  const modal = page.getByRole('dialog', { name: 'Review configuration changes' });
  await expect(modal).toBeVisible();
  await modal.getByRole('button', { name: 'Cancel preparation' }).click();
  await expect(modal).toHaveCount(0);
  await expect(drawer.locator('#manual-update')).toHaveText('Preparation canceled.');
  expect(confirmations).toBe(0);
});

test.describe('comparison without JavaScript', () => {
  test.use({ javaScriptEnabled: false });

  test('explains why confirmation is unavailable', async ({ page }) => {
    await page.route('**/projects', route => route.fulfill({
      contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
      body: fixtures['manual-update-reconfirm'],
    }));
    await page.goto('/projects');
    await expect(page.getByText('JavaScript is required to review and confirm the comparison.')).toBeVisible();
    await expect(page.locator('[data-configuration-diff-dialog]')).toBeHidden();
    await expect(page.locator('[data-confirm-updated-configuration]')).toBeDisabled();
  });
});

test('dark configuration diffs keep highlighted text readable', async ({ page }, testInfo) => {
  await page.emulateMedia({ colorScheme: 'dark' });
  await routeInventory(page);
  await page.route('**/projects/update/prepare', route => route.fulfill({
    contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
    body: fixtures['manual-update-reconfirm'],
  }));
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const dialog = page.locator('[data-resource-details]');
  await dialog.getByRole('tab', { name: 'Updates' }).click();
  await dialog.getByRole('button', { name: 'Update', exact: true }).click();
  const modal = page.getByRole('dialog', { name: 'Review configuration changes' });
  const diff = modal.locator('[data-configuration-diff]');
  await expect(diff).toHaveAttribute('data-initialized', 'true');
  await expect(diff.locator('.ace-tomorrow-night')).toHaveCount(2);
  const contrast = await diff.evaluate(element => {
    const luminance = color => {
      const channels = color.match(/\d+/g).slice(0, 3).map(Number).map(value => {
        value /= 255;
        return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2];
    };
    const text = [...element.querySelectorAll('.ace_text-layer span')]
      .filter(span => span.textContent.trim()).map(span => luminance(getComputedStyle(span).color));
    text.push(luminance(getComputedStyle(element.querySelector('.ace_editor')).color));
    return ['.acediff__diffLine.lines', '.acediff__diffChar'].flatMap(selector => {
      const background = luminance(getComputedStyle(element.querySelector(selector)).backgroundColor);
      return text.map(foreground => (foreground + 0.05) / (background + 0.05));
    });
  });
  for (const ratio of contrast) expect(ratio).toBeGreaterThanOrEqual(4.5);
  if (testInfo.project.name === 'chromium') {
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 900 });
      expect(await modal.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
      await page.screenshot({ path: `test-results/manual-update-diff-dark-${width}.png` });
    }
  }
});

test('image check explains protected storage refusal', async ({ page }) => {
  await routeInventory(page);
  await page.route('**/projects/check-updates*', route => route.request().method() === 'GET'
    ? route.fulfill({ status: 204 })
    : route.fulfill({ status: 409, body: 'Protected history or queued checks fill image-check storage. No check was queued.\n' }));
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const drawer = page.locator('[data-resource-details]');
  await drawer.getByRole('tab', { name: 'Updates' }).click();
  const check = drawer.locator('#image-check');
  await check.getByRole('button', { name: 'Check for updates' }).click();
  await expect(check.getByRole('alert')).toHaveText('Protected history or queued checks fill image-check storage. No check was queued.');
});

test('queued image checks show shared status, results and explicit failures', async ({ page }, testInfo) => {
  test.setTimeout(60_000);
  await page.setViewportSize({ width: 1440, height: 900 });
  await routeInventory(page);
  let release;
  let state = 'initial';
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', message => {
    if (/content.security.policy|refused to execute/i.test(message.text())) errors.push(message.text());
  });
  await page.route('**/projects/check-updates*', async route => {
    const url = new URL(route.request().url());
    if (route.request().method() === 'POST') {
      expect(new URLSearchParams(route.request().postData()).get('path')).toBe('/projects/media-services');
      if (state === 'initial') await new Promise(resolve => { release = resolve; });
      state = 'queued';
    } else if (url.searchParams.get('revision') === `synthetic-${state}`) {
      return route.fulfill({ status: 204 });
    }
    return route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
      body: fixtures[`image-check-${state}`] });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('tab', { name: 'Updates', exact: true }).click();
  const check = page.locator('#image-check');
  const button = check.getByRole('button', { name: 'Check for updates' });
  const drawerBounds = await dialog.boundingBox();
  if (testInfo.project.name === 'chromium') {
    await page.screenshot({ path: 'test-results/image-check-before.png' });
  }
  await button.click();
  await expect(check).toHaveAttribute('aria-busy', 'true');
  await expect(button).toBeDisabled();
  await expect(check.locator('[data-image-check-feedback]')).toHaveText('Checking published images...');
  await expect(check.locator('[data-request-loading] .skeleton-block')).toBeVisible();
  expect(await dialog.boundingBox()).toEqual(drawerBounds);
  await expect.poll(() => typeof release).toBe('function');
  release();
  await expect(check).toContainText('Accepted and queued');
  await expect(check.locator('[data-request-loading]')).toHaveCount(0);
  await expect(button).toBeDisabled();
  state = 'results';
  await expect(check).toContainText('Published image differs', { timeout: 10_000 });
  await expect(check).toContainText('Current');
  await expect(check).toContainText('Credential management is planned but deferred');
  await expect(check).toContainText('Unsupported');
  await expect(check).toHaveAttribute('aria-busy', 'false');
  await expect(button).toBeEnabled();
  await expect(dialog.getByRole('tab', { name: 'Updates' })).toHaveAttribute('aria-selected', 'true');
  expect(await dialog.boundingBox()).toEqual(drawerBounds);
  await button.click();
  await expect(check).toContainText('Accepted and queued');
  state = 'failed';
  await expect(check.getByRole('alert')).toContainText('The check did not complete', { timeout: 10_000 });
  await expect(button).toBeEnabled();
  await button.focus();
  await page.keyboard.press('Enter');
  await expect(check).toContainText('Accepted and queued');
  state = 'results';
  await expect(check).toContainText('Published image differs', { timeout: 10_000 });
  await expect(button).toBeEnabled();
  await expect(check.getByRole('alert')).toHaveCount(0);
  await check.locator('summary').first().click();
  await expect(check.getByText('Observed image ID', { exact: true }).first()).toBeVisible();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    expect(await dialog.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
    for (const theme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: theme });
      if (testInfo.project.name === 'chromium') {
        await page.screenshot({ path: `test-results/image-check-${width}-${theme}.png` });
      }
    }
  }
  if (testInfo.project.use.hasTouch) {
    await button.tap();
    await expect(check).toContainText('Accepted and queued');
    state = 'results';
    await expect(check).toContainText('Published image differs', { timeout: 10_000 });
  }
  await button.click();
  await expect(check).toContainText('Accepted and queued');
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  state = 'results';
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  await dialog.getByRole('tab', { name: 'Updates' }).click();
  // The synthetic drawer fixture is static; the next shared-status poll restores the result.
  await expect(check).toContainText('Published image differs', { timeout: 10_000 });
  expect(errors).toEqual([]);
});

test('open drawers synchronize shared image-check status without resetting unchanged results', async ({ page, context }) => {
  test.setTimeout(50_000);
  const second = await context.newPage();
  let state = 'initial';
  let failRefresh = false;
  for (const browserPage of [page, second]) {
    await routeInventory(browserPage);
    await browserPage.route('**/projects/check-updates*', route => {
      const request = route.request();
      if (request.method() === 'POST') state = 'queued';
      else if (browserPage === second && failRefresh) return route.fulfill({ status: 503 });
      else if (new URL(request.url()).searchParams.get('revision') === `synthetic-${state}`) {
        return route.fulfill({ status: 204 });
      }
      return route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': csp },
        body: fixtures[`image-check-${state}`] });
    });
    await browserPage.goto('/projects');
    await browserPage.getByRole('link', { name: 'media-services', exact: true }).click();
    await browserPage.getByRole('dialog').getByRole('tab', { name: 'Updates' }).click();
  }
  await page.locator('#image-check').getByRole('button', { name: 'Check for updates' }).click();
  const otherCheck = second.locator('#image-check');
  await expect(otherCheck).toContainText('Accepted and queued', { timeout: 10_000 });
  await expect(otherCheck).toHaveAttribute('aria-busy', 'true');
  await expect(otherCheck.getByRole('button', { name: 'Check for updates' })).toBeDisabled();
  state = 'results';
  await expect(otherCheck).toContainText('Published image differs', { timeout: 10_000 });
  const details = otherCheck.locator('details').first();
  await details.locator('summary').click();
  const unchanged = second.waitForResponse(response =>
    response.request().method() === 'GET' && response.url().includes('/projects/check-updates?') && response.status() === 204);
  await unchanged;
  await expect(details).toHaveAttribute('open', '');
  await expect(otherCheck).toHaveAttribute('aria-busy', 'false');
  await expect(otherCheck.locator('[data-image-check-feedback]')).toBeHidden();
  failRefresh = true;
  await expect(otherCheck.getByRole('alert')).toContainText('status could not be refreshed', { timeout: 10_000 });
  failRefresh = false;
  await expect(otherCheck.locator('[data-image-check-feedback]')).toBeHidden({ timeout: 10_000 });
  await expect(details).toHaveAttribute('open', '');
  await second.close();
});

test('a stale status poll cannot overwrite a newly queued check', async ({ page }) => {
  await routeInventory(page);
  let releasePoll;
  await page.route('**/projects/check-updates*', async route => {
    if (route.request().method() === 'GET') {
      await new Promise(resolve => { releasePoll = resolve; });
      return route.fulfill({ contentType: 'text/html', body: fixtures['image-check-initial'] });
    }
    return route.fulfill({ contentType: 'text/html', body: fixtures['image-check-queued'] });
  });
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  await page.getByRole('dialog').getByRole('tab', { name: 'Updates' }).click();
  await expect.poll(() => typeof releasePoll, { timeout: 10_000 }).toBe('function');
  const check = page.locator('#image-check');
  await check.getByRole('button', { name: 'Check for updates' }).click();
  await expect(check).toContainText('Accepted and queued');
  releasePoll();
  await expect(check).toHaveAttribute('aria-busy', 'true');
  await expect(check.getByRole('button', { name: 'Check for updates' })).toBeDisabled();
});

test('Update work breakdown remains readable across viewports', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await routeInventory(page);
  await page.route('**/projects/action-output*', route => route.fulfill({
    contentType: 'text/html',
    headers: { 'Content-Security-Policy': csp },
    body: fixtures['action-output-active'],
  }));
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('tab', { name: 'Updates', exact: true }).click();
  const output = page.locator('#action-output');
  await expect(output).toContainText('1 succeeded of 3 currently known work items');
  await expect(output).toContainText('Current work: preparing an image.');
  await expect(output.getByLabel('Overall Update progress')).toHaveAttribute('value', '48');
  await expect(output).toContainText('48% estimated');
  for (const [name, size] of [
    ['desktop', { width: 1440, height: 900 }],
    ['compact', { width: 390, height: 844 }],
  ]) {
    await page.setViewportSize(size);
    expect(await dialog.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
    if (testInfo.project.name === 'chromium') {
      for (const theme of ['light', 'dark']) {
        await page.emulateMedia({ colorScheme: theme });
        await page.screenshot({ path: `test-results/update-work-${name}-${theme}.png` });
      }
    }
  }
});

test('stack output displays independent progress and stops polling after completion', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await routeInventory(page);
  let outputRequests = 0;
  let failOutput = false;
  await page.route('**/projects/action-output*', route => {
    outputRequests++;
    if (failOutput) {
      return route.fulfill({
        status: 503,
        headers: { 'Content-Security-Policy': csp },
        body: 'Command output unavailable',
      });
    }
    return route.fulfill({
      contentType: 'text/html',
      headers: { 'Content-Security-Policy': csp },
      body: fixtures[outputRequests === 1 ? 'action-output-active' : 'action-output-done'],
    });
  });
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto('/projects');
  await page.getByRole('link', { name: 'media-services', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('tab', { name: 'Updates', exact: true }).click();
  const output = page.locator('#action-output');
  await expect(output).toContainText('Synthetic progress preview only.');
  await expect(output.locator('.action-output-resource progress')).toHaveAttribute('value', '42');
  await expect(output.locator('.action-output-resource .action-output-progress span')).toHaveCSS('white-space', 'nowrap');
  await expect(output).toHaveAttribute('hx-trigger', 'every 2s');
  expect(outputRequests).toBe(1);
  if (testInfo.project.name === 'chromium') {
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: `test-results/action-output-active-${theme}.png` });
    }
  }
  const activeResource = output.locator('[data-output-resource]');
  await activeResource.locator('summary').click();
  await expect(activeResource).not.toHaveAttribute('open');
  await activeResource.locator('summary').focus();
  await expect(output).toContainText('Synthetic completed preview only.', { timeout: 5000 });
  await expect(output).toContainText('Succeeded');
  await expect(output).toContainText('Applied services: web');
  await expect(output).toContainText('worker: mixed replicas');
  await expect(output.locator('.action-output-resource progress')).toHaveAttribute('value', '100');
  const completedResource = output.locator('[data-output-resource]');
  await expect(completedResource).not.toHaveAttribute('open');
  await expect(completedResource.locator('summary')).toBeFocused();
  await expect(output).not.toHaveAttribute('hx-trigger', 'every 2s');
  await expect(output).not.toHaveAttribute('hx-get');
  expect(outputRequests).toBe(2);
  await page.waitForTimeout(2200);
  expect(outputRequests).toBe(2);
  await completedResource.locator('summary').click();
  await expect(completedResource).toHaveAttribute('open', '');
  expect(outputRequests).toBe(2);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await dialog.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
  await expect(output.locator('.action-output-resource progress')).toBeVisible();
  if (testInfo.project.name === 'chromium') {
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: `test-results/action-output-compact-${theme}.png` });
    }
  }
  failOutput = true;
  await dialog.getByRole('link', { name: 'Refresh details' }).click();
  const feedback = page.locator('#action-output [data-action-output-feedback]');
  await expect(feedback).toContainText('Refresh the page to try again');
  await expect(page.locator('#action-output')).toHaveAttribute('aria-busy', 'false');
  expect(outputRequests).toBe(3);
  expect(errors).toEqual([]);
});

test.describe('already-loaded native image-check form', () => {
  test.use({ javaScriptEnabled: false });
  test('posts without htmx and refreshes the queued result', async ({ page }) => {
    let submitted = false;
    await page.route('**/projects*', route => serve(route, submitted ? 'projects-checked' : 'projects-selected'));
    await page.route('**/projects/check-updates', route => {
      expect(route.request().headers()['hx-request']).toBeUndefined();
      submitted = true;
      return serve(route, 'projects-queued');
    });
    await page.goto(`/projects?_content=1&details=${encodeURIComponent('/projects/media-services')}`);
    await page.getByRole('button', { name: 'Check for updates' }).click();
    await expect(page.locator('#image-check')).toContainText('Accepted and queued');
    await page.getByRole('link', { name: 'Refresh details' }).click();
    await expect(page.locator('#image-check')).toContainText('Published image differs');
    await expect(page.getByRole('heading', { name: 'Updates', exact: true })).toBeVisible();
  });
});

test('stack details overlay the shared inventory table without displacement and support keyboard access', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await routeInventory(page);
  const cspErrors = [];
  page.on('console', message => { if (/content.security.policy|refused to execute/i.test(message.text())) cspErrors.push(message.text()); });
  await page.goto('/projects');
  await expect(page.locator('#projects-list-title')).toContainText('media-services');
  const main = page.locator('main');
  const before = await main.boundingBox();
  const link = page.getByRole('link', { name: 'media-services', exact: true });
  await link.click();
  const dialog = page.getByRole('dialog', { name: 'media-services', exact: true });
  await expect(dialog).toBeVisible();
  expect(await dialog.evaluate(element => element.matches(':modal'))).toBe(false);
  expect(await main.boundingBox()).toEqual(before);
  const bounds = await dialog.boundingBox();
  expect(bounds.x + bounds.width).toBe(1440);
  expect(bounds.width).toBe(400);
  expect(bounds.y).toBe(44);
  await expect(link).toHaveAttribute('aria-current', 'true');
  await dialog.locator('.resource-details-header').hover();
  const row = main.getByRole('row').filter({ has: link });
  const selectedColor = await row.evaluate(element => getComputedStyle(element).backgroundColor);
  await link.hover();
  await expect(row).toHaveCSS('background-color', selectedColor);
  await expect(page.locator('.inventory-item')).toHaveCount(0);
  await expect(main.getByRole('table')).toHaveCount(1);
  await expect(dialog.getByRole('heading', { name: 'media-services', exact: true })).toBeVisible();
  await dialog.getByRole('tab', { name: 'Configuration' }).click();
  await expect(dialog.getByRole('tabpanel')).toContainText('/projects/media-services');
  await page.keyboard.press('ArrowLeft');
  await expect(dialog.getByRole('tab', { name: 'Overview' })).toBeFocused();
  await expect(dialog.getByRole('tab', { name: 'Overview' })).toHaveAttribute('aria-selected', 'true');
  if (testInfo.project.name === 'chromium') {
    await dialog.locator('.resource-details-header').click({ position: { x: 8, y: 8 } });
    for (const theme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: `test-results/resource-details-stack-${theme}.png` });
    }
  }
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  await expect(link).toBeFocused();
  await expect(link).not.toHaveAttribute('aria-current');
  await main.getByRole('cell', { name: 'Active', exact: true }).click();
  await expect(dialog).toBeVisible();
  await dialog.getByRole('link', { name: 'Close details' }).click();
  expect(cspErrors).toEqual([]);
});

test('container selection replaces pending requests, reports errors and cannot reopen after closing', async ({ page }, testInfo) => {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.setViewportSize({ width: 1440, height: 900 });
  let release;
  let fulfilled;
  let hold = true;
  let fail = false;
  await page.route('**/containers*', async route => {
    const selected = new URL(route.request().url()).searchParams.get('details');
    if (selected === firstID && hold) {
      await new Promise(resolve => { release = resolve; });
      await serve(route);
      fulfilled();
      return;
    }
    if (selected && fail) return route.fulfill({ status: 503, body: 'Snapshot unavailable' });
    return serve(route);
  });
  await page.goto('/containers');
  const first = page.getByRole('link', { name: 'media-services-web-1', exact: true });
  const second = page.getByRole('link', { name: 'media-services-database-1', exact: true });
  await first.click();
  await expect(page.locator('[data-resource-details-request]')).toContainText('Loading details');
  await expect(page.locator('[data-resource-request-skeleton]')).toBeVisible();
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await expect(page.locator('[data-resource-request-skeleton]')).toHaveCSS('animation-name', 'none');
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await expect.poll(() => typeof release).toBe('function');
  const aborted = page.waitForEvent('requestfailed', request => request.url().includes(firstID));
  await page.evaluate(() => { window.drawerSettled = new Promise(resolve => document.addEventListener('htmx:afterSettle', resolve, { once: true })); });
  await second.click();
  await aborted;
  await page.evaluate(() => window.drawerSettled);
  const dialog = page.getByRole('dialog');
  await expect(dialog).toHaveAccessibleName('media-services-database-1');
  await expect(page.locator('[data-resource-details-request]')).toBeHidden();
  await expect(page.locator('[data-request-loading]')).toHaveCount(0);
  await expect(dialog.locator('.resource-details-fallback-heading').first()).toBeHidden();
  const late = new Promise(resolve => { fulfilled = resolve; });
  release();
  await late;
  await expect(dialog).toHaveAccessibleName('media-services-database-1');
  hold = false;
  fail = true;
  await first.click();
  await expect(dialog.getByRole('alert')).toContainText('Details could not be loaded');
  await expect(page.locator('[data-resource-request-skeleton]')).toBeHidden();
  await expect(page.locator('[data-request-loading]')).toHaveCount(0);
  await expect(dialog).toHaveAccessibleName('media-services-database-1');
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  fail = false;
  hold = true;
  release = null;
  await first.click();
  await expect(page.locator('[data-resource-details-request]')).toContainText('Loading details');
  await expect.poll(() => typeof release).toBe('function');
  const cancelled = page.waitForEvent('requestfailed', request => request.url().includes(firstID));
  await page.getByRole('button', { name: 'Dismiss' }).click();
  await cancelled;
  const closed = new Promise(resolve => { fulfilled = resolve; });
  release();
  await closed;
  hold = false;
  await second.click();
  await expect(dialog).toHaveAccessibleName('media-services-database-1');
  await page.keyboard.press('Escape');
  await first.click();
  await expect(dialog).toHaveAccessibleName('media-services-web-1');
  await expect(dialog.getByRole('alert')).toBeHidden();
  await page.evaluate(() => { window.drawerSettled = new Promise(resolve => document.addEventListener('htmx:afterSettle', resolve, { once: true })); });
  await dialog.getByRole('link', { name: 'Refresh details' }).click();
  await page.evaluate(() => window.drawerSettled);
  await expect(dialog.locator('.resource-details-fallback-heading').first()).toBeHidden();
  if (testInfo.project.name === 'chromium') {
    for (const theme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: `test-results/resource-details-container-${theme}.png` });
    }
    await dialog.getByRole('tab', { name: 'Configuration' }).click();
    await dialog.locator('.resource-details-header').click({ position: { x: 8, y: 8 } });
    await page.screenshot({ path: 'test-results/resource-details-container-configuration.png' });
  }
  expect(errors).toEqual([]);
});

test('modified resource links open a new tab without changing the existing drawer', async ({ page, context }, testInfo) => {
  test.skip(testInfo.project.name !== 'chromium', 'Desktop Chromium verifies native modified-click navigation.');
  await context.route('**/containers*', route => serve(route));
  await page.goto('/containers');
  const first = page.getByRole('link', { name: 'media-services-web-1', exact: true });
  let popupPromise = context.waitForEvent('page');
  await first.click({ modifiers: ['Control'] });
  let popup = await popupPromise;
  await popup.waitForLoadState();
  await expect(popup).toHaveURL(new RegExp(`details=${firstID}`));
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await popup.close();
  await first.click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toHaveAccessibleName('media-services-web-1');
  await dialog.evaluate(element => { window.originalDrawer = element; });
  popupPromise = context.waitForEvent('page');
  await dialog.getByRole('link', { name: 'Refresh details' }).click({ modifiers: ['Control'] });
  popup = await popupPromise;
  await popup.waitForLoadState();
  await expect(popup).toHaveURL(new RegExp(`details=${firstID}`));
  await expect(dialog).toHaveAccessibleName('media-services-web-1');
  expect(await dialog.evaluate(element => element === window.originalDrawer)).toBe(true);
  await popup.close();
});

test('narrow details use the full screen, contain long content and scroll independently', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 390, height: 720 });
  await page.route('**/containers*', route => {
    return serve(route, new URL(route.request().url()).searchParams.has('details') ? 'container-long' : 'containers');
  });
  await page.goto('/containers');
  const link = page.getByRole('link', { name: 'media-services-web-1', exact: true });
  if (testInfo.project.use.hasTouch) await link.tap();
  else await link.click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  expect(await dialog.evaluate(element => element.matches(':modal'))).toBe(true);
  const bounds = await dialog.boundingBox();
  expect(bounds.x).toBe(0);
  expect(bounds.y).toBe(0);
  expect(bounds.width).toBe(390);
  expect(bounds.height).toBe(720);
  await dialog.getByRole('tab', { name: 'Configuration' }).click();
  const body = dialog.locator('.resource-details-body');
  expect(await body.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
  const scrollBefore = await page.evaluate(() => document.scrollingElement.scrollTop);
  await body.evaluate(element => { element.scrollTop = element.scrollHeight; });
  expect(await body.evaluate(element => element.scrollTop)).toBeGreaterThan(0);
  expect(await page.evaluate(() => document.scrollingElement.scrollTop)).toBe(scrollBefore);
  await page.keyboard.press('Tab');
  expect(await page.evaluate(() => Boolean(document.activeElement.closest('dialog')))).toBe(true);
  if (testInfo.project.name === 'mobile-chromium') {
    await page.screenshot({ path: 'test-results/resource-details-container-mobile-overflow.png' });
  }
  await dialog.getByRole('link', { name: 'Close details' }).click();
  await expect(dialog).toHaveCount(0);
  await expect(link).toBeFocused();
});

test.describe('without JavaScript', () => {
  test.use({ javaScriptEnabled: false });
  test('selected details expose both sections and close through an ordinary inventory link', async ({ page }) => {
    await routeInventory(page);
    await page.goto(`/containers?details=${firstID}`);
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('Compose association');
    await expect(dialog).toContainText('Container ID');
    await dialog.getByRole('link', { name: 'Close details' }).click();
    await expect(page).toHaveURL(/\/containers$/);
    await expect(page.getByRole('dialog')).toHaveCount(0);
  });
});

test('stack action placeholders remain disabled and do not open details', async ({ page }, testInfo) => {
  await routeInventory(page);
  await page.goto('/projects');
  const actions = page.getByRole('group', { name: 'Actions for media-services' });
  const row = actions.locator('xpath=../..');
  for (const name of ['Update', 'Up', 'Down']) {
    const button = actions.getByRole('button', { name: `${name} media-services` });
    await expect(button).toBeDisabled();
    await expect(button).toHaveAttribute('title', `${name} is not available yet.`);
  }
  await actions.dispatchEvent('click');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page.locator('.inventory-footnote')).toContainText('Stack actions are not available yet');
  const columns = page.locator('[data-column-manager="projects-title"] [data-column-controls]');
  await columns.locator('summary').click();
  await columns.getByLabel('Actions', { exact: true }).uncheck();
  await expect(actions).toBeHidden();
  await columns.getByLabel('Actions', { exact: true }).check();
  await expect(actions).toBeVisible();
  await columns.locator('summary').click();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await actions.scrollIntoViewIfNeeded();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    if (width === 390) {
      const linkBounds = await row.getByRole('link', { name: 'media-services', exact: true }).boundingBox();
      const actionBounds = await actions.boundingBox();
      const tableBounds = await page.getByRole('region', { name: 'Projects table' }).boundingBox();
      expect(linkBounds.x).toBeGreaterThanOrEqual(tableBounds.x);
      expect(linkBounds.x + linkBounds.width).toBeLessThanOrEqual(actionBounds.x);
      expect(actionBounds.x + actionBounds.width).toBeLessThanOrEqual(tableBounds.x + tableBounds.width);
      const link = row.locator('[data-resource-details-open]');
      await link.evaluate(element => { element.textContent = 'long-stack-name-'.repeat(8); });
      await actions.scrollIntoViewIfNeeded();
      const longLinkBounds = await link.boundingBox();
      const longActionBounds = await actions.boundingBox();
      expect(longLinkBounds.x).toBeGreaterThanOrEqual(tableBounds.x);
      expect(longLinkBounds.x + longLinkBounds.width).toBeLessThanOrEqual(longActionBounds.x);
      expect(longActionBounds.x + longActionBounds.width).toBeLessThanOrEqual(tableBounds.x + tableBounds.width);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      if (testInfo.project.name === 'chromium') {
        await page.screenshot({ path: 'test-results/project-actions-390-long-name.png' });
      }
      await link.evaluate(element => { element.textContent = 'media-services'; });
      await actions.scrollIntoViewIfNeeded();
    }
    const updateBounds = await actions.getByRole('button', { name: 'Update media-services' }).boundingBox();
    if (testInfo.project.use.hasTouch) {
      await page.touchscreen.tap(updateBounds.x + updateBounds.width / 2, updateBounds.y + updateBounds.height / 2);
    } else {
      await page.mouse.click(updateBounds.x + updateBounds.width / 2, updateBounds.y + updateBounds.height / 2);
    }
    await expect(page.getByRole('dialog')).toHaveCount(0);
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      if (testInfo.project.name === 'chromium') {
        await page.screenshot({ path: `test-results/project-actions-${width}-${theme}.png` });
      }
    }
  }
  const link = row.getByRole('link', { name: 'media-services', exact: true });
  await link.focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('dialog')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(link).toBeFocused();
});

test.describe('stack action placeholders without JavaScript', () => {
  test.use({ javaScriptEnabled: false });
  test('remain disabled without client-side behavior', async ({ page }) => {
    await routeInventory(page);
    await page.goto('/projects');
    const actions = page.getByRole('group', { name: 'Actions for media-services' });
    await expect(actions.getByRole('button')).toHaveCount(3);
    for (const button of await actions.getByRole('button').all()) await expect(button).toBeDisabled();
    await expect(page.getByRole('link', { name: 'media-services', exact: true })).toHaveAttribute('href', /details=/);
  });
});
