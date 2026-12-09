// Keyboards with a drawing of the drawing set (static/ui/img/art/<name>.webp + .json, made by
// docs/modern-ui/devtools/art/kbart.py). The drawing is a picture of white lines; the JSON lists every closed
// shape that can be a key cap with the outer frame of its key. Which shape is which key is decided here, from the
// keyboard drawing model of kbdraw.js (build(): blocks, columns and rows in key units):
//   - unit and rows of the drawing from its caps (most common cap width, rows by height),
//   - per block of the layout the offset (and scale) at which most key centres fall on a cap,
//   - every key takes the caps its cell contains: one cap; several caps (ANSI Enter or Shift on an ISO drawing);
//     part of one cap (a space bar split into LED zones); none: a cap drawn from the cell.
// The lines of a key take its LED colour (the picture as a mask over the key frames), its legend sits on the cap.
// Models with the same layout use the drawing of another model; the page says so (shared drawings).
// A drawing can come in both layout families (US: wide Enter; ISO: tall Enter, every other language): its .json
// names the other one ("alt"), the page takes the one of the layout the keyboard runs.
import { esc } from '../core.js';
import { t } from '../i18n.js';
import { rgbToHex } from '../api.js';

// driver template -> drawing; `from`: drawing of another model with the same layout
const own = (name) => ({ name });
const shared = (name, from) => ({ name, from });
const ART = {
  galleon100sd: own('galleon-100-sd'), k100: own('k100'), k100airw: own('k100-air'),
  k55: own('k55'), k55pro: shared('k55', 'K55 RGB'), k55proxt: shared('k55', 'K55 RGB'),
  k55core: own('k55-core'), k55coretkl: own('k55-core-tkl'),
  k60rgbpro: own('k60'), k60rgbprolp: shared('k60', 'K60 RGB PRO'),
  k65plusw: own('k65-plus'), k65pm: own('k65-pro-mini'),
  k65rgb: own('k65-rgb'), k65rgbrf: shared('k65-rgb', 'K65 RGB'),
  k65rm: own('k65-rgb-mini'), clipperpromini60: shared('k65-rgb-mini', 'K65 RGB MINI'), k70pmw: own('k70-pro-mini-w'),
  k68rgb: own('k68'),
  k70core: own('k70-core'), k70coretkl: own('k70-core-tkl'), k70coretklw: own('k70-core-tkl-w'),
  k70lux: own('k70-lux'), k70luxrgb: shared('k70-lux', 'K70 LUX'), k70rgbrf: shared('k70-lux', 'K70 LUX'), k70rgb: shared('k70-lux', 'K70 LUX'),
  k70mk2: own('k70-mk2'), k70pro: own('k70-pro'), k70max: shared('k70-pro', 'K70 PRO'), k70protkl: own('k70-pro-tkl'),
  k70rgbtklcs: own('k70-tkl-champion'),
  k95: own('k95'), k95platinum: own('k95-platinum'), k95platinumxt: own('k95-platinum-xt'),
  strafergb: own('strafe'), strafergbmk2: own('strafe-mk2'), k57rgbw: own('k57'), makr75w: own('makr-75'),
  vanguard96: own('vanguard-96'), vanguard96pro: shared('vanguard-96', 'VANGUARD 96'), vanguard96w: shared('vanguard-96', 'VANGUARD 96'),
  vanguard99airw: own('vanguard-99-air')
};

// layout: the keyboard's layout name (US, DE, FR ...), picks the drawing of its layout family where there are two
export function keyboardArt(template, layout = '') {
  const art = ART[String(template || '').replace(/\.html$/i, '').toLowerCase()];
  return art ? { ...art, layout } : null;
}

const dataCache = new Map();
const loadArt = (name) => {
  if (!dataCache.has(name)) {
    const request = fetch(`/static/ui/img/art/${name}.json`).then((r) => (r.ok ? r.json() : null)).catch(() => null);
    dataCache.set(name, request);
    request.then((data) => { if (!data && dataCache.get(name) === request) dataCache.delete(name); });
  }
  return dataCache.get(name);
};

const LED_W = 11, LED_GAP = 16;     // light bar LEDs: thickness and gap in drawing px (the K100's bars)
const LED_OUT = 30;                 // the bars run outside the case: this far out from the case edge the hints trace
const median = (vals) => { const s = [...vals].sort((a, b) => a - b); return s.length ? s[Math.floor(s.length / 2)] : NaN; };
const lname = (k) => (k?.keyName || '').trim().toLowerCase();

/* the drawing's caps as boxes; L-shaped Enter halves keep their group. Shapes in a zone of hints.json "inactive" (controls the
   driver does not know) take no part in placing the keys: they are kept aside in caps.na */
const inZone = (c, [x, y, w, h]) => c.cx >= x && c.cx <= x + w && c.cy >= y && c.cy <= y + h;
function shapes(data) {
  const all = data.caps.map(([x, y, w, h, ox, oy, ow, oh, kind], i) => ({ i, x, y, w, h, cx: x + w / 2, cy: y + h / 2, o: { x: ox, y: oy, w: ow, h: oh },
    kind: kind === 'flat' ? undefined : kind, flat: kind === 'flat' }));
  (data.iso || []).forEach((g, n) => g.parts.forEach((p) => { all[p].iso = n; }));
  const na = (c) => (data.inactive || []).some((z) => inZone(c, z));
  const caps = all.filter((c) => !na(c));
  caps.na = all.filter(na);
  uniform(caps);
  return caps;
}

/* every key of the grid the same size: the outer edges are traced from the line art and some take in a bit of the
   next row (rows almost touch), and the faces vary by a pixel or two. The frame around a face is the same on every
   drawn key, so the faces are snapped to the common 1u size (around their centre) and every outer edge is set from its
   face with the common insets. Flat top-zone buttons and other caps of their own size stay as traced. */
function uniform(caps) {
  const framed = caps.filter((c) => !c.kind && !c.flat && c.o.w - c.w >= 5);
  const mode = (vals) => { const n = new Map(); vals.forEach((v) => n.set(v, (n.get(v) || 0) + 1)); return [...n].sort((a, b) => b[1] - a[1] || a[0] - b[0])[0]?.[0]; };
  const capW = median(framed.map((c) => c.w)), unitish = framed.filter((c) => Math.abs(c.w - capW) <= capW * 0.2 && c.iso === undefined);
  if (unitish.length < 10) return;
  const capH = mode(unitish.map((c) => c.h)), w1 = mode(unitish.map((c) => c.w));
  const one = unitish.filter((c) => Math.abs(c.h - capH) <= 2);
  const L = mode(one.map((c) => c.x - c.o.x)), T = mode(one.map((c) => c.y - c.o.y));
  const R = mode(one.map((c) => c.o.x + c.o.w - c.x - c.w)), B = mode(one.map((c) => c.o.y + c.o.h - c.y - c.h));
  const snap = (c, k, size) => { const d = size - c[k]; c[k] = size; c[k === 'w' ? 'x' : 'y'] -= d / 2; };
  // a key whose outer edge was not traced (it ran into a neighbour) but whose face has the size of framed keys
  const missed = caps.filter((c) => !c.kind && !c.flat && c.o.w - c.w < 5 && Math.abs(c.h - capH) <= 3 && framed.some((f) => Math.abs(f.w - c.w) <= 2 && Math.abs(f.h - c.h) <= 2));
  // the key rows (centres of the keys of face height); a wide key in a row may be a little off the face height (an Enter cut from
  // an ISO drawing), a shape outside the rows must have it (the buttons of the top zone are lower)
  const rowsY = [];
  framed.filter((c) => Math.abs(c.h - capH) <= 2).sort((a, b) => a.cy - b.cy).forEach((c) => { if (!rowsY.length || c.cy - rowsY.at(-1) > capH * 0.5) rowsY.push(c.cy); });
  const inRow = (c) => rowsY.some((y) => Math.abs(c.y + Math.min(c.h, capH) / 2 - y) < capH * 0.4);
  for (const c of [...framed, ...missed]) {
    if (c.w < w1 - 3 && !(inRow(c) && c.w >= w1 * 0.7)) continue;   // (a narrower key in a row: a numpad column drawn tighter)
    const tall = c.h > capH * 1.5;
    if (c.iso === undefined && !tall && Math.abs(c.h - capH) > (inRow(c) ? capH * 0.2 : 3)) continue;   // a button of its own height
    if (Math.abs(c.w - w1) <= 2) snap(c, 'w', w1);
    if (!tall && c.iso === undefined) snap(c, 'h', capH);
    c.o = { x: c.x - L, y: c.y - T, w: c.w + L + R, h: c.h + T + B };
    c.cx = c.x + c.w / 2; c.cy = c.y + c.h / 2;
    c.grid = true;
  }
  // pitch of the drawing: across (neighbouring 1u keys of a row) and down (neighbouring key rows)
  const steps = [];
  one.forEach((a) => {
    const next = one.filter((b) => b !== a && Math.abs(b.cy - a.cy) < capH * 0.3 && b.cx > a.cx).sort((p, q) => p.cx - q.cx)[0];
    if (next && next.cx - a.cx < w1 * 2.2) steps.push(next.cx - a.cx);
  });
  const u = median(steps), downs = rowsY.slice(1).map((y, i) => y - rowsY[i]).filter((d) => d < u * 1.5);
  if (!Number.isFinite(u)) return;
  const v = downs.length ? median(downs) : u;
  // a wide key at the start of a row drawn short: its frame ends well before its right neighbour while the keys of the
  // rows above and below run across the gap (K55 / K57: Caps Lock drawn 1.5u, the rest an open stroke) -> it reaches
  // its neighbour. Only the first key of a block row: a gap after a key with a neighbour on the left is a real one
  // (MAKR 75: the arrow keys set apart from the right Shift)
  const gridCaps = caps.filter((c) => c.grid && c.iso === undefined && c.h <= capH * 1.5);
  const sameRow = (a, b) => b !== a && Math.abs(b.cy - a.cy) < capH * 0.3;
  const rightOf = (a) => gridCaps.filter((b) => sameRow(a, b) && b.o.x > a.o.x).sort((p, q) => p.o.x - q.o.x)[0];
  const gaps = gridCaps.filter((a) => Math.abs(a.w - w1) <= 2).map((a) => { const b = rightOf(a); return b ? b.o.x - a.o.x - a.o.w : NaN; })
    .filter((d) => Number.isFinite(d) && d < u * 0.1);
  const g0 = gaps.length ? median(gaps) : 0;
  for (const a of gridCaps) {
    const b = rightOf(a);
    if (a.w < w1 * 1.2 || !b || gridCaps.some((c) => sameRow(a, c) && c.o.x < a.o.x && a.o.x - c.o.x - c.o.w < u * 0.2)) continue;
    const d = b.o.x - a.o.x - a.o.w - g0, mid = a.o.x + a.o.w + d / 2;
    const across = (dy) => gridCaps.some((c) => Math.abs(c.cy - a.cy - dy) < v * 0.3 && c.o.x < mid - 2 && c.o.x + c.o.w > mid + 2);
    if (d > u * 0.12 && d < u * 0.5 && across(-v) && across(v)) { a.w += d; a.o.w += d; a.cx += d / 2; }
  }
  // the keys of the old K100 drawing (pitch 75.3): frame 70.3 wide, 5 apart; face 9.5 in from the sides, flush with
  // the top, 12.6 shorter than the frame; corners 8.6 / 6.6. Scaled to this drawing's pitch, the frames centred
  // where the drawn keys are.
  const s = u / OLD.pitch, gap = OLD.gap * s;
  caps.calm = { s, inX: (w1 + L + R - (u - gap)) / 2, inY: (capH + T + B - (v - gap)) / 2 };
}
const OLD = { pitch: 75.3, gap: 5, side: 9.5, top: 0.25, bottom: 12.35, rFrame: 8.6, rFace: 6.6, rFlat: 6.2, stroke: 2.15 };

/* unit (centre distance of neighbouring 1u caps), cap height and the rows of the drawing */
function grid(all, rowCount) {
  const caps = all.filter((c) => !c.kind);           // round buttons and hatched areas say nothing about the key grid
  const capW = median(caps.map((c) => Math.round(c.w / 2) * 2).filter((w, _, all) => all.filter((v) => v === w).length > 3));
  const capH = median(caps.filter((c) => Math.abs(c.w - capW) < capW * 0.2).map((c) => c.h));
  const single = caps.filter((c) => c.h < capH * 1.5 && c.iso === undefined);
  const steps = [];
  single.forEach((a) => {
    const next = single.filter((b) => b !== a && Math.abs(b.cy - a.cy) < capH * 0.3 && b.cx > a.cx).sort((p, q) => p.cx - q.cx)[0];
    if (next && Math.abs(a.w - capW) < capW * 0.2 && Math.abs(next.w - capW) < capW * 0.2 && next.cx - a.cx < capW * 2.2) steps.push(next.cx - a.cx);
  });
  const unit = median(steps);
  // rows: clusters of cap centres; the layout rows are the lowest ones (above them the top zone)
  const rows = [];
  [...single].sort((a, b) => a.cy - b.cy).forEach((c) => {
    const last = rows.at(-1);
    if (last && c.cy - last.cy < capH * 0.5) { last.caps.push(c); last.cy = median(last.caps.map((x) => x.cy)); } else rows.push({ cy: c.cy, caps: [c] });
  });
  // a key row has a good part of the caps of the fullest one (a macro column drawn a little off the rows makes short rows
  // of its own, they are no key rows)
  const most = Math.max(0, ...rows.map((r) => r.caps.length));
  const keyRows = rows.filter((r) => r.caps.length >= Math.max(3, most * 0.3));
  if (!Number.isFinite(unit) || keyRows.length < rowCount) return null;
  const main = keyRows.slice(-rowCount).map((r) => ({
    top: median(r.caps.map((c) => c.o.y)), bottom: median(r.caps.map((c) => c.o.y + c.o.h)), cy: r.cy
  }));
  return { unit, capW, capH, rows: main };
}

/* cell of a layout key in the drawing for block offset a and scale s */
const cell = (k, a, s, g) => ({ x: a + k.c * s, y: g.rows[k.r].top, w: k.w * s, h: g.rows[Math.min(g.rows.length - 1, k.r + k.h - 1)].bottom - g.rows[k.r].top });
const inside = (c, b) => c.cx >= b.x && c.cx <= b.x + b.w && c.cy >= b.y && c.cy <= b.y + b.h;

/* offset and scale of one block: most key centres on a cap, then refined on the clear 1:1 pairs */
function fitBlock(block, caps, g, predicted) {
  const s0 = g.unit;
  const keys = block.keys;
  const score = (a, s) => {
    let hits = 0, err = 0;
    keys.forEach((k) => {
      const b = cell(k, a, s, g), x = b.x + b.w / 2, y = b.y + b.h / 2;
      const cap = caps.find((c) => x >= c.x && x <= c.x + c.w && y >= c.y - 4 && y <= c.y + c.h + 4);
      if (cap) { hits++; err += Math.abs(cap.cx - x) / s; }
    });
    return { hits, err };
  };
  // candidates: any 1u key of the block on a 1u cap of its drawing row
  const seen = new Set();
  let best = null;
  keys.filter((k) => k.w === 1 && k.h === 1).forEach((k) => {
    const rowY = g.rows[k.r].cy;
    caps.filter((c) => Math.abs(c.cy - rowY) < g.capH * 0.6 && Math.abs(c.w - g.capW) < g.capW * 0.25).forEach((c) => {
      const a = c.cx - (k.c + 0.5) * s0, id = Math.round(a / 4);
      if (seen.has(id)) return;
      seen.add(id);
      const { hits, err } = score(a, s0);
      const off = Number.isFinite(predicted) ? Math.abs(a - predicted) / s0 : 0;
      // most hits; among equal ones the smaller error and the place the classic layout suggests
      const rank = hits * 100 - err * 4 - off;
      if (!best || rank > best.rank) best = { a, s: s0, rank, hits };
    });
  });
  if (!best || best.hits < Math.max(1, keys.length * 0.5)) return best;
  // refine: least squares over keys that sit alone on a cap of their width
  const pairs = [];
  keys.forEach((k) => {
    const b = cell(k, best.a, best.s, g);
    const hit = caps.filter((c) => inside(c, b));
    if (hit.length === 1 && hit[0].iso === undefined && Math.abs(hit[0].w - (k.w * best.s - (best.s - g.capW))) < g.capW * 0.3) pairs.push([k.c + k.w / 2, hit[0].cx]);
  });
  if (pairs.length >= 3) {
    const n = pairs.length, mu = pairs.reduce((s, p) => s + p[0], 0) / n, mv = pairs.reduce((s, p) => s + p[1], 0) / n;
    const sxx = pairs.reduce((s, p) => s + (p[0] - mu) ** 2, 0), sxy = pairs.reduce((s, p) => s + (p[0] - mu) * (p[1] - mv), 0);
    if (sxx > 1) {
      const s = sxy / sxx;
      if (Math.abs(s - s0) < s0 * 0.08) { best.s = s; best.a = mv - s * mu; }
    }
  }
  return best;
}

/* hints.json "named": key name -> [x, y, w, h] (a drawn cap whose centre lies in it, else that box) or a polygon
   [[x, y], ...] (a shape of its own: its lines take the colour, no legend) */
const nameKey = (n) => String(n || '').toLowerCase().replace(/\s+/g, '');
function namedShapes(data, caps) {
  const out = new Map();
  Object.entries(data.named || {}).forEach(([name, v]) => {
    if (Array.isArray(v[0])) {
      const xs = v.map((p) => p[0]), ys = v.map((p) => p[1]);
      const b = { x: Math.min(...xs), y: Math.min(...ys), w: Math.max(...xs) - Math.min(...xs), h: Math.max(...ys) - Math.min(...ys) };
      out.set(nameKey(name), { poly: v, cap: b, o: b });
      return;
    }
    const [x, y, w, h] = v, box = { x, y, w, h };
    const cap = caps.find((c) => inside(c, box));
    out.set(nameKey(name), cap ? { cap, o: cap.o, round: cap.kind === 'round' } : { cap: box, o: box });
  });
  return out;
}

/* one row: layout keys K and drawn caps C (both left to right, edges in drawing px) in order on each other.
   A key takes one cap or two (an ANSI key over two ISO caps); up to four keys of one name share one cap (LED zones
   of a space bar; different keys on one cap are left to the fallback in place()). Cost: the width difference, a change of the offset between key and cap (cheap where the layout or the
   drawing has a gap there), a key left out (1), a cap left out (0.4). */
const WIDE = /^(tab|caps|capslock|feststell|ver+maj|bloqmayus|mayus|shift|umschalt|maj|-{3,}|space|spazio|<-+|backspace|enter|ent|invio)$/;
function alignRow(K, C, g) {
  const U = g.unit, gap0 = g.unit - g.capW, SK = 1, SC = 0.4;
  const n = K.length, m = C.length;
  const best = Array.from({ length: n + 1 }, () => Array(m + 1).fill(null));
  best[0][0] = { cost: 0, last: null, back: null };
  const relax = (i, j, cost, last, back) => { const cur = best[i][j]; if (!cur || cost < cur.cost) best[i][j] = { cost, last, back }; };
  for (let i = 0; i <= n; i++) {
    for (let j = 0; j <= m; j++) {
      const s = best[i][j];
      if (!s) continue;
      if (i < n) relax(i + 1, j, s.cost + SK, s.last, { i, j });
      if (j < m) relax(i, j + 1, s.cost + SC, s.last, { i, j });
      for (let a = 1; a <= 4 && i + a <= n; a++) {
        for (let b = 1; b <= 2 && j + b <= m; b++) {
          if (a > 1 && b > 1) continue;
          // keys sharing a cap sit side by side in the layout, caps under one key side by side in the drawing
          if (a > 1 && K[i + a - 1].l - K[i + a - 2].r > gap0 + U * 0.3) continue;
          if (b > 1 && C[j + 1].l - C[j].r > gap0 + U * 0.3) continue;
          const kl = K[i].l, kr = K[i + a - 1].r, cl = C[j].l, cr = C[j + b - 1].r;
          const disp = ((cl + cr) - (kl + kr)) / 2 / U;
          if (a > 1 && !K.slice(i, i + a).every((k) => k.name === K[i].name)) continue;
          // the classic layouts do not always give the wide keys (Backspace, Enter, Shift ...) their width
          const wide = a === 1 && WIDE.test(K[i].name);
          let c = (Math.abs((kr - kl) - (cr - cl)) / U) * (wide ? 0.5 : 1.5) + (b - 1) * 0.15 + (a - 1) * 0.05;
          if (s.last) {
            const gk = (kl - s.last.kr - gap0) / U, gc = (cl - s.last.cr - gap0) / U;
            c += Math.abs(disp - s.last.disp) * (Math.max(gk, gc) > 0.2 ? 0.25 : 1.2);
          } else c += Math.abs(disp) * 0.3;
          relax(i + a, j + b, s.cost + c, { kr, cr, disp }, { i, j, match: true });
        }
      }
    }
  }
  const out = [];
  for (let i = n, j = m; i || j;) {
    const { back } = best[i][j];
    if (back.match) out.push({ keys: K.slice(back.i, i), caps: C.slice(back.j, j) });
    ({ i, j } = back);
  }
  return out;
}

/* layout model (kbdraw build) on the drawing: key uid -> shape */
function place(model, data, keyOf) {
  const caps = shapes(data);
  const g = grid(caps, model.rows);
  if (!g) return null;
  const mainTop = g.rows[0].top;
  // keys the drawing has in a place of their own (side keys, a control ring): hints.json "named", by key name
  const named = namedShapes(data, caps);
  const namedCaps = new Set([...named.values()].map((n) => n.cap));
  const special = new Map();
  model.blocks.forEach((b) => b.keys.forEach((k) => { const n = named.get(nameKey(keyOf(k.id).keyName)); if (n) special.set(k.id, n); }));
  const keyCaps = caps.filter((c) => c.cy > mainTop - g.capH * 0.2 && !namedCaps.has(c));
  const out = new Map();
  // blocks: the biggest first; the others where the classic layout puts them relative to it, if that is a choice
  const order = [...model.blocks].sort((p, q) => q.keys.length - p.keys.length);
  const fits = new Map();
  let anchor = null;
  const taken = new Set();
  for (const block of order) {
    const predicted = anchor ? anchor.fit.a + (block.x - anchor.block.x) * anchor.fit.s : NaN;
    // a block cannot lie on caps an earlier (bigger) block already covers
    const own = block.keys.filter((k) => !special.has(k.id));
    const fit = own.length ? fitBlock({ ...block, keys: own }, keyCaps.filter((c) => !taken.has(c)), g, predicted) : { a: Number.isFinite(predicted) ? predicted : 0, s: g.unit };
    if (!fit) return null;
    fits.set(block, fit);
    anchor ??= { block, fit };
    block.keys.forEach((k) => { const b = cell(k, fit.a, fit.s, g); keyCaps.forEach((c) => { if (inside(c, b)) taken.add(c); }); });
  }
  const cells = new Map();
  const allKeys = [];
  for (const block of model.blocks) {
    const { a, s } = fits.get(block);
    block.keys.forEach((k) => { cells.set(k.id, cell(k, a, s, g)); allKeys.push(k); });
  }
  const matched = [];
  // per row: the keys in their order on the caps in their order (keeps a row right where the classic layout has
  // other gaps than the drawing); a key the row cannot place keeps the cell test below
  const claims = new Map();
  const claim = (c, id) => claims.set(c, [...(claims.get(c) || []), id]);
  const used = new Set();
  const cuts = new Map();
  const m0 = (g.unit - g.capW) / 2;
  const rowKeys = [];
  g.rows.forEach((row, r) => {
    const K = allKeys.filter((k) => k.r === r && k.h === 1 && !special.has(k.id))
      .map((k) => { const b = cells.get(k.id); return { id: k.id, name: nameKey(keyOf(k.id).keyName), l: b.x + m0, r: b.x + b.w - m0 }; }).sort((p, q) => p.l - q.l);
    // keys the classic layout puts on top of each other (GM and Del of the VANGUARD 99): one after the other
    K.forEach((k, i) => { if (i && k.l < K[i - 1].l + g.unit * 0.3) { const w = k.r - k.l; k.l = K[i - 1].r + 2 * m0; k.r = k.l + w; } });
    rowKeys.push(K);
    const C = keyCaps.filter((c) => !c.kind && c.iso === undefined && c.h < g.capH * 1.5 && Math.abs(c.cy - row.cy) < g.capH * 0.6)
      .sort((p, q) => p.cx - q.cx || p.cy - q.cy).map((c) => ({ c, l: c.x, r: c.x + c.w }));
    const al = alignRow(K, C, g);
    al.forEach(({ keys, caps: cs }) => {
      cs.forEach(({ c }) => used.add(c));
      if (keys.length === 1) {
        out.set(keys[0].id, { caps: cs.map((x) => x.c) }); cs.forEach(({ c }) => claim(c, keys[0].id));
        if (cs.length === 1) matched.push({ r, x: (keys[0].l + keys[0].r) / 2, d: (cs[0].l + cs[0].r - keys[0].l - keys[0].r) / 2 });
        return;
      }
      // several keys on one cap (space bar in LED zones, ISO Shift and < on an ANSI Shift): cut in the ratio of the keys
      const c = cs[0].c, l = keys[0].l, span = keys.at(-1).r - l;
      keys.forEach((k, i) => {
        const x0 = i ? c.x + ((k.l - l) / span) * c.w : c.x, x1 = i < keys.length - 1 ? c.x + ((keys[i + 1].l - l) / span) * c.w : c.x + c.w;
        cuts.set(k.id, { c, x0, x1 });
      });
    });
  });
  // the cells of the keys the rows left out: moved by how far the nearest placed keys (same or next row) sit from
  // their cells
  allKeys.forEach((k) => {
    if (out.has(k.id) || cuts.has(k.id) || special.has(k.id)) return;
    const b = cells.get(k.id), x = b.x + b.w / 2;
    const near = matched.filter((m) => m.r >= k.r - 1 && m.r <= k.r + k.h).sort((p, q) => Math.abs(p.x - x) - Math.abs(q.x - x)).slice(0, 4);
    if (near.length) cells.set(k.id, { ...b, x: b.x + median(near.map((m) => m.d)) });
  });
  const placedYet = (id) => out.has(id) || cuts.has(id) || special.has(id);
  // tall keys (numpad + and Enter, ISO Enter): the free caps whose centre lies in the cell
  allKeys.filter((k) => k.h > 1 && !placedYet(k.id)).forEach((k) => {
    const hit = keyCaps.filter((c) => !used.has(c) && !c.kind && inside(c, cells.get(k.id)));
    hit.forEach((c) => { used.add(c); claim(c, k.id); });
    out.set(k.id, { caps: hit });
  });
  // a key the row left out takes the free caps between its placed neighbours (ANSI \ and Enter on the parts of an
  // ISO Enter, a key the drawing has further aside); several such keys: each the caps nearest to its cell
  g.rows.forEach((row, r) => {
    const K = rowKeys[r];
    const edge = (k, side) => {
      if (cuts.has(k.id)) { const { x0, x1 } = cuts.get(k.id); return side ? x1 : x0; }
      const list = out.get(k.id)?.caps || [];
      return list.length ? (side ? Math.max(...list.map((c) => c.x + c.w)) : Math.min(...list.map((c) => c.x))) : null;
    };
    let i = 0;
    while (i < K.length) {
      if (placedYet(K[i].id)) { i++; continue; }
      let j = i;
      while (j < K.length && !placedYet(K[j].id)) j++;
      const left = i > 0 ? edge(K[i - 1], 1) : -Infinity, right = j < K.length ? edge(K[j], 0) : Infinity;
      const free = keyCaps.filter((c) => !used.has(c) && !(c.kind === 'round' && c.w > g.capW * 1.2) && c.cx > (left ?? -Infinity) && c.cx < (right ?? Infinity)
        && c.y < row.bottom && c.y + c.h > row.top && Math.abs(c.cx - (K[i].l + K[j - 1].r) / 2) < g.unit * (j - i + 2));
      let gapKeys = K.slice(i, j);
      // a roller in a key row (K100 AIR): its keys share the hatched shape, scroll down left
      const roller = free.find((c) => c.kind === 'texture');
      const wheelKeys = gapKeys.filter((k) => /^(wh|rad|w)[+-]$/.test(k.name));
      if (roller && wheelKeys.length > 1) {
        const order = [...wheelKeys].sort((p, q) => (p.name.endsWith('-') ? -1 : 1) - (q.name.endsWith('-') ? -1 : 1));
        order.forEach((k, n) => cuts.set(k.id, { c: roller, x0: roller.x + (n * roller.w) / order.length, x1: roller.x + ((n + 1) * roller.w) / order.length }));
        used.add(roller);
        free.splice(free.indexOf(roller), 1);
        gapKeys = gapKeys.filter((k) => !wheelKeys.includes(k));
      }
      gapKeys.forEach((k) => out.set(k.id, { caps: [] }));
      free.forEach((c) => {
        const k = gapKeys.length === 1 ? gapKeys[0] : [...gapKeys].sort((p, q) => Math.abs((p.l + p.r) / 2 - c.cx) - Math.abs((q.l + q.r) / 2 - c.cx))[0];
        out.get(k.id).caps.push(c); used.add(c); claim(c, k.id);
      });
      // a round button is a key of its own
      gapKeys.forEach((k) => { const p = out.get(k.id); if (p.caps.length > 1 && p.caps.some((c) => c.kind === 'round')) p.caps = [p.caps.sort((x, y) => Math.abs(x.cx - (k.l + k.r) / 2) - Math.abs(y.cx - (k.l + k.r) / 2))[0]]; });
      i = j;
    }
  });
  // still nothing: the key shares a cap that covers most of its cell (ISO # on an ANSI Enter)
  for (const [id, p] of out) {
    if (p.caps.length) continue;
    const b = cells.get(id);
    const cover = keyCaps.find((c) => !c.kind && c.y < b.y + b.h && c.y + c.h > b.y && c.cy >= b.y - g.capH && c.cy <= b.y + b.h + g.capH
      && Math.min(c.x + c.w, b.x + b.w) - Math.max(c.x, b.x) > b.w * 0.5 && Math.abs(c.cy - (b.y + b.h / 2)) < b.h);
    if (cover) { p.caps = [cover]; claim(cover, id); }
  }
  const piece = (c, x0, x1) => {
    const ox0 = x0 <= c.x + 0.5 ? c.o.x : x0, ox1 = x1 >= c.x + c.w - 0.5 ? c.o.x + c.o.w : x1;
    return { x: x0, y: c.y, w: x1 - x0, h: c.h, o: { x: ox0, y: c.o.y, w: ox1 - ox0, h: c.o.h } };
  };
  for (const [id, { c, x0, x1 }] of cuts) { const q = piece(c, x0, x1); out.set(id, { cap: q, o: q.o, whole: c, cut: [x0 <= c.x + 0.5 ? -Infinity : x0, x1 >= c.x + c.w - 0.5 ? Infinity : x1] }); }
  for (const [id, n] of special) out.set(id, n);
  const box = (list, f) => {
    const x0 = Math.min(...list.map((c) => f(c).x)), y0 = Math.min(...list.map((c) => f(c).y));
    return { x: x0, y: y0, w: Math.max(...list.map((c) => f(c).x + f(c).w)) - x0, h: Math.max(...list.map((c) => f(c).y + f(c).h)) - y0 };
  };
  for (const [id, p] of out) {
    if (!p.caps) continue;
    if (p.caps.length) {
      // a cap of several keys is cut at the cell borders (ISO # and Enter on an ANSI Enter)
      const b = cells.get(id);
      const list = p.caps.map((c) => (claims.get(c).length > 1 ? piece(c, Math.max(c.x, b.x), Math.min(c.x + c.w, b.x + b.w)) : c)).filter((c) => c.w > 4);
      const isoGroup = list[0]?.iso;
      const whole = isoGroup !== undefined && list.length === data.iso[isoGroup].parts.length && list.every((c) => c.iso === isoGroup);
      if (list.length) {
        // several caps (ANSI Enter / Shift on an ISO drawing): each lit as drawn, the legend on the biggest
        const parts = whole || list.length < 2 ? null : list;
        const main = parts ? [...parts].sort((x, y) => y.w * y.h - x.w * x.h)[0] : null;
        out.set(id, { cap: box(list, (c) => c), o: box(list, (c) => c.o), d: whole ? data.iso[isoGroup].d : null, isoParts: whole ? list : null, parts, main, round: list.length === 1 && list[0].kind === 'round' });
        continue;
      }
    }
    // nothing drawn there: a cap from the cell, as wide as the drawing's caps sit in theirs
    const b = cells.get(id), m = (g.unit - g.capW) / 2;
    const row = g.rows.find((r) => Math.abs(r.top - b.y) < 1);
    const capTop = median(keyCaps.filter((c) => Math.abs(c.cy - (row?.cy ?? 0)) < g.capH * 0.5).map((c) => c.y)) || b.y + m;
    out.set(id, { cap: { x: b.x + m, y: capTop, w: b.w - 2 * m, h: b.h - (capTop - b.y) - m * 2 }, o: { x: b.x + 2, y: b.y, w: b.w - 4, h: b.h }, drawn: true });
  }
  // top zone: the roller is the hatched shape, the dial the biggest round one (if the layout has them), the logo the
  // widest shape; the buttons left and right of it in order
  const topCaps = caps.filter((c) => c.cy < mainTop - g.capH * 0.2 && c.cy > mainTop - g.unit * 2.2).sort((p, q) => p.cx - q.cx);
  const zoneKeys = [...model.top.left, ...model.top.right];
  let wheelIds = zoneKeys.filter((z) => z.kind === 'wheel').map((z) => z.id);
  // the drawing has a roller, the layout names its keys otherwise (VOL+/-, 🔈 +/-, no name at all): the last two
  // keys of the zone, if their names end in + and - or are empty
  if (!wheelIds.length && (data.wheel || topCaps.some((c) => c.kind === 'texture'))) {
    const tail = zoneKeys.filter((z) => z.kind === 'key' && !named.has(nameKey(keyOf(z.id).keyName))).slice(-2);
    if (tail.length === 2 && tail.every((z) => /(^|[+-])$/.test(nameKey(keyOf(z.id).keyName)))) wheelIds = tail.map((z) => z.id);
  }
  const dialId = zoneKeys.find((z) => z.kind === 'dial')?.id || null;
  const hint = (v) => (v ? { x: v[0], y: v[1], w: v[2], h: v[3] } : null);
  const wheelCap = wheelIds.length ? (hint(data.wheel) || topCaps.filter((c) => c.kind === 'texture').at(-1) || null) : null;
  const dialCap = dialId ? ([...topCaps].filter((c) => c.kind === 'round').sort((p, q) => q.w - p.w)[0] || null) : null;
  // the logo: of the wide shapes the one nearest the middle of the keys (a panel at the side is no logo)
  const keysMid = median(keyCaps.map((c) => c.cx));
  const logoCap = [...topCaps].filter((c) => !c.kind && c.iso === undefined && c.w > g.capW * 2.5).sort((p, q) => Math.abs(p.cx - keysMid) - Math.abs(q.cx - keysMid))[0] || null;
  const mid = logoCap ? logoCap.cx : (data.view[0] + data.view[2] / 2);
  const buttons = topCaps.filter((c) => c !== logoCap && c !== dialCap && c.kind !== 'texture' && c.iso === undefined && !namedCaps.has(c) && c.w <= g.capW * 2.5);
  const left = buttons.filter((c) => c.cx < mid), right = buttons.filter((c) => c.cx > mid);
  const top = { keys: new Map(), logo: null, wheel: [], dial: null, wheelCap, dialCap };
  const put = (id, c) => top.keys.set(id, { cap: c, o: c.o, round: c.kind === 'round' });
  zoneKeys.forEach((z) => { const n = named.get(nameKey(keyOf(z.id).keyName)); if (n) top.keys.set(z.id, n); });
  const plain = (list) => list.filter((z) => z.kind === 'key' && !top.keys.has(z.id) && !wheelIds.includes(z.id)).map((z) => z.id);
  const leftIds = plain(model.top.left), rightIds = plain(model.top.right);
  if (leftIds.length + rightIds.length === left.length + right.length) {
    // as many buttons as keys: in order (the layout may put a key on the other side of the logo than the drawing)
    [...leftIds, ...rightIds].forEach((id, i) => put(id, [...left, ...right][i]));
  } else {
    leftIds.forEach((id, i) => { if (left[i]) put(id, left[i]); });
    // right: from the outside in, the last key on the outermost button
    rightIds.forEach((id, i) => { const c = right[right.length - rightIds.length + i]; if (c) put(id, c); });
  }
  if (model.top.logo.length && logoCap) top.logo = { ids: model.top.logo, cap: logoCap };
  if (wheelCap) top.wheel = wheelIds;
  if (dialCap) top.dial = dialId;
  // what of the top zone found no place in the drawing (dev tools read it from data-fit)
  top.missing = zoneKeys.filter((z) => z.kind === 'key' && !wheelIds.includes(z.id)).map((z) => z.id).filter((id) => !top.keys.has(id))
    .concat(wheelCap ? [] : wheelIds, dialId && !dialCap ? [dialId] : [], model.top.logo.length && !logoCap ? model.top.logo : []);
  return { keys: out, top, grid: g };
}

const CSS = `
  :host { display: block; font-family: 'Barlow', system-ui, sans-serif; }
  .art-kb { position: relative; }
  svg.art { width: 100%; height: auto; display: block; overflow: hidden; }
  .lines { fill: color-mix(in srgb, var(--text, #e6e7e9) 62%, transparent); }
  /* as on the K100: the outer frame of a key and its legend take the LED colour (the colour itself, as the keyboard shows
     it); a key without colour keeps the muted line of the drawing. Cap and skirt stay as drawn */
  .glow path { fill: var(--kc, transparent); fill-rule: evenodd; }
  .k { cursor: pointer; }
  .k .hit { fill: transparent; }
  .k .ring { fill: none; stroke: transparent; stroke-width: 6; }
  .k:hover .ring { stroke: rgba(255,255,255,.28); stroke-width: 3; }
  .k.sel .ring { stroke: var(--accent-hi, #6a7ef0); stroke-width: 6; }
  .k:focus-visible { outline: none; }
  .k:focus-visible .ring { stroke: var(--accent-hi, #6a7ef0); stroke-width: 3; }
  /* calm keys (as the old K100 drawing): the drawn keys with their corner bevels are hidden, every key is two plain rounded
     frames, the outer one in the LED colour */
  .bo, .bc { fill: none; stroke: color-mix(in srgb, var(--text, #e6e7e9) 62%, transparent); stroke-width: 2.15; stroke-linejoin: round; }
  .k .o { fill: none; stroke: var(--kc, color-mix(in srgb, #e6e7e9 62%, #1c1d20)); stroke-width: 2.15; stroke-linejoin: round; transition: stroke-width .12s; }
  .k:hover .o { stroke-width: 3.4; }
  .k.sel .o { stroke: var(--accent-hi, #6a7ef0); stroke-width: 6; }
  .k:focus-visible .o { stroke: var(--accent-hi, #6a7ef0); stroke-width: 3.4; }
  .nocolor .k .o { stroke: color-mix(in srgb, var(--text, #e6e7e9) 62%, transparent); }
  .nocolor .k.sel .o { stroke: var(--accent-hi, #6a7ef0); }
  .k .drawn { fill: none; stroke: var(--kc, color-mix(in srgb, var(--text, #e6e7e9) 62%, #1c1d20)); stroke-width: 2.2; }
  .lbl { width: 100%; height: 100%; display: grid; place-items: center; color: var(--kc, color-mix(in srgb, #e6e7e9 78%, #1c1d20)); font-size: 22px; font-weight: 500;
         line-height: 1.05; text-align: center; pointer-events: none; overflow: hidden; }
  /* the box of a label catches clicks itself: the LOGO word over all logo zones took the left zone's clicks */
  foreignObject { pointer-events: none; }
  .lbl .ki { width: 26px; height: 26px; }
  .lbl .key-stack { display: grid; justify-items: center; gap: 2px; line-height: 1; }
  .lbl .key-stack small { font-size: 16px; }
  .lbl.word { font-size: 16px; white-space: nowrap; }
  .lbl.word.long { font-size: 12.5px; white-space: normal; line-height: 1; padding: 0 3px; }
  .logo-lbl { font-size: 16px; letter-spacing: .25em; }
  .wheel-part { fill: transparent; }
  .led { fill: var(--kc, color-mix(in srgb, rgba(255,255,255,.2) 65%, #1c1d20)); cursor: pointer; }
  .led.sel { stroke: var(--accent-hi, #6a7ef0); stroke-width: 5; }
  .led:focus-visible { outline: none; stroke: var(--accent-hi, #6a7ef0); stroke-width: 3; }
  .nocolor .led { fill: rgba(255,255,255,.2); cursor: default; }
  .nocolor .lbl { color: #b4b6ba; }
  .nocolor .glow { display: none; }
  .nocolor .k.changed .lbl { color: var(--accent-hi, #6a7ef0); }
  .shared { margin: 6px 0 0; font-size: 12px; color: var(--muted, #7d8086); text-align: center; }
  .na path { fill: none; stroke: var(--dim, #4b4e53); stroke-linejoin: round; }
  .na .na-hit { fill: transparent; stroke: none; }
`;

/* SVG markup of the keyboard on its drawing, or null when the layout does not fit it */
export async function artKeyboardHtml(art, model, { keyOf, selKeys, label, colors, changed }) {
  let name = art.name, data = await loadArt(name);
  const family = art.layout ? (String(art.layout).toUpperCase() === 'US' ? 'us' : 'iso') : '';
  if (data?.alt && family && data.layout !== family) {
    const alt = await loadArt(data.alt);
    if (alt) [name, data] = [data.alt, alt];
  }
  if (!data || !model) return null;
  const placed = place(model, data, keyOf);
  if (!placed) return null;
  const [W, H] = data.size, [vx, vy, vw, vh] = data.view;
  const kid = (uid) => +String(uid).split(':')[1];
  // a key whose LED is black (off) has no colour: it is drawn like an unlit key, not as a black one
  const kc = (uid) => { if (!colors) return ''; const k = keyOf(uid); const hex = k.noColor ? 'rgba(255,255,255,.35)' : rgbToHex(k.color); return hex === '#000000' ? '' : `--kc:${hex}`; };
  const cls = (uid) => `${selKeys.has(kid(uid)) ? 'sel' : ''} ${changed?.(kid(uid)) ? 'changed' : ''}`;
  const title = (uid) => esc(keyOf(uid).keyName || 'LED');
  const r = (b, c = '', rx = 6) => `<rect class="${c}" x="${b.x}" y="${b.y}" width="${b.w}" height="${b.h}" rx="${rx}"/>`;
  const lbl = (b, html, extra = '') => {
    const s = String(html);
    const len = s.replace(/<[^>]*>/g, '').replace(/&[#\w]+;/g, 'x').replace(/\s+/g, '').length;
    const word = !extra && !s.includes('key-stack') && len > 1;
    const size = word ? ` word${len > 6 && b.w < placed.grid.capW * 1.5 ? ' long' : ''}` : '';
    return `<foreignObject x="${b.x}" y="${b.y}" width="${b.w}" height="${b.h}"><div xmlns="http://www.w3.org/1999/xhtml" class="lbl ${extra}${size}">${html}</div></foreignObject>`;
  };
  const key = (uid, inner) => `<g class="k ${cls(uid)}" data-key="${kid(uid)}" style="${kc(uid)}" role="button" tabindex="0" aria-label="${title(uid)}"><title>${title(uid)}</title>${inner}</g>`;
  let glow = '', keys = '';
  const grow = (b, n) => ({ x: b.x - n, y: b.y - n, w: b.w + 2 * n, h: b.h + 2 * n });
  // calm keys: every framed cap of the drawing is hidden under a mask and drawn again as two plain rounded frames (flat
  // buttons without a frame of their own, round ones and hatched areas stay as drawn)
  const calmCap = (c) => c && c.grid;
  const rr = (b, rx) => { const q = Math.min(rx, b.w / 2, b.h / 2);
    return `M${b.x + q} ${b.y}H${b.x + b.w - q}A${q} ${q} 0 0 1 ${b.x + b.w} ${b.y + q}V${b.y + b.h - q}A${q} ${q} 0 0 1 ${b.x + b.w - q} ${b.y + b.h}H${b.x + q}A${q} ${q} 0 0 1 ${b.x} ${b.y + b.h - q}V${b.y + q}A${q} ${q} 0 0 1 ${b.x + q} ${b.y}Z`; };
  // the L of an ISO Enter (wide upper part, narrower lower part on the right), its corners rounded like the other keys
  const lFrame = (parts, rx) => {
    const [a, b] = [...parts].sort((p1, p2) => p1.y - p2.y), right = Math.max(a.x + a.w, b.x + b.w);
    const pts = [[a.x, a.y], [right, a.y], [right, b.y + b.h], [b.x, b.y + b.h], [b.x, a.y + a.h], [a.x, a.y + a.h]];
    return pts.map((P, i) => {
      const A = pts[(i + pts.length - 1) % pts.length], B = pts[(i + 1) % pts.length];
      const la = Math.hypot(A[0] - P[0], A[1] - P[1]), lb = Math.hypot(B[0] - P[0], B[1] - P[1]), q = Math.min(rx, la / 2, lb / 2);
      const p1 = [P[0] + (A[0] - P[0]) * q / la, P[1] + (A[1] - P[1]) * q / la], p2 = [P[0] + (B[0] - P[0]) * q / lb, P[1] + (B[1] - P[1]) * q / lb];
      return `${i ? 'L' : 'M'}${p1.join(' ')}Q${P.join(' ')} ${p2.join(' ')}`;
    }).join('') + 'Z';
  };
  const allCaps = shapes(data);
  // the calm keys follow the old K100 drawing (see uniform()): frame and face from its proportions at this pitch
  const cg = allCaps.calm, sc = cg?.s || 1;
  const calm = cg ? allCaps.filter(calmCap) : [];
  const rF = OLD.rFrame * sc, rC = OLD.rFace * sc;
  const frameOf = (o) => ({ x: o.x + cg.inX, y: o.y + cg.inY, w: o.w - 2 * cg.inX, h: o.h - 2 * cg.inY });
  const faceOf = (f) => ({ x: f.x + OLD.side * sc, y: f.y + OLD.top * sc, w: f.w - 2 * OLD.side * sc, h: f.h - (OLD.top + OLD.bottom) * sc });
  const isoFace = (frames) => { const [a, b] = [...frames].sort((p1, p2) => p1.y - p2.y); return [faceOf(a), faceOf(b)]; };
  let base = '', hide = '', hideD = '';
  const isoDone = new Set();
  for (const c of calm) {
    hideD += rr(grow(c.o, 6), 12);
    if (c.iso === undefined) { const f = frameOf(c.o); base += `<path class="bo" d="${rr(f, rF)}"/><path class="bc" d="${rr(faceOf(f), rC)}"/>`; continue; }
    if (isoDone.has(c.iso)) continue;
    isoDone.add(c.iso);
    const parts = allCaps.filter((x) => x.iso === c.iso);
    if (parts.length === 2) { const fr = parts.map((x) => frameOf(x.o)); base += `<path class="bo" d="${lFrame(fr, rF)}"/><path class="bc" d="${lFrame(isoFace(fr), rC)}"/>`; }
  }
  // keys whose frames touch: their hides are joined from centre to centre, the rounded corners of two single hides left
  // the drawn corners between the keys visible (small bumps on the line around a key group, K68 F keys). All in one
  // path (clockwise like rr), so the union gets one soft edge: two on top of each other would dim a case line along it
  const cw = (x, y, w, h) => `M${x} ${y}h${w}v${h}h${-w}Z`;
  for (const a of calm) for (const b of calm) {
    const A = a.o, B = b.o;
    if (B.x > A.x && Math.abs(B.x - A.x - A.w) <= 8 && Math.abs(A.y - B.y) <= 4 && Math.abs(A.h - B.h) <= 4) {
      const y0 = Math.max(A.y, B.y) - 6, y1 = Math.min(A.y + A.h, B.y + B.h) + 6;
      hideD += cw(A.x + A.w / 2, y0, B.x + B.w / 2 - A.x - A.w / 2, y1 - y0);
    }
    const x0 = Math.max(A.x, B.x), x1 = Math.min(A.x + A.w, B.x + B.w);
    if (B.y > A.y && Math.abs(B.y - A.y - A.h) <= 8 && x1 - x0 > A.w / 3) {
      hideD += cw(x0 - 6, A.y + A.h / 2, x1 - x0 + 12, B.y + B.h / 2 - A.y - A.h / 2);
    }
  }
  if (hideD) hide += `<path d="${hideD}"/>`;
  // the frame line of a key: a ring from just outside its outer edge to 4 px inside (the line is up to 3 px wide)
  const box = (b) => `M${b.x} ${b.y}h${b.w}v${b.h}h${-b.w}Z`;
  const lShape = (a, b) => `M${a.x} ${a.y}H${Math.max(a.x + a.w, b.x + b.w)}V${b.y + b.h}H${b.x}V${a.y + a.h}H${a.x}Z`;
  const ring = (rects) => (rects.length === 2 && rects[1].x > rects[0].x + 1 && rects[1].y > rects[0].y + 1
    ? lShape(grow(rects[0], 1.5), grow(rects[1], 1.5)) + lShape(grow(rects[0], -4), grow(rects[1], -4))
    : rects.map((o) => box(grow(o, 1.5)) + box(grow(o, -4))).join(''));
  const outline = (rects) => (rects.length === 2 && rects[1].x > rects[0].x + 1 && rects[1].y > rects[0].y + 1
    ? lShape(grow(rects[0], 3), grow(rects[1], 3)) : rects.map((o) => rr(grow(o, 3), 6 * sc + 3)).join(''));
  const circle = (c, n) => { const rr = Math.min(c.w, c.h) / 2 + n, cx = c.x + c.w / 2, cy = c.y + c.h / 2; return `M${cx - rr} ${cy}a${rr} ${rr} 0 1 0 ${2 * rr} 0a${rr} ${rr} 0 1 0 ${-2 * rr} 0Z`; };
  const one = (uid, p, text) => {
    if (p.poly) {
      // a shape of its own (side key, part of a control ring): all its lines take the colour
      const d = `M${p.poly.map((q) => q.join(' ')).join('L')}Z`;
      glow += `<path data-glow="${kid(uid)}" style="${kc(uid)}" d="${d}"/>`;
      keys += key(uid, `<path class="hit" d="${d}"/><path class="ring" d="${d}"/>`);
      return;
    }
    if (p.round) {
      // round button: the edge of the circle takes the colour
      glow += `<path data-glow="${kid(uid)}" style="${kc(uid)}" d="${circle(p.cap, 3)}${circle(p.cap, -3)}"/>`;
      keys += key(uid, `<path class="hit" d="${circle(p.cap, 2)}"/><path class="ring" d="${circle(p.cap, 1)}"/>${lbl(p.cap, text)}`);
      return;
    }
    const frames = p.d ? p.isoParts.map((c) => c.o) : p.parts ? p.parts.map((c) => c.o) : [p.o];
    // (a key on one cap carries a copy of its box: the drawing's cap is the one at the same place)
    const capList = p.d ? p.isoParts : p.parts ? p.parts : p.whole ? [p.whole] : [allCaps.find((c) => c.x === p.cap.x && c.y === p.cap.y && c.w === p.cap.w && c.h === p.cap.h)];
    if (cg && p.whole && calmCap(p.whole)) {
      // one of several keys on one cap (LED zones of a space bar): its stretch of the cap's frame
      const f = frameOf(p.whole.o), face = faceOf(f), [x0, x1] = p.cut;
      const a = Math.max(x0, f.x - 20), b = Math.min(x1, f.x + f.w + 20), clip = `kb-cut-${kid(uid)}`;
      const part = { x: Math.max(x0, face.x), y: face.y, w: Math.min(x1, face.x + face.w) - Math.max(x0, face.x), h: face.h };
      keys += key(uid, `<clipPath id="${clip}"><rect x="${a}" y="${f.y - 20}" width="${b - a}" height="${f.h + 40}"/></clipPath>${r(p.o, 'hit', 0)}<path class="o" clip-path="url(#${clip})" d="${rr(f, rF)}"/>${lbl(part, text)}`);
      return;
    }
    if (cg && !p.drawn && !p.whole && capList.length && capList.every((c) => c && !c.kind && !c.grid)) {
      // a flat button (off the key grid: next to the dial, media keys): one rounded shape in the LED colour, as on the
      // old K100; its own drawn lines are hidden, the panel around it stays
      const fr = capList.map((c) => ({ x: c.x, y: c.y, w: c.w, h: c.h }));
      fr.forEach((b) => { hide += `<path d="${rr(grow(b, 5), OLD.rFlat * sc + 5)}"/>`; });
      keys += key(uid, `${r(p.o, 'hit', 0)}<path class="o" d="${fr.map((b) => rr(b, OLD.rFlat * sc)).join('')}"/>${lbl(p.main || p.cap, text)}`);
      return;
    }
    if (cg && (p.drawn || capList.every(calmCap))) {
      // calm key: its outer frame in the LED colour (hover and selection on it); a key the drawing has no cap for gets its
      // face too. The legend sits in the face.
      const fr = p.drawn ? [p.o] : frames.map(frameOf);
      const frame = p.d && fr.length === 2 ? lFrame(fr, rF) : fr.map((o) => rr(o, rF)).join('');
      const face = p.drawn ? p.cap : fr.length === 1 ? faceOf(fr[0]) : null;
      const isoF = p.d && fr.length === 2 ? isoFace(fr)[0] : null;
      const labelBox = isoF ? { x: isoF.x + isoF.w * 0.25, y: isoF.y, w: isoF.w * 0.75, h: isoF.h } : p.main || face || p.cap;
      keys += key(uid, `${r(p.o, 'hit', 0)}${p.drawn ? `<path class="bc" d="${rr(p.cap, rC)}"/>` : ''}<path class="o" d="${frame}"/>${lbl(labelBox, text)}`);
      return;
    }
    glow += `<path data-glow="${kid(uid)}" style="${kc(uid)}" d="${ring(frames)}"/>`;
    // hover and selection outline the key's outer frame (the whole key), not its cap face
    const shape = `<path class="ring" d="${outline(frames)}"/>`;
    const labelBox = p.d ? { x: p.cap.x + p.cap.w * 0.25, y: p.cap.y, w: p.cap.w * 0.75, h: p.cap.h / 2 } : p.main || p.cap;
    keys += key(uid, `${r(p.o, 'hit', 0)}${p.drawn ? r(p.cap, 'drawn') : ''}${shape}${lbl(labelBox, text)}`);
  };
  for (const [uid, p] of placed.keys) one(uid, p, label(keyOf(uid).keyName));
  for (const [uid, p] of placed.top.keys) one(uid, p, label(keyOf(uid).keyName));
  if (placed.top.logo) {
    // the logo LED(s): a neutral placeholder on the panel between the buttons; several LEDs split it
    const { ids, cap } = placed.top.logo, part = cap.w / ids.length;
    ids.forEach((uid, i) => {
      const b = { x: cap.x + i * part, y: cap.y, w: part, h: cap.h };
      glow += `<path data-glow="${kid(uid)}" style="${kc(uid)}" d="${ring([grow(b, 3)])}"/>`;
      keys += key(uid, `${r(b, 'hit', 0)}${r(b, 'ring')}${i === Math.floor((ids.length - 1) / 2) ? lbl({ x: cap.x, y: cap.y, w: cap.w, h: cap.h }, 'LOGO', 'logo-lbl') : ''}`);
    });
  }
  if (placed.top.dial) {
    // the dial: its outer edge takes the colour
    const c = placed.top.dialCap, uid = placed.top.dial;
    glow += `<path data-glow="${kid(uid)}" style="${kc(uid)}" d="${circle(c, 4)}${circle(c, -4)}"/>`;
    keys += key(uid, `<path class="hit" d="${circle(c, 2)}"/><path class="ring" d="${circle(c, 1)}"/>`);
  }
  if (placed.top.wheel.length) {
    // the roller in halves: scroll down left, up right
    const { x, y, w, h } = placed.top.wheelCap, part = w / placed.top.wheel.length;
    const down = (uid) => /-\s*$/.test(lname(keyOf(uid)));
    // without + and - in the names the layout order is up, down (as everywhere else)
    const order = placed.top.wheel.some(down) ? [...placed.top.wheel].sort((a, b) => (down(a) ? -1 : 1) - (down(b) ? -1 : 1)) : [...placed.top.wheel].reverse();
    order.forEach((uid, i) => {
      const b = { x: x + i * part, y, w: part, h };
      glow += `<path data-glow="${kid(uid)}" style="${kc(uid)}" d="${ring([grow(b, 3)])}"/>`;
      keys += key(uid, `${r(b, 'wheel-part', 0)}${r(b, 'ring', 4)}`);
    });
  }
  // controls the driver does not know (hints.json "inactive", the GALLEON 100 SD's Stream Deck keys, dials and display): drawn
  // calm like the keys, but grey and without a function; their drawn lines are hidden
  let na = '';
  const naTitle = esc(t('kb.notSupported'));
  for (const c of allCaps.na) {
    const face = { x: c.x, y: c.y, w: c.w, h: c.h };
    let d;
    if (c.kind === 'round') {
      hide += `<path d="${circle(face, 10)}"/>`;
      d = circle(face, 7) + circle(face, 2.5);
    } else if (c.w > c.h * 1.5) {
      // a display: its frame and the screen in it
      hide += `<path d="${rr(grow(c.o, 2), 6)}"/>`;
      d = rr(grow(c.o, -1), rF) + rr(face, 3 * sc);
    } else {
      hide += `<path d="${rr(grow(face, 7), 10)}"/>`;
      d = rr(grow(face, 2), rF) + rr(grow(face, -5), rC);
    }
    na += `<g class="na"><title>${naTitle}</title><path class="na-hit" d="${d}"/><path d="${d}"/></g>`;
  }
  // LEDs outside the keys (light bar, side strips): as on the K100, outside the case, evenly along the lines of hints.json "leds"
  // per side (the lines run along the case edge; the bars go this far out from it, the picture grows where they leave it)
  let leds = '';
  const pad = { top: 0, left: 0, right: 0, bottom: 0 };
  const outside = (side, [x0, y0, x1, y1]) => side === 'top' ? [x0, y0 - LED_OUT, x1, y1 - LED_OUT]
    : side === 'bottom' ? [x0, y0 + LED_OUT, x1, y1 + LED_OUT]
    : side === 'left' ? [x0 - LED_OUT, y0, x1 - LED_OUT, y1] : [x0 + LED_OUT, y0, x1 + LED_OUT, y1];
  const room = (side, [x0, y0]) => Math.max(0, side === 'top' ? vy - (y0 - LED_W) : side === 'bottom' ? y0 + LED_W - (vy + vh)
    : side === 'left' ? vx - (x0 - LED_W) : x0 + LED_W - (vx + vw));
  for (const side of ['top', 'left', 'right', 'bottom']) {
    const list = model.side[side] || [], lines = (data.leds?.[side] || []).map((l) => outside(side, l));
    if (!list.length || !lines.length) continue;
    if (colors) pad[side] = Math.max(...lines.map((l) => room(side, l)));   // the bars are only drawn with the colours
    const lens = lines.map(([x0, y0, x1, y1]) => Math.hypot(x1 - x0, y1 - y0)), total = lens.reduce((a, b) => a + b, 0);
    let used = 0;
    lines.forEach(([x0, y0, x1, y1], li) => {
      const n = li === lines.length - 1 ? list.length - used : Math.round((list.length * lens[li]) / total);
      // as on the K100: one thick bar per LED with a gap to the next (a light bar along a drawn edge)
      for (let j = 0; j < n; j++) {
        const uid = list[used + j], len = lens[li] / n, cut = Math.min(LED_GAP, len * 0.3) / 2 / lens[li];
        const f0 = j / n + cut, f1 = (j + 1) / n - cut;
        const ax = x0 + (x1 - x0) * f0, ay = y0 + (y1 - y0) * f0, bx = x0 + (x1 - x0) * f1, by = y0 + (y1 - y0) * f1;
        const b = { x: Math.min(ax, bx) - LED_W / 2, y: Math.min(ay, by) - LED_W / 2, w: Math.abs(bx - ax) + LED_W, h: Math.abs(by - ay) + LED_W };
        leds += `<rect class="led ${selKeys.has(kid(uid)) ? 'sel' : ''}" data-key="${kid(uid)}" data-led x="${b.x}" y="${b.y}" width="${b.w}" height="${b.h}" rx="${LED_W / 2}" style="${kc(uid)}" role="button" tabindex="0" aria-label="${title(uid)}"><title>${title(uid)}</title></rect>`;
      }
      used += n;
    });
  }
  const src = `/static/ui/img/art/${esc(name)}.webp`;
  const fit = {
    drawn: [...placed.keys].filter(([, p]) => p.drawn).map(([uid]) => keyOf(uid).keyName || uid),
    top: placed.top.missing.map((uid) => keyOf(uid).keyName || uid),
    leds: ['top', 'left', 'right', 'bottom'].filter((side) => model.side[side]?.length && !data.leds?.[side]).map((side) => `${side}:${model.side[side].length}`)
  };
  const shared = (art.from ? `<p class="shared">${esc(t('kb.sharedDrawing', { model: art.from }))}</p>` : '')
    + (na ? `<p class="shared">${esc(t('kb.inactiveNote'))}</p>` : '');
  // lines of the calm keys as thick as on the old K100, relative to the key size
  const lw = (n) => +(n * sc).toFixed(2);
  const calmCss = `.bo, .bc, .k .o, .na path { stroke-width: ${lw(OLD.stroke)}; } .k:hover .o, .k:focus-visible .o { stroke-width: ${lw(3.4)}; } .k.sel .o { stroke-width: ${lw(6)}; }`;
  return `<style>${CSS}${calmCss}</style><div class="art-kb"><svg class="art ${colors ? '' : 'nocolor'}" viewBox="${vx - pad.left} ${vy - pad.top} ${vw + pad.left + pad.right} ${vh + pad.top + pad.bottom}" role="group" aria-label="${esc(art.from || art.name)}" data-fit="${esc(JSON.stringify(fit))}">
    <defs><mask id="kb-lines" maskUnits="userSpaceOnUse" x="0" y="0" width="${W}" height="${H}"><image href="${src}" x="0" y="0" width="${W}" height="${H}"/></mask>
      <mask id="kb-calm" maskUnits="userSpaceOnUse" x="0" y="0" width="${W}" height="${H}"><rect x="0" y="0" width="${W}" height="${H}" fill="#fff"/><g fill="#000">${hide}</g></mask></defs>
    <g mask="url(#kb-calm)"><rect class="lines" x="0" y="0" width="${W}" height="${H}" mask="url(#kb-lines)"/>
    <g class="glow" mask="url(#kb-lines)">${glow}</g></g>
    <g class="calm">${base}</g>
    <g class="inactive">${na}</g>
    <g class="keys">${keys}</g>
    ${colors ? `<g class="leds">${leds}</g>` : ''}
  </svg>${shared}</div>`;
}
