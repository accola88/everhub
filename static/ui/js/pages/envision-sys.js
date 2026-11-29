// SCUF Envision Pro: the "Gerät" page after the OMEGA's: battery, connection, firmware, serial number, sleep timer and the strength of the
// two vibration motors (what the driver has: UpdateSleepTimer, ProcessControllerVibration; requests as the classic page sends them).
import { $, $$, esc, ui, mount, act } from '../core.js';
import { t, tName } from '../i18n.js';
import { post } from '../api.js';
import { refreshDevice } from '../app.js';
import { head } from './device.js';
import { CSS_COMMON } from './omega-common.js';
import { has, prof, sorted } from './envision-common.js';

const row = (label, ctl, sub = '') => ui.set(esc(label), ctl, sub ? esc(sub) : '');
const ro = (v) => `<span class="ro">${esc(v)}</span>`;

export function renderSystem({ dev, d, again }) {
  const p = prof(d);
  const rows = [
    typeof d.BatteryLevel === 'number' && d.BatteryLevel > 0 ? row(t('om.batt'), ro(`${d.BatteryLevel} %`)) : '',
    row(t('om.conn'), ro(d.Usb === true ? t('om.cable') : t('om.wireless'))),
    d.firmware ? row(t('dev.firmware'), ro(d.firmware)) : '',
    row(t('om.serial'), ro(dev.serial))
  ];
  // sleep timer of a wireless controller (on the cable it does not sleep), like the generic device page
  if (has(dev, 'UpdateSleepTimer') && d.SleepModes && d.Usb !== true) {
    const opts = sorted(d.SleepModes).map(([k, v]) => [k, tName('sleep', v)]);
    rows.push(row(t('dev.sleep'), ui.select(opts, String(p.SleepMode ?? ''), t('dev.sleep'), 'data-sleep'), t('dev.sleepHint')));
  }
  const vib = has(dev, 'ProcessControllerVibration')
    ? [[0, 'Left', t('env.vibLeft')], [1, 'Right', t('env.vibRight')]].map(([i, L, label]) => row(label, ui.slider(0, 100, Math.max(0, Math.min(100, +p[`${L}VibrationValue`] || 0)), label, ' %', 1, `data-vib="${i}"`))) : [];
  mount(`env-${dev.serial}-device`, `
    ${head(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.device')}</h2>
      <div class="set-list">${rows.join('')}</div>
      ${vib.length ? `<h2 class="section-title">${t('ct.vibration')}</h2>
      <div class="set-list">${vib.join('')}</div>
      <p class="hint" style="padding:12px 14px 0">${t('env.vibHint')}</p>` : ''}
      <p class="hint" style="padding:16px 14px 0">${t('om.fwHint')}</p>
    </section>
    <style>${CSS_COMMON}</style>`, 'wide om-page');
  $('[data-sleep]')?.addEventListener('change', async (e) => { if (await act(post('/api/controller/sleep', { deviceId: dev.serial, sleepMode: +e.target.value }))) await refreshDevice(dev.serial); else again(); });
  // the driver gives a short pulse on every change, so the strength can be felt: sent when the slider is let go
  $$('[data-vib]').forEach((r) => r.addEventListener('change', async () => {
    if (await act(post('/api/controller/vibration', { deviceId: dev.serial, vibrationModule: +r.dataset.vib, vibrationValue: +r.value }))) await refreshDevice(dev.serial);
  }));
}
