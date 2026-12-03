// Headsets: lighting (effect, brightness, zone colours), equalizer, audio / microphone and key assignment.
// Each control appears only when the driver has the matching method and sends the same request as the classic
// headset pages (static/js/headset.js). The equalizer and the zone-colour page are shared with the controller
// and the ST100 stand.
import { $, $$, esc, ui, mount, act } from '../core.js';
import { t, fxName, tName, sortFx } from '../i18n.js';
import { api, post, rgbToHex, hexToRgb } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { head } from './device.js';
import { runEffect, peripheralEffectCard, bindSavedEffectCard } from '../effects.js';
import { renderAssign } from './mouse.js';
import { peripheralLightArt } from './lighting-art.js';
import { croppedDrawing, drawingName, drawingSvg } from './device-art.js';
import { bindDrawingButtons } from './device-buttons.js';
import { viewSwitchHtml, bindRgbViewSwitch, viewPicker, viewDetails } from './view-style.js';

export const has = (dev, m) => (dev.methods || []).includes(m);
const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);
const prof = (d) => d.DeviceProfile || {};
const rgb3 = (hex) => { const c = hexToRgb(hex); return { red: c.red, green: c.green, blue: c.blue }; };

const audioRows = (dev, d) => ['UpdateSidetone', 'UpdateSidetoneValue', 'UpdateMuteIndicator', 'UpdateActiveNoiseCancellation', 'UpdateWheelOption'].some((m) => has(dev, m));
export const lightAvailable = (dev, d, zonesMethod) => (has(dev, 'UpdateRgbProfile') && Array.isArray(d.RGBModes) && d.RGBModes.length) || (has(dev, zonesMethod) && Object.keys(prof(d).ZoneColors || {}).length);

export function headsetSections(dev, d) {
  const p = prof(d), s = [];
  if (lightAvailable(dev, d, 'SaveHeadsetZoneColors')) s.push({ id: 'light', label: t('nav.light') });
  if (has(dev, 'UpdateEqualizer') && Object.keys(p.Equalizers || {}).length) s.push({ id: 'eq', label: t('nav.eq') });
  if (audioRows(dev, d)) s.push({ id: 'audio', label: t('nav.audio') });
  if (has(dev, 'UpdateDeviceKeyAssignment') && Object.keys(d.KeyAssignment || {}).length) s.push({ id: 'keys', label: t('nav.keys') });
  return s;
}
const fxLabel = (m) => (['headset', 'controller', 'mouse', 'mousepad', 'stand'].includes(m) ? t('mouse.custom') : fxName(m));

export async function render({ dev, sec }) {
  const d = store.data[dev.serial] || {};
  if (d.Connected === false) { mount(`hs-${dev.serial}-off`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1">${t('hs.offline')}</p>`); return; }
  if (sec === 'eq') return renderEq(dev, d, '/api/headset/equalizer');
  if (sec === 'audio') return renderAudio(dev, d);
  if (sec === 'keys') {
    const renderKeys = async () => {
      const route = location.hash, current = store.data[dev.serial] || {};
      const hero = await wheelDrawing(dev, current);
      if (location.hash === route) return renderAssign(dev, current, {
        url: '/api/headset/updateKeyAssignment', release: true, key: 'headset', hero, rerender: renderKeys
      });
    };
    return renderKeys();
  }
  return renderZoneLight(dev, d, { zonesMethod: 'SaveHeadsetZoneColors', zonesUrl: '/api/headset/zoneColors' });
}

async function wheelDrawing(dev, d) {
  const wheel = sorted(d.KeyAssignment).find(([, a]) => /^scroll press$/i.test(a.name));
  if (drawingName(dev) !== 'hs80' || !wheel) return null;
  const svg = await drawingSvg('hs80');
  if (!svg) return null;
  const [id, assignment] = wheel, label = tName('cbtn', assignment.name);
  return {
    html: `<div class="hero"><div class="device-preview device-preview-svg" data-headset-wheel>
      ${croppedDrawing(svg, '158 18 2045 1080')}
      </div></div>`,
    bind(onPick) {
      const root = $('[data-headset-wheel] svg');
      if (!root) return;
      root.removeAttribute('aria-hidden');
      root.setAttribute('aria-label', dev.product);
      root.insertAdjacentHTML('beforeend', `<g class="om-lines" aria-hidden="true">
        <path d="M1870 821H1950" fill="none" stroke="currentColor" opacity=".6" vector-effect="non-scaling-stroke"/>
        <text x="1970" y="821" font-size="35" fill="currentColor" dominant-baseline="central">${esc(label)}</text></g>`);
      bindDrawingButtons(root, [{
        id, label, shapes: [{ part: '#lautstaerkerad' }],
        selected: Boolean($(`[data-mk="${id}"].sel`))
      }], onPick);
    }
  };
}

/* ---------------------------------------------- lighting with zone colours (headset, controller) ---------------------------------------------- */
export async function renderZoneLight(dev, d, { zonesMethod, zonesUrl }) {
  const p = prof(d);
  const canFx = has(dev, 'UpdateRgbProfile') && Array.isArray(d.RGBModes) && d.RGBModes.length;
  const effect = p.RGBProfile || '';
  const fxOpts = canFx ? sortFx(d.RGBModes.map((m) => [m, fxLabel(m)]), ['headset', 'controller', 'mouse', 'mousepad', 'stand']) : [];
  const zones = sorted(p.ZoneColors);
  const canZones = has(dev, zonesMethod) && zones.length;
  const route = location.hash;
  const [profiles, art] = await Promise.all([
    canFx ? api.rgbProfiles(dev.serial).then((r) => r.profiles || {}).catch(() => ({})) : {},
    dev.category === 'headset' ? peripheralLightArt(dev, zones.map(([k, z]) => [k, z.Name || '']),
      Object.fromEntries(zones.map(([k, z]) => [k, tName('zone', z.Name || k)]))) : null
  ]);
  if (location.hash !== route) return;
  const bright = typeof p.BrightnessSlider === 'number' && has(dev, 'ChangeDeviceBrightnessValue');
  const brightness = p.BrightnessSlider;
  const editor = canFx && has(dev, 'UpdateRgbProfileData') ? peripheralEffectCard(effect, profiles[effect], true) : '';
  mount(`zl-${dev.serial}`, `
    ${head(dev, canFx ? viewSwitchHtml() : '')}
    ${art?.html || ''}
    <section class="rgb-controls">
      ${canFx || bright ? `<h2 class="section-title">${t('nav.light')}</h2>
      <div class="set-list">
        ${canFx ? viewPicker(fxOpts.some(([v]) => v === effect) ? fxOpts : [[effect, fxLabel(effect)], ...fxOpts], effect, t('light.effect'), 'data-zfx') : ''}
        ${bright ? ui.set(t('light.brightness'), ui.slider(0, 100, brightness, t('light.brightness'), ' %', 1, 'data-zbright')) : ''}
      </div>` : ''}
      ${canZones ? `<h2 class="section-title">${t('mouse.zones')}</h2>
      <div class="rows" data-zones>${zones.map(([k, z]) => `<div class="lrow" data-zone="${k}" style="cursor:default">
          <span class="cpick" style="background:${rgbToHex(z.Color)}"><input type="color" value="${rgbToHex(z.Color)}" data-zcol="${k}" aria-label="${esc(tName('zone', z.Name || k))}"></span>
          <span class="name">${esc(tName('zone', z.Name || `#${+k + 1}`))}</span><span class="end"></span></div>`).join('')}</div>
      <div class="actions" style="padding:12px 2px 0"><button type="button" class="btn primary" data-zsave>${t('mouse.saveZones')}</button></div>` : ''}
    </section>
    ${ui.side(`<p class="small">${t('hs.zonesHint')}</p>${editor ? viewDetails(t('light.advanced'), `<div class="view-effect-form" data-zfx-settings>${editor}</div>`) : ''}`)}`);
  bindRgbViewSwitch();
  const field = (key) => $(`#main [data-zcol="${CSS.escape(key)}"]`);
  const staticColor = effect === 'static' && profiles.static?.start;
  art?.bind((key) => {
    if (effect === 'off') return null;
    if (staticColor) return rgbToHex(staticColor);
    return field(key)?.value ?? rgbToHex(p.ZoneColors?.[key]?.Color);
  }, canZones ? (key) => {
    const input = field(key);
    if (input) { try { input.showPicker(); } catch { input.click(); } }
  } : null);
  $$('#main [data-zcol]').forEach((i) => i.addEventListener('input', () => {
    i.parentElement.style.background = i.value;
    art?.paint(i.dataset.zcol, i.value);
  }));
  const rerender = () => renderZoneLight(dev, store.data[dev.serial], { zonesMethod, zonesUrl });
  const brightnessField = $('[data-zbright]');
  const after = async () => { await refreshDevice(dev.serial); rerenderNav(); if (location.hash === route) await rerender(); };
  $('[data-zfx]')?.addEventListener('change', async (e) => { if (await act(api.setColor(dev.serial, 0, e.target.value))) await after(); });
  let bt = null;
  brightnessField?.addEventListener('input', (e) => { clearTimeout(bt); bt = setTimeout(() => act(api.setBrightness(dev.serial, +e.target.value)), 300); });
  $('[data-zsave]')?.addEventListener('click', async () => {
    const colorZones = Object.fromEntries($$('[data-zcol]').map((i) => [i.dataset.zcol, rgb3(i.value)]));
    if (await act(post(zonesUrl, { deviceId: dev.serial, colorZones }))) await after();
  });
  // live preview of software effects on the zone swatches (one LED per zone, in zone order)
  let preview;
  if (canFx && canZones && profiles[effect] && !['headset', 'off'].includes(effect)) {
    const n = effect === 'static' ? zones.length : +d.ChangeableLedChannels || +d.LEDChannels || zones.length;
    const indices = new Map(zones.map(([key], i) => [key, i]));
    preview = runEffect($('#main [data-zones]'), '[data-zone] .cpick', () => ({ id: effect, profile: profiles[effect] }), (el, c) => {
      el.style.background = c;
      art?.paint(el.closest('[data-zone]').dataset.zone, c);
    },
      { deviceBrightness: bright ? brightness / 100 : null, unlit: 'transparent',
        ledOf: (el) => {
          const index = indices.get(el.closest('[data-zone]').dataset.zone);
          return index < n ? { group: 'zones', index, n } : null;
        } });
  }
  bindSavedEffectCard($('[data-zfx-settings]'), dev.serial, effect, profiles[effect], () => preview?.reset());
}

/* ------------------------------------------------------- equalizer (headsets, ST100) ------------------------------------------------------- */
export function renderEq(dev, d, url) {
  const bands = sorted(prof(d).Equalizers);
  const W = 100, H = 100, path = (vals) => vals.map((v, i) => `${i ? 'L' : 'M'}${((i + 0.5) * (W / vals.length)).toFixed(2)} ${(H / 2 - (v / 12) * (H / 2)).toFixed(2)}`).join(' ');
  mount(`eq-${dev.serial}`, `
    ${head(dev)}
    <section style="grid-column:1/-1;max-width:760px;width:100%;margin:16px auto 0">
      <h2 class="section-title">${t('nav.eq')}</h2>
      <div class="eq-wrap">
        <svg class="eq-line" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          <line x1="0" x2="100" y1="50" y2="50" stroke="rgba(255,255,255,.08)" vector-effect="non-scaling-stroke"/>
          <path data-eq-path d="${path(bands.map(([, b]) => +b.Value || 0))}" fill="none" stroke="var(--accent)" stroke-width="1.5" vector-effect="non-scaling-stroke" opacity=".7"/>
        </svg>
        <div class="eq" style="grid-template-columns:repeat(${bands.length},1fr)">${bands.map(([k, b]) => `<div class="eq-band">
          <output data-eqo="${k}">${+b.Value > 0 ? '+' : ''}${+b.Value || 0}</output>
          <input type="range" min="-12" max="12" step="1" value="${+b.Value || 0}" data-eq="${k}" aria-label="${esc(b.Name)} Hz">
          <span>${esc(b.Name)}</span></div>`).join('')}</div>
      </div>
      <p class="hint" style="text-align:center">${t('hs.eqHint')}</p>
      <div class="actions" style="justify-content:center"><button type="button" class="btn" data-eq-flat>${t('hs.eqFlat')}</button><button type="button" class="btn primary" data-eq-save>${t('adv.save')}</button></div>
    </section>`);
  const upd = () => {
    const vals = $$('[data-eq]').map((r) => +r.value);
    $$('[data-eq]').forEach((r) => { $(`[data-eqo="${r.dataset.eq}"]`).textContent = `${+r.value > 0 ? '+' : ''}${r.value}`; });
    $('[data-eq-path]').setAttribute('d', path(vals));
  };
  $$('[data-eq]').forEach((r) => r.addEventListener('input', upd));
  $('[data-eq-flat]').addEventListener('click', () => { $$('[data-eq]').forEach((r) => { r.value = 0; r.dispatchEvent(new Event('input')); }); });
  $('[data-eq-save]').addEventListener('click', async () => {
    // as the classic page: all ten bands by their number
    const equalizers = Object.fromEntries($$('[data-eq]').map((r) => [r.dataset.eq, +r.value]));
    if (await act(post(url, { deviceId: dev.serial, equalizers }))) await refreshDevice(dev.serial);
  });
}

/* ----------------------------------------------------------- audio and microphone ----------------------------------------------------------- */
function renderAudio(dev, d) {
  const p = prof(d), rows = [];
  const opts = (map, prefix) => sorted(map).map(([k, v]) => [k, tName(prefix, v)]);
  if (has(dev, 'UpdateSidetone')) rows.push(ui.set(t('hs.sidetone'), ui.toggle(!!p.SideTone, t('hs.sidetone'), 'data-hside'), t('hs.sidetoneHint')));
  if (has(dev, 'UpdateSidetoneValue')) rows.push(ui.set(t('hs.sidetoneLevel'), ui.slider(1, 100, Math.max(1, +p.SideToneValue || 1), t('hs.sidetoneLevel'), ' %', 1, 'data-hsidev')));
  // classic toggle "Mic LED": checked = DisableMicIndicator, i.e. the LED stays off while the mic is active
  if (has(dev, 'UpdateMuteIndicator')) rows.push(ui.set(t('hs.micLedOff'), ui.toggle(!!p.DisableMicIndicator, t('hs.micLedOff'), 'data-hmic'), t('hs.micLedOffHint')));
  if (has(dev, 'UpdateActiveNoiseCancellation') && d.NoiseCancellations) rows.push(ui.set(t('hs.anc'), ui.select(opts(d.NoiseCancellations, 'anc'), String(p.NoiseCancellation ?? 0), t('hs.anc'), 'data-hanc'), t('hs.ancHint')));
  if (has(dev, 'UpdateWheelOption') && d.WheelOptions) {
    rows.push(ui.set(t('hs.wheelLeft'), ui.select(opts(d.WheelOptions, 'wheel'), String(p.LeftWheel ?? ''), t('hs.wheelLeft'), 'data-hwheel="1"')));
    rows.push(ui.set(t('hs.wheelRight'), ui.select(opts(d.WheelOptions, 'wheel'), String(p.RightWheel ?? ''), t('hs.wheelRight'), 'data-hwheel="2"')));
  }
  mount(`hs-${dev.serial}-audio`, `
    ${head(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.audio')}</h2>
      <div class="set-list">${rows.join('')}</div>
    </section>`);
  const after = async () => { await refreshDevice(dev.serial); };
  const tog = (attr, url, key) => $(`[${attr}]`)?.addEventListener('change', async (e) => {
    if (!await act(post(url, { deviceId: dev.serial, [key]: e.target.checked ? 1 : 0 }))) { e.target.checked = !e.target.checked; return; }
    await after();
  });
  tog('data-hside', '/api/headset/sidetone', 'sideTone');
  tog('data-hmic', '/api/headset/muteIndicator', 'muteIndicator');
  $('[data-hsidev]')?.addEventListener('change', async (e) => { if (await act(post('/api/headset/sidetoneValue', { deviceId: dev.serial, sideToneValue: +e.target.value }))) await after(); });
  $('[data-hanc]')?.addEventListener('change', async (e) => { if (await act(post('/api/headset/anc', { deviceId: dev.serial, noiseCancellation: +e.target.value }))) await after(); });
  $$('[data-hwheel]').forEach((s) => s.addEventListener('change', async (e) => {
    if (await act(post('/api/headset/wheelOption', { deviceId: dev.serial, wheelId: +s.dataset.hwheel, wheelOption: +e.target.value }))) await after();
  }));
}
