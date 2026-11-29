const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { chromium } = require('playwright-core');
const URL = 'http://127.0.0.1:27014/ui/#/d/' + REAL_HUB + '/lcd';
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  p.on('console', (m) => { if (['error', 'warning'].includes(m.type())) console.log('[console]', m.text()); });
  await p.goto(URL, { waitUntil: 'networkidle' }); await p.waitForTimeout(1500);
  // fingerprint of the display area of the stage canvas
  const sig = () => p.evaluate(() => { const c = document.querySelector('[data-lcd]'), g = c.getContext('2d'); const d = g.getImageData(200, 200, 320, 320).data; let h = 0; for (let i = 0; i < d.length; i += 97) h = (h * 31 + d[i]) >>> 0; return h; });
  const watch = async (ms, step = 100) => { const seen = new Set(); let changes = 0, last = null; for (let t = 0; t < ms; t += step) { const s = await sig(); seen.add(s); if (last !== null && s !== last) changes++; last = s; await p.waitForTimeout(step); } return { changes, distinct: seen.size }; };
  const select = async (m) => { await p.locator(`[data-mode="${m}"]`).click(); await p.waitForTimeout(1800); };
  await select(10); console.log('Bild/GIF (3 s):', JSON.stringify(await watch(3000)));
  await select(102); console.log('Animation (3 s):', JSON.stringify(await watch(3000)));
  await select(2); console.log('CPU-Temperatur (8 s, Werte live):', JSON.stringify(await watch(8000, 500)));
  await select(9); console.log('Uhrzeit (3 s):', JSON.stringify(await watch(3000, 250)));
  await select(100);
  const before = await sig();
  const sl = p.locator('[data-pn="thickness"]'); await sl.fill('15'); await sl.dispatchEvent('input');
  const t0 = Date.now(); let reacted = -1; for (let i = 0; i < 30; i++) { await p.waitForTimeout(50); if ((await sig()) !== before) { reacted = Date.now() - t0; break; } }
  console.log('Bogen: Regler „Dicke“ -> Vorschau reagiert nach', reacted, 'ms (ohne Speichern)');
  const c1 = p.locator('[data-pc="startColor"]'); await c1.evaluate((i) => { i.value = '#ff2a2a'; i.dispatchEvent(new Event('input', { bubbles: true })); });
  const b2 = await sig(); await p.waitForTimeout(600); console.log('Bogen: Startfarbe -> Vorschau geändert:', (await sig()) !== b2);
  await p.screenshot({ path: __dirname + '/live-arc.png' });
  await select(10); await p.waitForTimeout(500); await p.screenshot({ path: __dirname + '/live-img.png' });
  await b.close();
})();
