"""Resource use of the running service (OpenLinkHub or EverHub), read from /proc only – nothing is sent to the service or a device.

usage: python3 measure_service.py [SERVICE] [SECONDS] [OUT.json]
  SERVICE  systemd unit (default: everhub if it is active, else openlinkhub)
  SECONDS  measuring time (default 180); one sample per second
Prints: CPU in % of one core (mean, median, 95th percentile, max over 1 s windows), resident memory (start, end, max), threads,
voluntary / involuntary context switches per second, bytes read / written per second (/proc/PID/io needs root: skipped without).
Run it twice under the same conditions (browser with the UI closed, or the same page open) to compare two builds."""
import json, os, statistics, subprocess, sys, time

unit = sys.argv[1] if len(sys.argv) > 1 else None
secs = int(sys.argv[2]) if len(sys.argv) > 2 else 180
out = sys.argv[3] if len(sys.argv) > 3 else None
if not unit:
    unit = 'everhub' if subprocess.run(['systemctl', 'is-active', '--quiet', 'everhub']).returncode == 0 else 'openlinkhub'
pid = int(subprocess.run(['systemctl', 'show', '-p', 'MainPID', '--value', unit], capture_output=True, text=True).stdout.strip() or 0)
if not pid:
    sys.exit(f'{unit} is not running')
tck = os.sysconf('SC_CLK_TCK')


def sample():
    st = open(f'/proc/{pid}/stat').read().rsplit(')', 1)[1].split()
    cpu = (int(st[11]) + int(st[12])) / tck          # utime + stime in seconds
    status = {l.split(':')[0]: l.split(':', 1)[1].strip() for l in open(f'/proc/{pid}/status')}
    io = {}
    try:
        io = {l.split(':')[0]: int(l.split(':')[1]) for l in open(f'/proc/{pid}/io')}
    except OSError:
        pass
    vol = invol = 0
    for t in os.listdir(f'/proc/{pid}/task'):   # context switches of every thread (the main thread alone sleeps)
        try:
            for l in open(f'/proc/{pid}/task/{t}/status'):
                if l.startswith('voluntary_ctxt_switches'): vol += int(l.split(':')[1])
                elif l.startswith('nonvoluntary_ctxt_switches'): invol += int(l.split(':')[1])
        except OSError:
            pass
    return time.monotonic(), cpu, int(status['VmRSS'].split()[0]) / 1024, int(status['Threads']), vol, invol, io.get('rchar'), io.get('wchar')


print(f'{unit} (pid {pid}): {secs} s ...', flush=True)
s = [sample()]
for _ in range(secs):
    time.sleep(1)
    s.append(sample())
cpu = [100 * (b[1] - a[1]) / (b[0] - a[0]) for a, b in zip(s, s[1:])]
dur = s[-1][0] - s[0][0]
res = {
    'unit': unit, 'pid': pid, 'seconds': round(dur),
    'cpu_mean': round(statistics.mean(cpu), 2), 'cpu_median': round(statistics.median(cpu), 2),
    'cpu_p95': round(sorted(cpu)[int(len(cpu) * .95) - 1], 2), 'cpu_max': round(max(cpu), 2),
    'rss_mb_start': round(s[0][2], 1), 'rss_mb_end': round(s[-1][2], 1), 'rss_mb_max': round(max(x[2] for x in s), 1),
    'threads': s[-1][3],
    'ctx_vol_per_s': round((s[-1][4] - s[0][4]) / dur, 1), 'ctx_invol_per_s': round((s[-1][5] - s[0][5]) / dur, 1),
}
if s[0][6] is not None:
    res['read_kb_per_s'] = round((s[-1][6] - s[0][6]) / dur / 1024, 1)
    res['write_kb_per_s'] = round((s[-1][7] - s[0][7]) / dur / 1024, 1)
print(json.dumps(res, indent=1))
if out:
    json.dump(res, open(out, 'w'), indent=1)
