// Mice: DPI stages, key assignment, lighting and sensor / connection settings.
// Every control appears only when the driver implements the matching method, and sends the same request as
// the classic mouse pages (static/js/mouse.js).
import { $, $$, esc, ui, mount, act, toast, wireControls } from '../core.js';
import { t, fxName, tName, sortFx } from '../i18n.js';
import { api, get, post, rgbToHex, hexToRgb } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { clusterBanner } from './shared.js';
import { head } from './device.js';
import { runEffect, peripheralEffectCard, bindEffectCard, paintCard, bindPaintCard, shownRgb } from '../effects.js';
import { isStudioView, viewSwitchHtml, bindViewSwitch, bindRgbViewSwitch, viewPicker, viewDetails } from './view-style.js';
import { mouseLightingModel } from './lighting-art.js';
import * as sb from './sabre.js';

const has = (dev, m) => (dev.methods || []).includes(m);
const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);
const prof = (d) => d.DeviceProfile || {};
const rgb3 = (hex) => { const c = hexToRgb(hex); return { red: c.red, green: c.green, blue: c.blue }; };

export async function render({ dev, sec }) {
  const d = store.data[dev.serial] || {};
  // wireless mouse whose receiver lost it: the classic page shows "no device" as well
  if (d.Connected === false) { mount(`ms-${dev.serial}-off`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1">${t('mouse.offline')}</p>`); return; }
  if (sec === 'keys') {
    // "Studio": drawing with callouts and the assignment categories (mouse-studio.js); "compact": the list below
    if (isStudioView()) return import('./mouse-studio.js').then((m) => m.renderStudio(dev, d, () => render({ dev, sec })));
    return renderKeys(dev, d);
  }
  if (sec === 'light') return renderLight(dev, d);
  if (sec === 'perf') return renderPerf(dev, d);
  // DPI: "Studio" is the stage bar (mouse-studio.js), "compact" the list
  if (isStudioView()) return import('./mouse-studio.js').then((m) => m.renderDpiStudio(dev, d, () => render({ dev, sec })));
  return renderDpi(dev, d);
}

/* sections of a mouse, used by the navigation */
export function mouseSections(dev, d) {
  const p = prof(d), s = [];
  const st = p.Profiles?.[p.Profile];
  if (has(dev, 'SaveMouseDPI') && p.Profiles && Object.keys(p.Profiles).length) s.push({ id: 'dpi', label: t('nav.dpi'), value: st ? String(st.Value) : '' });
  if (has(dev, 'UpdateDeviceKeyAssignment') && d.KeyAssignment && Object.keys(d.KeyAssignment).length) s.push({ id: 'keys', label: t('nav.keys') });
  if (lightAvailable(dev, d)) s.push({ id: 'light', label: t('nav.light') });
  if (perfRows(dev, d).length) s.push({ id: 'perf', label: t('nav.perf') });
  return s;
}
const zonesSave = (dev) => has(dev, 'SaveMouseZoneColors') || has(dev, 'SaveMouseZoneColorsSniper');
// mice without any RGB LED whose driver still lists a lighting zone: the SABRE V3 PRO has only a status LED (upstream's
// wireless driver shares its zone list with another model)
const NO_RGB = new Set(['sabrev3proW.html']);   // the cable variant (WU) uses the same template
const lightAvailable = (dev, d) => !NO_RGB.has(d.Template || dev.template) && ((has(dev, 'UpdateRgbProfile') && Array.isArray(d.RGBModes) && d.RGBModes.length) || (zonesSave(dev) && Object.keys(prof(d).ZoneColors || {}).length));

/* ------------------------------------------------------------------ DPI ------------------------------------------------------------------ */
let dpiSel = null;
function renderDpi(dev, d) {
  const p = prof(d);
  // SABRE: all six stages with a switch each (a switched-off stage is not in the profile), colours from the device settings
  const switches = sb.hasStageSwitches(dev, d), stageColors = switches && sb.sabreStageColor(dev, d);
  const stages = switches ? sb.sabreStages(dev, d) : sorted(p.Profiles);
  const min = +d.MinDPI || 100, max = +d.MaxDPI || 26000;
  const perStageColour = has(dev, 'SaveMouseDpiColors') && stages.some(([, s]) => s.Color);
  if (!stages.some(([k, s]) => k === dpiSel && !s.off)) dpiSel = String(p.Profile ?? stages.find(([, s]) => !s.off)?.[0]);
  const active = String(p.Profile ?? '');
  const sel = Object.fromEntries(stages)[dpiSel] || {};
  const step = +d.DPIStep || 50, canActive = has(dev, 'UpdateActiveDPI');
  const dis = (s) => (s.off ? 'disabled' : '');
  const note = (k, s) => (s.Sniper ? t('mouse.sniperNote') : s.off ? t('sb.stageOff') : k === active ? t('mouse.active') : '');
  mount(`ms-${dev.serial}-dpi`, `
    ${head(dev, viewSwitchHtml())}
    <section>
      <h2 class="section-title">${t('mouse.stages')}</h2>
      <div class="rows" data-stages>${stages.map(([k, s]) => `<div class="row dpi-row ${switches ? 'sb' : ''} ${s.off ? 'off' : ''} ${k === dpiSel ? 'sel' : ''}" data-st="${k}">
        ${switches ? sb.stageSwitch(k, s) : ''}
        ${(perStageColour || stageColors) && s.Color ? `<span class="cpick" style="background:${rgbToHex(s.Color)}"><input type="color" value="${rgbToHex(s.Color)}" ${stageColors ? `data-sb-col="${k}"` : `data-stcol="${k}"`} aria-label="${esc(t('mouse.stageColor', { n: tName('stage', s.name) }))}"></span>`
          : `<span class="swatch" style="background:${s.Color ? rgbToHex(s.Color) : 'var(--dim)'}"></span>`}
        <span class="name">${esc(tName('stage', s.name || `#${k}`))}${note(k, s) || s.pure ? `<small>${esc(note(k, s))}${note(k, s) && s.pure ? ' · ' : ''}${sb.calibratedBadge(s)}</small>` : ''}</span>
        <input type="range" min="${min}" max="${max}" step="${step}" value="${+s.Value || min}" data-stv="${k}" aria-label="${esc(s.name)} DPI" ${dis(s)}>
        <input class="num" type="text" inputmode="numeric" value="${+s.Value || min}" data-stn="${k}" aria-label="${esc(s.name)} DPI" ${dis(s)}>
      </div>`).join('')}</div>
      <div class="actions" style="padding:12px 2px 0">
        <button type="button" class="btn primary" data-dpi-save>${t('mouse.saveDpi')}</button>
        ${perStageColour ? `<button type="button" class="btn" data-dpicol-save>${t('mouse.saveDpiColors')}</button>` : ''}
      </div>
    </section>
    ${ui.side(`<h3>${esc(tName('stage', sel.name || ''))}</h3>
      <div class="stats" style="border:0;padding:0"><div class="stat"><b data-sel-dpi>${+sel.Value || 0}</b><span>DPI</span></div>
        <div class="stat"><b>${min}–${max}</b><span>${t('mouse.range')}</span></div></div>
      ${canActive && !sel.Sniper && dpiSel !== active ? `<button type="button" class="btn small" data-dpi-active>${t('mouse.setActive')}</button>` : ''}
      <p class="small">${t('mouse.stagesHint')}</p>
      ${switches ? `<p class="small">${t('sb.stagesOnHint')}</p>${sel.pure ? `<p class="small">${t('sb.calibratedHint')}</p>` : ''}` : ''}
      ${switches && sb.canResetDpi(dev) ? `<div class="actions">${sb.resetBlock()}</div><p class="small">${t('sb.dpiResetHint')}</p>` : ''}`)}`);
  bindViewSwitch(() => render({ dev, sec: 'dpi' }));
  const clamp = (v) => Math.max(min, Math.min(max, Math.round(+v || min)));
  $('[data-dpi-active]')?.addEventListener('click', async () => {
    if (await act(post('/api/mouse/activeDpi', { deviceId: dev.serial, stage: +dpiSel }))) await after();
  });
  $$('[data-st]').forEach((row) => {
    const k = row.dataset.st, r = $('[data-stv]', row), n = $('[data-stn]', row);
    row.addEventListener('click', (e) => { if (e.target.closest('input, .toggle, .cpick') || row.classList.contains('off')) return; dpiSel = k; renderDpi(dev, d); });
    r.addEventListener('input', () => { n.value = r.value; if (k === dpiSel) $('[data-sel-dpi]').textContent = r.value; });
    const fromNum = () => { n.value = clamp(n.value); r.value = n.value; r.dispatchEvent(new Event('input')); };
    n.addEventListener('change', fromNum); n.addEventListener('keydown', (e) => { if (e.key === 'Enter') fromNum(); });
  });
  $$('[data-stcol], [data-sb-col]').forEach((i) => i.addEventListener('input', () => { i.parentElement.style.background = i.value; }));
  const after = async () => { await refreshDevice(dev.serial); rerenderNav(); renderDpi(dev, store.data[dev.serial]); };
  if (switches) sb.bindStages(dev, () => renderDpi(dev, store.data[dev.serial]));
  $('[data-dpi-save]').addEventListener('click', async () => {
    // a switched-off stage cannot be written to: only the stages the mouse has enabled
    const stagesBody = Object.fromEntries($$('[data-stn]:not(:disabled)').map((n) => [n.dataset.stn, clamp(n.value)]));
    if (await act(post('/api/mouse/dpi', { deviceId: dev.serial, stages: stagesBody }))) await after();
  });
  $('[data-dpicol-save]')?.addEventListener('click', async () => {
    // as the classic page: one colour per stage index below DPIAmount
    const n = +d.DPIAmount || stages.length, colorZones = {};
    for (let i = 0; i < n; i++) { const inp = $(`[data-stcol="${i}"]`); if (inp) colorZones[i] = rgb3(inp.value); }
    if (await act(post('/api/mouse/dpiColors', { deviceId: dev.serial, colorZones }))) await after();
  });
}

/* ------------------------------------------------------------- key assignment ------------------------------------------------------------- */
let keySel = null;
const VALUE_SRC = { 1: '/api/input/media', 3: '/api/input/keyboard', 4: '/api/input/controller', 9: '/api/input/mouse', 10: '/api/macro/', 23: '/api/application/manualProfiles' };
const listCache = new Map();
async function valuesFor(type) {
  const src = VALUE_SRC[type];
  if (!src) return [];
  if (!listCache.has(src)) listCache.set(src, get(src).then((r) => r.data || {}).catch(() => ({})));
  const data = await listCache.get(src);
  if (type === 23) return Object.entries(data).map(([i, v]) => [i, v.applicationName || i]);
  if (type === 10) return Object.entries(data).map(([i, v]) => [i, v.name || i]);
  return Object.entries(data).filter(([i]) => i !== '0').sort((a, b) => a[0] - b[0]).map(([i, v]) => [i, v.Name || v.name || i]);
}
const curValue = (k) => (k.actionType === 23 ? k.deviceId : String(k.actionCommand ?? 0));

async function renderKeys(dev, d) {
  const route = location.hash;
  // the primary button cannot be reassigned: key 1, or key 2 in left-handed mode (as the classic page).
  // SABRE v3 PRO: every button can be assigned (one of them must keep the left click, the backend checks it)
  const sabre = sb.hasButtonAssign(dev);
  const hidden = sabre ? null : String(prof(d).LeftHandMode ? 2 : 1);
  const studio = await import('./mouse-studio.js').catch(() => null);
  const mem = studio?.keyMem.get(dev.serial);
  if (mem != null) keySel = mem;   // the button chosen before a reload stays chosen
  if (!Object.keys(d.KeyAssignment || {}).some((k) => k !== hidden && k === keySel)) keySel = sorted(d.KeyAssignment).find(([k]) => k !== hidden)?.[0] ?? null;
  // the mouse drawing with its callouts on top, as in the studio view (the model's own, or the placeholder built from the mouse's buttons)
  const hero = studio ? await studio.mouseHero(dev, d, keySel).catch(() => null) : null;
  if (location.hash !== route) return;   // the drawing loaded after a click elsewhere
  return renderAssign(dev, d, {
    url: '/api/mouse/updateKeyAssignment', release: !d.OnboardKeys, key: 'mouse', viewSwitch: true, hidden, hero, sabre,
    remember: (key) => studio?.keyMem.set(dev.serial, key),
    rerender: () => renderKeys(dev, store.data[dev.serial])
  });
}

/* key assignment editor shared by mice, headsets and controllers: opts.url endpoint, opts.hidden key that
   cannot be reassigned, opts.release whether "on release" is part of the request (controllers do not send it),
   opts.sabre the SABRE v3 PRO way (own request, text, macro "only while held") */
export async function renderAssign(dev, d, opts) {
  const route = location.hash;
  const hidden = opts.hidden ?? null, sabre = !!opts.sabre;
  const btn = (n) => tName(opts.key === 'mouse' ? 'mbtn' : 'cbtn', n);
  const keys = sorted(d.KeyAssignment).filter(([k]) => k !== hidden);
  if (!keys.some(([k]) => k === keySel)) keySel = keys[0]?.[0] ?? null;
  const k = Object.fromEntries(keys)[keySel] || {};
  const types = sorted(d.KeyAssignmentTypes).map(([id, n]) => [id, tName('at', n)]);
  const typeName = (id) => tName('at', (d.KeyAssignmentTypes || {})[id] ?? id);
  // type 4 lists controller buttons for controllers; on the SABRE it is "DPI -" and has no value
  // type 4 is "Controller" (a list of controller buttons) only on devices that name it so (SCUF Envision); on mice it is
  // "DPI -", which needs no value
  const t4List = String((d.KeyAssignmentTypes || {})[4] || '').toLowerCase() === 'controller';
  const valsOf = (type) => (type === 4 && (sabre || !t4List) ? Promise.resolve([]) : valuesFor(type));
  const summaries = await Promise.all(keys.map(async ([, x]) => {
    if (x.default) return t('keys.defaultAction');
    if (sabre && x.actionType === 25) return `${typeName(25)} · ${sb.textSnippet(x.deviceId)}`;
    const v = (await valsOf(x.actionType)).find(([val]) => String(val) === String(curValue(x)))?.[1];
    return `${typeName(x.actionType)}${v ? ` · ${v}` : ''}`;
  }));
  if (location.hash !== route) return;
  const holdLabel = t(sabre ? 'sb.macroHold' : 'keys.hold');
  // one button on a drawing (headsets): the panel stands next to the drawing, a list of one entry would only repeat it
  const single = !!opts.hero && keys.length === 1;
  mount(`assign-${dev.serial}`, `
    ${head(dev, opts.viewSwitch ? viewSwitchHtml() : '')}
    ${single ? `<section class="assign-single">${opts.hero.html}</section>` : `${opts.hero?.html || ''}
    <section>
      <h2 class="section-title">${t('mouse.buttons')}</h2>
      <div class="rows">${keys.map(([id, x], i) => `<div class="lrow ${id === keySel ? 'sel' : ''}" data-mk="${id}">
        <span class="hint">${i + 1}</span><span class="name">${esc(btn(x.name || id))}<small>${esc(summaries[i])}</small></span><span class="end">${id === keySel ? '' : t('keys.edit')}</span></div>`).join('')}</div>
    </section>`}
    ${ui.side(keySel === null ? `<p class="small">${t('keys.none')}</p>` : `
      <h3>${esc(btn(k.name || keySel))}</h3>
      <div class="field-row">${t('keys.default')} ${ui.toggle(!!k.default, t('keys.default'), 'data-m-default')}</div>
      <div class="field-row">${t('keys.action')} ${ui.select(types, k.actionType ?? 0, t('keys.action'), 'data-m-type')}</div>
      <div class="field-row" data-m-valrow>${t('keys.value')} <span data-m-val></span></div>
      ${sabre ? `<div data-m-textrow hidden>${sb.textField(sb.TEXT_MAX, sb.sabreText(k))}</div>` : ''}
      <div class="field-row" data-m-holdrow>${holdLabel} ${ui.toggle(!!k.actionHold, holdLabel, 'data-m-hold')}</div>
      ${sabre ? `<p class="small" data-m-holdhint hidden>${t('sb.macroHoldHint')}</p>` : ''}
      ${opts.release ? `<div class="field-row">${t('mouse.onRelease')} ${ui.toggle(!!k.onRelease, t('mouse.onRelease'), 'data-m-release')}</div>` : ''}
      <p class="small">${t(sabre ? 'sb.keysHint' : opts.key === 'mouse' ? 'mouse.keysHint' : 'keys.assignHint')}</p>
      ${sabre ? `<p class="small ${keySel === '1' ? 'warn' : ''}">${t('sb.leftHint')}</p>` : ''}
      <div class="actions"><button type="button" class="btn primary" data-m-save>${t('keys.save')}</button></div>`)}`);
  // after a save the page is drawn again only if it is still shown (the reply may come after a click elsewhere)
  const rerender = opts.rerender || (() => renderAssign(dev, store.data[dev.serial], opts));
  const again = () => { if (location.hash === route) rerender(); };
  if (opts.viewSwitch) bindViewSwitch(() => render({ dev, sec: 'keys' }));
  const pick = (key) => { keySel = key; opts.remember?.(key); again(); };
  opts.hero?.bind(pick);
  $$('[data-mk]').forEach((r) => r.addEventListener('click', () => pick(r.dataset.mk)));
  if (keySel === null) return;
  const typeSel = $('[data-m-type]'), box = $('[data-m-val]');
  const text = sabre ? sb.bindText(sb.TEXT_MAX) : null;
  const fill = async (type, cur) => {
    const vals = await valsOf(type);
    $('[data-m-valrow]').hidden = !vals.length;
    box.innerHTML = vals.length ? ui.select(vals, cur ?? vals[0][0], t('keys.value'), 'data-m-value') : '';
    if (sabre) {
      // text only for "Text", "only while held" only for macros
      $('[data-m-textrow]').hidden = type !== 25;
      $('[data-m-holdrow]').hidden = type !== 10;
      $('[data-m-holdhint]').hidden = type !== 10;
    }
  };
  await fill(+typeSel.value, curValue(k));
  typeSel.addEventListener('change', () => fill(+typeSel.value));
  $('[data-m-save]').addEventListener('click', async () => {
    const type = +typeSel.value, hold = $('[data-m-hold]').checked, release = !!$('[data-m-release]')?.checked;
    if (sabre) {
      // one request for everything the mouse stores; the backend refuses a missing left click and a bad text and says why
      if (type === 25 && !text.ok()) return toast(t('sb.textInvalid'), 'warn');
      const a = $('[data-m-default]').checked ? { default: true } : sb.assignmentOf(type, $('[data-m-value]')?.value, { hold, text: text.value() });
      if (await sb.sabreAssign(dev, +keySel, a, t('keys.saved'))) { await refreshDevice(dev.serial); again(); }
      return;
    }
    // the same rules the backend enforces (requests.ProcessChangeKeyAssignment), told before sending
    if (hold && release) return toast(t('mouse.ruleHoldRelease'), 'warn');
    if (type === 8 && !hold) return toast(t('mouse.ruleSniperHold'), 'warn');
    if (type === 8 && release) return toast(t('mouse.ruleSniperRelease'), 'warn');
    if (type === 10 && hold) return toast(t('mouse.ruleMacroHold'), 'warn');
    const val = $('[data-m-value]')?.value ?? '0';
    const body = { deviceId: dev.serial, keyIndex: +keySel, enabled: $('[data-m-default]').checked, pressAndHold: hold, keyAssignmentType: type };
    if (opts.release) body.onRelease = release;
    if (type === 23) body.keyAssignmentValueString = val; else body.keyAssignmentValue = +val || 0;
    if (await act(post(opts.url, body), t('keys.saved'))) { await refreshDevice(dev.serial); again(); }
  });
}

/* ---------------------------------------------------------------- lighting ---------------------------------------------------------------- */
const shownZones = new Map();   // serial -> key of the zone open in the colour card (stays while the page is drawn again)
async function renderLight(dev, d) {
  const route = location.hash;
  const p = prof(d);
  const canFx = has(dev, 'UpdateRgbProfile') && Array.isArray(d.RGBModes) && d.RGBModes.length;
  const effect = p.RGBProfile || 'mouse';
  const fxOpts = canFx ? sortFx(d.RGBModes.map((m) => [m, m === 'mouse' ? t('mouse.custom') : fxName(m)]), ['mouse']) : [];
  if (canFx && !fxOpts.some(([id]) => id === effect)) fxOpts.unshift([effect, fxName(effect)]);
  const zones = sorted(p.ZoneColors).slice(0, +d.ZoneAmount || undefined);
  const canZones = zonesSave(dev) && zones.length;
  const extraCols = [['DPIColor', t('mouse.dpiColor')], ['SniperColor', t('mouse.sniperColor')]].filter(([k]) => p[k] && zonesSave(dev));
  const profiles = canFx ? ((await api.rgbProfiles(dev.serial).catch(() => ({}))).profiles || {}) : {};
  const bright = typeof p.BrightnessSlider === 'number' && has(dev, 'ChangeDeviceBrightnessValue');
  const art = canFx || canZones || extraCols.length
    ? await import('./mouse-studio.js').then((m) => m.mouseLightArt(dev, d, zones, extraCols.map(([k]) => k))).catch(() => null) : null;
  if (location.hash !== route) return;
  // the colours the card edits: the lit zones, then the DPI / sniper colour where the mouse has one; saved with the page's button
  const zoneKeys = canZones ? zones.map(([k]) => k) : [];
  const items = [...(canZones ? zones : []).map(([k, z]) => [k, tName('zone', z.Name || `#${k}`), rgbToHex(z.Color)]),
    ...extraCols.map(([k, label]) => [k, label, rgbToHex(p[k])])];
  const cols = new Map(items.map(([k, , c]) => [k, c])), saved = new Map(cols);
  let zone = cols.has(shownZones.get(dev.serial)) ? shownZones.get(dev.serial) : items[0]?.[0];
  const paintHtml = () => paintCard({
    // one colour only: its name, no menu
    title: items.find(([k]) => k === zone)?.[1] || '',
    headHtml: items.length > 1 ? ui.select(items.map(([k, name]) => [k, name]), zone, t('mouse.zone'), 'data-mzone') : '',
    color: cols.get(zone), apply: false, applyAll: zoneKeys.length > 1, applyAllLabel: t('mouse.allZones')
  });
  const advanced = canFx && has(dev, 'UpdateRgbProfileData') ? viewDetails(t('light.advanced'), '<div class="view-effect-form" data-mfx-settings></div>') : '';
  mount(`ms-${dev.serial}-light`, `
    ${head(dev, viewSwitchHtml())}${clusterBanner(dev)}
    ${art?.html || ''}
    <section class="rgb-controls">
      ${canFx || bright ? `<h2 class="section-title">${t('nav.light')}</h2>
      <div class="set-list">
        ${canFx ? viewPicker(fxOpts, effect, t('light.effect'), 'data-mfx') : ''}
        ${bright ? ui.set(t('light.brightness'), ui.slider(0, 100, p.BrightnessSlider, t('light.brightness'), ' %', 1, 'data-mbright')) : ''}
      </div>` : ''}
      ${zoneKeys.length ? `<div data-zones hidden>${zoneKeys.map((k) => `<span data-zone="${k}"></span>`).join('')}</div>` : ''}
    </section>
    ${ui.side(`${items.length ? `<div class="ms-paint" data-mpaint>${paintHtml()}</div>` : ''}
      <p class="small ms-paint-note" data-mfx-hint hidden>${t('mouse.fxHint')}</p>
      ${advanced}
      <div class="actions"><button type="button" class="btn primary" data-zsave disabled>${t('light.save')}</button></div>`)}`);
  bindRgbViewSwitch();
  const selector = $('[data-mfx]'), brightness = $('[data-mbright]'), save = $('[data-zsave]');
  const zoneBox = $('[data-zones]'), paintBox = $('[data-mpaint]'), hint = $('[data-mfx-hint]'), fxCard = $('[data-mfx-settings]');
  const staged = new Map();
  let savedEffect = selector?.value, savedBrightness = brightness?.value, preview;
  const zonesDirty = () => [...cols].some(([k, c]) => c !== saved.get(k));
  const updateSave = () => { save.disabled = !staged.size && !zonesDirty() && selector?.value === savedEffect && brightness?.value === savedBrightness; };

  const driverZoneOrder = mouseLightingModel(dev);
  const n = (driverZoneOrder ? +d.ChangeableLedChannels : +d.LEDChannels) || zones.length || 1;
  const byKey = new Map(zones.map(([k, z], i) => {
    // These drivers copy the effect output into the LED bytes in sorted zone order.
    if (driverZoneOrder) return [k, i];
    const ci = z.ColorIndex || [];
    return [k, !ci.length ? i : ci.length >= 3 && ci[1] - ci[0] === 1 ? Math.floor(ci[0] / 3) : ci[0]];
  }));
  const paintPreview = () => {
    preview?.stop();
    const id = selector?.value || effect, custom = !canFx || id === 'mouse';
    const level = brightness ? +brightness.value / 100 : 1;
    // the zone colours count with "Own colours" only: with another effect the card says so
    hint.hidden = custom || !zoneKeys.length;
    cols.forEach((hex, key) => {
      const { red, green, blue } = hexToRgb(hex);
      art?.paint(key, shownRgb([red, green, blue], brightness ? level : null));
    });
    if (!custom && art && zoneBox) preview = runEffect(zoneBox, '[data-zone]', () => ({ id, profile: profiles[id] || {} }), (el, c) => art.paint(el.dataset.zone, c), {
      deviceBrightness: brightness ? level : null,
      ledOf: (el) => {
        const index = byKey.get(el.dataset.zone);
        return index < n ? { group: 'mouse', index, n } : null;
      }
    });
  };
  const edit = () => { updateSave(); paintPreview(); };
  // the card shows one zone: a pick from the colours takes effect at once (saved with the button), "to all zones" gives every zone this colour
  const bindPaint = () => {
    if (!paintBox) return;
    bindPaintCard(paintBox, (color, scope) => {
      if (scope !== 'all') return;
      zoneKeys.forEach((k) => cols.set(k, color));
      edit();
    }, (color) => { cols.set(zone, color); edit(); });
    $('[data-mzone]', paintBox)?.addEventListener('change', (e) => showZone(e.target.value, true));
  };
  const showZone = (key, focus = false) => {
    if (!paintBox || !cols.has(key)) return;
    zone = key;
    shownZones.set(dev.serial, key);
    paintBox.innerHTML = paintHtml();
    bindPaint();
    art?.select?.(key);
    if (focus) $('[data-mzone]', paintBox)?.focus();
  };
  // the drawing's zones show their colour; a click on a zone opens it in the card
  art?.bind((key) => cols.get(key), (key) => showZone(key));
  if (paintBox) art?.select?.(zone);
  bindPaint();
  const renderFx = () => {
    if (!fxCard) return;
    const id = selector.value, profile = profiles[id];
    const html = peripheralEffectCard(id, profile);
    fxCard.innerHTML = html;
    fxCard.closest('details').hidden = !html;
    if (!html) return;
    wireControls(fxCard);
    bindEffectCard(fxCard, dev.serial, id, profile, null, (body) => {
      staged.set(id, body);
      edit();
    });
  };
  selector?.addEventListener('change', () => { renderFx(); edit(); });
  brightness?.addEventListener('input', edit);
  renderFx();
  paintPreview();

  const saveZones = async () => {
    // as the classic page: all zone colours, plus the DPI / sniper colour where the mouse has one
    const body = { deviceId: dev.serial, colorZones: Object.fromEntries(zoneKeys.map((k) => [k, rgb3(cols.get(k))])) };
    if (cols.has('DPIColor')) body.colorDpi = rgb3(cols.get('DPIColor'));
    if (cols.has('SniperColor')) { body.colorSniper = rgb3(cols.get('SniperColor')); body.isSniper = true; }
    if (!await act(post('/api/mouse/zoneColors', body))) return false;
    cols.forEach((c, k) => saved.set(k, c));
    return true;
  };
  save.addEventListener('click', async () => {
    const fields = [selector, brightness].filter(Boolean), boxes = [paintBox, fxCard].filter(Boolean);
    [save, ...fields].forEach((i) => { i.disabled = true; });
    boxes.forEach((b) => { b.inert = true; });
    try {
      for (const [id, body] of staged) {
        if (!await act(api.putColorProfile(body))) return;
        staged.delete(id);
      }
      if (zonesDirty() && !await saveZones()) return;
      if (brightness && brightness.value !== savedBrightness) {
        if (!await act(api.setBrightness(dev.serial, +brightness.value))) return;
        savedBrightness = brightness.value;
      }
      if (selector && selector.value !== savedEffect) {
        if (!await act(api.setColor(dev.serial, 0, selector.value))) return;
        savedEffect = selector.value;
      }
      await refreshDevice(dev.serial);
      rerenderNav();
    } finally {
      boxes.forEach((b) => { b.inert = false; });
      fields.forEach((i) => { i.disabled = false; });
      updateSave();
    }
  });
}

/* ---------------------------------------------------------- sensor / connection ---------------------------------------------------------- */
function perfRows(dev, d) {
  const p = prof(d), rows = [];
  const opts = (map, prefix) => sorted(map).map(([k, v]) => [k, prefix ? tName(prefix, v) : v]);
  const sel = (label, map, cur, attr, prefix, hint = '') => rows.push(['sel', ui.set(label, ui.select(opts(map, prefix), String(cur ?? ''), label, attr), hint)]);
  const tog = (label, on, attr, hint = '') => rows.push(['tog', ui.set(label, ui.toggle(!!on, label, attr), hint)]);
  // polling rate on the cable, sleep timer without it (Usb false), as the classic pages
  if (has(dev, 'UpdatePollingRate') && d.Usb !== false && d.PollingRates) sel(t('perf.polling'), Object.fromEntries(sorted(d.PollingRates).map(([k, v]) => [k, /^not set$/i.test(v) ? t('perf.notSet') : v.split(' / ')[0]])), p.PollingRate, 'data-mpoll');
  // SABRE v3 PRO: lift-off height, angle snapping, surface preset, motion sync, ripple control (its own requests)
  sb.sabrePerfRows(dev, d).forEach((html) => rows.push(['sb', html]));
  // (the SABRE v2 PRO also on the cable: its classic page offers the sleep timer there too)
  if (has(dev, 'UpdateSleepTimer') && (d.Usb === false || (d.Template || dev.template) === 'sabrev2proW.html') && d.SleepModes) sel(t('dev.sleep'), d.SleepModes, p.SleepMode, 'data-msleep', 'sleep');
  if (has(dev, 'UpdateLiftHeight') && d.LiftHeights) sel(t('mouse.lift'), d.LiftHeights, p.LiftHeight, 'data-mlift', 'lift', t('mouse.liftHint'));
  if (has(dev, 'UpdateSurfaceSelection') && d.SurfaceSelections) sel(t('mouse.surface'), d.SurfaceSelections, p.SurfaceSelection, 'data-msurface', 'surface', t('mouse.surfaceHint'));
  if (has(dev, 'UpdateAngleSnapping')) tog(t('mouse.angle'), p.AngleSnapping, 'data-mangle', t('mouse.angleHint'));
  if (has(dev, 'UpdateMotionSync')) tog(t('mouse.motionSync'), p.MotionSync, 'data-mmotion', t('mouse.motionSyncHint'));
  if (has(dev, 'UpdateRippleControl')) tog(t('mouse.ripple'), p.RippleControl, 'data-mripple', t('mouse.rippleHint'));
  if (has(dev, 'UpdateButtonOptimization')) {
    if (d.ButtonOptimizations) sel(t('mouse.buttonOpt'), d.ButtonOptimizations, p.ButtonOptimization, 'data-mbopt', 'bopt');
    else tog(t('mouse.buttonOpt'), p.ButtonOptimization, 'data-mbopt', t('mouse.buttonOptHint'));
  }
  if (has(dev, 'UpdateLeftHandMode')) tog(t('mouse.leftHand'), p.LeftHandMode, 'data-mleft', t('mouse.leftHandHint'));
  return rows;
}

function renderPerf(dev, d) {
  const p = prof(d), rows = perfRows(dev, d).map(([, html]) => html);
  const tilts = has(dev, 'SaveMouseGestures') ? sorted(p.Tilts) : [];
  mount(`ms-${dev.serial}-perf`, `
    ${head(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.perf')}</h2>
      <div class="set-list">${rows.join('')}</div>
      ${has(dev, 'SaveMouseGestures') ? `<h2 class="section-title" style="margin-top:22px">${t('mouse.gestures')}</h2>
      <div class="set-list" data-gest>
        ${ui.set(t('mouse.gestures'), ui.toggle(!!p.MultiGesture, t('mouse.gestures'), 'data-mgest'), t('mouse.gesturesHint'))}
        ${tilts.map(([k, x]) => ui.set(esc(tName('tilt', x.Name || k)), ui.slider(10, 80, Math.min(80, Math.max(10, +x.Value || 20)), tName('tilt', x.Name || k), ' °', 10, `data-tilt="${k}"`))).join('')}
      </div>
      <div class="actions" style="padding:12px 2px 0"><button type="button" class="btn primary" data-gest-save>${t('adv.save')}</button></div>` : ''}
    </section>`);
  const after = async () => { await refreshDevice(dev.serial); };
  const send = (url, key, v) => act(post(url, { deviceId: dev.serial, [key]: v }));
  const onSel = (attr, url, key) => $(`[${attr}]`)?.addEventListener('change', async (e) => { if (await send(url, key, +e.target.value)) await after(); });
  const onTog = (attr, url, key, re) => $(`[${attr}]`)?.addEventListener('change', async (e) => {
    if (!await send(url, key, e.target.checked ? 1 : 0)) { e.target.checked = !e.target.checked; return; }
    await after(); if (re) rerenderNav();
  });
  sb.bindSabrePerf(dev, () => renderPerf(dev, store.data[dev.serial]));
  onSel('data-mpoll', '/api/mouse/pollingRate', 'pollingRate');
  onSel('data-msleep', '/api/mouse/sleep', 'sleepMode');
  onSel('data-mlift', '/api/mouse/liftHeight', 'liftHeight');
  onSel('data-msurface', '/api/mouse/surfaceSelection', 'surfaceSelection');
  onTog('data-mangle', '/api/mouse/angleSnapping', 'angleSnapping');
  onTog('data-mmotion', '/api/mouse/motionSync', 'motionSync');
  onTog('data-mripple', '/api/mouse/rippleControl', 'rippleControl');
  const bo = $('[data-mbopt]');
  if (bo?.tagName === 'SELECT') onSel('data-mbopt', '/api/mouse/buttonOptimization', 'buttonOptimization'); else onTog('data-mbopt', '/api/mouse/buttonOptimization', 'buttonOptimization');
  onTog('data-mleft', '/api/mouse/leftHandMode', 'leftHandMode', true);
  $('[data-gest-save]')?.addEventListener('click', async () => {
    const zoneTilts = Object.fromEntries($$('[data-tilt]').map((r) => [r.dataset.tilt, +r.value]));
    if (await act(post('/api/mouse/gestures', { deviceId: dev.serial, multiGestures: $('[data-mgest]').checked ? 1 : 0, zoneTilts }))) await after();
  });
}
