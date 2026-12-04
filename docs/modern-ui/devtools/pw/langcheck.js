const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
// Language check: every page of one device per category in each UI language (devserver with fakes, :27015).
// Reports horizontal overflow, clipped labels, untranslated keys shown as text, page errors.
// node langcheck.js [lang,lang,...] [width,width,...]
const { chromium } = require('playwright-core');
const ORIGIN = (process.env.LC_BASE || 'http://127.0.0.1:27015').replace(/\/$/, '');   // a dev server with DEVFAKES=1, never the installed service
const BASE = ORIGIN + '/ui/';
const LANGS = (process.argv[2] || 'de_DE,fr,pt_BR,hr,ru,se_SV,es,it,nl,pl,tr,cs,uk,zh_CN,ja,ko').split(',');
const WIDTHS = (process.argv[3] || '1100,1440').split(',').map(Number);
const DEVICES = [...(process.env.HUB_SERIAL ? [REAL_HUB] : []), ...(process.env.K100_SERIAL ? [REAL_K100, 'i2c8'] : []), 'test-lsh', 'sabre-test', 'omega-test', 'omega-rx', 'capture-test', 'test-psu', 'test-xc7', 'test-lt100', 'test-cduo', 'test-k100airw',
  'kb-k70max', 'm-m75w', 'm-scimitarrgbelite', 'm-nightsabrew', 'm-darkstarw', 'p5-hs80maxw', 'p5-scufenvisionprow', 'p5-mm700', 'p5-st100', 'p5-nexus', 'p5-xeneonedge'];

async function check(p) {
  return p.evaluate(() => {
    const out = []; const vw = document.documentElement.clientWidth;
    if (document.documentElement.scrollWidth > vw + 1) out.push('horizontal scroll');
    // shapes inside a drawing count by their svg: the svg cuts off what lies outside its view (the line-art masks are larger)
    const cut = (el) => { let top = el.ownerSVGElement; while (top?.ownerSVGElement) top = top.ownerSVGElement; return top && getComputedStyle(top).overflow !== 'visible'; };
    document.querySelectorAll('#main *, #nav *, #nav-tools *').forEach((el) => {
      if (cut(el)) return;
      const r = el.getBoundingClientRect();
      if (r.width && r.right > vw + 1 && getComputedStyle(el).position !== 'fixed' && !el.closest('.kb-host')) out.push('overflow: ' + (el.className || el.tagName) + ' "' + el.textContent.trim().slice(0, 25) + '"');
    });
    document.querySelectorAll('#main .name, #main .lbl, #main h1, #main h2, #main h3, #main button, #main .mt-label, #main label, #main .tab, #nav .sub-item, #nav .nav-item, #nav-tools .item, #nav-tools .sub-item').forEach((el) => {
      const cs = getComputedStyle(el);
      if (el.scrollWidth > el.clientWidth + 2 && cs.overflow !== 'visible' && cs.textOverflow !== 'ellipsis' && !el.closest('.kb-host')) out.push('clipped: ' + el.textContent.trim().slice(0, 40));
    });
    // raw i18n keys on screen (lowercase.dotted-key)
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const s = walker.currentNode.textContent.trim();
      if (/^[a-z][a-zA-Z0-9]*\.[a-z0-9][a-z0-9.\-]*$/.test(s) && !/\.(json|js|png|gif|jpg)$/.test(s)) out.push('raw key: ' + s);
    }
    for (const el of document.querySelectorAll('[placeholder],[title],[aria-label]')) {
      for (const a of ['placeholder', 'title', 'aria-label']) { const v = el.getAttribute(a); if (v && /^[a-z][a-zA-Z0-9]*\.[a-z0-9][a-z0-9.\-]*$/.test(v)) out.push('raw key attr: ' + v); }
    }
    return [...new Set(out)].slice(0, 8);
  });
}

async function runLang(b, code) {
  const lines = [];
  for (const w of WIDTHS) {
    const p = await b.newPage({ viewport: { width: w, height: 1000 } });
    p.on('pageerror', (e) => lines.push(`${code} ${w} [pageerror] ${e.message}`));
    await p.route('**/api/dashboard', async (route) => {
      const r = await route.fetch(); const j = await r.json(); j.dashboard.languageCode = code;
      await route.fulfill({ response: r, json: j });
    });
    let at = ''; p.on('crash', () => console.log('[crash]', code, w, at));
    const visit = async (name, hash) => { at = name;
      await p.goto(BASE + hash, { waitUntil: 'load' }); await p.waitForTimeout(1300);
      const issues = await check(p);
      if (issues.length) lines.push(`${code} ${w} ${name}: ${issues.join(' | ')}`);
    };
    await visit('overview', '');
    await visit('cluster', '#/cluster');
    for (const sec of ['ui', 'light', 'input', 'audio', 'access', 'data', 'devices', 'about']) await visit(`settings/${sec}`, `#/settings/${sec}`);
    for (const s of DEVICES) {
      await p.goto(BASE + '#/d/' + s, { waitUntil: 'load' });
      await p.waitForSelector(`#nav .sub-item[data-dev="${s}"]`, { timeout: 8000 }).catch(() => {});
      const secs = await p.$$eval(`#nav .sub-item[data-dev="${s}"]`, (x) => x.map((e) => e.dataset.sec));
      if (!secs.length) lines.push(`${code} ${w} ${s}: no sections`);
      for (const sec of secs) await visit(`${s}/${sec}`, `#/d/${s}/${sec}`);
    }
    await p.close();
  }
  return lines;
}

(async () => {
  if (/:27003\b/.test(ORIGIN)) throw new Error('never the installed service');
  await fetch(ORIGIN + '/__reset', { method: 'POST' });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const queue = [...LANGS]; const all = [];
  await Promise.all([0, 1, 2, 3].map(async () => { while (queue.length) { const c = queue.shift(); const l = await runLang(b, c); all.push(...l); console.log(`${c}: ${l.length} issue lines`); } }));
  console.log(all.sort().join('\n') || 'NO ISSUES');
  await b.close();
})();
