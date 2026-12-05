"""Click-through of the capture card pages (static/ui/js/pages/capture.js) against the fake card of a dev server.

usage: python3 capact.py BASE [SHOTDIR]
  BASE     dev server started with DEVFAKES=1, e.g. http://127.0.0.1:27015 (see ../README.md)
  SHOTDIR  where the screenshots go (cap-ui-*.png); default: the temp folder
  CAP_RGB_ONLY=1  run the navigation, drawing and RGB checks

Never point it at the installed service (27003). It resets the fake first (POST /__reset) and changes the state of the
fake card (/api/ui/capture/fake/state), so use a server of its own. Nothing here touches hardware.

What it checks, with the POST bodies the page really sends (Network.requestWillBeSent):
  - navigation: Bild, Audio, RGB, Info
  - drawing: both views, light preview on the inner oval, exactly the two callouts "HDMI IN" / "HDMI OUT"
  - lighting: changes preview locally, then Save applies the settings or preset; no dialog, no interruptOk
  - settings: empty state, then every control that talks to the card with dialog DISMISSED (nothing is sent, the control
    goes back) and ACCEPTED (one request with interruptOk, and restartOk for hdmiPreset / usbMode); one dialog per action
  - other firmware (writes locked), no signal, busy, no lighting, no presets, narrow screens, fonts, overflow, script errors"""
import asyncio, base64, json, os, subprocess, sys, tempfile, time, urllib.request
import aiohttp

BASE = sys.argv[1].rstrip('/') if len(sys.argv) > 1 else 'http://127.0.0.1:27015'
SHOTS = sys.argv[2] if len(sys.argv) > 2 else tempfile.gettempdir()
if BASE.endswith(':27003'):
    raise SystemExit('refusing to use the installed service (27003)')
SERIAL = 'capture-test'
PORT = 9360
fails, checks = [], [0]


def check(cond, what):
    checks[0] += 1
    if not cond:
        fails.append(what)
        print('FAIL', what, flush=True)


def http(path, body=None):
    req = urllib.request.Request(BASE + path, data=json.dumps(body).encode() if body is not None else None, method='POST' if body is not None else 'GET')
    return json.load(urllib.request.urlopen(req))


class Tab:
    def __init__(self):
        self.n, self.errors, self.posts, self.dialogs = 0, [], [], []
        self.accept = True

    async def start(self, session):
        prof = tempfile.mkdtemp()
        self.proc = subprocess.Popen(['chromium', '--headless=new', '--disable-gpu', '--no-sandbox', f'--remote-debugging-port={PORT}',
                                      f'--user-data-dir={prof}', '--window-size=1400,1000', 'about:blank'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        for _ in range(100):
            try:
                page = next(t for t in json.load(urllib.request.urlopen(f'http://127.0.0.1:{PORT}/json')) if t['type'] == 'page')
                break
            except Exception:
                await asyncio.sleep(0.2)
        self.ws = await session.ws_connect(page['webSocketDebuggerUrl'], max_msg_size=0)
        for m in ('Runtime.enable', 'Network.enable', 'Page.enable'):
            await self.call(m)

    async def _note(self, msg):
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
        elif meth == 'Network.requestWillBeSent' and p['request']['method'] == 'POST':
            body = p['request'].get('postData') or ''
            self.posts.append((p['request']['url'].replace(BASE, ''), json.loads(body) if body.startswith('{') else body))
        elif meth == 'Page.javascriptDialogOpening':
            self.dialogs.append(p['message'])
            self.n += 1
            await self.ws.send_json({'id': self.n, 'method': 'Page.handleJavaScriptDialog', 'params': {'accept': self.accept}})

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
            self.errors.append('EVAL ' + str(r['exceptionDetails'].get('exception', {}).get('description', '?'))[:160])
        return r.get('result', {}).get('value')

    async def until(self, expr, timeout=20):
        end = time.time() + timeout
        while time.time() < end:
            if await self.ev(expr):
                return True
            await self.drain(0.15)
        return False

    async def size(self, width, height=1000):
        await self.call('Emulation.setDeviceMetricsOverride', width=width, height=height, deviceScaleFactor=1, mobile=False)

    async def goto(self, hash_):
        # the same hash gives no hashchange: draw the page again like the app does
        await self.ev(f"(() => {{ const h = '#/d/{SERIAL}/{hash_}'; if (location.hash === h) window.dispatchEvent(new HashChangeEvent('hashchange')); else location.hash = h; }})()")
        await self.drain(0.9)

    async def shot(self, name, width=1400, main_only=False):
        h = await self.ev('document.documentElement.scrollHeight') or 1000
        await self.size(width, min(h, 4000))
        await self.drain(0.3)
        extra = {}
        if main_only:   # narrow screens stack the navigation above the page: only the page is wanted
            r = await self.ev("(() => { const b = document.querySelector('#main').getBoundingClientRect(); return [b.left + scrollX, b.top + scrollY, b.width, b.height]; })()")
            extra = {'clip': {'x': r[0], 'y': r[1], 'width': r[2], 'height': r[3], 'scale': 1}, 'captureBeyondViewport': True}
        r = await self.call('Page.captureScreenshot', format='png', **extra)
        path = os.path.join(SHOTS, name)
        open(path, 'wb').write(base64.b64decode(r['data']))
        await self.size(width)
        return path

    async def act(self, js, accept=True, wait=0.8):
        """run js (which clicks / changes a control); the dialog is answered with accept; returns (posts, dialogs) it caused"""
        self.accept = accept
        p0, d0 = len(self.posts), len(self.dialogs)
        await self.ev(js)
        await self.drain(wait)
        return self.posts[p0:], self.dialogs[d0:]

    async def idle(self, timeout=20):
        """wait until the page shows no working state (a restart takes a few seconds in the fake)"""
        return await self.until("!document.querySelector('.cap-working')", timeout)


async def main():
    http('/__reset', {})
    http('/api/ui/capture/fake/state', {'firmware': '1.0.10.2', 'signal': True, 'hdr': False, 'lighting': True, 'native': True, 'busy': False, 'fail': False})
    texts = {}
    async with aiohttp.ClientSession() as s:
        tab = Tab()
        await tab.start(s)
        try:
            await tab.size(1400)
            await tab.call('Page.navigate', url=f'{BASE}/ui/#/')
            await tab.drain(2.5)
            lang = await tab.ev('document.documentElement.lang') or 'en'
            texts = json.load(urllib.request.urlopen(f'{BASE}/static/ui/lang/{lang}.json'))
            T = lambda k, **v: (texts[k].format(**v) if v else texts[k]) if k in texts else k
            # str.format would choke on nothing here: keys use {name} placeholders only

            # ---- navigation ------------------------------------------------------------------------------------------------
            await tab.goto('')
            tab.errors = []
            subs = await tab.ev(f"[...document.querySelectorAll('#nav .sub-item[data-dev=\"{SERIAL}\"]')].map(b => [b.dataset.sec, b.textContent.trim()])")
            check(subs == [[sec, T('cap.nav.' + sec)] for sec in ('video', 'audio', 'rgb', 'info')], f'navigation sections: {subs}')
            check(await tab.ev("location.hash") == f'#/d/{SERIAL}/', 'start without a section stays on the device')
            await tab.goto('rgb')
            check(await tab.ev("!!document.querySelector('.cap-stage svg') && document.querySelectorAll('[data-cap-fx]').length === 15"), 'RGB page has the drawing and 15 presets')

            # ---- drawing -----------------------------------------------------------------------------------------------------
            geo = await tab.ev("""(() => { const st = document.querySelector('[data-stage]'), svg = st.querySelector('svg');
              const labs = [...st.querySelectorAll('.cap-lab')].map(l => l.textContent.trim());
              const ids = ['lueftungsansicht', 'anschlussansicht', 'lueftungsblende-innen', 'lamellen', 'usb-c', 'videoanschluss-1', 'videoanschluss-2', 'klinke-1', 'klinke-2'].every(i => svg.getElementById(i));
              const lam = svg.querySelectorAll('#lamellen path[id^="lamelle-"]').length;
              const box = (id) => { const r = svg.getElementById(id).getBoundingClientRect(); return [r.left + r.width / 2, r.top]; };
              const lab = (i) => { const r = st.querySelectorAll('.cap-lab')[i].getBoundingClientRect(); return [r.left, r.right, r.top + r.height / 2]; };
              return { labs, ids, lam, bg: !!svg.getElementById('hintergrund'), title: !!svg.querySelector('title'), hdmi1: box('videoanschluss-1'), hdmi2: box('videoanschluss-2'), l0: lab(0), l1: lab(1) }; })()""")
            check(geo['labs'] == [T('cap.hdmiIn'), T('cap.hdmiOut')] and geo['labs'] == ['HDMI IN', 'HDMI OUT'], f'callout labels: {geo["labs"]}')
            check(geo['ids'] and geo['lam'] == 18 and not geo['bg'] and not geo['title'], f'drawing ids / background / title: {geo}')
            # rear panel left to right: USB-C, HDMI OUT (videoanschluss-1), HDMI IN (videoanschluss-2); l0 = IN, l1 = OUT
            check(geo['l1'][1] < geo['hdmi1'][0] < geo['hdmi2'][0] < geo['l0'][0], 'HDMI OUT label left of the output port next to USB-C, HDMI IN label right of the input port')
            check(geo['l1'][2] < geo['hdmi1'][1] and geo['l0'][2] < geo['hdmi2'][1], 'labels above the ports')

            # ---- lighting: nothing interrupts, no dialog ------------------------------------------------------------------------
            setc = """(() => { const c = document.querySelector('[data-cap-color]'); c.value = '%s'; c.dispatchEvent(new Event('input', {bubbles: true})); c.dispatchEvent(new Event('change', {bubbles: true})); })()"""
            save_light = "document.querySelector('[data-cap-save]').click()"
            oval_fill = "getComputedStyle(document.getElementById('lueftungsblende-innen')).fill"
            fin_style = "(() => { const s = getComputedStyle(document.getElementById('lamelle-07')); return [s.fill, s.stroke]; })()"
            original_fin = await tab.ev(fin_style)
            posts, dlg = await tab.act(setc % '#336699')
            check(not posts and not dlg, f'static colour draft: {posts} {dlg}')
            posts, dlg = await tab.act("""(() => { const r = document.querySelector('[data-cap-bright]'); r.value = 40; r.dispatchEvent(new Event('input', {bubbles: true})); r.dispatchEvent(new Event('change', {bubbles: true})); })()""")
            check(not posts and not dlg, f'brightness draft: {posts} {dlg}')
            fill = await tab.ev(oval_fill)
            check(fill == 'rgb(20, 41, 61)', f'inner oval colour = colour x brightness: {fill}')
            check(await tab.ev(fin_style) == original_fin, 'the fins keep their original drawing colours')
            posts, dlg = await tab.act(save_light)
            check(posts == [('/api/ui/capture/rgb', {'deviceId': SERIAL, 'mode': 'static', 'color': '#336699', 'brightness': 40})] and not dlg, f'static Save: {posts} {dlg}')
            check(await tab.ev("document.querySelector('[data-cap-bright]').value") == '40' and await tab.ev("document.querySelector('[data-cap-color]').value") == '#336699', 'controls keep their values')
            await tab.shot('cap-ui-light-static.png')
            posts, dlg = await tab.act("""(() => {
              const effect = document.querySelector('[data-cap-effect]');
              effect.value = 'blinking'; effect.dispatchEvent(new Event('change', { bubbles: true }));
              const speed = document.querySelector('[data-cap-speed]');
              speed.value = 100; speed.dispatchEvent(new Event('input', { bubbles: true }));
            })()""", wait=0.1)
            check(not posts and not dlg, f'animated draft: {posts} {dlg}')
            check(await tab.until(oval_fill + " === 'rgb(0, 0, 0)'", 2) and await tab.until(oval_fill + " === 'rgb(20, 41, 61)'", 2), 'the oval blinks at the selected speed before Save')
            posts, dlg = await tab.act(save_light)
            check(posts == [('/api/ui/capture/rgb', {'deviceId': SERIAL, 'mode': 'animated', 'color': '#336699', 'brightness': 40, 'effect': 'blinking', 'speed': 100})] and not dlg, f'animated Save: {posts} {dlg}')
            await tab.call('Page.reload')
            await tab.until("document.querySelector('[data-cap-speed]')?.value === '100'", 5)
            check(await tab.ev("document.querySelector('[data-cap-effect]').value === 'blinking' && document.querySelector('[data-cap-speed]').value === '100'"), 'effect and speed persist after reload')
            http('/api/ui/capture/fake/state', {'lighting': False, 'failPreset': True})
            await tab.goto('rgb')
            await tab.act("document.querySelector('[data-cap-fx=wave]').click()")
            await tab.act(save_light)
            check(await tab.ev("document.querySelector('[data-cap-current]').textContent") == T('cap.light.autonomous'), 'failed preset still reports the actual state after handover')
            check(await tab.ev("!document.querySelector('[data-cap-save]').disabled && document.querySelector('[data-cap-fx=wave]').getAttribute('aria-checked') === 'true'"), 'failed preset remains available to retry')
            http('/api/ui/capture/fake/state', {'failPreset': False})
            await tab.act(save_light)
            check((await tab.ev("document.querySelector('[data-cap-current]').textContent")).endswith(T('cap.fx.wave')), 'firmware preset works without the LampArray')
            http('/api/ui/capture/fake/state', {'lighting': True})
            await tab.goto('rgb')
            # the card's own effect: "Runs in: Card", then the first entry of the menu (no preset)
            posts, dlg = await tab.act("document.querySelector('[data-cap-src] button[data-v=\"card\"]').click(); (() => { const s = document.querySelector('[data-cap-cardfx]'); s.value = ''; s.dispatchEvent(new Event('change', { bubbles: true })); })()")
            check(not posts and not dlg, f'card effect draft: {posts} {dlg}')
            posts, dlg = await tab.act(save_light)
            check(posts == [('/api/ui/capture/rgb', {'deviceId': SERIAL, 'mode': 'autonomous'})] and not dlg, f'card effect: {posts}')
            await tab.drain(0.4)
            fill = await tab.ev(oval_fill)
            check('#grundton' in fill, f'original oval fill while the card runs its own effect: {fill}')
            check(await tab.ev("document.querySelector('[data-cap-src] [aria-pressed=\"true\"]').dataset.v") == 'card', 'runs in: card marked')
            check(await tab.ev("document.querySelector('[data-cap-color]').disabled && !document.querySelector('[data-cap-cardnote]').hidden"), 'card: colour locked, note shown')
            posts, dlg = await tab.act("document.querySelector('[data-cap-src] button[data-v=\"everhub\"]').click()")
            check(not posts and not dlg and await tab.ev("!document.querySelector('[data-cap-color]').disabled"), f'back to EverHub unlocks the fields: {posts} {dlg}')
            effects = await tab.ev("[...document.querySelectorAll('[data-cap-fx]')].map(b => b.dataset.capFx)")
            check(effects == ['static', 'breathing', 'blinking', 'cycle', 'rainbow', 'rainbow-breath', 'comet', 'rainbow-comet', 'dancing-flash', 'rainbow-flash', 'wave', 'glowing-yoyo', 'starry-night', 'flashing', 'rainbow-wave'], f'presets: {effects}')
            color = '#336699'
            for fx in effects:
                posts, dlg = await tab.act(f"document.querySelector('[data-cap-fx=\"{fx}\"]').click()", wait=0.5)
                check(not posts and not dlg, f'effect {fx} staged: {posts} {dlg}')
                marked = await tab.ev("[...document.querySelectorAll('[data-cap-fx][aria-checked=true]')].map(b => b.dataset.capFx)")
                check(marked == [fx], f'effect {fx} marked: {marked}')
                check(await tab.ev("document.querySelector('[data-cap-speed]').closest('.set').hidden") == (fx == 'static'), f'{fx}: tempo is offered for moving effects')
                check(await tab.ev("document.querySelector('[data-cap-color]').closest('.set').hidden") == fx.startswith('rainbow'), f'{fx}: colour editor matches the effect')
                if fx == 'comet':
                    color = '#ff0000'
                    posts, dlg = await tab.act(setc % color)
                    check(not posts and not dlg, 'comet colour stays in the preview until Save')
                    check(await tab.until(r"""(() => {
                      const reds = [...document.querySelectorAll('#rgb-vorschau-verlauf stop')].map(s => s.getAttribute('stop-color'));
                      return reds.some(s => s !== 'rgb(0,0,0)') && reds.some(s => s === 'rgb(0,0,0)') &&
                        reds.every(s => /^rgb\(\d+,0,0\)$/.test(s));
                    })()""", 3), 'the comet has one hue and a tail on the oval')
                if fx == 'rainbow-wave':
                    check('#rgb-vorschau-verlauf' in await tab.ev(oval_fill) and await tab.ev(fin_style) == original_fin, 'the rainbow gradient fills the oval only')
                body = {'deviceId': SERIAL, 'mode': 'static', 'color': color, 'brightness': 40}
                if fx != 'static':
                    posts, dlg = await tab.act("""(() => {
                      const speed = document.querySelector('[data-cap-speed]');
                      speed.value = 70; speed.dispatchEvent(new Event('input', { bubbles:true }));
                    })()""", wait=0.1)
                    check(not posts and not dlg, f'{fx}: changing speed does not write before Save')
                    body.update(mode='animated', effect=fx, speed=70)
                posts, dlg = await tab.act(save_light, wait=0.5)
                check(posts == [('/api/ui/capture/rgb', body)] and not dlg, f'effect {fx} Save: {posts}')
            check('interruptOk' not in json.dumps([p for p in tab.posts if p[0] == '/api/ui/capture/rgb']), 'lighting never sends interruptOk')
            names = await tab.ev("[...document.querySelectorAll('.cap-tl')].map(e => e.textContent.trim())")
            check(len(names) == 15 and all(n and '.' not in n for n in names), f'preset names translated: {names}')
            await tab.shot('cap-ui-light.png')
            check(not tab.errors, f'light page errors: {tab.errors}')
            if os.environ.get('CAP_RGB_ONLY'):
                print(f'{checks[0]} checks, {len(fails)} failed')
                sys.exit(1 if fails else 0)

            # ---- settings: empty state, then the first read -------------------------------------------------------------------
            await tab.goto('video')
            check(await tab.ev("!!document.querySelector('.cap-bar [data-cap-read]') && !document.querySelector('[data-cap-edid]')"), 'Bild: compatibility controls appear only after the explicit read')
            check(await tab.ev("!!document.querySelector('[data-cap-format]')"), 'capture format is available without interrupting HDMI')
            await tab.ev("""(() => {
              const size = document.querySelector('[data-cap-format-size]');
              size.value = '3840 × 2160'; size.dispatchEvent(new Event('change', {bubbles:true}));
              const fps = document.querySelector('[data-cap-format-fps]');
              fps.value = '120'; fps.dispatchEvent(new Event('change', {bubbles:true}));
              const form = document.querySelector('[data-cap-format]');
              if (form.querySelector('button').disabled) throw new Error('Apply is disabled');
            })()""")
            posts, dlg = await tab.act("document.querySelector('[data-cap-format] button').click()")
            check(posts == [('/api/ui/capture/format', {'deviceId': SERIAL, 'width': 3840, 'height': 2160, 'fps': 120, 'fourcc': 'MJPG'})] and not dlg, f'apply 4K120 MJPEG: {posts} {dlg}')
            check(await tab.ev("document.querySelector('[data-cap-format-size]').value === '3840 × 2160' && document.querySelector('[data-cap-format-fps]').value === '120' && document.querySelector('[data-cap-format-pixel]').value === 'MJPG'"), '4K120 MJPEG read back')
            await tab.shot('cap-ui-empty.png')
            posts, dlg = await tab.act("document.querySelector('[data-cap-read]').click()", accept=False)
            check(not posts and dlg == [T('cap.confirmInterrupt')], f'read dismissed: nothing sent, one dialog: {posts} {dlg}')
            posts, dlg = await tab.act("document.querySelector('[data-cap-read]').click()", accept=True, wait=1.5)
            check(posts == [('/api/ui/capture/read', {'deviceId': SERIAL, 'interruptOk': True, 'what': 'status'})] and len(dlg) == 1 and 'restartOk' not in json.dumps(posts), f'read accepted: {posts} {dlg}')
            check(await tab.until("!!document.querySelector('[data-cap-edid]')", 5), 'settings shown after the read')

            # the values of the read
            vals = await tab.ev("""(() => ({ fw: document.querySelector('.cap-info b').textContent, edid: document.querySelector('[data-cap-edid]').value, preset: document.querySelector('[data-cap-preset]').value,
              vrr: document.querySelector('[data-cap-vrr]').checked,
              hdcp: document.querySelector('[data-cap-hdcp]').checked, usb: [...document.querySelectorAll('[data-cap-usb] button')].map(b => [b.dataset.v, b.getAttribute('aria-pressed')]),
              usbInfo: document.querySelector('[data-cap-usb]').closest('.set').textContent }))()""")
            check('3840 × 2160' in vals['fw'] and vals['edid'] == 'merge' and vals['preset'] == '2.1-144' and not vals['vrr'] and vals['hdcp'], f'values: {vals}')
            await tab.goto('audio')
            audio = await tab.ev("""(() => ({ gains: Object.fromEntries([...document.querySelectorAll('[data-cap-gain]')].map(s => [s.dataset.capGain, [+s.value, +s.min, +s.max]])), nonpcm: document.querySelector('[data-cap-nonpcm]').checked }))()""")
            check(not audio['nonpcm'], 'audio bitstream is initially off')
            check(audio['gains'] == {'hdmi': [0, -72, 30], 'headphones': [-6, -50, 12], 'microphone': [10, -18, 52], 'controller': [-100, -10000, 10000]}, f'gains and ranges: {audio["gains"]}')
            check(vals['usb'] == [['4k60', 'false'], ['4k144', 'true']] and '10 Gbit/s' in vals['usbInfo'], f'usb mode: {vals["usb"]} {vals["usbInfo"][-60:]}')
            check(list(audio['gains']) == ['hdmi', 'headphones', 'microphone', 'controller'], 'four gain sliders in order')
            await tab.shot('cap-ui-settings.png')

            # every control: dismissed = nothing sent and the control is back; accepted = one request with the flags
            INT = T('cap.confirmInterrupt')
            RESTART = f"{T('cap.confirmInterrupt')}\n\n{T('cap.confirmRestart')}"
            def change(sel, value):
                return f"(() => {{ const e = document.querySelector('{sel}'); e.value = {json.dumps(value)}; e.dispatchEvent(new Event('change', {{bubbles: true}})); }})()"
            def slide(ch, value):
                return f"(() => {{ const e = document.querySelector('[data-cap-gain=\"{ch}\"]'); e.value = {value}; e.dispatchEvent(new Event('input', {{bubbles: true}})); e.dispatchEvent(new Event('change', {{bubbles: true}})); }})()"
            click = lambda sel: f"document.querySelector('{sel}').click()"
            S = '/api/ui/capture/setting'
            M = '/api/ui/capture/mode'
            cases = [
                # (name, js, dismissed-state check, request, dialog)
                ('edidMode', change('[data-cap-edid]', 'copy'), "document.querySelector('[data-cap-edid]').value === 'merge'", (S, {'deviceId': SERIAL, 'interruptOk': True, 'key': 'edidMode', 'value': 'copy'}), INT),
                ('autoVrr', click('[data-cap-vrr]'), "!document.querySelector('[data-cap-vrr]').checked", (S, {'deviceId': SERIAL, 'interruptOk': True, 'key': 'autoVrr', 'value': True}), INT),
                ('gain headphones', slide('headphones', 12), "document.querySelector('[data-cap-gain=headphones]').value === '-6'", (S, {'deviceId': SERIAL, 'interruptOk': True, 'key': 'audioGain', 'value': {'channel': 'headphones', 'gain': 12}}), INT),
                ('gain controller', slide('controller', 5000), "document.querySelector('[data-cap-gain=controller]').value === '-100'", (S, {'deviceId': SERIAL, 'interruptOk': True, 'key': 'audioGain', 'value': {'channel': 'controller', 'gain': 5000}}), INT),
                ('gain hdmi', slide('hdmi', -20), "document.querySelector('[data-cap-gain=hdmi]').value === '0'", (S, {'deviceId': SERIAL, 'interruptOk': True, 'key': 'audioGain', 'value': {'channel': 'hdmi', 'gain': -20}}), INT),
                ('gain microphone', slide('microphone', 30), "document.querySelector('[data-cap-gain=microphone]').value === '10'", (S, {'deviceId': SERIAL, 'interruptOk': True, 'key': 'audioGain', 'value': {'channel': 'microphone', 'gain': 30}}), INT),
                ('audioBitstream', click('[data-cap-nonpcm]'), "!document.querySelector('[data-cap-nonpcm]').checked", (S, {'deviceId': SERIAL, 'interruptOk': True, 'key': 'audioBitstream', 'value': True}), INT),
                ('hdcpDetection', click('[data-cap-hdcp]'), "document.querySelector('[data-cap-hdcp]').checked", (S, {'deviceId': SERIAL, 'interruptOk': True, 'key': 'hdcpDetection', 'value': False}), INT),
            ]
            for name, js, back, req, dialog in cases:
                await tab.goto('audio' if name.startswith('gain ') or name == 'audioBitstream' else 'video')
                posts, dlg = await tab.act(js, accept=False)
                check(not posts and dlg == [dialog], f'{name} dismissed: {posts} {dlg}')
                check(await tab.ev(back), f'{name} dismissed: the control is back')
                posts, dlg = await tab.act(js, accept=True, wait=1.5)
                check(posts == [req] and dlg == [dialog], f'{name} accepted: {posts} {dlg}')
                await tab.idle(5)
            card = http(f'/api/devices/{SERIAL}')['device']['Capture']
            check(card['AutoVrr']['Value'] is True and card['AutoVrr']['Source'] == 'set' and card['Audio']['Gains']['headphones']['Value'] == 12 and card['EdidMode']['Name'] == 'copy', f'the card has the values: {card["AutoVrr"]}')
            sub = await tab.ev("document.querySelector('[data-cap-vrr]').closest('.set').textContent")
            check(T('cap.autoVrrSet', state=T('cap.on'), time='')[:14] in sub, f'Auto-VRR shows what was set: {sub[-60:]}')

            # HDMI preset: restarts the card (restartOk), one dialog with both texts, the page is locked while it runs
            js = change('[data-cap-preset]', '2.1-120')
            posts, dlg = await tab.act(js, accept=False)
            check(not posts and dlg == [RESTART] and await tab.ev("document.querySelector('[data-cap-preset]').value === '2.1-144'"), f'hdmiPreset dismissed: {posts} {dlg}')
            posts, dlg = await tab.act(js, accept=True, wait=0.6)
            check(posts == [(M, {'deviceId': SERIAL, 'interruptOk': True, 'restartOk': True, 'key': 'hdmiPreset', 'value': '2.1-120'})] and dlg == [RESTART], f'hdmiPreset accepted: {posts} {dlg}')
            lock = await tab.ev("""(() => ({ working: document.querySelector('.cap-working')?.textContent.trim(), disabled: [...document.querySelectorAll('.cap-body select, .cap-body input, .cap-body button')].filter(e => !e.disabled && !e.closest('summary') && !e.closest('.seg')).length,
              seg: document.querySelector('[data-cap-usb]').hasAttribute('data-locked') }))()""")
            check(lock['working'] == T('cap.restarting') and lock['disabled'] == 0 and lock['seg'], f'locked while the card restarts: {lock}')
            await tab.shot('cap-ui-restarting.png')
            check(await tab.idle(), 'restart finished')
            check(await tab.ev("document.querySelector('[data-cap-preset]').value") == '2.1-120', 'HDMI preset after the restart')

            # USB mode
            js = click('[data-cap-usb] button[data-v="4k60"]')
            posts, dlg = await tab.act(js, accept=False)
            check(not posts and dlg == [RESTART] and await tab.ev("document.querySelector('[data-cap-usb] [aria-pressed=true]').dataset.v === '4k144'"), f'usbMode dismissed: {posts} {dlg}')
            posts, dlg = await tab.act(js, accept=True, wait=0.6)
            check(posts == [(M, {'deviceId': SERIAL, 'interruptOk': True, 'restartOk': True, 'key': 'usbMode', 'value': '4k60'})] and dlg == [RESTART], f'usbMode accepted: {posts} {dlg}')
            check(await tab.idle() and await tab.ev("document.querySelector('[data-cap-usb] [aria-pressed=true]').dataset.v") == '4k60', 'USB mode after re-enumeration')
            posts, dlg = await tab.act(click('[data-cap-usb] button[data-v="4k60"]'), accept=True)
            check(not posts and not dlg, 'the mode that is already set sends nothing')

            # Neu lesen
            posts, dlg = await tab.act(click('[data-cap-read]'), accept=False)
            check(not posts and dlg == [INT], f'read again dismissed: {posts} {dlg}')
            posts, dlg = await tab.act(click('[data-cap-read]'), accept=True, wait=1.5)
            check(posts == [('/api/ui/capture/read', {'deviceId': SERIAL, 'interruptOk': True, 'what': 'status'})] and dlg == [INT], f'read again accepted: {posts}')
            await tab.idle(5)
            kept = await tab.ev("(() => ({ vrr: document.querySelector('[data-cap-vrr]').checked, note: document.querySelector('[data-cap-vrr]').closest('.set').textContent }))()")
            check(kept['vrr'] is True, 'a new read keeps what OpenLinkHub set for Automatic VRR')

            # Erweitert: HDR to SDR, EDID, firmware notice
            check(await tab.ev("!document.querySelector('.cap-advanced').open"), 'Erweitert is closed at first')
            await tab.ev("document.querySelector('.cap-advanced summary').click()")
            await tab.drain(0.3)
            check(await tab.ev("document.querySelector('.cap-advanced').open"), 'compatibility controls expand')
            posts, dlg = await tab.act(click('[data-cap-hdrsdr]'), accept=False)
            check(not posts and dlg == [INT] and await tab.ev("!document.querySelector('[data-cap-hdrsdr]').checked"), f'hdrToSdr dismissed: {posts} {dlg}')
            posts, dlg = await tab.act(click('[data-cap-hdrsdr]'), accept=True, wait=1.5)
            check(posts == [(S, {'deviceId': SERIAL, 'interruptOk': True, 'key': 'hdrToSdr', 'value': True})] and dlg == [INT], f'hdrToSdr accepted: {posts}')
            await tab.idle(5)
            check(await tab.ev("document.querySelector('.cap-advanced').open"), 'Erweitert stays open after a change')
            await tab.goto('info')
            check(T('cap.fwNotice') in await tab.ev("document.querySelector('.cap-fwnote').textContent"), 'firmware notice is on Info')
            for what, btn in (('edidTable', 'table'), ('edidLive', 'live')):
                posts, dlg = await tab.act(click(f'[data-cap-edidread={btn}]'), accept=False)
                check(not posts and dlg == [INT], f'{what} dismissed: {posts} {dlg}')
                posts, dlg = await tab.act(click(f'[data-cap-edidread={btn}]'), accept=True, wait=1.5)
                check(posts == [('/api/ui/capture/read', {'deviceId': SERIAL, 'interruptOk': True, 'what': what})] and dlg == [INT], f'{what} accepted: {posts}')
                await tab.idle(5)
                box = await tab.ev("document.querySelector('.cap-edidbox')?.textContent.replace(/\\s+/g, ' ')")
                check(box and '3840 × 2160 @ 120 Hz' in box and 'Linear PCM' in box and 'AC-3' in box, f'{what} info shown: {box}')
            await tab.shot('cap-ui-advanced.png')
            check('EDID' in (await tab.ev("document.querySelector('.cap-edidhead').textContent")), 'EDID view header')
            check(not tab.errors, f'settings page errors: {tab.errors}')
            styles = await tab.ev("""(() => getComputedStyle(document.querySelector('.cap-bar')).borderRadius)()""")
            check(styles == '7px', f'read bar styling: {styles}')
            # the drawing and its labels are on the RGB tab only (video and info show none)
            await tab.goto('rgb')
            styles = await tab.ev("""(() => {
              const tile = getComputedStyle(document.querySelector('.cap-tile'));
              const label = getComputedStyle(document.querySelector('.cap-lab'));
              return [tile.fontFamily, tile.fontSize, tile.borderRadius, label.fontFamily, label.fontSize, label.fontWeight];
            })()""")
            check('Barlow' in styles[0] and styles[1:3] == ['11px', '5px'], f'RGB preset tile styling: {styles}')
            check('Barlow' in styles[3] and styles[4:] == ['13px', '500'], f'drawing label styling: {styles}')

            # ---- other firmware: reads only ------------------------------------------------------------------------------------
            http('/api/ui/capture/fake/state', {'firmware': '1.0.9.0'})
            await tab.goto('video')
            await tab.act(click('[data-cap-read]'), accept=True, wait=1.5)
            await tab.idle(5)
            lk = await tab.ev("""(() => ({ note: document.querySelector('.set-note.warn')?.textContent, writes: [...document.querySelectorAll('[data-cap-edid],[data-cap-preset],[data-cap-vrr],[data-cap-gain],[data-cap-nonpcm],[data-cap-hdcp]')].map(e => e.disabled),
              usb: !!document.querySelector('[data-cap-usb]'), read: !document.querySelector('[data-cap-read]').disabled, partial: [...document.querySelectorAll('.set-note')].some(n => n.textContent.includes('USB')) }))()""")
            check(lk['note'] and '1.0.9.0' in lk['note'] and '1.0.10.2' in lk['note'], f'write lock reason: {lk["note"]}')
            check(lk['writes'] and all(lk['writes']) and lk['read'], f'writes disabled, reading allowed: {lk}')
            check(not lk['usb'] , f'USB mode not read on other firmware: {lk}')
            await tab.ev("document.querySelector('.cap-advanced summary')?.click()")
            await tab.drain(0.2)
            check(await tab.ev("[...document.querySelectorAll('[data-cap-hdrsdr]')].every(e => e.disabled)"), 'HDR to SDR locked as well')
            await tab.shot('cap-ui-firmware.png')

            # ---- no signal / HDR -------------------------------------------------------------------------------------------------
            http('/api/ui/capture/fake/state', {'firmware': '1.0.10.2', 'signal': False})
            await tab.act(click('[data-cap-read]'), accept=True, wait=1.5); await tab.idle(5)
            signal = await tab.ev("document.querySelector('.cap-info b').textContent")
            check(signal == T('cap.signalNo'), f'no signal: {signal}')
            http('/api/ui/capture/fake/state', {'signal': True, 'hdr': True})
            await tab.act(click('[data-cap-read]'), accept=True, wait=1.5); await tab.idle(5)
            signal = await tab.ev("document.querySelector('.cap-info b').textContent")
            check('HDR' in signal, f'HDR signal: {signal}')

            # ---- busy ---------------------------------------------------------------------------------------------------------------
            http('/api/ui/capture/fake/state', {'busy': True})
            await tab.goto('rgb'); await tab.goto('video')
            check(await tab.ev("[...document.querySelectorAll('.cap-body select, .cap-body input, .cap-body button[data-cap-read]')].every(e => e.disabled)") and await tab.ev("!!document.querySelector('.cap-working')"), 'busy: controls disabled with a note')
            http('/api/ui/capture/fake/state', {'busy': False})

            # ---- lighting not available -----------------------------------------------------------------------------------------------
            http('/api/ui/capture/fake/state', {'native': False})
            await tab.goto('rgb'); await tab.drain(0.3)
            check(await tab.ev("document.querySelectorAll('[data-cap-fx]').length === 15 && !!document.querySelector('[data-cap-color]')"), 'all software effects work without the firmware presets')
            http('/api/ui/capture/fake/state', {'native': True, 'lighting': False})
            await tab.goto('rgb'); await tab.drain(0.3)
            check(await tab.ev("document.querySelectorAll('[data-cap-fx]').length === 15 && !document.querySelector('[data-cap-color]')"), 'without the lamp array only the presets')
            http('/api/ui/capture/fake/state', {'native': False, 'lighting': False})
            await tab.ev("location.reload()"); await tab.drain(2.5)
            subs = await tab.ev(f"[...document.querySelectorAll('#nav .sub-item[data-dev=\"{SERIAL}\"]')].map(b => b.dataset.sec)")
            check(subs == ['video', 'audio', 'rgb', 'info'], f'all tabs remain available: {subs}')
            await tab.goto('rgb'); await tab.drain(0.3)
            check(await tab.ev("!!document.querySelector('.cap-hints') && !document.querySelector('[data-cap-save]')"), 'the RGB tab shows unavailable controls as a hint')
            http('/api/ui/capture/fake/state', {'native': True, 'lighting': True})
            await tab.ev("location.reload()"); await tab.drain(2.5)

            # ---- Automatic VRR remembered across a restart of OpenLinkHub: the card was not read, the value is there after the read ------
            http('/api/ui/capture/fake/state', {'autoVrrRemembered': True})
            await tab.goto('video'); await tab.drain(0.3)
            check(await tab.ev("!!document.querySelector('.cap-bar [data-cap-read]') && !document.querySelector('[data-cap-vrr]')"), 'remembered Automatic VRR alone is not a read: empty state')
            await tab.act(click('[data-cap-read]'), accept=True, wait=1.5); await tab.idle(5)
            vrr = await tab.ev("(() => { const e = document.querySelector('[data-cap-vrr]'); return [e.checked, e.closest('.set').textContent]; })()")
            check(vrr[0] is True and T('cap.autoVrrSet', state=T('cap.on'), time='')[:14] in vrr[1], f'remembered Automatic VRR after the first read: {vrr}')
            http('/api/ui/capture/fake/state', {'autoVrrRemembered': False})
            await tab.goto('video'); await tab.drain(0.3)
            await tab.act(click('[data-cap-read]'), accept=True, wait=1.5); await tab.idle(5)
            vrr = await tab.ev("(() => { const e = document.querySelector('[data-cap-vrr]'); return [e.checked, e.closest('.set').textContent]; })()")
            check(vrr[0] is False and T('cap.autoVrrUnknown') in vrr[1], f'never set by OpenLinkHub: {vrr}')

            # ---- narrow screens: no horizontal overflow ---------------------------------------------------------------------------
            for w in (1400, 1100, 820, 600, 420, 360):
                await tab.size(w)
                for sec in ('video', 'audio', 'rgb', 'info'):
                    await tab.goto(sec); await tab.drain(0.3)
                    over = await tab.ev("""(() => { const de = document.documentElement; const st = document.querySelector('[data-stage]'); const m = document.querySelector('main').getBoundingClientRect();
                      const labs = [...document.querySelectorAll('.cap-lab')].map(l => l.getBoundingClientRect()); const inside = labs.every(r => r.left >= m.left - 1 && r.right <= m.right + 1);
                      const a = labs[0], b = labs[1];
                      return { over: de.scrollWidth - de.clientWidth, inside, apart: a && b ? Math.max(b.left - a.right, a.left - b.right) : null, stage: st?.getBoundingClientRect().width }; })()""")
                    check(over['over'] <= 1 and over['inside'] and (over['apart'] is None or over['apart'] > 8), f'{w}px {sec}: {over}')
            await tab.size(420)
            await tab.goto('rgb'); await tab.drain(0.3)
            await tab.shot('cap-ui-narrow-light.png', 420, main_only=True)
            await tab.goto('video'); await tab.drain(0.3)
            await tab.shot('cap-ui-narrow.png', 420, main_only=True)
            check(not tab.errors, f'errors: {tab.errors}')
        finally:
            tab.proc.terminate()
    print(f'{checks[0]} checks, {len(fails)} failed')
    for f in fails:
        print('  FAIL', f)
    sys.exit(1 if fails else 0)


asyncio.run(main())
