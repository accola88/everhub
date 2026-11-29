// renders every layout file and reports whether the new drawing or the classic fallback was used
const { chromium } = require('playwright-core');
const names = Object.keys(require('../kbmap.json'));
const only = process.argv.slice(2);
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  for (const n of (only.length ? only : names)) {
    await p.goto(`http://127.0.0.1:27014/ui/#/d/kbtest-${n}/light`, { waitUntil: 'networkidle' }); await p.waitForTimeout(500);
    const r = await p.evaluate(() => { const h = document.querySelector('.kb-host'); const sr = h?.shadowRoot; if (!sr) return 'no-host'; return sr.querySelector('.kb') ? 'new ' + sr.querySelectorAll('.key, .part').length + 'k ' + sr.querySelectorAll('.lb-seg').length + 'led' : 'FALLBACK'; });
    console.log(n.padEnd(18), r);
    if (only.length) { await p.locator('.kb-host').screenshot({ path: __dirname + '/kb-' + n + '.png' }); }
  }
  await b.close();
})();
