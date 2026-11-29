const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  for (const [n, u] of [['pv', 'file://' + process.argv[2] + '/index.html'], ['app', 'http://127.0.0.1:27014/ui/']]) {
    await p.goto(u, { waitUntil: 'networkidle' }); await p.waitForTimeout(1200);
    await p.screenshot({ path: __dirname + '/cmp-' + n + '.png' });
    console.log(n, await p.evaluate(() => { const g = (s) => { const e = document.querySelector(s); if (!e) return '-'; const c = getComputedStyle(e); return c.fontFamily.slice(0,30) + ' ' + c.fontSize + ' ' + c.fontWeight; }; return ['body', '.item', 'h1', '.tile, .ftile', '.section-title, h2'].map(s => s + ': ' + g(s)).join(' | ') + ' | loaded:' + [...document.fonts].filter(f => f.status === 'loaded').map(f => f.family + f.weight).join(','); }));
  }
  await b.close();
})();
