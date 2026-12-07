const template = document.createElement('template');
template.innerHTML = `
    <link rel="stylesheet">
    <form>
        <label class="file-label">
            Source image and optional texture palette
            <input type="file" multiple required disabled>
        </label>
        <label>
            Output format
            <select disabled>
                <option value="auto">Automatic · PNG or animated GIF</option>
            </select>
        </label>
        <button type="submit" disabled>Convert</button>
    </form>
    <p role="status" aria-live="polite"></p>
    <section hidden aria-label="Conversion result">
        <ul aria-label="Decode warnings" hidden></ul>
        <img alt="Converted image preview" hidden>
        <a download></a>
        <details>
            <summary>Source metadata</summary>
            <pre></pre>
        </details>
    </section>
`;
template.content.querySelector('link').href = new URL('./picsetgo-converter.css', import.meta.url);

const previewTypes = new Set(['image/png', 'image/gif', 'image/jpeg', 'image/webp',
    'image/bmp', 'image/avif', 'image/x-icon', 'image/vnd.microsoft.icon']);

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
        this.metadata = root.querySelector('pre');
        this.requestId = 0;
        this.ready = false;

        root.querySelector('form').addEventListener('submit', event => {
            event.preventDefault();
            this.convert();
        });
        root.querySelector('form').addEventListener('change', () => {
            this.requestId++;
            this.clearResult();
            this.setBusy(false);
            if (this.ready) this.setStatus('');
        });
        this.preview.addEventListener('error', () => {
            if (!this.objectURL || this.preview.getAttribute('src') !== this.objectURL) return;
            this.preview.hidden = true;
            this.setStatus('Conversion complete. Preview unavailable in this browser.');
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
                    this.format.length = 1;
                    for (const { format, description } of data.formats) {
                        const option = new Option(format.toUpperCase(), format);
                        option.title = description;
                        this.format.add(option);
                    }
                    this.ready = true;
                    this.setBusy(false);
                    this.setStatus('Ready to convert.');
                } else if (data.id === this.requestId) {
                    this.setBusy(false);
                    if (data.type === 'error') this.setStatus(data.error, true);
                    if (data.type === 'result') this.showResult(data.result);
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
        this.file.disabled = this.format.disabled = !this.ready || busy;
        this.submit.disabled = this.file.disabled || !this.file.files.length;
    }

    setStatus(message, error = false) {
        this.status.textContent = message;
        this.status.classList.toggle('error', error);
    }

    async convert() {
        const files = Array.from(this.file.files);
        if (!files.length || !this.ready || this.submit.disabled) return;

        const id = ++this.requestId;
        this.clearResult();
        if (files.length > 2) {
            this.setStatus('Choose one image and optionally its PLT0, GVP or PVP palette.', true);
            return;
        }
        if (files.reduce((sum, file) => sum + file.size, 0) > this.maxInputBytes) {
            this.setStatus(`Choose files totaling ${this.maxInputBytes / (1024 * 1024)} MiB or less.`, true);
            return;
        }
        this.setBusy(true);
        this.setStatus('Converting…');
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
            this.worker.postMessage({ id, buffer: buffers[source], palette, format: this.format.value }, buffers);
        } catch (error) {
            if (this.requestId !== id) return;
            this.setBusy(false);
            this.setStatus(error.message, true);
        }
    }

    clearResult() {
        this.preview.removeAttribute('src');
        this.preview.hidden = true;
        this.download.removeAttribute('href');
        if (this.objectURL) URL.revokeObjectURL(this.objectURL);
        this.objectURL = null;
        this.metadata.textContent = '';
        this.warnings.replaceChildren();
        this.warnings.hidden = true;
        this.result.hidden = true;
    }

    showResult({ bytes, mimeType, extension, metadata }) {
        this.objectURL = URL.createObjectURL(new Blob([bytes], { type: mimeType }));
        this.download.href = this.objectURL;
        this.download.download = downloadName(this.sourceName, extension);
        this.download.textContent = `Download ${this.download.download}`;
        this.metadata.textContent = JSON.stringify(metadata, null, 2);
        const warnings = metadata.warnings || [];
        const items = document.createDocumentFragment();
        for (const message of warnings) {
            const item = document.createElement('li');
            item.textContent = `Warning: ${message}`;
            items.append(item);
        }
        this.warnings.replaceChildren(items);
        this.warnings.hidden = warnings.length === 0;
        this.result.hidden = false;
        if (previewTypes.has(mimeType)) {
            this.preview.hidden = false;
            this.preview.src = this.objectURL;
            this.setStatus('Conversion complete.');
        } else {
            this.setStatus('Conversion complete. Download the file to view it.');
        }
    }
}

if (!customElements.get('picsetgo-converter')) {
    customElements.define('picsetgo-converter', PicsetgoConverter);
}
