const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
// Application profiles (#/apps): search a program (names only, no .exe), next free global profile, enable/manual,
// start/end profile per device, remove, delete.   node appact.js   (test devserver 27014 emulates /api/application/*)
const { chromium } = require('playwright-core');
const B = 'http://127.0.0.1:27014';
const K100 = REAL_K100;
let fails = 0;
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails++; };
const profiles = async () => (await (await fetch(B + '/api/application/profiles')).json()).data || {};

(async () => {
  await fetch(B + '/__reset', { method: 'POST' });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  const errs = []; p.on('pageerror', (e) => errs.push(e.message));
  p.on('dialog', (d) => d.accept());
  const wait = (ms = 500) => p.waitForTimeout(ms);

  await p.goto(B + '/ui/#/', { waitUntil: 'networkidle' }); await wait(300);
  await p.click('[data-appnav]'); await wait(500);
  ok(/#\/apps\/new$/.test(p.url()) || /#\/apps$/.test(p.url()), 'no profiles: Anwendungen opens the search');
  ok(await p.isHidden('[data-hits]'), 'no list before typing');
  ok(!(await p.content()).includes('.exe'), 'no program files shown');
  await p.fill('[data-q]', 'counter'); await wait(200);
  const hits = await p.locator('.app-hit').allInnerTexts();
  ok(hits.length >= 1 && hits.length <= 8 && hits.some((h) => /Counter-Strike 2/.test(h)), `search shows few matches (${hits.length})`);
  await p.fill('[data-q]', 'cs2'); await wait(200);
  ok((await p.locator('.app-hit').allInnerTexts()).some((h) => /Counter-Strike 2/.test(h)), 'search also finds the program file name');
  await p.fill('[data-q]', 'zzzz'); await wait(200);
  ok(await p.isVisible('[data-none]'), 'no-match note');
  await p.fill('[data-q]', 'counter-strike 2'); await wait(200);
  await p.press('[data-q]', 'Enter'); await wait(900);
  ok(/#\/apps\/counterstrike2$/.test(p.url()) && (await profiles()).counterstrike2, 'Enter creates the profile and opens it');
  ok(!(await p.content()).includes('cs2'), 'profile page shows no program file');

  // add a device: row appears, end profile = its current profile; then the start profile
  await p.selectOption('[data-adddev]', K100); await wait(900);
  let pr = (await profiles()).counterstrike2;
  ok(!!pr.passiveProfiles[K100], `device added with an end profile (${pr.passiveProfiles[K100]})`);
  const start = await p.locator(`[data-serial="${K100}"] [data-act] option`).evaluateAll((o) => o.map((x) => x.value).filter(Boolean));
  await p.selectOption(`[data-serial="${K100}"] [data-act]`, start[start.length - 1]); await wait(800);
  pr = (await profiles()).counterstrike2;
  ok(pr.activeProfiles[K100] === start[start.length - 1], 'start profile saved');
  await p.locator('[data-en]').click({ force: true }); await wait(700);
  ok((await profiles()).counterstrike2.enabled === false, 'Aktiv off saved');
  await p.locator('[data-man]').click({ force: true }); await wait(700);
  ok((await profiles()).counterstrike2.manual === true && await p.isVisible('.mc-hint'), 'manual saved, key hint shown');
  ok((await p.innerText('.app-row.head')).includes('Eingeschaltet'), 'manual: columns read on / off');
  await p.hover(`[data-serial="${K100}"]`); await p.click(`[data-serial="${K100}"] [data-rm]`); await wait(800);
  pr = (await profiles()).counterstrike2;
  ok(!pr.activeProfiles[K100] && !pr.passiveProfiles[K100], 'device removed');

  // next free global profile
  await p.click('[data-appsec="new"]'); await wait(500);
  const g = await p.innerText('[data-global]');
  await p.click('[data-global]'); await wait(900);
  ok(/Global Profile 1/.test(g) && (await profiles()).openlinkhubgp1?.manual === true, 'global profile 1 created (manual)');
  await p.click('[data-appsec="new"]'); await wait(500);
  ok(/Global Profile 2/.test(await p.innerText('[data-global]')), 'then global profile 2 is offered');
  ok(await p.locator('[data-appsec]').count() === 3, 'sidebar lists both profiles and "+ Neue Anwendung"');

  for (const w of [1100, 1280, 1440, 1920]) {
    await p.setViewportSize({ width: w, height: 900 });
    for (const h of ['#/apps/counterstrike2', '#/apps/new']) {
      await p.goto(B + '/ui/' + h, { waitUntil: 'networkidle' }); await wait(300);
      const over = await p.evaluate(() => { const m = document.querySelector('#main').getBoundingClientRect(); return [...document.querySelectorAll('.page *')].filter((e) => { const r = e.getBoundingClientRect(); return r.width && r.right > m.right + 1; }).length; });
      if (over) ok(false, `${h} at ${w}px: ${over} elements overflow`);
    }
  }
  ok(true, 'layout checked at 1100/1280/1440/1920');

  await p.goto(B + '/ui/#/apps/counterstrike2', { waitUntil: 'networkidle' }); await wait(400);
  await p.click('[data-delapp]'); await wait(900);
  ok(!(await profiles()).counterstrike2, 'profile deleted');
  ok(errs.length === 0, 'no page errors' + (errs.length ? ': ' + errs.join(' | ') : ''));
  await fetch(B + '/__reset', { method: 'POST' });
  await b.close();
  console.log(fails ? `${fails} FAILED` : 'ALL OK');
  process.exit(fails ? 1 : 0);
})();
