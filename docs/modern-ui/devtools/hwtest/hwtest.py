#!/usr/bin/env python3
"""Hardware test of the modern UI fork against the real devices (driven by hwtest.sh, see README.md).

  hwtest.py snapshot <out.json>        GET only: devices of the running (original) service + its CPU / memory use
  hwtest.py run <original.json>        tests against the fork on 127.0.0.1:27003, with a watchdog

Only HTTP calls the modern UI makes itself. The fork runs on a copy of /var/lib/openlinkhub, so everything it
saves stays in the copy; the original service sets the devices back to their saved state when it starts again.
Safety: the pump is never touched; fans only switch between the built-in "Normal" and "Performance" profiles;
the watchdog stops the test (exit code 3) on low pump speed, high coolant / CPU temperature or an unreachable fork.
"""
import glob, json, os, select, struct, sys, threading, time, urllib.request, uuid

BASE = os.environ.get('HWBASE', 'http://127.0.0.1:27003')   # HWBASE: dry run against a dev server
HUB_LIMITS = {'pump_min_rpm': 1000, 'coolant_max_c': 45.0, 'cpu_max_c': 90.0}
LOG = None
abort = threading.Event()
abort_reason = []
results = []


def log(msg):
    line = time.strftime('%H:%M:%S ') + msg
    print(line, flush=True)
    if LOG:
        with open(LOG, 'a', encoding='utf-8') as f:
            f.write(line + '\n')


def http(method, path, body=None, raw=None, ctype=None, timeout=6):
    data, headers = None, {}
    if body is not None:
        data, headers = json.dumps(body).encode(), {'Content-Type': 'application/json'}
    if raw is not None:
        data, headers = raw, {'Content-Type': ctype}
    req = urllib.request.Request(BASE + path, data=data, method=method, headers=headers)
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return json.loads(r.read().decode() or '{}')


def devices():
    out = {}
    # the device list both versions have (the original service does not know the /api/ui/* helpers)
    for serial, d in (http('GET', '/api/devices/').get('devices') or {}).items():
        if d.get('Hidden'):
            continue
        dev = http('GET', '/api/devices/' + serial).get('device') or {}
        prof = dev.get('DeviceProfile') or {}
        category = 'memory' if serial.startswith('i2c') or d.get('Product') == 'Memory' else 'keyboard' if 'Keyboards' in prof else 'other'
        out[serial] = {'product': d.get('Product'), 'category': category, 'device': dev}
    return out


def channels(dev):
    return {k: v for k, v in (dev.get('devices') or {}).items() if isinstance(v, dict)}


def find(devs, test):
    return next((s for s, d in devs.items() if test(d)), None)


def pid_of(name):
    for p in os.listdir('/proc'):
        if p.isdigit():
            try:
                cmd = open(f'/proc/{p}/cmdline', 'rb').read().split(b'\0')[0].decode(errors='ignore')
            except OSError:
                continue
            if cmd.endswith('/' + name) or cmd == name or cmd == './' + name:
                return int(p)
    return None


def usage(pid, seconds):
    """CPU in % of one core over `seconds`, and resident memory in MB at the end"""
    tick = os.sysconf('SC_CLK_TCK')
    def cpu():
        f = open(f'/proc/{pid}/stat').read().rsplit(')', 1)[1].split()
        return int(f[11]) + int(f[12])
    a, t0 = cpu(), time.time()
    countdown(seconds, 'Messung läuft (CPU / Speicher), bitte warten')
    b, t1 = cpu(), time.time()
    rss = next((int(l.split()[1]) for l in open(f'/proc/{pid}/status') if l.startswith('VmRSS:')), 0) / 1024
    return round(100 * (b - a) / tick / (t1 - t0), 2), round(rss, 1)


def countdown(seconds, text):
    """waits, with a visible countdown in the terminal (a quiet wait looked like a hang)"""
    end = time.time() + seconds
    while not abort.is_set() and time.time() < end:
        if sys.stdout.isatty():
            print(f'\r   {text} … noch {int(end - time.time()) + 1:2d} s ', end='', flush=True)
        abort.wait(min(1, max(0, end - time.time())))
    if sys.stdout.isatty():
        print('\r' + ' ' * (len(text) + 24) + '\r', end='', flush=True)


def ask(question):
    """yes / no from the person at the machine; None without an answer (90 s) or without a terminal"""
    if not sys.stdin.isatty():
        log(f'   (keine Konsole für die Frage: {question})')
        return None
    print(f'\n>>> {question} [j/n] ', end='', flush=True)
    r, _, _ = select.select([sys.stdin], [], [], 90)
    if not r:
        print()
        log('   keine Antwort')
        return None
    a = sys.stdin.readline().strip().lower()
    yes = a.startswith('j') or a.startswith('y')
    if not yes:
        print('>>> Was siehst du stattdessen? (kurz, Enter = überspringen) ', end='', flush=True)
        r, _, _ = select.select([sys.stdin], [], [], 120)
        note = sys.stdin.readline().strip() if r else ''
        if note:
            log(f'   gesehen: {note}')
            results.append({'test': 'Beobachtung', 'ok': True, 'detail': f'{question} -> {note}'})
    return yes


def check(name, ok, detail=''):
    results.append({'test': name, 'ok': bool(ok), 'detail': detail})
    log(('  OK    ' if ok else '  FEHLER') + f' {name}' + (f' – {detail}' if detail else ''))


def step(title):
    if abort.is_set():
        raise SystemExit(3)
    log('== ' + title)


# ---------------------------------------------------------------- watchdog
def watchdog(hub, pump_ch):
    low, fails = 0, 0
    while not abort.is_set():
        try:
            dev = http('GET', '/api/devices/' + hub, timeout=4).get('device') or {}
            pump = channels(dev).get(pump_ch, {})
            cpu = http('GET', '/api/cpuTemp/clean', timeout=4).get('data') or 0
            fails = 0
            low = low + 1 if (pump.get('rpm') or 0) < HUB_LIMITS['pump_min_rpm'] else 0
            reason = None
            if low >= 3:
                reason = f"Pumpe nur {pump.get('rpm')} U/min"
            elif (pump.get('temperature') or 0) > HUB_LIMITS['coolant_max_c']:
                reason = f"Kühlmittel {pump.get('temperature')} °C"
            elif cpu > HUB_LIMITS['cpu_max_c']:
                reason = f'CPU {cpu} °C'
            if reason:
                abort_reason.append(reason)
                log('!! WÄCHTER: ' + reason + ' – Abbruch, zurück zum Original-Dienst')
                abort.set()
                return
        except Exception as e:
            fails += 1
            if fails >= 5:
                abort_reason.append(f'Fork antwortet nicht ({e})')
                log('!! WÄCHTER: Fork antwortet nicht – Abbruch')
                abort.set()
                return
        abort.wait(1)


# ---------------------------------------------------------------- snapshot (original service)
def snapshot(out):
    devs = devices()
    pid = pid_of('openlinkhub')
    cpu, rss = usage(pid, 30) if pid else (None, None)
    json.dump({'devices': devs, 'cpu': cpu, 'rss': rss, 'time': time.time()}, open(out, 'w'), indent=1)
    log(f'Original-Dienst: {len(devs)} Geräte, CPU {cpu} % eines Kerns, Speicher {rss} MB (30 s gemessen)')


# ---------------------------------------------------------------- SCUF OMEGA (new driver, stage 1: read only)
def omega_part(odevs):
    step('OMEGA: Empfänger und Controller im Fork')
    omega = lambda ds: {s: d for s, d in ds.items() if 'SCUF OMEGA' in (d.get('product') or '')}
    t0, found = time.time(), {}
    while time.time() - t0 < 60 and not abort.is_set():
        found = omega(devices())
        ctrl = [d for d in found.values() if not d['device'].get('IsReceiver')]
        if ctrl and (ctrl[0]['device'].get('BatteryLevel') if ctrl[0]['device'].get('BatteryLevel') is not None else -1) >= 0:
            break
        abort.wait(2)
    recv = next(((s, d) for s, d in found.items() if d['device'].get('IsReceiver')), None)
    ctrl = next(((s, d) for s, d in found.items() if not d['device'].get('IsReceiver')), None)
    for d in found.values():
        log('   ' + json.dumps({k: d['device'].get(k) for k in ('Product', 'Serial', 'Firmware', 'SecondaryFirmware', 'BluetoothAddress',
                                                                     'BatteryLevel', 'Charging', 'Connected', 'ControllerConnected', 'Wired')}, ensure_ascii=False))
    check('Empfänger erkannt, Firmware gelesen', bool(recv) and bool(recv[1]['device'].get('Firmware')), '' if recv else 'kein Empfänger')
    check('Controller erkannt (Seriennummer, Firmware)', bool(ctrl) and bool(ctrl[1]['device'].get('Serial')) and bool(ctrl[1]['device'].get('Firmware')),
          '' if ctrl else 'kein Controller – ist er eingeschaltet und am Empfänger (weiß)?')
    if not ctrl:
        return
    serial, cdev = ctrl[0], ctrl[1]['device']
    check('Akku gelesen', (cdev.get('BatteryLevel') if cdev.get('BatteryLevel') is not None else -1) >= 0, f"{cdev.get('BatteryLevel')} %")
    check('Controller als verbunden gemeldet', cdev.get('Connected') is True)
    countdown(30, 'Der Treiber hält die Sitzungen mit Keep-Alive offen (alle 5 s)')
    now = http('GET', '/api/devices/' + serial).get('device') or {}
    check('nach 30 s weiterhin verbunden (Keep-Alive)', now.get('Connected') is True, f"Akku {now.get('BatteryLevel')} %")
    if not os.environ.get('HWSAFE'):
        others = {s for s in devices() if s not in found}
        check('alle anderen Geräte wie im Original', others == {s for s in odevs if s not in omega(odevs)},
              f'Fork {len(others)} / Original {len(odevs)}')
    omega_lighting(serial)


def prompt(text, seconds=300):
    """waits for Enter from the person at the machine; False without a terminal or answer"""
    if not sys.stdin.isatty():
        log(f'   (keine Konsole: {text})')
        return False
    print(f'\n>>> {text} – danach Enter drücken ', end='', flush=True)
    r, _, _ = select.select([sys.stdin], [], [], seconds)
    if not r:
        print()
        log('   keine Antwort')
        return False
    sys.stdin.readline()
    return True


def omega_state():
    """(receiver serial, receiver device, controller serial, controller device) from the fork, None when missing"""
    found = {s: d for s, d in devices().items() if 'SCUF OMEGA' in (d.get('product') or '')}
    recv = next(((s, d['device']) for s, d in found.items() if d['device'].get('IsReceiver')), (None, None))
    ctrl = next(((s, d['device']) for s, d in found.items() if not d['device'].get('IsReceiver')), (None, None))
    return recv[0], recv[1], ctrl[0], ctrl[1]


def wait_until(test, seconds, text):
    t0 = time.time()
    print(f'   … {text} (bis {seconds} s) ', end='', flush=True)
    while time.time() - t0 < seconds and not abort.is_set():
        print('.', end='', flush=True)
        try:
            state = omega_state()
            if test(*state):
                print()
                return True, state, time.time() - t0
        except Exception:
            pass
        abort.wait(2)
    print()
    return False, omega_state(), time.time() - t0


def omega_live(odevs):
    """controller off / on, receiver unplugged / plugged, cable on / off, profile switch – guided, with Enter"""
    step('OMEGA: Ausgangslage')
    ok, (rs, rd, cs, cd), _ = wait_until(lambda rs, rd, cs, cd: cd and cd.get('Connected'), 60, 'warten auf den Controller')
    check('Empfänger und Controller verbunden', ok, f'Empfänger {rs}, Controller {cs}')
    if not ok:
        return
    serial = cs

    step('OMEGA: Profilwechsel')
    p0, count = cd.get('ActiveProfile'), cd.get('ProfileCount') or 3
    p1 = (p0 + 1) % count
    r = http('POST', '/api/ui/omega/profile', {'deviceId': serial, 'profile': p1})
    now = http('GET', '/api/devices/' + serial).get('device') or {}
    check(f'Profil {p0} -> {p1} (vom Controller zurückgelesen)', r.get('status') == 1 and now.get('ActiveProfile') == p1, r.get('message', ''))
    seen = ask('Hat der Controller den Profilwechsel angezeigt (z. B. kurz geblinkt / andere Anzeige)?')
    log(f'   Anzeige beim Profilwechsel: {seen}')
    r = http('POST', '/api/ui/omega/profile', {'deviceId': serial, 'profile': p0})
    now = http('GET', '/api/devices/' + serial).get('device') or {}
    check(f'zurück auf Profil {p0}', r.get('status') == 1 and now.get('ActiveProfile') == p0, r.get('message', ''))

    step('OMEGA: Controller aus und wieder an')
    if prompt('Schalte den Controller jetzt AUS (PS-Taste lange halten)'):
        ok, st, t = wait_until(lambda rs, rd, cs, cd: cd is not None and not cd.get('Connected'), 40, 'warten, bis der Treiber es merkt')
        check('Treiber meldet Controller getrennt', ok, f'nach {t:.0f} s, Empfänger meldet verbunden={st[1].get("ControllerConnected") if st[1] else None}')
    if prompt('Schalte den Controller wieder EIN (PS-Taste)'):
        ok, st, t = wait_until(lambda rs, rd, cs, cd: cd is not None and cd.get('Connected') and (cd.get('BatteryLevel') or -1) >= 0, 60, 'warten auf das Wiederverbinden')
        check('Controller wieder verbunden, Akku gelesen', ok, f'nach {t:.0f} s, Akku {st[3].get("BatteryLevel") if st[3] else None} %')

    step('OMEGA: Empfänger abziehen und wieder einstecken')
    if prompt('Zieh den Empfänger jetzt AB'):
        ok, st, t = wait_until(lambda rs, rd, cs, cd: rs is None or (cd is not None and not cd.get('Connected')), 30, 'warten, bis der Fork es merkt')
        check('Empfänger weg / Controller getrennt', ok, f'nach {t:.0f} s, Empfänger noch gelistet: {st[0] is not None}')
    if prompt('Steck den Empfänger wieder EIN (gleicher Anschluss)'):
        ok, st, t = wait_until(lambda rs, rd, cs, cd: rs is not None and rd.get('ControllerConnected') and cd is not None and cd.get('Connected'), 90,
                               'warten auf Empfänger und Controller')
        check('Empfänger wieder erkannt, Controller wieder verbunden', ok, f'nach {t:.0f} s')

    step('OMEGA: USB-Kabel am Controller')
    if prompt('Steck das USB-Kabel an den Controller (anderes Ende am PC)'):
        ok, st, t = wait_until(lambda rs, rd, cs, cd: cd is not None and cd.get('Wired') and cd.get('Connected'), 40, 'warten auf den Controller am Kabel')
        log(f'   Empfänger: {st[0]} verbunden={st[1].get("ControllerConnected") if st[1] else None}; Controller: Kabel={st[3].get("Wired") if st[3] else None}')
        check('Controller am Kabel erkannt', ok, f'nach {t:.0f} s, Akku {st[3].get("BatteryLevel") if st[3] else None} %')
    if prompt('Zieh das USB-Kabel wieder AB'):
        ok, st, t = wait_until(lambda rs, rd, cs, cd: cd is not None and not cd.get('Wired') and cd.get('Connected'), 40, 'warten, bis der Empfänger ihn wieder übernimmt')
        check('Controller nach dem Kabel wieder über den Empfänger da', ok, f'nach {t:.0f} s')

    if not os.environ.get('HWSAFE'):
        others_ok(odevs)


def omega_cable(odevs):
    """cable mode only: connectivity switch to cable, controller as 1b1c:3a28, then back to wireless"""
    step('OMEGA: Kabelbetrieb')
    if not prompt('Stell den Verbindungsschalter des Controllers auf KABEL und steck das USB-Kabel an (anderes Ende am PC)'):
        return
    ok, st, t = wait_until(lambda rs, rd, cs, cd: cd is not None and cd.get('Wired') and cd.get('Connected'), 60, 'warten auf den Controller am Kabel')
    log(f'   Empfänger: {st[0]} verbunden={st[1].get("ControllerConnected") if st[1] else None}; Controller: Kabel={st[3].get("Wired") if st[3] else None}')
    check('Controller am Kabel erkannt (1b1c:3a28)', ok, f'nach {t:.0f} s')
    if ok:
        cd = st[3]
        check('am Kabel: Firmware, Akku, Manifest, Licht gelesen',
              bool(cd.get('Firmware')) and (cd.get('BatteryLevel') if cd.get('BatteryLevel') is not None else -1) >= 0 and cd.get('ProfileCount') == 3
              and str(cd.get('ActiveProfile')) in (cd.get('Lighting') or {}),
              f"Firmware {cd.get('Firmware')}, Akku {cd.get('BatteryLevel')} %, lädt {cd.get('Charging')}, Profile {cd.get('ProfileCount')}, Helligkeit {cd.get('Brightness')}")
        countdown(20, 'Keep-Alive am Kabel')
        now = http('GET', '/api/devices/' + st[2]).get('device') or {}
        check('am Kabel nach 20 s weiterhin verbunden', now.get('Connected') is True and now.get('Wired') is True)
    if prompt('Zieh das USB-Kabel ab, stell den Schalter wieder auf FUNK (Wireless) und schalte den Controller wieder EIN (PS-Taste) – er geht beim Umschalten aus'):
        ok, st, t = wait_until(lambda rs, rd, cs, cd: cd is not None and not cd.get('Wired') and cd.get('Connected'), 90, 'warten, bis der Empfänger ihn übernimmt')
        check('Controller wieder über den Empfänger da', ok, f'nach {t:.0f} s; Empfänger meldet verbunden={st[1].get("ControllerConnected") if st[1] else None}, '
              f'Controller gelistet={st[2] is not None}')
        if not ok:
            for line in open('/var/lib/openlinkhub-forktest/stdout.log', errors='replace').read().splitlines()[-400:]:
                if 'OMEGA' in line and ('warn' in line or 'error' in line):
                    log('   Fork: ' + line[:220])
    if not os.environ.get('HWSAFE'):
        others_ok(odevs)


def omega_inputs():
    """(joystick path, keyboard event path) of the SCUF OMEGA receiver, found through sysfs"""
    kbd, usb = None, None
    for ev in glob.glob('/sys/class/input/event*'):
        try:
            name = open(ev + '/device/name').read().strip()
        except OSError:
            continue
        if 'SCUF OMEGA' in name and name.endswith('Keyboard'):
            real = os.path.realpath(ev)
            kbd = '/dev/input/' + os.path.basename(ev)
            usb = real[:real.rfind('/', 0, real.find(':1.'))] + '/'
    js = None
    if usb:
        for j in glob.glob('/sys/class/input/js*'):
            if os.path.realpath(j).startswith(usb):
                js = '/dev/input/' + os.path.basename(j)
    return js, kbd


def listen_inputs(js, kbd, seconds):
    """joystick buttons and keyboard key codes pressed during the time. Only listens: the devices are NEVER
    grabbed (a grab once left keys of the controller keyboard stuck for the whole desktop)"""
    fds, buttons, keys = {}, [], []
    for path in (js, kbd):
        if path:
            fds[os.open(path, os.O_RDONLY | os.O_NONBLOCK)] = path
    try:
        end = time.time() + seconds
        while time.time() < end:
            r, _, _ = select.select(list(fds), [], [], max(0, end - time.time()))
            for f in r:
                if fds[f] == js:
                    data = os.read(f, 8 * 64)
                    for i in range(0, len(data) - 7, 8):
                        _, value, typ, number = struct.unpack('<IhBB', data[i:i + 8])
                        if typ == 1 and value == 1 and number not in buttons:
                            buttons.append(number)
                else:
                    data = os.read(f, 24 * 64)
                    for i in range(0, len(data) - 23, 24):
                        _, _, typ, code, value = struct.unpack('<qqHHi', data[i:i + 24])
                        if typ == 1 and value == 1 and code not in keys:
                            keys.append(code)
    finally:
        for f in fds:
            os.close(f)
    return buttons, keys


def omega_remap(odevs):
    """stage 3: key assignment through the real driver; what arrives on the PC is checked automatically"""
    step('OMEGA Stufe 3: Tastenbelegung über den Treiber')
    ok, (rs, rd, serial, dev), _ = wait_until(lambda rs, rd, cs, cd: cd and cd.get('Connected') and cd.get('KeyAssignments'), 60, 'warten auf den Controller')
    check('Controller verbunden, Belegung gelesen', ok)
    if not ok:
        return
    prof = dev.get('ActiveProfile')
    ka = (dev.get('KeyAssignments') or {}).get(str(prof)) or {}
    check('26 umbelegbare Tasten gelesen', len(dev.get('Remappable') or []) == 26 and len(ka) == 26, f"{len(dev.get('Remappable') or [])} / {len(ka)}")
    g1, g5 = ka.get('24'), ka.get('28')
    log(f'   Profil {prof}: G1 {g1}, G5 {g5}, Makro max {dev.get("MaxMacroEvents")}')
    js, kbd = omega_inputs()
    check('Eingabegeräte des Empfängers gefunden', bool(js and kbd), f'{js} / {kbd}')
    if not (js and kbd and g1 and g5):
        return

    def assign(button, a):
        return http('POST', '/api/ui/omega/remap', {'deviceId': serial, 'profile': prof, 'button': button, 'assignment': a}).get('status') == 1

    def press(what, seconds=4):
        if not sys.stdin.isatty():
            return [], []
        print(f'\n>>> Enter drücken, dann {seconds} s lang mehrmals {what} drücken ', end='', flush=True)
        r, _, _ = select.select([sys.stdin], [], [], 300)
        if not r:
            return [], []
        sys.stdin.readline()
        got = listen_inputs(js, kbd, seconds)
        log(f'   {what}: Joystick {got[0]}, Tasten {got[1]}')
        return got

    cross = press('KREUZ (✕)')[0]
    try:
        check('G1 -> ✕ geschrieben und zurückgelesen', assign(24, {'Type': 1, 'Target': 8}))
        b, _ = press('G1')
        check('G1 kommt als ✕ an', bool(cross) and b == cross, f'{b} / ✕ {cross}')
        check('G5 -> Taste F13 geschrieben', assign(28, {'Type': 2, 'Key': 104}))
        _, k = press('G5')
        check('G5 kommt als F13 an', k == [183], f'{k}')
        check('G5 -> Umschalt + F13 geschrieben', assign(28, {'Type': 2, 'Key': 104, 'Modifiers': [225]}))
        _, k = press('G5')
        check('G5 kommt als Umschalt + F13 an', set(k) == {42, 183}, f'{k}')
        macro = [{'Type': 0, 'Value': 105}, {'Type': 4, 'Value': 60}, {'Type': 1, 'Value': 105},
                 {'Type': 0, 'Value': 106}, {'Type': 4, 'Value': 60}, {'Type': 1, 'Value': 106}]
        check('G5 -> Makro F14, F15 geschrieben', assign(28, {'Type': 3, 'Macro': macro}))
        _, k = press('G5 (je Druck: F14 und F15)')
        check('G5 kommt als Makro F14 F15 an', k[:2] == [184, 185], f'{k}')
    finally:
        r1, r5 = assign(24, g1), assign(28, g5)
        now = http('GET', '/api/devices/' + serial).get('device') or {}
        back = (now.get('KeyAssignments') or {}).get(str(prof)) or {}
        check('G1 und G5 wie am Anfang (laut Controller)', r1 and r5 and back.get('24') == g1 and back.get('28') == g5,
              f"G1 {back.get('24')}, G5 {back.get('28')}")
    b, k = press('G1 und G5')
    check('G1 und G5 lösen nichts mehr aus', b == [] and k == [], f'Joystick {b}, Tasten {k}')
    check('Controller weiterhin verbunden', (http('GET', '/api/devices/' + serial).get('device') or {}).get('Connected') is True)


def listen_axis(js, axis, seconds):
    """largest deflection of one joystick axis during the time (only listens)"""
    fd, best = os.open(js, os.O_RDONLY | os.O_NONBLOCK), 0
    try:
        end = time.time() + seconds
        while time.time() < end:
            r, _, _ = select.select([fd], [], [], max(0, end - time.time()))
            if r:
                data = os.read(fd, 8 * 64)
                for i in range(0, len(data) - 7, 8):
                    _, value, typ, number = struct.unpack('<IhBB', data[i:i + 8])
                    if typ == 2 and number == axis and abs(value) > abs(best):
                        best = value
    finally:
        os.close(fd)
    return best


def omega_settings(odevs):
    """stage 4: polling, sleep, SOCD, stick / trigger settings through the driver; everything is set back"""
    step('OMEGA Stufe 4: Einstellungen über den Treiber')
    ok, (rs, rd, serial, dev), _ = wait_until(lambda rs, rd, cs, cd: cd and cd.get('Connected') and cd.get('StickSettings'), 60, 'warten auf den Controller')
    check('Controller verbunden, Einstellungen gelesen', ok)
    if not ok:
        return
    prof = str(dev.get('ActiveProfile'))
    orig = {k: json.loads(json.dumps(dev.get(k))) for k in ('PollingRate', 'Sleep', 'SocdMode', 'StickSensitivity', 'TriggerSensitivity', 'StickSettings', 'TriggerSettings')}
    log(f"   Polling {orig['PollingRate']}, Schlaf {orig['Sleep']}, SOCD {orig['SocdMode']}")
    log(f"   Profil {prof} links: Stick {orig['StickSensitivity'][prof]['0']} {orig['StickSettings'][prof]['0']}, Trigger {orig['TriggerSensitivity'][prof]['0']} {orig['TriggerSettings'][prof]['0']}")
    check('vorgegebene Kurven gelesen', len(dev.get('PredefinedStick') or []) == 4 and len(dev.get('PredefinedTrigger') or []) == 4)
    js, _ = omega_inputs()

    def setting(name, value, side=0):
        return http('POST', '/api/ui/omega/setting', {'deviceId': serial, 'setting': name, 'profile': int(prof), 'side': side, 'value': value}).get('status') == 1

    def push(what):
        if not js or not sys.stdin.isatty():
            return None
        print(f'\n>>> Enter drücken, dann 3 s lang den LINKEN Stick ganz nach {what} drücken und halten ', end='', flush=True)
        r, _, _ = select.select([sys.stdin], [], [], 300)
        if not r:
            return None
        sys.stdin.readline()
        v = listen_axis(js, 0, 3)
        log(f'   linke X-Achse: {v}')
        return v

    stick0 = dict(orig['StickSettings'][prof]['0'])
    try:
        check('Schlafzeit 900 s (zurückgelesen)', setting('sleep', {'Enabled': orig['Sleep']['Enabled'], 'Timeout': 900}))
        check('SOCD geändert (zurückgelesen)', setting('socd', 1 if orig['SocdMode'] != 1 else 0))
        sens = dict(orig['StickSensitivity'][prof]['0'])
        sens['MinDeadzone'] = min(100, sens['MinDeadzone'] + 5)
        check('Stick-Totzone links +5 (zurückgelesen)', setting('stickSensitivity', sens))
        trig = dict(orig['TriggerSettings'][prof]['0'])
        trig['ActuationPoint'] = trig['ActuationPoint'] + 1 if trig['ActuationPoint'] < 10 else trig['ActuationPoint'] - 1
        check('Trigger-Auslösepunkt links geändert (zurückgelesen)', setting('triggerSettings', trig))
        before = push('RECHTS')
        inv = dict(stick0)
        inv['InvertX'] = not stick0['InvertX']
        check('linke X-Achse umgekehrt (zurückgelesen)', setting('stickSettings', inv))
        after = push('RECHTS')
        if before is not None and after is not None:
            check('Umkehrung kommt am Gamepad an', before > 10000 and after < -10000 or before < -10000 and after > 10000, f'vorher {before}, nachher {after}')
        p0 = orig['PollingRate']   # last: a polling change might make the radio link resync
        check('Polling geändert (zurückgelesen)', setting('pollingRate', 2 if p0 != 2 else 3))
    finally:
        back = [setting('sleep', orig['Sleep']), setting('socd', orig['SocdMode']),
                setting('stickSensitivity', orig['StickSensitivity'][prof]['0']), setting('triggerSettings', orig['TriggerSettings'][prof]['0']),
                setting('stickSettings', stick0), setting('pollingRate', orig['PollingRate'])]
        now = http('GET', '/api/devices/' + serial).get('device') or {}
        same = all(json.dumps(now.get(k), sort_keys=True) == json.dumps(orig[k], sort_keys=True) for k in orig)
        check('alles wieder wie am Anfang (laut Controller)', all(back) and same, f'Antworten {back}')
    v = push('RECHTS')
    if v is not None:
        check('linke X-Achse wieder normal', (v > 10000) == ((before or 0) > 10000), f'{v}')
    check('Controller weiterhin verbunden', (http('GET', '/api/devices/' + serial).get('device') or {}).get('Connected') is True)


def omega_touchpad_device():
    for ev in glob.glob('/sys/class/input/event*'):
        try:
            name = open(ev + '/device/name').read().strip()
        except OSError:
            continue
        if 'SCUF OMEGA' in name and name.endswith('Touchpad'):
            return '/dev/input/' + os.path.basename(ev)
    return None


def count_events(path, seconds):
    """number of input events on a device during the time (only listens)"""
    fd, n = os.open(path, os.O_RDONLY | os.O_NONBLOCK), 0
    try:
        end = time.time() + seconds
        while time.time() < end:
            r, _, _ = select.select([fd], [], [], max(0, end - time.time()))
            if r:
                n += len(os.read(fd, 24 * 64)) // 24
    finally:
        os.close(fd)
    return n


def omega_info(odevs):
    """stage 5: information values and the touchpad switch through the driver; the touchpad is set back"""
    step('OMEGA Stufe 5: Infos und Touchpad über den Treiber')
    ok, (rs, rd, serial, dev), _ = wait_until(lambda rs, rd, cs, cd: cd and cd.get('Connected') and cd.get('BatteryStats'), 60, 'warten auf den Controller')
    check('Controller verbunden, Infos gelesen', ok)
    if not ok:
        return
    for k in ('TouchpadEnabled', 'AudioIo', 'Sidetone', 'InternalMic', 'Imu', 'BatteryStats', 'Radio'):
        log(f'   {k}: {json.dumps(dev.get(k), ensure_ascii=False)}')
    presses = dev.get('ButtonPresses') or {}
    log(f'   Tastendrücke: {len(presses)} Tasten, zusammen {sum(presses.values())}')
    bs = dev.get('BatteryStats') or {}
    check('Akku-Statistik plausibel', 3000 <= (bs.get('VoltageMv') or 0) <= 4500, f"{bs.get('VoltageMv')} mV")
    check('Audio, Mithörton, Mikrofon, Bewegungssensor gelesen', all(dev.get(k) is not None for k in ('AudioIo', 'Sidetone', 'InternalMic', 'Imu')))
    check('Tastendruck-Zähler gelesen', len(presses) == 30, f'{len(presses)}')
    t0 = dev.get('TouchpadEnabled')
    check('Touchpad-Zustand gelesen', t0 is not None, f'{t0}')
    if t0 is None:
        return
    tp = omega_touchpad_device()

    def setting(v):
        return http('POST', '/api/ui/omega/setting', {'deviceId': serial, 'setting': 'touchpad', 'value': v}).get('status') == 1

    def swipe(text):
        if not tp or not sys.stdin.isatty():
            return None
        print(f'\n>>> Enter drücken, dann 3 s lang mit dem Finger über das TOUCHPAD wischen ({text}) ', end='', flush=True)
        r, _, _ = select.select([sys.stdin], [], [], 300)
        if not r:
            return None
        sys.stdin.readline()
        n = count_events(tp, 3)
        log(f'   Touchpad-Ereignisse ({text}): {n}')
        return n

    try:
        before = swipe(f'Touchpad jetzt {"an" if t0 else "aus"}')
        check(f'Touchpad {"aus" if t0 else "an"} geschaltet (zurückgelesen)', setting(not t0))
        after = swipe(f'Touchpad jetzt {"aus" if t0 else "an"}')
        if before is not None and after is not None:
            on, off = (before, after) if t0 else (after, before)
            check('Touchpad an liefert Eingaben, aus nicht', on > 0 and off == 0, f'an {on}, aus {off}')
    finally:
        check('Touchpad wie am Anfang (zurückgelesen)', setting(t0))
    check('Controller weiterhin verbunden', (http('GET', '/api/devices/' + serial).get('device') or {}).get('Connected') is True)


def listen_stick(js, ax, ay, seconds):
    """largest deflections (min / max of x and y) of a stick during the time (only listens)"""
    fd, lo, hi = os.open(js, os.O_RDONLY | os.O_NONBLOCK), {ax: 0, ay: 0}, {ax: 0, ay: 0}
    try:
        end = time.time() + seconds
        while time.time() < end:
            r, _, _ = select.select([fd], [], [], max(0, end - time.time()))
            if r:
                data = os.read(fd, 8 * 64)
                for i in range(0, len(data) - 7, 8):
                    _, value, typ, number = struct.unpack('<IhBB', data[i:i + 8])
                    if typ == 2 and number in lo:
                        lo[number], hi[number] = min(lo[number], value), max(hi[number], value)
    finally:
        os.close(fd)
    return lo, hi


# input id, name, resting step, motion step, joystick axes (xpad: 0/1 left stick, 2 L2, 3/4 right stick, 5 R2)
CALIBRATION_INPUTS = [
    (0, 'linken Trigger (L2)', 0, 2, (2,)),
    (1, 'rechten Trigger (R2)', 1, 3, (5,)),
    (2, 'linken Stick', 4, 5, (0, 1)),
    (3, 'rechten Stick', 6, 7, (3, 4)),
]


def omega_calibration(odevs):
    """stage 6: guided calibration; asks per input, nothing is stored before the explicit apply of that input"""
    step('OMEGA Stufe 6: Kalibrierung (geführt, pro Bauteil)')
    ok, (rs, rd, serial, dev), _ = wait_until(lambda rs, rd, cs, cd: cd and cd.get('Connected'), 60, 'warten auf den Controller')
    check('Controller verbunden', ok)
    if not ok:
        return
    js, _ = omega_inputs()

    def calib(action, **kw):
        return http('POST', '/api/ui/omega/calibration', dict({'deviceId': serial, 'action': action}, **kw))

    def state():
        return (http('GET', '/api/devices/' + serial).get('device') or {}).get('Calibration') or {}

    def wait_step(step_no, seconds):
        t0 = time.time()
        print('   … Messung läuft ', end='', flush=True)
        while time.time() - t0 < seconds:
            st = state()
            if st.get('Step') == step_no and st.get('Status') not in (None, -1, 0):
                print()
                return st
            print('.', end='', flush=True)
            abort.wait(1)
        print()
        return state()

    def measure(name, axes, stick):
        if not js or not sys.stdin.isatty():
            return None
        what = 'mehrmals ganz am Rand im Kreis drehen' if stick else 'ganz durchdrücken'
        print(f'\n>>> Enter drücken, dann 4 s lang den {name} {what} ', end='', flush=True)
        r, _, _ = select.select([sys.stdin], [], [], 300)
        if not r:
            return None
        sys.stdin.readline()
        if stick:
            lo, hi = listen_stick(js, axes[0], axes[1], 4)
            log(f'   {name}: X {lo[axes[0]]}..{hi[axes[0]]}, Y {lo[axes[1]]}..{hi[axes[1]]}')
            return min(-lo[axes[0]], hi[axes[0]], -lo[axes[1]], hi[axes[1]])
        v = listen_axis(js, axes[0], 4)
        log(f'   {name}: {v}')
        return v

    h0 = calib('history')
    log(f"   Kalibrier-Verlauf vorher: {h0.get('data')}")
    check('Kalibrier-Verlauf gelesen', h0.get('status') == 1)
    any_applied = False
    for inp, name, rest, motion, axes in CALIBRATION_INPUTS:
        stick = len(axes) == 2
        if not ask(f'Den {name} kalibrieren? (Alte Werte bleiben, bis du am Ende ausdrücklich bestätigst.)'):
            continue
        before = measure(name, axes, stick)
        current = None
        try:
            # what the user has to do for this measurement
            rest_todo = ('nach dem Enter den Stick in EINE Richtung (hoch, runter, links oder rechts) drücken und LANGSAM zur Mitte zurückführen, dann loslassen'
                         if stick else 'nach dem Enter den Trigger 3 Sekunden NICHT berühren')
            if not prompt(f'{name}: {rest_todo}'):
                continue
            current = rest
            check(f'{name}: Ruhe-Messung gestartet', calib('start', step=rest).get('status') == 1)
            st = wait_step(rest, 30 if stick else 20)
            log(f'   Controller meldet: {st}')
            check(f'{name}: Ruhe-Messung fertig', st.get('Step') == rest and st.get('Status') == 1, f'{st}')
            if st.get('Status') != 1:
                continue
            todo = ('nach dem Enter 3-mal IM UHRZEIGERSINN und 3-mal GEGEN den Uhrzeigersinn ganz am Rand drehen' if stick
                    else 'nach dem Enter 3-mal GANZ DURCHDRÜCKEN und wieder LOSLASSEN')
            if not prompt(f'{name}: {todo}'):
                continue
            current = motion
            check(f'{name}: Bewegungs-Messung gestartet', calib('start', step=motion).get('status') == 1)
            st = wait_step(motion, 40 if stick else 20)
            log(f'   Controller meldet: {st}')
            check(f'{name}: Bewegungs-Messung fertig', st.get('Step') == motion and st.get('Status') == 1, f'{st}')
            if st.get('Status') != 1:
                continue
            current = None
            if ask(f'Beide Messungen fertig. Neue Kalibrierung für den {name} jetzt ÜBERNEHMEN?'):
                check(f'{name}: Übernehmen angenommen', calib('apply', inputs=[inp]).get('status') == 1)
                t0 = time.time()
                while time.time() - t0 < 10 and inp not in (state().get('Applied') or []):
                    abort.wait(1)
                done = inp in (state().get('Applied') or [])
                any_applied = any_applied or done
                check(f'{name}: Controller bestätigt die Übernahme', done, f"{state().get('Applied')}")
            else:
                log(f'   {name}: nicht übernommen – alte Kalibrierung bleibt')
        finally:
            if current is not None:
                log(f'   Abbruch von Schritt {current} – alte Kalibrierung bleibt')
                calib('abort', step=current)
        after = measure(name, axes, stick)
        if after is not None:
            check(f'{name}: erreicht nach der Kalibrierung den vollen Weg', after >= 32000, f'vorher {before}, nachher {after}')
    h1 = calib('history')
    log(f"   Kalibrier-Verlauf nachher: {h1.get('data')}")
    if any_applied:
        check('Kalibrier-Verlauf hat sich geändert', h1.get('data') != h0.get('data'))
    check('Controller weiterhin verbunden', (http('GET', '/api/devices/' + serial).get('device') or {}).get('Connected') is True)


def omega_lighting(serial):
    """stage 2: brightness (existing API) and lighting (/api/ui/omega/lighting) through the real driver;
    asks j/n for every visible step and ALWAYS restores brightness and effect of the active profile"""
    step('OMEGA Stufe 2: Helligkeit und Licht über den Treiber')
    dev = http('GET', '/api/devices/' + serial).get('device') or {}
    prof, b0 = dev.get('ActiveProfile'), dev.get('Brightness')
    lights = dev.get('Lighting') or {}
    l0 = lights.get(str(prof))
    log(f"   Profile {dev.get('ProfileCount')}, aktiv {prof}, Helligkeit {b0}, LEDs {dev.get('Leds')}, Effekte {dev.get('EffectTypes')}")
    for k in sorted(lights):
        log(f'   Licht Profil {k}: {json.dumps(lights[k])}')
    check('Manifest gelesen (3 Profile, 11 LEDs)', dev.get('ProfileCount') == 3 and len(dev.get('Leds') or []) == 11)
    check('Helligkeit und Licht des aktiven Profils gelesen', isinstance(b0, int) and l0 is not None, f'Helligkeit {b0}, Licht {l0}')
    if not isinstance(b0, int) or l0 is None:
        return
    leds = dev.get('Leds')

    def bright(v):
        return http('POST', '/api/brightness/gradual', {'deviceId': serial, 'brightness': v}).get('status') == 1

    def light(effect):
        return http('POST', '/api/ui/omega/lighting', {'deviceId': serial, 'profile': prof, 'effect': effect}).get('status') == 1

    red = {'Type': 1, 'Color': {'Red': 255, 'Green': 0, 'Blue': 0}, 'Leds': leds}
    green_g = {'Type': 1, 'Color': {'Red': 0, 'Green': 255, 'Blue': 0}, 'Leds': [0, 1, 2, 3, 4]}
    wave = {'Type': 6, 'Speed': 2, 'Direction': 0, 'Leds': leds}
    shift = {'Type': 4, 'Speed': 1, 'ColorMode': 2, 'Color1': {'Red': 255, 'Green': 160, 'Blue': 0}, 'Color2': {'Red': 0, 'Green': 200, 'Blue': 255}, 'Leds': leds}
    try:
        check('Helligkeit gleicher Wert', bright(b0))
        check('Sichtprüfung: keine Änderung', ask('Sieht das Licht noch genauso aus wie vorher?'))
        check('Helligkeit 30', bright(30))
        check('Sichtprüfung: dunkler', ask('Ist das Licht jetzt deutlich DUNKLER?'))
        check('Helligkeit zurück', bright(b0))
        check('Licht: alles rot', light(red))
        check('Sichtprüfung: alles rot', ask('Leuchten G-Tasten UND Lichtleiste ROT?'))
        check('Licht: nur G1-G5 grün', light(green_g))
        check('Sichtprüfung: G grün, Leiste aus', ask('Sind die G-Tasten GRÜN und die Lichtleiste AUS?'))
        check('Licht: Regenbogenwelle schnell nach links', light(wave))
        check('Sichtprüfung: Regenbogenwelle', ask('Läuft eine schnelle bunte REGENBOGEN-WELLE nach links?'))
        check('Licht: Farbwechsel orange / hellblau', light(shift))
        check('Sichtprüfung: Farbwechsel', ask('Wechselt das Licht zwischen ORANGE und HELLBLAU?'))
        now = http('GET', '/api/devices/' + serial).get('device') or {}
        check('Treiber merkt sich den gesetzten Effekt', ((now.get('Lighting') or {}).get(str(prof)) or {}).get('Type') == 4)
    finally:
        light(l0)
        bright(b0)
        abort.wait(1)
        now = http('GET', '/api/devices/' + serial).get('device') or {}
        back = (now.get('Lighting') or {}).get(str(prof))
        check('Ausgangszustand wiederhergestellt (laut Treiber)', now.get('Brightness') == b0 and back == l0, f'{now.get("Brightness")} / {back}')
    check('Sichtprüfung: wie am Anfang', ask('Leuchtet der Controller wieder wie am Anfang?'))


# ---------------------------------------------------------------- the test run (fork)
def original_devices():
    """devices of the user's running service (GET only, port 27003) – used by the safe single-device test"""
    with urllib.request.urlopen('http://127.0.0.1:27003/api/devices/', timeout=6) as r:
        return {k: v.get('Product') for k, v in (json.load(r).get('devices') or {}).items() if not v.get('Hidden')}


def others_ok(odevs):
    """safe mode: the user's own service still has all its devices; full mode: the fork has the same others"""
    if os.environ.get('HWSAFE'):
        now = original_devices()
        check('dein OpenLinkHub-Dienst hat weiterhin alle seine Geräte', set(now) == set(odevs), ', '.join(sorted(now.values())))
        return
    if not os.environ.get('HWSAFE'):
        others_ok(odevs)


SAFE_MODES = {'omega': 'omega_part', 'omegalive': 'omega_live', 'omegacable': 'omega_cable', 'omegaremap': 'omega_remap',
              'omegasettings': 'omega_settings', 'omegainfo': 'omega_info'}


def run(orig_file):
    if os.environ.get('HWSAFE'):   # single-device test next to the running service: no hub, no watchdog
        mode = os.environ.get('HWONLY', '')
        odevs = original_devices()
        log(f"   dein Dienst läuft mit: {', '.join(sorted(odevs.values()))}")
        globals()[SAFE_MODES[mode]]({})
        others_ok(odevs)
        step('Fertig')
        return
    orig = json.load(open(orig_file))
    odevs = orig['devices']
    hub = find(odevs, lambda d: any(c.get('AIO') for c in channels(d['device']).values()))
    pump_ch = next((k for k, c in channels(odevs[hub]['device']).items() if c.get('AIO')), None) if hub else None
    ram = find(odevs, lambda d: d['category'] == 'memory')
    kbd = find(odevs, lambda d: d['category'] == 'keyboard')

    step('Warten, bis der Fork die Geräte gefunden hat')
    t0, devs = time.time(), {}
    while time.time() - t0 < 90:
        try:
            devs = devices()
            if hub in devs and (channels(devs[hub]['device']).get(pump_ch, {}).get('rpm') or 0) > 0:
                break
        except Exception:
            pass
        time.sleep(2)
    else:
        check('Fork startet und findet den Hub mit laufender Pumpe', False, 'nach 90 s nicht bereit')
        raise SystemExit(2)
    check('Fork startet und findet den Hub mit laufender Pumpe', True, f'{time.time() - t0:.0f} s')
    threading.Thread(target=watchdog, args=(hub, pump_ch), daemon=True).start()
    fork = pid_of('olh-fork')

    # ---- 6 LCD as a function: also the whole short run "lcd" (only the LCD memory)
    def lcd_part(steady=100):
        lcd_ch = next(iter((devs[hub]['device'].get('DeviceProfile') or {}).get('LCDModes') or {}), None)
        if lcd_ch is not None:
            step('6 LCD: GIF mit Uhrzeit und CPU-Temperatur')
            prof = devs[hub]['device']['DeviceProfile']
            mode0 = (prof.get('LCDModes') or {}).get(lcd_ch, 0)
            cpu_idle, rss_idle = usage(fork, 30) if fork else (None, None)
            log(f'   Fork, LCD im bisherigen Modus: CPU {cpu_idle} % eines Kerns, Speicher {rss_idle} MB')
            gif = open(os.path.join(os.environ.get('REPO', '.'), 'database/lcd/images/openlinkhub.gif'), 'rb').read()
            boundary = uuid.uuid4().hex
            body = (f'--{boundary}\r\nContent-Disposition: form-data; name="animationFile"; filename="hwtestgif.gif"\r\nContent-Type: image/gif\r\n\r\n').encode() + gif + f'\r\n--{boundary}--\r\n'.encode()
            up = http('POST', '/api/lcd/upload', raw=body, ctype=f'multipart/form-data; boundary={boundary}', timeout=30)
            names = [i['name'] for i in http('GET', '/api/ui/lcd/images').get('data', [])]
            check('GIF hochgeladen', up.get('status') == 1 and 'hwtestgif' in names, up.get('message', ''))
            layout = {'image': 'hwtestgif', 'zoom': 1, 'offsetX': 0, 'offsetY': 0, 'background': '#000000', 'overlays': [
                {'type': 'time', 'x': 0.5, 'y': 0.42, 'size': 90, 'color': '#ffffff'},
                {'type': 'value', 'sensor': 'cpu', 'x': 0.5, 'y': 0.68, 'size': 60, 'color': '#ffcc00'}]}
            a = http('POST', '/api/ui/lcd/layout', {'serial': hub, 'channelId': int(lcd_ch), 'layout': layout})
            b = http('POST', '/api/lcd/image', {'deviceId': hub, 'channelId': int(lcd_ch), 'image': 'hwtestgif'})
            c = http('POST', '/api/lcd', {'deviceId': hub, 'channelId': int(lcd_ch), 'mode': 10})
            countdown(10, 'Das LCD bereitet das GIF mit den Einblendungen vor (einmalig ein paar Sekunden)')
            now = http('GET', '/api/devices/' + hub)['device']['DeviceProfile']
            check('Layout, Bild und Bild-Modus angenommen', a.get('status') == 1 and b.get('status') == 1 and c.get('status') == 1 and str((now.get('LCDModes') or {}).get(lcd_ch)) == '10',
                  ' / '.join(x.get('message', '') for x in (a, b, c) if x.get('status') != 1))
            seen = ask('Zeigt das LCD das OpenLinkHub-GIF (läuft) mit der Uhrzeit groß in der Mitte und darunter der CPU-Temperatur in Gelb?')
            check('Sichtprüfung LCD-GIF mit Einblendungen', seen, 'nicht beantwortet' if seen is None else '')
            cpu_gif, rss_gif = usage(fork, 30) if fork else (None, None)
            log(f'   Fork, LCD spielt GIF mit Einblendungen: CPU {cpu_gif} % eines Kerns, Speicher {rss_gif} MB')
            countdown(steady, 'Das GIF läuft weiter; der Dienst gibt nach 90 s Ruhe den Zwischenspeicher frei')
            cpu_run, rss_run = usage(fork, 30) if fork else (None, None)
            log(f'   Fork, GIF läuft seit 2 Minuten (Dauerbetrieb): CPU {cpu_run} % eines Kerns, Speicher {rss_run} MB')
            d = http('DELETE', '/api/ui/lcd/image/delete', {'name': 'hwtestgif'})
            check('Löschen eines benutzten Bildes wird abgelehnt', d.get('status') == 0 and (d.get('data') or {}).get('reason') == 'inUse',
                  json.dumps(d.get('data')))
            other = next((x for x in names if x != 'hwtestgif'), None)
            if other:
                http('POST', '/api/lcd/image', {'deviceId': hub, 'channelId': int(lcd_ch), 'image': other})
            http('POST', '/api/lcd', {'deviceId': hub, 'channelId': int(lcd_ch), 'mode': int(mode0)})
            abort.wait(2)
            d = http('DELETE', '/api/ui/lcd/image/delete', {'name': 'hwtestgif'})
            names = [i['name'] for i in http('GET', '/api/ui/lcd/images').get('data', [])]
            check('nicht mehr benutztes Bild lässt sich löschen', d.get('status') == 1 and 'hwtestgif' not in names, d.get('message', ''))
            results.append({'test': 'Messung', 'ok': True, 'detail': {'original_cpu': orig.get('cpu'), 'original_rss': orig.get('rss'),
                            'fork_cpu': cpu_idle, 'fork_rss': rss_idle, 'fork_gif_cpu': cpu_gif, 'fork_gif_rss': rss_gif, 'fork_gif_run_cpu': cpu_run, 'fork_gif_run_rss': rss_run}})



    if os.environ.get('HWONLY') == 'omegainfo':   # stage 5: info values, touchpad on/off and back
        omega_info(odevs)
        step('Fertig')
        return

    if os.environ.get('HWONLY') == 'omegasettings':   # stage 4 settings through the driver, everything set back
        omega_settings(odevs)
        step('Fertig')
        return

    if os.environ.get('HWONLY') == 'omegaremap':   # guided: key assignment through the driver, inputs checked
        omega_remap(odevs)
        step('Fertig')
        return

    if os.environ.get('HWONLY') == 'omegacable':   # guided: controller on the cable (switch to cable mode)
        omega_cable(odevs)
        step('Fertig')
        return

    if os.environ.get('HWONLY') == 'omegalive':   # guided: controller off/on, receiver replug, cable, profile switch
        omega_live(odevs)
        step('Fertig')
        return

    if os.environ.get('HWONLY') == 'omega':   # short run: the new SCUF OMEGA driver
        omega_part(odevs)
        step('Fertig')
        return

    # ---- 1 read only
    step('1 Lesen: dieselben Geräte und Werte wie im Original')
    check('gleiche Geräte wie der Original-Dienst', set(devs) == set(odevs), f'Fork {sorted(d["product"] for d in devs.values())}')
    hc = channels(devs[hub]['device'])
    fans = [k for k, c in hc.items() if c.get('HasSpeed') and not c.get('AIO')]
    check('Hub: gleiche Kanäle', set(hc) == set(channels(odevs[hub]['device'])), f'{len(hc)} Kanäle')
    check('Hub: alle Lüfter drehen', all((hc[k].get('rpm') or 0) > 0 for k in fans), ', '.join(f"{k}:{hc[k].get('rpm')}" for k in fans))
    check('Pumpe läuft', (hc[pump_ch].get('rpm') or 0) > HUB_LIMITS['pump_min_rpm'], f"{hc[pump_ch].get('rpm')} U/min, Kühlmittel {hc[pump_ch].get('temperature')} °C")
    if ram:
        mods = channels(devs[ram]['device'])
        check('RAM: Module und Temperaturen', len(mods) == len(channels(odevs[ram]['device'])) and all((m.get('temperature') or 0) > 0 for m in mods.values()),
              ', '.join(f"{m.get('name')} {m.get('temperature')} °C" for m in mods.values()))
    ui = http('GET', '/api/ui/devices')
    check('neue Oberfläche antwortet', ui.get('status') == 1, f"{len(ui.get('data') or [])} Geräte")

    if os.environ.get('HWONLY') == 'lcd':   # short run: only the LCD with GIF + overlays and the memory after 2.5 min
        lcd_part(steady=120)
        step('Fertig')
        return

    # ---- 1b RGB cluster off, ONLY in the copy: in the cluster a device does not show its own effects
    for s_ in (hub, ram):
        if s_ and (devs[s_]['device'].get('DeviceProfile') or {}).get('RGBCluster'):
            step(f"1b {devs[s_]['product']}: aus dem RGB-Cluster nehmen (nur in der Testkopie)")
            r = http('POST', '/api/color/setCluster', {'deviceId': s_, 'mode': 0})
            abort.wait(2)
            off = not (http('GET', '/api/devices/' + s_)['device'].get('DeviceProfile') or {}).get('RGBCluster')
            check(f"{devs[s_]['product']} nicht mehr im Cluster (Testkopie)", r.get('status') == 1 and off, r.get('message', ''))

    # ---- 2 fans: Normal -> Performance -> back (pump untouched)
    step('2 Lüfter: kurz auf „Leistung“, dann zurück (Pumpe bleibt unverändert)')
    before = {k: hc[k].get('profile') for k in fans}
    r = http('POST', '/api/speed', {'deviceId': hub, 'channelId': int(fans[0]), 'profile': 'Performance', 'channelIds': [int(k) for k in fans]})
    countdown(8, 'Die Lüfter drehen hoch')
    now = channels(http('GET', '/api/devices/' + hub)['device'])
    check('Profil „Leistung“ angenommen', r.get('status') == 1 and all(now[k].get('profile') == 'Performance' for k in fans),
          'U/min vorher/nachher: ' + ', '.join(f"{hc[k].get('rpm')}→{now[k].get('rpm')}" for k in fans[:4]) + ' …')
    for prof in sorted(set(before.values())):
        ids = [int(k) for k in fans if before[k] == prof]
        http('POST', '/api/speed', {'deviceId': hub, 'channelId': ids[0], 'profile': prof, 'channelIds': ids})
    abort.wait(3)
    now = channels(http('GET', '/api/devices/' + hub)['device'])
    check('Lüfter wieder auf ihren Profilen', all(now[k].get('profile') == before[k] for k in fans), json.dumps(sorted(set(before.values()))))
    check('Pumpe unverändert', now[pump_ch].get('profile') == hc[pump_ch].get('profile'), str(now[pump_ch].get('profile')))

    # ---- 2b own curve on ONE fan: CPU sensor, then coolant sensor (the additive /api/ui/temperatures/sensor)
    step('2b Lüfterkurve: eigene Kurve, ein Lüfter, Fühler CPU -> Kühlmittel')
    name, fan = 'HwTestCurve', fans[0]
    # never below 40 %: up to 35 °C 40 %, from 45 °C 80 %, 100 % at 100 °C -> CPU (~55 °C) about 85 %, coolant (~33 °C) 40 %
    pts = [{'x': 0, 'y': 40}, {'x': 35, 'y': 40}, {'x': 45, 'y': 80}, {'x': 100, 'y': 100}, {'x': 200, 'y': 100}]
    def pct(t):
        for a, b in zip(pts, pts[1:]):
            if a['x'] <= t <= b['x']:
                return round(a['y'] + (b['y'] - a['y']) * (t - a['x']) / ((b['x'] - a['x']) or 1))
        return pts[-1]['y']
    def fan_rpm():
        return channels(http('GET', '/api/devices/' + hub)['device'])[fan].get('rpm') or 0
    rpm0 = fan_rpm()
    a = http('POST', '/api/temperatures/new', {'profile': name, 'static': False, 'zeroRpm': False, 'sensor': 0, 'gpuIndex': 0})
    b = http('PUT', '/api/temperatures/updateGraph', {'profile': name, 'updateType': 1, 'points': pts})
    check('eigene Kurve angelegt (CPU-Fühler)', a.get('status') == 1 and b.get('status') == 1, ' / '.join(x.get('message', '') for x in (a, b)))
    d = http('POST', '/api/speed', {'deviceId': hub, 'channelId': int(fan), 'profile': name})
    countdown(12, 'Der Lüfter passt sich der Kurve an')
    cpu = http('GET', '/api/cpuTemp/clean').get('data') or 0
    rpm1 = fan_rpm()
    check('Kurve steuert den Lüfter (CPU)', d.get('status') == 1 and rpm1 > rpm0 * 1.15,
          f'Lüfter {fan}: CPU {cpu:.0f} °C -> Kurve {pct(cpu)} %, U/min {rpm0} -> {rpm1}')
    e = http('POST', '/api/ui/temperatures/sensor', {'profile': name, 'sensor': 2, 'gpuIndex': 0})
    countdown(30, 'Der Lüfter passt sich dem Kühlmittel-Fühler an (LINK-Lüfter ändern langsam)')
    now = channels(http('GET', '/api/devices/' + hub)['device'])
    liquid, rpm2 = now[pump_ch].get('temperature') or 0, now[fan].get('rpm') or 0
    sensor = (http('GET', '/api/temperatures/').get('data') or {}).get(name, {}).get('sensor')
    check('Fühler auf Kühlmittel umgestellt, Lüfter folgt', e.get('status') == 1 and sensor == 2 and rpm2 < rpm1 * 0.85,
          f"{e.get('message', '')} Kühlmittel {liquid} °C -> Kurve {pct(liquid)} %, U/min {rpm1} -> {rpm2}")
    http('POST', '/api/speed', {'deviceId': hub, 'channelId': int(fan), 'profile': before[fan]})
    abort.wait(2)
    f = http('DELETE', '/api/temperatures/delete', {'profile': name})
    now = channels(http('GET', '/api/devices/' + hub)['device'])
    check('Lüfter zurück, Kurve gelöscht', f.get('status') == 1 and now[fan].get('profile') == before[fan] and name not in (http('GET', '/api/temperatures/').get('data') or {}),
          f"Profil {now[fan].get('profile')}")
    src = http('GET', '/api/ui/temperatures/sources')
    check('Fühler-Liste der Oberfläche', src.get('status') == 1, ', '.join(k for k, v in (src.get('data') or {}).items() if v))

    # ---- 3 hub lighting
    step('3 Hub-Beleuchtung: Regenbogen auf allen Geräten')
    rgb_ch = [int(k) for k, c in hc.items() if c.get('rgb')]
    r = http('POST', '/api/color', {'deviceId': hub, 'channelId': -1, 'profile': 'rainbow', 'channelIds': rgb_ch})
    abort.wait(2)
    now = channels(http('GET', '/api/devices/' + hub)['device'])
    check('Regenbogen angenommen', r.get('status') == 1 and all(now[str(k)].get('rgb') == 'rainbow' for k in rgb_ch), r.get('message', ''))

    # ---- 3b one fan in one colour, as the UI does it (its LEDs per LED, then that channel to "per LED")
    step('3b Ein einzelner Lüfter komplett grün, die anderen bleiben Regenbogen')
    one = next((k for k in fans if hc[k].get('rgb')), None)
    if one:
        leds = http('POST', '/api/color/getLedData', {'deviceId': hub, 'channelId': int(one), 'subDeviceId': 0}).get('data') or {}
        n = len(leds) or 34
        zones = {str(i): {'red': 0, 'green': 255, 'blue': 0} for i in range(n)}
        a = http('POST', '/api/color/setLedData', {'deviceId': hub, 'channelId': int(one), 'subDeviceId': 0, 'colorZones': zones, 'save': True})
        b = http('POST', '/api/color', {'deviceId': hub, 'channelId': int(one), 'profile': 'led'})
        abort.wait(2)
        now = channels(http('GET', '/api/devices/' + hub)['device'])
        check('Farbe für einen Lüfter angenommen', a.get('status') == 1 and b.get('status') == 1 and now[one].get('rgb') == 'led'
              and all(now[k].get('rgb') == 'rainbow' for k in fans if k != one), f"{hc[one].get('name')} (Kanal {one}), {n} LEDs")
        seen = ask(f"Leuchtet genau EIN Lüfter ({hc[one].get('name')}, in der Oberfläche der erste) komplett grün, und alle anderen laufen weiter im Regenbogen?")
        check('Sichtprüfung einzelner Lüfter grün', seen, 'nicht beantwortet' if seen is None else '')

    # ---- 4 RAM LED order
    if ram:
        step('4 RAM: Reihenfolge der LEDs im Mittelfeld')
        mods = sorted(channels(devs[ram]['device']).values(), key=lambda m: m['channelId'])
        m0 = mods[0]
        n = m0.get('ledChannels') or 12
        for li, where in ((5, 'die LINKE Hälfte des Mittelfelds (unter dem Logo)'), (6, 'die RECHTE Hälfte des Mittelfelds')):
            zones = {str(i): ({'red': 255, 'green': 0, 'blue': 0} if i == li else {'red': 0, 'green': 0, 'blue': 0}) for i in range(n)}
            a = http('POST', '/api/color/setLedData', {'deviceId': ram, 'channelId': m0['channelId'], 'subDeviceId': 0, 'colorZones': zones, 'save': True})
            b = http('POST', '/api/color', {'deviceId': ram, 'channelId': -1, 'profile': 'led'})   # like the UI: the memory driver has no bulk method
            abort.wait(2)
            back = http('POST', '/api/color/getLedData', {'deviceId': ram, 'channelId': m0['channelId'], 'subDeviceId': 0}).get('data') or {}
            check(f'LED {li + 1} von {n} gesetzt und zurückgelesen', a.get('status') == 1 and b.get('status') == 1 and (back.get(str(li)) or {}).get('red') == 255)
            seen = ask(f'RAM-Riegel {mods[0].get("name")} (1. Riegel): leuchtet genau EIN Feld rot, und zwar {where}?')
            check(f'Sichtprüfung LED {li + 1} = {where}', seen, 'nicht beantwortet' if seen is None else '')

    # ---- 5 keyboard
    if kbd:
        step('5 K100: ganze Tastatur rot (eigene Farben)')
        a = http('POST', '/api/color', {'deviceId': kbd, 'channelId': 0, 'profile': 'keyboard'})
        b = http('POST', '/api/keyboard/color', {'deviceId': kbd, 'keyId': 1, 'keyOption': 2, 'keys': [], 'color': {'red': 255, 'green': 0, 'blue': 0}})
        abort.wait(2)
        check('Farbe angenommen', a.get('status') == 1 and b.get('status') == 1, (a.get('message') or '') + ' ' + (b.get('message') or ''))
        seen = ask('Ist die ganze K100 jetzt rot?')
        check('Sichtprüfung K100 rot', seen, 'nicht beantwortet' if seen is None else '')

    lcd_part()

    step('Fertig')


if __name__ == '__main__':
    LOG = os.environ.get('HWLOG')
    try:
        if sys.argv[1] == 'snapshot':
            snapshot(sys.argv[2])
        else:
            run(sys.argv[2])
    except SystemExit as e:
        if abort.is_set():
            log('Abgebrochen: ' + '; '.join(abort_reason))
            code = 3
        else:
            code = e.code if isinstance(e.code, int) else 1
        out = os.environ.get('HWRESULT')
        if out and len(sys.argv) > 1 and sys.argv[1] == 'run':
            json.dump({'results': results, 'aborted': abort_reason}, open(out, 'w'), indent=1, ensure_ascii=False)
        sys.exit(code)
    except Exception as e:
        log(f'Fehler im Testablauf: {e!r}')
        out = os.environ.get('HWRESULT')
        if out:
            json.dump({'results': results, 'aborted': abort_reason, 'error': repr(e)}, open(out, 'w'), indent=1, ensure_ascii=False)
        sys.exit(1)
    out = os.environ.get('HWRESULT')
    if out and sys.argv[1] == 'run':
        json.dump({'results': results, 'aborted': abort_reason}, open(out, 'w'), indent=1, ensure_ascii=False)
    sys.exit(3 if abort.is_set() else 0)
