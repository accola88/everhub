const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const { pickFx, fxIds, fxNames, curFx } = require('./fxsel');
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light';
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  p.on('console', (m) => { if (['error', 'warning'].includes(m.type())) console.log('[console]', m.text()); });
  await p.goto(B, { waitUntil: 'networkidle' }); await p.waitForTimeout(700);
  const modes = await fxIds(p);
  const colors = () => p.evaluate(() => [...document.querySelector('.kb-host').shadowRoot.querySelectorAll('[data-key]')].map((e) => getComputedStyle(e).getPropertyValue('--kc') || e.style.getPropertyValue('--kc')).join('|'));
  for (const m of modes) {
    await pickFx(p, m); await p.waitForTimeout(900);
    const c1 = await colors(); await p.waitForTimeout(700); const c2 = await colors();
    const distinct = new Set(c2.split('|')).size;
    const card = (await p.locator('.side .card').innerText()).replace(/\s+/g, ' ').slice(0, 140);
    console.log(m.padEnd(16), 'animiert:', c1 !== c2 ? 'ja ' : 'nein', 'farben:', String(distinct).padStart(3), '|', card);
    if (['wave', 'rainbow', 'cpu-temperature', 'gradient', 'static', 'colorpulse'].includes(m)) await p.screenshot({ path: `${__dirname}/fx-${m}.png` });
  }
  await b.close();
})();
