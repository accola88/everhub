// Application profiles (#/apps/<applicationId>, #/apps/new): when a program starts (or a key toggles a manual one),
// devices switch to their "start" user profile and back to their "end" profile afterwards.
// Backend (fork, src/appmonitor): GET /api/application/profiles, /applications; POST /api/application/profiles/new|save,
// DELETE /api/application/profiles/delete. Automatic switching needs "appMonitor" in config.json (read at start).
import { $, $$, esc, ui, mount, act, toast } from '../core.js';
import { t } from '../i18n.js';
import { get, post, del } from '../api.js';
import { store, rerenderNav, go } from '../app.js';

let catalog = null;    // all known applications (database/applications)
let monitor = null;    // appMonitor from /api/ui/settings
const INFO = '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.3" aria-hidden="true"><circle cx="8" cy="8" r="6.3"/><path d="M8 7.2v4M8 4.9v.1" stroke-linecap="round"/></svg>';

export async function loadApps() {
  store.apps = await get('/api/application/profiles').then((r) => (r.status === 1 && r.data && !Array.isArray(r.data) ? r.data : {})).catch(() => ({}));
  return store.apps;
}
export const appList = () => Object.values(store.apps || {}).sort((a, b) => a.applicationName.localeCompare(b.applicationName));
const loadCatalog = async () => (catalog ||= await get('/api/application/applications').then((r) => (Array.isArray(r.data) ? r.data : [])).catch(() => []));
const loadMonitor = async () => (monitor ??= await get('/api/ui/settings').then((r) => !!r.data?.appMonitor).catch(() => false));

// devices that have user profiles to switch between
const switchable = () => store.devices.filter((d) => !d.hidden && (d.methods || []).includes('ChangeDeviceProfile') && Object.keys(store.data[d.serial]?.userProfiles || {}).length);
const profilesOf = (serial) => Object.keys(store.data[serial]?.userProfiles || {}).sort((a, b) => (a === 'default' ? -1 : b === 'default' ? 1 : a.localeCompare(b)));
// keys that toggle a manual application profile (key assignment type 23, the profile id in deviceId)
function usedBy(id) {
  const out = [];
  for (const d of store.devices) {
    const data = store.data[d.serial]; if (!data) continue;
    const p = data.DeviceProfile || {}, kb = p.Keyboards?.[p.Profile];
    const hit = (k) => k.actionType === 23 && (k.deviceId === id || k.DeviceId === id);
    for (const r of Object.values(kb?.row || {})) for (const k of Object.values(r.keys || {})) if (hit(k)) out.push(`${d.product} · ${k.keyName || '?'}`);
    for (const k of Object.values(data.KeyAssignment || {})) if (hit(k)) out.push(`${d.product} · ${k.name || '?'}`);
  }
  return out;
}

export async function render({ sub = [] } = {}) {
  await Promise.all([loadApps(), loadCatalog(), loadMonitor()]);
  const id = sub[0], list = appList();
  if (id === 'new' || (!id && !list.length)) return renderNew(list.length === 0);
  const a = store.apps[id];
  if (!a) return go(list.length ? `#/apps/${list[0].applicationId}` : '#/apps/new');
  renderApp(a);
}

/* ---------- add an application: search for a program, or the next free global profile ---------- */
function renderNew(first) {
  const taken = new Set(Object.keys(store.apps || {}));
  const free = (catalog || []).filter((a) => !taken.has(a.id));
  const programs = free.filter((a) => !a.manual).sort((a, b) => a.name.localeCompare(b.name));
  // global profiles: only the next free one is offered (Global Profile 1, 2 …)
  const nextGlobal = free.filter((a) => a.manual).sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }))[0];
  const create = async (id) => {
    if (!(await act(post('/api/application/profiles/new', { applicationId: id, enabled: true, manual: false, activeProfiles: {}, passiveProfiles: {} })))) return;
    await loadApps(); rerenderNav(); go(`#/apps/${id}`);
  };
  mount('apps-new', `
    <div class="dev-head"><h1>${t('nav.apps')}</h1></div>
    <section class="set-page">
      <h2 class="section-title">${t('app.programTitle')}</h2>
      <p class="set-note">${first ? t('app.intro') : t('app.programText')}</p>
      <div class="app-find">
        <input class="set-in app-q" type="search" placeholder="${esc(t('app.search'))}" aria-label="${esc(t('app.search'))}" autocomplete="off" spellcheck="false" data-q>
        <ul class="app-hits" data-hits role="listbox" hidden></ul>
        <p class="set-note" data-none hidden>${t('app.none')}</p>
      </div>
      <h2 class="section-title">${t('app.manualGroup')}</h2>
      <p class="set-note">${t('app.manualIntro')}</p>
      <div class="app-global">${nextGlobal ? `<button type="button" class="btn" data-global>${t('app.addGlobal', { name: esc(nextGlobal.name) })}</button>` : `<span class="set-note">${t('app.allTaken')}</span>`}</div>
    </section>`);
  const q = $('[data-q]'), hits = $('[data-hits]'), none = $('[data-none]');
  q.focus();
  // the search also knows the program files, but only the names are shown
  const find = () => {
    const s = q.value.trim().toLowerCase();
    const found = s ? programs.filter((a) => `${a.name} ${(a.executables || []).join(' ')}`.toLowerCase().includes(s)).slice(0, 8) : [];
    hits.innerHTML = found.map((a, i) => `<li><button type="button" class="app-hit" data-pick="${esc(a.id)}" role="option" aria-selected="${i === 0}">${esc(a.name)}</button></li>`).join('');
    hits.hidden = !found.length; none.hidden = !s || found.length > 0;
  };
  q.addEventListener('input', find);
  q.addEventListener('keydown', (e) => {
    const all = $$('.app-hit', hits); if (!all.length) return;
    let i = all.findIndex((b) => b.getAttribute('aria-selected') === 'true');
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); i = (i + (e.key === 'ArrowDown' ? 1 : all.length - 1)) % all.length; all.forEach((b, k) => b.setAttribute('aria-selected', String(k === i))); }
    if (e.key === 'Enter') { e.preventDefault(); create(all[Math.max(0, i)].dataset.pick); }
  });
  hits.addEventListener('click', (e) => { const b = e.target.closest('[data-pick]'); if (b) create(b.dataset.pick); });
  $('[data-global]')?.addEventListener('click', () => create(nextGlobal.id));
}

/* ---------- one application profile ---------- */
function renderApp(a) {
  const devs = switchable();
  const serials = [...new Set([...Object.keys(a.activeProfiles || {}), ...Object.keys(a.passiveProfiles || {})])]
    .filter((s) => devs.some((d) => d.serial === s) || store.data[s]);
  const missing = Object.keys({ ...a.activeProfiles, ...a.passiveProfiles }).filter((s) => !serials.includes(s));
  const free = devs.filter((d) => !serials.includes(d.serial));
  const used = usedBy(a.applicationId);
  const manual = !!a.manual;
  const lblA = t(manual ? 'app.on' : 'app.start'), lblB = t(manual ? 'app.off' : 'app.end');
  const sel = (s, v, attr, label) => ui.select([['', t('app.keep')], ...profilesOf(s).map((p) => [p, p])], v || '', label, attr);
  const devName = (s) => store.devices.find((d) => d.serial === s)?.product || s;

  mount(`app-${a.applicationId}`, `
    <div class="dev-head"><h1>${esc(a.applicationName)}</h1></div>
    <section class="set-page app-page">
      ${!manual && !monitor ? `<div class="cluster-note" role="status"><span>${t('app.monitorOff')}</span></div>` : ''}
      <div class="set-list">
        ${ui.set(t('app.enabled'), ui.toggle(!!a.enabled, t('app.enabled'), 'data-en'))}
        ${ui.set(t('app.manual'), ui.toggle(manual, t('app.manual'), 'data-man'), t('app.manualHint'))}
      </div>
      <h2 class="section-title">${t('app.devices')}</h2>
      ${serials.length ? `<div class="app-rows" data-rows>
        <div class="app-row head" aria-hidden="true"><span></span><span>${lblA}</span><span></span><span>${lblB}</span><span></span></div>
        ${serials.map((s) => `<div class="app-row" data-serial="${esc(s)}">
          <span class="app-dev">${esc(devName(s))}</span>
          ${sel(s, a.activeProfiles?.[s], 'data-act', `${devName(s)} – ${lblA}`)}
          <span class="app-arrow" aria-hidden="true">→</span>
          ${sel(s, a.passiveProfiles?.[s], 'data-pas', `${devName(s)} – ${lblB}`)}
          <button type="button" class="mc-x" data-rm aria-label="${esc(t('app.removeDevice'))}" title="${esc(t('app.removeDevice'))}">×</button>
        </div>`).join('')}
      </div>` : `<p class="set-note">${t('app.noDevices')}</p>`}
      ${missing.length ? `<p class="set-note warn">${t('app.missing', { n: missing.length })}</p>` : ''}
      ${free.length ? `<div class="app-add">${ui.select([['', t('app.addDevice')], ...free.map((d) => [d.serial, d.product])], '', t('app.addDevice'), 'data-adddev')}</div>`
        : (!devs.length ? `<p class="set-note">${t('app.noProfiles')}</p>` : '')}
      <p class="set-note app-flow">${t(manual ? 'app.flowManual' : 'app.flow')}</p>
      ${manual ? `<p class="mc-hint">${INFO}<span>${used.length ? esc(t('app.keysList', { list: used.join(', ') })) : t('app.noKey')}</span></p>` : ''}
      <div class="app-foot"><button type="button" class="mc-del" data-delapp>${t('app.delete')}</button></div>
    </section>`);

  // every change saves the whole profile (POST /api/application/profiles/save)
  const save = async (patch = {}) => {
    const body = { applicationId: a.applicationId, applicationName: a.applicationName, enabled: !!a.enabled, manual: !!a.manual,
      activeProfiles: { ...(a.activeProfiles || {}) }, passiveProfiles: { ...(a.passiveProfiles || {}) }, ...patch };
    const ok = await act(post('/api/application/profiles/save', body), t('common.saved'));
    await loadApps(); rerenderNav();
    renderApp(store.apps[a.applicationId] || a);
    return ok;
  };
  $('[data-en]').addEventListener('change', (e) => save({ enabled: e.target.checked }));
  $('[data-man]').addEventListener('change', (e) => save({ manual: e.target.checked }));
  $('[data-rows]')?.addEventListener('change', (e) => {
    const s = e.target.closest('[data-serial]')?.dataset.serial; if (!s) return;
    const act_ = { ...(a.activeProfiles || {}) }, pas = { ...(a.passiveProfiles || {}) };
    const target = e.target.matches('[data-act]') ? act_ : pas;
    if (e.target.value) target[s] = e.target.value; else delete target[s];
    save({ activeProfiles: act_, passiveProfiles: pas });
  });
  $('[data-rows]')?.addEventListener('click', (e) => {
    if (!e.target.closest('[data-rm]')) return;
    const s = e.target.closest('[data-serial]').dataset.serial;
    const act_ = { ...(a.activeProfiles || {}) }, pas = { ...(a.passiveProfiles || {}) };
    delete act_[s]; delete pas[s];
    save({ activeProfiles: act_, passiveProfiles: pas });
  });
  // a new device row: shown at once, saved as soon as one of its profiles is chosen
  $('[data-adddev]')?.addEventListener('change', (e) => {
    const s = e.target.value; if (!s) return;
    const copy = { ...a, activeProfiles: { ...(a.activeProfiles || {}) }, passiveProfiles: { ...(a.passiveProfiles || {}) } };
    // the row needs a value to exist: start with the device's current profile as the end profile
    const cur = Object.entries(store.data[s]?.userProfiles || {}).find(([, p]) => p.Active)?.[0] || profilesOf(s)[0];
    copy.passiveProfiles[s] = cur;
    save({ activeProfiles: copy.activeProfiles, passiveProfiles: copy.passiveProfiles }).then(() => toast(t('app.pickStart'), 'ok'));
  });
  $('[data-delapp]').addEventListener('click', async () => {
    if (!confirm(t('app.deleteConfirm', { name: a.applicationName }))) return;
    if (await act(del('/api/application/profiles/delete', { applicationId: a.applicationId }))) { await loadApps(); rerenderNav(); go('#/apps'); }
  });
}
