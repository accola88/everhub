// Both the key editor and RGB preview use the same gap between the top and side views.
export const SIDE_OFFSET = 170;
export const MOUSE_BOXES = {
  'dark-core': '125 38 1980 1060',
  nightsabre: '225 48 1850 1050',
  scimitar: '181 45 1965 1050',
  sabrev3: '116 68 1955 1024'
};

export function spreadMouseViews(svg) {
  const side = svg.querySelector('#seitenansicht');
  if (side) side.setAttribute('transform', `translate(${SIDE_OFFSET} 0) ${side.getAttribute('transform') || ''}`);
}

export function scimitarKey(number) {
  // Corsair numbers each column from bottom to top. The SVG groups are in drawing order, by row.
  const col = Math.floor((number - 1) / 3), row = 2 - (number - 1) % 3;
  const x = 33 + col * 79, y = 28 + row * 64;
  return { id: row * 4 + col + 1, x: SIDE_OFFSET + 1304 + x + .246 * y, y: 581 - .255 * x + y };
}
