// Shared pieces for cooling devices: channel helpers, fan glyph, tile board with arrange mode.
import { $, $$, esc, heat, chanHeatKind, toast, act, fmtT, tUnit } from '../core.js';
import { t } from '../i18n.js';
import { api, post } from '../api.js';
import { identifyAttrs, identifySwitch, bindIdentify } from './identify.js';
import { store, refreshDevice, go } from '../app.js';

/* channels of a device JSON (fans, pumps, probes, LED ports, memory modules) sorted by id */
export function channelsOf(data) {
  const d = data?.devices;
  if (!d || typeof d !== 'object') return [];
  const list = Object.values(d).filter((c) => c && typeof c === 'object').sort((a, b) => (a.channelId ?? 0) - (b.channelId ?? 0));
  // readable default names: drop the repeated "iCUE LINK" prefix, soften ALL-CAPS names
  // and number channels that would otherwise look identical (QX RGB 1, QX RGB 2 ...)
  const base = (c) => tidyName(c.name || '') || `#${c.channelId}`;
  const count = {}, seen = {};
  list.forEach((c) => { const b = base(c); count[b] = (count[b] || 0) + 1; });
  list.forEach((c) => { const b = base(c); seen[b] = (seen[b] || 0) + 1; c._display = count[b] > 1 ? `${b} ${seen[b]}` : b; });
  return list;
}
export function tidyName(n) {
  n = String(n).replace(/^iCUE LINK\s+/i, '').trim();
  if (n && n === n.toUpperCase() && /[A-Z]{4}/.test(n)) n = n.replace(/\b([A-Z])([A-Z]{3,})\b/g, (_, a, b) => a + b.toLowerCase());
  return n;
}
// user label wins; otherwise the readable default from channelsOf()
export const chName = (c) => (c.label && c.label !== 'Set Label' ? c.label : c._display || tidyName(c.name || '') || `#${c.channelId}`);
export const isPump = (c) => /pump|aio|h1\d\di|elite|titan/i.test(c.name || '') || c.AIO || c.TitanAIO;

/* fan/pump glyph; spins with the real rpm (much slower, but in proportion), tinted by temperature */
export const spinDur = (rpm) => (rpm > 0 ? Math.max(0.3, 2400 / rpm) : 0);
// live rpm: the speed changes only on a real change (> 12 %); every change makes the CSS animation jump a little
export function updateSpin(rot, rpm) {
  if (!rot) return;
  const was = +rot.dataset.spinRpm || 0; rpm = rpm || 0;
  if (was === rpm || (was && rpm && Math.abs(rpm - was) / was < 0.12)) return;
  rot.dataset.spinRpm = rpm;
  const d = spinDur(rpm);
  rot.style.animation = d ? '' : 'none';
  rot.style.animationDuration = d ? `${d}s` : '';
}
export function fanSvg(c, size = 22, stroke = 1.4, color) {
  const rpm = c.rpm || 0, dur = spinDur(rpm);
  const col = color || heat(c.temperature, chanHeatKind(c));
  const blades = isPump(c)
    ? [0, 60, 120, 180, 240, 300].map((a) => `<path d="M0 -4 Q 6 -10 3 -15" transform="rotate(${a})"/>`).join('')
    : [0, 72, 144, 216, 288].map((a) => `<path d="M2 -3 C 9 -6 13 -12 9 -17 C 5 -16 0 -11 -1 -4 Z" transform="rotate(${a})"/>`).join('');
  return `<svg class="fan-glyph" width="${size}" height="${size}" viewBox="-20 -20 40 40" aria-hidden="true">
    <circle r="18.5" fill="none" stroke="rgba(255,255,255,.12)" stroke-width="${stroke}"/>
    <g class="rot" data-spin-rpm="${rpm}" ${dur ? `style="animation-duration:${dur}s"` : 'style="animation:none"'} fill="none" stroke="${col}" stroke-width="${stroke}" stroke-linecap="round" stroke-linejoin="round">${blades}</g>
    <circle r="3" fill="none" stroke="${col}" stroke-width="${stroke}"/></svg>`;
}

/* ---- tile board: order + optional groups, stored server-side per device ---- */
const editing = {};          // serial -> arrange mode on/off
export const isArranging = (serial) => !!editing[serial];
export const setArranging = (serial, on) => { editing[serial] = !!on; };
let dragId = null;

export function boardChannels(data) {
  return channelsOf(data).filter((c) => (c.HasSpeed || c.HasTemps) && !c.IsVrmCooler);
}
export function layoutOf(serial, data) {
  const key = `fans:${serial}`;
  const ids = boardChannels(data).map((c) => String(c.channelId));
  const l = store.layout[key] || {};
  const order = (Array.isArray(l.order) ? l.order.map(String).filter((id) => ids.includes(id)) : []);
  ids.forEach((id) => { if (!order.includes(id)) order.push(id); }); // new channels appear automatically
  return { key, order, groups: Array.isArray(l.groups) ? l.groups : [], groupOf: l.groupOf || {} };
}
function saveLayout(l) {
  store.layout[l.key] = { order: l.order, groups: l.groups, groupOf: l.groupOf };
  api.setUiLayout(l.key, store.layout[l.key]).catch(() => toast(t('common.failed'), 'warn'));
}
export function orderedGroups(serial, data) {
  const l = layoutOf(serial, data), byId = Object.fromEntries(boardChannels(data).map((c) => [String(c.channelId), c]));
  const of = (gid) => l.order.filter((id) => (l.groupOf[id] ?? null) === gid).map((id) => byId[id]).filter(Boolean);
  return { l, groups: l.groups.map((g) => ({ ...g, items: of(g.id) })), rest: of(null) };
}

function tile(dev, c, edit) {
  const serial = dev.serial;
  return `<div class="tile ${edit ? 'edit' : ''}" data-serial="${esc(serial)}" data-ch="${c.channelId}" ${edit && !Object.keys(store.data[serial]?.rgbDevices || {}).length ? identifyAttrs(dev, c) : ''} ${edit ? 'draggable="true"' : ''}>
    ${edit ? '<span class="grip" aria-hidden="true"><svg width="8" height="14" viewBox="0 0 8 14"><g fill="currentColor"><circle cx="2" cy="2" r="1.2"/><circle cx="6" cy="2" r="1.2"/><circle cx="2" cy="7" r="1.2"/><circle cx="6" cy="7" r="1.2"/><circle cx="2" cy="12" r="1.2"/><circle cx="6" cy="12" r="1.2"/></g></svg></span>' : ''}
    <span class="t-name">${edit ? `<button type="button" class="rename" data-rename="${c.channelId}" title="${t('arrange.rename')}">${esc(chName(c))}<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 20h4L19 9l-4-4L4 16z"/></svg></button>` : esc(chName(c))}</span>
    ${fanSvg(c, 28, 1.3)}
    <span class="t-vals"><span data-k="t" style="color:${heat(c.temperature, chanHeatKind(c))}">${fmtT(c.temperature)}<small class="u">${tUnit()}</small></span>${c.HasSpeed ? `<span data-k="r">${c.rpm ?? 0}<small class="u">${t('unit.rpm')}</small></span>` : ''}${c.volts && typeof c.volts === 'object' && c.powerOutString ? `<span data-k="w" title="${t('ov.output')}">${esc(c.powerOutString)}<small class="u">W</small></span>` : ''}</span>
  </div>`;
}

export function fanBoard(dev, _unused) {
  const data = store.data[dev.serial], edit = !!editing[dev.serial];
  const { groups, rest } = orderedGroups(dev.serial, data);
  const block = (gid, title, items) => {
    if (!edit && !items.length) return '';
    const header = gid === null
      ? (groups.length ? `<div class="fg-head"><span class="fg-title">${t('arrange.ungrouped')}</span></div>` : '')
      : `<div class="fg-head">${edit ? `<input class="fg-name" data-gname="${esc(gid)}" value="${esc(title)}" aria-label="${t('arrange.groupName')}"><button type="button" class="btn small" data-gdel="${esc(gid)}">${t('arrange.ungroup')}</button>` : `<span class="fg-title">${esc(title)}</span>`}</div>`;
    return `<div class="fgroup ${edit ? 'edit' : ''}">${header}<div class="tiles" data-drop="${esc(gid ?? '')}">${items.map((c) => tile(dev, c, edit)).join('')}${edit && !items.length ? `<div class="drop-hint">${t('arrange.dropHere')}</div>` : ''}</div></div>`;
  };
  const board = groups.map((g) => block(g.id, g.name, g.items)).join('') + block(null, '', rest);
  if (!edit) return board;
  const separate = !!Object.keys(data?.rgbDevices || {}).length;
  const boardIds = new Set(boardChannels(data).map((c) => c.channelId));
  const ports = (separate ? channelsOf({ devices: data.rgbDevices }) : channelsOf(data).filter((c) => !boardIds.has(c.channelId)))
    .map((c) => [c, identifyAttrs(dev, c, separate)])
    .filter(([, attrs]) => attrs)
    .map(([c, attrs]) => `<div class="tile" ${attrs}><span class="t-name">${esc(chName(c))}</span></div>`);
  for (const c of channelsOf(data).filter((item) => item.IsLinkAdapter)) {
    for (const [id, part] of Object.entries(c.SubDevices || {})) {
      const attrs = identifyAttrs(dev, c, false, +id);
      if (attrs) ports.push(`<div class="tile" ${attrs}><span class="t-name">${esc(chName(c))} · ${esc(part.Name)} ${+id + 1}</span></div>`);
    }
  }
  const rgbPorts = edit && ports.length ? `<div class="fgroup" data-identify-ports hidden><div class="fg-head"><span class="fg-title">${t('identify.ports')}</span></div><div class="tiles">${ports.join('')}</div></div>` : '';
  return board + rgbPorts;
}

/* inline rename of a channel label: the element is swapped for a text field, Enter / leaving the field saves,
   Esc cancels. deviceType 0 = device channel (UpdateDeviceLabel), 1 = RGB port (UpdateRGBDeviceLabel); done() redraws. */
export function inlineRename(el, { serial, channelId, current, deviceType = 0, done }) {
  const inp = document.createElement('input');
  inp.className = 'rename-input'; inp.value = current; inp.maxLength = 32; inp.setAttribute('aria-label', t('arrange.rename'));
  el.replaceWith(inp); inp.focus(); inp.select();
  let finished = false;
  const finish = async (save) => {
    if (finished) return; finished = true;
    const name = inp.value.trim();
    if (save && name && name !== current) {
      await act(api.setLabel(serial, channelId, name, deviceType), t('arrange.renamed', { name }));
      await refreshDevice(serial);
    }
    done();
  };
  inp.addEventListener('keydown', (ev) => { if (ev.key === 'Enter') finish(true); if (ev.key === 'Escape') finish(false); });
  inp.addEventListener('blur', () => finish(true));
  return inp;
}

export function bindFanBoard(root, dev, rerender) {
  if (!root) return;
  const serial = dev.serial, edit = !!editing[serial];
  const bar = $('[data-arrange-bar]', root);
  if (bar) {
    bar.innerHTML = edit
      ? `<span class="hint">${t('arrange.hint')}</span>${identifySwitch(dev, 'arrange')}<button type="button" class="btn small" data-add-group>${t('arrange.addGroup')}</button><button type="button" class="btn small primary" data-arrange>${t('arrange.done')}</button>`
      : `<button type="button" class="btn small" data-arrange>${t('arrange.start')}</button>`;
  }
  $('[data-arrange]', root)?.addEventListener('click', () => { editing[serial] = !edit; rerender(); });
  if (!edit) return;
  bindIdentify(root, dev, 'arrange');
  const l = layoutOf(serial, store.data[serial]);
  $('[data-add-group]', root)?.addEventListener('click', () => {
    l.groups.push({ id: `g${Date.now().toString(36)}`, name: t('arrange.newGroup') }); saveLayout(l); rerender();
  });
  $$('[data-gname]', root).forEach((inp) => inp.addEventListener('change', () => {
    const g = l.groups.find((x) => x.id === inp.dataset.gname); if (g) { g.name = inp.value.trim() || t('arrange.newGroup'); saveLayout(l); }
  }));
  $$('[data-gdel]', root).forEach((b) => b.addEventListener('click', () => {
    const id = b.dataset.gdel; l.groups = l.groups.filter((g) => g.id !== id);
    Object.keys(l.groupOf).forEach((k) => l.groupOf[k] === id && delete l.groupOf[k]); saveLayout(l); rerender();
  }));
  // rename -> device label (POST /api/label)
  $$('[data-rename]', root).forEach((b) => b.addEventListener('click', (e) => {
    e.stopPropagation();
    const ch = +b.dataset.rename, c = boardChannels(store.data[serial]).find((x) => x.channelId === ch);
    inlineRename(b, { serial, channelId: ch, current: chName(c), done: rerender });
  }));
  // drag & drop
  const clear = () => $$('.tile', root).forEach((x) => x.classList.remove('drop-before', 'drop-after', 'dragging'));
  $$('.tile[data-ch]', root).forEach((tl) => {
    tl.addEventListener('dragstart', (e) => { dragId = tl.dataset.ch; tl.classList.add('dragging'); e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', dragId); });
    tl.addEventListener('dragend', clear);
    tl.addEventListener('dragover', (e) => {
      if (dragId === null) return; e.preventDefault(); e.stopPropagation();
      const r = tl.getBoundingClientRect(), after = e.clientX > r.left + r.width / 2;
      $$('.tile', root).forEach((x) => x !== tl && x.classList.remove('drop-before', 'drop-after'));
      tl.classList.toggle('drop-after', after); tl.classList.toggle('drop-before', !after);
    });
    tl.addEventListener('drop', (e) => {
      e.preventDefault(); e.stopPropagation();
      const target = tl.dataset.ch; if (target === dragId) return clear();
      const after = tl.classList.contains('drop-after'), o = l.order.filter((x) => x !== dragId);
      o.splice(o.indexOf(target) + (after ? 1 : 0), 0, dragId); l.order = o;
      const g = l.groupOf[target]; if (g) l.groupOf[dragId] = g; else delete l.groupOf[dragId];
      dragId = null; saveLayout(l); rerender();
    });
  });
  $$('[data-drop]', root).forEach((zone) => {
    zone.addEventListener('dragover', (e) => { if (dragId !== null) { e.preventDefault(); zone.classList.add('drop-zone'); } });
    zone.addEventListener('dragleave', () => zone.classList.remove('drop-zone'));
    zone.addEventListener('drop', (e) => {
      e.preventDefault(); const gid = zone.dataset.drop || null;
      if (gid) l.groupOf[dragId] = gid; else delete l.groupOf[dragId];
      l.order = [...l.order.filter((x) => x !== dragId), dragId]; dragId = null; saveLayout(l); rerender();
    });
  });
}

/* RGB cluster: while a device is in the cluster, the cluster drives its lighting; effects and colours set on the
   device are saved but not shown. Lighting pages say so and offer to take the device out (same call as the
   switch on the device page). */
export function clusterBanner(dev) {
  const p = store.data[dev.serial]?.DeviceProfile || {};
  if (!p.RGBCluster || !(dev.methods || []).includes('ProcessSetRgbCluster')) return '';
  return `<div class="cluster-note" role="status"><svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" aria-hidden="true"><circle cx="6" cy="12" r="2.5"/><circle cx="18" cy="6" r="2.5"/><circle cx="18" cy="18" r="2.5"/><path d="M8.3 10.9l7.4-3.8M8.3 13.1l7.4 3.8"/></svg>
    <span>${esc(t('light.clusterNote'))}</span><a class="btn small" href="#/cluster">${esc(t('light.clusterOpen'))}</a><button type="button" class="btn small" data-leave-cluster="${esc(dev.serial)}">${esc(t('light.clusterLeave'))}</button></div>`;
}
document.addEventListener('click', async (e) => {
  const b = e.target.closest?.('[data-leave-cluster]'); if (!b) return;
  b.disabled = true;
  if (await act(post('/api/color/setCluster', { deviceId: b.dataset.leaveCluster, mode: 0 }), t('light.clusterLeft'))) { await refreshDevice(b.dataset.leaveCluster); go(location.hash); }
  else b.disabled = false;
});
