// Line symbols for the lighting effects (own drawings on a 24 grid, same stroke as the navigation icons).
// fxIcon(id, name) also matches effects of keyboards on the receiver by their name ("Rainbow Wave" ...).
const P = {
  off: '<path d="M12 4v7"/><path d="M7.4 7.2a6.5 6.5 0 1 0 9.2 0"/>',
  keyboard: '<rect x="3" y="6.5" width="18" height="11" rx="2"/><path d="M6.5 10h1M9.5 10h1M12.5 10h1M15.5 10h1M8 14h8"/>',
  static: '<circle cx="12" cy="12" r="6.5"/><circle cx="12" cy="12" r="3" fill="currentColor" stroke="none"/>',
  rainbow: '<path d="M3.5 16a8.5 8.5 0 0 1 17 0"/><path d="M7 16a5 5 0 0 1 10 0"/><path d="M10.4 16a1.6 1.6 0 0 1 3.2 0"/>',
  pastelrainbow: '<path d="M3.5 16a8.5 8.5 0 0 1 17 0" stroke-dasharray="2.2 2.4"/><path d="M7 16a5 5 0 0 1 10 0"/><path d="M10.4 16a1.6 1.6 0 0 1 3.2 0" stroke-dasharray="1.2 1.6"/>',
  spiralrainbow: '<path d="M12 12a1.5 1.5 0 0 1 1.5 1.5 3 3 0 0 1-3 3 4.5 4.5 0 0 1-4.5-4.5 6 6 0 0 1 6-6 7.5 7.5 0 0 1 7.5 7.5"/>',
  pastelspiralrainbow: '<path d="M12 12a1.5 1.5 0 0 1 1.5 1.5 3 3 0 0 1-3 3 4.5 4.5 0 0 1-4.5-4.5 6 6 0 0 1 6-6 7.5 7.5 0 0 1 7.5 7.5" stroke-dasharray="2 2.2"/>',
  wave: '<path d="M3 12c2.2-4.5 4.3-4.5 6.5 0s4.3 4.5 6.5 0 3.3-3 5-1.5"/>',
  colorwave: '<path d="M3 9.5c2.2-3.5 4.3-3.5 6.5 0s4.3 3.5 6.5 0 3.3-2.3 5-1"/><path d="M3 15.5c2.2-3.5 4.3-3.5 6.5 0s4.3 3.5 6.5 0 3.3-2.3 5-1"/>',
  rainbowwave: '<path d="M3 7.5c2.2-2.6 4.3-2.6 6.5 0s4.3 2.6 6.5 0 3.3-1.7 5-.8"/><path d="M3 12c2.2-2.6 4.3-2.6 6.5 0s4.3 2.6 6.5 0 3.3-1.7 5-.8"/><path d="M3 16.5c2.2-2.6 4.3-2.6 6.5 0s4.3 2.6 6.5 0 3.3-1.7 5-.8"/>',
  colorshift: '<path d="M5 9.5a7.5 7.5 0 0 1 13.2-2.8"/><path d="M18.5 3.8v3.3h-3.3"/><path d="M19 14.5a7.5 7.5 0 0 1-13.2 2.8"/><path d="M5.5 20.2v-3.3h3.3"/>',
  colorpulse: '<circle cx="12" cy="12" r="2"/><circle cx="12" cy="12" r="5.5"/><circle cx="12" cy="12" r="9"/>',
  colorwarp: '<path d="M6 10.5l6-5 6 5"/><path d="M6 15l6-5 6 5"/><path d="M6 19.5l6-5 6 5"/>',
  circle: '<circle cx="12" cy="12" r="7.5"/>',
  circleshift: '<path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3"/><path d="M19.8 4.5v3.6h-3.6"/><circle cx="12" cy="12" r="1.6" fill="currentColor" stroke="none"/>',
  flickering: '<path d="M12 3.5l1.9 5.3 5.6.2-4.4 3.5 1.6 5.4L12 14.8l-4.7 3.1 1.6-5.4L4.5 9l5.6-.2z"/>',
  storm: '<path d="M13.5 3L6.5 13.5h5L10.5 21l7-10.5h-5z"/>',
  rain: '<path d="M8 4.5l-2 4M13 4.5l-2 4M18 4.5l-2 4M10.5 12l-2 4M15.5 12l-2 4M8 18.5l-1 2M13 18.5l-1 2"/>',
  spinner: '<path d="M12 3.5v3M12 17.5v3M3.5 12h3M17.5 12h3M6 6l2.1 2.1M15.9 15.9L18 18M6 18l2.1-2.1M15.9 8.1L18 6"/>',
  rotator: '<circle cx="12" cy="12" r="7.5"/><circle cx="12" cy="4.5" r="1.8" fill="currentColor" stroke="none"/><path d="M16.5 17.5l2 1.2"/>',
  rotarystack: '<ellipse cx="12" cy="7" rx="7.5" ry="2.8"/><path d="M4.5 12c0 1.6 3.4 2.8 7.5 2.8s7.5-1.2 7.5-2.8"/><path d="M4.5 17c0 1.6 3.4 2.8 7.5 2.8s7.5-1.2 7.5-2.8"/>',
  watercolor: '<path d="M12 3.5c3 4 5 6.7 5 9.3a5 5 0 0 1-10 0c0-2.6 2-5.3 5-9.3z"/><path d="M9.8 13.5a2.4 2.4 0 0 0 2.2 2.4"/>',
  nebula: '<circle cx="8" cy="9" r="1.3"/><circle cx="15.5" cy="7" r="1"/><circle cx="12.5" cy="12.5" r="1.8"/><circle cx="17" cy="15" r="1.2"/><circle cx="7.5" cy="16" r="1"/><circle cx="12" cy="19" r=".8"/>',
  gradient: '<rect x="3.5" y="5.5" width="17" height="13" rx="2"/><path d="M8 5.5v13M11.5 5.5v13" /><path d="M14.5 5.5v13" stroke-dasharray="1.6 1.6"/><path d="M17.5 5.5v13" stroke-dasharray=".6 2.4"/>',
  marquee: '<rect x="3" y="8" width="18" height="8" rx="2"/><path d="M6.5 12h2.5M11 12h2.5M15.5 12h2"/>',
  sequential: '<circle cx="5.5" cy="12" r="1.3"/><circle cx="12" cy="12" r="2.1"/><circle cx="18.5" cy="12" r="3"/>',
  visor: '<rect x="3" y="10" width="18" height="4" rx="2"/><path d="M6 6.5L3.5 9M18 6.5l2.5 2.5M6 17.5L3.5 15M18 17.5l2.5-2.5"/>',
  arc: '<path d="M5 16a8 8 0 0 1 14 0"/><path d="M5 16a8 8 0 0 1 4.5-6.6" stroke-width="2.6"/><circle cx="5" cy="16" r="1.4"/><circle cx="19" cy="16" r="1.4"/>',
  'cpu-temperature': '<rect x="6.5" y="6.5" width="11" height="11" rx="1.5"/><rect x="9.5" y="9.5" width="5" height="5" rx=".6"/><path d="M9.5 3.5v3M14.5 3.5v3M9.5 17.5v3M14.5 17.5v3M3.5 9.5h3M3.5 14.5h3M17.5 9.5h3M17.5 14.5h3"/>',
  'gpu-temperature': '<rect x="3" y="7" width="18" height="10" rx="1.5"/><circle cx="9" cy="12" r="2.8"/><path d="M15 10h3M15 14h3M6 17v2.5M9 17v2.5"/>',
  'liquid-temperature': '<path d="M12 3.5c3 4 5 6.7 5 9.3a5 5 0 0 1-10 0c0-2.6 2-5.3 5-9.3z"/><path d="M12 10.5v4.5"/><circle cx="12" cy="15.6" r="1" fill="currentColor" stroke="none"/>',
  'probe-temperature': '<path d="M10 14.2V5.5a2 2 0 0 1 4 0v8.7a4 4 0 1 1-4 0z"/><path d="M12 9v6.5"/>',
  led: '<path d="M8.5 13.5a5 5 0 1 1 7 0c-.8.8-1.3 1.6-1.3 2.5h-4.4c0-.9-.5-1.7-1.3-2.5z"/><path d="M10 19h4M10.6 21h2.8"/>',
  tlk: '<rect x="5" y="7.5" width="14" height="11" rx="2"/><path d="M9 14h6"/><path d="M12 2.8v2.4M7.6 4.2l1.1 1.6M16.4 4.2l-1.1 1.6"/>',
  tlr: '<rect x="8.5" y="9.5" width="7" height="6" rx="1.4"/><path d="M5.6 7.2a8 8 0 0 0 0 10.6M18.4 7.2a8 8 0 0 1 0 10.6"/><path d="M3 5a11.5 11.5 0 0 0 0 15M21 5a11.5 11.5 0 0 1 0 15"/>',
  fallback: '<path d="M12 4l1.6 4.4L18 10l-4.4 1.6L12 16l-1.6-4.4L6 10l4.4-1.6z"/><path d="M18 15.5l.7 1.8 1.8.7-1.8.7-.7 1.8-.7-1.8-1.8-.7 1.8-.7z"/>'
};
P.gradient = P.gradient.replace(' />', '/>');

export function fxIcon(id, name = id) {
  let key = P[id] ? id : String(name || '').toLowerCase().replace(/[^a-z]/g, '').replace('typelightingkey', 'tlk').replace(/typelightingripple|typelightingrip/, 'tlr');
  if (!P[key]) key = 'fallback';
  return `<svg class="fxi" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${P[key]}</svg>`;
}
export const FX_ICON_IDS = Object.keys(P).filter((k) => k !== 'fallback');
