const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { chromium } = require('playwright-core');
const URL = 'http://127.0.0.1:27014/ui/#/d/' + REAL_HUB + '/lcd';
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  let stageReq = 0; p.on('request', (r) => { const u = r.url(); if ((u.includes('/lcd/modepreview') && r.method() === 'POST') || (u.includes('/lcd/modepreview') && u.includes('frame=')) || u.includes('/lcd/preview')) stageReq++; });
  await p.goto(URL, { waitUntil: 'load' }); await p.waitForTimeout(2500);
  const sig = () => p.evaluate(() => { const c = document.querySelector('[data-lcd]'), g = c.getContext('2d', { willReadFrequently: true }); const d = g.getImageData(100, 100, 520, 520).data; let h = 0, sum = 0; for (let i = 0; i < d.length; i += 7) { h = (h * 31 + d[i]) >>> 0; sum += d[i]; } return [h, sum]; });
  const modes = await p.locator('[data-mode]').evaluateAll((els) => els.map((e) => [e.dataset.mode, e.querySelector('.mt-label').textContent]));
  for (const [m, name] of (process.env.ONLY_CTRL ? [] : modes)) {
    await p.locator(`[data-mode="${m}"]`).click(); await p.waitForTimeout(2000);
    stageReq = 0; const seen = new Set(); let blank = true;
    const dur = m === '10' || m === '102' ? 3000 : 20000, step = m === '10' || m === '102' ? 100 : 1000;
    for (let t = 0; t < dur; t += step) { const [h, sum] = await sig(); seen.add(h); if (sum > 50000) blank = false; await p.waitForTimeout(step); }
    console.log(`${name.replace(/­/g, '').padEnd(20)} sichtbar:${blank ? 'NEIN' : 'ja '}  verschiedene Bilder:${String(seen.size).padStart(3)}  neue Backend-Bilder/s:${(stageReq / (dur / 1000)).toFixed(1)}`);
  }
  // every control of the 5 custom modes: does the preview react without saving?
  for (const m of ['100', '101', '102', '103', '104']) {
    await p.locator(`[data-mode="${m}"]`).click(); await p.waitForTimeout(2200);
    const ctrls = await p.locator('.side [data-pc], .side [data-pn], .side [data-ps], .side [data-pt], .side [data-anim-bg]').evaluateAll((els) => els.map((e) => e.getAttribute('data-pc') ? ['pc', e.getAttribute('data-pc')] : e.getAttribute('data-pn') ? ['pn', e.getAttribute('data-pn')] : e.getAttribute('data-ps') ? ['ps', e.getAttribute('data-ps')] : e.getAttribute('data-pt') ? ['pt', e.getAttribute('data-pt')] : ['bg', e.getAttribute('data-anim-bg')]));
    ctrls.sort((a, b) => (a[0] === 'ps') - (b[0] === 'ps'));   // sensors last (GPU reads 0 here -> empty gauge)
    const res = [];
    for (const [kind, key] of ctrls) {
      const before = (await sig())[0]; const sel = `.side [data-${kind === 'bg' ? 'anim-bg' : kind}="${key}"]`;
      await p.locator(sel).evaluate((el, kind) => {
        const fire = (t) => el.dispatchEvent(new Event(t, { bubbles: true }));
        if (kind === 'pc') { el.value = el.value === '#ff00ff' ? '#00ff00' : '#ff00ff'; fire('input'); }
        else if (kind === 'pn') { el.value = String(+el.value === +el.max ? +el.min : +el.max); fire('input'); }
        else if (kind === 'ps') { el.selectedIndex = (el.selectedIndex + 1) % el.options.length; fire('change'); }
        else if (kind === 'pt') { el.checked = !el.checked; fire('change'); }
        else el.click();
      }, kind);
      let ok = false; for (let i = 0; i < 25 && !ok; i++) { await p.waitForTimeout(80); ok = (await sig())[0] !== before; }
      res.push(`${key}:${ok ? 'ok' : 'NEIN'}`);
    }
    console.log(`Modus ${m} Regler ->`, res.join('  '));
  }
  await b.close();
})();
