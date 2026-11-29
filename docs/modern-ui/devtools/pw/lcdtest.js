const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { chromium } = require('playwright-core');
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  p.on('console', (m) => { if (['error', 'warning'].includes(m.type())) console.log('[console]', m.text()); });
  p.on('request', (r) => { if (r.method() !== 'GET' && !/ui\/lcd\/preview/.test(r.url())) console.log('[write]', r.method(), r.url().replace('http://127.0.0.1:27014', ''), (r.postData() || '').slice(0, 160).replace(/\s+/g, '')); });
  const step = async (n, f) => { try { await f(); console.log('ok', n); } catch (e) { console.log('[FAIL]', n, e.message.split('\n')[0]); } };
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_HUB + '/lcd', { waitUntil: 'load' }); await p.waitForTimeout(2500);
  await step('bild-modus', async () => { await p.locator('[data-mode="10"]').click(); await p.waitForTimeout(1500); });
  await step('hochladen (png)', async () => { await p.locator('[data-upload]').setInputFiles(process.argv[2]); await p.waitForTimeout(2500); console.log('  bilder:', await p.locator('[data-img]').count()); });
  await step('zoom + verschieben', async () => {
    const f = p.locator('[data-lcd-frame]'), bb = await f.boundingBox();
    await p.mouse.move(bb.x + bb.width / 2, bb.y + bb.height / 2); for (let i = 0; i < 4; i++) await p.mouse.wheel(0, -120);
    await p.mouse.down(); await p.mouse.move(bb.x + bb.width / 2 + 60, bb.y + bb.height / 2 + 30, { steps: 8 }); await p.mouse.up(); await p.waitForTimeout(300);
    console.log('  zoom:', await p.locator('[data-zoom-out]').textContent());
  });
  await step('messwert einblenden', async () => { await p.locator('[data-ov-menu]').click(); await p.locator('[data-ov-add="value"]').click(); await p.waitForTimeout(300); });
  await step('uhrzeit 12h', async () => { await p.locator('[data-ov-menu]').click(); await p.locator('[data-ov-add="time"]').click(); await p.locator('[data-ov-h12] button[data-v="12"]').click(); await p.waitForTimeout(200);
    const f = p.locator('[data-lcd-frame]'), bb = await f.boundingBox(); await p.mouse.move(bb.x + bb.width / 2, bb.y + bb.height / 2 + 5); await p.mouse.down(); await p.mouse.move(bb.x + bb.width / 2, bb.y + bb.height * 0.68, { steps: 6 }); await p.mouse.up(); });
  await step('text', async () => { await p.locator('[data-ov-menu]').click(); await p.locator('[data-ov-add="text"]').click(); await p.locator('[data-ov-text]').fill('Sample'); await p.locator('[data-ov-size]').fill('40'); await p.locator('[data-ov-size]').dispatchEvent('input'); await p.waitForTimeout(1200); });
  await p.screenshot({ path: __dirname + '/lcd-edit.png' });
  await step('übertragen', async () => { await p.locator('[data-lcd-apply]').click(); await p.waitForTimeout(1500); });
  await step('layout gespeichert', async () => { const r = await (await p.request.get('http://127.0.0.1:27014/api/ui/lcd/layout?serial=' + REAL_HUB + '&channel=14')).json(); console.log('  ', JSON.stringify(r.data).slice(0, 200)); });
  await step('bogen einstellen', async () => { await p.locator('[data-mode="100"]').click(); await p.waitForTimeout(1500); await p.locator('[data-pn="thickness"]').fill('45'); await p.locator('[data-pn="thickness"]').dispatchEvent('input'); await p.locator('[data-prof-save]').click(); await p.waitForTimeout(1500); });
  await p.screenshot({ path: __dirname + '/lcd-arc.png' });
  await step('doppelbogen', async () => { await p.locator('[data-mode="101"]').click(); await p.waitForTimeout(1500); await p.locator('.side .tabs [data-tab="r"]').click(); await p.locator('[data-ps="arcs.1.sensor"]').selectOption('2'); await p.locator('[data-prof-save]').click(); await p.waitForTimeout(1200); });
  await step('animation', async () => { await p.locator('[data-mode="102"]').click(); await p.waitForTimeout(2500); await p.locator('[data-prof-save]').click(); await p.waitForTimeout(1200); });
  await b.close();
})();
