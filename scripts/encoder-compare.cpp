// One native encoder, one trusted RGBA8 input. Return the median in ns,
// a newline, then the last encoded file for independent pixel checks.
#include <QBuffer>
#include <QCoreApplication>
#include <QImageWriter>
#include <MagickWand/MagickWand.h>
#include <vips/vips.h>
#include <algorithm>
#include <chrono>
#include <iostream>
#include <string>
#include <vector>

using Clock = std::chrono::steady_clock;
using Pixels = std::vector<unsigned char>;

int main(int argc, char **argv) {
    if (argc != 7) return 1;
    QCoreApplication app(argc, argv);
    const std::string engine = argv[1], mode = argv[2];
    const int w = std::stoi(argv[3]), h = std::stoi(argv[4]), runs = std::stoi(argv[6]);
    const bool alpha = std::string(argv[5]) == "true";
    if (w <= 0 || w > 16384 || h <= 0 || h > 16384 || runs < 1) return 1;
    Pixels pixels(4LL*w*h);
    if (!std::cin.read(reinterpret_cast<char *>(pixels.data()), pixels.size())) return 1;
    if (!alpha) {
        for (int i = 0; i < w*h; ++i)
            for (int c = 0; c < 3; ++c) pixels[3*i+c] = pixels[4*i+c];
        pixels.resize(3LL*w*h);
    }
    const std::string format = mode == "webp85" ? "webp" : mode;
    const bool lossless = mode == "webp";
    if (engine == "ImageMagick") MagickWandGenesis();
    if (engine == "libvips") {
        if (VIPS_INIT(argv[0])) return 1;
        vips_cache_set_max(0);
    }
    std::vector<long long> samples;
    Pixels file;
    for (int i = 0; i <= runs; ++i) {
        auto record = [&](Clock::time_point start, const void *p, size_t n) {
            const auto dt = Clock::now() - start;
            if (i) samples.push_back(std::chrono::duration_cast<std::chrono::nanoseconds>(dt).count());
            const auto bytes = static_cast<const unsigned char *>(p);
            if (i == runs) file.assign(bytes, bytes + n);
        };
        if (engine == "Qt") {
            QImage img(pixels.data(), w, h, w*(alpha ? 4 : 3),
                       alpha ? QImage::Format_RGBA8888 : QImage::Format_RGB888);
            QBuffer buffer;
            buffer.open(QIODevice::WriteOnly);
            QImageWriter writer(&buffer, QByteArray::fromStdString(format));
            if (format != "png") writer.setQuality(lossless ? 100 : 85);
            const auto start = Clock::now();
            if (!writer.write(img)) {
                std::cerr << writer.errorString().toStdString();
                return 1;
            }
            record(start, buffer.data().constData(), buffer.size());
        } else if (engine == "libvips") {
            auto img = vips_image_new_from_memory(pixels.data(), pixels.size(), w, h,
                                                  alpha ? 4 : 3, VIPS_FORMAT_UCHAR);
            if (!img) return 1;
            auto suffix = mode == "jpeg" ? ".jpg[Q=85]" : mode == "png" ? ".png" :
                          lossless ? ".webp[lossless]" : ".webp[Q=85]";
            void *blob = nullptr;
            size_t n = 0;
            const auto start = Clock::now();
            if (vips_image_write_to_buffer(img, suffix, &blob, &n, nullptr)) {
                std::cerr << vips_error_buffer();
                return 1;
            }
            record(start, blob, n);
            g_free(blob);
            g_object_unref(img);
        } else if (engine == "ImageMagick") {
            auto wand = NewMagickWand();
            if (!MagickConstituteImage(wand, w, h, alpha ? "RGBA" : "RGB", CharPixel, pixels.data()) ||
                !MagickSetImageDepth(wand, 8) || !MagickSetImageFormat(wand, format.c_str())) return 1;
            if (lossless) MagickSetOption(wand, "webp:lossless", "true");
            else if (format != "png") MagickSetImageCompressionQuality(wand, 85);
            if (format == "png") MagickSetOption(wand, "png:color-type", alpha ? "6" : "2");
            size_t n = 0;
            const auto start = Clock::now();
            auto blob = MagickGetImageBlob(wand, &n);
            if (!blob) return 1;
            record(start, blob, n);
            MagickRelinquishMemory(blob);
            DestroyMagickWand(wand);
        } else return 1;
    }
    if (engine == "ImageMagick") MagickWandTerminus();
    if (engine == "libvips") vips_shutdown();
    if (file.empty()) return 1;
    std::sort(samples.begin(), samples.end());
    std::cout << samples[runs/2] << '\n';
    std::cout.write(reinterpret_cast<const char *>(file.data()), file.size());
}
