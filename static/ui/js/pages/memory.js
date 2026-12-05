// Memory: every LED of every module (per-LED colours, solid or gradient fill), effect for all modules or per module
// with live preview, colour by temperature (RGB override, per module) and the module list.
import { $, $$, esc, measuredHeat, ui, mount, act, fmtT, tUnit } from '../core.js';
import { t, fxName, sortFx } from '../i18n.js';
import { api, rgbToHex, hexToRgb } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { channelsOf, chName, clusterBanner } from './shared.js';
import { head } from './device.js';
import { runEffect, effectCard, bindEffectCard, paintCard, bindPaintCard, shownRgb } from '../effects.js';
import { has, overridePanel } from './rgbextra.js';
import { drawingName, drawingSvg } from './device-art.js';
import { viewSwitchHtml, bindRgbViewSwitch, viewPicker, isStudioView } from './view-style.js';

// the selected LEDs ("module:led"); nothing selected = the effect goes to all modules
const selLeds = new Set();
let rgbProfiles = null;
let painting = null;
let fill = 'solid';
let ovOpen = false;
let ovScope = 'this';   // the override applies to the module shown in the side card ('this') or to all modules ('all')

export async function render({ dev, sec }) {
  rgbProfiles ||= (await api.rgbProfiles(dev.serial).catch(() => ({}))).profiles || {};
  return sec === 'modules' ? renderModules(dev) : renderLight(dev);
}

/* size and speed from the Corsair SKU (e.g. CMT64GX5M2B6400C32 = 2 × 32 GB DDR5-6400 CL32) when the
   device does not report them */
export function moduleInfo(m) {
  const sku = /^CM\w?(\d+)GX(\d)M(\d)\w(\d{4})C(\d+)/i.exec(m.sku || '');
  const gb = m.size > 0 ? m.size : sku ? +sku[1] / +sku[3] : 0;
  const mts = m.speed > 0 ? m.speed : sku ? +sku[4] : 0;
  const ddr = m.memoryType ? `DDR${m.memoryType}` : sku ? `DDR${sku[2]}` : '';
  return { ddr, size: [gb ? `${gb} GB` : '', mts ? `${mts} MT/s` : ''].filter(Boolean).join(' · ') };
}

/* one module as the light bar of the user drawing "dominator platinum rgb.svg" (viewBox cut to the module).
   Dominator Platinum RGB with 12 LEDs: LEDs 1-5 the left fields, 6 and 7 the two halves of the middle field,
   8-12 the right fields (order to be confirmed on the hardware). Other modules: the same outline with their
   LEDs spread evenly. */
const RAM_ICON = Object.fromEntries(Object.entries({
  all: '<rect x="3.5" y="3.5" width="17" height="17" rx="3"/><path d="M8 12.2l2.8 2.8L16 9.5"/>',
  none: '<rect x="3.5" y="3.5" width="17" height="17" rx="3" stroke-dasharray="3 2.6"/><path d="M9.5 9.5l5 5M14.5 9.5l-5 5"/>'
}).map(([k, d]) => [k, `<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`]));
const RAM_BOX = '90 466 1868 209';
const RAM_BODY = `<path d="M98 520Q98 516 104 514L233.5 479 263.5 473.9H1784.5L1814.5 479 1944 514Q1950 516 1950 520V623Q1950 627 1944 629L1814.5 663 1784.5 667.1H263.5L233.5 663 104 629Q98 627 98 623Z"/>
  <path d="M98 524Q99 530.5 105 530.5L233.5 511.5H1814.5L1943 530.5Q1949 530.5 1950 524M263.5 473.9 246.5 502.5H1801.5L1784.5 473.9M246.5 502.5 233.5 511.5M1801.5 502.5 1814.5 511.5"/>
  <path d="M98 619Q99 613 105 613L233.5 631.8H1814.5L1943 613Q1949 613 1950 619M263.5 667.1 246.5 640H1801.5L1784.5 667.1M246.5 640 233.5 631.8M1801.5 640 1814.5 631.8" opacity=".53"/>
  <path d="M104.5 530.5V566.7M104.5 576.3V613M233.5 511.5V566.7M233.5 576.3V631.8M1814.5 511.5V566.7M1814.5 576.3V631.8M1943.5 530.5V566.7M1943.5 576.3V613" opacity=".85"/>`;
async function ramDrawing(name) {
  const raw = await drawingSvg(name);
  if (!raw) return null;
  const svg = new DOMParser().parseFromString(raw, 'image/svg+xml').documentElement;
  const body = svg.querySelector(':scope > g');
  if (!body) return null;
  const box = (el) => ['x', 'y', 'width', 'height', 'rx'].map((a) => Number(el.getAttribute(a)));
  const outside = [...svg.querySelectorAll('#lichtfelder rect')].map(box);
  const middle = svg.getElementById('mittelfeld-innen');
  const fields = outside.length === 10 && middle ? (() => {
    const [x, y, w, h, r] = box(middle);
    return [...outside.slice(0, 5), [x, y, w / 2, h, r], [x + w / 2, y, w / 2, h, r], ...outside.slice(5)];
  })() : [];
  body.querySelectorAll('[id]').forEach((el) => el.removeAttribute('id'));
  body.classList.add('ram-model');
  return { body: body.outerHTML, fields };
}

// Each field is [x, y, width, height, corner radius] in the original SVG coordinates.
function ramFields(name, drawing, n) {
  if (drawing?.fields.length === n && n) return drawing.fields;
  if (name === 'ddr-vengeance') {
    // The full diffuser lies between the two inner end lines of the SVG at x=124 and x=1924.
    const left = 124, right = 1924, pitch = (right - left) / Math.max(1, n);
    return Array.from({ length: n }, (_, i) => [left + i * pitch, 540, pitch, 72, 0]);
  }
  const pitch = 1523 / Math.max(1, n), w = Math.min(63, pitch * 0.62);
  return Array.from({ length: n }, (_, i) => [262.5 + i * pitch + (pitch - w) / 2, 540.2, w, 63.3, 7.6]);
}
function art(mods, cols, names, drawings) {
  const allSel = (mi) => cols[mi].length && cols[mi].every((_, li) => selLeds.has(`${mi}:${li}`));
  return `<div class="ram-art ${mods.length >= 4 ? 'two' : ''}" aria-label="${esc(t('nav.light'))}">
    ${mods.map((m, mi) => {
      const n = cols[mi].length, name = names[mi], drawing = drawings.get(name);
      const fields = ramFields(name, drawing, n);
      const viewBox = name === 'ddr-vengeance' ? '42 470 1964 209' : RAM_BOX;
      return `<div class="ram-mod">
        <button type="button" class="ram-name" data-msel-mod="${mi}" aria-pressed="${allSel(mi)}" title="${esc(t('mem.onlyModule', { n: mi + 1 }))}"><b>${mi + 1}</b>${esc(chName(m))}</button>
        <svg viewBox="${viewBox}" data-art="${esc(drawing ? name : '')}" aria-hidden="true">
          ${drawing?.body || `<g class="ram-body">${RAM_BODY}</g>`}
          ${cols[mi].map((c, li) => { const [x, y, w, h, r] = fields[li] || fields[fields.length - 1]; return `<g class="ram-led ${selLeds.has(`${mi}:${li}`) ? 'sel' : ''}" data-led="${mi}:${li}" data-li="${li}" data-n="${n}" data-m="${mi}">
            <rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}" fill="${c}" opacity="${m.rgb === 'off' ? 0.08 : 0.88}"/>
            <rect class="lf" x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}"/>
            <rect class="ring" x="${x - 9}" y="${y - 9}" width="${w + 18}" height="${h + 18}" rx="${r + 6}"/></g>`; }).join('')}
        </svg></div>`;
    }).join('')}</div>`;
}

async function renderLight(dev) {
  const route = location.hash;
  const data = store.data[dev.serial], mods = channelsOf(data);
  const names = mods.map((m) => drawingName({}, m.name));
  const [leds, drawings] = await Promise.all([
    Promise.all(mods.map((m) => api.getLedData(dev.serial, m.channelId).catch(() => ({})))),
    Promise.all([...new Set(names.filter(Boolean))].map(async (name) => [name, await ramDrawing(name)])).then((entries) => new Map(entries))
  ]);
  const cols = leds.map((l, i) => {
    if (mods[i].ledChannels === 0) return [];
    const keys = Object.keys(l).sort((a, b) => a - b);
    return keys.length ? keys.map((k) => rgbToHex(l[k])) : Array(mods[i].ledChannels || 12).fill('#ffffff');
  });
  const fxIdOf = (m) => m?.rgb || 'static';
  const first = [...selLeds][0]?.split(':').map(Number) || [0, 0];
  // the side card (effect settings, painting, colour by temperature) belongs to the module of the first selected LED
  const refMi = mods[first[0]] ? first[0] : 0, ref = mods[refMi];
  const effect = fxIdOf(ref), custom = effect === 'led';
  const modes = Object.keys(rgbProfiles).filter((m) => m !== 'led').sort((a, b) => fxName(a).localeCompare(fxName(b)));
  const fxOpts = sortFx([['led', t('light.perLed')], ...modes.map((m) => [m, fxName(m)])], ['led']);
  const fxSel = (cur) => (fxOpts.some(([v]) => v === cur) ? fxOpts : [[cur, fxName(cur)], ...fxOpts]);
  const rgbMods = mods.map((m, mi) => [m, mi]).filter(([m]) => (m.ledChannels ?? 1) > 0);   // like the classic page: modules with LEDs
  // the modules the effect goes to: those with a selected LED; nothing selected (or a LED in every module) = all modules
  const selMods = [...new Set([...selLeds].map((id) => +id.split(':')[0]))].filter((mi) => rgbMods.some(([, i]) => i === mi)).sort((a, b) => a - b);
  const target = selMods.length && selMods.length < rgbMods.length ? selMods : null;
  const targetMods = target ? target.map((mi) => mods[mi]) : rgbMods.map(([m]) => m);
  const targetFx = targetMods.every((m) => fxIdOf(m) === fxIdOf(targetMods[0])) ? fxIdOf(targetMods[0]) : '';   // '' = they differ
  const scopeBar = `<span class="seg" role="group" aria-label="${esc(t('mem.effectFor'))}" data-mscope>${[['all', t('light.all'), ''], ...rgbMods.map(([m, mi]) => [String(mi), String(mi + 1), chName(m)])]
    .map(([v, label, title]) => `<button type="button" data-v="${v}" aria-pressed="${v === 'all' ? !target : Boolean(target?.includes(+v))}"${title ? ` title="${esc(title)}"` : ''}>${esc(label)}</button>`).join('')}</span>`;
  const brightness = data.DeviceProfile?.BrightnessSlider;
  const nSel = selLeds.size;
  const selTitle = nSel ? (nSel === 1 ? t('mem.selected1') : t('mem.selected', { n: nSel })) : t('mem.noneSelected');
  // colour by temperature: of the module in the side card, or of all modules (the shown values are the module's own);
  // nothing selected: all modules, like the effect
  const ovAll = (ovScope === 'all' || !selLeds.size) && mods.length > 1;
  const ov = ref && has(dev, 'ProcessGetRgbOverride')
    ? await overridePanel(dev.serial, ovAll ? [ref.channelId, ...mods.filter((m) => m !== ref).map((m) => m.channelId)] : [ref.channelId], effect) : null;
  const ovHtml = ov ? `<details class="adv view-details" ${ovOpen ? 'open' : ''} data-view-details data-ovbox><summary>${t('mem.byTemp')}</summary><div>
    ${mods.length > 1 && selLeds.size ? `<div class="field-row">${t('mem.ovFor')} ${ui.seg([['this', t('mem.thisModule')], ['all', t('light.all')]], ovAll ? 'all' : 'this', t('mem.ovFor'), 'data-ovscope')}</div>` : ''}
    ${ov.html}</div></details>` : '';
  if (location.hash !== route) return;
  mount(`mem-${dev.serial}`, `
    ${head(dev, viewSwitchHtml())}${clusterBanner(dev)}
    <div class="hero">${art(mods, cols, names, drawings)}
      <div class="ram-tools"><button type="button" data-msel="all" aria-label="${esc(t('mem.allLeds'))}" title="${esc(t('mem.allLeds'))}" aria-pressed="${selLeds.size > 0 && cols.every((c, mi) => c.every((_, li) => selLeds.has(`${mi}:${li}`)))}">${RAM_ICON.all}</button><button type="button" data-msel="none" aria-label="${esc(t('mem.clear'))}" title="${esc(t('mem.clear'))}">${RAM_ICON.none}</button></div>
      <span class="hint">${t('mem.hint')}</span></div>
    <section class="rgb-controls">
      <div class="set-list">
        ${typeof brightness === 'number' ? ui.set(t('light.brightness'), ui.slider(0, 100, brightness, t('light.brightness'), ' %', 1, 'data-bright')) : ''}
        ${rgbMods.length > 1 ? ui.set(esc(t('mem.effectFor')), scopeBar) : ''}
        ${viewPicker(targetFx ? fxSel(targetFx) : [['', t('light.mixed')], ...fxOpts], targetFx, t('light.effect'), 'data-mfx', { hint: t(targetFx === 'led' ? 'mem.customHint' : 'mem.effectHint') })}
      </div>
    </section>
    ${ui.side(`${mods.length > 1 && selLeds.size ? `<p class="small" data-ref>${esc(chName(ref))}</p>` : ''}${custom ? `
      <div class="field-row">${t('mem.fill')} ${ui.seg([['solid', t('mem.solid')], ['grad', t('mem.gradient')]], fill, t('mem.fill'), 'data-fill')}</div>
      ${fill === 'solid'
        ? paintCard({ title: selTitle, sub: t('mem.perLed'), color: cols[first[0]]?.[first[1]] || '#ffffff', applyLabel: t('mem.applySel') })
        : `<h3>${selTitle}</h3>
           <div class="field-row">${t('mem.from')} <span class="cpick big"><input type="color" value="#2f4bff" data-g1 aria-label="${t('mem.from')}"></span> ${t('mem.to')} <span class="cpick big"><input type="color" value="#ff2a2a" data-g2 aria-label="${t('mem.to')}"></span></div>
           <button type="button" class="btn primary paint-apply" data-gapply ${nSel ? '' : 'disabled'}>${t('mem.applyGrad')}</button>`}`
      : `<div data-fxcard style="display:grid;gap:12px">${effectCard(effect, rgbProfiles[effect])}</div><p class="small">${t('mem.customNote')}</p>`}${ovHtml}`)}`);

  const rerender = () => renderLight(dev);
  const brightnessField = $('[data-bright]');
  bindRgbViewSwitch();
  const after = async () => { await refreshDevice(dev.serial); rerenderNav(); if (location.hash === route) await rerender(); };
  const svg = $('.ram-art');   // all modules; LED selection by click, drag, Ctrl / Shift
  const paintSel = () => $$('.ram-led', svg).forEach((g) => g.classList.toggle('sel', selLeds.has(g.dataset.led)));
  svg.addEventListener('pointerdown', (e) => {
    const g = e.target.closest('.ram-led'); if (!g) return;
    const id = g.dataset.led, add = e.ctrlKey || e.metaKey || e.shiftKey;
    if (add && selLeds.has(id)) { selLeds.delete(id); painting = 'remove'; } else { if (!add) selLeds.clear(); selLeds.add(id); painting = 'add'; }
    svg.setPointerCapture(e.pointerId); paintSel();
  });
  svg.addEventListener('pointermove', (e) => {
    if (!painting) return;
    const g = document.elementFromPoint(e.clientX, e.clientY)?.closest('.ram-led'); if (!g) return;
    painting === 'add' ? selLeds.add(g.dataset.led) : selLeds.delete(g.dataset.led); paintSel();
  });
  const end = () => { if (painting) { painting = null; rerender(); } };
  svg.addEventListener('pointerup', end); svg.addEventListener('pointercancel', end);
  // all / none; a second click on "all" clears again
  $$('[data-msel]').forEach((b) => b.addEventListener('click', () => {
    const wasAll = b.getAttribute('aria-pressed') === 'true';
    selLeds.clear();
    if (b.dataset.msel === 'all' && !wasAll) cols.forEach((c, mi) => c.forEach((_, li) => selLeds.add(`${mi}:${li}`)));
    rerender();
  }));
  // the module name selects the whole module; a second click takes it out again, Ctrl / Shift add modules
  $$('[data-msel-mod]').forEach((b) => b.addEventListener('click', (e) => {
    const mi = +b.dataset.mselMod, ids = cols[mi].map((_, li) => `${mi}:${li}`);
    const full = ids.every((id) => selLeds.has(id));
    if (!(e.ctrlKey || e.metaKey || e.shiftKey)) { const only = full && selLeds.size === ids.length; selLeds.clear(); if (!only) ids.forEach((id) => selLeds.add(id)); }
    else ids.forEach((id) => (full ? selLeds.delete(id) : selLeds.add(id)));
    rerender();
  }));
  // "Effect for": all modules, or one module (its LEDs are selected in the drawing as well)
  $('[data-mscope]')?.addEventListener('segchange', (e) => {
    selLeds.clear();
    if (e.detail !== 'all') cols[+e.detail].forEach((_, li) => selLeds.add(`${e.detail}:${li}`));
    rerender();
  });
  // the effect goes to the modules of the selection, or to all ("–" = they differ, nothing to apply)
  $('[data-mfx]').addEventListener('change', async (e) => {
    const fx = e.target.value;
    if (!fx) return;
    if (!target) {
      if (await act(api.setColor(dev.serial, -1, fx))) await after();
      return;
    }
    for (const mi of target) if (!await act(api.setColor(dev.serial, mods[mi].channelId, fx))) return;
    await after();
  });
  $('[data-ovscope]')?.addEventListener('segchange', (e) => { ovScope = e.detail; rerender(); });
  let bt = null;
  brightnessField?.addEventListener('input', (e) => { clearTimeout(bt); bt = setTimeout(() => act(api.setBrightness(dev.serial, +e.target.value)), 300); });
  $('[data-fill]')?.addEventListener('segchange', (e) => { fill = e.detail; rerender(); });
  const ovEl = $('[data-ovbox]'); ovEl?.addEventListener('toggle', () => { if (!isStudioView()) ovOpen = ovEl.open; });
  ov?.bind($('#main .side'), after);

  // write colours per module (setLedData), then switch to the per-LED profile
  const apply = async (colorOf) => {
    if (!selLeds.size) return;
    const ids = [...selLeds].sort((a, b) => { const [am, al] = a.split(':').map(Number), [bm, bl] = b.split(':').map(Number); return am - bm || al - bl; });
    const touched = new Set(ids.map((id) => +id.split(':')[0]));
    for (const mi of touched) {
      const zones = {};
      cols[mi].forEach((c, li) => { const k = ids.indexOf(`${mi}:${li}`); zones[li] = hexToRgb(k >= 0 ? colorOf(k, ids.length) : c); });
      if (!await act(api.setLedData(dev.serial, mods[mi].channelId, zones), t('mem.painted', { n: ids.length }))) return;
    }
    // a touched module that runs another effect switches to its per-LED colours (only that module)
    for (const mi of touched) if (fxIdOf(mods[mi]) !== 'led' && !await act(api.setColor(dev.serial, mods[mi].channelId, 'led'))) return;
    await after();
  };
  if (custom && fill === 'solid') bindPaintCard($('#main .side'), (color) => apply(() => color));
  $$('[data-g1], [data-g2]').forEach((i) => i.addEventListener('input', () => { i.parentElement.style.background = i.value; }));
  $$('[data-g1], [data-g2]').forEach((i) => { i.parentElement.style.background = i.value; });
  $('[data-gapply]')?.addEventListener('click', () => {
    const a = hexToRgb($('[data-g1]').value), b = hexToRgb($('[data-g2]').value);
    apply((k, total) => { const f = total > 1 ? k / (total - 1) : 0; return rgbToHex({ red: a.red + (b.red - a.red) * f, green: a.green + (b.green - a.green) * f, blue: a.blue + (b.blue - a.blue) * f }); });
  });
  // live preview: every module with its own effect (per LED and off keep the stored colours)
  const fxFor = (el) => {
    const id = fxIdOf(mods[+el.dataset.m]);
    return id === 'led' || id === 'off' ? null : { id, profile: rgbProfiles[id] || (rgbProfiles[id] = {}) };
  };
  // the device brightness as the drawing shows it, read from the slider so the drawing follows it while it moves
  const level = () => (brightnessField ? +brightnessField.value / 100 : typeof brightness === 'number' ? brightness / 100 : null);
  const loop = mods.some((m) => !['led', 'off'].includes(fxIdOf(m)))
    ? runEffect(svg, '.ram-led', fxFor, (el, c) => el.firstElementChild.setAttribute('fill', c),
      { ledOf: (el) => ({ group: el.dataset.m, index: +el.dataset.li, n: +el.dataset.n }), deviceBrightness: () => level() ?? 1, off: 'none' }) : null;
  // the modules with colours per LED at the shown brightness, again whenever the slider moves
  const paintStill = () => $$('.ram-led', svg).forEach((g) => {
    const mi = +g.dataset.m, li = +g.dataset.li;
    if (fxIdOf(mods[mi]) !== 'led' || !cols[mi]?.[li]) return;
    const c = hexToRgb(cols[mi][li]);
    g.firstElementChild.setAttribute('fill', shownRgb([c.red, c.green, c.blue], level()) || 'none');
  });
  paintStill();
  brightnessField?.addEventListener('input', () => { paintStill(); loop?.reset(); });
  if (!custom) bindEffectCard($('[data-fxcard]'), dev.serial, effect, rgbProfiles[effect] || (rgbProfiles[effect] = {}), () => loop?.reset());
}

function renderModules(dev) {
  const mods = channelsOf(store.data[dev.serial]);
  const top = (m) => (m.rgb === 'off' ? 'var(--dim)' : '#34d3e6');
  mount(`memmods-${dev.serial}`, `
    ${head(dev)}
    <div class="hero"><svg width="${mods.length * 150 + 80}" height="150" viewBox="0 0 ${mods.length * 150 + 80} 150" aria-label="${t('nav.modules')}" style="overflow:visible;max-width:100%;height:auto">
      ${mods.map((m, i) => `<g transform="translate(${40 + i * 150} 0)">
        <rect x="0" y="0" width="110" height="146" rx="6" fill="rgba(255,255,255,.02)" stroke="var(--line-art)" stroke-width="1.5"/>
        <rect x="10" y="8" width="90" height="16" rx="3" fill="${top(m)}" opacity=".85" data-top="${i}"/>
        ${Array.from({ length: 4 }, (_, k) => `<rect x="18" y="${40 + k * 22}" width="74" height="14" rx="2" fill="none" stroke="rgba(255,255,255,.15)"/>`).join('')}
        <text x="55" y="140" text-anchor="middle" fill="var(--muted)" font-size="11">${i + 1}</text></g>`).join('')}
    </svg></div>
    <section style="grid-column:1/-1">
      <h2 class="section-title">${t('nav.modules')}</h2>
      <div class="rows">${mods.map((m, i) => { const info = moduleInfo(m); return `<div class="lrow" style="grid-template-columns:22px 1fr auto auto auto;cursor:default">
        <span class="hint">${i + 1}</span>
        <span class="name">${esc(chName(m))}<small>${esc(m.sku || '')}</small></span>
        <span class="end">${esc(info.ddr)}</span><span class="end">${esc(info.size)}</span>
        <span class="end" style="color:${measuredHeat(m.temperature, m.temperatureLimits)}">${fmtT(m.temperature)}<small class="u">${tUnit()}</small></span></div>`; }).join('')}</div>
    </section>`);
  // module tops show the first LED colour of each module
  mods.forEach((m, i) => api.getLedData(dev.serial, m.channelId).then((l) => { const k = Object.keys(l).sort((a, b) => a - b)[0]; const el = $(`[data-top="${i}"]`); if (k !== undefined && el && m.rgb !== 'off') el.setAttribute('fill', rgbToHex(l[k])); }).catch(() => {}));
}
