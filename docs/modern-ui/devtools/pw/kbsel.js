const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
// Keyboard lighting selection: a second click deselects (key, "All", "Row").  node kbsel.js
const { chromium } = require('playwright-core');
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light', { waitUntil: 'load' }); await p.waitForTimeout(2200);
  const key = (name) => p.evaluate((n) => document.querySelector('[data-kbhost]').shadowRoot.querySelector(`[aria-label="${n}"]`).dispatchEvent(new MouseEvent('click', { bubbles: true })), name);
  const sel = () => p.evaluate(() => document.querySelector('[data-kbhost]').shadowRoot.querySelectorAll('.sel').length);
  const text = () => p.$eval('[data-kd-seltext]', (e) => e.textContent.trim());
  await key('Q'); await p.waitForTimeout(500);
  ok(await sel() === 1 && await text() === 'Q', 'click selects Q, the dock says "Q"');
  await key('Q'); await p.waitForTimeout(500);
  ok(await sel() === 0, 'second click on Q deselects it');
  await p.click('[data-ksel="all"]'); await p.waitForTimeout(600);
  ok(await sel() > 100, 'All selects every key');
  await p.click('[data-ksel="all"]'); await p.waitForTimeout(600);
  ok(await sel() === 0, 'second click on All deselects everything');
  await key('A'); await p.waitForTimeout(400);
  await p.click('[data-ksel="row"]'); await p.waitForTimeout(600);
  const n = await sel();
  ok(n > 5, `Row selects the row of A (${n})`);
  await p.click('[data-ksel="row"]'); await p.waitForTimeout(600);
  ok(await sel() < n, 'second click on Row takes the row out again');
  // key assignment: a second click on the chosen key leaves no key chosen, the controls wait for a key
  await p.goto('http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/keys', { waitUntil: 'load' }); await p.waitForTimeout(2200);
  await key('A'); await p.waitForTimeout(700);
  ok(await p.$eval('.kd-kbd', (e) => e.textContent.trim()) === 'A', 'assignment: A chosen');
  await key('A'); await p.waitForTimeout(700);
  ok(await p.$eval('.kd-kbd', (e) => e.textContent.trim()) === '–' && await sel() === 0, 'assignment: second click on A leaves no key chosen');
  ok(await p.$eval('[data-a-save]', (b) => !!b.closest('[inert]')), 'assignment: save waits for a key');
  await key('B'); await p.waitForTimeout(700);
  ok(await p.$eval('.kd-kbd', (e) => e.textContent.trim()) === 'B' && !await p.$eval('[data-a-save]', (b) => !!b.closest('[inert]')), 'assignment: choosing B enables it again');
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
})();
