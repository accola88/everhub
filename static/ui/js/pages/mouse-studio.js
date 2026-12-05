// Mice, key assignment in the "Studio" view: the mouse drawing with lines to its buttons on top (when there is a
// drawing for the model), the assignment categories below – the same building blocks as the keyboard's studio view.
// Only what the driver offers is shown: the categories come from KeyAssignmentTypes, the buttons from KeyAssignment.
import { $, $$, esc, ui, mount, act, toast } from '../core.js';
import { t, tName } from '../i18n.js';
import { get, post, rgbToHex, hexToRgb } from '../api.js';
import { isBlack } from '../effects.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { head } from './device.js';
import { ASSIGN_CATS, CAT_ICON, KA_ICON, inKey, inLabel, valueLabel, capOf, capOrder, capGroup, DI } from './keyboard.js';
import { viewSwitchHtml, bindViewSwitch } from './view-style.js';
import * as sb from './sabre.js';
import { PLACEHOLDER, placeholderKeys, placeholderLight, arrange } from './mouse-placeholder.js';
import { mouseArt, loadArt, artKeys, artLights, sharedNote, ART_CSS } from './msart.js';

let stageObserver = null;   // the ResizeObserver of the mouse drawing shown (mouseHero)

const DRAWINGS = {
  // top view left (x 150-654, y 100-1062), side view (#seitenansicht, x 900-1863, y 547-873 as the file has it): the callouts are laid out
  // like those of the other drawings (mouse-placeholder.js arrange), which also moves the side view to its place
  'sabrev3pro.html': {
    src: '/static/ui/img/sabrev3.svg',
    parts: { 1: ['taste-links'], 2: ['taste-rechts'], 4: ['mausrad-oben', 'mausrad-seitlich'], 8: ['daumentaste-hinten', 'daumentaste-oben-hinten'], 16: ['daumentaste-vorne', 'daumentaste-oben-vorne'] },
    items: [   // where each line starts; side buttons relative to the corner of the side view
      { key: '1', at: [232, 180], side: 'l' },
      { key: '2', at: [590, 200], side: 'r' },
      { key: '4', at: [401, 240], side: 't' },
      { key: '16', view: 'side', at: [382, 134], side: 'tl' },
      { key: '8', view: 'side', at: [538, 124], side: 'tr' }
    ],
    geom: { top: [150, 100, 654, 1062], h: 962, side: { w: 963, top: -20, bot: 346 } },
    side: { x: 900, y: 547 }
  }
};
DRAWINGS['sabrev3proW.html'] = DRAWINGS['sabrev3pro.html'];   // the wireless SABRE v3 has the same shell and buttons

const has = (dev, m) => (dev.methods || []).includes(m);
const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);
const svgCache = new Map();
async function drawing(src) {
  if (!svgCache.has(src)) svgCache.set(src, fetch(src).then((r) => (r.ok ? r.text() : '')).catch(() => ''));
  return svgCache.get(src);
}
const listCache = new Map();
const VALUE_SRC = { 1: '/api/input/media', 3: '/api/input/keyboard', 9: '/api/input/mouse', 10: '/api/macro/' };
async function valuesFor(type) {
  const src = VALUE_SRC[type];
  if (!src) return [];
  if (!listCache.has(src)) listCache.set(src, get(src).then((r) => r.data || {}).catch(() => ({})));
  const data = await listCache.get(src);
  if (type === 10) return Object.entries(data).map(([i, v]) => [i, v.name || i]);
  return Object.entries(data).filter(([i]) => i !== '0').sort((a, b) => a[0] - b[0]).map(([i, v]) => [i, v.Name || v.name || i]);
}

// categories: like the keyboard's, but DPI +/− and sniper sit with the mouse buttons
const MOUSE_CATS = ASSIGN_CATS.map(([c, ts]) => (c === 'mouse' ? [c, [9, 2, 4, 24, 8]] : c === 'func' ? [c, ts.filter((x) => ![2, 4, 8].includes(x))] : [c, ts]));

let selKey = null;     // selected button (bit)
// the button chosen on a mouse's key page stays chosen after a reload (per tab and device; without storage it is forgotten)
export const keyMem = {
  get: (serial) => { try { return sessionStorage.getItem(`ev.mouseKey.${serial}`); } catch { return null; } },
  set: (serial, key) => { try { sessionStorage.setItem(`ev.mouseKey.${serial}`, key); } catch { /* private window */ } }
};
let openCat = null;    // open category
// the primary button cannot be reassigned; the SABRE v3 PRO takes an assignment for every button (one keeps the left click)
const fixedKeys = (dev, d) => new Set(sb.hasButtonAssign(dev) ? [] : [d.DeviceProfile?.LeftHandMode ? '2' : '1']);

const curValOf = (x) => String(x.actionType === 23 ? x.deviceId : x.actionCommand ?? 0);
const btnNameOf = (d, key) => tName('mbtn', (d.KeyAssignment || {})[key]?.name || key);
// what each button does now, as shown under its name
async function buttonTexts(d, dev) {
  const ka = d.KeyAssignment || {}, foreign = d.KeyAssignmentForeign || {}, types = d.KeyAssignmentTypes || {};
  const one = async (key) => {
    const x = ka[key];
    if (foreign[key]) return t('ms.foreign');
    if (x.default !== false) return t('ka.standard');
    if (x.actionType === 25 && dev && sb.hasButtonAssign(dev)) return `${tName('at', types[25] ?? 25)} · ${sb.textSnippet(x.deviceId)}`;
    const v = (await valuesFor(x.actionType)).find(([val]) => String(val) === curValOf(x))?.[1];
    return `${tName('at', types[x.actionType] ?? x.actionType)}${v ? ` · ${valueLabel(x.actionType, v)}` : ''}`;
  };
  return Object.fromEntries(await Promise.all(Object.keys(ka).map(async (key) => [key, await one(key)])));
}

// The mouse drawing with lines to its buttons, for the compact and the studio view; null when there is no drawing at all.
// Use the user's line drawing of the model (or the SABRE v3 drawing); otherwise the generic diagram. `rest` lists the buttons the
// drawing has no place for (they are shown as a list under it). bind(onPick) wires it after mounting: a click on a button or its
// label calls onPick(key).
export async function mouseHero(dev, d, sel) {
  const ka = d.KeyAssignment || {}, foreign = d.KeyAssignmentForeign || {}, FIXED = fixedKeys(dev, d);
  const preferred = DRAWINGS[d.Template || dev.template];
  // the user's line drawing of the model (or of a mouse of the same shape) when there is one
  const art = preferred ? null : mouseArt(dev, d), artData = art ? await loadArt(art.name) : null;
  const texts = await buttonTexts(d, dev);
  const labelOf = (key) => ({ name: btnNameOf(d, key), text: FIXED.has(key) ? t('ms.fixed') : texts[key] });
  let svgText = preferred ? await drawing(preferred.src) : '';
  let own = null, spec = null;
  if (svgText) {
    const lay = arrange(preferred.items.filter((it) => ka[it.key]), labelOf, preferred.geom), s = preferred.side;
    svgText = svgText.replace(/(<g id="seitenansicht" transform="translate\()([-\d.]+) ([-\d.]+)/,
      (m, pre, x, y) => `${pre}${+x + lay.x0 - s.x} ${+y + lay.y0 - s.y}`);
    own = spec = { ...preferred, vb: lay.vb, callouts: lay.callouts };
  }
  if (!own && artData) {
    own = spec = artKeys(artData, art, ka, labelOf);
    svgText = spec.svg;
  }
  if (!own) {
    const raw = await drawing(PLACEHOLDER);
    if (!raw) return null;
    spec = placeholderKeys(raw, ka, labelOf);
    svgText = spec?.svg;
  }
  if (!spec || !svgText) return null;
  const rest = Object.keys(ka).filter((key) => !spec.callouts[key] && !FIXED.has(key)).sort((a, b) => a - b);
  const changed = (key) => !FIXED.has(key) && !!ka[key] && (ka[key].default === false || !!foreign[key]);
  const vb = spec.vb, pos = (x, y) => `left:${((x - vb.x) / vb.w) * 100}%;top:${((y - vb.y) / vb.h) * 100}%`;
  const labels = Object.entries(spec.callouts).filter(([key]) => ka[key]).map(([key, c]) => {
    const [x, y] = c.pts[c.pts.length - 1], isFixed = FIXED.has(key);
    const name = btnNameOf(d, key), action = isFixed ? t('ms.fixed') : texts[key];
    return `<button type="button" class="ms-lab s-${c.side} ${key === sel ? 'sel' : ''} ${changed(key) ? 'changed' : ''} ${isFixed ? 'fixed' : ''}" data-mkey="${key}" style="${pos(x, y)}"
      title="${esc(`${name} · ${action}`)}" aria-label="${esc(`${name} · ${action}`)}" ${isFixed ? 'disabled' : ''}>
      <span class="ms-lab-n">${esc(name)}</span><span class="ms-lab-a">${esc(action)}</span></button>`;
  }).join('');
  const html = `<div class="hero ms-hero ms-keys"><div class="ms-stage" data-stage style="--ms-ratio:${vb.w} / ${vb.h}${vb.maxW ? `;--ms-max:${vb.maxW}px` : ''}">${svgText}<div class="ms-callouts">${labels}</div></div>
    <span class="hint">${t(d.OnboardKeys ? 'ms.hintOnboard' : 'ms.hint')}</span>${own ? sharedNote(spec.from) : `<span class="hint ms-ph">${t('dev.artPlaceholder')}</span>`}</div><style>${CSS}${ART_CSS}</style>`;
  const bind = (onPick) => {
    const stage = $('[data-stage]'), svg = stage?.querySelector('svg');
    if (!svg) return;
    svg.setAttribute('viewBox', `${vb.x} ${vb.y} ${vb.w} ${vb.h}`);
    svg.removeAttribute('width'); svg.removeAttribute('height');
    Object.entries(spec.parts).forEach(([key, ids]) => ids.forEach((id) => {
      const el = svg.getElementById(id); if (!el) return;
      el.classList.add('ms-part'); el.dataset.mkey = key;
      el.classList.toggle('fixed', FIXED.has(key));
      el.classList.toggle('sel', key === sel);
      el.classList.toggle('changed', changed(key));
    }));
    const lines = Object.entries(spec.callouts).filter(([key]) => ka[key]).map(([key, c]) =>
      `<polyline class="ms-line ${key === sel ? 'sel' : ''}" points="${c.pts.map((p) => p.join(',')).join(' ')}"/>`).join('');
    svg.insertAdjacentHTML('beforeend', `<g class="ms-lines">${lines}</g>`);
    // the drawings keep their size: a stage wider than the page reaches into the free room of the main area beside it (centred, never
    // beyond it). Where even that is clearly too narrow (the labels keep their size, they would run into the lines), the labels become a
    // list under the drawing (.ms-narrow).
    const main = stage.closest('main');
    if (main && vb.maxW) {
      // one observer at a time: it watches the main area, which outlives the page (the last one would keep its page alive
      // until the main area changes size)
      stageObserver?.disconnect();
      const ro = stageObserver = new ResizeObserver(() => {
        if (!stage.isConnected) { ro.disconnect(); return; }
        const cs = getComputedStyle(main), room = main.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight);
        const hero = stage.parentElement.clientWidth, w = Math.min(vb.maxW, room), narrow = hero <= 760 || w < vb.maxW * 0.9;
        stage.parentElement.classList.toggle('ms-narrow', narrow);
        stage.style.width = !narrow && w > hero ? `${w}px` : '';
        stage.style.marginInline = !narrow && w > hero ? `${(hero - w) / 2}px` : '';
      });
      ro.observe(main);
    }
    $$('[data-mkey]', stage).forEach((el) => el.addEventListener('click', () => { if (!FIXED.has(el.dataset.mkey)) onPick(el.dataset.mkey); }));
  };
  return { html, bind, rest };
}

// The mouse with its lighting zones, using the model drawing when available.
// (zones = [[index, zone]], extras = keys of the extra colours "DPIColor" / "SniperColor"). null when nothing can be drawn. After mounting,
// bind(openColour) colours the zones with the colours of the page's colour fields; paint(key, colour) follows a colour (also the preview of
// an effect); a click on a zone calls openColour(key); select(key) marks the zone that is open in the colour card.
export async function mouseLightArt(dev, d, zones, extras = []) {
  if (sb.isSabre(dev, d)) return null;
  const list = [...zones.map(([k, z]) => [k, z.Name || '']), ...extras.map((k) => [k, k === 'DPIColor' ? 'DPI' : 'Sniper'])];
  const names = Object.fromEntries(list.map(([k, n]) => [k, extras.includes(k) ? t(k === 'DPIColor' ? 'mouse.dpiColor' : 'mouse.sniperColor') : tName('zone', n || `#${k}`)]));
  const drawn = mouseArt(dev, d), drawnData = drawn && list.length ? await loadArt(drawn.name) : null;
  const lit = drawnData ? artLights(drawnData, drawn, list, names) : null;
  if (lit) return litArt(lit);
  if (!list.length) return null;
  const raw = await drawing(PLACEHOLDER);
  if (!raw) return null;
  const art = placeholderLight(raw, list, d.KeyAssignment);
  if (!art) return null;
  const vb = art.vb;
  const html = `<div class="hero ms-hero ms-light"><div class="ms-stage" data-stage style="aspect-ratio:${vb.w} / ${vb.h}">${art.svg}</div>
    <span class="hint">${t('ms.zonesHint')}</span><span class="hint ms-ph">${t('dev.artPlaceholder')}</span></div><style>${CSS}</style>`;
  const els = {};
  const paint = (key, colour) => (els[key] || []).forEach((el) => el.style.setProperty('--zc', isBlack(colour) ? null : colour));
  const bind = (colourOf, openColour) => {
    const svg = $('[data-stage] svg');
    if (!svg) return;
    svg.setAttribute('viewBox', `${vb.x} ${vb.y} ${vb.w} ${vb.h}`);
    svg.removeAttribute('width'); svg.removeAttribute('height');
    Object.entries(art.shapes).forEach(([key, ids]) => {
      els[key] = ids.map((id) => svg.getElementById(id)).filter(Boolean);
      els[key].forEach((el) => {
        el.classList.add('ms-zone');
        el.insertAdjacentHTML('afterbegin', `<title>${esc(names[key] || key)}</title>`);
        el.setAttribute('role', 'button');
        el.setAttribute('aria-label', names[key] || key);
        el.setAttribute('tabindex', '0');
        el.addEventListener('click', () => openColour(key));
        el.addEventListener('keydown', (event) => {
          if (event.key !== 'Enter' && event.key !== ' ') return;
          event.preventDefault();
          openColour(key);
        });
      });
      const c = colourOf(key);
      if (c) paint(key, c);
    });
  };
  const select = (key) => Object.entries(els).forEach(([k, list]) => list.forEach((el) => el.classList.toggle('sel', k === String(key))));
  return { html, bind, paint, select };
}

// the zones on the user's drawing: bind(colourOf, openColour) colours them and opens a zone's colour on a click
function litArt(lit) {
  const vb = lit.vb;
  const html = `<div class="hero ms-hero ms-light"><div class="ms-stage" data-stage style="aspect-ratio:${vb.w} / ${vb.h}">${lit.svg}</div>
    <span class="hint">${t('ms.zonesHint')}</span>${sharedNote(lit.from)}</div><style>${CSS}${ART_CSS}</style>`;
  const els = {};
  const paint = (key, colour) => (els[key] || []).forEach((el) => el.style.setProperty('--zc', isBlack(colour) ? null : colour));
  const bind = (colourOf, openColour) => {
    const stage = $('[data-stage]');
    if (!stage) return;
    lit.keys.forEach((key) => {
      els[key] = $$(`.msa-zone[data-zone="${key}"]`, stage);
      els[key].forEach((el) => {
        el.addEventListener('click', () => openColour(key));
        el.addEventListener('keydown', (event) => {
          if (event.key !== 'Enter' && event.key !== ' ') return;
          event.preventDefault();
          openColour(key);
        });
      });
      const c = colourOf(key);
      if (c) paint(key, c);
    });
  };
  const select = (key) => Object.entries(els).forEach(([k, list]) => list.forEach((el) => el.classList.toggle('sel', k === String(key))));
  return { html, bind, paint, select };
}

export async function renderStudio(dev, d, again) {
  const ka = d.KeyAssignment || {}, foreign = d.KeyAssignmentForeign || {}, onboard = !!d.OnboardKeys;
  const FIXED = fixedKeys(dev, d), sabre = sb.hasButtonAssign(dev);
  const buttons = sorted(ka);
  const assignable = buttons.filter(([k]) => !FIXED.has(k));
  const mem = keyMem.get(dev.serial);
  if (mem != null) selKey = mem;
  if (!assignable.some(([k]) => k === selKey)) selKey = assignable[0]?.[0] ?? null;
  const k = ka[selKey] || null;
  const types = d.KeyAssignmentTypes || {};
  const typeIds = Object.keys(types).map(Number);
  const typeName = (id) => tName('at', types[id] ?? id);
  const cats = MOUSE_CATS.map(([id, ts]) => [id, ts.filter((x) => typeIds.includes(x))]).filter(([, ts]) => ts.length);
  const known = new Set(MOUSE_CATS.flatMap(([, ts]) => ts));
  const more = typeIds.filter((x) => !known.has(x));
  if (more.length) cats.push(['more', more]);
  const catOf = (type) => cats.find(([, ts]) => ts.includes(type))?.[0];
  if (!openCat || !cats.some(([c]) => c === openCat)) openCat = (k && k.default === false && catOf(k.actionType)) || cats[0]?.[0];
  const curVal = curValOf;
  const isCur = (type, value = '0') => k && k.default === false && k.actionType === type && curVal(k) === String(value);
  const btnName = (key) => btnNameOf(d, key);
  const texts = await buttonTexts(d, dev);

  // the drawing with its callouts (the model's own or the placeholder); the buttons it has no place for, or all of them without a drawing,
  // are a plain list (under the drawing)
  const drawn = await mouseHero(dev, d, selKey);
  const rows = (keys) => `<div class="ms-list">${keys.map((key) => `<button type="button" class="ms-row ${key === selKey ? 'sel' : ''}" data-mkey="${key}">
      <span class="ms-lab-n">${esc(btnName(key))}</span><span class="ms-lab-a">${esc(texts[key])}</span></button>`).join('')}</div>`;
  const hero = drawn ? drawn.html + (drawn.rest.length ? rows(drawn.rest) : '') : rows(assignable.map(([key]) => key));

  // the pane of the open category
  const btn = (type, value, label, icon = '') => `<button type="button" class="ka-btn" data-ka-type="${type}" data-ka-val="${esc(value)}" aria-pressed="${!!isCur(type, value)}">${icon}<span>${esc(label)}</span></button>`;
  const ts = cats.find(([c]) => c === openCat)?.[1] || [];
  let pane = '';
  if (openCat === 'key') {
    const vals = await valuesFor(3), groups = { basic: [], func: [], system: [], numpad: [] };
    vals.forEach(([v, n]) => { const g = capGroup(n); if (g) groups[g].push([v, n]); });
    Object.values(groups).forEach((l) => l.sort(capOrder));
    pane = `<div class="ka-search"><input class="set-in" type="search" placeholder="${esc(t('ka.search'))}" aria-label="${esc(t('ka.search'))}" data-ka-q></div>
      ${Object.entries(groups).filter(([, l]) => l.length).map(([g, l]) => `<details class="ka-group" open><summary>${t(`ka.g.${g}`)}</summary>
        <div class="ka-caps">${l.map(([v, n]) => `<button type="button" class="ka-cap" data-ka-type="3" data-ka-val="${esc(v)}" data-name="${esc(n.toLowerCase())}" title="${esc(n)}" aria-pressed="${!!isCur(3, v)}">${esc(capOf(n))}</button>`).join('')}</div></details>`).join('')}
      <p class="set-note" data-ka-none hidden>${t('ka.none')}</p>`;
  } else if (openCat === 'mouse' || openCat === 'media') {
    const parts = [];
    for (const type of ts) {
      if (type === 9 || type === 1) (await valuesFor(type)).forEach(([v, n]) => parts.push(btn(type, v, inLabel(n), KA_ICON[inKey(n)] || '')));
      else parts.push(btn(type, '0', typeName(type), KA_ICON[`t${type}`] || ''));
    }
    pane = `<div class="ka-btns grid">${parts.join('')}</div>`;
  } else if (openCat === 'macro') {
    const vals = await valuesFor(10);
    pane = vals.length ? `${sabre ? `<div class="ka-sub sb-sub">${sb.holdSwitch(k && k.default === false && k.actionType === 10 && k.actionHold)}</div>` : ''}<div class="ka-btns grid">${vals.map(([v, n]) => btn(10, v, n, CAT_ICON.macro)).join('')}</div><p class="ka-link"><a href="#/macros">${t('ka.editMacros')}</a></p>`
      : `<p class="set-note">${t('ka.noMacros')} <a href="#/macros/new">${t('ka.newMacro')}</a></p>`;
    if (onboard) pane += `<p class="set-note">${t('ms.macroOnboard')}</p>`;
  } else if (openCat === 'text') {
    pane = `${sb.textField(sb.TEXT_MAX, k ? sb.sabreText(k) : '')}<div class="actions sb-text-actions"><button type="button" class="btn primary small" data-sb-textsave>${t('sb.textSave')}</button></div>`;
  } else {
    pane = `<div class="ka-btns grid">${ts.map((type) => btn(type, '0', type === 0 ? t('ka.noFunction') : typeName(type), KA_ICON[`t${type}`] || '')).join('')}</div>`;
  }

  // sniper only works while the button is held and never on release (the request below forces both): shown fixed, with the reason
  const sniper = k?.actionType === 8;
  const why = (rule) => (sniper ? ` title="${esc(t(rule))}"` : '');
  const off = sniper ? ' disabled' : '';
  const options = k && !onboard ? `<label class="ka-opt"${why('mouse.ruleSniperHold')}>${ui.toggle(sniper || !!k.actionHold, t('keys.hold'), `data-ka-hold${off}`)}<span>${t('keys.hold')}</span></label>
      <label class="ka-opt"${why('mouse.ruleSniperRelease')}>${ui.toggle(!sniper && !!k.onRelease, t('mouse.onRelease'), `data-ka-release${off}`)}<span>${t('mouse.onRelease')}</span></label>` : '';
  mount(`ms-${dev.serial}-studio`, `
    ${head(dev, viewSwitchHtml())}
    ${hero}
    <section class="ks-bottom ka-bottom ms-bottom" aria-label="${esc(t('nav.keys'))}">
      <div class="ka-head">
        <kbd class="ka-key">${esc(k ? btnName(selKey) : '–')}</kbd><span class="ka-now">${esc(k ? texts[selKey] : t('ka.pickKey'))}</span>
        <span class="grow"></span>
        ${options}
        ${k && (k.default === false || foreign[selKey]) ? `<button type="button" class="ka-reset" data-ka-reset>${DI.reset}<span>${t('ka.toStandard')}</span></button>` : ''}
      </div>
      <nav class="ka-cats" aria-label="${esc(t('ka.cats'))}">${cats.map(([c]) => `<button type="button" class="ka-cat" data-ka-cat="${c}" aria-current="${c === openCat}">${CAT_ICON[c] || ''}<span>${t(`ka.cat.${c}`)}</span></button>`).join('')}</nav>
      <div class="ka-pane ${k ? '' : 'is-off'}" ${k ? '' : 'inert'}>
        <div class="ka-ph"><h3>${t(`ka.cat.${openCat}`)}</h3><p>${esc(t(`ka.hint.${openCat === 'mouse' ? 'mouseBtn' : openCat}`, { key: k ? btnName(selKey) : '–' }))}</p></div>
        ${pane}</div>
      ${onboard ? `<p class="ms-onboard">${t('ms.onboard')}</p>` : ''}
      ${sabre ? `<p class="ms-onboard ${selKey === '1' ? 'warn' : ''}">${t('sb.leftHint')}</p>` : ''}
    </section>
    <style>${CSS}</style>`, 'wide kb-page ks-page ms-page');

  bindViewSwitch(again);
  // drawing (or list): a click on a button or its label selects it
  const pick = (key) => { selKey = key; keyMem.set(dev.serial, key); openCat = null; again(); };
  drawn?.bind(pick);
  $$('.ms-row[data-mkey]').forEach((el) => el.addEventListener('click', () => pick(el.dataset.mkey)));
  $$('[data-ka-cat]').forEach((b) => b.addEventListener('click', () => { openCat = b.dataset.kaCat; again(); }));

  // a click on a choice assigns at once (the same request as the compact view)
  const tx = sabre && openCat === 'text' ? sb.bindText(sb.TEXT_MAX, () => syncText()) : null;
  const syncText = () => { const b = $('[data-sb-textsave]'); if (b && tx) b.disabled = !tx.ok(); };
  syncText();
  const send = async (type, val, reset = false) => {
    if (sabre) {
      // the SABRE stores everything in one request; the backend refuses a missing left click and a bad text and says why
      if (type === 25 && !reset && !tx?.ok()) return toast(t('sb.textInvalid'), 'warn');
      const a = reset ? { default: true } : sb.assignmentOf(type, val, { hold: !!$('[data-sb-hold]')?.checked, text: type === 25 ? tx.value() : '' });
      if (await sb.sabreAssign(dev, +selKey, a, reset ? t('keys.resetDone') : t('keys.saved'))) await refreshDevice(dev.serial);
      return again();
    }
    const body = {
      deviceId: dev.serial, keyIndex: +selKey, enabled: reset,
      // sniper only works while the button is held; stored in the mouse the button always acts while it is held
      pressAndHold: reset ? false : type === 8 || !!$('[data-ka-hold]')?.checked,
      onRelease: reset || type === 8 ? false : !!$('[data-ka-release]')?.checked,
      keyAssignmentType: reset ? 0 : type
    };
    if (type === 23 && !reset) body.keyAssignmentValueString = String(val); else body.keyAssignmentValue = reset ? 0 : +val || 0;
    if (await act(post('/api/mouse/updateKeyAssignment', body), reset ? t('keys.resetDone') : t('keys.saved'))) await refreshDevice(dev.serial);
    again();
  };
  $('.ka-pane')?.addEventListener('click', (e) => { const b = e.target.closest('[data-ka-type]'); if (b && k) send(+b.dataset.kaType, b.dataset.kaVal); });
  $('[data-ka-reset]')?.addEventListener('click', () => send(0, 0, true));
  $('[data-sb-textsave]')?.addEventListener('click', () => { if (k) send(25, 0); });
  $('[data-sb-hold]')?.addEventListener('change', () => { if (k && k.default === false && k.actionType === 10) send(10, curVal(k)); });
  $$('[data-ka-hold], [data-ka-release]').forEach((x) => x.addEventListener('change', () => { if (k && k.default === false) send(k.actionType, curVal(k)); }));
  const q = $('[data-ka-q]');
  q?.addEventListener('input', () => {
    const s = q.value.trim().toLowerCase(); let n = 0;
    $$('.ka-cap').forEach((c) => { const on = !s || c.dataset.name.includes(s) || c.textContent.toLowerCase().includes(s); c.hidden = !on; n += on; });
    $$('.ka-group').forEach((g) => { g.hidden = ![...g.querySelectorAll('.ka-cap')].some((c) => !c.hidden); });
    $('[data-ka-none]').hidden = n > 0;
  });
}

// labels around the drawing in the line of the OMEGA drawing; the selected button, its label and its line in the accent colour
const CSS = `
  .ms-hero { grid-column: 1 / -1; display: grid; justify-items: center; gap: 28px; margin-bottom: 12px; }
  .ms-stage { position: relative; width: min(100%, var(--ms-max, 720px)); }   /* --ms-max: as wide as the layout of the drawing needs */
  .ms-keys .ms-stage { aspect-ratio: var(--ms-ratio); }
  .ms-callouts { display: contents; }
  .ms-stage svg { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; }
  .ms-stage .ms-part { cursor: pointer; transition: stroke .2s, fill .2s; }
  .ms-stage .ms-part, .ms-stage .ms-part * { pointer-events: visibleFill; }
  .ms-stage g.ms-part > path:first-child { fill: transparent; }
  .ms-stage .ms-part.changed, .ms-stage .ms-part.changed * { stroke: var(--accent); stroke-opacity: .6; }
  .ms-stage .ms-part.sel, .ms-stage .ms-part.sel * { stroke: var(--accent); stroke-opacity: 1; fill: var(--accent-soft); }
  .ms-stage .ms-part.fixed { cursor: default; }
  /* only the line of the selected button is shown (it fades in); the others stay hidden, the labels alone stand around the drawing */
  .ms-stage .ms-line { display: none; fill: none; stroke: var(--accent); stroke-opacity: .85; stroke-width: 1; stroke-linejoin: round; vector-effect: non-scaling-stroke; pointer-events: none; }
  .ms-stage .ms-line.sel { display: inline; animation: ms-line-in .25s var(--ease, ease-out); }
  @keyframes ms-line-in { from { opacity: 0; } }
  .ms-lab { position: absolute; transform: translateY(-50%); display: grid; gap: 1px; padding: 2px 8px; background: none; border: 0; color: var(--text); text-align: left; cursor: pointer; white-space: nowrap; font: inherit; }
  .ms-lab.s-l { transform: translate(-100%, -50%); text-align: right; }
  .ms-lab.s-t { transform: translate(-50%, -100%); text-align: center; justify-items: center; }
  .ms-lab.s-b { transform: translate(-50%, 0); text-align: center; justify-items: center; }
  /* too narrow for the labels beside the drawing (set by mouseHero): the drawing alone, the labels as a list under it */
  .ms-keys.ms-narrow .ms-stage { width: 100%; aspect-ratio: auto; }
  .ms-keys.ms-narrow .ms-stage > svg { position: relative; display: block; height: auto; aspect-ratio: var(--ms-ratio); }
  .ms-keys.ms-narrow .ms-lines { display: none; }
  .ms-keys.ms-narrow .ms-callouts { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 145px), 1fr)); gap: 4px; }
  .ms-keys.ms-narrow .ms-lab { position: static; transform: none; text-align: left; justify-items: start; white-space: normal; overflow-wrap: anywhere; padding: 6px 8px; }
  .ms-keys.ms-narrow .ms-lab.sel { border-radius: 6px; background: var(--surface-hi); }
  .ms-lab-n { font-size: 13px; font-weight: 500; }
  .ms-lab-a { font-size: 12px; color: var(--muted); }
  .ms-lab.changed .ms-lab-a { color: var(--accent); }
  .ms-lab.sel .ms-lab-n { color: var(--accent); }
  .ms-lab.fixed { cursor: default; opacity: .45; }
  .ms-lab:hover:not(.fixed) .ms-lab-n { color: var(--accent); }
  .ms-ph { max-width: 56ch; margin-top: -18px; text-align: center; }
  /* lighting zones of the placeholder: a strip is a thick line, an area a filled shape, both in the zone's colour */
  .ms-stage .ms-zone { cursor: pointer; transition: stroke-width .15s; }
  .ms-stage .zone-logo { fill: var(--zc, transparent); stroke: none; font-size: 46px; font-weight: 600; pointer-events: bounding-box; }
  .ms-stage .strip { stroke: var(--zc, #6b6e76); stroke-width: 10; fill: none; }
  .ms-stage .area { stroke: var(--zc, #f1f2ef); fill: var(--zc, transparent); fill-opacity: .6; }
  .ms-stage .strip.ms-zone:hover { stroke-width: 15; }
  .ms-stage .area.ms-zone:hover { fill-opacity: .85; }
  .ms-stage .ms-zone.sel { filter: drop-shadow(0 0 2px var(--accent)) drop-shadow(0 0 4px var(--accent)); }
  .ms-light .ms-stage { width: min(100%, 560px); }
  @media (max-width: 650px) {
    .ms-bottom { grid-template-columns: minmax(0, 1fr); gap: 12px; }
    .ms-bottom .ka-cats { display: flex; flex-wrap: wrap; }
    .ms-bottom .ka-pane { padding-left: 0; border-left: none; }
    .ms-bottom .ka-btns.grid { grid-template-columns: repeat(auto-fill, minmax(min(100%, 170px), 1fr)); }
  }
  .ms-list { display: grid; gap: 2px; width: min(100%, 520px); margin: 8px auto 0; }
  .ms-row { display: flex; justify-content: space-between; gap: 16px; padding: 10px 14px; border: 0; border-radius: 7px; background: none; color: var(--text); font: inherit; cursor: pointer; }
  .ms-row:hover { background: var(--surface); }
  .ms-row.sel { background: var(--surface-hi); }
  .ms-onboard { grid-column: 1 / -1; margin: 18px 0 0; color: var(--muted); font-size: 12px; }
  .ms-onboard + .ms-onboard { margin-top: 6px; }
  .ms-onboard.warn { color: var(--warm); }
`;

/* ------------------------------------------------------------- DPI: stage bar ------------------------------------------------------------- */
// A logarithmic scale min..max with a marker per stage, the stages as chips, the chosen stage large below.
// Values are drafts until the save icon stores them (same requests as the compact view).
const dpiDraft = new Map();   // serial -> { stage: dpi } not saved yet
const colDraft = new Map();   // serial -> { stage: '#rrggbb' } not saved yet
let dsSel = null;
const TICKS = [200, 400, 800, 1600, 3200, 6400, 12800, 25600];
const fmtDpi = (v) => (v >= 10000 ? `${+(v / 1000).toFixed(1)}k` : String(v));

// The markers on the scale can be dragged and moved with the arrow keys. Nothing new is decided here: the value follows the pointer on the
// logarithmic scale, snaps to the device's DPIStep and stays within MinDPI..MaxDPI, exactly like the slider and the +/- buttons below; the
// stages stay independent of each other (the editor and the backend know no order and allow equal values). The result is the same unsaved
// draft the slider makes: nothing is sent, the save icon does that. A stage that is switched off has no marker, so it cannot be dragged.
let cur = null;      // the page as drawn last (scale, limits, how to set a draft): a drag outlives a redraw, so it reads this and not a closure
let drag = null;     // { key, id, x0, grab, moved } while a marker is held
let refocus = null;  // marker that gets the focus after the next drawing (pressing another stage's marker draws the page again)
const DRAG_MIN = 3;  // pixels the pointer has to travel before a press becomes a drag: a click stays a click

const holdMark = (m) => { try { m.setPointerCapture(drag.id); } catch { /* the pointer is already gone */ } };
function dragging(on) {
  document.body.classList.toggle('ds-dragging', on);
  $(`[data-mark="${drag?.key}"]`)?.classList.toggle('drag', on);
}
function stopDrag() {
  document.removeEventListener('pointermove', dragMove);
  document.removeEventListener('pointerup', dragEnd);
  document.removeEventListener('pointercancel', dragEnd);
  dragging(false);
  drag = null;
}
// Close stages overlap and the selected marker lies on top: the press takes the marker whose centre is nearest to the pointer (the selected
// one at a tie), so a covered neighbour can be picked at its own centre and not only at the sliver that sticks out
function markUnder(e) {
  const hit = $$('[data-mark]').map((m) => {
    const r = m.getBoundingClientRect();
    return { m, d: Math.abs(e.clientX - (r.left + r.width / 2)) - (m.dataset.mark === dsSel ? 0.5 : 0), reach: r.width / 2 };
  }).filter((x) => x.d <= x.reach).sort((x, y) => x.d - y.d);
  return hit[0]?.m || e.currentTarget;
}
function markDown(e) {
  if (!cur || e.button !== 0) return;   // the primary mouse button, a finger or a pen
  stopDrag();   // a second finger / a lost release: only the newest press counts
  const m = markUnder(e), k = m.dataset.mark, r = m.getBoundingClientRect();
  // grab: where on the marker it was held, so it does not jump to the pointer
  drag = { key: k, id: e.pointerId, x0: e.clientX, grab: r.left + r.width / 2 - e.clientX, moved: false };
  document.addEventListener('pointermove', dragMove);
  document.addEventListener('pointerup', dragEnd);
  document.addEventListener('pointercancel', dragEnd);
  // like a click: the pressed marker's stage is selected (the page is drawn again, which takes over the held pointer)
  if (k !== dsSel) { dsSel = k; refocus = k; cur.again(); } else holdMark(m);
}
function dragMove(e) {
  if (!drag || e.pointerId !== drag.id) return;
  const sc = $('[data-scale]');
  if (!sc || !cur) return stopDrag();   // the page is gone
  if (!drag.moved) {
    if (Math.abs(e.clientX - drag.x0) < DRAG_MIN) return;
    drag.moved = true; dragging(true);
  }
  const r = sc.getBoundingClientRect();
  cur.set(drag.key, cur.snap(cur.fromPos(Math.max(0, Math.min(1, (e.clientX + drag.grab - r.left) / r.width)))));
}
function dragEnd(e) { if (drag && e.pointerId === drag.id) stopDrag(); }
// arrows: one step, with Shift ten (left / down lower, right / up higher, like a slider)
function markKey(e) {
  const dir = { ArrowRight: 1, ArrowUp: 1, ArrowLeft: -1, ArrowDown: -1 }[e.key];
  if (!dir || !cur || e.altKey || e.ctrlKey || e.metaKey) return;
  e.preventDefault();
  cur.nudge(e.currentTarget.dataset.mark, dir * (e.shiftKey ? 10 : 1));
}

export function renderDpiStudio(dev, d, again) {
  const p = d.DeviceProfile || {};
  // SABRE: all six stages, each one on or off (a switched-off stage is not in the profile and has no marker on the scale);
  // its colours are written at once (device settings), not with the save icon
  const switches = sb.hasStageSwitches(dev, d), stageColors = switches && sb.sabreStageColor(dev, d);
  const all = switches ? sb.sabreStages(dev, d) : sorted(p.Profiles), stages = all.filter(([, s]) => !s.off);
  const min = +d.MinDPI || 100, max = +d.MaxDPI || 26000, step = +d.DPIStep || 50;
  const perStageColour = has(dev, 'SaveMouseDpiColors') && stages.some(([, s]) => s.Color);
  const canActive = has(dev, 'UpdateActiveDPI');
  const active = String(p.Profile ?? '');
  if (!all.some(([k]) => k === dsSel)) dsSel = stages.some(([k]) => k === active) ? active : stages[0]?.[0];
  const cdraft = colDraft.get(dev.serial) || {};
  const draftNow = () => dpiDraft.get(dev.serial) || {};   // read again every time: the markers change it without drawing the page again
  const valOf = (k, s) => draftNow()[k] ?? (+s.Value || min);
  const colOf = (k, s) => cdraft[k] ?? (s.Color ? rgbToHex(s.Color) : null);
  const nDirty = () => Object.keys(draftNow()).length + Object.keys(colDraft.get(dev.serial) || {}).length;
  const dirty = nDirty() > 0;
  const lmin = Math.log(min), lmax = Math.log(max);
  const posOf = (v) => ((Math.log(Math.max(min, Math.min(max, v))) - lmin) / (lmax - lmin)) * 100;
  const fromPos = (f) => Math.exp(lmin + f * (lmax - lmin));
  const snap = (v) => Math.max(min, Math.min(max, Math.round(v / step) * step));
  const name = (s, k) => tName('stage', s.name || `#${k}`);
  const short = (s, k) => (s.Sniper ? 'S' : (/\d+/.exec(s.name || '')?.[0] ?? String(+k + 1)));
  const byKey = Object.fromEntries(all), sel = byKey[dsSel] || {}, selVal = valOf(dsSel, sel), off = sel.off ? 'disabled' : '';
  const ticks = [min, ...TICKS.filter((v) => v > min * 1.4 && v < max / 1.4), max];
  const dot = (k, s) => { const c = colOf(k, s); return c ? `<i class="ds-dot" style="background:${c}"></i>` : ''; };

  mount(`ms-${dev.serial}-dpis`, `
    ${head(dev, viewSwitchHtml())}
    <section class="ds" aria-label="${esc(t('mouse.stages'))}">
      <div class="ds-scale" data-scale>
        <div class="ds-track"></div>
        ${ticks.map((v) => `<span class="ds-tick" style="left:${posOf(v)}%">${fmtDpi(v)}</span>`).join('')}
        ${stages.map(([k, s]) => `<button type="button" class="ds-mark ${k === dsSel ? 'sel' : ''} ${k === active ? 'act' : ''} ${s.Sniper ? 'sn' : ''}" data-ds="${k}" data-mark="${k}"
          style="left:${posOf(valOf(k, s))}%" title="${esc(`${name(s, k)}: ${valOf(k, s)} DPI`)}"><span>${esc(short(s, k))}</span></button>`).join('')}
      </div>
      <div class="ds-chips">${all.map(([k, s]) => `<button type="button" class="ds-chip ${k === dsSel ? 'sel' : ''} ${s.off ? 'off' : ''}" data-ds="${k}">
        ${dot(k, s)}<span class="ds-chip-n">${esc(name(s, k))}${k === active ? `<em>${t('mouse.active')}</em>` : ''}${s.pure ? `<em class="cal" title="${esc(t('sb.calibratedHint'))}">${t('sb.calibrated')}</em>` : ''}</span><b data-chip-val="${k}">${valOf(k, s)}</b></button>`).join('')}</div>
      <div class="ds-edit">
        <div class="ds-title">${esc(name(sel, dsSel))}
          ${sel.off ? `<span class="ds-note">${t('sb.stageOff')}</span>` : sel.Sniper ? `<span class="ds-note">${t('mouse.sniperNote')}</span>` : dsSel === active ? `<span class="ds-badge">${t('ms.activeStage')}</span>`
            : canActive ? `<button type="button" class="btn small" data-ds-active>${t('mouse.setActive')}</button>` : ''}
          ${sel.pure ? `<span class="ds-note" title="${esc(t('sb.calibratedHint'))}">${t('sb.calibrated')}</span>` : ''}</div>
        <div class="ds-value"><input class="ds-num" type="text" inputmode="numeric" value="${selVal}" data-ds-num aria-label="DPI" ${off}><span>DPI</span></div>
        <div class="ds-slide">
          <button type="button" class="ds-step" data-ds-step="-1" aria-label="−${step}" ${off}>−</button>
          <input type="range" min="0" max="1000" step="1" value="${Math.round(posOf(selVal) * 10)}" data-ds-range aria-label="DPI" ${off}>
          <button type="button" class="ds-step" data-ds-step="1" aria-label="+${step}" ${off}>+</button>
        </div>
        <div class="ds-range-l"><span>${min}</span><span>${t('mouse.range')} · ${step} DPI</span><span>${max}</span></div>
        ${switches ? `<label class="ds-col">${t('sb.stageOn')} ${sb.stageSwitch(dsSel, sel)}</label>` : ''}
        ${(perStageColour || stageColors) && colOf(dsSel, sel) ? `<label class="ds-col">${t('mouse.stageColor', { n: name(sel, dsSel) })}
          <span class="cpick" style="background:${colOf(dsSel, sel)}"><input type="color" value="${colOf(dsSel, sel)}" ${stageColors ? `data-sb-col="${dsSel}"` : 'data-ds-col'} aria-label="${esc(t('mouse.stageColor', { n: name(sel, dsSel) }))}"></span></label>` : ''}
      </div>
      <div class="ds-foot">
        ${switches && sb.canResetDpi(dev) ? `${sb.resetBlock()}<span class="hint ds-reset-hint">${t('sb.dpiResetHint')}</span>` : ''}
        <span class="ds-dirty">${dirty ? t('ms.unsaved') : ''}</span>
        <button type="button" class="ds-icb" data-ds-reset ${dirty ? '' : 'disabled'} title="${esc(t('ms.discard'))}" aria-label="${esc(t('ms.discard'))}">${DI.reset}</button>
        <button type="button" class="ds-icb accent" data-ds-save ${dirty ? '' : 'disabled'} title="${esc(t('mouse.saveDpi'))}" aria-label="${esc(t('mouse.saveDpi'))}">${DI.save}</button>
      </div>
    </section>
    <style>${DPI_CSS}</style>`, 'wide ms-page');

  bindViewSwitch(again);
  const baseOf = (k) => +byKey[k]?.Value || min;
  // while dragging (slider, marker, key): move the marker and the numbers without drawing the page again
  const paint = (k, v, fromSlider) => {
    const m = $(`[data-mark="${k}"]`);
    if (m) { m.style.left = `${posOf(v)}%`; m.title = `${name(byKey[k], k)}: ${v} DPI`; }
    const c = $(`[data-chip-val="${k}"]`);
    if (c) c.textContent = v;
    if (k === dsSel) {
      const n = $('[data-ds-num]'), r = $('[data-ds-range]');
      if (n) n.value = v;
      if (r && !fromSlider) { r.value = Math.round(posOf(v) * 10); r.style.setProperty('--p', `${r.value / 10}%`); }   // the slider moves itself
    }
    const open = nDirty() > 0;
    const dd = $('.ds-dirty'); if (dd) dd.textContent = open ? t('ms.unsaved') : '';
    $$('[data-ds-save], [data-ds-reset]').forEach((b) => { b.disabled = !open; });
  };
  const setDraft = (v, redraw, k = dsSel, fromSlider = false) => {
    const dd = { ...draftNow() };
    if (v === baseOf(k)) delete dd[k]; else dd[k] = v;
    dpiDraft.set(dev.serial, dd);
    if (redraw) return again();
    paint(k, v, fromSlider);
  };
  const nudge = (k, n) => {
    const v = snap(valOf(k, byKey[k]) + step * n);
    if (k !== dsSel) { dsSel = k; refocus = k; return setDraft(v, true, k); }   // another stage than the open one: select it, the page is drawn again
    setDraft(v, false, k);
  };
  cur = { again, snap, fromPos, nudge, set: (k, v) => setDraft(v, false, k) };
  $$('[data-mark]').forEach((m) => {
    m.addEventListener('pointerdown', markDown);
    m.addEventListener('keydown', markKey);
    // a click by keyboard (Enter, Space) selects; a click by pointer was handled by the press already
    m.addEventListener('click', (e) => { if (!e.detail) { dsSel = m.dataset.mark; refocus = dsSel; again(); } });
  });
  if (drag) { const m = $(`[data-mark="${drag.key}"]`); if (m) { holdMark(m); dragging(drag.moved); } }   // drawn while a marker is held: the drag goes on
  if (refocus) { $(`[data-mark="${refocus}"]`)?.focus({ preventScroll: true }); refocus = null; }
  $$('.ds-chip[data-ds]').forEach((b) => b.addEventListener('click', () => { dsSel = b.dataset.ds; again(); }));
  const range = $('[data-ds-range]');
  range.addEventListener('input', () => setDraft(snap(fromPos(range.value / 1000)), false, dsSel, true));
  range.addEventListener('change', () => again());
  const num = $('[data-ds-num]');
  const fromNum = () => setDraft(snap(+num.value || min), true);
  num.addEventListener('change', fromNum);
  num.addEventListener('keydown', (e) => { if (e.key === 'Enter') fromNum(); });
  $$('[data-ds-step]').forEach((b) => b.addEventListener('click', () => setDraft(snap(valOf(dsSel, sel) + step * +b.dataset.dsStep), true)));
  $('[data-ds-col]')?.addEventListener('input', (e) => {
    colDraft.set(dev.serial, { ...(colDraft.get(dev.serial) || {}), [dsSel]: e.target.value });
    e.target.parentElement.style.background = e.target.value;
  });
  $('[data-ds-col]')?.addEventListener('change', () => again());
  $('[data-sb-col]')?.addEventListener('input', (e) => { e.target.parentElement.style.background = e.target.value; });
  if (switches) sb.bindStages(dev, again, () => { dpiDraft.delete(dev.serial); });
  $('[data-ds-reset]').addEventListener('click', () => { dpiDraft.delete(dev.serial); colDraft.delete(dev.serial); again(); });
  const after = async () => { await refreshDevice(dev.serial); rerenderNav(); again(); };
  $('[data-ds-save]').addEventListener('click', async () => {
    let ok = true;
    if (Object.keys(draftNow()).length) {
      const body = Object.fromEntries(stages.map(([k, s]) => [k, valOf(k, s)]));
      ok = await act(post('/api/mouse/dpi', { deviceId: dev.serial, stages: body }));
      if (ok) dpiDraft.delete(dev.serial);
    }
    if (ok && Object.keys(cdraft).length) {
      // as the classic page: one colour per stage index below DPIAmount
      const n = +d.DPIAmount || stages.length, colorZones = {};
      for (let i = 0; i < n; i++) { const s = byKey[String(i)]; const c = s && colOf(String(i), s); if (c) { const x = hexToRgb(c); colorZones[i] = { red: x.red, green: x.green, blue: x.blue }; } }
      if (await act(post('/api/mouse/dpiColors', { deviceId: dev.serial, colorZones }))) colDraft.delete(dev.serial);
    }
    await after();
  });
  $('[data-ds-active]')?.addEventListener('click', async () => {
    if (await act(post('/api/mouse/activeDpi', { deviceId: dev.serial, stage: +dsSel }))) await after();
  });
}

const DPI_CSS = `
  .ds { grid-column: 1 / -1; width: min(100%, 980px); margin: 18px auto 0; display: grid; gap: 34px; }
  .ds-scale { position: relative; height: 64px; margin: 0 18px; }
  .ds-track { position: absolute; left: 0; right: 0; top: 22px; height: 2px; border-radius: 1px; background: var(--hairline); }
  .ds-tick { position: absolute; top: 40px; transform: translateX(-50%); font-size: 11px; color: var(--muted); font-variant-numeric: tabular-nums; }
  .ds-tick::before { content: ''; position: absolute; left: 50%; top: -14px; width: 1px; height: 6px; background: var(--hairline); }
  .ds-mark { position: absolute; top: 9px; transform: translateX(-50%); width: 28px; height: 28px; padding: 0; border-radius: 50%;
    border: 1px solid var(--hairline); background: linear-gradient(var(--surface), var(--surface)), var(--bg-top); color: var(--text-2); font-family: inherit; font-size: 11px; font-weight: 500; line-height: 1; cursor: grab; touch-action: none; user-select: none; -webkit-user-select: none;
    display: grid; place-items: center; transition: border-color .2s, background-color .2s, color .2s, left .12s; }
  .ds-mark.drag { cursor: grabbing; transition: border-color .2s, background-color .2s, color .2s; }   /* follows the pointer without the glide */
  body.ds-dragging, body.ds-dragging * { cursor: grabbing !important; user-select: none !important; }
  .ds-mark:hover { border-color: var(--text-2); }
  .ds-mark.act { border-color: var(--text-2); color: var(--text); }
  .ds-mark.sn { border-style: dashed; }
  .ds-mark.sel { border-color: var(--accent); background: linear-gradient(var(--accent-soft), var(--accent-soft)), var(--bg-top); color: var(--accent); z-index: 1; }   /* opaque: markers lie over each other */
  .ds-chips { display: flex; flex-wrap: wrap; justify-content: center; gap: 8px; }
  .ds-chip { display: grid; grid-template-columns: auto auto; align-items: center; gap: 2px 10px; min-width: 112px; padding: 9px 14px;
    border: 0; border-radius: 5px; background: var(--field); color: var(--text); font: inherit; cursor: pointer; text-align: left; }
  .ds-chip:hover { background: var(--surface-hi); }
  .ds-chip.sel { background: var(--accent-soft); }
  .ds-chip .ds-dot { grid-row: span 2; }
  .ds-chip-n { font-size: 12px; color: var(--muted); display: flex; gap: 6px; align-items: baseline; }
  .ds-chip-n em { font-style: normal; color: var(--accent); }
  .ds-chip b { font-size: 16px; font-weight: 400; font-variant-numeric: tabular-nums; }
  .ds-chip.sel .ds-chip-n { color: var(--text-2); }
  .ds-dot { width: 8px; height: 8px; border-radius: 50%; }
  .ds-edit { display: grid; justify-items: center; gap: 14px; }
  .ds-title { display: flex; align-items: center; gap: 12px; font-size: 14px; font-weight: 500; }
  .ds-badge { font-size: 12px; font-weight: 400; color: var(--accent); }
  .ds-note { font-size: 12px; font-weight: 400; color: var(--muted); }
  .ds-value { display: flex; align-items: baseline; gap: 8px; }
  .ds-num { width: 5.2ch; padding: 0; border: 0; border-bottom: 1px solid transparent; background: none; color: var(--text);
    font-family: inherit; font-size: 40px; font-weight: 300; line-height: 1; text-align: right; font-variant-numeric: tabular-nums; }
  .ds-num:focus { outline: none; border-bottom-color: var(--accent); }
  .ds-value span { color: var(--muted); font-size: 16px; }
  .ds-slide { display: grid; grid-template-columns: 30px minmax(0, 1fr) 30px; align-items: center; gap: 14px; width: min(100%, 560px); }
  .ds-slide input { width: 100%; }
  .ds-step { width: 30px; height: 30px; border: 0; border-radius: 6px; background: var(--field); color: var(--text-2); font-size: 16px; cursor: pointer; }
  .ds-step:hover { color: var(--text); background: var(--surface-hi); }
  .ds-range-l { display: flex; justify-content: space-between; width: min(100%, 512px); font-size: 11px; color: var(--muted); font-variant-numeric: tabular-nums; }
  .ds-col { display: flex; align-items: center; gap: 10px; font-size: 12px; color: var(--muted); }
  .ds-foot { display: flex; justify-content: flex-end; align-items: center; gap: 8px; padding-top: 18px; border-top: 1px solid var(--hairline); }
  .ds-dirty { margin-right: auto; font-size: 12px; color: var(--muted); }
  .ds-chip.off { opacity: .5; }
  .ds-chip-n em.cal { color: var(--text-2); }
  .ds-reset-hint { margin-right: 8px; }
  .ds-foot .btn { white-space: nowrap; }
  .ds-icb { display: grid; place-items: center; width: 32px; height: 32px; border: 0; border-radius: 6px; background: var(--field); color: var(--text-2); cursor: pointer; }
  .ds-icb:hover:not(:disabled) { color: var(--text); background: var(--surface-hi); }
  .ds-icb.accent:not(:disabled) { color: var(--accent); }
  .ds-icb:disabled { opacity: .35; cursor: default; }
`;
