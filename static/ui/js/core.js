// Shared building blocks of the modern UI: DOM helpers, icons, form controls, toasts.
import { t } from './i18n.js';

export const $ = (s, r = document) => r.querySelector(s);
export const $$ = (s, r = document) => [...r.querySelectorAll(s)];
export const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
// Display thresholds in °C for the cooling and PSU readings.
export const HEAT = { liquid: [35, 45], psu: [60, 80], air: [40, 50] };
// what a channel's temperature measures: the coolant of an AIO / pump / water block, the PSU, or air (fan probes, sensors)
export const chanHeatKind = (c) => (c?.MainPSU || c?.IsPSU ? 'psu'
  : c?.AIO || c?.IsCpuBlock || c?.IsGpuBlock || /pump|xd5|xc7|xg7|h1\d\di|elite|titan|aio|liquid|coolant/i.test(`${c?.name || ''} ${c?.description || ''}`) ? 'liquid' : 'air');
export const heat = (c, kind = 'air') => {
  const [warm, hot] = HEAT[kind] || HEAT.air;
  return !c || c <= 0 ? 'var(--muted)' : c < warm ? 'var(--cool)' : c < hot ? 'var(--warm)' : 'var(--hot)';
};

// Readings with sensor limits use the reported operating and critical levels.
// When there is only one limit, amber indicates the last 10 °C of headroom.
export function measuredHeat(c, limits) {
  if (!Number.isFinite(c) || c <= 0 || !limits) return 'var(--muted)';
  const { max, critical, headroom } = limits;
  if (Number.isFinite(headroom)) {
    return headroom <= 0 ? 'var(--hot)' : headroom <= 10 ? 'var(--warm)' : 'var(--cool)';
  }
  const upper = (v) => Number.isFinite(v) && v > 0 && v <= 200;
  const hot = upper(critical) ? critical : max;
  if (!upper(hot)) return 'var(--muted)';
  const warm = upper(max) && max < hot ? max : hot - 10;
  return c >= hot ? 'var(--hot)' : c >= warm ? 'var(--warm)' : 'var(--cool)';
}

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
  cable: I('<rect x="8" y="7" width="8" height="8" rx="2"/><path d="M10 7V3h4v4m-2 8v3a3 3 0 0 1-3 3H5"/>'),
  wireless: I('<path d="M3 9a14 14 0 0 1 18 0M6 12.5a9.5 9.5 0 0 1 12 0M9 16a5 5 0 0 1 6 0"/><circle cx="12" cy="19.5" r=".7" fill="currentColor"/>'),
  // receiver / dongle: a small USB stick (plug with two contacts on top, body below)
  dongle: I('<rect x="7.5" y="9" width="9" height="12" rx="2"/><path d="M9.5 9V3.5h5V9"/><path d="M11 5.5h.01M13 5.5h.01"/><path d="M10.5 13h3"/>'),
  // GitHub mark: the path of upstream's static/img/icons/icon-github.svg, filled in the text colour
  github: `<svg class="ico" viewBox="161 149 1718 1697" fill="currentColor" fill-rule="evenodd" aria-hidden="true"><path d="M 723.895 1795.1C 703.956 1787.44 687.648 1780.99 668.137 1772.17C 459.756 1679.34 297.018 1507.22 216.007 1293.97C 136.985 1086.93 144.363 856.836 236.486 655.283C 330.198 447.998 502.313 286.353 715.064 205.818C 930.285 123.492 1169.69 131.948 1378.57 229.253C 1585.6 325.354 1746.57 498.992 1826.73 712.707C 1904.38 919.476 1895.35 1148.82 1801.69 1348.85C 1710.7 1547.12 1524.46 1718.48 1320.21 1794.34C 1154.58 1854.01 974.887 1862.76 804.242 1819.48C 773.802 1812 752.912 1804.23 723.895 1795.1Z M 549.894 438.259C 566.101 441.128 582.684 443.868 598.625 447.872C 668.781 465.446 733.989 498.832 789.261 545.477C 938.219 497.891 1107.76 499.619 1256.96 545.375C 1332.63 482.272 1399.62 454.66 1496 438.441C 1506.65 465.45 1518.82 511.944 1518.76 541.147C 1520.15 554.785 1520.96 580.033 1518.95 593.482C 1519.67 617.696 1510.12 653.796 1503.56 677.531C 1517.9 694.252 1532.94 712.416 1544.12 731.42C 1627.71 873.519 1616.73 1079.24 1508.27 1205.57C 1432.77 1293.52 1324.7 1330.06 1212.15 1338.26C 1204.66 1338.81 1196.81 1339.42 1189.31 1340.24C 1223.16 1369.71 1237.54 1399.41 1240.68 1444.3C 1240.95 1448.04 1241.06 1451.78 1240.99 1455.53C 1242.37 1477.94 1241.74 1499.5 1241.99 1521.81C 1242.47 1563.37 1241.36 1605.68 1242 1647.15C 1242.34 1690.36 1241.28 1734.9 1274.15 1767.27C 1292.8 1785.62 1300.88 1783.98 1320.21 1794.34C 1154.58 1854.01 974.887 1862.76 804.242 1819.48C 773.802 1812 752.912 1804.23 723.895 1795.1C 740.788 1789.79 758.646 1779.25 771.424 1766.95C 806.998 1732.71 803.608 1679.1 803.441 1633.29C 803.256 1608.29 803.225 1583.28 803.348 1558.28C 781.852 1563.4 761.933 1564.92 740.216 1566.08C 638.798 1571.5 535.424 1534.71 487.519 1439.04C 467.797 1399.66 448.056 1354.23 411.831 1326.89C 392.65 1312.42 349.463 1296.06 368.385 1264.87C 379.538 1246.19 407.904 1257.85 423.989 1263.41C 479.475 1283.78 516.005 1330.78 545.994 1379.29C 557.89 1398.53 571.511 1417.79 588.51 1432.24C 649.104 1483.72 730.019 1470.63 801.941 1458.43C 804.479 1407.59 814.348 1371.94 856.584 1339.47C 746.803 1333.91 634.777 1308.35 554.717 1228.19C 495.244 1168.65 463.186 1090.61 451.367 1007.99C 449.34 993.826 447.235 974.972 447.159 960.79C 445.981 945.387 446.322 935.014 447.166 919.793C 446.681 910.274 449.833 885.774 451.314 875.704C 463.404 793.488 491.027 741.081 542.263 678.085C 520.765 596.853 517.189 517.606 549.894 438.259Z"/></svg>`,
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
// battery level as a traffic light: green from 50 %, yellow from 20 %, red below
export const battLevel = (p) => (p >= 50 ? 'ok' : p >= 20 ? 'mid' : 'low');
export const battColor = (p) => `var(--${{ ok: 'ok', mid: 'warm', low: 'hot' }[battLevel(p)]})`;
export const battText = (p) => `<span class="batt-pct lvl-${battLevel(p)}">${p} %</span>`;
export const battIcon = (p) => `<span class="batt"><svg width="16" height="9" viewBox="0 0 18 10" aria-hidden="true"><rect x=".6" y=".6" width="14.8" height="8.8" rx="2" fill="none" stroke="currentColor" stroke-width="1.2"/><rect x="2.2" y="2.2" width="${(Math.max(0, Math.min(100, p)) / 100) * 11.6}" height="5.6" rx="1" fill="${battColor(p)}"/><rect x="16" y="3.4" width="1.5" height="3.2" rx=".75" fill="currentColor"/></svg>${battText(p)}</span>`;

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
