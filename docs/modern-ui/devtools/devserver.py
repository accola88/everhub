"""Read-only test server for the modern UI.
- serves the repo's static/ files and /ui/
- forwards GET /api/* (and the read-only POST /api/color/getLedData) to the running OpenLinkHub
- NEVER forwards writes: other POST/PUT/DELETE are answered locally and logged
- emulates the new /api/ui/* endpoints that the installed OpenLinkHub does not have yet
"""
import json, sys, os, re, time, urllib.request, urllib.parse, http.server, socketserver, threading

REPO = sys.argv[1]
PORT = int(sys.argv[2]) if len(sys.argv) > 2 else 27010
UPSTREAM = 'http://127.0.0.1:27003'
LCD_HARNESS = os.environ.get('LCD_HARNESS', 'http://127.0.0.1:27011')   # fork's LCD endpoints on a copy of the images (lcdharness); tests use their own (27016)
layout = {}
# test view memory: everything the UI "saves" is kept here and laid over the real (read-only) data
T = {'lcd': {}, 'prof': {}, 'led': {}, 'kb': [], 'ov': {}, 'tw': {}, 'probe': {}, 'dev': {}, 'chan': {}, 'perf': {}, 'dash': None, 'act': {}, 'mka': {}, 'graph': {}, 'temp': {}, 'steps': {}, 'set': {}, 'kka': {}, 'auto': {}, 'bat': {}, 'hwmon': {}}
ch_override = {}   # (device, channel) -> effect, test view only
fx_override = {}   # test view only: effect chosen in the UI, never sent to OpenLinkHub
# optional fake devices (DEVFAKES=1): the drivers of phase 2 shaped exactly like their backend JSON (see fakes.py)
import copy, sys as _sys
_sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import fakes as FK
# DEVFAKES=omega: the person's own devices (read-only) plus only the fake SCUF OMEGA and SABRE v3 PRO – "my whole dashboard"
FAKE_MODE = os.environ.get('DEVFAKES', '')
# SHOWCASE=serial1,serial2,...: the device lists show only these (fake) devices, in this order – screenshots without the real devices of the machine
SHOWCASE = [x for x in os.environ.get('SHOWCASE', '').split(',') if x]
FAKES_ON = FAKE_MODE in ('1', 'omega')
if FAKE_MODE == 'omega':
    FK.FAKES.clear()
FAKES = {k: (v[2]['product'], v[0]) for k, v in FK.FAKES.items()} if FAKES_ON else {}
LSH = None   # lshfake (DEVFAKES=1): the test hub's hub-only calls
def fake_device(serial):
    """fake device JSON with jittering values and everything the test view remembered"""
    d = FK.jitter(FK.FAKES[serial][2])
    p = d.get('DeviceProfile')
    if isinstance(p, dict): p.update(copy.deepcopy(T['dev'].get(serial, {})))
    rgb_coll = 'rgbDevices' if d.get('rgbDevices') else 'devices'
    for coll in ('devices', 'rgbDevices'):
        for k, c in (d.get(coll) or {}).items():
            if not isinstance(c, dict): continue
            key = (serial, str(c.get('channelId', k)))
            if coll == 'devices': c.update({kk: vv for kk, vv in T['chan'].get(key, {}).items() if kk != 'rgbLabel' and not kk.startswith('_')})
            if coll == rgb_coll:
                if key in ch_override: c['rgb'] = ch_override[key]
                if 'rgbLabel' in T['chan'].get(key, {}): c['label'] = T['chan'][key]['rgbLabel']
    if serial in fx_override and isinstance(p, dict): p['SlipstreamRGBProfile' if isinstance(d.get('RGBModes'), dict) else 'RGBProfile'] = fx_override[serial]
    if serial in (T.get('uprof') or {}): d['userProfiles'] = {n: {**((d.get('userProfiles') or {}).get(n) or {}), 'Active': n == T['uprof'][serial]['active']} for n in T['uprof'][serial]['names']}
    apply_argb(serial, d)
    if isinstance(p, dict): apply_lcd(serial, p)
    apply_kprof(serial, p)
    if isinstance(p, dict) and p.get('Keyboards'): d = patch_device(serial, {'device': d})['device']
    for (sr, kidx), ka in T['mka'].items():
        if sr == serial and isinstance(d.get('KeyAssignment'), dict) and str(kidx) in d['KeyAssignment']: d['KeyAssignment'][str(kidx)].update(ka)
    return d
KBMAP = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), 'kbmap.json')))

def fake_kb(name):
    # a K100-shaped device carrying another model's layout file, for layout tests only
    dev = json.loads(up('/api/devices/' + K100))
    kb = json.load(open(os.path.join(REPO, 'database/keyboard', name + '.json')))
    d = dev['device']; d['product'] = name; d['serial'] = 'kbtest-' + name
    d['UIKeyboard'], d['UIKeyboardRow'] = KBMAP[name]
    d['DeviceProfile']['Keyboards'] = {'default': kb}; d['DeviceProfile']['Profile'] = 'default'; d['DeviceProfile']['Profiles'] = ['default']
    d['DeviceProfile']['RGBProfile'] = 'keyboard'
    return dev
writes = []
lock = threading.Lock()

def up(path, method='GET', body=None):
    req = urllib.request.Request(UPSTREAM + path, data=body, method=method, headers={'Content-Type': 'application/json'} if body else {})
    with urllib.request.urlopen(req, timeout=10) as r:
        return r.read()

def real_serial(env, product):
    """serial of a real device of the installed service (env var first, else the first device whose Product contains `product`);
    the dev tools need one real keyboard (K100) and one real hub to borrow their answers. Never hard-code a user's serial here."""
    if os.environ.get(env): return os.environ[env]
    try:
        devs = json.loads(up('/api/devices/')).get('devices') or {}
        return next((sr for sr, d in devs.items() if product.lower() in str((d or {}).get('Product', '')).lower()), '')
    except Exception: return ''

K100 = real_serial('K100_SERIAL', 'K100')   # a real keyboard of the installed service stands in for fake answers
HUB = real_serial('HUB_SERIAL', 'iCUE LINK System Hub')
if FAKES_ON:
    if FAKE_MODE == '1':
        import kbfakes as KBF
        FK.FAKES.update(KBF.build(REPO, json.loads(up('/api/devices/' + K100))['device']))
        import mfakes as MF
        FK.FAKES.update(MF.build(REPO))
        import srcfakes as SF
        FK.FAKES.update(SF.build(REPO))
        import dfakes as DFK   # wireless receivers (dongles) with PairedDevices / polling rate
        FK.FAKES.update(DFK.build(REPO))
        try: FK.FAKES.update(DFK.build_memory(REPO, json.loads(up('/api/devices/i2c8'))['device']))   # 4 module memory kit
        except Exception as e: print('no mem-4 fake:', e)
        import lshfake as LSH   # iCUE LINK System Hub with VRM cooler, LINK adapters, PSU, two XD5 LCDs
        FK.FAKES.update(LSH.build(REPO, FK))
    import omegafake as OMF
    FK.FAKES.update(OMF.build())
    import sabrefake as SBF
    FK.FAKES.update(SBF.build())
    import capturefake as CPF   # AVerMedia Live Gamer Ultra 2.1 capture card (also in the omega mode)
    FK.FAKES.update(CPF.build())
    FAKES.update({k: (v[2]['product'], v[0]) for k, v in FK.FAKES.items()})
is_fake_kb = lambda s: s in FAKES and FK.FAKES[s][0] == 'keyboard'

FORK = os.environ.get('OMEGA_FORK', 'http://127.0.0.1:27020')
_fork_serial = {'v': None}
def omega_live_from_fork(analog=False):
    """button states of the real OMEGA from the fork (singletest.sh omegaui); status 0 when it does not run"""
    def call(path, body=None):
        req = urllib.request.Request(FORK + path, data=json.dumps(body).encode() if body is not None else None,
                                     headers={'Content-Type': 'application/json'}, method='POST' if body is not None else 'GET')
        with urllib.request.urlopen(req, timeout=0.4) as r:
            return json.loads(r.read())
    try:
        if not _fork_serial['v']:
            devs = call('/api/ui/devices')
            devs = devs.get('data', devs) if isinstance(devs, dict) else devs
            _fork_serial['v'] = next((x['serial'] for x in devs if x.get('template') == 'scufomega.html' and x.get('category') == 'controller'), None)
        if not _fork_serial['v']:
            return {'code': 200, 'status': 0, 'message': 'no OMEGA in the fork'}
        r = call('/api/ui/omega/live', {'deviceId': _fork_serial['v'], 'analog': bool(analog)})
        if r.get('status') != 1: _fork_serial['v'] = None
        return r
    except Exception:
        _fork_serial['v'] = None
        return {'code': 200, 'status': 0, 'message': 'fork not running'}

def ui_devices():
    lst = json.loads(up('/api/devices/'))['devices']
    out = []
    for serial, d in lst.items():
        try: dev = json.loads(up('/api/devices/' + urllib.request.quote(serial))).get('device') or {}
        except Exception: dev = {}
        tpl = dev.get('Template', '') or ''
        if 'UIKeyboard' in dev: cat = 'keyboard'
        elif tpl.startswith('memory'): cat = 'memory'
        elif isinstance(dev.get('devices'), dict) and any(isinstance(c, dict) and 'rpm' in c for c in dev['devices'].values()): cat = 'cooling'
        else: cat = 'generic'
        # the methods the real driver has (lsh / memory / k100), so the UI picks the same sections as with the real backend
        prof = ['ChangeDeviceProfile', 'SaveUserProfile', 'ProcessSetRgbCluster', 'ProcessSetOpenRgbIntegration']
        methods = {'cooling': prof + ['DeleteDeviceProfile', 'UpdateSpeedProfileBulk', 'UpdateRgbProfileBulk', 'SetCommanderDuoOverride', 'GetCommanderDuoOverride', 'UpdateSpeedProfile', 'UpdateRgbProfile', 'UpdateRgbProfileData', 'UpdateDeviceLcd', 'ProcessSetLedData', 'ProcessGetLedData', 'UpdateDeviceLabel',
                               'ProcessGetRgbOverride', 'ProcessSetRgbOverride', 'ProcessGetRgbTimewarp', 'ProcessSetRgbTimewarp', 'ProcessSetRgbTemperatureProfile', 'GetTemperatureProbes'],
                   'memory': prof + ['DeleteDeviceProfile', 'UpdateRgbProfile', 'ProcessSetLedData', 'ProcessGetLedData', 'ProcessGetRgbOverride', 'ProcessSetRgbOverride'],
                   'keyboard': prof + ['UpdateRgbProfile', 'UpdateKeyboardColor', 'UpdateDeviceKeyAssignment', 'UpdateControlDial', 'UpdatePollingRate', 'UpdateDebounceTime', 'ProcessGetKeyboardPerformance', 'ProcessGetKeyboardControlDialColors']}.get(cat, [])
        # better: the exported methods of the real driver, read from its Go source (template name = driver package)
        drv = tpl.split('.')[0]
        src = os.path.join(REPO, 'src/devices', drv, drv + '.go')
        if drv and os.path.isfile(src):
            methods = sorted(set(re.findall(r'^func \(d \*Device\) ([A-Z]\w*)\(', open(src, encoding='utf-8').read(), re.M)))
        chans = []
        for k, c in (dev.get('devices') or {}).items():
            if not isinstance(c, dict): continue
            # LED counts are hidden from the normal JSON; real backend reads them via reflection
            led = c.get('ledChannels') or (24 if 'H1' in (c.get('name') or '') else 34 if 'QX' in (c.get('name') or '') else 0)
            chans.append({'key': k, 'fields': {'ChannelId': c.get('channelId', int(k) if str(k).isdigit() else 0), 'LedChannels': led}})
        out.append({'serial': serial, 'product': d.get('Product'), 'hidden': d.get('Hidden'), 'template': tpl, 'category': cat, 'methods': sorted(methods), 'flags': {}, 'channels': chans})
    for serial in FAKES:
        e = FK.ui_entry(serial); out.append(e)
        for port in (T.get('argb') or {}).get(serial, {}):
            if e.get('rgbChannels') is not None and not any(c['key'] == str(port) for c in e['rgbChannels']):
                e['rgbChannels'].append({'key': str(port), 'fields': {'ChannelId': port, **FK.FAKES[serial][3].get(('rgb', port), {})}})
        if serial.startswith('dg-'): e['hidden'] = True   # the real receiver drivers register hidden, as here
        if LSH and serial == LSH.SERIAL:
            for (_, ch), n in LSH.led_overrides(T).items():
                for c in e['channels']:
                    if str(c['fields'].get('ChannelId')) == ch: c['fields']['LedChannels'] = n
    return out

def col(c, b=1):
    c = dict(c or {}); c['brightness'] = b; return c

def sub_ck(req):
    """state key of a channel; the sub devices of a LINK adapter (subDeviceId > 0) each have their own"""
    sub = int(req.get('subDeviceId') or 0)
    return (req.get('deviceId'), str(req.get('channelId')) + (f':{sub}' if sub else ''))

def apply_lcd(serial, p):
    """LCD mode / image / rotation / brightness the test view changed (T['lcd'], per channel) laid over a DeviceProfile"""
    for (sr, ch), v in T['lcd'].items():
        if sr != serial: continue
        for key, mapname, single in (('mode', 'LCDModes', 'LCDMode'), ('image', 'LCDImages', 'LCDImage'), ('rotation', 'LCDRotations', 'LCDRotation'), ('brightness', 'LCDBrightness', None)):
            if key not in v: continue
            if isinstance(p.get(mapname), dict) and (str(ch) in p[mapname] or p[mapname]): p[mapname][str(ch)] = v[key]
            elif single: p[single] = v[key]

def patch_device(serial, dev):
    d = dev.get('device') or {}
    p = d.setdefault('DeviceProfile', {})
    p.update(T['dev'].get(serial, {}))
    apply_lcd(serial, p)
    for k, c in (d.get('devices') or {}).items():
        if isinstance(c, dict): c.update(T['chan'].get((serial, str(c.get('channelId', k))), {}))
    kb = (p.get('Keyboards') or {}).get(p.get('Profile'))
    if kb:
        for (sr, kid), a in (T.get('kka') or {}).items():
            if sr != serial: continue
            for r in kb.get('row', {}).values():
                if kid in r.get('keys', {}): r['keys'][kid].update(a)
        for (sr, kid), a in T['act'].items():
            if sr != serial: continue
            for r in kb.get('row', {}).values():
                for k_id, k in r.get('keys', {}).items():
                    if kid == 'all' or str(kid) == str(k_id): k.update(a)
        zones = kb.get('zones') or {}
        for op in [o for o in T['kb'] if o['deviceId'] == serial and zones]:
            # zone keyboards: option 0 colours the zone of the key, option 2 all zones (as k55 UpdateDeviceColor)
            if op.get('keyOption') == 2: targets = list(zones)
            else: targets = [str(k.get('zone')) for r in kb.get('row', {}).values() for k_id, k in r.get('keys', {}).items() if str(k_id) == str(op.get('keyId'))]
            for z in targets:
                if z in zones: zones[z]['color'] = {**zones[z].get('color', {}), **op['color']}
        for op in [o for o in T['kb'] if o['deviceId'] == serial and not zones]:
            rows = kb.get('row', {})
            row_of = {kid: rid for rid, r in rows.items() for kid in r.get('keys', {})}
            for rid, r in rows.items():
                for kid, k in r.get('keys', {}).items():
                    o = op.get('keyOption'); kidn = int(kid)
                    hit = o == 2 or (o == 3 and kidn in (op.get('keys') or [])) or (o == 0 and kidn == op.get('keyId')) or (o == 1 and row_of.get(str(op.get('keyId'))) == rid)
                    if hit: k['color'] = {**k.get('color', {}), **op['color']}
    return dev

def harness(handler, method, body=None, path=None):
    req = urllib.request.Request(LCD_HARNESS + (path or handler.path), data=body, method=method)
    ct = handler.headers.get('Content-Type')
    if ct: req.add_header('Content-Type', ct)
    try:
        with urllib.request.urlopen(req, timeout=20) as r:
            data = r.read(); handler.send_response(r.status)
            handler.send_header('Content-Type', r.headers.get('Content-Type', 'application/octet-stream'))
            for hk in ('X-Lcd-Frames', 'X-Lcd-Delay-Ms', 'Cache-Control'):
                if r.headers.get(hk) is not None: handler.send_header(hk, r.headers.get(hk))
            handler.send_header('Content-Length', str(len(data))); handler.end_headers(); handler.wfile.write(data)
    except urllib.error.HTTPError as e:
        handler.send_response(e.code); handler.end_headers()
    except Exception as e:
        handler.send_json({'code': 502, 'status': 0, 'message': f'LCD-Testdienst nicht erreichbar: {e}'}, 502)

# ---- fan curves (test view only): /api/temperatures/* writes are kept in T['temp'] and laid over the real list
LIQUID_STEPS = [(0, 30, 30, 50), (30, 32, 30, 50), (32, 34, 40, 50), (34, 36, 40, 50), (36, 38, 40, 60), (38, 40, 40, 60), (40, 42, 50, 60),
                (42, 44, 60, 70), (44, 46, 70, 80), (46, 48, 80, 90), (48, 50, 90, 90), (50, 60, 100, 100)]
INTERNAL_PROFILES = ('Quiet', 'Normal', 'Performance', 'aioCriticalTemperature', 'balancedAio', 'balancedFans')
SENSOR_NAMES = {0: 'CPU', 1: 'GPU', 2: 'Liquid Temperature (AIO)', 3: 'Storage Temperature', 4: 'Temperature Probe', 5: 'CPU + GPU', 6: 'External HWMON',
                7: 'External binary', 8: 'Multi GPU', 9: 'Global Temperature Probe', 10: 'PSU', 11: 'Multi GPUs'}
def macros():
    """test copy of the macros, started from the installed service (GET only), then changed like src/macro + requests.go"""
    if not T.get('mac'):
        try: T['mac'] = {int(k): v for k, v in (json.loads(up('/api/macro/')).get('data') or {}).items()}
        except Exception: T['mac'] = {}
        for m in T['mac'].values():
            m['actions'] = {int(k): a for k, a in (m.get('actions') or {}).items()}
            for a in m['actions'].values():   # src/macro Init (0.9.5): old profiles get the default typing speed
                if (a.get('textDelayMs') or 0) < 10: a['textDelayMs'] = 40
                a.setdefault('textDelayJitterMs', 0)
        T['mac']['_init'] = True
    return {k: v for k, v in T['mac'].items() if k != '_init'}

def macro_write(p, req):
    M = macros(); fail = lambda m: {'code': 200, 'status': 0, 'message': m}; okm = lambda m: {'code': 200, 'status': 1, 'message': m}
    if p == '/api/macro/new':
        n = req.get('macroName') or ''
        if len(n) < 3: return fail('txtUnableToValidateMacroName')
        if not re.fullmatch(r'[a-zA-Z0-9]+', n): return fail('txtProfileInvalidName')
        if any(m['name'].lower() == n.lower() for m in M.values()): return fail('exists')
        i = max(M.keys(), default=0) + 1
        T['mac'][i] = {'id': i, 'name': n, 'repeat': 0, 'repeatDelay': 0, 'actions': {}}; return okm('txtMacroProfileCreated')
    m = M.get(req.get('macroId'))
    if m is None: return fail('txtInvalidMacroSelected')
    if p == '/api/macro/profile': del T['mac'][m['id']]; return okm('deleted')
    if p == '/api/macro/updateSettings':
        if req.get('macroRepeat', 0) < -1 or req.get('macroRepeatDelay', 0) < 0: return fail('invalid')
        m['repeat'] = req['macroRepeat']; m['repeatDelay'] = req['macroRepeatDelay']; return okm('saved')
    if p == '/api/macro/value':
        if req.get('macroIndex') not in m['actions']: return fail('no such value')
        del m['actions'][req['macroIndex']]
        m['actions'] = {n: m['actions'][k] for n, k in enumerate(sorted(m['actions']))}   # 0.9.5 closes the gap (src/macro DeleteMacroValue)
        return okm('deleted')
    if p == '/api/macro/newValue':
        t_ = req.get('macroType') or 0
        if t_ < 3 or t_ > 20: return fail('txtInvalidMacroType')
        if t_ == 3 and not req.get('macroValue'): return fail('txtInvalidMacroValue')
        if t_ == 5 and (req.get('macroDelay') or 0) < 1: return fail('txtInvalidMacroDelay')
        if t_ == 6 and not req.get('macroText'): return fail('txtInvalidMacroText')
        td, tj = req.get('textDelayMs') or 0, req.get('textDelayJitterMs') or 0   # requests.go 0.9.5: checked for text steps only
        if t_ == 6 and not 10 <= td <= 1000: return fail('txtInvalidTypingDelay')
        if t_ == 6 and not 0 <= tj <= 500: return fail('txtInvalidJitterDelay')
        x, y = (req.get('mousePositionX') or 0, req.get('mousePositionY') or 0) if t_ == 20 else (0, 0)
        if x < 0 or y < 0: return fail('txtInvalidMousePosition')
        # the backend's key: len(actions) – overwrites the last action after a delete in the middle
        m['actions'][len(m['actions'])] = {'actionType': t_, 'actionCommand': req.get('macroValue') or 0, 'actionDelay': req.get('macroDelay') or 0, 'actionHold': False,
                                           'actionRepeat': 0, 'actionRepeatDelay': 0, 'actionText': req.get('macroText') or '', 'mousePositionX': x, 'mousePositionY': y,
                                           'mousePositionAbsolute': bool(req.get('mousePositionAbsolute')) if t_ == 20 else False, 'textDelayMs': td, 'textDelayJitterMs': tj}
        return okm('txtMacroProfileValueSaved')
    if p == '/api/macro/updateValue':
        a = m['actions'].get(req.get('macroIndex'))
        if a is None: return fail('no such value')
        if not 0 <= (req.get('actionRepeatValue') or 0) <= 100: return fail('txtInvalidMacroRepeatValue')
        if not 0 <= (req.get('actionRepeatDelay') or 0) <= 10000: return fail('txtInvalidMacroRepeatDelayValue')
        if req.get('pressAndHold'):
            others = [i for i, v in m['actions'].items() if v['actionType'] != 5]
            if all(i == req['macroIndex'] or m['actions'][i]['actionHold'] for i in others): return {'code': 200, 'status': 0, 'message': 'txtMacroPressAndHoldInvalid'}
        td, tj = req.get('textDelayMs') or 0, req.get('textDelayJitterMs') or 0   # src/macro UpdateMacroValue: out of range -> 40 / 0
        if td < 10 or td > 1000: td = 40
        if tj < 0 or tj > 1000: tj = 0
        a.update({'textDelayMs': td, 'textDelayJitterMs': tj, 'actionHold': bool(req.get('pressAndHold')), 'actionRepeat': req.get('actionRepeatValue') or 0, 'actionRepeatDelay': req.get('actionRepeatDelay') or 0,
                  'mousePositionX': req.get('mousePositionX') or 0, 'mousePositionY': req.get('mousePositionY') or 0, 'mousePositionAbsolute': bool(req.get('mousePositionAbsolute'))})
        return okm('saved')
    return fail('unknown')

def app_catalog():
    """GET /api/application/applications of the fork: the files in database/applications"""
    out = []
    d = os.path.join(REPO, 'database/applications')
    for f in sorted(os.listdir(d)) if os.path.isdir(d) else []:
        if f.endswith('.json'):
            try: a = json.load(open(os.path.join(d, f), encoding='utf-8'))
            except Exception: continue
            out.append({'id': a.get('id'), 'name': a.get('name'), 'layout': a.get('layout', ''), 'executables': a.get('executables') or [], 'steamAppId': a.get('steamAppId', 0), 'manual': bool(a.get('manual'))})
    return out

def app_write(p, req, port):
    """the fork's application profile requests (requests.go + appmonitor), test copy in T['apps']"""
    T.setdefault('apps', {})
    fail = lambda m: {'code': 200, 'status': 0, 'message': m}
    aid = req.get('applicationId') or ''
    if not re.fullmatch(r'[a-zA-Z0-9-]+', aid): return fail('txtUnableToValidateRequest')
    if p.endswith('/delete'):
        if aid not in T['apps']: return fail('txtAppsDeleteFailed')
        del T['apps'][aid]; return {'code': 200, 'status': 1, 'message': 'txtAppsDeleted'}
    app = next((a for a in app_catalog() if a['id'] == aid), None)
    if not app: return fail('txtAppsSaveFailed')
    for m in (req.get('activeProfiles') or {}, req.get('passiveProfiles') or {}):
        for serial, prof in m.items():
            if not re.fullmatch(r'[a-zA-Z0-9-]+', serial): return fail('txtNonExistingDevice')
            if not re.fullmatch(r'[a-zA-Z0-9]+', prof or ''): return fail('txtProfileOnlyLettersNumbers')
            try: dev = json.loads(urllib.request.urlopen(f'http://127.0.0.1:{port}/api/devices/{urllib.request.quote(serial)}', timeout=10).read()).get('device')
            except Exception: dev = None
            if not dev: return fail('txtNonExistingDevice')
            if prof not in (dev.get('userProfiles') or {}): return fail('txtUnableToChangeUserProfile')
    prof = {'applicationId': aid, 'applicationName': app['name'], 'enabled': bool(req.get('enabled')), 'manual': bool(req.get('manual')),
            'activeProfiles': dict(req.get('activeProfiles') or {}), 'passiveProfiles': dict(req.get('passiveProfiles') or {})}
    if p.endswith('/new'):
        if aid in T['apps']: return fail('txtAppsSaveFailed')
        prof['manual'] = app['manual']   # AddApplicationProfile takes it from the catalogue
    elif aid not in T['apps']: return fail('txtAppsSaveFailed')
    T['apps'][aid] = prof
    return {'code': 200, 'status': 1, 'message': 'txtAppsSaved'}

CLUSTER_MODES = ['circle', 'circleshift', 'colorpulse', 'colorshift', 'colorwarp', 'cpu-temperature', 'flickering', 'gpu-temperature', 'gradient', 'marquee',
                 'nebula', 'rain', 'rainbow', 'pastelrainbow', 'rotator', 'sequential', 'spinner', 'spiralrainbow', 'pastelspiralrainbow', 'static', 'storm',
                 'visor', 'watercolor', 'wave']
def fake_cluster(port):
    """GET /api/devices/cluster as the fork answers it (0.9.4 cannot encode it: ClusterController.WriteColorEx without json:"-").
    Members = devices whose profile has RGBCluster (with what the test view changed); memory joins per module, a hub with all its LEDs."""
    try: prof = json.load(open('/var/lib/openlinkhub/database/profiles/cluster.json'))
    except Exception: prof = {'RGBProfile': 'static', 'BrightnessSlider': 100, 'OriginalBrightness': 100}
    prof.update({k: v for k, v in T['dev'].get('cluster', {}).items() if k in ('BrightnessSlider',)})
    if 'cluster' in fx_override: prof['RGBProfile'] = fx_override['cluster']
    ctrls = []
    for e in ui_devices():
        s = e['serial']
        if e.get('hidden') or s == 'cluster' or 'ProcessSetRgbCluster' not in (e.get('methods') or []): continue
        try: dev = json.loads(urllib.request.urlopen(f'http://127.0.0.1:{port}/api/devices/{urllib.request.quote(s)}', timeout=10).read()).get('device') or {}
        except Exception: continue
        if not (dev.get('DeviceProfile') or {}).get('RGBCluster'): continue
        leds = [(c['fields'].get('ChannelId', 0), c['fields'].get('LedChannels') or 0) for c in e.get('channels') or []]
        if e.get('category') == 'memory':
            for k, (cid, n) in enumerate(leds): ctrls.append({'Product': dev.get('product') or e.get('product'), 'Serial': f'{s}-{k}', 'LedChannels': n or 12, 'ChannelId': cid})
        else: ctrls.append({'Product': dev.get('product') or e.get('product'), 'Serial': s, 'LedChannels': sum(n for _, n in leds) or 1, 'ChannelId': 0})
    try: rgbd = json.loads(urllib.request.urlopen(f'http://127.0.0.1:{port}/api/color/cluster', timeout=10).read()).get('data')
    except Exception: rgbd = None
    return {'product': 'Cluster', 'serial': 'cluster', 'DeviceProfile': prof, 'Rgb': rgbd, 'Controllers': ctrls, 'Exit': False, 'RGBModes': CLUSTER_MODES, 'CpuTemp': 0, 'GpuTemp': 0}

def autostart_state():
    """GET /api/ui/autostart (src/server/modernui_autostart.go): the switch "Start with the system" (the flag file is absent) and the
    state of everhub-autostart.service. The test view remembers it; /__autostart {helper, enabled} sets it for a test"""
    return {'enabled': T['auto'].get('enabled', True), 'helper': T['auto'].get('helper', 'enabled')}

def battery_state():
    """GET /api/ui/battery (src/server/modernui_battery.go): the switch "Battery in the taskbar" (on by default) and whether the
    service may open /dev/uhid. The test view remembers it; /__battery {enabled, available} sets it for a test"""
    return {'enabled': T['bat'].get('enabled', True), 'available': T['bat'].get('available', True)}

def hwmon_state():
    """GET /api/ui/hwmon (src/server/modernui_hwmon.go): the switch "Fans and temperatures in the system monitor" (off by default),
    whether /dev/uhwmon exists (the kernel module is loaded) and whether the service may open it. The test view remembers it;
    /__hwmon {enabled, present, available} sets it for a test (default: no module, as on most machines)"""
    h = T['hwmon']; present = h.get('present', False)
    return {'enabled': h.get('enabled', False), 'present': present, 'available': present and h.get('available', True)}

def ui_settings():
    """GET /api/ui/settings of the fork: from the installed service when it is a fork build, else read from the classic /settings
    page of an installed upstream build (GET only; a fork build redirects /settings to the modern UI)"""
    try:
        r = json.loads(up('/api/ui/settings'))
        if r.get('status') == 1 and isinstance(r.get('data'), dict):
            return r['data']
    except Exception: pass
    html = up('/settings').decode('utf-8', 'replace')
    val = lambda i: (re.search(r'id="%s"[^>]*?value="([^"]*)"' % i, html, re.S) or [None, ''])[1]
    chk = lambda i: bool(re.search(r'id="%s"\s*checked' % i, html))
    disp = []
    for i in sorted({int(x) for x in re.findall(r'id="displayWidth_(\d+)"', html)}):
        sel = re.search(r'id="displayPosition_%d".*?</select>' % i, html, re.S).group(0)
        disp.append({'index': i, 'name': '', 'width': int(val('displayWidth_%d' % i) or 0), 'height': int(val('displayHeight_%d' % i) or 0),
                     'left': bool(re.search(r'value="1"\s*selected', sel)), 'top': bool(re.search(r'value="2"\s*selected', sel))})
    lang = re.search(r'id="userLanguage".*?</select>', html, re.S).group(0)
    sinks = re.search(r'id="outputDevice".*?</select>', html, re.S)
    data = {
        'scheduler': {'rgbControl': chk('rgbControl'), 'rgbOff': val('rgbOff'), 'rgbOn': val('rgbOn'), 'lcdControl': chk('lcdControl')},
        'displays': disp,
        'audio': {'available': 'id="virtualAudio"' in html, 'enabled': chk('virtualAudio'),
                  'sinkDesc': (re.search(r'value="[^"]*;([^";]*);[^"]*"\s*selected', sinks.group(0)) or [None, ''])[1] if sinks else '',
                  'sinks': [{'index': n, 'serial': int(s or 0), 'name': nm, 'desc': ds} for n, (nm, ds, s) in enumerate(re.findall(r'value="([^";]*);([^";]*);(\d*)"', sinks.group(0)))] if sinks else []},
        'languages': sorted([{'code': c, 'name': n} for c, n in re.findall(r'<option value="([a-z]{2}_[A-Z]{2})"[^>]*>([^<]*)<', lang)], key=lambda x: x['name']),
        # config.json of the installed service (0.9.4 has no appMonitor key yet = off, as the fork's default)
        'appMonitor': bool((lambda: json.load(open('/var/lib/openlinkhub/config.json')).get('appMonitor'))() if os.access('/var/lib/openlinkhub/config.json', os.R_OK) else False),
        'rgbModes': ['circle', 'circleshift', 'colorpulse', 'colorshift', 'colorwarp', 'cpu-temperature', 'flickering', 'gpu-temperature', 'off',
                     'rainbow', 'pastelrainbow', 'rotator', 'spinner', 'static', 'storm', 'watercolor', 'wave'],
    }
    for k, v in (T.get('set') or {}).items():   # what the test view "saved"
        if k.startswith('_'): continue
        if isinstance(v, dict) and isinstance(data.get(k), dict): data[k].update(v)
        else: data[k] = v
    for d in data['displays']:
        r = (T.get('set') or {}).get('_disp', {}).get(d['index'])
        if r: d.update({'width': r.get('displayWidth'), 'height': r.get('displayHeight'), 'left': r.get('displayLeft'), 'top': r.get('displayTop')})
    return data

# EverHub's balanced presets (src/temperatures/fork_presets.go, mirrored in fork_presets.json by TestForkPresetsMirror): always the
# repository's version, also when the installed service is an older build (without them, or with older values)
FORK_PRESETS = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), 'fork_presets.json'), encoding='utf-8'))

def temp_profiles():
    try: data = json.loads(up('/api/temperatures/')).get('data') or {}
    except Exception: data = {}
    for k, v in FORK_PRESETS.items():
        data[k] = {'sensor': v['sensor'], 'zeroRpm': False, 'profiles': copy.deepcopy(v['profiles']), 'points': copy.deepcopy(v['points']),
                   'device': '', 'hwmonDevice': '', 'temperatureInputId': '', 'channelId': 0, 'linear': False, 'gpuIndex': 0,
                   'Hidden': False, 'Internal': True}
    for k, v in T['temp'].items():
        if v is None: data.pop(k, None)
        else: data[k] = copy.deepcopy(v)
    for k, v in data.items():
        v['sensorString'] = SENSOR_NAMES.get(v.get('sensor'), '')
        # upstream 0.9.5: the presets and the AIO protection are Internal (the backend refuses to change / delete them),
        # the installed service is older and does not send the field
        v['Internal'] = k in INTERNAL_PROFILES or bool(v.get('Internal'))
    return data
def new_temp_profile(req, existing):
    """same defaults as temperatures.AddTemperatureProfile"""
    if req.get('static'):
        steps = [(0, 200, 70, 70)]
        pts = {'0': [{'x': 0, 'y': 70}, {'x': 200, 'y': 70}], '1': [{'x': 0, 'y': 70}, {'x': 200, 'y': 70}]}
    else:
        if req.get('sensor') == 2: steps = LIQUID_STEPS
        else: steps = [(s['min'], s['max'], s['fans'], s['pump']) for s in existing['Normal']['profiles']]
        pts = {'0': [{'x': (mn if i == 0 else mx), 'y': pu} for i, (mn, mx, fa, pu) in enumerate(steps)],
               '1': [{'x': (mn if i == 0 else mx), 'y': fa} for i, (mn, mx, fa, pu) in enumerate(steps)]}
    sensor = req.get('sensor') or 0
    return {'sensor': sensor, 'zeroRpm': bool(req.get('zeroRpm')) or sensor == 10, 'linear': False, 'gpuIndex': req.get('gpuIndex') or 0,
            'profiles': [{'id': i + 1, 'min': mn, 'max': mx, 'mode': 0, 'fans': fa, 'pump': pu} for i, (mn, mx, fa, pu) in enumerate(steps)],
            'points': pts, 'device': req.get('deviceId') or req.get('hwmonDeviceId') or req.get('externalExecutable') or '', 'channelId': req.get('channelId') or 0,
            'hwmonDevice': req.get('hwmonDevice') or '', 'temperatureInputId': req.get('temperatureInputId') or '', 'Hidden': False, 'Internal': False}
def temp_sources():
    try: storage = json.loads(up('/api/storageTemp')).get('data') or []
    except Exception: storage = []
    return {'graphProfiles': not T['steps'].get('on'), 'manual': False, 'sensors': {str(k): v for k, v in SENSOR_NAMES.items()},
            'probes': [{'serial': HUB, 'channelId': 13, 'product': 'iCUE LINK System Hub', 'name': 'Temperature Probe', 'label': 'Front'},
                       {'serial': HUB, 'channelId': 0, 'product': 'iCUE LINK System Hub', 'name': 'Temperature Probe', 'label': 'Rear'},   # channel 0: valid since 0.9.5
                       {'serial': 'i2c8', 'channelId': 1, 'product': 'Memory', 'name': 'DIMM 2', 'label': 'DIMM 2'}],
            'hwmon': [{'HwmonName': 'hwmon4', 'SensorName': 'k10temp', 'InputName': 'temp1_input', 'Label': 'Tctl', 'TempC': 48.2, 'Path': '/sys/class/hwmon/hwmon4/temp1_input'}],
            'storage': [{'Key': x.get('Key'), 'Model': x.get('Model'), 'Temperature': x.get('Temperature'), 'TemperatureString': x.get('TemperatureString')} for x in storage],
            'gpus': [{'Index': 0, 'Model': 'GPU 0', 'Temperature': 0, 'TemperatureString': '0.0 °C'}], 'multiGpus': False}
def temp_write(p, method, b):
    """returns a response dict for the fan curve endpoints, or None"""
    import urllib.parse
    if p == '/api/temperatures/update':
        f = urllib.parse.parse_qs(b.decode()); name = (f.get('profile') or [''])[0]; vals = json.loads((f.get('data') or ['{}'])[0])
        cur = temp_profiles().get(name)
        if not cur or cur.get('Internal'): return {'code': 200, 'status': 0, 'message': 'no such profile'}
        for st in cur['profiles']:
            v = vals.get(str(st['id']))
            if v: st['fans'] = v['fans']; st['pump'] = 50 if v['pump'] < 20 else v['pump']
        T['temp'][name] = cur; return {'code': 200, 'status': 1, 'message': '[Test] Profil gespeichert'}
    req = json.loads(b or b'{}'); name = req.get('profile') or ''
    profs = temp_profiles()
    if p == '/api/temperatures/new':
        if len(name) < 3 or not re.match(r'^[a-zA-Z0-9]+$', name): return {'code': 200, 'status': 0, 'message': 'invalid name'}
        if name in profs: return {'code': 200, 'status': 0, 'message': 'Profile already exists'}
        T['temp'][name] = new_temp_profile(req, profs); return {'code': 200, 'status': 1, 'message': '[Test] Profil angelegt'}
    if p == '/api/temperatures/updateGraph':
        if name not in profs or profs[name].get('Internal'): return {'code': 200, 'status': 0, 'message': 'no such profile'}
        cur = profs[name]; cur.setdefault('points', {})[str(req.get('updateType'))] = req.get('points') or []
        T['temp'][name] = cur; return {'code': 200, 'status': 1, 'message': '[Test] Kurve gespeichert'}
    if p == '/api/temperatures/delete':
        if name not in profs or profs[name].get('Internal'): return {'code': 200, 'status': 0, 'message': 'no such profile'}
        T['temp'][name] = None
        for k, v in T['chan'].items():
            if v.get('profile') == name: v['profile'] = 'Normal'
        return {'code': 200, 'status': 1, 'message': '[Test] Profil gelöscht'}
    if p == '/api/ui/temperatures/sensor':
        cur = profs.get(name)
        if not cur or cur.get('Internal') or cur.get('Hidden') or cur.get('linear'): return {'code': 200, 'status': 0, 'message': 'no such profile'}
        sn = req.get('sensor')
        if sn is None or sn > 11 or (sn == 11) or (sn == 3 and not req.get('hwmonDeviceId')) or (sn in (4, 9) and not req.get('deviceId')) or (sn in (4, 9) and (req.get('channelId') or 0) < 0):
            return {'code': 200, 'status': 0, 'message': 'Invalid sensor value'}
        cur.update({'sensor': sn, 'device': req.get('deviceId') if sn in (4, 9) else req.get('hwmonDeviceId') if sn == 3 else req.get('externalExecutable') if sn == 7 else
                    ('/sys/class/hwmon/%s/%s' % (req.get('hwmonDeviceId'), req.get('temperatureInputId')) if sn == 6 else ''),
                    'channelId': req.get('channelId') if sn in (4, 9) else 0, 'gpuIndex': req.get('gpuIndex') or 0,
                    'hwmonDevice': req.get('hwmonDevice') if sn == 6 else '', 'temperatureInputId': req.get('temperatureInputId') if sn == 6 else ''})
        T['temp'][name] = cur; return {'code': 200, 'status': 1, 'message': '[Test] Fühler geändert'}
    return None

_MSG = {}
def msg(key):
    """the English text of a backend message key (database/language/en_US.json), the key itself when unknown"""
    if not _MSG:
        try: _MSG.update(json.load(open(os.path.join(REPO, 'database/language/en_US.json'), encoding='utf-8')).get('values') or {})
        except Exception: _MSG['_'] = ''
    return _MSG.get(key) or key

def uprof_state(serial, base):
    """user profiles of a fake (T['uprof']): names, active one and the settings snapshot of each; started from the base JSON"""
    st = T.setdefault('uprof', {}).get(serial)
    if st is None:
        ups = base.get('userProfiles') or {'default': {'Active': True}}
        st = T['uprof'][serial] = {'names': list(ups), 'active': next((n for n, v in ups.items() if isinstance(v, dict) and v.get('Active')), 'default'), 'snap': {}}
    return st

def uprof_write(p, req):
    """/api/userProfile (PUT save), /change (POST), /delete (DELETE) of a fake device, with the checks of requests.go and the drivers
    (ChangeDeviceProfile: unknown name -> 0; DeleteDeviceProfile: unknown -> 0, active -> 2; SaveUserProfile overwrites a profile of the same name)"""
    fail = lambda k: {'code': 200, 'status': 0, 'message': msg(k)}
    dv, name = req.get('deviceId') or '', req.get('userProfileName') or ''
    if not dv: return fail('txtNonExistingDevice')
    if not re.fullmatch(r'[a-zA-Z0-9]+', name): return fail('txtProfileOnlyLettersNumbers')
    if dv not in FAKES: return fail('txtNonExistingDevice')
    st = uprof_state(dv, FK.FAKES[dv][2])
    cur = T['dev'].setdefault(dv, {})
    if p == '/api/userProfile':
        st['snap'][name] = copy.deepcopy(cur)
        if name not in st['names']: st['names'].append(name)
        return {'code': 200, 'status': 1, 'message': msg('txtUserProfileSaved')}
    if p == '/api/userProfile/change':
        if name not in st['names']: return fail('txtUnableToChangeUserProfile')
        st['snap'][st['active']] = copy.deepcopy(cur)   # the driver saves the profile it leaves
        T['dev'][dv] = copy.deepcopy(st['snap'].get(name, {})); st['active'] = name
        return {'code': 200, 'status': 1, 'message': msg('txtUserProfileChanged')}
    if p == '/api/userProfile/delete':
        if name == 'default': return fail('txtDefaultProfileIsRequired')
        if name not in st['names']: return fail('txtUnableToDeleteProfile')
        if name == st['active']: return fail('txtUnableToDeleteActiveProfile')
        st['names'].remove(name); st['snap'].pop(name, None)
        return {'code': 200, 'status': 1, 'message': msg('txtUserProfileDeleted')}
    return None

def argb_write(req):
    """POST /api/argb of a fake Commander Core / XT: ProcessARGBDevice checks the port (0-6), UpdateARGBDevice (cc.go) the free port (1-6) and the type
    (database/external); the device then is a channel of rgbDevices and the port leaves FreeLedPorts"""
    fail = lambda k: {'code': 200, 'status': 0, 'message': msg(k)}
    dv, port, typ = req.get('deviceId') or '', req.get('portId'), req.get('deviceType')
    if dv not in FAKES: return fail('txtNonExistingDevice')
    if not isinstance(port, int) or port < 0 or port > 6: return fail('txtNonExistingLedPort')
    d = fake_device(dv)
    if port < 1 or 'UpdateARGBDevice' not in FK.FAKES[dv][1]: return fail('txtUnableToChangeExternalHub')
    ext = next((x for x in d.get('ExternalLedDevice') or [] if x.get('Index') == typ), None)
    if ext is None: return fail('txtNonExistingExternalDeviceType')
    if str(port) not in (d.get('FreeLedPorts') or {}) and typ != 0: return fail('txtUnableToChangeExternalHub')
    T.setdefault('argb', {}).setdefault(dv, {})[port] = typ
    FK.FAKES[dv][3][('rgb', port)] = {'LedChannels': ext.get('Total') or 0}   # the hidden LED count of the new channel
    return {'code': 200, 'status': 1, 'message': msg('txtExternalHubChanged')}

def apply_argb(serial, d):
    """the ARGB devices added in the test view: out of FreeLedPorts, into rgbDevices"""
    for port, typ in (T.get('argb') or {}).get(serial, {}).items():
        ext = next((x for x in d.get('ExternalLedDevice') or [] if x.get('Index') == typ), None)
        if typ and ext:
            (d.get('FreeLedPorts') or {}).pop(str(port), None)
            d.setdefault('rgbDevices', {})[str(port)] = FK.led(port, ext['Name'], deviceId=f'Fan-{port}', probeId=0, minTemp=0, maxTemp=60, ExternalLed=False, CellSize=0, description='RGB Device')
        else:
            d.get('rgbDevices', {}).pop(str(port), None); (d.get('FreeLedPorts') or {})[str(port)] = f'RGB Port {port + 1}'

def apply_kprof(serial, p):
    """the colour profiles created / switched in the test view (T['kprof']) laid over a DeviceProfile"""
    kp = (T.get('kprof') or {}).get(serial)
    if kp and isinstance(p, dict) and p.get('Keyboards'):
        p['Profiles'], p['Profile'] = list(kp['profiles']), kp['current']
        for n, kb in kp['kb'].items(): p['Keyboards'][n] = copy.deepcopy(kb)
        for n in [n for n in p['Keyboards'] if n not in kp['profiles']]: del p['Keyboards'][n]

def kbtest_device(serial):
    """the hidden layout fake kbtest-<layout> as the dev server serves it, with what the test view changed"""
    dev = fake_kb(serial.split('kbtest-', 1)[1].strip('/'))
    apply_kprof(serial, dev['device'].get('DeviceProfile'))
    return patch_device(serial, dev)   # colour / assignment changes are laid over the current profile

def kprof_write(p, req):
    """/api/keyboard/profile/new (PUT), /change, /save (POST), /delete (DELETE) of a fake keyboard, checked like requests.go and the drivers
    (SaveDeviceProfile new: existing name -> 2, copies the current keyboard; UpdateKeyboardProfile: unknown -> 2; DeleteKeyboardProfile:
    "default" -> 3, unknown -> 2, afterwards "default" is the current profile; save without new keeps the current profile)"""
    fail = lambda k: {'code': 200, 'status': 0, 'message': msg(k)}
    dv, name = req.get('deviceId') or '', req.get('keyboardProfileName') or ''
    kbt = dv.startswith('kbtest-') and dv[7:] in KBMAP
    if not dv or (dv not in FAKES and not kbt): return fail('txtNonExistingDevice')
    if not re.fullmatch(r'[a-zA-Z0-9-]+', dv) or not re.fullmatch(r'[a-zA-Z0-9]+', name): return fail('txtProfileOnlyLettersNumbers')
    base = (fake_kb(dv[7:])['device'] if kbt else FK.FAKES[dv][2]).get('DeviceProfile') or {}
    st = T.setdefault('kprof', {}).setdefault(dv, {'profiles': list(base.get('Profiles') or ['default']), 'current': base.get('Profile') or 'default', 'kb': {}})
    if p == '/api/keyboard/profile/save':
        if req.get('new'):
            if name in st['profiles']: return fail('txtUnableToSaveKeyboardProfile')
            st['profiles'].append(name)
            cur = (kbtest_device(dv)['device'] if kbt else fake_device(dv))['DeviceProfile']
            st['kb'][name] = copy.deepcopy(cur['Keyboards'][cur['Profile']])
        return {'code': 200, 'status': 1, 'message': msg('txtKeyboardProfileSaved')}
    if p == '/api/keyboard/profile/new':
        return kprof_write('/api/keyboard/profile/save', {**req, 'new': True})
    if p == '/api/keyboard/profile/change':
        if name not in st['profiles']: return fail('txtUnableToChangeKeyboardProfile')
        st['current'] = name
        return {'code': 200, 'status': 1, 'message': msg('txtKeyboardProfileChanged')}
    if p == '/api/keyboard/profile/delete':
        if name == 'default': return fail('txtDefaultProfileNoDelete')
        if name not in st['profiles']: return fail('txtUnableKeyboardProfile')
        st['profiles'].remove(name); st['kb'].pop(name, None); st['current'] = 'default'
        return {'code': 200, 'status': 1, 'message': msg('txtKeyboardProfileDeleted')}
    return None

wlock = threading.RLock()
EMULATED = set()   # write paths whose request changed the remembered state at least once (fingerprint)

def fingerprint():
    """what the test view remembers (to tell an emulated write from an unemulated one)"""
    return repr([T, layout, ch_override, fx_override])

class H(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *a): pass
    def send_json(self, obj, code=200):
        b = json.dumps(obj).encode(); self.send_response(code)
        self.send_header('Content-Type', 'application/json'); self.send_header('Content-Length', str(len(b))); self.end_headers(); self.wfile.write(b)
    def body(self):
        n = int(self.headers.get('Content-Length') or 0); return self.rfile.read(n) if n else b''
    def do_GET(self):
        p = self.path.split('?')[0]
        if p in ('/', '/ui', '/ui/'): p = '/static/ui/index.html'
        if p == '/ui/xeneon-preview':   # the kiosk page of a fake XENEON EDGE, rendered by the LCD harness (server/xeneon.go)
            query = urllib.parse.parse_qs(urllib.parse.urlsplit(self.path).query)
            serial = query.get('deviceId', [''])[0]
            if serial in FAKES and FK.FAKES[serial][2].get('Template') == 'xeneonedge.html':
                areas = (fake_device(serial).get('DeviceProfile') or {}).get('WidgetAreas') or {}
                return harness(self, 'POST', json.dumps({'serial': serial, 'areas': areas}).encode(), '/__xeneon/preview')
            self.send_error(404)
            return
        if p == '/__fakes':   # tests (pw/actall.py): the serials that are placeholders (never a real device); the kbtest-* layout fakes included
            return self.send_json({'status': 1, 'serials': sorted(FAKES) + ['kbtest-' + n for n in KBMAP]})
        if p == '/api/ui/lcd/devices' and LSH:   # the fake hub's XD5 LCD modules (the harness has no LCD hardware)
            return self.send_json({'code': 200, 'status': 1, 'data': [{'serial': s, 'product': LSH.LCD_PRODUCT, 'aio': False} for s in LSH.LCD_SERIALS]})
        if p.startswith('/api/ui/lcd/'): return harness(self, 'GET')
        if FAKES_ON and p == '/api/ui/capture/video':   # fake capture card: capture formats and image controls of the video device (capturefake.py)
            return self.send_json(CPF.video(urllib.parse.parse_qs(urllib.parse.urlparse(self.path).query).get('deviceId', [''])[0]))
        if p.rstrip('/') == '/api/devices':
            data = json.loads(up('/api/devices/'))
            for serial, (prod, _) in FAKES.items(): data['devices'][serial] = {'Serial': serial, 'Product': prod, 'Hidden': False, 'GetDevice': {'product': prod}}  # only checked for presence
            if SHOWCASE: data['devices'] = {k: v for k, v in data['devices'].items() if k in SHOWCASE}
            return self.send_json(data)
        if p.rstrip('/') == '/api/devices/cluster': return self.send_json({'code': 200, 'device': fake_cluster(PORT)})
        if p.startswith('/api/devices/') and p.split('/')[3] in FAKES: return self.send_json({'code': 200, 'status': 1, 'device': fake_device(p.split('/')[3])})
        if p.startswith('/api/devices/probes/') and p.rsplit('/', 1)[1] in FAKES:
            return self.send_json({'code': 200, 'status': 1, 'data': FK.FAKES[p.rsplit('/', 1)[1]][2].get('TemperatureProbes') or []})
        if p.startswith('/api/keyboard/getFlashTap/') and is_fake_kb(p.rsplit('/', 1)[1]):
            return self.send_json({'code': 200, 'status': 1, 'data': fake_device(p.rsplit('/', 1)[1])['DeviceProfile'].get('FlashTap')})
        if p.startswith('/api/keyboard/dial/getColors/') and is_fake_kb(p.rstrip('/').rsplit('/', 1)[1]):
            data = json.loads(up('/api/keyboard/dial/getColors/' + K100)); dd = (T.get('dial') or {}).get(p.rstrip('/').rsplit('/', 1)[1], {})
            for o in data.get('data') or []:
                if str(o.get('Id')) in dd: o['Color'] = {**(o.get('Color') or {}), **dd[str(o['Id'])]}
            return self.send_json(data)
        if p.startswith('/api/keyboard/') and is_fake_kb(p.rstrip('/').rsplit('/', 1)[1]):
            # assignment types / modifiers, performance options, dial colours: the K100's answers stand in
            return self._fwd('GET', None, self.path.replace(p.rstrip('/').rsplit('/', 1)[1], K100))
        if p.startswith('/api/color/override/') and p.rsplit('/', 1)[1] in FAKES:
            serial = p.rsplit('/', 1)[1]
            return self.send_json({'code': 200, 'status': 1, 'data': (fake_device(serial).get('DeviceProfile') or {}).get('CommanderDuoOverride') or {}})
        if p.startswith('/api/color/') and p.count('/') == 3 and p.split('/')[3] in FAKES and not is_fake_kb(p.split('/')[3]):
            serial = p.split('/')[3]
            hub = json.loads(up('/api/color/' + HUB))['data']['profiles']
            data = FK.rgb_profiles(serial, copy.deepcopy(hub))
            for (sr, prof), v in T['prof'].items():
                if sr == serial and prof in data['profiles']: data['profiles'][prof].update(v)
            return self.send_json({'code': 200, 'status': 1, 'data': data})
        if p == '/api/dashboard/devices/get' and T['dash'] is not None: return self.send_json({'code': 200, 'status': 1, 'devices': T['dash']})
        if p.startswith('/api/devices/kbtest-'): return self.send_json(kbtest_device('kbtest-' + p.split('kbtest-', 1)[1].strip('/')))
        if p.startswith('/api/devices/') and p.count('/') == 3 and p.split('/')[3] and not p.startswith('/api/devices/probes') and p.split('/')[3] != 'mouse':   # /api/devices/mouse: the backend's list of mouse buttons (key assignment values), no device
            serial = p.split('/')[3]
            try: dev = json.loads(up(self.path))
            except Exception as e: return self.send_json({'code': 500, 'status': 0, 'message': str(e)})
            if serial in fx_override: dev['device'].setdefault('DeviceProfile', {})['RGBProfile'] = fx_override[serial]
            for k, c in (dev['device'].get('devices') or {}).items():
                if isinstance(c, dict) and (serial, str(c.get('channelId', k))) in ch_override: c['rgb'] = ch_override[(serial, str(c.get('channelId', k)))]
            return self.send_json(patch_device(serial, dev))
        if p.startswith('/api/color/') and p.count('/') == 3 and p.split('/')[3] not in ('', 'zone', 'profile', 'override'):
            serial = p.split('/')[3]
            try: data = json.loads(up('/api/color/' + K100 if is_fake_kb(serial) else self.path))
            except Exception as e: return self.send_json({'code': 500, 'status': 0, 'message': str(e)})
            profs = (data.get('data') or {}).get('profiles') or {}
            for (sr, prof), v in T['prof'].items():
                if sr == serial and prof in profs: profs[prof].update(v)
            return self.send_json(data)
        if p.startswith('/api/keyboard/getPerformance/'):
            serial = p.rsplit('/', 1)[1]; data = json.loads(up(self.path))
            for o in data.get('data') or []:
                if o.get('internal') in T['perf'].get(serial, {}): o['value'] = T['perf'][serial][o['internal']]
            return self.send_json(data)
        if p == '/api/ui/devices':
            # the K100 layouts carry the K100's template, so the keyboard page uses the K100 drawing for them as for the real one
            data = ui_devices() + [{'serial': 'kbtest-' + n, 'product': n, 'hidden': True, 'template': 'k100.html' if n == 'k100' or n.startswith('k100-') else '',
                                    'category': 'keyboard', 'methods': [], 'flags': {}, 'channels': []} for n in KBMAP]
            if SHOWCASE: data = sorted((e for e in data if e['serial'] in SHOWCASE), key=lambda e: SHOWCASE.index(e['serial']))
            return self.send_json({'code': 200, 'status': 1, 'data': data})
        if p == '/api/ui/layout': return self.send_json({'code': 200, 'status': 1, 'data': layout})
        if p == '/api/ui/temperatures/sources': return self.send_json({'code': 200, 'status': 1, 'data': temp_sources()})
        if p == '/api/dashboard' and T['set'].get('_dash'):
            data = json.loads(up('/api/dashboard')); data['dashboard'].update(T['set']['_dash']); return self.send_json(data)
        if p == '/api/getSupportedDevices' and T['set'].get('_sup'):
            data = json.loads(up('/api/getSupportedDevices'))
            for d in data.get('data') or []: d['Enabled'] = T['set']['_sup'].get(str(d['ProductId']), d['Enabled'])
            return self.send_json(data)
        if p == '/api/application/applications': return self.send_json({'code': 200, 'status': 1, 'data': app_catalog()})
        if p in ('/api/application/profiles', '/api/application/manualProfiles'):
            ap = T.get('apps') or {}
            return self.send_json({'code': 200, 'status': 1, 'data': {k: v for k, v in ap.items() if p.endswith('profiles') or v.get('manual')}})
        if p.rstrip('/') == '/api/macro': return self.send_json({'code': 200, 'status': 1, 'data': {str(k): {**v, 'actions': {str(i): a for i, a in v['actions'].items()}} for k, v in macros().items()}})
        if re.fullmatch(r'/api/macro/\d+', p):
            m = macros().get(int(p.rsplit('/', 1)[1]))
            return self.send_json({'code': 200, 'status': 1, 'data': {**m, 'actions': {str(i): a for i, a in m['actions'].items()}}} if m else {'code': 0, 'status': 0, 'message': 'no such macro'})
        if p == '/api/ui/autostart': return self.send_json({'code': 200, 'status': 1, 'data': autostart_state()})   # the fork's flag file + start helper; never the real service's
        if p == '/api/ui/battery': return self.send_json({'code': 200, 'status': 1, 'data': battery_state()})   # the fork's setting; never the real service's
        if p == '/api/ui/hwmon': return self.send_json({'code': 200, 'status': 1, 'data': hwmon_state()})   # the fork's setting; never the real service's
        if p == '/api/ui/speeds':   # what the driver sent (src/cooling): the real service's for its devices (an older build has none), nothing for fakes
            try:
                r = json.loads(up(self.path))
                if r.get('status') == 1 and isinstance((r.get('data') or {}).get('channels'), dict): return self.send_json(r)
            except Exception: pass
            return self.send_json({'code': 200, 'status': 1, 'data': {'now': int(time.time() * 1000), 'channels': {}}})
        if p == '/api/ui/settings':
            try: return self.send_json({'code': 200, 'status': 1, 'data': ui_settings()})
            except Exception as e: return self.send_json({'code': 500, 'status': 0, 'message': str(e)})
        if p.rstrip('/') == '/api/temperatures': return self.send_json({'code': 200, 'status': 0, 'data': temp_profiles()})
        if p.startswith('/api/temperatures/graph/'):
            v = temp_profiles().get(p.rsplit('/', 1)[1])
            if not v: return self.send_json({'code': 200, 'status': 0, 'message': 'no such profile'})
            return self.send_json({'code': 200, 'status': 1, 'data': {'0': {'sensor': v['sensor'], 'points': v['points'].get('0')}, '1': {'sensor': v['sensor'], 'points': v['points'].get('1')}}})
        if p.startswith('/api/temperatures/') and p.count('/') == 3 and p.split('/')[3] not in ('sensors', ''):
            v = temp_profiles().get(p.split('/')[3])
            return self.send_json({'code': 200, 'status': 1, 'data': v} if v else {'code': 200, 'status': 0, 'message': 'no such profile'})
        if p == '/api/systemInfo':   # the shape of the backend (version.BuildInfo, version.Product)
            return self.send_json({'code': 200, 'status': 1, 'data': {'system': {'CPU': {'Model': 'CPU'}, 'GPU': {}},
                'build': {'revision': '1a2b3c4', 'time': '2026-11-28T12:00:00Z', 'modified': False, 'buildVersion': '0.1.0'},
                'product': {'name': 'EverHub', 'version': '0.1.0', 'upstream': '0.9.6', 'revision': '1a2b3c4d', 'modified': False}}})
        if p.startswith('/api/'):
            try: data = up(self.path)
            except Exception as e: return self.send_json({'code': 500, 'status': 0, 'message': str(e)})
            self.send_response(200); self.send_header('Content-Type', 'application/json'); self.end_headers(); self.wfile.write(data); return
        if p.startswith('/static/'):
            f = os.path.join(REPO, p.lstrip('/'))
            if os.path.isfile(f):
                self.send_response(200)
                ct = {'.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.html': 'text/html', '.woff2': 'font/woff2', '.png': 'image/png', '.svg': 'image/svg+xml', '.ico': 'image/x-icon'}.get(os.path.splitext(f)[1], 'application/octet-stream')
                # dev server: never let the browser reuse an older file (old and new CSS/JS mixed after a change)
                self.send_header('Content-Type', ct); self.send_header('Cache-Control', 'no-store'); self.end_headers(); self.wfile.write(open(f, 'rb').read()); return
        self.send_response(404); self.end_headers()
    def write(self, method):
        # one write at a time: the handlers change T / layout / overrides and fingerprint() walks all of them (a dict changed by another thread
        # while repr() walks it raises, and the browser got an empty response)
        with wlock: return self._write(method)
    def _write(self, method):
        b = self.body(); p = self.path.split('?')[0]
        fp0 = fingerprint()
        if p == '/__reset':   # tests: forget everything the test view remembered
            for k in T: T[k] = None if k == 'dash' else ([] if k == 'kb' else {})
            layout.clear(); ch_override.clear(); fx_override.clear()
            if FAKES_ON: SBF.reset(); CPF.reset()
            return self.send_json({'status': 1})
        if p == '/auth/logout':   # the sign-out of the optional authentication (src/auth): 204 and the session is gone
            with lock: writes.append(f'{method} {p}')
            self.send_response(204); self.end_headers(); return
        if p.startswith('/api/ui/lcd/') or p in ('/api/lcd/upload', '/api/lcd/modes'): return harness(self, method, b)
        if FAKES_ON and p == '/api/ui/omega/live' and json.loads(b or b'{}').get('deviceId') == OMF.SERIAL:
            # the real button states (S1/S2, P1-P4, G1-G5 as themselves) only come from the OMEGA driver of the fork;
            # when `singletest.sh omegaui` runs it (port 27020), ask it – the fake shows them, nothing else is written
            return self.send_json(omega_live_from_fork(json.loads(b or b'{}').get('analog')))
        if FAKES_ON and (p.startswith('/api/ui/omega/') or p == '/api/brightness/gradual'):   # fake SCUF OMEGA: applied in memory (omegafake.py)
            r = OMF.write(p, json.loads(b or b'{}'))
            if r is not None:
                with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
                return self.send_json(r)
        if FAKES_ON and p.startswith('/api/ui/sabre/'):   # fake SABRE v3 PRO: settings and assignments applied in memory (sabrefake.py)
            try: sreq = json.loads(b or b'{}')
            except Exception: return self.send_json({'code': 200, 'status': 0, 'message': 'Unable to validate request'})
            r = SBF.write(p, sreq, T['dev'].setdefault(SBF.SERIAL, {}))
            if r is not None:
                with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
                return self.send_json(r)
        if FAKES_ON and p.startswith('/api/ui/capture/'):   # fake capture card: reads, settings, modes, lighting and image controls applied in memory (capturefake.py)
            try: creq = json.loads(b or b'{}')
            except Exception: return self.send_json({'code': 200, 'status': 0, 'message': 'Unable to validate request'})
            r = CPF.write(p, creq)
            if r is not None:
                with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
                return self.send_json(r)
        if LSH and p in ('/api/hub/linkAdapter', '/api/color/linkAdapter', '/api/color/linkAdapter/bulk', '/api/lcd/device', '/api/speed'):   # fake LINK hub: adapter / LCD device / VRM (lshfake.py)
            try: lreq = json.loads(b or b'{}')
            except Exception: lreq = {}
            r = LSH.write(p, lreq, T, fake_device, REPO)
            if r is not None:
                with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
                print(f'[fake lsh] {method} {p} {b.decode(errors="replace")[:200]}', flush=True)
                return self.send_json(r)
        # like the backend (requests.go): a write with channelIds calls the driver's *Bulk method; a driver without
        # it refuses (found on the hardware: the memory driver has no UpdateRgbProfileBulk)
        if p in ('/api/color', '/api/speed'):
            try:
                req0 = json.loads(b or b'{}')
                if req0.get('channelIds'):
                    need = 'UpdateRgbProfileBulk' if p == '/api/color' else 'UpdateSpeedProfileBulk'
                    dmeth = next((d.get('methods') or [] for d in ui_devices() if d.get('serial') == req0.get('deviceId')), None)
                    if dmeth is not None and dmeth and need not in dmeth:
                        print(f'[refused] {p}: driver of {req0.get("deviceId")} has no {need}', flush=True)
                        return self.send_json({'code': 200, 'status': 0, 'message': f'[Test] wie das Backend abgelehnt: Treiber hat kein {need}'})
            except Exception: pass
        if p == '/api/devices/getHardwareLights' and json.loads(b or b'{}').get('deviceId') in FAKES:
            dv = json.loads(b)['deviceId']
            return self.send_json({'code': 200, 'status': 1, 'data': (fake_device(dv).get('DeviceProfile') or {}).get('HardwareLights') or {}})
        if p == '/api/controller/getGraph' and json.loads(b or b'{}').get('deviceId') in FAKES:
            dv = json.loads(b)['deviceId']; n = len((fake_device(dv).get('DeviceProfile') or {}).get('AnalogData') or {})
            data = {str(k): T['graph'].get((dv, k)) or [{'x': i * 20, 'y': i * 20} for i in range(6)] for k in range(n)}
            return self.send_json({'code': 200, 'status': 1, 'data': data})
        if p in ('/api/color/getLedData', '/api/color/getOverride', '/api/color/getTimewarp', '/api/devices/channel'):
            req = json.loads(b or b'{}'); key = sub_ck(req)
            if req.get('deviceId') in FAKES:
                n = LSH.led_count(fake_device(LSH.SERIAL), req.get('channelId') or 0, req.get('subDeviceId') or 0) if LSH and req['deviceId'] == LSH.SERIAL else FK.led_count(req['deviceId'], req.get('channelId') or 0)
                data = {'getLedData': {'code': 200, 'status': 1, 'data': {str(i): {'red': 79, 'green': 102, 'blue': 232} for i in range(n)}},
                        '/api/color/getOverride': {'code': 200, 'status': 1, 'data': {'Enabled': False, 'RGBStartColor': FK.COL(0, 255, 255), 'RGBMiddleColor': FK.COL(255, 255, 0), 'RGBEndColor': FK.COL(255, 0, 0), 'RgbModeSpeed': 3}},
                        '/api/color/getTimewarp': {'code': 200, 'status': 0, 'message': 'Timewarp is not supported'},
                        '/api/devices/channel': {'code': 200, 'status': 1, 'data': {'probeId': 0, 'minTemp': 0, 'maxTemp': 60}}}[p if p != '/api/color/getLedData' else 'getLedData']
            else:
                try: data = json.loads(up(self.path, 'POST', b))
                except Exception as e: return self.send_json({'code': 500, 'status': 0, 'message': str(e)})
            if p == '/api/color/getLedData' and key in T['led']: data['data'] = T['led'][key]
            if p == '/api/color/getOverride' and key in T['ov']:
                o = T['ov'][key]; data['data'].update({'Enabled': o['enabled'], 'RGBStartColor': col(o['startColor']), 'RGBMiddleColor': col(o['middleColor']), 'RGBEndColor': col(o['endColor']), 'RgbModeSpeed': o['speed']})
            if p == '/api/color/getTimewarp' and key in T['tw']:
                o = T['tw'][key]; data['data'].update({'Enabled': o['enabled'], 'Color': col(o['startColor']), 'Direction': o['direction'], 'Speed': o['speed']})
            if p == '/api/devices/channel' and key in T['probe']:
                o = T['probe'][key]; data['data'].update({'probeId': o['probeChannelId'], 'minTemp': o['rgbMinTemp'], 'maxTemp': o['rgbMaxTemp']})
            return self.send_json(data)
        if p in ('/api/keyboard/getKey/', '/api/keyboard/getKeys/') and is_fake_kb(json.loads(b or b'{}').get('deviceId')):
            req = json.loads(b); d = fake_device(req['deviceId'])
            if p.endswith('getKeys/'): return self.send_json({'code': 200, 'status': 1, 'data': KBF.flash_keys(d)})
            kb = d['DeviceProfile']['Keyboards'][d['DeviceProfile']['Profile']]
            key = next((k for r in kb['row'].values() for kid, k in r['keys'].items() if str(kid) == str(req.get('keyId'))), None)
            return self.send_json({'code': 200, 'status': 1 if key else 0, 'data': key})
        if p in ('/api/keyboard/getKey/', '/api/keyboard/getKeys/'):  # read-only on the backend
            try: return self.wfile.write(b'') if False else self._fwd(method, b)
            except Exception as e: return self.send_json({'code': 500, 'status': 0, 'message': str(e)})
        if p == '/__macro_gap':   # tests: a step missing in the middle, like a macro saved before 0.9.5 closed gaps on delete
            req = json.loads(b or b'{}'); m = macros().get(req.get('macroId'))
            if m: m['actions'].pop(req.get('macroIndex'), None)
            return self.send_json({'status': 1 if m else 0})
        if p == '/__steps':   # tests: pretend graphProfiles is off (step profiles)
            T['steps']['on'] = json.loads(b or b'{}').get('on', True); return self.send_json({'status': 1})
        if p in ('/api/temperatures/new', '/api/temperatures/update', '/api/temperatures/updateGraph', '/api/temperatures/delete', '/api/ui/temperatures/sensor'):
            r = temp_write(p, method, b)
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json(r)
        if p == '/__autostart':   # tests: the state of the start helper / of the switch the next GET answers
            T['auto'].update({k: v for k, v in json.loads(b or b'{}').items() if k in ('helper', 'enabled')}); return self.send_json({'status': 1})
        if p == '/api/ui/autostart':
            req = json.loads(b or b'{}')
            if not isinstance(req.get('enabled'), bool): return self.send_json({'code': 200, 'status': 0, 'message': 'Unable to validate request'})
            T['auto']['enabled'] = req['enabled']
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json({'code': 200, 'status': 1, 'data': autostart_state()})
        if p == '/__battery':   # tests: what the next GET /api/ui/battery answers
            T['bat'].update({k: v for k, v in json.loads(b or b'{}').items() if k in ('enabled', 'available')}); return self.send_json({'status': 1})
        if p == '/api/ui/battery':
            req = json.loads(b or b'{}')
            if not isinstance(req.get('enabled'), bool): return self.send_json({'code': 200, 'status': 0, 'message': 'Unable to validate request'})
            T['bat']['enabled'] = req['enabled']
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json({'code': 200, 'status': 1, 'data': battery_state()})
        if p == '/__hwmon':   # tests: what the next GET /api/ui/hwmon answers
            T['hwmon'].update({k: v for k, v in json.loads(b or b'{}').items() if k in ('enabled', 'present', 'available')}); return self.send_json({'status': 1})
        if p == '/api/ui/hwmon':
            req = json.loads(b or b'{}')
            if not isinstance(req.get('enabled'), bool): return self.send_json({'code': 200, 'status': 0, 'message': 'Unable to validate request'})
            T['hwmon']['enabled'] = req['enabled']
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json({'code': 200, 'status': 1, 'data': hwmon_state()})
        if p == '/api/ui/layout/update':
            req = json.loads(b or b'{}'); layout[req['key']] = req.get('value'); return self.send_json({'code': 200, 'status': 1})
        try: req = json.loads(b or b'{}')
        except Exception: req = {}
        if p in ('/api/color/global', '/api/color/all'):
            # "effect / colour for all devices" (settings): the backend loops over every device. The test view has the real devices (never written) and
            # many fakes that other tests are using at the same time, so nothing is changed: answered like a remembered write
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json({'code': 200, 'status': 1, 'message': f'[Test] nicht gesendet: {p}'})
        if FAKES_ON and p == '/api/argb' and req.get('deviceId') in FAKES:
            r = argb_write(req)
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json(r)
        if FAKES_ON and p == '/api/keyboard/profile/save' and req.get('deviceId') in FAKES and not is_fake_kb(req.get('deviceId')) and not req.get('new'):
            # accessories (MM700 ...) keep their lights in the device profile: "save" has nothing more to remember
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json({'code': 200, 'status': 1, 'message': msg('txtKeyboardProfileSaved')})
        if FAKES_ON and p in ('/api/keyboard/profile/new', '/api/keyboard/profile/change', '/api/keyboard/profile/save', '/api/keyboard/profile/delete') and (is_fake_kb(req.get('deviceId')) or str(req.get('deviceId')).startswith('kbtest-')):
            r = kprof_write(p, req)
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json(r)
        if FAKES_ON and p in ('/api/userProfile', '/api/userProfile/change', '/api/userProfile/delete') and req.get('deviceId') in FAKES:
            r = uprof_write(p, req)
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json(r)
        dv = req.get('deviceId'); ck = (dv, str(req.get('channelId')))
        if p == '/api/color/change':
            v = {'speed': req.get('speed'), 'start': col(req.get('startColor')), 'middle': col(req.get('middleColor')), 'end': col(req.get('endColor')),
                 'rgbDirection': req.get('rgbDirection', 0), 'alternateColors': req.get('alternateColors', False), 'brightness': 1}
            if req.get('colorZones') is not None: v['gradients'] = req['colorZones']
            if 'rgbMinTemp' in req: v['minTemp'] = req['rgbMinTemp']; v['maxTemp'] = req['rgbMaxTemp']
            T['prof'][(dv, req.get('profile'))] = v
        elif p in ('/api/lcd', '/api/lcd/image', '/api/lcd/rotation', '/api/lcd/brightness'):
            k = {'/api/lcd': 'mode', '/api/lcd/image': 'image', '/api/lcd/rotation': 'rotation', '/api/lcd/brightness': 'brightness'}[p]
            T['lcd'].setdefault((dv, int(req.get('channelId') or 0)), {})[k] = req.get(k)
        elif p == '/api/color/setLedData': T['led'][sub_ck(req)] = req.get('colorZones')
        elif p == '/api/keyboard/color': T['kb'].append(req)
        elif p == '/api/color/setOverride': T['ov'][sub_ck(req)] = req
        elif p == '/api/color/setTimewarp': T['tw'][ck] = req
        elif p == '/api/color/setTemperatureProbe': T['probe'][ck] = req
        elif p == '/api/speed':
            for c in (req.get('channelIds') or [req.get('channelId')]): T['chan'].setdefault((dv, str(c)), {})['profile'] = req.get('profile')
        elif p == '/api/label': T['chan'].setdefault(ck, {})['rgbLabel' if req.get('deviceType') == 1 else 'label'] = req.get('label')
        elif p in ('/api/hub/type', '/api/hub/amount', '/api/hub/customLedCount'):
            field = {'/api/hub/type': ('ExternalHubDeviceType', 'deviceType'), '/api/hub/amount': ('ExternalHubDeviceAmount', 'deviceAmount'), '/api/hub/customLedCount': ('CustomLedCount', 'customLedCount')}[p]
            cur = (fake_device(dv) if dv in FAKES else json.loads(up('/api/devices/' + dv)).get('device') or {}).get('DeviceProfile') or {}
            if 'ExternalHubs' in cur:
                hubs = copy.deepcopy(cur['ExternalHubs']); hubs.setdefault(str(req.get('portId') or 0), {'PortId': req.get('portId') or 0})[field[0]] = req.get(field[1])
                T['dev'].setdefault(dv, {})['ExternalHubs'] = hubs
            else: T['dev'].setdefault(dv, {})[field[0]] = req.get(field[1])
        elif p == '/api/color/hardware': T['dev'].setdefault(dv, {})['HardwareMode'] = req.get('hardwareLight')
        elif p == '/api/devices/setHardwareLight': T['dev'].setdefault(dv, {})['HardwareLight'] = req.get('hardwareLight')
        elif p == '/api/devices/setHardwareLights':
            cur = copy.deepcopy(((fake_device(dv) if dv in FAKES else {}).get('DeviceProfile') or {}).get('HardwareLights') or {})
            h = cur.setdefault(str(req.get('keyId')), {})
            h.update({'speed': req.get('speed'), 'direction': req.get('direction'), 'alternate': req.get('alternateColors'),
                      'startColor': {**(h.get('startColor') or {}), **(req.get('startColor') or {})}, 'endColor': {**(h.get('endColor') or {}), **(req.get('endColor') or {})}})
            T['dev'].setdefault(dv, {})['HardwareLights'] = cur
        elif p == '/api/operatingMode': T['chan'].setdefault(ck, {})['headerMode'] = req.get('operatingMode')
        elif p == '/api/psu/speed': T['dev'].setdefault(dv, {})['FanMode'] = req.get('fanMode')
        elif p == '/api/temperatures/setLiquidTemperatureSource': T['dev'].setdefault(dv, {})['UseGpuTemperature'] = req.get('mode') == 1
        elif p == '/api/color/override/update':
            cur = copy.deepcopy(((fake_device(dv) if dv in FAKES else {}).get('DeviceProfile') or {}).get('CommanderDuoOverride') or {})
            cur[str(req.get('channelId'))] = {'Enabled': bool(req.get('enabled')), 'LedChannels': req.get('ledChannels')}
            T['dev'].setdefault(dv, {})['CommanderDuoOverride'] = cur
        elif p == '/api/brightness/gradual': T['dev'].setdefault(dv, {})['BrightnessSlider'] = req.get('brightness')
        elif p == '/api/brightness': T['dev'].setdefault(dv, {})['Brightness'] = req.get('brightness')
        elif p == '/api/keyboard/dial': T['dev'].setdefault(dv, {})['ControlDial'] = req.get('keyboardControlDial')
        elif p == '/api/keyboard/pollingRate': T['dev'].setdefault(dv, {})['PollingRate'] = req.get('pollingRate')
        elif p == '/api/keyboard/debounceTime': T['dev'].setdefault(dv, {})['DebounceTime'] = req.get('debounceTime')
        elif p == '/api/keyboard/setPerformance': T['perf'][dv] = {k: v for k, v in req.items() if k != 'deviceId'}
        elif p in ('/api/dashboard/devices/add', '/api/dashboard/devices/delete'):
            if T['dash'] is None: T['dash'] = json.loads(up('/api/dashboard/devices/get')).get('devices') or []
            if p.endswith('add') and dv and dv not in T['dash']: T['dash'].append(dv)
            if p.endswith('delete') and dv in T['dash']: T['dash'].remove(dv)
        elif p.startswith('/api/mouse/') and dv in FAKES:
            cur = fake_device(dv); prof = cur.get('DeviceProfile') or {}; mem = T['dev'].setdefault(dv, {})
            simple = {'pollingRate': 'PollingRate', 'sleepMode': 'SleepMode', 'liftHeight': 'LiftHeight', 'angleSnapping': 'AngleSnapping', 'buttonOptimization': 'ButtonOptimization',
                      'leftHandMode': 'LeftHandMode', 'rippleControl': 'RippleControl', 'motionSync': 'MotionSync', 'surfaceSelection': 'SurfaceSelection'}
            pcol = lambda c, old: {**(old or {}), **c, 'Hex': '#%02x%02x%02x' % (c['red'], c['green'], c['blue'])}
            for k, v in simple.items():
                if k in req: mem[v] = req[k]
            if p == '/api/mouse/activeDpi':
                mem['Profile'] = int(req.get('stage', 0))
            if p == '/api/mouse/dpi':
                pr = copy.deepcopy(prof.get('Profiles') or {})
                for k, v in (req.get('stages') or {}).items():
                    if k in pr: pr[k]['Value'] = v
                mem['Profiles'] = pr
            if p == '/api/mouse/dpiColors':
                pr = copy.deepcopy(prof.get('Profiles') or {})
                for k, c in (req.get('colorZones') or {}).items():
                    if k in pr: pr[k]['Color'] = pcol(c, pr[k].get('Color'))
                mem['Profiles'] = pr
            if p == '/api/mouse/zoneColors':
                zc = copy.deepcopy(prof.get('ZoneColors') or {})
                for k, c in (req.get('colorZones') or {}).items():
                    if k in zc: zc[k]['Color'] = pcol(c, zc[k].get('Color'))
                mem['ZoneColors'] = zc
                if req.get('colorDpi'): mem['DPIColor'] = pcol(req['colorDpi'], prof.get('DPIColor'))
                if req.get('colorSniper'): mem['SniperColor'] = pcol(req['colorSniper'], prof.get('SniperColor'))
            if p == '/api/mouse/gestures':
                mem['MultiGesture'] = req.get('multiGestures')
                tl = copy.deepcopy(prof.get('Tilts') or {})
                for k, v in (req.get('zoneTilts') or {}).items():
                    if k in tl: tl[k]['Value'] = v
                mem['Tilts'] = tl
            if p == '/api/mouse/updateKeyAssignment':
                ka = {'default': req.get('enabled'), 'actionHold': req.get('pressAndHold'), 'actionType': req.get('keyAssignmentType'), 'onRelease': req.get('onRelease')}
                if 'keyAssignmentValueString' in req: ka['deviceId'] = req['keyAssignmentValueString']
                else: ka['actionCommand'] = req.get('keyAssignmentValue')
                T['mka'][(dv, req.get('keyIndex'))] = ka
        elif (p.startswith('/api/headset/') or p.startswith('/api/controller/') or p == '/api/misc/color') and dv in FAKES:
            cur = fake_device(dv); prof = cur.get('DeviceProfile') or {}; mem = T['dev'].setdefault(dv, {})
            pcol = lambda c, old: {**(old or {}), **c, 'Hex': '#%02x%02x%02x' % (c['red'], c['green'], c['blue'])}
            simple = {'sleepMode': 'SleepMode', 'muteIndicator': 'DisableMicIndicator', 'sideTone': 'SideTone', 'sideToneValue': 'SideToneValue', 'noiseCancellation': 'NoiseCancellation'}
            for k, v in simple.items():
                if k in req: mem[v] = req[k]
            if p.endswith('/zoneColors'):
                zc = copy.deepcopy(prof.get('ZoneColors') or {})
                for k, c in (req.get('colorZones') or {}).items():
                    if k in zc: zc[k]['Color'] = pcol(c, zc[k].get('Color'))
                mem['ZoneColors'] = zc
            if p == '/api/headset/equalizer':
                eq = copy.deepcopy(prof.get('Equalizers') or {})
                for k, v in (req.get('equalizers') or {}).items():
                    if k in eq: eq[k]['Value'] = v
                mem['Equalizers'] = eq
            if p == '/api/headset/wheelOption': mem['LeftWheel' if req.get('wheelId') == 1 else 'RightWheel'] = req.get('wheelOption')
            if p == '/api/controller/vibration': mem['LeftVibrationValue' if req.get('vibrationModule') == 0 else 'RightVibrationValue'] = req.get('vibrationValue')
            if p == '/api/controller/emulation':
                sd = 'Left' if req.get('emulationDevice') == 0 else 'Right'
                mem.update({sd + 'ThumbStickMode': req.get('emulationMode'), sd + 'ThumbStickSensitivityX': req.get('sensitivityX'),
                            sd + 'ThumbStickSensitivityY': req.get('sensitivityY'), sd + 'ThumbStickInvertY': req.get('invertYAxis')})
            if p == '/api/controller/setGraph':
                k = req.get('analogDevice'); T['graph'][(dv, k)] = req.get('curveData')
                ad = copy.deepcopy(prof.get('AnalogData') or {})
                if str(k) in ad: ad[str(k)].update({'DeadZoneMin': req.get('deadZoneMin'), 'DeadZoneMax': req.get('deadZoneMax')})
                mem['AnalogData'] = ad
            if p.endswith('/updateKeyAssignment'):
                ka = {'default': req.get('enabled'), 'actionHold': req.get('pressAndHold'), 'actionType': req.get('keyAssignmentType'), 'actionCommand': req.get('keyAssignmentValue')}
                if 'onRelease' in req: ka['onRelease'] = req['onRelease']
                T['mka'][(dv, req.get('keyIndex'))] = ka
            if p == '/api/misc/color':
                key = 'Stand' if prof.get('Stand') else 'Mousepad'
                area = copy.deepcopy(prof.get(key) or {'row': {}})
                rows = area.get('row', {}); aid = str(req.get('areaId')); opt = req.get('areaOption')
                row_of = next((r for r, row in rows.items() if aid in row.get('zones', {})), None)
                for r, row in rows.items():
                    for z, zone in row.get('zones', {}).items():
                        if opt == 2 or (opt == 1 and r == row_of) or (opt == 0 and z == aid): zone['color'] = pcol(req['color'], zone.get('color'))
                mem[key] = area
        elif p in ('/api/lcd/profile', '/api/nexus/screen', '/api/nexus/screen/delete') and dv in FAKES:
            prof = fake_device(dv).get('DeviceProfile') or {}; mem = T['dev'].setdefault(dv, {})
            screens = copy.deepcopy(prof.get('screens') or {})
            if p == '/api/lcd/profile': mem['LCDMode'] = req.get('profile')
            if p == '/api/nexus/screen':
                sid = req.get('id') or 'custom-' + format(int(__import__('time').time() * 1e6), 'x')
                screens[sid] = req.get('screen'); mem['screens'] = screens; mem['LCDMode'] = sid
            if p == '/api/nexus/screen/delete':
                screens.pop(req.get('id'), None); mem['screens'] = screens
                if prof.get('LCDMode') == req.get('id'): mem['LCDMode'] = 'constructor'
        elif p.startswith('/api/xeneon/') or p in ('/api/contrast/gradual', '/api/backlight/gradual', '/api/colortone', '/api/resetSettings'):
            if dv in FAKES:
                prof = fake_device(dv).get('DeviceProfile') or {}; mem = T['dev'].setdefault(dv, {})
                if p == '/api/contrast/gradual': mem['Contrast'] = req.get('contrast')
                if p == '/api/resetSettings': mem.update({'ColorToneRed': 150, 'ColorToneGreen': 126, 'ColorToneBlue': 140, 'Contrast': 50, 'Brightness': 50, 'Backlight': 100})   # ResetDeviceSettings (xeneonedge.go)
                if p == '/api/backlight/gradual': mem['Backlight'] = req.get('backlight')
                if p == '/api/colortone': mem[['ColorToneRed', 'ColorToneGreen', 'ColorToneBlue'][req.get('colorToneType') or 0]] = req.get('colorTone')
                if p == '/api/xeneon/setWidgetArea':
                    areas = copy.deepcopy(prof.get('WidgetAreas') or {}); cat = prof.get('widgets') or []
                    key, wid = str(req.get('areaId')), req.get('widgetId')
                    previous = areas.get(key, {'widgetId': 0, 'widget': None})
                    if wid:
                        for k, area in areas.items():
                            if k != key and area['widgetId'] == wid: areas[k] = previous
                    areas[key] = {'widgetId': wid, 'widget': next((w for w in cat if w.get('id') == wid), None)}
                    mem['WidgetAreas'] = areas
                if p == '/api/xeneon/saveWidget':
                    w = req.get('widget') or {}; cat = copy.deepcopy(prof.get('widgets') or [])
                    for x in cat:
                        if x.get('id') == w.get('id'): x.update(w)
                    mem['widgets'] = cat
                    areas = copy.deepcopy(prof.get('WidgetAreas') or {})
                    for area in areas.values():
                        if area['widgetId'] == w.get('id'): area['widget'].update(w)
                    mem['WidgetAreas'] = areas
                if p == '/api/xeneon/getWidget':
                    cat = prof.get('widgets') or []
                    w = next((x for x in cat if x.get('id') == req.get('widgetId')), None)
                    return self.send_json({'code': 200, 'status': 1 if w else 0, 'data': w or 'Invalid widget'})
        elif p == '/api/keyboard/dial/setColors' and dv in FAKES:
            T.setdefault('dial', {}).setdefault(dv, {}).update({str(k): v for k, v in (req.get('colorZones') or {}).items()})
        elif p == '/api/keyboard/sleep': T['dev'].setdefault(dv, {})['SleepMode'] = req.get('sleepMode')
        elif p == '/api/keyboard/autoBrightness': T['dev'].setdefault(dv, {})['AutoBrightness'] = req.get('autoBrightness')
        elif p == '/api/keyboard/liveSync': T['dev'].setdefault(dv, {})['KeyboardLiveSync'] = req.get('mode') == 1
        elif p == '/api/keyboard/setFlashTap':
            cur = copy.deepcopy((fake_device(dv)['DeviceProfile'].get('FlashTap') if dv in FAKES else None) or {})
            names = KBF.flash_keys(fake_device(dv)) if dv in FAKES else {}
            cur.update({'active': req.get('flashTapActive'), 'mode': req.get('flashTapMode'), 'color': {**cur.get('color', {}), **(req.get('flashTapColor') or {})},
                        'keys': {str(i): {'Name': names.get(str(k), ''), 'KeyData': 0} for i, k in enumerate(req.get('flashTapKeys') or [])}})
            T['dev'].setdefault(dv, {})['FlashTap'] = cur
        elif p == '/api/keyboard/updateActuation':
            T['act'][(dv, 'all' if req.get('actuationAllKeys') else req.get('keyIndex'))] = {k: req.get(k) for k in ('actuationPoint', 'enableActuationPointReset', 'actuationResetPoint',
                                                                                                                  'enableSecondaryActuationPoint', 'secondaryActuationPoint', 'secondaryActuationResetPoint')}
        elif p == '/api/color/setCluster': T['dev'].setdefault(dv, {})['RGBCluster'] = req.get('mode') == 1
        elif p == '/api/color/setOpenRgbIntegration': T['dev'].setdefault(dv, {})['OpenRGBIntegration'] = req.get('mode') == 1
        if p in ('/api/application/profiles/new', '/api/application/profiles/save', '/api/application/profiles/delete'):
            r = app_write(p, req, PORT)
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json(r)
        if p in ('/api/macro/new', '/api/macro/profile', '/api/macro/updateSettings', '/api/macro/value', '/api/macro/newValue', '/api/macro/updateValue'):
            r = macro_write(p, req)
            with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
            return self.send_json(r)
        # keyboard key assignment: remembered per key for the test view (real keyboards too)
        if p == '/api/keyboard/updateKeyAssignment':
            ka = {'default': bool(req.get('enabled')), 'actionHold': bool(req.get('pressAndHold')), 'actionType': req.get('keyAssignmentType') or 0,
                  'actionCommand': req.get('keyAssignmentValue') or 0, 'toggleDelay': req.get('toggleDelay') or 0}
            if 'keyAssignmentValueString' in req: ka['deviceId'] = req['keyAssignmentValueString']
            if 'keyAssignmentOriginal' in req: ka['retainOriginal'] = bool(req['keyAssignmentOriginal'])
            if 'keyAssignmentModifier' in req: ka['modifierKey'] = req['keyAssignmentModifier']
            T['kka'][(dv, str(req.get('keyIndex')))] = ka
        # settings pages: remembered for the test view only
        if p == '/api/dashboard/update': T['set'].setdefault('_dash', {}).update(req)
        elif p == '/api/auth/update': T['set'].setdefault('_dash', {}).update({k: req.get(k) for k in ('authEnabled', 'authUsername', 'authOrigin', 'sessionLifetime')})
        elif p == '/api/scheduler/rgb': T['set']['scheduler'] = {k: req.get(k) for k in ('rgbControl', 'rgbOff', 'rgbOn', 'lcdControl')}
        elif p == '/api/display/update': T['set'].setdefault('_disp', {})[req.get('displayIndex')] = req
        elif p == '/api/setSupportedDevices': T['set']['_sup'] = {str(k): v for k, v in (req.get('supportedDevices') or {}).items()}
        if p == '/api/color':
            try:
                req = json.loads(b or b'{}')
                fd = FK.FAKES[req['deviceId']][2] if req['deviceId'] in FAKES else None
                if (fd is None and req.get('channelId') == 0) or (fd is not None and not fd.get('devices')): fx_override[req['deviceId']] = req['profile']
                else:
                    ids = req.get('channelIds') or [req.get('channelId')]
                    if fd is not None and ids == [-1]: ids = list((fd.get('rgbDevices') or fd.get('devices') or {}).keys())
                    elif ids == [-1]:   # real device, channel -1 = every channel (as UpdateRgbProfile(-1) in the drivers)
                        rd = json.loads(up('/api/devices/' + req['deviceId'])).get('device') or {}
                        ids = list((rd.get('rgbDevices') or rd.get('devices') or {}).keys()) or [-1]
                    for c in ids: ch_override[(req['deviceId'], str(c))] = req['profile']
            except Exception: pass
        with lock: writes.append(f'{method} {p} {b.decode(errors="replace")[:300]}')
        print(f'[blocked] {method} {p} {b.decode(errors="replace")[:200]}', flush=True)
        # "[Test] nicht emuliert" = nothing of this request was remembered (the UI cannot read the change back, a gap of the test view);
        # "[Test] nicht gesendet" = remembered, nothing went to a device
        # a path that changed the remembered state before is emulated: writing the same value again (a restore, a second click) changes nothing
        if fingerprint() != fp0: EMULATED.add(p)
        return self.send_json({'code': 200, 'status': 1, 'message': f'[Test] nicht gesendet: {p}' if p in EMULATED else f'[Test] nicht emuliert: {p}'})
    def _fwd(self, method, b, path=None):
        data = up(path or self.path, method, b); self.send_response(200); self.send_header('Content-Type', 'application/json'); self.end_headers(); self.wfile.write(data)
    def do_POST(self): self.write('POST')
    def do_PUT(self): self.write('PUT')
    def do_DELETE(self): self.write('DELETE')

socketserver.ThreadingTCPServer.allow_reuse_address = True
socketserver.ThreadingTCPServer.daemon_threads = True
socketserver.ThreadingTCPServer.request_queue_size = 128   # the default 5 drops connections when a test drives 12 browsers
with socketserver.ThreadingTCPServer(('127.0.0.1', PORT), H) as srv:
    print(f'devserver on http://127.0.0.1:{PORT}/ui/', flush=True)
    srv.serve_forever()
