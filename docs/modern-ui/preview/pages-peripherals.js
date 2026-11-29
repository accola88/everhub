/* Keyboards, mice, headsets, mousepads, controllers */

/* Shared: key/button assignment card ---------------------------------- */
const ASSIGN_TYPES = [['0', 'Keine'], ['1', 'Medien'], ['3', 'Tastatur'], ['9', 'Maus'], ['2', 'DPI'], ['8', 'Sniper'], ['10', 'Makro'], ['11', 'Profil wechseln'], ['23', 'Globales Profil']];
const ASSIGN_VALUES = {
  0: ['–'], 2: ['–'], 8: ['–'],
  1: ['Play/Pause', 'Weiter', 'Zurück', 'Stopp', 'Lauter', 'Leiser', 'Stumm'],
  3: ['A', 'B', 'C', 'Esc', 'Tab', 'Enter', 'F13', 'F14', 'F15', 'Strg', 'Alt'],
  9: ['Linksklick', 'Rechtsklick', 'Mittelklick', 'Vor', 'Zurück'],
  10: ['Build-Makro', 'Discord stumm'], 11: ['Nächstes Profil'], 23: ['Gaming', 'Arbeit']
};
function assignCard(name, opts = {}) {
  const t = opts.type || '0';
  return `
    <h3>${esc(name)}</h3>
    <div class="field-row">Standardfunktion ${ui.toggle(t === '0', 'Standardfunktion', 'Gespeichert')}</div>
    <div class="field-row">Aktion ${ui.select(ASSIGN_TYPES, t, 'Aktion', 'Aktion gewählt', 'data-assign-type')}</div>
    <div class="field-row">Wert <span data-assign-val>${ui.select(ASSIGN_VALUES[t], ASSIGN_VALUES[t][0], 'Wert', 'Wert gewählt')}</span></div>
    <details><summary>Erweitert</summary><div>
      <div class="field-row">Gedrückt halten ${ui.toggle(false, 'Gedrückt halten')}</div>
      <div class="field-row">Beim Loslassen ${ui.toggle(false, 'Beim Loslassen')}</div>
      ${opts.modifier ? `<div class="field-row">Modifier ${ui.select(['Keiner', 'Strg', 'Shift', 'Alt', 'Win'], 'Keiner', 'Modifier')}</div>
      <div class="field-row">Original behalten ${ui.toggle(false, 'Original behalten')}</div>` : ''}
    </div></details>
    <div class="actions"><button class="btn primary" data-save-assign>Speichern</button><button class="btn" data-reset-assign>Zurücksetzen</button></div>`;
}
function bindAssignCard() {
  const ts = $('[data-assign-type]');
  ts?.addEventListener('change', () => { const v = ts.value; $('[data-assign-val]').innerHTML = ui.select(ASSIGN_VALUES[v] || ['–'], (ASSIGN_VALUES[v] || ['–'])[0], 'Wert'); });
  $('[data-save-assign]')?.addEventListener('click', () => toast('Belegung gespeichert'));
  $('[data-reset-assign]')?.addEventListener('click', () => toast('Auf Standard zurückgesetzt'));
}

/* Keyboard -------------------------------------------------------------- */
const kbState = { rgb: 'Benutzerdefiniert', dial: 'Lautstärke', sel: new Set(['Esc']), colorProfile: 'default', colors: {} };
const K = (l, w = 1, cls = '', h = 1) => ({ l, w, cls, h });
const GAP = (w = 1) => ({ l: '', w, cls: 'gap' });
const KB = {
  macro: [[K('G1')], [K('G2')], [K('G3')], [K('G4')], [K('G5')], [K('G6')]],
  main: [
    [K('Esc'), GAP(1), K('F1'), K('F2'), K('F3'), K('F4'), GAP(.5), K('F5'), K('F6'), K('F7'), K('F8'), GAP(.5), K('F9'), K('F10'), K('F11'), K('F12')],
    [K('^'), K('1'), K('2'), K('3'), K('4'), K('5'), K('6'), K('7'), K('8'), K('9'), K('0'), K('ß'), K('´'), K('⌫', 2)],
    [K('Tab', 1.5), K('Q'), K('W'), K('E'), K('R'), K('T'), K('Z'), K('U'), K('I'), K('O'), K('P'), K('Ü'), K('+'), GAP(.25), K('Enter', 1.25, '', 2)],
    [K('Caps', 1.75), K('A'), K('S'), K('D'), K('F'), K('G'), K('H'), K('J'), K('K'), K('L'), K('Ö'), K('Ä'), K('#')],
    [K('Shift', 1.25), K('<'), K('Y'), K('X'), K('C'), K('V'), K('B'), K('N'), K('M'), K(','), K('.'), K('-'), K('Shift ', 2.75)],
    [K('Strg', 1.25), K('Win', 1.25), K('Alt', 1.25), K('', 6.25), K('AltGr', 1.25), K('Fn', 1.25), K('Menü', 1.25), K('Strg ', 1.25)]
  ],
  nav: [[K('Druck'), K('Rollen'), K('Pause')], [K('Einfg'), K('Pos1'), K('Bild↑')], [K('Entf'), K('Ende'), K('Bild↓')], [GAP(3)], [GAP(), K('↑'), GAP()], [K('←'), K('↓'), K('→')]],
  num: [[K('Stop'), K('Zurück'), K('Play'), K('Weiter')], [K('Num'), K('/ '), K('* '), K('- ')], [K('7 '), K('8 '), K('9 '), K('+ ', 1, '', 2)], [K('4 '), K('5 '), K('6 ')], [K('1 '), K('2 '), K('3 '), K('↵ ', 1, '', 2)], [K('0 ', 2), K(', ')]]
};
/* Keyboard layouts. In the real UI the key rows come from the device's layout data
   (database/keyboard/<model>-<layout>.json), so every layout the backend knows is drawn
   correctly. Here a few common layouts are defined to show ISO vs ANSI shapes. */
const split = (s) => s.split(' ');
const KB_LAYOUTS = {
  DE: { name: 'Deutsch (QWERTZ)', iso: true, r1: split('^ 1 2 3 4 5 6 7 8 9 0 ß ´'), r2: split('Q W E R T Z U I O P Ü +'), r3: split('A S D F G H J K L Ö Ä #'), r4: split('< Y X C V B N M , . -'), lang: 'de' },
  US: { name: 'English US (ANSI)', iso: false, r1: split('` 1 2 3 4 5 6 7 8 9 0 - ='), r2: split('Q W E R T Y U I O P [ ] \\'), r3: split("A S D F G H J K L ; '"), r4: split('Z X C V B N M , . /'), lang: 'en' },
  UK: { name: 'English UK', iso: true, r1: split('` 1 2 3 4 5 6 7 8 9 0 - ='), r2: split('Q W E R T Y U I O P [ ]'), r3: split("A S D F G H J K L ; ' #"), r4: split('\\ Z X C V B N M , . /'), lang: 'en' },
  FR: { name: 'Français (AZERTY)', iso: true, r1: split('² & é " \' ( - è _ ç à ) ='), r2: split('A Z E R T Y U I O P ^ $'), r3: split('Q S D F G H J K L M ù *'), r4: split('< W X C V B N , ; : !'), lang: 'en' },
  NO: { name: 'Nordisch (SE/FI/NO/DK)', iso: true, r1: split('§ 1 2 3 4 5 6 7 8 9 0 + ´'), r2: split('Q W E R T Y U I O P Å ¨'), r3: split("A S D F G H J K L Ö Ä '"), r4: split('< Z X C V B N M , . -'), lang: 'en' },
  ES: { name: 'Español', iso: true, r1: split('º 1 2 3 4 5 6 7 8 9 0 \' ¡'), r2: split('Q W E R T Y U I O P ` +'), r3: split('A S D F G H J K L Ñ ´ Ç'), r4: split('< Z X C V B N M , . -'), lang: 'en' },
  IT: { name: 'Italiano', iso: true, r1: split('\\ 1 2 3 4 5 6 7 8 9 0 \' ì'), r2: split('Q W E R T Y U I O P è +'), r3: split('A S D F G H J K L ò à ù'), r4: split('< Z X C V B N M , . -'), lang: 'en' }
};
kbState.layout = 'DE';
function applyLayout(id) {
  const L = KB_LAYOUTS[id]; kbState.layout = id;
  const keys = (arr) => arr.map((l) => K(l));
  const fnRow = KB.main[0];
  const mods = L.lang === 'de'
    ? [K('Strg', 1.25), K('Win', 1.25), K('Alt', 1.25), K('', 6.25), K('AltGr', 1.25), K('Fn', 1.25), K('Menü', 1.25), K('Strg ', 1.25)]
    : [K('Strg', 1.25), K('Win', 1.25), K('Alt', 1.25), K('', 6.25), K(L.iso ? 'AltGr' : 'Alt ', 1.25), K('Fn', 1.25), K('Menü', 1.25), K('Strg ', 1.25)];
  KB.main = L.iso ? [
    fnRow,
    [...keys(L.r1), K('⌫', 2)],
    [K('Tab', 1.5), ...keys(L.r2), GAP(.25), K('Enter', 1.25, '', 2)],
    [K('Caps', 1.75), ...keys(L.r3)],
    [K('Shift', 1.25), ...keys(L.r4), K('Shift ', 2.75)],
    mods
  ] : [
    fnRow,
    [...keys(L.r1), K('⌫', 2)],
    [K('Tab', 1.5), ...keys(L.r2.slice(0, -1)), K(L.r2.at(-1), 1.5)],
    [K('Caps', 1.75), ...keys(L.r3), K('Enter', 2.25)],
    [K('Shift', 2.25), ...keys(L.r4), K('Shift ', 2.75)],
    mods
  ];
}
// English legends for modifier/navigation keys on non-German layouts
const KEY_EN = { 'Strg': 'Ctrl', 'Strg ': 'Ctrl', 'Druck': 'PrtSc', 'Rollen': 'ScrLk', 'Pause': 'Pause', 'Einfg': 'Ins', 'Pos1': 'Home', 'Bild↑': 'PgUp', 'Entf': 'Del', 'Ende': 'End', 'Bild↓': 'PgDn' };

// zones above the keys (K100): profile, control wheel, lock, logo, mute, volume wheel, light bar
const KB_TOP = { left: ['Profil', 'Sperre'], logo: 'Logo', right: ['Stumm', 'Lautstärkerad'] };
// K100 light edge: 22 LEDs on top, 11 down each side (from database/keyboard/k100*.json)
const LED_TOP = Array.from({ length: 22 }, (_, i) => `Oben ${i + 1}`);
const LED_LEFT = Array.from({ length: 11 }, (_, i) => `Links ${i + 1}`);
const LED_RIGHT = Array.from({ length: 11 }, (_, i) => `Rechts ${i + 1}`);
const LIGHTBAR = [...LED_TOP, ...LED_LEFT, ...LED_RIGHT];
const kbRowsOf = (id) => {
  if (LIGHTBAR.includes(id)) return LIGHTBAR;
  if ([...KB_TOP.left, 'Drehrad', KB_TOP.logo, ...KB_TOP.right].includes(id)) return [...KB_TOP.left, 'Drehrad', KB_TOP.logo, ...KB_TOP.right];
  for (const b of Object.values(KB)) for (const r of b) if (r.some((k) => k.l === id)) return r.filter((k) => k.cls !== 'gap').map((k) => k.l);
  return [id];
};
const kbAllIds = () => [...Object.values(KB).flat(2).filter((k) => k.cls !== 'gap').map((k) => k.l), ...KB_TOP.left, 'Drehrad', KB_TOP.logo, ...KB_TOP.right, ...LIGHTBAR];
function kbDefaultColor(l) {
  if (['W', 'A', 'S', 'D'].includes(l)) return '#ff3b3b';
  if (l === 'Esc' || l === 'Logo') return '#3bd16f';
  if (l.startsWith('Shift')) return '#f2d03b';
  if (['Stumm', 'Lautstärkerad'].includes(l)) return '#ffffff';
  return '#34d3e6';
}
const kbColor = (l) => kbState.colors[l] || kbDefaultColor(l);
// symbols instead of written key names (name stays as tooltip)
const KI = (d, vb = '0 0 24 24') => `<svg class="ki" viewBox="${vb}" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
const KEY_SYMBOL = {
  'Profil': KI('<circle cx="12" cy="8" r="3.5"/><path d="M5 20c1-4 4-6 7-6s6 2 7 6"/>'),
  'Sperre': KI('<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>'),
  'Stumm': KI('<path d="M4 9h4l5-4v14l-5-4H4z"/><path d="M17 9l4 6M21 9l-4 6"/>'),
  'Stop': KI('<rect x="6" y="6" width="12" height="12" rx="1.5"/>'),
  'Zurück': KI('<path d="M19 6l-8 6 8 6zM6 6v12"/>'),
  'Play': KI('<path d="M5 6l8 6-8 6zM16 6v12M20 6v12"/>'),
  'Weiter': KI('<path d="M5 6l8 6-8 6zM18 6v12"/>'),
  'Win': KI('<rect x="4" y="4" width="7" height="7"/><rect x="13" y="4" width="7" height="7"/><rect x="4" y="13" width="7" height="7"/><rect x="13" y="13" width="7" height="7"/>'),
  'Menü': KI('<path d="M5 7h14M5 12h14M5 17h14"/>'),
  'Tab': KI('<path d="M4 12h14M14 8l4 4-4 4M20 6v12"/>'),
  'Caps': KI('<path d="M12 4l7 8h-4v4H9v-4H5z"/><path d="M9 20h6"/>'),
  'Shift': KI('<path d="M12 4l8 9h-4.5v7h-7v-7H4z"/>'),
  'Shift ': KI('<path d="M12 4l8 9h-4.5v7h-7v-7H4z"/>'),
  'Enter': '<span class="key-stack">' + KI('<path d="M19 5v7a3 3 0 0 1-3 3H6"/><path d="M10 11l-4 4 4 4"/>') + '<small>Enter</small></span>',
  '↵ ': '<span class="key-stack">' + KI('<path d="M19 5v7a3 3 0 0 1-3 3H6"/><path d="M10 11l-4 4 4 4"/>') + '<small>Enter</small></span>',
  '⌫': KI('<path d="M21 6H9l-6 6 6 6h12z"/><path d="M12 10l4 4M16 10l-4 4"/>'),
  'Entf': 'Entf',
  'Einfg': 'Einfg',
  'Pos1': 'Pos 1',
  'Ende': 'Ende',
  'Bild↑': 'Bild↑',
  'Bild↓': 'Bild↓',
  'Druck': 'Dru',
  'Pause': 'Pau',
  '↑': KI('<path d="M12 19V5M6 11l6-6 6 6"/>'), '↓': KI('<path d="M12 5v14M6 13l6 6 6-6"/>'),
  '←': KI('<path d="M19 12H5M11 6l-6 6 6 6"/>'), '→': KI('<path d="M5 12h14M13 6l6 6-6 6"/>'),
  'Rollen': 'Rol',
  'Num': KI('<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M10 9l2-1.5V16"/>')
};
const keyLabel = (l) => ((KB_LAYOUTS[kbState.layout].lang !== 'de' && KEY_EN[l]) ? esc(KEY_EN[l]) : (KEY_SYMBOL[l] || esc(l.trim())));
function keyboardArt(mode) {
  // grid in quarter-key columns so keys can span two rows (numpad +/Enter, ISO Enter)
  const block = (rows) => {
    const occ = new Set(); let html = '', maxc = 0;
    rows.forEach((r, ri) => {
      let c = 0;
      r.forEach((k) => {
        while (occ.has(`${ri}:${c}`)) c++;
        const span = Math.round(k.w * 4), h = k.h || 1;
        if (k.cls !== 'gap') html += `<button class="key ${kbState.sel.has(k.l) ? 'sel' : ''}" data-key="${esc(k.l)}" title="${esc(k.l.trim())}" aria-label="${esc(k.l.trim())}" style="grid-column:${c + 1}/span ${span};grid-row:${ri + 1}/span ${h};${mode === 'light' ? `--kc:${kbColor(k.l)}` : ''}">${keyLabel(k.l)}</button>`;
        for (let rr = 0; rr < h; rr++) for (let cc = 0; cc < span; cc++) occ.add(`${ri + rr}:${c + cc}`);
        c += span; maxc = Math.max(maxc, c);
      });
    });
    return `<div class="kb-grid" style="grid-template-columns:repeat(${maxc}, calc((var(--u) + 5px) / 4));grid-template-rows:repeat(${rows.length}, calc(var(--u) + 5px))">${html}</div>`;
  };
  const zone = (id, cls = '', label = null) => `<button class="key ${cls} ${kbState.sel.has(id) ? 'sel' : ''}" data-key="${esc(id)}" title="${esc(id)}" aria-label="${esc(id)}" style="${mode === 'light' ? `--kc:${kbColor(id)}` : ''}">${label === null ? keyLabel(id) : esc(label)}</button>`;
  const led = (id) => `<button class="lb-seg ${kbState.sel.has(id) ? 'sel' : ''}" data-key="${id}" title="Lichtleiste · ${id}" aria-label="Lichtleiste ${id}" style="--kc:${mode === 'light' ? kbColor(id) : 'rgba(255,255,255,.2)'}"></button>`;
  return `<div class="kb">
    <div class="kb-lightbar" role="group" aria-label="Lichtleiste oben">${LED_TOP.map(led).join('')}</div>
    <div class="kb-mid">
    <div class="lb-col" role="group" aria-label="Lichtleiste links">${LED_LEFT.map(led).join('')}</div>
    <div class="kb-body">
      <div class="kb-top">
        <div class="kb-top-left">${zone('Profil')}${zone('Drehrad', 'dial-key', '')}${zone('Sperre')}</div>
        ${zone('Logo', 'logo-key', 'LOGO')}
        <div class="kb-top-right">${zone('Stumm')}${zone('Lautstärkerad', 'vol-wheel', '')}</div>
      </div>
      <div class="kb-blocks">${block(KB.macro)}${block(KB.main)}${block(KB.nav)}${block(KB.num)}</div>
    </div>
    <div class="lb-col" role="group" aria-label="Lichtleiste rechts">${LED_RIGHT.map(led).join('')}</div>
    </div>
  </div>`;
}
function bindKeyboard(rerender, multi = true) {
  $$('#main .kb [data-key]').forEach((k) => k.addEventListener('click', (e) => {
    const id = k.dataset.key;
    if (multi && (e.ctrlKey || e.metaKey || e.shiftKey)) kbState.sel.has(id) ? kbState.sel.delete(id) : kbState.sel.add(id);
    else { kbState.sel.clear(); kbState.sel.add(id); }
    rerender();
  }));
}

function renderKbLight() {
  const d = dev('k100'), last = [...kbState.sel].at(-1) || 'Esc';
  mount('kb-light', `
    ${head(d)}
    <div class="hero">${keyboardArt('light')}
      <span class="hint">Klicken wählt eine Taste, mit Strg oder Shift mehrere.</span></div>
    <section>
      <h2 class="section-title">Beleuchtung</h2>
      <div class="set-list">
        ${ui.set('Effekt', ui.select(['Benutzerdefiniert', ...RGB_MODES], kbState.rgb, 'Effekt', 'Effekt gespeichert', 'data-kb-rgb'))}
        ${ui.set('Farbprofil', `${ui.select(['default', 'WASD', 'Nacht'], kbState.colorProfile, 'Farbprofil', 'Farbprofil gewechselt')}<button class="btn small" data-fb-btn="Farbprofil gespeichert">Speichern</button><button class="btn small" data-fb-btn="Gespeichert unter neuem Namen">Speichern unter…</button>`, 'Tastenfarben, getrennt vom Benutzerprofil')}
        ${ui.set('Layout', ui.select(Object.entries(KB_LAYOUTS).map(([k, v]) => [k, v.name]), kbState.layout, 'Layout', 'Layout gewechselt', 'data-kb-layout'), 'Verfügbare Layouts hängen vom Modell ab')}
      </div>
    </section>
    ${ui.side(kbState.rgb === 'Benutzerdefiniert'
      ? paintCard({
          title: kbState.sel.size > 1 ? `${kbState.sel.size} gewählt` : LIGHTBAR.includes(last) ? 'Lichtleiste' : `Taste ${last.trim()}`,
          sub: kbState.sel.size > 1 ? 'Mehrfachauswahl' : LIGHTBAR.includes(last) ? `LED ${last}` : 'Einzelne Taste',
          color: kbColor(last),
          scopes: [['0', 'Taste'], ['1', 'Reihe'], ['3', 'Auswahl'], ['2', 'Alle']], scope: kbState.sel.size > 1 ? '3' : '0'
        })
      : effectCard(kbState.rgb))}`);
  bindKeyboard(renderKbLight);
  const side = $('#main .side');
  if (kbState.rgb === 'Benutzerdefiniert') {
    stopEffect();
    bindPaintCard(side, (c, scope) => {
      const targets = scope === '2' ? kbAllIds() : scope === '1' ? kbRowsOf(last) : scope === '3' ? [...kbState.sel] : [last];
      targets.forEach((t) => (kbState.colors[t] = c));
      toast(`Farbe auf ${targets.length} ${targets.length === 1 ? 'Element' : 'Elemente'} angewendet`); renderKbLight();
    });
  } else {
    bindEffectCard(side);
    runEffect($('.kb'), '[data-key]', kbState.rgb, (el, c) => el.style.setProperty('--kc', c));
  }
  $('[data-kb-rgb]').addEventListener('change', (e) => { kbState.rgb = e.target.value; renderNav(); renderKbLight(); });
  bindLayoutSelect(renderKbLight);
  $$('[data-fb-btn]').forEach((b) => b.addEventListener('click', () => toast(b.dataset.fbBtn)));
}

function bindLayoutSelect(rerender) {
  $('[data-kb-layout]')?.addEventListener('change', (e) => {
    applyLayout(e.target.value);
    if (!kbAllIds().includes([...kbState.sel][0])) kbState.sel = new Set(['Esc']);
    rerender();
  });
}

function renderKbKeys() {
  const d = dev('k100');
  if (kbState.sel.size !== 1) { const l = [...kbState.sel].at(-1) || 'G1'; kbState.sel = new Set([l]); }
  const key = [...kbState.sel][0];
  mount('kb-keys', `
    ${head(d)}
    <div class="hero">${keyboardArt('keys')}<span class="hint">Taste anklicken, um ihre Funktion zu ändern.</span></div>
    <section>
      <h2 class="section-title">Geänderte Tasten</h2>
      <div class="rows">
        <div class="lrow"><span class="hint">G1</span><span class="name">G1<small>Makro · Build-Makro</small></span><span class="end">Bearbeiten</span></div>
        <div class="lrow"><span class="hint">G2</span><span class="name">G2<small>Medien · Play/Pause</small></span><span class="end">Bearbeiten</span></div>
        <div class="lrow"><span class="hint">F13</span><span class="name">Caps<small>Tastatur · F13</small></span><span class="end">Bearbeiten</span></div>
      </div>
    </section>
    ${ui.side(assignCard(`Taste ${key.trim()}`, { modifier: true, type: key === 'G1' ? '10' : '0' }))}`);
  bindKeyboard(renderKbKeys, false);
  bindAssignCard();
}

function renderKbDial() {
  const d = dev('k100');
  const opts = [['Lautstärke', '#ffffff'], ['Helligkeit', '#f2d03b'], ['Vertikal scrollen', '#34d3e6'], ['Horizontal scrollen', '#2f4bff'], ['Bildlauf Zoom', '#3bd16f'], ['Spur wechseln', '#ff3b3b']];
  mount('kb-dial', `
    ${head(d)}
    <div class="hero">
      <svg width="140" height="140" viewBox="-70 -70 140 140" aria-label="Drehregler">
        <circle r="62" fill="none" stroke="var(--line-art)" stroke-width="1.5"/>
        <circle r="46" fill="none" stroke="${opts.find((o) => o[0] === kbState.dial)[1]}" stroke-width="3" opacity=".8"/>
        <path d="M0 -58v14" stroke="var(--text)" stroke-width="2" stroke-linecap="round"/>
        <text y="6" text-anchor="middle" fill="var(--text-2)" font-size="12">${esc(kbState.dial)}</text>
      </svg>
    </div>
    <section>
      <h2 class="section-title">Funktion des Drehreglers</h2>
      <div class="rows">${opts.map(([n, c]) => `<div class="lrow ${n === kbState.dial ? 'sel' : ''}" data-dial="${esc(n)}">
        <span class="swatch" style="background:${c};border-radius:50%"></span><span class="name">${n}</span>
        <span class="end">${n === kbState.dial ? 'Aktiv' : ''}</span></div>`).join('')}</div>
    </section>
    ${ui.side(`<h3>Farben des Drehreglers</h3><p>Jede Funktion zeigt am Ring ihre eigene Farbe.</p>
      <div style="display:grid;gap:8px">${opts.map(([n, c]) => `<div class="field-row">${n} ${ui.color(c, `Farbe ${n}`)}</div>`).join('')}</div>
      <div class="actions"><button class="btn primary" data-fb-btn="Farben gespeichert">Speichern</button></div>`)}`);
  $$('[data-dial]').forEach((r) => r.addEventListener('click', () => { kbState.dial = r.dataset.dial; toast(`Drehregler: ${kbState.dial}`); renderKbDial(); renderNav(); }));
  $$('[data-fb-btn]').forEach((b) => b.addEventListener('click', () => toast(b.dataset.fbBtn)));
}

function renderKbPerf() {
  const d = dev('k100');
  mount('kb-perf', `
    ${head(d)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">Reaktion</h2>
      <div class="set-list">
        ${ui.set('Abtastrate', ui.select(['125 Hz', '250 Hz', '500 Hz', '1000 Hz', '2000 Hz', '4000 Hz', '8000 Hz'], '1000 Hz', 'Abtastrate'))}
        ${ui.set('Entprellzeit', ui.select(['1 ms', '2 ms', '3 ms', '5 ms', '10 ms'], '1 ms', 'Entprellzeit'), 'Kürzer reagiert schneller, kann aber doppelte Anschläge erzeugen')}
      </div>
      <h2 class="section-title">Spielmodus: Tasten sperren</h2>
      <div class="set-list">
        ${ui.set('Windows-Taste', ui.toggle(true, 'Windows-Taste sperren'))}
        ${ui.set('Alt + Tab', ui.toggle(false, 'Alt+Tab sperren'))}
        ${ui.set('Alt + F4', ui.toggle(true, 'Alt+F4 sperren'))}
        ${ui.set('Shift + Tab', ui.toggle(false, 'Shift+Tab sperren'))}
      </div>
      <p class="hint" style="padding:14px 14px 0">Bei Tastaturen mit Hall-Effekt-Schaltern erscheinen hier zusätzlich Auslösepunkt und Flash Tap.</p>
    </section>`);
}

function renderKbDevice() {
  const d = dev('k100');
  renderDeviceSettings(d, [
    ui.set('Firmware', `<span class="ro">${d.fw}</span>`),
    ui.set('Layout', ui.select(Object.entries(KB_LAYOUTS).map(([k, v]) => [k, v.name]), kbState.layout, 'Layout', 'Layout gewechselt', 'data-kb-layout'), 'Verfügbare Layouts hängen vom Modell ab'),
    ui.set('RGB-Cluster', ui.toggle(false, 'RGB-Cluster')),
    ui.set('OpenRGB', ui.toggle(false, 'OpenRGB'))
  ].join(''));
  bindLayoutSelect(renderKbDevice);
}

/* Mouse ---------------------------------------------------------------- */
/* Button callouts (key assignment pages): like the light-zone callouts, but the label
   shows the button name and its current assignment; click selects the button. */
function buttonImage({ src, alt, width, buttons, sel, attr }) {
  const lines = buttons.map((b) => `<line x1="${b.x}" y1="${b.y}" x2="${b.lx}" y2="${b.ly}"/>`).join('');
  return `<div class="dev-stage"><div class="dev-img" style="width:${width}px">
    <img src="${src}" alt="${esc(alt)}" draggable="false">
    <svg class="callout-lines" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">${lines}</svg>
    ${buttons.map((b, i) => `<button class="c-label btn-label ${b.lx < 50 ? 'left' : 'right'} ${i === sel ? 'sel' : ''} ${b.fixed ? 'fixed' : ''}" ${attr}="${i}" style="left:${b.lx}%;top:${b.ly}%">
      <span class="bl-name">${esc(b.short || b.name)}</span><span class="bl-act">${esc(b.act || 'Standard')}</span></button>`).join('')}
  </div></div>`;
}

/* Device image with LED callouts: a dot on each LED, a thin leader line and a
   label outside the image. Positions are % of the image. */
function devImage({ src, alt, width, zones = [], extra = '' }) {
  const lines = zones.map((z) => `<line x1="${z.x}" y1="${z.y}" x2="${z.lx}" y2="${z.ly}"/>`).join('');
  return `<div class="dev-stage"><div class="dev-img" style="width:${width}px">
    <img src="${src}" alt="${esc(alt)}" draggable="false">
    ${zones.map((z) => `<i class="zone zone-glow" style="left:${z.x}%;top:${z.y}%;width:${z.glow || 26}%;--zc:${z.color}"></i>`).join('')}
    <svg class="callout-lines" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">${lines}</svg>
    ${zones.map((z) => `<i class="zone c-dot" data-zone="${z.zone}" style="left:${z.x}%;top:${z.y}%;--zc:${z.color}" title="${esc(z.name)}"></i>`).join('')}
    ${zones.map((z) => `<button class="zone c-label ${z.lx < 50 ? 'left' : 'right'}" data-zone="${z.zone}" style="left:${z.lx}%;top:${z.ly}%;--zc:${z.color}"><b></b>${esc(z.name)}</button>`).join('')}
    ${extra}
  </div></div>`;
}

const mouseArt = (withButtons = false, sel = -1, callouts = false) => {
  const [logo, wheel] = mouseZones.map((z) => z.color);
  const zones = callouts ? [
    { zone: 1, name: mouseZones[1].name, color: wheel, x: 53, y: 19, lx: -60, ly: 10, glow: 30 },
    { zone: 0, name: mouseZones[0].name, color: logo, x: 49.5, y: 74, lx: 160, ly: 82, glow: 40 }
  ] : [];
  if (withButtons) return buttonImage({ src: 'assets/mouse.png', alt: 'Maus', width: 190, buttons: mouseButtons, sel, attr: 'data-mbtn' });
  const extra = callouts ? '' : `<span class="dpi-dot" id="dpi-led" style="left:48.6%;top:37%;--dc:${state.dpi[state.dpiSel].color}"></span>`;
  return devImage({ src: 'assets/mouse.png', alt: 'Maus', width: 190, zones, extra });
};
const mouseButtons = [
  { name: 'Linke Taste', x: 25, y: 21, lx: -55, ly: 6, fixed: true, act: 'Linksklick · fest' },
  { name: 'Rechte Taste', x: 76, y: 21, lx: 155, ly: 6, act: 'Rechtsklick' },
  { name: 'Mausrad-Klick', x: 53, y: 16, lx: -55, ly: 24, act: 'Mittelklick' },
  { name: 'Vor', x: 92, y: 44, lx: 155, ly: 40, act: 'Vor (Browser)' },
  { name: 'Zurück', x: 92, y: 53, lx: 155, ly: 58, act: 'Zurück (Browser)' },
  { name: 'DPI-Taste', x: 48.6, y: 37, lx: -55, ly: 44, act: 'DPI · Nächste Stufe' }
];
let mbtnSel = 1;

function renderMouseDpi() {
  const max = 26000, d = dev('mouse');
  mount('dpi', `
    ${head(d, '<span>Funk verbunden</span>')}
    <div class="hero">${mouseArt()}<button class="btn">Auf Standard zurücksetzen</button></div>
    <section>
      <h2 class="section-title">DPI-Stufen</h2>
      <div class="rows">
        ${state.dpi.map((x, i) => `
          <div class="row ${i === state.dpiSel ? 'sel' : ''} ${x.on ? '' : 'off'}" data-i="${i}">
            <span class="swatch" style="background:${x.color}"></span><span>${x.name}</span>
            <input type="range" min="100" max="${max}" step="100" value="${x.value}" ${x.on ? '' : 'disabled'} aria-label="${x.name} DPI">
            <input class="num" type="text" inputmode="numeric" value="${x.value}" ${x.on ? '' : 'disabled'} aria-label="${x.name} Wert">
            <label class="toggle"><input type="checkbox" ${x.on ? 'checked' : ''} aria-label="${x.name} aktiv"><span></span></label>
          </div>`).join('')}
      </div>
    </section>
    ${ui.side(`
      <h3>${state.dpi[state.dpiSel].name}</h3>
      <div class="field-row">Farbe der Anzeige ${ui.color(state.dpi[state.dpiSel].color, 'DPI-Farbe')}</div>
      <div class="field-row">Sniper-DPI ${ui.slider(100, 2000, 400, 'Sniper DPI')}</div>
      <p class="small">Die Sniper-Stufe gilt, solange eine Taste mit der Aktion „Sniper“ gedrückt ist.</p>`)}`);
  $$('#main .row').forEach((row) => {
    const i = +row.dataset.i, x = state.dpi[i];
    const select = () => { if (!x.on || state.dpiSel === i) return; state.dpiSel = i; renderMouseDpi(); renderNav(); };
    row.addEventListener('click', (e) => { if (!e.target.closest('input, label')) select(); });
    const range = row.querySelector('input[type=range]'), num = row.querySelector('.num');
    range.addEventListener('input', () => { x.value = +range.value; num.value = x.value; if (i === state.dpiSel) renderNav(); });
    num.addEventListener('change', () => { const v = Math.max(100, Math.min(max, parseInt(num.value, 10) || x.value)); x.value = Math.round(v / 100) * 100; num.value = x.value; range.value = x.value; range.dispatchEvent(new Event('input')); });
    row.querySelector('.toggle input').addEventListener('change', (e) => {
      x.on = e.target.checked;
      if (!x.on && state.dpiSel === i) state.dpiSel = state.dpi.findIndex((y) => y.on);
      if (state.dpiSel < 0) { x.on = true; state.dpiSel = i; }
      renderMouseDpi(); renderNav();
    });
  });
  $('#main .side .cpick input').addEventListener('change', (e) => { state.dpi[state.dpiSel].color = e.target.value; $('#dpi-led').style.setProperty('--dc', e.target.value); $$('#main .row .swatch')[state.dpiSel].style.background = e.target.value; });
}

function renderMouseButtons() {
  const d = dev('mouse'), b = mouseButtons[mbtnSel];
  mount('mouse-buttons', `
    ${head(d)}
    <div class="hero">${mouseArt(true, mbtnSel)}</div>
    <section>
      <h2 class="section-title">Tasten</h2>
      <div class="rows">${mouseButtons.map((x, i) => `<div class="lrow ${i === mbtnSel ? 'sel' : ''} ${x.fixed ? 'off' : ''}" data-mb="${i}" ${x.fixed ? 'style="cursor:default;color:var(--dim)"' : ''}>
        <span class="hint">${i + 1}</span><span class="name">${x.name}<small>${esc(x.act)}</small></span><span class="end"></span></div>`).join('')}</div>
    </section>
    ${ui.side(assignCard(b.name, { type: mbtnSel === 5 ? '2' : '0' }))}`);
  const pick = (i) => { if (mouseButtons[i].fixed) return; mbtnSel = i; renderMouseButtons(); };
  $$('[data-mb]').forEach((r) => r.addEventListener('click', () => pick(+r.dataset.mb)));
  $$('[data-mbtn]').forEach((g) => g.addEventListener('click', () => pick(+g.dataset.mbtn)));
  bindAssignCard();
}

// effect per zone page (mouse, headset, mousepad, controller)
const zoneFx = {};
function zonesPage(key, d, art, zones, sel, setSel, extraSet = '') {
  const z = zones[sel], fx = zoneFx[key] || 'Statisch', custom = fx === 'Statisch' || fx === 'Benutzerdefiniert';
  mount(key, `
    ${head(d)}
    <div class="hero" data-zone-art>${art}</div>
    <section>
      <h2 class="section-title">Beleuchtung</h2>
      <div class="set-list">
        ${ui.set('Effekt', ui.select(['Statisch', ...RGB_MODES.filter((m) => m !== 'Statisch')], fx, 'Effekt', '', 'data-zone-fx'), custom ? 'Jede Zone hat ihre eigene Farbe' : '')}
        ${ui.set('Helligkeit', ui.slider(0, 100, 70, 'Helligkeit', ' %'))}
        ${extraSet}
      </div>
      <h2 class="section-title">Zonen</h2>
      <div class="rows" data-zone-list>${zones.map((x, i) => `<div class="lrow ${i === sel ? 'sel' : ''}" data-zone="${i}">
        <span class="swatch" style="background:${x.color};width:14px;height:14px;border-radius:3px"></span><span class="name">${x.name}</span><span class="end"></span></div>`).join('')}</div>
    </section>
    ${ui.side(custom
      ? paintCard({ title: z.name, sub: 'Zone', color: z.color, scopes: [['0', 'Diese Zone'], ['2', 'Alle Zonen']], scope: '0' })
      : effectCard(fx).replace('Einzelne Tasten färben: Effekt „Benutzerdefiniert“ wählen.', 'Einzelne Zonen färben: Effekt „Statisch“ wählen.'))}`);
  $$('#main [data-zone]').forEach((r) => r.addEventListener('click', () => setSel(+r.dataset.zone)));
  $('[data-zone-fx]').addEventListener('change', (e) => { zoneFx[key] = e.target.value; setSel(sel); });
  const side = $('#main .side');
  if (custom) {
    stopEffect();
    bindPaintCard(side, (c, scope) => { (scope === '2' ? zones : [z]).forEach((x) => (x.color = c)); toast('Farbe angewendet'); setSel(sel); });
  } else {
    bindEffectCard(side);
    // animate the zone list swatches and any coloured zone in the drawing
    runEffect($('#main .page'), '[data-zone-list] .swatch, [data-zone-art] .zone', fx, (el, c) => {
      if (el.tagName === 'SPAN') el.style.background = c; else if (el.tagName === 'I' || el.tagName === 'BUTTON') el.style.setProperty('--zc', c); else el.setAttribute('stroke', c);
    });
  }
}

const mouseZones = [{ name: 'Logo', color: '#2f4bff' }, { name: 'Mausrad', color: '#34d3e6' }];
let mouseZoneSel = 0;
function renderMouseLight() {
  zonesPage('mouse-light', dev('mouse'), mouseArt(false, -1, true), mouseZones, mouseZoneSel, (i) => { mouseZoneSel = i; renderMouseLight(); });
}
function renderMousePerf() {
  const d = dev('mouse');
  mount('mouse-perf', `
    ${head(d)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">Sensor</h2>
      <div class="set-list">
        ${ui.set('Lift-off-Höhe', ui.select(['Niedrig', 'Mittel', 'Hoch'], 'Mittel', 'Lift-off-Höhe'))}
        ${ui.set('Winkelkorrektur', ui.toggle(false, 'Winkelkorrektur'), 'Begradigt leicht schräge Bewegungen')}
        ${ui.set('Tastenoptimierung', ui.toggle(true, 'Tastenoptimierung'), 'Schnellere Klickerkennung')}
        ${ui.set('Linkshänder', ui.toggle(false, 'Linkshänder'), 'Tauscht linke und rechte Taste')}
      </div>
      <h2 class="section-title">Verbindung</h2>
      <div class="set-list">
        ${ui.set('Abtastrate', `<span class="ro">nur per Kabel einstellbar</span>`)}
        ${ui.set('Ruhemodus nach', ui.select(['1 min', '5 min', '10 min', '15 min', '30 min', '1 h'], '10 min', 'Ruhemodus'))}
      </div>
    </section>`);
}
function renderMouseDevice() {
  const d = dev('mouse');
  renderDeviceSettings(d, [ui.set('Firmware', `<span class="ro">${d.fw}</span>`), ui.set('Verbindung', '<span class="ro">Funk (Slipstream)</span>'), ui.set('Akku', `<span class="ro">${d.battery} %</span>`)].join(''));
}

/* Headset -------------------------------------------------------------- */
const eqBands = [['32', 2], ['64', 3], ['125', 2], ['250', 0], ['500', -1], ['1K', 0], ['2K', 1], ['4K', 2], ['8K', 3], ['16K', 2]];
function renderHeadsetEq() {
  const d = dev('headset');
  const line = () => { const W = 100, H = 100; return eqBands.map(([, v], i) => `${i ? 'L' : 'M'}${(i + .5) * (W / 10)} ${H / 2 - (v / 12) * (H / 2)}`).join(' '); };
  mount('hs-eq', `
    ${head(d)}
    <section style="grid-column:1/-1;max-width:760px;width:100%;margin:16px auto 0">
      <h2 class="section-title">Equalizer</h2>
      <div class="eq-wrap">
        <svg class="eq-line" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          <line x1="0" x2="100" y1="50" y2="50" stroke="rgba(255,255,255,.08)" vector-effect="non-scaling-stroke"/>
          <path data-eq-path d="${line()}" fill="none" stroke="var(--accent)" stroke-width="1.5" vector-effect="non-scaling-stroke" opacity=".7"/>
        </svg>
        <div class="eq">${eqBands.map(([n, v], i) => `<div class="eq-band">
          <output>${v > 0 ? '+' : ''}${v}</output>
          <input type="range" min="-12" max="12" step="1" value="${v}" data-eq="${i}" aria-label="${n} Hz">
          <span>${n}</span></div>`).join('')}</div>
      </div>
      <div class="hero-actions" style="justify-content:flex-start;padding:18px 14px 0">
        <button class="btn" data-eq-flat>Flach</button><button class="btn primary" data-fb-btn="Equalizer gespeichert">Speichern</button>
      </div>
    </section>`, 'single');
  $$('[data-eq]').forEach((r) => {
    const o = r.parentElement.querySelector('output'); o.dataset.manual = '1';
    r.addEventListener('input', () => { eqBands[+r.dataset.eq][1] = +r.value; o.textContent = (r.value > 0 ? '+' : '') + r.value; $('[data-eq-path]').setAttribute('d', line()); });
  });
  $('[data-eq-flat]').addEventListener('click', () => { eqBands.forEach((b) => (b[1] = 0)); renderHeadsetEq(); });
  $$('[data-fb-btn]').forEach((b) => b.addEventListener('click', () => toast(b.dataset.fbBtn)));
}
function renderHeadsetAudio() {
  const d = dev('headset');
  mount('hs-audio', `
    ${head(d)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">Mikrofon</h2>
      <div class="set-list">
        ${ui.set('Mithören (Sidetone)', ui.toggle(true, 'Sidetone'), 'Die eigene Stimme im Kopfhörer hören')}
        ${ui.set('Lautstärke Mithören', ui.slider(1, 100, 40, 'Sidetone-Pegel', ' %'))}
        ${ui.set('Stumm-LED am Mikrofon', ui.toggle(true, 'Stumm-LED'))}
      </div>
      <h2 class="section-title">Geräuschunterdrückung</h2>
      <div class="set-list">${ui.set('Modus', ui.seg([['0', 'Aus'], ['1', 'An'], ['2', 'Transparenz']], '1', 'ANC'), 'Nur bei Modellen mit ANC')}</div>
      <h2 class="section-title">Energie</h2>
      <div class="set-list">${ui.set('Ruhemodus nach', ui.select(['Nie', '5 min', '10 min', '30 min', '1 h'], '30 min', 'Ruhemodus'))}</div>
    </section>`);
}
const headsetZones = [{ name: 'Logo links', color: '#2f4bff' }, { name: 'Logo rechts', color: '#2f4bff' }, { name: 'Mikrofon-LED', color: '#ff2a2a' }];
let hsZoneSel = 0;
const headsetArt = () => {
  const [l, r, mic] = headsetZones.map((z) => z.color);
  return devImage({ src: 'assets/headset.png', alt: 'Headset', width: 300, zones: [
    { zone: 0, name: headsetZones[0].name, color: l, x: 14, y: 66, lx: -35, ly: 52, glow: 18 },
    { zone: 1, name: headsetZones[1].name, color: r, x: 71, y: 70, lx: 135, ly: 92, glow: 18 },
    { zone: 2, name: headsetZones[2].name, color: mic, x: 22, y: 84, lx: -35, ly: 96, glow: 8 }
  ] });
};
function renderHeadsetLight() { zonesPage('hs-light', dev('headset'), headsetArt(),headsetZones, hsZoneSel, (i) => { hsZoneSel = i; renderHeadsetLight(); }); }
function renderHeadsetDevice() {
  const d = dev('headset');
  renderDeviceSettings(d, [ui.set('Firmware', `<span class="ro">${d.fw}</span>`), ui.set('Akku', `<span class="ro">${d.battery} %</span>`)].join(''));
}

/* Mousepad ------------------------------------------------------------- */
const padZones = [{ name: 'Links', color: '#34d3e6' }, { name: 'Logo', color: '#ffffff' }, { name: 'Rechts', color: '#34d3e6' }];
let padSel = 0;
function padArt() {
  return `<svg width="460" height="200" viewBox="0 0 460 200" aria-label="Mauspad">
    <rect x="10" y="10" width="440" height="180" rx="14" fill="rgba(255,255,255,.02)" stroke="var(--line-art)" stroke-width="1.5"/>
    <path class="zone ${padSel === 0 ? 'sel' : ''}" data-pz="0" d="M10 60V24a14 14 0 0 1 14-14h36" fill="none" stroke="${padZones[0].color}" stroke-width="3" stroke-linecap="round"/>
    <rect class="zone ${padSel === 1 ? 'sel' : ''}" data-pz="1" x="380" y="22" width="44" height="18" rx="4" fill="none" stroke="${padZones[1].color}" stroke-width="1.5"/>
    <path class="zone ${padSel === 2 ? 'sel' : ''}" data-pz="2" d="M450 140v36a14 14 0 0 1-14 14h-36" fill="none" stroke="${padZones[2].color}" stroke-width="3" stroke-linecap="round"/>
  </svg>`;
}
function renderPadLight() {
  zonesPage('pad-light', dev('pad'), padArt(), padZones, padSel, (i) => { padSel = i; renderPadLight(); });
  $$('#main [data-pz]').forEach((z) => z.addEventListener('click', () => { padSel = +z.dataset.pz; renderPadLight(); }));
}
function renderPadDevice() {
  const d = dev('pad');
  renderDeviceSettings(d, [ui.set('Firmware', `<span class="ro">${d.fw}</span>`), ui.set('RGB-Cluster', ui.toggle(false, 'RGB-Cluster')), ui.set('OpenRGB', ui.toggle(false, 'OpenRGB'))].join(''));
}

/* Controller (Scuf) ---------------------------------------------------- */
const curvePresets = { Linear: [0, 20, 40, 60, 80, 100], Dynamisch: [0, 35, 45, 55, 70, 100], Exponentiell: [0, 5, 15, 30, 60, 100], Aggressiv: [0, 40, 70, 85, 95, 100] };
const analog = [
  { name: 'Linker Stick', ys: [...curvePresets.Linear], dz: [4, 10], stick: true },
  { name: 'Rechter Stick', ys: [...curvePresets.Dynamisch], dz: [3, 12], stick: true },
  { name: 'Linker Trigger', ys: [...curvePresets.Linear], dz: [2, 8] },
  { name: 'Rechter Trigger', ys: [...curvePresets.Exponentiell], dz: [2, 8] }
];
let analogSel = 0;
function curveEditor(a) {
  const W = 300, H = 200, px = (x) => (x / 100) * W, py = (y) => H - (y / 100) * H;
  const pts = a.ys.map((y, i) => [i * 20, y]);
  return `<svg class="curve-svg" viewBox="-8 -8 ${W + 16} ${H + 16}" data-curve aria-label="Kurve ${esc(a.name)}">
    ${[0, 25, 50, 75, 100].map((p) => `<line x1="0" x2="${W}" y1="${py(p)}" y2="${py(p)}" stroke="rgba(255,255,255,.06)"/><line y1="0" y2="${H}" x1="${px(p)}" x2="${px(p)}" stroke="rgba(255,255,255,.04)"/>`).join('')}
    <rect x="0" y="0" width="${px(a.dz[0])}" height="${H}" fill="rgba(255,255,255,.04)"/>
    <path d="${pts.map(([x, y], i) => `${i ? 'L' : 'M'}${px(x)} ${py(y)}`).join(' ')}" fill="none" stroke="var(--accent)" stroke-width="2" stroke-linejoin="round"/>
    ${pts.map(([x, y], i) => `<circle class="pt ${i === 0 || i === 5 ? 'fixed' : ''}" data-pt="${i}" cx="${px(x)}" cy="${py(y)}" r="${i === 0 || i === 5 ? 3.5 : 6}" fill="${i === 0 || i === 5 ? 'var(--dim)' : '#f0f1f3'}" stroke="var(--accent)" stroke-width="1.5"/>`).join('')}
  </svg>`;
}
function renderScufSticks() {
  const d = dev('scuf'), a = analog[analogSel];
  const preset = Object.entries(curvePresets).find(([, v]) => v.join() === a.ys.join())?.[0] || '';
  mount('scuf-sticks', `
    ${head(d)}
    <section>
      <div class="hero-actions" style="justify-content:flex-start;padding:0 14px 16px">${ui.seg(analog.map((x, i) => [String(i), x.name]), String(analogSel), 'Eingabe')}</div>
      <div style="padding:0 14px">${curveEditor(a)}</div>
      <div class="legend" style="padding:8px 14px 0"><span>Eingabe 0 %</span><span>Punkte nach oben/unten ziehen</span><span>100 %</span></div>
    </section>
    ${ui.side(`
      <h3>${a.name}</h3>
      <div class="field-row">Vorlage</div>
      <div>${ui.seg(Object.keys(curvePresets), preset, 'Vorlage')}</div>
      <div class="group-label">Totzone</div>
      <div class="field-row">Innen ${ui.slider(2, 15, a.dz[0], 'Totzone innen', ' %')}</div>
      <div class="field-row">Außen ${ui.slider(2, 15, a.dz[1], 'Totzone außen', ' %')}</div>
      ${a.stick ? `<details><summary>Als Maus/Stick nutzen</summary><div>
        <div class="field-row">Modus ${ui.select(['Keiner', 'Maus', 'Thumbstick'], 'Keiner', 'Emulation')}</div>
        <div class="field-row">Empfindlichkeit X ${ui.slider(5, 50, 20, 'Empfindlichkeit X')}</div>
        <div class="field-row">Empfindlichkeit Y ${ui.slider(5, 50, 20, 'Empfindlichkeit Y')}</div>
        <div class="field-row">Y-Achse umkehren ${ui.toggle(false, 'Y umkehren')}</div></div></details>` : ''}
      <div class="actions"><button class="btn primary" data-fb-btn="Kurve gespeichert">Speichern</button></div>`)}`);
  $('#main section .seg').addEventListener('segchange', (e) => { analogSel = +e.detail; renderScufSticks(); });
  $('#main .side .seg').addEventListener('segchange', (e) => { a.ys = [...curvePresets[e.detail]]; renderScufSticks(); });
  $$('[data-fb-btn]').forEach((b) => b.addEventListener('click', () => toast(b.dataset.fbBtn)));
  // drag points vertically
  const svg = $('[data-curve]');
  let drag = null;
  svg.addEventListener('pointerdown', (e) => { const p = e.target.closest('.pt:not(.fixed)'); if (p) { drag = +p.dataset.pt; svg.setPointerCapture(e.pointerId); } });
  svg.addEventListener('pointermove', (e) => {
    if (drag === null) return;
    const r = svg.getBoundingClientRect(), vb = svg.viewBox.baseVal;
    const y = ((e.clientY - r.top) / r.height) * vb.height + vb.y;
    a.ys[drag] = Math.max(0, Math.min(100, Math.round(100 - (y / 200) * 100)));
    // update in place so the pointer capture survives
    const py = (v) => 200 - (v / 100) * 200;
    svg.querySelector(`[data-pt="${drag}"]`).setAttribute('cy', py(a.ys[drag]));
    svg.querySelector('path').setAttribute('d', a.ys.map((v, i) => `${i ? 'L' : 'M'}${i * 60} ${py(v)}`).join(' '));
  });
  const end = () => { if (drag !== null) { drag = null; renderScufSticks(); } };
  svg.addEventListener('pointerup', end);
  svg.addEventListener('pointercancel', end);
}
function renderScufVibration() {
  const d = dev('scuf');
  mount('scuf-vib', `
    ${head(d)}
    <section style="grid-column:1/-1;max-width:640px;width:100%;margin:12px auto 0">
      <h2 class="section-title">Vibration</h2>
      <div class="set-list">
        ${ui.set('Links', ui.slider(0, 100, 70, 'Vibration links', ' %'))}
        ${ui.set('Rechts', ui.slider(0, 100, 70, 'Vibration rechts', ' %'))}
      </div>
      <div class="hero-actions" style="justify-content:flex-start;padding:14px"><button class="btn primary" data-fb-btn="Vibration gespeichert">Speichern</button></div>
    </section>`);
  $$('[data-fb-btn]').forEach((b) => b.addEventListener('click', () => toast(b.dataset.fbBtn)));
}
const scufButtons = [
  { name: 'G2 · Paddel links oben', short: 'G2 Paddel links oben', x: 24, y: 74, lx: -20, ly: 58, act: 'A' },
  { name: 'G3 · Paddel links unten', short: 'G3 Paddel links unten', x: 18, y: 88, lx: -20, ly: 84, act: 'B' },
  { name: 'G4 · Paddel rechts oben', short: 'G4 Paddel rechts oben', x: 76, y: 74, lx: 120, ly: 58, act: 'X' },
  { name: 'G5 · Paddel rechts unten', short: 'G5 Paddel rechts unten', x: 82, y: 88, lx: 120, ly: 84, act: 'Y' },
  { name: 'G6 · Schultertaste links', short: 'G6 Schulter links', x: 22, y: 6, lx: -20, ly: 4, act: 'Standard' },
  { name: 'G7 · Schultertaste rechts', short: 'G7 Schulter rechts', x: 78, y: 6, lx: 120, ly: 4, act: 'Standard' }
];
let scufBtnSel = 0;
function renderScufButtons() {
  const d = dev('scuf');
  mount('scuf-buttons', `
    ${head(d)}
    <div class="hero">${buttonImage({ src: 'assets/controller.png', alt: 'Controller', width: 360, buttons: scufButtons, sel: scufBtnSel, attr: 'data-sbtn' })}
      <span class="hint">Die Paddles G2–G5 sitzen auf der Rückseite.</span></div>
    <section>
      <h2 class="section-title">Zusatztasten</h2>
      <div class="rows">${scufButtons.map((b, i) => `<div class="lrow ${i === scufBtnSel ? 'sel' : ''}" data-sb="${i}"><span class="hint">G${i + 2}</span><span class="name">${esc(b.name)}<small>${esc(b.act)}</small></span><span class="end"></span></div>`).join('')}</div>
    </section>
    ${ui.side(assignCard(scufButtons[scufBtnSel].name))}`);
  const pick = (i) => { scufBtnSel = i; renderScufButtons(); };
  $$('[data-sb]').forEach((r) => r.addEventListener('click', () => pick(+r.dataset.sb)));
  $$('[data-sbtn]').forEach((r) => r.addEventListener('click', () => pick(+r.dataset.sbtn)));
  bindAssignCard();
}
const scufZones = [{ name: 'Logo', color: '#2f4bff' }, { name: 'Leiste links', color: '#34d3e6' }, { name: 'Leiste rechts', color: '#34d3e6' }];
let scufZoneSel = 0;
function renderScufLight() {
  const [logo, lbar, rbar] = scufZones.map((z) => z.color);
  const art = devImage({ src: 'assets/controller.png', alt: 'Controller', width: 380, zones: [
    { zone: 1, name: scufZones[1].name, color: lbar, x: 4.5, y: 55, lx: -14, ly: 82 },
    { zone: 2, name: scufZones[2].name, color: rbar, x: 95.5, y: 55, lx: 114, ly: 82 },
    { zone: 0, name: scufZones[0].name, color: logo, x: 50, y: 20, lx: 114, ly: 2 }
  ] });
  zonesPage('scuf-light', dev('scuf'), art, scufZones, scufZoneSel, (i) => { scufZoneSel = i; renderScufLight(); });
}
function renderScufDevice() {
  const d = dev('scuf');
  renderDeviceSettings(d, [ui.set('Firmware', `<span class="ro">${d.fw}</span>`), ui.set('Ruhemodus nach', ui.select(['1 min', '5 min', '10 min', '15 min', '30 min', '1 h'], '10 min', 'Ruhemodus')), ui.set('Akku', `<span class="ro">${d.battery} %</span>`)].join(''));
}
