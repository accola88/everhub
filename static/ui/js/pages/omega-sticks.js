// SCUF OMEGA: sticks & triggers. One panel per side (stick + trigger together) with tabs, the controller in the
// middle; deadzones in 1 % steps (slider + number field), curves, stick behaviour and sampling.
import { $, $$, esc, ui, mount } from '../core.js';
import { t } from '../i18n.js';
import { profileOf, at, header, bindHeader, setting, loadDrawing, placeDrawing, GLYPH, startLive, pctRow, bindPct, pctVals, CSS_COMMON } from './omega-common.js';

const TABS = ['dz', 'curve', 'stick', 'more'];
const state = { tab: { 0: 'dz', 1: 'dz' } };
const RATES = { 0: '500 Hz', 1: '1000 Hz', 2: '2000 Hz', 3: '4000 Hz', 4: '8000 Hz' };
const RES = { 0: '8 bit', 1: '10 bit', 2: '12 bit' };
const PRESETS = [1, 2, 3, 4, 0];
const VB = { x: 0, y: 200, w: 1065, h: 690 };
export const STICK_RADIUS = 96;
export const CURVE_SIZE = 200;
const DEF_SENS = { Preset: 1, MinDeadzone: 0, MaxDeadzone: 0, AntiDeadzone: 0 };

function curveOf(d, kind, side, preset) {
  if (preset === 0) return at(kind === 'stick' ? d.StickCurves : d.TriggerCurves, profileOf(d), side)?.Points || [[0, 0], [20, 20], [40, 40], [60, 60], [80, 80], [100, 100]];
  return (kind === 'stick' ? d.PredefinedStick : d.PredefinedTrigger)?.find((c) => c.Preset === preset)?.Points || [[0, 0], [100, 100]];
}
export const curveSvg = (pts, edit) => `<svg class="om-curve" viewBox="-8 -8 ${CURVE_SIZE + 16} ${CURVE_SIZE + 16}" aria-hidden="true">
  <rect width="${CURVE_SIZE}" height="${CURVE_SIZE}" class="om-c-frame"/>
  ${[10, 20, 30, 40, 50, 60, 70, 80, 90].map((v) => `<line x1="${(v / 100) * CURVE_SIZE}" x2="${(v / 100) * CURVE_SIZE}" y2="${CURVE_SIZE}" class="om-c-grid ${v === 50 ? 'mid' : ''}"/><line y1="${CURVE_SIZE - (v / 100) * CURVE_SIZE}" y2="${CURVE_SIZE - (v / 100) * CURVE_SIZE}" x2="${CURVE_SIZE}" class="om-c-grid ${v === 50 ? 'mid' : ''}"/>`).join('')}
  <line x2="${CURVE_SIZE}" y1="${CURVE_SIZE}" y2="0" class="om-c-ref"/>
  <path data-cpath class="om-c-path" d="${pts.map(([x, y], i) => `${i ? 'L' : 'M'}${(x / 100) * CURVE_SIZE} ${CURVE_SIZE - (y / 100) * CURVE_SIZE}`).join(' ')}"/>
  ${edit ? pts.map(([x, y], i) => `<circle class="om-c-pt ${i && i < pts.length - 1 ? 'mv' : ''}" data-cpt="${i}" cx="${(x / 100) * CURVE_SIZE}" cy="${CURVE_SIZE - (y / 100) * CURVE_SIZE}" r="5"/>`).join('') : ''}
</svg>`;

// the stick's output shape (OMEGA "Form": 0 circle, 1 squircle, 2 square) as the exponent of |x|^n + |y|^n = 1
const SHAPE_N = { 0: 2, 1: 4, 2: Infinity };
// how far the output reaches in the direction of (x, y), 1 = the radius of the circle
export const shapeEdge = (shape, x, y) => {
  const n = SHAPE_N[shape] ?? 2, a = Math.atan2(y, x), c = Math.abs(Math.cos(a)), s = Math.abs(Math.sin(a));
  return n === Infinity ? 1 / Math.max(c, s) : 1 / (c ** n + s ** n) ** (1 / n);
};
// the outline of a shape with radius r (as an svg element: a circle stays a circle)
const shapeEl = (shape, r, attrs) => {
  if (!SHAPE_N[shape] || SHAPE_N[shape] === 2) return `<circle r="${r}" ${attrs}/>`;
  return `<path d="${shapeD(shape, r)}" ${attrs}/>`;
};
const shapeD = (shape, r) => {
  if (SHAPE_N[shape] === Infinity) return `M${-r} ${-r}H${r}V${r}H${-r}Z`;
  return `${Array.from({ length: 96 }, (_, i) => { const a = (i / 96) * 2 * Math.PI, k = r * shapeEdge(shape, Math.cos(a), Math.sin(a)); return `${i ? 'L' : 'M'}${(k * Math.cos(a)).toFixed(2)} ${(k * Math.sin(a)).toFixed(2)}`; }).join('')}Z`;
};
// sets the size of an outline drawn by shapeEl
const sizeShape = (el, shape, r) => { if (el.tagName === 'circle') el.setAttribute('r', r); else el.setAttribute('d', shapeD(shape, r)); };

// stick: full travel outline (the stick's shape), inner deadzone disc, outer deadzone band, anti-deadzone ring, live dot
export const stickViz = (side, sensor = true, shape = 0) => `<svg class="om-sv" viewBox="-104 -104 208 208" aria-hidden="true" data-shape="${shape}">
  <defs><radialGradient id="om-sv-bg-${side}"><stop offset="0" stop-color="rgba(106,126,240,.10)"/><stop offset="1" stop-color="rgba(106,126,240,.015)"/></radialGradient></defs>
  ${shapeEl(shape, STICK_RADIUS, `fill="url(#om-sv-bg-${side})"`)}
  ${[0.25, 0.5, 0.75].map((f) => `<circle r="${STICK_RADIUS * f}" class="om-sv-grid"/>`).join('')}
  <line x1="-${STICK_RADIUS}" x2="${STICK_RADIUS}" class="om-sv-axis"/><line y1="-${STICK_RADIUS}" y2="${STICK_RADIUS}" class="om-sv-axis"/>
  ${shapeEl(shape, STICK_RADIUS, 'class="om-sv-out" data-zout')}
  <circle r="0" class="om-sv-in" data-zin/>
  ${sensor ? '<circle r="0" class="om-sv-anti" data-anti/>' : ''}
  ${shapeEl(shape, STICK_RADIUS, 'class="om-sv-ring"')}
  <line class="om-sv-vec" data-vec="${side}" x2="0" y2="0"/>
  ${sensor ? `<circle r="6" class="om-sv-phys" data-pdot="${side}" style="display:none"/>` : ''}
  <circle r="4" class="om-sv-dot" data-dot="${side}"/>
  <text x="${STICK_RADIUS - 2}" y="-5" class="om-sv-lbl" text-anchor="end">X</text><text x="5" y="${-STICK_RADIUS + 10}" class="om-sv-lbl">Y</text>
</svg>`;
// trigger: thin track with live fill, inner / outer deadzone and the actuation point
export const trigViz = (side, sensor = true) => `<div class="om-tv"><div class="om-tb" aria-hidden="true">
  <i class="om-tb-fill" data-tfill="${side}"></i><i class="om-tb-dz" data-tin></i><i class="om-tb-dz r" data-tout></i>
  ${sensor ? `<i class="om-tb-act" data-tact></i><i class="om-tb-sens" data-tsens="${side}" style="display:none"></i>` : ''}
</div><span class="om-tval" data-tval="${side}">0 %</span></div>
${sensor ? `<div class="om-sread om-tread"><span class="om-sr-k"><i class="om-key-ring"></i>${t('om.st.sensor')}</span><span><b data-tsv="${side}">–</b></span><span class="om-sr-k"><i class="om-key-dot"></i>${t('om.st.output')}</span><span><b data-tval="${side}x">–</b></span></div>` : ''}`;

export const stickPanel = ({ side, tabs, tab, body, footer = '', icon = GLYPH[side ? 14 : 11] }) => `<section class="om-pnl" data-side="${side}">
      <header class="om-pnl-h"><span class="om-pnl-ic">${icon}</span><h3>${side ? t('om.rightT') : t('om.leftT')}</h3></header>
      <nav class="om-tabs" role="tablist">${tabs.map((x) => `<button type="button" role="tab" data-tab="${x}" aria-selected="${x === tab}">${t(`om.tab.${x}`)}</button>`).join('')}</nav>
      <div class="om-pnl-b">${body}</div>
      ${footer}
    </section>`;

export async function renderSticks({ dev, d, again }) {
  const svgText = await loadDrawing();
  const p = profileOf(d);
  const panel = (side) => {
    const ss = at(d.StickSensitivity, p, side) || DEF_SENS, ts = at(d.TriggerSensitivity, p, side) || DEF_SENS;
    const st = at(d.StickSettings, p, side) || {}, tt = at(d.TriggerSettings, p, side) || {};
    const tab = state.tab[side], trig = side ? 'R2' : 'L2';
    const radios = (kind, cur) => `<div class="om-radios" role="radiogroup" aria-label="${esc(t('om.curve'))}">${PRESETS.map((v) => `<label class="om-radio"><input type="radio" name="pr-${kind}-${side}" value="${v}" data-preset="${kind}" ${v === cur ? 'checked' : ''}><span></span>${t(`om.p.${v}`)}</label>`).join('')}</div>`;
    const curveBlock = (kind, s) => `<div class="om-cb" data-ckind="${kind}">${radios(kind, s.Preset)}<div class="om-cbox">${curveSvg(curveOf(d, kind, side, s.Preset), s.Preset === 0)}</div>
      ${s.Preset === 0 ? `<button type="button" class="btn small om-csave" data-curve-save="${kind}">${t('om.saveCurve')}</button>` : ''}</div>`;
    const sel = (opts, v, label, attr) => `<div class="om-row om-row2"><div class="om-row-l">${esc(label)}</div>${ui.select(Object.entries(opts), v, label, attr)}</div>`;
    const tog = (v, label, attr, sub = '') => `<div class="om-row om-row2"><div class="om-row-l">${esc(label)}${sub ? `<small>${esc(sub)}</small>` : ''}</div>${ui.toggle(!!v, label, attr)}</div>`;
    const body = {
      dz: `<h4 class="om-sub">${t('om.stick')}</h4>${stickViz(side, true, at(d.StickSettings, p, side)?.Shape ?? 0)}
        <div class="om-sread" aria-live="off">
          <span class="om-sr-k"><i class="om-key-ring"></i>${t('om.st.sensor')}</span><span>X <b data-px="${side}">–</b></span><span>Y <b data-py="${side}">–</b></span><span><b data-pr="${side}">–</b></span>
          <span class="om-sr-k"><i class="om-key-dot"></i>${t('om.st.output')}</span><span>X <b data-ox="${side}">0</b></span><span>Y <b data-oy="${side}">0</b></span><span><b data-or="${side}">0 %</b></span>
        </div>
        <div data-sens="stick">${pctRow('MinDeadzone', t('om.dzIn'), ss.MinDeadzone)}${pctRow('MaxDeadzone', t('om.dzOut'), ss.MaxDeadzone)}${pctRow('AntiDeadzone', t('om.dzAnti'), ss.AntiDeadzone)}</div>
        <h4 class="om-sub">${t('om.trigger')} ${trig}</h4>${trigViz(side)}
        <div data-sens="trigger">${pctRow('MinDeadzone', t('om.dzIn'), ts.MinDeadzone)}${pctRow('MaxDeadzone', t('om.dzOut'), ts.MaxDeadzone)}${pctRow('AntiDeadzone', t('om.dzAnti'), ts.AntiDeadzone)}</div>
        <div data-tset>${pctRow('ActuationPoint', t('om.actPoint'), Math.min(100, +tt.ActuationPoint || 0))}</div>
        <p class="om-note">${t('om.dzNote')}</p>`,
      curve: `<h4 class="om-sub">${t('om.stick')}</h4>${curveBlock('stick', ss)}<h4 class="om-sub">${t('om.trigger')} ${trig}</h4>${curveBlock('trigger', ts)}`,
      stick: `<h4 class="om-sub">${t('om.stick')}</h4>
        <div class="om-row om-row2"><div class="om-row-l">${t('om.shape')}</div>${ui.seg([[0, t('om.shape.0')], [1, t('om.shape.1')], [2, t('om.shape.2')]], st.Shape ?? 0, t('om.shape'), 'data-st="Shape"')}</div>
        ${tog(st.InvertX, t('om.invX'), 'data-stb="InvertX"')}${tog(st.InvertY, t('om.invY'), 'data-stb="InvertY"')}${tog(st.AntiDrift, t('om.antiDrift'), 'data-stb="AntiDrift"', t('om.antiDriftHint'))}`,
      more: `<h4 class="om-sub">${t('om.stick')}</h4>${sel(RATES, st.SampleRate ?? 1, t('om.rate'), 'data-st="SampleRate"')}${sel(RES, st.Resolution ?? 2, t('om.res'), 'data-st="Resolution"')}
        <h4 class="om-sub">${t('om.trigger')} ${trig}</h4>${sel(RATES, tt.SampleRate ?? 1, t('om.rate'), 'data-tt="SampleRate"')}${sel(RES, tt.Resolution ?? 2, t('om.res'), 'data-tt="Resolution"')}`
    }[tab];
    return stickPanel({ side, tabs: TABS, tab, body });
  };

  mount(`om-${dev.serial}-sticks`, `
    ${header(dev, d)}
    <section class="om-st">
      ${panel(0)}
      <div class="om-st-mid">
        <div class="om-stage" data-stage style="aspect-ratio:${VB.w} / ${VB.h}">${svgText || ''}</div>
        <p class="hint">${t('om.sticksHint')}<br><span class="om-live" data-live-state>${t('om.live.wait')}</span></p>
      </div>
      ${panel(1)}
    </section>
    <style>${CSS_COMMON}${STICKS_CSS}</style>`, 'wide om-page');
  bindHeader(dev, d, again);
  const stage = $('[data-stage]'), svg = placeDrawing(stage, VB, { back: false });

  $$('.om-pnl').forEach((pn) => {
    const side = +pn.dataset.side;
    $$('[data-tab]', pn).forEach((b) => b.addEventListener('click', () => { state.tab[side] = b.dataset.tab; again(); }));
    const vals = (sel) => pctVals($(sel, pn));
    // live preview of the zones while dragging
    const preview = () => {
      const sv = $('.om-sv', pn); if (!sv) return;
      const s = vals('[data-sens="stick"]'), tr = vals('[data-sens="trigger"]'), a = vals('[data-tset]').ActuationPoint;
      $('[data-zin]', sv).setAttribute('r', (STICK_RADIUS * s.MinDeadzone) / 100);
      $('[data-anti]', sv).setAttribute('r', (STICK_RADIUS * s.AntiDeadzone) / 100);
      const w = (STICK_RADIUS * s.MaxDeadzone) / 100;
      sizeShape($('[data-zout]', sv), +sv.dataset.shape, STICK_RADIUS - w / 2); $('[data-zout]', sv).style.strokeWidth = `${w}px`;
      const tb = $('.om-tb', pn);
      $('[data-tin]', tb).style.width = `${tr.MinDeadzone}%`;
      $('[data-tout]', tb).style.width = `${tr.MaxDeadzone}%`;
      $('[data-tact]', tb).style.left = `${a}%`;
    };
    preview();
    const curTt = () => ({ ...(at(d.TriggerSettings, profileOf(d), side) || { SampleRate: 1, Resolution: 2, ActuationPoint: 0 }) });
    const curSt = () => ({ ...(at(d.StickSettings, profileOf(d), side) || { Shape: 0, SampleRate: 1, Resolution: 2, AntiDrift: false, AntiDriftTimer: 0, InvertX: false, InvertY: false }) });
    const presetOf = (kind) => (at(kind === 'stick' ? d.StickSensitivity : d.TriggerSensitivity, profileOf(d), side) || DEF_SENS);
    bindPct(pn, preview, async (row) => {
      const box = row.closest('[data-sens], [data-tset]');
      if (box.dataset.sens) {
        const kind = box.dataset.sens;
        await setting(dev, d, `${kind}Sensitivity`, { Preset: presetOf(kind).Preset, ...vals(`[data-sens="${kind}"]`) }, side);
      } else {
        const s = curTt(); s.ActuationPoint = vals('[data-tset]').ActuationPoint;
        await setting(dev, d, 'triggerSettings', s, side);
      }
    });
    const saveSt = async (k, v) => { const s = curSt(); s[k] = v; await setting(dev, d, 'stickSettings', s, side); again(); };
    const saveTt = async (k, v) => { const s = curTt(); s[k] = v; await setting(dev, d, 'triggerSettings', s, side); again(); };
    $$('[data-st]', pn).forEach((x) => x.addEventListener(x.classList.contains('seg') ? 'segchange' : 'change', (ev) => saveSt(x.dataset.st, +(ev.detail ?? ev.target.value))));
    $$('[data-stb]', pn).forEach((x) => x.addEventListener('change', () => saveSt(x.dataset.stb, x.checked)));
    $$('[data-tt]', pn).forEach((x) => x.addEventListener('change', () => saveTt(x.dataset.tt, +x.value)));
    $$('[data-preset]', pn).forEach((x) => x.addEventListener('change', async () => {
      const kind = x.dataset.preset, s = presetOf(kind);
      await setting(dev, d, `${kind}Sensitivity`, { ...DEF_SENS, ...s, Preset: +x.value }, side);
      again();
    }));
    // custom curve: the inner points move up and down
    $$('[data-ckind]', pn).forEach((cb) => {
      const kind = cb.dataset.ckind, svgC = $('.om-curve', cb);
      if (!$('[data-cpt]', svgC)) return;
      const pts = curveOf(d, kind, side, 0).map((q) => [...q]);
      const redraw = () => {
        $('[data-cpath]', svgC).setAttribute('d', pts.map(([x, y], i) => `${i ? 'L' : 'M'}${(x / 100) * CURVE_SIZE} ${CURVE_SIZE - (y / 100) * CURVE_SIZE}`).join(' '));
        $$('[data-cpt]', svgC).forEach((c) => c.setAttribute('cy', CURVE_SIZE - (pts[+c.dataset.cpt][1] / 100) * CURVE_SIZE));
      };
      let drag = null;
      $$('[data-cpt]', svgC).forEach((c) => c.addEventListener('pointerdown', (ev) => { const i = +c.dataset.cpt; if (!i || i === pts.length - 1) return; drag = i; svgC.setPointerCapture(ev.pointerId); }));
      svgC.addEventListener('pointermove', (ev) => {
        if (drag === null) return;
        const r = svgC.getBoundingClientRect(), y = ((ev.clientY - r.top) / r.height) * (CURVE_SIZE + 16) - 8;
        pts[drag][1] = Math.round(Math.max(0, Math.min(100, (1 - y / CURVE_SIZE) * 100))); redraw();
      });
      svgC.addEventListener('pointerup', () => { drag = null; });
      $(`[data-curve-save="${kind}"]`, cb)?.addEventListener('click', async () => { if (await setting(dev, d, `${kind}Curve`, { Points: pts }, side)) again(); });
    });
  });

  // live: with the OMEGA driver the controller's own values – sensor (ring, first line) and output (dot, second line);
  // without it the browser's Gamepad API (output only)
  const fmt = (n) => { const r = Math.round(n * 100); return r > 0 ? `+${r}` : String(r); };
  const put = (sel, s) => { const el = $(sel); if (el && el.textContent !== s) el.textContent = s; };
  const pos = (el, x, y, attrX = 'cx', attrY = 'cy') => { if (el) { el.setAttribute(attrX, (x * STICK_RADIUS).toFixed(2)); el.setAttribute(attrY, (y * STICK_RADIUS).toFixed(2)); } };
  // the live stream delivers the controller's positions at up to 60 per second (measured on the owner's OMEGA while
  // moving: one every 16 ms): the drawing shows each value as it comes. A glide between values (SMOOTH_MS > 0) only
  // added lag, so it is off; the helper stays for a slower source.
  const SMOOTH_MS = 0, sm = [{}, {}];
  // the output dot stays inside the stick's shape (the controller's numbers below show the values as they are; on the
  // diagonals of a stick with outer deadzone they add up to more than the full travel)
  const shapes = [0, 1].map((side) => +($(`.om-pnl[data-side="${side}"] .om-sv`)?.dataset.shape || 0));
  const inShape = (side, v) => {
    if (!v) return v;
    const r = Math.hypot(v[0], v[1]), edge = shapeEdge(shapes[side], v[0], v[1]);
    return r > edge ? [(v[0] * edge) / r, (v[1] * edge) / r] : v;
  };
  let lastFrame = performance.now();
  const glide = (st, key, v, k) => {
    if (v === null || v === undefined) { st[key] = null; return v; }
    const p = st[key];
    st[key] = p === null || p === undefined ? v : Array.isArray(v) ? v.map((x, i) => p[i] + (x - p[i]) * k) : p + (v - p) * k;
    return st[key];
  };
  startLive({
    stage, svg, serial: dev.serial, analog: true, onFrame: (gp, raw) => {
      const now = performance.now(), k = SMOOTH_MS > 0 ? 1 - Math.exp(-Math.min(100, now - lastFrame) / SMOOTH_MS) : 1;
      lastFrame = now;
      [0, 1].forEach((side) => {
        let out, sens = null, tOut, tSens = null;
        if (raw?.sticks && raw?.triggers) {
          // the controller reports up as positive Y; the drawing (and the browser's Gamepad API) has down as positive
          const s = raw.sticks, n = (v) => Math.max(-1, Math.min(1, v / 32767));
          sens = [n(s[side * 4]), -n(s[side * 4 + 1])];
          out = [n(s[side * 4 + 2]), -n(s[side * 4 + 3])];
          tSens = raw.triggers[side * 2] / 255; tOut = raw.triggers[side * 2 + 1] / 255;
        } else {
          out = gp ? [gp.axes[side * 2] || 0, gp.axes[side * 2 + 1] || 0] : [0, 0];
          tOut = gp ? gp.buttons[6 + side]?.value || 0 : 0;
        }
        const live = !!(raw || gp);
        const st = sm[side], gOut = glide(st, 'out', inShape(side, out), k), gSens = glide(st, 'sens', sens, k), gT = glide(st, 't', tOut, k), gTs = glide(st, 'ts', tSens, k);
        pos($(`[data-dot="${side}"]`), gOut[0], gOut[1]); $(`[data-dot="${side}"]`)?.classList.toggle('on', live);
        pos($(`[data-vec="${side}"]`), gOut[0], gOut[1], 'x2', 'y2');
        const ring = $(`[data-pdot="${side}"]`);
        if (ring) { ring.style.display = gSens ? '' : 'none'; if (gSens) pos(ring, gSens[0], gSens[1]); }
        const fill = $(`[data-tfill="${side}"]`); if (fill) fill.style.width = `${(gT * 100).toFixed(2)}%`;
        const tm = $(`[data-tsens="${side}"]`); if (tm) { tm.style.display = gTs === null ? 'none' : ''; if (gTs !== null) tm.style.left = `${(gTs * 100).toFixed(2)}%`; }
        put(`[data-tval="${side}"]`, `${Math.round(tOut * 100)} %`);
        // numbers: X / Y from -100 to 100 (right and up = +), deflection from the centre in %
        const row = (k, v) => { put(`[data-${k}x="${side}"]`, v ? fmt(v[0]) : '–'); put(`[data-${k}y="${side}"]`, v ? fmt(-v[1]) : '–'); put(`[data-${k}r="${side}"]`, v ? `${Math.min(100, Math.round(Math.hypot(v[0], v[1]) * 100))} %` : '–'); };
        row('o', out); row('p', sens);
        put(`[data-tsv="${side}"]`, tSens === null ? '–' : `${Math.round(tSens * 100)} %`);
        put(`[data-tval="${side}x"]`, `${Math.round(tOut * 100)} %`);
      });
    }
  });
}

export const STICKS_CSS = `
  .om-st { grid-column: 1 / -1; display: grid; grid-template-columns: minmax(320px, 370px) minmax(0, 1fr) minmax(320px, 370px); gap: 0 56px; align-items: start; width: 100%; }
  .om-st-mid { display: grid; gap: 16px; justify-items: center; padding-top: 90px; min-width: 0; }
  .om-st-mid .om-stage { max-width: 440px; }
  .om-st-mid .hint { text-align: center; max-width: 360px; line-height: 1.6; }
  @media (max-width: 1240px) { .om-st { grid-template-columns: 1fr 1fr; gap: 24px; } .om-st-mid { grid-column: 1 / -1; grid-row: 1; padding-top: 0; } }
  @media (max-width: 760px) { .om-st { grid-template-columns: 1fr; } }
  .om-pnl { background: linear-gradient(180deg, rgba(255, 255, 255, .03), rgba(255, 255, 255, .015)); border: 1px solid var(--hairline); border-radius: 12px; padding: 16px 20px 20px; display: grid; gap: 12px; align-content: start; }
  .om-pnl-h { display: grid; grid-template-columns: auto auto 1fr; align-items: center; gap: 10px; }
  .om-pnl-ic { display: grid; place-items: center; width: 32px; height: 32px; border-radius: 8px; background: rgba(255, 255, 255, .04); box-shadow: inset 0 0 0 1px var(--hairline); color: var(--text-2); }
  .om-pnl-ic .om-gt { font-size: 11.5px; line-height: 1; }
  .om-pnl-h h3 { margin: 0; font-size: 16px; font-weight: 500; letter-spacing: .01em; }
  .om-pnl-sub { color: var(--muted); font-size: 12.5px; }
  .om-tabs { display: flex; gap: 16px; border-bottom: 1px solid var(--hairline); }
  .om-tabs button { border: 0; background: none; color: var(--text-2); font: inherit; font-size: 13px; padding: 6px 0 9px; cursor: pointer; border-bottom: 2px solid transparent; margin-bottom: -1px; }
  .om-tabs button:hover { color: var(--text); }
  .om-tabs button[aria-selected="true"] { color: var(--accent-hi); border-bottom-color: var(--accent-hi); }
  .om-pnl-b { display: grid; gap: 4px; }
  .om-sub { margin: 10px 0 2px; font-size: 12px; font-weight: 500; color: var(--muted); }
  .om-sub:first-child { margin-top: 2px; }
  .om-sv { width: 100%; max-width: 290px; height: auto; justify-self: center; overflow: visible; margin: 6px 0 4px; }
  .om-sv-grid { fill: none; stroke: rgba(255, 255, 255, .06); stroke-width: .6; stroke-dasharray: 2 3; }
  .om-sv-axis { stroke: rgba(255, 255, 255, .09); stroke-width: .6; }
  .om-sv-ring { fill: none; stroke: var(--accent-hi); stroke-opacity: .85; stroke-width: 1; }
  .om-sv-out { fill: none; stroke: rgba(106, 126, 240, .14); }
  .om-sv-in { fill: rgba(106, 126, 240, .16); stroke: rgba(106, 126, 240, .7); stroke-width: .7; stroke-dasharray: 2 2; }
  .om-sv-anti { fill: none; stroke: rgba(255, 255, 255, .45); stroke-width: .7; stroke-dasharray: 1 2.5; }
  .om-sv-vec { stroke: rgba(106, 126, 240, .55); stroke-width: .8; }
  .om-sv-dot { fill: var(--dim); }
  .om-sv-dot.on { fill: #fff; filter: drop-shadow(0 0 3px var(--accent-hi)); }
  .om-sv-lbl { fill: var(--muted); font-size: 7.5px; font-family: var(--font); letter-spacing: .08em; }
  /* live numbers: sensor (ring) and output (dot), one line each */
  .om-sread { display: grid; grid-template-columns: auto repeat(3, minmax(0, 70px)); justify-content: center; align-items: center; gap: 4px 16px; margin: -2px 0 8px;
    color: var(--muted); font-size: 12px; }
  .om-tread { grid-template-columns: auto minmax(0, 60px) auto minmax(0, 60px); margin-top: 2px; }
  .om-sread b { display: inline-block; min-width: 3.2em; color: var(--text); font-weight: 500; font-variant-numeric: tabular-nums; text-align: right; }
  .om-sr-k { display: inline-flex; align-items: center; gap: 6px; }
  .om-key-dot, .om-key-ring { display: inline-block; width: 7px; height: 7px; border-radius: 50%; }
  .om-key-dot { background: #fff; }
  .om-key-ring { box-shadow: inset 0 0 0 1.2px var(--accent-hi); }
  .om-sv-phys { fill: none; stroke: var(--accent-hi); stroke-width: 1.2; }
  .om-tb-sens { top: .5px !important; bottom: auto !important; width: 7px; height: 7px; margin-left: -3.5px; border-radius: 50%; background: #1b1d21; box-shadow: inset 0 0 0 1.2px var(--accent-hi); }
  .om-tv { display: grid; grid-template-columns: 1fr 40px; align-items: center; gap: 12px; margin: 6px 0 4px; }
  .om-tb { position: relative; height: 8px; border-radius: 4px; background: rgba(255, 255, 255, .05); box-shadow: inset 0 0 0 1px rgba(106, 126, 240, .45); }
  .om-tb i { position: absolute; top: 0; bottom: 0; display: block; }
  .om-tb-fill { left: 0; width: 0; border-radius: 4px; background: linear-gradient(90deg, rgba(106, 126, 240, .35), var(--accent-hi)); }
  .om-tb-dz { left: 0; width: 0; background: repeating-linear-gradient(135deg, rgba(106, 126, 240, .28) 0 2px, transparent 2px 4px); border-radius: 4px 0 0 4px; }
  .om-tb-dz.r { left: auto; right: 0; border-radius: 0 4px 4px 0; }
  .om-tb-act { left: 0; top: -5px !important; bottom: -5px !important; width: 1px; margin-left: -.5px; background: #fff; opacity: .8; }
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
  .om-csave { justify-self: center; }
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
