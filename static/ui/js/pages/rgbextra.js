// "Advanced" lighting panels shared by cooling devices and memory: RGB override (colour by
// temperature), Timewarp, temperature probe and per-LED editing. Each panel only appears when
// the backend device implements the matching method, and uses the same API calls as the classic UI.
import { $, $$, esc, ui, act } from '../core.js';
import { t } from '../i18n.js';
import { get, post, rgbToHex, hexToRgb } from '../api.js';
import { effectHasSpeed } from '../effects.js';

export const has = (dev, m) => (dev.methods || []).includes(m);
const pick = (c, attr, label) => `<span class="cpick" style="background:${rgbToHex(c)}"><input type="color" value="${rgbToHex(c)}" ${attr} aria-label="${esc(label)}"></span>`;
const col = (hex, temperature) => ({ ...hexToRgb(hex), temperature: +temperature || 0 });
// backend speed = cycle length (1 = fastest); shown as tempo where right means faster
const tempo = (speed) => Math.min(10, Math.max(1, 11 - Math.round(+speed || 1)));

/* which tabs a channel gets */
export function tabsFor(dev, ch, { perLed = true } = {}) {
  const tabs = [];
  if (has(dev, 'ProcessGetRgbOverride')) tabs.push(['ov', t('adv.override')]);
  if (has(dev, 'ProcessGetRgbTimewarp') && ch?.TimewarpCapable) tabs.push(['tw', t('adv.timewarp')]);
  if (perLed && has(dev, 'ProcessSetLedData')) tabs.push(['led', t('light.perLed')]);
  if (has(dev, 'ProcessSetRgbTemperatureProfile') && has(dev, 'GetTemperatureProbes')) tabs.push(['probe', t('adv.probe')]);
  return tabs;
}

/* RGB override: three colours at three temperatures */
// channelIds: one channel, or several that share the setting (e.g. all memory modules);
// effect: the running effect – its speed is replaced only if it has one, so the slider is shown only then;
// subDeviceId: a device on a LINK adapter (the override is stored per sub device), 0 everywhere else
export async function overridePanel(serial, channelIds, effect = null, subDeviceId = 0) {
  const ids = [].concat(channelIds), channelId = ids[0];
  const r = await post('/api/color/getOverride', { deviceId: serial, channelId, subDeviceId }).catch(() => null);
  const d = r?.status === 1 ? r.data : null;
  if (!d) return { html: `<p class="small">${t('adv.unavailable')}</p>`, bind() {} };
  const pts = [['start', d.RGBStartColor], ['middle', d.RGBMiddleColor], ['end', d.RGBEndColor]];
  return {
    html: `<div style="display:grid;gap:10px" data-ov>
      <div class="field-row">${t('adv.active')} ${ui.toggle(!!d.Enabled, t('adv.active'), 'data-ov-on')}</div>
      <p class="small">${t('adv.overrideHint')}</p>
      <div class="fx-tpoints">${pts.map(([k, c], i) => `<label class="fx-tpoint">${pick(c, `data-ov-c="${k}"`, `${t('fx.color')} ${i + 1}`)}
        <span class="fx-tval"><input type="number" min="0" max="120" value="${Math.round(c?.temperature || 0)}" style="--n:${String(Math.round(c?.temperature || 0)).length}" data-ov-t="${k}" aria-label="${t('fx.temps')} ${i + 1}"><span class="u">°C</span></span></label>`).join('<span class="fx-tline"></span>')}</div>
      ${!effect || effectHasSpeed(effect) ? `<div class="field-row">${t('adv.ovSpeed')} ${ui.slider(1, 10, tempo(d.RgbModeSpeed), t('adv.ovSpeed'), '', 1, 'data-ov-speed')}</div>` : ''}
      <div class="actions"><button type="button" class="btn primary" data-ov-save>${t('adv.save')}</button></div></div>`,
    bind(root, after) {
      const box = $('[data-ov]', root); if (!box) return;
      $$('[data-ov-c]', box).forEach((i) => i.addEventListener('input', () => { i.parentElement.style.background = i.value; }));
      $('[data-ov-save]', box).addEventListener('click', async () => {
        const v = (k) => col($(`[data-ov-c="${k}"]`, box).value, $(`[data-ov-t="${k}"]`, box).value);
        const body = { deviceId: serial, subDeviceId, enabled: $('[data-ov-on]', box).checked,
          startColor: v('start'), middleColor: v('middle'), endColor: v('end'), speed: $('[data-ov-speed]', box) ? 11 - +$('[data-ov-speed]', box).value : (+d.RgbModeSpeed || 3) };
        for (const id of ids) if (!await act(post('/api/color/setOverride', { ...body, channelId: id }))) return;
        after?.();
      });
    }
  };
}

/* Timewarp (LINK devices): a colour that travels around the fan */
export async function timewarpPanel(serial, channelId) {
  const r = await post('/api/color/getTimewarp', { deviceId: serial, channelId, subDeviceId: 0 }).catch(() => null);
  const d = r?.status === 1 ? r.data : null;
  if (!d) return { html: `<p class="small">${t('adv.unavailable')}</p>`, bind() {} };
  return {
    html: `<div style="display:grid;gap:10px" data-tw>
      <div class="field-row">${t('adv.active')} ${ui.toggle(!!d.Enabled, t('adv.active'), 'data-tw-on')}</div>
      <div class="field-row">${t('fx.color')} ${pick(d.Color, 'data-tw-c', t('fx.color'))}</div>
      <div class="field-row">${t('fx.direction')} ${ui.seg([['1', t('adv.static')], ['2', '↻'], ['3', '↺']], String(d.Direction || 1), t('fx.direction'), 'data-tw-dir')}</div>
      <div class="field-row">${t('adv.level')} ${ui.seg([['0', '1'], ['1', '2'], ['2', '3']], String(d.Speed ?? 1), t('adv.level'), 'data-tw-speed')}</div>
      <div class="actions"><button type="button" class="btn primary" data-tw-save>${t('adv.save')}</button></div></div>`,
    bind(root, after) {
      const box = $('[data-tw]', root); if (!box) return;
      const c = $('[data-tw-c]', box); c.addEventListener('input', () => { c.parentElement.style.background = c.value; });
      const seg = (sel) => $(`${sel} button[aria-pressed="true"]`, box)?.dataset.v;
      $('[data-tw-save]', box).addEventListener('click', async () => {
        const body = { deviceId: serial, channelId, enabled: $('[data-tw-on]', box).checked, startColor: col(c.value, 0),
          speed: +seg('[data-tw-speed]'), direction: +seg('[data-tw-dir]') };
        if (await act(post('/api/color/setTimewarp', body))) after?.();
      });
    }
  };
}

/* colour by a temperature probe of the device */
export async function probePanel(serial, channelId) {
  const [probes, cur] = await Promise.all([
    get(`/api/devices/probes/${encodeURIComponent(serial)}`).then((r) => (Array.isArray(r.data) ? r.data : [])).catch(() => []),
    post('/api/devices/channel', { deviceId: serial, channelId, subDeviceId: 0 }).then((r) => r.data || {}).catch(() => ({}))
  ]);
  const opts = [['0', t('adv.none')], ...probes.map((p) => [String(p.ChannelId), `${p.Name}${p.Label && p.Label !== 'Set Label' ? ` – ${p.Label}` : ` #${p.ChannelId}`}`])];
  return {
    html: `<div style="display:grid;gap:10px" data-pr>
      <p class="small">${t('adv.probeHint')}</p>
      <div class="field-row">${t('adv.probe')} ${ui.select(opts, String(cur.probeId || 0), t('adv.probe'), 'data-pr-id')}</div>
      <div class="field-row">${t('fx.min')} <span class="fx-tval"><input type="number" min="0" max="120" value="${Math.round(cur.minTemp || 0)}" data-pr-min>°C</span></div>
      <div class="field-row">${t('fx.max')} <span class="fx-tval"><input type="number" min="0" max="120" value="${Math.round(cur.maxTemp || 0)}" data-pr-max>°C</span></div>
      <div class="actions"><button type="button" class="btn primary" data-pr-save>${t('adv.save')}</button></div></div>`,
    bind(root, after) {
      const box = $('[data-pr]', root); if (!box) return;
      $('[data-pr-save]', box).addEventListener('click', async () => {
        const body = { deviceId: serial, channelId, subDeviceId: 0, probeChannelId: +$('[data-pr-id]', box).value,
          rgbMinTemp: +$('[data-pr-min]', box).value || 0, rgbMaxTemp: +$('[data-pr-max]', box).value || 0 };
        if (await act(post('/api/color/setTemperatureProbe', body))) after?.();
      });
    }
  };
}

/* tab strip; remembers the open tab per page */
export const advState = { open: false, tab: null };
export function tabsHtml(tabs) {
  const cur = tabs.some(([k]) => k === advState.tab) ? advState.tab : tabs[0]?.[0];
  return `<div class="tabs" role="tablist">${tabs.map(([k, l]) => `<button type="button" role="tab" data-tab="${k}" aria-selected="${k === cur}">${esc(l)}</button>`).join('')}</div>`;
}
export function bindTabs(root) {
  const btns = $$('.tabs [data-tab]', root);
  const show = (k) => { advState.tab = k; btns.forEach((b) => b.setAttribute('aria-selected', b.dataset.tab === k)); $$('[data-panel]', root).forEach((p) => { p.hidden = p.dataset.panel !== k; }); };
  btns.forEach((b) => b.addEventListener('click', () => show(b.dataset.tab)));
  show(btns.find((b) => b.getAttribute('aria-selected') === 'true')?.dataset.tab || btns[0]?.dataset.tab);
  const det = root.closest('details') || $('details.adv', root);
  det?.addEventListener('toggle', () => { if (!det.closest('.rgb-studio')) advState.open = det.open; });
}
