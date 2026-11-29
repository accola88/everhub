// Every keyboard driver (fake kb-<driver> from kbfakes.auto_specs, devserver DEVFAKES=1 on :27015):
// visits every section, checks page errors / failed requests / overflow, that the keyboard is drawn,
// and prints the sections each model gets. Usage: node kbevery.js [width]
const { chromium } = require('playwright-core');
const W = +(process.argv[2] || 1440), PREFIX = process.argv[3] || 'kb-', BASE = 'http://127.0.0.1:27015/ui/';
(async () => {
  await fetch('http://127.0.0.1:27015/__reset', { method: 'POST' });
  const b = await chromium.launch({ executablePath: '/usr/bin/chromium' });
  const p = await b.newPage({ viewport: { width: W, height: 1000 } });
  let errs = [];
  p.on('pageerror', (e) => errs.push('pageerror ' + e.message));
  p.on('response', (r) => { if (r.status() >= 400) errs.push(`http ${r.status()} ${r.url().replace('http://127.0.0.1:27015', '')}`); });
  const devs = (await (await fetch('http://127.0.0.1:27015/api/ui/devices')).json()).data.filter((d) => d.serial.startsWith(PREFIX));
  await p.goto(BASE, { waitUntil: 'load' }); await p.waitForTimeout(1200);
  let bad = 0;
  for (const d of devs) {
    await p.goto(BASE + `#/d/${d.serial}/`, { waitUntil: 'load' }); await p.waitForTimeout(900);
    const secs = await p.$$eval(`#nav .sub-item[data-dev="${d.serial}"]`, (s) => s.map((x) => x.dataset.sec));
    const notes = [];
    for (const sec of secs) {
      errs = [];
      await p.goto(BASE + `#/d/${d.serial}/${sec}`, { waitUntil: 'load' }); await p.waitForTimeout(1300);
      const info = await p.evaluate(() => {
        const host = document.querySelector('[data-kbhost]');
        const keys = host?.shadowRoot ? host.shadowRoot.querySelectorAll('[data-key]').length : -1;
        const t = document.querySelector('#main')?.innerText || '';
        const count = (sel) => document.querySelectorAll(sel).length;
        return { keys, stages: count('#main [data-st]'), mkeys: count('#main [data-mk]'), zones: count('#main [data-zone]'), hscroll: document.documentElement.scrollWidth > document.documentElement.clientWidth + 1, bad: /undefined|NaN|\[object/.test(t),
          scopes: [...document.querySelectorAll('#main [data-ksel]')].map((x) => x.dataset.ksel).join(',') };
      });
      if (['light', 'keys', 'actuation'].includes(sec) && info.keys === 0) notes.push(`${sec}: keyboard not drawn`);
      if (info.hscroll) notes.push(`${sec}: hscroll`);
      if (info.bad) notes.push(`${sec}: bad text`);
      if (errs.length) notes.push(`${sec}: ${[...new Set(errs)].join(' ; ')}`);
      if (sec === 'light' && info.keys > 0) notes.push(`keys ${info.keys}, scopes ${info.scopes || '-'}`);
      if (PREFIX === 'm-' && sec === 'dpi') { if (!info.stages) notes.push('dpi: no stages'); else notes.push(`stages ${info.stages}`); }
      if (PREFIX === 'm-' && sec === 'keys') { if (!info.mkeys) notes.push('keys: no buttons'); else notes.push(`buttons ${info.mkeys}`); }
      if (PREFIX === 'm-' && sec === 'light') notes.push(`zones ${info.zones}`);
    }
    const fail = notes.some((n) => /not drawn|hscroll|bad text|pageerror|http|no stages|no buttons/.test(n));
    if (fail) bad++;
    console.log(`${fail ? 'FAIL' : 'ok  '} ${d.serial.padEnd(20)} ${secs.join(',').padEnd(42)} ${notes.join(' | ')}`);
  }
  console.log(bad ? `${bad} FAILED` : `ALL OK (${devs.length} devices)`);
  await b.close();
})();
