const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  await p.goto('file://' + process.argv[2] + '/index.html#k100fx', { waitUntil: 'networkidle' }); await p.waitForTimeout(1200);
  await p.screenshot({ path: __dirname + '/cmp-pv-k100.png' });
  console.log(await p.evaluate(() => { const e = document.querySelector('.dev-head h1'); const c = e && getComputedStyle(e); return e ? e.textContent + ' ' + c.fontSize + ' ' + c.textTransform + ' ' + c.letterSpacing : '-'; }));
  await b.close();
})();
