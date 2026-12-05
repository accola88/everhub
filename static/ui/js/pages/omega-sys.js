// SCUF OMEGA: system & device info (one panel) and the guided calibration.
import { $, $$, esc, ui, mount, act, toast, battText } from '../core.js';
import { t } from '../i18n.js';
import { post } from '../api.js';
import { store, refreshDevice } from '../app.js';
import { deviceSymbol } from './device.js';
import { header, setting, GLYPH, startLive, isLocked, psNote, applyLocks, CSS_COMMON } from './omega-common.js';

const POLL = { 0: '125 Hz', 1: '250 Hz', 2: '500 Hz', 3: '1000 Hz', 4: '2000 Hz', 5: '4000 Hz', 6: '8000 Hz' };
const IC = {
  sys: '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/></svg>',
  cal: '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="3"/><path d="M12 1.5v4M12 18.5v4M1.5 12h4M18.5 12h4"/></svg>',
  info: '<svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"><circle cx="10" cy="10" r="8"/><path d="M10 9v5M10 6.2v.1"/></svg>'
};
const row = (label, ctl, sub = '') => ui.set(esc(label), ctl, sub ? esc(sub) : '');
const ro = (v) => `<span class="ro">${esc(v)}</span>`;

/* ------------------------------------------------------------------ system ------------------------------------------------------------------ */
// settings of the whole controller (not per profile), on the device page. Every setting is there once: the polling rate
// row holds the controller's and (behind a receiver) the receiver's rate side by side
export function keySettingsHtml(dev, d) {
  const sl = d.Sleep || { Enabled: false, Timeout: 600 };
  const rx = viaReceiver(d);
  const rxRate = +d.ReceiverPollingRate, rxOpts = Object.entries(RX_RATES);
  if (!(rxRate >= 0)) rxOpts.unshift(['', '–']);
  const poll = rx
    ? `<span class="om-polls"><label>${t('om.g.ctrl')} ${ui.select(Object.entries(POLL), d.PollingRate ?? 3, t('om.poll'), 'data-sys="pollingRate" data-lock="pollingRate"')}</label>
       <label>${t('om.g.rx')} ${ui.select(rxOpts, rxRate >= 0 ? rxRate : '', t('om.rxPoll'), `data-rxpoll="${esc(dev.serial)}" data-lock="receiverPollingRate"`)}</label></span>`
    : ui.select(Object.entries(POLL), d.PollingRate ?? 3, t('om.poll'), 'data-sys="pollingRate" data-lock="pollingRate"');
  const input = `<section>
      <h2 class="section-title">${t('om.g.ctrl')}</h2>
      <div class="set-list">
      ${row(t('om.poll'), poll, rx ? t('om.pollBothHint') : t('om.pollHint'))}
      ${row(t('om.socd'), ui.select([0, 1, 2, 3, 4].map((v) => [v, t(`om.socd.${v}`)]), d.SocdMode ?? 0, t('om.socd'), 'data-sys="socd" data-lock="socd"'), t('om.socdHint'))}
      ${d.TouchpadEnabled !== undefined && d.TouchpadEnabled !== null ? row(t('om.b.29'), ui.toggle(!!d.TouchpadEnabled, t('om.b.29'), 'data-touch data-lock="touchpad"')) : ''}
      </div>
    </section>
    <section>
      <h2 class="section-title">${t('om.g.power')}</h2>
      <div class="set-list">
      ${row(t('om.sleep'), `<span class="om-sleep">${ui.toggle(!!sl.Enabled, t('om.sleep'), 'data-sleep-on')}<input type="number" class="om-num" min="1" max="60" step="1" value="${Math.max(1, Math.round((sl.Timeout || 600) / 60))}" aria-label="${esc(t('om.sleepMin'))}" data-sleep-min ${sl.Enabled ? '' : 'disabled'}><span class="om-unit">${t('om.min')}</span></span>`, t('om.sleepHint'))}
      </div>
    </section>`;
  const audio = d.AudioIo || d.Sidetone || d.InternalMic ? `<section>
      <h2 class="section-title">${t('om.g.audio')}</h2>
      <div class="set-list">
      ${d.AudioIo ? row(t('om.au.out'), ro(d.AudioIo.OutputPresent ? t('om.au.yes') : t('om.au.no'))) + row(t('om.au.in'), ro(d.AudioIo.InputPresent ? t('om.au.yes') : t('om.au.no'))) : ''}
      ${d.Sidetone ? row(t('om.au.side'), ro(d.Sidetone.Muted ? t('om.au.muted') : String(d.Sidetone.Level))) : ''}
      ${d.InternalMic ? row(t('om.au.mic'), ro(d.InternalMic.Muted ? t('om.au.muted') : String(d.InternalMic.Level))) : ''}
      </div>
      <p class="hint om-ks-hint">${t('om.au.hint')}</p>
    </section>` : '';
  return input + audio;
}
export function bindKeySettings(dev, d, again) {
  $$('[data-sys]').forEach((x) => x.addEventListener('change', async () => { if (!await setting(dev, d, x.dataset.sys, +x.value)) again(); }));
  const sleep = async () => {
    const on = $('[data-sleep-on]').checked, m = Math.max(1, Math.min(60, Math.round(+$('[data-sleep-min]').value || 10)));
    await setting(dev, d, 'sleep', { Enabled: on, Timeout: m * 60 });
    again();
  };
  $('[data-sleep-on]')?.addEventListener('change', sleep);
  $('[data-sleep-min]')?.addEventListener('change', sleep);
  $('[data-touch]')?.addEventListener('change', async (ev) => { if (!await setting(dev, d, 'touchpad', ev.target.checked)) again(); });
}
export const KEYSET_CSS = `
  .om-system { max-width: 640px; margin: 12px auto 0; }
  .om-system section + section { margin-top: 24px; }
  .om-keyset { grid-column: 1 / -1; width: min(100%, 1040px); margin: 44px auto 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr)); gap: 0 40px; align-items: start; }
  .om-keyset .set .ctl { gap: 10px; }
  .om-unit { color: var(--muted); font-size: 12px; }
  .om-sleep { display: inline-flex; align-items: center; gap: 10px; white-space: nowrap; }
  .om-ks-hint { padding: 12px 14px 0; }
  .om-sys-more > section { margin-top: 24px; }
  .om-sys-more .set .ctl { gap: 10px; }
  .om-sys-page { grid-column: 1 / -1; max-width: 640px; width: 100%; margin: 12px auto 0; }
  .om-sys-page .set-list + .section-title { margin-top: 24px; }
  .om-polls { display: inline-flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px 16px; }
  .om-polls label { display: inline-flex; align-items: center; gap: 8px; font-size: 12px; color: var(--muted); }
  .om-sys-more + .section-title { margin-top: 24px; }
`;

/* ----------------------------------------------------------- receiver and pairing ----------------------------------------------------------- */
const RX_RATES = { 0: '125 Hz', 1: '250 Hz', 2: '500 Hz', 3: '1000 Hz' };
const receiverOf = (d) => store.devices.map((x) => store.data[x.serial]).find((x) => x?.IsReceiver && x.ControllerSerial === d.Serial && x.ControllerConnected);
// the polling rate of the receiver the controller is connected through; only offered behind a receiver (not on the cable)
const viaReceiver = (d) => +d.ReceiverPollingRate >= 0 || !!receiverOf(d);
function rxRateRow(rate, locked, id, attrs = '') {
  const opts = Object.entries(RX_RATES);
  if (!(rate >= 0)) opts.unshift(['', '–']);
  return ui.set(esc(t('om.rxPoll')), ui.select(opts, rate >= 0 ? rate : '', t('om.rxPoll'), `data-rxpoll="${esc(id)}" ${attrs}`), esc(locked ? t('om.ps.note') : t('om.rxPollHint')));
}
// change the rate (deviceId: controller or receiver), then re-read both
function bindRxRate(refresh, again) {
  $('[data-rxpoll]')?.addEventListener('change', async (e) => {
    if (e.target.value === '') return;
    await act(post('/api/ui/omega/receiver/polling', { deviceId: e.target.dataset.rxpoll, rate: +e.target.value }));
    for (const s of refresh) await refreshDevice(s);
    again();
  });
}

// pairing: the state to show. An old result (finished more than 5 minutes ago) is not shown any more.
const PAIR_SHOWN_MS = 5 * 60 * 1000;
function pairState(d) {
  const p = d.Pairing || {}, st = Number.isInteger(p.State) ? p.State : -1;
  return st > 0 && !(Date.now() - Date.parse(p.Since) < PAIR_SHOWN_MS) ? -1 : st;
}
function pairRow(d) {
  const st = pairState(d), off = d.PairingSupported === false, run = st === 0;
  const status = off ? `<span class="ro om-pair-st">${esc(t('om.pair.unsupported'))}</span>`
    : run ? `<span class="ro om-pair-st run"><i class="om-dot"></i>${esc(t('om.pair.st.0'))}</span>`
      : st > 0 ? `<span class="ro om-pair-st s${st}">${esc(t(`om.pair.st.${st}`))}</span>` : '';
  const btn = run ? `<button type="button" class="btn small" data-pair="abort">${t('om.pair.abort')}</button>`
    : `<button type="button" class="btn small primary" data-pair="start" ${off ? 'disabled' : ''}>${t('om.pair.start')}</button>`;
  return ui.set(esc(t('om.pair.row')), status + btn, esc(t('om.pair.intro')));
}
// start (asks first: a pairing replaces the link to the current receiver) and abort; while one runs the state is read every 2 s
function bindPairing(dev, d, again, onStop) {
  const call = async (action, okText) => {
    let r = null;
    try { r = await post('/api/ui/omega/pairing', { deviceId: dev.serial, action, ...(action === 'start' ? { confirm: true } : {}) }); } catch (e) { toast(e.message, 'error'); return false; }
    if (r?.status === 1) toast(okText); else toast(r?.message || t('common.failed'), 'warn');
    await refreshDevice(dev.serial);
    return r?.status === 1;
  };
  $('[data-pair="start"]')?.addEventListener('click', async () => {
    if (!confirm(t('om.pair.confirm'))) return;
    await call('start', t('om.pair.started'));
    again();
  });
  $('[data-pair="abort"]')?.addEventListener('click', async () => { await call('abort', t('om.pair.aborted')); again(); });
  if (pairState(d) !== 0) return;
  const timer = setInterval(async () => {
    let r = null;
    try { r = await post('/api/ui/omega/pairing', { deviceId: dev.serial, action: 'state' }); } catch { return; }
    if (r?.status !== 1) { clearInterval(timer); toast(r?.message || t('common.failed'), 'warn'); return; }
    if (r.data?.State !== 0) { clearInterval(timer); await refreshDevice(dev.serial); again(); }
  }, 2000);
  onStop(() => clearInterval(timer));
}

// device page: switches, battery and info, the receiver and pairing, in the line of the other devices' "Gerät" page
export function renderSystem({ dev, d, again, onStop }) {
  const known = typeof d.BatteryLevel === 'number' && d.BatteryLevel >= 0;   // -1: not read yet
  const charge = { 1: 'om.charging', 2: 'om.charged' }[d.Charging];
  const batt = known ? `${d.BatteryLevel} %${charge ? ` · ${t(charge)}` : ''}` : '';
  const swText = (key, val) => (val >= 0 ? t(`om.sw.${key === 'conn' ? 'mode' : 'os'}.${val}`) : '');
  // the level coloured like everywhere else (traffic light), the charging note after it
  const battHtml = known ? `<span class="ro">${battText(d.BatteryLevel)}${charge ? ` · ${esc(t(charge))}` : ''}</span>` : '';
  // the connection as it is, the position of the switch under it (both are set on the controller and only shown here)
  const rows = [batt ? row(t('om.batt'), battHtml) : '',
    row(t('om.conn'), ro(d.Wired ? t('om.cable') : t('om.wireless')), d.ModeSwitch >= 0 ? t('om.sw.connSub', { v: swText('conn', d.ModeSwitch) }) : ''),
    d.OsSwitch >= 0 ? row(t('om.sw.os'), ro(swText('os', d.OsSwitch)), t('om.sw.hint')) : '',
    d.Serial ? row(t('om.serial'), ro(d.Serial)) : ''];
  const fw = [[t('dev.firmware'), d.Firmware], [t('om.boot'), d.Bootloader], [t('om.fw2'), d.SecondaryFirmware]].filter(([, v]) => v).map(([k, v]) => row(k, ro(v)));
  // what the controller ignores in PlayStation mode (the driver's list), and what Bluetooth takes away
  const locks = d.PlayStationLocked || [];
  const notes = `${locks.length ? `<p class="set-note warn">${t('om.ps.hint', { list: locks.map((k) => t(`om.ps.k.${k}`)).join(', ') })}</p>` : ''}
    ${d.BleMode ? `<p class="set-note">${t('om.ble.hint')}</p>` : ''}`;
  mount(`om-${dev.serial}-device`, `
    ${header(dev, d, false)}
    ${deviceSymbol(dev)}
    <section class="om-sys-page">
      <h2 class="section-title">${t('nav.device')}</h2>
      ${notes}
      <div class="set-list">${rows.join('')}</div>
      <div class="om-sys-more">${keySettingsHtml(dev, d)}</div>
      <h2 class="section-title">${t('om.g.rx')}</h2>
      <div class="set-list">${pairRow(d)}</div>
      ${fw.length ? `<h2 class="section-title">${t('dev.firmware')}</h2><div class="set-list">${fw.join('')}</div>` : ''}
      <p class="hint" style="padding:16px 14px 0">${t(d.FactoryResetExternal ? 'om.resetHint' : 'om.fwHint')}</p>
    </section>
    <style>${CSS_COMMON}${CSS_PAIR}${KEYSET_CSS}</style>`, 'wide om-page');
  applyLocks(d);
  bindKeySettings(dev, d, again);
  bindRxRate([dev.serial, receiverOf(d)?.Serial].filter(Boolean), again);
  bindPairing(dev, d, again, onStop);
}
const CSS_PAIR = `
  .om-pair-st { display: inline-flex; align-items: center; gap: 7px; font-size: 12px; color: var(--muted); }
  .om-pair-st.run { color: var(--accent-hi); }
  .om-pair-st.s1 { color: var(--ok); }
  .om-pair-st.s3, .om-pair-st.s4 { color: var(--hot); }
  .om-dot { width: 6px; height: 6px; border-radius: 50%; background: currentColor; animation: om-pulse 1.2s ease-in-out infinite; }
  @keyframes om-pulse { 50% { opacity: .25; } }
  @media (prefers-reduced-motion: reduce) { .om-dot { animation: none; } }
`;

// the wireless receiver (dongle): connection to the controller and its own info, in the same line
export function renderReceiver({ dev, d, again }) {
  const ctrl = store.devices.find((x) => x.serial === d.ControllerSerial) || store.devices.find((x) => x.category === 'controller' && x.template === 'scufomega.html');
  const conn = d.ControllerConnected
    ? `<span class="ro om-rx-on">${esc(t('om.rx.connected'))}</span>${ctrl ? `<a class="btn small" href="#/d/${encodeURIComponent(ctrl.serial)}/keys">${esc(t('om.rx.open'))}</a>` : ''}`
    : `<span class="ro">${esc(t('om.rx.disconnected'))}</span>`;
  const locked = ctrl ? isLocked(store.data[ctrl.serial] || {}, 'receiverPollingRate') : false;
  const rows = [
    ui.set(esc(t('om.rx.ctrl')), conn, d.ControllerConnected ? '' : esc(t('om.rx.wake'))),
    d.ControllerConnected && d.ControllerSerial ? row(t('om.rx.ctrlSerial'), ro(d.ControllerSerial)) : '',
    rxRateRow(+d.PollingRate, locked, dev.serial, locked ? 'disabled' : ''),
    ...[[t('dev.firmware'), d.Firmware], [t('om.fw2'), d.SecondaryFirmware], [t('om.serial'), d.Serial]].filter(([, v]) => v).map(([k, v]) => row(k, ro(v)))
  ];
  mount(`om-${dev.serial}-rx`, `
    ${header(dev, d, false)}
    ${deviceSymbol(dev)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">${t('nav.device')}</h2>
      <div class="set-list">${rows.join('')}</div>
      <p class="hint" style="padding:16px 14px 0">${t('om.rx.hint')}</p>
    </section>
    <style>${CSS_COMMON} .set .ro.om-rx-on { color: var(--ok); }</style>`, 'wide om-page');
  if (locked) $('[data-rxpoll]')?.closest('.set')?.classList.add('om-locked');
  bindRxRate([dev.serial, ctrl?.serial].filter(Boolean), again);
}

/* ---------------------------------------------------------------- calibration ---------------------------------------------------------------- */
// what can be calibrated (apply ids) with its two measuring steps
const CAL = [
  { input: 2, key: 'stickL', glyph: 11, steps: [4, 5], stick: 0 }, { input: 3, key: 'stickR', glyph: 14, steps: [6, 7], stick: 1 },
  { input: 0, key: 'L2', glyph: 10, steps: [0, 2], trig: 0 }, { input: 1, key: 'R2', glyph: 13, steps: [1, 3], trig: 1 }
];
let sel = 0;          // chosen entry of CAL
let calib = null;     // { i (CAL index), idx (step 0/1), phase: run | next | ready | failed | done, since }
let trace = [], tmin = 1, tmax = 0;
const calName = (c) => (c.stick !== undefined ? `${t('om.stick')} ${c.stick ? t('om.right') : t('om.left')}` : `${t('om.trigger')} ${c.key}`);
function phaseOf(d) {
  const st = d.Calibration;
  if (!calib || calib.phase !== 'run' || !st) return calib?.phase;
  const step = CAL[calib.i].steps[calib.idx];
  if (st.Step !== step || !(st.Status > 0) || Date.parse(st.Time) < calib.since - 1000) return 'run';
  return st.Status === 1 ? (calib.idx === 0 ? 'next' : 'ready') : 'failed';
}

export function renderCalib({ dev, d, again, onStop }) {
  if (calib) calib.phase = phaseOf(d);
  const c = CAL[sel], mine = calib && calib.i === sel, busy = calib && !mine && calib.phase !== 'done';
  const stepState = (k) => {
    if (!mine) return '';
    if (k < calib.idx || (k === calib.idx && ['next', 'ready', 'done'].includes(calib.phase)) || (k === 2 && calib.phase === 'done')) return 'done';
    if (k === calib.idx && calib.phase === 'run') return 'run';
    if (k === calib.idx && calib.phase === 'failed') return 'failed';
    if (k === 2 && calib.phase === 'ready') return 'active';
    if (k === calib.idx + 1 && calib.phase === 'next') return 'active';
    return '';
  };
  const curStep = !mine ? 0 : calib.phase === 'ready' || calib.phase === 'done' ? 2 : calib.phase === 'next' ? 1 : calib.idx;
  const steps = [t(`om.cal.s${c.steps[0]}`), t(`om.cal.s${c.steps[1]}`), t('om.cal.s.apply')];
  const titles = [t('om.cal.t.rest'), t('om.cal.t.move'), t('om.cal.t.apply')];
  const status = !mine ? t('om.cal.st.idle') : { run: t('om.cal.running'), next: t('om.cal.st.next'), ready: t('om.cal.st.ready'), failed: t('om.cal.failed'), done: t('om.cal.applied') }[calib.phase];
  const primary = busy ? '' : !mine ? `<button type="button" class="btn small primary" data-cal-go>${t('om.cal.startMeasure')}</button>`
    : { run: `<button type="button" class="btn small primary" disabled>${t('om.cal.running')}</button>`, next: `<button type="button" class="btn small primary" data-cal-step>${t('om.cal.step2')}</button>`,
      ready: `<button type="button" class="btn small primary" data-cal-apply>${t('om.cal.apply')}</button>`, failed: `<button type="button" class="btn small primary" data-cal-retry>${t('om.cal.retry')}</button>`,
      done: `<button type="button" class="btn small primary" data-cal-close>${t('om.cal.finish')}</button>` }[calib.phase];
  const viz = c.stick !== undefined
    ? `<svg class="om-cv" viewBox="-104 -104 208 208" aria-hidden="true"><circle r="92" class="om-cv-ring"/><line x1="-92" x2="92" class="om-cv-ax"/><line y1="-92" y2="92" class="om-cv-ax"/>
        <polyline class="om-cv-trace" data-trace points=""/><circle r="6" class="om-cv-dot" data-cdot/></svg>`
    : `<svg class="om-cv om-cv-t" viewBox="0 0 80 220" aria-hidden="true"><rect x="22" y="6" width="36" height="208" rx="8" class="om-cv-ring"/>
        <rect x="22" y="6" width="36" height="0" rx="8" class="om-cv-fill" data-tf/><line x1="14" x2="66" class="om-cv-mark" data-tmin/><line x1="14" x2="66" class="om-cv-mark" data-tmax/></svg>`;

  mount(`om-${dev.serial}-calib`, `
    ${header(dev, d, false)}
    <section class="om-cal">
      <h2 class="section-title">${t('om.nav.calib')}</h2>
      <p class="hint om-cal-hint">${t('om.cal.warn')}</p>
      <div class="om-cal-pick" ${calib && calib.phase !== 'done' ? 'inert' : ''}>${ui.seg(CAL.map((x, i) => [i, calName(x)]), sel, t('om.nav.calib'), 'data-cal-pick')}</div>
      <div class="om-cal-body">
        <div class="om-cal-viz">${viz}<span class="om-cal-live" data-live-state>${t('om.live.wait')}</span></div>
        <ol class="om-cal-steps">${steps.map((s, k) => `<li class="om-cs ${stepState(k)} ${k === curStep ? 'cur' : ''}"><b>${stepState(k) === 'done' ? '✓' : stepState(k) === 'run' ? '' : k + 1}</b><div><strong>${titles[k]}</strong><span>${esc(s)}</span></div></li>`).join('')}
          <li class="om-cal-status ${mine ? calib.phase : ''}">${esc(status)}</li></ol>
      </div>
      <div class="om-cal-f">${mine && calib.phase !== 'done' ? `<button type="button" class="btn small" data-cal-abort>${t('om.cal.abort')}</button>` : ''}${primary}</div>
    </section>
    <style>${CSS_COMMON}${CSS}</style>`, 'wide om-page');

  const ctl = (body) => post('/api/ui/omega/calibration', { deviceId: dev.serial, ...body });
  const startStep = async () => {
    calib.phase = 'run'; calib.since = Date.now(); trace = []; tmin = 1; tmax = 0;
    if (!await act(ctl({ action: 'start', step: CAL[calib.i].steps[calib.idx] }), t('om.cal.started'))) calib.phase = 'failed';
    again();
  };
  $('[data-cal-pick]')?.addEventListener('segchange', (e) => { sel = +e.detail; if (calib?.phase === 'done') calib = null; trace = []; again(); });
  $('[data-cal-go]')?.addEventListener('click', () => { if (!confirm(t('om.cal.confirm'))) return; calib = { i: sel, idx: 0 }; startStep(); });
  $('[data-cal-step]')?.addEventListener('click', () => { calib.idx = 1; startStep(); });
  $('[data-cal-retry]')?.addEventListener('click', () => startStep());
  $('[data-cal-close]')?.addEventListener('click', () => { calib = null; again(); });
  $('[data-cal-abort]')?.addEventListener('click', async () => {
    await act(ctl({ action: 'abort', step: CAL[calib.i].steps[calib.idx] }), t('om.cal.aborted'));
    calib = null; again();
  });
  $('[data-cal-apply]')?.addEventListener('click', async () => {
    if (!confirm(t('om.cal.confirmApply'))) return;
    if (await act(ctl({ action: 'apply', inputs: [CAL[calib.i].input] }), t('om.cal.applied'))) calib.phase = 'done';
    again();
  });
  // follow the controller while a step measures
  if (calib?.phase === 'run') {
    const timer = setInterval(async () => {
      const dd = await refreshDevice(dev.serial) || store.data[dev.serial] || {};
      if (phaseOf(dd) !== 'run') again();
    }, 500);
    onStop(() => clearInterval(timer));
  }
  // live: stick position with its trace, trigger value with the range seen
  const stage = $('.om-cal');
  startLive({
    stage, svg: null, onFrame: (gp) => {
      if (c.stick !== undefined) {
        const x = gp ? (gp.axes[c.stick * 2] || 0) * 92 : 0, y = gp ? (gp.axes[c.stick * 2 + 1] || 0) * 92 : 0;
        const dot = $('[data-cdot]'); if (!dot) return;
        dot.setAttribute('cx', x.toFixed(1)); dot.setAttribute('cy', y.toFixed(1)); dot.classList.toggle('on', !!gp);
        if (gp && mine && calib.phase === 'run') { trace.push(`${x.toFixed(1)},${y.toFixed(1)}`); if (trace.length > 900) trace.shift(); }
        $('[data-trace]').setAttribute('points', trace.join(' '));
      } else {
        const v = gp ? gp.buttons[6 + c.trig]?.value || 0 : 0;
        if (gp && mine && calib.phase === 'run') { tmin = Math.min(tmin, v); tmax = Math.max(tmax, v); }
        const f = $('[data-tf]'); if (!f) return;
        f.setAttribute('height', (208 * v).toFixed(1));
        const yOf = (q) => (6 + 208 * q).toFixed(1);
        [['[data-tmin]', tmin], ['[data-tmax]', tmax]].forEach(([s, q]) => { const l = $(s); const ok = tmax >= tmin; l.style.display = ok ? '' : 'none'; l.setAttribute('y1', yOf(q)); l.setAttribute('y2', yOf(q)); });
      }
    }
  });
}

const CSS = `
  .om-pnl { background: var(--surface); border: 1px solid var(--hairline); border-radius: 12px; padding: 18px 22px 20px; display: grid; gap: 8px; align-content: start; }
  .om-pnl-h { display: grid; grid-template-columns: auto auto 1fr; align-items: center; gap: 10px; margin-bottom: 4px; }
  .om-pnl-ic { display: grid; place-items: center; width: 34px; height: 34px; border-radius: 8px; background: var(--field); color: var(--text-2); }
  .om-pnl-h h3 { margin: 0; font-size: 18px; font-weight: 500; }
  .om-pnl-sub { color: var(--muted); font-size: 13px; }
  .om-sub { margin: 14px 0 0; padding-bottom: 6px; border-bottom: 1px solid var(--hairline); font-size: 12px; font-weight: 500; color: var(--muted); }
  .om-row2 { grid-template-columns: minmax(0, 1fr) auto; }
  .om-ctl { display: flex; align-items: center; gap: 10px; justify-content: flex-end; }
  .om-ro { color: var(--text); font-size: 13px; font-variant-numeric: tabular-nums; }
  .om-unit { color: var(--muted); font-size: 12px; }
  .om-note { display: flex; gap: 8px; align-items: flex-start; margin: 10px 0 0; color: var(--muted); font-size: 12px; line-height: 1.5; }
  .om-note svg { flex: none; margin-top: 1px; }
  .om-sys { grid-column: 1 / -1; width: min(100%, 720px); margin: 12px auto 0; }
  /* calibration */
  .om-cal { grid-column: 1 / -1; width: min(100%, 760px); margin: 12px auto 0; display: grid; gap: 14px; }
  .om-cal .section-title { margin-bottom: 0; }
  .om-cal-hint { margin: 0; padding: 0 14px; line-height: 1.55; }
  .om-cal-pick { padding: 4px 14px 0; }
  .om-cal-pick[inert] { opacity: .45; }
  .om-cal-body { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: 32px; align-items: center; padding: 18px 14px; border-top: 1px solid var(--hairline); border-bottom: 1px solid var(--hairline); }
  .om-cal-viz { display: grid; justify-items: center; gap: 8px; }
  .om-cv { width: 180px; height: 180px; }
  .om-cv-t { width: 70px; }
  .om-cv-ring { fill: none; stroke: var(--accent-hi); stroke-opacity: .8; stroke-width: 1; }
  .om-cv-ax { stroke: rgba(255, 255, 255, .09); stroke-width: .6; }
  .om-cv-trace { fill: none; stroke: var(--accent); stroke-opacity: .5; stroke-width: 1; stroke-linejoin: round; }
  .om-cv-dot { fill: var(--dim); }
  .om-cv-dot.on { fill: #fff; filter: drop-shadow(0 0 3px var(--accent-hi)); }
  .om-cv-fill { fill: var(--accent); fill-opacity: .5; }
  .om-cv-mark { stroke: #fff; stroke-opacity: .7; stroke-width: 1; stroke-dasharray: 2 3; }
  .om-cal-live { color: var(--muted); font-size: 11.5px; }
  .om-cal-live.on { color: var(--ok); }
  .om-cal-steps { margin: 0; padding: 0; list-style: none; display: grid; gap: 12px; }
  .om-cs { display: grid; grid-template-columns: 22px 1fr; gap: 12px; color: var(--muted); }
  .om-cs b { display: grid; place-items: center; width: 20px; height: 20px; border-radius: 50%; box-shadow: inset 0 0 0 1px var(--dim); font-weight: 500; font-size: 11px; color: var(--text-2); }
  .om-cs strong { display: block; font-weight: 500; font-size: 13px; color: var(--text-2); }
  .om-cs span { font-size: 12px; line-height: 1.45; }
  .om-cs.cur strong { color: var(--text); }
  .om-cs.cur span { color: var(--text-2); }
  .om-cs.cur b, .om-cs.active b { box-shadow: inset 0 0 0 1px var(--accent-hi); color: var(--accent-hi); }
  .om-cs.run b { box-shadow: none; border: 1px solid var(--accent-hi); border-top-color: transparent; animation: om-spin 1s linear infinite; }
  .om-cs.done b { box-shadow: inset 0 0 0 1px var(--ok); color: var(--ok); }
  .om-cs.failed b { box-shadow: inset 0 0 0 1px var(--hot); color: var(--hot); }
  @keyframes om-spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .om-cs.run b { animation: none; } }
  .om-cal-status { padding-left: 34px; font-size: 12px; color: var(--muted); }
  .om-cal-status.run, .om-cal-status.next, .om-cal-status.ready { color: var(--accent-hi); }
  .om-cal-status.failed { color: var(--hot); } .om-cal-status.done { color: var(--ok); }
  .om-cal-f { display: flex; gap: 8px; justify-content: flex-end; padding: 0 14px; }
  @media (max-width: 700px) { .om-cal-body { grid-template-columns: 1fr; } }
`;
