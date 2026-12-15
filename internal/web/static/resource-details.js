(() => {
  let opener = null;
  let actionOutputState = null;
  let queueFocusedJob = null;
  let manualUpdateRestoreFocus = false;
  let overviewRestoreFocus = false;
  let resultRestoreFocus = false;
  let activationInterrupted = false;
  const narrow = window.matchMedia('(max-width: 620px)');
  const host = () => document.getElementById('resource-details-host');
  const notice = () => document.querySelector('[data-resource-details-request]');
  const drawer = () => host()?.querySelector('[data-resource-details]');

  function recordOpenedResult() {
    const form = document.querySelector('[data-update-result-opened]');
    if (!form || form.closest('[hidden]') || form.dataset.submitting === 'true') return;
    form.dataset.submitting = 'true';
    window.htmx.process(form);
    window.htmx.trigger(form, 'update-result:opened');
  }

  function updateRefreshLink() {
    const dialog = drawer();
    const link = dialog?.querySelector('.resource-details-refresh');
    if (!link || dialog.dataset.resourceKey === undefined || !dialog.querySelector('[data-resource-tab="updates"]')) return;
    const url = new URL(link.href);
    url.searchParams.set('tab', dialog.dataset.selectedTab);
    const output = document.getElementById('action-output');
    const jobID = output?.dataset.outputJob || new URL(output?.getAttribute('hx-get') || '/', location.href).searchParams.get('job_id');
    if (jobID) url.searchParams.set('job_id', jobID);
    else url.searchParams.delete('job_id');
    if (url.href === link.href) return;
    link.href = url.href;
    link.setAttribute('hx-get', link.href);
    window.htmx.process(link);
  }

  function report(message, failed = false) {
    const element = notice();
    if (!element) return;
    element.querySelector('[data-resource-details-message]').textContent = message;
    element.hidden = !message;
    element.setAttribute('role', failed ? 'alert' : 'status');
    element.querySelector('[data-resource-request-skeleton]').hidden = !message || failed;
    const feedback = drawer()?.querySelector('[data-resource-details-feedback]');
    if (feedback) {
      feedback.textContent = failed ? message : '';
      feedback.hidden = !failed;
    }
  }

  function highlight() {
    const key = drawer()?.dataset.resourceKey;
    for (const link of document.querySelectorAll('.resource-detail-link')) {
      if (key && new URL(link.href).searchParams.get('details') === key) {
        link.setAttribute('aria-current', 'true');
        if (opener && !opener.isConnected) opener = link;
      }
      else link.removeAttribute('aria-current');
    }
  }

  function close() {
    const interrupted = Boolean(drawer()?.querySelector('[data-activation-form].htmx-request'));
    host()?.dispatchEvent(new CustomEvent('htmx:abort', { bubbles: true, detail: {} }));
    drawer()?.close();
    drawer()?.remove();
    report(interrupted ? 'Activation may have completed. Refresh project inventory to confirm its state.' : '', interrupted);
    highlight();
    if (opener?.isConnected) opener.focus({ preventScroll: true });
    else if (opener) document.querySelector('#workspace-content main')?.focus({ preventScroll: true });
    opener = null;
  }

  function setMode(dialog) {
    dialog.close();
    if (narrow.matches) dialog.showModal();
    else dialog.show();
  }

  function initialize() {
    const dialog = drawer();
    if (!dialog || dialog.dataset.initialized) return;
    dialog.dataset.initialized = 'true';
    setMode(dialog);
    dialog.addEventListener('cancel', event => { event.preventDefault(); close(); });
    const tabs = [...dialog.querySelectorAll('[data-resource-tab]')];
    dialog.querySelector('.resource-details-tabs').setAttribute('role', 'tablist');
    function select(tab, focus = false) {
      dialog.dataset.selectedTab = tab.dataset.resourceTab;
      const activationTab = dialog.querySelector('[data-activation-tab]');
      if (activationTab) activationTab.value = tab.dataset.resourceTab;
      for (const candidate of tabs) {
        const selected = candidate === tab;
        candidate.setAttribute('role', 'tab');
        candidate.setAttribute('aria-controls', `resource-panel-${candidate.dataset.resourceTab}`);
        candidate.setAttribute('aria-selected', String(selected));
        candidate.tabIndex = selected ? 0 : -1;
      }
      for (const panel of dialog.querySelectorAll('[data-resource-panel]')) {
        panel.setAttribute('role', 'tabpanel');
        panel.hidden = panel.dataset.resourcePanel !== tab.dataset.resourceTab;
        panel.tabIndex = 0;
      }
      dialog.dispatchEvent(new CustomEvent('resource-details:tab-selected', { bubbles: true }));
      updateRefreshLink();
      recordOpenedResult();
      if (focus) tab.focus();
    }
    for (const [index, tab] of tabs.entries()) {
      tab.addEventListener('click', event => { event.preventDefault(); select(tab); });
      tab.addEventListener('keydown', event => {
        if (!['ArrowLeft', 'ArrowRight', 'Home', 'End', ' '].includes(event.key)) return;
        event.preventDefault();
        const next = event.key === 'Home' ? 0 : event.key === 'End' ? tabs.length - 1 :
          event.key === ' ' ? index : (index + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length;
        select(tabs[next], true);
      });
    }
    select(tabs.find(tab => tab.dataset.resourceTab === dialog.dataset.selectedTab) || tabs[0]);
    (dialog.querySelector('[data-activation-notice]') || dialog.querySelector('h2')).focus({ preventScroll: true });
    highlight();
  }

  document.addEventListener('click', event => {
    if (!(event.target instanceof Element)) return;
    const link = event.target.closest('[data-resource-details-open]');
    if (link && !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey && event.button === 0) {
      document.dispatchEvent(new Event('workspace:selection'));
      activationInterrupted ||= Boolean(drawer()?.querySelector('[data-activation-form].htmx-request'));
    }
    if (link &&
        (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || event.button !== 0)) {
      event.stopPropagation();
    }
  }, true);
  document.addEventListener('click', event => {
    if (!(event.target instanceof Element)) return;
    if (event.target.closest('[data-resource-details-close]')) {
      event.preventDefault();
      close();
      return;
    }
    const link = event.target.closest('[data-resource-details-open]');
    if (link && !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey && event.button === 0) {
      if (!link.closest('[data-resource-details]')) opener = link;
      return;
    }
    if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || event.button !== 0) return;
    const row = event.target.closest('[data-resource-row]');
    if (row && !event.target.closest('a,button,input,label,select,textarea,.list-row-actions') && !window.getSelection()?.toString()) {
      row.querySelector('[data-resource-details-open]')?.click();
    }
  });
  document.addEventListener('keydown', event => {
    if (event.key === 'Escape' && !event.isComposing && (drawer() || (notice() && !notice().hidden))) {
      if (drawer()?.querySelector('[data-configuration-diff-dialog][open]')) return;
      event.preventDefault();
      close();
    }
  });
  document.addEventListener('htmx:beforeRequest', event => {
    if (event.detail.target?.id === 'update-overview') {
      event.detail.target.setAttribute('aria-busy', 'true');
      return;
    }
    if (event.detail.target?.id === 'action-output') {
      event.detail.target.setAttribute('aria-busy', 'true');
      return;
    }
    if (event.detail.target?.id === 'manual-update') {
      manualUpdateRestoreFocus = event.detail.target.contains(document.activeElement);
      event.detail.target.setAttribute('aria-busy', 'true');
      return;
    }
    if (event.detail.target?.id === 'image-check') {
      if (event.detail.requestConfig.verb === 'get') return;
      event.detail.target.dataset.restoreFocus = String(event.detail.target.contains(document.activeElement));
      event.detail.target.setAttribute('aria-busy', 'true');
      const feedback = event.detail.target.querySelector('[data-image-check-feedback]');
      feedback.textContent = 'Checking published images...';
      feedback.setAttribute('role', 'status');
      feedback.hidden = false;
      return;
    }
    if (event.detail.target !== host()) return;
    activationInterrupted ||= Boolean(drawer()?.querySelector('[data-activation-form].htmx-request'));
    if (!event.detail.elt.closest('[data-resource-details]')) opener = event.detail.elt;
    report('Loading details...');
  });
  document.addEventListener('htmx:beforeSwap', event => {
    const target = event.detail.target;
    if (target?.id === 'update-result-opened') {
      resultRestoreFocus = target.contains(document.activeElement);
      return;
    }
    if (target?.id === 'update-overview') {
      overviewRestoreFocus = target.contains(document.activeElement);
      return;
    }
    if (target?.id === 'queue-list') {
      queueFocusedJob = target.contains(document.activeElement) ? document.activeElement.dataset.queueJob : null;
      return;
    }
    if (target?.id === 'manual-update') return;
    if (target?.id !== 'action-output') return;
    const active = document.activeElement;
    actionOutputState = {
      openByResource: new Map([...target.querySelectorAll('[data-output-resource]')].map(resource => [
        resource.dataset.outputResource,
        resource.open,
      ])),
      focusedResource: active instanceof Element && target.contains(active)
        ? active.closest('[data-output-summary]')?.dataset.outputSummary
        : undefined,
    };
  });
  document.addEventListener('htmx:oobBeforeSwap', event => {
    if (event.detail.target !== host()) return;
    const current = drawer();
    const replacement = event.detail.fragment.querySelector('[data-resource-details]');
    if (current?.querySelector('[data-activation-form].htmx-request') &&
        replacement?.querySelector('[data-activation-notice]') &&
        current.dataset.resourceKey === replacement.dataset.resourceKey) {
      replacement.dataset.selectedTab = current.dataset.selectedTab;
    }
  });
  document.addEventListener('htmx:afterSwap', event => {
    if (event.detail.target?.id === 'update-result-opened') {
      if (resultRestoreFocus) {
        document.querySelector('#update-result-opened [role="status"]')?.focus({ preventScroll: true });
      }
      resultRestoreFocus = false;
      const overview = document.getElementById('update-overview');
      if (overview) window.htmx.trigger(overview, 'update-result:viewed');
      return;
    }
    if (event.detail.target?.id === 'update-overview') {
      const target = document.getElementById('update-overview');
      if (target && overviewRestoreFocus) {
        (target.querySelector('[data-update-overview-job]') || target.querySelector('h3')).focus({ preventScroll: true });
      }
      overviewRestoreFocus = false;
      return;
    }
    if (event.detail.target?.id === 'queue-list') {
      if (queueFocusedJob) {
        const list = document.getElementById('queue-list');
        const link = [...list.querySelectorAll('[data-queue-job]')].find(item => item.dataset.queueJob === queueFocusedJob);
        (link || list.querySelector('#queue-title')).focus({ preventScroll: true });
        queueFocusedJob = null;
      }
      return;
    }
    if (event.detail.target?.id === 'manual-update') {
      const target = document.getElementById('manual-update');
      if (target && manualUpdateRestoreFocus && document.activeElement === document.body) {
        target.querySelector('button:not([disabled])')?.focus({ preventScroll: true });
      }
      manualUpdateRestoreFocus = false;
      return;
    }
    if (event.detail.target?.id === 'action-output') {
      const target = document.getElementById('action-output');
      updateRefreshLink();
      recordOpenedResult();
      if (!target || !actionOutputState) return;
      for (const resource of target.querySelectorAll('[data-output-resource]')) {
        const open = actionOutputState.openByResource.get(resource.dataset.outputResource);
        if (open !== undefined) resource.open = open;
      }
      if (actionOutputState.focusedResource) {
        for (const summary of target.querySelectorAll('[data-output-summary]')) {
          if (summary.dataset.outputSummary === actionOutputState.focusedResource) {
            summary.focus({ preventScroll: true });
            break;
          }
        }
      }
      actionOutputState = null;
      return;
    }
    if (event.detail.target?.id === 'image-check') {
      if (event.detail.target.dataset.restoreFocus === 'true' && document.activeElement === document.body) {
        document.getElementById('image-check-submit')?.focus({ preventScroll: true });
      }
      return;
    }
    if (event.detail.target !== host() && event.target.id !== 'workspace-content') return;
    report(activationInterrupted ? 'Activation may have completed. Refresh project inventory to confirm its state.' : '', activationInterrupted);
    activationInterrupted = false;
    initialize();
    recordOpenedResult();
  });
  document.addEventListener('htmx:afterRequest', event => {
    const target = event.detail.target;
    if (target?.id === 'update-result-opened') {
      const form = target.querySelector('[data-update-result-opened]');
      if (form && !event.detail.successful) form.dataset.submitting = 'false';
      return;
    }
    if (target?.id === 'update-overview') {
      if (target.isConnected) target.setAttribute('aria-busy', 'false');
      return;
    }
    if (target?.id === 'manual-update') {
      if (target.isConnected) target.setAttribute('aria-busy', 'false');
      manualUpdateRestoreFocus = false;
      return;
    }
    if (target?.id === 'action-output') {
      if (target.isConnected) target.setAttribute('aria-busy', 'false');
      return;
    }
    if (target?.id !== 'image-check') return;
    if (event.detail.requestConfig.verb === 'get') {
      if (event.detail.successful && target.isConnected) {
        target.querySelector('[data-image-check-feedback]').hidden = true;
      }
      return;
    }
    target.setAttribute('aria-busy', 'false');
    if (target.isConnected && target.dataset.restoreFocus === 'true' && document.activeElement === document.body) {
      target.querySelector('#image-check-submit')?.focus({ preventScroll: true });
    }
  });
  for (const name of ['htmx:responseError', 'htmx:sendError', 'htmx:timeout']) {
    document.addEventListener(name, event => {
      if (event.detail.elt?.matches('[data-activation-form]')) {
        const feedback = event.detail.elt.querySelector('[data-activation-feedback]');
        if (feedback) {
          const reason = event.detail.xhr?.status === 422 ? ` ${event.detail.xhr.responseText.trim()}` : '';
          feedback.textContent = `Activation could not be confirmed.${reason} Refresh details before retrying.`;
          feedback.hidden = false;
        }
        return;
      }
      if (event.detail.target?.id === 'update-result-opened') {
        const feedback = event.detail.target.querySelector('[data-update-result-feedback]');
        if (feedback) {
          feedback.textContent = 'Your result-open status could not be saved. The Overview indicator may remain; retry saving.';
          feedback.hidden = false;
          event.detail.target.querySelector('[data-update-result-retry]').hidden = false;
        }
        return;
      }
      if (event.detail.target?.id === 'update-overview') {
        const feedback = event.detail.target.querySelector('[data-update-overview-feedback]');
        if (feedback) {
          feedback.textContent = 'Update status could not be refreshed. The displayed status may be out of date; refresh will retry.';
          feedback.hidden = false;
        }
        event.detail.target.setAttribute('aria-busy', 'false');
        return;
      }
      if (event.detail.target?.id === 'queue-list') {
        const feedback = event.detail.target.querySelector('[data-queue-feedback]');
        if (feedback) {
          feedback.textContent = 'Queue status could not be refreshed. The displayed status may be out of date; refresh will retry.';
          feedback.hidden = false;
        }
        return;
      }
      if (event.detail.target?.id === 'manual-update') {
        for (const feedback of event.detail.target.querySelectorAll('[data-manual-update-feedback]')) {
          feedback.textContent = 'Update request failed. Refresh details and retry; no new success is implied.';
          feedback.hidden = false;
        }
        event.detail.target.setAttribute('aria-busy', 'false');
        return;
      }
      if (event.detail.target?.id === 'action-output') {
        const feedback = event.detail.target.querySelector('[data-action-output-feedback]');
        if (feedback) {
          feedback.textContent = 'Command output could not be refreshed. Refresh the page to try again; active progress will retry while this view remains open.';
          feedback.hidden = false;
        }
        event.detail.target.setAttribute('aria-busy', 'false');
        return;
      }
      if (event.detail.target?.id === 'image-check') {
        const feedback = event.detail.target.querySelector('[data-image-check-feedback]');
        const capacityError = 'Protected history or queued checks fill image-check storage. No check was queued.';
        feedback.textContent = event.detail.requestConfig.verb === 'get'
          ? 'Image check status could not be refreshed. Automatic refresh will retry.'
          : event.detail.xhr?.status === 409 && event.detail.xhr.responseText.trim() === capacityError
            ? capacityError
            : 'Image check could not be queued. Refresh details, check Docker connectivity, then retry.';
        feedback.setAttribute('role', 'alert');
        feedback.hidden = false;
        return;
      }
      if (event.detail.target !== host()) return;
      report(activationInterrupted
        ? 'Details could not be loaded. Activation may have completed; refresh project inventory to confirm its state.'
        : 'Details could not be loaded. Try again or refresh inventory.', true);
      activationInterrupted = false;
    });
  }
  narrow.addEventListener('change', () => {
    if (drawer() && !drawer().querySelector('[data-configuration-diff-dialog][open]')) setMode(drawer());
  });
  document.addEventListener('configuration-diff:closed', () => {
    const dialog = drawer();
    if (dialog && dialog.matches(':modal') !== narrow.matches) setMode(dialog);
  });
  document.addEventListener('DOMContentLoaded', initialize);
})();
