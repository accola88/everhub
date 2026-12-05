// SCUF Envision Pro key assignment, "Studio" view: under the drawing the categories of the OMEGA's and the mice's studio, here only
// what the Envision's driver carries out (scufenvisionproW TriggerKeyAssignment): controller buttons (type 4), keyboard keys (3),
// mouse buttons (9), media keys (1), EverHub's macros (10) and no function (0). DPI (2) and sniper (8) are in the driver's list of
// types but do nothing on the Envision, so they are not offered. EverHub carries the assignments out (virtual gamepad, keyboard and
// mouse), so they work while EverHub runs. The same request as the compact dock: /api/controller/updateKeyAssignment.
import { $, $$, esc, ui } from '../core.js';
import { t, tName } from '../i18n.js';
import { CAT_ICON, KA_ICON, inKey, inLabel, capOf, capOrder, capGroup, DI } from './keyboard.js';
import { PAD_IC, padCaps } from './omega-studio.js';
import { KEYS, GLY, CTL_ICON, factoryBody, isChanged, assignText } from './envision-common.js';

const CATS = [['pad', [4]], ['key', [3]], ['mouse', [9]], ['media', [1]], ['macro', [10]], ['off', [0]]];
const CAT_IC = { ...CAT_ICON, pad: PAD_IC };
const HOLD = new Set([1, 3, 4, 9]);   // types the driver keeps pressed while the button is held
// controller buttons in the groups of the OMEGA's studio (padCaps): d-pad, A B X Y, bumpers and triggers, stick presses, the middle.
// 130 "North (Y)" and 131 "West (X)" send the same as 145 (X) and 146 (Y) (inputmanager): offered once
const PAD_GROUPS = [['ka.pad.dpad', [141, 142, 143, 144]], ['ka.pad.face', [128, 129, 145, 146]], ['ka.pad.shoulder', [132, 133, 134, 135]],
  ['ka.pad.sticks', [139, 140]], ['ka.pad.middle', [136, 137, 138]]];
const SAME = { 130: 145, 131: 146 };

let openCat = null;
let catFor = null;   // the button the open category was chosen for

// box: the element under the drawing; r: the chosen row of keyRows (or null); lists: loadLists(d); caps: the keyboard list with
// the backend's names (valuesFor(3, { raw: true })); send(row, body, okText) stores, reset(row) gives the factory function back
export function renderStudio({ box, d, r, lists, caps, send, reset, redraw }) {
  const a = r?.a, changed = !!r && isChanged(r.bit, a), fb = factoryBody(r?.bit);
  // what the button does now: its own function, nothing (changed to "default"), or the factory function
  const now = !r ? null : a && !a.default ? { type: a.actionType, cmd: a.actionCommand, hold: !!a.actionHold }
    : changed ? { type: 0, cmd: 0, hold: false } : { type: fb.keyAssignmentType, cmd: fb.keyAssignmentValue, hold: fb.pressAndHold, none: fb.enabled };
  const offered = new Set(Object.keys(d.KeyAssignmentTypes || {}).map(Number));
  const cats = CATS.filter(([, ts]) => ts.some((x) => offered.has(x)));
  const catOf = (type) => cats.find(([, ts]) => ts.includes(type))?.[0];
  const id = r?.k ?? null;
  if (catFor !== id || !cats.some(([c]) => c === openCat)) { catFor = id; openCat = (now && !now.none && catOf(now.type)) || cats[0]?.[0]; }
  const norm = (type, v) => String(type === 4 ? SAME[v] ?? v : v);
  const isCur = (type, v) => !!now && !now.none && now.type === type && norm(type, now.cmd) === String(v);
  const btn = (type, v, label, icon = '') => `<button type="button" class="ka-btn" data-ka-type="${type}" data-ka-val="${esc(v)}" aria-pressed="${isCur(type, v)}">${icon}<span>${esc(label)}</span></button>`;

  let pane = '';
  if (openCat === 'pad') {
    // a controller button by the name of the Envision's button that has it from the factory (A, Steuerkreuz oben ...)
    const own = {};
    for (const [bit, { f }] of Object.entries(KEYS)) if (f[1] === 4) { const k = (d.KeyAssignment || {})[String(2 ** bit)]; if (k?.name) own[f[2]] = tName('cbtn', k.name); }
    const list = lists[4] || new Map();
    // the sign of the button (arrows, A B X Y, LB … RS), else its name; the full name in the tooltip
    const item = (c) => ({ attrs: `data-ka-type="4" data-ka-val="${c}"`, face: CTL_ICON(c) || `<span class="om-gt">${esc(list.get(String(c)))}</span>`,
      name: own[c] || list.get(String(c)), on: isCur(4, c) });
    const groups = PAD_GROUPS.map(([key, cmds]) => [key, cmds.filter((c) => list.has(String(c))).map((c) => ({ ...item(c), wide: key === 'ka.pad.middle' }))]);
    groups.push(['ka.cat.more', [...list.keys()].map(Number).filter((c) => !SAME[c] && !PAD_GROUPS.some(([, cmds]) => cmds.includes(c))).map(item)]);
    pane = padCaps(groups);
  } else if (openCat === 'key') {
    const groups = { basic: [], func: [], system: [], numpad: [] };
    caps.forEach(([v, n]) => { const g = capGroup(n); if (g) groups[g].push([v, n]); });
    Object.values(groups).forEach((l) => l.sort(capOrder));
    pane = `<div class="ka-search"><input class="set-in" type="search" placeholder="${esc(t('ka.search'))}" aria-label="${esc(t('ka.search'))}" data-ka-q></div>
      ${Object.entries(groups).filter(([, l]) => l.length).map(([g, l]) => `<details class="ka-group" open><summary>${t(`ka.g.${g}`)}</summary>
        <div class="ka-caps">${l.map(([v, n]) => `<button type="button" class="ka-cap" data-ka-type="3" data-ka-val="${esc(v)}" data-name="${esc(n.toLowerCase())}" title="${esc(n)}" aria-pressed="${isCur(3, v)}">${esc(capOf(n))}</button>`).join('')}</div></details>`).join('')}
      <p class="set-note" data-ka-none hidden>${t('ka.none')}</p>`;
  } else if (openCat === 'mouse' || openCat === 'media') {
    const type = openCat === 'mouse' ? 9 : 1;
    pane = `<div class="ka-btns grid">${[...(lists[type] || new Map())].map(([v, n]) => btn(type, v, inLabel(n), KA_ICON[inKey(n)] || '')).join('')}</div>`;
  } else if (openCat === 'macro') {
    const macros = [...(lists[10] || new Map())];
    pane = macros.length ? `<div class="ka-btns grid">${macros.map(([v, n]) => btn(10, v, n, CAT_ICON.macro)).join('')}</div><p class="ka-link"><a href="#/macros">${t('ka.editMacros')}</a></p>`
      : `<p class="set-note">${t('ka.noMacros')} <a href="#/macros/new">${t('ka.newMacro')}</a></p>`;
  } else if (openCat === 'off') {
    pane = `<div class="ka-btns grid">${btn(0, 0, t('ka.noFunction'), KA_ICON.t0)}</div>`;
  }

  // "press and hold": for the types the driver holds; a click on a new function takes what the switch shows
  const holdable = !!now && !now.none && HOLD.has(now.type);
  const holdNow = holdable ? now.hold : true;
  const title = openCat === 'pad' ? t('om.insp.pad') : t(`ka.cat.${openCat}`);
  const hint = { pad: 'om.st.hintPad', key: 'ka.hint.key', mouse: 'ka.hint.mouse', media: 'ka.hint.media', macro: 'ka.hint.macro', off: 'ka.hint.off' }[openCat];
  box.innerHTML = `
    <section class="ks-bottom ka-bottom envst" aria-label="${esc(t('nav.keys'))}">
      <div class="ka-head"><kbd class="ka-key om-kbd">${r ? GLY[r.id] || esc(r.name) : '–'}</kbd><span class="ka-now">${r ? esc(changed ? assignTextOf(now, lists) : t('om.standard')) : t('om.st.pick')}</span><span class="grow"></span>
        ${holdable ? `<label class="ka-opt">${ui.toggle(now.hold, t('keys.hold'), 'data-ka-hold')}<span>${t('keys.hold')}</span></label>` : ''}
        ${changed ? `<button type="button" class="ka-reset" data-ka-reset>${DI.reset}<span>${t('ka.toStandard')}</span></button>` : ''}</div>
      <nav class="ka-cats" aria-label="${esc(t('ka.cats'))}">${cats.map(([c]) => `<button type="button" class="ka-cat" data-ka-cat="${c}" aria-current="${c === openCat}">${CAT_IC[c] || ''}<span>${c === 'pad' ? t('om.insp.pad') : t(`ka.cat.${c}`)}</span></button>`).join('')}</nav>
      <div class="ka-pane ${r ? '' : 'is-off'}" ${r ? '' : 'inert'}>
        <div class="ka-ph"><h3>${title}</h3><p>${esc(t(hint, { key: r ? r.name : '–' }))}</p></div>
        ${pane}</div>
      <p class="envst-note">${t('env.st.note')}</p>
    </section>
    <style>${CSS}</style>`;

  $$('[data-ka-cat]', box).forEach((b) => b.addEventListener('click', () => { openCat = b.dataset.kaCat; redraw(); }));
  if (!r) return;
  const body = (type, v, hold) => ({ enabled: false, pressAndHold: HOLD.has(type) && hold, keyAssignmentType: type, keyAssignmentValue: +v || 0 });
  // a click on a function assigns it at once (as on the mouse's studio)
  $('.ka-pane', box).addEventListener('click', (e) => { const b = e.target.closest('[data-ka-type]'); if (b) send(r, body(+b.dataset.kaType, b.dataset.kaVal, holdNow)); });
  $('[data-ka-hold]', box)?.addEventListener('change', (e) => send(r, body(now.type, now.cmd, e.target.checked)));
  $('[data-ka-reset]', box)?.addEventListener('click', () => reset(r));
  const q = $('[data-ka-q]', box);
  q?.addEventListener('input', () => {
    const s = q.value.trim().toLowerCase(); let n = 0;
    $$('.ka-cap', box).forEach((c) => { const on = !s || c.dataset.name.includes(s) || c.textContent.toLowerCase().includes(s); c.hidden = !on; n += on; });
    $$('.ka-group', box).forEach((g) => { g.hidden = ![...g.querySelectorAll('.ka-cap')].some((c) => !c.hidden); });
    $('[data-ka-none]', box).hidden = n > 0;
  });
}

// the text of what the button does now (the lists of loadLists; a controller button by its short name)
function assignTextOf(now, lists) {
  if (!now.type) return t('ka.noFunction');
  const name = lists[now.type]?.get(String(now.cmd));
  return (now.type === 1 || now.type === 9) && name ? inLabel(name) : assignText({ default: false, actionType: now.type, actionCommand: now.cmd }, lists);
}

const CSS = `
  .envst { margin-top: 26px; }
  .envst .ka-key.om-kbd { display: inline-grid; place-items: center; min-height: 26px; }
  .envst-note { grid-column: 1 / -1; margin: 18px 0 0; color: var(--muted); font-size: 12px; }
  @media (max-width: 650px) {
    .envst { grid-template-columns: minmax(0, 1fr); gap: 12px; }
    .envst .ka-cats { display: flex; flex-wrap: wrap; }
    .envst .ka-pane { padding-left: 0; border-left: none; }
  }
`;
