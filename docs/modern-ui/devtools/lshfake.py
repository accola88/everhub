"""Fake iCUE LINK System Hub for the devserver (DEVFAKES=1), shaped like GET /api/devices/<serial> of src/devices/lsh/lsh.go.

The real test hub of the person has only fans and one AIO pump. This fake carries everything else the driver can report,
so the cooling pages can be operated against it:
  - an AIO pump with a VRM cooler module (HasVrmCooler / VrmCoolerChannelId, own channel with IsVrmCooler)
  - an XD5 ELITE pump while two XD5 LCDs exist (XD5LCDs 2, DeviceProfile.LCDDevices)
  - two LINK adapters: one with "2x QX Series Fans" (SubDevices, SubDeviceRGBProfiles), one without an adapter type
  - an HX1000i PSU on the hub (Volts / Amps / Watts rails, PowerOut)
  - a light-only device (XG7 RGB)
Writes of the hub-only calls (/api/hub/linkAdapter, /api/color/linkAdapter[/bulk], /api/lcd/device, sub device
override / per-LED data) are kept in memory by write() on top of what the devserver already remembers (T). Nothing talks to hardware.
"""
import copy, json, os

SERIAL = 'test-lsh'
LCD_PRODUCT = 'iCUE LINK XD5 LCD'
LCD_SERIALS = ['XD5LCD0000001', 'XD5LCD0000002']      # the list of GET /api/ui/lcd/devices (lcd.GetLcdDevices without AIO LCDs)
MESSAGES = {}


def _msg(repo, key):
    if not MESSAGES:
        try: MESSAGES.update(json.load(open(os.path.join(repo, 'database/language/en_US.json'), encoding='utf-8'))['values'])
        except Exception: pass
    return MESSAGES.get(key, key)


def _col(r, g, b): return {'red': r, 'green': g, 'blue': b, 'brightness': 1, 'position': 0, 'temperature': 0, 'Hex': ''}


def _adapters(repo):
    """database/external/linkadapter.json the way Go encodes []LinkAdapter (no json tags: Index, Name, Total, Command, Devices)"""
    out = []
    for x in json.load(open(os.path.join(repo, 'database/external/linkadapter.json'), encoding='utf-8')):
        devs = {k: {'Index': 0, 'Name': v['name'], 'Total': v['total'], 'Command': 0, 'Devices': None} for k, v in (x.get('devices') or {}).items()} or None
        out.append({'Index': x['index'], 'Name': x['name'], 'Total': x['total'], 'Command': x.get('command', 0), 'Devices': devs})
    return out


def _chan(cid, name, desc, **kw):
    c = {'channelId': cid, 'type': 1, 'deviceId': f'0{cid}00000000000000000000F0F0', 'name': name, 'rpm': 0, 'vrmRpm': 0, 'temperature': 0, 'temperatureString': '',
         'description': desc, 'profile': 'Normal', 'vrmProfile': '', 'rgb': 'static', 'label': 'Set Label', 'probeId': 0, 'minTemp': 0, 'maxTemp': 60, 'portId': 0,
         'volts': None, 'amps': None, 'watts': None, 'powerOut': 0, 'powerOutString': '', 'VrmCoolerChannelId': 0, 'VrmCoolerDeviceId': '', 'HasVrmCooler': False,
         'IsVrmCooler': False, 'IsTemperatureProbe': False, 'IsLinkAdapter': False, 'IsCommanderDuo': False, 'IsPSU': False, 'IsCpuBlock': False, 'HasSpeed': False,
         'HasTemps': True, 'AIO': False, 'Position': 0, 'ExternalAdapter': 0, 'LCDSerial': '', 'SubDevices': {}, 'DeviceCode': 20, 'TitanAIO': False,
         'TimewarpCapable': False, 'IsV2Device': False}
    c.update(kw)
    if c['temperature']: c['temperatureString'] = f"{c['temperature']:.1f} °C"
    return c


def _rail(name, value): return {'Name': name, 'Value': value, 'ValueString': f'{value:.2f}'}


def build(repo, fk):
    """-> {serial: (category, methods, device json, hidden channel fields)} like fakes.build()"""
    import re
    adapters = _adapters(repo)
    by_index = {a['Index']: a for a in adapters}
    two_qx = by_index[12]
    volts, amps = [3.31, 5.02, 12.05], [1.2, 2.1, 15.2]
    chans = [
        _chan(1, 'iCUE LINK QX RGB', 'Fan', rpm=1180, temperature=29.4, HasSpeed=True, IsTemperatureProbe=True, TimewarpCapable=True),
        _chan(2, 'iCUE LINK QX RGB', 'Fan', rpm=1195, temperature=29.9, HasSpeed=True, IsTemperatureProbe=True, TimewarpCapable=True),
        _chan(3, 'iCUE LINK H150i LCD', 'AIO', type=7, rpm=2250, temperature=31.5, HasSpeed=True, AIO=True, HasVrmCooler=True, VrmCoolerChannelId=5, VrmCoolerDeviceId='0500000000000000000000F0F0',
              vrmRpm=1650, vrmProfile='Normal'),
        _chan(4, 'iCUE LINK XD5 ELITE', 'Pump/Res', type=3, rpm=2100, temperature=30.2, HasSpeed=True, IsTemperatureProbe=True, LCDSerial=LCD_SERIALS[0]),
        _chan(5, 'VRM Cooler Module', 'Fan', type=16, rpm=1650, HasSpeed=True, HasTemps=False, IsVrmCooler=True),
        _chan(6, 'iCUE LINK ADAPTER', 'Adapter', type=5, HasTemps=False, IsLinkAdapter=True, ExternalAdapter=12, SubDevices=copy.deepcopy(two_qx['Devices'])),
        _chan(7, 'iCUE LINK ADAPTER', 'Adapter', type=5, HasTemps=False, IsLinkAdapter=True, ExternalAdapter=0, SubDevices={}),
        _chan(8, 'iCUE LINK HX1000i', 'PSU', type=11, rpm=640, temperature=38.4, HasSpeed=True, IsTemperatureProbe=True, IsPSU=True, profile='HX1000i',
              volts={str(i): _rail('Volts', v) for i, v in enumerate(volts)}, amps={str(i): _rail('Amps', a) for i, a in enumerate(amps)},
              watts={str(i): _rail('Watts', round(v * a, 2)) for i, (v, a) in enumerate(zip(volts, amps))},
              powerOut=round(sum(v * a for v, a in zip(volts, amps)), 2), powerOutString=f'{sum(v * a for v, a in zip(volts, amps)):.2f}'),
        _chan(9, 'iCUE LINK XG7 RGB', 'Fan', type=13),
    ]
    leds = {1: 34, 2: 34, 3: 24, 4: 22, 5: 0, 6: 68, 7: 0, 8: 0, 9: 16}
    pump = {3: True, 4: True}
    hidden = {c['channelId']: {'LedChannels': leds[c['channelId']], **({'ContainsPump': True} if c['channelId'] in pump else {})} for c in chans}
    devices = {str(c['channelId']): c for c in chans}
    ids = [c['channelId'] for c in chans]

    def per_led(n, i=0): return {str(k): _col(0, 255, 255) for k in range(n)}
    rgb_per_led = {}
    for c in chans:
        k = c['channelId']
        if c['IsLinkAdapter']:
            subs = c['SubDevices'] or {}
            rgb_per_led[str(k)] = {str(s): per_led(v['Total']) for s, v in subs.items()} or {str(s): per_led(1) for s in range(6)}
        else:
            rgb_per_led[str(k)] = {'0': per_led(leds[k] or 1)}
    ovr = lambda: {'Enabled': False, 'RGBStartColor': _col(0, 255, 255), 'RGBEndColor': _col(0, 255, 255), 'RGBMiddleColor': _col(0, 0, 0), 'RgbModeSpeed': 3}
    rgb_override = {}
    for c in chans:
        k = c['channelId']
        rgb_override[str(k)] = {str(s): ovr() for s in (c['SubDevices'] or {})} if c['IsLinkAdapter'] and c['SubDevices'] else ({str(s): ovr() for s in range(6)} if c['IsLinkAdapter'] else {'0': ovr()})
    profile = {'Active': True, 'Path': '', 'Product': 'iCUE LINK System Hub', 'Serial': SERIAL, 'LCDMode': 0, 'LCDRotation': 0, 'Brightness': 0, 'BrightnessSlider': 70,
               'OriginalBrightness': 100, 'SpeedProfiles': {str(i): devices[str(i)]['profile'] for i in ids}, 'RGBProfiles': {str(i): 'static' for i in ids},
               'Labels': {str(i): 'Set Label' for i in ids}, 'RGBProbes': {str(i): 0 for i in ids}, 'MinTemps': {str(i): 0 for i in ids}, 'MaxTemps': {str(i): 60 for i in ids},
               'Positions': [f'item_{i}' for i in ids if i != 5], 'ExternalAdapter': {'6': 12, '7': 0},
               'LCDModes': {'3': 0, '4': 0}, 'LCDImages': {'3': '', '4': ''}, 'LCDRotations': {'3': 0, '4': 0}, 'LCDDevices': {'3': '', '4': LCD_SERIALS[0]},
               'LCDBrightness': {'3': 100, '4': 100}, 'CommanderDuoOverride': {}, 'MultiRGB': 'static', 'MultiProfile': 'Normal',
               'SubDeviceRGBProfiles': {'6': {'0': 'static', '1': 'static'}, '7': {str(s): 'static' for s in range(6)}}, 'RGBOverride': rgb_override, 'RGBPerLed': rgb_per_led,
               'OpenRGBIntegration': False, 'RGBCluster': False, 'RgbOff': False,
               'Timewarp': {str(i): {'Enabled': False, 'Color': {**_col(0, 255, 255), 'Hex': '#00FFFF'}, 'Direction': 1, 'Speed': 1} for i in (1, 2)}}
    modes = fk.RGB_ELITE
    d = {'Debug': False, 'manufacturer': 'Corsair', 'product': 'iCUE LINK System Hub', 'serial': SERIAL, 'path': '/dev/hidraw10', 'firmware': '4.1.656', 'aio': False,
         'devices': devices, 'userProfiles': {'default': {'Active': True}}, 'DeviceProfile': profile, 'OriginalProfile': copy.deepcopy(profile),
         'TemperatureProbes': [{'ChannelId': i, 'Name': devices[str(i)]['name'], 'Label': 'Set Label', 'Serial': SERIAL, 'Product': 'iCUE LINK System Hub'} for i in (1, 2, 3, 4, 8)],
         'Template': 'lsh.html', 'HasLCD': True, 'VendorId': 6940, 'ProductId': 3135, 'LCDModes': fk.LCD_MODES, 'LCDRotations': fk.ROT,
         'LCDBrightnessLevels': {'0': 'Off', '33': '33 %', '66': '66 %', '100': '100 %'}, 'Brightness': fk.BRIGHT,
         'RGBStrips': {'0': 'None', '1': '1x LS350 Aurora', '2': '2x LS350 Aurora'}, 'PortProtection': {'0': 238, '1': 180}, 'GlobalBrightness': 0, 'IsCritical': False,
         'FirmwareInternal': [4, 1, 656], 'CpuTemp': 0, 'GpuTemp': 0, 'XD5LCDs': len(LCD_SERIALS), 'Rgb': None, 'Exit': False, 'LCDImage': {},
         'LinkAdapter': adapters, 'HasLinkAdapter': True, 'LedDeviceTypeLength': 10, 'RGBModes': modes, 'Psu': True}
    src = open(os.path.join(repo, 'src/devices/lsh/lsh.go'), encoding='utf-8').read()
    methods = sorted(set(re.findall(r'^func \(d \*Device\) ([A-Z]\w*)\(', src, re.M)))
    return {SERIAL: ('cooling', methods, d, hidden)}


def led_count(d, ch, sub=0):
    """LEDs of a channel, or of one sub device of a LINK adapter"""
    c = (d.get('devices') or {}).get(str(ch)) or {}
    if c.get('IsLinkAdapter'):
        return int(((c.get('SubDevices') or {}).get(str(sub)) or {}).get('Total') or 1)
    return int((CHANNEL_LEDS.get(int(ch)) or 1))


CHANNEL_LEDS = {1: 34, 2: 34, 3: 24, 4: 22, 5: 0, 6: 68, 7: 0, 8: 0, 9: 16}


def led_overrides(T):
    """hidden LedChannels the test view changed (adapter type): {(serial, channel): leds}"""
    return {k: v['_led'] for k, v in T['chan'].items() if k[0] == SERIAL and '_led' in v}


def write(p, req, T, current, repo):
    """In-memory answers of the hub-only calls; None when the request is not one of them (the devserver handles it)."""
    if req.get('deviceId') != SERIAL: return None
    ok = lambda k: {'code': 200, 'status': 1, 'message': _msg(repo, k)}
    fail = lambda k: {'code': 200, 'status': 0, 'message': _msg(repo, k)}
    cur = current(SERIAL)
    prof = T['dev'].setdefault(SERIAL, {})
    chan = lambda ch: T['chan'].setdefault((SERIAL, str(ch)), {})
    devs = cur['devices']
    if p == '/api/hub/linkAdapter':
        ch, aid = req.get('channelId'), req.get('adapterId')
        c = devs.get(str(ch))
        if not c or not c.get('IsLinkAdapter'): return fail('txtUnableToChangeRgbStrip')
        ad = next((a for a in cur['LinkAdapter'] if a['Index'] == aid), None)
        if ad is None: return fail('txtNonExistingLinkAdapter')
        ext = copy.deepcopy(prof.get('ExternalAdapter') or cur['DeviceProfile'].get('ExternalAdapter') or {})
        sub = copy.deepcopy(prof.get('SubDeviceRGBProfiles') or cur['DeviceProfile'].get('SubDeviceRGBProfiles') or {})
        ext[str(ch)] = aid
        if aid == 0:
            chan(ch).update({'ExternalAdapter': 0, 'SubDevices': None, 'rgb': '', '_led': 0})
        else:
            subs = copy.deepcopy(ad['Devices'] or {})
            chan(ch).update({'ExternalAdapter': aid, 'SubDevices': subs, 'rgb': 'static', '_led': sum(v['Total'] for v in subs.values())})
            sub[str(ch)] = {k: 'static' for k in subs}
        prof['ExternalAdapter'] = ext; prof['SubDeviceRGBProfiles'] = sub
        return ok('txtLinkAdapterUpdated')
    if p in ('/api/color/linkAdapter', '/api/color/linkAdapter/bulk'):
        ch = req.get('channelId'); c = devs.get(str(ch))
        subs = copy.deepcopy(prof.get('SubDeviceRGBProfiles') or cur['DeviceProfile'].get('SubDeviceRGBProfiles') or {})
        if not c or not c.get('IsLinkAdapter') or not c.get('ExternalAdapter') or str(ch) not in subs: return fail('txtUnableToChangeRgbProfile')
        if not req.get('profile') or req['profile'] not in (cur.get('RGBModes') or []): return fail('txtUnableToChangeRgbProfile')
        if p.endswith('bulk'):
            subs[str(ch)] = {k: req['profile'] for k in subs[str(ch)]}
            chan(ch)['rgb'] = req['profile']
        else:
            if str(req.get('adapterId')) not in subs[str(ch)]: return fail('txtUnableToChangeRgbProfile')
            subs[str(ch)][str(req['adapterId'])] = req['profile']
        prof['SubDeviceRGBProfiles'] = subs
        return ok('txtDeviceRgbProfileChanged')
    if p == '/api/lcd/device':
        ch, ser = req.get('channelId'), req.get('lcdSerial')
        if not ser or not ser.isalnum(): return fail('txtNonExistingDevice')
        c = devs.get(str(ch))
        if not c or str(ch) not in (cur['DeviceProfile'].get('LCDDevices') or {}) or ser not in LCD_SERIALS: return fail('txtInvalidLcdDevice')
        lcds = copy.deepcopy(prof.get('LCDDevices') or cur['DeviceProfile'].get('LCDDevices') or {})
        lcds[str(ch)] = ser; prof['LCDDevices'] = lcds
        chan(ch)['LCDSerial'] = ser
        return ok('txtLcdDeviceChanged')
    if p == '/api/speed':
        # a speed profile on the VRM cooler also shows on the pump object (updateVrmCoolerProfile)
        c = devs.get(str(req.get('channelId')))
        if c and c.get('IsVrmCooler'):
            for k, v in devs.items():
                if v.get('AIO'): chan(k)['vrmProfile'] = req.get('profile')
        return None
    return None
