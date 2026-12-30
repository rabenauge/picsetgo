const template = document.createElement('template');
template.innerHTML = `
    <link rel="stylesheet">
    <label class="file-label">Open image
        <input type="file" multiple disabled aria-describedby="palette-help">
        <small id="palette-help">For indexed textures, select the image and its companion palette together.</small>
    </label>
    <label><input type="checkbox" name="auto-orient"> Apply EXIF orientation to previews and single exports</label>
    <p role="status" aria-live="polite"></p>
    <section hidden aria-label="Source image">
        <header><h2></h2><p class="summary"></p></header>
        <div class="collection" hidden>
            <label>Image entry<select name="entry"></select></label>
            <button type="button" class="archive">Save all as PNGs in ZIP</button>
            <small>ZIP contains one PNG per entry without optional source metadata.</small>
        </div>
        <img alt="Source image preview">
        <p class="import-summary" hidden></p>
        <ul aria-label="Image warnings" hidden></ul>
        <details class="retro-panel" hidden>
            <summary>Retro graphics <span></span></summary>
            <dl></dl>
            <div class="palette">
                <div class="palette-heading">
                    <h3 class="palette-count"></h3>
                    <button class="reset" type="button">Reset palette</button>
                </div>
                <div class="swatches" role="group" aria-label="Palette registers"></div>
                <output aria-live="off"></output>
            </div>
            <div class="cycles"></div>
        </details>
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
            <small class="profile-help">Profile changes download a copy in the original format. Pixel values stay unchanged. Reopen that copy to convert it with the new profile.</small>
        </details>
        <label>Compare original file metadata with another image
            <input type="file" name="compare">
        </label>
        <details class="raw"><summary>Source metadata</summary><table><tbody></tbody></table></details>
        <form>
            <label>Save as
                <select name="format" disabled></select>
            </label>
            <label data-format="jpeg" hidden>Quality (1–100)
                <input name="quality" type="number" min="1" max="100" step="1" value="75" required>
            </label>
            <label data-format="webp" hidden>WebP compression
                <select name="webpMode">
                    <option value="lossless">Lossless</option>
                    <option value="fast">Lossless (fast, possibly larger file)</option>
                    <option value="low-memory">Lossless (low memory, possibly larger file)</option>
                    <option value="lossy">Lossy</option>
                </select>
            </label>
            <label data-format="webp" hidden>Quality (1–100)
                <input name="webpQuality" type="number" min="1" max="100" step="1" value="75" required>
            </label>
            <label data-format="png" hidden>Compression
                <select name="compression"><option value="0">Default</option><option value="-2">Fast</option>
                    <option value="-3">Maximum</option><option value="-1">None</option></select>
            </label>
            <label data-format="fits" hidden>FITS sample type
                <select name="fitsBitpix">
                    <option value="0">Auto (native FITS/XISF or 16-bit)</option>
                    <option value="8">8-bit integer</option><option value="16">16-bit integer</option>
                    <option value="32">32-bit integer</option><option value="64">64-bit integer</option>
                    <option value="-32">32-bit float</option><option value="-64">64-bit float</option>
                </select>
            </label>
            <label data-format="tga" hidden>TGA compression
                <select name="tgaRLE"><option value="0">None</option><option value="1">RLE</option></select>
            </label>
            ${['dds', 'gnf'].map(format => `<label data-format="${format}" hidden>${format.toUpperCase()} compression
                <select name="${format}Compression">
                    <option value="rgba8">None (RGBA8)</option>
                    <option value="bc1">BC1 (binary alpha)</option>
                    <option value="bc2">BC2 (4-bit alpha)</option>
                    <option value="bc3">BC3 (interpolated alpha)</option>
                    <option value="bc4">BC4 (red only)</option>
                    <option value="bc5">BC5 (red and green)</option>
                    <option value="bc6h">BC6H (unsigned HDR RGB)</option>
                    <option value="bc6h-sf16">BC6H (signed HDR RGB)</option>
                    <option value="bc7">BC7 (RGBA)</option>
                </select>
            </label>
            <label data-format="${format}" hidden>Additional mip levels
                <input name="${format}Mipmaps" type="number" min="0" max="14" step="1" value="0">
            </label>`).join('')}
            <label data-format="bntx" hidden>Additional mip levels
                <input name="bntxMipmaps" type="number" min="0" max="14" step="1" value="0">
            </label>
            <label data-format="ktx2" hidden>Texture compression
                <select name="ktx2Compression"><option value="0">Uncompressed RGBA8</option>
                    <option value="2">PVRTC2 · 2 bpp</option><option value="4">PVRTC2 · 4 bpp</option></select>
            </label>
            <label data-format="tim" hidden>Color depth
                <select name="depth"><option value="4">4-bit indexed</option><option value="8">8-bit indexed</option>
                    <option value="16" selected>16-bit RGB555</option><option value="24">24-bit RGB</option></select>
            </label>
            <div class="policy">
                <label>Metadata policy
                    <select name="policy" aria-describedby="policy-help">
                        <option value="preserve">Preserve compatible metadata</option>
                        <option value="privacy">Privacy</option>
                        <option value="none">None</option>
                        <option value="descriptive">Descriptive</option>
                        <option value="technical">Technical</option>
                        <option value="copyright-only">Copyright only</option>
                        <option value="custom">Choose fields</option>
                        <option value="strict">Strict</option>
                    </select>
                </label>
                <small id="policy-help"></small>
                <fieldset hidden>
                    <legend>Fields to keep</legend>
                    <div class="field-options"></div>
                </fieldset>
                <label class="strict"><input name="strict" type="checkbox"> Stop if selected metadata cannot be saved</label>
            </div>
            <label>Pixel comparison
                <select name="pixelCheck" aria-describedby="pixel-help">
                    <option value="off">Off</option>
                    <option value="report">Report changes</option>
                    <option value="strict">Require identical pixels</option>
                </select>
                <small id="pixel-help">Reopens the export to check colors, transparency and frames. Uses extra memory.</small>
            </label>
            <button type="submit" disabled>Review export</button>
        </form>
        <div class="review" hidden>
            <h3></h3>
            <p class="pixel-summary" hidden></p>
            <p class="review-summary"></p>
            <ul aria-label="Export warnings" hidden></ul>
            <div class="comparison">
                <table aria-label="Metadata comparison">
                    <thead><tr><th scope="col">Metadata</th><th scope="col">Original</th><th scope="col">Output</th></tr></thead>
                    <tbody></tbody>
                </table>
            </div>
            <button type="button" class="more" hidden>Show more fields</button>
        </div>
        <a download hidden></a>
    </section>
`;
template.content.querySelector('link').href = new URL('./picsetgo-converter.css', import.meta.url);

const policyHelp = {
    preserve: 'Includes compatible ICC profiles, GPS coordinates and camera serial numbers. Review before sharing.',
    privacy: 'Keeps title, copyright, pixel aspect ratio and density. Check retained text for identifying details.',
    none: 'Omits optional source metadata. The encoder may add required image or playback information.',
    descriptive: 'Keeps text, credits, contacts and rights. These may identify people.',
    technical: 'Keeps compatible ICC profiles, resolution, pixel geometry and capture settings.',
    'copyright-only': 'Keeps the copyright notice only.',
    custom: 'Choose one or more fields from the original. Selections apply to all frames. ICC profiles are excluded.',
    strict: 'Preserves all fields, including GPS and serial numbers. Stops if a field or ICC profile cannot be saved. Playback changes are warnings.'
};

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

// Preview one declaration at a time against the stored palette. DRNG uses
// virtual cells, some literal and some mapped back to hardware registers.
function cycleWheel(cycle, palette) {
    const { low, high, cells, active, ticks, timeBase } = cycle;
    if (!active || !ticks || !timeBase || low >= high || high > 255) return null;
    const size = high - low + 1;
    if (!cells) {
        if (high >= palette.length || cycle.source === 'DRNG') return null;
        return {
            colors: palette.slice(low, high + 1),
            targets: Array.from({ length: size }, (_, i) => [low + i, i])
        };
    }
    const colors = new Array(size);
    const targets = [];
    for (const { cell, register, color } of cells) {
        const pos = cell - low;
        if (pos < 0 || pos >= size || colors[pos]) return null;
        if (register != null) {
            if (!palette[register]) return null;
            targets.push([register, pos]);
            colors[pos] = palette[register];
        } else {
            colors[pos] = color;
        }
    }
    if (!targets.length) return null;
    // Interpolate across gaps including the wrap from the last cell to the first.
    const start = targets[0][1];
    let left = start;
    for (let right = start + 1; right <= start + size; right++) {
        const b = colors[right % size];
        if (!b) continue;
        const a = colors[left % size];
        for (let i = left + 1; i < right; i++) {
            let rgb = '#';
            for (const channel of [1, 3, 5]) {
                const x = parseInt(a.slice(channel, channel + 2), 16);
                const y = parseInt(b.slice(channel, channel + 2), 16);
                const value = Math.floor((x * (right - i) + y * (i - left)) / (right - left));
                rgb += value.toString(16).padStart(2, '0');
            }
            colors[i % size] = rgb + 'ff';
        }
        left = right;
    }
    return { colors, targets };
}

class RetroPanel {
    constructor(panel) {
        this.panel = panel;
        this.grid = panel.querySelector('.swatches');
        this.grid.addEventListener('keydown', event => {
            const columns = getComputedStyle(this.grid).gridTemplateColumns.split(' ').length;
            const i = this.selected;
            const next = {
                ArrowLeft: i - 1, ArrowRight: i + 1, ArrowUp: i - columns, ArrowDown: i + columns,
                Home: 0, End: this.buttons.length - 1
            }[event.key];
            if (next == null) return;
            event.preventDefault();
            const button = this.buttons[next];
            if (button) {
                button.click();
                button.focus();
            }
        });
        this.readout = panel.querySelector('output');
        this.cycles = panel.querySelector('.cycles');
        this.reset = panel.querySelector('.reset');
        this.reset.onclick = () => this.restore();
        panel.addEventListener('toggle', () => {
            if (!panel.open) this.pause();
        });
    }

    clear() {
        this.pause();
        this.panel.hidden = true;
        this.grid.replaceChildren();
        this.buttons = [];
        this.cycles.replaceChildren();
        this.readout.textContent = '';
        this.current = this.data = null;
    }

    show(r) {
        this.clear();
        if (!r) return;
        this.data = r;
        const palette = r.palette || [];
        const dims = (w, h) => w && h && `${w} × ${h} px`;
        const counts = obj => obj && Object.entries(obj).map(([id, n]) => `${id} × ${n}`).join(' · ');
        const hex = n => n == null ? null : '0x' + n.toString(16).toUpperCase().padStart(8, '0');
        const mask = ['None', 'Mask plane', 'Transparent index', 'Lasso'];
        this.panel.querySelector('summary span').textContent =
            [r.platform, r.chipset, r.colorModel, r.paletteSize && `${r.paletteSize} colors`].filter(Boolean).join(' · ');
        showFields(this.panel.querySelector('dl'), {
            'Display': [r.hardware, r.displayMode, r.videoStandard, r.interlaced == null ? '' :
                r.interlaced ? 'Interlaced' : 'Non-interlaced'].filter(Boolean).join(' · '),
            'Mode ID': hex(r.modeID),
            'Native raster': dims(r.nativeWidth, r.nativeHeight),
            'Page': dims(r.pageWidth, r.pageHeight),
            'Cell size': dims(r.cellWidth, r.cellHeight),
            'Load address': hex(r.loadAddress),
            'Border color': r.borderColor,
            'Background color': r.backgroundColor,
            'Bitplanes': r.bitplanes,
            'Pixel aspect ratio': r.pixelAspectRatio?.toLocaleString('en', { maximumFractionDigits: 5 }),
            'Masking': mask[r.masking] ?? r.masking,
            'Transparent index': r.transparentIndex,
            'Hotspot (x, y)': r.hotspot && `${r.hotspot.x}, ${r.hotspot.y}`,
            'Frames': r.frameCount,
            'Deluxe Paint': r.dpan && `Version ${r.dpan.version} · ${r.dpan.frameCount} declared frames · flags ${hex(r.dpan.flags)}`,
            'Palette rows': counts(r.scanlineRows),
            'Components': counts(r.componentCounts)
        });
        this.panel.hidden = false;
        this.panel.querySelector('.palette').hidden = !palette.length;
        this.panel.querySelector('.palette-count').textContent =
            palette.length < r.paletteSize ? `First ${palette.length} of ${r.paletteSize} registers` : `${palette.length} registers`;
        this.selected = 0;
        this.grid.style.setProperty('--registers', palette.length);
        this.buttons = palette.map((_, i) => {
            const button = document.createElement('button');
            button.type = 'button';
            button.textContent = i;
            button.tabIndex = i === 0 ? 0 : -1;
            button.setAttribute('aria-pressed', i === 0);
            button.onclick = () => {
                const previous = this.buttons[this.selected];
                previous.tabIndex = -1;
                previous.setAttribute('aria-pressed', false);
                this.selected = i;
                button.tabIndex = 0;
                button.setAttribute('aria-pressed', true);
                this.paint();
            };
            this.grid.append(button);
            return button;
        });
        const cycles = r.colorCycling || [];
        this.cycles.hidden = !cycles.length;
        this.reset.hidden = true;
        if (cycles.length) {
            const heading = document.createElement('h3');
            heading.textContent = `Color cycling · ${r.activeCycles || 0} of ${r.cycleCount} active`;
            this.cycles.append(heading);
            if (cycles.length < r.cycleCount) {
                this.cycles.append(`Showing the first ${cycles.length} declarations.`);
            }
        }
        for (const c of cycles) {
            const row = document.createElement('div');
            const label = document.createElement('span');
            const wheel = cycleWheel(c, palette);
            const name = `${c.source} · ${c.low}–${c.high}`;
            const direction = c.reverse ? 'Reverse' : 'Forward';
            const timing = c.timeBase ? ` · ${c.ticks}/${c.timeBase} s per step` : '';
            label.textContent = name + ' · ' + direction + timing;
            row.append(label);
            if (wheel) {
                this.reset.hidden = false;
                const play = document.createElement('button');
                const step = document.createElement('button');
                play.type = step.type = 'button';
                play.className = 'play';
                play.textContent = 'Play';
                step.className = 'step';
                step.textContent = 'Step';
                step.setAttribute('aria-label', 'Step ' + name);
                row.setAttribute('role', 'group');
                row.setAttribute('aria-label', name);
                const preview = { ...wheel, play, reverse: c.reverse, delay: 1000 * c.ticks / c.timeBase };
                play.onclick = () => this.toggle(preview);
                step.onclick = () => {
                    this.pause();
                    this.position = this.current === preview ? this.position + 1 : 1;
                    this.current = preview;
                    this.paint();
                };
                row.append(play, step);
            } else {
                label.textContent += c.active ? ' · Preview unavailable' : ' · Inactive';
            }
            this.cycles.append(row);
        }
        this.restore();
    }

    pause() {
        if (this.frame != null) cancelAnimationFrame(this.frame);
        this.frame = null;
        if (this.current) this.current.play.textContent = 'Play';
    }

    restore() {
        this.pause();
        this.current = null;
        this.position = 0;
        this.paint();
    }

    toggle(preview) {
        const playing = this.frame != null && this.current === preview;
        this.pause();
        if (playing) return;
        if (this.current !== preview) this.position = 0;
        this.current = preview;
        this.paint();
        preview.play.textContent = 'Pause';
        const start = performance.now();
        const initial = this.position;
        const tick = now => {
            const position = initial + Math.floor(Math.max(0, now - start) / preview.delay);
            if (position !== this.position) {
                this.position = position;
                this.paint();
            }
            this.frame = requestAnimationFrame(tick);
        };
        this.frame = requestAnimationFrame(tick);
    }

    paint() {
        const colors = this.data.palette?.slice();
        if (!colors?.length) return;
        if (this.current) {
            const { targets, colors: wheel, reverse } = this.current;
            const size = wheel.length;
            const offset = size + (reverse ? 1 : -1) * (this.position % size);
            for (const [reg, cell] of targets) colors[reg] = wheel[(cell + offset) % size];
        }
        this.reset.disabled = !this.current;
        for (const [i, button] of this.buttons.entries()) {
            const hex = colors[i].slice(0, 7);
            if (button.dataset.color !== hex) {
                button.dataset.color = hex;
                button.style.backgroundColor = hex;
                const rgb = parseInt(hex.slice(1), 16);
                const luma = (rgb >> 16) * 299 + ((rgb >> 8) & 255) * 587 + (rgb & 255) * 114;
                button.style.color = luma > 125000 ? '#000' : '#fff';
                button.title = `Register ${i} · ${hex}`;
                button.setAttribute('aria-label', button.title);
            }
            if (i === this.selected) {
                const stored = this.data.palette[i].slice(0, 7);
                const value = this.data.colorRegisters?.[i]?.value;
                const rgb = value == null ? '' : this.data.platform === 'Atari ST' ?
                    ` · ST word 0x${value.toString(16).padStart(4, '0')}` : ` · RGB ${value >> 16}, ${(value >> 8) & 255}, ${value & 255}`;
                const text = `Register ${i} · ${stored}` + (this.current ? ` → ${hex}` : rgb);
                if (this.readout.textContent !== text) this.readout.textContent = text;
            }
        }
    }
}

export class PicsetgoConverter extends HTMLElement {
    constructor() {
        super();
        const root = this.attachShadow({ mode: 'open' });
        root.append(template.content.cloneNode(true));
        this.file = root.querySelector('input');
        this.autoOrient = root.querySelector('[name=auto-orient]');
        this.autoOrient.addEventListener('change', () => {
            if (this.entry.value !== '' && !this.collection.hidden) this.entry.dispatchEvent(new Event('change'));
            else if (this.file.files.length) this.open();
        });
        this.compare = root.querySelector('[name=compare]');
        this.compare.addEventListener('change', () => this.compareFiles());
        this.format = root.querySelector('[name=format]');
        this.collection = root.querySelector('.collection');
        this.entry = root.querySelector('[name=entry]');
        this.archive = root.querySelector('.archive');
        this.entry.addEventListener('change', () => {
            if (this.entry.value === '') return this.open();
            this.clearDownload();
            this.setBusy(true);
            this.setStatus('Opening entry…');
            this.worker.postMessage({ type: 'entry', autoOrient: this.autoOrient.checked, id: ++this.requestId, index: Number(this.entry.value) });
        });
        this.archive.addEventListener('click', () => {
            this.clearDownload();
            this.setBusy(true);
            this.setStatus('Preparing archive…');
            this.worker.postMessage({ type: 'exportAll', id: ++this.requestId, format: 'png' });
        });
        this.submit = root.querySelector('button[type=submit]');
        this.retro = new RetroPanel(root.querySelector('.retro-panel'));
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
        this.policy = this.form.elements.policy;
        this.strict = this.form.elements.strict;
        this.pixelCheck = this.form.elements.pixelCheck;
        this.choices = this.form.querySelector('fieldset');
        this.review = root.querySelector('.review');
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
                setting = webpMode.value === 'lossy' ? webpQuality.valueAsNumber :
                    webpMode.value === 'low-memory' ? -1 : webpMode.value === 'fast' ? -2 : 0;
            } else if (format === 'dds' || format === 'gnf') {
                setting = {
                    compression: this.form.elements[format + 'Compression'].value,
                    mipmaps: this.form.elements[format + 'Mipmaps'].valueAsNumber,
                };
            } else {
                const control = this.settings.find(label => label.dataset.format === (format === 'apng' ? 'png' : format))?.control;
                if (control) setting = Number(control.value);
            }
            this.clearDownload();
            const transfer = { policy: this.policy.value, strict: this.strict.checked && !this.strict.disabled };
            if (this.pixelCheck.value !== 'off') transfer.pixelReport = true;
            if (this.pixelCheck.value === 'strict') transfer.strictPixels = true;
            if (transfer.policy === 'custom') {
                transfer.fields = [...this.choices.querySelectorAll(':checked')].map(input => input.value);
            }
            this.setBusy(true);
            this.setStatus('Preparing export…');
            this.worker.postMessage({ type: 'export', id: ++this.requestId, format, setting, transfer });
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
                    if (data.type === 'error') {
                        this.entry.value = this.selectedEntry ?? '';
                        if (data.transfer) this.showReview(data.transfer, null, data.pixelReport);
                        this.setStatus(data.error, true);
                    }
                    if (data.type === 'open' || data.type === 'entry') this.showSource(data.result);
                    if (data.type === 'metadataDiff') {
                        this.showReview({}, { metadataDiff: data.result, compareName: this.compareName });
                        this.setStatus('');
                    }
                    if (data.type === 'exportAll') this.saveResult(data.result, 'archive');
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
        const locked = disabled || this.form.hidden;
        const policy = this.policy.value;
        this.compare.disabled = disabled || !this.original || this.selectedEntry !== '';
        this.autoOrient.disabled = this.entry.disabled = this.archive.disabled = disabled;
        this.format.disabled = this.policy.disabled = this.pixelCheck.disabled = locked;
        this.form.querySelector('#policy-help').textContent = policyHelp[policy];
        this.choices.hidden = policy !== 'custom';
        this.choices.disabled = locked || this.choices.hidden;
        this.strict.parentElement.hidden = policy === 'strict' || policy === 'none';
        this.strict.disabled = locked || this.strict.parentElement.hidden;
        this.submit.disabled = locked || (policy === 'custom' && !this.choices.querySelector(':checked'));
        this.profileFile.disabled = disabled || !this.canWriteICC;
        for (const button of this.profileButtons) {
            button.disabled = disabled || button.hidden ||
                (button.dataset.icc === 'set' && (!this.canWriteICC || !this.profileFile.files.length));
        }
        for (const label of this.settings) {
            label.hidden = label.dataset.format !== (this.format.value === 'apng' ? 'png' : this.format.value) ||
                (label.control.name === 'webpQuality' && this.form.elements.webpMode.value !== 'lossy');
            label.control.disabled = label.hidden || locked;
        }
    }

    setStatus(message, error = false) {
        // Keep feedback near the active controls, outside collapsible panels.
        const anchor = this.result.hidden ? this.result : this.form.hidden ? this.profiles : this.review;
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
            this.sourceFile = files[source];
            this.sourceName = this.sourceFile.name;
            this.worker.postMessage({ type: 'open', autoOrient: this.autoOrient.checked, id, buffer: buffers[source], palette }, buffers);
        } catch (error) {
            if (this.requestId !== id) return;
            this.setBusy(false);
            this.setStatus(error.message, true);
        }
    }

    async compareFiles() {
        const file = this.compare.files[0];
        if (!file) return;
        this.compare.value = '';
        this.clearDownload();
        if (!file.size || file.size > this.maxInputBytes) {
            this.setStatus(`Choose a nonempty image up to ${this.maxInputBytes / (1024 * 1024)} MiB.`, true);
            return;
        }
        const id = ++this.requestId;
        this.compareName = file.name;
        this.setBusy(true);
        this.setStatus('Comparing metadata…');
        try {
            const [buffer, other] = await Promise.all([this.sourceFile.arrayBuffer(), file.arrayBuffer()]);
            if (id !== this.requestId) return;
            this.worker.postMessage({ type: 'metadataDiff', id, buffer, other }, [buffer, other]);
        } catch (error) {
            if (id !== this.requestId) return;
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
        this.review.hidden = true;
        this.review.querySelector('tbody').replaceChildren();
        this.review.querySelector('ul').replaceChildren();
        this.review.querySelector('.more').onclick = null;
        this.download.removeAttribute('href');
        this.download.hidden = true;
        if (this.downloadURL) URL.revokeObjectURL(this.downloadURL);
        this.downloadURL = null;
    }

    clearResult() {
        this.sourceFile = null;
        this.collection.hidden = true;
        this.selectedEntry = '';
        this.entry.replaceChildren();
        this.clearPreview();
    }

    clearPreview() {
        this.clearDownload();
        this.original = null;
        this.choices.querySelector('.field-options').replaceChildren();
        this.preview.removeAttribute('src');
        if (this.previewURL) URL.revokeObjectURL(this.previewURL);
        this.previewURL = null;
        this.retro.clear();
        this.profileFile.value = '';
        this.canWriteICC = false;
        this.profiles.hidden = this.colors.hidden = true;
        this.metadata.replaceChildren();
        this.warnings.replaceChildren();
        this.result.hidden = true;
    }

    showSource({ bytes, mimeType, format, metadata, previewError, entries, entry, importReport }) {
        this.clearPreview();
        if (entries?.length > 1 || entries?.[0]?.kind === 'frame') {
            const choices = document.createDocumentFragment();
            choices.append(new Option('Default view', ''));
            for (const item of entries) {
                const label = item.kind === 'page' ? `Page ${item.index + 1}` : `${item.index} · ${item.kind}`;
                const layer = item.format === 'bntx' ? 'layer ' + (item.layer ?? 0) : '';
                const texture = 'texture ' + (item.sourceIndex ?? 0);
                const surface = item.format === 'gnf' ? texture + ' · face ' + (item.layer ?? 0)
                    : ['ctpk', 'gtx', 'gxt', 'xtx'].includes(item.format) ? texture : layer;
                const details = [label, item.name, surface, item.level ? 'level ' + item.level : '',
                    item.width ? item.width + ' × ' + item.height : ''].filter(Boolean).join(' · ');
                choices.append(new Option(details, String(item.index)));
            }
            this.entry.replaceChildren(choices);
            this.collection.hidden = false;
        }
        this.selectedEntry = entry ? String(entry.index) : '';
        this.entry.value = this.selectedEntry;
        this.original = metadata.normalized;
        this.policy.value = 'preserve';
        this.strict.checked = false;
        const choices = this.choices.querySelector('.field-options');
        const names = new Set(Object.keys(this.original?.fields || {}));
        this.original?.frameFields?.forEach(fields => Object.keys(fields || {}).forEach(key => names.add(key)));
        if (this.original?.dpi) names.add('dpi');
        for (const name of [...names].sort()) {
            const label = document.createElement('label');
            const input = document.createElement('input');
            input.type = 'checkbox';
            input.name = 'fields';
            input.value = name;
            label.append(input, name);
            choices.append(label);
        }
        if (!names.size) choices.textContent = 'No selectable fields were found in this source.';
        this.form.hidden = this.preview.hidden = !bytes;
        if (bytes) {
            this.previewURL = URL.createObjectURL(new Blob([bytes], { type: mimeType }));
            this.preview.src = this.previewURL;
        }
        const imported = this.result.querySelector('.import-summary');
        imported.hidden = !importReport;
        imported.dataset.status = importReport?.status || '';
        imported.textContent = importReport?.summary || '';
        this.showColor(metadata);
        this.retro.show(metadata.retro);
        this.result.querySelector('h2').textContent = this.sourceName;
        const { format: sourceFormat, width, height, meta, warnings } = metadata;
        const iffFormats = ['ilbm', 'acbm', 'rgb8', 'rgbn', 'deep', 'anim'];
        const info = iffFormats.includes(sourceFormat) ? ['Amiga IFF', sourceFormat.toUpperCase()] : [sourceFormat.toUpperCase()];
        if (meta.variant && typeof meta.variant === 'string') info.push(meta.variant);
        const { pageIndex, pageCount, dpi } = this.original || {};
        if ((entry ?? entries?.[0])?.kind === 'page' && pageCount && pageIndex != null) {
            info.push(`Page ${pageIndex + 1} of ${pageCount}`);
        }
        if (width && height) info.push(`${width} × ${height} px`);
        if (sourceFormat === 'jpegls') {
            info.push('JPEG-LS', `${meta.bitsPerChannel}-bit`, meta.channels === 1 ? 'Grayscale' : 'RGB');
            const near = meta.jpegls?.Near;
            if (near != null) info.push(near === 0 ? 'Lossless' : `NEAR=${near}`);
        }
        if (sourceFormat === 'sct') {
            info.push('Scitex CT', '8-bit', { 1: 'Grayscale', 3: 'RGB', 4: 'CMYK' }[meta.channels]);
        }
        if (sourceFormat === 'pxr' && this.original?.pxr) {
            const { storage, tileWidth, tileHeight } = this.original.pxr;
            info.push('Pixar Raster', `${meta.bitsPerChannel}-bit`, storage < 2 ? 'RLE' : 'Raw');
            if (tileWidth < width || tileHeight < height) info.push(`${tileWidth} × ${tileHeight} tiles`);
        }
        if (sourceFormat === 'fits' && this.original?.fits) {
            const { hdu, bitpix } = this.original.fits;
            info.push(`HDU ${hdu}`, `BITPIX ${bitpix}`);
        }
        if (sourceFormat === 'xisf' && this.original?.xisf) {
            const { id, sampleFormat, colorSpace } = this.original.xisf;
            if (id) info.push(id);
            info.push(sampleFormat, colorSpace);
        }
        if (sourceFormat === 'ser' && this.original?.ser) {
            const { frame, frames, layout, depth, timestampUTC } = this.original.ser;
            info.push(`Frame ${frame + 1} of ${frames}`, layout, `${depth}-bit`);
            if (timestampUTC) info.push(timestampUTC);
        }
        if (sourceFormat === 'dcx') {
            if (dpi) info.push(dpi.x === dpi.y ? `${dpi.x} dpi` : `${dpi.x} × ${dpi.y} dpi`);
            if (meta.mode) info.push(meta.mode);
        } else if (sourceFormat === 'rgb8' || sourceFormat === 'rgbn') {
            info.push(sourceFormat === 'rgb8' ? '24-bit RGB' : '12-bit RGB');
        } else if (meta.planes) {
            info.push(`${meta.planes} ${meta.planes === 1 ? 'bitplane' : 'bitplanes'}`);
        }
        this.summary.textContent = info.join(' · ');
        const rows = document.createDocumentFragment();
        for (const [key, value] of Object.entries({ ...meta, ...this.original?.fields, format: sourceFormat, width, height })) {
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

    showReview(transfer, result, pixels = result?.pixelReport) {
        const panel = this.review;
        panel.hidden = false;
        panel.querySelector('thead th:last-child').textContent = result?.compareName || 'Output';
        panel.querySelector('h3').textContent = result?.compareName ? 'Metadata comparison' : result
            ? `${result.format.toUpperCase()} export · ${result.bytes.byteLength.toLocaleString()} bytes`
            : 'Export stopped';
        const summaryPixels = panel.querySelector('.pixel-summary');
        summaryPixels.hidden = !pixels;
        summaryPixels.dataset.status = pixels?.status || '';
        summaryPixels.textContent = pixels?.summary || '';
        const warnings = panel.querySelector('ul');
        const messages = [...(transfer.warnings || [])];
        for (const { frame, field, reason } of transfer.skipped || []) {
            const path = frame == null ? field : `frame[${frame}].${field}`;
            messages.push(`Skipped ${path} - ${reason}`);
        }
        for (const message of new Set(messages)) {
            const li = document.createElement('li');
            li.textContent = message;
            warnings.append(li);
        }
        warnings.hidden = !warnings.childElementCount;
        const summary = panel.querySelector('.review-summary');
        const table = panel.querySelector('.comparison');
        const more = panel.querySelector('.more');
        more.hidden = table.hidden = true;
        summary.textContent = '';
        if (!result) return;
        if (!result.metadataDiff) {
            summary.textContent = 'Metadata comparison unavailable. Both files need a metadata reader.';
            return;
        }
        const groups = { lost: [], changed: [], added: [], preserved: [] };
        for (const row of result.metadataDiff) groups[row.status].push(row);
        const { lost: omitted, changed, added, preserved: unchanged } = groups;
        const counts = [];
        if (omitted.length) counts.push(`${omitted.length} omitted`);
        if (changed.length) counts.push(`${changed.length} changed`);
        if (added.length) counts.push(`${added.length} added`);
        if (unchanged.length) counts.push(`${unchanged.length} unchanged`);
        if (transfer.copyICC) counts.push('ICC profile preserved');
        summary.textContent = counts.join(' · ') || 'No normalized metadata in either file.';
        table.hidden = !result.metadataDiff.length;
        const body = table.querySelector('tbody');
        const ordered = [...omitted, ...changed, ...added, ...unchanged];
        const showMore = () => {
            const end = Math.min(body.rows.length + 100, ordered.length);
            for (let i = body.rows.length; i < end; i++) {
                const { path, before, after } = ordered[i];
                const row = body.insertRow();
                const heading = document.createElement('th');
                heading.scope = 'row';
                heading.textContent = path === 'color.iccProfile' ? 'ICC profile' : path;
                row.append(heading);
                if (i < ordered.length - unchanged.length) row.className = 'changed';
                for (const value of [before, after]) {
                    const cell = row.insertCell();
                    if (value == null) {
                        cell.textContent = 'Absent';
                        cell.className = 'absent';
                    } else {
                        cell.textContent = Array.isArray(value) ? value.join('\n') : String(value);
                    }
                }
            }
            more.hidden = end === ordered.length;
        };
        more.onclick = showMore;
        showMore();
    }

    saveResult(result, action) {
        const { bytes, mimeType, extension } = result;
        if (!action) this.showReview(result.transfer, result);
        this.downloadURL = URL.createObjectURL(new Blob([bytes], { type: mimeType }));
        this.download.href = this.downloadURL;
        const suffix = !action && this.selectedEntry !== '' ? '-entry-' + this.selectedEntry : action === 'set' ? '-profiled' : action === 'remove' ? '-untagged' : '';
        this.download.download = downloadName(this.sourceName, extension, suffix);
        this.download.textContent = `Download ${this.download.download}`;
        this.download.hidden = false;
        if (action) this.download.click();
        this.setStatus(action ? 'File ready.' : 'Review the export below, then choose Download.');
    }
}

if (!customElements.get('picsetgo-converter')) {
    customElements.define('picsetgo-converter', PicsetgoConverter);
}
