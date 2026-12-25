/**
 * Runtime kanvas mode DEBUG (sesi 10 — PRD §4.6, §7.3, §14.1).
 *
 * Berkas ini menghasilkan <script> inline yang disuntikkan ke dokumen srcdoc
 * kanvas (di posisi penanda `<!--myflow-canvas-runtime-->` dari backend) agar
 * error runtime, unhandled rejection, console.error/warn, dan highlight node
 * bekerja sepenuhnya di dalam iframe sandbox tanpa akses ke runtime Wails.
 */

/** Penanda posisi runtime di dokumen srcdoc mode DEBUG (harus sama dengan Go `previewRuntimeMarker`). */
export const CANVAS_RUNTIME_MARKER = '<!--myflow-canvas-runtime-->'

/** Sumber pesan parent → iframe (highlight). */
export const CANVAS_PARENT_SOURCE = 'myflow-parent'

/**
 * Script runtime mode DEBUG. Protokol keluar:
 *   { source:'myflow-canvas', type:'runtime-error'|'console', payload:{message, stack, level, node_key, timestamp} }
 * Protokol masuk (dari parent):
 *   { source:'myflow-parent', type:'highlight', payload:{ node_keys: string[] } }
 *
 * Pemetaan node_key: event.target ber-ID (resource error / handler DOM) →
 * document.activeElement ber-ID → elemen ber-ID dari interaksi DOM sinkron
 * terakhir (click/keydown/submit) → selain itu null (jujur, tidak menebak).
 */
export const CANVAS_RUNTIME_SCRIPT = `(function () {
  var SOURCE = 'myflow-canvas';
  var PARENT_SOURCE = 'myflow-parent';
  var OUTLINE = '2px solid #EF4444';
  var lastEventKey = null;
  var clearTimer = null;
  function send(type, payload) {
    try { parent.postMessage({ source: SOURCE, type: type, payload: payload }, '*'); } catch (e) {}
  }
  function closestId(target) {
    var el = target && target.closest ? target.closest('[data-myflow-id],[data-myflow-node]') : null;
    return el ? (el.getAttribute('data-myflow-id') || el.getAttribute('data-myflow-node') || '') : '';
  }
  function rememberEvent(target) {
    var key = closestId(target);
    if (!key) { return; }
    lastEventKey = key;
    if (clearTimer) { clearTimeout(clearTimer); }
    clearTimer = setTimeout(function () { lastEventKey = null; clearTimer = null; }, 0);
  }
  function activeElementKey() {
    try {
      var active = document.activeElement;
      if (active && active.nodeType === 1) { return closestId(active); }
    } catch (e) {}
    return '';
  }
  function resolveNodeKey(eventTarget) {
    if (eventTarget && eventTarget.nodeType === 1) {
      var fromTarget = closestId(eventTarget);
      if (fromTarget) { return fromTarget; }
    }
    var fromActive = activeElementKey();
    if (fromActive) { return fromActive; }
    if (lastEventKey) { return lastEventKey; }
    return null;
  }
  function nowIso() {
    try { return new Date().toISOString(); } catch (e) { return ''; }
  }
  function normalizeLevel(level) {
    if (level === 'warning' || level === 'warn') { return 'warning'; }
    if (level === 'info') { return 'info'; }
    return 'error';
  }
  function reportRuntime(message, stack, target, level) {
    var msg = (message === undefined || message === null) ? '' : String(message);
    if (!msg) { msg = 'Unknown error'; }
    send('runtime-error', {
      message: msg.slice(0, 2000),
      stack: stack ? String(stack).slice(0, 10000) : '',
      level: normalizeLevel(level),
      node_key: resolveNodeKey(target),
      timestamp: nowIso()
    });
  }
  window.addEventListener('error', function (ev) {
    var msg = ev && ev.message ? String(ev.message) : 'Script error';
    var stack = ev && ev.error && ev.error.stack ? String(ev.error.stack) : '';
    var target = ev && ev.target && ev.target !== window ? ev.target : null;
    reportRuntime(msg, stack, target, 'error');
  }, true);
  window.addEventListener('unhandledrejection', function (ev) {
    var reason = ev ? ev.reason : null;
    var msg = reason && reason.message ? String(reason.message) : String(reason || 'Unhandled rejection');
    var stack = reason && reason.stack ? String(reason.stack) : '';
    reportRuntime(msg, stack, null, 'error');
  });
  var origError = console.error;
  console.error = function () {
    var parts = [];
    for (var i = 0; i < arguments.length; i++) {
      var a = arguments[i];
      parts.push(a && a.message ? String(a.message) : String(a));
    }
    var errArg = arguments[0];
    var stack = errArg && errArg.stack ? String(errArg.stack) : '';
    send('console', {
      message: parts.join(' ').slice(0, 2000),
      stack: stack.slice(0, 10000),
      level: 'error',
      node_key: resolveNodeKey(null),
      timestamp: nowIso()
    });
    return origError.apply(console, arguments);
  };
  var origWarn = console.warn;
  console.warn = function () {
    var parts = [];
    for (var i = 0; i < arguments.length; i++) { parts.push(String(arguments[i])); }
    send('console', {
      message: parts.join(' ').slice(0, 2000),
      stack: '',
      level: 'warning',
      node_key: resolveNodeKey(null),
      timestamp: nowIso()
    });
    return origWarn.apply(console, arguments);
  };
  function applyHighlight(keys) {
    var wanted = {};
    for (var i = 0; i < keys.length; i++) { wanted[String(keys[i])] = true; }
    var els = document.querySelectorAll('[data-myflow-id]');
    for (var j = 0; j < els.length; j++) {
      var el = els[j];
      var key = el.getAttribute('data-myflow-id') || '';
      var marked = el.getAttribute('data-mf-error-highlight') === '1';
      if (wanted[key]) {
        if (!marked) {
          el.setAttribute('data-mf-orig-outline', el.style.outline || '');
          el.setAttribute('data-mf-orig-outline-offset', el.style.outlineOffset || '');
          el.style.outline = OUTLINE;
          el.style.outlineOffset = '2px';
          el.setAttribute('data-mf-error-highlight', '1');
        }
      } else if (marked) {
        el.style.outline = el.getAttribute('data-mf-orig-outline') || '';
        el.style.outlineOffset = el.getAttribute('data-mf-orig-outline-offset') || '';
        el.removeAttribute('data-mf-orig-outline');
        el.removeAttribute('data-mf-orig-outline-offset');
        el.removeAttribute('data-mf-error-highlight');
      }
    }
  }
  window.addEventListener('message', function (ev) {
    var data = ev && ev.data;
    if (!data || data.source !== PARENT_SOURCE || data.type !== 'highlight') { return; }
    if (ev.source !== parent) { return; }
    var payload = data.payload || {};
    var keys = payload.node_keys || data.node_keys;
    if (!keys || typeof keys.length !== 'number') { return; }
    var clean = [];
    for (var i = 0; i < keys.length && clean.length < 200; i++) {
      if (typeof keys[i] === 'string' && keys[i]) { clean.push(keys[i].slice(0, 128)); }
    }
    applyHighlight(clean);
  });
  document.addEventListener('click', function (ev) {
    rememberEvent(ev.target);
    var nav = ev.target && ev.target.closest ? ev.target.closest('a[href],[data-mf-navigate]') : null;
    if (!nav) { return; }
    var raw = String(nav.getAttribute('data-mf-navigate') || nav.getAttribute('href') || '').trim();
    if (!raw || raw === '#' || (raw.charAt(0) === '#' && raw.charAt(1) !== '/')) { return; }
    if (/^(javascript|data|vbscript):/i.test(raw)) { return; }
    ev.preventDefault();
    send('navigate', { target: raw });
  }, true);
  document.addEventListener('keydown', function (ev) { rememberEvent(ev.target); }, true);
  document.addEventListener('submit', function (ev) {
    rememberEvent(ev.target);
    var form = ev.target;
    var raw = String(form && form.getAttribute ? (form.getAttribute('data-mf-navigate') || form.getAttribute('action') || '') : '').trim();
    ev.preventDefault();
    if (!raw || raw === '#' || /^(javascript|data|vbscript):/i.test(raw)) { return; }
    send('navigate', { target: raw });
  }, true);
  send('ready', { mode: 'debug', nodes: document.querySelectorAll('[data-myflow-id]').length });
})();`

function escapeInlineScript(source: string): string {
  // Cegah urutan penutup script di dalam sumber (defensif; sumber bawaan bersih).
  return source.replace(/<\/(script)/gi, '<\\/$1')
}

/**
 * Menyuntikkan runtime DEBUG ke dokumen srcdoc: mengganti penanda runtime
 * (posisi dari backend, sebelum konten halaman), atau sebelum `</body>`, atau
 * di akhir dokumen bila tidak ada body.
 */
export function withCanvasRuntime(
  srcdoc: string,
  scriptSource: string = CANVAS_RUNTIME_SCRIPT,
): string {
  const script = `<script>\n${escapeInlineScript(scriptSource)}\n</script>`
  if (srcdoc.includes(CANVAS_RUNTIME_MARKER)) {
    // Gunakan replacer fungsi agar karakter `$` di script tidak ditafsirkan.
    return srcdoc.replace(CANVAS_RUNTIME_MARKER, () => script)
  }
  const lower = srcdoc.toLowerCase()
  const bodyClose = lower.lastIndexOf('</body>')
  if (bodyClose >= 0) {
    return srcdoc.slice(0, bodyClose) + script + srcdoc.slice(bodyClose)
  }
  return srcdoc + script
}

/** Membersihkan daftar node_key untuk pesan highlight (unik, terbatas). */
export function sanitizeHighlightKeys(input: unknown): string[] {
  if (!Array.isArray(input)) return []
  const out: string[] = []
  for (const raw of input) {
    if (out.length >= 200) break
    if (typeof raw !== 'string') continue
    const key = raw.trim().slice(0, 128)
    if (key) out.push(key)
  }
  return out
}

/**
 * Mengirim pesan highlight ke window iframe sandbox (parent → iframe).
 * Mengembalikan false bila iframe belum siap.
 */
export function postCanvasHighlight(
  frameWindow: Window | null | undefined,
  nodeKeys: readonly string[],
): boolean {
  if (!frameWindow || typeof frameWindow.postMessage !== 'function') return false
  try {
    const keys = sanitizeHighlightKeys([...nodeKeys])
    frameWindow.postMessage(
      {
        source: CANVAS_PARENT_SOURCE,
        type: 'highlight',
        node_keys: keys,
        payload: { node_keys: keys },
      },
      '*',
    )
    return true
  } catch {
    return false
  }
}
