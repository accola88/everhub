// Macros (#/macros): create, every step kind, delete in the middle keeps the steps contiguous (backend appends at
// len(actions) and runs 0..n-1), move by keyboard and drag, edit a key, hold/repeat in place, gap repair, settings,
// delete.   node macact.js   (test devserver 27014 emulates src/macro incl. its key rule)
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27014';
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
const api = async (method, url, body) => (await fetch(B + url, { method, body: body && JSON.stringify(body) })).json();
const macro = async (id) => (await api('GET', `/api/macro/${id}`)).data;
const order = (m) => Object.keys(m.actions).map(Number).sort((a, b) => a - b);
const seq = (m) => order(m).map((k) => { const a = m.actions[k]; return a.actionType === 5 ? `p${a.actionDelay}` : a.actionType === 6 ? `t:${a.actionText}` : `${a.actionType}:${a.actionCommand}`; });
const contiguous = (m) => order(m).every((k, i) => k === i);

(async () => {
  await api('POST', '/__reset');
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  p.on('dialog', (d) => d.accept());
  const wait = (ms = 500) => p.waitForTimeout(ms);

  // empty: the sidebar opens the "new macro" form
  await p.goto(B + '/ui/#/', { waitUntil: 'networkidle' }); await wait(300);
  await p.click('[data-macnav]'); await wait(500);
  ok(/#\/macros$/.test(p.url()) && await p.isVisible('[data-new]'), 'no macros: Makros opens the create form');
  await p.fill('[data-new] input', 'ab'); await p.click('[data-new] button'); await wait(300);
  ok(/#\/macros$/.test(p.url()), 'too short name is refused');
  await p.fill('[data-new] input', 'Build1'); await p.click('[data-new] button'); await wait(900);
  const id = (/#\/macros\/(\d+)/.exec(p.url()) || [])[1];
  ok(!!id, 'creating opens the new macro');
  ok(await p.locator('[data-macsec]').count() === 2, 'sidebar lists the macro and "+ Neues Makro"');

  // empty macro: a centred empty state with the step chips
  ok(await p.isVisible('[data-empty]') && await p.locator('[data-empty] [data-addk]').count() === 5, 'empty macro shows the empty state with 5 step kinds');

  // add: a chip puts a draft step at the end; key A, pause 40, text, mouse left, mouse position
  const D = '[data-draft]';
  const add = async (kind, fill) => { await p.click(`[data-addk="${kind}"]`); await wait(200); await fill(); await p.click(`${D} [data-ok]`); await wait(700); };
  await add(3, async () => { await p.fill(`${D} [data-filter]`, 'a'); await wait(100); await p.selectOption(`${D} [data-code]`, { label: 'A' }); });
  ok(await p.isHidden('[data-empty]') && await p.isVisible('[data-foot]'), 'after the first step: timeline + add bar');
  await add(5, async () => { await p.fill(`${D} [data-ms]`, '40'); });
  await add(6, async () => { await p.fill(`${D} [data-text]`, 'make'); });
  await add(9, async () => { await p.selectOption(`${D} [data-code]`, { label: 'Left Click' }); });
  await add(20, async () => { await p.fill(`${D} [data-x]`, '100'); await p.fill(`${D} [data-y]`, '200'); });
  let m = await macro(id);
  ok(seq(m).length === 5 && seq(m)[1] === 'p40' && seq(m)[2] === 't:make', `5 steps appended in order (${seq(m).join(' ')})`);
  ok(m.actions[4].mousePositionX === 100 && m.actions[4].mousePositionAbsolute === true, 'mouse position stored with absolute');
  ok(await p.locator('.mc-step[data-i]').count() === 5 && await p.locator('.mc-step.pause').count() === 1, 'timeline shows 5 steps, the pause as a mark');
  ok((await p.innerText('.mc-step[data-i="2"] .mc-time')).includes('0,04'), 'start time of the text step after the 40 ms pause');
  await add(6, async () => { await p.fill(`${D} [data-text]`, ''); });
  ok(seq(await macro(id)).length === 5 && await p.isVisible(D), 'empty text is refused, the draft stays');
  await p.keyboard.press('Escape'); await wait(200);
  ok(await p.isHidden(D), 'Esc cancels the draft');
  // typing speed of a text step (backend 0.9.5): the draft offers 40 / 0 and refuses values the backend would refuse
  await p.click('[data-addk="6"]'); await wait(200);
  ok(await p.inputValue(`${D} [data-tdelay]`) === '40' && await p.inputValue(`${D} [data-tjit]`) === '0', 'text draft: typing delay 40 ms, jitter 0 ms');
  await p.fill(`${D} [data-text]`, 'x'); await p.fill(`${D} [data-tdelay]`, '5'); await p.click(`${D} [data-ok]`); await wait(500);
  ok(seq(await macro(id)).length === 5 && await p.isVisible(D), 'typing delay below 10 ms is refused, the draft stays');
  await p.fill(`${D} [data-tdelay]`, '40'); await p.fill(`${D} [data-tjit]`, '600'); await p.click(`${D} [data-ok]`); await wait(500);
  ok(seq(await macro(id)).length === 5 && await p.isVisible(D), 'jitter above 500 ms is refused, the draft stays');
  await p.keyboard.press('Escape'); await wait(200);
  // Enter saves a draft
  await p.click('[data-addk="5"]'); await wait(200); await p.fill(`${D} [data-ms]`, '15'); await p.press(`${D} [data-ms]`, 'Enter'); await wait(700);
  ok(seq(await macro(id)).slice(-1)[0] === 'p15', 'Enter saves the draft');
  await p.hover('.mc-step[data-i="5"]'); await p.click('.mc-step[data-i="5"] [data-del]'); await wait(900);

  // a click opens a step; hold + repeat are changed in place (updateValue), no rebuild
  const openRow = async (i) => { if (!(await p.locator(`.mc-step[data-i="${i}"].open`).count())) { await p.click(`.mc-step[data-i="${i}"] .mc-what`); await wait(250); } };
  await openRow(3);
  ok(await p.locator('.mc-step.open').count() === 1 && await p.isVisible('.mc-step[data-i="3"] [data-detail]'), 'click opens the step settings');
  await p.locator('.mc-step[data-i="3"] [data-hold]').check({ force: true }); await wait(700);
  m = await macro(id);
  ok(m.actions[3].actionHold === true && seq(m).length === 5, 'hold saved on the mouse step');
  ok(await p.locator('.mc-step[data-i="3"] .mc-badge').count() === 1, 'held step shows a badge');
  await openRow(0);
  await p.fill('.mc-step[data-i="0"] [data-rep]', '3'); await p.locator('.mc-step[data-i="0"] [data-rep]').dispatchEvent('change'); await wait(700);
  ok((await macro(id)).actions[0].actionRepeat === 3, 'repeat saved');
  ok(!(await p.locator('.mc-step[data-i="0"] [data-repd]').evaluate((e) => e.closest('.mc-f').classList.contains('off'))), 'interval becomes active once repeat > 1');
  await p.fill('.mc-step[data-i="0"] [data-repd]', '25'); await p.locator('.mc-step[data-i="0"] [data-repd]').dispatchEvent('change'); await wait(700);
  ok((await macro(id)).actions[0].actionRepeatDelay === 25, 'interval saved');
  await p.focus('.mc-step[data-i="0"]'); await p.keyboard.press('Escape'); await wait(250);
  ok(await p.locator('.mc-step.open').count() === 0, 'Esc closes the step');

  // typing speed of the text step, changed in place; other updates of the step keep it (the backend resets a missing value to 40)
  m = await macro(id);
  ok(m.actions[2].textDelayMs === 40 && m.actions[2].textDelayJitterMs === 0, 'text step stored with the default typing speed 40 / 0');
  await openRow(2);
  ok(await p.locator('.mc-step[data-i="2"] [data-tdelay]').count() === 1 && await p.locator('.mc-step[data-i="3"] [data-tdelay]').count() === 0, 'typing speed fields only on the text step');
  await p.fill('.mc-step[data-i="2"] [data-tdelay]', '120'); await p.locator('.mc-step[data-i="2"] [data-tdelay]').dispatchEvent('change'); await wait(700);
  await p.fill('.mc-step[data-i="2"] [data-tjit]', '30'); await p.locator('.mc-step[data-i="2"] [data-tjit]').dispatchEvent('change'); await wait(700);
  m = await macro(id);
  ok(m.actions[2].textDelayMs === 120 && m.actions[2].textDelayJitterMs === 30, 'typing delay 120 ms and jitter 30 ms saved');
  await p.fill('.mc-step[data-i="2"] [data-rep]', '2'); await p.locator('.mc-step[data-i="2"] [data-rep]').dispatchEvent('change'); await wait(700);
  m = await macro(id);
  ok(m.actions[2].actionRepeat === 2 && m.actions[2].textDelayMs === 120 && m.actions[2].textDelayJitterMs === 30, 'a repeat update keeps the typing speed');
  await p.fill('.mc-step[data-i="2"] [data-tdelay]', '5'); await p.locator('.mc-step[data-i="2"] [data-tdelay]').dispatchEvent('change'); await wait(700);
  ok((await macro(id)).actions[2].textDelayMs === 10, 'a typing delay below 10 ms is raised to 10');
  await p.fill('.mc-step[data-i="2"] [data-rep]', '0'); await p.locator('.mc-step[data-i="2"] [data-rep]').dispatchEvent('change'); await wait(700);
  await p.fill('.mc-step[data-i="2"] [data-tdelay]', '120'); await p.locator('.mc-step[data-i="2"] [data-tdelay]').dispatchEvent('change'); await wait(700);
  await p.focus('.mc-step[data-i="2"]'); await p.keyboard.press('Escape'); await wait(250);

  // delete in the middle (the pause): steps stay contiguous, order kept, hold/repeat kept
  await p.hover('.mc-step[data-i="1"]'); await p.click('.mc-step[data-i="1"] [data-del]'); await wait(1500);
  m = await macro(id);
  ok(contiguous(m) && seq(m).join(' ') === '3:30 t:make 9:91 20:0'.replace('3:30', seq(m)[0]), `delete in the middle keeps 0..n-1 (${order(m).join(',')} – ${seq(m).join(' ')})`);
  ok(m.actions[0].actionRepeat === 3 && m.actions[0].actionRepeatDelay === 25 && m.actions[2].actionHold === true, 'hold and repeat survive the rebuild');
  ok(m.actions[3].mousePositionX === 100 && m.actions[3].mousePositionY === 200 && m.actions[3].mousePositionAbsolute, 'mouse position survives the rebuild');
  ok(m.actions[1].textDelayMs === 120 && m.actions[1].textDelayJitterMs === 30, 'typing speed survives the rebuild');

  // move: Alt+Up on the text step
  const before = seq(m);
  await p.focus('.mc-step[data-i="1"]'); await p.keyboard.press('Alt+ArrowUp'); await wait(1500);
  m = await macro(id);
  ok(seq(m).join(' ') === [before[1], before[0], before[2], before[3]].join(' ') && contiguous(m), 'Alt+↑ moves the step up');
  // drag the last step to the top
  const s3 = p.locator('.mc-step[data-i="3"]'), s0 = p.locator('.mc-step[data-i="0"]');
  await s3.dragTo(s0, { targetPosition: { x: 40, y: 4 } }); await wait(1500);
  const m2 = await macro(id);
  ok(seq(m2)[0] === seq(m)[3] && contiguous(m2) && seq(m2).length === 4, `drag moves a step (${seq(m2).join(' ')})`);

  // edit the key of the keyboard step in its settings
  const ki = seq(m2).findIndex((x) => x.startsWith('3:'));
  await openRow(ki);
  await p.fill(`.mc-step[data-i="${ki}"] [data-filter]`, 'b'); await wait(100);
  await p.selectOption(`.mc-step[data-i="${ki}"] [data-code]`, { label: 'B' }); await wait(1500);
  const m3 = await macro(id);
  ok((await (await fetch(`${B}/api/macro/keyInfo/${m3.actions[ki].actionCommand}`)).json()).data === 'B' && m3.actions[ki].actionRepeat === 3, 'key changed to B, repeat kept');
  ok(await p.locator(`.mc-step[data-i="${ki}"].open`).count() === 1, 'the step stays open after the change');

  // hold on every step is refused by the backend rule (one non-pause step must stay released)
  for (const i of [0, 1, 2, 3]) {
    await openRow(i);
    const h = p.locator(`.mc-step[data-i="${i}"] [data-hold]`);
    if (await h.count() && !(await h.isChecked())) { await h.check({ force: true }); await wait(600); }
  }
  const m4 = await macro(id);
  ok(Object.values(m4.actions).filter((a) => a.actionType !== 5).some((a) => !a.actionHold), 'not every step can be held (backend rule shown)');

  // a gap in a macro saved before the backend (0.9.5) closed gaps on delete: note + repair
  await api('POST', '/__macro_gap', { macroId: +id, macroIndex: 1 });
  await p.reload({ waitUntil: 'networkidle' }); await wait(600);   // same hash: goto would not reload
  ok(await p.isVisible('[data-repair]') && await p.locator('.mc-step.dead').count() >= 1, 'gap is shown with the skipped steps');
  await p.click('[data-repair]'); await wait(1500);
  ok(contiguous(await macro(id)) && !(await p.isVisible('[data-repair]')), 'repair closes the gap');

  // macro settings in the ⋮ menu
  await p.click('[data-more]'); await wait(200);
  ok(await p.isVisible('[data-menu]'), '⋮ opens the macro settings');
  await p.click('[data-mode] button[data-v="n"]'); await wait(300);
  await p.fill('[data-count]', '4'); await p.locator('[data-count]').dispatchEvent('change'); await wait(300);
  await p.fill('[data-between]', '100'); await p.locator('[data-between]').dispatchEvent('change'); await wait(500);
  m = await macro(id);
  ok(m.repeat === 4 && m.repeatDelay === 100, 'several times: repeat 4, pause 100');
  await p.click('[data-mode] button[data-v="loop"]'); await wait(500);
  ok((await macro(id)).repeat === -1, 'endless = -1');
  await p.click('[data-mode] button[data-v="once"]'); await wait(500);
  ok((await macro(id)).repeat === 0 && await p.isHidden('[data-prow]'), 'once = 0, pause hidden');
  await p.mouse.click(5, 5); await wait(200);
  ok(await p.isHidden('[data-menu]'), 'click outside closes the menu');

  // recording in the browser: Ctrl+C, a pause, a left click in the panel
  const n0 = order(await macro(id)).length;
  await p.click('[data-rec]'); await wait(200);
  ok(await p.getAttribute('[data-rec]', 'aria-pressed') === 'true', 'recording started');
  await p.keyboard.down('Control'); await wait(60); await p.keyboard.press('KeyC'); await p.keyboard.up('Control');
  await wait(350);
  const pb = await p.locator('[data-panel]').boundingBox();
  await p.mouse.click(pb.x + pb.width - 30, pb.y + 30);
  await wait(150);
  ok(await p.locator('[data-recsteps] .mc-step').count() >= 4, 'recorded steps shown live');
  await p.click('[data-rec]'); await wait(2000);
  m = await macro(id);
  const tail = order(m).slice(n0).map((k) => m.actions[k]);
  const kinds = tail.map((a) => a.actionType).join(',');
  ok(contiguous(m), `recording appended contiguously (${kinds})`);
  const ctrl = tail.find((a) => a.actionType === 3), c = tail.filter((a) => a.actionType === 3)[1];
  ok(ctrl && ctrl.actionHold === true, 'Ctrl held for the combination');
  ok(c && !c.actionHold, 'C pressed normally');
  ok(tail.some((a) => a.actionType === 5 && a.actionDelay >= 200), 'the pause before the click is kept');
  ok(tail[tail.length - 1]?.actionType === 9, 'the mouse click is the last step');
  await p.click('[data-rec]'); await wait(200); await p.click('[data-rec]'); await wait(800);
  ok(order(await macro(id)).length === order(m).length, 'an empty recording adds nothing');

  // widths
  for (const w of [1100, 1280, 1440, 1920]) {
    await p.setViewportSize({ width: w, height: 900 }); await p.goto(`${B}/ui/#/macros/${id}`, { waitUntil: 'networkidle' }); await wait(400);
    const over = await p.evaluate(() => { const main = document.querySelector('#main').getBoundingClientRect(); return [...document.querySelectorAll('.page *')].filter((e) => { const r = e.getBoundingClientRect(); return r.width && r.right > main.right + 1; }).length; });
    ok(!over, `layout at ${w}px`);
  }

  // delete the macro
  await p.click('[data-more]'); await wait(200);
  await p.click('[data-delmacro]'); await wait(900);
  ok(!(await macro(id)) && /#\/macros$/.test(p.url()), 'macro deleted, back to the form');
  ok(errs.length === 0, 'no page errors' + (errs.length ? ': ' + errs.join(' | ') : ''));
  await api('POST', '/__reset');
  await b.close();
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  process.exit(fails ? 1 : 0);
})();
