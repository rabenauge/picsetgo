# PicSetGo in the browser

[PicSetGo](../README.md) · [Documentation](README.md)

[Try the converter](https://rabenauge.github.io/picsetgo/) or embed it in your own site. The supplied converter reads local files and processes them in the browser. The server delivers the application files. Images and profiles stay on the device.

| Goal | Start here |
| --- | --- |
| Add file selection, previews and downloads to a page | [Web component](#web-component) |
| Use your own controls and keep the page responsive | [Web Worker](#web-worker) |
| Call Go functions directly or build your own worker | [JavaScript API](#javascript-api) |
| Select a page or change its resolution | [Image collections](#image-collections) · [DCX example](#edit-a-dcx-page) |
| Choose quality, compression or bit depth | [Export settings](#export-settings) |
| Inspect source properties or edit a profile | [Metadata](#metadata) · [ICC profiles](#icc-profiles) |
| Reduce the download or run the demo locally | [Build and serve](#build-and-serve) |

## Web component

Copy the following five files from the [static bundle](wasm-example/) into a directory named `picsetgo/` beside your HTML file. Keep the files from the same build together. The checked-in bundle is ready to use without installing Go.

| File | Purpose |
| --- | --- |
| `picsetgo-converter.js` | ES module that registers `<picsetgo-converter>` |
| `picsetgo-converter.css` | Styles loaded inside the component's shadow root |
| `picsetgo-worker.js` | Classic worker that hosts one converter instance |
| `wasm_exec.js` | JavaScript runtime matching the Go compiler used for the binary |
| `picsetgo.wasm` | Compiled codecs and JavaScript bridge |

Save this page as `index.html`. All three HTML examples in this guide use the same directory layout.

```html
<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Convert a local image</title>
<script type="module" src="./picsetgo/picsetgo-converter.js"></script>
<h1>Convert a local image</h1>
<picsetgo-converter></picsetgo-converter>
</html>
```

Serve the page and assets from the same origin over HTTPS or local HTTP. Opening the page via `file://` can block modules, workers and fetches. Serve JavaScript as `text/javascript`, CSS as `text/css` and WebAssembly as `application/wasm`. The supplied worker uses streaming instantiation when available and falls back to a buffered load for other MIME types such as `application/octet-stream`.

Select an image, choose **Save as** and a [metadata policy](#metadata-transfer), then click **Review export**. Check the warnings and comparison before choosing **Download**. Changing a setting discards the prepared download and keeps the open source. For indexed textures, select both files together. Supported pairs include Wii TEX0 with PLT0, Sega GVR with GVP and Dreamcast PVR with PVP.

For [EPS files](formats/eps.md#reading-a-preview), the component displays **TIFF preview** or **EPSI preview** beside the image dimensions. Every download uses the embedded raster at that resolution. The browser never executes PostScript. If the file has no supported preview, save a copy with a TIFF or EPSI preview in your graphics application.

The component resolves its assets relative to the module URL. Each connected element starts its own worker. Removing it terminates that worker and releases its preview and download URLs. The component owns its controls. For custom controls, use the worker protocol below.

## Web Worker

You only need `picsetgo-worker.js`, `wasm_exec.js` and `picsetgo.wasm` for this approach. Create a classic worker and wait for `ready`. The Go functions live in the worker's global scope. Loading the component does not install them on `window`.

### Example – export a PNG

This page lets the user choose a local image and download a PNG using fast compression. It handles one job at a time. For animated input it exports the primary image. To keep playback, use `format: "auto"` and omit `setting`. This selects APNG for APNG and animated WebP, GIF for other multi-frame images and PNG for stills.

```html
<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>PNG export</title>
<label>Source image <input type="file" disabled></label>
<p role="status">Loading converter…</p>
<a hidden>Download PNG</a>
<script type="module">
const input = document.querySelector("input");
const status = document.querySelector("p");
const link = document.querySelector("a");
const worker = new Worker("./picsetgo/picsetgo-worker.js");
let limit, url;
let id = 0;

function finish(message) {
    worker.postMessage({ type: "close" });
    status.textContent = message;
    input.value = "";
    input.disabled = false;
}

function stop(message) {
    worker.terminate();
    input.disabled = true;
    status.textContent = message;
}

worker.onerror = event => stop(event.message || "Worker failed to load.");
worker.onmessageerror = () => stop("Could not read the worker response.");
worker.onmessage = ({ data }) => {
    if (data.type === "fatal") return stop(data.error);
    if (data.type === "ready") {
        limit = data.maxInputBytes;
        input.disabled = false;
        status.textContent = "Choose an image.";
        return;
    }
    if (data.id !== id) return;
    if (data.type === "error") return finish(data.error);
    const result = data.result;
    if (data.type === "open") {
        if (result.previewError) return finish(result.previewError);
        worker.postMessage({ type: "export", id, format: "png", setting: -2 });
    } else if (data.type === "export") {
        url = URL.createObjectURL(new Blob([result.bytes], { type: result.mimeType }));
        link.href = url;
        link.download = "converted" + result.extension;
        link.hidden = false;
        finish(result.format.toUpperCase() + " ready.");
    }
};

input.onchange = async () => {
    const file = input.files[0];
    if (!file) return;
    input.disabled = true;
    link.hidden = true;
    if (url) URL.revokeObjectURL(url);
    if (!file.size || file.size > limit) return finish("Invalid file size.");
    status.textContent = "Converting…";
    try {
        const buffer = await file.arrayBuffer();
        worker.postMessage({ type: "open", id: ++id, buffer }, [buffer]);
    } catch (error) {
        finish(error.message);
    }
};
</script>
</html>
```

### Message reference

The [worker script](wasm-example/picsetgo-worker.js) sends `{ type: "ready", formats, maxInputBytes, maxICCBytes }` once at startup. Use `formats` to build a menu of the installed encoders. Give each job an `id` so that your page can ignore stale replies.

| Request sent with `worker.postMessage` | Successful response |
| --- | --- |
| `{ type: "capabilities", id }` with optional `format` | `{ type: "capabilities", id, result }` with the full list or one format entry |
| `{ type: "open", id, buffer }` with optional `palette` | `{ type: "open", id, result }` with source metadata and a preview or `previewError` |
| `{ type: "collection", id, buffer }` | Opens and lists entries without rendering. Omit `buffer` to list the current collection. |
| `{ type: "entry", id, index }` | Selects the entry and returns a PNG preview and source details. |
| `{ type: "exportMetadataJSON", id, buffer }` | Returns a sidecar string in `result.json`. |
| `{ type: "importMetadataJSON", id, buffer, json }` | Applies a sidecar string to an encoded image and returns a binary result. |
| `{ type: "exportMetadataXMP", id, buffer }` | Returns sidecar text in `result.xmp`. |
| `{ type: "importMetadataXMP", id, buffer, xmp, mode }` | Imports text with the selected conflict mode, defaulting to `error`. |
| `{ type: "findPreview", id, kind, width, height }` | Finds a stored image in the current collection and returns `result.entry`. |
| `{ type: "nativeMetadata", id, buffer, patch }` | Applies a native JSON object or array. Omit the patch to list PowerVR blocks. |
| `{ type: "metadataDiff", id, buffer, other }` | Compares two encoded ArrayBuffers and returns the rows in `result`. The open source stays unchanged. |
| `{ type: "entryMetadata", id, index }` | Returns the descriptor and normalized metadata without changing the selection. |
| `{ type: "updateEntryMetadata", id, index, patch }` | Takes an array of metadata changes and returns an edited copy in the source format. |
| `{ type: "exportAll", id, format }` | Returns one ZIP containing the entries in the requested format. |
| `{ type: "export", id, format }` with optional [encoder setting](#export-settings) in `setting` and `transfer` object | `{ type: "export", id, result }` with encoded bytes and, when requested, the transfer report and output inspection |
| `{ type: "icc", id, action }` with `buffer` for `"set"` | `{ type: "icc", id, action, result }` with a profile or source-format copy |
| `{ type: "close" }` | No reply. Releases the current source and keeps the worker running. |

Send `ArrayBuffer` values for `buffer`, `other` and `palette`. Send sidecar `json` as a string. Include them in the transfer list to avoid a copy. Transferring a buffer detaches it from the sender. The reply contains `result.bytes` as a `Uint8Array` when binary output is available.

A request failure returns `{ type: "error", id, error }`. You can try another operation. A startup or runtime failure sends `{ type: "fatal", error }` and closes the worker. Handle `worker.onerror` as well, since loading the worker script itself can fail. The supplied protocol has no `convert` or `getMeta` message. Use `open` and read `result.metadata`.

## JavaScript API

The [Go bridge](../cmd/picsetgo-wasm/main.go) registers synchronous functions in the JavaScript context that starts Go. Direct calls can block the main thread. Use the supplied worker for interactive applications or load the bridge in your own dedicated worker.

Pass nonempty `Uint8Array` or `Uint8ClampedArray` values containing encoded file bytes. Convert a file with `new Uint8Array(await file.arrayBuffer())`. Optional `palette` arguments take encoded companion files. A [transfer object](#metadata-transfer) can follow the encoder setting or palette, or take its place.

| Call | Return value and effect |
| --- | --- |
| `picsetgoExportMetadataXMP(bytes)` | Returns `{format, xmp}` with normalized global XMP properties. |
| `picsetgoImportMetadataXMP(bytes, xmp, mode?)` | Returns edited bytes. The browser supplies the sidecar text. Check `warnings` for ignored properties. Modes are `error` (default), `keep`, `replace` and `union`. |
| `picsetgoExportMetadataJSON(bytes)` | Returns `{format, json}` with normalized global and frame fields. |
| `picsetgoImportMetadataJSON(bytes, json)` | Returns a rewritten copy in the original format. |
| `picsetgoMetadataDiff(before, after)` | Compares two encoded byte arrays without decoding pixels or changing the open source. |
| `picsetgoOpen(bytes, palette?, options?)` | Replaces the current source, even if opening fails. Returns a binary preview plus `metadata`, or `{ metadata, previewError }` if only inspection succeeds. |
| `picsetgoExport(format, setting?, transfer?)` | Returns binary output from the current decoded image. Can be repeated with different options. Requires a successful preview. |
| `picsetgoClose()` | Drops the current source and returns `null`. Independent results already copied to JavaScript remain usable. |
| `picsetgoConvert(bytes, format, palette?, transfer?)` | Converts once with default encoder settings. Returns binary output plus source `metadata`. Leaves the open source unchanged. |
| `picsetgoExportFormats()` | Returns an array of encoder descriptors for this build. No open source required. |
| `picsetgoFormatCapabilities(format?)` | Returns [one format or the full list](#format-capabilities) for this build without opening or changing an image. |
| `picsetgoICC(action, profile?)` | Returns binary output from the open source. See [ICC profiles](#icc-profiles). |
| `picsetgoToImage(bytes)` | Legacy preview helper. Returns a PNG or GIF data URL, or an error string. |
| `picsetgoGetMeta(bytes)` | Returns the source summary as a JSON string, or a plain error string. It attempts to decode the image and can fall back to container metadata. |

**Binary output** has `bytes` (a `Uint8Array`), `format` (the output key), `extension` (including the leading dot) and `mimeType`. Use the returned MIME type for a `Blob`. A successful export can still be in a format the browser cannot display.

**Error handling** for the object and array APIs starts with checking `result.error`. Check `previewError` separately after opening. Both legacy helpers return strings, so validate the `data:image/` prefix or catch a failed `JSON.parse`. With a companion palette, their legacy signatures are `picsetgoToImage(bytes, undefined, palette)` and `picsetgoGetMeta(bytes, undefined, palette)`. The second slot is ignored. The data URL helper uses GIF whenever decoded frames are present, including a single-frame GIF.

### Image collections

The converter shows **Image entry** for multi-entry files. Choose a page,
frame, icon, layer, preview, gain map, texture or mip level to preview it and export it
with **Save as**. **Default view** reopens the original, including animation
playback where supported. **Save all as PNGs in ZIP** uses default PNG settings
and omits optional source metadata.

[TIFF and BigTIFF](formats/tiff.md) share the format key `tiff`.
For a selected BigTIFF page, `picsetgoSelectEntry(i).metadata.meta.variant`
is `BigTIFF`. Use `picsetgoEntryMetadata(i).metadata` to read `pageIndex`,
`pageCount` and `fields` without rendering the page. The 64 MiB input
limit applies to the whole file.

Use `picsetgoOpen(bytes)` to preview a [3DS BCLIM image](formats/textures/3ds.md) or a [Wii U BFLIM image](formats/textures/nintendo.md).
For [GTX, XTX and TXTR](formats/textures/nintendo.md), CTPK or [PlayStation Vita GXT](formats/textures/gxt.md), find a texture by `sourceIndex` and `level` in
`picsetgoCollection(bytes).entries`. Pass its `index` to
`picsetgoSelectEntry` for preview or `picsetgoEntryMetadata` for read-only
texture information.

The full build imports [JPEG-LS](formats/jpegls.md) as `jpegls` and
[Scitex CT](formats/scitex.md) as `sct`. Normalized metadata includes
JPEG-LS comments in `fields.comments` and Scitex names in `fields.title`
when present. Both formats support preview and conversion.

| Direct call | Effect |
| --- | --- |
| `picsetgoCollection(bytes)` | Opens a collection and returns `{ entries }` without rendering. Omit the argument to list the current collection. |
| `picsetgoEntryMetadata(i)` | Reads the descriptor, normalized metadata and any frame details. [Pixar Raster](formats/pxr.md) exposes the original header fields in `metadata.pxr`. Inspect `metadata.ser` for [recording timestamps](formats/ser.md) or `metadata.xisf` for [image properties](formats/xisf.md). For [FITS](formats/fits.md), `metadata.fits` includes the HDU number, sample scaling and header keywords. For [GTX and XTX](formats/textures/nintendo.md), [GXT](formats/textures/gxt.md), [CTPK](formats/textures/3ds.md), [BNTX](formats/textures/bntx.md) and [GNF](formats/textures/gnf.md), `metadata.texture` describes the selected texture. |
| `picsetgoFindPreview(type, width, height)` | Finds a stored image in the current collection. Pass the returned `entry.index` to `picsetgoSelectEntry`. Use an empty type for any role. Metadata includes `document` and `previews` where available. |
| `picsetgoSelectEntry(i, options?)` | Returns a PNG preview with `entry` and `metadata`. Future `picsetgoExport` calls use this raster. |
| `picsetgoUpdateEntryMetadata(i, patchJSON)` | Applies a JSON string containing a nonempty array of changes up to 1 MiB. Returns a complete edited copy. |
| `picsetgoExportAll(format)` | Returns a numbered ZIP using the encoder defaults without optional source metadata. |

```js
const result = picsetgoCollection(bytes);
if (result.error) throw new Error(result.error);
try {
    const page = result.entries.find(item => item.kind === "page");
    if (page) {
        const preview = picsetgoSelectEntry(page.index);
        if (preview.error) throw new Error(preview.error);
        const output = picsetgoExport("png");
        if (output.error) throw new Error(output.error);
        console.log(output.bytes.length);
    }
} finally {
    picsetgoClose();
}
```

Indices start at zero. `picsetgoOpen` also returns `entries` when indexing
succeeds. The original source stays available after an edit or a failed
selection. Entry selection disables container-wide ICC edits. ZIP archives
and edited collection copies have a 64 MiB browser output limit.
For GIF timing, a patch such as
`[{"op":"set","field":"frameDuration","values":["120"]}]` sets the selected
step to 120 milliseconds. Unsupported edits fail without changing other entries.

For [Ultra HDR JPEG](formats/jpeg.md#ultra-hdr), `picsetgoOpen(bytes)` returns
gain map parameters in `metadata.hdr.gainMap` when available. Look for an
entry with `kind === "gainMap"` and pass its index to `picsetgoSelectEntry`
to open the auxiliary JPEG. Embedded thumbnails can precede the gain map.

[MPO](formats/mpo.md) exposes one page per JPEG view. After opening the
collection, `picsetgoEntryMetadata(1).metadata.mpf` describes the second
view. Use `picsetgoSelectEntry(1, {autoOrient: true})` to display it with
its own EXIF orientation. Use `picsetgoUpdateEntryMetadata` to edit the
chosen view while preserving the other JPEGs.

For PowerVR v3 use `picsetgoNativeMetadata(bytes).blocks` to inspect the
records and `picsetgoNativeMetadata(bytes, JSON.stringify(changes))` to
apply [native changes](metadata/textures.md) to a copy.

### Edit a DCX page

The [DCX reader](formats/dcx.md) opens the first PCX page by default.
The converter labels the second page **Page 2**. Its API index is `1`.
This example runs in the JavaScript context hosting Go. Pass a `Uint8Array`
containing the document. The returned `Blob` contains all pages with the
second page's resolution set to 300 × 150 dpi.

```js
function editSecondPage(bytes) {
    const doc = picsetgoCollection(bytes);
    if (doc.error) throw new Error(doc.error);
    try {
        const page = picsetgoEntryMetadata(1);
        if (page.error) throw new Error(page.error);
        if (page.entry.format !== "dcx") throw new Error("Expected a DCX document");
        const { pageIndex, pageCount, dpi } = page.metadata;
        console.log(pageIndex, pageCount, dpi);
        const patch = [{ op: "set", field: "dpi", values: ["300:150"] }];
        const copy = picsetgoUpdateEntryMetadata(1, JSON.stringify(patch));
        if (copy.error) throw new Error(copy.error);
        return new Blob([copy.bytes], { type: copy.mimeType });
    } finally {
        picsetgoClose();
    }
}
```

Use `[{ op: "remove", field: "dpi" }]` to clear both axes. With the
[supplied worker](#message-reference), send the patch array directly in
an `updateEntryMetadata` message. Each edit starts from the open source.

### Example – convert once or extract an ICC profile

This standalone page needs only `wasm_exec.js` and `picsetgo.wasm`. It uses buffered loading so it works with either MIME type. Start the Go runtime without awaiting its completion. The program stays alive to process calls.

```html
<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Image or ICC download</title>
<script src="./picsetgo/wasm_exec.js"></script>
<form>
    <label>Image <input type="file" required></label>
    <select aria-label="Operation">
        <option value="convert">Convert to PNG, APNG or GIF</option>
        <option value="extract">Extract ICC profile</option>
    </select>
    <button disabled>Prepare</button>
</form>
<p role="status">Loading converter…</p>
<a hidden>Download</a>
<script type="module">
const form = document.querySelector("form");
const button = form.querySelector("button");
const status = document.querySelector("p");
const link = document.querySelector("a");
let url;

try {
    const go = new Go();
    const response = await fetch("./picsetgo/picsetgo.wasm");
    if (!response.ok) throw new Error("WASM HTTP " + response.status);
    const { instance } = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
    go.run(instance).catch(error => {
        button.disabled = true;
        status.textContent = error.message;
    });
    if (typeof picsetgoOpen !== "function") throw new Error("Missing converter API.");
    button.disabled = false;
    status.textContent = "Choose an image.";
} catch (error) {
    status.textContent = error.message;
}

form.onsubmit = async event => {
    event.preventDefault();
    const file = form.querySelector("input").files[0];
    const extract = form.querySelector("select").value === "extract";
    link.hidden = true;
    if (url) URL.revokeObjectURL(url);
    button.disabled = true;
    try {
        if (!file.size || file.size > picsetgoMaxInputBytes) throw new Error("Invalid file size.");
        const bytes = new Uint8Array(await file.arrayBuffer());
        const source = extract ? picsetgoOpen(bytes) : picsetgoConvert(bytes, "auto");
        if (source.error) throw new Error(source.error);
        const output = extract ? picsetgoICC("extract") : source;
        if (output.error) throw new Error(output.error);
        const { format, width, height } = source.metadata;
        status.textContent = format + " · " + width + " × " + height;
        url = URL.createObjectURL(new Blob([output.bytes], { type: output.mimeType }));
        link.href = url;
        link.download = "result" + output.extension;
        link.hidden = false;
    } catch (error) {
        status.textContent = error.message;
    } finally {
        if (extract) picsetgoClose();
        button.disabled = false;
    }
};
</script>
</html>
```

## Format capabilities

Call `picsetgoFormatCapabilities()` for all registered keys in alphabetical
order. Pass a key to fetch one entry, including its metadata field rules.
Unknown keys return `{ error }`. The worker fetches this information on
demand and keeps the existing `ready.formats` encoder list.

```js
const gif = picsetgoFormatCapabilities("gif");
if (gif.error) throw new Error(gif.error);
if (gif.canDecode && gif.decoderCapabilities?.supportsAnimation === true) {
    console.log("GIF animation import available");
}
```

In the worker API, send `worker.postMessage({ type: "capabilities", id: 1, format: "gif" })`
after `ready` and read `data.result` in the matching response. Omit `format`
to request the full list.

The [decoder flags](capabilities.md#decoder-capabilities) describe the linked
Go packages. For instance, a selectable mip level may require a Go API.
The browser's PNG and JPEG fallback is independent of decoder registration
in selective builds. A HEIC entry can provide metadata with `canDecode: false`.

## Export settings

To download a [QOI still image](formats/qoi.md#writing), select **QOI** under **Save as**. In JavaScript use `picsetgoExport("qoi")` after opening an image, or `picsetgoConvert(bytes, "qoi")` for a single conversion. The result uses `.qoi` and `image/x-qoi`. Omit the encoder setting. QOI preserves 8-bit RGB and alpha values. The component keeps its PNG or GIF preview.

Use `picsetgoExportFormats()` in the direct API or `ready.formats` in the worker. Each entry has `format`, `extensions`, `mimeTypes`, `supportsAnimation`, `supportsTransparency` and `supportsPartialAlpha`. It may also include `description` and `maxBitDepth` in bits per channel. This list describes output encoders. Input detection and metadata support are separate.

Pass the lowercase `format` key when using an encoder setting. Only the following encoders accept a setting through this bridge.

| Format | Setting | Effect |
| --- | --- | --- |
| `png`, `apng` | `0`, `-1`, `-2`, `-3` | Default, no compression, fastest compression, strongest compression |
| `jpeg` | `1` through `100` | Quality. Transparent pixels are composited over white. |
| `webp` | `0`, `-1`, `-2` or `1` through `100` | Default lossless, low-memory lossless, fast lossless, or lossy color with lossless alpha. Both alternative lossless searches may increase file size |
| [`tga`](formats/tga.md#export) | `0` or `1` | Raw truecolor (default) or RLE. |
| [`fits`](formats/fits.md#export) | Integer | 0 keeps FITS or XISF precision and otherwise uses 16 bits. Use 8, 16, 32, 64 for integers or -32, -64 for floats. |
| [`dds`](formats/textures/dds.md#export), [`gnf`](formats/textures/gnf.md#export) | Integer or `{compression, mipmaps}` | An integer adds mip levels to RGBA8. The object also selects BC1–BC7 compression. |
| [`bntx`](formats/textures/bntx.md#export-a-texture) | `0` through `floor(log2(max(width, height)))` | Additional mip levels for a single RGBA8 texture. The default is zero. |
| `ktx2` | `0`, `2`, `4` | Uncompressed RGBA8 or lossy PVRTC2 at 2 or 4 bits per pixel |
| `tim` | `4`, `8`, `16`, `24` | Indexed or direct color depth. The default is 16. Indexed widths must be multiples of 4 or 2 respectively. |

For DDS or GNF, use `picsetgoExport("dds", {compression: "bc7", mipmaps: 3})`
or `picsetgoExport("gnf", {compression: "bc7", mipmaps: 3})`.
The worker accepts the same object as `setting`. Both fields are optional.
The defaults are `"rgba8"` and zero additional levels. Pass metadata transfer
options as a separate third argument. The [DDS](formats/textures/dds.md#export)
and [GNF](formats/textures/gnf.md#export) export tables list the supported compression names and channel limits.

For instance, `picsetgoExport("jpeg", 85)` uses the open source. Use the open/export pair to control quality.

APNG, animated WebP and [eligible GIF animations](formats/gif.md#export-palettes-and-frame-sizes)
can store partial frames for localized changes. Repeated frames retain
separate playback steps. GIF uses centisecond delays.

The special value `"auto"` selects APNG for APNG and animated WebP, GIF for other multi-frame images and PNG otherwise. Both `"apng"` and `"webp"` export complete animations in the default view. Selecting an individual entry exports that frame. APNG and animated WebP input use a 128 MiB decoded raster budget in the browser. An explicit still-image format exports the primary image and drops animation. Some [native encoders](exports.md) impose additional size, palette or transparency constraints. Inspect errors even when the encoder is listed.

## Metadata transfer

The component starts each new image with **Preserve** selected. This can
copy personal details, including GPS coordinates and serial numbers.
**Privacy** keeps only title, copyright, pixel aspect ratio and density.
Review the text before sharing. **Choose fields** lists the normalized
names present in the input and applies the selection across frames.
The strict checkbox stops an export if a selected field or profile cannot
be transferred. Playback and preview warnings remain advisory.

The worker and direct APIs use the same [policies as Go and the CLI](metadata/transfer.md).
Omit `transfer` for the previous encoder defaults. Pass an object with
`policy` set to `preserve`, `privacy`, `none`, `descriptive`, `technical`,
`copyright-only`, `custom` or `strict`. The optional `strict` flag is a
boolean. Only `custom` and `strict` accept a `fields` array. The list is
required and nonempty for `custom`. Use `preserve`, `technical` or `strict`
without a field list to include compatible ICC profiles.

```js
// After opening a file in the worker
worker.postMessage({
    type: "export", id: 2, format: "jpeg", setting: 85,
    transfer: { policy: "custom", fields: ["title", "authors"], strict: true }
});
```

```js
// Inside a runtime with the Go bridge installed
const opened = picsetgoOpen(bytes);
if (opened.error || opened.previewError) throw Error(opened.error || opened.previewError);
const result = picsetgoExport("jpeg", 85, { policy: "preserve" });
if (result.error) throw Error(result.error);
const before = opened.metadata.normalized;
const after = result.outputMetadata;
const { skipped = [], warnings = [], copyICC = false } = result.transfer;

// A one-shot conversion leaves the open source unchanged.
const copy = picsetgoConvert(bytes, "png", { policy: "privacy" });
```

With an explicit policy, `result.transfer.skipped` lists the field, reason
and optional zero-based frame for each unsupported selection. Check
`warnings` for playback changes, lost previews and missing metadata readers.
`copyICC` indicates profile transfer. Strict failures return an error
without bytes. When available, their diagnostics are in `result.transfer`
or `data.transfer` on worker error messages.

The bridge reads `result.outputMetadata` from the exact bytes prepared for
download. It has the same shape as `metadata.normalized` on the source.
An unavailable inspection is omitted. An empty `fields` object means
inspection succeeded and returned no global fields. The comparison
includes intentional omissions and values added by the encoder. It compares
ordered field values, so equivalent numeric spellings can appear as changes.
ICC bytes are checked separately when a profile is copied and the output
is readable. Profile edits in the **ICC profile** panel still download
separate original-format copies.

## Metadata

For a browser batch, iterate over the selected files. Each call accepts a
`Uint8Array` and leaves the open source unchanged. Store the
[sidecars](metadata/sidecars.md) privately. They can include GPS coordinates.

```js
for (const file of files) {
    const bytes = new Uint8Array(await file.arrayBuffer());
    const backup = picsetgoExportMetadataJSON(bytes);
    if (backup.error) throw new Error(backup.error);
    const fields = JSON.parse(backup.json);
    fields.fields.title = [file.name];
    const copy = picsetgoImportMetadataJSON(bytes, JSON.stringify(fields));
    if (copy.error) throw new Error(copy.error);
    console.log(file.name, copy.bytes.length);
}
```

The example requires writable fields on every input. To set only a title,
pass `JSON.stringify({ version: 1, fields: { title: [file.name] } })`.

`picsetgoMetadataDiff(before, after)` returns [comparison rows](metadata/api.md#compare-two-files)
or an error object. Exports with a transfer policy also include
`result.metadataDiff` when both sides support metadata reads.
Values may contain personal data. Native blocks and ICC bytes are omitted.


The [source summary](../cmd/picsetgo-wasm/metadata.go) describes the input. For example, a PNG export from an ILBM file can have `result.format === "png"` and `result.metadata.format === "ilbm"`. Export and ICC results by themselves carry no source `metadata`. Keep the summary from `open` to compare with later exports.

| Property | Meaning |
| --- | --- |
| `format`, `width`, `height` | Detected source format and dimensions. GIF uses its logical screen size when available. |
| `warnings` | Array of nonfatal messages or `null`. Iterate over `metadata.warnings ?? []`. |
| `meta` | Decoder and hardware fields. Names vary by input. A metadata-only result may include just the container variant. |
| `normalized` | Optional inspection with `fields` (arrays of strings), `frameFields`, zero-based `pageIndex` and `pageCount` when available, DPI, texture layout in `texture` (excluding key/value packets), embedded preview count, animation timing, loop count, color declarations and ICC name, space and byte count. |
| `color` | Optional primaries, white point, transfer function, gamma, CICP and profile details. |
| `hdr` | Optional sample type, `isHDR`, Ultra HDR `gainMap`, mastering display, light levels in cd/m² and tone mapping information. An absent `isHDR` means unknown. |
| `retro` | Optional [retro graphics summary](metadata/reading.md#retro-graphics) with platform, geometry, display mode, hotspot, palette, cycles and component counts when available. |
| `iccProfileSize`, `canWriteICC` | Embedded profile size in bytes and whether the adapter supports profile edits. |

**EXIF and privacy.** Source summaries may contain sensitive fields even when a privacy policy excludes them from the export. Treat values as private, untrusted text and render them with `textContent`. Use the [metadata API or CLI](metadata/editing.md#inspect-and-edit-metadata) for general edits and sanitization of existing files.

**Color and HDR.** The original container supplies color and HDR declarations when supported. A tone-mapped preview can look different. Read `metadata.color?.transferFunction` and `metadata.hdr?.sampleType` independently.

**IFF graphics.** For [RGB8, RGBN and DEEP](metadata/reading.md#rgb8-rgbn-and-deep),
read the decoded pixel aspect from `meta.xAspect` and `meta.yAspect`. DEEP
also exposes the first bitmap's element descriptors in `meta.pixelElements`.
Use `picsetgo -metadata-json` for the full native chunk offsets and scanline tables.

For palette images, the `retro` summary includes up to 256 palette entries and 64 cycle declarations. Use `paletteSize` and `cycleCount` for the totals when present. The component previews one active CRNG, CCRT or DRNG cycle at a time in the swatches. **Step**, **Play** and **Reset palette** leave downloads unchanged. Try the [HAM8 sample](../testimgs/iff/ilbm_ham8_aga_gradient.iff) to inspect its 64 stored colors.

## ICC profiles

Open the original image first. Profile actions can still work when `picsetgoOpen` returns `previewError`. For instance, the browser build can inspect supported HEIC files but lacks the native libheif pixel decoder.

| Direct call | Prerequisite | Output |
| --- | --- | --- |
| `picsetgoICC("extract")` | `iccProfileSize > 0` | The embedded profile as an `.icc` file |
| `picsetgoICC("set", profileBytes)` | `canWriteICC` and a valid compatible profile | An image copy with the new or replacement profile |
| `picsetgoICC("remove")` | `canWriteICC` and an embedded profile | An image copy without that profile declaration |

The full build supports profile edits for JPEG, PNG, WebP, TIFF, PSD/PSB, JPEG XR and supported AVIF, HEIC and HEIF still images. Individual files can restrict changes. For example, an explicit PNG sRGB or cICP declaration prevents ICC assignment.

Each edit preserves the original image format and pixel values. Assigning a profile changes how viewers interpret those values. Each action starts from the open original. To continue editing a returned copy, open its `bytes` first. Extracted profile bytes are delivered separately from the summary.

## Memory and errors

| Direct global | Worker ready field | Limit |
| --- | --- | --- |
| `picsetgoMaxInputBytes` | `maxInputBytes` | 64 MiB total for the source and optional palette |
| `picsetgoMaxICCBytes` | `maxICCBytes` | 16 MiB for a supplied ICC profile |

Check `File.size` before reading large files. Go copies input bytes into WASM memory. Decoded pixels, frames, previews and exports require additional space. Small compressed files can still exceed codec or memory limits.

Keep one open source per runtime. Reuse it for multiple exports. Call `picsetgoClose()` or post `close` when done, revoke object URLs when replacing links or previews, and terminate custom workers when leaving the tool. A queued `close` waits for the current synchronous call. Terminating a worker abandons its pending jobs.

| Symptom | What to check |
| --- | --- |
| Worker cannot start | Check the asset URLs, HTTP status, JavaScript MIME type and origin. Deploy the runtime and binary together. |
| WASM compilation fails | Verify the response contains the binary. Static hosts sometimes return an HTML fallback page with HTTP 200. |
| `expected a Uint8Array` | Use an encoded byte view for direct calls. For worker requests pass the underlying file buffer. |
| `Open an image first.` | Check the last open result for `error` or `previewError` and use the same worker for export. |
| Unsupported output or setting | Query the active encoder list and use the exact lowercase key and integer range. |
| Missing EXIF or ICC information | Check source support and warnings. For embedded ICC bytes use `"extract"`. |

## Build and serve

From the repository root, use the Go toolchain specified in [go.mod](../go.mod) and Make. The demo is served at [127.0.0.1:8080](http://127.0.0.1:8080/). Use `make serve PORT=8081` to change the port.

```sh
make serve
```

To build static files for your own host, run the following commands. The first build writes `build/wasm/`. The selected build writes `build/formats/iff,jpeg,png,webp/wasm/`.

```sh
make help
make wasm
make wasm FORMATS=iff,jpeg,png,webp
```

`FORMATS` accepts comma-separated package names from `make help`. Output directories follow the registry's package order. The selected build includes matching metadata adapters. PNG, APNG and GIF encoders are built in. The bridge also has a fallback for decoding standard PNG and JPEG files. Include their packages explicitly when you need their metadata adapters.

For repository maintainers, [build.sh](wasm-example/build.sh) with no arguments refreshes the checked-in full bundle and its compatibility copies. The [Pages workflow](../.github/workflows/pages.yml) publishes the checked-in files. See [browser tests](testing.md#browser-converter) for the Node.js and headless Chromium checks.

## Import reports

Read [`result.importReport`](import-reports.md#browser-and-webassembly) after opening, selecting or converting an image to check for import limitations.

## Pixel comparison

Use [pixel reports](pixel-reports.md#browser-and-webassembly) to compare the final bytes with the decoded source. Pass `pixelReport: true` to request a report or `strictPixels: true` to require identical pixels independently of the metadata policy.

## EXIF display orientation

Use the converter's **Apply EXIF orientation** checkbox or pass
`{autoOrient: true}` as the last argument to `picsetgoOpen` or
`picsetgoSelectEntry`. The worker accepts `autoOrient` on `open` and `entry`.
For `picsetgoConvert`, include it in the transfer options alongside `policy`.
It affects the preview and single exports. The default, ZIP export and
metadata-only operations keep stored pixels. See [display orientation](previews.md#exif-display-orientation).

### Native screen changes

Use `picsetgoNativeMetadata(bytes, JSON.stringify(patch))` for the
[same patches as the CLI](metadata/editing.md#native-colors-and-screen-attributes).
For example, `{attributes: [{index: 0, value: 71}]}` changes the first ZX
Spectrum cell. The returned bytes contain a separate file.
