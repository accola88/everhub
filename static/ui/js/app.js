// Modern UI entry: loads devices, builds the navigation from what each device can do and
// routes between pages. Pages live in ./pages/*.js and export render(ctx).
import { $, $$, esc, ICON, CHEV, battIcon, battLevel, toast, units, poll } from './core.js';
import { initI18n, t, tName } from './i18n.js';
import { api } from './api.js';
import { loadSlots, stopEffects, liveExtra } from './effects.js';

export const store = {
  dashboard: null,      // OpenLinkHub dashboard settings (language, °C/°F ...)
  devices: [],          // /api/ui/devices: category, methods, flags, channels
  data: {},             // serial -> /api/devices/<serial> (full device JSON)
  layout: {},           // /api/ui/layout (tile order, groups, colour slots ...)
  info: null,           // system + build info
  view: { name: 'overview' },
  expanded: null
};

const has = (dev, m) => dev.methods.includes(m);
// keyboards whose driver has the method but never applies the value (their classic page has no such control either)
const tpl = (dev) => (store.data[dev.serial] || {}).Template || dev.template;
const NO_ACTUATION = new Set(['vanguard96.html', 'vanguard96W.html', 'vanguard99airW.html']);
const NO_DIAL = new Set(['galleon100sd.html', 'clipperpromini60.html']);
let portsMod = null;   // pages/ports.js, loaded at start: decides whether a device gets a "Ports" section
let mouseMod = null;   // pages/mouse.js: the sections of a mouse follow its driver methods
let macroMod = null;   // pages/macros.js: the macro list for the navigation
let appMod = null;     // pages/apps.js: the application profiles for the navigation
const periph = {};     // pages/headset.js, controller.js, accessory.js: same for these categories
// devices the navigation lists: drivers mark some devices hidden; USB receivers are listed anyway while connected
// (they have their own page: paired devices, polling rate)
export const listed = (d) => !d.hidden || d.category === 'dongle';
export const byCat = (cat) => store.devices.filter((d) => listed(d) && d.category === cat);

/* Sections of a device page. Derived from methods/fields, so devices added upstream
   automatically get the right sections. Devices none of the categories recognises get the minimal
   "generic" page (product, firmware, serial). */
// current LCD mode (device wide or of the first LCD channel)
function lcdValue(d) {
  const p = d.DeviceProfile || {}, names = d.LCDModes || {};
  const mode = p.LCDModes && Object.keys(p.LCDModes).length ? Object.values(p.LCDModes)[0] : p.LCDMode;
  return mode !== undefined && names[mode] ? tName('lcdm', names[mode]) : '';
}
export function sectionsOf(dev) {
  const d = store.data[dev.serial] || {};
  const s = [];
  switch (dev.category) {
    case 'cooling': {
      const ch = dev.channels.map((c) => c.fields);
      const fanCount = Object.values(d.devices || {}).filter((c) => c && c.HasSpeed && !c.IsVrmCooler).length;
      if (fanCount || ch.some((c) => c.HasSpeed) || has(dev, 'UpdateSpeedProfile')) s.push({ id: 'fans', label: t('nav.fans'), value: fanCount ? String(fanCount) : '' });
      if (has(dev, 'UpdateRgbProfile') || (has(dev, 'UpdateRgbProfileData') && d.RGBModes?.length)) s.push({ id: 'light', label: t('nav.light') });
      if (portsMod?.hasPorts(dev, d)) s.push({ id: 'ports', label: t('nav.ports') });
      // only with an LCD attached (hubs have the method also without an LCD pump), as the classic pages
      if (d.HasLCD) s.push({ id: 'lcd', label: t('nav.lcd'), value: lcdValue(d) });
      break;
    }
    case 'psu': {
      s.push({ id: 'power', label: t('nav.power') });
      if (has(dev, 'UpdatePsuFan') && d.FanModes) s.push({ id: 'fan', label: t('nav.psuFan'), value: tName('psufan', d.FanModes[d.DeviceProfile?.FanMode] ?? '') });
      break;
    }
    case 'display': {
      if (has(dev, 'UpdateRgbProfile') && d.RGBModes?.length) s.push({ id: 'light', label: t('nav.light') });
      // round pump / block displays; the Nexus strip has its own screen editor
      if (d.HasLCD && has(dev, 'UpdateDeviceLcd')) s.push({ id: 'lcd', label: t('nav.lcd'), value: lcdValue(d) });
      s.push(...(periph.display?.displaySections(dev, d) || []));
      break;
    }
    case 'headset':
      s.push(...(periph.headset?.headsetSections(dev, d) || []));
      break;
    case 'controller':
      s.push(...(periph.controller?.controllerSections(dev, d) || []));
      break;
    case 'accessory':
      s.push(...(periph.accessory?.accessorySections(dev, d) || []));
      break;
    case 'keyboard': {
      s.push({ id: 'light', label: t('nav.light') });
      if (has(dev, 'UpdateDeviceKeyAssignment')) s.push({ id: 'keys', label: t('nav.keys') });
      if (has(dev, 'UpdateDeviceKeyActuation') && !NO_ACTUATION.has(tpl(dev))) s.push({ id: 'actuation', label: t('nav.actuation') });
      if (has(dev, 'UpdateControlDial') && !NO_DIAL.has(tpl(dev)) && d.ControlDialOptions && Object.keys(d.ControlDialOptions).length) {
        s.push({ id: 'dial', label: t('nav.dial') });
      }
      // polling rate only on the cable (Usb false = on the receiver), as the classic pages
      const polling = has(dev, 'UpdatePollingRate') && d.Usb !== false && d.PollingRates && Object.keys(d.PollingRates).length;
      if (polling || has(dev, 'UpdateDebounceTime') || has(dev, 'ProcessGetKeyboardPerformance') || has(dev, 'ProcessSetKeyboardFlashTap')) s.push({ id: 'perf', label: t('nav.perf') });
      break;
    }
    case 'dongle':
      // the SCUF OMEGA and SABRE v3 PRO receivers have their own device page; other receivers get the native one
      // (firmware, serial, polling rate and paired devices where the receiver reports them)
      s.push({ id: 'device', label: t('nav.device') });
      break;
    case 'mouse':
      s.push(...(mouseMod?.mouseSections(dev, d) || []));
      break;
    case 'memory':
      s.push({ id: 'light', label: t('nav.light') });
      s.push({ id: 'modules', label: t('nav.modules') });
      break;
    case 'capture':
      // capture card (AVerMedia Live Gamer Ultra 2.1): picture, audio, lighting (always: without it the page says why) and info
      s.push({ id: 'video', label: t('cap.nav.video') }, { id: 'audio', label: t('cap.nav.audio') }, { id: 'rgb', label: t('cap.nav.rgb') }, { id: 'info', label: t('cap.nav.info') });
      break;
    default:
      s.push({ id: 'generic', label: t('nav.device') });
  }
  if (!['generic', 'dongle', 'psu', 'capture'].includes(dev.category)) s.push({ id: 'device', label: t('nav.device') });
  return s;
}

const REPO_URL = 'https://github.com/accola88/everhub';   // the EverHub repository (GitHub entry of the rail)
const tool = ([icon, key, href]) => `<a class="item" href="${href}" ${href.startsWith('http') ? 'target="_blank" rel="noopener"' : ''} ${href === `#/${store.view.name}` ? 'aria-current="page"' : ''}>${ICON[icon]}<span class="name">${t(key)}</span></a>`;
// "Einstellungen" opens like a device: one short page per area
const SET_SECS = ['ui', 'light', 'input', 'audio', 'access', 'data', 'devices', 'about'];
function settingsNav(v) {
  const open = store.expanded === 'settings';
  return `<button class="item ${open ? 'open' : ''}" data-setnav aria-expanded="${open}">${ICON.settings}<span class="name">${t('nav.settings')}</span>${CHEV}</button>
    <div class="sub ${open ? 'open' : ''}"><div><div class="sub-list">
      ${SET_SECS.map((sec) => `<button class="sub-item" data-setsec="${sec}" tabindex="${open ? 0 : -1}" ${v.name === 'settings' && v.sec === sec ? 'aria-current="page"' : ''}><span>${t(`set.nav.${sec}`)}</span></button>`).join('')}
    </div></div></div>`;
}
// "Makros" opens like a device: one entry per macro and "+ Neues Makro"
function macrosNav(v) {
  const open = store.expanded === 'macros', list = macroMod?.macroList() || [];
  const item = (sub, label, cls = '') => `<button class="sub-item ${cls}" data-macsec="${esc(sub)}" tabindex="${open ? 0 : -1}" ${v.name === 'macros' && v.sub === sub ? 'aria-current="page"' : ''}><span>${label}</span></button>`;
  return `<button class="item ${open ? 'open' : ''}" data-macnav aria-expanded="${open}">${ICON.macro}<span class="name">${t('nav.macros')}</span>${CHEV}</button>
    <div class="sub ${open ? 'open' : ''}"><div><div class="sub-list">
      ${list.map((m) => item(String(m.id), esc(m.name))).join('')}${item('new', `+ ${esc(t('mac.new'))}`, 'add')}
    </div></div></div>`;
}
// "Anwendungen" the same way: one entry per application profile and "+ Anwendung"
function appsNav(v) {
  const open = store.expanded === 'apps', list = appMod?.appList() || [];
  const item = (sub, label, cls = '') => `<button class="sub-item ${cls}" data-appsec="${esc(sub)}" tabindex="${open ? 0 : -1}" ${v.name === 'apps' && v.sub === sub ? 'aria-current="page"' : ''}><span>${label}</span></button>`;
  return `<button class="item ${open ? 'open' : ''}" data-appnav aria-expanded="${open}">${ICON.apps}<span class="name">${t('nav.apps')}</span>${CHEV}</button>
    <div class="sub ${open ? 'open' : ''}"><div><div class="sub-list">
      ${list.map((a) => item(a.applicationId, esc(a.applicationName))).join('')}${item('new', `+ ${esc(t('app.new'))}`, 'add')}
    </div></div></div>`;
}

/* ---------- navigation ---------- */
function renderNav() {
  const v = store.view;
  const devs = store.devices.filter(listed);
  $('#nav').innerHTML = `
    <button class="item" data-go="overview" ${v.name === 'overview' ? 'aria-current="page"' : ''}>${ICON.overview}<span class="name">${t('nav.overview')}</span></button>
    ${devs.map((d) => {
      const open = store.expanded === d.serial, data = store.data[d.serial] || {};
      const batt = typeof data.BatteryLevel === 'number' && data.BatteryLevel > 0 ? `<span class="batt-mini lvl-${battLevel(data.BatteryLevel)}">${data.BatteryLevel} %</span>` : '';
      return `
      <button class="item ${open ? 'open' : ''}" data-dev="${esc(d.serial)}" aria-expanded="${open}">${ICON[d.category] || ICON.generic}<span class="name">${esc(d.product)}</span>${batt}${CHEV}</button>
      <div class="sub ${open ? 'open' : ''}"><div><div class="sub-list">
        ${sectionsOf(d).map((s) => `<button class="sub-item" data-dev="${esc(d.serial)}" data-sec="${s.id}" tabindex="${open ? 0 : -1}"
          ${v.name === 'device' && v.serial === d.serial && v.sec === s.id ? 'aria-current="page"' : ''}><span>${esc(s.label)}</span>${s.value ? `<span class="val">${esc(s.value)}</span>` : ''}</button>`).join('')}
      </div></div></div>`;
    }).join('')}`;
  // the tools sit at the bottom of the rail, above build and version, as in the original OpenLinkHub sidebar
  $('#nav-tools').innerHTML = `
    <div class="nav-sep"></div>
    ${macrosNav(v)}
    ${tool(['cluster', 'nav.cluster', '#/cluster'])}
    ${appsNav(v)}
    ${settingsNav(v)}
    ${tool(['github', 'nav.github', REPO_URL])}`;
  fitNavValues();
}

// a section value (current effect, dial function ...) that does not fit next to its label is left out
// instead of being cut off; the whole value stays in the tooltip
function fitNavValues() {
  // reads and writes in separate passes (one layout instead of one per item): show all values, measure, then hide the cut ones
  const items = $$('#nav .sub-item').map((b) => ({ b, val: b.querySelector('.val'), cut: false })).filter((x) => x.val);
  items.forEach((x) => { x.val.hidden = false; });
  items.forEach((x) => { x.cut = x.b.scrollWidth > x.b.clientWidth + 1; });
  items.forEach(({ b, val, cut }) => {
    val.hidden = cut;
    if (cut) b.title = `${b.firstElementChild.textContent}: ${val.textContent}`; else b.removeAttribute('title');
  });
}
let fitTimer = null;
window.addEventListener('resize', () => { clearTimeout(fitTimer); fitTimer = setTimeout(fitNavValues, 120); });
document.fonts?.ready.then(fitNavValues);

function renderFoot() {
  const b = store.info?.build || {}, p = store.info?.product || {};
  // sign-out only with the authentication switched on (dashboard setting authEnabled); the backend answers /auth/logout
  const logout = store.dashboard?.authEnabled
    ? `<button type="button" class="item rail-logout" data-logout>${ICON.logout}<span class="name">${t('nav.logout')}</span></button>` : '';
  $('#rail-foot').innerHTML = `${logout}
    <div><span>Build</span><span>${esc((p.revision || b.revision || '').slice(0, 7) || '–')}</span></div>
    <div><span>Version</span><span>${esc(p.version || b.buildVersion || '–')}</span></div>`;
}

// POST /auth/logout ends the session (204; 401 when it ended already) and leads to the sign-in page
$('#rail-foot').addEventListener('click', async (e) => {
  const btn = e.target.closest('[data-logout]'); if (!btn || btn.disabled) return;
  btn.disabled = true;
  try {
    const res = await fetch('/auth/logout', { method: 'POST', credentials: 'same-origin', cache: 'no-store' });
    if (res.status === 204 || res.status === 401) { window.location.replace('/login'); return; }
    toast(t('nav.logoutFailed'), 'warn');
  } catch (err) {
    console.warn(err); toast(t('nav.logoutFailed'), 'warn');
  }
  btn.disabled = false;
});

const onNavClick = (e) => {
  const b = e.target.closest('button'); if (!b) return;
  if (b.dataset.go) return go('#/');
  if (b.dataset.setsec) return go(`#/settings/${b.dataset.setsec}`);
  if (b.dataset.macsec) return go(`#/macros/${b.dataset.macsec}`);
  if (b.dataset.appsec) return go(`#/apps/${b.dataset.appsec}`);
  if ('appnav' in b.dataset) {
    if (store.expanded === 'apps' && store.view.name === 'apps') { store.expanded = null; renderNav(); return; }
    return go('#/apps');
  }
  if ('macnav' in b.dataset) {
    if (store.expanded === 'macros' && store.view.name === 'macros') { store.expanded = null; renderNav(); return; }
    return go('#/macros');
  }
  if ('setnav' in b.dataset) {
    if (store.expanded === 'settings' && store.view.name === 'settings') { store.expanded = null; renderNav(); return; }
    return go(`#/settings/${SET_SECS[0]}`);
  }
  const serial = b.dataset.dev; if (!serial) return;
  if (b.dataset.sec) return go(`#/d/${encodeURIComponent(serial)}/${b.dataset.sec}`);
  if (store.expanded === serial && store.view.serial === serial) { store.expanded = null; renderNav(); return; }
  const dev = store.devices.find((d) => d.serial === serial);
  go(`#/d/${encodeURIComponent(serial)}/${sectionsOf(dev)[0].id}`);
};
$('#nav').addEventListener('click', onNavClick);
$('#nav-tools').addEventListener('click', onNavClick);

/* ---------- routing ---------- */
const pages = {};
async function page(name) { return (pages[name] ||= await import(`./pages/${name}.js`)); }

export function go(hash) { if (location.hash === hash) route(); else location.hash = hash; }

async function route() {
  stopEffects();
  const parts = location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent);
  if (parts[0] === 'd' && parts[1]) {
    store.view = { name: 'device', serial: parts[1], sec: parts[2] };
    store.expanded = parts[1];
  } else if (parts[0] === 'settings') {
    store.view = { name: 'settings', sec: SET_SECS.includes(parts[1]) ? parts[1] : SET_SECS[0] };
    store.expanded = 'settings';
  }
  else if (parts[0] === 'macros') {
    // no macro chosen: the first one (or the "new macro" form when there is none)
    const first = macroMod?.macroList()[0];
    if (!parts[1] && first) return go(`#/macros/${first.id}`);
    store.view = { name: 'macros', sub: parts[1] || 'new' }; store.expanded = 'macros';
  } else if (parts[0] === 'apps') {
    const first = appMod?.appList()[0];
    if (!parts[1] && first) return go(`#/apps/${first.applicationId}`);
    store.view = { name: 'apps', sub: parts[1] || 'new' }; store.expanded = 'apps';
  } else if (parts[0] === 'cluster') { store.view = { name: 'cluster' }; store.expanded = null; }
  else store.view = { name: 'overview' };
  renderNav();
  try {
    if (store.view.name === 'device') {
      const dev = store.devices.find((d) => d.serial === store.view.serial);
      if (!dev) return go('#/');
      await refreshDevice(dev.serial);
      const sec = store.view.sec || sectionsOf(dev)[0].id;
      // the lighting page of display devices (XC7) is the one of cooling devices with a single device-level channel
      const name = sec === 'device' ? 'device' : sec === 'generic' ? 'generic' : sec === 'lcd' ? 'lcd'
        : sec === 'light' && dev.category === 'display' ? 'cooling' : `${dev.category}`;
      // sub pages of a section (e.g. the fan curve editor: #/d/<serial>/fans/edit/<channel|all>)
      (await page(name)).render({ dev, sec, sub: parts.slice(3) });
    } else (await page(store.view.name)).render({ sec: store.view.sec, sub: parts.slice(1) });
  } catch (e) {
    console.error(e);
    $('#main').innerHTML = `<p class="empty-note" style="padding:40px 0">${esc(t('common.loadFailed'))}</p>`;
  }
}

// the introspection data changes when the hardware configuration does (e.g. external hub devices)
export async function refreshUiDevices() {
  try { store.devices = await api.uiDevices(); } catch (e) { console.warn(e); }
}

export async function refreshDevice(serial) {
  try { store.data[serial] = await api.device(serial); } catch (e) { console.warn(e); }
  return store.data[serial];
}
export const rerenderNav = renderNav;

// wireless devices register when they wake up (a controller behind its receiver, a mouse that was asleep) and leave
// when they sleep or are unplugged: the list is checked every 5 s (16 KB, paused in a hidden tab) and the navigation is
// rebuilt only when the set of shown devices changed
const shownKey = (list) => list.filter(listed).map((d) => d.serial).sort().join('|');
// battery levels: every minute from the list the drivers report to; a level shown in the sidebar is changed in place
let batteryAt = Date.now();
async function watchBatteries() {
  if (Date.now() - batteryAt < 60000) return;
  batteryAt = Date.now();
  const stats = await api.batteryStats().catch(() => null);
  let rebuild = false;
  Object.entries(stats || {}).forEach(([serial, b]) => {
    const data = store.data[serial], level = Number(b?.Level);
    if (!data || !(level > 0) || data.BatteryLevel === level) return;
    data.BatteryLevel = level;
    const mini = $(`#nav [data-dev="${CSS.escape(serial)}"] .batt-mini`);
    if (mini) { mini.textContent = `${level} %`; mini.className = `batt-mini lvl-${battLevel(level)}`; } else rebuild = true;
  });
  if (rebuild) renderNav();
}
async function watchDevices() {
  watchBatteries();
  const list = await api.uiDevices().catch(() => null);
  if (!list || shownKey(list) === shownKey(store.devices)) return;
  const before = new Set(store.devices.filter(listed).map((d) => d.serial));
  store.devices = list;
  await Promise.all(list.filter((d) => listed(d) && !before.has(d.serial)).map((d) => refreshDevice(d.serial)));
  const v = store.view;
  if (v.name === 'device' && !list.some((d) => d.serial === v.serial && listed(d))) return go('#/');   // its page is gone
  if (v.name === 'overview') return route();   // the overview shows the devices as groups
  renderNav();
}

// coolant temperature for the "liquid temperature" effect preview: first AIO / pump channel that reports one
liveExtra.liquid = () => {
  for (const d of Object.values(store.data)) for (const c of Object.values(d?.devices || {})) {
    if (c && (c.AIO || /pump|h1\d\di|elite|titan/i.test(c.name || '')) && c.temperature > 0) return c.temperature;
  }
  return 0;
};

/* ---------- start ---------- */
(async function start() {
  try {
    const [dash, layout] = await Promise.all([api.dashboard(), api.uiLayout().catch(() => ({}))]);
    store.dashboard = dash; store.layout = layout;
    units.celsius = store.dashboard?.celsius !== false;
    // a language only the modern UI has is kept in its own store (uiLang), the others in the dashboard
    await initI18n(layout.uiLang || store.dashboard?.languageCode);
    const [devices, info] = await Promise.all([api.uiDevices(), api.systemInfo().catch(() => null)]);
    store.devices = devices; store.info = info;
    loadSlots(layout);
    portsMod = await import('./pages/ports.js');
    mouseMod = await import('./pages/mouse.js');
    macroMod = await import('./pages/macros.js');
    appMod = await import('./pages/apps.js');
    await Promise.all([macroMod.loadMacros(), appMod.loadApps()]);
    [periph.headset, periph.controller, periph.accessory, periph.display] = await Promise.all(['headset', 'controller', 'accessory', 'display'].map((n) => import(`./pages/${n}.js`)));
    await Promise.all(devices.filter(listed).map((d) => refreshDevice(d.serial)));
    renderFoot();
    window.addEventListener('hashchange', route);
    route();
    poll(watchDevices, 5000);
  } catch (e) {
    console.error(e);
    $('#main').innerHTML = `<p class="empty-note" style="padding:40px 0">${esc(t('common.loadFailed'))}</p>`;
  }
})();
