const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
// LCD image / GIF profiles: save as, unsaved dot, save, switch (picture, zoom, overlays come back), replace,
// delete, still there after a reload. node lcdprof.js   (test devserver 27014 with its own LCD harness)
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27014';
const URL = B + '/ui/#/d/' + REAL_HUB + '/lcd';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  await fetch(B + '/__reset', { method: 'POST' }).catch(() => {});
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1100 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  let answer = ''; p.on('dialog', (d) => d.accept(d.type() === 'prompt' ? answer : undefined));
  const open = async () => { await p.goto(URL, { waitUntil: 'load' }); await p.waitForTimeout(1800); await p.click('[data-mode="10"]'); await p.waitForTimeout(1500); };
  const label = () => p.$eval('[data-lp-menu] b', (e) => e.textContent.trim());
  const dirty = () => p.$eval('[data-lp-save]', (e) => e.classList.contains('dirty'));
  const menuItems = async () => { await p.click('[data-lp-menu]'); const l = await p.$$eval('[data-lp-load]', (x) => x.map((e) => e.dataset.lpLoad)); await p.keyboard.press('Escape'); return l; };
  const zoomTo = (v) => p.locator('[data-zoom]').evaluate((e, v) => { e.value = String(v); e.dispatchEvent(new Event('input', { bubbles: true })); }, v);
  const stored = () => fetch(B + '/api/ui/layout').then((r) => r.json()).then((j) => j.data.lcdProfiles || []);
  const images = await fetch(B + '/api/ui/lcd/images').then((r) => r.json()).then((j) => j.data.map((i) => i.name));

  await open();
  ok(await label() !== '' && !(await dirty()), `no profile at start ("${await label()}"), floppy clean`);
  while (await p.locator('.lov-x').count()) { await p.locator('.lov-x').first().click(); await p.waitForTimeout(120); }   // start without overlays

  // 1: first picture, zoom 1.5, a clock overlay -> save as "Uhr"
  await p.click(`[data-img="${images[0]}"]`); await p.waitForTimeout(900);
  await zoomTo(1.5); await p.waitForTimeout(300);
  await p.click('[data-ov-menu]'); await p.click('[data-ov-add="time"]'); await p.waitForTimeout(300);
  answer = 'Uhr'; await p.click('[data-lp-save]'); await p.waitForTimeout(900);   // no profile yet: the floppy asks for a name
  ok(await label() === 'Uhr' && !(await dirty()), 'floppy without a profile saves as new: "Uhr" chosen, clean');
  let st = await stored();
  ok(st.length === 1 && st[0].layout.image === images[0] && st[0].layout.zoom === 1.5 && st[0].layout.overlays.length === 1, 'stored: picture, zoom 1.5, one overlay');

  // change -> dot; floppy saves into "Uhr"
  await zoomTo(2); await p.waitForTimeout(300);
  ok(await dirty(), 'a change marks the floppy as unsaved');
  await p.click('[data-lp-save]'); await p.waitForTimeout(900);
  st = await stored();
  ok(!(await dirty()) && st[0].layout.zoom === 2, 'floppy saves the change into the profile');

  // 2: other picture, no overlays -> "Speichern unter" "Schlicht"
  await p.click(`[data-img="${images[1]}"]`); await p.waitForTimeout(900);
  await p.click('.lov-x'); await p.waitForTimeout(200);   // remove the clock
  answer = 'Schlicht'; await p.click('[data-lp-menu]'); await p.click('[data-lp-saveas]'); await p.waitForTimeout(900);
  ok(await label() === 'Schlicht' && JSON.stringify(await menuItems()) === '["Uhr","Schlicht"]', 'save as: second profile "Schlicht" listed');

  // switch back to "Uhr": picture, zoom and overlay come back
  await p.click('[data-lp-menu]'); await p.click('[data-lp-load="Uhr"]'); await p.waitForTimeout(1200);
  ok(await label() === 'Uhr' && await p.$eval('[data-img][aria-pressed="true"]', (e) => e.dataset.img) === images[0]
    && Math.abs(+(await p.locator('[data-zoom]').inputValue()) - 2) < 0.001 && await p.locator('.lov-chip').count() === 1 && !(await dirty()),
    'switching to "Uhr" restores picture, zoom 200 % and the clock');

  // replace an existing name asks and replaces
  answer = 'Schlicht'; await p.click('[data-lp-menu]'); await p.click('[data-lp-saveas]'); await p.waitForTimeout(900);
  st = await stored();
  ok(st.length === 2 && st.find((x) => x.name === 'Schlicht').layout.image === images[0], 'save as an existing name replaces it (after asking)');

  // reload: still there
  await open();
  ok(JSON.stringify(await menuItems()) === '["Uhr","Schlicht"]', 'profiles are still there after a reload');

  // delete
  await p.click('[data-lp-menu]'); await p.click('[data-lp-load="Schlicht"]'); await p.waitForTimeout(900);
  await p.click('[data-lp-menu]'); await p.click('[data-lp-del]'); await p.waitForTimeout(900);
  ok(JSON.stringify(await menuItems()) === '["Uhr"]' && (await stored()).length === 1, 'delete removes the profile');

  // keyboard: Escape closes the menu
  await p.click('[data-lp-menu]'); await p.keyboard.press('Escape'); await p.waitForTimeout(150);
  ok(await p.$eval('.lp-menu .menu', (m) => m.hidden), 'Escape closes the profile menu');
  for (const w of [1100, 1920]) { await p.setViewportSize({ width: w, height: 1000 }); await p.waitForTimeout(300); ok(!await p.evaluate(() => document.documentElement.scrollWidth > innerWidth), `no overflow at ${w}`); }
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
  await fetch(B + '/__reset', { method: 'POST' }).catch(() => {});
})();
