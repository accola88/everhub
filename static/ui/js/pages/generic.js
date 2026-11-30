// Devices none of the categories recognises: the header shows the product, the page firmware and serial number.
import { esc, ui, mount } from '../core.js';
import { t } from '../i18n.js';
import { store } from '../app.js';
import { head } from './device.js';
import { deviceArt, bindDeviceArt } from './device-art.js';

export function render({ dev }) {
  const d = store.data[dev.serial] || {};
  mount(`generic-${dev.serial}`, `
    ${head(dev)}
    ${deviceArt(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.device')}</h2>
      <div class="set-list">
        ${d.firmware ? ui.set(t('dev.firmware'), `<span class="ro">${esc(d.firmware)}</span>`) : ''}
        ${ui.set(t('dev.serial'), `<span class="ro">${esc(dev.serial)}</span>`)}
      </div>
      <p class="hint" style="padding:16px 14px 0">${t('generic.none')}</p>
    </section>`);
  bindDeviceArt();
}
