// Keyboard drawing for the modern UI.
// Which keys exist, their order, rows and colours come from the backend layout data of the model.
// Horizontal positions are read from the classic layout classes (static/css/themes/default.css),
// rendered invisibly once, then turned into real keyboard proportions (Tab 1.5, Caps 1.75,
// Shift 1.25/2.75, bottom row 1.25, Space 6.25, ISO Enter ...). The result is drawn with the
// structure of the approved preview: light bar on top, LED columns left/right, a top zone
// (left keys and dial, logo in the middle, mute and wheel on the right) and key blocks on a
// quarter-key grid. Keyboards added upstream later are handled the same way.
import { esc } from '../core.js';
import { rgbToHex } from '../api.js';
import { artKeyboardHtml } from './kbart.js';

const geoCache = new Map();
let classicCss = null;
const q = (v) => Math.round(v * 4) / 4;       // quarter key units

async function loadClassicCss() {
  if (classicCss === null) classicCss = await fetch('/static/css/themes/default.css').then((r) => (r.ok ? r.text() : '')).catch(() => '');
  return classicCss;
}

const mode = (vals) => {
  const c = new Map(); let best = null, n = 0;
  vals.forEach((v) => { const r = Math.round(v); const k = (c.get(r) || 0) + 1; c.set(r, k); if (k > n) { n = k; best = r; } });
  return best;
};

/* render the classic layout off screen and read every key's horizontal box */
async function measure(classicHtml) {
  const css = await loadClassicCss();
  const box = document.createElement('div');
  box.style.cssText = 'position:fixed;left:-20000px;top:0;width:2400px;visibility:hidden;pointer-events:none';
  document.body.appendChild(box);
  const root = box.attachShadow({ mode: 'open' });
  // :root variables do not reach into a shadow root; use the Full-HD values of the classic theme
  root.innerHTML = `<style>${css}</style><style>:host { --kb-key: 45px; --kb-gap: 5px; --kb-radius: 6px; }</style>${classicHtml}`;
  const o = root.querySelector('.keyboard').getBoundingClientRect();
  const out = [];
  root.querySelectorAll('[data-key]').forEach((el) => {
    const r = el.getBoundingClientRect();
    if (r.width > 0 && r.height > 0) out.push({ id: +el.dataset.key, uid: `${el.dataset.row}:${el.dataset.key}`, x: r.left - o.left, w: r.width });
  });
  box.remove();
  return out;
}

const lname = (k) => (k.keyName || '').trim().toLowerCase();
// colour-only segments without a real name (or numbered light-bar segments, e.g. K95) are LEDs
const isLed = (k) => k.onlyColor && (!k.keyName || /^\d+$/.test(k.keyName.trim()));
const ROLE = [
  ['tab', /^tab$/], ['caps', /^(caps|caps ?lock|capslock|feststell|ver+ ?maj|bloq ?mayus|mayus)$/], ['shift', /^(shift|umschalt|maj)$/],
  ['space', /^(-{3,}|space|spazio)$/], ['back', /^(<-+|backspace)$/], ['enter', /^(enter|ent|invio)$/],
  ['mod', /^(ctrl|strg|win|super|alt|alt ?gr|menu|menü|fn|ai)$/]
];
const roleOf = (k) => { const n = lname(k); return (ROLE.find(([, re]) => re.test(n)) || [null])[0]; };
const isMacro = (k) => /^(g\d+|gm|m\d+|s\d+)$/.test(lname(k));
const isWheel = (n) => /^(wh|rad|w)\s*[+-]$/.test(n);

/* measured boxes + layout rows -> drawing model; null when the layout cannot be read */
// keys are identified by row + id: some layout files reuse an id in two rows
function build(items, keyOf) {
  items.forEach((i) => { i.k = keyOf(i.uid); i.row = +i.uid.split(':')[0]; });
  // spacers of the classic layout (css "empty", no LED behind them) are no keys
  items = items.filter((i) => !(/\bempty\b/.test(i.k.css || '') && !i.k.packetIndex?.length));
  const keys = items.filter((i) => !isLed(i.k)), leds = items.filter((i) => isLed(i.k));
  if (keys.length < 20) return null;
  const u = mode(keys.map((i) => i.w));
  const perRow = new Map();
  keys.forEach((i) => perRow.set(i.row, [...(perRow.get(i.row) || []), i]));
  const mainRowIds = [...perRow.keys()].filter((r) => perRow.get(r).length >= 10).sort((a, b) => a - b);
  if (mainRowIds.length < 4) return null;
  const gaps = [];
  mainRowIds.forEach((r) => { const s = [...perRow.get(r)].sort((a, b) => a.x - b.x); for (let j = 1; j < s.length; j++) { const d = s[j].x - (s[j - 1].x + s[j - 1].w); if (d > 0 && d < u / 2) gaps.push(d); } });
  const g = mode(gaps) ?? 5, pitch = u + g;

  const firstMain = mainRowIds[0];
  const top = keys.filter((i) => i.row < firstMain);
  const main = keys.filter((i) => i.row >= firstMain);
  const rows = [...new Set(main.map((i) => i.row))].sort((a, b) => a - b);
  main.forEach((i) => { i.r = rows.indexOf(i.row); i.h = Math.max(1, Math.round((i.k.height || 70) / 75)); });

  // blocks: macro keys on the left form their own block, the rest is split at wide horizontal gaps
  const macro = main.filter((i) => isMacro(i.k));
  const minRest = Math.min(...main.filter((i) => !isMacro(i.k)).map((i) => i.x));
  // a left macro column (one key per row) is its own block even when another macro key sits elsewhere
  // (VANGUARD 99 AIR: S1-S6 on the left, GM in the top row)
  const leftMacro = macro.filter((i) => i.x < minRest);
  const column = leftMacro.length >= 3 && new Set(leftMacro.map((i) => i.row)).size === leftMacro.length;
  const macroBlock = macro.length && macro.every((i) => i.x < minRest) ? macro : column ? leftMacro : [];
  const others = main.filter((i) => !macroBlock.includes(i));
  const spans = [...others].sort((a, b) => a.x - b.x).reduce((acc, i) => {
    const last = acc.at(-1);
    if (last && i.x <= last.end + g * 1.6) { last.end = Math.max(last.end, i.x + i.w); last.items.push(i); } else acc.push({ start: i.x, end: i.x + i.w, items: [i] });
    return acc;
  }, []);
  const blocks = [...(macroBlock.length ? [{ start: Math.min(...macroBlock.map((i) => i.x)), items: macroBlock }] : []), ...spans];
  blocks.forEach((b) => b.items.forEach((i) => { i.c = q((i.x - b.start) / pitch); i.w4 = Math.max(0.5, q((i.w + g) / pitch)); }));

  // Enter keys: own row plus the free neighbour row in the block - above if free (ISO, numpad), else below
  blocks.forEach((b) => {
    const occupied = (self, r, c0, c1) => b.items.some((o) => o !== self && o.r <= r && o.r + o.h - 1 >= r && o.c < c1 - 0.01 && o.c + o.w4 > c0 + 0.01);
    const right = Math.max(...b.items.map((o) => o.c + o.w4));
    b.items.filter((i) => roleOf(i.k) === 'enter').forEach((i) => {
      const tall = i.h > 1; i.h = 1;
      const leftAbove = b.items.some((o) => o.r === i.r - 1 && o.c < i.c);
      if (i.r > 0 && !occupied(i, i.r - 1, i.c, right) && (tall || leftAbove)) { i.r -= 1; i.h = 2; i.iso = leftAbove; }
      else if (tall && i.r + 1 < rows.length && !occupied(i, i.r + 1, i.c, i.c + i.w4)) i.h = 2;
    });
  });

  // the alphanumeric block (most keys) gets real keyboard proportions
  const alpha = blocks.reduce((m, b) => (b.items.length > m.items.length ? b : m), blocks[0]);
  normaliseAlpha(alpha, rows.length);
  blocks.forEach((b) => { b.cols = Math.max(...b.items.map((i) => i.c + i.w4)); });
  const numpad = blocks.find((b) => b.items.some((i) => lname(i.k) === 'num')) || (blocks.length > 2 ? blocks.at(-1) : null);

  // LEDs by the side they sit on
  const minX = Math.min(...main.map((i) => i.x)), maxX = Math.max(...main.map((i) => i.x + i.w));
  const topRow = top.length ? Math.min(...top.map((t) => t.row)) : firstMain;
  const ledNo = (i) => +(/(?:left|right)-led-(\d+)/.exec(i.k.css || '')?.[1] ?? NaN);
  const vOrder = (a, b) => (ledNo(a) - ledNo(b)) || (a.row - b.row) || (a.id - b.id);
  const side = { top: [], left: [], right: [], bottom: [] };
  leds.forEach((i) => {
    const cx = i.x + i.w / 2, css = i.k.css || '';
    if (/left-led/.test(css)) side.left.push(i);
    else if (/right-led/.test(css)) side.right.push(i);
    else if (i.row <= topRow) side.top.push(i);
    else if (cx < minX) side.left.push(i);
    else if (cx > maxX) side.right.push(i);
    else side.bottom.push(i);
  });
  side.top.sort((a, b) => a.x - b.x || a.id - b.id); side.bottom.sort((a, b) => a.x - b.x || a.id - b.id);
  side.left.sort(vOrder); side.right.sort(vOrder);

  // top zone: left keys, logo in the middle, right keys (wheel last)
  const logos = top.filter((i) => lname(i.k) === 'logo').sort((a, b) => a.x - b.x);
  const pivot = logos.length ? logos[0].x : (minX + maxX) / 2;
  const zone = (list) => list.sort((a, b) => a.x - b.x).map((i) => ({ id: i.uid, kind: lname(i.k) === 'dial' ? 'dial' : isWheel(lname(i.k)) ? 'wheel' : 'key' }));
  const tz = {
    left: zone(top.filter((i) => !logos.includes(i) && i.x < pivot)),
    logo: logos.map((i) => i.uid),
    right: zone(top.filter((i) => !logos.includes(i) && i.x >= pivot))
  };
  return {
    rows: rows.length,
    // x: where the classic layout puts the block (key units); drawings of the drawing set use it as a hint
    blocks: blocks.map((b) => ({ x: b.start / pitch, cols: b.cols, num: b === numpad, keys: b.items.map((i) => ({ id: i.uid, c: i.c, w: i.w4, r: i.r, h: i.h })) })),
    side: { top: side.top.map((i) => i.uid), left: side.left.map((i) => i.uid), right: side.right.map((i) => i.uid), bottom: side.bottom.map((i) => i.uid) },
    top: tz
  };
}

/* real proportions for the alphanumeric block; rows that do not fill the block keep their spacing */
function normaliseAlpha(b, rowCount) {
  const byRow = (r) => b.items.filter((i) => i.r === r).sort((a, c) => a.c - c.c);
  const singlesMax = Math.max(...Array.from({ length: rowCount }, (_, r) => byRow(r).filter((i) => i.w4 <= 1.25 && !roleOf(i.k)).length));
  if (singlesMax < 12) return;                     // not a regular typing block: keep the measured grid
  const T = 15;
  // compact boards (96 %, 75 %) attach navigation/numpad keys to the typing block: only the typing
  // area up to the end of Backspace is re-proportioned, keys to the right of it just move along
  const back = b.items.find((i) => roleOf(i.k) === 'back');
  const edge = back ? back.c + back.w4 : Infinity;
  const shift = Number.isFinite(edge) ? T - edge : 0;
  const compact = Number.isFinite(edge) && Math.max(...b.items.map((i) => i.c + i.w4)) > edge + 0.5;
  const outside = new Set(b.items.filter((i) => i !== back && (i.c >= edge - 0.05 || (compact && /^[↑↓←→]$/.test((i.k.keyName || '').trim())))));
  outside.forEach((i) => { i.c += shift; });
  const isoEnter = b.items.find((i) => roleOf(i.k) === 'enter' && i.h === 2 && i.iso);
  if (isoEnter) { isoEnter.w4 = 1.25; isoEnter.c = T - 1.25; }
  for (let r = 0; r < rowCount; r++) {
    const row = byRow(r).filter((i) => i !== isoEnter && !outside.has(i));
    if (!row.length) continue;
    // function-key row: Esc, gap, F1-F4, F5-F8, F9-F12 in groups like a real keyboard
    const fk = (i) => /^f(\d{1,2})$/.exec(lname(i.k))?.[1];
    if (row.filter(fk).length >= 12) {
      const f12 = row.find((i) => +fk(i) === 12), oldEnd = f12.c + f12.w4;
      row.filter((i) => !fk(i) && i.c >= oldEnd - 0.05).forEach((i) => { i.c += T - oldEnd; });   // keys after F12 move along
      row.forEach((i) => {
        if (!fk(i) && i.c >= T - 0.05) return;
        const n = +fk(i);
        if (n >= 1 && n <= 12) { i.c = T - 13 + (n - 1) + Math.floor((n - 1) / 4) * 0.5; i.w4 = 1; } else if (i.c < 1) { i.c = 0; i.w4 = 1; }
      });
      continue;
    }
    // only rows that run through without gaps get proportional widths
    const contiguous = row[0].c < 0.5 && row.every((i, j) => !j || i.c - (row[j - 1].c + row[j - 1].w4) < 0.4);
    if (!contiguous) continue;
    // a row ends at the block edge, before the ISO Enter, or before keys attached on the right (compact arrows)
    const attached = b.items.filter((i) => outside.has(i) && i.r <= r && i.r + i.h - 1 >= r).map((i) => i.c);
    const end = Math.min(isoEnter && (isoEnter.r === r || isoEnter.r + 1 === r) ? T - 1.25 : T, ...attached);
    const singles = row.filter((i) => !roleOf(i.k) && i.w4 <= 1.25).length;
    const isSpaceRow = row.some((i) => roleOf(i.k) === 'space');
    const shifts = row.filter((i) => roleOf(i.k) === 'shift');
    const width = new Map();
    row.forEach((i) => {
      const role = roleOf(i.k);
      if (isSpaceRow) width.set(i, role === 'space' ? null : 1.25);
      else if (role === 'tab') width.set(i, 1.5);
      else if (role === 'caps') width.set(i, 1.75);
      else if (role === 'shift' && shifts.length > 1) {
        // full boards: right Shift 2.75, left takes the rest; compact boards: left as on a full board, right up to the arrows
        if (end < T) width.set(i, i === shifts[0] ? Math.max(1.25, T - singles - 2.75) : null);
        else width.set(i, i === shifts.at(-1) ? 2.75 : null);
      } else if (role === 'shift') width.set(i, null);
      else if (role === 'back' || role === 'enter') width.set(i, null);
      else width.set(i, i.w4 <= 1.25 ? 1 : null);
    });
    // exactly one key takes the remaining width (Space, Backspace, ANSI Enter, left Shift, "\|" ...)
    const flex = row.filter((i) => width.get(i) === null);
    const pick = ['space', 'back', 'enter', 'shift'].map((ro) => flex.find((i) => roleOf(i.k) === ro)).find(Boolean) || [...flex].sort((a, c) => c.w4 - a.w4)[0];
    flex.forEach((i) => { if (i !== pick) width.set(i, 1); });
    const fixed = row.reduce((s, i) => s + (i === pick ? 0 : width.get(i)), 0);
    if (pick) width.set(pick, Math.max(1, end - fixed));
    let c = 0;
    row.forEach((i) => { i.c = c; i.w4 = width.get(i); c += i.w4; });
  }
}

/* ---------- drawing (structure and CSS of the approved preview) ---------- */
export const DRAW_CSS = `
  :host { display: block; font-family: 'Barlow', system-ui, sans-serif; }
  .scaler { transform-origin: 0 0; width: max-content; }
  .kb { --u: 33px; display: grid; gap: 10px; width: max-content; }
  .kb-lightbar { display: flex; gap: 6px; padding: 0 22px; }
  .kb-mid { display: grid; grid-auto-flow: column; gap: 10px; align-items: stretch; }
  .lb-col { display: flex; flex-direction: column; gap: 6px; padding: 4px 0; }
  .lb-seg { flex: 1; border: 0; padding: 0; border-radius: 3px; background: var(--kc); opacity: .8; cursor: pointer;
            box-shadow: 0 0 6px -2px var(--kc); transition: opacity .15s, box-shadow .15s, filter .15s; }
  .kb-lightbar .lb-seg { height: 5px; }
  .lb-col .lb-seg { width: 5px; }
  .lb-seg:hover { opacity: 1; filter: brightness(1.25); }
  .lb-seg.sel { opacity: 1; box-shadow: 0 0 0 2px var(--bg-bottom, #1c1d20), 0 0 0 3.5px var(--accent-hi, #6a7ef0); }
  .kb.nocolor .lb-seg { background: rgba(255,255,255,.2); box-shadow: none; cursor: default; }
  /* pages without colours (key assignment, actuation) have nothing to do with the light bars */
  .kb.nocolor .kb-lightbar, .kb.nocolor .lb-col { display: none; }
  .kb-body { display: grid; gap: 12px; padding: 14px 16px; border-radius: 12px; box-shadow: inset 0 0 0 1.5px var(--line-art, rgba(255,255,255,.34)); }
  .kb-top { display: grid; grid-template-columns: 1fr auto 1fr; align-items: center; gap: 18px; }
  .kb-top-left, .kb-top-right { display: flex; align-items: center; gap: 6px; }
  .kb-top-right { justify-content: flex-end; }
  .kb-blocks { display: grid; grid-auto-flow: column; gap: 18px; align-items: start; }
  .kb-grid { display: grid; }
  .key {
    --w: 1; width: calc(var(--u) * var(--w) + 5px * (var(--w) - 1)); height: var(--u); box-sizing: border-box;
    border-radius: 5px; border: 1px solid rgba(255,255,255,.18); background: transparent; font: inherit;
    font-size: 11px; line-height: 1.05; color: var(--kc, var(--text-2, #b9bdc4)); padding: 0; cursor: pointer;
    display: grid; place-items: center; position: relative; overflow: hidden; user-select: none;
    transition: border-color .15s, background-color .15s, box-shadow .15s;
    box-shadow: inset 0 -2px 0 0 var(--kc, transparent);
  }
  .kb-grid .key { width: calc(100% - 5px); height: calc(100% - 5px); }
  .key:hover { border-color: rgba(255,255,255,.4); }
  .key.sel { border-color: var(--accent-hi, #6a7ef0); background: var(--accent-soft, rgba(79,102,232,.16)); }
  .key.op { font-size: 15px; }
  .key.dial-key { width: 44px; height: 44px; border-radius: 50%; box-shadow: inset 0 0 0 3px var(--kc, rgba(255,255,255,.18)); }
  .key.logo-key { --w: 4; letter-spacing: .2em; font-size: 9px; }
  .seg-group { display: flex; padding: 0; overflow: hidden; cursor: default; }
  .seg-group > .part { flex: 1; height: 100%; border: 0; background: transparent; padding: 0; cursor: pointer; color: var(--kc, var(--text-2, #b9bdc4));
                       font: inherit; letter-spacing: inherit; box-shadow: inset 0 -2px 0 0 var(--kc, transparent); display: grid; place-items: center; overflow: visible; }
  .seg-group > .part.sel { background: var(--accent-soft, rgba(79,102,232,.16)); }
  .key.seg-group { box-shadow: none; }
  .key.vol-wheel { width: calc(var(--u) * 2.4); height: var(--u); border-radius: 8px;
                   background: repeating-linear-gradient(to right, rgba(255,255,255,.07) 0 1px, transparent 1px 4px); }
  .key.has-sel { border-color: var(--accent-hi, #6a7ef0); }
  .ki { width: 14px; height: 14px; }
  .key-stack { display: grid; justify-items: center; gap: 2px; line-height: 1; }
  .key-stack small { font-size: 9.5px; letter-spacing: .02em; }
  .kb.nocolor .key, .kb.nocolor .part { --kc: initial; }
  .kb.nocolor .key.changed { box-shadow: inset 0 -2px 0 0 var(--accent-hi, #6a7ef0); color: var(--text, #e8eaed); }
`;

function drawHtml(m, { keyOf, selKeys, label, colors, changed }) {
  const kid = (uid) => +String(uid).split(':')[1];
  const col = (id) => { if (!colors) return ''; const k = keyOf(id); return `--kc:${k.noColor ? 'var(--text-2)' : rgbToHex(k.color)}`; };
  const cls = (id) => `${selKeys.has(kid(id)) ? 'sel' : ''} ${changed?.(kid(id)) ? 'changed' : ''}`;
  const title = (id) => esc(keyOf(id).keyName || 'LED');
  const seg = (id) => `<button type="button" class="lb-seg ${selKeys.has(kid(id)) ? 'sel' : ''}" data-key="${kid(id)}" data-led title="LED" aria-label="LED" style="${col(id)}"></button>`;
  const key = (id, extra = '', inner = null, style = '') => `<button type="button" class="key ${extra} ${cls(id)}" data-key="${kid(id)}" title="${title(id)}" aria-label="${title(id)}" style="${col(id)};${style}">${inner === null ? label(keyOf(id).keyName) : inner}</button>`;
  // several keys forming one element (wheel, split logo): one frame, clickable parts
  const group = (ids, extra, text = '') => `<div class="key seg-group ${extra} ${ids.some((i) => selKeys.has(kid(i))) ? 'has-sel' : ''}">${ids.map((i, j) => `<button type="button" class="part ${selKeys.has(kid(i)) ? 'sel' : ''}" data-key="${kid(i)}" title="${title(i)}" aria-label="${title(i)}" style="${col(i)}">${j === Math.floor((ids.length - 1) / 2) ? text : ''}</button>`).join('')}</div>`;
  const zone = (list) => {
    const wheel = list.filter((z) => z.kind === 'wheel').map((z) => z.id);
    let html = '', wheelDone = false;
    list.forEach((z) => {
      if (z.kind === 'dial') html += key(z.id, 'dial-key', '');
      else if (z.kind === 'wheel') { if (!wheelDone) { html += wheel.length > 1 ? group(wheel, 'vol-wheel') : key(z.id, 'vol-wheel', ''); wheelDone = true; } }
      else html += key(z.id);
    });
    return html;
  };
  const t = m.top, hasTop = t.left.length || t.logo.length || t.right.length;
  const logo = t.logo.length > 1 ? group(t.logo, 'logo-key', 'LOGO') : t.logo.length ? key(t.logo[0], 'logo-key', 'LOGO') : '<span></span>';
  const blocks = m.blocks.map((b) => `<div class="kb-grid" style="grid-template-columns:repeat(${Math.round(b.cols * 4)}, calc((var(--u) + 5px) / 4));grid-template-rows:repeat(${m.rows}, calc(var(--u) + 5px))">${b.keys.map((k) => {
    const name = (keyOf(k.id).keyName || '').trim();
    return key(k.id, b.num && /^[+\-*/]$/.test(name) ? 'op' : '', null, `grid-column:${Math.round(k.c * 4) + 1}/span ${Math.round(k.w * 4)};grid-row:${k.r + 1}/span ${k.h}`);
  }).join('')}</div>`).join('');
  const s = m.side;
  return `<div class="kb ${colors ? '' : 'nocolor'}">
    ${s.top.length ? `<div class="kb-lightbar" role="group" aria-label="LED">${s.top.map(seg).join('')}</div>` : ''}
    <div class="kb-mid">
      ${s.left.length ? `<div class="lb-col" role="group" aria-label="LED">${s.left.map(seg).join('')}</div>` : ''}
      <div class="kb-body">
        ${hasTop ? `<div class="kb-top"><div class="kb-top-left">${zone(t.left)}</div>${logo}<div class="kb-top-right">${zone(t.right)}</div></div>` : ''}
        <div class="kb-blocks">${blocks}</div>
      </div>
      ${s.right.length ? `<div class="lb-col" role="group" aria-label="LED">${s.right.map(seg).join('')}</div>` : ''}
    </div>
    ${s.bottom.length ? `<div class="kb-lightbar" role="group" aria-label="LED">${s.bottom.map(seg).join('')}</div>` : ''}
  </div>`;
}

/* draw into a shadow root; returns false when the layout could not be measured (caller falls back) */
// art: drawing of the drawing set (kbart.js keyboardArt); without one, or when the layout does not fit it, the generic drawing
export async function drawKeyboard(root, { cacheKey, classicHtml, keyOf, selKeys, label, colors = true, changed = null, art = null }) {
  let geo = geoCache.get(cacheKey);
  if (geo === undefined) {
    try { geo = build(await measure(classicHtml), keyOf); } catch (e) { console.warn('keyboard layout', e); geo = null; }
    geoCache.set(cacheKey, geo);
  }
  if (!geo) return false;
  if (art) {
    const html = await artKeyboardHtml(art, geo, { keyOf, selKeys, label, colors, changed }).catch((e) => { console.warn('keyboard drawing', e); return null; });
    if (html) { root.innerHTML = html; root.host.style.height = ''; return true; }
  }
  root.innerHTML = `<style>${DRAW_CSS}</style><div class="scaler">${drawHtml(geo, { keyOf, selKeys, label, colors, changed })}</div>`;
  const host = root.host, scaler = root.querySelector('.scaler');
  const fit = () => {
    scaler.style.transform = ''; scaler.style.marginLeft = '0';
    const W = scaler.offsetWidth, H = scaler.offsetHeight, avail = host.clientWidth || W;
    const s = Math.min(1, avail / W);
    scaler.style.transform = `scale(${s})`;
    scaler.style.marginLeft = s === 1 ? `${Math.max(0, (avail - W) / 2)}px` : '0';
    host.style.height = `${Math.ceil(H * s)}px`;
  };
  fit();
  new ResizeObserver(() => fit()).observe(host);
  return true;
}
