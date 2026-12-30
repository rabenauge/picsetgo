'use strict';

// This classic worker resolves both Go assets beside its own script.
async function loadConverter() {
    importScripts('./wasm_exec.js');
    const go = new Go();
    const response = await fetch('./picsetgo.wasm');
    if (!response.ok) {
        throw new Error(`Could not load picsetgo.wasm (HTTP ${response.status}).`);
    }

    // Static hosts may serve .wasm as application/octet-stream.
    const mime = response.headers.get('content-type')?.split(';')[0].trim().toLowerCase();
    const { instance } = mime === 'application/wasm' && WebAssembly.instantiateStreaming
        ? await WebAssembly.instantiateStreaming(response, go.importObject)
        : await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);

    go.run(instance).then(() => fail(new Error('The Go runtime exited.')), fail);
    if (typeof self.picsetgoOpen !== 'function' || typeof self.picsetgoExport !== 'function' ||
        typeof self.picsetgoICC !== 'function' || typeof self.picsetgoExportFormats !== 'function') {
        throw new Error('This WASM build does not provide the converter API.');
    }
    self.postMessage({
        type: 'ready',
        formats: self.picsetgoExportFormats(),
        maxInputBytes: self.picsetgoMaxInputBytes,
        maxICCBytes: self.picsetgoMaxICCBytes
    });
}

function fail(error) {
    self.postMessage({ type: 'fatal', error: error.message || String(error) });
    self.close();
}

self.onmessage = ({ data: { type, id, buffer, other, palette, format, setting, transfer, action, index, patch, json, xmp, mode, kind, width, height, autoOrient = false } }) => {
    try {
        if (type === 'close') {
            self.picsetgoClose();
            return;
        }
        let result;
        if (type === 'open') {
            const source = new Uint8Array(buffer);
            result = palette ? self.picsetgoOpen(source, new Uint8Array(palette)) : self.picsetgoOpen(source, { autoOrient });
        } else if (type === 'exportMetadataJSON') {
            result = self.picsetgoExportMetadataJSON(new Uint8Array(buffer));
        } else if (type === 'importMetadataJSON') {
            result = self.picsetgoImportMetadataJSON(new Uint8Array(buffer), json);
        } else if (type === 'exportMetadataXMP') {
            result = self.picsetgoExportMetadataXMP(new Uint8Array(buffer));
        } else if (type === 'importMetadataXMP') {
            result = self.picsetgoImportMetadataXMP(new Uint8Array(buffer), xmp, mode ?? 'error');
        } else if (type === 'findPreview') {
            result = self.picsetgoFindPreview(kind ?? '', width ?? 0, height ?? 0);
        } else if (type === 'nativeMetadata') {
            const input = new Uint8Array(buffer);
            result = patch === undefined ? self.picsetgoNativeMetadata(input)
                : self.picsetgoNativeMetadata(input, JSON.stringify(patch));
        } else if (type === 'metadataDiff') {
            result = self.picsetgoMetadataDiff(new Uint8Array(buffer), new Uint8Array(other));
        } else if (type === 'collection') {
            result = buffer ? self.picsetgoCollection(new Uint8Array(buffer)) : self.picsetgoCollection();
        } else if (type === 'entry') {
            result = self.picsetgoSelectEntry(index, { autoOrient });
        } else if (type === 'entryMetadata') {
            result = self.picsetgoEntryMetadata(index);
        } else if (type === 'updateEntryMetadata') {
            result = self.picsetgoUpdateEntryMetadata(index, JSON.stringify(patch));
        } else if (type === 'exportAll') {
            result = self.picsetgoExportAll(format);
        } else if (type === 'capabilities') {
            result = format === undefined ? self.picsetgoFormatCapabilities() : self.picsetgoFormatCapabilities(format);
        } else if (type === 'icc') {
            result = action === 'set' ? self.picsetgoICC(action, new Uint8Array(buffer)) : self.picsetgoICC(action);
        } else if (type === 'export') {
            result = self.picsetgoExport(format, setting, transfer);
        } else {
            throw new Error('Unknown converter operation.');
        }
        if (result.error) {
            self.postMessage({ type: 'error', id, error: result.error, transfer: result.transfer, pixelReport: result.pixelReport });
            return;
        }
        self.postMessage({ type, id, result, action }, result.bytes ? [result.bytes.buffer] : []);
    } catch (error) {
        self.postMessage({ type: 'error', id, error: error.message || String(error) });
    }
};

loadConverter().catch(fail);
