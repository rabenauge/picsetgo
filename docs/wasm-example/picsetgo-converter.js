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
        <ul aria-label="Image warnings" hidden></ul>
        <details class="color-panel" hidden>
            <summary>Color &amp; HDR <span></span></summary>
            <dl class="color"></dl>
            <dl class="hdr"></dl>
        </details>
        <details class="profiles" hidden>
            <summary>ICC profile <span></span></summary>
            <div class="profile-actions">
                <button type="button" data-icc="extract">Download profile</button>
                <button type="button" data-icc="remove">Save copy without profile</button>
            </div>
            <div class="assignment">
                <label>Choose an ICC or ICM file
                    <input type="file" accept=".icc,.icm,application/vnd.iccprofile" disabled>
                </label>
                <button type="button" data-icc="set" disabled>Save copy with profile</button>
            </div>
            <small class="conflict" hidden></small>
            <small class="profile-help">Profile changes download a copy in the original format. Pixel values stay unchanged. The open image and Save as exports are unaffected.</small>
        </details>
        <details class="raw"><summary>Source metadata</summary><table><tbody></tbody></table></details>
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
        </form>
        <a download hidden></a>
    </section>
`;
template.content.querySelector('link').href = new URL('./picsetgo-converter.css', import.meta.url);

function showFields(list, fields) {
    list.replaceChildren();
    for (const [label, value] of Object.entries(fields)) {
        if (value == null || value === '') continue;
        const term = document.createElement('dt');
        const detail = document.createElement('dd');
        term.textContent = label;
        detail.textContent = value;
        list.append(term, detail);
    }
    list.hidden = !list.childElementCount;
}

function downloadName(source, extension, suffix = '') {
    const basename = source.replace(/\.[^.]*$/, '').replace(/[<>:"/\\|?*\u0000-\u001f\u007f\u202a-\u202e\u2066-\u2069]/g, '_')
        .slice(0, 120).replace(/^[. ]+|[. ]+$/g, '');
    const reserved = /^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)/i;
    const safeName = reserved.test(basename) ? '_' + basename : basename || 'converted';
    return safeName + suffix + '.' + extension.replace(/[^a-z0-9]/gi, '');
}

export class PicsetgoConverter extends HTMLElement {
    constructor() {
        super();
        const root = this.attachShadow({ mode: 'open' });
        root.append(template.content.cloneNode(true));
        this.file = root.querySelector('input');
        this.format = root.querySelector('select');
        this.submit = root.querySelector('button[type=submit]');
        this.colors = root.querySelector('.color-panel');
        this.profiles = root.querySelector('.profiles');
        this.profileFile = this.profiles.querySelector('input');
        this.profileButtons = [...this.profiles.querySelectorAll('button')];
        this.profileFile.addEventListener('change', () => {
            this.clearDownload();
            this.setBusy(false);
            this.setStatus('');
        });
        for (const button of this.profileButtons) {
            button.addEventListener('click', () => this.profileAction(button.dataset.icc));
        }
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
                    this.maxICCBytes = data.maxICCBytes;
                    this.format.length = 0;
                    data.formats.sort((a, b) => a.format.localeCompare(b.format, 'en'));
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
                    if (data.type === 'export' || data.type === 'icc') this.saveResult(data.result, data.action);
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
        const disabled = !this.ready || this.result.hidden || busy;
        this.submit.disabled = this.format.disabled = disabled || this.form.hidden;
        this.profileFile.disabled = disabled || !this.canWriteICC;
        for (const button of this.profileButtons) {
            button.disabled = disabled || button.hidden ||
                (button.dataset.icc === 'set' && (!this.canWriteICC || !this.profileFile.files.length));
        }
        for (const label of this.settings) {
            label.hidden = label.dataset.format !== this.format.value ||
                (label.control.name === 'webpQuality' && this.form.elements.webpMode.value !== 'lossy');
            label.control.disabled = label.hidden || this.submit.disabled;
        }
    }

    setStatus(message, error = false) {
        // Keep feedback near the active controls, outside collapsible panels.
        const anchor = this.result.hidden ? this.result : this.profiles;
        anchor.before(this.status);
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

    async profileAction(action) {
        const id = ++this.requestId;
        this.clearDownload();
        this.setBusy(true);
        this.setStatus('Preparing download…');
        try {
            let buffer;
            if (action === 'set') {
                const file = this.profileFile.files[0];
                if (!file?.size || file.size > this.maxICCBytes) {
                    throw new Error(`Choose a nonempty profile up to ${this.maxICCBytes / (1024 * 1024)} MiB.`);
                }
                buffer = await file.arrayBuffer();
                if (id !== this.requestId) return;
            }
            this.worker.postMessage({ type: 'icc', id, action, buffer }, buffer ? [buffer] : []);
        } catch (error) {
            if (id !== this.requestId) return;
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
        this.profileFile.value = '';
        this.canWriteICC = false;
        this.profiles.hidden = this.colors.hidden = true;
        this.metadata.replaceChildren();
        this.warnings.replaceChildren();
        this.result.hidden = true;
    }

    showSource({ bytes, mimeType, format, metadata, previewError }) {
        this.form.hidden = this.preview.hidden = !bytes;
        if (bytes) {
            this.previewURL = URL.createObjectURL(new Blob([bytes], { type: mimeType }));
            this.preview.src = this.previewURL;
        }
        this.showColor(metadata);
        this.result.querySelector('h2').textContent = this.sourceName;
        const { format: sourceFormat, width, height, meta, warnings } = metadata;
        const iffFormats = ['ilbm', 'acbm', 'anim'];
        const info = iffFormats.includes(sourceFormat) ? ['Amiga IFF', sourceFormat.toUpperCase()] : [sourceFormat.toUpperCase()];
        if (meta.variant && typeof meta.variant === 'string') info.push(meta.variant);
        if (width && height) info.push(`${width} × ${height} px`);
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
        const messages = new Set(warnings || []);
        if (previewError) {
            messages.add(sourceFormat === 'heic' ? 'HEIC previews require the native libheif decoder.' : `Preview unavailable. ${previewError}`);
        }
        for (const warning of messages) {
            const item = document.createElement('li');
            item.textContent = warning;
            this.warnings.append(item);
        }
        this.warnings.hidden = !this.warnings.childElementCount;
        if (format) this.format.value = format;
        this.result.hidden = false;
        this.setStatus(bytes ? 'Image ready.' : 'Metadata ready. Image conversion is unavailable.');
    }

    showColor({ format, color = {}, hdr = {}, meta, iccProfileSize, canWriteICC }) {
        const range = hdr.isHDR === undefined ? '' : hdr.isHDR ? 'HDR' : 'SDR';
        const highlights = [range, color.colorPrimaries, color.transferFunction, hdr.sampleType].filter(Boolean);
        this.colors.querySelector('span').textContent = highlights.join(' · ');
        const intent = ['Perceptual', 'Relative colorimetric', 'Saturation', 'Absolute colorimetric'];
        const coordinates = point => point && `${point.x}, ${point.y}`;
        const levels = n => n == null ? null : `${n} cd/m²`;
        const rgb = p => p && `R  ${coordinates(p.red)}\nG  ${coordinates(p.green)}\nB  ${coordinates(p.blue)}`;
        const cicp = color.cicp;
        const master = hdr.masteringDisplay;
        const tone = hdr.toneMappingParameters;
        showFields(this.colors.querySelector('.color'), {
            'ICC profile': color.iccProfileName,
            'ICC color space': color.iccColorSpace,
            'Rendering intent': intent[color.renderingIntent],
            'Color primaries': color.colorPrimaries,
            'Transfer function': color.transferFunction,
            'Gamma': color.gamma,
            'White point (x, y)': coordinates(color.whitePoint),
            'Primaries (x, y)': rgb(color.chromaticities),
            'CICP': cicp && `${cicp.primaries} / ${cicp.transfer} / ${cicp.matrix} · ${cicp.fullRange ? 'Full' : 'Limited'} range`
        });
        showFields(this.colors.querySelector('.hdr'), {
            'Dynamic range': range,
            'Sample type': hdr.sampleType,
            'Exposure': hdr.exposure,
            'Color correction (RGB)': hdr.colorCorrection?.join(' · '),
            'White luminance': levels(hdr.whiteLuminance),
            'MaxCLL': levels(hdr.maxCLL),
            'MaxFALL': levels(hdr.maxFALL),
            'Mastering primaries': rgb(master?.chromaticities),
            'Mastering white point': coordinates(master?.whitePoint),
            'Mastering luminance': master && `${master.minLuminance} – ${levels(master.maxLuminance)}`,
            'Tone mapping': hdr.toneMapping,
            'Preview tone mapping': meta.preview === 'reinhard-srgb' ? 'Reinhard · sRGB' : null,
            'Intensity target': levels(tone?.intensityTarget),
            'Minimum luminance': levels(tone?.minNits),
            'Linear below': tone && `${tone.linearBelow} ${tone.relativeToMaxDisplay ? '(relative to display peak)' : 'cd/m²'}`
        });
        this.colors.hidden = !this.colors.querySelector('dt');
        // A PNG without an embedded profile can still have an explicit color declaration.
        const conflict = format === 'png' && !iccProfileSize &&
            (color.cicp ? 'cICP' : color.renderingIntent != null && 'sRGB');
        const notice = this.profiles.querySelector('.conflict');
        notice.hidden = !conflict;
        notice.textContent = conflict ? `This PNG declares ${conflict}. Assigning an ICC profile would conflict with it.` : '';
        this.canWriteICC = canWriteICC && !conflict;
        this.profiles.hidden = !canWriteICC && !iccProfileSize;
        this.profiles.querySelector('span').textContent = iccProfileSize
            ? [color.iccProfileName, `${iccProfileSize.toLocaleString()} bytes`].filter(Boolean).join(' · ')
            : 'None embedded';
        this.profiles.querySelector('.assignment').hidden = !this.canWriteICC;
        this.profiles.querySelector('.profile-help').hidden = !this.canWriteICC;
        this.profiles.querySelector('[data-icc=extract]').hidden = !iccProfileSize;
        this.profiles.querySelector('[data-icc=remove]').hidden = !canWriteICC || !iccProfileSize;
        this.profiles.querySelector('[data-icc=set]').textContent = iccProfileSize
            ? 'Save with replacement' : 'Save copy with profile';
    }

    saveResult({ bytes, mimeType, extension }, action) {
        this.downloadURL = URL.createObjectURL(new Blob([bytes], { type: mimeType }));
        this.download.href = this.downloadURL;
        const suffix = action === 'set' ? '-profiled' : action === 'remove' ? '-untagged' : '';
        this.download.download = downloadName(this.sourceName, extension, suffix);
        this.download.textContent = `Download ${this.download.download}`;
        this.download.hidden = false;
        this.download.click();
        this.setStatus('File ready.');
    }
}

if (!customElements.get('picsetgo-converter')) {
    customElements.define('picsetgo-converter', PicsetgoConverter);
}
