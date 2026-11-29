// SCUF Envision Pro (all four drivers share the template scufenvisionproW.html): parts the pages have in common.
// The Envision is driven by upstream's drivers through the classic /api/controller/* requests; the pages show what the
// driver offers (device JSON fields and methods) and are built after the SCUF OMEGA pages (omega*.js).
//
//   - KEYS: the driver's 30 keys (bit of the key mask) with the factory assignment of the driver's own default file
//   - DRAWINGS: one entry per template. The OMEGA drawing is the PLACEHOLDER of the Envision until its own drawing exists.
//     A later envision.svg plugs in by changing the entry (url, btn map, prepare, callouts): the pages do not change.
//   - glyphs, value lists of the assignment types, the CSS of the labels / dock / chips (copied from omega.js, which keeps them private)
import { esc } from '../core.js';
import { t, tName } from '../i18n.js';
import { get } from '../api.js';
import { GLYPH } from './omega-common.js';
import { DI } from './keyboard.js';

export const TEMPLATE = 'scufenvisionproW.html';
export const isEnvision = (dev, d) => (d?.Template || dev?.template) === TEMPLATE;
export const has = (dev, m) => (dev.methods || []).includes(m);
export const prof = (d) => d.DeviceProfile || {};
export const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);

/* ------------------------------------------------------------------ keys ------------------------------------------------------------------ */
// bit of the key mask (the key of d.KeyAssignment is 1 << bit, and it is the keyIndex of the update request) ->
// factory assignment [default, type, command, hold] as the driver writes it when it has no file yet.
// Type 4 = a controller button of the virtual gamepad; its own button is the factory function of A, B, X, Y ...
const NONE = [1, 0, 0, 0];
export const KEYS = {
  1: { f: [0, 4, 141, 1] }, 2: { f: [0, 4, 142, 1] }, 3: { f: [0, 4, 143, 1] }, 4: { f: [0, 4, 144, 1] },   // d-pad up, down, left, right
  5: { f: [0, 4, 128, 1] }, 6: { f: [0, 4, 145, 1] }, 7: { f: [0, 4, 146, 1] }, 8: { f: [0, 4, 129, 1] },   // A, X, Y, B
  9: { f: [0, 4, 132, 1] }, 10: { f: [0, 4, 133, 1] }, 11: { f: [0, 4, 134, 0] }, 12: { f: [0, 4, 135, 0] }, // LB, RB, LT, RT
  13: { f: [0, 4, 139, 1] }, 14: { f: [0, 4, 140, 1] },                                                        // stick presses
  16: { f: NONE }, 17: { f: NONE },                                                                            // lock, menu
  18: { f: NONE }, 19: { f: NONE }, 20: { f: NONE }, 21: { f: NONE },                                         // P1 - P4
  22: { f: NONE }, 23: { f: NONE }, 24: { f: NONE },                                                           // S1, S2, power
  26: { f: NONE }, 27: { f: [0, 1, 2, 1] }, 28: { f: [0, 1, 1, 1] }, 29: { f: [0, 1, 3, 0] }, 30: { f: NONE },  // G1 - G5 (G2-G4: volume down, up, mute)
  31: { f: NONE }                                                                                              // profile
};
export const bitOf = (mask) => 31 - Math.clz32(+mask);
const sig = (def, type, cmd, hold) => (def ? 'D' : `${type}:${cmd}:${hold ? 1 : 0}`);
// the factory assignment as the update request wants it
export const factoryBody = (bit) => { const [def, type, cmd, hold] = KEYS[bit]?.f || NONE; return { enabled: !!def, pressAndHold: !!hold, keyAssignmentType: type, keyAssignmentValue: cmd }; };
// changed = differs from the factory file. "Default" (the controller's own function) is the factory function of a gamepad button too.
export function isChanged(bit, a) {
  const f = KEYS[bit]?.f;
  if (!a) return false;
  if (!f) return !a.default;   // a key this table does not know (newer driver): everything but "default" counts as changed
  if (a.default && f[1] === 4) return false;
  return sig(a.default, a.actionType, a.actionCommand, a.actionHold) !== sig(f[0], f[1], f[2], f[3]);
}

/* ---------------------------------------------------------------- glyphs ---------------------------------------------------------------- */
const G = (body) => `<svg class="om-g" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.15" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;
const T = (s) => `<span class="om-gt">${s}</span>`;
const LET = (c) => G(`<circle cx="12" cy="12" r="7.6"/><text x="12" y="15.7" text-anchor="middle" font-size="10.4" font-weight="500" fill="currentColor" stroke="none">${c}</text>`);
// by id of the drawing's button (the placeholder uses the OMEGA ids): only the sign of the button
export const GLY = {
  1: GLYPH[1], 2: GLYPH[2], 3: GLYPH[3], 4: GLYPH[4],
  5: LET('X'), 6: LET('Y'), 7: LET('B'), 8: LET('A'),
  9: T('LB'), 10: T('LT'), 11: T('LS'), 12: T('RB'), 13: T('RT'), 14: T('RS'),
  0: G('<path d="M12 4.5v7"/><path d="M7.4 7.6a6.4 6.4 0 1 0 9.2 0"/>'),
  15: G('<rect x="6" y="11" width="12" height="8.5" rx="1.6"/><path d="M8.5 11V8.5a3.5 3.5 0 0 1 7 0V11"/>'),
  16: G('<path d="M5.5 8h13M5.5 12h13M5.5 16h13"/>'),
  17: G('<path d="M12 3.5l8.5 4.6L12 12.7 3.5 8.1z"/><path d="M3.5 12.2l8.5 4.6 8.5-4.6M3.5 16.2l8.5 4.6 8.5-4.6"/>'),
  18: GLYPH[18], 19: GLYPH[19], 20: GLYPH[20], 21: GLYPH[21], 22: GLYPH[22], 23: GLYPH[23],
  24: GLYPH[24], 25: T('G2'), 26: T('G3'), 27: T('G4'), 28: GLYPH[28]
};
// a gamepad button chosen as the function of another button (type 4): command -> drawing button whose sign it gets
const CTL_GLYPH = { 128: 8, 129: 7, 145: 5, 146: 6, 132: 9, 133: 12, 134: 10, 135: 13, 139: 11, 140: 14, 141: 2, 142: 4, 143: 1, 144: 3 };
export const CTL_ICON = (cmd) => GLY[CTL_GLYPH[cmd]] || '';

/* ------------------------------------------------------------- value lists ------------------------------------------------------------- */
// the functions an assignment type can have; the same lists as the other pages (and the classic page) take
const VALUE_SRC = { 1: '/api/input/media', 3: '/api/input/keyboard', 4: '/api/input/controller', 9: '/api/input/mouse', 10: '/api/macro/' };
const listCache = new Map();
export async function valuesFor(type) {
  const src = VALUE_SRC[type];
  if (!src) return [];
  if (!listCache.has(src)) listCache.set(src, get(src).then((r) => r.data || {}).catch(() => ({})));
  const data = await listCache.get(src);
  if (type === 10) return Object.entries(data).map(([i, v]) => [i, v.name || i]);
  return Object.entries(data).filter(([i]) => i !== '0').sort((a, b) => a[0] - b[0])
    .map(([i, v]) => [i, String(v.Name || v.name || i).replace(/^\((Controller|Mouse)\)\s*/, '')]);
}
export async function loadLists(d) {
  const out = { types: d?.KeyAssignmentTypes || {} };
  await Promise.all(Object.keys(VALUE_SRC).map(async (ty) => { out[ty] = new Map(await valuesFor(+ty)); }));
  return out;
}
// short names of the gamepad buttons the way the Envision is labelled (the backend lists them PlayStation style: L1, R2 ...)
const CTL_SHORT = { 132: 'LB', 133: 'RB', 134: 'LT', 135: 'RT', 139: 'LS', 140: 'RS' };
// the text of an assignment (labels, tooltips, chips); lists = loadLists(d)
export function assignText(a, lists) {
  if (!a || a.default || !a.actionType) return t('at.none');
  const name = lists[a.actionType]?.get(String(a.actionCommand));
  if (a.actionType === 4) return CTL_SHORT[a.actionCommand] || name?.match(/\((\w+)\)$/)?.[1] || name || String(a.actionCommand);
  return name || tName('at', lists.types[a.actionType] ?? String(a.actionType));
}
// the sign of the function: a gamepad button as its own sign, else the text
export const assignSign = (a, lists) => (a && !a.default && a.actionType === 4 && CTL_ICON(a.actionCommand)) || `<span class="om-ct">${esc(assignText(a, lists))}</span>`;

/* ------------------------------------------------------------- live preview ------------------------------------------------------------- */
// The pad of the Envision in the browser's Gamepad API: the controller itself (SCUF, vendor 2e95) or the virtual gamepad EverHub creates
// through /dev/uinput (src/inputmanager/gamepad.go, "OpenLinkHub Virtual Gamepad"); passed to omega-common's startLive as `findPad`
// (its own default looks for OMEGA pads only).
export const envisionPad = () => [...(navigator.getGamepads?.() || [])].filter(Boolean).find((p) => /scuf|envision|2e95|openlinkhub|everhub/i.test(p.id)) || null;

/* ----------------------------------------------------------------- drawings ----------------------------------------------------------------- */
const svgCache = new Map();
export const loadSvg = (url) => {
  if (!svgCache.has(url)) svgCache.set(url, fetch(url).then((r) => (r.ok ? r.text() : null)).catch(() => null));
  return svgCache.get(url);
};
const NS = 'http://www.w3.org/2000/svg';
const svgText = (cls, x, y, size, txt) => {
  const el = document.createElementNS(NS, 'text');
  el.setAttribute('class', cls); el.setAttribute('x', x); el.setAttribute('y', y); el.setAttribute('text-anchor', 'middle');
  el.setAttribute('font-size', size); el.setAttribute('font-weight', 500); el.setAttribute('fill', 'currentColor'); el.setAttribute('stroke', 'none');
  el.textContent = txt;
  return el;
};

// PLACEHOLDER: the OMEGA drawing (static/ui/img/omega.svg), made fit for the Envision: no touchpad (the Envision has none), A / B / X / Y
// on the four face buttons instead of the PlayStation symbols, G2 - G4 as plain G keys (the OMEGA has audio keys there).
function preparePlaceholder(svg) {
  svg.querySelector('#touchpad')?.remove();
  [['taste-kreuz', 'A'], ['taste-kreis', 'B'], ['taste-quadrat', 'X'], ['taste-dreieck', 'Y']].forEach(([id, letter]) => {
    const g = svg.querySelector(`#${id}`), ring = g?.querySelector('circle');
    if (!ring) return;
    [...g.children].forEach((c) => { if (c !== ring) c.remove(); });
    g.append(svgText('face', ring.getAttribute('cx'), +ring.getAttribute('cy') + 9.6, 28, letter));
  });
  const g1 = svg.querySelector('.led[data-led="0"]');
  if (g1) [[1, 'G2', 443.6], [2, 'G3', 532.5], [3, 'G4', 621.5]].forEach(([i, txt, x]) => {
    const old = svg.querySelector(`.led[data-led="${i}"]`), n = g1.cloneNode(true);
    n.setAttribute('data-led', i); n.setAttribute('x', x); n.textContent = txt;
    old?.replaceWith(n);
  });
}

// Registry: template -> drawing. What a drawing has to bring:
//   url        the SVG; its buttons carry data-btn="<id>", the back view sits in #rueckseite (placeDrawing of omega-common), lights are .led[data-led]
//   btn        key bit (see KEYS) -> id of the drawing's button. The ids are also what omega-common's live preview (browser Gamepad API) lights up
//   prepare    optional: adjusts the SVG after it was placed
//   keys       the key page: vb (view box), call (id -> { a: anchor on the drawing, l: end of the line next to the label, s: side of the label }),
//              dpad (bracket of the four directions)
//   front      view box of the lighting page; sticks: view box of the sticks page
// Keys without an id (or without a callout) are never dropped: they get a small list under the drawing.
const OMEGA_PLACEHOLDER = {
  placeholder: true,
  url: '/static/ui/img/omega.svg',
  btn: { 1: 2, 2: 4, 3: 1, 4: 3, 5: 8, 6: 5, 7: 6, 8: 7, 9: 9, 10: 12, 11: 10, 12: 13, 13: 11, 14: 14, 16: 15, 17: 16, 18: 20, 19: 21, 20: 22, 21: 23, 22: 18, 23: 19, 24: 0, 26: 24, 27: 25, 28: 26, 29: 27, 30: 28, 31: 17 },
  prepare: preparePlaceholder,
  keys: {
    vb: { x: -310, y: 70, w: 2680, h: 980 },
    // coordinates of the OMEGA drawing, back view including DX (omega-common). 't' above, 'b' below, 'l' left, 'r' right of the line end
    call: {
      18: { a: [149, 300], l: [-24, 222], s: 'l' }, 11: { a: [313, 590], l: [-24, 560], s: 'l' }, 17: { a: [499.5, 598], l: [-24, 633], s: 'l' },
      24: { a: [354, 681], l: [170, 945], s: 'b', fan: true }, 25: { a: [443.6, 681], l: [351, 945], s: 'b', fan: true },
      26: { a: [532.5, 681], l: [532.5, 945], s: 'b' }, 27: { a: [621.5, 681], l: [714, 945], s: 'b', fan: true }, 28: { a: [711, 681], l: [895, 945], s: 'b', fan: true },
      9: { a: [251, 227], l: [165, 160], s: 't' }, 15: { a: [338, 273], l: [425, 160], s: 't' }, 0: { a: [532, 497], l: [532, 160], s: 't' },
      16: { a: [727, 273], l: [640, 160], s: 't' }, 5: { a: [758, 364.5], l: [758, 160], s: 't' }, 12: { a: [814, 227], l: [900, 160], s: 't' },
      19: { a: [916, 300], l: [1089, 222], s: 'r' }, 6: { a: [851.3, 331.3], l: [1089, 320], s: 'r' }, 7: { a: [915.8, 394], l: [1089, 394], s: 'r' },
      8: { a: [851.3, 457], l: [1089, 470], s: 'r' }, 14: { a: [752, 590], l: [1089, 615], s: 'r' },
      13: { a: [1539, 312], l: [1480, 160], s: 't' }, 10: { a: [2194, 312], l: [2253, 160], s: 't' },
      20: { a: [1603, 720], l: [1603, 905], s: 'b' }, 21: { a: [1710, 657], l: [1740, 905], s: 'b' },
      22: { a: [2023, 657], l: [1993, 905], s: 'b' }, 23: { a: [2130, 720], l: [2130, 905], s: 'b' }
    },
    dpad: { a: [161, 394], x: -10, rows: { 2: 296, 1: 358, 3: 420, 4: 482 } }
  },
  front: { x: 40, y: 215, w: 990, h: 670 },
  sticks: { x: 0, y: 200, w: 1065, h: 690 }
};
export const DRAWINGS = { [TEMPLATE]: OMEGA_PLACEHOLDER };
export const drawingOf = (dev, d) => DRAWINGS[d?.Template || dev?.template] || OMEGA_PLACEHOLDER;

// the keys of the device with their place on the drawing: [{ mask, bit, k (id of the drawing, or "x<mask>"), id, name, a, placed }].
// "Left Button" (bit 0) is the primary button of the driver: not assignable, the classic page hides it too.
export function keyRows(d, spec) {
  const call = spec.keys.call, dp = spec.keys.dpad?.rows || {};
  return sorted(d.KeyAssignment).filter(([mask]) => mask !== '1').map(([mask, a]) => {
    const bit = bitOf(mask), id = spec.btn[bit], placed = id !== undefined && (!!call[id] || id in dp);
    return { mask, bit, id, k: placed ? String(id) : `x${mask}`, name: tName('cbtn', a.name || mask), a, placed };
  });
}

/* ------------------------------------------------------------ labels, dock, chips ------------------------------------------------------------ */
export function route({ a: [ax, ay], l: [lx, ly], s, fan }) {
  // G1-G5: a short drop from the key, then slanting out to the label (fans out below the controller)
  if (fan) return `${lx},${ly} ${lx},${ly - 26} ${ax},${ay + 44} ${ax},${ay}`;
  if (s === 'l' || s === 'r') {
    const dy = Math.abs(ly - ay), ex = s === 'l' ? Math.max(lx + 12, ax - dy) : Math.min(lx - 12, ax + dy);
    return `${lx},${ly} ${ex},${ly} ${ax},${ay}`;
  }
  const dx = Math.abs(lx - ax), ey = s === 't' ? Math.max(ly + 12, ay - dx) : Math.min(ly - 12, ay + dx);
  return `${lx},${ly} ${lx},${ey} ${ax},${ay}`;
}

export const CSS_KEYS = `
  .om-hero { padding-bottom: 8px; }
  .om-keys .btn { cursor: pointer; transition: color .12s; }
  .om-keys .btn:not(.fixed):hover { color: #fff; }
  .om-keys .btn.sel, .om-keys .btn.sel * { color: var(--accent-hi); }
  .om-keys .btn.paddle .fillable, .om-keys .btn.trigger .fillable, .om-keys .btn.bumper .fillable { pointer-events: all; }
  .om-keys path.btn { pointer-events: visibleStroke; }
  /* the whole button takes the click, not only its outline; legends and light bar lie on top without catching it */
  .om-keys g.btn:not(.fixed) * { pointer-events: all; }
  .om-keys #legenden, .om-keys #lichtleiste, .om-keys #legenden *, .om-keys #lichtleiste * { pointer-events: none; }
  .om-keys g.btn:not(.fixed) .hit { pointer-events: stroke; }
  .om-keys rect.btn, .om-keys circle.btn { pointer-events: all; fill: transparent; }
  .om-stage text.face { font-family: var(--font); }
  /* labels: the sign of the button, a changed function next to it */
  .om-lab { position: absolute; display: inline-flex; align-items: center; gap: 8px; padding: 2px 3px; border: 0; background: none; color: rgba(240, 240, 238, .85);
    font: inherit; font-size: 12.5px; white-space: nowrap; cursor: pointer; transition: color .12s; }
  .om-lab.s-l { transform: translate(calc(-100% - 6px), -50%); flex-direction: row-reverse; gap: 0; }
  .om-lab.s-l .om-lab-t, .om-lab.s-r .om-lab-t { line-height: 24px; }
  .om-lab.s-r { transform: translate(6px, -50%); }
  .om-lab.s-t { transform: translate(-50%, calc(-100% - 4px)); flex-direction: column-reverse; gap: 2px; }
  .om-lab.s-b { transform: translate(-50%, 4px); flex-direction: column; gap: 2px; }
  .om-lab-g { display: inline-grid; place-items: center; min-width: 22px; height: 24px; }
  .om-lab-g .om-g { width: auto; height: 22px; }
  .om-lab-t { color: var(--accent-hi); max-width: 110px; overflow: hidden; text-overflow: ellipsis; }
  .om-lab-t:empty, .om-lab-t:not(:has(.om-as)):has([data-live]:empty) { display: none; }
  .om-lab-t [data-live] { color: #fff; font-variant-numeric: tabular-nums; }
  .om-lab-t [data-live]:not(:empty) + .om-as { display: none; }
  .om-lab:hover { color: #fff; }
  .om-lab.sel .om-lab-g { color: var(--accent-hi); filter: drop-shadow(0 0 4px rgba(106, 126, 240, .7)); }
  .om-lab.on .om-lab-g { color: #fff; filter: drop-shadow(0 0 6px rgba(106, 126, 240, 1)); }
  .om-lab:focus-visible { outline: 1.5px solid var(--accent-hi); outline-offset: 2px; border-radius: 4px; }
  .om-tb { grid-column: 1 / -1; margin-top: 2px; }
  /* the room sits between the controller and hint + dock: the hint belongs to the dock */
  .om-keys + .hint { margin-top: 58px; }
  /* keys the drawing has no place for: a small list, same signs */
  .env-extra { grid-column: 1 / -1; display: flex; flex-wrap: wrap; justify-content: center; align-items: center; gap: 4px 14px; margin: 14px 0 0; }
  .env-extra .om-lab { position: static; transform: none; flex-direction: row; gap: 8px; }
  /* changed buttons: square chips with rounded corners, signs instead of names */
  .om-page .kb-chips { margin-top: 22px; }
  .om-page .kb-chip.om-chip { position: relative; height: 28px; border-radius: 6px; }
  .om-chip .kb-chip-main { display: inline-flex; align-items: center; padding: 0 10px; }
  /* reset: a small red badge on the top right corner, only while the pointer is on the chip (or it has focus) */
  .om-chip .kb-chip-x { position: absolute; top: -6px; right: -6px; width: 14px; height: 14px; padding: 0; display: grid; place-items: center; border-radius: 50%;
    background: var(--hot); color: #fff; font-size: 10px; line-height: 1; box-shadow: 0 0 0 2px var(--bg-bottom); opacity: 0; transform: scale(.7);
    transition: opacity .15s, transform .15s var(--ease); pointer-events: none; }
  .om-chip:hover .kb-chip-x, .om-chip:focus-within .kb-chip-x { opacity: 1; transform: none; pointer-events: auto; }
  .om-chip .kb-chip-x:hover { color: #fff; filter: brightness(1.15); }
  .om-chip .kb-chip-main b { display: inline-flex; align-items: center; }
  .om-chip .om-g { width: 15px; height: 15px; }
  .om-chip .om-gt { font-size: 11.5px; line-height: 15px; letter-spacing: .05em; }
  .om-chip .om-dash { margin: 0 .35em; }
  .om-cs { display: inline-flex; align-items: center; color: var(--accent-hi); }
  .om-ct { font-size: 11.5px; }
  .om-kbd .om-g { width: 18px; height: 18px; }
  .om-kbd .om-gt { font-size: 12px; line-height: 18px; letter-spacing: .05em; }
  /* subtle separator between a button and its new function */
  .om-dash { margin: 0 .45em; color: var(--muted); font-weight: 400; }
  .om-lab .om-dash { color: rgba(240, 240, 238, .35); }
  /* the extra field of the dock: hold toggle next to the value */
  .env-hold { display: inline-flex; align-items: center; gap: .55em; font-size: .93em; color: var(--text-2); }
  .env-hold[hidden] { display: none; }
`;

// reset (grey) and save (accent) as icon buttons, like the lighting page of the OMEGA and the keyboard dock
export const CSS_FOOT = `
  .om-light-f { display: flex; justify-content: flex-end; align-items: center; gap: 4px; padding: 10px 8px 0; }
  .om-icb { display: grid; place-items: center; width: 32px; height: 32px; padding: 0; border: 0; border-radius: 7px; background: none; color: var(--muted); cursor: pointer; transition: color .15s, background-color .15s; }
  .om-icb svg { width: 19px; height: 19px; }
  .om-icb:hover:not(:disabled) { color: var(--text); background: rgba(255, 255, 255, .05); }
  .om-icb.save { color: var(--accent-hi); }
  .om-icb:disabled { opacity: .35; cursor: default; }
  .om-icb:focus-visible { outline: 1.5px solid var(--accent-hi); outline-offset: 1px; }
`;
export const footHtml = (dirty, attrs = '') => `<div class="om-light-f">
  <button type="button" class="om-icb" data-f-reset aria-label="${esc(t('om.discard'))}" title="${esc(t('om.discard'))}" ${dirty ? '' : 'disabled'} ${attrs}>${DI.reset}</button>
  <button type="button" class="om-icb save" data-f-save aria-label="${esc(t('paint.apply'))}" title="${esc(t('paint.apply'))}" ${dirty ? '' : 'disabled'} ${attrs}>${DI.save}</button>
</div>`;

// a row with a slider and a number field (whole numbers min..max); onInput while dragging, onCommit on release / enter
export const rangeRow = (key, label, min, max, val, sub = '') => `<div class="om-row" data-row="${key}">
  <div class="om-row-l">${esc(label)}${sub ? `<small>${esc(sub)}</small>` : ''}</div>
  <input type="range" min="${min}" max="${max}" step="1" value="${val}" aria-label="${esc(label)}" data-rg="${key}">
  <input type="number" class="om-num" min="${min}" max="${max}" step="1" value="${val}" aria-label="${esc(label)}" data-rgn="${key}"></div>`;
export function bindRange(root, onInput, onCommit) {
  root.querySelectorAll('.om-row[data-row]').forEach((row) => {
    const r = row.querySelector('[data-rg]'), n = row.querySelector('[data-rgn]');
    if (!r || !n) return;
    const lo = +r.min, hi = +r.max;
    const fill = () => r.style.setProperty('--p', `${((r.value - lo) / (hi - lo || 1)) * 100}%`);
    fill();
    r.addEventListener('input', () => { n.value = r.value; fill(); onInput?.(row.dataset.row, +r.value); });
    n.addEventListener('input', () => { r.value = Math.max(lo, Math.min(hi, Math.round(+n.value || lo))); fill(); onInput?.(row.dataset.row, +r.value); });
    const commit = () => { n.value = r.value; onCommit?.(row.dataset.row, +r.value); };
    r.addEventListener('change', commit); n.addEventListener('change', commit);
  });
}
