// RGB cluster page (#/cluster): band = all member LEDs, effect/brightness/effect settings go to the "cluster" device,
// members leave and join, lighting pages link to it.   node clact.js   (test devserver 27014)
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27014';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
const body = (w, url) => { const x = w.filter(([, u]) => u === url).pop(); return x ? JSON.parse(x[2] || '{}') : null; };

(async () => {
  await fetch(B + '/__reset', { method: 'POST' });
  const cl = (await (await fetch(B + '/api/devices/cluster')).json()).device;
  const total = cl.Controllers.reduce((s, c) => s + c.LedChannels, 0);
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  const writes = []; p.on('request', (r) => { if (r.method() !== 'GET') writes.push([r.method(), r.url().replace(B, ''), r.postData() || '']); });
  const go = async () => { await p.goto(B + '/ui/#/cluster', { waitUntil: 'networkidle' }); await p.waitForTimeout(700); };

  await p.goto(B + '/ui/#/', { waitUntil: 'networkidle' });
  await p.click('#nav a[href="#/cluster"]'); await p.waitForTimeout(700);
  ok(/#\/cluster$/.test(p.url()) && await p.locator('#nav a[href="#/cluster"][aria-current="page"]').count() === 1, 'sidebar opens the cluster page and marks it');
  ok(await p.locator('.cl-led').count() === total, `band has every cluster LED (${total})`);
  ok(await p.locator('.cl-group').count() === new Set(cl.Controllers.map((c) => c.Serial.replace(/-\d+$/, ''))).size, 'one group per member device (memory modules together)');

  // effect for the cluster
  writes.length = 0;
  await p.selectOption('[data-clfx]', 'rainbow'); await p.waitForTimeout(900);
  const fx = body(writes, '/api/color');
  ok(fx && fx.deviceId === 'cluster' && fx.channelId === 0 && fx.profile === 'rainbow', 'effect sends /api/color for "cluster"');
  ok(await p.inputValue('[data-clfx]') === 'rainbow', 'page shows the new effect');
  const c1 = await p.locator('.cl-led').nth(0).evaluate((e) => e.style.background);
  await p.waitForTimeout(600);
  const c2 = await p.locator('.cl-led').nth(0).evaluate((e) => e.style.background);
  const cMid = await p.locator('.cl-led').nth(Math.floor(total / 2)).evaluate((e) => e.style.background);
  ok(!!c1 && c1 !== c2, 'band animates');
  ok(c2 !== cMid, 'colours spread over the band');

  // effect settings card writes the cluster RGB profile
  writes.length = 0;
  await p.locator('[data-fx-speed]').evaluate((e) => { e.value = 3; e.dispatchEvent(new Event('input', { bubbles: true })); }); await p.waitForTimeout(900);
  const ch = writes.filter(([, u]) => u === '/api/color/change').pop();
  ok(ch && JSON.parse(ch[2]).deviceId === 'cluster' && JSON.parse(ch[2]).profile === 'rainbow', 'speed saved in the cluster profile');

  // brightness
  writes.length = 0;
  await p.locator('[data-clbright]').evaluate((e) => { e.value = 60; e.dispatchEvent(new Event('input', { bubbles: true })); }); await p.waitForTimeout(700);
  const br = body(writes, '/api/brightness/gradual');
  ok(br && br.deviceId === 'cluster' && br.brightness === 60, 'brightness sends /api/brightness/gradual for "cluster"');

  // members: memory leaves, then joins again
  const mem = cl.Controllers.find((c) => /-\d+$/.test(c.Serial));
  if (mem) {
    const serial = mem.Serial.replace(/-\d+$/, '');
    writes.length = 0;
    await p.click(`[data-cl-leave="${serial}"]`); await p.waitForTimeout(1200);
    ok(body(writes, '/api/color/setCluster')?.mode === 0 && body(writes, '/api/color/setCluster')?.deviceId === serial, 'remove sends setCluster mode 0');
    ok(await p.locator(`[data-cl-join="${serial}"]`).count() === 1, 'removed device is offered to join again');
    ok(await p.locator('.cl-led').count() === total - cl.Controllers.filter((c) => c.Serial.startsWith(serial + '-')).reduce((s, c) => s + c.LedChannels, 0), 'band without its LEDs');
    writes.length = 0;
    await p.click(`[data-cl-join="${serial}"]`); await p.waitForTimeout(1200);
    ok(body(writes, '/api/color/setCluster')?.mode === 1, 'add sends setCluster mode 1');
    ok(await p.locator(`[data-cl-leave="${serial}"]`).count() === 1, 'device is a member again');
  }

  // lighting page of a member links to the cluster page
  const hub = cl.Controllers.find((c) => !/-\d+$/.test(c.Serial));
  if (hub) {
    await p.goto(`${B}/ui/#/d/${hub.Serial}/light`, { waitUntil: 'networkidle' }); await p.waitForTimeout(700);
    await p.click('.cluster-note a[href="#/cluster"]'); await p.waitForTimeout(700);
    ok(/#\/cluster$/.test(p.url()), 'cluster banner opens the cluster page');
  }

  for (const w of [1100, 1280, 1440, 1920]) {
    await p.setViewportSize({ width: w, height: 900 }); await go();
    const over = await p.evaluate(() => {
      const main = document.querySelector('#main').getBoundingClientRect();
      const out = [...document.querySelectorAll('.page *')].filter((e) => { const r = e.getBoundingClientRect(); return r.width && r.right > main.right + 1; }).length;
      const cut = [...document.querySelectorAll('.cl-cap b, .cl-cap span')].filter((e) => e.scrollWidth > e.clientWidth + 1).length;
      return out + cut;
    });
    ok(!over, `layout at ${w}px`);
  }
  ok(errs.length === 0, 'no page errors' + (errs.length ? ': ' + errs.join(' | ') : ''));
  await fetch(B + '/__reset', { method: 'POST' });
  await b.close();
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  process.exit(fails ? 1 : 0);
})();
