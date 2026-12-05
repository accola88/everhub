// SCUF Envision Pro (all four drivers share the template scufenvisionproW.html): parts the pages have in common.
// The Envision is driven by upstream's drivers through the classic /api/controller/* requests; the pages show what the
// driver offers (device JSON fields and methods) and are built after the SCUF OMEGA pages (omega*.js).
//
//   - KEYS: the driver's 30 keys (bit of the key mask) with the factory assignment of the driver's own default file
//   - Button faces on the supplied Envision drawing and their mapping to the driver key masks.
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
// By drawing button ID, shared with the Gamepad preview.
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
// raw: the names as the backend has them ("(Controller) …", "(Mouse) …"; the key caps of the studio sort by them)
export async function valuesFor(type, { raw = false } = {}) {
  const src = VALUE_SRC[type];
  if (!src) return [];
  if (!listCache.has(src)) listCache.set(src, get(src).then((r) => r.data || {}).catch(() => ({})));
  const data = await listCache.get(src);
  if (type === 10) return Object.entries(data).map(([i, v]) => [i, v.name || i]);
  return Object.entries(data).filter(([i]) => i !== '0').sort((a, b) => a[0] - b[0])
    .map(([i, v]) => { const n = String(v.Name || v.name || i); return [i, raw ? n : n.replace(/^\((Controller|Mouse)\)\s*/, '')]; });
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
const part = (selector, x, y, letter) => ({ shapes: [{ part: selector }], legend: letter ? [x, y, letter] : undefined });
const shape = (d, x, y, letter) => ({ shapes: [{ d }], legend: [x, y, letter] });
const mirror = (button) => ({ ...button, shapes: button.shapes.map((item) => ({
  ...item, ...(item.part ? { part: item.part.replaceAll('links', 'rechts') } : { matrix: 'translate(3023 0) scale(-1 1)' })
})), legend: [3023 - button.legend[0], ...button.legend.slice(1)] });

// Drawing IDs use the same numbering as the live Gamepad preview. Driver key masks are mapped separately.
const BUTTONS = {
  0: part('#mitteltasten > circle:first-child'),
  1: shape('M215 434H249V481H215Q208 458 215 434Z', 231, 458, '‹'),
  2: shape('M250 395Q274 389 297 395V433H250Z', 274, 415, '⌃'),
  3: shape('M298 434H334Q341 458 334 481H298Z', 317, 458, '›'),
  4: shape('M250 482H297V520Q274 527 250 520Z', 274, 503, '⌄'),
  5: part('#aktion-links > circle:first-child', 737.2, 457, 'X'),
  6: part('#aktion-oben > circle:first-child', 795.7, 398.6, 'Y'),
  7: part('#aktion-rechts > circle:first-child', 854.5, 457, 'B'),
  8: part('#aktion-unten > circle:first-child', 795.7, 515, 'A'),
  11: part('#stick-links > ellipse:nth-child(4)'),
  14: part('#stick-rechts > ellipse:nth-child(4)'),
  15: part('#option-links > rect:first-child'),
  16: part('#option-rechts > rect:first-child'),
  17: part('#mitteltasten > rect:first-of-type'),
  18: shape('M173 385 194 365 211 336 229 326 207 384 177 433 157 441Z', 179, 404, 'S1'),
  19: shape('M897 385 876 365 859 336 841 326 863 384 893 433 913 441Z', 891, 404, 'S2'),
  12: shape('M1200 319Q1243 287 1301 299L1331 312 1304 323Q1250 307 1208 333Z', 1251, 299, 'RB'),
  13: shape('M1209 331Q1254 309 1307 323L1302 339C1297 374 1294 397 1255 403 1222 403 1211 370 1209 331Z', 1253, 380, 'RT'),
  20: shape('M1265 746 1252 718Q1244 701 1249 685L1269 600 1273 569 1272 527Q1276 515 1280 526L1281 569 1278 598 1257 691Q1255 702 1264 717L1277 721Z', 1218, 705, 'P1'),
  21: part('#ruecktaste-links > path:first-child', 1350, 631, 'P2'),
};
for (const [left, right, label] of [[12, 9, 'LB'], [13, 10, 'LT'], [20, 23, 'P4'], [21, 22, 'P3']]) {
  BUTTONS[right] = mirror(BUTTONS[left]);
  BUTTONS[right].legend[2] = label;
}
for (let i = 0; i < 5; i++) {
  const x = 345 + i * 80;
  BUTTONS[24 + i] = shape(`M${x} 688q0 -5 5 -5h50q5 0 5 5v18q0 5 -5 5h-50q-5 0 -5 -5Z`, x + 30, 668, `G${i + 1}`);
}

const DRAWING_ID = { 1: 2, 2: 4, 3: 1, 4: 3, 5: 8, 6: 5, 7: 6, 8: 7, 9: 9, 10: 12, 11: 10, 12: 13, 13: 11, 14: 14, 16: 15, 17: 16,
  18: 20, 19: 21, 20: 22, 21: 23, 22: 18, 23: 19, 24: 0, 26: 24, 27: 25, 28: 26, 29: 27, 30: 28, 31: 17 };
export const ENVISION_FRONT = '64 266 942 649';

export const ENVISION_KEYS = [-150, 155, 2310, 885];
const DPAD_AT = [200, 458];   // where the d-pad's lines meet the pad
// Leader lines start on the Envision's own button faces. The back view shows RB/RT on the left.
const CALLOUTS = {
  0: ['b', [485, 763], [485, 604], [521, 585]],
  1: ['l', [34, 437], [56, 437]], 2: ['l', [34, 385], [56, 385]],
  3: ['l', [34, 489], [56, 489]], 4: ['l', [34, 541], [56, 541]],
  5: ['t', [752, 232], [735, 258], [735, 427]],
  6: ['r', [996, 403], [848, 403], [821, 397]],
  7: ['r', [996, 465], [884, 465], [879, 459]],
  8: ['r', [996, 527], [843, 527], [822, 518]],
  9: ['t', [1882, 232], [1787, 232], [1772, 295]],
  10: ['t', [1677, 232], [1677, 286], [1756, 370]],
  11: ['l', [34, 603], [278, 603], [350, 570]],
  12: ['t', [1150, 232], [1240, 232], [1251, 295]],
  13: ['t', [1344, 232], [1344, 286], [1266, 370]],
  14: ['r', [996, 603], [783, 603], [725, 571]],
  15: ['t', [368, 232], [368, 365]],
  16: ['t', [616, 232], [616, 322], [697, 366]],
  17: ['b', [585, 763], [585, 649], [561, 621]],
  18: ['t', [170, 232], [170, 349], [195, 370]],
  19: ['t', [920, 232], [920, 350], [875, 371]],
  20: ['b', [1173, 909], [1173, 817], [1258, 705]],
  21: ['b', [1376, 909], [1376, 678], [1346, 628]],
  22: ['b', [1654, 909], [1654, 678], [1677, 628]],
  23: ['b', [1857, 909], [1857, 817], [1765, 705]],
};
for (let i = 0; i < 5; i++) {
  const x = 375 + i * 80, bottom = 225 + i * 155;
  CALLOUTS[24 + i] = ['b', [bottom, 909], [bottom, 851], [x, 735], [x, 706]];
}

export function keyCallouts(rows, lists, hasDrawing) {
  const [x, y, width, height] = ENVISION_KEYS;
  const labels = rows.map((r) => {
    const [side, point] = (hasDrawing && CALLOUTS[r.id]) || [];
    const pos = point ? ` style="--label-x:${(point[0] - x) / width * 100}%;--label-y:${(point[1] - y) / height * 100}%"` : '';
    const name = esc(r.name);
    const mapped = isChanged(r.bit, r.a) ? `<span class="env-key-action">${assignSign(r.a, lists)}</span>` : '';
    const word = [0, 15, 16, 17].includes(r.id);
    const token = GLY[r.id] && /^(?:[ABXY]|[LR][BT]|[PSG]\d)$/.test(r.name);
    return `<button type="button" class="env-key-label ${side ? `env-key-${side}` : ''}${word ? ' env-key-word' : ''}" data-box="${r.k}"${pos}
      title="${name} · ${esc(assignText(r.a, lists))}" aria-label="${name} · ${esc(assignText(r.a, lists))}">
      ${GLY[r.id] ? `<span class="env-key-sign">${GLY[r.id]}</span>` : ''}${token ? '' : `<span class="env-key-name">${name}</span>`}${mapped}</button>`;
  }).join('');
  // only the line of the chosen or pressed button is shown (CSS_KEYS); the d-pad's four share the way to the pad, each has all of it
  const lines = rows.map((r) => {
    const callout = CALLOUTS[r.id];
    if (!callout) return '';
    const points = callout.slice(1).concat(r.id >= 1 && r.id <= 4 ? [[56, 458], DPAD_AT] : []);
    return `<polyline class="om-line" data-line="${r.k}" points="${points.map((point) => point.join(',')).join(' ')}"/>`;
  }).join('');
  return { labels, lines: `<g class="om-lines" aria-hidden="true">${lines}</g>` };
}

export function keyRows(d) {
  return sorted(d.KeyAssignment).filter(([mask]) => mask !== '1').map(([mask, a]) => {
    const bit = bitOf(mask), id = DRAWING_ID[bit], drawing = BUTTONS[id];
    return { mask, bit, id, drawing, k: drawing ? String(id) : `x${mask}`, name: tName('cbtn', a.name || mask), a };
  });
}

export const CSS_KEYS = `
  .om-hero { padding-block: 4px; }
  .env-key-stage { width: min(100%, 1120px); container-type: inline-size; }
  .env-key-stage > svg { position: static; display: block; width: 100%; height: auto; overflow: hidden; }
  .env-key-stage .drawing-button text { font-size: 30px; }
  .om-tb { grid-column: 1 / -1; margin-top: 2px; }
  .env-key-labels { display: flex; flex-wrap: wrap; justify-content: center; gap: 6px; padding-block: 4px; }
  .env-key-label { display: inline-flex; align-items: center; gap: 5px; background: none; color: var(--text-2);
    border: 0; border-radius: 4px; padding: 3px 6px; cursor: pointer; font: 500 12px var(--font); }
  .env-key-sign { display: inline-grid; min-width: 20px; place-items: center; }
  .env-key-sign .om-g, .env-key-action .om-g { width: 19px; height: 19px; }
  .env-key-action { color: var(--accent-hi); max-width: 74px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .env-key-label:hover, .env-key-label.on { color: var(--text); }
  .env-key-label.sel { color: var(--accent-hi); background: rgb(111 135 255 / 13%); }
  .env-key-label:focus-visible { outline: 1.5px solid var(--accent-hi); outline-offset: 1px; }
  @container (min-width: 760px) {
    .env-key-label[style] { position: absolute; z-index: 1; left: var(--label-x); top: var(--label-y); }
    .env-key-label[style]:not(.env-key-word) .env-key-name, .env-key-word[style] .env-key-sign { display: none; }
    .env-key-l { flex-direction: row-reverse; transform: translate(-100%, -50%); }
    .env-key-r { transform: translateY(-50%); }
    .env-key-r .env-key-action { max-width: 33px; }
    .env-key-t { flex-direction: column-reverse; transform: translate(-50%, -100%); gap: 1px; }
    .env-key-b { flex-direction: column; transform: translateX(-50%); gap: 1px; }
  }
  @container (max-width: 759px) { .env-key-stage .om-lines { display: none; } }
  /* lines: only the one of the chosen button (or of a button pressed on the controller), it fades in, like on the mouse pages */
  .env-key-stage .om-line:not(.sel, .on) { display: none; }
  .env-key-stage .om-line { animation: om-line-in .25s var(--ease, ease-out); }
  @keyframes om-line-in { from { opacity: 0; } }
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
