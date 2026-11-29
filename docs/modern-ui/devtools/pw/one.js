const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const { pickFx, fxIds, fxNames, curFx } = require('./fxsel');
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light', { waitUntil: 'networkidle' }); await p.waitForTimeout(600);
  await pickFx(p, process.argv[2]); await p.waitForTimeout(1500);
  await p.locator('.side').screenshot({ path: __dirname + '/side-' + process.argv[2] + '.png' });
  if (process.argv[3]) { await pickFx(p, process.argv[3]); await p.waitForTimeout(800); }
  await b.close();
})();
