"""Fake AVerMedia Live Gamer Ultra 2.1 (GC553G2) for devserver.py (DEVFAKES=1 and DEVFAKES=omega): the JSON exactly as
src/devices/gc553g2 marshals it (generated from the Go code with its emulated card), and the four endpoints of
src/server/modernui_capture.go (/api/ui/capture/read, /setting, /mode, /rgb) applied in memory with the same strict checks.
Nothing reaches any hardware.

Two more endpoints talk to the video device (V4L2) and do NOT interrupt the video, so they need no confirmation:
GET /api/ui/capture/video?deviceId=<serial> -> {status 1, data: {node, card, formats: [{fourcc, description, compressed, sizes: [{width,
height, fps: []}]}], controls: [{key, id, type, name, min, max, step, default, value, inactive, readOnly, menu?}]}} (largest size and
highest frame rate first, [] never null) and POST /api/ui/capture/control {deviceId, control: key, value: int} -> {status 1, message
"Setting saved", data: {control, value}} (value = what the driver reads back: integers are clamped to min / max / step). Both fail with
{status 0, message (plain English), data: {reason, node?}}, reason: permission | noCard | noNode | gone | busy | invalid | unsupported |
readOnly | stopped | unavailable | failed; the page translates by the reason.

Like the backend, the fake starts "never read": Capture, Edid.Table, Edid.Live and Last are null until the page asks, and
the values only come from an explicit read (/api/ui/capture/read) or from the verified result of a change. Every request
that talks to the card has to carry "interruptOk": true (and "restartOk": true for /mode), or it is refused. A read takes
a moment (the fake sleeps) and a restart takes longer, like the real card, so the page can show its waiting state.

/api/ui/capture/fake/state (fake only, the backend has no such endpoint) changes what the "card" reports, to look at the
other states of the page: {"video": false}  (the video device cannot be used: image controls and formats are refused, reason
"permission"; {"videoReason": "noNode"} picks another reason), {"controlsReadOnly": true}  (gamma is read only),
{"firmware": "1.0.9.0"}  (settings refused, USB mode not read), {"signal": false}  (no HDMI
signal), {"hdr": true}  (the receiver flags HDR), {"lighting": false}  (no LampArray), {"native": false}  (no lighting
presets), {"busy": true|false}, {"fail": true|false} (every card command fails), {"autoVrrRemembered": true}  (like after a
restart of OpenLinkHub that loaded the Automatic VRR memory: Capture holds only AutoVrr, nothing was read; false = null again).

Automatic VRR cannot be read from the card: like the backend the fake only knows what was set through /setting (key
autoVrr), shows it as Capture.AutoVrr {Value, Source: "set", At} and keeps it across reads. Lighting presets
(/rgb mode "effect") hand a static colour back to the card first, like the backend."""
import copy
import datetime
import threading
import time

SERIAL = 'capture-test'
SUPPORTED_FIRMWARE = '1.0.10.2'
READ_DELAY = 0.4       # seconds a read of the card takes in the fake
RESTART_DELAY = 2.5    # seconds a restart / re-enumeration takes in the fake

EDID_MODES = {'merge': 4, 'copy': 1, 'internal': 0}
HDMI_PRESETS = {'2.1-144': 0, '2.1-120': 1, '2.0': 2}
USB_MODES = {'4k60': 0, '4k144': 1}
VIDEO_NODE = '/dev/video0'
GAINS = {'hdmi': (-72, 30), 'headphones': (-50, 12), 'microphone': (-18, 52), 'controller': (-10000, 10000)}

# capture formats the card offers (V4L2): fourcc, description and, per size, the frame rates
def _sizes(table):
    return [{'width': w, 'height': h, 'fps': list(fps)} for (w, h), fps in table]


FORMATS = [
    {'fourcc': 'NV12', 'description': 'Y/UV 4:2:0', 'compressed': False, 'sizes': _sizes([
        ((3840, 2160), [60, 59.94, 50, 30, 29.97, 25, 24]), ((2560, 1440), [144, 120, 60, 59.94, 50, 30]),
        ((1920, 1080), [240, 144, 120, 60, 59.94, 50, 30, 29.97, 25, 24]), ((1280, 720), [120, 60, 59.94, 50, 30]),
        ((720, 576), [50, 25]), ((720, 480), [59.94, 29.97]), ((640, 480), [60, 30])])},
    {'fourcc': 'YUYV', 'description': 'YUYV 4:2:2', 'compressed': False, 'sizes': _sizes([
        ((3840, 2160), [30, 25, 24]), ((2560, 1440), [60, 50, 30]), ((1920, 1080), [120, 60, 50, 30]),
        ((1280, 720), [120, 60, 50, 30]), ((640, 480), [60, 30])])},
    {'fourcc': 'MJPG', 'description': 'Motion-JPEG', 'compressed': True, 'sizes': _sizes([
        ((3840, 2160), [60, 30]), ((2560, 1440), [144, 120, 60, 30]), ((1920, 1080), [240, 144, 120, 60, 30]),
        ((1280, 720), [120, 60, 30])])},
    {'fourcc': 'P010', 'description': 'Y/UV 4:2:0 (10 Bit)', 'compressed': False, 'sizes': _sizes([
        ((3840, 2160), [60, 30]), ((2560, 1440), [60, 30]), ((1920, 1080), [120, 60, 30])])},
]

# the image controls of the video device (the order of the backend): key, V4L2 id, type, the driver's name, range, default, menu
CONTROLS = [
    {'key': 'brightness', 'id': 9963776, 'type': 'integer', 'name': 'Brightness', 'min': -64, 'max': 64, 'step': 1, 'default': 0},
    {'key': 'contrast', 'id': 9963777, 'type': 'integer', 'name': 'Contrast', 'min': 0, 'max': 64, 'step': 1, 'default': 32},
    {'key': 'saturation', 'id': 9963778, 'type': 'integer', 'name': 'Saturation', 'min': 0, 'max': 128, 'step': 1, 'default': 64},
    {'key': 'hue', 'id': 9963779, 'type': 'integer', 'name': 'Hue', 'min': -40, 'max': 40, 'step': 1, 'default': 0},
    {'key': 'white_balance_automatic', 'id': 9963788, 'type': 'boolean', 'name': 'White Balance, Automatic', 'min': 0, 'max': 1, 'step': 1, 'default': 1},
    {'key': 'gamma', 'id': 9963792, 'type': 'integer', 'name': 'Gamma', 'min': 72, 'max': 500, 'step': 1, 'default': 100},
    {'key': 'power_line_frequency', 'id': 9963800, 'type': 'menu', 'name': 'Power Line Frequency', 'min': 0, 'max': 2, 'step': 1, 'default': 2,
     'menu': [{'value': 0, 'name': 'Disabled'}, {'value': 1, 'name': '50 Hz'}, {'value': 2, 'name': '60 Hz'}]},
    {'key': 'white_balance_temperature', 'id': 9963802, 'type': 'integer', 'name': 'White Balance Temperature', 'min': 2800, 'max': 6500, 'step': 10, 'default': 4600},
    {'key': 'sharpness', 'id': 9963803, 'type': 'integer', 'name': 'Sharpness', 'min': 0, 'max': 14, 'step': 1, 'default': 3},
    {'key': 'backlight_compensation', 'id': 9963804, 'type': 'integer', 'name': 'Backlight Compensation', 'min': 0, 'max': 2, 'step': 1, 'default': 1},
]
CONTROL_BY_KEY = {c['key']: c for c in CONTROLS}

NATIVE_EFFECTS = ['static', 'breathing', 'blinking', 'cycle', 'rainbow', 'rainbow-breath', 'comet', 'rainbow-comet', 'dancing-flash',
                  'rainbow-flash', 'wave', 'glowing-yoyo', 'starry-night', 'flashing', 'rainbow-wave']

METHODS = ['GetDeviceTemplate', 'MarshalJSON', 'ReadEdidLive', 'ReadEdidTable', 'ReadRgb', 'ReadStatus', 'SetAudioBitstream',
           'SetAudioGain', 'SetAutoVrr', 'SetEdidMode', 'SetHdcpDetection', 'SetHdmiPreset', 'SetHdrToSdr', 'SetRgbAutonomous',
           'SetRgbAnimation', 'SetRgbEffect', 'SetRgbStatic', 'SetCaptureFormat', 'SetUsbMode', 'Snapshot', 'Stop', 'StopDirty', 'UpdateRgbProfile', 'UpdateRgbProfileData']

# what the "card" holds: the values a read returns
CARD0 = {
    'format': {'width': 1920, 'height': 1080, 'fps': 60, 'fourcc': 'NV12'},
    'firmware': SUPPORTED_FIRMWARE, 'signal': True, 'hdr': False, 'lighting': True, 'native': True, 'busy': False, 'fail': False,
    'timing': {'Width': 3840, 'Height': 2160, 'RefreshHz': 119.88, 'Interlaced': False},
    'edidMode': 4, 'preset': 0, 'hdrToSdr': False, 'hdcp': True, 'nonPcm': False, 'usbIndex': 1,
    'gains': {'hdmi': 0, 'headphones': -6, 'microphone': 10, 'controller': -100},
    'audioFormat': 2, 'samplingRate': 7, 'address': 5,
    'video': True, 'videoReason': 'permission', 'controlsReadOnly': False, 'controls': {c['key']: c['default'] for c in CONTROLS},
}
_card = {}


def _timing(w, h, hz, interlaced=False):
    return {'Width': w, 'Height': h, 'RefreshHz': hz, 'Interlaced': interlaced}


def _audio(code, name, channels, rates, **more):
    d = {'FormatCode': code, 'Format': name, 'DescriptorHex': '', 'MaxChannels': channels, 'SampleRatesHz': rates}
    d.update(more)
    return d


# a sample table: 4K120 and HDR10 capable with AC-3 (shape of describeEdid in edid.go; the hex is only a placeholder)
def _edid_info(blocks=2, ac3=True):
    audio = [_audio(1, 'Linear PCM', 2, [32000, 44100, 48000], DescriptorHex='090707', SampleSizes=[16, 20, 24])]
    if ac3:
        audio.append(_audio(2, 'AC-3', 6, [32000, 44100, 48000], DescriptorHex='150750', MaxBitrateKbps=640))
    return {
        'Bytes': 128 * blocks, 'Sha256': '0' * 64, 'ExtensionBlocks': blocks - 1,
        'BaseDetailedTimings': [_timing(3840, 2160, 120), _timing(2560, 1440, 120)],
        'CtaDetailedTimings': [_timing(1920, 1080, 60)],
        'CtaVideoIds': [118, 117, 97, 96, 16, 4, 19],
        'CtaBasicAudio': True, 'AudioFormats': audio, 'Hex': '00ffffffffffff00' + '00' * (128 * blocks - 8),
    }


DEVICE = {
    'product': 'AVerMedia Live Gamer Ultra 2.1', 'serial': SERIAL,
    'Product': 'AVerMedia Live Gamer Ultra 2.1', 'Serial': SERIAL, 'Firmware': '',
    'ProductId': 54611, 'CaptureProductId': 9555, 'Template': 'gc553g2.html',
    'Capture': None,
    'Edid': {'Table': None, 'Live': None, 'ReadAt': ''},
    'Rgb': {'Available': True, 'Error': '', 'Lamps': 10, 'Kind': 4, 'MinUpdateUs': 33000, 'Mode': '', 'Color': '', 'Brightness': 0, 'UpdatedAt': '',
            'NativeAvailable': True, 'NativeError': '', 'NativeEffects': list(NATIVE_EFFECTS)},
    'Last': None, 'Busy': False, 'WriteFirmware': SUPPORTED_FIRMWARE,
    'EdidModes': list(EDID_MODES), 'HdmiPresets': list(HDMI_PRESETS), 'UsbModes': list(USB_MODES),
    'AudioGains': {k: {'Min': lo, 'Max': hi} for k, (lo, hi) in sorted(GAINS.items())},
    'FirmwareUpdateExternal': True, 'InterruptsVideo': True,
}

_live = {}       # the device JSON devserver.py serves (write() changes it in place)
_lock = threading.Lock()


def build():
    reset()
    return {SERIAL: ('capture', METHODS, _live, {})}


def reset():
    """/__reset: the card as it was at the start (same object, devserver.py keeps a reference to it)"""
    _live.clear()
    _live.update(copy.deepcopy(DEVICE))
    _card.clear()
    _card.update(copy.deepcopy(CARD0))


def _edid_name(code):
    return {v: n for n, v in EDID_MODES.items()}.get(code, '')


def _preset_name(code):
    """the preset of a code: codes 4 to 6 are the presets 0 to 2 in the second group, 3 is the HDMI 1.4 table"""
    if code == 3:
        return '1.4'
    return {v: n for n, v in HDMI_PRESETS.items()}.get(code % 4, '') if 0 <= code <= 6 else ''


def _flags_ok(req, names):
    """the flags are booleans (or left out)"""
    return all(req.get(f) is None or type(req.get(f)) is bool for f in names)


def _now():
    return datetime.datetime.now(datetime.timezone.utc).strftime('%Y-%m-%dT%H:%M:%SZ')


# ---- the answers and checks of the backend ----------------------------------------------------------------------------
MESSAGES = {
    'invalid': 'Unable to validate request', 'nodevice': 'Device does not exist',
    'interrupt': 'Confirm first that the video capture may be interrupted for a moment',
    'restart': 'Confirm first that the card may restart: video and audio are gone for several seconds',
    'firmware': 'Settings are only changed on firmware 1.0.10.2', 'busy': 'Another command to the card is still running',
    'unavailable': 'The capture card is not reachable', 'partial': 'The card was read, but some values could not be read',
    'read': 'Card status read', 'edid': 'EDID read', 'readfail': 'Unable to read the card',
    'saved': 'Setting saved', 'setfail': 'Unable to change the setting', 'mode': 'Mode changed, the card is back',
    'modefail': 'Unable to change the mode', 'rgbsaved': 'Lighting changed', 'rgbread': 'Lighting read',
    'rgbfail': 'Unable to change the lighting', 'rgbunavailable': 'The lighting of the card is not available',
    'effectunavailable': 'The lighting presets of the card are not available',
    'controlsaved': 'Setting saved', 'controlfail': 'Unable to change the control',
}
# what the video endpoints say when they fail: the driver's plain English; the page translates by the reason
VIDEO_REASONS = {
    'permission': 'Unable to open /dev/video0: permission denied', 'noCard': 'The capture card was not found',
    'noNode': 'The video device of the card is not there', 'gone': 'The video device of the card disappeared',
    'busy': 'The video device is busy', 'invalid': 'Unable to validate request', 'unsupported': 'The card does not have this control',
    'readOnly': 'The control is read only', 'stopped': 'The driver of the card is stopped', 'unavailable': 'The video device of the card is not available',
    'failed': 'Unable to change the control',
}


def _video_fail(reason, node=True):
    data = {'reason': reason}
    if node and reason in ('permission', 'noNode', 'gone'):
        data['node'] = VIDEO_NODE
    return {'code': 200, 'status': 0, 'message': VIDEO_REASONS[reason], 'data': data}


def _answer(status, key, data=True):
    out = {'code': 200, 'status': status, 'message': MESSAGES[key]}
    if data:
        out['data'] = copy.deepcopy(_live)
    return out


def _is_int(v, lo, hi):
    return type(v) is int and lo <= v <= hi


def _fields(value, names, required):
    if not isinstance(value, dict) or set(value) - set(names) or any(r not in value for r in required):
        return None
    return value


# ---- the card ---------------------------------------------------------------------------------------------------------
def _record(name, code, changed=False, detail=''):
    names = {1: 'ok', 2: 'failed', 3: 'interruptRequired', 4: 'restartRequired', 5: 'invalid', 6: 'firmware', 7: 'busy', 8: 'unavailable', 9: 'stopped', 10: 'partial'}
    _live['Last'] = {'Name': name, 'Code': code, 'Result': names[code], 'Changed': changed, 'Detail': detail, 'At': _now()}


def _capture():
    """the snapshot after a change: only what was changed shows, like Device.update"""
    c = _live['Capture']
    if c is None:
        c = _live['Capture'] = {'ReadAt': '', 'UpdatedAt': '', 'Firmware': '', 'WriteSupported': False, 'Usb': None, 'Hdmi': None, 'EdidMode': None,
                                'HdmiPreset': None, 'HdrToSdr': None, 'HdrMetadata': None, 'Audio': None, 'HdcpDetection': None, 'UsbMode': None,
                                'AutoVrr': None, 'Errors': {}}
    c['UpdatedAt'] = _now()
    return c


def _usb():
    return {'Port': '2-1', 'Bus': 2, 'Address': _card['address'], 'SpeedMbps': 10000, 'TenGbpsOrFaster': True, 'VideoDevice': '/dev/video0'}


def _full_read():
    k = _card
    c = {'ReadAt': _now(), 'UpdatedAt': '', 'Firmware': k['firmware'], 'WriteSupported': k['firmware'] == SUPPORTED_FIRMWARE, 'Usb': _usb(),
         'Hdmi': {'Stable': k['signal'], 'Timing': copy.deepcopy(k['timing']) if k['signal'] else None, 'HdrDetected': k['hdr'] if k['signal'] else None},
         'EdidMode': {'Code': k['edidMode'], 'Name': _edid_name(k['edidMode'])},
         'HdmiPreset': {'Code': k['preset'], 'Name': _preset_name(k['preset'])},
         'HdrToSdr': k['hdrToSdr'], 'HdrMetadata': None,
         'Audio': {'Gains': {n: {'Value': k['gains'][n], 'Min': GAINS[n][0], 'Max': GAINS[n][1]} for n in sorted(GAINS)},
                   'HdmiFormatCode': k['audioFormat'], 'HdmiSamplingRateCode': k['samplingRate'], 'NonPcmUsb': k['nonPcm']},
         'HdcpDetection': k['hdcp'], 'UsbMode': None, 'AutoVrr': (_live['Capture'] or {}).get('AutoVrr'), 'Errors': {}}
    if k['signal']:
        c['HdrMetadata'] = {'Bytes': 29, 'Hex': '87 01 1a 02 00' + ' 00' * 24, 'InputEotfCode': 2, 'InputEotf': 'PQ (SMPTE ST 2084)',
                            'StaticMetadataType': 0, 'MasteringValuesPresent': False}
    if k['firmware'] == SUPPORTED_FIRMWARE:
        c['UsbMode'] = {'Index': k['usbIndex'], 'Mode': '4k144' if k['usbIndex'] else '4k60'}
    else:
        c['Errors']['usbMode'] = 'settings are only written on firmware %s, this card has "%s"' % (SUPPORTED_FIRMWARE, k['firmware'])
    return c


def _guard(name, interrupt_ok, fail_key, restart_ok=True, restarts=False, delay=READ_DELAY):
    """the checks every card command goes through (Device.runCard): returns the answer when the command is refused or
    fails, None when it may go on"""
    if not interrupt_ok:
        return _answer(0, 'interrupt')
    if restarts and not restart_ok:
        return _answer(0, 'restart')
    if _card['busy']:
        return _answer(0, 'busy')
    time.sleep(delay)
    if _card['fail']:
        _record(name, 2, detail='the command to the card failed')
        return _answer(0, fail_key)
    return None


def _read(req):
    what = req.get('what')
    names = ('deviceId', 'interruptOk', 'what', 'preset')
    if set(req) - set(names) or what not in ('status', 'edidTable', 'edidLive') or not _flags_ok(req, ('interruptOk',)):
        return _answer(0, 'invalid', False)
    preset = req.get('preset')
    if preset is not None and (what != 'edidTable' or not _is_int(preset, 0, 6)):
        return _answer(0, 'invalid', False)
    if req.get('deviceId') != SERIAL:
        return _answer(0, 'nodevice', False)
    refused = _guard('read' + {'status': 'Status', 'edidTable': 'EdidTable', 'edidLive': 'EdidLive'}[what], req.get('interruptOk') is True, 'readfail')
    if refused is not None:
        return refused
    if what == 'status':
        _live['Capture'] = _full_read()
        _live['Firmware'] = _card['firmware']
        _record('readStatus', 1)
        return _answer(1, 'read')
    if what == 'edidTable':
        slot = _card['preset'] if preset is None else preset
        _live['Edid']['Table'] = {'Preset': slot, 'PresetName': _preset_name(slot), 'Info': _edid_info(2, ac3=slot not in (3, 6))}
        _live['Edid']['ReadAt'] = _now()
        _record('readEdidTable', 1, detail=_preset_name(slot))
        return _answer(1, 'edid')
    mode = _edid_name(_card['edidMode'])
    _live['Edid']['Live'] = {'Mode': mode, 'ModeCode': _card['edidMode'], 'Info': _edid_info(2, ac3=_card['edidMode'] != 4)}
    _live['Edid']['ReadAt'] = _now()
    _record('readEdidLive', 1, detail=mode)
    return _answer(1, 'edid')


def _switch(value):
    if type(value) is not bool: raise ValueError
    return value


def _check_setting(key, value):
    """strict check of a setting value (the same rules as parseCaptureSetting); returns the value or raises ValueError"""
    if key in ('hdrToSdr', 'audioBitstream', 'hdcpDetection', 'autoVrr'):
        return _switch(value)
    if key == 'edidMode':
        if not isinstance(value, str) or value not in EDID_MODES: raise ValueError
        return value
    if key == 'audioGain':
        v = _fields(value, ('channel', 'gain'), ('channel', 'gain'))
        if v is None or not isinstance(v['channel'], str) or v['channel'] not in GAINS or not _is_int(v['gain'], *GAINS[v['channel']]): raise ValueError
        return v
    raise ValueError


def _setting(req):
    if set(req) - {'deviceId', 'interruptOk', 'key', 'value'} or not _flags_ok(req, ('interruptOk',)):
        return _answer(0, 'invalid', False)
    try:
        value = _check_setting(req.get('key'), req.get('value'))
    except ValueError:
        return _answer(0, 'invalid', False)
    if req.get('deviceId') != SERIAL:
        return _answer(0, 'nodevice', False)
    key = req['key']
    refused = _guard(key, req.get('interruptOk') is True, 'setfail')
    if refused is not None:
        return refused
    k = _card
    if key == 'autoVrr':
        # no read command: the value is always written, only the acknowledgement is checked, and what was set is remembered
        if k['firmware'] != SUPPORTED_FIRMWARE:
            _record(key, 6, detail='settings are only written on firmware %s, this card has "%s"' % (SUPPORTED_FIRMWARE, k['firmware']))
            return _answer(0, 'firmware')
        c = _capture()
        c['Firmware'], c['WriteSupported'] = k['firmware'], True
        c['AutoVrr'] = {'Value': value, 'Source': 'set', 'At': _now()}
        _live['Firmware'] = k['firmware']
        _record(key, 1, False, '%s (acknowledged by the card, it cannot be read back)' % ('on' if value else 'off'))
        return _answer(1, 'saved')
    current = {'hdrToSdr': k['hdrToSdr'], 'audioBitstream': k['nonPcm'], 'hdcpDetection': k['hdcp'],
               'edidMode': _edid_name(k['edidMode']),
               'audioGain': k['gains'][value['channel']] if key == 'audioGain' else None}[key]
    target = value['gain'] if key == 'audioGain' else value
    changed = current != target
    if changed and k['firmware'] != SUPPORTED_FIRMWARE:
        _record(key, 6, detail='settings are only written on firmware %s, this card has "%s"' % (SUPPORTED_FIRMWARE, k['firmware']))
        return _answer(0, 'firmware')
    if key == 'hdrToSdr': k['hdrToSdr'] = target
    elif key == 'audioBitstream': k['nonPcm'] = target
    elif key == 'hdcpDetection': k['hdcp'] = target
    elif key == 'edidMode': k['edidMode'] = EDID_MODES[target]
    else: k['gains'][value['channel']] = target
    c = _capture()
    if changed:
        c['Firmware'], c['WriteSupported'] = k['firmware'], True
    if key == 'hdrToSdr': c['HdrToSdr'] = target
    elif key == 'hdcpDetection': c['HdcpDetection'] = target
    elif key == 'edidMode': c['EdidMode'] = {'Code': EDID_MODES[target], 'Name': target}
    else:
        audio = c['Audio'] = c['Audio'] or {'Gains': {}, 'HdmiFormatCode': None, 'HdmiSamplingRateCode': None, 'NonPcmUsb': None}
        if key == 'audioBitstream': audio['NonPcmUsb'] = target
        else: audio['Gains'][value['channel']] = {'Value': target, 'Min': GAINS[value['channel']][0], 'Max': GAINS[value['channel']][1]}
    if c['Firmware']: _live['Firmware'] = c['Firmware']
    _record(key, 1, changed, '%s -> %s' % (current, target) if key not in ('audioGain',) else '%s %s -> %s' % (value['channel'], current, target))
    return _answer(1, 'saved')


def _mode(req):
    names = {'deviceId', 'interruptOk', 'restartOk', 'key', 'value'}
    if set(req) - names or not _flags_ok(req, ('interruptOk', 'restartOk')):
        return _answer(0, 'invalid', False)
    key, value = req.get('key'), req.get('value')
    table = {'usbMode': USB_MODES, 'hdmiPreset': HDMI_PRESETS}.get(key)
    if table is None or not isinstance(value, str) or value not in table:
        return _answer(0, 'invalid', False)
    if req.get('deviceId') != SERIAL:
        return _answer(0, 'nodevice', False)
    refused = _guard(key, req.get('interruptOk') is True, 'modefail', req.get('restartOk') is True, restarts=True, delay=0.2)
    if refused is not None:
        return refused
    k = _card
    if key == 'usbMode':
        before, target = k['usbIndex'], USB_MODES[value]
        if k['firmware'] != SUPPORTED_FIRMWARE:
            _record(key, 6, detail='settings are only written on firmware %s, this card has "%s"' % (SUPPORTED_FIRMWARE, k['firmware']))
            return _answer(0, 'firmware')
        changed = before != target
        if changed:
            time.sleep(RESTART_DELAY)       # the card re-enumerates on the USB bus
            k['usbIndex'], k['address'] = target, k['address'] + 1
        c = _capture()
        c['Firmware'], c['WriteSupported'], c['UsbMode'] = k['firmware'], True, {'Index': k['usbIndex'], 'Mode': value}
        if changed: c['Usb'] = _usb()
        _record(key, 1, changed, '%s -> %s' % ('4k144' if before else '4k60', value))
        return _answer(1, 'mode')
    code = HDMI_PRESETS[value]
    previous = _preset_name(k['preset'])
    if previous == value:
        c = _capture()
        c['HdmiPreset'] = {'Code': k['preset'], 'Name': previous}
        _record(key, 1, False, '%s -> %s' % (previous, value))
        return _answer(1, 'mode')
    if k['firmware'] != SUPPORTED_FIRMWARE:
        _record(key, 6, detail='settings are only written on firmware %s, this card has "%s"' % (SUPPORTED_FIRMWARE, k['firmware']))
        return _answer(0, 'firmware')
    if previous in ('', '1.4'):
        _record(key, 2, detail='cannot determine the compatible HDMI preset group from code %d' % k['preset'])
        return _answer(0, 'modefail')
    time.sleep(RESTART_DELAY)               # the card restarts
    k['preset'] = code + (4 if k['preset'] >= 4 else 0)
    k['address'] += 1
    c = _capture()
    c['Firmware'], c['WriteSupported'] = k['firmware'], True
    c['HdmiPreset'] = {'Code': k['preset'], 'Name': value}
    c['Usb'] = _usb()
    _record(key, 1, True, '%s -> %s' % (previous, value))
    return _answer(1, 'mode')


def _rgb(req):
    if set(req) - {'deviceId', 'mode', 'color', 'brightness', 'effect', 'speed'}:
        return _answer(0, 'invalid', False)
    mode, color, brightness, effect = req.get('mode'), req.get('color', ''), req.get('brightness'), req.get('effect')
    speed = req.get('speed')
    if (mode not in ('effect', 'animated') and effect not in (None, '')) or (mode != 'animated' and speed is not None):
        return _answer(0, 'invalid', False)
    if mode in ('status', 'autonomous'):
        if color != '' or brightness is not None: return _answer(0, 'invalid', False)
    elif mode in ('static', 'animated'):
        ok = isinstance(color, str) and len(color) == 7 and color[0] == '#' and all(c in '0123456789abcdefABCDEF' for c in color[1:])
        if not ok or (brightness is not None and not _is_int(brightness, 0, 100)): return _answer(0, 'invalid', False)
        if mode == 'animated' and (effect == 'static' or effect not in NATIVE_EFFECTS or not _is_int(speed, 1, 100)):
            return _answer(0, 'invalid', False)
    elif mode == 'effect':
        if color != '' or brightness is not None or not isinstance(effect, str) or effect not in NATIVE_EFFECTS:
            return _answer(0, 'invalid', False)
    else:
        return _answer(0, 'invalid', False)
    if req.get('deviceId') != SERIAL:
        return _answer(0, 'nodevice', False)
    if mode == 'effect':
        if not _card['native']:
            return _answer(0, 'effectunavailable')
    elif not _card['lighting']:
        return _answer(0, 'rgbunavailable')
    if _card['fail'] and mode != 'status':
        return _answer(0, 'rgbfail')
    r = _live['Rgb']
    if mode == 'effect' and _card.get('failPreset'):
        if r['Mode'] == 'static' or r['Mode'].startswith('animated:'):
            r['Mode'], r['UpdatedAt'] = 'autonomous', _now()
        return _answer(0, 'rgbfail')
    if mode in ('static', 'animated'):
        r['Mode'] = 'animated:' + effect if mode == 'animated' else 'static'
        r['Color'], r['Brightness'], r['UpdatedAt'] = color.lower(), 100 if brightness is None else brightness, _now()
        if mode == 'animated':
            r['Speed'] = speed
    elif mode == 'autonomous':
        r['Mode'], r['UpdatedAt'] = 'autonomous', _now()
    elif mode == 'effect':
        # a static colour is handed back to the card first: the presets only show while the card runs its own lighting
        r['Mode'], r['UpdatedAt'] = 'native:' + effect, _now()
    return _answer(1, 'rgbread' if mode == 'status' else 'rgbsaved')


def _video_formats():
    formats = copy.deepcopy(FORMATS)
    if _card['usbIndex'] == USB_MODES['4k144']:
        mjpeg = next(f for f in formats if f['fourcc'] == 'MJPG')
        size = next(s for s in mjpeg['sizes'] if (s['width'], s['height']) == (3840, 2160))
        size['fps'] = [144, 120, 60]
    return formats


def video(device_id):
    """GET /api/ui/capture/video?deviceId=: capture formats and image controls of the video device (nothing is sent to the card)"""
    with _lock:
        if device_id != SERIAL:
            return _video_fail('noCard')
        if not _card['video']:
            return _video_fail(_card['videoReason'])
        controls = []
        for c in CONTROLS:
            item = copy.deepcopy(c)
            item['value'] = _card['controls'][c['key']]
            # the temperature does not apply while the white balance is automatic (V4L2 "inactive"); the fake still takes a value for it
            item['inactive'] = c['key'] == 'white_balance_temperature' and bool(_card['controls']['white_balance_automatic'])
            item['readOnly'] = bool(_card['controlsReadOnly'] and c['key'] == 'gamma')
            controls.append(item)
        return {'code': 200, 'status': 1, 'data': {'node': VIDEO_NODE, 'card': 'Live Gamer Ultra 2.1', 'formats': _video_formats(),
                                                   'controls': controls, 'current': _card['format'].copy()}}


def _set_format(req):
    keys = {'width', 'height', 'fps', 'fourcc'}
    if set(req) != keys | {'deviceId'} or type(req['width']) is not int or type(req['height']) is not int or type(req['fps']) not in (int, float):
        return _video_fail('invalid')
    if req['deviceId'] != SERIAL:
        return _video_fail('noCard')
    if not _card['video']:
        return _video_fail(_card['videoReason'])
    if _card['busy']:
        return _video_fail('busy')
    if _card['fail']:
        return _video_fail('failed')
    if not any(f['fourcc'] == req['fourcc'] and s['width'] == req['width'] and s['height'] == req['height']
               and any(abs(fps - req['fps']) < .05 for fps in s['fps']) for f in _video_formats() for s in f['sizes']):
        return _video_fail('invalid')
    _card['format'] = {k: req[k] for k in keys}
    return {'code': 200, 'status': 1, 'message': MESSAGES['controlsaved'], 'data': _card['format'].copy()}


def _control(req):
    """POST /api/ui/capture/control: the value is a whole number (0/1 for a switch, the menu value for a menu); like the backend
    integers are clamped to min / max / step and the value read back is answered"""
    if set(req) - {'deviceId', 'control', 'value'} or type(req.get('value')) is not int:
        return _video_fail('invalid')
    if req.get('deviceId') != SERIAL:
        return _video_fail('noCard')
    if not isinstance(req.get('control'), str) or req['control'] not in CONTROL_BY_KEY:
        return _video_fail('unsupported')
    c, v = CONTROL_BY_KEY[req['control']], req['value']
    if c.get('menu'):
        if v not in [m['value'] for m in c['menu']]:
            return _video_fail('invalid')
    else:
        v = min(max(v, c['min']), c['max'])
        v = min(c['min'] + round((v - c['min']) / c['step']) * c['step'], c['max'])
    if not _card['video']:
        return _video_fail(_card['videoReason'])
    if _card['controlsReadOnly'] and c['key'] == 'gamma':
        return _video_fail('readOnly')
    if _card['fail']:
        return _video_fail('failed')
    _card['controls'][c['key']] = v
    return {'code': 200, 'status': 1, 'message': MESSAGES['controlsaved'], 'data': {'control': c['key'], 'value': v}}


def _fake_state(req):
    """fake only: what the "card" reports"""
    allowed = {'firmware': str, 'video': bool, 'videoReason': str, 'controlsReadOnly': bool, 'signal': bool, 'hdr': bool, 'lighting': bool, 'native': bool, 'busy': bool, 'fail': bool, 'failPreset': bool, 'autoVrrRemembered': bool}
    for k, v in req.items():
        if k not in allowed or type(v) is not allowed[k] or (k == 'videoReason' and v not in VIDEO_REASONS):
            return {'code': 200, 'status': 0, 'message': MESSAGES['invalid']}
    _card.update({k: v for k, v in req.items() if k != 'autoVrrRemembered'})
    if 'autoVrrRemembered' in req:
        # OpenLinkHub was restarted after it had set Automatic VRR: the value is loaded from its memory file, the card was not read
        # (Capture holds only AutoVrr, ReadAt is empty); false = the card was never set by OpenLinkHub
        _live['Capture'] = None
        if req['autoVrrRemembered']:
            c = _capture()
            c['UpdatedAt'] = ''
            c['AutoVrr'] = {'Value': True, 'Source': 'set', 'At': _now()}
    if 'lighting' in req:
        _live['Rgb']['Available'] = req['lighting']
        _live['Rgb']['Error'] = '' if req['lighting'] else 'the HID device is not a recognized GC553G2 LampArray'
    if 'native' in req:
        r = _live['Rgb']
        r['NativeAvailable'] = req['native']
        r['NativeEffects'] = list(NATIVE_EFFECTS) if req['native'] else []
        r['NativeError'] = '' if req['native'] else 'no recognized GC553G2 lighting preset interface for this USB serial'
    if 'busy' in req:
        _live['Busy'] = req['busy']
    return {'code': 200, 'status': 1}


def write(path, req):
    """applies an /api/ui/capture/* request to the fake; returns the backend-shaped answer, None for another path"""
    if not isinstance(req, dict):
        return {'code': 200, 'status': 0, 'message': MESSAGES['invalid']}
    with _lock:
        if path == '/api/ui/capture/fake/state': return _fake_state(req)
        if path == '/api/ui/capture/read': return _read(req)
        if path == '/api/ui/capture/setting': return _setting(req)
        if path == '/api/ui/capture/mode': return _mode(req)
        if path == '/api/ui/capture/rgb': return _rgb(req)
        if path == '/api/ui/capture/control': return _control(req)
        if path == '/api/ui/capture/format': return _set_format(req)
    return None
