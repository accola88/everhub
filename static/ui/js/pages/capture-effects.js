// Keep these frames in sync with animationColor in the GC553G2 driver.
export const rainbowEffects = new Set(['rainbow', 'rainbow-breath', 'rainbow-comet', 'rainbow-flash', 'rainbow-wave']);
const spatialEffects = new Set([...rainbowEffects, 'comet', 'dancing-flash', 'wave', 'glowing-yoyo', 'starry-night']);
export const isSpatialEffect = (effect) => spatialEffects.has(effect);

const pulse = (phase) => (1 + Math.cos(2 * Math.PI * phase)) / 2;
const tail = (distance, length) => distance < 0 ? 0 : Math.max(0, 1 - distance / length);
const rainbow = (hue) => {
  const h = (hue - Math.floor(hue)) * 6;
  return [5, 3, 1].map((offset) => {
    const k = (h + offset) % 6;
    return Math.round(255 * (1 - Math.max(0, Math.min(k, 4 - k, 1))));
  });
};

export function captureEffectColor(effect, base, phase, x) {
  let color = base, level = 1;
  switch (effect) {
    case 'breathing': level = pulse(phase); break;
    case 'blinking': level = phase < .5 ? 1 : 0; break;
    case 'cycle': {
      const step = Math.floor(phase * 3), mix = phase * 3 - step;
      color = base.map((_, i) => Math.round(base[(i + step) % 3] * (1 - mix) + base[(i + step + 1) % 3] * mix));
      break;
    }
    case 'rainbow': color = rainbow(x + phase); break;
    case 'rainbow-breath': color = rainbow(x); level = pulse(phase); break;
    case 'comet':
    case 'rainbow-comet': {
      const distance = phase * 1.35 - x;
      level = tail(distance, .35);
      if (effect === 'rainbow-comet') color = rainbow(distance / .35 + phase);
      break;
    }
    case 'dancing-flash': level = tail(Math.abs(x - pulse(phase)), .27) * (.25 + .75 * pulse(phase)); break;
    case 'rainbow-flash': color = rainbow(x + phase); level = phase < .28 ? 1 : 0; break;
    case 'wave': level = .12 + .88 * pulse(x - phase) ** 3; break;
    case 'glowing-yoyo': level = tail(Math.abs(x - pulse(phase)), .44); break;
    case 'starry-night': level = pulse(phase + x * 3.71) ** 7; break;
    case 'flashing': level = phase < .18 ? 1 : 0; break;
    case 'rainbow-wave': color = rainbow(x - phase); level = .35 + .65 * pulse(x - phase); break;
  }
  return color.map((channel) => Math.round(channel * level));
}
