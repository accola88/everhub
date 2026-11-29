const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { chromium } = require('playwright-core');
const HUB = REAL_HUB, KB = REAL_K100;
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('console', (m) => { if (['error', 'warning'].includes(m.type())) console.log('[console]', m.type(), m.text()); });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  p.on('request', (r) => { if (r.method() !== 'GET') console.log('[write]', r.method(), r.url().replace('http://127.0.0.1:27014', ''), (r.postData() || '').slice(0, 160)); });
  const go = async (h) => { await p.goto('http://127.0.0.1:27014/ui/' + h, { waitUntil: 'networkidle' }); await p.waitForTimeout(800); };
  const shot = async (n) => { await p.screenshot({ path: __dirname + '/i-' + n + '.png' }); console.log('shot', n); };
  const step = async (name, fn) => { try { await fn(); } catch (e) { console.log('[step-fail]', name, e.message.split('\n')[0]); } };

  await go('');
  await step('arrange', async () => { await p.getByRole('button', { name: 'Anordnen' }).click(); await p.waitForTimeout(400); await shot('arrange'); });

  await go(`#/d/${HUB}/fans`);
  await step('fan select 2nd', async () => { await p.locator('.list-row, [data-ch]').nth(2).click(); await p.waitForTimeout(300); });
  await step('speed change', async () => { const s = p.locator('select').nth(1); const opts = await s.locator('option').allTextContents(); console.log('speed opts', opts.join('|')); await s.selectOption({ index: 1 }); await p.waitForTimeout(500); });

  await go(`#/d/${HUB}/light`);
  await step('effect rainbow', async () => { const s = p.locator('.side select, aside select, [data-fx] select').first(); await s.selectOption('rainbow'); await p.waitForTimeout(1200); await shot('light-rainbow'); });
  await step('per led open', async () => { await p.getByText('Pro LED').last().click(); await p.waitForTimeout(800); await shot('light-perled'); });

  await go(`#/d/${HUB}/lcd`); await shot('lcd');
  await go(`#/d/${HUB}/device`); await shot('device');
  await go(`#/d/i2c8/modules`); await shot('modules');

  await go(`#/d/${KB}/light`);
  await step('kb key click', async () => { const host = p.locator('.kb-host'); const key = host.locator('[data-key]').nth(20); await key.click(); await p.waitForTimeout(300); await p.locator('.paint-dot, [data-dot]').nth(1).click(); await p.getByRole('button', { name: 'Anwenden' }).click(); await p.waitForTimeout(500); await shot('kb-applied'); });
  await step('profile menu', async () => { await p.locator('[data-profile-menu], .profile-btn').first().click(); await p.waitForTimeout(300); await shot('profile-menu'); });
  await b.close();
})();
