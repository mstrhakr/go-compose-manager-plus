import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { test, expect } from '@playwright/test';

let fixture;
let observabilityFixtures;
let observabilityHistoryFixtures;
let observabilityInventoryFixtures;
let observabilityPendingFixture;
let observabilityAdvancedHistoryFixture;
let observabilityStableHistoryFixtures;
let dashboardHistoryFixture;
let settingsFixture;
let projectSettingsFixture;
let fixtureStartedAt;
let fixtureFinishedAt;
let navigationFixtures;
const previewCSP = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'";
test.beforeAll(() => {
  const outputDirectory = join(process.cwd(), 'test-results');
  mkdirSync(outputDirectory, { recursive: true });
  const directory = mkdtempSync(join(outputDirectory, 'cmp-dashboard-preview-'));
  try {
    fixtureStartedAt = Date.now();
    execFileSync('go', ['test', './internal/web', '-run', '^TestSyntheticDashboardPreview$', '-count=1'], {
      env: { ...process.env, CMP_UI_PREVIEW_DIR: directory },
      stdio: 'pipe',
    });
    fixtureFinishedAt = Date.now();
    fixture = readFileSync(join(directory, 'dashboard.html'), 'utf8');
    dashboardHistoryFixture = readFileSync(join(directory, 'dashboard-history.html'), 'utf8');
    settingsFixture = readFileSync(join(directory, 'settings.html'), 'utf8');
    projectSettingsFixture = readFileSync(join(directory, 'project-settings.html'), 'utf8');
    observabilityFixtures = Array.from({ length: 7 }, (_, index) =>
      readFileSync(join(directory, `observability-${index}.html`), 'utf8'));
    observabilityHistoryFixtures = Array.from({ length: 7 }, (_, index) =>
      readFileSync(join(directory, `observability-history-${index}.html`), 'utf8'));
    observabilityInventoryFixtures = Array.from({ length: 7 }, (_, index) =>
      readFileSync(join(directory, `observability-inventory-${index}.html`), 'utf8'));
    observabilityPendingFixture = readFileSync(join(directory, 'observability-pending.html'), 'utf8');
    observabilityAdvancedHistoryFixture = readFileSync(join(directory, 'observability-history-advanced.html'), 'utf8');
    observabilityStableHistoryFixtures = [0, 1].map(index =>
      readFileSync(join(directory, `observability-history-stable-${index}.html`), 'utf8'));
    execFileSync('go', ['test', './internal/web', '-run', '^TestSyntheticResourceDetailsPreview$', '-count=1'], {
      env: { ...process.env, CMP_UI_PREVIEW_DIR: directory }, stdio: 'pipe',
    });
    navigationFixtures = Object.fromEntries([
      'projects', 'containers', 'activity', 'activity-selected', 'activity-list', 'workspace-loading',
      'stack',
      'navigation-shell-_', 'navigation-shell-_containers', 'navigation-shell-_settings',
      'navigation-shell-_settings_projects', 'navigation-shell-_activity',
      'update-overview-empty', 'action-output-done',
    ].map(name => [name, readFileSync(join(directory, `${name}.html`), 'utf8')]));
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
});

async function serveNavigation(route) {
  const url = new URL(route.request().url());
  if (url.pathname === '/projects' && url.searchParams.has('details') &&
      route.request().headers()['hx-request'] === 'true') {
    return route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': previewCSP }, body: navigationFixtures.stack });
  }
  if (url.pathname.startsWith('/containers/observability')) {
    if (url.pathname === '/containers/observability' && !url.searchParams.has('_content') && !url.searchParams.has('container')) {
      return route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': previewCSP }, body: observabilityPendingFixture });
    }
    return serveObservability(route);
  }
  const partials = {
    '/dashboard/history': dashboardHistoryFixture,
    '/activity/queue': navigationFixtures['activity-list'],
    '/projects/update/overview': navigationFixtures['update-overview-empty'],
    '/projects/action-output': navigationFixtures['action-output-done'],
  };
  const pages = {
    '/': fixture, '/projects': navigationFixtures.projects, '/containers': navigationFixtures.containers,
    '/activity': navigationFixtures[url.searchParams.has('job') ? 'activity-selected' : 'activity'],
    '/settings': settingsFixture, '/settings/projects': projectSettingsFixture,
  };
  const shell = url.pathname === '/projects' ? navigationFixtures['workspace-loading']
    : navigationFixtures[`navigation-shell-${url.pathname.replaceAll('/', '_')}`];
  const body = partials[url.pathname] || (url.searchParams.has('_content') || route.request().headers()['hx-request'] === 'true'
    ? pages[url.pathname] : shell);
  return body ? route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': previewCSP }, body }) : route.continue();
}

test('shared sidebar persists through page navigation, loading, history and uniform widths', async ({ page }, testInfo) => {
  test.setTimeout(90_000);
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.route('**/*', serveNavigation);
  await page.goto('/projects');
  await expect(page.locator('#workspace-content > main h1')).toHaveText('Compose projects');
  await page.evaluate(() => {
    window.navigationDocument = document;
    window.navigationSidebar = document.getElementById('workspace-sidebar');
    window.navigationRail = document.getElementById('main-navigation');
  });
  let releaseSettings;
  const settingsPending = new Promise(resolve => { releaseSettings = resolve; });
  await page.route('**/settings', async route => {
    await settingsPending;
    return serveNavigation(route);
  });
  await page.getByRole('link', { name: 'Settings', exact: true }).click();
  try {
    await expect(page.locator('#workspace-sidebar')).toHaveAttribute('aria-busy', 'true');
    await expect(page.locator('.sidebar-navigation-loading .skeleton-block')).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Compose projects' })).toBeVisible();
    await page.emulateMedia({ reducedMotion: 'reduce' });
    await expect(page.locator('.sidebar-navigation-loading .skeleton-block')).toHaveCSS('animation-name', 'none');
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    if (testInfo.project.name === 'chromium') {
      for (const width of [1440, 390]) {
        await page.setViewportSize({ width, height: 900 });
        for (const theme of ['light', 'dark']) {
          await page.emulateMedia({ colorScheme: theme });
          await page.screenshot({ path: `test-results/persistent-sidebar-loading-${width}-${theme}.png` });
        }
      }
    }
  } finally {
    releaseSettings();
  }
  await expect(page.getByRole('heading', { name: 'Observability settings', exact: true })).toBeVisible();
  await page.setViewportSize({ width: 1440, height: 900 });
  const pages = [
    ['/settings/projects', 'Project settings'], ['/', 'System status'], ['/containers', 'Containers'],
    ['/containers/observability', 'Container observability'], ['/activity', 'Activity'], ['/projects', 'Compose projects'],
  ];
  for (const [path, title] of pages) {
    const link = page.locator(`a[href="${path}"]`).first();
    if (testInfo.project.use.hasTouch) await link.tap();
    else await link.click();
    await expect(page.locator('#workspace-content > main h1')).toHaveText(title);
    await expect(page.locator('#workspace-content > main.workspace-loading')).toHaveCount(0);
    await expect(page.locator('#workspace-sidebar > .host-sidebar')).toBeVisible();
    expect(await page.evaluate(() => document === window.navigationDocument &&
      document.getElementById('workspace-sidebar') === window.navigationSidebar &&
      document.getElementById('main-navigation') === window.navigationRail)).toBe(true);
    expect((await page.locator('#workspace-sidebar').boundingBox()).width).toBe(240);
    for (const width of [900, 390]) {
      await page.setViewportSize({ width, height: 900 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      const side = await page.locator('#workspace-sidebar').boundingBox();
      const main = await page.locator('#workspace-content > main').boundingBox();
      expect(side.y + side.height).toBeLessThanOrEqual(main.y + 0.5);
      if (testInfo.project.name === 'chromium') {
        await page.screenshot({ path: `test-results/persistent-sidebar-${path.replaceAll('/', '_') || 'overview'}-${width}.png` });
      }
      const lastControl = page.locator('#workspace-sidebar button[type="submit"]').last();
      if (await lastControl.count()) {
        await lastControl.evaluate(element => element.blur());
        await lastControl.focus();
        await expect(lastControl).toBeFocused();
        const bounds = await lastControl.boundingBox();
        const frame = await page.locator('#workspace-sidebar').boundingBox();
        expect(bounds.y).toBeGreaterThanOrEqual(frame.y);
        expect(bounds.y + bounds.height).toBeLessThanOrEqual(frame.y + frame.height);
        await page.locator('#workspace-sidebar').evaluate(element => { element.scrollTop = 0; });
      }
    }
    await page.setViewportSize({ width: 1440, height: 900 });
    if (path === '/containers/observability') {
      await expect(page.locator('[data-live-status]')).toContainText('Following · updated');
      await page.getByRole('navigation', { name: 'Filtered containers' }).getByRole('link').nth(1).click();
      await expect(page.locator('[data-timeline]')).toHaveAttribute('data-container', 'b'.repeat(64));
    }
    if (testInfo.project.name === 'chromium') {
      for (const theme of ['light', 'dark']) {
        await page.emulateMedia({ colorScheme: theme });
        await page.screenshot({ path: `test-results/persistent-sidebar-${path.replaceAll('/', '_') || 'overview'}-${theme}.png` });
      }
    }
  }
  await page.goBack();
  await expect(page.locator('#workspace-content > main h1')).toHaveText('Activity');
  await page.goBack();
  await expect(page.locator('[data-timeline]')).toHaveAttribute('data-container', 'b'.repeat(64));
  await page.goForward();
  await expect(page.locator('#workspace-content > main h1')).toHaveText('Activity');
  expect(await page.evaluate(() => document === window.navigationDocument &&
    document.getElementById('workspace-sidebar') === window.navigationSidebar)).toBe(true);
  expect(await page.evaluate(() => (localStorage.getItem('htmx-history-cache') || '').includes('Synthetic'))).toBe(false);
  expect(errors).toEqual([]);
});

test('fragment-only Back navigation does not reload the workspace', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/projects', { waitUntil: 'domcontentloaded' });
  await expect(page.locator('#workspace-content > main h1')).toHaveText('Compose projects');
  await page.evaluate(() => {
    const fetchWorkspace = window.fetch;
    window.workspaceFetchCount = 0;
    window.fetch = (...args) => {
      window.workspaceFetchCount++;
      return fetchWorkspace(...args);
    };
    history.pushState(null, '', '#projects-list-title');
  });
  await expect(page).toHaveURL(/\/projects#projects-list-title$/);
  await page.evaluate(() => history.back());
  await expect(page).toHaveURL(/\/projects$/);
  await expect(page.locator('#workspace-content > main h1')).toHaveText('Compose projects');
  expect(await page.evaluate(() => window.workspaceFetchCount)).toBe(0);
});

test('fragment-only Back after Activity selection preserves the workspace and sidebar', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/activity');
  await expect(page.getByRole('heading', { name: 'Activity', exact: true })).toBeVisible();
  await page.evaluate(() => { window.navigationSidebar = document.getElementById('workspace-sidebar'); });

  let historyRestoreRequests = 0;
  page.on('request', request => {
    if (new URL(request.url()).pathname === '/activity' &&
        request.headers()['hx-history-restore-request'] === 'true') historyRestoreRequests++;
  });
  await page.locator('[data-queue-job]').first().click();
  await expect(page.getByRole('heading', { name: 'Selected job', exact: true })).toBeVisible();
  await expect(page).toHaveURL(/\/activity\?job=/);
  expect(await page.evaluate(() => history.state?.htmx)).toBe(true);

  await page.evaluate(() => history.pushState(history.state, '', `${location.href}#activity-fragment-probe`));
  await expect(page).toHaveURL(/\/activity\?job=.*#activity-fragment-probe$/);
  await page.evaluate(() => history.back());
  await expect(page).toHaveURL(/\/activity\?job=[^#]+#queue-job$/);
  await expect(page.getByRole('heading', { name: 'Selected job', exact: true })).toBeVisible();
  expect(historyRestoreRequests).toBe(0);
  expect(await page.evaluate(() => document.getElementById('workspace-sidebar') === window.navigationSidebar)).toBe(true);
});

test('inventory finishing during navigation keeps the sidebar skeleton and failed navigation resumes history', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  let releaseInventory;
  const inventoryPending = new Promise(resolve => { releaseInventory = resolve; });
  let inventoryRequested = false;
  await page.route('**/containers/observability/inventory?*', async route => {
    inventoryRequested = true;
    await inventoryPending;
    return serveObservability(route);
  });
  let historyRequests = 0;
  page.on('request', request => {
    if (new URL(request.url()).pathname === '/containers/observability/history') historyRequests++;
  });
  let releaseNavigation;
  const navigationPending = new Promise(resolve => { releaseNavigation = resolve; });
  await page.route('**/settings', async route => {
    await navigationPending;
    return route.fulfill({ status: 503 });
  });
  await page.goto('/containers/observability');
  await expect.poll(() => inventoryRequested).toBe(true);
  try {
    await page.getByRole('link', { name: 'Settings', exact: true }).click();
    await expect(page.locator('.sidebar-navigation-loading')).toBeVisible();
    releaseInventory();
    await expect(page.locator('#workspace-sidebar #inventory-filters')).toHaveCount(1);
    await expect(page.locator('[data-container-id]')).toHaveCount(4);
    await expect(page.locator('.sidebar-navigation-loading')).toBeVisible();
    expect(historyRequests).toBe(0);
  } finally {
    releaseInventory();
    releaseNavigation();
  }
  await expect(page.locator('[data-navigation-feedback]')).toContainText('previous view is still displayed');
  await expect(page.locator('.sidebar-navigation-loading')).toHaveCount(0);
  await expect(page.locator('[data-live-status]')).toContainText('Following · updated');
  await expect(page.locator('#workspace-sidebar #inventory-filters')).toBeVisible();
});

test('late inventory cannot replace the rollback URL during failed Back navigation', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/settings');
  await page.locator('#main-navigation a[href="/containers"]').click();
  await expect(page.locator('#workspace-content > main h1')).toHaveText('Containers');

  let releaseInventory;
  const inventoryPending = new Promise(resolve => { releaseInventory = resolve; });
  let inventoryRequested = false;
  let inventoryResolved = false;
  await page.route('**/containers/observability/inventory?*', async route => {
    inventoryRequested = true;
    await inventoryPending;
    await serveObservability(route);
    inventoryResolved = true;
  });
  await page.getByRole('link', { name: 'Observability', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Container observability', exact: true })).toBeVisible();
  await expect.poll(() => inventoryRequested).toBe(true);
  const committedURL = page.url();

  let releaseNavigation;
  const navigationPending = new Promise(resolve => { releaseNavigation = resolve; });
  let navigationRequested = false;
  await page.route(/\/containers$/, async route => {
    navigationRequested = true;
    await navigationPending;
    await route.fulfill({ status: 503 });
  });
  try {
    await page.goBack();
    await expect.poll(() => navigationRequested).toBe(true);
    releaseInventory();
    await expect.poll(() => inventoryResolved).toBe(true);
    await expect(page.locator('[data-inventory-status]')).toContainText('Synthetic read-only snapshot');
    await expect(page).toHaveURL(/\/containers$/);
  } finally {
    releaseInventory();
    releaseNavigation();
  }
  await expect(page.locator('[data-navigation-feedback]')).toContainText('previous view is still displayed');
  await expect(page).toHaveURL(committedURL);
  await expect(page.getByRole('heading', { name: 'Container observability', exact: true })).toBeVisible();
});

test('late initial content cannot replace a newer sidebar and expired navigation returns to login', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  let initialRequested = false;
  await page.route('**/projects?_content=1', async route => {
    initialRequested = true;
    await pending;
    return serveNavigation(route);
  });
  await page.goto('/projects');
  await expect.poll(() => initialRequested).toBe(true);
  await page.evaluate(() => { window.navigationSidebar = document.getElementById('workspace-sidebar'); });
  try {
    await page.getByRole('link', { name: 'Settings', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Observability settings', exact: true })).toBeVisible();
  } finally {
    release();
  }
  await expect(page.getByRole('navigation', { name: 'Settings categories' })).toBeVisible();
  await expect(page.locator('#workspace-content')).toHaveAttribute('data-view', 'settings');
  expect(await page.evaluate(() => document.getElementById('workspace-sidebar') === window.navigationSidebar)).toBe(true);
  await page.route('**/activity', route => route.continue());
  await page.route('**/login', route => route.fulfill({ contentType: 'text/html', body: 'Synthetic expired-session login' }));
  await page.getByRole('link', { name: 'Activity', exact: true }).click();
  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByText('Synthetic expired-session login')).toBeVisible();
});

test('failed navigation makes an interrupted initial workspace load retryable', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  let initialRequested = false;
  await page.route('**/projects?_content=1', async route => {
    initialRequested = true;
    await pending;
    await serveNavigation(route);
  });
  await page.route('**/settings', route => route.fulfill({ status: 503 }));
  await page.goto('/projects');
  await expect.poll(() => initialRequested).toBe(true);
  const aborted = page.waitForEvent('requestfailed', { predicate: request => new URL(request.url()).searchParams.has('_content') });
  try {
    await page.getByRole('link', { name: 'Settings', exact: true }).click();
    await aborted;
    await expect(page.locator('[data-navigation-feedback]')).toContainText('previous view is still displayed');
    await expect(page.getByRole('button', { name: 'Retry', exact: true })).toBeVisible();
  } finally {
    release();
  }
  await page.unroute('**/projects?_content=1');
  await page.getByRole('button', { name: 'Retry', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Compose projects', exact: true })).toBeVisible();
});

test('Settings forms preserve the sidebar and show request failures without implying success', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  let fail = true;
  await page.route('**/discovery/root', route => {
    expect(route.request().headers()['hx-request']).toBe('true');
    expect(new URLSearchParams(route.request().postData()).get('root')).toBe('/synthetic/stacks');
    return fail ? route.fulfill({ status: 503 }) : route.fulfill({
      contentType: 'text/html', body: projectSettingsFixture
        .replace('Project settings</h1>', 'Project settings</h1><p role="status">Synthetic saved root.</p>')
        .replace(/<div id="mutation-warning-host">.*?<\/div>/s, '<div id="mutation-warning-host"><aside class="mutation-warning" role="alert">Synthetic changed-root safety warning.</aside></div>'),
    });
  });
  await page.goto('/settings/projects');
  await expect(page.getByRole('heading', { name: 'Project settings', exact: true })).toBeVisible();
  await page.evaluate(() => { window.navigationSidebar = document.getElementById('workspace-sidebar'); });
  await page.getByLabel('Discovery root (application-visible path)').fill('/synthetic/stacks');
  await page.getByRole('button', { name: 'Save root' }).click();
  await expect(page.locator('[data-navigation-feedback]')).toContainText('no success is implied');
  await expect(page.getByRole('button', { name: 'Save root' })).toBeEnabled();
  fail = false;
  await page.getByRole('button', { name: 'Save root' }).click();
  await expect(page.getByText('Synthetic saved root.')).toBeVisible();
  await expect(page.locator('#mutation-warning-host')).toHaveText('Synthetic changed-root safety warning.');
  await expect(page.locator('#mutation-warning-host .mutation-warning')).toBeVisible();
  expect(await page.evaluate(() => document.getElementById('workspace-sidebar') === window.navigationSidebar)).toBe(true);
});

test('navigation aborts an older Activity filter request before restoring history', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/activity');
  await expect(page.getByRole('heading', { name: 'Activity', exact: true })).toBeVisible();
  await page.getByRole('link', { name: 'Settings', exact: true }).click();
  await expect(page).toHaveURL(/\/settings$/);
  await page.goBack();
  await expect(page).toHaveURL(/\/activity$/);
  await expect(page.getByRole('heading', { name: 'Activity', exact: true })).toBeVisible();
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  let filterRequested = false;
  await page.route('**/activity?*', async route => {
    filterRequested = true;
    await pending;
    await serveNavigation(route);
  });
  await page.getByLabel('Action', { exact: true }).selectOption('update');
  await page.getByRole('button', { name: 'Apply filters' }).click();
  await expect.poll(() => filterRequested).toBe(true);
  const aborted = page.waitForEvent('requestfailed', { predicate: request => new URL(request.url()).searchParams.get('action') === 'update' });
  try {
    await page.goForward();
    await aborted;
    await expect(page.getByRole('heading', { name: 'Observability settings', exact: true })).toBeVisible();
  } finally {
    release();
  }
  await expect(page).toHaveURL(/\/settings$/);
  await expect(page.getByRole('navigation', { name: 'Settings categories' })).toBeVisible();
});

test('a newer Activity job selection cancels pending workspace navigation', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/activity');
  await expect(page.getByRole('heading', { name: 'Activity', exact: true })).toBeVisible();
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  let navigationRequested = false;
  await page.route('**/settings', async route => {
    navigationRequested = true;
    await pending;
    await serveNavigation(route);
  });
  await page.getByRole('link', { name: 'Settings', exact: true }).click();
  await expect.poll(() => navigationRequested).toBe(true);
  const aborted = page.waitForEvent('requestfailed', { predicate: request => new URL(request.url()).pathname === '/settings' });
  try {
    await page.locator('[data-queue-job]').first().click();
    await aborted;
    await expect(page.getByRole('heading', { name: 'Selected job', exact: true })).toBeVisible();
  } finally {
    release();
  }
  await expect(page).toHaveURL(/\/activity\?job=/);
  await expect(page.locator('#workspace-sidebar')).toHaveAttribute('aria-busy', 'false');
});

test('navigation aborts a pending settings response and reports its uncertain outcome', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/settings/projects');
  await expect(page.getByRole('heading', { name: 'Project settings', exact: true })).toBeVisible();
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  let saveRequested = false;
  await page.route('**/discovery/root', async route => {
    saveRequested = true;
    await pending;
    await route.fulfill({ contentType: 'text/html', body: projectSettingsFixture });
  });
  await page.getByLabel('Discovery root (application-visible path)').fill('/synthetic/stacks');
  await page.getByRole('button', { name: 'Save root' }).click();
  await expect.poll(() => saveRequested).toBe(true);
  const aborted = page.waitForEvent('requestfailed', { predicate: request => new URL(request.url()).pathname === '/discovery/root' });
  try {
    await page.getByRole('link', { name: 'Activity', exact: true }).click();
    await aborted;
    await expect(page.getByRole('heading', { name: 'Activity', exact: true })).toBeVisible();
  } finally {
    release();
  }
  await expect(page.locator('[data-navigation-feedback]')).toContainText('settings request may have completed');
  await expect(page.getByRole('navigation', { name: 'Activity views' })).toBeVisible();
  await expect(page).toHaveURL(/\/activity$/);
});

test('a newer settings save cancels pending workspace navigation', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/settings/projects');
  await expect(page.getByRole('heading', { name: 'Project settings', exact: true })).toBeVisible();
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  let navigationRequested = false;
  await page.route('**/activity', async route => {
    navigationRequested = true;
    await pending;
    await serveNavigation(route);
  });
  await page.route('**/discovery/root', route => route.fulfill({
    contentType: 'text/html',
    body: projectSettingsFixture.replace('Project settings</h1>', 'Project settings</h1><p role="status">Synthetic saved root.</p>'),
  }));
  await page.getByRole('link', { name: 'Activity', exact: true }).click();
  await expect.poll(() => navigationRequested).toBe(true);
  const aborted = page.waitForEvent('requestfailed', { predicate: request => new URL(request.url()).pathname === '/activity' });
  try {
    await page.getByLabel('Discovery root (application-visible path)').fill('/synthetic/stacks');
    await page.getByRole('button', { name: 'Save root' }).click();
    await aborted;
    await expect(page.getByText('Synthetic saved root.')).toBeVisible();
  } finally {
    release();
  }
  await expect(page).toHaveURL(/\/settings\/projects$/);
  await expect(page.getByRole('navigation', { name: 'Settings categories' })).toBeVisible();
});

test('a newer paused Observability selection cancels pending workspace navigation', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/containers/observability');
  const containers = page.getByRole('navigation', { name: 'Filtered containers' });
  await expect(containers.getByRole('link')).toHaveCount(4);
  const toggle = page.getByRole('button', { name: 'Pause following latest history' });
  await expect(toggle).toBeEnabled();
  await toggle.click();
  await expect(page.getByRole('button', { name: 'Resume following latest history' })).toBeVisible();
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  let navigationRequested = false;
  await page.route('**/settings', async route => {
    navigationRequested = true;
    await pending;
    await serveNavigation(route);
  });
  await page.getByRole('link', { name: 'Settings', exact: true }).click();
  await expect.poll(() => navigationRequested).toBe(true);
  const aborted = page.waitForEvent('requestfailed', { predicate: request => new URL(request.url()).pathname === '/settings' });
  try {
    await containers.getByRole('link').nth(1).click();
    await aborted;
    await expect(containers.getByRole('link').nth(1)).toHaveAttribute('aria-current', 'page');
  } finally {
    release();
  }
  await expect(page).toHaveURL(/\/containers\/observability\?container=/);
  await expect(page.getByRole('heading', { name: 'Container observability', exact: true })).toBeVisible();
});

test('opening a resource drawer cancels pending workspace navigation', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/projects');
  await expect(page.getByRole('heading', { name: 'Compose projects', exact: true })).toBeVisible();
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  let navigationRequested = false;
  await page.route('**/settings', async route => {
    navigationRequested = true;
    await pending;
    await serveNavigation(route);
  });
  await page.getByRole('link', { name: 'Settings', exact: true }).click();
  await expect.poll(() => navigationRequested).toBe(true);
  const aborted = page.waitForEvent('requestfailed', { predicate: request => new URL(request.url()).pathname === '/settings' });
  try {
    await page.locator('#workspace-content [data-resource-details-open]').first().click();
    await aborted;
    await expect(page.locator('[data-resource-details]')).toBeVisible();
    await expect(page.locator('[data-navigation-feedback]')).toBeHidden();
  } finally {
    release();
  }
  await expect(page).toHaveURL(/\/projects$/);
  await expect(page.locator('[data-resource-details]')).toBeVisible();
});

test('canceling pending history navigation restores the displayed page URL', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/settings');
  await expect(page.getByRole('heading', { name: 'Observability settings', exact: true })).toBeVisible();
  await page.locator('#main-navigation a[href="/projects"]').click();
  await expect(page.getByRole('heading', { name: 'Compose projects', exact: true })).toBeVisible();

  let release;
  const pending = new Promise(resolve => { release = resolve; });
  let navigationRequested = false;
  await page.route('**/settings', async route => {
    navigationRequested = true;
    await pending;
    await serveNavigation(route);
  });
  await page.goBack();
  await expect.poll(() => navigationRequested).toBe(true);
  const aborted = page.waitForEvent('requestfailed', { predicate: request => new URL(request.url()).pathname === '/settings' });
  try {
    await page.locator('#workspace-content [data-resource-details-open]').first().click();
    await aborted;
    await expect(page.locator('[data-resource-details]')).toBeVisible();
  } finally {
    release();
  }
  await expect(page).toHaveURL(/\/projects$/);
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Compose projects', exact: true })).toBeVisible();
});

test('failed history navigation restores the URL and retry commits the destination', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/settings');
  await expect(page.getByRole('heading', { name: 'Observability settings', exact: true })).toBeVisible();
  await page.locator('#main-navigation a[href="/projects"]').click();
  await expect(page.getByRole('heading', { name: 'Compose projects', exact: true })).toBeVisible();

  let fail = true;
  await page.route('**/settings', route => fail ? route.fulfill({ status: 503 }) : serveNavigation(route));
  await page.goBack();
  await expect(page.locator('[data-navigation-feedback]')).toContainText('previous view is still displayed');
  await expect(page).toHaveURL(/\/projects$/);
  fail = false;
  await page.getByRole('button', { name: 'Retry navigation' }).click();
  await expect(page.getByRole('heading', { name: 'Observability settings', exact: true })).toBeVisible();
  await expect(page).toHaveURL(/\/settings$/);
});

test('failed Back navigation preserves a locally selected Activity job URL', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/settings');
  await page.locator('#main-navigation a[href="/activity"]').click();
  await expect(page.getByRole('heading', { name: 'Activity', exact: true })).toBeVisible();
  await page.locator('[data-queue-job]').first().click();
  await expect(page.getByRole('heading', { name: 'Selected job', exact: true })).toBeVisible();
  await expect(page).toHaveURL(/\/activity\?job=/);

  await page.route('**/activity*', route => {
    const request = route.request();
    return request.headers()['hx-history-restore-request'] === 'true'
      ? route.fulfill({ status: 503 })
      : serveNavigation(route);
  });
  await page.goBack();
  await expect(page.locator('[data-activity-feedback]')).toContainText('Unable to load Activity history');
  await expect(page).toHaveURL(/\/activity\?job=/);
  await expect(page.getByRole('heading', { name: 'Selected job', exact: true })).toBeVisible();
});

test('sidebar navigation failures retry without reloading and newer selections win', async ({ page }) => {
  await page.route('**/*', serveNavigation);
  await page.goto('/projects');
  await expect(page.locator('#workspace-content > main.workspace-loading')).toHaveCount(0);
  await page.evaluate(() => { window.navigationSidebar = document.getElementById('workspace-sidebar'); });
  let fail = true;
  await page.route('**/settings', route => fail ? route.fulfill({ status: 503 }) : serveNavigation(route));
  await page.getByRole('link', { name: 'Settings', exact: true }).click();
  await expect(page.locator('[data-navigation-feedback]')).toContainText('previous view is still displayed');
  await expect(page.locator('#workspace-sidebar')).toHaveAttribute('aria-busy', 'false');
  await expect(page.locator('.sidebar-navigation-loading')).toHaveCount(0);
  await expect(page).toHaveURL(/\/projects$/);
  fail = false;
  await page.getByRole('button', { name: 'Retry navigation' }).click();
  await expect(page.getByRole('heading', { name: 'Observability settings', exact: true })).toBeVisible();
  await expect(page).toHaveURL(/\/settings$/);
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  await page.route('**/containers', async route => { await pending; return serveNavigation(route); });
  await page.getByRole('link', { name: 'Containers', exact: true }).first().click();
  try {
    await expect(page.locator('#workspace-sidebar')).toHaveAttribute('aria-busy', 'true');
    await page.getByRole('link', { name: 'Activity', exact: true }).click();
    await expect(page.locator('#workspace-content > main h1')).toHaveText('Activity');
  } finally {
    release();
  }
  await expect(page.locator('#workspace-content > main h1')).toHaveText('Activity');
  expect(await page.evaluate(() => document.getElementById('workspace-sidebar') === window.navigationSidebar)).toBe(true);
});

function serveObservability(route) {
  const url = new URL(route.request().url());
  const query = url.searchParams;
  const selected = query.get('container');
  if (url.pathname.endsWith('/inventory') && query.get('q') === 'missing' && selected) {
    return route.fulfill({ status: 404, contentType: 'text/plain', body: 'Container unavailable in this filtered view' });
  }
  const index = query.get('q') === 'database' ? 4 :
    query.get('q') === 'missing' ? (selected === 'b'.repeat(64) ? 6 : 5) :
    selected ? ['a', 'b', 'c', 'd'].findIndex(letter => selected === letter.repeat(64)) : 0;
  if (index < 0) {
    return route.fulfill({ status: 404, contentType: 'text/plain', body: 'Container history unavailable' });
  }
  if (url.pathname.endsWith('/history')) {
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: observabilityHistoryFixtures[index],
    });
  }
  if (url.pathname.endsWith('/inventory')) {
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: observabilityInventoryFixtures[index],
    });
  }
  return route.fulfill({
    status: 200, contentType: 'text/html',
    headers: { 'Content-Security-Policy': previewCSP },
    body: observabilityFixtures[index],
  });
}

test('replacing a live page stops its refresh listeners and timers', async ({ page }) => {
  const fastFixture = fixture.replace(/data-live-interval="\d+"/, 'data-live-interval="100"')
    .replace(/data-refresh-interval="\d+"/g, 'data-refresh-interval="100"');
  await page.route('**/dashboard/history*', route => route.fulfill({ contentType: 'text/html', body: dashboardHistoryFixture }));
  await page.route('**/', route => route.fulfill({ contentType: 'text/html', headers: { 'Content-Security-Policy': previewCSP }, body: fastFixture }));
  await page.goto('/');
  await expect(page.locator('[data-live-page]')).toHaveAttribute('data-live-ready', 'true');
  const replacement = await page.locator('[data-live-page]').evaluate(element => {
    const clone = element.cloneNode(true);
    delete clone.dataset.liveReady;
    return clone.outerHTML;
  });
  await page.route('**/synthetic-live-replacement', route => route.fulfill({ contentType: 'text/html', body: replacement }));
  await page.evaluate(async () => {
    window.oldLivePage = document.querySelector('[data-live-page]');
    window.oldLiveRequests = 0;
    window.newLiveRequests = 0;
    const original = window.htmx.ajax;
    window.htmx.ajax = function(method, url, options) {
      if (options?.source === window.oldLivePage && !window.oldLivePage.isConnected) window.oldLiveRequests++;
      if (options?.source?.matches?.('[data-live-page]') && options.source !== window.oldLivePage) window.newLiveRequests++;
      return original.call(this, method, url, options);
    };
    await window.htmx.ajax('GET', '/synthetic-live-replacement', { target: window.oldLivePage, swap: 'outerHTML' });
    document.dispatchEvent(new Event('visibilitychange'));
  });
  await expect.poll(() => page.evaluate(() => window.newLiveRequests)).toBeGreaterThan(0);
  await page.waitForTimeout(300);
  expect(await page.evaluate(() => window.oldLiveRequests)).toBe(0);
});

for (const width of [1440, 900]) {
  test(`timeline hover details stay above charts, series menus and record tabs at ${width}px`, async ({ page }, testInfo) => {
    test.setTimeout(60_000);
    await page.setViewportSize({ width, height: 1024 });
    await page.route('**/containers/observability**', serveObservability);
    await page.goto('/containers/observability');
    const timeline = page.locator('[data-timeline]');
    const eventMarker = timeline.locator('[data-timeline-marker][data-kind="start"]');
    const tooltip = timeline.getByRole('tooltip');
    const menu = page.locator('.chart-series-details').nth(1);
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      await menu.locator('summary').click();
      for (const [name, surface] of [
        ['chart', page.locator('.chart-plot').nth(1)],
        ['series', menu.locator('.chart-series-list')],
        ['records', page.locator('.observability-record-options')],
      ]) {
        await page.mouse.move(0, 0);
        await page.locator('.console-main').evaluate(element => { element.scrollTop = 0; });
        await surface.scrollIntoViewIfNeeded();
        const bounds = await surface.boundingBox();
        await eventMarker.evaluate((element, top) => {
          const timeline = element.closest('[data-timeline]');
          const rail = timeline.querySelector('[data-timeline-viewport]');
          const slider = timeline.querySelector('[data-timeline-slider]');
          const anchor = Math.min(72, rail.clientHeight * 0.12);
          const scale = (Number(timeline.dataset.end) - Number(timeline.dataset.start)) / rail.clientHeight;
          slider.value = String(Number(element.dataset.timelineSelect) +
            (top - rail.getBoundingClientRect().top - anchor) * scale);
          slider.dispatchEvent(new Event('input', { bubbles: true }));
        }, bounds.y + 4);
        const triggers = timeline.locator('[data-timeline-description]:visible');
        let hoverTrigger = triggers.first();
        let distance = Infinity;
        for (let index = 0; index < await triggers.count(); index++) {
          const candidate = triggers.nth(index);
          const candidateBounds = await candidate.boundingBox();
          const candidateDistance = Math.abs(candidateBounds.y + candidateBounds.height / 2 - (bounds.y + 4));
          if (candidateDistance < distance) {
            distance = candidateDistance;
            hoverTrigger = candidate;
          }
        }
        await hoverTrigger.focus();
        await expect(tooltip).toBeVisible();
        if (testInfo.project.name === 'chromium') {
          await page.screenshot({ path: `test-results/observability-layering-${width}-${theme}-${name}.png` });
        }
        await tooltip.evaluate((element, bounds) => {
          element.style.left = `${Math.max(8, Math.min(window.innerWidth - element.offsetWidth - 8, bounds.x + 4))}px`;
          element.style.top = `${Math.max(8, Math.min(window.innerHeight - element.offsetHeight - 8, bounds.y + 4))}px`;
        }, bounds);
        const overlay = await tooltip.boundingBox();
        const x = Math.max(bounds.x, overlay.x) + 4;
        const y = Math.max(bounds.y, overlay.y) + 4;
        expect(x).toBeLessThan(Math.min(bounds.x + bounds.width, overlay.x + overlay.width));
        expect(y).toBeLessThan(Math.min(bounds.y + bounds.height, overlay.y + overlay.height));
        const above = await tooltip.evaluate((element, point) => {
          element.style.pointerEvents = 'auto';
          const top = document.elementFromPoint(point.x, point.y);
          element.style.removeProperty('pointer-events');
          return top === element || element.contains(top);
        }, { x, y });
        expect(above, `tooltip above ${name} at ${width}px in ${theme} theme`).toBe(true);
        await hoverTrigger.blur();
        await expect(tooltip).toBeHidden();
        await hoverTrigger.focus();
        await expect(tooltip).toBeVisible();
        await hoverTrigger.blur();
        await expect(tooltip).toBeHidden();
      }
      await menu.locator('summary').click();
    }
  });
}

test('dragging timeline labels keeps panning without selecting text', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1024 });
  await page.route('**/containers/observability**', serveObservability);
  await page.goto('/containers/observability');
  const timeline = page.locator('[data-timeline]');
  const start = Number(await timeline.getAttribute('data-start'));
  await timeline.locator('[data-timeline-slider]').evaluate((element, time) => {
    element.value = String(time);
    element.dispatchEvent(new Event('input', { bubbles: true }));
  }, start + 30 * 60 * 1000);
  const label = await timeline.locator('[data-timeline-output]').boundingBox();
  await page.mouse.move(label.x + 8, label.y + label.height / 2);
  await page.mouse.down();
  await page.mouse.move(label.x + 8, label.y + 60, { steps: 6 });
  const first = Number(await timeline.getAttribute('data-selected'));
  expect(first).toBeGreaterThan(start + 30 * 60 * 1000);
  await page.mouse.move(label.x + 8, label.y + 150, { steps: 6 });
  expect(Number(await timeline.getAttribute('data-selected'))).toBeGreaterThan(first);
  await page.mouse.up();
  expect(await page.evaluate(() => window.getSelection().toString())).toBe('');
});

test('timeline scrolls under a fixed cursor, splits clusters with zoom, and explains observation gaps', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 1024 });
  await page.route('**/containers/observability**', serveObservability);
  const cspErrors = [];
  page.on('console', message => {
    if (message.type() === 'error') cspErrors.push(message.text());
  });
  await page.goto('/containers/observability');
  await page.getByRole('button', { name: 'Pause following latest history' }).click();
  const timeline = page.locator('[data-timeline]');
  const panel = timeline.locator('.timeline-panel');
  const viewport = timeline.locator('[data-timeline-viewport]');
  const cursor = timeline.locator('[data-timeline-cursor]');
  const slider = timeline.locator('[data-timeline-slider]');
  const zoom = page.getByRole('slider', { name: 'Timeline zoom' });
  const tooltip = timeline.getByRole('tooltip');
  const gap = timeline.locator('[data-timeline-span="unavailable"]');
  const cursorOffset = async () =>
    (await cursor.boundingBox()).y - (await viewport.boundingBox()).y;
  await gap.hover();
  await expect(tooltip).toContainText('Observation unavailable');
  await expect(tooltip).toContainText('–');
  if (testInfo.project.name === 'chromium') {
    await page.emulateMedia({ colorScheme: 'dark' });
    await page.screenshot({ path: 'test-results/timeline-disconnection-hover-dark.png' });
  }
  await page.keyboard.press('Escape');
  await expect(tooltip).toBeHidden();
  await gap.focus();
  await expect(tooltip).toBeVisible();
  const fixed = await cursorOffset();
  const oldTime = Number(await timeline.getAttribute('data-selected'));
  await viewport.hover({ position: { x: 8, y: 200 } });
  await page.mouse.wheel(0, 120);
  await expect.poll(async () => Number(await timeline.getAttribute('data-selected'))).toBeLessThan(oldTime);
  expect(await cursorOffset()).toBeCloseTo(fixed, 1);
  const scrolledTime = Number(await timeline.getAttribute('data-selected'));
  const viewportBounds = await viewport.boundingBox();
  await page.mouse.move(viewportBounds.x + 8, viewportBounds.y + 220);
  await page.mouse.down();
  await page.mouse.move(viewportBounds.x + 8, viewportBounds.y + 280, { steps: 6 });
  await page.mouse.up();
  expect(Number(await timeline.getAttribute('data-selected'))).toBeGreaterThan(scrolledTime);
  expect(await cursorOffset()).toBeCloseTo(fixed, 1);
  const start = Number(await timeline.getAttribute('data-start'));
  await slider.evaluate((element, value) => {
    element.value = String(value);
    element.dispatchEvent(new Event('input', { bubbles: true }));
  }, start + (41 * 60 + 25) * 1000);
  const setZoom = value => zoom.evaluate((element, level) => {
    element.value = String(level);
    element.dispatchEvent(new Event('input', { bubbles: true }));
  }, value);
  await setZoom(3);
  await expect(timeline.locator('[data-timeline-group] .timeline-badge')).toHaveText(['6']);
  const capture = async suffix => {
    if (testInfo.project.name !== 'chromium') return;
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      await panel.screenshot({ path: `test-results/timeline-alignment-${theme}-${suffix}.png` });
    }
  };
  await capture('grouped-six');
  await setZoom(4);
  await expect(timeline.locator('[data-timeline-group] .timeline-badge')).toHaveText(['3', '3']);
  const badges = await timeline.locator('.timeline-marker:not([hidden]) .timeline-badge').evaluateAll(elements =>
    elements.map(element => {
      const bounds = element.getBoundingClientRect();
      return { top: bounds.top, bottom: bounds.bottom };
    }).sort((a, b) => a.top - b.top));
  for (let index = 1; index < badges.length; index++) expect(badges[index].top).toBeGreaterThanOrEqual(badges[index - 1].bottom);
  await capture('split-three-and-three');
  await timeline.locator('[data-timeline-output]').hover();
  await expect(timeline.locator('[data-timeline-output]')).toHaveAttribute('title', await slider.getAttribute('aria-valuetext'));
  const group = timeline.locator('[data-timeline-group]').first();
  const groupBadge = group.locator('.timeline-badge');
  await groupBadge.hover();
  const contrastRatio = control => control.evaluate(element => {
    const luminance = color => color.match(/\d+/g).slice(0, 3).map(Number).map(value => {
      const channel = value / 255;
      return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
    }).reduce((sum, channel, index) => sum + channel * [0.2126, 0.7152, 0.0722][index], 0);
    const style = getComputedStyle(element);
    const values = [luminance(style.color), luminance(style.backgroundColor)].sort((a, b) => b - a);
    return (values[0] + 0.05) / (values[1] + 0.05);
  });
  expect(await contrastRatio(groupBadge)).toBeGreaterThanOrEqual(4.5);
  expect(await contrastRatio(timeline.getByRole('button', { name: 'Select end of displayed hour' }))).toBeGreaterThanOrEqual(3);
  const selected = await timeline.getAttribute('data-selected');
  await timeline.locator('[data-timeline-group]').first().press('Enter');
  await expect(zoom).toHaveValue('5');
  await expect(slider).toBeFocused();
  await expect(timeline).not.toHaveAttribute('data-selected', selected);
  expect(await cursorOffset()).toBeCloseTo(fixed, 1);
  await timeline.locator('[data-timeline-marker][data-kind="restart"]').evaluate(element => element.after(element.cloneNode(true)));
  await slider.evaluate((element, value) => {
    element.value = String(value);
    element.dispatchEvent(new Event('input', { bubbles: true }));
  }, start + 42 * 60 * 1000);
  await setZoom(6);
  await timeline.locator('[data-timeline-group] .timeline-badge').hover();
  await expect(tooltip).toContainText('Maximum timeline zoom');
  await timeline.locator('[data-timeline-group]').press('Enter');
  await expect(zoom).toHaveValue('6');
  await expect(slider).toBeFocused();
  await timeline.getByRole('button', { name: 'Select end of displayed hour' }).click();
  await expect(timeline).toHaveAttribute('data-selected', await timeline.getAttribute('data-end'));
  await expect(timeline.locator('[data-timeline-output]')).toHaveText(/\d{2}:\d{2}:\d{2}/);
  expect(cspErrors).toEqual([]);
});

test('compact observability keeps long container lists inside their scrolling pane', async ({ page }) => {
  await page.route('**/containers/observability**', serveObservability);
  await page.goto('/containers/observability');
  const pane = page.getByRole('complementary', { name: 'Filtered containers' });
  const names = pane.getByRole('navigation', { name: 'Filtered containers' });
  await names.evaluate(element => {
    const original = element.firstElementChild;
    for (let index = 0; index < 80; index++) {
      const link = original.cloneNode(true);
      link.removeAttribute('aria-current');
      link.lastElementChild.textContent = `extra-container-${index}`;
      element.append(link);
    }
  });
  for (const width of [900, 620, 390]) {
    await page.setViewportSize({ width, height: 800 });
    const before = await pane.evaluate(element => ({
      height: element.clientHeight, content: element.scrollHeight,
      bottom: element.getBoundingClientRect().bottom,
    }));
    expect(before.height).toBeLessThanOrEqual(240);
    expect(before.content).toBeGreaterThan(before.height);
    const toolbar = await page.locator('.workspace-toolbar').boundingBox();
    expect(toolbar.y).toBeGreaterThanOrEqual(before.bottom);
    await page.locator('.console-main').focus();
    await names.getByRole('link').last().focus();
    await expect.poll(() => pane.evaluate(element => element.scrollTop)).toBeGreaterThan(0);
    const last = await names.getByRole('link').last().boundingBox();
    const bounds = await pane.boundingBox();
    expect(last.y + last.height).toBeLessThanOrEqual(bounds.y + bounds.height + 1);
    await pane.evaluate(element => { element.scrollTop = 0; });
  }
});

test('single-container observability has a vertical synchronized timeline and stacked records', async ({ page }, testInfo) => {
  await page.route('**/containers/observability**', serveObservability);
  await page.goto('/containers/observability');
  const timeline = page.locator('[data-timeline]');
  const containers = page.getByRole('navigation', { name: 'Filtered containers' });
  await expect(containers.getByRole('link')).toHaveCount(4);
  await expect(containers.getByRole('link').first()).toHaveAttribute('aria-current', 'page');
  await expect(timeline).toHaveAttribute('data-container', 'a'.repeat(64));
  const unhealthySpan = page.locator('[data-timeline-span="unhealthy"]');
  const unavailableSpan = page.locator('[data-timeline-span="unavailable"]');
  await expect(unhealthySpan).toHaveAttribute('aria-label', /^Observed unhealthy · .+ – .+/);
  await expect(unavailableSpan).toHaveAttribute('aria-label', /^Observation unavailable · .+ – .+/);
  const spanLayers = await page.evaluate(() => [
    getComputedStyle(document.querySelector('[data-timeline-span="unhealthy"]')).zIndex,
    getComputedStyle(document.querySelector('[data-timeline-span="unavailable"]')).zIndex,
  ]);
  expect(Number(spanLayers[1])).toBeGreaterThan(Number(spanLayers[0]));
  for (const span of [unhealthySpan, unavailableSpan]) {
    const geometry = await span.evaluate(element => {
      const bounds = element.getBoundingClientRect();
      const track = element.parentElement.getBoundingClientRect();
      const cursor = element.closest('[data-timeline]').querySelector('[data-timeline-cursor]').getBoundingClientRect();
      const start = Number(element.dataset.spanStart);
      const height = Number(element.dataset.spanHeight);
      return {
        top: bounds.top, bottom: bounds.bottom,
        expectedTop: Math.max(track.top, cursor.top + (100 - start - height) / 100 * track.height),
        expectedBottom: Math.min(track.bottom, cursor.top + (100 - start) / 100 * track.height),
      };
    });
    expect(geometry.top).toBeCloseTo(geometry.expectedTop, 0);
    expect(geometry.bottom).toBeCloseTo(geometry.expectedBottom, 0);
  }
  await unavailableSpan.evaluate(element => {
    const replacement = element.cloneNode(true);
    replacement.removeAttribute('style');
    replacement.hidden = true;
    element.replaceWith(replacement);
    document.body.dispatchEvent(new CustomEvent('htmx:afterSwap', {
      detail: { elt: replacement.parentElement }, bubbles: true,
    }));
  });
  await expect(unavailableSpan).toBeVisible();
  if (testInfo.project.name === 'chromium') {
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: `test-results/observability-state-spans-${theme}.png` });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  }
  await expect(page.locator('.timeline-event').filter({ hasText: 'Observed healthy on reconnect' })).toBeVisible();
  const charts = page.locator('[data-chart]');
  await expect(charts).toHaveCount(3);
  const assertIsolation = async letter => {
    const data = await charts.evaluateAll(elements => elements.map(element => JSON.parse(element.dataset.chartSeries)));
    for (const [index, chart] of data.entries()) {
      if (index === 2) {
        expect(chart.series.map(series => series.label)).toEqual(['Receive', 'Transmit']);
      } else {
        expect(chart.series).toHaveLength(1);
        expect(chart.series[0].label).toBe(`Container ${letter.repeat(12)}`);
      }
    }
  };
  await assertIsolation('a');
  const filterPanel = page.getByRole('complementary', { name: 'Inventory filters' });
  const namePanel = page.getByRole('complementary', { name: 'Filtered containers' });
  await expect(filterPanel.getByLabel('Search')).toBeVisible();
  await expect(containers.getByRole('link', { name: 'api', exact: true })).toBeVisible();
  const slider = page.getByRole('slider', { name: 'Selected time in the last hour' });
  await expect(slider).toHaveAttribute('aria-orientation', 'vertical');
  const viewport = timeline.locator('[data-timeline-viewport]');
  const bounds = await viewport.boundingBox();
  expect(bounds.height).toBeGreaterThan(bounds.width * 2);
  const fixedCursor = await timeline.locator('[data-timeline-cursor]').boundingBox();
  if (testInfo.project.name === 'mobile-chromium') {
    await viewport.tap({ position: { x: 4, y: bounds.height / 2 } });
  } else {
    await viewport.click({ position: { x: 4, y: bounds.height / 2 } });
  }
  const fraction = (Number(await slider.inputValue()) - Number(await timeline.getAttribute('data-start'))) /
    (Number(await timeline.getAttribute('data-end')) - Number(await timeline.getAttribute('data-start')));
  expect(fraction).toBeGreaterThan(0.55);
  expect(fraction).toBeLessThan(0.7);
  const clock = timeline.locator('[data-timeline-output]');
  const rail = timeline.locator('.timeline-rail');
  const clockBounds = await clock.boundingBox();
  const railBounds = await rail.boundingBox();
  expect(Math.abs(clockBounds.y + clockBounds.height / 2 - railBounds.y -
    (fixedCursor.y - bounds.y))).toBeLessThan(2);
  await expect(clock).toHaveAttribute('title', await slider.getAttribute('aria-valuetext'));
  await expect(clock).toHaveText(/\d{2}:\d{2}:\d{2}/);
  const chartBounds = await charts.evaluateAll(elements => elements.map(element => {
    const bounds = element.getBoundingClientRect();
    return { x: bounds.x, y: bounds.y, bottom: bounds.bottom };
  }));
  for (let index = 1; index < chartBounds.length; index++) {
    expect(chartBounds[index].x).toBe(chartBounds[0].x);
    expect(chartBounds[index].y).toBeGreaterThan(chartBounds[index - 1].bottom);
  }
  const restart = page.locator('.timeline-event').filter({ hasText: 'Restarted' });
  if (testInfo.project.name === 'mobile-chromium') await restart.tap();
  else await restart.click();
  const selectedTime = await restart.getAttribute('data-timeline-select');
  await expect(timeline).toHaveAttribute('data-selected', selectedTime);
  for (const svg of await charts.locator('svg').all()) {
    await expect(svg).toHaveAttribute('aria-valuenow', selectedTime);
  }
  const marker = page.locator('[data-timeline-marker][data-kind="restart"]');
  const position = await marker.evaluate(element => ({ left: element.style.left, top: parseFloat(element.style.top) }));
  expect(position.left).toBe('');
  expect(position.top).toBeCloseTo(fixedCursor.y - bounds.y, 0);
  await slider.focus();
  await page.keyboard.press('Home');
  await expect(slider).toHaveValue(await timeline.getAttribute('data-start'));
  let selectedBounds = await clock.boundingBox();
  let axisBounds = await rail.boundingBox();
  expect(selectedBounds.y + selectedBounds.height).toBeLessThanOrEqual(axisBounds.y + axisBounds.height);
  await page.keyboard.press('ArrowUp');
  expect(Number(await slider.inputValue())).toBe(Number(await timeline.getAttribute('data-start')) + 1000);
  await timeline.getByRole('button', { name: 'Select end of displayed hour' }).click();
  await expect(slider).toHaveValue(await timeline.getAttribute('data-end'));
  await expect(timeline).toHaveAttribute('data-selected', await timeline.getAttribute('data-end'));
  for (const svg of await charts.locator('svg').all()) {
    await expect(svg).toHaveAttribute('aria-valuenow', await timeline.getAttribute('data-end'));
  }
  selectedBounds = await clock.boundingBox();
  axisBounds = await rail.boundingBox();
  expect(selectedBounds.y).toBeGreaterThanOrEqual(axisBounds.y);
  const logsLabel = page.locator('.observability-record-options').getByText('Container logs', { exact: true });
  if (testInfo.project.name === 'mobile-chromium') await logsLabel.tap();
  else await logsLabel.click();
  await expect(page.locator('.observability-logs')).toBeVisible();
  await expect(page.locator('.observability-logs')).toContainText('Container-log collection is Off');
  await expect(page.locator('.timeline-events')).toBeHidden();
  await containers.getByRole('link').nth(1).click();
  await expect(timeline).toHaveAttribute('data-container', 'b'.repeat(64));
  await assertIsolation('b');
  await expect(page.locator('.timeline-events')).toContainText('Out of memory');
  await expect(page.locator('.timeline-events')).not.toContainText('Restarted');
  await expect(page.getByRole('checkbox', { name: /Container/ })).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await filterPanel.getByLabel('Search').fill('database');
  await filterPanel.getByRole('button', { name: 'Apply filters' }).click();
  await expect(containers.getByRole('link')).toHaveCount(1);
  await expect(containers.getByRole('link', { name: 'database', exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(timeline).toHaveAttribute('data-container', 'b'.repeat(64));
  await expect(containers.getByRole('link')).toHaveAttribute('href', /q=database/);
  await filterPanel.getByLabel('Search').fill('missing');
  await filterPanel.getByRole('button', { name: 'Apply filters' }).click();
  await expect(containers.getByRole('link')).toHaveCount(0);
  await expect(page.locator('[data-inventory-status]')).toContainText('selected container is unavailable');
  await expect(page.locator('.observability-main')).toHaveAttribute('data-live-container', 'b'.repeat(64));
  await expect(page.locator('[data-live-status]')).toContainText('no other history was substituted');
  await expect(page.locator('[data-chart-series]')).toHaveCount(0);
  await page.goto('/containers/observability?container=' + 'b'.repeat(64));
  if (testInfo.project.name === 'chromium') {
    for (const theme of ['light', 'dark']) {
      await page.setViewportSize({ width: 2560, height: 1440 });
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: `test-results/observability-single-container-${theme}-2560x1440.png` });
      await page.setViewportSize({ width: 1256, height: 668 });
      await expect(charts.nth(2)).toBeInViewport();
      await expect(page.locator('.observability-records')).toBeInViewport();
      const firstEvent = page.locator('.timeline-event').first();
      await firstEvent.scrollIntoViewIfNeeded();
      await expect(firstEvent).toBeInViewport({ ratio: 0.75 });
      await page.locator('.timeline-event').nth(1).scrollIntoViewIfNeeded();
      await expect(page.locator('.timeline-event').nth(1)).toBeInViewport({ ratio: 0.75 });
      await page.locator('.console-main').evaluate(element => { element.scrollTop = 0; });
      const contrast = await clock.evaluate(element => {
        const luminance = color => {
          const channels = color.match(/\d+/g).slice(0, 3).map(value => {
            const channel = Number(value) / 255;
            return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
          });
          return channels[0] * 0.2126 + channels[1] * 0.7152 + channels[2] * 0.0722;
        };
        const style = getComputedStyle(element);
        const text = luminance(style.color);
        const background = luminance(style.backgroundColor);
        return (Math.max(text, background) + 0.05) / (Math.min(text, background) + 0.05);
      });
      expect(contrast).toBeGreaterThanOrEqual(4.5);
      await page.screenshot({ path: `test-results/observability-single-container-${theme}-reference.png` });
      await page.locator('.timeline-event').filter({ hasText: 'Out of memory' }).click();
      await page.screenshot({ path: `test-results/observability-selected-event-${theme}-reference.png` });
      await timeline.getByRole('button', { name: 'Select end of displayed hour' }).click();
    }
    for (const width of [1440, 1024, 901, 900, 620, 390]) {
      await page.setViewportSize({ width, height: 900 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      await expect(containers.getByRole('link').nth(1)).toBeVisible();
    }
    await page.setViewportSize({ width: 1440, height: 700 });
    const filterBounds = await filterPanel.boundingBox();
    const nameBounds = await namePanel.boundingBox();
    expect(nameBounds.x).toBeGreaterThanOrEqual(filterBounds.x + filterBounds.width);
    expect(nameBounds.width).toBeLessThan(filterBounds.width);
    expect((await viewport.boundingBox()).x).toBeGreaterThanOrEqual(nameBounds.x + nameBounds.width);
    const sidebarTop = await containers.evaluate(element => element.getBoundingClientRect().top);
    const railTop = await page.locator('.timeline-panel').evaluate(element => element.getBoundingClientRect().top);
    await page.locator('.console-main').evaluate(element => { element.scrollTop = 180; });
    expect(await containers.evaluate(element => element.getBoundingClientRect().top)).toBe(sidebarTop);
    expect(await page.locator('.timeline-panel').evaluate(element => element.getBoundingClientRect().top)).toBeLessThanOrEqual(railTop);
    await expect(viewport).toBeInViewport();
    await page.locator('.console-main').evaluate(element => { element.scrollTop = 0; });
    await page.setViewportSize({ width: 390, height: 844 });
    const contentBounds = await filterPanel.locator('.sidebar-content').boundingBox();
    expect(contentBounds.y + contentBounds.height).toBeLessThanOrEqual((await namePanel.boundingBox()).y);
    const networkSeries = charts.nth(2).locator('.chart-series-details');
    await networkSeries.locator('summary').click();
    await expect(networkSeries.getByRole('button', { name: 'Receive', exact: true })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await networkSeries.locator('summary').click();
    await charts.nth(2).locator('.chart-data-details summary').click();
    await expect(charts.nth(2).locator('.chart-table-scroll')).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await charts.nth(2).locator('.chart-data-details summary').click();
    await page.evaluate(() => window.scrollTo(0, 0));
    await page.screenshot({ path: 'test-results/observability-single-container-mobile.png', fullPage: true });
  }
});

test('project settings reuse category navigation across desktop and compact views', async ({ page }, testInfo) => {
  await page.route(/\/settings(?:\/projects)?(?:\?.*)?$/, route => route.fulfill({
    contentType: 'text/html', headers: { 'Content-Security-Policy': previewCSP },
    body: new URL(route.request().url()).pathname === '/settings/projects' ? projectSettingsFixture : settingsFixture,
  }));
  await page.goto('/settings/projects');
  const nav = page.getByRole('navigation', { name: 'Settings categories' });
  await expect(nav.getByRole('link', { name: 'Projects' })).toHaveAttribute('aria-current', 'page');
  await expect(page.getByLabel('Discovery root (application-visible path)')).toHaveValue('/projects');
  await expect(page.getByRole('button', { name: 'Scan for projects' })).toBeEnabled();
  for (const width of [1256, 390]) {
    await page.setViewportSize({ width, height: 900 });
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      if (testInfo.project.name === 'chromium') {
        await page.screenshot({ path: `test-results/project-settings-${theme}-${width}.png` });
      }
    }
  }
  await nav.getByRole('link', { name: 'Containers' }).focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { name: 'Observability settings' })).toBeVisible();
  await expect(nav.getByRole('link', { name: 'Containers' })).toHaveAttribute('aria-current', 'page');
});

test('collection errors retain complete Docker identities without overflowing narrow settings', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route('**/settings', route => route.fulfill({
    status: 200, contentType: 'text/html',
    headers: {
      'Content-Security-Policy': "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'",
    },
    body: settingsFixture,
  }));
  await page.goto('/settings');
  const status = page.locator('.metrics-settings [role="status"]').filter({ hasText: 'Collection status:' });
  const problem = `inspect container ${'a'.repeat(64)}: Get "http://docker/v1.40/containers/${'a'.repeat(64)}/json": context deadline exceeded`;
  await status.evaluate((element, text) => { element.append(` ${text}`); }, problem);
  for (const theme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: theme });
    await expect(status).toContainText(problem);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    expect(await status.evaluate(element => {
      const bounds = element.getBoundingClientRect();
      const range = document.createRange();
      range.selectNodeContents(element);
      return [...range.getClientRects()].every(rect => rect.left >= bounds.left - 1 && rect.right <= bounds.right + 1);
    })).toBe(true);
    if (testInfo.project.name === 'chromium') {
      await page.screenshot({ path: `test-results/settings-collection-error-390-${theme}.png` });
    }
  }
});

test('stats settings show preset values and unlock only the current values under Custom', async ({ page, browser, baseURL }, testInfo) => {
  const serveSettings = route => route.fulfill({ status: 200, contentType: 'text/html', body: settingsFixture });
  await page.route('**/settings', serveSettings);
  await page.goto('/settings');
  const statsSettings = page.getByRole('group', { name: 'Container stats' });
  const scope = page.locator('#metrics-scope');
  const interval = page.getByLabel('Sampling interval');
  await expect(page.getByRole('navigation', { name: 'Settings categories' })
    .getByRole('link', { name: 'Containers' })).toHaveAttribute('aria-current', 'page');
  await expect(interval).toHaveValue('1s');
  await expect(interval).toHaveAttribute('readonly', '');
  await expect(scope).toBeHidden();
  await statsSettings.getByRole('radio', { name: 'Low', exact: true }).press('Space');
  await expect(interval).toHaveValue('15s');
  await statsSettings.getByRole('radio', { name: 'Custom', exact: true }).press('Space');
  await expect(scope).toBeVisible();
  await expect(interval).toBeEditable();
  await expect(scope).toHaveValue('activated');
  await expect(page.getByLabel('Sampling interval')).toHaveValue('15s');
  await expect(page.locator('[data-metrics-preset]:visible')).toHaveCount(0);
  await scope.selectOption('all');
  await page.getByLabel('Sampling interval').fill('3s');
  await statsSettings.getByRole('radio', { name: 'Medium', exact: true }).press('Space');
  await expect(interval).toHaveValue('5s');
  await statsSettings.getByRole('radio', { name: 'Custom', exact: true }).press('Space');
  await expect(scope).toHaveValue('activated');
  await expect(page.getByLabel('Sampling interval')).toHaveValue('5s');
  await expect(page.locator('#metrics-limit')).toHaveValue('10.48576');
  await statsSettings.getByRole('radio', { name: 'High', exact: true }).press('Space');
  await page.locator('#metrics-limit').fill('20');
  await expect(statsSettings.getByRole('radio', { name: 'Custom', exact: true })).toBeChecked();
  await expect(scope).toHaveValue('all');
  await expect(page.getByLabel('Sampling interval')).toHaveValue('1s');
  const overall = page.getByRole('group', { name: 'Overall collection profile' });
  const logsSettings = page.getByRole('group', { name: 'Container logs' });
  await expect(statsSettings.getByRole('radio')).toHaveCount(5);
  await page.locator('#state-scope').selectOption('all');
  await logsSettings.getByRole('radio', { name: 'Low', exact: true }).press('Space');
  await overall.getByRole('radio', { name: 'Off', exact: true }).press('Space');
  await expect(statsSettings.getByRole('radio', { name: 'Off', exact: true })).toBeChecked();
  await expect(logsSettings.getByRole('radio', { name: 'Off', exact: true })).toBeChecked();
  await expect(page.locator('#state-scope')).toHaveValue('off');
  await expect(interval).toBeHidden();
  await overall.getByRole('radio', { name: 'Custom', exact: true }).press('Space');
  await expect(statsSettings.getByRole('radio', { name: 'Custom', exact: true })).toBeChecked();
  await expect(interval).toHaveValue('1s');
  await expect(scope).toHaveValue('all');
  await expect(page.locator('#state-scope')).toHaveValue('all');
  await expect(logsSettings.getByRole('radio', { name: 'Low', exact: true })).toBeChecked();
  await statsSettings.getByRole('radio', { name: 'Off', exact: true }).press('Space');
  await expect(page.locator('#state-scope')).toHaveValue('all');
  await expect(logsSettings.getByRole('radio', { name: 'Low', exact: true })).toBeChecked();
  await statsSettings.getByRole('radio', { name: 'Custom', exact: true }).press('Space');
  await expect(interval).toHaveValue('1s');
  await overall.getByRole('radio', { name: 'High', exact: true }).press('Space');
  await page.locator('#logs-limit').fill('40');
  await expect(logsSettings.getByRole('radio', { name: 'Custom', exact: true })).toBeChecked();
  await expect(statsSettings.getByRole('radio', { name: 'High', exact: true })).toBeChecked();
  await expect(page.locator('#state-scope')).toHaveValue('all');
  await expect(overall.getByRole('radio', { name: 'Custom', exact: true })).toBeChecked();
  if (testInfo.project.name === 'chromium') {
    for (const theme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: theme });
      for (const width of [1256, 390]) {
        await page.setViewportSize({ width, height: 900 });
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
        await page.screenshot({ path: `test-results/settings-observability-${theme}-${width}.png`, fullPage: true });
      }
    }
  }
  const context = await browser.newContext({ baseURL, javaScriptEnabled: false });
  try {
    const fallback = await context.newPage();
    await fallback.route('**/settings', serveSettings);
    await fallback.goto('/settings');
    await fallback.getByRole('group', { name: 'Container stats' }).getByRole('radio', { name: 'Medium', exact: true }).press('Space');
    await expect(fallback.getByRole('textbox', { name: 'Sampling interval', exact: true })).toHaveValue('5s');
    await fallback.getByRole('group', { name: 'Container stats' }).getByRole('radio', { name: 'Custom', exact: true }).press('Space');
    await expect(fallback.locator('#metrics-scope')).toBeVisible();
    await expect(fallback.locator('noscript .metrics-help')).toBeVisible();
    await expect(fallback.locator('noscript .metrics-help')).toContainText('restore sources after overall Off');
  } finally {
    await context.close();
  }
});

test('single-container navigation and record selectors work without JavaScript', async ({ browser, baseURL }) => {
  const context = await browser.newContext({ baseURL, javaScriptEnabled: false });
  try {
    await context.route('**/containers/observability**', serveObservability);
    const page = await context.newPage();
    await page.goto('/containers/observability');
    await expect(page.locator('[data-timeline-latest]')).toBeHidden();
    await page.getByRole('navigation', { name: 'Filtered containers' }).getByRole('link', { name: 'database', exact: true }).click();
    await expect(page.locator('[data-timeline]')).toHaveAttribute('data-container', 'b'.repeat(64));
    await expect(page.locator('.timeline-event').filter({ hasText: 'Out of memory' })).toBeVisible();
    await page.locator('.observability-record-options').getByText('Container logs', { exact: true }).click();
    await expect(page.locator('.observability-logs')).toBeVisible();
    await expect(page.locator('.timeline-events')).toBeHidden();
    await page.getByLabel('Search', { exact: true }).fill('database');
    await page.getByRole('button', { name: 'Apply filters' }).click();
    await expect(page.getByRole('navigation', { name: 'Filtered containers' }).getByRole('link')).toHaveCount(1);
  } finally {
    await context.close();
  }
});

test('container selection loads only history, preserves chrome, and retries locally', async ({ page }, testInfo) => {
  let inventoryRequests = 0;
  let failNextB = true;
  let holdNextB = false;
  let releaseStale;
  let staleFinished;
  const staleGate = new Promise(resolve => { releaseStale = resolve; });
  const staleDone = new Promise(resolve => { staleFinished = resolve; });
  let releaseHistory;
  const pendingHistory = new Promise(resolve => { releaseHistory = resolve; });
  await page.route('**/containers/observability**', async route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith('/inventory')) inventoryRequests++;
    if (url.pathname.endsWith('/history') && url.searchParams.get('container') === 'b'.repeat(64) && holdNextB) {
      holdNextB = false;
      await staleGate;
      await serveObservability(route);
      staleFinished();
      return;
    }
    if (url.pathname.endsWith('/history') && url.searchParams.get('container') === 'b'.repeat(64) && failNextB) {
      failNextB = false;
      await pendingHistory;
      return route.fulfill({ status: 503, body: 'History temporarily unavailable' });
    }
    return serveObservability(route);
  });
  await page.goto('/containers/observability');
  await expect(page.locator('[data-live-status]')).toContainText('Following · updated');
  const filters = page.locator('#inventory-filters');
  await filters.evaluate(element => { element.dataset.loadingProbe = 'preserved'; });
  const axes = await page.locator('.chart-axis').allTextContents();
  const containers = page.getByRole('navigation', { name: 'Filtered containers' });
  const second = containers.getByRole('link').nth(1);
  if (testInfo.project.name === 'mobile-chromium') await second.tap();
  else {
    await second.focus();
    await page.keyboard.press('Enter');
  }
  try {
    await expect(page).toHaveURL(new RegExp(`container=${'b'.repeat(64)}`));
    await expect(page.locator('.observability-main')).toHaveAttribute('data-history-state', 'loading');
    const loadingMessage = page.locator('.chart .history-panel-message').first();
    await expect(loadingMessage).toHaveText('Loading history...');
    expect(await loadingMessage.evaluate(element => getComputedStyle(element, '::before').animationName)).toBe('skeleton-shimmer');
    await page.emulateMedia({ reducedMotion: 'reduce' });
    expect(await loadingMessage.evaluate(element => getComputedStyle(element, '::before').animationName)).toBe('none');
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    await expect(filters).toHaveAttribute('data-loading-probe', 'preserved');
    await expect(page.getByRole('heading', { name: 'CPU usage', exact: true })).toBeVisible();
    expect(await page.locator('.chart-axis').allTextContents()).toEqual(axes);
    await expect(containers.getByRole('link')).toHaveCount(4);
    expect(inventoryRequests).toBe(0);
    if (testInfo.project.name === 'chromium') {
      for (const theme of ['light', 'dark']) {
        await page.emulateMedia({ colorScheme: theme });
        for (const [label, width, height] of [['desktop', 1440, 900], ['compact', 390, 844]]) {
          await page.setViewportSize({ width, height });
          expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
          await page.screenshot({ path: `test-results/granular-history-${label}-${theme}.png`, fullPage: true });
        }
      }
      await page.setViewportSize({ width: 1440, height: 900 });
    }
  } finally {
    releaseHistory();
  }
  await expect(page.getByRole('button', { name: 'Retry history', exact: true })).toBeVisible();
  expect(await page.locator('.chart .history-panel-message').first().evaluate(element => getComputedStyle(element, '::before').display)).toBe('none');
  await expect(page.locator('[data-live-status]')).toHaveAttribute('data-live-state', 'stale');
  await expect(page.getByRole('heading', { name: 'CPU usage', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Retry history', exact: true }).click();
  await expect(page.locator('[data-timeline]')).toHaveAttribute('data-container', 'b'.repeat(64));
  await expect(page.locator('.observability-main')).not.toHaveAttribute('data-history-state');
  await expect(filters).toHaveAttribute('data-loading-probe', 'preserved');
  expect(inventoryRequests).toBe(0);
  await page.getByRole('link', { name: 'Refresh Docker names & filters', exact: true }).click();
  await expect(page.locator('.observability-main')).not.toHaveAttribute('data-history-state');
  await expect(page.locator('[data-timeline]')).toHaveAttribute('data-container', 'b'.repeat(64));
  expect(inventoryRequests).toBe(1);
  await page.goBack();
  await expect(page.locator('[data-timeline]')).toHaveAttribute('data-container', 'a'.repeat(64));
  expect(inventoryRequests).toBe(1);
  holdNextB = true;
  await containers.getByRole('link').nth(1).click();
  await expect.poll(() => holdNextB).toBe(false);
  try {
    await containers.getByRole('link').nth(2).click();
    await expect(page.locator('[data-timeline]')).toHaveAttribute('data-container', 'c'.repeat(64));
  } finally {
    releaseStale();
  }
  await staleDone;
  await expect(page.locator('[data-timeline]')).toHaveAttribute('data-container', 'c'.repeat(64));
  expect(inventoryRequests).toBe(1);
});

test('replacement legend labels preserve hidden metric series', async ({ page }) => {
  let replacement = false;
  await page.route('**/containers/observability**', route => {
    if (new URL(route.request().url()).pathname.endsWith('/history') && replacement) {
      const body = observabilityHistoryFixtures[0].replaceAll(
        '&#34;Receive&#34;', '&#34;Container replacement · Receive&#34;');
      expect(body).not.toBe(observabilityHistoryFixtures[0]);
      return route.fulfill({ status: 200, contentType: 'text/html', body });
    }
    return serveObservability(route);
  });
  await page.goto('/containers/observability');
  await expect(page.locator('[data-live-status]')).toContainText('Following · updated');
  const series = page.locator('.observability-charts .chart-series-details').nth(2);
  await series.locator('summary').click();
  await series.getByRole('button', { name: 'Receive', exact: true }).click();
  replacement = true;
  await page.getByRole('button', { name: 'Pause following latest history' }).click();
  await page.getByRole('button', { name: 'Resume following latest history' }).click();
  await expect(series.getByRole('button', { name: 'Container replacement · Receive', exact: true }))
    .toHaveAttribute('aria-pressed', 'false');
});

test('container-list transport failures keep panel frames and expose a local retry', async ({ page }) => {
  let inventoryRequests = 0;
  await page.route('**/containers/observability**', async route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith('/inventory')) {
      inventoryRequests++;
      return route.fulfill({ status: 503, contentType: 'text/plain', body: 'Fresh metadata unavailable' });
    }
    if (url.pathname.endsWith('/history')) return serveObservability(route);
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: observabilityPendingFixture,
    });
  });
  await page.goto('/containers/observability');
  await expect.poll(() => inventoryRequests).toBe(1);
  const timeline = page.locator('[data-timeline]');
  await expect(timeline).toHaveAttribute('data-container', 'a'.repeat(64));
  await expect(page.locator('.inventory-filter-controls')).toHaveAttribute('disabled', '');
  await expect(page.locator('[data-inventory-status]')).toContainText('Fresh Docker metadata is unavailable');
  await expect(page.getByRole('navigation', { name: 'Filtered containers' }).getByRole('link')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Retry container list' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'CPU usage', exact: true })).toBeVisible();
  await expect(page.locator('.observability-main')).toHaveAttribute('data-history-state', 'error');
});

test('fresh filters mark an excluded explicit identity unavailable without substituting history', async ({ page }) => {
  await page.route('**/containers/observability**', serveObservability);
  const identity = 'b'.repeat(64);
  await page.goto(`/containers/observability?container=${identity}&q=missing`);
  await expect(page.locator('[data-inventory-status]')).toContainText('selected container is unavailable');
  await expect(page.locator('.observability-main')).toHaveAttribute('data-live-container', identity);
  await expect(page.getByRole('navigation', { name: 'Filtered containers' }).getByRole('link')).toHaveCount(0);
  await expect(page.locator('[data-live-status]')).toContainText('no other history was substituted');
  await expect(page.locator('[data-chart-series]')).toHaveCount(0);
  await expect(page.locator('[data-live-toggle]')).toBeDisabled();
});

test('fresh metadata loading resolves filters without changing the displayed identity', async ({ page }) => {
  let inventoryRequests = 0;
  let releaseInventory;
  const pendingInventory = new Promise(resolve => { releaseInventory = resolve; });
  await page.route('**/containers/observability**', async route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith('/inventory')) {
      inventoryRequests++;
      await pendingInventory;
      return route.fulfill({
        status: 200, contentType: 'text/html',
        headers: { 'Content-Security-Policy': previewCSP },
        body: observabilityInventoryFixtures[0],
      });
    }
    if (url.pathname.endsWith('/history')) return serveObservability(route);
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: observabilityPendingFixture,
    });
  });
  await page.goto('/containers/observability');
  await expect.poll(() => inventoryRequests).toBe(1);
  const filters = page.locator('.inventory-filter-controls');
  await expect(filters).toHaveAttribute('disabled', '');
  const inventoryLoading = page.locator('[data-inventory-loading]');
  await expect(inventoryLoading).toBeVisible();
  await expect(inventoryLoading).toContainText('Loading containers...');
  await expect(inventoryLoading.locator('.panel-skeleton')).toBeVisible();
  await page.emulateMedia({ reducedMotion: 'reduce' });
  expect(await inventoryLoading.locator('.panel-skeleton').evaluate(element => getComputedStyle(element).animationName)).toBe('none');
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  const timeline = page.locator('[data-timeline]');
  await expect(timeline).toHaveAttribute('data-container', 'a'.repeat(64));
  await expect(page.getByRole('heading', { name: 'CPU usage', exact: true })).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Filtered containers' }).getByRole('link')).toHaveCount(0);
  releaseInventory();
  await expect(inventoryLoading).toBeHidden();
  await expect(filters).not.toHaveAttribute('disabled', '');
  await expect(page.locator('[data-inventory-status]')).toContainText('Synthetic read-only snapshot');
  await expect(timeline).toHaveAttribute('data-container', 'a'.repeat(64));
  await expect(page.getByRole('navigation', { name: 'Filtered containers' }).getByRole('link')).toHaveCount(4);
  await expect(page.getByRole('navigation', { name: 'Filtered containers' }).getByRole('link').first())
    .toHaveAttribute('aria-current', 'page');
  await expect(page.getByLabel('Search', { exact: true })).toBeEnabled();
});

test('stored chart history remains stable across a 15-second refresh', async ({ page }, testInfo) => {
  let requests = 0;
  await page.route('**/containers/observability**', async route => {
    if (new URL(route.request().url()).pathname.endsWith('/history')) {
      const body = observabilityStableHistoryFixtures[Math.min(requests++, 1)];
      return route.fulfill({ status: 200, contentType: 'text/html',
        headers: { 'Content-Security-Policy': previewCSP }, body });
    }
    return serveObservability(route);
  });
  await page.goto('/containers/observability');
  await expect(page.getByText('Synthetic preview data only. No Docker connection or production data.')).toBeVisible();
  await expect(page.locator('[data-live-status]')).toContainText('Following · updated');
  await page.locator('[data-live-toggle]').click();
  const charts = page.locator('[data-chart]');
  const readCharts = () => charts.evaluateAll(elements =>
    elements.map(element => JSON.parse(element.dataset.chartSeries)));
  const before = await readCharts();
  const network = charts.nth(2);
  await network.locator('.chart-series-details summary').click();
  await network.getByRole('button', { name: 'Transmit', exact: true }).click();
  await page.screenshot({ path: testInfo.outputPath('stored-history-before.png') });
  await page.locator('[data-live-toggle]').click();
  await expect.poll(() => requests).toBe(2);
  await expect.poll(async () => (await readCharts())[0].xMax).toBe(before[0].xMax + 15000);
  await page.locator('[data-live-toggle]').click();
  const after = await readCharts();
  for (let chart = 0; chart < before.length; chart++) {
    for (let series = 0; series < before[chart].series.length; series++) {
      const interior = points => points.filter(point =>
        point.x > before[chart].xMin + 30000 && point.x < before[chart].xMax - 30000);
      const previous = interior(before[chart].series[series].points);
      expect(previous.length).toBeGreaterThan(100);
      expect(interior(after[chart].series[series].points)).toEqual(previous);
    }
  }
  expect(after[0].series[0].points.at(-1).y).not.toBeNull();
  await expect(network.getByRole('button', { name: 'Transmit', exact: true })).toHaveAttribute('aria-pressed', 'false');
  await expect(page.locator('[data-chart-error]:visible')).toHaveCount(0);
  await page.screenshot({ path: testInfo.outputPath('stored-history-after.png') });
});

test('following history refreshes in place, pauses stale work and restores controls', async ({ page }) => {
  let historyRequests = 0;
  await page.route('**/containers/observability**', async route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith('/history')) {
      historyRequests++;
      const requestNumber = historyRequests;
      if (requestNumber === 1) await page.waitForTimeout(350);
      if (requestNumber === 3) await page.waitForTimeout(200);
      const body = requestNumber >= 3 ? observabilityAdvancedHistoryFixture : observabilityHistoryFixtures[0];
      try {
        await route.fulfill({
          status: 200, contentType: 'text/html',
          headers: { 'Content-Security-Policy': previewCSP },
          body: body.replaceAll('data-refresh-interval="15000"', 'data-refresh-interval="500"'),
        });
      } catch {
        // Pausing aborts the first request before its delayed fixture is ready.
      }
      return;
    }
    if (url.pathname.endsWith('/inventory')) {
      return route.fulfill({
        status: 200, contentType: 'text/html',
        headers: { 'Content-Security-Policy': previewCSP },
        body: observabilityInventoryFixtures[0],
      });
    }
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: observabilityFixtures[0].replace('data-live-interval="15000"', 'data-live-interval="500"'),
    });
  });
  await page.goto('/containers/observability');
  await expect.poll(() => historyRequests).toBe(1);
  const timeline = page.locator('[data-timeline]');
  const title = timeline.locator('#observability-timeline-title');
  const originalCount = Number((await title.innerText()).match(/\((\d+) records\)/)[1]);
  const status = page.locator('[data-live-status]');
  const toggle = page.locator('[data-live-toggle]');
  await toggle.click();
  await expect(status).toContainText('Paused');
  await page.waitForTimeout(400);
  await expect(title).toContainText(`(${originalCount} records)`);
  expect(historyRequests).toBe(1);
  await page.waitForTimeout(100);
  expect(historyRequests).toBe(1);

  await toggle.click();
  await expect.poll(() => historyRequests).toBe(2);
  await expect(status).toContainText('Following · updated');
  await toggle.click();
  await expect(status).toContainText('Paused');

  const logsLabel = page.locator('.observability-record-options').getByText('Container logs', { exact: true });
  await logsLabel.click();
  await expect(page.locator('.observability-logs')).toBeVisible();
  const network = page.locator('[data-chart]').nth(2);
  const seriesMenu = network.locator('.chart-series-details');
  await seriesMenu.locator('summary').click();
  await seriesMenu.getByRole('button', { name: 'Transmit', exact: true }).click();
  await expect(seriesMenu.getByRole('button', { name: 'Transmit', exact: true })).toHaveAttribute('aria-pressed', 'false');
  const chartData = network.locator('.chart-data-details');
  await chartData.locator('summary').click();
  const zoom = page.getByRole('slider', { name: 'Timeline zoom' });
  await zoom.evaluate(element => {
    element.value = '3';
    element.dispatchEvent(new Event('input', { bubbles: true }));
  });
  const filterDisclosure = page.locator('.inventory-filter-disclosure');
  await filterDisclosure.evaluate(element => { element.open = false; });
  const scrollBefore = await page.locator('.console-main').evaluate(element => {
    element.scrollTop = element.scrollHeight;
    return element.scrollTop;
  });

  await toggle.click();
  await expect.poll(() => historyRequests).toBe(3);
  await zoom.focus();
  const main = page.locator('.console-main');
  const scrollAtSwap = await main.evaluate((element, top) => {
    element.scrollTop = top;
    return element.scrollTop;
  }, scrollBefore);
  await expect(title).toContainText(`(${originalCount + 1} records)`);
  await expect(timeline).toHaveAttribute('data-container', 'a'.repeat(64));
  await expect(page.locator('.observability-logs')).toBeVisible();
  await expect(page.locator('.timeline-events')).toBeHidden();
  await expect(network.locator('.chart-series-details')).toHaveAttribute('open', '');
  await expect(network.getByRole('button', { name: 'Transmit', exact: true })).toHaveAttribute('aria-pressed', 'false');
  await expect(network.locator('.chart-data-details')).toHaveAttribute('open', '');
  await expect(zoom).toHaveValue('3');
  await expect(filterDisclosure).not.toHaveAttribute('open', '');
  await expect(zoom).toBeFocused();
  if (scrollAtSwap > 0) {
    await expect.poll(async () => main.evaluate(element => element.scrollTop)).toBe(scrollAtSwap);
  }
  await expect(status).toContainText('Following · updated');
  await toggle.click();
  await page.evaluate(() => {
    document.querySelector('[data-live-toggle]').click();
    document.querySelector('input[name="container-records"][value="logs"]').focus();
  });
  await expect.poll(() => historyRequests).toBe(4);
  await expect(page.getByRole('radio', { name: 'Container logs', exact: true })).toBeFocused();
});

test('history read errors keep the last rendered charts stale until recovery', async ({ page }) => {
  let historyRequests = 0;
  let releaseRecovery;
  const recoveryGate = new Promise(resolve => { releaseRecovery = resolve; });
  await page.route('**/containers/observability**', async route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith('/history')) {
      historyRequests++;
      if (historyRequests === 2) {
        await page.waitForTimeout(100);
        return route.fulfill({ status: 503, contentType: 'text/plain', body: 'History unavailable' });
      }
      if (historyRequests === 3) await recoveryGate;
      const body = historyRequests >= 3 ? observabilityAdvancedHistoryFixture : observabilityHistoryFixtures[0];
      return route.fulfill({
        status: 200, contentType: 'text/html',
        headers: { 'Content-Security-Policy': previewCSP },
        body: body.replaceAll('data-refresh-interval="15000"', 'data-refresh-interval="500"'),
      });
    }
    if (url.pathname.endsWith('/inventory')) return serveObservability(route);
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: observabilityFixtures[0]
        .replace('data-live-interval="15000"', 'data-live-interval="500"')
        .replace('data-refresh-interval="15000"', 'data-refresh-interval="500"'),
    });
  });
  await page.goto('/containers/observability');
  await expect.poll(() => historyRequests).toBe(1);
  await expect(page.locator('[data-live-status]')).toContainText('Following · updated');
  const title = page.locator('#observability-timeline-title');
  const originalTitle = await title.innerText();
  await expect.poll(() => historyRequests).toBe(2);
  await page.waitForTimeout(300);
  await expect(page.locator('[data-live-status]')).toContainText('Reconnecting · history is stale');
  await expect.poll(() => historyRequests).toBe(3);
  await expect(page.locator('[data-live-status]')).toContainText('Reconnecting · history is stale');
  await expect(title).toHaveText(originalTitle);
  await expect(page.locator('[data-chart]')).toHaveCount(3);
  releaseRecovery();
  await expect(title).not.toHaveText(originalTitle);
  await expect(page.locator('[data-live-status]')).toContainText('Following · updated');
});

test('hidden following stops refreshes and catches up without resuming historical exploration', async ({ page }) => {
  let requests = 0;
  await page.route('**/containers/observability**', async route => {
    if (new URL(route.request().url()).pathname.endsWith('/history')) {
      requests++;
      return route.fulfill({
        status: 200, contentType: 'text/html',
        body: observabilityHistoryFixtures[0].replaceAll('data-refresh-interval="15000"', 'data-refresh-interval="500"'),
      });
    }
    if (new URL(route.request().url()).pathname.endsWith('/inventory')) return serveObservability(route);
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: observabilityFixtures[0]
        .replace('data-live-interval="15000"', 'data-live-interval="500"')
        .replace('data-refresh-interval="15000"', 'data-refresh-interval="500"'),
    });
  });
  await page.goto('/containers/observability');
  const status = page.locator('[data-live-status]');
  await expect(status).toContainText('Following · updated');
  const setVisibility = state => page.evaluate(value => {
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => value });
    document.dispatchEvent(new Event('visibilitychange'));
  }, state);
  await setVisibility('hidden');
  await expect(status).toContainText('tab is hidden');
  const hiddenRequests = requests;
  await page.waitForTimeout(650);
  expect(requests).toBe(hiddenRequests);
  await setVisibility('visible');
  await expect.poll(() => requests).toBe(hiddenRequests + 1);
  await expect(status).toContainText('Following · updated');
  await page.locator('[data-timeline-slider]').focus();
  await page.keyboard.press('ArrowDown');
  await expect(status).toContainText('Paused');
  const historicalTime = await page.locator('[data-timeline]').getAttribute('data-selected');
  const pausedRequests = requests;
  await setVisibility('hidden');
  await setVisibility('visible');
  await page.waitForTimeout(650);
  expect(requests).toBe(pausedRequests);
  await expect(page.locator('[data-timeline]')).toHaveAttribute('data-selected', historicalTime);
  await page.getByRole('button', { name: 'Resume following latest history' }).click();
  await expect.poll(() => requests).toBe(pausedRequests + 1);
});

test('overview history swaps charts without resetting the chosen metric or hidden series', async ({ page }) => {
  let historyRequests = 0;
  await page.route('**/synthetic-dashboard-preview', route => route.fulfill({
    status: 200, contentType: 'text/html',
    headers: { 'Content-Security-Policy': previewCSP },
    body: fixture.replace('data-live-interval="15000"', 'data-live-interval="500"'),
  }));
  await page.route('**/dashboard/history', route => {
    historyRequests++;
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: dashboardHistoryFixture.replaceAll('data-refresh-interval="15000"', 'data-refresh-interval="500"'),
    });
  });
  await page.goto('/synthetic-dashboard-preview');
  await expect.poll(() => historyRequests).toBe(1);
  const status = page.locator('[data-live-status]');
  const toggle = page.locator('[data-live-toggle]');
  await expect(status).toContainText('Following · updated');
  await toggle.click();
  await expect(status).toContainText('Paused');
  await page.getByText('Network', { exact: true }).click();
  const network = page.locator('[data-chart]').nth(2);
  const seriesMenu = network.locator('.chart-series-details');
  await seriesMenu.locator('summary').click();
  await seriesMenu.getByRole('button', { name: 'Transmit', exact: true }).click();
  await toggle.click();
  await expect.poll(() => historyRequests).toBe(2);
  await expect(page.getByRole('radio', { name: 'Network', exact: true })).toBeChecked();
  await expect(page.locator('.dashboard-chart-view:visible')).toHaveCount(1);
  await expect(page.locator('[data-chart]').nth(2).getByRole('button', { name: 'Transmit', exact: true }))
    .toHaveAttribute('aria-pressed', 'false');
  await expect(status).toContainText('Following · updated');
});

test('no-JavaScript observability explains that application scripts are required', async ({ browser, baseURL }) => {
  const context = await browser.newContext({ baseURL, javaScriptEnabled: false });
  let contentRequests = 0;
  try {
    await context.route('**/containers/observability**', async route => {
      const url = new URL(route.request().url());
      if (url.pathname.endsWith('/inventory') || url.pathname.endsWith('/history')) contentRequests++;
      return route.fulfill({
        status: 200, contentType: 'text/html',
        headers: { 'Content-Security-Policy': previewCSP },
        body: observabilityPendingFixture,
      });
    });
    const page = await context.newPage();
    await page.goto('/containers/observability');
    await expect(page.getByText('JavaScript and application scripts are required to load container lists and history. Enable them and reload.')).toBeVisible();
    await expect(page.locator('[data-live-toggle]')).toBeHidden();
    await expect(page.getByLabel('Search', { exact: true })).toBeDisabled();
    await expect(page.getByRole('navigation', { name: 'Filtered containers' }).getByRole('link')).toHaveCount(0);
    expect(contentRequests).toBe(0);
  } finally {
    await context.close();
  }
});

test('captures synthetic before/after following screens at desktop and compact sizes in both themes', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'chromium', 'Capture the reference browser once.');
  const output = join(process.cwd(), 'test-results', 'live-following');
  mkdirSync(output, { recursive: true });

  let releaseDashboard;
  const dashboardGate = new Promise(resolve => { releaseDashboard = resolve; });
  let dashboardRequests = 0;
  await page.route('**/synthetic-dashboard-preview', route => route.fulfill({
    status: 200, contentType: 'text/html',
    headers: { 'Content-Security-Policy': previewCSP },
    body: fixture,
  }));
  await page.route('**/dashboard/history', async route => {
    dashboardRequests++;
    await dashboardGate;
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: dashboardHistoryFixture,
    });
  });
  await page.goto('/synthetic-dashboard-preview');
  await expect.poll(() => dashboardRequests).toBe(1);
  for (const theme of ['light', 'dark']) {
    for (const [label, width, height] of [['desktop', 1366, 900], ['compact', 390, 844]]) {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme: theme });
      await page.waitForTimeout(100);
      await page.screenshot({ path: join(output, `overview-before-${label}-${theme}.png`), fullPage: true });
    }
  }
  releaseDashboard();
  await expect(page.locator('[data-live-status]')).toContainText('Following · updated');
  for (const theme of ['light', 'dark']) {
    for (const [label, width, height] of [['desktop', 1366, 900], ['compact', 390, 844]]) {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme: theme });
      await page.waitForTimeout(100);
      await page.screenshot({ path: join(output, `overview-after-${label}-${theme}.png`), fullPage: true });
    }
  }

  let releaseObservability;
  const observabilityGate = new Promise(resolve => { releaseObservability = resolve; });
  let observabilityRequests = 0;
  await page.route('**/containers/observability**', async route => {
    const url = new URL(route.request().url());
    if (url.pathname.endsWith('/history')) {
      observabilityRequests++;
      await observabilityGate;
      return route.fulfill({
        status: 200, contentType: 'text/html',
        headers: { 'Content-Security-Policy': previewCSP },
        body: observabilityHistoryFixtures[0],
      });
    }
    if (url.pathname.endsWith('/inventory')) {
      return route.fulfill({
        status: 200, contentType: 'text/html',
        headers: { 'Content-Security-Policy': previewCSP },
        body: observabilityInventoryFixtures[0],
      });
    }
    return route.fulfill({
      status: 200, contentType: 'text/html',
      headers: { 'Content-Security-Policy': previewCSP },
      body: observabilityFixtures[0],
    });
  });
  await page.goto('/containers/observability');
  await expect.poll(() => observabilityRequests).toBe(1);
  const chartsBottom = await page.locator('.observability-charts').evaluate(element => element.getBoundingClientRect().bottom);
  const recordsTop = await page.locator('.observability-record-options').evaluate(element => element.getBoundingClientRect().top);
  expect(recordsTop).toBeGreaterThanOrEqual(chartsBottom);
  await expect(page.locator('.console-main > .dashboard-footer')).toHaveCount(1);
  for (const theme of ['light', 'dark']) {
    for (const [label, width, height] of [['desktop', 1366, 900], ['compact', 390, 844]]) {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme: theme });
      await page.waitForTimeout(100);
      await page.screenshot({ path: join(output, `observability-before-${label}-${theme}.png`), fullPage: true });
    }
  }
  releaseObservability();
  await expect(page.locator('[data-live-status]')).toContainText('Following · updated');
  for (const theme of ['light', 'dark']) {
    for (const [label, width, height] of [['desktop', 1366, 900], ['compact', 390, 844]]) {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme: theme });
      await page.waitForTimeout(100);
      await page.screenshot({ path: join(output, `observability-after-${label}-${theme}.png`), fullPage: true });
    }
  }
});

test('synthetic dashboard renders current metrics and interactive aggregates', async ({ page }, testInfo) => {
  await page.route('**/synthetic-dashboard-preview', route => route.fulfill({
    status: 200, contentType: 'text/html',
    headers: { 'Content-Security-Policy': previewCSP },
    body: fixture,
  }));
  await page.route('**/dashboard/history', route => route.fulfill({
    status: 200, contentType: 'text/html',
    headers: { 'Content-Security-Policy': previewCSP },
    body: dashboardHistoryFixture,
  }));
  await page.goto('/synthetic-dashboard-preview');
  await expect(page.getByText('Synthetic preview data only.', { exact: false })).toBeVisible();
  const charts = page.locator('[data-chart]');
  await expect(charts).toHaveCount(3);
  const cpu = charts.nth(0);
  const data = await cpu.evaluate(element => JSON.parse(element.dataset.chartSeries));
  expect(data.xMax).toBeGreaterThanOrEqual(fixtureStartedAt - 1000);
  expect(data.xMax).toBeLessThanOrEqual(fixtureFinishedAt);
  expect(data.series).toHaveLength(1);
  expect(data.series[0].points).toHaveLength(120);
  expect(data.series[0].points.filter(point => point.y !== null).length).toBeGreaterThan(100);
  await expect(cpu.locator('polyline')).toHaveCount(2);
  await expect(charts.nth(2).locator('polyline')).toHaveCount(3);
  const svg = cpu.locator('svg');
  await svg.focus();
  await page.keyboard.press('ArrowLeft');
  await expect(cpu.locator('.chart-cursor')).toHaveAttribute('x1',
    await charts.nth(2).locator('.chart-cursor').getAttribute('x1'));
  await svg.hover({ position: { x: 100, y: 40 } });
  await expect(cpu.locator('.chart-tooltip')).toContainText('Collected container total');
  await page.getByRole('radio', { name: 'CPU', exact: true }).focus();
  await page.keyboard.press('ArrowRight');
  await expect(page.getByRole('radio', { name: 'Memory', exact: true })).toBeChecked();
  await expect(charts.nth(1)).toBeVisible();
  await expect(cpu).toBeHidden();
  const networkOption = page.getByRole('radio', { name: 'Network', exact: true });
  if (testInfo.project.name === 'mobile-chromium') {
    await page.getByText('Network', { exact: true }).tap();
  } else {
    await page.getByText('Network', { exact: true }).click();
  }
  await expect(networkOption).toBeChecked();
  await expect(charts.nth(2)).toBeVisible();
  await expect(charts.nth(1)).toBeHidden();
  await expect(page.locator('.dashboard-chart-view:visible')).toHaveCount(1);
  const networkData = await charts.nth(2).evaluate(element => JSON.parse(element.dataset.chartSeries));
  expect(networkData.series.map(series => series.label)).toEqual(['Receive', 'Transmit']);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);

  if (testInfo.project.name === 'chromium') {
    for (const theme of ['light', 'dark']) {
      await page.setViewportSize({ width: 2560, height: 1440 });
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: `test-results/dashboard-synthetic-${theme}-2560x1440.png` });
    }
  }
});
