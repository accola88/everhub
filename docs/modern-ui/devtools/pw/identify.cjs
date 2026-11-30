// UI-only identification check. RGB commands are intercepted.
const { chromium } = require('playwright-core');
const assert = require('node:assert/strict');
const base = process.argv[2] || 'http://127.0.0.1:27019';

(async () => {
  const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', args: ['--no-sandbox'] });
  try {
    const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
    const errors = [], requests = [];
    page.on('pageerror', (err) => errors.push(err.message));
    await page.route('**/api/ui/devices', async (route) => {
      const response = await route.fetch(), json = await response.json();
      for (const dev of json.data) {
        if (['lsh.html', 'ccxt.html'].includes(dev.template)) dev.methods.push('IdentifyChannel', 'StopIdentify', 'IdentifySubChannel');
      }
      await route.fulfill({ response, json });
    });
    let slowStart;
    await page.route('**/api/ui/identify', async (route) => {
      const body = route.request().postDataJSON();
      requests.push(body);
      if (!body.stop && slowStart) await slowStart;
      await route.fulfill({ json: { code: 200, status: 1 } });
    });
    const list = await (await fetch(base + '/api/ui/devices')).json();
    const hub = list.data.find((d) => d.template === 'lsh.html');
    assert(hub, 'devserver needs a LINK hub');
    const goto = (dev, view) => page.goto(`${base}/ui/#/d/${dev.serial}/${view}`, { waitUntil: 'networkidle' });
    const hold = async (target) => {
      await target.hover();
      await page.mouse.down();
    };
    const checkHold = async (target, deviceId, hit = target) => {
      const first = requests.length;
      const channelId = +(await target.getAttribute('data-identify'));
      await hold(hit);
      await target.and(page.locator('.identify')).waitFor({ timeout: 5000 });
      assert.deepEqual(requests[first], { deviceId, channelId });
      const stopped = page.waitForResponse((r) => r.url().endsWith('/api/ui/identify') && r.request().postDataJSON()?.stop);
      await page.mouse.up();
      await stopped;
      assert.deepEqual(requests[first + 1], { deviceId, stop: true });
    };

    await goto(hub, 'fans');
    await page.locator('[data-arrange-open]').click();
    const mode = page.locator('[data-identify-mode]');
    const target = page.locator('.tile[draggable][data-identify]').first();
    assert.equal(await mode.count(), 1);
    assert.equal(await page.locator('button[data-identify]').count(), 0);
    await hold(target);
    await page.mouse.up();
    assert.equal(requests.length, 0, 'disabled mode does not send requests');
    await target.locator('[data-rename]').click();
    await target.locator('.rename-input').press('Escape');
    assert.equal(requests.length, 0, 'renaming with identify mode off does not send identify requests');
    await mode.check();
    const tiles = await page.locator('.tile[draggable][data-identify]').all();
    for (const tile of tiles) {
      assert.equal(await tile.getAttribute('data-identify'), await tile.getAttribute('data-ch'));
      await checkHold(tile, hub.serial, tile.locator('[data-rename]'));
      assert.equal(await tile.locator('.rename-input').count(), 0);
    }
    assert(await page.locator('.tile [data-rename]').count() > 0);
    assert(await page.locator('.tile[draggable="true"]').count() > 0);

    await goto(hub, 'light');
    await page.locator('.lrow[data-identify]').first().waitFor();
    assert.equal(await mode.count(), 1);
    await mode.check();
    const rows = await page.locator('.lrow[data-identify]').all();
    for (const row of rows) {
      assert.equal(await row.getAttribute('data-identify'), await row.getAttribute('data-ch'));
      await checkHold(row, hub.serial);
    }

    const core = list.data.find((d) => d.template === 'ccxt.html' && d.rgbChannels?.some((c) => c.fields.LedChannels > 0));
    if (core) {
      await goto(core, 'fans');
      await page.locator('[data-arrange-open]').click();
      await mode.check();
      assert.equal(await page.locator('.tile[draggable][data-identify]').count(), 0, 'PWM sockets are not RGB sockets');
      await checkHold(page.locator('[data-identify-ports] .tile[data-identify]').first(), core.serial);
    }
    // Keep a start request in flight across multiple lease intervals. Release
    // must send one stop after it settles, without replaying queued starts.
    await goto(hub, 'light');
    const slowTarget = page.locator('.lrow[data-identify]').first();
    await slowTarget.waitFor();
    await mode.check();
    await page.clock.install();
    let unblock;
    slowStart = new Promise((resolve) => { unblock = resolve; });
    const first = requests.length;
    const starting = page.waitForRequest((r) => r.url().endsWith('/api/ui/identify') && !r.postDataJSON()?.stop);
    await hold(slowTarget);
    await starting;
    await page.clock.fastForward(4100);
    await page.clock.fastForward(4100);
    const stopping = page.waitForResponse((r) => r.url().endsWith('/api/ui/identify') && r.request().postDataJSON()?.stop);
    await page.mouse.up();
    unblock();
    slowStart = null;
    await stopping;
    assert.deepEqual(requests.slice(first).map((r) => !!r.stop), [false, true]);
    assert.deepEqual(errors, []);
    console.log(`Identify mode passed for ${tiles.length} arrange tiles and ${rows.length} RGB rows, including hold, release and separate RGB ports.`);
  } finally { await browser.close(); }
})().catch((err) => { console.error(err); process.exitCode = 1; });
