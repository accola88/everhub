import { svgTransformIn } from './svg-geometry.js';

const NS = 'http://www.w3.org/2000/svg';

// Draw the interactive faces above the artwork so its empty fills, texture and legends cannot swallow a click.
export function bindDrawingButtons(svg, buttons, onPick) {
  const layer = document.createElementNS(NS, 'g');
  layer.classList.add('drawing-buttons');
  svg.append(layer);
  for (const { id, label, shapes, legend, fixed, selected } of buttons) {
    const group = document.createElementNS(NS, 'g');
    const drawn = [];
    for (const shape of shapes) {
      const source = shape.part && svg.querySelector(shape.part);
      if (!source && !shape.d) continue;
      const face = document.createElementNS(NS, source?.localName || 'path');
      if (source) {
        for (const attr of source.attributes) {
          if (['d', 'points', 'x', 'y', 'width', 'height', 'rx', 'ry', 'cx', 'cy', 'r'].includes(attr.name)) face.setAttribute(attr.name, attr.value);
        }
        const transform = svgTransformIn(source, svg);
        if (transform) face.setAttribute('transform', transform);
      } else {
        face.setAttribute('d', shape.d);
        if (shape.matrix) face.setAttribute('transform', shape.matrix);
      }
      face.classList.add('drawing-button-face');
      drawn.push(face);
    }
    if (!drawn.length) continue;
    group.classList.add('drawing-button');
    group.classList.toggle('sel', !!selected);
    group.dataset.btn = id;
    const title = document.createElementNS(NS, 'title');
    title.textContent = label;
    group.append(title, ...drawn);
    // a legend without a position is centred on the first shape that names a part of the drawing; without one it is left out
    const [x, y, text] = Array.isArray(legend) ? legend : [null, null, legend];
    const part = legend && x === null ? shapes.find((shape) => shape.part)?.part : null;
    const centre = part ? svg.querySelector(part) : null;
    if (legend && (x !== null || centre instanceof SVGGraphicsElement)) {
      const lettering = document.createElementNS(NS, 'text');
      if (x === null) {
        const source = centre, box = source.getBBox();
        lettering.setAttribute('x', box.x + box.width / 2);
        lettering.setAttribute('y', box.y + box.height / 2);
        const transform = svgTransformIn(source, svg);
        if (transform) lettering.setAttribute('transform', transform);
      } else {
        lettering.setAttribute('x', x);
        lettering.setAttribute('y', y);
      }
      lettering.textContent = text;
      group.append(lettering);
    }
    if (fixed) group.classList.add('fixed');
    else {
      group.setAttribute('role', 'button');
      group.setAttribute('aria-label', label);
      group.setAttribute('aria-pressed', String(!!selected));
      group.setAttribute('tabindex', '0');
      group.addEventListener('click', () => onPick(id));
      group.addEventListener('keydown', (event) => {
        if (event.key !== 'Enter' && event.key !== ' ') return;
        event.preventDefault();
        onPick(id);
      });
    }
    layer.append(group);
  }
}
