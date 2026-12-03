import { esc } from '../core.js';
import { rgbToHex } from '../api.js';
import { drawingSvg } from './device-art.js';

const numbered = (prefix, count) => Array.from({ length: count }, (_, i) => `${prefix}-${i + 1}`);
const units = (count) => Array(count).fill(1);
const bounds = (el) => ['x', 'y', 'width', 'height', 'rx'].map((name) => Number(el.getAttribute(name)));
const rect = ([x, y, w, h, r = 9.5], cls) => `<rect class="${cls}" x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}"/>`;
const edge = 1322.3;

const CSS = `
  :host { display: block; font-family: var(--font, system-ui); }
  .k70 { width: 100%; height: auto; display: block; }
  .k70-case { fill: none; stroke: var(--line-art, #85868b); stroke-width: 2.35; pointer-events: none; }
  .k70-key { cursor: pointer; }
  .k70-face { fill: transparent; stroke: color-mix(in srgb, var(--kc, #b6b7bb) 74%, #202125); stroke-width: 2.5; }
  .k70-cap { fill: transparent; stroke: rgb(240 240 238 / 46%); stroke-width: 1.8; pointer-events: none; }
  .k70-key:hover .k70-face, .k70-key:focus-visible .k70-face { stroke: var(--accent-hi); stroke-width: 4; }
  .k70-key.sel .k70-face { fill: rgb(111 135 255 / 18%); stroke: var(--accent-hi); stroke-width: 4; }
  .k70-label { display: grid; width: 100%; height: 100%; place-items: center; text-align: center;
    color: var(--kc, #c0c2c7); font-size: 19px; line-height: 1.05; font-weight: 500; overflow: hidden; }
  .k70-label .ki { width: 28px; height: 28px; }
  .k70-label.long { font-size: 14px; }
  .k70-key foreignObject { pointer-events: none; }
  .k70-key.changed .k70-label { color: var(--accent-hi); }
  .k70-segment.k70-face { stroke: transparent; fill: color-mix(in srgb, var(--kc, transparent) 17%, transparent); }
  .k70-key.sel .k70-segment, .k70-key:hover .k70-segment { stroke: var(--accent-hi); }
`;

export async function k70Html({ uids, keyOf, selKeys, label, colors, changed }) {
  const raw = await drawingSvg('k70-pro');
  if (!raw) return null;
  const doc = new DOMParser().parseFromString(raw, 'image/svg+xml');
  const part = (id) => doc.getElementById(id);
  const rows = Array.from({ length: 7 }, (_, i) => uids.filter((uid) => uid.startsWith(`${i}:`))
    .sort((a, b) => +a.split(':')[1] - +b.split(':')[1]));
  const iso = rows[5].length === 18;
  const splitSpace = rows[6].filter((uid) => /^(?:-{3,}|space|spazio)$/i.test(keyOf(uid).keyName)).length;
  if (rows[0].length !== 7 || rows[1].length !== 20 || rows[2].length !== 21
      || ![20, 21].includes(rows[3].length) || ![16, 17].includes(rows[4].length)
      || ![17, 18].includes(rows[5].length) || !splitSpace || rows[6].length !== 12 + splitSpace
      || rows.reduce((n, row) => n + row.length, 0) !== uids.length) return null;

  const legend = (uid, [x, y, w, h], labelText = label(keyOf(uid).keyName)) => {
    if (!labelText) return '';
    const long = w < 90 && labelText.length > 7 && !labelText.includes('<svg');
    return `<foreignObject x="${x}" y="${y}" width="${w}" height="${h}"><div xmlns="http://www.w3.org/1999/xhtml"
      class="k70-label${long ? ' long' : ''}">${labelText}</div></foreignObject>`;
  };
  const key = (uid, html) => {
    const id = +uid.split(':')[1], k = keyOf(uid), name = esc(k.keyName);
    const color = colors && !k.noColor ? ` style="--kc:${rgbToHex(k.color)}"` : '';
    return `<g class="k70-key${selKeys.has(id) ? ' sel' : ''}${changed?.(id) ? ' changed' : ''}" data-key="${id}" role="button"
      aria-label="${name}" tabindex="0"${color}><title>${name}</title>${html}</g>`;
  };
  const cap = (uid, outer, inner, labelText) => key(uid, rect(outer, 'k70-face') + (inner ? rect(inner, 'k70-cap') : '') + legend(uid, inner || outer, labelText));
  const drawn = (uid, id) => {
    const el = part(id);
    const [outer, inner] = el.localName === 'rect' ? [el] : [...el.children];
    return cap(uid, bounds(outer), inner ? bounds(inner) : null);
  };
  const named = (uids, ids) => uids.map((uid, i) => drawn(uid, ids[i])).join('');

  // The drawing omits one cap in several alphanumeric rows. Fit the layout's
  // actual number of keys and standard unit widths into the drawn row edges.
  const fit = (uids, widths, row, end) => {
    const [left, y, , h] = bounds(part(`reihe-${row}-1`).firstElementChild);
    const gap = 6.5, pitch = (end - left + gap) / widths.reduce((a, b) => a + b);
    let x = left;
    return uids.map((uid, i) => {
      const step = widths[i] * pitch, w = step - gap;
      const result = cap(uid, [x, y, w, h], [x + 10.9, y + .25, w - 21.8, h - 13.55, 8]);
      x += step;
      return result;
    }).join('');
  };
  const withExtras = (row, alphaCount, extraIds, body) => body(row.slice(0, alphaCount)) + named(row.slice(alphaCount), extraIds);
  const numberRow = withExtras(rows[2], 14, [...numbered('navigation-1', 3), ...numbered('nummernblock-1', 3), 'nummernblock-minus'],
    (keys) => fit(keys, [...units(13), 2], 1, edge));
  const tabRow = withExtras(rows[3], rows[3].length - 7, [...numbered('navigation-2', 3), ...numbered('nummernblock-2', 3), 'nummernblock-plus'],
    (keys) => fit(iso ? keys.slice(0, 13) : keys, [1.5, ...units(12), ...(iso ? [] : [1.5])], 2, iso ? 1193 : edge));
  const capsRow = withExtras(rows[4], rows[4].length - 3, numbered('nummernblock-3', 3),
    (keys) => fit(keys.slice(0, 13), [1.75, ...units(iso ? 12 : 11), ...(iso ? [] : [2.25])], 3, iso ? 1214 : edge));
  const isoEnter = iso ? (rows[3].length === 21 ? rows[3][13] : rows[4][13]) : null;
  const enter = isoEnter ? key(isoEnter, [...part('iso-enter').children].map((p, i) =>
    `<path class="${i ? 'k70-cap' : 'k70-face'}" d="${p.getAttribute('d')}"/>`).join('') + legend(isoEnter, [1231, 532, 80, 68])) : '';
  const shiftRow = withExtras(rows[5], rows[5].length - 5, ['pfeil-oben', ...numbered('nummernblock-4', 3), 'nummernblock-eingabe'],
    (keys) => fit(keys, [iso ? 1.25 : 2.25, ...units(iso ? 11 : 10), 2.75], 4, edge));

  const spaceBox = bounds(part('reihe-5-4').firstElementChild);
  const space = rows[6].slice(3, 3 + splitSpace).map((uid, i) => {
    const [x, y, w, h] = spaceBox, width = w / splitSpace;
    return splitSpace === 1 ? cap(uid, spaceBox, bounds(part('reihe-5-4').lastElementChild), '')
      : key(uid, rect([x + i * width + 2, y + 2, width - 4, h - 4, 6], 'k70-face k70-segment'));
  }).join('');
  const bottom = named(rows[6].slice(0, 3), numbered('reihe-5', 3)) + space
    + named(rows[6].slice(3 + splitSpace), ['reihe-5-5', 'reihe-5-6', 'reihe-5-7', 'reihe-5-8', ...numbered('navigation-3', 3), 'nummernblock-null', 'nummernblock-dezimal']);
  const [profile, brightness, lock, logo, mute, louder, quieter] = rows[0];
  const top = named([profile, brightness, lock], numbered('bedientaste', 3))
    + key(logo, rect([925, 120, 198, 50, 5], 'k70-face') + legend(logo, [925, 120, 198, 50], 'Logo'))
    + cap(mute, [1720, 124, 76, 54, 6])
    + key(quieter, rect([1806, 124, 61, 54, 5], 'k70-face k70-segment'))
    + key(louder, rect([1868, 124, 61, 54, 5], 'k70-face k70-segment'));
  const fixed = ['gehaeuse', 'mittelfeld', 'lautstaerkewalze'].map((id) => part(id).outerHTML).join('');
  const spaceOutline = splitSpace > 1 ? [...part('reihe-5-4').children].map((p) => p.outerHTML).join('') : '';

  return `<style>${CSS}</style><svg class="k70" viewBox="41 72 1966 746" aria-label="K70">
    <g class="k70-case">${fixed}${spaceOutline}</g>${top}${named(rows[1], [...numbered('funktion', 16), ...numbered('medientaste', 4)])}
    ${numberRow}${tabRow}${capsRow}${enter}${shiftRow}${bottom}</svg>`;
}
