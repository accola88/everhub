"""Interaction test for EVERY page of the modern UI against the placeholder (fake) devices of a dev server.

usage: python3 actall.py BASE [WORKERS] [VIEWS] [OUT.json]
  BASE     dev server started with DEVFAKES=1 (see ../README.md) – ALWAYS an instance of its own (e.g. 27019), the test changes fake state
  WORKERS  parallel browsers (default 4, 12 is fine)
  VIEWS    comma list of compact,studio (default both). The studio pass only operates pages whose controls differ from the compact page
  OUT.json report (default: ./actall-report.json)
env:
  ONLY_DEV=serial1,serial2   only these devices         ONLY_CAT=keyboard,mouse   only these categories (the "category" of /api/ui/devices)
  ONLY_SEC=light,keys        only these sections        PAGES=none|all|settings,macros,apps,cluster,overview   non-device pages (default all;
                                                         a PAGES that is set also runs them together with ONLY_DEV)
  MAX_OPS=40                 controls operated per page at most        SIG_CAP=2   controls of one kind operated per page (the 10 equalizer sliders: 2)
  KBTEST=1                   also the 66 hidden layout fakes kbtest-*  NO_RESTORE=1   do not set the original values back
  VERBOSE=1                  one line per control                      PAGE_TIMEOUT=300   seconds per page

What it does (per view; per fake device, per section of its navigation; then settings sections, macros, applications, cluster, overview):
  1. discovers the controls of the page generically (DOM scan of #main: select, checkbox / toggle, range, number, colour, text, radio, segmented
     buttons, tab strips, popup menus, groups of tiles / chips / swatches / keys / list rows with a selected state, plain buttons) and operates
     each: another option, flipped, another value (fires input + change, Enter for text), another member, another menu entry. Order: pickers
     (a key, an area, a tile), value controls, save / apply buttons, other buttons, other selections. confirm() is accepted (text recorded),
     prompt() answered, alert closed. Buttons that delete / remove / create a named object are not pressed by the generic loop: user profiles,
     keyboard colour profiles and macros are tested by their own flows on objects the test creates (and deletes again).
  2. per action: the write requests (POST / PUT / DELETE, recorded by a fetch wrapper) with HTTP status and JSON status; "refused:<message>"
     when the backend refuses (judge it: correct refusal or bug), "refused-ui:" when the page refuses itself (then the last edits are taken
     back until the button sends), script exceptions, console errors, failed or >= 400 requests, "fakegap:<url>" = the dev server remembered nothing
     of that write ("[Test] nicht emuliert"), the control read again after the page redrew, a colour that is not in the request that saved it.
     Edits that wait for a save button are sent by it; what no button sent is reported as "unsent" (summary, judge it: draft / local state?).
  3. after all actions the page is reloaded (Page.reload) and every control that was written is compared with the state before (the fake stored
     it and the UI reads it back); then the original values are set back, the page is reloaded again and compared with the original values.
  4. per page: not empty, no horizontal overflow, no visible undefined / NaN / raw i18n key / link to a classic page, no script error.
  5. after all workers: the Kompakt / Studio switch (one device per template; it changes the layout of the whole server for a moment).
Not covered: drag gestures on canvases (LCD editor, fan curve chart, keyboard / mouse drawings) and what only exists in a real browser window
(native colour picker, file chooser); pw/lcdtest.js, pw/curves.js and pw/kb*.js test those.
Safety: only serials the dev server reports at GET /__fakes are operated (asserted before every action and on every write the page sent;
controls that belong to a real serial of the dev server are skipped); BASE must not be the installed service (27003).
Output: JSON report (pages -> controls -> action, writes, result, readback) and a text summary; exit code 1 when there are problems."""
import asyncio, json, os, re, shutil, socket, subprocess, sys, tempfile, time, urllib.request
import aiohttp

BASE = sys.argv[1].rstrip('/') if len(sys.argv) > 1 else ''
if not BASE or BASE.endswith(':27003') or ':27003/' in BASE + '/':
    raise SystemExit('usage: actall.py BASE [WORKERS] [VIEWS] [OUT.json]  (never the installed service on 27003)')
WORKERS = int(sys.argv[2]) if len(sys.argv) > 2 else 4
VIEWS = (sys.argv[3] if len(sys.argv) > 3 else 'compact,studio').split(',')
OUT = sys.argv[4] if len(sys.argv) > 4 else 'actall-report.json'
env = lambda k: set(filter(None, os.environ.get(k, '').split(',')))
ONLY_DEV, ONLY_CAT, ONLY_SEC = env('ONLY_DEV'), env('ONLY_CAT'), env('ONLY_SEC')
PAGES = os.environ.get('PAGES', 'all')
MAX_OPS = int(os.environ.get('MAX_OPS', '40'))
VERBOSE = bool(os.environ.get('VERBOSE'))
NO_RESTORE = bool(os.environ.get('NO_RESTORE'))
PORT0 = int(os.environ.get('CDP_PORT0', '9500'))
REAL_SERIALS = set()
PAGE_TIMEOUT = int(os.environ.get('PAGE_TIMEOUT', '300'))   # seconds per page

# non-device pages: (label, hash)
SETTINGS = ['ui', 'light', 'input', 'audio', 'access', 'data', 'devices', 'about']   # static/ui/js/pages/settings.js SECTIONS
OTHER_PAGES = [('overview', '#/'), *[(f'settings/{s}', f'#/settings/{s}') for s in SETTINGS], ('macros', '#/macros'), ('apps', '#/apps'), ('cluster', '#/cluster')]

# ---------------------------------------------------------------------------------------------------------------------------------
# page side: fetch wrapper (records every write with its answer) and the control scanner / operator
# ---------------------------------------------------------------------------------------------------------------------------------
HELPER = r"""(() => {
  if (window.__T) return;
  const T = window.__T = { log: [] };
  const rawFetch = window.fetch.bind(window);
  window.fetch = function (input, init) {
    const url = typeof input === 'string' ? input : (input && input.url) || String(input);
    const m = String((init && init.method) || (input && input.method) || 'GET').toUpperCase();
    if (m === 'GET') return rawFetch(input, init);
    const body = init && init.body;
    const rec = { m, url: url.replace(location.origin, ''), body: typeof body === 'string' ? body.slice(0, 6000) : body ? '[' + (body.constructor && body.constructor.name) + ']' : null, t: Date.now(), done: false };
    T.log.push(rec);
    return rawFetch(input, init).then((res) => {
      rec.status = res.status;
      res.clone().text().then((tx) => { try { rec.json = JSON.parse(tx); } catch (e) { rec.text = tx.slice(0, 160); } rec.done = true; rec.t2 = Date.now(); }, () => { rec.done = true; });
      return res;
    }, (err) => { rec.err = String(err); rec.done = true; throw err; });
  };

  const REAL = new Set(window.__REAL || []);   // serials of the real devices the dev server shows: never operated (the dev server blocks writes to them anyway)
  const touchesReal = (el) => {
    for (let e = el; e && e.id !== 'main'; e = e.parentElement) for (const v of Object.values(e.dataset || {})) if (REAL.has(v)) return true;
    return false;
  };
  const STATE = new Set(['active', 'sel', 'selected', 'on', 'current', 'pressed', 'checked', 'changed', 'has-sel', 'open', 'dragging', 'busy', 'pending', 'warn', 'hot', 'done', 'dirty', 'unsaved', 'edit']);
  const DANGER = /delete|remove|löschen|entfernen|\bdanger\b|\bdel(?!ay)|[a-z]del(?!ay)|factory|logout|shutdown|uninstall|ungroup|ksaveas|mc-rec/i;   // ksaveas: asks for a name and creates a profile, tested by the colour profile flow
  const vis = (e) => {
    if (!e.isConnected) return false;
    const r = e.getBoundingClientRect(); if (r.width <= 0 || r.height <= 0) return false;
    const cs = getComputedStyle(e); return cs.visibility !== 'hidden' && cs.display !== 'none' && !e.closest('[hidden]');
  };
  const txt = (e) => (e.getAttribute('aria-label') || e.getAttribute('title') || e.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 44);
  const dsk = (e) => Object.keys(e.dataset).sort().join(',');
  const cls = (e) => [...e.classList].filter((c) => !STATE.has(c)).join('.');
  const stateOf = (b) => b.hasAttribute('aria-pressed') ? b.getAttribute('aria-pressed') === 'true'
    : b.hasAttribute('aria-selected') ? b.getAttribute('aria-selected') === 'true' : [...b.classList].some((c) => ['active', 'sel', 'selected', 'on', 'current', 'pressed'].includes(c));
  const hasState = (b) => b.hasAttribute('aria-pressed') || b.hasAttribute('aria-selected') || [...b.classList].some((c) => ['active', 'sel', 'selected', 'on', 'current', 'pressed'].includes(c));
  const idOf = (b, i) => { const v = Object.values(b.dataset)[0]; return (v !== undefined && v !== '' ? v : txt(b) || String(i)); };

  T.scan = () => {
    const main = document.querySelector('#main'); if (!main) return [];
    main.querySelectorAll('details').forEach((d) => { d.open = true; });
    const out = [], seen = new Set(), counts = {}, btns = [];
    const add = (c) => { counts[c.sig] = (counts[c.sig] || 0) + 1; c.key = c.sig + '#' + (counts[c.sig] - 1); out.push(c); };
    for (const el of main.querySelectorAll('select, input, textarea, button, [role=tab], .mc-step[data-i]')) {   // the macro steps are list items that open on click
      if (seen.has(el) || !vis(el) || el.closest('.toast, [data-kview]') || el.getAttribute('aria-hidden') === 'true' || touchesReal(el)) continue;   // aria-hidden inputs are the helpers of the colour swatches
      const tag = el.tagName.toLowerCase(), type = (el.type || '').toLowerCase();
      if (el.disabled) continue;
      const base = dsk(el) + '|' + (el.getAttribute('aria-label') || '');
      if (tag === 'select') { if (el.options.length > 1) add({ kind: 'select', el, sig: 'select|' + base, label: txt(el) }); continue; }
      if (tag === 'input') {
        if (type === 'checkbox') add({ kind: 'cb', el, sig: 'cb|' + base, label: txt(el) });
        else if (type === 'range') add({ kind: 'range', el, sig: 'range|' + base, label: txt(el) });
        else if (type === 'number') add({ kind: 'num', el, sig: 'num|' + base, label: txt(el) });
        else if (type === 'color') add({ kind: 'color', el, sig: 'color|' + base, label: txt(el) });
        else if (type === 'radio') { if (!seen.has(el.name || el)) { seen.add(el.name || el); add({ kind: 'radio', el, sig: 'radio|' + (el.name || base), label: el.name }); } }
        else if (['text', 'search', 'tel', 'email', 'url', ''].includes(type)) add({ kind: 'text', el, sig: 'text|' + base + '|' + (el.className || ''), label: txt(el) || el.placeholder });
        continue;
      }
      if (tag === 'textarea') { add({ kind: 'text', el, sig: 'text|' + base, label: txt(el) }); continue; }
      // buttons
      if (el.closest('.menu, [role=menu], [role=listbox]')) continue;   // entries of a popup menu: handled with their opener
      const seg = el.closest('.seg');
      if (seg) { if (!seen.has(seg)) { seen.add(seg); add({ kind: 'seg', el: seg, sig: 'seg|' + dsk(seg) + '|' + (seg.getAttribute('aria-label') || ''), label: seg.getAttribute('aria-label') || '' }); } continue; }
      const tabs = el.closest('.tabs, [role=tablist]');
      if (tabs) { if (!seen.has(tabs)) { seen.add(tabs); add({ kind: 'tabs', el: tabs, sig: 'tabs|' + dsk(tabs) + '|' + [...tabs.querySelectorAll('button')].map((b) => b.dataset.tab || txt(b)).join(','), label: 'tabs' }); } continue; }
      if (el.hasAttribute('aria-haspopup')) {
        const box = el.closest('.pmenu') || el.parentElement;
        const special = 'pmenu' in el.dataset ? 'profile' : '';
        add({ kind: special ? 'profmenu' : 'menu', el, box, sig: 'menu|' + dsk(el) + '|' + cls(el), label: txt(el) });
        continue;
      }
      btns.push(el);
    }
    // buttons: groups of the same kind with a selected state are choice groups (tiles, chips, swatches, keys), others are actions
    const groups = new Map();
    for (const b of btns) { const g = 'b|' + cls(b) + '|' + dsk(b); if (!groups.has(g)) groups.set(g, []); groups.get(g).push(b); }
    for (const [g, members] of groups) {
      const stateful = members.some(hasState);
      if (stateful && !(members.length === 1 && stateOf(members[0]) && false)) {
        // a lone stateful button is a toggle button (aria-pressed): a group of one
        add({ kind: 'choice', el: members[0], members, sig: g, label: txt(members[0]) });
      } else {
        members.forEach((b, i) => { if (i < 3 || i === members.length - 1) add({ kind: 'btn', el: b, sig: g + '|' + (Object.keys(b.dataset).length ? '' : txt(b)), label: txt(b), danger: DANGER.test(txt(b) + ' ' + b.className + ' ' + dsk(b)) }); });
      }
    }
    out.forEach((c) => { c.value = valOf(c); });
    return out;
  };
  const activeMember = (members) => members.find(stateOf);
  const valOf = (c) => {
    const el = c.el;
    switch (c.kind) {
      case 'select': case 'range': case 'num': case 'color': case 'text': return el.value;
      case 'cb': return el.checked ? '1' : '0';
      case 'radio': { const r = document.querySelector('#main input[type=radio][name="' + el.name + '"]:checked'); return r ? r.value : ''; }
      case 'seg': { const b = [...el.querySelectorAll('button')].find(stateOf); return b ? (b.dataset.v ?? txt(b)) : ''; }
      case 'tabs': { const b = [...el.querySelectorAll('button')].find(stateOf); return b ? (b.dataset.tab ?? txt(b)) : ''; }
      case 'menu': case 'profmenu': return (el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 40);
      case 'choice': { const a = activeMember(c.members); return a ? String(idOf(a, c.members.indexOf(a))) : ''; }
      default: return '';
    }
  };
  T.find = (key) => T.scan().find((c) => c.key === key);
  T.keys = () => T.scan().map((c) => ({ key: c.key, kind: c.kind, label: c.label, value: c.value, danger: !!c.danger }));
  const setNative = (el, v) => { const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : el instanceof HTMLSelectElement ? HTMLSelectElement.prototype : HTMLInputElement.prototype; Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, v); };
  const fire = (el, ...evs) => evs.forEach((n) => el.dispatchEvent(new Event(n, { bubbles: true })));
  const fmt = (v, step) => { const d = (String(step).split('.')[1] || '').length; return d ? v.toFixed(d) : String(Math.round(v)); };
  const pickNum = (el, cur) => {
    const min = el.min !== '' ? +el.min : 0, step = el.step && el.step !== 'any' && +el.step > 0 ? +el.step : 1;
    let max = el.max !== '' ? +el.max : (el.type === 'range' ? 100 : null);
    if (max === null) { const n = +cur + step; return fmt(n, step); }
    for (const f of [0.5, 0.25, 0.75, 0, 1]) {
      let v = min + Math.round(((max - min) * f) / step) * step; v = Math.max(min, Math.min(max, v));
      if (Math.abs(v - +cur) > 1e-9) return fmt(v, step);
    }
    return null;
  };
  // the objects the test names (curves, groups, labels) must not collide between devices that are tested at the same time
  const suffix = () => ((location.hash.match(/#\/d\/([^/]+)/) || location.hash.match(/#\/(\w+)/) || [])[1] || 'x').toLowerCase().replace(/[^a-z0-9]/g, '').slice(0, 20);
  // a running number first (a short maxLength keeps it): two renamed channels of one device must not end up with the same name,
  // the controls that carry the name in their label would be taken for one
  const nextEvt = () => { const n = +(sessionStorage.getItem('__evtN') || 0) + 1; sessionStorage.setItem('__evtN', n); return n; };   // survives the reloads of a page
  const clickEl = (b) => { b.scrollIntoView({ block: 'center' }); b.click(); };
  // operate control `key`; target undefined: another value is chosen. returns {ok, from, to, note}
  T.act = (key, target) => {
    const c = T.find(key); if (!c) return { ok: false, note: 'control gone' };
    const el = c.el, from = c.value;
    const done = (to, extra) => ({ ok: true, from, to, ...(extra || {}) });
    switch (c.kind) {
      case 'select': {
        const opts = [...el.options].filter((o) => !o.disabled && !REAL.has(o.value));
        if (target !== undefined && !opts.some((o) => o.value === target)) return { ok: false, note: 'option gone' };   // e.g. a free port that is taken meanwhile
        let v = target;
        if (v === undefined) {
          const i = opts.findIndex((o) => o.value === el.value), n = opts.length;
          for (let k = 1; k <= n; k++) { const o = opts[(i + k) % n]; if (o.value !== el.value && (o.value !== '' || opts.every((x) => x.value === ''))) { v = o.value; break; } }
        }
        if (v === undefined || v === el.value) return { ok: false, note: 'no other option' };
        el.scrollIntoView({ block: 'center' }); setNative(el, v); fire(el, 'input', 'change'); return done(el.value);
      }
      case 'cb': { el.scrollIntoView({ block: 'center' }); if (target !== undefined && (el.checked ? '1' : '0') === target) return { ok: false, note: 'already' }; el.click(); return done(el.checked ? '1' : '0'); }
      case 'range': case 'num': {
        let v = target !== undefined ? target : pickNum(el, el.value);
        if (v === null || v === undefined || v === el.value) return { ok: false, note: 'no other value' };
        el.scrollIntoView({ block: 'center' }); setNative(el, v); fire(el, 'input', 'change'); return done(el.value);
      }
      case 'color': {
        const v = target !== undefined ? target : (el.value.toLowerCase() === '#2dd4a0' ? '#d42d6a' : '#2dd4a0');
        el.scrollIntoView({ block: 'center' }); setNative(el, v); fire(el, 'input', 'change'); return done(el.value);
      }
      case 'text': {
        let v = target;
        if (v === undefined) { const cur = el.value; v = /^-?\d+$/.test(cur) ? String(+cur + 50) : 'Evt' + nextEvt() + suffix(); if (el.maxLength > 0) v = v.slice(0, el.maxLength); if (v === cur) v = cur + '1'; }
        el.scrollIntoView({ block: 'center' }); el.focus(); setNative(el, v); fire(el, 'input', 'change');
        for (const t of ['keydown', 'keyup']) el.dispatchEvent(new KeyboardEvent(t, { key: 'Enter', code: 'Enter', keyCode: 13, bubbles: true }));
        return done(v);
      }
      case 'radio': {
        const rs = [...document.querySelectorAll('#main input[type=radio][name="' + el.name + '"]')].filter((r) => !r.disabled);
        const r = target !== undefined ? rs.find((x) => x.value === target) : rs.find((x) => !x.checked);
        if (!r) return { ok: false, note: 'no other radio' }; r.click(); return done(r.value);
      }
      case 'seg': case 'tabs': {
        const bs = [...el.querySelectorAll('button')].filter((b) => !b.disabled);
        const idv = (b) => (c.kind === 'seg' ? b.dataset.v : b.dataset.tab) ?? txt(b);
        const b = target !== undefined ? bs.find((x) => idv(x) === target) : bs.find((x) => !stateOf(x));
        if (!b) return { ok: false, note: 'no other button' }; clickEl(b); return done(idv(b));
      }
      case 'choice': {
        const ms = c.members.filter((b) => !b.disabled && vis(b));
        const m = target !== undefined ? ms.find((x, i) => String(idOf(x, c.members.indexOf(x))) === target) : (ms.find((x) => !stateOf(x)) || null);
        if (!m) return { ok: false, note: 'no other member' }; clickEl(m); return done(String(idOf(m, c.members.indexOf(m))), { label: txt(m) });
      }
      case 'menu': {
        c.el.scrollIntoView({ block: 'center' }); c.el.click();
        const box = c.box, items = [...box.querySelectorAll('.menu button, [role=menuitem], [role=option]')].filter((b) => !b.disabled && vis(b));
        const ok = (b) => !stateOf(b) && !b.classList.contains('danger') && !DANGER.test(b.className + ' ' + dsk(b)) && !/save|new|add|create|saveas/i.test(dsk(b)) && !/[….]{1,3}$/.test(txt(b));   // entries that ask for a name / delete are tested by the flows
        const m = target !== undefined ? items.find((b) => txt(b) === target) : items.find(ok);
        if (!m && !items.length) return { ok: true, from, to: 'opened', note: 'menu opened, its controls are scanned next' };   // a menu panel with form controls (macro settings)
        if (!m) { c.el.click(); return { ok: false, note: 'menu without other entry (' + items.length + ')' }; }
        const lab = txt(m); m.click(); return done(lab, { label: lab });
      }
      case 'btn': {
        if (c.danger) return { ok: false, note: 'skipped: deletes' };
        // "own colour" swatch: the click opens the colour picker (showPicker needs a real click = user activation: the harness sends it with the
        // mouse, then T.afterCadd chooses a colour, which fires change on the hidden <input type=color>)
        if ('cadd' in el.dataset) { el.scrollIntoView({ block: 'center' }); const r = el.getBoundingClientRect(); return done('', { trusted: { x: r.left + r.width / 2, y: r.top + r.height / 2 } }); }
        clickEl(el);
        return done('');
      }
    }
    return { ok: false, note: 'unknown kind ' + c.kind };
  };
  T.afterCadd = () => { const p = document.querySelector('#main [data-cpicker]'); if (p) { setNative(p, '#12ab9c'); fire(p, 'input', 'change'); } return !!p; };
  T.menuItems = (key) => { const c = T.find(key); if (!c) return []; c.el.click(); const r = [...c.box.querySelectorAll('.menu button, [role=menuitem], [role=option]')].filter((b) => vis(b)).map((b) => ({ text: txt(b), ds: { ...b.dataset }, cls: b.className })); return r; };
  T.clickSel = (sel, nth = 0) => { const e = [...document.querySelectorAll(sel)].filter(vis)[nth]; if (!e) return false; e.scrollIntoView({ block: 'center' }); e.click(); return true; };
  T.toast = () => { const e = document.querySelector('.toast'); return e ? { text: e.textContent, cls: e.className } : null; };
  T.check = () => {
    const m = document.querySelector('#main, main') || document.body;
    const txt = (m.innerText || '').trim(), bad = [];
    const walk = document.createTreeWalker(m, NodeFilter.SHOW_TEXT);
    const keyRe = /^[a-z][a-zA-Z]{1,9}(\.[a-zA-Z0-9_-]+)+$/, skip = /\.(html|json|png|gif|jpe?g|svg|js|css)$/i;
    for (let n; (n = walk.nextNode());) {
      const el = n.parentElement; if (!el || el.closest('script,style,[hidden]')) continue;
      if (!el.offsetParent && getComputedStyle(el).position !== 'fixed') continue;
      const s = n.textContent.trim(); if (!s) continue;
      if (/\bundefined\b|\bNaN\b|\[object Object\]|\bnull\b/.test(s)) bad.push('text: ' + s.slice(0, 80));
      else if (keyRe.test(s) && !skip.test(s)) bad.push('key: ' + s);
    }
    for (const a of m.querySelectorAll('[aria-label],[title],[placeholder]')) for (const at of ['aria-label', 'title', 'placeholder']) {
      const v = a.getAttribute(at); if (v && /\bundefined\b|\bNaN\b|\[object Object\]/.test(v)) bad.push(at + ': ' + v.slice(0, 80));
    }
    for (const a of document.querySelectorAll('a[href]')) {
      const h = a.getAttribute('href');
      if (h.startsWith('/') && !h.startsWith('//') && !/^\/(ui(\/|$)|static\/|api\/|xeneon$)/.test(h)) bad.push('classic link: ' + h.slice(0, 80));
    }
    const de = document.documentElement;
    return { len: txt.length, bad: [...new Set(bad)].slice(0, 6), over: de.scrollWidth > de.clientWidth + 2 ? `page ${de.scrollWidth}>${de.clientWidth}` : '', hash: location.hash };
  };
})()"""

# a POST that only reads (recorded by the fetch wrapper because it is not a GET)
READ_RE = re.compile(r'/(get[A-Z]\w*|live)/?$|^/api/devices/channel$|^/api/ui/lcd/(preview|modepreview)$|/api/ui/capture/fake/')


def http(path, body=None):
    req = urllib.request.Request(BASE + path, data=json.dumps(body).encode() if body is not None else None, method='POST' if body is not None else 'GET')
    return json.load(urllib.request.urlopen(req, timeout=30))


class Tab:
    def __init__(self, idx):
        self.port, self.n, self.idx = PORT0 + idx, 0, idx
        self.errors, self.dialogs = [], []
        self.fakes = set()
        self.accept, self.prompt_text = True, 'EvTest1'

    async def start(self, session):
        while socket.socket().connect_ex(('127.0.0.1', self.port)) == 0:   # a browser of an earlier (killed) run still owns the port
            self.port += 100
        # the profile is removed at the end (a fresh profile is 150 MB when the browser may download its components: many browsers and runs filled a tmpfs once)
        self.profile = tempfile.mkdtemp(prefix='actall-')
        self.proc = subprocess.Popen(['chromium', '--headless=new', '--disable-gpu', '--no-sandbox', f'--remote-debugging-port={self.port}', '--disk-cache-size=1',
                                      '--media-cache-size=1', '--disable-component-update', '--disable-background-networking', '--no-first-run', f'--user-data-dir={self.profile}', '--window-size=1600,1000', 'about:blank'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        page = None
        for _ in range(150):
            try:
                page = next(t for t in json.load(urllib.request.urlopen(f'http://127.0.0.1:{self.port}/json')) if t['type'] == 'page'); break
            except Exception:
                await asyncio.sleep(0.2)
        self.ws = await session.ws_connect(page['webSocketDebuggerUrl'], max_msg_size=0)
        for m in ('Runtime.enable', 'Network.enable', 'Page.enable'):
            await self.call(m)
        await self.call('Page.addScriptToEvaluateOnNewDocument', source=f'window.__REAL={json.dumps(sorted(REAL_SERIALS))};' + HELPER)

    async def _note(self, msg):
        meth, p = msg.get('method'), msg.get('params', {})
        if meth == 'Runtime.exceptionThrown':
            d = p['exceptionDetails']
            self.errors.append('EXC ' + (d.get('exception', {}).get('description') or d.get('text', '?')).split('\n')[0][:200])
        elif meth == 'Runtime.consoleAPICalled' and p.get('type') == 'error':
            self.errors.append('CONSOLE ' + ' '.join(str(a.get('value', a.get('description', ''))) for a in p.get('args', []))[:200])
        elif meth == 'Network.responseReceived':
            r = p['response']
            if r['status'] >= 400 and 'favicon' not in r['url']:
                self.errors.append(f"HTTP {r['status']} {r['url'].replace(BASE, '')[:120]}")
        elif meth == 'Network.loadingFailed' and not p.get('canceled'):
            self.errors.append('NETFAIL ' + p.get('errorText', ''))
        elif meth == 'Page.javascriptDialogOpening':
            self.dialogs.append({'type': p.get('type'), 'text': p.get('message', '')[:160]})
            self.n += 1
            await self.ws.send_json({'id': self.n, 'method': 'Page.handleJavaScriptDialog', 'params': {'accept': self.accept, 'promptText': self.prompt_text}})

    async def call(self, method, **params):
        self.n += 1
        mine = self.n
        await self.ws.send_json({'id': mine, 'method': method, 'params': params})
        while True:
            msg = await self.ws.receive_json()
            await self._note(msg)
            if msg.get('id') == mine:
                return msg.get('result', {})

    async def drain(self, sec):
        end = time.time() + sec
        while time.time() < end:
            try:
                await self._note(await asyncio.wait_for(self.ws.receive_json(), timeout=max(0.05, end - time.time())))
            except asyncio.TimeoutError:
                pass

    async def ev(self, expr):
        r = await self.call('Runtime.evaluate', expression=expr, returnByValue=True, awaitPromise=True)
        if 'exceptionDetails' in r:
            self.errors.append('EVAL ' + str(r['exceptionDetails'].get('exception', {}).get('description', '?'))[:200])
        return r.get('result', {}).get('value')

    async def until(self, expr, timeout=15):
        end = time.time() + timeout
        while time.time() < end:
            if await self.ev(expr):
                return True
            await self.drain(0.15)
        return False

    # ---- safety ----
    async def assert_fake(self):
        """the page that is open must belong to a fake serial (or be one of the non-device pages)"""
        h = await self.ev('location.hash') or ''
        m = re.match(r'#/d/([^/]+)', h)
        if m:
            s = urllib.request.unquote(m.group(1))
            if s not in self.fakes:
                raise SystemExit(f'SAFETY: page {h} belongs to {s}, which is not a fake serial')
        elif h and not re.match(r'#/(settings|macros|apps|cluster)?(/|$)', h):
            raise SystemExit(f'SAFETY: unknown page {h}')

    async def assert_writes_fake(self, recs):
        for r in recs:
            try:
                b = json.loads(r.get('body') or '{}')
            except Exception:
                continue
            s = b.get('deviceId') if isinstance(b, dict) else None
            if isinstance(s, str) and s and s not in self.fakes and s != 'cluster':
                raise SystemExit(f'SAFETY: the page wrote to {s}, which is not a fake serial: {r["m"]} {r["url"]}')

    # ---- navigation / settling ----
    async def load(self, hash_):
        await self.call('Page.navigate', url=f'{BASE}/ui/{hash_}')
        await self.drain(0.5)
        await self.ready()

    async def reload(self):
        await self.call('Page.reload')
        await self.drain(0.5)
        await self.ready()

    async def goto(self, hash_):
        # the markup of the page that is open is marked old: the route draws the new page a moment later (modules, device data), and until then
        # the old controls must not be taken for the new page's
        await self.ev(f"(() => {{ for (const e of document.querySelectorAll('#main > *')) e.dataset.old = '1'; const h = {json.dumps(hash_)}; if (location.hash === h) window.dispatchEvent(new HashChangeEvent('hashchange')); else location.hash = h; }})()")
        await self.drain(0.4)
        await self.ready()

    async def ready(self):
        # the page shell appears first, its content a moment later (device data, lazy modules)
        await self.until("!!document.querySelector('#main > :not([data-old])')", 25)
        await self.until("(document.querySelector('#main > :not([data-old])')?.innerText || '').trim().length >= 40", 7)
        await self.stable()

    async def stable(self, quiet=0.4, maxw=2.5):
        """the page is still when its markup did not change for `quiet` seconds (pages with live values never are: at most maxw)"""
        end, last, since = time.time() + maxw, None, time.time()
        while time.time() < end:
            cur = await self.ev("(document.querySelector('#main')||document.body).innerHTML.length + ':' + (window.__T ? window.__T.log.filter(r => !r.done).length : 0)")
            if cur != last:
                last, since = cur, time.time()
            elif time.time() - since >= quiet and str(cur).endswith(':0'):
                return
            await self.drain(0.12)

    async def settle(self, since, min_wait=0.4, quiet=0.35, maxw=7):
        """wait until the writes after index `since` are answered and nothing was written for `quiet` seconds (debounced controls write after 300 ms)"""
        t0 = time.time()
        await self.drain(min_wait)
        while time.time() - t0 < maxw:
            st = await self.ev(f"(() => {{ const l = window.__T.log.slice({since}); const last = l.reduce((a, r) => Math.max(a, r.t2 || r.t), 0); return [l.filter(r => !r.done).length, last ? Date.now() - last : 1e9]; }})()") or [0, 1e9]
            if st[0] == 0 and st[1] >= quiet * 1000:
                return
            await self.drain(0.12)

    async def writes_since(self, since):
        for _ in range(25):   # a request that was sent just now (debounced controls) is still on its way
            if not await self.ev(f'window.__T.log.slice({since}).some((r) => !r.done)'):
                break
            await self.drain(0.12)
        recs = await self.ev(f'window.__T.log.slice({since})') or []
        out = []
        for r in recs:
            if READ_RE.search(r['url'].split('?')[0]):
                continue
            js = r.get('json') or {}
            out.append({'m': r['m'], 'url': r['url'], 'body': (r.get('body') or '')[:1500], 'http': r.get('status'), 'status': js.get('status') if isinstance(js, dict) else None,
                        'msg': (js.get('message') if isinstance(js, dict) else None) or r.get('text') or r.get('err')})
        await self.assert_writes_fake(recs)
        return out

    async def until_val(self, expr, want, timeout=3.0):
        """read `expr` until it equals `want` (the page redraws a moment after the write); returns the last value"""
        end, got = time.time() + timeout, None
        while True:
            got = await self.ev(expr)
            if got == want or time.time() > end:
                return got
            await self.drain(0.2)

    async def logn(self):
        return await self.ev('window.__T ? window.__T.log.length : 0') or 0


# ---------------------------------------------------------------------------------------------------------------------------------
# per page
# ---------------------------------------------------------------------------------------------------------------------------------
# controls whose label carries a name the test typed itself (a renamed fan: "Evt3testcc · Effekt"): the label is only theirs after the rename,
# so the value seen first is not the one the page started with and they are neither put back nor compared (the control under its first
# label, and the "all" controls, restore the state)
TYPED = re.compile(r'Evt\d+')
# value controls that are page state only (nothing to send): the settings table's page size, the filter fields of lists, drafts of the curve editor
LOCAL_OK = re.compile(r'^(select\|(size|lcdTarget|hwPick|ntTarget|nlayout|capFormat\w*|mzone)\||range\|paintBright\||text\|(kaQ|[^|]*search)|search|b\|cdot\|cdot)', re.I)
# editors whose controls change what the other controls edit (the Nexus screen editor: layout, tile, tile type): the controls are put back, the result
# is not compared (the same key means another object after a layout / tile was chosen); pw/nxact.js tests that editor in detail
NO_RESTORE_CHECK = {('p5-nexus', 'nexus')}
RESTORE_KINDS = ('select', 'cb', 'range', 'num', 'color', 'text', 'radio', 'seg', 'tabs', 'menu', 'choice')   # kinds the original value of which is put back and compared
VALUE_KINDS = ('select', 'cb', 'range', 'num', 'color', 'text', 'radio')
STATE_KINDS = ('seg', 'tabs', 'choice', 'menu')
ORDER = {k: 0 for k in VALUE_KINDS} | {'btn': 1} | {k: 2 for k in STATE_KINDS} | {'profmenu': 9}   # values, then the buttons that send them, then other selections


# refusals of the backend that are the right answer to what the test sent (the UI shows the message): regex on the message
REFUSALS_OK = re.compile(r'At least one button must keep the left click', re.I)


def carries_colour(writes, hexv):
    """is the colour `hexv` in one of the request bodies (red / green / blue numbers in this order, or the hex text)?"""
    h = str(hexv).lower().lstrip('#')
    if len(h) != 6:
        return True
    r, g, b = int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16)
    for w in writes:
        body = (w.get('body') or '').lower()
        if h in body or re.search(rf'"red":\s*{r}\b[^{{}}]{{0,60}}"green":\s*{g}\b[^{{}}]{{0,60}}"blue":\s*{b}\b', body):
            return True
    return False


def carries_value(writes, v):
    """is the value (a number, or a text) a token of one of the request bodies?"""
    v = str(v)
    for w in writes:
        body = w.get('body') or ''
        if re.search(rf'(?<![\w.]){re.escape(v)}(?![\w.])', body) or f'"{v}"' in body:
            return True
    return False


def judge(writes, tab_errors, toast):
    """result string of one action from its writes / errors / toast"""
    res = []
    if tab_errors:
        res.append('error:' + tab_errors[0][:100])
    bad = [w for w in writes if w['http'] is None or w['http'] >= 400]
    if bad:
        res.append('fail:http ' + str(bad[0]['http']) + ' ' + bad[0]['url'])
    refused = [w for w in writes if w['http'] and w['http'] < 400 and w['status'] != 1]
    if refused:
        ok_ref = REFUSALS_OK.search(str(refused[0]['msg']))
        res.append(('refused-ok:' if ok_ref else 'refused:') + str(refused[0]['msg'])[:80] + ' <' + refused[0]['url'] + '>')
    gap = [w for w in writes if 'nicht emuliert' in str(w.get('msg'))]
    if gap:   # the dev server remembered nothing of this write (devserver.py fingerprint()): the UI cannot read the change back
        res.append('fakegap:' + gap[0]['url'])
    return res


async def operate(tab, ctl, page, state, restore_val=None):
    """operate one control; returns the control record"""
    await tab.assert_fake()
    rec = {'key': ctl['key'], 'kind': ctl['kind'], 'label': ctl.get('label', ''), 'from': ctl.get('value')}
    since, e0, d0 = await tab.logn(), len(tab.errors), len(tab.dialogs)
    await tab.ev("document.querySelector('.toast')?.remove()")   # a toast seen afterwards belongs to this action
    r = await tab.ev(f"window.__T.act({json.dumps(ctl['key'])}, {json.dumps(restore_val) if restore_val is not None else 'undefined'})") or {}
    if not r.get('ok'):
        rec.update(result='skip:' + r.get('note', '?'))
        return rec
    if r.get('trusted'):   # a real click (user activation)
        x, y = r['trusted']['x'], r['trusted']['y']
        for typ in ('mousePressed', 'mouseReleased'):
            await tab.call('Input.dispatchMouseEvent', type=typ, x=x, y=y, button='left', clickCount=1)
        await tab.drain(0.2)
        await tab.ev('window.__T.afterCadd()')
    rec['to'] = r.get('to')
    if r.get('label'):
        rec['item'] = r['label']
    await tab.settle(since)
    if await tab.logn() > since:   # a write was sent: the page redraws from the server's answer a moment later, the next scan must see that
        await tab.stable(0.3, 1.5)
    toast = await tab.ev('window.__T.toast()')
    writes = await tab.writes_since(since)
    rec['writes'] = writes
    rec['dialogs'] = tab.dialogs[d0:]
    errs = tab.errors[e0:]
    rec['errors'] = errs[:3]
    rec['toast'] = (toast or {}).get('text')
    res = judge(writes, errs, toast)
    # in place readback
    rec['now'] = None
    keys = await tab.ev('window.__T.keys()') or []
    cur = next((k for k in keys if k['key'] == ctl['key']), None)
    if cur is not None:
        rec['now'] = cur['value']
    if writes and not any(x.startswith(('fail', 'refused')) for x in res):
        rec['persisted'] = True
        if ctl['kind'] == 'color' and not carries_colour(writes, r.get('to')):
            res.append(f"sent-without-colour:{r.get('to')}")
    exp = r.get('to')
    if cur is not None and exp is not None and ctl['kind'] in ('select', 'cb', 'color', 'seg', 'tabs', 'radio', 'text') and cur['value'] != exp and not (ctl['kind'] == 'color' and str(cur['value']).lower() == str(exp).lower()):
        await tab.drain(1.5)   # a poll that was on its way before the write can redraw the old value for a moment
        keys = await tab.ev('window.__T.keys()') or []
        cur = next((k for k in keys if k['key'] == ctl['key']), cur)
        rec['now'] = cur['value']
    if ctl['kind'] in ('range', 'num') and cur is not None and exp is not None:
        if cur['value'] != exp:
            rec['clamped'] = cur['value']   # the page rounded / clamped the value itself: noted, not a problem
    elif cur is not None and ctl['kind'] in ('select', 'cb', 'color', 'seg', 'tabs', 'radio', 'text') and cur['value'] != exp:
        if not (ctl['kind'] == 'color' and str(cur['value']).lower() == str(exp).lower()) and not (ctl['kind'] == 'select' and cur['value'] == '' and writes) and not LOCAL_OK.search(ctl['key']):   # "+ add ..." selects go back to their placeholder
            res.append(f"readback:inplace {exp!r} -> {cur['value']!r}")
    rec['result'] = ';'.join(res) or ('ok' if writes else 'nowrite')
    return rec


PICKERS = {'key', 'mkey', 'area', 'xarea', 'ntile', 'edit', 'i'}   # data-* names of the buttons that choose what the editor beside them edits
SIG_CAP = int(os.environ.get('SIG_CAP', '2'))   # controls of the same kind (e.g. the ten equalizer sliders) operated per page at most


def pick_next(ctls, done, pending=False):
    seen = {}
    for k, _ in done:
        seen[k.rsplit('#', 1)[0]] = seen.get(k.rsplit('#', 1)[0], 0) + 1
    save_like = lambda c: c['kind'] == 'btn' and re.search(r'save|apply|primary|\|ok\||add|create', c['key'].lower())
    todo = [c for c in ctls if (c['key'], state_ctx(ctls)) not in done and c['kind'] != 'profmenu'
            and (seen.get(c['key'].rsplit('#', 1)[0], 0) < SIG_CAP or (pending and save_like(c)))]   # edits waiting: a save button is pressed again (other tab / key)
    todo = [c for c in todo if not (c['kind'] == 'btn' and c.get('danger'))]
    def rank(c):
        parts = c['key'].split('|')
        if c['kind'] in ('btn', 'choice') and len(parts) > 2 and any(t in PICKERS for t in parts[2].split(',')):
            return -1   # a key / area / tile is picked first, then its editor is used
        if c['kind'] != 'btn':
            return ORDER.get(c['kind'], 5)
        k = c['key'].lower()
        # save / apply first (they send the edits), then the other buttons, "reset" / "clear" last (they throw the edits away)
        return 1.0 if re.search(r'save|apply|primary|\|ok\||add|create', k) else 1.9 if re.search(r'reset|clear|flat|abort|cancel|default', k) else 1.5
    todo.sort(key=rank)
    return todo[0] if todo else None


def state_ctx(ctls):
    """visited keys are valid per state of the segmented controls / tab strips / tile groups of the page (a tab switch shows other controls, a picked key another editor)"""
    return '|'.join(f"{c['key']}={c['value']}" for c in ctls if c['kind'] in ('seg', 'tabs', 'choice'))


async def profile_flow(tab, page):
    """user profile menu (header of every device with profiles): create 'EvTest1' (prompt), switch to it and back, delete it again (confirm)"""
    keys = await tab.ev('window.__T.keys()') or []
    pm = next((k for k in keys if k['kind'] == 'profmenu'), None)
    if not pm:
        return
    serial = (re.match(r'#/d/([^/]+)', await tab.ev('location.hash')) or [0, ''])[1]
    out = {'key': pm['key'], 'kind': 'profile-flow', 'label': pm['label'], 'steps': []}
    page['controls'].append(out)

    async def step(name, js, expect_text=None):
        since, e0, d0 = await tab.logn(), len(tab.errors), len(tab.dialogs)
        await tab.assert_fake()
        await tab.ev(js)
        await tab.settle(since, 0.7)
        await tab.stable()
        toast = await tab.ev('window.__T.toast()')
        w = await tab.writes_since(since)
        res = judge(w, tab.errors[e0:], toast)
        st = {'step': name, 'writes': w, 'dialogs': tab.dialogs[d0:], 'result': ';'.join(res) or ('ok' if w else 'nowrite')}
        out['steps'].append(st)
        return st

    menu_js = lambda sel: f"(() => {{ document.querySelector('[data-pmenu]').click(); const b = document.querySelector({json.dumps(sel)}); if (!b) return false; b.click(); return true; }})()"
    before = await tab.ev("JSON.stringify([...document.querySelectorAll('[data-prof]')].map(b => b.dataset.prof))")
    orig_active = await tab.ev("document.querySelector('[data-pmenu] b')?.textContent")
    can_delete = bool(await tab.ev(f"""(async () => {{ const m = await import('/static/ui/js/app.js'); const d = m.store.devices.find((x) => x.serial === {json.dumps(serial)}); return !!d && (d.methods || []).includes('DeleteDeviceProfile'); }})()"""))
    names = "(() => { document.querySelector('[data-pmenu]').click(); const r = JSON.stringify([...document.querySelectorAll('[data-prof]')].map(b => b.dataset.prof)); document.querySelector('[data-pmenu]').click(); return r; })()"
    active = "document.querySelector('[data-pmenu] b')?.textContent"
    tab.prompt_text, tab.accept = 'EvTest1', True
    await step('save-as', menu_js('[data-prof-act=save]'))
    for _ in range(15):
        after = await tab.ev(names)
        if 'EvTest1' in (after or ''): break
        await tab.drain(0.2)
    if 'EvTest1' not in (after or ''):
        out['steps'][-1]['result'] += ';readback: EvTest1 not listed after save-as ' + str(after)
    await step('switch-new', menu_js('[data-prof="EvTest1"]'))
    act = await tab.until_val(active, 'EvTest1')
    if act != 'EvTest1':
        out['steps'][-1]['result'] += f';readback: active profile {act!r} after switching to EvTest1'
    await step('switch-back', menu_js(f'[data-prof={json.dumps(orig_active)}]'))
    act = await tab.until_val(active, orig_active)
    if act != orig_active:
        out['steps'][-1]['result'] += f';readback: active profile {act!r} after switching back to {orig_active!r}'
    if can_delete:
        await step('delete-new', menu_js('[data-prof-del="EvTest1"]'))
        for _ in range(15):
            after = await tab.ev(names)
            if 'EvTest1' not in (after or ''): break
            await tab.drain(0.2)
        if 'EvTest1' in (after or ''):
            out['steps'][-1]['result'] += f';readback: profiles {after} after delete (before {before})'
    else:   # the driver has no DeleteDeviceProfile: the page must not offer a delete entry
        has_del = await tab.ev("(() => { document.querySelector('[data-pmenu]').click(); const r = !!document.querySelector('[data-prof-del]'); document.querySelector('[data-pmenu]').click(); return r; })()")
        out['steps'].append({'step': 'delete-new', 'writes': [], 'dialogs': [], 'result': 'ok' if not has_del else 'offered a delete entry although the driver has no DeleteDeviceProfile'})
        out['note'] = 'driver without DeleteDeviceProfile: the profile EvTest1 stays'
    out['result'] = ';'.join(s['result'] for s in out['steps'] if s['result'] not in ('ok',)) or 'ok'
    page['dialogs'] += [d for s in out['steps'] for d in s['dialogs']]


async def colour_profile_flow(tab, page):
    """keyboard colour profiles (menu under the keyboard / beside it in studio): save as 'EvTest1' (prompt), switch to it, delete it again (confirm)"""
    if not await tab.ev("!!document.querySelector('#main [data-kpmenu]')"):
        return
    out = {'key': 'kpmenu-flow', 'kind': 'colour-profile-flow', 'label': 'colour profiles', 'steps': []}
    page['controls'].append(out)
    label = "document.querySelector('#main [data-kpmenu] b')?.textContent"
    names = "(() => { document.querySelector('#main [data-kpmenu]').click(); const r = JSON.stringify([...document.querySelectorAll('#main [data-kprof]')].map(b => b.dataset.kprof)); document.querySelector('#main [data-kpmenu]').click(); return r; })()"

    async def step(name, sel, expect):
        since, e0, d0 = await tab.logn(), len(tab.errors), len(tab.dialogs)
        await tab.assert_fake()
        ok = await tab.ev(f"(() => {{ document.querySelector('#main [data-kpmenu]').click(); const b = document.querySelector({json.dumps(sel)}); if (!b) return false; b.click(); return true; }})()")
        await tab.settle(since, 0.7)
        await tab.stable()
        w = await tab.writes_since(since)
        res = judge(w, tab.errors[e0:], await tab.ev('window.__T.toast()'))
        if not ok:
            res.append('missing entry ' + sel)
        if not w and ok:
            res.append('nowrite')
        got = await tab.until_val(expect[0], expect[1]) if expect else None
        if expect and got != expect[1]:
            res.append(f'readback: {expect[2]} is {got!r}, expected {expect[1]!r}')
        out['steps'].append({'step': name, 'writes': w, 'dialogs': tab.dialogs[d0:], 'result': ';'.join(res) or 'ok'})

    orig = await tab.ev(label)
    tab.prompt_text, tab.accept = 'EvTest1', True
    await step('save-as', '#main [data-ksaveas]', None)
    lst = json.loads(await tab.ev(names) or '[]')
    if 'EvTest1' not in lst:
        out['steps'][-1]['result'] += f';readback: EvTest1 not listed after save-as {lst}'
    await step('switch', '#main [data-kprof="EvTest1"]', (label, 'EvTest1', 'current colour profile'))
    serial = (re.match(r'#/d/([^/]+)', await tab.ev('location.hash')) or [0, ''])[1]
    can_delete = bool(await tab.ev(f"""(async () => {{ const m = await import('/static/ui/js/app.js'); const d = m.store.devices.find((x) => x.serial === {json.dumps(serial)}); return !!d && (d.methods || []).includes('DeleteKeyboardProfile'); }})()"""))
    if can_delete:
        await step('delete', '#main [data-kdel]', None)
        lst = json.loads(await tab.ev(names) or '[]')
        if 'EvTest1' in lst:
            out['steps'][-1]['result'] += f';readback: EvTest1 still listed after delete {lst}'
        cur = await tab.until_val(label, 'default')
        if cur != 'default':
            out['steps'][-1]['result'] += f";readback: current colour profile {cur!r} after delete (driver: 'default')"
    else:   # the layout fakes kbtest-* have no driver methods: no delete entry, the profile stays
        has_del = await tab.ev("(() => { document.querySelector('#main [data-kpmenu]').click(); const r = !!document.querySelector('#main [data-kdel]'); document.querySelector('#main [data-kpmenu]').click(); return r; })()")
        out['steps'].append({'step': 'delete', 'writes': [], 'dialogs': [], 'result': 'ok' if not has_del else 'offered a delete entry although the driver has no DeleteKeyboardProfile'})
        cur = await tab.ev(label)
    if orig not in ('default', cur) and orig:
        await step('back', f'#main [data-kprof="{orig}"]', (label, orig, 'current colour profile'))
    out['result'] = ';'.join(s['result'] for s in out['steps'] if s['result'] != 'ok') or 'ok'
    page['dialogs'] += [d for s in out['steps'] for d in s['dialogs']]


async def macro_flow(tab, page, view, compact_sigs):
    """macros: create 'EvTest1', add a step of every kind, run the generic controls on that macro (step settings, run settings), then delete its
    steps and the macro itself. Macros that exist already are only looked at."""
    out = {'key': 'macro-flow', 'kind': 'macro-flow', 'label': 'create, add steps, edit, delete', 'steps': []}
    page['controls'].append(out)

    async def step(name, js, want_write=True):
        since, e0, d0 = await tab.logn(), len(tab.errors), len(tab.dialogs)
        await tab.assert_fake()
        ok = await tab.ev(js)
        await tab.settle(since, 0.7)
        await tab.stable()
        w = await tab.writes_since(since)
        res = judge(w, tab.errors[e0:], await tab.ev('window.__T.toast()'))
        if ok is False:
            res.append('control missing')
        if want_write and not w and ok is not False:
            res.append('nowrite')
        out['steps'].append({'step': name, 'writes': w, 'dialogs': tab.dialogs[d0:], 'result': ';'.join(res) or 'ok'})

    await tab.goto('#/macros/new')
    await step('create', "(() => { const f = document.querySelector('[data-new]'); if (!f) return false; f.name.value = 'EvTest1'; f.requestSubmit(); return true; })()")
    mid = await tab.ev("(location.hash.match(/#\\/macros\\/(\\d+)/) || [])[1]")
    if not mid:
        out['steps'][-1]['result'] += ';readback: no macro page after create (hash ' + str(await tab.ev('location.hash')) + ')'
        out['result'] = ';'.join(x['result'] for x in out['steps'] if x['result'] != 'ok')
        return
    fill = {3: "const s = d.querySelector('[data-code]'); s.value = s.options[Math.min(2, s.options.length - 1)].value; s.dispatchEvent(new Event('change', {bubbles: true}));",
            9: "const s = d.querySelector('[data-code]'); s.value = s.options[Math.min(1, s.options.length - 1)].value; s.dispatchEvent(new Event('change', {bubbles: true}));",
            5: "const i = d.querySelector('[data-ms]'); i.value = '120'; i.dispatchEvent(new Event('input', {bubbles: true}));",
            6: "const i = d.querySelector('[data-text]'); i.value = 'hello'; i.dispatchEvent(new Event('input', {bubbles: true}));",
            20: "const x = d.querySelector('[data-x]'), y = d.querySelector('[data-y]'); x.value = '10'; y.value = '20';"}
    for kind in (3, 9, 5, 6, 20):
        await step(f'open-draft-{kind}', f"(() => {{ const c = document.querySelector('[data-addk=\"{kind}\"]'); if (!c) return false; c.click(); return true; }})()", False)
        await tab.drain(0.4)
        await step(f'add-{kind}', f"(() => {{ const d = document.querySelector('[data-draft]'); if (!d) return false; {fill[kind]} d.querySelector('[data-ok]').click(); return true; }})()")
    n = await tab.ev("document.querySelectorAll('.mc-step[data-i]').length")
    if n != 5:
        out['steps'][-1]['result'] += f';readback: {n} steps after adding 5'
    # the generic controls (open a step, hold / repeat, run settings in the menu, ...) on the macro that was made
    sub = await test_page(tab, 'macros', 'macro EvTest1', 'page', 'macro/EvTest1', f'#/macros/{mid}', view, {}, flows=set())
    page['controls'] += [dict(c, key='macro EvTest1: ' + c['key']) for c in sub['controls']]
    page['errors'] += sub['errors']; page['notes'] += sub['notes']; page['dialogs'] += sub['dialogs']
    for k in ('reload', 'restore', 'check_end'):
        if sub.get(k): page[k + '_macro'] = sub[k]
    if (sub.get('restore') or {}).get('mismatch'):
        page.setdefault('extra_problems', []).extend('macro restore: ' + str(m) for m in sub['restore']['mismatch'])
    await tab.goto(f'#/macros/{mid}')
    for i in range(6):
        if not await tab.ev("!!document.querySelector('.mc-step[data-i] [data-del]')"):
            break
        await step(f'delete-step-{i}', "(() => { const b = document.querySelector('.mc-step[data-i] [data-del]'); if (!b) return false; b.click(); return true; })()")
    tab.accept = True
    await step('delete-macro', "(() => { document.querySelector('[data-more]').click(); const b = document.querySelector('[data-delmacro]'); if (!b) return false; b.click(); return true; })()")
    await tab.goto('#/macros')
    left = await tab.ev("[...document.querySelectorAll('#nav [data-macsec]')].map(b => b.textContent.trim()).join(',')")
    if 'EvTest1' in (left or ''):
        out['steps'][-1]['result'] += f';readback: macro list still has EvTest1 after the delete ({left})'
    out['result'] = ';'.join(x['result'] for x in out['steps'] if x['result'] != 'ok') or 'ok'
    page['dialogs'] += [d for st in out['steps'] for d in st['dialogs']]


async def curve_flow(tab, page, serial):
    """fan curves: create a curve (editor, "+ new curve", name, save), open it again and delete it (confirm). The name is made from the serial,
    the temperature profiles are shared by all devices"""
    name = 'Ev' + re.sub(r'[^a-z0-9]', '', serial.lower())
    out = {'key': 'curve-flow', 'kind': 'curve-flow', 'label': f'create and delete the curve {name}', 'steps': []}
    page['controls'].append(out)

    async def step(label, js, want_write=True):
        since, e0, d0 = await tab.logn(), len(tab.errors), len(tab.dialogs)
        await tab.assert_fake()
        ok = await tab.ev(js)
        await tab.settle(since, 0.7)
        await tab.stable()
        w = await tab.writes_since(since)
        res = judge(w, tab.errors[e0:], await tab.ev('window.__T.toast()'))
        if ok is False:
            res.append('control missing')
        if want_write and not w and ok is not False:
            res.append('nowrite')
        out['steps'].append({'step': label, 'writes': w, 'dialogs': tab.dialogs[d0:], 'result': ';'.join(res) or 'ok'})

    exists = f"fetch('/api/temperatures/').then((r) => r.json()).then((j) => Object.keys(j.data || {{}}).includes({json.dumps(name)}))"
    base = f'#/d/{serial}/fans/edit/all'
    await tab.goto(base)
    await step('new-curve', "(() => { const b = document.querySelector('#main [data-chip=\"new\"]'); if (!b) return false; b.click(); return true; })()", False)
    await tab.drain(0.3)
    await step('name', f"(() => {{ const i = document.querySelector('#main [data-cv-name]'); if (!i) return false; i.value = {json.dumps(name)}; i.dispatchEvent(new Event('input', {{bubbles: true}})); return true; }})()", False)
    await step('save', "(() => { const b = document.querySelector('#main [data-cv-save]'); if (!b || b.disabled) return false; b.click(); return true; })()")
    if not await tab.ev(exists):
        out['steps'][-1]['result'] += f';readback: the curve {name} is not in /api/temperatures/ after the save'
    await tab.goto(base)
    await step('pick-own', f"(() => {{ const b = document.querySelector('#main [data-chip={json.dumps(name)}]'); if (!b) return false; b.click(); return true; }})()", False)
    tab.accept = True
    await step('delete', "(() => { const b = document.querySelector('#main [data-cv-del]'); if (!b) return false; b.click(); return true; })()")
    if await tab.ev(exists):
        out['steps'][-1]['result'] += f';readback: the curve {name} is still in /api/temperatures/ after the delete'
    out['result'] = ';'.join(x['result'] for x in out['steps'] if x['result'] != 'ok') or 'ok'
    page['dialogs'] += [d for st in out['steps'] for d in st['dialogs']]


async def view_flow(tab, page, view):
    """the Kompakt / Studio switch of keyboards and mice: one click, the request, the page shows the other view, back"""
    has = await tab.ev("!!document.querySelector('#main [data-kview] button')")
    if not has:
        return
    other = 'studio' if view == 'compact' else 'compact'
    since, e0 = await tab.logn(), len(tab.errors)
    await tab.assert_fake()
    await tab.ev(f"window.__T.clickSel('#main [data-kview] button[data-v=\"{other}\"]')")
    await tab.settle(since, 0.7)
    w = await tab.writes_since(since)
    now = await tab.ev("document.querySelector('#main [data-kview] button[aria-pressed=true]')?.dataset.v")
    res = judge(w, tab.errors[e0:], None)
    if not w:
        res.append('nowrite')
    if now != other:
        res.append(f'readback:view {now!r}')
    chk = await tab.ev('window.__T.check()') or {}
    if chk.get('len', 0) < 40:
        res.append('empty page in the other view')
    # back (the layout key viewStyle is global for the server)
    since = await tab.logn()
    await tab.ev(f"window.__T.clickSel('#main [data-kview] button[data-v=\"{view}\"]')")
    await tab.settle(since, 0.7)
    page['controls'].append({'key': 'view-switch', 'kind': 'view', 'label': f'{view} -> {other} -> {view}', 'writes': w, 'result': ';'.join(res) or 'ok'})


async def test_page(tab, serial, product, cat, sec, hash_, view, compact_sigs, flows=None, ops=True):
    flows = flows if flows is not None else set()
    page = {'view': view, 'serial': serial, 'product': product, 'category': cat, 'sec': sec, 'hash': hash_, 'controls': [], 'errors': [], 'dialogs': [], 'notes': []}
    t0 = time.time()
    tab.errors.clear(); tab.dialogs.clear()
    try:
        await tab.goto(hash_)
        await tab.assert_fake()
        page['check'] = await tab.ev('window.__T.check()') or {}
        page['errors'] = tab.errors[:5]
        keys0 = await tab.ev('window.__T.keys()') or []
        sig = sorted(k['key'] for k in keys0)
        page['n_controls_initial'] = len(keys0)
        if view == 'studio' and compact_sigs.get((serial, sec)) == sig:
            page['skipped'] = 'same controls as the compact page'
            return page
        if not ops:
            page['skipped'] = 'looked at only (objects that are not made by the test)'
            return page
        if view == 'compact':
            compact_sigs[(serial, sec)] = sig
        done, changed, pending, order = set(), {}, [], []
        initial = {k['key']: k['value'] for k in keys0}
        # ---- 1. operate ----
        async def run_op(nxt):
            nonlocal pending
            h_before = await tab.ev('location.hash')
            rec = await operate(tab, nxt, page, None)
            page['controls'].append(rec)
            if VERBOSE:
                print('   ', time.strftime('%X'), serial, sec, rec['key'], rec.get('from'), '->', rec.get('to'), rec['result'], flush=True)
            if nxt['kind'] in VALUE_KINDS or nxt['kind'] in ('seg', 'tabs', 'menu', 'choice'):
                if rec['result'] != 'skip' and not rec['result'].startswith('skip') and rec.get('to') is not None:
                    if rec['key'] not in changed:
                        # the value the page had when it was opened (an earlier control may have changed it, e.g. "effect for all")
                        changed[rec['key']] = {'orig': initial.get(rec['key'], nxt['value']), 'kind': nxt['kind'], 'rec': rec}
                        order.append(rec['key'])
                    changed[rec['key']]['last'] = rec.get('now')
                    # a select that only picks what is edited (LOCAL_OK, e.g. the display of a hub with two LCDs) is no edit that waits for a save
                    # button: put in again after every redraw it would move the following edits to another display than the one restore checks
                    if nxt['kind'] in VALUE_KINDS and not rec.get('writes') and rec.get('persisted') is None and not LOCAL_OK.search(rec['key']):
                        pending.append(rec)
            elif nxt['kind'] == 'btn' and not rec.get('writes') and pending and rec.get('toast') and 'warn' in str((await tab.ev('window.__T.toast()') or {}).get('cls', '')):
                # the page refused the combination of edits itself (client side validation, e.g. "Hold" and "On release" do not work together):
                # that is correct; the edits are taken back one by one (last first) until the button sends something
                rec['result'] = 'refused-ui:' + str(rec['toast'])[:80]
                for p in reversed(list(pending)):
                    await tab.ev(f"window.__T.act({json.dumps(p['key'])}, {json.dumps(p.get('from'))})")
                    p['reverted'] = True
                    pending.remove(p)
                    since2 = await tab.logn()
                    await tab.ev(f"window.__T.act({json.dumps(nxt['key'])})")
                    await tab.settle(since2)
                    w2 = await tab.writes_since(since2)
                    if w2:
                        rec['writes'] = w2; rec['retried_after_reverting'] = p['key']
                        break
                if rec.get('writes'):
                    await tab.goto(await tab.ev('location.hash'))
                    vals = {k['key']: k['value'] for k in (await tab.ev('window.__T.keys()') or [])}
                    for p in list(pending):
                        if vals.get(p['key']) is not None and str(vals[p['key']]).lower() != str(p.get('from')).lower():
                            p['saved_by'] = rec['key']; p['persisted'] = True; pending.remove(p)
            elif nxt['kind'] == 'btn' and pending and any('/api/ui/layout/update' not in w['url'] for w in rec.get('writes') or []):
                # (a button that only stores an interface setting, e.g. "create own colour" of the colour slots, is no save button)
                # which of the edits that sent nothing yet did this button send? read the page again from the server: a value that is still there
                # (or that the page reshaped, e.g. sorted curve points) was saved, one that went back to what it was is not sent
                # (a redraw dropped it, or it belongs to another save button) and is put in again for the next button
                await tab.goto(await tab.ev('location.hash'))
                vals = {k['key']: k['value'] for k in (await tab.ev('window.__T.keys()') or [])}
                still = []
                low = lambda v: str(v).lower()
                for p in pending:
                    cur_v = vals.get(p['key'])
                    if p['kind'] == 'color':   # a colour was sent by this button when its request carries it
                        sent = carries_colour(rec['writes'], p.get('to'))
                    elif cur_v is None:        # the control is not on the page after the redraw (another tab): the request has to show it
                        sent = carries_value(rec['writes'], p.get('to'))
                    else:
                        sent = low(cur_v) == low(p.get('to')) or low(cur_v) != low(p.get('from'))
                    if sent:
                        p['saved_by'] = rec['key']; p['persisted'] = True
                        if p['kind'] in ('range', 'num', 'select', 'text') and not carries_value(rec['writes'], p.get('to')):
                            page['notes'].append(f"carry: {p['key']} = {p.get('to')!r} not found in the request of {rec['key']} (scaled / encoded, or not sent?)")
                    else:
                        still.append(p)
                        await tab.ev(f"window.__T.act({json.dumps(p['key'])}, {json.dumps(p.get('to'))})")
                pending = still
            if pending and rec.get('writes') and nxt['kind'] != 'btn':
                # an immediate write redraws the page and drops the edits that wait for a save button: put them in again
                vals = {k['key']: k['value'] for k in (await tab.ev('window.__T.keys()') or [])}
                for p in pending:
                    if p['key'] in vals and str(vals[p['key']]).lower() != str(p.get('to')).lower():
                        await tab.ev(f"window.__T.act({json.dumps(p['key'])}, {json.dumps(p.get('to'))})")
                        page['notes'].append(f"redraw dropped the unsaved edit {p['key']} after {rec['key']} (put in again)")
            h_after = await tab.ev('location.hash')
            if h_after != h_before:
                page['notes'].append(f'hash {h_before} -> {h_after} by {rec["key"]}')
                await tab.assert_fake()

        for _ in range(MAX_OPS):
            ctls = await tab.ev('window.__T.keys()') or []
            nxt = pick_next(ctls, done, bool(pending))
            if not nxt:
                break
            done.add((nxt['key'], state_ctx(ctls)))
            await run_op(nxt)
        # edits are still waiting (the operation limit came first, or another context showed the same fields again): press the save buttons that are there
        for _ in range(3):
            if not pending:
                break
            ctls = await tab.ev('window.__T.keys()') or []
            saves = [c for c in ctls if c['kind'] == 'btn' and not c.get('danger') and re.search(r'save|apply|primary|\|ok\||add|create', c['key'].lower()) and not re.search(r'ksaveas|ks-plus', c['key'])]
            # a real save button first: "apply" also names buttons that only change the draft (the mouse card's "to all zones")
            saves.sort(key=lambda c: 0 if 'save' in c['key'].lower() else 1)
            if not saves:
                break
            await run_op(saves[0])
        for p in pending:   # edits that no button sent: the control only has local state, or the page never sends it
            if p['result'] == 'nowrite':
                p['result'] = 'nowrite-local' if LOCAL_OK.search(p['key']) else 'unsent-colour' if p['kind'] == 'color' else 'unsent'
        # profile menus
        if hash_.startswith('#/d/'):
            # once per device: the user profile menu and the colour profile menu; the view switch on every page that has it
            if 'user' not in flows:
                flows.add('user'); await tab.goto(hash_); await profile_flow(tab, page)
            if 'colour' not in flows and await tab.ev("!!document.querySelector('#main [data-kpmenu]')"):
                flows.add('colour'); await tab.goto(hash_); await colour_profile_flow(tab, page)
            if 'curve' not in flows and sec == 'fans' and await tab.ev("!!document.querySelector('#main [data-edit-all]')"):
                flows.add('curve'); await tab.goto(hash_); await curve_flow(tab, page, serial)
            # the Kompakt / Studio switch changes the layout of the whole dev server for a moment: it is tested after all workers are done
            page['view_switch'] = bool(await tab.ev("!!document.querySelector('#main [data-kview] button')"))
        # ---- 2. reload, compare with the state before ----
        # selections that only steer the page (channel tile, tab, menu) go back to what they were: after the reload the page starts there
        for key in reversed(order):
            ch = changed[key]
            # (also a select that only picks what is edited, e.g. the display of a hub with two LCDs: LOCAL_OK)
            if (ch['kind'] in ('choice', 'tabs', 'seg', 'menu') and not ch['rec'].get('persisted')) or (ch['kind'] == 'select' and LOCAL_OK.search(key)):
                await tab.ev(f"window.__T.act({json.dumps(key)}, {json.dumps(ch['orig'])})")
                await tab.drain(0.3)
        await tab.goto(hash_)
        # NEXUS fields describe the layout and tile currently selected in the editor.
        # A reload resets that selection, so reopen the same tile before comparing its fields.
        nexus_context = """[
            document.querySelector('[data-nlayout]')?.value,
            document.querySelector('[data-ntile].sel')?.dataset.ntile
        ]"""
        selection = await tab.ev(nexus_context) if (serial, sec) == ('p5-nexus', 'nexus') else None
        before = {k['key']: k['value'] for k in (await tab.ev('window.__T.keys()') or [])}
        await tab.reload()
        await tab.assert_fake()
        if selection and None not in selection:
            layout, tile = selection
            if (await tab.ev(nexus_context))[0] != layout:
                await tab.ev(f"""(() => {{
                    const select = document.querySelector('[data-nlayout]');
                    select.value = {json.dumps(layout)};
                    select.dispatchEvent(new Event('change', {{bubbles: true}}));
                }})()""")
                await tab.stable()
            if (await tab.ev(nexus_context))[1] != tile:
                await tab.ev(f"document.querySelector('[data-ntile={json.dumps(tile)}]')?.click()")
                await tab.stable()
            if await tab.ev(nexus_context) != selection:
                raise RuntimeError(f'NEXUS layout or tile missing after reload: {selection}')
        after = {k['key']: k['value'] for k in (await tab.ev('window.__T.keys()') or [])}
        page['reload'] = {'compared': 0, 'mismatch': []}
        for rec in page['controls']:
            if rec.get('persisted') and rec['key'] in before and rec['kind'] in RESTORE_KINDS and not LOCAL_OK.search(rec['key']):
                page['reload']['compared'] += 1
                if rec['key'] in after and after[rec['key']] != before[rec['key']] and not (rec['kind'] == 'color' and after[rec['key']].lower() == before[rec['key']].lower()):
                    m = {'key': rec['key'], 'before': before[rec['key']], 'after': after[rec['key']]}
                    if m not in page['reload']['mismatch']:
                        page['reload']['mismatch'].append(m)
                        rec['result'] += f";readback:reload {before[rec['key']]!r} -> {after[rec['key']]!r}"
                elif rec['key'] not in after:
                    page['notes'].append(f"control {rec['key']} gone after the reload")
        # ---- 3. restore ----
        if not NO_RESTORE:
            restored = {'tried': 0, 'mismatch': []}

            async def put_back(key, ch):
                since = await tab.logn(); e0 = len(tab.errors)
                await tab.assert_fake()
                r = await tab.ev(f"window.__T.act({json.dumps(key)}, {json.dumps(ch['orig'])})") or {}
                if not r.get('ok'):
                    if r.get('note') not in ('already', 'no other value'):
                        page['notes'].append(f"restore {key}: {r.get('note')}")
                    return False
                restored['tried'] += 1
                await tab.settle(since)
                w = await tab.writes_since(since)
                res = judge(w, tab.errors[e0:], await tab.ev('window.__T.toast()'))
                if res:
                    page['controls'].append({'key': key, 'kind': ch['kind'], 'label': 'restore', 'from': r.get('from'), 'to': r.get('to'), 'writes': w, 'result': ';'.join(res)})
                ch['rec']['restored_writes'] = len(w)
                return True

            restorable = [k for k in reversed(order) if changed[k]['kind'] in RESTORE_KINDS and changed[k]['rec'].get('persisted') and not LOCAL_OK.search(k)
                           and not TYPED.search(k) and not (changed[k]['kind'] in ('choice', 'select', 'seg') and changed[k]['orig'] == '')]   # a group without a selected member / a select that showed
                                                                                                                     # "mixed" (empty, e.g. "all fans to") cannot go back to that
            deferred, immediate = {}, []
            for key in restorable:   # controls that were sent by a save button are put back together, right before that button is pressed again
                sb = changed[key]['rec'].get('saved_by')
                if sb:
                    deferred.setdefault(sb, []).append(key)
                else:
                    immediate.append(key)
            sb_rec = {r['key']: r for r in page['controls'] if r['kind'] == 'btn' and r.get('writes')}
            # a value can reach the server through more than one button (LCD: "save as profile", then "apply to the display"): every later button
            # whose request carried the changed value is pressed again too, or the restore only reaches the first store
            for key in restorable:
                rc = changed[key]['rec']
                if not rc.get('saved_by'):
                    continue
                for bk, br in sb_rec.items():
                    if bk == rc['saved_by'] or key in deferred.get(bk, []):
                        continue
                    carried = carries_colour(br['writes'], rc.get('to')) if rc['kind'] == 'color' else carries_value(br['writes'], rc.get('to'))
                    if carried:
                        deferred.setdefault(bk, []).append(key)
            for sb, keys in deferred.items():   # first the saved groups (a save may have side effects, e.g. make its layout the active one) ...
                if any(re.search(r'/(new|add|create)\b', w['url']) for w in sb_rec.get(sb, {}).get('writes', [])):
                    page['notes'].append(f'restore: {sb} creates something, not pressed again')
                    continue
                for key in keys:
                    await put_back(key, changed[key])
                since = await tab.logn(); e0 = len(tab.errors)
                await tab.ev(f"window.__T.act({json.dumps(sb)})")
                await tab.settle(since)
                w = await tab.writes_since(since)
                res = judge(w, tab.errors[e0:], await tab.ev('window.__T.toast()'))
                if res:
                    page['controls'].append({'key': sb, 'kind': 'btn', 'label': 'restore-save', 'writes': w, 'result': ';'.join(res)})
            for key in immediate:   # ... then the controls that write at once
                await put_back(key, changed[key])
            await tab.goto(hash_)
            await tab.reload()
            after2 = {k['key']: k['value'] for k in (await tab.ev('window.__T.keys()') or [])}
            for key in order:
                ch = changed[key]
                if ch['rec'].get('persisted') and not LOCAL_OK.search(key) and not TYPED.search(key) and key in after2 and ch['kind'] in RESTORE_KINDS and after2[key] != ch['orig'] and not (ch['kind'] in ('choice', 'select', 'seg') and ch['orig'] == '') \
                        and not (ch['kind'] == 'color' and str(after2[key]).lower() == str(ch['orig']).lower()):
                    restored['mismatch'].append({'key': key, 'orig': ch['orig'], 'after': after2[key]})
            if (serial, sec) in NO_RESTORE_CHECK:
                restored['mismatch'] = []
            page['restore'] = restored
        page['check_end'] = await tab.ev('window.__T.check()') or {}
        page['errors'] = (page['errors'] + tab.errors)[:8]
    except SystemExit:
        raise
    except Exception as e:
        page['exception'] = f'{type(e).__name__}: {e}'
    page['dialogs'] += tab.dialogs
    page['seconds'] = round(time.time() - t0, 1)
    return page


def verdict(page):
    """list of problems of a page record (empty = clean)"""
    pr = []
    if page.get('exception'):
        pr.append('exception: ' + page['exception'])
    c = page.get('check') or {}
    if c and (c.get('bad') or c.get('over') or c.get('len', 100) < 40):
        pr.append(f"page: len={c.get('len')} bad={c.get('bad')} over={c.get('over')}")
    c = page.get('check_end') or {}
    if c and (c.get('bad') or c.get('over')):
        pr.append(f"page-end: bad={c.get('bad')} over={c.get('over')}")
    for e in page.get('errors', []):
        pr.append('js: ' + e)
    for rec in page.get('controls', []):
        r = rec.get('result', '')
        if r not in ('ok', 'nowrite', 'nowrite-local', 'unsent') and not r.startswith(('skip', 'refused-ok', 'refused-ui')):
            pr.append(f"{rec['key']}: {r}")
    for m in (page.get('restore') or {}).get('mismatch', []):
        pr.append(f"restore: {m['key']} {m['orig']!r} -> {m['after']!r}")
    pr += page.get('extra_problems', [])
    return pr


async def worker(tab, queue, results, compact_sigs):
    """a job is all pages of one device (they share the device's state, so one browser does them one after the other)"""
    while True:
        try:
            jobs = queue.get_nowait()
        except asyncio.QueueEmpty:
            return
        flows = set()
        for job in jobs:
            is_mac = job[2] == 'page' and job[3] == 'macros'
            try:
                page = await asyncio.wait_for(test_page(tab, *job, compact_sigs, flows=flows, ops=not is_mac), PAGE_TIMEOUT)
            except asyncio.TimeoutError:
                page = {'view': job[5], 'serial': job[0], 'product': job[1], 'category': job[2], 'sec': job[3], 'hash': job[4], 'controls': [], 'errors': [], 'dialogs': [], 'notes': [],
                        'exception': f'timeout after {PAGE_TIMEOUT}s'}
            if is_mac and job[5] == VIEWS[0]:
                page.pop('skipped', None)
                await macro_flow(tab, page, job[5], compact_sigs)
            page['problems'] = verdict(page)
            results.append(page)
            n = len(page['controls'])
            print(f"{'FAIL' if page['problems'] else 'ok  '} {page['view']:7} {page['category'] or '-':10} {page['serial']:26} {page['sec']:12} controls={n:3} {page.get('skipped', '')}", flush=True)
            for p in page['problems'][:4]:
                print('       ', p[:200], flush=True)


async def get_sections(tab, serial):
    return await tab.ev(f"""(async () => {{
      const m = await import('/static/ui/js/app.js');
      const dev = m.store.devices.find((d) => d.serial === {json.dumps(serial)});
      return dev ? m.sectionsOf(dev).map((s) => s.id) : [];
    }})()""") or []


async def main():
    fakes = set(http('/__fakes')['serials'])
    devs = {d['serial']: d for d in http('/api/ui/devices')['data']}
    REAL_SERIALS.update(s for s in devs if s not in fakes and s != 'cluster')   # 'cluster' is the RGB cluster pseudo device, tested on its page
    todo = [s for s in devs if s in fakes and (not ONLY_DEV or s in ONLY_DEV) and (not ONLY_CAT or devs[s].get('category') in ONLY_CAT)]
    if not os.environ.get('KBTEST') and not ONLY_DEV:
        todo = [s for s in todo if not s.startswith('kbtest-')]
    results, compact_sigs = [], {}
    async with aiohttp.ClientSession() as session:
        tabs = [Tab(i) for i in range(WORKERS)]
        await asyncio.gather(*(t.start(session) for t in tabs))
        for t in tabs:
            t.fakes = fakes
        try:
            for view in VIEWS:
                http('/__reset', {})
                http('/api/ui/layout/update', {'key': 'viewStyle', 'value': view})
                await asyncio.gather(*(t.load('#/') for t in tabs))
                jobs = []
                if PAGES != 'none':
                    want = set(PAGES.split(',')) if PAGES != 'all' else None
                    for label, h in OTHER_PAGES:
                        if (want is None or label.split('/')[0] in want or label in want) and ('PAGES' in os.environ or not (ONLY_DEV or ONLY_CAT or ONLY_SEC)):
                            jobs.append((label, label, 'page', label, h, view))
                for s in todo:
                    secs = await get_sections(tabs[0], s)
                    for sec in secs:
                        if ONLY_SEC and sec not in ONLY_SEC:
                            continue
                        if s.startswith('kbtest-') and sec not in ('light', 'keys'):
                            continue
                        jobs.append((s, devs[s].get('product'), devs[s].get('category'), sec, f'#/d/{s}/{sec}', view))
                print(f'{view}: {len(todo)} devices, {len(jobs)} pages', flush=True)
                # phase 1: the devices (one browser per device, all its pages one after the other); phase 2: the pages that are not a device
                # (settings, macros, applications, RGB cluster, overview), when no device page is open any more: the language, the unit and the
                # cluster members they change are global
                by_dev = {}
                for j in jobs:
                    if j[2] != 'page':
                        by_dev.setdefault(j[0], []).append(j)
                queue = asyncio.Queue()
                for k in sorted(by_dev, key=lambda k: -len(by_dev[k])):
                    queue.put_nowait(by_dev[k])
                await asyncio.gather(*(worker(t, queue, results, compact_sigs) for t in tabs))
                # one browser, one page after the other: they write the same objects (the whole dashboard JSON, the cluster, the macro list)
                queue = asyncio.Queue()
                for j in sorted((j for j in jobs if j[2] == 'page'), key=lambda j: j[3] == 'settings/ui'):   # settings/ui (language, unit) last
                    queue.put_nowait([j])
                await worker(tabs[0], queue, results, compact_sigs)
                # view switch: one page per device template, one browser, nothing else running
                seen_tpl = set()
                for p in [p for p in results if p['view'] == view and p.get('view_switch')]:
                    tpl = (devs.get(p['serial']) or {}).get('template') or p['serial']
                    if tpl in seen_tpl:
                        continue
                    seen_tpl.add(tpl)
                    await tabs[0].goto(p['hash'])
                    await view_flow(tabs[0], p, view)
                    p['problems'] = verdict(p)
                    last = p['controls'][-1]
                    print(f"{'FAIL' if last['result'] != 'ok' else 'ok  '} {view:7} view switch {p['serial']:26} {p['sec']:12} {last['result'][:100]}", flush=True)
        finally:
            for t in tabs:
                t.proc.terminate()
            await asyncio.sleep(1)
            for t in tabs:
                shutil.rmtree(getattr(t, 'profile', ''), ignore_errors=True)
            json.dump({'base': BASE, 'views': VIEWS, 'pages': results}, open(OUT, 'w'), indent=1, ensure_ascii=False)
    finish(results)
    summary(results)
    return 1 if any(p['problems'] for p in results) else 0


def finish(results):
    """a write the dev server answered with "nicht emuliert" is a gap only when no write to the same URL was ever remembered
    (writing the value that is stored already changes nothing, that looks the same); then the verdicts are made again"""
    emu = {w['url'].split('?')[0] for p in results for c in p['controls'] for w in (c.get('writes', []) + [w for st in c.get('steps', []) for w in st.get('writes', [])]) if 'nicht gesendet' in str(w.get('msg'))}
    clean = lambda r: ';'.join(x for x in r.split(';') if not (x.startswith('fakegap:') and x[8:] in emu)) or 'ok'
    for p in results:
        for c in p['controls']:
            c['result'] = clean(c['result'])
            for st in c.get('steps', []):
                st['result'] = clean(st['result'])
            if c.get('steps'):
                c['result'] = ';'.join(s['result'] for s in c['steps'] if s['result'] != 'ok') or 'ok'
        p['problems'] = verdict(p)
    json.dump({'base': BASE, 'views': VIEWS, 'pages': results}, open(OUT, 'w'), indent=1, ensure_ascii=False)
    print('\n==== problems ====')
    for p in results:
        if p['problems']:
            print(f"{p['view']:7} {p['category']:10} {p['serial']:26} {p['sec']}")
            for pr in p['problems'][:6]:
                print('      ', pr[:230])


def summary(results):
    ops = [c for p in results for c in p['controls']]
    tested = [p for p in results if not p.get('skipped')]
    cnt = lambda f: sum(1 for c in ops if f(c))
    ok = cnt(lambda c: c['result'] in ('ok', 'nowrite', 'nowrite-local'))
    skip = cnt(lambda c: c['result'].startswith('skip'))
    print('\n==== summary ====')
    print(f"views {len(set(p['view'] for p in results))}, devices {len(set(p['serial'] for p in results if p['category'] != 'page'))}, pages {len(results)} "
          f"({len(tested)} operated, {len(results) - len(tested)} same as compact), controls operated {len(ops) - skip} (+{skip} skipped), writes {sum(len(c.get('writes', [])) for c in ops)}")
    print(f"controls ok {ok}, with problems {len(ops) - ok - skip}; pages with problems {sum(1 for p in results if p['problems'])}")
    kinds = {}
    for c in ops:
        kinds[c['kind']] = kinds.get(c['kind'], 0) + 1
    print('by kind:', ', '.join(f'{k} {v}' for k, v in sorted(kinds.items())))
    cat = {}
    for p in results:
        for pr in p['problems']:
            k = re.sub(r'[:].*', '', pr.split(': ', 1)[-1])[:40] if ': ' in pr else pr[:40]
            cat[k] = cat.get(k, 0) + 1
    print('problem kinds:', cat)
    uns = {}
    for p in results:
        for c in p['controls']:
            if c['result'] == 'unsent':
                k = re.sub(r'#\d+$', '', c['key'].split(': ')[-1])
                uns.setdefault(k, set()).add(p['serial'])
    refui = sorted({(c['result'][:90]) for p in results for c in p['controls'] if c['result'].startswith(('refused-ui', 'refused-ok'))})
    print(f'unsent (edits no button / request carried, judge: local state or draft): {sum(len(v) for v in uns.values())} control(s) on pages of', len({x for v in uns.values() for x in v}), 'device(s)')
    for k, v in sorted(uns.items(), key=lambda kv: -len(kv[1]))[:25]:
        print(f'   {len(v):3} {k}   e.g. {sorted(v)[0]}')
    if refui:
        print('refusals judged correct:', *refui, sep='\n   ')
    dl = {}
    for p in results:
        for d in p['dialogs']:
            dl[(d['type'], d['text'])] = dl.get((d['type'], d['text']), 0) + 1
    print('dialogs:', len(dl), 'distinct')


if __name__ == '__main__':
    sys.exit(asyncio.run(main()))
