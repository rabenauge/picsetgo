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
    if (typeof self.picsetgoConvert !== 'function' ||
        typeof self.picsetgoExportFormats !== 'function') {
        throw new Error('This WASM build does not provide the converter API.');
    }
    self.postMessage({
        type: 'ready',
        formats: self.picsetgoExportFormats(),
        maxInputBytes: self.picsetgoMaxInputBytes
    });
}

function fail(error) {
    self.postMessage({ type: 'fatal', error: error.message || String(error) });
    self.close();
}

self.onmessage = ({ data: { id, buffer, palette, format } }) => {
    try {
        const image = new Uint8Array(buffer);
        const result = palette ? self.picsetgoConvert(image, format, new Uint8Array(palette)) :
            self.picsetgoConvert(image, format);
        if (result.error) {
            throw new Error(result.error);
        }
        self.postMessage({ type: 'result', id, result }, [result.bytes.buffer]);
    } catch (error) {
        self.postMessage({ type: 'error', id, error: error.message || String(error) });
    }
};

loadConverter().catch(fail);
