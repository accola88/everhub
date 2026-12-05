// Lighting: live effect preview, effect settings (written to the device's RGB profile via
// PUT /api/color/change) and the shared colour picker with user colour slots.
import { $, $$, esc, ui, toast, act } from './core.js';
import { t, fxName } from './i18n.js';
import { api, put, rgbToHex, hexToRgb } from './api.js';
import { createEngine } from './fxengine.js';

/* ---- how the preview animates a backend effect id ------------------------------------
   Unknown ids (effects added upstream later) fall back to a slow hue cycle. */
const BEHAVIOUR = {
  rainbow: 'rainbow', pastelrainbow: 'pastel', spiralrainbow: 'spinner', pastelspiralrainbow: 'spinner',
  wave: 'wave', marquee: 'wave', sequential: 'wave', arc: 'wave', gradient: 'gradient',
  colorshift: 'shift', colorwarp: 'shift', colorpulse: 'pulse', flickering: 'flicker', storm: 'flicker', rain: 'flicker',
  circle: 'circle', circleshift: 'circle', spinner: 'spinner', rotator: 'spinner', rotarystack: 'spinner',
  watercolor: 'water', nebula: 'water',
  'cpu-temperature': 'temp', 'gpu-temperature': 'temp', 'liquid-temperature': 'temp', 'probe-temperature': 'temp',
  static: 'static', off: 'off', led: 'static'
};
const NO_SPEED = new Set(['cpu-temperature', 'gpu-temperature', 'liquid-temperature', 'probe-temperature', 'static', 'storm', 'off', 'led', 'keyboard']);
// whether an effect has a speed at all (static, temperature effects, per LED ... have none)
export const effectHasSpeed = (id) => !NO_SPEED.has(id);
// "cold – hot" as the first row of the colour points: "cold" over the first point, the dash over the
// middle one, "hot" over the last (the two empty cells are the connecting lines' columns)
const coldHot = () => {
  const [c, h] = t('fx.coldHot').split(/\s+–\s+/);
  return `<span class="fx-tl cold">${esc(c || '')}</span><span></span><span class="fx-tl mid" aria-hidden="true">–</span><span></span><span class="fx-tl hot">${esc(h || '')}</span>`;
};
// temperature boxes grow with their value: two digits by default, three when needed (--n = digit count)
document.addEventListener('input', (e) => { if (e.target.matches?.('.fx-tval input')) e.target.style.setProperty('--n', Math.max(1, String(e.target.value).length)); });
// effects whose speed runs 1-3 and effects with "alternating colours" (same lists as the classic RGB editor)
const SPEED_3 = new Set(['spiralrainbow', 'tlk', 'tlr', 'rainbowwave', 'rain', 'visor', 'colorwave']);
const ALT = new Set(['colorpulse', 'colorshift', 'tlk', 'tlr', 'rain', 'visor', 'colorwave', 'watercolor']);
// effects whose backend speed hardly shows: spinner lights one LED that soon outruns the refresh,
// flickering only changes how often a key goes dark (src/rgb/spinner.go, flickering.go)
const WEAK_SPEED = new Set(['spinner', 'flickering']);
const TEMP = new Set(['cpu-temperature', 'gpu-temperature', 'liquid-temperature', 'probe-temperature']);
// rgbDirection values of the backend: 1 top→bottom, 2 bottom→top, 4 left→right, 5 right→left
const DIRS = [['4', '→'], ['5', '←'], ['1', '↓'], ['2', '↑']];

const rgbArr = (c) => [c?.red | 0, c?.green | 0, c?.blue | 0];
const mix = (a, b, k) => `rgb(${a.map((v, i) => Math.round(v + (b[i] - v) * k)).join(',')})`;
const hsl = (h, s = 90, l = 56) => `hsl(${((h % 360) + 360) % 360} ${s}% ${l}%)`;
export const live = { cpu: 50, gpu: 45, liquid: 32, probe: 30 };

// colour of one LED/key at position x,y (0..1) and time t (s) for effect `id` with RGB profile `p`
export function effectColor(id, x, y, time, p = {}) {
  const b = BEHAVIOUR[id] || 'unknown';
  const sp = (p.speed || 4) / 4, rd = +p.rgbDirection || 0;
  const dir = rd === 2 || rd === 5 ? -1 : 1;
  if (rd === 1 || rd === 2) [x, y] = [y, x];           // vertical directions move along y
  const a = rgbArr(p.start), e = rgbArr(p.end);
  const hasColors = (p.start?.brightness || 0) + (p.end?.brightness || 0) > 0;
  const c1 = hasColors ? a : [47, 75, 255], c2 = hasColors ? e : [255, 42, 42];
  switch (b) {
    case 'rainbow': return hsl(x * 360 - time * 140 * sp * dir);
    case 'pastel': return hsl(x * 360 - time * 140 * sp * dir, 70, 75);
    case 'wave': return mix(c1, c2, (Math.sin(x * Math.PI * 2.4 - time * 3 * sp * dir) + 1) / 2);
    case 'gradient': {
      const st = Object.values(p.gradients || {}).filter((g) => g && typeof g === 'object').sort((m, n) => (m.position || 0) - (n.position || 0));
      if (st.length < 2) return st.length ? mix(rgbArr(st[0]), rgbArr(st[0]), 0) : mix(c1, c2, x);
      const pos = (((x - time * 0.08 * sp * dir) % 1) + 1) % 1;
      const j = Math.max(0, st.findIndex((g) => (g.position || 0) >= pos) - 1);
      const g0 = st[j], g1 = st[Math.min(st.length - 1, j + 1)], span = (g1.position || 0) - (g0.position || 0) || 1;
      return mix(rgbArr(g0), rgbArr(g1), Math.max(0, Math.min(1, (pos - (g0.position || 0)) / span)));
    }
    case 'shift': return mix(c1, c2, (Math.sin(time * 1.4 * sp) + 1) / 2);
    case 'pulse': {
      const ph = time * 2.6 * sp, col = p.alternateColors && Math.floor(ph / (2 * Math.PI)) % 2 ? c2 : c1;
      return mix([5, 5, 6], col, 0.15 + 0.85 * ((Math.sin(ph) + 1) / 2));
    }
    case 'flicker': return Math.sin(x * 97 + y * 41 + Math.floor(time * 8 * sp)) > 0.6 ? mix(c1, [255, 255, 255], 0.4) : mix([10, 10, 12], c1, 0.35);
    case 'circle': { const r = Math.hypot((x - 0.5) * 2.2, y - 0.5); return mix(c1, c2, (Math.sin(r * 14 - time * 5 * sp) + 1) / 2); }
    case 'spinner': return hsl((Math.atan2(y - 0.5, (x - 0.5) * 2.4) * 180) / Math.PI + time * 160 * sp * dir);
    case 'water': return hsl(205 + 70 * Math.sin(x * 5 + time * 0.8 * sp) + 45 * Math.cos(y * 4 - time * 0.6 * sp), 75, 55);
    case 'temp': {
      // three colour points at their temperatures, like the backend (start / middle / end)
      const v = id.startsWith('gpu') ? live.gpu : id.startsWith('liquid') ? live.liquid : live.cpu;
      const pts = [p.start, p.middle, p.end].filter((c) => c && (c.brightness || 0) > 0);
      if (pts.length >= 2 && pts.some((c) => c.temperature)) {
        const k = pts.findIndex((c) => v <= (c.temperature || 0));
        if (k <= 0) return mix(rgbArr(pts[0]), rgbArr(pts[0]), 0);
        const lo = pts[k - 1], hi = pts[k];
        return mix(rgbArr(lo), rgbArr(hi), (v - lo.temperature) / ((hi.temperature - lo.temperature) || 1));
      }
      const lo = p.minTemp || 30, hi = p.maxTemp || 80;
      return mix(c1, c2, Math.max(0, Math.min(1, (v - lo) / (hi - lo || 1))));
    }
    case 'off': return '#1c1d20';
    case 'static': return hasColors ? mix(a, a, 0) : '#ffffff';
    default: return hsl(time * 30);
  }
}

/* ---- live temperatures for the temperature effects (polled only while a temperature preview runs and the tab is visible) ---- */
let tempTimer = null;
async function pollTemps() {
  const [cpu, gpu] = await Promise.all([api.cpuTemp().catch(() => null), api.gpuTemp().catch(() => null)]);
  if (typeof cpu === 'number' && cpu > 0) live.cpu = cpu;
  if (typeof gpu === 'number' && gpu > 0) live.gpu = gpu;
  if (typeof liveExtra.liquid === 'function') { const v = liveExtra.liquid(); if (v > 0) live.liquid = v; }
}
export const liveExtra = { liquid: null };   // set by app.js: coolant temperature from AIO / pump channels
const tempShown = () => { for (const l of loops) if (l.temp) return true; return false; };
function ensureTemps() {
  if (tempTimer) return;
  if (!document.hidden) pollTemps();
  tempTimer = setInterval(() => {
    if (!tempShown()) { clearInterval(tempTimer); tempTimer = null; }   // no temperature effect on screen any more
    else if (!document.hidden) pollTemps();
  }, 2000);
}
// back from the background: the readings are old, refresh them at once
document.addEventListener('visibilitychange', () => { if (!document.hidden && tempTimer && tempShown()) pollTemps(); });

/* ---- how a lit LED is shown on a drawing ----
   The drawings show the colour itself (no mix with the page). LEDs look brighter than their share of the full
   brightness, so a device brightness b (0..1) is shown as 0.6 + 0.4 x b of the colour; 0 is off. An LED that is black
   (off) is drawn unlit, never as a black part a person cannot see on the dark page. */
export const shownLevel = (b) => (b === null || b === undefined ? 1 : b <= 0 ? 0 : 0.6 + 0.4 * Math.min(1, b));
// [r, g, b] (0..255) -> 'rgb(...)' as shown, or null for an LED that is off (black, or brightness 0)
export function shownRgb(rgb, b = null) {
  const f = shownLevel(b);
  if (!rgb || !f || !(rgb[0] > 0 || rgb[1] > 0 || rgb[2] > 0)) return null;
  return `rgb(${rgb.slice(0, 3).map((v) => Math.round(Math.min(255, v * f))).join(',')})`;
}
// a colour written as #rrggbb or rgb(r, g, b) that is black
export const isBlack = (c) => typeof c === 'string' && (/^#0{6}$/i.test(c.trim()) || /^rgba?\(\s*0\s*,\s*0\s*,\s*0\s*[,)]/.test(c.trim()));

/* ---- effect loops: several may run, each stops when its container leaves the DOM ----
   With opts.ledOf(el) -> { group, index, n } the colours come from the port of the backend
   effects (fxengine.js) by LED index, exactly like the hardware. Without it, or for effects
   the engine does not know, a position based approximation is used.
   opts.deviceBrightness (0..1, or a function giving it, read on every frame so a brightness slider can be followed while it
   moves; call reset() then): the engine computes the full colours, the drawing shows them at shownLevel; an LED that
   is off gets opts.off (default null = unlit; pages that set a fill attribute pass their unlit colour). */
const loops = new Set();
export function runEffect(container, selector, effectOf, apply, opts = {}) {
  if (!container) return;
  const box = container.getBoundingClientRect();
  const scope = container.shadowRoot || container; // keyboards render inside a shadow root
  const items = [...scope.querySelectorAll(selector)].map((el) => {
    const r = el.getBoundingClientRect();
    const ref = opts.localTo ? el.closest(opts.localTo).getBoundingClientRect() : box;
    return { el, led: opts.ledOf ? opts.ledOf(el) : null, x: (r.left + r.width / 2 - ref.left) / (ref.width || 1), y: (r.top + r.height / 2 - ref.top) / (ref.height || 1) };
  });
  const engines = new Map();   // group|id -> engine (null = not supported)
  const engineFor = (it, fx) => {
    if (!it.led) return null;
    const k = `${it.led.group}|${fx.id}`;
    if (!engines.has(k)) engines.set(k, createEngine({ id: fx.id, n: it.led.n, profile: fx.profile || {}, deviceBrightness: devB() == null ? null : 1, isAIO: !!it.led.isAIO, hasLCD: !!it.led.hasLCD }));
    return engines.get(k);
  };
  const off = 'off' in opts ? opts.off : null;
  const devB = () => (typeof opts.deviceBrightness === 'function' ? opts.deviceBrightness() : opts.deviceBrightness);
  const loop = { id: 0, temp: items.some((it) => /temperature/.test(effectOf(it.el)?.id || '')) }, t0 = performance.now();
  let last = 0, settled = false;
  if (loop.temp) ensureTemps();
  // an element is only touched when its colour changed since the last frame
  const paint = (it, c) => { if (it.last !== c) { it.last = c; apply(it.el, c); } };
  const frame = (now) => {
    if (!document.body.contains(container)) { loops.delete(loop); return; }
    if (now - last > 33) {
      const elapsed = now - t0, time = elapsed / 1000, frames = new Map();
      // with the engine (ledOf) static and off do not depend on time: one pass, then no frames until reset()
      let still = !!opts.ledOf;
      items.forEach((it) => {
        const fx = effectOf(it.el); if (!fx) { still = false; return; }
        if (fx.id !== 'static' && fx.id !== 'off') still = false;
        // the page knows the LED mapping and this element has no LED (e.g. media keys of a zone keyboard): unlit, as on the device
        if (opts.ledOf && !it.led) { paint(it, opts.unlit || 'rgb(40,42,46)'); return; }
        const eng = engineFor(it, fx);
        if (eng) {
          const k = `${it.led.group}|${fx.id}`;
          if (!frames.has(k)) frames.set(k, eng.frame(elapsed, live));
          const c = frames.get(k)[it.led.index];
          if (c) paint(it, shownRgb(c, devB()) ?? off);
        } else { still = false; paint(it, effectColor(fx.id, it.x, it.y, time, fx.profile)); }
      });
      last = now;
      if (still && items.length) { settled = true; loops.delete(loop); return; }
    }
    loop.id = requestAnimationFrame(frame);
  };
  loop.id = requestAnimationFrame(frame);
  loops.add(loop);
  return {
    stop: () => { cancelAnimationFrame(loop.id); loops.delete(loop); },
    reset: () => {   // call after profile changes so engines pick them up
      engines.clear(); items.forEach((it) => { it.last = undefined; });   // undefined: null is a colour here (off)
      if (settled) { settled = false; last = 0; loops.add(loop); loop.id = requestAnimationFrame(frame); }
    }
  };
}
export const stopEffects = () => { loops.forEach((l) => cancelAnimationFrame(l.id)); loops.clear(); };

/* ---- effect settings card (real RGB profile of the device) ----------------------------
   Same fields as the classic RGB editor, shown only where the effect uses them. */
const used = (c) => (c?.brightness || 0) > 0;
// effects whose backend code reads the start/end colours (src/rgb); unknown future ids get the pickers too
const NO_COLORS = new Set(['rainbow', 'pastelrainbow', 'spiralrainbow', 'pastelspiralrainbow', 'watercolor', 'nebula', 'colorwarp', 'gradient', 'off', 'led', 'keyboard']);
// the backend uses random colours while start or end is an empty colour; saving always stores real ones
// effects that only read the start colour (src/rgb/static.go, rotator.go)
const ONE_COLOR = new Set(['static', 'rotator']);
const isRandom = (p) => !used(p.start) || !used(p.end);
const DEFAULT_A = { red: 255, green: 0, blue: 0, brightness: 1 }, DEFAULT_B = { red: 0, green: 0, blue: 255, brightness: 1 };
const cpick = (c, attr, label) => `<span class="cpick" style="background:${rgbToHex(c)}"><input type="color" value="${rgbToHex(c)}" ${attr} aria-label="${esc(label)}"></span>`;
const hasGradient = (p) => p && p.gradients !== null && p.gradients !== undefined && typeof p.gradients === 'object';
function gradientBar(p) {
  const st = Object.values(p.gradients || {}).sort((a, b) => (a.position || 0) - (b.position || 0));
  const bg = st.length > 1 ? `linear-gradient(90deg, ${st.map((g) => `${rgbToHex(g)} ${Math.round((g.position || 0) * 100)}%`).join(', ')})` : st.length ? rgbToHex(st[0]) : 'var(--field)';
  return `<div class="grad-bar" data-grad style="background:${bg}">${Object.entries(p.gradients || {}).map(([k, g]) => `<button type="button" class="grad-stop" data-stop="${k}" style="left:${(g.position || 0) * 100}%;--c:${rgbToHex(g)}" title="${t('fx.stopHint')}" aria-label="${t('fx.color')}"></button>`).join('')}</div>`;
}
// The backend speed is the length of one effect cycle (1 = fastest, 10 = slowest; firmware effects
// use the same rule). The slider shows a tempo instead, so right means faster; the stored value is unchanged.
const tempoOf = (speed, max) => Math.min(max, Math.max(1, max + 1 - Math.round(+speed || 1)));
const effectRow = (label, control, note) => `<div class="field-row">${label} ${control}${note ? `<span class="fx-note">${note}</span>` : ''}</div>`;
// colorLevel: the brightness is part of the colour itself (a keyboard whose brightness steps leave "static" alone, the K100):
// the brightest channel is the level, the base colour is the colour at full level. 10 % at least.
const levelOf = (c) => { const m = Math.max(c?.red | 0, c?.green | 0, c?.blue | 0); return m ? Math.max(10, Math.round(m / 2.55)) : 100; };
const baseOf = (c) => { const m = Math.max(c?.red | 0, c?.green | 0, c?.blue | 0); if (!m) return c; const f = 255 / m; return { ...c, red: Math.round((c.red | 0) * f), green: Math.round((c.green | 0) * f), blue: Math.round((c.blue | 0) * f) }; };
export function effectCard(id, p = {}, { direction = true, alternate = true, maxTemperature = 120, row = effectRow, colorLevel = false } = {}) {
  const temp = TEMP.has(id), grad = hasGradient(p);
  const speed = !NO_SPEED.has(id);
  const sMax = SPEED_3.has(id) ? 3 : 10;
  const two = !temp && !grad && !NO_COLORS.has(id);
  const single = two && ONE_COLOR.has(id);
  // random colours: show the colours that will be stored once something is changed
  const random = two && isRandom(p);
  if (random) { p._a = used(p.start) ? p.start : DEFAULT_A; p._b = used(p.end) ? p.end : (single ? p._a : DEFAULT_B); }
  const ca = random ? p._a : p.start, cb = random ? p._b : p.end;
  return `
    <div class="fx-head"><span class="fx-dot"></span><h3>${esc(fxName(id))}</h3></div>
    ${speed ? row(t('fx.speed'), ui.slider(1, sMax, tempoOf(p.speed, sMax), t('fx.speed'), '', 1, `data-fx-speed data-max="${sMax}"`), WEAK_SPEED.has(id) ? t('fx.speedWeak') : '') : ''}
    ${direction && (+p.rgbDirection || 0) > 0 ? `<div class="field-row">${t('fx.direction')} ${ui.seg(DIRS, String(p.rgbDirection), t('fx.direction'), 'data-fx-dir')}</div>` : ''}
    ${single ? row(t('fx.color'), `<span class="fx-colors">${cpick(colorLevel ? baseOf(ca) : ca, 'data-fx-c="both"', t('fx.color'))}</span>`) : ''}
    ${single && colorLevel ? row(t('light.brightness'), ui.slider(10, 100, levelOf(ca), t('light.brightness'), ' %', 1, 'data-fx-level')) : ''}
    ${two && !single ? row(t('fx.colors'), `<span class="fx-colors">${cpick(ca, 'data-fx-c="start"', t('fx.color1'))}${cpick(cb, 'data-fx-c="end"', t('fx.color2'))}</span>`) : ''}
    ${random ? `<p class="small" data-fx-random>${t('fx.randomNote')}</p>` : ''}
    ${temp ? `<div class="fx-tpoints">${coldHot()}${['start', 'middle', 'end'].map((k, i) => `<label class="fx-tpoint">
      ${cpick(p[k], `data-fx-c="${k}"`, `${t('fx.color')} ${i + 1}`)}
      <span class="fx-tval"><input type="number" min="0" max="${maxTemperature}" value="${Math.round(p[k]?.temperature || 0)}" style="--n:${String(Math.round(p[k]?.temperature || 0)).length}" data-fx-t="${k}" aria-label="${t('fx.temps')} ${i + 1}"><span class="u">°C</span></span></label>`).join('<span class="fx-tline"></span>')}</div>` : ''}
    ${id === 'probe-temperature' ? `<div class="field-row">${t('fx.range')} <span class="fx-range">${ui.slider(0, 100, p.minTemp || 30, t('fx.min'), ' °C', 1, 'data-fx-min')}${ui.slider(0, 100, p.maxTemp || 80, t('fx.max'), ' °C', 1, 'data-fx-max')}</span></div>` : ''}
    ${alternate && ALT.has(id) ? `<div class="field-row">${t('fx.alternate')} ${ui.toggle(!!p.alternateColors, t('fx.alternate'), 'data-fx-alt')}</div>` : ''}
    ${grad ? `<div class="fx-grad"><div class="field-row"><span class="fx-glbl">${t('fx.gradient')}</span> <button type="button" class="btn small" data-grad-add>${t('fx.addStop')}</button></div>
      <div data-grad-box>${gradientBar(p)}</div><span class="small">${t('fx.gradHint')}</span>
      <input type="color" class="cpicker" data-grad-pick tabindex="-1" aria-hidden="true"></div>` : ''}
    ${id === 'off' ? `<p class="small">${t('fx.offNote')}</p>` : ''}
    ${id !== 'off' ? `<span class="fx-saved" data-fx-saved role="status" aria-live="polite"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 8.5l3.2 3L13 4.5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg><span>${t('common.saved')}</span></span>` : ''}`;
}

// These drivers accept colours, speed and gradient stops. Direction and alternate colours are ignored.
export function peripheralEffectCard(id, profile, withSave = false) {
  if (!profile || ['off', 'mouse', 'headset', 'controller', 'stand', 'mousepad'].includes(id)) return '';
  return effectCard(id, profile, { direction: false, alternate: false, maxTemperature: 105 }) +
    (withSave ? `<div class="actions"><button type="button" class="btn primary" data-effect-save disabled>${t('adv.save')}</button></div>` : '');
}

// `p` is mutated for the preview. The caller can stage settings for an explicit save.
export function bindEffectCard(root, serial, id, p, onChange = null, stage = null) {
  if (!root) return;
  let timer = null;
  const usesColors = !NO_COLORS.has(id) && !TEMP.has(id);
  const fixed = (k) => (usesColors && !used(p[k]) ? (k === 'start' ? p._a : p._b) || p[k] : p[k]);
  const color = (c) => ({ red: c?.red | 0, green: c?.green | 0, blue: c?.blue | 0, temperature: +(c?.temperature || 0) });

  let savedTimer = null;
  const flashSaved = () => {
    const el = $('[data-fx-saved]', root); if (!el) return;
    el.classList.add('on'); clearTimeout(savedTimer); savedTimer = setTimeout(() => el.classList.remove('on'), 1800);
  };
  const save = () => {
    // like the backend: once saved, the shown colours are fixed (brightness 1), no more random colours
    if (usesColors && isRandom(p)) {
      p.start = { ...fixed('start'), brightness: 1 }; p.end = { ...fixed('end'), brightness: 1 };
      $('[data-fx-random]', root)?.remove();
    }
    onChange?.();   // live preview picks up the change at once
    const body = {
      deviceId: serial, profile: id, speed: Math.max(1, +p.speed || 1),
      // the backend stores every colour it gets (also black): send the colours shown in the card
      startColor: color(fixed('start')), middleColor: color(p.middle), endColor: color(fixed('end')),
      rgbDirection: +p.rgbDirection || 0, alternateColors: !!p.alternateColors
    };
    if (hasGradient(p)) {
      body.colorZones = {};
      Object.values(p.gradients).sort((a, b) => (a.position || 0) - (b.position || 0)).forEach((g, i) => {
        body.colorZones[i] = { red: g.red | 0, green: g.green | 0, blue: g.blue | 0, brightness: +(g.brightness ?? 1), position: +(+g.position || 0).toFixed(2), Hex: rgbToHex(g) };
      });
    }
    if (id === 'probe-temperature') { body.rgbMinTemp = +p.minTemp || 0; body.rgbMaxTemp = +p.maxTemp || 0; }
    if (stage) { stage(body); return; }
    clearTimeout(timer);
    timer = setTimeout(async () => {
      // the backend writes the effect settings (speed, colours ...) to the RGB profile at once: show that it is kept
      try { const r = await put('/api/color/change', body); if (r.status !== 1) toast(r.message, 'warn'); else flashSaved(); } catch (e) { toast(e.message, 'error'); }
    }, 400);
  };
  $('[data-fx-speed]', root)?.addEventListener('input', (e) => { p.speed = +e.target.dataset.max + 1 - +e.target.value; save(); });
  $('[data-fx-dir]', root)?.addEventListener('segchange', (e) => { p.rgbDirection = +e.detail; save(); });
  // with a level slider (effectCard colorLevel) the picker holds the base colour and the colour sent is base x level
  const level = $('[data-fx-level]', root);
  const scaled = (hex) => { const c = hexToRgb(hex), f = level ? +level.value / 100 : 1; return { red: Math.round(c.red * f), green: Math.round(c.green * f), blue: Math.round(c.blue * f) }; };
  $$('[data-fx-c]', root).forEach((inp) => inp.addEventListener('input', () => {
    const keys = inp.dataset.fxC === 'both' ? ['start', 'end'] : [inp.dataset.fxC];
    keys.forEach((k) => { p[k] = { ...(p[k] || {}), ...scaled(inp.value), brightness: p[k]?.brightness || 1 }; });
    inp.parentElement.style.background = inp.value; save();
  }));
  level?.addEventListener('input', () => $('[data-fx-c="both"]', root)?.dispatchEvent(new Event('input')));
  $$('[data-fx-t]', root).forEach((inp) => inp.addEventListener('change', () => {
    const temperature = Math.min(+inp.max, Math.max(+inp.min, +inp.value || 0));
    inp.value = temperature;
    p[inp.dataset.fxT] = { ...(p[inp.dataset.fxT] || {}), temperature };
    save();
  }));
  $('[data-fx-min]', root)?.addEventListener('input', (e) => { p.minTemp = +e.target.value; save(); });
  $('[data-fx-max]', root)?.addEventListener('input', (e) => { p.maxTemp = +e.target.value; save(); });
  $('[data-fx-alt]', root)?.addEventListener('change', (e) => { p.alternateColors = e.target.checked; save(); });
  // gradient: click a point to change its colour, drag to move it, double-click removes it
  const box = $('[data-grad-box]', root);
  if (box) {
    const picker = $('[data-grad-pick]', root);
    const redraw = () => { box.innerHTML = gradientBar(p); wire(); };
    const wire = () => {
      const bar = $('[data-grad]', box);
      $$('[data-stop]', box).forEach((h) => {
        const k = h.dataset.stop;
        let moved = false;
        h.addEventListener('pointerdown', (e) => {
          moved = false; h.setPointerCapture(e.pointerId);
          const mv = (ev) => { const r = bar.getBoundingClientRect(); p.gradients[k].position = Math.max(0, Math.min(1, (ev.clientX - r.left) / r.width)); h.style.left = `${p.gradients[k].position * 100}%`; moved = true; };
          const up = () => { h.removeEventListener('pointermove', mv); h.removeEventListener('pointerup', up); if (moved) { redraw(); save(); } };
          h.addEventListener('pointermove', mv); h.addEventListener('pointerup', up);
        });
        h.addEventListener('click', () => {
          if (moved) return;
          picker.value = rgbToHex(p.gradients[k]);
          // one handler at a time: a dialog closed without a choice must not leave its stop waiting for the next choice
          // (it would take that colour too, or fail on a stop removed meanwhile)
          picker.onchange = () => {
            picker.onchange = null;
            if (!p.gradients[k]) return;
            p.gradients[k] = { ...p.gradients[k], ...hexToRgb(picker.value), brightness: p.gradients[k].brightness || 1 };
            redraw(); save();
          };
          openPicker(picker);
        });
        h.addEventListener('dblclick', () => {
          if (Object.keys(p.gradients).length <= 2) return;
          delete p.gradients[k];
          p.gradients = Object.fromEntries(Object.values(p.gradients).map((g, i) => [i, g]));
          redraw();
          save();
        });
      });
    };
    wire();
    $('[data-grad-add]', root)?.addEventListener('click', () => {
      const keys = Object.keys(p.gradients).map(Number);
      p.gradients[(keys.length ? Math.max(...keys) : -1) + 1] = { red: 255, green: 255, blue: 255, brightness: 1, position: 0.5 };
      redraw(); save();
    });
  }
}

export function bindSavedEffectCard(root, serial, id, profile, onChange) {
  if (!root) return;
  const save = $('[data-effect-save]', root);
  let pending;
  bindEffectCard(root, serial, id, profile, onChange, (body) => {
    pending = body;
    save.disabled = false;
  });
  save.addEventListener('click', async () => {
    if (!pending) return;
    root.inert = true;
    save.disabled = true;
    try {
      if (await act(api.putColorProfile(pending))) pending = null;
    } finally {
      root.inert = false;
      save.disabled = !pending;
    }
  });
}

/* ---- colour slots: 4 editable presets + up to 10 own colours, stored on the server ---- */
const MAX_OWN = 10;
export const colorSlots = { presets: ['#ffffff', '#ff2a2a', '#34d3e6', '#2f4bff'], own: [] };
export function loadSlots(layout) {
  const s = layout?.colorSlots;
  if (s && Array.isArray(s.presets) && Array.isArray(s.own)) { colorSlots.presets = s.presets.slice(0, 4); colorSlots.own = s.own.slice(0, MAX_OWN); }
}
const saveSlots = () => api.setUiLayout('colorSlots', colorSlots).catch(() => {});

function slotsHtml(current) {
  const cur = (current || '').toLowerCase();
  const dot = (c, kind, i) => `<span class="cdot-wrap"><button type="button" class="cdot ${c.toLowerCase() === cur ? 'on' : ''}" style="--c:${c}" data-cdot="${kind}:${i}" title="${t('paint.dotHint')}" aria-label="${t('paint.color')} ${i + 1}"></button>${kind === 'o' ? `<button type="button" class="cdot-x" data-cdel="${i}" aria-label="${t('paint.remove')}">×</button>` : ''}</span>`;
  return `<div class="cslots"><div class="cslots-row">${colorSlots.presets.map((c, i) => dot(c, 'p', i)).join('')}${colorSlots.own.map((c, i) => dot(c, 'o', i)).join('')}${colorSlots.own.length < MAX_OWN
    ? `<button type="button" class="cdot add" data-cadd title="${t('paint.add')}" aria-label="${t('paint.add')}"><svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><path d="M6 1v10M1 6h10" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg></button>` : ''}</div>
    <span class="small">${t('paint.slotsHint', { n: colorSlots.own.length, max: MAX_OWN })}</span></div>
    <input type="color" class="cpicker" data-cpicker tabindex="-1" aria-hidden="true">`;
}

// opens the colour dialog of an <input type="color">; showPicker throws without a user activation (and is missing in older
// browsers): then the plain click, which the browser ignores in that case, instead of an uncaught error
const openPicker = (input) => { try { input.showPicker(); } catch { input.click(); } };

// brightness of the colour (brightness: true): the colour that goes out is the chosen one dimmed to this share, so it works with every
// driver (a dimmer colour is a dimmer LED)
const dimHex = (hex, level) => {
  if (level >= 100) return hex;
  const n = parseInt(String(hex).slice(1), 16), f = level / 100;
  return '#' + [n >> 16, (n >> 8) & 255, n & 255].map((c) => Math.round(c * f).toString(16).padStart(2, '0')).join('');
};
// the colour the card starts with (the chosen key's) split into the full colour and its brightness (steps of 5 %, as the slider), so
// the slider starts where the key stands and goes up again as well as down; black stays black at 100 %
const splitHex = (hex) => {
  const c = hexToRgb(hex), m = Math.max(c.red, c.green, c.blue);
  return m ? [rgbToHex(baseOf(c)), Math.min(100, Math.max(5, Math.round(m / 2.55 / 5) * 5))] : [hex, 100];
};

// headHtml replaces the title (e.g. a menu of the zones); apply: false leaves out the main button, for pages where a pick is taken at
// once and saved with the page's own button
export function paintCard({ title, sub = '', headHtml = '', color = '#ffffff', scopes = null, scope = null, applyLabel, apply = true, applyAll = false, applyAllLabel, brightness = false }) {
  const [base, level] = brightness ? splitHex(color) : [color, 100];
  return `
    <div class="paint-head"><span class="paint-chip" style="background:${brightness ? dimHex(base, level) : color}" data-paint-chip></span>
      <div>${headHtml || `<h3>${esc(title)}</h3>`}${sub ? `<span class="small">${esc(sub)}</span>` : ''}</div></div>
    <div data-slots data-current="${base}">${slotsHtml(base)}</div>
    ${brightness ? `<div class="paint-bright" title="${esc(t('paint.brightnessHint'))}"><span class="paint-bright-l">${t('paint.brightness')}</span>${ui.slider(5, 100, level, t('paint.brightness'), ' %', 5, 'data-paint-bright')}</div>` : ''}
    ${scopes ? `<div class="paint-scope"><span class="group-label">${t('paint.applyTo')}</span>${ui.seg(scopes, scope, t('paint.applyTo'))}</div>` : ''}
    ${apply ? `<button type="button" class="btn primary paint-apply" data-paint-apply>${esc(applyLabel || t('paint.apply'))}</button>` : ''}
    ${applyAll ? `<button type="button" class="btn paint-apply" data-paint-apply-all>${esc(applyAllLabel || t('paint.applyAll'))}</button>` : ''}`;
}

export function bindPaintCard(root, onApply, onColor) {
  const box = $('[data-slots]', root), chip = $('[data-paint-chip]', root);
  if (!box) return;
  let current = box.dataset.current;
  let scope = $('.paint-scope .seg button[aria-pressed="true"]', root)?.dataset.v;
  const bright = $('[data-paint-bright]', root);
  const out = () => (bright ? dimHex(current, +bright.value) : current);   // the colour that goes out
  const redraw = () => { box.innerHTML = slotsHtml(current); if (chip) chip.style.background = out(); wire(); onColor?.(out(), scope); };
  bright?.addEventListener('input', () => { if (chip) chip.style.background = out(); onColor?.(out(), scope); });
  // one handler at a time: a dialog closed without a choice must not leave its slot waiting for the next choice
  const pick = (start, onPick) => {
    const p = $('[data-cpicker]', box); p.value = start;
    p.onchange = () => { p.onchange = null; onPick(p.value); };
    openPicker(p);
  };
  function wire() {
    $$('[data-cdot]', box).forEach((b) => {
      const [kind, i] = b.dataset.cdot.split(':'), list = kind === 'p' ? colorSlots.presets : colorSlots.own;
      // select at once (no redraw, so a following dblclick still hits this button)
      b.addEventListener('click', () => {
        current = list[+i];
        $$('[data-cdot]', box).forEach((o) => o.classList.toggle('on', o === b));
        if (chip) chip.style.background = out();
        onColor?.(out(), scope);
      });
      b.addEventListener('dblclick', () => pick(list[+i], (c) => { list[+i] = c; current = c; saveSlots(); redraw(); }));
    });
    $$('[data-cdel]', box).forEach((x) => x.addEventListener('click', (e) => { e.stopPropagation(); colorSlots.own.splice(+x.dataset.cdel, 1); saveSlots(); redraw(); }));
    $('[data-cadd]', box)?.addEventListener('click', () => pick(current, (c) => {
      if (colorSlots.own.length >= MAX_OWN) return toast(t('paint.full', { max: MAX_OWN }), 'warn');
      colorSlots.own.push(c); current = c; saveSlots(); redraw();
    }));
  }
  wire();
  $('.paint-scope .seg', root)?.addEventListener('segchange', (e) => { scope = e.detail; onColor?.(out(), scope); });
  $('[data-paint-apply]', root)?.addEventListener('click', () => onApply(out(), scope));
  $('[data-paint-apply-all]', root)?.addEventListener('click', () => onApply(out(), 'all'));
}
