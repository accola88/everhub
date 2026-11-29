// SCUF Envision Pro (drivers scufenvisionproW / WU / V2W / V2WU, template scufenvisionproW.html): own pages after the model of the
// SCUF OMEGA pages. Writes go to upstream's classic /api/controller/* requests (what the classic page sends); every control appears
// only when the driver has the field or method. The drawing is the PLACEHOLDER from envision-common.js until the Envision has its own.
// Live preview: the browser's Gamepad API (the Envision has no EverHub live stream).
import { $, $$, esc, ui, mount, act, toast } from '../core.js';
import { t, fxName, sortFx, tName } from '../i18n.js';
import { api, post, hexToRgb, rgbToHex } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { head } from './device.js';
import { tbSec, DI } from './keyboard.js';
import { runEffect } from '../effects.js';
import { lightAvailable } from './headset.js';
import { placeDrawing, startLive, stopLive, CSS_COMMON } from './omega-common.js';
import { isEnvision, has, prof, sorted, factoryBody, isChanged, GLY, drawingOf, loadSvg, keyRows, loadLists, envisionPad,
  assignText, assignSign, route, CSS_KEYS, CSS_FOOT, footHtml } from './envision-common.js';

export { isEnvision };

export function envisionSections(dev, d) {
  const p = prof(d), s = [];
  if (lightAvailable(dev, d, 'SaveControllerZoneColors')) s.push({ id: 'light', label: t('nav.light') });
  if (has(dev, 'UpdateDeviceKeyAssignment') && Object.keys(d.KeyAssignment || {}).length) s.push({ id: 'keys', label: t('nav.keys') });
  if (has(dev, 'ProcessControllerEmulation') || (has(dev, 'ProcessSetControllerGraph') && Object.keys(p.AnalogData || {}).length)) s.push({ id: 'sticks', label: t('om.nav.sticks') });
  // "Gerät" (added by the app for every device): battery, firmware, sleep timer, vibration
  return s;
}

let cur = { dev: null, sec: null };
const again = () => render({ ...cur, keep: true });
const stops = [];   // cleanup of the open page (timers, animations)

export async function render({ dev, sec, keep = false }) {
  const d = store.data[dev.serial] || {};
  stopLive(); stops.splice(0).forEach((f) => f());
  cur = { dev, sec };
  if (d.Connected === false) { mount(`env-${dev.serial}-off`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1">${t('ct.offline')}</p>`); return; }
  const ctx = { dev, d, again, keep, onStop: (f) => stops.push(f) };
  if (sec === 'light') return renderLight(ctx);
  if (sec === 'sticks') return (await import('./envision-sticks.js')).renderSticks(ctx);
  if (sec === 'device') return (await import('./envision-sys.js')).renderSystem(ctx);
  return renderKeys(ctx);
}

/* ------------------------------------------------------------- key assignment ------------------------------------------------------------- */
let sel = null;   // chosen key: id of the drawing's button, or "x<mask>" for a key without a place on the drawing
const TYPES_HOLD = new Set([1, 3, 4, 8, 9]);   // types that can be held while the button is held

async function renderKeys({ dev, d, again }) {
  const spec = drawingOf(dev, d), K = spec.keys, vb = K.vb;
  const [svgText, lists] = await Promise.all([loadSvg(spec.url), loadLists(d)]);
  const rows = keyRows(d, spec), byK = Object.fromEntries(rows.map((r) => [r.k, r]));
  if (sel !== null && !byK[sel]) sel = null;
  const pos = (x, y) => `left:${((x - vb.x) / vb.w) * 100}%;top:${((y - vb.y) / vb.h) * 100}%`;
  const tipOf = (r) => `${r.name}: ${assignText(r.a, lists)}`;
  const signOf = (r) => GLY[r.id] || esc(r.name);
  // labels: only the sign; a changed button shows its new function next to it
  const label = (r, x, y, s, cls = '') => {
    const txt = isChanged(r.bit, r.a) ? assignText(r.a, lists) : '';
    const dash = '<span class="om-dash">–</span>';
    return `<button type="button" class="om-lab s-${s} ${txt ? 'changed' : ''} ${cls}" data-box="${r.k}" ${x === null ? '' : `style="${pos(x, y)}"`}
      title="${esc(tipOf(r))}" aria-label="${esc(tipOf(r))}"><span class="om-lab-g">${signOf(r)}</span><span class="om-lab-t">${r.id === 10 || r.id === 13 ? '<span data-live></span>' : ''}${txt ? `<span class="om-as">${s === 'r' ? dash : ''}${esc(txt)}${s === 'l' ? dash : ''}</span>` : ''}</span></button>`;
  };
  const dp = K.dpad, dpRows = rows.filter((r) => r.placed && dp && r.id in dp.rows);
  const callRows = rows.filter((r) => r.placed && K.call[r.id]);
  const labels = callRows.map((r) => label(r, K.call[r.id].l[0], K.call[r.id].l[1], K.call[r.id].s)).join('')
    + dpRows.map((r) => label(r, dp.x - 14, dp.rows[r.id], 'l')).join('');
  const lines = callRows.map((r) => `<polyline class="om-line" data-line="${r.k}" points="${route(K.call[r.id])}"/>`).join('')
    + (dpRows.length ? `<polyline class="om-line" points="${dp.a.join(',')} ${dp.x},${dp.a[1]}"/><polyline class="om-line" points="${dp.x},${Math.min(...dpRows.map((r) => dp.rows[r.id]))} ${dp.x},${Math.max(...dpRows.map((r) => dp.rows[r.id]))}"/>
      ${dpRows.map((r) => `<polyline class="om-line" data-line="${r.k}" points="${dp.x},${dp.rows[r.id]} ${dp.x - 14},${dp.rows[r.id]}"/>`).join('')}` : '');
  const extras = rows.filter((r) => !r.placed);

  mount(`env-${dev.serial}-keys`, `
    ${head(dev)}
    <div class="hero om-hero">
      <div class="om-stage om-keys" data-stage style="aspect-ratio:${vb.w} / ${vb.h}">${svgText || ''}${labels}</div>
      ${extras.length ? `<div class="env-extra">${extras.map((r) => label(r, null, null, 'r')).join('')}</div>` : ''}
      <span class="hint">${t('om.hint')}${spec.placeholder ? ` ${t('env.placeholder')}` : ''} <span class="om-live" data-live-state>${t('om.live.wait')}</span></span>
    </div>
    <div data-tb class="om-tb"></div>
    <style>${CSS_COMMON}${CSS_KEYS}</style>`, 'wide kb-page om-page');

  const hero = $('.om-hero'), stage = $('[data-stage]'), svg = placeDrawing(stage, vb);
  if (svg) { spec.prepare?.(svg); svg.insertAdjacentHTML('beforeend', `<g class="om-lines">${lines}</g>`); }
  const assignable = new Set(rows.map((r) => r.k));
  const send = async (row, body, okText = t('keys.saved')) => {
    if (await act(post('/api/controller/updateKeyAssignment', { deviceId: dev.serial, keyIndex: +row.mask, ...body }), okText)) await refreshDevice(dev.serial);
    again();
  };
  const reset = (row) => send(row, factoryBody(row.bit), t('keys.resetDone'));

  // the dock below, in the line of the keyboard pages: button | function (standard / type / value / hold) | reset, save
  const typeOpts = sorted(d.KeyAssignmentTypes).map(([id, n]) => [id, tName('at', n)]);
  const valueSel = (type, val) => {
    const vals = [...(lists[type] || [])];
    return vals.length ? ui.select(vals, val, t('keys.value'), 'data-a-value') : '';
  };
  const toolbar = () => {
    const box = $('[data-tb]'); if (!box) return;
    const r = sel !== null ? byK[sel] : null, a = r?.a, changed = !!r && isChanged(r.bit, a);
    // what the controls show: the assignment, or the factory function when the key has none of its own
    const fb = factoryBody(r?.bit), shown = a && !a.default ? { type: a.actionType, cmd: a.actionCommand, hold: a.actionHold }
      : changed ? { type: 0, cmd: 0, hold: false } : { type: fb.keyAssignmentType, cmd: fb.keyAssignmentValue, hold: fb.pressAndHold };
    const chips = rows.filter((x) => isChanged(x.bit, x.a)).map((x) => `<span class="kb-chip om-chip ${x.k === sel ? 'sel' : ''}"><button type="button" class="kb-chip-main" data-edit="${x.k}" title="${esc(`${x.name} – ${assignText(x.a, lists)}`)}" aria-label="${esc(`${x.name} – ${assignText(x.a, lists)}`)}"><b>${signOf(x)}</b><span class="om-dash">–</span><span class="om-cs">${assignSign(x.a, lists)}</span></button>
      <button type="button" class="kb-chip-x" data-chip-reset="${x.k}" aria-label="${esc(t('keys.reset'))}: ${esc(x.name)}" title="${esc(t('keys.reset'))}">×</button></span>`);
    box.innerHTML = `
      <section class="kb-toolbar" aria-label="${esc(t('nav.keys'))}">
        <div class="kd-sec" role="group"><div class="kd-row"><kbd class="kd-kbd om-kbd">${r ? signOf(r) : '–'}</kbd></div></div>
        ${tbSec(DI.func, t('keys.function'), `<label class="kd-inline" title="${esc(t('keys.default'))}">${ui.toggle(!changed, t('keys.default'), 'data-a-default')}<span>${t('keys.std')}</span></label>
          <span class="kd-assign" data-a-assign>${ui.select(typeOpts, shown.type, t('keys.action'), 'data-a-type')}<span data-a-val>${valueSel(shown.type, shown.cmd)}</span>
            <span class="env-hold" data-a-holdrow ${TYPES_HOLD.has(+shown.type) ? '' : 'hidden'}>${ui.toggle(!!shown.hold, t('keys.hold'), 'data-a-hold')}<span>${t('keys.hold')}</span></span></span>`)}
        <div class="kd-sec kd-end" role="group" aria-label="${esc(t('keys.save'))}"><div class="kd-row">
          <button type="button" class="btn kd-icon" data-a-reset aria-label="${esc(t('keys.reset'))}" title="${esc(t('keys.reset'))}">${DI.reset}</button>
          <button type="button" class="btn primary kd-icon" data-a-save aria-label="${esc(t('keys.save'))}" title="${esc(t('keys.save'))}">${DI.save}</button>
        </div></div>
      </section>
      ${chips.length ? `<div class="kb-chips" aria-label="${esc(t('keys.changed'))}"><span class="kd-chips-label">${t('keys.changed')}</span>${chips.join('')}</div>` : ''}`;
    const defT = $('[data-a-default]', box), assignBox = $('[data-a-assign]', box), holdRow = $('[data-a-holdrow]', box);
    const syncDef = () => { assignBox.classList.toggle('is-off', defT.checked); assignBox.inert = defT.checked; };
    defT.addEventListener('change', syncDef); syncDef();
    $('[data-a-type]', box).addEventListener('change', (e) => {
      const ty = +e.target.value, first = [...(lists[ty] || [])][0];
      $('[data-a-val]', box).innerHTML = valueSel(ty, first?.[0]);
      holdRow.hidden = !TYPES_HOLD.has(ty);
    });
    $('[data-a-save]', box).addEventListener('click', () => {
      if (!r) return;
      if (defT.checked) return reset(r);
      const type = +$('[data-a-type]', box).value, hold = !!$('[data-a-hold]', box)?.checked && TYPES_HOLD.has(type);
      // the same rules the backend enforces (requests.ProcessChangeKeyAssignment), told before sending
      if (type === 10 && hold) return toast(t('mouse.ruleMacroHold'), 'warn');
      if (type === 8 && !hold) return toast(t('mouse.ruleSniperHold'), 'warn');
      send(r, { enabled: false, pressAndHold: hold, keyAssignmentType: type, keyAssignmentValue: +($('[data-a-value]', box)?.value ?? 0) || 0 });
    });
    $('[data-a-reset]', box).addEventListener('click', () => { if (r) reset(r); });
    $$('[data-edit]', box).forEach((c) => c.addEventListener('click', () => select(c.dataset.edit, false)));
    $$('[data-chip-reset]', box).forEach((c) => c.addEventListener('click', () => reset(byK[c.dataset.chipReset])));
    // no button chosen: function, reset and save wait for one
    if (sel === null) $$('.kb-toolbar .kd-sec', box).forEach((s, i) => { if (i > 0) { s.inert = true; s.classList.add('is-off'); } });
  };
  // choose a button: by clicking it or its sign, or by pressing it on the controller
  const select = (k, toggle = true) => {
    if (k !== null && !assignable.has(k)) return;
    if (toggle && k === sel) k = null;
    sel = k;
    $$('.sel', hero).forEach((el) => el.classList.remove('sel'));
    if (k !== null) $$(`[data-btn="${k}"], [data-box="${k}"], [data-line="${k}"]`, hero).forEach((el) => el.classList.add('sel'));
    toolbar();
  };
  // buttons of the drawing without a key of the Envision stay as they are, greyed
  if (svg) svg.querySelectorAll('.btn').forEach((el) => { const k = el.dataset.btn; if (!assignable.has(k)) el.classList.add('fixed'); else el.addEventListener('click', () => select(k)); });
  $$('[data-box]').forEach((el) => el.addEventListener('click', () => select(el.dataset.box)));
  select(sel, false);
  startLive({ stage, svg, findPad: envisionPad, onPress: (b) => { if (String(b) !== sel && assignable.has(String(b))) select(String(b), false); } });
}

/* ---------------------------------------------------------------- lighting ---------------------------------------------------------------- */
// the effects of the driver; "controller" = the colours of the zones are the ones set below ("Own colours")
const fxLabel = (m) => (m === 'controller' ? t('mouse.custom') : fxName(m));
let zdraft = null;   // zone colours being edited: { serial, base (the saved colours it started from), zones: { zone: "#rrggbb" } }

async function renderLight({ dev, d, again, onStop }) {
  const spec = drawingOf(dev, d), p = prof(d);
  const canFx = has(dev, 'UpdateRgbProfile') && Array.isArray(d.RGBModes) && d.RGBModes.length;
  const effect = p.RGBProfile || '';
  const zones = sorted(p.ZoneColors), canZones = has(dev, 'SaveControllerZoneColors') && zones.length;
  const bright = typeof p.BrightnessSlider === 'number' && has(dev, 'ChangeDeviceBrightnessValue');
  const [svgText, profiles] = await Promise.all([loadSvg(spec.url), canFx ? api.rgbProfiles(dev.serial).then((r) => r.profiles || {}).catch(() => ({})) : {}]);
  const saved = Object.fromEntries(zones.map(([k, z]) => [k, rgbToHex(z.Color)]));
  if (!zdraft || zdraft.serial !== dev.serial || JSON.stringify(zdraft.base) !== JSON.stringify(saved)) zdraft = { serial: dev.serial, base: saved, zones: { ...saved } };   // another profile or a save: start again
  const zs = zdraft.zones, dirty = zones.some(([k]) => (zs[k] ?? saved[k]) !== saved[k]);
  const fxOpts = canFx ? sortFx(d.RGBModes.map((m) => [m, fxLabel(m)])) : [];
  const own = effect === 'controller';
  const rows = [
    canFx ? ui.set(t('light.effect'), ui.select(fxOpts.some(([v]) => v === effect) ? fxOpts : [[effect, fxLabel(effect)], ...fxOpts], effect, t('light.effect'), 'data-l-fx')) : '',
    ...(canZones && (own || !canFx) ? zones.map(([k, z]) => ui.set(esc(tName('zone', z.Name || `#${+k + 1}`)), ui.color(zs[k] ?? saved[k], tName('zone', z.Name || k), '', `data-zcol="${k}"`))) : []),
    bright ? ui.set(t('light.brightness'), ui.slider(0, 100, p.BrightnessSlider, t('light.brightness'), ' %', 1, 'data-l-bright')) : ''
  ];
  mount(`env-${dev.serial}-light`, `
    ${head(dev)}
    <div class="hero"><div class="om-stage om-front" data-stage style="aspect-ratio:${spec.front.w} / ${spec.front.h}">${svgText || ''}</div></div>
    <section class="om-light">
      <h2 class="section-title">${t('nav.light')}</h2>
      <div class="set-list">${rows.join('')}</div>
      ${canFx && canZones && !own ? `<p class="set-note">${t('hs.zonesHint')}</p>` : ''}
      ${canZones && (own || !canFx) ? footHtml(dirty) : ''}
    </section>
    <style>${CSS_COMMON}${CSS_FOOT}${CSS_LIGHT}</style>`, 'wide om-page');
  const stage = $('[data-stage]'), svg = placeDrawing(stage, spec.front, { back: false });
  if (svg) spec.prepare?.(svg);
  const leds = svg ? $$('.led', svg) : [];

  $('[data-l-fx]')?.addEventListener('change', async (e) => { if (await act(api.setColor(dev.serial, 0, e.target.value))) { await refreshDevice(dev.serial); rerenderNav(); } again(); });
  let bt = null;
  $('[data-l-bright]')?.addEventListener('input', (e) => { clearTimeout(bt); bt = setTimeout(() => act(api.setBrightness(dev.serial, +e.target.value)), 300); });
  onStop(() => clearTimeout(bt));
  $$('[data-zcol]').forEach((c) => {
    c.addEventListener('input', () => { zs[c.dataset.zcol] = c.value; c.parentElement.style.background = c.value; paintOwn(); });
    c.addEventListener('change', () => again());
  });
  $('[data-f-reset]')?.addEventListener('click', () => { zdraft = null; again(); });
  $('[data-f-save]')?.addEventListener('click', async () => {
    const colorZones = Object.fromEntries(zones.map(([k]) => { const c = hexToRgb(zs[k] ?? saved[k]); return [k, { red: c.red, green: c.green, blue: c.blue }]; }));
    if (await act(post('/api/controller/zoneColors', { deviceId: dev.serial, colorZones }))) { await refreshDevice(dev.serial); zdraft = null; }
    again();
  });

  // preview on the drawing's lights: the zone colours for "Own colours", the effect of the backend (fxengine) for the others
  const zoneHex = (i) => zs[zones[i % (zones.length || 1)]?.[0]] ?? saved[zones[i % (zones.length || 1)]?.[0]] ?? '#000000';
  const paint = (el, c) => { el.classList.toggle('lit', !!c); el.style.color = c || ''; };
  function paintOwn() { leds.forEach((el, i) => paint(el, zoneHex(i))); }
  if (own || !canFx) paintOwn();
  else if (effect === 'off') leds.forEach((el) => paint(el, null));
  else if (leds.length) {
    runEffect(stage, '.led', () => ({ id: effect, profile: profiles[effect] }), paint, { ledOf: (el) => ({ group: 'zones', index: leds.indexOf(el), n: leds.length }) });
  }
}

const CSS_LIGHT = `
  .om-front { max-width: 560px; margin: 0 auto; overflow: hidden; }
  .om-front > svg { overflow: hidden; }
  .om-front .led { transition: color .08s linear; }
  .om-front .led.lit { filter: drop-shadow(0 0 3px currentColor); }
  .om-front .led:not(.lit) { color: rgba(240, 240, 238, .28); }
  .om-front text.led { fill: currentColor; }
  .om-front .strip { stroke-width: 3.2; }
  .om-light { grid-column: 1 / -1; max-width: 640px; width: 100%; margin: 12px auto 0; }
  .om-light .set-note { padding: 12px 14px 0; }
`;
