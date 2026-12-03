import { drawingName, drawingSvg } from './device-art.js';
import { scimitarKey } from './mouse-views.js';

const MAIN_BUTTONS = {
  'left button': ['taste-links', 'taste-links-seitlich'],
  'right button': ['taste-rechts'],
  'middle button': ['taste-rad', 'taste-rad-seitlich']
};

// IDs refer to the button outlines in the supplied SVGs. Each face belongs to its own view.
const MODELS = {
  'dark-core': {
    views: ['135 45 745 1050', '954 375 968 418'],
    controls: {
      'dpi +': ['daumentaste-oben-vorne'], 'dpi -': ['daumentaste-oben-hinten'],
      'profile button': ['taste-profil'], 'forward button': ['daumentaste-vorne'], 'back button': ['daumentaste-hinten']
    }
  },
  nightsabre: {
    views: ['242 58 542 1031', '918 381 972 360'],
    controls: {
      'scroll left': ['taste-rad-links'], 'scroll right': ['taste-rad-rechts'],
      'dpi +': ['taste-dpi-hoch'], 'dpi -': ['taste-dpi-runter'],
      'profile up': ['taste-profil-hoch'], 'profile down': ['taste-profil-runter'],
      forward: ['taste-vor'], back: ['taste-zurueck']
    },
    legends: { 'scroll left': '‹', 'scroll right': '›' }
  },
  scimitar: {
    views: ['183 65 704 1048', '950 381 1015 444'],
    controls: { 'dpi button': ['taste-dpi'], 'profile switch': ['taste-profil'] }
  }
};

export async function mouseButtons(dev, assignments) {
  const name = drawingName(dev), model = MODELS[name];
  if (!model || (name === 'dark-core' && !/^darkcorergbpro/i.test(dev.template || ''))) return null;
  const svg = await drawingSvg(name);
  if (!svg) return null;
  const wirelessScimitar = name === 'scimitar' && /^scimitarelitew(?:se)?\.html$/i.test(dev.template || '');
  const buttons = Object.fromEntries(Object.entries(assignments).flatMap(([key, assignment]) => {
    const label = (assignment.name || '').trim().toLowerCase();
    const number = name === 'scimitar' ? Number(/^side button (\d+)$/.exec(label)?.[1]) : 0;
    if (number >= 1 && number <= 12) {
      const { id } = scimitarKey(number);
      return [[key, { shapes: [{ part: `#seitentaste-${id} > path:first-child` }], legend: number }]];
    }
    // The wireless Scimitar's profile switch is on the underside, outside these two views.
    if (wirelessScimitar && label === 'profile switch') return [];
    const ids = model.controls[label] || MAIN_BUTTONS[label];
    return ids ? [[key, { shapes: ids.map((part) => ({ part: `#${part}` })), legend: model.legends?.[label] }]] : [];
  }));
  return { name, views: model.views, svg, buttons };
}
