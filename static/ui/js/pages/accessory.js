// Accessories: MM700 / MM800 mousepads and the ST100 headset stand.
// The lighting areas are drawn from the device data (DeviceProfile.Stand or .Mousepad: rows of zones with size and
// offsets, laid out like the classic page), coloured with POST /api/misc/color and stored with
// POST /api/keyboard/profile/save, as the classic pages do. The ST100 also has the headset equalizer.
import { $, $$, esc, ui, mount, act } from '../core.js';
import { t, fxName, sortFx } from '../i18n.js';
import { api, post, rgbToHex, hexToRgb } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { clusterBanner } from './shared.js';
import { head } from './device.js';
import { paintCard, bindPaintCard } from '../effects.js';
import { has, renderEq } from './headset.js';

const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);
const prof = (d) => d.DeviceProfile || {};
const areasOf = (d) => prof(d).Stand || prof(d).Mousepad || null;
const fxLabel = (m) => (['mousepad', 'stand', 'static'].includes(m) ? t('acc.areas') : fxName(m));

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

let areaSel = null;
function renderLight(dev, d) {
  const p = prof(d), area = areasOf(d);
  const rows = sorted(area?.row);
  const all = rows.flatMap(([r, row]) => sorted(row.zones).map(([z, zone]) => ({ r, z, zone })));
  if (!all.some((a) => a.z === areaSel)) areaSel = all[0]?.z ?? null;
  const sel = all.find((a) => a.z === areaSel);
  // classic layout: each row is a line of zones, left/top are margins in px; scaled to fit the page
  const rowWidth = (row) => sorted(row.zones).reduce((w, [, z]) => w + (+z.left || 0) + (+z.width || 0), 0);
  const total = Math.max(1, ...rows.map(([, row]) => rowWidth(row)));
  const k = Math.min(1, 640 / total);
  const canFx = has(dev, 'UpdateRgbProfile') && Array.isArray(d.RGBModes) && d.RGBModes.length;
  const bright = typeof p.BrightnessSlider === 'number' && has(dev, 'ChangeDeviceBrightnessValue');
  mount(`acc-${dev.serial}`, `
    ${head(dev)}${clusterBanner(dev)}
    ${all.length ? `<div class="hero"><div class="acc-areas" style="width:${Math.round(total * k)}px">
      ${rows.map(([r, row]) => `<div class="acc-row">${sorted(row.zones).map(([z, zone]) => `<button type="button" class="acc-area ${z === areaSel ? 'sel' : ''}" data-area="${z}" data-row="${r}"
        style="margin-left:${Math.round((+zone.left || 0) * k)}px;margin-top:${Math.round((+zone.top || 0) * k)}px;width:${Math.round(zone.width * k)}px;height:${Math.round(zone.height * k)}px;--ac:${rgbToHex(zone.color)}"
        aria-label="${esc(t('acc.area', { n: zone.name || z }))}">${esc(zone.name && !/^\d+$/.test(zone.name) ? zone.name : '')}</button>`).join('')}</div>`).join('')}
    </div><span class="hint">${t('acc.hint')}</span></div>` : ''}
    <section>
      ${canFx || bright ? `<h2 class="section-title">${t('nav.light')}</h2>
      <div class="set-list">
        ${canFx ? ui.set(t('light.effect'), ui.select(sortFx(d.RGBModes.map((m) => [m, fxLabel(m)]), ['mousepad', 'stand', 'static']), p.RGBProfile || '', t('light.effect'), 'data-afx'), t('acc.fxHint')) : ''}
        ${bright ? ui.set(t('light.brightness'), ui.slider(0, 100, p.BrightnessSlider, t('light.brightness'), ' %', 1, 'data-abright')) : ''}
      </div>` : ''}
    </section>
    ${sel ? ui.side(paintCard({ title: t('acc.area', { n: sel.zone.name || sel.z }), sub: '', color: rgbToHex(sel.zone.color),
      scopes: [['0', t('acc.thisArea')], ['1', t('acc.thisRow')], ['2', t('acc.allAreas')]], scope: '0' })
      + (has(dev, 'SaveDeviceProfile') ? `<div class="actions"><button type="button" class="btn" data-asave>${t('acc.saveProfile')}</button></div>` : '')) : ''}`);
  const rerender = () => renderLight(dev, store.data[dev.serial]);
  const after = async () => { await refreshDevice(dev.serial); rerenderNav(); rerender(); };
  $$('[data-area]').forEach((b) => b.addEventListener('click', () => { areaSel = b.dataset.area; rerender(); }));
  $('[data-afx]')?.addEventListener('change', async (e) => { if (await act(api.setColor(dev.serial, 0, e.target.value))) await after(); });
  let bt = null;
  $('[data-abright]')?.addEventListener('input', (e) => { clearTimeout(bt); bt = setTimeout(() => act(api.setBrightness(dev.serial, +e.target.value)), 300); });
  if (sel) bindPaintCard($('#main .side'), async (color, scope) => {
    const c = hexToRgb(color);
    if (await act(post('/api/misc/color', { deviceId: dev.serial, areaId: +sel.z, areaOption: +scope, color: { red: c.red, green: c.green, blue: c.blue } }))) await after();
  });
  $('[data-asave]')?.addEventListener('click', () => act(post('/api/keyboard/profile/save', { deviceId: dev.serial, keyboardProfileName: '0', new: false }), t('acc.saved')));
}
