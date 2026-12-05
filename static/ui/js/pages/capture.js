// AVerMedia Live Gamer Ultra 2.1 (GC553G2) capture card: the four sections "Bild", "Audio", "RGB" and "Info" (see sectionsOf in app.js).
// Audio, RGB and Info show the user's drawing of the card (vent side left, ports right) with the light zone in the current colour and
// callouts for the two HDMI ports. Requests: POST /api/ui/capture/{read,setting,mode,rgb,control}, GET /api/ui/capture/video
// (src/server/modernui_capture.go).
//
// Everything that talks to the capture function of the card cuts the video capture (OBS) for a moment: the page never reads
// on its own, every action asks once ("Dabei wird das Bild in OBS kurz unterbrochen.") and sends interruptOk (and restartOk
// for the two actions that restart the card) only after OK. The lighting does not interrupt the video and asks nothing. The
// image controls and capture format use V4L2. An application holding the video stream can prevent a capture format change.
import { $, $$, esc, ui, mount, act, toast, wireControls } from '../core.js';
import { t, locale } from '../i18n.js';
import { get, post } from '../api.js';
import { store, refreshDevice } from '../app.js';
import { head, deviceSymbol } from './device.js';
import { fxIcon } from '../fxicons.js';
import { shownRgb, shownLevel } from '../effects.js';
import { captureEffectColor, isSpatialEffect, rainbowEffects } from './capture-effects.js';
import { viewSwitchHtml, bindRgbViewSwitch } from './view-style.js';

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
function hero(svgText) {
  const vb = DRAWING.vb;
  return `<div class="hero cap-hero"><div class="cap-stage" data-stage style="aspect-ratio:${vb.w} / ${vb.h}">${svgText}</div></div>`;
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

function bindLightPreview(initial) {
  const stage = $('[data-stage]');
  const surface = $('#lueftungsblende-innen', stage);
  if (!surface) return () => {};
  const stops = $$('#rgb-vorschau-verlauf stop', stage);
  let frame;
  // the colour as it looks on the card (shownLevel); black or 0 % = the bar unlit
  const paintColor = (channels, brightness) => {
    const shown = shownRgb(channels, brightness / 100);
    if (!shown) { ['fill', 'stroke', 'filter'].forEach((k) => surface.style.removeProperty(k)); return; }
    surface.style.fill = shown;
    surface.style.stroke = shown;
    surface.style.filter = `drop-shadow(0 0 5px rgba(${channels.join(',')},${(shownLevel(brightness / 100) * 0.7).toFixed(2)}))`;
  };
  const preview = ({ mode, effect, color, brightness, speed }) => {
    cancelAnimationFrame(frame);
    surface.style.removeProperty('fill');
    surface.style.removeProperty('stroke');
    surface.style.removeProperty('filter');
    if (mode === 'static') {
      paintColor([1, 3, 5].map((i) => parseInt(color.slice(i, i + 2), 16)), brightness);
      return;
    }
    if (mode !== 'animated' && mode !== 'effect') return;
    const native = mode === 'effect';
    const gradient = isSpatialEffect(effect);
    if (gradient) surface.style.fill = 'url(#rgb-vorschau-verlauf)';
    const base = [1, 3, 5].map((i) => parseInt((color || DEFAULT_COLOR).slice(i, i + 2), 16));
    const level = brightness ?? 100;
    const period = (600 + (100 - (speed || 50)) * 54) * (effect === 'flashing' ? 2 / 3 : 1);
    const start = performance.now();
    let last = -Infinity;
    const tick = (now) => {
      if (!surface.isConnected) return;
      if (now - last >= 32) {
        const elapsed = now - start;
        // The adjustable effects follow the LampArray animation's period and colour calculation.
        const phase = elapsed / period % 1;
        if (gradient) stops.forEach((stop, i) => {
          const channels = captureEffectColor(effect, base, phase, i / (stops.length - 1));
          stop.setAttribute('stop-color', shownRgb(channels, level / 100) || 'rgba(0,0,0,0)');
        });
        else paintColor(captureEffectColor(effect, base, phase, 0), level);
        last = now;
      }
      if (!native || effect !== 'static') frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
  };
  preview(initial);
  return preview;
}

/* ------------------------------------------------------------ requests ------------------------------------------------------------ */
const here = (dev) => store.view?.name === 'device' && store.view.serial === dev.serial;

// one action on the capture function: one confirm dialog (and nothing sent when it is dismissed), then the request with
// the flags, the lock on the page while it runs, and the device read again afterwards
async function cardCall(dev, again, url, body, { restart = false } = {}) {
  if (working) return false;
  if (!confirm(restart ? `${t('cap.confirmInterrupt')}\n\n${t('cap.confirmRestart')}` : t('cap.confirmInterrupt'))) { await again(); return false; }
  const previous = store.data[dev.serial]?.Last;
  working = { restart };
  await again();
  const ok = await act(post(url, { deviceId: dev.serial, interruptOk: true, ...(restart ? { restartOk: true } : {}), ...body }).then((result) => {
    const last = result.data?.Last;
    if (result.status !== 1 && body.key && last?.Name === body.key && last.Detail &&
        (last.At !== previous?.At || last.Name !== previous?.Name || last.Detail !== previous?.Detail)) {
      return { ...result, message: `${result.message} (${last.Detail})` };
    }
    return result;
  }));
  working = null;
  await refreshDevice(dev.serial);
  if (here(dev)) await again();
  return ok;
}
const setting = (dev, again, key, value) => cardCall(dev, again, '/api/ui/capture/setting', { key, value });
const mode = (dev, again, key, value) => cardCall(dev, again, '/api/ui/capture/mode', { key, value }, { restart: true });
const readCard = (dev, again, what) => cardCall(dev, again, '/api/ui/capture/read', { what });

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

const resolution = (s) => `${s.width} × ${s.height}`;
const formatLabel = (code) => ({ MJPG: 'MJPEG', YUYV: 'YUY2', RGB3: 'RGB24', BGR3: 'BGR24' })[code] || code;
const sameFps = (a, b) => Math.abs(a - b) < .05;
function captureModes(data) {
  return (data.formats || []).flatMap((f) => (f.sizes || []).flatMap((s) => (s.fps || [])
    .filter((fps) => f.fourcc?.length === 4 && s.width > 0 && s.height > 0 && fps > 0)
    .map((fps) => ({ width: s.width, height: s.height, fps, fourcc: f.fourcc }))));
}

function captureFormatForm(data, locked) {
  const current = data.current;
  if (!current || !captureModes(data).length) return '';
  const lock = locked ? 'disabled' : '';
  const select = (label, key) => `<label><span>${esc(t(label))}</span><select class="select" data-cap-format-${key} ${lock}></select></label>`;
  return `<section class="cap-settings"><h2 class="section-title">${esc(t('cap.captureOutput'))}</h2>
    <form class="cap-format-form" data-cap-format>
      <div class="cap-format-grid">${select('cap.resolution', 'size')}${select('cap.frameRate', 'fps')}${select('cap.pixelFormat', 'pixel')}</div>
      <div class="cap-format-footer"><p class="hint">${esc(t('cap.captureOutputHint'))}</p>
        <button type="submit" class="btn primary" ${lock}>${esc(t('cap.applyFormat'))}</button></div>
    </form></section>`;
}

function videoBlocks(v, locked) {
  if (!v) return `<p class="cap-working" role="status"><i></i>${esc(t('cap.video.loading'))}</p>`;
  if (!v.ok) return `<p class="set-note warn">${esc(t('cap.video.unavailable'))}${reasonText(v) ? `<br>${esc(reasonText(v))}` : ''}</p>`;
  const data = v.data || {};
  const rows = (Array.isArray(data.controls) ? data.controls : []).filter((c) => c && ctlKey(c)).map((c) => ctlRow(c, locked)).filter(Boolean);
  const settings = rows.length ? `<section class="cap-settings"><h2 class="section-title">${esc(t('cap.controls'))}</h2><div class="set-list">${rows.join('')}</div></section>` : '';
  return (captureFormatForm(data, locked) + settings) || `<p class="set-note">${esc(t('cap.video.empty'))}</p>`;
}

function bindCaptureFormat(dev, root, v, again) {
  const form = $('[data-cap-format]', root);
  if (!form) return;
  const modes = captureModes(v.data), current = v.data.current;
  const size = $('[data-cap-format-size]', form), fps = $('[data-cap-format-fps]', form), pixel = $('[data-cap-format-pixel]', form);
  const apply = $('button', form), locked = size.disabled;
  const setOptions = (el, options, value) => {
    el.replaceChildren(...options.map(([id, label]) => new Option(label, id)));
    if (options.some(([id]) => String(id) === String(value))) el.value = value;
  };
  const matches = (m, other) => m.width === other.width && m.height === other.height && m.fourcc === other.fourcc && sameFps(m.fps, other.fps);
  const sizes = [...new Set(modes.toSorted((a, b) => b.width * b.height - a.width * a.height).map(resolution))];
  setOptions(size, sizes.map((label) => [label, label]), resolution(current));
  const update = (rate, code) => {
    const atSize = modes.filter((m) => resolution(m) === size.value);
    const rates = [...new Set(atSize.map((m) => m.fps))].sort((a, b) => b - a);
    setOptions(fps, rates.map((r) => [r, `${hz(r)} fps`]), rates.find((r) => sameFps(r, rate)));
    const codes = [...new Set(atSize.filter((m) => m.fps === +fps.value).map((m) => m.fourcc))];
    setOptions(pixel, codes.map((c) => [c, formatLabel(c)]), code);
  };
  const selected = () => modes.find((m) => resolution(m) === size.value && m.fps === +fps.value && m.fourcc === pixel.value);
  const sync = () => { const next = selected(); apply.disabled = locked || !next || matches(next, current); };
  update(current.fps, current.fourcc);
  sync();
  const changed = () => { update(+fps.value, pixel.value); sync(); };
  size.addEventListener('change', changed);
  fps.addEventListener('change', changed);
  pixel.addEventListener('change', sync);
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    const next = selected();
    if (apply.disabled || !next) return;
    [size, fps, pixel, apply].forEach((el) => { el.disabled = true; });
    try {
      const result = await post('/api/ui/capture/format', { deviceId: dev.serial, ...next });
      const ok = result.status === 1;
      toast(ok ? result.message || t('common.saved') : reasonText(result) || t('common.failed'), ok ? 'ok' : 'warn');
    } catch (err) {
      toast(err.message, 'error');
    }
    if (form.isConnected) {
      vcache.delete(dev.serial);
      await again();
    }
  });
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
function paintVideo(dev, v, my, again) {
  const box = $('[data-cap-v4l]');
  if (!box || my !== renderSeq) return;
  box.innerHTML = videoBlocks(v, !!(working || store.data[dev.serial]?.Busy));
  wireControls(box);
  bindVideo(dev, box, v);
  if (v?.ok) bindCaptureFormat(dev, box, v, again);
}

/* ------------------------------------------------------------ RGB ------------------------------------------------------------ */
function lightNow(r) {
  if (r.Mode === 'static') return `${t('cap.light.static')} · ${r.Color} · ${r.Brightness} %`;
  if (r.Mode?.startsWith('animated:')) {
    const effect = r.Mode.slice(9);
    return [effectName(effect), rainbowEffects.has(effect) ? '' : r.Color, `${r.Speed} %`].filter(Boolean).join(' · ');
  }
  if (r.Mode === 'autonomous') return t('cap.light.autonomous');
  if (r.Mode?.startsWith('native:')) return `${t('cap.light.preset')} · ${effectName(r.Mode.slice(7))}`;
  return t('cap.light.untouched');
}

// what the driver says about a part of the lighting it cannot use (its own words, English)
const lightHint = (key, err) => `<p class="set-note warn">${esc(t(key))}${err ? `<br>${esc(err)}` : ''}</p>`;

function savedLighting(r) {
  const mode = r.Mode || '';
  if (mode === 'static' || mode.startsWith('animated:')) {
    const color = isHex(r.Color) ? r.Color : DEFAULT_COLOR, brightness = r.Brightness ?? 100;
    return mode === 'static' ? { mode, color, brightness } : { mode: 'animated', color, brightness, effect: mode.slice(9), speed: r.Speed || 50 };
  }
  return mode.startsWith('native:') ? { mode: 'effect', effect: mode.slice(7) } : { mode };
}

// where a lighting state runs: EverHub drives the LampArray (static colour, animated effect) or the card plays its own
// (one of its presets, or whatever it holds: autonomous). Nothing changed yet counts as EverHub (no effect is checked).
const sourceOf = (l) => (l.mode === 'effect' || l.mode === 'autonomous' ? 'card' : 'everhub');
// the name over the settings: the chosen effect or preset, the card's own effect, or (nothing changed yet) the one shown
const lightName = (l, shown) => (l.mode === 'autonomous' ? t('cap.light.autonomous')
  : effectName(l.mode === 'static' ? 'static' : l.effect || shown || 'static'));

function lightBody(d) {
  const r = d.Rgb || {}, current = savedLighting(r);
  const effect = current.effect || 'static';
  const color = isHex(r.Color) ? r.Color : DEFAULT_COLOR;
  const brightness = isHex(r.Color) ? r.Brightness ?? 100 : 100;
  // with the LampArray one list serves both sources: EverHub's effects carry the names of the card's presets
  const effects = r.Available ? Object.keys(EFFECT_ICON) : r.NativeAvailable ? r.NativeEffects || [] : [];
  const native = r.NativeAvailable ? r.NativeEffects || [] : [];
  const card = r.Available && sourceOf(current) === 'card';
  const field = (label, ctl) => ui.set(label, ctl).replace('<div class="set">', `<div class="set${card ? ' cap-muted' : ''}" data-cap-field>`);
  const rows = [];
  if (r.Available || r.NativeAvailable) rows.push(ui.set(esc(t('cap.light.now')), `<span class="ro" data-cap-current>${esc(lightNow(r))}</span>`).replace('<div class="set">', '<div class="set cap-nowrow">'));
  if (r.Available) {
    rows.push(
      `<div class="cap-compact-choice" data-cap-for="everhub" ${card ? 'hidden' : ''}>${ui.set(esc(t('light.effect')), ui.select(effects.map((id) => [id, effectName(id)]), effect, t('light.effect'), 'data-cap-effect'))}</div>`,
      `<div class="cap-compact-choice" data-cap-for="card" ${card ? '' : 'hidden'}>${ui.set(esc(t('light.effect')), ui.select([['', t('cap.light.autonomous')], ...native.map((id) => [id, effectName(id)])], current.mode === 'effect' ? current.effect : '', t('light.effect'), 'data-cap-cardfx'))}</div>`,
      field(esc(t('fx.color')), `${ui.color(color, t('fx.color'), '', `data-cap-color ${card ? 'disabled' : ''}`)}<span class="ro" data-cap-hex>${esc(color)}</span>`),
      field(esc(t('fx.speed')), ui.slider(1, 100, r.Speed || 50, t('fx.speed'), ' %', 1, `data-cap-speed ${card ? 'disabled' : ''}`)),
      field(esc(t('light.brightness')), ui.slider(0, 100, brightness, t('light.brightness'), ' %', 1, `data-cap-bright ${card ? 'disabled' : ''}`))
    );
  }
  // EverHub or the card: the effects below are the same names either way
  const source = r.Available ? `<div class="set-list cap-src">${ui.set(esc(t('cap.light.runsIn')), ui.seg([['everhub', 'EverHub'], ['card', t('cap.light.runCard')]], card ? 'card' : 'everhub', t('cap.light.runsIn'), 'data-cap-src'))}</div>
    <p class="set-note cap-cardnote" data-cap-cardnote ${card ? '' : 'hidden'}>${esc(t('cap.light.cardNote'))}${native.length ? '' : `<br>${esc(t('cap.rgb.noPresets'))}`}</p>` : '';
  const presets = effects.length ? `<div ${r.Available ? 'class="cap-studio-presets"' : ''}>
    <h2 class="section-title cap-h">${esc(t(r.Available ? 'light.effects' : 'cap.light.presets'))}</h2>
    <div class="cap-tiles" role="radiogroup" aria-label="${esc(t(r.Available ? 'light.effects' : 'cap.light.presets'))}">${effects.map((e) => `<button type="button" class="cap-tile" role="radio" aria-checked="${current.mode === 'static' ? e === 'static' : current.effect === e}" data-cap-fx="${esc(e)}" title="${esc(effectName(e))}" ${card && !native.includes(e) ? 'disabled' : ''}>
      <span class="cap-ic">${fxIcon(EFFECT_ICON[e] || e)}</span><span class="cap-tl">${esc(effectName(e))}</span></button>`).join('')}</div>
    ${r.Available ? '' : `<p class="set-note">${esc(t('cap.light.presetsHint'))}</p>`}</div>` : '';
  const hints = (r.Available ? (r.Error ? lightHint('cap.light.failed', r.Error) : '') : lightHint('cap.rgb.noStatic', r.Error)) + (r.NativeAvailable || r.Available ? '' : lightHint('cap.rgb.noPresets', r.NativeError));
  // a div, not a fieldset: Chromium leaves the rows of the studio grid inside a fieldset without a box (nothing shown)
  // compact: one column; studio: the effects on the left, the settings as the side card on the right (as on the other
  // lighting pages), the effect's name on top of it
  const name = r.Available ? `<div class="fx-head cap-fxhead"><span class="fx-dot"></span><h3 data-cap-fxname>${esc(lightName(current, effect))}</h3></div>` : '';
  const panel = `<div class="cap-panel">${source}${name}${rows.length ? `<div class="set-list">${rows.join('')}</div>` : ''}
    ${r.Available || effects.length ? `<div class="actions"><button type="button" class="btn primary" data-cap-save disabled>${t('light.save')}</button></div>` : ''}</div>`;
  return `<div class="cap-body cap-rgb rgb-controls" data-cap-rgb>${presets}${panel}
    ${hints ? `<div class="cap-hints">${hints}</div>` : ''}</div>`;
}

function bindLight(dev, again, saved, preview) {
  const panel = $('[data-cap-rgb]');
  const effect = $('[data-cap-effect]'), preset = $('[data-cap-cardfx]'), color = $('[data-cap-color]'), bright = $('[data-cap-bright]'), speed = $('[data-cap-speed]');
  const save = $('[data-cap-save]'), src = $('[data-cap-src]'), tiles = $$('[data-cap-fx]');
  if (!save) return;
  const presetIds = new Set(preset ? [...preset.options].map((o) => o.value).filter(Boolean) : []);
  let draft = saved, source = sourceOf(saved);
  // the last state of each source: switching back shows what was there (unchanged: the saved state, nothing to save)
  const last = { everhub: sourceOf(saved) === 'everhub' ? saved : null, card: sourceOf(saved) === 'card' ? saved : { mode: 'autonomous' } };
  const showFields = () => {
    if (!effect) return;   // only the card's presets (no LampArray)
    const card = source === 'card';
    speed.closest('.set').hidden = !card && effect.value === 'static';
    color.closest('.set').hidden = !card && rainbowEffects.has(effect.value);
    // the card's own effects take no colour, speed or brightness: shown, but greyed and locked
    $$('[data-cap-field]', panel).forEach((row) => row.classList.toggle('cap-muted', card));
    [color, speed, bright].forEach((input) => { input.disabled = card; });
    $$('[data-cap-for]', panel).forEach((el) => { el.hidden = el.dataset.capFor !== source; });
    $('[data-cap-cardnote]', panel).hidden = !card;
    tiles.forEach((b) => { b.disabled = card && !presetIds.has(b.dataset.capFx); });
  };
  const update = (body) => {
    draft = body;
    last[source] = body;
    showFields();
    const selected = draft.mode === 'static' ? 'static' : draft.mode === 'animated' || draft.mode === 'effect' ? draft.effect : null;
    tiles.forEach((b) => b.setAttribute('aria-checked', selected === b.dataset.capFx));
    if (preset && source === 'card') preset.value = draft.mode === 'effect' ? draft.effect : '';
    const name = $('[data-cap-fxname]', panel);
    if (name) name.textContent = lightName(draft, effect?.value);
    save.disabled = JSON.stringify(draft) === JSON.stringify(saved);
    preview(draft);
  };
  const fromFields = () => {
    $('[data-cap-hex]', panel).textContent = color.value;
    color.parentElement.style.background = color.value;
    const fields = { color: color.value, brightness: +bright.value };
    return effect.value === 'static' ? { mode: 'static', ...fields } : { mode: 'animated', ...fields, effect: effect.value, speed: +speed.value };
  };
  const edit = () => update(fromFields());
  if (effect) {
    effect.addEventListener('change', edit);
    [color, bright, speed].forEach((field) => field.addEventListener('input', edit));
  }
  preset?.addEventListener('change', () => update(preset.value ? { mode: 'effect', effect: preset.value } : { mode: 'autonomous' }));
  src?.addEventListener('segchange', (e) => {
    if (e.detail === source) return;
    source = e.detail;
    update(last[source] || fromFields());
  });
  tiles.forEach((b) => b.addEventListener('click', () => {
    if (!effect || source === 'card') update({ mode: 'effect', effect: b.dataset.capFx });
    else {
      effect.value = b.dataset.capFx;
      edit();
    }
  }));
  save.addEventListener('click', async () => {
    panel.inert = true;   // the whole panel is locked while the card is written
    panel.setAttribute('aria-busy', 'true');
    try {
      const request = post('/api/ui/capture/rgb', { deviceId: dev.serial, ...draft });
      if (!await act(request)) {
        const state = (await request.catch(() => null))?.data?.Rgb;
        if (state) {
          const device = store.data[dev.serial];
          if (device) device.Rgb = state;
          saved = savedLighting(state);
          $('[data-cap-current]', panel).textContent = lightNow(state);
          update(draft);
        }
        return;
      }
      await refreshDevice(dev.serial);
      if (here(dev)) await again();
    } finally {
      panel.inert = false;
      panel.removeAttribute('aria-busy');
    }
  });
  showFields();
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
function videoGroups(d, wlock, expanded) {
  const c = d.Capture;
  const edidModes = d.EdidModes || [];
  const edidCur = c.EdidMode ? c.EdidMode.Name || `#${c.EdidMode.Code}` : '';
  const presets = d.HdmiPresets || [];
  const presetCur = c.HdmiPreset ? c.HdmiPreset.Name || `#${c.HdmiPreset.Code}` : '';
  const optsWith = (list, cur, label) => [...list.map((o) => [o, label(o)]), ...(cur && !list.includes(cur) ? [[cur, cur]] : [])];
  const vrr = c.AutoVrr;
  const video = [
    c.EdidMode ? ui.set(esc(t('cap.edidMode')), ui.select(optsWith(edidModes, edidCur, (o) => t(`cap.edid.${o}`)), edidCur, t('cap.edidMode'), `data-cap-edid ${wlock}`), esc(t('cap.edidModeHint'))) : '',
    c.HdmiPreset ? ui.set(esc(t('cap.hdmiPreset')), ui.select(optsWith(presets, presetCur, (o) => ({ '2.1-144': 'HDMI 2.1 · 144 Hz', '2.1-120': 'HDMI 2.1 · 120 Hz', '2.0': 'HDMI 2.0' })[o] || o), presetCur, t('cap.hdmiPreset'), `data-cap-preset ${wlock}`)) : '',
    ui.set(esc(t('cap.autoVrr')), ui.toggle(!!vrr?.Value, t('cap.autoVrr'), `data-cap-vrr ${wlock}`),
      `${esc(t('cap.autoVrrHint'))}<br>${esc(vrr ? t('cap.autoVrrSet', { state: t(vrr.Value ? 'cap.on' : 'cap.off'), time: when(vrr.At) }) : t('cap.autoVrrUnknown'))}`),
    known(c.HdrToSdr) ? ui.set(esc(t('cap.hdrToSdr')), ui.toggle(!!c.HdrToSdr, t('cap.hdrToSdr'), `data-cap-hdrsdr ${wlock}`), esc(t('cap.hdrToSdrHint'))) : '',
    ui.set(esc(t('cap.hdcp')), known(c.HdcpDetection) ? ui.toggle(!!c.HdcpDetection, t('cap.hdcp'), `data-cap-hdcp ${wlock}`) : ro('–'))
  ];
  const usb = c.Usb, um = c.UsbMode;
  const slow = usb && !usb.TenGbpsOrFaster;
  const usbSub = `${esc(t('cap.usbHint'))}${usb ? `<br><span class="${slow ? 'cap-warn' : ''}">${esc(t('cap.usbLink', { speed: speed(usb.SpeedMbps) }))}</span>` : ''}`;
  const usbRows = [ui.set(esc(t('cap.usbMode')), um ? ui.seg((d.UsbModes || []).map((m) => [m, t(`cap.usb.${m}`)]), um.Mode, t('cap.usbMode'), `data-cap-usb ${wlock ? 'data-locked' : ''}`) : ro('–'), usbSub)];
  return `<details class="cap-advanced" ${expanded ? 'open' : ''}><summary>${esc(t('cap.compatibility'))}</summary>
    <div class="set-list">${[...video, ...usbRows].filter(Boolean).join('')}</div></details>`;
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
  const h = c?.Hdmi;
  const signal = read && h ? (h.Stable && h.Timing ? `${timing(h.Timing)}${h.HdrDetected ? ' · HDR' : ''}` : t(h.Stable ? 'cap.signalYes' : 'cap.signalNo')) : '–';
  return `<div class="cap-bar">
      <div class="cap-info">${section === 'video' ? `<span class="cap-k">${esc(t('cap.input'))}</span><b>${esc(signal)}</b>` : read ? `<span class="cap-k">${esc(t('cap.lastRead', { time: when(c.ReadAt) }))}</span>` : `<b>${esc(t('cap.neverRead'))}</b>`}</div>
      <button type="button" class="btn ${read ? '' : 'primary'}" data-cap-read ${locked ? 'disabled' : ''}>${esc(t(read ? 'cap.read' : 'cap.readFirst'))}</button>
    </div>
    ${section === 'video' ? '' : `<p class="set-note">${esc(t('cap.onlyOnRequest'))}</p>`}
    ${working ? `<p class="cap-working" role="status"><i></i>${esc(t(working.restart ? 'cap.restarting' : 'cap.working'))}</p>` : d.Busy ? `<p class="cap-working" role="status"><i></i>${esc(t('cap.busy'))}</p>` : ''}
    ${read && section !== 'info' && !c.WriteSupported ? `<p class="set-note warn">${esc(t('cap.writeLocked', { fw: c.Firmware || d.Firmware || '?', need: d.WriteFirmware || '1.0.10.2' }))}</p>` : ''}
    ${errors.length ? `<p class="set-note" title="${esc(errors.map(([k, v]) => `${k}: ${v}`).join('\n'))}">${esc(t('cap.partial', { items: errors.map(([k]) => readName(k)).join(', ') }))}</p>` : ''}`;
}

function cardBody(dev, d, section, v, expanded) {
  const c = d.Capture, read = !!(c && c.ReadAt), locked = !!(working || d.Busy);
  const lock = locked ? 'disabled' : '', wlock = locked || !c?.WriteSupported ? 'disabled' : '';
  let rest = '';
  if (section === 'video') rest = `<div data-cap-v4l>${videoBlocks(v, locked)}</div>` + (read ? videoGroups(d, wlock, expanded) : '');
  else if (section === 'audio') rest = read ? audioGroups(d, wlock) : '';
  else rest = infoGroups(d, read, lock);
  return `<div class="cap-body ${section === 'video' ? 'cap-picture' : ''} ${locked ? 'is-working' : ''}" ${section === 'video' ? `data-cap-picture="${esc(dev.serial)}"` : ''} ${locked ? 'aria-busy="true"' : ''}>${readBar(d, section, read, locked)}${rest}</div>`;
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
  const showDrawing = section !== 'video' && section !== 'info';
  const svgText = showDrawing ? await drawing(DRAWING.src) : '';
  const fresh = section === 'video' ? await videoNow(dev.serial) : null;
  // the person went elsewhere while the page waited
  if (my !== renderSeq || store.view?.name !== 'device' || store.view.serial !== dev.serial || secOf(store.view.sec) !== section) return;
  const d = store.data[dev.serial] || {};
  const again = () => render({ dev, sec: section });
  const v = fresh || (section === 'video' ? vcache.get(dev.serial) || null : null);
  const expanded = Boolean($(`[data-cap-picture="${window.CSS.escape(dev.serial)}"] .cap-advanced[open]`));
  const body = section === 'rgb' ? lightBody(d) : cardBody(dev, d, section, v, expanded);
  mount(`cap-${dev.serial}-${section}`, `${head(dev, section === 'rgb' && d.Rgb?.Available ? viewSwitchHtml() : '', { profile: false })}${showDrawing ? hero(svgText) : section === 'info' ? deviceSymbol(dev) : ''}${body}<style>${CSS}</style>`, 'wide cap-page');
  const saved = savedLighting(d.Rgb || {});
  if (showDrawing) bindHero();
  const preview = showDrawing ? bindLightPreview(saved) : () => {};
  if (section === 'rgb') {
    bindLight(dev, again, saved, preview);
    bindRgbViewSwitch();
  }
  else {
    bindCard(dev, d, again);
    if (section === 'video') {
      const box = $('[data-cap-v4l]');
      bindVideo(dev, box, v);
      if (v?.ok) bindCaptureFormat(dev, box, v, again);
      if (!fresh && !working) loadVideo(dev.serial).then((nv) => paintVideo(dev, nv, my, again));
    }
  }
}

const CSS = `
  .cap-hero { padding: 6px 0 26px; }
  .cap-stage { position: relative; width: min(100%, 720px); }   /* the same size as the mouse drawing */
  .cap-stage svg { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }
  .cap-stage .cap-line { fill: none; stroke: #fff; stroke-opacity: .35; stroke-width: 1.6; vector-effect: non-scaling-stroke; }
  .cap-stage .cap-dot { fill: #fff; fill-opacity: .55; stroke: none; }
  .cap-lab { position: absolute; transform: translateY(-50%); padding: 2px 8px; font-size: 13px; font-weight: 500; color: var(--text); white-space: nowrap; }
  .cap-lab.s-l { transform: translate(-100%, -50%); }
  @media (max-width: 640px) { .cap-lab { padding: 2px 4px; font-size: 12px; } }
  .cap-body { width: min(100%, 640px); margin: 8px auto 0; }
  .cap-picture { width: min(100%, 720px); margin-top: 16px; }
  .cap-rgb { min-inline-size: 0; padding: 0; border: 0; }
  .cap-rgb .set[hidden] { display: none; }
  .cap-page:not(.rgb-studio) .cap-studio-presets { display: none; }
  .cap-page.rgb-studio .cap-compact-choice { display: none; }
  .cap-studio-presets + .set-list { margin-top: 12px; }
  .cap-settings, .cap-advanced { margin-top: 22px; }
  .cap-format-form { padding: 12px 14px; border-radius: 7px; background: var(--surface); }
  .cap-format-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
  .cap-format-grid label { display: grid; gap: 6px; min-width: 0; color: var(--text-2); font-size: 13px; }
  .cap-format-grid select { width: 100%; min-width: 0; }
  .cap-format-footer { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-top: 12px; }
  .cap-format-footer p { margin: 0; }
  .cap-format-footer button { flex-shrink: 0; }
  .cap-advanced summary { padding: 12px 14px; border-radius: 7px; background: var(--surface); cursor: pointer; }
  .cap-advanced[open] summary { margin-bottom: 8px; }
  @media (max-width: 600px) {
    .cap-format-grid { grid-template-columns: 1fr; gap: 8px; }
    .cap-format-footer { align-items: flex-start; flex-direction: column; }
  }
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
  .cap-body .set:has(input:disabled, select:disabled) .ctl { opacity: .5; }
  .cap-body :disabled { cursor: default; }
  .cap-body .seg[data-locked] { opacity: .5; pointer-events: none; }
  .cap-body .set .slider-wrap output { width: 52px; white-space: nowrap; }
  .cap-body .set .ctl .btn.small + .btn.small { margin-left: 0; }
  .cap-body .set .ctl { flex-wrap: wrap; }
  .cap-warn { color: var(--warm); }
  .cap-src { margin-bottom: 12px; }
  .cap-cardnote { margin: -4px 2px 12px; }
  .cap-rgb .set.cap-muted { opacity: .45; }
  .cap-fxhead { display: none; }
  /* studio: the effects on the left, the settings as the side card on the right, like the other lighting pages */
  .cap-page.rgb-studio .cap-rgb { width: 100%; max-width: 1080px; display: grid; grid-template-columns: minmax(0, 1fr) 300px; column-gap: 40px; align-items: start; }
  .cap-page.rgb-studio .cap-rgb > .cap-hints { grid-column: 1 / -1; }
  .cap-page.rgb-studio .cap-tiles { grid-template-columns: repeat(auto-fill, minmax(124px, 1fr)); }
  .cap-page.rgb-studio .cap-panel { position: sticky; top: 16px; margin-top: 22px; display: grid; gap: 12px; padding: 18px; background: var(--surface); border: 1px solid var(--hairline); border-radius: 10px; }
  .cap-page.rgb-studio .cap-fxhead { display: flex; }
  .cap-page.rgb-studio .cap-fxhead h3 { font-size: 14px; font-weight: 500; }
  .cap-page.rgb-studio .cap-src, .cap-page.rgb-studio .cap-cardnote, .cap-page.rgb-studio .cap-panel .actions { margin: 0; }
  .cap-page.rgb-studio .cap-cardnote { padding: 0; font-size: 12px; }
  .cap-page.rgb-studio .cap-panel .set-list { grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .cap-page.rgb-studio .cap-panel .set { display: flex; align-items: center; justify-content: space-between; gap: 10px; min-height: 0; padding: 0; border-radius: 0; background: none; font-size: 13px; }
  .cap-page.rgb-studio .cap-panel .set[hidden] { display: none; }
  .cap-page.rgb-studio .cap-panel .set .lbl { color: var(--text-2); }
  .cap-page.rgb-studio .cap-panel .set .ctl { justify-content: flex-end; }
  .cap-page.rgb-studio .cap-panel .slider-wrap { width: 150px; }
  .cap-page.rgb-studio .cap-panel output { width: 40px; text-align: right; font-size: 12.5px; }
  .cap-page.rgb-studio .cap-panel .cap-nowrow { order: 1; align-items: flex-start; padding-top: 12px; border-top: 1px solid var(--hairline); }
  .cap-page.rgb-studio .cap-panel .cap-nowrow .ro { text-align: right; }
  @media (max-width: 1080px) {
    .cap-page.rgb-studio .cap-rgb { grid-template-columns: minmax(0, 1fr); }
    .cap-page.rgb-studio .cap-panel { position: static; max-width: 460px; }
  }
  .cap-tile:disabled { opacity: .4; cursor: default; }
  .cap-tile:disabled:hover { background: var(--field); color: inherit; }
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
  [data-cap-v4l] > .set-note { margin-top: 22px; }
  .cap-hints { display: grid; gap: 10px; margin-top: 22px; }
  .cap-hints .set-note { padding-bottom: 0; }
  .cap-fwnote { padding-top: 14px; }
  .cap-body .set .ctl > .btn.small { flex: none; }
  @media (max-width: 700px) { .cap-bar { flex-wrap: wrap; } .cap-edid { grid-template-columns: minmax(0, 1fr); gap: 2px; } .cap-ev { margin-bottom: 8px; } }
`;
