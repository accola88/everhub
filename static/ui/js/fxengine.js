// Browser port of the OpenLinkHub software RGB effects (src/rgb/*.go), used for the live preview.
//
// The port is deliberately literal: every effect keeps the arithmetic, the order of operations and the
// float -> byte truncation of its Go original, so the preview shows what the hardware receives. The
// device-side setup of src/devices/k100 (speed clamp, "custom colour" rule, random colours, brightness
// override) and src/devices/lsh (isAIO + hasLCD masking, temperature probes) is mirrored in createEngine().
//
//   const fx = createEngine({ id: 'wave', n: 34, profile, deviceBrightness: 0.6 });
//   const leds = fx.frame(performance.now() - t0, { cpu: 52, gpu: 61 });   // [[r, g, b], ...] 0..255
//
// Notes
//  - frame() returns the values the Go code puts into r.Raw (before SetColorInverted swaps the byte order).
//  - deviceBrightness is the device-level brightness as a factor 0..1 (GetBrightnessValue / GetBrightnessValueFloat,
//    see brightnessValue() below) or null when the device has no override. A null override uses the profile's
//    own `brightness`, which is 0 (= black) for profiles that do not define one, exactly like the backend.
//  - Effects that use random numbers (colour pool, flickering, storm, nebula, ...) take them from `rng`
//    (default Math.random), so the preview can only match the hardware statistically for those.
//  - Per-LED / custom modes ('keyboard', 'led', 'custom', ...) and the wireless hardware effects ('tlk', 'tlr',
//    'rainbowwave', 'colorwave') are not software effects; createEngine() returns null for them.

/* ---- Go numeric semantics -------------------------------------------------------------- */

// Go's float64 -> uint8 / byte conversion as compiled for amd64: truncate towards zero to int32 and keep the
// low 8 bits. Values out of range wrap (300 -> 44, -3 -> 253); NaN, Inf and anything beyond int32 give 0.
const u8 = (v) => {
  if (!Number.isFinite(v)) return 0;
  v = Math.trunc(v);
  return v >= 2147483648 || v < -2147483648 ? 0 : v & 255;
};
const clamp = (v, lo, hi) => (v < lo ? lo : v > hi ? hi : v);          // common.FClamp
const goRound = (v) => (v < 0 ? -Math.round(-v) : Math.round(v));       // math.Round: half away from zero
const lerp = (a, b, t) => a + (b - a) * t;
const wrap01 = (x) => { x %= 1; return x < 0 ? x + 1 : x; };

// time.Since(start) is an integer nanosecond Duration: Milliseconds() truncates, Seconds() is
// whole seconds + remaining nanoseconds / 1e9. `restart` mirrors `*startTime = time.Now()`.
function makeClock(elapsedMs) {
  const ns = Math.round(Math.max(0, elapsedMs) * 1e6);
  const whole = Math.floor(ns / 1e9);
  return { ms: Math.floor(ns / 1e6), sec: whole + (ns - whole * 1e9) / 1e9, restart: false };
}

/* ---- colours (field names of rgb.Color / the JSON profiles) ------------------------------ */

const mkColor = (c) => ({
  red: +(c && c.red) || 0, green: +(c && c.green) || 0, blue: +(c && c.blue) || 0,
  brightness: +(c && c.brightness) || 0, position: +(c && c.position) || 0, temperature: +(c && c.temperature) || 0
});
const isZeroColor = (c) => !c.red && !c.green && !c.blue && !c.brightness && !c.position && !c.temperature;
const sameColor = (a, b) => a.red === b.red && a.green === b.green && a.blue === b.blue &&
  a.brightness === b.brightness && a.position === b.position && a.temperature === b.temperature;   // Go struct ==

// ModifyBrightness: scales the channels by the (0..1 clamped) brightness and truncates to bytes
function modifyBrightness(c) {
  const b = c.brightness > 1 ? 1 : c.brightness < 0 ? 0 : c.brightness;
  return { red: u8(c.red * b), green: u8(c.green * b), blue: u8(c.blue * b) };
}
const shade = (red, green, blue, brightness) => {
  const m = modifyBrightness({ red, green, blue, brightness });
  return [m.red, m.green, m.blue];
};

// interpolateColor: float lerp, then brightness
function interpolateColor(c1, c2, t, bts) {
  return modifyBrightness({
    red: lerp(c1.red, c2.red, t), green: lerp(c1.green, c2.green, t), blue: lerp(c1.blue, c2.blue, t), brightness: bts
  });
}
// interpolateColors: byte-truncated mix (also extrapolates, and wraps, for t outside 0..1), then brightness
function interpolateColors(c1, c2, t, bts) {
  return modifyBrightness({
    red: u8(c1.red * (1 - t) + c2.red * t), green: u8(c1.green * (1 - t) + c2.green * t),
    blue: u8(c1.blue * (1 - t) + c2.blue * t), brightness: bts
  });
}
// interpolateColorsWithBrightness (gradient): each colour is pre-multiplied with its own brightness
function interpolateColorsWithBrightness(c1, c2, t) {
  const bts = c1.brightness * (1 - t) + c2.brightness * t;
  return modifyBrightness({
    red: (c1.red * c1.brightness) * (1 - t) + (c2.red * c2.brightness) * t,
    green: (c1.green * c1.brightness) * (1 - t) + (c2.green * c2.brightness) * t,
    blue: (c1.blue * c1.brightness) * (1 - t) + (c2.blue * c2.brightness) * t,
    brightness: bts
  });
}
// interpolate (rainbow): channels 0..1 -> ints 0..255
function interpolate(r1, g1, b1, r2, g2, b2, f) {
  return [Math.trunc((r1 + f * (r2 - r1)) * 255), Math.trunc((g1 + f * (g2 - g1)) * 255), Math.trunc((b1 + f * (b2 - b1)) * 255)];
}
// lerpColor (arc): rounded ints, t clamped to 0..1
function lerpColor(c1, c2, t) {
  t = t < 0 ? 0 : t > 1 ? 1 : t;
  return [goRound(lerp(c1.red, c2.red, t)), goRound(lerp(c1.green, c2.green, t)), goRound(lerp(c1.blue, c2.blue, t))];
}

// wrapDistance / arcMask: circular distance and the smooth cosine window of the arc effect
function wrapDistance(a, b) {
  const d = Math.abs(a - b);
  return d > 0.5 ? 1 - d : d;
}
function arcMask(position, center, width) {
  const d = wrapDistance(position, center);
  if (d >= width) return 0;
  return 0.5 * (1 + Math.cos(Math.PI * (d / width)));
}
// random01: the stateless hash used by the rain effect
function random01(...values) {
  let sum = 0;
  values.forEach((v, i) => { sum += Math.sin(v * 12.9898 + i * 78.233) * 43758.5453; });
  return Math.abs(sum % 1);
}

// HSV -> RGB as written in watercolor.go (HSBToRGB) and nebula.go (hsvToRGB); channels truncated to int
function hsvToRGB(h, s, v) {
  h %= 360;
  const c = v * s;
  const x = c * (1 - Math.abs(((h / 60) % 2) - 1));
  const m = v - c;
  let r = 0, g = 0, b = 0;
  if (h >= 0 && h < 60) [r, g, b] = [c, x, 0];
  else if (h >= 60 && h < 120) [r, g, b] = [x, c, 0];
  else if (h >= 120 && h < 180) [r, g, b] = [0, c, x];
  else if (h >= 180 && h < 240) [r, g, b] = [0, x, c];
  else if (h >= 240 && h < 300) [r, g, b] = [x, 0, c];
  else if (h >= 300 && h < 360) [r, g, b] = [c, 0, x];
  return [Math.trunc((r + m) * 255), Math.trunc((g + m) * 255), Math.trunc((b + m) * 255)];
}

// HsvToRgb (rotator.go) packs 0xRRGGBB into a uint32 and the rotator then does byte(...) on it, which keeps only
// the blue byte. This returns exactly that byte. Its `x` term is wrong for even hue sectors (it can go negative),
// and the resulting wrap-around is part of what the hardware shows.
function hsvLowByte(hue, saturation, value) {
  const h = hue % 360;
  const s = saturation / 255;
  const v = value / 255;
  const c = v * s;
  const x = c * (1 - Math.abs(h / 60 - Math.trunc(h / 60) * 2));
  const m = v - c;
  const b = h < 60 ? 0 : h < 120 ? 0 : h < 180 ? x : h < 240 ? c : h < 300 ? c : x;
  return Math.trunc((b + m) * 255) & 255;
}

/* ---- random numbers ------------------------------------------------------------------------ */

// GenerateRandomColor: random 0..255 channels, brightness-modified. The result carries brightness 0 like Go's.
const randomColor = (rng, bts) => {
  const red = Math.floor(rng() * 256), green = Math.floor(rng() * 256), blue = Math.floor(rng() * 256);
  return { ...modifyBrightness({ red, green, blue, brightness: bts }), brightness: 0, position: 0, temperature: 0 };
};

// Seeded stream for GenerateRandomColorSeeded (sequential effect). Go uses math/rand with the seed, whose
// generator is not reproduced here: colours are deterministic per cycle but are not the hardware's colours.
function mulberry32(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6D2B79F5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
const seededRandomColor = (seed, bts) => {
  const gen = mulberry32(seed);
  const red = Math.floor(gen() * 256), green = Math.floor(gen() * 256), blue = Math.floor(gen() * 256);
  return modifyBrightness({ red, green, blue, brightness: bts });
};

/* ---- brightness helpers (rgb.GetBrightnessValue / GetBrightnessValueFloat) ----------------- */

// k100-style brightness mode 1..3 -> factor (0 for anything else)
export function brightnessValue(mode) {
  return mode === 1 ? 0.3 : mode === 2 ? 0.6 : mode === 3 ? 1 : 0;
}
// slider 0..100 -> factor
export const brightnessValueFloat = (value) => value / 100;

/* ---- effects --------------------------------------------------------------------------------
   Every effect is run(r, clock, st, temps) -> [[r, g, b], ...] with r.n entries.
   r  : the ActiveRGB equivalent { n, speed, brightness, start, middle, end, isAIO, hasLCD }
   st : state that survives between frames (the d.activeRgb / lastCycle data of the devices) */

const fill = (n, fn) => Array.from({ length: n }, (_, i) => fn(i));
const solid = (n, c) => fill(n, () => [c[0], c[1], c[2]]);

// rainbow.go
function rainbowColor(position) {
  position %= 1;
  if (position < 0.2) return interpolate(1, 0, 0, 1, 1, 0, position / 0.2);
  if (position < 0.4) return interpolate(1, 1, 0, 0, 1, 0, (position - 0.2) / 0.2);
  if (position < 0.6) return interpolate(0, 1, 0, 0, 1, 1, (position - 0.4) / 0.2);
  if (position < 0.8) return interpolate(0, 1, 1, 0, 0, 1, (position - 0.6) / 0.2);
  return interpolate(0, 0, 1, 1, 0, 0, (position - 0.8) / 0.2);
}

// pastelrainbow.go
const PASTEL = [
  [244, 253, 255], [255, 218, 247], [255, 140, 230], [254, 96, 219], [255, 17, 206],
  [254, 28, 206], [255, 106, 225], [255, 184, 241], [255, 230, 248], [255, 255, 203],
  [255, 255, 155], [255, 255, 80], [255, 255, 33], [216, 250, 52], [161, 244, 119],
  [105, 237, 185], [14, 208, 250], [37, 210, 255], [114, 227, 255], [159, 235, 253]
];
function pastelRainbowColor(position) {
  position -= Math.floor(position);
  const pos = position * PASTEL.length;
  const idx = Math.trunc(pos);
  const frac = pos - idx;
  const c1 = PASTEL[idx];
  const c2 = PASTEL[idx + 1 === PASTEL.length ? 0 : idx + 1];
  return [Math.trunc(c1[0] + (c2[0] - c1[0]) * frac), Math.trunc(c1[1] + (c2[1] - c1[1]) * frac), Math.trunc(c1[2] + (c2[2] - c1[2]) * frac)];
}

// Rainbow / PastelRainbow: palette position follows the LED index
const flowEffect = (colorAt) => (r, clock) => {
  const speedFactor = r.speed > 0 ? 4 / r.speed : 4;
  const elapsed = clock.sec * speedFactor;
  return fill(r.n, (i) => {
    const [R, G, B] = colorAt((i / r.n + elapsed / 4) % 1);
    return shade(R, G, B, r.brightness);
  });
};
// SpiralRainbow / PastelSpiralRainbow: palette position follows i * density / n
const spiralEffect = (colorAt, base, density) => (r, clock) => {
  const speedFactor = r.speed > 0 ? base / r.speed : base;
  const elapsed = clock.sec * speedFactor;
  return fill(r.n, (i) => {
    const [R, G, B] = colorAt((elapsed / 4 + (i * density) / r.n) % 1);
    return shade(R, G, B, r.brightness);
  });
};

// watercolor.go
function watercolor(r, clock) {
  const elapsed = clock.sec / r.speed;
  return fill(r.n, (i) => {
    const position = (i / r.n + elapsed * 4) % 1;
    const [R, G, B] = hsvToRGB((position % 1) * 360, 0.4, 1);
    return shade(R, G, B, r.brightness);
  });
}

// wave.go
function wave(r, clock) {
  const progress = clock.ms / (r.speed * 100);
  return fill(r.n, (i) => {
    const wavePos = (progress + i) / r.speed;
    const intensity = 0.5 * (1 + Math.sin(2 * Math.PI * wavePos));
    const m = interpolateColor(r.start, r.end, intensity, r.brightness);
    return [u8(m.red * intensity), u8(m.green * intensity), u8(m.blue * intensity)];
  });
}

// colorpulse.go
function colorpulse(r, clock) {
  const progress = (clock.ms / (r.speed * 1000)) % 1;
  const c = interpolateColors(r.start, r.end, progress, r.brightness);
  return solid(r.n, [u8(c.red), u8(c.green), u8(c.blue)]);
}

// colorshift.go (the phase is derived from the cycle count, so it needs no state)
function colorshift(r, clock) {
  const total = clock.ms / (r.speed * 1000);
  const progress = total % 1;
  const forward = Math.trunc(total) % 2 === 0;
  const c = forward
    ? interpolateColor(r.start, r.end, progress, r.brightness)
    : interpolateColor(r.end, r.start, progress, r.brightness);
  return solid(r.n, [u8(c.red), u8(c.green), u8(c.blue)]);
}

// colorwarp.go: each cycle fades from the previous random colour to a new one
function colorwarp(r, clock, st) {
  const total = clock.ms / (r.speed * 1000);
  const progress = total % 1;
  const cycle = Math.trunc(total);
  const lc = st.lastCycle;
  if (!lc.start) lc.start = randomColor(st.rng, r.brightness);
  if (!lc.end) lc.end = randomColor(st.rng, r.brightness);
  if (cycle !== lc.cycle) {
    lc.cycle = cycle;
    lc.start = lc.end;
    lc.end = randomColor(st.rng, r.brightness);
  }
  const c = interpolateColor(lc.start, lc.end, progress, r.brightness);
  return solid(r.n, [u8(c.red), u8(c.green), u8(c.blue)]);
}

// circle.go (Circle and CircleShift are identical)
function circle(r, clock) {
  const progress = (clock.ms / (r.speed * 1000)) % 1;
  const fadeFactor = 6;
  return fill(r.n, (j) => {
    const pos = j / r.n;
    let distance = Math.abs(progress - pos);
    if (distance > 0.5) distance = 1 - distance;
    let fade = Math.cos(distance * Math.PI * fadeFactor);
    if (fade < 0) fade = 0;
    const c = interpolateColors(r.start, r.end, pos, r.brightness);
    return [u8(c.red * fade), u8(c.green * fade), u8(c.blue * fade)];
  });
}

// flickering.go. rand.Intn(0) panics in Go (speed < 1): such a profile cannot run on the hardware, we show no flicker.
function flickering(r, clock, st) {
  const bound = r.n * Math.trunc(r.speed);
  return fill(r.n, (j) => {
    const c = interpolateColors(r.start, r.end, j / r.n, r.brightness);
    if (bound > 0 && Math.floor(st.rng() * bound) === 1) return [0, 0, 0];
    return [u8(c.red), u8(c.green), u8(c.blue)];
  });
}

// storm.go: note that it uses the brightness of the start colour, not the profile brightness
function storm(r, clock, st) {
  return fill(r.n, () => {
    const c = st.rng() < 0.001 ? r.end : r.start;
    const m = modifyBrightness({ red: c.red, green: c.green, blue: c.blue, brightness: r.start.brightness });
    return [m.red, m.green, m.blue];
  });
}

// static.go
function staticColor(r) {
  const m = modifyBrightness(r.start);
  return solid(r.n, [u8(m.red), u8(m.green), u8(m.blue)]);
}

// spinner.go: a single lit LED; the colour index is divided by 40 whatever the LED count is
function spinner(r, clock) {
  const progress = (clock.ms / (r.speed * 1000)) % 1;
  const active = Math.trunc(progress * r.n);
  return fill(r.n, (j) => {
    if (j !== active) return [0, 0, 0];
    const c = interpolateColors(r.start, r.end, active / 40, r.brightness);
    return [u8(c.red), u8(c.green), u8(c.blue)];
  });
}

// rotator.go
function rotator(r, clock) {
  const hue = clock.ms / r.speed / 2;
  return fill(r.n, (j) => {
    const h = Math.trunc(hue) + j * 5;
    return shade(
      hsvLowByte(h, 255, Math.trunc(r.start.red)), hsvLowByte(h, 255, Math.trunc(r.start.green)),
      hsvLowByte(h, 255, Math.trunc(r.start.blue)), r.brightness
    );
  });
}

// rotarystack.go: fills the strip one LED per cycle, restarts the clock once it is full
function rotarystack(r, clock) {
  const cycle = r.speed * 1000;
  const progress = (clock.ms / cycle) % 1;
  const trailCount = Math.min(Math.trunc(clock.ms / cycle), r.n);
  let rotorPos = Math.trunc(progress * (r.n - trailCount));
  if (rotorPos >= r.n - trailCount) rotorPos = r.n - trailCount - 1;
  const rotor = interpolateColors(r.start, r.start, 0, r.brightness);
  const trail = interpolateColors(r.end, r.end, 0, r.brightness);
  const out = fill(r.n, (i) => {
    if (i >= r.n - trailCount) return [u8(trail.red), u8(trail.green), u8(trail.blue)];
    if (i <= rotorPos) return [u8(rotor.red), u8(rotor.green), u8(rotor.blue)];
    return [0, 0, 0];
  });
  if (trailCount >= r.n) clock.restart = true;
  return out;
}

// nebula.go: slow space gradient with rare random sparks
function interstellarPalette(t) {
  if (t < 0.45) return [lerp(220, 300, t / 0.45), 0.9, 0.4 + 0.5 * t];
  if (t < 0.75) return [lerp(300, 180, (t - 0.45) / 0.3), 0.9, 0.6];
  return [lerp(180, 220, (t - 0.75) / 0.25), 0.9, 0.5];
}
function nebula(r, clock, st) {
  const progress = (clock.ms / (r.speed * 5000)) % 1;
  const out = fill(r.n, (i) => {
    const t = (Math.sin(((i / r.n + progress) * Math.PI) * 2) + 1) * 0.5;
    const [h, s, v] = interstellarPalette(t);
    return hsvToRGB(h, s, v * r.brightness * 0.6).map(u8);
  });
  for (let i = 0; i < r.n; i++) {
    if (st.rng() < 0.001) out[i] = hsvToRGB(st.rng() * 360, 0.8, 1 * r.brightness).map(u8);
  }
  return out;
}

// marquee.go: 2 lit / 2 dark LEDs chasing, colour ping-pongs between start and end
function marquee(r, clock) {
  const progress = (clock.ms / (r.speed * 1000)) % 1;
  const blockSize = 2, patternSize = 4;
  const offset = Math.trunc(progress * patternSize);
  const shift = progress < 0.5 ? progress * 2 : (1 - progress) * 2;
  const base = interpolateColors(r.start, r.end, shift, r.brightness);
  return fill(r.n, (i) => ((i + offset) % patternSize < blockSize ? [u8(base.red), u8(base.green), u8(base.blue)] : [0, 0, 0]));
}

// sequential.go: sweeps the current colour over the previous one. Identical start and end colour = random mode.
function sequential(r, clock) {
  if (r.n <= 0) return [];
  const random = sameColor(r.start, r.end);
  const cycleDuration = r.speed * 1000 > 0 ? r.speed * 1000 : 1000;
  const totalCycles = Math.trunc(clock.ms / cycleDuration);
  const progress = (clock.ms / cycleDuration) % 1;
  let step = Math.trunc(progress * r.n);
  if (step >= r.n) step = r.n - 1;

  let current, prev;
  if (random) {
    const c = seededRandomColor(totalCycles, r.brightness);
    current = [c.red, c.green, c.blue];
    if (totalCycles > 0) {
      const p = seededRandomColor(totalCycles - 1, r.brightness);
      prev = [p.red, p.green, p.blue];
    } else {
      prev = [0, 0, 0];
    }
  } else {
    const start = [r.start.red, r.start.green, r.start.blue];
    const end = [r.end.red, r.end.green, r.end.blue];
    [current, prev] = totalCycles % 2 === 0 ? [start, end] : [end, start];
  }
  return fill(r.n, (i) => {
    const c = i <= step ? current : (totalCycles > 0 || !random ? prev : [0, 0, 0]);
    return [u8(c[0]), u8(c[1]), u8(c[2])];
  });
}

// arc.go: two moving arcs (outer ring of 24 and the rest) with either a rainbow or a start/end colour sweep
function arcRainbow(travelPos, elapsed, hueOffset) {
  const h = wrap01(elapsed / 40 + hueOffset + travelPos * 0.3);
  const s = 0.92, v = 1;
  const i = Math.trunc(h * 6);
  const f = h * 6 - i;
  const p = v * (1 - s), q = v * (1 - s * f), t = v * (1 - s * (1 - f));
  let rr, gg, bb;
  switch (i % 6) {
    case 0: [rr, gg, bb] = [v, t, p]; break;
    case 1: [rr, gg, bb] = [q, v, p]; break;
    case 2: [rr, gg, bb] = [p, v, t]; break;
    case 3: [rr, gg, bb] = [p, q, v]; break;
    case 4: [rr, gg, bb] = [t, p, v]; break;
    default: [rr, gg, bb] = [v, p, q];
  }
  return [goRound(rr * 255), goRound(gg * 255), goRound(bb * 255)];
}
function arcGradient(start, end, position, elapsed, phaseOffset) {
  const t = 0.5 + 0.5 * Math.sin((2 * Math.PI * elapsed) / 40 + 2 * Math.PI * (position + phaseOffset));
  return lerpColor(start, end, t);
}
function arc(r, clock) {
  const speedFactor = r.speed > 0 ? 10 / r.speed : 10;
  const elapsedTime = clock.sec * speedFactor;
  const random = r.start.red === r.end.red && r.start.green === r.end.green && r.start.blue === r.end.blue;

  let outerCount = r.n, innerCount = 0;
  if (r.n >= 16) {
    outerCount = 24;
    innerCount = r.n - outerCount;
  }
  const outerCenter = (elapsedTime / 10) % 1;
  const innerCenter = (0.18 + elapsedTime / 10) % 1;
  const outerWidth = 0.23, innerWidth = 0.36, ambientFloor = 0.02, pulse = 1;

  return fill(r.n, (i) => {
    let mask = 0, hueOffset = 0, phaseOffset = 0, position = i / r.n;
    if (i < outerCount) {
      const outerPos = i / outerCount;
      mask = arcMask(outerPos, outerCenter, outerWidth);
      position = outerPos;
    } else if (innerCount > 0) {
      const innerPos = (i - outerCount) / innerCount;
      mask = arcMask(innerPos, innerCenter, innerWidth);
      hueOffset = 0.38;
      phaseOffset = 0.18;
      position = innerPos;
    }
    let intensity = ambientFloor + mask * pulse;
    if (intensity > 1) intensity = 1;
    const [rr, gg, bb] = random
      ? arcRainbow(position, elapsedTime, hueOffset)
      : arcGradient(r.start, r.end, position, elapsedTime, phaseOffset);
    return shade(rr * intensity, gg * intensity, bb * intensity, r.brightness);
  });
}

// rain.go: random drops from a hash of (time slot, LED). Identical start and end colour = random drop colours.
function randomRainColor(slot, channel) {
  let h = random01(slot, channel, 1);
  const s = 0.85 + 0.15 * random01(slot, channel, 2);
  const v = 0.9 + 0.1 * random01(slot, channel, 3);
  h = wrap01(h);
  const i = Math.trunc(h * 6);
  const f = h * 6 - i;
  const p = v * (1 - s), q = v * (1 - f * s), t = v * (1 - (1 - f) * s);
  switch (i % 6) {
    case 0: return [v * 255, t * 255, p * 255];
    case 1: return [q * 255, v * 255, p * 255];
    case 2: return [p * 255, v * 255, t * 255];
    case 3: return [p * 255, q * 255, v * 255];
    case 4: return [t * 255, p * 255, v * 255];
    default: return [v * 255, p * 255, q * 255];
  }
}
function rain(r, clock) {
  const elapsedTime = clock.sec;
  let speed = 1;
  if (r.speed === 1) speed = 0.5;
  else if (r.speed === 2) speed = 0.3;
  else if (r.speed === 3) speed = 0.1;
  const random = sameColor(r.start, r.end);

  const stepDuration = 0.115 / speed;
  const dropDuration = 0.55 / Math.sqrt(speed);
  const spawnChance = clamp(0.18 + (speed - 1) * 0.035, 0, 1);
  const currentSlot = Math.floor(elapsedTime / stepDuration);

  return fill(r.n, (i) => {
    let bestR = 0, bestG = 0, bestB = 0, bestIntensity = 0;
    for (let back = 0; back < 6; back++) {
      const slot = currentSlot - back;
      if (slot < 0) continue;
      const channel = i + 1;
      if (random01(slot, channel, 10) > spawnChance) continue;
      const start = slot * stepDuration + random01(slot, channel, 20) * stepDuration;
      const age = elapsedTime - start;
      if (age < 0 || age > dropDuration) continue;

      const norm = age / dropDuration;
      let intensity = Math.pow(1 - norm, 1.9);
      intensity *= 0.78 + 0.22 * random01(slot, channel, 30);

      let rr, gg, bb;
      if (random) [rr, gg, bb] = randomRainColor(slot, channel);
      else if (norm < 0.5) [rr, gg, bb] = [r.start.red, r.start.green, r.start.blue];
      else [rr, gg, bb] = [r.end.red, r.end.green, r.end.blue];
      rr *= intensity; gg *= intensity; bb *= intensity;
      if (intensity > bestIntensity) {
        bestIntensity = intensity;
        [bestR, bestG, bestB] = [rr, gg, bb];
      }
    }
    return shade(bestR, bestG, bestB, r.brightness);
  });
}

// visor.go: gaussian beam bouncing from end to end (~3 LEDs wide)
function visor(r, clock) {
  const ledsPerSecond = 10 / r.speed;
  const cycleLength = (r.n - 1) * 2;
  const pos = ((clock.ms / 1000) * ledsPerSecond) % cycleLength;
  const barCenter = pos <= r.n - 1 ? pos : cycleLength - pos;
  const base = interpolateColors(r.start, r.end, 0, r.brightness);
  return fill(r.n, (i) => {
    const d = (Math.abs(i - barCenter)) / 3;
    const intensity = Math.exp(-0.5 * (d * d));    // math.Pow(d, 2) is an exact square
    return [u8(base.red * intensity), u8(base.green * intensity), u8(base.blue * intensity)];
  });
}

// gradient.go: whole strip cycles through the profile's gradient stops, `profile.speed` is the loop time in seconds
function gradientEffect(r, clock, st) {
  const stops = st.gradientStops;
  if (stops.length < 2) return solid(r.n, [0, 0, 0]);      // the backend writes nothing for fewer than 2 stops
  const duration = st.gradientSeconds > 0 ? st.gradientSeconds : 5;
  const globalProgress = (clock.sec / duration) % 1;

  let colorA = mkColor(), colorB = mkColor(), segmentProgress = 0;
  for (let i = 0; i < stops.length - 1; i++) {
    if (globalProgress >= stops[i].position && globalProgress < stops[i + 1].position) {
      colorA = stops[i];
      colorB = stops[i + 1];
      segmentProgress = (globalProgress - colorA.position) / (colorB.position - colorA.position);
      break;
    }
  }
  const last = stops[stops.length - 1];
  if (globalProgress >= last.position) {
    colorA = last;
    colorB = stops[0];
    segmentProgress = (globalProgress - colorA.position) / (1 - colorA.position + colorB.position);
  }
  const c = interpolateColorsWithBrightness(colorA, colorB, segmentProgress);
  return solid(r.n, [u8(c.red), u8(c.green), u8(c.blue)]);
}

// temperature.go
function mapTemperatureInRange(temp, minTemp, maxTemp) {
  if (maxTemp === minTemp) return 0.5;
  const clamped = clamp(temp, Math.min(minTemp, maxTemp), Math.max(minTemp, maxTemp));
  return (clamped - minTemp) / (maxTemp - minTemp);
}
// The devices always pass a middle colour (an empty one when the profile has none), so only the three-colour
// branch of interpolateTemperatureColor exists here. The colours are ordered by their own temperature.
function interpolateTemperatureColor(start, middle, end, temp, brightness) {
  let c1 = start, c2 = middle, c3 = end;
  if (c1.temperature > c2.temperature) [c1, c2] = [c2, c1];
  if (c2.temperature > c3.temperature) [c2, c3] = [c3, c2];
  if (c1.temperature > c2.temperature) [c1, c2] = [c2, c1];
  if (temp <= c1.temperature) return interpolateColor(c1, c1, 0, brightness);
  if (temp <= c2.temperature) return interpolateColor(c1, c2, mapTemperatureInRange(temp, c1.temperature, c2.temperature), brightness);
  if (temp <= c3.temperature) return interpolateColor(c2, c3, mapTemperatureInRange(temp, c2.temperature, c3.temperature), brightness);
  return interpolateColor(c3, c3, 0, brightness);
}
// `ts` is the state of Temperature(): the device loops build a fresh ActiveRGB every frame (so nothing is
// smoothed), only lnpro keeps PreviousColor / PreviousTemp between frames (createEngine option smoothTemperature).
function temperature(r, currentTemp, ts) {
  if (ts.tempAlpha === 0) ts.tempAlpha = 0.1;
  if (ts.previousTemp === 0) ts.previousTemp = currentTemp;
  ts.previousTemp = ts.previousTemp + ts.tempAlpha * (currentTemp - ts.previousTemp);
  const target = interpolateTemperatureColor(r.start, r.middle, r.end, ts.previousTemp, r.brightness);
  if (!ts.previousColor) ts.previousColor = { red: target.red, green: target.green, blue: target.blue };
  const prev = ts.previousColor;
  const smoothing = 0.1;
  const smoothed = {
    red: prev.red + smoothing * (target.red - prev.red),
    green: prev.green + smoothing * (target.green - prev.green),
    blue: prev.blue + smoothing * (target.blue - prev.blue)
  };
  ts.previousColor = smoothed;
  return solid(r.n, [u8(smoothed.red), u8(smoothed.green), u8(smoothed.blue)]);
}
const temperatureEffect = (key) => (r, clock, st, temps) =>
  temperature(r, Number(temps[key]) || 0, st.smoothTemperature ? st.temp : { previousTemp: 0, tempAlpha: 0, previousColor: null });

const off = (r) => solid(r.n, [0, 0, 0]);

// id -> effect. `lcd: false` marks effects whose Go code does not blank the AIO LCD ring (LEDs 16-19).
const EFFECTS = {
  off: { run: off },
  static: { run: staticColor },
  rainbow: { run: flowEffect(rainbowColor) },
  pastelrainbow: { run: flowEffect(pastelRainbowColor) },
  spiralrainbow: { run: spiralEffect(rainbowColor, 4, 3) },
  pastelspiralrainbow: { run: spiralEffect(pastelRainbowColor, 2, 5) },
  watercolor: { run: watercolor },
  wave: { run: wave },
  colorpulse: { run: colorpulse },
  colorshift: { run: colorshift },
  colorwarp: { run: colorwarp },
  circle: { run: circle },
  circleshift: { run: circle },
  flickering: { run: flickering },
  storm: { run: storm },
  spinner: { run: spinner },
  rotator: { run: rotator },
  rotarystack: { run: rotarystack, lcd: false },
  nebula: { run: nebula },
  marquee: { run: marquee },
  sequential: { run: sequential, lcd: false },
  arc: { run: arc },
  rain: { run: rain },
  visor: { run: visor },
  gradient: { run: gradientEffect },
  'cpu-temperature': { run: temperatureEffect('cpu') },
  'gpu-temperature': { run: temperatureEffect('gpu') },
  'liquid-temperature': { run: temperatureEffect('liquid') },
  'probe-temperature': { run: temperatureEffect('probe') }
};

export const SUPPORTED = Object.keys(EFFECTS);

/* ---- engine ---------------------------------------------------------------------------------- */

// createEngine({ id, n, profile, deviceBrightness, isAIO, hasLCD, rng, smoothTemperature, probeRange })
//   id                 backend effect id (profile name)
//   n                  number of LEDs the effect runs over (d.LEDChannels / the channel's LedChannels)
//   profile            RGB profile as served by GET /api/color/<serial> (data.profiles[id])
//   deviceBrightness   0..1 or null, see the notes at the top
//   isAIO, hasLCD      lsh.go blanks LEDs 16-19 of an AIO that has an LCD
//   rng                () => [0, 1), replaces Math.random (tests)
//   smoothTemperature  true mimics lnpro, which keeps the temperature smoothing between frames
//   probeRange         { min, max } device-level limits of probe-temperature (d.Devices[k].MinTemp / MaxTemp)
export function createEngine({
  id, n, profile, deviceBrightness = null, isAIO = false, hasLCD = false,
  rng = Math.random, smoothTemperature = false, probeRange = null
}) {
  const effect = EFFECTS[id];
  if (!effect || (!profile && id !== 'off')) return null;
  const p = profile || {};
  n = Math.max(0, Math.trunc(n) || 0);

  // rgbModeSpeed := common.FClamp(profile.Speed, 0.1, 10)
  const speed = clamp(+p.speed || 0, 0.1, 10);

  // The devices create the random colour pair once, when the effect loop starts (GenerateRandomColor(1)).
  const randomStart = randomColor(rng, 1);
  const randomEnd = randomColor(rng, 1);

  // "Custom colours" are used unless the start or end colour of the profile is all zero.
  const profileStart = mkColor(p.start), profileEnd = mkColor(p.end), profileMiddle = mkColor(p.middle);
  const custom = !(isZeroColor(profileStart) || isZeroColor(profileEnd));

  const r = {
    n,
    speed,
    brightness: +p.brightness || 0,
    start: custom ? profileStart : randomStart,
    end: custom ? profileEnd : randomEnd,
    middle: custom ? profileMiddle : mkColor(),
    isAIO: !!isAIO,
    hasLCD: !!hasLCD,
    // rgb.New() also receives these; no effect reads them (kept for parity with the Go struct)
    smoothness: clamp(Math.trunc(+p.smoothness || 0), 1, 100),
    loopSeconds: Math.trunc(speed)
  };

  // Device brightness override: the effect brightness and the brightness of all three colours.
  if (deviceBrightness !== null && deviceBrightness !== undefined) {
    r.brightness = +deviceBrightness;
    r.start.brightness = r.end.brightness = r.middle.brightness = r.brightness;
  }

  if (id === 'probe-temperature') {
    r.start.temperature = +p.minTemp || 0;
    r.end.temperature = +p.maxTemp || 0;
    if (probeRange) {
      if (probeRange.min != null && probeRange.min >= 0) r.start.temperature = +probeRange.min;
      if (probeRange.max != null && probeRange.max > 0) r.end.temperature = +probeRange.max;
    }
  }

  // State that the device keeps between frames
  const gradients = p.gradients && typeof p.gradients === 'object' ? p.gradients : {};
  const count = Object.keys(gradients).length;
  const st = {
    rng,
    lastCycle: { start: null, end: null, cycle: 0 },          // activeRgb.LastCycle[channel] (colorwarp)
    temp: { previousTemp: 0, tempAlpha: 0, previousColor: null },
    smoothTemperature: !!smoothTemperature,
    gradientSeconds: +p.speed || 0,                          // ColorshiftGradient gets the unclamped profile.Speed
    // gradients[0..count-1] sorted by position (a missing index is an empty colour, as with the Go map)
    gradientStops: Array.from({ length: count }, (_, i) => mkColor(gradients[i])).sort((a, b) => a.position - b.position)
  };

  let origin = 0;     // the effect's "startTime" in the caller's clock; rotarystack restarts it

  return {
    id,
    n,
    // elapsedMs: milliseconds since the effect started; temps: { cpu, gpu, liquid, probe } in degrees Celsius
    frame(elapsedMs, temps = {}) {
      const clock = makeClock(elapsedMs - origin);
      const out = effect.run(r, clock, st, temps || {});
      if (clock.restart) origin = elapsedMs;
      if (r.isAIO && r.hasLCD && effect.lcd !== false) {
        for (let i = 16; i < 20 && i < out.length; i++) out[i] = [0, 0, 0];
      }
      return out;
    }
  };
}
