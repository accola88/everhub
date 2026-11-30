// One opt-in switch per view. The backend timeout also releases the marker if
// the tab closes or loses its connection before it can send the release.
import { $, $$, esc, toast, ui } from '../core.js';
import { t } from '../i18n.js';
import { post } from '../api.js';
import { store } from '../app.js';

const enabled = new Set();
let hold = null;
let requests = Promise.resolve();

export const identifySupported = (dev) => dev.methods?.includes('IdentifyChannel') && dev.methods.includes('StopIdentify');
export const identifySwitch = (dev, view) => identifySupported(dev)
  ? `<span class="identify-mode" title="${esc(t('identify.hint'))}">${t('identify.mode')} ${ui.toggle(enabled.has(`${dev.serial}:${view}`), t('identify.mode'), 'data-identify-mode')}</span>` : '';

export function identifyAttrs(dev, c, separate = false, subId = null) {
  if (!identifySupported(dev) || store.data[dev.serial]?.IsCritical) return '';
  if (subId != null) {
    if (!dev.methods.includes('IdentifySubChannel') || !(c.SubDevices?.[subId]?.Total > 0)) return '';
    return `data-identify="${c.channelId}" data-identify-sub="${subId}"`;
  }
  const channels = separate ? dev.rgbChannels : dev.channels;
  const meta = channels?.find((x) => String(x.fields.ChannelId ?? x.key) === String(c.channelId))?.fields || {};
  if (!(+meta.LedChannels > 0) || c.AIO || meta.ContainsPump || c.ContainsPump || c.IsVrmCooler || c.IsLinkAdapter || c.IsPSU ||
      (dev.template === 'lsh.html' && !c.HasSpeed)) return '';
  return `data-identify="${c.channelId}"`;
}

function send(body, isCurrent = () => true) {
  const next = requests.then(() => isCurrent() ? post('/api/ui/identify', body) : null);
  requests = next.catch(() => {});
  return next;
}

function release() {
  if (!hold) return;
  clearInterval(hold.timer);
  hold.target.classList.remove('identify');
  send({ deviceId: hold.body.deviceId, stop: true }).catch(() => {});
  hold = null;
}

window.addEventListener('pointerup', (e) => { if (hold?.pointer === e.pointerId) release(); });
window.addEventListener('pointercancel', (e) => { if (hold?.pointer === e.pointerId && !hold.dragging) release(); });
window.addEventListener('dragend', release);
window.addEventListener('drop', release, true);
window.addEventListener('blur', release);
window.addEventListener('hashchange', release);
window.addEventListener('keydown', (e) => { if (e.key === 'Escape') release(); });

export function bindIdentify(root, dev, view) {
  const mode = $('[data-identify-mode]', root);
  if (!mode) return;
  const key = `${dev.serial}:${view}`;
  const setMode = () => {
    if (mode.checked) enabled.add(key);
    else { enabled.delete(key); release(); }
    const ports = $('[data-identify-ports]', root);
    if (ports) ports.hidden = !mode.checked;
  };
  mode.addEventListener('change', setMode);
  setMode();
  $$('[data-identify]', root).forEach((target) => {
    target.addEventListener('dragstart', () => { if (hold?.target === target) hold.dragging = true; });
    target.addEventListener('click', (event) => {
      // In identify mode the fan's name is part of the hold target.
      if (mode.checked && event.detail > 0 && event.target.closest('[data-rename]')) {
        event.preventDefault();
        event.stopPropagation();
      }
    }, true);
    target.addEventListener('pointerdown', (event) => {
      if (!mode.checked || event.button !== 0 || event.target.closest('input, select, a')) return;
      if (event.target.closest('[data-identify]') !== target) return;
      release();
      const body = { deviceId: dev.serial, channelId: +target.dataset.identify };
      if (target.dataset.identifySub != null) body.subId = +target.dataset.identifySub;
      const current = { pointer: event.pointerId, target, body };
      hold = current;
      const mark = async () => {
        if (hold !== current || current.pending) return;
        if (!target.isConnected) { release(); return; }
        current.pending = true;
        try {
          const result = await send(body, () => hold === current);
          if (hold !== current) return;
          if (result.status !== 1) throw new Error('identify refused');
          target.classList.add('identify');
        } catch {
          if (hold !== current) return;
          release();
          // the AIO protection only exists on a LINK hub; other drivers get the neutral text
          toast(t(dev.template === 'lsh.html' && store.data[dev.serial]?.IsCritical ? 'identify.failedAio' : 'identify.failed'), 'warn');
        } finally {
          current.pending = false;
        }
      };
      mark();
      current.timer = setInterval(mark, 4000);
    });
  });
}
