# SVG-Zeichenliste für EverHub

Stand 30. November 2026. Jeder offene Eintrag steht für eine neue Grundzeichnung. Zusammengefasste Modelle teilen sich eine Vorlage. Wo sich Tasten, Leuchtzonen, Anschlüsse oder Gehäusedetails unterscheiden, bekommen sie eigene Ebenen oder Varianten. Die Gruppierung beschreibt den geplanten Zeichenaufwand.

| Bereich | Neue Grundzeichnungen |
|---|---:|
| Mäuse | 17 |
| Headsets | 6 |
| Controller | 1 |
| Zubehör | 4 |
| **Mäuse, Headsets, Controller und Zubehör** | **28** |
| Optionale Tastaturgehäuse | +32 |
| **Mit Tastaturen** | **60** |
| Optionale LCD-Gehäuse | +7 |
| **Mit Tastaturen und LCD-Gehäusen** | **67** |

## Vorhandene Gerätezeichnungen

- [x] [Corsair K100](K100.svg)
- [x] [Corsair SABRE v3 PRO](SabreV3.svg)
- [x] [SCUF OMEGA](ScufOmega.svg)
- [x] [AVerMedia Live Gamer Ultra 2.1](LiveGamerUltra21.svg)

## Mäuse · 17

- [ ] Dark Core RGB PRO / PRO SE
- [ ] Dark Core RGB SE
- [ ] Darkstar
- [ ] Glaive RGB / RGB PRO
- [ ] Harpoon RGB / RGB PRO / V2
- [ ] Ironclaw RGB / RGB Wireless
- [ ] Ironclaw SE
- [ ] Katar Pro / Pro XT / Pro Wireless
- [ ] M55 / M55 Wireless
- [ ] M55 RGB PRO
- [ ] M65 PRO RGB / RGB ELITE / RGB ULTRA / ULTRA Wireless
- [ ] M75 / M75 Wireless / M75 AIR. Gemeinsame Kontur, mit Varianten für Seitentasten und Beleuchtung. [Corsair M75-Vergleich](https://www.corsair.com/au/en/explorer/gamer/mice/corsair-m75-vs-m75-air-whats-the-difference/)
- [ ] Nightsabre
- [ ] Nightsword RGB
- [ ] Nightsword V2
- [ ] Sabre RGB PRO / RGB PRO Wireless / PRO Champion Series
- [ ] Scimitar RGB / PRO RGB / RGB ELITE / ELITE / ELITE SE

Die **symmetrische SABRE v2 PRO** kann die vorhandene v3-Kontur verwenden. Die Zuordnung zu den passenden Treibern erfolgt in EverHub. Für die übrigen Mausgruppen lassen sich Tasten und RGB-Zonen je Treiber abgleichen. [Corsair-Vergleich der SABRE-Formen](https://www.corsair.com/uk/en/explorer/gamer/mice/corsair-sabre-v3-pro-purevector-series-vs-corsair-sabre-v2-pro-series-whats-the-difference/) · [Tasten und Zonen der Mausgruppen](svg-liste.md#mäuse-31-gehäusemodelle-55-treiber)

## Headsets · 6

- [ ] HS80 RGB USB / Wireless
- [ ] HS80 MAX
- [ ] Virtuoso Wireless / SE / RGB XT. Bügel, Muscheln und Anschlüsse vor dem Zusammenlegen abgleichen.
- [ ] Virtuoso MAX
- [ ] VOID Elite Wireless
- [ ] VOID Wireless V2 / VOID MAX V2

## Controller · 1

- [ ] SCUF Envision Pro / Envision Pro V2. Beide verwenden derzeit eine angepasste OMEGA-Zeichnung. [Platzhalter im Code](../../../static/ui/js/pages/envision-common.js)

## Zubehör · 4

- [ ] MM700 RGB / MM700 3XL. Eine skalierbare Vorlage mit zwei Größenvarianten.
- [ ] MM800 RGB Polaris
- [ ] ST100
- [ ] LT100

## Tastaturgehäuse · 32 optional

EverHub zeichnet die Tasten aus den Layoutdaten. Die 66 Tastatur-Layout-Fakes und die Sprachvarianten werden über diese Daten abgedeckt. Die Liste hier gilt für eigene Gehäusekonturen. Aus der vorhandenen K100-Zeichnung für ISO erzeugt EverHub auch eine ANSI-Darstellung. [Tastaturdarstellung im Projekt](../../FORK.md#device-drawings)

### Gemeinsame Vorlagen · 6

- [ ] K55 RGB PRO / PRO XT. Gemeinsame Außenmaße und unterschiedliche Beleuchtung. [PRO](https://www.corsair.com/ww/en/p/keyboards/ch-9226765-it/k55-rgb-pro-gaming-keyboard-it-ch-9226765-it) · [PRO XT](https://www.corsair.com/ww/it/p/keyboards/ch-9226715-be/k55-rgb-pro-xt-gaming-keyboard-be-ch-9226715-be)
- [ ] K65 RGB / K65 RGB RAPIDFIRE
- [ ] K70 CORE TKL / K70 CORE TKL Wireless
- [ ] K70 LUX / K70 LUX RGB
- [ ] K95 PLATINUM / K95 PLATINUM XT
- [ ] VANGUARD 96 / VANGUARD 96 PRO / VANGUARD 96 Wireless. Gleiche Außenmaße. [96](https://www.corsair.com/ca/en/explorer/gamer/keyboards/vanguard-96/) · [96 PRO](https://www.corsair.com/us/en/explorer/gamer/keyboards/vanguard-pro-96/) · [Wireless](https://www.corsair.com/us/en/explorer/gamer/keyboards/vanguard-96-wireless/)

### Einzelvorlagen · 26

- [ ] Clipper Pro Mini 60
- [ ] Galleon 100 SD
- [ ] K100 AIR
- [ ] K55 RGB
- [ ] K55 CORE RGB
- [ ] K55 CORE TKL
- [ ] K57 RGB Wireless
- [ ] K60 RGB PRO
- [ ] K60 RGB PRO LP
- [ ] K65 PLUS Wireless
- [ ] K65 PRO MINI
- [ ] K65 RGB MINI
- [ ] K68 RGB
- [ ] K70 CORE RGB
- [ ] K70 MAX
- [ ] K70 RGB MK.2
- [ ] K70 PRO
- [ ] K70 PRO MINI Wireless
- [ ] K70 PRO TKL
- [ ] K70 RGB RAPIDFIRE
- [ ] K70 RGB TKL Champion Series
- [ ] K95
- [ ] MAKR 75
- [ ] STRAFE RGB
- [ ] STRAFE RGB MK.2
- [ ] VANGUARD 99 AIR

## LCD-Gehäuse · 7 optional

Der LCD-Editor hat bereits einen gemeinsamen runden Rahmen. NEXUS und XENEON EDGE haben eigene Bildschirmvorschauen. Die folgenden Vorlagen ergänzen die jeweiligen Gehäusefronten. H100i, H150i und H170i können sich innerhalb einer Pumpenkopffamilie eine Vorlage teilen. [Runder LCD-Rahmen](../../../static/ui/js/pages/lcd.js) · [NEXUS und XENEON EDGE](../../../static/ui/js/pages/display.js)

- [ ] iCUE NEXUS
- [ ] XENEON EDGE
- [ ] NAUTILUS LCD Cap
- [ ] XC7 ELITE LCD
- [ ] iCUE LINK XD5 ELITE LCD
- [ ] ELITE LCD / ELITE LCD XT. Gemeinsame Vorlage mit Varianten für die Pumpenabdeckung.
- [ ] iCUE LINK AIO-LCD. Gemeinsame Vorlage für die Pumpenfront.

## Geräte mit vorhandener funktionaler Darstellung

Lüfter, Hubs, Commander, Lighting Nodes, RAM, Netzteile und Funkempfänger brauchen für ihre aktuellen Seiten keine zusätzlichen Zeichnungen.
