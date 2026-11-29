"""Compares the hand-written fakes in fakes.py with the driver sources they imitate: the exported methods of *Device and the
RGB modes. Run after an upstream update (docs/FORK.md); every difference is either a driver change the fake has to follow
or a deliberate deviation of the fake.   usage: python3 check_fakes.py [repo]"""
import os, re, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import fakes

repo = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(os.path.abspath(__file__)), '../../..')
IGNORE = {'GetLcdImagesInUse'}   # fork hook of the LCD devices, not used by any page
bad = 0
for serial, (cat, methods, d, hidden) in fakes.build().items():
    drv = (d.get('Template') or '').replace('.html', '')
    f = os.path.join(repo, 'src/devices', drv, drv + '.go')
    if not drv or not os.path.isfile(f):
        print(f'skip   {serial}: no driver source for template {d.get("Template")!r}')
        continue
    src = open(f, encoding='utf-8').read()
    real = set(re.findall(r'^func \(d \*Device\) ([A-Z]\w*)\(', src, re.M)) - IGNORE
    for what, a, b in (('methods', real, set(methods)),):
        if a != b:
            bad += 1
            print(f'DRIFT  {serial} ({drv}) {what}: driver only {sorted(a - b)}, fake only {sorted(b - a)}')
    m = re.search(r'\brgbModes\s*=\s*\[\]string\s*\{([^}]*)\}', src) or re.search(r'RGBModes\s*:\s*\[\]string\s*\{([^}]*)\}', src)
    if m and d.get('RGBModes') is not None:
        real_modes = set(re.findall(r'"([^"]+)"', m.group(1)))
        if real_modes != set(d['RGBModes']):
            bad += 1
            print(f'DRIFT  {serial} ({drv}) RGB modes: driver only {sorted(real_modes - set(d["RGBModes"]))}, fake only {sorted(set(d["RGBModes"]) - real_modes)}')
print('no drift' if not bad else f'{bad} difference(s)')
sys.exit(1 if bad else 0)
