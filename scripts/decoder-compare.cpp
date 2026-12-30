// Persistent, single-engine worker for internal/decodercompare.
// Protocol: decimal byte count + LF, then encoded bytes. One line per response.
// Neither the pipe nor validation of the warm-up image is timed.
#include <QBuffer>
#include <QCoreApplication>
#include <QImageReader>
#include <MagickWand/MagickWand.h>
#include <vips/vips.h>
#include <algorithm>
#include <chrono>
#include <iostream>
#include <memory>
#include <string>
#include <vector>

using Clock = std::chrono::steady_clock;
using Pixels = std::vector<unsigned char>;

struct Result {
    int width = 0, height = 0;
    std::string loader;
    Pixels pixels;
    std::string error = "decode";
};

static long long elapsed(Clock::time_point start) {
    return std::chrono::duration_cast<std::chrono::nanoseconds>(Clock::now() - start).count();
}

// The same grid and premultiplied RGBA8 convention as in the Go driver.
template<class ReadPixel>
void sample(Result &r, ReadPixel read) {
    if (r.width <= 0 || r.height <= 0) return;
    r.error = "sample";
    for (int j = 0; j < 16; ++j) {
        for (int i = 0; i < 16; ++i) {
            unsigned char rgba[4];
            if (!read((2LL*i+1)*r.width/32, (2LL*j+1)*r.height/32, rgba)) return;
            for (int k = 0; k < 3; ++k)
                r.pixels.push_back((rgba[k]*rgba[3]+127)/255);
            r.pixels.push_back(rgba[3]);
        }
    }
    r.error.clear();
}

static long long qt(QByteArray &bytes, Result *r) {
    const auto start = Clock::now();
    QBuffer buffer(&bytes);
    buffer.open(QIODevice::ReadOnly);
    QImageReader reader(&buffer);
    QImage image = reader.read();
    const auto ns = elapsed(start);
    if (image.isNull()) return 0;
    if (r) {
        r->width = image.width();
        r->height = image.height();
        buffer.seek(0);
        r->loader = QImageReader::imageFormat(&buffer).toStdString();
        sample(*r, [&](int x, int y, unsigned char *p) {
            QColor c = image.pixelColor(x, y);
            p[0] = c.red(); p[1] = c.green(); p[2] = c.blue(); p[3] = c.alpha();
            return c.isValid();
        });
    }
    return ns;
}

static long long magick(QByteArray &bytes, Result *r) {
    const auto start = Clock::now();
    std::unique_ptr<MagickWand, decltype(&DestroyMagickWand)> wand(NewMagickWand(), DestroyMagickWand);
    if (!MagickReadImageBlob(wand.get(), bytes.constData(), bytes.size())) return 0;
    const auto ns = elapsed(start);
    if (r) {
        MagickSetFirstIterator(wand.get());
        char *format = MagickGetImageFormat(wand.get());
        if (format) { r->loader = format; MagickRelinquishMemory(format); }
        r->width = MagickGetImageWidth(wand.get());
        r->height = MagickGetImageHeight(wand.get());
        if (MagickGetNumberImages(wand.get()) != 1) {
            r->error = "multi";
            return 0;
        }
        sample(*r, [&](int x, int y, unsigned char *p) {
            return MagickExportImagePixels(wand.get(), x, y, 1, 1, "RGBA", CharPixel, p);
        });
    }
    return ns;
}

using VImage = std::unique_ptr<VipsImage, decltype(&g_object_unref)>;

static long long vips(QByteArray &bytes, Result *r) {
    vips_error_clear();
    const auto start = Clock::now();
    VImage source(vips_image_new_from_buffer(bytes.constData(), bytes.size(), "", nullptr), g_object_unref);
    if (!source) return 0;
    // Loading the header alone would leave the bulk of the work unevaluated.
    VImage image(vips_image_copy_memory(source.get()), g_object_unref);
    const auto ns = elapsed(start);
    if (!image) return 0;
    if (r) {
        r->width = image->Xsize;
        r->height = image->Ysize;
        if (const char *loader = vips_foreign_find_load_buffer(bytes.constData(), bytes.size()))
            r->loader = loader;
        if (vips_image_get_page_height(image.get()) != image->Ysize) {
            r->error = "multi";
            return 0;
        }
        r->error = "sample";
        VipsImage *converted = nullptr;
        if (vips_colourspace(image.get(), &converted, VIPS_INTERPRETATION_sRGB, nullptr)) return 0;
        VImage rgb(converted, g_object_unref);
        const auto *pixels = static_cast<const unsigned char *>(vips_image_get_data(rgb.get()));
        if (!pixels || rgb->BandFmt != VIPS_FORMAT_UCHAR || rgb->Bands < 3 || rgb->Bands > 4) return 0;
        sample(*r, [&](int x, int y, unsigned char *p) {
            const auto *src = pixels + (size_t(y)*rgb->Xsize+x)*rgb->Bands;
            std::copy_n(src, 3, p);
            p[3] = rgb->Bands == 4 ? src[3] : 255;
            return true;
        });
    }
    return ns;
}

int main(int argc, char **argv) {
    if (argc != 3) return 2;
    const std::string engine = argv[1];
    const int runs = std::stoi(argv[2]);
    if (runs < 1 || runs > 999 || !(runs & 1)) return 2;
    std::unique_ptr<QCoreApplication> app;
    auto decode = qt;
    if (engine == "qt") {
        app = std::make_unique<QCoreApplication>(argc, argv);
        std::cout << qVersion();
    } else if (engine == "magick") {
        MagickWandGenesis();
        MagickSetResourceLimit(ThreadResource, 1);
        decode = magick;
        std::cout << MagickGetVersion(nullptr);
    } else if (engine == "vips") {
        if (VIPS_INIT(argv[0])) return 1;
        vips_cache_set_max(0);
        vips_concurrency_set(1);
        decode = vips;
        std::cout << vips_version_string();
    } else return 2;
    std::cout << std::endl;
    int size;
    while (std::cin >> size && std::cin.get() == '\n') {
        if (size <= 0 || size > (64 << 20)) return 2;
        QByteArray bytes(size, Qt::Uninitialized);
        if (!std::cin.read(bytes.data(), size)) return 2;
        Result result;
        std::vector<long long> times;
        decode(bytes, &result);
        for (int i = 0; result.error.empty() && i < runs; ++i) {
            const auto ns = decode(bytes, nullptr);
            if (ns <= 0) result.error = "repeat";
            times.push_back(ns);
        }
        if (!result.error.empty()) {
            std::cout << result.error << std::endl;
            continue;
        }
        std::sort(times.begin(), times.end());
        std::cout << "ok " << result.width << ' ' << result.height << ' '
                  << times[runs/2] << ' ' << (result.loader.empty() ? "-" : result.loader) << ' ';
        for (auto v : result.pixels)
            std::cout << "0123456789abcdef"[v >> 4] << "0123456789abcdef"[v & 15];
        std::cout << std::endl;
    }
    if (engine == "vips") vips_shutdown();
    if (engine == "magick") MagickWandTerminus();
}
