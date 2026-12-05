// SCUF Envision Pro (drivers scufenvisionproW / WU / V2W / V2WU, template scufenvisionproW.html): own pages after the model of the
// SCUF OMEGA pages. Writes go to upstream's classic /api/controller/* requests (what the classic page sends); every control appears
// only when the driver has the field or method. Lighting uses the Envision drawing.
// Live preview: the browser's Gamepad API (the Envision has no EverHub live stream).
import { $, $$, esc, ui, mount, act, toast, wireControls } from '../core.js';
import { t, fxName, sortFx, tName } from '../i18n.js';
import { api, post, hexToRgb, rgbToHex } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { tbSec, DI } from './keyboard.js';
import { runEffect, effectCard, bindEffectCard } from '../effects.js';
import { head } from './device.js';
import { lightAvailable } from './headset.js';
import { startLive, stopLive, ctrlKeyMem, CSS_COMMON } from './omega-common.js';
import { croppedDrawing, drawingSvg, lightDrawing } from './device-art.js';
import { bindDrawingButtons } from './device-buttons.js';
import { viewSwitchHtml, bindRgbViewSwitch, bindViewSwitch, isStudioView, viewPicker, viewDetails } from './view-style.js';
import { isEnvision, has, prof, sorted, factoryBody, isChanged, GLY, ENVISION_KEYS, ENVISION_FRONT, keyRows, keyCallouts, loadLists, envisionPad,
  assignText, assignSign, valuesFor, CSS_KEYS, CSS_FOOT, footHtml } from './envision-common.js';
import { renderStudio } from './envision-studio.js';
import { renderSystem } from './envision-sys.js';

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

export async function render({ dev, sec, keep = false }) {
  const d = store.data[dev.serial] || {};
  stopLive();
  cur = { dev, sec };
  if (d.Connected === false) { mount(`env-${dev.serial}-off`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1">${t('ct.offline')}</p>`); return; }
  const ctx = { dev, d, again, keep };
  if (sec === 'light') return renderLight(ctx);
  if (sec === 'sticks') return (await import('./envision-sticks.js')).renderSticks(ctx);
  if (sec === 'device') return renderSystem(ctx);
  return renderKeys(ctx);
}

/* ------------------------------------------------------------- key assignment ------------------------------------------------------------- */
let sel = null;   // chosen key: id of the drawing's button, or "x<mask>" for a key without a place on the drawing
const TYPES_HOLD = new Set([1, 3, 4, 8, 9]);   // types that can be held while the button is held

async function renderKeys({ dev, d, again }) {
  const hash = location.hash;
  const studio = isStudioView();
  const [svgText, lists, caps] = await Promise.all([drawingSvg('scuf-envision'), loadLists(d), studio ? valuesFor(3, { raw: true }) : []]);
  if (location.hash !== hash) return;
  const rows = keyRows(d), byK = Object.fromEntries(rows.map((row) => [row.k, row]));
  const mem = ctrlKeyMem.get(dev.serial);
  if (mem !== null) sel = mem === '' ? null : mem;
  if (sel !== null && !byK[sel]) sel = null;
  const tipOf = (r) => `${r.name} · ${assignText(r.a, lists)}`;
  const signOf = (r) => GLY[r.id] || esc(r.name);
  const { labels, lines } = keyCallouts(rows, lists, Boolean(svgText));

  mount(`env-${dev.serial}-keys`, `
    ${head(dev, '', { end: viewSwitchHtml() })}
    <div class="hero om-hero">
      <div class="om-stage env-key-stage" data-stage data-art="scuf-envision">
        ${svgText ? croppedDrawing(svgText, ENVISION_KEYS.join(' ')) : ''}
        <div class="env-key-labels">${labels}</div>
      </div>
      <span class="hint">${t('om.hint')} <span class="om-live" data-live-state>${t('om.live.wait')}</span></span>
    </div>
    <div data-tb class="om-tb"></div>
    <style>${CSS_COMMON}${CSS_KEYS}</style>`, 'wide kb-page om-page');

  bindViewSwitch(again);
  const hero = $('.om-hero'), stage = $('[data-stage]'), svg = stage.querySelector('svg');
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
    // "Studio": the categories under the drawing, only the functions the driver carries out (envision-studio.js)
    if (studio) return renderStudio({ box, d, r: sel !== null ? byK[sel] : null, lists, caps, send, reset, redraw: toolbar });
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
    ctrlKeyMem.set(dev.serial, k);
    $$('[data-btn], [data-box]', hero).forEach((el) => {
      const selected = (el.dataset.btn ?? el.dataset.box) === k;
      el.classList.toggle('sel', selected);
      el.setAttribute('aria-pressed', String(selected));
    });
    $$('[data-line]', hero).forEach((el) => el.classList.toggle('sel', el.dataset.line === k));
    toolbar();
  };
  if (svg) {
    svg.removeAttribute('aria-hidden');
    svg.setAttribute('aria-label', dev.product);
    svg.insertAdjacentHTML('beforeend', lines);
    bindDrawingButtons(svg, rows.filter((r) => r.drawing).map((r) => ({
      ...r.drawing, legend: r.id <= 8 ? r.drawing.legend : undefined, id: r.k, label: tipOf(r), selected: r.k === sel
    })), select);
  }
  $$('[data-box]', hero).forEach((el) => el.addEventListener('click', () => select(el.dataset.box)));
  select(sel, false);
  startLive({ stage, svg, findPad: envisionPad, onPress: (b) => { if (String(b) !== sel && assignable.has(String(b))) select(String(b), false); } });
}

/* ---------------------------------------------------------------- lighting ---------------------------------------------------------------- */
// the effects of the driver; "controller" = the colours of the zones are the ones set below ("Own colours")
const fxLabel = (m) => (m === 'controller' ? t('mouse.custom') : fxName(m));
async function renderLight({ dev, d }) {
  const hash = location.hash, p = prof(d);
  const canFx = has(dev, 'UpdateRgbProfile') && Array.isArray(d.RGBModes) && d.RGBModes.length;
  const canEditFx = canFx && has(dev, 'UpdateRgbProfileData');
  const zones = has(dev, 'SaveControllerZoneColors') ? sorted(p.ZoneColors) : [];
  const bright = typeof p.BrightnessSlider === 'number' && has(dev, 'ChangeDeviceBrightnessValue');
  const [svgText, profiles] = await Promise.all([
    drawingSvg('scuf-envision'),
    canFx ? api.rgbProfiles(dev.serial).then((r) => r.profiles || {}).catch(() => ({})) : {}
  ]);
  if (location.hash !== hash) return;

  // The driver sends nine RGB triplets to the strip below G1–G5. Each custom colour fills the entire strip.
  const count = +d.ChangeableLedChannels || +d.LEDChannels || 9;
  const lightZones = Array.from({ length: count }, (_, i) => {
    const pitch = 392 / count;
    return [String(i), tName('zone', zones[0]?.[1].Name || 'Controller'), [{ d: `M${339 + i * pitch} 715h${pitch}v7h-${pitch}Z`, fill: true }]];
  });
  const art = lightDrawing(dev, 'scuf-envision', svgText ? croppedDrawing(svgText, ENVISION_FRONT, 'vorderansicht') : '', lightZones);
  const fxOpts = canFx ? sortFx(d.RGBModes.map((m) => [m, fxLabel(m)])) : [];
  let savedEffect = p.RGBProfile || '', savedBrightness = bright ? String(p.BrightnessSlider) : undefined;
  let workingProfiles = structuredClone(profiles);
  const staged = new Map();
  const saved = new Map(zones.map(([k, z]) => [k, rgbToHex(z.Color)]));
  // effect, colour, brightness, advanced: the order of the OMEGA's lighting page
  const rows = [
    canFx ? viewPicker(fxOpts.some(([v]) => v === savedEffect) ? fxOpts : [[savedEffect, fxLabel(savedEffect)], ...fxOpts], savedEffect, t('light.effect'), 'data-l-fx') : '',
    bright ? ui.set(t('light.brightness'), ui.slider(0, 100, p.BrightnessSlider, t('light.brightness'), ' %', 1, 'data-l-bright')) : ''
  ];
  mount(`env-${dev.serial}-light`, `
    ${head(dev, '', { end: viewSwitchHtml() })}
    ${art?.html || ''}
    <section class="om-light rgb-controls">
      <h2 class="section-title">${t('nav.light')}</h2>
      <div class="set-list">
        ${rows[0]}
        ${canEditFx ? '<div data-env-fxcol></div>' : ''}
        ${zones.length ? `<div data-env-zones>${zones.map(([k, z]) => { const name = zones.length === 1 ? t('om.l.color') : tName('zone', z.Name || `#${+k + 1}`); return ui.set(esc(name), ui.color(saved.get(k), name, '', `data-zcol="${k}"`)); }).join('')}</div>` : ''}
        ${rows[1]}
      </div>
      ${canEditFx ? viewDetails(t('light.advanced'), '<div class="set-list env-effect-settings" data-env-fx></div>') : ''}
      ${canFx || zones.length || bright ? footHtml(false) : ''}
    </section>
    <style>${CSS_COMMON}${CSS_FOOT}${CSS_LIGHT}</style>`, 'wide om-page');
  const effect = $('[data-l-fx]'), brightness = $('[data-l-bright]'), fields = $$('[data-zcol]');
  const scope = $('[data-light-drawing]'), controls = [effect, brightness, ...fields].filter(Boolean);
  const save = $('[data-f-save]'), reset = $('[data-f-reset]'), custom = $('[data-env-zones]');
  const fxRoot = $('[data-env-fx]'), fxColors = $('[data-env-fxcol]');
  const colorsDirty = () => fields.some((input) => saved.get(input.dataset.zcol) !== input.value);
  const own = () => !effect || effect.value === 'controller';
  let playback;
  art?.bind(() => null, fields.length ? () => {
    if (!own()) return;
    const input = fields[0];
    try { input.showPicker(); } catch { input.click(); }
  } : null);
  const paint = () => {
    playback?.stop();
    if (custom) custom.hidden = !own();
    const level = bright ? +brightness.value / 100 : null;
    const id = effect?.value;
    if (scope && id && !own() && id !== 'off') {
      playback = runEffect(scope, '.art-light', () => ({ id, profile: workingProfiles[id] }), (el, color) => art.paint(el.dataset.artZone, color),
        { deviceBrightness: level, ledOf: (el) => ({ group: 'zones', index: +el.dataset.artZone, n: count }) });
    } else {
      const { red, green, blue } = hexToRgb(fields[0]?.value || '#ffffff');
      const color = id === 'off' ? null : `rgb(${[red, green, blue].map((c) => Math.round(c * (level ?? 1))).join(',')})`;
      lightZones.forEach(([key]) => art?.paint(key, color));
    }
  };
  const sync = () => {
    const dirty = staged.size > 0 || colorsDirty() || (effect && effect.value !== savedEffect) || (brightness && brightness.value !== savedBrightness);
    if (save && reset) save.disabled = reset.disabled = !dirty;
    for (const input of fields) input.parentElement.style.background = input.value;
    paint();
  };
  const renderFx = () => {
    if (!fxRoot) return;
    const id = effect.value, profile = workingProfiles[id];
    const hidden = own() || id === 'off' || !profile;
    fxRoot.closest('details').hidden = hidden;
    fxRoot.innerHTML = hidden ? '' : effectCard(id, profile, { direction: false, alternate: false, maxTemperature: 105, row: ui.set });
    fxColors.innerHTML = '';
    if (hidden) return;
    wireControls(fxRoot);
    bindEffectCard(fxRoot, dev.serial, id, profile, null, (body) => {
      staged.set(id, body);
      sync();
    });
    // the effect's colour (or its two colours) before the brightness, as on the OMEGA's page; the rest stays under "Advanced"
    // (the pickers keep their listeners when moved; temperature points and gradients stay in the card)
    $$('.set', fxRoot).filter((row) => row.querySelector('[data-fx-c="both"], [data-fx-c="start"]')).forEach((row) => fxColors.append(row));
    const note = $('[data-fx-random]', fxRoot);
    if (note && fxColors.childElementCount) fxColors.append(note);
    fxRoot.closest('details').hidden = !fxRoot.querySelector('.set, .fx-grad, .fx-tpoints, .field-row, p.small');
  };
  effect?.addEventListener('change', () => { renderFx(); sync(); });
  brightness?.addEventListener('input', sync);
  fields.forEach((input) => input.addEventListener('input', sync));
  renderFx();
  sync();
  bindRgbViewSwitch();
  reset?.addEventListener('click', () => {
    if (effect) effect.value = savedEffect;
    staged.clear();
    workingProfiles = structuredClone(profiles);
    effect?.dispatchEvent(new Event('change'));
    if (brightness) {
      brightness.value = savedBrightness;
      brightness.dispatchEvent(new Event('input'));
    }
    fields.forEach((input) => { input.value = saved.get(input.dataset.zcol); });
    sync();
  });
  save?.addEventListener('click', async () => {
    const disabled = [save, reset, ...controls];
    disabled.forEach((el) => { el.disabled = true; });
    if (fxRoot) fxRoot.inert = fxColors.inert = true;
    try {
      for (const [id, body] of staged) {
        if (!await act(api.putColorProfile(body))) return;
        profiles[id] = structuredClone(workingProfiles[id]);
        staged.delete(id);
      }
      if (colorsDirty()) {
        const colorZones = Object.fromEntries(fields.map((input) => {
          const { red, green, blue } = hexToRgb(input.value);
          return [input.dataset.zcol, { red, green, blue }];
        }));
        if (!await act(post('/api/controller/zoneColors', { deviceId: dev.serial, colorZones }))) return;
        fields.forEach((input) => saved.set(input.dataset.zcol, input.value));
      }
      if (brightness && brightness.value !== savedBrightness) {
        if (!await act(api.setBrightness(dev.serial, +brightness.value))) return;
        savedBrightness = brightness.value;
      }
      if (effect && effect.value !== savedEffect) {
        if (!await act(api.setColor(dev.serial, 0, effect.value))) return;
        savedEffect = effect.value;
      }
      await refreshDevice(dev.serial);
      rerenderNav();
    } finally {
      if (location.hash === hash) {
        if (fxRoot) fxRoot.inert = fxColors.inert = false;
        disabled.forEach((el) => { el.disabled = false; });
        sync();
      }
    }
  });
}

const CSS_LIGHT = `
  .om-light { grid-column: 1 / -1; max-width: 640px; width: 100%; margin: 12px auto 0; }
  .om-light [data-env-zones]:not([hidden]), .om-light [data-env-fxcol] { display: contents; }
  .om-light [data-env-fxcol] > .small { grid-column: 1 / -1; margin: 0; padding: 0 14px 6px; }
  .env-effect-settings .fx-head, .env-effect-settings .fx-saved { display: none; }
  .env-effect-settings > :is(.fx-grad, .fx-tpoints, .small) { grid-column: 1 / -1; margin: 0; padding: 10px 14px; }
  .env-effect-settings .fx-grad .field-row { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
`;
