// Wireless receivers (Slipstream, headset and controller dongles ...): firmware, serial, the polling rate where the
// receiver has one and the devices paired with it (read only, like the classic page). The SCUF OMEGA and SABRE v3 PRO
// receivers have their own pages (omega.js / sabre.js).
import { $, esc, ui, mount, act } from '../core.js';
import { t } from '../i18n.js';
import { post, productName } from '../api.js';
import { store, refreshDevice } from '../app.js';
import { head, deviceSymbol } from './device.js';

const has = (dev, m) => (dev.methods || []).includes(m);
const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);

// the receiver offers a polling rate select when the driver has the method and lists the rates (Slipstream, Slipstream V2)
const hasPolling = (dev, d) => has(dev, 'UpdatePollingRate') && !!d.PollingRates && Object.keys(d.PollingRates).length > 0;
// the field alone decides: an empty map means "nothing paired yet"
const hasPaired = (d) => !!d.PairedDevices && typeof d.PairedDevices === 'object';

// "1000 Hz / 1 msec" -> "1000 Hz", "Not Set" -> translated (as the mouse pages)
const rateLabel = (v) => (/^not set$/i.test(v) ? t('perf.notSet') : String(v).split(' / ')[0]);

export function render({ dev }) {
  const d = store.data[dev.serial] || {};
  const rows = [];
  if (d.firmware) rows.push(ui.set(t('dev.firmware'), `<span class="ro">${esc(d.firmware)}</span>`));
  rows.push(ui.set(t('dev.serial'), `<span class="ro">${esc(dev.serial)}</span>`));
  if (hasPolling(dev, d)) {
    rows.push(ui.set(t('perf.polling'), ui.select(sorted(d.PollingRates).map(([k, v]) => [k, rateLabel(v)]), String(d.DeviceProfile?.PollingRate ?? ''), t('perf.polling'), 'data-dpoll'), t('dg.pollHint')));
  }
  // paired devices: id (product id), product, serial; a device with its own page gets a link
  const paired = hasPaired(d) ? Object.entries(d.PairedDevices).sort((a, b) => a[0] - b[0]) : null;
  const pairedRow = ([id, p]) => {
    const serial = p?.serial ?? p?.Serial ?? '', name = productName(p?.product ?? p?.Product ?? '');
    const own = serial && store.devices.find((x) => x.serial === serial && !x.hidden);
    return ui.set(esc(name || `ID ${id}`), `<span class="ro">${esc(serial)}</span>${own ? `<a class="btn small" href="#/d/${encodeURIComponent(serial)}">${esc(t('ov.open'))}</a>` : ''}`, `ID ${esc(id)}`);
  };
  mount(`dongle-${dev.serial}`, `
    ${head(dev)}
    ${deviceSymbol(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.device')}</h2>
      <div class="set-list">${rows.join('')}</div>
      ${paired ? `<h2 class="section-title">${t('dg.paired')}</h2>
      ${paired.length ? `<div class="set-list" data-paired>${paired.map(pairedRow).join('')}</div>` : `<p class="empty-note" data-paired>${t('dg.none')}</p>`}` : ''}
    </section>`);
  const poll = $('[data-dpoll]');
  poll?.addEventListener('change', async (e) => {
    const was = String(store.data[dev.serial]?.DeviceProfile?.PollingRate ?? '');
    poll.disabled = true;   // the receiver restarts its listener while it switches (as the classic page)
    const ok = await act(post('/api/mouse/pollingRate', { deviceId: dev.serial, pollingRate: +e.target.value }));
    poll.disabled = false;
    if (ok) await refreshDevice(dev.serial); else poll.value = was;
  });
}
