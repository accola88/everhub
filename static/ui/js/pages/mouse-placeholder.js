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
const COL_L = 240, COL_R = 960;           // label columns of the top view: end of the left text, start of the right text
const ELBOW_L = 322, ELBOW_R = 878;       // where the oblique part of a line meets the column
const LINE_PX = 42;                       // room for a two-line label in px
const PAD_PX = 22;                        // label: padding (16) and some room
// where the labels go around the two views (the placeholder's; msart.js passes the same for a model drawing):
// top = top view with its zones, colL / colR = end of the left / start of the right label column, elbowL / elbowR = where a bent line
// meets the column, side = width and the band of the side view relative to where it is put, at = the first spot tried for it
const PH_GEOM = { top: TOP_BODY, colL: COL_L, colR: COL_R, elbowL: ELBOW_L, elbowR: ELBOW_R, side: { w: 960, top: SIDE_TOP, bot: SIDE_BOT }, at: [1040, 470] };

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
// The labels of a column are sorted by where their line starts and pushed apart until they are one label high: the lines do not cross.
// How large a label is in drawing units depends on how large the drawing is shown, so the layout runs a few times with the scale of the
// run before. The side view moves right and down until its labels touch neither the labels of the top view nor the mouse.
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
const overlap = (a, b, m = 8) => a[0] < b[2] + m && b[0] < a[2] + m && a[1] < b[3] + m && b[1] < a[3] + m;

// The stage is 720 px wide at most (like the SABRE drawing). A mouse with many buttons needs more room for the labels: then the stage
// grows (to STAGE_MAX) so the drawing keeps at least STAGE_SCALE px per unit and does not shrink to a few pixels.
const STAGE_MIN = 720, STAGE_MAX = 1000, STAGE_SCALE = 0.25;
export function arrange(items, label, g) {
  let s = STAGE_SCALE, out = null;
  for (let pass = 0; pass < 8; pass++) {
    out = place(items, label, s, g);
    out.vb.maxW = Math.round(Math.min(STAGE_MAX, Math.max(STAGE_MIN, STAGE_SCALE * out.vb.w)));
    const next = out.vb.maxW / out.vb.w;
    if (Math.abs(next - s) < 0.002) break;
    s = (s + next) / 2;
  }
  return out;
}

function place(items, label, s, g) {
  const H = LINE_PX / s, view = (it) => it.view || 'top', TOP = g.top, SW = g.side.w;
  const wOf = (it) => labelPx(label(it.key)) / s;
  // the side view stands right of the top view; its left column (side keys) needs room for the text there
  const left = items.filter((it) => view(it) === 'side' && it.side === 'l');
  const xMin = Math.max(g.at[0], left.length ? TOP[2] + 100 + Math.max(...left.map(wOf)) : 0);

  // all callouts for the side view at (x0, y0): { callouts, rects: [{ top, r }] }
  const lay = (x0, y0) => {
    const callouts = {}, rects = [];
    const abs = (it) => (view(it) === 'side' ? [it.at[0] + x0, it.at[1] + y0] : it.at);
    const put = (it, pts, side, from) => {
      callouts[it.key] = { pts, side };
      const [x, y] = pts[pts.length - 1], w = wOf(it);
      const r = from === 't' ? [x - w / 2, y - H, x + w / 2, y] : from === 'b' ? [x - w / 2, y, x + w / 2, y + H] : from === 'l' ? [x - w, y - H / 2, x, y + H / 2] : [x, y - H / 2, x + w, y + H / 2];
      rects.push({ top: view(it) === 'top', r });
    };
    // columns: the left and right of each view
    ['top', 'side'].forEach((v) => ['l', 'r'].forEach((side) => {
      const col = items.filter((it) => view(it) === v && it.side === side).sort((p, q) => abs(p)[1] - abs(q)[1]);
      if (!col.length) return;
      const ys = spread(col.map((it) => abs(it)[1]), H);
      const xc = v === 'top' ? (side === 'l' ? g.colL : g.colR) : (side === 'l' ? x0 - 60 : x0 + SW + 60);
      const xe = v === 'top' ? (side === 'l' ? g.elbowL : g.elbowR) : (side === 'l' ? x0 - 12 : x0 + SW + 12);
      col.forEach((it, i) => {
        const [ax, ay] = abs(it);
        put(it, Math.abs(ys[i] - ay) < 6 ? [[ax, ay], [xc, ay]] : [[ax, ay], [xe, ys[i]], [xc, ys[i]]], side, side);
      });
    }));
    // above / below the mouse
    items.filter((it) => it.side === 't' || it.side === 'b').forEach((it) => {
      const [ax, ay] = abs(it), up = it.up ?? 182;
      put(it, [[ax, ay], [ax, it.side === 't' ? ay - up : ay + up]], it.side, it.side);
    });
    // thumb buttons and sniper: the line goes up / down out of the side view and then sideways
    items.filter((it) => ['tl', 'tr', 'bl', 'br'].includes(it.side)).forEach((it) => {
      const [ax, ay] = abs(it), dir = it.side[1] === 'l' ? -1 : 1, ly = it.side[0] === 't' ? y0 + g.side.top - 90 : y0 + g.side.bot + 90;
      put(it, [[ax, ay], [ax, ly], [ax + dir * 110, ly]], it.side[1], it.side[1]);
    });
    return { callouts, rects, body: [x0, y0 + g.side.top, x0 + SW, y0 + g.side.bot] };
  };
  const clashes = (l) => {
    const topL = l.rects.filter((q) => q.top).map((q) => q.r), sideL = l.rects.filter((q) => !q.top).map((q) => q.r);
    return sideL.some((r) => topL.some((q) => overlap(r, q)) || overlap(r, TOP)) || topL.some((q) => overlap(q, l.body));
  };
  // frame: both views, the start of every line and every label
  const frame = (l) => {
    const all = [TOP, l.body, ...l.rects.map((q) => q.r)];
    Object.values(l.callouts).forEach((c) => c.pts.forEach(([x, y]) => all.push([x - 20, y - 20, x + 20, y + 20])));
    const m = 24, ax = Math.min(...all.map((r) => r[0])) - m, ay = Math.min(...all.map((r) => r[1])) - m;
    return { x: Math.round(ax), y: Math.round(ay), w: Math.round(Math.max(...all.map((r) => r[2])) + m - ax), h: Math.round(Math.max(...all.map((r) => r[3])) + m - ay) };
  };
  // The side view moves right and down until its labels touch neither the labels of the top view nor the mouse. Of the places that work the
  // one with the smallest frame wins: width counts more than height, as the drawing is shown the smaller the wider the frame is.
  let best = null;
  for (let dx = 0; dx <= 840; dx += 120) {
    for (let y0 = g.at[1], n = 0; n < 40; y0 += 40, n++) {
      const l = lay(xMin + dx, y0), ok = !clashes(l);
      if (!ok && n < 39) continue;
      const vb = frame(l), cand = { l, x0: xMin + dx, y0, vb, ok, cost: vb.w + vb.h / 2 };
      if (!best || (ok && !best.ok) || (ok === best.ok && cand.cost < best.cost)) best = cand;
      break;
    }
  }
  return { callouts: best.l.callouts, x0: best.x0, y0: best.y0, vb: best.vb };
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
