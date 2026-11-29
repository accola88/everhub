// SCUF Envision Pro: sticks & triggers. One panel per side (stick + trigger together) with tabs, the controller in the middle, like the
// OMEGA's page. What the driver has: dead zones (inner / outer, 2 to 15) and an analog curve of 6 points for each of the four analog
// devices (stick left 0, stick right 1, trigger left 2, trigger right 3: /api/controller/getGraph + setGraph, one request writes curve and
// dead zones together), and for each stick its function (none / mouse / thumbstick), sensitivity and Y inversion (/api/controller/emulation).
// One save per panel writes everything that was changed there. Live positions: the browser's Gamepad API.
import { $, $$, esc, ui, mount, act } from '../core.js';
import { t, tName } from '../i18n.js';
import { post } from '../api.js';
import { refreshDevice } from '../app.js';
import { head } from './device.js';
import { placeDrawing, startLive, CSS_COMMON } from './omega-common.js';
import { has, prof, sorted, drawingOf, loadSvg, rangeRow, bindRange, footHtml, CSS_FOOT, GLY, envisionPad } from './envision-common.js';

const state = { tab: { 0: 'dz', 1: 'dz' } };
let draft = null;    // changes not saved yet: { serial, graph: { analog device: { min, max, pts } }, emu: { side: { mode, sx, sy, inv } }, gb / eb: what each started from }
let gcache = null;   // the curves of the device: { serial, graphs }
// presets of the classic page (x = 0, 20, 40, 60, 80, 100)
const PRESETS = { 1: [0, 20, 40, 60, 80, 100], 2: [0, 35, 45, 55, 70, 100], 3: [0, 5, 15, 30, 60, 100], 4: [0, 40, 70, 85, 95, 100] };
const X = [0, 20, 40, 60, 80, 100];
const R = 96;                // stick circle radius
const CW = 200, CH = 200;    // square, so a linear curve runs exactly diagonal
const clamp = (v, lo, hi) => Math.max(lo, Math.min(hi, Math.round(+v) || lo));
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
const presetOf = (pts) => Object.keys(PRESETS).find((k) => PRESETS[k].every((y, i) => pts[i] && pts[i][1] === y)) || '0';

const curveSvg = (pts) => `<svg class="om-curve" viewBox="-8 -8 ${CW + 16} ${CH + 16}" aria-hidden="true">
  <rect width="${CW}" height="${CH}" class="om-c-frame"/>
  ${[10, 20, 30, 40, 50, 60, 70, 80, 90].map((v) => `<line x1="${(v / 100) * CW}" x2="${(v / 100) * CW}" y2="${CH}" class="om-c-grid ${v === 50 ? 'mid' : ''}"/><line y1="${CH - (v / 100) * CH}" y2="${CH - (v / 100) * CH}" x2="${CW}" class="om-c-grid ${v === 50 ? 'mid' : ''}"/>`).join('')}
  <line x2="${CW}" y1="${CH}" y2="0" class="om-c-ref"/>
  <path data-cpath class="om-c-path" d="${pts.map(([x, y], i) => `${i ? 'L' : 'M'}${(x / 100) * CW} ${CH - (y / 100) * CH}`).join(' ')}"/>
  ${pts.map(([x, y], i) => `<circle class="om-c-pt ${i && i < pts.length - 1 ? 'mv' : ''}" data-cpt="${i}" cx="${(x / 100) * CW}" cy="${CH - (y / 100) * CH}" r="5"/>`).join('')}
</svg>`;
// stick: full travel circle, inner dead zone disc, outer dead zone band, live dot
const stickViz = (side) => `<svg class="om-sv" viewBox="-104 -104 208 208" aria-hidden="true">
  <defs><radialGradient id="om-sv-bg-${side}"><stop offset="0" stop-color="rgba(106,126,240,.10)"/><stop offset="1" stop-color="rgba(106,126,240,.015)"/></radialGradient></defs>
  <circle r="${R}" fill="url(#om-sv-bg-${side})"/>
  ${[0.25, 0.5, 0.75].map((f) => `<circle r="${R * f}" class="om-sv-grid"/>`).join('')}
  <line x1="-${R}" x2="${R}" class="om-sv-axis"/><line y1="-${R}" y2="${R}" class="om-sv-axis"/>
  <circle r="${R}" class="om-sv-out" data-zout/>
  <circle r="0" class="om-sv-in" data-zin/>
  <circle r="${R}" class="om-sv-ring"/>
  <line class="om-sv-vec" data-vec="${side}" x2="0" y2="0"/>
  <circle r="4" class="om-sv-dot" data-dot="${side}"/>
  <text x="${R - 2}" y="-5" class="om-sv-lbl" text-anchor="end">X</text><text x="5" y="${-R + 10}" class="om-sv-lbl">Y</text>
</svg>`;
// trigger: thin track with live fill and the inner / outer dead zone
const trigViz = (side) => `<div class="om-tv"><div class="om-tb" aria-hidden="true">
  <i class="om-tb-fill" data-tfill="${side}"></i><i class="om-tb-dz" data-tin></i><i class="om-tb-dz r" data-tout></i>
</div><span class="om-tval" data-tval="${side}">0 %</span></div>`;

export async function renderSticks({ dev, d, again, keep }) {
  const spec = drawingOf(dev, d), p = prof(d), AD = p.AnalogData || {};
  if (!draft || draft.serial !== dev.serial) draft = { serial: dev.serial, graph: {}, emu: {}, gb: {}, eb: {} };
  if (!keep || !gcache || gcache.serial !== dev.serial) {
    const graphs = has(dev, 'ProcessGetControllerGraph') ? await post('/api/controller/getGraph', { deviceId: dev.serial }).then((r) => (r.status === 1 ? r.data || {} : {})).catch(() => ({})) : {};
    gcache = { serial: dev.serial, graphs };
  }
  const svgText = await loadSvg(spec.url);
  const canGraph = has(dev, 'ProcessSetControllerGraph');
  const modes = sorted(d.ThumbStickModes).map(([k, v]) => [k, tName('stick', v)]);
  const canEmu = has(dev, 'ProcessControllerEmulation') && modes.length > 0;

  // analog devices: the saved state, and the one being edited
  const pointsOf = (k) => (gcache.graphs[k] || X.map((x) => ({ x, y: x }))).map((q) => [+(q.x ?? q.X), +(q.y ?? q.Y)]);
  const savedGraph = (k) => (AD[k] && canGraph ? { min: clamp(AD[k].DeadZoneMin, 2, 15), max: clamp(AD[k].DeadZoneMax, 2, 15), pts: pointsOf(k) } : null);
  const gv = (k) => draft.graph[k] || savedGraph(k);
  const edit = (k) => { if (!draft.graph[k]) { draft.graph[k] = JSON.parse(JSON.stringify(savedGraph(k))); draft.gb[k] = savedGraph(k); } return draft.graph[k]; };
  const graphDirty = (k) => !!draft.graph[k] && !same(draft.graph[k], savedGraph(k));
  const emuSaved = (side) => { const L = side ? 'Right' : 'Left'; return { mode: +p[`${L}ThumbStickMode`] || 0, sx: clamp(p[`${L}ThumbStickSensitivityX`], 5, 50), sy: clamp(p[`${L}ThumbStickSensitivityY`], 5, 50), inv: !!p[`${L}ThumbStickInvertY`] }; };
  const ev = (side) => draft.emu[side] || emuSaved(side);
  const emuEdit = (side) => { if (!draft.emu[side]) { draft.emu[side] = { ...emuSaved(side) }; draft.eb[side] = emuSaved(side); } return draft.emu[side]; };
  const emuDirty = (side) => canEmu && !!draft.emu[side] && !same(draft.emu[side], emuSaved(side));
  const dirtyOf = (side) => graphDirty(side) || graphDirty(2 + side) || emuDirty(side);
  // what changed on the device meanwhile (another profile, a save) wins over an edit that started from older values
  Object.keys(draft.graph).forEach((k) => { if (!same(draft.gb[k], savedGraph(+k))) { delete draft.graph[k]; delete draft.gb[k]; } });
  Object.keys(draft.emu).forEach((s) => { if (!same(draft.eb[s], emuSaved(+s))) { delete draft.emu[s]; delete draft.eb[s]; } });

  const sel = (opts, v, label, attr) => `<div class="om-row om-row2"><div class="om-row-l">${esc(label)}</div>${ui.select(opts, v, label, attr)}</div>`;
  const tog = (v, label, attr) => `<div class="om-row om-row2"><div class="om-row-l">${esc(label)}</div>${ui.toggle(!!v, label, attr)}</div>`;
  const radios = (k, cur) => `<div class="om-radios" role="radiogroup" aria-label="${esc(t('om.curve'))}">${['1', '2', '3', '4', '0'].map((v) => `<label class="om-radio"><input type="radio" name="pr-${k}" value="${v}" data-preset="${k}" ${v === cur ? 'checked' : ''}><span></span>${t(`om.p.${v}`)}</label>`).join('')}</div>`;

  const panel = (side) => {
    const sk = side, tk = 2 + side, S = gv(sk), Tg = gv(tk), E = canEmu ? ev(side) : null, trig = side ? 'RT' : 'LT';
    const tabs = [...(S || Tg ? ['dz', 'curve'] : []), ...(E ? ['stick'] : [])];
    const tab = tabs.includes(state.tab[side]) ? state.tab[side] : tabs[0];
    const curveBlock = (k, g) => `<div class="om-cb" data-ckind="${k}">${radios(k, presetOf(g.pts))}<div class="om-cbox">${curveSvg(g.pts)}</div></div>`;
    const mode = String(d.ThumbStickModes?.[E?.mode] ?? '').toLowerCase();
    const body = {
      dz: `${S ? `<h4 class="om-sub">${t('om.stick')}</h4>${stickViz(side)}
          <div class="om-sread" aria-live="off"><span class="om-sr-k"><i class="om-key-dot"></i>${t('om.st.output')}</span><span>X <b data-ox="${side}">0</b></span><span>Y <b data-oy="${side}">0</b></span><span><b data-or="${side}">0 %</b></span></div>
          ${rangeRow(`g${sk}:min`, t('om.dzIn'), 2, 15, S.min)}${rangeRow(`g${sk}:max`, t('om.dzOut'), 2, 15, S.max)}` : ''}
        ${Tg ? `<h4 class="om-sub">${t('om.trigger')} ${trig}</h4>${trigViz(side)}${rangeRow(`g${tk}:min`, t('om.dzIn'), 2, 15, Tg.min)}${rangeRow(`g${tk}:max`, t('om.dzOut'), 2, 15, Tg.max)}` : ''}
        <p class="om-note">${t('env.dzNote')}</p>`,
      curve: `${S ? `<h4 class="om-sub">${t('om.stick')}</h4>${curveBlock(sk, S)}` : ''}${Tg ? `<h4 class="om-sub">${t('om.trigger')} ${trig}</h4>${curveBlock(tk, Tg)}` : ''}<p class="om-note">${t('ct.curvesHint')}</p>`,
      stick: E ? `<h4 class="om-sub">${t('om.stick')}</h4>
        ${sel(modes, E.mode, t('ct.emulation'), 'data-emu="mode"')}
        ${mode === 'mouse' ? `${rangeRow(`e${side}:sx`, t('ct.sensX'), 5, 50, E.sx)}${rangeRow(`e${side}:sy`, t('ct.sensY'), 5, 50, E.sy)}` : ''}
        ${mode && mode !== 'none' ? tog(E.inv, t('ct.invertY'), 'data-emu="inv"') : ''}
        <p class="om-note">${t('ct.emulationHint')}</p>` : ''
    }[tab] || '';
    return `<section class="om-pnl" data-side="${side}">
      <header class="om-pnl-h"><span class="om-pnl-ic">${GLY[side ? 14 : 11]}</span><h3>${side ? t('om.rightT') : t('om.leftT')}</h3></header>
      <nav class="om-tabs" role="tablist">${tabs.map((x) => `<button type="button" role="tab" data-tab="${x}" aria-selected="${x === tab}">${t(`om.tab.${x}`)}</button>`).join('')}</nav>
      <div class="om-pnl-b">${body}</div>
      ${footHtml(dirtyOf(side))}
    </section>`;
  };

  mount(`env-${dev.serial}-sticks`, `
    ${head(dev)}
    <section class="om-st">
      ${panel(0)}
      <div class="om-st-mid">
        <div class="om-stage" data-stage style="aspect-ratio:${spec.sticks.w} / ${spec.sticks.h}">${svgText || ''}</div>
        <p class="hint">${t('om.sticksHint')}<br><span class="om-live" data-live-state>${t('om.live.wait')}</span></p>
      </div>
      ${panel(1)}
    </section>
    <style>${CSS_COMMON}${CSS_FOOT}${CSS}</style>`, 'wide om-page');
  const stage = $('[data-stage]'), svg = placeDrawing(stage, spec.sticks, { back: false });
  if (svg) spec.prepare?.(svg);

  $$('.om-pnl').forEach((pn) => {
    const side = +pn.dataset.side, sk = side, tk = 2 + side;
    $$('[data-tab]', pn).forEach((b) => b.addEventListener('click', () => { state.tab[side] = b.dataset.tab; again(); }));
    const syncFoot = () => $$('[data-f-reset], [data-f-save]', pn).forEach((b) => { b.disabled = !dirtyOf(side); });
    // the dead zones as drawn: inner disc, outer band (percent of the travel), and on the trigger track
    const preview = () => {
      const S = gv(sk), Tg = gv(tk), sv = $('.om-sv', pn);
      if (sv && S) {
        $('[data-zin]', sv).setAttribute('r', (R * S.min) / 100);
        const w = (R * S.max) / 100;
        $('[data-zout]', sv).setAttribute('r', R - w / 2); $('[data-zout]', sv).style.strokeWidth = `${w}px`;
      }
      const tb = $('.om-tb', pn);
      if (tb && Tg) { $('[data-tin]', tb).style.width = `${Tg.min}%`; $('[data-tout]', tb).style.width = `${Tg.max}%`; }
    };
    preview();
    bindRange(pn, (key, v) => {
      const [kind, field] = [key[0], key.split(':')[1]], n = +key.slice(1).split(':')[0];
      if (kind === 'g') edit(n)[field] = v; else emuEdit(n)[field] = v;
      preview(); syncFoot();
    });
    // function of the stick
    $$('[data-emu]', pn).forEach((x) => x.addEventListener('change', () => {
      if (x.dataset.emu === 'mode') { emuEdit(side).mode = +x.value; again(); } else { emuEdit(side).inv = x.checked; syncFoot(); }
    }));
    // presets and the editable curve (the inner points move up and down, first and last stay fixed)
    $$('[data-preset]', pn).forEach((x) => x.addEventListener('change', () => {
      if (x.value === '0') return;
      edit(+x.dataset.preset).pts = PRESETS[x.value].map((y, i) => [X[i], y]);
      again();
    }));
    $$('[data-ckind]', pn).forEach((cb) => {
      const k = +cb.dataset.ckind, sv = $('.om-curve', cb);
      let drag = null;
      const redraw = () => {
        const pts = gv(k).pts;
        $('[data-cpath]', sv).setAttribute('d', pts.map(([x, y], i) => `${i ? 'L' : 'M'}${(x / 100) * CW} ${CH - (y / 100) * CH}`).join(' '));
        $$('[data-cpt]', sv).forEach((c) => c.setAttribute('cy', CH - (pts[+c.dataset.cpt][1] / 100) * CH));
      };
      $$('[data-cpt]', sv).forEach((c) => c.addEventListener('pointerdown', (e) => { const i = +c.dataset.cpt; if (!i || i === gv(k).pts.length - 1) return; drag = i; sv.setPointerCapture(e.pointerId); }));
      sv.addEventListener('pointermove', (e) => {
        if (drag === null) return;
        const r = sv.getBoundingClientRect(), y = ((e.clientY - r.top) / r.height) * (CH + 16) - 8;
        edit(k).pts[drag][1] = Math.round(Math.max(0, Math.min(100, (1 - y / CH) * 100))); redraw();
      });
      sv.addEventListener('pointerup', () => { if (drag === null) return; drag = null; again(); });
    });
    $('[data-f-reset]', pn)?.addEventListener('click', () => { delete draft.emu[side]; delete draft.graph[sk]; delete draft.graph[tk]; again(); });
    $('[data-f-save]', pn)?.addEventListener('click', async () => {
      let ok = true;
      if (emuDirty(side)) {
        const e = ev(side);
        if (await act(post('/api/controller/emulation', { deviceId: dev.serial, emulationDevice: side, emulationMode: e.mode, sensitivityX: e.sx, sensitivityY: e.sy, invertYAxis: e.inv }))) delete draft.emu[side]; else ok = false;
      }
      for (const k of [sk, tk]) {
        if (!graphDirty(k) || !ok) continue;
        const g = draft.graph[k];
        if (await act(post('/api/controller/setGraph', { deviceId: dev.serial, analogDevice: k, curveData: g.pts.map(([x, y]) => ({ x, y })), deadZoneMin: g.min, deadZoneMax: g.max }))) delete draft.graph[k]; else ok = false;
      }
      gcache = null;
      await refreshDevice(dev.serial);
      again();
    });
  });

  // live from the browser's Gamepad API: stick dot and vector, trigger fill, numbers X / Y from -100 to 100 (right and up = +)
  const fmt = (n) => { const r = Math.round(n * 100); return r > 0 ? `+${r}` : String(r); };
  const put = (sel, s) => { const el = $(sel); if (el && el.textContent !== s) el.textContent = s; };
  const pos = (el, x, y, ax = 'cx', ay = 'cy') => { if (el) { el.setAttribute(ax, (x * R).toFixed(2)); el.setAttribute(ay, (y * R).toFixed(2)); } };
  startLive({
    stage, svg, findPad: envisionPad, onFrame: (gp) => {
      [0, 1].forEach((side) => {
        const out = gp ? [gp.axes[side * 2] || 0, gp.axes[side * 2 + 1] || 0] : [0, 0], tv = gp ? gp.buttons[6 + side]?.value || 0 : 0;
        const dot = $(`[data-dot="${side}"]`);
        pos(dot, out[0], out[1]); dot?.classList.toggle('on', !!gp);
        pos($(`[data-vec="${side}"]`), out[0], out[1], 'x2', 'y2');
        const fill = $(`[data-tfill="${side}"]`); if (fill) fill.style.width = `${(tv * 100).toFixed(2)}%`;
        put(`[data-tval="${side}"]`, `${Math.round(tv * 100)} %`);
        put(`[data-ox="${side}"]`, fmt(out[0])); put(`[data-oy="${side}"]`, fmt(-out[1]));
        put(`[data-or="${side}"]`, `${Math.min(100, Math.round(Math.hypot(out[0], out[1]) * 100))} %`);
      });
    }
  });
}

const CSS = `
  .om-st { grid-column: 1 / -1; display: grid; grid-template-columns: minmax(320px, 370px) minmax(0, 1fr) minmax(320px, 370px); gap: 0 56px; align-items: start; width: 100%; }
  .om-st-mid { display: grid; gap: 16px; justify-items: center; padding-top: 90px; min-width: 0; }
  .om-st-mid .om-stage { max-width: 440px; }
  .om-st-mid .hint { text-align: center; max-width: 360px; line-height: 1.6; }
  @media (max-width: 1240px) { .om-st { grid-template-columns: 1fr 1fr; gap: 24px; } .om-st-mid { grid-column: 1 / -1; grid-row: 1; padding-top: 0; } }
  @media (max-width: 760px) { .om-st { grid-template-columns: 1fr; } }
  .om-pnl { background: linear-gradient(180deg, rgba(255, 255, 255, .03), rgba(255, 255, 255, .015)); border: 1px solid var(--hairline); border-radius: 12px; padding: 16px 20px 12px; display: grid; gap: 12px; align-content: start; }
  .om-pnl-h { display: grid; grid-template-columns: auto auto 1fr; align-items: center; gap: 10px; }
  .om-pnl-ic { display: grid; place-items: center; width: 32px; height: 32px; border-radius: 8px; background: rgba(255, 255, 255, .04); box-shadow: inset 0 0 0 1px var(--hairline); color: var(--text-2); }
  .om-pnl-ic .om-gt { font-size: 11.5px; line-height: 1; }
  .om-pnl-h h3 { margin: 0; font-size: 16px; font-weight: 500; letter-spacing: .01em; }
  .om-tabs { display: flex; gap: 16px; border-bottom: 1px solid var(--hairline); }
  .om-tabs button { border: 0; background: none; color: var(--text-2); font: inherit; font-size: 13px; padding: 6px 0 9px; cursor: pointer; border-bottom: 2px solid transparent; margin-bottom: -1px; }
  .om-tabs button:hover { color: var(--text); }
  .om-tabs button[aria-selected="true"] { color: var(--accent-hi); border-bottom-color: var(--accent-hi); }
  .om-pnl-b { display: grid; gap: 4px; }
  .om-pnl .om-light-f { padding: 4px 0 0; }
  .om-sub { margin: 10px 0 2px; font-size: 12px; font-weight: 500; color: var(--muted); }
  .om-sub:first-child { margin-top: 2px; }
  .om-sv { width: 100%; max-width: 290px; height: auto; justify-self: center; overflow: visible; margin: 6px 0 4px; }
  .om-sv-grid { fill: none; stroke: rgba(255, 255, 255, .06); stroke-width: .6; stroke-dasharray: 2 3; }
  .om-sv-axis { stroke: rgba(255, 255, 255, .09); stroke-width: .6; }
  .om-sv-ring { fill: none; stroke: var(--accent-hi); stroke-opacity: .85; stroke-width: 1; }
  .om-sv-out { fill: none; stroke: rgba(106, 126, 240, .14); }
  .om-sv-in { fill: rgba(106, 126, 240, .16); stroke: rgba(106, 126, 240, .7); stroke-width: .7; stroke-dasharray: 2 2; }
  .om-sv-vec { stroke: rgba(106, 126, 240, .55); stroke-width: .8; }
  .om-sv-dot { fill: var(--dim); }
  .om-sv-dot.on { fill: #fff; filter: drop-shadow(0 0 3px var(--accent-hi)); }
  .om-sv-lbl { fill: var(--muted); font-size: 7.5px; font-family: var(--font); letter-spacing: .08em; }
  /* live numbers: the output (dot) */
  .om-sread { display: grid; grid-template-columns: auto repeat(3, minmax(0, 70px)); justify-content: center; align-items: center; gap: 4px 16px; margin: -2px 0 8px; color: var(--muted); font-size: 12px; }
  .om-sread b { display: inline-block; min-width: 3.2em; color: var(--text); font-weight: 500; font-variant-numeric: tabular-nums; text-align: right; }
  .om-sr-k { display: inline-flex; align-items: center; gap: 6px; }
  .om-key-dot { display: inline-block; width: 7px; height: 7px; border-radius: 50%; background: #fff; }
  .om-tv { display: grid; grid-template-columns: 1fr 40px; align-items: center; gap: 12px; margin: 6px 0 4px; }
  .om-tb { position: relative; height: 8px; border-radius: 4px; background: rgba(255, 255, 255, .05); box-shadow: inset 0 0 0 1px rgba(106, 126, 240, .45); }
  .om-tb i { position: absolute; top: 0; bottom: 0; display: block; }
  .om-tb-fill { left: 0; width: 0; border-radius: 4px; background: linear-gradient(90deg, rgba(106, 126, 240, .35), var(--accent-hi)); }
  .om-tb-dz { left: 0; width: 0; background: repeating-linear-gradient(135deg, rgba(106, 126, 240, .28) 0 2px, transparent 2px 4px); border-radius: 4px 0 0 4px; }
  .om-tb-dz.r { left: auto; right: 0; border-radius: 0 4px 4px 0; }
  .om-tval { color: var(--text-2); font-size: 12px; text-align: right; font-variant-numeric: tabular-nums; }
  .om-note { margin: 8px 0 0; color: var(--muted); font-size: 11.5px; line-height: 1.45; }
  .om-row2 { grid-template-columns: minmax(0, 1fr) auto; }
  .om-radios { display: grid; grid-template-columns: 1fr 1fr; gap: 8px 16px; width: 100%; max-width: 280px; }
  .om-radio { display: inline-flex; align-items: center; gap: 8px; color: var(--text-2); font-size: 12.5px; cursor: pointer; }
  .om-radio input { position: absolute; opacity: 0; pointer-events: none; }
  .om-radio span { width: 16px; height: 16px; border-radius: 50%; border: 1.5px solid var(--dim); display: grid; place-items: center; flex: none; }
  .om-radio input:checked + span { border-color: var(--accent-hi); }
  .om-radio input:checked + span::after { content: ""; width: 8px; height: 8px; border-radius: 50%; background: var(--accent-hi); }
  .om-radio input:focus-visible + span { outline: 1.5px solid var(--accent-hi); outline-offset: 2px; }
  .om-radio:has(input:checked) { color: var(--text); }
  .om-cb { display: grid; gap: 14px; justify-items: center; margin: 4px 0 6px; }
  .om-cbox { display: grid; justify-items: center; width: 100%; }
  .om-curve { width: 100%; max-width: 280px; aspect-ratio: 1; display: block; }
  .om-c-frame { fill: none; stroke: rgba(255, 255, 255, .12); }
  .om-c-grid { stroke: rgba(255, 255, 255, .075); stroke-width: .6; }
  .om-c-grid.mid { stroke: rgba(255, 255, 255, .14); }
  .om-c-ref { stroke: rgba(255, 255, 255, .1); stroke-dasharray: 3 4; }
  .om-c-path { fill: none; stroke: var(--accent-hi); stroke-width: 1.8; }
  .om-c-pt { fill: #1f2124; stroke: var(--accent-hi); stroke-width: 1.5; }
  .om-c-pt.mv { cursor: ns-resize; }
`;
