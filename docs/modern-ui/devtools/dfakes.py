"""Fake wireless receivers (dongles) for the devserver (DEVFAKES=1): one per driver that has `PairedDevices`
(slipstream, slipstreamV2, headsetdongle, hs55dongle, hs80maxdongle, hs80maxV2dongle, k65plusWdongle, sabrev2prodongle, scufdongle, scufdongleV2,
virtuosomaxdongle, voidelitedongle, voidV2dongle, darkcorergbsesongle), serial dg-<driver>.

Same idea as srcfakes.py, everything from the driver's Go source:
- JSON keys of `type Device struct` / `type DeviceProfile struct` (json tags, json:"-" skipped), literal values (Template,
  PollingRates ...) and the exported methods of *Device (UpdatePollingRate only exists in slipstream / slipstreamV2),
- `devices` (the `Devices` struct with its json tags) and `PairedDevices` (productId -> the paired driver's device JSON:
  manufacturer / product / serial / firmware ...) from the `case <productId>:` blocks of addDevices() with their Product text.
  slipstreamV2 has no paired device (empty map), to see the empty state.
Note: the real drivers register their receiver with Hidden: true (the classic sidebar and the modern navigation skip it),
the fakes are visible so the pages can be opened and scanned.
Nothing here talks to hardware.
"""
import os, re
from mfakes import block, scalar, struct_fields
from srcfakes import build_one

DONGLES = ['slipstream', 'slipstreamV2', 'headsetdongle', 'hs55dongle', 'hs80maxdongle', 'hs80maxV2dongle', 'k65plusWdongle', 'sabrev2prodongle',
           'scufdongle', 'scufdongleV2', 'virtuosomaxdongle', 'voidelitedongle', 'voidV2dongle', 'darkcorergbsesongle']
NO_PAIRED = {'slipstreamV2'}       # empty state
VENDOR = 6940                      # Corsair
# a paired device is registered with its own serial: where the devserver has a fake of that device, the page links to it
OWN_SERIAL = {7163: 'm-m55w', 7131: 'm-scimitarw', 2658: 'p5-virtuosorgbxtw', 2621: 'p5-virtuososew'}


def paired_products(src):
    """[(first productId, product text)] of the supported devices in addDevices(), in source order"""
    m = re.search(r'^func \(d \*Device\) addDevices\(\)', src, re.M)
    body = src[m.start():] if m else ''
    end = re.search(r'^}', body, re.M)
    body = body[:end.end()] if end else body
    out, seen = [], set()
    cases = list(re.finditer(r'case\s+([\d,\s]+):[ \t]*(?://[^\n]*)?\s*\{', body))
    for i, c in enumerate(cases):
        seg = body[c.end():cases[i + 1].start() if i + 1 < len(cases) else len(body)]
        p = re.search(r'Product:\s*"([^"]+)"', seg)
        # voidV2dongle: Product is taken from the paired driver (dev.Product), not a literal
        prod = p.group(1) if p else ('VOID WIRELESS V2' if re.search(r'Product:\s*dev\.Product', seg) else None)
        if prod and prod not in seen:
            seen.add(prod); out.append((int(re.split(r'[,\s]+', c.group(1).strip())[0]), prod))
    if not out:   # single fixed device (darkcorergbsesongle)
        pid = re.search(r'pid uint16 = (\d+)', body); p = re.search(r'Product:\s*"([^"]+)"', body)
        if pid and p: out.append((int(pid.group(1)), p.group(1)))
    return out


def build_dongle(repo, drv, serial):
    src = open(os.path.join(repo, 'src/devices', drv, drv + '.go'), encoding='utf-8').read()
    cat, methods, d, hidden = build_one(repo, drv, serial, 'dongle')
    # the receiver registers as <Product> (createDevice); the navigation shows that name
    m = re.search(r'func \(d \*Device\) createDevice\(\)\s*\{(.*?)\n}', src, re.S)
    name = (re.search(r'\bProduct:\s*"([^"]+)"', m.group(1)) or [None, drv.upper()])[1] if m else drv.upper()
    d['product'] = f'{name} [{drv}]'          # the driver in brackets: several drivers register as the same name
    d['manufacturer'] = 'Corsair'
    d['firmware'] = '1.4.2'
    d['VendorId'], d['ProductId'] = VENDOR, 2660
    d.pop('userProfiles', None)               # receivers have no user profiles
    if 'Path' in d: d['Path'] = ''
    pairs = [] if drv in NO_PAIRED else paired_products(src)[:2]
    paired, devlist = {}, {}
    for i, (pid, prod) in enumerate(pairs):
        ser = OWN_SERIAL.get(pid) or '%04X9E3B5C1D2A7F%02X' % (pid, i)
        paired[str(pid)] = {'manufacturer': 'Corsair', 'product': prod, 'serial': ser, 'firmware': '2.4.61', 'ProductId': pid, 'VendorId': VENDOR,
                            'Connected': True, 'Template': prod.lower().replace(' ', '') + '.html'}
        devlist[ser] = {'ProductType': 0, 'Product': prod, 'Serial': ser, 'Firmware': '2.4.61', 'Image': 'icon-headphone.svg', 'GetDevice': None,
                        'Hidden': False, 'DeviceType': 0, 'ProductId': pid, 'DevicePath': '', 'DeviceLookup': ''}
    d['PairedDevices'] = paired
    if 'DeviceList' in d: d['DeviceList'] = devlist
    # `devices`: the Devices struct (type / endpoint / serial / deviceId / productId), as map or single value
    dev_typ = next((typ for key, go, typ in struct_fields(src, 'Device') if key == 'devices'), '')
    if dev_typ:
        entry = lambda i, pid, ser: {'type': 1, 'endpoint': 2 + i, 'serial': ser, 'deviceId': VENDOR, 'productId': pid}
        items = [entry(i, pid, OWN_SERIAL.get(pid) or '%04X9E3B5C1D2A7F%02X' % (pid, i)) for i, (pid, _) in enumerate(pairs)]
        d['devices'] = ({str(i + 1): e for i, e in enumerate(items)} if dev_typ.startswith('map') else (items[0] if items else None))
    if isinstance(d.get('DeviceProfile'), dict):
        d['DeviceProfile'].update({'Product': d['product'], 'Serial': serial})
    return (cat, methods, d, hidden)


def build(repo):
    return {f'dg-{drv.lower()}': build_dongle(repo, drv, f'dg-{drv.lower()}') for drv in DONGLES
            if os.path.isfile(os.path.join(repo, 'src/devices', drv, drv + '.go'))}


def build_memory(repo, real):
    """Separate RAM kits for the showcase and a mixed configuration for testing per-module settings."""
    import copy
    src = open(os.path.join(repo, 'src/devices/memory/memory.go'), encoding='utf-8').read()
    methods = sorted(set(re.findall(r'^func \(d \*Device\) ([A-Z]\w*)\(', src, re.M)))
    tmpl = next(iter(real['devices'].values()))
    dominator = ('DOMINATOR PLATINUM RGB', 12)
    vengeance = ('VENGEANCE RGB', 10)
    kits = {
        'mem-dominator': (dominator[0], [dominator] * 4),
        'mem-vengeance': (vengeance[0], [vengeance] * 4),
        'mem-4': ('Memory (mixed test configuration)', [dominator] * 2 + [vengeance] * 2),
    }
    fixtures = {}
    for serial, (product, kit) in kits.items():
        d = copy.deepcopy(real)
        d['serial'], d['product'] = serial, product
        mods, hidden = {}, {}
        for i, (cid, (name, leds)) in enumerate(zip((1, 3, 5, 7), kit)):
            temp = 38 + i * 1.5
            mods[str(cid)] = {**copy.deepcopy(tmpl), 'channelId': cid, 'deviceId': cid, 'name': name,
                              'ledChannels': leds, 'temperature': temp, 'temperatureString': f'{temp:.1f} °C',
                              'rgb': 'static', 'label': 'Set Label'}
            hidden[cid] = {'LedChannels': leds}
        d['devices'] = mods
        d['LEDChannels'] = sum(leds for _, leds in kit)
        p = d['DeviceProfile']
        p.update({'Product': product, 'Serial': serial, 'RGBCluster': False, 'RGBProfiles': {c: 'static' for c in mods},
                  'Labels': {c: 'Set Label' for c in mods}})
        ov = next(iter((p.get('RGBOverride') or {}).values()), {})
        p['RGBOverride'] = {c: copy.deepcopy(ov) for c in mods}
        d['userProfiles'] = {'default': {'Active': True}}
        fixtures[serial] = ('memory', methods, d, hidden)
    return fixtures


if __name__ == '__main__':   # python3 dfakes.py <repo>: print what the fakes look like
    import json, sys
    for serial, (cat, methods, d, _) in build(sys.argv[1]).items():
        print(serial, cat, d['product'], 'polling' if 'UpdatePollingRate' in methods else '-', d.get('Template'),
              'rates', len(d.get('PollingRates') or {}), 'paired', [(k, v['product']) for k, v in d['PairedDevices'].items()], 'profile', (d.get('DeviceProfile') or {}).get('PollingRate'))
    print(json.dumps(build(sys.argv[1])['dg-slipstream'][2], indent=1)[:2500])
