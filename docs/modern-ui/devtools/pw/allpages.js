const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { chromium } = require('playwright-core');
const H = REAL_HUB, K = REAL_K100;
const pages = [['uebersicht', ''], ['luefter', `#/d/${H}/fans`], ['beleuchtung', `#/d/${H}/light`], ['hubgeraet', `#/d/${H}/device`], ['ram', '#/d/i2c8/light'], ['module', '#/d/i2c8/modules'],
  ['kb-licht', `#/d/${K}/light`], ['kb-tasten', `#/d/${K}/keys`], ['kb-dreh', `#/d/${K}/dial`], ['kb-leistung', `#/d/${K}/perf`], ['einstellungen', '#/settings']];
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  for (const w of [1100, 1280, 1440, 1920]) {
    const p = await b.newPage({ viewport: { width: w, height: 1000 } });
    p.on('pageerror', (e) => console.log('[pageerror]', w, e.message));
    for (const [n, h] of pages) {
      await p.goto('http://127.0.0.1:27014/ui/' + h, { waitUntil: 'load' }); await p.waitForTimeout(1800);
      // horizontal overflow / clipped text check
      const issues = await p.evaluate(() => {
        const out = []; const vw = document.documentElement.clientWidth;
        if (document.documentElement.scrollWidth > vw + 1) out.push('horizontal scroll');
        document.querySelectorAll('#main *').forEach((el) => { const r = el.getBoundingClientRect(); if (r.width && r.right > vw + 1 && getComputedStyle(el).position !== 'fixed') out.push('overflow: ' + (el.className || el.tagName)); });
        document.querySelectorAll('#main .name, #main .lbl, #main h1, #main h3, #main button, #main .mt-label').forEach((el) => { if (el.scrollWidth > el.clientWidth + 2 && getComputedStyle(el).overflow !== 'visible' && !el.closest('.kb-host')) out.push('clipped: ' + el.textContent.trim().slice(0, 30)); });
        return [...new Set(out)].slice(0, 6);
      });
      if (issues.length) console.log(w, n, issues.join(' | '));
      await p.screenshot({ path: `${__dirname}/pg-${n}-${w}.png` });
    }
    await p.close();
  }
  await b.close();
})();
