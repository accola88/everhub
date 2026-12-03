"""Fake mice for the read-only devserver (DEVFAKES=1): one per mouse driver in src/devices (serial m-<driver>).

Everything comes from the driver's Go source, so a fake has the JSON keys and default values the real driver
would return before any user change:
- keys: the exported fields of `type Device struct` (json tag or Go name, json:"-" skipped) and of `type DeviceProfile`,
- values: struct literals of the driver (Product, Template, MinDPI/MaxDPI incl. constants, LED / zone / DPI amounts,
  every map[int]string such as PollingRates, SleepModes, LiftHeights, SurfaceSelections, RGBModes),
- default DPI stages, zone colours, tilts and the default key assignment from the driver's setup code,
- methods: the exported methods of *Device.
Wireless twins: W drivers are on a receiver (Usb false, Connected true), WU drivers on the cable (Usb true).
Nothing here talks to hardware.
"""
import os, re

SKIP_TYPES = re.compile(r'^(\*?hid\.|\*?common\.|chan |func|\*?sync\.|\*?time\.|\*?usb|\*?os\.|\*?bufio|\*?serial|\*?big\.|\*?keyboards\.Key\b)')


def block(src, start):
    """balanced {...} starting at the first '{' at or after start; returns (body, end)"""
    i = src.index('{', start); depth = 0
    for j in range(i, len(src)):
        if src[j] == '{': depth += 1
        elif src[j] == '}':
            depth -= 1
            if depth == 0: return src[i + 1:j], j
    return src[i + 1:], len(src)


def entries(body):
    """top-level `<int>: { ... }` entries of a map literal body -> {key: inner body}"""
    out, i = {}, 0
    for m in re.finditer(r'(-?\d+)\s*:\s*\{', body):
        if m.start() < i: continue
        inner, end = block(body, m.end() - 1)
        out[int(m.group(1))] = inner; i = end
    return out


def scalar(body, name, consts=None):
    m = re.search(r'\b' + name + r'\s*:\s*("([^"]*)"|true|false|-?[\d.]+|\w+)', body)
    if not m: return None
    v = m.group(1)
    if v.startswith('"'): return m.group(2)
    if v in ('true', 'false'): return v == 'true'
    if re.fullmatch(r'-?\d+', v): return int(v)
    if re.fullmatch(r'-?\d+\.\d*', v): return float(v)
    return (consts or {}).get(v)


def color(body):
    m = re.search(r'Color\s*:\s*&?rgb\.Color\s*\{', body)
    if not m: return None
    inner, _ = block(body, m.end() - 1)
    c = {k: scalar(inner, K) or 0 for k, K in (('red', 'Red'), ('green', 'Green'), ('blue', 'Blue'))}
    return {**c, 'brightness': scalar(inner, 'Brightness') or 1, 'position': 0, 'temperature': 0, 'Hex': '#%02x%02x%02x' % (int(c['red']), int(c['green']), int(c['blue']))}


def map_literal(src, field):
    """`Field: map[int]string{...}` (first occurrence) -> {str(k): v}"""
    m = re.search(r'\b' + field + r'\s*:\s*map\[\w+\]string\s*\{', src)
    if not m: return None
    body, _ = block(src, m.end() - 1)
    return {k: v for k, v in re.findall(r'(-?\d+)\s*:\s*"([^"]*)"', body)}


def struct_fields(src, name):
    """exported fields of `type <name> struct` -> [(json key, go name, type)]"""
    m = re.search(r'^type ' + name + r' struct\s*\{', src, re.M)
    if not m: return []
    body, _ = block(src, m.end() - 1)
    out = []
    for line in body.splitlines():
        f = re.match(r'\s*([A-Z]\w*)\s+([^`]+?)\s*(?:`json:"([^"]*)"`)?\s*(//.*)?$', line)
        if not f: continue
        go, typ, tag = f.group(1), f.group(2).strip(), f.group(3)
        if tag == '-' or SKIP_TYPES.match(typ): continue
        out.append(((tag or go).split(',')[0], go, typ))
    return out


def zero(typ):
    if typ.startswith('map[') or typ.startswith('*') or typ.startswith('[]'): return None
    if typ == 'bool': return False
    if typ == 'string': return ''
    return 0


def build(repo):
    out = {}
    devdir = os.path.join(repo, 'src/devices')
    for drv in sorted(os.listdir(devdir)):
        f = os.path.join(devdir, drv, drv + '.go')
        if not os.path.isfile(f): continue
        src = open(f, encoding='utf-8').read()
        if not re.search(r'^\s+MinDPI\s', src, re.M): continue
        consts = {k: int(v) for k, v in re.findall(r'^\s*(\w+)\s*=\s*(\d+)\s*$', src, re.M)}
        methods = sorted(set(re.findall(r'^func \(d \*Device\) ([A-Z]\w*)\(', src, re.M)))
        wireless, cable = drv.endswith('W'), drv.endswith('WU')
        serial = 'm-' + drv.lower()
        d = {}
        for key, go, typ in struct_fields(src, 'Device'):
            if typ.startswith('map[int]string') or typ.startswith('map[byte]string'):
                d[key] = map_literal(src, go)
            elif go == 'RGBModes':
                # either a literal in the struct or the package variable rgbModes the literal refers to
                m = re.search(r'RGBModes\s*:\s*\[\]string\s*\{([^}]*)\}', src) or re.search(r'\brgbModes\s*=\s*\[\]string\s*\{([^}]*)\}', src)
                d[key] = re.findall(r'"([^"]+)"', m.group(1)) if m else None
            else:
                v = scalar(src, go, consts) if re.match(r'^(u?int\d*|bool|string|float\d+)$', typ) else None
                d[key] = v if v is not None else zero(typ)
        d.update({'serial': serial, 'path': '', 'firmware': '2.4.61', 'userProfiles': {'default': {'Active': True}}, 'profileOrder': ['default'], 'devices': None, 'Layouts': None})
        if not d.get('product'): d['product'] = scalar(src, 'Product') or drv.upper()
        if 'Usb' in d:
            lit = re.search(r'\bUsb\s*:\s*(true|false)', src)
            d['Usb'] = (lit.group(1) == 'true') if lit else (not wireless or cable)
        if 'Connected' in d: d['Connected'] = True
        if 'BatteryLevel' in d: d['BatteryLevel'] = 82
        # profile
        p = {}
        for key, go, typ in struct_fields(src, 'DeviceProfile'): p[key] = zero(typ)
        p.update({'Active': True, 'Product': d['product'], 'Serial': serial, 'Label': 'Mouse'})
        if 'RGBProfile' in p: p['RGBProfile'] = 'mouse' if d.get('RGBModes') else ''
        if 'BrightnessSlider' in p: p['BrightnessSlider'] = 100
        if 'OriginalBrightness' in p: p['OriginalBrightness'] = 100
        setup = src[src.find('deviceProfile.'):] if 'deviceProfile.' in src else src
        for k in ('Profile', 'PollingRate', 'SleepMode', 'LiftHeight', 'AngleSnapping', 'ButtonOptimization', 'MotionSync', 'RippleControl', 'SurfaceSelection', 'LeftHandMode'):
            if k in p:
                m = re.search(r'deviceProfile\.' + k + r'\s*=\s*(\d+)', src)
                if m: p[k] = int(m.group(1))
        m = re.search(r'deviceProfile\.Profiles\s*=\s*map\[int\]DPIProfile\s*\{', src)
        if m and 'Profiles' in p:
            body, _ = block(src, m.end() - 1)
            p['Profiles'] = {}
            for k, e in entries(body).items():
                stage = {'name': scalar(e, 'Name'), 'Value': scalar(e, 'Value', consts), 'PackerIndex': scalar(e, 'PackerIndex'),
                         'Color': color(e), 'Sniper': bool(scalar(e, 'Sniper'))}
                indices = re.search(r'ColorIndex\s*:\s*map\[int\]\[\]int\s*\{', e)
                if indices:
                    mapping, _ = block(e, indices.end() - 1)
                    stage['ColorIndex'] = {str(i): [int(v) for v in re.findall(r'\d+', channel)] for i, channel in entries(mapping).items()}
                p['Profiles'][str(k)] = stage
        m = re.search(r'deviceProfile\.ZoneColors\s*=\s*map\[int\]ZoneColors\s*\{', src)
        if m and 'ZoneColors' in p:
            body, _ = block(src, m.end() - 1)
            ci = lambda e: [int(x) for x in re.findall(r'\d+', (re.search(r'ColorIndex\s*:\s*\[\]int\s*\{([^}]*)\}', e) or [None, ''])[1])]
            p['ZoneColors'] = {str(k): {'Color': color(e), 'ColorIndex': ci(e), 'Name': scalar(e, 'Name')} for k, e in entries(body).items()}
        for k in ('DPIColor', 'SniperColor'):
            if k in p:
                m = re.search(r'deviceProfile\.' + k + r'\s*=\s*&rgb\.Color\s*\{', src)
                if m:
                    inner, _ = block(src, m.end() - 1)
                    p[k] = color('Color: &rgb.Color{' + inner + '}')
        m = re.search(r'deviceProfile\.Tilts\s*=\s*map\[int\]TiltOption\s*\{', src)
        if m and 'Tilts' in p:
            body, _ = block(src, m.end() - 1)
            p['Tilts'] = {str(k): {'Name': scalar(e, 'Name'), 'Value': scalar(e, 'Value')} for k, e in entries(body).items()}
        d['DeviceProfile'] = p
        if 'OriginalProfile' in d: d['OriginalProfile'] = None
        # default key assignment of the driver
        # the default table (`var keyAssignment = ...`); some drivers have small migration maps before it
        m = re.search(r'var keyAssignment\s*=\s*map\[int\]inputmanager\.KeyAssignment\s*\{', src) or re.search(r'map\[int\]inputmanager\.KeyAssignment\s*\{', src)
        if m and 'KeyAssignment' in d:
            body, _ = block(src, m.end() - 1)
            d['KeyAssignment'] = {str(k): {'name': scalar(e, 'Name') or '', 'default': bool(scalar(e, 'Default')), 'actionType': scalar(e, 'ActionType') or 0,
                                           'actionCommand': scalar(e, 'ActionCommand') or 0, 'actionHold': bool(scalar(e, 'ActionHold')), 'buttonIndex': scalar(e, 'ButtonIndex') or 0,
                                           'isMacro': False, 'modifierKey': 0, 'retainOriginal': False, 'toggleDelay': 0, 'profileSwitch': False, 'onRelease': False,
                                           'isTilt': bool(scalar(e, 'IsTilt')), 'tiltToggle': False, 'tiltIndex': scalar(e, 'TiltIndex') or 0, 'deviceId': ''}
                                for k, e in entries(body).items()}
        out[serial] = ('mouse', methods, d, {})
    return out
