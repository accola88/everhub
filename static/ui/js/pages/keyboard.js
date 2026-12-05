// Keyboards: lighting, key assignment, control dial and performance.
// Every page is driven by the device data and by the methods the backend device implements
// (see sectionsOf in app.js), so models added upstream get the pages they support automatically.
import { $, $$, esc, ui, mount, act, toast } from '../core.js';
import { t, fxName, tName, layoutName, locale, sortFx } from '../i18n.js';
import { api, get, post, put, del, rgbToHex, hexToRgb } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { clusterBanner } from './shared.js';
import { head, profileWrites } from './device.js';
import { fxIcon } from '../fxicons.js';
import { runEffect, effectCard, bindEffectCard, paintCard, bindPaintCard, shownLevel, isBlack } from '../effects.js';
import { drawKeyboard } from './kbdraw.js';
import { keyboardArt } from './kbart.js';
import { isStudioView, viewSwitchHtml, bindViewSwitch } from './view-style.js';

const selKeys = new Set();       // lighting: several keys
let selAll = false;              // lighting: "All" chosen - the colour goes to the whole keyboard
let firstLight = true;           // Esc is preselected once; "None" stays empty afterwards
const unsaved = new Set();       // keyboards with colour changes not yet saved in their colour profile
const lightDrafts = new Map();
const savingLight = new Set();
let lightRender = 0;
let assignKey;                   // key assignment: one key (undefined: pick one automatically, null: none chosen)

/* ---------- key labels: symbols for special keys, short text otherwise ---------- */
const KI = (d) => `<svg class="ki" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
const ENTER = `<span class="key-stack">${KI('<path d="M19 5v7a3 3 0 0 1-3 3H6"/><path d="M10 11l-4 4 4 4"/>')}<small>Enter</small></span>`;
const SYM = {
  pf: KI('<circle cx="12" cy="8" r="3.5"/><path d="M5 20c1-4 4-6 7-6s6 2 7 6"/>'),
  lock: KI('<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>'),
  mute: KI('<path d="M4 9h4l5-4v14l-5-4H4z"/><path d="M17 9l4 6M21 9l-4 6"/>'),
  bright: KI('<circle cx="12" cy="12" r="3.5"/><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6l1.4 1.4M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4"/>'),
  stop: KI('<rect x="6" y="6" width="12" height="12" rx="1.5"/>'), prev: KI('<path d="M19 6l-8 6 8 6zM6 6v12"/>'),
  play: KI('<path d="M5 6l8 6-8 6zM16 6v12M20 6v12"/>'), next: KI('<path d="M5 6l8 6-8 6zM18 6v12"/>'),
  win: KI('<rect x="4" y="4" width="7" height="7"/><rect x="13" y="4" width="7" height="7"/><rect x="4" y="13" width="7" height="7"/><rect x="13" y="13" width="7" height="7"/>'),
  menu: KI('<path d="M5 7h14M5 12h14M5 17h14"/>'), tab: KI('<path d="M4 12h14M14 8l4 4-4 4M20 6v12"/>'),
  caps: KI('<path d="M12 4l7 8h-4v4H9v-4H5z"/><path d="M9 20h6"/>'), shift: KI('<path d="M12 4l8 9h-4.5v7h-7v-7H4z"/>'),
  back: KI('<path d="M21 6H9l-6 6 6 6h12z"/><path d="M12 10l4 4M16 10l-4 4"/>'),
  num: KI('<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M10 9l2-1.5V16"/>'),
  up: KI('<path d="M12 19V5M6 11l6-6 6 6"/>'), down: KI('<path d="M12 5v14M6 13l6 6 6-6"/>'),
  left: KI('<path d="M19 12H5M11 6l-6 6 6 6"/>'), right: KI('<path d="M5 12h14M13 6l6 6-6 6"/>'),
  enter: ENTER
};
const SYM_OF = {
  pf: 'pf', '👤': 'pf', lock: 'lock', '🔒': 'lock', mute: 'mute', '🔈🛇': 'mute', '🔆': 'bright', stop: 'stop', prev: 'prev', play: 'play', next: 'next',
  win: 'win', menu: 'menu', menü: 'menu', tab: 'tab', caps: 'caps', capslock: 'caps', 'caps lock': 'caps', feststell: 'caps', shift: 'shift', umschalt: 'shift',
  enter: 'enter', ent: 'enter', '<---': 'back', backspace: 'back', num: 'num', '↑': 'up', '↓': 'down', '←': 'left', '→': 'right'
};
const TEXT_OF = { sz: 'ß', "'`": '´' };
// readable text of a key name, also used in titles and lists
export function keyText(name) {
  let n = (name || '').trim();
  if (/^-{3,}$/.test(n)) return '';
  if (TEXT_OF[n.toLowerCase()]) return TEXT_OF[n.toLowerCase()];
  const two = /^(\S{1,2}) \S{1,2}$/.exec(n);       // "^ °", ", ;" -> main character only
  if (two && !/^pos/i.test(n)) n = two[1];
  if (/^[A-ZÄÖÜ]{3,}$/.test(n)) n = n[0] + n.slice(1).toLowerCase();   // ESC -> Esc
  return n;
}
export function keyTitle(name) {
  const l = (name || '').trim().toLowerCase();
  if (l === 'dial') return t('nav.dial');
  if (/^(wh|rad|w)\s*[+-]$/.test(l)) return `${t('kb.wheel')} ${l.slice(-1)}`;
  if (l === 'pf') return t('dev.profile');
  return keyText(name) || name;
}
function keyLabel(name) {
  const l = (name || '').trim().toLowerCase();
  if (SYM_OF[l]) return SYM[SYM_OF[l]];
  if (l === 'dial' || /^(wh|rad|w)\s*[+-]$/.test(l)) return '';
  return esc(keyText(name));
}

/* ---------- layout data ---------- */
const keyboardOf = (d) => { const p = d.DeviceProfile || {}; return p.Keyboards?.[p.Profile] || null; };
const rowsOf = (kb) => Object.keys(kb?.row || {}).sort((a, b) => a - b).map((k) => [k, kb.row[k]]);
const keysOf = (row) => Object.keys(row.keys || {}).sort((a, b) => a - b).map((k) => [k, row.keys[k]]);

// classic markup: only used to measure the geometry (and as fallback drawing)
/* colour a key shows: zone keyboards (K55 family) colour by zone, wireless keyboards on the receiver
   (Usb false) only know one colour for the whole board, all others per key */
const zonesOf = (kb) => (kb?.zones && Object.keys(kb.zones).length ? kb.zones : null);
const onReceiver = (d) => d.Usb === false;
function keyColor(d, kb, k) {
  const z = zonesOf(kb);
  if (z) return z[k.zone]?.color || { red: 40, green: 42, blue: 46 };
  if (onReceiver(d) && kb.color) return kb.color;
  return k.color;
}
const has = (dev, m) => (dev.methods || []).includes(m);
const dimColor = (c, f) => (f >= 1 || !c ? c : { ...c, red: Math.round(c.red * f), green: Math.round(c.green * f), blue: Math.round(c.blue * f) });
// a key's colour on the drawing: its key and the glow paths of the same key (round and side keys, the dial, the logo, keys
// sharing a cap); a black colour or none = drawn without colour
const paintKey = (root, id, c) => root.querySelectorAll(`[data-key="${id}"], [data-glow="${id}"]`)
  .forEach((el) => el.style.setProperty('--kc', !c || isBlack(c) ? null : c));
/* What the device brightness acts on, as the drivers do it: a stepless slider (ChangeDeviceBrightnessValue) dims everything;
   brightness steps (ChangeDeviceBrightness, 1 = 30 %, 2 = 60 %, 3 = 100 %) dim the running effect and the static colour, the K100
   only the effects; per-key colours ("keyboard") are sent as they are. Returns the factor for the effect / colours, or null. */
function deviceDim(dev, d, effect) {
  const p = d.DeviceProfile || {};
  if (typeof p.BrightnessSlider === 'number' && has(dev, 'ChangeDeviceBrightnessValue')) return p.BrightnessSlider / 100;
  if (!stepsApply(dev, d, effect)) return null;
  return { 1: 0.3, 2: 0.6, 3: 1 }[p.Brightness] ?? null;
}
// "static" where the brightness steps leave it alone (K100) and no stepless slider exists: a level slider in the card
// darkens the colour itself (the hardware brightness of the K100 is set with its dial only)
function colorLevelOn(dev, d, effect) {
  return effect === 'static' && !stepsApply(dev, d, effect) && deviceDim(dev, d, effect) === null;
}
function stepsApply(dev, d, effect) {
  if (effect === 'keyboard') return false;
  if (effect === 'static' && /^k100\.html$/i.test(d.Template || dev.template || '')) return false;
  return true;
}

function keyboardDom(d, kb, sel = new Set()) {
  return `<div class="keyboard ${esc(d.UIKeyboard || 'keyboard-8')}">${rowsOf(kb).map(([rid, row]) => `
    <div class="${esc(d.UIKeyboardRow || '')} ${row.top === 65 ? 'keyboard-margin-top' : ''}" style="${esc(row.overrideCss || '')}">${keysOf(row).map(([id, k]) => `
      ${(k.keyEmpty || []).map((c) => `<div class="${esc(c)}"></div>`).join('')}${(k.spacing || []).map(() => '<div class="keyboard-key-empty"></div>').join('')}
      <div class="${esc(k.keySpace || 'keyboard-key')} ${esc(k.css || '')} ${sel.has(+id) ? 'sel' : ''}"
        data-key="${id}" data-row="${rid}" title="${esc(k.keyName || 'LED')}" style="--kc:${k.noColor ? 'var(--text-2)' : rgbToHex(keyColor(d, kb, k))}">${keyLabel(k.keyName)}</div>`).join('')}
    </div>`).join('')}</div>`;
}
const FALLBACK_CSS = `
  :host { --kb-key: clamp(22px, 2.15vw, 34px); --kb-gap: 5px; --kb-radius: 5px; display: block; font-family: 'Barlow', system-ui, sans-serif; }
  .keyboard { background: none !important; padding: 14px 16px !important; border-radius: 12px; box-shadow: inset 0 0 0 1.5px rgba(255,255,255,.34); }
  .keyboard-key, [class*="keyboard-key-"]:not(.keyboard-key-empty) { background: transparent !important; border: 1px solid rgba(255,255,255,.18) !important;
    box-shadow: inset 0 -2px 0 0 var(--kc) !important; color: var(--kc) !important; font-size: 11px; }
  .sel { border-color: #6a7ef0 !important; background: rgba(79,102,232,.16) !important; }
  .ki { width: 14px; height: 14px; } .key-stack { display: grid; justify-items: center; gap: 2px; line-height: 1; } .key-stack small { font-size: 9px; }
`;

// a key chosen with Enter or Space gets the focus back when the page is drawn again (else it falls to the page body and
// a keyboard user has to tab through every key again)
let refocus = null;   // { serial, key }

/* draws the keyboard into host; onKey(id, event) on click */
async function mountKeyboard(host, dev, d, kb, { sel, colors = true, changed = null, onKey, dim = 1 }) {
  const root = host.shadowRoot || host.attachShadow({ mode: 'open' });
  const p = d.DeviceProfile || {};
  // row + id: a few layout files reuse a key id in two rows; colours as the classic page shows them
  const keyMap = new Map(rowsOf(kb).flatMap(([rid, r]) => keysOf(r).map(([id, k]) => [`${rid}:${id}`, { ...k, color: dimColor(keyColor(d, kb, k), dim) }])));
  const ok = await drawKeyboard(root, {
    cacheKey: `${dev.serial}|${p.Profile}|${p.Layout}|${keyMap.size}`, classicHtml: keyboardDom(d, kb),
    keyOf: (uid) => keyMap.get(uid) || {}, selKeys: sel, label: keyLabel, colors, changed,
    art: keyboardArt(d.Template || dev.template, p.Layout)
  });
  if (!ok) root.innerHTML = `<link rel="stylesheet" href="/static/css/themes/default.css"><style>${FALLBACK_CSS}</style>${keyboardDom(d, kb, sel)}`;
  root.addEventListener('click', (e) => { const k = e.target.closest('[data-key]'); if (k) onKey(+k.dataset.key, e); });
  root.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' && e.key !== ' ') return;
    const key = e.target.closest('svg [data-key][role="button"]');
    if (!key) return;
    e.preventDefault();
    refocus = { serial: dev.serial, key: key.dataset.key };
    onKey(+key.dataset.key, e);
  });
  if (refocus?.serial === dev.serial) {
    root.querySelector(`svg [data-key="${CSS.escape(refocus.key)}"][role="button"]`)?.focus({ preventScroll: true });
    refocus = null;
  }
  return keyMap;
}
/* Which effect LED colours a key, as the drivers copy the effect output into their packets. Read from the data,
   so every model and future ones follow without a table:
   - zone keyboards (K55 family): effect LED i lights zone i+1 -> key LED = zone - 1, N = number of zones
   - interleaved buffers (K100, K70 PRO / MAX / CORE, Vanguard, Clipper ...): packetIndex points at the R byte of
     LED pi/3; recognisable because every index is a multiple of 3 and they reach beyond LEDChannels
   - planar / split buffers (K55 PRO XT, K60, K65 RGB, K68, K70 MK2, Strafe, K95 ...): LED = packetIndex
   LEDs at or beyond LEDChannels stay dark, as in the drivers. Returns key -> LED index or null, with .n = N. */
function ledMapping(d, kb, keys) {
  const z = zonesOf(kb);
  if (z) {
    const f = (k) => (k?.zone > 0 && z[k.zone] ? k.zone - 1 : null);
    f.n = Object.keys(z).length;
    return f;
  }
  const pis = keys.flatMap(([, k]) => k.packetIndex || []);
  const n = +d.LEDChannels || 0;
  const interleaved = pis.length > 0 && pis.every((i) => i % 3 === 0) && Math.max(...pis) >= n;
  const N = n || (interleaved ? Math.max(0, ...pis) / 3 + 1 : Math.max(0, ...pis) + 1);
  const f = (k) => {
    const pi = k?.packetIndex?.[0];
    if (pi === undefined) return null;
    const i = interleaved ? Math.floor(pi / 3) : pi;
    return i < N ? i : null;
  };
  f.n = N;
  return f;
}

const allKeys = (kb) => rowsOf(kb).flatMap(([, r]) => keysOf(r)).map(([id, k]) => [+id, k]);
const isLight = (k) => k.onlyColor && (!k.keyName || /^\d+$/.test(k.keyName.trim()));

export async function render({ dev, sec }) {
  const d = store.data[dev.serial], kb = keyboardOf(d);
  // wireless keyboard whose receiver lost it: the classic page shows "no device" as well
  if (d?.Connected === false) { mount(`kb-${dev.serial}-off`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1">${t('kb.offline')}</p>`); return; }
  if (!kb) { mount(`kb-${dev.serial}`, `${head(dev)}<p class="empty-note">${t('kb.noLayout')}</p>`); return; }
  if (sec === 'keys') return renderKeys(dev, d, kb);
  if (sec === 'actuation') return renderActuation(dev, d, kb);
  if (sec === 'dial') return renderDial(dev, d);
  if (sec === 'perf') return renderPerf(dev, d);
  return renderLight(dev, d, kb);
}

/* one section of the toolbar under the keyboard: a small label (or title block) above its controls */
// one line per section: its name as small text, then the controls (symbols only on buttons that are clear by
// themselves: settings, save, reset, selection tools). The first argument (a symbol) is kept for sections that
// may want one later; the name is what is shown.
export function tbSec(icon, label, controls, cls = '', hint = '') {
  return `<div class="kd-sec ${cls}" role="group" aria-label="${esc(label)}" ${hint ? `title="${esc(hint)}"` : ''}><span class="kd-lbl">${esc(label)}</span><div class="kd-row">${controls}</div></div>`;
}
// line symbols of the dock (own drawings, same style as the navigation icons)
export const DI = Object.fromEntries(Object.entries({
  fx: '<path d="M11 3.5l1.7 4.6 4.6 1.7-4.6 1.7L11 16.1l-1.7-4.6L4.7 9.8l4.6-1.7z"/><path d="M18 14.5l.8 2.1 2.1.8-2.1.8-.8 2.1-.8-2.1-2.1-.8 2.1-.8z"/>',
  sel: '<path d="M6 3.5l12 7.2-5.3 1.3 3.1 5.6-2.4 1.3-3.1-5.6-4.3 3.4z"/>',
  row: '<rect x="3" y="9.5" width="18" height="5" rx="1.5"/><path d="M3 5h18M3 19h18" opacity=".4"/>',
  all: '<rect x="3.5" y="3.5" width="17" height="17" rx="3"/><path d="M8 12.2l2.8 2.8L16 9.5"/>',
  none: '<rect x="3.5" y="3.5" width="17" height="17" rx="3" stroke-dasharray="3 2.6"/><path d="M9.5 9.5l5 5M14.5 9.5l-5 5"/>',
  prof: '<path d="M12 3.5l8.5 4.6L12 12.7 3.5 8.1z"/><path d="M3.5 12.2l8.5 4.6 8.5-4.6M3.5 16.2l8.5 4.6 8.5-4.6"/>',
  key: '<rect x="3" y="5" width="18" height="14" rx="2.5"/><path d="M7 9.5h.01M10.3 9.5h.01M13.7 9.5h.01M17 9.5h.01M8 14.5h8"/>',
  func: '<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M12 2.8l1.5 2.2 2.6-.7.7 2.6 2.5 1-.8 2.5L20.2 12l-1.7 1.6.8 2.5-2.5 1-.7 2.6-2.6-.7L12 21.2l-1.5-2.2-2.6.7-.7-2.6-2.5-1 .8-2.5L3.8 12l1.7-1.6-.8-2.5 2.5-1 .7-2.6 2.6.7z"/>',
  save: '<path d="M5 3.5h11l3.5 3.5v11.5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5.5a2 2 0 0 1 2-2z"/><path d="M7.5 3.5v4.5h8V3.5"/><rect x="7" y="13" width="10" height="7.5" rx="1"/>',
  reset: '<path d="M4.5 12a7.5 7.5 0 1 0 2.2-5.3"/><path d="M4.5 3.8v4.5H9"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2.2M12 19.3v2.2M4.6 4.6l1.6 1.6M17.8 17.8l1.6 1.6M2.5 12h2.2M19.3 12h2.2M4.6 19.4l1.6-1.6M17.8 6.2l1.6-1.6"/>',
  auto: '<circle cx="12" cy="12" r="8.5"/><path d="M9 15.5l3-7.5 3 7.5M10.1 13h3.8"/>',
  sync: '<path d="M4.5 10a7.5 7.5 0 0 1 13.4-3.5L20 9"/><path d="M20 4.5V9h-4.5"/><path d="M19.5 14a7.5 7.5 0 0 1-13.4 3.5L4 15"/><path d="M4 19.5V15h4.5"/>'
}).map(([k, d]) => [k, `<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${d}</svg>`]));

/* ---------- pressing a real key selects it on the drawing ---------- */
// USB HID usage of the browser key codes; layouts whose LED index is usage × 3 (K100, K70 CORE, K65 PLUS ...) match exactly
const HID = Object.fromEntries([
  ...'ABCDEFGHIJKLMNOPQRSTUVWXYZ'.split('').map((c, i) => [`Key${c}`, 4 + i]),
  ...'1234567890'.split('').map((c, i) => [`Digit${c}`, 30 + i]),
  ['Enter', 40], ['Escape', 41], ['Backspace', 42], ['Tab', 43], ['Space', 44], ['Minus', 45], ['Equal', 46], ['BracketLeft', 47], ['BracketRight', 48],
  ['Backslash', 49], ['IntlHash', 50], ['Semicolon', 51], ['Quote', 52], ['Backquote', 53], ['Comma', 54], ['Period', 55], ['Slash', 56], ['CapsLock', 57],
  ...Array.from({ length: 12 }, (_, i) => [`F${i + 1}`, 58 + i]), ['PrintScreen', 70], ['ScrollLock', 71], ['Pause', 72], ['Insert', 73], ['Home', 74],
  ['PageUp', 75], ['Delete', 76], ['End', 77], ['PageDown', 78], ['ArrowRight', 79], ['ArrowLeft', 80], ['ArrowDown', 81], ['ArrowUp', 82], ['NumLock', 83],
  ['NumpadDivide', 84], ['NumpadMultiply', 85], ['NumpadSubtract', 86], ['NumpadAdd', 87], ['NumpadEnter', 88],
  ...'123456789'.split('').map((c, i) => [`Numpad${c}`, 89 + i]), ['Numpad0', 98], ['NumpadDecimal', 99], ['IntlBackslash', 100], ['ContextMenu', 101],
  ['ControlLeft', 224], ['ShiftLeft', 225], ['AltLeft', 226], ['MetaLeft', 227], ['ControlRight', 228], ['ShiftRight', 229], ['AltRight', 230], ['MetaRight', 231]
]);
export { HID as HID_USAGE };   // browser key code -> USB HID usage (also the SCUF OMEGA's keyboard assignment)
// other layouts: the key's label in any of the layout languages (upper case)
const NAMED = {
  Escape: ['ESC', 'ECHAP'], Tab: ['TAB'], CapsLock: ['CAPS', 'CAPSLOCK', 'MAYUS', 'BLOQ MAYUS', 'VERR MAJ', 'FESTSTELL'], Enter: ['ENTER', 'INVIO', 'ENT', 'ENTRÉE', 'INTRO', 'EINGABE'],
  NumpadEnter: ['ENTER', 'INVIO', 'ENT', 'ENTRÉE', 'INTRO'], Backspace: ['<---', 'BACKSPACE', '⌫', 'RETROCESO', 'RÜCKTASTE'],
  ShiftLeft: ['SHIFT', 'UMSCHALT', 'MAJ', 'MAYÚS', '⇧'], ShiftRight: ['SHIFT', 'UMSCHALT', 'MAJ', 'MAYÚS', '⇧'],
  ControlLeft: ['CTRL', 'STRG'], ControlRight: ['CTRL', 'STRG'], AltLeft: ['ALT'], AltRight: ['ALT GR', 'ALTGR', 'ALT'], MetaLeft: ['WIN'], MetaRight: ['WIN'],
  ContextMenu: ['MENU', 'MENÜ'], Space: ['----------', 'SPACE', 'SPAZIO', 'ESPACIO', 'LEERTASTE', 'ESPACE'],
  PrintScreen: ['PRTSC', 'DRUCK', 'STAMP', 'IMPR', 'IMPR PANT', 'IMP ÉCR'], ScrollLock: ['SCRLK', 'ROLLEN', 'BLOC SC', 'BLOC DÉFIL', 'BLOQ DESPL'], Pause: ['PAUSE', 'PAUSA'],
  Insert: ['INS', 'INSERT', 'EINFG', 'INSER', 'INSERT'], Delete: ['DEL', 'ENTF', 'CANC', 'SUPPR', 'SUPR'], Home: ['HOME', 'POS1', 'POS 1', 'INIZIO', 'INICIO', 'DÉBUT'],
  End: ['END', 'ENDE', 'FINE', 'FIN'], PageUp: ['PGUP', 'BILD↑', 'PAG▲', 'RE PÁG', 'PG PRÉC'], PageDown: ['PGDN', 'BILD↓', 'PAG▼', 'AV PÁG', 'PG SUIV'],
  NumLock: ['NUM', 'BLOC NUM', 'NUMLOCK', 'VERR NUM'], ArrowUp: ['↑', '▲', '⬆'], ArrowDown: ['↓', '▼', '⬇'], ArrowLeft: ['←', '◄', '⬅'], ArrowRight: ['→', '►', '➡'],
  ...Object.fromEntries(Array.from({ length: 24 }, (_, i) => [`F${i + 1}`, [`F${i + 1}`]]))
};
function physicalKey(e, kb) {
  const keys = allKeys(kb).filter(([, k]) => !k.onlyColor);
  const pi = (k) => (Array.isArray(k.packetIndex) ? k.packetIndex[0] : k.packetIndex);
  const norm = (s) => String(s || '').trim().toUpperCase();
  const a = keys.find(([, k]) => norm(k.keyName) === 'A');
  if (a && pi(a[1]) === 12 && HID[e.code]) {
    const hit = keys.find(([, k]) => pi(k) === HID[e.code] * 3);
    if (hit) return hit[0];
  }
  let cands = [];
  if (NAMED[e.code]) cands = keys.filter(([, k]) => NAMED[e.code].includes(norm(k.keyName)));
  else {
    // numpad keys by their code (with Num Lock off the browser reports "Home", "End" ... instead of the digit)
    const pad = /^Numpad(\d)$/.exec(e.code)?.[1] ?? { NumpadDecimal: '.', NumpadAdd: '+', NumpadSubtract: '-', NumpadMultiply: '*', NumpadDivide: '/' }[e.code];
    const ch = norm(pad ?? (e.key && e.key.length === 1 ? e.key : '')), parts = (k) => norm(k.keyName).split(/\s+/);
    if (!ch) return null;
    cands = keys.filter(([, k]) => parts(k)[0] === ch);
    if (!cands.length) cands = keys.filter(([, k]) => parts(k).includes(ch));
  }
  if (!cands.length) return null;
  // right-hand twins and the numpad lie further right in the rows
  const right = e.location === 2 || e.location === 3 || /Right$/.test(e.code);
  return (right ? cands[cands.length - 1] : cands[0])[0];
}
// one listener for the whole UI; the current keyboard page hands in what a press should do
let physHandler = null;
// a modifier pressed alone is a key like any other, but it counts when it is let go without a click or another key in
// between: held down for Ctrl / Shift + click it only adds keys to the selection
let heldModifier = null;
const isModifier = (e) => /^(Control|Shift|Alt|Meta)/.test(e.code);
window.addEventListener('keydown', (e) => {
  if (!physHandler || e.repeat || e.defaultPrevented) return;
  if (e.target.closest?.('input, select, textarea, [contenteditable], .menu, [role="menu"], [role="listbox"]')) return;
  if (isModifier(e)) { heldModifier = e; return; }
  heldModifier = null;
  // shortcuts (Ctrl+R, Alt+Tab ...) stay with the browser
  if (e.ctrlKey || e.metaKey || e.altKey) return;
  if (!physHandler(e)) return;
  // keys that would scroll or press the focused button
  if (/^(Space|Enter|NumpadEnter|Arrow|Page|Home|End)/.test(e.code)) e.preventDefault();
});
window.addEventListener('pointerdown', () => { heldModifier = null; }, true);
window.addEventListener('blur', () => { heldModifier = null; });
window.addEventListener('keyup', (e) => {
  const held = heldModifier;
  heldModifier = null;
  if (held && physHandler && e.code === held.code) physHandler(held);
});
function onPhysicalKey(host, kb, pick) {
  physHandler = (e) => {
    if (!document.body.contains(host)) { physHandler = null; return false; }
    const id = physicalKey(e, kb);
    if (id === null || id === undefined) return false;
    pick(+id); return true;
  };
}

/* ---------- lighting ---------- */
async function renderLight(dev, d, kb) {
  const route = location.hash, renderId = ++lightRender;
  const p = d.DeviceProfile || {};
  const rgbProfiles = (await api.rgbProfiles(dev.serial).catch(() => ({}))).profiles || {};
  if (location.hash !== route || lightRender !== renderId) return;
  const keys = allKeys(kb), byId = new Map(keys);
  if (![...selKeys].every((id) => byId.has(id))) selKeys.clear();
  if (!selKeys.size && !selAll && firstLight) { const esc0 = keys.find(([, k]) => /^esc$/i.test((k.keyName || '').trim())); if (esc0) selKeys.add(esc0[0]); }
  firstLight = false;
  // wireless keyboards on the receiver run the keyboard's own effects: RGBModes is then a map id -> name and the
  // active one is SlipstreamRGBProfile (as the classic page); those effects cannot be previewed or edited here
  const hwFx = d.RGBModes && !Array.isArray(d.RGBModes) && typeof d.RGBModes === 'object';
  const activeEffect = (hwFx ? p.SlipstreamRGBProfile : p.RGBProfile) || 'keyboard';
  const userProfile = Object.entries(d.userProfiles || {}).find(([, profile]) => profile.Active)?.[0] || 'default';
  const draftKey = JSON.stringify([dev.serial, userProfile]);
  const draft = lightDrafts.get(draftKey) || { effect: null, settings: new Map() };
  const trackDraft = () => {
    if (draft.effect || draft.settings.size) lightDrafts.set(draftKey, draft);
    else lightDrafts.delete(draftKey);
  };
  const effect = draft.effect ?? activeEffect, custom = effect === 'keyboard';
  const prof = draft.settings.get(effect)?.profile || rgbProfiles[effect] || {};
  const modes = hwFx ? Object.keys(d.RGBModes) : (Array.isArray(d.RGBModes) ? d.RGBModes : Object.keys(rgbProfiles));
  const effects = sortFx([['keyboard', t('kb.custom')], ...modes.filter((m) => m !== 'keyboard').map((m) => [m, hwFx ? tName('kbfx', d.RGBModes[m]) : fxName(m)])], ['keyboard']);
  const zones = zonesOf(kb);
  // which keys one colour can go to: zones (current / all), only the whole board over the receiver, else key/row/selection/all
  const scopes = zones ? [['0', t('kb.scopeZone')], ['2', t('kb.scopeAllZones')]]
    : onReceiver(d) ? [['2', t('kb.scopeAll')]]
    : [['0', t('kb.scopeKey')], ['1', t('kb.scopeRow')], ['3', t('kb.scopeSel')], ['2', t('kb.scopeAll')]];
  // device-wide extras of some models, as further toolbar sections
  const extra = [];
  if (typeof p.BrightnessSlider === 'number' && has(dev, 'ChangeDeviceBrightnessValue')) extra.push(tbSec(DI.sun, t('light.brightness'), ui.slider(0, 100, p.BrightnessSlider, t('light.brightness'), ' %', 1, 'data-kbright'), 'kd-slider'));
  // keyboards whose driver only knows brightness steps (K100, K70 PRO, VANGUARD ...): its steps (without 0, "as the profile sets
  // it"), shown only while they act (not on per-key colours, see deviceDim); the colour's own brightness is in the colour card
  else if (has(dev, 'ChangeDeviceBrightness') && d.Brightness && typeof d.Brightness === 'object' && 'Brightness' in p && !hwFx && stepsApply(dev, d, effect)) {
    const steps = Object.entries(d.Brightness).filter(([v]) => +v > 0).sort(([a], [b]) => a - b);
    extra.push(tbSec(DI.sun, t('light.brightness'), ui.seg(steps, p.Brightness, t('light.brightness'), 'data-kblevel'), '', `${t('light.brightness')} – ${t('kb.brightStepsHint')}`));
  }
  if (has(dev, 'UpdateAutoBrightness') && 'AutoBrightness' in p) extra.push(tbSec(DI.auto, t('kb.autoBright'), ui.toggle(+p.AutoBrightness === 1, t('kb.autoBright'), 'data-kauto'), '', `${t('kb.autoBright')} – ${t('kb.autoBrightHint')}`));
  if (has(dev, 'ProcessSetKeyboardLiveSync')) extra.push(tbSec(DI.sync, t('kb.liveSync'), ui.toggle(!!p.KeyboardLiveSync, t('kb.liveSync'), 'data-ksync'), '', `${t('kb.liveSync')} – ${t('kb.liveSyncHint')}`));
  const last = [...selKeys].at(-1), lastKey = last !== undefined ? byId.get(last) : null;
  const profiles = Array.isArray(p.Profiles) ? p.Profiles : Object.keys(p.Keyboards || {});
  const title = zones ? (lastKey?.zone ? t('kb.zone', { n: lastKey.zone }) : t('kb.pickZone')) : onReceiver(d) ? t('kb.wholeBoard')
    : selKeys.size > 1 ? t('kb.selected', { n: selKeys.size }) : !lastKey ? t('kb.pick') : isLight(lastKey) ? t('kb.lightbar') : t('kb.keyTitle', { name: keyTitle(lastKey.keyName) });
  const sub = zones ? (lastKey ? t('kb.zoneOf', { name: keyTitle(lastKey.keyName) }) : '') : onReceiver(d) ? t('kb.receiverNote')
    : selKeys.size > 1 ? t('kb.multi') : !lastKey ? '' : isLight(lastKey) ? t('kb.led') : t('kb.singleKey');
  // one toolbar under the keyboard: effect | selection + colour (or the effect's settings) | colour profile | extras.
  // Colouring: select keys on the keyboard (or with Row / All / None), a click on a colour colours them at once.
  const tools = onReceiver(d) ? [] : zones ? [['all', t('kb.scopeAllZones'), DI.all]] : [['row', t('kb.selRow'), DI.row], ['all', t('kb.selAll'), DI.all], ['none', t('kb.selNone'), DI.none]];
  // short: just the key ("Esc"), "3 keys", "Zone 2", "All keys" ...
  const selText = onReceiver(d) ? t('kb.wholeBoard') : selAll ? (zones ? t('kb.scopeAllZones') : t('kb.allKeys')) : !selKeys.size ? t('kb.nothingSel')
    : !zones && selKeys.size === 1 && lastKey ? (isLight(lastKey) ? t('kb.lightbar') : keyTitle(lastKey.keyName)) : title;
  const canPaint = selKeys.size || selAll || onReceiver(d);
  const middle = custom
    ? tbSec(DI.sel, t('kb.selection'),
      `<span class="kd-val" data-kd-seltext>${esc(selText)}</span>
       ${tools.length ? `<span class="kd-group">${tools.map(([v, l, ic]) => `<button type="button" data-ksel="${v}" aria-pressed="${v === 'all' && selAll}" aria-label="${esc(l)}" title="${esc(l)}">${ic}</button>`).join('')}</span>` : ''}
       <span class="kd-div" aria-hidden="true"></span>
       <span class="kd-paint ${canPaint ? '' : 'off'}" data-kd-paint title="${esc(t('kb.colourHint'))}">${paintCard({ title, sub, color: lastKey ? rgbToHex(keyColor(d, kb, lastKey)) : '#ffffff', brightness: true })}</span>`, 'kd-colour')
    : hwFx ? tbSec(DI.fx, esc(effects.find(([v]) => v === effect)?.[1] || effect), `<span class="kd-note">${t('kb.hwFxNote')}</span>`)
    : tbSec(DI.fx, fxName(effect), `<div class="kd-fx" data-fxcard>${effectCard(effect, prof, { colorLevel: colorLevelOn(dev, d, effect) })}</div>`, '', `${fxName(effect)} – ${t('kb.customNote')}`);
  // effect list as an own menu: a native select opens upwards when the dock sits low in the window
  const fxLabel = effects.find(([v]) => v === effect)?.[1] ?? fxName(effect);
  const fxMenu = `<div class="pmenu kd-pmenu kd-fxmenu">
      <button type="button" data-kfxmenu aria-haspopup="listbox" aria-expanded="false" aria-label="${esc(t('light.effect'))}: ${esc(fxLabel)}"><b>${esc(fxLabel)}</b>
        <svg width="9" height="5" viewBox="0 0 9 5" aria-hidden="true"><path d="M.5.5l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.2"/></svg></button>
      <div class="menu" role="listbox" aria-label="${esc(t('light.effect'))}" hidden>
        ${effects.map(([v, l]) => `<button type="button" role="option" aria-selected="${v === effect}" data-kfx="${esc(v)}" class="${v === effect ? 'active' : ''}">${esc(l)}</button>`).join('')}
      </div></div>`;
  const profMenu = profiles.length ? `<div class="pmenu kb-cpmenu" title="${esc(t('kb.colorProfileHint'))}">
      <button type="button" data-kpmenu aria-haspopup="menu" aria-expanded="false" aria-label="${esc(t('kb.colorProfile'))}: ${esc(p.Profile)}">${t('kb.colorProfile')} <b>${esc(p.Profile)}</b>
        <svg width="9" height="5" viewBox="0 0 9 5" aria-hidden="true"><path d="M.5.5l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.2"/></svg></button>
      <div class="menu" role="menu" hidden>
        <div class="m-label">${t('kb.colorProfile')}</div>
        ${profiles.map((n) => `<button type="button" role="menuitem" data-kprof="${esc(n)}" class="${n === p.Profile ? 'active' : ''}">${esc(n)}</button>`).join('')}
        <hr>
        <button type="button" role="menuitem" data-ksaveas>${t('kb.saveAs')}</button>
        ${has(dev, 'DeleteKeyboardProfile') && p.Profile !== 'default' ? `<button type="button" role="menuitem" class="danger" data-kdel>${t('kb.delete')}</button>` : ''}
      </div></div>` : '';
  // two looks of the same page, chosen at the top right and kept: "Kompakt" (toolbar under the keyboard) and
  // "Studio" (effects as tiles, the effect's settings next to them). Both have the colour profile in the header next to
  // the view switch and, while something is not saved, the save bar at the bottom of the page.
  const studio = isStudioView();
  const viewSwitch = viewSwitchHtml();
  // studio, custom colours: the selection as small key caps with labelled tools, then the colours
  const selCaps = (() => {
    if (onReceiver(d)) return `<span class="ks-none">${esc(t('kb.wholeBoard'))}</span>`;
    if (selAll) return `<span class="ks-cap">${esc(zones ? t('kb.scopeAllZones') : t('kb.allKeys'))}</span>`;
    if (!selKeys.size) return `<span class="ks-none">${esc(t('kb.pickOnBoard'))}</span>`;
    if (zones) return `<span class="ks-cap">${esc(title)}</span>`;
    const names = [...selKeys].map((id) => byId.get(id)).filter(Boolean).map((k) => (isLight(k) ? t('kb.lightbar') : keyTitle(k.keyName)));
    return names.slice(0, 8).map((n) => `<span class="ks-cap">${esc(n)}</span>`).join('') + (names.length > 8 ? `<span class="ks-more">+${names.length - 8}</span>` : '');
  })();
  const studioCustom = `<div class="ks-custom">
      <div class="ks-block"><div class="ks-bl">${t('kb.selection')}</div>
        <div class="ks-caps" data-kd-seltext>${selCaps}</div>
        ${tools.length ? `<div class="ks-tools">${tools.map(([v, l, ic]) => `<button type="button" class="ks-tool" data-ksel="${v}" aria-pressed="${v === 'all' && selAll}">${ic}<span>${esc(l)}</span></button>`).join('')}</div>` : ''}
      </div>
      <div class="ks-block"><div class="ks-bl">${t('fx.color')}<span class="ks-hint">${t('kb.colourHintShort')}</span></div>
        <span class="kd-paint ks-paint ${canPaint ? '' : 'off'}" data-kd-paint>${paintCard({ title, sub, color: lastKey ? rgbToHex(keyColor(d, kb, lastKey)) : '#ffffff', brightness: true })}</span>
      </div>
    </div>`;
  const canSaveColours = profiles.includes(p.Profile);
  const lightingDirty = () => (draft.effect ?? activeEffect) !== activeEffect || draft.settings.size > 0;
  const saveState = () => {
    const effectDirty = lightingDirty(), coloursDirty = unsaved.has(dev.serial);
    const dirty = effectDirty || coloursDirty;
    const tip = t(effectDirty ? 'kb.unsavedLighting' : coloursDirty ? 'kb.unsaved' : 'light.save');
    return { dirty, tip, disabled: savingLight.has(dev.serial) || (!dirty && !canSaveColours) };
  };
  // effect and settings are drafts until saved; colours are on the keyboard at once but not yet in the colour profile
  const saveText = () => t(lightingDirty() ? 'kb.unsavedFx' : 'kb.unsavedColours', { name: p.Profile });
  const { dirty, disabled } = saveState();
  const saveBar = `<div class="kb-savebar" data-ksavebar role="region" aria-label="${esc(t('kb.unsavedTitle'))}" ${dirty ? '' : 'hidden'}>
      <span class="kb-sb-dot" aria-hidden="true"></span>
      <span class="kb-sb-text"><b>${t('kb.unsavedTitle')}</b><span data-ksavetext>${esc(saveText())}</span></span>
      <button type="button" class="btn" data-kdiscard ${lightingDirty() ? '' : 'hidden'}>${t('kb.discard')}</button>
      <button type="button" class="btn primary" data-ksave-now ${disabled ? 'disabled' : ''}>${DI.save}<span>${t('keys.save')}</span></button>
    </div>`;
  const under = `<div class="kb-under"><span class="hint">${t('kb.hintLight')}</span></div>`;
  mount(`kb-${dev.serial}-light`, studio ? `
    ${head(dev, viewSwitch + profMenu)}${clusterBanner(dev)}
    <div class="hero ks-kb"><div class="kb-host" data-kbhost style="width:100%"></div>${under}</div>
    <section class="ks-bottom" aria-label="${esc(t('nav.light'))}">
      <div class="ks-fx">
        <h2 class="ks-h">${t('light.effects')}</h2>
        <div class="ks-grid" role="radiogroup" aria-label="${esc(t('light.effect'))}">${effects.map(([v, l]) => `<button type="button" class="ks-tile" role="radio" aria-checked="${v === effect}" data-kfxtile="${esc(v)}" title="${esc(l)}">
          <span class="ks-ic">${fxIcon(v, hwFx ? d.RGBModes[v] : v)}</span><span class="ks-tl">${esc(l)}</span></button>`).join('')}</div>
      </div>
      <div class="ks-set">
        <h2 class="ks-h">${esc(fxLabel)}</h2>
        ${custom ? studioCustom : hwFx ? `<p class="kd-note">${t('kb.hwFxNote')}</p>` : `<div class="card ks-card" data-fxcard>${effectCard(effect, prof, { colorLevel: colorLevelOn(dev, d, effect) })}</div>`}
        ${extra.length ? `<div class="ks-extra">${extra.join('')}</div>` : ''}
      </div>
    </section>${saveBar}` : `
    ${head(dev, viewSwitch + profMenu)}${clusterBanner(dev)}
    <div class="hero"><div class="kb-host" data-kbhost style="width:100%"></div>${under}</div>
    <section class="kb-toolbar" aria-label="${esc(t('nav.light'))}">
      ${tbSec(DI.fx, t('light.effect'), fxMenu)}
      ${middle}
      ${extra.join('')}
    </section>${saveBar}`, `wide kb-page ${studio ? 'ks-page' : ''}`);
  const rerender = () => renderLight(dev, store.data[dev.serial], keyboardOf(store.data[dev.serial]));
  bindViewSwitch(rerender);
  const chooseEffect = (id) => {
    if (id === (draft.effect ?? activeEffect) || savingLight.has(dev.serial)) return;
    draft.effect = id === activeEffect ? null : id;
    trackDraft();
    rerender();
  };
  // studio: effects as tiles
  $$('[data-kfxtile]').forEach((b) => b.addEventListener('click', () => chooseEffect(b.dataset.kfxtile)));

  const host = $('[data-kbhost]');
  await mountKeyboard(host, dev, d, kb, {
    sel: selKeys, dim: custom && typeof deviceDim(dev, d, effect) === 'number' ? shownLevel(deviceDim(dev, d, effect)) : 1,
    onKey: (id, e) => {
      selAll = false;
      // a click on a selected key takes it out of the selection again; Ctrl / Shift add and remove single keys
      if (selKeys.has(id)) selKeys.delete(id);
      else if (e.ctrlKey || e.metaKey || e.shiftKey) selKeys.add(id);
      else { selKeys.clear(); selKeys.add(id); }
      rerender();
    }
  });
  if (!host.isConnected) return;
  // after a write the page is drawn again only if it is still shown (the reply may come after a click elsewhere)
  const here = () => location.hash === route;
  const after = async () => { await refreshDevice(dev.serial); rerenderNav(); if (here()) rerender(); };
  // pressing a real key selects it, like a click on the drawing
  onPhysicalKey(host, kb, (id) => { selAll = false; selKeys.clear(); selKeys.add(id); rerender(); });
  // effect menu: opens downwards and scrolls when the window is short; arrow keys move, Esc closes
  const fm = $('[data-kfxmenu]');
  if (fm) {
    const menu = fm.nextElementSibling, items = () => $$('[data-kfx]', menu);
    const outside = (e) => { if (!menu.contains(e.target) && !fm.contains(e.target)) close(); };
    const close = (focus) => { if (menu.hidden) return; menu.hidden = true; fm.setAttribute('aria-expanded', 'false'); document.removeEventListener('pointerdown', outside, true); if (focus) fm.focus(); };
    const open = () => {
      menu.hidden = false; fm.setAttribute('aria-expanded', 'true');
      menu.style.maxHeight = Math.max(180, window.innerHeight - fm.getBoundingClientRect().bottom - 18) + 'px';
      const cur = menu.querySelector('.active') || items()[0]; cur?.scrollIntoView({ block: 'nearest' }); cur?.focus();
      document.addEventListener('pointerdown', outside, true);   // the opening click is already past its pointerdown
    };
    fm.addEventListener('click', () => (menu.hidden ? open() : close()));
    fm.addEventListener('keydown', (e) => { if (e.key === 'ArrowDown' && menu.hidden) { e.preventDefault(); open(); } });
    menu.addEventListener('keydown', (e) => {
      const list = items(), i = list.indexOf(document.activeElement);
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); list[Math.min(list.length - 1, Math.max(0, i + (e.key === 'ArrowDown' ? 1 : -1)))]?.focus(); }
      else if (e.key === 'Home' || e.key === 'End') { e.preventDefault(); list[e.key === 'Home' ? 0 : list.length - 1]?.focus(); }
      else if (e.key === 'Escape' || e.key === 'Tab') close(e.key === 'Escape');
    });
    items().forEach((b) => b.addEventListener('click', () => {
      close(true);
      chooseEffect(b.dataset.kfx);
    }));
  }
  // colour profile menu (same pattern as the user profile menu in the header)
  const pm = $('[data-kpmenu]');
  if (pm) {
    const menu = pm.nextElementSibling;
    const close = () => { menu.hidden = true; pm.setAttribute('aria-expanded', 'false'); };
    pm.addEventListener('click', (e) => { e.stopPropagation(); menu.hidden = !menu.hidden; pm.setAttribute('aria-expanded', String(!menu.hidden)); if (!menu.hidden) document.addEventListener('click', close, { once: true }); });
    menu.addEventListener('click', () => close());
  }
  const writeColourProfile = async (write) => {
    if (profileWrites.has(dev.serial)) return;
    profileWrites.add(dev.serial);
    try {
      await write();
    } finally {
      profileWrites.delete(dev.serial);
    }
  };
  $$('[data-kprof]').forEach((b) => b.addEventListener('click', () => {
    if (b.dataset.kprof === p.Profile) return;
    writeColourProfile(async () => {
      if (await act(post('/api/keyboard/profile/change', { deviceId: dev.serial, keyboardProfileName: b.dataset.kprof }))) { unsaved.delete(dev.serial); await after(); }
    });
  }));
  const saveButton = $('[data-ksave-now]');
  const updateSaveButton = () => {
    const { dirty, disabled } = saveState();
    $('[data-ksavebar]').hidden = !dirty;
    $('[data-ksavetext]').textContent = saveText();
    $('[data-kdiscard]').hidden = !lightingDirty();
    saveButton.disabled = disabled;
  };
  // discard: the effect and its settings go back to what the keyboard runs (colours are on the keyboard already)
  $('[data-kdiscard]').addEventListener('click', () => {
    if (savingLight.has(dev.serial)) return;
    draft.effect = null; draft.settings.clear();
    trackDraft();
    rerender();
  });
  saveButton.addEventListener('click', async () => {
    if (profileWrites.has(dev.serial)) return;
    const pendingEffect = draft.effect;
    const saveColours = canSaveColours && (unsaved.has(dev.serial) || !lightingDirty());
    savingLight.add(dev.serial);
    profileWrites.add(dev.serial);
    updateSaveButton();
    try {
      // Store the effect settings before activating it so the first frame uses those settings.
      for (const [id, settings] of [...draft.settings]) {
        if (!await act(api.putColorProfile(settings.body))) return;
        if (draft.settings.get(id) === settings) draft.settings.delete(id);
      }
      if (pendingEffect && pendingEffect !== activeEffect && !await act(api.setColor(dev.serial, 0, pendingEffect))) return;
      draft.effect = null;
      if (saveColours && await act(post('/api/keyboard/profile/save', { deviceId: dev.serial, keyboardProfileName: '0', new: false }), t('kb.profileSaved'))) unsaved.delete(dev.serial);
    } finally {
      trackDraft();
      await refreshDevice(dev.serial);
      savingLight.delete(dev.serial);
      profileWrites.delete(dev.serial);
      rerenderNav();
      if (location.hash === route) rerender();
    }
  });
  $('[data-ksaveas]')?.addEventListener('click', () => writeColourProfile(async () => {
    const n = prompt(t('kb.newProfile')); if (!n || n.trim().length < 3) return;
    if (await act(put('/api/keyboard/profile/new', { deviceId: dev.serial, keyboardProfileName: n.trim(), new: true }), t('kb.profileSaved'))) await after();
  }));
  $('[data-kdel]')?.addEventListener('click', () => writeColourProfile(async () => {
    if (!confirm(t('dev.confirmDelete', { name: p.Profile }))) return;
    if (await act(del('/api/keyboard/profile/delete', { deviceId: dev.serial, keyboardProfileName: p.Profile }))) await after();
  }));
  let bt = null;
  $('[data-kbright]')?.addEventListener('input', (e) => { clearTimeout(bt); bt = setTimeout(() => act(api.setBrightness(dev.serial, +e.target.value)), 300); });
  $('[data-kblevel]')?.addEventListener('segchange', async (e) => { if (await act(post('/api/brightness', { deviceId: dev.serial, brightness: +e.detail }))) { await refreshDevice(dev.serial); if (here()) rerender(); } });
  $('[data-kauto]')?.addEventListener('change', async (e) => { if (!await act(post('/api/keyboard/autoBrightness', { deviceId: dev.serial, autoBrightness: e.target.checked ? 1 : 0 }))) e.target.checked = !e.target.checked; else await refreshDevice(dev.serial); });
  $('[data-ksync]')?.addEventListener('change', async (e) => { if (!await act(post('/api/keyboard/liveSync', { deviceId: dev.serial, mode: e.target.checked ? 1 : 0 }))) e.target.checked = !e.target.checked; else await refreshDevice(dev.serial); });
  if (custom) {
    // selection tools: the row of the last key, everything, nothing
    $$('[data-ksel]').forEach((b) => b.addEventListener('click', () => {
      const v = b.dataset.ksel;
      const wasAll = selAll;
      selAll = false;
      if (v === 'none') selKeys.clear();
      // a second click on "All" takes the selection away again
      else if (v === 'all') { selKeys.clear(); if (!wasAll) { selAll = true; keys.forEach(([id, k]) => { if (!k.noColor) selKeys.add(id); }); } }
      else if (v === 'row' && last !== undefined) {
        const row = rowsOf(kb).find(([, r]) => keysOf(r).some(([id]) => +id === last));
        const ids = row ? keysOf(row[1]).filter(([, k]) => !k.noColor && !k.onlyColor).map(([id]) => +id) : [];
        // the row is selected already: a second click takes it out again
        if (ids.length && ids.every((id) => selKeys.has(id))) ids.forEach((id) => selKeys.delete(id));
        else ids.forEach((id) => selKeys.add(id));
      }
      rerender();
    }));
    const paint = $('[data-kd-paint]');
    bindPaintCard(paint, async (color) => {
      if (!selKeys.size && !selAll && !onReceiver(d)) return toast(t('kb.pickFirst'), 'warn');
      // what the backend colours: one key (0, zone keyboards: its zone), the selection (3) or everything (2)
      const scope = onReceiver(d) || selAll ? 2 : zones || selKeys.size === 1 ? 0 : 3;
      const keyId = scope === 2 ? 1 : (last ?? 1);
      if (await act(api.keyboardColor(dev.serial, keyId, scope, [...selKeys], hexToRgb(color)))) { unsaved.add(dev.serial); await refreshDevice(dev.serial); if (here()) rerender(); }
    }, (color) => {
      // while the colour or its brightness changes, the chosen keys show it at once (sent on release / click, as before)
      if (!selKeys.size && !selAll && !onReceiver(d)) return;
      const root = $('[data-kbhost]')?.shadowRoot; if (!root) return;
      const every = selAll || onReceiver(d);
      $$('[data-key]', root).forEach((el) => {
        if (!every && !selKeys.has(+el.dataset.key)) return;
        if (!el.style.getPropertyValue('--kc') && every) return;   // a key without colour (no LED) stays as it is
        paintKey(root, el.dataset.key, color);
      });
    });
    // a click on a colour colours the selection; a double click (within ~¼ s) edits the colour instead
    const apply = () => $('[data-paint-apply]', paint)?.click();
    let timer = null;
    paint.addEventListener('click', (e) => {
      if (!e.target.closest('[data-cdot]') || e.target.closest('[data-cdel]')) return;
      clearTimeout(timer); timer = setTimeout(apply, 260);
    });
    paint.addEventListener('dblclick', () => clearTimeout(timer));
    paint.addEventListener('change', (e) => {
      if (e.target.matches('[data-cpicker]')) setTimeout(apply, 0);
      // the colour's brightness: on release it goes to the selection (without a selection it waits for the next colour)
      if (e.target.matches('[data-paint-bright]') && canPaint) apply();
    });
    // the stepless brightness slider: the key colours follow it at once (the value is sent to the device as before)
    $('[data-kbright]')?.addEventListener('input', (e) => {
      const root = $('[data-kbhost]')?.shadowRoot; if (!root) return;
      const f = shownLevel(+e.target.value / 100);
      rowsOf(kb).forEach(([, r]) => keysOf(r).forEach(([id, k]) => {
        if (k.noColor) return;
        const c = dimColor(keyColor(d, kb, k), f);
        paintKey(root, id, c ? rgbToHex(c) : null);
      }));
    });
  } else if (!hwFx) {
    // live preview: the backend effect computed per LED index (key colour = packetIndex / 3), like the hardware
    const ledOfKey = ledMapping(d, kb, keys);
    const ledCount = ledOfKey.n;
    // "Static" where the driver leaves the brightness alone (K100): it sends the colour as it is, without the colour's own brightness
    // stored in the profile (0.5 by default), so the preview takes it at full brightness as well
    const devBright = effect === 'static' && !stepsApply(dev, d, effect) ? 1 : deviceDim(dev, d, effect);
    const fxLoop = runEffect(host, '[data-key]', () => ({ id: effect, profile: prof }), (el, c) => paintKey(el.getRootNode(), el.dataset.key, c), {
      ledOf: (el) => { const i = ledOfKey(byId.get(+el.dataset.key)); return i === null ? null : { group: 'kb', index: i, n: ledCount }; },
      // the stepless slider is read on every frame, so the preview follows it while it moves
      deviceBrightness: () => { const f = $('[data-kbright]'); return f ? +f.value / 100 : devBright; }
    });
    $('[data-kbright]')?.addEventListener('input', () => fxLoop?.reset());
    bindEffectCard($('[data-fxcard]'), dev.serial, effect, prof, () => fxLoop?.reset(), (body) => {
      draft.settings.set(effect, { profile: prof, body });
      trackDraft();
      updateSaveButton();
    });
  }
}

/* ---------- key assignment ---------- */
const STRING_VALUE = new Set([2, 4, 8, 21, 23]);   // types whose value is sent as text (same as the classic UI)
const listCache = new Map();
async function valuesFor(serial, type) {
  const src = { 1: '/api/input/media', 3: '/api/input/keyboard', 9: '/api/input/mouse', 10: '/api/macro/', 2: '/api/devices/mouse', 4: '/api/devices/mouse', 8: '/api/devices/mouse',
    21: `/api/device/profiles/${encodeURIComponent(serial)}`, 23: '/api/application/manualProfiles' }[type];
  if (!src) return [];
  if (!listCache.has(src)) listCache.set(src, get(src).then((r) => r.data || {}).catch(() => ({})));
  const data = await listCache.get(src);
  if (type === 21) return (Array.isArray(data) ? data : Object.values(data)).map((v) => [v, v]);
  if (type === 23) return Object.entries(data).map(([i, v]) => [i, v.applicationName || i]);
  if (STRING_VALUE.has(type)) return Object.entries(data).map(([i, v]) => [i, typeof v === 'string' ? v : v.Name || i]);
  return Object.entries(data).filter(([i]) => i !== '0').sort((a, b) => a[0] - b[0]).map(([i, v]) => [i, v.Name || v.name || i]);
}
const currentValue = (k) => (STRING_VALUE.has(k.actionType) ? k.deviceId : String(k.actionCommand));

async function renderKeys(dev, d, kb) {
  const route = location.hash;
  const keys = allKeys(kb), byId = new Map(keys);
  const assignable = keys.filter(([, k]) => !k.onlyColor);
  if (assignKey !== null && (!byId.has(assignKey) || byId.get(assignKey).onlyColor)) assignKey = (assignable.find(([, k]) => /^g1$/i.test(k.keyName)) || assignable.find(([, k]) => /^esc$/i.test(k.keyName)) || assignable[0])?.[0] ?? null;
  const [types, mods] = await Promise.all([
    get(`/api/keyboard/assignmentsTypes/${encodeURIComponent(dev.serial)}`).then((r) => r.data || {}).catch(() => ({})),
    // modifier keys only where the driver has them (the classic "plain" assignment dialog has no modifier columns)
    modifierOptions(dev) ? get(`/api/keyboard/assignmentsModifiers/${encodeURIComponent(dev.serial)}`).then((r) => r.data || {}).catch(() => ({})) : Promise.resolve({})
  ]);
  if (location.hash !== route) return;   // the lists came after a click elsewhere
  const typeName = (id) => tName('at', types[id] ?? id);
  if (isStudioView()) return renderKeysStudio(dev, d, kb, { keys, byId, assignable, types, mods, typeName });
  const changedKeys = assignable.filter(([, k]) => k.default === false);
  // changed keys as chips under the toolbar: click selects the key, × gives it its standard function back
  const changedChips = await Promise.all(changedKeys.map(async ([id, k]) => {
    const vals = await valuesFor(dev.serial, k.actionType);
    const v = vals.find(([val]) => String(val) === String(currentValue(k)))?.[1];
    return `<span class="kb-chip ${id === assignKey ? 'sel' : ''}"><button type="button" class="kb-chip-main" data-edit="${id}"><b>${esc(keyText(k.keyName))}</b> → ${esc(typeName(k.actionType))}${v ? ` · ${esc(v)}` : ''}</button>
      <button type="button" class="kb-chip-x" data-chip-reset="${id}" aria-label="${esc(t('keys.reset'))}: ${esc(keyText(k.keyName))}" title="${esc(t('keys.reset'))}">×</button></span>`;
  }));
  const k = byId.get(assignKey) || {};
  const typeOpts = Object.keys(types).map(Number).sort((a, b) => a - b).map((id) => [id, typeName(id)]);
  const modOpts = Object.entries(mods).sort((a, b) => a[0] - b[0]).map(([i, n]) => [i, tName('at', n)]);
  // the classic "modifier" dialog (keep original + modifier) where the driver has it; the select only with real choices
  const withModifier = modifierOptions(dev);
  if (location.hash !== route) return;
  mount(`kb-${dev.serial}-keys`, `
    ${head(dev, viewSwitchHtml())}
    <div class="hero"><div class="kb-host" data-kbhost style="width:100%"></div><span class="hint">${t('keys.hint')}</span></div>
    <section class="kb-toolbar" aria-label="${esc(t('nav.keys'))}">
      <div class="kd-sec" role="group" aria-label="${esc(t('keys.key'))}"><div class="kd-row"><kbd class="kd-kbd">${esc(keyTitle(k.keyName) || '–')}</kbd></div></div>
      ${tbSec(DI.func, t('keys.function'), `<label class="kd-inline" title="${esc(t('keys.default'))}">${ui.toggle(k.default !== false, t('keys.default'), 'data-a-default')}<span>${t('keys.std')}</span></label>
        <span class="kd-assign" data-a-assign>${ui.select(typeOpts, k.actionType ?? 0, t('keys.action'), 'data-a-type')}<span data-a-val></span></span>`)}
      <div class="kd-sec kd-end" role="group" aria-label="${esc(t('keys.save'))}">
        <div class="kd-row">
        <details class="kd-adv"><summary class="btn kd-icon" aria-label="${esc(t('keys.advanced'))}" title="${esc(t('keys.advanced'))}">${DI.gear}</summary><div class="kd-pop">
          <div class="kd-pop-title">${t('keys.advanced')}</div>
          <div class="field-row">${t('keys.hold')} ${ui.toggle(!!k.actionHold, t('keys.hold'), 'data-a-hold')}</div>
          <div class="field-row">${t('keys.delay')} <span style="display:flex;gap:6px;align-items:center"><input type="number" class="num" min="0" max="10000" step="10" value="${+k.toggleDelay || 0}" data-a-delay style="width:70px"> ms</span></div>
          ${modOpts.length > 1 ? `<div class="field-row">${t('keys.modifier')} ${ui.select(modOpts, k.modifierKey ?? 0, t('keys.modifier'), 'data-a-mod')}</div>` : ''}
          ${withModifier ? `<div class="field-row">${t('keys.keepOriginal')} ${ui.toggle(!!k.retainOriginal, t('keys.keepOriginal'), 'data-a-orig')}</div>` : ''}
        </div></details>
        <button type="button" class="btn kd-icon" data-a-reset aria-label="${esc(t('keys.reset'))}" title="${esc(t('keys.reset'))}">${DI.reset}</button>
        <button type="button" class="btn primary kd-icon" data-a-save aria-label="${esc(t('keys.save'))}" title="${esc(t('keys.save'))}">${DI.save}</button>
        </div>
      </div>
    </section>
    ${changedChips.length ? `<div class="kb-chips" aria-label="${esc(t('keys.changed'))}"><span class="kd-chips-label">${t('keys.changed')}</span>${changedChips.join('')}</div>` : ''}`, 'wide kb-page');

  const rerender = () => renderKeys(dev, store.data[dev.serial], keyboardOf(store.data[dev.serial]));
  bindViewSwitch(rerender);
  onPhysicalKey($('[data-kbhost]'), kb, (id) => { assignKey = id; rerender(); });
  await mountKeyboard($('[data-kbhost]'), dev, d, kb, {
    sel: new Set(assignKey !== null ? [assignKey] : []), colors: false, changed: (id) => byId.get(id)?.default === false && !byId.get(id)?.onlyColor,
    onKey: (id) => { if (byId.get(id)?.onlyColor) return toast(t('keys.lightOnly'), 'warn'); assignKey = id === assignKey ? null : id; rerender(); }   // second click: no key
  });
  $$('[data-edit]').forEach((r) => r.addEventListener('click', () => { assignKey = +r.dataset.edit; rerender(); }));
  const typeSel = $('[data-a-type]'), valBox = $('[data-a-val]');
  const fillValues = async (type, cur) => {
    const vals = await valuesFor(dev.serial, type);
    valBox.innerHTML = vals.length ? ui.select(vals, cur ?? vals[0][0], t('keys.value'), 'data-a-value') : '';
  };
  await fillValues(+typeSel.value, currentValue(k));
  typeSel.addEventListener('change', () => fillValues(+typeSel.value));
  const send = async (reset, keyIndex = assignKey) => {
    const type = reset ? 0 : +typeSel.value, val = reset ? '0' : ($('[data-a-value]')?.value ?? '0');
    const body = {
      deviceId: dev.serial, keyIndex, enabled: reset ? true : $('[data-a-default]').checked,
      pressAndHold: reset ? false : $('[data-a-hold]').checked, keyAssignmentType: type,
      toggleDelay: reset ? 0 : (+$('[data-a-delay]').value || 0)
    };
    if (withModifier) { body.keyAssignmentOriginal = reset ? false : !!$('[data-a-orig]')?.checked; body.keyAssignmentModifier = reset ? 0 : +($('[data-a-mod]')?.value ?? 0); }
    if (STRING_VALUE.has(type)) body.keyAssignmentValueString = val; else body.keyAssignmentValue = +val || 0;
    if (await act(post('/api/keyboard/updateKeyAssignment', body), reset ? t('keys.resetDone') : t('keys.saved'))) { await refreshDevice(dev.serial); if (location.hash === route) rerender(); }
  };
  $('[data-a-save]').addEventListener('click', () => send(false));
  $('[data-a-reset]').addEventListener('click', () => send(true));
  $$('[data-chip-reset]').forEach((b) => b.addEventListener('click', () => send(true, +b.dataset.chipReset)));
  // with "standard" on the key keeps its own function: the assignment is shown greyed out (layout does not jump)
  const defT = $('[data-a-default]'), assignBox = $('[data-a-assign]');
  const syncDef = () => { assignBox.classList.toggle('is-off', defT.checked); assignBox.inert = defT.checked; };
  defT.addEventListener('change', syncDef); syncDef();
  // no key chosen (second click on the selected key): function, settings, reset and save wait for a key
  if (assignKey === null) {
    $$('.kb-toolbar .kd-sec').forEach((sec, i) => { if (i > 0) { sec.inert = true; sec.classList.add('is-off'); } });
  }
  // the advanced popover closes on a click outside
  const adv = $('.kd-adv');
  adv?.addEventListener('toggle', () => { if (adv.open) setTimeout(() => document.addEventListener('click', function off(e) { if (!adv.contains(e.target)) { adv.open = false; document.removeEventListener('click', off); } }), 0); });
}

/* ---------- key assignment, "Studio" view ---------- */
// categories of the assignment types (only those the driver offers are shown; unknown future types land in "more")
export const ASSIGN_CATS = [
  ['key', [3]], ['mouse', [9]], ['media', [1]], ['macro', [10]], ['text', [25]],
  ['func', [2, 4, 8, 13, 14, 15, 16, 17, 18]], ['profile', [21, 22, 23]], ['off', [0]]
];
export const CAT_ICON = {
  key: DI.key, mouse: '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><rect x="7" y="3.5" width="10" height="17" rx="5"/><path d="M12 3.5v6"/></svg>',
  media: '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5 6.5l8 5.5-8 5.5z"/><path d="M16 6.5v11M19.5 6.5v11"/></svg>',
  macro: '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M9 6.5h11M9 12h11M9 17.5h11"/><circle cx="4.8" cy="6.5" r=".9" fill="currentColor"/><circle cx="4.8" cy="12" r=".9" fill="currentColor"/><circle cx="4.8" cy="17.5" r=".9" fill="currentColor"/></svg>',
  text: '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5 7V5.5h14V7M12 5.5v13M9.5 18.5h5"/></svg>',
  func: '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="7.5"/><circle cx="12" cy="12" r="2.5"/><path d="M12 2.5v4M12 17.5v4M2.5 12h4M17.5 12h4"/></svg>',
  profile: DI.prof,
  off: '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><circle cx="12" cy="12" r="8"/><path d="M6.4 6.4l11.2 11.2"/></svg>',
  more: DI.func
};
// symbols for mouse buttons, media keys and the value-less functions (own line drawings, 24 grid)
const KA_SVG = (d) => `<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
const MOUSE_BODY = '<rect x="6.5" y="3.5" width="11" height="17" rx="5.5"/>';
export const KA_ICON = {
  'left-click': KA_SVG(`${MOUSE_BODY}<path d="M12 3.5v6.5H6.5V9A5.5 5.5 0 0 1 12 3.5z" fill="currentColor" stroke="none"/><path d="M12 3.5v6.5M6.5 10h11"/>`),
  'right-click': KA_SVG(`${MOUSE_BODY}<path d="M12 3.5v6.5h5.5V9A5.5 5.5 0 0 0 12 3.5z" fill="currentColor" stroke="none"/><path d="M12 3.5v6.5M6.5 10h11"/>`),
  'middle-click': KA_SVG(`${MOUSE_BODY}<path d="M6.5 10h11"/><rect x="10.8" y="5.5" width="2.4" height="4" rx="1.2" fill="currentColor" stroke="none"/>`),
  back: KA_SVG('<path d="M10 7l-5 5 5 5"/><path d="M5 12h14"/>'),
  forward: KA_SVG('<path d="M14 7l5 5-5 5"/><path d="M19 12H5"/>'),
  'volume-up': KA_SVG('<path d="M4 9.5v5h3.5l4.5 4v-13l-4.5 4z"/><path d="M16 12h5M18.5 9.5v5"/>'),
  'volume-down': KA_SVG('<path d="M4 9.5v5h3.5l4.5 4v-13l-4.5 4z"/><path d="M16 12h5"/>'),
  mute: KA_SVG('<path d="M4 9.5v5h3.5l4.5 4v-13l-4.5 4z"/><path d="M16 9.5l5 5M21 9.5l-5 5"/>'),
  stop: KA_SVG('<rect x="6.5" y="6.5" width="11" height="11" rx="1.5"/>'),
  previous: KA_SVG('<path d="M18 6.5v11l-8-5.5z"/><path d="M7 6.5v11"/>'),
  play: KA_SVG('<path d="M6 6v12l7.5-6z"/><path d="M16 6.5v11M19.5 6.5v11"/>'),
  next: KA_SVG('<path d="M6 6.5v11l8-5.5z"/><path d="M17 6.5v11"/>'),
  t0: KA_SVG('<circle cx="12" cy="12" r="8"/><path d="M6.4 6.4l11.2 11.2"/>'),
  t2: KA_SVG('<circle cx="12" cy="12" r="6.5"/><path d="M12 2.5v4M12 17.5v4M2.5 12h4M17.5 12h4"/><path d="M12 9.5v5M9.5 12h5"/>'),
  t4: KA_SVG('<circle cx="12" cy="12" r="6.5"/><path d="M12 2.5v4M12 17.5v4M2.5 12h4M17.5 12h4"/><path d="M9.5 12h5"/>'),
  t8: KA_SVG('<circle cx="12" cy="12" r="6.5"/><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none"/><path d="M12 2.5v4M12 17.5v4M2.5 12h4M17.5 12h4"/>'),
  t24: KA_SVG('<path d="M20 12a8 8 0 0 1-13.6 5.7M4 12a8 8 0 0 1 13.6-5.7"/><path d="M17.6 3v3.3h-3.3M6.4 21v-3.3h3.3"/><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none"/>'),
  t13: KA_SVG('<rect x="9" y="7" width="6" height="12" rx="3"/><path d="M12 10v2"/><path d="M9 4.5l3-2.5 3 2.5"/>'),
  t14: KA_SVG('<rect x="9" y="5" width="6" height="12" rx="3"/><path d="M12 8v2"/><path d="M9 19.5l3 2.5 3-2.5"/>'),
  t15: KA_SVG('<circle cx="10.5" cy="10.5" r="6"/><path d="M15 15l5 5M8 10.5h5M10.5 8v5"/>'),
  t16: KA_SVG('<circle cx="10.5" cy="10.5" r="6"/><path d="M15 15l5 5M8 10.5h5"/>'),
  t17: KA_SVG('<circle cx="12" cy="12" r="3.5"/><path d="M12 3v2.5M12 18.5V21M3 12h2.5M18.5 12H21M5.6 5.6l1.8 1.8M16.6 16.6l1.8 1.8M5.6 18.4l1.8-1.8M16.6 7.4l1.8-1.8"/>'),
  t18: KA_SVG('<circle cx="12" cy="12" r="3.5"/><path d="M12 5v1.2M12 17.8V19M5 12h1.2M17.8 12H19M7 7l.8.8M16.2 16.2l.8.8M7 17l.8-.8M16.2 7.8l.8-.8"/>'),
  t22: KA_SVG('<path d="M12 3.5l8.5 4.6L12 12.7 3.5 8.1z"/><path d="M3.5 12.2l8.5 4.6 8.5-4.6"/><path d="M16 18.5h5M18.5 16l2.5 2.5-2.5 2.5"/>')
};
export const inKey = (n) => String(n).replace(/^\(Mouse\)\s*/, '').trim().toLowerCase().replace(/[\s_]+/g, '-');
export const inLabel = (n) => tName('in', String(n).replace(/^\(Mouse\)\s*/, ''));
// the value's name of an assignment as shown to the user (mouse buttons and media keys translated)
export const valueLabel = (type, n) => (type === 1 || type === 9 ? inLabel(n) : n);

let assignCat = null;     // studio: open category
let capQuery = '';        // studio: search in the key list
// key names of the backend (src/inputmanager) -> short text on a key cap; grouped by purpose
export function capOf(name) {
  const n = String(name);
  let m;
  if ((m = /^Number (\d)$/.exec(n))) return m[1];
  if ((m = /^Numpad (\d)$/.exec(n))) return `Num ${m[1]}`;
  if ((m = /\(([^)]+)\)$/.exec(n)) && !/^\(/.test(n)) return /^Numpad/.test(n) ? `Num ${m[1]}` : m[1];
  if ((m = /^Left Square (\S+)/.exec(n))) return '[';
  if ((m = /^Right Square (\S+)/.exec(n))) return ']';
  const arrows = { Up: '↑', Down: '↓', Left: '←', Right: '→' };
  if (arrows[n]) return arrows[n];
  return n.replace(/^Numpad Enter$/, 'Num Enter').replace(/^Left /, 'L ').replace(/^Right /, 'R ').replace('Windows Key', 'Win').replace('Capslock', 'Caps');
}
// order inside a group: letters A–Z, digits, signs; F1–F24 by number, then the rest by name
export function capOrder(a, b) {
  const rank = (n) => (/^[A-Z]$/.test(n) ? 0 : /^Number \d$/.test(n) ? 1 : /^F\d{1,2}$/.test(n) ? 2 : /^Numpad \d$/.test(n) ? 3 : 4);
  const num = (n) => +(/\d+/.exec(n) || [0])[0];
  return rank(a[1]) - rank(b[1]) || (rank(a[1]) === 1 ? (num(a[1]) || 10) - (num(b[1]) || 10) : rank(a[1]) === 2 || rank(a[1]) === 3 ? num(a[1]) - num(b[1]) : rank(a[1]) === 0 ? a[1].localeCompare(b[1]) : 0);
}
export function capGroup(name) {
  if (/^\((Mouse|Controller)\)/.test(name)) return null;
  if (/^[A-Z]$|^Number \d$|\((.|\\)\)$|Square/.test(name) && !/^Numpad/.test(name)) return 'basic';
  if (/^Numpad/.test(name)) return 'numpad';
  if (/^F\d{1,2}$|^(Up|Down|Left|Right|Home|End|Pg Up|Pg Dn|Insert|Delete|PrtSc|Pause|Menu)$|Brightness/.test(name)) return 'func';
  return 'system';
}

// modifier and "keep original" options: where the driver has them, except keyboards whose driver stores them but never
// uses them (their classic page has the plain assignment dialog)
const NO_MODIFIER = new Set(['galleon100sd.html', 'k57rgbW.html']);
const modifierOptions = (dev) => has(dev, 'ProcessGetKeyAssignmentModifiers') && !NO_MODIFIER.has((store.data[dev.serial] || {}).Template || dev.template);

async function renderKeysStudio(dev, d, kb, { byId, assignable, types, mods, typeName }) {
  const k = byId.get(assignKey) || null;
  const has_ = (m) => has(dev, m);
  const withModifier = modifierOptions(dev);
  const typeIds = Object.keys(types).map(Number);
  const cats = ASSIGN_CATS.map(([id, ts]) => [id, ts.filter((x) => typeIds.includes(x))]).filter(([, ts]) => ts.length);
  const known = new Set(ASSIGN_CATS.flatMap(([, ts]) => ts));
  const more = typeIds.filter((x) => !known.has(x));
  if (more.length) cats.push(['more', more]);
  const catOf = (type) => cats.find(([, ts]) => ts.includes(type))?.[0];
  // open the category of the key's current function, else the keyboard keys
  if (!assignCat || !cats.some(([c]) => c === assignCat)) assignCat = (k && k.default === false && catOf(k.actionType)) || cats[0]?.[0];
  const cur = k && k.default === false ? { type: k.actionType, value: String(currentValue(k)) } : null;
  const isCur = (type, value = '0') => cur && cur.type === type && String(cur.value) === String(value);
  const btn = (type, value, label, icon = '') => `<button type="button" class="ka-btn" data-ka-type="${type}" data-ka-val="${esc(value)}" aria-pressed="${!!isCur(type, value)}">${icon}<span>${esc(label)}</span></button>`;

  // the right side: what the open category offers
  const ts = cats.find(([c]) => c === assignCat)?.[1] || [];
  let pane = '';
  if (assignCat === 'key') {
    const vals = await valuesFor(dev.serial, 3);
    const groups = { basic: [], func: [], system: [], numpad: [] };
    vals.forEach(([v, n]) => { const g = capGroup(n); if (g) groups[g].push([v, n]); });
    Object.values(groups).forEach((l) => l.sort(capOrder));
    pane = `<div class="ka-search"><input class="set-in" type="search" placeholder="${esc(t('ka.search'))}" aria-label="${esc(t('ka.search'))}" value="${esc(capQuery)}" data-ka-q></div>
      ${Object.entries(groups).filter(([, l]) => l.length).map(([g, l]) => `<details class="ka-group" open><summary>${t(`ka.g.${g}`)}</summary>
        <div class="ka-caps">${l.map(([v, n]) => `<button type="button" class="ka-cap" data-ka-type="3" data-ka-val="${esc(v)}" data-name="${esc(n.toLowerCase())}" title="${esc(n)}" aria-pressed="${!!isCur(3, v)}">${esc(capOf(n))}</button>`).join('')}</div></details>`).join('')}
      <p class="set-note" data-ka-none hidden>${t('ka.none')}</p>`;
  } else if (assignCat === 'mouse' || assignCat === 'media') {
    const type = assignCat === 'mouse' ? 9 : 1;
    const vals = await valuesFor(dev.serial, type);
    pane = `<div class="ka-btns grid">${vals.map(([v, n]) => btn(type, v, inLabel(n), KA_ICON[inKey(n)] || '')).join('')}</div>`;
  } else if (assignCat === 'macro') {
    const vals = await valuesFor(dev.serial, 10);
    pane = vals.length ? `<div class="ka-btns grid">${vals.map(([v, n]) => btn(10, v, n, CAT_ICON.macro)).join('')}</div><p class="ka-link"><a href="#/macros">${t('ka.editMacros')}</a></p>`
      : `<p class="set-note">${t('ka.noMacros')} <a href="#/macros/new">${t('ka.newMacro')}</a></p>`;
  } else {
    // functions without a value (DPI, sniper, scroll, zoom, brightness, next profile, no function) and the profile lists
    const parts = [];
    for (const type of ts) {
      const vals = await valuesFor(dev.serial, type);
      if (vals.length) parts.push(`<div class="ka-sub"><span class="ka-subl">${esc(typeName(type))}</span><div class="ka-btns">${vals.map(([v, n]) => btn(type, v, n)).join('')}</div></div>`);
      else parts.push(btn(type, '0', type === 0 ? t('ka.noFunction') : typeName(type), KA_ICON[`t${type}`] || ''));
    }
    pane = `<div class="ka-btns grid">${parts.filter((x) => x.startsWith('<button')).join('')}</div>${parts.filter((x) => !x.startsWith('<button')).join('')}`;
  }
  // what the chosen key does now
  const curText = !k ? t('ka.pickKey') : k.default !== false ? t('ka.standard')
    : await (async () => { const v = (await valuesFor(dev.serial, k.actionType)).find(([x]) => String(x) === String(currentValue(k)))?.[1]; return `${typeName(k.actionType)}${v ? ` · ${valueLabel(k.actionType, v)}` : ''}`; })();
  const changed = await Promise.all(assignable.filter(([, x]) => x.default === false).map(async ([id, x]) => {
    const v = (await valuesFor(dev.serial, x.actionType)).find(([val]) => String(val) === String(currentValue(x)))?.[1];
    return `<span class="kb-chip ${id === assignKey ? 'sel' : ''}"><button type="button" class="kb-chip-main" data-edit="${id}"><b>${esc(keyText(x.keyName))}</b> → ${esc(typeName(x.actionType))}${v ? ` · ${esc(valueLabel(x.actionType, v))}` : ''}</button>
      <button type="button" class="kb-chip-x" data-chip-reset="${id}" aria-label="${esc(t('keys.reset'))}: ${esc(keyText(x.keyName))}" title="${esc(t('keys.reset'))}">×</button></span>`;
  }));
  const modOpts = Object.entries(mods).sort((a, b) => a[0] - b[0]).map(([i, n]) => [i, tName('at', n)]);

  mount(`kb-${dev.serial}-keys`, `
    ${head(dev, viewSwitchHtml())}
    <div class="hero ks-kb"><div class="kb-host" data-kbhost style="width:100%"></div><div class="kb-under"><span class="hint">${t('keys.hint')}</span></div>
      ${changed.length ? `<div class="kb-chips" aria-label="${esc(t('keys.changed'))}"><span class="kd-chips-label">${t('keys.changed')}</span>${changed.join('')}</div>` : ''}</div>
    <section class="ks-bottom ka-bottom" aria-label="${esc(t('nav.keys'))}">
      <div class="ka-head">
        <kbd class="ka-key">${esc(k ? keyTitle(k.keyName) : '–')}</kbd><span class="ka-now">${esc(curText)}</span>
        <span class="grow"></span>
        ${k ? `<span class="ka-opts">` : ''}
        ${k ? `<label class="ka-opt" title="${esc(t('keys.hold'))}">${ui.toggle(!!k.actionHold, t('keys.hold'), 'data-ka-hold')}<span>${t('keys.hold')}</span></label>
        <label class="ka-opt">${t('keys.delay')} <input type="number" class="set-in ka-num" min="0" max="10000" step="10" value="${+k.toggleDelay || 0}" data-ka-delay aria-label="${esc(t('keys.delay'))}"> ms</label>
        ${modOpts.length > 1 ? `<label class="ka-opt">${t('keys.modifier')} ${ui.select(modOpts, k.modifierKey ?? 0, t('keys.modifier'), 'data-ka-mod')}</label>` : ''}
        ${withModifier ? `<label class="ka-opt">${ui.toggle(!!k.retainOriginal, t('keys.keepOriginal'), 'data-ka-orig')}<span>${t('keys.keepOriginal')}</span></label>` : ''}
        ${k.default === false ? `<button type="button" class="ka-reset" data-ka-reset>${DI.reset}<span>${t('ka.toStandard')}</span></button>` : ''}</span>` : ''}
      </div>
      <nav class="ka-cats" aria-label="${esc(t('ka.cats'))}">${cats.map(([c]) => `<button type="button" class="ka-cat" data-ka-cat="${c}" aria-current="${c === assignCat}">${CAT_ICON[c] || ''}<span>${t(`ka.cat.${c}`)}</span></button>`).join('')}</nav>
      <div class="ka-pane ${k ? '' : 'is-off'}" ${k ? '' : 'inert'}>
        <div class="ka-ph"><h3>${t(`ka.cat.${assignCat}`)}</h3><p>${esc(t(`ka.hint.${assignCat}`, { key: k ? keyTitle(k.keyName) : '–' }))}</p></div>
        ${pane}</div>
    </section>`, 'wide kb-page ks-page');

  const again = () => renderKeys(dev, store.data[dev.serial], keyboardOf(store.data[dev.serial]));
  bindViewSwitch(again);
  onPhysicalKey($('[data-kbhost]'), kb, (id) => { assignKey = id; assignCat = null; again(); });
  await mountKeyboard($('[data-kbhost]'), dev, d, kb, {
    sel: new Set(assignKey !== null ? [assignKey] : []), colors: false, changed: (id) => byId.get(id)?.default === false && !byId.get(id)?.onlyColor,
    onKey: (id) => { if (byId.get(id)?.onlyColor) return toast(t('keys.lightOnly'), 'warn'); assignKey = id === assignKey ? null : id; assignCat = null; again(); }
  });
  $$('[data-edit]').forEach((r) => r.addEventListener('click', () => { assignKey = +r.dataset.edit; assignCat = null; again(); }));
  $$('[data-ka-cat]').forEach((b) => b.addEventListener('click', () => { assignCat = b.dataset.kaCat; again(); }));
  // a click on a key cap / button assigns at once (same request as the compact view)
  const send = async (type, val, keyIndex = assignKey, reset = false) => {
    const body = {
      deviceId: dev.serial, keyIndex, enabled: reset,
      pressAndHold: reset ? false : !!$('[data-ka-hold]')?.checked, keyAssignmentType: reset ? 0 : type,
      toggleDelay: reset ? 0 : (+$('[data-ka-delay]')?.value || 0)
    };
    if (withModifier) { body.keyAssignmentOriginal = reset ? false : !!$('[data-ka-orig]')?.checked; body.keyAssignmentModifier = reset ? 0 : +($('[data-ka-mod]')?.value ?? 0); }
    if (STRING_VALUE.has(type) && !reset) body.keyAssignmentValueString = String(val); else body.keyAssignmentValue = reset ? 0 : +val || 0;
    if (await act(post('/api/keyboard/updateKeyAssignment', body), reset ? t('keys.resetDone') : t('keys.saved'))) { await refreshDevice(dev.serial); again(); }
  };
  $('.ka-pane')?.addEventListener('click', (e) => { const b = e.target.closest('[data-ka-type]'); if (b && k) send(+b.dataset.kaType, b.dataset.kaVal); });
  $('[data-ka-reset]')?.addEventListener('click', () => send(0, 0, assignKey, true));
  $$('[data-chip-reset]').forEach((b) => b.addEventListener('click', () => send(0, 0, +b.dataset.chipReset, true)));
  // options of the current assignment are saved with it (they belong to the same request)
  $$('[data-ka-hold], [data-ka-delay], [data-ka-mod], [data-ka-orig]').forEach((x) => x.addEventListener('change', () => { if (k && k.default === false) send(k.actionType, currentValue(k)); }));
  // search in the key caps: groups without a match fold away
  const q = $('[data-ka-q]');
  const filter = () => {
    capQuery = q.value.trim().toLowerCase(); let n = 0;
    $$('.ka-cap').forEach((c) => { const on = !capQuery || c.dataset.name.includes(capQuery) || c.textContent.toLowerCase().includes(capQuery); c.hidden = !on; n += on; });
    $$('.ka-group').forEach((g) => { g.hidden = ![...g.querySelectorAll('.ka-cap')].some((c) => !c.hidden); });
    $('[data-ka-none]').hidden = n > 0;
  };
  if (q) { q.addEventListener('input', filter); if (capQuery) filter(); }
}

/* ---------- control dial ---------- */
// The dial of the K100 drawing (static/ui/img/k100.svg, group "Bedienelemente", moved onto the knob centre):
// edge, the light ring and the knob swirl in the active function's colour.
// Colours picked in the list are drafts until the floppy saves them.
const dialDraft = new Map();   // serial -> { functionId: '#rrggbb' } not saved yet
// each arm is one smooth band along a spiral that widens outwards (a filled outline, so it can taper),
// edges drawn as Catmull-Rom curves: no corners, no steps
function dialSwirl(n = 6) {
  const S = 28;   // samples along an arm
  const f = (v) => v.toFixed(2);
  const smooth = (pts) => pts.slice(0, -1).map((p, i) => {
    const p0 = pts[Math.max(0, i - 1)], p1 = pts[i + 1], p2 = pts[Math.min(pts.length - 1, i + 2)];
    const c1 = [p[0] + (p1[0] - p0[0]) / 6, p[1] + (p1[1] - p0[1]) / 6], c2 = [p1[0] - (p2[0] - p[0]) / 6, p1[1] - (p2[1] - p[1]) / 6];
    return `C${f(c1[0])} ${f(c1[1])} ${f(c2[0])} ${f(c2[1])} ${f(p1[0])} ${f(p1[1])}`;
  }).join('');
  return Array.from({ length: n }, (_, i) => {
    const a0 = (i / n) * Math.PI * 2;
    const at = (t) => { const r = 4.5 + 19.5 * t, a = a0 + t * 2.1; return [r * Math.cos(a), r * Math.sin(a)]; };
    const left = [], right = [];
    for (let k = 0; k <= S; k++) {
      const t = k / S, [x, y] = at(t), [x0, y0] = at(Math.max(0, t - 0.01)), [x1, y1] = at(Math.min(1, t + 0.01));
      const len = Math.hypot(x1 - x0, y1 - y0) || 1, nx = -(y1 - y0) / len, ny = (x1 - x0) / len;
      const w = 0.25 + 1.05 * Math.sin((t * Math.PI) / 2);   // half width: fine at the centre, fuller outside
      left.push([x + nx * w, y + ny * w]); right.push([x - nx * w, y - ny * w]);
    }
    const end = left.length - 1, wEnd = Math.hypot(left[end][0] - right[end][0], left[end][1] - right[end][1]) / 2;
    const r = right.reverse();
    return `<path class="dial-arm" d="M${f(left[0][0])} ${f(left[0][1])}${smooth(left)}A${f(wEnd)} ${f(wEnd)} 0 0 0 ${f(r[0][0])} ${f(r[0][1])}${smooth(r)}Z"/>`;
  }).join('');
}
async function renderDial(dev, d) {
  const p = d.DeviceProfile || {};
  const opts = Object.entries(d.ControlDialOptions || {}).sort((a, b) => a[0] - b[0]);
  const colorList = has(dev, 'ProcessGetKeyboardControlDialColors') && !onReceiver(d)
    ? await get(`/api/keyboard/dial/getColors/${encodeURIComponent(dev.serial)}`).then((r) => (r.status === 1 && Array.isArray(r.data) ? r.data : [])).catch(() => []) : [];
  const draft = dialDraft.get(dev.serial) || {};
  const saved = (id) => { const c = colorList.find((x) => String(x.Id) === String(id)); return c ? rgbToHex(c.Color) : null; };
  // read the draft live: `draft` above is the object of the moment the page was drawn; the first colour picked afterwards creates a new one (dialDraft.set)
  // and the save button has to send that
  const colorOf = (id) => (dialDraft.get(dev.serial) || draft)[id] || saved(id);
  const cur = String(p.ControlDial ?? opts[0]?.[0]);
  const curName = tName('dial', d.ControlDialOptions?.[cur] || '');
  const dirty = Object.keys(draft).length > 0;
  const ringC = colorOf(cur);
  mount(`kb-${dev.serial}-dial`, `
    ${head(dev)}
    <div class="hero dial-hero">
      <svg class="dial-art ${ringC ? '' : 'nocolor'}" data-ring style="--kc:${ringC || 'transparent'}" viewBox="-76 -76 152 152" role="img" aria-label="${esc(t('nav.dial'))}: ${esc(curName)}">
        <circle class="dial-line" r="72.8"/><circle class="dial-line" r="63"/>
        <g class="dial-ring"><circle r="58.5"/><circle r="38"/></g>
        <circle class="dial-line" r="27.3"/>
        <g class="dial-swirl">${dialSwirl()}</g>
      </svg>
      <div class="dial-cur">${esc(curName)}</div>
    </div>
    <section class="dial-list">
      <div class="dial-head"><h2 class="section-title">${t('dial.title')}</h2>
        ${colorList.length ? `<button type="button" class="dial-save ${dirty ? 'dirty' : ''}" data-dsave aria-label="${esc(dirty ? t('kb.unsaved') : t('kb.saveColours'))}" title="${esc(dirty ? t('kb.unsaved') : t('kb.saveColours'))}">${DI.save}</button>` : ''}</div>
      <div class="rows" role="radiogroup" aria-label="${esc(t('dial.title'))}">${opts.map(([id, n]) => {
        const c = colorOf(id), name = tName('dial', n);
        const dot = c
          ? `<label class="dial-dot" style="background:${c}" title="${esc(t('dial.pickColor'))}: ${esc(name)}"><input type="color" value="${c}" data-dcol="${id}" aria-label="${esc(t('dial.pickColor'))}: ${esc(name)}"></label>`
          : '<span class="dial-dot none" aria-hidden="true"></span>';
        return `<div class="lrow ${id === cur ? 'sel' : ''}" data-dial="${id}" role="radio" aria-checked="${id === cur}" tabindex="${id === cur ? 0 : -1}">
          ${dot}<span class="name">${esc(name)}</span><span class="end">${id === cur ? t('dial.active') : ''}</span></div>`;
      }).join('')}</div>
    </section>`);
  const rerender = async () => { await refreshDevice(dev.serial); rerenderNav(); renderDial(dev, store.data[dev.serial]); };
  const choose = async (r) => {
    if (r.dataset.dial === cur) return;
    if (await act(post('/api/keyboard/dial', { deviceId: dev.serial, keyboardControlDial: +r.dataset.dial }))) await rerender();
  };
  const rows = $$('[data-dial]');
  rows.forEach((r, i) => {
    r.addEventListener('click', (e) => { if (!e.target.closest('.dial-dot')) choose(r); });
    r.addEventListener('keydown', (e) => {
      if (e.target !== r) return;
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); choose(r); }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); rows[(i + (e.key === 'ArrowDown' ? 1 : rows.length - 1)) % rows.length].focus(); }
    });
  });
  // a colour picked at a function's dot: dot, swirl arm and (for the active function) ring follow at once
  const save = $('[data-dsave]');
  $$('[data-dcol]').forEach((inp) => inp.addEventListener('input', () => {
    const id = inp.dataset.dcol, hex = inp.value;
    inp.parentElement.style.background = hex;
    if (id === cur) $('[data-ring]').style.setProperty('--kc', hex);
    const dr = dialDraft.get(dev.serial) || {};
    if (hex === saved(id)) delete dr[id]; else dr[id] = hex;
    if (Object.keys(dr).length) dialDraft.set(dev.serial, dr); else dialDraft.delete(dev.serial);
    const on = dialDraft.has(dev.serial), tip = on ? t('kb.unsaved') : t('kb.saveColours');
    save?.classList.toggle('dirty', on); save?.setAttribute('title', tip); save?.setAttribute('aria-label', tip);
  }));
  save?.addEventListener('click', async () => {
    const colorZones = {};
    colorList.forEach((c) => { const rgb = hexToRgb(colorOf(c.Id)); colorZones[c.Id] = { red: rgb.red, green: rgb.green, blue: rgb.blue }; });
    if (await act(post('/api/keyboard/dial/setColors', { deviceId: dev.serial, colorZones }), t('dial.saved'))) { dialDraft.delete(dev.serial); await rerender(); }
  });
}

/* ---------- performance ---------- */
async function renderPerf(dev, d) {
  const p = d.DeviceProfile || {};
  const [perf, flash, flashKeys] = await Promise.all([
    has(dev, 'ProcessGetKeyboardPerformance') ? get(`/api/keyboard/getPerformance/${encodeURIComponent(dev.serial)}`).then((r) => (r.status === 1 && Array.isArray(r.data) ? r.data : [])).catch(() => []) : [],
    has(dev, 'ProcessSetKeyboardFlashTap') ? get(`/api/keyboard/getFlashTap/${encodeURIComponent(dev.serial)}`).then((r) => (r.status === 1 ? r.data : null)).catch(() => null) : null,
    has(dev, 'ProcessSetKeyboardFlashTap') ? post('/api/keyboard/getKeys/', { deviceId: dev.serial }).then((r) => (r.status === 1 ? r.data || {} : {})).catch(() => ({})) : {}
  ]);
  // Flash Tap: two keys of which the last / first pressed wins; preselected by name, as the classic page does
  const fkOpts = Object.entries(flashKeys).sort((a, b) => a[0] - b[0]).map(([i, n]) => [i, keyText(n) || n]);
  const fkSel = (slot) => { const name = flash?.keys?.[slot]?.Name; const hit = Object.entries(flashKeys).find(([, n]) => n === name); return hit ? hit[0] : fkOpts[slot]?.[0]; };
  // polling rate only on the cable (wireless keyboards on the receiver have none), as the classic page
  const polling = !has(dev, 'UpdatePollingRate') || onReceiver(d) ? [] : Object.entries(d.PollingRates || {}).sort((a, b) => a[0] - b[0]).map(([k, v]) => [k, /^not set$/i.test(v) ? t('perf.notSet') : v.split(' / ')[0]]);
  const debounce = !has(dev, 'UpdateDebounceTime') ? [] : Object.entries(d.DebounceTimes || {}).sort((a, b) => a[0] - b[0]).map(([k, v]) => [k, v.replace(/(\d)\s*ms$/, '$1 ms')]);
  const perfLabel = (o) => { const n = tName('perf', o.internal); return n === o.internal ? o.name : n; };
  const flashModes = Object.entries(flash?.modes || d.FlashTapModes || {}).sort((a, b) => a[0] - b[0]).map(([k, v]) => [k, tName('flash', v)]);
  mount(`kb-${dev.serial}-perf`, `
    ${head(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      ${polling.length || debounce.length ? `<h2 class="section-title">${t('perf.response')}</h2>
      <div class="set-list">
        ${polling.length ? ui.set(t('perf.polling'), ui.select(polling, p.PollingRate, t('perf.polling'), 'data-poll')) : ''}
        ${debounce.length ? ui.set(t('perf.debounce'), ui.select(debounce, p.DebounceTime, t('perf.debounce'), 'data-debounce'), t('perf.debounceHint')) : ''}
      </div>` : ''}
      ${flash ? `<h2 class="section-title" style="margin-top:22px">${t('perf.flashTap')}</h2>
      <div class="set-list" data-flash>
        ${ui.set(t('perf.flashTap'), ui.toggle(+flash.active === 1, t('perf.flashTap'), 'data-ft-on'), t('perf.flashTapHint'))}
        ${flashModes.length ? ui.set(t('perf.flashMode'), ui.select(flashModes, String(flash.mode ?? 0), t('perf.flashMode'), 'data-ft-mode')) : ''}
        ${ui.set(t('perf.flashKey1'), ui.select(fkOpts, fkSel(0), t('perf.flashKey1'), 'data-ft-k0'))}
        ${ui.set(t('perf.flashKey2'), ui.select(fkOpts, fkSel(1), t('perf.flashKey2'), 'data-ft-k1'))}
        ${ui.set(t('perf.flashColor'), ui.color(rgbToHex(flash.color), t('perf.flashColor'), '', 'data-ft-color'))}
      </div>
      <div class="actions" style="padding:12px 2px 0"><button type="button" class="btn primary" data-ft-save>${t('adv.save')}</button></div>` : ''}
      ${perf.length ? `<h2 class="section-title" style="margin-top:22px">${t('perf.game')}</h2>
      <div class="set-list">${perf.map((o) => ui.set(esc(perfLabel(o)), ui.toggle(o.value === true, perfLabel(o), `data-perf="${esc(o.internal)}"`))).join('')}</div>` : ''}
    </section>`);
  const after = async () => { await refreshDevice(dev.serial); };
  $('[data-poll]')?.addEventListener('change', async (e) => { if (await act(post('/api/keyboard/pollingRate', { deviceId: dev.serial, pollingRate: +e.target.value }))) await after(); });
  $('[data-debounce]')?.addEventListener('change', async (e) => { if (await act(post('/api/keyboard/debounceTime', { deviceId: dev.serial, debounceTime: +e.target.value }))) await after(); });
  $('[data-ft-color]')?.addEventListener('input', (e) => { e.target.parentElement.style.background = e.target.value; });
  $('[data-ft-save]')?.addEventListener('click', async () => {
    const body = { deviceId: dev.serial, flashTapActive: $('[data-ft-on]').checked ? 1 : 0, flashTapKeys: [+$('[data-ft-k0]').value, +$('[data-ft-k1]').value],
      flashTapMode: +($('[data-ft-mode]')?.value ?? flash.mode ?? 0), flashTapColor: hexToRgb($('[data-ft-color]').value) };
    if (await act(post('/api/keyboard/setFlashTap', body))) await after();
  });
  $$('[data-perf]').forEach((tg) => tg.addEventListener('change', async () => {
    const body = { deviceId: dev.serial };
    $$('[data-perf]').forEach((x) => { body[x.dataset.perf] = x.checked; });
    if (await act(post('/api/keyboard/setPerformance', body))) await after();
  }));
}

/* ---------- actuation point (Hall-effect keyboards: K70 MAX, K70 PRO TKL, Clipper, Vanguard 96 PRO ...) ---------- */
// values 1–40 = 0.1–4.0 mm, read from the key data and saved with POST /api/keyboard/updateActuation as the classic dialog
let actKey = null;
const canActuate = (k) => !!k && !k.noActuation && !(k.onlyColor && !k.modifier);
async function renderActuation(dev, d, kb) {
  const route = location.hash;
  const keys = allKeys(kb), byId = new Map(keys);
  if (!canActuate(byId.get(actKey))) actKey = (keys.find(([, k]) => /^w$/i.test((k.keyName || '').trim()) && canActuate(k)) || keys.find(([, k]) => canActuate(k)))?.[0] ?? null;
  const k = byId.get(actKey) || {};
  const mm = (v) => `${((+v || 0) / 10).toLocaleString(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} mm`;
  const slider = (attr, v, label) => `<span class="slider-wrap"><input type="range" min="1" max="40" step="1" value="${Math.min(40, Math.max(1, +v || 1))}" ${attr} aria-label="${esc(label)}"><output data-manual="1">${mm(v || 1)}</output></span>`;
  mount(`kb-${dev.serial}-act`, `
    ${head(dev)}
    <div class="hero"><div class="kb-host" data-kbhost style="width:100%"></div><span class="hint">${t('act.hint')}</span></div>
    ${((html) => `<section style="grid-column:1/-1;max-width:560px;width:100%;margin:0 auto"><div class="card">${html}</div></section>`)(actKey === null ? `<p class="small">${t('act.none')}</p>` : `
      <h3>${esc(t('kb.keyTitle', { name: keyTitle(k.keyName) }))}</h3>
      <div class="field-row">${t('act.point')} ${slider('data-ac-point', k.actuationPoint, t('act.point'))}</div>
      <div class="field-row">${t('act.resetOn')} ${ui.toggle(!!k.enableActuationPointReset, t('act.resetOn'), 'data-ac-reset-on')}</div>
      <div class="field-row">${t('act.reset')} ${slider('data-ac-reset', k.actuationResetPoint, t('act.reset'))}</div>
      <div class="field-row">${t('act.secondOn')} ${ui.toggle(!!k.enableSecondaryActuationPoint, t('act.secondOn'), 'data-ac-sec-on')}</div>
      <div data-ac-sec-box style="display:grid;gap:10px" ${k.enableSecondaryActuationPoint ? '' : 'hidden'}>
        <div class="field-row">${t('act.second')} ${slider('data-ac-sec', k.secondaryActuationPoint, t('act.second'))}</div>
        <div class="field-row">${t('act.secondReset')} ${slider('data-ac-sec-reset', k.secondaryActuationResetPoint, t('act.secondReset'))}</div>
      </div>
      <div class="field-row">${t('act.allKeys')} ${ui.toggle(false, t('act.allKeys'), 'data-ac-all')}</div>
      <p class="small">${t('act.note')}</p>
      <div class="actions"><button type="button" class="btn primary" data-ac-save>${t('adv.save')}</button></div>`)}`);
  const rerender = () => renderActuation(dev, store.data[dev.serial], keyboardOf(store.data[dev.serial]));
  await mountKeyboard($('[data-kbhost]'), dev, d, kb, {
    sel: new Set(actKey !== null ? [actKey] : []), colors: false,
    onKey: (id) => { if (!canActuate(byId.get(id))) return toast(t('act.notThisKey'), 'warn'); actKey = id; rerender(); }
  });
  $$('#main .slider-wrap input[type=range]').forEach((r) => r.addEventListener('input', () => { r.parentElement.querySelector('output').textContent = mm(r.value); }));
  $('[data-ac-sec-on]')?.addEventListener('change', (e) => { $('[data-ac-sec-box]').hidden = !e.target.checked; });
  $('[data-ac-save]')?.addEventListener('click', async () => {
    const v = (sel) => +$(sel).value;
    const body = { deviceId: dev.serial, keyIndex: actKey, actuationAllKeys: $('[data-ac-all]').checked,
      actuationPoint: v('[data-ac-point]'), enableActuationPointReset: $('[data-ac-reset-on]').checked, actuationResetPoint: v('[data-ac-reset]'),
      enableSecondaryActuationPoint: $('[data-ac-sec-on]').checked, secondaryActuationPoint: v('[data-ac-sec]'), secondaryActuationResetPoint: v('[data-ac-sec-reset]') };
    if (await act(post('/api/keyboard/updateActuation', body))) { await refreshDevice(dev.serial); if (location.hash === route) rerender(); }
  });
}
