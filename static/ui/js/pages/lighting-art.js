// SVG geometry for the illuminated parts. Coordinates refer to the supplied drawing.
import { drawingName, drawingSvg, lightDrawing } from './device-art.js';
import { MOUSE_BOXES, scimitarKey, spreadMouseViews } from './mouse-views.js';
import { bindDrawingButtons } from './device-buttons.js';

const trace = (part, width, segment) => ({ part, width, segment });
const strip = (d, width) => ({ d, width });
const sequence = (index, count, start = 0, end = 1) => {
  const size = (end - start) / count;
  return [start + index * size, start + (index + 1) * size];
};

const logo = (x, y, size) => ({ text: [x, y, size] });
const lenses = (...parts) => parts.map((name) => ({ part: `#led-${name}`, fill: true }));

// The paths live in their respective SVG views. Keys match the red byte in OpenLinkHub's ColorIndex
// arrays so reordered profile entries do not move a zone to another part of the shell.
const MOUSE_LIGHTS = {
  'dark-core': {
    0: lenses('wheel-top', 'wheel-side'),
    1: lenses('thumb-1'), 2: lenses('thumb-2'), 3: lenses('thumb-3'), 4: lenses('thumb-4'),
    5: lenses('tail-left'), 6: [logo(524, 805, 48)], 7: lenses('tail-right')
  },
  nightsabre: {
    0: lenses('front-left-top', 'front-left-side'), 1: lenses('front-right-top'),
    2: lenses('palm-left-1'), 3: lenses('palm-left-2'), 4: lenses('palm-left-3'),
    5: lenses('palm-right-1'), 6: lenses('palm-right-2'), 7: lenses('palm-right-3'),
    8: [logo(514, 834, 47)], 9: lenses('tail-1'), 10: lenses('tail-2'), 11: lenses('tail-3')
  },
  scimitar: {
    0: [logo(534, 810, 48)], 1: lenses('wheel-top', 'wheel-side'), 2: lenses('front'),
    3: Array.from({ length: 12 }, (_, i) => {
      const { x, y } = scimitarKey(i + 1);
      return { text: [x, y, 34, String(i + 1)] };
    })
  }
};
const DPI_LIGHTS = {
  'dark-core': {
    parts: { 8: 'dpi-1', 9: 'dpi-2', 10: 'dpi-3' },
    defaults: [[8], [8, 9], [8, 9, 10], [8, 9, 10]]
  },
  nightsabre: {
    parts: { 12: 'dpi-bottom', 13: 'dpi-middle', 14: 'dpi-top' },
    defaults: [[12], [12, 13], [13], [13, 14], [14], [12, 13, 14]]
  }
};

export function mouseLightingModel(dev) {
  const name = drawingName(dev);
  if (MOUSE_LIGHTS[name] && (name !== 'dark-core' || /^darkcorergbpro/i.test(dev.template || ''))) return name;
}

export async function mouseLights(dev, d, zones, extras, names) {
  const name = mouseLightingModel(dev);
  if (!name) return null;
  const model = MOUSE_LIGHTS[name];
  const shapes = zones.map(([key, zone]) => {
    const index = zone.ColorIndex?.[0];
    // Both Scimitar families call the keypad "Side". They use different bytes for it.
    const sideKeypad = name === 'scimitar' && /^side$/i.test(zone.Name || '');
    return [key, names[key], model[sideKeypad ? 3 : index] || []];
  });
  // The firmware drives a separate three-LED DPI indicator. Reproduce the active stage of each mouse.
  const profile = d.DeviceProfile || {};
  const stages = profile.Profiles || {};
  const stageId = d.SniperMode ? Object.keys(stages).find((id) => stages[id].Sniper) : profile.Profile;
  const stage = stages[stageId], dpi = DPI_LIGHTS[name];
  const indicator = stage?.Sniper && extras.includes('SniperColor') ? 'SniperColor' : 'DPIColor';
  if (extras.includes(indicator) && dpi) {
    // Older serialized profiles may omit the indicator byte offsets.
    const bytes = stage?.ColorIndex ? Object.values(stage.ColorIndex).map(([red]) => red) : dpi.defaults[stageId ?? 0] || [];
    const lit = bytes.map((red) => dpi.parts[red]).filter(Boolean);
    if (lit.length) shapes.push([indicator, names[indicator], lenses(...lit)]);
  }
  return lightDrawing(dev, name, await drawingSvg(name), shapes, { box: MOUSE_BOXES[name], prepare: spreadMouseViews });
}

function headsetLights(name, zone) {
  const label = zone.toLowerCase();
  if (label.includes('indicator')) {
    if (name === 'hs80') return lenses('status');
    if (name === 'virtuoso-rgb') return [strip('M1692 967l14 -7', 8)];
  }
  if (label.includes('microphone')) {
    if (name === 'hs80') return [strip('M1149 1010Q1132 1028 1150 1052', 9)];
    if (name === 'virtuoso-rgb') return [
      { part: '#mikrofon-seitlich > rect', fill: true },
      { part: '#mikrofon-vorn > rect', fill: true }
    ];
    return [];
  }
  if (name === 'virtuoso-max') {
    const index = +(label.match(/\d+/)?.[0] || 1) - 1;
    const side = label.includes('right') ? 'rechts' : 'links';
    // The front view faces the wearer. Their left earcup is on the viewer's right.
    const source = `#ohrschale-${side === 'links' ? 'rechts' : 'links'}`;
    const bands = [trace(source, 9, sequence(index, 3, 0, .285))];
    if (side === 'links') bands.push(trace('#ohrmuschel-seitlich > ellipse:nth-of-type(1)', 10, sequence(index, 3)));
    return bands;
  }
  if (name === 'void-v2' && label.includes('top')) return [trace('#ohrmuschel-seitlich > path:nth-of-type(2)', 9, [.04, .83])];
  if (name === 'void-v2' && label.includes('bottom')) return [trace('#ohrmuschel-seitlich > path:nth-of-type(5)', 9, [0, .5])];
  if (name === 'void' && /logo\s+l/.test(label)) return [logo(1596, 744, 81), logo(856, 723, 56)];
  if (name === 'void' && /logo\s+r/.test(label)) return [logo(238.8, 723, 56)];
  if (label.includes('logo') && name === 'hs80') return [logo(1652, 726, 84)];
  if (label.includes('logo') && name === 'virtuoso-rgb') return [logo(1551, 715, 95)];
  return [];
}

export async function peripheralLightArt(dev, zones, names = {}) {
  const name = drawingName(dev);
  const svg = await drawingSvg(name);
  return lightDrawing(dev, name, svg, zones.map(([key, label]) => [
    key, names[key] || label,
    headsetLights(name, label)
  ]));
}

function accessoryLights(name, key) {
  if (name === 'mm700' && key >= 1 && key <= 3) {
    if (key === 2) return [logo(1776, 251, 40)];
    // The path starts beside the module and runs around the left, bottom, and right edges.
    return [trace('#mittlere-kante', 10, key === 1 ? [0, .495] : [.495, 1])];
  }
  if (name === 'mm800' && key >= 1 && key <= 15) {
    if (key <= 5) return [trace('#lichtkante-links', 9, sequence(key - 1, 5))];
    if (key <= 10) return [trace('#lichtkante-unten', 9, sequence(key - 6, 5))];
    return [trace('#lichtkante-rechts', 9, sequence(key - 11, 5))];
  }
  if (name === 'st100' && key >= 1 && key <= 9) {
    if (key === 1) return [logo(647, 315, 55)];
    const front = (i) => strip(`M${407.6 + i * 160} 1068h160`, 8);
    const right = (i) => strip(`M${1159.6 + i * 160} 1068h160`, 8);
    // The jack and USB-A port mark the right-hand view, with the front on the left.
    if (key === 9) return [front(2), right(0)];
    if (key >= 7) return [front(key - 7)];
    if (key === 6) return [right(1)];
    if (key === 4) return [right(2)];
  }
  return [];
}

export async function accessoryLightArt(dev, zones) {
  const name = drawingName(dev);
  const box = { mm700: '60 52 1924 1032', mm800: '390 36 1268 1100', st100: '350 45 1344 1068' }[name];
  return lightDrawing(dev, name, await drawingSvg(name),
    zones.map(([key, label]) => [key, label, accessoryLights(name, +key)]), { box });
}

// The band is cut into SVG surfaces, with the same indices and clockwise start on the right as
// OpenLinkHub's two-ring layout for a 44-LED LINK AIO (overview.js, generateLedDataPerDevice).
function ringSegment(cx, cy, inner, outer, index, count, clipPath) {
  const step = 2 * Math.PI / count;
  const a = (index - .5) * step, b = a + step;
  const point = (r, angle) => `${(cx + r * Math.cos(angle)).toFixed(3)} ${(cy + r * Math.sin(angle)).toFixed(3)}`;
  if (count === 1) {
    return { fill: true, clipPath, d: `M${point(outer, 0)}A${outer} ${outer} 0 1 1 ${point(outer, Math.PI)}A${outer} ${outer} 0 1 1 ${point(outer, 0)}Z
      M${point(inner, 0)}A${inner} ${inner} 0 1 0 ${point(inner, Math.PI)}A${inner} ${inner} 0 1 0 ${point(inner, 0)}Z` };
  }
  return { fill: true, clipPath, d: `M${point(outer, a)}A${outer} ${outer} 0 0 1 ${point(outer, b)}L${point(inner, b)}A${inner} ${inner} 0 0 0 ${point(inner, a)}Z` };
}

const RINGS = {
  elitelcd: [558.4, 596.4, 296, 310],
  'icue-link-aio-lcd': [480.45, 576, 297, 306],
  'xc7-elite-lcd': [511.3, 576.3, 264, 283]
};

export async function towerLightArt(dev, towers) {
  const layout = towers.map((tower, i) => ({
    ...tower, x: i === 0 ? 694 : 1315 + (i - 1) * 638,
    width: i === 0 ? 21 : 59, base: 589 + i * 638
  }));
  const zones = layout.flatMap(({ id, count, x, width }) => {
    const pitch = (1029 - 80) / count;
    return Array.from({ length: count }, (_, i) => [
      `${id}:${i}`, `LED ${i + 1}`, [{ d: `M${x} ${1029 - i * pitch}h${width}v-${pitch}h-${width}Z`, fill: true }]
    ]);
  });
  const prepare = (root) => {
    const right = root.querySelector('#rechte-ansicht');
    if (towers.length === 1) right?.remove();
    for (let i = 2; i < towers.length && right; i++) {
      const copy = right.cloneNode(true);
      copy.removeAttribute('id');
      copy.querySelectorAll('[id]').forEach((el) => el.removeAttribute('id'));
      copy.setAttribute('transform', `translate(${(i - 1) * 638} 0)`);
      right.after(copy);
    }
  };
  const art = lightDrawing(dev, 'lt100', await drawingSvg('lt100'), zones,
    { box: `530 38 ${350 + (towers.length - 1) * 638} 1076`, prepare });
  return art && {
    ...art,
    bindTowers(root, active, onPick) {
      bindDrawingButtons(root, layout.map(({ id, label, base, x, width }) => ({
        id, label, selected: id === active,
        shapes: [{ d: `M${x - 4} 68h${width + 8}v963h-${width + 8}Z M${base} 1031h231v52h-231Z` }]
      })), onPick);
    }
  };
}

export async function coolingLightArt(dev, name, count) {
  const svg = await drawingSvg(name);
  return lightDrawing(dev, name, svg, Array.from({ length: count }, (_, index) => {
    let shapes = [];
    if (name === 'xd5-elite-lcd') {
      // OpenLinkHub presents the reservoir's 22 LEDs in a single row. The visible diffuser is at the base of the reservoir.
      const pitch = 253 / count;
      shapes = [489, 1304].map((x) => ({ d: `M${x + index * pitch} 582h${pitch}v20h-${pitch}Z`, fill: true,
        clipPath: x === 489 ? 'rastermaske-vorn' : 'rastermaske-seitlich' }));
    } else if (name === 'icue-link-aio-lcd' && count === 44) {
      shapes = [index < 20 ? ringSegment(480.45, 576, 285, 460, index, 20, 'link-pump-rgb')
        : ringSegment(...RINGS[name], index - 20, 24)];
    } else if (RINGS[name]) {
      shapes = [ringSegment(...RINGS[name], index, count)];
    }
    return [String(index), `LED ${index + 1}`, shapes];
  }));
}
