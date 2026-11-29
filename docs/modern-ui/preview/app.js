/* Route table: device + section → renderer. In the real UI the category template
   is chosen from the capability endpoint, not from a hard-coded id. */
const ROUTES = {
  'k100:light': renderKbLight, 'k100:keys': renderKbKeys, 'k100:dial': renderKbDial, 'k100:perf': renderKbPerf, 'k100:device': renderKbDevice,
  'mouse:dpi': renderMouseDpi, 'mouse:buttons': renderMouseButtons, 'mouse:light': renderMouseLight, 'mouse:perf': renderMousePerf, 'mouse:device': renderMouseDevice,
  'headset:eq': renderHeadsetEq, 'headset:audio': renderHeadsetAudio, 'headset:light': renderHeadsetLight, 'headset:device': renderHeadsetDevice,
  'pad:light': renderPadLight, 'pad:device': renderPadDevice,
  'scuf:sticks': renderScufSticks, 'scuf:vibration': renderScufVibration, 'scuf:buttons': renderScufButtons, 'scuf:light': renderScufLight, 'scuf:device': renderScufDevice,
  'hub:fans': renderHubFans, 'hub:light': renderHubLight, 'hub:lcd': () => renderLcdPage('hub'), 'hub:device': renderHubDevice,
  'ram:light': renderRamLight, 'ram:modules': renderRamModules, 'ram:device': renderRamDevice,
  'psu:power': renderPsuPower, 'psu:fan': renderPsuFan
};

function renderTool(label) {
  if (label === 'LCD') return renderLcdPage('tool');
  mount('tool-' + label, `<div class="dev-head"><h1>${esc(label)}</h1></div><p class="empty-note" style="grid-column:1/-1;padding:12px 0">In der Vorschau nicht ausgearbeitet.</p>`);
}

function render() {
  renderNav();
  const v = state.view;
  if (v.kind === 'overview') return renderOverview();
  if (v.kind === 'tool') return renderTool(v.label);
  (ROUTES[`${v.dev}:${v.sec}`] || (() => mount('x', '<p>–</p>')))();
}

document.addEventListener('click', (e) => { if (e.target.closest('[data-classic]')) { e.preventDefault(); toast('Öffnet die klassische Geräteseite'); } });
$('#font').addEventListener('change', (e) => document.documentElement.style.setProperty('--font', e.target.value));

// Live values (in place, no re-render)
setInterval(() => {
  if (document.hidden) return;
  fans.forEach((f) => { f.rpm += Math.round((Math.random() - .5) * 12); f.temp += (Math.random() - .5) * .15; });
  live.cpu = Math.max(35, Math.min(80, live.cpu + (Math.random() - .5) * 3)); live.gpu = Math.max(30, Math.min(75, live.gpu + (Math.random() - .5) * 2));
  live.liquid += (Math.random() - .5) * .1; live.cpuLoad = Math.max(2, Math.min(100, live.cpuLoad + (Math.random() - .5) * 10)); live.t++;
  $$('.fan-row').forEach((row) => {
    const f = fans[+row.dataset.i]; if (!f) return;
    row.querySelector('.rpm').firstChild.nodeValue = f.rpm; row.querySelector('.temp').firstChild.nodeValue = f.temp.toFixed(1);
  });
  $$('.tile[data-fan]').forEach((t) => { const f = fans[+t.dataset.fan], s = t.querySelectorAll('.t-vals > span'); s[0].firstChild.nodeValue = f.temp.toFixed(1); s[1].firstChild.nodeValue = f.rpm; });
  const pw = $('[data-live="psuw"]'); if (pw) { psu.watts = Math.round(400 + Math.random() * 30); pw.firstChild.nodeValue = psu.watts; }
}, 2000);

/* Persist every setting of the preview (colours, colour profiles, effects, LCD, DPI, profiles).
   Real UI: these live in the backend already (device profiles, rgb.json, LCD profiles,
   keyboard colour profiles) and are written through the existing API calls. */
const SETTINGS_KEY = 'olh-settings';
function snapshotSettings() {
  const lcd = { ...lcdState };
  delete lcd.modeLabel; delete lcd.ovEditing;
  if (lcd.imageIdx > 3) lcd.imageIdx = 0; // uploaded images live on the server in the real UI
  return {
    kb: { rgb: kbState.rgb, colors: kbState.colors, colorProfile: kbState.colorProfile, layout: kbState.layout, dial: kbState.dial },
    ram: { leds: ramLeds, effect: ramEffect, fill: ramFill },
    fans: fans.map((f) => ({ rgb: f.rgb, color: f.color, profile: f.profile, ledColors: f.ledColors })),
    zones: { mouse: mouseZones, headset: headsetZones, pad: padZones, scuf: scufZones, fx: zoneFx },
    fx: fxParams, lcd,
    dpi: { stages: state.dpi, sel: state.dpiSel },
    profiles: { list: state.profiles, active: state.activeProfile },
    eq: eqBands, curves: analog.map((a) => ({ ys: a.ys, dz: a.dz }))
  };
}
function saveSettings() { try { localStorage.setItem(SETTINGS_KEY, JSON.stringify(snapshotSettings())); } catch { /* storage unavailable */ } }
function loadSettings() {
  let s; try { s = JSON.parse(localStorage.getItem(SETTINGS_KEY)); } catch { return; }
  if (!s) return;
  const copyArr = (dst, src) => { if (Array.isArray(src) && src.length === dst.length) src.forEach((v, i) => Object.assign(dst[i], v)); };
  try {
    if (s.kb) { Object.assign(kbState, { rgb: s.kb.rgb, colors: s.kb.colors || {}, colorProfile: s.kb.colorProfile, dial: s.kb.dial }); if (KB_LAYOUTS[s.kb.layout]) applyLayout(s.kb.layout); }
    if (s.ram) { if (Array.isArray(s.ram.leds)) s.ram.leds.forEach((m, i) => ramLeds[i] && m.forEach((c, k) => (ramLeds[i][k] = c))); ramEffect = s.ram.effect || ramEffect; ramFill = s.ram.fill || ramFill; }
    copyArr(fans, s.fans);
    if (s.zones) { copyArr(mouseZones, s.zones.mouse); copyArr(headsetZones, s.zones.headset); copyArr(padZones, s.zones.pad); copyArr(scufZones, s.zones.scuf); Object.assign(zoneFx, s.zones.fx || {}); }
    if (s.fx) Object.assign(fxParams, s.fx);
    if (s.lcd) Object.assign(lcdState, s.lcd);
    if (s.dpi) { copyArr(state.dpi, s.dpi.stages); state.dpiSel = s.dpi.sel ?? state.dpiSel; }
    if (s.profiles) { Object.assign(state.profiles, s.profiles.list); Object.assign(state.activeProfile, s.profiles.active); }
    if (Array.isArray(s.eq) && s.eq.length === eqBands.length) s.eq.forEach((b, i) => (eqBands[i][1] = b[1]));
    if (Array.isArray(s.curves)) s.curves.forEach((c, i) => analog[i] && Object.assign(analog[i], c));
  } catch (e) { console.warn('settings not restored', e); }
}
loadSettings();
// save shortly after any user action (click, input, drag, keyboard)
let saveTimer = null;
const scheduleSave = () => { clearTimeout(saveTimer); saveTimer = setTimeout(saveSettings, 300); };
['change', 'input', 'click', 'pointerup', 'keyup', 'wheel'].forEach((ev) => document.addEventListener(ev, scheduleSave, { passive: true, capture: true }));

// deep link for testing: #hub:lcd or #tool:LCD
{
  const h = decodeURIComponent(location.hash.slice(1));
  if (h === 'perled') { hubUi.adv = true; hubUi.tab = 'led'; state.fanSel = 1; state.view = { kind: 'device', dev: 'hub', sec: 'light' }; state.expanded = 'hub'; } else if (h === 'persist2') { kbState.rgb = 'Kreis'; kbState.colors['Esc'] = '#ff00aa'; lcdState.mode = 'dots'; lcdState.zoom = 1.7; fans[2].rgb = 'Pulsieren'; ramEffect = 'Spinner'; saveSettings(); } else if (h === 'persist1') { fans[0].name = 'Front oben'; fanLayout.order = [1, 0, ...fanLayout.order.filter((x) => x > 1)]; saveFanLayout(); } else if (h === 'hubfx') { fans.forEach((f, i) => (f.rgb = i % 3 === 0 ? 'Spinner' : i % 3 === 1 ? 'Farbwelle' : 'Kreis')); state.fanSel = 0; state.view = { kind: 'device', dev: 'hub', sec: 'light' }; state.expanded = 'hub'; } else if (h === 'k100fx') { kbState.rgb = 'Farbwelle'; ramEffect = 'Regenbogen'; state.view = { kind: 'device', dev: 'k100', sec: 'light' }; state.expanded = 'k100'; } else if (h === 'ramfx') { ramEffect = 'Kreis'; state.view = { kind: 'device', dev: 'ram', sec: 'light' }; state.expanded = 'ram'; } else if (h === 'k100us') { applyLayout('US'); state.view = { kind: 'device', dev: 'k100', sec: 'light' }; state.expanded = 'k100'; } else if (h === 'lcdedit') {
    state.view = { kind: 'device', dev: 'hub', sec: 'lcd' }; state.expanded = 'hub';
    lcdState.mode = 'arc';
  } else if (h === 'arrange' || h === 'grouped') {
    fanLayout.groups = [{ id: 'g1', name: 'Front' }, { id: 'g2', name: 'Oben' }, { id: 'g3', name: 'Radiator' }]; gSeq = 3;
    [0, 1, 2].forEach((i) => (fanLayout.groupOf[i] = 'g1')); [3, 4, 5].forEach((i) => (fanLayout.groupOf[i] = 'g2')); [6, 7, 8, 9, 10, 11].forEach((i) => (fanLayout.groupOf[i] = 'g3'));
    arrange = h === 'arrange';
  } else if (h) { const [a, b] = h.split(':'); state.view = a === 'tool' ? { kind: 'tool', label: b } : { kind: 'device', dev: a, sec: b }; if (a !== 'tool') state.expanded = a; }
}
window.addEventListener('error', (e) => { document.title = 'ERR ' + e.message; console.error('PAGEERROR', e.message, e.filename, e.lineno); });

render();
