# Welche Geräte eine Zeichnung (SVG) brauchen

Stand 15.11.2026. Aus den Treiberdaten erzeugt (Tasten = Standardbelegung des Treibers, Zonen = Leuchtzonen).
Die linke Haupttaste fehlt bei den Tasten absichtlich – sie lässt sich nicht belegen.

**Keine Zeichnung nötig** (wird aus Daten gezeichnet): alle Tastaturen (aus den Layoutdateien; der K100 bekommt
deine Zeichnung `K100.svg`), Lüfter, Pumpen, Hubs, Controller (Commander, Lighting Node), AIOs, RAM, Netzteile,
LCD-Displays, Funkempfänger.

## Wie die Zeichnungen aufgebaut sein sollten

- Stil wie `K100.svg`: weiße Konturen auf Anthrazit, `viewBox` gesetzt, kein Logo eines Herstellers.
- Jede belegbare Taste ein eigenes Element mit `id="taste-<Name>"`, Name wie in der Liste unten
  (z. B. `id="taste-DPI +"` → bitte Leerzeichen durch `-` ersetzen: `taste-DPI-+`).
- Jede Leuchtzone ein eigenes Element mit `id="zone-<Name>"` (z. B. `zone-Logo`, `zone-Side-Accent-1`);
  die Zone wird später mit der eingestellten Farbe gefüllt bzw. leuchtet im Effekt mit.
- Mehrere Modelle mit gleichem Gehäuse können sich eine Zeichnung teilen (steht unten dabei).

## Mäuse (31 Gehäuse/Modelle, 55 Treiber)

| Zeichnung | Treiber (W = Funk, WU = gleiches Modell am Kabel) | Tasten | Zonen |
|---|---|---|---|
| Dark Core RGB PRO / PRO SE (ein Gehäuse) | darkcorergbproW/WU, darkcorergbproseW/WU | Right Button, Middle Button, Forward Button, Back Button, DPI +, DPI -, Profile Button | Scroll, Logo, Side Accent 1–6 |
| Dark Core RGB SE | darkcorergbseW/WU | Right Button, Middle Button, Back Button, Forward Button, DPI Up, DPI Down, Sniper, Profile Button | Logo, Scroll, Side |
| Darkstar | darkstarW/WU | Right Button, Middle Button, Scroll Left, Scroll Right, Side Front Up, Side Front Down, Side Back Up, Side Back Down, Forward, Back, DPI +, DPI -, Profile Up, Profile Down, Tilt Front/Back/Left/Right | Front Left, Front Right, Side Accent 1–6, Logo |
| Glaive RGB / Glaive RGB PRO (ein Gehäuse) | glaivergb, glaivergbpro | Right Button, Middle Button, Back Button, Forward Button, DPI Toggle (PRO: DPI Up, DPI Down) | Front, Logo, Side |
| Harpoon RGB / RGB PRO / V2 (ein Gehäuse) | harpoonW/WU, harpoonrgbpro, harpoonV2W/WU | Right Button, Middle Button, DPI Button, Back Button, Forward Button | Logo |
| Ironclaw RGB | ironclaw, ironclawW/WU | Right Button, Middle Button, Back Button, Forward Button, DPI Button, Profile Button | Logo, Scroll (Wireless zusätzlich Front) |
| Ironclaw SE | ironclawSEW/WU | Right Button, Middle Button, Forward Button, Back Button, DPI +, DPI -, Profile Up, Profile Down, Option Button | Logo, Scroll, Front |
| Katar Pro / Pro XT / Pro Wireless (ein Gehäuse) | katarpro, katarproxt, katarproW | Right Button, Middle Button, Forward Button, Back Button, DPI Button | Scroll (Wireless: keine) |
| M55 / M55 Wireless | m55, m55W | Right Button, Middle Button, Forward Button, Back Button, DPI Button | – (nur DPI-Anzeige) |
| M55 RGB PRO | m55rgbpro | Right Button, Middle Button, Left Back, Left Forward, Right Back, Right Forward, DPI Button | Logo |
| M65 PRO RGB / RGB ELITE / RGB ULTRA (ein Gehäuse) | m65prorgb, m65rgbelite, m65rgbultra, m65rgbultraW/WU | Right Button, Middle Button, Back Button, Forward Button, DPI Up, DPI Down, Sniper (Ultra zusätzlich Tilt Front/Back/Left/Right) | Front oder Scroll, Logo |
| M75 / M75 Wireless | m75, m75W/WU | Right Button, Middle Button, Left Back, Left Forward, Right Back, Right Forward, DPI Button | Bottom, Logo |
| M75 AIR | m75AirW/WU | Right Button, Middle Button, Forward Button, Back Button | – (nur DPI-Anzeige) |
| Nightsabre | nightsabreW/WU | Right Button, Middle Button, Scroll Left, Scroll Right, Forward, Back, DPI +, DPI -, Profile Up, Profile Down | Front Left, Front Right, Left Palm 1–3, Right Palm 1–3, Logo, Rear Bottom 1–3 |
| Nightsword RGB | nightswordrgb | Right Button, Middle Button, Back Button, Forward Button, DPI Up, DPI Down, Sniper, Profile Up, Profile Down | Front, Scroll, Logo, Rear |
| Nightsword V2 | nightswordv2W/WU | Right Button, Middle Button, Left Tilt, Right Tilt, Forward, Back, Profile, DPI +, DPI -, Elgato | Logo, Scroll, Bottom |
| Sabre RGB PRO / Sabre Pro CS / Sabre V2 Pro (ein Gehäuse) | sabrergbpro, sabrergbproW/WU, sabreprocs, sabrev2proW/WU | Right Button, Middle Button, Back Button, Forward Button, DPI (V2 Pro ohne DPI) | Logo, Scroll (Pro CS / V2 Pro: keine) |
| Scimitar (RGB, PRO RGB, RGB ELITE, ELITE, ELITE SE – ein Gehäuse) | scimitar, scimitarrgb, scimitarprorgb, scimitarrgbelite, scimitarW/WU, scimitarSEW/WU | Right Button, Middle Button, DPI Button, Profile Switch, Side Button 1–12 | Front, Scroll, Side, Logo (Elite SE: Side, Logo) |

Kleinste sinnvolle Anzahl: **18 Mauszeichnungen**, wenn die oben als „ein Gehäuse“ markierten Modelle eine
gemeinsame Zeichnung nutzen.

## Headsets (kommen in Phase 5 – Tasten/Zonen trage ich nach, sobald ich sie aus den Treibern gelesen habe)

| Zeichnung | Treiber |
|---|---|
| HS80 RGB (USB und Wireless) | hs80rgb, hs80rgbW/WU |
| HS80 MAX | hs80maxW |
| Virtuoso (Wireless, SE, RGB XT – vermutlich eine Zeichnung für alle drei) | virtuosoW/WU, virtuosoSEW/WU, virtuosorgbXTW/WU |
| Virtuoso MAX | virtuosomaxW |
| VOID Elite Wireless | voideliteW |
| VOID Wireless V2 / VOID MAX V2 (ein Treiber für beide) | voidV2W |

## Controller

| Zeichnung | Treiber |
|---|---|
| Scuf Envision Pro / Envision Pro V2 (ein Gehäuse) | scufenvisionproW/WU, scufenvisionproV2W/WU |

## Zubehör

| Zeichnung | Treiber | Hinweis |
|---|---|---|
| MM700 RGB / MM700 3XL | mm700 | ein Treiber für beide Größen; Zonen trage ich in Phase 5 nach |
| MM800 RGB Polaris | mm800 | Zonen trage ich in Phase 5 nach |
| ST100 | st100 | Headset-Ständer, 9 Leuchtzonen |
| LT100 | lt100 | Lichtturm, je Turm 27 LEDs – ersetzt die heutige Ringdarstellung |

## Optional (geht auch ohne Zeichnung)

| Gerät | Warum optional |
|---|---|
| iCUE NEXUS | Touch-Leiste 640 × 48 – wird als Bildschirmfläche gezeichnet |
| Xeneon Edge | Display – wird als Bildschirmfläche mit Widget-Bereichen gezeichnet |

**Gesamt: 18 Mäuse + 6 Headsets + 1 Controller + 4 Zubehör = 29 Zeichnungen** (plus der K100, die schon da ist).
