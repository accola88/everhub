/* Lighting effect engine for the live preview.
   Every LED/key gets a colour from (effect, x, y, time). x/y are 0..1 within the device.
   The real UI uses the same idea to mirror what the device shows; the device itself
   runs the effect from the RGB profile (rgb.json) chosen via /api/color. */

const fxParams = { speed: 1, dir: 1, c1: '#2f4bff', c2: '#ff2a2a' };
const FX_INFO = {
  'Statisch': { colors: 1 },
  'Regenbogen': { speed: true, dir: true },
  'Farbwelle': { speed: true, dir: true, colors: 2 },
  'Farbwechsel': { speed: true, colors: 2 },
  'Pulsieren': { speed: true, colors: 1 },
  'Kreis': { speed: true, colors: 2 },
  'Spinner': { speed: true, dir: true },
  'Wasserfarben': { speed: true },
  'CPU-Temperatur': { colors: 2, note: 'Kalt → heiß nach CPU-Temperatur' },
  'GPU-Temperatur': { colors: 2, note: 'Kalt → heiß nach GPU-Temperatur' },
  'Aus': {}
};

const hexRgb = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
const mixRgb = (a, b, t) => { const A = hexRgb(a), B = hexRgb(b); return `rgb(${A.map((v, i) => Math.round(v + (B[i] - v) * t)).join(',')})`; };
const hsl = (h, s = 90, l = 56) => `hsl(${((h % 360) + 360) % 360} ${s}% ${l}%)`;

function effectColor(name, x, y, t) {
  const p = fxParams, s = p.speed, d = p.dir;
  switch (name) {
    case 'Regenbogen': return hsl(x * 360 - t * 140 * s * d);
    case 'Farbwelle': return mixRgb(p.c1, p.c2, (Math.sin(x * Math.PI * 2.4 - t * 3 * s * d) + 1) / 2);
    case 'Farbwechsel': return mixRgb(p.c1, p.c2, (Math.sin(t * 1.4 * s) + 1) / 2);
    case 'Pulsieren': return mixRgb('#050506', p.c1, 0.15 + 0.85 * ((Math.sin(t * 2.6 * s) + 1) / 2));
    case 'Kreis': { const r = Math.hypot((x - 0.5) * 2.2, (y - 0.5)); return mixRgb(p.c1, p.c2, (Math.sin(r * 14 - t * 5 * s) + 1) / 2); }
    case 'Spinner': return hsl((Math.atan2(y - 0.5, (x - 0.5) * 2.4) * 180) / Math.PI + t * 160 * s * d);
    case 'Wasserfarben': return hsl(205 + 70 * Math.sin(x * 5 + t * 0.8 * s) + 45 * Math.cos(y * 4 - t * 0.6 * s), 75, 55);
    case 'CPU-Temperatur': return mixRgb(p.c1, p.c2, Math.max(0, Math.min(1, ((typeof live !== 'undefined' ? live.cpu : 50) - 30) / 50)));
    case 'GPU-Temperatur': return mixRgb(p.c1, p.c2, Math.max(0, Math.min(1, ((typeof live !== 'undefined' ? live.gpu : 45) - 30) / 50)));
    case 'Aus': return '#1c1d20';
    case 'Statisch': default: return p.c1;
  }
}

/* Runs an effect on a set of elements until they leave the DOM.
   apply(el, color) writes the colour; positions are measured once. */
// Several loops may run at once (e.g. fan rings + list); each stops when its container leaves the DOM.
const fxLoops = new Set();
function runEffect(container, selector, name, apply, opts = {}) {
  if (!container) return;
  const box = container.getBoundingClientRect();
  // name may be a function (el) => effect name, so every element can run its own effect
  const effectOf = typeof name === 'function' ? name : () => name;
  const items = $$(selector, container).map((el) => {
    const r = el.getBoundingClientRect();
    // opts.localTo: measure position inside the nearest matching parent (e.g. one fan ring)
    const ref = opts.localTo ? el.closest(opts.localTo).getBoundingClientRect() : box;
    return { el, x: (r.left + r.width / 2 - ref.left) / ref.width, y: (r.top + r.height / 2 - ref.top) / ref.height };
  });
  let last = 0;
  const t0 = performance.now();
  const loop = { id: 0 };
  const frame = (now) => {
    if (!document.body.contains(container)) { fxLoops.delete(loop); return; }
    if (now - last > 33) { // ~30 fps is plenty for a preview
      const t = (now - t0) / 1000;
      items.forEach((it) => { const n = effectOf(it.el); if (n) apply(it.el, effectColor(n, it.x, it.y, t)); });
      last = now;
    }
    loop.id = requestAnimationFrame(frame);
  };
  loop.id = requestAnimationFrame(frame);
  fxLoops.add(loop);
}
const stopEffect = () => { fxLoops.forEach((l) => cancelAnimationFrame(l.id)); fxLoops.clear(); };

/* Effect settings block for side cards */
function effectCard(name) {
  const info = FX_INFO[name] || {};
  return `
    <div class="fx-head"><span class="fx-dot" data-fx-dot></span><h3>${esc(name)}</h3></div>
    ${info.note ? `<p class="small">${info.note}</p>` : ''}
    ${info.speed ? `<div class="field-row">Tempo ${ui.slider(1, 10, Math.round(fxParams.speed * 4), 'Tempo')}</div>` : ''}
    ${info.dir ? `<div class="field-row">Richtung ${ui.seg([['1', '→'], ['-1', '←']], String(fxParams.dir), 'Richtung')}</div>` : ''}
    ${info.colors ? `<div class="field-row">${info.colors === 2 ? 'Farben' : 'Farbe'} <span class="fx-colors">${ui.color(fxParams.c1, 'Farbe 1')}${info.colors === 2 ? ui.color(fxParams.c2, 'Farbe 2') : ''}</span></div>` : ''}
    ${name === 'Aus' ? '<p class="small">Die Beleuchtung ist ausgeschaltet.</p>' : ''}
    <p class="small fx-hint">Einzelne Tasten färben: Effekt „Benutzerdefiniert“ wählen.</p>`;
}
function bindEffectCard(side) {
  const sp = $('input[aria-label="Tempo"]', side); sp?.addEventListener('input', () => (fxParams.speed = sp.value / 4));
  $('.seg[aria-label="Richtung"]', side)?.addEventListener('segchange', (e) => (fxParams.dir = +e.detail));
  const cs = $$('.fx-colors input', side);
  cs[0]?.addEventListener('input', (e) => (fxParams.c1 = e.target.value));
  cs[1]?.addEventListener('input', (e) => (fxParams.c2 = e.target.value));
}

/* Shared "paint" card: pick a colour and apply it to the current selection.
   Used by keyboard keys, memory LEDs and device zones. */
/* Colour slots: 4 presets (editable) + up to 10 own colours.
   Real UI: stored server-side with the dashboard settings so every browser sees them;
   the preview keeps them in localStorage. */
const MAX_OWN = 10;
const colorSlots = (() => {
  const def = { presets: ['#ffffff', '#ff2a2a', '#34d3e6', '#2f4bff'], own: [] };
  try { const s = JSON.parse(localStorage.getItem('olh-colors')); if (s && Array.isArray(s.presets) && Array.isArray(s.own)) return s; } catch { /* storage unavailable */ }
  return def;
})();
const saveSlots = () => { try { localStorage.setItem('olh-colors', JSON.stringify(colorSlots)); } catch { /* ignore */ } };

function slotsHtml(current) {
  const dot = (c, kind, i) => `<span class="cdot-wrap">
      <button class="cdot ${c.toLowerCase() === current.toLowerCase() ? 'on' : ''}" style="--c:${c}" data-cdot="${kind}:${i}" title="Klick wählt · Doppelklick ändert" aria-label="Farbe ${kind === 'p' ? 'Vorgabe' : 'eigene'} ${i + 1}"></button>
      ${kind === 'o' ? `<button class="cdot-x" data-cdel="${i}" aria-label="Eigene Farbe ${i + 1} entfernen">×</button>` : ''}
    </span>`;
  return `<div class="cslots">
      <div class="cslots-row">${colorSlots.presets.map((c, i) => dot(c, 'p', i)).join('')}${colorSlots.own.map((c, i) => dot(c, 'o', i)).join('')}${colorSlots.own.length < MAX_OWN ? `<button class="cdot add" data-cadd title="Eigene Farbe erstellen" aria-label="Eigene Farbe erstellen"><svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><path d="M6 1v10M1 6h10" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg></button>` : ''}</div>
      <span class="small">Doppelklick auf einen Punkt ändert die Farbe · ${colorSlots.own.length}/${MAX_OWN} eigene Farben</span>
    </div>
    <input type="color" class="cpicker" data-cpicker tabindex="-1" aria-hidden="true">`;
}

function paintCard({ title, sub = '', color, scopes = null, scope = null, applyLabel = 'Anwenden', extra = '' }) {
  return `
    <div class="paint-head">
      <span class="paint-chip" style="background:${color}" data-paint-chip></span>
      <div><h3>${esc(title)}</h3>${sub ? `<span class="small">${esc(sub)}</span>` : ''}</div>
    </div>
    <div data-slots data-current="${color}">${slotsHtml(color)}</div>
    ${scopes ? `<div class="paint-scope"><span class="group-label">Anwenden auf</span>${ui.seg(scopes, scope, 'Bereich')}</div>` : ''}
    <button class="btn primary paint-apply" data-paint-apply>${esc(applyLabel)}</button>
    ${extra}`;
}

function bindPaintCard(side, onApply) {
  const box = $('[data-slots]', side), chip = $('[data-paint-chip]', side);
  let current = box.dataset.current;
  let scope = $('.paint-scope .seg button[aria-pressed="true"]', side)?.dataset.v;
  const redraw = () => { box.innerHTML = slotsHtml(current); if (chip) chip.style.background = current; wire(); };
  // open the native picker for a slot; onPick receives the chosen colour
  const pick = (start, onPick) => {
    const p = $('[data-cpicker]', box); p.value = start;
    const done = () => { onPick(p.value); p.removeEventListener('change', done); };
    p.addEventListener('change', done); p.showPicker ? p.showPicker() : p.click();
  };
  function wire() {
    $$('[data-cdot]', box).forEach((b) => {
      const [kind, i] = b.dataset.cdot.split(':'), list = kind === 'p' ? colorSlots.presets : colorSlots.own;
      let timer = null;
      b.addEventListener('click', () => { clearTimeout(timer); timer = setTimeout(() => { current = list[+i]; redraw(); }, 220); });
      b.addEventListener('dblclick', () => { clearTimeout(timer); pick(list[+i], (c) => { list[+i] = c; current = c; saveSlots(); redraw(); }); });
    });
    $$('[data-cdel]', box).forEach((x) => x.addEventListener('click', (e) => { e.stopPropagation(); colorSlots.own.splice(+x.dataset.cdel, 1); saveSlots(); redraw(); }));
    $('[data-cadd]', box)?.addEventListener('click', () => pick(current, (c) => {
      if (colorSlots.own.length >= MAX_OWN) return toast(`Maximal ${MAX_OWN} eigene Farben – entferne zuerst eine.`);
      colorSlots.own.push(c); current = c; saveSlots(); redraw(); toast('Eigene Farbe gespeichert');
    }));
  }
  wire();
  $('.paint-scope .seg', side)?.addEventListener('segchange', (e) => (scope = e.detail));
  $('[data-paint-apply]', side).addEventListener('click', () => onApply(current, scope));
  $('[data-paint-apply-all]', side)?.addEventListener('click', () => onApply(current, 'all'));
}
