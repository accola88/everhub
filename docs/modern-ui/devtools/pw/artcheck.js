// Check of every device drawing against a dev server with DEVFAKES=1 (never the installed service).
//   NODE_PATH=<dir with playwright-core> node artcheck.js [BASE] [OUT.json]      BASE default http://127.0.0.1:27019
// env: WORKERS=4, VIEWS=compact,studio, ONLY=<regex on the serial>
// Only placeholder devices of GET /__fakes are opened. The kbtest-<model>[-<lang>] fakes are copies of the K100: the
// browser gives each the template of its own model and the layout of its language, so every keyboard layout is checked on
// its own drawing (their colours come from kb-k70pro, they have no profile of their own).
// Every page of every device, in both views:
//   keyboard drawing: keys without a drawn place (drawn), keys of the top zone without a place (top), LED sides the drawing
//     has no bar for (leds); every key and LED bar must be hit at its centre
//   mouse buttons: the point deepest inside each button shape must hit the button, and most of the 11 x 11 px around it
//   light zones (mice, headsets, stand, tower, pads, memory): every zone of the page's zone list has a shape in the
//     drawing, every shape has a size and can be hit somewhere
//   script errors and console errors of the page
const { chromium } = require('playwright-core');
const fs = require('fs');

const BASE = (process.argv[2] || 'http://127.0.0.1:27019').replace(/\/$/, '');
const OUT = process.argv[3];
const WORKERS = +(process.env.WORKERS || 4);
const VIEWS = (process.env.VIEWS || 'compact,studio').split(',');
const ONLY = process.env.ONLY ? new RegExp(process.env.ONLY) : null;
if (/:27003$/.test(BASE)) { console.error('refusing the installed service (27003)'); process.exit(2); }

const model = (n) => n.split('-')[0].toLowerCase();
const lang = (n) => (n.includes('-') ? n.split('-')[1].toUpperCase() : 'US');

// runs in the page: what the drawings of #main show
const CHECK = () => {
  const out = { kinds: [], problems: [], info: {} };
  const vis = (r) => r.width > 0.5 && r.height > 0.5;
  const inView = (x, y) => x >= 0 && y >= 0 && x < innerWidth && y < innerHeight;
  const name = (el) => el.getAttribute('aria-label') || el.querySelector('title')?.textContent || el.dataset.key || el.dataset.zone || el.dataset.mkey || el.dataset.led || '?';
  // screen points spread over a box; true when one of them hits `el` (as found by `find` from the element under the point)
  const hitSomewhere = (root, el, r, find, n = 14) => {
    let hits = 0;
    for (let i = 1; i < n; i++) for (let j = 1; j < n; j++) {
      const x = r.x + (r.width * i) / n, y = r.y + (r.height * j) / n;
      if (inView(x, y) && find(root.elementFromPoint(x, y)) === el) hits++;
    }
    return hits;
  };
  const centreHit = (root, el, box, find) => {
    let r = box(); if (!vis(r)) return 'no size';
    if (!inView(r.x + r.width / 2, r.y + r.height / 2)) { el.scrollIntoView({ block: 'center', inline: 'center' }); r = box(); }
    const got = find(root.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
    return got === el ? '' : `hits ${got ? name(got) : 'nothing'}`;
  };

  // keyboards (drawing in a shadow root)
  for (const host of [...document.querySelectorAll('#main *')].filter((e) => e.shadowRoot?.querySelector('svg.art'))) {
    const root = host.shadowRoot, svg = root.querySelector('svg.art');
    const fit = JSON.parse(svg.dataset.fit || '{}');
    const keys = [...svg.querySelectorAll('g.k')].filter((k) => !k.closest('.na'));
    const leds = [...svg.querySelectorAll('rect.led[data-key]')];
    const bad = [];
    for (const k of keys) {
      const why = centreHit(root, k, () => (k.querySelector('rect.hit') || k.querySelector('.o') || k).getBoundingClientRect(), (e) => e?.closest('g.k'));   // a cap split into zones: each zone's own hit area
      if (why) bad.push(`${name(k)} ${why}`);
    }
    for (const l of leds) {
      const why = centreHit(root, l, () => l.getBoundingClientRect(), (e) => (e?.matches?.('rect.led') ? e : null));
      if (why) bad.push(`LED ${l.dataset.key} ${why}`);
    }
    out.kinds.push('keyboard');
    out.info.keyboard = { art: svg.getAttribute('aria-label'), keys: keys.length, leds: leds.length, inactive: svg.querySelectorAll('.na').length };
    if (fit.drawn?.length) out.problems.push(`keys without a drawn place: ${fit.drawn.join(', ')}`);
    if (fit.top?.length) out.problems.push(`top zone without a place: ${fit.top.join(', ')}`);
    if (fit.leds?.length) out.problems.push(`LED sides without a bar: ${fit.leds.join(', ')}`);
    if (bad.length) out.problems.push(`keys not hit at their centre: ${bad.join('; ')}`);
  }

  // mouse buttons (key assignment drawings)
  for (const svg of document.querySelectorAll('#main .ms-stage svg')) {
    const parts = [...svg.querySelectorAll('.ms-part[data-mkey]')];
    if (!parts.length) continue;
    const byKey = {};
    for (const el of parts) {
      const shapes = el instanceof SVGGeometryElement ? [el] : [...el.querySelectorAll('path,rect,circle,ellipse,polygon')];
      for (const g of shapes) {
        const bb = g.getBBox(), m = g.getScreenCTM(); if (!m || !bb.width || !bb.height) continue;
        let best = null; const N = 20;
        for (let i = 1; i < N; i++) for (let j = 1; j < N; j++) {
          const pt = svg.createSVGPoint(); pt.x = bb.x + (bb.width * i) / N; pt.y = bb.y + (bb.height * j) / N;
          if (!g.isPointInFill(pt)) continue;
          let d = Infinity; const q = svg.createSVGPoint();
          for (let a = 0; a < 8; a++) { let r = 1; for (; r < 120; r += 2) { q.x = pt.x + r * Math.cos(a * Math.PI / 4); q.y = pt.y + r * Math.sin(a * Math.PI / 4); if (!g.isPointInFill(q)) break; } d = Math.min(d, r); }
          if (!best || d > best.d) best = { x: pt.x, y: pt.y, d };
        }
        if (!best) continue;
        const sp = svg.createSVGPoint(); sp.x = best.x; sp.y = best.y; let sc = sp.matrixTransform(m);
        if (!inView(sc.x, sc.y)) { el.scrollIntoView({ block: 'center' }); sc = sp.matrixTransform(g.getScreenCTM()); }
        const key = el.dataset.mkey, k = byKey[key] || (byKey[key] = { key, el, ok: false, near: 0, hit: [] });
        const hit = document.elementFromPoint(sc.x, sc.y)?.closest('[data-mkey]');
        if (hit?.dataset.mkey === key) k.ok = true; else k.hit.push(hit?.dataset.mkey ?? 'nothing');
        let n = 0; for (let dx = -5; dx <= 5; dx++) for (let dy = -5; dy <= 5; dy++) if (document.elementFromPoint(sc.x + dx, sc.y + dy)?.closest('[data-mkey]')?.dataset.mkey === key) n++;
        k.near = Math.max(k.near, n);
      }
    }
    const labels = Object.fromEntries([...document.querySelectorAll('.ms-lab')].map((l) => [l.dataset.mkey, l.querySelector('.ms-lab-n')?.textContent]));
    const list = Object.values(byKey);
    out.kinds.push('mouse buttons');
    out.info.mouse = { buttons: list.length };
    const bad = list.filter((k) => !k.ok || k.near < 60).map((k) => `${labels[k.key] || k.key}${k.ok ? '' : ' hits ' + k.hit.join('/')} (${k.near}/121 around)`);
    const shapeless = parts.filter((el) => !byKey[el.dataset.mkey]).map((el) => labels[el.dataset.mkey] || el.dataset.mkey);
    if (bad.length) out.problems.push(`buttons hard to hit: ${bad.join('; ')}`);
    if (shapeless.length) out.problems.push(`buttons without a shape: ${[...new Set(shapeless)].join(', ')}`);
  }

  // light zones and LEDs drawn in #main (mice, headsets, stand, tower, pads, memory, ...)
  const zones = [...document.querySelectorAll('#main svg [data-zone], #main svg [data-led]')].filter((z) => !z.closest('.ms-stage svg .ms-part'));
  if (zones.length) {
    const bad = [];
    for (const z of zones) {
      const r = z.getBoundingClientRect();
      if (r.width <= 0.5 && r.height <= 0.5) { bad.push(`${name(z)} has no size`); continue; }   // a straight line strip has one side 0
      // only zones one can pick in the drawing must be hit (LEDs shown on a key page or a tower picked in its field are not)
      const cs = getComputedStyle(z);
      if (z.getAttribute('role') !== 'button' && cs.cursor !== 'pointer') continue;
      if (!inView(r.x + r.width / 2, r.y + r.height / 2)) z.scrollIntoView({ block: 'center' });
      const sel = z.dataset.zone !== undefined ? '[data-zone]' : '[data-led]';
      const find = (e) => e?.closest(sel);
      if (hitSomewhere(document, z, z.getBoundingClientRect(), find)) continue;
      // thin shapes in a wide box (a microphone tip in two views, a band hit by its stroke): points along and inside the shapes
      let hit = false;
      for (const g of z.querySelectorAll('path, rect, circle, ellipse, polygon, line, text')) {
        if (getComputedStyle(g).pointerEvents === 'none') continue;
        if (g instanceof SVGTextElement) {   // an undrawn logo shown as its letter
          const t = g.getBoundingClientRect();
          if (inView(t.x + t.width / 2, t.y + t.height / 2) && find(document.elementFromPoint(t.x + t.width / 2, t.y + t.height / 2)) === z) { hit = true; break; }
          continue;
        }
        if (!(g instanceof SVGGeometryElement)) continue;
        const m = g.getScreenCTM(); if (!m) continue;
        const len = g.getTotalLength(), pts = [];
        for (let i = 0; i < 80; i++) pts.push(g.getPointAtLength((len * i) / 80));
        const bb = g.getBBox(), svg = g.ownerSVGElement;
        for (let i = 1; i < 16; i++) for (let j = 1; j < 16; j++) {
          const pt = svg.createSVGPoint(); pt.x = bb.x + (bb.width * i) / 16; pt.y = bb.y + (bb.height * j) / 16;
          if (g.isPointInFill(pt)) pts.push(pt);
        }
        for (const p of pts) {
          const q = svg.createSVGPoint(); q.x = p.x; q.y = p.y; const s = q.matrixTransform(m);
          if (inView(s.x, s.y) && find(document.elementFromPoint(s.x, s.y)) === z) { hit = true; break; }
        }
        if (hit) break;
      }
      if (!hit) bad.push(`${name(z)} cannot be hit`);
    }
    out.kinds.push('light zones');
    out.info.zones = zones.length;
    if (bad.length) out.problems.push(`light zones: ${bad.join('; ')}`);
  }
  // a logo shown as its letter is picked within 9 px around the letter (the letter alone is a few pixels on some drawings)
  const letters = [];
  for (const tx of document.querySelectorAll('#main svg text.al-text, #main svg text.msa-logo')) {
    const z = tx.closest('[data-zone]');
    if (!z || (z.getAttribute('role') !== 'button' && getComputedStyle(z).cursor !== 'pointer')) continue;
    tx.scrollIntoView({ block: 'center' });
    const r = tx.getBoundingClientRect(), cx = r.x + r.width / 2, cy = r.y + r.height / 2;
    const miss = [[-9, 0], [9, 0], [0, -9], [0, 9]].filter(([dx, dy]) => document.elementFromPoint(cx + dx, cy + dy)?.closest('[data-zone]') !== z);
    if (miss.length) letters.push(`${name(z)} (${miss.length} of 4 points 9 px around the letter miss)`);
  }
  if (letters.length) out.problems.push(`letter logos hard to hit: ${letters.join('; ')}`);
  const drawn = new Set([...document.querySelectorAll('#main svg [data-zone], #main svg [data-art-zone]')].map((z) => z.dataset.zone ?? z.dataset.artZone));
  // the zone lists of the pages, and the zone menu of the mouse lighting card
  const listed = [...document.querySelectorAll('#main .lrow[data-zone]')].map((r) => [r.dataset.zone, r.textContent.trim().split(/\s{2,}|\n/)[0]])
    .concat([...document.querySelectorAll('#main [data-mzone] option')].map((o) => [o.value, o.textContent.trim()]));
  if (listed.length && drawn.size) {
    const missing = listed.filter(([key]) => !drawn.has(key)).map(([key, name]) => `${key} "${name}"`);
    if (missing.length) out.problems.push(`zones of the list without a place in the drawing: ${missing.join(', ')}`);
  }
  // a lit preview without zones of its own (LCD heads, hubs, memory, ...): only that it is there
  const preview = document.querySelectorAll('#main [data-art-zone], #main .art-light').length;
  if (preview && !out.kinds.includes('light zones')) { out.kinds.push('lit drawing'); out.info.lit = preview; }
  return out;
};

const waitDrawn = (page) => page.evaluate(() => new Promise((res) => {
  const main = document.querySelector('#main'); let last = performance.now();
  const mo = new MutationObserver(() => { last = performance.now(); }); mo.observe(main, { childList: true, subtree: true, attributes: true });
  const end = performance.now() + 5000;
  const tick = () => { const now = performance.now(); if ((now - last > 400 && main.children.length) || now > end) { mo.disconnect(); res(); } else setTimeout(tick, 60); };
  setTimeout(tick, 150);
}));

(async () => {
  const fakes = new Set((await (await fetch(`${BASE}/__fakes`)).json()).serials);
  const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', args: ['--no-sandbox'] });
  const setup = async (state) => {
    const ctx = await browser.newContext({ viewport: { width: 1920, height: 1200 } });
    await ctx.route('**/api/ui/layout', async (route) => {
      const r = await route.fetch(); const j = await r.json(); (j.data ||= {}).viewStyle = state.view; route.fulfill({ response: r, json: j });
    });
    await ctx.route('**/api/color/kbtest-*', async (route) => route.fulfill({ response: await route.fetch({ url: `${BASE}/api/color/kb-k70pro` }) }));
    await ctx.route(/\/api\/devices\/kbtest-[^/?]+\/?$/, async (route) => {
      const r = await route.fetch(); const j = await r.json();
      const n = j.device.serial.slice(7);
      j.device.Template = model(n) + '.html';
      if (j.device.DeviceProfile) j.device.DeviceProfile.Layout = lang(n);
      route.fulfill({ response: r, json: j });
    });
    await ctx.route('**/api/ui/devices', async (route) => {
      const r = await route.fetch(); const j = await r.json();
      (j.data || []).forEach((e) => { if (String(e.serial).startsWith('kbtest-')) e.template = model(e.serial.slice(7)) + '.html'; });
      route.fulfill({ response: r, json: j });
    });
    const page = await ctx.newPage();
    state.errors = [];
    page.on('pageerror', (e) => state.errors.push(e.message));
    page.on('console', (m) => { if (m.type() === 'error' && !/404|EventSource's response has a MIME type/.test(m.text())) state.errors.push(m.text()); });
    return { ctx, page };
  };
  const load = async (page) => {
    await page.goto(`${BASE}/ui/#/`, { waitUntil: 'load' });
    await page.waitForFunction(() => document.querySelectorAll('#nav [data-dev]').length > 0, null, { timeout: 60000 });
    await page.waitForTimeout(800);
  };

  // the pages: every section of every placeholder device in the navigation
  const first = { view: 'compact' }; const { ctx: c0, page: p0 } = await setup(first); await load(p0);
  const pairs = (await p0.evaluate(() => [...document.querySelectorAll('#nav .sub-item[data-dev][data-sec]')].map((b) => [b.dataset.dev, b.dataset.sec])))
    .filter(([s]) => fakes.has(s) && (!ONLY || ONLY.test(s)));
  await c0.close();
  const jobs = VIEWS.flatMap((view) => pairs.map(([serial, sec]) => ({ view, serial, sec })));
  const results = [];
  let done = 0;
  const worker = async (w) => {
    const mine = jobs.filter((_, i) => i % WORKERS === w);
    for (const view of VIEWS) {
      const list = mine.filter((j) => j.view === view); if (!list.length) continue;
      const state = { view }; const { ctx, page } = await setup(state); await load(page);
      for (const job of list) {
        state.errors = [];
        try {
          await page.evaluate((h) => { location.hash = h; }, `#/d/${encodeURIComponent(job.serial)}/${job.sec}`);
          await waitDrawn(page);
          const r = await page.evaluate(CHECK);
          results.push({ ...job, ...r, errors: [...new Set(state.errors)] });
        } catch (e) {
          results.push({ ...job, kinds: [], problems: [`check failed: ${e.message.split('\n')[0]}`], errors: [...new Set(state.errors)] });
        }
        if (++done % 50 === 0) process.stdout.write(`${done}/${jobs.length} `);
      }
      await ctx.close();
    }
  };
  await Promise.all([...Array(WORKERS).keys()].map(worker));
  await browser.close();
  console.log();

  results.sort((a, b) => (a.serial + a.sec + a.view).localeCompare(b.serial + b.sec + b.view));
  if (OUT) fs.writeFileSync(OUT, JSON.stringify(results, null, 1));
  const kinds = {}; results.forEach((r) => r.kinds.forEach((k) => { kinds[k] = (kinds[k] || 0) + 1; }));
  console.log(`${results.length} pages (${pairs.length} sections x ${VIEWS.length} views); with a drawing: ${Object.entries(kinds).map(([k, v]) => `${k} ${v}`).join(', ')}`);
  const bad = results.filter((r) => r.problems.length || r.errors.length);
  console.log(`pages with problems: ${bad.length}`);
  for (const r of bad) {
    console.log(`  ${r.serial}/${r.sec} [${r.view}]`);
    r.problems.forEach((p) => console.log(`    - ${p}`));
    r.errors.forEach((e) => console.log(`    ! ${e}`));
  }
})().catch((e) => { console.error(e); process.exit(1); });
