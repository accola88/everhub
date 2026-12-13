// Fan curves, laid out like common fan-curve tools:
//   - fans page: every fan row shows a mini curve; a click shows the current setting read-only in the side card,
//     "Anpassen" or a double click opens the editor,
//   - editor (#/d/<serial>/fans/edit/<channel|all>): big chart with live temperature line and points table on the
//     left, templates (presets, fixed %, own curves), sensor, name and "apply to" on the right - nothing flips or
//     opens on top. Dragging a preset or fixed line turns it into a new own curve; points keep the curve rising.
// Profiles are global in OpenLinkHub: an own curve is shared by every fan that uses it ("used by").
// Everything goes through the classic /api/temperatures/* endpoints; only the sensor of an existing profile is
// changed through the additive /api/ui/temperatures/sensor (the classic API sets it on creation only).
import { $, $$, esc, heat, measuredHeat, chanHeatKind, ui, toast, units, tUnit, fmtT, mount, poll } from '../core.js';
import { t } from '../i18n.js';
import { get, post, put, del, putForm, api } from '../api.js';
import { store, refreshDevice, go } from '../app.js';
import { channelsOf, chName, isPump } from './shared.js';

// upstream's presets and EverHub's balanced ones (src/temperatures/fork_presets.go: balancedAio follows the coolant of the
// AIO on the same device, balancedFans the higher of CPU and GPU)
const BUILTIN = ['Quiet', 'Normal', 'Performance', 'balancedAio', 'balancedFans'];
// "Internal" profiles (upstream 0.9.5 refuses to change or delete them): the presets, and whatever else the backend flags
const isBuiltin = (name) => BUILTIN.includes(name) || profs?.[name]?.Internal === true;
// a curve on the coolant needs an AIO pump on the same device (the driver reads its own AIO): offered only there
const hasAio = (dev) => channelsOf(store.data[dev?.serial]).some((c) => isPump(c));
const builtinNames = (dev) => [...BUILTIN.filter((k) => profs?.[k] && (k !== 'balancedAio' || !dev || hasAio(dev))),
  ...Object.entries(profs || {}).filter(([k, p]) => p.Internal && !p.Hidden && !BUILTIN.includes(k)).map(([k]) => k)];
const FIXED = /^Fixed(\d+)$/;
const SENSORS = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11];
let profs = null;
export let sources = null;
// live readings for the "now" line; null until really measured (no placeholder values)
const now = { cpu: null, gpu: null, gpus: {}, storage: {}, limits: {} };

/* ================================================================ data */
export async function loadCurves(force) {
  if (!profs || force) profs = await api.speedProfiles().catch(() => ({}));
  if (!sources) sources = await get('/api/ui/temperatures/sources').then((r) => (r.status === 1 ? r.data : null)).catch(() => null);
  return profs;
}
const isFixed = (name) => FIXED.test(name) && profs?.[name]?.profiles?.length === 1;
const fixedValue = (name) => +(profs?.[name]?.points?.['1']?.[0]?.y ?? profs?.[name]?.profiles?.[0]?.fans ?? FIXED.exec(name)?.[1] ?? 50);
export function profLabel(name) {
  if (BUILTIN.includes(name)) return t(`prof.${name.toLowerCase()}`);
  if (isFixed(name)) return t('curve.fixedN', { n: fixedValue(name) });
  return name;
}
const userCurves = () => Object.entries(profs || {}).filter(([k, p]) => !p.Hidden && !p.Internal && !BUILTIN.includes(k) && !isFixed(k)).map(([k]) => k).sort((a, b) => a.localeCompare(b));
// select options of a fan row: presets, fixed values in use, own curves (+ the current one if hidden, e.g. AIO protection)
export function profileOptions(current, dev) {
  const fixed = Object.keys(profs || {}).filter(isFixed).sort((a, b) => fixedValue(a) - fixedValue(b));
  const list = [...builtinNames(dev), ...fixed, ...userCurves()];
  if (current && !list.includes(current)) list.unshift(current);
  return list.map((k) => [k, profLabel(k)]);
}
const graphMode = () => sources?.graphProfiles !== false;
const ptsOf = (name, kind) => (profs?.[name]?.points?.[String(kind)] || []).map((p) => ({ x: r1(p.x), y: Math.round(p.y) })).sort((a, b) => a.x - b.x);

/* every fan / pump on any device that runs this profile */
function usersOf(name) {
  const out = [];
  for (const d of store.devices || []) for (const c of channelsOf(store.data[d.serial])) if (c.HasSpeed && c.profile === name) out.push({ serial: d.serial, dev: d, c });
  return out;
}

/* live readings, refreshed by the page polls. Only the readings a sensor really needs are requested (every GPU
   reading starts nvidia-smi in the backend): READS names them per sensor id; the others (probe, pump, hwmon ...)
   come from the device data and need no request. Returns what was read this time. */
const READS = { 0: ['cpu'], 1: ['gpu'], 3: ['storage'], 5: ['cpu', 'gpu'], 8: ['gpus'], 11: ['gpus'] };
const got = new Set();   // readings requested at least once
const kindsOf = (sensors) => new Set([...sensors].flatMap((x) => READS[x] || []));
// the sensor a speed profile reads (nothing for fixed %, unknown profiles and pump modes)
export const curveSensors = (name) => (isFixed(name) || !profs?.[name] ? [] : [profs[name].sensor ?? 0]);
// true while one of these sensors has not been read yet
export const liveMissing = (sensors) => [...kindsOf(sensors)].some((k) => !got.has(k));
export async function refreshLive(sensors = Object.keys(READS)) {
  const want = kindsOf(sensors);
  const [cpu, gpu, gpus, storage] = await Promise.all([
    want.has('cpu') ? api.temperatureReading('cpu').catch(() => null) : null, want.has('gpu') ? api.temperatureReading('gpu').catch(() => null) : null,
    want.has('gpus') ? get('/api/gpuTemps?limits=1').then((r) => r.data).catch(() => null) : null,
    want.has('storage') ? get('/api/storageTemp').then((r) => r.data).catch(() => null) : null]);
  const out = {};
  for (const [kind, reading] of [['cpu', cpu], ['gpu', gpu]]) {
    if (!want.has(kind)) continue;
    now[kind] = out[kind] = reading?.data > 0 ? +reading.data : null;
    now.limits[kind] = reading?.temperatureLimits;
  }
  if (want.has('gpus')) now.gpus = Object.fromEntries(Object.entries(gpus || {}).filter(([, reading]) => reading?.value > 0));
  if (want.has('storage')) {
    now.storage = {};
    now.limits.storage = {};
    for (const s of storage || []) {
      if (!(s.Temperature > 0)) continue;
      now.storage[s.Key] = s.Temperature;
      now.limits.storage[s.Key] = s.temperatureLimits;
    }
  }
  want.forEach((k) => got.add(k));
  return out;
}
// sd: {sensor, deviceId, channelId, gpuIndex}
function sensorNow(sd, dev) {
  if (!sd) return null;
  const max = (...v) => { const x = v.filter((n) => n > 0); return x.length ? Math.max(...x) : null; };
  switch (sd.sensor) {
    case 0: return now.cpu;
    case 1: return now.gpu;
    case 5: return max(now.cpu, now.gpu);
    case 2: {
      const own = channelsOf(store.data[dev.serial]).find((c) => isPump(c) && c.temperature > 0);
      if (own) return own.temperature;
      for (const d of store.devices || []) { const c = channelsOf(store.data[d.serial]).find((x) => isPump(x) && x.temperature > 0); if (c) return c.temperature; }
      return null;
    }
    case 3: return now.storage[sd.deviceId] ?? null;
    case 4: case 9: { const c = channelsOf(store.data[sd.deviceId]).find((x) => x.channelId === sd.channelId); return c?.temperature > 0 ? c.temperature : null; }
    case 6: { const h = (sources?.hwmon || []).find((x) => x.Path === sd.deviceId); return h?.TempC > 0 ? h.TempC : null; }
    case 8: return now.gpus[sd.gpuIndex ?? 0]?.value ?? null;
    case 11: return max(...Object.values(now.gpus).map((reading) => reading.value));
    default: return null;   // external program, PSU: only the driver reads them
  }
}
const sensorOfProfile = (p) => (p ? { sensor: p.sensor ?? 0, deviceId: p.device || '', channelId: p.channelId || 0, gpuIndex: p.gpuIndex || 0, hwmonDevice: p.hwmonDevice || '', temperatureInputId: p.temperatureInputId || '' } : null);

/* the backend's interpolation (temperatures.Interpolate) and step lookup */
function interp(pts, x) {
  const s = [...pts].sort((a, b) => a.x - b.x);
  if (!s.length) return 0;
  if (x <= s[0].x) return s[0].y;
  if (x >= s.at(-1).x) return s.at(-1).y;
  for (let i = 0; i < s.length - 1; i++) if (x >= s[i].x && x <= s[i + 1].x) return s[i].y + ((x - s[i].x) / (s[i + 1].x - s[i].x || 1)) * (s[i + 1].y - s[i].y);
  return 0;
}
// Crop the interpolated curve, preserving the real coordinates of stored points.
function visiblePoints(pts, lo, hi) {
  if (!pts.length) return [];
  const sorted = [...pts].sort((a, b) => a.x - b.x);
  return [{ x: lo, y: interp(sorted, lo) }, ...sorted.filter((p) => p.x > lo && p.x < hi), { x: hi, y: interp(sorted, hi) }];
}
const stepAt = (steps, x) => steps.find((s) => x >= s.min && x < s.max) || (x >= (steps.at(-1)?.max ?? 0) ? steps.at(-1) : steps[0]);
// what the driver really sends: fans below 20 % run at 20 % unless Zero RPM
// what the driver sends for a pump (its updateDeviceSpeed): the curve value rounded, then its minimums - LINK hub: AIO
// < 50 % -> 70 % (Titan AIO on curves: < 31 % -> 31 %), other pumps (XD5 ...) < 20 % -> 30 %; COMMANDER Core / DUO,
// PLATINUM, mainboard: < 50 % -> 70 % on curves, -> 50 % on steps; COMMANDER Core XT: < 20 % -> 30 %; others as they are
function pumpDuty(pct, dev, c, step) {
  let v = Math.round(pct);
  const tpl = dev?.template;
  if (tpl === 'lsh.html') v = c?.AIO ? (c.TitanAIO && !step ? Math.max(31, v) : v < 50 ? 70 : v) : v < 20 ? 30 : v;
  else if (['cc.html', 'cduo.html', 'platinum.html', 'motherboard.html'].includes(tpl)) { if (v < 50) v = step ? 50 : 70; }
  else if (tpl === 'ccxt.html' && v < 20) v = 30;
  return Math.min(100, v);
}
// the duty the driver sends for the curve's value: fans at least 20 % unless 0 rpm is allowed, pumps by pumpDuty
const effective = (pct, pump, zero, dev, c, step) => (pct == null ? pct : pump ? pumpDuty(pct, dev, c, step) : pct < 20 && !zero ? 20 : pct);

/* temperatures are stored in °C; shown and typed in the dashboard unit */
const toU = (c) => (units.celsius ? c : c * 9 / 5 + 32);
const fromU = (v) => (units.celsius ? v : (v - 32) * 5 / 9);
const r1 = (v) => Math.round(v * 10) / 10;

/* ================================================================ chart */
const SIZES = { big: { w: 640, h: 300, l: 42, r: 16, t: 16, b: 30, fs: 11, dot: 4.5 }, small: { w: 300, h: 200, l: 30, r: 10, t: 8, b: 22, fs: 10, dot: 3.6 } };
const sensorId = (sensor) => typeof sensor === 'object' ? sensor?.sensor : sensor;
function axisOf(sensor, xs, editPoints) {
  const lo = editPoints ? 0 : 20;
  let hi = sensor === 2 ? 60 : 100;
  const inner = xs.filter((x) => x <= 100);
  if (sensor === 2 && inner.length && Math.max(...inner) > hi) hi = Math.min(100, Math.ceil(Math.max(...inner) / 10) * 10);
  return [lo, hi];
}
function geom(V, lo, hi) {
  const W = V.w - V.l - V.r, H = V.h - V.t - V.b;
  return { W, H, X: (x) => V.l + ((x - lo) / (hi - lo)) * W, Y: (y) => V.t + (1 - Math.max(0, Math.min(100, y)) / 100) * H };
}
// o: { size, pts | steps, sensor, cur, val, sel, editable, protect }
function chartSvg(o) {
  const V = SIZES[o.size || 'small'];
  const xs = o.pts?.length ? o.pts.map((p) => p.x) : (o.steps || []).map((s) => s.max);
  const [lo, hi] = axisOf(sensorId(o.sensor), xs, o.editable && !o.flat);
  const { W, H, X, Y } = geom(V, lo, hi);
  const tick = o.sensor === 2 ? 10 : 20;
  const small = (o.size || 'small') === 'small';
  let g = '';
  if (small) {
    // the read-only card: a quiet grid (0 / 50 / 100 %, three temperatures), small muted labels
    for (const y of [0, 50, 100]) g += `<line x1="${V.l}" x2="${V.w - V.r}" y1="${Y(y)}" y2="${Y(y)}" stroke="rgba(255,255,255,${y ? '.05' : '.1'})"/><text x="${V.l - 6}" y="${Y(y) + V.fs / 3}" text-anchor="end" font-size="${V.fs}" class="cv-ax">${y}%</text>`;
    for (const x of [lo, (lo + hi) / 2, hi]) g += `<text x="${X(x)}" y="${V.h - 6}" text-anchor="${x === lo ? 'start' : x === hi ? 'end' : 'middle'}" font-size="${V.fs}" class="cv-ax">${Math.round(toU(x))}°</text>`;
  } else {
    // editor: horizontal guides only, very faint; temperatures as labels without vertical lines
    for (const y of [0, 25, 50, 75, 100]) g += `<line x1="${V.l}" x2="${V.w - V.r}" y1="${Y(y)}" y2="${Y(y)}" stroke="rgba(255,255,255,${y ? '.045' : '.1'})"/><text x="${V.l - 8}" y="${Y(y) + V.fs / 3}" text-anchor="end" font-size="${V.fs}" class="cv-ax">${y}%</text>`;
    for (let x = Math.ceil(lo / tick) * tick; x <= hi; x += tick) g += `<text x="${X(x)}" y="${V.h - 8}" text-anchor="middle" font-size="${V.fs}" class="cv-ax">${Math.round(toU(x))}°</text>`;
  }
  if (o.protect && o.protect > lo && o.protect < hi) {
    // band from the protection point to the end of the axis; its label sits in the margin above the chart
    g += `<rect x="${X(o.protect)}" y="${V.t}" width="${V.l + W - X(o.protect)}" height="${H}" fill="rgba(216,110,100,.07)"/><line x1="${X(o.protect)}" x2="${X(o.protect)}" y1="${V.t}" y2="${V.t + H}" stroke="var(--hot)" stroke-dasharray="3 3" opacity=".7"/>
      <text x="${X(o.protect)}" y="${V.t - 5}" text-anchor="${X(o.protect) > V.l + W * 0.7 ? 'end' : 'start'}" font-size="${V.fs}" class="cv-ax cv-protect">${esc(t('curve.protect'))}</text>`;
  }
  let line = '';
  if (o.pts?.length) {
    const s = visiblePoints(o.pts, lo, hi);
    const d = [`M${V.l} ${Y(s[0].y)}`, ...s.map((p) => `L${X(p.x).toFixed(1)} ${Y(p.y).toFixed(1)}`), `L${V.l + W} ${Y(s.at(-1).y)}`].join(' ');
    line = `<path d="${d} L${V.l + W} ${V.t + H} L${V.l} ${V.t + H} Z" fill="url(#cvf-${o.size || 'small'})"/><path d="${d}" fill="none" stroke="var(--accent)" stroke-width="${o.size === 'big' ? 2 : 1.6}" stroke-linejoin="round"/>`;
    // wide invisible stroke along the line: the place where a click adds a point (the "+" cursor shows it)
    if (o.editable) line += `<path class="cv-hitline" d="${d}" data-hitline/>`;
    // points: small solid dots with a ring; the chosen one gets a soft halo and a value tag (temperature · %)
    if (o.editable && !o.flat) line += o.pts.map((p, i) => {
      if (p.x < lo || p.x > hi) return '';
      const sel = i === o.sel, cx = X(p.x), cy = Y(p.y);
      let tag = '';
      if (sel) {
        const txt = `${Math.round(toU(p.x))}° · ${p.y} %`, th = V.fs + 10, tw = txt.length * V.fs * 0.56 + 16;
        const ty = cy - 16 - th < 2 ? cy + 16 : cy - 16 - th;   // below the point when it sits at the top
        const tx = Math.max(V.l, Math.min(V.w - V.r - tw, cx - tw / 2));
        tag = `<g class="cv-tag"><rect x="${tx.toFixed(1)}" y="${ty.toFixed(1)}" width="${tw.toFixed(1)}" height="${th}" rx="${th / 2}"/><text x="${(tx + tw / 2).toFixed(1)}" y="${(ty + th / 2 + V.fs / 3).toFixed(1)}" text-anchor="middle" font-size="${V.fs}">${esc(txt)}</text></g>`;
      }
      return `<g class="cv-pt ${sel ? 'sel' : ''}" data-pt="${i}"><circle class="hit" cx="${cx}" cy="${cy}" r="14"/>${sel ? `<circle class="halo" cx="${cx}" cy="${cy}" r="${V.dot + 6}"/>` : ''}<circle class="dot" cx="${cx}" cy="${cy}" r="${V.dot}"/>
        ${tag}</g>`;
    }).join('');
  } else if (o.steps?.length) {
    const d = o.steps.filter((s) => s.max > lo && s.min < hi).map((s, i) => `${i ? 'L' : 'M'}${X(Math.max(lo, s.min)).toFixed(1)} ${Y(s.v).toFixed(1)} L${X(Math.min(hi, s.max)).toFixed(1)} ${Y(s.v).toFixed(1)}`).join(' ');
    line = `<path d="${d}" fill="none" stroke="var(--accent)" stroke-width="1.8"/>`;
  }
  if (o.protect && o.protect > lo && o.protect < hi) {
    // Red is the protection override; blue remains the configured, editable curve.
    line += `<path d="M${X(o.protect)} ${Y(100)} H${X(hi)}" fill="none" stroke="var(--hot)" stroke-width="3" pointer-events="none"/>`;
  }
  return `<svg class="chart cv-chart ${o.size === 'big' ? 'big' : ''} ${o.editable ? 'edit' : ''} ${o.flat ? 'flat' : ''}" viewBox="0 0 ${V.w} ${V.h}" role="img" aria-label="${esc(t('fans.curve'))}" data-cv-svg data-lo="${lo}" data-hi="${hi}" data-size="${o.size || 'small'}">
    <defs><linearGradient id="cvf-${o.size || 'small'}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#4f66e8" stop-opacity=".22"/><stop offset="1" stop-color="#4f66e8" stop-opacity="0"/></linearGradient></defs>
    ${g}${line}<g data-cv-mark>${markSvg(V, X, Y, H, o.cur, o.val, o.sensor)}</g></svg>`;
}
// the colour of a curve's live mark by what its sensor measures (sens.0-11: CPU, GPU, coolant, drive, probe, CPU+GPU, hwmon,
// external program, one GPU, any probe, PSU, all GPUs); the argument is the sensor number or the profile's sensor data
const SENSOR_HEAT = { 0: 'cpu', 1: 'gpu', 2: 'liquid', 3: 'drive', 5: 'cpu', 8: 'gpu', 10: 'psu', 11: 'gpu' };
export const sensorHeatKind = (x) => SENSOR_HEAT[sensorId(x)] || 'air';
function markSvg(V, X, Y, H, cur, val, sensor) {
  if (cur == null || !(cur > 0) || val == null || X(cur) < V.l || X(cur) > V.w - V.r) return '';
  const kind = sensorHeatKind(sensor);
  const id = sensorId(sensor);
  const limits = id === 3 ? now.limits.storage?.[sensor?.deviceId]
    : id === 5 ? now.limits[cur === now.cpu ? 'cpu' : 'gpu']
    : id === 8 ? now.gpus[sensor?.gpuIndex ?? 0]?.temperatureLimits
    : id === 11 ? Object.values(now.gpus).find((reading) => reading.value === cur)?.temperatureLimits
    : now.limits[kind];
  const color = ['cpu', 'gpu', 'drive'].includes(kind) ? measuredHeat(cur, limits) : heat(cur, kind);
  // faint drop line, dot with a ring in the card colour so it sits on the line cleanly
  return `<line x1="${X(cur)}" x2="${X(cur)}" y1="${Y(val)}" y2="${V.t + H}" stroke="${color}" stroke-dasharray="2 3" opacity=".55"/><circle cx="${X(cur)}" cy="${Y(val)}" r="${V.dot}" fill="${color}" stroke="#2a2c30" stroke-width="2"/>`;
}
// mini curve of a fan row
export function miniCurve(name, pump) {
  const pts = ptsOf(name, pump ? 0 : 1);
  if (!pts.length) return '<span class="cv-mini"></span>';
  const w = 64, h = 22, X = (x) => ((Math.max(20, Math.min(100, x)) - 20) / 80) * w, Y = (y) => h - 1 - (y / 100) * (h - 2);
  const visible = visiblePoints(pts, 20, 100);
  const d = [`M0 ${Y(visible[0].y)}`, ...visible.map((p) => `L${X(p.x).toFixed(1)} ${Y(p.y).toFixed(1)}`), `L${w} ${Y(visible.at(-1).y)}`].join(' ');
  return `<svg class="cv-mini" viewBox="0 0 ${w} ${h}" aria-hidden="true"><path d="${d} L${w} ${h} L0 ${h} Z" fill="rgba(79,102,232,.18)"/><path d="${d}" fill="none" stroke="var(--accent-hi)" stroke-width="1.2"/></svg>`;
}

/* ================================================================ what the driver really did */
// GET /api/ui/speeds (src/cooling): per channel the duty the driver last sent and what the curve read at its last
// evaluation. Only drivers with these hooks report (the LINK hub); for the others the values below are estimated.
const driver = {};   // serial -> { now (server ms), channels }
export async function refreshDriver(serial) {
  const r = await get(`/api/ui/speeds?serial=${encodeURIComponent(serial)}`).catch(() => null);
  driver[serial] = r?.status === 1 && r.data ? { now: r.data.now, channels: r.data.channels || {} } : null;
}
// the driver's values of a channel: the duty it sent, and while its last evaluation is recent and ran the profile the
// channel has now, the temperature the curve read (none when the sensor failed and the driver used its fallback)
function driverNow(serial, s) {
  const d = driver[serial], c = d?.channels?.[s.channelId];
  if (!c || c.duty == null) return null;
  const current = !!c.tempAt && d.now - c.tempAt < 15000 && c.profile === s.profile;
  return { duty: c.duty, current, temp: current && !c.failed ? c.temp : null };
}
const curveTemp = (dev, s, sd) => { const real = driverNow(dev.serial, s); return real?.current && real.temp != null ? real.temp : sensorNow(sd, dev); };

/* ================================================================ overview side card */
const coolingProtected = (serial) => !sources?.manual && store.data[serial]?.IsCritical;
// Coolant protection point of the editor's chart: only a LINK hub with an AIO channel is protected (the driver
// looks at channels with AIO=true only), so a custom loop with an XD5/XD6 pump gets neither the band nor the hint.
const protectPoint = (dev, fixed) => !sources?.manual && !fixed && ed.sensor?.sensor === 2 && dev.template === 'lsh.html' &&
  channelsOf(store.data[dev.serial]).some((c) => c.AIO) ? 57 : 0;
// the current setting of a fan, read-only, with "Anpassen"
export function summaryCard(dev, s) {
  const p = profs?.[s.profile], pump = isPump(s);
  const sd = sensorOfProfile(p);
  const tc = isFixed(s.profile) ? null : curveTemp(dev, s, sd);
  let chart;
  if (graphMode() || isFixed(s.profile)) {
    const pts = ptsOf(s.profile, pump ? 0 : 1);
    chart = chartSvg({ pts, sensor: sd, cur: tc, val: tc != null ? (coolingProtected(dev.serial) ? 100 : interp(pts, tc)) : null });
  } else {
    const steps = (p?.profiles || []).map((x) => ({ min: x.min, max: x.max, v: x[pump ? 'pump' : 'fans'] }));
    chart = chartSvg({ steps, sensor: sd, cur: tc, val: tc != null ? (coolingProtected(dev.serial) ? 100 : stepAt(steps, tc)?.v) : null });
  }
  // chart, then four values in a 2 × 2 grid: what drives the curve (sensor, duty) above, what the fan does below
  return `<div class="cv-sum" data-cv-sum>
    ${chart}
    <div class="cv-metrics">
      <div class="cv-mpair" data-cv-now>${liveText(dev, s, p, tc, pump)}</div>
      ${metric(t('curve.speed'), `<i data-s-rpm>${s.rpm ?? 0}</i>`, t('unit.rpm'))}
      ${metric(t('curve.temp'), `<i data-s-temp style="color:${heat(s.temperature, chanHeatKind(s))}">${fmtT(s.temperature)}</i>`, tUnit())}
    </div>
  </div>`;
}
// editor live line: separate parts with even gaps
const liveParts = (parts) => parts.map((x) => `<span>${x}</span>`).join('');
const metric = (label, value, unit = '', title = '') => `<div class="cv-m" ${title ? `title="${esc(title)}"` : ''}><span>${esc(label)}</span><b>${value}${unit ? `<small>${esc(unit)}</small>` : ''}</b></div>`;
// what drives the curve: the sensor's temperature and the resulting duty (fixed profiles: "fixed" and the %)
function liveText(dev, s, p, tc, pump) {
  if (coolingProtected(dev.serial)) return metric(t('sum.control'), esc(t('curve.protectActive'))) + metric(t('sum.duty'), 100, '%');
  const real = driverNow(dev.serial, s);
  if (isFixed(s.profile)) return metric(t('sum.control'), esc(t('sum.fixed'))) + metric(t('sum.duty'), real?.current ? real.duty : fixedValue(s.profile), '%');
  const sens = t(`sens.${p?.sensor ?? 0}`);
  // the driver's duty when it evaluated this profile recently; otherwise the estimate from the curve below
  if (real?.current) return metric(sens, tc != null ? r1(toU(tc)) : '–', tc != null ? tUnit() : '', tc == null ? t('curve.nowUnknown') : '') + metric(t('sum.duty'), real.duty, '%');
  if (tc == null) return metric(sens, '–', '', t('curve.nowUnknown')) + metric(t('sum.duty'), '–');
  const pct = graphMode() ? interp(ptsOf(s.profile, pump ? 0 : 1), tc) : stepAt((p?.profiles || []).map((x) => ({ min: x.min, max: x.max, v: x[pump ? 'pump' : 'fans'] })), tc)?.v;
  return metric(sens, r1(toU(tc)), tUnit()) + metric(t('sum.duty'), Math.round(effective(pct, pump, p?.zeroRpm, dev, s, !graphMode())), '%');
}
export function updateSummaryLive(root, dev, s) {
  if (!root) return;
  const p = profs?.[s.profile], pump = isPump(s);
  const tc = isFixed(s.profile) ? null : curveTemp(dev, s, sensorOfProfile(p));
  const info = $('[data-cv-now]', root); if (info) info.innerHTML = liveText(dev, s, p, tc, pump);
  const svg = $('svg[data-cv-svg]', root); if (!svg || tc == null) return;
  const V = SIZES[svg.dataset.size], { H, X, Y } = geom(V, +svg.dataset.lo, +svg.dataset.hi);
  const val = graphMode() ? interp(ptsOf(s.profile, pump ? 0 : 1), tc) : stepAt((p?.profiles || []).map((x) => ({ min: x.min, max: x.max, v: x[pump ? 'pump' : 'fans'] })), tc)?.v;
  const m = $('[data-cv-mark]', svg); if (m) m.innerHTML = markSvg(V, X, Y, H, tc, coolingProtected(dev.serial) ? 100 : val, sensorOfProfile(p));
}

/* ================================================================ sensor fields */
function sensorOptions(dev, current) {
  const liquidOk = channelsOf(store.data[dev.serial]).some((c) => isPump(c));
  return SENSORS.filter((s) => s === current || ((s !== 11 || sources?.multiGpus) && (s !== 2 || liquidOk) && (s !== 4 || (sources?.probes || []).some((p) => p.serial === dev.serial))))
    .map((s) => [s, t(`sens.${s}`)]);
}
// the extra choice a sensor needs (drive, probe, hwmon sensor, program, GPU)
function sensorExtra(dev, sd) {
  const probes = (sources?.probes || []).filter((p) => sd.sensor === 9 || p.serial === dev.serial);
  const probeSel = () => (probes.length ? ui.select(probes.map((p) => [`${p.serial};${p.channelId}`, `${p.product} – ${p.name}${p.label && p.label !== p.name ? ` (${p.label})` : ''}`]), `${sd.deviceId};${sd.channelId}`, t('curve.probe'), 'data-se-probe') : `<span class="small">${t('curve.noProbe')}</span>`);
  switch (sd.sensor) {
    case 3: return ui.select((sources?.storage || []).map((s) => [s.Key, s.Model]), sd.deviceId, t('curve.drive'), 'data-se-drive');
    case 4: case 9: return probeSel();
    case 6: return (sources?.hwmon || []).length ? ui.select(sources.hwmon.map((h) => [`${h.HwmonName};${h.InputName};${h.SensorName}`, `${h.SensorName} – ${h.Label} (${r1(toU(h.TempC))} ${tUnit()})`]),
      `${(sd.deviceId.split('/')[4] || '')};${sd.temperatureInputId};${sd.hwmonDevice}`, t('curve.hwmon'), 'data-se-hwmon') : `<span class="small">${t('curve.noHwmon')}</span>`;
    case 7: return `<input class="num cv-text" type="text" value="${esc(sd.deviceId)}" placeholder="/usr/local/bin/…" aria-label="${esc(t('curve.binary'))}" data-se-binary>`;
    case 8: return ui.select((sources?.gpus || []).map((g) => [g.Index, `${g.Index}: ${g.Model}`]), sd.gpuIndex, t('curve.gpu'), 'data-se-gpu');
    default: return '';
  }
}
function readSensor(root, sensor) {
  const v = (k) => $(`[data-se-${k}]`, root)?.value;
  const sd = { sensor, deviceId: '', channelId: 0, gpuIndex: 0, hwmonDevice: '', temperatureInputId: '' };
  if (sensor === 3) sd.deviceId = v('drive') || '';
  if (sensor === 4 || sensor === 9) { const [s, c] = (v('probe') || ';0').split(';'); sd.deviceId = s; sd.channelId = +c || 0; }
  if (sensor === 6) { const [dir, inp, name] = (v('hwmon') || ';;').split(';'); sd.deviceId = dir ? `/sys/class/hwmon/${dir}/${inp}` : ''; sd.temperatureInputId = inp || ''; sd.hwmonDevice = name || ''; }
  if (sensor === 7) sd.deviceId = (v('binary') || '').trim();
  if (sensor === 8) sd.gpuIndex = +(v('gpu') || 0);
  return sd;
}
function sensorBody(sd) {
  const b = { sensor: sd.sensor, gpuIndex: sd.gpuIndex || 0 };
  if (sd.sensor === 3) b.hwmonDeviceId = sd.deviceId;
  if (sd.sensor === 4 || sd.sensor === 9) { b.deviceId = sd.deviceId; b.channelId = sd.channelId; }
  if (sd.sensor === 6) { b.hwmonDeviceId = sd.deviceId.split('/')[4] || ''; b.temperatureInputId = sd.temperatureInputId; b.hwmonDevice = sd.hwmonDevice; }
  if (sd.sensor === 7) b.externalExecutable = sd.deviceId;
  return b;
}
// what the backend would refuse anyway, said before sending
function sensorProblem(sd, users) {
  if (sd.sensor === 2) { const bad = users.find((u) => !channelsOf(store.data[u.serial]).some((c) => isPump(c))); if (bad) return t('curve.liquidNeedsAio', { name: bad.dev.product }); }
  if (sd.sensor === 4) { const bad = users.find((u) => u.serial !== sd.deviceId); if (bad) return t('curve.probeOtherDevice', { name: bad.dev.product }); }
  if (sd.sensor === 3 && !sd.deviceId) return t('curve.noDrive');
  if ((sd.sensor === 4 || sd.sensor === 9) && !sd.deviceId) return t('curve.noProbe');
  if (sd.sensor === 6 && !sd.deviceId) return t('curve.noHwmon');
  if (sd.sensor === 7 && !sd.deviceId) return t('curve.binaryMissing');
  return '';
}

/* ================================================================ editor page */
let ed = null;       // editor state, see openEditor
let stopEd = null;
const ok = async (promise) => {
  try { const r = await promise; if (r?.status === 1) return true; toast(r?.message || t('common.failed'), 'warn'); return false; } catch (e) { toast(e.message, 'error'); return false; }
};
const flat = (v) => [{ x: 0, y: v }, { x: 200, y: v }];

// template chips: presets, fixed, own curves (+ the new one while it is being made)
function useTemplate(base) {
  const kind = ed.kind;
  ed.base = base; ed.sel = 0;
  if (base === 'fixed') {
    ed.pts = flat(ed.fixedV); ed.other = flat(ed.fixedV); ed.sensor = { sensor: 0, deviceId: '', channelId: 0, gpuIndex: 0, hwmonDevice: '', temperatureInputId: '' };
  } else if (profs?.[base]) {
    ed.pts = ptsOf(base, kind); ed.other = ptsOf(base, kind ? 0 : 1);
    ed.steps = (profs[base].profiles || []).map((s) => ({ ...s }));
    ed.sensor = sensorOfProfile(profs[base]);
  }
  ed.savedSensor = JSON.stringify(ed.sensor); ed.savedPts = JSON.stringify([ed.pts, ed.steps]);
}
// a change to a preset or fixed line makes it a new own curve with that shape
function toNew() {
  if (ed.base === 'new' || (profs?.[ed.base] && !isBuiltin(ed.base) && !isFixed(ed.base))) return;
  ed.from = ed.base === 'fixed' ? t('curve.fixedN', { n: ed.fixedV }) : profLabel(ed.base);
  ed.base = 'new';
}
const isOwn = () => ed.base !== 'new' && ed.base !== 'fixed' && !isBuiltin(ed.base) && !!profs?.[ed.base];
const dirtySensor = () => JSON.stringify(ed.sensor) !== ed.savedSensor;
const dirtyPts = () => JSON.stringify([ed.pts, ed.steps]) !== ed.savedPts;

// target: channel id or 'all'; assign(scope, name) comes from the fans page (bulk method or channel by channel)
export async function renderCurveEditor(dev, target, assign) {
  stopEd?.();
  await loadCurves(true);
  const data = store.data[dev.serial];
  const fans = channelsOf(data).filter((c) => c.HasSpeed && !c.IsVrmCooler && !(c.PumpModes && Object.keys(c.PumpModes).length));
  const all = target === 'all';
  const s = all ? fans[0] : fans.find((c) => String(c.channelId) === String(target));
  if (!s) return go(`#/d/${encodeURIComponent(dev.serial)}/fans`);
  const pump = all ? fans.every(isPump) : isPump(s);
  const same = fans.every((c) => c.profile === fans[0].profile);
  const current = all ? (same ? fans[0].profile : 'Normal') : s.profile;
  ed = { serial: dev.serial, target, kind: pump ? 0 : 1, pump, base: null, pts: [], other: [], steps: [], sensor: null, sel: 0,
    fixedV: Math.max(pump ? 50 : 20, isFixed(current) ? Math.round(fixedValue(current) / 5) * 5 : 60), name: '', zero: false, from: '', scope: all ? 'all' : 'one', initial: current };
  useTemplate(isFixed(current) ? 'fixed' : profs?.[current] ? current : 'Normal');
  const mine = ed;
  await refreshLive(edSensors());
  if (ed !== mine) return;   // another editor was opened meanwhile
  drawEditor(dev, s, fans, assign);
  stopEd = poll(async () => {
    if (!$('#main [data-cv-editor]')) return stopEd?.();
    await refreshLive(edSensors());
    const d = await refreshDevice(dev.serial);
    const root = $('#main [data-cv-editor]');
    const cur = channelsOf(d).find((c) => c.channelId === s.channelId);
    if (cur) s.rpm = cur.rpm;
    if (root && !dragging) updateEditorLive(root, dev, s);
  }, 2000);
}
// the sensor reading the chart's "now" line (nothing for a fixed %)
const edSensors = () => (ed && ed.base !== 'fixed' && ed.sensor ? [ed.sensor.sensor] : []);
// a redraw may bring a sensor that was not read yet (other template or sensor): read it now, not at the next poll
function catchUpLive(dev, s) {
  if (!liveMissing(edSensors())) return;
  const mine = ed;
  refreshLive(edSensors()).then(() => { const root = $('#main [data-cv-editor]'); if (root && ed === mine && !dragging) updateEditorLive(root, dev, s); });
}

let dragging = false;
function drawEditor(dev, s, fans, assign) {
  const all = ed.target === 'all';
  const own = userCurves();
  const pumpMin = ed.pump ? 50 : 20;
  const fixed = ed.base === 'fixed';
  const tc = fixed ? null : sensorNow(ed.sensor, dev);
  const protect = protectPoint(dev, fixed);
  const step = !graphMode() && !fixed;
  const stepsV = ed.steps.map((x) => ({ min: x.min, max: x.max, v: x[ed.pump ? 'pump' : 'fans'] }));
  const val = tc == null ? null : step ? stepAt(stepsV, tc)?.v : interp(ed.pts, tc);
  const chart = step ? chartSvg({ size: 'big', steps: stepsV, sensor: ed.sensor, cur: tc, val: coolingProtected(dev.serial) ? 100 : val, protect })
    : chartSvg({ size: 'big', pts: ed.pts, sensor: fixed ? 0 : ed.sensor, cur: tc, val: coolingProtected(dev.serial) ? 100 : val, sel: ed.sel, editable: true, flat: fixed, protect });
  const chips = [...builtinNames(store.devices?.find((d) => d.serial === ed.serial)).map((k) => [k, profLabel(k)]), ['fixed', t('curve.modeFixed')], ...own.map((k) => [k, k])];
  const used = isOwn() ? usersOf(ed.base) : [];
  const primary = ed.base === 'new' ? t('curve.createAssign') : isOwn() ? (dirtyPts() || dirtySensor() ? t('curve.saveAssign') : t('curve.apply')) : t('curve.apply');
  const title = all ? t('curve.allFans') : chName(s);
  const sensorDisabled = fixed;

  mount(`curve-${dev.serial}-${ed.target}`, `
    <div class="dev-head cv-top">
      <button type="button" class="btn small ghost cv-back" data-cv-back>‹ ${esc(t('nav.fans'))}</button>
      <h1 class="cv-title">${esc(title)}<span class="sub-t"> · ${esc(t('curve.editTitle'))}</span></h1>
      ${!all && fans.length > 1 ? `<span class="cv-scope">${t('curve.applyTo')} ${ui.seg([['one', ed.pump ? t('curve.thisPump') : t('curve.thisFan')], ['all', t('curve.allFans')]], ed.scope, t('curve.applyTo'), 'data-cv-scope')}</span>` : ''}
    </div>
    <section class="cv-edit" data-cv-editor>
      <div class="card cv-main">
        <div class="cv-sensorrow">
          <label class="cv-field"><span>${t('curve.sensor')}</span>${fixed ? `<span class="cv-fixednote">${t('curve.fixedSensor')}</span>` : ui.select(sensorOptions(dev, ed.sensor?.sensor), ed.sensor?.sensor, t('curve.sensor'), `data-se-sensor ${sensorDisabled ? 'disabled' : ''}`)}</label>
          ${fixed ? '' : `<span class="cv-extra" data-se-box>${sensorExtra(dev, ed.sensor)}</span>`}
          <span class="grow"></span>
          <span class="cv-live" data-cv-now>${editorLiveText(s, tc, val)}</span>
        </div>
        ${fixed ? '' : `<p class="small cv-sensinfo">${t(`sensInfo.${ed.sensor?.sensor ?? 0}`)}</p>`}
        <div class="cv-chartbox">${chart}</div>
        ${protect ? `<p class="small">${t('curve.protectHint', { on: r1(toU(57)), off: r1(toU(52)), unit: tUnit() })}</p>` : ''}
        ${fixed ? `<div class="cv-fixedrow"><span>${ed.pump ? t('curve.pumpSpeed') : t('curve.fanSpeed')}</span>${ui.slider(pumpMin, 100, ed.fixedV, t('curve.fixed'), ' %', 5, 'data-cv-fixed')}</div>
          <p class="small">${ed.pump ? t('curve.fixedPumpHint') : t('curve.fixedHint')}</p>`
          : step ? `<div class="cv-steps">${ed.steps.map((x, i) => `<label class="cv-step"><span>${Math.round(toU(x.min))}–${x.max >= 200 ? '…' : Math.round(toU(x.max))} ${tUnit()}</span>
              <input class="num" type="number" min="${ed.pump ? 20 : 0}" max="100" step="1" value="${x[ed.pump ? 'pump' : 'fans']}" data-step="${i}" ${isBuiltin(ed.base) ? 'disabled' : ''}><span class="u">%</span></label>`).join('')}</div>`
          : `<div class="cv-grid" role="group" aria-label="${esc(t('curve.points'))}">
              <div class="cv-gh"><span title="${esc(t('curve.temp'))}">${tUnit()}</span><span title="${esc(t('curve.speed'))}">%</span><span></span></div>
              <div class="cv-cells">
              ${ed.pts.map((p, i) => `<div class="cv-gc ${i === ed.sel ? 'sel' : ''}" data-row="${i}">
                <input class="num" type="number" step="1" value="${Math.round(toU(p.x))}" aria-label="${esc(t('curve.pointTemp'))} ${i + 1}" data-px="${i}">
                <input class="num" type="number" min="0" max="100" step="1" value="${p.y}" aria-label="${esc(t('curve.pointSpeed'))} ${i + 1}" data-py="${i}">
                <button type="button" class="btn small ghost" data-pdel="${i}" ${ed.pts.length > 2 ? '' : 'disabled'} aria-label="${esc(t('curve.pointDelete'))} ${i + 1}">✕</button></div>`).join('')}
              <button type="button" class="cv-gc add" data-padd title="${esc(t('curve.addPoint'))}" aria-label="${esc(t('curve.addPoint'))}">+</button>
            </div></div>
            <p class="small">${t('curve.dragHint')}</p>`}
      </div>
      <aside class="card cv-side">
        <h3>${t('curve.templates')}</h3>
        <div class="cv-chips" role="group" aria-label="${esc(t('curve.templates'))}">
          ${chips.map(([v, l]) => `<button type="button" class="cv-chip" data-chip="${esc(v)}" aria-pressed="${ed.base === v}">${v !== 'fixed' && profs?.[v] ? miniCurve(v, ed.pump) : '<span class="cv-mini cv-mini-flat"></span>'}<span>${esc(l)}</span></button>`).join('')}
          <button type="button" class="cv-chip new" data-chip="new" aria-pressed="${ed.base === 'new'}"><span class="cv-plus">+</span><span>${t('curve.newCurve')}</span></button>
        </div>
        ${ed.base === 'new' ? `<div class="cv-newbox">
            <label class="cv-field"><span>${t('curve.name')}</span><input class="num cv-text" type="text" maxlength="40" value="${esc(ed.name)}" placeholder="${esc(t('curve.namePh'))}" aria-label="${esc(t('curve.name'))}" data-cv-name></label>
            <p class="small">${ed.from ? t('curve.newFrom', { name: esc(ed.from) }) + ' · ' : ''}${t('curve.nameRule')}</p>
            <label class="cv-field"><span>${t('curve.zeroRpm')}</span>${ui.toggle(ed.zero, t('curve.zeroRpm'), 'data-cv-zero')}</label>
            <p class="small">${t('curve.zeroHint')}</p></div>`
          : isBuiltin(ed.base) ? `<p class="small">${t('curve.presetHint2')}</p>`
          : fixed ? '' : isOwn() ? `<p class="small">${used.length ? t('curve.usedBy', { list: used.map((u) => esc(chName(u.c)) + (u.serial !== dev.serial ? ` (${esc(u.dev.product)})` : '')).join(', ') }) : t('curve.unused')}${profs[ed.base]?.zeroRpm ? ` · ${t('curve.zeroOn')}` : ''}</p>
              ${profs[ed.base]?.linear ? `<p class="small">${t('curve.linear')}</p>` : ''}` : ''}
        ${sources?.manual ? `<p class="small warn-note">${t('curve.manual')}</p>` : ''}
        <span class="grow"></span>
        <div class="actions cv-actions">
          ${isOwn() ? `<button type="button" class="cv-ico danger" data-cv-del aria-label="${esc(t('curve.delete'))}" title="${esc(t('curve.delete'))}">${CV_ICO.trash}</button>` : ''}<span class="grow"></span>
          <button type="button" class="cv-ico" data-cv-cancel aria-label="${esc(t('curve.cancel'))}" title="${esc(t('curve.cancel'))}">${CV_ICO.close}</button>
          <button type="button" class="cv-ico primary" data-cv-save ${sources?.manual ? 'disabled' : ''} aria-label="${esc(primary)}" title="${esc(primary)}">${CV_ICO.save}</button>
        </div>
      </aside>
    </section>`, 'wide');
  bindEditor(dev, s, fans, assign);
  catchUpLive(dev, s);
}
// editor actions as plain symbols (same drawing as the keyboard dock): delete, cancel, save
const CV_ICO = Object.fromEntries(Object.entries({
  save: '<path d="M5 3.5h11l3.5 3.5v11.5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5.5a2 2 0 0 1 2-2z"/><path d="M7.5 3.5v4.5h8V3.5"/><rect x="7" y="13" width="10" height="7.5" rx="1"/>',
  close: '<path d="M6 6l12 12M18 6L6 18"/>',
  trash: '<path d="M4 6.5h16M9.5 6.5V4.5h5v2M6.5 6.5l.9 12.6a1.6 1.6 0 0 0 1.6 1.4h6a1.6 1.6 0 0 0 1.6-1.4l.9-12.6M10 10.5v6M14 10.5v6"/>'
}).map(([k, d]) => [k, `<svg viewBox="0 0 24 24" width="21" height="21" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`]));
// editor live line: only the values (sensor temperature, resulting %, measured rpm), evenly spaced;
// the sensor itself is shown in its select next to it
function editorLiveText(s, tc, val) {
  const rpm = `${s.rpm ?? 0} ${t('unit.rpm')}`;
  // The driver's protection state overrides even a fixed setting or an unsaved preview.
  if (coolingProtected(ed.serial)) return liveParts([...(tc == null ? [] : [`${r1(toU(tc))} ${tUnit()}`]), t('curve.protect'), rpm]);
  if (ed.base === 'fixed') return liveParts([`${ed.fixedV} %`, rpm]);
  if (tc == null) return liveParts([t('curve.nowUnknown')]);
  const zero = ed.base === 'new' ? ed.zero : profs?.[ed.base]?.zeroRpm;
  const dev = (store.devices || []).find((x) => x.serial === ed.serial);
  return liveParts([`${r1(toU(tc))} ${tUnit()}`, `${Math.round(effective(val, ed.pump, zero, dev, s, !graphMode()))} %`, rpm]);
}
function updateEditorLive(root, dev, s) {
  const fixed = ed.base === 'fixed';
  const tc = fixed ? null : sensorNow(ed.sensor, dev);
  const step = !graphMode() && !fixed;
  const val = tc == null ? null : step ? stepAt(ed.steps.map((x) => ({ min: x.min, max: x.max, v: x[ed.pump ? 'pump' : 'fans'] })), tc)?.v : interp(ed.pts, tc);
  const info = $('[data-cv-now]', root); if (info) info.innerHTML = editorLiveText(s, tc, val);
  const svg = $('svg[data-cv-svg]', root); if (!svg) return;
  const V = SIZES[svg.dataset.size], { H, X, Y } = geom(V, +svg.dataset.lo, +svg.dataset.hi);
  const m = $('[data-cv-mark]', svg); if (m) m.innerHTML = markSvg(V, X, Y, H, tc, coolingProtected(dev.serial) ? 100 : val, ed.sensor);
}

function bindEditor(dev, s, fans, assign) {
  const root = $('#main');
  const redraw = () => drawEditor(dev, s, fans, assign);
  const back = () => go(`#/d/${encodeURIComponent(dev.serial)}/fans`);
  const dirty = () => ed.base !== ed.initial && !(ed.base === 'fixed' && isFixed(ed.initial) && fixedValue(ed.initial) === ed.fixedV) || dirtyPts() || dirtySensor();
  const leave = () => { if (!dirty() || window.confirm(t('curve.unsaved'))) back(); };
  $('[data-cv-back]', root).addEventListener('click', leave);
  $('[data-cv-cancel]', root).addEventListener('click', leave);
  $('[data-cv-scope]', root)?.addEventListener('click', (e) => { const b = e.target.closest('button[data-v]'); if (b) { ed.scope = b.dataset.v; redraw(); } });

  // templates
  $$('[data-chip]', root).forEach((b) => b.addEventListener('click', () => {
    const v = b.dataset.chip;
    // "+ new curve" starts from what is shown right now (preset, fixed line or an own curve)
    if (v === 'new') { if (ed.base !== 'new') { ed.from = ed.base === 'fixed' ? t('curve.fixedN', { n: ed.fixedV }) : profLabel(ed.base); ed.base = 'new'; } }
    else { useTemplate(v); ed.name = ''; ed.from = ''; }
    redraw();
    if (v === 'new') $('[data-cv-name]', root)?.focus();
  }));
  $('[data-cv-name]', root)?.addEventListener('input', (e) => { ed.name = e.target.value; });
  $('[data-cv-zero]', root)?.addEventListener('change', (e) => { ed.zero = e.target.checked; });

  // fixed %: the line follows the slider live
  const fx = $('[data-cv-fixed]', root);
  fx?.addEventListener('input', () => {
    ed.fixedV = +fx.value; ed.pts = flat(ed.fixedV); ed.other = flat(ed.fixedV);
    fx.nextElementSibling.textContent = `${fx.value} %`;
    redrawChart(root, dev);
    const info = $('[data-cv-now]', root); if (info) info.innerHTML = editorLiveText(s, null, null);
  });

  // sensor (a change on a preset makes a new curve)
  const se = $('[data-se-sensor]', root);
  se?.addEventListener('change', () => { toNew(); ed.sensor = { ...ed.sensor, sensor: +se.value, deviceId: '', channelId: 0 }; redraw(); });
  $$('[data-se-box] select, [data-se-box] input', root).forEach((el) => el.addEventListener('change', () => { toNew(); ed.sensor = readSensor(root, ed.sensor.sensor); redraw(); }));
  if (ed.sensor && [3, 4, 6, 9].includes(ed.sensor.sensor) && !ed.sensor.deviceId && $('[data-se-box]', root)) ed.sensor = readSensor(root, ed.sensor.sensor);

  // points table
  $$('[data-px]', root).forEach((inp) => inp.addEventListener('change', () => { setPoint(+inp.dataset.px, { x: fromU(+inp.value) }); redraw(); }));
  $$('[data-py]', root).forEach((inp) => inp.addEventListener('change', () => { setPoint(+inp.dataset.py, { y: +inp.value }); redraw(); }));
  $$('[data-pdel]', root).forEach((b) => b.addEventListener('click', () => { if (ed.pts.length > 2) { toNew(); ed.pts.splice(+b.dataset.pdel, 1); ed.sel = Math.max(0, ed.sel - 1); redraw(); } }));
  // a point is chosen by a click anywhere on its box (or by focusing one of its fields)
  $$('.cv-gc[data-row]', root).forEach((r) => {
    const pick = () => { if (ed.sel !== +r.dataset.row) { ed.sel = +r.dataset.row; $$('.cv-gc[data-row]', root).forEach((x) => x.classList.toggle('sel', x === r)); redrawChart(root, dev); } };
    r.addEventListener('focusin', pick);
    r.addEventListener('click', (e) => { if (!e.target.closest('[data-pdel]')) pick(); });
  });
  $('[data-padd]', root)?.addEventListener('click', () => {
    // between the selected point and the next one, on the line
    const i = Math.min(ed.sel, ed.pts.length - 2), a = ed.pts[i], b = ed.pts[i + 1];
    const { lo, hi } = $('[data-cv-svg]', root).dataset;
    const x = Math.round((Math.max(a.x, +lo) + Math.min(b.x, +hi)) / 2);
    if (x <= a.x || x >= b.x) return;
    toNew(); ed.pts.splice(i + 1, 0, { x, y: Math.round(interp(ed.pts, x)) }); ed.sel = i + 1; redraw();
  });
  $$('[data-step]', root).forEach((inp) => inp.addEventListener('change', () => {
    ed.steps[+inp.dataset.step][ed.pump ? 'pump' : 'fans'] = Math.max(+inp.min, Math.min(100, Math.round(+inp.value || 0))); redraw();
  }));

  bindChart(root, dev, redraw);

  $('[data-cv-del]', root)?.addEventListener('click', async () => {
    const name = ed.base, users = usersOf(name);
    if (!window.confirm(t('curve.deleteConfirm', { name, n: users.length }))) return;
    if (!(await ok(del('/api/temperatures/delete', { profile: name })))) return;
    toast(t('curve.deleted', { name }));
    await Promise.all([...new Set(users.map((u) => u.serial))].map((x) => refreshDevice(x).catch(() => null)));
    await loadCurves(true);
    useTemplate('Normal'); ed.initial = 'Normal'; redraw();
  });

  $('[data-cv-save]', root).addEventListener('click', async (e) => {
    const btn = e.currentTarget; btn.disabled = true;
    try { if (await save(dev, s, fans, assign)) back(); } finally { if (document.body.contains(btn)) btn.disabled = false; }
  });
}

// keeps the curve rising: a point stays between its neighbours (temperature and speed)
function setPoint(i, { x, y }) {
  const p = ed.pts, a = p[i - 1], b = p[i + 1];
  toNew();
  if (x != null && Number.isFinite(x)) p[i].x = r1(Math.max(a ? a.x + 1 : 0, Math.min(b ? b.x - 1 : 200, x)));
  if (y != null && Number.isFinite(y)) p[i].y = Math.round(Math.max(a ? a.y : 0, Math.min(b ? b.y : 100, y)));
}

function redrawChart(root, dev) {
  const svg = $('svg[data-cv-svg]', root); if (!svg) return;
  const fixed = ed.base === 'fixed';
  const tmp = document.createElement('div');
  const protect = protectPoint(dev, fixed);
  tmp.innerHTML = chartSvg({ size: 'big', pts: ed.pts, sensor: fixed ? 0 : ed.sensor, sel: ed.sel, editable: true, flat: fixed, protect, cur: null, val: null });
  svg.innerHTML = tmp.firstElementChild.innerHTML;
  const pt = ed.pts[ed.sel];
  const xi = $(`[data-px="${ed.sel}"]`, root), yi = $(`[data-py="${ed.sel}"]`, root);
  if (pt && xi && yi) { xi.value = Math.round(toU(pt.x)); yi.value = pt.y; }
}

/* drag points (fixed: the whole line), click on the chart adds a point on the curve, right click deletes */
function bindChart(root, dev, redraw) {
  const svg = $('svg[data-cv-svg].edit', root);
  if (!svg) return;
  const lo = +svg.dataset.lo, hi = +svg.dataset.hi, V = SIZES[svg.dataset.size];
  const W = V.w - V.l - V.r, H = V.h - V.t - V.b;
  const toData = (ev) => {
    const pt = svg.createSVGPoint(); pt.x = ev.clientX; pt.y = ev.clientY;
    const p = pt.matrixTransform(svg.getScreenCTM().inverse());
    return { x: Math.round(lo + Math.max(0, Math.min(1, (p.x - V.l) / W)) * (hi - lo)), y: Math.round(Math.max(0, Math.min(1, 1 - (p.y - V.t) / H)) * 100) };
  };
  let drag = -1;
  svg.addEventListener('pointerdown', (ev) => {
    if (ev.button !== 0) return;
    const d = toData(ev);
    if (ed.base === 'fixed') { drag = 0; dragging = true; svg.classList.add('dragging'); svg.setPointerCapture(ev.pointerId); return; }
    const g = ev.target.closest('[data-pt]');
    if (g) drag = +g.dataset.pt;
    else {
      // a click on the line adds a point there (between its neighbours); elsewhere nothing happens
      if (!ev.target.closest('[data-hitline]')) return;
      const i = ed.pts.findIndex((p) => p.x > d.x);
      if (i <= 0 || ed.pts.some((p) => Math.abs(p.x - d.x) < 1)) return;
      toNew(); ed.pts.splice(i, 0, { x: d.x, y: Math.round(interp(ed.pts, d.x)) }); drag = i;
    }
    ed.sel = drag; dragging = true;
    svg.classList.add('dragging');
    svg.setPointerCapture(ev.pointerId);
    redrawChart(root, dev);
  });
  svg.addEventListener('pointermove', (ev) => {
    if (drag < 0) return;
    const d = toData(ev);
    if (ed.base === 'fixed') {
      const v = Math.max(ed.pump ? 50 : 20, Math.min(100, Math.round(d.y / 5) * 5));
      if (v !== ed.fixedV) {
        ed.fixedV = v; ed.pts = flat(v); ed.other = flat(v); redrawChart(root, dev);
        const fx = $('[data-cv-fixed]', root); if (fx) { fx.value = v; fx.nextElementSibling.textContent = `${v} %`; }
      }
      return;
    }
    const old = ed.pts[drag];
    // a point beyond the axis (e.g. the 200 °C tail of the presets) keeps its temperature unless moved into the range
    const x = (old.x < lo || old.x > hi) && Math.abs(d.x - Math.max(lo, Math.min(hi, old.x))) < 2 ? old.x : d.x;
    setPoint(drag, { x, y: d.y });
    redrawChart(root, dev);
  });
  const end = () => { if (drag < 0) return; drag = -1; dragging = false; svg.classList.remove('dragging'); redraw(); };
  svg.addEventListener('pointerup', end);
  svg.addEventListener('pointercancel', end);
  svg.addEventListener('contextmenu', (ev) => {
    const g = ev.target.closest('[data-pt]'); if (!g || ed.base === 'fixed') return;
    ev.preventDefault();
    if (ed.pts.length <= 2) { toast(t('curve.minPoints'), 'warn'); return; }
    toNew(); ed.pts.splice(+g.dataset.pt, 1); ed.sel = Math.max(0, ed.sel - 1); redraw();
  });
}

/* save: preset / fixed are assigned, an own curve is saved (sensor, points) and assigned, a new one is created first */
async function save(dev, s, fans, assign) {
  const scope = ed.target === 'all' ? 'all' : ed.scope;
  const targets = scope === 'all' ? fans : [s];
  const need = (name) => targets.some((c) => c.profile !== name);
  const finish = async (name) => {
    await loadCurves(true);
    if (need(name) && !(await assign(scope, name, s.channelId))) return false;
    if (!need(name)) toast(t('common.saved'));
    await refreshDevice(dev.serial);
    return true;
  };
  if (isBuiltin(ed.base)) return finish(ed.base);
  if (ed.base === 'fixed') {
    const v = ed.fixedV, name = `Fixed${v}`;
    if (!profs[name]) {
      if (!(await ok(post('/api/temperatures/new', { profile: name, sensor: 0, static: true, zeroRpm: false })))) return false;
      const set = graphMode()
        ? (await ok(put('/api/temperatures/updateGraph', { profile: name, updateType: 0, points: flat(v) }))) && (await ok(put('/api/temperatures/updateGraph', { profile: name, updateType: 1, points: flat(v) })))
        : await ok(putForm('/api/temperatures/update', { profile: name, data: JSON.stringify({ 1: { fans: v, pump: v } }) }));
      if (!set) { await loadCurves(true); return false; }
    }
    return finish(name);
  }
  const owners = (name) => [...usersOf(name), ...targets.map((c) => ({ serial: dev.serial, dev, c }))];
  if (ed.base === 'new') {
    const name = (ed.name || '').trim();
    if (!name) { toast(t('curve.nameNeeded'), 'warn'); $('[data-cv-name]')?.focus(); return false; }
    if (name.length < 3 || !/^[a-zA-Z0-9]+$/.test(name)) { toast(t('curve.nameRule'), 'warn'); return false; }
    if (profs?.[name]) { toast(t('curve.exists', { name }), 'warn'); return false; }
    const problem = sensorProblem(ed.sensor, owners(name)); if (problem) { toast(problem, 'warn'); return false; }
    if (!(await ok(post('/api/temperatures/new', { profile: name, static: false, zeroRpm: ed.zero, ...sensorBody(ed.sensor) })))) return false;
    if (graphMode()) {
      // the shape that was edited, and the other curve (pump / fans) of the template it came from
      const fansPts = ed.kind === 1 ? ed.pts : ed.other, pumpPts = ed.kind === 0 ? ed.pts : ed.other;
      if (fansPts.length && !(await ok(put('/api/temperatures/updateGraph', { profile: name, updateType: 1, points: fansPts })))) return false;
      if (pumpPts.length && !(await ok(put('/api/temperatures/updateGraph', { profile: name, updateType: 0, points: pumpPts })))) return false;
    } else {
      // step profiles: the backend creates its default steps for the sensor; the edited values go onto them step by step
      await loadCurves(true);
      const created = profs?.[name]?.profiles || [];
      if (created.length === ed.steps.length) {
        const data = Object.fromEntries(created.map((x, i) => [x.id, { fans: ed.steps[i].fans, pump: ed.steps[i].pump }]));
        if (!(await ok(putForm('/api/temperatures/update', { profile: name, data: JSON.stringify(data) })))) return false;
      }
    }
    toast(t('curve.created', { name }));
    return finish(name);
  }
  // own curve
  const name = ed.base;
  if (dirtySensor()) {
    const problem = sensorProblem(ed.sensor, owners(name)); if (problem) { toast(problem, 'warn'); return false; }
    if (!(await ok(post('/api/ui/temperatures/sensor', { profile: name, ...sensorBody(ed.sensor) })))) return false;
  }
  if (dirtyPts()) {
    const saved = graphMode()
      ? await ok(put('/api/temperatures/updateGraph', { profile: name, updateType: ed.kind, points: ed.pts }))
      : await ok(putForm('/api/temperatures/update', { profile: name, data: JSON.stringify(Object.fromEntries(ed.steps.map((x) => [x.id, { fans: x.fans, pump: x.pump }]))) }));
    if (!saved) return false;
  }
  const others = [...new Set(usersOf(name).map((u) => u.serial))].filter((x) => x !== dev.serial);
  await Promise.all(others.map((x) => refreshDevice(x).catch(() => null)));
  return finish(name);
}
