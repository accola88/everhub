const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
// Overview test against the devserver with fake PSU + XC7 (DEVFAKES=1, port 27015)
const { chromium } = require('playwright-core');
const BASE = 'http://127.0.0.1:27015/ui/';
const OUT = process.argv[2] || '.';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message)); p.on('console', (m) => m.type() === 'error' && errs.push(m.text()));
  await fetch('http://127.0.0.1:27015/__reset', { method: 'POST' });
  await p.goto(BASE, { waitUntil: 'load' }); await p.waitForTimeout(2500);
  const groups = async () => p.$$eval('#main .group-head h2', (h) => h.map((x) => x.textContent.trim()));
  console.log('groups at start', await groups());
  ok((await groups()).length === 2, 'two dashboard devices at start (memory + hub)');
  ok(await p.$('#main .tile.add') !== null, 'add tile present');
  await p.screenshot({ path: `${OUT}/ov-start.png`, fullPage: true });

  // open menu
  await p.click('#main [data-ov-add]'); await p.waitForTimeout(400);
  const items = await p.$$eval('#main .ov-add .menu [data-ov-dev]', (bs) => bs.map((x) => [x.textContent.trim(), x.getAttribute('aria-checked')]));
  console.log('menu', items);
  ok(items.some(([n]) => n === 'HX1000i') && items.some(([n]) => n === 'XC7 ELITE LCD'), 'fake PSU + XC7 offered');
  ok(!items.some(([n]) => n === 'K100'), 'K100 not offered (no dashboard data, as in classic)');
  ok(items.filter(([, c]) => c === 'true').length === 2, 'two entries checked');
  await p.screenshot({ path: `${OUT}/ov-menu.png` });
  // escape closes
  await p.keyboard.press('Escape'); await p.waitForTimeout(150);
  ok(await p.$('#main .ov-add .menu') === null, 'Escape closes menu');

  // add PSU and XC7
  for (const n of ['HX1000i', 'XC7 ELITE LCD']) {
    await p.click('#main [data-ov-add]'); await p.waitForTimeout(300);
    await p.click(`#main .ov-add .menu [data-ov-dev]:has-text("${n}")`); await p.waitForTimeout(1500);
  }
  const g2 = await groups(); console.log('groups after add', g2);
  ok(g2.includes('HX1000i') && g2.includes('XC7 ELITE LCD'), 'PSU + XC7 groups shown');
  const psuTiles = await p.$$eval('#main [data-group="test-psu"] .tile[data-ch]', (t) => t.map((x) => x.innerText.replace(/\s+/g, ' ')));
  console.log('psu tiles', psuTiles);
  ok(psuTiles.length === 4, 'PSU: main + 3 rails (probes, fan, output skipped like classic)');
  const xc = await p.$$eval('#main [data-group="test-xc7"] .tile[data-ch]', (t) => t.map((x) => x.innerText.replace(/\s+/g, ' ')));
  console.log('xc7 tiles', xc); ok(xc.length === 1 && /°C/.test(xc[0]), 'XC7 single temperature tile');
  ok((await p.$eval('#main [data-group="test-xc7"] .g-label', (e) => e.textContent).catch(() => '')) === 'CPU Block', 'device label shown');
  await p.screenshot({ path: `${OUT}/ov-added.png`, fullPage: true });

  // liveness: PSU values change over time
  const snap = () => p.$$eval('#main [data-group="test-psu"] .t-rows .v', (v) => v.map((x) => x.textContent).join('|'));
  const s1 = await snap(); await p.waitForTimeout(4500); const s2 = await snap();
  ok(s1 !== s2, 'PSU values update live');
  const sysA = await p.$eval('#main [data-sys]', (e) => e.innerText); ok(/\d/.test(sysA), 'system cells have values');

  // remove memory
  await p.click('#main [data-ov-add]'); await p.waitForTimeout(300);
  await p.click('#main .ov-add .menu [data-ov-dev][aria-checked="true"]:has-text("Memory")'); await p.waitForTimeout(1500);
  const g3 = await groups(); console.log('groups after remove', g3); ok(!g3.includes('Memory'), 'memory removed');
  // click outside closes menu
  await p.click('#main [data-ov-add]'); await p.waitForTimeout(300);
  await p.mouse.click(5, 990); await p.waitForTimeout(200);
  ok(await p.$('#main .ov-add .menu') === null, 'outside click closes menu');

  // tile opens device page, exactly one navigation
  const tapped = await p.$$eval('#main [data-group="' + REAL_HUB + '"] .tile[data-ch]', (t) => t[3].dataset.ch);
  await p.click(`#main [data-group="${REAL_HUB}"] .tile[data-ch="${tapped}"]`); await p.waitForTimeout(800);
  ok(p.url().includes(`#/d/${REAL_HUB}/fans`), 'hub tile opens fans page');
  ok(await p.$eval('#main .fan-row.sel', (e) => e.dataset.ch).catch(() => null) === tapped, 'tapped fan is selected');
  await p.goBack(); await p.waitForTimeout(1500);

  // Fahrenheit (settings write is blocked by the devserver, the UI applies it for this session)
  await p.goto(BASE + '#/settings'); await p.waitForTimeout(800);
  await p.click('[data-unit] button[data-v="f"]'); await p.waitForTimeout(500);
  await p.goto(BASE + '#/'); await p.evaluate(() => 0); await p.waitForTimeout(2500);
  const fTxt = await p.$eval('#main', (e) => e.innerText);
  ok(/°F/.test(fTxt) && !/°C/.test(fTxt), 'all readings in °F after switching');
  await p.screenshot({ path: `${OUT}/ov-fahrenheit.png`, fullPage: true });
  await p.goto(BASE + '#/d/' + REAL_HUB + '/fans'); await p.waitForTimeout(1500);
  ok(/°F/.test(await p.$eval('#main', (e) => e.innerText)), 'fans page in °F too');
  await p.goto(BASE + '#/settings'); await p.waitForTimeout(600);
  await p.click('[data-unit] button[data-v="c"]'); await p.waitForTimeout(400);

  // widths: no horizontal scroll, no clipped group heads
  for (const w of [1100, 1280, 1440, 1920]) {
    await p.setViewportSize({ width: w, height: 1000 });
    await p.goto(BASE + '#/'); await p.waitForTimeout(1800);
    const issues = await p.evaluate(() => {
      const out = [], vw = document.documentElement.clientWidth;
      if (document.documentElement.scrollWidth > vw + 1) out.push('hscroll');
      document.querySelectorAll('#main .tile, #main .t-rows .v').forEach((el) => { if (el.scrollWidth > el.clientWidth + 1 && !el.classList.contains('t-name')) out.push('overflow ' + el.className + ' ' + el.textContent.trim().slice(0, 30)); });
      return out;
    });
    ok(!issues.length, `width ${w}: ${issues.join(', ') || 'clean'}`);
    await p.screenshot({ path: `${OUT}/ov-${w}.png`, fullPage: true });
  }
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
})();
