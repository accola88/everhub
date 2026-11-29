const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  await p.goto('http://127.0.0.1:27014/ui/#/d/kbtest-' + process.argv[2] + '/light', { waitUntil: 'networkidle' }); await p.waitForTimeout(600);
  console.log(await p.evaluate(() => [...document.querySelector('.kb-host').shadowRoot.querySelectorAll('.kb-grid .key')].filter((e) => /grid-row: ?4\b/.test(e.getAttribute('style')) || e.style.gridRowStart === '4').map((e) => e.dataset.key + ':' + e.title + '@' + e.style.gridColumnStart + '/' + e.style.gridColumnEnd).join('  ')));
  await b.close();
})();
