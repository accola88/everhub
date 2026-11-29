const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { pickFx, fxIds, fxNames, curFx } = require('./fxsel');
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  p.on('request', (r) => { if (r.url().includes('/api/color/change')) { const d = JSON.parse(r.postData()); console.log('  gespeichert:', d.profile, 'start', JSON.stringify(d.startColor), 'end', JSON.stringify(d.endColor)); } });
  const kb = 'http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light';
  await p.goto(kb, { waitUntil: 'networkidle' }); await p.waitForTimeout(600);
  // 1) random-colour effect: change only the tempo -> must not store black
  await pickFx(p, 'colorwarp'); await p.waitForTimeout(900);
  console.log('hinweis zufallsfarben:', await p.locator('[data-fx-random]').count() === 1);
  const sl = p.locator('[data-fx-speed]'); await sl.fill('7'); await sl.dispatchEvent('input'); await p.waitForTimeout(900);
  const keyCols = () => p.evaluate(() => [...new Set([...document.querySelector('.kb-host').shadowRoot.querySelectorAll('.kb-grid .key')].map((e) => e.style.getPropertyValue('--kc')))].slice(0, 3).join(' '));
  console.log('tasten nach tempo-änderung:', await keyCols());
  // 2) custom key colour persists
  await pickFx(p, 'keyboard'); await p.waitForTimeout(900);
  await p.locator('.kb-host [title="A"]').click(); await p.waitForTimeout(500);
  await p.locator('.side [data-cdot]').nth(1).click(); await p.locator('.side [data-paint-apply]').click(); await p.waitForTimeout(900);
  console.log('taste A nach anwenden:', await p.evaluate(() => document.querySelector('.kb-host').shadowRoot.querySelector('[title="A"]').style.getPropertyValue('--kc')));
  // 3) fan per-LED colour persists
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_HUB + '/light', { waitUntil: 'networkidle' }); await p.waitForTimeout(900);
  await p.locator('.side details.adv summary').click(); await p.locator('.tabs [data-tab="led"]').click();
  await p.locator('[data-pled="0"]').click(); await p.locator('[data-perled] [data-cdot]').nth(3).click(); await p.locator('[data-perled] [data-paint-apply]').click(); await p.waitForTimeout(1200);
  console.log('lüfter 1, LED 0 im ring:', await p.evaluate(() => document.querySelector('.fan-tile[data-ch="1"] .fled').getAttribute('fill')), '| effekt:', await p.locator('[data-fx]').inputValue());
  await b.close();
})();
