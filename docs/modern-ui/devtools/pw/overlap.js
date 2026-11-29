const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
// finds elements of the main column that run under the side card (any page, any width)
const { chromium } = require('playwright-core');
const H = REAL_HUB, K = REAL_K100;
const pages = [['uebersicht', ''], ['luefter', `#/d/${H}/fans`], ['beleuchtung', `#/d/${H}/light`], ['lcd', `#/d/${H}/lcd`], ['hubgeraet', `#/d/${H}/device`], ['ram', '#/d/i2c8/light'], ['module', '#/d/i2c8/modules'],
  ['kb-licht', `#/d/${K}/light`], ['kb-tasten', `#/d/${K}/keys`], ['kb-dreh', `#/d/${K}/dial`], ['kb-leistung', `#/d/${K}/perf`], ['kb-geraet', `#/d/${K}/device`], ['einstellungen', '#/settings']];
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  let n = 0;
  for (const w of [1100, 1280, 1440, 1920]) {
    const p = await b.newPage({ viewport: { width: w, height: 1000 } });
    for (const [name, h] of pages) {
      await p.goto('http://127.0.0.1:27014/ui/' + h, { waitUntil: 'load' }); await p.waitForTimeout(1600);
      const hits = await p.evaluate(() => {
        const side = document.querySelector('#main .side'); if (!side) return [];
        const s = side.getBoundingClientRect(), out = [];
        document.querySelectorAll('#main section *, #main .hero *, #main .lcd-stage *').forEach((el) => {
          if (side.contains(el)) return; const r = el.getBoundingClientRect();
          if (r.width && r.height && r.right > s.left + 2 && r.left < s.left && r.bottom > s.top && r.top < s.bottom) out.push((el.className || el.tagName).toString().slice(0, 40));
        });
        return [...new Set(out)].slice(0, 5);
      });
      if (hits.length) { n++; console.log(w, name, 'überlappt Karte:', hits.join(' | ')); }
    }
    await p.close();
  }
  console.log(n ? `${n} Probleme` : 'keine Überlappungen');
  await b.close();
})();
