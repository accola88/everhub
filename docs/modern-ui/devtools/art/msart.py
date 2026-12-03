#!/usr/bin/env python3
"""Line drawing of a mouse (SVG of the drawing set: top view and side view) -> what the modern UI needs to show it:

    static/ui/img/art/<name>.webp   white lines on transparent, 2048 px wide (tinted in the UI with an SVG mask)
    static/ui/img/art/<name>.json   size, the box of each view, and the outline of every button and lighting zone:
        views:  {"top": [x, y, w, h], "side": [x, y, w, h]}
        parts:  {place: {"d": "<outline>", "box": [x, y, w, h], "c": [x, y], "view": "top" | "side"}}
        lights: {zone: [{"d", "box", "c", "view"} | {"text": [x, y, size], "view"}]}

    python3 msart.py <drawings dir> <repo> [name ...]      (names from mice.json / devices.json; all without a name)

mice.json names the places by meaning (left, right, wheel, fwd, back, dpiUp, sniper, side1 ... as in mouse-placeholder.js) and the
zones by the lighting part they show (logo, scroll, front, side1 ..., palmL1 ..., rear1 ..., dpi1 ...). A place is given as
    [x, y]                a point inside the shape: the closed area of the drawing around it
    [[x, y], [x, y]]      several points: the areas together (a button the drawing splits with a line)
    {"at": ...}           the same as a shape of a lighting zone with several shapes: [{"at": [x, y]}, {"rect": ...}]
    {"rect": [x, y, w, h]} everything enclosed inside the box (a hatched wheel: its texture is one shape)
    {"poly": [[x, y], ...]} the outline itself (a part the drawing has no closed line for)
    {"text": [x, y, size]} lighting only: a word in the zone colour (a logo the drawing does not show)
    {"at": [x, y], "edge": "bottom", "seg": [a, b]}  lighting only: part of one side of a shape's outline (bottom / top: the
                          lowest / highest outline point of each column, a and b as share of its width) -> an open line
    {"at": [x, y], "seg": [a, b]}  the part of the shape between the shares a and b of its width (a light band split into
                          segments)
    {"at": [x, y], "clip": [x, y, w, h]}  the part of the shape inside the box (a stripe the drawing joins to other lines)
    {"at": [x, y], "rows": [a, b]}  the same between the shares a and b of its height (0 = top)
    {"arc": [cx, cy, rx, ry, a0, a1]}  lighting only: part of an ellipse (degrees, 0 = right, clockwise) -> an open line;
                          with a seventh value w: the band of width w inside that part of the ellipse (a light ring)
The UI only lays the driver's buttons and zones onto these places (static/ui/js/pages/msart.js).
Needs rsvg-convert, ImageMagick (magick), numpy and Pillow.
"""
import json, os, sys, tempfile
import numpy as np
from PIL import Image
from kbart import render, regions, webp

HERE = os.path.dirname(os.path.abspath(__file__))


def views(line):
    """The two views: left and right of the widest empty column band in the middle of the picture."""
    H, W = line.shape
    cols = line.any(axis=0)
    best, run = (0, 0), None
    for x in range(W // 5, W * 4 // 5):
        if not cols[x]:
            run = x if run is None else run
            if x - run > best[1] - best[0]:
                best = (run, x)
        else:
            run = None
    out = []
    for x0, x1 in ((0, best[0]), (best[1] + 1, W)):
        ys, xs = np.where(line[:, x0:x1])
        out.append([int(xs.min() + x0), int(ys.min()), int(xs.max() - xs.min() + 1), int(ys.max() - ys.min() + 1)])
    return out


def grow(mask, n):
    m = mask.copy()
    for _ in range(n):
        g = m.copy()
        g[1:] |= m[:-1]; g[:-1] |= m[1:]; g[:, 1:] |= m[:, :-1]; g[:, :-1] |= m[:, 1:]
        m = g
    return m


def fill_holes(mask):
    """Everything not reachable from the border of the picture without crossing the mask."""
    pad = np.pad(mask, 1)
    lab = regions(pad)
    outside = lab == lab[0, 0]
    return (~outside)[1:-1, 1:-1]


def largest(mask):
    lab = regions(~mask)          # regions() labels the False pixels of its argument
    ids, counts = np.unique(lab[mask], return_counts=True)
    return lab == ids[np.argmax(counts)] if len(ids) else mask


def trace(mask):
    """Outer contour of the one shape in mask (Moore neighbour tracing), as pixel corner points."""
    ys, xs = np.where(mask)
    start = (int(ys.min()), int(xs[ys == ys.min()].min()))
    H, W = mask.shape
    at = lambda y, x: 0 <= y < H and 0 <= x < W and mask[y, x]
    dirs = [(-1, 0), (-1, 1), (0, 1), (1, 1), (1, 0), (1, -1), (0, -1), (-1, -1)]
    pts, cur, back = [start], start, 6        # came from the left
    for _ in range(mask.size):
        for i in range(8):
            d = (back + 1 + i) % 8
            ny, nx = cur[0] + dirs[d][0], cur[1] + dirs[d][1]
            if at(ny, nx):
                back = (d + 4) % 8
                cur = (ny, nx)
                break
        else:
            break
        if cur == start:
            break
        pts.append(cur)
    return [(x + 0.5, y + 0.5) for y, x in pts]


def simplify(pts, eps):
    """Douglas-Peucker on a closed outline."""
    if len(pts) < 4:
        return pts
    a = np.array(pts, float)

    keep = {0, len(a) - 1}
    far = int(np.argmax(np.hypot(*(a - a[0]).T)))
    keep.add(far)
    stack = [(0, far), (far, len(a) - 1)]
    while stack:
        lo, hi = stack.pop()
        if hi <= lo + 1:
            continue
        p, d = a[lo], a[hi] - a[lo]
        n = np.hypot(*d) or 1.0
        r = a[lo + 1:hi] - p
        dist = np.abs(d[0] * r[:, 1] - d[1] * r[:, 0]) / n
        k = int(np.argmax(dist))
        if dist[k] > eps:
            keep.add(lo + 1 + k)
            stack += [(lo, lo + 1 + k), (lo + 1 + k, hi)]
    return [pts[i] for i in sorted(keep)]


def shape(spec, lab, line, view_of):
    H, W = line.shape
    if isinstance(spec, dict) and 'text' in spec:
        x, y = spec['text'][:2]
        return {'text': spec['text'], 'view': view_of(x, y)}
    if isinstance(spec, dict) and 'arc' in spec:
        cx, cy, rx, ry, a0, a1, *width = spec['arc']
        n = max(8, int(abs(a1 - a0) / 3))
        ring = lambda r: [(round(cx + (rx - r) * np.cos(np.radians(a0 + (a1 - a0) * i / n)), 1),
                           round(cy + (ry - r) * np.sin(np.radians(a0 + (a1 - a0) * i / n)), 1)) for i in range(n + 1)]
        if not width:
            return line_shape(ring(0), view_of)
        pts = ring(0) + ring(width[0])[::-1]          # a band of that width inside the ellipse: a closed shape
    elif isinstance(spec, dict) and 'poly' in spec:
        pts = [tuple(p) for p in spec['poly']]
    else:
        if isinstance(spec, dict) and 'rect' in spec:
            x, y, w, h = spec['rect']
            sub = lab[y:y + h, x:x + w]
            border = set(np.unique(np.concatenate([sub[0], sub[-1], sub[:, 0], sub[:, -1]]))) - {0}
            inner = ~np.isin(sub, list(border)) & (sub != 0)
            inner = grow(inner, 2) & ~np.isin(sub, list(border))
            mask = np.zeros((H, W), bool)
            mask[y:y + h, x:x + w] = inner
        else:
            at = spec['at'] if isinstance(spec, dict) else spec
            seeds = [at] if isinstance(at[0], (int, float)) else at
            mask = np.zeros((H, W), bool)
            for sx, sy in seeds:
                near = [(abs(dx) + abs(dy), sy + dy, sx + dx) for dy in range(-6, 7) for dx in range(-6, 7) if lab[sy + dy, sx + dx]]
                if not near:
                    raise SystemExit(f'point {sx},{sy} lies on a line')
                rid = lab[min(near)[1], min(near)[2]]      # a point a few pixels on a line takes the closest area
                if (lab == rid).sum() > H * W // 4:
                    raise SystemExit(f'point {sx},{sy} lies outside a closed shape')
                mask |= lab == rid
            # several areas: close the lines between them
            mask = grow(mask, 3) if len(seeds) > 1 else mask
        mask = grow(largest(fill_holes(mask)) if mask.any() else mask, 2)   # the outline runs on the drawn line, not inside it
        if isinstance(spec, dict) and 'edge' in spec:
            return line_shape(edge(mask, spec['edge'], spec.get('seg', [0, 1])), view_of)
        if isinstance(spec, dict) and 'seg' in spec:
            xs = np.where(mask.any(axis=0))[0]
            a, b = xs.min() + (xs.max() - xs.min()) * np.array(spec['seg'])
            cols = np.arange(W)
            mask = mask & ((cols >= a) & (cols <= b))[None, :]
            mask = largest(mask)
        if isinstance(spec, dict) and 'rows' in spec:
            ys = np.where(mask.any(axis=1))[0]
            a, b = ys.min() + (ys.max() - ys.min()) * np.array(spec['rows'])
            rows = np.arange(H)
            mask = largest(mask & ((rows >= a) & (rows <= b))[:, None])
        if isinstance(spec, dict) and 'clip' in spec:
            x, y, w, h = spec['clip']
            keep = np.zeros((H, W), bool)
            keep[y:y + h, x:x + w] = True
            mask = largest(mask & keep)
        pts = simplify(trace(mask), 0.9)
    a = np.array(pts)
    x0, y0 = a.min(axis=0); x1, y1 = a.max(axis=0)
    c = [round(float(a[:, 0].mean()), 1), round(float(a[:, 1].mean()), 1)]
    d = 'M' + 'L'.join(f'{x:g} {y:g}' for x, y in pts) + 'Z'
    return {'d': d, 'box': [round(float(x0)), round(float(y0)), round(float(x1 - x0)), round(float(y1 - y0))], 'c': c, 'view': view_of(*c)}


def edge(mask, side, seg):
    """The lowest (bottom) or highest (top) point of each column of the shape between the shares seg of its width."""
    ys, xs = np.where(mask)
    x0, x1 = xs.min(), xs.max()
    a, b = x0 + (x1 - x0) * seg[0], x0 + (x1 - x0) * seg[1]
    pts = []
    for x in range(int(a), int(b) + 1):
        col = ys[xs == x]
        if len(col):
            pts.append((x + 0.5, float(col.max() if side == 'bottom' else col.min()) + 0.5))
    return simplify(pts, 0.9) if len(pts) > 3 else pts


def line_shape(pts, view_of):
    a = np.array(pts)
    x0, y0 = a.min(axis=0); x1, y1 = a.max(axis=0)
    c = [round(float(a[:, 0].mean()), 1), round(float(a[:, 1].mean()), 1)]
    d = 'M' + 'L'.join(f'{x:g} {y:g}' for x, y in pts)
    return {'d': d, 'open': True, 'box': [round(float(x0)), round(float(y0)), round(float(x1 - x0)), round(float(y1 - y0))], 'c': c, 'view': view_of(*c)}


def analyse(png_path, hints):
    gray = np.asarray(Image.open(png_path).convert('L'))
    line = gray > 90
    lab = regions(line)
    top, side = hints.get('views') or views(line)
    inside = lambda b, x, y: b[0] <= x <= b[0] + b[2] and b[1] <= y <= b[1] + b[3]
    view_of = lambda x, y: 'side' if inside(side, x, y) and not inside(top, x, y) else 'top'
    parts = {k: shape(v, lab, line, view_of) for k, v in hints.get('parts', {}).items()}
    lights = {}
    for k, v in hints.get('lights', {}).items():
        many = isinstance(v, list) and v and isinstance(v[0], dict)
        lights[k] = [shape(s, lab, line, view_of) for s in (v if many else [v])]
    return {'size': [line.shape[1], line.shape[0]], 'views': {'top': top, 'side': side}, 'parts': parts, 'lights': lights}


def main():
    if len(sys.argv) < 3:
        raise SystemExit(__doc__)
    drawings, repo, names = sys.argv[1], sys.argv[2], sys.argv[3:]
    hints = {}
    for f in ('mice.json', 'devices.json'):      # mice, and headsets / stands (lighting only)
        if os.path.exists(os.path.join(HERE, f)):
            hints.update(json.load(open(os.path.join(HERE, f), encoding='utf-8')))
    out_dir = os.path.join(repo, 'static', 'ui', 'img', 'art')
    os.makedirs(out_dir, exist_ok=True)
    for name in names or sorted(hints):
        h = hints[name]
        with tempfile.TemporaryDirectory() as tmp:
            png = os.path.join(tmp, 'r.png')
            render(os.path.join(drawings, h['src']), png)
            data = analyse(png, h)
            webp(png, os.path.join(out_dir, f'{name}.webp'))
        with open(os.path.join(out_dir, f'{name}.json'), 'w', encoding='utf-8') as f:
            json.dump(data, f, separators=(',', ':'))
        print(f'{name}: views {data["views"]}, {len(data["parts"])} buttons, {len(data["lights"])} zones')


if __name__ == '__main__':
    main()
