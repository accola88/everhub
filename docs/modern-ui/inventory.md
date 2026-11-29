# OpenLinkHub – Bestandsaufnahme für die neue Oberfläche

Stand 2026-11-14. Quelle: 5 Lese-Agenten über web/*.html, static/js/*.js, src/server/*, src/devices/*.
Alle Schreibaufrufe: JSON mit `deviceId` (Serial). Antwort `{status:1|0, message, data}`.
`GET /api/devices/<serial>` → `{device: <ganzes Go-Struct>}`; getaggte Felder klein (`product`, `serial`, `firmware`, `userProfiles`, `devices`, `rgb`, `profile`, `rpm`, `temperature`, `label`, `channelId`), sonst Go-Namen (`DeviceProfile`, `RGBModes`, `PollingRates`, `HasSpeed`, `Template`, `Usb`, `Connected` …).

## Gemeinsam für (fast) alle Geräte
| Funktion | Daten | Aufruf |
|---|---|---|
| Benutzerprofil wählen | `userProfiles{name:{Active}}` | POST /api/userProfile/change `{userProfileName}` |
| Profil speichern unter | – | PUT /api/userProfile `{deviceId,userProfileName}` (≥3 Zeichen) |
| Profil löschen | inaktive Profile | DELETE /api/userProfile/delete (nicht "default"/aktiv) |
| Helligkeit 0–100 | `DeviceProfile.BrightnessSlider` (Pointer) | POST /api/brightness/gradual `{brightness}` |
| RGB-Profil (Gerät) | `RGBModes`, `DeviceProfile.RGBProfile` | POST /api/color `{channelId:0, profile}` |
| RGB-Cluster | `DeviceProfile.RGBCluster` | POST /api/color/setCluster `{mode:0/1}` |
| OpenRGB | `DeviceProfile.OpenRGBIntegration` | POST /api/color/setOpenRgbIntegration `{mode}` |
| Akku | `BatteryLevel`, GET /api/batteryStats | nur Anzeige (heute nur Sidebar) |
| Offline | `Connected==false` (nur Funkgeräte) | Hinweis statt Seite |

Klassische UI lädt nach vielen Aktionen die Seite neu → neue UI lädt stattdessen Gerätedaten neu.

## Tastaturen (~40 Templates + …WU-Varianten)
Bereiche: Beleuchtung · Tastenbelegung · Drehregler · Leistung · Gerät.
- Layout `Layouts[]`/`DeviceProfile.Layout` → POST /api/keyboard/layout
- Abtastrate `PollingRates` → POST /api/keyboard/pollingRate (nur wenn `Usb` bzw. nicht bei k55,k65rgb,k65rgbRF,k70lux,k70luxrgb,k70rgbRF,k95,k65plusW)
- Schlafmodus `SleepModes` → /api/keyboard/sleep (nur W-Modelle, nur `Usb==false`)
- Entprellzeit `DebounceTimes` → /api/keyboard/debounceTime (k100)
- Auto-Helligkeit `DeviceProfile.AutoBrightness` → /api/keyboard/autoBrightness (k100airW)
- Live-RGB-Sync `DeviceProfile.KeyboardLiveSync` → /api/keyboard/liveSync, Poll /api/led/<id> 100 ms (k95platinum)
- Drehregler `ControlDialOptions` → /api/keyboard/dial; Farben GET /api/keyboard/dial/getColors/<id>, POST …/setColors `{colorZones}`
- Performance-Modal GET /api/keyboard/getPerformance/<id> (4 Checkboxen) → POST /api/keyboard/setPerformance
- Flash Tap GET /api/keyboard/getFlashTap/<id>, Tasten POST /api/keyboard/getKeys/ → POST /api/keyboard/setFlashTap (Vanguard, K70 Max/Pro TKL, Galleon, Clipper)
- Tastenfarbe POST /api/keyboard/color `{keyId,keyOption:0 Taste|1 Reihe|2 alle|3 Auswahl,keys[],color}`; K55-Familie = Zonen (0/2); Funk ohne USB = nur „alle“
- Tastatur-Profile `DeviceProfile.Profiles/Profile` → change/new(PUT)/save/delete unter /api/keyboard/profile/*
- Tastenbelegung: Typen GET /api/keyboard/assignmentsTypes/<id>, Modifier …/assignmentsModifiers/<id>, Taste POST /api/keyboard/getKey/; Werte je Typ (1 /api/input/media, 2/4/8 /api/devices/mouse, 3 /api/input/keyboard, 9 /api/input/mouse, 10 /api/macro/, 21 /api/device/profiles/<id>, 23 /api/application/manualProfiles); Save POST /api/keyboard/updateKeyAssignment. Regeln: toggleDelay≥30, Makro ohne Halten, Sniper braucht Halten, onRelease nicht mit Halten.
- Auslösepunkt (Actuation) POST /api/keyboard/updateActuation, 1–40 (=0,1–4,0 mm) – nur clipperpromini60,k70max,k70protkl,vanguard96pro (kein JSON-Signal)
- Tastatur-Geometrie: `DeviceProfile.Keyboards[Profile].Row{top,css,keys{id:{keyName,color,zone,spacing,keySpace,keyEmpty,noColor,halfKey…}}}` – Layout über CSS-Klassen, keine Koordinaten.
- Unsichere Signale → Fähigkeitstabelle nach `Template` nötig (Actuation, Modifier-Variante, versteckte Polling/Cluster, BrightnessSlider bei k70pmW versteckt).

## Mäuse (38 Templates + WU + Dongles)
Bereiche: DPI · Tastenbelegung · Beleuchtung · Leistung · Gerät.
- DPI: `DeviceProfile.Profiles{i:{name,Value,Color?,Sniper}}`, `MinDPI`,`MaxDPI`, Schritt 100 → POST /api/mouse/dpi `{stages:{i:value}}`
- DPI-Farben: Variante A je Stufe → POST /api/mouse/dpiColors `{colorZones}`; Variante B globale DPI-/Sniper-Farbe mit Zonenfarben → POST /api/mouse/zoneColors `{colorZones,colorDpi,[colorSniper,isSniper]}`
- Zonenfarben `DeviceProfile.ZoneColors`, `ZoneAmount`
- Abtastrate (nur `Usb`), Schlaf (nur W & `Usb==false`), Lift-off `LiftHeights`, Winkelkorrektur, Tastenoptimierung (glaivergb als Select), Linkshänder (m55rgbpro,m75,m75W – blendet andere Taste aus), Ripple + Motion Sync (sabrev2proW,nightswordv2W), Oberfläche `SurfaceSelections` (nightswordv2W), Gesten + Neigung 10–80° (m65rgbultra*, darkstarW) – jeweils /api/mouse/<name>
- Tastenbelegung `KeyAssignment`, `KeyAssignmentTypes` → POST /api/mouse/updateKeyAssignment; Taste 1 ausgeblendet (Scimitar Elite auch 16, Linkshänder 2)
- Abtastraten-Werte: immer den Schlüssel senden, nicht „Hz“.
- Dongle (slipstream): Abtastrate + Liste gekoppelter Geräte `PairedDevices`.

## Headsets & Zubehör
- Headset: RGB, Zonenfarben POST /api/headset/zoneColors, Equalizer 10 Bänder −12…+12 POST /api/headset/equalizer, Schlaf /api/headset/sleep, Mikro-LED `DisableMicIndicator` (invertiert!), Sidetone an/aus + Pegel, ANC (virtuosomaxW), Räder (virtuosomaxW), Tastenbelegung (hs80maxW). Sidetone-Signal aus JSON unzuverlässig → Tabelle.
- Mauspads mm700/mm800, Ständer st100: Zonen-Editor POST /api/misc/color `{areaId,areaOption,color}`, Speichern /api/keyboard/profile/save; st100 zusätzlich Equalizer.
- Scuf-Controller: Vibration L/R, Stick-Emulation (Modus, Empfindlichkeit X/Y, invertieren), Analogkurven 4× (6 Punkte, Totzonen 2–15, Presets Linear/Dynamic/Exponential/Aggressive) GET/SET /api/controller/getGraph|setGraph, Zonenfarben, Schlaf, Tastenbelegung.
- App-Profile (/apps) global, eigene Seite.

## Lüfter-/RGB-Controller, AIO, Speicher, Netzteil, Mainboard
Bereiche: Lüfter & Pumpe · Beleuchtung · LCD · Netzteil · Gerät.
- Pro Kanal: Name/Label (POST /api/label `{channelId,deviceType:0|1,label}`), Temperatur, Drehzahl, Lüfterkurve (POST /api/speed `{channelId,profile}`; Pumpenmodi bei hydro/cone/elite), RGB-Profil (POST /api/color), Betriebsmodus (Mainboard, /api/operatingMode)
- Global: RGB/Lüfterkurve für alle oder Auswahl (`channelIds` → *Bulk, nur bei manchen Geräten vorhanden)
- Modals: RGB-Überschreibung (get/setOverride, Start/Mitte/Ende + Temperatur, Tempo 1–10), Timewarp (lsh), Farbe pro LED (getLedData/setLedData, Ringlayouts nach LED-Anzahl), Temperaturfühler für RGB (setTemperatureProbe, min/max), Hardware-Lichter (lt100), Commander-Duo LED-Anzahl
- Link-Adapter (lsh): Typ, Sammel-RGB, RGB pro Untergerät
- Externe Hubs/ARGB (cc, ccxt, cpro, lncore, lnpro): Typ, Anzahl, eigene LED-Anzahl, ARGB-Ports
- Netzteil: Lüftermodus /api/psu/speed, Spannungen/Ströme/Leistung pro Schiene
- Speicher: je Riegel DDR-Typ, SKU, Temperatur, RGB, Überschreibung, pro LED
- LCD am Pumpenkopf: Modus, Bild, Drehung, Helligkeit, LCD-Zuordnung (siehe LCD)
- Problem: `LedChannels`, `ContainsPump`, `PortId` sind bei vielen Geräten `json:"-"` → aus JSON nicht erkennbar.

## LCD & Displays
- Pumpen-LCD: Modi 0–10 + 100–104 (`LCDModes`), Bild (Modus 10), Drehung 0–3 (Hardware), Helligkeit 0–100.
- Globale LCD-Profile (Seite /lcd), PUT /api/lcd/modes mit profileId: Arc 100, Double Arc 101, Animation 102, Dots 103, Fill 104. Felder: Sensor (0 CPU, 1 GPU, 2 Liquid, 3 CPU-Last, 4 GPU-Last, 5 Pumpe, 6 Fühler, 20 Datum, 21 Zeit), margin, thickness 10–50, gapRadians, Farben (Hintergrund, Rahmen, Trenner, Start, Ende, Text), Animation: workers 1–16, frameDelay 0–100, GIF-Hintergrund, 3 Sensoren.
- Upload POST /api/lcd/upload multipart `animationFile`, max 5 MB, .gif/.jpg/.jpeg/.webp/.bmp (kein PNG), Name nur [A-Za-z0-9]. Server streckt alles auf 480×480, kein Zuschnitt/Zoom/Versatz.
- Fehlt: Bilderliste, Sensorliste, Profil-GET als JSON, Live-Vorschau des aktuellen Frames (Renderer existieren: GenerateScreenImage, GenerateArcScreenImage …).
- Nexus (640×48): Screens aus Kacheln (sensor/battery/clock/track/button), POST /api/nexus/screen, DELETE …/delete; keine GET-Routen.
- Xeneon Edge: Helligkeit/Kontrast/Hintergrundbeleuchtung/Farbton, 11 Widget-Bereiche in 3 Spalten, 16 Widgets, POST /api/xeneon/setWidgetArea|getWidget|saveWidget.

## Backend-Ergänzungen, die nötig wären
1. GET /api/ui/capabilities/<serial> (oder Tabelle im Frontend nach `Template`) – zuverlässige Fähigkeiten inkl. versteckter Felder (LedChannels, ContainsPump, Actuation …).
2. GET-Endpunkte für LCD-Bilder (Liste + Vorschaubild), LCD-Sensoren, LCD-Profile, Nexus-Daten, Makro-/Temperaturprofil-Listen soweit nicht vorhanden.
3. GET /api/lcd/preview/<serial>/<channel> – aktuelles LCD-Bild als JPEG.
4. Upload-Parameter für Zoom/Versatz bei GIFs (Standbilder werden im Browser zugeschnitten).
