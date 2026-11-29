const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const { pickFx, fxIds, fxNames, curFx } = require('./fxsel');
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('request', (r) => { if (r.url().includes('/api/color/change')) console.log('[write]', JSON.parse(r.postData()).speed); });
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light', { waitUntil: 'networkidle' }); await p.waitForTimeout(600);
  await pickFx(p, 'wave'); await p.waitForTimeout(1200);
  const sl = p.locator('[data-fx-speed]');
  console.log('anzeige bei backend 5:', await sl.inputValue());
  // how fast do the keys change? count colour changes per second at two slider positions
  const rate = async () => p.evaluate(() => new Promise((res) => { const els = [...document.querySelector('.kb-host').shadowRoot.querySelectorAll('.kb-grid .key')].slice(0, 40); let prev = els.map((e) => e.style.getPropertyValue('--kc')), n = 0; const iv = setInterval(() => { const cur = els.map((e) => e.style.getPropertyValue('--kc')); cur.forEach((c, i) => { if (c !== prev[i]) n++; }); prev = cur; }, 50); setTimeout(() => { clearInterval(iv); res(n); }, 1500); }));
  await sl.fill('2'); await sl.dispatchEvent('input'); await p.waitForTimeout(600); const slow = await rate();
  await sl.fill('10'); await sl.dispatchEvent('input'); await p.waitForTimeout(600); const fast = await rate();
  console.log('farbwechsel/1,5s  tempo 2:', slow, ' tempo 10:', fast);
  await pickFx(p, 'keyboard'); await p.waitForTimeout(800);
  await b.close();
})();
