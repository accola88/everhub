const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
// Keyboard lighting "Studio" view: switch Kompakt | Studio (kept), effect tiles with icons, colour profile list,
// effect settings, custom colours.   node studio.js   (test devserver 27014)
const { chromium } = require('playwright-core');
const B = process.env.TEST_BASE || 'http://127.0.0.1:27014', K = REAL_K100;
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  await fetch(B + '/__reset', { method: 'POST' });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  const writes = []; p.on('request', (r) => { if (r.method() !== 'GET') writes.push([r.url().replace(B, ''), r.postData() || '']); });
  const wait = (ms = 500) => p.waitForTimeout(ms);
  await p.goto(`${B}/ui/#/d/${K}/light`, { waitUntil: 'networkidle' }); await wait(800);
  ok(await p.isVisible('.kb-toolbar') && await p.locator('[data-kview] [aria-pressed="true"]').getAttribute('data-v') === 'compact', 'starts in Kompakt');
  await p.click('[data-kview] button[data-v="studio"]'); await wait(1000);
  ok(await p.isVisible('.ks-grid') && await p.isHidden('.kb-toolbar'), 'switch shows Studio');
  ok(writes.some(([u, d]) => u === '/api/ui/layout/update' && /viewStyle/.test(d) && /studio/.test(d)), 'choice is stored');
  const tiles = await p.locator('[data-kfxtile]').count();
  ok(tiles > 10, `effects as tiles (${tiles})`);
  const icons = await p.$$eval('.ks-ic', (e) => e.map((x) => !!x.querySelector('svg.fxi path, svg.fxi circle, svg.fxi rect')));
  ok(icons.length === tiles && icons.every(Boolean), 'every tile has its own line symbol');
  ok(await p.locator('[data-kprof]').count() >= 1 && await p.isVisible('[data-ksave-now]'), 'colour profiles beside the keyboard with save');
  ok(await p.isVisible('[data-kd-paint]'), 'custom effect: selection and colours on the right');
  await p.keyboard.press('KeyQ'); await wait(700);
  ok(/^Q$/.test((await p.innerText('.ks-caps')).trim()), 'pressing Q selects Q');
  writes.length = 0;
  await p.click('[data-kfxtile="rainbow"]'); await wait(1200);
  ok(!writes.some(([u]) => u === '/api/color') && await p.isVisible('[data-ksave-now].dirty'), 'tile stages the effect');
  ok(await p.locator('[data-kfxtile="rainbow"][aria-checked="true"]').count() === 1 && await p.isVisible('[data-fxcard] [data-fx-speed]'), 'rainbow chosen, its settings shown');
  await p.click('[data-ksave-now]');
  await p.locator('[data-ksave-now]:not(.dirty):enabled').waitFor();
  ok(writes.some(([u, d]) => u === '/api/color' && /"profile":"rainbow"/.test(d)), 'Save activates the effect');
  await p.reload({ waitUntil: 'networkidle' }); await wait(800);
  ok(await p.isVisible('.ks-grid'), 'Studio is kept after reload');
  ok(await p.isVisible('[data-kfxtile="rainbow"][aria-checked="true"]'), 'effect is kept after reload');
  for (const w of [1100, 1280, 1920]) {
    await p.setViewportSize({ width: w, height: 900 }); await wait(400);
    const over = await p.evaluate(() => { const m = document.querySelector('#main').getBoundingClientRect(); return [...document.querySelectorAll('.ks-top *, .ks-bottom *')].filter((e) => { const r = e.getBoundingClientRect(); return r.width && r.right > m.right + 1; }).length; });
    ok(!over, `layout at ${w}px`);
  }
  await p.click('[data-kview] button[data-v="compact"]'); await wait(900);
  ok(await p.isVisible('.kb-toolbar'), 'back to Kompakt');
  ok(errs.length === 0, 'no page errors' + (errs.length ? ': ' + errs.join(' | ') : ''));
  await fetch(B + '/__reset', { method: 'POST' });
  await b.close();
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  process.exit(fails ? 1 : 0);
})();
