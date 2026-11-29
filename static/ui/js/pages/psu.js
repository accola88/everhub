// Power supplies (HXi / RMi over USB-HID or the Corsair Link dongle): output power and rails, fan mode.
// Same data and calls as the classic psu page (psu.js): channels flagged MainPSU / Output / Rail / HasSpeed /
// IsTemperatureProbe, fan mode via POST /api/psu/speed {fanMode}.
import { $, $$, esc, heat, ui, mount, poll, act, fmtT, tUnit } from '../core.js';
import { t, tName } from '../i18n.js';
import { post } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { head } from './device.js';
import { channelsOf } from './shared.js';

let stopPoll = null;
const num = (v) => (typeof v === 'number' && isFinite(v) ? v : 0);
// rated power from the model name (HX1000i -> 1000 W); unknown models show no percentage
const rated = (product) => +((String(product).match(/(\d{3,4})i?\b/) || [])[1] || 0);
const railName = (c) => { const m = /^(\d+(?:\.\d+)?)V/i.exec(c.name || ''); return m ? `${m[1] === '3' ? '3,3' : m[1]} V` : c.name; };

function parts(d) {
  const ch = channelsOf(d);
  return {
    main: ch.find((c) => c.MainPSU),
    out: ch.find((c) => c.Output),
    fan: ch.find((c) => c.HasSpeed && !c.MainPSU),
    rails: ch.filter((c) => c.Rail).sort((a, b) => parseFloat(b.name) - parseFloat(a.name))
  };
}

export async function render({ dev, sec }) {
  stopPoll?.();
  if (sec === 'fan') return renderFan(dev);
  return renderPower(dev);
}

function renderPower(dev) {
  const d = store.data[dev.serial] || {};
  const { main, out, rails } = parts(d);
  const max = rated(d.product || dev.product);
  const watts = num(out?.watts) || num(main?.watts);
  mount(`psu-power-${dev.serial}`, `
    ${head(dev)}
    <div class="hero">
      <div style="display:grid;justify-items:center;gap:6px">
        <div class="power-big"><span data-k="watts">${Math.round(watts)}</span><small>W</small></div>
        <div class="hint"><span data-k="share">${shareText(watts, max)}</span>${num(d.InputVoltage) > 0 ? ` · ${t('psu.input')} <span data-k="vin">${num(d.InputVoltage).toFixed(0)}</span> V` : ''}</div>
      </div>
    </div>
    <section>
      <h2 class="section-title">${t('psu.rails')}</h2>
      <div class="rail-row hint"><span></span><span>${t('ov.voltage')}</span><span>${t('ov.current')}</span><span>${t('ov.power')}</span></div>
      ${rails.map((c) => `<div class="rail-row" data-rail="${c.channelId}">
        <span>${esc(railName(c))}</span>
        <span class="big"><span data-k="v">${num(c.volts).toFixed(2)}</span><small class="u">V</small></span>
        <span class="big"><span data-k="a">${num(c.amps).toFixed(1)}</span><small class="u">A</small></span>
        <span class="big"><span data-k="w">${Math.round(num(c.watts))}</span><small class="u">W</small>${max ? `<div class="bar"><i data-k="bar" style="width:${Math.min(100, (num(c.watts) / max) * 100)}%"></i></div>` : ''}</span>
      </div>`).join('') || `<p class="empty-note">${t('psu.noRails')}</p>`}
    </section>
    ${ui.side(`<h3>${t('psu.state')}</h3>
      <div class="stats" style="border:0;padding:0">
        <div class="stat"><b data-k="vrm" style="color:${heat(main?.vrmTemperature, 'psu')}">${fmtT(main?.vrmTemperature)}</b><span>${t('psu.vrm')} ${tUnit()}</span></div>
        <div class="stat"><b data-k="case" style="color:${heat(main?.psuTemperature, 'psu')}">${fmtT(main?.psuTemperature)}</b><span>${t('psu.temp')} ${tUnit()}</span></div>
        <div class="stat"><b data-k="rpm">${rpmText(main, d)}</b><span>${t('unit.rpm')}</span></div>
      </div>`)}`);
  stopPoll = poll(async () => {
    if (!$('#main .power-big')) return stopPoll?.();
    const nd = await refreshDevice(dev.serial);
    const p = parts(nd), w = num(p.out?.watts) || num(p.main?.watts);
    const set = (k, v, root = document) => { const el = $(`[data-k="${k}"]`, root); if (el) el.textContent = v; };
    set('watts', Math.round(w)); set('share', shareText(w, max)); if (num(nd.InputVoltage) > 0) set('vin', num(nd.InputVoltage).toFixed(0));
    p.rails.forEach((c) => {
      const row = $(`[data-rail="${c.channelId}"]`); if (!row) return;
      set('v', num(c.volts).toFixed(2), row); set('a', num(c.amps).toFixed(1), row); set('w', Math.round(num(c.watts)), row);
      const bar = $('[data-k="bar"]', row); if (bar) bar.style.width = `${Math.min(100, (num(c.watts) / max) * 100)}%`;
    });
    const tv = (k, v) => { const el = $(`[data-k="${k}"]`); if (el) { el.textContent = fmtT(v); el.style.color = heat(v, 'psu'); } };
    tv('vrm', p.main?.vrmTemperature); tv('case', p.main?.psuTemperature); set('rpm', rpmText(p.main, nd));
  }, 1500);
}
const shareText = (w, max) => (max ? t('psu.share', { p: Math.round((w / max) * 100), max }) : t('psu.output'));
// the main entry carries the fan speed of HXi models; the separate fan channel is the fallback
const rpmText = (main, d) => { const r = num(main?.rpm) || num(parts(d).fan?.rpm); return r > 0 ? String(Math.round(r)) : '–'; };

function renderFan(dev) {
  const d = store.data[dev.serial] || {}, p = d.DeviceProfile || {};
  const modes = Object.entries(d.FanModes || {}).sort((a, b) => a[0] - b[0]).map(([k, v]) => [k, tName('psufan', v)]);
  mount(`psu-fan-${dev.serial}`, `
    ${head(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.psuFan')}</h2>
      <div class="set-list">
        ${ui.set(t('psu.fanMode'), ui.select(modes, String(p.FanMode ?? 0), t('psu.fanMode'), 'data-fanmode'), t('psu.fanModeHint'))}
        ${ui.set(t('ov.speed'), `<span class="ro"><span data-k="rpm">${rpmText(parts(d).main, d)}</span> ${t('unit.rpm')}</span>`)}
      </div>
    </section>`);
  $('[data-fanmode]').addEventListener('change', async (e) => {
    if (await act(post('/api/psu/speed', { deviceId: dev.serial, fanMode: +e.target.value }))) { await refreshDevice(dev.serial); rerenderNav(); }
  });
  stopPoll = poll(async () => {
    if (!$('[data-k="rpm"]')) return stopPoll?.();
    const nd = await refreshDevice(dev.serial);
    const el = $('[data-k="rpm"]'); if (el) el.textContent = rpmText(parts(nd).main, nd);
  }, 1500);
}
