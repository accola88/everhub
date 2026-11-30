const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
// Keyboard lighting: saving colours, staging the effect and speed until Save,
// temperature effects fit the dock height, the effect menu opens downwards.  node kbsave.js   (test devserver on 27014)
const { pickFx, curFx } = require('./fxsel');
const { chromium } = require('playwright-core');
const B = process.env.TEST_BASE || 'http://127.0.0.1:27014';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  await fetch(B + '/__reset', { method: 'POST' }).catch(() => {});
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  const writes = []; p.on('request', (r) => { if (r.method() !== 'GET') writes.push([r.method(), r.url().replace(B, ''), r.postData() || '']); });
  await p.goto(B + '/ui/#/d/' + REAL_K100 + '/light', { waitUntil: 'networkidle' }); await p.waitForTimeout(1000);
  const dirty = () => p.$eval('[data-ksave-now]', (e) => e.classList.contains('dirty')).catch(() => null);

  // custom colours: apply a colour to Q -> floppy dirty, save -> clean, effect stays "keyboard"
  if (await curFx(p) !== 'keyboard') {
    await pickFx(p, 'keyboard');
    await p.locator('[data-ksave-now].dirty').click();
    await p.locator('[data-ksave-now]:not(.dirty)').waitFor();
  }
  ok(await dirty() === false, 'floppy is shown and clean before any change');
  await p.evaluate(() => document.querySelector('[data-kbhost]').shadowRoot.querySelector('[aria-label="Q"]').dispatchEvent(new MouseEvent('click', { bubbles: true })));
  await p.waitForTimeout(400);
  await p.locator('[data-kd-paint] [data-cdot]').nth(1).click(); await p.waitForTimeout(900);
  ok(await dirty() === true, 'after colouring Q the floppy shows unsaved changes');
  ok(await curFx(p) === 'keyboard', 'effect stays "custom" after colouring');
  writes.length = 0;
  await p.locator('[data-ksave-now]').click(); await p.waitForTimeout(700);
  ok(writes.some(([m, u, d]) => u === '/api/keyboard/profile/save' && /"new":false/.test(d)), 'floppy saves the colour profile');
  ok(await dirty() === false, 'floppy is clean again after saving');

  // Both the selection and the speed update the preview before any write.
  writes.length = 0;
  await pickFx(p, 'rainbow');
  await p.locator('[data-ksave-now].dirty').waitFor();
  await p.waitForFunction(() => [...document.querySelector('[data-kbhost]')?.shadowRoot?.querySelectorAll('[data-key]') || []]
    .some((key) => key.style.getPropertyValue('--kc').startsWith('rgb(')));
  const sl = p.locator('[data-fx-speed]');
  await sl.evaluate((e) => { e.value = '3'; e.dispatchEvent(new Event('input', { bubbles: true })); });
  await p.waitForTimeout(700);
  const rgbWrites = () => writes.filter(([, url]) => ['/api/color', '/api/color/change'].includes(url));
  ok(!rgbWrites().length && await dirty(), 'preview and speed make no RGB write before Save');
  await p.locator('[data-ksave-now]').click();
  await p.locator('[data-ksave-now]:not(.dirty):enabled').waitFor();
  const [[method, url, data] = [], [, effectUrl, effectData] = []] = rgbWrites();
  ok(rgbWrites().length === 2 && method === 'PUT' && url === '/api/color/change' && JSON.parse(data).speed === 8
    && effectUrl === '/api/color' && JSON.parse(effectData).profile === 'rainbow', 'Save stores speed first, then activates rainbow');
  await p.reload({ waitUntil: 'networkidle' }); await p.waitForTimeout(900);
  ok(await curFx(p) === 'rainbow' && await p.locator('[data-fx-speed]').inputValue() === '3', 'effect and speed persist after reload');

  // temperature effects keep the dock height
  const h0 = (await p.locator('.kb-toolbar').boundingBox()).height;
  for (const fx of ['cpu-temperature', 'gpu-temperature']) {
    await pickFx(p, fx); await p.waitForTimeout(700);
    const h = (await p.locator('.kb-toolbar').boundingBox()).height;
    ok(Math.abs(h - h0) < 2, `${fx}: dock height ${h.toFixed(1)} = ${h0.toFixed(1)}`);
  }
  ok(await p.$$eval('.kd-fx .fx-tval', (l) => l.length === 3 && l.every((v) => v.querySelector('input') && v.querySelector('.u')?.textContent === '°C')), 'each temperature box holds its value and the °C');
  // spinner / flickering: a note says the speed hardly shows; other effects have none; the dock keeps its height
  for (const [fx, want] of [['spinner', true], ['flickering', true], ['rainbow', false]]) {
    await pickFx(p, fx); await p.waitForTimeout(700);
    const note = await p.$('.kd-fx .fx-note');
    const h = (await p.locator('.kb-toolbar').boundingBox()).height;
    ok(!!note === want && Math.abs(h - h0) < 2, `${fx}: speed note ${want ? 'shown' : 'not shown'}, dock height ${h.toFixed(1)}`);
  }
  await pickFx(p, 'rainbow'); await p.waitForTimeout(500);

  // effect menu in a short window: opens below the button, stays inside the window, scrolls; keys work
  await p.setViewportSize({ width: 1280, height: 720 }); await p.waitForTimeout(500);
  await p.click('[data-kfxmenu]'); await p.waitForTimeout(250);
  const btn = await p.locator('[data-kfxmenu]').boundingBox(), menu = await p.locator('.kd-fxmenu .menu').boundingBox();
  ok(menu.y >= btn.y + btn.height, `menu opens downwards (button bottom ${Math.round(btn.y + btn.height)}, menu top ${Math.round(menu.y)})`);
  ok(menu.y + menu.height <= 720, `menu stays inside the window (bottom ${Math.round(menu.y + menu.height)})`);
  ok(await p.$eval('.kd-fxmenu .menu', (m) => m.scrollHeight > m.clientHeight), 'long list scrolls inside the menu');
  ok(await p.evaluate(() => document.activeElement?.dataset.kfx) === 'rainbow', 'current effect has the focus');
  await p.keyboard.press('ArrowDown'); const next = await p.evaluate(() => document.activeElement?.dataset.kfx);
  await p.keyboard.press('Escape'); await p.waitForTimeout(200);
  ok(next && next !== 'rainbow' && await p.$eval('.kd-fxmenu .menu', (m) => m.hidden), 'arrow keys move, Esc closes');
  await p.click('[data-kfxmenu]'); await p.mouse.click(20, 700); await p.waitForTimeout(200);
  ok(await p.$eval('.kd-fxmenu .menu', (m) => m.hidden), 'a click outside closes the menu');
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
  await fetch(B + '/__reset', { method: 'POST' }).catch(() => {});
  process.exitCode = fails ? 1 : 0;
})();
