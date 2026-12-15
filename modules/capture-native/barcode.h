#pragma once
#include "ocr/OcrEngine.h"

namespace winone::capture {
std::vector<tools3000::ocr::OcrQrResult> readBarcodes(const cv::Mat &image, bool thorough = false);
}
