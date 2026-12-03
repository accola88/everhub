// Optional artwork for the shared device page, indexed by driver template.
// Dedicated interactive drawings are registered with their own page instead.
import { $, esc, ICON } from '../core.js';
import { t } from '../i18n.js';
import { svgTransformIn } from './svg-geometry.js';
import { keyboardArt } from './kbart.js';
import { mouseArt, loadArt } from './msart.js';
import { deviceArtOf } from './artlight.js';

const DRAWINGS = {
  'gc553g2': 'gc553g2', 'k100': 'k100',
  'sabrev3pro': 'sabrev3', 'scufomega': 'omega', 'scufenvisionprow': 'scuf-envision',
  'mm700': 'mm700', 'mm800': 'mm800',
  'nexus': 'icue-nexus', 'xeneonedge': 'xeneon-edge', 'xc7': 'xc7-elite-lcd',
  'nautiluslcd': 'nautilus-lcd',
};

export function drawingName(dev, name = '') {
  const model = String(name || dev.product || '').toLowerCase();
  const template = name ? '' : dev.template?.replace(/\.html$/i, '').toLowerCase() || '';
  if (/dominator platinum rgb/.test(model)) return 'dominator-platinum';
  if (/vengeance/.test(model)) return 'ddr-vengeance';
  if (/scuf.*envision/.test(model)) return 'scuf-envision';
  if (/xd5.*lcd/.test(model)) return 'xd5-elite-lcd';
  if (/nautilus.*lcd/.test(model)) return 'nautilus-lcd';
  if (/xc7.*lcd/.test(model)) return 'xc7-elite-lcd';
  if (/\blink\b.*(?:\b(?:h\d{3}i|titan)\b).*lcd|\b(?:h\d{3}i|titan)\b.*\blink\b.*lcd/.test(model)) return 'icue-link-aio-lcd';
  if (/elite.*lcd/.test(model)) return 'elitelcd';
  if (name) return undefined;
  return DRAWINGS[template];
}

export const drawingUrl = (name) => `/static/ui/img/${name}.svg`;

export function drawingPreview(dev, name = drawingName(dev)) {
  return name ? `<div class="hero"><img class="device-preview" src="${esc(drawingUrl(name))}" alt="${esc(dev.product)}"></div>` : '';
}

const svgCache = new Map();
export function drawingSvg(name) {
  if (!name) return Promise.resolve('');
  // only a drawing that arrived stays cached: a failed request (e.g. during a service restart) is tried again next time
  if (!svgCache.has(name)) {
    const request = fetch(drawingUrl(name)).then((r) => (r.ok ? r.text() : '')).catch(() => '');
    svgCache.set(name, request);
    request.then((text) => { if (!text && svgCache.get(name) === request) svgCache.delete(name); });
  }
  return svgCache.get(name);
}

export function croppedDrawing(svg, box, viewId) {
  const parsed = new DOMParser().parseFromString(svg, 'image/svg+xml').documentElement;
  if (parsed.localName !== 'svg') return '';
  parsed.getElementById('hintergrund')?.remove();
  const view = viewId && parsed.getElementById(viewId);
  if (view) {
    for (const sibling of [...view.parentElement.children]) {
      if (sibling !== view) sibling.remove();
    }
  }
  for (const attr of ['width', 'height', 'role', 'aria-labelledby']) parsed.removeAttribute(attr);
  parsed.setAttribute('viewBox', box);
  parsed.setAttribute('aria-hidden', 'true');
  return parsed.outerHTML;
}

const NS = 'http://www.w3.org/2000/svg';

function lightShape(root, { part, d, width, segment, fill = false, text, clipPath }) {
  if (text) {
    const [x, y, size, label] = text;
    const light = document.createElementNS(NS, 'text');
    light.setAttribute('x', x);
    light.setAttribute('y', y);
    light.setAttribute('font-size', size);
    light.classList.add('art-light', 'art-light-fill', 'art-light-text');
    if (!label) light.classList.add('art-light-label');
    light.textContent = label || 'L';
    return light;
  }
  const source = part && root.querySelector(part);
  if (part && !(source instanceof SVGGeometryElement)) return null;
  const light = d || segment ? document.createElementNS(NS, 'path') : source?.cloneNode(false);
  if (!light) return null;
  if (d) light.setAttribute('d', d);
  if (segment) {
    // Sample just the assigned section of the original path, keeping its curves and corners.
    const geometry = source || light;
    const length = geometry.getTotalLength(), [start, end] = segment;
    const steps = Math.max(2, Math.ceil(length * (end - start) / 8));
    const points = Array.from({ length: steps + 1 }, (_, i) => {
      const { x, y } = geometry.getPointAtLength(length * (start + (end - start) * i / steps));
      return `${x.toFixed(2)} ${y.toFixed(2)}`;
    });
    light.setAttribute('d', `M${points.join('L')}`);
  }
  for (const attr of ['id', 'class', 'style', 'fill', 'stroke', 'stroke-width', 'pointer-events', 'transform']) light.removeAttribute(attr);
  const transform = source && svgTransformIn(source, root);
  if (transform) light.setAttribute('transform', transform);
  light.classList.add('art-light');
  if (clipPath) light.setAttribute('clip-path', `url(#${clipPath})`);
  if (segment) light.classList.add('art-light-segment');
  if (fill) light.classList.add('art-light-fill');
  light.style.setProperty('--art-width', width || 8);
  return light;
}

export function lightDrawing(dev, name, svg, zones, { box, prepare } = {}) {
  if (!svg) return null;
  const nodes = new Map();
  return {
    html: `<div class="hero"><div class="device-preview device-preview-svg" data-light-drawing data-art="${esc(name)}" role="group" aria-label="${esc(dev.product)}">${svg}</div></div>`,
    bind(colorOf, onSelect) {
      const root = $('#main [data-light-drawing] svg');
      if (!root) return;
      if (box) root.setAttribute('viewBox', box);
      root.setAttribute('role', 'group');
      root.removeAttribute('width');
      root.removeAttribute('height');
      root.querySelector('#hintergrund')?.remove();
      root.querySelector('title')?.remove();
      root.removeAttribute('aria-labelledby');
      prepare?.(root);
      const layer = document.createElementNS(NS, 'g');
      root.append(layer);
      for (const [key, label, shapes] of zones) {
        const lights = [];
        for (const shape of shapes) {
          const light = lightShape(root, shape);
          if (!light) continue;
          const title = document.createElementNS(NS, 'title');
          title.textContent = label;
          light.dataset.artZone = key;
          if (onSelect) {
            light.classList.add('art-light-click');
            light.addEventListener('click', (event) => onSelect(key, event));
            if (!lights.length) {
              light.setAttribute('tabindex', '0');
              light.setAttribute('role', 'button');
              light.setAttribute('aria-label', label);
              light.addEventListener('keydown', (event) => {
                if (event.key !== 'Enter' && event.key !== ' ') return;
                event.preventDefault();
                onSelect(key, event);
              });
            }
          }
          light.append(title);
          lights.push(light);
          layer.append(light);
        }
        nodes.set(key, lights);
        this.paint(key, colorOf(key));
      }
    },
    select(keys) {
      for (const [key, lights] of nodes) for (const el of lights) {
        const selected = keys.has(+key);
        el.classList.toggle('art-light-selected', selected);
        if (el.hasAttribute('role')) el.setAttribute('aria-pressed', String(selected));
      }
    },
    paint(key, color) {
      for (const el of nodes.get(key) || []) {
        el.style.color = color || 'transparent';
      }
    }
  };
}

// the user's line drawing of the model (static/ui/img/art/<name>.webp: light lines on transparency), else the older drawing
const lineArt = (dev) => (keyboardArt(dev.template) || mouseArt(dev) || deviceArtOf(dev))?.name;

export function deviceArt(dev) {
  const lines = lineArt(dev), name = drawingName(dev);
  const drawing = lines ? `/static/ui/img/art/${lines}.webp` : name && drawingUrl(name);
  return `<figure class="device-art" data-device-art>
    <span data-device-icon aria-hidden="true">${ICON[dev.category] || ICON.generic}</span>
    ${drawing ? `<img${lines ? ` class="device-art-lines" data-art="${esc(lines)}"` : ''} src="${esc(drawing)}" alt="${esc(dev.product)}" hidden>` : ''}
    <figcaption>${t('dev.artPlaceholder')}</figcaption>
  </figure>`;
}

export function bindDeviceArt() {
  const root = $('#main [data-device-art]'), img = root?.querySelector('img');
  if (!img) return;
  const sync = () => {
    const loaded = img.complete && img.naturalWidth > 0;
    img.hidden = !loaded;
    root.querySelector('[data-device-icon]').hidden = loaded;
    root.querySelector('figcaption').hidden = loaded;
  };
  img.addEventListener('load', sync);
  img.addEventListener('error', sync);
  sync();
  // a line drawing shows only its views: a keyboard without the wrist rest, mice and headsets without the empty page around them
  if (img.dataset.art) loadArt(img.dataset.art).then((data) => {
    const [W, H] = data?.size || [];
    const boxes = data?.view ? [data.view] : Object.values(data?.views || {});
    if (!W || !boxes.length) return;
    const x = Math.max(0, Math.min(...boxes.map((b) => b[0])) - 20), y = Math.max(0, Math.min(...boxes.map((b) => b[1])) - 20);
    const x1 = Math.min(W, Math.max(...boxes.map((b) => b[0] + b[2])) + 20), y1 = Math.min(H, Math.max(...boxes.map((b) => b[1] + b[3])) + 20);
    img.style.setProperty('object-view-box', `inset(${y}px ${W - x1}px ${H - y1}px ${x}px)`);
    img.style.aspectRatio = `${x1 - x} / ${y1 - y}`;
  });
}
