// Phase 2 interaction test against the devserver with fake devices (DEVFAKES=1, :27015).
// Operates every new control and checks the request payloads (same calls as the classic pages) and the result.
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
  p.on('request', (r) => { if (['POST', 'PUT', 'DELETE'].includes(r.method()) && !/getLedData|getOverride|getTimewarp|devices\/channel|getHardwareLights|ui\/lcd/.test(r.url())) reqs.push({ m: r.method(), u: r.url().replace('http://127.0.0.1:27015', ''), b: JSON.parse(r.postData() || '{}') }); });
  const open = async (hash) => { await p.goto(BASE + hash, { waitUntil: 'load' }); await p.waitForTimeout(1300); reqs = []; };
  const sent = (u) => reqs.filter((r) => r.u === u);
  const pickSelect = async (sel, value) => { await p.selectOption(sel, value); await p.waitForTimeout(900); };

  // 1. pump mode (elite)
  await open('#/d/test-elite/fans');
  const pumpOpts = await p.$$eval('[data-prof="0"] option', (o) => o.map((x) => x.value));
  ok(JSON.stringify(pumpOpts) === '["Quiet","Normal","Performance"]', 'elite pump offers its pump modes ' + pumpOpts);
  await pickSelect('[data-prof="0"]', 'Performance');
  ok(sent('/api/speed').length === 1 && sent('/api/speed')[0].b.channelId === 0 && sent('/api/speed')[0].b.profile === 'Performance', 'pump mode sent like classic');
  ok(await p.$eval('[data-prof="0"]', (s) => s.value) === 'Performance', 'pump mode shown after save');
  // 2. all fans (no bulk method): one call per fan, pump excluded
  reqs = []; await pickSelect('[data-all-prof]', 'Quiet'); await p.waitForTimeout(600);
  ok(JSON.stringify(sent('/api/speed').map((r) => r.b.channelId)) === '[1,2,3]' && !sent('/api/speed').some((r) => r.b.channelIds), 'elite: all fans channel by channel, pump untouched');
  // 3. all fans with bulk (cc)
  await open('#/d/test-cc/fans');
  await pickSelect('[data-all-prof]', 'Quiet');
  ok(sent('/api/speed').length === 1 && JSON.stringify(sent('/api/speed')[0].b.channelIds) === '[0,1,2,3]', 'cc: all fans in one bulk call');
  // 4. probes listed (cc has probe 7)
  ok((await p.$$('.fan-row[data-probe]')).length === 1, 'cc: temperature probe listed');
  // 5. operating mode (motherboard)
  await open('#/d/test-mb/fans');
  await p.click('.fan-row[data-ch="3"]'); await p.waitForTimeout(500); reqs = [];
  await pickSelect('[data-opmode]', '1');
  ok(sent('/api/operatingMode')[0]?.b.channelId === 3 && sent('/api/operatingMode')[0]?.b.operatingMode === 1, 'mainboard operating mode sent');
  ok(await p.$eval('[data-opmode]', (s) => s.value) === '1', 'operating mode shown after save');
  // 6. external hubs (lnpro): type -> custom -> LED count, amount
  await open('#/d/test-lnpro/ports');
  await pickSelect('[data-hub="0"] [data-hub-type]', '999');
  ok(sent('/api/hub/type')[0]?.b.portId === 0 && sent('/api/hub/type')[0]?.b.deviceType === 999, 'hub type sent');
  ok(!!await p.$('[data-hub="0"] [data-hub-leds]'), 'custom type shows LED count');
  reqs = []; await p.fill('[data-hub="0"] [data-hub-leds]', '120'); await p.click('[data-hub="0"] [data-hub-leds-save]'); await p.waitForTimeout(900);
  ok(sent('/api/hub/customLedCount')[0]?.b.customLedCount === 120, 'custom LED count sent');
  ok(await p.$eval('[data-hub="0"] [data-hub-leds]', (i) => i.value) === '120', 'LED count shown after save');
  reqs = []; await pickSelect('[data-hub="1"] [data-hub-amount]', '4');
  ok(sent('/api/hub/amount')[0]?.b.portId === 1 && sent('/api/hub/amount')[0]?.b.deviceAmount === 4, 'hub amount sent for port 2');
  // 7. ARGB device on a free port (cc)
  await open('#/d/test-cc/ports');
  await pickSelect('[data-argb-type]', '3'); reqs = [];
  await p.click('[data-argb-add]'); await p.waitForTimeout(900);
  ok(sent('/api/argb')[0]?.b.portId === 4 && sent('/api/argb')[0]?.b.deviceType === 3, 'ARGB device add sent');
  // 8. Commander Duo LED count
  await open('#/d/test-cduo/ports');
  const duoRows = await p.$$('[data-duo]'); ok(duoRows.length === 2, 'duo: both ARGB channels listed');
  await p.click('[data-duo="1"] .toggle'); await p.fill('[data-duo="1"] [data-duo-leds]', '30'); await p.click('[data-duo="1"] [data-duo-save]'); await p.waitForTimeout(900);
  const du = sent('/api/color/override/update')[0]?.b;
  ok(du?.channelId === 1 && du?.enabled === true && du?.ledChannels === 30, 'duo override sent ' + JSON.stringify(du));
  ok(await p.$eval('[data-duo="1"] [data-duo-leds]', (i) => i.value) === '30', 'duo LED count shown after save');
  // 9. hardware mode (lnpro)
  await open('#/d/test-lnpro/light');
  await pickSelect('[data-hwmode]', '2');
  ok(sent('/api/color/hardware')[0]?.b.hardwareLight === 2, 'hardware mode sent');
  ok(await p.$eval('[data-hwmode]', (s) => s.value) === '2', 'hardware mode shown after save');
  // 10. LT100 hardware lights
  await open('#/d/test-lt100/light');
  await pickSelect('[data-hwlight]', '1');
  ok(sent('/api/devices/setHardwareLight')[0]?.b.hardwareLight === 1, 'LT100 active hardware light sent');
  await pickSelect('[data-hw-pick]', '1'); reqs = [];
  ok(!!await p.$('[data-hw-alt]') && !!await p.$('[data-hw-start]') && !await p.$('[data-hw-dir]'), 'editor follows the effect (colours, alternate, no direction)');
  await p.click('[data-hw-speed] button[data-v="2"]'); await p.click('[data-hw] .toggle'); await p.click('[data-hw-save]'); await p.waitForTimeout(900);
  const hl = sent('/api/devices/setHardwareLights')[0]?.b;
  ok(hl?.keyId === 1 && hl?.speed === 2 && hl?.alternateColors === false && hl?.startColor?.red === 0 && hl?.endColor?.blue === 128, 'hardware light edit sent ' + JSON.stringify(hl));
  // 11. PSU fan mode, live values, no profile menu
  await open('#/d/test-psu/fan');
  ok(!await p.$('[data-pmenu]'), 'PSU: no user profile menu (driver has no profile methods)');
  await pickSelect('[data-fanmode]', '5');
  ok(sent('/api/psu/speed')[0]?.b.fanMode === 5, 'PSU fan mode sent');
  ok(/50 %/.test(await p.$eval('#nav .sub-item[data-dev="test-psu"][data-sec="fan"]', (e) => e.innerText)), 'PSU fan mode shown in navigation');
  await open('#/d/test-psu/power');
  const w1 = await p.$eval('#main', (e) => e.innerText); await p.waitForTimeout(3500); const w2 = await p.$eval('#main', (e) => e.innerText);
  ok(w1 !== w2, 'PSU power and rails update live');
  // 12. Corsair One GPU liquid source
  await open('#/d/test-cone/device');
  await p.check('[data-gpuliquid]'); await p.waitForTimeout(800);
  ok(sent('/api/temperatures/setLiquidTemperatureSource')[0]?.b.mode === 1, 'GPU liquid source sent');
  await open('#/d/test-cone/fans');
  ok(/GPU-Pumpe/.test(await p.$eval('#main .side', (e) => e.innerText)), 'Corsair One pump shows GPU pump and liquid');
  // 13. XC7 device-level lighting
  await open('#/d/test-xc7/light');
  await pickSelect('[data-fx]', 'rainbow');
  ok(sent('/api/color')[0]?.b.channelId === 0 && sent('/api/color')[0]?.b.profile === 'rainbow', 'XC7 effect sent for the device (channel 0)');
  ok(!await p.$('#nav .sub-item[data-dev="test-xc7"][data-sec="light"] .val'), 'navigation shows no effect next to "Lighting" (user wish)');
  // 14. effect for all: elite (no bulk) channel by channel, cc and ccxt (bulk) in one call
  await open('#/d/test-elite/light');
  await pickSelect('[data-fx-all]', 'rainbow');
  ok(sent('/api/color').length === 4 && !sent('/api/color').some((r) => r.b.channelIds), 'elite: effect for all channel by channel');
  await open('#/d/test-cc/light');
  await pickSelect('[data-fx-all]', 'rainbow');
  ok(sent('/api/color').length === 1 && JSON.stringify(sent('/api/color')[0].b.channelIds) === '[0,1,2,3]', 'cc (UpdateRgbProfileBulk since upstream 0.9.5): effect for all in one bulk call');
  ok(!(await p.$$eval('[data-fx-all] option', (o) => o.map((x) => x.value))).includes('led'), 'cc: no "per LED" effect (dropped upstream, the driver has no per-LED data)');
  await open('#/d/test-ccxt/light');
  await pickSelect('[data-fx-all]', 'rainbow');
  ok(sent('/api/color').length === 1 && JSON.stringify(sent('/api/color')[0].b.channelIds) === '[0,1,6,7]', 'ccxt: effect for all in one bulk call on its RGB ports');
  // 15. hydro: static colour only, no effect select, no profile menu
  await open('#/d/test-hydro/light');
  ok(!await p.$('[data-fx]') && !await p.$('[data-fx-all]') && !!await p.$('#main .side [data-apply], #main .side button.primary'), 'hydro: colour only (no effect choice)');
  ok(!await p.$('[data-pmenu]'), 'hydro: no user profile menu');
  // 15b. Platinum: pump on a curve (no pump modes), effect for all channel by channel (driver has no channel -1)
  await open('#/d/test-plat/fans');
  ok((await p.$$eval('[data-prof="0"] option', (o) => o.map((x) => x.value))).includes('Normal'), 'platinum pump uses speed curves');
  await pickSelect('[data-all-prof]', 'Quiet');
  ok(JSON.stringify(sent('/api/speed').map((r) => r.b.channelId)) === '[0,1,2,3]', 'platinum: all fans incl. pump, channel by channel');
  await open('#/d/test-plat/light');
  await pickSelect('[data-fx-all]', 'rainbow');
  ok(JSON.stringify(sent('/api/color').map((r) => r.b.channelId)) === '[0,1,2,3]' && !sent('/api/color').some((r) => r.b.channelIds), 'platinum: effect for all channel by channel');
  ok(!await p.$('[data-tab="led"]'), 'platinum: no per-LED tab (driver has no ProcessSetLedData)');
  await open('#/d/test-plat/device');
  ok(!await p.$('[data-cluster]') && !!await p.$('[data-openrgb]'), 'platinum: OpenRGB but no RGB cluster (as classic)');
  // 15c. Lighting Node Core: single hub on port 0, hardware mode
  await open('#/d/test-lncore/ports');
  ok((await p.$$('[data-hub]')).length === 1, 'LN Core: one hub');
  ok((await p.$$eval('[data-hub-type] option', (o) => o.map((x) => x.value)))[0] === '0', 'LN Core: "no device" offered');
  await pickSelect('[data-hub-amount]', '5');
  ok(sent('/api/hub/amount')[0]?.b.portId === 0 && sent('/api/hub/amount')[0]?.b.deviceAmount === 5, 'LN Core: amount sent for port 0');
  ok(await p.$eval('[data-hub-amount]', (s) => s.value) === '5', 'LN Core: amount shown after save');
  await open('#/d/test-lncore/light');
  await pickSelect('[data-hwmode]', '8');
  ok(sent('/api/color/hardware')[0]?.b.hardwareLight === 8, 'LN Core: hardware mode sent');
  // 16. Lighting Node Pro without fans has no fans section, LT100 without ports section
  const lnSecs = await p.$$eval('#nav .sub-item[data-dev="test-lnpro"]', (s) => s.map((x) => x.dataset.sec));
  ok(JSON.stringify(lnSecs) === '["light","ports","device"]', 'LN Pro sections ' + lnSecs);
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
})();
