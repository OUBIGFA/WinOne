#pragma once
#include <opencv2/imgcodecs.hpp>
#include <opencv2/imgproc.hpp>
#include <filesystem>
#include <fstream>

namespace winone::capture {
inline cv::Animation decodePinAnimation(const std::vector<uchar> &bytes) {
    cv::Animation first;
    if (bytes.empty() || !cv::imdecodeanimation(bytes, first, 0, 1) || first.frames.empty())
        throw std::invalid_argument("Cannot decode animation");
    const auto pixels = first.frames.front().total();
    if (!pixels || pixels > 32ull * 1024 * 1024) throw std::length_error("Animation frame too large");
    const int maximum = static_cast<int>(std::min<size_t>(1800, (96ull * 1024 * 1024) / pixels));
    first.frames.clear();
    cv::Animation frames;
    if (!cv::imdecodeanimation(bytes, frames, 0, maximum + 1) || frames.frames.size() < 2 ||
        frames.frames.size() != frames.durations.size()) throw std::invalid_argument("Not an animated image");
    if (frames.frames.size() > static_cast<size_t>(maximum)) throw std::length_error("Animation too large");
    for (auto &image : frames.frames) {
        if (image.size() != frames.frames.front().size() || image.depth() != CV_8U) throw std::invalid_argument("Unsupported frame");
        if (image.channels() == 3) cv::cvtColor(image, image, cv::COLOR_BGR2BGRA);
        if (image.channels() == 1) cv::cvtColor(image, image, cv::COLOR_GRAY2BGRA);
        if (image.channels() != 4) throw std::invalid_argument("Unsupported pixel format");
    }
    return frames;
}
inline cv::Animation loadPinAnimation(const std::filesystem::path &path) {
    const auto size = std::filesystem::file_size(path);
    if (!size || size > 128ull * 1024 * 1024) throw std::length_error("Animation file too large");
    std::vector<uchar> bytes(static_cast<size_t>(size));
    std::ifstream file(path, std::ios::binary);
    if (!file.read(reinterpret_cast<char *>(bytes.data()), static_cast<std::streamsize>(size))) throw std::runtime_error("Cannot read animation");
    return decodePinAnimation(bytes);
}
}
