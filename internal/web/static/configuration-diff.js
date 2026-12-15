(() => {
  const scripts = new Map();
  const styles = new Map();
  const activeDiffs = new Map();
  let aceDiffModule;

  function disposeDiff(container) {
    const state = activeDiffs.get(container);
    if (!state) return;
    activeDiffs.delete(container);
    clearTimeout(state.timeout);
    // AceDiff installs its resize handler asynchronously after construction.
    setTimeout(() => state.diff.destroy(), 10);
  }

  new MutationObserver(() => {
    for (const container of activeDiffs.keys()) {
      if (!container.isConnected) disposeDiff(container);
    }
  }).observe(document.documentElement, { childList: true, subtree: true });

  function loadScript(path) {
    if (scripts.has(path)) return scripts.get(path);
    const pending = new Promise((resolve, reject) => {
      const script = document.createElement('script');
      script.src = path;
      script.async = false;
      script.addEventListener('load', resolve, { once: true });
      script.addEventListener('error', () => {
        scripts.delete(path);
        reject(new Error('script load failed'));
      }, { once: true });
      document.head.append(script);
    });
    scripts.set(path, pending);
    return pending;
  }

  function loadStyle(path) {
    if (styles.has(path)) return styles.get(path);
    const pending = new Promise((resolve, reject) => {
      const link = document.createElement('link');
      link.rel = 'stylesheet';
      link.href = path;
      link.addEventListener('load', resolve, { once: true });
      link.addEventListener('error', () => {
        styles.delete(path);
        reject(new Error('style load failed'));
      }, { once: true });
      document.head.append(link);
    });
    styles.set(path, pending);
    return pending;
  }

  async function loadEditorAssets() {
    await Promise.all([
      loadScript('/static/ace.js'),
      loadStyle('/static/ace/ace.css'),
      loadStyle('/static/ace/theme/chrome.css'),
      loadStyle('/static/ace/theme/tomorrow_night.css'),
      loadStyle('/static/ace-diff.css'),
    ]);
    await Promise.all([
      loadScript('/static/ace-mode-json.js'),
      loadScript('/static/ace-theme-chrome.js'),
      loadScript('/static/ace-theme-tomorrow-night.js'),
    ]);
    if (!aceDiffModule) {
      aceDiffModule = import('/static/ace-diff.js').catch(error => {
        aceDiffModule = undefined;
        throw error;
      });
    }
    return aceDiffModule;
  }

  async function initialize(container) {
    if (container.dataset.initialized || container.closest('[data-resource-panel]')?.hidden) return;
    container.dataset.initialized = 'loading';
    const loading = container.querySelector('[data-configuration-diff-loading]');
    loading.hidden = false;
    container.setAttribute('aria-busy', 'true');
    function finishLoading() {
      loading.hidden = true;
      container.setAttribute('aria-busy', 'false');
    }
    const error = container.querySelector('[data-configuration-diff-error]');
    const modal = container.closest('[data-configuration-diff-dialog]');
    const confirm = modal.querySelector('[data-confirm-updated-configuration]');
    let diff;
    try {
      const { AceDiff } = await loadEditorAssets();
      if (!container.isConnected) {
        finishLoading();
        return;
      }
      if (!modal.open) {
        finishLoading();
        delete container.dataset.initialized;
        return;
      }
      const ace = window.ace;
      if (!ace) throw new Error('editor unavailable');
      ace.config.set('useStrictCSP', true);
      ace.config.set('basePath', '/static');
      ace.config.set('workerPath', '/static');
      const theme = document.documentElement.dataset.theme === 'dark' ||
        (!document.documentElement.dataset.theme && window.matchMedia('(prefers-color-scheme: dark)').matches)
        ? 'ace/theme/tomorrow_night'
        : 'ace/theme/chrome';
      const left = container.querySelector('[data-configuration-diff-previous]').value;
      const right = container.querySelector('[data-configuration-diff-current]').value;
      let ready = false;
      let configured = false;
      diff = new AceDiff({
        ace,
        element: container.querySelector('[data-configuration-diff-editor]'),
        mode: 'ace/mode/text',
        theme,
        left: { content: left, mode: 'ace/mode/text', theme, editable: false, copyLinkEnabled: false },
        right: { content: right, mode: 'ace/mode/text', theme, editable: false, copyLinkEnabled: false },
        maxDiffs: 5000,
        onDiffReady: () => {
          if (!container.isConnected || !activeDiffs.has(container)) return;
          ready = true;
          if (configured) {
            container.dataset.initialized = 'true';
            finishLoading();
            if (confirm) confirm.disabled = false;
          }
        },
      });
      activeDiffs.set(container, { diff, timeout: null });
      const editors = diff.getEditors();
      editors.left.container.setAttribute('aria-label', 'Prepared resolved configuration');
      editors.right.container.setAttribute('aria-label', 'Current resolved configuration');
      for (const editor of [editors.left, editors.right]) {
        editor.setReadOnly(true);
        editor.getSession().setUseWorker(false);
        editor.getSession().setMode('ace/mode/json');
      }
      configured = true;
      if (ready) {
        container.dataset.initialized = 'true';
        finishLoading();
        if (confirm) confirm.disabled = false;
      }
      const state = activeDiffs.get(container);
      state.timeout = window.setTimeout(() => {
        if (ready || !container.isConnected) return;
        container.dataset.initialized = 'failed';
        finishLoading();
        disposeDiff(container);
        if (error) {
          error.textContent = 'The comparison could not be initialized. Confirmation remains disabled; cancel and prepare again.';
          error.hidden = false;
        }
      }, 5000);
    } catch {
      if (diff) disposeDiff(container);
      if (confirm) confirm.disabled = true;
      container.dataset.initialized = 'failed';
      finishLoading();
      if (error) {
        error.textContent = 'The comparison could not be initialized. Confirmation remains disabled; cancel and prepare again.';
        error.hidden = false;
      }
    }
  }

  function openDialog(dialog) {
    if (!dialog.isConnected || dialog.open) return;
    dialog.showModal();
    dialog.querySelector('h2').focus({ preventScroll: true });
    const container = dialog.querySelector('[data-configuration-diff]');
    const state = activeDiffs.get(container);
    if (state) {
      for (const editor of Object.values(state.diff.getEditors())) editor.resize(true);
      state.diff.diff();
    } else {
      void initialize(container);
    }
  }

  function initializeVisibleDiffs() {
    for (const dialog of document.querySelectorAll('[data-configuration-diff-dialog]')) {
      if (!dialog.dataset.initialized) {
        dialog.dataset.initialized = 'true';
        dialog.parentElement.querySelector('[data-configuration-diff-js-warning]').hidden = true;
        dialog.addEventListener('close', () => {
          if (!dialog.isConnected || dialog.open) return;
          dialog.dispatchEvent(new CustomEvent('configuration-diff:closed', { bubbles: true }));
          dialog.parentElement.querySelector('[data-open-configuration-diff]')?.focus({ preventScroll: true });
        });
      }
      if (dialog.closest('[data-resource-panel]')?.hidden || dialog.dataset.presented) continue;
      dialog.dataset.presented = 'true';
      openDialog(dialog);
    }
  }

  document.addEventListener('click', event => {
    if (!(event.target instanceof Element)) return;
    const opener = event.target.closest('[data-open-configuration-diff]');
    if (opener) openDialog(opener.parentElement.querySelector('[data-configuration-diff-dialog]'));
    const closer = event.target.closest('[data-close-configuration-diff]');
    if (closer) closer.closest('[data-configuration-diff-dialog]').close();
  });

  document.addEventListener('DOMContentLoaded', initializeVisibleDiffs);
  document.addEventListener('htmx:afterSwap', initializeVisibleDiffs);
  document.addEventListener('resource-details:tab-selected', initializeVisibleDiffs);
  document.addEventListener('click', event => {
    if (event.target instanceof Element && event.target.closest('[data-resource-tab="updates"]')) {
      requestAnimationFrame(initializeVisibleDiffs);
    }
  });
})();
