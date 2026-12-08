const template = document.createElement('template');
template.innerHTML = `
    <link rel="stylesheet">
    <label class="file-label">Open image
        <input type="file" multiple disabled aria-describedby="palette-help">
        <small id="palette-help">For indexed textures, select the image and its companion palette together.</small>
    </label>
    <p role="status" aria-live="polite"></p>
    <section hidden aria-label="Source image">
        <header><h2></h2><p class="summary"></p></header>
        <img alt="Source image preview">
        <ul aria-label="Decode warnings" hidden></ul>
        <details><summary>Source metadata</summary><table><tbody></tbody></table></details>
        <form>
            <label>Save as
                <select name="format" disabled></select>
            </label>
            <label data-format="jpeg" hidden>Quality (1–100)
                <input name="quality" type="number" min="1" max="100" step="1" value="75" required>
            </label>
            <label data-format="webp" hidden>WebP compression
                <select name="webpMode"><option value="lossless">Lossless</option><option value="lossy">Lossy</option></select>
            </label>
            <label data-format="webp" hidden>Quality (1–100)
                <input name="webpQuality" type="number" min="1" max="100" step="1" value="75" required>
            </label>
            <label data-format="png" hidden>Compression
                <select name="compression"><option value="0">Default</option><option value="-2">Fast</option>
                    <option value="-3">Maximum</option><option value="-1">None</option></select>
            </label>
            <label data-format="ktx2" hidden>Texture compression
                <select name="ktx2Compression"><option value="0">Uncompressed RGBA8</option>
                    <option value="2">PVRTC2 · 2 bpp</option><option value="4">PVRTC2 · 4 bpp</option></select>
            </label>
            <label data-format="tim" hidden>Color depth
                <select name="depth"><option value="4">4-bit indexed</option><option value="8">8-bit indexed</option>
                    <option value="16" selected>16-bit RGB555</option><option value="24">24-bit RGB</option></select>
            </label>
            <button type="submit" disabled>Save image</button>
            <a download hidden></a>
        </form>
    </section>
`;
template.content.querySelector('link').href = new URL('./picsetgo-converter.css', import.meta.url);

function downloadName(source, extension) {
    const basename = source.replace(/\.[^.]*$/, '').replace(/[<>:"/\\|?*\u0000-\u001f\u007f\u202a-\u202e\u2066-\u2069]/g, '_')
        .slice(0, 120).replace(/^[. ]+|[. ]+$/g, '');
    const reserved = /^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)/i;
    const safeName = reserved.test(basename) ? '_' + basename : basename || 'converted';
    return safeName + '.' + extension.replace(/[^a-z0-9]/gi, '');
}

export class PicsetgoConverter extends HTMLElement {
    constructor() {
        super();
        const root = this.attachShadow({ mode: 'open' });
        root.append(template.content.cloneNode(true));
        this.file = root.querySelector('input');
        this.format = root.querySelector('select');
        this.submit = root.querySelector('button');
        this.status = root.querySelector('[role="status"]');
        this.result = root.querySelector('section');
        this.preview = root.querySelector('img');
        this.warnings = root.querySelector('ul');
        this.download = root.querySelector('a');
        this.metadata = root.querySelector('tbody');
        this.summary = root.querySelector('.summary');
        this.settings = [...root.querySelectorAll('[data-format]')];
        this.form = root.querySelector('form');
        this.requestId = 0;
        this.ready = false;
        this.file.addEventListener('change', () => this.open());
        this.form.addEventListener('input', () => {
            this.clearDownload();
            this.setBusy(false);
            this.setStatus('');
        });
        this.form.addEventListener('submit', event => {
            event.preventDefault();
            if (this.submit.disabled) return;
            const format = this.format.value;
            let setting;
            if (format === 'webp') {
                const { webpMode, webpQuality } = this.form.elements;
                setting = webpMode.value === 'lossy' ? webpQuality.valueAsNumber : 0;
            } else {
                const control = this.settings.find(label => label.dataset.format === format)?.control;
                if (control) setting = Number(control.value);
            }
            this.clearDownload();
            this.setBusy(true);
            this.setStatus('Saving…');
            this.worker.postMessage({ type: 'export', id: ++this.requestId, format, setting });
        });
    }

    connectedCallback() {
        this.setStatus('Loading converter…');
        try {
            const worker = new Worker(new URL('./picsetgo-worker.js', import.meta.url));
            this.worker = worker;
            worker.onmessage = ({ data }) => {
                if (this.worker !== worker) return;
                if (data.type === 'fatal') {
                    this.fail(data.error);
                } else if (data.type === 'ready') {
                    this.maxInputBytes = data.maxInputBytes;
                    this.format.length = 0;
                    for (const { format, description } of data.formats) {
                        const option = new Option(format.toUpperCase(), format);
                        option.title = description;
                        this.format.add(option);
                    }
                    this.ready = true;
                    this.setBusy(false);
                    this.setStatus('');
                    if (this.file.files.length) this.open();
                } else if (data.id === this.requestId) {
                    if (data.type === 'error') this.setStatus(data.error, true);
                    if (data.type === 'open') this.showSource(data.result);
                    if (data.type === 'export') this.saveResult(data.result);
                    this.setBusy(false);
                }
            };
            worker.onerror = event => {
                if (this.worker === worker) this.fail(event.message || 'Worker failed to start.');
            };
            worker.onmessageerror = () => {
                if (this.worker === worker) this.fail('The worker returned an unreadable response.');
            };
        } catch (error) {
            this.fail(error.message);
        }
    }

    disconnectedCallback() {
        this.stopWorker();
        this.clearResult();
    }

    stopWorker() {
        this.requestId++;
        this.worker?.terminate();
        this.worker = null;
        this.ready = false;
        this.setBusy(false);
    }

    fail(message) {
        this.stopWorker();
        this.setStatus(`Converter unavailable. ${message}`, true);
    }

    setBusy(busy) {
        this.file.disabled = !this.ready;
        this.submit.disabled = this.format.disabled = !this.ready || this.result.hidden || busy;
        for (const label of this.settings) {
            label.hidden = label.dataset.format !== this.format.value ||
                (label.control.name === 'webpQuality' && this.form.elements.webpMode.value !== 'lossy');
            label.control.disabled = label.hidden || this.submit.disabled;
        }
    }

    setStatus(message, error = false) {
        this.status.textContent = message;
        this.status.classList.toggle('error', error);
    }

    async open() {
        const files = Array.from(this.file.files);
        if (!this.ready) return;

        const id = ++this.requestId;
        this.clearResult();
        this.worker.postMessage({ type: 'close' });
        this.setBusy(false);
        if (!files.length) { this.setStatus(''); return; }
        if (files.length > 2) {
            this.setStatus('Choose one image and optionally its PLT0, GVP or PVP palette.', true);
            return;
        }
        if (files.reduce((sum, file) => sum + file.size, 0) > this.maxInputBytes) {
            this.setStatus(`Choose files totaling ${this.maxInputBytes / (1024 * 1024)} MiB or less.`, true);
            return;
        }
        this.setBusy(true);
        this.setStatus('Opening image…');
        try {
            const buffers = await Promise.all(files.map(file => file.arrayBuffer()));
            if (this.requestId !== id) return;
            let source = 0;
            let palette;
            if (buffers.length === 2) {
                const isPalette = buffers.map(buf => {
                    const magic = new TextDecoder().decode(buf.slice(0, 4));
                    return magic === 'PLT0' || magic === 'GVPL' || magic === 'PVPL';
                });
                if (isPalette[0] === isPalette[1]) throw new Error('Choose a texture and its PLT0, GVP or PVP palette.');
                source = isPalette[0] ? 1 : 0;
                palette = buffers[1 - source];
            }
            this.sourceName = files[source].name;
            this.worker.postMessage({ type: 'open', id, buffer: buffers[source], palette }, buffers);
        } catch (error) {
            if (this.requestId !== id) return;
            this.setBusy(false);
            this.setStatus(error.message, true);
        }
    }

    clearDownload() {
        this.download.removeAttribute('href');
        this.download.hidden = true;
        if (this.downloadURL) URL.revokeObjectURL(this.downloadURL);
        this.downloadURL = null;
    }

    clearResult() {
        this.clearDownload();
        this.preview.removeAttribute('src');
        if (this.previewURL) URL.revokeObjectURL(this.previewURL);
        this.previewURL = null;
        this.metadata.replaceChildren();
        this.warnings.replaceChildren();
        this.result.hidden = true;
    }

    showSource({ bytes, mimeType, format, metadata }) {
        this.previewURL = URL.createObjectURL(new Blob([bytes], { type: mimeType }));
        this.preview.src = this.previewURL;
        this.result.querySelector('h2').textContent = this.sourceName;
        const { format: sourceFormat, width, height, meta, warnings } = metadata;
        const iffFormats = ['ilbm', 'acbm', 'anim'];
        const info = iffFormats.includes(sourceFormat) ? ['Amiga IFF', sourceFormat.toUpperCase()] : [sourceFormat.toUpperCase()];
        if (meta.variant && typeof meta.variant === 'string') info.push(meta.variant);
        info.push(`${width} × ${height} px`);
        if (meta.planes) info.push(`${meta.planes} ${meta.planes === 1 ? 'bitplane' : 'bitplanes'}`);
        this.summary.textContent = info.join(' · ');
        const rows = document.createDocumentFragment();
        for (const [key, value] of Object.entries({ ...meta, format: sourceFormat, width, height })) {
            const row = document.createElement('tr');
            const heading = document.createElement('th');
            heading.scope = 'row';
            heading.textContent = key;
            const cell = document.createElement('td');
            cell.textContent = typeof value === 'object' ? JSON.stringify(value, null, 2) : String(value);
            row.append(heading, cell);
            rows.append(row);
        }
        this.metadata.replaceChildren(rows);
        for (const warning of warnings || []) {
            const item = document.createElement('li');
            item.textContent = warning;
            this.warnings.append(item);
        }
        this.warnings.hidden = !this.warnings.childElementCount;
        this.format.value = format;
        this.result.hidden = false;
        this.setStatus('Image ready.');
    }

    saveResult({ bytes, mimeType, extension }) {
        this.downloadURL = URL.createObjectURL(new Blob([bytes], { type: mimeType }));
        this.download.href = this.downloadURL;
        this.download.download = downloadName(this.sourceName, extension);
        this.download.textContent = `Download ${this.download.download}`;
        this.download.hidden = false;
        this.download.click();
        this.setStatus('File ready.');
    }
}

if (!customElements.get('picsetgo-converter')) {
    customElements.define('picsetgo-converter', PicsetgoConverter);
}
