const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  p.on('console', (m) => { if (['error', 'warning'].includes(m.type())) console.log('[console]', m.text()); });
  p.on('request', (r) => { if (r.method() !== 'GET') console.log('[write]', r.method(), r.url().replace('http://127.0.0.1:27014', ''), (r.postData() || '').slice(0, 200)); });
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light', { waitUntil: 'networkidle' }); await p.waitForTimeout(800);
  const keys = p.locator('.kb-host [data-key]'); console.log('keys', await keys.count());
  await keys.nth(40).click(); await keys.nth(3).click({ modifiers: ['Control'] }); await p.waitForTimeout(300);
  const dots = p.locator(process.argv[2]); console.log('dots', await dots.count());
  await dots.nth(1).click();
  await p.getByRole('button', { name: 'Anwenden', exact: true }).click(); await p.waitForTimeout(500);
  await p.screenshot({ path: __dirname + '/i-kb.png' });
  await p.locator('[data-pmenu]').click(); await p.waitForTimeout(300);
  await p.screenshot({ path: __dirname + '/i-pmenu.png' });
  await b.close();
})();
