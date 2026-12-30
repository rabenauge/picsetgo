# PicSetGo – Einheitliche Metadata-API

## Ziel

Eigenständiges, optional nutzbares Subsystem zum Lesen, Bearbeiten, Hinzufügen, Entfernen und Übertragen von Metadaten moderner, professioneller, historischer und hardwarespezifischer Grafikformate. Metadatenänderungen sollen möglichst ohne Pixeldekodierung und grundsätzlich ohne stillschweigende Neukompression erfolgen.

**Umsetzungsstand vom 30.12.2026 für die geplante Version 0.6.4**

✅ Umgesetzt · 🟡 Teilweise umgesetzt · ⬜ Offen

Die Markierung einer Überschrift gilt für alle darunter aufgeführten Punkte, soweit kein Einzelstatus angegeben ist. Bei Feldern gilt sie für Formate, die diese Angabe unterstützen. Maßgeblich ist die eigenständige [Metadaten-API](metadata/doc.go). Einige Decoder liefern darüber hinaus eigene Informationen.

Die vollständige Version liest Metadaten für **62 Formatschlüssel**. Bei **22** Schlüsseln lassen sich Felder ohne Neukompression bearbeiten, bei **18** ist eine Datenschutzbereinigung möglich und bei **9** lassen sich ICC-Profile bearbeiten. Die [Adapterübersicht](docs/metadata/adapters.md) beschreibt die Einschränkungen. Den Umfang des eigenen Builds zeigt `picsetgo -metadata-capabilities all`.

Die Metadaten-API fasst mehrere Bildformate unter einem Schlüssel zusammen. So verwenden RGB8, RGBN und DEEP den Schlüssel `iff`, PHM verwendet `netpbm`. Ultra HDR JPEG verwendet `jpeg`. JPEG-LS verwendet `jpegls` und Scitex CT verwendet `sct`. Für Pixar Raster, SER, XISF, MacPaint, MPO, GXT, GNF, BCLIM, CTPK, GTX, BFLIM, XTX, TXTR und BNTX gibt es eigene, nur lesbare Adapter mit den Schlüsseln `pxr`, `ser`, `xisf`, `macpaint`, `mpo`, `gxt`, `gnf`, `bclim`, `ctpk`, `gtx`, `bflim`, `xtx`, `txtr` und `bntx`.

✅ **Retro-Grafik** – Die Phasen 1 bis 3 sind abgeschlossen. Das gemeinsame Datenmodell und der IFF-Leser liefern die Daten für `-metadata`, `-metadata-json` und die WASM-Demo. Die Checklisten in den Abschnitten 8 und 9 zeigen den Stand je Phase und IFF-Chunk.

**Noch offen** sind vor allem das Dokumentmodell (6), weitere Retro-Leser (8 und 9) und die gemeinsame Vorschau-API (11). Weitere Einzelaufgaben stehen in den Abschnitten 12, 20 und 21.

## 1. Grundfunktionen ✅

| Funktion | Beschreibung | Stand |
|---|---|---|
| Read | Metadaten auslesen | ✅ `Registry.Read` und `ReadFile` |
| Inspect | Technische Bildinformationen ermitteln | ✅ Technische Informationen über `Read` und `Metadata.Technical` |
| Get | Einzelne Felder abfragen | ✅ Zugriff über `Metadata.Fields` |
| Set | Werte setzen oder überschreiben | ✅ |
| Add | Werte hinzufügen | ✅ |
| Remove | Einzelne Felder entfernen | ✅ |
| Clear | Kategorien entfernen | ✅ `Registry.PlanClear` und `-clear-metadata`. Für die Datenschutzbereinigung gibt es `Sanitize`. |
| Copy | Metadaten zwischen Bildern kopieren | ✅ `MapToFormat` und `-copy-metadata` |
| Merge | Metadaten zusammenführen | ✅ `Registry.PlanMerge` und `-merge-metadata` mit `keep`, `replace`, `union` und `error`. |
| Convert | Zwischen Formaten übertragen | ✅ `PlanConversion` und `decoded.EncodeBytes` |
| Validate | Gültigkeit prüfen | ✅ |
| Capabilities | Lese- und Schreibfähigkeiten abfragen | ✅ |
| Raw | Originale Metadatenblöcke zugänglich machen | ✅ `Metadata.Native` |
| JSON | Maschinenlesbare Berichte sowie Export und Import normalisierter Felder | ✅ |

## 2. Allgemeine und beschreibende Metadaten ✅

| Feld | Beschreibung | Stand |
|---|---|---|
| Title | Bildname oder Titel | ✅ |
| Subtitle | Untertitel | ✅ |
| Description | Bildbeschreibung | ✅ |
| Comments | Kommentare und Anmerkungen | ✅ |
| Authors | Autoren und Künstler | ✅ |
| Creator | Ersteller | ✅ |
| Contributor | Mitwirkende | ✅ |
| Publisher | Herausgeber | ✅ |
| Copyright | Copyright-Vermerk | ✅ |
| CopyrightYear | Copyright-Jahr | ✅ |
| RightsHolder | Rechteinhaber | ✅ |
| RightsUsageTerms | Nutzungsbedingungen | ✅ |
| License | Lizenz | ✅ |
| LicenseURL | Link zur Rechteerklärung (`xmpRights:WebStatement`) | ✅ |
| Website | Website | ✅ |
| Contact | Kontaktinformationen | ✅ |
| Keywords | Schlagwörter und Tags | ✅ |
| Category | Kategorie | ✅ |
| Subject | Thema oder Motiv | ✅ |
| Rating | Bewertung | ✅ |
| Label | Benutzerdefinierte Kennzeichnung | ✅ |
| Language | Sprache | ✅ |
| Software | Erstellungssoftware | ✅ |
| SoftwareVersion | Softwareversion | ✅ |
| Organization | Organisation | ✅ |
| ProjectName | Projektname | ✅ |
| DocumentID | Dokumentkennung | ✅ |
| ImageID | Bildkennung | ✅ |
| Source | Herkunft | ✅ |
| Credit | Namensnennung | ✅ |
| CreatedAt | Erstellungsdatum | ✅ |
| ModifiedAt | Änderungsdatum | ✅ |
| DigitizedAt | Digitalisierungsdatum | ✅ |
| Custom | Benutzerdefinierte Metadaten | ✅ |

Alle aufgeführten Felder sind im gemeinsamen Modell vorhanden. Eigene Schlüssel liegen als `Custom` vor. Der eingebettete Titel ist unabhängig vom Dateinamen. Lesen und Schreiben erfolgen entsprechend den Fähigkeiten des Formats.

## 3. Technische Bildinformationen ✅

| Feld | Beschreibung | Bearbeitbar | Stand |
|---|---|---|---|
| Format, FormatVariant, FormatVersion | Format, Variante, Version | Nein | ✅ |
| MIMEType, FileSize | MIME-Typ, Dateigröße (sofern bekannt) | Nein | ✅ |
| Width, Height | Bildabmessungen | Nein | ✅ |
| BitDepth, BitsPerChannel, BitsPerPixel | Farbtiefe und Präzision | Nein | ✅ |
| ChannelCount, ColorModel | Kanäle und Farbmodell | Nein | ✅ |
| ColorSpace | Deklarierter Farbraum | Bedingt | ✅ |
| PaletteSize, HasAlpha | Palettengröße, Alphakanal | Nein | ✅ |
| AlphaMode | Art der Transparenz, etwa `straight`, `premultiplied` oder `genlock` | Bedingt | ✅ |
| Compression, Lossless | Kompression und Verlustfreiheit | Nein | ✅ |
| ByteOrder | Byte-Reihenfolge | Nein | ✅ |
| Orientation | Orientierung | Ja | ✅ |
| DPI | Druckauflösung | Ja | ✅ |
| PixelAspectRatio | Pixel-Seitenverhältnis | Ja | ✅ |
| Interlaced | Interlace-Modus | Nein | ✅ |
| Gamma | Gammawert | Bedingt | ✅ |

Die Angaben stehen in `Metadata` und `Metadata.Technical`. Die Formatvariante heißt `Variant`. Schreibzugriff hängt vom Adapter ab. Beispielsweise unterstützen PNG und TGA `Gamma`, DDS unterstützt `AlphaMode`. Eine geänderte Farbraumdeklaration ist keine Farbraumkonvertierung.

## 4. Kamera- und Fotometadaten ✅

| Bereich | Felder | Stand |
|---|---|---|
| Kamera | Hersteller, Modell, Seriennummer | ✅ |
| Objektiv | Hersteller, Modell, Seriennummer | ✅ |
| Belichtung | Belichtungszeit, Blende, ISO | ✅ |
| Brennweite | Tatsächliche und 35-mm-äquivalente Brennweite | ✅ |
| Aufnahme | Aufnahmezeitpunkt, Zeitzone | ✅ |
| Einstellungen | Weißabgleich, Belichtungsprogramm, Messmethode | ✅ |
| Blitz | Blitzmodus, Blitzauslösung | ✅ |
| Sensor | Sensorbreite, Sensorhöhe, Sensorauflösung | ✅ |
| GPS | Breitengrad, Längengrad, Höhe | ✅ |
| Standort | Land, Region, Stadt, Ortsbeschreibung | ✅ |
| RAW | RAW-Format, eingebettete Vorschauen | ✅ |
| Weitere | Belichtungskorrektur, Fokusdistanz, Aufnahme-ID | ✅ |

Fotofelder lassen sich je nach Format bearbeiten und entfernen. Die Sensormaße sind deklarierte RAW-Abmessungen in Pixeln. Die Auflösung ist das Produkt aus Breite und Höhe. Camera RAW unterstützt das Auslesen einschließlich vorhandener Vorschauen.

## 5. Animationen ✅

- [x] `FrameCount`, `Duration`, `FrameDurations`: Anzahl, Gesamtdauer und Einzeldauer.
- [x] `LoopCount`, `LoopMode`: Wiederholungen und Wiederholungsverhalten.
- [x] `CanvasWidth`, `CanvasHeight`, `FrameOffsets`: Animationsfläche und Frame-Positionen.
- [x] `DisposalMethods`, `BlendModes`, `BackgroundColor`: Wiedergabeverhalten.
- [x] `FrameNames`, `FrameMetadata`: Namen und Metadaten einzelner Frames.

Mit `metadata.Diff(vorher, nachher)` lassen sich normalisierte Felder, Bildzeiten, Wiederholungen, Auflösung und ICC-Profile vergleichen. Die CLI liest zwei Dateien mit `-metadata-diff` oder `-metadata-diff-json`. Im Browser steht `picsetgoMetadataDiff(a, b)` bereit. Der [Vergleich](docs/metadata/api.md#compare-two-files) kann persönliche Daten enthalten und lässt native Rohdaten aus.

Die Bilddauer lässt sich bei GIF, ANI, IFF ANIM, APNG und animiertem WebP ohne Neukodierung ändern. Schleifenzähler sind bei GIF, APNG und animiertem WebP bearbeitbar. Bildnamen stammen beispielsweise aus den `NAME`-Chunks von IFF ANIM.

Bei APNG, animiertem WebP und [geeigneten GIF-Animationen](docs/formats/gif.md#export-palettes-and-frame-sizes) können Folgeframes nur den geänderten Bereich enthalten. Die Framegröße und der Versatz beschreiben den gespeicherten Ausschnitt. Die Größe der Leinwand bleibt gleich.

## 6. Dokumente und mehrseitige Bilder 🟡

- ✅ [JPEG-LS](docs/formats/jpegls.md) liefert die Kommentare vor dem ersten Scan, die Bittiefe, die Kanalzahl und den NEAR-Wert in `Technical.Compression`.
- ✅ [Scitex CT](docs/formats/scitex.md) übernimmt den Bildnamen als Titel und liefert das Farbmodell, die Bildmaße und den nativen Header.
- ✅ [Pixar Raster](docs/formats/pxr.md) liefert in `Metadata.PXR` Version, Kanalmaske, Speicherverfahren, Blockgröße, Kachelmaße, Alphamodus und Versatz. Der Adapter übernimmt die Bildbezeichnung aus dem festen Header als `description` und bewahrt die 512 Originalbytes in `Native` auf. Fortsetzungsblöcke der Bezeichnung bleiben unberücksichtigt.
- ✅ [SER](docs/formats/ser.md) meldet unter `Metadata.SER` unter anderem Beobachter, Teleskop, Instrument, Farbmuster, Bittiefe und den UTC-Zeitstempel des ausgewählten Frames. Die Abstände aufeinanderfolgender Zeitstempel stehen in `Animation.FrameMetadata`.
- ✅ [XISF](docs/formats/xisf.md) liefert unter `Metadata.XISF` Bildeigenschaften, Dateieigenschaften und FITS-Schlüssel. Der Adapter liest den XML-Header ohne Dekompression der Bilder.
- ✅ Der FITS-Adapter liest auch `.fits.gz` und gekachelte Rice- und GZIP-Bilddaten. Bei unkomprimierten Bild-HDU ohne Prüfsumme lassen sich Titel, Autoren, Kommentare, Kameramodell und Belichtungszeit ohne Änderung der Bilddaten bearbeiten. Der [FITS-Export](docs/formats/fits.md#export) übernimmt mit `preserve` zusätzlich ausgewählte Beobachtungsdaten einschließlich Teleskop und Filter.
- ✅ [FITS](docs/formats/fits.md#metadata) liefert in `Metadata.FITS` die Nummer der gewählten Header/Data Unit (HDU), Achsen, Kanäle, `BITPIX`, `BSCALE`, `BZERO` und gegebenenfalls `BLANK`. `Collection.Metadata(i)` verwendet den Bildeintrag. Der direkte Adapter zählt bei der HDU-Auswahl auch leere Einheiten und Tabellen mit.
- ✅ `Keywords` enthält die Werte der gewählten HDU einschließlich wiederholter `COMMENT`- und `HISTORY`-Karten. Bei Erweiterungen steht der primäre Header separat in `PrimaryKeywords`. Der Adapter liefert die ursprünglichen Headerblöcke in `Native`. Aus `OBJECT`, `AUTHOR`, `COMMENT`, `INSTRUME` und `EXPTIME` übernimmt er Titel, Autoren, Kommentare, Kameramodell und Belichtungszeit in die gemeinsamen Felder.
- ✅ `PageCount` und `PageIndex` für DCX, MPO, TIFF, BigTIFF, JPEG XR und die Teile von OpenEXR.
- ✅ BigTIFF verwendet den Formatschlüssel `tiff`, die Variante `BigTIFF` und die Formatversion `43`. Über `Collection.Metadata(i)` und `Collection.Decode(i)` lassen sich Metadaten und Bilddaten derselben Seite lesen. Metadatenänderungen erhalten die ursprünglichen Streifen und Kacheln.
- ✅ [MPO](docs/formats/mpo.md) liest jede JPEG-Ansicht einzeln. `Metadata.MPF` enthält den Dateioffset, die Länge, den Bildtyp und die Angaben zum repräsentativen Bild und zu Abhängigkeiten. Je nach Aufnahme sind auch Bildnummer, Bezugsansicht, Konvergenzwinkel, Kameraabstand und vertikale Abweichung verfügbar. `PageIndex` beginnt bei 0. EXIF, XMP, IPTC, Kommentare und ICC-Profil stammen aus der ausgewählten Ansicht.
- ✅ [DCX](docs/formats/dcx.md) importieren und die Auflösung jeder PCX-Seite einzeln lesen, setzen oder entfernen. Die kodierten Bilddaten bleiben erhalten. Ein Bildexport nach DCX ist derzeit nicht verfügbar.
- ⬜ `PageNames` als gemeinsame Liste von Seitennamen.
- ⬜ `LayerCount`, `LayerNames` und `LayerGroups` für Ebenen und Gruppen.
- ⬜ `LayerVisibility`, `LayerOpacity` und `LayerBlendMode` für Ebeneneigenschaften.
- ✅ Allgemeine Abmessungen und Auflösungsfelder für unterstützte Formate.
- ✅ Interne Prüfung des zusammengesetzten Bildes bei PSD und PSB.
- ⬜ Gemeinsames Dokumentmodell mit `DocumentWidth`, `DocumentHeight`, `DocumentResolution`, `HasComposite` und `HasThumbnail`.

Relevant für PSD, PSB, Krita, OpenRaster, TIFF und OpenEXR. Ebenenbearbeitung von allgemeiner Metadatenbearbeitung trennen.

## 7. Gaming- und GPU-Texturen ✅

| Feld | Beschreibung | Stand |
|---|---|---|
| Type | 1D, 2D, 3D, Cubemap, Array | ✅ |
| Name | Name der ausgewählten CTPK- oder BNTX-Textur | ✅ |
| TextureFormat | Native Formatbezeichnung | ✅ |
| GPUCompression | BC1–BC7, ETC, ASTC, PVRTC usw. | ✅ |
| MipmapCount, MipmapLevels | Anzahl und Abmessungen der Mipmaps | ✅ |
| ArraySize, FaceCount, Depth | Array-Elemente, Cubemap-Seiten, Tiefe | ✅ |
| TextureCount | Anzahl enthaltener Texturen | ✅ |
| BlockWidth, BlockHeight | Kompressionsblockgröße | ✅ |
| BitsPerBlock, BitsPerPixel | Speicherpräzision | ✅ |
| SRGB, Swizzle | sRGB-Kennzeichnung, Kanalzuordnung | ✅ |
| WrapMode, FilterMode | Wiederholungs- und Filterverhalten | ✅ |
| PaletteFormat, PaletteCount | Texturpaletten | ✅ |
| Platform, VRAMPosition | Zielplattform, Grafikspeicherposition | ✅ |
| NativeFlags | Formatspezifische Flags | ✅ |
| KeyValueMetadata | Native Schlüssel-Wert-Metadaten | ✅ |

Die vollständige Version liefert für 26 Formatschlüssel [Texturmetadaten](docs/metadata/textures.md) in `Metadata.Texture`. Geometrie und Array-Eigenschaft stehen in `Type` und `IsArray`. Standardmäßig beziehen sich die Detailangaben auf die erste Textur. Die Leser melden verlässliche Headerangaben auch für Varianten, deren Pixel der Decoder nicht unterstützt.

- ✅ DDS, KTX1 und KTX2 unterstützen zusätzlich ausgewählte Änderungen.
- ✅ [PlayStation Vita GXT](docs/formats/textures/gxt.md) liefert pro Textur Pixelformat, Kanalreihenfolge, Kompression und Mip-Stufen. Bei P4 und P8 beziehen sich die Palettenangaben auf die jeweilige Gruppe mit 16 oder 256 Farben pro Palette. `NativeFlags` enthält den Palettenindex. `Collection.Metadata(i)` liest den Deskriptor der ausgewählten Textur. Der Adapter bietet nur Lesezugriff.
- ✅ [PlayStation 4 GNF](docs/formats/textures/gnf.md) liefert pro Textur Format, sRGB-Kennzeichnung, Kanalzuordnung, Anzahl der Würfelseiten und Mip-Stufen. `NativeFlags` enthält unter anderem Kachelmodus und Zeilenbreite in Pixeln. `Collection.Metadata(i)` wählt den passenden Deskriptor. Der Adapter liest Metadaten. Der [Bildexport](docs/formats/textures/gnf.md#export) erzeugt eine RGBA8- oder BC1–BC7-Textur mit optionalen Mip-Stufen. `GPUCompression` nennt die BC-Familie und `TextureFormat` unterscheidet bei BC6H vorzeichenlose und vorzeichenbehaftete Werte.
- ✅ [GTX, BFLIM, XTX und TXTR](docs/formats/textures/nintendo.md) liefern Pixelformat und Angaben zur Kompression. GTX und BFLIM melden den GX2-Kachelmodus, XTX die Blockhöhe und TXTR die eingebettete Palette. Bei GTX und XTX liest `Collection.Metadata(i)` die Angaben zur gewählten Textur. Alle vier Adapter bieten nur Lesezugriff.
- ✅ [Nintendo 3DS BCLIM und CTPK](docs/formats/textures/3ds.md) liefern Pixelformat, Kachelanordnung und ETC-Blockdaten. BCLIM meldet zusätzlich Speicherausrichtung und Orientierung. Bei CTPK liest `Collection.Metadata(i)` den Namen, die Mip-Stufen und den Zeitstempel der ausgewählten Textur. Beide Adapter bieten nur Lesezugriff.
- ✅ [Nintendo Switch BNTX](docs/formats/textures/bntx.md) liefert pro Textur Name, Format, sRGB-Kennzeichnung, Kanalzuordnung, Mip-Stufen und Angaben zu Arrays und Cubemaps. `Collection.Metadata(i)` liest die Textur des ausgewählten Eintrags. `NativeFlags` enthält unter anderem Format-ID, Speicherlayout und Ausrichtung. Der Metadatenadapter bietet nur Lesezugriff. Beim [Bildexport](docs/formats/textures/bntx.md#export-a-texture) schreibt PicSetGo eine neue RGBA8-Textur mit Name, sRGB-Kennzeichnung und optionalen Mip-Stufen.
- ✅ Basis Universal, VTF, BLP, PVR, TIM, TIM2, GIM, TPL, BTI, TEX0, GVR, XVR, ASTC und PKM sind lesbar. Mögliche Schreibfunktionen stehen gesondert in Abschnitt 21.

## 8. Retrocomputing-Metadaten 🟡

### Phase 1 – Gemeinsames Datenmodell ✅

- [x] [`Metadata.Retro`](metadata/retro.go) als optionale Gruppe in Go und JSON bereitstellen. Die Angaben sind von Patches und Metadatenübertragungen ausgenommen.
- [x] `Platform`, `Hardware`, `Chipset`, `VideoStandard`, `DisplayMode` und `ModeID` für System und Grafikmodus abbilden.
- [x] Natives Pixelraster, virtuelle Bildfläche und Attributzellen über `NativeWidth`, `NativeHeight`, `PageWidth`, `PageHeight`, `CellWidth` und `CellHeight` beschreiben.
- [x] `Bitplanes`, `Masking`, `TransparentIndex`, `Overscan`, `LoadAddress` und `Hotspot` aufnehmen. `PixelAspectRatio` und `Interlaced` bleiben in `Metadata.Technical`.
- [x] `ColorRegisters`, `Palette`, `BorderColor` und `BackgroundColor` getrennt abbilden.
- [x] `ColorCycling` mit Bereichen, Richtung, exakten Zeitintervallen und virtuellen Zellen modellieren.
- [x] `NativeComponents` mit Framezuordnung, Bytebereichen und Verweisen auf `Metadata.Native` bereitstellen.
- [x] Bestehende Hardware- und Decoderangaben über `decoded.FromImage`, `Hardware` und `DecoderFields` erhalten.

### Phase 2 – IFF-Leser ✅

- [x] [IFF-Adapter](metadata/iff/retro.go) für ILBM, ACBM, PBM, RGB8, RGBN, DEEP und ANIM an `Metadata.Retro` anbinden. Die Auswertung der einzelnen Chunks steht in Abschnitt 9.
- [x] [Parser für Farbanimationen und Scanline-Paletten](internal/iffdata) gemeinsam mit dem Bilddecoder nutzen. Die Metadaten-API benötigt keine Pixeldekodierung.
- [x] Bei ANIM die Anzeigeangaben aus dem Startbild lesen und die nativen Komponenten der Folgeframes separat zuordnen.

### Phase 3 – Integration und Prüfung ✅

- [x] Retro-Daten mit `picsetgo -metadata-json` ausgeben.
- [x] Alle 13 [IFF-Beispieldateien](testimgs/iff) auslesen und die Bytebereiche der Komponenten prüfen.
- [x] [Tests für beschädigte optionale Chunks und Fuzz-Tests](metadata/iff/retro_test.go) ergänzen.
- [x] Retro-Angaben und bis zu 64 Farbzyklen in der Textausgabe von `picsetgo -metadata` anzeigen.
- [x] Retro-Angaben in der [WASM-Demo](docs/wasm-example) anzeigen. Bis zu 256 Farbregister und 64 Farbzyklen darstellen. Einzelne Zyklen in der Palette abspielen und schrittweise prüfen.
- [x] [Browser-Tests](cmd/picsetgo-wasm/testdata/browser.html) für Tastaturnavigation, Farbzyklen, Zurücksetzen der Palette und Dateiwechsel in Chromium ausführen.
- [x] [IFF-Decoder und Metadatenleser vergleichen](formats/iff/metadata_compare_test.go). 759 IFF-Dateien und sechs zusätzliche Testfälle für Farbzyklen und zeilenweise Palettenwechsel geprüft.
- [x] Für RGB8, RGBN und DEEP [Kanalpräzision und Transparenz prüfen](formats/iff/direct_test.go) und nach Änderungen an Titel und Pixelseitenverhältnis [Bilddaten und Füllbytes vergleichen](metadata/iff/adapter_test.go).
- [x] [MacPaint mit und ohne MacBinary-Header prüfen](formats/all/macpaint_test.go), einschließlich Füllmustern und fehlerhaften PackBits-Daten.

### Plattformen und native Grafikkomponenten

| Plattform | Spezifische Informationen | Stand |
|---|---|---|
| Amiga | OCS/ECS/AGA, Lowres/Hires/SuperHires, Indexed/HAM6/HAM8/EHB, CAMG ModeID, CMAP, CRNG/CCRT/DRNG, PCHG/SHAM/CTBL, GRAB, BMHD-Seitengröße | ✅ IFF-Leser. HAM8 kennzeichnet AGA. Bei mehrdeutigem Chipsatz bleibt das Feld offen. |
| Amiga RGB8, RGBN und DEEP | Kanalpräzision, Genlock oder Alpha, Kompression, Bild- und Anzeigegröße | ✅ [IFF-Metadaten](docs/metadata/reading.md#iff-metadata) |
| Macintosh | [MacPaint](docs/formats/retro/macpaint.md), Version 0 oder 2, 576 × 720 Pixel, monochrom, PackBits, Position der Bitmap | ✅ Nur lesen. `Metadata.Native` enthält bei Version 2 die 38 Füllmuster und bei MacBinary zusätzlich den Dateikopf. |
| Atari | ST/STE/TT/8-Bit, Low/Medium/High, native Farbregister, ST 3 Bit/STE 4 Bit pro Kanal, DEGAS/NEOchrome-Farbanimation, virtuelle Bildfläche, ANTIC/GTIA | ✅ Decoderangaben und Metadatenleser für DEGAS, NEOchrome und Atari 8-Bit Graphics 0 |
| C64 | HiRes/Multicolor, VIC-II-Hintergrund- und Rahmenfarbe, Bitmap, Screen RAM, Color RAM, PRG-Ladeadresse, Zellgröße | ✅ Decoderangaben und Metadatenleser für Art Studio, Doodle und Koala |
| ZX Spectrum | SCR, Ink, Paper, Bright, Flash, Attribute Map | ✅ Decoderangaben und Metadatenleser für SCR |

- [ ] Änderungen an nativen Grafikkomponenten separat validieren und für geeignete Formate unterstützen.

## 9. IFF-Metadaten 🟡

### IFF-Leser für ILBM, ACBM, PBM, RGB8, RGBN, DEEP und ANIM ✅

Beim Lesen der Originaldatei liefert `Metadata.Format` den Schlüssel `iff` und `Metadata.Variant` den FORM-Typ, etwa `RGBN`. Der Bilddecoder meldet dafür `Image.Format = "rgbn"`. Bei PBM unterscheidet die Dateierkennung zwischen IFF-PBM (`iff`) und Portable Bitmap (`netpbm`).

| Chunk | Auswertung | Lesen | Bearbeiten |
|---|---|---|---|
| `NAME` | Bildname | ✅ | ✅ |
| `AUTH` | Autor | ✅ | ✅ |
| `(c) ` | Copyright, einschließlich Leerzeichen im Chunk-Namen | ✅ | ✅ |
| `ANNO` | Anmerkungen | ✅ | ✅ |
| `TEXT` | Originaltext in `Metadata.Native` | ✅ | ⬜ Nur bei definierter Bedeutung im FORM-Typ vorgesehen |
| `BMHD` | Abmessungen, Seitengröße, Bitplanes bei planaren Bildern, Maskierung, Transparenz und Pixelseitenverhältnis | ✅ | ✅ Pixelseitenverhältnis |
| `CAMG` | ModeID, Lowres, Hires, SuperHires, HAM6, HAM8, EHB, Interlace und erkennbare PAL-/NTSC-Kennungen | ✅ | Nur lesen |
| `CMAP` | Gespeicherte RGB-Werte und Palette als `#rrggbbaa` | ✅ | Nur lesen |
| `GRAB` | Hotspot mit vorzeichenbehafteten Koordinaten | ✅ | Nur lesen |
| `CRNG` | Farbbereich, Richtung, Aktivität und Schrittzeit | ✅ | Nur lesen |
| `CCRT` | Zeitgesteuerte Farbwechsel mit Mikrosekundenauflösung | ✅ | Nur lesen |
| `DRNG` | Virtuelle Farbbereiche mit Registerverweisen und festen Farben | ✅ | Nur lesen |
| `PCHG` | Registeränderungen pro Rasterzeile einschließlich Huffman-Kompression und Alpha | ✅ | Nur lesen |
| `SHAM` | Sliced-HAM-Paletten mit Interlace-Zuordnung | ✅ | Nur lesen |
| `CTBL` | RGB444-Paletten pro Rasterzeile | ✅ | Nur lesen |
| `ANHD` | Frame-Timing, Abmessungen und Position | ✅ | ✅ Bilddauer |
| `DPAN` | Version, deklarierte Framezahl und Flags, getrennt von der ermittelten Framezahl | ✅ | Nur lesen |
| `DGBL` | DEEP-Anzeigegröße, Kompression und Pixelseitenverhältnis | ✅ | ✅ Pixelseitenverhältnis |
| `DLOC` | Abmessungen der DEEP-Bitmap. Die Position bleibt im Original-Chunk erhalten. | ✅ | Nur lesen |
| `DPEL` | Reihenfolge, Typ und Bittiefe der Pixelelemente. `BitsPerChannel` folgt der gespeicherten Reihenfolge. | ✅ | Nur lesen |
| `TVDC`, `DCHG` | TVPaint-Kompressionstabelle und Angaben zum Bildwechsel als Originalblöcke in `Metadata.Native` | ✅ | Nur lesen |
| `BODY`, `DBOD`, `ABIT`, `DLTA` | Position und Länge der Nutzdaten in `Retro.NativeComponents`, ohne Chunk-Kopf und Füllbyte | ✅ | Nur lesen |

**RGB8 und RGBN.** Die Kanalbreiten betragen bei RGB8 `[8, 8, 8, 1]` und bei RGBN `[4, 4, 4, 1]`. Das letzte Bit markiert Genlock. Der Leser meldet `Technical.AlphaMode = "genlock"` und 25 bzw. 13 Bit pro Pixel. Ob einzelne Pixel transparent sind, lässt sich erst beim Dekodieren feststellen.

**DEEP.** Die Zusammenfassung beschreibt die erste `DBOD`-Bitmap. Ohne `DLOC` gelten die Abmessungen aus `DGBL`. Die Anzeigegröße bleibt in `Retro.PageWidth` und `Retro.PageHeight` erhalten. Pixelelement 17 kennzeichnet vormultipliziertes Alpha (`premultiplied`). Der Leser erkennt auch Huffman- und JPEG-Kompression. Der [Bilddecoder](docs/formats/retro/amiga.md#rgb8-rgbn-and-deep) unterstützt unkomprimierte Daten, Pixel-RLE und TVDC mit 8 Bit je Element. Weitere Bildköpfe bleiben in `Metadata.Native` verfügbar.

**Bearbeitung.** Titel, Autor und Copyright erlauben je einen Wert mit höchstens 255 Byte. Kommentare können mehrfach vorkommen. Für Text sind druckbare ASCII-Zeichen und Zeilenvorschübe zulässig. Bei RGB8, RGBN und DEEP entfernt der Leser abschließende Nullbytes aus den normalisierten Texten. Die ursprünglichen Bytes bleiben in `Metadata.Native` erhalten.

Das globale Feld `pixelAspectRatio` gibt Pixelbreite und -höhe als ganze Zahlen von 1 bis 255 an, etwa `10:11`. Die Änderung betrifft bei DEEP den `DGBL`-Chunk, bei ANIM den `BMHD`-Chunk des ersten Frames und bei den übrigen Varianten den `BMHD`-Chunk der Bitmap.

- [x] Globale Felder und Felder direkter ILBM-Frames bei ANIM trennen.
- [x] Bei Metadatenänderungen Bilddaten und unbekannte Chunks erhalten. Reihenfolge, Verschachtelung, Größen und Padding berücksichtigen.
- [x] Beschädigte optionale Deklarationen mit Warnungen melden und die Originalbytes erhalten.

### Weitere IFF-Varianten ⬜

- [ ] Den IFF-Adapter um RGFX und IMAG erweitern.
- [ ] Maya IFF separat behandeln.

## 10. HDR- und Farbmanagement-Metadaten ✅

- ✅ `Metadata.Color` enthält `ICCProfile`, `ICCProfileName`, `ICCColorSpace` und `RenderingIntent`, soweit im Bild hinterlegt und auswertbar.
- ✅ `ColorPrimaries`, `WhitePoint`, `Chromaticities` und CICP-Codes beschreiben die Farbkodierung.
- ✅ `Gamma` und `TransferFunction` decken unter anderem lineare Werte, sRGB, PQ und HLG ab.
- ✅ `Metadata.HDR` unterscheidet `IsHDR` und `SampleType` (Integer, Half Float, Float, gemeinsamer Exponent oder gemischt). Bei unbekanntem Dynamikumfang bleibt `IsHDR` offen.
- ✅ Radiance liefert `Exposure` und `ColorCorrection` als kumulierte Faktoren. OpenEXR kann `WhiteLuminance` liefern.
- ✅ Der [NetPBM-Leser](metadata/netpbm/adapter.go) meldet für PFM 32-Bit- und für PHM 16-Bit-Gleitkommazahlen. Er liest die Byte-Reihenfolge, den Skalierungsfaktor und die lineare Übertragungsfunktion.
- ✅ `MaxCLL`, `MaxFALL` und `MasteringDisplay` aus PNG und dem Hauptbild von AVIF, HEIC und HEIF. Helligkeitswerte sind in cd/m² angegeben.
- ✅ `ToneMapping` benennt das bekannte Verfahren. Bei `decoded.FromImage` kann es die Vorschau betreffen. `ToneMappingParameters` enthält abweichende JPEG-XL-Vorgaben.
- ✅ [Ultra HDR JPEG](docs/formats/jpeg.md#ultra-hdr) verwendet den Formatschlüssel `jpeg`, die Variante `Ultra HDR` und `HDR.IsHDR = true`. `HDR.GainMap` enthält die Position und Länge des zweiten JPEGs, seine Abmessungen und Kanalzahl sowie die Verstärkung, Gammawerte, Offsets und HDR-Anzeigekapazitäten. Verstärkung und Kapazitäten sind logarithmisch zur Basis 2 angegeben. Bei vollständigen ISO-21496-1- und XMP-Angaben haben die ISO-Werte Vorrang.

Die Gain Map lässt sich als Sammlungseintrag `gainMap` öffnen. Die XMP- und ISO-Originaldaten des Zusatzbilds stehen in `Native` mit `Source = "GainMap"`. Metadatenänderungen und Datenschutzbereinigung sind für diese Mehrbilddateien gesperrt, damit die Gain Map erhalten bleibt.

Die HDR-Angaben sind lesbar und von Textübertragungen ausgenommen. Die Auswertung berücksichtigt auch JPEG XR, PSD/PSB, TIFF und BC6H-Texturen. `-metadata` zeigt die Zusammenfassung, `-metadata-json` zusätzlich die Profildaten.

## 11. Eingebettete Vorschaubilder 🟡

- ✅ Camera RAW liefert `Metadata.Previews` mit Breite, Höhe, Format, Quelle, Orientierung sowie Größe und Offset, soweit bekannt. Anzahl und Index ergeben sich aus der Liste.
- ✅ Der RAW-Importer kann vor der vollständigen Pixeldekodierung eine passende Vorschau auswählen.
- ✅ Mipmaps in `Texture.MipmapLevels` und ANI-Iconverweise in den Animationsdaten.
- ⬜ Vorschauen weiterer Formate einheitlich in `Metadata.Previews` auflisten.
- ⬜ `PreviewType` für Thumbnail, Preview, Mipmap und Icon sowie `PreviewValid` für geprüfte Vorschauen.
- ⬜ Gemeinsame Auswahl über eine formatübergreifende Thumbnail-API.

## 12. Metadatenstandards 🟡

| Standard | Stand |
|---|---|
| EXIF, IPTC/IIM, XMP und TIFF-Tags | ✅ Ausgewählte Felder lesen und bearbeiten |
| PCX-Kopfzeilen in DCX | ✅ Seitenweise lesen und `dpi`, `xResolution` und `yResolution` bearbeiten |
| PNG tEXt/zTXt/iTXt, JPEG COM, GIF Comment Extension, TGA Extension Area | ✅ Lesen und bearbeiten |
| IFF-Chunks | ✅ ILBM, ACBM, PBM, RGB8, RGBN, DEEP und ANIM gemäß Abschnitt 9 · ⬜ RGFX, IMAG und Maya IFF |
| MacPaint und MacBinary | ✅ Dateiversion, Bitmap-Bereich, optionale Füllmuster und MacBinary-Header lesen |
| NetPBM einschließlich PFM und PHM | ✅ Kanalaufbau, Präzision und Kopfzeilenkommentare in Dateireihenfolge lesen |
| KTX Key-Value Data | ✅ Text- und Herstellerschlüssel einschließlich binärer Werte |
| OpenEXR-Attribute, Radiance-Header, PSD-Bildressourcen | ✅ Lesen und ausgewählte Einträge bearbeiten |
| ICC-Profile | ✅ Lesen, erhalten und extrahieren. Setzen, Ersetzen und Entfernen mit `CanWriteICC` für JPEG, PNG, WebP, TIFF, PSD/PSB, JPEG XR und AVIF/HEIC/HEIF-Einzelbilder. Die Bildwerte bleiben unverändert. |
| PVR-Metadatenblöcke | ✅ PVR v3 lesen · ⬜ Schreiben |
| Native Retro-Metadaten | ✅ [Retro-Metadatenleser](docs/metadata/reading.md#retro-graphics) und Decoderangaben · ⬜ Änderungen an Farbregistern und anderen nativen Grafikkomponenten |

## 13. Einheitliche Zuordnung zwischen Formaten ✅

| API-Feld | IFF | EXIF | XMP | PNG Text | Stand |
|---|---|---|---|---|---|
| Title | NAME | – | dc:title | Title | ✅ |
| Authors | AUTH | Artist | dc:creator | Author | ✅ |
| Copyright | (c) | Copyright | dc:rights | Copyright | ✅ |
| Description | – | ImageDescription | dc:description | Description | ✅ |
| Comments | ANNO | UserComment | exif:UserComment | Comment | ✅ |
| Keywords | – | – | dc:subject | `Keywords` | ✅ |
| Software | – | Software | xmp:CreatorTool | Software | ✅ |
| LicenseURL | – | – | xmpRights:WebStatement | `LicenseURL` | ✅ |

PNG speichert `LicenseURL` beim Setzen als iTXt-Schlüssel und als Rechteerklärung in XMP. JPEG bevorzugt COM, PNG unlokalisierten Text. Danach folgen XMP und EXIF. Änderungen aktualisieren die erkannten Kopien gemeinsam. EXIF und XMP erlauben jeweils einen Kommentar. Beim Ändern von `x-default` bleiben Übersetzungen erhalten. `-remove-comments` bereinigt auch die Übersetzungen.

✅ Mehrere Adapter wählen bei Konflikten einen normalisierten Wert, melden Abweichungen über `Warnings` und erhalten die ursprünglichen Blöcke in `Native`.

✅ `Metadata.SourcesFor` und `fieldSources` zeigen die dekodierten Werte je Quelle und markieren die getroffene Auswahl. `Conflicts` listet abweichende Wertelisten auf. Für einzelne Frames gibt es `FrameSources` und `FrameConflicts`. Nicht dekodierbare Blöcke bleiben in `Native` erhalten.

## 14. Metadatenbearbeitung ohne Neukompression ✅

```mermaid
flowchart LR
    A[Originaldatei] --> B[Metadaten ändern] --> C[Neue Datei]
    A -->|Komprimierte Bilddaten unverändert kopieren| C
```

Gilt für unterstützte Änderungen und Dateivarianten mit `CanRewriteLosslessly`. Dateihilfen schreiben zunächst eine temporäre Datei. Bei Stream-Fehlern muss der Aufrufer eine unvollständige Ausgabe verwerfen.

- [x] Keine Neukompression und kein zusätzlicher Qualitätsverlust bei reinen Metadatenänderungen.
- [x] Unbekannte und nicht bearbeitete Metadaten erhalten.
- [x] Nur ausgewählte Felder ändern, hinzufügen oder entfernen.
- [x] Header, Offsets, Chunk-Größen und Prüfsummen korrekt aktualisieren.
- [x] Beschädigte Eingaben erkennen und das Original bei Fehlern schützen.
- [x] Keine stillschweigende Neukodierung als Fallback.

## 15. Metadaten beim Konvertieren ✅

| Strategie | Verhalten | Stand |
|---|---|---|
| Preserve | Alle kompatiblen normalisierten Felder und das ICC-Profil übernehmen | ✅ |
| None | Keine Metadaten aus der Quelle übernehmen | ✅ |
| Descriptive | Titel, Autor, Copyright usw. übernehmen | ✅ |
| Technical | Kompatible technische Angaben und das ICC-Profil übernehmen | ✅ |
| CopyrightOnly | Nur den Copyright-Vermerk übernehmen | ✅ |
| Privacy | Nur Titel, Copyright, Pixel-Seitenverhältnis und Auflösungsangaben übernehmen | ✅ |
| Custom | Individuelle Feldauswahl | ✅ |
| Strict | Bei Verlust ausgewählter Felder abbrechen. Ohne explizite Feldauswahl auch das ICC-Profil prüfen. | ✅ |

✅ `Registry.PlanConversion` berücksichtigt das Zielformat und liefert ausgelassene Felder mit Begründung in `TransferPlan.Skipped`. `decoded.EncodeBytes` und `-metadata-policy` verwenden diese Strategien für normalisierte Felder. Native Blöcke werden nicht pauschal kopiert.

Bei `TransferPlan.CopyICC` übernimmt `decoded.EncodeBytes` das Profil nach den Feldänderungen bytegenau. Der Zieladapter prüft die Kompatibilität mit den kodierten Bilddaten. Bei einem Verlust erscheint `iccProfile` in `Skipped` und die CLI gibt eine Warnung aus. Im strikten Modus bleibt die Zieldatei unverändert.

`TransferPlan.Warnings` meldet Änderungen an Frame-Anzahl, Anzeigedauer und Wiederholungen sowie den Wechsel zum Standbild. `preserve` und `strict` ohne Feldauswahl melden auch eine geringere Zahl eingebetteter Vorschaubilder. Diese Hinweise führen auch bei `strict` zu keinem Abbruch. `SkippedField.Path()` unterscheidet globale Felder wie `title` von Frame-Feldern wie `frame[1].title`. Die Zählung beginnt bei null.

Bei `privacy` bleibt die genaue Auflösung erhalten, wenn die gerundeten Werte beider Achsen zur PNG-Pixeldichte passen und das Ziel DPI unterstützt.

Beispiele sind IFF → PNG, JPEG → WebP, TIFF → AVIF und PSD → PNG.

KTX2 → DDS ist mit `picsetgo -dds-compression bc7 -o material.dds material.ktx2` möglich. Der [DDS-Bildexport](docs/formats/textures/dds.md#export) schreibt eine 2D-Textur als RGBA8 oder BC1–BC7 mit optionalen Mip-Stufen. Der DX10-Header enthält das DXGI-Format und den Alpha-Modus. Für Änderungen an bestehenden Dateien kann der [DDS-Metadateneditor](docs/metadata/textures.md#dds) die unterstützten Deklarationen ohne neue Bildkodierung anpassen.

## 16. Datenschutzfunktionen ✅

| API | CLI | Stand |
|---|---|---|
| `RemoveGPS` | `-remove-gps` | ✅ |
| `RemoveCameraSerial` | `-remove-camera-serial` | ✅ |
| `RemoveLensSerial` | `-remove-lens-serial` | ✅ |
| `RemovePersonalData` | `-remove-personal-data` | ✅ |
| `RemoveThumbnails` | `-remove-thumbnails` | ✅ |
| `RemoveHistory` | `-remove-history` | ✅ |
| `RemoveComments` | `-remove-comments` | ✅ |
| `StripMetadata` | `-strip-metadata` | ✅ |
| `KeepCopyright` | `-keep-copyright` | ✅ Mit `RemovePersonalData` oder `StripMetadata` kombinierbar |

`Sanitize` und `SanitizeFile` berücksichtigen erkannte Mehrfachspeicherungen unter anderem in EXIF, XMP und IPTC. 18 Formatschlüssel unterstützen die Bereinigung. `CanSanitize` zeigt die Verfügbarkeit an. Unbekannte Blöcke können persönliche Informationen enthalten. Eine vollständige Anonymisierung ist nicht garantiert.

## 17. Abfrage der Fähigkeiten ✅

`LookupField` und `FieldDefinitions` liefern den gemeinsamen Feldkatalog mit Kategorien, Datentypen, Mehrfachwerten, Datenschutzbezug und Regeln für Sammeländerungen. Die Fähigkeiten des jeweiligen Adapters schränken die möglichen Operationen ein.

`CanRead`, `CanSanitize`, `CanWrite`, `CanAdd`, `CanRemove`, `CanRewriteLosslessly`, `SupportedStandards`, `SupportedFields`, `SupportsCustomFields`, `SupportsUnicode`, `SupportsMultipleValues`, `SupportsFrameMetadata`, `SupportsRawMetadata`, `FieldConstraints` (Längen-, Werte- und Zeichensatzbeschränkungen).

`Registry.Capabilities` und `-metadata-capabilities` liefern die Angaben je Adapter. `Registry.Formats` listet die registrierten Schlüssel. Mischmasch kann damit nicht unterstützte Eingabefelder deaktivieren.

## 18. Vorgeschlagene Go-Architektur 🟡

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

✅ Das öffentliche Paket `github.com/rabenauge/picsetgo/metadata` stellt Datenmodell, Reader, Writer, Registry, Validierung und Patches bereit. `all.NewRegistry()` aus `metadata/all` registriert die verfügbaren Adapter. `metadata/decoded` verbindet die API mit bestehenden Bildern.

- [x] Allgemeine Felder direkt in [`Metadata`](metadata/model.go) sowie `NativeBlock`, `DecoderFields` und `Hardware` bereitstellen.
- [x] Die Gruppen `Color`, `HDR` und `Retro` bereitstellen.
- [ ] Die Gruppe `Document` ergänzen (Abschnitt 6).

Der folgende Entwurf zeigt das Zielmodell.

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

✅ Die Aufrufe sind als Methoden der Registry verfügbar. `Remove` ist bei Streams eine Patch-Operation.

```go
r, err := all.NewRegistry()
if err != nil {
    return err
}
m, err := r.ReadFile(ctx, "", filename)
if err != nil {
    return err
}
plan, err := r.MapToFormat(m.Fields, "png", metadata.TransferOptions{})
if err != nil {
    return err
}
return r.Validate("png", plan.Patch)
```

| Aufgabe | Vorhandene Methoden |
|---|---|
| Lesen | `Read`, `ReadFile` |
| Ändern | `Update`, `UpdateFile`, `RewriteFile` |
| Entfernen | `Update` mit `metadata.Remove`, `RemoveFile` |
| Bereinigen | `Sanitize`, `SanitizeFile` |
| Prüfen und übertragen | `Capabilities`, `Validate`, `MapToFormat`, `PlanConversion` |

✅ Ein Patch unterscheidet ausgelassene, neu gesetzte, leere und zu entfernende Werte. Reader und Writer arbeiten mit Go-Streams. Das Architekturdiagramm zeigt mögliche Anwendungen. Der Build für WebAssembly allein belegt keine vollständige Einbindung in jede Anwendung.

## 19. CLI-Unterstützung ✅

**Bei Einzeldateien ersetzen Änderungen ohne `-o` die Eingabe.** Beim Schreiben im Stapel ist ein separates Ausgabeverzeichnis außerhalb des Eingabebaums Pflicht. Vorhandene Ergebnisse bleiben erhalten. Mit `-metadata-batch -metadata-json` liefert die CLI pro Datei eine JSON-Zeile mit Pfad und Metadaten oder einer Fehlermeldung.

`metadata.ExportJSON` und `metadata.ImportJSON` sichern und übertragen normalisierte Felder. Im Browser heißen die Funktionen `picsetgoExportMetadataJSON` und `picsetgoImportMetadataJSON`. Fehlende Felder bleiben beim Import unverändert. Die [JSON-Dateien](docs/metadata/sidecars.md) können personenbezogene Daten enthalten. Native Blöcke, ICC-Profile und Wiedergabesteuerung bleiben außen vor.

```sh
picsetgo -metadata-batch -recursive -metadata-glob '*.png' -export-metadata-json -o backup bilder
picsetgo -metadata-batch -recursive -metadata-glob '*.png' -import-metadata-json backup -o kopien bilder
```

```sh
picsetgo -metadata picture.jpg
picsetgo -metadata-json picture.iff
picsetgo -metadata-capabilities iff
picsetgo -metadata-json drawing.mac
picsetgo -metadata scene.phm
picsetgo -set-title "Landscape" -o titled.rgb8 picture.rgb8
picsetgo -set-metadata pixelAspectRatio=10:11 -o edited.deep picture.deep
picsetgo -set-author "Bodo Hinüber" picture.png
picsetgo -set-copyright "Copyright 2026" picture.iff
picsetgo -remove-gps picture.jpg
picsetgo -strip-metadata picture.png
picsetgo -copy-metadata source.jpg target.png
picsetgo -metadata-policy preserve -o output.png input.iff
```

Die [CLI-Dokumentation](docs/metadata/editing.md#inspect-and-edit-metadata) beschreibt die Parameter. [Beispiele für IFF](docs/metadata/editing.md#edit-iff-metadata) zeigen, wie sich mehrere Felder in einer Kopie ändern lassen. Die Datenschutzoptionen stehen in Abschnitt 16.

## 20. Nichtfunktionale Anforderungen 🟡

| Anforderung | Ziel | Stand |
|---|---|---|
| Pure Go | Keine zusätzlichen nativen Abhängigkeiten | ✅ |
| Plattformunabhängig | Linux, FreeBSD, macOS, Windows | ✅ Builds für alle vier Ziele geprüft. Tests lokal unter Linux. |
| WASM | Browser-Unterstützung | ✅ `js/wasm`-Build der Metadatenpakete und Retro-Anzeige in Chromium geprüft. |
| Optional | Ohne sämtliche Bilddecoder nutzbar | ✅ |
| Abwärtskompatibel | Bestehende APIs erhalten | ✅ Bestehende Bild- und Hardwarefelder bleiben verfügbar. |
| Modular | Formatspezifische Adapter | ✅ |
| Thread-safe | Parallele Verarbeitung | ✅ Registry mit parallelen Aufrufen auf unabhängigen Streams |
| Context | Abbruch laufender Operationen | ✅ |
| Streaming | io.Reader und io.Writer | ✅ Stream-Schnittstellen. Einzelne Adapter puffern begrenzte Eingaben. |
| Random Access | Effiziente seekbare Eingaben | ✅ Je nach Adapter für Header und entfernte Tabellen |
| Memory Limits | Begrenzter Speicherverbrauch | ✅ |
| Input Validation | Fehlerhafte Eingaben sicher verarbeiten | ✅ |
| Atomic File Update | Möglichst atomare Dateiänderungen | ✅ Temporäre Datei und `os.Rename` im Zielverzeichnis |
| Unicode | Formatspezifische Zeichensätze beachten | ✅ |
| JSON | Einheitliche serialisierbare Daten | ✅ |
| Data Preservation | Unbekannte Metadaten erhalten | ✅ |
| Error Handling | Einheitliche Fehler und Warnungen | ✅ |
| Fuzzing | Beschädigte Eingaben testen | ✅ Fuzz-Tests für mehrere Adapter vorhanden |
| Roundtrip Tests | Lesen, Schreiben, erneutes Lesen | ✅ |
| Payload Tests | Unveränderte komprimierte Bilddaten nachweisen | ✅ |
| Decodervergleich | Angaben des IFF-Lesers mit dem Bilddecoder abgleichen | ✅ [759 IFF-Dateien und sechs gezielte Testfälle](docs/testing.md#iff-retro-metadata) |
| Interoperabilität | ExifTool und Referenzprogramme vergleichen | ✅ [RAW-Referenztests](docs/testing.md#camera-raw-preview-import) · ⬜ Systematische Vergleiche weiterer Formate |

## 21. Priorisierung der Dateiformate 🟡

Die Spalten bewerten die Metadatenadapter. Ein Haken bei „Schreiben“ bedeutet, dass mindestens ein Feld ohne Neukompression geändert werden kann. Die Prioritäten stammen aus dem ursprünglichen Plan.

| Format | Lesen | Schreiben | Priorität |
|---|---|---|---|
| IFF ILBM/ACBM/PBM/RGB8/RGBN/DEEP/ANIM | ✅ | ✅ Text und Pixelseitenverhältnis, bei ANIM auch Bilddauer | P1 |
| [MacPaint](docs/formats/retro/macpaint.md) einschließlich MacBinary | ✅ | Nur lesen | – |
| [NetPBM](docs/formats/netpbm.md) einschließlich PFM und PHM | ✅ | Nur lesen | – |
| PNG einschließlich APNG | ✅ | ✅ | P1 |
| JPEG einschließlich Ultra HDR | ✅ | ✅ Einzelbilder · ⬜ Ultra HDR | P1 |
| WebP einschließlich Animationen | ✅ | ✅ | P1 |
| TIFF und BigTIFF | ✅ | ✅ | P1 |
| MPO | ✅ pro Ansicht | ⬜ | – |
| DCX | ✅ | ✅ Auflösung pro Seite | – |
| PSD/PSB | ✅ | ✅ | P2 |
| TGA | ✅ | ✅ | P2 |
| GIF | ✅ | ✅ | P2 |
| ANI | ✅ | ✅ Bilddauer | – |
| JPEG-LS | ✅ | Nur lesen | – |
| Scitex CT | ✅ | Nur lesen | – |
| Pixar Raster (PXR) | ✅ | Nur lesen | – |
| FITS | ✅ pro Bild-HDU | ✅ ausgewählte Felder in unkomprimierten Headern ohne Prüfsumme | – |
| XISF | ✅ pro Bild | Nur lesen | – |
| SER | ✅ pro Frame | Nur lesen | – |
| OpenEXR | ✅ | ✅ | P2 |
| Radiance HDR | ✅ | ✅ | P2 |
| Camera RAW | ✅ | ⬜ Für später vorgesehen | P2 |
| KTX1/KTX2 | ✅ | ✅ | P2 |
| DDS | ✅ | ✅ Alpha-Modus und sRGB je nach Header | P2 |
| AVIF | ✅ | ✅ | P2 |
| HEIC/HEIF | ✅ | ✅ | P2 |
| JPEG XL | ✅ | ✅ | P2 |
| JPEG 2000 | ✅ | ✅ JP2 · ⬜ roher J2K-Codestream | P2 |
| JPEG XR | ✅ | ✅ | P3 |
| PowerVR | ✅ | ⬜ | P3 |
| Valve VTF | ✅ | ⬜ | P3 |
| Weitere Gaming-Formate | ✅ | ⬜ | P3 |
| Atari DEGAS, NEOchrome und 8-Bit Graphics 0 | ✅ | ⬜ | P3 |
| C64 Art Studio, Doodle und Koala | ✅ | ⬜ | P3 |
| ZX Spectrum SCR | ✅ | ⬜ | P3 |
| Amiga Workbench Icons | ⬜ | ⬜ | P3 |
| RGFX, IMAG und Maya IFF | ⬜ | ⬜ | P3 |
| Sonstige Bildformate | ⬜ Je nach Format | ⬜ Je nach Format | P3 |

APNG verwendet den Schlüssel `png`, animiertes WebP den Schlüssel `webp`. Der APNG-Encoder hat den eigenen Ausgabeschlüssel `apng`. ANI, DCX und MPO sind zusätzlich zum ursprünglichen Plan umgesetzt. „Weitere Gaming-Formate“ umfasst die übrigen vierzehn nur lesbaren Texturformate aus Abschnitt 7.

Bei Amiga Workbench Icons bezieht sich „offen“ auf die eigenständige Metadaten-API. Bereits vorhandene Bilddecoder bleiben davon unberührt. Schreibunterstützung ist nur bei geeigneten nativen Strukturen vorgesehen. Formate ohne eigene Textmetadaten wie QOI sollen keine proprietären Erweiterungen erhalten. XMP-Sidecars sind eine spätere Option.

## 22. Umsetzungsempfehlung ✅

### Schritt 1 – Gemeinsame Infrastruktur

- [x] Vorhandene Decoder und Metadatenstrukturen analysieren.
- [x] Gemeinsames Datenmodell, Reader-, Writer- und Capability-Schnittstellen definieren.
- [x] Normalisierte und native Metadaten unterscheiden.
- [x] Patch-System, Validierung und Fehlerbehandlung entwickeln.
- [x] Bestehende `Image.Meta`, `Image.Hardware` und `Image.Warnings` integrieren, nicht abschaffen.

### Schritt 2 – Erste vollständige Implementierungen

- [x] IFF und PNG vom Lesen bis zum verlustfreien Zurückschreiben implementieren und testen.
- [x] JPEG mit EXIF, IPTC/IIM und XMP ergänzen und testen.
