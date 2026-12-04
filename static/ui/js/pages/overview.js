// Overview: system readings and the devices chosen for the dashboard. The device list is the one of
// the dashboard selection of the backend (/api/dashboard/devices/get, add, delete).
// Every device is drawn from what its data contains, like the classic dashboard cards:
//   cooling boards (fans, pumps, probes; with arrange mode), memory modules, PSU outputs and rails,
//   single sensors (LCD cooling blocks) and any other channel with temperature / speed / power values.
import { $, $$, esc, heat, measuredHeat, chanHeatKind, mount, poll, act, ICON, fmtT, tUnit, balanceGrid } from '../core.js';
import { t } from '../i18n.js';
import { api, get, post, del, productName } from '../api.js';
import { store, go, refreshDevice } from '../app.js';
import { sel } from './cooling.js';
import { fanSvg, channelsOf, chName, tidyName, fanBoard, bindFanBoard, boardChannels, isArranging, updateSpin } from './shared.js';

let stopPoll = null;
const ov = { list: null };   // serials on the overview, in dashboard order (null: list unavailable)

export async function render() {
  stopPoll?.();
  ov.list = await get('/api/dashboard/devices/get').then((r) => (r.status === 1 && Array.isArray(r.devices) ? r.devices : null)).catch(() => null);
  draw();
  stopPoll = poll(tick, 2000);
}

/* devices shown: the dashboard list (only connected, visible devices); without that list every
   cooling and memory device, as before */
function shown() {
  const visible = store.devices.filter((d) => !d.hidden && store.data[d.serial]);
  if (!ov.list) return visible.filter((d) => d.category === 'cooling' || d.category === 'memory');
  return ov.list.map((s) => visible.find((d) => d.serial === s)).filter(Boolean);
}

// a device-level temperature is the coolant when the device says so (AIO / CPU block flags, or an LCD mode for it)
export const isLiquid = (d) => !!(d.AIO || d.IsCpuBlock || Object.values(d.LCDModes || {}).includes('Liquid Temperature'));

function kindOf(dev) {
  const d = store.data[dev.serial] || {};
  if (dev.category === 'memory') return 'memory';
  if (d.IsPSU) return 'psu';
  if (!d.devices || typeof d.devices !== 'object') return 'single';
  if (dev.category === 'cooling' && boardChannels(d).length) return 'board';
  return 'values';
}

function draw() {
  const devs = shown();
  const canAdd = store.dashboard?.addDeviceToDashboard !== false && ov.list !== null;
  const last = devs.at(-1), addInLast = canAdd && last && kindOf(last) !== 'board';
  mount('overview', `
    <div class="ov-head"><h1>${t('nav.overview')}</h1><span>${t('ov.refresh')}</span></div>
    ${sysVisible() ? `<div class="sys" data-sys>${sysCells()}</div>` : ''}
    ${devs.map((d) => `<section class="group" data-group="${esc(d.serial)}">${groupHtml(d, addInLast && d === last)}</section>`).join('')}
    ${canAdd && !addInLast ? `<section class="group"><div class="tiles">${addTile()}</div></section>` : ''}
    ${!devs.length && !canAdd ? `<p class="empty-note">${t('ov.noDevices')}</p>` : ''}`, 'wide');
  bind();
}

/* ---------- system readings (CPU, GPU, drives), shown as set in the dashboard settings ---------- */
const sys = { cpu: null, gpu: null, cpuLoad: null, gpuLoad: null, disks: [] };
const dash = (k) => store.dashboard?.[k] !== false;
const sysVisible = () => dash('showCpu') || dash('showGpu') || dash('showDisk');
function cell(lbl, c, model, load, limits) {
  return `<div class="sys-cell"><div class="lbl">${esc(lbl)}</div>
    <div class="big" style="color:${measuredHeat(c, limits)}">${fmtT(c)}<small>${tUnit()}</small></div>
    <div class="model" title="${esc(model)}">${esc(model || '')}</div>
    ${typeof load === 'number' ? `<div class="load" title="${t('ov.load')} ${Math.round(load)} %"><i style="width:${Math.max(0, Math.min(100, load))}%"></i></div>` : ''}</div>`;
}
function sysCells() {
  const s = store.info?.system || {};
  const gpu = s.GPU ? Object.values(s.GPU)[0] : null;
  return (dash('showCpu') ? cell(t('ov.cpu'), sys.cpu?.data, s.CPU?.Model, sys.cpuLoad, sys.cpu?.temperatureLimits) : '')
    + (dash('showGpu') ? cell(t('ov.gpu'), sys.gpu?.data, sys.gpu?.model || gpu?.Model, sys.gpuLoad, sys.gpu?.temperatureLimits) : '')
    + (dash('showDisk') ? sys.disks.map((d) => cell(t('ov.disk'), d.Temperature, d.Model, undefined, d.temperatureLimits)).join('') : '');
}

/* ---------- device groups ---------- */
function groupHtml(dev, withAdd) {
  const kind = kindOf(dev), d = store.data[dev.serial] || {};
  const label = store.dashboard?.showLabels !== false && d.DeviceProfile?.Label ? `<span class="g-label">${esc(d.DeviceProfile.Label)}</span>` : '';
  if (kind === 'board') {
    return `<div class="group-head"><h2>${esc(dev.product)}</h2>${label}<span class="arrange-bar" data-arrange-bar></span><a data-open="${esc(dev.serial)}">${t('ov.openFans')}</a></div>
      <div data-board>${fanBoard(dev)}</div>${withAdd ? `<div class="tiles" style="margin-top:8px">${addTile()}</div>` : ''}`;
  }
  return `<div class="group-head"><h2>${esc(dev.product)}</h2>${label}<a data-open="${esc(dev.serial)}">${t('ov.open')}</a></div>
    <div class="tiles" data-vals>${valueTiles(dev, kind)}${withAdd ? addTile() : ''}</div>`;
}

// tiles of a non-board device; each tile carries data-ch so tick() can refresh its values
function valueTiles(dev, kind) {
  const d = store.data[dev.serial] || {};
  const items = itemsOf(dev, kind, d);
  if (!items.length) return `<div class="tile" data-open="${esc(dev.serial)}"><span class="t-name">${esc(dev.product)}</span><span class="t-vals"><span style="color:var(--muted);font-size:13px">${t('ov.noReadings')}</span></span></div>`;
  return items.map((c) => {
    const r = readings(c, kind);
    const glyph = c.HasSpeed || c.rpm > 0 ? fanSvg(c, 28, 1.3) : '';
    return `<div class="tile ${r.rows ? 'rows' : ''}" data-open="${esc(dev.serial)}" data-ch="${esc(String(c.channelId ?? 'x'))}">
      <span class="t-name">${esc(kind === 'psu' ? tidyName(c.name || '') : chName(c))}</span>${glyph}
      ${valuesHtml(r)}</div>`;
  }).join('');
}

// which entries become tiles, mirroring the classic dashboard cards
function itemsOf(dev, kind, d) {
  if (kind === 'single') return d.Temperature > 0 ? [{ channelId: 'x', label: isLiquid(d) ? t('ov.liquid') : t('ov.temp'), temperature: d.Temperature }] : [];
  const ch = channelsOf(d);
  if (kind === 'memory') return ch;
  if (kind === 'psu') return ch.filter((c) => !c.IsTemperatureProbe && !c.HasSpeed && !c.Output);
  return ch.filter((c) => c.HasSpeed || c.HasTemps || c.HasWatts || (c.volts && typeof c.volts === 'object'));
}

/* readings of one entry: { list: [{label, v, unit, color}], rails: [...], rows: bool } */
function readings(c, kind) {
  const list = [], num = (v) => typeof v === 'number' && isFinite(v);
  const temp = (label, v, hk) => list.push({ label, v: fmtT(v), unit: tUnit(), color: heat(v, hk) });
  if (kind === 'memory') {
    list.push({ label: t('ov.temp'), v: fmtT(c.temperature), unit: tUnit(), color: measuredHeat(c.temperature, c.temperatureLimits) });
    return { list };
  }
  if (c.MainPSU) {
    list.push({ label: t('ov.fan'), v: String(c.rpm ?? 0), unit: t('unit.rpm') });
    temp(t('ov.vrmTemp'), c.vrmTemperature, 'psu');
    temp(t('ov.psuTemp'), c.psuTemperature, 'psu');
  } else {
    if (c.temperature > 0) temp(c.AIO || c.IsCpuBlock ? t('ov.liquid') : t('ov.temp'), c.temperature, chanHeatKind(c));
    if (c.HasSpeed) list.push({ label: t('ov.speed'), v: String(c.rpm ?? 0), unit: t('unit.rpm') });
    if (c.gpuTemperature > 0) temp(t('ov.gpuLiquid'), c.gpuTemperature, 'liquid');
    if (c.gpuRpm > 0) list.push({ label: t('ov.gpuPump'), v: String(c.gpuRpm), unit: t('unit.rpm') });
  }
  // order of the classic rail cards: volts, amps, watts
  if (c.HasVolts && num(c.volts)) list.push({ label: t('ov.voltage'), v: c.volts.toFixed(2), unit: 'V' });
  if (c.HasAmps && num(c.amps)) list.push({ label: t('ov.current'), v: c.amps.toFixed(2), unit: 'A' });
  if (c.HasWatts && num(c.watts)) list.push({ label: t('ov.power'), v: c.watts.toFixed(1), unit: 'W' });
  // LINK PSU on a hub: output power and per-rail values (maps keyed 0 = 3.3 V, 1 = 5 V, 2 = 12 V)
  const rails = [];
  if (c.volts && typeof c.volts === 'object') {
    if (c.powerOutString) list.push({ label: t('ov.output'), v: c.powerOutString, unit: 'W' });
    Object.keys(c.volts).sort((a, b) => b - a).forEach((k) => rails.push({
      name: ['3,3 V', '5 V', '12 V'][+k] || k, v: c.volts[k]?.ValueString, a: c.amps?.[k]?.ValueString, w: c.watts?.[k]?.ValueString }));
  }
  // one temperature and/or one speed read at a glance like the preview tiles; more values get labels
  const plain = !rails.length && list.length <= 2 && list.filter((x) => x.unit === tUnit()).length <= 1;
  return { list, rails, rows: !plain };
}

function valuesHtml(r) {
  if (!r.rows) {
    return `<span class="t-vals">${r.list.map((x) => `<span title="${esc(x.label)}"${x.color ? ` style="color:${x.color}"` : ''}>${esc(x.v)}<small class="u">${esc(x.unit)}</small></span>`).join('')}</span>`;
  }
  return `<span class="t-rows">${r.list.map((x) => `<span class="k">${esc(x.label)}</span><span class="v"${x.color ? ` style="color:${x.color}"` : ''}>${esc(x.v)}<small class="u">${esc(x.unit)}</small></span>`).join('')}
    ${r.rails.map((x) => `<span class="k">${esc(t('ov.rail', { v: x.name }))}</span><span class="v rail">${esc(x.v ?? '–')}<small class="u">V</small> ${esc(x.a ?? '–')}<small class="u">A</small> ${esc(x.w ?? '–')}<small class="u">W</small></span>`).join('')}</span>`;
}

/* ---------- "+ add device": devices of the classic dashboard selection ---------- */
const addTile = () => `<div class="ov-add"><button type="button" class="tile add" data-ov-add aria-haspopup="menu" aria-expanded="false">${t('ov.add')}</button></div>`;

async function openAddMenu(btn) {
  const wrap = btn.parentElement;
  const open = $('.menu', wrap);
  if (open) { closeMenu(); return; }
  closeMenu();
  // same choice as the classic dashboard: visible devices that provide dashboard data
  const all = await get('/api/devices/').then((r) => r.devices || {}).catch(() => ({}));
  const cand = Object.values(all).filter((d) => !d.Hidden && d.GetDevice).map((d) => ({ serial: d.Serial, product: productName(d.Product) }));
  const cat = (s) => store.devices.find((d) => d.serial === s)?.category;
  const menu = document.createElement('div');
  menu.className = 'menu'; menu.setAttribute('role', 'menu');
  menu.innerHTML = `<div class="m-label">${t('ov.menuTitle')}</div>${cand.length ? cand.map((d) => {
    const on = ov.list.includes(d.serial);
    return `<button type="button" role="menuitemcheckbox" aria-checked="${on}" class="${on ? 'active' : ''}" data-ov-dev="${esc(d.serial)}">${ICON[cat(d.serial)] || ICON.generic}<span>${esc(d.product)}</span></button>`;
  }).join('') : `<p class="m-empty">${t('ov.menuEmpty')}</p>`}`;
  wrap.append(menu);
  btn.setAttribute('aria-expanded', 'true');
  $('button', menu)?.focus();
  menu.addEventListener('click', async (e) => {
    const b = e.target.closest('[data-ov-dev]'); if (!b) return;
    const serial = b.dataset.ovDev, on = ov.list.includes(serial);
    const ok = await act(on ? del('/api/dashboard/devices/delete', { deviceId: serial }) : post('/api/dashboard/devices/add', { deviceId: serial }));
    if (!ok) return;
    closeMenu();
    await render();
  });
  menu.addEventListener('keydown', (e) => {
    const items = $$('[data-ov-dev]', menu), i = items.indexOf(document.activeElement);
    if (e.key === 'Escape') { closeMenu(); btn.focus(); }
    if (e.key === 'ArrowDown' && items.length) { e.preventDefault(); items[(i + 1) % items.length].focus(); }
    if (e.key === 'ArrowUp' && items.length) { e.preventDefault(); items[(i - 1 + items.length) % items.length].focus(); }
  });
  setTimeout(() => document.addEventListener('click', outside), 0);
}
function outside(e) { if (!e.target.closest('.ov-add')) closeMenu(); }
function closeMenu() {
  $$('#main .ov-add .menu').forEach((m) => m.remove());
  $$('#main [data-ov-add]').forEach((b) => b.setAttribute('aria-expanded', 'false'));
  document.removeEventListener('click', outside);
}

/* ---------- behaviour ---------- */
function bind() {
  $('#main .page').addEventListener('click', onClick);
  $$('#main .tiles').forEach(balanceGrid);
  shown().filter((d) => kindOf(d) === 'board').forEach((d) => {
    const root = $(`[data-group="${CSS.escape(d.serial)}"]`);
    const withAdd = !!$('.ov-add', root);
    const rerender = () => { root.innerHTML = groupHtml(d, withAdd); bindFanBoard(root, d, rerender); $$('.tiles', root).forEach(balanceGrid); };
    bindFanBoard(root, d, rerender);
  });
}
function onClick(e) {
  const add = e.target.closest('[data-ov-add]');
  if (add) return openAddMenu(add);
  if (e.target.closest('.tile.edit, [data-rename], input, .menu, [data-arrange-bar]')) return;
  // a fan / pump tile opens the fans page with that channel selected
  const ft = e.target.closest('.tile[data-serial][data-ch]');
  if (ft) { sel[ft.dataset.serial] = +ft.dataset.ch; return go(`#/d/${encodeURIComponent(ft.dataset.serial)}/fans`); }
  const o = e.target.closest('[data-open]');
  if (!o) return;
  const dev = store.devices.find((x) => x.serial === o.dataset.open); if (!dev) return;
  go(`#/d/${encodeURIComponent(dev.serial)}/${dev.category === 'cooling' ? 'fans' : dev.category === 'memory' ? 'light' : ''}`);
}

async function tick() {
  if (store.view.name !== 'overview') return stopPoll?.();
  // only what the dashboard settings show is asked for (every GPU reading starts nvidia-smi in the backend)
  const cpuOn = dash('showCpu'), gpuOn = dash('showGpu'), diskOn = dash('showDisk');
  if (cpuOn || gpuOn || diskOn) {
    const [cpu, gpu, cpuLoad, gpuLoad, disks] = await Promise.all([
      cpuOn ? api.temperatureReading('cpu').catch(() => null) : null, gpuOn ? api.temperatureReading('gpu').catch(() => null) : null,
      cpuOn ? api.cpuLoad().catch(() => null) : null, gpuOn ? api.gpuLoad().catch(() => null) : null,
      diskOn ? api.storageTemps().catch(() => []) : []]);
    Object.assign(sys, { cpu, gpu, cpuLoad, gpuLoad, disks: Array.isArray(disks) ? disks : Object.values(disks || {}) });
    const box = $('[data-sys]'); if (box) box.innerHTML = sysCells();
  }
  for (const dev of shown()) {
    const data = await refreshDevice(dev.serial);
    const root = $(`[data-group="${CSS.escape(dev.serial)}"]`); if (!root || !data) continue;
    const kind = kindOf(dev);
    if (kind === 'board') {
      if (isArranging(dev.serial)) continue;
      channelsOf(data).forEach((c) => {
        const tile = $(`.tile[data-ch="${CSS.escape(String(c.channelId))}"]`, root); if (!tile) return;
        const v = (k) => $(`.t-vals > [data-k="${k}"]`, tile);
        if (v('t')) { v('t').firstChild.nodeValue = fmtT(c.temperature); v('t').style.color = heat(c.temperature, chanHeatKind(c)); }
        if (v('r')) v('r').firstChild.nodeValue = c.rpm ?? 0;
        if (v('w') && c.powerOutString) v('w').firstChild.nodeValue = c.powerOutString;
        const rot = $('.fan-glyph .rot', tile);
        updateSpin(rot, c.rpm);   // only a real change (> 12 %) touches the animation
      });
      continue;
    }
    const items = itemsOf(dev, kind, data);
    items.forEach((c) => {
      const tile = $(`.tile[data-ch="${CSS.escape(String(c.channelId ?? 'x'))}"]`, root); if (!tile) return;
      const old = $('.t-vals, .t-rows', tile); if (old) old.outerHTML = valuesHtml(readings(c, kind));
    });
  }
}
