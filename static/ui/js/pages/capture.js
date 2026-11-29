// AVerMedia Live Gamer Ultra 2.1 (GC553G2) capture card: the four sections "Bild", "Audio", "RGB" and "Info" (see sectionsOf in app.js).
// All show the user's drawing of the card (vent side left, ports right) with the light zone (lamellas) in the current colour and
// callouts for the two HDMI ports. Requests: POST /api/ui/capture/{read,setting,mode,rgb,control}, GET /api/ui/capture/video
// (src/server/modernui_capture.go).
//
// Everything that talks to the capture function of the card cuts the video capture (OBS) for a moment: the page never reads
// on its own, every action asks once ("Dabei wird das Bild in OBS kurz unterbrochen.") and sends interruptOk (and restartOk
// for the two actions that restart the card) only after OK. The lighting does not interrupt the video and asks nothing. The
// same goes for the two blocks that come from the video device itself (capture formats, image controls): they are loaded at
// once when "Bild" opens and applied when a slider is released, without a read and without a dialog.
import { $, $$, esc, ui, mount, act, toast, wireControls } from '../core.js';
import { t, locale } from '../i18n.js';
import { get, post } from '../api.js';
import { store, refreshDevice } from '../app.js';
import { head } from './device.js';
import { fxIcon } from '../fxicons.js';

// The two HDMI ports of the drawing (ids in static/ui/img/gc553g2.svg). Rear panel from left to right: USB-C, HDMI OUT,
// HDMI IN, headset jack, gamepad jack – so the port next to USB-C is the output.
const HDMI_PORTS = { in: 'videoanschluss-2', out: 'videoanschluss-1' };

// the drawing: visible part of the viewBox, how far the callout lines rise above the ports and how far they run sideways
const DRAWING = { src: '/static/ui/img/gc553g2.svg', vb: { x: 30, y: 420, w: 1990, h: 320 }, rise: 462, run: 112 };

const GAIN_ORDER = ['hdmi', 'headphones', 'microphone', 'controller'];
const DEFAULT_COLOR = '#4f66e8';
// symbols of the card's own presets (own line symbols of the effects, fxicons.js)
const EFFECT_ICON = {
  static: 'static', breathing: 'colorpulse', blinking: 'circle', cycle: 'colorshift', rainbow: 'rainbow', 'rainbow-breath': 'pastelrainbow',
  comet: 'sequential', 'rainbow-comet': 'spiralrainbow', 'dancing-flash': 'storm', 'rainbow-flash': 'colorwarp', wave: 'wave',
  'glowing-yoyo': 'circleshift', 'starry-night': 'nebula', flashing: 'flickering', 'rainbow-wave': 'rainbowwave'
};

// the four sections (ids in the rail, sectionsOf in app.js); the two of the first version of the page still lead somewhere
const SECS = ['video', 'audio', 'rgb', 'info'];
const LEGACY = { light: 'rgb', settings: 'video' };
const secOf = (sec) => (SECS.includes(sec) ? sec : LEGACY[sec] || 'video');
// what a read of the card can fail on, per section (Capture.Errors keys): a section only reports what it shows
const SEC_ERRORS = { video: ['hdmi', 'edidMode', 'hdmiPreset', 'hdrToSdr', 'hdcpDetection', 'usbMode', 'hdrMetadata'], audio: ['audio'], info: ['firmware'] };

let working = null;          // { restart } while a request to the card runs: every control that talks to the card is locked
let edidTab = 'table';       // which EDID read is shown
let renderSeq = 0;           // a page that was waiting for the video device is not drawn over a newer one
const drafts = new Map();    // serial -> { color, brightness } of the lighting, not sent yet
const vcache = new Map();    // serial -> { ok, data | message }: the last answer of GET /api/ui/capture/video
const vflight = new Map();   // serial -> the request that is running

const svgCache = new Map();
async function drawing(src) {
  if (!svgCache.has(src)) svgCache.set(src, fetch(src).then((r) => (r.ok ? r.text() : '')).catch(() => ''));
  return svgCache.get(src);
}

const isHex = (c) => /^#[0-9a-f]{6}$/i.test(c || '');
const clamp = (v, lo, hi) => Math.max(lo, Math.min(hi, v));
const known = (v) => v !== null && v !== undefined;
const yesNo = (v) => (known(v) ? t(v ? 'cap.yes' : 'cap.no') : '–');
const ro = (v) => `<span class="ro">${esc(v)}</span>`;

function when(iso) {
  const dt = new Date(iso);
  if (!iso || isNaN(dt)) return '–';
  return new Date().toDateString() === dt.toDateString() ? dt.toLocaleTimeString(locale) : dt.toLocaleString(locale, { dateStyle: 'short', timeStyle: 'medium' });
}
const speed = (mbps) => (mbps >= 1000 ? `${+(mbps / 1000).toFixed(1)} Gbit/s` : `${mbps} Mbit/s`);
const hz = (v) => (+v).toLocaleString(locale, { maximumFractionDigits: 2 });
const timing = (x) => `${x.Width} × ${x.Height}${x.Interlaced ? 'i' : ''} @ ${hz(x.RefreshHz)} Hz`;
// what a read of the card can fail on (Capture.Errors keys), in words; unknown ones are shown as they are
const READ_NAME = { firmware: 'dev.firmware', hdmi: 'cap.input', edidMode: 'cap.edidMode', hdmiPreset: 'cap.hdmiPreset', hdrToSdr: 'cap.hdrToSdr', hdcpDetection: 'cap.hdcp', usbMode: 'cap.usbMode', hdrMetadata: 'cap.hdr', audio: 'cap.audio' };
const readName = (k) => (READ_NAME[k] ? t(READ_NAME[k]) : k);
const effectName = (id) => { const k = `cap.fx.${id}`; const s = t(k); return s === k ? id : s; };

/* ------------------------------------------------------------ the drawing ------------------------------------------------------------ */
// colour of the lamellas: the static colour times the brightness; a calm neutral glow while the card runs its own effect
function lightVars(color, brightness) {
  if (!isHex(color)) return { lc: 'rgba(214,220,232,.2)', glow: 'rgba(214,220,232,.22)' };
  const k = clamp(+brightness, 0, 100) / 100, c = [1, 3, 5].map((i) => Math.round(parseInt(color.slice(i, i + 2), 16) * k));
  return { lc: `rgb(${c.join(',')})`, glow: k > 0.08 ? `rgba(${c.join(',')},.55)` : 'transparent' };
}
const varsCss = (v) => `--cap-lc: ${v.lc}; --cap-glow: ${v.glow};`;
const stageVars = (d) => { const r = d.Rgb || {}; return varsCss(r.Mode === 'static' ? lightVars(r.Color, r.Brightness) : lightVars('')); };

function hero(svgText, d) {
  const vb = DRAWING.vb;
  return `<div class="hero cap-hero"><div class="cap-stage" data-stage style="aspect-ratio:${vb.w} / ${vb.h}; ${stageVars(d)}">${svgText}</div></div>`;
}

// crop the drawing and draw the callouts of the two HDMI ports: the line rises from the top of the port and runs outwards,
// the label (only the name of the port) sits at its end
function bindHero() {
  const stage = $('[data-stage]'), svg = stage?.querySelector('svg');
  if (!svg) return;
  const vb = DRAWING.vb;
  svg.setAttribute('viewBox', `${vb.x} ${vb.y} ${vb.w} ${vb.h}`);
  svg.removeAttribute('width'); svg.removeAttribute('height');
  const ports = Object.entries(HDMI_PORTS).map(([kind, id]) => {
    const el = svg.getElementById(id); if (!el) return null;
    const b = el.getBBox();
    return { kind, x: b.x + b.width / 2, y: b.y };
  }).filter(Boolean);
  const leftmost = ports.length ? Math.min(...ports.map((p) => p.x)) : 0;
  const pos = (x, y) => `left:${((x - vb.x) / vb.w) * 100}%;top:${((y - vb.y) / vb.h) * 100}%`;
  const lines = [], labels = [];
  ports.forEach((p) => {
    const left = ports.length > 1 && p.x === leftmost, ex = p.x + (left ? -DRAWING.run : DRAWING.run);
    lines.push(`<polyline class="cap-line" points="${p.x},${p.y} ${p.x},${DRAWING.rise} ${ex},${DRAWING.rise}"/><circle class="cap-dot" cx="${p.x}" cy="${p.y}" r="5"/>`);
    labels.push(`<span class="cap-lab ${left ? 's-l' : 's-r'}" style="${pos(ex, DRAWING.rise)}">${esc(t(p.kind === 'in' ? 'cap.hdmiIn' : 'cap.hdmiOut'))}</span>`);
  });
  svg.insertAdjacentHTML('beforeend', `<g class="cap-lines">${lines.join('')}</g>`);
  stage.insertAdjacentHTML('beforeend', labels.join(''));
}

// while a colour or the brightness is being dragged: the lamellas follow at once, the request is sent on release
function setPreview(color, brightness) {
  const stage = $('[data-stage]'), v = lightVars(color, brightness);
  stage?.style.setProperty('--cap-lc', v.lc); stage?.style.setProperty('--cap-glow', v.glow);
}

/* ------------------------------------------------------------ requests ------------------------------------------------------------ */
const here = (dev) => store.view?.name === 'device' && store.view.serial === dev.serial;

// one action on the capture function: one confirm dialog (and nothing sent when it is dismissed), then the request with
// the flags, the lock on the page while it runs, and the device read again afterwards
async function cardCall(dev, again, url, body, { restart = false } = {}) {
  if (working) return false;
  if (!confirm(restart ? `${t('cap.confirmInterrupt')}\n\n${t('cap.confirmRestart')}` : t('cap.confirmInterrupt'))) { await again(); return false; }
  working = { restart };
  await again();
  const ok = await act(post(url, { deviceId: dev.serial, interruptOk: true, ...(restart ? { restartOk: true } : {}), ...body }));
  working = null;
  await refreshDevice(dev.serial);
  if (here(dev)) await again();
  return ok;
}
const setting = (dev, again, key, value) => cardCall(dev, again, '/api/ui/capture/setting', { key, value });
const mode = (dev, again, key, value) => cardCall(dev, again, '/api/ui/capture/mode', { key, value }, { restart: true });
const readCard = (dev, again, what) => cardCall(dev, again, '/api/ui/capture/read', { what });

// lighting: no dialog, the video is not touched
async function light(dev, again, body) {
  const ok = await act(post('/api/ui/capture/rgb', { deviceId: dev.serial, ...body }));
  drafts.delete(dev.serial);
  await refreshDevice(dev.serial);
  if (here(dev)) await again();
  return ok;
}

/* ------------------------------------------------------------ video device (V4L2) ------------------------------------------------------------ */
// GET /api/ui/capture/video: capture formats and image controls of the card's video device. Nothing is sent to the card itself,
// the video keeps running: no read, no dialog. Every answer is kept, so a redraw (and a page that is slow to answer) can use it.
function loadVideo(serial) {
  if (!vflight.has(serial)) {
    vflight.set(serial, get(`/api/ui/capture/video?deviceId=${encodeURIComponent(serial)}`)
      .then((r) => (r && r.status === 1 && r.data ? { ok: true, data: r.data } : { ok: false, message: r?.message || '', reason: r?.data?.reason, node: r?.data?.node }))
      .catch((e) => ({ ok: false, message: e.message || '' }))
      .then((v) => { vcache.set(serial, v); vflight.delete(serial); return v; }));
  }
  return vflight.get(serial);
}

const VIDEO_WAIT = 1200;   // ms the page waits for the video device before it is drawn with a placeholder
async function videoNow(serial) {
  if (working) return vcache.get(serial) || null;   // the card restarts: its video device is not asked
  return Promise.race([loadVideo(serial), new Promise((r) => setTimeout(() => r(null), VIDEO_WAIT))]);
}

// what a failed request to the video device says, in words: by data.reason (the driver's message is English); an unknown reason shows the message
const REASONS = ['permission', 'noCard', 'noNode', 'gone', 'busy', 'invalid', 'unsupported', 'readOnly', 'stopped', 'unavailable', 'failed'];
function reasonText(r) {
  const reason = r?.reason ?? r?.data?.reason, node = r?.node ?? r?.data?.node;
  return REASONS.includes(reason) ? t(`cap.video.reason.${reason}`, { node: node || '/dev/video*' }) : r?.message || '';
}

const num = (v) => (v === null || v === undefined || v === '' || !isFinite(+v) ? null : +v);
const ctlKey = (c) => String(c.key ?? c.name ?? c.id ?? '');
const ctlUnit = { white_balance_temperature: ' K' };
// names of the usual controls are translated (cap.ctl.<key>); the others are shown as the driver names them
function ctlName(c) {
  const norm = ctlKey(c).toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '');
  const k = `cap.ctl.${norm}`, s = t(k);
  if (s !== k) return s;
  const raw = String(c.name || ctlKey(c)).replace(/[_-]+/g, ' ').trim();
  return raw ? raw[0].toUpperCase() + raw.slice(1) : '?';
}

// one row of "Bildregler": slider, switch or menu, and "Standard" (disabled while the value is the default)
function ctlRow(c, locked) {
  // a control that does not apply right now (the white balance temperature while the white balance is automatic) is shown disabled,
  // a read-only one as a plain value
  const lock = locked || c.inactive ? 'disabled' : '';
  const key = ctlKey(c), name = ctlName(c), type = String(c.type || '').toLowerCase();
  const min = num(c.min), max = num(c.max), step = num(c.step) > 0 ? num(c.step) : 1, def = num(c.default), val = num(c.value);
  const menu = (Array.isArray(c.menu) ? c.menu : []).filter((m) => m && num(m.value) !== null);
  const attrs = `data-cap-ctl="${esc(key)}" ${lock}`;
  let ctl, defName = def === null ? '' : String(def);
  if (c.readOnly) {
    const shown = menu.length ? menu.find((m) => +m.value === val)?.name ?? val : /bool|switch/.test(type) ? t(val ? 'cap.on' : 'cap.off') : `${val ?? '–'}${val === null ? '' : ctlUnit[key] || ''}`;
    return ui.set(esc(name), ro(shown));
  }
  if (menu.length) {
    const opts = menu.map((m) => [m.value, m.name ?? m.value]);
    if (val !== null && !menu.some((m) => +m.value === val)) opts.push([val, String(val)]);
    ctl = ui.select(opts, val, name, attrs);
    defName = String(opts.find((o) => +o[0] === def)?.[1] ?? defName);
  } else if (/bool|switch/.test(type) || (!type && min === 0 && max === 1)) {
    ctl = ui.toggle(!!val, name, attrs);
    defName = t(def ? 'cap.on' : 'cap.off');
  } else if (min !== null && max !== null && max > min && !/button|string|bitmask|class/.test(type)) {
    ctl = ui.slider(min, max, clamp(val ?? min, min, max), name, ctlUnit[key] || '', step, attrs);
    defName += ctlUnit[key] || '';
  } else return '';
  const reset = def === null ? '' : `<button type="button" class="btn small" data-cap-ctl-reset="${esc(key)}" title="${esc(t('cap.ctl.resetTo', { value: defName }))}" aria-label="${esc(`${name}: ${t('cap.ctl.resetTo', { value: defName })}`)}" ${lock} ${val === def ? 'disabled' : ''}>${esc(t('cap.ctl.reset'))}</button>`;
  return ui.set(esc(name), ctl + reset);
}

const sizeArea = (s) => num(s.width) * num(s.height);
function formatBox(f) {
  const sizes = (Array.isArray(f.sizes) ? f.sizes : []).filter((s) => s && num(s.width) && num(s.height)).sort((a, b) => sizeArea(b) - sizeArea(a));
  const rows = sizes.map((s) => {
    const fps = (Array.isArray(s.fps) ? s.fps : []).map(num).filter((v) => v !== null).sort((a, b) => b - a);
    // a range of sizes or frame rates (not what uvcvideo reports, other drivers do) is shown by its two ends
    const sr = s.sizeRange, fr = s.fpsRange;
    const size = sr && num(sr.minWidth) && num(sr.minHeight) ? `${sr.minWidth} × ${sr.minHeight} – ${s.width} × ${s.height}` : `${s.width} × ${s.height}`;
    const rate = fr && num(fr.min) !== null && num(fr.max) !== null ? `${hz(fr.min)} – ${hz(fr.max)}` : fps.map((v) => hz(v)).join(' · ');
    return `<div class="cap-ek">${esc(size)}</div><div class="cap-ev">${rate ? `${esc(rate)} fps` : '–'}</div>`;
  });
  const code = f.fourcc || f.name || f.description || '?';
  return `<div class="cap-edidbox cap-fmt"><div class="cap-edidhead"><span><b>${esc(code)}</b>${f.description && f.description !== code ? `<span class="cap-fd">${esc(f.description)}</span>` : ''}${f.compressed ? `<span class="cap-fd">${esc(t('cap.fmt.compressed'))}</span>` : ''}</span></div>
    ${rows.length ? `<div class="cap-edid">${rows.join('')}</div>` : ''}</div>`;
}

// the two blocks of "Bild" that do not need a read of the card: image controls and capture formats
function videoBlocks(v, locked) {
  if (!v) return `<p class="cap-working" role="status"><i></i>${esc(t('cap.video.loading'))}</p>`;
  if (!v.ok) return `<p class="set-note warn">${esc(t('cap.video.unavailable'))}${reasonText(v) ? `<br>${esc(reasonText(v))}` : ''}</p>`;
  const data = v.data || {};
  const rows = (Array.isArray(data.controls) ? data.controls : []).filter((c) => c && ctlKey(c)).map((c) => ctlRow(c, locked)).filter(Boolean);
  const formats = (Array.isArray(data.formats) ? data.formats : []).filter(Boolean);
  const out = [];
  if (rows.length) out.push(`<h2 class="section-title cap-h">${esc(t('cap.controls'))}</h2><div class="set-list">${rows.join('')}</div><p class="set-note">${esc(t('cap.controlsHint'))}</p>`);
  if (formats.length) out.push(`<h2 class="section-title cap-h">${esc(t('cap.formats'))}</h2><div class="cap-fmts">${formats.map(formatBox).join('')}</div>
    <p class="set-note">${esc(t('cap.formatsHint'))}${data.node ? ` (${esc([data.card, data.node].filter(Boolean).join(' · '))})` : ''}</p>`);
  return out.join('') || `<p class="set-note">${esc(t('cap.video.empty'))}</p>`;
}

// a control is sent when it is released (slider) or changed (switch, menu), "Standard" sends the default; what the driver answers
// (it may round to a step) is shown, and a refusal puts the control back
function bindVideo(dev, root, v) {
  if (!v || !v.ok) return;
  const byKey = new Map((Array.isArray(v.data?.controls) ? v.data.controls : []).filter((c) => c && ctlKey(c)).map((c) => [ctlKey(c), c]));
  $$('[data-cap-ctl]', root).forEach((el) => {
    const key = el.dataset.capCtl, c = byKey.get(key);
    if (!c) return;
    const reset = $$('[data-cap-ctl-reset]', el.closest('.set')).find((b) => b.dataset.capCtlReset === key);
    const read = () => (el.type === 'checkbox' ? (el.checked ? 1 : 0) : +el.value);
    const show = (value) => {
      if (el.type === 'checkbox') el.checked = !!value; else el.value = value;
      el.dispatchEvent(new Event('input', { bubbles: true }));   // the value next to the slider and its fill follow
    };
    const sync = () => { if (reset) reset.disabled = el.disabled || read() === num(c.default); };
    const send = async (value) => {
      let res = null;
      try { res = await post('/api/ui/capture/control', { deviceId: dev.serial, control: key, value }); } catch (e) { toast(e.message, 'error'); }
      const ok = res?.status === 1;
      if (res) toast(ok ? res.message || t('common.saved') : reasonText(res) || t('common.failed'), ok ? 'ok' : 'warn');
      const back = ok ? num(res.data?.value) ?? value : num(c.value);   // what the driver read back (it clamps to its range and step)
      c.value = back;
      show(back);
      sync();
      // a switch or a menu can make another control (in)active: the driver is asked again
      if (ok && el.type !== 'range') refreshStates(dev, root);
    };
    el.addEventListener('input', sync);
    el.addEventListener('change', () => send(read()));
    reset?.addEventListener('click', () => { show(num(c.default)); send(num(c.default)); });
  });
}

// one control can make another one (in)active (the automatic white balance and its temperature): after a change the driver is asked
// again and only the state of the controls is put right – the controls themselves stay, so nothing jumps under a slider in use
async function refreshStates(dev, root) {
  const v = await loadVideo(dev.serial);
  if (!v.ok || !root.isConnected || !Array.isArray(v.data?.controls)) return;
  const locked = !!(working || store.data[dev.serial]?.Busy);
  v.data.controls.forEach((c) => {
    if (!c || !ctlKey(c)) return;
    const el = $$('[data-cap-ctl]', root).find((e) => e.dataset.capCtl === ctlKey(c));
    if (!el) return;
    el.disabled = locked || !!c.readOnly || !!c.inactive;
    const reset = $$('[data-cap-ctl-reset]', el.closest('.set')).find((b) => b.dataset.capCtlReset === ctlKey(c));
    if (reset) reset.disabled = el.disabled || num(c.value) === num(c.default);
  });
}

// the answer came after the page was drawn: only the two blocks are exchanged
function paintVideo(dev, v, my) {
  const box = $('[data-cap-v4l]');
  if (!box || my !== renderSeq) return;
  box.innerHTML = videoBlocks(v, !!(working || store.data[dev.serial]?.Busy));
  wireControls(box);
  bindVideo(dev, box, v);
}

/* ------------------------------------------------------------ RGB ------------------------------------------------------------ */
function lightNow(r) {
  if (r.Mode === 'static') return `${t('cap.light.static')} · ${r.Color} · ${r.Brightness} %`;
  if (r.Mode === 'autonomous') return t('cap.light.autonomous');
  if (r.Mode?.startsWith('native:')) return `${t('cap.light.preset')} · ${effectName(r.Mode.slice(7))}`;
  return t('cap.light.untouched');
}

// what the driver says about a part of the lighting it cannot use (its own words, English)
const lightHint = (key, err) => `<p class="set-note warn">${esc(t(key))}${err ? `<br>${esc(err)}` : ''}</p>`;

function lightBody(dev, d) {
  const r = d.Rgb || {}, dr = drafts.get(dev.serial);
  const cur = r.Mode === 'static' && isHex(r.Color) ? { color: r.Color, brightness: r.Brightness } : { color: DEFAULT_COLOR, brightness: 100 };
  const v = dr || cur, effects = r.NativeAvailable ? r.NativeEffects || [] : [];
  const rows = [];
  if (r.Available || r.NativeAvailable) rows.push(ui.set(esc(t('cap.light.now')), ro(lightNow(r))));
  if (r.Available) {
    rows.push(
      ui.set(esc(t('cap.light.static')), `<span class="ro" data-cap-hex>${esc(v.color)}</span>${ui.color(v.color, t('fx.color'), '', 'data-cap-color')}`, esc(t('cap.light.staticHint'))),
      ui.set(esc(t('light.brightness')), ui.slider(0, 100, v.brightness, t('light.brightness'), ' %', 1, 'data-cap-bright')),
      ui.set(esc(t('cap.light.autonomous')), `<button type="button" class="btn" data-cap-auto aria-pressed="${r.Mode === 'autonomous'}">${esc(t('cap.light.cardEffect'))}</button>`, esc(t('cap.light.autonomousHint')))
    );
  }
  const presets = effects.length ? `
    <h2 class="section-title cap-h">${esc(t('cap.light.presets'))}</h2>
    <div class="cap-tiles" role="radiogroup" aria-label="${esc(t('cap.light.presets'))}">${effects.map((e) => `<button type="button" class="cap-tile" role="radio" aria-checked="${r.Mode === `native:${e}`}" data-cap-fx="${esc(e)}" title="${esc(effectName(e))}">
      <span class="cap-ic">${fxIcon(EFFECT_ICON[e] || e)}</span><span class="cap-tl">${esc(effectName(e))}</span></button>`).join('')}</div>
    <p class="set-note">${esc(t('cap.light.presetsHint'))}</p>` : '';
  const hints = (r.Available ? '' : lightHint('cap.rgb.noStatic', r.Error)) + (r.NativeAvailable ? '' : lightHint('cap.rgb.noPresets', r.NativeError));
  return `<div class="cap-body">${rows.length ? `<div class="set-list">${rows.join('')}</div>` : ''}${presets}${hints ? `<div class="cap-hints">${hints}</div>` : ''}</div>`;
}

function bindLight(dev, again) {
  const color = $('[data-cap-color]'), bright = $('[data-cap-bright]');
  if (color && bright) {
    const preview = () => { $('[data-cap-hex]').textContent = color.value; color.parentElement.style.background = color.value; setPreview(color.value, +bright.value); };
    const send = () => { drafts.set(dev.serial, { color: color.value, brightness: +bright.value }); return light(dev, again, { mode: 'static', color: color.value, brightness: +bright.value }); };
    color.addEventListener('input', preview); bright.addEventListener('input', preview);
    color.addEventListener('change', send); bright.addEventListener('change', send);
  }
  $('[data-cap-auto]')?.addEventListener('click', () => light(dev, again, { mode: 'autonomous' }));
  $$('[data-cap-fx]').forEach((b) => b.addEventListener('click', () => light(dev, again, { mode: 'effect', effect: b.dataset.capFx })));
}

/* ------------------------------------------------------------ Bild, Audio, Info (everything that needs a read of the card) ------------------------------------------------------------ */
function edidInfo(info) {
  if (!info) return '';
  const times = [...(info.BaseDetailedTimings || []), ...(info.CtaDetailedTimings || [])].map(timing);
  const audio = (info.AudioFormats || []).map((a) => [
    a.Format || `#${a.FormatCode}`, a.MaxChannels ? t('cap.edid.channels', { n: a.MaxChannels }) : '',
    (a.SampleRatesHz || []).length ? `${a.SampleRatesHz.map((r) => +(r / 1000).toFixed(1)).join(' / ')} kHz` : '',
    (a.SampleSizes || []).length ? `${a.SampleSizes.join(' / ')} Bit` : '', a.MaxBitrateKbps ? `≤ ${a.MaxBitrateKbps} kbit/s` : ''
  ].filter(Boolean).join(' · '));
  const row = (k, v) => `<div class="cap-ek">${esc(k)}</div><div class="cap-ev">${v}</div>`;
  return `<div class="cap-edid">
    ${row(t('cap.edid.size'), esc(t('cap.edid.sizeValue', { bytes: info.Bytes, ext: info.ExtensionBlocks })))}
    ${times.length ? row(t('cap.edid.timings'), times.map(esc).join('<br>')) : ''}
    ${(info.CtaVideoIds || []).length ? row(t('cap.edid.vic'), esc(info.CtaVideoIds.join(', '))) : ''}
    ${audio.length ? row(t('cap.edid.audio'), audio.map(esc).join('<br>')) : ''}
    ${info.Sha256 ? row(t('cap.edid.sum'), `<span title="${esc(info.Sha256)}">${esc(info.Sha256.slice(0, 16))}…</span>`) : ''}
  </div>`;
}

const group = (title, rows) => `<h2 class="section-title cap-h">${esc(title)}</h2><div class="set-list">${rows.filter(Boolean).join('')}</div>`;

// "Bild": what the card sees at its HDMI input and how it presents itself to the source; the USB mode
function videoGroups(d, wlock) {
  const c = d.Capture;
  const h = c.Hdmi;
  const input = [
    ui.set(esc(t('cap.signal')), ro(h ? t(h.Stable ? 'cap.signalYes' : 'cap.signalNo') : '–')),
    h && h.Stable && h.Timing ? ui.set(esc(t('cap.resolution')), ro(timing(h.Timing))) : '',
    ui.set(esc(t('cap.hdr')), ro(h && h.Stable ? yesNo(h.HdrDetected) : '–'))
  ];
  const edidModes = d.EdidModes || [];
  const edidCur = c.EdidMode ? c.EdidMode.Name || `#${c.EdidMode.Code}` : '';
  const presets = d.HdmiPresets || [];
  const presetCur = c.HdmiPreset ? c.HdmiPreset.Name || `#${c.HdmiPreset.Code}` : '';
  const optsWith = (list, cur, label) => [...list.map((o) => [o, label(o)]), ...(cur && !list.includes(cur) ? [[cur, cur]] : [])];
  const vrr = c.AutoVrr;
  const video = [
    c.EdidMode ? ui.set(esc(t('cap.edidMode')), ui.select(optsWith(edidModes, edidCur, (o) => t(`cap.edid.${o}`)), edidCur, t('cap.edidMode'), `data-cap-edid ${wlock}`), esc(t('cap.edidModeHint'))) : '',
    c.HdmiPreset ? ui.set(esc(t('cap.hdmiPreset')), ui.select(optsWith(presets, presetCur, (o) => o), presetCur, t('cap.hdmiPreset'), `data-cap-preset ${wlock}`), esc(t('cap.hdmiPresetHint'))) : '',
    ui.set(esc(t('cap.autoVrr')), ui.toggle(!!vrr?.Value, t('cap.autoVrr'), `data-cap-vrr ${wlock}`),
      `${esc(t('cap.autoVrrHint'))}<br>${esc(vrr ? t('cap.autoVrrSet', { state: t(vrr.Value ? 'cap.on' : 'cap.off'), time: when(vrr.At) }) : t('cap.autoVrrUnknown'))}`),
    known(c.HdrToSdr) ? ui.set(esc(t('cap.hdrToSdr')), ui.toggle(!!c.HdrToSdr, t('cap.hdrToSdr'), `data-cap-hdrsdr ${wlock}`), esc(t('cap.hdrToSdrHint'))) : '',
    ui.set(esc(t('cap.hdcp')), known(c.HdcpDetection) ? ui.toggle(!!c.HdcpDetection, t('cap.hdcp'), `data-cap-hdcp ${wlock}`) : ro('–'))
  ];
  const usb = c.Usb, um = c.UsbMode;
  const slow = usb && !usb.TenGbpsOrFaster;
  const usbSub = `${esc(t('cap.usbHint'))}${usb ? `<br><span class="${slow ? 'cap-warn' : ''}">${esc(t('cap.usbLink', { speed: speed(usb.SpeedMbps) }))}</span>` : ''}`;
  const usbRows = [ui.set(esc(t('cap.usbMode')), um ? ui.seg((d.UsbModes || []).map((m) => [m, t(`cap.usb.${m}`)]), um.Mode, t('cap.usbMode'), `data-cap-usb ${wlock ? 'data-locked' : ''}`) : ro('–'), usbSub)];
  return group(t('cap.input'), input) + group(t('cap.video'), video) + group(t('cap.usb'), usbRows);
}

// "Audio": the levels of the card's four inputs / outputs and the bitstream switch
function audioGroups(d, wlock) {
  const c = d.Capture;
  const gains = c.Audio?.Gains || {}, ranges = d.AudioGains || {};
  const channels = [...GAIN_ORDER.filter((k) => ranges[k] || gains[k]), ...Object.keys(ranges).filter((k) => !GAIN_ORDER.includes(k))];
  return group(t('cap.audio'), [
    ...channels.map((k) => {
      const g = gains[k], lim = ranges[k] || g;
      const label = t(`cap.gain.${k}`), name = label === `cap.gain.${k}` ? k : label;
      return ui.set(esc(name), g ? ui.slider(lim.Min, lim.Max, clamp(g.Value, lim.Min, lim.Max), name, '', 1, `data-cap-gain="${esc(k)}" ${wlock}`) : ro('–'));
    }),
    ui.set(esc(t('cap.nonPcm')), known(c.Audio?.NonPcmUsb) ? ui.toggle(!!c.Audio.NonPcmUsb, t('cap.nonPcm'), `data-cap-nonpcm ${wlock}`) : ro('–'))
  ]);
}

// "Info": firmware and USB connection (from the read), the EDID tables (their own read), the firmware notice
function infoGroups(d, read, lock) {
  const c = d.Capture || {}, usb = c.Usb, fw = c.Firmware || d.Firmware;
  const slow = usb && !usb.TenGbpsOrFaster;
  const usbSub = usb ? [usb.Port ? t('cap.info.port', { port: usb.Port }) : '', usb.VideoDevice || ''].filter(Boolean).join(' · ') : '';
  const edid = d.Edid || {}, shown = edidTab === 'live' ? edid.Live : edid.Table;
  const shownTitle = edidTab === 'live' ? t('cap.edid.liveTitle', { mode: edid.Live?.Mode || '' }) : t('cap.edid.tableTitle', { preset: edid.Table?.PresetName || '' });
  const rows = [
    read || fw ? ui.set(esc(t('dev.firmware')), ro(fw || '–')) : '',
    read ? ui.set(esc(t('cap.info.usb')), `<span class="ro ${slow ? 'cap-warn' : ''}">${esc(usb ? speed(usb.SpeedMbps) : '–')}</span>`, esc(usbSub)) : '',
    ui.set(esc(t('cap.edid.title')), `<button type="button" class="btn small" data-cap-edidread="table" ${lock}>${esc(t('cap.edid.readTable'))}</button><button type="button" class="btn small" data-cap-edidread="live" ${lock}>${esc(t('cap.edid.readLive'))}</button>`, esc(t('cap.edid.readOnly')))
  ];
  return `${group(t('cap.info.card'), rows)}
    ${shown ? `<div class="cap-edidbox"><div class="cap-edidhead"><span>${esc(shownTitle)}</span>${edid.ReadAt ? `<span class="hint">${esc(t('cap.lastRead', { time: when(edid.ReadAt) }))}</span>` : ''}</div>${edidInfo(shown.Info)}</div>` : ''}
    ${d.FirmwareUpdateExternal ? `<p class="set-note cap-fwnote">${esc(t('cap.fwNotice'))}</p>` : ''}`;
}

// the same top of "Bild", "Audio" and "Info": when the card was read and the button; before the first read only the button (the card is
// not read on its own, a read cuts the video for a moment)
function readBar(d, section, read, locked) {
  const c = d.Capture, errors = Object.entries(c?.Errors || {}).filter(([k]) => (SEC_ERRORS[section] || []).includes(k));
  return `<div class="cap-bar">
      <div class="cap-info">${read ? `<span class="cap-k">${esc(t('cap.lastRead', { time: when(c.ReadAt) }))}</span>` : `<b>${esc(t('cap.neverRead'))}</b>`}</div>
      <button type="button" class="btn ${read ? '' : 'primary'}" data-cap-read ${locked ? 'disabled' : ''}>${esc(t(read ? 'cap.read' : 'cap.readFirst'))}</button>
    </div>
    <p class="set-note">${esc(t('cap.onlyOnRequest'))}</p>
    ${working ? `<p class="cap-working" role="status"><i></i>${esc(t(working.restart ? 'cap.restarting' : 'cap.working'))}</p>` : d.Busy ? `<p class="cap-working" role="status"><i></i>${esc(t('cap.busy'))}</p>` : ''}
    ${read && section !== 'info' && !c.WriteSupported ? `<p class="set-note warn">${esc(t('cap.writeLocked', { fw: c.Firmware || d.Firmware || '?', need: d.WriteFirmware || '1.0.10.2' }))}</p>` : ''}
    ${errors.length ? `<p class="set-note" title="${esc(errors.map(([k, v]) => `${k}: ${v}`).join('\n'))}">${esc(t('cap.partial', { items: errors.map(([k]) => readName(k)).join(', ') }))}</p>` : ''}`;
}

function cardBody(dev, d, section, v) {
  const c = d.Capture, read = !!(c && c.ReadAt), locked = !!(working || d.Busy);
  const lock = locked ? 'disabled' : '', wlock = locked || !c?.WriteSupported ? 'disabled' : '';
  let rest = '';
  if (section === 'video') rest = (read ? videoGroups(d, wlock) : '') + `<div data-cap-v4l>${videoBlocks(v, locked)}</div>`;
  else if (section === 'audio') rest = read ? audioGroups(d, wlock) : '';
  else rest = infoGroups(d, read, lock);
  return `<div class="cap-body ${locked ? 'is-working' : ''}" ${locked ? 'aria-busy="true"' : ''}>${readBar(d, section, read, locked)}${rest}</div>`;
}

function bindCard(dev, d, again) {
  $$('[data-cap-read]').forEach((b) => b.addEventListener('click', () => readCard(dev, again, 'status')));
  $$('[data-cap-edidread]').forEach((b) => b.addEventListener('click', async () => {
    const tab = b.dataset.capEdidread;
    if (await readCard(dev, again, tab === 'live' ? 'edidLive' : 'edidTable')) { edidTab = tab; await again(); }
  }));
  // a value the card reports but the page cannot set (the HDMI 1.4 table, an unknown EDID code) is shown, not offered
  $$('[data-cap-edid] option').forEach((o) => { o.disabled = !(d.EdidModes || []).includes(o.value); });
  $$('[data-cap-preset] option').forEach((o) => { o.disabled = !(d.HdmiPresets || []).includes(o.value); });
  $('[data-cap-edid]')?.addEventListener('change', (e) => setting(dev, again, 'edidMode', e.target.value));
  $('[data-cap-preset]')?.addEventListener('change', (e) => mode(dev, again, 'hdmiPreset', e.target.value));
  $('[data-cap-vrr]')?.addEventListener('change', (e) => setting(dev, again, 'autoVrr', e.target.checked));
  $('[data-cap-nonpcm]')?.addEventListener('change', (e) => setting(dev, again, 'audioBitstream', e.target.checked));
  $('[data-cap-hdcp]')?.addEventListener('change', (e) => setting(dev, again, 'hdcpDetection', e.target.checked));
  $('[data-cap-hdrsdr]')?.addEventListener('change', (e) => setting(dev, again, 'hdrToSdr', e.target.checked));
  // gains are sent when the slider is released: one request, one dialog
  $$('[data-cap-gain]').forEach((s) => s.addEventListener('change', () => setting(dev, again, 'audioGain', { channel: s.dataset.capGain, gain: +s.value })));
  $('[data-cap-usb]')?.addEventListener('segchange', (e) => {
    if (e.detail === d.Capture?.UsbMode?.Mode) return;
    if (e.currentTarget.hasAttribute('data-locked')) return again();
    mode(dev, again, 'usbMode', e.detail);
  });
}

/* ------------------------------------------------------------ page ------------------------------------------------------------ */
export async function render({ dev, sec }) {
  const my = ++renderSeq, section = secOf(sec);
  const svgText = await drawing(DRAWING.src);
  const fresh = section === 'video' ? await videoNow(dev.serial) : null;
  // the person went elsewhere while the page waited
  if (my !== renderSeq || store.view?.name !== 'device' || store.view.serial !== dev.serial || secOf(store.view.sec) !== section) return;
  const d = store.data[dev.serial] || {};
  const again = () => render({ dev, sec: section });
  const v = fresh || (section === 'video' ? vcache.get(dev.serial) || null : null);
  const body = section === 'rgb' ? lightBody(dev, d) : cardBody(dev, d, section, v);
  mount(`cap-${dev.serial}-${section}`, `${head(dev, '', { profile: false })}${hero(svgText, d)}${body}<style>${CSS}</style>`, 'wide cap-page');
  bindHero();
  if (section === 'rgb') bindLight(dev, again);
  else {
    bindCard(dev, d, again);
    if (section === 'video') {
      bindVideo(dev, $('[data-cap-v4l]'), v);
      if (!fresh && !working) loadVideo(dev.serial).then((nv) => paintVideo(dev, nv, my));
    }
  }
}

const CSS = `
  .cap-hero { padding: 6px 0 26px; }
  .cap-stage { position: relative; width: min(100%, 720px); }   /* the same size as the mouse drawing */
  .cap-stage svg { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }
  .cap-stage #lamellen path[id^="lamelle-"] { fill: var(--cap-lc); transition: fill .25s; }
  .cap-stage #lamellen { filter: drop-shadow(0 0 5px var(--cap-glow)); transition: filter .25s; }
  .cap-stage .cap-line { fill: none; stroke: #fff; stroke-opacity: .35; stroke-width: 1.6; vector-effect: non-scaling-stroke; }
  .cap-stage .cap-dot { fill: #fff; fill-opacity: .55; stroke: none; }
  .cap-lab { position: absolute; transform: translateY(-50%); padding: 2px 8px; font-size: 13px; font-weight: 500; color: var(--text); white-space: nowrap; }
  .cap-lab.s-l { transform: translate(-100%, -50%); }
  @media (max-width: 640px) { .cap-lab { padding: 2px 4px; font-size: 12px; } }
  .cap-body { width: min(100%, 640px); margin: 8px auto 0; }
  .cap-h { margin-top: 28px; }
  .cap-bar { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 8px 8px 8px 14px; border-radius: 7px; background: var(--surface); }
  .cap-info { display: flex; align-items: baseline; flex-wrap: wrap; gap: 4px 8px; min-width: 0; }
  .cap-info b { font-weight: 500; }
  .cap-k { font-size: 13px; color: var(--muted); }
  .cap-sep { color: var(--dim); }
  .cap-bar + .set-note { padding-top: 10px; }
  .cap-working { display: flex; align-items: center; gap: 10px; margin: 6px 0 0; padding: 0 14px; font-size: 12.5px; color: var(--text-2); }
  .cap-working i { width: 7px; height: 7px; border-radius: 50%; background: var(--accent-hi); animation: cap-pulse 1.1s ease-in-out infinite; }
  @keyframes cap-pulse { 50% { opacity: .25; } }
  .cap-body.is-working .set-list { opacity: .55; transition: opacity .2s; }
  .cap-body .set:has(:disabled) .ctl { opacity: .5; }
  .cap-body :disabled { cursor: default; }
  .cap-body .seg[data-locked] { opacity: .5; pointer-events: none; }
  .cap-body .set .slider-wrap output { width: 52px; white-space: nowrap; }
  .cap-body .set .ctl .btn.small + .btn.small { margin-left: 0; }
  .cap-body .set .ctl { flex-wrap: wrap; }
  .cap-warn { color: var(--warm); }
  [data-cap-auto][aria-pressed="true"] { background: var(--accent-soft); color: var(--accent-hi); border-color: transparent; }
  .cap-tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(104px, 1fr)); gap: 5px; padding: 0 14px 12px; }
  .cap-tile { display: grid; justify-items: center; align-content: center; gap: 4px; min-height: 58px; padding: 6px 4px; border: 0; border-radius: 5px; background: var(--field);
    color: var(--text-2); font-family: inherit; font-size: 11px; cursor: pointer; transition: background-color .15s, color .15s; }
  .cap-tile:hover { background: rgba(255,255,255,.09); color: var(--text); }
  .cap-tile[aria-checked="true"] { background: var(--accent-soft); color: var(--accent-hi); }
  .cap-tile:focus-visible { outline: 1.5px solid var(--accent-hi); outline-offset: 2px; }
  .cap-ic { display: grid; place-items: center; width: 22px; height: 22px; }
  .cap-ic .fxi { width: 20px; height: 20px; }
  .cap-tl { max-width: 100%; text-align: center; line-height: 1.2; overflow-wrap: normal; }
  .cap-edidbox { display: grid; gap: 8px; margin: 4px 14px 0; padding: 12px 14px; border-radius: 7px; background: var(--surface); }
  .cap-edidhead { display: flex; justify-content: space-between; gap: 12px; font-size: 13px; font-weight: 500; }
  .cap-edidhead .hint { font-weight: 400; }
  .cap-edid { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 6px 18px; font-size: 13px; }
  .cap-ek { color: var(--muted); }
  .cap-ev { color: var(--text-2); }
  .cap-fmts { display: grid; gap: 8px; }
  .cap-fmts + .set-note { padding-top: 12px; }
  [data-cap-v4l] > .set-note { margin-top: 22px; }
  .cap-fmts .cap-edidbox { margin: 0 14px; }
  .cap-fmt .cap-edidhead b { font-weight: 500; }
  .cap-fd { margin-left: 10px; font-weight: 400; color: var(--muted); }
  .cap-hints { display: grid; gap: 10px; margin-top: 22px; }
  .cap-hints .set-note { padding-bottom: 0; }
  .cap-fwnote { padding-top: 14px; }
  .cap-body .set .ctl > .btn.small { flex: none; }
  @media (max-width: 700px) { .cap-bar { flex-wrap: wrap; } .cap-edid { grid-template-columns: minmax(0, 1fr); gap: 2px; } .cap-ev { margin-bottom: 8px; } }
`;
