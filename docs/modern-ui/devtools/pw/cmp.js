const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { chromium } = require('playwright-core');
const HUB = REAL_HUB;
const pairs = [['overview', '', ''], ['hubfans', 'hub:fans', `#/d/${HUB}/fans`], ['hublight', 'hub:light', `#/d/${HUB}/light`], ['hublcd', 'hub:lcd', `#/d/${HUB}/lcd`],
  ['hubdev', 'hub:device', `#/d/${HUB}/device`], ['ramlight', 'ram:light', '#/d/i2c8/light'], ['rammod', 'ram:modules', '#/d/i2c8/modules'], ['ramdev', 'ram:device', '#/d/i2c8/device']];
const only = process.argv[3] ? process.argv[3].split(',') : null;
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  for (const [n, ph, ah] of pairs) {
    if (only && !only.includes(n)) continue;
    const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
    p.on('pageerror', (e) => console.log('[pageerror]', n, e.message));
    await p.goto('file://' + process.argv[2] + '/index.html#' + ph, { waitUntil: 'networkidle' }); await p.waitForTimeout(900);
    await p.screenshot({ path: `${__dirname}/c-${n}-pv.png` });
    await p.goto('http://127.0.0.1:27014/ui/' + ah, { waitUntil: 'networkidle' }); await p.waitForTimeout(1200);
    await p.screenshot({ path: `${__dirname}/c-${n}-app.png` });
    await p.close();
  }
  await b.close();
})();
