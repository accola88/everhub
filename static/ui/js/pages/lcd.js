// LCD editor: square stage where the circle is the real 480 × 480 display.
// Image / GIF mode: pan + zoom the original image and place live overlays (value, time, date, text);
// "Apply" stores the layout (/api/ui/lcd/layout) and sets the image. While editing, the stage draws a
// fast browser draft; when idle it shows the frame rendered by the backend (/api/ui/lcd/preview), so the
// preview is exactly what the display will show. Other modes are previewed with the backend generators.
import { $, $$, esc, ui, mount, act, toast } from '../core.js';
import { t, tName } from '../i18n.js';
import { api, get, post, put, del, rgbToHex, hexToRgb } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { channelsOf, chName } from './shared.js';
import { head } from './device.js';
import { live } from '../effects.js';
import { croppedDrawing, drawingName, drawingSvg } from './device-art.js';

const IMAGE_MODE = 10, STAGE = 720, DISP = 520, ZMIN = 0.2, ZMAX = 4;
// the pump head around the preview (user drawing "rahmen-mit-ringen.svg"): its three rounded outlines and
// one circle at the display edge; the canvas below holds the display picture
const HEAD_BOX = '550 94.5 948 950.5';
const HEAD_BODY = `<path d="M760 94.5H1288A210 211 0 0 1 1498 305.5V827A215 218 0 0 1 1283 1045H765A215 218 0 0 1 550 827V305.5A210 211 0 0 1 760 94.5Z"/>
  <path d="M760 134H1288A171.3 171.6 0 0 1 1459.3 305.6V828A177 178.3 0 0 1 1282.3 1006.3H765.7A177 178.3 0 0 1 588.7 828V305.6A171.3 171.6 0 0 1 760 134Z"/>
  <path d="M771 155.2H1277A160.3 161.2 0 0 1 1437.3 316.4V826A161 159.7 0 0 1 1276.3 985.7H771.7A161 159.7 0 0 1 610.7 826V316.4A160.3 161.2 0 0 1 771 155.2Z"/>`;
const HEAD_RIM = '<circle cx="1024" cy="571.5" r="308.7"/>';
// Front-view crop and the inner display circle in the source SVG coordinates.
const LCD_HOUSING = {
  'elitelcd': { crop: [145, 183, 827], screen: [558.4, 596.4, 280.2] },
  'icue-link-aio-lcd': { crop: [96, 138, 876], screen: [480.45, 576, 215.4] },
  'nautilus-lcd': { crop: [160, 165, 822], screen: [571.35, 576.05, 266.45] },
  'xc7-elite-lcd': { crop: [6, 71, 1010], screen: [511.3, 576.3, 239.4] },
  'xd5-elite-lcd': { crop: [395, 638, 442], screen: [615.9, 886.8, 117], view: 'vorderansicht' }
};
const st = {};                 // per serial:channel editor state
let raf = 0, idleTimer = null, modeTimer = null, fontReady = null;
let lastStage = null;            // the stage picture before the page was rebuilt, shown until the new one is there
const miniCache = new Map();     // tile key -> picture url already shown
const enc = encodeURIComponent;

/* the font the display uses, so the browser draft matches the backend rendering */
function loadFont() {
  if (!fontReady) fontReady = new FontFace('OLHLcd', 'url(/api/ui/lcd/font)').load().then((f) => { document.fonts.add(f); return 'OLHLcd'; }).catch(() => 'Barlow');
  return fontReady;
}
// resolves once the tab is visible again (the preview loops pause while the page is in the background)
const whenVisible = () => new Promise((res) => { const f = () => { if (!document.hidden) { document.removeEventListener('visibilitychange', f); res(); } }; document.addEventListener('visibilitychange', f); f(); });
// the last few pictures only (every GIF decoder holds its frames in memory): least recently used first out
const LRU_MAX = 4;
function lru(map, key, make) {
  if (map.has(key)) { const v = map.get(key); map.delete(key); map.set(key, v); return v; }
  const v = make(); map.set(key, v);
  while (map.size > LRU_MAX) map.delete(map.keys().next().value);
  return v;
}
const imgCache = new Map();
function source(name) {
  return lru(imgCache, name, () => new Promise((res) => { const i = new Image(); i.onload = () => res(i); i.onerror = () => res(null); i.src = `/api/ui/lcd/source?name=${enc(name)}`; }));
}
// the preview never asks for more than ~15 pictures a second, whatever delay the file or the backend names
// (the device and the saved layout keep the real delay)
const PREVIEW_MIN_MS = 66;
// an animation is kept as pictures in the browser up to this many frames (a 480 x 480 picture is about 1 MB)
const CACHE_MAX_FRAMES = 80;

/* overlays: browser draft text (the backend renders the same strings) */
const DATE_FORMATS = { 'dd.mm.yyyy': '14.11.2026', 'mm/dd/yyyy': '11/14/2026', 'yyyy-mm-dd': '2026-11-14', 'dd. MMM': '14. Nov' };
function overlayText(o) {
  const d = new Date(), p2 = (n) => String(n).padStart(2, '0');
  if (o.type === 'time') {
    if (!o.hour12) return `${p2(d.getHours())}:${p2(d.getMinutes())}`;
    const h = d.getHours() % 12 || 12; return `${h}:${p2(d.getMinutes())} ${d.getHours() < 12 ? 'AM' : 'PM'}`;
  }
  if (o.type === 'date') {
    const f = o.dateFormat || 'dd.mm.yyyy';
    if (f === 'mm/dd/yyyy') return `${p2(d.getMonth() + 1)}/${p2(d.getDate())}/${d.getFullYear()}`;
    if (f === 'yyyy-mm-dd') return `${d.getFullYear()}-${p2(d.getMonth() + 1)}-${p2(d.getDate())}`;
    if (f === 'dd. MMM') return `${p2(d.getDate())}. ${d.toLocaleDateString('en-US', { month: 'short' })}`;
    return `${p2(d.getDate())}.${p2(d.getMonth() + 1)}.${d.getFullYear()}`;
  }
  if (o.type === 'text') return o.text || '';
  if (o.sensor === 'cpuLoad' || o.sensor === 'gpuLoad') return `${Math.round(o.sensor === 'cpuLoad' ? live.cpuLoad || 0 : live.gpuLoad || 0)} %`;
  const v = o.sensor === 'gpu' ? live.gpu : o.sensor === 'liquid' ? live.liquid : live.cpu;
  if (o.sensor === 'liquid' && !(v > 0)) return '';
  return `${Math.round(store.dashboard?.celsius === false ? v * 9 / 5 + 32 : v)}°`;
}
const sensorName = (s) => ({ cpu: t('lcdm.cpu-temperature'), gpu: t('lcdm.gpu-temperature'), liquid: t('lcdm.liquid-temperature'), cpuLoad: t('lcd.cpuLoad'), gpuLoad: t('lcd.gpuLoad') }[s] || s);

/* text centred on its ink bounds, exactly like the backend (src/devices/lcd/uilayout_render.go) */
function inkCentred(g, txt, cx, cy) {
  g.textAlign = 'left'; g.textBaseline = 'alphabetic';
  const m = g.measureText(txt);
  g.fillText(txt, cx - (m.actualBoundingBoxRight - m.actualBoundingBoxLeft) / 2 + m.actualBoundingBoxLeft, cy + (m.actualBoundingBoxAscent - m.actualBoundingBoxDescent) / 2);
}

/* stage drawing ---------------------------------------------------------------- */
function baseScale(img, S) { return Math.max(S / img.width, S / img.height); }   // zoom 1 = covers the display
function drawStage(g, s, img, backendFrame, font) {
  const u = DISP / 480, c = STAGE / 2;
  g.save();
  g.clearRect(0, 0, STAGE, STAGE);   // around the display the drawn pump head shows through
  g.translate(c, c); g.rotate((s.rotation * Math.PI) / 2); g.translate(-c, -c);
  if (s.mode === IMAGE_MODE && img) {
    const sc = baseScale(img, DISP) * s.zoom, w = img.width * sc, h = img.height * sc;
    const x = c - w / 2 + s.ox * DISP, y = c - h / 2 + s.oy * DISP;
    // while the position or zoom is being changed (not saved yet) the whole picture shows faintly around the display,
    // so the cropped part stays visible; once saved the housing drawing around the display is left free
    if (s.dirty) { g.globalAlpha = 0.35; g.drawImage(img, x, y, w, h); g.globalAlpha = 1; }
    g.save(); g.beginPath(); g.arc(c, c, DISP / 2, 0, 7); g.clip();
    if (backendFrame && !s.dirty) g.drawImage(backendFrame, c - DISP / 2, c - DISP / 2, DISP, DISP);   // exact backend frame (played)
    else {
      g.fillStyle = s.background || '#000'; g.fillRect(0, 0, STAGE, STAGE); g.drawImage(img, x, y, w, h);
      s.overlays.forEach((o) => {
        const txt = overlayText(o); if (!txt) return;
        g.save(); g.fillStyle = o.color || '#fff'; g.font = `${o.size * u}px ${font}`; inkCentred(g, txt, c - DISP / 2 + o.x * DISP, c - DISP / 2 + o.y * DISP); g.restore();
      });
    }
    g.restore();
    // selection box of the edited overlay
    const o = s.overlays[s.ovSel];
    if (o && s.ovEditing) {
      g.font = `${o.size * u}px ${font}`;
      const mm = g.measureText(overlayText(o) || ' ');
      const bw = (mm.actualBoundingBoxRight - mm.actualBoundingBoxLeft) + 14 * u, bh = (mm.actualBoundingBoxAscent + mm.actualBoundingBoxDescent) + 12 * u;
      const bx = c - DISP / 2 + o.x * DISP - bw / 2, by = c - DISP / 2 + o.y * DISP - bh / 2;
      g.save(); g.setLineDash([6, 5]); g.strokeStyle = 'rgba(106,126,240,.95)'; g.lineWidth = 2; g.strokeRect(bx, by, bw, bh); g.setLineDash([]);
      g.fillStyle = '#fff'; g.strokeStyle = 'rgba(106,126,240,1)'; g.beginPath(); g.rect(bx + bw - 9, by + bh - 9, 18, 18); g.fill(); g.stroke(); g.restore();
      s.box = { bw: bw / DISP, bh: bh / DISP };
    }
  } else if (backendFrame) {
    g.save(); g.beginPath(); g.arc(c, c, DISP / 2, 0, 7); g.clip(); g.drawImage(backendFrame, c - DISP / 2, c - DISP / 2, DISP, DISP); g.restore();
  }
  g.restore();
  // display under glass, kept subtle: a slightly darker edge and a faint reflection top left
  g.save(); g.beginPath(); g.arc(c, c, DISP / 2, 0, 7); g.clip();
  const rim = g.createRadialGradient(c, c, DISP * 0.34, c, c, DISP / 2);
  rim.addColorStop(0, 'rgba(0,0,0,0)'); rim.addColorStop(1, 'rgba(0,0,0,.3)');
  g.fillStyle = rim; g.fillRect(c - DISP / 2, c - DISP / 2, DISP, DISP);
  const glare = g.createLinearGradient(c - DISP / 2, c - DISP / 2, c + DISP * 0.05, c + DISP * 0.05);
  glare.addColorStop(0, 'rgba(255,255,255,.06)'); glare.addColorStop(0.55, 'rgba(255,255,255,0)');
  g.fillStyle = glare; g.fillRect(c - DISP / 2, c - DISP / 2, DISP, DISP);
  g.restore();
  const pct = s.briPct ?? s.brightness;
  if (pct < 100) { g.fillStyle = `rgba(0,0,0,${(1 - pct / 100) * 0.75})`; g.beginPath(); g.arc(c, c, DISP / 2, 0, 7); g.fill(); }
}

/* which XD5 LCD a pump of a LINK System Hub uses, when several XD5 LCDs are connected (POST /api/lcd/device).
   GET /api/ui/lcd/devices lists the LCD modules the backend found; AIO LCDs belong to their AIO and are not offered. */
async function lcdHeads(dev, ch) {
  try {
    const r = await get('/api/ui/lcd/devices');
    return (Array.isArray(r.data) ? r.data : []).filter((m) => m.serial && !m.aio).map((m) => ({ ch, serial: m.serial, name: m.product || m.serial }));
  } catch { return []; }
}

/* page ------------------------------------------------------------------------- */
export async function render({ dev }) {
  cancelAnimationFrame(raf); clearInterval(modeTimer); clearTimeout(idleTimer);
  const d = store.data[dev.serial] || {}, p = d.DeviceProfile || {};
  // LCD settings per channel (LINK hub: maps keyed by channel) or for the whole device (Commander Core: the
  // pump channel; XC7 / Nautilus: channel 0), as the classic pages send them
  const perChannel = p.LCDModes && typeof p.LCDModes === 'object';
  const lcdCh = perChannel ? channelsOf(d).filter((c) => c.channelId in p.LCDModes) : [];
  const pumpCh = (dev.channels || []).find((c) => c.fields.ContainsPump)?.fields.ChannelId;
  const targets = lcdCh.length ? lcdCh.map((c) => [c.channelId, chName(c)]) : [[pumpCh ?? 0, dev.product]];
  const key0 = `${dev.serial}:${(st[dev.serial + ':sel'] ?? targets[0][0])}`;
  const ch = targets.some(([id]) => `${dev.serial}:${id}` === key0) ? +key0.split(':')[1] : targets[0][0];
  st[dev.serial + ':sel'] = ch;
  // the LCD module of an XD5 pump (not of an AIO, which has its own LCD) when the PC has more than one XD5 LCD
  const chData = channelsOf(d).find((c) => c.channelId === ch);
  const isXd5Pump = (dev.channels || []).some((c) => +c.fields.ChannelId === ch && c.fields.ContainsPump) && !chData?.AIO;
  const heads = +d.XD5LCDs > 1 && isXd5Pump && p.LCDDevices && typeof p.LCDDevices === 'object' && String(ch) in p.LCDDevices ? await lcdHeads(dev, ch) : [];
  const headNow = p.LCDDevices?.[ch] || '';
  const drawing = isXd5Pump && headNow ? 'xd5-elite-lcd' : drawingName(dev, chData?.name) || drawingName(dev);
  const housing = LCD_HOUSING[drawing];
  const housingStyle = housing ? (() => {
    const [x, y, size] = housing.crop, [cx, cy, radius] = housing.screen;
    const diameter = 2 * radius * STAGE / DISP;
    return `--lcd-left:${100 * (cx - x - diameter / 2) / size}%;--lcd-top:${100 * (cy - y - diameter / 2) / size}%;--lcd-size:${100 * diameter / size}%`;
  })() : '';
  const pick = (v, fallback) => (v && typeof v === 'object' ? (ch in v ? v[ch] : fallback) : (v ?? fallback));
  const modes = Object.entries(d.LCDModes || {}).map(([k, v]) => [+k, v]).sort((a, b) => (a[0] === IMAGE_MODE ? -1 : b[0] === IMAGE_MODE ? 1 : a[0] - b[0]));
  const [images, layout, font, svg] = await Promise.all([
    get('/api/ui/lcd/images').then((r) => (Array.isArray(r.data) ? r.data : [])).catch(() => []),
    get(`/api/ui/lcd/layout?serial=${enc(dev.serial)}&channel=${ch}`).then((r) => r.data || null).catch(() => null),
    loadFont(),
    drawingSvg(housing ? drawing : null)
  ]);
  const housingSvg = housing && croppedDrawing(svg, `${housing.crop.join(' ')} ${housing.crop[2]}`, housing.view || 'draufsicht');
  const key = `${dev.serial}:${ch}`;
  const devMode = +pick(p.LCDModes, p.LCDMode ?? 0);
  const s = st[key] ||= {
    mode: devMode, image: layout?.image || pick(p.LCDImages, p.LCDImage || '') || images[0]?.name || '',
    zoom: layout?.zoom || 1, ox: layout?.offsetX || 0, oy: layout?.offsetY || 0, background: layout?.background || '#000000',
    overlays: (layout?.overlays || []).map((o) => ({ ...o })), ovSel: 0, ovEditing: false
  };
  s.rotation = +pick(p.LCDRotations, p.LCDRotation ?? 0) || 0;
  s.brightness = +pick(p.LCDBrightness, 100);
  // brightness levels differ per device (LINK 0/33/66/100, Commander Core 1/4/16/64): the preview dims by the label
  const levels = d.LCDBrightnessLevels || null;
  const pctOf = (v) => (levels ? (/off/i.test(levels[v] || '') ? 0 : parseFloat(levels[v]) || 100) : +v);
  s.briPct = pctOf(s.brightness);
  if (!images.some((i) => i.name === s.image)) s.image = images[0]?.name || '';
  const isImg = s.mode === IMAGE_MODE;
  const prof = s.mode >= 100 ? await get('/api/ui/lcd/profiles').then((r) => (r.data || {})[s.mode] || null).catch(() => null) : null;
  if (prof) s.prof = s.prof?.id === s.mode ? s.prof : { id: s.mode, v: JSON.parse(JSON.stringify(prof)) };
  const rot = Object.entries(d.LCDRotations || {}).sort((a, b) => a[0] - b[0]).map(([k]) => [k, `${k * 90}°`]);
  const bri = Object.entries(levels || {}).sort((a, b) => a[0] - b[0]).map(([k, v]) => [k, /off/i.test(v) ? t('lcd.off') : String(v).replace(/\s*%$/, '')]);
  const modeName = (m) => tName('lcdm', (d.LCDModes || {})[m] || String(m));

  // switching picture or mode rebuilds the page: keep the last stage picture, the tile pictures and the scroll
  // position so it does not look like a reload (no fade-in either: one mount key per display)
  const oldCv = $('[data-lcd]');
  if (oldCv) { const c = Object.assign(document.createElement('canvas'), { width: STAGE, height: STAGE }); c.getContext('2d').drawImage(oldCv, 0, 0); lastStage = c; }
  const scrollY = window.scrollY, mainScroll = $('#main')?.scrollTop || 0;
  mount(`lcd-${key}`, `
    ${head(dev, (targets.length > 1 ? `<label style="display:flex;gap:8px;align-items:center">${t('lcd.display')} ${ui.select(targets, ch, t('lcd.display'), 'data-lcd-target')}</label>` : '')
      + (heads.length > 1 ? `<label style="display:flex;gap:8px;align-items:center">${t('lcd.module')} ${ui.select([...(headNow ? [] : [['', '–']]), ...heads.map((h) => [h.serial, `${h.name} · ${h.serial}`])], headNow, t('lcd.module'), 'data-lcd-head')}</label>` : ''))}
    <div class="lcd-stage">
      <div class="lcd-frame device ${housingSvg ? 'art-housing' : ''} ${isImg ? 'editable' : ''}" ${housingSvg ? `style="${housingStyle}" data-art="${drawing}"` : ''} data-lcd-frame>
        ${housingSvg ? housingSvg
          : `<svg class="lcd-body" viewBox="${HEAD_BOX}" aria-hidden="true">${HEAD_BODY}</svg>`}
        <canvas width="${STAGE}" height="${STAGE}" data-lcd aria-label="${t('lcd.preview')}"></canvas><div class="guide"></div>
        ${housingSvg ? '' : `<svg class="lcd-rim" viewBox="${HEAD_BOX}" aria-hidden="true">${HEAD_RIM}</svg>`}
      </div>
      <div class="lcd-status">
        <span class="lcd-live"><i></i>${t('lcd.liveHint')}</span>
        ${s.mode !== devMode ? `<span class="lcd-running">${t('lcd.running', { mode: esc(modeName(devMode)) })}</span>` : ''}
      </div>
      ${isImg ? `<div class="img-tools">
        <div class="zoom-bar"><span>−</span><input type="range" min="${ZMIN}" max="${ZMAX}" step="0.01" value="${s.zoom}" data-zoom aria-label="Zoom"><span>+</span><output data-zoom-out data-manual="1" style="width:44px;text-align:right">${Math.round(s.zoom * 100)} %</output></div>
        <div class="hero-actions"><button type="button" class="btn small" data-fit="contain">${t('lcd.fit')}</button><button type="button" class="btn small" data-fit="cover">${t('lcd.fill')}</button><button type="button" class="btn small" data-fit="center">${t('lcd.center')}</button></div>
        <span class="hint">${t('lcd.panHint')}</span>
      </div>` : ''}
      <div class="mode-groups" role="group" aria-label="${t('lcd.mode')}">
        <div class="mg-tiles">${modeGroups(modes.map(([m]) => m)).flatMap(([, ids]) => ids).map((m) => `<button type="button" class="mode-tile ${m === devMode ? 'active' : ''}" data-mode="${m}" aria-pressed="${m === s.mode}" title="${esc(modeName(m))}${m === devMode ? ` · ${esc(t('lcd.activeNow'))}` : ''}">
          <span class="mt-ring"><img data-mini="${m}" alt="" draggable="false" decoding="async"></span><span class="mt-label">${esc(modeName(m))}</span></button>`).join('')}</div>
        <span class="mg-legend"><i></i>${t('lcd.activeNow')}</span>
      </div>
    </div>
    ${ui.side(isImg ? imageCard(s, images, rot, bri) : `<h3>${esc(modeName(s.mode))}</h3>${prof ? profileCard(s.mode, s.prof.v, images) : `<p class="small">${t('lcd.modeNote')}</p>`}${displayRows(s, rot, bri)}
      <div class="actions stack">${s.mode !== devMode ? `<button type="button" class="btn primary" data-lcd-apply>${prof ? t('lcd.saveUse') : t('lcd.use')}</button>` : ''}${prof ? `<button type="button" class="btn ${s.mode === devMode ? 'primary' : ''}" data-prof-save>${t('adv.save')}</button>` : ''}</div>`)}`, 'lcd-page1');

  window.scrollTo(0, scrollY); const mainEl = $('#main'); if (mainEl) mainEl.scrollTop = mainScroll;
  const rerender = () => render({ dev });
  $('[data-lcd-target]')?.addEventListener('change', (e) => { st[dev.serial + ':sel'] = +e.target.value; rerender(); });
  $('[data-lcd-head]')?.addEventListener('change', async (e) => {
    if (e.target.value && await act(post('/api/lcd/device', { deviceId: dev.serial, channelId: ch, lcdSerial: e.target.value }))) await refreshDevice(dev.serial);
    rerender();
  });
  $$('[data-mode]').forEach((b) => b.addEventListener('click', () => { s.mode = +b.dataset.mode; rerender(); }));

  // mini previews: the backend's own frames as images, scaled by the browser in full quality.
  // They stand still (one frame); only the chosen mode runs: Image / GIF plays its file, Animation its
  // backend frames, the other modes refresh with live values.
  const miniUrl = (m, frame = 0) => (m === IMAGE_MODE
    ? (m === s.mode ? `/api/ui/lcd/source?name=${enc(s.image)}` : `/api/ui/lcd/image?name=${enc(s.image)}&frame=0`)
    : `/api/ui/lcd/modepreview?serial=${enc(dev.serial)}&channel=${ch}&mode=${m}&frame=${frame}&t=${Date.now()}`);
  // a tile keeps the picture it already has (still tiles are not fetched again when the page is rebuilt)
  const miniKey = (m) => (m === IMAGE_MODE ? `${dev.serial}:${ch}:${m}:${s.image}:${m === s.mode}` : `${dev.serial}:${ch}:${m}`);
  const swap = (el, url) => { const im = new Image(); im.onload = () => { el.src = url; miniCache.set(miniKey(+el.dataset.mini), url); }; im.src = url; };   // no flicker
  $$('[data-mini]').forEach((el) => {
    const m = +el.dataset.mini, known = miniCache.get(miniKey(m));
    if (known) el.src = known; else swap(el, miniUrl(m));
  });

  // stage loop: browser draft while editing, backend frame when idle
  const cv = $('[data-lcd]'), g = cv.getContext('2d');
  let img = isImg && s.image ? await source(s.image) : null;
  // player: plays the frames exactly as rendered by the backend, at the GIF / animation frame delays (never faster
  // than PREVIEW_MIN_MS). Live overlays (clock, date, readings) and modes fetch every frame fresh; an animation
  // without them is fetched once, its pictures are kept and the loop runs locally.
  let frame = null, frameOwned = false, playing = 0, needsDraw = true;
  const imgInfo = images.find((i) => i.name === s.image) || {};
  const DEFAULT_DELAY = 50;
  const LIVE_OVERLAY = new Set(['time', 'date', 'value']);
  let cache = { key: '', bmps: [] };   // pictures of the layout shown right now, by frame number
  const dropCache = () => { if (!frameOwned && cache.bmps.includes(frame)) frame = null; cache.bmps.forEach((b) => b?.close?.()); cache = { key: '', bmps: [] }; };
  // a picture the loop made itself is closed when the next one replaces it; the ones of the cache stay until the layout changes
  const setFrame = (bmp, owned) => { const old = frame, was = frameOwned; frame = bmp; frameOwned = owned; needsDraw = true; if (was && old && old !== bmp) old.close?.(); };
  const release = () => { if (frameOwned) frame?.close?.(); frame = null; frameOwned = false; dropCache(); };
  // custom modes render the unsaved draft once something was changed; the saved state otherwise
  const modeFrame = async (n) => {
    const getUrl = `/api/ui/lcd/modepreview?serial=${enc(dev.serial)}&channel=${ch}&mode=${s.mode}&frame=${n}&t=${Date.now()}`;
    if (!s.prof?.touched) return fetch(getUrl);
    const r = await fetch('/api/ui/lcd/modepreview', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ serial: dev.serial, channelId: ch, mode: s.mode, frame: n, profile: profilePayload(s.mode, s.prof.v) }) });
    return r.ok ? r : fetch(getUrl);
  };
  const play = async () => {
    const token = ++playing;
    let n = 0, frames = isImg ? Math.max(1, imgInfo.frames || 1) : 1;
    while (token === playing && document.body.contains(cv)) {
      if (document.hidden) { await whenVisible(); continue; }   // tab in the background: no frames are fetched
      const t0 = performance.now();
      // still images only need a refresh for live overlays (clock, readings), every 2 s; GIFs play at their delays
      let delay = isImg ? (frames > 1 ? Math.max(PREVIEW_MIN_MS, imgInfo.delays?.[n % frames] || DEFAULT_DELAY) : 2000) : 1000;
      const fi = n % frames;
      // an animation without live overlays: one fetch per frame, then local playback (a changed layout starts over)
      let ckey = null;
      if (isImg && frames > 1 && frames <= CACHE_MAX_FRAMES && !s.overlays.some((o) => LIVE_OVERLAY.has(o.type))) {
        ckey = JSON.stringify(layoutOf(s));
        if (cache.key !== ckey) { dropCache(); cache = { key: ckey, bmps: [] }; }
      } else if (cache.bmps.length) dropCache();
      try {
        const cached = ckey ? cache.bmps[fi] : null;
        if (cached) { if (!s.dirty) setFrame(cached, false); }
        else {
          const r = isImg
            ? await fetch('/api/ui/lcd/preview', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ layout: layoutOf(s), frame: fi, serial: dev.serial, channelId: ch }) })
            : await modeFrame(n);
          if (r.ok && token === playing) {
            if (!isImg) {   // animation mode reports its frames and delay
              const fc = +r.headers.get('X-Lcd-Frames') || 0, fd = +r.headers.get('X-Lcd-Delay-Ms') || 0;
              if (fc > 1) { frames = fc; delay = Math.max(PREVIEW_MIN_MS, fd || DEFAULT_DELAY); }
            }
            const bmp = await createImageBitmap(await r.blob());
            if (token !== playing) bmp.close();
            else if (ckey && cache.key === ckey) { cache.bmps[fi] = bmp; if (!s.dirty) setFrame(bmp, false); }
            else if (!s.dirty) setFrame(bmp, true);
            else bmp.close();
          }
        }
      } catch { /* keep the last frame */ }
      n = (n + 1) % Math.max(1, frames);
      if (!isImg && frames <= 1) n = 0;
      await new Promise((res) => setTimeout(res, Math.max(0, delay - (performance.now() - t0))));
    }
    if (!document.body.contains(cv)) release();   // page left: give the pictures back
  };
  // while the user edits, the browser draft is shown; the player resumes with the new layout when idle
  s.changed = () => {
    if (!isImg) { clearTimeout(idleTimer); idleTimer = setTimeout(play, 80); return; }   // modes: backend draft right away
    s.dirty = true; clearTimeout(idleTimer); idleTimer = setTimeout(() => { s.dirty = false; if (frameOwned) frame?.close?.(); frame = null; frameOwned = false; needsDraw = true; play(); }, 350);
  };
  play();
  modeTimer = setInterval(() => {
    if (!document.body.contains(cv)) return clearInterval(modeTimer);
    if (document.hidden) return;
    const el = $(`[data-mini="${s.mode}"]`);   // only the chosen tile follows the live values
    if (el && s.mode !== IMAGE_MODE && s.mode !== 102) swap(el, miniUrl(s.mode));
  }, 3000);
  // the animation tile plays its backend frames at the animation's own delay – only while it is chosen
  (async () => {
    const el = s.mode === 102 ? $('[data-mini="102"]') : null; if (!el) return;
    const info = await get('/api/ui/lcd/modeinfo?mode=102').then((r) => r.data || {}).catch(() => ({}));
    const n = Math.max(1, info.frames || 1); let f = 0;
    while (document.body.contains(el) && n > 1) {
      if (document.hidden) { await whenVisible(); continue; }
      const url = miniUrl(102, f);
      await new Promise((res) => { const im = new Image(); im.onload = im.onerror = () => { el.src = url; res(); }; im.src = url; });
      f = (f + 1) % n;
      await new Promise((res) => setTimeout(res, Math.max(PREVIEW_MIN_MS, info.delays?.[f] || 50)));
    }
  })();
  // the 720 x 720 stage is only painted when something changed: a new picture, the state (zoom, pan, overlays,
  // background, selection, rotation, brightness - a drag changes these too) or the live text of the draft
  let lastSig = '';
  const sig = () => {
    const o = s.overlays[s.ovSel];
    return `${s.mode}|${s.zoom}|${s.ox}|${s.oy}|${s.background}|${s.rotation}|${s.briPct}|${s.dirty ? 1 : 0}|${s.ovSel}|${s.ovEditing ? 1 : 0}|${JSON.stringify(s.overlays)}|${s.dirty ? s.overlays.map(overlayText).join('\n') : s.ovEditing && o ? overlayText(o) : ''}`;
  };
  const loop = () => {
    if (!document.body.contains(cv)) return;
    const sg = sig();
    if (needsDraw || sg !== lastSig) {
      needsDraw = false; lastSig = sg;
      // until the first picture of the new state is there, the last one stays (no empty display)
      if (!frame && !(isImg && img) && lastStage) { g.clearRect(0, 0, STAGE, STAGE); g.drawImage(lastStage, 0, 0); }
      else { try { drawStage(g, s, img, frame, font); } catch (e) { console.warn(e); } lastStage = null; }
    }
    raf = requestAnimationFrame(loop);
  };
  loop();

  // display rotation / brightness apply at once (same calls as the classic UI)
  $('[data-rot]')?.addEventListener('segchange', async (e) => { if (await act(post('/api/lcd/rotation', { deviceId: dev.serial, channelId: ch, rotation: +e.detail }))) { s.rotation = +e.detail; await refreshDevice(dev.serial); } });
  $('[data-bri]')?.addEventListener('segchange', async (e) => { if (await act(post('/api/lcd/brightness', { deviceId: dev.serial, channelId: ch, brightness: +e.detail }))) { s.brightness = +e.detail; s.briPct = pctOf(s.brightness); await refreshDevice(dev.serial); } });
  const setMode = async (m) => {
    if (!await act(post('/api/lcd', { deviceId: dev.serial, channelId: ch, mode: m }))) return false;
    await refreshDevice(dev.serial); rerenderNav(); return true;
  };
  const saveProfile = async () => { if (!prof) return true; const ok = await act(put('/api/lcd/modes', profilePayload(s.mode, s.prof.v))); if (ok) { s.prof = null; play(); } return ok; };
  $('[data-prof-save]')?.addEventListener('click', saveProfile);
  if (prof) bindProfileCard(s);
  $('[data-lcd-apply]')?.addEventListener('click', async () => {
    if (!isImg) { if (await saveProfile() && await setMode(s.mode)) rerender(); return; }
    if (!s.image) return toast(t('lcd.noImage'), 'warn');
    if (!await act(post('/api/ui/lcd/layout', { serial: dev.serial, channelId: ch, layout: layoutOf(s) }), t('lcd.applied'))) return;
    await act(post('/api/lcd/image', { deviceId: dev.serial, channelId: ch, image: s.image }));
    if (devMode !== IMAGE_MODE) await setMode(IMAGE_MODE);
    await refreshDevice(dev.serial); rerender();
  });
  if (!isImg) return;

  // image mode: thumbnails, upload, overlays, pan & zoom
  $$('[data-img]').forEach((b) => b.addEventListener('click', async () => { s.image = b.dataset.img; s.zoom = 1; s.ox = 0; s.oy = 0; rerender(); }));
  // × on a picture: deletes the uploaded file (refused while a device uses it or the Animation mode draws on it)
  $$('[data-img-del]').forEach((b) => b.addEventListener('click', async (e) => {
    e.stopPropagation();
    const name = b.dataset.imgDel;
    if (!confirm(t('lcd.imageDeleteConfirm', { name }))) return;
    let r;
    try { r = await del('/api/ui/lcd/image/delete', { name }); } catch (err) { toast(err.message, 'error'); return; }
    if (r.status !== 1) {
      const why = r.data?.reason;
      toast(why === 'inUse' ? t('lcd.imageInUse', { name, devices: (r.data.devices || []).join(', ') })
        : why === 'animation' ? t('lcd.imageAnimation', { name }) : (r.message || t('common.failed')), 'warn');
      return;
    }
    toast(t('lcd.imageDeleted', { name }));
    for (const k of [...miniCache.keys()]) if (k.includes(`:${name}:`)) miniCache.delete(k);
    if (s.image === name) { s.image = images.find((i) => i.name !== name)?.name || ''; s.zoom = 1; s.ox = 0; s.oy = 0; }
    rerender();
  }));
  $('[data-upload]')?.addEventListener('change', async (e) => {
    const file = e.target.files[0]; if (!file) return;
    if (file.size > 5 * 1024 * 1024) return toast(t('lcd.tooBig'), 'warn');
    const up = await toUploadable(file); if (!up) return toast(t('lcd.badType'), 'warn');
    const fd = new FormData(); fd.append('animationFile', up);
    try {
      const r = await (await fetch('/api/lcd/upload', { method: 'POST', body: fd, credentials: 'same-origin' })).json();
      if (r.status !== 1) return toast(r.message || t('common.failed'), 'warn');
      toast(t('lcd.uploaded'));
      const list = await get('/api/ui/lcd/images').then((x) => x.data || []).catch(() => []);
      const base = up.name.replace(/\.[^.]+$/, '').replace(/[^A-Za-z0-9]/g, '');
      s.image = list.find((i) => i.name === base)?.name || list.at(-1)?.name || s.image; s.zoom = 1; s.ox = 0; s.oy = 0; rerender();
    } catch (err) { toast(err.message, 'error'); }
  });
  bindProfiles(s, images, rerender);
  bindOverlayCard(s);
  bindPanZoom(s, img, font);
  $('[data-bg]')?.addEventListener('input', (e) => { s.background = e.target.value; s.changed(); });
}

/* mode strip groups: image & clock, readings, graphics; unknown future modes join "readings" */
function modeGroups(ids) {
  const g = [[t('lcd.groupImage'), ids.filter((m) => m === IMAGE_MODE)], [t('lcd.groupValues'), ids.filter((m) => m < 100 && m !== IMAGE_MODE && m !== 9)],
    [t('lcd.groupImage'), ids.filter((m) => m === 9)], [t('lcd.groupGraphics'), ids.filter((m) => m >= 100)]];
  return g.filter(([, list]) => list.length);
}

const layoutOf = (s) => ({ image: s.image, zoom: +s.zoom.toFixed(3), offsetX: +s.ox.toFixed(4), offsetY: +s.oy.toFixed(4), background: s.background, overlays: s.overlays });

/* PNG and other browser images are converted to JPEG (the backend accepts gif/jpg/webp/bmp) */
async function toUploadable(file) {
  const ext = (file.name.split('.').pop() || '').toLowerCase();
  const clean = (file.name.replace(/\.[^.]+$/, '').replace(/[^A-Za-z0-9]/g, '') || 'image').slice(0, 40);
  if (['gif', 'jpg', 'jpeg', 'webp', 'bmp'].includes(ext)) return new File([file], `${clean}.${ext}`, { type: file.type });
  if (!file.type.startsWith('image/')) return null;
  const bmp = await createImageBitmap(file).catch(() => null); if (!bmp) return null;
  const c = Object.assign(document.createElement('canvas'), { width: bmp.width, height: bmp.height });
  c.getContext('2d').drawImage(bmp, 0, 0);
  const blob = await new Promise((r) => c.toBlob(r, 'image/jpeg', 0.92));
  return blob ? new File([blob], `${clean}.jpg`, { type: 'image/jpeg' }) : null;
}

function displayRows(s, rot, bri) {
  return `<div class="group-label">${t('lcd.displayGroup')}</div>
    ${rot.length ? `<div class="field-row">${t('lcd.rotation')} ${ui.seg(rot, String(s.rotation), t('lcd.rotation'), 'data-rot')}</div>` : ''}
    ${bri.length ? `<div class="field-row">${t('lcd.brightness')} ${ui.seg(bri, String(s.brightness), t('lcd.brightness'), 'data-bri')}</div>` : ''}`;
}

/* image / GIF profiles: named sets of picture, section, background and overlays, kept in the UI's own store
   (/api/ui/layout key "lcdProfiles", no backend change) and offered on every display */
const LP_KEY = 'lcdProfiles';
const SAVE_ICON = '<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 3.5h11l3.5 3.5v11.5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5.5a2 2 0 0 1 2-2z"/><path d="M7.5 3.5v4.5h8V3.5"/><rect x="7" y="13" width="10" height="7.5" rx="1"/></svg>';
const lpList = () => (Array.isArray(store.layout?.[LP_KEY]) ? store.layout[LP_KEY] : []);
const lpCopy = (s) => JSON.parse(JSON.stringify(layoutOf(s)));
const lpCur = (s) => lpList().find((x) => x.name === s.lprof) || null;
const lpDirty = (s) => { const c = lpCur(s); return !c || JSON.stringify(lpCopy(s)) !== JSON.stringify(c.layout); };
const lpTip = (s) => (lpCur(s) ? (lpDirty(s) ? t('lcd.profileUnsaved') : t('lcd.profileSave')) : t('lcd.profileSaveNew'));
function profileRow(s) {
  const list = lpList(), cur = lpCur(s), label = cur?.name || t('lcd.noProfile');
  return `<div class="lp-row"><span class="lp-lbl">${t('lcd.profile')}</span>
    <div class="pmenu lp-menu"><button type="button" data-lp-menu aria-haspopup="menu" aria-expanded="false" aria-label="${esc(t('lcd.profile'))}: ${esc(label)}"><b>${esc(label)}</b>
      <svg width="9" height="5" viewBox="0 0 9 5" aria-hidden="true"><path d="M.5.5l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.2"/></svg></button>
      <div class="menu" role="menu" hidden>
        <div class="m-label">${t('lcd.profiles')}</div>
        ${list.length ? list.map((x) => `<button type="button" role="menuitem" data-lp-load="${esc(x.name)}" class="${x.name === cur?.name ? 'active' : ''}">${esc(x.name)}</button>`).join('') : `<div class="m-empty">${t('lcd.noProfiles')}</div>`}
        <hr><button type="button" role="menuitem" data-lp-saveas>${t('lcd.saveAs')}</button>
        ${cur ? `<button type="button" role="menuitem" class="danger" data-lp-del>${t('lcd.profileDelete')}</button>` : ''}
      </div></div>
    <button type="button" class="dial-save lp-save ${cur && lpDirty(s) ? 'dirty' : ''}" data-lp-save aria-label="${esc(lpTip(s))}" title="${esc(lpTip(s))}">${SAVE_ICON}</button></div>`;
}
function bindProfiles(s, images, rerender) {
  const btn = $('[data-lp-menu]'); if (!btn) return;
  const menu = btn.nextElementSibling, save = $('[data-lp-save]');
  const outside = (e) => { if (!menu.contains(e.target) && !btn.contains(e.target)) close(); };
  const close = () => { if (menu.hidden) return; menu.hidden = true; btn.setAttribute('aria-expanded', 'false'); document.removeEventListener('pointerdown', outside, true); };
  btn.addEventListener('click', () => {
    if (!menu.hidden) return close();
    menu.hidden = false; btn.setAttribute('aria-expanded', 'true'); document.addEventListener('pointerdown', outside, true);
    (menu.querySelector('button.active') || menu.querySelector('button'))?.focus();
  });
  const esc = (e) => { if (e.key === 'Escape' && !menu.hidden) { close(); btn.focus(); } };
  menu.addEventListener('keydown', esc); btn.addEventListener('keydown', esc);
  const keep = async (list, msg) => { if (!await act(api.setUiLayout(LP_KEY, list), msg)) return false; store.layout[LP_KEY] = list; return true; };
  const saveAs = async () => {
    const name = (prompt(t('lcd.profileName'), s.lprof || '') || '').trim().slice(0, 40); if (!name) return;
    const rest = lpList().filter((x) => x.name !== name);
    if (rest.length !== lpList().length && !confirm(t('lcd.profileReplace', { name }))) return;
    if (await keep([...rest, { name, layout: lpCopy(s) }], t('lcd.profileSaved'))) { s.lprof = name; rerender(); }
  };
  // the floppy keeps the current profile (or asks for a name when none is chosen)
  save.addEventListener('click', async () => {
    const cur = lpCur(s); if (!cur) return saveAs();
    if (await keep(lpList().map((x) => (x.name === cur.name ? { name: x.name, layout: lpCopy(s) } : x)), t('lcd.profileSaved'))) rerender();
  });
  $('[data-lp-saveas]').addEventListener('click', () => { close(); saveAs(); });
  $('[data-lp-del]')?.addEventListener('click', async () => {
    close(); const cur = lpCur(s); if (!cur || !confirm(t('lcd.profileDeleteConfirm', { name: cur.name }))) return;
    if (await keep(lpList().filter((x) => x.name !== cur.name), t('lcd.profileDeleted'))) { s.lprof = null; rerender(); }
  });
  $$('[data-lp-load]').forEach((b) => b.addEventListener('click', () => {
    close(); const L = lpList().find((x) => x.name === b.dataset.lpLoad)?.layout; if (!L) return;
    if (images.some((i) => i.name === L.image)) s.image = L.image; else toast(t('lcd.profileNoImage', { name: L.image || '–' }), 'warn');
    Object.assign(s, { zoom: L.zoom ?? 1, ox: L.offsetX ?? 0, oy: L.offsetY ?? 0, background: L.background || '#000000',
      overlays: (L.overlays || []).map((o) => ({ ...o })), ovSel: 0, ovEditing: false, lprof: b.dataset.lpLoad });
    rerender();
  }));
  // every change of picture, section or overlays updates the floppy (accent + dot while not saved)
  const base = s.changed;
  s.changed = () => { base?.(); save.classList.toggle('dirty', !!lpCur(s) && lpDirty(s)); save.title = lpTip(s); save.setAttribute('aria-label', lpTip(s)); };
}

function imageCard(s, images, rot, bri) {
  return `
    <h3>${tName('lcdm', 'Image / GIF')}</h3>
    ${profileRow(s)}
    <div class="thumbs">
      ${images.map((im) => `<span class="thumb"><button type="button" aria-pressed="${im.name === s.image}" data-img="${esc(im.name)}" title="${esc(im.name)}" style="background-image:url('/api/ui/lcd/image?name=${enc(im.name)}&frame=0')"></button><button type="button" class="thumb-x" data-img-del="${esc(im.name)}" aria-label="${esc(t('lcd.imageDelete'))}: ${esc(im.name)}" title="${esc(t('lcd.imageDelete'))}">×</button></span>`).join('')}
      <label class="add" title="${t('lcd.upload')}" style="cursor:pointer;border-radius:6px;aspect-ratio:1;display:grid;place-items:center">+<input type="file" accept="image/*" data-upload hidden></label>
    </div>
    <p class="small">${t('lcd.uploadHint')}</p>
    <div class="field-row">${t('lcd.background')} ${ui.color(s.background, t('lcd.background'), '', 'data-bg')}</div>
    <div data-ov-card>${overlayCardHtml(s)}</div>
    ${displayRows(s, rot, bri)}
    <div class="actions stack"><button type="button" class="btn primary" data-lcd-apply>${t('lcd.apply')}</button></div>`;
}

/* overlays card ------------------------------------------------------------------ */
const OV_TYPES = () => ({ value: t('lcd.ovValue'), time: t('lcd.ovTime'), date: t('lcd.ovDate'), text: t('lcd.ovText') });
function overlayCardHtml(s) {
  const types = OV_TYPES(), list = s.overlays, sel = list[s.ovSel];
  const name = (o) => (o.type === 'value' ? sensorName(o.sensor) : o.type === 'text' ? `„${o.text || 'Text'}“` : types[o.type]);
  // heading with a "+" menu (value, time, date, text); the overlays as small chips, × removes one,
  // a click on a chip opens its settings below (a second click closes them)
  return `
    <div class="lov-head"><span class="group-label">${t('lcd.overlays')}</span>
      <div class="pmenu lov-menu"><button type="button" class="lov-plus" data-ov-menu aria-haspopup="menu" aria-expanded="false" aria-label="${esc(t('lcd.addOverlay'))}" title="${esc(t('lcd.addOverlay'))}"><svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg></button>
        <div class="menu" role="menu" hidden>${Object.entries(types).map(([k, v]) => `<button type="button" role="menuitem" data-ov-add="${k}">${esc(v)}</button>`).join('')}</div></div></div>
    ${list.length ? `<div class="lov-chips">${list.map((o, i) => `<span class="lov-chip ${i === s.ovSel && s.ovEditing ? 'sel' : ''}"><button type="button" class="lov-main" data-ov="${i}" aria-pressed="${i === s.ovSel && s.ovEditing}" title="${esc(types[o.type])}"><i style="background:${esc(o.color)}"></i>${esc(name(o))}</button><button type="button" class="lov-x" data-ov-x="${i}" aria-label="${esc(t('lcd.remove'))}: ${esc(name(o))}" title="${esc(t('lcd.remove'))}">×</button></span>`).join('')}</div>`
      : `<p class="small">${t('lcd.noOverlays')}</p>`}
    ${sel && s.ovEditing ? `<div class="ov-edit">
      ${sel.type === 'value' ? `<div class="field-row">${t('lcd.ovValue')} ${ui.select(['cpu', 'gpu', 'liquid', 'cpuLoad', 'gpuLoad'].map((k) => [k, sensorName(k)]), sel.sensor, t('lcd.ovValue'), 'data-ov-sensor')}</div>` : ''}
      ${sel.type === 'time' ? `<div class="field-row">${t('lcd.format')} ${ui.seg([['24', '24 h'], ['12', '12 h']], sel.hour12 ? '12' : '24', t('lcd.format'), 'data-ov-h12')}</div>` : ''}
      ${sel.type === 'date' ? `<div class="field-row">${t('lcd.format')} ${ui.select(Object.entries(DATE_FORMATS), sel.dateFormat || 'dd.mm.yyyy', t('lcd.format'), 'data-ov-datefmt')}</div>` : ''}
      ${sel.type === 'text' ? `<div class="field-row">${t('lcd.ovText')} <input class="num" style="width:150px;text-align:left;padding:4px 8px" data-ov-text value="${esc(sel.text || '')}" maxlength="40"></div>` : ''}
      <div class="field-row">${t('fx.color')} ${ui.color(sel.color, t('fx.color'), '', 'data-ov-color')}</div>
      <div class="field-row">${t('lcd.size')} ${ui.slider(8, 200, Math.round(sel.size), t('lcd.size'), '', 1, 'data-ov-size')}</div>
      <div class="actions"><button type="button" class="btn small" data-ov-center>${t('lcd.centerOv')}</button></div>
      <p class="small">${t('lcd.dragHint')}</p>
    </div>` : ''}`;
}
function bindOverlayCard(s) {
  const box = $('[data-ov-card]'); if (!box) return;
  const refresh = () => { box.innerHTML = overlayCardHtml(s); import('../core.js').then(({ wireControls }) => wireControls(box)); bindOverlayCard(s); s.changed?.(); };
  const sel = () => s.overlays[s.ovSel];
  const menuBtn = $('[data-ov-menu]', box), menu = menuBtn?.nextElementSibling;
  const outside = (e) => { if (!menu.contains(e.target) && !menuBtn.contains(e.target)) closeMenu(); };
  const closeMenu = () => { if (!menu || menu.hidden) return; menu.hidden = true; menuBtn.setAttribute('aria-expanded', 'false'); document.removeEventListener('pointerdown', outside, true); };
  menuBtn?.addEventListener('click', () => {
    if (!menu.hidden) return closeMenu();
    menu.hidden = false; menuBtn.setAttribute('aria-expanded', 'true'); menu.querySelector('button')?.focus();
    document.addEventListener('pointerdown', outside, true);
  });
  menu?.addEventListener('keydown', (e) => { if (e.key === 'Escape') { closeMenu(); menuBtn.focus(); } });
  $$('[data-ov-x]', box).forEach((b) => b.addEventListener('click', () => {
    const i = +b.dataset.ovX; s.overlays.splice(i, 1);
    if (s.ovSel === i) s.ovEditing = false; else if (s.ovSel > i) s.ovSel -= 1;
    s.ovSel = Math.max(0, Math.min(s.ovSel, s.overlays.length - 1)); refresh();
  }));
  $$('[data-ov-add]', box).forEach((b) => b.addEventListener('click', () => {
    closeMenu();
    const ty = b.dataset.ovAdd;
    s.overlays.push({ type: ty, sensor: ty === 'value' ? 'cpu' : '', text: ty === 'text' ? 'Text' : '', x: 0.5, y: 0.5, size: ty === 'value' ? 90 : 48, color: '#ffffff', hour12: false, dateFormat: ty === 'date' ? 'dd.mm.yyyy' : '' });
    s.ovSel = s.overlays.length - 1; s.ovEditing = true; refresh();
  }));
  $$('[data-ov]', box).forEach((b) => b.addEventListener('click', () => { const i = +b.dataset.ov; s.ovEditing = !(s.ovEditing && s.ovSel === i); s.ovSel = i; refresh(); }));
  $('[data-ov-sensor]', box)?.addEventListener('change', (e) => { sel().sensor = e.target.value; refresh(); });
  $('[data-ov-h12]', box)?.addEventListener('segchange', (e) => { sel().hour12 = e.detail === '12'; s.changed(); });
  $('[data-ov-datefmt]', box)?.addEventListener('change', (e) => { sel().dateFormat = e.target.value; s.changed(); });
  $('[data-ov-text]', box)?.addEventListener('input', (e) => { sel().text = e.target.value; s.changed(); });
  $('[data-ov-text]', box)?.addEventListener('change', () => refresh());
  $('[data-ov-color]', box)?.addEventListener('input', (e) => { sel().color = e.target.value; e.target.parentElement.style.background = e.target.value; s.changed(); });
  $('[data-ov-size]', box)?.addEventListener('input', (e) => { sel().size = +e.target.value; s.changed(); });
  $('[data-ov-center]', box)?.addEventListener('click', () => { sel().x = 0.5; s.changed(); });
  s.refreshCard = refresh;
}

/* pan & zoom of the image, drag + resize of overlays ----------------------------- */
function bindPanZoom(s, img, font) {
  const frame = $('[data-lcd-frame]'), zoom = $('[data-zoom]'), out = $('[data-zoom-out]');
  if (!frame || !img) return;
  const setZoom = (z, cx = 0, cy = 0) => {
    const nz = Math.max(ZMIN, Math.min(ZMAX, z));
    s.ox = cx - ((cx - s.ox) * nz) / s.zoom; s.oy = cy - ((cy - s.oy) * nz) / s.zoom;
    s.zoom = nz; clamp(); zoom.value = nz; zoom.dispatchEvent(new Event('input')); out.textContent = `${Math.round(nz * 100)} %`; s.changed();
  };
  const clamp = () => {   // keep part of the image on the display, allow free placement when zoomed out
    const sc = baseScale(img, 1) * s.zoom, mx = Math.abs(img.width * sc - 1) / 2 + 0.25, my = Math.abs(img.height * sc - 1) / 2 + 0.25;
    s.ox = Math.max(-mx, Math.min(mx, s.ox)); s.oy = Math.max(-my, Math.min(my, s.oy));
  };
  zoom.addEventListener('input', () => { if (+zoom.value !== s.zoom) { s.zoom = +zoom.value; clamp(); out.textContent = `${Math.round(s.zoom * 100)} %`; s.changed(); } });
  // pointer -> display fraction (0..1), rotation undone
  const toDisp = (e) => {
    const r = frame.querySelector('canvas').getBoundingClientRect(), f = (STAGE / r.width) / DISP;
    let x = (e.clientX - r.left - r.width / 2) * f, y = (e.clientY - r.top - r.height / 2) * f;
    for (let k = 0; k < s.rotation; k++) [x, y] = [y, -x];
    return [x + 0.5, y + 0.5];
  };
  const g = $('[data-lcd]').getContext('2d');
  const boxOf = (o) => { g.font = `${o.size}px ${font}`; const mm = g.measureText(overlayText(o) || ' '); return { w: ((mm.actualBoundingBoxRight - mm.actualBoundingBoxLeft) + 14) / 480, h: ((mm.actualBoundingBoxAscent + mm.actualBoundingBoxDescent) + 12) / 480 }; };
  const hit = ([x, y]) => { for (let i = s.overlays.length - 1; i >= 0; i--) { const o = s.overlays[i], b = boxOf(o); if (Math.abs(x - o.x) <= b.w / 2 && Math.abs(y - o.y) <= b.h / 2) return i; } return -1; };
  const hitHandle = ([x, y]) => { const o = s.overlays[s.ovSel]; if (!o || !s.ovEditing) return false; const b = boxOf(o), tol = 16 / DISP; return Math.abs(x - (o.x + b.w / 2)) <= tol && Math.abs(y - (o.y + b.h / 2)) <= tol; };
  const syncSize = () => { const r = $('[data-ov-size]'); const o = s.overlays[s.ovSel]; if (r && o) { r.value = Math.round(o.size); r.dispatchEvent(new Event('input')); } };
  let drag = null;
  frame.addEventListener('pointerdown', (e) => {
    const pnt = toDisp(e), h = hit(pnt);
    if (hitHandle(pnt)) { const o = s.overlays[s.ovSel]; drag = { resize: o, s0: o.size, d0: Math.max(0.02, Math.hypot(pnt[0] - o.x, pnt[1] - o.y)) }; }
    else if (h >= 0) { const o = s.overlays[h]; drag = { overlay: o, px: pnt[0], py: pnt[1], x0: o.x, y0: o.y }; if (s.ovSel !== h || !s.ovEditing) { s.ovSel = h; s.ovEditing = true; s.refreshCard?.(); } }
    else drag = { x: e.clientX, y: e.clientY, ox: s.ox, oy: s.oy };
    frame.classList.add('dragging'); frame.setPointerCapture(e.pointerId);
  });
  frame.addEventListener('pointermove', (e) => {
    if (!drag) return;
    const [x, y] = toDisp(e);
    if (drag.resize) { const o = drag.resize; o.size = Math.round(Math.max(8, Math.min(200, drag.s0 * (Math.hypot(x - o.x, y - o.y) / drag.d0)))); syncSize(); s.changed(); return; }
    if (drag.overlay) { drag.overlay.x = Math.max(0, Math.min(1, drag.x0 + x - drag.px)); drag.overlay.y = Math.max(0, Math.min(1, drag.y0 + y - drag.py)); s.changed(); return; }
    const r = frame.querySelector('canvas').getBoundingClientRect(), f = (STAGE / r.width) / DISP;
    let dx = (e.clientX - drag.x) * f, dy = (e.clientY - drag.y) * f;
    for (let k = 0; k < s.rotation; k++) [dx, dy] = [dy, -dx];
    s.ox = drag.ox + dx; s.oy = drag.oy + dy; clamp(); s.changed();
  });
  const end = () => { drag = null; frame.classList.remove('dragging'); };
  frame.addEventListener('pointerup', end); frame.addEventListener('pointercancel', end);
  frame.addEventListener('wheel', (e) => {
    e.preventDefault();
    const pnt = toDisp(e), h = hit(pnt);
    if (h >= 0) {   // wheel over an overlay resizes it
      const o = s.overlays[h]; if (s.ovSel !== h || !s.ovEditing) { s.ovSel = h; s.ovEditing = true; s.refreshCard?.(); }
      o.size = Math.round(Math.max(8, Math.min(200, o.size * (e.deltaY < 0 ? 1.06 : 1 / 1.06)))); syncSize(); s.changed(); return;
    }
    setZoom(s.zoom * (e.deltaY < 0 ? 1.08 : 1 / 1.08), pnt[0] - 0.5, pnt[1] - 0.5);
  }, { passive: false });
  $$('[data-fit]').forEach((b) => b.addEventListener('click', () => {
    s.ox = 0; s.oy = 0;
    if (b.dataset.fit === 'center') { s.changed(); return; }
    setZoom(b.dataset.fit === 'contain' ? Math.min(1 / img.width, 1 / img.height) / baseScale(img, 1) : 1);
  }));
}

/* custom mode profiles (arc 100, double arc 101, animation 102, dots 103, fill 104) -------------
   GET /api/ui/lcd/profiles, saved with the existing PUT /api/lcd/modes (same as the classic UI) */
const SENSORS = () => [[0, t('lcdm.cpu-temperature')], [1, t('lcdm.gpu-temperature')], [2, t('lcdm.liquid-temperature')], [3, t('lcd.cpuLoad')], [4, t('lcd.gpuLoad')], [5, t('lcdm.pump-speed')], [6, t('adv.probe')]];
const hex = (c) => rgbToHex(c || {});
const colRow = (pairs) => `<div class="swatches" style="justify-content:space-between">${pairs.map(([path, label, c]) => `<span class="sw-col">${ui.color(hex(c), label, '', `data-pc="${path}"`)}<span>${esc(label)}</span></span>`).join('')}</div>`;
const sensorSel = (path, val, max = 6) => `<div class="field-row">${t('lcd.sensor')} ${ui.select(SENSORS().filter(([k]) => k <= max), val, t('lcd.sensor'), `data-ps="${path}"`)}</div>`;
const slider = (path, label, min, max, val, step = 1) => `<div class="field-row">${label} ${ui.slider(min, max, val, label, '', step, `data-pn="${path}"`)}</div>`;
function profileCard(mode, v, images) {
  if (mode === 100) return `${sensorSel('sensor', v.sensor)}
    <div class="group-label">${t('fx.colors')}</div>${colRow([['background', t('lcd.background'), v.background], ['borderColor', t('lcd.border'), v.borderColor], ['startColor', t('lcd.start'), v.startColor], ['endColor', t('lcd.end'), v.endColor], ['textColor', t('lcd.ovText'), v.textColor]])}
    <div class="group-label">${t('lcd.shape')}</div>${slider('margin', t('lcd.margin'), 10, 50, v.margin)}${slider('thickness', t('lcd.thickness'), 10, 50, v.thickness)}${slider('gapRadians', t('lcd.gap'), 0, 1.5, v.gapRadians, 0.05)}`;
  if (mode === 101) { const a = v.arcs || {}; return `
    <div class="tabs" role="tablist"><button type="button" role="tab" data-tab="l" aria-selected="true">${t('lcd.left')}</button><button type="button" role="tab" data-tab="r" aria-selected="false">${t('lcd.right')}</button><button type="button" role="tab" data-tab="f" aria-selected="false">${t('lcd.shape')}</button></div>
    ${['0', '1'].map((k, i) => `<div data-panel="${i ? 'r' : 'l'}" ${i ? 'hidden' : ''}><div style="display:grid;gap:10px">${sensorSel(`arcs.${k}.sensor`, a[k]?.sensor ?? i)}${colRow([[`arcs.${k}.startColor`, t('lcd.start'), a[k]?.startColor], [`arcs.${k}.endColor`, t('lcd.end'), a[k]?.endColor], [`arcs.${k}.textColor`, t('lcd.ovText'), a[k]?.textColor]])}</div></div>`).join('')}
    <div data-panel="f" hidden><div style="display:grid;gap:10px">${slider('margin', t('lcd.margin'), 10, 50, v.margin)}${slider('thickness', t('lcd.thickness'), 10, 50, v.thickness)}${slider('gapRadians', t('lcd.gap'), 0, 1.5, v.gapRadians, 0.05)}
      ${colRow([['background', t('lcd.background'), v.background], ['borderColor', t('lcd.border'), v.borderColor], ['separatorColor', t('lcd.separator'), v.separatorColor]])}</div></div>`; }
  if (mode === 103 || mode === 104) return `${sensorSel('sensor', v.sensor)}
    <div class="group-label">${t('fx.colors')}</div>${colRow([['background', t('lcd.background'), v.background], ['startColor', t('lcd.start'), v.startColor], ['endColor', t('lcd.end'), v.endColor], ['textColor', t('lcd.ovText'), v.textColor]])}
    ${slider('margin', t('lcd.margin'), 10, 50, v.margin)}`;
  if (mode === 102) { const sn = v.sensors || {}; return `
    <div class="group-label">${t('lcd.animBg')}</div>
    <div class="thumbs">${images.map((im) => `<button type="button" aria-pressed="${im.name === v.background}" data-anim-bg="${esc(im.name)}" title="${esc(im.name)}" style="background-image:url('/api/ui/lcd/image?name=${encodeURIComponent(im.name)}&frame=0')"></button>`).join('')}</div>
    ${['0', '1', '2'].map((k, i) => `<details ${i === 0 ? 'open' : ''}><summary>${t('lcd.valueN', { n: i + 1 })}</summary><div>
      <div class="field-row">${t('lcd.show')} ${ui.toggle(!!sn[k]?.enabled, t('lcd.show'), `data-pt="sensors.${k}.enabled"`)}</div>
      ${sensorSel(`sensors.${k}.sensor`, sn[k]?.sensor ?? i)}
      <div class="field-row">${t('lcd.ovText')} ${ui.color(hex(sn[k]?.textColor), t('lcd.ovText'), '', `data-pc="sensors.${k}.textColor"`)}</div></div></details>`).join('')}
    <div class="field-row">${t('lcd.separator')} ${ui.color(hex(v.separatorColor), t('lcd.separator'), '', 'data-pc="separatorColor"')}</div>
    <details><summary>${t('lcd.performance')}</summary><div>${slider('workers', t('lcd.workers'), 1, 16, v.workers)}${slider('frameDelay', t('lcd.frameDelay'), 0, 100, v.frameDelay)}${slider('margin', t('lcd.margin'), 10, 100, v.margin)}</div></details>`; }
  return '';
}
const setPath = (o, path, val) => { const ks = path.split('.'); let x = o; ks.slice(0, -1).forEach((k) => { x[k] ||= {}; x = x[k]; }); x[ks.at(-1)] = val; };
function bindProfileCard(s) {
  const side = $('#main .side'), v = s.prof.v;
  const live = () => { s.prof.touched = true; s.changed?.(); };   // every change renders the draft in the live preview
  $$('[data-pc]', side).forEach((i) => i.addEventListener('input', () => { i.parentElement.style.background = i.value; setPath(v, i.dataset.pc, { ...hexToRgb(i.value), brightness: 1 }); live(); }));
  $$('[data-ps]', side).forEach((i) => i.addEventListener('change', () => { setPath(v, i.dataset.ps, +i.value); live(); }));
  $$('[data-pn]', side).forEach((i) => i.addEventListener('input', () => { setPath(v, i.dataset.pn, +i.value); live(); }));
  $$('[data-pt]', side).forEach((i) => i.addEventListener('change', () => { setPath(v, i.dataset.pt, i.checked); live(); }));
  $$('[data-anim-bg]', side).forEach((b) => b.addEventListener('click', () => { v.background = b.dataset.animBg; $$('[data-anim-bg]', side).forEach((x) => x.setAttribute('aria-pressed', x === b)); live(); }));
}
// GET profile keys -> PUT /api/lcd/modes payload (see ProcessLcdProfileUpdate)
function profilePayload(mode, v) {
  const c = (x) => ({ red: x?.red | 0, green: x?.green | 0, blue: x?.blue | 0, brightness: 1 });
  const base = { profileId: mode };
  if (mode === 100) return { ...base, sensor: v.sensor, thickness: v.thickness, margin: v.margin, gapRadians: v.gapRadians, backgroundColor: c(v.background), borderColor: c(v.borderColor), startColor: c(v.startColor), endColor: c(v.endColor), textColor: c(v.textColor), deviceId: v.deviceId || '', channelId: v.channelId || 0 };
  if (mode === 103 || mode === 104) return { ...base, sensor: v.sensor, margin: v.margin, backgroundColor: c(v.background), startColor: c(v.startColor), endColor: c(v.endColor), textColor: c(v.textColor), deviceId: v.deviceId || '', channelId: v.channelId || 0 };
  if (mode === 101) return { ...base, thickness: v.thickness, margin: v.margin, gapRadians: v.gapRadians, backgroundColor: c(v.background), borderColor: c(v.borderColor), separatorColor: c(v.separatorColor),
    arcs: Object.fromEntries(Object.entries(v.arcs || {}).map(([k, a]) => [k, { sensor: a.sensor, startColor: c(a.startColor), endColor: c(a.endColor), textColor: c(a.textColor), channelId: a.channelId || 0, deviceId: a.deviceId || '' }])) };
  if (mode === 102) return { ...base, backgroundImage: v.background, separatorColor: c(v.separatorColor), margin: v.margin, workers: v.workers, frameDelay: v.frameDelay,
    sensors: Object.fromEntries(Object.entries(v.sensors || {}).map(([k, x]) => [k, { sensor: x.sensor, textColor: c(x.textColor), enabled: !!x.enabled, deviceId: x.deviceId || '', channelId: x.channelId || 0 }])) };
  return base;
}
