/* OpenLinkHub preview – core: data, navigation, shared building blocks.
   Everything here is sample data; the real UI reads /api/devices + capability endpoint. */

const $ = (s, r = document) => r.querySelector(s);
const $$ = (s, r = document) => [...r.querySelectorAll(s)];
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const heat = (t) => (t <= 0 ? 'var(--muted)' : t < 40 ? 'var(--cool)' : t < 60 ? 'var(--warm)' : 'var(--hot)');

/* Icons ---------------------------------------------------------------- */
const I = (d) => `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
const ICON = {
  overview: I('<rect x="3.5" y="3.5" width="7" height="7" rx="1.5"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.5"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.5"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.5"/>'),
  keyboard: I('<rect x="2.5" y="6.5" width="19" height="11" rx="2"/><path d="M6 10h.01M9 10h.01M12 10h.01M15 10h.01M18 10h.01M7 14h10"/>'),
  mouse: I('<rect x="6.5" y="3" width="11" height="18" rx="5.5"/><path d="M12 6.5v3"/>'),
  headset: I('<path d="M4 14v-2a8 8 0 0 1 16 0v2"/><rect x="3" y="14" width="4" height="6" rx="1.5"/><rect x="17" y="14" width="4" height="6" rx="1.5"/>'),
  pad: I('<rect x="2.5" y="6" width="19" height="12" rx="2"/><path d="M6 9h4"/>'),
  gamepad: I('<path d="M7 8h10a4 4 0 0 1 4 4.5l-.6 3.5a2.5 2.5 0 0 1-4.3 1.2L14.5 15h-5l-1.6 2.2A2.5 2.5 0 0 1 3.6 16L3 12.5A4 4 0 0 1 7 8z"/><path d="M8 11v3M6.5 12.5h3M16 12h.01M18 13.5h.01"/>'),
  hub: I('<rect x="4" y="4" width="16" height="16" rx="2"/><circle cx="12" cy="12" r="4"/><path d="M12 8V4M12 20v-4M8 12H4M20 12h-4"/>'),
  ram: I('<path d="M3 8h18v8H3zM6 16v3M10 16v3M14 16v3M18 16v3M7 11h2M11 11h2M15 11h2"/>'),
  psu: I('<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="14" cy="12" r="4"/><path d="M6 9h2M6 12h2M6 15h2"/>'),
  lcd: I('<rect x="3" y="4" width="18" height="12" rx="1.5"/><path d="M9 20h6M12 16v4"/>'),
  macro: I('<path d="M5 6h14M5 12h9M5 18h6M17 15l3 3-3 3"/>'),
  cluster: I('<circle cx="8" cy="9" r="4"/><circle cx="16" cy="9" r="4"/><circle cx="12" cy="15.5" r="4"/>'),
  rgb: I('<path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.5-.8 1.5-1.5 0-1.2-1-1.5-1-2.5s.7-1.5 1.7-1.5H17a4 4 0 0 0 4-4c0-4.4-4-8.5-9-8.5z"/><circle cx="7.5" cy="11" r="1"/><circle cx="10" cy="7" r="1"/><circle cx="15" cy="7.5" r="1"/>'),
  profile: I('<path d="M3 17l5-5 4 3 7-8"/><path d="M3 21h18"/>'),
  settings: I('<circle cx="12" cy="12" r="3"/><path d="M12 2.5v2.2M12 19.3v2.2M4.6 4.6l1.6 1.6M17.8 17.8l1.6 1.6M2.5 12h2.2M19.3 12h2.2M4.6 19.4l1.6-1.6M17.8 6.2l1.6-1.6"/>'),
  github: I('<path d="M9 19c-4 1.4-4-2-6-2.5M15 21v-3.5c0-1 .1-1.4-.5-2 2.8-.3 5.5-1.4 5.5-6a4.6 4.6 0 0 0-1.3-3.2 4.3 4.3 0 0 0-.1-3.2s-1-.3-3.4 1.3a11.6 11.6 0 0 0-6 0C6.8 2.8 5.8 3.1 5.8 3.1a4.3 4.3 0 0 0-.1 3.2A4.6 4.6 0 0 0 4.4 9.5c0 4.6 2.7 5.7 5.5 6-.6.6-.6 1.2-.5 2V21"/>')
};
const CHEV = '<svg class="chev" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1.4" aria-hidden="true"><path d="M3.5 2l3 3-3 3"/></svg>';
const BATT = (p) => `<span class="batt"><svg width="16" height="9" viewBox="0 0 18 10" aria-hidden="true"><rect x=".6" y=".6" width="14.8" height="8.8" rx="2" fill="none" stroke="currentColor" stroke-width="1.2"/><rect x="2.2" y="2.2" width="${(p / 100) * 11.6}" height="5.6" rx="1" fill="${p < 20 ? 'var(--hot)' : 'var(--ok)'}"/><rect x="16" y="3.4" width="1.5" height="3.2" rx=".75" fill="currentColor"/></svg>${p} %</span>`;

/* Sample data ---------------------------------------------------------- */
const RGB_MODES = ['Statisch', 'Regenbogen', 'Farbwelle', 'Farbwechsel', 'Pulsieren', 'Kreis', 'Spinner', 'Wasserfarben', 'CPU-Temperatur', 'GPU-Temperatur', 'Aus'];
const SPEED_PROFILES = ['Leise', 'Normal', 'Leistung', 'Pumpe Standard'];

const fans = [
  ...[[1043,25.7],[868,26.0],[869,25.7],[1045,25.0],[1044,26.3],[870,25.1],[1041,27.0],[868,28.6]].map(([rpm, temp], i) => ({ name: `QX RGB ${i + 1}`, model: 'LINK QX RGB', rpm, temp, profile: i % 3 === 0 ? 'Normal' : 'Leise', rgb: 'Regenbogen', color: '#34d3e6', leds: 34 })),
  { name: 'H170i LCD', model: 'LINK H170i LCD', rpm: 2357, temp: 32.2, profile: 'Pumpe Standard', pump: true, liquid: true, rgb: 'Statisch', color: '#4f66e8', leds: 24 },
  ...[[864,28.2],[869,27.2],[867,26.8]].map(([rpm, temp], i) => ({ name: `QX RGB ${i + 9}`, model: 'LINK QX RGB', rpm, temp, profile: 'Leise', rgb: 'Regenbogen', color: '#34d3e6', leds: 34 }))
];

const state = {
  view: { kind: 'overview' },
  expanded: null,
  profiles: { k100: ['default', 'Work', 'Gaming'], mouse: ['default'], headset: ['default', 'Musik'], pad: ['default'], scuf: ['default'], hub: ['default', 'Leise Nacht'], ram: ['default'], psu: [] },
  activeProfile: { k100: 'Work', mouse: 'default', headset: 'default', pad: 'default', scuf: 'default', hub: 'default', ram: 'default' },
  dpi: [
    { name: 'Stufe 1', color: '#ff2a2a', value: 1600, on: true },
    { name: 'Stufe 2', color: '#2f4bff', value: 2400, on: true },
    { name: 'Stufe 3', color: '#2ed846', value: 4800, on: true },
    { name: 'Stufe 4', color: '#ffffff', value: 1600, on: false },
    { name: 'Stufe 5', color: '#ffffff', value: 240, on: false }
  ],
  dpiSel: 1,
  fanSel: 8,
  curves: {
    'Leise':          [[20,20],[40,25],[55,40],[65,60],[75,80],[85,100]],
    'Normal':         [[20,30],[40,40],[55,55],[65,70],[75,90],[85,100]],
    'Leistung':       [[20,50],[40,60],[55,75],[65,90],[75,100],[85,100]],
    'Pumpe Standard': [[20,60],[40,70],[55,80],[65,90],[75,100],[85,100]]
  }
};

/* Device catalogue: category + sections. In the real UI the sections come from the
   capability endpoint, so a K55 automatically gets fewer sections than a K100. */
const DEVICES = [
  { id: 'k100', name: 'K100', icon: 'keyboard', fw: '1.15.61', sections: [
    { id: 'light', label: 'Beleuchtung', value: () => kbState.rgb },
    { id: 'keys', label: 'Tastenbelegung' },
    { id: 'dial', label: 'Drehregler', value: () => kbState.dial },
    { id: 'perf', label: 'Leistung' },
    { id: 'device', label: 'Gerät' } ] },
  { id: 'mouse', name: 'M75 Wireless', icon: 'mouse', fw: '2.4.61', battery: 82, sections: [
    { id: 'dpi', label: 'DPI', value: () => `${state.dpi[state.dpiSel].value}` },
    { id: 'buttons', label: 'Tastenbelegung' },
    { id: 'light', label: 'Beleuchtung', value: () => 'Statisch' },
    { id: 'perf', label: 'Leistung' },
    { id: 'device', label: 'Gerät' } ] },
  { id: 'headset', name: 'Virtuoso RGB Wireless XT', icon: 'headset', fw: '5.2.11', battery: 64, sections: [
    { id: 'eq', label: 'Equalizer' },
    { id: 'audio', label: 'Audio' },
    { id: 'light', label: 'Beleuchtung', value: () => 'Statisch' },
    { id: 'device', label: 'Gerät' } ] },
  { id: 'pad', name: 'MM700', icon: 'pad', fw: '1.4.2', sections: [
    { id: 'light', label: 'Beleuchtung', value: () => 'Statisch' },
    { id: 'device', label: 'Gerät' } ] },
  { id: 'scuf', name: 'Envision Pro', icon: 'gamepad', fw: '3.1.4', battery: 91, sections: [
    { id: 'sticks', label: 'Sticks & Trigger' },
    { id: 'vibration', label: 'Vibration' },
    { id: 'buttons', label: 'Tastenbelegung' },
    { id: 'light', label: 'Beleuchtung', value: () => 'Statisch' },
    { id: 'device', label: 'Gerät' } ] },
  { id: 'hub', name: 'iCUE LINK System Hub', icon: 'hub', fw: '2.6.201', sections: [
    { id: 'fans', label: 'Lüfter & Pumpe', value: () => `${fans.length}` },
    { id: 'light', label: 'Beleuchtung', value: () => (new Set(fans.map((f) => f.rgb)).size === 1 ? fans[0].rgb : 'Gemischt') },
    { id: 'lcd', label: 'LCD', value: () => lcdState.modeLabel() },
    { id: 'device', label: 'Gerät' } ] },
  { id: 'ram', name: 'Memory', icon: 'ram', sections: [
    { id: 'light', label: 'Beleuchtung', value: () => ramEffect },
    { id: 'modules', label: 'Module' },
    { id: 'device', label: 'Gerät' } ] },
  { id: 'psu', name: 'HX1500i', icon: 'psu', fw: '1.0.4', sections: [
    { id: 'power', label: 'Leistung & Schienen' },
    { id: 'fan', label: 'Lüfter', value: () => 'Leise' } ] }
];
const TOOLS = [['lcd', 'LCD'], ['macro', 'Makros'], ['cluster', 'RGB-Cluster'], ['rgb', 'RGB-Editor'], ['profile', 'Profile'], ['settings', 'Einstellungen'], ['github', 'GitHub']];
const dev = (id) => DEVICES.find((d) => d.id === id);

/* Navigation ----------------------------------------------------------- */
function renderNav() {
  const v = state.view;
  $('#nav').innerHTML = `
    <button class="item" data-go="overview" ${v.kind === 'overview' ? 'aria-current="page"' : ''}>${ICON.overview}<span class="name">Übersicht</span></button>
    ${DEVICES.map((d) => {
      const open = state.expanded === d.id;
      return `
      <button class="item ${open ? 'open' : ''}" data-dev="${d.id}" aria-expanded="${open}">${ICON[d.icon]}<span class="name">${esc(d.name)}</span>${d.battery ? `<span class="batt-mini">${d.battery} %</span>` : ''}${CHEV}</button>
      <div class="sub ${open ? 'open' : ''}"><div><div class="sub-list">
        ${d.sections.map((s) => `<button class="sub-item" data-dev="${d.id}" data-sec="${s.id}" tabindex="${open ? 0 : -1}"
           ${v.kind === 'device' && v.dev === d.id && v.sec === s.id ? 'aria-current="page"' : ''}>
           <span>${s.label}</span>${s.value ? `<span class="val">${esc(s.value())}</span>` : ''}</button>`).join('')}
      </div></div></div>`;
    }).join('')}
    <div class="nav-sep"></div>
    ${TOOLS.map(([icon, label]) => `<button class="item" data-tool="${label}" ${v.kind === 'tool' && v.label === label ? 'aria-current="page"' : ''}>${ICON[icon]}<span class="name">${label}</span></button>`).join('')}`;
}

$('#nav').addEventListener('click', (e) => {
  const b = e.target.closest('button'); if (!b) return;
  if (b.dataset.go) state.view = { kind: 'overview' };
  else if (b.dataset.sec) state.view = { kind: 'device', dev: b.dataset.dev, sec: b.dataset.sec };
  else if (b.dataset.dev) {
    const d = dev(b.dataset.dev);
    if (state.expanded === d.id && state.view.dev === d.id) { state.expanded = null; renderNav(); return; }
    state.view = { kind: 'device', dev: d.id, sec: d.sections[0].id };
  } else if (b.dataset.tool) state.view = { kind: 'tool', label: b.dataset.tool };
  go();
});

function go(view) {
  if (view) state.view = view;
  if (state.view.dev) state.expanded = state.view.dev;
  render();
}

/* Page mounting -------------------------------------------------------- */
let lastKey = '';
function mount(key, html, cls = '') {
  const fresh = key !== lastKey; lastKey = key;
  $('#main').innerHTML = `<div class="page ${cls}"${fresh ? '' : ' style="animation:none"'}>${html}</div>`;
  bindCommon();
}

/* Header with profile menu --------------------------------------------- */
function head(d, extraMeta = '') {
  const profiles = state.profiles[d.id] || [];
  const active = state.activeProfile[d.id];
  const meta = [d.battery ? BATT(d.battery) : '', extraMeta, d.fw ? `<span>Firmware ${d.fw}</span>` : ''].join('');
  const menu = profiles.length ? `
    <div class="pmenu">
      <button data-pmenu aria-haspopup="menu" aria-expanded="false">Profil <b>${esc(active)}</b>
        <svg width="9" height="5" viewBox="0 0 9 5" aria-hidden="true"><path d="M.5.5l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.2"/></svg></button>
      <div class="menu" role="menu" hidden>
        <div class="m-label">Profil wechseln</div>
        ${profiles.map((p) => `<button role="menuitem" data-prof="${esc(p)}" class="${p === active ? 'active' : ''}">${esc(p)}</button>`).join('')}
        <hr>
        <button role="menuitem" data-prof-act="save">Speichern unter…</button>
        <button role="menuitem" class="danger" data-prof-act="delete" ${active === 'default' ? 'disabled style="opacity:.4"' : ''}>„${esc(active)}“ löschen</button>
      </div>
    </div>` : '';
  return `<div class="dev-head"><h1>${esc(d.name)}</h1><div class="meta">${meta}${menu}</div></div>`;
}

function bindCommon() {
  const pm = $('[data-pmenu]');
  if (pm) {
    const menu = pm.nextElementSibling;
    pm.addEventListener('click', (e) => { e.stopPropagation(); menu.hidden = !menu.hidden; pm.setAttribute('aria-expanded', !menu.hidden); });
    menu.addEventListener('click', (e) => {
      const b = e.target.closest('button'); if (!b) return;
      const d = state.view.dev;
      if (b.dataset.prof) { state.activeProfile[d] = b.dataset.prof; toast(`Profil „${b.dataset.prof}“ aktiviert`); render(); }
      else if (b.dataset.profAct === 'save') {
        const n = prompt('Name des neuen Profils (mind. 3 Zeichen)');
        if (n && n.trim().length >= 3) { state.profiles[d].push(n.trim()); state.activeProfile[d] = n.trim(); toast(`Profil „${n.trim()}“ gespeichert`); render(); }
      } else if (b.dataset.profAct === 'delete') {
        const a = state.activeProfile[d];
        state.profiles[d] = state.profiles[d].filter((p) => p !== a); state.activeProfile[d] = 'default'; toast(`Profil „${a}“ gelöscht`); render();
      }
    });
  }
  // live range fill + output
  $$('#main input[type=range]').forEach((r) => {
    const upd = () => {
      const p = ((r.value - r.min) / (r.max - r.min)) * 100; r.style.setProperty('--p', `${p}%`);
      const o = r.parentElement.querySelector('output'); if (o && !o.dataset.manual) o.textContent = r.value + (o.dataset.unit || '');
    };
    upd(); r.addEventListener('input', upd);
  });
  // color pickers: show colour
  $$('#main .cpick input').forEach((c) => {
    const upd = () => (c.parentElement.style.background = c.value);
    upd(); c.addEventListener('input', upd);
  });
  // segmented controls
  $$('#main .seg').forEach((s) => s.addEventListener('click', (e) => {
    const b = e.target.closest('button'); if (!b) return;
    $$('button', s).forEach((x) => x.setAttribute('aria-pressed', x === b));
    s.dispatchEvent(new CustomEvent('segchange', { detail: b.dataset.v }));
  }));
  // tabs
  $$('#main .tabs').forEach((t) => t.addEventListener('click', (e) => {
    const b = e.target.closest('button'); if (!b) return;
    $$('button', t).forEach((x) => x.setAttribute('aria-selected', x === b));
    const panels = t.parentElement.querySelectorAll(':scope > [data-panel]');
    panels.forEach((p) => (p.hidden = p.dataset.panel !== b.dataset.tab));
  }));
  // toggles & selects without own handler → toast for feedback
  $$('#main [data-fb]').forEach((el) => el.addEventListener('change', () => toast(el.dataset.fb)));
}
document.addEventListener('click', () => { const m = $('.pmenu .menu'); if (m) m.hidden = true; });

/* Building blocks ------------------------------------------------------ */
const ui = {
  toggle: (on, label, fb = 'Gespeichert') => `<label class="toggle"><input type="checkbox" ${on ? 'checked' : ''} aria-label="${esc(label)}" data-fb="${esc(fb)}"><span></span></label>`,
  select: (opts, cur, label, fb = 'Gespeichert', attrs = '') => `<select class="select" aria-label="${esc(label)}" data-fb="${esc(fb)}" ${attrs}>${opts.map((o) => { const [v, t] = Array.isArray(o) ? o : [o, o]; return `<option value="${esc(v)}" ${v === cur ? 'selected' : ''}>${esc(t)}</option>`; }).join('')}</select>`,
  slider: (min, max, val, label, unit = '', step = 1) => `<span class="slider-wrap"><input type="range" min="${min}" max="${max}" step="${step}" value="${val}" aria-label="${esc(label)}"><output data-unit="${unit}">${val}${unit}</output></span>`,
  color: (hex, label, cls = '') => `<span class="cpick ${cls}"><input type="color" value="${hex}" aria-label="${esc(label)}"></span>`,
  seg: (opts, cur, label) => `<span class="seg" role="group" aria-label="${esc(label)}">${opts.map((o) => { const [v, t] = Array.isArray(o) ? o : [o, o]; return `<button data-v="${esc(v)}" aria-pressed="${v === cur}">${esc(t)}</button>`; }).join('')}</span>`,
  set: (label, ctl, sub = '') => `<div class="set"><div class="lbl">${label}${sub ? `<small>${sub}</small>` : ''}</div><div class="ctl">${ctl}</div></div>`,
  side: (html) => `<aside class="side"><div class="card">${html}</div></aside>`,
  classicLink: () => `<p class="small" style="margin-top:2px">Fehlt etwas? <a data-classic>In klassischer Ansicht öffnen</a></p>`
};

function toast(text) {
  if (!text) return;
  $('.toast')?.remove();
  const t = document.createElement('div'); t.className = 'toast'; t.textContent = text; document.body.append(t);
  setTimeout(() => t.remove(), 2200);
}

/* Fan glyph shared by overview, hub, psu -------------------------------- */
function fanSvg(f, size = 22, stroke = 1.4, color) {
  const dur = Math.max(0.3, 2400 / f.rpm);
  const c = color || heat(f.temp);
  const blades = f.pump
    ? [0, 60, 120, 180, 240, 300].map((a) => `<path d="M0 -4 Q 6 -10 3 -15" transform="rotate(${a})"/>`).join('')
    : [0, 72, 144, 216, 288].map((a) => `<path d="M2 -3 C 9 -6 13 -12 9 -17 C 5 -16 0 -11 -1 -4 Z" transform="rotate(${a})"/>`).join('');
  return `<svg class="fan-glyph" width="${size}" height="${size}" viewBox="-20 -20 40 40" aria-hidden="true">
    <circle r="18.5" fill="none" stroke="rgba(255,255,255,.12)" stroke-width="${stroke}"/>
    <g class="rot" style="animation-duration:${dur}s" fill="none" stroke="${c}" stroke-width="${stroke}" stroke-linecap="round" stroke-linejoin="round">${blades}</g>
    <circle r="3" fill="none" stroke="${c}" stroke-width="${stroke}"/></svg>`;
}
