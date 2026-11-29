"""Fake keyboards for the read-only devserver (DEVFAKES=1): one per keyboard family of the backend.

Each fake is the user's real K100 JSON (read from the installed service with GET) turned into another model:
- methods: read from the driver's Go source (src/devices/<driver>/<driver>.go), so the UI picks exactly the sections
  the real driver gets,
- layout: the model's own file from database/keyboard (rows, keys, zones),
- device fields added / removed as the driver does (agent inventory of the drivers, see README).
Nothing here talks to hardware.
"""
import copy, json, os, re

# serial: (driver, layout file, product, template, UIKeyboard, UIKeyboardRow, kind, extra)
SPECS = {
    'test-k55': ('k55', 'k55', 'K55 RGB', 'k55.html', 'keyboard-6', 'keyboard-row-26', 'wired', {}),
    'test-k55core': ('k55core', 'k55core', 'K55 CORE RGB', 'k55core.html', 'keyboard-6', 'keyboard-row-25', 'wired', {}),
    'test-k70max': ('k70max', 'k70max', 'K70 MAX', 'k70max.html', 'keyboard-7', 'keyboard-row-25', 'wired', {}),
    'test-vg96pro': ('vanguard96pro', 'vanguard96', 'VANGUARD 96 PRO', 'vanguard96pro.html', 'keyboard-6', 'keyboard-row-21', 'wired', {}),
    'test-galleon': ('galleon100sd', 'galleon100sd', 'GALLEON 100 SD', 'galleon100sd.html', 'keyboard-6', 'keyboard-row-20', 'wired', {}),
    'test-k95p': ('k95platinum', 'k95platinum', 'K95 PLATINUM', 'k95platinum.html', 'keyboard-8', 'keyboard-row-26', 'wired', {}),
    'test-k65pm': ('k65pm', 'k65pm', 'K65 PRO MINI', 'k65pm.html', 'keyboard-5', 'keyboard-row-17', 'wired', {}),
    'test-k70core': ('k70core', 'k70core', 'K70 CORE RGB', 'k70core.html', 'keyboard-6', 'keyboard-row-25', 'wired', {}),
    'test-k65rgb': ('k65rgb', 'k65rgb', 'K65 RGB', 'k65rgb.html', 'keyboard-7', 'keyboard-row-20', 'wired', {}),
    'test-k100airw': ('k100airW', 'k100air', 'K100 AIR WIRELESS', 'k100airW.html', 'keyboard-7', 'keyboard-row-25', 'receiver', {}),
    'test-k100airwu': ('k100airWU', 'k100air', 'K100 AIR', 'k100airW.html', 'keyboard-7', 'keyboard-row-25', 'cable', {}),
    'test-vg96w': ('vanguard96W', 'vanguard96W', 'VANGUARD 96 WIRELESS', 'vanguard96W.html', 'keyboard-6', 'keyboard-row-22', 'receiver', {}),
    'test-makr75wu': ('makr75WU', 'makr75', 'MAKR 75', 'makr75W.html', 'keyboard-6', 'keyboard-row-17', 'cable', {}),
    'test-k57off': ('k57rgbW', 'k57rgb', 'K57 RGB WIRELESS', 'k57rgbW.html', 'keyboard-7', 'keyboard-row-26', 'receiver', {'Connected': False}),
}
HW_FX = {'watercolor': 'Watercolor', 'colorpulse': 'Color Pulse', 'colorshift': 'Color Shift', 'colorwave': 'Color Wave', 'gradient': 'Gradient', 'rain': 'Rain',
         'rainbowwave': 'Rainbow Wave', 'spiralrainbow': 'Spiral Rainbow', 'tlk': 'Type Lighting - Key', 'tlr': 'Type Lighting - Ripple', 'keyboard': 'Keyboard', 'off': 'Off', 'visor': 'Visor'}
SLEEP = {'1': '1 minute', '5': '5 minutes', '10': '10 minutes', '15': '15 minutes', '30': '30 minutes', '60': '1 hour'}
FLASH_MODES = {'0': 'Neutral', '1': 'Last Priority', '2': 'First Priority'}


def methods_of(repo, driver):
    src = open(os.path.join(repo, 'src/devices', driver, driver + '.go'), encoding='utf-8').read()
    return sorted(set(re.findall(r'^func \(d \*Device\) ([A-Z]\w*)\(', src, re.M)))


def auto_specs(repo):
    """one spec per keyboard driver in src/devices (serial kb-<driver>), everything read from the driver source:
    layout key, template, UI classes, cable (Usb: true) / receiver (SleepModes) and the receiver's own effect list"""
    names = {}
    reg = open(os.path.join(repo, 'src/devices/devices.go'), encoding='utf-8').read()
    for name, drv in re.findall(r'"([^"]+)",\s*(?:nil,\s*)?(\w+)\.Init', reg): names.setdefault(drv, name)
    layouts = {}
    for f in sorted(os.listdir(os.path.join(repo, 'database/keyboard'))):
        try: j = json.load(open(os.path.join(repo, 'database/keyboard', f), encoding='utf-8'))
        except Exception: continue
        if j.get('layout') == 'US': layouts.setdefault(j.get('key'), f[:-5])
    out = {}
    for drv in sorted(os.listdir(os.path.join(repo, 'src/devices'))):
        f = os.path.join(repo, 'src/devices', drv, drv + '.go')
        if drv == 'k100' or not os.path.isfile(f): continue
        src = open(f, encoding='utf-8').read()
        if not re.search(r'^\s+UIKeyboard\s', src, re.M): continue
        key = (re.search(r'keyboardKey\s*=\s*"([^"]+)"', src) or [None, None])[1]
        g = lambda pat: (re.search(pat, src) or [None, ''])[1]
        kind = 'cable' if re.search(r'Usb:\s*true', src) else 'receiver' if 'SleepModes' in src else 'wired'
        extra = {}
        if kind == 'receiver':
            m = re.search(r'RGBModes:\s*map\[string\]string\{(.*?)\n\s*\}', src, re.S)
            if m: extra['_hwfx'] = dict(re.findall(r'"([\w-]+)":\s*"([^"]+)"', m.group(1)))
        out['kb-' + drv.lower()] = (drv, layouts.get(key), names.get(drv, drv.upper()), g(r'Template:\s*"([^"]+)"'),
                                    g(r'UIKeyboard:\s*"([^"]+)"'), g(r'UIKeyboardRow:\s*"([^"]+)"'), kind, extra)
    return out


def build(repo, k100):
    """serial -> (category, methods, device json, hidden) for every keyboard family and every keyboard driver"""
    out = {}
    for serial, (driver, layout, product, template, uik, uir, kind, extra) in {**SPECS, **auto_specs(repo)}.items():
        if not layout: print('kbfakes: no US layout for', driver); continue
        extra = dict(extra); hwfx = extra.pop('_hwfx', None)
        M = methods_of(repo, driver)
        has = lambda m: m in M
        d = copy.deepcopy(k100)
        kb = json.load(open(os.path.join(repo, 'database/keyboard', layout + '.json'), encoding='utf-8'))
        p = d['DeviceProfile']
        p['Keyboards'] = {'default': kb}; p['Profile'] = 'default'; p['Profiles'] = ['default']
        p['RGBProfile'] = 'keyboard'; p['Layout'] = 'US'
        d.update({'product': product, 'serial': serial, 'Template': template, 'UIKeyboard': uik, 'UIKeyboardRow': uir, 'Layouts': ['US']})
        if not has('UpdateDebounceTime'): d.pop('DebounceTimes', None); p.pop('DebounceTime', None)
        if not has('UpdateControlDial'): d.pop('ControlDialOptions', None); p.pop('ControlDial', None)
        if not has('ProcessSetKeyboardControlDialColors'): p.pop('ControlDialColors', None)
        if not has('ProcessSetRgbCluster'): p.pop('RGBCluster', None)
        if not has('ProcessSetOpenRgbIntegration'): p.pop('OpenRGBIntegration', None)
        if not has('UpdatePollingRate'): d.pop('PollingRates', None); p.pop('PollingRate', None)
        if has('ChangeDeviceBrightnessValue'): p['BrightnessSlider'] = 80; p['OriginalBrightness'] = 80; p.pop('BrightnessLevel', None)
        if has('ProcessSetKeyboardLiveSync'): p['KeyboardLiveSync'] = False
        if has('GetFlashTap'):
            d['FlashTapModes'] = FLASH_MODES
            p['FlashTap'] = {'active': 0, 'mode': 1, 'modes': FLASH_MODES, 'keys': {'0': {'Name': 'A', 'KeyData': 4}, '1': {'Name': 'D', 'KeyData': 7}},
                             'color': {'red': 255, 'green': 0, 'blue': 0, 'brightness': 1, 'position': 0, 'temperature': 0, 'Hex': ''}}
        if kind in ('receiver', 'cable'):
            d.update({'BatteryLevel': 76, 'Connected': True, 'Usb': kind == 'cable'})
            p['SleepMode'] = 15
        if kind == 'receiver':
            d.pop('PollingRates', None); d.pop('LEDChannels', None)
            d.update({'SleepModes': SLEEP, 'RGBModes': hwfx or HW_FX, 'SlipstreamId': 4, 'KeyAmount': 120, 'dongleFirmware': '5.10.62'})
            p['SlipstreamRGBProfile'] = 'keyboard'
        if has('UpdateAutoBrightness'): p['AutoBrightness'] = 1
        d.update(extra)
        # fields of the K100 the driver does not have at all (e.g. ControlDialOptions on the K100 AIR) are dropped:
        # a Go field name that never appears in the driver source cannot be in its JSON
        src = open(os.path.join(repo, 'src/devices', driver, driver + '.go'), encoding='utf-8').read()
        for obj in (d, p):
            for k in [k for k in obj if k[:1].isupper() and not re.search(r'\b' + re.escape(k) + r'\b', src) and k not in ('Keyboards', 'Profile', 'Profiles')]:
                obj.pop(k)
        out[serial] = ('keyboard', M, d, {})
    return out


def flash_keys(d):
    """POST /api/keyboard/getKeys/: index -> key name of the assignable keys (as the driver lists them)"""
    # like the drivers' ProcessGetKeyboardKeys: key id -> key name of keys with key data that are not light-only
    kb = d['DeviceProfile']['Keyboards'][d['DeviceProfile']['Profile']]
    return {kid: k.get('keyName', '') for r in kb['row'].values() for kid, k in r['keys'].items() if k.get('keyData') and not k.get('onlyColor')}
