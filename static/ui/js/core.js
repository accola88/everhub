// Shared building blocks of the modern UI: DOM helpers, icons, form controls, toasts.
import { t } from './i18n.js';

export const $ = (s, r = document) => r.querySelector(s);
export const $$ = (s, r = document) => [...r.querySelectorAll(s)];
export const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
export const heat = (c) => (!c || c <= 0 ? 'var(--muted)' : c < 40 ? 'var(--cool)' : c < 60 ? 'var(--warm)' : 'var(--hot)');

/* measured temperatures arrive in °C; they are shown in the unit chosen in the dashboard settings
   (like temperatureString of the classic UI). Thresholds the backend stores in °C stay in °C. */
export const units = { celsius: true };
export const tUnit = () => (units.celsius ? '°C' : '°F');
export const fmtT = (c, digits = 1) => (typeof c === 'number' && c > 0 ? (units.celsius ? c : c * 9 / 5 + 32).toFixed(digits) : '–');

/* icons (own line icons) */
const I = (d) => `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
export const ICON = {
  overview: I('<rect x="3.5" y="3.5" width="7" height="7" rx="1.5"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.5"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.5"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.5"/>'),
  keyboard: I('<rect x="2.5" y="6.5" width="19" height="11" rx="2"/><path d="M6 10h.01M9 10h.01M12 10h.01M15 10h.01M18 10h.01M7 14h10"/>'),
  mouse: I('<rect x="6.5" y="3" width="11" height="18" rx="5.5"/><path d="M12 6.5v3"/>'),
  headset: I('<path d="M4 14v-2a8 8 0 0 1 16 0v2"/><rect x="3" y="14" width="4" height="6" rx="1.5"/><rect x="17" y="14" width="4" height="6" rx="1.5"/>'),
  accessory: I('<rect x="2.5" y="6" width="19" height="12" rx="2"/><path d="M6 9h4"/>'),
  controller: I('<path d="M7 8h10a4 4 0 0 1 4 4.5l-.6 3.5a2.5 2.5 0 0 1-4.3 1.2L14.5 15h-5l-1.6 2.2A2.5 2.5 0 0 1 3.6 16L3 12.5A4 4 0 0 1 7 8z"/><path d="M8 11v3M6.5 12.5h3M16 12h.01M18 13.5h.01"/>'),
  cooling: I('<rect x="4" y="4" width="16" height="16" rx="2"/><circle cx="12" cy="12" r="4"/><path d="M12 8V4M12 20v-4M8 12H4M20 12h-4"/>'),
  memory: I('<path d="M3 8h18v8H3zM6 16v3M10 16v3M14 16v3M18 16v3M7 11h2M11 11h2M15 11h2"/>'),
  psu: I('<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="14" cy="12" r="4"/><path d="M6 9h2M6 12h2M6 15h2"/>'),
  display: I('<rect x="3" y="4" width="18" height="12" rx="1.5"/><path d="M9 20h6M12 16v4"/>'),
  dongle: I('<rect x="8" y="3" width="8" height="12" rx="1.5"/><path d="M10 15v4h4v-4M10 7h4"/>'),
  capture: I('<rect x="3" y="7.5" width="18" height="9" rx="2"/><circle cx="8" cy="12" r="1.6"/><path d="M12.5 10.5h5M12.5 13.5h5"/>'),
  generic: I('<rect x="4" y="4" width="16" height="16" rx="3"/><path d="M9 12h6"/>'),
  macro: I('<path d="M5 6h14M5 12h9M5 18h6M17 15l3 3-3 3"/>'),
  cluster: I('<circle cx="8" cy="9" r="4"/><circle cx="16" cy="9" r="4"/><circle cx="12" cy="15.5" r="4"/>'),
  rgb: I('<path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.5-.8 1.5-1.5 0-1.2-1-1.5-1-2.5s.7-1.5 1.7-1.5H17a4 4 0 0 0 4-4c0-4.4-4-8.5-9-8.5z"/><circle cx="7.5" cy="11" r="1"/><circle cx="10" cy="7" r="1"/><circle cx="15" cy="7.5" r="1"/>'),
  profile: I('<path d="M3 17l5-5 4 3 7-8"/><path d="M3 21h18"/>'),
  settings: I('<circle cx="12" cy="12" r="3"/><path d="M12 2.5v2.2M12 19.3v2.2M4.6 4.6l1.6 1.6M17.8 17.8l1.6 1.6M2.5 12h2.2M19.3 12h2.2M4.6 19.4l1.6-1.6M17.8 6.2l1.6-1.6"/>'),
  logout: I('<path d="M9 4.5H6a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h3M15 8l4 4-4 4M19 12H9"/>'),
  apps: I('<rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/><path d="M17 14v6M14 17h6"/>')
};
export const CHEV = '<svg class="chev" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1.4" aria-hidden="true"><path d="M3.5 2l3 3-3 3"/></svg>';
export const battIcon = (p) => `<span class="batt"><svg width="16" height="9" viewBox="0 0 18 10" aria-hidden="true"><rect x=".6" y=".6" width="14.8" height="8.8" rx="2" fill="none" stroke="currentColor" stroke-width="1.2"/><rect x="2.2" y="2.2" width="${(Math.max(0, Math.min(100, p)) / 100) * 11.6}" height="5.6" rx="1" fill="${p < 20 ? 'var(--hot)' : 'var(--ok)'}"/><rect x="16" y="3.4" width="1.5" height="3.2" rx=".75" fill="currentColor"/></svg>${p} %</span>`;

/* form controls; data-* attributes are used by the pages to wire behaviour */
export const ui = {
  toggle: (on, label, attrs = '') => `<label class="toggle"><input type="checkbox" ${on ? 'checked' : ''} aria-label="${esc(label)}" ${attrs}><span></span></label>`,
  select: (opts, cur, label, attrs = '') => `<select class="select" aria-label="${esc(label)}" ${attrs}>${opts.map((o) => { const [v, l] = Array.isArray(o) ? o : [o, o]; return `<option value="${esc(v)}" ${String(v) === String(cur) ? 'selected' : ''}>${esc(l)}</option>`; }).join('')}</select>`,
  slider: (min, max, val, label, unit = '', step = 1, attrs = '') => `<span class="slider-wrap"><input type="range" min="${min}" max="${max}" step="${step}" value="${val}" aria-label="${esc(label)}" ${attrs}><output data-unit="${unit}">${val}${unit}</output></span>`,
  seg: (opts, cur, label, attrs = '') => `<span class="seg" role="group" aria-label="${esc(label)}" ${attrs}>${opts.map((o) => { const [v, l] = Array.isArray(o) ? o : [o, o]; return `<button type="button" data-v="${esc(v)}" aria-pressed="${String(v) === String(cur)}">${esc(l)}</button>`; }).join('')}</span>`,
  color: (val, label, cls = '', attrs = '') => `<span class="cpick ${cls}" style="background:${esc(val)}"><input type="color" value="${esc(val)}" aria-label="${esc(label)}" ${attrs}></span>`,
  set: (label, ctl, sub = '') => `<div class="set"><div class="lbl">${label}${sub ? `<small>${sub}</small>` : ''}</div><div class="ctl">${ctl}</div></div>`,
  side: (html) => `<aside class="side"><div class="card">${html}</div></aside>`
};

/* wire generic behaviour of controls inside a container (range fill, segmented controls, tabs) */
export function wireControls(root) {
  $$('input[type=range]', root).forEach((r) => {
    const upd = () => {
      r.style.setProperty('--p', `${((r.value - r.min) / (r.max - r.min || 1)) * 100}%`);
      const o = r.parentElement.querySelector('output'); if (o && !o.dataset.manual) o.textContent = r.value + (o.dataset.unit || '');
    };
    upd(); r.addEventListener('input', upd);
  });
  $$('.seg', root).forEach((s) => s.addEventListener('click', (e) => {
    const b = e.target.closest('button'); if (!b) return;
    $$('button', s).forEach((x) => x.setAttribute('aria-pressed', x === b));
    s.dispatchEvent(new CustomEvent('segchange', { detail: b.dataset.v, bubbles: true }));
  }));
  $$('.tabs', root).forEach((tb) => tb.addEventListener('click', (e) => {
    const b = e.target.closest('button'); if (!b) return;
    $$('button', tb).forEach((x) => x.setAttribute('aria-selected', x === b));
    tb.parentElement.querySelectorAll(':scope > [data-panel]').forEach((p) => (p.hidden = p.dataset.panel !== b.dataset.tab));
    tb.dispatchEvent(new CustomEvent('tabchange', { detail: b.dataset.tab, bubbles: true }));
  }));
}

/* toast; shows the backend message */
export function toast(text, kind = 'ok') {
  if (!text) return;
  $('.toast')?.remove();
  const el = document.createElement('div');
  el.className = `toast ${kind}`; el.setAttribute('role', 'status'); el.textContent = text;
  document.body.append(el);
  setTimeout(() => el.remove(), kind === 'ok' ? 2200 : 4500);
}

// run an API action and report its result
export async function act(promise, okText) {
  try {
    const r = await promise;
    if (r && r.status === 1) { toast(okText || r.message || t('common.saved')); return true; }
    toast(r?.message || t('common.failed'), 'warn'); return false;
  } catch (e) { toast(e.message, 'error'); return false; }
}

/* page mounting: animate only when the page itself changes */
let lastKey = '';
export function mount(key, html, cls = '') {
  const fresh = key !== lastKey; lastKey = key;
  const main = $('#main');
  // a focused field of the page that is about to be replaced loses focus first: its blur handler (inline rename, ...) runs now and
  // not while the old markup is being removed ("node to be removed is no longer a child ... moved in a 'blur' event handler")
  if (main.contains(document.activeElement) && document.activeElement !== main) document.activeElement.blur();
  main.innerHTML = `<div class="page ${cls}"${fresh ? '' : ' style="animation:none"'}>${html}</div>`;
  wireControls(main);
  return main.firstElementChild;
}

/* polling that pauses in background tabs */
export function poll(fn, ms) {
  let timer = null, busy = false, stopped = false;
  const tick = async () => { if (busy || stopped) return; busy = true; try { await fn(); } catch (e) { console.warn(e); } busy = false; };
  const start = () => { if (!timer) { tick(); timer = setInterval(tick, ms); } };
  const pause = () => { clearInterval(timer); timer = null; };
  const vis = () => (document.hidden ? pause() : start());
  document.addEventListener('visibilitychange', vis);
  if (!document.hidden) start();
  return () => { stopped = true; pause(); document.removeEventListener('visibilitychange', vis); };
}

/* wrapping rows of equal items (fan strips): when they do not fit in one row, distribute them evenly
   (e.g. 6 + 6 instead of 11 + 1) */
export function balanceRows(el) {
  if (!el) return;
  const fit = () => {
    el.style.maxWidth = '';
    const items = [...el.children]; if (items.length < 2) return;
    const gap = parseFloat(getComputedStyle(el).columnGap) || 0;
    const w = Math.max(...items.map((i) => i.getBoundingClientRect().width)) + gap;
    const avail = el.parentElement.clientWidth, perRow = Math.max(1, Math.floor((avail + gap) / w));
    if (perRow >= items.length) return;
    const rows = Math.ceil(items.length / perRow), cols = Math.ceil(items.length / rows);
    el.style.maxWidth = `${cols * w - gap + 1}px`; el.style.marginInline = 'auto';
  };
  fit();
  new ResizeObserver(fit).observe(el.parentElement);
}

/* the same for auto-fill tile grids: 12 tiles with room for 5 per row become 4 + 4 + 4, 4 tiles with room
   for 3 become 2 + 2. Grids that fit in one row keep their natural column width. */
export function balanceGrid(el) {
  if (!el || el._balanced) return;
  el._balanced = true;
  const fit = () => {
    el.style.gridTemplateColumns = '';
    const n = el.children.length;
    const perRow = getComputedStyle(el).gridTemplateColumns.split(' ').filter(Boolean).length;
    if (!n || n <= perRow || perRow < 2) return;
    const rows = Math.ceil(n / perRow), cols = Math.ceil(n / rows);
    if (cols < perRow) el.style.gridTemplateColumns = `repeat(${cols}, minmax(0, 1fr))`;
  };
  fit();
  new ResizeObserver(fit).observe(el);   // stops with the element when a page re-renders
}
