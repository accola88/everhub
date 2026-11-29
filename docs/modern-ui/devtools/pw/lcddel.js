const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
// LCD pictures: × deletes an uploaded picture (file and list), the Animation background is refused.
// node lcddel.js <a gif file>   (test devserver 27014 with its own LCD harness 27016)
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27014';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  const file = process.argv[2];
  if (!file) { console.log('usage: node lcddel.js <gif file named Wegwerf.gif>'); process.exit(2); }
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1100 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  let dialogs = 0; p.on('dialog', (d) => { dialogs++; d.accept(); });
  const list = async () => (await (await fetch(B + '/api/ui/lcd/images')).json()).data.map((i) => i.name);
  const lastToast = () => p.$$eval('.toast, [role=status]', (l) => l.map((e) => e.textContent.trim()).filter(Boolean).at(-1) || '');
  await p.goto(B + '/ui/#/d/' + REAL_HUB + '/lcd', { waitUntil: 'load' }); await p.waitForTimeout(1800);
  await p.click('[data-mode="10"]'); await p.waitForTimeout(1500);
  await p.locator('[data-upload]').setInputFiles(file); await p.waitForTimeout(3000);
  ok((await list()).includes('Wegwerf'), 'upload: "Wegwerf" is there');

  await p.hover('.thumb:has([data-img="Wegwerf"])'); await p.waitForTimeout(200);
  ok(await p.$eval('[data-img-del="Wegwerf"]', (e) => getComputedStyle(e).opacity === '1'), '× shows on hover');
  await p.click('[data-img-del="Wegwerf"]'); await p.waitForTimeout(1500);
  ok(dialogs === 1 && !(await list()).includes('Wegwerf'), 'after asking, the picture is deleted');
  ok(await p.$eval('[data-img][aria-pressed="true"]', (e) => e.dataset.img) !== 'Wegwerf', 'another picture is chosen');
  ok(/Wegwerf/.test(await lastToast()), 'a message confirms it');

  await p.hover('.thumb:has([data-img="concentric"])'); await p.click('[data-img-del="concentric"]'); await p.waitForTimeout(1200);
  ok((await list()).includes('concentric') && /Animation/.test(await lastToast()), 'the Animation background cannot be deleted');
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
})();
