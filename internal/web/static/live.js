function initializeLive(root) {
  const page = root.matches?.('[data-live-page]') ? root : root.querySelector('[data-live-page]');
  if (!page || !window.htmx) return;
  if (page.dataset.liveReady) return;
  page.dataset.liveReady = 'true';

  const status = page.querySelector('[data-live-status]');
  const toggle = page.querySelector('[data-live-toggle]');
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
    if (!following || !visible) return;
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
        .map(button => button.textContent);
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
        const button = [...chart.querySelectorAll('.chart-series-list button')].find(item => item.textContent === label);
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
    if (!following || !visible || inFlight) return;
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
      } else if (!lastUpdated) {
        lastUpdated = new Date();
        failed = false;
        renderFollowingStatus();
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
    if (token !== generation) return;
    failed = true;
    const previous = displayTime(lastUpdated);
    renderStatus(`Reconnecting · history is stale${previous ? `; last successful update ${previous}` : ''}.`, 'stale');
  }

  document.addEventListener('htmx:beforeSwap', event => {
    const target = event.detail?.target;
    if (target?.id !== targetID) return;
    const xhr = event.detail.xhr;
    const stale = activeGeneration !== generation ||
      !following || !visible || requestContainer !== (page.dataset.liveContainer || '');
    if (stale || xhr?.status >= 400) {
      event.detail.shouldSwap = false;
      if (!stale && xhr?.status >= 400) markFailure(activeGeneration);
      return;
    }
    pendingView = captureView(target);
  });

  document.addEventListener('htmx:afterSwap', event => {
    const target = event.detail?.target;
    if (target?.id === targetID) {
      restoreView(currentTarget(), pendingView);
      pendingView = undefined;
      interval = Number(currentTarget()?.dataset.refreshInterval) || interval;
      lastUpdated = new Date();
      failed = false;
      renderFollowingStatus();
      return;
    }
    if (target?.id !== 'observability-inventory') return;
    const selected = target.querySelector('[data-container-id][aria-current="page"]');
    const label = selected?.dataset.containerLabel || '';
    const labelTarget = document.querySelector('[data-selected-container-label]');
    if (labelTarget) labelTarget.textContent = label ? `${label} · ` : '';
    if (selected && !page.dataset.liveContainer) {
      page.dataset.liveContainer = selected.dataset.containerId;
      const url = new URL(window.location.href);
      url.searchParams.set('container', page.dataset.liveContainer);
      window.history.replaceState(null, '', `${url.pathname}${url.search}`);
      generation++;
      refreshRequested = true;
      if (inFlight) window.htmx.trigger(page, 'htmx:abort');
      schedule(0);
    }
  });

  for (const eventName of ['htmx:responseError', 'htmx:sendError', 'htmx:timeout']) {
    document.addEventListener(eventName, event => {
      const requestTarget = event.detail?.target;
      if (requestTarget?.id === 'observability-inventory') {
        const note = requestTarget.querySelector('[data-inventory-status]');
        if (note && event.detail?.xhr?.status === 404) {
          following = false;
          cancelTimer();
          invalidateRequest();
          const message = 'The selected container is unavailable in this filtered view. Clear filters or choose another container; no other history was substituted.';
          note.textContent = message;
          currentTarget()?.replaceChildren(document.createTextNode(message));
          renderStatus(message, 'stale');
          if (toggle) toggle.disabled = true;
        } else if (note) {
          note.textContent = 'Fresh Docker metadata is unavailable. Retained IDs remain historical only; filters are still pending. Use Refresh Docker names & filters to retry synchronously.';
        }
      }
      if (requestTarget?.id === targetID) markFailure(activeGeneration);
    });
  }

  document.addEventListener('observability:timechange', () => {
    if (!following) return;
    following = false;
    cancelTimer();
    invalidateRequest();
    renderFollowingStatus();
  });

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
  });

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
  });

  if (page.classList.contains('observability-main')) {
    const inventory = document.getElementById('observability-inventory');
    inventory?.addEventListener('htmx:beforeSwap', event => {
      if (event.detail?.target?.id === 'observability-inventory') {
        const xhr = event.detail.xhr;
        if (xhr?.status >= 400) event.detail.shouldSwap = false;
      }
    });
  }

  renderFollowingStatus();
  toggle && (toggle.hidden = false);
  if (visible) schedule(0);
}
initializeLive(document);
document.addEventListener('htmx:afterSwap', event => initializeLive(event.target));
