// SCUF Envision Pro: sticks & triggers. One panel per side (stick + trigger together) with tabs, the controller in the middle, like the
// OMEGA's page. What the driver has: dead zones (inner / outer, 2 to 15) and an analog curve of 6 points for each of the four analog
// devices (stick left 0, stick right 1, trigger left 2, trigger right 3: /api/controller/getGraph + setGraph, one request writes curve and
// dead zones together), and for each stick its function (none / mouse / thumbstick), sensitivity and Y inversion (/api/controller/emulation).
// One save per panel writes everything that was changed there. Live positions: the browser's Gamepad API.
import { $, $$, esc, ui, mount, act } from '../core.js';
import { t, tName } from '../i18n.js';
import { post } from '../api.js';
import { refreshDevice } from '../app.js';
import { startLive, CSS_COMMON } from './omega-common.js';
import { STICK_RADIUS, CURVE_SIZE, curveSvg, stickViz, trigViz, stickPanel, STICKS_CSS } from './omega-sticks.js';
import { croppedDrawing, drawingSvg } from './device-art.js';
import { head } from './device.js';
import { has, prof, sorted, ENVISION_FRONT, rangeRow, bindRange, footHtml, CSS_FOOT, GLY, envisionPad } from './envision-common.js';

const state = { tab: { 0: 'dz', 1: 'dz' } };
let draft = null;    // changes not saved yet: { serial, graph: { analog device: { min, max, pts } }, emu: { side: { mode, sx, sy, inv } }, gb / eb: what each started from }
let gcache = null;   // the curves of the device: { serial, graphs }
// presets of the classic page (x = 0, 20, 40, 60, 80, 100)
const PRESETS = { 1: [0, 20, 40, 60, 80, 100], 2: [0, 35, 45, 55, 70, 100], 3: [0, 5, 15, 30, 60, 100], 4: [0, 40, 70, 85, 95, 100] };
const X = [0, 20, 40, 60, 80, 100];
const clamp = (v, lo, hi) => Math.max(lo, Math.min(hi, Math.round(+v) || lo));
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
const presetOf = (pts) => Object.keys(PRESETS).find((k) => PRESETS[k].every((y, i) => pts[i] && pts[i][1] === y)) || '0';

export async function renderSticks({ dev, d, again, keep }) {
  const p = prof(d), AD = p.AnalogData || {};
  if (!draft || draft.serial !== dev.serial) draft = { serial: dev.serial, graph: {}, emu: {}, gb: {}, eb: {} };
  if (!keep || !gcache || gcache.serial !== dev.serial) {
    const graphs = has(dev, 'ProcessGetControllerGraph') ? await post('/api/controller/getGraph', { deviceId: dev.serial }).then((r) => (r.status === 1 ? r.data || {} : {})).catch(() => ({})) : {};
    gcache = { serial: dev.serial, graphs };
  }
  const svgText = await drawingSvg('scuf-envision');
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
    const curveBlock = (k, g) => `<div class="om-cb" data-ckind="${k}">${radios(k, presetOf(g.pts))}<div class="om-cbox">${curveSvg(g.pts, true)}</div></div>`;
    const mode = String(d.ThumbStickModes?.[E?.mode] ?? '').toLowerCase();
    const body = {
      dz: `${S ? `<h4 class="om-sub">${t('om.stick')}</h4>${stickViz(side, false)}
          <div class="om-sread" aria-live="off"><span class="om-sr-k"><i class="om-key-dot"></i>${t('om.st.output')}</span><span>X <b data-ox="${side}">0</b></span><span>Y <b data-oy="${side}">0</b></span><span><b data-or="${side}">0 %</b></span></div>
          ${rangeRow(`g${sk}:min`, t('om.dzIn'), 2, 15, S.min)}${rangeRow(`g${sk}:max`, t('om.dzOut'), 2, 15, S.max)}` : ''}
        ${Tg ? `<h4 class="om-sub">${t('om.trigger')} ${trig}</h4>${trigViz(side, false)}${rangeRow(`g${tk}:min`, t('om.dzIn'), 2, 15, Tg.min)}${rangeRow(`g${tk}:max`, t('om.dzOut'), 2, 15, Tg.max)}` : ''}
        <p class="om-note">${t('env.dzNote')}</p>`,
      curve: `${S ? `<h4 class="om-sub">${t('om.stick')}</h4>${curveBlock(sk, S)}` : ''}${Tg ? `<h4 class="om-sub">${t('om.trigger')} ${trig}</h4>${curveBlock(tk, Tg)}` : ''}<p class="om-note">${t('ct.curvesHint')}</p>`,
      stick: E ? `<h4 class="om-sub">${t('om.stick')}</h4>
        ${sel(modes, E.mode, t('ct.emulation'), 'data-emu="mode"')}
        ${mode === 'mouse' ? `${rangeRow(`e${side}:sx`, t('ct.sensX'), 5, 50, E.sx)}${rangeRow(`e${side}:sy`, t('ct.sensY'), 5, 50, E.sy)}` : ''}
        ${mode && mode !== 'none' ? tog(E.inv, t('ct.invertY'), 'data-emu="inv"') : ''}
        <p class="om-note">${t('ct.emulationHint')}</p>` : ''
    }[tab] || '';
    return stickPanel({ side, tabs, tab, body, footer: footHtml(dirtyOf(side)), icon: GLY[side ? 14 : 11] });
  };

  mount(`env-${dev.serial}-sticks`, `
    ${head(dev)}
    <section class="om-st">
      ${panel(0)}
      <div class="om-st-mid">
        <div class="om-stage" data-stage style="aspect-ratio:942 / 649">${svgText ? croppedDrawing(svgText, ENVISION_FRONT, 'vorderansicht') : ''}</div>
        <p class="hint">${t('om.sticksHint')}<br><span class="om-live" data-live-state>${t('om.live.wait')}</span></p>
      </div>
      ${panel(1)}
    </section>
    <style>${CSS_COMMON}${CSS_FOOT}${STICKS_CSS}</style>`, 'wide om-page');
  const stage = $('[data-stage]'), svg = stage.querySelector('svg');

  $$('.om-pnl').forEach((pn) => {
    const side = +pn.dataset.side, sk = side, tk = 2 + side;
    $$('[data-tab]', pn).forEach((b) => b.addEventListener('click', () => { state.tab[side] = b.dataset.tab; again(); }));
    const syncFoot = () => $$('[data-f-reset], [data-f-save]', pn).forEach((b) => { b.disabled = !dirtyOf(side); });
    // the dead zones as drawn: inner disc, outer band (percent of the travel), and on the trigger track
    const preview = () => {
      const S = gv(sk), Tg = gv(tk), sv = $('.om-sv', pn);
      if (sv && S) {
        $('[data-zin]', sv).setAttribute('r', (STICK_RADIUS * S.min) / 100);
        const w = (STICK_RADIUS * S.max) / 100;
        $('[data-zout]', sv).setAttribute('r', STICK_RADIUS - w / 2); $('[data-zout]', sv).style.strokeWidth = `${w}px`;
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
        $('[data-cpath]', sv).setAttribute('d', pts.map(([x, y], i) => `${i ? 'L' : 'M'}${(x / 100) * CURVE_SIZE} ${CURVE_SIZE - (y / 100) * CURVE_SIZE}`).join(' '));
        $$('[data-cpt]', sv).forEach((c) => c.setAttribute('cy', CURVE_SIZE - (pts[+c.dataset.cpt][1] / 100) * CURVE_SIZE));
      };
      $$('[data-cpt]', sv).forEach((c) => c.addEventListener('pointerdown', (e) => { const i = +c.dataset.cpt; if (!i || i === gv(k).pts.length - 1) return; drag = i; sv.setPointerCapture(e.pointerId); }));
      sv.addEventListener('pointermove', (e) => {
        if (drag === null) return;
        const r = sv.getBoundingClientRect(), y = ((e.clientY - r.top) / r.height) * (CURVE_SIZE + 16) - 8;
        edit(k).pts[drag][1] = Math.round(Math.max(0, Math.min(100, (1 - y / CURVE_SIZE) * 100))); redraw();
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
  const pos = (el, x, y, ax = 'cx', ay = 'cy') => { if (el) { el.setAttribute(ax, (x * STICK_RADIUS).toFixed(2)); el.setAttribute(ay, (y * STICK_RADIUS).toFixed(2)); } };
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
