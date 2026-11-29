// node clshot.js <width> <out.png> [effect]  – cluster page with an effect chosen (test devserver 27014, test memory reset afterwards)
const { chromium } = require('playwright-core');
(async () => {
  const [, , w = 1440, out, fx = 'rainbow'] = process.argv;
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: +w, height: 800 } });
  await fetch('http://127.0.0.1:27014/__reset', { method: 'POST' });
  await p.goto('http://127.0.0.1:27014/ui/#/cluster', { waitUntil: 'networkidle' }); await p.waitForTimeout(500);
  await p.selectOption('[data-clfx]', fx); await p.waitForTimeout(1500);
  await p.screenshot({ path: out });
  await fetch('http://127.0.0.1:27014/__reset', { method: 'POST' });
  await b.close();
})();
