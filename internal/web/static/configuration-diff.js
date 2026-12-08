(() => {
  const scripts = new Map();
  const styles = new Map();
  let aceDiffModule;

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
    const error = container.querySelector('[data-configuration-diff-error]');
    const confirm = container.parentElement.querySelector('[data-confirm-updated-configuration]');
    try {
      const { AceDiff } = await loadEditorAssets();
      if (!container.isConnected) return;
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
      const diff = new AceDiff({
        ace,
        element: container.querySelector('[data-configuration-diff-editor]'),
        mode: 'ace/mode/text',
        theme,
        left: { content: left, mode: 'ace/mode/text', theme, editable: false, copyLinkEnabled: false },
        right: { content: right, mode: 'ace/mode/text', theme, editable: false, copyLinkEnabled: false },
        maxDiffs: 5000,
        onDiffReady: () => {
          ready = true;
          if (configured) {
            container.dataset.initialized = 'true';
            if (confirm) confirm.disabled = false;
          }
        },
      });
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
        if (confirm) confirm.disabled = false;
      }
      window.setTimeout(() => {
        if (ready || !container.isConnected) return;
        container.dataset.initialized = 'failed';
        if (error) {
          error.textContent = 'The comparison could not be initialized. Confirmation remains disabled; cancel and prepare again.';
          error.hidden = false;
        }
      }, 5000);
    } catch {
      if (confirm) confirm.disabled = true;
      container.dataset.initialized = 'failed';
      if (error) {
        error.textContent = 'The comparison could not be initialized. Confirmation remains disabled; cancel and prepare again.';
        error.hidden = false;
      }
    }
  }

  function initializeVisibleDiffs() {
    for (const container of document.querySelectorAll('[data-configuration-diff]')) {
      void initialize(container);
    }
  }

  document.addEventListener('DOMContentLoaded', initializeVisibleDiffs);
  document.addEventListener('htmx:afterSwap', initializeVisibleDiffs);
  document.addEventListener('resource-details:tab-selected', initializeVisibleDiffs);
  document.addEventListener('click', event => {
    if (event.target instanceof Element && event.target.closest('[data-resource-tab="updates"]')) {
      requestAnimationFrame(initializeVisibleDiffs);
    }
  });
})();
