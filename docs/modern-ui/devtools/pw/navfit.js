const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
// Sidebar: a section value (effect, dial function ...) is shown whole or left out (tooltip), never cut off.  node navfit.js (fakes on 27015)
const { chromium } = require('playwright-core');
let fails = 0;
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  for (const [w, lang] of [[1100, 'de_DE'], [1440, 'de_DE'], [1920, 'de_DE'], [1100, 'ru_RU'], [1440, 'fr_FR']]) {
    const p = await b.newPage({ viewport: { width: w, height: 900 } });
    const errs = []; p.on('pageerror', (e) => errs.push(e.message));
    await p.route('**/api/dashboard', async (route) => { const r = await route.fetch(); const j = await r.json(); j.dashboard.languageCode = lang; await route.fulfill({ response: r, json: j }); });
    await p.goto('http://127.0.0.1:27015/ui/#/d/' + REAL_K100 + '/light', { waitUntil: 'networkidle' }); await p.waitForTimeout(1200);
    const r = await p.$$eval('#nav .sub-item', (bs) => bs.map((b) => { const v = b.querySelector('.val'); return v ? { t: b.textContent.trim(), shown: !v.hidden, cut: b.scrollWidth > b.clientWidth + 1, vr: v.getBoundingClientRect().right, br: b.getBoundingClientRect().right } : null; }).filter(Boolean));
    const bad = r.filter((x) => x.shown && (x.cut || x.vr > x.br - 4));
    if (bad.length || errs.length) fails++;
    console.log(w, lang, 'values', r.length, 'shown', r.filter((x) => x.shown).length, 'hidden', r.filter((x) => !x.shown).length, 'cut', bad.length, 'errors', errs.length);


    await p.close();
  }
  await b.close();
  console.log(fails ? fails + ' FAILED' : 'ALL OK');
})();
