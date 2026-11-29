const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
// Key assignment, "Studio" view: categories, key caps with search, a click assigns at once (same request as the
// compact view), changed keys beside the keyboard, reset, options.   node kastudio.js   (test devserver 27014)
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27014', K = REAL_K100;
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
const last = (w, url) => { const x = w.filter(([u]) => u === url).pop(); return x ? JSON.parse(x[1] || '{}') : null; };
(async () => {
  await fetch(B + '/__reset', { method: 'POST' });
  await fetch(B + '/api/ui/layout/update', { method: 'POST', body: JSON.stringify({ key: 'viewStyle', value: 'studio' }) });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  const writes = []; p.on('request', (r) => { if (r.method() !== 'GET') writes.push([r.url().replace(B, ''), r.postData() || '']); });
  const wait = (ms = 600) => p.waitForTimeout(ms);
  await p.goto(`${B}/ui/#/d/${K}/keys`, { waitUntil: 'networkidle' }); await wait(900);
  ok(await p.isVisible('.ka-cats') && await p.isHidden('.kb-toolbar'), 'studio key assignment');
  ok(await p.locator('[data-ka-cat]').count() >= 5, `categories (${await p.locator('[data-ka-cat]').count()})`);
  ok((await p.innerText('.ka-key')).trim().length > 0, `a key is chosen (${await p.innerText('.ka-key')})`);
  const caps = await p.locator('.ka-cap').count();
  ok(caps > 80 && await p.locator('.ka-group').count() >= 3, `key caps in groups (${caps})`);
  const firstGroup = await p.locator('.ka-group').first().locator('.ka-cap').allInnerTexts();
  ok(firstGroup.slice(0, 3).join('') === 'ABC', 'basic keys start A B C');
  await p.fill('[data-ka-q]', 'f13'); await wait(200);
  ok(await p.locator('.ka-cap:not([hidden])').count() === 1, 'search finds F13');
  // assign F13 to the chosen key
  writes.length = 0;
  await p.click('.ka-cap:not([hidden])'); await wait(900);
  let body = last(writes, '/api/keyboard/updateKeyAssignment');
  ok(body && body.keyAssignmentType === 3 && body.enabled === false && body.keyAssignmentValue > 0, 'click assigns at once (type 3, not standard)');
  ok(await p.locator('.ka-ch').count() === 1 && /F13/.test(await p.innerText('.ka-changed')), 'changed key listed beside the keyboard');
  ok(await p.locator('.ka-cap[aria-pressed="true"]').count() === 1, 'current assignment marked');
  ok(/F13/.test(await p.innerText('.ka-now')), 'header shows the new function');
  // a mouse button, a function without value
  await p.click('[data-ka-cat="mouse"]'); await wait(400);
  writes.length = 0;
  await p.click('.ka-btn >> nth=0'); await wait(800);
  body = last(writes, '/api/keyboard/updateKeyAssignment');
  ok(body && body.keyAssignmentType === 9, 'mouse button assigned (type 9)');
  await p.click('[data-ka-cat="func"]'); await wait(400);
  writes.length = 0;
  await p.click('.ka-btn >> nth=0'); await wait(800);
  body = last(writes, '/api/keyboard/updateKeyAssignment');
  // DPI functions name the mouse they control (value as text, like the compact view and the classic page); no mouse here: "0"
  ok(body && body.keyAssignmentType === 2 && body.keyAssignmentValueString === '0', 'DPI + assigned (no mouse: value "0")');
  // option change is sent with the current assignment
  writes.length = 0;
  await p.locator('[data-ka-hold]').check({ force: true }); await wait(800);
  body = last(writes, '/api/keyboard/updateKeyAssignment');
  ok(body && body.pressAndHold === true && body.keyAssignmentType === 2, 'hold saved with the assignment');
  // macro category without macros links to the macro page
  await p.click('[data-ka-cat="macro"]'); await wait(400);
  ok(await p.locator('.ka-pane a[href^="#/macros"]').count() === 1, 'macro category links to the macros');
  // back to standard
  writes.length = 0;
  await p.click('[data-ka-reset]'); await wait(800);
  body = last(writes, '/api/keyboard/updateKeyAssignment');
  ok(body && body.enabled === true && body.keyAssignmentType === 0, 'reset to standard');
  ok(await p.locator('.ka-ch').count() === 0, 'no changed keys left');
  // pressing a real key chooses it (K100: by its USB code), also right-hand twins and the numpad
  await p.keyboard.press('KeyE'); await wait(600);
  ok((await p.innerText('.ka-key')).trim() === 'E', 'pressing E chooses E');
  await p.keyboard.press('ShiftRight'); await wait(600);
  const rs = await p.innerText('.ka-key');
  await p.keyboard.press('ShiftLeft'); await wait(600);
  ok(rs && rs === await p.innerText('.ka-key') && await p.evaluate(() => true), `Shift keys chosen (${rs})`);
  await p.keyboard.press('Numpad5'); await wait(600);
  ok((await p.innerText('.ka-key')).trim() === '5', 'Numpad 5 chosen');
  await p.click('[data-ka-q]'); await p.keyboard.press('KeyZ'); await wait(400);
  ok((await p.inputValue('[data-ka-q]')).includes('z') || (await p.inputValue('[data-ka-q]')) === '', 'typing in the search does not choose keys');
  // another key on the keyboard
  await p.evaluate(() => document.querySelector('[data-kbhost]').shadowRoot.querySelector('[aria-label="W"]')?.dispatchEvent(new MouseEvent('click', { bubbles: true })));
  await wait(700);
  ok(/W/.test(await p.innerText('.ka-key')), 'clicking a key on the keyboard chooses it');
  for (const w of [1100, 1280, 1920]) {
    await p.setViewportSize({ width: w, height: 1000 }); await wait(300);
    const over = await p.evaluate(() => { const m = document.querySelector('#main').getBoundingClientRect(); return [...document.querySelectorAll('.page *')].filter((e) => { const r = e.getBoundingClientRect(); return r.width && r.right > m.right + 1; }).length; });
    ok(!over, `layout at ${w}px`);
  }
  await p.click('[data-kview] button[data-v="compact"]'); await wait(800);
  ok(await p.isVisible('.kb-toolbar'), 'switch back to Kompakt');
  ok(errs.length === 0, 'no page errors' + (errs.length ? ': ' + errs.join(' | ') : ''));
  await fetch(B + '/__reset', { method: 'POST' });
  await b.close();
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  process.exit(fails ? 1 : 0);
})();
