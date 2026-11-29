// Visits every section of every fake phase-2 device (devserver DEVFAKES=1 on :27015), collects page errors,
// failed requests and layout issues, and saves a screenshot per page. Usage: node phase2.js <outdir> [width]
const { chromium } = require('playwright-core');
const OUT = process.argv[2] || '.', W = +(process.argv[3] || 1440);
const BASE = 'http://127.0.0.1:27015/ui/';
(async () => {
  await fetch('http://127.0.0.1:27015/__reset', { method: 'POST' });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: W, height: 1000 } });
  let errs = [];
  p.on('pageerror', (e) => errs.push('pageerror ' + e.message));
  p.on('console', (m) => m.type() === 'error' && errs.push('console ' + m.text().slice(0, 160)));
  p.on('response', (r) => { if (r.status() >= 400) errs.push(`http ${r.status()} ${r.url().replace('http://127.0.0.1:27015', '')}`); });
  await p.goto(BASE, { waitUntil: 'load' }); await p.waitForTimeout(1500);
  const devs = (await (await fetch('http://127.0.0.1:27015/api/ui/devices')).json()).data.filter((d) => d.serial.startsWith('test-'));
  for (const d of devs) {
    await p.goto(BASE + `#/d/${d.serial}/`, { waitUntil: 'load' }); await p.waitForTimeout(1200);
    const secs = await p.$$eval(`#nav .sub-item[data-dev="${d.serial}"]`, (s) => s.map((x) => [x.dataset.sec, x.innerText.replace(/\s+/g, ' ').trim()]));
    console.log(`\n== ${d.serial} (${d.product}, ${d.category}) sections: ${secs.map((s) => s[1]).join(' | ')}`);
    for (const [sec] of secs) {
      errs = [];
      await p.goto(BASE + `#/d/${d.serial}/${sec}`, { waitUntil: 'load' }); await p.waitForTimeout(1600);
      const info = await p.evaluate(() => {
        const out = [], vw = document.documentElement.clientWidth;
        if (document.documentElement.scrollWidth > vw + 1) out.push('hscroll');
        const t = document.querySelector('#main')?.innerText || '';
        if (/undefined|NaN|\[object/.test(t)) out.push('bad text: ' + (t.match(/.{0,30}(undefined|NaN|\[object).{0,20}/) || [''])[0]);
        return { issues: out, text: t.replace(/\s+/g, ' ').slice(0, 220) };
      });
      console.log(`  [${sec}] ${info.issues.join(', ')} ${errs.length ? 'ERR ' + [...new Set(errs)].join(' ; ') : ''}\n      ${info.text}`);
      await p.screenshot({ path: `${OUT}/p2-${d.serial}-${sec}.png`, fullPage: true });
    }
  }
  await b.close();
})();
