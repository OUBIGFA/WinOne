#include "barcode.h"
#include <ReadBarcode.h>
#include <opencv2/imgproc.hpp>

namespace winone::capture {
std::vector<tools3000::ocr::OcrQrResult> readBarcodes(const cv::Mat &image, bool thorough) {
    using Format = ZXing::BarcodeFormat;
    std::vector<tools3000::ocr::OcrQrResult> results;
    if (image.empty() || image.depth() != CV_8U || image.cols < 8 || image.rows < 8) return results;
    const auto format = image.channels() == 4 ? ZXing::ImageFormat::BGRA :
                        image.channels() == 3 ? ZXing::ImageFormat::BGR : ZXing::ImageFormat::Lum;
    if (image.channels() == 2 || image.channels() > 4) return results;
    const ZXing::ImageView view(image.data, image.cols, image.rows, format, static_cast<int>(image.step[0]));
    ZXing::ReaderOptions options;
    options.formats(Format::QRCode | Format::EAN13 | Format::EAN8 | Format::UPCA | Format::UPCE |
                    Format::Code128 | Format::Code39 | Format::ITF);
    options.tryHarder(thorough).tryRotate(true).tryInvert(true);
    for (const auto &symbol : ZXing::ReadBarcodes(view, options)) {
        if (!symbol.isValid()) continue;
        tools3000::ocr::OcrQrResult code;
        code.text = symbol.text(ZXing::TextMode::Plain);
        if (code.text.empty() || code.text.find('\0') != std::string::npos) continue;
        code.format = ZXing::ToString(symbol.format());
        for (size_t index = 0; index < code.corners.size(); ++index) {
            const auto &point = symbol.position()[index];
            code.corners[index] = cv::Point2f(static_cast<float>(point.x), static_cast<float>(point.y));
        }
        code.boundingBox = cv::boundingRect(std::vector<cv::Point2f>(code.corners.begin(), code.corners.end())) &
                           cv::Rect(0, 0, image.cols, image.rows);
        if (!code.boundingBox.empty()) results.push_back(std::move(code));
    }
    return results;
}
}
