// Headsets, the ST100 stand and the LT100 towers on the user's line drawings: static/ui/img/art/<name>.webp (the lines) + .json (the
// outline of every light source, made by docs/modern-ui/devtools/art/msart.py from devices.json). Only what really lights up is a
// zone: the logo, the status dot, the mic tip, the strips, the stand's lower edge, the towers' light bars. A lit zone's lines take its
// LED colour, muted against the dark page (as on the keyboards and mice); a logo the drawing does not show is the letter L.
// Same interface as lightDrawing of device-art.js: { html, bind(colorOf, onSelect), select(keys), paint(key, colour) }; the towers also
// have bindTowers(svg, active, onPick). Every lit shape is an .art-light with data-art-zone, for the effect preview of the pages.
import { $, $$, esc } from '../core.js';
import { t } from '../i18n.js';
import { loadArt, letterPad } from './msart.js';
import { bindDrawingButtons } from './device-buttons.js';

const own = (name) => ({ name });
const shared = (name, from) => ({ name, from });   // a model of the same shape without a drawing of its own: the page says whose it is

// driver template (without .html, lower case) -> drawing
const ART = {
  hs55w: { name: 'hs55', labels: 'left' },   // no lighting; its wheel is on the left ear cup
  hs80rgb: own('hs80'), hs80rgbw: own('hs80'), hs80maxw: shared('hs80', 'HS80 RGB WIRELESS'), hs80maxv2w: shared('hs80', 'HS80 RGB WIRELESS'),
  virtuosow: own('virtuoso-rgb'), virtuososew: shared('virtuoso-rgb', 'VIRTUOSO RGB WIRELESS'),
  virtuosorgbxtw: shared('virtuoso-rgb', 'VIRTUOSO RGB WIRELESS'),
  virtuosomaxw: own('virtuoso-max'),
  voidelitew: own('void-elite'), voidv2w: own('void-v2'),
  st100: own('st100'), lt100: own('lt100')
};

export function deviceArtOf(dev) {
  return ART[String(dev?.template || '').replace(/\.html$/i, '').toLowerCase()] || null;
}

const zoneKey = (name) => String(name || '').toLowerCase().replace(/[^a-z0-9]/g, '');
const MARGIN = 30;
let seq = 0;

function lines(uid, name, data) {
  const [W, H] = data.size;
  const clip = (view, [x, y, w, h]) => `<clipPath id="${uid}-${view}"><rect x="${x - 10}" y="${y - 10}" width="${w + 20}" height="${h + 20}"/></clipPath>`;
  return {
    defs: `<mask id="${uid}-m" maskUnits="userSpaceOnUse" x="0" y="0" width="${W}" height="${H}">
      <image href="/static/ui/img/art/${esc(name)}.webp" x="0" y="0" width="${W}" height="${H}"/></mask>
      ${clip('top', data.views.top)}${clip('side', data.views.side)}`,
    rect: (view) => `<rect class="al-lines" x="0" y="0" width="${W}" height="${H}" mask="url(#${uid}-m)"${view ? ` clip-path="url(#${uid}-${view})"` : ''}/>`
  };
}

// one light source: a closed outline (its lines light up), an open line (the drawn edge under it lights up) or the letter L.
// The letter is small on some drawings (the ST100's is a few pixels): letterPad gives it a click area of 24 px.
function lit(uid, key, s, clip = '') {
  const at = `data-art-zone="${esc(key)}"`;
  if (s.text) return `${letterPad('al-pad', s.text)}<text class="art-light al-text" ${at} x="${s.text[0]}" y="${s.text[1]}" font-size="${s.text[2]}">${esc(s.text[3] || 'L')}</text>`;
  const open = s.open ? ' al-open' : '';
  return `<path class="art-light al-glow${open}" ${at} d="${s.d}" mask="url(#${uid}-m)"${clip}/><path class="al-hit${open}" d="${s.d}"${clip}/>`;
}

const zoneGroup = (key, label, inner) => `<g class="al-zone" data-zone="${esc(key)}" aria-label="${esc(label)}"><title>${esc(label)}</title>${inner}</g>`;

// the light drawing object around an svg string: binds clicks, colours and the selection
function lightObject(art, name, svg, vb, { hint = '', extra = {} } = {}) {
  const html = `<div class="hero"><div class="al-stage" data-light-drawing data-art="${esc(name)}" style="aspect-ratio:${vb.w} / ${vb.h}">${svg}</div>
    ${hint}${art.from ? `<span class="hint">${esc(t('ms.sharedDrawing', { model: art.from }))}</span>` : ''}</div>`;
  const zones = new Map();
  return {
    html,
    bind(colorOf, onSelect) {
      const stage = $('#main [data-light-drawing]');
      if (!stage) return;
      $$('.al-zone', stage).forEach((g) => {
        const key = g.dataset.zone;
        zones.set(key, [...(zones.get(key) || []), g]);
        if (onSelect) {
          g.classList.add('click');
          g.setAttribute('role', 'button');
          g.setAttribute('tabindex', '0');
          g.addEventListener('click', (event) => onSelect(key, event));
          g.addEventListener('keydown', (event) => {
            if (event.key !== 'Enter' && event.key !== ' ') return;
            event.preventDefault();
            onSelect(key, event);
          });
        }
      });
      zones.forEach((_, key) => this.paint(key, colorOf(key)));
    },
    select(keys) {
      zones.forEach((groups, key) => groups.forEach((g) => {
        const on = keys.has(+key) || keys.has(key);
        g.classList.toggle('sel', on);
        if (g.hasAttribute('role')) g.setAttribute('aria-pressed', String(on));
      }));
    },
    paint(key, colour) {
      (zones.get(String(key)) || []).forEach((g) => {
        g.classList.toggle('al-off', !colour);
        if (colour) g.style.setProperty('--zc', colour);
      });
    },
    ...extra
  };
}

// headsets and the stand: both views as drawn. zones = [[key, label, light name]] (light name: the key in the .json)
export async function artLightDrawing(dev, art, zones) {
  const data = art && await loadArt(art.name);
  if (!data) return null;
  const uid = `al${++seq}`;
  const placed = zones.filter(([, , light]) => data.lights[light]?.length);
  if (!placed.length) return null;
  const { top: [tx, ty, tw, th], side: [sx, sy, sw, sh] } = data.views;
  const x0 = Math.min(tx, sx) - MARGIN, y0 = Math.min(ty, sy) - MARGIN;
  const vb = { x: x0, y: y0, w: Math.max(tx + tw, sx + sw) + MARGIN - x0, h: Math.max(ty + th, sy + sh) + MARGIN - y0 };
  const L = lines(uid, art.name, data);
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${vb.x} ${vb.y} ${vb.w} ${vb.h}" role="group" aria-label="${esc(dev.product)}">
    <defs>${L.defs}</defs>${L.rect()}
    ${placed.map(([key, label, light]) => zoneGroup(key, label, data.lights[light].map((s) => lit(uid, key, s)).join(''))).join('')}</svg>`;
  return lightObject(art, art.name, svg, vb);
}

// LT100: one tower per light channel, each the front view (the light bar faces the viewer) cut into the LEDs of the channel.
// A tower has 26 LEDs in its bar and a ring of LEDs in its base that is lit as one zone (27 zones). Which zone the base is,
// is not documented: it is taken as the first (the cable enters a tower at its base), the bar runs from LED 2 at the bottom
// to the top. towers = [{ id, label, count }]; zone keys "<id>:<index>".
export async function artTowerDrawing(dev, art, towers) {
  const data = art && await loadArt(art.name);
  const bar = data?.lights.bar?.find((s) => s.view === 'top');
  if (!bar || !towers.length) return null;
  const foot = data.lights.base?.find((s) => s.view === 'top');
  const uid = `al${++seq}`;
  const [sx, sy, sw, sh] = data.views.top, pitch = sw + 120;
  const [bx, by, bw, bh] = bar.box;
  const vb = { x: sx - MARGIN, y: sy - MARGIN, w: towers.length * pitch - 120 + 2 * MARGIN, h: sh + 2 * MARGIN };
  const L = lines(uid, art.name, data);
  const bands = new Set();
  const body = towers.map(({ id, count }, i) => {
    const withBase = Boolean(foot) && count > 1, n = withBase ? count - 1 : count;
    const leds = Array.from({ length: count }, (_, j) => {
      if (withBase && j === 0) return zoneGroup(`${id}:0`, `${t('acc.towerBase')} · LED 1`, lit(uid, `${id}:0`, foot));
      const k = withBase ? j - 1 : j;
      bands.add(`${n}-${k}`);
      return zoneGroup(`${id}:${j}`, `LED ${j + 1}`, lit(uid, `${id}:${j}`, bar, ` clip-path="url(#${uid}-b${n}-${k})"`));
    }).join('');
    return `<g transform="translate(${i * pitch} 0)">${L.rect('top')}${leds}</g>`;
  }).join('');
  const clips = [...bands].map((b) => {
    const [count, j] = b.split('-').map(Number), step = bh / count;
    return `<clipPath id="${uid}-b${b}"><rect x="${bx - 20}" y="${(by + bh - (j + 1) * step).toFixed(2)}" width="${bw + 40}" height="${step.toFixed(2)}"/></clipPath>`;
  }).join('');
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${vb.x} ${vb.y} ${vb.w} ${vb.h}" role="group" aria-label="${esc(dev.product)}">
    <defs>${L.defs}${clips}</defs>${body}</svg>`;
  // a tower is picked at its base (the bar stays free for its LEDs)
  const base = by + bh + 8;
  return lightObject(art, art.name, svg, vb, {
    extra: {
      bindTowers(root, active, onPick) {
        bindDrawingButtons(root, towers.map(({ id, label }, i) => ({
          id, label, selected: id === active,
          shapes: [{ d: `M${sx - 8} ${base}h${sw + 16}V${sy + sh + 8}h-${sw + 16}Z`, matrix: `translate(${i * pitch} 0)` }]
        })), onPick);
      }
    }
  });
}

// buttons on the drawing (the HS80 wheel): the side view, each button outlined, named at the right and clickable.
// (art.labels 'left': at the left). buttons = [{ id, label, part, selected }] (part: the key in the .json "parts"); bind(onPick) wires the clicks
export async function artButtonsDrawing(dev, art, buttons) {
  const data = art && await loadArt(art.name);
  const list = data ? buttons.filter((b) => data.parts?.[b.part]) : [];
  if (!list.length) return null;
  const uid = `al${++seq}`;
  const [sx, sy, sw, sh] = data.views.side, left = art.labels === 'left', labelX = left ? sx - 40 : sx + sw + 40;
  const vb = { x: sx - MARGIN - (left ? 420 : 0), y: sy - MARGIN, w: sw + 2 * MARGIN + 420, h: sh + 2 * MARGIN };
  const L = lines(uid, art.name, data);
  const callouts = list.map((b, i) => {
    const [x, y, w, h] = data.parts[b.part].box, cy = y + h / 2, ty = cy + i * 60;
    return `<path d="${left ? `M${x - 6} ${cy}L${labelX + 30} ${ty}H${labelX + 8}` : `M${x + w + 6} ${cy}L${labelX - 30} ${ty}H${labelX - 8}`}" fill="none" stroke="currentColor" opacity=".6" vector-effect="non-scaling-stroke"/>
      <text x="${labelX}" y="${ty}" font-size="46" fill="currentColor"${left ? ' text-anchor="end"' : ''} dominant-baseline="central">${esc(b.label)}</text>`;
  }).join('');
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${vb.x} ${vb.y} ${vb.w} ${vb.h}" role="group" aria-label="${esc(dev.product)}">
    <defs>${L.defs}</defs>${L.rect('side')}<g class="om-lines" aria-hidden="true">${callouts}</g></svg>`;
  return {
    html: `<div class="hero"><div class="al-stage" data-art-buttons style="aspect-ratio:${vb.w} / ${vb.h}">${svg}</div>
      ${art.from ? `<span class="hint">${esc(t('ms.sharedDrawing', { model: art.from }))}</span>` : ''}</div>`,
    bind(onPick) {
      const root = $('#main [data-art-buttons] svg');
      if (root) bindDrawingButtons(root, list.map((b) => ({ id: b.id, label: b.label, selected: b.selected, shapes: [{ d: data.parts[b.part].d }] })), onPick);
    }
  };
}

export { zoneKey };
