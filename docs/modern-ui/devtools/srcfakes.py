"""Generic fake device from a driver's Go source (used for phase 5: headsets, controllers, accessories, displays,
dongles). Same idea as mfakes.py, but without mouse specifics:
- JSON keys of `type Device struct` / `type DeviceProfile struct` (json tags, json:"-" and func/chan/handles skipped),
- scalar and map[int]string values from the struct literals (constants resolved),
- every `deviceProfile.X = ...` default: scalars, &rgb.Color, and map[int]<Struct>{...} literals whose entries are
  turned into JSON with the json names of that struct's fields (nested rgb.Color included),
- methods: exported methods of *Device.
Nothing here talks to hardware.
"""
import os, re
from mfakes import block, entries, scalar, color, map_literal, struct_fields, zero

# phase 5 drivers and their backend category (from TestUiDeviceCategories)
PHASE5 = {
    'mm700': 'accessory', 'mm800': 'accessory', 'st100': 'accessory',
    'scufenvisionproW': 'controller', 'scufenvisionproWU': 'controller', 'scufenvisionproV2W': 'controller', 'scufenvisionproV2WU': 'controller',
    'nexus': 'display', 'xeneonedge': 'display',
    'hs55W': 'headset', 'hs80maxW': 'headset', 'hs80maxV2W': 'headset', 'hs80rgb': 'headset', 'hs80rgbW': 'headset', 'hs80rgbWU': 'headset', 'virtuosomaxW': 'headset', 'virtuosorgbXTW': 'headset',
    'virtuosorgbXTWU': 'headset', 'virtuosoSEW': 'headset', 'virtuosoSEWU': 'headset', 'virtuosoW': 'headset', 'virtuosoWU': 'headset', 'voideliteW': 'headset', 'voidV2W': 'headset',
}


def struct_json(src, name):
    """Go field name -> json key for `type <name> struct`"""
    return {go: key for key, go, typ in struct_fields(src, name)}

def int_slice(body, field):
    match = re.search(r'\b' + field + r'\s*:\s*\[\]int\{([^}]*)\}', body)
    return [int(value) for value in re.findall(r'-?\d+', match.group(1))] if match else None


def literal_entry(src, body, typ, consts):
    """one map entry body -> dict with json keys of struct `typ`"""
    names = struct_json(src, typ)
    out = {}
    for go, key in names.items():
        if re.search(r'\b' + go + r'\s*:\s*&?rgb\.Color\s*\{', body):
            out[key] = color(re.sub(r'\b' + go + r'\s*:', 'Color:', body, count=1))
            continue
        v = int_slice(body, go)
        if v is None:
            v = scalar(body, go, consts)
        if v is not None: out[key] = v
    return out


def build_one(repo, drv, serial, category):
    src = open(os.path.join(repo, 'src/devices', drv, drv + '.go'), encoding='utf-8').read()
    consts = {k: int(v) for k, v in re.findall(r'^\s*(\w+)\s*=\s*(\d+)\s*$', src, re.M)}
    methods = sorted(set(re.findall(r'^func \(d \*Device\) ([A-Z]\w*)\(', src, re.M)))
    d = {}
    for key, go, typ in struct_fields(src, 'Device'):
        if re.match(r'map\[\w+\]string', typ): d[key] = map_literal(src, go)
        elif typ == '[]string':
            m = re.search(r'\b' + go + r'\s*:\s*\[\]string\s*\{([^}]*)\}', src) or re.search(r'\b' + go[0].lower() + go[1:] + r'\s*=\s*\[\]string\s*\{([^}]*)\}', src)
            if not m and go == 'RGBModes':
                m = re.search(r'\brgbModes\s*=\s*\[\]string\s*\{([^}]*)\}', src)
            d[key] = re.findall(r'"([^"]+)"', m.group(1)) if m else None
        else:
            v = scalar(src, go, consts) if re.match(r'^(u?int\d*|bool|string|float\d+)$', typ) else None
            d[key] = v if v is not None else zero(typ)
    d.update({'serial': serial, 'firmware': d.get('firmware') or '1.4.2', 'userProfiles': {'default': {'Active': True}}})
    if not d.get('product'): d['product'] = scalar(src, 'Product') or drv.upper()
    wireless, cable = drv.endswith('W'), drv.endswith('WU')
    if 'Usb' in d:
        lit = re.search(r'\bUsb\s*:\s*(true|false)', src)
        d['Usb'] = (lit.group(1) == 'true') if lit else (not wireless or cable)
    if 'Connected' in d: d['Connected'] = True
    if 'BatteryLevel' in d: d['BatteryLevel'] = 71
    p = {key: zero(typ) for key, go, typ in struct_fields(src, 'DeviceProfile')}
    if p:
        p.update({k: v for k, v in (('Active', True), ('Product', d['product']), ('Serial', serial)) if k in p})
        for m in re.finditer(r'deviceProfile\.(\w+)\s*=\s*', src):
            go, rest = m.group(1), src[m.end():m.end() + 400]
            key = struct_json(src, 'DeviceProfile').get(go, go)
            if key not in p: continue
            mm = re.match(r'map\[\w+\]\*?(\w+)\s*\{', rest)
            if mm:
                body, _ = block(src, m.end() + mm.end() - 1)
                p[key] = {str(k): literal_entry(src, e, mm.group(1), consts) for k, e in entries(body).items()}
            elif re.match(r'&rgb\.Color\s*\{', rest):
                p[key] = color('Color: ' + rest)
            else:
                v = re.match(r'("([^"]*)"|true|false|-?\d+)\s*$', rest.split('\n')[0].strip())
                if v: p[key] = v.group(2) if v.group(1).startswith('"') else (v.group(1) == 'true' if v.group(1) in ('true', 'false') else int(v.group(1)))
        if 'BrightnessSlider' in p and p['BrightnessSlider'] in (None, 0): p['BrightnessSlider'] = 100
        # mousepads / stand: DeviceProfile.Stand or .Mousepad = &<T>{Row: map[int]Row{r: {Zones: map[int]Zones{z: {...}}}}}
        for go in ('Stand', 'Mousepad'):
            m = re.search(r'deviceProfile\.' + go + r'\s*=\s*&\w+\s*\{', src)
            if not m or go not in p: continue
            body, _ = block(src, m.end() - 1)
            rows = {}
            for r, rbody in entries(body[body.index('{') + 1:] if 'Row' in body[:30] else body).items():
                rows[str(r)] = {'zones': {str(z): {'name': scalar(zb, 'Name') or '', 'width': scalar(zb, 'Width') or 0, 'height': scalar(zb, 'Height') or 0,
                                                   'left': scalar(zb, 'Left') or 0, 'top': scalar(zb, 'Top') or 0, 'packetIndex': int_slice(zb, 'PacketIndex') or [],
                                                   'color': color(zb)} for z, zb in entries(rbody).items()}}
            p[go] = {'row': rows}
        d['DeviceProfile'] = p
    # data the drivers load from database/ at start: Nexus LCD profiles, Xeneon widget catalog
    import json as _json
    if 'LCDProfiles' in d and drv == 'nexus':
        d['LCDProfiles'] = _json.load(open(os.path.join(repo, 'database/nexus/nexus.json'), encoding='utf-8'))
    if drv == 'xeneonedge':
        cat = _json.load(open(os.path.join(repo, 'database/xeneon/xeneon.json'), encoding='utf-8')).get('widgets')
        cat = cat if isinstance(cat, list) else list((cat or {}).values())
        d['widgets'] = cat
        if isinstance(d.get('DeviceProfile'), dict):
            d['DeviceProfile']['widgets'] = cat
            for a in (d['DeviceProfile'].get('WidgetAreas') or {}).values():
                a['widget'] = next((w for w in cat if w.get('id') == a.get('widgetId')), None)
    # default key assignment table of the driver (headsets with buttons, controllers)
    m = re.search(r'var keyAssignment\s*=\s*map\[int\]inputmanager\.KeyAssignment\s*\{', src) or re.search(r'map\[int\]inputmanager\.KeyAssignment\s*\{', src)
    if m and 'KeyAssignment' in d:
        body, _ = block(src, m.end() - 1)
        d['KeyAssignment'] = {str(k): {'name': scalar(e, 'Name') or '', 'default': bool(scalar(e, 'Default')), 'actionType': scalar(e, 'ActionType') or 0,
                                       'actionCommand': scalar(e, 'ActionCommand') or 0, 'actionHold': bool(scalar(e, 'ActionHold')), 'isMacro': False,
                                       'onRelease': False, 'deviceId': ''} for k, e in entries(body).items()}
    return (category, methods, d, {})


def build(repo):
    return {'p5-' + drv.lower(): build_one(repo, drv, 'p5-' + drv.lower(), cat) for drv, cat in PHASE5.items()
            if os.path.isfile(os.path.join(repo, 'src/devices', drv, drv + '.go'))}
