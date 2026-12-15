(() => {
  const paths = new Set(['/', '/projects', '/containers', '/containers/observability', '/activity', '/settings', '/settings/projects']);
  const sidebar = document.getElementById('workspace-sidebar');
  if (!sidebar || !window.htmx) return;
  const layout = sidebar.closest('.console-body');
  const feedback = document.querySelector('[data-navigation-feedback]');
  const message = feedback.querySelector('[data-navigation-message]');
  const retry = feedback.querySelector('[data-navigation-retry]');
  let currentPath = location.pathname;
  let committedURL = location.href;
  let pending;
  let pendingPush = true;
  let retryURL;
  let retryPush = false;
  let focusNextPage = false;
  let unconfirmedShellForm = false;
  let interruptedWorkspaceLoad = false;

  function initializeForms() {
    for (const form of document.querySelectorAll('#workspace-content form[method="post"]:not([hx-post])')) {
      form.setAttribute('hx-post', form.action);
      form.setAttribute('hx-target', '#workspace-content');
      form.setAttribute('hx-select', '#workspace-content');
      form.setAttribute('hx-select-oob', '#workspace-sidebar:innerHTML,#resource-details-host:innerHTML,#mutation-warning-host:innerHTML');
      form.setAttribute('hx-swap', 'outerHTML');
      form.setAttribute('hx-request', '{"timeout":30000}');
      form.setAttribute('hx-disabled-elt', 'find button');
      form.setAttribute('hx-sync', '#workspace-content:replace');
      form.dataset.shellForm = 'true';
      window.htmx.process(form);
    }
  }

  function syncShell() {
    const workspace = document.getElementById('workspace-content');
    const view = workspace.dataset.view;
    for (const name of ['settings-layout', 'activity-layout', 'inventory-layout', 'observability-layout', 'workspace-loading-shell']) {
      layout.classList.remove(name);
    }
    if (view === 'settings') layout.classList.add('settings-layout');
    else if (view === 'activity') layout.classList.add('activity-layout');
    else if (view !== 'dashboard') layout.classList.add('inventory-layout');
    if (view === 'observability') layout.classList.add('observability-layout');
    if (workspace.querySelector('.workspace-loading')) layout.classList.add('workspace-loading-shell');
    if (!pending) sidebar.setAttribute('aria-busy', String(Boolean(workspace.querySelector('.workspace-loading'))));
    const selected = view === 'observability' ? '/containers' : view === 'dashboard' ? '/' : `/${view}`;
    for (const link of document.querySelectorAll('.console-rail a')) {
      const active = new URL(link.href).pathname === selected;
      link.classList.toggle('selected', active);
      if (active) link.setAttribute('aria-current', 'page');
      else link.removeAttribute('aria-current');
    }
    document.title = `${workspace.dataset.pageTitle} · Compose Manager Plus`;
    const required = workspace.querySelector('[data-javascript-required]');
    if (required) required.hidden = true;
    const loading = workspace.querySelector('.workspace-loading-state');
    if (loading) loading.hidden = false;
    if (focusNextPage && !workspace.querySelector('.workspace-loading')) {
      workspace.querySelector('main')?.focus({ preventScroll: true });
      if (location.hash) document.getElementById(location.hash.slice(1))?.scrollIntoView();
      focusNextPage = false;
    }
    currentPath = location.pathname;
    committedURL = location.href;
    initializeForms();
  }

  function restoreCommittedURL() {
    if (location.href !== committedURL) history.replaceState(history.state, '', committedURL);
  }

  function commitCurrentURL() {
    if (pending) return;
    committedURL = location.href;
  }

  function showPending() {
    sidebar.classList.add('is-navigating');
    sidebar.setAttribute('aria-busy', 'true');
    sidebar.inert = true;
    if (!sidebar.querySelector('.sidebar-navigation-loading')) {
      const loading = document.getElementById('request-loading-template').content.firstElementChild.cloneNode(true);
      loading.classList.add('sidebar-navigation-loading');
      loading.querySelector('span').textContent = 'Loading navigation and filters...';
      sidebar.append(loading);
    }
    message.textContent = 'Loading page...';
    feedback.setAttribute('role', 'status');
    feedback.hidden = false;
    retry.hidden = true;
  }

  function clearPending() {
    sidebar.classList.remove('is-navigating');
    sidebar.setAttribute('aria-busy', 'false');
    sidebar.inert = false;
    sidebar.querySelector('.sidebar-navigation-loading')?.remove();
  }

  function showUnconfirmedForm() {
    if (!unconfirmedShellForm) return false;
    message.textContent = 'A settings request may have completed. Review the settings to confirm its state.';
    feedback.setAttribute('role', 'alert');
    feedback.hidden = false;
    retry.hidden = true;
    unconfirmedShellForm = false;
    return true;
  }

  function cancelPendingNavigation() {
    if (!pending) return false;
    const controller = pending;
    const historyNavigation = !pendingPush;
    pending = null;
    controller.abort();
    if (historyNavigation) restoreCommittedURL();
    clearPending();
    feedback.hidden = true;
    const warningShown = showUnconfirmedForm();
    restoreInterruptedWorkspace();
    document.dispatchEvent(new Event('workspace:navigation-finished'));
    return warningShown;
  }

  function restoreInterruptedWorkspace() {
    if (!interruptedWorkspaceLoad) return;
    interruptedWorkspaceLoad = false;
    document.dispatchEvent(new Event('workspace:initial-load-interrupted'));
  }

  async function navigate(url, push = true) {
    const activityHistory = !push && currentPath === '/activity' && new URL(url).pathname === currentPath &&
      Boolean(document.getElementById('activity-main'));
    if (pending) {
      pending.abort();
      if (!pendingPush) restoreCommittedURL();
    }
    const controller = new AbortController();
    pending = controller;
    pendingPush = push;
    clearPending();
    showPending();
    document.dispatchEvent(new Event('workspace:navigating'));
    unconfirmedShellForm ||= Boolean(document.querySelector('[data-shell-form].htmx-request'));
    interruptedWorkspaceLoad ||= Boolean(document.querySelector('#workspace-content.htmx-request .workspace-loading'));
    for (const owner of document.querySelectorAll('#workspace-content, #activity-main')) {
      window.htmx.trigger(owner, 'htmx:abort');
    }
    const timer = setTimeout(() => controller.abort(new Error('Navigation timed out.')), 30000);
    try {
      const response = await fetch(url, {
        signal: controller.signal, credentials: 'same-origin', cache: 'no-store',
        headers: activityHistory ? { 'HX-Request': 'true', 'HX-History-Restore-Request': 'true' } : {},
      });
      if (pending !== controller) return;
      const destination = new URL(response.url);
      const redirect = response.headers.get('HX-Redirect');
      if (redirect === '/login' || redirect === '/setup/password') {
        location.assign(redirect);
        return;
      }
      if (destination.origin === location.origin && ['/login', '/setup/password'].includes(destination.pathname)) {
        location.assign(destination.href);
        return;
      }
      if (!response.ok) throw new Error(`Page request failed (${response.status}).`);
      const html = await response.text();
      if (pending !== controller) return;
      const documentPage = new DOMParser().parseFromString(html, 'text/html');
      const nextSidebar = documentPage.getElementById('workspace-sidebar');
      const nextWorkspace = documentPage.getElementById('workspace-content');
      const nextWarning = documentPage.getElementById('mutation-warning-host');
      if (!nextSidebar || !nextWorkspace || !nextWarning) throw new Error('The response did not contain a signed-in workspace.');
      const nextActivity = documentPage.getElementById('activity-main');
      if (activityHistory && !nextActivity) throw new Error('The response did not contain Activity history.');
      interruptedWorkspaceLoad = false;
      if (push) history.pushState(null, '', url);
      else if (location.href !== url) history.replaceState(history.state, '', url);
      document.querySelector('[data-resource-details-close]')?.click();
      const requestOwners = activityHistory ? '#activity-main.htmx-request, #activity-main .htmx-request'
        : '#workspace-content.htmx-request, #workspace-content .htmx-request, #workspace-sidebar .htmx-request';
      for (const source of document.querySelectorAll(requestOwners)) {
        window.htmx.trigger(source, 'htmx:abort');
      }
      if (activityHistory) {
        window.htmx.swap(document.getElementById('activity-main'), nextActivity.outerHTML, { swapStyle: 'outerHTML' });
        window.htmx.trigger(document.body, 'htmx:historyRestore', { path: url });
      } else {
        window.htmx.swap(document.getElementById('workspace-content'), '', { swapStyle: 'innerHTML' });
        window.htmx.swap(sidebar, nextSidebar.innerHTML, { swapStyle: 'innerHTML' });
        const host = documentPage.getElementById('resource-details-host');
        window.htmx.swap(document.getElementById('resource-details-host'), host?.innerHTML || '', { swapStyle: 'innerHTML' });
        window.htmx.swap(document.getElementById('mutation-warning-host'), nextWarning.innerHTML, { swapStyle: 'innerHTML' });
        focusNextPage = true;
        window.htmx.swap(document.getElementById('workspace-content'), nextWorkspace.outerHTML, { swapStyle: 'outerHTML' });
      }
      syncShell();
      document.querySelector('#workspace-content main')?.focus({ preventScroll: true });
      feedback.hidden = true;
      showUnconfirmedForm();
    } catch (error) {
      if (pending !== controller) return;
      console.error('Unable to navigate workspace:', error);
      if (!push) restoreCommittedURL();
      restoreInterruptedWorkspace();
      retryURL = url;
      retryPush = push;
      message.textContent = 'Unable to load the requested page. The previous view is still displayed. Retry navigation.';
      if (unconfirmedShellForm) {
        message.textContent += ' A settings request may have completed; review settings to confirm its state.';
        unconfirmedShellForm = false;
      }
      feedback.setAttribute('role', 'alert');
      retry.hidden = false;
      if (activityHistory) {
        const note = document.querySelector('[data-activity-feedback]');
        note.textContent = 'Unable to load Activity history. Retry navigation.';
        note.hidden = false;
      }
    } finally {
      clearTimeout(timer);
      if (pending === controller) {
        pending = null;
        clearPending();
        document.dispatchEvent(new Event('workspace:navigation-finished'));
      }
    }
  }

  document.addEventListener('click', event => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    const link = event.target.closest('a[href]');
    if (!link || link.hasAttribute('hx-get') || link.hasAttribute('download') || link.target || link.closest('[data-resource-details]')) return;
    const url = new URL(link.href);
    if (url.origin !== location.origin || !paths.has(url.pathname)) return;
    if (url.pathname === location.pathname && url.search === location.search && url.hash) return;
    event.preventDefault();
    void navigate(url.href);
  });
  document.addEventListener('submit', event => {
    const form = event.target;
    if (event.defaultPrevented || form.method !== 'get' || form.hasAttribute('hx-get')) return;
    const url = new URL(form.action);
    if (url.origin !== location.origin || !paths.has(url.pathname)) return;
    event.preventDefault();
    url.search = new URLSearchParams(new FormData(form, event.submitter)).toString();
    void navigate(url.href);
  });
  window.addEventListener('popstate', event => {
    if (currentPath === '/containers/observability' && location.pathname === currentPath && !pending) {
      committedURL = location.href;
      return;
    }
    const targetURL = new URL(location.href);
    const previousURL = new URL(committedURL);
    if (targetURL.pathname === previousURL.pathname && targetURL.search === previousURL.search) {
      if (pending) {
        cancelPendingNavigation();
        if (location.href !== targetURL.href) history.replaceState(history.state, '', targetURL.href);
      }
      event.stopImmediatePropagation();
      committedURL = targetURL.href;
      return;
    }
    event.stopImmediatePropagation();
    void navigate(location.href, false);
  }, true);
  retry.addEventListener('click', () => void navigate(retryURL, retryPush));
  document.addEventListener('htmx:afterSwap', event => {
    if (event.target.id === 'workspace-content') syncShell();
  });
  document.addEventListener('htmx:oobAfterSwap', () => {
    if (pending) showPending();
  });
  for (const name of ['htmx:responseError', 'htmx:sendError', 'htmx:timeout']) {
    document.addEventListener(name, event => {
      if (!event.detail.elt?.matches('[data-shell-form]')) return;
      message.textContent = 'The request could not be confirmed. Review the current form and retry; no success is implied.';
      feedback.setAttribute('role', 'alert');
      feedback.hidden = false;
      retry.hidden = true;
    });
  }
  document.addEventListener('htmx:beforeRequest', event => {
    let warningShown = false;
    if (event.detail.target?.id === 'activity-main' ||
        event.detail.target?.id === 'resource-details-host' ||
        event.detail.elt?.matches('[data-shell-form]')) {
      warningShown = cancelPendingNavigation();
    }
    if (event.detail.elt?.matches('[data-shell-form]') && !warningShown) feedback.hidden = true;
  });
  document.addEventListener('workspace:selection', cancelPendingNavigation);
  document.addEventListener('workspace:url-committed', commitCurrentURL);
  document.addEventListener('htmx:pushedIntoHistory', commitCurrentURL);
  syncShell();
})();
