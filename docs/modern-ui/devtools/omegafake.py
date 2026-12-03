"""Fake SCUF OMEGA for DEVFAKES=1 (devserver.py): JSON shaped like src/devices/scufomega Device (Go field names, int map
keys as strings), with example values of a SCUF OMEGA. The /api/ui/omega/* writes are applied in
memory (write()), nothing reaches any hardware.

Also faked: the switch positions (ModeSwitch / OsSwitch and the flags derived from them, with the PlayStation lock on
the writes the controller ignores there), the receiver's polling rate (/api/ui/omega/receiver/polling) and the RF pairing
(/api/ui/omega/pairing: start -> STARTED, PAIRED after a few seconds; abort -> ABORTED). /api/ui/omega/fake/switches
(fake only, the backend has no such endpoint) moves the two switches: {"mode": 0|1|2, "os": 0|1}."""
import copy
import datetime
import threading

SERIAL = 'omega-test'
BUTTONS = list(range(30))
FIXED = {0, 15, 16, 17}   # PS, Create, Options, Profile: not remappable

# factory layout of a controller (profile 0): most buttons are stored as
# "gamepad target = itself", S1/S2 send L1/R1, the paddles face buttons, G2-G4 the PC audio functions
FACTORY = {**{b: b for b in range(1, 15)}, 18: 9, 19: 12, 20: 7, 21: 6, 22: 5, 23: 8, 25: 131, 26: 129, 27: 130, 29: 15}

# switch positions, names and the settings the controller ignores in PlayStation mode (src/devices/scufomega/modes.go)
MODE_NAMES = {'0': 'Wireless', '1': 'Wired', '2': 'Bluetooth'}
OS_NAMES = {'0': 'PC', '1': 'PlayStation'}
PS_LOCKED = ['lighting', 'touchpad', 'pollingRate', 'socd', 'receiverPollingRate']
PS_REMAPPABLE = {18, 19, 20, 21, 22, 23, 24, 28}
RX_RATES = {'0': '125 Hz', '1': '250 Hz', '2': '500 Hz', '3': '1000 Hz'}   # offered for the receiver
POLL_NAMES = {**RX_RATES, '4': '2000 Hz', '5': '4000 Hz', '6': '8000 Hz'}
PAIRING_NAMES = {'0': 'Started', '1': 'Paired', '2': 'Aborted', '3': 'Failed', '4': 'Timed out'}
PAIRING_TIMER = 4   # seconds from STARTED to PAIRED
MSG_INVALID = 'Unable to validate request'
MSG_PS = 'not available in PlayStation mode: the controller ignores this setting there'   # English fallback of txtOmegaPlayStationLocked
MSG_CONFIRM = 'pairing needs an explicit confirmation'                                    # txtOmegaPairNotConfirmed

def _now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()

def _assign(profile):
    a = {}
    for b in BUTTONS:
        if b in FIXED: continue
        t = FACTORY.get(b)
        a[str(b)] = {'Type': 1 if t else 0, 'Target': t or 0, 'Key': 0, 'Modifiers': [], 'Macro': []}
    if profile == 0:
        a['24'] = {'Type': 2, 'Target': 0, 'Key': 104, 'Modifiers': [224, 0, 0], 'Macro': []}    # G1 -> Ctrl+F13 (test value)
    return a

DEVICE = {
    'product': 'SCUF OMEGA', 'serial': SERIAL, 'Product': 'SCUF OMEGA', 'Serial': SERIAL,
    'Firmware': '1.4.37', 'Bootloader': '1.0.12', 'SecondaryFirmware': '2.1.8', 'BluetoothAddress': '',
    'BatteryLevel': 78, 'Charging': 0, 'ActiveProfile': 0, 'ProfileCount': 3, 'Brightness': 80,
    'Lighting': {str(p): {'Type': 1, 'Speed': 1, 'Direction': 0, 'Color': {'Red': 79, 'Green': 102, 'Blue': 232}, 'ColorMode': 0,
                          'Color1': {'Red': 0, 'Green': 0, 'Blue': 0}, 'Color2': {'Red': 0, 'Green': 0, 'Blue': 0}, 'Leds': list(range(11))} for p in range(3)},
    'EffectTypes': [0, 1, 2, 3, 4, 5, 6, 7], 'Leds': list(range(11)), 'Buttons': BUTTONS,
    'Remappable': [b for b in BUTTONS if b not in FIXED], 'MaxMacroEvents': 100,
    'KeyAssignments': {str(p): _assign(p) for p in range(3)},
    'PollingRate': 3, 'Sleep': {'Enabled': True, 'Timeout': 600}, 'SocdMode': 0, 'TouchpadEnabled': True,
    'StickSensitivity': {str(p): {str(s): {'Preset': 1, 'MinDeadzone': 6, 'MaxDeadzone': 4, 'AntiDeadzone': 0} for s in range(2)} for p in range(3)},
    'TriggerSensitivity': {str(p): {str(s): {'Preset': 1, 'MinDeadzone': 3, 'MaxDeadzone': 5, 'AntiDeadzone': 0} for s in range(2)} for p in range(3)},
    'StickSettings': {str(p): {str(s): {'Shape': 0, 'SampleRate': 1, 'Resolution': 2, 'AntiDrift': False, 'AntiDriftTimer': 0, 'InvertX': False, 'InvertY': False} for s in range(2)} for p in range(3)},
    'TriggerSettings': {str(p): {str(s): {'SampleRate': 1, 'Resolution': 2, 'ActuationPoint': 10} for s in range(2)} for p in range(3)},
    'StickCurves': None, 'TriggerCurves': None,
    'PredefinedStick': [{'Preset': 1, 'Points': [[0, 0], [100, 100]]}, {'Preset': 2, 'Points': [[0, 0], [20, 35], [40, 45], [60, 55], [80, 70], [100, 100]]},
                        {'Preset': 3, 'Points': [[0, 0], [20, 5], [40, 15], [60, 30], [80, 60], [100, 100]]}, {'Preset': 4, 'Points': [[0, 0], [20, 40], [40, 70], [60, 85], [80, 95], [100, 100]]}],
    'PredefinedTrigger': [{'Preset': 1, 'Points': [[0, 0], [100, 100]]}, {'Preset': 2, 'Points': [[0, 0], [30, 40], [70, 65], [100, 100]]},
                          {'Preset': 3, 'Points': [[0, 0], [50, 20], [80, 55], [100, 100]]}, {'Preset': 4, 'Points': [[0, 0], [20, 50], [50, 85], [100, 100]]}],
    'Calibration': None,
    'AudioIo': {'OutputPresent': True, 'InputPresent': True}, 'Sidetone': {'Level': 40, 'Muted': False}, 'InternalMic': {'Level': 70, 'Muted': False},
    # switch positions (-1 = not read), the flags derived from them, the receiver's polling rate, the RF pairing, the reset hint
    'ModeSwitch': 0, 'OsSwitch': 0, 'PlayStationMode': False, 'BleMode': False, 'PlayStationLocked': [],
    'ReceiverPollingRate': 3,
    'Pairing': {'Type': 255, 'State': -1, 'Since': '0001-01-01T00:00:00Z'}, 'PairingSupported': None,
    'FactoryResetExternal': True, 'ResetHintKey': 'txtOmegaResetExternal',
    'Names': {'ModeSwitchPositions': MODE_NAMES, 'OsSwitchPositions': OS_NAMES, 'PollingRates': POLL_NAMES,
              'ReceiverPollingRates': RX_RATES, 'PairingStates': PAIRING_NAMES},
    'Connected': True, 'Wired': False, 'IsReceiver': False, 'VibrationMotors': True,
    'Template': 'scufomega.html', 'DeviceProfile': {'Active': True}, 'ProductId': 14890,
}
METHODS = ['AbortPairing', 'ChangeDeviceBrightnessValue', 'Locked', 'PairingStatus', 'RefreshPairing', 'SetActiveProfile', 'SetKeyAssignment',
           'SetLightingEffect', 'SetReceiverPollingRate', 'SetSetting', 'StartPairing']

# the wireless receiver (dongle) the controller is connected through
RX_SERIAL = 'omega-rx'
RECEIVER = {
    'product': 'SCUF OMEGA WIRELESS RECEIVER', 'serial': RX_SERIAL, 'Product': 'SCUF OMEGA WIRELESS RECEIVER', 'Serial': RX_SERIAL,
    'Firmware': '2.18.434', 'SecondaryFirmware': '1.2.7', 'ControllerConnected': True, 'ControllerSerial': SERIAL,
    'PollingRate': 3,
    'IsReceiver': True, 'Template': 'scufomega.html', 'ProductId': 14890,
}

def build():
    return {SERIAL: ('controller', METHODS, DEVICE, {}), RX_SERIAL: ('dongle', ['SetPollingRate'], RECEIVER, {})}

def _apply_switches():
    """derives the flags from the switch positions, like Device.applySwitchFlags"""
    DEVICE['PlayStationMode'] = DEVICE['OsSwitch'] == 1
    DEVICE['BleMode'] = DEVICE['ModeSwitch'] == 2
    DEVICE['PlayStationLocked'] = list(PS_LOCKED) if DEVICE['PlayStationMode'] else []
    DEVICE['Remappable'] = [b for b in BUTTONS if b not in FIXED and (not DEVICE['PlayStationMode'] or b in PS_REMAPPABLE)]

def _locked(kind):
    """the refusal of a write the controller ignores in PlayStation mode, or None (Device.Locked)"""
    kind = 'lighting' if kind == 'brightness' else kind
    if DEVICE['PlayStationMode'] and kind in PS_LOCKED:
        return {'code': 200, 'status': 0, 'message': MSG_PS}
    return None

def _int(v):
    """v as int, or None when it is not a whole number (a bool is not)"""
    return v if isinstance(v, int) and not isinstance(v, bool) else None

def _pairing(req):
    """/api/ui/omega/pairing: start needs confirm == true, abort needs none, state only reads"""
    a = req.get('action')
    if a not in ('start', 'abort', 'state'): return {'code': 200, 'status': 0, 'message': MSG_INVALID}
    if a == 'start' and req.get('confirm') is not True: return {'code': 200, 'status': 0, 'message': MSG_CONFIRM}
    if req.get('deviceId') not in (SERIAL, RX_SERIAL): return None
    p = DEVICE['Pairing']
    if a == 'start':
        DEVICE['Pairing'] = p = {'Type': 0, 'State': 0, 'Since': _now()}
        DEVICE['PairingSupported'] = True
        def done(since=p['Since']):   # nothing else happened in the meantime
            if DEVICE['Pairing'].get('Since') == since and DEVICE['Pairing']['State'] == 0:
                DEVICE['Pairing'] = {'Type': 0, 'State': 1, 'Since': _now()}
        threading.Timer(PAIRING_TIMER, done).start()
    elif a == 'abort' and p['State'] == 0:
        DEVICE['Pairing'] = p = {'Type': 0, 'State': 2, 'Since': _now()}
    return {'code': 200, 'status': 1, 'data': p}

def write(path, req):
    """applies an /api/ui/omega/* request to the fake; returns the backend-shaped answer"""
    if path == '/api/ui/omega/pairing':
        return _pairing(req)
    if path == '/api/ui/omega/receiver/polling':   # the controller's or the receiver's id
        rate = _int(req.get('rate'))
        if rate is None or str(rate) not in RX_RATES: return {'code': 200, 'status': 0, 'message': MSG_INVALID}
        if req.get('deviceId') not in (SERIAL, RX_SERIAL): return None
        # like the backend: refused while the linked controller is in PlayStation mode
        refused = _locked('receiverPollingRate')
        if refused: return refused
        DEVICE['ReceiverPollingRate'] = RECEIVER['PollingRate'] = rate
        return {'code': 200, 'status': 1}
    if path == '/api/ui/omega/fake/switches':      # fake only: move the two switches of the controller
        mode, os_ = _int(req.get('mode', DEVICE['ModeSwitch'])), _int(req.get('os', DEVICE['OsSwitch']))
        if mode not in (0, 1, 2) or os_ not in (0, 1): return {'code': 200, 'status': 0, 'message': MSG_INVALID}
        DEVICE['ModeSwitch'], DEVICE['OsSwitch'] = mode, os_
        _apply_switches()
        return {'code': 200, 'status': 1}
    if req.get('deviceId') != SERIAL:
        return None
    if path == '/api/ui/omega/profile':
        p = int(req.get('profile', -1))
        if not 0 <= p < DEVICE['ProfileCount']: return {'code': 200, 'status': 0, 'message': 'Unable to validate request'}
        DEVICE['ActiveProfile'] = p
        return {'code': 200, 'status': 1}
    if path == '/api/ui/omega/remap':
        b, p, a = int(req.get('button', -1)), int(req.get('profile', -1)), req.get('assignment') or {}
        kind, target = int(a.get('Type', 0)), int(a.get('Target', 0))
        if DEVICE['PlayStationMode'] and (b not in PS_REMAPPABLE or not (kind == 0 or (kind == 1 and 1 <= target <= 14))):
            return {'code': 200, 'status': 0, 'message': MSG_PS}
        if b not in DEVICE['Remappable'] or not 0 <= p < DEVICE['ProfileCount']: return {'code': 200, 'status': 0, 'message': 'Unable to validate request'}
        mods = [int(m) for m in (a.get('Modifiers') or [])][:3]
        DEVICE['KeyAssignments'][str(p)][str(b)] = {'Type': kind, 'Target': target, 'Key': int(a.get('Key', 0)),
                                                     'Modifiers': (mods + [0, 0, 0])[:3] if a.get('Type') == 2 else None, 'Macro': copy.deepcopy(a.get('Macro'))}
        return {'code': 200, 'status': 1}
    if path == '/api/ui/omega/lighting':
        if _locked('lighting'): return _locked('lighting')
        p = int(req.get('profile', -1))
        if not 0 <= p < DEVICE['ProfileCount']: return {'code': 200, 'status': 0, 'message': 'Unable to validate request'}
        DEVICE['Lighting'][str(p)] = copy.deepcopy(req.get('effect') or {})
        return {'code': 200, 'status': 1}
    if path == '/api/brightness/gradual':
        if _locked('brightness'): return _locked('brightness')
        DEVICE['Brightness'] = int(req.get('brightness', 0)); return {'code': 200, 'status': 1}
    if path == '/api/ui/omega/setting':
        k, p, side, v = req.get('setting'), str(req.get('profile', 0)), str(req.get('side', 0)), req.get('value')
        if _locked(k): return _locked(k)
        top = {'pollingRate': 'PollingRate', 'socd': 'SocdMode', 'sleep': 'Sleep', 'touchpad': 'TouchpadEnabled'}
        per = {'stickSensitivity': 'StickSensitivity', 'triggerSensitivity': 'TriggerSensitivity', 'stickSettings': 'StickSettings',
               'triggerSettings': 'TriggerSettings', 'stickCurve': 'StickCurves', 'triggerCurve': 'TriggerCurves'}
        if k in top: DEVICE[top[k]] = v
        elif k in per:
            if k.endswith('Sensitivity') and any(not 0 <= int(v.get(x, 0)) <= 100 for x in ('MinDeadzone', 'MaxDeadzone', 'AntiDeadzone')):
                return {'code': 200, 'status': 0, 'message': 'Unable to validate request'}
            DEVICE[per[k]] = DEVICE.get(per[k]) or {}
            DEVICE[per[k]].setdefault(p, {})[side] = v
        else: return {'code': 200, 'status': 0, 'message': 'Unable to validate request'}
        return {'code': 200, 'status': 1}
    if path == '/api/ui/omega/calibration':   # a step "measures" for 3 seconds, then reports done
        import threading, datetime
        a = req.get('action')
        now = lambda: datetime.datetime.now(datetime.timezone.utc).isoformat()
        if a == 'start':
            DEVICE['Calibration'] = {'Step': int(req.get('step', 0)), 'Status': 0, 'SubStep': 0, 'Applied': None, 'Time': now()}
            def done(step=int(req.get('step', 0))):
                c = DEVICE.get('Calibration')
                if c and c['Step'] == step and c['Status'] == 0: c.update({'Status': 1, 'Time': now()})
            threading.Timer(3, done).start()
        elif a == 'abort': DEVICE['Calibration'] = {'Step': 255, 'Status': 0, 'SubStep': 0, 'Applied': None, 'Time': now()}
        elif a == 'apply': (DEVICE.get('Calibration') or {}).update({'Applied': req.get('inputs'), 'Time': now()})
        return {'code': 200, 'status': 1}
    return {'code': 200, 'status': 0, 'message': '[Test] nicht emuliert'}
