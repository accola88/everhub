// Placeholder drawing for mice without a drawing of their own (mouse-studio.js uses it when DRAWINGS has no entry for the template).
// One generic mouse (static/ui/img/mouse-placeholder.svg: top view and side view, no brand shapes) that is put together for each
// mouse from what it really has: only the shapes of its buttons are kept, extra buttons get shapes of their own, and every drawn
// button gets a callout. Lighting: only the zones the mouse has are kept and can be coloured.
// Own drawings stay untouched: a model with an entry in DRAWINGS never gets here.
export const PLACEHOLDER = '/static/ui/img/mouse-placeholder.svg';

const NS = 'http://www.w3.org/2000/svg';

/* ------------------------------------------------------------- buttons ------------------------------------------------------------- */
// The name the driver gives a button (KeyAssignment[bit].name) -> its place on the drawing. Meaning, not the bit, decides: the same
// bit is "Back" on one mouse and "Forward" on the next. "Left Tilt" / "Right Tilt" are the wheel's tilt, "Tilt Left" / ... the tilt
// of the whole mouse. What is not listed (a name a future driver brings) becomes an extra button.
export const SLOT_OF = {
  'Left Button': 'left', 'Right Button': 'right', 'Middle Button': 'wheel',
  'Scroll Left': 'wheelL', 'Left Tilt': 'wheelL', 'Scroll Right': 'wheelR', 'Right Tilt': 'wheelR',
  'Forward': 'fwd', 'Forward Button': 'fwd', 'Left Forward': 'fwd', 'Back': 'back', 'Back Button': 'back', 'Left Back': 'back',
  'Right Forward': 'fwdR', 'Right Back': 'backR',
  'DPI': 'dpi', 'DPI Button': 'dpi', 'DPI Toggle': 'dpi', 'DPI +': 'dpiUp', 'DPI Up': 'dpiUp', 'DPI -': 'dpiDown', 'DPI Down': 'dpiDown',
  'Sniper': 'sniper',
  'Profile': 'prof', 'Profile Button': 'prof', 'Profile Switch': 'prof', 'Profile Up': 'profUp', 'Profile Down': 'profDown',
  'Tilt Front': 'tiltF', 'Tilt Back': 'tiltB', 'Tilt Left': 'tiltL', 'Tilt Right': 'tiltR'
};
export const isSideKey = (n) => /^Side Button \d+$/.test(n) || /^Side (Front|Back) (Up|Down)$/.test(n);

// Shapes of a place (ids in the SVG) and where its callout starts (top view: drawing coordinates, view 'side': relative to the side view).
// side = where the label goes: l / r = column left / right of the view, t / b = above / below, tl tr bl br = line up / down and then sideways.
const SLOTS = {
  left: { ids: ['taste-links'], at: [470, 300], side: 'l' },
  right: { ids: ['taste-rechts'], at: [730, 300], side: 'r' },
  wheel: { ids: ['mausrad', 'mausrad-seitlich'], at: [600, 222], side: 't' },
  wheelL: { ids: ['mausrad-links'], at: [570, 280], side: 'l' },
  wheelR: { ids: ['mausrad-rechts'], at: [630, 280], side: 'r' },
  dpiUp: { ids: ['dpi-hoch'], at: [600, 370], side: 'l' },
  dpi: { ids: ['dpi-taste'], at: [600, 400], side: 'r' },
  dpiDown: { ids: ['dpi-runter'], at: [600, 430], side: 'r' },
  profDown: { ids: ['profil-runter'], at: [548, 532], side: 'l' },
  prof: { ids: ['profil-taste'], at: [600, 532], side: 'l' },
  profUp: { ids: ['profil-hoch'], at: [652, 532], side: 'r' },
  fwdR: { ids: ['daumen-oben-rechts-vorne'], at: [853, 509], side: 'r' },
  backR: { ids: ['daumen-oben-rechts-hinten'], at: [853, 606], side: 'r' },
  tiltF: { ids: ['kipp-vorne'], at: [600, 46], side: 't', up: 70 },
  tiltB: { ids: ['kipp-hinten'], at: [600, 1166], side: 'b', up: 70 },
  tiltL: { ids: ['kipp-links'], at: [274, 640], side: 'l' },
  tiltR: { ids: ['kipp-rechts'], at: [926, 640], side: 'r' },
  fwd: { ids: ['daumen-vorne', 'daumen-oben-vorne'], view: 'side', at: [536, 171], side: 'tl' },
  back: { ids: ['daumen-hinten', 'daumen-oben-hinten'], view: 'side', at: [678, 183], side: 'tr' },
  sniper: { ids: ['sniper-taste'], view: 'side', at: [523, 229], side: 'bl' }
};
const TOP_BODY = [320, 100, 880, 1115];   // top view with the zones around it: x0, y0, x1, y1
const SIDE_TOP = -20, SIDE_BOT = 360;     // the side view (width 960) reaches from SIDE_TOP to SIDE_BOT, the zone below it included
// the callouts in px as shown (the layout turns them into drawing units for the size the drawing is shown at)
const LINE_PX = 50;                       // one label (two lines) and the room to the next
const PAD_PX = 22;                        // label: padding (16) and some room
const NUDGE_PX = 10;                      // lines of buttons at the same height run this far apart
const OUT_PX = 16;                        // a line leaves its view by this much before it turns
const REF_PX = 24;                        // the level piece of a line right before its label
const GAP_PX = 96;                        // free room between the top view with its labels and the side view with its labels
// where the labels go around the two views (the placeholder's; msart.js passes the same for a model drawing):
// top = top view with its zones (x0, y0, x1, y1), h = height of the top view itself (it is shown TOP_PX high), side = width and the band
// of the side view relative to where it is put
const PH_GEOM = { top: TOP_BODY, h: TOP_BODY[3] - TOP_BODY[1], side: { w: 960, top: SIDE_TOP, bot: SIDE_BOT } };

const pillPath = (x0, y0, x1, y1, r) => {
  r = Math.min(r, (x1 - x0) / 2, (y1 - y0) / 2);
  return `M${x0 + r} ${y0}H${x1 - r}Q${x1} ${y0} ${x1} ${y0 + r}V${y1 - r}Q${x1} ${y1} ${x1 - r} ${y1}H${x0 + r}Q${x0} ${y1} ${x0} ${y1 - r}V${y0 + r}Q${x0} ${y0} ${x0 + r} ${y0}Z`;
};

// Shapes for what has no fixed place in the file: the side keys (a grid sized to their count, one column up to six, else two) and the
// extra buttons (a row on the palm). Each: its box and where its callout starts.
function sideCluster(n) {
  const cols = n <= 6 ? 1 : 2, rows = Math.ceil(n / cols);
  const w = cols === 1 ? 128 : 96, h = cols === 1 ? 32 : 30, pitch = cols === 1 ? 38 : 36, gap = 10;
  const x0 = cols === 1 ? 330 : 290, top = 200 - (rows * pitch) / 2 + (pitch - h) / 2;
  return Array.from({ length: n }, (_, i) => {
    const c = Math.floor(i / rows), r = i % rows, x = x0 + c * (w + gap), y = top + r * pitch;
    return { box: [x, y, x + w, y + h], col: c, at: [c === 0 ? x : x + w, y + h / 2] };
  });
}
const EXTRA_MAX = 4;
function extraRow(n) {
  return Array.from({ length: n }, (_, i) => {
    const cx = 600 + (i - (n - 1) / 2) * 58;
    return { box: [cx - 22, 574, cx + 22, 596], at: [cx, 585], side: n === 1 || i >= n / 2 ? 'r' : 'l' };
  });
}

// Which place each button takes: { slots: { slot: key }, side: [keys by bit], extra: [keys], rest: [keys without a place] }.
// A second button for a place that is taken, and every name that is not known, becomes an extra button.
export function assignSlots(ka) {
  const r = { slots: {}, side: [], extra: [], rest: [] };
  Object.keys(ka || {}).sort((a, b) => a - b).forEach((k) => {
    const name = ka[k].name || '', slot = SLOT_OF[name];
    if (isSideKey(name)) r.side.push(k);
    else if (slot && !r.slots[slot]) r.slots[slot] = k;
    else r.extra.push(k);
  });
  r.rest = r.extra.splice(EXTRA_MAX);
  return r;
}

const parse = (text) => new DOMParser().parseFromString(text, 'image/svg+xml');
const byId = (doc, id) => doc.querySelector(`#${id}`);
const drop = (doc, ids) => ids.forEach((id) => byId(doc, id)?.remove());
function addShapes(doc, hostId, prefix, list) {
  const host = byId(doc, hostId);
  list.forEach((s, i) => {
    const p = doc.createElementNS(NS, 'path');
    p.setAttribute('id', `${prefix}-${i + 1}`);
    p.setAttribute('fill', 'transparent'); p.setAttribute('pointer-events', 'visibleFill');
    p.setAttribute('d', pillPath(...s.box, 9));
    host.appendChild(p);
  });
}
const finish = (doc, vb) => { doc.documentElement.setAttribute('viewBox', `${vb.x} ${vb.y} ${vb.w} ${vb.h}`); return new XMLSerializer().serializeToString(doc.documentElement); };

// The SVG for the buttons the mouse has, plus the callouts. ka = KeyAssignment, label(key) = { name, text } (for the size of the labels).
// Returns { svg, vb, parts, callouts, rest } in the shape of the entries of DRAWINGS: parts = shapes per button, callouts = line points
// and label side per button; rest = buttons the drawing has no place for.
export function placeholderKeys(svgText, ka, label) {
  const doc = parse(svgText), a = assignSlots(ka);
  doc.querySelectorAll('.zonen').forEach((z) => z.remove());   // the zones belong to the lighting page
  Object.entries(SLOTS).forEach(([slot, s]) => { if (!a.slots[slot]) drop(doc, s.ids); });
  const cluster = sideCluster(a.side.length), extras = extraRow(a.extra.length);
  addShapes(doc, 'seitentasten', 'seitentaste', cluster);
  addShapes(doc, 'zusatztasten', 'zusatztaste', extras);

  const parts = {}, items = [];
  Object.entries(a.slots).forEach(([slot, key]) => { parts[key] = SLOTS[slot].ids.filter((id) => byId(doc, id)); items.push({ key, ...SLOTS[slot] }); });
  a.side.forEach((key, i) => { parts[key] = [`seitentaste-${i + 1}`]; items.push({ key, view: 'side', at: cluster[i].at, side: cluster[i].col === 0 ? 'l' : 'r' }); });
  a.extra.forEach((key, i) => { parts[key] = [`zusatztaste-${i + 1}`]; items.push({ key, at: extras[i].at, side: extras[i].side }); });
  // the wheel's label goes above the mouse, unless the arrow for tilting the mouse forward is there (then to the right)
  if (a.slots.tiltF) items.forEach((it) => { if (it.key === a.slots.wheel) it.side = 'r'; });

  const lay = arrange(items, label, PH_GEOM);
  byId(doc, 'seitenansicht').setAttribute('transform', `translate(${lay.x0} ${lay.y0})`);
  return { svg: finish(doc, lay.vb), vb: lay.vb, parts, callouts: lay.callouts, rest: a.rest };
}

/* --------------------------------------------------------- callout layout --------------------------------------------------------- */
// As for labelled drawings in technical documentation: the labels stand outside the views in the order of their buttons; beside the top
// view every line runs level out of the view, turns by 45 degrees to its label and meets it level; above and below the side view it runs
// straight out and turns once. Lines never cross. The side view stands right of the top view at the same height (centred), with free
// room between the two.
function spread(ys, pitch) {
  const y = ys.slice();
  for (let n = 0; n < 300; n++) {
    let moved = false;
    for (let i = 1; i < y.length; i++) {
      const gap = y[i] - y[i - 1];
      if (gap < pitch - 0.5) { const d = (pitch - gap) / 2; y[i - 1] -= d; y[i] += d; moved = true; }
    }
    if (!moved) break;
  }
  return y;
}
const labelPx = (l) => Math.min(240, Math.max((l.name || '').length * 6.4, (l.text || '').length * 5.9) + PAD_PX);   // measured: 13 px name, 12 px text

// Every mouse is drawn at the same size: the top view TOP_PX high (as the SABRE v3 drawing was); the stage is as wide as the drawings
// with their labels need (vb.maxW).
const TOP_PX = 312;
export function arrange(items, label, g) {
  const s = TOP_PX / g.h, out = place(items, label, s, g);
  out.vb.maxW = Math.round(out.vb.w * s);
  return out;
}

function place(items, label, s, g) {
  const px = (v) => v / s, view = (it) => it.view || 'top', TOP = g.top, SW = g.side.w;
  const H = px(LINE_PX), OUT = px(OUT_PX), REF = px(REF_PX), wOf = (it) => labelPx(label(it.key)) / s;
  const callouts = {}, rects = { top: [], side: [] };
  const put = (it, pts, side) => {
    callouts[it.key] = { pts, side };
    const [x, y] = pts[pts.length - 1], w = wOf(it);
    rects[view(it)].push(side === 't' ? [x - w / 2, y - H, x + w / 2, y] : side === 'b' ? [x - w / 2, y, x + w / 2, y + H]
      : side === 'l' ? [x - w, y - H / 2, x, y + H / 2] : [x, y - H / 2, x + w, y + H / 2]);
  };
  // a column of labels beside a view (box): a line runs level from its button out of the view, turns by 45 degrees to the height of
  // its label and runs level into it. The labels keep the order of their buttons, one label apart: no two lines cross. Buttons at the
  // same height get lines a little apart (the outer one above).
  const column = (col, box, side, abs) => {
    if (!col.length) return;
    const dir = side === 'l' ? -1 : 1, sorted = [...col].sort((p, q) => abs(p)[1] - abs(q)[1] || dir * (abs(q)[0] - abs(p)[0]));
    const xs = sorted.map((it) => abs(it)[0]);
    const E = side === 'l' ? Math.min(box[0], ...xs) - OUT : Math.max(box[2], ...xs) + OUT;
    const hy = spread(sorted.map((it) => abs(it)[1]), px(NUDGE_PX)), ys = spread(hy, H);
    const C = E + dir * (Math.max(0, ...ys.map((y, i) => Math.abs(y - hy[i]))) + REF);
    sorted.forEach((it, i) => {
      const [ax, ay] = abs(it), pts = [[ax, ay]];
      if (Math.abs(hy[i] - ay) > 0.5) pts.push([ax + dir * Math.abs(hy[i] - ay), hy[i]]);
      if (Math.abs(ys[i] - hy[i]) > 0.5) pts.push([E, hy[i]], [E + dir * Math.abs(ys[i] - hy[i]), ys[i]]);
      pts.push([C, ys[i]]);
      put(it, pts, side);
    });
  };
  // a label above / below a view (it spans a..b around its height y, x0..x1 across) moves further out until it is clear of the labels and
  // lines of that view that are already placed
  const clear = (v, keys, x0, x1, y, a, b, up) => {
    const near = (l, r) => r > x0 - px(8) && l < x1 + px(8), gap = px(8);
    const boxes = [...rects[v], ...keys.filter((k) => callouts[k]).flatMap((k) => {
      const p = callouts[k].pts;
      return p.slice(1).map((q, i) => [Math.min(p[i][0], q[0]), Math.min(p[i][1], q[1]), Math.max(p[i][0], q[0]), Math.max(p[i][1], q[1])]);
    })].filter((r) => near(r[0], r[2]));
    if (up) return Math.min(y, ...boxes.filter((r) => r[1] < y + b).map((r) => r[1] - b - gap));
    return Math.max(y, ...boxes.filter((r) => r[3] > y + a).map((r) => r[3] - a + gap));
  };
  // top view: columns left and right, the wheel (or the arrow for tilting forward / back) straight up / down out of the view
  ['l', 'r'].forEach((side) => column(items.filter((it) => view(it) === 'top' && it.side === side), TOP, side, (it) => it.at));
  const topKeys = items.filter((it) => view(it) === 'top').map((it) => it.key);
  items.filter((it) => view(it) === 'top' && (it.side === 't' || it.side === 'b')).forEach((it) => {
    const [ax, ay] = it.at, w = wOf(it), up = it.side === 't';
    const y = up ? Math.min(ay - (it.up ?? 0), TOP[1] - OUT) : Math.max(ay + (it.up ?? 0), TOP[3] + OUT);
    put(it, [[ax, ay], [ax, clear('top', topKeys, ax - w / 2, ax + w / 2, y, up ? -H : 0, up ? 0 : H, up)]], it.side);
  });
  // labels stacked above / below the side view (tl, tr, bl, br): a line leaves the view straight up (down) and turns away from the
  // middle into its label; the outermost button gets the label nearest to the view, so no two lines cross; buttons straight above each
  // other get lines a little apart and their labels in the same order (the upper one above). This needs no room beside the view.
  const stack = (group, box, abs, up, dir) => {
    if (!group.length) return;
    const sorted = [...group].sort((p, q) => {
      const dx = abs(q)[0] - abs(p)[0];
      return Math.abs(dx) >= px(NUDGE_PX) ? dir * dx : (up ? abs(q)[1] - abs(p)[1] : abs(p)[1] - abs(q)[1]);
    });
    const hx = spread(sorted.map((it) => -dir * abs(it)[0]), px(NUDGE_PX)).map((v) => -dir * v);
    const lx = (dir < 0 ? Math.min(...hx) : Math.max(...hx)) + dir * px(36), w = Math.max(...sorted.map(wOf)), n = sorted.length;
    const y0 = clear('side', sideKeys, dir < 0 ? lx - w : Math.min(...hx), dir < 0 ? Math.max(...hx) : lx + w,
      up ? box[1] - px(30) : box[3] + px(30), up ? -(n - 0.5) * H : -H / 2, up ? H / 2 : (n - 0.5) * H, up);
    sorted.forEach((it, i) => {
      const [ax, ay] = abs(it), ly = y0 + (up ? -i : i) * H, d = Math.abs(hx[i] - ax), pts = [[ax, ay]];
      if (d > 0.5) pts.push([hx[i], ay + (up ? -d : d)]);
      pts.push([hx[i], ly], [lx, ly]);
      put(it, pts, dir < 0 ? 'l' : 'r');
    });
  };
  // side view at (x0, y0): columns beside it (the placeholder's side keys) and the stacks above and below it
  const side = items.filter((it) => view(it) === 'side'), sideKeys = side.map((it) => it.key);
  const laySide = (x0, y0) => {
    rects.side = [];
    sideKeys.forEach((k) => delete callouts[k]);
    const abs = (it) => [it.at[0] + x0, it.at[1] + y0], box = [x0, y0 + g.side.top, x0 + SW, y0 + g.side.bot];
    ['l', 'r'].forEach((sd) => column(side.filter((it) => it.side === sd), box, sd, abs));
    ['tl', 'tr', 'bl', 'br'].forEach((sd) => stack(side.filter((it) => it.side === sd), box, abs, sd[0] === 't', sd[1] === 'l' ? -1 : 1));
    return box;
  };
  const ends = (list, k) => list.flatMap((r) => [r[k], r[k + 2]]);
  const ptsX = (keys) => keys.flatMap((k) => callouts[k].pts.map(([x]) => x));
  const topRight = Math.max(TOP[2], ...ends(rects.top, 0), ...ptsX(Object.keys(callouts)));
  // the side view centred on the height of the top view; first laid out at x 0 to know how far its labels reach to the left
  const y0 = (TOP[1] + TOP[3]) / 2 - (g.side.top + g.side.bot) / 2;
  let body = laySide(0, y0);
  const reachL = Math.min(body[0], ...ends(rects.side, 0), ...ptsX(sideKeys));
  const x0 = topRight + px(GAP_PX) - reachL;
  body = laySide(x0, y0);
  // frame: both views, the start of every line and every label
  const all = [TOP, body, ...rects.top, ...rects.side];
  Object.values(callouts).forEach((c) => c.pts.forEach(([x, y]) => all.push([x - 20, y - 20, x + 20, y + 20])));
  const m = 24, ax = Math.min(...all.map((r) => r[0])) - m, ay = Math.min(...all.map((r) => r[1])) - m;
  const vb = { x: Math.round(ax), y: Math.round(ay), w: Math.round(Math.max(...all.map((r) => r[2])) + m - ax), h: Math.round(Math.max(...all.map((r) => r[3])) + m - ay) };
  return { callouts, x0, y0, vb };
}

/* ------------------------------------------------------------ lighting zones ------------------------------------------------------------ */
// Zone name of the driver (DeviceProfile.ZoneColors[].Name) -> the zone shapes of the drawing; names with a number take the shape with that
// number. A zone without a counterpart (a name a future driver brings) stays in the list only.
const ZONE_RULES = [
  [/^logo$/i, () => ['zone-logo']],
  [/^scroll$/i, () => ['zone-rad', 'zone-rad-seite']],
  [/^front$/i, () => ['zone-front-links', 'zone-front-rechts']],
  [/^front left$/i, () => ['zone-front-links']],
  [/^front right$/i, () => ['zone-front-rechts']],
  [/^side$/i, () => [1, 2, 3, 4, 5, 6].map((n) => `zone-seite-${n}`)],
  [/^side accent (\d)$/i, (m) => [`zone-seite-${m[1]}`]],
  [/^bottom$/i, () => ['zone-unterseite']],
  [/^rear$/i, () => [1, 2, 3].map((n) => `zone-hinten-${n}`)],
  [/^rear bottom (\d)$/i, (m) => [`zone-hinten-${m[1]}`]],
  [/^left palm (\d)$/i, (m) => [`zone-handballen-links-${m[1]}`]],
  [/^right palm (\d)$/i, (m) => [`zone-handballen-rechts-${m[1]}`]],
  [/^dpi$/i, () => ['zone-dpi']],
  [/^sniper$/i, () => ['zone-sniper']]
];
export const zoneShapes = (name) => { for (const [re, f] of ZONE_RULES) { const m = re.exec(String(name || '').trim()); if (m) return f(m); } return null; };

// The mouse with its zones. zones = [[key, name]] (key: the zone's index, or "DPI" / "Sniper" for the extra colours), ka = KeyAssignment.
// Returns { svg, vb, shapes } with shapes = { key: [ids] } for the zones that have a counterpart; null when none has.
export function placeholderLight(svgText, zones, ka) {
  const doc = parse(svgText), a = assignSlots(ka), shapes = {};
  zones.forEach(([key, name]) => { const ids = (zoneShapes(name) || []).filter((id) => byId(doc, id)); if (ids.length) shapes[key] = ids; });
  if (!Object.keys(shapes).length) return null;
  const keep = new Set(Object.values(shapes).flat());
  doc.querySelectorAll('.zonen > [id]').forEach((shape) => { if (!keep.has(shape.id)) shape.remove(); });
  // the buttons the mouse has stay as quiet outlines (not the arrows for tilting the whole mouse)
  Object.entries(SLOTS).forEach(([slot, s]) => { if (!a.slots[slot] || /^tilt/.test(slot)) drop(doc, s.ids); });
  addShapes(doc, 'seitentasten', 'seitentaste', sideCluster(a.side.length));
  addShapes(doc, 'zusatztasten', 'zusatztaste', extraRow(a.extra.length));
  const ox = 1040, oy = 440;
  byId(doc, 'seitenansicht').setAttribute('transform', `translate(${ox} ${oy})`);
  const vb = { x: TOP_BODY[0] - 24, y: TOP_BODY[1] - 24, w: ox + 960 + 24 - (TOP_BODY[0] - 24), h: TOP_BODY[3] - TOP_BODY[1] + 48 };
  return { svg: finish(doc, vb), vb, shapes };
}
