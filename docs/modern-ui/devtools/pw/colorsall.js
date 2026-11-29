const REAL_K100 = process.env.K100_SERIAL || 'K100-SERIAL';   // serial of a real K100 of the service behind the dev server
const REAL_HUB = process.env.HUB_SERIAL || 'HUB-SERIAL';   // serial of a real iCUE LINK hub of the service behind the dev server
const { pickFx, fxIds, fxNames, curFx } = require('./fxsel');
const { chromium } = require('playwright-core');
const EXPECT = { static: 1, 'Hub:static': 0, rotator: 1, 'cpu-temperature': 3, 'gpu-temperature': 3, 'liquid-temperature': 3, 'probe-temperature': 3,
  rainbow: 0, pastelrainbow: 0, spiralrainbow: 0, pastelspiralrainbow: 0, watercolor: 0, nebula: 0, gradient: 0, off: 0 };
const pages = [['K100', 'http://127.0.0.1:27014/ui/#/d/' + REAL_K100 + '/light', '[data-kfx]', () => '.kb-host'],
               ['Hub', 'http://127.0.0.1:27014/ui/#/d/' + REAL_HUB + '/light', '[data-fx]', () => '.fan-tile[data-ch="1"]'],
               ['Memory', 'http://127.0.0.1:27014/ui/#/d/i2c8/light', '[data-mfx]', () => '.ram-art']];
(async () => {
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: 1440, height: 900 } });
  p.on('pageerror', (e) => console.log('[pageerror]', e.message));
  let bad = 0, total = 0;
  for (const [name, url, sel, area] of pages) {
    await p.goto(url, { waitUntil: 'networkidle' }); await p.waitForTimeout(900);
    const snap = () => p.evaluate((a) => { const host = document.querySelector(a); const root = host?.shadowRoot || host; return [...root.querySelectorAll('[style*="--kc"], .fled, .ram-led rect:first-child')].slice(0, 60).map((e) => e.getAttribute('fill') || e.style.getPropertyValue('--kc')).join('|'); }, area());
    const modes = (await fxIds(p, sel)).filter((m) => !['keyboard', 'led', ''].includes(m));
    for (const m of modes) {
      total++;
      await pickFx(p, m, sel); await p.waitForTimeout(1000);
      const n = await p.locator('.side [data-fx-c]').count(), want = EXPECT[`${name}:${m}`] ?? EXPECT[m] ?? 2;
      let follows = '-';
      if (n) {
        const before = await snap();
        await p.locator('.side [data-fx-c]').last().evaluate((i) => { i.value = '#ff00ff'; i.dispatchEvent(new Event('input', { bubbles: true })); });
        await p.waitForTimeout(800);
        follows = (await snap()) !== before ? 'ja' : 'nein';
      }
      await pickFx(p, modes.find((x) => x !== m), sel); await p.waitForTimeout(700);
      await pickFx(p, m, sel); await p.waitForTimeout(900);
      const kept = n ? (await p.locator('.side [data-fx-c]').last().inputValue()) === '#ff00ff' : '-';
      const ok = n === want && kept !== false;
      if (!ok) bad++;
      console.log(`${ok ? '  ' : '!!'} ${name.padEnd(6)} ${m.padEnd(20)} farben ${n}/${want}  vorschau ${follows.padEnd(4)}  bleibt ${kept}`);
    }
  }
  console.log(`\n${total - bad}/${total} effekte ok`);
  await b.close();
})();
