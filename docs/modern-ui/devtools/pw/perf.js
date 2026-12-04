// Performance and resource check of the modern UI against a dev server with DEVFAKES=1 (never the installed service).
//   NODE_PATH=<dir with playwright-core> node perf.js [BASE] [OUT.json]       BASE default http://127.0.0.1:27019
// env: IDLE=6 (seconds each page is watched idle), PER_CAT=4 (devices per category), ROUNDS=3 (navigation rounds for the leak check)
// Only placeholder devices of GET /__fakes are opened (a page of a real device would read it through the installed service).
// Per page: time until the page is drawn, long tasks (> 50 ms) while drawing, while idle: CPU time of the page (script +
// layout + style + paint, in % of one core), requests per minute (by path), animation frames per second, intervals and
// streams that are open. Then the leak check: the same pages again ROUNDS times (hash navigation, one document), after each
// round garbage collection and JS heap / DOM nodes / event listeners / open intervals and streams on the overview.
const { chromium } = require('playwright-core');
const fs = require('fs');

const BASE = (process.argv[2] || 'http://127.0.0.1:27019').replace(/\/$/, '');
const OUT = process.argv[3];
const IDLE = +(process.env.IDLE || 6) * 1000;
const PER_CAT = +(process.env.PER_CAT || 4);
const ROUNDS = +(process.env.ROUNDS || 3);
if (/:27003$/.test(BASE)) { console.error('refusing the installed service (27003)'); process.exit(2); }

// counts what a page leaves running: intervals, timeouts that re-arm, EventSources, animation frames
const INSTRUMENT = `(() => {
  const iv = new Set(), es = new Set();
  let frames = 0;
  const si = window.setInterval, ci = window.clearInterval;
  window.setInterval = function (...a) { const id = si.apply(this, a); iv.add(id); return id; };
  window.clearInterval = function (id) { iv.delete(id); return ci.call(this, id); };
  const ES = window.EventSource;
  if (ES) window.EventSource = class extends ES {
    constructor(...a) { super(...a); es.add(this); const c = this.close.bind(this); this.close = () => { es.delete(this); c(); }; }
  };
  const raf = window.requestAnimationFrame;
  window.requestAnimationFrame = function (cb) { return raf.call(this, (t) => { frames++; cb(t); }); };
  window.__perf = { intervals: () => iv.size, streams: () => [...es].filter((e) => e.readyState !== 2).length,
    frames: () => frames, longTasks: [] };
  try { new PerformanceObserver((l) => window.__perf.longTasks.push(...l.getEntries().map((e) => e.duration))).observe({ type: 'longtask', buffered: true }); } catch {}
})();`;

const getJSON = async (path) => (await fetch(BASE + path)).json();

(async () => {
  const fakes = new Set((await getJSON('/__fakes')).serials);
  const devices = (await getJSON('/api/ui/devices')).data;
  const pick = new Map();
  for (const d of devices) {
    if (!fakes.has(d.serial) || d.serial.startsWith('kbtest-') || d.hidden && d.category !== 'dongle') continue;
    const n = [...pick.values()].filter((x) => x.category === d.category).length;
    const tpl = d.template || d.serial;
    if (n < PER_CAT && ![...pick.values()].some((x) => x.category === d.category && (x.template || x.serial) === tpl)) pick.set(d.serial, d);
  }
  const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', args: ['--enable-precise-memory-info'] });
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await ctx.addInitScript(INSTRUMENT);
  const page = await ctx.newPage();
  const cdp = await ctx.newCDPSession(page);
  await cdp.send('Performance.enable');
  const errors = [];
  page.on('pageerror', (e) => errors.push(`${page.url()} ${e.message}`));
  page.on('console', (m) => { if (m.type() === 'error') errors.push(`${page.url()} ${m.text()}`); });
  let requests = [];
  const bytes = {};
  page.on('request', (r) => requests.push({ t: Date.now(), path: new URL(r.url()).pathname.replace(/\/(?:[A-Za-z0-9-]{8,}|\d+)(?=\/|$)/g, '/:id'), method: r.method() }));
  page.on('response', async (r) => {
    try { const type = r.request().resourceType(); const len = (await r.body()).length; bytes[type] = (bytes[type] || 0) + len; } catch {}
  });
  const metrics = async () => Object.fromEntries((await cdp.send('Performance.getMetrics')).metrics.map((m) => [m.name, m.value]));
  const cpuOf = (a, b) => ['ScriptDuration', 'LayoutDuration', 'RecalcStyleDuration', 'TaskDuration'].reduce((o, k) => ({ ...o, [k]: b[k] - a[k] }), {});

  // first load
  const t0 = Date.now();
  await page.goto(`${BASE}/ui/#/`, { waitUntil: 'load' });
  await page.waitForFunction(() => document.querySelectorAll('#nav [data-dev]').length > 0, null, { timeout: 30000 });
  const firstLoad = { navReadyMs: Date.now() - t0, bytes: { ...bytes } };
  await page.waitForTimeout(1500);
  const pairs = (await page.evaluate(() => [...document.querySelectorAll('#nav .sub-item[data-dev][data-sec]')].map((b) => [b.dataset.dev, b.dataset.sec])))
    .filter(([s]) => pick.has(s));
  const hashes = [...pairs.map(([s, sec]) => `#/d/${encodeURIComponent(s)}/${sec}`), '#/', '#/settings', '#/macros'];

  const goto = async (hash) => {
    await page.evaluate(() => { window.__perf.longTasks.length = 0; });
    const start = Date.now();
    await page.evaluate((h) => { location.hash = h; }, hash);
    // drawn: #main has content and no DOM change for 300 ms (at most 8 s)
    await page.evaluate(() => new Promise((res) => {
      const main = document.querySelector('#main'); let last = performance.now();
      const mo = new MutationObserver(() => { last = performance.now(); }); mo.observe(main, { childList: true, subtree: true, attributes: true });
      const end = performance.now() + 8000;
      const tick = () => { const now = performance.now(); if ((now - last > 300 && main.children.length) || now > end) { mo.disconnect(); res(); } else setTimeout(tick, 50); };
      setTimeout(tick, 100);
    }));
    return Date.now() - start;
  };

  const pages = [];
  for (const hash of hashes) {
    const drawMs = await goto(hash);
    const longTasks = await page.evaluate(() => window.__perf.longTasks.slice());
    const m0 = await metrics(); const f0 = await page.evaluate(() => window.__perf.frames());
    requests = [];
    const w0 = Date.now();
    await page.waitForTimeout(IDLE);
    const secs = (Date.now() - w0) / 1000;
    const m1 = await metrics(); const f1 = await page.evaluate(() => window.__perf.frames());
    const cpu = cpuOf(m0, m1);
    const perMin = {};
    for (const r of requests) perMin[`${r.method} ${r.path}`] = (perMin[`${r.method} ${r.path}`] || 0) + 60 / secs;
    const open = await page.evaluate(() => ({ intervals: window.__perf.intervals(), streams: window.__perf.streams() }));
    pages.push({ hash, drawMs, longTasks: longTasks.length, longTaskMs: Math.round(longTasks.reduce((a, b) => a + b, 0)),
      idleCpuPct: +(100 * cpu.TaskDuration / secs).toFixed(1), idleScriptPct: +(100 * cpu.ScriptDuration / secs).toFixed(1),
      fps: +((f1 - f0) / secs).toFixed(1), requestsPerMin: +Object.values(perMin).reduce((a, b) => a + b, 0).toFixed(1),
      topRequests: Object.entries(perMin).sort((a, b) => b[1] - a[1]).slice(0, 4).map(([k, v]) => `${k} ${v.toFixed(0)}/min`),
      ...open, heapMB: +(m1.JSHeapUsedSize / 2 ** 20).toFixed(1), nodes: m1.Nodes, listeners: m1.JSEventListeners });
    process.stdout.write('.');
  }
  console.log();

  // leak check: the same pages again, garbage collection after each round, measured on the overview
  const rounds = [];
  const settle = async () => {
    await goto('#/'); await page.waitForTimeout(1500);
    await cdp.send('HeapProfiler.enable'); await cdp.send('HeapProfiler.collectGarbage'); await page.waitForTimeout(300);
    const m = await metrics();
    return { heapMB: +(m.JSHeapUsedSize / 2 ** 20).toFixed(1), nodes: m.Nodes, listeners: m.JSEventListeners, documents: m.Documents,
      ...(await page.evaluate(() => ({ intervals: window.__perf.intervals(), streams: window.__perf.streams() }))) };
  };
  rounds.push({ round: 0, ...(await settle()) });
  for (let r = 1; r <= ROUNDS; r++) {
    for (const hash of hashes) { await goto(hash); await page.waitForTimeout(400); }
    rounds.push({ round: r, ...(await settle()) });
    process.stdout.write('r');
  }
  console.log();
  await browser.close();

  const report = { base: BASE, devices: [...pick.keys()], firstLoad, pages, rounds, errors };
  if (OUT) fs.writeFileSync(OUT, JSON.stringify(report, null, 1));
  const kb = (n) => `${(n / 1024).toFixed(0)} KB`;
  console.log(`first load: nav after ${firstLoad.navReadyMs} ms; ` + Object.entries(firstLoad.bytes).map(([k, v]) => `${k} ${kb(v)}`).join(', '));
  console.log(`pages: ${pages.length} of ${pick.size} devices`);
  const top = (key, n = 8) => [...pages].sort((a, b) => b[key] - a[key]).slice(0, n);
  console.log('\nslowest to draw:'); for (const p of top('drawMs')) console.log(`  ${p.drawMs} ms  long tasks ${p.longTasks} (${p.longTaskMs} ms)  ${p.hash}`);
  console.log('\nidle CPU of the page (% of one core):'); for (const p of top('idleCpuPct')) console.log(`  ${p.idleCpuPct} % (script ${p.idleScriptPct} %, ${p.fps} fps)  ${p.hash}`);
  console.log('\nrequests per minute while idle:'); for (const p of top('requestsPerMin')) console.log(`  ${p.requestsPerMin}/min  ${p.hash}  ${p.topRequests.join(' | ')}`);
  console.log('\nmost DOM nodes:'); for (const p of top('nodes', 5)) console.log(`  ${p.nodes} nodes, ${p.listeners} listeners, ${p.heapMB} MB  ${p.hash}`);
  console.log('\nleak check (overview after each round, after GC):');
  for (const r of rounds) console.log(`  round ${r.round}: heap ${r.heapMB} MB, nodes ${r.nodes}, listeners ${r.listeners}, intervals ${r.intervals}, streams ${r.streams}, documents ${r.documents}`);
  console.log(`\nerrors: ${errors.length}`); for (const e of errors.slice(0, 20)) console.log('  ' + e);
})().catch((e) => { console.error(e); process.exit(1); });
