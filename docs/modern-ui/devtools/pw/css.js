const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_HUB + '/lcd', { waitUntil: 'networkidle' }); await p.waitForTimeout(1200);
  console.log(await p.evaluate(() => { const s = document.querySelector('.mode-strip'), st = document.querySelector('.lcd-stage'), pg = document.querySelector('.page'); const c = getComputedStyle(s);
    return `page=${pg.className} stageW=${st.getBoundingClientRect().width} stripW=${s.getBoundingClientRect().width} maxW=${c.maxWidth} parent=${s.parentElement.className} gridCol=${getComputedStyle(st).gridColumn}`; }));
  await b.close();
})();
