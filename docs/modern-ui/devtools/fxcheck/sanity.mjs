// API edge cases, value ranges with the default Math.random, statistics of the random effects, speed.
import fs from 'node:fs';
const { createEngine, SUPPORTED, brightnessValue } = await import('./fxengine.mjs');
const defaults = JSON.parse(fs.readFileSync(new URL('../../../../database/rgb.json', import.meta.url), 'utf8')).profiles;
const ok = (c, m) => { console.log((c ? 'PASS ' : 'FAIL ') + m); if (!c) process.exitCode = 1; };

// 1. unknown / per-LED / hardware-only ids -> null
for (const id of ['keyboard', 'led', 'custom', 'tlk', 'tlr', 'rainbowwave', 'colorwave', 'stand', 'nope', undefined])
  ok(createEngine({ id, n: 10, profile: defaults.wave || {} }) === null, `createEngine(${id}) -> null`);
ok(createEngine({ id: 'wave', n: 10, profile: undefined }) === null, 'missing profile -> null');
ok(createEngine({ id: 'off', n: 3 }).frame(0).every((p) => p.join() === '0,0,0'), "'off' without profile -> black");
ok(createEngine({ id: 'wave', n: 0, profile: defaults.wave }).frame(100).length === 0, 'n=0 -> []');
console.log('SUPPORTED:', SUPPORTED.join(' '));

// 2. all supported ids with Math.random: integer 0..255, right length, no exceptions, odd inputs
let bad = 0, frames = 0;
for (const id of SUPPORTED) {
  for (const n of [1, 12, 34, 166]) for (const db of [null, 0, 0.3, 1]) {
    const e = createEngine({ id, n, profile: defaults[id] || {}, deviceBrightness: db, isAIO: n > 30, hasLCD: n > 30 });
    for (const t of [0, 1, 20, 999.9, 5000, 123456, 3.6e6, -50, 1e9]) {
      const f = e.frame(t, t % 2 ? undefined : { cpu: NaN, gpu: 1e9, liquid: -5, probe: 'x' });
      frames++;
      if (f.length !== n || f.some((p) => p.length !== 3 || p.some((v) => !Number.isInteger(v) || v < 0 || v > 255))) { bad++; console.log('  bad frame', id, n, db, t); }
    }
  }
}
ok(bad === 0, `value range/shape over ${frames} odd-input frames`);

// 3. statistics of the effects that draw random numbers (default Math.random)
const mean = (a) => a.reduce((x, y) => x + y, 0) / a.length;
{ // flickering: P(black LED) = 1 / (n * int(speed))
  const n = 40, speed = 2, p = { ...defaults.flickering, speed, start: { red: 255, green: 255, blue: 255, brightness: 1 }, end: { red: 255, green: 255, blue: 255, brightness: 1 } };
  const e = createEngine({ id: 'flickering', n, profile: p, deviceBrightness: 1 });
  let black = 0, total = 0;
  for (let t = 0; t < 20000; t++) for (const px of e.frame(t * 20)) { total++; if (px[0] + px[1] + px[2] === 0) black++; }
  const got = black / total, want = 1 / (n * speed);
  ok(Math.abs(got - want) < 0.1 * want, `flickering black fraction ${got.toFixed(5)} vs 1/(n*int(speed)) = ${want.toFixed(5)}`);
}
{ // storm: P(end colour) = 0.001
  const e = createEngine({ id: 'storm', n: 100, profile: { ...defaults.storm, start: { red: 10, green: 10, blue: 10, brightness: 1 }, end: { red: 250, green: 250, blue: 250, brightness: 1 } } });
  let hits = 0, total = 0;
  for (let t = 0; t < 20000; t++) for (const px of e.frame(t * 20)) { total++; if (px[0] === 250) hits++; }
  ok(Math.abs(hits / total - 0.001) < 0.0001, `storm end-colour fraction ${(hits / total).toFixed(5)} vs 0.001`);
}
{ // nebula: P(spark) = 0.001; a spark is a bright pixel (v = brightness) while the base layer has v <= 0.6*0.9
  const e = createEngine({ id: 'nebula', n: 100, profile: defaults.nebula, deviceBrightness: 1 });
  let sparks = 0, total = 0;
  for (let t = 0; t < 20000; t++) for (const px of e.frame(t * 20 % 1000)) { total++; if (Math.max(...px) > 0.6 * 0.9 * 255 + 1) sparks++; }
  ok(Math.abs(sparks / total - 0.001) < 0.0003, `nebula spark fraction ${(sparks / total).toFixed(5)} vs 0.001`);
}
{ // random colour pair (profile without colours): uniform channels, new pair per engine
  const vals = [];
  for (let i = 0; i < 4000; i++) {
    const e = createEngine({ id: 'static', n: 1, profile: { ...defaults.static, start: {}, end: {} }, deviceBrightness: 1 });
    vals.push(...e.frame(0)[0]);
  }
  const m = mean(vals);
  ok(Math.abs(m - 127.5) < 5 && Math.min(...vals) < 5 && Math.max(...vals) > 250, `random start colour uniform over 0..255 (mean ${m.toFixed(1)})`);
}
{ // colorwarp: colour continuity across a cycle boundary (new start colour == previous end colour)
  const e = createEngine({ id: 'colorwarp', n: 1, profile: { ...defaults.colorwarp, speed: 1 }, deviceBrightness: 1 });
  const before = e.frame(999.9)[0], after = e.frame(1000)[0], after2 = e.frame(1020)[0];
  const jump = Math.max(...before.map((v, i) => Math.abs(v - after[i])));
  const step = Math.max(...after.map((v, i) => Math.abs(v - after2[i])));
  ok(jump <= 3 && step <= 12, `colorwarp has no jump at the cycle boundary (jump ${jump}, step ${step})`);
}
{ // rotarystack: fills up, then restarts from an empty strip
  const p = { ...defaults.rotarystack, speed: 1, start: { red: 255, green: 0, blue: 0, brightness: 1 }, end: { red: 0, green: 0, blue: 255, brightness: 1 } };
  const e = createEngine({ id: 'rotarystack', n: 6, profile: p, deviceBrightness: 1 });
  const lit = (f) => f.filter((px) => px.some(Boolean)).length;
  const seq = [];
  for (let t = 0; t <= 9000; t += 250) seq.push(lit(e.frame(t)));
  ok(seq.includes(6) && seq[seq.length - 1] < 6 && Math.max(...seq) === 6, `rotarystack fills and restarts: lit LEDs ${seq.join(',')}`);
}
ok(brightnessValue(1) === 0.3 && brightnessValue(2) === 0.6 && brightnessValue(3) === 1 && brightnessValue(4) === 0, 'brightnessValue() mirrors GetBrightnessValue');

// 4. speed: 166 LEDs, 60 fps budget is 16 ms
for (const id of ['rain', 'arc', 'nebula', 'rainbow', 'wave']) {
  const e = createEngine({ id, n: 166, profile: { ...defaults[id], start: { red: 200, green: 30, blue: 90, brightness: 1 }, end: { red: 20, green: 220, blue: 140, brightness: 1 } }, deviceBrightness: 1 });
  const t0 = process.hrtime.bigint();
  for (let i = 0; i < 2000; i++) e.frame(i * 16);
  console.log(`  ${id.padEnd(8)} ${(Number(process.hrtime.bigint() - t0) / 2000 / 1e6).toFixed(3)} ms/frame (n=166)`);
}
