// ENVISION system settings, using the same rows and groups as the OMEGA.
import { $$, esc, ui, mount, act, battText } from '../core.js';
import { t, tName } from '../i18n.js';
import { post } from '../api.js';
import { refreshDevice } from '../app.js';
import { CSS_COMMON } from './omega-common.js';
import { KEYSET_CSS } from './omega-sys.js';
import { head, deviceSymbol } from './device.js';
import { has, prof, sorted } from './envision-common.js';

const row = (label, ctl, sub = '') => ui.set(esc(label), ctl, esc(sub));
const ro = (value) => `<span class="ro">${esc(value)}</span>`;
const group = (title, rows, hint = '') => rows.length ? `
  <section>
    <h2 class="section-title">${esc(title)}</h2>
    <div class="set-list">${rows.join('')}</div>
    ${hint ? `<p class="hint om-ks-hint">${esc(hint)}</p>` : ''}
  </section>` : '';

function settings(dev, d) {
  const p = prof(d);
  const vibration = has(dev, 'ProcessControllerVibration') ? ['Left', 'Right'].map((side, i) => {
    const label = t(i === 0 ? 'env.vibLeft' : 'env.vibRight');
    const value = Math.max(0, Math.min(100, Number(p[`${side}VibrationValue`]) || 0));
    return row(label, ui.slider(0, 100, value, label, ' %', 1, `data-vib="${i}"`));
  }) : [];
  const sleep = has(dev, 'UpdateSleepTimer') && d.Usb !== true && d.SleepModes
    ? [row(t('dev.sleep'), ui.select(sorted(d.SleepModes).map(([k, v]) => [k, tName('sleep', v)]),
      String(p.SleepMode ?? ''), t('dev.sleep'), 'data-sleep'), t('dev.sleepHint'))] : [];
  // in the scheme of the OMEGA's device page: the controller's settings (here the vibration), then energy
  return group(t('om.g.ctrl'), vibration, t('env.vibHint')) + group(t('om.g.power'), sleep);
}

export function bindEnvisionSettings(dev, root) {
  $$('[data-sleep], [data-vib]', root).forEach((field) => {
    let saved = field.value;
    field.addEventListener('change', async () => {
      if (field.disabled || field.value === saved) return;
      const value = field.value, vibration = field.hasAttribute('data-vib');
      const payload = vibration ? { vibrationModule: +field.dataset.vib, vibrationValue: +value } : { sleepMode: +value };
      field.disabled = true;
      try {
        if (await act(post(vibration ? '/api/controller/vibration' : '/api/controller/sleep', { deviceId: dev.serial, ...payload }))) {
          saved = value;
          await refreshDevice(dev.serial).catch(() => {});
        }
      } finally {
        field.value = saved;
        if (vibration) field.dispatchEvent(new Event('input'));
        field.disabled = false;
      }
    });
  });
}

export function renderSystem({ dev, d }) {
  const info = [
    ...(Number.isFinite(d.BatteryLevel) && d.BatteryLevel > 0 ? [row(t('om.batt'), battText(d.BatteryLevel))] : []),
    ...(typeof d.Usb === 'boolean' ? [row(t('om.conn'), ro(t(d.Usb ? 'om.cable' : 'om.wireless')))] : []),
    ...(d.firmware ? [row(t('dev.firmware'), ro(d.firmware))] : []),
    row(t('om.serial'), ro(dev.serial))
  ];
  const page = mount(`env-${dev.serial}-device`, `
    ${head(dev)}
    ${deviceSymbol(dev)}
    <div class="om-system">
      ${group(t('nav.device'), info)}
      ${settings(dev, d)}
      <p class="hint om-ks-hint">${esc(t('om.fwHint'))}</p>
    </div>
    <style>${CSS_COMMON}${KEYSET_CSS}</style>`, 'wide om-page');
  bindEnvisionSettings(dev, page);
}
