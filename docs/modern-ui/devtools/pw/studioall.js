// Studio view on every keyboard driver (fake devices of the test server with DEVFAKES, port 27015):
// tiles + symbols, settings column, profiles column, no overflow, no page errors.   node studioall.js
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27015';
let fails = 0;
const ok = (c, m) => { if (!c) { console.log('FAIL ' + m); fails++; } };
(async () => {
  await fetch(B + '/__reset', { method: 'POST' });
  await fetch(B + '/api/ui/layout/update', { method: 'POST', body: JSON.stringify({ key: 'viewStyle', value: 'studio' }) });
  const devs = ((await (await fetch(B + '/api/ui/devices')).json()).data || []).filter((d) => d.category === 'keyboard');
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1280, height: 900 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  const kinds = {};
  for (const d of devs) {
    errs.length = 0;
    await p.goto(`${B}/ui/#/d/${encodeURIComponent(d.serial)}/light`, { waitUntil: 'networkidle' }); await p.waitForTimeout(500);
    const r = await p.evaluate(() => {
      const main = document.querySelector('#main').getBoundingClientRect();
      const tiles = [...document.querySelectorAll('[data-kfxtile]')];
      return {
        studio: !!document.querySelector('.ks-bottom'), offline: !!document.querySelector('.empty-note'),
        tiles: tiles.length, icons: tiles.filter((t) => t.querySelector('svg.fxi')).length,
        checked: tiles.filter((t) => t.getAttribute('aria-checked') === 'true').length,
        settings: !!document.querySelector('.ks-set [data-kd-paint], .ks-set [data-fxcard], .ks-set .kd-note'),
        side: !!document.querySelector('.ks-profiles'), kb: !!document.querySelector('[data-kbhost]'),
        over: [...document.querySelectorAll('.page *')].filter((e) => { const x = e.getBoundingClientRect(); return x.width && x.right > main.right + 1; }).length,
        clipped: tiles.filter((t) => t.querySelector('.ks-tl').scrollHeight > t.querySelector('.ks-tl').clientHeight + 2).length
      };
    });
    const name = `${d.product} (${d.serial})`;
    if (r.offline) { kinds.offline = (kinds.offline || 0) + 1; continue; }
    ok(r.studio && r.kb, `${name}: studio page with keyboard`);
    ok(r.tiles > 0 && r.icons === r.tiles, `${name}: ${r.tiles} tiles, ${r.icons} with symbol`);
    ok(r.checked === 1, `${name}: one effect marked (${r.checked})`);
    ok(r.settings, `${name}: settings column`);
    ok(!r.over, `${name}: ${r.over} elements overflow`);
    ok(!errs.length, `${name}: page errors ${errs.join(' | ')}`);
    const k = r.side ? 'with profile column' : 'without profile column'; kinds[k] = (kinds[k] || 0) + 1;
  }
  // key assignment in studio on every keyboard that has it
  let withKeys = 0;
  for (const d of devs) {
    if (!(d.methods || []).includes('UpdateDeviceKeyAssignment')) continue;
    errs.length = 0;
    await p.goto(`${B}/ui/#/d/${encodeURIComponent(d.serial)}/keys`, { waitUntil: 'networkidle' }); await p.waitForTimeout(500);
    const r = await p.evaluate(() => {
      const main = document.querySelector('#main').getBoundingClientRect();
      return { offline: !!document.querySelector('.empty-note'), cats: document.querySelectorAll('[data-ka-cat]').length, pane: !!document.querySelector('.ka-pane'),
        caps: document.querySelectorAll('.ka-cap').length, key: document.querySelector('.ka-key')?.textContent || '',
        over: [...document.querySelectorAll('.page *')].filter((e) => { const x = e.getBoundingClientRect(); return x.width && x.right > main.right + 1; }).length };
    });
    if (r.offline) continue;
    withKeys++;
    const name = `${d.product} (${d.serial}) keys`;
    ok(r.cats > 0 && r.pane, `${name}: ${r.cats} categories`);
    ok(r.caps > 0 || !r.cats, `${name}: key caps (${r.caps})`);
    ok(!r.over, `${name}: ${r.over} elements overflow`);
    ok(!errs.length, `${name}: page errors ${errs.join(' | ')}`);
  }
  console.log(`${devs.length} keyboards`, JSON.stringify(kinds), `key assignment on ${withKeys}`);
  await fetch(B + '/__reset', { method: 'POST' });
  await b.close();
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  process.exit(fails ? 1 : 0);
})();
