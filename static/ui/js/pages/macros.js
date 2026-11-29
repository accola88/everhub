// Macros (#/macros/<id>, #/macros/new): record bar, the steps as a timeline in one panel, settings in the ⋮ menu.
// Backend (src/macro): steps are only appended (key = number of steps), the drivers run steps 0..n-1 in order.
// A delete in the middle would leave a gap and the last step would no longer run, so every change in the
// middle rebuilds the steps from that point with the existing calls (delete them, append again in the new order,
// then restore hold / repeat). That also allows moving and editing steps. No backend change.
import { $, $$, esc, ui, mount, act, toast } from '../core.js';
import { t } from '../i18n.js';
import { get, post, put, del } from '../api.js';
import { store, rerenderNav, go } from '../app.js';

const KIND = { 1: 'media', 3: 'key', 5: 'delay', 6: 'text', 9: 'mouse', 20: 'pos' };
const ADD = [[3, 'key'], [9, 'mouse'], [5, 'delay'], [6, 'text'], [20, 'pos']];   // kinds offered for new steps
const HOLD = new Set([1, 3, 9]);          // press and hold (classic: keyboard, mouse, media)
const REPEAT = new Set([1, 3, 6, 9, 20]); // repeat count + pause between repeats
const FIELDS = ['actionType', 'actionCommand', 'actionDelay', 'actionText', 'actionHold', 'actionRepeat', 'actionRepeatDelay', 'mousePositionX', 'mousePositionY', 'mousePositionAbsolute', 'textDelayMs', 'textDelayJitterMs'];
// typing speed of a text step (upstream 0.9.5): pause per character 10-1000 ms (40 default) plus up to `jitter` ms of random extra, 0-500.
// Other steps carry the defaults; a backend without the fields gives the defaults as well.
const TYPE_DELAY = { min: 10, max: 1000, def: 40 }, TYPE_JITTER = { max: 500 };
const typing = (a, f) => (+a.actionType !== 6 ? (f === 'textDelayMs' ? TYPE_DELAY.def : 0)
  : f === 'textDelayMs' ? (+a.textDelayMs >= TYPE_DELAY.min ? Math.min(TYPE_DELAY.max, Math.round(+a.textDelayMs)) : TYPE_DELAY.def) : Math.max(0, Math.min(TYPE_JITTER.max, Math.round(+a.textDelayJitterMs || 0))));
const ICON = Object.fromEntries(Object.entries({
  key: '<rect x="3.5" y="6" width="17" height="12" rx="2.5"/><path d="M7 10h.01M10.5 10h.01M14 10h.01M17 10h.01M8 14h8"/>',
  media: '<path d="M5 9.5v5h3l4 3.5v-12L8 9.5H5z"/><path d="M15.5 9.5a3.5 3.5 0 0 1 0 5"/>',
  mouse: '<rect x="7" y="3.5" width="10" height="17" rx="5"/><path d="M12 3.5v6"/>',
  delay: '<circle cx="12" cy="12" r="8"/><path d="M12 7.5V12l3 2"/>',
  text: '<path d="M5 6.5h14M12 6.5v12M9 18.5h6"/>',
  pos: '<path d="M6 4.5l11 5-4.6 1.6L10.8 16z"/><path d="M13 13.5l4.5 4.5"/>'
}).map(([k, d]) => [k, `<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`]));
const GRIP = '<svg viewBox="0 0 10 16" width="8" height="14" aria-hidden="true"><g fill="currentColor"><circle cx="3" cy="3" r="1.2"/><circle cx="7" cy="3" r="1.2"/><circle cx="3" cy="8" r="1.2"/><circle cx="7" cy="8" r="1.2"/><circle cx="3" cy="13" r="1.2"/><circle cx="7" cy="13" r="1.2"/></g></svg>';

let names = null;      // key / mouse / media names by command code
let screen = null;     // desktop size the backend checks mouse positions against
let busy = false;

export async function loadMacros() {
  store.macros = await get('/api/macro/').then((r) => r.data || {}).catch(() => ({}));
  return store.macros;
}
export const macroList = () => Object.values(store.macros || {}).sort((a, b) => a.name.localeCompare(b.name));

async function loadNames() {
  if (names) return names;
  const [k, m, md] = await Promise.all(['keyboard', 'mouse', 'media'].map((s) => get(`/api/input/${s}`).then((r) => r.data || {}).catch(() => ({}))));
  const clean = (o) => Object.fromEntries(Object.entries(o).map(([c, v]) => [c, String(v.Name || c).replace(/^\(Mouse\)\s*/, '')]));
  names = { 3: clean(k), 9: clean(m), 1: clean(md) };
  delete names[3]['0'];
  return names;
}
// browser key code (physical position) -> backend key name (src/inputmanager, US positions)
const CODE_NAME = {
  Minus: 'Minus (-)', Equal: 'Equals (=)', Backspace: 'Back', Tab: 'Tab', Escape: 'Esc', Backquote: 'Tilde (`)', BracketLeft: 'Left Square [{', BracketRight: 'Right Square }]',
  Backslash: 'Backslash (\\)', CapsLock: 'Capslock', Semicolon: 'Semicolon (;)', Quote: "Single Quote (')", Enter: 'Enter', ShiftLeft: 'Left Shift', Comma: 'Comma (,)',
  Period: 'Dot (.)', Slash: 'Slash (/)', ShiftRight: 'Right Shift', ArrowUp: 'Up', ControlLeft: 'Left Ctrl', MetaLeft: 'Windows Key', MetaRight: 'Windows Key', AltLeft: 'Left Alt',
  Space: 'Space', AltRight: 'Right Alt', ContextMenu: 'Menu', ControlRight: 'Right Ctrl', ArrowLeft: 'Left', ArrowDown: 'Down', ArrowRight: 'Right', Insert: 'Insert',
  Home: 'Home', PageUp: 'Pg Up', Delete: 'Delete', End: 'End', PageDown: 'Pg Dn', NumpadDecimal: 'Numpad Dot (.)', NumpadAdd: 'Numpad Plus (+)',
  NumpadSubtract: 'Numpad Minus (-)', NumpadMultiply: 'Numpad Multiply (*)', NumpadDivide: 'Numpad Divide (/)', NumpadEnter: 'Numpad Enter', PrintScreen: 'PrtSc', Pause: 'Pause'
};
function keyId(code) {
  const n = CODE_NAME[code] || (/^Key([A-Z])$/.exec(code) || [])[1] || (/^Digit(\d)$/.exec(code) || [])[1]?.replace(/^/, 'Number ')
    || (/^Numpad(\d)$/.exec(code) || [])[1]?.replace(/^/, 'Numpad ') || (/^F\d{1,2}$/.test(code) ? code : null);
  return n ? +(Object.entries(names[3]).find(([, v]) => v === n)?.[0] || 0) : 0;
}
const MOUSE_NAME = ['Left Click', 'Middle Click', 'Right Click', 'Back', 'Forward'];
const mouseId = (button) => +(Object.entries(names[9]).find(([, v]) => v === MOUSE_NAME[button])?.[0] || 0);

async function loadScreen() {
  if (screen) return screen;
  const ds = await get('/api/ui/settings').then((r) => r.data?.displays || []).catch(() => []);
  let w = ds[0]?.width || 1920, h = ds[0]?.height || 1080;
  ds.slice(1).forEach((d) => { if (d.left) { w += d.width; h = Math.max(h, d.height); } if (d.top) { h += d.height; w = Math.max(w, d.width); } });
  return (screen = { w, h });
}

const steps = (m) => Object.keys(m.actions || {}).map(Number).sort((a, b) => a - b).map((k) => ({ key: k, ...m.actions[k] }));
const norm = (a) => Object.fromEntries(FIELDS.map((f) => [f, f === 'actionText' ? (a[f] || '') : /^textDelay/.test(f) ? typing(a, f) : /Hold|Absolute/.test(f) ? !!a[f] : (+a[f] || 0)]));
const same = (a, b) => FIELDS.every((f) => norm(a)[f] === norm(b)[f]);
const nameOf = (a) => (a.actionType === 5 ? `${a.actionDelay} ms` : a.actionType === 6 ? a.actionText
  : a.actionType === 20 ? `${a.mousePositionX}, ${a.mousePositionY}` : names?.[a.actionType]?.[a.actionCommand] || `#${a.actionCommand}`);
// what a step adds to the running time (pauses and the gaps between repeats)
const duration = (list) => list.reduce((s, a) => s + (a.actionType === 5 ? +a.actionDelay || 0 : (+a.actionRepeat > 1 && !a.actionHold ? (a.actionRepeat - 1) * (+a.actionRepeatDelay || 0) : 0)), 0);

// keys of keyboards and mice that run this macro (key assignment type 10)
function usedBy(id) {
  const out = [];
  for (const d of store.devices) {
    const data = store.data[d.serial]; if (!data) continue;
    const p = data.DeviceProfile || {}, kb = p.Keyboards?.[p.Profile];
    for (const r of Object.values(kb?.row || {})) for (const k of Object.values(r.keys || {})) if (k.actionType === 10 && +k.actionCommand === +id) out.push(`${d.product} · ${k.keyName || k.keyNameInternal || '?'}`);
    for (const k of Object.values(data.KeyAssignment || {})) if (k.actionType === 10 && +k.actionCommand === +id) out.push(`${d.product} · ${k.name || '?'}`);
  }
  return out;
}

/* ---------- writing: append, or rebuild from the first changed step ---------- */
function check(a, scr) {
  if (a.actionType < 3) return t('mac.cannotRebuild');
  if (a.actionType === 3 && !+a.actionCommand) return t('mac.needKey');
  if (a.actionType === 5 && !(+a.actionDelay >= 1)) return t('mac.needDelay');
  if (a.actionType === 6 && !a.actionText) return t('mac.needText');
  if (a.actionType === 6 && (!(+a.textDelayMs >= TYPE_DELAY.min && +a.textDelayMs <= TYPE_DELAY.max) || !(+a.textDelayJitterMs >= 0 && +a.textDelayJitterMs <= TYPE_JITTER.max))) return t('mac.typeRange');
  if (a.actionType === 20 && (a.mousePositionX < 0 || a.mousePositionY < 0 || a.mousePositionX > scr.w || a.mousePositionY > scr.h)) return t('mac.posRange', { w: scr.w, h: scr.h });
  return '';
}
// textDelayMs / textDelayJitterMs: the backend (0.9.5) refuses a new text step without a valid delay and resets the delay of any step to 40 on an update that omits it
const valueBody = (id, a) => ({ macroId: +id, macroType: a.actionType, macroValue: +a.actionCommand || 0, macroDelay: +a.actionDelay || 0, macroText: a.actionText || '',
  mousePositionX: +a.mousePositionX || 0, mousePositionY: +a.mousePositionY || 0, mousePositionAbsolute: !!a.mousePositionAbsolute,
  textDelayMs: typing(a, 'textDelayMs'), textDelayJitterMs: typing(a, 'textDelayJitterMs') });
const updateBody = (id, i, a) => ({ macroId: +id, macroIndex: i, pressAndHold: !!a.actionHold, actionRepeatValue: +a.actionRepeat || 0, actionRepeatDelay: +a.actionRepeatDelay || 0,
  mousePositionX: +a.mousePositionX || 0, mousePositionY: +a.mousePositionY || 0, mousePositionAbsolute: !!a.mousePositionAbsolute,
  textDelayMs: typing(a, 'textDelayMs'), textDelayJitterMs: typing(a, 'textDelayJitterMs') });
const needsUpdate = (a) => a.actionHold || +a.actionRepeat || +a.actionRepeatDelay;

async function apply(m, want) {
  const cur = m.actions || {}, scr = await loadScreen();
  let k = 0;
  while (k < want.length && cur[k] && same(cur[k], want[k])) k++;
  const drop = Object.keys(cur).map(Number).filter((i) => i >= k).sort((a, b) => b - a);
  if (k === want.length && !drop.length) return true;
  // everything that will be appended again must pass the backend checks before anything is deleted
  for (const a of want.slice(k)) { const e = check(a, scr); if (e) { toast(e, 'warn'); return false; } }
  const call = async (p) => { const r = await p; if (r?.status !== 1) throw new Error(r?.message || t('common.failed')); };
  busy = true; $('.mc-line')?.setAttribute('aria-busy', 'true');
  try {
    for (const i of drop) await call(del('/api/macro/value', { macroId: +m.id, macroIndex: i }));
    for (let j = k; j < want.length; j++) await call(post('/api/macro/newValue', valueBody(m.id, want[j])));
    // hold is checked against the other steps, so it is set once all steps are back
    for (let j = k; j < want.length; j++) if (needsUpdate(want[j])) await call(post('/api/macro/updateValue', updateBody(m.id, j, want[j])));
    return true;
  } catch (e) { toast(e.message, 'error'); return false; } finally { busy = false; }
}

/* ---------- page ---------- */
export async function render({ sub = [] } = {}) {
  await Promise.all([loadMacros(), loadNames()]);
  const list = macroList(), id = sub[0];
  if (id === 'new' || (!id && !list.length)) return renderNew(list.length === 0);
  const m = store.macros[id] || list[0];
  if (!store.macros[id]) return go(`#/macros/${m.id}`);
  renderMacro(m);
}

function renderNew(first) {
  mount('macro-new', `
    <div class="dev-head"><h1>${t('nav.macros')}</h1></div>
    <section class="set-page mc-new">
      <h2 class="section-title">${t('mac.new')}</h2>
      ${first ? `<p class="set-note">${t('mac.intro')}</p>` : ''}
      <form class="mc-new-form" data-new>
        <input class="set-in" name="name" required minlength="3" pattern="[A-Za-z0-9]+" autocomplete="off" spellcheck="false" placeholder="${esc(t('mac.namePh'))}" aria-label="${esc(t('mac.name'))}">
        <button class="btn primary" type="submit">${t('mac.create')}</button>
      </form>
      <p class="set-note">${t('mac.nameHint')}</p>
    </section>`);
  const f = $('[data-new]');
  f.name.focus();
  f.addEventListener('submit', async (e) => {
    e.preventDefault();
    const name = f.name.value.trim();
    if (!/^[A-Za-z0-9]{3,}$/.test(name)) { toast(t('mac.nameHint'), 'warn'); return; }
    if (!(await act(put('/api/macro/new', { macroName: name })))) return;
    await loadMacros(); rerenderNav();
    const made = macroList().find((x) => x.name.toLowerCase() === name.toLowerCase());
    go(made ? `#/macros/${made.id}` : '#/macros');
  });
}

const XI = '<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>';
// own line drawing for the empty macro: key – pause – mouse on a dashed line
const ART = `<svg class="mc-art" viewBox="0 0 168 48" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <rect x="3" y="9" width="34" height="30" rx="6"/><path d="M3 33.5h34" opacity=".45"/><path d="M15 20h10" opacity=".7"/>
  <path d="M44 24h24" stroke-dasharray="1.5 4.5"/><circle cx="84" cy="24" r="11"/><path d="M84 18.5v6l3.5 2.5"/>
  <path d="M100 24h24" stroke-dasharray="1.5 4.5"/><rect x="132" y="5" width="24" height="38" rx="12"/><path d="M144 5v13M132 18h24" opacity=".7"/></svg>`;
const INFO = '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true"><circle cx="8" cy="8" r="6.3"/><path d="M8 7.2v4M8 4.9v.1" stroke-linecap="round"/></svg>';
const fmtS = (ms) => `${(ms / 1000).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })} s`;
const fmtClock = (ms) => { const s = ms / 1000; return `${Math.floor(s / 60)}:${(s % 60).toLocaleString(undefined, { minimumIntegerDigits: 2, minimumFractionDigits: 1, maximumFractionDigits: 1 })}`; };
// when each step starts (pauses and repeat gaps before it)
const startTimes = (list) => { let at = 0; return list.map((a) => { const s = at; at += duration([a]); return s; }); };

let openIdx = null, draft = null, openFor = null;   // expanded step, kind of the step being added, macro they belong to

function valueHtml(a) {
  const k = KIND[a.actionType] || 'key';
  if (k === 'delay') return `<span class="mc-v pause">${esc(nameOf(a))}</span>`;
  if (k === 'text') return `<q class="mc-v txt">${esc(a.actionText)}</q>`;
  if (k === 'pos') return `<span class="mc-v pos">${a.mousePositionX} × ${a.mousePositionY}<em>${t(a.mousePositionAbsolute ? 'mac.absolute' : 'mac.relative')}</em></span>`;
  return `<kbd class="mc-cap">${esc(nameOf(a))}</kbd>`;
}
function badges(a) {
  const out = [], held = HOLD.has(a.actionType) && a.actionHold, rep = +a.actionRepeat || 0;
  if (held) out.push(t('mac.held'));
  if (REPEAT.has(a.actionType) && rep > 1 && !held) out.push(`${rep}×${+a.actionRepeatDelay ? ` · ${a.actionRepeatDelay} ms` : ''}`);
  return out.map((b) => `<span class="mc-badge">${esc(b)}</span>`).join('');
}
const fieldLabel = (k) => t(k === 5 ? 'mac.length' : k === 20 ? 'mac.position' : `mac.kind.${KIND[k]}`);
function detailHtml(a, isDraft) {
  const k = a.actionType, rep = +a.actionRepeat || 0, held = HOLD.has(k) && a.actionHold;
  return `<div class="mc-detail" data-detail>
    <div class="mc-f wide"><span class="mc-fl">${fieldLabel(k)}</span><div class="mc-fv">${editor(k, a)}</div></div>
    ${k === 6 ? `<div class="mc-f" title="${esc(t('mac.typeHint'))}"><span class="mc-fl">${t('mac.typeDelay')}</span><div class="mc-fv"><span class="set-unit"><input class="set-in" type="number" min="${TYPE_DELAY.min}" max="${TYPE_DELAY.max}" value="${typing(a, 'textDelayMs')}" data-tdelay aria-label="${esc(t('mac.typeDelay'))}"><span>ms</span></span></div></div>
      <div class="mc-f" title="${esc(t('mac.typeHint'))}"><span class="mc-fl">${t('mac.typeJitter')}</span><div class="mc-fv"><span class="set-unit"><input class="set-in" type="number" min="0" max="${TYPE_JITTER.max}" value="${typing(a, 'textDelayJitterMs')}" data-tjit aria-label="${esc(t('mac.typeJitter'))}"><span>ms</span></span></div></div>` : ''}
    ${!isDraft && HOLD.has(k) ? `<div class="mc-f"><span class="mc-fl">${t('mac.hold')}</span><div class="mc-fv">${ui.toggle(!!a.actionHold, t('mac.hold'), 'data-hold')}</div></div>` : ''}
    ${!isDraft && REPEAT.has(k) ? `<div class="mc-f ${held ? 'off' : ''}"><span class="mc-fl">${t('mac.repeat')}</span><div class="mc-fv"><span class="set-unit"><input class="set-in" type="number" min="0" max="100" value="${rep}" data-rep aria-label="${esc(t('mac.repeat'))}"><span>×</span></span></div></div>
      <div class="mc-f ${rep > 1 && !held ? '' : 'off'}"><span class="mc-fl">${t('mac.gapBetween')}</span><div class="mc-fv"><span class="set-unit"><input class="set-in" type="number" min="0" max="10000" value="${+a.actionRepeatDelay || 0}" data-repd aria-label="${esc(t('mac.gapBetween'))}"><span>ms</span></span></div></div>` : ''}
    <div class="mc-f end">${isDraft ? `<button type="button" class="btn small" data-cancel>${t('mac.cancel')}</button><button type="button" class="btn primary small" data-ok>${t('mac.add')}</button>`
      : `<button type="button" class="mc-del" data-del>${t('mac.removeShort')}</button>`}</div>
  </div>`;
}
function stepHtml(a, i, start, gapFrom) {
  const kind = KIND[a.actionType] || 'key', dead = gapFrom >= 0 && i >= gapFrom, open = openIdx === i;
  return `<li class="mc-step ${kind === 'delay' ? 'pause' : ''} ${open ? 'open' : ''} ${dead ? 'dead' : ''}" data-i="${i}" tabindex="0" draggable="true" aria-expanded="${open}" aria-label="${esc(`${t(`mac.kind.${kind}`)} ${nameOf(a)}`)}">
    <span class="mc-grip" aria-hidden="true">${GRIP}</span>
    <span class="mc-node" title="${esc(t(`mac.kind.${kind}`))}">${ICON[kind]}</span>
    <span class="mc-what">${valueHtml(a)}${badges(a)}${dead ? `<span class="mc-badge warn">${t('mac.skipped')}</span>` : ''}</span>
    <span class="mc-time">${kind === 'delay' ? '' : fmtS(start)}</span>
    <button type="button" class="mc-x" data-del tabindex="-1" aria-label="${esc(t('mac.remove'))}" title="${esc(t('mac.remove'))}">${XI}</button>
    ${open ? detailHtml(a, false) : ''}
  </li>`;
}
const draftHtml = (kind) => `<li class="mc-step draft open" data-draft>
    <span class="mc-grip"></span><span class="mc-node">${ICON[KIND[kind]]}</span>
    <span class="mc-what"><span class="mc-v new">${t('mac.newStep', { kind: t(`mac.kind.${KIND[kind]}`) })}</span></span><span class="mc-time"></span><span></span>
    ${detailHtml({ actionType: kind, actionDelay: 50, mousePositionAbsolute: true }, true)}
  </li>`;
const chips = () => ADD.map(([v, k]) => `<button type="button" class="mc-chip" data-addk="${v}">${ICON[k]}<span>${t(`mac.kind.${k}`)}</span></button>`).join('');

function editor(kind, a = {}) {
  const sel = (code, list) => `<span class="mc-pick"><input class="set-in mc-filter" type="search" placeholder="${esc(t('mac.search'))}" aria-label="${esc(t('mac.search'))}" data-filter>
    ${ui.select(Object.entries(list).sort((x, y) => x[1].localeCompare(y[1], undefined, { numeric: true })), String(code ?? ''), t(`mac.kind.${KIND[kind]}`), 'data-code size="1"')}</span>`;
  if (kind === 3 || kind === 9) return sel(a.actionCommand ?? Object.keys(names[kind])[0], names[kind]);
  if (kind === 5) return `<label class="set-unit"><input class="set-in" type="number" min="1" max="60000" value="${a.actionDelay || 50}" data-ms aria-label="${esc(t('mac.kind.delay'))}"><span>ms</span></label>`;
  if (kind === 6) return `<input class="set-in mc-text" type="text" value="${esc(a.actionText || '')}" maxlength="500" data-text placeholder="${esc(t('mac.textPh'))}" aria-label="${esc(t('mac.kind.text'))}">`;
  return `<span class="mc-xy"><span class="set-unit">X <input class="set-in" type="number" min="0" value="${a.mousePositionX || 0}" data-x aria-label="X"></span><span class="set-unit">Y <input class="set-in" type="number" min="0" value="${a.mousePositionY || 0}" data-y aria-label="Y"></span>
    <label class="mc-abs">${ui.toggle(a.mousePositionAbsolute !== false, t('mac.absolute'), 'data-abs')}<span>${t('mac.absolute')}</span></label></span>`;
}
function readEditor(root, kind, base = {}) {
  const a = { ...norm(base), actionType: kind };
  if (kind === 3 || kind === 9) a.actionCommand = +$('[data-code]', root).value;
  if (kind === 5) a.actionDelay = Math.round(+$('[data-ms]', root).value);
  if (kind === 6) {
    a.actionText = $('[data-text]', root).value;
    a.textDelayMs = Math.round(+$('[data-tdelay]', root).value); a.textDelayJitterMs = Math.round(+$('[data-tjit]', root).value || 0);
  }
  if (kind === 20) Object.assign(a, { mousePositionX: Math.round(+$('[data-x]', root).value), mousePositionY: Math.round(+$('[data-y]', root).value), mousePositionAbsolute: $('[data-abs]', root).checked });
  return a;
}
function wireFilter(root) {
  const f = $('[data-filter]', root), s = $('[data-code]', root); if (!f || !s) return;
  const all = [...s.options].map((o) => [o.value, o.text]);
  f.addEventListener('input', () => {
    const q = f.value.trim().toLowerCase(), cur = s.value;
    s.innerHTML = all.filter(([, n]) => !q || n.toLowerCase().includes(q)).map(([v, n]) => `<option value="${esc(v)}" ${v === cur ? 'selected' : ''}>${esc(n)}</option>`).join('');
  });
}

function renderMacro(m) {
  if (openFor !== m.id) { openIdx = null; draft = null; openFor = m.id; }
  const list = steps(m), starts = startTimes(list);
  if (openIdx !== null && openIdx >= list.length) openIdx = null;
  // first key that the drivers no longer reach (they run 0..n-1)
  const gapFrom = list.findIndex((a, i) => a.key !== i);
  const total = duration(list), used = usedBy(m.id);
  const rep = +m.repeat || 0, mode = rep < 0 ? 'loop' : rep > 1 ? 'n' : 'once';
  const empty = !list.length && draft === null;
  const menuOpen = !!document.querySelector('[data-menu]:not([hidden])');
  mount(`macro-${m.id}`, `
    <div class="dev-head"><h1>${esc(m.name)}</h1><div class="meta">${list.length ? `<span>${t('mac.steps', { n: list.length })}</span><span>${fmtS(total)}</span>` : ''}</div></div>
    <section class="mc-main">
      ${gapFrom >= 0 ? `<div class="cluster-note mc-gap" role="status"><span>${t('mac.gap')}</span><button type="button" class="btn small" data-repair>${t('mac.repair')}</button></div>` : ''}
      <div class="mc-bar">
        <button type="button" class="mc-rec" data-rec aria-pressed="false"><span class="dot" aria-hidden="true"></span><span data-rectext>${t('mac.record')}</span></button>
        <span class="mc-live" data-live hidden><span class="clock" data-rectime>0:00,0</span><span class="sep"></span><span data-reccount>${t('mac.steps', { n: 0 })}</span></span>
        <span class="mc-recinfo" data-recinfo role="status" aria-live="polite"></span>
        <span class="grow"></span>
        <div class="mc-more">
          <button type="button" class="mc-ico" data-more aria-haspopup="true" aria-expanded="${menuOpen}" aria-label="${esc(t('mac.more'))}" title="${esc(t('mac.more'))}"><svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><g fill="currentColor"><circle cx="12" cy="5.5" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="12" cy="18.5" r="1.6"/></g></svg></button>
          <div class="mc-menu" data-menu ${menuOpen ? '' : 'hidden'}>
            <div class="m-label">${t('mac.run')}</div>
            ${ui.seg([['once', t('mac.once')], ['n', t('mac.times')], ['loop', t('mac.loop')]], mode, t('mac.run'), 'data-mode')}
            <div class="field-row" ${mode === 'n' ? '' : 'hidden'} data-nrow>${t('mac.count')} <span class="set-unit"><input class="set-in" type="number" min="2" max="1000" value="${Math.max(2, rep)}" data-count aria-label="${esc(t('mac.count'))}"><span>×</span></span></div>
            <div class="field-row" ${mode === 'once' ? 'hidden' : ''} data-prow>${t('mac.between')} <span class="set-unit"><input class="set-in" type="number" min="0" max="60000" value="${+m.repeatDelay || 0}" data-between aria-label="${esc(t('mac.between'))}"><span>ms</span></span></div>
            <p class="small" data-runhint>${t(mode === 'loop' ? 'mac.loopHint' : 'mac.runHint')}</p>
            <hr>
            <button type="button" class="danger" data-delmacro>${t('mac.delete')}</button>
          </div>
        </div>
      </div>
      <div class="mc-panel ${empty ? 'is-empty' : ''}" data-panel>
        ${empty ? `<div class="mc-empty" data-empty>${ART}<h3>${t('mac.emptyTitle')}</h3><p>${t('mac.emptyText')}</p><div class="mc-chips">${chips()}</div></div>`
          : `<ol class="mc-line" data-steps aria-label="${esc(t('mac.timeline'))}">${list.map((a, i) => stepHtml(a, i, starts[i], gapFrom)).join('')}${draft !== null ? draftHtml(draft) : ''}</ol>`}
        <ol class="mc-line mc-recline" data-recsteps hidden></ol>
        ${empty ? '' : `<div class="mc-foot" data-foot><span class="mc-fl">${t('mac.addStep')}</span><div class="mc-chips">${chips()}</div></div>`}
      </div>
      <p class="mc-hint">${INFO}<span>${used.length ? esc(t('mac.usedList', { list: used.join(', ') })) : t('mac.unused')}</span></p>
    </section>`, 'single');

  const box = $('[data-steps]') || document.createElement('ol');
  let rec = null;   // running recording (see below): the steps do not react meanwhile
  const reload = async () => { await loadMacros(); rerenderNav(); const n = store.macros[m.id]; if (n) renderMacro(n); else go('#/macros'); };
  const rebuild = async (want) => { if (busy) return false; const ok = await apply(store.macros[m.id], want); await reload(); return ok; };
  const want = () => list.map(({ key, ...a }) => a);
  const rerender = () => renderMacro(store.macros[m.id]);
  const focusRow = (i) => requestAnimationFrame(() => $(`.mc-step[data-i="${i}"]`)?.focus());

  // add: a chip puts a draft step at the end of the line; Enter or "Hinzufügen" saves it, Esc cancels
  $$('[data-addk]').forEach((c) => c.addEventListener('click', () => {
    draft = +c.dataset.addk; openIdx = null; rerender();
    requestAnimationFrame(() => { const d = $('[data-draft]'); wireFilter(d); ($('[data-filter], input:not([type=checkbox])', d) || {}).focus?.(); d?.scrollIntoView({ block: 'nearest' }); });
  }));
  const draftLi = $('[data-draft]');
  if (draftLi) {
    wireFilter(draftLi);
    const save = async () => {
      const a = readEditor(draftLi, draft);
      const e = check(a, await loadScreen()); if (e) { toast(e, 'warn'); return; }
      const k = draft; draft = null;
      if (gapFrom < 0) { if (await act(post('/api/macro/newValue', valueBody(m.id, a)), t('mac.added'))) await reload(); else { draft = k; rerender(); } }
      else await rebuild([...want(), a]);
    };
    $('[data-ok]', draftLi).addEventListener('click', save);
    $('[data-cancel]', draftLi).addEventListener('click', () => { draft = null; rerender(); });
    draftLi.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' && !e.target.matches('select')) { e.preventDefault(); save(); }
      if (e.key === 'Escape') { e.preventDefault(); draft = null; rerender(); }
    });
  }
  $('[data-repair]')?.addEventListener('click', () => rebuild(want()));

  // a click on a step opens its settings below it; the × removes it
  box.addEventListener('click', (e) => {
    const li = e.target.closest('.mc-step[data-i]'); if (!li || busy || rec) return;
    const i = +li.dataset.i;
    if (e.target.closest('[data-del]')) { const w = want(); w.splice(i, 1); openIdx = null; rebuild(w); return; }
    if (e.target.closest('[data-detail]')) return;
    openIdx = openIdx === i ? null : i; draft = null; rerender(); focusRow(i);
  });
  box.addEventListener('keydown', (e) => {
    const li = e.target.closest('.mc-step[data-i]'); if (!li || e.target !== li || busy || rec) return;
    const i = +li.dataset.i;
    if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openIdx = openIdx === i ? null : i; rerender(); focusRow(i); return; }
    if (e.key === 'Escape' && openIdx === i) { openIdx = null; rerender(); focusRow(i); return; }
    if (e.key === 'Delete') { e.preventDefault(); const w = want(); w.splice(i, 1); openIdx = null; rebuild(w).then(() => focusRow(Math.min(i, list.length - 2))); return; }
    if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
      e.preventDefault();
      const j = i + (e.key === 'ArrowUp' ? -1 : 1); if (j < 0 || j >= list.length) return;
      const w = want(); [w[i], w[j]] = [w[j], w[i]]; if (openIdx === i) openIdx = j;
      rebuild(w).then(() => focusRow(j));
    }
  });
  // settings of the open step: the value is rebuilt in place, hold / repeat are changed directly (updateValue)
  const openLi = $('.mc-step.open[data-i]');
  if (openLi) wireFilter(openLi);
  let rt = null;
  box.addEventListener('change', (e) => {
    const li = e.target.closest('.mc-step[data-i]'); if (!li || busy || rec) return;
    const i = +li.dataset.i, a = { ...list[i] };
    if (e.target.matches('[data-code], [data-ms], [data-text], [data-x], [data-y], [data-abs]')) {
      const w = want(); w[i] = readEditor(li.querySelector('[data-detail]'), a.actionType, a);
      if (same(w[i], a)) return;
      return rebuild(w);
    }
    if (e.target.matches('[data-hold]')) a.actionHold = e.target.checked;
    else if (e.target.matches('[data-rep]')) a.actionRepeat = Math.max(0, Math.min(100, Math.round(+e.target.value || 0)));
    else if (e.target.matches('[data-repd]')) a.actionRepeatDelay = Math.max(0, Math.min(10000, Math.round(+e.target.value || 0)));
    else if (e.target.matches('[data-tdelay]')) a.textDelayMs = Math.max(TYPE_DELAY.min, Math.min(TYPE_DELAY.max, Math.round(+e.target.value || TYPE_DELAY.def)));
    else if (e.target.matches('[data-tjit]')) a.textDelayJitterMs = Math.max(0, Math.min(TYPE_JITTER.max, Math.round(+e.target.value || 0)));
    else return;
    clearTimeout(rt);
    rt = setTimeout(async () => {
      if (await act(post('/api/macro/updateValue', updateBody(m.id, list[i].key, a)), t('common.saved'))) await reload();
      else rerender();
    }, 150);
  });

  // moving steps: drag a step by its row
  let from = null;
  box.addEventListener('dragstart', (e) => {
    const li = e.target.closest('.mc-step[data-i]'); if (!li || busy || rec || e.target.closest('[data-detail]')) { e.preventDefault(); return; }
    from = +li.dataset.i; li.classList.add('dragging'); e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', String(from));
  });
  box.addEventListener('dragend', () => { $$('.mc-step', box).forEach((x) => x.classList.remove('dragging', 'drop-before', 'drop-after')); });
  box.addEventListener('dragover', (e) => {
    const li = e.target.closest('.mc-step[data-i]'); if (from === null || !li) return;
    e.preventDefault();
    const r = li.getBoundingClientRect(), after = e.clientY > r.top + r.height / 2;
    $$('.mc-step', box).forEach((x) => x.classList.remove('drop-before', 'drop-after'));
    li.classList.add(after ? 'drop-after' : 'drop-before');
  });
  box.addEventListener('drop', (e) => {
    const li = e.target.closest('.mc-step[data-i]'); if (from === null || !li) return;
    e.preventDefault();
    const r = li.getBoundingClientRect(); let to = +li.dataset.i + (e.clientY > r.top + r.height / 2 ? 1 : 0);
    const w = want(), [moved] = w.splice(from, 1); if (to > from) to--;
    w.splice(to, 0, moved); const f = from; from = null; openIdx = null;
    if (to !== f) rebuild(w);
  });

  // macro settings in the ⋮ menu (POST /api/macro/updateSettings): repeat -1 = until pressed again
  const menu = $('[data-menu]'), more = $('[data-more]');
  const closeMenu = (ev) => { if (ev && (menu.contains(ev.target) || more.contains(ev.target))) return; menu.hidden = true; more.setAttribute('aria-expanded', 'false'); document.removeEventListener('pointerdown', closeMenu, true); };
  more.addEventListener('click', () => {
    menu.hidden = !menu.hidden; more.setAttribute('aria-expanded', String(!menu.hidden));
    if (!menu.hidden) document.addEventListener('pointerdown', closeMenu, true); else document.removeEventListener('pointerdown', closeMenu, true);
  });
  if (!menu.hidden) document.addEventListener('pointerdown', closeMenu, true);
  menu.addEventListener('keydown', (e) => { if (e.key === 'Escape') { closeMenu(); more.focus(); } });
  const saveSettings = () => {
    const md = $('[data-mode] [aria-pressed="true"]', menu).dataset.v;
    const repeat = md === 'loop' ? -1 : md === 'n' ? Math.max(2, Math.round(+$('[data-count]', menu).value || 2)) : 0;
    const between = Math.max(0, Math.round(+$('[data-between]', menu).value || 0));
    $('[data-nrow]', menu).hidden = md !== 'n'; $('[data-prow]', menu).hidden = md === 'once';
    $('[data-runhint]', menu).textContent = t(md === 'loop' ? 'mac.loopHint' : 'mac.runHint');
    act(post('/api/macro/updateSettings', { macroId: +m.id, macroRepeat: repeat, macroRepeatDelay: between }), t('common.saved')).then((ok) => { if (ok) Object.assign(store.macros[m.id], { repeat, repeatDelay: between }); });
  };
  $('[data-mode]', menu).addEventListener('segchange', saveSettings);
  $$('[data-count], [data-between]', menu).forEach((x) => x.addEventListener('change', saveSettings));
  $('[data-delmacro]', menu).addEventListener('click', async () => {
    if (!confirm(used.length ? t('mac.deleteUsed', { name: m.name, n: used.length }) : t('mac.deleteConfirm', { name: m.name }))) return;
    if (await act(del('/api/macro/profile', { macroId: +m.id }))) { await loadMacros(); rerenderNav(); go('#/macros'); }
  });

  // recording in the browser: keys anywhere, mouse buttons in the panel, real pauses in between;
  // saved as steps when stopped (the backend has no recording of its own)
  const recBtn = $('[data-rec]'), panel = $('[data-panel]'), recList = $('[data-recsteps]'), info = $('[data-recinfo]'), live = $('[data-live]');
  let clock = null;
  const drawRec = () => {
    const at = startTimes(rec.steps).map((x) => x + total);   // continues after the existing steps
    recList.innerHTML = rec.steps.map((a, i) => { const k = KIND[a.actionType];
      return `<li class="mc-step rec ${k === 'delay' ? 'pause' : ''}"><span class="mc-grip"></span><span class="mc-node">${ICON[k]}</span><span class="mc-what">${valueHtml(a)}${badges(a)}</span><span class="mc-time">${k === 'delay' ? '' : fmtS(at[i])}</span><span></span></li>`; }).join('');
    $('[data-reccount]').textContent = t('mac.steps', { n: rec.steps.length });
    recList.lastElementChild?.scrollIntoView({ block: 'nearest' });
  };
  const pause = () => {
    const now = performance.now();
    if (rec.last !== null) { const ms = Math.min(60000, Math.round((now - rec.last) / 10) * 10); if (ms >= 20) rec.steps.push({ actionType: 5, actionDelay: ms }); }
    rec.last = now;
  };
  const MODS = new Set(['ControlLeft', 'ControlRight', 'ShiftLeft', 'ShiftRight', 'AltLeft', 'AltRight', 'MetaLeft', 'MetaRight']);
  const onKey = (e) => {
    e.preventDefault(); e.stopPropagation();
    if (e.repeat) return;
    const id = keyId(e.code);
    if (!id) { info.textContent = t('mac.recSkip', { key: e.key && e.key.length === 1 ? e.key.toUpperCase() : e.code }); return; }
    pause();
    // modifiers still down when another key goes down are held (key combination); the backend keeps them down
    // until the macro key is released
    for (const [code, idx] of rec.down) if (MODS.has(code)) rec.steps[idx].actionHold = true;
    rec.steps.push({ actionType: 3, actionCommand: id }); rec.down.set(e.code, rec.steps.length - 1);
    info.textContent = ''; drawRec();
    if (rec.steps.length >= 200) stopRec();
  };
  const onKeyUp = (e) => { e.preventDefault(); e.stopPropagation(); rec?.down.delete(e.code); };
  const onPtr = (e) => {
    if (e.target.closest('button, input, select, label, a')) return;
    const id = mouseId(e.button); if (!id) return;
    e.preventDefault(); pause(); rec.steps.push({ actionType: 9, actionCommand: id }); drawRec();
  };
  const noMenu = (e) => e.preventDefault();
  const detach = () => {
    window.removeEventListener('keydown', onKey, true); window.removeEventListener('keyup', onKeyUp, true);
    panel.removeEventListener('pointerdown', onPtr); panel.removeEventListener('contextmenu', noMenu);
    clearInterval(clock);
  };
  const startRec = () => {
    rec = { steps: [], last: null, down: new Map(), t0: performance.now() };
    draft = null; openIdx = null; $('[data-draft]')?.remove(); $('.mc-step.open')?.classList.remove('open'); $$('.mc-detail').forEach((d) => d.remove());
    recBtn.classList.add('on'); recBtn.setAttribute('aria-pressed', 'true'); $('[data-rectext]').textContent = t('mac.stop');
    panel.classList.add('recording'); recList.hidden = false; recList.innerHTML = ''; $('[data-empty]')?.setAttribute('hidden', '');
    live.hidden = false; info.textContent = t('mac.recOn');
    clock = setInterval(() => { $('[data-rectime]').textContent = fmtClock(performance.now() - rec.t0); }, 100);
    window.addEventListener('keydown', onKey, true); window.addEventListener('keyup', onKeyUp, true);
    panel.addEventListener('pointerdown', onPtr); panel.addEventListener('contextmenu', noMenu);
  };
  const stopRec = async () => {
    detach();
    const got = rec.steps.map((a) => norm(a)); rec = null;
    if (!got.length) { toast(t('mac.recNone'), 'warn'); rerender(); return; }
    if (await apply(store.macros[m.id], [...want(), ...got])) toast(t('mac.recSaved', { n: got.length }));
    await reload();
  };
  recBtn.addEventListener('click', () => (rec ? stopRec() : startRec()));
  // leaving the page ends a recording without saving
  window.addEventListener('hashchange', () => { if (rec) { detach(); rec = null; } }, { once: true });
}
