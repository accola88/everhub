// Device header (name, battery, firmware, user-profile menu) and the generic "Device" settings page.
import { $, $$, esc, ui, mount, toast, act, battIcon, heat, fmtT, tUnit, ICON } from '../core.js';
import { t, tName, layoutName } from '../i18n.js';
import { api, post } from '../api.js';
import { store, refreshDevice } from '../app.js';

export const titleOf = (dev) => dev.product; // same as the classic sidebar
// the device tab (firmware, serial ...) shows only a small symbol of the kind of device, the drawings belong to the other tabs
export const deviceSymbol = (dev) => `<div class="dev-symbol" aria-hidden="true">${ICON[dev.category] || ICON.generic}</div>`;
export const profileWrites = new Set();

// the user profile menu of a device; in the header by default, a page may place it elsewhere (keyboard studio view)
export function profileMenu(dev) {
  const d = store.data[dev.serial] || {};
  const has = (m) => (dev.methods || []).includes(m);
  // user profiles only where the device implements them (PSUs and Hydro AIOs carry the field without methods)
  const profiles = has('ChangeDeviceProfile') ? Object.entries(d.userProfiles || {}) : [];
  const active = profiles.find(([, p]) => p.Active)?.[0] || 'default';
  if (!profiles.length) return '';
  // the drivers refuse to delete the active profile (as the classic page, only the others are offered)
  const deletable = has('DeleteDeviceProfile') ? profiles.map(([name]) => name).filter((name) => name !== active && name !== 'default') : [];
  setTimeout(() => bindHead(dev), 0);
  return `
    <div class="pmenu">
      <button type="button" data-pmenu aria-haspopup="menu" aria-expanded="false">${t('dev.profile')} <b>${esc(active)}</b>
        <svg width="9" height="5" viewBox="0 0 9 5" aria-hidden="true"><path d="M.5.5l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.2"/></svg></button>
      <div class="menu" role="menu" hidden>
        <div class="m-label">${t('dev.switchProfile')}</div>
        ${profiles.map(([name]) => `<button type="button" role="menuitem" data-prof="${esc(name)}" class="${name === active ? 'active' : ''}">${esc(name)}</button>`).join('')}
        ${has('SaveUserProfile') || deletable.length ? '<hr>' : ''}
        ${has('SaveUserProfile') ? `<button type="button" role="menuitem" data-prof-act="save">${t('dev.saveAs')}</button>` : ''}
        ${deletable.map((name) => `<button type="button" role="menuitem" class="danger" data-prof-del="${esc(name)}">${t('dev.deleteProfile', { name: esc(name) })}</button>`).join('')}
      </div>
    </div>`;
}

// extra: after the battery; end: after the profile menu (the SCUF pages keep the view switch there, at the right edge)
export function head(dev, extra = '', { profile = true, end = '' } = {}) {
  const d = store.data[dev.serial] || {};
  const meta = [
    typeof d.BatteryLevel === 'number' && d.BatteryLevel > 0 ? battIcon(d.BatteryLevel) : '',
    extra,
    // devices without channels that measure their coolant themselves (XC7 cooling block)
    !d.devices && typeof d.Temperature === 'number' && d.Temperature > 0 ? `<span>${t(d.AIO || d.IsCpuBlock || Object.values(d.LCDModes || {}).includes('Liquid Temperature') ? 'ov.liquid' : 'ov.temp')} <span style="color:${heat(d.Temperature, d.AIO || d.IsCpuBlock || Object.values(d.LCDModes || {}).includes('Liquid Temperature') ? 'liquid' : 'air')}">${fmtT(d.Temperature)} ${tUnit()}</span></span>` : '',
    d.firmware ? `<span>${t('dev.firmware')} ${esc(d.firmware)}</span>` : ''
  ].join('');
  return `<div class="dev-head"><h1>${esc(titleOf(dev))}</h1><div class="meta">${meta}${profile ? profileMenu(dev) : ''}${end}</div></div>`;
}

function bindHead(dev) {
  const pm = $('[data-pmenu]'); if (!pm) return;
  // every head() call schedules this; a page that draws twice in a row (a redraw straight after the first) must not bind the same menu twice
  // (two prompts / two requests per click)
  if (pm.dataset.bound) return;
  pm.dataset.bound = '1';
  const menu = pm.nextElementSibling;
  // the outside click is watched only while the menu is open: a listener added with every drawn head stayed on the document until
  // the next click and kept the whole page it belonged to alive
  const close = () => { menu.hidden = true; pm.setAttribute('aria-expanded', 'false'); };
  pm.addEventListener('click', (e) => {
    e.stopPropagation(); if (profileWrites.has(dev.serial)) return;
    menu.hidden = !menu.hidden; pm.setAttribute('aria-expanded', String(!menu.hidden));
    if (!menu.hidden) document.addEventListener('click', close, { once: true });
  });
  menu.addEventListener('click', async (e) => {
    const b = e.target.closest('button'); if (!b || profileWrites.has(dev.serial)) return;
    profileWrites.add(dev.serial);
    try {
      if (b.dataset.prof) await act(api.userProfileChange(dev.serial, b.dataset.prof));
      else if (b.dataset.profAct === 'save') {
        const n = prompt(t('dev.newProfileName'));
        if (!n || n.trim().length < 3) return;
        await act(api.userProfileSave(dev.serial, n.trim()));
      } else if (b.dataset.profDel) {
        if (!confirm(t('dev.confirmDelete', { name: b.dataset.profDel }))) return;
        await act(api.userProfileDelete(dev.serial, b.dataset.profDel));
      }
      await refreshDevice(dev.serial);
      window.dispatchEvent(new HashChangeEvent('hashchange'));
    } finally {
      profileWrites.delete(dev.serial);
    }
  });
}

/* "Device" page: rarely used settings that exist on many devices */
export function render({ dev }) {
  const d = store.data[dev.serial] || {}, p = d.DeviceProfile || {};
  // SCUF OMEGA: its own device page (controller, power, audio, info)
  if ((d.Template || dev.template) === 'scufomega.html') return import('./omega.js').then((m) => m.render({ dev, sec: 'device' }));
  // SCUF Envision Pro (all four drivers): its own device page (battery, firmware, sleep timer, vibration)
  if ((d.Template || dev.template) === 'scufenvisionproW.html') return import('./envision.js').then((m) => m.render({ dev, sec: 'device' }));
  // SABRE v3 PRO: connection, battery and firmware of the mouse, or the receiver page
  if ((d.Template || dev.template) === 'sabrev3pro.html') return import('./sabre.js').then((m) => m.render({ dev }));
  // other wireless receivers (Slipstream, headset and controller dongles): polling rate and paired devices
  if (dev.category === 'dongle') return import('./dongle.js').then((m) => m.render({ dev }));
  const rows = [];
  if (d.firmware) rows.push(ui.set(t('dev.firmware'), `<span class="ro">${esc(d.firmware)}</span>`));
  if (Array.isArray(d.Layouts) && d.Layouts.length) rows.push(ui.set(t('kb.layout'), ui.select(d.Layouts.map((l) => [l, layoutName(l)]), p.Layout, t('kb.layout'), 'data-layout'), t('kb.layoutHint')));
  // the field alone is not enough: some drivers carry it without a way to change the brightness
  if (typeof p.BrightnessSlider === 'number' && (dev.methods || []).includes('ChangeDeviceBrightnessValue')) rows.push(ui.set(t('light.brightness'), ui.slider(0, 100, p.BrightnessSlider, t('light.brightness'), ' %', 1, 'data-bright')));
  const has = (m) => (dev.methods || []).includes(m);
  if ('RGBCluster' in p && has('ProcessSetRgbCluster')) rows.push(ui.set(t('dev.cluster'), ui.toggle(p.RGBCluster, t('dev.cluster'), 'data-cluster'), t('dev.clusterHint')));
  if ('OpenRGBIntegration' in p && has('ProcessSetOpenRgbIntegration')) rows.push(ui.set(t('dev.openrgb'), ui.toggle(p.OpenRGBIntegration, t('dev.openrgb'), 'data-openrgb'), t('dev.openrgbHint')));
  // sleep timer of wireless devices without cable, each category with its own endpoint (mice have it on "Performance")
  const sleepUrl = { keyboard: '/api/keyboard/sleep', headset: '/api/headset/sleep', controller: '/api/controller/sleep' }[dev.category];
  if (sleepUrl && has('UpdateSleepTimer') && d.SleepModes && d.Usb !== true) {
    const opts = Object.entries(d.SleepModes).sort((a, b) => a[0] - b[0]).map(([k, v]) => [k, tName('sleep', v)]);
    rows.push(ui.set(t('dev.sleep'), ui.select(opts, String(p.SleepMode ?? ''), t('dev.sleep'), 'data-sleep'), t('dev.sleepHint')));
  }
  // Corsair One: liquid temperature from the GPU loop instead of the CPU loop
  if ('UseGpuTemperature' in p && has('SetLiquidTemperatureSource')) rows.push(ui.set(t('dev.gpuLiquid'), ui.toggle(p.UseGpuTemperature, t('dev.gpuLiquid'), 'data-gpuliquid'), t('dev.gpuLiquidHint')));
  // Commander Pro: supply voltages it measures (read only, like the classic page)
  Object.entries(d.RailVoltages || {}).sort((a, b) => a[0] - b[0]).forEach(([, r]) => rows.push(ui.set(`${t('dev.rail')} ${esc(r.Name)}`, `<span class="ro">${(+r.Value || 0).toFixed(2)} V</span>`)));
  mount(`device-${dev.serial}`, `
    ${head(dev)}
    ${deviceSymbol(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.device')}</h2>
      ${rows.length ? `<div class="set-list">${rows.join('')}</div>` : `<p class="empty-note">${t('generic.none')}</p>`}
    </section>`);
  let bt = null;
  $('[data-bright]')?.addEventListener('input', (e) => { clearTimeout(bt); bt = setTimeout(() => act(api.setBrightness(dev.serial, +e.target.value)), 300); });
  $('[data-layout]')?.addEventListener('change', async (e) => { if (await act(post('/api/keyboard/layout', { deviceId: dev.serial, keyboardLayout: e.target.value }))) await refreshDevice(dev.serial); });
  $('[data-cluster]')?.addEventListener('change', (e) => act(post('/api/color/setCluster', { deviceId: dev.serial, mode: e.target.checked ? 1 : 0 })));
  $('[data-openrgb]')?.addEventListener('change', (e) => act(post('/api/color/setOpenRgbIntegration', { deviceId: dev.serial, mode: e.target.checked ? 1 : 0 })));
  $('[data-sleep]')?.addEventListener('change', async (e) => { if (await act(post(sleepUrl, { deviceId: dev.serial, sleepMode: +e.target.value }))) await refreshDevice(dev.serial); });
  $('[data-gpuliquid]')?.addEventListener('change', async (e) => { if (await act(post('/api/temperatures/setLiquidTemperatureSource', { deviceId: dev.serial, mode: e.target.checked ? 1 : 0 }))) await refreshDevice(dev.serial); else e.target.checked = !e.target.checked; });
}
