// Screenshots for the README (docs/screenshots/*.png), taken from a dev server that shows only placeholder devices:
//   DEVFAKES=1 SHOWCASE=test-lsh,test-elite,test-cduo,test-psu,test-xc7,kbtest-k100-uk,test-k70max,sabre-test,omega-test,p5-virtuosorgbxtw,capture-test \
//     python3 devserver.py <repo> 27021 &
//   node readme-shots.js [BASE] [OUT_DIR]
// Before the pictures it prepares that dev server (it only remembers, nothing reaches a device): English UI, no drive temperatures,
// the showcase devices on the overview; the lighting page picks a rainbow effect for all fans, the capture card is read once. Refuses the installed service (27003).
const { chromium } = require('playwright-core');
const path = require('path');

const BASE = (process.argv[2] || 'http://127.0.0.1:27021').replace(/\/$/, '');
const OUT = process.argv[3] || path.join(__dirname, '../../../screenshots');
const SHOTS = [
  ['overview', '#/'],
  ['fans', '#/d/test-lsh/fans'],
  ['lighting', '#/d/test-lsh/light', async (p) => { await p.selectOption('[data-fx-all]', 'spiralrainbow'); }],
  ['lcd', '#/d/test-lsh/lcd'],
  ['keyboard', '#/d/kbtest-k100-uk/light'],
  ['keyboard-keys', '#/d/kbtest-k100-uk/keys'],
  ['mouse', '#/d/sabre-test/dpi'],
  ['controller', '#/d/omega-test/sticks'],
  ['headset', '#/d/p5-virtuosorgbxtw/eq'],
  ['psu', '#/d/test-psu/power'],
  ['capture', '#/d/capture-test/settings', async (p) => { await p.getByRole('button', { name: 'Read again' }).click(); }],
  ['settings', '#/settings/ui'],
];

const OVERVIEW = ['test-lsh', 'test-elite', 'test-psu'];
async function call(method, url, body) {
  const r = await fetch(BASE + url, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
  return r.json();
}

(async () => {
  if (/:27003\b/.test(BASE)) throw new Error('never the installed service');
  await call('POST', '/api/dashboard/update', { languageCode: 'en_US', showDisk: false });
  const cur = (await call('GET', '/api/dashboard/devices/get')).devices || [];
  for (const s of cur) if (!OVERVIEW.includes(s)) await call('DELETE', '/api/dashboard/devices/delete', { deviceId: s });
  for (const s of OVERVIEW) if (!cur.includes(s)) await call('POST', '/api/dashboard/devices/add', { deviceId: s });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium', args: ['--no-sandbox'] });
  const p = await b.newPage({ viewport: { width: 1600, height: 1000 } });
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  p.on('dialog', (d) => d.accept());   // "reading interrupts the video" of the capture card
  for (const [name, hash, prepare] of SHOTS) {
    await p.goto(`${BASE}/ui/${hash}`, { waitUntil: 'load' });
    await p.waitForTimeout(3000);   // live values, drawings and the lighting preview settle
    if (prepare) { await prepare(p); await p.waitForTimeout(5000); }   // the toast of the action has gone again
    await p.mouse.move(0, 999);     // no hover state in the picture
    await p.screenshot({ path: path.join(OUT, `${name}.png`) });
    console.log('saved', name);
  }
  await b.close();
  if (errors.length) { console.log('page errors:\n' + errors.join('\n')); process.exitCode = 1; }
})();
