#!/usr/bin/env python3
"""Line drawing of a device (SVG of the drawing set) -> what the modern UI needs to show it:

    static/ui/img/art/<name>.webp   white lines on transparent, 2048 px wide (tinted in the UI with a CSS/SVG mask)
    static/ui/img/art/<name>.json   size, crop, and every closed shape that can be a key cap:
        caps: [[x, y, w, h, ox, oy, ow, oh(, kind)], ...]   cap face + outer frame of the key; kind "round"
              (button, knob) or "texture" (hatched roller / space bar) marks flat shapes without a frame; "flat" a
              flat button whose face and the strip under it were joined (media keys)
        iso:  [{"parts": [i, j], "d": "<outline>"}]          an L-shaped Enter split into two caps
        plus the extras of hints.json: wheel, dial ...; "flat": areas whose buttons have no frame of their own
        (a bar of media keys); "caps": flat shapes the detection misses (a lightly hatched space bar);
        "crop": "all" keeps a wrist rest (by default the picture ends at the case below the keys)
        "layout": "iso" for a drawing with the tall Enter (default "us"); "alt": the drawing of the other layout family,
        "derive" (only from an ISO drawing: the US version is cut from it, see to_ansi) or {"src": ..., more hints};
        written as <name>-us / <name>-iso, the .json of <name> names it ("alt") so the UI takes the one the keyboard runs

    python3 kbart.py <drawings dir> <repo> [name ...]      (names from hints.json; all without a name)

The UI lays the backend layout of the keyboard onto the caps (static/ui/js/pages/kbart.js); this script only finds
shapes, it knows nothing about keys. Needs rsvg-convert, ImageMagick (magick), numpy and Pillow.
"""
import json, os, re, subprocess, sys, tempfile
import numpy as np
from PIL import Image

W = 2048
HERE = os.path.dirname(os.path.abspath(__file__))


def render(svg_path, png_path):
    """Render without the background rectangle on black; the drawing is grey/white on top of it."""
    text = open(svg_path, encoding='utf-8').read()
    text = re.sub(r'<rect (?:id="[^"]*" )?width="\d+" height="\d+" fill="(?:#[0-9a-fA-F]{6}|url\(#[^)]*\))"\s*/>', '', text, count=1)
    with tempfile.NamedTemporaryFile('w', suffix='.svg', delete=False) as f:
        f.write(text)
    try:
        subprocess.run(['rsvg-convert', '-w', str(W), '-b', 'black', f.name, '-o', png_path], check=True)
    finally:
        os.unlink(f.name)


def regions(line):
    """Label the 4-connected areas between the lines (run-length union-find). Returns a label image (0 = line)."""
    H, Wd = line.shape
    lab = np.zeros((H, Wd), np.int32)
    parent = [0]

    def find(a):
        while parent[a] != a:
            parent[a] = parent[parent[a]]
            a = parent[a]
        return a
    prev = []
    for y in range(H):
        d = np.diff(np.concatenate(([0], (~line[y]).astype(np.int8), [0])))
        starts, ends = np.where(d == 1)[0], np.where(d == -1)[0]
        cur, j = [], 0
        for s, e in zip(starts, ends):
            parent.append(len(parent))
            label = len(parent) - 1
            while j < len(prev) and prev[j][1] <= s:
                j += 1
            k = j
            while k < len(prev) and prev[k][0] < e:
                a, b = find(prev[k][2]), find(label)
                if a != b:
                    parent[max(a, b)] = min(a, b)
                k += 1
            lab[y, s:e] = label
            cur.append((s, e, label))
        prev = cur
    roots = np.array([find(i) for i in range(len(parent))], np.int32)
    return roots[lab]


def frame(line, cap):
    """How far the outer frame of a key lies outside its cap, per side [left, top, right, bottom]: along the centre
    lines, past the cap edge and the skirt, the next line. None for a side without such a line close by."""
    x, y, w, h = cap
    cx, cy = x + w // 2, y + h // 2
    limit = max(8, int(0.35 * min(w, h)) + 8)

    def walk(xs, ys):
        # cap edge line, gap (skirt), frame line: returns the far side of the frame line
        i, n = 0, len(xs)
        while i < n and not line[ys[i], xs[i]]:
            i += 1
        while i < n and line[ys[i], xs[i]]:
            i += 1
        gap = i
        while i < n and not line[ys[i], xs[i]]:
            i += 1
        if i >= n or i - gap < 1:          # the skirt can be a 1 px gap (top edge)
            return None
        # the frame line itself, at most 3 px: a neighbour's frame often touches it
        end = min(n, i + 3)
        while i < end and line[ys[i], xs[i]]:
            i += 1
        return i
    H, Wd = line.shape

    def ray(x0, y0, dx, dy):
        n = np.arange(limit)
        xs, ys = x0 + dx * n, y0 + dy * n
        ok = (xs >= 0) & (xs < Wd) & (ys >= 0) & (ys < H)
        return walk(xs[ok], ys[ok])
    left, right = ray(x, cy, -1, 0), ray(x + w - 1, cy, 1, 0)
    up, down = ray(cx, y, 0, -1), ray(cx, y + h - 1, 0, 1)
    return [left, up, None if right is None else right - 1, None if down is None else down - 1]


def textures(line, cap_h):
    """Areas with hatching: share of line pixels in a 21 px window above 0.52 (where key frames meet: up to 0.46)."""
    k = 21
    c = np.pad(line.astype(np.int32), ((1, 0), (1, 0))).cumsum(0).cumsum(1)
    dens = np.zeros(line.shape)
    dens[k // 2:k // 2 + c.shape[0] - k, k // 2:k // 2 + c.shape[1] - k] = (c[k:, k:] - c[:-k, k:] - c[k:, :-k] + c[:-k, :-k]) / (k * k)
    dense = dens > 0.52
    lab = regions(~dense)
    out = []
    for rid in np.unique(lab):
        if rid == 0:
            continue
        ys, xs = np.nonzero(lab == rid)
        w, h = int(xs.max() - xs.min() + 1), int(ys.max() - ys.min() + 1)
        if w >= 30 and h >= 15 and len(xs) > 0.6 * w * h and h < 3 * cap_h:
            # the window widens the area by half a window on every side
            out.append([int(xs.min()) + k // 2 - 2, int(ys.min()) + k // 2 - 2, w - k + 4, h - k + 4])
    return out


def split_l(mask, box):
    """An L-shaped area (ISO Enter): two rectangles sharing the right edge, wide on top, narrow below. None otherwise."""
    x, y, w, h = box
    rows = mask[y:y + h, x:x + w]
    lefts = np.array([np.argmax(r) if r.any() else w for r in rows])
    full = rows.sum(axis=1)
    top_left, bottom_left = np.median(lefts[: h // 4]), np.median(lefts[-h // 4:])
    if bottom_left - top_left < 8:
        return None
    # the step lies in the middle half (a rounded corner at the top also moves the left edge)
    q = h // 4
    step = q + int(np.argmax(lefts[q:h - q] > (top_left + bottom_left) / 2))
    if not lefts[q:h - q].max() > (top_left + bottom_left) / 2 or full.min() < 5:
        return None
    top = [x + int(top_left), y, w - int(top_left), step]
    bottom = [x + int(bottom_left), y + step, w - int(bottom_left), h - step]
    x0, x1, xb = top[0], x + w, bottom[0]
    d = f'M{x0} {y}H{x1}V{y + h}H{xb}V{y + step}H{x0}Z'
    return top, bottom, d


def analyse(png_path, hints):
    gray = np.asarray(Image.open(png_path).convert('L'))
    line = gray > 90
    H, Wd = line.shape
    lab = regions(line)
    ids, inverse, counts = np.unique(lab, return_inverse=True, return_counts=True)
    inverse = inverse.reshape(H, Wd)
    caps, iso = [], []
    found, bands = [], []
    for i, rid in enumerate(ids):
        if rid == 0 or counts[i] < 400:
            continue
        ys, xs = np.nonzero(inverse == i)
        x0, x1, y0, y1 = xs.min(), xs.max(), ys.min(), ys.max()
        if x0 == 0 or y0 == 0 or x1 == Wd - 1 or y1 == H - 1:
            continue                                  # the surrounding background
        w, h = int(x1 - x0 + 1), int(y1 - y0 + 1)
        fill = counts[i] / (w * h)
        if w >= 25 and 5 <= h < 25 and fill > 0.8:
            bands.append([int(x0), int(y0), w, h])    # a low strip: maybe the lower part of a flat button
        if w < 25 or h < 25 or w * h > Wd * H * 0.06:
            continue
        found.append((i, [int(x0), int(y0), w, h], fill))
    # typical cap size: the median of the well filled shapes
    hs = [b[3] for _, b, f in found if f > 0.85]
    if not hs:
        raise SystemExit('no caps found')
    cap_h = int(np.median(hs))
    cap_w = int(np.median([b[2] for _, b, f in found if f > 0.85]))
    kinds = {}
    for i, box, fill in found:
        x, y, w, h = box
        if w > 14 * cap_w or h > 3.2 * cap_h:
            continue                                  # wrist rest, case areas, display panels of the size of a block
        m = inverse == i
        corners = [m[y + int(h * fy), x + int(w * fx)] for fx in (0.08, 0.92) for fy in (0.08, 0.92)]
        if abs(w - h) < 0.12 * w and 0.68 < fill < 0.86 and not any(corners) and m[y + h // 2, x + w // 2]:
            kinds[len(caps)] = 'round'                # a round button or knob (filled circle)
            caps.append(box)
            continue
        # a tall shape is an L-shaped Enter when its left edge steps; otherwise a tall key (numpad + / Enter)
        parts = split_l(inverse == i, box) if fill > 0.5 and box[3] > 1.5 * cap_h else None
        if parts:
            top, bottom, d = parts
            iso.append({'parts': [len(caps), len(caps) + 1], 'd': d})
            caps.extend([top, bottom])
        elif fill > 0.85:
            caps.append(box)
    sides = [frame(line, c) for c in caps]
    # the typical distance of frame and cap per side, for the sides a key has no line of its own (a neighbour's frame
    # touches it) and for the halves of an L-shaped Enter; a shape with frame lines on fewer than two sides is flat
    complete = [s for s in sides if None not in s]
    inset = [int(np.median(v)) for v in zip(*complete)] if complete else [2, 2, 2, 2]
    halves = {i for g in iso for i in g['parts']}
    out = []
    for i, (c, s) in enumerate(zip(caps, sides)):
        # a side far off the typical distance belongs to something else (a bar around flat buttons, the next button)
        s = [v if v is not None and inset[j] * 0.4 <= v <= inset[j] * 2 + 3 else None for j, v in enumerate(s)]
        in_flat = any(f[0] <= c[0] + c[2] / 2 <= f[0] + f[2] and f[1] <= c[1] + c[3] / 2 <= f[1] + f[3] for f in hints.get('flat', []))
        if i in halves:
            s = inset
        elif in_flat or sum(v is not None for v in s) < 3:
            s = [2, 2, 2, 2]
        s = [inset[j] if v is None else v for j, v in enumerate(s)]
        if i in kinds:
            s = [2, 2, 2, 2]
        out.append(c + [c[0] - s[0], c[1] - s[1], c[2] + s[0] + s[2], c[3] + s[1] + s[3]] + ([kinds[i]] if i in kinds else []))
    # a frame reaching into another cap belongs to a bar of flat buttons (media keys, buttons side by side)
    def overlaps(a, b, m=2):
        return a[0] + m < b[0] + b[2] and b[0] + m < a[0] + a[2] and a[1] + m < b[1] + b[3] and b[1] + m < a[1] + a[3]
    for i, c in enumerate(out):
        if len(c) == 8 and i not in halves and any(j != i and j not in halves and overlaps(c[4:8], d[:4]) for j, d in enumerate(out)):
            out[i] = c[:4] + [c[0] - 2, c[1] - 2, c[2] + 4, c[3] + 4]
    # a flat button: a shape lower than the keys of the rows (raised keys of a row all have about the same face). A
    # strip right under its face with the same sides (the media keys of a K100) is part of the button, which then gets
    # the box of the whole button and "flat".
    # (a strip high enough to be a shape of its own is taken out of the shapes)
    gone = set()
    for i, c in enumerate(out):
        x, y, w, h = c[:4]
        if len(c) != 8 or i in halves or i in gone or h >= cap_h - 3:
            continue
        below = lambda b: abs(b[0] - x) <= 6 and abs(b[0] + b[2] - x - w) <= 6 and 0 < b[1] - (y + h) <= 10 and b[3] < h
        strip = [(b, None) for b in bands if below(b)] + [(d[:4], j) for j, d in enumerate(out) if len(d) == 8 and j != i and j not in halves and below(d)]
        if strip:
            b, j = min(strip, key=lambda s: s[0][1])
            h = b[1] + b[3] - y
            out[i] = [x, y, w, h, x - 2, y - 2, w + 4, h + 4, 'flat']
            if j is not None:
                gone.add(j)
    if gone:
        keep = [i for i in range(len(out)) if i not in gone]
        new = {old: n for n, old in enumerate(keep)}
        out = [out[i] for i in keep]
        for g in iso:
            g['parts'] = [new[p] for p in g['parts']]
        halves = {i for g in iso for i in g['parts']}
    # hatched areas (volume roller, textured space bar): dense lines, flat, no frame
    # (hints.json "caps": [x, y, w, h] a hatched area, [x, y, w, h, "button"] a flat button the tracing missed)
    for t in textures(line, cap_h) + hints.get('caps', []):
        t = list(t)
        out.append(t[:4] + [t[0] - 2, t[1] - 2, t[2] + 4, t[3] + 4] + ([] if t[4:] == ['button'] else ['texture']))
    ys, xs = np.nonzero(line)
    pad = 16
    view = [int(max(0, xs.min() - pad)), int(max(0, ys.min() - pad)), 0, 0]
    view[2] = int(min(Wd, xs.max() + pad)) - view[0]
    bottom = int(min(H, ys.max() + pad))
    if hints.get('crop', 'keys') == 'keys' and out:
        # the picture ends with the case: the first line across most of the drawing below the keys (a wrist rest is
        # left out)
        cut = None
        lowest = max(c[5] + c[7] for c in out if len(c) == 8 or c[8:] == ['flat'])
        long = lambda y: line[y].sum() > view[2] * 0.6
        y = lowest
        while y < H - 1 and long(y):            # the bottom edges of the key frames themselves
            y += 1
        while y < H - 1 and not long(y):
            y += 1
        if y < H - 1:
            # the case's bottom edge can be a few parallel lines (rim, rounded edge): the last of those close together
            while True:
                while y + 1 < H and long(y + 1):
                    y += 1
                nxt = next((y2 for y2 in range(y + 1, min(H, y + 32)) if long(y2)), None)
                if nxt is None:
                    break
                y = nxt
            cut = y
            bottom = min(bottom, y + 6)
        else:
            # no edge below the keys (the drawing ends with them): the lowest line closes the case
            cut = int(ys.max())
    view[3] = bottom - view[1]
    return {'size': [Wd, H], 'view': view, 'caps': out, 'iso': iso, **{k: v for k, v in hints.items() if k not in ('src', 'view', 'caps', 'flat', 'crop', 'layout')},
            **({'view': hints['view']} if 'view' in hints else {}), **({'_cut': cut} if hints.get('crop', 'keys') == 'keys' and out and cut and 'view' not in hints else {})}


def close_bottom(png_path, cut):
    """The picture ends at the case (the wrist rest is left out): nothing below the case's bottom edge, and side lines that went on
    below it (case corners, the joint of the wrist rest) are closed by that edge, drawn across the whole width of the case."""
    im = np.array(Image.open(png_path).convert('RGB'))
    H = im.shape[0]
    line = im.mean(axis=2) > 90
    thick = 1
    while thick < 4 and cut - thick >= 0 and line[cut - thick].sum() > line[cut].sum() * 0.6:
        thick += 1
    above = line[max(0, cut - 40):cut - thick + 1]
    cols = np.nonzero(above.any(axis=0))[0]
    # only where something is open: lines went on below the edge (cut off), or the drawing ends without a continuous edge
    below = line[cut + 4:min(H, cut + 30)].any()   # (the edge itself may run on a few rows into its rounded corners)
    edge = line[cut - thick + 1:cut + 1].any(axis=0)
    span = edge[cols.min():cols.max() + 1].mean() if len(cols) else 1
    im[cut + 1:H] = 0
    if len(cols) and (below or span < 0.9):
        x0, x1 = int(cols.min()), int(cols.max())
        row = im[cut - thick + 1:cut + 1]
        lit = row[line[cut - thick + 1:cut + 1]]
        colour = np.median(lit, axis=0).astype(np.uint8) if len(lit) else np.array([235, 235, 235], np.uint8)
        im[cut - thick + 1:cut + 1, x0:x1 + 1] = np.maximum(im[cut - thick + 1:cut + 1, x0:x1 + 1], colour)
    Image.fromarray(im).save(png_path)


def to_ansi(png_path, data, out_path):
    """The US (ANSI) version of an ISO drawing: the tall Enter, # left of it, the short left Shift and < next to it
    give way to a 1.5 u key (backslash) where the Enter's top was, a wide Enter over # and the Enter's foot and one
    long Shift. The new keys are caps of the same drawing (Tab, the widest key of the home row, the short Shift)
    stretched in their straight middle, the ends with the bevels stay as drawn; every other key stays untouched."""
    im = np.asarray(Image.open(png_path).convert('RGB')).copy()
    caps = [c[:8] for c in data['caps'] if len(c) == 8 or c[8:] == ['flat']]
    if not data['iso']:
        raise SystemExit('no L-shaped Enter in the drawing')
    top, bot = sorted((data["caps"][i][:8] for i in data['iso'][0]['parts']), key=lambda c: c[1])
    o = lambda c: c[4:8]
    cy = lambda c: c[5] + c[7] / 2
    row = lambda ref: sorted((c for c in caps if abs(cy(c) - cy(ref)) < ref[7] * 0.3 and abs(c[7] - ref[7]) < ref[7] * 0.3), key=lambda c: c[4])
    home = [c for c in row(bot) if c != bot]
    hash_ = max((c for c in home if c[4] < bot[4]), key=lambda c: c[4])
    tab = min((c for c in row(top) if c != top), key=lambda c: abs(c[6] - top[6]))
    wide = max((c for c in home if c != hash_), key=lambda c: c[6])
    nxt = min((c for c in caps if c[5] > hash_[5] + hash_[7] * 0.6), key=lambda c: c[5])
    lower = row(nxt)
    shift = min(lower, key=lambda c: abs(c[4] - tab[4]))
    lt = min((c for c in lower if c[4] > shift[4]), key=lambda c: c[4])
    if shift[6] > 1.5 * lt[6]:
        raise SystemExit('the left Shift is already long')
    gone = (top, bot, hash_, shift, lt)

    def tile(c):
        x, y, w, h = o(c)
        t = im[y - 2:y + h + 2, x - 2:x + w + 2].copy()
        t[:2] = t[-2:] = 0                            # only the key itself, not the neighbours touching its box
        t[:, :2] = t[:, -2:] = 0
        return t

    def stretch(c, w, h):
        """the key c at outer size w x h: corners as drawn, the straight middle row / column repeated or cut"""
        t = tile(c)
        kx, ky = int(o(c)[2] * 0.4), int(o(c)[3] * 0.4)
        t = np.concatenate([t[:, :kx], np.repeat(t[:, kx:kx + 1], w + 4 - 2 * kx, axis=1), t[:, -kx:]], axis=1)
        return np.concatenate([t[:ky], np.repeat(t[ky:ky + 1], h + 4 - 2 * ky, axis=0), t[-ky:]], axis=0)

    def paste(t, x, y):
        h, w, _ = t.shape
        im[y - 2:y - 2 + h, x - 2:x - 2 + w] = np.maximum(im[y - 2:y - 2 + h, x - 2:x - 2 + w], t)

    def erase(x0, y0, x1, y1, m=6):
        im[max(0, y0 - m):y1 + m, max(0, x0 - m):x1 + m] = 0
    enter_x1, shift_x1 = o(bot)[0] + o(bot)[2], o(lt)[0] + o(lt)[2]
    new = [(stretch(tab, o(top)[2], o(top)[3]), o(top)[0], o(top)[1]),
           (stretch(wide, enter_x1 - o(hash_)[0], o(hash_)[3]), o(hash_)[0], o(hash_)[1]),
           (stretch(shift, shift_x1 - o(shift)[0], o(shift)[3]), o(shift)[0], o(shift)[1])]
    # the other keys are put back as they were, without what reaches into the removed ones (their bevel tips)
    removed = np.zeros(im.shape[:2], bool)
    for c in gone:
        x, y, w, h = o(c)
        removed[y:y + h, x:x + w] = True
    keep = []
    for c in caps:
        if c not in gone:
            t, (x, y, w, h) = tile(c), o(c)
            t[removed[y - 2:y + h + 2, x - 2:x + w + 2]] = 0
            keep.append((t, x, y))
    erase(o(top)[0], o(top)[1], enter_x1, o(bot)[1] + o(bot)[3])
    erase(o(hash_)[0], o(hash_)[1], enter_x1, o(hash_)[1] + o(hash_)[3])
    erase(o(shift)[0], o(shift)[1], shift_x1, o(shift)[1] + o(shift)[3])
    for t, x, y in new + keep:
        paste(t, x, y)
    # what is left of the removed keys (bevel tips past their box): small line pieces no longer joined to a key
    near = np.zeros(im.shape[:2], bool)
    for c in gone:
        x, y, w, h = o(c)
        near[max(0, y - 8):y + h + 8, max(0, x - 8):x + w + 8] = True
    lab = regions(~(im.mean(axis=2) > 90))
    ids, counts = np.unique(lab, return_counts=True)
    for i, n in zip(ids, counts):
        if i and n < 400:
            ys, xs = np.nonzero(lab == i)
            if near[ys, xs].all():
                for dy in (-1, 0, 1):
                    for dx in (-1, 0, 1):
                        im[np.clip(ys + dy, 0, im.shape[0] - 1), np.clip(xs + dx, 0, im.shape[1] - 1)] = 0
    Image.fromarray(im).save(out_path)


def webp(png_path, out_path):
    # grey value -> opacity of white lines; the lightest line colour of the drawings (~240) becomes fully opaque
    subprocess.run(['magick', png_path, '-colorspace', 'gray', '-level', '0,94%', '-alpha', 'copy', '-fill', 'white', '-colorize', '100',
                    '-define', 'webp:alpha-quality=90', '-quality', '82', out_path], check=True)


def main():
    if len(sys.argv) < 3:
        raise SystemExit(__doc__)
    drawings, repo, names = sys.argv[1], sys.argv[2], sys.argv[3:]
    hints = json.load(open(os.path.join(HERE, 'hints.json'), encoding='utf-8'))
    out_dir = os.path.join(repo, 'static', 'ui', 'img', 'art')
    os.makedirs(out_dir, exist_ok=True)
    def write(name, png, data):
        cut = data.pop('_cut', None)
        if cut:
            close_bottom(png, cut)
        webp(png, os.path.join(out_dir, f'{name}.webp'))
        with open(os.path.join(out_dir, f'{name}.json'), 'w', encoding='utf-8') as f:
            json.dump(data, f, separators=(',', ':'))
        print(f'{name}: {len(data["caps"])} caps, {len(data["iso"])} L-shaped, view {data["view"]}')
    for name in names or sorted(hints):
        h = {k: v for k, v in hints[name].items() if k != 'alt'}
        alt = hints[name].get('alt')
        layout = h.get('layout', 'us')
        with tempfile.TemporaryDirectory() as tmp:
            png = os.path.join(tmp, 'r.png')
            render(os.path.join(drawings, h['src']), png)
            data = analyse(png, h)
            other = None
            if alt:
                other_layout = 'us' if layout == 'iso' else 'iso'
                other = f'{name}-{other_layout}'
                if alt == 'derive':
                    if layout != 'iso':
                        raise SystemExit(f'{name}: only an ISO drawing can give the US one')
                    png2 = os.path.join(tmp, 'us.png')
                    to_ansi(png, data, png2)
                    data2 = analyse(png2, {**h, 'layout': 'us'})
                else:
                    h2 = {**h, **alt, 'layout': other_layout}
                    png2 = os.path.join(tmp, 'alt.png')
                    render(os.path.join(drawings, h2['src']), png2)
                    data2 = analyse(png2, h2)
                data2['layout'] = other_layout
                write(other, png2, data2)
            data['layout'] = layout
            if other:
                data['alt'] = other
            write(name, png, data)


if __name__ == '__main__':
    main()
