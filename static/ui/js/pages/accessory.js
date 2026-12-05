// Accessories: MM700 / MM800 mousepads and the ST100 headset stand.
// Zone buttons and artwork share the driver IDs from DeviceProfile.Stand or .Mousepad.
// The driver's row groups still determine what "this row" applies to.
import { $, $$, esc, ui, mount, act } from '../core.js';
import { t, fxName, sortFx } from '../i18n.js';
import { api, post, rgbToHex, hexToRgb } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { clusterBanner } from './shared.js';
import { head } from './device.js';
import { paintCard, bindPaintCard, runEffect, peripheralEffectCard, bindSavedEffectCard, shownRgb } from '../effects.js';
import { has, renderEq } from './headset.js';
import { accessoryLightArt } from './lighting-art.js';
import { viewSwitchHtml, bindRgbViewSwitch, viewPicker, viewDetails } from './view-style.js';

function effectIndex(model, zone, position) {
  const offset = zone.packetIndex?.[0];
  if (!Number.isInteger(offset)) return position;
  // MM700 has separate R/G/B planes. MM800 and ST100 use interleaved triplets.
  return model === 'mm700' ? offset : offset / 3;
}

const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);
const prof = (d) => d.DeviceProfile || {};
const areasOf = (d) => prof(d).Stand || prof(d).Mousepad || null;
const fxLabel = (m) => (['mousepad', 'stand'].includes(m) ? t('acc.areas') : fxName(m));

const LAYOUTS = {
  mm700: [[0, 2], [1, 3]],
  mm800: [[1, 0, 0, 0, 0, 0, 15], [2, 0, 0, 0, 0, 0, 14], [3, 0, 0, 0, 0, 0, 13],
    [4, 0, 0, 0, 0, 0, 12], [5, 6, 7, 8, 9, 10, 11]],
  st100: [[2, 3, 4], [5, 1, 6], [7, 8, 9]]
};
const zoneLabel = ({ z, zone }) => t('acc.area', { n: /^logo$/i.test(zone.name) ? 'Logo' : zone.name || z });

function zoneFields(model, areas, selected, colorOf) {
  const layout = LAYOUTS[model];
  const byId = new Map(areas.map((area) => [+area.z, area]));
  const arranged = layout?.flatMap((row, y) => row.flatMap((id, x) =>
    byId.has(id) ? [{ area: byId.get(id), position: `grid-area:${y + 1} / ${x + 1};` }] : []));
  const known = arranged?.length === areas.length;
  const fields = known ? arranged : areas.map((area) => ({ area, position: '' }));
  const columns = known ? layout[0].length : Math.min(5, fields.length);
  return `<div class="acc-controls">
    <h2 class="section-title" id="acc-zones-title">${esc(t('mouse.zones'))}</h2>
    <div class="acc-zones" data-acc-zones data-layout="${known ? esc(model) : ''}" role="group" aria-labelledby="acc-zones-title" style="--acc-columns:${columns}">
      ${fields.map(({ area, position }) => {
        const { z, zone } = area;
        const name = /^logo$/i.test(zone.name) ? 'Logo' : zone.name || z;
        const label = esc(zoneLabel(area));
        return `<button type="button" class="acc-area" data-area="${esc(z)}" aria-pressed="${z === selected}"
          aria-label="${label}" title="${label}" style="${position}--ac:${colorOf(z) || 'transparent'}">${esc(name)}</button>`;
      }).join('')}
    </div>
  </div>`;
}

export function accessorySections(dev, d) {
  const s = [];
  if (has(dev, 'UpdateRgbProfile') || (has(dev, 'UpdateDeviceColor') && areasOf(d))) s.push({ id: 'light', label: t('nav.light') });
  if (has(dev, 'UpdateEqualizer') && Object.keys(prof(d).Equalizers || {}).length) s.push({ id: 'eq', label: t('nav.eq') });
  return s;
}

export async function render({ dev, sec }) {
  const d = store.data[dev.serial] || {};
  if (sec === 'eq') return renderEq(dev, d, '/api/headset/equalizer');
  return renderLight(dev, d);
}

const selectedAreas = new Map();
async function renderLight(dev, d, focusArea = false) {
  const route = location.hash;
  const p = prof(d), area = areasOf(d), model = String(dev.template || '').replace(/\.html$/i, '').toLowerCase();
  const rows = sorted(area?.row);
  const all = rows.flatMap(([r, row]) => sorted(row.zones).map(([z, zone]) => ({ r, z, zone })));
  const sel = all.find((a) => a.z === selectedAreas.get(dev.serial)) || all[0];
  const byArea = new Map(all.map(({ z, zone }, i) => [z, { zone, index: effectIndex(model, zone, i) }]));
  const canFx = has(dev, 'UpdateRgbProfile') && Array.isArray(d.RGBModes) && d.RGBModes.length;
  const bright = typeof p.BrightnessSlider === 'number' && has(dev, 'ChangeDeviceBrightnessValue');
  const brightness = p.BrightnessSlider;
  const fx = p.RGBProfile;
  const choices = canFx ? sortFx(d.RGBModes.map((m) => [m, fxLabel(m)]), ['mousepad', 'stand', 'static']) : [];
  if (canFx && fx && !choices.some(([id]) => id === fx)) choices.unshift([fx, fxLabel(fx)]);
  const colorOf = (key) => fx === 'off' ? null : rgbToHex(byArea.get(key)?.zone.color);
  const previewEffect = canFx && fx && !['stand', 'mousepad', 'off'].includes(fx);
  const [art, profiles] = await Promise.all([
    accessoryLightArt(dev, all.map((area) => [area.z, zoneLabel(area)])),
    previewEffect ? api.rgbProfiles(dev.serial).then((r) => r.profiles || {}).catch(() => ({})) : {}
  ]);
  if (location.hash !== route) return;
  const editor = has(dev, 'UpdateRgbProfileData') ? peripheralEffectCard(fx, profiles[fx], true) : '';
  mount(`acc-${dev.serial}`, `
    ${head(dev, canFx ? viewSwitchHtml() : '')}${clusterBanner(dev)}
    ${art || all.length ? `<div class="acc-stage">${all.length ? zoneFields(model, all, sel?.z, colorOf) : ''}${art?.html || ''}</div>` : ''}
    <section class="rgb-controls">
      ${canFx || bright ? `<h2 class="section-title">${t('nav.light')}</h2>
      <div class="set-list">
        ${canFx ? viewPicker(choices, fx || '', t('light.effect'), 'data-afx', { hint: t('acc.fxHint') }) : ''}
        ${bright ? ui.set(t('light.brightness'), ui.slider(0, 100, brightness, t('light.brightness'), ' %', 1, 'data-abright')) : ''}
      </div>` : ''}
    </section>
    ${sel || editor ? ui.side((sel ? paintCard({ title: zoneLabel(sel), sub: '', color: rgbToHex(sel.zone.color),
      scopes: [['0', t('acc.thisArea')], ['1', t('acc.thisRow')], ['2', t('acc.allAreas')]], scope: '0' })
      + (has(dev, 'SaveDeviceProfile') ? `<div class="actions"><button type="button" class="btn" data-asave>${t('acc.saveProfile')}</button></div>` : '') : '')
      + (editor ? viewDetails(t('light.advanced'), `<div class="view-effect-form" data-acc-fx-settings>${editor}</div>`) : '')) : ''}`, 'acc-page');
  const rerender = (focus = false) => renderLight(dev, store.data[dev.serial], focus);
  const brightnessField = $('[data-abright]');
  bindRgbViewSwitch();
  const after = async () => {
    await refreshDevice(dev.serial);
    rerenderNav();
    if (location.hash === route) await rerender();
  };
  const zoneButtons = new Map($$('[data-area]').map((button) => [button.dataset.area, button]));
  const pick = (key, focus) => {
    if (key === sel?.z) return;
    selectedAreas.set(dev.serial, key);
    return rerender(focus);
  };
  const paintZone = (key, color) => {
    art?.paint(key, color);
    zoneButtons.get(key)?.style.setProperty('--ac', color);
  };
  // the device brightness as the drawing shows it, read from the slider so the drawing follows it while it moves
  const level = () => (brightnessField ? +brightnessField.value / 100 : bright ? brightness / 100 : null);
  const shownHex = (hex) => { if (!hex) return null; const c = hexToRgb(hex); return shownRgb([c.red, c.green, c.blue], level()); };
  art?.bind((key) => shownHex(colorOf(key)), (key, event) => pick(key, event.type === 'keydown'));
  art?.select(new Set([+sel?.z]));
  if (focusArea) zoneButtons.get(sel?.z)?.focus({ preventScroll: true });
  // OpenLinkHub's effect length can be greater than the number of zones it copies to the device.
  const n = Number(d.LEDChannels) || all.length;
  const preview = previewEffect && profiles[fx] ? runEffect($('[data-acc-zones]'), '.acc-area', () => ({ id: fx, profile: profiles[fx] }),
    (el, color) => paintZone(el.dataset.area, color),
    { deviceBrightness: level,
      ledOf: (el) => ({ group: 'accessory', index: byArea.get(el.dataset.area).index, n }) }) : null;
  // without a running effect: the drawing and the zone buttons in the zones' colours at the shown brightness
  const paintStill = () => all.forEach(({ z }) => {
    const c = shownHex(colorOf(z));
    art?.paint(z, c);
    if (c) zoneButtons.get(z)?.style.setProperty('--ac', c);
  });
  if (!preview) paintStill();
  brightnessField?.addEventListener('input', () => { if (preview) preview.reset(); else paintStill(); });
  bindSavedEffectCard($('[data-acc-fx-settings]'), dev.serial, fx, profiles[fx], () => preview?.reset());
  zoneButtons.forEach((button, key) => button.addEventListener('click', (event) => pick(key, event.detail === 0)));
  $('[data-afx]')?.addEventListener('change', async (e) => { if (await act(api.setColor(dev.serial, 0, e.target.value))) await after(); });
  let bt = null;
  brightnessField?.addEventListener('input', (e) => { clearTimeout(bt); bt = setTimeout(() => act(api.setBrightness(dev.serial, +e.target.value)), 300); });
  const previewPaint = (color, scope) => {
    preview?.stop();
    all.filter((area) => scope === '2' || (scope === '1' ? area.r === sel.r : area.z === sel.z))
      .forEach(({ z }) => { art?.paint(z, shownHex(color)); zoneButtons.get(z)?.style.setProperty('--ac', color); });
  };
  if (sel) bindPaintCard($('#main .side'), async (color, scope) => {
    const c = hexToRgb(color);
    if (await act(post('/api/misc/color', { deviceId: dev.serial, areaId: +sel.z, areaOption: +scope, color: { red: c.red, green: c.green, blue: c.blue } }))) await after();
  }, previewPaint);
  $('[data-asave]')?.addEventListener('click', () => act(post('/api/keyboard/profile/save', { deviceId: dev.serial, keyboardProfileName: '0', new: false }), t('acc.saved')));
}
