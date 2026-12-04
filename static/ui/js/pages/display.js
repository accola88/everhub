// Display devices with their own editors: iCUE NEXUS (touch strip 640 × 48: screen layouts of up to six tiles)
// and XENEON EDGE (picture settings, eleven widget areas, per-widget settings). Same requests as the classic pages
// (static/js/nexus.js, static/js/overview.js); everything comes from the device JSON or existing GET endpoints.
import { $, $$, esc, ui, mount, act, toast, wireControls } from '../core.js';
import { t, tName } from '../i18n.js';
import { get, post, del, productName } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { head } from './device.js';
import { croppedDrawing, drawingPreview, drawingSvg } from './device-art.js';
import { viewSwitchHtml, bindRgbViewSwitch, viewPicker, bindViewPickers, viewDetails, isStudioView } from './view-style.js';

const has = (dev, m) => (dev.methods || []).includes(m);
const sorted = (map) => Object.entries(map || {}).sort((a, b) => (isNaN(a[0]) || isNaN(b[0]) ? String(a[0]).localeCompare(b[0]) : a[0] - b[0]));
const prof = (d) => d.DeviceProfile || {};

export function displaySections(dev, d) {
  const s = [];
  if (has(dev, 'SaveDeviceScreen')) s.push({ id: 'nexus', label: t('nav.nexus'), value: nexusModeName(d, prof(d).LCDMode) });
  if (has(dev, 'ChangeDeviceContrastValue') || has(dev, 'ChangeDeviceBacklightValue')) s.push({ id: 'screen', label: t('nav.screen') });
  if (has(dev, 'ProcessSetWidgetArea')) s.push({ id: 'widgets', label: t('nav.widgets') });
  return s;
}

export async function render({ dev, sec }) {
  const d = store.data[dev.serial] || {};
  if (sec === 'screen') return renderScreen(dev, d);
  if (sec === 'widgets') return renderWidgets(dev, d);
  return renderNexus(dev, d);
}

/* ================================================================ NEXUS ================================================================ */
// screen catalog as the backend builds it (ScreenCatalog): built-in "constructor", "media-control" from the
// media profile buttons, user screens override both
function catalog(d) {
  const media = d.LCDProfiles?.profiles?.['media-control'];
  const cat = {
    constructor: { name: t('nexus.constructor'), tiles: [{ type: 'sensor', label: 'CPU', source: 'cpu', width: 2 }, { type: 'sensor', label: 'GPU', source: 'gpu', width: 2 }, { type: 'clock', label: '', width: 1 }] }
  };
  if (media) cat['media-control'] = { name: media.name || 'Media Control', tiles: sorted(media.buttons).map(([, b]) => ({ type: 'button', label: b.text, width: 1, action: 'media', target: String(b.actionCode) })) };
  Object.entries(prof(d).screens || {}).forEach(([id, s]) => { cat[id] = s; });
  return cat;
}
const nexusModeName = (d, mode) => {
  if (!mode) return '';
  const lp = d.LCDProfiles?.profiles?.[mode];
  if (lp) return lp.name;
  return catalog(d)[mode]?.name || (String(mode).includes(';') ? t('nexus.sensorMode') : mode);
};
// macros a tap can run, as the backend's TouchMacros: at least one action, none held, only simple action types
const tapMacro = (m) => { const a = Object.values(m.actions || {}); return a.length && a.every((x) => !x.actionHold && [1, 3, 5, 6, 9, 20].includes(+x.actionType)); };
const MEDIA = [['1', 'media.volUp'], ['2', 'media.volDown'], ['3', 'media.mute'], ['4', 'media.stop'], ['5', 'media.prev'], ['6', 'media.play'], ['7', 'media.next']];
const TILE_TYPES = ['button', 'sensor', 'track', 'battery', 'clock'];

let nx = null;   // editor state: { serial, id, draft, sel }
async function renderNexus(dev, d) {
  const route = location.hash;
  const p = prof(d), cat = catalog(d);
  const [stats, battery, macros, apps, svg] = await Promise.all([
    get('/api/stats/devices').then((r) => r.data || {}).catch(() => ({})),
    get('/api/batteryStats').then((r) => r.data || {}).catch(() => ({})),
    get('/api/macro/').then((r) => r.data || {}).catch(() => ({})),
    get('/api/application/manualProfiles').then((r) => r.data || {}).catch(() => ({})),
    drawingSvg('icue-nexus')
  ]);
  if (location.hash !== route) return;   // the readings came after a click elsewhere
  const housing = croppedDrawing(svg, '85 400 1390 350');
  // profile select: LCD profiles (not "default"), catalog layouts (not media-control, it is an LCD profile), sensors
  const lcdProfiles = sorted(d.LCDProfiles?.profiles).filter(([id]) => id !== 'default').map(([id, x]) => [id, id === 'media-control' && cat[id] ? cat[id].name : x.name]);
  const layouts = Object.entries(cat).filter(([id]) => id !== 'media-control').map(([id, s]) => [id, s.name]);
  const sensorModes = sorted(stats).flatMap(([serial, s]) => sorted(s.Devices).map(([ch, x]) => [`${serial};${ch}`, x.Device || `${serial} ${ch}`]));
  const modeOpts = [...lcdProfiles, ...layouts, ...sensorModes];
  if (!nx || nx.serial !== dev.serial || !cat[nx.id]) nx = { serial: dev.serial, id: cat[p.LCDMode] ? p.LCDMode : 'constructor', draft: null, sel: 0 };
  if (!nx.draft) nx.draft = JSON.parse(JSON.stringify(cat[nx.id] || cat.constructor));
  const dr = nx.draft, tile = dr.tiles[nx.sel] || dr.tiles[0];
  const sensorSrc = [['cpu', 'CPU'], ['gpu', 'GPU'], ...sorted(stats).flatMap(([serial, s]) => sorted(s.Devices).flatMap(([ch, x]) => [
    ...(x.TemperatureString ? [[`${serial};${ch};temp`, `${x.Device} · ${t('ov.temp')}`]] : []), ...(x.Speed ? [[`${serial};${ch};rpm`, `${x.Device} · ${t('ov.speed')}`]] : [])]))];
  const batterySrc = sorted(battery).map(([serial, b]) => [serial, `${b.Device} (${serial})`]);
  const targets = {
    media: MEDIA.map(([v, k]) => [v, t(k)]),
    screen: [...lcdProfiles, ...layouts],
    macro: Object.entries(macros).filter(([, m]) => tapMacro(m)).map(([i, m]) => [i, m.name || i]),
    profile: Object.entries(apps).filter(([, a]) => a.enabled).map(([i, a]) => [i, a.applicationName || i])
  };
  const keepOpt = (opts, v) => (v && !opts.some(([o]) => String(o) === String(v)) ? [[v, `${v} (${t('nexus.missing')})`], ...opts] : opts);
  const total = dr.tiles.reduce((s, x) => s + (+x.width || 1), 0);
  const custom = String(nx.id).startsWith('custom-');
  mount(`nexus-${dev.serial}`, `
    ${head(dev)}
    <section style="grid-column:1/-1">
      <h2 class="section-title">${t('nexus.active')}</h2>
      <div class="set-list" style="max-width:640px">${ui.set(t('nexus.show'), ui.select(keepOpt(modeOpts, p.LCDMode), p.LCDMode || '', t('nexus.show'), 'data-nmode'), t('nexus.showHint'))}</div>
      <h2 class="section-title" style="margin-top:22px">${t('nexus.editor')}</h2>
      <div class="field-row" style="max-width:640px">${t('nexus.layout')} ${ui.select(Object.entries(cat).map(([id, s]) => [id, s.name]), nx.id, t('nexus.layout'), 'data-nlayout')}</div>
      ${housing ? `<div class="nexus-housing" data-art="icue-nexus">${housing}` : ''}
      <div class="nexus-strip" role="group" aria-label="${esc(t('nexus.strip'))}">${dr.tiles.map((x, i) => `<button type="button" class="nexus-tile ${i === nx.sel ? 'sel' : ''}" data-ntile="${i}" style="flex:${+x.width || 1}">
        <b>${esc(x.label || tName('tile', x.type))}</b><small>${esc(tName('tile', x.type))}${x.action ? ` · ${esc(tName('naction', x.action))}` : ''}</small></button>`).join('')}</div>
      ${housing ? '</div>' : ''}
      <p class="hint">${t('nexus.stripHint', { n: dr.tiles.length, w: total })}</p>
      <div class="actions">
        <button type="button" class="btn small" data-nmove="-1" ${nx.sel ? '' : 'disabled'}>←</button>
        <button type="button" class="btn small" data-nmove="1" ${nx.sel < dr.tiles.length - 1 ? '' : 'disabled'}>→</button>
        <button type="button" class="btn small" data-nadd ${dr.tiles.length >= 6 ? 'disabled' : ''}>${t('nexus.add')}</button>
        <button type="button" class="btn small" data-nremove ${dr.tiles.length <= 1 ? 'disabled' : ''}>${t('nexus.remove')}</button>
      </div>
    </section>
    ${ui.side(`<h3>${t('nexus.tile', { n: nx.sel + 1 })}</h3>
      <div class="field-row">${t('nexus.type')} ${ui.select(TILE_TYPES.map((x) => [x, tName('tile', x)]), tile.type, t('nexus.type'), 'data-nt-type')}</div>
      <div class="field-row">${t('nexus.label')} <input class="num" style="width:150px;text-align:left" maxlength="32" value="${esc(tile.label || '')}" data-nt-label aria-label="${esc(t('nexus.label'))}"></div>
      <div class="field-row">${t('nexus.width')} ${ui.seg([['1', '1'], ['2', '2'], ['3', '3']], String(tile.width || 1), t('nexus.width'), 'data-nt-width')}</div>
      ${tile.type === 'sensor' ? `<div class="field-row">${t('nexus.source')} ${ui.select(keepOpt(sensorSrc, tile.source), tile.source || 'cpu', t('nexus.source'), 'data-nt-source')}</div>` : ''}
      ${tile.type === 'battery' ? `<div class="field-row">${t('nexus.source')} ${ui.select(keepOpt(batterySrc, tile.source), tile.source || batterySrc[0]?.[0] || '', t('nexus.source'), 'data-nt-source')}</div>` : ''}
      <div class="field-row">${t('nexus.action')} ${ui.select([['', t('nexus.noAction')], ...['media', 'screen', 'macro', 'profile'].map((a) => [a, tName('naction', a)])], tile.action || '', t('nexus.action'), 'data-nt-action')}</div>
      ${tile.action ? `<div class="field-row">${t('nexus.target')} ${ui.select(keepOpt(targets[tile.action] || [], tile.target), tile.target || '', t('nexus.target'), 'data-nt-target')}</div>` : ''}
      <hr style="border:0;border-top:1px solid var(--hairline);width:100%">
      <div class="field-row">${t('nexus.name')} <input class="num" style="width:150px;text-align:left" maxlength="48" value="${esc(dr.name || '')}" data-n-name aria-label="${esc(t('nexus.name'))}"></div>
      <div class="actions stack">
        <button type="button" class="btn primary" data-n-save>${t('nexus.save')}</button>
        <button type="button" class="btn" data-n-copy>${t('nexus.saveAs')}</button>
        ${custom ? `<button type="button" class="btn danger" data-n-del>${t('nexus.delete')}</button>` : ''}
      </div>`)}`);
  const rerender = () => renderNexus(dev, store.data[dev.serial]);
  const after = async () => { await refreshDevice(dev.serial); rerenderNav(); nx.draft = null; if (location.hash === route) rerender(); };
  $('[data-nmode]').addEventListener('change', async (e) => {
    if (!await act(post('/api/lcd/profile', { deviceId: dev.serial, profile: e.target.value }))) return;
    if (cat[e.target.value]) { nx.id = e.target.value; }
    await after();
  });
  $('[data-nlayout]').addEventListener('change', (e) => { nx.id = e.target.value; nx.draft = null; nx.sel = 0; rerender(); });
  $$('[data-ntile]').forEach((b) => b.addEventListener('click', () => { nx.sel = +b.dataset.ntile; rerender(); }));
  $$('[data-nmove]').forEach((b) => b.addEventListener('click', () => {
    const j = nx.sel + +b.dataset.nmove; [dr.tiles[nx.sel], dr.tiles[j]] = [dr.tiles[j], dr.tiles[nx.sel]]; nx.sel = j; rerender();
  }));
  $('[data-nadd]').addEventListener('click', () => { dr.tiles.splice(nx.sel + 1, 0, { type: 'clock', width: 1, label: '' }); nx.sel += 1; rerender(); });
  $('[data-nremove]').addEventListener('click', () => { dr.tiles.splice(nx.sel, 1); nx.sel = Math.max(0, nx.sel - 1); rerender(); });
  // tile fields: source / target only where the type / action uses them (as the backend expects)
  const tidy = (x) => { if (!['sensor', 'battery'].includes(x.type)) delete x.source; if (!x.action) { delete x.action; delete x.target; } };
  $('[data-nt-type]').addEventListener('change', (e) => { tile.type = e.target.value; tile.source = e.target.value === 'sensor' ? 'cpu' : e.target.value === 'battery' ? (batterySrc[0]?.[0] || '') : undefined; tidy(tile); rerender(); });
  $('[data-nt-label]').addEventListener('input', (e) => { tile.label = e.target.value; $(`[data-ntile="${nx.sel}"] b`).textContent = e.target.value || tName('tile', tile.type); });
  $('[data-nt-width]').addEventListener('segchange', (e) => { tile.width = +e.detail; rerender(); });
  $('[data-nt-source]')?.addEventListener('change', (e) => { tile.source = e.target.value; });
  $('[data-nt-action]').addEventListener('change', (e) => { tile.action = e.target.value; tile.target = (targets[e.target.value] || [])[0]?.[0] || ''; tidy(tile); rerender(); });
  $('[data-nt-target]')?.addEventListener('change', (e) => { tile.target = e.target.value; });
  $('[data-n-name]').addEventListener('input', (e) => { dr.name = e.target.value; });
  const screen = () => { const s = JSON.parse(JSON.stringify(dr)); s.name = (s.name || '').trim(); s.tiles.forEach(tidy); return s; };
  const valid = (s, copy) => {
    if (!s.name) return toast(t('nexus.nameMissing'), 'warn'), false;
    if (copy && Object.values(cat).some((c) => (c.name || '').toLowerCase() === s.name.toLowerCase())) return toast(t('nexus.nameTaken'), 'warn'), false;
    if (s.tiles.some((x) => x.type === 'battery' && !x.source)) return toast(t('nexus.batteryMissing'), 'warn'), false;
    return true;
  };
  $('[data-n-save]').addEventListener('click', async () => {
    const s = screen(); if (!valid(s, false)) return;
    if (await act(post('/api/nexus/screen', { deviceId: dev.serial, id: nx.id, screen: s }))) await after();
  });
  $('[data-n-copy]').addEventListener('click', async () => {
    const s = screen(); if (!valid(s, true)) return;
    if (await act(post('/api/nexus/screen', { deviceId: dev.serial, id: '', screen: s }))) {
      await refreshDevice(dev.serial);
      const id = Object.entries(prof(store.data[dev.serial]).screens || {}).find(([, x]) => x.name === s.name)?.[0];
      if (id) nx.id = id;
      await after();
    }
  });
  $('[data-n-del]')?.addEventListener('click', async () => {
    if (!confirm(t('nexus.confirmDelete', { name: dr.name }))) return;
    if (await act(del('/api/nexus/screen/delete', { deviceId: dev.serial, id: nx.id }))) { nx.id = 'constructor'; await after(); }
  });
}

/* ============================================================ XENEON EDGE ============================================================ */
function renderScreen(dev, d) {
  const p = prof(d), rows = [];
  const sl = (label, v, min, max, unit, attr) => rows.push(ui.set(label, ui.slider(min, max, Math.min(max, Math.max(min, +v || 0)), label, unit, 1, attr)));
  if (has(dev, 'ChangeDeviceBrightnessValue')) sl(t('light.brightness'), p.Brightness, 0, 100, ' %', 'data-xb');
  if (has(dev, 'ChangeDeviceContrastValue')) sl(t('xe.contrast'), p.Contrast, 0, 100, ' %', 'data-xc');
  if (has(dev, 'ChangeDeviceBacklightValue')) sl(t('xe.backlight'), p.Backlight, 0, 100, ' %', 'data-xl');
  if (has(dev, 'ChangeDeviceColorToneValue')) { sl(t('xe.red'), p.ColorToneRed, 0, 255, '', 'data-xt="0"'); sl(t('xe.green'), p.ColorToneGreen, 0, 255, '', 'data-xt="1"'); sl(t('xe.blue'), p.ColorToneBlue, 0, 255, '', 'data-xt="2"'); }
  mount(`xe-${dev.serial}-screen`, `
    ${head(dev)}
    ${drawingPreview(dev, 'xeneon-edge')}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.screen')}</h2>
      <div class="set-list">${rows.join('')}</div>
      ${has(dev, 'ResetDeviceSettings') ? `<div class="actions" style="padding:12px 2px 0"><button type="button" class="btn" data-xreset>${t('xe.reset')}</button></div>` : ''}
      <p class="hint" style="padding:12px 2px 0">${t('xe.kiosk')} <a href="/xeneon" target="_blank" rel="noopener" style="color:var(--text-2)">/xeneon</a></p>
    </section>`);
  // on change (as the classic page), not on every movement
  const send = (sel, url, key) => $(sel)?.addEventListener('change', (e) => act(post(url, { deviceId: dev.serial, [key]: +e.target.value })));
  send('[data-xb]', '/api/brightness/gradual', 'brightness');
  send('[data-xc]', '/api/contrast/gradual', 'contrast');
  send('[data-xl]', '/api/backlight/gradual', 'backlight');
  $$('[data-xt]').forEach((r) => r.addEventListener('change', () => act(post('/api/colortone', { deviceId: dev.serial, colorTone: +r.value, colorToneType: +r.dataset.xt }))));
  $('[data-xreset]')?.addEventListener('click', async () => {
    if (!confirm(t('xe.resetConfirm'))) return;
    if (await act(post('/api/resetSettings', { deviceId: dev.serial }))) { await refreshDevice(dev.serial); renderScreen(dev, store.data[dev.serial]); }
  });
}

// area grid of the classic editor: left areas 1–2, middle 3–8 in pairs, right 9–11
const GRID = [[1, 3, 4, 9], [null, 5, 6, 10], [2, 7, 8, 11]];
const columnOf = (a) => (a <= 2 ? 1 : a <= 8 ? 2 : 3);
const XE_BOX = [126, 310, 1287, 525];
const XE_SIZE = [2560, 720];
let xeSel = null;

function widgetPreview(dev, source) {
  const drawing = croppedDrawing(source, XE_BOX.join(' '), 'vorderansicht');
  const query = new URLSearchParams({ deviceId: dev.serial });
  return `<div class="hero"><div class="xe-preview" style="aspect-ratio:${XE_BOX[2]} / ${XE_BOX[3]}" data-art="xeneon-edge">
    ${drawing}
    <div class="xe-display"><iframe src="/ui/xeneon-preview?${esc(query)}" title="${esc(t('lcd.preview'))}" tabindex="-1" allow="geolocation 'none'" inert
      width="${XE_SIZE[0]}" height="${XE_SIZE[1]}"></iframe></div>
  </div></div>`;
}

// one observer for the preview frame: the one of the previous render is dropped (it would otherwise stay attached)
let xeObserver = null;
function fitWidgetPreview(page) {
  const surface = $('.xe-display', page), frame = $('iframe', surface);
  const rect = $('#displayflaeche', page);
  if (rect) {
    const [x, y, w, h] = XE_BOX;
    surface.style.left = `${100 * (rect.x.baseVal.value - x) / w}%`;
    surface.style.top = `${100 * (rect.y.baseVal.value - y) / h}%`;
    surface.style.width = `${100 * rect.width.baseVal.value / w}%`;
    surface.style.height = `${100 * rect.height.baseVal.value / h}%`;
  }
  xeObserver?.disconnect();
  const observer = xeObserver = new ResizeObserver(([entry]) => {
    if (!surface.isConnected) { observer.disconnect(); return; }
    const { width, height } = entry.contentRect;
    frame.style.scale = Math.min(width / XE_SIZE[0], height / XE_SIZE[1]);
  });
  observer.observe(surface);
}

async function renderWidgets(dev, d) {
  const route = location.hash;
  const p = prof(d), areas = p.WidgetAreas || {};
  const widgets = (Array.isArray(p.widgets) ? p.widgets : Object.values(p.widgets || d.widgets || {}));
  const nameOf = (id) => tName('widget', widgets.find((w) => +w.id === +id)?.name || '');
  if (!xeSel || !areas[xeSel]) xeSel = '1';
  const source = await drawingSvg('xeneon-edge');
  if (location.hash !== route) return;
  const page = mount(`xe-${dev.serial}-widgets`, `
    ${head(dev, viewSwitchHtml())}
    ${widgetPreview(dev, source)}
    <section class="rgb-controls">
      <h2 class="section-title">${t('nav.widgets')}</h2>
      <div class="xe-grid">${GRID.flat().map((a) => a === null ? '<div class="xe-area empty"></div>' : `<button type="button" class="xe-area ${areas[a]?.widgetId ? '' : 'none'}" data-xarea="${a}" aria-pressed="${String(a) === xeSel}">
          <small>${t('xe.area', { n: a })}</small><b>${esc(+areas[a]?.widgetId ? nameOf(areas[a].widgetId) : t('xe.noWidget'))}</b></button>`).join('')}</div>
      <p class="hint">${t('xe.areasHint')}</p>
      <div class="xe-widget-catalog" data-xcatalog></div>
    </section>
    ${ui.side('<div data-xsettings></div>')}`, 'xe-widget-page');
  fitWidgetPreview(page);
  const catalog = $('[data-xcatalog]', page);
  const controls = $('[data-xsettings]', page), buttons = $$('[data-xarea]', page);
  let picker;
  const placePicker = () => {
    if (picker) (isStudioView() ? catalog : $('[data-xcompact]', controls)).append(picker);
  };
  bindRgbViewSwitch(placePicker);
  const after = async () => {
    await refreshDevice(dev.serial);
    if (page.isConnected && location.hash === route) await renderWidgets(dev, store.data[dev.serial]);
  };
  let selection = 0;
  const renderArea = async (area) => {
    const current = ++selection, widgetId = +areas[area]?.widgetId || 0;
    buttons.forEach((b) => b.setAttribute('aria-pressed', b.dataset.xarea === area));
    catalog.replaceChildren();
    picker = null;
    controls.innerHTML = `<h3>${t('xe.area', { n: area })}</h3>`;
    const form = widgetId ? await widgetForm(dev, widgetId) : null;
    if (!page.isConnected || current !== selection) return;
    const choices = [['0', t('xe.noWidget')], ...widgets.filter((w) => (w.columns || []).includes(columnOf(+area))).map((w) => [String(w.id), tName('widget', w.name)])];
    controls.insertAdjacentHTML('beforeend', `
      <div data-xcompact>${viewPicker(choices, String(widgetId), t('xe.widget'), 'data-xwidget', { icon: null })}</div>
      ${form ? `<hr><div data-xform>${form.html}</div>
      <div class="actions"><button type="button" class="btn primary" data-xsave>${t('adv.save')}</button></div>` : `<p class="small">${t('xe.pickWidget')}</p>`}`);
    wireControls(controls);
    bindViewPickers(controls);
    picker = $('[data-view-picker]', controls);
    $('[data-xwidget]', controls).addEventListener('change', async (e) => {
      if (await act(post('/api/xeneon/setWidgetArea', { deviceId: dev.serial, areaId: +area, widgetId: +e.target.value }))) await after();
    });
    $('[data-xsave]', controls)?.addEventListener('click', async () => {
      const widget = form.read();
      if (widget && await act(post('/api/xeneon/saveWidget', { deviceId: dev.serial, widget }))) await after();
    });
    placePicker();
  };
  buttons.forEach((b) => b.addEventListener('click', () => { xeSel = b.dataset.xarea; renderArea(xeSel); }));
  await renderArea(xeSel);
}

/* per-template fields of the classic widget dialog: [field, label key, type, default, min | options, max] */
const C = (f, label, def) => [f, label, 'color', def];
const N = (f, label, def, min, max) => [f, label, 'number', def, min, max];
const COMMON = (data, text, sub, size, subSize) => [C('dataColor', 'xe.dataColor', data), C('textColor', 'xe.textColor', text), C('subTextColor', 'xe.subTextColor', sub), N('fontSize', 'xe.fontSize', size, 8, 200), N('subFontSize', 'xe.subFontSize', subSize, 8, 100)];
const UNIT_T = ['unit', 'xe.unit', 'select', '°C', [['°C', '°C'], ['°F', '°F']]];
const HEADER = ['headerText', 'xe.header', 'text', null, 80];
const SPECS = {
  'xeneon-clock': [C('textColor', 'xe.timeColor', '#e6e6e6'), C('subTextColor', 'xe.dateColor', '#a1a1a1'), N('fontSize', 'xe.timeSize', 100, 8, 200), N('subFontSize', 'xe.dateSize', 30, 8, 100),
    N('left', 'xe.timeLeft', 0, 0, 1000), N('top', 'xe.timeTop', 0, 0, 500), N('subLeft', 'xe.dateLeft', 0, 0, 1000), N('subTop', 'xe.dateTop', 0, 0, 500)],
  'xeneon-weather': [['autoWeather', 'xe.autoWeather', 'check', false], ['city', 'xe.city', 'text', 'New York', 100], ['country', 'xe.country', 'text', 'United States', 100],
    ['latitude', 'xe.latitude', 'decimal', 40.7128, -90, 90], ['longitude', 'xe.longitude', 'decimal', -74.006, -180, 180], UNIT_T, N('refreshInterval', 'xe.refresh', 10, 5, 120),
    ['hideForecast', 'xe.hideForecast', 'check', false], C('textColor', 'xe.textColor', '#e6e6e6'), C('subTextColor', 'xe.subTextColor', '#a1a1a1'), N('fontSize', 'xe.fontSize', 100, 8, 200), N('subFontSize', 'xe.subFontSize', 30, 8, 100)],
  'xeneon-media-player': [...COMMON('#38bdf8', '#e6e6e6', '#a1a1a1', 20, 20), ['hideArtwork', 'xe.hideArtwork', 'check', false], ['hideControls', 'xe.hideControls', 'check', false]],
  'xeneon-battery-status': [['batteryDevice', 'xe.batteryDevice', 'select', '', 'battery'], ...COMMON('#198754', '#a1a1a1', '#e6e6e6', 25, 25)],
  'xeneon-calendar': [['weekStart', 'xe.weekStart', 'select', 0, [[0, 'xe.monday'], [1, 'xe.sunday']], 'number'], ...COMMON('#38bdf8', '#e6e6e6', '#a1a1a1', 18, 13)],
  'xeneon-memory': [HEADER, ...COMMON('#38bdf8', '#e6e6e6', '#a1a1a1', 36, 15), ['showSwap', 'xe.showSwap', 'check', true]],
  'xeneon-storage': [HEADER, ...COMMON('#38bdf8', '#e6e6e6', '#a1a1a1', 36, 15), ['mountPoint', 'xe.mountPoint', 'select', '', 'mounts'], ['storageSensor', 'xe.storageSensor', 'select', '*', 'storageSensors'], UNIT_T],
  'xeneon-temperature-history': [['sensor', 'xe.sensor', 'select', null, 'tempSources'], HEADER, ...COMMON('#38bdf8', '#e6e6e6', '#a1a1a1', 48, 15), N('max', 'xe.max', 100, 1, 1000), UNIT_T, N('historyMinutes', 'xe.history', 5, 1, 30)],
  'xeneon-cooling-overview': [['deviceId', 'xe.coolingDevice', 'select', '', 'coolingDevices'], HEADER, ...COMMON('#38bdf8', '#e6e6e6', '#a1a1a1', 24, 15), N('max', 'xe.maxRpm', 3000, 1, 50000), UNIT_T],
  'xeneon-profile-shortcuts': [['deviceId', 'xe.profileDevice', 'select', '', 'profileDevices'], HEADER, ...COMMON('#38bdf8', '#e6e6e6', '#a1a1a1', 24, 15)],
  'xeneon-device-temp': [['sensor', 'xe.sensor', 'select', null, 'deviceTemps'], HEADER, N('max', 'xe.max', 100, 1, 1000), UNIT_T, ...COMMON('#ffc107', '#a1a1a1', '#a1a1a1', 80, 15)],
  'xeneon-device-rpm': [['sensor', 'xe.sensor', 'select', null, 'deviceRpms'], HEADER, N('max', 'xe.maxRpm', 3000, 1, 50000), ['unit', 'xe.unit', 'select', 'RPM', [['RPM', 'RPM']]], ...COMMON('#ffc107', '#a1a1a1', '#a1a1a1', 80, 15)],
  'xeneon-cpu-temp': [HEADER, N('max', 'xe.max', 100, 1, 1000), UNIT_T, ...COMMON('#ffc107', '#a1a1a1', '#a1a1a1', 80, 15)],
  'xeneon-gpu-temp': [HEADER, N('max', 'xe.max', 100, 1, 1000), UNIT_T, ...COMMON('#ffc107', '#a1a1a1', '#a1a1a1', 80, 15)],
  'xeneon-cpu-load': [HEADER, N('max', 'xe.max', 100, 1, 100), ['unit', 'xe.unit', 'select', '%', [['%', '%']]], ...COMMON('#38bdf8', '#a1a1a1', '#a1a1a1', 80, 15)],
  'xeneon-gpu-load': [HEADER, N('max', 'xe.max', 100, 1, 100), ['unit', 'xe.unit', 'select', '%', [['%', '%']]], ...COMMON('#38bdf8', '#a1a1a1', '#a1a1a1', 80, 15)]
};

async function widgetForm(dev, widgetId) {
  const r = await post('/api/xeneon/getWidget', { deviceId: dev.serial, widgetId }).catch(() => null);
  if (r?.status !== 1 || !r.data) return { html: `<p class="small">${esc(typeof r?.data === 'string' ? r.data : t('xe.noSettings'))}</p>`, read: () => null };
  const w = r.data, spec = SPECS[w.template];
  if (!spec) return { html: `<p class="small">${t('xe.noSettings')}</p>`, read: () => null };
  // option lists from existing endpoints (the classic dialog uses the same; /api/xeneon/storage does not exist,
  // /api/stats/storage returns the same mounts)
  const need = new Set(spec.map((f) => f[4]).filter((x) => typeof x === 'string'));
  const [stats, storage, sensors, battery, devices] = await Promise.all([
    need.has('tempSources') || need.has('coolingDevices') || need.has('deviceTemps') || need.has('deviceRpms') ? get('/api/stats/devices').then((x) => x.data || {}).catch(() => ({})) : {},
    need.has('mounts') ? get('/api/stats/storage').then((x) => x.data || []).catch(() => []) : [],
    need.has('storageSensors') ? get('/api/storageTemp').then((x) => x.data || []).catch(() => []) : [],
    need.has('battery') ? get('/api/batteryStats').then((x) => x.data || {}).catch(() => ({})) : {},
    need.has('profileDevices') ? get('/api/devices/').then((x) => x.devices || {}).catch(() => ({})) : {}
  ]);
  const chans = (pred) => sorted(stats).flatMap(([serial, s]) => sorted(s.Devices).filter(([, x]) => pred(x)).map(([ch, x]) => [serial, +ch, x]));
  const lists = {
    battery: [['', t('xe.allDevices')], ...sorted(battery).map(([k, b]) => [k, b.Device || k])],
    mounts: [['', t('xe.allFilesystems')], ...(Array.isArray(storage) ? storage : Object.values(storage)).map((m) => [m.MountPoint, `${m.MountPoint} (${m.Device})`])],
    storageSensors: [['', t('xe.noTemp')], ['*', t('xe.allSensors')], ...(Array.isArray(sensors) ? sensors : Object.values(sensors)).map((s) => [s.Key, `${s.Model} / ${s.Key}`])],
    tempSources: [[JSON.stringify(['cpu', '', 0]), 'CPU'], [JSON.stringify(['gpu', '', 0]), 'GPU'], ...chans((x) => x.TemperatureString).map(([s, ch, x]) => [JSON.stringify(['device', s, ch]), `${x.Device} / ${s} / ${ch}${x.Label ? ` (${x.Label})` : ''}`])],
    deviceTemps: chans((x) => x.TemperatureString).map(([s, ch, x]) => [JSON.stringify([s, ch]), `${x.Device} / ${s} / ${ch}${x.Label ? ` (${x.Label})` : ''} — ${x.TemperatureString}`]),
    deviceRpms: chans((x) => x.Speed).map(([s, ch, x]) => [JSON.stringify([s, ch]), `${x.Device} / ${s} / ${ch}${x.Label ? ` (${x.Label})` : ''} — ${x.Speed}`]),
    coolingDevices: [['', t('xe.selectSensor')], ...sorted(stats).map(([s, x]) => [s, `${productName(x.Product) || Object.values(x.Devices || {})[0]?.Device || s} / ${s}`])],
    profileDevices: [['', t('xe.selectDevice')], ...Object.entries(devices).filter(([, x]) => Object.keys(x.GetDevice?.userProfiles || {}).length).map(([s, x]) => [s, productName(x.Product) || s])]
  };
  // value shown: stored value, else the classic default (null, empty colour/select, or 0 below a positive minimum)
  const valueOf = (f) => {
    const [name, , type, def, min] = f;
    if (name === 'sensor') return w.template === 'xeneon-temperature-history' ? JSON.stringify([w.source || 'cpu', w.deviceId || '', +w.channelId || 0]) : JSON.stringify([w.deviceId || '', +w.channelId || 0]);
    const v = w[name];
    if (v === null || v === undefined || ((type === 'color' || type === 'select') && v === '') || (type === 'number' && v === 0 && min > 0)) return def ?? (name === 'headerText' ? w.name : '');
    return v;
  };
  const field = (f) => {
    const [name, label, type, , a, b] = f, v = valueOf(f), id = `data-xf="${name}"`;
    if (type === 'check') return `<div class="field-row">${t(label)} ${ui.toggle(!!v, t(label), id)}</div>`;
    if (type === 'color') return `<div class="field-row">${t(label)} ${ui.color(String(v || '#ffffff'), t(label), '', id)}</div>`;
    if (type === 'select') {
      const opts = (Array.isArray(a) ? a.map(([o, l]) => [o, String(l).startsWith('xe.') ? t(l) : l]) : lists[a] || []);
      const all = opts.some(([o]) => String(o) === String(v)) || v === '' ? opts : [[v, `${v} (${t('nexus.missing')})`], ...opts];
      return `<div class="field-row">${t(label)} ${ui.select(all, String(v), t(label), id)}</div>`;
    }
    if (type === 'text') return `<div class="field-row">${t(label)} <input class="num" style="width:160px;text-align:left" maxlength="${a || 100}" value="${esc(v ?? '')}" ${id} aria-label="${esc(t(label))}"></div>`;
    return `<div class="field-row">${t(label)} <input class="num" type="number" ${type === 'decimal' ? 'step="any"' : 'step="1"'} min="${a}" max="${b}" value="${esc(v)}" ${id} aria-label="${esc(t(label))}" style="width:96px"></div>`;
  };
  const styleFields = spec.filter(([name, , type]) => type === 'color' || /^(?:fontSize|subFontSize|left|top|subLeft|subTop)$/.test(name));
  const basicFields = spec.filter((f) => !styleFields.includes(f));
  return {
    html: `<p class="small">${esc(tName('widget', w.name))}</p>${basicFields.map(field).join('')}${styleFields.length ? viewDetails(t('light.advanced'), styleFields.map(field).join(''), isStudioView()) : ''}`,
    read() {
      const out = { id: w.id };
      for (const f of spec) {
        const [name, label, type, , a, b] = f, el = $(`[data-xf="${name}"]`); if (!el) continue;
        if (name === 'sensor') {
          const v = JSON.parse(el.value || 'null'); if (!v) { toast(t('xe.sensorMissing'), 'warn'); return null; }
          if (w.template === 'xeneon-temperature-history') Object.assign(out, { source: v[0], deviceId: v[1], channelId: v[2] });
          else Object.assign(out, { deviceId: v[0], channelId: v[1] });
          continue;
        }
        if (type === 'check') out[name] = el.checked;
        else if (type === 'number' || type === 'decimal') {
          const n = +el.value;
          if (!isFinite(n) || n < a || n > b) { toast(t('xe.range', { name: t(label), min: a, max: b }), 'warn'); return null; }
          out[name] = n;
        } else if (type === 'select' && f[5] === 'number') out[name] = +el.value;
        else out[name] = el.value;
        if (name === 'headerText' && !String(out[name]).trim()) { toast(t('xe.headerMissing'), 'warn'); return null; }
      }
      return out;
    }
  };
}
