// SCUF OMEGA pages: shared parts (header with profile switch, setting writes, the line drawing, button glyphs,
// live preview through the browser's Gamepad API).
import { $, $$, esc, act, ICON } from '../core.js';
import { t } from '../i18n.js';
import { post } from '../api.js';
import { refreshDevice } from '../app.js';
import { head } from './device.js';

export const profileOf = (d) => +d.ActiveProfile || 0;
export const at = (m, p, s) => (m?.[p] || {})[s] || null;

function connectionStatus(d) {
  if (d.IsReceiver || d.Connected !== true) return '';
  // Wired describes the driver's actual link. ModeSwitch only reports the switch position.
  const connection = t(d.Wired ? 'om.cable' : 'om.wireless');
  const platform = d.OsSwitch === 1 ? 'PS5' : d.OsSwitch === 0 ? t('om.sw.os.0') : '';
  const platformLabel = platform ? t(`om.sw.os.${d.OsSwitch}`) : '';
  return `<span class="om-connection" data-om-connection>
    <span role="img" aria-label="${esc(connection)}" title="${esc(connection)}">${d.Wired ? ICON.cable : ICON.wireless}</span>
    ${platform ? `<span title="${esc(platformLabel)}">${esc(platform)}</span>` : ''}
  </span>`;
}

// header: battery (head), connection and platform, firmware, and onboard profile switch
export function header(dev, d, withProfile = true, extra = '') {
  const n = +d.ProfileCount || 0, p = profileOf(d);
  const seg = withProfile && n > 1 ? `<span class="om-prof">${t('om.profile')} <span class="seg" role="group" aria-label="${esc(t('om.profile'))}">${Array.from({ length: n }, (_, i) => `<button type="button" data-om-prof="${i}" aria-pressed="${i === p}">${i + 1}</button>`).join('')}</span></span>` : '';
  return head(dev, `${connectionStatus(d)}${d.Firmware ? `<span>${t('dev.firmware')} ${esc(d.Firmware)}</span>` : ''}${seg}${extra}`, { profile: false });
}
export function bindHeader(dev, d, again) {
  $$('[data-om-prof]').forEach((b) => b.addEventListener('click', async () => {
    if (+b.dataset.omProf === profileOf(d)) return;
    if (await act(post('/api/ui/omega/profile', { deviceId: dev.serial, profile: +b.dataset.omProf }))) await refreshDevice(dev.serial);
    again();
  }));
}
export async function setting(dev, d, name, value, side = 0) {
  const ok = await act(post('/api/ui/omega/setting', { deviceId: dev.serial, setting: name, profile: profileOf(d), side, value }));
  if (ok) await refreshDevice(dev.serial);
  return ok;
}

/* ------------------------------------------------------------ PlayStation mode ------------------------------------------------------------ */
// With the platform switch on PlayStation the controller ignores some settings; the backend lists them in
// d.PlayStationLocked and refuses their writes. The remap page uses the mode-specific Remappable list.
export const isLocked = (d, kind) => (d.PlayStationLocked || []).includes(kind);
// short hint at the top of a section whose controls are locked
export const psNote = (d, kind, key = 'om.ps.note') => (isLocked(d, kind) ? `<p class="set-note warn om-ps">${t(key)}</p>` : '');
// disables what is marked data-lock="<kind>": a single control, or a container with everything inside it; dims its row
export function applyLocks(d, root = document) {
  $$('[data-lock]', root).forEach((el) => {
    if (!isLocked(d, el.dataset.lock)) return;
    if (el.matches('input, select, button, textarea')) { el.disabled = true; el.closest('.set')?.classList.add('om-locked'); }
    else { $$('input, select, button, textarea', el).forEach((x) => { x.disabled = true; }); el.classList.add('om-locked'); }
  });
}

/* ------------------------------------------------------------------ drawing ------------------------------------------------------------------ */
export const DX = 330;   // back view moved right (room for the labels of the front's right side)
let drawing = null;
export const loadDrawing = () => (drawing ??= fetch('/static/ui/img/omega.svg').then((r) => (r.ok ? r.text() : null)).catch(() => null));
export function placeDrawing(stage, vb, { back = true } = {}) {
  const svg = stage.querySelector('svg'); if (!svg) return null;
  svg.setAttribute('viewBox', `${vb.x} ${vb.y} ${vb.w} ${vb.h}`);
  svg.removeAttribute('role'); svg.setAttribute('aria-hidden', 'true');
  svg.querySelector('title')?.remove();   // no "SCUF OMEGA" tooltip over the drawing
  const r = svg.querySelector('#rueckseite');
  if (back) r?.setAttribute('transform', `translate(${DX} 0)`); else r?.remove();
  return svg;
}

/* --------------------------------------------------------------- button glyphs --------------------------------------------------------------- */
// only the sign of each button, no frame, drawn fine: PlayStation face symbols, d-pad chevrons, the letters of the
// shoulder buttons and S / P / G keys, the legends of G2-G4
const G = (body) => `<svg class="om-g" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.15" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;
const T = (s) => `<span class="om-gt">${s}</span>`;
const SPK = '<path d="M4.5 9.5h2.6L11 6.3v11.4l-3.9-3.2H4.5a.5.5 0 0 1-.5-.5v-4a.5.5 0 0 1 .5-.5z"/>';
const MIC = '<path d="M9.6 11.4V7.1a2.4 2.4 0 0 1 4.8 0v4.3a2.4 2.4 0 0 1-4.8 0zM6.8 11.2a5.2 5.2 0 0 0 10.4 0M12 16.4v2.8M5.5 19l13-14"/>';
const HEAD = '<path d="M5 15.5V12a7 7 0 0 1 14 0v3.5"/><rect x="4.5" y="14" width="3" height="5" rx="1"/><rect x="16.5" y="14" width="3" height="5" rx="1"/>';
export const GLYPH = {
  1: G('<path d="M14 7l-5 5 5 5"/>'), 2: G('<path d="M7 14l5-5 5 5"/>'), 3: G('<path d="M10 7l5 5-5 5"/>'), 4: G('<path d="M7 10l5 5 5-5"/>'),
  5: G('<rect x="6.5" y="6.5" width="11" height="11" rx=".4"/>'), 6: G('<path d="M12 5.8l6.4 11.2H5.6z"/>'),
  7: G('<circle cx="12" cy="12" r="6"/>'), 8: G('<path d="M6.8 6.8l10.4 10.4M17.2 6.8 6.8 17.2"/>'),
  0: T('PS'), 9: T('L1'), 10: T('L2'), 11: T('L3'), 12: T('R1'), 13: T('R2'), 14: T('R3'), 15: T('Create'), 16: T('Options'),
  // the profile button is a flat pill on the controller
  17: G('<rect x="3.5" y="8.5" width="17" height="7" rx="3.5"/><rect x="6" y="10.7" width="12" height="2.6" rx="1.3"/>'),
  18: T('S1'), 19: T('S2'), 20: T('P1'), 21: T('P2'), 22: T('P3'), 23: T('P4'), 24: T('G1'), 28: T('G5'),
  25: G(`${SPK}<path d="M14.5 12h5"/>`), 26: G(MIC), 27: G(`${SPK}<path d="M14.5 12h5M17 9.5v5"/>`),
  29: G('<rect x="4" y="7" width="16" height="10" rx="2"/><path d="M12 7v10" stroke-dasharray="1.2 1.6"/>'),
  // audio targets
  129: G(MIC), 130: G(`${SPK}<path d="M14.5 12h5M17 9.5v5"/>`), 131: G(`${SPK}<path d="M14.5 12h5"/>`),
  132: G(`${HEAD}<path d="M12 7.5v4M10 9.5h4"/>`), 133: G(`${HEAD}<path d="M10 9.5h4"/>`), 134: G(`${HEAD}<path d="M10 11.5l1.4 1.4 2.8-2.8"/>`)
};
const LABEL = { 0: 'PS', 9: 'L1', 10: 'L2', 11: 'L3', 12: 'R1', 13: 'R2', 14: 'R3', 15: 'Create', 16: 'Options', 17: 'P', 18: 'S1', 19: 'S2', 20: 'P1', 21: 'P2', 22: 'P3', 23: 'P4', 24: 'G1', 25: 'G2', 26: 'G3', 27: 'G4', 28: 'G5' };
export const btnName = (b) => (t(`om.b.${b}`) !== `om.b.${b}` ? t(`om.b.${b}`) : (LABEL[b] || String(b)));
export const targetName = (v) => (v >= 129 ? t(`om.t.${v}`) : btnName(v));

/* ---------------------------------------------------------------- live preview ---------------------------------------------------------------- */
// standard gamepad mapping -> driver button ids
const GP = { 0: 8, 1: 7, 2: 5, 3: 6, 4: 9, 5: 12, 6: 10, 7: 13, 8: 15, 9: 16, 10: 11, 11: 14, 12: 2, 13: 4, 14: 1, 15: 3, 16: 0, 17: 29 };
// the button chosen on a controller's key page stays chosen after a reload (per tab and device, like keyMem of the mouse
// pages); '' = none chosen, null = nothing remembered yet. Without storage (private window) it is forgotten.
export const ctrlKeyMem = {
  get: (serial) => { try { return sessionStorage.getItem(`ev.ctrlKey.${serial}`); } catch { return null; } },
  set: (serial, key) => { try { sessionStorage.setItem(`ev.ctrlKey.${serial}`, key ?? ''); } catch { /* private window */ } }
};

let live = null;
export function stopLive() { if (live) { cancelAnimationFrame(live.raf); clearTimeout(live.poll); live.es?.close(); live.ro?.disconnect(); if (live.vis) document.removeEventListener('visibilitychange', live.vis); live = null; } }
export const findPad = () => {
  const pads = [...(navigator.getGamepads?.() || [])].filter(Boolean);
  return pads.find((p) => /1b1c/i.test(p.id) && /3a2[89a]/i.test(p.id)) || pads.find((p) => /scuf|omega/i.test(p.id)) || null;
};
// pressed buttons light up ([data-btn] in the drawing, [data-box] labels, [data-line] lines); onFrame(gp, raw) runs
// every frame. With a serial the physical buttons come from the controller itself (/api/ui/omega/live: S1/S2, P1-P4,
// G1-G5 as themselves, independent of the assignment); with analog also the stick and trigger positions, sensor and
// output (raw.sticks, raw.triggers). Without a serial, or when that fails, everything comes from the Gamepad API.
export function startLive({ stage, svg, ro, onFrame, serial, onPress, analog = false, findPad: pad = findPad }) {   // findPad: another controller's gamepad lookup (Envision)
  stopLive();
  const self = live = { raf: 0, ro, poll: 0, es: null, mask: null, raw: null, rawAt: 0, paused: false, vis: null };
  if (serial) {
    const take = (data) => {   // a state of the controller: buttons, and with analog the stick and trigger positions
      self.mask = (data?.buttons ?? 0) >>> 0;
      if (data?.sticks) { self.raw = data; self.rawAt = performance.now(); }
    };
    const lost = () => { self.mask = null; if (performance.now() - self.rawAt > 1000) self.raw = null; };   // a short gap keeps the last values
    // 1. a stream (GET /api/ui/omega/live/stream, Server-Sent Events): the service sends every new state as soon as the
    //    controller reported it, up to 60 per second – a moving stick follows smoothly. Closed in a background tab.
    // 2. when the stream cannot be used: asking (POST /api/ui/omega/live) every 33 ms (analog) / 100 ms (buttons)
    const every = analog ? 33 : 100;
    let streamOk = typeof EventSource === 'function';
    const ask = async () => {
      if (live !== self || !stage.isConnected) return;
      if (document.hidden) { self.paused = true; return; }
      try {
        const r = await post('/api/ui/omega/live', { deviceId: serial, analog });
        if (r?.status === 1) take(r.data); else lost();
      } catch { lost(); }
      if (live !== self) return;
      if (document.hidden) { self.paused = true; return; }
      self.poll = setTimeout(ask, self.mask !== null || self.raw ? every : 3000);   // not available (receiver gone, test server): retry slowly
    };
    const open = () => {
      if (live !== self || !stage.isConnected || document.hidden) return;
      if (!streamOk) return ask();
      let got = false;
      const es = self.es = new EventSource(`/api/ui/omega/live/stream?deviceId=${encodeURIComponent(serial)}&analog=${analog ? 1 : 0}`);
      es.onmessage = (e) => { got = true; if (!stage.isConnected) return stopLive(); try { take(JSON.parse(e.data)); } catch { /* keep the last state */ } };
      es.addEventListener('off', () => { got = true; lost(); });
      es.onerror = () => {
        if (got && es.readyState !== EventSource.CLOSED) { lost(); return; }   // the browser reconnects by itself
        es.close(); if (self.es === es) self.es = null;
        if (!got) { streamOk = false; ask(); }   // the stream never worked here (old service, proxy): ask instead
        else self.poll = setTimeout(open, 1000);
      };
    };
    self.vis = () => {
      if (document.hidden) { self.es?.close(); self.es = null; self.paused = true; return; }
      if (self.paused) { self.paused = false; clearTimeout(self.poll); open(); }
    };
    document.addEventListener('visibilitychange', self.vis);
    open();
  }
  const state = $('[data-live-state]');
  const caps = svg ? [svg.querySelector('#stickkappe-links'), svg.querySelector('#stickkappe-rechts')] : [];
  const trig = svg ? { 10: svg.querySelector('#trigger-l'), 13: svg.querySelector('#trigger-r') } : {};
  let lastState = null, on = new Set();
  const frame = () => {
    if (!stage.isConnected) return stopLive();
    const gp = pad();
    const standard = gp?.mapping === 'standard' ? gp : null;
    const active = self.mask !== null || Boolean(standard);
    const status = active ? 'on' : gp ? 'raw' : 'wait';
    if (state && status !== lastState) {
      lastState = status;
      state.textContent = t(`om.live.${status}`);
      state.classList.toggle('on', active);
    }
    const now = new Set();
    if (self.mask !== null) for (let b = 0; b < 30; b++) { if (self.mask & (1 << b)) now.add(b); }
    if (standard) {
      if (self.mask === null) standard.buttons.forEach((b, i) => { if (b.pressed && GP[i] !== undefined) now.add(GP[i]); });
      const ax = standard.axes;
      caps.forEach((c, i) => c?.setAttribute('transform', `translate(${((ax[i * 2] || 0) * 16).toFixed(1)} ${((ax[i * 2 + 1] || 0) * 16).toFixed(1)})`));
      // triggers fill from the top with the pressure; the label shows the percentage
      [[10, 6], [13, 7]].forEach(([b, i]) => {
        const v = standard.buttons[i]?.value || 0;
        trig[b]?.querySelector('.trig-level')?.setAttribute('height', (v * 105).toFixed(1));
        const lv = stage.querySelector(`[data-box="${b}"] [data-live]`);
        if (lv) lv.textContent = v > 0.01 ? `${Math.round(v * 100)} %` : '';
      });
    }
    if (svg) for (const b of new Set([...on, ...now])) {
      const p = now.has(b);
      if (p === on.has(b)) continue;
      svg.querySelectorAll(`[data-btn="${b}"]`).forEach((el) => el.classList.toggle('on', p));
      stage.querySelectorAll(`[data-box="${b}"], [data-line="${b}"]`).forEach((el) => el.classList.toggle('on', p));
    }
    for (const b of now) if (!on.has(b)) onPress?.(b);
    on = now;
    onFrame?.(standard, self.raw);
    if (live === self) self.raf = requestAnimationFrame(frame);
  };
  self.raf = requestAnimationFrame(frame);
}

// percentage row: label, slider, number field (1 % steps); onInput while dragging, onCommit on release / enter
export const pctRow = (key, label, val, sub = '') => `<div class="om-row" data-row="${key}">
  <div class="om-row-l">${esc(label)}${sub ? `<small>${esc(sub)}</small>` : ''}</div>
  <input type="range" min="0" max="100" step="1" value="${val}" aria-label="${esc(label)}" data-pct="${key}">
  <input type="number" class="om-num" min="0" max="100" step="1" value="${val}" aria-label="${esc(label)}" data-pctn="${key}"></div>`;
export function bindPct(root, onInput, onCommit) {
  $$('.om-row', root).forEach((row) => {
    const r = $('[data-pct]', row), n = $('[data-pctn]', row);
    if (!r || !n) return;
    const fill = () => r.style.setProperty('--p', `${r.value}%`);
    fill();
    r.addEventListener('input', () => { n.value = r.value; fill(); onInput?.(); });
    n.addEventListener('input', () => { r.value = Math.max(0, Math.min(100, Math.round(+n.value || 0))); fill(); onInput?.(); });
    const commit = () => { n.value = r.value; onCommit(row); };
    r.addEventListener('change', commit); n.addEventListener('change', commit);
  });
}
export const pctVals = (root) => Object.fromEntries($$('[data-pct]', root).map((x) => [x.dataset.pct, +x.value]));

export const CSS_COMMON = `
  .om-page { max-width: 1320px; }
  /* PlayStation mode: locked controls are greyed out (the label stays readable), the hint sits at the top of the section */
  .set.om-locked .ctl { opacity: .45; }
  .om-locked > .set-list, .om-locked > .om-light-f { opacity: .45; }
  .om-locked select, .om-locked button, .om-locked input { cursor: default; }
  .select:disabled { cursor: default; }
  .om-connection { display: inline-flex; align-items: center; gap: 9px; color: var(--text-2); white-space: nowrap; }
  .om-connection > [role="img"] { display: inline-flex; }
  .om-connection .ico { width: 15px; height: 15px; }
  .om-prof { display: inline-flex; align-items: center; gap: 8px; }
  .om-live { margin-left: 10px; color: var(--muted); }
  .om-live.on { color: var(--ok); }
  .om-g { display: block; flex: none; overflow: visible; }
  .om-g text { font-family: var(--font); }
  .om-gt { display: inline-block; font-weight: 500; font-size: 12.5px; letter-spacing: .08em; line-height: 20px; font-feature-settings: 'tnum'; }
  .om-stage { position: relative; width: 100%; color: rgba(240, 240, 238, .7); font-family: var(--font); }
  .om-stage > svg { position: absolute; inset: 0; width: 100%; height: 100%; max-width: none; overflow: visible; }
  .om-stage .fillable { fill: transparent; }
  .om-stage .trig-level { fill: var(--accent-hi); fill-opacity: .5; pointer-events: none; }
  .om-stage .btn.on, .om-stage .btn.on * { color: #fff; }
  .om-stage .btn.on { filter: drop-shadow(0 0 6px rgba(106, 126, 240, .9)); }
  .om-stage .btn.on .fillable { fill: rgba(106, 126, 240, .35); }
  .om-stage #taste-s1, .om-stage #taste-s2 { stroke-width: 3.2; }
  .om-stage .hit { stroke: transparent; fill: none; pointer-events: none; }
  .om-stage .stick-cap { transition: transform .04s linear; }
  .om-lines { pointer-events: none; }
  .om-line { fill: none; stroke: #fff; stroke-opacity: .5; stroke-width: 1.1; vector-effect: non-scaling-stroke; stroke-linejoin: round; }
  .om-line.sel { stroke-opacity: 1; stroke-width: 1.7; }
  .om-line.on { stroke: var(--accent-hi); stroke-opacity: 1; stroke-width: 1.7; }
  .om-row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(90px, 150px) 44px; align-items: center; gap: 14px; padding: 6px 0; }
  .om-row-l { color: var(--text-2); font-size: 12.5px; line-height: 1.3; }
  .om-row-l small { display: block; color: var(--muted); font-size: 11.5px; }
  .om-row input[type=range] { width: 100%; }
  .om-num { width: 44px; height: 26px; padding: 0; box-sizing: border-box; text-align: center; background: rgba(255, 255, 255, .03); border: 1px solid var(--hairline); border-radius: 6px;
    color: var(--text); font: inherit; font-size: 12.5px; font-variant-numeric: tabular-nums; -moz-appearance: textfield; }
  .om-num::-webkit-inner-spin-button, .om-num::-webkit-outer-spin-button { -webkit-appearance: none; margin: 0; }
  .om-num:focus { outline: none; border-color: var(--accent); }
`;
