#!/usr/bin/env python3
"""Battery icons for the KDE Plasma battery list (extras/kde-battery-icons): one icon per kind of device, as KDE picks them
by kind (plasma-workspace BatteryIcon.qml):

    input-mouse-battery     the SABRE v3 PRO from above (outline, button seam and wheel of static/ui/img/sabrev3.svg)
    input-gaming-battery    the SCUF OMEGA from the front (outline, sticks and touchpad of static/ui/img/omega.svg)
    audio-headset-battery   a headset in the proportions of the HS80 drawing: band, solid ear cups, boom
    input-keyboard-battery  a keyboard without cable (K100 AIR) on the pixel grid, keys as Breeze draws them

Breeze style: one colour (ColorScheme-Text, KDE recolours it for the colour scheme), 1 px lines, Breeze's bolt as the battery
mark; 16, 22 and 24 px (as Breeze: larger sizes are scaled from 24, so the lines keep the weight of the other icons); each
also as -symbolic (the tray asks for that one).

    python3 trayicons.py [OUTDIR]      default: extras/kde-battery-icons/icons of the repository
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(HERE, '..', '..', '..', '..', 'extras', 'kde-battery-icons', 'icons')
STYLE = '<style type="text/css" id="current-color-scheme">.ColorScheme-Text { color: #fcfcfc; }</style>'
BOLT = 'M5 3 3 8H5V11L7 6H5Z'      # Breeze's battery bolt on the 22 px grid (x 3..7, y 3..11)

# SABRE v3 PRO from above, in the coordinates of sabrev3.svg (group "draufsicht" without its translate): the front edge of
# the main buttons and the housing (the openings of the side buttons closed), the seam of the buttons, the split, the wheel
SABRE_BOX = (1275, 102, 1780, 1062)
SABRE_OUTLINE = ('M1294 188C1322 155 1416 116 1484 102L1569 102C1637 116 1731 155 1758 188L1763 197C1770 201 1773 224 1772 247'
                 'L1766 398C1762 474 1758 552 1760 637C1762 711 1780 763 1779 813C1775 889 1748 954 1700 999C1656 1041 1594 1062'
                 ' 1526 1062C1458 1062 1396 1041 1352 999C1304 954 1277 889 1275 813C1274 763 1292 724 1293 671L1291 520L1287 400'
                 'L1286 357C1282 298 1275 215 1294 188Z')
SABRE_SEAM = ('M1300 374C1302 398 1306 405 1319 419L1373 476C1384 488 1399 494 1415 495 1450 498 1484 499 1527 499 1570 499 1604'
              ' 498 1639 495 1655 494 1670 488 1681 476L1735 419C1748 405 1752 398 1754 374')
SABRE_SPLIT_TOP = 'M1526 102V204'
SABRE_SPLIT_LOW = 'M1526 332V497'

# SCUF OMEGA from the front, in the coordinates of omega.svg (path "front-gehaeuse", the sticks, the touchpad)
OMEGA_BOX = (49, 242, 1018, 875)
OMEGA_OUTLINE = ('M198 252C231 244 293 243 360 242Q364 242 365 245L372 242H691L699 245Q701 242 705 242C772 243 834 244 867 252 874'
                 ' 254 878 257 882 265 905 304 930 356 947 399 976 476 1003 562 1011 650 1016 705 1018 771 1008 810 1000 837 981'
                 ' 859 946 868 918 875 896 864 876 846 842 814 810 756 792 714 784 694 770 686 750 686H315C295 686 281 694 273 714'
                 ' 255 756 223 814 189 846 169 864 147 875 119 868 84 859 65 837 57 810 47 771 49 705 54 650 62 562 89 476 118 399'
                 ' 135 356 160 304 183 265 187 257 191 254 198 252Z')
OMEGA_TOUCHPAD = 'M366 246V404Q366 420 384 420H681Q699 420 699 404V246'
OMEGA_STICKS = ((375.5, 522), (689.4, 522))


def svg(n, body):
    return f'<svg xmlns="http://www.w3.org/2000/svg" width="{n}" height="{n}" viewBox="0 0 {n} {n}">{STYLE}{body}</svg>\n'


def fill(d, extra=''):
    return f'<path class="ColorScheme-Text" fill="currentColor" {extra} d="{d}"/>'.replace('  ', ' ')


def line(d, sw, extra=''):
    return (f'<path class="ColorScheme-Text" fill="none" stroke="currentColor" stroke-width="{sw:.3f}" stroke-linecap="round"'
            f' stroke-linejoin="round" {extra} d="{d}"/>').replace('  ', ' ')


def bolt(tx, ty, s=1):
    return fill(BOLT, f'transform="translate({tx:g} {ty:g}) scale({s:g})"')


def fit(box, x0, x1, y0, y1):
    """scale and offset that fit the box into x0..x1, y0..y1 (in proportion, centred)"""
    bw, bh = box[2] - box[0], box[3] - box[1]
    s = min((x1 - x0) / bw, (y1 - y0) / bh)
    return s, x0 + ((x1 - x0) - bw * s) / 2 - box[0] * s, y0 + ((y1 - y0) - bh * s) / 2 - box[1] * s


def drawn(s, tx, ty, parts):
    return f'<g transform="translate({tx:.3f} {ty:.3f}) scale({s:.5f})">{parts}</g>'


def mouse(n):
    if n == 16:   # body in the middle, bolt inside (as Breeze's 16 px mouse)
        s, tx, ty = fit(SABRE_BOX, 4, 12, 1.5, 14.5)
        return svg(n, drawn(s, tx, ty, line(SABRE_OUTLINE, 1 / s) + line(SABRE_SPLIT_TOP, 1 / s)) + bolt(3.25, 3.6, 0.8))
    # the body (the weight of the icon) near the middle, the bolt left of it: the icon sits in the middle of its column
    area, b = {22: ((7.5, 16.5, 2.5, 19.5), (-1.5, 0, 1)), 24: ((8.25, 17.75, 3, 21), (-0.5, 1, 1))}[n]
    s, tx, ty = fit(SABRE_BOX, *area)
    wheel = line('M1526 228V308', 1.6 / s)           # the wheel as a short bar
    return svg(n, drawn(s, tx, ty, line(SABRE_OUTLINE, 1 / s) + line(SABRE_SEAM, 1 / s) + line(SABRE_SPLIT_LOW, 1 / s) + wheel)
               + bolt(*b))


def controller(n):
    area, b, r = {16: ((3.5, 15.5, 5, 15), (-1.7, -1.6, 0.75), 1.05), 22: ((3.75, 20.25, 6.5, 20.5), (-1.7, -1.3, 0.95), 1.5),
                  24: ((3.75, 21.75, 7, 22), (-1.5, -1, 1), 1.6)}[n]
    s, tx, ty = fit(OMEGA_BOX, *area)
    sticks = ''.join(f'<circle class="ColorScheme-Text" fill="none" stroke="currentColor" stroke-width="{1 / s:.3f}" cx="{x}"'
                     f' cy="{y}" r="{r / s:.1f}"/>' for x, y in OMEGA_STICKS)
    parts = line(OMEGA_OUTLINE, 1 / s) + ('' if n == 16 else line(OMEGA_TOUCHPAD, 1 / s)) + sticks
    return svg(n, drawn(s, tx, ty, parts) + bolt(*b))


def headset(n):
    """on the 22 px grid: band, solid ear cups, the boom on the left cup (right in the picture), the bolt in the middle
    between the cups; 16 px scaled, 24 px moved by one pixel (as Breeze)"""
    k, off = {16: (16 / 22, 0), 22: (1, 0), 24: (1, 1)}[n]
    sw = 1 / k
    cup = 'a1.6 1.6 0 0 1 1.6-1.6h1.3a1.6 1.6 0 0 1 1.6 1.6v4.8a1.6 1.6 0 0 1-1.6 1.6h-1.3a1.6 1.6 0 0 1-1.6-1.6z'
    body = (line('M4.5 12.5V11a6.5 6.5 0 0 1 13 0v1.5', sw) + fill('M2.5 12.6' + cup) + fill('M15 12.6' + cup)
            + line('M15.5 17.5C14.5 19.5 13.5 20 12 20', sw) + fill('M10.5 19.2h1.6v1.6h-1.6z')
            + bolt(11 - 5 * 0.78, 12.5 - 7 * 0.78, 0.78))           # centred on x 11 (middle), y 12.5 (middle of the cups)
    return svg(n, f'<g transform="translate({off} {off}) scale({k:.4f})">{body}</g>')


def keyboard(n):
    """the case, its top strip and the keys on whole pixels (crisp at 1:1), no cable; bolt at the top left"""
    if n == 16:
        return svg(n, fill('M1 6h14v9H1zM2 7v1h12V7zM2 9v5h12V9z', 'fill-rule="evenodd"')
                   + fill('M3 10h1v1H3zm2 0h1v1H5zm2 0h1v1H7zm2 0h1v1H9zm2 0h2v1h-2zM3 12h2v1H3zm3 0h6v1H6zm7 0h1v1h-1z')
                   + bolt(-1.6, -2.6, 0.75))
    body = (fill('M2 9h18v11H2zM3 10v1h16v-1zM3 12v7h16v-7z', 'fill-rule="evenodd"')
            + fill('M4 13h1v1H4zm2 0h1v1H6zm2 0h1v1H8zm2 0h1v1h-1zm2 0h1v1h-1zm2 0h1v1h-1zm2 0h2v1h-2z'
                   'M4 15h2v1H4zm3 0h1v1H7zm2 0h1v1H9zm2 0h1v1h-1zm2 0h1v1h-1zm2 0h3v1h-3z'
                   'M4 17h2v1H4zm3 0h8v1H7zm9 0h2v1h-2z')
            + bolt(0, -3))
    return svg(n, body if n == 22 else f'<g transform="translate(1 1)">{body}</g>')


ICONS = {'input-mouse-battery': mouse, 'input-gaming-battery': controller, 'audio-headset-battery': headset,
         'input-keyboard-battery': keyboard}

if __name__ == '__main__':
    for n in (16, 22, 24):
        d = os.path.join(OUT, str(n))
        os.makedirs(d, exist_ok=True)
        for name, make in ICONS.items():
            text = make(n)
            for suffix in ('', '-symbolic'):
                with open(os.path.join(d, f'{name}{suffix}.svg'), 'w', encoding='utf-8') as f:
                    f.write(text)
    print(f'{len(ICONS) * 3 * 2} icons in {os.path.normpath(OUT)}')
