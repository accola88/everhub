// "Ports": what is plugged into a controller's RGB ports, as on the classic device pages.
//   - external RGB hubs (Commander Pro, Lighting Node Core / Pro, Commander Core XT): device type and amount
//     per hub port, and the LED count of a custom strip (POST /api/hub/type, /api/hub/amount, /api/hub/customLedCount)
//   - free ARGB ports of the Commander Core / XT: add a device (POST /api/argb)
//   - Commander Duo ARGB channels (also behind a LINK hub): own LED count (GET /api/color/override/<serial>,
//     POST /api/color/override/update)
//   - LINK adapters of a LINK System Hub: what is connected to each adapter (POST /api/hub/linkAdapter)
// Everything is shown only when the device offers it.
import { $, $$, esc, ui, mount, act } from '../core.js';
import { t } from '../i18n.js';
import { get, post } from '../api.js';
import { store, refreshDevice, refreshUiDevices, rerenderNav } from '../app.js';
import { head } from './device.js';
import { channelsOf, chName, inlineRename } from './shared.js';

const has = (dev, m) => (dev.methods || []).includes(m);
const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);
const CUSTOM = 999;   // lnpro: "Custom (set LED count)"

/* external RGB hubs of a device: one per entry of DeviceProfile.ExternalHubs, or the single hub of
   Lighting Node Core / Commander Core XT (port 0) */
export function hubsOf(dev, d) {
  const p = d.DeviceProfile || {};
  if (!has(dev, 'UpdateExternalHubDeviceType') || d.IsCase) return [];
  if (p.ExternalHubs && typeof p.ExternalHubs === 'object') return sorted(p.ExternalHubs).map(([, h]) => h);
  if ('ExternalHubDeviceType' in p) return [{ PortId: 0, ExternalHubDeviceType: p.ExternalHubDeviceType, ExternalHubDeviceAmount: p.ExternalHubDeviceAmount }];
  return [];
}
const rgbPorts = (d) => (d.rgbDevices && typeof d.rgbDevices === 'object' ? channelsOf({ devices: d.rgbDevices }) : []);
const hasArgb = (dev, d) => has(dev, 'UpdateARGBDevice') && (Object.keys(d.FreeLedPorts || {}).length > 0 || rgbPorts(d).length > 0);
const duoMap = (d) => (d.DeviceProfile?.CommanderDuoOverride && typeof d.DeviceProfile.CommanderDuoOverride === 'object' ? d.DeviceProfile.CommanderDuoOverride : {});
const hasDuo = (dev, d) => has(dev, 'SetCommanderDuoOverride') && (Object.keys(duoMap(d)).length > 0 || rgbPorts(d).length > 0);

// LINK adapters (iCUE LINK System Hub): the channels flagged IsLinkAdapter, when the driver can change their type
export const adaptersOf = (dev, d) => (has(dev, 'UpdateLinkAdapter') ? channelsOf(d).filter((c) => c.IsLinkAdapter) : []);

// used by the navigation: does this device get a "Ports" section?
export const hasPorts = (dev, d) => hubsOf(dev, d).length > 0 || hasArgb(dev, d) || hasDuo(dev, d) || adaptersOf(dev, d).length > 0;

export async function render({ dev }) {
  const d = store.data[dev.serial] || {};
  const hubs = hubsOf(dev, d);
  const types = (d.ExternalLedDevice || []).map((x) => [String(x.Index), x.Name]);
  if (!types.some(([v]) => v === '0')) types.unshift(['0', t('ports.noDevice')]);
  const amounts = sorted(d.ExternalLedDeviceAmount).map(([k, v]) => [k, +k === 0 ? t('ports.none') : +k === 1 ? t('ports.amountOne') : t('ports.amount', { n: k })]);
  const duo = hasDuo(dev, d) ? await get(`/api/color/override/${encodeURIComponent(dev.serial)}`).then((r) => (r.status === 1 ? r.data || {} : {})).catch(() => ({})) : {};
  const ports = rgbPorts(d), free = sorted(d.FreeLedPorts);
  const adapters = adaptersOf(dev, d);
  // the adapter types the driver knows (database/external/linkadapter.json); index 0 = nothing connected
  const adapterTypes = [...(d.LinkAdapter || [])].sort((a, b) => a.Index - b.Index).map((a) => [String(a.Index), a.Index === 0 ? t('ports.noDevice') : a.Name]);
  const nameOfRgb = (id) => { const c = ports.find((x) => String(x.channelId) === String(id)) || channelsOf(d).find((x) => String(x.channelId) === String(id)); return c ? chName(c) : `#${id}`; };

  const hubCard = (h, i) => {
    const type = String(h.ExternalHubDeviceType ?? 0);
    return `<div class="card port-card" data-hub="${h.PortId ?? i}">
      <h3>${hubs.length > 1 ? t('ports.port', { n: (h.PortId ?? i) + 1 }) : t('ports.hub')}</h3>
      <div class="field-row">${t('ports.type')} ${ui.select(types.some(([v]) => v === type) ? types : [[type, type], ...types], type, t('ports.type'), 'data-hub-type')}</div>
      ${amounts.length ? `<div class="field-row">${t('ports.count')} ${ui.select(amounts, String(h.ExternalHubDeviceAmount ?? 0), t('ports.count'), 'data-hub-amount')}</div>` : ''}
      ${+type === CUSTOM && has(dev, 'UpdateExternalHubCustomLedCount') ? `<div class="field-row">${t('ports.leds')}
        <span class="fx-tval"><input type="number" min="0" max="204" value="${+h.CustomLedCount || 0}" data-hub-leds aria-label="${t('ports.leds')}"></span>
        <button type="button" class="btn small" data-hub-leds-save>${t('adv.save')}</button></div>` : ''}
    </div>`;
  };

  const adapterCard = (c) => {
    const cur = String(c.ExternalAdapter ?? 0), subs = Object.values(c.SubDevices || {});
    const opts = adapterTypes.some(([v]) => v === cur) ? adapterTypes : [[cur, cur], ...adapterTypes];
    const leds = subs.reduce((n, x) => n + (+x.Total || 0), 0);
    return `<div class="card port-card" data-adapter="${c.channelId}">
      <h3>${esc(chName(c))}</h3>
      <div class="field-row">${t('ports.connected')} ${ui.select(opts, cur, t('ports.connected'), 'data-adapter-type')}</div>
      <p class="small" style="margin:0">${subs.length ? t('ports.adapterInfo', { n: subs.length, leds }) : t('ports.adapterNone')}</p>
    </div>`;
  };

  mount(`ports-${dev.serial}`, `
    ${head(dev)}
    <section style="grid-column:1/-1;max-width:720px;width:100%;margin:12px auto 0;display:grid;gap:22px">
      ${adapters.length ? `<div><h2 class="section-title">${t('ports.adapters')}</h2><p class="hint ports-hint">${t('ports.adaptersHint')}</p>
        <div class="port-grid">${adapters.map(adapterCard).join('')}</div></div>` : ''}
      ${hubs.length ? `<div><h2 class="section-title">${t('ports.hubs')}</h2><p class="hint ports-hint">${t('ports.hubsHint')}</p>
        <div class="port-grid">${hubs.map(hubCard).join('')}</div></div>` : ''}
      ${hasArgb(dev, d) ? `<div><h2 class="section-title">${t('ports.argb')}</h2>
        ${ports.length ? `<div class="rows">${ports.map((c) => `<div class="lrow" style="cursor:default"><span></span><span class="name" data-port-name="${c.channelId}">${esc(chName(c))}${c.name && c.name !== chName(c) ? `<small>${esc(c.name)}</small>` : ''}</span><span class="end">${t('ports.port', { n: c.channelId + 1 })}${has(dev, 'UpdateRGBDeviceLabel') ? `<button type="button" class="rn-btn" data-port-rename="${c.channelId}" aria-label="${esc(t('arrange.rename'))}" title="${esc(t('arrange.rename'))}"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 20h4L19 9l-4-4L4 16z"/></svg></button>` : ''}</span></div>`).join('')}</div>` : ''}
        ${free.length ? `<div class="card port-card" style="margin-top:12px" data-argb>
          <h3>${t('ports.addArgb')}</h3>
          <div class="field-row">${t('ports.freePort')} ${ui.select(free, free[0][0], t('ports.freePort'), 'data-argb-port')}</div>
          <div class="field-row">${t('ports.type')} ${ui.select(types.filter(([v]) => v !== '0'), types.find(([v]) => v !== '0')?.[0] || '', t('ports.type'), 'data-argb-type')}</div>
          <div class="actions"><button type="button" class="btn primary" data-argb-add>${t('ports.add')}</button></div>
        </div>` : ''}</div>` : ''}
      ${Object.keys(duo).length ? `<div><h2 class="section-title">${t('ports.duo')}</h2><p class="hint ports-hint">${t('ports.duoHint')}</p>
        <div class="rows">${sorted(duo).map(([id, o]) => `<div class="lrow duo-row" data-duo="${esc(id)}" style="cursor:default;grid-template-columns:1fr auto auto auto">
          <span class="name">${esc(nameOfRgb(id))}</span>
          ${ui.toggle(!!o.Enabled, t('ports.ownCount'), 'data-duo-on')}
          <span class="fx-tval"><input type="number" min="0" max="255" value="${+o.LedChannels || 0}" data-duo-leds aria-label="${t('ports.leds')}"> LEDs</span>
          <button type="button" class="btn small" data-duo-save>${t('adv.save')}</button></div>`).join('')}</div></div>` : ''}
      ${!hubs.length && !hasArgb(dev, d) && !Object.keys(duo).length && !adapters.length ? `<p class="empty-note">${t('ports.empty')}</p>` : ''}
    </section>`);

  // the channel list changes with the hub configuration: reload the device and its introspection data
  const after = async () => { await refreshDevice(dev.serial); await refreshUiDevices(); rerenderNav(); render({ dev: store.devices.find((x) => x.serial === dev.serial) || dev }); };
  $$('[data-hub]').forEach((card) => {
    const portId = +card.dataset.hub;
    $('[data-hub-type]', card).addEventListener('change', async (e) => { if (await act(post('/api/hub/type', { deviceId: dev.serial, portId, deviceType: +e.target.value }))) await after(); });
    $('[data-hub-amount]', card)?.addEventListener('change', async (e) => { if (await act(post('/api/hub/amount', { deviceId: dev.serial, portId, deviceAmount: +e.target.value }))) await after(); });
    $('[data-hub-leds-save]', card)?.addEventListener('click', async () => {
      if (await act(post('/api/hub/customLedCount', { deviceId: dev.serial, portId, customLedCount: +$('[data-hub-leds]', card).value || 0 }))) await after();
    });
  });
  // an RGB port's own name (deviceType 1 of POST /api/label, as the classic cards of the Commander Core / XT / DUO)
  $$('[data-port-rename]').forEach((b) => b.addEventListener('click', () => {
    const ch = +b.dataset.portRename, c = ports.find((x) => x.channelId === ch);
    inlineRename($(`[data-port-name="${ch}"]`), { serial: dev.serial, channelId: ch, current: chName(c), deviceType: 1, done: () => render({ dev: store.devices.find((x) => x.serial === dev.serial) || dev }) });
    b.remove();
  }));
  // a refused change (the driver checks the channel count first) shows what the device really has
  $$('[data-adapter]').forEach((card) => $('[data-adapter-type]', card).addEventListener('change', async (e) => {
    await act(post('/api/hub/linkAdapter', { deviceId: dev.serial, channelId: +card.dataset.adapter, adapterId: +e.target.value }));
    await after();
  }));
  $('[data-argb-add]')?.addEventListener('click', async () => {
    if (await act(post('/api/argb', { deviceId: dev.serial, portId: +$('[data-argb-port]').value, deviceType: +$('[data-argb-type]').value }))) await after();
  });
  $$('[data-duo]').forEach((row) => $('[data-duo-save]', row).addEventListener('click', async () => {
    const body = { deviceId: dev.serial, channelId: +row.dataset.duo, enabled: $('[data-duo-on]', row).checked, ledChannels: Math.max(0, Math.min(255, +$('[data-duo-leds]', row).value || 0)) };
    if (await act(post('/api/color/override/update', body))) await after();
  }));
}
