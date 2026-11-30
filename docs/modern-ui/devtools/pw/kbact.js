const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
// Keyboard families test against the devserver with fake keyboards (DEVFAKES=1, :27015).
const { pickFx, fxIds, fxNames, curFx } = require('./fxsel');
// Operates the family specific controls and checks the payloads against the classic pages.
const { chromium } = require('playwright-core');
const BASE = 'http://127.0.0.1:27015/ui/';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  await fetch('http://127.0.0.1:27015/__reset', { method: 'POST' });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  let reqs = [];
  p.on('request', (r) => { if (['POST', 'PUT', 'DELETE'].includes(r.method()) && !/getKeys?\/|getLedData|ui\/lcd/.test(r.url())) reqs.push({ u: r.url().replace('http://127.0.0.1:27015', ''), b: JSON.parse(r.postData() || '{}') }); });
  const open = async (hash) => { await p.goto(BASE + hash, { waitUntil: 'load' }); await p.waitForTimeout(1600); reqs = []; };
  const sent = (u) => reqs.filter((r) => r.u === u);
  const pick = async (sel, v) => { await p.selectOption(sel, v); await p.waitForTimeout(1000); };
  const pickK = async (v) => { await pickFx(p, v); await p.waitForTimeout(1000); };
  const clickKey = (name) => p.evaluate((n) => {
    const root = document.querySelector('[data-kbhost]').shadowRoot;
    const k = [...root.querySelectorAll('[data-key]')].find((x) => (x.getAttribute('title') || '').trim().toLowerCase() === n);
    k?.dispatchEvent(new MouseEvent('click', { bubbles: true, composed: true })); return !!k;
  }, name);
  const scopes = () => p.$$eval('#main [data-ksel]', (bs) => bs.map((x) => x.dataset.ksel));

  // 1. zone keyboard (K55): zone scopes, colour goes to the zone of the key
  await open('#/d/test-k55/light');
  ok(JSON.stringify(await scopes()) === '["all"]', 'K55: selection tool "all zones" (a click picks the zone of a key)');
  ok(await clickKey('w'), 'K55: key W clickable'); await p.waitForTimeout(900);
  ok(/Zone \d/.test(await p.$eval('[data-kd-seltext]', (e) => e.textContent)), 'K55: the dock names the zone');
  await p.evaluate(() => { const red = [...document.querySelectorAll('#main [data-kd-paint] [data-cdot]')].find((x) => { const m = /--c:\s*#([0-9a-f]{6})/i.exec(x.getAttribute('style') || ''); if (!m) return false; const v = parseInt(m[1], 16); return (v >> 16) > 200 && ((v >> 8) & 255) < 90 && (v & 255) < 90; }); red?.click(); });
  await p.waitForTimeout(1400);   // a click on a colour colours the selection (after the double-click window)
  const kc = sent('/api/keyboard/color')[0]?.b;
  ok(kc?.keyOption === 0 && kc?.color?.red > 200 && kc?.color?.green < 90, 'K55: zone colour sent ' + JSON.stringify(kc));
  const zoneCol = await (await fetch('http://127.0.0.1:27015/api/devices/test-k55')).json().then((r) => { const kb = r.device.DeviceProfile.Keyboards.default; return Object.values(kb.zones).filter((z) => z.color.red === kc?.color?.red && z.color.green === kc?.color?.green && z.color.blue === kc?.color?.blue).length; });
  ok(zoneCol === 1, 'K55: exactly one zone turned red (test view)');
  ok(!(await p.$$eval('#nav .sub-item[data-dev="test-k55"]', (s) => s.map((x) => x.dataset.sec))).includes('dial'), 'K55: no dial section');
  // 2. receiver keyboard (K100 AIR W): keyboard effects, one colour for all, sleep, auto brightness, no polling
  await open('#/d/test-k100airw/light');
  ok(JSON.stringify(await scopes()) === '[]', 'K100 AIR on receiver: no selection tools (always the whole keyboard)');
  const fxOpts = await fxNames(p);
  ok(fxOpts.includes('Tippen: Taste') && fxOpts.includes('Regenbogenwelle'), 'receiver: the keyboard\'s own effects offered');
  await pickK('rainbowwave');
  ok(!sent('/api/color').length && await p.isVisible('[data-ksave-now].dirty'), 'receiver: effect staged before Save');
  await p.click('[data-ksave-now]');
  await p.locator('[data-ksave-now]:not(.dirty):enabled').waitFor();
  ok(sent('/api/color')[0]?.b.channelId === 0 && sent('/api/color')[0]?.b.profile === 'rainbowwave', 'receiver: effect sent as classic');
  ok(!await p.$('#nav .sub-item[data-dev="test-k100airw"][data-sec="light"] .val'), 'receiver: navigation shows no effect next to "Lighting" (user wish)');
  ok(/Tastatur selbst/.test(await p.$eval('#main .kb-toolbar', (e) => e.innerText)), 'receiver: keyboard effect note instead of an editor');
  await open('#/d/test-k100airw/light');
  await pickK('keyboard');
  await p.click('[data-ksave-now]');
  await p.locator('[data-ksave-now]:not(.dirty):enabled').waitFor();
  reqs = [];
  await p.uncheck('[data-kauto]'); await p.waitForTimeout(900);
  ok(sent('/api/keyboard/autoBrightness')[0]?.b.autoBrightness === 0, 'auto brightness sent');
  await open('#/d/test-k100airw/device');
  await pick('[data-sleep]', '30');
  ok(sent('/api/keyboard/sleep')[0]?.b.sleepMode === 30, 'sleep timer sent');
  ok(!(await p.$$eval('#nav .sub-item[data-dev="test-k100airw"]', (s) => s.map((x) => x.dataset.sec))).includes('dial'), 'K100 AIR: no dial (driver has no dial options)');
  await open('#/d/test-k100airw/perf');
  ok(!await p.$('[data-poll]'), 'receiver: no polling rate');
  await open('#/d/test-k100airwu/perf');
  ok(!!await p.$('[data-poll]'), 'same keyboard on the cable: polling rate');
  await open('#/d/test-k100airwu/device');
  ok(!await p.$('[data-sleep]'), 'cable: no sleep timer');
  // 3. disconnected wireless keyboard
  await open('#/d/test-k57off/light');
  ok(/nicht mit dem Empfänger verbunden/.test(await p.$eval('#main', (e) => e.innerText)), 'disconnected keyboard says so');
  // 4. actuation (K70 MAX)
  await open('#/d/test-k70max/actuation');
  ok(await clickKey('d'), 'K70 MAX: key D clickable'); await p.waitForTimeout(900);
  await p.$eval('[data-ac-point]', (r) => { r.value = '20'; r.dispatchEvent(new Event('input', { bubbles: true })); });
  ok(/2,0 mm|2.0 mm/.test(await p.$eval('[data-ac-point] + output', (o) => o.textContent)), 'slider shows millimetres');
  await p.check('[data-ac-sec-on]'); await p.waitForTimeout(200);
  ok(!await p.$eval('[data-ac-sec-box]', (e) => e.hidden), 'second point fields appear');
  reqs = []; await p.click('[data-ac-save]'); await p.waitForTimeout(1200);
  const ac = sent('/api/keyboard/updateActuation')[0]?.b;
  ok(ac?.actuationPoint === 20 && ac?.enableSecondaryActuationPoint === true && ac?.actuationAllKeys === false && typeof ac?.keyIndex === 'number', 'actuation sent ' + JSON.stringify(ac));
  ok(await p.$eval('[data-ac-point]', (r) => r.value) === '20', 'actuation shown after save');
  // 5. Flash Tap (K70 MAX)
  await open('#/d/test-k70max/perf');
  await p.check('[data-ft-on]'); await pick('[data-ft-mode]', '2');
  const k1 = await p.$$eval('[data-ft-k1] option', (o) => o.find((x) => x.textContent.trim() === 'S')?.value);
  await pick('[data-ft-k1]', k1); reqs = [];
  await p.click('[data-ft-save]'); await p.waitForTimeout(1200);
  const ft = sent('/api/keyboard/setFlashTap')[0]?.b;
  ok(ft?.flashTapActive === 1 && ft?.flashTapMode === 2 && ft?.flashTapKeys?.length === 2 && ft?.flashTapKeys[1] === +k1 && ft?.flashTapColor?.red === 255, 'Flash Tap sent ' + JSON.stringify(ft));
  ok(await p.$eval('[data-ft-on]', (i) => i.checked) && await p.$eval('[data-ft-k1]', (s) => s.value) === k1, 'Flash Tap shown after save');
  // 6. live sync (K95 PLATINUM), brightness slider (K65 PRO MINI)
  await open('#/d/test-k95p/light');
  await p.check('[data-ksync]'); await p.waitForTimeout(900);
  ok(sent('/api/keyboard/liveSync')[0]?.b.mode === 1, 'live sync sent');
  await open('#/d/test-k65pm/light');
  await p.$eval('[data-kbright]', (r) => { r.value = '40'; r.dispatchEvent(new Event('input', { bubbles: true })); }); await p.waitForTimeout(800);
  ok(sent('/api/brightness/gradual')[0]?.b.brightness === 40, 'brightness slider sent');
  // 7. key assignment without / with modifiers
  await open('#/d/test-k65rgb/keys');
  await pick('[data-a-type]', '3'); reqs = []; await p.click('[data-a-save]'); await p.waitForTimeout(1000);
  const ka = sent('/api/keyboard/updateKeyAssignment')[0]?.b;
  ok(ka && !('keyAssignmentModifier' in ka) && !('keyAssignmentOriginal' in ka) && !await p.$('[data-a-mod]'), 'K65 RGB: plain key assignment (no modifier)');
  await open('#/d/' + REAL_K100 + '/keys');
  reqs = []; await p.click('[data-a-save]'); await p.waitForTimeout(1000);
  ok('keyAssignmentModifier' in (sent('/api/keyboard/updateKeyAssignment')[0]?.b || {}), 'K100: key assignment with modifier fields');
  // 8. dial colours only where the driver has them
  await open('#/d/test-makr75wu/dial');
  ok(!!await p.$('[data-dsave]'), 'MAKR 75 on cable: dial colours');
  await open('#/d/test-k70core/dial');
  ok(!await p.$('[data-dsave]'), 'K70 CORE: no dial colours');
  // 9. sections per family
  const secs = async (s) => p.$$eval(`#nav .sub-item[data-dev="${s}"]`, (x) => x.map((e) => e.dataset.sec).join(','));
  ok(await secs('test-vg96pro') === 'light,keys,actuation,dial,perf,device', 'Vanguard 96 PRO sections');
  ok(await secs('test-galleon') === 'light,keys,dial,perf,device', 'Galleon sections (no actuation)');
  ok(await secs('test-k65rgb') === 'light,keys,perf,device', 'K65 RGB sections');
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
})();
