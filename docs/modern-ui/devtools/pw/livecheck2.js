const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  const reqs = []; p.on('request', (r) => { if (r.url().includes('modepreview')) reqs.push(Date.now()); });
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_HUB + '/lcd', { waitUntil: 'networkidle' }); await p.waitForTimeout(1500);
  const sig = () => p.evaluate(() => { const c = document.querySelector('[data-lcd]'), g = c.getContext('2d', { willReadFrequently: true }); const d = g.getImageData(200, 200, 320, 320).data; let h = 0; for (let i = 0; i < d.length; i += 97) h = (h * 31 + d[i]) >>> 0; return h; });
  const watch = async (ms, step) => { const seen = new Set(); let ch = 0, last = null; for (let t = 0; t < ms; t += step) { const s = await sig(); seen.add(s); if (last !== null && s !== last) ch++; last = s; await p.waitForTimeout(step); } return { changes: ch, distinct: seen.size }; };
  await p.locator('[data-mode="102"]').click(); await p.waitForTimeout(2000);
  console.log('Animation (3 s):', JSON.stringify(await watch(3000, 100)));
  await p.locator('[data-mode="1"]').click(); await p.waitForTimeout(1500); reqs.length = 0;
  const pump = await watch(30000, 1000);
  console.log('Pumpendrehzahl (30 s):', JSON.stringify(pump), '| Abfragen ans Backend:', reqs.length);
  await b.close();
})();
