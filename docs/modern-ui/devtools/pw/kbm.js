const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  const m = () => p.evaluate(() => {
    const host = document.querySelector('.kb-host'); const root = host?.shadowRoot || document;
    const keys = [...root.querySelectorAll('[data-key], .key, .k')];
    const k = keys.find((e) => /^[A-Z]$/.test(e.textContent.trim())) || keys[30];
    const c = getComputedStyle(k), r = k.getBoundingClientRect();
    const kb = (host || document.querySelector('.kb, .keyboard'))?.getBoundingClientRect();
    return `keys=${keys.length} sample="${k.textContent.trim()}" font=${c.fontFamily.slice(0,25)} ${c.fontSize} w${c.fontWeight} key=${r.width.toFixed(0)}x${r.height.toFixed(0)} board=${kb?.width.toFixed(0)}x${kb?.height.toFixed(0)}`;
  });
  await p.goto('file://' + process.argv[2] + '/index.html#k100fx', { waitUntil: 'networkidle' }); await p.waitForTimeout(800); console.log('preview', await m());
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light', { waitUntil: 'networkidle' }); await p.waitForTimeout(800); console.log('app    ', await m());
  await b.close();
})();
