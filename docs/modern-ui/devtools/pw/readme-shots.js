// Screenshots for the README (docs/screenshots/*.png), taken from a dev server that shows only placeholder devices:
// Start the LCD harness first (see the devtools README).
//   DEVFAKES=1 LCD_HARNESS=http://127.0.0.1:27018 SHOWCASE=test-lsh,test-elite,test-psu,test-lt100,kbtest-k100-uk,sabre-test,m-scimitarw,m-darkstarw,omega-test,p5-scufenvisionprow,p5-virtuosorgbxtw,p5-hs80rgbw,mem-dominator,capture-test \
//     python3 devserver.py <repo> 27021 &
//   node readme-shots.js [BASE] [OUT_DIR] [SHOT ...]
// Before the pictures it prepares that dev server (it only remembers, nothing reaches a device): English UI, no drive temperatures,
// the showcase devices on the overview; the lighting page picks a rainbow effect for all fans, the capture card is read once. Refuses the installed service (27003).
const { chromium } = require('playwright-core');
const path = require('path');
const fs = require('node:fs/promises');

const BASE = (process.argv[2] || 'http://127.0.0.1:27021').replace(/\/$/, '');
const OUT = process.argv[3] || path.join(__dirname, '../../../screenshots');
const SHOTS = [
  ['overview', '#/'],
  ['fans', '#/d/test-lsh/fans'],
  ['fan-curve', '#/d/test-lsh/fans/edit/1'],
  ['lighting', '#/d/test-lsh/light', async (p) => { await p.selectOption('[data-fx-all]', 'spiralrainbow'); }],
  ['lcd', '#/d/test-lsh/lcd', async (p) => {
    await p.waitForFunction(() => {
      const canvas = document.querySelector('[data-lcd]');
      if (!canvas) return false;
      const pixels = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
      return pixels.some((value, i) => i % 4 !== 3 && value > 80);
    });
  }],
  ['keyboard', '#/d/kbtest-k100-uk/light'],
  ['keyboard-keys', '#/d/kbtest-k100-uk/keys'],
  ['keyboard-studio', '#/d/kbtest-k100-uk/keys', async (p) => {
    await p.locator('.ks-kb [data-kbhost] [data-key]').first().waitFor();
    await p.keyboard.press('w');
    await p.locator('[data-ka-delay]').waitFor();
    await p.locator('[data-ka-cat="key"]').click();
    await p.locator('[data-ka-q]').waitFor();
  }],
  ['mouse', '#/d/sabre-test/dpi'],
  ['sabre-v3-pro', '#/d/sabre-test/keys', async (p) => {
    await p.locator('.ms-lab[data-mkey="16"]').click();
    await p.locator('.ms-lab.sel[data-mkey="16"]').waitFor();
    await p.locator('[data-ka-cat="mouse"]').click();
  }],
  ['mouse-keys', '#/d/m-scimitarw/keys'],
  ['mouse-lighting', '#/d/m-darkstarw/light'],
  ['controller', '#/d/omega-test/sticks'],
  // studio view: G1 carries a keyboard key (Ctrl+F13 on the fake), so its keyboard category opens
  ['scuf-omega-keys', '#/d/omega-test/keys', async (p) => {
    await p.locator('button.om-lab[data-box="24"]').click();
    await p.locator('button.om-lab.sel[data-box="24"]').waitFor();
    await p.locator('.omst .ka-cap[aria-pressed="true"]').waitFor();
  }],
  // a macro recorded from the keyboard on P1 (a draft: nothing is saved)
  ['scuf-omega-macro', '#/d/omega-test/keys', async (p) => {
    await p.locator('button.om-lab[data-box="20"]').click();
    await p.locator('[data-st-cat="macro"]').click();
    await p.locator('[data-rec]').click();
    for (const key of ['KeyG', 'KeyG']) { await p.keyboard.press(key, { delay: 60 }); await p.waitForTimeout(140); }
    await p.locator('[data-rec]').click();
    await p.locator('[data-adddelay]').click();
    await p.locator('[data-addpad]').click();
  }],
  ['scuf-omega-device', '#/d/omega-test/device'],
  // studio view with A chosen: the controller buttons it can take, in their groups
  ['envision', '#/d/p5-scufenvisionprow/keys', async (p) => {
    await p.locator('button.env-key-label[data-box="8"]').click();
    await p.locator('button.env-key-label.sel[data-box="8"]').waitFor();
    await p.locator('.envst .pad-cap[aria-pressed="true"]').waitFor();
  }],
  ['headset', '#/d/p5-virtuosorgbxtw/eq'],
  ['headset-lighting', '#/d/p5-hs80rgbw/light'],
  ['lt100', '#/d/test-lt100/light'],
  ['memory', '#/d/mem-dominator/light'],
  ['psu', '#/d/test-psu/power'],
  ['capture', '#/d/capture-test/video', async (p) => { await p.locator('[data-cap-read]').click(); await p.locator('[data-cap-edid]').waitFor({ state: 'attached' }); }],
  ['capture-rgb', '#/d/capture-test/rgb'],
  ['settings', '#/settings/ui'],
];

const selected = new Set(process.argv.slice(4));
const shots = SHOTS.filter(([name]) => !selected.size || selected.has(name));
const HEIGHTS = {
  overview: 840, fans: 810, 'fan-curve': 790, lighting: 760, lcd: 930, keyboard: 900,
  'keyboard-keys': 810, 'keyboard-studio': 1030, mouse: 760, 'sabre-v3-pro': 960, 'mouse-keys': 1040,
  controller: 1170, 'scuf-omega-keys': 1330, 'scuf-omega-macro': 1250, 'scuf-omega-device': 1300, headset: 760,
  psu: 740, capture: 1190, settings: 740,
  'mouse-lighting': 900, envision: 940, 'headset-lighting': 820, lt100: 820, memory: 820, 'capture-rgb': 900,
};
const OVERVIEW = ['test-lsh', 'test-elite', 'test-psu'];
async function call(method, url, body) {
  const r = await fetch(BASE + url, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
  return r.json();
}

(async () => {
  if (selected.size && shots.length !== selected.size) throw new Error('Unknown screenshot name');
  if (/:27003\b/.test(BASE)) throw new Error('never the installed service');
  const fakes = new Set((await call('GET', '/__fakes')).serials || []);
  const shown = (await call('GET', '/api/ui/devices')).data || [];
  if (!shown.length || shown.some((d) => !fakes.has(d.serial))) throw new Error('Use an isolated devserver with SHOWCASE and fake devices only');
  await fs.mkdir(OUT, { recursive: true });
  await call('POST', '/api/dashboard/update', { languageCode: 'en_US', showCpu: false, showGpu: false, showDisk: false });
  await call('POST', '/api/ui/layout/update', { key: 'viewStyle', value: 'studio' });
  const profile = 'Radiator';
  const points = [{ x: 0, y: 25 }, { x: 28, y: 30 }, { x: 35, y: 42 }, { x: 42, y: 60 }, { x: 50, y: 88 }, { x: 57, y: 100 }, { x: 200, y: 100 }];
  // a second run on the same dev server finds the curve already there
  const known = (await call('GET', '/api/temperatures/')).data || {};
  const created = known[profile] ? { status: 1 } : await call('POST', '/api/temperatures/new', { profile, sensor: 2 });
  if (created.status !== 1) throw new Error('Cannot create the screenshot curve. Start a fresh devserver.');
  const saved = await call('PUT', '/api/temperatures/updateGraph', { profile, updateType: 1, points });
  if (saved.status !== 1) throw new Error('Cannot set the screenshot curve');
  const assigned = await call('POST', '/api/speed', { deviceId: 'test-lsh', channelId: 1, profile });
  if (assigned.status !== 1) throw new Error('Cannot assign the screenshot curve');
  const cur = (await call('GET', '/api/dashboard/devices/get')).devices || [];
  for (const s of cur) if (!OVERVIEW.includes(s)) await call('DELETE', '/api/dashboard/devices/delete', { deviceId: s });
  for (const s of OVERVIEW) if (!cur.includes(s)) await call('POST', '/api/dashboard/devices/add', { deviceId: s });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium', args: ['--no-sandbox'] });
  try {
    const p = await b.newPage({ viewport: { width: 1440, height: 1000 } });
    // The layout fixture carries the K100's assignment types in its device
    // response. Use those same types for the separate endpoint Studio reads.
    const k100 = (await call('GET', '/api/devices/kbtest-k100-uk')).device;
    await p.route('**/api/keyboard/assignmentsTypes/kbtest-k100-uk', (route) =>
      route.fulfill({ json: { status: 1, data: k100.KeyAssignmentTypes } }));
    const errors = [];
    p.on('pageerror', (e) => errors.push(e.message));
    p.on('dialog', (d) => d.accept());   // "reading interrupts the video" of the capture card
    for (const [name, hash, prepare] of shots) {
      await p.setViewportSize({ width: 1440, height: HEIGHTS[name] });
      await p.goto(`${BASE}/ui/?shot=${name}${hash}`, { waitUntil: 'load' });
      await p.locator('#main > .page').waitFor();
      await p.waitForTimeout(800);   // live values, drawings and the lighting preview settle
      if (prepare) { await prepare(p); if (name !== 'lcd') await p.waitForTimeout(4000); }   // the toast of the action has gone again
      await p.mouse.move(0, HEIGHTS[name] - 1);     // no hover state in the picture
      const uiNotice = p.locator('#main .empty-note').first();
      if (await uiNotice.count() && /failed to load|no device connected/i.test(await uiNotice.innerText())) {
        throw new Error(`Screenshot page did not render: ${name}`);
      }
      await p.screenshot({
        path: path.join(OUT, `${name}.png`),
        animations: 'disabled',
        // Omit the demo build footer and outbound link from documentation images.
        style: '#rail-foot, #nav-tools a[href^="https://github.com/"] { display: none !important; }',
      });
      console.log('saved', name);
    }
    if (errors.length) { console.log('page errors:\n' + errors.join('\n')); process.exitCode = 1; }
  } finally { await b.close(); }
})().catch((err) => { console.error(err); process.exitCode = 1; });
