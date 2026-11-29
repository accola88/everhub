"""Fake SABRE v3 PRO for devserver.py (DEVFAKES=1 and DEVFAKES=omega): JSON in the shape src/devices/sabrev3pro marshals
it (generated from the Go code with the test emulator of the package), the wireless mouse behind its receiver.
DPI and polling writes go through the generic /api/mouse/* fake handling of devserver.py; the device settings and the
button assignments of the SABRE (/api/ui/sabre/setting and /api/ui/sabre/assignment) are applied in memory by write()
with the same checks as the backend (src/server/modernui_sabre.go, src/devices/sabrev3pro). Nothing reaches hardware."""
import copy

SERIAL = 'sabre-test'
RX_SERIAL = 'sabre-rx'

_stage = lambda name, value, sniper=False: {'name': name, 'Value': value, 'Sniper': sniper}

MOUSE = {
    'product': 'CORSAIR SABRE v3 PRO', 'serial': SERIAL,
    'Product': 'CORSAIR SABRE v3 PRO', 'Serial': SERIAL, 'Firmware': '1.3.2', 'ReceiverFirmware': '1.2.1',
    'BatteryLevel': 87, 'PollingRate': 1000, 'DPI': [400, 800, 1600, 3200, 6400, 200], 'ActiveDPI': 1,
    'DPIEnableMask': 2147483671, 'DPIStages': [0, 1, 2, 4], 'DPISniperEnabled': True, 'MinDPI': 100, 'MaxDPI': 42000,
    'Connected': True, 'Wired': False,
    'Template': 'sabrev3pro.html', 'ProductId': 11071,
    'DeviceProfile': {
        'Profile': 1,
        'Profiles': {'0': _stage('Stage 1', 400), '1': _stage('Stage 2', 800), '2': _stage('Stage 3', 1600),
                     '4': _stage('Stage 5', 6400), '5': _stage('Sniper', 200, True)},
        'PollingRate': 4,
    },
    'PollingRates': {'1': '125 Hz / 8 msec', '2': '250 Hz / 4 msec', '3': '500 Hz / 2 msec', '4': '1000 Hz / 1 msec',
                     '5': '2000 Hz / 0.5 msec', '6': '4000 Hz / 0.25 msec', '7': '8000 Hz / 0.125 msec'},
}
MOUSE.update({
    # button assignments stored in the mouse (key = button bit); forward holds DPI + as a sample
    'KeyAssignment': {k: {'name': n, 'default': k != '16', 'actionType': 2 if k == '16' else 0, 'actionCommand': 0, 'actionHold': False,
                          'buttonIndex': int(k), 'isMacro': False, 'modifierKey': 0, 'retainOriginal': False, 'toggleDelay': 0,
                          'profileSwitch': False, 'onRelease': False, 'isTilt': False, 'tiltToggle': False, 'tiltIndex': 0, 'deviceId': ''}
                      for k, n in (('1', 'Left Button'), ('2', 'Right Button'), ('4', 'Middle Button'), ('8', 'Back'), ('16', 'Forward'))},
    # 24 = DPI Cycle (no value), 25 = Text (the text is in deviceId, like the id of another device in other assignments)
    'KeyAssignmentTypes': {'1': 'Media Keys', '10': 'Macro', '2': 'DPI +', '24': 'DPI Cycle', '25': 'Text', '3': 'Keyboard', '4': 'DPI -',
                           '8': 'Sniper', '9': 'Mouse'},
    'KeyAssignmentForeign': {}, 'OnboardKeys': True, 'IsReceiver': False, 'DPIStep': 10,
    # device settings: a null value = the mouse does not report it (a mouse on the cable has no sleep settings)
    'Settings': {
        'LiftHeight': 3, 'AngleSnapping': False, 'AngleSnappingAngle': 45, 'SurfacePreset': 0, 'MotionSync': True, 'RippleControl': False,
        'SleepEnabled': True, 'SleepMinutes': 10, 'Brightness': 100,
        'DPIColors': {str(s): {'Red': 10 * s, 'Green': 100, 'Blue': 200} for s in range(6)},
        'PureVector': {'Mask': 4, 'Stages': [2]},
    },
    'LiftHeights': {'2': 'Low', '3': 'Medium', '4': 'High'},
    'SurfacePresets': {'0': 'Default', '1': 'MM Glass', '2': 'MM PRO', '3': 'MM', '4': 'MM350 PRO', '5': 'MM200'},
    'SettingRanges': {'angleSnappingAngle': {'Min': 0, 'Max': 90, 'Step': 1}, 'brightness': {'Min': 0, 'Max': 100, 'Step': 10},
                      'dpiColor': {'Min': 0, 'Max': 255, 'Step': 1}, 'sleepMinutes': {'Min': 1, 'Max': 999, 'Step': 1},
                      'textLength': {'Min': 1, 'Max': 900, 'Step': 1}},
    'FactoryResetExternal': True,   # factory reset and firmware updates are not done by OpenLinkHub
})
METHODS = ['AssignButton', 'GetDeviceTemplate', 'ResetDPIDefaults', 'SaveMouseDPI', 'SetAngleSnapping', 'SetAngleSnappingAngle', 'SetBrightness',
           'SetDPIColor', 'SetDPIStageEnabled', 'SetLiftHeight', 'SetMotionSync', 'SetRippleControl', 'SetSleep', 'SetSurfacePreset', 'Stop',
           'StopDirty', 'UpdateActiveDPI', 'UpdateDeviceKeyAssignment', 'UpdatePollingRate']

RECEIVER = {
    'product': 'CORSAIR SABRE v3 PRO WIRELESS USB Receiver', 'serial': RX_SERIAL,
    'Product': 'CORSAIR SABRE v3 PRO WIRELESS USB Receiver', 'Serial': RX_SERIAL, 'Firmware': '1.2.1',
    'PollingRate': 1000, 'MouseConnected': True, 'MouseSerial': SERIAL, 'IsReceiver': True,
    'Template': 'sabrev3pro.html', 'ProductId': 11074,
}

_live = {}   # the mouse devserver.py serves (write() changes it in place)


def build():
    _live.clear()
    _live.update(copy.deepcopy(MOUSE))
    return {SERIAL: ('mouse', METHODS, _live, {}),
            RX_SERIAL: ('dongle', ['GetDeviceTemplate', 'Stop', 'StopDirty'], copy.deepcopy(RECEIVER), {})}


def reset():
    """/__reset: the mouse as it was at the start (same object, devserver.py keeps a reference to it)"""
    _live.clear()
    _live.update(copy.deepcopy(MOUSE))


# ---- the answers and checks of the backend ----------------------------------------------------------------------------
MESSAGES = {
    'invalid': 'Unable to validate request', 'saved': 'Setting saved', 'failed': 'Unable to change the setting',
    'unsupported': 'This mouse does not support this setting', 'badvalue': 'The value is not valid for this setting',
    'stage': 'At least one DPI stage must stay enabled', 'left': 'At least one button must keep the left click',
    'asaved': 'Button assignment saved in the mouse', 'afailed': 'Unable to save the button assignment',
    'text': 'The text must have 1 to 900 characters: printable ASCII characters and line breaks only',
}
DEFAULT_DPI = [400, 800, 1200, 1600, 2000, 400]
DEFAULT_COLORS = [(255, 0, 0), (0, 0, 255), (0, 255, 0), (255, 255, 0), (128, 0, 128), (255, 255, 255)]
SNIPER_BIT = 1 << 31
BTN_LEFT = 91          # inputmanager.BtnLeft: assignment type 9 with this value is a left click
BUTTON_KEYS = (1, 2, 4, 8, 16)
TYPES = (1, 2, 3, 4, 8, 9, 10, 24, 25)
WITH_VALUE = (1, 3, 9, 10)


def _answer(status, key):
    return {'code': 200, 'status': status, 'message': MESSAGES[key]}


def _is_int(v, lo, hi):
    return type(v) is int and lo <= v <= hi


def _fields(value, names, required):
    """a value object without unknown fields; None when it is none"""
    if not isinstance(value, dict) or set(value) - set(names) or any(r not in value for r in required):
        return None
    return value


def _check(key, value):
    """strict check of a setting value (the same rules as parseSabreSetting); returns the normalised value or raises ValueError"""
    ints = {'liftHeight': (2, 4), 'angleSnappingAngle': (0, 90), 'surfacePreset': (0, 5), 'brightness': (0, 100)}
    bools = ('angleSnapping', 'motionSync', 'rippleControl')
    if key in ints:
        if not _is_int(value, *ints[key]): raise ValueError
        return value
    if key in bools:
        if type(value) is not bool: raise ValueError
        return value
    if key == 'sleep':
        v = _fields(value, ('enabled', 'minutes'), ('enabled',))
        if v is None or type(v['enabled']) is not bool: raise ValueError
        if v['enabled']:
            if not _is_int(v.get('minutes'), 1, 999): raise ValueError
            return {'enabled': True, 'minutes': v['minutes']}
        if 'minutes' in v and not _is_int(v['minutes'], 0, 999): raise ValueError
        return {'enabled': False, 'minutes': 0}
    if key == 'dpiStageEnabled':
        v = _fields(value, ('stage', 'enabled'), ('stage', 'enabled'))
        if v is None or not _is_int(v['stage'], 0, 5) or type(v['enabled']) is not bool: raise ValueError
        return v
    if key == 'dpiColor':
        v = _fields(value, ('stage', 'red', 'green', 'blue'), ('stage', 'red', 'green', 'blue'))
        if v is None or not _is_int(v['stage'], 0, 5) or not all(_is_int(v[c], 0, 255) for c in ('red', 'green', 'blue')): raise ValueError
        return v
    if key == 'dpiReset':
        if value is not None: raise ValueError
        return None
    raise ValueError


def _rebuild_dpi(mem, mask, active, values=None):
    """DPI fields of the device after a change of the stage mask / active stage / values (the same as Device.apply and
    profileFrom do); mem is the devserver's overlay of the DeviceProfile, which the generic /api/mouse/* fake writes use"""
    cur = (mem or {}).get('Profiles') or _live['DeviceProfile']['Profiles']
    dpi = list(values) if values else [cur[str(s)]['Value'] if str(s) in cur else _live['DPI'][s] for s in range(6)]
    stages = [s for s in range(5) if mask & (1 << s)]
    profiles = {str(s): _stage('Stage %d' % (s + 1), dpi[s]) for s in stages}
    profiles['5'] = _stage('Sniper', dpi[5], True)
    _live.update({'DPI': dpi, 'DPIEnableMask': mask, 'DPIStages': stages, 'DPISniperEnabled': bool(mask & SNIPER_BIT), 'ActiveDPI': active})
    _live['DeviceProfile'].update({'Profile': active, 'Profiles': profiles})
    if mem is not None:
        mem['Profile'], mem['Profiles'] = active, copy.deepcopy(profiles)


def _setting(key, v, mem):
    s = _live['Settings']
    if key == 'liftHeight': s['LiftHeight'] = v
    elif key == 'angleSnapping': s['AngleSnapping'] = v
    elif key == 'angleSnappingAngle': s['AngleSnappingAngle'] = v
    elif key == 'surfacePreset': s['SurfacePreset'] = v
    elif key == 'motionSync': s['MotionSync'] = v
    elif key == 'rippleControl': s['RippleControl'] = v
    elif key == 'brightness': s['Brightness'] = (v + 5) // 10 * 10
    elif key == 'sleep':
        if _live.get('Wired'): return _answer(0, 'unsupported')
        s['SleepEnabled'] = v['enabled']
        if v['enabled']: s['SleepMinutes'] = v['minutes']
    elif key == 'dpiColor':
        s['DPIColors'][str(v['stage'])] = {'Red': v['red'], 'Green': v['green'], 'Blue': v['blue']}
    elif key == 'dpiStageEnabled':
        mask = _live['DPIEnableMask'] or (SNIPER_BIT | 0x1f)
        bit = SNIPER_BIT if v['stage'] == 5 else 1 << v['stage']
        mask = mask | bit if v['enabled'] else mask & ~bit
        if not mask & 0x1f: return _answer(0, 'stage')
        active = (mem or {}).get('Profile', _live['ActiveDPI'])   # the generic /api/mouse/activeDpi fake keeps it in the overlay
        if not v['enabled'] and v['stage'] < 5 and active == v['stage']:
            active = next(s for s in ((v['stage'] + i) % 5 for i in range(1, 6)) if mask & (1 << s))
        _rebuild_dpi(mem, mask, active)
    elif key == 'dpiReset':   # DPI values and the active stage only; colours and enabled stages stay
        mask = _live['DPIEnableMask']
        active = 2 if mask & 4 else next((st for st in range(5) if mask & (1 << st)), 0)
        _rebuild_dpi(mem, mask, active, DEFAULT_DPI)
    return _answer(1, 'saved')


def _left_click_remains(keys):
    return any((k['default'] and int(i) == 1) or (not k['default'] and k['actionType'] == 9 and k['actionCommand'] == BTN_LEFT)
               for i, k in keys.items())


def _assignment(req):
    key, a = req.get('keyIndex'), req.get('assignment')
    a_names = ('default', 'actionType', 'actionCommand', 'actionHold', 'text')
    if set(req) - {'deviceId', 'keyIndex', 'assignment'} or type(key) is not int or key not in BUTTON_KEYS or _fields(a, a_names, ()) is None:
        return _answer(0, 'invalid')
    default, typ, cmd, hold, text = (a.get('default', False), a.get('actionType', 0), a.get('actionCommand', 0), a.get('actionHold', False), a.get('text', ''))
    if type(default) is not bool or type(hold) is not bool or not isinstance(text, str) or not _is_int(typ, 0, 255) or not _is_int(cmd, 0, 65535):
        return _answer(0, 'invalid')
    if default:
        if typ or cmd or hold or text: return _answer(0, 'invalid')
        new = {'default': True, 'actionType': 0, 'actionCommand': 0, 'actionHold': False, 'isMacro': False, 'deviceId': ''}
    else:
        has_value = typ in WITH_VALUE
        if typ not in TYPES or (has_value and not cmd) or (not has_value and cmd) or (hold and typ != 10) or (text and typ != 25): return _answer(0, 'invalid')
        if typ == 25 and not (1 <= len(text) <= 900 and all(32 <= ord(c) <= 126 or c == '\n' for c in text)): return _answer(0, 'text')
        new = {'default': False, 'actionType': typ, 'actionCommand': cmd, 'actionHold': hold, 'isMacro': typ == 10, 'deviceId': text if typ == 25 else ''}
    keys = copy.deepcopy(_live['KeyAssignment'])
    keys[str(key)].update(new)
    if not _left_click_remains(keys): return _answer(0, 'left')
    _live['KeyAssignment'] = keys
    _live['KeyAssignmentForeign'] = {k: v for k, v in _live['KeyAssignmentForeign'].items() if k != str(key)}
    return _answer(1, 'asaved')


def write(path, req, mem=None):
    """applies a /api/ui/sabre/* request to the fake; returns the backend-shaped answer, None for another device.
    mem: the devserver's overlay of this mouse's DeviceProfile (kept in step for the DPI stage changes)"""
    if not isinstance(req, dict):
        return _answer(0, 'invalid')
    if req.get('deviceId') != SERIAL:
        return None
    if path == '/api/ui/sabre/setting':
        if set(req) - {'deviceId', 'key', 'value'}: return _answer(0, 'invalid')
        try:
            value = _check(req.get('key'), req.get('value'))
        except ValueError:
            return _answer(0, 'invalid')
        return _setting(req['key'], value, mem)
    if path == '/api/ui/sabre/assignment':
        return _assignment(req)
    return None
