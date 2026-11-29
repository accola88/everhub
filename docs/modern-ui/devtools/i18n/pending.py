"""Translations that wait for the user's review (they asked: translate only after a page was reviewed).
  python3 pending.py park  <langdir>   move the keys below out of every language except de/en into pending.json
  python3 pending.py apply <langdir> [prefix ...]   put them back (all, or only keys starting with the prefixes)"""
import json, sys, os, collections
HERE = os.path.dirname(os.path.abspath(__file__))
STORE = os.path.join(HERE, 'pending.json')
KEEP = {'de', 'en'}
OLD_SET = {'set.unit', 'set.rgbOff'}   # settings keys that existed before the settings pages
def pending(k): return k.startswith(('cl.', 'mac.', 'app.')) or k == 'light.clusterOpen' or (k.startswith('set.') and k not in OLD_SET)
def load(p): return json.load(open(p, encoding='utf-8'), object_pairs_hook=collections.OrderedDict)
def save(p, d):
    with open(p, 'w', encoding='utf-8') as f: json.dump(d, f, ensure_ascii=False, indent=2); f.write('\n')
mode, langdir, prefixes = sys.argv[1], sys.argv[2], tuple(sys.argv[3:])
store = load(STORE) if os.path.exists(STORE) else {}
for f in sorted(os.listdir(langdir)):
    code = f[:-5]
    if not f.endswith('.json') or code in KEEP: continue
    p = os.path.join(langdir, f); d = load(p)
    if mode == 'park':
        moved = {k: d.pop(k) for k in list(d) if pending(k)}
        store.setdefault(code, {}).update(moved)
    else:
        back = {k: v for k, v in store.get(code, {}).items() if not prefixes or k.startswith(prefixes)}
        d.update(back)
        for k in back: store[code].pop(k)
    save(p, d)
save(STORE, store)
print(mode, {c: len(v) for c, v in store.items()})
