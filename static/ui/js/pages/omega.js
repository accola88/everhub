// SCUF OMEGA (driver src/devices/scufomega): own pages on the user's line drawing static/ui/img/omega.svg
// (front + back, built by docs/modern-ui/devtools/gen_omega_svg.py). Writes go to the fork's /api/ui/omega/* routes.
// Live preview: the browser's Gamepad API (pressed buttons, sticks, L2/R2). G keys, paddles and S1/S2 send the
// function they are assigned to, so the browser cannot tell them apart.
import { $, $$, esc, ui, mount, act, poll } from '../core.js';
import { t } from '../i18n.js';
import { shownRgb } from '../effects.js';
import { api, post } from '../api.js';
import { fxIcon } from '../fxicons.js';
import { store, refreshDevice, refreshUiDevices, rerenderNav } from '../app.js';
import { head } from './device.js';
import { tbSec, DI } from './keyboard.js';
import { viewSwitchHtml, bindRgbViewSwitch, bindViewSwitch, isStudioView, viewPicker, viewDetails } from './view-style.js';
import { renderStudio, stopListening, busy as studioBusy, comboText } from './omega-studio.js';
import { profileOf, at, header, bindHeader, loadDrawing, placeDrawing, GLYPH, btnName, targetName, startLive, stopLive, psNote, applyLocks, ctrlKeyMem, CSS_COMMON } from './omega-common.js';

export const isOmega = (dev, d) => (d?.Template || dev?.template) === 'scufomega.html';

export function omegaSections(dev, d) {
  const s = [];
  if ((d.Leds || []).length) s.push({ id: 'light', label: t('nav.light') });
  if ((d.Remappable || []).length) s.push({ id: 'keys', label: t('nav.keys') });
  if (d.StickSensitivity || d.TriggerSensitivity) s.push({ id: 'sticks', label: t('om.nav.sticks') });
  // "Gerät" (added by the app for every device) shows the OMEGA's controller, power, audio and info settings
  s.push({ id: 'calib', label: t('om.nav.calib') });
  return s;
}

let cur = { dev: null, sec: null };
const again = () => render(cur);
const stops = [];   // cleanup of the open page (timers, animations)

export async function render({ dev, sec }) {
  const d = store.data[dev.serial] || {};
  stopLive(); stops.splice(0).forEach((f) => f());
  const current = cur = { dev, sec };
  const view = store.view;
  const onPage = () => cur === current && store.view === view;
  let stop;
  stop = poll(async () => {
    if (!onPage()) return stop?.();
    const next = await api.device(dev.serial).catch(() => null);
    if (!onPage() || !next || (next.Connected === d.Connected && next.StateLoading === d.StateLoading &&
      next.PlayStationMode === d.PlayStationMode &&
      next.ModeSwitch === d.ModeSwitch && next.OsSwitch === d.OsSwitch && next.Wired === d.Wired &&
      next.ControllerConnected === d.ControllerConnected && next.ControllerSerial === d.ControllerSerial)) return;
    store.data[dev.serial] = next;
    if (next.ControllerConnected && next.ControllerSerial &&
        !store.devices.some((device) => device.serial === next.ControllerSerial)) await refreshUiDevices();
    if (!onPage()) return;
    rerenderNav();
    await render(current);
  }, 1500);
  stops.push(stop);
  if (d.Connected === false) { mount(`om-${dev.serial}-off`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1">${t('ct.offline')}</p>`); return; }
  if (d.StateLoading) { mount(`om-${dev.serial}-connected`, `${head(dev)}<p class="empty-note" style="grid-column:1/-1" role="status">${t('om.stateLoading')}</p>`); return; }
  const ctx = { dev, d, again, onStop: (f) => stops.push(f) };
  if (d.IsReceiver) return (await import('./omega-sys.js')).renderReceiver(ctx);
  if (sec === 'light') return renderLight(ctx);
  if (sec === 'sticks') return (await import('./omega-sticks.js')).renderSticks(ctx);
  if (sec === 'system' || sec === 'device') return (await import('./omega-sys.js')).renderSystem(ctx);
  if (sec === 'calib') return (await import('./omega-sys.js')).renderCalib(ctx);
  return renderKeys(ctx);
}

/* ------------------------------------------------------------- key assignment ------------------------------------------------------------- */
const VB_KEYS = { x: -310, y: 70, w: 2680, h: 980 };
// button -> anchor on the drawing (a), end of the line next to the label (l) and the side the label sits on
// ('l' left of the line end, 'r' right of it, 't' above, 'b' below). Lines run straight from the label, then
// diagonally to the edge of the button. Back view coordinates include DX; it shows the controller from behind (left half = R1/R2,
// right half = L1/L2), P1-P4 from left to right as seen.
const CALL = {
  18: { a: [149, 300], l: [-24, 222], s: 'l' }, 11: { a: [313, 590], l: [-24, 615], s: 'l' },
  // G1-G5: fanning out below the controller
  24: { a: [354, 681], l: [170, 945], s: 'b', fan: true }, 25: { a: [443.6, 681], l: [351, 945], s: 'b', fan: true },
  26: { a: [532.5, 681], l: [532.5, 945], s: 'b' }, 27: { a: [621.5, 681], l: [714, 945], s: 'b', fan: true }, 28: { a: [711, 681], l: [895, 945], s: 'b', fan: true },
  // one row above the front: L1, touchpad, square, R1
  29: { a: [532, 246], l: [532, 160], s: 't' }, 5: { a: [758, 364.5], l: [758, 160], s: 't' },
  9: { a: [251, 227], l: [165, 160], s: 't' }, 12: { a: [814, 227], l: [900, 160], s: 't' },
  19: { a: [916, 300], l: [1089, 222], s: 'r' }, 6: { a: [851.3, 331.3], l: [1089, 320], s: 'r' }, 7: { a: [915.8, 394], l: [1089, 394], s: 'r' },
  8: { a: [851.3, 457], l: [1089, 470], s: 'r' }, 14: { a: [752, 590], l: [1089, 615], s: 'r' },
  13: { a: [1539, 312], l: [1480, 160], s: 't' }, 10: { a: [2194, 312], l: [2253, 160], s: 't' },
  20: { a: [1603, 720], l: [1603, 905], s: 'b' }, 21: { a: [1710, 657], l: [1740, 905], s: 'b' },
  22: { a: [2023, 657], l: [1993, 905], s: 'b' }, 23: { a: [2130, 720], l: [2130, 905], s: 'b' },
  // PS, Create, Options and Profile: the firmware fixes them, so they show as greyed (fixed) buttons – unless the controller
  // lists them as remappable. Their routes are given point by point (label end first): Create and Options step up from their
  // pills beside the touchpad (the square's line and label rule out the straight way for Options), PS and Profile (hemmed in by
  // sticks, touchpad and G keys) slip down through the gaps of the G row into the free spaces beside G3
  15: { a: [337.8, 273], l: [352, 190], s: 'r', pts: [[352, 190], [337.8, 190], [337.8, 273]] },
  16: { a: [727.2, 273], l: [713, 190], s: 'l', pts: [[713, 190], [727.2, 190], [727.2, 273]] },
  0: { a: [513.5, 543], l: [487.5, 745], s: 'b', pts: [[487.5, 745], [487.5, 569], [513.5, 543]] },
  17: { a: [545, 610.5], l: [577.5, 745], s: 'b', pts: [[577.5, 745], [577.5, 643], [545, 610.5]] }
};
// the d-pad: one line from its centre to a bracket that holds the four directions
const DPAD = { a: [161, 394], x: -10, rows: { 2: 296, 1: 358, 3: 420, 4: 482 } };
function route({ a: [ax, ay], l: [lx, ly], s, fan, pts }) {
  if (pts) return pts.map((p) => p.join(',')).join(' ');
  // G1-G5: a short drop from the key, then slanting out to the label (fans out below the controller)
  if (fan) return `${lx},${ly} ${lx},${ly - 26} ${ax},${ay + 44} ${ax},${ay}`;
  if (s === 'l' || s === 'r') {
    const dy = Math.abs(ly - ay), ex = s === 'l' ? Math.max(lx + 12, ax - dy) : Math.min(lx - 12, ax + dy);
    return `${lx},${ly} ${ex},${ly} ${ax},${ay}`;
  }
  const dx = Math.abs(lx - ax), ey = s === 't' ? Math.max(ly + 12, ay - dx) : Math.min(ly - 12, ay + dx);
  return `${lx},${ly} ${lx},${ey} ${ax},${ay}`;
}
const AUDIO_TARGETS = [129, 130, 131, 132, 133, 134];
const assignOf = (d, b) => at(d.KeyAssignments, profileOf(d), b);
// the controller stores its factory layout as "gamepad target = the button itself": that counts as default
const isChanged = (b, a) => !!a && !!a.Type && !(a.Type === 1 && a.Target === b);
function assignText(a, b) {
  if (!isChanged(b, a)) return t('om.standard');
  if (a.Type === 1) return targetName(a.Target);
  if (a.Type === 2) return comboText(a);
  if (a.Type === 3) return t('om.macro', { n: (a.Macro || []).length });
  return '?';
}
let selBtn = null;
const PAD_TARGETS = [2, 4, 1, 3, 6, 7, 5, 8, 9, 10, 11, 12, 13, 14, 15, 16];
const PS_PAD_TARGETS = PAD_TARGETS.filter((target) => target <= 14);

async function renderKeys({ dev, d, again }) {
  const svgText = await loadDrawing();
  const remap = new Set(d.Remappable || []);
  const ps = d.PlayStationMode;
  const padTargets = ps ? PS_PAD_TARGETS : PAD_TARGETS;
  const mem = ctrlKeyMem.get(dev.serial);
  if (mem !== null) selBtn = mem === '' ? null : +mem;
  if (selBtn !== null && !remap.has(selBtn)) selBtn = null;
  const vb = VB_KEYS, pos = (x, y) => `left:${((x - vb.x) / vb.w) * 100}%;top:${((y - vb.y) / vb.h) * 100}%`;
  // labels: only the sign; a changed button shows its new function next to it
  const label = (b, x, y, s) => {
    // short names on the picture (Leiser, Mikro aus, Kreis ...), the full one in the tooltip and below
    const as = assignOf(d, b), short = as?.Type === 1 && t(`om.c.${as.Target}`) !== `om.c.${as.Target}` ? t(`om.c.${as.Target}`) : null;
    const txt = isChanged(b, as) ? short || assignText(as, b) : '';
    return `<button type="button" class="om-lab s-${s} ${txt ? 'changed' : ''}" data-box="${b}" style="${pos(x, y)}"
      title="${esc(`${btnName(b)}: ${assignText(as, b)}`)}" aria-label="${esc(`${btnName(b)}: ${assignText(as, b)}`)}"><span class="om-lab-g">${GLYPH[b] || esc(btnName(b))}</span><span class="om-lab-t">${b === 10 || b === 13 ? '<span data-live></span>' : ''}${txt ? `<span class="om-as">${s === 'r' ? '<span class="om-dash">–</span>' : ''}${esc(txt)}${s === 'l' ? '<span class="om-dash">–</span>' : ''}</span>` : ''}</span></button>`;
  };
  // a button of the drawing the controller does not list as remappable is fixed: greyed, no click, not part of the dock
  const fixedLabel = (b, x, y, s) => {
    const tip = t('om.fixedTip', { name: btnName(b) });
    return `<span class="om-lab fixed s-${s}" data-box="${b}" style="${pos(x, y)}" role="img" title="${esc(tip)}" aria-label="${esc(tip)}"><span class="om-lab-g">${b === 17 ? `<span class="om-gt">${esc(t('om.profile'))}</span>` : GLYPH[b] || esc(btnName(b))}</span></span>`;
  };
  const drawn = remap.size || ps ? Object.entries(CALL) : [];
  const fixed = drawn.filter(([b]) => !remap.has(+b)).map(([b]) => +b);
  const labels = drawn.map(([b, c]) => (remap.has(+b) ? label(+b, c.l[0], c.l[1], c.s) : fixedLabel(+b, c.l[0], c.l[1], c.s))).join('')
    + Object.entries(DPAD.rows).filter(([b]) => ps || remap.has(+b)).map(([b, y]) => (remap.has(+b) ? label : fixedLabel)(+b, DPAD.x - 14, y, 'l')).join('');
  // only the line of the chosen or pressed button is shown (CSS_KEYS); each d-pad direction has the whole way to the pad
  const lines = drawn.map(([b, c]) => `<polyline class="om-line${remap.has(+b) ? '' : ' fixed'}" data-line="${b}" points="${route(c)}"/>`).join('')
    + (remap.has(1) || ps ? Object.entries(DPAD.rows).map(([b, y]) => `<polyline class="om-line${remap.has(+b) ? '' : ' fixed'}" data-line="${b}" points="${DPAD.x - 14},${y} ${DPAD.x},${y} ${DPAD.x},${DPAD.a[1]} ${DPAD.a.join(',')}"/>`).join('') : '');

  const studio = isStudioView();
  stops.push(stopListening);
  mount(`om-${dev.serial}-keys`, `
    ${header(dev, d, true, viewSwitchHtml())}
    <div class="hero om-hero">
      <div class="om-stage om-keys" data-stage style="--om-key-ratio:${vb.w} / ${vb.h}">${svgText || ''}<div class="om-key-labels">${labels}</div></div>
      <span class="hint">${t('om.hint')} ${fixed.length ? `${t('om.hintFixed')} ` : ''}<span class="om-live" data-live-state>${t('om.live.wait')}</span></span>
    </div>
    <div data-tb class="om-tb"></div>
    <style>${CSS_COMMON}${CSS_KEYS}</style>`, 'wide kb-page om-page');

  bindHeader(dev, d, again);
  bindViewSwitch(again);
  applyLocks(d);
  const stage = $('[data-stage]'), svg = placeDrawing(stage, vb);
  svg?.removeAttribute('width');
  svg?.removeAttribute('height');
  svg?.insertAdjacentHTML('beforeend', `<g class="om-lines">${lines}</g>`);
  // onOk runs once the controller has taken the assignment; a reply after another page was opened draws nothing
  const send = async (assignment, button = selBtn, onOk) => {
    if (!remap.has(button)) return;
    const ok = await act(post('/api/ui/omega/remap', { deviceId: dev.serial, profile: profileOf(d), button, assignment }), assignment.Type ? t('keys.saved') : t('keys.resetDone'));
    if (ok) { onOk?.(); await refreshDevice(dev.serial); }
    if (stage.isConnected) again();
  };

  // the dock below, in the line of the keyboard pages: button | function (standard / controller button / audio) | reset, save
  const toolbar = () => {
    const box = $('[data-tb]'); if (!box) return;
    // "Studio": controller buttons, audio, keyboard keys and macros in the categories of the keyboard and mouse studio (omega-studio.js)
    if (studio) return renderStudio({ box, d, serial: dev.serial, profile: profileOf(d), sel: selBtn, assign: (b) => assignOf(d, b), isChanged, assignText, send, ps, padTargets, audioTargets: AUDIO_TARGETS, redraw: toolbar });
    const a = selBtn !== null ? assignOf(d, selBtn) : null, changed = selBtn !== null && isChanged(selBtn, a);
    const savedTarget = a && a.Type === 1 ? a.Target : selBtn !== null && selBtn <= 16 ? selBtn : 2;
    const target = ps && !padTargets.includes(savedTarget) ? padTargets[0] : savedTarget;
    const kind = target >= 129 ? 2 : 1;
    const values = (k) => (k === 2 ? AUDIO_TARGETS : padTargets).map((v) => [v, targetName(v)]);
    const sign = (b, a) => (a && a.Type === 1 && GLYPH[a.Target] ? GLYPH[a.Target] : `<span class="om-ct">${esc(assignText(a, b))}</span>`);
    const chips = [...remap].filter((b) => isChanged(b, assignOf(d, b))).map((b) => `<span class="kb-chip om-chip ${b === selBtn ? 'sel' : ''}"><button type="button" class="kb-chip-main" data-edit="${b}" title="${esc(`${btnName(b)} – ${assignText(assignOf(d, b), b)}`)}" aria-label="${esc(`${btnName(b)} – ${assignText(assignOf(d, b), b)}`)}"><b>${b >= 25 && b <= 27 ? `<span class="om-gt">G${b - 23}</span>` : GLYPH[b] || esc(btnName(b))}</b><span class="om-dash">–</span><span class="om-cs">${sign(b, assignOf(d, b))}</span></button>
      <button type="button" class="kb-chip-x" data-chip-reset="${b}" aria-label="${esc(t('keys.reset'))}: ${esc(btnName(b))}" title="${esc(t('keys.reset'))}">×</button></span>`);
    box.innerHTML = `
      <section class="kb-toolbar" aria-label="${esc(t('nav.keys'))}">
        <div class="kd-sec" role="group"><div class="kd-row"><kbd class="kd-kbd om-kbd">${selBtn !== null ? GLYPH[selBtn] || esc(btnName(selBtn)) : '–'}</kbd></div></div>
        ${tbSec(DI.func, t('keys.function'), `<label class="kd-inline" title="${esc(t('keys.default'))}">${ui.toggle(!changed, t('keys.default'), 'data-a-default')}<span>${t('keys.std')}</span></label>
          <span class="kd-assign" data-a-assign>${ps ? '' : ui.select([[1, t('om.insp.pad')], [2, t('om.insp.audio')]], kind, t('keys.action'), 'data-a-type')}<span data-a-val>${ui.select(values(kind), target, t('keys.value'), 'data-a-value')}</span></span>`)}
        <div class="kd-sec kd-end" role="group" aria-label="${esc(t('keys.save'))}"><div class="kd-row">
          <button type="button" class="btn kd-icon" data-a-reset aria-label="${esc(t('keys.reset'))}" title="${esc(t('keys.reset'))}">${DI.reset}</button>
          <button type="button" class="btn primary kd-icon" data-a-save aria-label="${esc(t('keys.save'))}" title="${esc(t('keys.save'))}">${DI.save}</button>
        </div></div>
      </section>
      ${chips.length ? `<div class="kb-chips" aria-label="${esc(t('keys.changed'))}"><span class="kd-chips-label">${t('keys.changed')}</span>${chips.join('')}</div>` : ''}`;
    const defT = $('[data-a-default]', box), assignBox = $('[data-a-assign]', box);
    const syncDef = () => { assignBox.classList.toggle('is-off', defT.checked); assignBox.inert = defT.checked; };
    defT.addEventListener('change', syncDef); syncDef();
    $('[data-a-type]', box)?.addEventListener('change', (e) => { const k = +e.target.value; $('[data-a-val]', box).innerHTML = ui.select(values(k), values(k)[0][0], t('keys.value'), 'data-a-value'); });
    $('[data-a-save]', box).addEventListener('click', () => send(defT.checked ? { Type: 0 } : { Type: 1, Target: +$('[data-a-value]', box).value }));
    $('[data-a-reset]', box).addEventListener('click', () => send({ Type: 0 }));
    $$('[data-edit]', box).forEach((c) => c.addEventListener('click', () => select(+c.dataset.edit, false)));
    $$('[data-chip-reset]', box).forEach((c) => c.addEventListener('click', () => send({ Type: 0 }, +c.dataset.chipReset)));
    // no button chosen: function, reset and save wait for one
    if (selBtn === null) $$('.kb-toolbar .kd-sec', box).forEach((sec, i) => { if (i > 0) { sec.inert = true; sec.classList.add('is-off'); } });
  };
  // choose a button: by clicking it or its sign, or by pressing it on the controller
  const select = (b, toggle = true) => {
    if (b !== null && !remap.has(b)) return;
    if (toggle && b === selBtn) b = null;
    selBtn = b;
    ctrlKeyMem.set(dev.serial, b === null ? '' : String(b));
    $$('.sel', stage).forEach((el) => el.classList.remove('sel'));
    if (b !== null) stage.querySelectorAll(`[data-btn="${b}"], [data-box="${b}"], [data-line="${b}"]`).forEach((el) => el.classList.add('sel'));
    toolbar();
  };
  if (svg) svg.querySelectorAll('.btn').forEach((el) => { const b = +el.dataset.btn; if (!remap.has(b)) el.classList.add('fixed'); else el.addEventListener('click', () => select(b)); });
  $$('button[data-box]').forEach((el) => el.addEventListener('click', () => select(+el.dataset.box)));
  select(selBtn, false);
  // a press on the controller chooses its button, not while this computer's keyboard is being captured or recorded
  startLive({ stage, svg, serial: dev.serial, onPress: (b) => { if (b !== selBtn && !studioBusy()) select(b, false); } });
}

const CSS_KEYS = `
  .om-hero { padding-bottom: 8px; }
  .om-keys .btn { cursor: pointer; transition: color .12s; }
  .om-keys .btn.fixed { cursor: default; }
  .om-keys .btn:not(.fixed):hover { color: #fff; }
  .om-keys .btn.sel, .om-keys .btn.sel * { color: var(--accent-hi); }
  .om-keys .btn.paddle .fillable, .om-keys .btn.trigger .fillable, .om-keys .btn.bumper .fillable { pointer-events: all; }
  .om-keys path.btn { pointer-events: visibleStroke; }
  /* the whole button takes the click, not only its outline; legends and light bar lie on top without catching it */
  .om-keys g.btn:not(.fixed) * { pointer-events: all; }
  .om-keys #legenden, .om-keys #lichtleiste, .om-keys #legenden *, .om-keys #lichtleiste * { pointer-events: none; }
  .om-keys g.btn:not(.fixed) .hit { pointer-events: stroke; }
  .om-keys rect.btn, .om-keys circle.btn { pointer-events: all; fill: transparent; }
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
  /* fixed buttons (PS, Create, Options, Profile): greyed, dashed faint line, no hover and no click; they still light up while pressed */
  .om-lab.fixed { cursor: default; color: rgba(240, 240, 238, .4); }
  .om-lab.fixed:hover { color: rgba(240, 240, 238, .4); }
  .om-lab.fixed .om-gt { font-size: 11.5px; letter-spacing: .05em; }   /* a little smaller: Create and Options stay clear of each other on narrower windows */
  .om-lab.fixed.on .om-lab-g { color: #fff; filter: drop-shadow(0 0 6px rgba(106, 126, 240, 1)); }
  .om-line.fixed { stroke-opacity: .22; stroke-dasharray: 3 4; }
  .om-line.fixed.on { stroke: var(--accent-hi); stroke-opacity: 1; stroke-width: 1.7; stroke-dasharray: none; }
  /* lines: only the one of the chosen button (or of a button pressed on the controller), it fades in, like on the mouse pages */
  .om-keys .om-line:not(.sel, .on) { display: none; }
  .om-keys .om-line { animation: om-line-in .25s var(--ease, ease-out); }
  @keyframes om-line-in { from { opacity: 0; } }
  /* Create and Options sit between the touchpad's line and each other: on a narrow drawing there is no room for them, the others stay */
  .om-keys { container-type: inline-size; aspect-ratio: var(--om-key-ratio); }
  @container (max-width: 800px) { .om-lab.fixed.s-l, .om-lab.fixed.s-r, .om-line.fixed[data-line="15"], .om-line.fixed[data-line="16"] { display: none; } }
  .om-tb { grid-column: 1 / -1; margin-top: 2px; }
  .om-tb > .om-ps { max-width: none; padding: 0 0 12px; text-align: center; }
  /* the room sits between the controller and hint + dock: the hint belongs to the dock */
  .om-keys + .hint { margin-top: 58px; }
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
  /* subtle separator between a button and its new function */
  .om-dash { margin: 0 .45em; color: var(--muted); font-weight: 400; }
  .om-lab .om-dash { color: rgba(240, 240, 238, .35); }
  .om-kbd .om-gt { font-size: 12px; line-height: 18px; letter-spacing: .05em; }
  @media (max-width: 940px) {
    .om-keys { aspect-ratio: auto; }
    .om-keys > svg { position: static; display: block; height: auto; overflow: hidden; }
    .om-keys .om-lines { display: none; }
    .om-key-labels { display: flex; flex-wrap: wrap; justify-content: center; gap: 5px 9px; }
    .om-key-labels .om-lab { position: static; transform: none; }
    .om-key-labels .om-lab.fixed.s-l, .om-key-labels .om-lab.fixed.s-r { display: inline-flex; }
    .om-key-labels .om-lab.s-t, .om-key-labels .om-lab.s-b { flex-direction: row; }
    .om-keys + .hint { margin-top: 20px; }
    .om-tb .kb-toolbar > .kd-sec, .om-tb .kd-row { flex-wrap: wrap; justify-content: center; min-width: 0; }
  }
`;

/* ---------------------------------------------------------------- lighting ---------------------------------------------------------------- */
const VB_FRONT = { x: 40, y: 215, w: 990, h: 670 };      // the whole front; only G1-G5 legends and the light strip light up
const FX = [0, 1, 2, 3, 4, 5, 6, 7];
const FX_ICONS = ['off', 'static', 'watercolor', 'colorpulse', 'colorshift', 'rainbow', 'rainbowwave', 'wave'];
const RGBc = (c) => [c?.Red ?? 0, c?.Green ?? 0, c?.Blue ?? 0];
const hex = ([r, g, b]) => `#${[r, g, b].map((v) => Math.round(v).toString(16).padStart(2, '0')).join('')}`;
const unhex = (h) => ({ Red: parseInt(h.slice(1, 3), 16), Green: parseInt(h.slice(3, 5), 16), Blue: parseInt(h.slice(5, 7), 16) });
const hsv = (h, s = 1, v = 1) => { const f = (n) => { const k = (n + h / 60) % 6; return v - v * s * Math.max(0, Math.min(k, 4 - k, 1)); }; return [f(5) * 255, f(3) * 255, f(1) * 255]; };
const mix = (a, b, f) => a.map((v, i) => v + (b[i] - v) * f);
// LED position from left (0) to right (1) for waves
const LEDX = [0, .25, .5, .75, 1, .04, .22, .4, .6, .78, .96];
// preview of the controller's effects (approximation of the firmware animation)
function fxColor(e, led, time) {
  const sp = [0.45, 1, 2][e.Speed] ?? 1, x = LEDX[led] ?? 0, dir = e.Direction ? -1 : 1, two = e.ColorMode === 2;
  switch (e.Type) {
    case 1: return RGBc(e.Color);
    case 2: return hsv((time * 25 * sp + x * 90 + Math.sin(time * sp + led) * 30) % 360, .65);
    case 3: { const ph = time * sp * 0.8, n = Math.floor(ph), f = Math.sin((ph - n) * Math.PI) ** 2; const c = two ? RGBc(n % 2 ? e.Color2 : e.Color1) : hsv((n * 67) % 360); return c.map((v) => v * f); }
    case 4: { const f = (Math.sin(time * sp * 1.2) + 1) / 2; return two ? mix(RGBc(e.Color1), RGBc(e.Color2), f) : hsv((time * 40 * sp) % 360); }
    case 5: return hsv((time * 60 * sp) % 360);
    case 6: return hsv(((time * 80 * sp - dir * x * 220) % 360 + 360) % 360);
    case 7: { const w = ((time * sp * 0.5) % 1.6) - 0.3, dd = Math.abs((dir > 0 ? x : 1 - x) - w); return hsv((time * 20) % 360, .55, Math.max(.08, 1 - dd * 3)); }
    default: return null;
  }
}
let draft = null;   // lighting being edited: { serial, profile, effect }

async function renderLight({ dev, d, again, onStop }) {
  const route = location.hash;
  const svgText = await loadDrawing();
  if (location.hash !== route) return;
  const p = profileOf(d), saved = (d.Lighting || {})[p] || { Type: 1, Speed: 1, Color: { Red: 255, Green: 255, Blue: 255 }, Leds: d.Leds || [] };
  if (!draft || draft.serial !== dev.serial || draft.profile !== p) draft = { serial: dev.serial, profile: p, effect: JSON.parse(JSON.stringify(saved)) };
  const e = draft.effect;
  e.Leds ||= [];
  const types = (d.EffectTypes || FX).filter((x) => FX.includes(x));
  const dirty = JSON.stringify(e) !== JSON.stringify(saved);
  const all = d.Leds || [], gk = all.filter((l) => l < 5), bar = all.filter((l) => l >= 5);
  const hasSet = (l) => l.length && l.every((x) => e.Leds.includes(x)) && e.Leds.length === l.length;
  // one list under the controller, like the "Gerät" pages: effect, colours, speed, direction, which parts, brightness
  const colorRows = e.Type === 1 ? [ui.set(t('om.l.color'), ui.color(hex(RGBc(e.Color)), t('om.l.color'), '', 'data-l-col="Color"'))]
    : e.Type === 3 || e.Type === 4 ? [ui.set(t('om.l.colors'), ui.seg([[0, t('om.l.random')], [2, t('om.l.two')]], e.ColorMode === 2 ? 2 : 0, t('om.l.colors'), 'data-l-mode')),
      ...(e.ColorMode === 2 ? [ui.set(t('om.l.color1'), ui.color(hex(RGBc(e.Color1)), t('om.l.color1'), '', 'data-l-col="Color1"')), ui.set(t('om.l.color2'), ui.color(hex(RGBc(e.Color2)), t('om.l.color2'), '', 'data-l-col="Color2"'))] : [])] : [];
  const rows = [
    viewPicker(types.map((x) => [x, t(`om.fx.${x}`)]), e.Type, t('light.effect'), 'data-l-type', { icon: (id) => fxIcon(FX_ICONS[id]) }),
    ...colorRows,
    [2, 3, 4, 5, 6, 7].includes(e.Type) ? ui.set(t('om.l.speed'), ui.seg([[0, t('om.l.slow')], [1, t('om.l.mid')], [2, t('om.l.fast')]], e.Speed ?? 1, t('om.l.speed'), 'data-l-speed')) : '',
    ui.set(t('light.brightness'), ui.slider(0, 100, +d.Brightness || 0, t('light.brightness'), ' %', 1, 'data-l-bright'))
  ];
  const advanced = [
    [6, 7].includes(e.Type) ? ui.set(t('om.l.dir'), ui.seg([[0, t('om.l.right')], [1, t('om.l.left')]], e.Direction ? 1 : 0, t('om.l.dir'), 'data-l-dir')) : '',
    e.Type ? ui.set(t('om.l.leds'), ui.seg([['all', t('om.l.all')], ['g', t('om.l.gkeys')], ['bar', t('om.l.bar')]], hasSet(all) ? 'all' : hasSet(gk) ? 'g' : hasSet(bar) ? 'bar' : '', t('om.l.leds'), 'data-l-leds'), t('om.l.ledsHint')) : ''
  ].join('');
  mount(`om-${dev.serial}-light`, `
    ${header(dev, d, true, viewSwitchHtml())}
    <div class="hero"><div class="om-stage om-front" data-stage style="aspect-ratio:${VB_FRONT.w} / ${VB_FRONT.h}">${svgText || ''}</div></div>
    <section class="om-light rgb-controls" data-lock="lighting">
      <h2 class="section-title">${t('nav.light')}</h2>
      ${psNote(d, 'lighting')}
      <div class="set-list">${rows.join('')}</div>
      ${advanced ? viewDetails(t('light.advanced'), `<div class="set-list">${advanced}</div>`) : ''}
      <div class="om-light-f">
        <button type="button" class="om-icb" data-l-reset aria-label="${esc(t('om.discard'))}" title="${esc(t('om.discard'))}" ${dirty ? '' : 'disabled'}>${DI.reset}</button>
        <button type="button" class="om-icb save" data-l-save aria-label="${esc(t('paint.apply'))}" title="${esc(t('paint.apply'))}" ${dirty ? '' : 'disabled'}>${DI.save}</button>
      </div>
    </section>
    <style>${CSS_COMMON}${CSS_LIGHT}</style>`, 'wide om-page');
  bindHeader(dev, d, again);
  bindRgbViewSwitch();
  applyLocks(d);
  const stage = $('[data-stage]'), svg = stage && placeDrawing(stage, VB_FRONT, { back: false });
  const leds = svg ? $$('.led', svg) : [];
  const set = (k, v) => { e[k] = v; again(); };
  $('[data-l-type]')?.addEventListener('change', (ev) => { e.Type = +ev.target.value; if (e.Type && !e.Leds.length) e.Leds = [...all]; again(); });
  $('[data-l-speed]')?.addEventListener('segchange', (ev) => set('Speed', +ev.detail));
  $('[data-l-dir]')?.addEventListener('segchange', (ev) => set('Direction', +ev.detail));
  $('[data-l-mode]')?.addEventListener('segchange', (ev) => set('ColorMode', +ev.detail));
  $('[data-l-leds]')?.addEventListener('segchange', (ev) => set('Leds', ev.detail === 'all' ? [...all] : ev.detail === 'g' ? [...gk] : [...bar]));
  $$('[data-l-col]').forEach((c) => {
    c.addEventListener('input', () => { e[c.dataset.lCol] = unhex(c.value); c.parentElement.style.background = c.value; });
    c.addEventListener('change', () => again());
  });
  $('[data-l-bright]')?.addEventListener('change', async (ev) => { if (await act(api.setBrightness(dev.serial, +ev.target.value))) await refreshDevice(dev.serial); });
  $('[data-l-reset]')?.addEventListener('click', () => { draft = null; again(); });
  $('[data-l-save]')?.addEventListener('click', async () => {
    if (await act(post('/api/ui/omega/lighting', { deviceId: dev.serial, profile: p, effect: e }))) { await refreshDevice(dev.serial); draft = null; }
    again();
  });
  // preview on the drawing, the swatches of the list and the chip of the card: 30 frames a second for the moving
  // effects, 10 for off / static (the colour only changes while it is edited); a LED is only touched when its colour changed
  let raf = 0, lastT = 0;
  const t0 = performance.now(), bright = () => (+$('[data-l-bright]')?.value || 0) / 100, prev = [];
  const tick = (now = performance.now()) => {
    if (!stage.isConnected) return;
    if (now - lastT >= (e.Type > 1 ? 33 : 100)) {
      lastT = now;
      const time = (now - t0) / 1000, b = bright();
      const colOf = (l) => { const c = e.Leds.includes(l) ? fxColor(e, l, time) : null; return c ? shownRgb(c, b) : null; };
      leds.forEach((el, i) => {
        const c = b > 0 ? colOf(+el.dataset.led) : null;
        if (prev[i] === c) return;
        prev[i] = c; el.classList.toggle('lit', !!c); el.style.color = c || '';
      });
    }
    raf = requestAnimationFrame(tick);
  };
  if (leds.length) {
    tick();
    onStop(() => cancelAnimationFrame(raf));
  }
}

const CSS_LIGHT = `
  .om-front { max-width: 560px; margin: 0 auto; overflow: hidden; }
  .om-front > svg { overflow: hidden; }
  .om-front .led { transition: color .08s linear; }
  .om-front .led.lit { filter: drop-shadow(0 0 3px currentColor); }
  .om-front .led:not(.lit) { color: rgba(240, 240, 238, .28); }
  .om-front text.led { fill: currentColor; }
  .om-front .strip { stroke-width: 3.2; }
  .om-light { grid-column: 1 / -1; max-width: 640px; width: 100%; margin: 12px auto 0; }
  .om-light-f { display: flex; justify-content: flex-end; align-items: center; gap: 4px; padding: 10px 8px 0; }
  /* icon buttons as in the keyboard dock: reset (grey) and save (accent) */
  .om-icb { display: grid; place-items: center; width: 32px; height: 32px; padding: 0; border: 0; border-radius: 7px; background: none; color: var(--muted); cursor: pointer; transition: color .15s, background-color .15s; }
  .om-icb svg { width: 19px; height: 19px; }
  .om-icb:hover:not(:disabled) { color: var(--text); background: rgba(255, 255, 255, .05); }
  .om-icb.save { color: var(--accent-hi); }
  .om-icb:disabled { opacity: .35; cursor: default; }
  .om-icb:focus-visible { outline: 1.5px solid var(--accent-hi); outline-offset: 1px; }
  .om-link { padding: 0; border: 0; background: none; color: var(--muted); font: inherit; font-size: 12.5px; cursor: pointer; }
  .om-link:hover { color: var(--text); }
`;
