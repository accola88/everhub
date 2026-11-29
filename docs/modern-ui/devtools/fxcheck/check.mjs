// Compares static/ui/js/fxengine.js against the Go effect code (./fxgo, built from ./rgb) for many cases.
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const SRC = process.env.FX_SRC || path.join(HERE, '../../../../static/ui/js/fxengine.js');
const RGB_JSON = path.join(HERE, '../../../../database/rgb.json');
fs.copyFileSync(SRC, path.join(HERE, 'fxengine.mjs'));      // node needs the .mjs extension for a bare file
const { createEngine, SUPPORTED } = await import(path.join(HERE, 'fxengine.mjs'));

const ONLY = process.env.ONLY ? process.env.ONLY.split(',') : null;
const rgbDefaults = JSON.parse(fs.readFileSync(RGB_JSON, 'utf8')).profiles;

// same PRNG as shimrand/shimrand.go
function mulberry32(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6D2B79F5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/* ---- case generation ---- */
const clone = (o) => JSON.parse(JSON.stringify(o));
const C = (red, green, blue, brightness = 1) => ({ red, green, blue, brightness });
const FIXED_START = C(200, 30, 90), FIXED_END = C(20, 220, 140);

const times = [];
for (let i = 0; i <= 50; i++) times.push(i * 40 + (i % 3 === 0 ? 0.337 : 0));
for (let t = 3000; t <= 40000; t += 1500) times.push(t + (t % 3000 === 0 ? 0.5 : 0));
times.push(60000.5, 3599999, 3600000, 3600020, 3600040, 3605000, 86400000, 86400020);
const tempsFor = (ms) => ({
  cpu: 20 + 55 * (0.5 + 0.5 * Math.sin(ms / 7000)), gpu: 30 + 50 * (0.5 + 0.5 * Math.sin(ms / 4300 + 1)),
  liquid: 22 + 20 * (0.5 + 0.5 * Math.sin(ms / 9000 + 2)), probe: 10 + 60 * (0.5 + 0.5 * Math.cos(ms / 5000))
});
const TEMP_IDS = ['cpu-temperature', 'gpu-temperature', 'liquid-temperature', 'probe-temperature'];

function variantsFor(id) {
  const base = clone(rgbDefaults[id] || {});
  const v = [];
  const withColors = (p, s = FIXED_START, e = FIXED_END) => { p.start = { ...p.start, ...clone(s) }; p.end = { ...p.end, ...clone(e) }; return p; };
  const add = (name, profile, extra = {}, ns = [12, 34]) => v.push({ name, profile, deviceBrightness: null, isAIO: false, hasLCD: false, ns, ...extra });

  add('default', clone(base), {}, [1, 12, 20, 34, 166]);
  add('fixed', withColors(clone(base)), { deviceBrightness: 0.6 }, [1, 12, 20, 34, 166]);
  add('speed1', Object.assign(withColors(clone(base)), { speed: 1 }), { deviceBrightness: 1 });
  add('speed2', Object.assign(withColors(clone(base)), { speed: 2 }), { deviceBrightness: 1 });
  add('speed3', Object.assign(withColors(clone(base)), { speed: 3 }), { deviceBrightness: 1 });
  add('speed7.5', Object.assign(withColors(clone(base)), { speed: 7.5 }), { deviceBrightness: 0.3 });
  add('speedMax', Object.assign(withColors(clone(base)), { speed: 25 }), { deviceBrightness: 1 });
  add('speedMin', Object.assign(withColors(clone(base)), { speed: 0.05 }), { deviceBrightness: 1 });
  const noCustom = clone(base); noCustom.start = {}; noCustom.end = {};
  add('nocustom', noCustom, { deviceBrightness: 0.3 });
  add('nocustomNoDev', clone(noCustom), { deviceBrightness: null });
  add('same', Object.assign(withColors(clone(base), C(120, 200, 40), C(120, 200, 40)), {}), { deviceBrightness: 1 });
  add('lcd', withColors(clone(base)), { deviceBrightness: 1, isAIO: true, hasLCD: true }, [34, 166]);
  const profB = withColors(clone(base), C(200, 30, 90, 0.5), C(20, 220, 140, 0.8)); profB.brightness = 0.5;
  add('profileBrightness', profB, { deviceBrightness: null });
  add('db0', withColors(clone(base)), { deviceBrightness: 0 });
  add('db0.45', withColors(clone(base)), { deviceBrightness: 0.45 });

  if (TEMP_IDS.includes(id)) {
    add('smooth', withColors(clone(base)), { deviceBrightness: 1, smooth: true });
    const colored = clone(base);
    colored.start = { ...C(0, 255, 0, 1), temperature: 25 }; colored.middle = { ...C(255, 255, 0, 1), temperature: 45 };
    colored.end = { ...C(255, 0, 0, 1), temperature: 70 };
    add('temp3', colored, { deviceBrightness: 0.8 });
    const reversed = clone(colored); reversed.start.temperature = 70; reversed.end.temperature = 25;
    add('tempReversed', reversed, { deviceBrightness: 1 });
    add('tempEqual', Object.assign(clone(colored), { }), { deviceBrightness: 1, tweak: (p) => { p.start.temperature = p.middle.temperature = p.end.temperature = 40; } });
    if (id === 'probe-temperature') {
      add('probeRange', clone(base), { deviceBrightness: 1, probeRange: { min: 5, max: 80 } });
      add('probeRangeMinOnly', clone(base), { deviceBrightness: 1, probeRange: { min: 12, max: 0 } });
      const probeMid = clone(base); probeMid.middle = { ...C(255, 255, 0, 1), temperature: 35 };
      add('probeMiddle', probeMid, { deviceBrightness: 0.7 });
    }
  }
  if (id === 'gradient') {
    const g = (stops) => Object.fromEntries(stops.map((s, i) => [String(i), { red: s[0], green: s[1], blue: s[2], brightness: s[3], position: s[4] }]));
    const p = clone(base);
    p.gradients = g([[255, 0, 0, 1, 0], [0, 255, 0, 1, 0.33], [0, 0, 255, 0.5, 0.66]]);
    add('grad3', p, { deviceBrightness: 1 });
    const q = clone(base); q.gradients = g([[10, 200, 30, 1, 0.9], [200, 20, 220, 0.8, 0.2], [255, 255, 0, 1, 0.5]]); q.speed = 3;
    add('gradUnsorted', q, { deviceBrightness: null });
    const s = clone(base); s.gradients = g([[10, 200, 30, 1, 0.2], [200, 20, 220, 0.8, 0.8]]); s.speed = 2.5;
    add('gradGap', s, { deviceBrightness: 0.5 });
    const one = clone(base); one.gradients = g([[10, 200, 30, 1, 0]]);
    add('grad1', one, {});
    const none = clone(base); none.gradients = null;
    add('gradNull', none, {});
    const sp0 = clone(base); sp0.speed = 0;
    add('gradSpeed0', sp0, {});
  }
  if (id === 'rain') {
    // identical start/end -> random drop colours; plus unequal colours at the three discrete speeds
    for (const sp of [1, 2, 3, 4]) add('rainSpeed' + sp, withColors(clone(base)), { deviceBrightness: 1, profileTweak: { speed: sp } });
  }
  if (id === 'sequential' || id === 'rotarystack') {
    add('speed0.3', Object.assign(withColors(clone(base)), { speed: 0.3 }), { deviceBrightness: 1 });
    if (id === 'sequential') add('sameLongSeq', withColors(clone(base), C(10, 220, 40), C(10, 220, 40)), { deviceBrightness: 0.5, profileTweak: { speed: 0.5 } }, [12, 34]);
  }
  for (const x of v) {
    if (x.profileTweak) Object.assign(x.profile, x.profileTweak);
    if (x.tweak) x.tweak(x.profile);
  }
  return v;
}

const ids = SUPPORTED.filter((id) => !ONLY || ONLY.includes(id));
const cases = [];
let seed = 1000;
for (const id of ids) {
  for (const v of variantsFor(id)) {
    for (const n of v.ns) {
      cases.push({
        name: `${id}/${v.name}/n${n}`, id, n, profile: v.profile, deviceBrightness: v.deviceBrightness,
        isAIO: v.isAIO, hasLCD: v.hasLCD, times, temps: times.map(tempsFor), seed: seed++,
        smooth: !!v.smooth, probeRange: v.probeRange || null
      });
    }
  }
}
fs.writeFileSync(path.join(HERE, 'cases.json'), JSON.stringify(cases));
console.log(`cases: ${cases.length} (${ids.length} effect ids), frames per case: ${times.length}`);

execFileSync(path.join(HERE, 'fxgo'), [path.join(HERE, 'cases.json'), path.join(HERE, 'out.json')], { stdio: 'inherit' });
const goResults = JSON.parse(fs.readFileSync(path.join(HERE, 'out.json'), 'utf8'));

/* ---- compare ---- */
const stats = new Map();      // id -> {leds, exact, off1, big, panics, cases, maxDiff, worst}
const bad = [];
for (let ci = 0; ci < cases.length; ci++) {
  const c = cases[ci], go = goResults[ci];
  const s = stats.get(c.id) || { cases: 0, leds: 0, exact: 0, off1: 0, big: 0, goPanic: 0, maxDiff: 0, worst: null, badCases: new Set(), range: 0 };
  stats.set(c.id, s);
  s.cases++;
  if (go.panic) { s.goPanic++; s.panicMsg = go.panic; continue; }
  const engine = createEngine({
    id: c.id, n: c.n, profile: c.profile, deviceBrightness: c.deviceBrightness, isAIO: c.isAIO, hasLCD: c.hasLCD,
    rng: mulberry32(c.seed), smoothTemperature: c.smooth, probeRange: c.probeRange
  });
  if (!engine) throw new Error('no engine for ' + c.id);
  for (let fi = 0; fi < c.times.length; fi++) {
    const js = engine.frame(c.times[fi], c.temps[fi]);
    const g = go.frames[fi];
    if (js.length !== c.n) throw new Error(`${c.name}: length ${js.length} != ${c.n}`);
    for (let i = 0; i < c.n; i++) {
      for (let k = 0; k < 3; k++) {
        const val = js[i][k];
        if (!Number.isInteger(val) || val < 0 || val > 255) s.range++;
        const d = Math.abs(val - g[i][k]);
        s.leds++;
        if (d === 0) s.exact++;
        else if (d === 1) s.off1++;
        else s.big++;
        if (d > s.maxDiff) { s.maxDiff = d; s.worst = `${c.name} t=${c.times[fi]} led=${i} ch=${k} js=${val} go=${g[i][k]}`; }
        if (d > 1) { s.badCases.add(c.name); if (bad.length < 12) bad.push(`${c.name} t=${c.times[fi]} led=${i} ch=${k} js=${val} go=${g[i][k]}`); }
      }
    }
  }
}

console.log('\neffect               cases   values  exact%    off-by-1   >1   maxDiff  goPanic  jsOutOfRange');
for (const [id, s] of stats) {
  const pct = s.leds ? (100 * s.exact / s.leds).toFixed(4) : '-';
  console.log(`${id.padEnd(20)} ${String(s.cases).padStart(5)} ${String(s.leds).padStart(8)} ${pct.padStart(8)} ${String(s.off1).padStart(10)} ${String(s.big).padStart(5)} ${String(s.maxDiff).padStart(8)} ${String(s.goPanic).padStart(8)} ${String(s.range).padStart(8)}`);
}
for (const [id, s] of stats) if (s.goPanic) console.log(`  go panic in ${id}: ${s.goPanic} case(s): ${s.panicMsg}`);
for (const [id, s] of stats) if (s.worst && s.maxDiff > 0) console.log(`  worst ${id}: ${s.worst}`);
if (bad.length) { console.log('\nfirst >1 mismatches:'); bad.forEach((b) => console.log('  ' + b)); }
for (const [id, s] of stats) if (s.badCases.size) console.log(`  cases with >1 diffs in ${id}: ${[...s.badCases].slice(0, 12).join(', ')}`);
