const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
// K100 line drawing: which layouts match the drawing (every key mapped), which fall back to the generic drawing,
const { pickFx, fxIds, fxNames, curFx } = require('./fxsel');
// and the page on the real K100 (keys clickable, selection, effect preview colours, assignment page).
const { chromium } = require('playwright-core');
const BASE = 'http://127.0.0.1:27015/ui/';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  await fetch('http://127.0.0.1:27015/__reset', { method: 'POST' });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto(BASE, { waitUntil: 'load' }); await p.waitForTimeout(1500);
  // every K100 layout of database/keyboard (fakes kbtest-k100-*) through the skin
  const res = await p.evaluate(async () => {
    const { k100Html } = await import('/static/ui/js/pages/k100skin.js');
    const list = (await (await fetch('/api/ui/devices')).json()).data.filter((d) => /^kbtest-k100/.test(d.serial)).map((d) => d.serial);
    const out = [];
    for (const serial of list) {
      const dev = (await (await fetch('/api/devices/' + serial)).json()).device;
      const dp = dev.DeviceProfile, kb = dp.Keyboards[dp.Profile];
      const map = new Map();
      for (const [rid, row] of Object.entries(kb.row)) for (const [id, k] of Object.entries(row.keys)) map.set(`${rid}:${id}`, { ...k, color: k.color || { red: 1, green: 2, blue: 3 } });
      const html = await k100Html({ uids: [...map.keys()], keyOf: (u) => map.get(u) || {}, selKeys: new Set(), label: (n) => String(n || '').replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`), colors: true });
      const box = document.createElement('div'); box.innerHTML = html || '';   // parsed like the page does (shadow root innerHTML)
      const n = box.querySelectorAll('[data-key]').length;
      out.push({ serial, layout: dp.Layout, drawn: !!html, keys: n, total: map.size });
    }
    return out;
  });
  for (const r of res) console.log(`     ${r.serial} (${r.layout}): ${r.drawn ? `drawing, ${r.keys}/${r.total} elements` : 'generic drawing (layout differs from the drawing)'}`);
  ok(res.some((r) => r.drawn), 'at least one K100 layout uses the drawing');
  ok(res.filter((r) => r.drawn).every((r) => r.keys === r.total), 'every key and LED of a matching layout is drawn');

  // the real K100 page
  await p.goto(BASE + '#/d/' + REAL_K100 + '/light', { waitUntil: 'load' }); await p.waitForTimeout(2500);
  const host = p.locator('[data-kbhost]');
  const info = await p.evaluate(() => {
    const r = document.querySelector('[data-kbhost]').shadowRoot;
    return { svg: !!r.querySelector('svg.k100'), keys: r.querySelectorAll('[data-key]').length, logoSvg: r.innerHTML.toLowerCase().includes('corsair') };
  });
  ok(info.svg && info.keys > 100, `K100 drawn from the line drawing (${info.keys} elements)`);
  ok(!info.logoSvg, 'no brand logo in the drawing');
  // click Q, then shift-click W: both selected
  const sel = () => p.evaluate(() => [...document.querySelector('[data-kbhost]').shadowRoot.querySelectorAll('.sel')].map((e) => e.getAttribute('aria-label')));
  await p.evaluate(() => document.querySelector('[data-kbhost]').shadowRoot.querySelector('[aria-label="Q"]').dispatchEvent(new MouseEvent('click', { bubbles: true })));
  await p.waitForTimeout(600);
  ok((await sel()).includes('Q'), 'click selects Q ' + JSON.stringify(await sel()));
  const q = await p.evaluate(() => { const r = document.querySelector('[data-kbhost]').shadowRoot.querySelector('[aria-label="Q"]').getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; });
  await p.keyboard.down('Shift'); await p.mouse.click(q.x + 40, q.y); await p.keyboard.up('Shift'); await p.waitForTimeout(600);
  ok((await sel()).length >= 2, 'shift-click adds W ' + JSON.stringify(await sel()));
  // effect preview: rainbow changes key colours over time
  await pickFx(p, 'rainbow'); await p.waitForTimeout(1500);
  const c1 = await p.evaluate(() => document.querySelector('[data-kbhost]').shadowRoot.querySelector('[aria-label="Q"]').style.getPropertyValue('--kc'));
  await p.waitForTimeout(700);
  const c2 = await p.evaluate(() => document.querySelector('[data-kbhost]').shadowRoot.querySelector('[aria-label="Q"]').style.getPropertyValue('--kc'));
  ok(c1 && c2 && c1 !== c2, `effect preview colours the drawing (${c1} -> ${c2})`);
  await p.screenshot({ path: `${__dirname}/k100skin-light.png` });
  // assignment page: no colours, labels readable
  await p.goto(BASE + '#/d/' + REAL_K100 + '/keys', { waitUntil: 'load' }); await p.waitForTimeout(2500);
  ok(await p.evaluate(() => !!document.querySelector('[data-kbhost]').shadowRoot.querySelector('svg.k100.nocolor')), 'assignment page uses the drawing without colours');
  await p.screenshot({ path: `${__dirname}/k100skin-keys.png` });
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
})();
