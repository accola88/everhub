// SCUF OMEGA key assignment, "Studio" view: under the drawing the categories of the keyboard and mouse studio, here only
// controller buttons, audio, keyboard keys and macros. The controller stores all of them itself (KeyAssignment type 2 = HID key + up to 3 modifiers,
// type 3 = macro of key / button presses and pauses), so they work without EverHub.
import { $, $$, esc } from '../core.js';
import { t } from '../i18n.js';
import { CAT_ICON, DI, HID_USAGE } from './keyboard.js';
import { GLYPH, btnName, targetName } from './omega-common.js';

/* ---------------------------------------------------------------- key names ---------------------------------------------------------------- */
// the controller sends the key's place on the keyboard (USB HID usage), not a character: the caps show what that place types
// with the layout of this computer (Keyboard Layout Map of the browser), otherwise the US label
const CODE_OF = Object.fromEntries(Object.entries(HID_USAGE).map(([code, hid]) => [hid, code]));
const US = {
  40: 'Enter', 41: 'Esc', 42: 'Backspace', 43: 'Tab', 44: 'Space', 45: '-', 46: '=', 47: '[', 48: ']', 49: '\\', 50: '#', 51: ';', 52: "'", 53: '`',
  54: ',', 55: '.', 56: '/', 57: 'Caps Lock', 70: 'PrtSc', 71: 'Scroll Lock', 72: 'Pause', 73: 'Insert', 74: 'Home', 75: 'Pg Up', 76: 'Delete',
  77: 'End', 78: 'Pg Dn', 79: '→', 80: '←', 81: '↓', 82: '↑', 83: 'Num Lock', 84: 'Num /', 85: 'Num *', 86: 'Num -', 87: 'Num +', 88: 'Num Enter',
  98: 'Num 0', 99: 'Num ,', 100: '<', 101: 'Menu'
};
let layout = null;   // Map code -> character of this computer's layout
navigator.keyboard?.getLayoutMap?.().then((m) => { layout = m; }).catch(() => {});
export function keyName(hid) {
  const printable = (hid >= 4 && hid <= 39) || (hid >= 45 && hid <= 56) || hid === 100;
  const ch = printable && layout?.get(CODE_OF[hid]);
  if (ch && ch.trim()) return ch.toUpperCase();
  if (hid >= 4 && hid <= 29) return String.fromCharCode(61 + hid);
  if (hid >= 30 && hid <= 39) return String((hid - 29) % 10);
  if (hid >= 58 && hid <= 69) return `F${hid - 57}`;
  if (hid >= 104 && hid <= 115) return `F${hid - 91}`;
  if (hid >= 89 && hid <= 97) return `Num ${hid - 88}`;
  return US[hid] || MODN[hid] || `#${hid}`;   // modifiers appear as keys of their own in macros
}
// modifiers as the controller stores them; AltGr is the right Alt
const MODS = [[224, 'Ctrl'], [225, 'Shift'], [226, 'Alt'], [230, 'AltGr'], [227, 'Win']];
const MODN = { 224: 'Ctrl', 225: 'Shift', 226: 'Alt', 227: 'Win', 228: 'Ctrl', 229: 'Shift', 230: 'AltGr', 231: 'Win' };
export const comboText = (a) => [...(a.Modifiers || []).filter((m) => m).map((m) => MODN[m] || m), keyName(a.Key)].join('+');
const GROUPS = [
  ['basic', [...Array.from({ length: 36 }, (_, i) => 4 + i), 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 100]],
  ['system', [40, 41, 42, 43, 44, 57, 83, 71]],
  ['func', [...Array.from({ length: 12 }, (_, i) => 58 + i), ...Array.from({ length: 12 }, (_, i) => 104 + i), 70, 72, 73, 76, 74, 77, 75, 78, 80, 82, 81, 79, 101]],
  ['numpad', [98, ...Array.from({ length: 9 }, (_, i) => 89 + i), 99, 84, 85, 86, 87, 88]]
];
// modifiers held while a key is pressed, as the controller's modifier list (AltGr instead of Ctrl + Alt)
function heldMods(e) {
  if (e.getModifierState?.('AltGraph')) return [230, ...(e.shiftKey ? [225] : [])];
  return [[e.ctrlKey, 224], [e.shiftKey, 225], [e.altKey, 226], [e.metaKey, 227]].filter(([on]) => on).map(([, m]) => m).slice(0, 3);
}
const isModCode = (code) => /^(Control|Shift|Alt|Meta|OS)/.test(code);

/* ------------------------------------------------------------------ state ------------------------------------------------------------------ */
let openCat = 'pad';
let catFor = null;      // the button the open category was chosen for
let mods = [];          // modifiers for the next key of the chosen button
let modsFor = null;     // the button and assignment the modifiers were read from
const drafts = new Map();   // macro being edited, per button: id -> { events, dirty }
let listening = null;   // { stop, onEnd } while a key press is awaited or recorded

// macro events (driver remap.go): 0/1 key press/release (HID), 2/3 controller button press/release, 4 pause, 5 random pause
const PAD_IN_MACRO = [2, 4, 1, 3, 6, 7, 5, 8, 9, 10, 11, 12, 13, 14, 15, 16];
const stepText = (e) => (e.Type === 0 ? t('om.st.press', { k: keyName(e.Value) }) : e.Type === 1 ? t('om.st.release', { k: keyName(e.Value) })
  : e.Type === 2 ? t('om.st.press', { k: targetName(e.Value) }) : e.Type === 3 ? t('om.st.release', { k: targetName(e.Value) })
    : e.Type === 4 ? t('om.st.delay') : t('om.st.random'));
const ARROW = { down: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v13M6.5 12.5L12 18l5.5-5.5"/></svg>',
  up: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M12 19V6M6.5 11.5L12 6l5.5 5.5"/></svg>',
  wait: '<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><circle cx="12" cy="12" r="8"/><path d="M12 7.5V12l3 2"/></svg>' };
const stepIcon = (e) => (e.Type === 0 || e.Type === 2 ? ARROW.down : e.Type === 1 || e.Type === 3 ? ARROW.up : ARROW.wait);
const REC = '<svg viewBox="0 0 24 24" width="16" height="16"><circle cx="12" cy="12" r="5.5" fill="currentColor"/></svg>';
const STOP = '<svg viewBox="0 0 24 24" width="16" height="16"><rect x="7" y="7" width="10" height="10" rx="1.5" fill="currentColor"/></svg>';
export const PAD_IC = '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M7.5 7.5h9a4.5 4.5 0 0 1 4.4 3.6l.9 4.6a2.4 2.4 0 0 1-4.2 2l-2.1-2.4H8.5l-2.1 2.4a2.4 2.4 0 0 1-4.2-2l.9-4.6a4.5 4.5 0 0 1 4.4-3.6z"/><path d="M7.5 10.5v3M6 12h3"/><circle cx="16" cy="11" r=".8" fill="currentColor"/><circle cx="17.6" cy="13.2" r=".8" fill="currentColor"/></svg>';
const AUDIO_IC = '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M4 9.5h3.5L12 5.5v13l-4.5-4H4z"/><path d="M15.5 9a4 4 0 0 1 0 6M18 6.5a7.5 7.5 0 0 1 0 11"/></svg>';
const CAT_IC = { pad: PAD_IC, audio: AUDIO_IC, key: CAT_ICON.key, macro: CAT_ICON.macro };
const PLUS = '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>';

/* ------------------------------------------ controller buttons as small caps in groups (studio of the OMEGA and the Envision) ------------------------------------------ */
// groups: [[text key, items]]; item: { attrs, face (sign, or text in .om-gt), name (tooltip), on, wide }; empty groups are left out
export function padCaps(groups) {
  return `<div class="pad-groups">${groups.filter(([, items]) => items.length).map(([key, items]) => `<div class="pad-group"><div class="pad-gt">${esc(t(key))}</div>
    <div class="ka-caps">${items.map((x) => `<button type="button" class="ka-cap pad-cap${x.wide ? ' wide' : ''}" ${x.attrs} title="${esc(x.name)}" aria-label="${esc(x.name)}" aria-pressed="${!!x.on}">${x.face}</button>`).join('')}</div></div>`).join('')}</div>`;
}
// the OMEGA's targets in these groups (the middle ones wider); a target in none of them lands in "More"
const PAD_GROUPS = [['ka.pad.dpad', [2, 4, 1, 3]], ['ka.pad.face', [6, 7, 5, 8]], ['ka.pad.shoulder', [9, 12, 10, 13]], ['ka.pad.sticks', [11, 14]], ['ka.pad.middle', [15, 16]]];

// ends a capture or recording (onEnd closes a recording: keys still held are released)
export function stopListening() { const l = listening; listening = null; if (l) { l.stop(); l.onEnd?.(); } }
// true while the keyboard of this computer is being captured or recorded (presses on the controller wait then)
export const busy = () => !!listening;
// box: the panel; once it has left the page (another page opened) the keys are left alone again
function listen(box, onKey, { record = false, onEnd = null, onCancel = null } = {}) {
  stopListening();
  const alive = () => { if (box.isConnected) return true; stopListening(); return false; };
  const down = (e) => {
    if (!alive()) return;
    if (e.repeat) { e.preventDefault(); return; }
    if (!record && isModCode(e.code)) return;   // a modifier alone: wait for the key that goes with it
    // Esc on its own ends a capture (Esc itself is in the list of keys)
    if (!record && e.code === 'Escape' && !(e.ctrlKey || e.shiftKey || e.altKey || e.metaKey)) { e.preventDefault(); e.stopPropagation(); stopListening(); onCancel?.(); return; }
    const hid = HID_USAGE[e.code]; if (!hid) return;
    e.preventDefault(); e.stopPropagation();
    onKey(hid, e, true);
  };
  const up = (e) => { if (!record || !alive()) return; const hid = HID_USAGE[e.code]; if (!hid) return; e.preventDefault(); e.stopPropagation(); onKey(hid, e, false); };
  const gone = () => stopListening();
  window.addEventListener('keydown', down, true);
  window.addEventListener('keyup', up, true);
  window.addEventListener('hashchange', gone);
  listening = { record, onEnd, stop: () => { window.removeEventListener('keydown', down, true); window.removeEventListener('keyup', up, true); window.removeEventListener('hashchange', gone); } };
}
const MOD_SAME = { 228: 224, 229: 225, 231: 227 };   // right Ctrl / Shift / Win shown as the left ones

/* ------------------------------------------------------------------ panel ------------------------------------------------------------------ */
// box: the element under the drawing; sel: chosen button or null; assign(button): its assignment; send(assignment): stores it
export function renderStudio({ box, d, serial, profile, sel, assign, isChanged, assignText, send, ps, padTargets, audioTargets, redraw }) {
  stopListening();
  const a = sel !== null ? assign(sel) : null;
  const max = +d.MaxMacroEvents || 100;
  const id = `${serial}|${profile}|${sel}`;
  // an unchanged draft follows the controller; a changed one stays until it is saved or discarded
  if (!drafts.get(id)?.dirty) drafts.set(id, { events: a?.Type === 3 ? (a.Macro || []).map((e) => ({ Type: e.Type, Value: e.Value || 0, Value2: e.Value2 || 0 })) : [], dirty: false });
  const draft = drafts.get(id);
  const modsSig = `${id}|${a?.Type}|${a?.Key}|${(a?.Modifiers || []).join(',')}`;
  if (modsFor !== modsSig) { modsFor = modsSig; mods = a?.Type === 2 ? [...new Set((a.Modifiers || []).filter((m) => m).map((m) => MOD_SAME[m] || m))].slice(0, 3) : []; }
  // a newly chosen button opens the category of its function
  if (catFor !== id) { catFor = id; openCat = a?.Type === 2 ? 'key' : a?.Type === 3 ? 'macro' : a?.Type === 1 && a.Target >= 129 ? 'audio' : 'pad'; }
  // PlayStation mode: the controller takes only controller buttons
  if (ps && openCat !== 'pad') openCat = 'pad';
  const on = sel !== null && (!ps || openCat === 'pad');
  const glyph = sel !== null ? GLYPH[sel] || esc(btnName(sel)) : '–';
  const cats = [['pad', t('om.insp.pad')], ...(ps ? [] : [['audio', t('om.insp.audio')], ['key', t('ka.cat.key')], ['macro', t('ka.cat.macro')]])];
  let pane;
  const cur = a?.Type === 1 ? a.Target : sel !== null && !isChanged(sel, a) && sel <= 16 ? sel : null;
  if (openCat === 'pad') {
    const item = (v) => ({ attrs: `data-target="${v}"`, face: GLYPH[v] || `<span class="om-gt">${esc(targetName(v))}</span>`, name: targetName(v), on: cur === v });
    const groups = PAD_GROUPS.map(([key, list]) => [key, list.filter((v) => padTargets.includes(v)).map((v) => ({ ...item(v), wide: key === 'ka.pad.middle' }))]);
    groups.push(['ka.cat.more', padTargets.filter((v) => !PAD_GROUPS.some(([, list]) => list.includes(v))).map(item)]);
    pane = padCaps(groups);
  } else if (openCat === 'audio') {
    pane = `<div class="ka-btns grid">${audioTargets.map((v) => `<button type="button" class="ka-btn" data-target="${v}" aria-pressed="${cur === v}"><span class="omst-g">${GLYPH[v] || AUDIO_IC}</span><span>${esc(targetName(v))}</span></button>`).join('')}</div>`;
  } else if (openCat === 'key') {
    const cur = a?.Type === 2 ? a.Key : null;
    pane = `<div class="omst-row"><span class="omst-l">${t('om.st.mods')}</span><div class="ks-tools">${MODS.map(([m, n]) => `<button type="button" class="ks-tool" data-mod="${m}" aria-pressed="${mods.includes(m)}" ${!mods.includes(m) && mods.length >= 3 ? 'disabled' : ''}>${n}</button>`).join('')}</div>
        <span class="omst-sep"></span><button type="button" class="ks-tool" data-capture>${DI.key}<span>${t('om.st.capture')}</span></button></div>
      <p class="omst-note">${t('om.st.layoutNote')}</p>
      ${GROUPS.map(([g, list]) => `<details class="ka-group" open><summary>${t(`ka.g.${g}`)}</summary>
        <div class="ka-caps">${list.map((h) => `<button type="button" class="ka-cap" data-hid="${h}" aria-pressed="${cur === h}" title="${esc(keyName(h))}">${esc(keyName(h))}</button>`).join('')}</div></details>`).join('')}`;
  } else {
    const ev = draft.events;
    const row = (e, i) => `<li class="omst-step" data-i="${i}"><span class="omst-n">${i + 1}</span><span class="omst-ic ${e.Type >= 4 ? 'w' : ''}">${stepIcon(e)}</span><span class="omst-t">${esc(stepText(e))}</span>
      ${e.Type === 4 ? `<span class="omst-ms"><input class="set-in" type="number" min="0" max="65535" step="10" value="${e.Value}" aria-label="${esc(t('om.st.delay'))}" data-ms="Value"> ms</span>`
        : e.Type === 5 ? `<span class="omst-ms"><input class="set-in" type="number" min="0" max="65535" step="10" value="${e.Value}" aria-label="${esc(t('om.st.from'))}" data-ms="Value"> – <input class="set-in" type="number" min="0" max="65535" step="10" value="${e.Value2}" aria-label="${esc(t('om.st.to'))}" data-ms="Value2"> ms</span>` : '<span></span>'}
      <button type="button" class="omst-x" data-del="${i}" aria-label="${esc(t('om.st.remove'))}" title="${esc(t('om.st.remove'))}">×</button></li>`;
    pane = `<div class="ks-tools omst-tools">
        <button type="button" class="ks-tool omst-rec" data-rec>${REC}<span>${t('om.st.rec')}</span></button>
        <button type="button" class="ks-tool" data-addkey>${PLUS}<span>${t('om.st.addKey')}</span></button>
        <span class="omst-pad"><select class="select" aria-label="${esc(t('om.st.addPad'))}" data-padsel>${PAD_IN_MACRO.map((v) => `<option value="${v}">${esc(targetName(v))}</option>`).join('')}</select><button type="button" class="ks-tool" data-addpad>${PLUS}<span>${t('om.st.addPad')}</span></button></span>
        <button type="button" class="ks-tool" data-adddelay>${PLUS}<span>${t('om.st.delay')}</span></button>
      </div>
      <p class="omst-note" data-recnote hidden>${t('om.st.recHint')}</p>
      ${ev.length ? `<ol class="omst-list">${ev.map(row).join('')}</ol>` : `<p class="omst-empty">${t('om.st.empty')}</p>`}
      <div class="omst-foot"><span class="omst-count ${ev.length > max ? 'bad' : ''}">${t('om.st.steps', { n: ev.length, max })}</span><span class="grow"></span>
        ${ev.length ? `<button type="button" class="ka-reset" data-clear>${t('om.st.clear')}</button>` : ''}
        ${draft.dirty ? `<button type="button" class="btn small" data-discard>${t('om.st.discard')}</button>` : ''}
        <button type="button" class="btn primary small" data-msave ${draft.dirty && ev.length && ev.length <= max ? '' : 'disabled'}>${DI.save}<span>${t('om.st.save')}</span></button></div>`;
  }
  box.innerHTML = `
    <section class="ks-bottom ka-bottom omst" aria-label="${esc(t('nav.keys'))}">
      <div class="ka-head"><kbd class="ka-key om-kbd">${glyph}</kbd><span class="ka-now">${sel !== null ? esc(assignText(a, sel)) : t('om.st.pick')}</span><span class="grow"></span>
        ${sel !== null && isChanged(sel, a) ? `<button type="button" class="ka-reset" data-st-reset>${DI.reset}<span>${t('ka.toStandard')}</span></button>` : ''}</div>
      ${ps ? `<p class="set-note warn omst-ps">${t('om.st.ps')}</p>` : ''}
      <nav class="ka-cats" aria-label="${esc(t('ka.cats'))}">${cats.map(([c, n]) => `<button type="button" class="ka-cat" data-st-cat="${c}" aria-current="${c === openCat}">${CAT_IC[c]}<span>${n}</span></button>`).join('')}</nav>
      <div class="ka-pane ${on ? '' : 'is-off'}" ${on ? '' : 'inert'}>
        <div class="ka-ph"><h3>${cats.find(([c]) => c === openCat)[1]}</h3><p>${esc(t({ pad: 'om.st.hintPad', audio: 'om.st.hintAudio', key: 'ka.hint.key', macro: 'om.st.hintMacro' }[openCat], { key: sel !== null ? btnName(sel) : '–' }))}</p></div>
        ${pane}</div>
    </section>
    <style>${CSS}</style>`;

  $$('[data-st-cat]', box).forEach((b) => b.addEventListener('click', () => { openCat = b.dataset.stCat; redraw(); }));
  $('[data-st-reset]', box)?.addEventListener('click', () => send({ Type: 0 }, sel, () => drafts.delete(id)));
  if (!on) return;
  $$('[data-target]', box).forEach((b) => b.addEventListener('click', () => send({ Type: 1, Target: +b.dataset.target })));
  if (openCat === 'pad' || openCat === 'audio') return;
  const sendKey = (Key, Modifiers = mods) => send({ Type: 2, Key, Modifiers: Modifiers.slice(0, 3) });
  if (openCat === 'key') {
    $$('[data-mod]', box).forEach((b) => b.addEventListener('click', () => {
      const m = +b.dataset.mod;
      const next = mods.includes(m) ? mods.filter((x) => x !== m) : [...mods, m].slice(0, 3);
      // the button sends a key already: it takes the new modifiers at once (they are read back from the controller)
      if (a?.Type === 2) sendKey(a.Key, next); else { mods = next; redraw(); }
    }));
    $$('[data-hid]', box).forEach((b) => b.addEventListener('click', () => sendKey(+b.dataset.hid)));
    const cap = $('[data-capture]', box);
    cap.addEventListener('click', () => {
      if (listening) { stopListening(); cap.setAttribute('aria-pressed', 'false'); $('span', cap).textContent = t('om.st.capture'); return; }
      cap.setAttribute('aria-pressed', 'true'); $('span', cap).textContent = t('om.st.capturing');
      listen(box, (hid, e) => { stopListening(); sendKey(hid, heldMods(e)); }, { onCancel: redraw });
    });
    return;
  }
  // macro editor: changes stay a draft until "save macro"
  const ev = draft.events;
  const changed = () => { draft.dirty = true; redraw(); };
  $$('[data-del]', box).forEach((b) => b.addEventListener('click', () => { ev.splice(+b.dataset.del, 1); changed(); }));
  $$('[data-ms]', box).forEach((inp) => inp.addEventListener('change', () => {
    const e = ev[+inp.closest('[data-i]').dataset.i];
    e[inp.dataset.ms] = Math.max(0, Math.min(65535, Math.round(+inp.value || 0)));
    if (e.Type === 5 && e.Value2 < e.Value) e.Value2 = e.Value;
    changed();
  }));
  $('[data-adddelay]', box).addEventListener('click', () => { ev.push({ Type: 4, Value: 50, Value2: 0 }); changed(); });
  $('[data-addpad]', box).addEventListener('click', () => { const v = +$('[data-padsel]', box).value; ev.push({ Type: 2, Value: v, Value2: 0 }, { Type: 3, Value: v, Value2: 0 }); changed(); });
  const addKey = $('[data-addkey]', box);
  addKey.addEventListener('click', () => {
    if (listening) { stopListening(); redraw(); return; }
    addKey.setAttribute('aria-pressed', 'true'); $('span', addKey).textContent = t('om.st.capturing');
    listen(box, (hid, e) => {
      stopListening();
      const held = heldMods(e);
      ev.push(...held.map((m) => ({ Type: 0, Value: m, Value2: 0 })), { Type: 0, Value: hid, Value2: 0 }, { Type: 1, Value: hid, Value2: 0 }, ...held.reverse().map((m) => ({ Type: 1, Value: m, Value2: 0 })));
      changed();
    }, { onCancel: redraw });
  });
  // recording: every press and release of this computer's keyboard, with the pauses between them (rounded to 10 ms)
  const rec = $('[data-rec]', box);
  rec.addEventListener('click', () => {
    if (listening) { stopListening(); redraw(); return; }
    rec.setAttribute('aria-pressed', 'true'); rec.innerHTML = `${STOP}<span>${t('om.st.stop')}</span>`;
    $('[data-recnote]', box).hidden = false;
    let last = 0;
    const down = new Set();
    // a recording never ends with a key held: room for the release of every held key is kept, the end releases them
    const release = () => { if (!down.size) return; [...down].reverse().forEach((h) => ev.push({ Type: 1, Value: h, Value2: 0 })); down.clear(); draft.dirty = true; };
    listen(box, (hid, e, press) => {
      if (press ? down.has(hid) : !down.has(hid)) return;
      // events this one needs: itself, and the releases still to come (the held keys, and this key when it is pressed)
      const after = ev.length + 1 + down.size + (press ? 1 : -1);
      if (after > max) { stopListening(); redraw(); return; }
      if (press) down.add(hid); else down.delete(hid);
      const now = performance.now();
      if (last && after + 1 <= max) { const ms = Math.min(65535, Math.round((now - last) / 10) * 10); if (ms > 0) ev.push({ Type: 4, Value: ms, Value2: 0 }); }
      last = now;
      ev.push({ Type: press ? 0 : 1, Value: hid, Value2: 0 });
      draft.dirty = true;
      const list = $('.omst-list', box) || $('.omst-empty', box);
      const count = $('.omst-count', box);
      if (count) count.textContent = t('om.st.steps', { n: ev.length, max });
      if (list) list.outerHTML = `<ol class="omst-list omst-live">${ev.slice(-8).map((x, i) => `<li class="omst-step"><span class="omst-n">${ev.length - Math.min(8, ev.length) + i + 1}</span><span class="omst-ic ${x.Type >= 4 ? 'w' : ''}">${stepIcon(x)}</span><span class="omst-t">${esc(stepText(x))}${x.Type === 4 ? ` · ${x.Value} ms` : ''}</span></li>`).join('')}</ol>`;
      if (ev.length + down.size >= max) { stopListening(); redraw(); }
    }, { record: true, onEnd: release });
  });
  $('[data-clear]', box)?.addEventListener('click', () => { ev.length = 0; changed(); });
  $('[data-discard]', box)?.addEventListener('click', () => { drafts.delete(id); redraw(); });
  // the draft stays until the controller has taken the macro
  $('[data-msave]', box)?.addEventListener('click', () => { stopListening(); const m = ev.map((e) => ({ ...e })); send({ Type: 3, Macro: m }, sel, () => drafts.delete(id)); });
}

const CSS = `
  .omst { margin-top: 26px; }
  .omst .ka-key.om-kbd { display: inline-grid; place-items: center; min-height: 26px; }
  .omst-ps { grid-column: 1 / -1; margin: -6px 0 16px; }
  .omst-g { display: inline-grid; place-items: center; width: 18px; height: 18px; color: var(--text-2); }
  .omst-g svg, .omst-g .om-g { width: 16px; height: 16px; }
  .ka-btn[aria-pressed="true"] .omst-g { color: var(--accent-hi); }
  .omst-row { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; margin-bottom: 10px; }
  .omst-l { font-size: 12px; color: var(--muted); }
  .omst-sep { width: 1px; height: 22px; background: var(--hairline); margin: 0 4px; }
  .omst .ks-tool:disabled { opacity: .4; cursor: default; }
  .omst-note { margin: 0 0 16px; font-size: 12px; color: var(--muted); max-width: 70ch; }
  .omst-tools { align-items: center; margin-bottom: 14px; }
  .omst-pad { display: inline-flex; align-items: center; gap: 5px; }
  .omst-pad .select { height: 30px; padding-top: 0; padding-bottom: 0; font-size: 12.5px; }
  .omst-rec svg { color: var(--hot); }
  .omst-rec[aria-pressed="true"] { background: rgba(230, 80, 80, .16); color: var(--text); }
  .omst-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 2px; max-width: 560px; max-height: 360px; overflow-y: auto; }
  .omst-step { display: grid; grid-template-columns: 26px 22px minmax(0, 1fr) auto 22px; align-items: center; gap: 8px; min-height: 34px; padding: 0 8px; border-radius: 5px; background: var(--field); font-size: 12.5px; }
  .omst-live .omst-step { grid-template-columns: 26px 22px minmax(0, 1fr); }
  .omst-n { color: var(--muted); font-size: 11.5px; font-variant-numeric: tabular-nums; text-align: right; }
  .omst-ic { display: grid; place-items: center; color: var(--accent-hi); }
  .omst-ic.w { color: var(--muted); }
  .omst-ms { display: inline-flex; align-items: center; gap: 5px; color: var(--muted); font-size: 12px; }
  .omst-ms .set-in { width: 66px; height: 24px; padding: 2px 6px; font-size: 12px; text-align: right; }
  .omst-x { width: 22px; height: 22px; padding: 0; border: 0; border-radius: 4px; background: none; color: var(--muted); font-size: 15px; line-height: 1; cursor: pointer; }
  .omst-x:hover { color: var(--text); background: rgba(255,255,255,.08); }
  .omst-empty { margin: 0; font-size: 12.5px; color: var(--muted); }
  .omst-foot { display: flex; align-items: center; gap: 10px; max-width: 560px; margin-top: 14px; }
  .omst-foot .grow { flex: 1; }
  .omst-foot .btn { display: inline-flex; align-items: center; gap: 6px; }
  .omst-foot .btn svg { width: 15px; height: 15px; }
  .omst-count { font-size: 12px; color: var(--muted); }
  .omst-count.bad { color: var(--warm); }
`;
