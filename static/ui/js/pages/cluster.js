// RGB cluster (#/cluster): one effect over the LEDs of several devices. The backend chains the LEDs of its members
// (Controllers, in joining order) and runs the cluster effect over all of them; the band shows exactly that.
// Data: GET /api/devices/cluster (fork; 0.9.4 could not encode it), /api/color/cluster (effect settings).
// Writes: POST /api/color {deviceId: "cluster"}, /api/brightness/gradual, PUT /api/color/change, /api/color/setCluster.
import { $, $$, esc, ui, mount, act } from '../core.js';
import { t, fxName, sortFx } from '../i18n.js';
import { api, get, post } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { runEffect, effectCard, bindEffectCard } from '../effects.js';

const ID = 'cluster';
const has = (d, m) => (d.methods || []).includes(m);
// the device behind a cluster member: memory joins per module as "<serial>-<n>"
const ownerOf = (c) => store.devices.find((d) => c.Serial === d.serial || String(c.Serial).startsWith(`${d.serial}-`));

export async function render() {
  const [cl, rgb] = await Promise.all([
    get(`/api/devices/${ID}`).then((r) => r.device || null).catch(() => null),
    api.rgbProfiles(ID).catch(() => ({}))
  ]);
  if (!cl) {
    mount('cluster', `<div class="dev-head"><h1>${t('nav.cluster')}</h1></div>
      <section class="set-page"><p class="set-note">${t('cl.unavailable')}</p></section>`);
    return;
  }
  const profiles = rgb.profiles || {};
  const effect = cl.DeviceProfile?.RGBProfile || 'static';
  const brightness = cl.DeviceProfile?.BrightnessSlider;
  const modes = (cl.RGBModes || Object.keys(profiles)).filter((m) => profiles[m]);
  const ctrls = (cl.Controllers || []).filter(Boolean);
  const total = ctrls.reduce((s, c) => s + (c.LedChannels || 0), 0);

  // members by device (memory modules are one device), devices that can still join
  const groups = [];
  ctrls.forEach((c) => {
    const dev = ownerOf(c), key = dev?.serial || c.Serial;
    let g = groups.find((x) => x.key === key);
    if (!g) groups.push(g = { key, dev, name: dev?.product || c.Product, parts: [], leds: 0 });
    g.parts.push(c); g.leds += c.LedChannels || 0;
  });
  const inCluster = (d) => !!store.data[d.serial]?.DeviceProfile?.RGBCluster;
  // a member whose controller is not (yet) listed, e.g. right after joining
  store.devices.filter((d) => !d.hidden && inCluster(d) && !groups.some((g) => g.key === d.serial))
    .forEach((d) => groups.push({ key: d.serial, dev: d, name: d.product, parts: [], leds: 0 }));
  const joinable = store.devices.filter((d) => !d.hidden && has(d, 'ProcessSetRgbCluster') && !inCluster(d));

  let i = 0;
  const band = ctrls.length ? `<div class="cl-band" role="img" aria-label="${esc(t('cl.bandLabel', { n: total }))}">
    ${groups.filter((g) => g.parts.length).map((g) => `<div class="cl-group" style="flex:${g.leds} 1 0">
      <div class="cl-parts">${g.parts.map((c) => `<div class="cl-part" style="flex:${c.LedChannels || 1} 1 0">${Array.from({ length: c.LedChannels || 0 }, () => `<i class="cl-led" data-i="${i++}"></i>`).join('')}</div>`).join('')}</div>
      <div class="cl-cap"><b>${esc(g.name)}</b><span>${g.parts.length > 1 ? `${t('cl.parts', { n: g.parts.length })} · ` : ''}${t('cl.leds', { n: g.leds })}</span></div>
    </div>`).join('')}</div>`
    : `<p class="cl-empty">${t('cl.empty')}</p>`;

  mount('cluster', `
    <div class="dev-head"><h1>${t('nav.cluster')}</h1><div class="meta">${ctrls.length ? `<span>${t('cl.leds', { n: total })}</span>` : ''}</div></div>
    <div class="hero cl-hero">${band}</div>
    <section>
      <h2 class="section-title">${t('nav.light')}</h2>
      <div class="set-list">
        ${ui.set(t('light.effect'), ui.select(sortFx(modes.map((m) => [m, fxName(m)])), effect, t('light.effect'), 'data-clfx'), t('cl.effectHint'))}
        ${typeof brightness === 'number' ? ui.set(t('light.brightness'), ui.slider(0, 100, brightness, t('light.brightness'), ' %', 1, 'data-clbright')) : ''}
      </div>
      <h2 class="section-title">${t('cl.members')}</h2>
      <div class="set-list">
        ${groups.length ? groups.map((g) => ui.set(esc(g.name), g.dev ? `<button type="button" class="btn" data-cl-leave="${esc(g.dev.serial)}">${t('cl.leave')}</button>` : '',
          g.leds ? (g.parts.length > 1 ? `${t('cl.parts', { n: g.parts.length })} · ${t('cl.leds', { n: g.leds })}` : t('cl.leds', { n: g.leds })) : t('cl.joining'))).join('')
          : `<p class="set-note" style="padding-top:4px">${t('cl.noMembers')}</p>`}
      </div>
      ${joinable.length ? `<h2 class="section-title">${t('cl.canJoin')}</h2>
      <div class="set-list">
        ${joinable.map((d) => ui.set(esc(d.product), `<button type="button" class="btn" data-cl-join="${esc(d.serial)}">${t('cl.join')}</button>`)).join('')}
      </div>` : ''}
      <p class="set-note" style="padding-top:14px">${t('cl.note')}</p>
    </section>
    ${ui.side(`<div data-fxcard style="display:grid;gap:12px">${effectCard(effect, profiles[effect] || {})}</div>`)}`);

  $('[data-clfx]').addEventListener('change', async (e) => {
    if (await act(post('/api/color', { deviceId: ID, channelId: 0, profile: e.target.value }))) render();
    else e.target.value = effect;
  });
  let bt = null;
  $('[data-clbright]')?.addEventListener('input', (e) => { clearTimeout(bt); bt = setTimeout(() => act(api.setBrightness(ID, +e.target.value)), 300); });
  const member = async (serial, mode) => {
    if (await act(post('/api/color/setCluster', { deviceId: serial, mode }))) { await refreshDevice(serial); rerenderNav(); render(); }
  };
  $$('[data-cl-leave]').forEach((b) => b.addEventListener('click', () => member(b.dataset.clLeave, 0)));
  $$('[data-cl-join]').forEach((b) => b.addEventListener('click', () => member(b.dataset.clJoin, 1)));

  // live preview: the backend effect over all cluster LEDs in member order
  const prof = profiles[effect] || (profiles[effect] = {});
  const host = $('.cl-band');
  // very many LEDs: no gaps between them, otherwise the band turns into stripes
  host?.classList.toggle('dense', $$('.cl-part', host || document).some((pt) => pt.clientWidth / Math.max(1, pt.childElementCount) < 4.5));
  const loop = host ? runEffect(host, '.cl-led', () => (effect === 'off' ? null : { id: effect, profile: prof }), (el, c) => { el.style.background = c; },
    { ledOf: (el) => ({ group: ID, index: +el.dataset.i, n: total }),
      // the cluster's brightness as the band shows it, read from the slider so the band follows it while it moves
      deviceBrightness: () => { const f = $('[data-clbright]'); return f ? +f.value / 100 : 1; } }) : null;
  $('[data-clbright]')?.addEventListener('input', () => loop?.reset());
  bindEffectCard($('[data-fxcard]'), ID, effect, prof, () => loop?.reset());
}
