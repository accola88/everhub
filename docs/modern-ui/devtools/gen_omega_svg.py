#!/usr/bin/env python3
"""Builds static/ui/img/omega.svg from the user's drawing docs/modern-ui/design/ScufOmega.svg (line art, front + back).

Adds what the OMEGA pages need, without changing the drawing's lines:
  - ids for every button (data-btn = driver button id, see src/devices/scufomega/remap.go ButtonNames)
  - S1 / S2 (upper outer edges of the front), split out of front-details-*
  - back: triggers L2/R2 and bumpers L1/R1 split, paddles P1-P4 (inner pentagon + long outer paddle per side)
  - trigger stops (small sliders inside the trigger housings, drawing only, not reported by the controller)
  - legends of G1-G5 (G1, speaker -, microphone struck through, speaker +, G5) and the 6 segment light strip under them
  - no background rect (the page has its own)
The back view shows the controller from behind: the image's left side is R1/R2, the right side L1/L2; P1-P4 left to right as seen.
usage: gen_omega_svg.py <repo>
"""
import re, sys, os

repo = sys.argv[1]
src = open(os.path.join(repo, 'docs/modern-ui/design/ScufOmega.svg'), encoding='utf-8').read()

def sub1(old, new):
    global src
    if src.count(old) < 1:
        raise SystemExit('not found: ' + old[:60])
    src = src.replace(old, new, 1)

def suball(old, new):
    global src
    if old not in src:
        raise SystemExit('not found: ' + old[:60])
    src = src.replace(old, new)

# no background, no fixed size (the page scales it)
src = re.sub(r'<radialGradient id="grundton".*?</radialGradient>\s*', '', src, flags=re.S)
src = re.sub(r'\s*<rect id="hintergrund"[^>]*/>', '', src)
src = src.replace('width="2048" height="1143" ', '')

# --- front: S1 / S2 out of the details path (same path in both halves, the right one is mirrored)
S = 'M171 284Q146 297 141 312C128 343 115 390 105 434'
# a wide invisible stroke along the thin edge makes S1 / S2 easy to click
suball('M202 247C222 236 253 232 300 233' + S + '"/>', 'M202 247C222 236 253 232 300 233"/>\n        <g class="btn" data-btn="SIDE"><path class="hit" stroke-width="26" d="' + S + '"/><path d="' + S + '"/></g>')
src = src.replace('data-btn="SIDE"', 'id="taste-s1" data-btn="18"', 1).replace('data-btn="SIDE"', 'id="taste-s2" data-btn="19"', 1)

# bumpers seen from the front (top edge of each half): L1 left, R1 right (the right half is the mirrored group)
BUMPF = 'M199 251C207 237 228 230 251 227 269 224 289 229 305 232Q309 233 309 237V242M202 247C222 236 253 232 300 233'
BUMPF_FILL = 'M199 251C207 237 228 230 251 227 269 224 289 229 305 232Q309 233 309 237V242H300C253 241 222 244 199 251Z'
# mark both occurrences first, then fill them in (the new group contains the same path again)
suball(f'<path d="{BUMPF}"/>', '<!--BUMPER-->')
for b in (9, 12):
    sub1('<!--BUMPER-->', f'<g class="btn bumper" id="bumper-{b}" data-btn="{b}"><path class="fillable" stroke="none" d="{BUMPF_FILL}"/><path d="{BUMPF}"/></g>')

# button ids of the front
for gid, b in [('steuerkreuz-links', 1), ('steuerkreuz-oben', 2), ('steuerkreuz-rechts', 3), ('steuerkreuz-unten', 4),
               ('taste-quadrat', 5), ('taste-dreieck', 6), ('taste-kreis', 7), ('taste-kreuz', 8),
               ('analogstick-links', 11), ('analogstick-rechts', 14), ('optionstaste-links', 15), ('optionstaste-rechts', 16),
               ('kleine-mitteltaste', 17), ('touchpad', 29)]:
    sub1(f'id="{gid}"', f'id="{gid}" class="btn" data-btn="{b}"')
sub1('<circle id="mittlere-taste"', '<circle id="mittlere-taste" class="btn" data-btn="0"')
for i in range(1, 6):
    sub1(f'<rect id="untere-taste-{i}"', f'<rect id="untere-taste-{i}" class="btn" data-btn="{23 + i}"')

# the stick caps move live: inner three rings in an own group
for side, cx in (('links', '375.5'), ('rechts', '689.4')):
    caps = [f'<ellipse cx="{cx}" cy="519.2" rx="55.8" ry="52.5" stroke-width="2.55"/>',
            f'<ellipse cx="{cx}" cy="518.4" rx="51" ry="49.4" stroke-width="1.8"/>',
            f'<ellipse cx="{cx}" cy="518.5" rx="38.6" ry="38.6" stroke-width="1.5"/>']
    block = '\n          '.join(caps)
    sub1(block, f'<g class="stick-cap" id="stickkappe-{side}">\n          {block}\n          </g>')

# legends of G1-G5 and the light strip (LEDs 0-4 = legends, 5-10 = strip segments)
LINE = 'currentColor'
def legend(i, x):
    cx, cy = x + 32.1, 669
    if i in (1, 5):
        return f'<text class="led" data-led="{i - 1}" x="{cx}" y="{cy + 4.6}" font-size="13" font-weight="600" text-anchor="middle" fill="#f5f5f2" stroke="none" letter-spacing=".5">G{i}</text>'
    if i in (2, 4):
        sp = f'M{cx - 10} {cy - 2.6}h3.2l4.6-3.8v12.8l-4.6-3.8h-3.2z'
        sign = f'M{cx + 2} {cy}h7' + (f'M{cx + 5.5} {cy - 3.5}v7' if i == 4 else '')
        return f'<path class="led" data-led="{i - 1}" stroke-width="1.3" d="{sp}{sign}"/>'
    # 3: microphone, struck through
    return (f'<path class="led" data-led="2" stroke-width="1.3" d="M{cx - 2.6} {cy - 1.5}v-3a2.6 2.6 0 0 1 5.2 0v3a2.6 2.6 0 0 1-5.2 0z'
            f'M{cx - 5.5} {cy - 1.5}a5.5 5.5 0 0 0 11 0M{cx} {cy + 4}v2.8M{cx - 7} {cy + 6}l14-12"/>')
legends = '\n        '.join(legend(i, x) for i, x in enumerate([322, 411.5, 500.4, 589.4, 679], 1))
x0, x1, gap = 322, 743.2, 4
w = (x1 - x0 - 5 * gap) / 6
strip = '\n        '.join(f'<line class="led strip" data-led="{5 + k}" x1="{x0 + k * (w + gap):.1f}" x2="{x0 + k * (w + gap) + w:.1f}" y1="683" y2="683" stroke-width="1.8"/>' for k in range(6))
sub1('<rect id="untere-taste-5"', '<!--G5-->' + '<rect id="untere-taste-5"')
src = re.sub(r'(<!--G5--><rect id="untere-taste-5"[^>]*/>)', lambda m: m.group(1).replace('<!--G5-->', '') + f'\n        <g id="legenden">\n        {legends}\n        </g>\n        <g id="lichtleiste">\n        {strip}\n        </g>', src)

# --- back: triggers / bumpers / paddles / trigger stops. The two halves are the same paths (right one mirrored), so
# the first occurrence is the image's left half = controller RIGHT, the second = controller LEFT.
TRIG = 'M1211 282C1204 296 1209 318 1219 333 1231 354 1252 366 1276 364 1306 364 1322 350 1330 321L1338 293M1217 281C1214 294 1219 316 1222 327 1232 352 1253 356 1272 356 1303 356 1318 339 1323 315L1328 282'
BUMP = 'M1220 282C1246 267 1281 263 1313 275Q1320 278 1319 284L1317 301M1220 285Q1224 294 1233 291C1258 281 1278 278 1306 289Q1314 293 1317 285'
REST = 'M1224 301Q1232 305 1244 299C1265 290 1288 292 1304 301Q1308 303 1308 309V334M1194 304C1196 338 1180 386 1138 446M1168 338Q1188 332 1182 349C1177 368 1157 414 1147 424Q1141 430 1139 426'
TRIG_FILL = 'M1211 282C1204 296 1209 318 1219 333 1231 354 1252 366 1276 364 1306 364 1322 350 1330 321L1338 293 1328 282 1217 281Z'
# trigger stop: a horizontal slider across the whole trigger
STOP = ('<g class="trigger-stop" stroke-width="1.5"><rect x="1234" y="337" width="74" height="11" rx="5.5"/>'
        '<rect x="1238" y="339.5" width="24" height="6" rx="3" stroke-width="1.2"/></g>')
TRIG_ALL = 'M1211 282C1204 296 1209 318 1219 333 1231 354 1252 366 1276 364 1306 364 1322 350 1330 321L1338 293 1319 280Q1318 276 1313 275C1281 263 1246 267 1220 282Z'
old_shoulder = f'<path d="{TRIG}"/>\n          <path stroke-width="1.6" d="{BUMP}{REST}"/>'
# the upper arcs belong to the trigger too; pressing fills the trigger from the top (rect .trig-level)
# the top of each shoulder in the back view (the hump of the housing above the trigger) is the bumper R1 / L1 (user)
HUMP = 'M1217 282C1229 269 1243 260 1259 255 1278 249 1300 253 1322 260Q1329 262 1329 283'
HUMP_FILL = HUMP + 'L1319 284Q1320 278 1313 275C1281 263 1246 267 1220 282Z'
# back view = seen from behind: image left = controller RIGHT (R1/R2), image right = L1/L2
for b_trig, b_bump, tag in ((13, 12, 'r'), (10, 9, 'l')):
    hump = f'<g class="btn bumper" id="bumper-back-{tag}" data-btn="{b_bump}"><path class="fillable" stroke="none" d="{HUMP_FILL}"/><path d="{HUMP}"/></g>'
    sub1(old_shoulder, hump + '\n          ' +
         f'<g class="btn trigger" id="trigger-{tag}" data-btn="{b_trig}"><clipPath id="clip-trig-{tag}"><path d="{TRIG_ALL}"/></clipPath>'
         f'<path class="fillable" d="{TRIG_ALL}" stroke="none"/><rect class="trig-level" x="1200" y="262" width="146" height="0" clip-path="url(#clip-trig-{tag})" stroke="none"/>'
         f'<path d="{TRIG}"/><path stroke-width="1.6" d="{BUMP}"/>{STOP}</g>\n'
         f'          <path stroke-width="1.6" d="{REST}"/>')

INNER_OUT = 'M1340 649 1329 575Q1326 565 1333 557L1349 533Q1354 526 1362 530L1399 546Q1409 550 1412 561L1430 631Q1436 651 1418 655L1350 658'
OUTER = 'C1314 659 1296 678 1282 709Q1275 724 1271 715C1261 688 1256 665 1263 643L1280 579Q1286 558 1285 533V489Q1285 484 1288 486Q1291 487 1290 490L1291 537C1292 559 1287 571 1282 593L1269 643C1263 668 1268 691 1275 710Q1277 712 1281 705'
INNER = '<path stroke-width="1.9" d="M1334 571Q1332 566 1338 560L1353 539Q1356 534 1362 537L1398 552Q1404 555 1406 563L1417 630Q1420 638 1412 640L1348 649Q1342 650 1341 643Z"/>'
DET = '<path stroke-width="1.35" d="M1334 570 1376 593Q1382 597 1384 604L1391 643M1404 557 1391 592Q1389 597 1391 604L1398 642M1281 613C1274 647 1267 662 1279 695"/>'
OUTER_FILL = 'M1285 489Q1288 484 1290 490L1291 537C1292 559 1287 571 1282 593L1269 643C1263 668 1268 691 1275 710L1271 715C1261 688 1256 665 1263 643L1280 579Q1286 558 1285 533Z'
old_paddle = f'<path d="{INNER_OUT}{OUTER}"/>\n          {INNER}\n          {DET}'
# P1-P4 from left to right as seen in the back view: image left = outer P1, inner P2;
# image right = inner P3, outer P4
for b_in, b_out, tag in ((21, 20, 'r'), (22, 23, 'l')):
    sub1(old_paddle,
         f'<g class="btn paddle" id="paddel-{tag}-innen" data-btn="{b_in}"><path class="fillable" stroke="none" d="{INNER_OUT}Z"/><path d="{INNER_OUT}"/>{INNER}'
         f'<path stroke-width="1.35" d="M1334 570 1376 593Q1382 597 1384 604L1391 643M1404 557 1391 592Q1389 597 1391 604L1398 642"/></g>\n'
         f'          <g class="btn paddle" id="paddel-{tag}-aussen" data-btn="{b_out}"><path class="hit" stroke-width="24" d="M1288 492V537C1289 559 1284 571 1280 590L1266 643C1261 668 1265 690 1273 712"/><path class="fillable" stroke="none" d="{OUTER_FILL}"/>'
         f'<path d="M1350 658{OUTER}"/><path stroke-width="1.35" d="M1281 613C1274 647 1267 662 1279 695"/></g>')

# line colour from the page (currentColor), fills for the highlight
suball('stroke="#f5f5f2"', 'stroke="currentColor"')
suball('fill="#f5f5f2"', 'fill="currentColor"')
src = src.replace('<title id="titel">Gamecontroller in Vorder- und Rückansicht</title>', '<title id="titel">SCUF OMEGA</title>')
out = os.path.join(repo, 'static/ui/img/omega.svg')
open(out, 'w', encoding='utf-8').write(src)
print(out, len(src))
