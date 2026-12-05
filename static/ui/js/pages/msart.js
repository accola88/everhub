// Mice on the user's line drawings: static/ui/img/art/<name>.webp (the lines) + .json (outline of every button and lighting zone,
// made by docs/modern-ui/devtools/art/msart.py). The driver's buttons and zones are laid onto the outlines by meaning:
// the button name of the driver -> its place (SLOT_OF of the placeholder, "Side Button 7" -> side7), the zone name -> the zone of the
// same name ("Side Accent 2" -> sideaccent2). Buttons the drawing has no place for go to the list below the drawing.
// Look as on the keyboards: the lines of a lit zone take its LED colour, muted against the dark page; nothing is filled.
import { esc } from '../core.js';
import { t } from '../i18n.js';
import { SLOT_OF, isSideKey, arrange } from './mouse-placeholder.js';

// slots: a model whose buttons sit elsewhere than on the drawn model: its button -> the place of the drawing it lies on, null = none
const own = (name, slots) => ({ name, slots });
const shared = (name, from, slots) => ({ name, from, slots });   // a model of the same shape without a drawing of its own: the page says whose it is
// IRONCLAW RGB WIRELESS / SE: profile up / down behind the wheel (where the wired model has its two buttons), DPI + / - and the
// option button on the left edge, which the drawing of the wired model does not have
const IRONCLAW_W = { profUp: 'dpi', profDown: 'prof', dpiUp: null, dpiDown: null };

// driver template (without .html, lower case) -> drawing
const ART = {
  darkcorergbprow: own('dark-core'),
  darkcorergbprosew: shared('dark-core', 'DARK CORE RGB PRO'), darkcorergbsew: shared('dark-core', 'DARK CORE RGB PRO'),
  darkstarw: own('darkstar'),
  glaivergb: own('glaive'), glaivergbpro: shared('glaive', 'GLAIVE RGB'),
  harpoonrgbpro: own('harpoon'), harpoonw: shared('harpoon', 'HARPOON RGB PRO'),
  harpoonv2w: own('harpoon-v2'),
  ironclaw: own('ironclaw'), ironclaww: own('ironclaw', IRONCLAW_W), ironclawsew: shared('ironclaw', 'IRONCLAW RGB', IRONCLAW_W),
  katarpro: own('katar-pro'), katarprow: own('katar-pro'), katarproxt: shared('katar-pro', 'KATAR PRO'),
  m55rgbpro: own('m55-rgb-pro'),
  m55w: own('m55-wireless'), m55: shared('m55-wireless', 'M55 WIRELESS'),
  m65prorgb: own('m65-pro'),
  m65rgbelite: shared('m65-pro', 'M65 PRO RGB'), m65rgbultra: shared('m65-pro', 'M65 PRO RGB'), m65rgbultraw: shared('m65-pro', 'M65 PRO RGB'),
  m75: own('m75'), m75w: own('m75'),
  m75airw: own('m75-air'),
  nightsabrew: own('nightsabre'),
  nightswordrgb: own('nightsword'), nightswordv2w: own('nightsword-v2'),
  sabrergbpro: own('sabre-rgb-pro'), sabrergbprow: own('sabre-rgb-pro'),
  sabreprocs: shared('sabre-rgb-pro', 'SABRE RGB PRO'), sabrev2prow: shared('sabre-rgb-pro', 'SABRE RGB PRO'),
  scimitarrgb: own('scimitar'),
  scimitar: shared('scimitar', 'SCIMITAR RGB'), scimitarelitew: shared('scimitar', 'SCIMITAR RGB'), scimitarelitewse: shared('scimitar', 'SCIMITAR RGB'),
  scimitarprorgb: shared('scimitar', 'SCIMITAR RGB'), scimitarrgbelite: shared('scimitar', 'SCIMITAR RGB')
};

export function mouseArt(dev, d) {
  const template = String(d?.Template || dev?.template || '').replace(/\.html$/i, '').toLowerCase();
  return ART[template] || null;
}

const dataCache = new Map();
export function loadArt(name) {
  if (!dataCache.has(name)) {
    const request = fetch(`/static/ui/img/art/${name}.json`).then((r) => (r.ok ? r.json() : null)).catch(() => null);
    dataCache.set(name, request);
    // only data that arrived stays cached: a failed request (e.g. during a service restart) is tried again next time
    request.then((data) => { if (!data && dataCache.get(name) === request) dataCache.delete(name); });
  }
  return dataCache.get(name);
}

const slotOf = (name) => {
  const n = String(name || '').trim();
  if (isSideKey(n)) return /^Side Button (\d+)$/.exec(n) ? `side${/\d+/.exec(n)[0]}` : n.toLowerCase().replace(/[^a-z0-9]/g, '');
  return SLOT_OF[n] || n.toLowerCase().replace(/[^a-z0-9]/g, '');
};
const zoneKey = (name) => String(name || '').toLowerCase().replace(/[^a-z0-9]/g, '');

let seq = 0;
const MARGIN = 10;   // room around a view: its outer line stays whole
const clip = (id, [x, y, w, h]) => `<clipPath id="${id}"><rect x="${x - MARGIN}" y="${y - MARGIN}" width="${w + 2 * MARGIN}" height="${h + 2 * MARGIN}"/></clipPath>`;
const lines = (uid, data) => {
  const [W, H] = data.size, src = `/static/ui/img/art/${esc(data.name)}.webp`;
  return {
    defs: `<mask id="${uid}-m" maskUnits="userSpaceOnUse" x="0" y="0" width="${W}" height="${H}"><image href="${src}" x="0" y="0" width="${W}" height="${H}"/></mask>
      ${clip(`${uid}-top`, data.views.top)}${clip(`${uid}-side`, data.views.side)}`,
    rect: `<rect class="msa-lines" x="0" y="0" width="${W}" height="${H}" mask="url(#${uid}-m)"/>`
  };
};

/* ------------------------------------------------------------- buttons ------------------------------------------------------------- */
// { svg, vb, parts, callouts, rest, from } in the shape of mouse-studio's DRAWINGS entries: parts = ids of the outline per button,
// callouts = line points and label side per button. ka = KeyAssignment, label(key) = { name, text } (for the size of the labels).
const STRIPS = new Set(['wheelL', 'wheelR', 'fwdR', 'backR']);
export function artKeys(data, art, ka, label) {
  const uid = `msa${++seq}`, taken = new Set(), parts = {}, items = [], rest = [];
  const [tx, ty, tw, th] = data.views.top, [sx, sy, sw, sh] = data.views.side;
  const arrows = tiltArrows(data.views.top);
  Object.keys(ka || {}).sort((a, b) => a - b).forEach((key) => {
    const name = slotOf(ka[key].name), slot = art.slots && name in art.slots ? art.slots[name] : name;
    const part = slot && (data.parts[slot] || arrows[slot]);
    if (!part || taken.has(slot)) { rest.push(key); return; }
    taken.add(slot);
    parts[key] = [`${uid}-${slot}`];
    items.push({ key, slot, part });
  });
  // where the labels go: every button to the side it lies on (the left button always left, the right one right), the wheel above;
  // only buttons right in the middle (DPI, profile behind the wheel) to the side with fewer labels; in the side view the buttons of the
  // upper half get their labels above it, those of the lower half below it, the left ones of each half to the left, the others right
  const mid = tx + tw / 2, count = { l: 0, r: 0 };
  const top = items.filter((it) => it.part.view !== 'side'), side = items.filter((it) => it.part.view === 'side');
  const centre = [];
  top.forEach((it) => {
    const [cx] = it.part.at || it.part.c;
    if (it.part.side) { it.side = it.part.side; it.up = it.part.up; if (it.side in count) count[it.side]++; }
    else if (it.slot === 'wheel') it.side = items.some((o) => o.slot === 'tiltF') ? 'r' : 't';
    else if (it.slot === 'left' || it.slot === 'right') count[it.side = it.slot === 'left' ? 'l' : 'r']++;
    else if (Math.abs(cx - mid) < tw * 0.04) centre.push(it);
    else count[it.side = cx < mid ? 'l' : 'r']++;
    it.at = it.part.at || it.part.c;
  });
  centre.sort((a, b) => a.part.c[1] - b.part.c[1]).forEach((it) => { count[it.side = count.l <= count.r ? 'l' : 'r']++; });
  const upper = side.filter((it) => it.part.c[1] < sy + sh / 2).sort((a, b) => a.part.c[0] - b.part.c[0]);
  const lower = side.filter((it) => !upper.includes(it)).sort((a, b) => a.part.c[0] - b.part.c[0]);
  [[upper, 't'], [lower, 'b']].forEach(([group, v]) => group.forEach((it, i) => {
    it.view = 'side';
    it.at = [it.part.c[0] - sx, it.part.c[1] - sy];
    it.side = v + ((group.length === 1 ? it.part.c[0] < sx + sw / 2 : i < group.length / 2) ? 'l' : 'r');
  }));
  const tilts = items.some((it) => it.part.arrow) ? 80 : 0;   // the arrows stand around the top view
  const g = { top: [tx - tilts, ty - tilts, tx + tw + tilts, ty + th + tilts], h: th, side: { w: sw, top: -20, bot: sh + 20 } };
  const lay = arrange(items, label, g);
  const L = lines(uid, { ...data, name: art.name });
  const face = (it) => `<path id="${uid}-${it.slot}" class="msa-face${it.part.arrow ? ' msa-arrow' : ''}" d="${it.part.d}"/>`;
  // tilting the wheel and the buttons on the far side, seen from above, are often only a narrow strip in the drawing: they get a wider
  // invisible target around them, on top of their (large) neighbours
  const scale = lay.vb.maxW / lay.vb.w;
  const hit = (list) => list.filter((it) => STRIPS.has(it.slot) && Math.min(it.part.box[2], it.part.box[3]) * scale < 8)
    .map((it) => `<path class="msa-khit" data-mkey="${it.key}" d="${it.part.d}"/>`).join('');
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${lay.vb.x} ${lay.vb.y} ${lay.vb.w} ${lay.vb.h}" aria-hidden="true">
    <defs>${L.defs}</defs>
    <g clip-path="url(#${uid}-top)">${L.rect}</g>${top.map(face).join('')}${hit(top)}
    <g transform="translate(${lay.x0 - sx} ${lay.y0 - sy})"><g clip-path="url(#${uid}-side)">${L.rect}</g>${side.map(face).join('')}${hit(side)}</g>
  </svg>`;
  return { svg, vb: lay.vb, parts, callouts: lay.callouts, rest, from: art.from };
}

// Tilting the whole mouse (M65 RGB ULTRA) is no button of the drawing: an arrow on each side of the top view stands for it.
function tiltArrows([x, y, w, h]) {
  const mx = x + w / 2, my = y + h * 0.45, r = 26, gap = 34;
  const tri = (pts) => `M${pts.map((q) => q.join(' ')).join('L')}Z`;
  const arrow = (pts, at, side, up) => ({ d: tri(pts), c: at, at, view: 'top', arrow: true, side, up });
  return {
    tiltF: arrow([[mx - r, y - gap], [mx, y - gap - r * 1.3], [mx + r, y - gap]], [mx, y - gap - r * 1.3], 't', 60),
    tiltB: arrow([[mx - r, y + h + gap], [mx, y + h + gap + r * 1.3], [mx + r, y + h + gap]], [mx, y + h + gap + r * 1.3], 'b', 60),
    tiltL: arrow([[x - gap, my - r], [x - gap - r * 1.3, my], [x - gap, my + r]], [x - gap - r * 1.3, my], 'l'),
    tiltR: arrow([[x + w + gap, my - r], [x + w + gap + r * 1.3, my], [x + w + gap, my + r]], [x + w + gap + r * 1.3, my], 'r')
  };
}

/* ---------------------------------------------------------- lighting zones ---------------------------------------------------------- */
// The mouse with its zones, both views as drawn. list = [[key, zone name]] (key: the zone's index, or "DPIColor" / "SniperColor"),
// names = { key: label }. Returns { svg, vb, keys } (keys = the zones that have a place), or null when no zone has one.
// a round click area around a letter logo, 24 px on screen whatever the size of the drawing (the class sets the width):
// the letter alone is a few pixels on some drawings. A dot drawn with a round cap: Chromium does not hit the stroke of a
// circle that small
export const letterPad = (cls, [x, y]) => `<path class="${cls}" d="M${x} ${y}h0.01"/>`;

export function artLights(data, art, list, names) {
  const uid = `msl${++seq}`, keys = [];
  const [tx, ty, tw, th] = data.views.top, [sx, sy, sw, sh] = data.views.side;
  let zones = '';
  list.forEach(([key, name]) => {
    const shapes = data.lights[zoneKey(name)];
    if (!shapes?.length) return;
    keys.push(String(key));
    const label = esc(names[key] || name || key);
    const inner = shapes.map((s) => (s.text
      ? `${letterPad('msa-pad', s.text)}<text class="msa-logo" x="${s.text[0]}" y="${s.text[1]}" font-size="${s.text[2]}">${esc(s.text[3] || 'L')}</text>`
      : `<path class="msa-glow" d="${s.d}" mask="url(#${uid}-m)"/><path class="msa-hit" d="${s.d}"/>`)).join('');
    zones += `<g class="msa-zone" data-zone="${esc(String(key))}" role="button" tabindex="0" aria-label="${label}"><title>${label}</title>${inner}</g>`;
  });
  if (!keys.length) return null;
  const x0 = Math.min(tx, sx) - 30, y0 = Math.min(ty, sy) - 30;
  const vb = { x: x0, y: y0, w: Math.max(tx + tw, sx + sw) + 30 - x0, h: Math.max(ty + th, sy + sh) + 30 - y0 };
  const L = lines(uid, { ...data, name: art.name });
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${vb.x} ${vb.y} ${vb.w} ${vb.h}" role="group">
    <defs>${L.defs}</defs>${L.rect}<g class="msa-zones">${zones}</g></svg>`;
  return { svg, vb, keys, from: art.from };
}

export const sharedNote = (from) => (from ? `<span class="hint">${esc(t('ms.sharedDrawing', { model: from }))}</span>` : '');

export const ART_CSS = `
  .ms-stage .msa-lines { fill: color-mix(in srgb, var(--text, #e6e7e9) 62%, transparent); }
  .ms-stage .msa-face { fill: transparent; stroke: transparent; stroke-width: 5; stroke-linejoin: round; }
  .ms-stage .msa-face:hover:not(.fixed) { stroke: rgba(255,255,255,.28); }
  .ms-stage .msa-arrow { stroke: color-mix(in srgb, var(--text, #e6e7e9) 62%, transparent); stroke-width: 3; }
  .ms-stage .msa-face.changed { stroke: var(--accent); stroke-opacity: .6; }
  .ms-stage .msa-face.sel { stroke: var(--accent); stroke-opacity: 1; fill: var(--accent-soft); }
  /* the wider target of a narrow button (its own class: .msa-hit below is the click area of a light zone) */
  .ms-stage .msa-khit { fill: transparent; stroke: transparent; stroke-width: 5; vector-effect: non-scaling-stroke; pointer-events: stroke; cursor: pointer; }
  /* a lit zone: its lines (outline and what is drawn inside) in the LED colour, muted against the dark page */
  .ms-stage .msa-glow { fill: color-mix(in srgb, var(--zc, transparent) 62%, #1c1d20); stroke: color-mix(in srgb, var(--zc, transparent) 62%, #1c1d20); stroke-width: 10; }
  .ms-stage .msa-hit { fill: transparent; stroke: transparent; stroke-width: 5; }
  .ms-stage .msa-zone { cursor: pointer; }
  .ms-stage .msa-zone:hover .msa-hit, .ms-stage .msa-zone:focus-visible .msa-hit { stroke: rgba(255,255,255,.28); }
  .ms-stage .msa-zone:focus-visible { outline: none; }
  /* the zone open in the colour card: a glow around it, its own colour stays visible */
  .ms-stage .msa-zone.sel { filter: drop-shadow(0 0 3px var(--accent)) drop-shadow(0 0 6px var(--accent)); }
  .ms-stage .msa-pad { fill: none; stroke: transparent; stroke-width: 24px; stroke-linecap: round; vector-effect: non-scaling-stroke; pointer-events: stroke; }
  .ms-stage .msa-logo { fill: color-mix(in srgb, var(--zc, #6b6e76) 70%, #1c1d20); font-weight: 600; text-anchor: middle; dominant-baseline: middle; }
`;
