// Cooling devices (LINK hub, Commander, Lighting Node, AIO ...): fans & pumps, lighting, LCD.
import { $, $$, esc, heat, chanHeatKind, ui, mount, poll, act, toast, balanceRows, fmtT, tUnit } from '../core.js';
import { t, fxName, tName, sortFx } from '../i18n.js';
import { api, post, rgbToHex, hexToRgb } from '../api.js';
import { store, refreshDevice, rerenderNav, go } from '../app.js';
import { channelsOf, chName, fanSvg, updateSpin, isPump, orderedGroups, fanBoard, bindFanBoard, isArranging, setArranging, clusterBanner, inlineRename } from './shared.js';
import { head } from './device.js';
import { identifyAttrs, identifySwitch, bindIdentify } from './identify.js';
import { runEffect, effectCard, bindEffectCard, paintCard, bindPaintCard, live, shownRgb } from '../effects.js';
import { tabsFor, overridePanel, timewarpPanel, probePanel, tabsHtml, bindTabs, advState } from './rgbextra.js';
import { loadCurves, profileOptions, profLabel, summaryCard, updateSummaryLive, miniCurve, renderCurveEditor, refreshLive, refreshDriver, curveSensors, liveMissing } from './curves.js';
import { drawingName } from './device-art.js';
import { coolingLightArt, towerLightArt } from './lighting-art.js';
import { bindRgbViewSwitch, viewPicker, viewDetails } from './view-style.js';

let stopPoll = null;
export const sel = {};        // serial -> selected channelId (the overview preselects a tapped tile)
const rgbCache = {};

export async function render({ dev, sec, sub = [] }) {
  stopPoll?.();
  if (sec === 'lcd') return (await import('./lcd.js')).render({ dev });
  if (sec === 'ports') return (await import('./ports.js')).render({ dev });
  await loadCurves(true);
  rgbCache[dev.serial] ||= await api.rgbProfiles(dev.serial).catch(() => ({}));
  if (sec === 'light') return renderLight(dev);
  // fan curve editor of one fan or of all fans: #/d/<serial>/fans/edit/<channel|all>
  if (sub[0] === 'edit') return renderCurveEditor(dev, sub[1], assignFor(dev));
  await Promise.all([refreshLive(selectedSensors(dev)), refreshDriver(dev.serial)]);
  return renderFans(dev);
}

// assignment of a speed profile: one channel, or all fans ("all" = bulk method or channel by channel)
const curveFanIds = (dev) => fanChannels(store.data[dev.serial]).filter((c) => !pumpModes(c).length).map((c) => c.channelId);
const assignFor = (dev) => (scope, name, ch) => (scope === 'all' ? setAll(dev, 'speed', curveFanIds(dev), name) : act(api.setSpeed(dev.serial, ch, name)));
const openEditor = (dev, target) => go(`#/d/${encodeURIComponent(dev.serial)}/fans/edit/${target}`);

const fanChannels = (data) => channelsOf(data).filter((c) => c.HasSpeed && !c.IsVrmCooler);
// another fan or curve may read a sensor that was not asked for yet: read it before the card is drawn (no empty value)
const readMissing = async (dev) => { if (liveMissing(selectedSensors(dev))) await refreshLive(selectedSensors(dev)); };
// the sensor the side card of the selected fan shows (the fan rows only draw mini curves, no live value): only that reading is requested
const selectedSensors = (dev) => {
  const fans = fanChannels(store.data[dev.serial]), c = fans.find((x) => x.channelId === sel[dev.serial]) || fans[0];
  return c && !pumpModes(c).length ? curveSensors(c.profile) : [];
};
// stand-alone probes only: fans with a built-in sensor (LINK QX) already show their temperature in the fan row;
// their sensors stay selectable as curve source ("probe on this device")
const probeChannels = (data) => channelsOf(data).filter((c) => c.IsTemperatureProbe && c.HasTemps && !c.HasSpeed);
const fxLabel = (id) => (id === 'led' ? t('light.perLed') : fxName(id));
const has = (dev, m) => (dev.methods || []).includes(m);
// AIO pumps of the Hydro / Platinum / Elite / Corsair One family run fixed pump modes instead of a curve
const pumpModes = (c) => (c.PumpModes && typeof c.PumpModes === 'object' ? Object.entries(c.PumpModes).sort((a, b) => a[0] - b[0]).map(([, v]) => v) : []);

/* Where the lighting of a device lives:
   - a separate "rgbDevices" map (Commander Core / XT / Duo, Corsair One) with its own channel ids,
   - no channels at all, the device itself is lit (XC7 cooling block): one pseudo channel 0,
   - otherwise the normal channel map (LINK hub, Commander Pro, Lighting Node, AIOs). */
export function rgbSource(dev, data) {
  const rd = data?.rgbDevices;
  if (rd && typeof rd === 'object' && Object.keys(rd).length) return { list: channelsOf({ devices: rd }), meta: dev.rgbChannels || [], separate: true };
  if (!data?.devices && Array.isArray(data?.RGBModes) && data.RGBModes.length) {
    return { list: [{ channelId: 0, name: dev.product, _display: dev.product, rgb: data.DeviceProfile?.RGBProfile || 'static' }],
      meta: [{ key: '0', fields: { ChannelId: 0, LedChannels: data.LEDChannels || 0 } }], separate: true, device: true };
  }
  return { list: channelsOf(data), meta: dev.channels || [], separate: false };
}
const metaOf = (src, c) => src.meta.find((x) => String(x.fields.ChannelId ?? x.key) === String(c.channelId))?.fields || {};
const ledCount = (src, c) => +(metaOf(src, c).LedChannels || 0);

/* "all channels": one bulk call where the device has one, otherwise channel by channel
   (several drivers do not accept channel -1 for speed profiles) */
async function setAll(dev, kind, ids, value) {
  const call = kind === 'speed' ? api.setSpeed : api.setColor;
  if (has(dev, kind === 'speed' ? 'UpdateSpeedProfileBulk' : 'UpdateRgbProfileBulk')) return (await act(call(dev.serial, -1, value, ids))) && adaptersFollow(dev, kind, ids, value);
  for (const id of ids) {
    const r = await call(dev.serial, id, value).catch((e) => ({ message: e.message }));
    if (r?.status !== 1) { toast(r?.message || t('common.failed'), 'warn'); return false; }
  }
  if (!await adaptersFollow(dev, kind, ids, value)) return false;
  toast(t('common.saved'));
  return true;
}
// the devices on a LINK adapter run on their own profiles (SubDeviceRGBProfiles): the plain channel call leaves them
// (or turns them off), so an effect for "all" also goes to the adapters through their bulk call
async function adaptersFollow(dev, kind, ids, value) {
  if (kind !== 'rgb' || !has(dev, 'UpdateLinkAdapterRgbProfileBulk')) return true;
  for (const c of channelsOf(store.data[dev.serial]).filter((x) => x.IsLinkAdapter && x.ExternalAdapter && ids.includes(x.channelId))) {
    const r = await post('/api/color/linkAdapter/bulk', { deviceId: dev.serial, channelId: c.channelId, profile: value }).catch((e) => ({ message: e.message }));
    if (r?.status !== 1) { toast(r?.message || t('common.failed'), 'warn'); return false; }
  }
  return true;
}

/* ordered channel list following the user's arrangement (groups become headings) */
function ordered(dev, data, filter) {
  const { groups, rest } = orderedGroups(dev.serial, data);
  const all = [...groups.map((g) => [g.name, g.items]), [groups.length ? t('arrange.ungrouped') : '', rest]];
  const listed = new Set(all.flatMap(([, it]) => it.map((c) => c.channelId)));
  const extra = channelsOf(data).filter((c) => !listed.has(c.channelId) && filter(c));
  return [...all.map(([n, it]) => [n, it.filter(filter)]), ['', extra]].filter(([, it]) => it.length);
}

/* "12 devices on 2 ports" for hubs that report a port per channel */
function portsMeta(data) {
  const ch = channelsOf(data).filter((c) => !c.IsVrmCooler);
  const ports = new Set(ch.map((c) => c.portId).filter((p) => p !== undefined && p !== null));
  if (!ch.length) return '';
  return `<span>${ports.size > 1 ? t('fans.devicesPorts', { n: ch.length, p: ports.size }) : t('fans.devices', { n: ch.length })}</span>`;
}

/* ------------------------------ fans & pumps ------------------------------ */
// curves, fixed % and presets: pages/curves.js

/* A power supply on a LINK System Hub (channel IsPSU): output power and the rails, read-only. The rails come as maps
   keyed by position (0 = 3.3 V, 1 = 5 V, 2 = 12 V) of {Name, Value, ValueString}, the sum as powerOutString. */
const RAILS = ['3,3 V', '5 V', '12 V'];
function psuCard(c) {
  const keys = c.volts && typeof c.volts === 'object' ? Object.keys(c.volts).sort((a, b) => a - b) : [];
  const val = (m, k) => esc(m?.[k]?.ValueString ?? '–');
  return `<div class="psu-card" data-psu>
    <div class="stats"><div class="stat"><b data-psu-out>${esc(c.powerOutString || '–')}</b><span>W ${t('ov.output')}</span></div></div>
    ${keys.length ? `<div class="rail-mini"><span class="group-label">${t('psu.rails')}</span><span class="hint">${t('ov.voltage')}</span><span class="hint">${t('ov.current')}</span><span class="hint">${t('ov.power')}</span>
      ${keys.map((k) => `<span data-psu-rail="${esc(k)}" class="rm-name">${esc(RAILS[+k] || `#${+k + 1}`)}</span><span data-v>${val(c.volts, k)}<small class="u">V</small></span><span data-a>${val(c.amps, k)}<small class="u">A</small></span><span data-w>${val(c.watts, k)}<small class="u">W</small></span>`).join('')}
    </div>` : `<p class="small">${t('psu.noRails')}</p>`}
  </div>`;
}
function updatePsu(root, c) {
  if (!root || !c?.IsPSU) return;
  const set = (el, v) => { if (el && el.firstChild) el.firstChild.nodeValue = v; };
  set($('[data-psu-out]', root), c.powerOutString || '–');
  $$('[data-psu-rail]', root).forEach((n) => {
    const k = n.dataset.psuRail;
    set(n.nextElementSibling, c.volts?.[k]?.ValueString ?? '–'); set(n.nextElementSibling?.nextElementSibling, c.amps?.[k]?.ValueString ?? '–');
    set(n.nextElementSibling?.nextElementSibling?.nextElementSibling, c.watts?.[k]?.ValueString ?? '–');
  });
}

function renderArrange(dev) {
  mount(`fans-${dev.serial}-arrange`, `
    ${head(dev, portsMeta(store.data[dev.serial]))}
    <section style="grid-column:1/-1;padding-top:8px" data-board-root>
      <div class="group-head"><h2>${t('arrange.start')}</h2><span class="arrange-bar" data-arrange-bar></span></div>
      <div data-board>${fanBoard(dev, true)}</div>
    </section>`, 'wide');
  const root = $('[data-board-root]');
  bindFanBoard(root, dev, () => (isArranging(dev.serial) ? renderArrange(dev) : renderFans(dev)));
}

function renderFans(dev) {
  // one live poll per page: a redraw (other fan selected, setting changed) replaces the previous one
  stopPoll?.(); stopPoll = null;
  if (isArranging(dev.serial)) return renderArrange(dev);
  const data = store.data[dev.serial], fans = fanChannels(data);
  if (!fans.length) { mount(`fans-${dev.serial}`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1">${t('fans.none')}</p>`); return; }
  sel[dev.serial] ??= fans[0].channelId;
  const s = fans.find((c) => c.channelId === sel[dev.serial]) || fans[0];
  const groups = ordered(dev, data, (c) => c.HasSpeed && !c.IsVrmCooler);
  const canLabel = (dev.methods || []).includes('UpdateDeviceLabel');
  // options of the speed select: the pump modes of an AIO pump, otherwise the speed profiles (presets, fixed %, own curves)
  const speedOpts = (c) => (pumpModes(c).length ? pumpModes(c).map((m) => [m, tName('pump', m)]) : profileOptions(c.profile, dev));
  const curveFans = fans.filter((c) => !pumpModes(c).length);
  const sPump = pumpModes(s).length > 0;
  const opModes = s.operatingModes && typeof s.operatingModes === 'object' ? Object.entries(s.operatingModes).sort((a, b) => a[0] - b[0]) : [];
  const probes = probeChannels(data);
  // the VRM cooler module of an AIO pump is a channel of its own (IsVrmCooler): a row under its pump, with the speed
  // profile the classic page offers as "VRM profile" (POST /api/speed with the VRM channel id) and the rpm
  const vrms = channelsOf(data).filter((c) => c.IsVrmCooler && c.HasSpeed), vrmShown = new Set();
  const vrmRow = (c) => `<div class="fan-row vrm-row" data-vrm="${c.channelId}">
          ${fanSvg(c)}
          <span class="name">${esc(chName(c))}<small>${esc(c.name && c.name !== chName(c) ? c.name : t('fans.vrm'))}</small></span>
          <span class="rpm" data-rpm>${c.rpm ?? 0}<small class="u">${t('unit.rpm')}</small></span>
          <span class="temp" style="color:var(--muted)">${fmtT(0)}<small class="u">${tUnit()}</small></span>
          <span class="fan-prof">${miniCurve(c.profile, false)}${ui.select(profileOptions(c.profile, dev), c.profile, t('fans.vrmCurve'), `data-prof="${c.channelId}"`)}</span>
        </div>`;
  const vrmAfter = (pump) => {
    const v = pump.HasVrmCooler ? vrms.find((x) => x.channelId === pump.VrmCoolerChannelId) : null;
    if (!v) return '';
    vrmShown.add(v.channelId); return vrmRow(v);
  };
  mount(`fans-${dev.serial}`, `
    ${head(dev, portsMeta(data))}
    <div class="hero">
      <div class="fan-strip" role="group" aria-label="${t('fans.pick')}">${groups.flatMap(([, it]) => it).map((c) => `<button type="button" class="fan-tile" data-ch="${c.channelId}" aria-pressed="${c.channelId === s.channelId}"><span class="ring">${fanSvg(c, 32, 1.1)}</span>${esc(chName(c))}</button>`).join('')}</div>
      <div class="hero-actions">
        <button type="button" class="btn small" data-arrange-open>${canLabel ? t('arrange.openRename') : t('arrange.start')}</button>
      </div>
    </div>
    <section>
      ${curveFans.length > 1 ? `<h2 class="section-title">${t('fans.all')}</h2>
      <div class="set-list">${ui.set(t('fans.allTo'), `${ui.select([['', '–'], ...profileOptions(undefined, dev)], curveFans.every((c) => c.profile === curveFans[0].profile) ? curveFans[0].profile : '', t('fans.allTo'), 'data-all-prof')}
        <button type="button" class="btn small" data-edit-all>${t('curve.editAll')}</button>`,
        curveFans.every((c) => c.profile === curveFans[0].profile) ? '' : t('fans.mixed'))}</div>
      <h2 class="section-title">${t('fans.single')}</h2>` : `<h2 class="section-title">${t('nav.fans')}</h2>`}
      <div class="rows">${groups.map(([name, it]) => `${name ? `<div class="row-group-title">${esc(name)}</div>` : ''}${it.map((c) => `
        <div class="fan-row ${c.channelId === s.channelId ? 'sel' : ''}" data-ch="${c.channelId}">
          ${fanSvg(c)}
          <span class="name">${esc(chName(c))}${c.name && c.name !== chName(c) ? `<small>${esc(c.name)}</small>` : ''}</span>
          <span class="rpm" data-rpm>${c.rpm ?? 0}<small class="u">${t('unit.rpm')}</small></span>
          <span class="temp" data-temp style="color:${heat(c.temperature, chanHeatKind(c))}">${fmtT(c.temperature)}<small class="u">${tUnit()}</small></span>
          <span class="fan-prof">${pumpModes(c).length ? '<span class="cv-mini"></span>' : miniCurve(c.profile, isPump(c))}${ui.select(speedOpts(c), c.profile, pumpModes(c).length ? t('fans.pumpMode') : t('fans.curve'), `data-prof="${c.channelId}"`)}</span>
        </div>${vrmAfter(c)}`).join('')}`).join('')}${vrms.filter((v) => !vrmShown.has(v.channelId)).map(vrmRow).join('')}</div>
      ${probes.length ? `<h2 class="section-title">${t('fans.probes')}</h2>
      <div class="rows">${probes.map((c) => `<div class="fan-row probe-row" data-probe="${c.channelId}">
          <span></span><span class="name">${esc(chName(c))}${c.name && c.name !== chName(c) ? `<small>${esc(c.name)}</small>` : ''}</span><span></span>
          <span class="temp" data-temp style="color:${heat(c.temperature, chanHeatKind(c))}">${fmtT(c.temperature)}<small class="u">${tUnit()}</small></span><span></span></div>`).join('')}</div>` : ''}
    </section>
    ${ui.side(`
      <div class="cv-sum-head"><h3>${esc(chName(s))}<span class="sub-t"> · ${esc(sPump ? tName('pump', s.profile) : profLabel(s.profile))}</span></h3>
        ${sPump ? '' : `<button type="button" class="cv-wrench" data-cv-edit aria-label="${esc(t('curve.edit'))}" title="${esc(t('curve.edit'))}"><svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path transform="matrix(-1 0 0 1 24 0)" d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg></button>`}</div>
      ${sPump ? `<p class="small">${t('fans.pumpModeHint')}</p>
      <div class="stats">
        <div class="stat"><b data-s-rpm>${s.rpm ?? 0}</b><span>${t('unit.rpm')}</span></div>
        <div class="stat"><b data-s-temp style="color:${heat(s.temperature, chanHeatKind(s))}">${fmtT(s.temperature)}</b><span>${tUnit()}</span></div>
        <div class="stat"><b>${esc(tName('pump', s.profile))}</b><span>${t('fans.pumpMode')}</span></div>
      </div>` : summaryCard(dev, s)}
      ${s.HasGpuSpeed || s.HasGpuTemperatures ? `<div class="stats" style="margin-top:10px">
        ${s.HasGpuSpeed ? `<div class="stat"><b data-s-gpurpm>${s.gpuRpm ?? 0}</b><span>${t('fans.gpuPump')}</span></div>` : ''}
        ${s.HasGpuTemperatures ? `<div class="stat"><b data-s-gputemp style="color:${heat(s.gpuTemperature, 'liquid')}">${fmtT(s.gpuTemperature)}</b><span>${t('fans.gpuLiquid')} ${tUnit()}</span></div>` : ''}
      </div>` : ''}
      ${s.IsPSU ? psuCard(s) : ''}
      ${opModes.length ? `<div class="field-row" style="margin-top:12px">${t('fans.opMode')} ${ui.select(opModes, String(s.headerMode ?? ''), t('fans.opMode'), 'data-opmode')}</div>
      <p class="small">${t('fans.opModeHint')}</p>` : ''}`)}`);
  const rerender = () => renderFans(dev);
  const after = async () => { await refreshDevice(dev.serial); await readMissing(dev); rerender(); };
  balanceRows($('#main .fan-strip'));
  // click: show the setting of that fan; double click: open the curve editor (not for AIO pump modes)
  $$('#main [data-ch]').forEach((el) => {
    el.addEventListener('click', async (e) => {
      if (e.target.closest('select')) return;
      sel[dev.serial] = +el.dataset.ch;
      await readMissing(dev);
      rerender();
    });
    el.addEventListener('dblclick', (e) => {
      if (e.target.closest('select')) return;
      const c = fans.find((x) => x.channelId === +el.dataset.ch);
      if (c && !pumpModes(c).length) openEditor(dev, c.channelId);
    });
  });
  $('[data-cv-edit]')?.addEventListener('click', () => openEditor(dev, s.channelId));
  $('[data-edit-all]')?.addEventListener('click', () => openEditor(dev, 'all'));
  $$('[data-prof]').forEach((s2) => s2.addEventListener('change', async () => {
    if (await act(api.setSpeed(dev.serial, +s2.dataset.prof, s2.value))) await after();
  }));
  $('[data-all-prof]')?.addEventListener('change', async (e) => {
    if (!e.target.value) return;
    if (await setAll(dev, 'speed', curveFans.map((c) => c.channelId), e.target.value)) await after();
  });
  $('[data-opmode]')?.addEventListener('change', async (e) => {
    if (await act(post('/api/operatingMode', { deviceId: dev.serial, channelId: s.channelId, operatingMode: +e.target.value }))) { await refreshDevice(dev.serial); rerender(); }
  });
  $('[data-arrange-open]').addEventListener('click', () => { setArranging(dev.serial, true); renderArrange(dev); });
  stopPoll = poll(async () => {
    if (!document.body.contains($('#main .fan-row'))) return stopPoll?.();
    const [read, d] = await Promise.all([refreshLive(selectedSensors(dev)), refreshDevice(dev.serial), refreshDriver(dev.serial)]);
    live.cpu = read.cpu || live.cpu; live.gpu = read.gpu || live.gpu;   // what the temperature effect previews use
    const cur = channelsOf(d).find((c) => c.channelId === sel[dev.serial]);
    if (cur) updateSummaryLive($('#main [data-cv-sum]'), dev, cur);
    channelsOf(d).forEach((c) => {
      const pr = $(`#main .fan-row[data-probe="${c.channelId}"] [data-temp]`);
      if (pr) { pr.firstChild.nodeValue = fmtT(c.temperature); pr.style.color = heat(c.temperature, chanHeatKind(c)); }
      if (c.channelId === sel[dev.serial]) {
        const gr = $('[data-s-gpurpm]'); if (gr) gr.textContent = c.gpuRpm ?? 0;
        const gt = $('[data-s-gputemp]'); if (gt) { gt.textContent = fmtT(c.gpuTemperature); gt.style.color = heat(c.gpuTemperature, 'liquid'); }
      }
      updateSpin($(`#main .fan-tile[data-ch="${c.channelId}"] g.rot`), c.rpm);
      const vr = $(`#main .fan-row[data-vrm="${c.channelId}"]`);
      if (vr) { updateSpin($('g.rot', vr), c.rpm); $('[data-rpm]', vr).firstChild.nodeValue = c.rpm ?? 0; }
      const row = $(`#main .fan-row[data-ch="${c.channelId}"]`); if (!row) return;
      updateSpin($('g.rot', row), c.rpm);
      $('[data-rpm]', row).firstChild.nodeValue = c.rpm ?? 0;
      const tp = $('[data-temp]', row); tp.firstChild.nodeValue = fmtT(c.temperature); tp.style.color = heat(c.temperature, chanHeatKind(c));
      if (c.channelId === sel[dev.serial]) {
        const b = $('[data-s-rpm]'); if (b) b.textContent = c.rpm ?? 0;
        const tt = $('[data-s-temp]'); if (tt) { tt.textContent = fmtT(c.temperature); tt.style.color = heat(c.temperature, chanHeatKind(c)); }
        if (c.IsPSU) updatePsu($('#main [data-psu]'), c);
      }
    });
  }, 2000);
}

/* ------------------------------ lighting ------------------------------ */
const ledSel = new Set([0]);
let ledFor = null;
const subSel = {};            // "serial:channel" of a LINK adapter -> chosen device on it (override, per LED)

// a fan seen from the front: its LEDs as a ring of dots, blades faint in the middle
function ledRing(c, n, cols) {
  const r = 19, k = Math.max(1, Math.min(n || 16, 34));
  return `<svg width="50" height="50" viewBox="0 0 50 50" aria-hidden="true">
    <g transform="translate(25 25) scale(.62)" opacity=".35">${fanSvg(c, 40, 1.4, 'var(--text-2)').replace(/<\/?svg[^>]*>/g, '')}</g>
    ${Array.from({ length: k }, (_, i) => { const a = (i / k) * Math.PI * 2 - Math.PI / 2; return `<circle class="fled" data-li="${i}" data-n="${k}" cx="${(25 + Math.cos(a) * r).toFixed(1)}" cy="${(25 + Math.sin(a) * r).toFixed(1)}" r="${k > 24 ? 1.9 : 2.6}" fill="${cols?.[i] || 'var(--dim)'}"/>`; }).join('')}
  </svg>`;
}

/* Hardware lighting: what the controller shows on its own while OpenLinkHub is not running.
   Lighting Node Core / Pro: one hardware mode (POST /api/color/hardware).
   LT100: a list of hardware effects with their own colours, speed and direction; one of them is active
   (POST /api/devices/setHardwareLight, edit with getHardwareLights / setHardwareLights, as the classic page). */
const hwSel = {};
async function hardwareLights(dev, data) {
  const none = { rows: '', editor: '', bind() {} }, p = data.DeviceProfile || {};
  if (has(dev, 'UpdateHardwareRgbProfile') && data.HardwareModes && Object.keys(data.HardwareModes).length) {
    const opts = Object.entries(data.HardwareModes).sort((a, b) => a[0] - b[0]).map(([k, v]) => [k, tName('hwm', v)]);
    return {
      rows: ui.set(t('light.hardware'), ui.select(opts, String(p.HardwareMode ?? ''), t('light.hardware'), 'data-hwmode'), t('light.hardwareHint')),
      editor: '',
      bind(after) { $('[data-hwmode]')?.addEventListener('change', async (e) => { if (await act(post('/api/color/hardware', { deviceId: dev.serial, hardwareLight: +e.target.value }))) await after(); }); }
    };
  }
  if (!has(dev, 'SetHardwareLight') || !has(dev, 'GetHardwareLights')) return none;
  const lights = await post('/api/devices/getHardwareLights', { deviceId: dev.serial }).then((r) => (r.status === 1 ? r.data || {} : {})).catch(() => ({}));
  const keys = Object.keys(lights).sort((a, b) => a - b);
  if (!keys.length) return none;
  const names = keys.map((k) => [k, tName('hwm', lights[k].name || k)]);
  const active = String(p.HardwareLight ?? keys[0]);
  if (!keys.includes(hwSel[dev.serial])) hwSel[dev.serial] = keys.includes(active) ? active : keys[0];
  const k = hwSel[dev.serial], L = lights[k];
  const colors = L.noColor ? '' : `<div class="field-row">${t(L.singleColor ? 'fx.color' : 'light.startColor')} ${ui.color(rgbToHex(L.startColor), t('light.startColor'), '', 'data-hw-start')}</div>
    ${L.singleColor ? '' : `<div class="field-row">${t('light.endColor')} ${ui.color(rgbToHex(L.endColor), t('light.endColor'), '', 'data-hw-end')}</div>`}`;
  return {
    rows: ui.set(t('light.hardware'), ui.select(names, active, t('light.hardware'), 'data-hwlight'), t('light.hardwareHint')),
    editor: `<div class="card" data-hw style="display:grid;gap:10px">
        <div class="field-row">${t('light.hardwareEffect')} ${ui.select(names, k, t('light.hardwareEffect'), 'data-hw-pick')}</div>
        ${colors}
        ${L.hasSpeed ? `<div class="field-row">${t('fx.speed')} ${ui.seg([['0', t('light.fast')], ['1', t('light.normal')], ['2', t('light.slow')]], String(L.speed ?? 1), t('fx.speed'), 'data-hw-speed')}</div>` : ''}
        ${L.hasDirection ? `<div class="field-row">${t('fx.direction')} ${ui.seg([['0', '←'], ['1', '→']], String(L.direction ?? 0), t('fx.direction'), 'data-hw-dir')}</div>` : ''}
        ${L.canAlternate ? `<div class="field-row">${t('fx.alternate')} ${ui.toggle(!!L.alternate, t('fx.alternate'), 'data-hw-alt')}</div>` : ''}
        <div class="actions"><button type="button" class="btn primary" data-hw-save>${t('adv.save')}</button></div>
      </div>`,
    bind(after) {
      $('[data-hwlight]')?.addEventListener('change', async (e) => { if (await act(post('/api/devices/setHardwareLight', { deviceId: dev.serial, hardwareLight: +e.target.value }))) await after(); });
      const box = $('[data-hw]'); if (!box) return;
      $$('input[type=color]', box).forEach((i) => i.addEventListener('input', () => { i.parentElement.style.background = i.value; }));
      $('[data-hw-pick]', box).addEventListener('change', (e) => { hwSel[dev.serial] = e.target.value; renderLight(dev); });
      const seg = (sel, def) => $(`${sel} button[aria-pressed="true"]`, box)?.dataset.v ?? def;
      $('[data-hw-save]', box).addEventListener('click', async () => {
        const start = $('[data-hw-start]', box)?.value || rgbToHex(L.startColor), end = $('[data-hw-end]', box)?.value || rgbToHex(L.endColor);
        const body = { deviceId: dev.serial, keyId: +k, startColor: hexToRgb(start), endColor: hexToRgb(end),
          alternateColors: !!$('[data-hw-alt]', box)?.checked, direction: +seg('[data-hw-dir]', L.direction ?? 0), speed: +seg('[data-hw-speed]', L.speed ?? 1) };
        if (await act(post('/api/devices/setHardwareLights', body))) await after();
      });
    }
  };
}

async function renderLight(dev) {
  const route = location.hash;
  const data = store.data[dev.serial], src = rgbSource(dev, data);
  // like the classic cards: RGB ports with LEDs; where the LED count is unknown, every channel with an RGB profile except probes
  // (the VRM cooler and the PSU of a LINK hub and a LINK adapter without devices have no LEDs: never a lighting channel;
  // a channel the driver reports with 0 LEDs, like the fans of the H60i / H100i RGB PRO XT, is none either)
  let rgbChans = src.list.filter((c) => typeof c.rgb === 'string' && c.rgb !== '' && !c.IsVrmCooler && !c.IsPSU && !(c.IsLinkAdapter && !(ledCount(src, c) > 0))
    && (ledCount(src, c) > 0 || (!('LedChannels' in metaOf(src, c)) && !c.IsTemperatureProbe)));
  const canFx = has(dev, 'UpdateRgbProfile'), canLed = has(dev, 'ProcessSetLedData');
  if (!rgbChans.length) { mount(`light-${dev.serial}`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1">${t('light.none')}</p>`); return; }
  // a device that can neither switch effects nor colour single LEDs (Hydro: its one static colour and the brightness) is
  // one lighting target for the whole device, not a list of channels that would each look adjustable
  const deviceWide = !canFx && !canLed && !src.separate;
  const deviceLeds = rgbChans.reduce((sum, c) => sum + ledCount(src, c), 0);
  if (deviceWide) rgbChans = [{ ...rgbChans[0], label: '', _display: dev.product }];
  const leds = (c) => (deviceWide ? deviceLeds : ledCount(src, c));
  sel[dev.serial] = rgbChans.some((c) => c.channelId === sel[dev.serial]) ? sel[dev.serial] : rgbChans[0].channelId;
  const s = rgbChans.find((c) => c.channelId === sel[dev.serial]);
  // LINK adapter: the devices on it (SubDevices) each have their own effect, override and per-LED colours
  const subProfs = (c) => data.DeviceProfile?.SubDeviceRGBProfiles?.[c.channelId] || {};
  const subIds = (c) => Object.keys(c.SubDevices || {}).sort((a, b) => a - b);
  // the effect of a channel; an adapter whose devices run different effects has none ('')
  const effOf = (c) => {
    if (!c.IsLinkAdapter || !subIds(c).length) return c.rgb;
    const first = subProfs(c)[subIds(c)[0]];
    return subIds(c).every((k) => subProfs(c)[k] === first) ? first : '';
  };
  const adapter = !!s.IsLinkAdapter && subIds(s).length > 0;
  const subs = adapter ? subIds(s).map((k) => ({ id: +k, name: s.SubDevices[k].Name, total: +s.SubDevices[k].Total || 0 })) : [];
  const subKey = `${dev.serial}:${s.channelId}`;
  subSel[subKey] = subs.some((x) => x.id === subSel[subKey]) ? subSel[subKey] : (subs[0]?.id ?? 0);
  const sub = adapter ? subSel[subKey] : 0, subCur = subs.find((x) => x.id === sub), sFx = effOf(s);
  if (ledFor !== `${subKey}:${sub}`) { ledSel.clear(); ledSel.add(0); ledFor = `${subKey}:${sub}`; }
  const profiles = rgbCache[dev.serial]?.profiles || {};
  const modes = Object.keys(profiles).filter((m) => m !== 'led').sort((a, b) => fxName(a).localeCompare(fxName(b)));
  const fxOpts = sortFx([...(canLed ? [['led', t('light.perLed')]] : []), ...modes.map((m) => [m, fxName(m)])], ['led']);
  // per-LED colours of every channel (shown on the rings for "per LED" and "static")
  const ledData = Object.fromEntries(await Promise.all(rgbChans.map(async (c) => {
    const l = has(dev, 'ProcessGetLedData') ? await api.getLedData(dev.serial, c.channelId).catch(() => ({})) : {};
    return [c.channelId, Object.keys(l).sort((a, b) => a - b).map((k) => rgbToHex(l[k]))];
  })));
  const staticCol = rgbToHex(profiles.static?.start || { red: 255, green: 255, blue: 255 });
  const ringCols = (c) => {
    const n = leds(c) || ledData[c.channelId]?.length || 16, fx = effOf(c);
    if (fx === '') return [];   // an adapter whose devices run different effects: no single picture
    if (fx === 'led') return ledData[c.channelId];
    if (fx === 'static') return Array(n).fill(staticCol);
    if (fx === 'off') return Array(n).fill('#1c1d20');
    return null;   // animated by the effect engine
  };
  let ledCols = ledData[s.channelId] || [], n = leds(s) || ledCols.length || 16;
  if (adapter && subCur) {   // the per-LED colours of the chosen device on the adapter
    const l = has(dev, 'ProcessGetLedData') ? await api.getLedData(dev.serial, s.channelId, sub).catch(() => ({})) : {};
    ledCols = Object.keys(l).sort((a, b) => a - b).map((k) => rgbToHex(l[k])); n = subCur.total || ledCols.length || 1;
  }
  const groups = src.separate || deviceWide ? [['', rgbChans]] : ordered(dev, data, (c) => rgbChans.includes(c));
  const hw = await hardwareLights(dev, data);
  const brightness = data.DeviceProfile?.BrightnessSlider;
  // an adapter has no channel level override / probe: those belong to its devices (classic: only the per-device rows)
  const tabs = adapter ? tabsFor(dev, s).filter(([k]) => k === 'ov' || k === 'led') : tabsFor(dev, s);
  const effectLabel = t(adapter ? 'light.effectAll' : 'light.effect');
  const scopeLabel = rgbChans.length > 1 || adapter ? `${chName(s)} · ${effectLabel}` : effectLabel;
  const fxChoices = sFx === '' ? [['', t('light.mixed')], ...fxOpts] : fxOpts.some(([v]) => v === sFx) ? fxOpts : [[sFx, fxLabel(sFx)], ...fxOpts];
  // with the list of single devices the selected row carries the effect choice (no second row for it below the list)
  const fxInList = canFx && rgbChans.length > 1;
  const pickEffect = canFx && !fxInList ? viewPicker(fxChoices, sFx, scopeLabel, 'data-fx') : '';
  const panels = Object.fromEntries(await Promise.all(tabs.filter(([k]) => k !== 'led').map(async ([k]) => [k,
    k === 'ov' ? await overridePanel(dev.serial, s.channelId, adapter ? subProfs(s)[sub] : sFx, sub) : k === 'tw' ? await timewarpPanel(dev.serial, s.channelId) : await probePanel(dev.serial, s.channelId)])));
  // static colour: this fan (per LED) or all; a device without per-LED colours and an adapter (its LEDs belong to its devices) only "all"
  const scopeAll = canLed && !adapter;
  const staticCard = () => {
    const html = paintCard({ title: '', color: staticCol, scopes: scopeAll ? [['0', t('light.thisDevice')], ['2', t('light.all')]] : [['2', t('light.all')]], scope: scopeAll ? '0' : '2' })
      .replace('class="paint-head"', 'class="paint-head" hidden');
    return scopeAll ? html : html.replace('class="paint-scope"', 'class="paint-scope" hidden');   // one scope: nothing to choose
  };
  const sideBody = adapter && sFx === ''
    ? `<p class="small">${t('light.adapterMixed')}</p>`
    : sFx === 'led'
      ? `<p class="small">${t(canLed ? 'light.perLedNote' : 'light.ledGone')}</p>`
      : sFx === 'static'
        ? staticCard()
        : `<div data-fxcard style="display:grid;gap:12px">${effectCard(sFx, profiles[sFx]).replace(/<div class="fx-head">[\s\S]*?<\/div>/, '')}</div><p class="small">${t('light.fxShared')}</p>`;
  // the devices on the selected LINK adapter, each with its own effect
  const subSection = adapter ? `<h2 class="section-title">${t('light.adapterDevices', { name: esc(chName(s)) })}</h2>
      <div class="set-list">${subs.map((x) => { const cur = subProfs(s)[x.id] ?? '';
        return `<div ${identifyAttrs(dev, s, false, x.id)}>${ui.set(esc(x.name), ui.select(fxOpts.some(([v]) => v === cur) ? fxOpts : [[cur, fxLabel(cur)], ...fxOpts], cur, x.name, `data-sub-fx="${x.id}"`), t('light.leds', { n: x.total }))}</div>`; }).join('')}</div>` : '';
  // rename: a LINK hub's / hub channel's own label, or the label of an RGB port (cc, ccxt, cduo; deviceType 1)
  const canRename = !src.device && !deviceWide && has(dev, src.separate ? 'UpdateRGBDeviceLabel' : 'UpdateDeviceLabel');
  // a drawing only where there is no strip of channels to choose from (a device on its own, the LT100 with its towers):
  // on a hub the channels are chosen and coloured in the strip, a drawing of the chosen channel's device only repeated it
  const drawing = dev.template?.toLowerCase() === 'lt100.html' ? 'lt100'
    : src.device || deviceWide ? (/xd5/i.test(s.name || '') && metaOf(src, s).LCDSerial ? 'xd5-elite-lcd' : drawingName(dev, s.name) || drawingName(dev))
      : undefined;
  const towers = drawing === 'lt100';
  const art = towers ? await towerLightArt(dev, rgbChans.map((c) => ({
    id: c.channelId, label: chName(c), count: leds(c) || ledData[c.channelId]?.length || 16
  }))) : drawing ? await coolingLightArt(dev, drawing, n) : null;
  if (location.hash !== route) return;
  // LT100: the towers as a zone field left of the drawing (as the stand and the mousepads), the drawing shows their light bars
  const strip = groups.flatMap(([, it]) => it);
  const towerField = () => `<div class="acc-controls">
      <h2 class="section-title" id="lt-zones-title">${esc(t('mouse.zones'))}</h2>
      <div class="acc-zones lt-zones" role="group" aria-labelledby="lt-zones-title" style="--acc-columns:1">${strip.map((c) =>
        `<button type="button" class="acc-area" data-ch="${c.channelId}" ${identifyAttrs(dev, c, src.separate)} aria-pressed="${c.channelId === s.channelId}" title="${esc(chName(c))}" style="--ac:${ringCols(c)?.[0] || 'transparent'}">${esc(chName(c))}</button>`).join('')}</div>
    </div>`;
  mount(`light-${dev.serial}`, `
    ${head(dev)}${clusterBanner(dev)}
    ${towers && art ? `<div class="acc-stage">${towerField()}${art.html}</div>` : `${art?.html || ''}
    <div class="hero"><div class="fan-strip" role="group" aria-label="${t('fans.pick')}">${strip.map((c) => `<button type="button" class="fan-tile" data-ch="${c.channelId}" ${identifyAttrs(dev, c, src.separate)} aria-pressed="${c.channelId === s.channelId}"><span class="ring rgb">${ledRing(c, leds(c) || ledData[c.channelId]?.length, ringCols(c))}</span>${esc(chName(c))}</button>`).join('')}</div></div>`}
    <section class="rgb-controls">
      ${(canFx && rgbChans.length > 1) || typeof brightness === 'number' || hw.rows ? `<h2 class="section-title">${t(rgbChans.length > 1 ? 'light.allDevices' : 'light.device')}</h2>
      <div class="set-list">
        ${canFx && rgbChans.length > 1 ? ui.set(t('light.effectAll'), ui.select([['', '–'], ...fxOpts], rgbChans.every((c) => effOf(c) === effOf(rgbChans[0])) ? effOf(rgbChans[0]) : '', t('light.effectAll'), 'data-fx-all')) : ''}
        ${typeof brightness === 'number' ? ui.set(t('light.brightness'), ui.slider(0, 100, brightness, t('light.brightness'), ' %', 1, 'data-bright')) : ''}
        ${hw.rows}
      </div>` : ''}
      ${rgbChans.length > 1 ? `<h2 class="section-title">${t('light.single')}</h2>
      <div class="rows">${groups.map(([name, it]) => `${name ? `<div class="row-group-title">${esc(name)}</div>` : ''}${it.map((c) => {
        const inner = `<span class="swatch" data-sw="${c.channelId}" style="width:14px;height:14px;border-radius:50%;background:${ringCols(c)?.[0] || 'var(--dim)'}"></span>
          <span class="name">${esc(chName(c))}<small>${leds(c) ? t('light.leds', { n: leds(c) }) : esc(c.name || '')}</small></span>`;
        // the selected device: its effect to choose right in its row
        if (fxInList && c.channelId === s.channelId) return `
        <div class="lrow light-row sel" ${identifyAttrs(dev, c, src.separate)}>${inner}<span class="end">${ui.select(fxChoices, sFx, scopeLabel, 'data-fx')}</span></div>`;
        return `
        <button type="button" class="lrow light-row ${c.channelId === s.channelId ? 'sel' : ''}" data-ch="${c.channelId}" aria-pressed="${c.channelId === s.channelId}" ${identifyAttrs(dev, c, src.separate)}>
          ${inner}
          <span class="end">${esc(effOf(c) === '' ? t('light.mixed') : fxLabel(effOf(c)))}</span></button>`;
      }).join('')}`).join('')}</div>` : ''}
      ${pickEffect}
      ${adapter ? `<p class="hint">${t('light.adapterAllHint')}</p>` : ''}
      ${subSection}
      ${hw.editor ? viewDetails(t('light.hardwareEdit'), hw.editor) : ''}
    </section>
    ${ui.side(`
      <div class="paint-head"><span class="paint-chip" data-chip style="background:${ringCols(s)?.[0] || 'var(--dim)'}"></span><div><h3 data-chname>${esc(chName(s))}</h3><span class="small">${leds(s) ? t('light.leds', { n: leds(s) }) + ' · ' : ''}${esc(deviceWide ? dev.product : s.name || '')}</span></div>
        ${canRename ? `<button type="button" class="rn-btn" data-rename-ch aria-label="${esc(t('arrange.rename'))}" title="${esc(t('arrange.rename'))}"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 20h4L19 9l-4-4L4 16z"/></svg></button>` : ''}</div>
      ${identifySwitch(dev, 'light')}
      ${sideBody}
      ${deviceWide ? `<p class="small">${t('light.deviceWideNote')}</p>` : ''}
      ${tabs.length ? `<details class="adv view-details" data-view-details ${advState.open ? 'open' : ''}><summary>${t('light.advanced')}</summary><div data-adv>
        ${adapter ? `<div class="field-row">${t('light.device')} ${ui.select(subs.map((x) => [x.id, x.name]), sub, t('light.device'), 'data-sub-pick')}</div>` : ''}
        ${tabsHtml(tabs)}
        ${tabs.map(([k]) => `<div data-panel="${k}" hidden>${k === 'led' ? `<div class="perled" data-perled>
          <svg width="190" height="190" viewBox="-90 -90 180 180" class="led-ring" role="group" aria-label="LEDs"><circle r="70" fill="none" stroke="rgba(255,255,255,.08)"/>
            ${Array.from({ length: n }, (_, i) => { const a = (i / n) * Math.PI * 2 - Math.PI / 2; return `<circle class="pled ${ledSel.has(i) ? 'sel' : ''}" data-pled="${i}" cx="${(Math.cos(a) * 70).toFixed(1)}" cy="${(Math.sin(a) * 70).toFixed(1)}" r="${n > 44 ? 3.9 : n > 34 ? 4.6 : 6.5}" fill="${ledCols[i] || '#ffffff'}"/>`; }).join('')}</svg>
          <span class="small">${t('light.ledHint')} · <a data-led-all>${t('light.selectAll')}</a></span>
          ${paintCard({ title: '', color: ledCols[[...ledSel][0]] || '#ffffff', applyLabel: t('light.applySel'), applyAll: true }).replace('class="paint-head"', 'class="paint-head" hidden')}
        </div>` : panels[k].html}</div>`).join('')}
      </div></details>` : ''}`)}`);

  bindIdentify($('#main'), dev, 'light');
  const rerender = () => renderLight(dev);
  const brightnessField = $('[data-bright]');
  bindRgbViewSwitch(null, { compactOnly: true });   // no studio look for hubs, fans and AIOs
  balanceRows($('#main .fan-strip'));
  const after = async () => { await refreshDevice(dev.serial); rerenderNav(); if (location.hash === route) await rerender(); };
  $$('#main [data-ch]').forEach((el) => el.addEventListener('click', () => { sel[dev.serial] = +el.dataset.ch; rerender(); }));
  // an adapter's effect applies to every device on it (its bulk call); the devices can then differ again below
  $('[data-fx]')?.addEventListener('change', async (e) => {
    if (!e.target.value) return;
    const call = adapter ? post('/api/color/linkAdapter/bulk', { deviceId: dev.serial, channelId: s.channelId, profile: e.target.value }) : api.setColor(dev.serial, s.channelId, e.target.value);
    if (await act(call)) await after();
  });
  $$('[data-sub-fx]').forEach((el) => el.addEventListener('change', async () => {
    if (await act(post('/api/color/linkAdapter', { deviceId: dev.serial, channelId: s.channelId, adapterId: +el.dataset.subFx, profile: el.value }))) await after();
  }));
  $('[data-sub-pick]')?.addEventListener('change', (e) => { subSel[subKey] = +e.target.value; rerender(); });
  $('[data-rename-ch]')?.addEventListener('click', (e) => {
    e.stopPropagation();
    inlineRename($('[data-chname]'), { serial: dev.serial, channelId: s.channelId, current: chName(s), deviceType: src.separate ? 1 : 0, done: rerender });
    $('[data-rename-ch]')?.remove();
  });
  $('[data-fx-all]')?.addEventListener('change', async (e) => {
    if (!e.target.value) return;
    if (await setAll(dev, 'rgb', rgbChans.map((c) => c.channelId), e.target.value)) await after();
  });
  hw.bind(after);
  let bt = null;
  brightnessField?.addEventListener('input', (e) => { clearTimeout(bt); bt = setTimeout(() => act(api.setBrightness(dev.serial, +e.target.value)), 300); });

  // The swatches sample the first LED of the same effect shown on the rings.
  const byChannel = new Map(rgbChans.map((c) => [String(c.channelId), c]));
  const channelOf = (el) => el.closest('[data-ch]')?.dataset.ch ?? String(s.channelId);
  const animated = (fx) => fx && !['led', 'static', 'off'].includes(fx);
  const fxOf = (el) => {
    const fx = effOf(byChannel.get(channelOf(el)));
    return animated(fx) ? { id: fx, profile: profiles[fx] || (profiles[fx] = {}) } : null;
  };
  const link = dev.template?.toLowerCase() === 'lsh.html';
  const flags = (c) => ({ isAIO: link && Boolean(metaOf(src, c).AIO), hasLCD: link && Boolean(data.HasLCD) });
  const flagsByChannel = new Map(rgbChans.map((c) => [String(c.channelId), flags(c)]));
  const ledOf = (el) => {
    const group = channelOf(el), c = byChannel.get(group);
    return { group, index: Number(el.dataset.li || 0), n: Number(el.dataset.n) || leds(c) || ledData[c.channelId]?.length || 16, ...flagsByChannel.get(group) };
  };
  const selectedColors = ringCols(s);
  const adv = $('[data-adv]'), perLed = $('[data-perled]', adv || undefined);
  // the device brightness as the drawings show it, read from the slider so the preview follows it while it moves
  const level = () => (brightnessField ? +brightnessField.value / 100 : typeof brightness === 'number' ? brightness / 100 : null);
  const shownHex = (hex) => { if (!hex) return null; const c = hexToRgb(hex); return shownRgb([c.red, c.green, c.blue], level()); };
  const baseColor = (index) => sFx === 'off' || sFx === '' ? null : shownHex(selectedColors?.[index] || staticCol);
  let draftColor;
  const syncSelected = (indices = ledSel) => {
    art?.select(indices);
    if (perLed) $$('[data-pled]', perLed).forEach((el) => el.classList.toggle('sel', indices.has(+el.dataset.pled)));
  };
  const syncPreview = () => {
    for (let i = 0; i < n; i++) {
      const color = ledSel.has(i) && draftColor ? shownHex(draftColor) : baseColor(i);
      art?.paint(String(i), color);
      const sample = perLed?.querySelector(`[data-pled="${i}"]`);
      if (sample) sample.setAttribute('fill', ledSel.has(i) && draftColor ? draftColor : ledCols[i] || '#ffffff');
    }
  };
  const pickLed = (index, event) => {
    if (event.ctrlKey || event.metaKey || event.shiftKey) {
      if (ledSel.has(index)) ledSel.delete(index); else ledSel.add(index);
    } else {
      ledSel.clear(); ledSel.add(index);
    }
    syncSelected();
    if (draftColor) syncPreview();
  };
  const artRoot = $('[data-light-drawing]');
  const towerState = towers ? new Map(rgbChans.map((c) => [String(c.channelId), {
    fx: effOf(c), colors: ringCols(c), count: leds(c) || ledData[c.channelId]?.length || 16
  }])) : null;
  const towerParts = (key) => key.split(':');
  const towerColor = (key) => {
    const [id, index] = towerParts(key), { colors, fx } = towerState.get(id);
    return fx === 'off' ? null : shownHex(colors?.[+index] || staticCol);
  };
  art?.bind(towers ? towerColor : baseColor, perLed ? (index, event) => {
    adv.closest('details').open = true;
    $('[data-tab="led"]', adv)?.click();
    pickLed(+index, event);
  } : null);
  if (towers) art?.bindTowers($('svg', artRoot), s.channelId, (channel) => {
    if (sel[dev.serial] === channel) return;
    sel[dev.serial] = channel;
    rerender();
  });
  const artLoop = art && (towers ? rgbChans.some((c) => animated(effOf(c))) : animated(sFx))
    ? runEffect(artRoot, '.art-light', (el) => {
      const fx = towers ? towerState.get(towerParts(el.dataset.artZone)[0]).fx : sFx;
      return animated(fx) ? { id: fx, profile: profiles[fx] || {} } : null;
    }, (el, color) => {
      if (!draftColor || towers || !ledSel.has(+el.dataset.artZone)) art.paint(el.dataset.artZone, color);
      if (towers && el.dataset.artZone.endsWith(':0')) {
        const ch = towerParts(el.dataset.artZone)[0];
        $(`#main .lt-zones [data-ch="${ch}"]`)?.style.setProperty('--ac', color);
        const sw = $(`[data-sw="${ch}"]`); if (sw) sw.style.background = color;
        if (+ch === s.channelId) { const chip = $('[data-chip]'); if (chip) chip.style.background = color; }
      }
    }, {
      ledOf: (el) => {
        if (towers) {
          const [group, index] = towerParts(el.dataset.artZone);
          return { group, index: +index, n: towerState.get(group).count };
        }
        return { group: 'device-art', index: +el.dataset.artZone, n, ...flagsByChannel.get(String(s.channelId)) };
      },
      deviceBrightness: level
    }) : null;
  const loop = runEffect($('#main .fan-strip'), '.fled', fxOf, (el, c) => {
    el.setAttribute('fill', c);
    if (el.dataset.li === '0') { const ch = el.closest('[data-ch]').dataset.ch; const sw = $(`[data-sw="${ch}"]`); if (sw) sw.style.background = c; if (+ch === s.channelId) { const chip = $('[data-chip]'); if (chip) chip.style.background = c; } }
  }, { ledOf, deviceBrightness: () => level() ?? 1, off: 'var(--dim)' });
  // the rings of the channels without a running effect (static, per LED) and the drawing's still colours at the shown
  // brightness; again whenever the slider moves
  const paintStill = () => {
    strip.forEach((c) => {
      if (animated(effOf(c))) return;
      const cols = ringCols(c);
      $$(`#main .fan-tile[data-ch="${c.channelId}"] .fled`).forEach((el, i) => el.setAttribute('fill', shownHex(cols?.[i]) || 'var(--dim)'));
    });
    if (!art) return;
    if (towers) towerState.forEach((st, id) => { if (!animated(st.fx)) for (let i = 0; i < st.count; i++) art.paint(`${id}:${i}`, towerColor(`${id}:${i}`)); });
    else if (!animated(sFx)) syncPreview();
  };
  paintStill();
  brightnessField?.addEventListener('input', () => { paintStill(); loop?.reset(); artLoop?.reset(); });
  // the blades in the rings turn with each fan's measured rpm (only where the light channels are the fan channels)
  stopPoll?.(); stopPoll = null;
  if (!src.separate) stopPoll = poll(async () => {
    const d = await refreshDevice(dev.serial);
    if (!document.body.contains($('#main .fan-strip .ring.rgb'))) return stopPoll?.();
    channelsOf(d).forEach((c) => updateSpin($(`#main .fan-tile[data-ch="${c.channelId}"] g.rot`), c.rpm));
  }, 3000);

  const fxc = $('[data-fxcard]'); if (fxc) bindEffectCard(fxc, dev.serial, sFx, profiles[sFx] || (profiles[sFx] = {}), () => {
    loop?.reset();
    artLoop?.reset();
  });
  // static colour: this fan -> its LEDs in one colour (per LED); all -> the static effect colour of the device
  if (sFx === 'static') bindPaintCard($('#main .side'), async (color, scope) => {
    if (scope === '2') {
      const p = profiles.static || {};
      const c = { ...hexToRgb(color), temperature: 0 };
      const ok = await act(api.putColorProfile({ deviceId: dev.serial, profile: 'static', speed: Math.max(1, +p.speed || 1), startColor: c, middleColor: c, endColor: c, rgbDirection: +p.rgbDirection || 0, alternateColors: !!p.alternateColors }));
      if (ok) {
        delete rgbCache[dev.serial]; rgbCache[dev.serial] = await api.rgbProfiles(dev.serial).catch(() => ({}));
        if (canFx && rgbChans.some((x) => effOf(x) !== 'static')) await setAll(dev, 'rgb', rgbChans.map((x) => x.channelId), 'static');
        await after();
      }
      return;
    }
    const zones = {}; for (let i = 0; i < n; i++) zones[i] = hexToRgb(color);
    if (await act(api.setLedData(dev.serial, s.channelId, zones))) { await act(api.setColor(dev.serial, s.channelId, 'led')); await after(); }
  });

  // advanced tabs
  if (adv) {
    bindTabs(adv);
    Object.values(panels).forEach((p) => p.bind(adv, after));
    if (perLed) {
      const details = adv.closest('details');
      const showSelection = () => art?.select(details.open && !perLed.parentElement.hidden ? ledSel : new Set());
      $$('[data-tab]', adv).forEach((tab) => tab.addEventListener('click', showSelection));
      details.addEventListener('toggle', showSelection);
      showSelection();
      $$('[data-pled]', perLed).forEach((el) => el.addEventListener('click', (event) => pickLed(+el.dataset.pled, event)));
      $('[data-led-all]', perLed)?.addEventListener('click', () => {
        for (let i = 0; i < n; i++) ledSel.add(i);
        syncSelected();
        if (draftColor) syncPreview();
      });
      bindPaintCard(perLed, async (color, scope) => {
        const zones = {};
        for (let i = 0; i < n; i++) zones[i] = hexToRgb(ledCols[i] || '#ffffff');
        (scope === 'all' ? [...Array(n).keys()] : [...ledSel]).forEach((i) => (zones[i] = hexToRgb(color)));
        if (!await act(api.setLedData(dev.serial, s.channelId, zones, sub))) return;
        // the colours show once the channel (an adapter: the chosen device on it) runs the per-LED effect
        if (adapter) { if (subProfs(s)[sub] !== 'led') await act(post('/api/color/linkAdapter', { deviceId: dev.serial, channelId: s.channelId, adapterId: sub, profile: 'led' })); }
        else if (s.rgb !== 'led') await act(api.setColor(dev.serial, s.channelId, 'led'));
        await after();
      }, (color) => { draftColor = color; syncPreview(); });
    }
  }
}
