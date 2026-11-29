/* Overview, controllers (hub), memory, PSU */

/* Fan board: order, optional groups, rename, identify ------------------
   Real implementation: order + groups stored server-side (new UI endpoint),
   rename via POST /api/label, identify via new endpoint that lights one channel
   white for ~3 s in the device's RGB loop without touching the profile. */
const fanLayout = { order: fans.map((_, i) => i), groups: [], groupOf: {} };
let arrange = false, dragIdx = null, gSeq = 0;

// Persist names, order and groups. Real UI: names via POST /api/label (device profile),
// order + groups via the new UI-layout endpoint on the server. Preview: localStorage.
function saveFanLayout() {
  try {
    localStorage.setItem('olh-fan-layout', JSON.stringify({
      names: fans.map((f) => f.name), order: fanLayout.order, groups: fanLayout.groups, groupOf: fanLayout.groupOf, gSeq
    }));
  } catch { /* storage unavailable: layout just isn't kept */ }
}
(function loadFanLayout() {
  try {
    const s = JSON.parse(localStorage.getItem('olh-fan-layout'));
    if (!s) return;
    if (Array.isArray(s.names) && s.names.length === fans.length) s.names.forEach((n, i) => (fans[i].name = n));
    if (Array.isArray(s.order) && s.order.length === fans.length) fanLayout.order = s.order;
    if (Array.isArray(s.groups)) fanLayout.groups = s.groups;
    if (s.groupOf && typeof s.groupOf === 'object') fanLayout.groupOf = s.groupOf;
    gSeq = s.gSeq || fanLayout.groups.length;
  } catch { /* ignore broken data */ }
})();
const groupItems = (gid) => fanLayout.order.filter((i) => (fanLayout.groupOf[i] ?? null) === gid);

function fanTile(i, edit) {
  const f = fans[i];
  return `<div class="tile ${edit ? 'edit' : ''}" data-fan="${i}" ${edit ? 'draggable="true"' : ''}>
    ${edit ? '<span class="grip" aria-hidden="true"><svg width="8" height="14" viewBox="0 0 8 14"><g fill="currentColor"><circle cx="2" cy="2" r="1.2"/><circle cx="6" cy="2" r="1.2"/><circle cx="2" cy="7" r="1.2"/><circle cx="6" cy="7" r="1.2"/><circle cx="2" cy="12" r="1.2"/><circle cx="6" cy="12" r="1.2"/></g></svg></span>' : ''}
    <span class="t-name">${edit ? `<button class="rename" data-rename="${i}" title="Umbenennen">${esc(f.name)}<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 20h4L19 9l-4-4L4 16z"/></svg></button>` : esc(f.name)}</span>
    ${fanSvg(f, 28, 1.3)}
    <span class="t-vals"><span style="color:${heat(f.temp)}">${f.temp.toFixed(1)}<small class="u">°C</small></span><span>${f.rpm}<small class="u">U/min</small></span></span>
  </div>`;
}

function fanBoard(edit) {
  const groups = fanLayout.groups;
  const block = (gid, title) => {
    const items = groupItems(gid);
    if (!edit && !items.length) return '';
    const header = gid === null
      ? (groups.length ? `<div class="fg-head"><span class="fg-title">Ohne Gruppe</span></div>` : '')
      : `<div class="fg-head">${edit
          ? `<input class="fg-name" data-gname="${gid}" value="${esc(title)}" aria-label="Gruppenname"><button class="btn small" data-gdel="${gid}">Gruppe auflösen</button>`
          : `<span class="fg-title">${esc(title)}</span>`}</div>`;
    return `<div class="fgroup ${edit ? 'edit' : ''}">${header}
      <div class="tiles" data-drop="${gid ?? ''}">${items.map((i) => fanTile(i, edit)).join('')}${edit && !items.length ? '<div class="drop-hint">Lüfter hierher ziehen</div>' : ''}</div></div>`;
  };
  return groups.map((g) => block(g.id, g.name)).join('') + block(null, '');
}

function arrangeBar() {
  return arrange
    ? `<span class="hint">Ziehen zum Verschieben · Kachel gedrückt halten lässt den Lüfter im Gehäuse weiß leuchten · Name anklicken zum Umbenennen</span>
       <button class="btn small" data-add-group>+ Gruppe</button><button class="btn small primary" data-arrange>Fertig</button>`
    : `<button class="btn small" data-arrange>Anordnen</button>`;
}

function bindFanBoard(rerender) {
  saveFanLayout(); // every change re-renders the board, so saving here covers move, rename, groups
  $$('[data-arrange]').forEach((b) => b.addEventListener('click', () => { arrange = !arrange; if (!arrange) toast('Anordnung gespeichert'); rerender(); }));
  $('[data-add-group]')?.addEventListener('click', () => { fanLayout.groups.push({ id: `g${++gSeq}`, name: ['Front', 'Oben', 'Heck', 'Radiator', 'Unten'][fanLayout.groups.length] || 'Neue Gruppe' }); rerender(); });
  if (!arrange) {
    $$('#main .tile[data-fan]').forEach((t) => t.addEventListener('click', () => { state.fanSel = +t.dataset.fan; go({ kind: 'device', dev: 'hub', sec: 'fans' }); }));
    return;
  }
  $$('[data-gname]').forEach((inp) => inp.addEventListener('change', () => { fanLayout.groups.find((g) => g.id === inp.dataset.gname).name = inp.value.trim() || 'Gruppe'; saveFanLayout(); }));
  $$('[data-gdel]').forEach((b) => b.addEventListener('click', () => {
    const id = b.dataset.gdel; fanLayout.groups = fanLayout.groups.filter((g) => g.id !== id);
    Object.keys(fanLayout.groupOf).forEach((k) => fanLayout.groupOf[k] === id && delete fanLayout.groupOf[k]); rerender();
  }));
  // rename inline
  $$('[data-rename]').forEach((b) => b.addEventListener('click', (e) => {
    e.stopPropagation();
    const i = +b.dataset.rename, inp = document.createElement('input');
    inp.className = 'rename-input'; inp.value = fans[i].name; inp.maxLength = 32; b.replaceWith(inp); inp.focus(); inp.select();
    const done = (save) => { if (save && inp.value.trim()) { fans[i].name = inp.value.trim(); toast(`Umbenannt in „${fans[i].name}“`); } rerender(); };
    inp.addEventListener('keydown', (ev) => { if (ev.key === 'Enter') done(true); if (ev.key === 'Escape') done(false); });
    inp.addEventListener('blur', () => done(true));
    inp.addEventListener('pointerdown', (ev) => ev.stopPropagation());
  }));
  // identify: light the fan white while pressed (at least 3 s)
  $$('#main .tile[data-fan]').forEach((t) => {
    let until = 0, timer = null, held = false;
    const off = () => { if (held || Date.now() < until) return; t.classList.remove('identify'); };
    t.addEventListener('pointerdown', (e) => {
      if (e.target.closest('.rename, .rename-input')) return;
      held = true; until = Date.now() + 3000; t.classList.add('identify');
      if (!t.dataset.told) { toast(`${fans[+t.dataset.fan].name} leuchtet jetzt im Gehäuse weiß`); t.dataset.told = 1; }
      clearTimeout(timer); timer = setTimeout(off, 3000);
    });
    const release = () => { held = false; off(); };
    t.addEventListener('pointerup', release); t.addEventListener('pointerleave', release); t.addEventListener('dragend', release);
  });
  // drag & drop
  const clearMarks = () => $$('#main .tile').forEach((x) => x.classList.remove('drop-before', 'drop-after', 'dragging'));
  $$('#main .tile[data-fan]').forEach((t) => {
    t.addEventListener('dragstart', (e) => { dragIdx = +t.dataset.fan; t.classList.add('dragging'); e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', t.dataset.fan); });
    t.addEventListener('dragend', clearMarks);
    t.addEventListener('dragover', (e) => {
      if (dragIdx === null) return; e.preventDefault(); e.stopPropagation();
      const r = t.getBoundingClientRect(), after = e.clientX > r.left + r.width / 2;
      $$('#main .tile').forEach((x) => x !== t && x.classList.remove('drop-before', 'drop-after'));
      t.classList.toggle('drop-after', after); t.classList.toggle('drop-before', !after);
    });
    t.addEventListener('drop', (e) => {
      e.preventDefault(); e.stopPropagation();
      const target = +t.dataset.fan; if (target === dragIdx) return clearMarks();
      const after = t.classList.contains('drop-after'), o = fanLayout.order.filter((x) => x !== dragIdx);
      o.splice(o.indexOf(target) + (after ? 1 : 0), 0, dragIdx); fanLayout.order = o;
      const g = fanLayout.groupOf[target]; if (g) fanLayout.groupOf[dragIdx] = g; else delete fanLayout.groupOf[dragIdx];
      dragIdx = null; rerender();
    });
  });
  $$('#main [data-drop]').forEach((zone) => {
    zone.addEventListener('dragover', (e) => { if (dragIdx !== null) { e.preventDefault(); zone.classList.add('drop-zone'); } });
    zone.addEventListener('dragleave', () => zone.classList.remove('drop-zone'));
    zone.addEventListener('drop', (e) => {
      e.preventDefault(); const gid = zone.dataset.drop || null;
      if (gid) fanLayout.groupOf[dragIdx] = gid; else delete fanLayout.groupOf[dragIdx];
      fanLayout.order = [...fanLayout.order.filter((x) => x !== dragIdx), dragIdx]; dragIdx = null; rerender();
    });
  });
}

/* Overview ------------------------------------------------------------- */
function renderOverview() {
  const sys = [
    { lbl: 'CPU', temp: 55.5, model: 'AMD Ryzen 9 9950X3D 16-Core', load: 22 },
    { lbl: 'GPU', temp: 0, model: 'NVIDIA GeForce RTX 5090', load: 4 },
    { lbl: 'Laufwerk', temp: 43.0, model: 'Samsung SSD 9100 PRO 2TB' },
    { lbl: 'Laufwerk', temp: 34.0, model: 'Samsung SSD 990 PRO 2TB' },
    { lbl: 'Laufwerk', temp: 37.0, model: 'Samsung SSD 990 PRO 2TB' }
  ];
  mount('overview', `
    <div class="ov-head"><h1>Übersicht</h1><span>Aktualisiert alle 2 s</span></div>
    <div class="sys">
      ${sys.map((s) => `<div class="sys-cell">
        <div class="lbl">${s.lbl}</div>
        <div class="big" style="color:${heat(s.temp)}">${s.temp > 0 ? s.temp.toFixed(1) : '–'}<small>°C</small></div>
        <div class="model" title="${esc(s.model)}">${esc(s.model)}</div>
        ${s.load !== undefined ? `<div class="load" title="Auslastung ${s.load} %"><i style="width:${s.load}%"></i></div>` : ''}
      </div>`).join('')}
    </div>
    <section class="group">
      <div class="group-head"><h2>iCUE LINK System Hub</h2><span class="arrange-bar">${arrangeBar()}</span>${arrange ? '' : '<a data-open="hub:fans">Lüfter & Pumpe öffnen</a>'}</div>
      ${fanBoard(arrange)}
    </section>
    <section class="group">
      <div class="group-head"><h2>Memory</h2><a data-open="ram:light">Öffnen</a></div>
      <div class="tiles">
        ${ramModules.map((m) => `<div class="tile" data-open="ram:modules"><span class="t-name">${esc(m.name)}</span>
          <span class="t-vals"><span style="color:${heat(m.temp)}">${m.temp.toFixed(1)}<small class="u">°C</small></span></span></div>`).join('')}
        <button class="tile add">+ Gerät zur Übersicht hinzufügen</button>
      </div>
    </section>`, 'wide');
  $$('#main [data-open]').forEach((a) => a.addEventListener('click', () => { const [d, s] = a.dataset.open.split(':'); go({ kind: 'device', dev: d, sec: s }); }));
  bindFanBoard(renderOverview);
}

/* Hub: fans ------------------------------------------------------------ */
function curveSvg(points, current) {
  const W = 260, H = 130, px = (t) => ((t - 20) / 70) * W, py = (p) => H - (p / 100) * H;
  const d = points.map(([t, p], i) => `${i ? 'L' : 'M'}${px(t).toFixed(1)} ${py(p).toFixed(1)}`).join(' ');
  let cp = points[0][1];
  for (let i = 1; i < points.length; i++) {
    const [t0, p0] = points[i - 1], [t1, p1] = points[i];
    if (current >= t0 && current <= t1) { cp = p0 + ((current - t0) / (t1 - t0)) * (p1 - p0); break; }
    if (current > t1) cp = p1;
  }
  return `<svg class="chart" viewBox="-5 -5 ${W + 10} ${H + 10}" role="img" aria-label="Lüfterkurve">
    <defs><linearGradient id="cf" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#4f66e8" stop-opacity=".22"/><stop offset="1" stop-color="#4f66e8" stop-opacity="0"/></linearGradient></defs>
    ${[0, 50, 100].map((p) => `<line x1="0" x2="${W}" y1="${py(p)}" y2="${py(p)}" stroke="rgba(255,255,255,.06)"/>`).join('')}
    <path d="${d} L${W} ${py(points.at(-1)[1])} L${W} ${H} L0 ${H} Z" fill="url(#cf)"/>
    <path d="${d}" fill="none" stroke="var(--accent)" stroke-width="1.5" stroke-linejoin="round"/>
    ${points.map(([t, p]) => `<circle cx="${px(t)}" cy="${py(p)}" r="2.5" fill="#1f2124" stroke="var(--accent)" stroke-width="1.3"/>`).join('')}
    <line x1="${px(current)}" x2="${px(current)}" y1="${py(cp)}" y2="${H}" stroke="${heat(current)}" stroke-dasharray="2 3"/>
    <circle cx="${px(current)}" cy="${py(cp)}" r="3.5" fill="${heat(current)}"/>
  </svg>`;
}

function fanStrip(colorMode = false) {
  const tile = (i) => { const f = fans[i]; return `<button class="fan-tile" data-fan="${i}" aria-pressed="${i === state.fanSel}">
      <span class="ring ${colorMode ? 'rgb' : ''}" style="--ringc:${f.color}">${colorMode ? fanLedRing(f) : fanSvg(f, 32, 1.1)}</span>${esc(f.name)}</button>`; };
  const groups = fanLayout.groups.map((g) => [g.name, groupItems(g.id)]).filter(([, it]) => it.length);
  const rest = groupItems(null);
  if (!groups.length) return `<div class="fan-strip" role="group" aria-label="Gerät auswählen">${fanLayout.order.map(tile).join('')}</div>`;
  return `<div class="fan-strip grouped" role="group" aria-label="Gerät auswählen">
    ${[...groups, ...(rest.length ? [['Ohne Gruppe', rest]] : [])].map(([n, it]) => `<div class="strip-group"><span class="strip-label">${esc(n)}</span><div class="fan-strip">${it.map(tile).join('')}</div></div>`).join('')}
  </div>`;
}
// a fan seen from the front: its LEDs as a ring of dots, blades faint in the middle
function fanLedRing(f) {
  const n = f.pump ? 12 : 16, r = 19;
  const dots = Array.from({ length: n }, (_, i) => {
    const a = (i / n) * Math.PI * 2 - Math.PI / 2;
    const fill = f.rgb === 'Pro LED' ? fanLeds(f)[Math.floor((i / n) * fanLeds(f).length)] : f.color;
    return `<circle class="fled" cx="${(25 + Math.cos(a) * r).toFixed(1)}" cy="${(25 + Math.sin(a) * r).toFixed(1)}" r="2.6" fill="${fill}"/>`;
  }).join('');
  return `<svg width="50" height="50" viewBox="0 0 50 50" aria-hidden="true">
    <g transform="translate(25 25) scale(.62)" opacity=".35">${fanSvg(f, 40, 1.4, 'var(--text-2)').replace(/<\/?svg[^>]*>/g, '')}</g>${dots}</svg>`;
}

// list rows in layout order, with group headings when groups exist
function orderedRows(rowFn) {
  const groups = fanLayout.groups.map((g) => [g.name, groupItems(g.id)]).filter(([, it]) => it.length);
  if (!groups.length) return fanLayout.order.map(rowFn).join('');
  const rest = groupItems(null);
  return [...groups, ...(rest.length ? [['Ohne Gruppe', rest]] : [])].map(([n, it]) => `<div class="row-group-title">${esc(n)}</div>${it.map(rowFn).join('')}`).join('');
}

function renderHubArrange() {
  const d = dev('hub');
  mount('hub-arrange', `
    ${head(d)}
    <section style="grid-column:1/-1;padding-top:8px">
      <div class="group-head"><h2>Anordnen</h2><span class="arrange-bar">${arrangeBar()}</span></div>
      ${fanBoard(true)}
    </section>`, 'wide');
  bindFanBoard(renderHubFans);
}

function renderHubFans() {
  if (arrange) return renderHubArrange();
  const d = dev('hub'), sel = fans[state.fanSel];
  const pct = (f) => Math.min(100, Math.round(f.rpm / (f.pump ? 30 : 18)));
  mount('hub-fans', `
    ${head(d, '<span>12 Geräte an 2 Anschlüssen</span>')}
    <div class="hero">${fanStrip()}
      <div class="hero-actions">
        <label class="hint" style="display:flex;gap:8px;align-items:center">Alle Lüfter auf ${ui.select(['–', ...SPEED_PROFILES.slice(0, 3)], '–', 'Alle Lüfter', 'Lüfterkurve für alle gesetzt')}</label>
        <button class="btn small" data-arrange>Anordnen & umbenennen</button>
      </div>
    </div>
    <section>
      <h2 class="section-title">Lüfter & Pumpe</h2>
      <div class="rows">
        ${orderedRows((i) => { const f = fans[i]; return `<div class="fan-row ${i === state.fanSel ? 'sel' : ''}" data-i="${i}">
          ${fanSvg(f)}
          <span class="name">${esc(f.name)}<small>${esc(f.model)}</small></span>
          <span class="rpm">${f.rpm}<small class="u">U/min</small></span>
          <span class="temp" style="color:${heat(f.temp)}">${f.temp.toFixed(1)}<small class="u">°C</small></span>
          <span>${ui.select(SPEED_PROFILES, f.profile, `Lüfterkurve ${f.name}`, 'Lüfterkurve gespeichert', `data-fan-prof="${i}"`)}</span>
        </div>`; })}
      </div>
    </section>
    ${ui.side(`
      <h3>${esc(sel.name)}<span class="sub-t"> · ${esc(sel.profile)}</span></h3>
      ${curveSvg(state.curves[sel.profile], sel.temp)}
      <div class="legend"><span>20 °C</span><span>${sel.liquid ? 'Kühlmittel' : 'Sensor'}</span><span>90 °C</span></div>
      <div class="stats">
        <div class="stat"><b>${sel.rpm}</b><span>U/min</span></div>
        <div class="stat"><b style="color:${heat(sel.temp)}">${sel.temp.toFixed(1)}</b><span>°C</span></div>
        <div class="stat"><b>${pct(sel)} %</b><span>Leistung</span></div>
      </div>
      <div class="actions"><button class="btn primary" data-go-tool="Profile">Kurve bearbeiten</button></div>`)}`);
  bindFanSelect(renderHubFans);
  $('[data-arrange]').addEventListener('click', () => { arrange = true; renderHubFans(); });
  $$('[data-fan-prof]').forEach((s) => s.addEventListener('change', () => { fans[+s.dataset.fanProf].profile = s.value; state.fanSel = +s.dataset.fanProf; renderHubFans(); }));
  $$('[data-go-tool]').forEach((b) => b.addEventListener('click', () => go({ kind: 'tool', label: b.dataset.goTool })));
}

function bindFanSelect(rerender) {
  $$('#main .fan-row, #main .lrow[data-i]').forEach((row) => row.addEventListener('click', (e) => {
    if (e.target.closest('select, input, label')) return;
    const i = +row.dataset.i; if (state.fanSel !== i) { state.fanSel = i; rerender(); }
  }));
  $$('#main .fan-tile').forEach((b) => b.addEventListener('click', () => { state.fanSel = +b.dataset.fan; rerender(); }));
}

/* Hub: lighting -------------------------------------------------------- */
/* per-LED colours of a fan/pump (real UI: /api/color/getLedData + setLedData) */
const ledSel = new Set([0]);
const hubUi = { adv: false, tab: 'ov' };
function fanLeds(f) {
  const n = Math.min(f.leds || 24, 34);
  if (!Array.isArray(f.ledColors) || f.ledColors.length !== n) f.ledColors = Array(n).fill(f.color);
  return f.ledColors;
}
function ledRingHtml(f) {
  const cols = fanLeds(f), n = cols.length, r = 70;
  return `<svg width="190" height="190" viewBox="-90 -90 180 180" class="led-ring" role="group" aria-label="LEDs">
    <circle r="${r}" fill="none" stroke="rgba(255,255,255,.08)"/>
    ${cols.map((c, i) => { const a = (i / n) * Math.PI * 2 - Math.PI / 2, on = ledSel.has(i);
      return `<circle class="pled ${on ? 'sel' : ''}" data-pled="${i}" cx="${(Math.cos(a) * r).toFixed(1)}" cy="${(Math.sin(a) * r).toFixed(1)}" r="6.5" fill="${c}"/>`; }).join('')}
  </svg>`;
}
const ledRing = (n, color, sel = -1) => {
  const r = 70;
  return `<svg width="180" height="180" viewBox="-90 -90 180 180" class="led-ring" role="group" aria-label="LEDs">
    <circle r="${r}" fill="none" stroke="rgba(255,255,255,.08)"/>
    ${Array.from({ length: n }, (_, i) => { const a = (i / n) * Math.PI * 2 - Math.PI / 2; return `<circle class="led" data-led="${i}" cx="${(Math.cos(a) * r).toFixed(1)}" cy="${(Math.sin(a) * r).toFixed(1)}" r="6" fill="${color}" stroke="${i === sel ? '#fff' : 'rgba(0,0,0,.4)'}" stroke-width="${i === sel ? 2 : 1}" style="cursor:pointer"/>`; }).join('')}
  </svg>`;
};

function rgbDetailCard(item, opts = {}) {
  return `
    ${opts.noEffect ? '' : `<h3>${esc(item.name)}</h3>
    ${ui.set('Effekt', ui.select(RGB_MODES, item.rgb, 'Effekt', 'Effekt gespeichert'))}`}
    <div class="tabs" role="tablist">
      <button role="tab" data-tab="ov" aria-selected="true">Überschreiben</button>
      ${opts.timewarp ? '<button role="tab" data-tab="tw" aria-selected="false">Timewarp</button>' : ''}
      <button role="tab" data-tab="led" aria-selected="false">Pro LED</button>
      ${opts.probe ? '<button role="tab" data-tab="probe" aria-selected="false">Fühler</button>' : ''}
    </div>
    <div data-panel="ov">
      <div style="display:grid;gap:10px">
        <div class="field-row">Aktiv ${ui.toggle(false, 'Überschreiben aktiv')}</div>
        <div class="group-label">Farbverlauf nach Temperatur</div>
        <div class="swatches" style="justify-content:space-between">
          <span class="sw-col">${ui.color('#2f4bff', 'Startfarbe', 'big')}<span>30 °C</span></span>
          <span class="sw-col">${ui.color('#34d3e6', 'Mittlere Farbe', 'big')}<span>45 °C</span></span>
          <span class="sw-col">${ui.color('#ff2a2a', 'Endfarbe', 'big')}<span>60 °C</span></span>
        </div>
        <div class="field-row">Tempo ${ui.slider(1, 10, 4, 'Tempo')}</div>
      </div>
    </div>
    ${opts.timewarp ? `<div data-panel="tw" hidden><div style="display:grid;gap:10px">
      <div class="field-row">Aktiv ${ui.toggle(false, 'Timewarp aktiv')}</div>
      <div class="field-row">Farbe ${ui.color('#ffffff', 'Timewarp-Farbe')}</div>
      <div class="field-row">Richtung ${ui.seg([['1', 'Statisch'], ['2', '↻'], ['3', '↺']], '2', 'Richtung')}</div>
      <div class="field-row">Tempo ${ui.seg([['0', 'Langsam'], ['1', 'Mittel'], ['2', 'Schnell']], '1', 'Tempo')}</div>
    </div></div>` : ''}
    <div data-panel="led" hidden><div class="perled" data-perled>
      ${ledRingHtml(item)}
      <span class="small">Klick wählt eine LED · Strg/Shift mehrere · <a data-led-all>alle wählen</a></span>
      <div data-slots data-current="${fanLeds(item)[[...ledSel][0] ?? 0] || item.color}">${slotsHtml(fanLeds(item)[[...ledSel][0] ?? 0] || item.color)}</div>
      <div class="actions"><button class="btn primary" data-paint-apply>Auf gewählte LEDs</button><button class="btn" data-paint-apply-all>Auf alle LEDs</button></div>
    </div></div>
    ${opts.probe ? `<div data-panel="probe" hidden><div style="display:grid;gap:10px">
      <p>Färbt das Gerät nach einem Temperaturfühler statt nach Effekt.</p>
      <div class="field-row">Fühler ${ui.select(['Keiner', 'H170i Kühlmittel', 'Fühler 1 (Gehäuse)'], 'Keiner', 'Fühler')}</div>
      <div class="field-row">Min. ${ui.slider(20, 60, 30, 'Minimale Temperatur', ' °C')}</div>
      <div class="field-row">Max. ${ui.slider(30, 90, 60, 'Maximale Temperatur', ' °C')}</div>
    </div></div>` : ''}`;
}

let ledSelFan = -1;
function renderHubLight() {
  const d = dev('hub'), sel = fans[state.fanSel];
  if (ledSelFan !== state.fanSel) { ledSel.clear(); ledSel.add(0); ledSelFan = state.fanSel; }
  mount('hub-light', `
    ${head(d)}
    <div class="hero">${fanStrip(true)}</div>
    <section>
      <h2 class="section-title">Alle Geräte</h2>
      <div class="set-list">
        ${ui.set('Effekt für alle', ui.select(['–', ...RGB_MODES], '–', 'Effekt für alle', 'Effekt für alle gesetzt', 'data-hub-fx'))}
        ${ui.set('Helligkeit', ui.slider(0, 100, 49, 'Helligkeit', ' %'))}
      </div>
      <h2 class="section-title">Einzeln</h2>
      <div class="rows">
        ${fans.map((f, i) => `<div class="lrow ${i === state.fanSel ? 'sel' : ''}" data-i="${i}">
          <span class="swatch" style="background:${f.color};width:14px;height:14px;border-radius:50%"></span>
          <span class="name">${esc(f.name)}<small>${f.leds} LEDs</small></span>
          <span class="end">${esc(f.rgb)}</span>
        </div>`).join('')}
      </div>
    </section>
    ${ui.side(`
      <div class="paint-head"><span class="paint-chip" style="background:${sel.color}"></span><div><h3>${esc(sel.name)}</h3><span class="small">${sel.leds} LEDs · ${esc(sel.model)}</span></div></div>
      <div class="field-row">Effekt ${ui.select(['Pro LED', ...RGB_MODES], sel.rgb, 'Effekt', '', 'data-fan-fx')}</div>
      ${sel.rgb === 'Pro LED' ? '<p class="small">Jede LED hat ihre eigene Farbe – bearbeiten unter Erweitert › Pro LED.</p>' : sel.rgb === 'Statisch'
        ? paintCard({ title: 'Farbe', color: sel.color, scopes: [['0', 'Dieser Lüfter'], ['2', 'Alle']], scope: '0' }).replace('class="paint-head"', 'class="paint-head" hidden')
        : effectCard(sel.rgb).replace(/<div class="fx-head">[\s\S]*?<\/div>/, '').replace('<p class="small fx-hint">Einzelne Tasten färben: Effekt „Benutzerdefiniert“ wählen.</p>', '')}
      <details class="adv" ${hubUi.adv ? 'open' : ''}><summary>Erweitert</summary><div>${rgbDetailCard(sel, { timewarp: !sel.pump, probe: true, noEffect: true })}</div></details>`)}`);
  bindFanSelect(renderHubLight);
  bindLedRing();
  const side = $('#main .side');
  // live effects on every single LED of every fan; Spinner/Kreis run around each fan
  const fxOf = (el) => { const f = fans[+el.closest('.fan-tile').dataset.fan]; return f && f.rgb !== 'Statisch' && f.rgb !== 'Pro LED' ? f.rgb : null; };
  runEffect($('#main .fan-strip'), '.fled', fxOf, (el, c) => el.setAttribute('fill', c), { localTo: '.ring' });
  // list swatch follows the first LED of each fan
  runEffect($('#main .fan-strip'), '.fan-tile', (el) => fxOf(el.querySelector('.fled')), (el, c) => {
    const sw = $(`#main .lrow[data-i="${el.dataset.fan}"] .swatch`); if (sw) sw.style.background = c;
  });
  $('[data-hub-fx]').addEventListener('change', (e) => {
    if (e.target.value === '–') return;
    fans.forEach((f) => (f.rgb = e.target.value)); renderHubLight(); renderNav();
  });
  // keep "Erweitert" + selected tab across re-renders
  const adv = $('#main details.adv');
  adv?.addEventListener('toggle', () => (hubUi.adv = adv.open));
  $$('#main details.adv .tabs button').forEach((b) => b.addEventListener('click', () => (hubUi.tab = b.dataset.tab)));
  $(`#main details.adv .tabs button[data-tab="${hubUi.tab}"]`)?.click();
  // per-LED editing
  const pl = $('[data-perled]');
  if (pl) {
    $$('[data-pled]', pl).forEach((c) => c.addEventListener('click', (e) => {
      const i = +c.dataset.pled;
      if (e.ctrlKey || e.metaKey || e.shiftKey) ledSel.has(i) ? ledSel.delete(i) : ledSel.add(i); else { ledSel.clear(); ledSel.add(i); }
      $$('[data-pled]', pl).forEach((x) => x.classList.toggle('sel', ledSel.has(+x.dataset.pled)));
    }));
    $('[data-led-all]', pl)?.addEventListener('click', () => { fanLeds(sel).forEach((_, i) => ledSel.add(i)); $$('[data-pled]', pl).forEach((x) => x.classList.add('sel')); });
    bindPaintCard(pl, (c, scope) => {
      const cols = fanLeds(sel);
      (scope === 'all' ? cols.map((_, i) => i) : [...ledSel]).forEach((i) => (cols[i] = c));
      sel.rgb = 'Pro LED';
      toast(scope === 'all' ? 'Alle LEDs eingefärbt' : `${ledSel.size} LED${ledSel.size === 1 ? '' : 's'} eingefärbt`);
      renderHubLight(); renderNav();
    });
  }
  $('[data-fan-fx]').addEventListener('change', (e) => { sel.rgb = e.target.value; renderHubLight(); renderNav(); });
  if (sel.rgb === 'Statisch') {
    bindPaintCard(side, (c, scope) => { (scope === '2' ? fans : [sel]).forEach((f) => { f.color = c; f.rgb = 'Statisch'; }); toast('Farbe angewendet'); renderHubLight(); });
  } else bindEffectCard(side);
}

function bindLedRing() {
  $$('#main .led').forEach((l) => l.addEventListener('click', () => {
    $$('#main .led').forEach((x) => { x.setAttribute('stroke', 'rgba(0,0,0,.4)'); x.setAttribute('stroke-width', 1); });
    l.setAttribute('stroke', '#fff'); l.setAttribute('stroke-width', 2);
  }));
}

/* Device settings page (shared) ---------------------------------------- */
function renderDeviceSettings(d, rows, extra = '') {
  mount(`${d.id}-device`, `
    ${head(d)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">Gerät</h2>
      <div class="set-list">${rows}</div>
      ${extra}
      <p class="hint" style="padding:16px 14px 0">Fehlt eine Einstellung? <a data-classic style="color:var(--text-2)">In klassischer Ansicht öffnen</a></p>
    </section>`);
}

function renderHubDevice() {
  const d = dev('hub');
  renderDeviceSettings(d, [
    ui.set('Firmware', `<span class="ro">${d.fw}</span>`),
    ui.set('Helligkeit', ui.slider(0, 100, 49, 'Helligkeit', ' %')),
    ui.set('RGB-Cluster', ui.toggle(true, 'RGB-Cluster'), 'Effekte laufen synchron über mehrere Geräte'),
    ui.set('OpenRGB', ui.toggle(false, 'OpenRGB'), 'Beleuchtung an OpenRGB übergeben'),
    ui.set('Temperaturfühler', ui.select(['Keiner', 'H170i Kühlmittel', 'Fühler 1 (Gehäuse)'], 'H170i Kühlmittel', 'Temperaturfühler'), 'Quelle für Lüfterkurven')
  ].join(''));
}

/* Memory --------------------------------------------------------------- */
const ramModules = [
  { name: 'Dominator Platinum RGB 1', sku: 'CMT64GX5M2B6400C32', ddr: 'DDR5', temp: 44.8, rgb: 'Kreis', color: '#d58cff', leds: 12 },
  { name: 'Dominator Platinum RGB 2', sku: 'CMT64GX5M2B6400C32', ddr: 'DDR5', temp: 43.8, rgb: 'Kreis', color: '#d58cff', leds: 12 }
];
let ramSel = 0;
function ramArt() {
  return `<svg width="380" height="150" viewBox="0 0 380 150" aria-label="Arbeitsspeicher" style="overflow:visible">
    ${ramModules.map((m, i) => `<g class="ram-stick" data-ram="${i}" style="cursor:pointer" transform="translate(${60 + i * 150} 0)">
      <rect class="zone ${i === ramSel ? 'sel' : ''}" x="0" y="0" width="110" height="146" rx="6" fill="rgba(255,255,255,.02)" stroke="var(--line-art)" stroke-width="1.5"/>
      <rect x="10" y="8" width="90" height="16" rx="3" fill="${m.color}" opacity=".85"/>
      ${Array.from({ length: 4 }, (_, k) => `<rect x="18" y="${40 + k * 22}" width="74" height="14" rx="2" fill="none" stroke="rgba(255,255,255,.15)"/>`).join('')}
      <text x="55" y="140" text-anchor="middle" fill="var(--muted)" font-size="11">${i === 0 ? 'A2' : 'B2'}</text>
    </g>`).join('')}
  </svg>`;
}
/* Memory lighting: every LED of every module individually.
   Real implementation: per-LED colours via POST /api/color/setLedData per module
   (channelId = module), effect via /api/color, brightness via /api/brightness/gradual. */
const ramLeds = ramModules.map((m) => Array.from({ length: m.leds }, (_, i) => (i < 6 ? '#d58cff' : '#34d3e6')));
const ramSelLeds = new Set(['0:0', '0:1', '0:2']);
let ramEffect = 'Pro LED', ramFill = 'solid', ramPaint = null;
const ramPalette = ['#ffffff', '#ff2a2a', '#ff8a2a', '#ffd24a', '#3bd16f', '#34d3e6', '#2f4bff', '#d58cff', '#ff4fa3'];

function ramLedArt() {
  const W = 620, LED = 40, GAP = 6;
  return `<svg class="ram-art" width="${W}" height="${ramModules.length * 120}" viewBox="0 0 ${W} ${ramModules.length * 120}" aria-label="Arbeitsspeicher-LEDs" style="max-width:100%;height:auto;touch-action:none">
    ${ramModules.map((m, mi) => {
      const y = mi * 120, x0 = (W - (m.leds * (LED + GAP) - GAP)) / 2;
      return `<g transform="translate(0 ${y})">
        <text x="0" y="14" fill="var(--muted)" font-size="12">${esc(m.name)} · ${mi === 0 ? 'A2' : 'B2'}</text>
        <rect x="${x0 - 14}" y="22" width="${m.leds * (LED + GAP) - GAP + 28}" height="84" rx="8" fill="rgba(255,255,255,.02)" stroke="var(--line-art)" stroke-width="1.5"/>
        <path d="M${x0 - 14} 76h${m.leds * (LED + GAP) - GAP + 28}" stroke="rgba(255,255,255,.12)"/>
        ${Array.from({ length: 8 }, (_, k) => `<rect x="${x0 + 20 + k * ((m.leds * (LED + GAP) - 60) / 8)}" y="84" width="${(m.leds * (LED + GAP) - 120) / 8}" height="12" rx="2" fill="none" stroke="rgba(255,255,255,.1)"/>`).join('')}
        ${ramLeds[mi].map((c, li) => { const sel = ramSelLeds.has(`${mi}:${li}`); return `
          <g class="ram-led ${sel ? 'sel' : ''}" data-led="${mi}:${li}">
            <rect x="${x0 + li * (LED + GAP)}" y="32" width="${LED}" height="34" rx="5" fill="${c}" opacity="${ramEffect === 'Aus' ? .08 : .92}"/>
            <rect class="ring" x="${x0 + li * (LED + GAP) - 3}" y="29" width="${LED + 6}" height="40" rx="7" fill="none"/>
          </g>`; }).join('')}
      </g>`;
    }).join('')}
  </svg>`;
}

function renderRamLight() {
  const d = dev('ram');
  const n = ramSelLeds.size, first = [...ramSelLeds][0];
  const firstColor = first ? ramLeds[+first.split(':')[0]][+first.split(':')[1]] : '#ffffff';
  const custom = ramEffect === 'Pro LED';
  mount('ram-light', `
    ${head(d)}
    <div class="hero">
      ${ramLedArt()}
      <div class="hero-actions">
        <button class="btn small" data-ramsel="all">Alle LEDs</button>
        ${ramModules.map((m, i) => `<button class="btn small" data-ramsel="m${i}">Nur ${i === 0 ? 'A2' : 'B2'}</button>`).join('')}
        <button class="btn small" data-ramsel="none">Auswahl aufheben</button>
      </div>
      <span class="hint">Klicken wählt eine LED · Ziehen oder Strg/Shift wählt mehrere</span>
    </div>
    <section>
      <h2 class="section-title">Alle Module</h2>
      <div class="set-list">
        ${ui.set('Effekt', ui.select(['Pro LED', ...RGB_MODES], ramEffect, 'Effekt', 'Effekt gesetzt', 'data-ram-effect'), custom ? 'Jede LED hat ihre eigene Farbe' : 'Die LED-Farben bleiben gespeichert, solange ein Effekt läuft')}
        ${ui.set('Helligkeit', ui.slider(0, 100, 44, 'Helligkeit', ' %'))}
      </div>
    </section>
    ${ui.side(`
      ${custom ? `
        <div class="field-row">Füllung ${ui.seg([['solid', 'Einfarbig'], ['grad', 'Verlauf']], ramFill, 'Füllung')}</div>
        ${ramFill === 'solid'
          ? paintCard({ title: n ? `${n} LED${n === 1 ? '' : 's'} gewählt` : 'Keine LED gewählt', sub: 'Pro LED', color: firstColor, applyLabel: 'Auf Auswahl anwenden' })
          : `<h3>${n ? `${n} LED${n === 1 ? '' : 's'} gewählt` : 'Keine LED gewählt'}</h3>
             <div class="field-row">Von ${ui.color('#2f4bff', 'Verlauf Start', 'big')} nach ${ui.color('#ff2a2a', 'Verlauf Ende', 'big')}</div>
             <button class="btn primary paint-apply" data-ram-apply ${n ? '' : 'disabled'}>Verlauf auf Auswahl anwenden</button>`}
        <details><summary>Farbe pro Temperatur</summary><div>
          <p class="small">Färbt die Module nach ihrer Temperatur statt nach festen Farben.</p>
          <div class="field-row">Aktiv ${ui.toggle(false, 'Temperaturfarbe')}</div>
          <div class="swatches" style="justify-content:space-between">
            <span class="sw-col">${ui.color('#2f4bff', 'Kalt')}<span>35 °C</span></span>
            <span class="sw-col">${ui.color('#ffd24a', 'Warm')}<span>45 °C</span></span>
            <span class="sw-col">${ui.color('#ff2a2a', 'Heiß')}<span>55 °C</span></span>
          </div></div></details>
        <div class="actions"><button class="btn" data-fb-btn="LED-Farben gespeichert">Speichern</button></div>`
      : effectCard(ramEffect).replace('Einzelne Tasten färben: Effekt „Benutzerdefiniert“ wählen.', 'Einzelne LEDs färben: Effekt „Pro LED“ wählen.')}`)}`);
  if (!custom) {
    bindEffectCard($('#main .side'));
    runEffect($('.ram-art'), '.ram-led', ramEffect, (el, c) => el.firstElementChild.setAttribute('fill', c));
  } else stopEffect();

  // selection: click, ctrl/shift-add, drag to paint selection
  const art = $('.ram-art');
  const setSel = (id, add) => { if (!add) ramSelLeds.clear(); ramSelLeds.add(id); };
  art.addEventListener('pointerdown', (e) => {
    const g = e.target.closest('.ram-led'); if (!g) return;
    const id = g.dataset.led, add = e.ctrlKey || e.metaKey || e.shiftKey;
    if (add && ramSelLeds.has(id)) { ramSelLeds.delete(id); ramPaint = 'remove'; } else { setSel(id, add); ramPaint = 'add'; }
    art.setPointerCapture(e.pointerId); paintSel();
  });
  art.addEventListener('pointermove', (e) => {
    if (!ramPaint) return;
    const el = document.elementFromPoint(e.clientX, e.clientY)?.closest('.ram-led'); if (!el) return;
    ramPaint === 'add' ? ramSelLeds.add(el.dataset.led) : ramSelLeds.delete(el.dataset.led); paintSel();
  });
  const end = () => { if (ramPaint) { ramPaint = null; renderRamLight(); } };
  art.addEventListener('pointerup', end); art.addEventListener('pointercancel', end);
  function paintSel() { $$('.ram-led', art).forEach((g) => g.classList.toggle('sel', ramSelLeds.has(g.dataset.led))); }

  $$('[data-ramsel]').forEach((b) => b.addEventListener('click', () => {
    const v = b.dataset.ramsel; ramSelLeds.clear();
    ramModules.forEach((m, mi) => { if (v === 'all' || v === `m${mi}`) for (let i = 0; i < m.leds; i++) ramSelLeds.add(`${mi}:${i}`); });
    renderRamLight();
  }));
  $('[data-ram-effect]').addEventListener('change', (e) => { ramEffect = e.target.value; renderRamLight(); renderNav(); });
  $('#main .side .seg')?.addEventListener('segchange', (e) => { ramFill = e.detail; renderRamLight(); });
  const applyRam = (picks) => {
    if (!ramSelLeds.size) return toast('Erst LEDs auswählen');
    const ids = [...ramSelLeds].sort((a, b) => { const [am, al] = a.split(':').map(Number), [bm, bl] = b.split(':').map(Number); return am - bm || al - bl; });
    const lerp = (a, b, t) => { const p = (h) => [1, 3, 5].map((k) => parseInt(h.slice(k, k + 2), 16)); const A = p(a), B = p(b); return '#' + A.map((v, k) => Math.round(v + (B[k] - v) * t).toString(16).padStart(2, '0')).join(''); };
    ids.forEach((id, k) => { const [mi, li] = id.split(':').map(Number); ramLeds[mi][li] = picks.length === 1 ? picks[0] : lerp(picks[0], picks[1], ids.length > 1 ? k / (ids.length - 1) : 0); });
    toast(`${ids.length} LED${ids.length === 1 ? '' : 's'} eingefärbt`); renderRamLight();
  };
  if (custom && ramFill === 'solid') bindPaintCard($('#main .side'), (c) => applyRam([c]));
  $('[data-ram-apply]')?.addEventListener('click', () => applyRam($$('#main .side .field-row .cpick input').slice(0, 2).map((x) => x.value)));
  $$('[data-fb-btn]').forEach((b) => b.addEventListener('click', () => toast(b.dataset.fbBtn)));
}
function renderRamModules() {
  const d = dev('ram');
  mount('ram-modules', `
    ${head(d)}
    <div class="hero">${ramArt()}</div>
    <section style="grid-column:1/-1">
      <h2 class="section-title">Module</h2>
      <div class="rows">${ramModules.map((m, i) => `<div class="lrow" style="grid-template-columns:22px 1fr auto auto auto;cursor:default">
        <span class="hint">${i === 0 ? 'A2' : 'B2'}</span>
        <span class="name">${esc(m.name)}<small>${m.sku}</small></span>
        <span class="end">${m.ddr}</span><span class="end">32 GB · 6400 MT/s</span>
        <span class="end" style="color:${heat(m.temp)}">${m.temp.toFixed(1)}<small class="u">°C</small></span></div>`).join('')}</div>
    </section>`);
  $$('#main [data-ram]').forEach((g) => g.addEventListener('click', () => { ramSel = +g.dataset.ram; }));
}
function renderRamDevice() {
  renderDeviceSettings(dev('ram'), [
    ui.set('Helligkeit', ui.slider(0, 100, 44, 'Helligkeit', ' %')),
    ui.set('RGB-Cluster', ui.toggle(true, 'RGB-Cluster')),
    ui.set('OpenRGB', ui.toggle(false, 'OpenRGB'))
  ].join(''));
}

/* PSU ------------------------------------------------------------------ */
const psu = { watts: 412, temp: 41.2, rpm: 0, rails: [['12 V', 12.05, 31.2, 376], ['5 V', 5.01, 4.8, 24], ['3,3 V', 3.32, 3.6, 12]] };
function renderPsuPower() {
  const d = dev('psu');
  mount('psu-power', `
    ${head(d)}
    <div class="hero">
      <div style="display:grid;justify-items:center;gap:6px">
        <div class="power-big" data-live="psuw">${psu.watts}<small>W</small></div>
        <div class="hint">Ausgangsleistung · ${Math.round((psu.watts / 1500) * 100)} % von 1500 W</div>
      </div>
    </div>
    <section>
      <h2 class="section-title">Schienen</h2>
      <div class="rail-row hint"><span></span><span>Spannung</span><span>Strom</span><span>Leistung</span></div>
      ${psu.rails.map(([n, v, a, w]) => `<div class="rail-row">
        <span>${n}</span>
        <span class="big">${v.toFixed(2)}<small class="u">V</small></span>
        <span class="big">${a.toFixed(1)}<small class="u">A</small><div class="bar"><i style="width:${Math.min(100, a / 0.8)}%"></i></div></span>
        <span class="big">${w}<small class="u">W</small><div class="bar"><i style="width:${(w / 1500) * 100}%"></i></div></span>
      </div>`).join('')}
    </section>
    ${ui.side(`<h3>Zustand</h3>
      <div class="stats" style="border:0;padding:0">
        <div class="stat"><b style="color:${heat(psu.temp)}">${psu.temp.toFixed(1)}</b><span>°C</span></div>
        <div class="stat"><b>${psu.rpm || '–'}</b><span>U/min</span></div>
        <div class="stat"><b>94 %</b><span>Effizienz</span></div>
      </div>
      <p class="small">Der Lüfter steht im leisen Modus bis etwa 40 % Last.</p>`)}`);
}
function renderPsuFan() {
  renderDeviceSettings(dev('psu'), [
    ui.set('Lüftermodus', ui.select(['Leise', 'Ausgewogen', 'Leistung', 'Fest 50 %', 'Fest 100 %'], 'Leise', 'Lüftermodus', 'Lüftermodus gespeichert')),
    ui.set('Drehzahl', `<span class="ro">steht (passiv)</span>`)
  ].join(''));
}
