// node shot.js <hash or url> <out.png> [width] [height]  – screenshot of one page of the test server (27014)
const { chromium } = require('playwright-core');
(async () => {
  const [, , target, out, w = 1440, h = 900] = process.argv;
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: +w, height: +h } });
  const errs = [];
  p.on('pageerror', (e) => errs.push(e.message));
  p.on('console', (m) => m.type() === 'error' && errs.push(m.text()));
  await p.goto(target.startsWith('http') ? target : 'http://127.0.0.1:27014/ui/' + target, { waitUntil: 'networkidle' });
  await p.waitForTimeout(700);
  await p.screenshot({ path: out });
  if (errs.length) console.log('ERRORS', errs.join('\n'));
  await b.close();
})();
