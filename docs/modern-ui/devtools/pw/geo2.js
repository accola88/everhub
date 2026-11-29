const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  await p.goto('file://' + process.argv[2] + '/index.html#k100fx', { waitUntil: 'networkidle' }); await p.waitForTimeout(800);
  console.log(await p.evaluate(() => {
    const fr = document.querySelector('.kb-body').getBoundingClientRect();
    const r = (e) => { const b = e.getBoundingClientRect(); return [Math.round(b.left - fr.left), Math.round(b.top - fr.top), Math.round(b.width), Math.round(b.height)]; };
    const kb = document.querySelector('.kb');
    const leds = [...kb.querySelectorAll('[class*="led"], .ledseg, .strip')].map((e) => e.className + ' ' + r(e).join(','));
    return 'frame ' + Math.round(fr.width) + 'x' + Math.round(fr.height) + ' radius ' + getComputedStyle(document.querySelector('.kb-body')).borderRadius + '\n' + leds.slice(0, 6).join('\n') + '\n...\n' + leds.slice(-4).join('\n') + '\ncount ' + leds.length;
  }));
  console.log(await p.evaluate(() => document.querySelector('.kb').outerHTML.slice(0, 1500)));
  await b.close();
})();
