// Mouse test against the devserver with fake mice (m-<driver>, DEVFAKES=1, :27015).
// Operates the mouse controls and checks the payloads against the classic pages (static/js/mouse.js).
const { chromium } = require('playwright-core');
const ORIGIN = process.env.TEST_BASE || 'http://127.0.0.1:27015';
const BASE = ORIGIN + '/ui/';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  await fetch(ORIGIN + '/__reset', { method: 'POST' });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  let reqs = [];
  p.on('request', (r) => { if (['POST', 'PUT', 'DELETE'].includes(r.method())) reqs.push({ u: r.url().replace(ORIGIN, ''), b: JSON.parse(r.postData() || '{}') }); });
  const open = async (hash) => { await p.goto(BASE + hash, { waitUntil: 'load' }); await p.waitForTimeout(1500); reqs = []; };
  const sent = (u) => reqs.filter((r) => r.u === u);
  const pick = async (sel, v) => { await p.selectOption(sel, v); await p.waitForTimeout(1000); };
  const setColor = (sel, hex) => p.$eval(sel, (i, h) => { i.value = h; i.dispatchEvent(new Event('input', { bubbles: true })); }, hex);
  const secs = (s) => p.$$eval(`#nav .sub-item[data-dev="${s}"]`, (x) => x.map((e) => e.dataset.sec).join(','));

  // 1. DPI stages and per-stage colours (Scimitar Elite wireless)
  await open('#/d/m-scimitarw/dpi');
  await p.fill('[data-stn="1"]', '1650'); await p.press('[data-stn="1"]', 'Enter'); await p.waitForTimeout(200);
  await p.click('[data-dpi-save]'); await p.waitForTimeout(1000);
  const dpi = sent('/api/mouse/dpi')[0]?.b;
  ok(dpi?.stages?.['1'] === 1650 && Object.keys(dpi?.stages || {}).length === 6, 'DPI stages sent ' + JSON.stringify(dpi?.stages));
  ok(await p.$eval('[data-stn="1"]', (i) => i.value) === '1650', 'DPI shown after save');
  await p.fill('[data-stn="2"]', '99999'); await p.press('[data-stn="2"]', 'Enter'); await p.waitForTimeout(200);
  ok(await p.$eval('[data-stn="2"]', (i) => i.value) === '26000', 'DPI clamped to MaxDPI');
  reqs = []; await setColor('[data-stcol="0"]', '#00ff00'); await p.click('[data-dpicol-save]'); await p.waitForTimeout(1000);
  const dc = sent('/api/mouse/dpiColors')[0]?.b;
  ok(dc?.colorZones?.['0']?.green === 255 && Object.keys(dc.colorZones).length === 6, 'stage colours sent');
  // 2. global DPI colour with zones (IronClaw wireless has no per-stage colours)
  await open('#/d/m-ironclaww/dpi');
  ok(!await p.$('[data-stcol]') && !await p.$('[data-dpicol-save]'), 'IronClaw W: no per-stage colours');
  await open('#/d/m-ironclaww/light');
  await setColor('[data-zcol="0"]', '#ff0000'); await setColor('[data-xcol="DPIColor"]', '#0000ff');
  await p.click('[data-zsave]'); await p.waitForTimeout(1000);
  const zc = sent('/api/mouse/zoneColors')[0]?.b;
  ok(zc?.colorZones?.['0']?.red === 255 && zc?.colorDpi?.blue === 255 && !('colorSniper' in zc) && Object.keys(zc.colorZones).length === 3, 'zones + DPI colour sent ' + JSON.stringify(zc));
  ok(await p.$eval('[data-zcol="0"]', (i) => i.value) === '#ff0000', 'zone colour shown after save');
  // 3. sniper colour (Glaive RGB PRO sets one up; the Glaive RGB driver does not, like its classic page) + button optimization select
  await open('#/d/m-glaivergbpro/light');
  await setColor('[data-xcol="SniperColor"]', '#123456');
  await p.click('[data-zsave]'); await p.waitForTimeout(1000);
  ok(sent('/api/mouse/zoneColors')[0]?.b.isSniper === true && !!sent('/api/mouse/zoneColors')[0]?.b.colorSniper && !!sent('/api/mouse/zoneColors')[0]?.b.colorDpi, 'Glaive PRO: DPI + sniper colour sent');
  await open('#/d/m-glaivergb/light');
  ok(!await p.$('[data-xcol]'), 'Glaive RGB: no DPI / sniper colour (driver never sets them)');
  await open('#/d/m-glaivergb/perf');
  ok(await p.$eval('[data-mbopt]', (e) => e.tagName) === 'SELECT', 'Glaive: button optimization is a select');
  await pick('[data-mbopt]', '2');
  ok(sent('/api/mouse/buttonOptimization')[0]?.b.buttonOptimization === 2, 'button optimization level sent');
  // 4. receiver vs cable: sleep vs polling
  await open('#/d/m-scimitarw/perf');
  ok(!!await p.$('[data-msleep]') && !await p.$('[data-mpoll]'), 'receiver: sleep timer, no polling');
  await pick('[data-msleep]', '30');
  ok(sent('/api/mouse/sleep')[0]?.b.sleepMode === 30, 'sleep sent');
  await pick('[data-mlift]', '4');
  ok(sent('/api/mouse/liftHeight')[0]?.b.liftHeight === 4, 'lift height sent');
  await p.check('[data-mangle]'); await p.waitForTimeout(800);
  ok(sent('/api/mouse/angleSnapping')[0]?.b.angleSnapping === 1, 'angle snapping sent');
  await open('#/d/m-scimitarwu/perf');
  ok(!!await p.$('[data-mpoll]') && !await p.$('[data-msleep]'), 'cable: polling, no sleep timer');
  await pick('[data-mpoll]', '2');
  ok(sent('/api/mouse/pollingRate')[0]?.b.pollingRate === 2, 'polling rate sent');
  // 5. Nightsword V2: surface, motion sync, ripple
  await open('#/d/m-nightswordv2w/perf');
  await pick('[data-msurface]', '3');
  ok(sent('/api/mouse/surfaceSelection')[0]?.b.surfaceSelection === 3, 'surface sent');
  reqs = []; await p.check('[data-mripple]'); await p.waitForTimeout(800);
  ok(sent('/api/mouse/rippleControl')[0]?.b.rippleControl === 1, 'ripple sent');
  const wasOn = await p.$eval('[data-mmotion]', (i) => i.checked);
  reqs = []; await p.setChecked('[data-mmotion]', !wasOn); await p.waitForTimeout(800);
  ok(sent('/api/mouse/motionSync')[0]?.b.motionSync === (wasOn ? 0 : 1), 'motion sync sent');
  // 6. gestures (Darkstar)
  await open('#/d/m-darkstarw/perf');
  await p.check('[data-mgest]'); await p.$eval('[data-tilt="1"]', (r) => { r.value = '50'; r.dispatchEvent(new Event('input', { bubbles: true })); });
  reqs = []; await p.click('[data-gest-save]'); await p.waitForTimeout(1000);
  const g = sent('/api/mouse/gestures')[0]?.b;
  ok(g?.multiGestures === 1 && g?.zoneTilts?.['1'] === 50 && Object.keys(g.zoneTilts).length === 4, 'gestures sent ' + JSON.stringify(g));
  // 7. key assignment (Scimitar W): primary hidden, keyboard action saved, rules enforced
  await open('#/d/m-scimitarw/keys');
  ok(!await p.$('[data-mk="1"]') && !!await p.$('[data-mk="2"]'), 'left button hidden, right button listed');
  await p.click('[data-mk="2"]'); await p.waitForTimeout(800);
  await p.uncheck('[data-m-default]'); await pick('[data-m-type]', '3');
  const val = await p.$$eval('[data-m-value] option', (o) => o[5]?.value);
  await pick('[data-m-value]', val); reqs = [];
  await p.click('[data-m-save]'); await p.waitForTimeout(1000);
  const ka = sent('/api/mouse/updateKeyAssignment')[0]?.b;
  ok(ka?.keyIndex === 2 && ka?.enabled === false && ka?.keyAssignmentType === 3 && ka?.keyAssignmentValue === +val && ka?.pressAndHold === false && ka?.onRelease === false, 'key assignment sent ' + JSON.stringify(ka));
  ok(/Tastatur/.test(await p.$eval('[data-mk="2"]', (e) => e.innerText)), 'new action listed for the button');
  await pick('[data-m-type]', '8'); reqs = [];
  await p.click('[data-m-save]'); await p.waitForTimeout(600);
  ok(!sent('/api/mouse/updateKeyAssignment').length, 'sniper without hold refused before sending');
  // 8. left-handed mode swaps the hidden button (M75)
  await open('#/d/m-m75/perf');
  await p.check('[data-mleft]'); await p.waitForTimeout(900);
  ok(sent('/api/mouse/leftHandMode')[0]?.b.leftHandMode === 1, 'left-handed mode sent');
  await open('#/d/m-m75/keys');
  ok(!!await p.$('[data-mk="1"]') && !await p.$('[data-mk="2"]'), 'left-handed: right button hidden instead');
  // 9. effects: own colours vs software effect with live preview
  await open('#/d/m-scimitarw/light');
  await pick('[data-mfx]', 'rainbow');
  ok(!sent('/api/color').length && await p.locator('[data-zsave]').isEnabled(), 'effect changed locally before Save');
  ok(!await p.$('#nav .sub-item[data-dev="m-scimitarw"][data-sec="light"] .val'), 'navigation shows no effect next to "Lighting" (user wish)');
  const c1 = await p.$$eval('[data-zone] .cpick', (x) => x.map((e) => e.style.background).join()); await p.waitForTimeout(700);
  const c2 = await p.$$eval('[data-zone] .cpick', (x) => x.map((e) => e.style.background).join());
  ok(c1 !== c2, 'zones show the effect live');
  await p.click('[data-zsave]');
  await p.locator('[data-zsave]:disabled').waitFor();
  ok(sent('/api/color')[0]?.b.channelId === 0 && sent('/api/color')[0]?.b.profile === 'rainbow', 'Save sends the selected effect');
  await p.reload({ waitUntil: 'networkidle' });
  ok(await p.locator('[data-mfx]').inputValue() === 'rainbow', 'saved effect survives reload');
  // 10. sections per model
  ok(await secs('m-m55') === 'dpi,keys,perf,device', 'M55: no lighting (no RGB effects)');
  ok(await secs('m-sabrev2prow') === 'dpi,keys,perf,device', 'Sabre V2 Pro: no lighting');
  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
  process.exitCode = fails ? 1 : 0;
})();
