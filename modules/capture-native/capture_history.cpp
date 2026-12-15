#include "capture_app.h"
#include "capture_prompt.h"
#include "capture/CursorOverlay.h"
#include "core/events/MainThreadDispatcher.h"
#include <commdlg.h>
#include <opencv2/imgproc.hpp>

namespace winone::capture {
namespace up = tools3000::capture;

void CaptureApp::trimHistory() {
    const auto limit = settings_.value("historyDepth", 0);
    if (historyPosition_ >= limit && live_) {
        openCapture(*live_, true);
        historyPosition_ = -1;
        live_.reset();
    }
    while (history_.size() > static_cast<size_t>(limit)) {
        historyText_.erase(history_.back().id);
        history_.pop_back();
    }
    if (!limit || !settings_.value("historyIndex", false)) historyText_.clear();
}

void CaptureApp::rememberCapture(const up::CaptureRegion &region, const cv::Mat &output) {
    auto &state = up::CaptureOverlay::instance().winoneState();
    if (state.winoneLiveCapture && !state.isLongImageMode()) repeatArea_ = cv::Rect(region.x, region.y, region.width, region.height);
    if (!settings_.value("historyDepth", 0)) return;
    Draft entry;
    entry.id = identity();
    entry.origin = {region.x, region.y};
    entry.mode = "history";
    entry.selection = {0, 0, output.cols, output.rows};
    const cv::Rect crop(std::min(state.dragStart.x, state.dragEnd.x), std::min(state.dragStart.y, state.dragEnd.y), output.cols, output.rows);
    if (!state.winoneShowTranslated && (crop & cv::Rect({}, state.frozenScreen.size())) == crop) {
        entry.original = state.frozenScreen(crop).clone();
        entry.elements = state.markup.exportElements();
    } else entry.original = output.clone();
    history_.push_front(std::move(entry));
    trimHistory();
    if (!settings_.value("historyIndex", false) || !ocr_) return;
    background([this, id = history_.front().id, pixels = output.clone(), english = language_ == "en-US"] {
        std::wstring text;
        try {
            for (const auto &line : ocr_->layout(pixels, &stoppingServices_)) text += wide(line.text) + L" ";
        } catch (const std::exception &) { text = english ? L"Indexing failed" : L"索引失败"; }
        tools3000::core::MainThreadDispatcher::instance().post([this, id, text = std::move(text)] {
            if (settings_.value("historyIndex", false) && std::any_of(history_.begin(), history_.end(),
                [&](const auto &item) { return id == item.id; })) historyText_[id] = text;
        });
    });
}

void CaptureApp::rememberCursor() {
    cursorShown_ = false;
    cursorPatch_.release();
    cleanPatch_.release();
    CURSORINFO info{sizeof(info)};
    if (!GetCursorInfo(&info) || !(info.flags & CURSOR_SHOWING)) return;
    const int radius = std::max(128, GetSystemMetrics(SM_CXCURSOR) * 2);
    cursorArea_ = {info.ptScreenPos.x - radius, info.ptScreenPos.y - radius, 2 * radius, 2 * radius};
    cursorPatch_ = cv::Mat::zeros(cursorArea_.size(), CV_8UC4);
    up::CaptureFrameView pixels;
    pixels.data = cursorPatch_.data;
    pixels.stride = static_cast<int>(cursorPatch_.step[0]);
    pixels.width = cursorPatch_.cols;
    pixels.height = cursorPatch_.rows;
    pixels.format = up::CapturePixelFormat::Bgra32;
    up::CursorOverlay cursor;
    cursor.applyPermanent(pixels, {cursorArea_.x, cursorArea_.y, cursorArea_.width, cursorArea_.height}, true);
}

void CaptureApp::openCapture(Draft entry, bool live) {
    auto &view = up::CaptureOverlay::instance();
    auto &state = view.winoneState();
    cv::Mat screen;
    cv::Rect area = entry.selection;
    const auto desktop = live_ ? live_->original.size() : state.frozenScreen.size();
    const bool longImage = !live && (entry.mode == "merge-edit" || entry.original.cols > desktop.width || entry.original.rows > desktop.height);
    if (live || longImage) {
        if (entry.original.channels() == 3) cv::cvtColor(entry.original, screen, cv::COLOR_BGR2BGRA);
        else screen = entry.original;
    }
    else {
        screen = cv::Mat(desktop, CV_8UC4, cv::Scalar(36, 36, 36, 255));
        area.x = (screen.cols - entry.original.cols) / 2;
        area.y = (screen.rows - entry.original.rows) / 2;
        if (entry.original.channels() == 3) cv::cvtColor(entry.original, screen(area), cv::COLOR_BGR2BGRA);
        else entry.original.copyTo(screen(area));
    }
    if (!view.winoneRefreshPixelsFrom(screen)) throw std::runtime_error("Cannot restore capture pixels");
    retireDraft(true);
    state.frozenScreen = screen;
    state.longCanvas = {};
    state.winoneMerged = longImage;
    if (longImage) {
        state.longCanvas.active = true;
        state.longCanvas.frameCount = 1;
        state.longCanvas.docWidth = screen.cols;
        state.longCanvas.docHeight = screen.rows;
        state.longCanvas.zoom = 0.f;
    }
    groupIds_.clear();
    groupBefore_.reset();
    selectingGroup_ = false;
    state.activeElement = nullptr;
    state.markup.resetSession();
    state.markupBaseReady = !area.empty();
    if (!area.empty()) {
        state.markup.setBaseImage(screen(area));
        state.markup.importElements(entry.elements);
    }
    state.markupBaseRect = area;
    state.dragStart = {area.x, area.y};
    state.dragEnd = {area.br().x, area.br().y};
    state.state = area.empty() ? up::OverlayState::Selecting : up::OverlayState::Selected;
    state.isMarkupToolActive = state.winoneMoveTool = state.winoneRegionTool = false;
    state.winoneLiveCapture = live;
    state.winoneShowTranslated = false;
    state.winoneTranslated.release();
    state.detectedQrText.clear();
    codes_.clear();
    scannedArea_ = {};
    mode_ = entry.mode;
    state.toolbarLayoutValid = false;
    view.winoneInvalidate();
}

void CaptureApp::canvasAction(std::string action) {
    auto &view = up::CaptureOverlay::instance();
    auto &state = view.winoneState();
    if (!view.isOverlayVisible() || (state.isLongImageMode() && mode_ != "history" && action != "watermark") || state.winoneScrollReady || state.dragging ||
        (state.activeElement && state.activeElement->isEditing)) return;
    const bool english = language_ == "en-US";
    if (action == "watermark") {
        const auto label = state.winoneStamp.empty() ? (english ? L"Confidential" : L"内部资料") : wide(state.winoneStamp);
        auto result = CapturePrompt{english ? L"Watermark text" : L"水印文字", label, english}.show(view.winoneWindow());
        if (!result || result->empty()) { state.isMarkupToolActive = false; view.winoneInvalidate(); return; }
        state.winoneStamp = utf8(*result);
        const auto menu = CreatePopupMenu();
        const float opacities[] = {.12f, .22f, .4f};
        const float angles[] = {-30.f, 0.f, 30.f};
        for (int angle = 0; angle < 3; ++angle) {
            for (int opacity = 0; opacity < 3; ++opacity) {
                const auto text = std::to_wstring(cvRound(angles[angle])) + L"°     " + std::to_wstring(cvRound(100 * opacities[opacity])) + L"%";
                const bool checked = state.winoneStampAngle == angles[angle] && state.winoneStampOpacity == opacities[opacity];
                AppendMenuW(menu, MF_STRING | (checked ? MF_CHECKED : 0), angle * 3 + opacity + 1, text.c_str());
            }
        }
        POINT point{};
        GetCursorPos(&point);
        const int choice = TrackPopupMenu(menu, TPM_RETURNCMD, point.x, point.y, 0, view.winoneWindow(), nullptr);
        DestroyMenu(menu);
        if (choice > 0 && choice <= 9) {
            state.winoneStampAngle = angles[(choice - 1) / 3];
            state.winoneStampOpacity = opacities[(choice - 1) % 3];
        }
        return;
    }
    RECT bounds{};
    GetWindowRect(view.winoneWindow(), &bounds);
    const cv::Rect screen({}, state.frozenScreen.size());
    const auto selected = cv::Rect(cv::Point(state.dragStart.x, state.dragStart.y), cv::Point(state.dragEnd.x, state.dragEnd.y)) & screen;
    if (action == "repeat") {
        if (!state.winoneLiveCapture || !repeatArea_) { notice(english ? "No previous region" : "没有可重复使用的选区"); return; }
        if (state.markup.elementCount()) { notice(english ? "Finish the current annotations first" : "请先完成当前标注"); return; }
        auto area = *repeatArea_ - cv::Point(bounds.left, bounds.top);
        if ((area & screen) != area) { notice(english ? "Screen layout changed" : "屏幕布局已变化，请重新框选"); return; }
        Draft current;
        current.original = state.frozenScreen;
        current.selection = area;
        current.mode = mode_;
        openCapture(std::move(current), true);
        if (!captureSettings().value("openEditor", true)) view.confirmCurrentSelection({up::CaptureCompletionAction::QuickSave});
        return;
    }
    if (action == "cursor") {
        if (cursorPatch_.empty() || !state.winoneLiveCapture) { notice(english ? "No cursor snapshot" : "未捕获鼠标指针"); return; }
        const cv::Rect position = cursorArea_ - cv::Point(bounds.left, bounds.top);
        const auto clipped = position & screen;
        if (clipped.empty()) return;
        auto target = state.frozenScreen(clipped);
        if (cursorShown_) cleanPatch_.copyTo(target);
        else {
            cleanPatch_ = target.clone();
            auto patch = cursorPatch_(clipped - position.tl());
            for (int row = 0; row < patch.rows; ++row) {
                const auto *source = patch.ptr<cv::Vec4b>(row);
                auto *destination = target.ptr<cv::Vec4b>(row);
                for (int column = 0; column < patch.cols; ++column) {
                    const int inverse = 255 - source[column][3];
                    for (int channel = 0; channel < 3; ++channel)
                        destination[column][channel] = cv::saturate_cast<uchar>(source[column][channel] + (destination[column][channel] * inverse + 127) / 255);
                }
            }
        }
        cursorShown_ = !cursorShown_;
        if (state.markupBaseReady && !selected.empty()) state.markup.updateBaseImage(state.frozenScreen(selected));
        state.winoneTranslated.release();
        state.winoneShowTranslated = false;
        scannedArea_ = {};
        view.winoneRefreshPixels();
        view.winoneInvalidate();
        retireDraft(true);
        return;
    }
    if (history_.empty()) { notice(english ? "No capture history" : "暂无截图历史"); return; }
    int target = historyPosition_ + (action == "previous" ? 1 : -1);
    if (action == "history") {
        std::wstring query;
        if (settings_.value("historyIndex", false)) {
            auto value = CapturePrompt{english ? L"Search capture text · Empty for all" : L"搜索截图文字 · 留空显示全部", {}, english}.show(view.winoneWindow());
            if (!value) return;
            query = *value;
        }
        HMENU menu = CreatePopupMenu();
        if (!menu) throw systemError("Cannot open capture history");
        int index = 0;
        for (const auto &entry : history_) {
            if (!query.empty() && (!historyText_.contains(entry.id) || FindNLSStringEx(LOCALE_NAME_USER_DEFAULT,
                FIND_FROMSTART | NORM_IGNORECASE, historyText_.at(entry.id).c_str(), -1, query.c_str(), -1, nullptr, nullptr, nullptr, 0) < 0)) {
                ++index;
                continue;
            }
            auto label = std::to_wstring(index + 1) + L"   " + std::to_wstring(entry.original.cols) + L" × " + std::to_wstring(entry.original.rows);
            if (historyText_.contains(entry.id)) label += L"   " + historyText_.at(entry.id).substr(0, 48);
            std::replace(label.begin(), label.end(), L'&', L' ');
            AppendMenuW(menu, MF_STRING | (historyPosition_ == index ? MF_CHECKED : 0), index + 1, label.c_str());
            ++index;
        }
        if (!GetMenuItemCount(menu)) AppendMenuW(menu, MF_GRAYED, 0, english ? L"No matching captures" : L"没有匹配的截图");
        AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
        if (live_) AppendMenuW(menu, MF_STRING, 100, english ? L"Return to current capture" : L"返回当前截图");
        AppendMenuW(menu, MF_STRING, 101, english ? L"Clear history" : L"清空截图历史");
        POINT point{};
        GetCursorPos(&point);
        const int choice = TrackPopupMenu(menu, TPM_RETURNCMD | TPM_NONOTIFY, point.x, point.y, 0, view.winoneWindow(), nullptr);
        DestroyMenu(menu);
        if (!choice) return;
        if (choice == 101) {
            if (MessageBoxW(view.winoneWindow(), english ? L"Clear all capture history?" : L"清空全部截图历史？", L"WinOne",
                            MB_OKCANCEL | MB_DEFBUTTON2) == IDOK) {
                if (live_) openCapture(*live_, true);
                live_.reset();
                historyPosition_ = -1;
                history_.clear();
                historyText_.clear();
            }
            return;
        }
        target = choice == 100 ? -1 : choice - 1;
    }
    if (target < -1 || target >= static_cast<int>(history_.size()) || target == historyPosition_) return;
    if (historyPosition_ >= 0 && historyPosition_ < static_cast<int>(history_.size())) {
        auto &previous = history_[historyPosition_];
        previous.elements = state.markup.exportElements();
        if (!selected.empty() && previous.original.size() != selected.size()) {
            previous.original = state.frozenScreen(selected).clone();
            previous.selection = cv::Rect({}, selected.size());
            historyText_.erase(previous.id);
        }
    } else {
        Draft current;
        current.original = state.frozenScreen.clone();
        current.selection = selected;
        current.mode = mode_;
        current.elements = state.markup.exportElements();
        live_ = std::move(current);
    }
    if (target == -1 && !live_) return;
    openCapture(target == -1 ? *live_ : history_[target], target == -1);
    historyPosition_ = target;
    if (target == -1) live_.reset();
}
}
