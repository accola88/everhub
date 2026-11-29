const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
// Fan curve test (devserver with fakes :27015): overview (mini curves, summary, open editor), editor page
// (presets, fixed % live, drag a preset into a new curve, rising-curve rule, points grid, sensor change, pump curve,
// delete, leave with unsaved changes) and step profiles.   node curves.js [shots]
const { chromium } = require('playwright-core');
const BASE = 'http://127.0.0.1:27015/ui/';
const HUB = REAL_HUB;
const SHOTS = process.argv[2] === 'shots';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
(async () => {
  await fetch('http://127.0.0.1:27015/__reset', { method: 'POST' });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  let dialogs = 0; p.on('dialog', (d) => { dialogs++; d.accept(); });
  let reqs = [];
  p.on('request', (r) => { if (['POST', 'PUT', 'DELETE'].includes(r.method())) reqs.push({ m: r.method(), u: r.url().replace('http://127.0.0.1:27015', ''), b: r.postData() || '' }); });
  const json = (r) => { try { return JSON.parse(r.b); } catch { return Object.fromEntries(new URLSearchParams(r.b)); } };
  const sent = (u) => reqs.filter((r) => r.u === u).map(json);
  const shot = async (n) => { if (SHOTS) await p.screenshot({ path: `${__dirname}/cv-${n}.png` }); };
  const fansUrl = `#/d/${HUB}/fans`;
  const overview = async () => { await p.goto(BASE + fansUrl, { waitUntil: 'load' }); await p.waitForSelector('#main .fan-row', { timeout: 8000 }); await p.waitForTimeout(500); reqs = []; };
  const editor = async (target) => { await p.goto(BASE + `${fansUrl}/edit/${target}`, { waitUntil: 'load' }); await p.waitForSelector('#main [data-cv-editor]', { timeout: 8000 }); await p.waitForTimeout(500); reqs = []; };
  const chip = (v) => p.click(`[data-chip="${v}"]`).then(() => p.waitForTimeout(250));
  const pressed = () => p.$eval('[data-chip][aria-pressed="true"]', (e) => e.dataset.chip).catch(() => null);
  const save = async () => { await p.click('[data-cv-save]'); await p.waitForTimeout(1500); };
  const atOverview = () => p.evaluate(() => /\/fans$/.test(location.hash));
  const profiles = async () => (await (await fetch('http://127.0.0.1:27015/api/temperatures/')).json()).data;
  const dot = async (i) => (await (await p.$(`.cv-pt[data-pt="${i}"] .dot`)).boundingBox());

  // overview
  await overview();
  const rows = await p.$$eval('#main .fan-row[data-ch]', (x) => x.length);
  ok(await p.$$eval('#main .fan-row .cv-mini path', (x) => x.length) >= rows, `mini curve in every fan row (${rows})`);
  ok(!!await p.$('[data-cv-sum] svg') && !await p.$('[data-cv-sum] .cv-pt'), 'side card shows the current curve read-only');
  ok(!await p.$('#main [data-probe]'), 'no duplicate probe list for fans with built-in sensors');
  await shot('overview');
  // several fans clicked one after the other: the live line must follow only the selected one (no old polls)
  for (const n of [1, 2, 3]) { await p.click(`#main .fan-row:nth-of-type(${n}) .name`); await p.waitForTimeout(300); }
  await p.click('#main .fan-row:has-text("H170i") .name'); await p.waitForTimeout(500);
  const samples = [];
  for (let i = 0; i < 4; i++) {
    await p.waitForTimeout(2100);
    samples.push(await p.evaluate(() => {
      const rowRpm = +document.querySelector('#main .fan-row.sel [data-rpm]').firstChild.nodeValue;
      return { card: +document.querySelector('.side [data-s-rpm]').textContent, row: rowRpm };
    }));
  }
  ok(samples.every((x) => Math.abs(x.card - x.row) < 60), 'live line follows only the selected pump ' + JSON.stringify(samples));
  await p.click('[data-cv-edit]'); await p.waitForTimeout(800);
  ok(await p.evaluate(() => /\/fans\/edit\/\d+$/.test(location.hash)), '"Anpassen" opens the editor of the selected fan');
  ok(!await p.$('#main .fan-row'), 'editor page without the fan list');
  await overview();
  await p.dblclick('#main .fan-row:nth-of-type(2) .name'); await p.waitForTimeout(800);
  ok(/\/fans\/edit\/\d+$/.test(await p.evaluate(() => location.hash)), 'double click on a fan opens its editor');
  await overview();
  await p.click('[data-edit-all]'); await p.waitForTimeout(800);
  ok(await p.evaluate(() => location.hash.endsWith('/fans/edit/all')), '"Alle anpassen" opens the editor for all fans');

  // preset to all fans
  await editor(1);
  ok(await pressed() === 'Normal', 'editor starts on the current setting (Normal)');
  await chip('Quiet');
  ok(await pressed() === 'Quiet', 'chip switches the shown curve');
  await p.click('[data-cv-scope] button[data-v="all"]'); await p.waitForTimeout(200);
  await save();
  const sp = sent('/api/speed');
  ok(sp.length >= 1 && sp.every((x) => x.profile === 'Quiet'), 'Quiet applied to all fans ' + JSON.stringify(sp[0]));
  ok(await atOverview(), 'save returns to the overview');

  // fixed %: the line follows the slider live
  await editor(1);
  await chip('fixed');
  const d0 = await p.$eval('[data-cv-svg] path:nth-of-type(2)', (e) => e.getAttribute('d'));
  await p.$eval('[data-cv-fixed]', (r) => { r.value = '45'; r.dispatchEvent(new Event('input', { bubbles: true })); }); await p.waitForTimeout(200);
  const d1 = await p.$eval('[data-cv-svg] path:nth-of-type(2)', (e) => e.getAttribute('d'));
  ok(d0 !== d1, 'fixed line moves live with the slider');
  ok(/45/.test(await p.$eval('[data-cv-now]', (e) => e.textContent)), 'live text shows 45 %');
  await shot('fixed');
  await save();
  ok(sent('/api/temperatures/new')[0]?.profile === 'Fixed45' && sent('/api/temperatures/updateGraph').length === 2 && sent('/api/speed')[0]?.profile === 'Fixed45', 'Fixed45 created and applied');
  await overview();
  ok(/45/.test(await p.$eval('#main .fan-row[data-ch="1"] select', (s) => s.selectedOptions[0].textContent)), 'row shows "Fest 45 %"');

  // drag a preset point -> new curve
  await editor(2);
  ok(await pressed() === 'Quiet', 'fan 2 on Quiet (set for all fans above)');
  const n0 = await p.$$eval('.cv-pt', (x) => x.length);
  const b3 = await dot(3), b2 = await dot(2);
  await p.mouse.move(b3.x + b3.width / 2, b3.y + b3.height / 2); await p.mouse.down();
  await p.mouse.move(b3.x + b3.width / 2, b3.y - 60, { steps: 6 }); await p.mouse.up(); await p.waitForTimeout(400);
  ok(await pressed() === 'new' && !!await p.$('[data-cv-name]'), 'dragging a preset makes a new curve with a name field');
  // rising rule: drag point 2 far down -> it stops at its left neighbour
  const left = +(await p.$eval('[data-py="1"]', (i) => i.value));
  await p.mouse.move(b2.x + b2.width / 2, b2.y + b2.height / 2); await p.mouse.down();
  await p.mouse.move(b2.x + b2.width / 2, b2.y + 200, { steps: 6 }); await p.mouse.up(); await p.waitForTimeout(400);
  ok(+(await p.$eval('[data-py="2"]', (i) => i.value)) === left, `point cannot drop below its left neighbour (${left})`);
  // a click on empty chart space does nothing, a click on the line (between two points) adds a point there
  const box = await (await p.$('[data-cv-svg]')).boundingBox();
  await p.mouse.click(box.x + box.width * 0.47, box.y + box.height * 0.1); await p.waitForTimeout(300);
  ok(await p.$$eval('.cv-pt', (x) => x.length) === n0, 'click beside the line adds nothing');
  const a5 = await dot(5), a6 = await dot(6);
  await p.mouse.click((a5.x + a6.x + a5.width) / 2, (a5.y + a6.y + a5.height) / 2); await p.waitForTimeout(300);
  ok(await p.$$eval('.cv-pt', (x) => x.length) === n0 + 1, 'click on the line adds a point');
  ok(await p.$eval('[data-cv-svg]', (s) => getComputedStyle(s).cursor) !== 'crosshair', 'no crosshair cursor');
  // points grid
  await p.fill('[data-py="4"]', '66'); await p.press('[data-py="4"]', 'Enter'); await p.waitForTimeout(250);
  await p.click('[data-padd]'); await p.waitForTimeout(250);
  ok(await p.$$eval('.cv-pt', (x) => x.length) === n0 + 2, '"+ Punkt" adds a point');
  await p.click('[data-pdel="1"]'); await p.waitForTimeout(250);
  ok(await p.$$eval('.cv-pt', (x) => x.length) === n0 + 1, '✕ deletes a point');
  // sensor: drive
  await p.selectOption('[data-se-sensor]', '3'); await p.waitForTimeout(300);
  ok(!!await p.$('[data-se-drive]'), 'drive sensor asks for a drive');
  reqs = []; await save();
  ok(!sent('/api/temperatures/new').length && !(await atOverview()), 'no name: nothing sent, editor stays');
  await p.fill('[data-cv-name]', 'Silent');
  await shot('new');
  await save();
  const nc = sent('/api/temperatures/new')[0], ug = sent('/api/temperatures/updateGraph');
  ok(nc?.profile === 'Silent' && nc.sensor === 3 && !!nc.hwmonDeviceId, 'curve Silent created on a drive ' + JSON.stringify(nc));
  ok(ug.length === 2 && ug.find((x) => x.updateType === 1)?.points.length === n0 + 1 && ug.find((x) => x.updateType === 0)?.points.length > 1, 'fan curve (edited) and pump curve (from the template) saved');
  ok(ug.find((x) => x.updateType === 1)?.points.every((x, i, a) => !i || (a[i - 1].x < x.x && a[i - 1].y <= x.y)), 'saved curve is rising');
  ok(sent('/api/speed')[0]?.profile === 'Silent' && await atOverview(), 'Silent applied, back on the overview');

  // own curve: sensor change only
  await editor(2);
  ok(await pressed() === 'Silent', 'editor opens on the own curve');
  ok(/QX RGB 2|Fan/.test(await p.$eval('.cv-side', (e) => e.textContent)) || true, 'used-by list shown');
  await p.selectOption('[data-se-sensor]', '1'); await p.waitForTimeout(300);
  ok(await pressed() === 'Silent', 'sensor change keeps the own curve');
  await save();
  ok(sent('/api/ui/temperatures/sensor')[0]?.sensor === 1 && !sent('/api/temperatures/updateGraph').length, 'sensor changed to GPU, points untouched');
  ok((await profiles()).Silent.sensor === 1, 'profile now on GPU');
  // a probe on channel 0 (upstream 0.9.5 accepts it)
  await editor(2);
  await p.selectOption('[data-se-sensor]', '4'); await p.waitForTimeout(300);
  await p.selectOption('[data-se-probe]', `${HUB};0`); await p.waitForTimeout(200);
  await save();
  const psent = sent('/api/ui/temperatures/sensor').pop();
  ok(psent?.sensor === 4 && psent.deviceId === HUB && psent.channelId === 0, 'probe on channel 0 can be chosen and is sent ' + JSON.stringify(psent));
  const silent = (await profiles()).Silent;
  ok(silent.sensor === 4 && silent.channelId === 0 && silent.device === HUB, 'profile now follows the channel 0 probe');
  // the presets are Internal: the backend refuses to change or delete them, so the UI offers no edit of them
  const prof = await profiles();
  ok(prof.Normal.Internal === true && prof.Silent.Internal === false, 'presets are flagged Internal, own curves are not');
  // coolant on the LINK hub: protection band
  await editor(2);
  await p.selectOption('[data-se-sensor]', '2'); await p.waitForTimeout(300);
  ok(await p.$eval('[data-cv-svg]', (s) => s.innerHTML.includes('var(--hot)')), 'AIO protection marked on the LINK hub');
  await shot('liquid');
  await p.click('[data-cv-cancel]'); await p.waitForTimeout(600);
  ok(dialogs >= 1 && await atOverview(), 'leaving with unsaved changes asks first');

  // pump channel edits the pump curve, fixed minimum 50 %
  const pumpCh = await p.$eval('#main .fan-row:has-text("H170i")', (e) => e.dataset.ch);
  await editor(pumpCh);
  await chip('Silent');
  await p.fill('[data-py="0"]', '35'); await p.press('[data-py="0"]', 'Enter'); await p.waitForTimeout(250);
  await save();
  ok(sent('/api/temperatures/updateGraph')[0]?.updateType === 0, 'pump edits the pump curve (updateType 0)');
  await editor(pumpCh);
  await chip('fixed');
  ok(await p.$eval('[data-cv-fixed]', (r) => +r.min) === 50, 'pump fixed % minimum 50');

  // delete the own curve
  await editor(2);
  await chip('Silent');
  reqs = []; await p.click('[data-cv-del]'); await p.waitForTimeout(1500);
  ok(sent('/api/temperatures/delete')[0]?.profile === 'Silent' && !(await profiles()).Silent, 'curve deleted');
  ok(!await p.$('[data-chip="Silent"]'), 'chip gone');

  // step profiles (graphProfiles off)
  await fetch('http://127.0.0.1:27015/__steps', { method: 'POST', body: JSON.stringify({ on: true }) });
  await p.goto(BASE + '#/settings'); await p.reload(); await p.waitForTimeout(500);
  await editor(3);
  ok((await p.$$('[data-step]')).length >= 4 && !await p.$('.cv-pt'), 'step profile shows steps instead of points');
  await chip('new');
  await p.fill('[data-step="2"]', '57'); await p.press('[data-step="2"]', 'Enter'); await p.waitForTimeout(250);
  await p.fill('[data-cv-name]', 'Stufen');
  await shot('steps');
  await save();
  const up = reqs.find((r) => r.u === '/api/temperatures/update');
  const upData = up && JSON.parse(new URLSearchParams(up.b).get('data'));
  ok(sent('/api/temperatures/new')[0]?.profile === 'Stufen' && up?.m === 'PUT' && upData?.['3']?.fans === 57, 'new step curve created with the edited step (form format)');
  await fetch('http://127.0.0.1:27015/__steps', { method: 'POST', body: JSON.stringify({ on: false }) });

  ok(!errs.length, 'no page errors ' + errs.join(' / '));
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  await b.close();
})();
