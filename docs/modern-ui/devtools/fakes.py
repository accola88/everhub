"""Fake devices for the read-only devserver (DEVFAKES=1).

Each fake follows the JSON that GET /api/devices/<serial> returns for the real driver (field names, tags,
untagged Go names, maps keyed by strings), the exported method list of the driver (so the UI picks the same
sections as for real hardware) and the hidden channel fields the backend reports via reflection
(/api/ui/devices: LedChannels, ContainsPump, PortId ...). Sources: src/devices/<driver>/<driver>.go.
Values jitter on every request so live updates can be measured. Nothing here talks to hardware.
"""
import copy, random

COL = lambda r, g, b: {'red': r, 'green': g, 'blue': b, 'brightness': 1, 'position': 0, 'temperature': 0, 'Hex': ''}
RGB_CC = 'arc circle circleshift colorpulse colorshift colorwarp cpu-temperature flickering gpu-temperature gradient liquid-temperature marquee nebula off rain rainbow pastelrainbow rotarystack rotator sequential spinner spiralrainbow pastelspiralrainbow static storm watercolor wave'.split()   # upstream 0.9.5 dropped "led" (cc has no per-LED data)
RGB_CCXT = 'arc circle circleshift colorpulse colorshift colorwarp cpu-temperature flickering gpu-temperature gradient marquee nebula off rain probe-temperature rainbow pastelrainbow rotarystack rotator sequential spinner spiralrainbow pastelspiralrainbow static storm watercolor wave'.split()
RGB_CPRO = 'arc circle circleshift colorpulse colorshift colorwarp cpu-temperature flickering gpu-temperature gradient off rain rainbow pastelrainbow rotator spinner static storm watercolor wave'.split()
RGB_LN = 'circle circleshift colorpulse colorshift colorwarp cpu-temperature flickering gpu-temperature gradient off rainbow pastelrainbow rotator spinner static storm watercolor wave'.split()
RGB_ELITE = 'arc circle circleshift colorpulse colorshift colorwarp cpu-temperature flickering gpu-temperature gradient led liquid-temperature off rain rainbow pastelrainbow rotator spinner spiralrainbow pastelspiralrainbow static storm watercolor wave'.split()
RGB_CONE = [m for m in RGB_ELITE if m not in ('arc', 'rain')]
RGB_LT = 'circle circleshift colorpulse colorshift colorwarp cpu-temperature flickering gpu-temperature gradient marquee nebula off rainbow pastelrainbow rotator sequential spinner static storm watercolor wave'.split()
LCD_MODES = {'0': 'Liquid Temperature', '1': 'Pump Speed', '2': 'CPU Temperature', '3': 'GPU Temperature', '4': 'Combined', '6': 'CPU / GPU Temp', '7': 'CPU / GPU Load',
             '8': 'CPU / GPU Load/Temp', '9': 'Time', '10': 'Image / GIF', '100': 'Arc', '101': 'Double Arc', '102': 'Animation', '103': 'Dots', '104': 'Fill'}
ROT = {'0': 'default', '1': '90 degrees', '2': '180 degrees', '3': '270 degrees'}
BRIGHT = {'0': 'RGB Profile', '1': '33 %', '2': '66 %', '3': '100 %'}
AMOUNT = lambda n, zero='No Device': {str(i): (zero if i == 0 else f'{i} Device' + ('s' if i > 1 else '')) for i in range(n + 1)}
EXT_CC = [{'Index': 0, 'Name': 'No Device', 'Total': 0, 'Command': 0}, {'Index': 1, 'Name': 'RGB Led Strip', 'Total': 10, 'Command': 1},
          {'Index': 2, 'Name': 'HD RGB Series Fan', 'Total': 12, 'Command': 4}, {'Index': 3, 'Name': 'LL RGB Series Fan', 'Total': 16, 'Command': 2},
          {'Index': 4, 'Name': 'ML PRO RGB Series Fan', 'Total': 4, 'Command': 3}, {'Index': 5, 'Name': 'QL RGB Series Fan', 'Total': 34, 'Command': 6},
          {'Index': 6, 'Name': '8-LED Series Fan', 'Total': 8, 'Command': 5}]
HW_MODES = {'0': 'Color Pulse', '1': 'Color Shift', '2': 'Color Wave', '3': 'Marquee', '4': 'Rainbow', '5': 'Rainbow Wave', '6': 'Sequential', '7': 'Strobing', '8': 'Visor'}


def chan(cid, name, desc, rpm=0, temp=0.0, **kw):
    c = {'channelId': cid, 'type': 0, 'deviceId': f'{desc}-{cid}', 'name': name, 'rpm': rpm, 'temperature': temp,
         'temperatureString': f'{temp:.1f} °C' if temp else '', 'description': desc, 'profile': 'Normal', 'rgb': 'static',
         'label': 'Set Label', 'HasSpeed': False, 'HasTemps': False, 'IsTemperatureProbe': False}
    c.update(kw)
    return c


def fan(cid, name, rpm, **kw): return chan(cid, name, 'Fan', rpm=rpm, HasSpeed=True, **kw)
def probe(cid, name, temp, **kw): return chan(cid, name, 'Probe', temp=temp, HasTemps=True, IsTemperatureProbe=True, profile='', rgb='', **kw)
def led(cid, name, **kw): return chan(cid, name, 'LED', profile='', **kw)


def base(product, serial, template, modes, extra_profile=None, **kw):
    prof = {'Active': True, 'Path': '', 'Product': product, 'Serial': serial, 'Brightness': 0, 'BrightnessSlider': 70, 'OriginalBrightness': 70,
            'RGBProfiles': {}, 'SpeedProfiles': {}, 'Labels': {}, 'RgbOff': False}
    prof.update(extra_profile or {})
    d = {'manufacturer': 'Corsair', 'product': product, 'serial': serial, 'path': '', 'firmware': '2.10.219', 'devices': {}, 'userProfiles': {'default': {'Active': True}},
         'DeviceProfile': prof, 'Template': template, 'HasLCD': False, 'CpuTemp': 0, 'GpuTemp': 0, 'Brightness': BRIGHT, 'Exit': False, 'RGBModes': modes}
    d.update(kw)
    return d


def devmap(*chs): return {str(c['channelId']): c for c in chs}


# serial -> (category, methods, device json, hidden channel fields {channelId: {...}})
def build():
    F = {}
    m = lambda s: sorted(s.split())

    # iCUE H150i RGB ELITE (elite): pump with pump modes, 3 fans, per-LED, override
    d = base('iCUE H150i RGB ELITE', 'test-elite', 'elite.html', RGB_ELITE, {'RGBOverride': {}, 'RGBPerLed': {}, 'OpenRGBIntegration': False, 'RGBCluster': False}, aio=True, ProductId=3127, fans=3, InvertRgb=True)
    d['devices'] = devmap(chan(0, 'Pump', 'Pump', 2150, 31.2, deviceId='Pump-0', PumpModes={'0': 'Quiet', '1': 'Normal', '2': 'Performance'}, HasSpeed=True, HasTemps=True, profile='Normal'),
                          *[fan(i, f'Fan {i}', 900 + i * 15, deviceId=f'Fan-{i}', type=1, PumpModes={}) for i in (1, 2, 3)])
    F['test-elite'] = ('cooling', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceTemplate GetRgbProfile GetRgbProfiles GetTemperatureProbes ProcessDeleteGradientColor ProcessGetLedData ProcessGetRgbOverride ProcessNewGradientColor ProcessSetLedData ProcessSetOpenRgbIntegration ProcessSetRgbCluster ProcessSetRgbOverride ResetSpeedProfiles SaveUserProfile SchedulerBrightness Stop StopDirty UpdateDeviceLabel UpdateDeviceMetrics UpdateDeviceSpeed UpdateRgbProfile UpdateRgbProfileData UpdateSpeedProfile'),
                       d, {0: {'LedChannels': 16, 'ContainsPump': True}, 1: {'LedChannels': 8}, 2: {'LedChannels': 8}, 3: {'LedChannels': 8}})

    # iCUE H60i RGB PRO XT (elite, product id 3120, new in upstream 0.9.5): pump with 16 LEDs, one fan without LEDs (FanLeds 0 in the driver table)
    d = base('iCUE H60i RGB PRO XT', 'test-h60i', 'elite.html', RGB_ELITE, {'RGBOverride': {}, 'RGBPerLed': {}, 'OpenRGBIntegration': False, 'RGBCluster': False}, aio=True, ProductId=3120, fans=1, InvertRgb=True)
    d['devices'] = devmap(chan(0, 'Pump', 'Pump', 2310, 30.6, deviceId='Pump-0', PumpModes={'0': 'Quiet', '1': 'Normal', '2': 'Performance'}, HasSpeed=True, HasTemps=True, profile='Normal'),
                          fan(1, 'Fan 1', 1040, deviceId='Fan-1', type=1, PumpModes={}))
    F['test-h60i'] = F['test-elite'][:2] + (d, {0: {'LedChannels': 16, 'ContainsPump': True}, 1: {'LedChannels': 0}})

    # H100i HYDRO (hydro): pump modes Quiet/Performance, one fan channel, static colour only
    d = base('H100i HYDRO', 'test-hydro', 'hydro.html', ['static'], aio=True, ProductId=3081, fans=1)
    d['devices'] = devmap(chan(0, 'Pump', 'Pump', 2040, 30.4, deviceId='Pump-0', channel=-1, PumpModes={'40': 'Quiet', '66': 'Performance'}, HasSpeed=True, HasTemps=True, profile='Quiet'),
                          fan(1, 'Fans', 1100, deviceId='Fan-1', channel=0, type=1, PumpModes={}))
    F['test-hydro'] = ('cooling', m('ChangeDeviceBrightnessValue GetDeviceTemplate GetRgbProfile GetRgbProfiles GetTemperatureProbes ProcessDeleteGradientColor ProcessNewGradientColor ResetSpeedProfiles SchedulerBrightness Stop StopDirty UpdateDeviceLabel UpdateRgbProfileData UpdateSpeedProfile'),
                       d, {0: {'LedChannels': 1, 'ContainsPump': True}, 1: {}})

    # H150i PLATINUM (platinum): pump without pump modes (curve), 3 fans, no RGB bulk, UpdateRgbProfile without channel -1
    RGB_PLAT = 'arc circle colorpulse colorshift colorwarp cpu-temperature gpu-temperature gradient liquid-temperature off rain rainbow pastelrainbow rotator static watercolor'.split()
    d = base('H150i PLATINUM', 'test-plat', 'platinum.html', RGB_PLAT, {'OpenRGBIntegration': False}, firmware='1.1.15.0', ProductId=3090, rgb='', fans=3, requireActivation=False, aio=True,
             ActiveDevice={'productId': 0, 'product': '', 'fans': 0, 'fanLeds': 0, 'pumpLeds': 0}, TemperatureProbes=None, ExternalHub=False, RGBDeviceOnly=False)
    d['devices'] = devmap(chan(0, 'Pump', 'Pump', 2240, 32.1, deviceId='Pump-0', channel=-1, PumpModes={}, HasSpeed=True, HasTemps=True),
                          *[fan(i, f'Fan {i}', 880 + i * 20, deviceId=f'Fan-{i}', channel=i - 1, type=1, PumpModes={}) for i in (1, 2, 3)])
    F['test-plat'] = ('cooling', m('ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceTemplate GetRgbProfile GetRgbProfiles GetTemperatureProbes ProcessDeleteGradientColor ProcessNewGradientColor ProcessSetOpenRgbIntegration ResetSpeedProfiles SaveUserProfile SchedulerBrightness Stop StopDirty UpdateDeviceLabel UpdateRgbProfile UpdateRgbProfileData UpdateSpeedProfile'),
                      d, {0: {'LedChannels': 16, 'ContainsPump': True}, 1: {'LedChannels': 4}, 2: {'LedChannels': 4}, 3: {'LedChannels': 4}})

    # LIGHTING NODE CORE (lncore): LED only, one external hub on port 0, hardware mode, no path key
    lncore_ext = [{'Index': 1, 'Name': 'HD RGB Series Fan', 'Total': 12, 'Command': 4}, {'Index': 2, 'Name': 'LL RGB Series Fan', 'Total': 16, 'Command': 2},
                  {'Index': 3, 'Name': 'ML PRO RGB Series Fan', 'Total': 4, 'Command': 3}, {'Index': 4, 'Name': 'QL RGB Series Fan', 'Total': 34, 'Command': 6},
                  {'Index': 5, 'Name': '8-LED Series Fan', 'Total': 8, 'Command': 5}, {'Index': 6, 'Name': 'SP RGB Series Fan (1 LED)', 'Total': 1, 'Command': 7}]
    d = base('LIGHTING NODE CORE', 'test-lncore', 'lncore.html', RGB_LN, {'RGBCluster': False, 'ExternalHubDeviceType': 2, 'ExternalHubDeviceAmount': 3, 'HardwareMode': 0},
             ExternalLedDeviceAmount=AMOUNT(6), ExternalLedDevice=lncore_ext, HardwareModes=HW_MODES)
    d.pop('path')
    d['DeviceProfile'].pop('SpeedProfiles')
    d['devices'] = devmap(*[led(i, 'LL RGB Series Fan', ExternalLed=True, ContainsPump=False, CellSize=2) for i in range(3)])
    for c in d['devices'].values():
        for k in ('rpm', 'temperature', 'temperatureString', 'HasSpeed', 'HasTemps', 'IsTemperatureProbe'): c.pop(k)
    F['test-lncore'] = ('cooling', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceTemplate GetRgbProfile GetRgbProfiles ProcessDeleteGradientColor ProcessNewGradientColor ProcessSetRgbCluster ResetRgb SaveUserProfile SchedulerBrightness ShutdownLed Stop StopDirty UpdateDeviceLabel UpdateExternalHubDeviceAmount UpdateExternalHubDeviceType UpdateHardwareRgbProfile UpdateRgbProfile UpdateRgbProfileBulk UpdateRgbProfileData'),
                        d, {0: {'LedChannels': 16}, 1: {'LedChannels': 16}, 2: {'LedChannels': 16}})

    # COMMANDER PRO (cpro): 4 fans, 2 probes, 2 external LED hubs, rail voltages
    d = base('COMMANDER PRO', 'test-cpro', 'cpro.html', RGB_CPRO, {'ExternalHubs': {'0': {'PortId': 0, 'ExternalHubDeviceType': 3, 'ExternalHubDeviceAmount': 2}, '1': {'PortId': 1, 'ExternalHubDeviceType': 1, 'ExternalHubDeviceAmount': 1}}, 'RGBCluster': False, 'OpenRGBIntegration': False},
             ExternalLedDeviceAmount=AMOUNT(9), ExternalLedDevice=EXT_CC, RailVoltages={'0': {'Name': '+12V', 'Value': 12.1}, '1': {'Name': '+5V', 'Value': 5.02}, '2': {'Name': '+3.3V', 'Value': 3.33}},
             TemperatureProbes=[{'ChannelId': 6, 'Name': 'Temperature Probe 0', 'Label': 'Set Label', 'Serial': 'test-cpro', 'Product': 'COMMANDER PRO'}])
    d['devices'] = devmap(*[fan(i, f'Fan {i + 1}', 750 + i * 40, deviceId=f'Fan-{i}', rgb='') for i in range(4)],
                          probe(6, 'Temperature Probe 0', 29.5), probe(7, 'Temperature Probe 1', 33.1),
                          led(10, 'LL RGB Series Fan', ExternalLed=True), led(11, 'LL RGB Series Fan', ExternalLed=True), led(12, 'RGB Led Strip', ExternalLed=True))
    F['test-cpro'] = ('cooling', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceTemplate GetRgbProfile GetRgbProfiles GetTemperatureProbes ProcessDeleteGradientColor ProcessNewGradientColor ProcessSetOpenRgbIntegration ProcessSetRgbCluster ResetRgb ResetSpeedProfiles SaveUserProfile SchedulerBrightness ShutdownLed Stop StopDirty UpdateDeviceLabel UpdateDeviceMetrics UpdateDeviceSpeed UpdateExternalHubDeviceAmount UpdateExternalHubDeviceType UpdateRgbProfile UpdateRgbProfileData UpdateSpeedProfile'),
                      d, {**{i: {'PortId': 0} for i in range(4)}, 10: {'LedChannels': 16, 'PortId': 0}, 11: {'LedChannels': 16, 'PortId': 0}, 12: {'LedChannels': 10, 'PortId': 1}})

    # LIGHTING NODE PRO (lnpro): LED only, hardware modes, external hubs per port
    lnpro_ext = [{'Index': 1, 'Name': 'HD RGB Series Fan', 'Total': 12, 'Command': 4, 'Triangle': False}, {'Index': 2, 'Name': 'LL RGB Series Fan', 'Total': 16, 'Command': 2, 'Triangle': False},
                 {'Index': 5, 'Name': 'RGB Led Strip', 'Total': 10, 'Command': 1, 'Triangle': False}, {'Index': 999, 'Name': 'Custom (set LED count)', 'Total': 0, 'Command': 0, 'Triangle': False}]
    d = base('LIGHTING NODE PRO', 'test-lnpro', 'lnpro.html', RGB_LN, {'ExternalHubs': {'0': {'PortId': 0, 'ExternalHubDeviceType': 1, 'ExternalHubDeviceAmount': 3}, '1': {'PortId': 1, 'ExternalHubDeviceType': 5, 'ExternalHubDeviceAmount': 2}}, 'HardwareMode': 4},
             ExternalLedDeviceAmount=AMOUNT(9), ExternalLedDevice=lnpro_ext, HardwareModes={**HW_MODES, '9': 'Off'}, State={'0': True, '1': True})
    d['DeviceProfile'].pop('SpeedProfiles')
    d['devices'] = devmap(*[led(i, 'HD RGB Series Fan', CellSize=2, ContainsPump=False, IsTriangle=False) for i in range(3)], *[led(i, 'RGB Led Strip', CellSize=2, ContainsPump=False, IsTriangle=False) for i in (3, 4)])
    for c in d['devices'].values():
        for k in ('rpm', 'temperature', 'temperatureString', 'HasSpeed', 'HasTemps', 'IsTemperatureProbe'): c.pop(k)
    F['test-lnpro'] = ('cooling', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceTemplate GetRgbProfile GetRgbProfiles ProcessDeleteGradientColor ProcessNewGradientColor ResetRgb SaveUserProfile SchedulerBrightness ShutdownLed Stop StopDirty UpdateDeviceLabel UpdateExternalHubCustomLedCount UpdateExternalHubDeviceAmount UpdateExternalHubDeviceType UpdateHardwareRgbProfile UpdateRgbProfile UpdateRgbProfileData'),
                       d, {0: {'LedChannels': 12, 'PortId': 0}, 1: {'LedChannels': 12, 'PortId': 0}, 2: {'LedChannels': 12, 'PortId': 0}, 3: {'LedChannels': 10, 'PortId': 1}, 4: {'LedChannels': 10, 'PortId': 1}})

    # iCUE COMMANDER CORE XT (ccxt): 6 fan ports, 2 probes, RGB ports + external hub
    d = base('iCUE COMMANDER CORE XT', 'test-ccxt', 'ccxt.html', RGB_CCXT, {'ExternalHubDeviceType': 2, 'ExternalHubDeviceAmount': 2, 'RGBProbes': {}, 'MinTemps': {}, 'MaxTemps': {}, 'CustomLEDs': {}, 'MultiRGB': '', 'MultiProfile': '', 'RGBOverride': {}, 'OpenRGBIntegration': False, 'RGBCluster': False},
             rgb='', aio=False, rgbDevices={}, ExternalHub=True, ExternalLedDevice=EXT_CC, ExternalLedDeviceAmount=AMOUNT(6, 'No Devices'), RGBDeviceOnly=False,
             FreeLedPorts={'2': 'RGB Port 3'}, FreeLedPortLEDs={str(i): f'{i} LED' + ('s' if i > 1 else '') for i in range(1, 35)}, IsCase=False,
             TemperatureProbes=[{'ChannelId': 6, 'Name': 'Temperature Probe 0', 'Label': 'Set Label', 'Serial': 'test-ccxt', 'Product': 'iCUE COMMANDER CORE XT'}])
    d['devices'] = devmap(*[fan(i, f'Fan {i + 1}', 800 + i * 25, deviceId=f'Fan-{i}', CellSize=4, probeId=0, minTemp=0, maxTemp=60, ExternalLed=False) for i in range(3)],
                          probe(6, 'Temperature Probe 0', 30.2, CellSize=2), probe(7, 'Temperature Probe 1', 0, CellSize=2))
    d['rgbDevices'] = devmap(*[led(i, 'QL RGB Series Fan', deviceId=f'Fan-{i}', probeId=0, minTemp=0, maxTemp=60, ExternalLed=False, CellSize=4) for i in range(2)],
                             *[led(6 + z, 'LL RGB Series Fan', deviceId=f'LED-{z}', ExternalLed=True, CellSize=2) for z in range(2)])
    F['test-ccxt'] = ('cooling', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceTemplate GetRgbProfile GetRgbProfiles GetTemperatureProbes ProcessDeleteGradientColor ProcessGetChannelDevice ProcessGetRgbOverride ProcessNewGradientColor ProcessSetOpenRgbIntegration ProcessSetRgbCluster ProcessSetRgbOverride ProcessSetRgbTemperatureProfile ResetSpeedProfiles SaveUserProfile SchedulerBrightness Stop StopDirty UpdateARGBDevice UpdateDeviceLabel UpdateDeviceMetrics UpdateDeviceSpeed UpdateExternalHubDeviceAmount UpdateExternalHubDeviceType UpdateRGBDeviceLabel UpdateRgbProfile UpdateRgbProfileBulk UpdateRgbProfileData UpdateSpeedProfile UpdateSpeedProfileBulk'),
                       d, {0: {}, 1: {}, 2: {}, 6: {}, 7: {}, ('rgb', 0): {'LedChannels': 34}, ('rgb', 1): {'LedChannels': 34}, ('rgb', 6): {'LedChannels': 16}, ('rgb', 7): {'LedChannels': 16}})

    # iCUE COMMANDER Core (cc) with an ELITE LCD AIO
    d = base('iCUE COMMANDER Core', 'test-cc', 'cc.html', RGB_CC, {'LCDMode': 0, 'LCDImage': '', 'LCDRotation': 0, 'LCDBrightness': 64, 'RGBLabels': {}, 'CustomLEDs': {}, 'MultiRGB': '', 'MultiProfile': '', 'RGBOverride': {}, 'OpenRGBIntegration': False, 'RGBCluster': False},
             rgbDevices={}, ExternalLedDevice=EXT_CC, HasLCD=True, VendorId=6940, LCDModes=LCD_MODES, LCDRotations=ROT, LCDBrightnessLevels={'1': 'Off', '4': '33 %', '16': '66 %', '64': '100 %'},
             FreeLedPorts={'4': 'RGB Port 4', '5': 'RGB Port 5', '6': 'RGB Port 6'}, FreeLedPortLEDs={str(i): f'{i} LED' + ('s' if i > 1 else '') for i in range(1, 35)}, LCDImage=None,
             TemperatureProbes=[{'ChannelId': 7, 'Name': 'Temperature Probe 0', 'Label': 'Set Label', 'Serial': 'test-cc', 'Product': 'iCUE COMMANDER Core'}])
    d['devices'] = devmap(chan(0, 'H150i ELITE LCD XT', 'AIO', 2600, 32.8, deviceId='AIO-0', HasSpeed=True, HasTemps=True, profile='Normal', rgb=''),
                          *[fan(i, f'Fan {i}', 820 + i * 20, deviceId=f'Fan-{i}', rgb='') for i in (1, 2, 3)], probe(7, 'Temperature Probe 0', 28.9))
    d['rgbDevices'] = devmap(led(0, 'H150i ELITE LCD XT', deviceId='Fan-0'), *[led(i, 'QL RGB Series Fan', deviceId=f'Fan-{i}') for i in (1, 2, 3)])
    F['test-cc'] = ('cooling', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceTemplate GetRgbProfile GetRgbProfiles GetTemperatureProbes ProcessDeleteGradientColor ProcessGetRgbOverride ProcessNewGradientColor ProcessSetOpenRgbIntegration ProcessSetRgbCluster ProcessSetRgbOverride ResetSpeedProfiles SaveUserProfile SchedulerBrightness SchedulerLcdBrightness Stop StopDirty UpdateARGBDevice UpdateDeviceLabel UpdateDeviceLcd UpdateDeviceLcdBrightness UpdateDeviceLcdImage UpdateDeviceLcdRotation UpdateDeviceMetrics UpdateDeviceSpeed UpdateRGBDeviceLabel UpdateRgbProfile UpdateRgbProfileBulk UpdateRgbProfileData UpdateSpeedProfile UpdateSpeedProfileBulk'),
                     d, {0: {'ContainsPump': True}, 1: {}, 2: {}, 3: {}, 7: {}, ('rgb', 0): {'LedChannels': 24, 'ContainsPump': True}, ('rgb', 1): {'LedChannels': 34}, ('rgb', 2): {'LedChannels': 34}, ('rgb', 3): {'LedChannels': 34}})

    # iCUE COMMANDER DUO (cduo): 2 fans, 2 probes, 2 ARGB channels with LED-count override
    d = base('iCUE COMMANDER DUO', 'test-cduo', 'cduo.html', RGB_CCXT, {'RGBProbes': {}, 'MinTemps': {}, 'MaxTemps': {}, 'CommanderDuoOverride': {'0': {'Enabled': True, 'LedChannels': 24}, '1': {'Enabled': False, 'LedChannels': 0}}, 'RGBLabels': {}, 'MultiRGB': '', 'MultiProfile': '', 'RGBOverride': {}, 'OpenRGBIntegration': False, 'RGBCluster': False},
             rgb='', aio=False, rgbDevices={}, ExternalHub=True, RGBDeviceOnly=False)
    d['devices'] = devmap(fan(0, 'Fan Channel 1', 950, deviceId='Fan-0', CellSize=4, probeId=0, minTemp=0, maxTemp=60, ExternalLed=False),
                          fan(1, 'Fan Channel 2', 960, deviceId='Fan-1', CellSize=4, probeId=0, minTemp=0, maxTemp=60, ExternalLed=False),
                          probe(2, 'Temperature Probe 1', 31.0), probe(3, 'Temperature Probe 2', 0))
    d['rgbDevices'] = devmap(*[led(i, f'ARGB Channel {i + 1}', deviceId=f'Fan-{i}', probeId=0, minTemp=0, maxTemp=60, ExternalLed=False, CellSize=0) for i in (0, 1)])
    F['test-cduo'] = ('cooling', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetCommanderDuoOverride GetDeviceTemplate GetRgbProfile GetRgbProfiles GetTemperatureProbes ProcessDeleteGradientColor ProcessGetChannelDevice ProcessGetRgbOverride ProcessNewGradientColor ProcessSetOpenRgbIntegration ProcessSetRgbCluster ProcessSetRgbOverride ProcessSetRgbTemperatureProfile ResetSpeedProfiles SaveUserProfile SchedulerBrightness SetCommanderDuoOverride Stop StopDirty UpdateDeviceLabel UpdateDeviceMetrics UpdateDeviceSpeed UpdateRGBDeviceLabel UpdateRgbProfile UpdateRgbProfileBulk UpdateRgbProfileData UpdateSpeedProfile UpdateSpeedProfileBulk'),
                       d, {0: {}, 1: {}, 2: {}, 3: {}, ('rgb', 0): {'LedChannels': 24}, ('rgb', 1): {'LedChannels': 0}})

    # CORSAIR ONE (cone): pump with GPU pump + GPU liquid temperature, one fan, two front LED groups
    d = base('CORSAIR ONE', 'test-cone', 'cone.html', RGB_CONE, {'RGBOverride': {}, 'RGBPerLed': {}, 'RGBLabels': {}, 'UseGpuTemperature': False, 'OpenRGBIntegration': False, 'RGBCluster': False}, aio=True, ProductId=3092, fans=1, InvertRgb=True, rgbDevices={})
    d['devices'] = devmap(chan(0, 'Pump', 'Pump', 1950, 33.4, deviceId='Pump-0', gpuRpm=1720, gpuTemperature=41.6, gpuTemperatureString='41.6 °C', PumpModes={'0': 'Quiet', '1': 'Normal', '2': 'Performance'},
                               HasSpeed=True, HasTemps=True, HasGpuTemperatures=True, HasGpuSpeed=True, AIO=True, profile='Quiet', rgb=''),
                          fan(1, 'Fan 1', 870, deviceId='Fan-1', type=1, gpuRpm=0, gpuTemperature=0, gpuTemperatureString='', PumpModes={}, HasGpuTemperatures=False, HasGpuSpeed=False, AIO=False, profile='Quiet', rgb=''))
    d['rgbDevices'] = devmap(led(0, 'Front Left', deviceId='Fan-0', label='Front LED'), led(1, 'Front Right', deviceId='Fan-1', label='Front LED'))
    F['test-cone'] = ('cooling', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceTemplate GetRgbProfile GetRgbProfiles GetTemperatureProbes ProcessDeleteGradientColor ProcessGetLedData ProcessGetRgbOverride ProcessNewGradientColor ProcessSetLedData ProcessSetOpenRgbIntegration ProcessSetRgbCluster ProcessSetRgbOverride ResetSpeedProfiles SaveUserProfile SchedulerBrightness SetLiquidTemperatureSource Stop StopDirty UpdateDeviceLabel UpdateDeviceMetrics UpdateDeviceSpeed UpdateRgbProfile UpdateRgbProfileData UpdateSpeedProfile'),
                       d, {0: {'ContainsPump': True}, 1: {}, ('rgb', 0): {'LedChannels': 4}, ('rgb', 1): {'LedChannels': 4}})

    # mainboard fan headers (motherboard): keys start at 1, operating mode per header
    d = base('PRIME X870-P', 'test-mb', 'motherboard.html', None, {'HeaderModes': {'1': 1, '2': 1, '3': 2}, 'MultiProfile': ''}, manufacturer='', firmware='', rgb='', aio=False, RGBDeviceOnly=False)
    for k in ('Brightness', 'RGBModes'): d.pop(k)
    d['DeviceProfile'] = {k: v for k, v in d['DeviceProfile'].items() if k in ('Active', 'Path', 'Product', 'Serial', 'SpeedProfiles', 'HeaderModes', 'Labels', 'MultiProfile', 'RgbOff')}
    hdr = [('CPU_FAN', 1240, 1), ('CHA_FAN1', 780, 1), ('AIO_PUMP', 0, 2)]
    d['devices'] = devmap(*[fan(i + 1, n, r, deviceId=f'Fan-{i + 1}', rgb='', probeId=0, minTemp=0, maxTemp=0, ExternalLed=False, CellSize=4, headerMode=mo, operatingModes={'1': 'PWM', '2': 'DC'}) for i, (n, r, mo) in enumerate(hdr)])
    F['test-mb'] = ('cooling', m('ChangeDeviceProfile DeleteDeviceProfile GetDeviceTemplate ResetSpeedProfiles SaveUserProfile Stop StopDirty UpdateDeviceLabel UpdateDeviceMetrics UpdateDeviceSpeed UpdateOperatingMode UpdateSpeedProfile UpdateSpeedProfileBulk'),
                    d, {1: {}, 2: {}, 3: {}})

    # Corsair Link USB dongle PSU (psudongle): fan modes, rails
    rail = lambda cid, name, v, a: chan(cid, name, 'Output Power', deviceId=f'{name[:3].lower()}rail-{cid}', label=name + ' Stats', profile='', rgb='', volts=v, amps=a, watts=round(v * a, 2),
                                        IsPowerProbe=True, Rail=True, IsPSU=True, HasWatts=True, HasVolts=True, HasAmps=True, Output=False, MainPSU=False, ContainsPump=False)
    d = {'ProductId': 7, 'manufacturer': 'Corsair', 'product': 'HX850i', 'serial': 'test-psud', 'firmware': '', 'userProfiles': {'default': {'Active': True}},
         'DeviceProfile': {'Active': True, 'Path': '', 'Product': 'HX850i', 'Serial': 'test-psud', 'FanMode': 0, 'RgbOff': False}, 'Template': 'psudongle.html', 'CpuTemp': 0, 'GpuTemp': 0,
         'FanModes': {'0': 'Default', '4': '40 %', '5': '50 %', '6': '60 %', '7': '70 %', '8': '80 %', '9': '90 %', '10': '100 %'}, 'InputVoltage': 230.4, 'Path': '/dev/ttyUSB0', 'IsPSU': True}
    pz = dict(profile='', rgb='', volts=0, amps=0, watts=0, vrmTemperature=0, vrmTemperatureString='', psuTemperature=0, psuTemperatureString='', HasWatts=False, HasVolts=False, HasAmps=False,
              IsPowerProbe=False, ContainsPump=False, Output=False, Rail=False, IsPSU=False, MainPSU=False)
    d['devices'] = devmap({**chan(0, 'HX850i', 'Psu', 520, 0, deviceId='Psu-0', label='PSU', **{**pz, 'MainPSU': True, 'HasWatts': True, 'watts': 188.3, 'vrmTemperature': 44.1, 'vrmTemperatureString': '44.1 °C', 'psuTemperature': 37.0, 'psuTemperatureString': '37.0 °C'})},
                          {**chan(1, 'Fan 1', 'Fan', 520, 0, deviceId='Fan-1', label='PSU Fan', HasSpeed=True, **pz)},
                          {**probe(2, 'VRM Temperature', 44.1, deviceId='Probe-0', label='Probe'), **{k: v for k, v in pz.items() if k not in ('profile', 'rgb')}},
                          {**probe(3, 'PSU Temperature', 37.0, deviceId='Probe-1', label='Probe'), **{k: v for k, v in pz.items() if k not in ('profile', 'rgb')}},
                          {**chan(4, 'Power Out', 'Output Power', deviceId='PowerOut-4', label='Output Power', **{**pz, 'IsPowerProbe': True, 'Output': True, 'HasWatts': True, 'watts': 188.3})},
                          rail(5, '12V Rail', 12.04, 14.1), rail(6, '5V Rail', 5.02, 1.9), rail(7, '3V Rail', 3.31, 1.2))
    for c in d['devices'].values(): c.pop('type', None); c['type'] = 0
    F['test-psud'] = ('psu', m('Byte2Float GetDeviceTemplate Read Stop StopDirty UpdatePsuFan Write'), d, {})

    # HX1000i over USB-HID (psuhid): same channel layout as the dongle, float32 values, no ProductId/Path keys
    d = copy.deepcopy(F['test-psud'][2])
    for k in ('ProductId', 'Path'): d.pop(k)
    d.update({'product': 'HX1000i', 'serial': 'test-psu', 'firmware': '1.0.4', 'Template': 'psuhid.html', 'DevicePath': '/dev/hidraw3', 'InputVoltage': 231.0})
    d['DeviceProfile'].update({'Product': 'HX1000i', 'Serial': 'test-psu', 'FanMode': 0})
    d['devices']['0'].update({'name': 'HX1000i', 'rpm': 640, 'watts': 212.4, 'vrmTemperature': 45.2, 'vrmTemperatureString': '45.2 °C', 'psuTemperature': 38.1, 'psuTemperatureString': '38.1 °C'})
    d['devices']['1']['rpm'] = 640
    d['devices']['4']['watts'] = 212.4
    for k, v, a in (('5', 12.05, 15.2), ('6', 5.02, 2.1), ('7', 3.32, 1.4)): d['devices'][k].update({'volts': v, 'amps': a, 'watts': round(v * a, 2)})
    F['test-psu'] = ('psu', m('GetDeviceTemplate Stop StopDirty UpdatePsuFan'), d, {})

    # XC7 ELITE LCD (xc7): no channels, device-level temperature, RGB profile and LCD
    d = {'Debug': False, 'manufacturer': 'Corsair', 'product': 'XC7 ELITE LCD', 'serial': 'test-xc7', 'firmware': '1.2.3.4', 'aio': False, 'userProfiles': {'default': {'Active': True}}, 'devices': None,
         'DeviceProfile': {'Active': True, 'Path': '', 'Product': 'XC7 ELITE LCD', 'Serial': 'test-xc7', 'LCDMode': 0, 'LCDRotation': 0, 'LCDImage': '', 'Brightness': 0, 'BrightnessSlider': 80,
                           'OriginalBrightness': 80, 'RGBProfile': 'static', 'Label': 'CPU Block', 'RgbOff': False},
         'OriginalProfile': None, 'TemperatureProbes': [{'ChannelId': 0, 'Name': 'XC7 ELITE LCD', 'Label': 'CPU Block', 'Serial': 'test-xc7', 'Product': 'XC7 ELITE LCD'}], 'Template': 'xc7.html', 'HasLCD': True,
         'VendorId': 6940, 'ProductId': 3138, 'LCDModes': {k: v for k, v in LCD_MODES.items() if k not in ('1', '4')} | {'5': 'Combined'}, 'LCDRotations': ROT, 'Brightness': BRIGHT, 'GlobalBrightness': 0,
         'FirmwareInternal': None, 'Temperature': 31.4, 'temperatureString': '31.4 °C', 'LEDChannels': 31, 'CpuTemp': 0, 'GpuTemp': 0, 'Rgb': None, 'LCDImage': None, 'Exit': False,
         'RGBModes': [m_ for m_ in RGB_LN if m_ != 'cpu-temperature'] + ['cpu-temperature', 'liquid-temperature'], 'HasTemps': True}
    F['test-xc7'] = ('display', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceLedData GetDeviceTemplate GetRgbProfile GetRgbProfiles GetTemperatureProbes ProcessDeleteGradientColor ProcessNewGradientColor SaveUserProfile SchedulerBrightness Stop StopDirty UpdateDeviceLabel UpdateDeviceLcd UpdateDeviceLcdImage UpdateDeviceLcdRotation UpdateRgbProfile UpdateRgbProfileData'),
                      d, {})

    # NAUTILUS LCD CAP (nautilusLcd): LCD only
    d = {'Debug': False, 'manufacturer': 'Corsair', 'product': 'NAUTILUS LCD CAP', 'serial': 'test-naut', 'firmware': '1.0.12', 'aio': False, 'userProfiles': {'default': {'Active': True}}, 'devices': None,
         'DeviceProfile': {'Active': True, 'Path': '', 'Product': 'NAUTILUS LCD CAP', 'Serial': 'test-naut', 'LCDMode': 2, 'LCDRotation': 0, 'LCDBrightness': 64, 'LCDImage': '', 'Label': 'LCD Cap', 'RgbOff': False},
         'OriginalProfile': None, 'TemperatureProbes': None, 'Template': 'nautilusLcd.html', 'HasLCD': True, 'VendorId': 6940, 'ProductId': 3159,
         'LCDModes': {k: v for k, v in LCD_MODES.items() if k not in ('0', '1', '4')}, 'LCDRotations': ROT, 'Brightness': BRIGHT, 'LCDBrightnessLevels': {'1': 'Off', '33': '33 %', '66': '66 %', '100': '100 %'},
         'GlobalBrightness': 0, 'FirmwareInternal': None, 'Temperature': 0, 'temperatureString': '', 'LEDChannels': 0, 'CpuTemp': 0, 'GpuTemp': 0, 'Rgb': None, 'LCDImage': None, 'Exit': False, 'RGBModes': None}
    F['test-naut'] = ('display', m('ChangeDeviceProfile DeleteDeviceProfile GetDeviceTemplate SaveUserProfile Stop StopDirty UpdateDeviceLabel UpdateDeviceLcd UpdateDeviceLcdBrightness UpdateDeviceLcdImage UpdateDeviceLcdRotation'), d, {})

    # LT100 tower (lt100): two towers, hardware lights
    d = base('LT100 RGB', 'test-lt100', 'lt100.html', RGB_LT, {'HardwareLights': {'0': {'name': 'Rainbow', 'command': 1, 'speed': 1, 'direction': 0, 'alternate': False, 'startColor': COL(255, 0, 0), 'endColor': COL(0, 0, 255),
                                                                                    'singleColor': False, 'canAlternate': False, 'noColor': True, 'hasDirection': True, 'hasSpeed': True},
                                                                                    '1': {'name': 'Color Pulse', 'command': 2, 'speed': 1, 'direction': 0, 'alternate': True, 'startColor': COL(0, 128, 255), 'endColor': COL(255, 0, 128),
                                                                                    'singleColor': False, 'canAlternate': True, 'noColor': False, 'hasDirection': False, 'hasSpeed': True},
                                                                                    '2': {'name': 'Static', 'command': 3, 'speed': 0, 'direction': 0, 'alternate': False, 'startColor': COL(255, 255, 255), 'endColor': COL(0, 0, 0),
                                                                                    'singleColor': True, 'canAlternate': False, 'noColor': False, 'hasDirection': False, 'hasSpeed': False}},
                                                     'HardwareLight': 0, 'RGBCluster': False, 'OpenRGBIntegration': False},
             ExternalLedDeviceAmount=None, Keepalive=True, VendorId=6940, ProductId=3107, Path='')
    d['devices'] = devmap(*[led(i, f'LT 100 #{i}', deviceId=f'LED-{i}', CellSize=2, ContainsPump=False) for i in (0, 1)])
    for c in d['devices'].values():
        for k in ('rpm', 'temperature', 'temperatureString', 'HasSpeed', 'HasTemps', 'IsTemperatureProbe'): c.pop(k)
    F['test-lt100'] = ('cooling', m('ChangeDeviceBrightness ChangeDeviceBrightnessValue ChangeDeviceProfile ControlDeviceRgb DeleteDeviceProfile GetDeviceLedData GetDeviceTemplate GetHardwareLights GetRgbProfile GetRgbProfiles ProcessDeleteGradientColor ProcessNewGradientColor ProcessSetOpenRgbIntegration ProcessSetRgbCluster SaveUserProfile SchedulerBrightness SetHardwareLight SetHardwareLights Stop StopDirty UpdateDeviceLabel UpdateRgbProfile UpdateRgbProfileData'),
                       d, {0: {'LedChannels': 27}, 1: {'LedChannels': 27}})
    return F


FAKES = build()


def jitter(dev):
    """copy of a fake device JSON with moving sensor values"""
    d = copy.deepcopy(dev)
    if isinstance(d.get('Temperature'), (int, float)) and d['Temperature'] > 0:
        d['Temperature'] = round(d['Temperature'] + random.uniform(-.3, .3), 1); d['temperatureString'] = f"{d['Temperature']:.1f} °C"
    for coll in ('devices', 'rgbDevices'):
        for c in (d.get(coll) or {}).values():
            if not isinstance(c, dict): continue
            for k, spread in (('rpm', 12), ('gpuRpm', 12)):
                if isinstance(c.get(k), (int, float)) and c[k] > 0: c[k] = int(c[k] + random.uniform(-spread, spread))
            for k in ('temperature', 'gpuTemperature', 'vrmTemperature', 'psuTemperature'):
                if isinstance(c.get(k), (int, float)) and c[k] > 0:
                    c[k] = round(c[k] + random.uniform(-.3, .3), 1)
                    sk = k + 'String' if k != 'temperature' else 'temperatureString'
                    if sk in c: c[sk] = f'{c[k]:.1f} °C'
            for k, spread in (('watts', 2.5), ('amps', .2), ('volts', .02)):
                if isinstance(c.get(k), (int, float)) and c[k] > 0: c[k] = round(c[k] + random.uniform(-spread, spread), 2)
            if isinstance(c.get('volts'), dict) and isinstance(c.get('amps'), dict) and isinstance(c.get('watts'), dict):   # LINK PSU on a hub: RailData per rail
                for k, spread in (('volts', .02), ('amps', .2)):
                    for r in c[k].values(): r['Value'] = round(r['Value'] + random.uniform(-spread, spread), 2); r['ValueString'] = f"{r['Value']:.2f}"
                for i, r in c['watts'].items(): r['Value'] = round(c['volts'][i]['Value'] * c['amps'][i]['Value'], 2); r['ValueString'] = f"{r['Value']:.2f}"
                c['powerOut'] = round(sum(r['Value'] for r in c['watts'].values()), 2); c['powerOutString'] = f"{c['powerOut']:.2f}"
    return d


def rgb_profiles(serial, hub_profiles):
    """/api/color/<serial> data for a fake: the hub's real profile set limited to the driver's RGB modes"""
    modes = (FAKES[serial][2].get('RGBModes') or [])
    return {'device': FAKES[serial][2]['product'], 'defaultColor': COL(255, 255, 255), 'profiles': {k: v for k, v in hub_profiles.items() if k in modes}}


def led_count(serial, ch):
    h = FAKES[serial][3]
    rgb = FAKES[serial][2].get('rgbDevices')
    return int(((h.get(('rgb', int(ch))) if rgb else h.get(int(ch))) or {}).get('LedChannels') or 0)


def ui_entry(serial):
    cat, methods, d, hidden = FAKES[serial]
    def chans(coll, hk):
        out = []
        for k, c in (d.get(coll) or {}).items():
            if not isinstance(c, dict): continue   # a receiver's single `devices` object (hs80maxdongle ...) has no channels
            f = {'ChannelId': c.get('channelId', int(k))}
            f.update({kk: vv for kk, vv in c.items() if isinstance(vv, (bool, int, float, str)) and kk[:1].isupper()})
            f.update(hidden.get(hk(int(k)), {}))
            out.append({'key': k, 'fields': f})
        return out
    flags = {k: v for k, v in d.items() if isinstance(v, (bool, int, float, str)) and k[:1].isupper()}
    e = {'serial': serial, 'product': d['product'], 'hidden': False, 'template': d.get('Template', ''), 'category': cat, 'methods': methods, 'flags': flags, 'channels': chans('devices', lambda k: k)}
    if d.get('rgbDevices') is not None: e['rgbChannels'] = chans('rgbDevices', lambda k: ('rgb', k))
    return e
