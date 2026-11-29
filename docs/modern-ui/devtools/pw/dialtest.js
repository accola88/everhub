const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
// Control dial page: K100 dial with a line-art swirl, colour at the function's dot (live in the ring), floppy with unsaved dot,
// save, choose a function by click and keys.  node dialtest.js   (devserver with fakes on 27015)
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27015';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  await fetch(B + '/__reset', { method: 'POST' }).catch(() => {});
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  const writes = []; p.on('request', (r) => { if (r.method() !== 'GET') writes.push([r.url().replace(B, ''), r.postData() || '']); });
  await p.goto(B + '/ui/#/d/' + REAL_K100 + '/dial', { waitUntil: 'networkidle' }); await p.waitForTimeout(900);

  const rows = await p.locator('[data-dial]').count();
  ok(await p.locator('.dial-arm').count() === 6 && await p.locator('.dial-arm').evaluateAll((l) => l.every((x) => !/L/.test(x.getAttribute('d')))), 'swirl: 6 smooth arms (curves only)');
  const kc = () => p.locator('[data-ring]').evaluate((e) => e.style.getPropertyValue('--kc'));
  const dotOf = (row) => p.locator('[data-dial]').nth(row).locator('[data-dcol]').inputValue();
  const selRow = () => p.locator('[data-dial]').evaluateAll((l) => l.findIndex((r) => r.classList.contains('sel')));
  ok(await kc() === await dotOf(await selRow()), 'swirl and ring have the colour of the active function');
  ok(!await p.$('.dial-art > path'), 'no housing arc above the dial');
  ok(await p.locator('[data-dsave]').evaluate((e) => !e.classList.contains('dirty')), 'floppy clean at start');

  // pick a colour at the second function's dot: dot + arm change, no function switch, floppy dirty
  const id = await p.locator('[data-dial]').nth(1).getAttribute('data-dial');
  writes.length = 0;
  await p.locator(`[data-dcol="${id}"]`).evaluate((i) => { i.value = '#00ff00'; i.dispatchEvent(new Event('input', { bubbles: true })); });
  await p.waitForTimeout(300);
  ok(await p.locator(`[data-dcol="${id}"]`).evaluate((i) => i.parentElement.style.background.replace(/\s/g, '')) === 'rgb(0,255,0)', 'dot shows the new colour');
  ok(!writes.length, 'nothing is sent before saving');
  ok(await p.locator('[data-dsave]').evaluate((e) => e.classList.contains('dirty')), 'floppy shows unsaved changes');
  ok(await p.locator('[data-dial].sel').getAttribute('data-dial') !== id, 'clicking the dot did not switch the function');

  // the active function's colour also colours the ring
  const cur = await p.locator('[data-dial].sel').getAttribute('data-dial');
  await p.locator(`[data-dcol="${cur}"]`).evaluate((i) => { i.value = '#ff00ff'; i.dispatchEvent(new Event('input', { bubbles: true })); });
  await p.waitForTimeout(200);
  ok(await p.locator('[data-ring]').evaluate((g) => g.style.getPropertyValue('--kc')) === '#ff00ff', 'swirl and ring follow a new colour of the active function');

  // switching the function keeps the unsaved colours
  await p.locator('[data-dial]').nth(3).locator('.name').click(); await p.waitForTimeout(900);
  ok(writes.some(([u, d]) => u === '/api/keyboard/dial' && /"keyboardControlDial":/.test(d)), 'click on a row chooses the function');
  ok(await selRow() === 3 && await kc() === await dotOf(3), 'swirl and ring change to the colour of the newly chosen function');
  ok(await p.locator('[data-dsave]').evaluate((e) => e.classList.contains('dirty')) && await p.locator(`[data-dcol="${id}"]`).inputValue() === '#00ff00', 'unsaved colours survive the function switch');

  // save: all colours sent, floppy clean again
  writes.length = 0;
  await p.click('[data-dsave]'); await p.waitForTimeout(900);
  const w = writes.find(([u]) => u === '/api/keyboard/dial/setColors');
  const z = w ? JSON.parse(w[1]).colorZones : {};
  ok(w && z[id]?.green === 255 && z[id]?.red === 0 && z[cur]?.red === 255 && z[cur]?.blue === 255 && Object.keys(z).length === rows, 'floppy sends all dial colours with the changes');
  ok(await p.locator('[data-dsave]').evaluate((e) => !e.classList.contains('dirty')), 'floppy clean after saving');

  // keys: arrows move between functions, Enter chooses
  await p.locator('[data-dial].sel').focus(); await p.keyboard.press('ArrowDown');
  const f = await p.evaluate(() => document.activeElement?.dataset.dial);
  writes.length = 0; await p.keyboard.press('Enter'); await p.waitForTimeout(800);
  ok(f && writes.some(([u, d]) => u === '/api/keyboard/dial' && d.includes(`"keyboardControlDial":${f}`)), 'arrow + Enter choose a function');

  for (const vw of [1100, 1920]) {
    await p.setViewportSize({ width: vw, height: 900 }); await p.waitForTimeout(300);
    ok(!await p.evaluate(() => document.documentElement.scrollWidth > innerWidth), `no horizontal overflow at ${vw}`);
  }
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
  await fetch(B + '/__reset', { method: 'POST' }).catch(() => {});
})();
