function initializeLive(root) {
  const page = root.matches?.('[data-live-page]') ? root : root.querySelector('[data-live-page]');
  if (!page || !window.htmx) return;
  if (page.dataset.liveReady) return;
  page.dataset.liveReady = 'true';
  const lifecycle = new AbortController();
  const listenerOptions = { signal: lifecycle.signal };
  let disposed = false;
  let navigating = false;

  const status = page.querySelector('[data-live-status]');
  const toggle = page.querySelector('[data-live-toggle]');
  const historyRetry = page.querySelector('[data-history-retry]');
  const inventory = page.classList.contains('observability-main')
    ? document.getElementById('observability-inventory') : null;
  const inventoryRoot = inventory ? page.closest('.console-body') : null;
  const targetID = page.classList.contains('dashboard-main')
    ? 'dashboard-live-content'
    : 'observability-live-content';
  let interval = Number(page.dataset.liveInterval);
  let following = true;
  let visible = document.visibilityState === 'visible';
  let inFlight = false;
  let generation = 0;
  let activeGeneration = 0;
  let refreshRequested = false;
  let lastUpdated;
  let failed = false;
  let refreshTimer;
  let pendingView;
  let requestContainer = '';
  let inventoryPending = Boolean(inventory?.hasAttribute('hx-get'));
  const requestTokens = new WeakMap();
  function inventoryScope(url) {
    const query = new URL(url, window.location.href).searchParams;
    query.delete('container');
    query.delete('runtime');
    query.sort();
    return query.toString();
  }
  let currentInventoryScope = inventoryScope(window.location.href);

  function showHistoryState(state, message = '') {
    if (!inventory) return;
    if (state) page.dataset.historyState = state;
    else delete page.dataset.historyState;
    const target = currentTarget();
    if (!target) return;
    target.setAttribute('aria-busy', String(state === 'loading'));
    for (const controls of target.querySelectorAll('.timeline-zoom, .timeline-latest')) {
      controls.inert = Boolean(state);
    }
    if (historyRetry) historyRetry.hidden = state !== 'error';
    for (const panel of target.querySelectorAll('.chart, .timeline-rail, .timeline-events, .observability-logs')) {
      let note = panel.querySelector(':scope > .history-panel-message');
      if (!state) {
        note?.remove();
        continue;
      }
      if (!note) {
        note = document.createElement('div');
        note.className = 'history-panel-message panel-loading';
        panel.append(note);
      }
      note.textContent = message || (state === 'loading' ? 'Loading history...' : 'History unavailable. Use Retry history.');
    }
    if (state) {
      for (const label of target.querySelectorAll('.section-heading > span')) {
        label.textContent = state === 'loading' ? 'Loading' : 'Unavailable';
      }
      const heading = target.querySelector('#observability-timeline-title');
      if (heading) heading.textContent = 'Last hour';
    }
  }

  function syncSelection(id) {
    page.dataset.liveContainer = id;
    let selected;
    for (const link of inventory.querySelectorAll('[data-container-id]')) {
      if (link.dataset.containerId === id) {
        link.setAttribute('aria-current', 'page');
        selected = link;
      } else link.removeAttribute('aria-current');
    }
    const label = page.querySelector('[data-selected-container-label]');
    if (label) label.textContent = selected ? `${selected.dataset.containerLabel} · ` : '';
    const input = inventoryRoot.querySelector('input[name="container"]');
    if (input) input.value = id;
    const refresh = inventory.querySelector('.inventory-refresh-link');
    if (refresh) {
      const url = new URL(refresh.href, window.location.href);
      if (id) url.searchParams.set('container', id);
      else url.searchParams.delete('container');
      refresh.href = url.pathname + url.search;
    }
  }

  function selectContainer(id, href, push = true) {
    document.dispatchEvent(new Event('workspace:selection'));
    cancelTimer();
    invalidateRequest();
    syncSelection(id);
    following = true;
    failed = false;
    lastUpdated = undefined;
    showHistoryState('loading');
    if (href && push) {
      window.history.pushState(null, '', href);
      document.dispatchEvent(new Event('workspace:url-committed'));
    }
    renderFollowingStatus();
    refreshRequested = true;
    schedule(0);
  }

  function refreshInventory(url, push = false) {
    document.dispatchEvent(new Event('workspace:selection'));
    cancelTimer();
    invalidateRequest();
    following = true;
    inventoryPending = true;
    failed = false;
    showHistoryState('loading', 'Waiting for container selection...');
    const requestURL = new URL(url, window.location.href);
    if (push) {
      window.history.pushState(null, '', requestURL.pathname + requestURL.search);
      document.dispatchEvent(new Event('workspace:url-committed'));
    }
    syncSelection(requestURL.searchParams.get('container') || '');
    renderFollowingStatus();
    requestURL.pathname = '/containers/observability/inventory';
    requestURL.searchParams.delete('runtime');
    window.htmx.ajax('GET', requestURL.pathname + requestURL.search, {
      source: inventory, target: inventory, swap: 'innerHTML',
    }).catch(error => {
      if (disposed) return;
      console.error('Unable to refresh container inventory:', error);
      renderStatus('Container list could not be loaded. Retry the container list.', 'stale');
      const retry = inventory.querySelector('[data-inventory-retry]');
      if (retry) retry.hidden = false;
    });
  }

  function displayTime(value) {
    return value?.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' }) || '';
  }

  function renderStatus(message, state) {
    if (!status) return;
    status.textContent = message;
    status.dataset.liveState = state;
  }

  function renderFollowingStatus() {
    if (!following) {
      renderStatus(`Paused · showing history through ${displayTime(lastUpdated) || 'the last successful refresh'}${failed ? ' · last refresh failed; history is stale.' : ''}.`, failed ? 'stale' : 'paused');
    } else if (!visible) {
      renderStatus(`Following paused while this tab is hidden · last update ${displayTime(lastUpdated) || 'not yet confirmed'}${failed ? ' · history is stale' : ''}.`, failed ? 'stale' : 'paused');
    } else if (inventoryPending && page.dataset.historyState) {
      renderStatus('Loading container list and filter metadata before selected history.', 'loading');
    } else if (inFlight) {
      renderStatus(failed
        ? `Reconnecting · history is stale; retrying stored history · last successful update ${displayTime(lastUpdated) || 'not yet confirmed'}.`
        : `Refreshing stored history · last successful update ${displayTime(lastUpdated) || 'not yet confirmed'}.`,
      failed || lastUpdated ? 'stale' : 'loading');
    } else if (failed) {
      renderStatus(`Reconnecting · history is stale; last successful update ${displayTime(lastUpdated) || 'not yet confirmed'}.`, 'stale');
    } else if (lastUpdated) {
      renderStatus(`Following · updated ${displayTime(lastUpdated)}.`, 'following');
    } else {
      renderStatus('Following · waiting for the first successful history refresh.', 'loading');
    }
    if (toggle) {
      toggle.hidden = false;
      toggle.textContent = following ? 'Pause following' : 'Live';
      toggle.setAttribute('aria-label', following ? 'Pause following latest history' : 'Resume following latest history');
    }
  }

  function currentTarget() {
    return document.getElementById(targetID);
  }

  function cancelTimer() {
    clearTimeout(refreshTimer);
    refreshTimer = undefined;
  }

  function invalidateRequest() {
    generation++;
    if (inFlight) window.htmx.trigger(page, 'htmx:abort');
  }

  function schedule(delay = interval) {
    cancelTimer();
    if (disposed || navigating || !following || !visible || inventoryPending) return;
    if (inFlight) {
      refreshRequested = true;
      return;
    }
    refreshTimer = window.setTimeout(refresh, delay);
  }

  function captureView(target) {
    const scrollTop = page.scrollTop;
    const charts = new Map();
    for (const chart of target.querySelectorAll('[data-chart]')) {
      const key = chart.closest('.chart-panel')?.getAttribute('aria-labelledby') || '';
      const labels = [...chart.querySelectorAll('.chart-series-list button[aria-pressed="false"]')]
        .map(button => button.dataset.seriesKey || button.textContent);
      const details = [...chart.querySelectorAll('details')].map(item => item.open);
      charts.set(key, { labels, details });
    }
    const zoom = target.querySelector('[data-timeline-zoom]')?.value;
    const active = document.activeElement;
    let focus;
    if (active && target.contains(active)) {
      focus = {
        tag: active.tagName,
        id: active.id,
        name: active.getAttribute('name'),
        value: active.getAttribute('value'),
        type: active.getAttribute('type'),
        timelineSelect: active.getAttribute('data-timeline-select'),
        seriesIndex: active.getAttribute('data-series-index'),
        role: active.getAttribute('role'),
        ariaLabel: active.getAttribute('aria-label'),
        text: active.textContent.trim(),
        chart: active.closest('.chart-panel')?.getAttribute('aria-labelledby') || '',
      };
    }
    const records = target.querySelector('input[name="container-records"]:checked')?.value;
    return { scrollTop, charts, zoom, focus, records };
  }

  function restoreView(target, saved) {
    if (!saved) return;
    for (const chart of target.querySelectorAll('[data-chart]')) {
      const key = chart.closest('.chart-panel')?.getAttribute('aria-labelledby') || '';
      const state = saved.charts.get(key);
      if (!state) continue;
      for (const label of state.labels) {
        const button = [...chart.querySelectorAll('.chart-series-list button')]
          .find(item => (item.dataset.seriesKey || item.textContent) === label);
        if (button?.getAttribute('aria-pressed') === 'true') button.click();
      }
      const details = chart.querySelectorAll('details');
      state.details.forEach((open, index) => {
        if (details[index]) details[index].open = open;
      });
    }
    const zoom = target.querySelector('[data-timeline-zoom]');
    if (zoom && saved.zoom !== undefined) {
      zoom.value = saved.zoom;
      zoom.dispatchEvent(new Event('input', { bubbles: true }));
    }
    for (const option of target.querySelectorAll('input[name="container-records"]')) {
      option.checked = option.value === saved.records;
    }
    page.scrollTop = saved.scrollTop;
    if (saved.focus) {
      const candidates = [...target.querySelectorAll(saved.focus.tag)];
      const node = candidates.find(candidate => {
        if (saved.focus.id) return candidate.id === saved.focus.id;
        if (candidate.getAttribute('name') !== saved.focus.name ||
            candidate.getAttribute('value') !== saved.focus.value ||
            candidate.getAttribute('type') !== saved.focus.type) return false;
        if (saved.focus.timelineSelect !== null &&
            candidate.getAttribute('data-timeline-select') !== saved.focus.timelineSelect) return false;
        if (saved.focus.seriesIndex !== null &&
            candidate.getAttribute('data-series-index') !== saved.focus.seriesIndex) return false;
        if (saved.focus.chart &&
            candidate.closest('.chart-panel')?.getAttribute('aria-labelledby') !== saved.focus.chart) return false;
        if (saved.focus.ariaLabel &&
            candidate.getAttribute('aria-label') !== saved.focus.ariaLabel) return false;
        return candidate.textContent.trim() === saved.focus.text &&
          candidate.getAttribute('role') === saved.focus.role;
      });
      if (node && !node.hidden && !node.closest('[hidden]')) node.focus({ preventScroll: true });
    }
  }

  function refresh() {
    cancelTimer();
    if (disposed || navigating || !following || !visible || inFlight) return;
    refreshRequested = false;
    const target = currentTarget();
    if (!target) return;
    inFlight = true;
    const token = generation;
    activeGeneration = token;
    requestContainer = page.dataset.liveContainer || '';
    renderFollowingStatus();
    const url = new URL(page.dataset.liveUrl, window.location.href);
    if (page.classList.contains('observability-main')) {
      if (requestContainer) url.searchParams.set('container', requestContainer);
      else url.searchParams.delete('container');
    }
    let request;
    try {
      request = window.htmx.ajax('GET', url.pathname + url.search, {
        source: page,
        target,
        swap: 'innerHTML',
      });
    } catch (error) {
      inFlight = false;
      markFailure(token);
      schedule();
      return;
    }
    Promise.resolve(request).then(xhr => {
      if (token !== generation) return;
      if (xhr?.status >= 400) {
        markFailure(token);
      }
    }).catch(() => markFailure(token)).finally(() => {
      inFlight = false;
      if (token === generation) {
        renderFollowingStatus();
      }
      if (following && visible) {
        const delay = refreshRequested ? 0 : interval;
        refreshRequested = false;
        schedule(delay);
      }
    });
  }

  function markFailure(token) {
    if (disposed || token !== generation) return;
    failed = true;
    if (page.dataset.historyState) showHistoryState('error');
    const previous = displayTime(lastUpdated);
    renderStatus(`Reconnecting · history is stale${previous ? `; last successful update ${previous}` : ''}.`, 'stale');
  }

  document.addEventListener('htmx:beforeSwap', event => {
    const target = event.detail?.target;
    if (target?.id !== targetID) return;
    const xhr = event.detail.xhr;
    const stale = (requestTokens.get(xhr) ?? activeGeneration) !== generation ||
      !following || !visible || requestContainer !== (page.dataset.liveContainer || '');
    if (stale || xhr?.status >= 400) {
      event.detail.shouldSwap = false;
      if (!stale && xhr?.status >= 400) markFailure(activeGeneration);
      return;
    }
    pendingView = captureView(target);
  }, listenerOptions);

  document.addEventListener('htmx:afterSwap', event => {
    const target = event.detail?.target;
    if (target?.id === targetID) {
      showHistoryState('');
      restoreView(currentTarget(), pendingView);
      pendingView = undefined;
      interval = Number(currentTarget()?.dataset.refreshInterval) || interval;
      lastUpdated = new Date();
      failed = false;
      renderFollowingStatus();
      return;
    }
    if (target?.id !== 'observability-inventory') return;
    inventoryPending = false;
    currentInventoryScope = inventoryScope(window.location.href);
    if (toggle) toggle.disabled = false;
    const selected = target.querySelector('[data-container-id][aria-current="page"]');
    if (inventory) syncSelection(page.dataset.liveContainer || selected?.dataset.containerId || '');
    if (page.dataset.liveContainer && !navigating) {
      const url = new URL(window.location.href);
      url.searchParams.set('container', page.dataset.liveContainer);
      window.history.replaceState(null, '', `${url.pathname}${url.search}`);
      document.dispatchEvent(new Event('workspace:url-committed'));
    }
    invalidateRequest();
    refreshRequested = true;
    schedule(0);
  }, listenerOptions);

  for (const eventName of ['htmx:responseError', 'htmx:sendError', 'htmx:timeout']) {
    document.addEventListener(eventName, event => {
      const requestTarget = event.detail?.target;
      if (requestTarget?.id === 'observability-inventory') {
        inventoryPending = true;
        const loading = requestTarget.querySelector('[data-inventory-loading]');
        if (loading) loading.hidden = true;
        const retry = requestTarget.querySelector('[data-inventory-retry]');
        if (retry) retry.hidden = false;
        const list = requestTarget.querySelector('.observability-container-list');
        if (list) {
          list.replaceChildren();
          list.hidden = false;
        }
        const note = inventoryRoot.querySelector('[data-inventory-status]');
        if (note && event.detail?.xhr?.status === 404) {
          following = false;
          cancelTimer();
          invalidateRequest();
          const message = 'The selected container is unavailable in this filtered view. Clear filters or choose another container; no other history was substituted.';
          note.textContent = message;
          showHistoryState('error', 'Selection unavailable in these filters.');
          for (const chart of currentTarget()?.querySelectorAll('[data-chart]') || []) {
            delete chart.dataset.chartSeries;
          }
          renderStatus(message, 'stale');
          if (toggle) toggle.disabled = true;
        } else if (note) {
          note.textContent = 'Fresh Docker metadata is unavailable. Retry the container list or refresh Docker names & filters.';
          showHistoryState('error', 'Waiting for an available container list.');
        }
      }
      if (requestTarget?.id === targetID) markFailure(requestTokens.get(event.detail.xhr) ?? activeGeneration);
    }, listenerOptions);
  }

  document.addEventListener('observability:timechange', () => {
    if (!following) return;
    following = false;
    cancelTimer();
    invalidateRequest();
    renderFollowingStatus();
  }, listenerOptions);

  toggle?.addEventListener('click', () => {
    following = !following;
    if (following) {
      renderFollowingStatus();
      refreshRequested = true;
      schedule(0);
    } else {
      cancelTimer();
      invalidateRequest();
      renderFollowingStatus();
    }
  }, listenerOptions);

  document.addEventListener('visibilitychange', () => {
    visible = document.visibilityState === 'visible';
    if (!visible) {
      cancelTimer();
      invalidateRequest();
      renderFollowingStatus();
    } else if (following) {
      renderFollowingStatus();
      refreshRequested = true;
      schedule(0);
    }
  }, listenerOptions);

  if (page.classList.contains('observability-main')) {
    document.addEventListener('htmx:beforeRequest', event => {
      if (event.detail?.target?.id === targetID) requestTokens.set(event.detail.xhr, generation);
      if (event.detail?.target?.id !== 'observability-inventory') return;
      inventoryPending = true;
      const loading = inventory.querySelector('[data-inventory-loading]');
      if (loading) loading.hidden = false;
      const retry = inventory.querySelector('[data-inventory-retry]');
      if (retry) retry.hidden = true;
      const list = inventory.querySelector('.observability-container-list');
      if (list) list.hidden = true;
    }, listenerOptions);
    inventory?.addEventListener('htmx:beforeSwap', event => {
      if (event.detail?.target?.id === 'observability-inventory') {
        const xhr = event.detail.xhr;
        if (xhr?.status >= 400) event.detail.shouldSwap = false;
      }
    }, listenerOptions);
    inventoryRoot?.addEventListener('click', event => {
      if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const link = event.target.closest('a');
      if (link?.matches('[data-container-id]')) {
        event.preventDefault();
        selectContainer(link.dataset.containerId, link.getAttribute('href'));
      } else if (link?.matches('.inventory-refresh-link, .filter-heading a')) {
        event.preventDefault();
        refreshInventory(link.href, link.matches('.filter-heading a'));
      } else if (event.target.closest('[data-inventory-retry]')) {
        refreshInventory(window.location.href);
      }
    }, listenerOptions);
    inventoryRoot?.addEventListener('submit', event => {
      const form = event.target;
      if (!(form instanceof HTMLFormElement) || !form.closest('#inventory-filters')) return;
      event.preventDefault();
      const url = new URL(form.action, window.location.href);
      url.search = new URLSearchParams(new FormData(form)).toString();
      refreshInventory(url, true);
    }, listenerOptions);
    window.addEventListener('popstate', () => {
      if (window.location.pathname !== '/containers/observability') return;
      if (!inventoryPending && inventoryScope(window.location.href) === currentInventoryScope) {
        const id = new URL(window.location.href).searchParams.get('container') ||
          inventory.querySelector('[data-container-id]')?.dataset.containerId || '';
        selectContainer(id);
      } else refreshInventory(window.location.href);
    }, listenerOptions);
    historyRetry?.addEventListener('click', () => {
      if (inventoryPending) refreshInventory(window.location.href);
      else selectContainer(page.dataset.liveContainer || '');
    }, listenerOptions);
    if (page.dataset.historyState) showHistoryState('loading');
  }

  page.addEventListener('htmx:beforeCleanupElement', event => {
    if (event.target !== page) return;
    disposed = true;
    cancelTimer();
    invalidateRequest();
    if (inventory) window.htmx.trigger(inventory, 'htmx:abort');
    lifecycle.abort();
  }, listenerOptions);

  document.addEventListener('workspace:navigating', () => {
    navigating = true;
    cancelTimer();
    invalidateRequest();
  }, listenerOptions);
  document.addEventListener('workspace:navigation-finished', () => {
    navigating = false;
    if (!disposed && following && visible) schedule(0);
  }, listenerOptions);

  renderFollowingStatus();
  toggle && (toggle.hidden = false);
  if (visible) schedule(0);
}
initializeLive(document);
document.addEventListener('htmx:afterSwap', event => initializeLive(event.target));
