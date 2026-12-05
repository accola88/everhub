// SVG geometry for the illuminated parts. Coordinates refer to the supplied drawing.
// Headsets, the ST100 stand and the LT100 towers are drawn on the user's line drawings (artlight.js); the MM700 / MM800 mousepads and
// the coolers still use their SVG drawings with the light paths below.
import { drawingName, drawingSvg, lightDrawing } from './device-art.js';
import { deviceArtOf, artLightDrawing, artTowerDrawing, zoneKey } from './artlight.js';

const trace = (part, width, segment) => ({ part, width, segment });
const sequence = (index, count, start = 0, end = 1) => {
  const size = (end - start) / count;
  return [start + index * size, start + (index + 1) * size];
};
const logo = (x, y, size) => ({ text: [x, y, size] });

// Mice whose driver copies the effect output into the LED bytes in sorted zone order (not by the zone's ColorIndex).
export function mouseLightingModel(dev) {
  const model = String(dev.product || '').toLowerCase(), template = String(dev.template || '').toLowerCase();
  if (/dark\s*core/.test(model) || template.startsWith('darkcore')) return /^darkcorergbpro/.test(template) ? 'dark-core' : undefined;
  if (/nightsabre/.test(model) || template.startsWith('nightsabre')) return 'nightsabre';
  if (/scimitar/.test(model) || template.startsWith('scimitar')) return 'scimitar';
}

export async function peripheralLightArt(dev, zones, names = {}) {
  const art = deviceArtOf(dev);
  return art ? artLightDrawing(dev, art, zones.map(([key, label]) => [key, names[key] || label, zoneKey(label)])) : null;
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
  return [];
}

export async function accessoryLightArt(dev, zones) {
  const art = deviceArtOf(dev);
  if (art) return artLightDrawing(dev, art, zones.map(([key, label]) => [key, label, `z${+key}`]));
  const name = drawingName(dev);
  const box = { mm700: '60 52 1924 1032', mm800: '390 36 1268 1100' }[name];
  if (!box) return null;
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
  const drawn = deviceArtOf(dev);
  return drawn ? artTowerDrawing(dev, drawn, towers) : null;
}

// the pump heads have their LEDs on the front only: the lighting page shows the front view without the side view
// (the XD5's reservoir shows its LEDs on both views and keeps them)
function frontOnly(root) {
  root.querySelector('#seitenansicht')?.remove();
  const b = root.getBBox(), m = 16;
  root.setAttribute('viewBox', `${b.x - m} ${b.y - m} ${b.width + 2 * m} ${b.height + 2 * m}`);
  root.closest('[data-light-drawing]')?.setAttribute('data-front-only', '');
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
  }), RINGS[name] ? { prepare: frontOnly } : undefined);
}
