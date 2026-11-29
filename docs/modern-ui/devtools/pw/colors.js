const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const { pickFx, fxIds, fxNames, curFx } = require('./fxsel');
const { chromium } = require('playwright-core');
const KB = 'http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light';
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  await p.goto(KB, { waitUntil: 'networkidle' }); await p.waitForTimeout(600);
  const keyCols = () => p.evaluate(() => [...new Set([...document.querySelector('.kb-host').shadowRoot.querySelectorAll('.kb-grid .key')].map((e) => e.style.getPropertyValue('--kc')))].slice(0, 4).join(' '));
  const modes = await fxIds(p);
  for (const m of modes.filter((x) => x !== 'keyboard')) {
    await pickFx(p, m); await p.waitForTimeout(900);
    const pickers = await p.locator('.side [data-fx-c]').count();
    let changed = '-';
    if (pickers) {
      const before = await keyCols();
      await p.locator('.side [data-fx-c]').first().evaluate((i) => { i.value = '#ff00ff'; i.dispatchEvent(new Event('input', { bubbles: true })); });
      await p.waitForTimeout(700);
      changed = (await keyCols()) !== before ? 'ja' : 'NEIN';
    }
    // re-open: does the colour survive?
    await pickFx(p, 'keyboard'); await p.waitForTimeout(600);
    await pickFx(p, m); await p.waitForTimeout(700);
    const kept = pickers ? await p.locator('.side [data-fx-c]').first().inputValue() : '-';
    console.log(m.padEnd(16), 'farbwähler:', pickers, '| vorschau folgt:', changed, '| nach neu öffnen:', kept);
  }
  await pickFx(p, 'keyboard');
  await b.close();
})();
