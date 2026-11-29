import fs from 'node:fs';
const cases = JSON.parse(fs.readFileSync('cases.json','utf8'));
const out = JSON.parse(fs.readFileSync('out.json','utf8'));
const per = new Map();
cases.forEach((c, i) => {
  const o = out[i]; if (o.panic) return;
  const s = per.get(c.id) || { nz: 0, tot: 0, distinct: new Set(), framesDiffer: 0, frames: 0, maxv: 0 };
  per.set(c.id, s);
  let prev = null;
  for (const f of o.frames) {
    const key = JSON.stringify(f);
    s.frames++; if (prev !== null && prev !== key) s.framesDiffer++; prev = key;
    for (const px of f) for (const v of px) { s.tot++; if (v) s.nz++; s.distinct.add(v); if (v > s.maxv) s.maxv = v; }
  }
});
for (const [id, s] of per) console.log(id.padEnd(20), 'nonzero%', (100*s.nz/s.tot).toFixed(1).padStart(5), 'distinct', String(s.distinct.size).padStart(3), 'max', String(s.maxv).padStart(3), 'frames changing', (100*s.framesDiffer/s.frames).toFixed(0)+'%');
