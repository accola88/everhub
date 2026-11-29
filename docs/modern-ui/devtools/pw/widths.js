const { chromium } = require('playwright-core');
const url = process.argv[2], tag = process.argv[3] || 'w';
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  for (const w of [1100, 1280, 1440, 1920]) {
    const p = await b.newPage({ viewport: { width: w, height: 1000 } });
    p.on('pageerror', (e) => console.log('[pageerror]', e.message));
    await p.goto(url, { waitUntil: 'networkidle' }); await p.waitForTimeout(1800);
    if (process.argv[4]) { await p.locator(process.argv[4]).first().click(); await p.waitForTimeout(1800); }
    await p.screenshot({ path: `${__dirname}/${tag}-${w}.png`, fullPage: true }); await p.close();
  }
  await b.close();
})();
