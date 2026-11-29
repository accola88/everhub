// K100 (wired, ISO layouts): the line drawing static/ui/img/k100.svg (docs/modern-ui/design/K100.svg) instead of the
// generic keyboard drawing. The drawing's keys are matched to the backend layout by row and order:
//   - drawing: outer frame + inner cap per key, grouped in rows by their top edge; the ISO Enter is a path,
//   - backend: per layout row the keys sorted by id (left to right), LEDs (colour-only entries) apart.
// Every row must match exactly; otherwise (e.g. ANSI layouts, other models) null is returned and the generic
// drawing is used. Keys stay [data-key] elements with the colour in --kc, so selection, effect preview and key
// assignment work as with the generic drawing. Caps are filled with the LED colour, labels sit in the cap.
// The logo LED gets a neutral placeholder (no brand logo); the light bar segments run along the top edge,
// the side LEDs left and right of the case.
import { esc } from '../core.js';
import { rgbToHex } from '../api.js';

let drawing = null;
const loadDrawing = () => (drawing ??= fetch('/static/ui/img/k100.svg').then((r) => (r.ok ? r.text() : null)).catch(() => null));

const lname = (k) => (k?.keyName || '').trim().toLowerCase();
const isLed = (k) => k?.onlyColor && (!k.keyName || /^\d+$/.test(k.keyName.trim()));
const isWheel = (n) => /^(wh|rad|w)\s*[+-]$/.test(n);
const isEnter = (k) => /^(enter|ent|invio)$/.test(lname(k));
const VIEW = { x: 40, y: 220, w: 1968, h: 728 };

/* geometry of the drawing, read once by rendering it off screen (getBBox) */
let geoP = null;
function drawingGeo(text) {
  return (geoP ??= new Promise((resolve) => {
    const box = document.createElement('div');
    box.style.cssText = 'position:fixed;left:-30000px;top:0;width:2048px;height:1143px;visibility:hidden;pointer-events:none';
    box.innerHTML = text.replace(/^<!--[\s\S]*?-->\s*/, '');
    document.body.appendChild(box);
    try {
      const svg = box.querySelector('svg');
      const bb = (el) => { const b = el.getBBox(); return { x: b.x, y: b.y, w: b.width, h: b.height }; };
      const inside = (a, b) => a !== b && a.x >= b.x - 0.5 && a.y >= b.y - 0.5 && a.x + a.w <= b.x + b.w + 0.5 && a.y + a.h <= b.y + b.h + 0.5;
      const keys = [];
      for (const id of ['Makrotasten', 'Funktionstasten', 'Haupttasten', 'Navigation', 'Ziffernblock']) {
        const g = svg.querySelector(`#${id}`);
        if (!g) return resolve(null);
        const rects = [...g.querySelectorAll('rect')].map((r) => ({ ...bb(r), rx: +r.getAttribute('rx') || 0 }));
        rects.filter((r) => !rects.some((o) => inside(r, o))).forEach((o) => keys.push({ o, cap: rects.find((r) => inside(r, o)) || null, block: id }));
        const paths = [...g.querySelectorAll('path')];
        // the ISO Enter: outer and inner outline as paths
        if (paths.length === 2) {
          const [a, b] = paths.map(bb).sort((p, q) => q.w * q.h - p.w * p.h);
          keys.push({ o: a, cap: b, iso: paths.map((p) => p.getAttribute('d')), block: id });
        }
      }
      const ctl = (sel) => { const el = svg.querySelector(sel); return el ? bb(el) : null; };
      const wheelRect = [...svg.querySelectorAll('#Bedienelemente rect')].find((r) => !r.id && !r.getAttribute('fill'));
      const geo = {
        keys,
        buttons: ['#linker-knopf', '#mittlerer-knopf', '#rechter-knopf'].map(ctl),
        dial: (() => { const c = [...svg.querySelectorAll('#Bedienelemente circle')].map((x) => +x.getAttribute('r')).sort((p, q) => p - q); const k = svg.querySelector('#Bedienelemente circle'); return k ? { cx: +k.getAttribute('cx'), cy: +k.getAttribute('cy'), r: c } : null; })(),
        wheel: wheelRect ? bb(wheelRect) : null,
        defs: svg.querySelector('defs')?.outerHTML || '',
        // case and the fixed parts of the top zone are drawn as they are (no pointer events); the outlines that take
        // the LED colour (three buttons, the dial ring) are drawn by the keys instead
        deco: (() => {
          const ctlG = svg.querySelector('#Bedienelemente')?.cloneNode(true);
          if (ctlG) {
            ctlG.querySelectorAll('#linker-knopf, #mittlerer-knopf, #rechter-knopf').forEach((e) => e.remove());
            const radii = [...ctlG.querySelectorAll('circle')].map((c) => +c.getAttribute('r')).sort((p, q) => p - q);
            ctlG.querySelectorAll('circle').forEach((c) => { if (+c.getAttribute('r') === radii[1] || +c.getAttribute('r') === radii[2]) c.remove(); });
          }
          return (svg.querySelector('#Gehäuse')?.outerHTML || '') + (ctlG?.outerHTML || '');
        })(),
        stroke: svg.querySelector('g[stroke]')?.getAttribute('stroke') || '#f0f0ee'
      };
      geo.ansiKeys = ansiKeys(keys);
      resolve(geo.dial && geo.wheel && geo.buttons.every(Boolean) ? geo : null);
    } catch (e) { console.warn('k100 drawing', e); resolve(null); } finally { box.remove(); }
  }));
}

/* the ANSI (US) variant of the ISO drawing, built from its own shapes and spacing:
   Tab row: a 1.5u "\" where the top of the ISO Enter was; Caps row: the key before Enter ("#") gives way to a
   flat 2.25u Enter up to the same right edge; Shift row: left Shift widened over the "<" key */
function ansiKeys(keys) {
  const main = keys.filter((d) => d.block === 'Haupttasten' && !d.iso);
  const iso = keys.find((d) => d.iso);
  if (!iso || main.length < 50) return null;
  const tops = [];
  main.map((d) => d.o.y).sort((a, b) => a - b).forEach((y) => { if (!tops.length || y - tops.at(-1) > 30) tops.push(y); });
  if (tops.length !== 5) return null;
  const row = (i) => main.filter((d) => Math.abs(d.o.y - tops[i]) < 30).sort((a, b) => a.o.x - b.o.x);
  const tab = row(1), caps = row(2), shift = row(3);
  const ref = tab[1];                                          // a regular 1u key: height, corner radii, cap insets
  const gap = tab[2].o.x - (tab[1].o.x + tab[1].o.w);
  const inset = { x: ref.cap.x - ref.o.x, y: ref.cap.y - ref.o.y, w: ref.o.w - ref.cap.w, h: ref.o.h - ref.cap.h };
  const right = iso.o.x + iso.o.w;                             // the right edge of the typing block
  const make = (x0, x1, y) => { const o = { x: x0, y, w: x1 - x0, h: ref.o.h }; return { o, cap: { x: o.x + inset.x, y: o.y + inset.y, w: o.w - inset.w, h: o.h - inset.h }, block: 'Haupttasten' }; };
  const lastTab = tab.at(-1), hash = caps.at(-1), lt = shift[1], lshift = shift[0];
  const backslash = make(lastTab.o.x + lastTab.o.w + gap, right, lastTab.o.y);
  const beforeEnter = caps.at(-2);
  const enter = make(beforeEnter.o.x + beforeEnter.o.w + gap, right, beforeEnter.o.y);
  const wideShift = make(lshift.o.x, lt.o.x + lt.o.w, lshift.o.y);
  const drop = new Set([iso, hash, lt, lshift]);
  return [...keys.filter((d) => !drop.has(d)), backslash, enter, wideShift];
}

/* drawing keys and backend keys row by row; null when they do not match exactly. The ISO drawing is tried first,
   then its ANSI variant. */
function match(geo, uids, keyOf) {
  return matchKeys({ ...geo }, uids, keyOf) || (geo.ansiKeys ? matchKeys({ ...geo, keys: geo.ansiKeys }, uids, keyOf) : null);
}
function matchKeys(geo, uids, keyOf) {
  const data = uids.map((uid) => { const [row, id] = uid.split(':').map(Number); return { uid, row, id, k: keyOf(uid) }; });
  const keys = data.filter((x) => !isLed(x.k)), leds = data.filter((x) => isLed(x.k));
  const topRow = keys.find((x) => lname(x.k) === 'logo')?.row;
  if (topRow === undefined) return null;
  const byRow = new Map();
  keys.filter((x) => x.row > topRow).forEach((x) => byRow.set(x.row, [...(byRow.get(x.row) || []), x]));
  const dataRows = [...byRow.keys()].sort((a, b) => a - b).map((r) => byRow.get(r).sort((a, b) => a.id - b.id));
  // drawing rows by the top edge of the keys
  const tops = [];
  geo.keys.filter((d) => d.block !== 'Makrotasten').map((d) => d.o.y).sort((a, b) => a - b).forEach((y) => { if (!tops.length || y - tops.at(-1) > 30) tops.push(y); });
  if (tops.length !== dataRows.length) return null;
  const rowOf = (d) => tops.reduce((best, y, i) => (Math.abs(d.o.y - y) < Math.abs(d.o.y - tops[best]) ? i : best), 0);
  const drawRows = tops.map(() => []);
  geo.keys.forEach((d) => drawRows[rowOf(d)].push(d));
  const out = new Map();
  // ISO Enter (a path) takes the first Enter of the typing block, which the backend lists in the row it ends in
  const iso = geo.keys.find((d) => d.iso);
  if (iso) {
    const r = rowOf(iso);
    const cand = [r, r + 1].map((i) => dataRows[i]?.find((x) => isEnter(x.k))).find(Boolean);
    if (!cand) return null;
    out.set(cand.uid, iso);
    drawRows[r] = drawRows[r].filter((d) => d !== iso);
    dataRows.forEach((row, i) => { dataRows[i] = row.filter((x) => x !== cand); });
  }
  for (let i = 0; i < tops.length; i++) {
    const dr = drawRows[i].sort((a, b) => a.o.x - b.o.x), da = dataRows[i];
    if (dr.length !== da.length) return null;
    da.forEach((x, j) => out.set(x.uid, dr[j]));
  }
  // top zone in layout order: button, dial, button, logo, button, wheel up, wheel down. The names differ per
  // language (DIAL / Roue, WH + / Média+ ...), so English names are only a hint and the order decides.
  const top = keys.filter((x) => x.row === topRow).sort((a, b) => a.id - b.id);
  const logo = top.find((x) => lname(x.k) === 'logo');
  const rest = top.filter((x) => x !== logo);
  let dial = rest.find((x) => lname(x.k) === 'dial');
  let wheel = rest.filter((x) => isWheel(lname(x.k)));
  if (!dial && rest.length === 6) dial = rest[1];
  if (!wheel.length && rest.length === 6) wheel = rest.slice(4);
  const btns = rest.filter((x) => x !== dial && !wheel.includes(x));
  if (btns.length !== geo.buttons.length) return null;
  // LEDs: light bar (rows above the top zone) and the side columns
  const ledNo = (x, side) => +(new RegExp(`${side}-led-(\\d+)`).exec(x.k.css || '')?.[1] ?? NaN);
  const sideOf = (x) => (/left-led/.test(x.k.css || '') ? 'left' : /right-led/.test(x.k.css || '') ? 'right' : x.row < topRow ? 'top' : null);
  const side = { top: [], left: [], right: [] };
  leds.forEach((x) => { const s = sideOf(x); if (s) side[s].push(x); });
  side.top.sort((a, b) => a.id - b.id);
  for (const s of ['left', 'right']) side[s].sort((a, b) => (ledNo(a, s) - ledNo(b, s)) || (a.row - b.row) || (a.id - b.id));
  return { keys: out, dial, logo, wheel, btns, side };
}

const CSS = `
  :host { display: block; font-family: 'Barlow', system-ui, sans-serif; }
  svg.k100 { width: 100%; height: auto; display: block; overflow: visible; }
  .deco { pointer-events: none; }
  .k { cursor: pointer; }
  /* keys: the cap stays as drawn; the outer frame and the legend (letters, digits, symbols) take the LED colour, no glow */
  /* the LED colour a bit muted against the dark page (full colour looks glaring on screen) */
  .k .o { fill: transparent; stroke: color-mix(in srgb, var(--kc, var(--line, #f0f0ee)) 62%, #1c1d20); stroke-width: 2.15; transition: stroke-width .12s; }
  .k .c { fill: transparent; stroke: rgba(240,240,238,.62); stroke-width: 2.15; }
  .deco { opacity: .75; }
  .k:hover .o { stroke-width: 3.4; }
  .k.sel .o { stroke: var(--accent-hi, #6a7ef0); stroke-width: 6; }
  .lbl { width: 100%; height: 100%; display: grid; place-items: center; color: color-mix(in srgb, var(--kc, #e6e7e9) 78%, #1c1d20); font-size: 23px; font-weight: 500; line-height: 1.05;
         text-align: center; pointer-events: none; overflow: hidden; }
  .lbl .ki { width: 27px; height: 27px; }
  .lbl .key-stack { display: grid; justify-items: center; gap: 2px; line-height: 1; }
  .lbl .key-stack small { font-size: 17px; }
  .lbl.word { font-size: 17px; white-space: nowrap; }
  .lbl.word.long { font-size: 13px; white-space: normal; line-height: 1; padding: 0 3px; }
  .logo-lbl { font-size: 16px; letter-spacing: .25em; }
  /* without colours (key assignment): muted white, the selected / changed keys stand out in the accent colour */
  .nocolor .lbl { color: #b4b6ba; }
  .nocolor .k .o, .nocolor .k .c { stroke: rgba(240,240,238,.55); }
  .nocolor .deco { opacity: .55; }
  .nocolor .k.sel .o { stroke: var(--accent-hi, #6a7ef0); }
  .nocolor .k.changed .lbl { color: var(--accent-hi, #6a7ef0); }
  .led { fill: color-mix(in srgb, var(--kc, rgba(255,255,255,.2)) 65%, #1c1d20); cursor: pointer; }
  .led.sel { stroke: var(--accent-hi, #6a7ef0); stroke-width: 5; }
  /* dial: the ring between knob and edge outlined in the colour; wheel halves only clickable */
  .ring { fill: transparent; stroke: color-mix(in srgb, var(--kc, var(--line, #f0f0ee)) 62%, #1c1d20); stroke-width: 3; fill-rule: evenodd; }
  .k.sel .ring { stroke: var(--accent-hi, #6a7ef0); stroke-width: 6; }
  .wheel-part { fill: transparent; }
  .k.sel .wheel-part { stroke: var(--accent-hi, #6a7ef0); stroke-width: 5; }
  .nocolor .ring { stroke: rgba(240,240,238,.55); }
  .nocolor .led { fill: rgba(255,255,255,.2); cursor: default; }
`;

/* SVG markup of the K100, or null when the layout does not match the drawing */
export async function k100Html({ uids, keyOf, selKeys, label, colors, changed }) {
  const text = await loadDrawing();
  if (!text) return null;
  const geo = await drawingGeo(text);
  if (!geo) return null;
  const m = match(geo, uids, keyOf);
  if (!m) return null;
  const kid = (uid) => +String(uid).split(':')[1];
  const col = (uid) => { if (!colors) return ''; const k = keyOf(uid); return `--kc:${k.noColor ? 'rgba(255,255,255,.35)' : rgbToHex(k.color)}`; };
  const cls = (uid) => `${selKeys.has(kid(uid)) ? 'sel' : ''} ${changed?.(kid(uid)) ? 'changed' : ''}`;
  const title = (uid) => esc(keyOf(uid).keyName || 'LED');
  const rect = (b, c, rx) => `<rect class="${c}" x="${b.x}" y="${b.y}" width="${b.w}" height="${b.h}" rx="${rx}"/>`;
  // as printed on keycaps: single characters and symbols large, every word legend (Esc, F1, Strg, Entf, Einfg, Pos 1 ...)
  // one smaller size, the same on every key
  const lbl = (b, html, extra = '') => {
    const s = String(html);
    const len = s.replace(/<[^>]*>/g, '').replace(/&[#\w]+;/g, 'x').replace(/\s+/g, '').length;
    const word = !s.includes('key-stack') && len > 1;
    // long words (BLOC SCORR, BACKSPACE, INIZIO ...) one step smaller on 1u caps so they are not cut off
    return lblRaw(b, html, word ? `${extra} word${len > 6 && b.w < 90 ? ' long' : ''}` : extra);
  };
  const lblRaw = (b, html, extra = '') => `<foreignObject x="${b.x}" y="${b.y}" width="${b.w}" height="${b.h}"><div xmlns="http://www.w3.org/1999/xhtml" class="lbl ${extra}">${html}</div></foreignObject>`;
  const g = (uid, inner) => `<g class="k ${cls(uid)}" data-key="${kid(uid)}" style="${col(uid)}" role="button" aria-label="${title(uid)}"><title>${title(uid)}</title>${inner}</g>`;

  let keys = '';
  for (const [uid, d] of m.keys) {
    const name = label(keyOf(uid).keyName);
    if (d.iso) keys += g(uid, `<path class="o" d="${d.iso[0]}"/><path class="c" d="${d.iso[1]}"/>${lbl({ x: d.cap.x + d.cap.w * 0.3, y: d.cap.y + d.cap.h * 0.35, w: d.cap.w * 0.7, h: d.cap.h * 0.4 }, name)}`);
    else if (d.cap) keys += g(uid, `${rect(d.o, 'o', 8.6)}${rect(d.cap, 'c', 6.6)}${lbl(d.cap, name)}`);
    else keys += g(uid, `${rect(d.o, 'o', 6.2)}${lbl(d.o, name)}`);     // flat media keys: one shape
  }
  // top zone
  const { cx, cy, r } = geo.dial;
  const ring = (r1, r2) => `M${cx - r2} ${cy}a${r2} ${r2} 0 1 0 ${2 * r2} 0a${r2} ${r2} 0 1 0 ${-2 * r2} 0ZM${cx - r1} ${cy}a${r1} ${r1} 0 1 0 ${2 * r1} 0a${r1} ${r1} 0 1 0 ${-2 * r1} 0Z`;
  let top = '';
  if (m.dial) top += g(m.dial.uid, `<path class="ring" d="${ring(r[1], r[2])}"/><circle cx="${cx}" cy="${cy}" r="${r[1]}" fill="transparent"/>`);
  m.btns.forEach((x, i) => { const b = geo.buttons[i]; top += g(x.uid, `${rect(b, 'o', 7.3)}${lbl(b, label(x.k.keyName))}`); });
  if (m.logo) {
    // neutral placeholder for the logo LED: frame and text in the logo colour
    const b = { x: 965, y: 309.5, w: 120, h: 46.8 };
    top += g(m.logo.uid, `${rect(b, 'o', 8)}${lbl(b, 'LOGO', 'logo-lbl')}`);
  }
  if (m.wheel.length) {
    const w = geo.wheel, part = w.w / m.wheel.length;
    // WH - / WH +: the roller in halves (scroll down left, up right)
    const order = [...m.wheel].sort((a, b) => (/-\s*$/.test(lname(a.k)) ? -1 : 1) - (/-\s*$/.test(lname(b.k)) ? -1 : 1));
    order.forEach((x, i) => { top += `<g class="k ${cls(x.uid)}" data-key="${kid(x.uid)}" style="${col(x.uid)}" role="button" aria-label="${title(x.uid)}"><title>${title(x.uid)}</title><rect class="wheel-part" x="${w.x + i * part}" y="${w.y}" width="${part}" height="${w.h}"/></g>`; });
  }
  // LEDs: light bar on the top edge (around the dial), side columns
  const seg = (x, b) => `<rect class="led ${selKeys.has(kid(x.uid)) ? 'sel' : ''}" data-key="${kid(x.uid)}" data-led x="${b.x}" y="${b.y}" width="${b.w}" height="${b.h}" rx="${Math.min(b.w, b.h) / 2}" style="${col(x.uid)}"><title>LED</title></rect>`;
  let leds = '';
  const spans = [[104, cx - r.at(-1) - 12], [cx + r.at(-1) + 12, 1944]], total = spans.reduce((s, [a, b]) => s + b - a, 0);
  const n = m.side.top.length;
  if (n) {
    let used = 0;
    spans.forEach(([a, b], si) => {
      const cnt = si === spans.length - 1 ? n - used : Math.round((n * (b - a)) / total);
      const pitch = (b - a) / Math.max(1, cnt);
      for (let j = 0; j < cnt; j++) leds += seg(m.side.top[used + j], { x: a + j * pitch + 4, y: 244, w: pitch - 8, h: 8 });
      used += cnt;
    });
  }
  for (const [s, x] of [['left', 62], ['right', 1978]]) {
    const list = m.side[s], y0 = 284, y1 = 924, pitch = (y1 - y0) / Math.max(1, list.length);
    list.forEach((l, j) => { leds += seg(l, { x, y: y0 + j * pitch + 4, w: 8, h: pitch - 8 }); });
  }
  return `<style>${CSS}</style><svg class="k100 ${colors ? '' : 'nocolor'}" viewBox="${VIEW.x} ${VIEW.y} ${VIEW.w} ${VIEW.h}" role="group" aria-label="K100" style="--line:${geo.stroke}">
    ${geo.defs}
    <g class="keys">${top}${keys}</g>
    <g class="deco" fill="none" stroke="${geo.stroke}" stroke-width="2.15" stroke-linecap="round" stroke-linejoin="round">${geo.deco}</g>
    ${colors ? `<g class="leds">${leds}</g>` : ''}
  </svg>`;
}
