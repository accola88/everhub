const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  const grab = (sel) => p.evaluate((sel) => {
    const h = document.querySelector('.kb-host'); const root = h?.shadowRoot || document;
    const fr = (root.querySelector('.kb-body') || root.querySelector('.board')).getBoundingClientRect();
    return [...root.querySelectorAll(sel)].map((e) => { const r = e.getBoundingClientRect(); return [(e.title || e.textContent).trim().slice(0, 8), Math.round(r.left - fr.left), Math.round(r.top - fr.top), Math.round(r.width), Math.round(r.height)]; });
  }, sel);
  await p.goto('file://' + process.argv[2] + '/index.html#k100fx', { waitUntil: 'networkidle' }); await p.waitForTimeout(800);
  require('fs').writeFileSync(__dirname + '/geo-pv.json', JSON.stringify(await grab('.key')));
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light', { waitUntil: 'networkidle' }); await p.waitForTimeout(800);
  require('fs').writeFileSync(__dirname + '/geo-app.json', JSON.stringify(await grab('.key, .part')));
  await b.close();
})();
