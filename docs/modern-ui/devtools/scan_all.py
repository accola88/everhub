"""Open every section of every device of a running UI (dev server or test copy) in headless Chromium
(compact + studio) and report script errors, failed requests, empty pages, visible undefined/NaN, raw i18n keys
and horizontal overflow. Also the pages that are not a device section (overview, settings, macros, applications, cluster),
and every <a href> that leads to a classic page of the old interface ("/device/...", "/settings", "/" ...): the server
redirects those to the modern UI, so a link to one is a problem.

usage: python3 scan_all.py BASE [WORKERS] [VIEWS] [OUT.json]
  BASE     e.g. http://127.0.0.1:27012 (devserver with DEVFAKES=1) or http://127.0.0.1:27020 (singletest copy)
  WORKERS  parallel browsers (default 4)
  VIEWS    comma list of compact,studio (default both)
env: ONLY_SEC=lcd,keys   only these sections;  ONLY_DEV=serial1,serial2   only these devices
Note: switching the view writes the layout key viewStyle of BASE. Never point it at the installed service (27003).
Only the placeholder devices of GET /__fakes are opened: the real devices the dev server shows are never opened.
LCD sections on the devserver need the LCD harness on 27011 (lcdharness/run.sh -upstream off)."""
import asyncio, json, os, shutil, subprocess, sys, tempfile, time, urllib.request
import aiohttp

BASE = sys.argv[1].rstrip('/')
if BASE.endswith(':27003'):
    raise SystemExit('refusing to scan the installed service (27003): it may only be read')
WORKERS = int(sys.argv[2]) if len(sys.argv) > 2 else 4
VIEWS = (sys.argv[3] if len(sys.argv) > 3 else 'compact,studio').split(',')
OUT = sys.argv[4] if len(sys.argv) > 4 else None

CHECK = r"""(() => {
  const m = document.querySelector('#main, main') || document.body;
  const txt = (m.innerText || '').trim();
  const bad = [];
  const walk = document.createTreeWalker(m, NodeFilter.SHOW_TEXT);
  const keyRe = /^[a-z][a-zA-Z]{1,9}(\.[a-zA-Z0-9_-]+)+$/;
  const skip = /\.(html|json|png|gif|jpe?g|svg|js|css)$/i;
  for (let n; (n = walk.nextNode());) {
    const el = n.parentElement; if (!el || el.closest('script,style,[hidden]')) continue;
    if (!el.offsetParent && getComputedStyle(el).position !== 'fixed') continue;
    const s = n.textContent.trim(); if (!s) continue;
    if (/\bundefined\b|\bNaN\b|\[object Object\]|\bnull\b/.test(s)) bad.push('text: ' + s.slice(0, 80));
    else if (keyRe.test(s) && !skip.test(s)) bad.push('key: ' + s);
  }
  for (const a of m.querySelectorAll('[aria-label],[title],[placeholder]')) {
    for (const at of ['aria-label', 'title', 'placeholder']) {
      const v = a.getAttribute(at); if (v && /\bundefined\b|\bNaN\b|\[object Object\]/.test(v)) bad.push(at + ': ' + v.slice(0, 80));
    }
  }
  // links to the server: only the modern UI, files, the API and the XENEON kiosk page exist (modernui_pages.go)
  for (const a of document.querySelectorAll('a[href]')) {
    const h = a.getAttribute('href');
    if (h.startsWith('/') && !h.startsWith('//') && !/^\/(ui(\/|$)|static\/|api\/|xeneon$)/.test(h)) bad.push('classic link: ' + h.slice(0, 80));
  }
  const de = document.documentElement;
  const over = de.scrollWidth > de.clientWidth + 2 ? `page ${de.scrollWidth}>${de.clientWidth}` : '';
  return { len: txt.length, bad: [...new Set(bad)].slice(0, 6), over, hash: location.hash };
})()"""

SETTINGS = ['ui', 'light', 'input', 'audio', 'access', 'data', 'devices', 'about']   # static/ui/js/pages/settings.js SECTIONS

PAIRS = r"""[...document.querySelectorAll('#nav .sub-item[data-dev][data-sec]')].map(b => [b.dataset.dev, b.dataset.sec])"""


def post(path, body):
    req = urllib.request.Request(BASE + path, data=json.dumps(body).encode(), method='POST')
    urllib.request.urlopen(req).read()


class Tab:
    def __init__(self, port):
        self.port, self.n, self.errors = port, 0, []

    async def start(self, session):
        prof = self.prof = tempfile.mkdtemp()
        self.proc = subprocess.Popen(['chromium', '--headless=new', '--disable-gpu', '--no-sandbox', f'--remote-debugging-port={self.port}',
                                      f'--user-data-dir={prof}', '--window-size=1600,1000', 'about:blank'],
                                     stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        for _ in range(100):
            try:
                page = next(t for t in json.load(urllib.request.urlopen(f'http://127.0.0.1:{self.port}/json')) if t['type'] == 'page')
                break
            except Exception:
                await asyncio.sleep(0.2)
        self.ws = await session.ws_connect(page['webSocketDebuggerUrl'], max_msg_size=0)
        for m in ('Runtime.enable', 'Network.enable', 'Page.enable'):
            await self.call(m)

    def _note(self, msg):
        meth, p = msg.get('method'), msg.get('params', {})
        if meth == 'Runtime.exceptionThrown':
            d = p['exceptionDetails']
            self.errors.append('EXC ' + (d.get('exception', {}).get('description') or d.get('text', '?')).split('\n')[0][:160])
        elif meth == 'Runtime.consoleAPICalled' and p.get('type') == 'error':
            self.errors.append('CONSOLE ' + ' '.join(str(a.get('value', a.get('description', ''))) for a in p.get('args', []))[:160])
        elif meth == 'Network.responseReceived':
            r = p['response']
            if r['status'] >= 400 and 'favicon' not in r['url']:
                self.errors.append(f"HTTP {r['status']} {r['url'].replace(BASE, '')[:120]}")
        elif meth == 'Network.loadingFailed' and not p.get('canceled'):
            self.errors.append('NETFAIL ' + p.get('errorText', ''))

    async def call(self, method, **params):
        self.n += 1
        await self.ws.send_json({'id': self.n, 'method': method, 'params': params})
        while True:
            msg = await self.ws.receive_json()
            self._note(msg)
            if msg.get('id') == self.n:
                return msg.get('result', {})

    async def drain(self, sec):
        end = time.time() + sec
        while time.time() < end:
            try:
                self._note(await asyncio.wait_for(self.ws.receive_json(), timeout=max(0.05, end - time.time())))
            except asyncio.TimeoutError:
                pass

    async def ev(self, expr):
        r = await self.call('Runtime.evaluate', expression=expr, returnByValue=True, awaitPromise=True)
        return r.get('result', {}).get('value')


async def main():
    devs = {d['serial']: d for d in json.load(urllib.request.urlopen(BASE + '/api/ui/devices'))['data']}
    only_sec = set(filter(None, os.environ.get('ONLY_SEC', '').split(',')))
    only_dev = set(filter(None, os.environ.get('ONLY_DEV', '').split(',')))
    # only placeholder devices: a page of a real device the dev server shows would read that device through the installed
    # service (the SCUF OMEGA page even starts its live stream). The 'cluster' pseudo device is a page of its own.
    try:
        fakes = set(json.load(urllib.request.urlopen(BASE + '/__fakes'))['serials'])
    except Exception:
        raise SystemExit('BASE has no /__fakes: run the scan against a dev server with DEVFAKES=1')
    allowed = fakes | {'cluster'}
    skipped = sorted(s for s in devs if s not in allowed)
    if skipped:
        print(f'not opened (real devices of the installed service): {len(skipped)}', flush=True)
    results = []
    async with aiohttp.ClientSession() as s:
        tabs = [Tab(9340 + i) for i in range(WORKERS)]
        await asyncio.gather(*(t.start(s) for t in tabs))
        try:
            for view in VIEWS:
                post('/api/ui/layout/update', {'key': 'viewStyle', 'value': view})
                for t in tabs:
                    await t.call('Page.navigate', url=f'{BASE}/ui/#/')
                await asyncio.gather(*(t.drain(2.5) for t in tabs))
                # 12 fresh browsers loading every device at once can take longer than that: wait until each one shows its navigation
                for t in tabs:
                    for _ in range(60):
                        if await t.ev("document.querySelectorAll('#nav [data-dev]').length"):
                            break
                        await t.drain(0.5)
                pairs = await tabs[0].ev(PAIRS) or []
                pairs = [p for p in pairs if p[0] in allowed and (not only_sec or p[1] in only_sec) and (not only_dev or p[0] in only_dev)]
                # pages that are not a device section: (None, hash)
                pages = [] if only_sec or only_dev else [(None, h) for h in ['#/', *[f'#/settings/{x}' for x in SETTINGS], '#/macros', '#/apps', '#/cluster']]
                print(f'{view}: {len(pairs)} device sections, {len(pages)} other pages', flush=True)
                queue = asyncio.Queue()
                for p in [*pairs, *pages]:
                    queue.put_nowait(p)

                async def work(t):
                    while not queue.empty():
                        serial, sec = queue.get_nowait()
                        t.errors = []
                        target = sec if serial is None else f'#/d/{serial}/{sec}'
                        await t.ev(f"location.hash = '{target}'")
                        await t.drain(1.1)
                        v = await t.ev(CHECK) or {}
                        for _ in range(8):   # a page that is still loading (empty #main) gets a few more seconds before it counts as empty
                            if v.get('len', 0) >= 40:
                                break
                            await t.drain(0.5)
                            v = await t.ev(CHECK) or {}
                        await t.drain(0.1)
                        d = devs.get(serial, {})
                        rec = {'view': view, 'serial': serial, 'sec': sec, 'cat': d.get('category'), 'product': d.get('product'),
                               'template': d.get('template'), 'errors': t.errors[:5], **v}
                        rec['problem'] = bool(rec['errors'] or rec.get('bad') or rec.get('over') or rec.get('len', 0) < 40)
                        results.append(rec)
                await asyncio.gather(*(work(t) for t in tabs))
        finally:
            for t in tabs:
                t.proc.terminate()
            await asyncio.sleep(1)
            for t in tabs:
                shutil.rmtree(t.prof, ignore_errors=True)   # a browser profile is tens of MB
    if OUT:
        json.dump(results, open(OUT, 'w'), indent=1, ensure_ascii=False)
    probs = [r for r in results if r['problem']]
    print(f'{len(results)} pages checked, {len(probs)} with problems')
    for r in probs[:80]:
        print('PROBLEM', r['view'], r['cat'], r['product'], r['template'], r['sec'], r['errors'], r.get('bad'), r.get('over'), 'len', r.get('len'))


asyncio.run(main())
