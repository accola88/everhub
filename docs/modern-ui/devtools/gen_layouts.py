"""Adds the keyboard languages the backend already knows (BE, DE, ES, FR, IT, Swedish, UK) to every keyboard model
that has ISO hardware data, as new files in database/keyboard/. Nothing is invented:

- hardware data (ids, rows, packetIndex, keyData, keyHash, css, sizes ...) is copied from an existing ISO file of the
  same model; only `keyName` and `layout` change,
- the legends come from existing layout files of that language, matched by key position. keyData means a different
  thing in the two driver families, so legends are only taken from the same family:
    * "hid": keyData[0] is the HID usage (Q = 20, A = 4) - K100, K70 MAX/PRO/CORE, Vanguard, K65 PLUS ...
    * "legacy": keyData[0] is a matrix code (Q = 50, A = 74) - K95 / K95 Platinum, K70 MK2 / LUX, K65 / K68, Strafe, K55
  Italian exists only in the legacy family; for the hid family its legends are bridged through the German files of
  both families (a key whose German legend is unique in both gives the code pair).
- models that only have ANSI data (no ISO key) get nothing: their ISO key has no LED / hardware data in the backend.

Usage: python3 gen_layouts.py <repo> [--write]     (without --write: report only)
"""
import copy, glob, json, os, sys
from collections import Counter, defaultdict

REPO = sys.argv[1] if len(sys.argv) > 1 else '.'
WRITE = '--write' in sys.argv
DIR = os.path.join(REPO, 'database/keyboard')
LANGS = ['BE', 'DE', 'ES', 'FR', 'IT', 'SWE', 'UK']     # SWE: written as SE (hid family) / SV (legacy), as upstream does


def load(f):
    with open(f, encoding='utf-8') as fh:
        return json.load(fh)


def keys(d):
    for r, row in d['row'].items():
        for kid, k in row['keys'].items():
            yield r, kid, k


FAM = {'cur': None}   # family of the file being read (set by keys_of)


def code(k, fm=None):
    # key position: hid family = first keyData value (HID usage; some files append model specific values),
    # legacy family = the second value, a running key number that is unique in every legacy file and points at the
    # same LED in every language of a model (the first value is not unique: End (162, 88) / # (162, 81), and
    # k95platinum-sv.json has (152, 49) for "<" where the other languages have (98, 49))
    kd = k.get('keyData') or []
    if (fm or FAM['cur']) == 'legacy':
        return (kd[1],) if len(kd) >= 2 else None
    return (kd[0],) if kd else None


def is_led(k):
    n = (k.get('keyName') or '').strip()
    return k.get('onlyColor') and (not n or n.isdigit())


def family(d):
    for _, _, k in keys(d):
        n = (k.get('keyName') or '').strip()
        first = (k.get('keyData') or [None])[0]
        if n in ('Q', 'A') and first in (20, 4):
            return 'hid'
        if n in ('Q', 'A') and first in (50, 74):
            return 'legacy'
    return None


files = {os.path.basename(f): load(f) for f in sorted(glob.glob(os.path.join(DIR, '*.json')))}
fam = {f: family(d) for f, d in files.items()}
lang_of = lambda d: {'SE': 'SWE', 'SV': 'SWE'}.get(d.get('layout'), d.get('layout'))

# reference legends per (family, language): code -> keyName; priority to full-size boards, others fill gaps
PRIORITY = ['k95platinum', 'k100', 'k70protkl', 'k70pro', 'k70max', 'vanguard96', 'k95', 'k70mk2', 'strafergb', 'k65rm', 'k70core']
def prio(f):
    stem = f.rsplit('.', 1)[0].rsplit('-', 1)[0]
    return PRIORITY.index(stem) if stem in PRIORITY else len(PRIORITY)

ref = defaultdict(dict)
for f in sorted(files, key=lambda f: (files[f].get('layout') != 'UK', prio(f))):
    d = files[f]
    if not fam[f]:
        continue
    # English names (US / UK / ISO files) are the fallback for keys a language reference does not name
    FAM['cur'] = fam[f]
    table = ref[(fam[f], 'EN' if d.get('layout') in ('US', 'ISO', 'UK') else lang_of(d))]
    for _, _, k in keys(d):
        c, n = code(k), (k.get('keyName') or '').strip()
        if c is not None and n and not is_led(k):
            table.setdefault(c, k['keyName'])

# Italian for the hid family: legacy code -> hid code through the German files of both families. Keys with the same
# legend (digit row / numpad "1", main / numpad "+") are told apart by their order on the board (row, then id).
def ordinal_names(f):
    FAM['cur'] = fam[f]
    # the files of the two families write some legends differently ("^ °" / "^", "< >" / "<"): the first character
    # group of the legend identifies the key
    seen, out = Counter(), {}
    for r, kid, k in sorted(keys(files[f]), key=lambda x: (int(x[0]), int(x[1]))):
        n, c = (k.get('keyName') or '').strip().split(' ')[0].lower(), code(k)
        if n and c is not None and not is_led(k):
            out[(n, seen[n])] = c; seen[n] += 1
    return out
bridge = {}
for leg_f, hid_f in (('k95platinum-de.json', 'k100-de.json'), ('k95platinum-uk.json', 'k100-uk.json'), ('k95platinum-fr.json', 'k100-fr.json')):
    a, b = ordinal_names(leg_f), ordinal_names(hid_f)
    for x in a:
        if x in b and a[x] not in bridge and b[x] not in bridge.values():
            bridge[a[x]] = b[x]
if ('hid', 'IT') not in ref:
    ref[('hid', 'IT')] = {bridge[c]: n for c, n in ref[('legacy', 'IT')].items() if c in bridge}

# the ISO key ("<" next to left Shift) of each family: its code in the German reference
iso_code = {fm: next((c for c, n in ref[(fm, 'DE')].items() if n.strip() in ('<', '< >', '> <', '<>')), None) for fm in ('hid', 'legacy')}

groups = defaultdict(list)
for f, d in files.items():
    groups[d.get('key')].append(f)

report, written = [], []
for key, fl in sorted(groups.items()):
    fm = fam[fl[0]]
    FAM['cur'] = fm
    have = {lang_of(files[f]) for f in fl}
    # base: a real ISO language file of the model (a US file can contain the ISO key but has the US Enter / geometry)
    iso = [f for f in fl if files[f].get('layout') != 'US' and any(code(k) == iso_code.get(fm) for _, _, k in keys(files[f]))]
    if not fm or not iso:
        report.append(f'{key}: no ISO language file - skipped ({", ".join(sorted(files[f]["layout"] for f in fl))})')
        continue
    base_f = sorted(iso, key=lambda f: ['UK', 'ISO', 'DE'].index(files[f]['layout']) if files[f]['layout'] in ('UK', 'ISO', 'DE') else 9)[0]
    stem = min((f.rsplit('.', 1)[0] for f in fl if '-' not in f.rsplit('.', 1)[0]), default=fl[0].rsplit('.', 1)[0].rsplit('-', 1)[0], key=len)
    swe_code = 'SV' if fm == 'legacy' else 'SE'
    added = []
    for lang in LANGS:
        if lang in have:
            continue
        table = ref.get((fm, lang)) or {}
        if not table:
            continue
        code_txt = swe_code if lang == 'SWE' else lang
        new = copy.deepcopy(files[base_f])
        new['layout'] = code_txt
        changed = missing = 0
        english = ref.get((fm, 'EN')) or {}
        untranslated = []
        for _, _, k in keys(new):
            if is_led(k) or not (k.get('keyName') or '').strip():
                continue
            c = code(k)
            if c in table:
                if k['keyName'] != table[c]:
                    k['keyName'] = table[c]; changed += 1
            else:
                missing += 1
                # a character key (legend made of single characters: "Y", "1 !", "é 2 @") must come from the language
                # itself; only the numpad operators are the same everywhere
                toks = k['keyName'].split()
                numpad = fm == 'hid' and c is not None and len(c) == 1 and 0x53 <= c[0] <= 0x63    # HID keypad usages: digits and operators are the same in every language
                if toks and all(len(t) == 1 for t in toks) and not numpad and k['keyName'].strip() not in ('/', '*', '-', '+', '.'):
                    untranslated.append(k['keyName'])
                if c in english and k['keyName'] != english[c]:
                    k['keyName'] = english[c]
        if untranslated:
            report.append(f'{key}: {code_txt} NOT written - character keys without a {lang} reference: {untranslated}')
            continue
        name = f'{stem}-{code_txt.lower()}.json'
        if name in files:
            report.append(f'{key}: {name} exists already, skipped')
            continue
        added.append(f'{code_txt} ({changed} from {lang}, {missing} English/kept)')
        if WRITE:
            with open(os.path.join(os.environ.get('OUT') or DIR, name), 'w', encoding='utf-8') as fh:
                json.dump(new, fh, ensure_ascii=False, indent=2)
                fh.write('\n')
        written.append(name)
    report.append(f'{key} [{fm}, base {base_f}]: ' + (', '.join(added) if added else 'complete'))

print(f'bridge legacy->hid: {len(bridge)} keys; iso key code: {iso_code}')
print('\n'.join(report))
print(f'{len(written)} files {"written" if WRITE else "would be written"}')
