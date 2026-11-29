// Settings pages (#/settings/<sec>): sub navigation, every control sends what the classic settings page sends,
// values come back after a reload, no layout overflow at 1100/1280/1440/1920.   node settings.js   (test devserver 27014)
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27014';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
const body = (w, url) => { const x = w.filter(([, u]) => u === url).pop(); return x ? JSON.parse(x[2] || '{}') : null; };

(async () => {
  await fetch(B + '/__reset', { method: 'POST' }).catch(() => {});
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  const writes = []; p.on('request', (r) => { if (r.method() !== 'GET') writes.push([r.method(), r.url().replace(B, ''), (r.postDataBuffer() || Buffer.alloc(0)).toString('latin1')]); });
  p.on('dialog', (d) => d.accept());
  const go = async (sec) => { await p.goto(`${B}/ui/#/settings/${sec}`, { waitUntil: 'networkidle' }); await p.waitForTimeout(500); };

  // navigation: "Einstellungen" opens with 7 sub items, the first page is "Allgemein"
  await p.goto(B + '/ui/#/', { waitUntil: 'networkidle' }); await p.waitForTimeout(400);
  await p.click('[data-setnav]'); await p.waitForTimeout(500);
  ok(/#\/settings\/ui$/.test(p.url()), 'Einstellungen opens the first area');
  ok(await p.locator('[data-setsec]').count() === 7, '7 areas in the sidebar');
  ok(await p.locator('[data-setsec="ui"][aria-current="page"]').count() === 1, 'first area marked as current');
  await p.click('[data-setsec="light"]'); await p.waitForTimeout(400);
  ok(/#\/settings\/light$/.test(p.url()), 'sub item opens its page');
  ok(await p.locator('a[href="/lcd"], a[href="/rgb"]').count() === 0, 'LCD-Designs and RGB-Editor are gone from the tools');

  // Allgemein
  await go('ui');
  writes.length = 0;
  await p.locator('[data-unit] button[data-v="f"]').click(); await p.waitForTimeout(400);
  ok(body(writes, '/api/dashboard/update')?.celsius === false, '°F saves celsius:false with the whole dashboard');
  ok(typeof body(writes, '/api/dashboard/update')?.languageCode === 'string', 'dashboard update carries languageCode (backend validates it)');
  await p.locator('[data-unit] button[data-v="c"]').click(); await p.waitForTimeout(300);
  writes.length = 0;
  await p.locator('[data-labels]').click({ force: true }); await p.waitForTimeout(300);
  ok(body(writes, '/api/dashboard/update')?.showLabels === false, 'device names toggle saves showLabels');
  await p.locator('[data-showadd]').click({ force: true }); await p.waitForTimeout(300);
  ok(body(writes, '/api/dashboard/update')?.addDeviceToDashboard === false, 'add menu toggle saves addDeviceToDashboard');
  ok(await p.locator('[data-lang] option').count() === 17, 'language menu has all 17 languages');
  // a language the backend does not know (Español) is kept for the modern UI only
  writes.length = 0;
  await Promise.all([p.waitForNavigation({ waitUntil: 'networkidle' }), p.selectOption('[data-lang]', 'es')]); await p.waitForTimeout(500);
  ok(body(writes, '/api/ui/layout/update')?.key === 'uiLang' && !writes.some(([, u]) => u === '/api/dashboard/update'), 'Español goes to the UI store only');
  ok((await p.locator('[data-setsec="ui"]').innerText()).trim() === 'General', 'after reload the UI is in Spanish');
  writes.length = 0;
  await Promise.all([p.waitForNavigation({ waitUntil: 'networkidle' }), p.selectOption('[data-lang]', 'de')]); await p.waitForTimeout(500);
  ok(body(writes, '/api/dashboard/update')?.languageCode === 'de_DE', 'Deutsch is saved in the dashboard (de_DE)');
  ok(writes.some(([, u, d]) => u === '/api/ui/layout/update' && /"uiLang"/.test(d) && /"value":null/.test(d)), '… and the UI-only language is cleared');
  ok((await p.locator('[data-setsec="ui"]').innerText()).trim() === 'Allgemein', 'back in German');

  // Beleuchtung
  await go('light');
  writes.length = 0;
  await p.locator('[data-rgboff]').click({ force: true }); await p.waitForTimeout(300);
  ok(body(writes, '/api/dashboard/update')?.rgbOff === true, 'all lights off saves rgbOff');
  await p.locator('[data-rgboff]').click({ force: true }); await p.waitForTimeout(300);
  ok(await p.locator('.set-sub[data-off]').count() === 1, 'schedule times dimmed while the schedule is off');
  await p.locator('[data-s="rgbControl"]').click({ force: true }); await p.waitForTimeout(300);
  await p.fill('[data-s="rgbOff"]', '23:15'); await p.locator('[data-s="rgbOff"]').dispatchEvent('change'); await p.waitForTimeout(300);
  const sb = body(writes, '/api/scheduler/rgb');
  ok(sb && sb.rgbControl === true && sb.rgbOff === '23:15' && /^\d\d:\d\d$/.test(sb.rgbOn) && typeof sb.lcdControl === 'boolean', 'schedule sends all four values');
  ok(await p.locator('.set-sub[data-off]').count() === 0, 'times active once the schedule is on');
  await p.selectOption('[data-alleffect]', 'colorpulse'); writes.length = 0;
  await p.click('[data-alleffect-go]'); await p.waitForTimeout(300);
  ok(body(writes, '/api/color/global')?.profile === 'colorpulse', 'effect for all sends /api/color/global {profile}');
  writes.length = 0;
  await p.locator('[data-allcolor]').evaluate((e) => { e.value = '#00ff80'; e.dispatchEvent(new Event('input', { bubbles: true })); });
  await p.click('[data-allcolor-go]'); await p.waitForTimeout(300);
  const cb = body(writes, '/api/color/all')?.color;
  ok(cb && cb.red === 0 && cb.green === 255 && cb.blue === 128 && cb.brightness === 1, 'colour for all sends /api/color/all {color}');
  await go('light');
  ok(await p.inputValue('[data-s="rgbOff"]') === '23:15' && await p.isChecked('[data-s="rgbControl"]'), 'schedule comes back after reload');

  // Eingabe
  await go('input');
  writes.length = 0;
  await p.locator('[data-kblayout] button[data-v="1"]').click(); await p.waitForTimeout(300);
  ok(body(writes, '/api/dashboard/update')?.keyboardLayout === 1, 'AZERTY saves keyboardLayout 1');
  await p.locator('[data-kblayout] button[data-v="0"]').click(); await p.waitForTimeout(300);
  const nd = await p.locator('[data-dw]').count();
  ok(nd >= 1, `displays listed (${nd})`);
  if (nd > 1) {
    writes.length = 0;
    await p.selectOption('[data-dp="1"]', 'top'); await p.waitForTimeout(300);
    const db = body(writes, '/api/display/update');
    ok(db && db.displayIndex === 2 && db.displayTop === true && db.displayLeft === false && db.displayWidth > 0, 'display arrangement sends /api/display/update');
    ok(/×/.test(await p.innerText('[data-total]')), 'total area updated');
    await p.selectOption('[data-dp="1"]', 'left'); await p.waitForTimeout(300);
  }
  writes.length = 0;
  await p.fill('[data-dw="0"]', '0'); await p.locator('[data-dw="0"]').dispatchEvent('change'); await p.waitForTimeout(300);
  ok(!writes.some(([, u]) => u === '/api/display/update'), 'size 0 is refused before sending');

  // Audio (system service here: only the note)
  await go('audio');
  ok(await p.locator('.set-note').count() >= 1, 'audio page explains itself');

  // Zugang
  await go('access');
  ok(!(await p.$eval('[data-auth-save]', (e) => e.classList.contains('dirty'))), 'floppy clean at start');
  await p.fill('[data-a="authUsername"]', 'tester'); await p.waitForTimeout(100);
  ok(await p.$eval('[data-auth-save]', (e) => e.classList.contains('dirty')), 'typing marks the floppy');
  await p.fill('[data-a="authPassword"]', 'Very-long-pass1'); writes.length = 0;
  await p.click('[data-auth-save]'); await p.waitForTimeout(400);
  const ab = body(writes, '/api/auth/update');
  ok(ab && ab.authUsername === 'tester' && ab.authPassword === 'Very-long-pass1' && ab.sessionLifetime >= 15 && 'authOrigin' in ab && ab.authEnabled === false, 'auth sends the classic fields');
  ok(await p.inputValue('[data-a="authPassword"]') === '' && !(await p.$eval('[data-auth-save]', (e) => e.classList.contains('dirty'))), 'password cleared and floppy clean after saving');

  // Sicherung
  await go('data');
  ok(await p.getAttribute('a[href="/api/backup"]', 'download') !== null, 'backup is a download link');
  writes.length = 0;
  await p.setInputFiles('[data-restore]', { name: 'backup_test.zip', mimeType: 'application/zip', buffer: Buffer.from('PK') });
  await p.waitForTimeout(500);
  // Playwright does not expose multipart bodies: the request and the confirmation toast are checked
  ok(writes.some(([m, u]) => m === 'POST' && u === '/api/restore'), 'restore uploads the file after confirming');
  ok(/Sicherung wiederhergestellt/.test((await p.locator('.toast').allInnerTexts()).join(' ')), 'restore success shown');

  // Unterstützte Geräte: search, pages, per page, saving the whole map
  const wait = (ms) => p.waitForTimeout(ms);
  await go('devices');
  const all = (await (await fetch(B + '/api/getSupportedDevices')).json()).data.length;
  ok(await p.locator('[data-pid]').count() === 10, 'first page shows 10 devices');
  ok((await p.innerText('[data-range]')).includes(`1–10`) && (await p.innerText('[data-range]')).includes(String(all)), `range "1–10 von ${all}"`);
  await p.click('[data-pages] [data-pg="1"]'); await wait(200);
  ok((await p.innerText('[data-range]')).startsWith('11–20'), 'page 2');
  await p.selectOption('[data-size]', '50'); await wait(200);
  ok(await p.locator('[data-pid]').count() === 50 && (await p.innerText('[data-range]')).startsWith('1–50'), '50 per page, back to page 1');
  await p.selectOption('[data-size]', '0'); await wait(200);
  ok(await p.locator('[data-pid]').count() === all && await p.locator('[data-pages] button').count() === 0, 'all on one page, no page buttons');
  await p.selectOption('[data-size]', '10'); await wait(200);
  await p.fill('[data-dev-q]', 'k100'); await wait(200);
  const shown = await p.locator('[data-pid]').count();
  ok(shown > 0 && shown <= 10, `search filters (${shown} shown)`);
  await p.fill('[data-dev-q]', 'zzzz'); await wait(200);
  ok(await p.isVisible('[data-dev-none]'), 'no-match note');
  await p.fill('[data-dev-q]', ''); await wait(200);
  const first = p.locator('[data-pid]').first(), pid = await first.getAttribute('data-pid');
  await first.click({ force: true }); await wait(100);
  ok(await p.$eval('[data-dev-save]', (e) => e.classList.contains('dirty')), 'toggling marks the floppy');
  await p.click('[data-pages] [data-pg="1"]'); await wait(150); await p.click('[data-pages] [data-pg="0"]'); await wait(150);
  ok(!(await p.isChecked(`[data-pid="${pid}"]`)), 'the change survives paging');
  writes.length = 0;
  await p.click('[data-dev-save]'); await wait(400);
  const sd = body(writes, '/api/setSupportedDevices')?.supportedDevices;
  ok(sd && sd[pid] === false && Object.keys(sd).length === all, 'saves the whole map {productId: enabled}');
  await go('devices');
  ok(!(await p.isChecked(`[data-pid="${pid}"]`)), 'disabled device stays off after reload');
  await p.locator(`[data-pid="${pid}"]`).click({ force: true }); await p.click('[data-dev-save]'); await wait(300);

  // widths: nothing sticks out of the page
  for (const w of [1100, 1280, 1440, 1920]) {
    await p.setViewportSize({ width: w, height: 900 });
    for (const sec of ['ui', 'light', 'input', 'audio', 'access', 'data', 'devices']) {
      await go(sec);
      const over = await p.evaluate(() => {
        const main = document.querySelector('#main').getBoundingClientRect();
        return [...document.querySelectorAll('.set-page *')].filter((e) => { const r = e.getBoundingClientRect(); return r.width && (r.right > main.right + 1 || r.left < main.left - 1); }).length
          + [...document.querySelectorAll('.set .lbl')].filter((e) => e.scrollWidth > e.clientWidth + 1).length;
      });
      if (over) ok(false, `${sec} at ${w}px: ${over} elements overflow`);
    }
  }
  ok(true, 'layout checked at 1100/1280/1440/1920');
  ok(errs.length === 0, 'no page errors' + (errs.length ? ': ' + errs.join(' | ') : ''));
  await fetch(B + '/__reset', { method: 'POST' }).catch(() => {});
  await b.close();
  console.log(fails ? `${fails} FAILED` : 'all ok');
  process.exit(fails ? 1 : 0);
})();
