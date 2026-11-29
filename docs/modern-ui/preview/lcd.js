/* LCD editor: live preview, pan + zoom for images, live rendering of sensor modes.
   Real implementation: still images are cropped in the browser to exactly 480×480 and
   uploaded; GIFs send zoom/offset to the backend; sensor modes use /api/lcd/preview. */

const LCD_MODES = [
  { id: 'image', label: 'Bild / GIF' },
  { id: 'arc', label: 'Bogen' },
  { id: 'doublearc', label: 'Doppelbogen' },
  { id: 'dots', label: 'Punkte' },
  { id: 'fill', label: 'Füllung' },
  { id: 'animation', label: 'Animation' },
  { id: 'liquid', label: 'Kühlmittel' },
  { id: 'cpugpu', label: 'CPU + GPU' },
  { id: 'time', label: 'Uhrzeit' }
];
const SENSORS = ['CPU-Temperatur', 'GPU-Temperatur', 'Kühlmittel', 'CPU-Last', 'GPU-Last', 'Pumpendrehzahl', 'Temperaturfühler', 'Datum', 'Uhrzeit'];

/* sample images drawn on the fly (no external assets) */
function makeSample(kind) {
  const c = document.createElement('canvas'); c.width = 900; c.height = 600;
  const g = c.getContext('2d');
  if (kind === 0) { // mountains
    const sky = g.createLinearGradient(0, 0, 0, 600); sky.addColorStop(0, '#1d2b64'); sky.addColorStop(1, '#f8cdda'); g.fillStyle = sky; g.fillRect(0, 0, 900, 600);
    g.fillStyle = '#fff3b0'; g.beginPath(); g.arc(640, 220, 60, 0, 7); g.fill();
    [['#2c3e50', 380], ['#34495e', 440], ['#1b2631', 500]].forEach(([col, base], k) => { g.fillStyle = col; g.beginPath(); g.moveTo(0, 600); for (let x = 0; x <= 900; x += 60) g.lineTo(x, base - Math.abs(Math.sin(x / (120 + k * 40) + k)) * (160 - k * 30)); g.lineTo(900, 600); g.fill(); });
  } else if (kind === 1) { // neon grid
    g.fillStyle = '#0b0420'; g.fillRect(0, 0, 900, 600);
    const sun = g.createLinearGradient(0, 120, 0, 340); sun.addColorStop(0, '#ffd319'); sun.addColorStop(1, '#ff2975'); g.fillStyle = sun; g.beginPath(); g.arc(450, 300, 140, Math.PI, 0); g.fill();
    g.strokeStyle = '#8c1eff'; g.lineWidth = 2; for (let y = 320; y < 600; y += (y - 300) / 4 + 6) { g.beginPath(); g.moveTo(0, y); g.lineTo(900, y); g.stroke(); }
    for (let x = -900; x < 1800; x += 90) { g.beginPath(); g.moveTo(450, 300); g.lineTo(x, 600); g.stroke(); }
  } else if (kind === 2) { // abstract
    g.fillStyle = '#101418'; g.fillRect(0, 0, 900, 600);
    ['#34d3e6', '#4f66e8', '#d58cff', '#3bd16f'].forEach((col, k) => { const gr = g.createRadialGradient(200 + k * 170, 200 + (k % 2) * 200, 10, 200 + k * 170, 200 + (k % 2) * 200, 260); gr.addColorStop(0, col); gr.addColorStop(1, 'transparent'); g.fillStyle = gr; g.fillRect(0, 0, 900, 600); });
  } else { // logo-like text
    g.fillStyle = '#e9e5dc'; g.fillRect(0, 0, 900, 600);
    g.fillStyle = '#222'; g.font = '600 120px Barlow, sans-serif'; g.textAlign = 'center'; g.fillText('EverHub', 450, 330);
    g.font = '400 36px Barlow, sans-serif'; g.fillText('custom loop · 2026', 450, 390);
  }
  return c;
}
const lcdImages = [0, 1, 2, 3].map((k) => ({ name: ['Berge', 'Neon', 'Abstrakt', 'Schriftzug'][k], src: makeSample(k) }));

const lcdState = {
  mode: 'image',
  imageIdx: 0,
  zoom: 1, ox: 0, oy: 0, rotation: 0, brightness: 100,
  // overlays on top of the image/GIF; x/y in display units from the centre
  overlays: [
    { type: 'sensor', sensor: 'CPU-Temperatur', x: 0, y: -40, size: 92, color: '#ffffff', label: true },
    { type: 'time', x: 0, y: 70, size: 44, color: '#ffffff' }
  ],
  ovSel: 0,
  arc: { sensor: 'Kühlmittel', margin: 20, thickness: 34, gap: 0.6, bg: '#05070c', border: '#2a2d33', start: '#2f4bff', end: '#34d3e6', text: '#ffffff' },
  doublearc: { left: 'CPU-Temperatur', right: 'GPU-Temperatur', lStart: '#2f4bff', lEnd: '#34d3e6', rStart: '#ff8a2a', rEnd: '#ffd24a', margin: 20, thickness: 26, gap: 0.5, bg: '#05070c', sep: '#2a2d33', text: '#ffffff' },
  dots: { sensor: 'CPU-Temperatur', margin: 18, bg: '#05070c', start: '#00a2ff', end: '#7dffcf', text: '#ffffff' },
  fill: { sensor: 'CPU-Temperatur', margin: 18, bg: '#05070c', start: '#00a2ff', end: '#7dffcf', text: '#ffffff' },
  animation: { gif: 1, s: [{ on: true, sensor: 'CPU-Temperatur', color: '#ffff00' }, { on: true, sensor: 'Kühlmittel', color: '#00ffff' }, { on: true, sensor: 'GPU-Temperatur', color: '#00ff40' }], workers: 4, delay: 0 },
  modeLabel() { return LCD_MODES.find((m) => m.id === this.mode).label; }
};

/* live sensor values */
const live = { cpu: 52, gpu: 41, liquid: 32.2, cpuLoad: 18, gpuLoad: 6, pump: 2357, t: 0 };
const sensorValue = (name) => ({
  'CPU-Temperatur': [live.cpu, '°C', 100], 'GPU-Temperatur': [live.gpu, '°C', 100], 'Kühlmittel': [live.liquid, '°C', 60],
  'CPU-Last': [live.cpuLoad, '%', 100], 'GPU-Last': [live.gpuLoad, '%', 100], 'Pumpendrehzahl': [live.pump, 'U/min', 3000],
  'Temperaturfühler': [29.4, '°C', 60]
}[name] || [0, '', 100]);

/* rendering ------------------------------------------------------------- */
function baseScale(img, S) { return Math.max(S / img.width, S / img.height); } // zoom 1 = fills the display
function containZoom(img) { return Math.min(480 / img.width, 480 / img.height) / baseScale(img, 480); }
function drawImageMode(g, S, img, z = lcdState.zoom, ox = lcdState.ox, oy = lcdState.oy) {
  g.fillStyle = '#000'; g.fillRect(0, 0, S, S);
  const s = baseScale(img, S) * z;
  const w = img.width * s, h = img.height * s;
  g.drawImage(img, (S - w) / 2 + ox * (S / 480), (S - h) / 2 + oy * (S / 480), w, h);
}

/* Overlays (values, time, date, text) ---------------------------------- */
const DATE_FORMATS = {
  dmy: ['14.11.2026', { day: '2-digit', month: '2-digit', year: 'numeric' }, 'de-DE'],
  mdy: ['11/14/2026', { day: '2-digit', month: '2-digit', year: 'numeric' }, 'en-US'],
  iso: ['2026-11-14', null, null],
  long: ['Sa., 14. Nov.', { weekday: 'short', day: 'numeric', month: 'short' }, 'de-DE'],
  dm: ['14.11.', { day: '2-digit', month: '2-digit' }, 'de-DE']
};
function overlayText(o) {
  const d = new Date();
  if (o.type === 'time') {
    const t = d.toLocaleTimeString(o.hour12 ? 'en-US' : 'de-DE', { hour: o.hour12 ? 'numeric' : '2-digit', minute: '2-digit', second: o.seconds ? '2-digit' : undefined, hour12: !!o.hour12 });
    return [o.hour12 && o.hideAmPm ? t.replace(/\s?[AP]M$/i, '') : t, ''];
  }
  if (o.type === 'date') {
    const [, opt, loc] = DATE_FORMATS[o.dateFmt || 'dmy'];
    return [opt ? d.toLocaleDateString(loc, opt) : d.toISOString().slice(0, 10), ''];
  }
  if (o.type === 'text') return [o.text || 'Text', ''];
  const [v, unit] = sensorValue(o.sensor);
  const val = unit === 'U/min' ? Math.round(v) : unit === '%' ? `${Math.round(v)} %` : `${v.toFixed(0)}°`;
  return [String(val), o.label ? o.sensor : ''];
}
function overlayBox(o, g, u) { // returns {w,h} in canvas px
  const [t, sub] = overlayText(o);
  g.font = `500 ${o.size * u}px Barlow, sans-serif`;
  const w = Math.max(g.measureText(t).width, sub ? o.size * u * 1.6 : 0);
  return { w: w + 12 * u, h: o.size * u * (sub ? 1.45 : 1) + 8 * u };
}
function drawOverlays(g, c, u, showSel) {
  lcdState.overlays.forEach((o, i) => {
    const [t, sub] = overlayText(o), x = c + o.x * u, y = c + o.y * u;
    g.save();
    g.textAlign = 'center'; g.textBaseline = 'middle';
    g.shadowColor = 'rgba(0,0,0,.55)'; g.shadowBlur = 8 * u;
    g.fillStyle = o.color; g.font = `500 ${o.size * u}px Barlow, sans-serif`; g.fillText(t, x, y);
    if (sub) { g.font = `400 ${o.size * u * 0.26}px Barlow, sans-serif`; g.globalAlpha = .8; g.fillText(sub, x, y + o.size * u * 0.68); }
    g.restore();
    if (showSel && i === lcdState.ovSel && lcdState.ovEditing) {
      const b = overlayBox(o, g, u), bx = x - b.w / 2, by = y - o.size * u * 0.55;
      g.save(); g.setLineDash([6, 5]); g.strokeStyle = 'rgba(106,126,240,.95)'; g.lineWidth = 2;
      g.strokeRect(bx, by, b.w, b.h); g.setLineDash([]);
      // resize handle bottom-right
      g.fillStyle = '#fff'; g.strokeStyle = 'rgba(106,126,240,1)';
      g.beginPath(); g.rect(bx + b.w - 9, by + b.h - 9, 18, 18); g.fill(); g.stroke();
      g.restore();
    }
  });
}

/* Editor stage: square window, the circle marks the real display.
   Image content outside the circle stays visible but dimmed. */
const STAGE = 720, DISP = 520; // canvas px; display diameter inside the stage
function renderStage(g) {
  const m = lcdState.mode, u = DISP / 480, c = STAGE / 2;
  g.save();
  g.fillStyle = '#121316'; g.fillRect(0, 0, STAGE, STAGE);
  // subtle checker so "empty" is visible when zoomed out
  g.fillStyle = 'rgba(255,255,255,.025)';
  for (let y = 0; y < STAGE; y += 24) for (let x = (y / 24) % 2 ? 24 : 0; x < STAGE; x += 48) g.fillRect(x, y, 24, 24);
  g.translate(c, c); g.rotate((lcdState.rotation * Math.PI) / 2); g.translate(-c, -c);
  if (m === 'image') {
    const img = lcdImages[lcdState.imageIdx].src, s = baseScale(img, DISP) * lcdState.zoom;
    const w = img.width * s, h = img.height * s;
    const x = c - w / 2 + lcdState.ox * u, y = c - h / 2 + lcdState.oy * u;
    g.globalAlpha = .38; g.drawImage(img, x, y, w, h); g.globalAlpha = 1;          // outside: dimmed
    g.save(); g.beginPath(); g.arc(c, c, DISP / 2, 0, 7); g.clip();
    g.fillStyle = '#000'; g.fillRect(0, 0, STAGE, STAGE); g.drawImage(img, x, y, w, h);  // inside: real
    g.restore();
    drawOverlays(g, c, u, true);
  } else {
    const off = renderStage.off || (renderStage.off = Object.assign(document.createElement('canvas'), { width: DISP, height: DISP }));
    renderLcd(off.getContext('2d'), DISP, m);
    g.save(); g.beginPath(); g.arc(c, c, DISP / 2, 0, 7); g.clip(); g.drawImage(off, c - DISP / 2, c - DISP / 2); g.restore();
  }
  g.restore();
  // display outline (not rotated)
  g.strokeStyle = 'rgba(255,255,255,.85)'; g.lineWidth = 2; g.beginPath(); g.arc(c, c, DISP / 2, 0, 7); g.stroke();
  g.strokeStyle = 'rgba(0,0,0,.6)'; g.lineWidth = 6; g.beginPath(); g.arc(c, c, DISP / 2 + 4, 0, 7); g.stroke();
  // brightness preview
  if (lcdState.brightness < 100) { g.fillStyle = `rgba(0,0,0,${(1 - lcdState.brightness / 100) * .75})`; g.beginPath(); g.arc(c, c, DISP / 2, 0, 7); g.fill(); }
}
function mix(a, b, t) { const p = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)); const A = p(a), B = p(b); return `rgb(${A.map((v, i) => Math.round(v + (B[i] - v) * t)).join(',')})`; }
function arcGauge(g, S, cx, cy, r, th, a0, a1, frac, c0, c1, track) {
  g.lineCap = 'round'; g.lineWidth = th;
  g.strokeStyle = track; g.beginPath(); g.arc(cx, cy, r, a0, a1); g.stroke();
  const steps = 40, end = a0 + (a1 - a0) * frac;
  for (let i = 0; i < steps; i++) {
    const s0 = a0 + ((end - a0) * i) / steps, s1 = a0 + ((end - a0) * (i + 1)) / steps;
    g.strokeStyle = mix(c0, c1, i / steps); g.beginPath(); g.arc(cx, cy, r, s0, s1 + 0.01); g.stroke();
  }
}
function valueText(g, S, name, y, color, size = 0.2) {
  const [v, u] = sensorValue(name);
  g.fillStyle = color; g.textAlign = 'center'; g.textBaseline = 'middle';
  g.font = `500 ${S * size}px Barlow, sans-serif`; g.fillText(name === 'Pumpendrehzahl' ? Math.round(v) : v.toFixed(u === '%' ? 0 : 1), S / 2, y);
  g.font = `400 ${S * 0.055}px Barlow, sans-serif`; g.globalAlpha = .7; g.fillText(`${u}  ${name}`, S / 2, y + S * size * 0.62); g.globalAlpha = 1;
}
function renderLcd(g, S, mode = lcdState.mode) {
  g.save();
  const k = S / 480;
  if (mode === 'image') drawImageMode(g, S, lcdImages[lcdState.imageIdx].src);
  else if (mode === 'arc') {
    const p = lcdState.arc, [v, , max] = sensorValue(p.sensor);
    g.fillStyle = p.bg; g.fillRect(0, 0, S, S);
    const r = S / 2 - p.margin * k - p.thickness * k / 2;
    g.strokeStyle = p.border; g.lineWidth = 2 * k; g.beginPath(); g.arc(S / 2, S / 2, S / 2 - p.margin * k / 2, 0, 7); g.stroke();
    const gap = p.gap; arcGauge(g, S, S / 2, S / 2, r, p.thickness * k, Math.PI / 2 + gap, Math.PI / 2 + 2 * Math.PI - gap, Math.min(1, v / max), p.start, p.end, 'rgba(255,255,255,.07)');
    valueText(g, S, p.sensor, S / 2 - 10 * k, p.text);
  } else if (mode === 'doublearc') {
    const p = lcdState.doublearc;
    g.fillStyle = p.bg; g.fillRect(0, 0, S, S);
    const r = S / 2 - p.margin * k - p.thickness * k / 2, [lv, , lm] = sensorValue(p.left), [rv, , rm] = sensorValue(p.right);
    arcGauge(g, S, S / 2, S / 2, r, p.thickness * k, Math.PI / 2 + p.gap, Math.PI * 1.5 - 0.08, Math.min(1, lv / lm), p.lStart, p.lEnd, 'rgba(255,255,255,.07)');
    g.save(); g.translate(S, 0); g.scale(-1, 1);
    arcGauge(g, S, S / 2, S / 2, r, p.thickness * k, Math.PI / 2 + p.gap, Math.PI * 1.5 - 0.08, Math.min(1, rv / rm), p.rStart, p.rEnd, 'rgba(255,255,255,.07)');
    g.restore();
    g.strokeStyle = p.sep; g.lineWidth = 2 * k; g.beginPath(); g.moveTo(S / 2, S * .3); g.lineTo(S / 2, S * .7); g.stroke();
    g.fillStyle = p.text; g.textAlign = 'center'; g.textBaseline = 'middle'; g.font = `500 ${S * .13}px Barlow, sans-serif`;
    g.fillText(lv.toFixed(0), S * .36, S / 2); g.fillText(rv.toFixed(0), S * .64, S / 2);
    g.font = `400 ${S * .045}px Barlow, sans-serif`; g.globalAlpha = .7; g.fillText(p.left.replace('-Temperatur', ''), S * .36, S * .6); g.fillText(p.right.replace('-Temperatur', ''), S * .64, S * .6); g.globalAlpha = 1;
  } else if (mode === 'dots' || mode === 'fill') {
    const p = lcdState[mode], [v, , max] = sensorValue(p.sensor);
    g.fillStyle = p.bg; g.fillRect(0, 0, S, S);
    const frac = Math.min(1, v / max), R = S / 2 - p.margin * k;
    if (mode === 'dots') {
      const n = 36;
      for (let i = 0; i < n; i++) { const a = -Math.PI / 2 + (i / n) * Math.PI * 2; g.fillStyle = i / n <= frac ? mix(p.start, p.end, i / n) : 'rgba(255,255,255,.08)'; g.beginPath(); g.arc(S / 2 + Math.cos(a) * R * .92, S / 2 + Math.sin(a) * R * .92, 9 * k, 0, 7); g.fill(); }
    } else {
      g.save(); g.beginPath(); g.arc(S / 2, S / 2, R, 0, 7); g.clip();
      const top = S / 2 + R - 2 * R * frac, gr = g.createLinearGradient(0, S / 2 + R, 0, S / 2 - R); gr.addColorStop(0, p.start); gr.addColorStop(1, p.end);
      g.fillStyle = gr; g.beginPath(); g.moveTo(0, top);
      for (let x = 0; x <= S; x += 8) g.lineTo(x, top + Math.sin(x / 40 + live.t / 4) * 6 * k);
      g.lineTo(S, S); g.lineTo(0, S); g.fill(); g.restore();
    }
    valueText(g, S, p.sensor, S / 2 - 10 * k, p.text);
  } else if (mode === 'animation') {
    const p = lcdState.animation;
    drawImageMode(g, S, lcdImages[p.gif].src, 1, 0, 0);
    g.fillStyle = 'rgba(0,0,0,.35)'; g.fillRect(0, 0, S, S);
    p.s.filter((x) => x.on).forEach((x, i, arr) => {
      const [v, u] = sensorValue(x.sensor); const y = S / 2 + (i - (arr.length - 1) / 2) * S * .2;
      g.fillStyle = x.color; g.textAlign = 'center'; g.textBaseline = 'middle'; g.font = `500 ${S * .12}px Barlow, sans-serif`; g.fillText(`${v.toFixed(0)}${u === '°C' ? '°' : u === '%' ? '%' : ''}`, S / 2, y);
    });
  } else if (mode === 'liquid') {
    g.fillStyle = '#05070c'; g.fillRect(0, 0, S, S); valueText(g, S, 'Kühlmittel', S / 2 - 10 * k, '#ffffff', .24);
  } else if (mode === 'cpugpu') {
    g.fillStyle = '#05070c'; g.fillRect(0, 0, S, S);
    g.fillStyle = '#fff'; g.textAlign = 'center'; g.textBaseline = 'middle'; g.font = `500 ${S * .15}px Barlow, sans-serif`;
    g.fillText(`${live.cpu.toFixed(0)}°`, S * .33, S / 2); g.fillText(`${live.gpu.toFixed(0)}°`, S * .67, S / 2);
    g.font = `400 ${S * .05}px Barlow, sans-serif`; g.globalAlpha = .7; g.fillText('CPU', S * .33, S * .62); g.fillText('GPU', S * .67, S * .62); g.globalAlpha = 1;
  } else if (mode === 'time') {
    const d = new Date(); g.fillStyle = '#05070c'; g.fillRect(0, 0, S, S);
    g.fillStyle = '#fff'; g.textAlign = 'center'; g.textBaseline = 'middle'; g.font = `300 ${S * .22}px Barlow, sans-serif`;
    g.fillText(d.toLocaleTimeString('de-DE', { hour: '2-digit', minute: '2-digit' }), S / 2, S / 2);
    g.font = `400 ${S * .055}px Barlow, sans-serif`; g.globalAlpha = .7; g.fillText(d.toLocaleDateString('de-DE', { weekday: 'long', day: 'numeric', month: 'long' }), S / 2, S * .64); g.globalAlpha = 1;
  }
  g.restore();
}

/* page ------------------------------------------------------------------ */
const TB = (() => {
  const i = (d) => `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
  return {
    minus: i('<path d="M5 12h14"/>'), plus: i('<path d="M12 5v14M5 12h14"/>'),
    contain: i('<rect x="3" y="5" width="18" height="14" rx="2"/><rect x="7" y="8" width="10" height="8" rx="1"/>'),
    cover: i('<path d="M4 9V5h4M20 9V5h-4M4 15v4h4M20 15v4h-4"/>'),
    center: i('<circle cx="12" cy="12" r="3"/><path d="M12 2v4M12 18v4M2 12h4M18 12h4"/>'),
    rotate: i('<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 4v7h-7"/>'),
    sun: i('<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>')
  };
})();

let lcdRaf = 0;
function renderLcdPage(ctx) {
  const fromHub = ctx === 'hub';
  const d = dev('hub'), m = lcdState.mode;
  const editImg = m === 'image';
  const headHtml = fromHub ? head(d) : `<div class="dev-head"><h1>LCD</h1><div class="meta"><label style="display:flex;gap:8px;align-items:center">Display ${ui.select(['H170i LCD (System Hub)', 'XD5 Elite LCD'], 'H170i LCD (System Hub)', 'Display')}</label></div></div>`;
  mount(`lcd-${ctx}-${m}`, `
    ${headHtml}
    <div class="lcd-stage">
      <div class="lcd-frame square ${editImg ? 'editable' : ''}" data-lcd-frame>
        <canvas width="${STAGE}" height="${STAGE}" data-lcd aria-label="Live-Vorschau des LCD"></canvas><div class="guide"></div>
      </div>
      <span class="lcd-live"><i></i>Live-Vorschau · der Kreis ist das Display (480 × 480)</span>
      <div class="img-tools" ${editImg ? "" : "aria-hidden=\"true\" inert style=\"visibility:hidden\""}><div class="zoom-bar"><span>−</span><input type="range" min="${ZMIN}" max="${ZMAX}" step="0.01" value="${lcdState.zoom}" data-zoom aria-label="Zoom"><span>+</span><output data-zoom-out data-manual="1" style="width:44px;text-align:right">${Math.round(lcdState.zoom * 100)} %</output></div>
      <div class="hero-actions"><button class="btn small" data-fit="contain">Einpassen</button><button class="btn small" data-fit="cover">Füllen</button><button class="btn small" data-fit="center">Zentrieren</button></div>
      <span class="hint">Ziehen verschiebt, Mausrad vergrößert und verkleinert.</span></div>
      <div class="mode-strip" role="group" aria-label="Modus">
        ${LCD_MODES.map((x) => `<button class="mode-tile" data-mode="${x.id}" aria-pressed="${x.id === m}"><canvas width="128" height="128" data-mini="${x.id}"></canvas>${x.label}</button>`).join('')}
      </div>
    </div>
    ${ui.side(lcdCard(m))}`, 'lcd-page1');

  // mini previews
  $$('[data-mini]').forEach((c) => renderLcd(c.getContext('2d'), c.width, c.dataset.mini));
  $$('[data-mode]').forEach((b) => b.addEventListener('click', () => { lcdState.mode = b.dataset.mode; renderLcdPage(ctx); renderNav(); }));

  // live loop
  const cv = $('[data-lcd]'), g = cv.getContext('2d');
  cancelAnimationFrame(lcdRaf);
  const loop = () => { if (!document.body.contains(cv)) return; renderStage(g); lcdRaf = requestAnimationFrame(loop); };
  loop();

  bindLcdCard(ctx);
  if (editImg) bindPanZoom();
  $('[data-rotate]')?.addEventListener('click', () => { lcdState.rotation = (lcdState.rotation + 1) % 4; $('[data-rot-val]').textContent = `${lcdState.rotation * 90}°`; });
  $('[data-bright]')?.addEventListener('click', () => {
    const steps = [100, 66, 33, 0]; lcdState.brightness = steps[(steps.indexOf(lcdState.brightness) + 1) % steps.length];
    $('[data-bright-val]').textContent = lcdState.brightness ? `${lcdState.brightness} %` : 'Aus';
  });
}

const ZMIN = 0.2, ZMAX = 4;
function bindPanZoom() {
  const frame = $('[data-lcd-frame]'), zoom = $('[data-zoom]'), out = $('[data-zoom-out]');
  const setZoom = (z, cx = 0, cy = 0) => {
    const nz = Math.max(ZMIN, Math.min(ZMAX, z));
    // keep the point under the cursor in place
    lcdState.ox = cx - ((cx - lcdState.ox) * nz) / lcdState.zoom;
    lcdState.oy = cy - ((cy - lcdState.oy) * nz) / lcdState.zoom;
    lcdState.zoom = nz; clampPan();
    zoom.value = nz; zoom.dispatchEvent(new Event('input')); out.textContent = `${Math.round(nz * 100)} %`;
  };
  // keep at least part of the image on the display, but allow free placement when zoomed out
  const clampPan = () => {
    const img = lcdImages[lcdState.imageIdx].src, s = baseScale(img, 480) * lcdState.zoom;
    const mx = Math.abs(img.width * s - 480) / 2 + 120, my = Math.abs(img.height * s - 480) / 2 + 120;
    lcdState.ox = Math.max(-mx, Math.min(mx, lcdState.ox)); lcdState.oy = Math.max(-my, Math.min(my, lcdState.oy));
  };
  zoom.addEventListener('input', () => { if (+zoom.value !== lcdState.zoom) { lcdState.zoom = +zoom.value; clampPan(); out.textContent = `${Math.round(lcdState.zoom * 100)} %`; } });
  let drag = null;
  const toDisplay = (e) => { // pointer → display units relative to centre, rotation undone
    const r = frame.getBoundingClientRect(), f = (480 / DISP) * (STAGE / r.width);
    let x = (e.clientX - r.left - r.width / 2) * f, y = (e.clientY - r.top - r.height / 2) * f;
    for (let k = 0; k < lcdState.rotation; k++) [x, y] = [y, -x];
    return [x, y];
  };
  const hitOverlay = ([x, y]) => {
    const g = $('[data-lcd]').getContext('2d');
    for (let i = lcdState.overlays.length - 1; i >= 0; i--) {
      const o = lcdState.overlays[i], b = overlayBox(o, g, 1);
      if (Math.abs(x - o.x) <= b.w / 2 && y >= o.y - o.size * 0.55 && y <= o.y - o.size * 0.55 + b.h) return i;
    }
    return -1;
  };
  // resize handle of the selected overlay (bottom-right corner of its box)
  const hitHandle = ([x, y]) => {
    if (!lcdState.ovEditing) return false;
    const o = lcdState.overlays[lcdState.ovSel]; if (!o) return false;
    const b = overlayBox(o, $('[data-lcd]').getContext('2d'), 1);
    const hx = o.x + b.w / 2, hy = o.y - o.size * 0.55 + b.h, tol = 16 * (480 / DISP);
    return Math.abs(x - hx) <= tol && Math.abs(y - hy) <= tol;
  };
  const syncSize = () => {
    const r = $('.ov-edit input[type=range]'); const o = lcdState.overlays[lcdState.ovSel];
    if (r && o) { r.value = o.size; r.dispatchEvent(new Event('input')); }
  };
  frame.addEventListener('pointerdown', (e) => {
    const p = toDisplay(e), hit = hitOverlay(p);
    if (hitHandle(p)) {
      const o = lcdState.overlays[lcdState.ovSel];
      drag = { resize: o, s0: o.size, d0: Math.max(8, Math.hypot(p[0] - o.x, p[1] - o.y)) };
      frame.classList.add('dragging'); frame.setPointerCapture(e.pointerId); return;
    }
    if (hit >= 0) {
      const o = lcdState.overlays[hit];
      drag = { overlay: o, px: p[0], py: p[1], x0: o.x, y0: o.y };
      if (lcdState.ovSel !== hit || !lcdState.ovEditing) { lcdState.ovSel = hit; lcdState.ovEditing = true; refreshOverlayCard(); }
    } else drag = { x: e.clientX, y: e.clientY, ox: lcdState.ox, oy: lcdState.oy };
    frame.classList.add('dragging'); frame.setPointerCapture(e.pointerId);
  });
  frame.addEventListener('pointermove', (e) => {
    if (!drag) return;
    if (drag.resize) {
      const [x, y] = toDisplay(e), o = drag.resize;
      o.size = Math.round(Math.max(16, Math.min(200, drag.s0 * (Math.hypot(x - o.x, y - o.y) / drag.d0))));
      syncSize(); return;
    }
    if (drag.overlay) {
      const [x, y] = toDisplay(e);
      drag.overlay.x = Math.round(Math.max(-240, Math.min(240, drag.x0 + x - drag.px)));
      drag.overlay.y = Math.round(Math.max(-240, Math.min(240, drag.y0 + y - drag.py)));
      return;
    }
    const f = (480 / DISP) * (STAGE / frame.getBoundingClientRect().width);
    // undo display rotation so dragging follows the pointer
    let dx = (e.clientX - drag.x) * f, dy = (e.clientY - drag.y) * f;
    for (let r = 0; r < lcdState.rotation; r++) [dx, dy] = [dy, -dx];
    lcdState.ox = drag.ox + dx; lcdState.oy = drag.oy + dy; clampPan();
  });
  const end = () => { drag = null; frame.classList.remove('dragging'); };
  frame.addEventListener('pointerup', end); frame.addEventListener('pointercancel', end);
  frame.addEventListener('wheel', (e) => {
    e.preventDefault();
    // wheel over an overlay resizes that overlay instead of zooming the image
    const ph = toDisplay(e), oh = hitOverlay(ph);
    if (oh >= 0) {
      const o = lcdState.overlays[oh];
      if (lcdState.ovSel !== oh || !lcdState.ovEditing) { lcdState.ovSel = oh; lcdState.ovEditing = true; refreshOverlayCard(); }
      o.size = Math.round(Math.max(16, Math.min(200, o.size * (e.deltaY < 0 ? 1.06 : 1 / 1.06))));
      syncSize(); return;
    }
    const r = frame.getBoundingClientRect(), f = (480 / DISP) * (STAGE / r.width);
    let cx = (e.clientX - r.left - r.width / 2) * f, cy = (e.clientY - r.top - r.height / 2) * f;
    for (let k = 0; k < lcdState.rotation; k++) [cx, cy] = [cy, -cx];
    setZoom(lcdState.zoom * (e.deltaY < 0 ? 1.08 : 1 / 1.08), cx, cy);
  }, { passive: false });
  $$('[data-fit]').forEach((b) => b.addEventListener('click', () => {
    const img = lcdImages[lcdState.imageIdx].src;
    if (b.dataset.fit === 'center') { lcdState.ox = 0; lcdState.oy = 0; return; }
    lcdState.ox = 0; lcdState.oy = 0;
    setZoom(b.dataset.fit === 'contain' ? containZoom(img) : 1);
  }));
  $$('[data-zstep]').forEach((b) => b.addEventListener('click', () => setZoom(lcdState.zoom * (+b.dataset.zstep > 0 ? 1.15 : 1 / 1.15))));
}

const OV_TYPES = { sensor: 'Messwert', time: 'Uhrzeit', date: 'Datum', text: 'Text' };
function overlayCardHtml() {
  const list = lcdState.overlays, sel = list[lcdState.ovSel];
  const name = (o) => (o.type === 'sensor' ? o.sensor : o.type === 'text' ? `„${o.text || 'Text'}“` : OV_TYPES[o.type]);
  return `
    <div class="group-label">Einblendungen</div>
    <div class="ov-add">${Object.entries(OV_TYPES).map(([k, v]) => `<button class="btn small" data-ov-add="${k}" title="${v} hinzufügen">+ ${v}</button>`).join('')}</div>
    ${list.length ? `<div class="ov-list">${list.map((o, i) => `<button class="ov-item" data-ov="${i}" aria-pressed="${i === lcdState.ovSel && lcdState.ovEditing}">
      <span class="swatch" style="background:${o.color};border-radius:50%"></span><span>${esc(name(o))}</span><span class="hint">${OV_TYPES[o.type]}</span></button>`).join('')}</div>`
      : '<p class="small">Noch nichts eingeblendet. Werte, Uhrzeit oder Text lassen sich frei auf dem Bild platzieren.</p>'}
    ${sel && lcdState.ovEditing ? `<div class="ov-edit">
      ${sel.type === 'sensor' ? `<div class="field-row">Wert ${ui.select(SENSORS.slice(0, 7), sel.sensor, 'Messwert', '', 'data-ov-sensor')}</div>
        <div class="field-row">Beschriftung zeigen <span data-ov-flag="label">${ui.toggle(!!sel.label, 'Beschriftung', '')}</span></div>` : ''}
      ${sel.type === 'time' ? `<div class="field-row">Format <span class="seg" data-ov-h12>${[['24', '24 h'], ['12', '12 h']].map(([v, t]) => `<button data-v="${v}" aria-pressed="${(sel.hour12 ? '12' : '24') === v}">${t}</button>`).join('')}</span></div>
        <div class="field-row">Sekunden <span data-ov-flag="seconds">${ui.toggle(!!sel.seconds, 'Sekunden', '')}</span></div>
        ${sel.hour12 ? `<div class="field-row">AM/PM ausblenden <span data-ov-flag="hideAmPm">${ui.toggle(!!sel.hideAmPm, 'AM/PM ausblenden', '')}</span></div>` : ''}` : ''}
      ${sel.type === 'date' ? `<div class="field-row">Format ${ui.select(Object.entries(DATE_FORMATS).map(([k, [l]]) => [k, l]), sel.dateFmt || 'dmy', 'Datumsformat', '', 'data-ov-datefmt')}</div>` : ''}
      ${sel.type === 'text' ? `<div class="field-row">Text <input class="num" style="width:150px;text-align:left;padding:4px 8px" data-ov-text value="${esc(sel.text || '')}" maxlength="40"></div>` : ''}
      <div class="field-row">Farbe ${ui.color(sel.color, 'Farbe der Einblendung')}</div>
      <div class="field-row">Größe ${ui.slider(16, 200, sel.size, 'Schriftgröße')}</div>
      <div class="actions"><button class="btn small" data-ov-center>Mittig ausrichten</button><button class="btn small" data-ov-del style="color:var(--hot)">Entfernen</button></div>
      <p class="small">Auf dem Display direkt ziehen zum Verschieben.</p>
    </div>` : ''}`;
}
function refreshOverlayCard() {
  const box = $('[data-ov-card]'); if (!box) return;
  box.innerHTML = overlayCardHtml();
  // re-run the shared binders for the new controls inside the box
  $$('input[type=range]', box).forEach((r) => { const upd = () => { r.style.setProperty('--p', `${((r.value - r.min) / (r.max - r.min)) * 100}%`); r.parentElement.querySelector('output').textContent = r.value; }; upd(); r.addEventListener('input', upd); });
  $$('.cpick input', box).forEach((c) => { c.parentElement.style.background = c.value; c.addEventListener('input', () => (c.parentElement.style.background = c.value)); });
  bindOverlayCard();
}
function bindOverlayCard() {
  const box = $('[data-ov-card]'); if (!box) return;
  const sel = () => lcdState.overlays[lcdState.ovSel];
  $$('[data-ov-add]', box).forEach((b) => b.addEventListener('click', () => {
    const t = b.dataset.ovAdd;
    lcdState.overlays.push({ type: t, sensor: 'Kühlmittel', text: t === 'text' ? 'Hallo' : undefined, x: 0, y: 0, size: t === 'sensor' ? 80 : 48, color: '#ffffff', label: t === 'sensor' });
    lcdState.ovSel = lcdState.overlays.length - 1; lcdState.ovEditing = true; refreshOverlayCard();
  }));
  $$('[data-ov]', box).forEach((b) => b.addEventListener('click', () => {
    const i = +b.dataset.ov; lcdState.ovEditing = !(lcdState.ovEditing && lcdState.ovSel === i); lcdState.ovSel = i; refreshOverlayCard();
  }));
  $('[data-ov-sensor]', box)?.addEventListener('change', (e) => { sel().sensor = e.target.value; refreshOverlayCard(); });
  $$('[data-ov-flag]', box).forEach((w) => w.querySelector('input').addEventListener('change', (e) => { sel()[w.dataset.ovFlag] = e.target.checked; if (w.dataset.ovFlag !== 'label') refreshOverlayCard(); }));
  $$('[data-ov-h12] button', box).forEach((b) => b.addEventListener('click', () => { sel().hour12 = b.dataset.v === '12'; refreshOverlayCard(); }));
  $('[data-ov-datefmt]', box)?.addEventListener('change', (e) => (sel().dateFmt = e.target.value));
  $('[data-ov-text]', box)?.addEventListener('input', (e) => (sel().text = e.target.value));
  $('[data-ov-text]', box)?.addEventListener('change', () => refreshOverlayCard());
  $('.ov-edit .cpick input', box)?.addEventListener('input', (e) => (sel().color = e.target.value));
  $('.ov-edit input[type=range]', box)?.addEventListener('input', (e) => (sel().size = +e.target.value));
  $('[data-ov-center]', box)?.addEventListener('click', () => (sel().x = 0));
  $('[data-ov-del]', box)?.addEventListener('click', () => { lcdState.overlays.splice(lcdState.ovSel, 1); lcdState.ovSel = 0; lcdState.ovEditing = false; refreshOverlayCard(); });
}

function lcdCard(m) {
  const common = `
    <div class="group-label">Display</div>
    <div class="field-row">Drehung ${ui.seg([['0', '0°'], ['1', '90°'], ['2', '180°'], ['3', '270°']], String(lcdState.rotation), 'Drehung')}</div>
    <div class="field-row">Helligkeit ${ui.seg([['0', 'Aus'], ['33', '33'], ['66', '66'], ['100', '100']], String(lcdState.brightness), 'Helligkeit')}</div>`;
  const colorRow = (pairs) => `<div class="swatches" style="justify-content:space-between">${pairs.map(([k, label, val]) => `<span class="sw-col">${ui.color(val, label)}<span>${label}</span></span>`).join('')}</div>`;
  const sensorSel = (key, val) => `<div class="field-row">Sensor ${ui.select(SENSORS, val, 'Sensor', 'Sensor gewählt', `data-lcd-key="${key}"`)}</div>`;
  if (m === 'image') return `
    <h3>Bild / GIF</h3>
    <div class="thumbs">
      ${lcdImages.map((im, i) => `<button aria-pressed="${i === lcdState.imageIdx}" data-img="${i}" title="${esc(im.name)}" style="background-image:url(${im.src.toDataURL('image/jpeg', .5)})"></button>`).join('')}
      <label class="add" title="Bild hochladen" style="cursor:pointer;border-radius:6px;aspect-ratio:1;display:grid;place-items:center">+<input type="file" accept="image/*" data-upload hidden></label>
    </div>
    <p class="small">JPG, PNG, WEBP, BMP oder GIF bis 5 MB. PNG wird automatisch umgewandelt.</p>
    <div data-ov-card>${overlayCardHtml()}</div>
    ${common}
    <div class="actions"><button class="btn primary" data-lcd-apply>Auf Display übertragen</button></div>`;
  if (m === 'arc') { const p = lcdState.arc; return `
    <h3>Bogen</h3>${sensorSel('arc.sensor', p.sensor)}
    <div class="group-label">Farben</div>${colorRow([['bg', 'Hinterg.', p.bg], ['border', 'Rahmen', p.border], ['start', 'Start', p.start], ['end', 'Ende', p.end], ['text', 'Text', p.text]].map((x) => [x[0], x[1], x[2]]))}
    <div class="group-label">Form</div>
    <div class="field-row">Abstand ${ui.slider(10, 50, p.margin, 'Abstand')}</div>
    <div class="field-row">Dicke ${ui.slider(10, 50, p.thickness, 'Dicke')}</div>
    <div class="field-row">Lücke unten ${ui.slider(0, 1.2, p.gap, 'Lücke', '', 0.05)}</div>
    ${common}<div class="actions"><button class="btn primary" data-lcd-apply>Speichern</button></div>`; }
  if (m === 'doublearc') { const p = lcdState.doublearc; return `
    <h3>Doppelbogen</h3>
    <div class="tabs" role="tablist"><button role="tab" data-tab="l" aria-selected="true">Links</button><button role="tab" data-tab="r" aria-selected="false">Rechts</button><button role="tab" data-tab="f" aria-selected="false">Form</button></div>
    <div data-panel="l"><div style="display:grid;gap:10px">${sensorSel('doublearc.left', p.left)}${colorRow([['lStart', 'Start', p.lStart], ['lEnd', 'Ende', p.lEnd], ['text', 'Text', p.text]])}</div></div>
    <div data-panel="r" hidden><div style="display:grid;gap:10px">${sensorSel('doublearc.right', p.right)}${colorRow([['rStart', 'Start', p.rStart], ['rEnd', 'Ende', p.rEnd], ['text', 'Text', p.text]])}</div></div>
    <div data-panel="f" hidden><div style="display:grid;gap:10px">
      <div class="field-row">Abstand ${ui.slider(10, 50, p.margin, 'Abstand')}</div><div class="field-row">Dicke ${ui.slider(10, 50, p.thickness, 'Dicke')}</div>
      ${colorRow([['bg', 'Hinterg.', p.bg], ['sep', 'Trenner', p.sep]])}</div></div>
    ${common}<div class="actions"><button class="btn primary" data-lcd-apply>Speichern</button></div>`; }
  if (m === 'dots' || m === 'fill') { const p = lcdState[m]; return `
    <h3>${m === 'dots' ? 'Punkte' : 'Füllung'}</h3>${sensorSel(`${m}.sensor`, p.sensor)}
    <div class="group-label">Farben</div>${colorRow([['bg', 'Hinterg.', p.bg], ['start', 'Start', p.start], ['end', 'Ende', p.end], ['text', 'Text', p.text]])}
    <div class="field-row">Abstand ${ui.slider(10, 50, p.margin, 'Abstand')}</div>
    ${common}<div class="actions"><button class="btn primary" data-lcd-apply>Speichern</button></div>`; }
  if (m === 'animation') { const p = lcdState.animation; return `
    <h3>Animation</h3>
    <div class="group-label">Hintergrund (GIF)</div>
    <div class="thumbs">${lcdImages.map((im, i) => `<button aria-pressed="${i === p.gif}" data-gif="${i}" title="${esc(im.name)}" style="background-image:url(${im.src.toDataURL('image/jpeg', .5)})"></button>`).join('')}</div>
    ${p.s.map((x, i) => `<details ${i === 0 ? 'open' : ''}><summary>Wert ${i + 1}: ${esc(x.sensor)}</summary><div>
      <div class="field-row">Anzeigen ${ui.toggle(x.on, `Wert ${i + 1} anzeigen`)}</div>
      <div class="field-row">Sensor ${ui.select(SENSORS.slice(0, 7), x.sensor, 'Sensor', 'Sensor gewählt', `data-anim="${i}"`)}</div>
      <div class="field-row">Textfarbe ${ui.color(x.color, 'Textfarbe')}</div></div></details>`).join('')}
    <details><summary>Leistung</summary><div>
      <div class="field-row">CPU-Threads ${ui.slider(1, 16, p.workers, 'Threads')}</div>
      <div class="field-row">Bildverzögerung ${ui.slider(0, 100, p.delay, 'Verzögerung', ' ms')}</div></div></details>
    ${common}<div class="actions"><button class="btn primary" data-lcd-apply>Speichern</button></div>`; }
  return `<h3>${LCD_MODES.find((x) => x.id === m).label}</h3><p>Dieser Modus wird vom Gerät selbst gezeichnet und hat keine weiteren Einstellungen.</p>${common}`;
}

function bindLcdCard(ctx) {
  const side = $('#main .side');
  bindOverlayCard();
  $$('.seg', side).forEach((s, i) => s.addEventListener('segchange', (e) => {
    const label = s.getAttribute('aria-label');
    if (label === 'Drehung') lcdState.rotation = +e.detail;
    if (label === 'Helligkeit') lcdState.brightness = +e.detail;
  }));
  $$('[data-img]').forEach((b) => b.addEventListener('click', () => { lcdState.imageIdx = +b.dataset.img; lcdState.zoom = 1; lcdState.ox = 0; lcdState.oy = 0; renderLcdPage(ctx); }));
  $$('[data-gif]').forEach((b) => b.addEventListener('click', () => { lcdState.animation.gif = +b.dataset.gif; renderLcdPage(ctx); }));
  $('[data-upload]')?.addEventListener('change', (e) => {
    const file = e.target.files[0]; if (!file) return;
    const img = new Image(); img.onload = () => { lcdImages.push({ name: file.name, src: img }); lcdState.imageIdx = lcdImages.length - 1; lcdState.zoom = 1; lcdState.ox = 0; lcdState.oy = 0; renderLcdPage(ctx); toast(`„${file.name}“ geladen – jetzt zurechtrücken`); };
    img.src = URL.createObjectURL(file);
  });
  $('[data-lcd-apply]')?.addEventListener('click', () => toast(lcdState.mode === 'image' ? 'Bild auf 480 × 480 zugeschnitten und übertragen' : 'LCD-Profil gespeichert'));
  // sensor selects
  $$('[data-lcd-key]').forEach((s) => s.addEventListener('change', () => { const [a, b] = s.dataset.lcdKey.split('.'); lcdState[a][b] = s.value; }));
  $$('[data-anim]').forEach((s) => s.addEventListener('change', () => { lcdState.animation.s[+s.dataset.anim].sensor = s.value; }));
  // color pickers → map by label to state of current mode
  const map = { 'Hinterg.': 'bg', Rahmen: 'border', Trenner: 'sep', Start: 'start', Ende: 'end', Text: 'text' };
  $$('.sw-col', side).forEach((col) => {
    const input = col.querySelector('input'), label = col.querySelector('span:last-child').textContent;
    input.addEventListener('input', () => {
      const m = lcdState.mode, p = lcdState[m]; if (!p || typeof p !== 'object') return;
      let key = map[label];
      if (m === 'doublearc' && (label === 'Start' || label === 'Ende')) {
        const pane = col.closest('[data-panel]').dataset.panel; key = (pane === 'l' ? 'l' : 'r') + (label === 'Start' ? 'Start' : 'End');
      }
      if (key) p[key] = input.value;
    });
  });
  // sliders
  $$('.field-row', side).forEach((row) => {
    const r = row.querySelector('input[type=range]'); if (!r) return;
    const label = r.getAttribute('aria-label'), m = lcdState.mode;
    const key = { Abstand: 'margin', Dicke: 'thickness', 'Lücke': 'gap', Threads: 'workers', 'Verzögerung': 'delay' }[label];
    r.addEventListener('input', () => { if (key && lcdState[m]) lcdState[m][key] = +r.value; });
  });
  // animation toggles
  $$('details .toggle input', side).forEach((t, i) => t.addEventListener('change', () => { if (lcdState.animation.s[i]) lcdState.animation.s[i].on = t.checked; }));
}
