# PicSetGo – Einheitliche Metadata-API

## Ziel

Eigenständiges, optional nutzbares Subsystem zum Lesen, Bearbeiten, Hinzufügen, Entfernen und Übertragen von Metadaten moderner, professioneller, historischer und hardwarespezifischer Grafikformate. Metadatenänderungen sollen möglichst ohne Pixeldekodierung und grundsätzlich ohne stillschweigende Neukompression erfolgen.

Dieses Dokument ist ein Architektur- und Anforderungskatalog, kein bereits implementierter API-Vertrag.

## 1. Grundfunktionen

| Funktion | Beschreibung |
|---|---|
| Read | Metadaten auslesen |
| Inspect | Technische Bildinformationen ermitteln |
| Get | Einzelne Felder abfragen |
| Set | Werte setzen oder überschreiben |
| Add | Werte hinzufügen |
| Remove | Einzelne Felder entfernen |
| Clear | Kategorien entfernen |
| Copy | Metadaten zwischen Bildern kopieren |
| Merge | Metadaten zusammenführen |
| Convert | Zwischen Formaten übertragen |
| Validate | Gültigkeit prüfen |
| Capabilities | Lese- und Schreibfähigkeiten abfragen |
| Raw | Originale Metadatenblöcke zugänglich machen |
| JSON | Maschinenlesbare Ausgabe |

## 2. Allgemeine und beschreibende Metadaten

| Feld | Beschreibung |
|---|---|
| Title | Bildname oder Titel |
| Subtitle | Untertitel |
| Description | Bildbeschreibung |
| Comments | Kommentare und Anmerkungen |
| Authors | Autoren und Künstler |
| Creator | Ersteller |
| Contributor | Mitwirkende |
| Publisher | Herausgeber |
| Copyright | Copyright-Vermerk |
| CopyrightYear | Copyright-Jahr |
| RightsHolder | Rechteinhaber |
| RightsUsageTerms | Nutzungsbedingungen |
| License | Lizenz |
| LicenseURL | Lizenzlink |
| Website | Website |
| Contact | Kontaktinformationen |
| Keywords | Schlagwörter und Tags |
| Category | Kategorie |
| Subject | Thema oder Motiv |
| Rating | Bewertung |
| Label | Benutzerdefinierte Kennzeichnung |
| Language | Sprache |
| Software | Erstellungssoftware |
| SoftwareVersion | Softwareversion |
| Organization | Organisation |
| ProjectName | Projektname |
| DocumentID | Dokumentkennung |
| ImageID | Bildkennung |
| Source | Herkunft |
| Credit | Namensnennung |
| CreatedAt | Erstellungsdatum |
| ModifiedAt | Änderungsdatum |
| DigitizedAt | Digitalisierungsdatum |
| Custom | Benutzerdefinierte Metadaten |

Der eingebettete Titel ist unabhängig vom Dateinamen. Lesen und Schreiben erfolgen entsprechend den Fähigkeiten des Formats.

## 3. Technische Bildinformationen

| Feld | Beschreibung | Bearbeitbar |
|---|---|---|
| Format, FormatVariant, FormatVersion | Format, Variante, Version | Nein |
| MIMEType, FileSize | MIME-Typ, Dateigröße (sofern bekannt) | Nein |
| Width, Height | Bildabmessungen | Nein |
| BitDepth, BitsPerChannel, BitsPerPixel | Farbtiefe und Präzision | Nein |
| ChannelCount, ColorModel | Kanäle und Farbmodell | Nein |
| ColorSpace | Deklarierter Farbraum | Bedingt |
| PaletteSize, HasAlpha | Palettengröße, Alphakanal | Nein |
| AlphaMode | Straight/Premultiplied | Bedingt |
| Compression, Lossless | Kompression und Verlustfreiheit | Nein |
| ByteOrder | Byte-Reihenfolge | Nein |
| Orientation | Orientierung | Ja |
| DPI | Druckauflösung | Ja |
| PixelAspectRatio | Pixel-Seitenverhältnis | Ja |
| Interlaced | Interlace-Modus | Nein |
| Gamma | Gammawert | Bedingt |

Eine geänderte Farbraumdeklaration ist keine Farbraumkonvertierung.

## 4. Kamera- und Fotometadaten

| Bereich | Felder |
|---|---|
| Kamera | Hersteller, Modell, Seriennummer |
| Objektiv | Hersteller, Modell, Seriennummer |
| Belichtung | Belichtungszeit, Blende, ISO |
| Brennweite | Tatsächliche und 35-mm-äquivalente Brennweite |
| Aufnahme | Aufnahmezeitpunkt, Zeitzone |
| Einstellungen | Weißabgleich, Belichtungsprogramm, Messmethode |
| Blitz | Blitzmodus, Blitzauslösung |
| Sensor | Sensorbreite, Sensorhöhe, Sensorauflösung |
| GPS | Breitengrad, Längengrad, Höhe |
| Standort | Land, Region, Stadt, Ortsbeschreibung |
| RAW | RAW-Format, eingebettete Vorschauen |
| Weitere | Belichtungskorrektur, Fokusdistanz, Aufnahme-ID |

Soweit möglich auch bearbeiten und entfernen.

## 5. Animationen

- `FrameCount`, `Duration`, `FrameDurations`: Anzahl, Gesamtdauer und Einzeldauer.
- `LoopCount`, `LoopMode`: Wiederholungen und Wiederholungsverhalten.
- `CanvasWidth`, `CanvasHeight`, `FrameOffsets`: Animationsfläche und Frame-Positionen.
- `DisposalMethods`, `BlendModes`, `BackgroundColor`: Wiedergabeverhalten.
- `FrameNames`, `FrameMetadata`: Namen und Metadaten einzelner Frames.

Zeitangaben und Wiederholungen nur dann bearbeiten, wenn dies ohne Neukodierung möglich ist. Relevant für GIF, ANI, IFF ANIM und zukünftige APNG- und WebP-Animationen.

## 6. Dokumente und mehrseitige Bilder

- `PageCount`, `PageNames`: Seitenanzahl und Namen.
- `LayerCount`, `LayerNames`, `LayerGroups`: Ebenen und Gruppen.
- `LayerVisibility`, `LayerOpacity`, `LayerBlendMode`: Ebeneneigenschaften.
- `DocumentWidth`, `DocumentHeight`, `DocumentResolution`: Dokumentgröße und Auflösung.
- `HasComposite`, `HasThumbnail`: Gespeichertes Gesamtbild und Vorschau.

Relevant für PSD, PSB, Krita, OpenRaster, TIFF und OpenEXR. Ebenenbearbeitung von allgemeiner Metadatenbearbeitung trennen.

## 7. Gaming- und GPU-Texturen

| Feld | Beschreibung |
|---|---|
| TextureType | 1D, 2D, 3D, Cubemap, Array |
| TextureFormat | Native Formatbezeichnung |
| GPUCompression | BC1–BC7, ETC, ASTC, PVRTC usw. |
| MipmapCount, MipmapLevels | Anzahl und Abmessungen der Mipmaps |
| ArraySize, FaceCount, Depth | Array-Elemente, Cubemap-Seiten, Tiefe |
| TextureCount | Anzahl enthaltener Texturen |
| BlockWidth, BlockHeight | Kompressionsblockgröße |
| BitsPerBlock, BitsPerPixel | Speicherpräzision |
| SRGB, Swizzle | sRGB-Kennzeichnung, Kanalzuordnung |
| WrapMode, FilterMode | Wiederholungs- und Filterverhalten |
| PaletteFormat, PaletteCount | Texturpaletten |
| Platform, VRAMPosition | Zielplattform, Grafikspeicherposition |
| NativeFlags | Formatspezifische Flags |
| KeyValueMetadata | Native Schlüssel-Wert-Metadaten |

Relevant für DDS, KTX1/2, Basis Universal, VTF, BLP, PVR, TIM/TIM2, GIM, TPL, BTI, TEX0, GVR, XVR, ASTC und PKM. Headerinformationen auch bei noch nicht dekodierbaren Varianten melden, sofern verlässlich verfügbar.

## 8. Retrocomputing-Metadaten

Allgemeine Felder: `Platform`, `Hardware`, `Chipset`, `VideoStandard`, `DisplayMode`, `NativeWidth`, `NativeHeight`, `Bitplanes`, `ColorRegisters`, `Palette`, `PixelAspectRatio`, `Interlace`, `Overscan`, `BorderColor`, `BackgroundColor`, `LoadAddress`, `Hotspot`, `ColorCycling`, `NativeComponents`.

| Plattform | Spezifische Informationen |
|---|---|
| Amiga | OCS/ECS/AGA, Lowres/Hires/SuperHires, Indexed/HAM6/HAM8/EHB, CAMG ModeID, CMAP, CRNG/CCRT/DRNG, PCHG/SHAM/CTBL, GRAB, BMHD-Seitengröße |
| Atari | ST/STE/TT/8-Bit, Low/Medium/High, native Farbregister, ST 3 Bit/STE 4 Bit pro Kanal, DEGAS/NEOchrome-Farbanimation, virtuelle Bildfläche, ANTIC/GTIA |
| C64 | HiRes/Multicolor, VIC-II-Hintergrund- und Rahmenfarbe, Bitmap, Screen RAM, Color RAM, PRG-Ladeadresse, Zellgröße |
| ZX Spectrum | SCR, Ink, Paper, Bright, Flash, Attribute Map |

Native Grafikkomponenten und Hardwareinformationen zugänglich machen; Änderungen separat validieren.

## 9. IFF-Metadaten

| Chunk | Beschreibung | Lesen/Schreiben |
|---|---|---|
| `NAME` | Bildname | Ja |
| `AUTH` | Autor | Ja |
| `(c) ` | Copyright (vier Zeichen inklusive Leerzeichen) | Ja |
| `ANNO` | Anmerkungen | Ja |
| `TEXT` | Text, sofern für die FORM definiert | Ja |

Technische Chunks: `BMHD` (Bitmap-Header), `CAMG` (Grafikmodus), `CMAP` (Palette), `GRAB` (Hotspot), `CRNG`, `CCRT`, `DRNG` (Color Cycling), `PCHG`, `SHAM`, `CTBL` (Scanline-Paletten), `ANHD`, `DPAN` (Animation).

Geplante Varianten: ILBM, ACBM, PBM, ANIM, RGB8, RGBN, DEEP, RGFX, IMAG und Maya IFF (nach Spezifikation). Metadatenbearbeitung möglichst unabhängig vom Bilddecoder. Bei ANIM globale und Frame-Metadaten unterscheiden. Unbekannte Chunks, Reihenfolge, Verschachtelung, Größen und Padding erhalten bzw. korrekt aktualisieren. Maya IFF separat behandeln.

## 10. HDR- und Farbmanagement-Metadaten

- `ICCProfile`, `ICCProfileName`, `RenderingIntent`: Farbprofil und Rendering Intent.
- `ColorPrimaries`, `WhitePoint`, `Chromaticities`: Primärfarben und Weißpunkt.
- `TransferFunction`, `Gamma`: Linear, sRGB, PQ, HLG und Gamma.
- `HDR`, `SampleType`: HDR-Kennzeichnung, Integer/Half Float/Float.
- `Exposure`, `ColorCorrection`: Belichtung und Farbkorrektur.
- `MaxCLL`, `MaxFALL`, `MasteringDisplay`: HDR-Helligkeits- und Displayinformationen.
- `ToneMapping`: Verfahren, sofern bekannt.

Relevant für OpenEXR, Radiance HDR, AVIF, HEIC, JPEG XL, JPEG XR, PSD und BC6H.

## 11. Eingebettete Vorschaubilder

`PreviewCount`, `PreviewWidth`, `PreviewHeight`, `PreviewFormat`, `PreviewSize`, `PreviewType` (Thumbnail, Preview, Mipmap, Icon), `PreviewOrientation`, `PreviewSource`, `PreviewIndex`, `PreviewOffset` (sofern sinnvoll), `PreviewValid` (sofern geprüft).

Zusammenarbeit mit einer zukünftigen Thumbnail-API; Auswahl geeigneter Vorschauen vor der Pixeldekodierung.

## 12. Metadatenstandards

Geplante Lese- und Schreibunterstützung: EXIF, IPTC/IIM, XMP, ICC, PNG tEXt/zTXt/iTXt, JPEG COM, TIFF Tags, IFF Chunks, GIF Comment Extension, TGA Extension Area, KTX Key-Value Data, PVR Metadata Blocks, OpenEXR Attributes, Radiance Header, PSD Image Resources. Native Retro-Metadaten formatspezifisch schreiben.

## 13. Einheitliche Zuordnung zwischen Formaten

| API-Feld | IFF | EXIF | XMP | PNG Text |
|---|---|---|---|---|
| Title | NAME | – | dc:title | Title |
| Authors | AUTH | Artist | dc:creator | Author |
| Copyright | (c) | Copyright | dc:rights | Copyright |
| Description | – | ImageDescription | dc:description | Description |
| Comments | ANNO | UserComment | Formatspezifisch | Comment |
| Keywords | – | – | dc:subject | Benutzerdefiniert |
| Software | – | Software | xmp:CreatorTool | Software |
| LicenseURL | – | – | xmpRights:WebStatement | Benutzerdefiniert |

Mapping als Entwurf; genaue Semantik prüfen (insbesondere Rechte-URLs). Bei widersprüchlichen Werten normalisierten Wert sowie ursprüngliche Werte und Herkunft bereitstellen.

## 14. Metadatenbearbeitung ohne Neukompression

```mermaid
flowchart LR
    A[Originaldatei] --> B[Metadaten ändern] --> C[Neue Datei]
    A -->|Komprimierte Bilddaten unverändert kopieren| C
```

- Keine Neukompression und kein zusätzlicher Qualitätsverlust bei reinen Metadatenänderungen.
- Unbekannte und nicht bearbeitete Metadaten erhalten.
- Nur ausgewählte Felder ändern, hinzufügen oder entfernen.
- Header, Offsets, Chunk-Größen und Prüfsummen korrekt aktualisieren.
- Beschädigte Eingaben erkennen; Original bei Fehlern schützen.
- Keine stillschweigende Neukodierung als Fallback.

## 15. Metadaten beim Konvertieren

| Strategie | Verhalten |
|---|---|
| Preserve | Alle kompatiblen Metadaten übernehmen |
| None | Optionale Metadaten entfernen |
| Descriptive | Titel, Autor, Copyright usw. übernehmen |
| Technical | Kompatible technische Angaben übernehmen |
| CopyrightOnly | Nur Rechteinformationen übernehmen |
| Privacy | Definierte personenbezogene Angaben entfernen |
| Custom | Individuelle Feldauswahl |
| Strict | Fehler bei nicht übertragbaren ausgewählten Feldern |

Beispiele: IFF → PNG, JPEG → WebP, TIFF → AVIF, PSD → PNG, KTX2 → DDS (nach Implementierung des DDS-Exports). Nicht übertragbare Informationen im Ergebnisbericht aufführen. Technische Angaben an das Zielformat anpassen, nicht blind kopieren.

## 16. Datenschutzfunktionen

`RemoveGPS`, `RemoveCameraSerial`, `RemoveLensSerial`, `RemovePersonalData`, `RemoveThumbnails`, `RemoveHistory`, `RemoveComments`, `StripMetadata`, `KeepCopyright`.

Doppelt gespeicherte Informationen in EXIF, XMP, IPTC und anderen Blöcken berücksichtigen. Unbekannte Blöcke können persönliche Informationen enthalten. Keine vollständige Anonymisierung garantieren.

## 17. Abfrage der Fähigkeiten

`CanRead`, `CanWrite`, `CanAdd`, `CanRemove`, `CanRewriteLosslessly`, `SupportedStandards`, `SupportedFields`, `SupportsCustomFields`, `SupportsUnicode`, `SupportsMultipleValues`, `SupportsFrameMetadata`, `SupportsRawMetadata`, `FieldConstraints` (Längen-, Werte- und Zeichensatzbeschränkungen).

Mischmasch kann damit nicht unterstützte Eingabefelder deaktivieren.

## 18. Vorgeschlagene Go-Architektur

```mermaid
flowchart TD
    A[Mischmasch / PixelEdith / CLI / Wails / WASM] --> B[Metadata API]
    B --> C[Metadata Model und Mapping]
    C --> D[Reader]
    C --> E[Writer]
    C --> F[Capabilities und Validierung]
    D --> G[Formatspezifische Adapter]
    E --> G
    F --> G
```

Öffentliches Paket: `github.com/rabenauge/picsetgo/metadata`.

```go
type Metadata struct {
    General     GeneralMetadata
    Descriptive *DescriptiveMetadata
    Technical   *TechnicalMetadata
    Camera      *CameraMetadata
    GPS         *GPSMetadata
    Animation   *AnimationMetadata
    Document    *DocumentMetadata
    Texture     *TextureMetadata
    Retro       *RetroMetadata
    HDR         *HDRMetadata
    Color       *ColorMetadata
    Previews    []PreviewInfo
    Native      []NativeMetadata
    Extra       map[string]any
    Warnings    []string
}
```

Vorgeschlagene Aufrufe (keine endgültigen Signaturen):

```go
metadata.Read(ctx, reader, options)
metadata.ReadFile(ctx, filename, options)
metadata.Update(ctx, reader, writer, patch)
metadata.UpdateFile(ctx, filename, patch)
metadata.Remove(ctx, reader, writer, fields)
metadata.RemoveFile(ctx, filename, fields)
metadata.Capabilities(format)
metadata.Validate(format, patch)
metadata.MapToFormat(meta, targetFormat)
```

Reader/Writer für WASM, Wails und Streams. Patch muss unveränderte, neu gesetzte, leere und zu entfernende Werte unterscheiden. Unbekannte Werte nicht durch Annahmen ersetzen.

## 19. CLI-Unterstützung

Vorgeschlagene Befehle:

```sh
picsetgo -metadata picture.jpg
picsetgo -metadata-json picture.iff
picsetgo -set-title "Landscape" picture.iff
picsetgo -set-author "Bodo Hinüber" picture.iff
picsetgo -set-copyright "Copyright 2026" picture.iff
picsetgo -remove-gps picture.jpg
picsetgo -strip-metadata picture.png
picsetgo -copy-metadata source.jpg target.png
picsetgo -metadata-policy preserve -o output.png input.iff
```

Konkrete Parameter erst nach Analyse der vorhandenen CLI festlegen.

## 20. Nichtfunktionale Anforderungen

| Anforderung | Ziel |
|---|---|
| Pure Go | Keine zusätzlichen nativen Abhängigkeiten |
| Plattformunabhängig | Linux, FreeBSD, macOS, Windows |
| WASM | Browser-Unterstützung |
| Optional | Ohne sämtliche Bilddecoder nutzbar |
| Abwärtskompatibel | Bestehende APIs erhalten |
| Modular | Formatspezifische Adapter |
| Thread-safe | Parallele Verarbeitung |
| Context | Abbruch laufender Operationen |
| Streaming | io.Reader und io.Writer |
| Random Access | Effiziente seekbare Eingaben |
| Memory Limits | Begrenzter Speicherverbrauch |
| Input Validation | Fehlerhafte Eingaben sicher verarbeiten |
| Atomic File Update | Möglichst atomare Dateiänderungen |
| Unicode | Formatspezifische Zeichensätze beachten |
| JSON | Einheitliche serialisierbare Daten |
| Data Preservation | Unbekannte Metadaten erhalten |
| Error Handling | Einheitliche Fehler und Warnungen |
| Fuzzing | Beschädigte Eingaben testen |
| Roundtrip Tests | Lesen, Schreiben, erneutes Lesen |
| Payload Tests | Unveränderte komprimierte Bilddaten nachweisen |
| Interoperabilität | ExifTool und Referenzprogramme vergleichen |

## 21. Priorisierung der Dateiformate

| Format | Lesen | Schreiben | Priorität |
|---|---|---|---|
| IFF ILBM/ACBM/PBM/ANIM | Ja | Ja | P1 |
| PNG | Ja | Ja | P1 |
| JPEG | Ja | Ja | P1 |
| WebP | Ja | Ja | P1 |
| TIFF | Ja | Ja | P1 |
| PSD/PSB | Ja | Ja | P2 |
| TGA | Ja | Ja | P2 |
| GIF | Ja | Ja | P2 |
| OpenEXR | Ja | Ja | P2 |
| Radiance HDR | Ja | Ja | P2 |
| Camera RAW | Ja | Später, formatspezifisch | P2 |
| KTX1/KTX2 | Ja | Ja | P2 |
| DDS | Ja | Eingeschränkt | P2 |
| AVIF | Ja | Ja | P2 |
| HEIC/HEIF | Ja | Ja | P2 |
| JPEG XL | Ja | Ja | P2 |
| JPEG 2000 | Ja | Ja | P2 |
| JPEG XR | Ja | Ja | P3 |
| PowerVR | Ja | Formatspezifisch | P3 |
| Valve VTF | Ja | Formatspezifisch | P3 |
| Weitere Gaming-Formate | Ja | Formatspezifisch | P3 |
| Atari-Formate | Ja | Formatspezifisch | P3 |
| C64-Formate | Ja | Formatspezifisch | P3 |
| ZX Spectrum | Ja | Eingeschränkt | P3 |
| Amiga Workbench Icons | Ja | Formatspezifisch | P3 |
| Weitere IFF-Varianten | Ja | Ja | P3 |
| Sonstige Bildformate | Ja | Soweit möglich | P3 |

Geplante Unterstützung, keine Aussage zum aktuellen Implementierungsstand. Keine proprietären Erweiterungen in Formate ohne native Textmetadaten (z. B. QOI) schreiben. XMP-Sidecars sind optional für später denkbar.

## 22. Umsetzungsempfehlung

### Schritt 1 – Gemeinsame Infrastruktur

- Vorhandene Decoder und Metadatenstrukturen analysieren.
- Gemeinsames Datenmodell, Reader-, Writer- und Capability-Schnittstellen definieren.
- Normalisierte und native Metadaten unterscheiden.
- Patch-System, Validierung und Fehlerbehandlung entwickeln.
- Bestehende `Image.Meta`, `Image.Hardware` und `Image.Warnings` integrieren, nicht abschaffen.

### Schritt 2 – Erste vollständige Implementierungen

Mit IFF und PNG beginnen. Den vollständigen Ablauf vom Lesen über das Bearbeiten bis zum verlustfreien Zurückschreiben implementieren und testen. Danach JPEG mit EXIF, IPTC und XMP ergänzen.

## Langfristiges Ziel

PicSetGo als Bilddecoder, Bildencoder, Bildkonverter, Thumbnail-Bibliothek, Metadaten-Editor, technische Bildanalyse, Retro-Hardware-Grafikbibliothek und GPU-Texturbibliothek. Die Kombination klassischer Metadatenstandards mit nativen Retro- und Gaming-Metadaten kann ein besonderes Alleinstellungsmerkmal sein.

Funktionsnamen, Paketstrukturen, Feldzuordnungen und Prioritäten sind Vorschläge. Vor der Implementierung müssen sie mit dem vorhandenen Quellcode und den jeweiligen Formatspezifikationen abgeglichen werden.
