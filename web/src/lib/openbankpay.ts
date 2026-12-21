export const OPENBANKPAY_PORTAL_URL = 'https://kunden.openbankpay.com/amazon/login';

// Read-only browser console snippet for kunden.openbankpay.com.
// Hooks fetch & XMLHttpRequest passively, strips auth/token fields defensively,
// never reads cookies/localStorage/passwords, and renders a small floating export pill.
export const OPENBANKPAY_CAPTURE_SNIPPET = `(() => {
  if (window.__omertaObp && window.__omertaObp.ui) {
    window.__omertaObp.ui.style.display = 'flex';
    return;
  }
  const SECRET_RE = /(token|secret|password|passwd|pin|authorization|cookie|session)/i;
  const scrub = (v, d = 0) => {
    if (d > 12 || v === null || typeof v !== 'object') return v;
    if (Array.isArray(v)) return v.map((x) => scrub(x, d + 1));
    const out = {};
    for (const [k, val] of Object.entries(v)) {
      if (SECRET_RE.test(k)) continue;
      out[k] = scrub(val, d + 1);
    }
    return out;
  };
  const state = (window.__omertaObp = {
    responses: [],
    add(url, body) {
      if (!body || typeof body !== 'object') return;
      let path = '';
      try { path = new URL(url, location.href).pathname; } catch { path = String(url || ''); }
      state.responses.push({ url: path, body: scrub(body) });
      update();
    },
  });
  const origFetch = window.fetch;
  window.fetch = async function (...args) {
    const res = await origFetch.apply(this, args);
    try {
      const ct = res.headers.get('content-type') || '';
      if (res.ok && ct.includes('json')) {
        const u = typeof args[0] === 'string' ? args[0] : (args[0] && args[0].url) || '';
        res.clone().json().then((j) => state.add(u, j)).catch(() => {});
      }
    } catch {}
    return res;
  };
  const origOpen = XMLHttpRequest.prototype.open;
  const origSend = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.open = function (m, u, ...rest) {
    this.__omertaUrl = u;
    return origOpen.call(this, m, u, ...rest);
  };
  XMLHttpRequest.prototype.send = function (...args) {
    this.addEventListener('load', () => {
      try {
        if (this.status >= 200 && this.status < 300 && typeof this.responseText === 'string') {
          const t = this.responseText.trim();
          if (t.startsWith('{') || t.startsWith('[')) state.add(this.__omertaUrl, JSON.parse(t));
        }
      } catch {}
    });
    return origSend.apply(this, args);
  };
  const payload = () => JSON.stringify({
    source: 'openbankpay-portal',
    captured_at: new Date().toISOString(),
    responses: state.responses,
  }, null, 2);
  const box = document.createElement('div');
  box.style.cssText = 'position:fixed;right:16px;bottom:16px;z-index:2147483647;display:flex;align-items:center;gap:8px;padding:10px 14px;border-radius:12px;background:#0f172a;color:#f8fafc;border:1px solid #10b981;font:600 13px/1.3 system-ui,sans-serif;box-shadow:0 10px 30px rgba(0,0,0,.35)';
  const label = document.createElement('span');
  const btnStyle = 'padding:5px 10px;border-radius:8px;border:0;cursor:pointer;font:600 12px system-ui,sans-serif;';
  const copyBtn = document.createElement('button');
  copyBtn.textContent = 'Copy JSON';
  copyBtn.style.cssText = btnStyle + 'background:#10b981;color:#052e16;';
  copyBtn.onclick = async () => {
    const text = payload();
    try { await navigator.clipboard.writeText(text); } catch {
      const ta = document.createElement('textarea'); ta.value = text;
      document.body.appendChild(ta); ta.select(); document.execCommand('copy'); ta.remove();
    }
    copyBtn.textContent = 'Copied!';
    setTimeout(() => (copyBtn.textContent = 'Copy JSON'), 1800);
  };
  const dlBtn = document.createElement('button');
  dlBtn.textContent = 'Download';
  dlBtn.style.cssText = btnStyle + 'background:#1e293b;color:#f8fafc;border:1px solid #475569;';
  dlBtn.onclick = () => {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([payload()], { type: 'application/json' }));
    a.download = 'openbankpay-capture.json';
    a.click();
  };
  const closeBtn = document.createElement('button');
  closeBtn.textContent = '×';
  closeBtn.style.cssText = btnStyle + 'background:transparent;color:#94a3b8;padding:2px 6px;';
  closeBtn.onclick = () => (box.style.display = 'none');
  const update = () => {
    label.textContent = state.responses.length
      ? 'Omerta: ' + state.responses.length + ' JSON'
      : 'Omerta bereit — Übersicht / Umsätze klicken';
  };
  box.append(label, copyBtn, dlBtn, closeBtn);
  document.body.appendChild(box);
  state.ui = box;
  update();
})();`;
