// Controllers: the SCUF OMEGA (omega.js) and the SCUF Envision Pro (envision.js) have their own pages. What is left here is the plain
// fallback for another controller template: lighting, sticks & vibration, analog curves and key assignment, with the same requests as the
// classic page (static/js/controller.js); every part depends on the driver's methods.
import { $, $$, esc, ui, mount, act } from '../core.js';
import { t, tName } from '../i18n.js';
import { get, post } from '../api.js';
import { store, refreshDevice } from '../app.js';
import { head } from './device.js';
import { renderAssign } from './mouse.js';
import { has, renderZoneLight, lightAvailable } from './headset.js';
import * as omega from './omega.js';
import * as envision from './envision.js';

const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);
const prof = (d) => d.DeviceProfile || {};
const AXES = ['leftStick', 'rightStick', 'leftTrigger', 'rightTrigger'];
// presets of the classic page (x = 0, 20, 40, 60, 80, 100)
const PRESETS = { linear: [0, 20, 40, 60, 80, 100], dynamic: [0, 35, 45, 55, 70, 100], exponential: [0, 5, 15, 30, 60, 100], aggressive: [0, 40, 70, 85, 95, 100] };

export function controllerSections(dev, d) {
  if (omega.isOmega(dev, d)) return omega.omegaSections(dev, d); // SCUF OMEGA: own pages
  if (envision.isEnvision(dev, d)) return envision.envisionSections(dev, d); // SCUF Envision Pro: own pages
  const p = prof(d), s = [];
  if (lightAvailable(dev, d, 'SaveControllerZoneColors')) s.push({ id: 'light', label: t('nav.light') });
  if (has(dev, 'ProcessControllerVibration') || has(dev, 'ProcessControllerEmulation')) s.push({ id: 'sticks', label: t('nav.sticks') });
  if (has(dev, 'ProcessSetControllerGraph') && Object.keys(p.AnalogData || {}).length) s.push({ id: 'curves', label: t('nav.curves') });
  if (has(dev, 'UpdateDeviceKeyAssignment') && Object.keys(d.KeyAssignment || {}).length) s.push({ id: 'keys', label: t('nav.keys') });
  return s;
}

export async function render({ dev, sec }) {
  const d = store.data[dev.serial] || {};
  if (omega.isOmega(dev, d)) return omega.render({ dev, sec });
  if (envision.isEnvision(dev, d)) return envision.render({ dev, sec });
  if (d.Connected === false) { mount(`ct-${dev.serial}-off`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1">${t('ct.offline')}</p>`); return; }
  if (sec === 'sticks') return renderSticks(dev, d);
  if (sec === 'curves') return renderCurves(dev, d);
  // the classic page hides key 1 and sends no "on release"
  if (sec === 'keys') return renderAssign(dev, d, { url: '/api/controller/updateKeyAssignment', release: false, hidden: '1', key: 'controller' });
  return renderZoneLight(dev, d, { zonesMethod: 'SaveControllerZoneColors', zonesUrl: '/api/controller/zoneColors' });
}

/* ------------------------------------------------------------ sticks & vibration ------------------------------------------------------------ */
function renderSticks(dev, d) {
  const p = prof(d);
  const modes = sorted(d.ThumbStickModes).map(([k, v]) => [k, tName('stick', v)]);
  const side = (i, L) => `<div class="card stick-card" data-side="${i}" style="display:grid;gap:10px">
      <h3>${t(i ? 'ct.right' : 'ct.left')}</h3>
      ${has(dev, 'ProcessControllerVibration') ? `<div class="field-row">${t('ct.vibration')} ${ui.slider(0, 100, +p[`${L}VibrationValue`] || 0, t('ct.vibration'), ' %', 1, 'data-vib')}</div>
      <div class="actions"><button type="button" class="btn small" data-vib-save>${t('ct.saveVibration')}</button></div>` : ''}
      ${has(dev, 'ProcessControllerEmulation') && modes.length ? `<div class="field-row">${t('ct.emulation')} ${ui.select(modes, String(p[`${L}ThumbStickMode`] ?? 0), t('ct.emulation'), 'data-emu')}</div>
      <div class="field-row">${t('ct.sensX')} ${ui.slider(5, 50, Math.min(50, Math.max(5, +p[`${L}ThumbStickSensitivityX`] || 5)), t('ct.sensX'), '', 1, 'data-sx')}</div>
      <div class="field-row">${t('ct.sensY')} ${ui.slider(5, 50, Math.min(50, Math.max(5, +p[`${L}ThumbStickSensitivityY`] || 5)), t('ct.sensY'), '', 1, 'data-sy')}</div>
      <div class="field-row">${t('ct.invertY')} ${ui.toggle(!!p[`${L}ThumbStickInvertY`], t('ct.invertY'), 'data-inv')}</div>
      <div class="actions"><button type="button" class="btn small primary" data-emu-save>${t('ct.saveStick')}</button></div>` : ''}
    </div>`;
  mount(`ct-${dev.serial}-sticks`, `
    ${head(dev)}
    <section style="grid-column:1/-1;max-width:860px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.sticks')}</h2>
      <p class="hint ports-hint">${t('ct.emulationHint')}</p>
      <div class="port-grid">${side(0, 'Left')}${side(1, 'Right')}</div>
    </section>`);
  $$('[data-side]').forEach((card) => {
    const i = +card.dataset.side;
    $('[data-vib-save]', card)?.addEventListener('click', async () => {
      if (await act(post('/api/controller/vibration', { deviceId: dev.serial, vibrationModule: i, vibrationValue: +$('[data-vib]', card).value }))) await refreshDevice(dev.serial);
    });
    $('[data-emu-save]', card)?.addEventListener('click', async () => {
      const body = { deviceId: dev.serial, emulationDevice: i, emulationMode: +$('[data-emu]', card).value, sensitivityX: +$('[data-sx]', card).value,
        sensitivityY: +$('[data-sy]', card).value, invertYAxis: $('[data-inv]', card).checked };
      if (await act(post('/api/controller/emulation', body))) await refreshDevice(dev.serial);
    });
  });
}

/* -------------------------------------------------------------- analog curves -------------------------------------------------------------- */
async function renderCurves(dev, d) {
  const p = prof(d);
  const graphs = await post('/api/controller/getGraph', { deviceId: dev.serial }).then((r) => (r.status === 1 ? r.data || {} : {})).catch(() => ({}));
  const axes = sorted(p.AnalogData);
  const pts = Object.fromEntries(axes.map(([k]) => [k, (graphs[k] || PRESETS.linear.map((y, i) => ({ x: i * 20, y }))).map((q) => ({ x: +q.x, y: +q.y }))]));
  const W = 260, H = 160, px = (x) => (x / 100) * W, py = (y) => H - (y / 100) * H;
  const svg = (k) => `<svg class="chart curve-edit" viewBox="-8 -8 ${W + 16} ${H + 16}" data-curve="${k}" role="img" aria-label="${esc(t('nav.curves'))}">
      ${[0, 25, 50, 75, 100].map((v) => `<line x1="0" x2="${W}" y1="${py(v)}" y2="${py(v)}" stroke="rgba(255,255,255,.06)"/>`).join('')}
      <path data-path fill="none" stroke="var(--accent)" stroke-width="1.6" stroke-linejoin="round"/>
      ${pts[k].map((q, i) => `<circle data-pt="${i}" r="5" fill="#1f2124" stroke="var(--accent)" stroke-width="1.5" style="cursor:${i && i < pts[k].length - 1 ? 'ns-resize' : 'default'}"/>`).join('')}
    </svg>`;
  mount(`ct-${dev.serial}-curves`, `
    ${head(dev)}
    <section style="grid-column:1/-1;max-width:980px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.curves')}</h2>
      <p class="hint ports-hint">${t('ct.curvesHint')}</p>
      <div class="port-grid" style="grid-template-columns:repeat(auto-fit,minmax(320px,1fr))">${axes.map(([k, a]) => `<div class="card" data-axis="${k}" style="display:grid;gap:10px">
        <h3>${t('ct.' + (AXES[+k] || 'axis'))}</h3>
        ${svg(k)}
        <div class="seg-row" style="display:flex;gap:6px;flex-wrap:wrap">${Object.keys(PRESETS).map((n) => `<button type="button" class="btn small" data-preset="${n}">${t('ct.preset_' + n)}</button>`).join('')}</div>
        <div class="field-row">${t('ct.deadMin')} ${ui.slider(2, 15, Math.min(15, Math.max(2, +a.DeadZoneMin || 2)), t('ct.deadMin'), '', 1, 'data-dzmin')}</div>
        <div class="field-row">${t('ct.deadMax')} ${ui.slider(2, 15, Math.min(15, Math.max(2, +a.DeadZoneMax || 2)), t('ct.deadMax'), '', 1, 'data-dzmax')}</div>
        <div class="actions"><button type="button" class="btn small primary" data-curve-save>${t('adv.save')}</button></div>
      </div>`).join('')}</div>
    </section>`);
  $$('[data-axis]').forEach((card) => {
    const k = card.dataset.axis, s = $('[data-curve]', card), list = pts[k];
    const draw = () => {
      $('[data-path]', s).setAttribute('d', list.map((q, i) => `${i ? 'L' : 'M'}${px(q.x).toFixed(1)} ${py(q.y).toFixed(1)}`).join(' '));
      $$('[data-pt]', s).forEach((c) => { const q = list[+c.dataset.pt]; c.setAttribute('cx', px(q.x)); c.setAttribute('cy', py(q.y)); });
    };
    draw();
    // inner points move vertically, first and last stay fixed (as the classic editor)
    let drag = null;
    const yOf = (e) => { const r = s.getBoundingClientRect(); const v = ((e.clientY - r.top) / r.height) * (H + 16) - 8; return Math.round(Math.max(0, Math.min(100, (1 - v / H) * 100))); };
    $$('[data-pt]', s).forEach((c) => c.addEventListener('pointerdown', (e) => { const i = +c.dataset.pt; if (!i || i === list.length - 1) return; drag = i; s.setPointerCapture(e.pointerId); }));
    s.addEventListener('pointermove', (e) => { if (drag === null) return; list[drag].y = yOf(e); draw(); });
    s.addEventListener('pointerup', () => { drag = null; });
    $$('[data-preset]', card).forEach((b) => b.addEventListener('click', () => { PRESETS[b.dataset.preset].forEach((y, i) => { if (list[i]) list[i] = { x: i * 20, y }; }); draw(); }));
    $('[data-curve-save]', card).addEventListener('click', async () => {
      const body = { deviceId: dev.serial, analogDevice: +k, curveData: list.map((q) => ({ x: q.x, y: q.y })), deadZoneMin: +$('[data-dzmin]', card).value, deadZoneMax: +$('[data-dzmax]', card).value };
      if (await act(post('/api/controller/setGraph', body))) await refreshDevice(dev.serial);
    });
  });
}
