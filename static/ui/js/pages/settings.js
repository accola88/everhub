// Settings of EverHub in the modern UI, one short page per area (#/settings/<sec>).
// Values come from /api/dashboard and /api/ui/settings (scheduler, displays, audio, languages: read only addition);
// everything is saved through the endpoints the classic settings page uses.
import { $, $$, esc, ui, mount, act, toast, units } from '../core.js';
import { t, lang, langOf, LANGS } from '../i18n.js';
import { api, get, post, hexToRgb } from '../api.js';
import { store } from '../app.js';

export const SECTIONS = ['ui', 'light', 'input', 'audio', 'access', 'data', 'devices', 'about'];

const SAVE_ICON = '<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 3.5h11l3.5 3.5v11.5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5.5a2 2 0 0 1 2-2z"/><path d="M7.5 3.5v4.5h8V3.5"/><rect x="7" y="13" width="10" height="7.5" rx="1"/></svg>';

let extra = null;   // /api/ui/settings, loaded once per visit of the settings
let devPageSize = 10;   // supported devices per page, 10 like the classic table (kept while the UI is open)
async function loadExtra(force) {
  if (!extra || force) extra = await get('/api/ui/settings').then((r) => (r.status === 1 ? r.data : null)).catch(() => null);
  return extra || { scheduler: {}, displays: [], audio: {}, languages: [], rgbModes: [] };
}

// dashboard settings: the backend takes the whole object (POST /api/dashboard/update)
async function saveDash(patch) {
  const body = { ...store.dashboard, ...patch };
  if (await act(post('/api/dashboard/update', body))) { Object.assign(store.dashboard, patch); units.celsius = store.dashboard.celsius !== false; return true; }
  return false;
}

const page = (sec, html) => mount(`settings-${sec}`, `
  <div class="dev-head"><h1>${t('nav.settings')}</h1></div>
  <section class="set-page">${html}</section>`);

const head = (title, save = '') => `<div class="set-head"><h2 class="section-title">${title}</h2>${save}</div>`;
const saveBtn = (attr) => `<button type="button" class="set-save" ${attr} aria-label="${esc(t('set.save'))}" title="${esc(t('set.save'))}">${SAVE_ICON}</button>`;
const input = (type, val, label, attrs = '') => `<input class="set-in" type="${type}" value="${esc(val ?? '')}" aria-label="${esc(label)}" ${attrs}>`;

// floppy of a group: dot while something differs from what was saved
function dirtyTracker(root, btn) {
  const mark = () => { btn.classList.add('dirty'); btn.setAttribute('aria-label', `${t('set.save')} – ${t('set.unsaved')}`); };
  root.addEventListener('input', mark); root.addEventListener('change', mark);
  return () => { btn.classList.remove('dirty'); btn.setAttribute('aria-label', t('set.save')); };
}

export async function render({ sec = 'ui' }) {
  if (!SECTIONS.includes(sec)) sec = 'ui';
  const fn = { ui: uiPage, light: lightPage, input: inputPage, audio: audioPage, access: accessPage, data: dataPage, devices: devicesPage, about: aboutPage }[sec];
  await fn();
}

/* ---------- Oberfläche ---------- */
async function uiPage() {
  const d = store.dashboard || {}, x = await loadExtra();
  // GET /api/ui/battery: the battery in the taskbar (src/battery); a build without it shows no switch
  const bat = await get('/api/ui/battery').then((r) => (r.status === 1 && r.data ? r.data : null)).catch(() => null);
  // GET /api/ui/hwmon: fans and temperatures in the system monitor (src/uhwmon, needs the kernel module uhwmon)
  const hw = await get('/api/ui/hwmon').then((r) => (r.status === 1 && r.data ? r.data : null)).catch(() => null);
  // backend language that belongs to a UI language (de -> de_DE ...); the UI knows more languages than the backend
  const backendOf = (l) => (x.languages || []).find((b) => langOf(b.code) === l);
  const backendName = (x.languages || []).find((b) => b.code === d.languageCode);
  const onlyHere = !backendOf(lang);
  page('ui', `
    ${head(t('set.nav.ui'))}
    <div class="set-list">
      ${ui.set(t('set.language'), ui.select(LANGS.map(([c, n]) => [c, n]), lang, t('set.language'), 'data-lang'),
        onlyHere ? t('set.languageOnly', { name: esc(backendName?.name || d.languageCode || '') }) : t('set.languageHint'))}
      ${ui.set(t('set.unit'), ui.seg([['c', '°C'], ['f', '°F']], d.celsius === false ? 'f' : 'c', t('set.unit'), 'data-unit'))}
    </div>
    ${head(t('nav.overview'))}
    <div class="set-list">
      ${ui.set(t('set.showLabels'), ui.toggle(d.showLabels !== false, t('set.showLabels'), 'data-labels'), t('set.showLabelsHint'))}
      ${ui.set(t('set.showAdd'), ui.toggle(d.addDeviceToDashboard !== false, t('set.showAdd'), 'data-showadd'), t('set.showAddHint'))}
    </div>
    ${bat || hw ? `${head(t('set.desktopTitle'))}
    <div class="set-list">
      ${bat ? ui.set(t('set.battery'), ui.toggle(!!bat.enabled, t('set.battery'), 'data-battery'), t('set.batteryHint')) : ''}
      ${hw ? ui.set(t('set.hwmon'), ui.toggle(!!hw.enabled, t('set.hwmon'), 'data-hwmon'), t('set.hwmonHint')) : ''}
    </div>
    ${bat ? `<p class="set-note warn" data-battery-note${bat.enabled && !bat.available ? '' : ' hidden'}>${t('set.batteryMissing')}</p>` : ''}
    ${hw ? `<p class="set-note warn" data-hwmon-note${hwmonNote(hw) ? '' : ' hidden'}>${hwmonNote(hw)}</p>` : ''}` : ''}`);
  $('[data-lang]').addEventListener('change', async (e) => {
    const l = e.target.value, b = backendOf(l);
    // a language the backend knows is set for both interfaces; the others only here
    if (b) { if (!(await saveDash({ languageCode: b.code }))) return; await api.setUiLayout('uiLang', null).catch(() => {}); }
    else if (!(await act(api.setUiLayout('uiLang', l)))) return;
    window.location.reload();
  });
  $('[data-unit]').addEventListener('segchange', (e) => saveDash({ celsius: e.detail === 'c' }));
  $('[data-labels]').addEventListener('change', (e) => saveDash({ showLabels: e.target.checked }));
  $('[data-showadd]').addEventListener('change', (e) => saveDash({ addDeviceToDashboard: e.target.checked }));
  $('[data-battery]')?.addEventListener('change', async (e) => {
    const box = e.target, on = box.checked;
    box.disabled = true;
    const r = await post('/api/ui/battery', { enabled: on }).catch(() => null);
    box.disabled = false;
    if (r?.status === 1 && r.data) {
      box.checked = !!r.data.enabled;
      $('[data-battery-note]').hidden = !(r.data.enabled && !r.data.available);
      toast(t('common.saved'));
    } else { box.checked = !on; toast(t('set.batteryFailed'), 'warn'); }
  });
  $('[data-hwmon]')?.addEventListener('change', async (e) => {
    const box = e.target, on = box.checked;
    box.disabled = true;
    const r = await post('/api/ui/hwmon', { enabled: on }).catch(() => null);
    box.disabled = false;
    if (r?.status === 1 && r.data) {
      box.checked = !!r.data.enabled;
      const note = $('[data-hwmon-note]'), text = hwmonNote(r.data);
      note.textContent = text; note.hidden = !text;
      toast(t('common.saved'));
    } else { box.checked = !on; toast(t('set.hwmonFailed'), 'warn'); }
  });
}

// what keeps the switched-on sensors from the system monitor: the kernel module is not loaded, or the service may not open it
function hwmonNote(hw) {
  if (!hw.enabled) return '';
  if (!hw.present) return t('set.hwmonNoModule');
  return hw.available ? '' : t('set.hwmonNoAccess');
}

/* ---------- Beleuchtung ---------- */
async function lightPage() {
  const d = store.dashboard || {}, x = await loadExtra(true), s = x.scheduler || {};
  const modes = (x.rgbModes || []).map((m) => [m, t(`fx.${m}`) === `fx.${m}` ? m : t(`fx.${m}`)]).sort((a, b) => a[1].localeCompare(b[1]));
  page('light', `
    ${head(t('nav.light'))}
    <div class="set-list">
      ${ui.set(t('set.rgbOff'), ui.toggle(!!d.rgbOff, t('set.rgbOff'), 'data-rgboff'), t('set.rgbOffHint'))}
    </div>
    ${head(t('set.schedule'))}
    <div class="set-list" data-sched>
      ${ui.set(t('set.scheduleOn'), ui.toggle(!!s.rgbControl, t('set.scheduleOn'), 'data-s="rgbControl"'), t('set.scheduleHint'))}
      <div class="set-sub" ${s.rgbControl ? '' : 'data-off'}>
        ${ui.set(t('set.offAt'), input('time', s.rgbOff || '22:00', t('set.offAt'), 'data-s="rgbOff"'))}
        ${ui.set(t('set.onAt'), input('time', s.rgbOn || '07:00', t('set.onAt'), 'data-s="rgbOn"'))}
        ${ui.set(t('set.lcdNight'), ui.toggle(!!s.lcdControl, t('set.lcdNight'), 'data-s="lcdControl"'))}
      </div>
    </div>
    ${head(t('set.allDevices'))}
    <div class="set-list">
      ${ui.set(t('set.allEffect'), `${ui.select(modes, 'rainbow', t('set.allEffect'), 'data-alleffect')}<button type="button" class="btn" data-alleffect-go>${t('set.apply')}</button>`, t('set.allEffectHint'))}
      ${ui.set(t('set.allColor'), `${ui.color('#ff0000', t('set.allColor'), '', 'data-allcolor')}<button type="button" class="btn" data-allcolor-go>${t('set.apply')}</button>`, t('set.allColorHint'))}
    </div>`);
  $('[data-rgboff]').addEventListener('change', (e) => saveDash({ rgbOff: e.target.checked }));
  // scheduler: the four values travel together (POST /api/scheduler/rgb), saved on every change
  const sched = $('[data-sched]');
  sched.addEventListener('change', async () => {
    const v = (k) => $(`[data-s="${k}"]`, sched);
    const body = { rgbControl: v('rgbControl').checked, rgbOff: v('rgbOff').value, rgbOn: v('rgbOn').value, lcdControl: v('lcdControl').checked };
    if (!body.rgbOff || !body.rgbOn) return;
    $('.set-sub', sched).toggleAttribute('data-off', !body.rgbControl);
    if (await act(post('/api/scheduler/rgb', body))) Object.assign(x.scheduler, body);
  });
  $('[data-alleffect-go]').addEventListener('click', () => act(post('/api/color/global', { profile: $('[data-alleffect]').value })));
  const cp = $('[data-allcolor]');
  cp.addEventListener('input', () => { cp.parentElement.style.background = cp.value; });
  $('[data-allcolor-go]').addEventListener('click', () => act(post('/api/color/all', { color: { ...hexToRgb(cp.value), brightness: 1 } })));
}

/* ---------- Eingabe ---------- */
// the backend's screen size: the first display plus every display beside it (width) or above/below it (height)
function desktop(ds) {
  if (!ds.length) return { w: 1920, h: 1080 };
  let w = ds[0].width, h = ds[0].height;
  ds.slice(1).forEach((d) => {
    if (d.left) { w += d.width; h = Math.max(h, d.height); }
    if (d.top) { h += d.height; w = Math.max(w, d.width); }
  });
  return { w, h };
}

async function inputPage() {
  const d = store.dashboard || {}, x = await loadExtra(true), ds = x.displays || [];
  const layouts = Object.entries(d.keyboardLayouts || { 0: 'QWERTY', 1: 'AZERTY' }).sort((a, b) => a[0] - b[0]);
  const pos = (v) => (v.left ? 'left' : v.top ? 'top' : 'none');
  const total = () => { const s = desktop(ds); return `${s.w} × ${s.h}`; };
  page('input', `
    ${head(t('set.keyboard'))}
    <div class="set-list">
      ${ui.set(t('set.kbLayout'), ui.seg(layouts, String(d.keyboardLayout || 0), t('set.kbLayout'), 'data-kblayout'), t('set.kbLayoutHint'))}
    </div>
    ${ds.length ? `${head(t('set.displays'))}
    <p class="set-note">${t('set.displaysHint')}</p>
    <div class="set-list" data-displays>
      ${ds.map((v, i) => ui.set(t('set.display', { n: v.index }),
        `<span class="set-size">${input('number', v.width, `${t('set.display', { n: v.index })} ${t('set.width')}`, `min="1" max="16384" data-dw="${i}"`)}<span aria-hidden="true">×</span>${input('number', v.height, `${t('set.display', { n: v.index })} ${t('set.height')}`, `min="1" max="16384" data-dh="${i}"`)}</span>
         ${i ? ui.select([['none', t('set.pos.none')], ['left', t('set.pos.left')], ['top', t('set.pos.top')]], pos(v), t('set.position'), `data-dp="${i}"`) : `<span class="set-first">${t('set.pos.first')}</span>`}`)).join('')}
      ${ui.set(t('set.desktop'), `<span class="ro" data-total>${total()}</span>`)}
    </div>` : ''}`);
  $('[data-kblayout]').addEventListener('segchange', (e) => saveDash({ keyboardLayout: +e.detail }));
  const box = $('[data-displays]'); if (!box) return;
  box.addEventListener('change', async (e) => {
    const i = +(e.target.dataset.dw ?? e.target.dataset.dh ?? e.target.dataset.dp); if (Number.isNaN(i)) return;
    const v = ds[i], w = +$(`[data-dw="${i}"]`, box).value, h = +$(`[data-dh="${i}"]`, box).value;
    const p = $(`[data-dp="${i}"]`, box)?.value || 'none';
    if (!(w >= 1 && h >= 1)) { toast(t('set.sizeInvalid'), 'warn'); return; }
    const body = { displayIndex: v.index, displayWidth: Math.round(w), displayHeight: Math.round(h), displayLeft: p === 'left', displayTop: p === 'top' };
    if (await act(post('/api/display/update', body))) {
      Object.assign(v, { width: body.displayWidth, height: body.displayHeight, left: body.displayLeft, top: body.displayTop });
      $('[data-total]', box).textContent = total();
    }
  });
}

/* ---------- Audio ---------- */
async function audioPage() {
  const x = await loadExtra(true), a = x.audio || {};
  const sinks = (a.sinks || []).map((s) => [`${s.serial}`, s.desc || s.name]);
  page('audio', `
    ${head(t('set.audioTitle'))}
    ${a.available ? `<div class="set-list">
      ${ui.set(t('set.audioOn'), ui.toggle(!!a.enabled, t('set.audioOn'), 'data-audio'), t('set.audioHint'))}
      ${a.enabled ? ui.set(t('set.audioOut'), sinks.length ? ui.select(sinks, String((a.sinks.find((s) => s.desc === a.sinkDesc) || {}).serial ?? ''), t('set.audioOut'), 'data-sink') : `<span class="ro">–</span>`, t('set.audioOutHint')) : ''}
    </div>` : `<p class="set-note">${t('set.audioHint')}</p><p class="set-note warn">${t('set.audioUnavailable')}</p>`}`);
  $('[data-audio]')?.addEventListener('change', async (e) => {
    if (await act(post('/api/audio/update', { enabled: e.target.checked }))) { await loadExtra(true); audioPage(); } else e.target.checked = !e.target.checked;
  });
  $('[data-sink]')?.addEventListener('change', (e) => {
    const s = a.sinks.find((k) => String(k.serial) === e.target.value); if (!s) return;
    act(post('/api/audio/outputDevice', { outputDeviceSerial: s.serial, outputDeviceName: s.name, outputDeviceDesc: s.desc }));
  });
}

/* ---------- Zugang ---------- */
async function accessPage() {
  const d = store.dashboard || {};
  page('access', `
    ${head(t('set.auth'), saveBtn('data-auth-save'))}
    <div class="set-list" data-auth>
      ${ui.set(t('set.authOn'), ui.toggle(!!d.authEnabled, t('set.authOn'), 'data-a="authEnabled"'), t('set.authHint'))}
      ${ui.set(t('set.user'), input('text', d.authUsername, t('set.user'), 'data-a="authUsername" autocomplete="username" spellcheck="false" maxlength="64"'), t('set.userHint'))}
      ${ui.set(t('set.password'), input('password', '', t('set.password'), 'data-a="authPassword" autocomplete="new-password" maxlength="72"'), t('set.passwordHint'))}
      ${ui.set(t('set.origin'), input('text', d.authOrigin, t('set.origin'), 'data-a="authOrigin" spellcheck="false" data-wide'), t('set.originHint'))}
      ${ui.set(t('set.lifetime'), `<span class="set-unit">${input('number', d.sessionLifetime || 60, t('set.lifetime'), 'data-a="sessionLifetime" min="15" max="240"')}<span>${t('set.minutes')}</span></span>`, t('set.lifetimeHint'))}
    </div>
    <p class="set-note">${t('set.restart')}</p>`);
  const box = $('[data-auth]'), btn = $('[data-auth-save]');
  const clean = dirtyTracker(box, btn);
  btn.addEventListener('click', async () => {
    const v = (k) => $(`[data-a="${k}"]`, box);
    const body = { authEnabled: v('authEnabled').checked, authUsername: v('authUsername').value.trim(), authPassword: v('authPassword').value,
      authOrigin: v('authOrigin').value.trim(), sessionLifetime: parseInt(v('sessionLifetime').value, 10) || 0 };
    if (await act(post('/api/auth/update', body))) {
      const { authPassword, ...keep } = body;
      Object.assign(store.dashboard, keep); v('authPassword').value = ''; clean();
    }
  });
}

/* ---------- Sicherung und Systemstart ---------- */
// the start helper (everhub-autostart.service) that has to be enabled for the switch to matter; EverHub cannot enable it itself.
// user: the installation of packaging/linux (a systemd user service), else the system service of the package
const AUTOSTART_CMD = (user) => (user ? 'systemctl --user enable everhub-autostart' : 'sudo systemctl enable everhub-autostart');

async function dataPage() {
  // GET /api/ui/autostart: the flag file of the service and the state of the helper; a build without it shows no switch
  const as = await get('/api/ui/autostart').then((r) => (r.status === 1 && r.data ? r.data : null)).catch(() => null);
  page('data', `
    ${head(t('set.backup'))}
    <div class="set-list">
      ${ui.set(t('set.backupDl'), `<a class="btn" href="/api/backup" download>${t('set.download')}</a>`, t('set.backupHint'))}
      ${ui.set(t('set.restore'), `<label class="btn set-file">${t('set.chooseFile')}<input type="file" accept=".zip,application/zip" data-restore hidden></label>`, t('set.restoreHint'))}
    </div>
    ${as ? `${head(t('set.autostartTitle'))}
    <div class="set-list">
      ${ui.set(t('set.autostart'), ui.toggle(!!as.enabled, t('set.autostart'), 'data-autostart'), t(as.user ? 'set.autostartHintUser' : 'set.autostartHint'))}
    </div>
    <p class="set-note warn" data-autostart-note${as.helper === 'enabled' ? ' hidden' : ''}>${t('set.autostartHelper')} <code style="white-space:nowrap">${AUTOSTART_CMD(as.user)}</code></p>` : ''}`);
  $('[data-autostart]')?.addEventListener('change', async (e) => {
    const box = e.target, on = box.checked;
    box.disabled = true;
    const r = await post('/api/ui/autostart', { enabled: on }).catch(() => null);
    box.disabled = false;
    if (r?.status === 1 && r.data) {
      box.checked = !!r.data.enabled;
      $('[data-autostart-note]').hidden = r.data.helper === 'enabled';
      toast(t('common.saved'));
    } else { box.checked = !on; toast(t('set.autostartFailed'), 'warn'); }
  });
  $('[data-restore]').addEventListener('change', async (e) => {
    const f = e.target.files[0]; e.target.value = ''; if (!f) return;
    if (!confirm(t('set.restoreConfirm', { name: f.name }))) return;
    const fd = new FormData(); fd.append('backupFile', f);
    // the backend answers in plain text: 200 when restored, an error status with the reason otherwise
    try {
      const r = await fetch('/api/restore', { method: 'POST', body: fd, credentials: 'same-origin', cache: 'no-store' });
      const text = (await r.text()).trim();
      toast(r.ok ? t('set.restored') : `${t('set.restoreFailed')} ${text}`, r.ok ? 'ok' : 'warn');
    } catch (err) { toast(err.message, 'error'); }
  });
}

/* ---------- Unterstützte Geräte ---------- */
async function devicesPage() {
  const list = await get('/api/getSupportedDevices').then((r) => r.data || []).catch(() => []);
  list.sort((a, b) => a.Name.localeCompare(b.Name));
  const state = new Map(list.map((d) => [d.ProductId, !!d.Enabled]));
  const pid = (n) => n.toString(16).toUpperCase().padStart(4, '0');
  const count = () => t('set.devCount', { on: [...state.values()].filter(Boolean).length, n: list.length });
  // pages like the classic table: search, "per page", page buttons and "1–25 of 183"
  let q = '', pg = 0, size = devPageSize;
  page('devices', `
    ${head(t('set.nav.devices'), saveBtn('data-dev-save'))}
    <div class="set-tools">
      <input class="set-in set-search" type="search" placeholder="${esc(t('set.devSearch'))}" aria-label="${esc(t('set.devSearch'))}" data-dev-q>
      <span class="set-count" data-dev-count>${count()}</span>
    </div>
    <div class="set-list set-compact" data-devs></div>
    <div class="set-pager" data-pager>
      <span class="set-range" data-range></span>
      <nav class="set-pages" data-pages aria-label="${esc(t('set.pages'))}"></nav>
      <label class="set-size"><span>${t('set.perPage')}</span>${ui.select([[10, '10'], [25, '25'], [50, '50'], [100, '100'], [0, t('set.all')]], size, t('set.perPage'), 'data-size')}</label>
    </div>
    <p class="set-note">${t('set.devHint')} ${t('set.restart')}</p>`);
  const box = $('[data-devs]'), btn = $('[data-dev-save]');
  const draw = () => {
    const shown = list.filter((d) => !q || `${d.Name} ${pid(d.ProductId)}`.toLowerCase().includes(q));
    const per = size || shown.length || 1, pages = Math.max(1, Math.ceil(shown.length / per));
    pg = Math.min(pg, pages - 1);
    const from = pg * per, rows = shown.slice(from, from + per);
    box.innerHTML = rows.length ? rows.map((d) => `<div class="set"><div class="lbl">${esc(d.Name)}<span class="pid">${pid(d.ProductId)}</span></div>
        <div class="ctl">${ui.toggle(state.get(d.ProductId), d.Name, `data-pid="${d.ProductId}"`)}</div></div>`).join('')
      : `<p class="set-note" data-dev-none>${t('set.devNone')}</p>`;
    $('[data-range]').textContent = shown.length ? t('set.range', { from: from + 1, to: from + rows.length, n: shown.length }) : '';
    // page buttons: first, last and the pages around the current one
    const nums = [...new Set([0, pg - 1, pg, pg + 1, pages - 1])].filter((n) => n >= 0 && n < pages).sort((a, b) => a - b);
    let last = -1;
    $('[data-pages]').innerHTML = pages < 2 ? '' : `<button type="button" class="set-pg" data-pg="${pg - 1}" ${pg ? '' : 'disabled'} aria-label="${esc(t('set.prev'))}">‹</button>`
      + nums.map((n) => { const gap = n - last > 1 ? '<span class="set-pg-gap">…</span>' : ''; last = n; return `${gap}<button type="button" class="set-pg" data-pg="${n}" ${n === pg ? 'aria-current="page"' : ''}>${n + 1}</button>`; }).join('')
      + `<button type="button" class="set-pg" data-pg="${pg + 1}" ${pg < pages - 1 ? '' : 'disabled'} aria-label="${esc(t('set.next'))}">›</button>`;
  };
  draw();
  const clean = dirtyTracker(box, btn);
  box.addEventListener('change', (e) => { const p = e.target.dataset.pid; if (p) { state.set(+p, e.target.checked); $('[data-dev-count]').textContent = count(); } });
  $('[data-dev-q]').addEventListener('input', (e) => { q = e.target.value.trim().toLowerCase(); pg = 0; draw(); });
  $('[data-pages]').addEventListener('click', (e) => { const b = e.target.closest('[data-pg]'); if (!b || b.disabled) return; pg = +b.dataset.pg; draw(); box.scrollIntoView({ block: 'nearest' }); });
  $('[data-size]').addEventListener('change', (e) => { size = devPageSize = +e.target.value; pg = 0; draw(); });
  btn.addEventListener('click', async () => {
    if (await act(post('/api/setSupportedDevices', { supportedDevices: Object.fromEntries(state) }))) clean();
  });
}

/* ---------- Über EverHub ---------- */
// where EverHub comes from and under which licence it is given; versions come from the build (/api/systemInfo: product, build)
const UPSTREAM_URL = 'https://github.com/jurkovic-nikola/OpenLinkHub';
const LICENCE_URL = 'https://www.gnu.org/licenses/gpl-3.0.html';
const extLink = (href, text) => `<a href="${href}" target="_blank" rel="noopener noreferrer">${esc(text)}</a>`;
function aboutPage() {
  const p = store.info?.product || {}, b = store.info?.build || {};
  // a build that was not given a version (development) reports upstream's "0.0.0"
  const version = p.version && p.version !== '0.0.0' ? p.version : t('about.devBuild');
  const rev = (p.revision || b.revision || '').slice(0, 7), modified = p.revision ? p.modified : b.modified;
  const build = rev ? `${rev}${modified ? ' +' : ''}` : '';
  page('about', `
    <div class="about-logo"><img class="mark" src="/static/ui/img/everhub-mark.svg" alt="EverHub"><img class="word" src="/static/ui/img/everhub-wordmark.svg" alt=""></div>
    <div class="set-list about">
      ${ui.set(t('about.version'), `<span class="ro">${esc(version)}</span>`)}
      ${build ? ui.set(t('about.build'), `<span class="ro">${esc(build)}</span>`) : ''}
    </div>
    ${head(t('about.basedOn'))}
    <div class="set-list about">
      ${ui.set(t('about.project'), `<span class="ro">${extLink(UPSTREAM_URL, 'github.com/jurkovic-nikola/OpenLinkHub')}</span>`, esc(t('about.author', { name: 'Nikola Jurković' })))}
      ${ui.set(t('about.upstream'), `<span class="ro">${esc(p.upstream || '–')}</span>`)}
    </div>
    ${head(t('about.licence'))}
    <div class="set-list about">
      ${ui.set(esc(t('about.licenceName')), `<span class="ro">${extLink(LICENCE_URL, t('about.licenceLink'))}</span>`, 'GPL-3.0-or-later')}
    </div>
    <p class="set-note about">${esc(t('about.licenceText'))}</p>
    ${head(t('about.changesTitle'))}
    <p class="set-note about">${esc(t('about.changes'))}</p>
    ${head(t('about.noticeTitle'))}
    <p class="set-note about">${esc(t('about.notOfficial'))}</p>`);
}
