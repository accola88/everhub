// CORSAIR SABRE v3 PRO: "Gerät" page of the mouse and the page of its wireless receiver, plus the building blocks the
// regular mouse pages (mouse.js, mouse-studio.js) use for what is special about this mouse: DPI stage switches and
// colours, the performance settings, button assignments with text / macro "only while held". Everything is shown only
// when the device reports it (fields null or absent: hidden). Requests: POST /api/ui/sabre/setting and
// /api/ui/sabre/assignment (src/server/modernui_sabre.go).
import { $, $$, esc, ui, mount, act, battText } from '../core.js';
import { t, tName } from '../i18n.js';
import { post } from '../api.js';
import { store, refreshDevice, rerenderNav } from '../app.js';
import { head, deviceSymbol } from './device.js';

export const isSabre = (dev, d) => (d?.Template || dev.template) === 'sabrev3pro.html';

const has = (dev, m) => (dev.methods || []).includes(m);
const known = (v) => v !== null && v !== undefined;
const sorted = (map) => Object.entries(map || {}).sort((a, b) => a[0] - b[0]);
const range = (d, key, min, max, step = 1) => ({ min, max, step, ...(d.SettingRanges?.[key] ? { min: d.SettingRanges[key].Min, max: d.SettingRanges[key].Max, step: d.SettingRanges[key].Step } : {}) });

// one device setting (the answer's message is shown by act)
export const sabreSetting = (dev, key, value, okText) => act(post('/api/ui/sabre/setting', { deviceId: dev.serial, key, value }), okText);
// one button assignment ({ default: true } = native function)
export const sabreAssign = (dev, keyIndex, assignment, okText) => act(post('/api/ui/sabre/assignment', { deviceId: dev.serial, keyIndex, assignment }), okText);

/* ---------------------------------------------------------- DPI stages ---------------------------------------------------------- */
// the mouse takes five stages and the sniper stage, each one on or off; a switched-off stage is not in DeviceProfile.Profiles
export const hasStageSwitches = (dev, d) => has(dev, 'SetDPIStageEnabled') && Array.isArray(d.DPI);
export const sabreStageColor = (dev, d) => has(dev, 'SetDPIColor') && !!d.Settings?.DPIColors && Object.keys(d.Settings.DPIColors).length > 0;
export const canResetDpi = (dev) => has(dev, 'ResetDPIDefaults');

// all six stages as [key, stage]: stage = { name, Value, Sniper, off, Color: {red, green, blue} | undefined, pure }
export function sabreStages(dev, d) {
  const on = d.DeviceProfile?.Profiles || {}, colors = d.Settings?.DPIColors || {}, pure = d.Settings?.PureVector?.Stages || [];
  return [0, 1, 2, 3, 4, 5].map((i) => {
    const k = String(i), cur = on[k], c = colors[k];
    // the sniper stage is always in the profile; whether it is on is DPISniperEnabled
    const off = i === 5 ? d.DPISniperEnabled === false : !cur;
    const s = { name: i === 5 ? 'Sniper' : `Stage ${i + 1}`, Value: +d.DPI[i] || 0, Sniper: i === 5, ...cur, off };
    if (c && sabreStageColor(dev, d)) s.Color = { red: c.Red, green: c.Green, blue: c.Blue };
    s.pure = i < 5 && pure.includes(i);
    return [k, s];
  });
}

export const stageSwitch = (k, s) => ui.toggle(!s.off, t('sb.stageOn'), `data-sb-on="${k}"`);
export const calibratedBadge = (s) => (s.pure ? `<em class="sb-cal" title="${esc(t('sb.calibratedHint'))}">${t('sb.calibrated')}</em>` : '');

// the reset button (the explanation sits next to it); bindStages asks with confirm() first, like the other destructive buttons
export const resetBlock = () => `<button type="button" class="btn small" data-sb-dpireset>${t('sb.dpiReset')}</button>`;

// switches, colours and the reset of the DPI pages; again() redraws the page after the device was read again,
// onReset runs when the reset went through (drops values the page had drafted)
export function bindStages(dev, again, onReset) {
  const redo = async () => { await refreshDevice(dev.serial); rerenderNav(); again(); };
  $$('[data-sb-on]').forEach((x) => x.addEventListener('change', async () => {
    await sabreSetting(dev, 'dpiStageEnabled', { stage: +x.dataset.sbOn, enabled: x.checked });
    await redo();
  }));
  $$('[data-sb-col]').forEach((x) => x.addEventListener('change', async () => {
    const h = x.value;
    await sabreSetting(dev, 'dpiColor', { stage: +x.dataset.sbCol, red: parseInt(h.slice(1, 3), 16), green: parseInt(h.slice(3, 5), 16), blue: parseInt(h.slice(5, 7), 16) });
    await redo();
  }));
  $('[data-sb-dpireset]')?.addEventListener('click', async () => {
    if (!confirm(t('sb.dpiResetConfirm'))) return;
    if (await sabreSetting(dev, 'dpiReset', undefined, t('sb.dpiResetDone'))) onReset?.();
    await redo();
  });
}

/* ---------------------------------------------------------- performance ---------------------------------------------------------- */
// rows of the mouse's performance page: lift-off height, angle snapping (+ angle), surface preset, motion sync, ripple control
export function sabrePerfRows(dev, d) {
  const S = d.Settings;
  if (!S) return [];
  const rows = [], a = range(d, 'angleSnappingAngle', 0, 90);
  const sel = (label, map, cur, attr, prefix, hint = '') => rows.push(ui.set(label, ui.select(sorted(map).map(([k, v]) => [k, tName(prefix, v)]), String(cur), label, attr), hint));
  const tog = (label, on, attr, hint = '') => rows.push(ui.set(label, ui.toggle(!!on, label, attr), hint));
  if (known(S.LiftHeight) && d.LiftHeights && has(dev, 'SetLiftHeight')) sel(t('mouse.lift'), d.LiftHeights, S.LiftHeight, 'data-sb-lift', 'lift', t('mouse.liftHint'));
  if (known(S.AngleSnapping) && has(dev, 'SetAngleSnapping')) {
    tog(t('mouse.angle'), S.AngleSnapping, 'data-sb-anglesnap', t('mouse.angleHint'));
    if (S.AngleSnapping && known(S.AngleSnappingAngle) && has(dev, 'SetAngleSnappingAngle')) {
      rows.push(ui.set(t('sb.angle'), ui.slider(a.min, a.max, S.AngleSnappingAngle, t('sb.angle'), ' °', a.step, 'data-sb-angle')));
    }
  }
  if (known(S.SurfacePreset) && d.SurfacePresets && has(dev, 'SetSurfacePreset')) sel(t('mouse.surface'), d.SurfacePresets, S.SurfacePreset, 'data-sb-surface', 'surface', t('mouse.surfaceHint'));
  if (known(S.MotionSync) && has(dev, 'SetMotionSync')) tog(t('mouse.motionSync'), S.MotionSync, 'data-sb-motion', t('mouse.motionSyncHint'));
  if (known(S.RippleControl) && has(dev, 'SetRippleControl')) tog(t('mouse.ripple'), S.RippleControl, 'data-sb-ripple', t('mouse.rippleHint'));
  return rows;
}

// every change is one write to the mouse: sliders send when released; the page is read again so a refused value jumps back
export function bindSabrePerf(dev, again) {
  const send = (key, conv) => (e) => (async () => {
    await sabreSetting(dev, key, conv(e.target));
    await refreshDevice(dev.serial);
    again();
  })();
  const num = (el) => +el.value, on = (el) => el.checked;
  const wire = (attr, key, conv) => $(`[${attr}]`)?.addEventListener('change', send(key, conv));
  wire('data-sb-lift', 'liftHeight', num);
  wire('data-sb-anglesnap', 'angleSnapping', on);
  wire('data-sb-angle', 'angleSnappingAngle', num);
  wire('data-sb-surface', 'surfacePreset', num);
  wire('data-sb-motion', 'motionSync', on);
  wire('data-sb-ripple', 'rippleControl', on);
}

/* ------------------------------------------------------ button assignments ------------------------------------------------------ */
export const hasButtonAssign = (dev) => has(dev, 'AssignButton');
export const TEXT_MAX = 900;
const valueTypes = [1, 3, 9, 10];
// characters the mouse can type: printable ASCII and line breaks
export const textBad = (s) => [...new Set([...String(s).replace(/\r/g, '')].filter((c) => !(c === '\n' || (c >= ' ' && c <= '~'))))];
// short form of a stored text for the lists: first line, shortened
export const textSnippet = (s, n = 22) => {
  const one = String(s || '').replace(/\r/g, '').split('\n')[0];
  return `"${one.length > n ? `${one.slice(0, n - 1)}…` : one}"`;
};
export const sabreText = (k) => (k.actionType === 25 ? k.deviceId || '' : '');

// the text field of the "Text" assignment: count, hint, offending characters; wired by bindText
export const textField = (max, text = '') => `<div class="sb-text-box">
    <textarea class="set-in sb-text" rows="6" maxlength="${max}" spellcheck="false" placeholder="${esc(t('sb.textPlaceholder'))}" aria-label="${esc(t('sb.text'))}" data-sb-text>${esc(text)}</textarea>
    <div class="sb-text-meta"><span class="hint" data-sb-count></span><span class="hint sb-bad" data-sb-bad hidden></span></div>
    <p class="set-note sb-text-hint">${t('sb.textHint')}</p></div>`;
// returns { value(), ok() }; onChange runs after every edit
export function bindText(max, onChange) {
  const ta = $('[data-sb-text]');
  if (!ta) return null;
  const upd = () => {
    const bad = textBad(ta.value);
    $('[data-sb-count]').textContent = `${ta.value.length} / ${max}`;
    const b = $('[data-sb-bad]');
    b.hidden = !bad.length;
    b.textContent = bad.length ? t('sb.textBad', { chars: bad.join(' ') }) : '';
    ta.classList.toggle('bad', bad.length > 0);
  };
  ta.addEventListener('input', () => { upd(); onChange?.(); });
  upd();
  return { value: () => ta.value.replace(/\r/g, ''), ok: () => ta.value.length > 0 && !textBad(ta.value).length };
}

// the request body of an assignment: type (0 = back to the native function), value for keys / media / mouse / macro,
// macro "only while held", text
export function assignmentOf(type, value, { hold = false, text = '' } = {}) {
  if (!type) return { default: true };
  const a = { default: false, actionType: type, actionCommand: valueTypes.includes(type) ? +value || 0 : 0 };
  if (type === 10) a.actionHold = !!hold;
  if (type === 25) a.text = text;
  return a;
}

export const holdSwitch = (on) => `<label class="ka-opt sb-hold">${ui.toggle(!!on, t('sb.macroHold'), 'data-sb-hold')}<span>${t('sb.macroHold')}</span><small class="hint">${t('sb.macroHoldHint')}</small></label>`;

/* ---------------------------------------------------------- device page ---------------------------------------------------------- */
const row = (label, ctl, sub = '') => ui.set(esc(label), ctl, sub ? esc(sub) : '');
const ro = (v) => `<span class="ro">${esc(v)}</span>`;
const page = (dev, key, title, rows, settings, hint) => mount(key, `
    ${head(dev, '', { profile: false })}
    ${deviceSymbol(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${esc(title)}</h2>
      <div class="set-list">${rows.filter(Boolean).join('')}</div>
      ${settings.length ? `<h2 class="section-title">${t('nav.settings')}</h2><div class="set-list">${settings.join('')}</div>` : ''}
      <p class="hint" style="padding:16px 14px 0">${esc(hint)}</p>
    </section>
    <style>.set .ro.sb-on { color: var(--ok); }</style>`);

// sleep (wireless only) and brightness of the mouse
function deviceSettings(dev, d) {
  const S = d.Settings, rows = [];
  if (!S) return rows;
  if (!d.Wired && known(S.SleepEnabled) && has(dev, 'SetSleep')) {
    const r = range(d, 'sleepMinutes', 1, 999);
    rows.push(ui.set(esc(t('dev.sleep')), `${ui.toggle(!!S.SleepEnabled, t('dev.sleep'), 'data-sb-sleep')}<span class="set-unit"><input class="set-in" type="number" min="${r.min}" max="${r.max}" step="${r.step}" value="${known(S.SleepMinutes) ? S.SleepMinutes : 10}" aria-label="${esc(t('dev.sleep'))}" data-sb-sleepmin ${S.SleepEnabled ? '' : 'disabled'}><span>${t('sb.min')}</span></span>`, esc(t('dev.sleepHint'))));
  }
  if (known(S.Brightness) && has(dev, 'SetBrightness')) {
    const r = range(d, 'brightness', 0, 100, 10);
    rows.push(ui.set(esc(t('light.brightness')), ui.slider(r.min, r.max, S.Brightness, t('light.brightness'), ' %', r.step, 'data-sb-bright'), esc(t('sb.brightnessHint'))));
  }
  return rows;
}

function bindDeviceSettings(dev, again) {
  const redo = async () => { await refreshDevice(dev.serial); again(); };
  const sleep = async () => {
    const on = $('[data-sb-sleep]').checked, inp = $('[data-sb-sleepmin]');
    const min = Math.max(+inp.min || 1, Math.min(+inp.max || 999, Math.round(+inp.value || 10)));
    await sabreSetting(dev, 'sleep', on ? { enabled: true, minutes: min } : { enabled: false });
    await redo();
  };
  $('[data-sb-sleep]')?.addEventListener('change', sleep);
  $('[data-sb-sleepmin]')?.addEventListener('change', sleep);
  $('[data-sb-bright]')?.addEventListener('change', async (e) => { await sabreSetting(dev, 'brightness', +e.target.value); await redo(); });
}

export function render({ dev }) {
  const d = store.data[dev.serial] || {};
  if (d.IsReceiver) return renderReceiver(dev, d);
  const rows = [
    row(t('sb.conn'), ro(d.Wired ? t('sb.cable') : t('sb.wireless'))),
    !d.Wired && d.BatteryLevel >= 0 ? row(t('sb.batt'), battText(d.BatteryLevel)) : '',
    d.Firmware ? row(t('dev.firmware'), ro(d.Firmware)) : '',
    !d.Wired && d.ReceiverFirmware ? row(t('sb.rxFw'), ro(d.ReceiverFirmware)) : '',
    d.Wired && d.Serial ? row(t('dev.serial'), ro(d.Serial)) : ''
  ];
  page(dev, `sb-${dev.serial}-dev`, t('nav.device'), rows, deviceSettings(dev, d), d.FactoryResetExternal ? t('sb.factoryHint') : t('sb.fwHint'));
  bindDeviceSettings(dev, () => render({ dev }));
}

function renderReceiver(dev, d) {
  const mouse = store.devices.find((x) => x.serial === d.MouseSerial);
  const conn = d.MouseConnected
    ? `<span class="ro sb-on">${esc(t('sb.connected'))}</span>${mouse ? `<a class="btn small" href="#/d/${encodeURIComponent(mouse.serial)}/dpi">${esc(t('sb.open'))}</a>` : ''}`
    : `<span class="ro">${esc(t('sb.disconnected'))}</span>`;
  const rows = [
    ui.set(esc(t('sb.mouse')), conn, d.MouseConnected ? '' : esc(t('sb.wake'))),
    d.PollingRate ? row(t('sb.rxRate'), ro(`${d.PollingRate} Hz`)) : '',
    d.Firmware ? row(t('dev.firmware'), ro(d.Firmware)) : '',
    d.Serial ? row(t('dev.serial'), ro(d.Serial)) : ''
  ];
  page(dev, `sb-${dev.serial}-rx`, t('nav.device'), rows, [], t('sb.rxHint'));
}
