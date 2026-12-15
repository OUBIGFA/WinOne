#include "capture/FloatingGlassBar.h"
#include "capture_app.h"
#include "core/events/MainThreadDispatcher.h"
#include "core/hotkey/KeyboardHook.h"
#include "core/utils/WinUtils.h"
#include <dwrite.h>
#include <opencv2/imgproc.hpp>
#include <windowsx.h>
#include <shellapi.h>
#include <wrl/client.h>

namespace winone::capture {
namespace upstream = tools3000::capture;
using tools3000::core::MainThreadDispatcher;

void CaptureApp::beginCollection() {
    if (collecting_ || active_.empty()) return;
    closeNumberEditor(false);
    if (numberEdit_) return;
    collecting_ = true;
    collectionSuspended_ = false;
    collectionScreen_ = 1;
    collectionWindow_ = std::make_unique<CollectionWindow>([this](auto action, int index) {
        MainThreadDispatcher::instance().postDeferred([this, action, index] {
            try {
                collectionAction(action, index);
            } catch (const std::exception &e) {
                refreshCollection(wide(e.what()));
            }
        });
    });
    auto &overlay = upstream::CaptureOverlay::instance();
    overlay.winoneState().winoneCollecting = true;
    collectSelection();
    refreshCollection();
}

void CaptureApp::collectSelection() {
    if (!collecting_ || textBusy_) return;
    auto &overlay = upstream::CaptureOverlay::instance();
    auto &state = overlay.winoneState();
    if (state.state.load() != upstream::OverlayState::Selected && state.state.load() != upstream::OverlayState::Marking)
        return;
    const int x = std::min(state.dragStart.x, state.dragEnd.x), y = std::min(state.dragStart.y, state.dragEnd.y);
    auto rect =
        cv::Rect(x, y, std::abs(state.dragStart.x - state.dragEnd.x), std::abs(state.dragStart.y - state.dragEnd.y)) &
        cv::Rect(0, 0, state.frozenScreen.cols, state.frozenScreen.rows);
    if (rect.empty()) return;
    cv::Mat image = state.frozenScreen(rect);
    if (state.markupBaseReady && state.markup.elementCount()) image = state.markup.getCompositeImage(true);
    if (state.winoneShowTranslated && !state.winoneTranslated.empty()) image = state.winoneTranslated;
    collection_.add(image, rect, collectionScreen_);
    state.activeElement = nullptr;
    state.markup.resetSession();
    state.markupBaseReady = false;
    state.isMarkupToolActive = false;
    state.winoneTranslated.release();
    state.winoneShowTranslated = false;
    state.winoneMoveTool = false;
    state.winoneRegionTool = false;
    state.dragStart = {};
    state.dragEnd = {};
    state.dragging = false;
    state.state = upstream::OverlayState::Selecting;
    state.toolbarButtons.clear();
    state.toolbarLayoutValid = false;
    overlay.winoneInvalidate();
    refreshCollection();
}

void CaptureApp::refreshCollection(const std::wstring &status) {
    if (!collecting_ || !collectionWindow_) return;
    auto &overlay = upstream::CaptureOverlay::instance();
    const auto theme = captureSettings().value("theme", std::string("system"));
    collectionWindow_->show(window_, language_ == "en-US",
                            theme == "dark" ||
                                (theme == "system" && upstream::FloatingGlassBar::resolveHudPalette().isDark));
    collectionWindow_->refresh(collection_, collectionSuspended_, textBusy_, status);
    overlay.winoneInvalidate();
}

void CaptureApp::collectionAction(CollectionWindow::Action action, int index) {
    if (!collecting_) return;
    if (textBusy_ && action != CollectionWindow::Cancel) return;
    auto &overlay = upstream::CaptureOverlay::instance();
    switch (action) {
    case CollectionWindow::Continue: {
        collectionWindow_->hide();
        // A fresh screen contains none of the staged previews or the bar.
        upstream::CaptureOptions options;
        options.copyToClipboard = false;
        options.saveToFile = false;
        options.recordHistory = false;
        options.showShortcutHints = false;
        options.autoDetectWindow = true;
        options.autoBypassFullscreen = false;
        preserving_ = true;
        try {
            overlay.startSelection(options);
        } catch (...) {
            preserving_ = false;
            throw;
        }
        preserving_ = false;
        if (!overlay.isOverlayVisible()) {
            refreshCollection(language_ == "en-US" ? L"Cannot capture screen; fragments retained"
                                                   : L"无法截取屏幕，片段已保留");
            return;
        }
        ++collectionScreen_;
        collectionSuspended_ = false;
        auto &state = overlay.winoneState();
        state.winoneCollecting = true;
        state.winoneLiveCapture = true;
        refreshCollection();
        break;
    }
    case CollectionWindow::Switch:
        collectSelection();
        collectionSuspended_ = true;
        tools3000::core::KeyboardHook::instance().setCaptureOverlayVisible(false);
        ShowWindow(overlay.winoneWindow(), SW_HIDE);
        refreshCollection();
        break;
    case CollectionWindow::Undo:
        collection_.undo();
        refreshCollection();
        break;
    case CollectionWindow::Up:
        if (index > 0) collection_.move(index, index - 1);
        refreshCollection();
        if (index > 0) collectionWindow_->select(index - 1);
        break;
    case CollectionWindow::Down:
        if (index >= 0 && index + 1 < static_cast<int>(collection_.items().size())) collection_.move(index, index + 1);
        refreshCollection();
        if (index >= 0) collectionWindow_->select(index + 1);
        break;
    case CollectionWindow::Delete:
        if (index >= 0) collection_.erase(index);
        refreshCollection();
        break;
    case CollectionWindow::Recognize:
        finishCollection(false);
        break;
    case CollectionWindow::Copy:
        finishCollection(true);
        break;
    case CollectionWindow::Horizontal:
    case CollectionWindow::Vertical: {
        collectSelection();
        if (collection_.items().size() < 2) return;
        cv::Mat image;
        try {
            image = collection_.merge(action == CollectionWindow::Vertical);
        } catch (const std::length_error &) {
            refreshCollection(language_ == "en-US" ? L"Merged image exceeds 128 Mi pixels, remove some fragments"
                                                  : L"合并后超过 134217728 像素，请减少片段");
            return;
        }
        Draft merged;
        merged.original = image;
        merged.mode = "merge-edit";
        merged.selection = cv::Rect({}, image.size());
        try {
            openCapture(std::move(merged), false);
        } catch (...) {
            refreshCollection(language_ == "en-US" ? L"Cannot open merged image, fragments retained" : L"无法打开合并图，片段已保留");
            return;
        }
        clearCollection();
        overlay.winoneInvalidate();
        try {
            snapshotDraft(false);
        } catch (const std::exception &error) {
            notice(error.what());
        }
        break;
    }
    case CollectionWindow::Cancel:
        operationCancelled_->store(true);
        clearCollection();
        overlay.cancel();
        break;
    default:
        break;
    }
}

void CaptureApp::finishCollection(bool copy) {
    collectSelection();
    if (collection_.items().empty()) return;
    if (!host_) throw std::runtime_error("WinOne 后台不可用，片段已保留");
    textBusy_ = true;
    refreshCollection(language_ == "en-US" ? L"Recognizing fragments" : L"正在识别片段");
    const auto fragments = collection_.items();
    const auto cancelled = operationCancelled_;
    const auto id = active_;
    background([this, fragments, cancelled, id, copy] {
        try {
            std::string text;
            size_t index = 0;
            for (const auto &fragment : fragments) {
                auto value = host_->recognize(fragment.image, cancelled.get(), true);
                const auto start = value.find_first_not_of(" \r\n\t"), end = value.find_last_not_of(" \r\n\t");
                if (start != std::string::npos) {
                    if (!text.empty()) text += '\n';
                    text += value.substr(start, end - start + 1);
                }
                ++index;
                MainThreadDispatcher::instance().post([this, cancelled, id, index, total = fragments.size()] {
                    if (!cancelled->load() && id == active_)
                        refreshCollection((language_ == "en-US" ? L"Recognizing " : L"正在识别 ") +
                                          std::to_wstring(index) + L" / " + std::to_wstring(total));
                });
            }
            if (text.empty()) throw std::runtime_error("未识别到文字，片段已保留");
            if (!copy) host_->openTextResult(text, cancelled.get());
            MainThreadDispatcher::instance().post([this, cancelled, id, copy, text = std::move(text)] {
                if (cancelled->load() || id != active_) return;
                try {
                    if (copy && !tools3000::core::WinUtils::copyToClipboard(wide(text)))
                        throw std::runtime_error("无法复制识别文字，片段已保留");
                    textBusy_ = false;
                    clearCollection();
                    retireDraft(true);
                    active_.clear();
                    complete(id, {{"completed", true}, {"copied", copy}});
                    upstream::CaptureOverlay::instance().cancel();
                } catch (const std::exception &e) {
                    textBusy_ = false;
                    refreshCollection(wide(e.what()));
                }
            });
        } catch (const std::exception &e) {
            const auto message = wide(e.what());
            MainThreadDispatcher::instance().post([this, cancelled, id, message] {
                if (!cancelled->load() && id == active_) {
                    textBusy_ = false;
                    refreshCollection(message);
                }
            });
        }
    });
}

void CaptureApp::clearCollection() {
    collecting_ = false;
    collectionSuspended_ = false;
    collectionDragging_ = -1;
    upstream::CaptureOverlay::instance().winoneState().winoneCollecting = false;
    collection_.clear();
    collectionWindow_.reset();
}

static cv::Rect scanArea(const upstream::CaptureState &state) {
    if (state.dragging || state.isAdjustingSelection || state.isLongImageMode() || !state.winoneLiveCapture ||
        state.mode != upstream::OverlayMode::Screenshot || state.markup.elementCount() || state.winoneShowTranslated ||
        state.winoneCollecting || state.winoneScrollReady || state.state.load() != upstream::OverlayState::Selected) return {};
    return cv::Rect(cv::Point(state.dragStart.x, state.dragStart.y), cv::Point(state.dragEnd.x, state.dragEnd.y)) &
           cv::Rect(0, 0, state.frozenScreen.cols, state.frozenScreen.rows);
}

void CaptureApp::scanSelection(bool manual) {
    auto &overlay = upstream::CaptureOverlay::instance();
    auto &state = overlay.winoneState();
    const auto area = scanArea(state);
    if (area != scannedArea_ || active_ != scannedJob_ || manual) {
        const bool visible = !state.detectedQrText.empty();
        codes_.clear();
        state.detectedQrText.clear();
        scannedArea_ = {};
        scannedJob_ = active_;
        if (visible) overlay.winoneInvalidate();
    } else return;
    if (area.empty() || active_.empty() || textBusy_ || mode_ == "ocr" || mode_ == "translate") {
        if (manual) notice(language_ == "en-US" ? "Select an unmarked area" : "请选择未标注的区域");
        return;
    }
    if (scanPending_) { scanAgain_ |= manual; return; }
    auto pixels = state.frozenScreen(area).clone();
    scannedArea_ = area;
    scannedJob_ = active_;
    scanPending_ = true;
    background([this, id = active_, area, pixels, manual] {
        std::vector<tools3000::ocr::OcrQrResult> found;
        std::string failure;
        try {
            for (auto &code : readBarcodes(pixels, manual)) {
                if (std::none_of(found.begin(), found.end(), [&](const auto &prev) { return prev.text == code.text && prev.boundingBox == code.boundingBox; }))
                    found.push_back(std::move(code));
            }
        } catch (const std::exception &error) { failure = error.what(); }
        MainThreadDispatcher::instance().post([this, id, area, manual, failure, found = std::move(found)]() mutable {
            scanPending_ = false;
            auto &view = upstream::CaptureOverlay::instance();
            auto &canvas = view.winoneState();
            if (std::exchange(scanAgain_, false) && id == active_) { scanSelection(true); return; }
            if (active_ != id || area != scannedArea_ || area != scanArea(canvas)) return;
            if (!failure.empty()) { notice(failure); return; }
            codes_ = std::move(found);
            if (codes_.empty()) {
                if (manual) notice(language_ == "en-US" ? "No codes found" : "未识别到二维码或条码");
                return;
            }
            canvas.detectedQrText = codes_.size() == 1 ? codes_.front().text :
                std::to_string(codes_.size()) + (language_ == "en-US" ? " codes" : " 个码");
            view.winoneInvalidate();
            if (manual) chooseCode(view.winoneWindow());
        });
    });
}

static cv::Rect codeButton(const cv::Rect &area, const tools3000::ocr::OcrQrResult &code, float scale) {
    const auto bounds = code.boundingBox + area.tl();
    const int side = cvRound(24 * scale);
    return cv::Rect(bounds.x, std::max(area.y, bounds.y - side), side, side) & area;
}

bool CaptureApp::chooseCode(HWND canvas, int only) {
    if (codes_.empty()) return false;
    auto menu = CreatePopupMenu();
    if (!menu) return false;
    const auto options = codes_;
    unsigned index = 0;
    for (const auto &code : options) {
        if (only >= 0 && static_cast<int>(index) != only) { ++index; continue; }
        auto title = wide(code.text);
        for (auto &letter : title) if (letter < 32 || letter == L'&') letter = L' ';
        if (title.size() > 64) title = title.substr(0, 63) + L"…";
        const auto label = std::to_wstring(index + 1) + (language_ == "en-US" ? L"   Copy " : L"   复制 ") + wide(code.format) + L"  " + title;
        AppendMenuW(menu, MF_STRING, 2 * index + 1, label.c_str());
        if ((code.text.starts_with("https://") || code.text.starts_with("http://")) &&
            code.text.find_first_of("\r\n\t ") == std::string::npos)
            AppendMenuW(menu, MF_STRING, 2 * index + 2, language_ == "en-US" ? L"Open link in browser" : L"在浏览器中打开链接");
        ++index;
    }
    POINT point{};
    GetCursorPos(&point);
    const auto action = TrackPopupMenu(menu, TPM_RETURNCMD | TPM_NONOTIFY, point.x, point.y, 0, canvas, nullptr);
    DestroyMenu(menu);
    if (action <= 0 || static_cast<size_t>(action) > 2 * options.size()) return true;
    const auto value = wide(options[(action - 1) / 2].text);
    if (action % 2) {
        if (tools3000::core::WinUtils::copyToClipboard(value, canvas)) notice(language_ == "en-US" ? "Copied" : "已复制");
        else notice(language_ == "en-US" ? "Copy failed" : "复制失败");
    } else if (reinterpret_cast<INT_PTR>(ShellExecuteW(canvas, L"open", value.c_str(), nullptr, nullptr, SW_SHOWNORMAL)) <= 32)
        notice(language_ == "en-US" ? "Cannot open link" : "无法打开链接");
    return true;
}

bool CaptureApp::collectionInput(HWND hwnd, UINT message, WPARAM wp, LPARAM lp) {
    if (!codes_.empty() && message == WM_LBUTTONDOWN) {
        auto &state = upstream::CaptureOverlay::instance().winoneState();
        const auto &chip = state.qrChipRect;
        const cv::Point cursor(GET_X_LPARAM(lp), GET_Y_LPARAM(lp));
        if (state.dropdownMenu.type != upstream::DropdownType::None || state.isMarkupToolActive || state.winoneMoveTool ||
            state.sliderPopup.type != upstream::SliderPopupType::None || state.openSubmenu != upstream::SubmenuType::None) return false;
        for (const auto &bar : {state.primaryToolbarRect, state.secondaryToolbarRect})
            if (cursor.x >= bar.left && cursor.x < bar.right && cursor.y >= bar.top && cursor.y < bar.bottom) return false;
        if (scannedJob_ != active_ || scannedArea_ != scanArea(state)) {
            state.detectedQrText.clear();
            codes_.clear();
        } else if (GET_X_LPARAM(lp) >= chip.left && GET_X_LPARAM(lp) < chip.right &&
                   GET_Y_LPARAM(lp) >= chip.top && GET_Y_LPARAM(lp) < chip.bottom) return chooseCode(hwnd);
        else for (size_t index = 0; index < codes_.size(); ++index)
            if (codeButton(scannedArea_, codes_[index], state.dpiScale).contains(cursor)) return chooseCode(hwnd, static_cast<int>(index));
    }
    if (!collecting_ || collectionSuspended_) return false;
    auto queue = [this](auto action) {
        MainThreadDispatcher::instance().postDeferred([this, action] {
            try {
                collectionAction(action, -1);
            } catch (const std::exception &e) {
                refreshCollection(wide(e.what()));
            }
        });
    };
    if (message == WM_KEYDOWN) {
        if (wp == VK_ESCAPE) {
            queue(CollectionWindow::Cancel);
            return true;
        }
        if (wp == VK_RETURN) {
            queue(CollectionWindow::Recognize);
            return true;
        }
        if (wp == VK_TAB) {
            queue(CollectionWindow::Switch);
            return true;
        }
        if (wp == 'Z' && (GetKeyState(VK_CONTROL) & 0x8000)) {
            queue(CollectionWindow::Undo);
            return true;
        }
    }
    if (textBusy_)
        return message == WM_LBUTTONDOWN || message == WM_LBUTTONUP || message == WM_RBUTTONUP ||
               message == WM_LBUTTONDBLCLK;
    const cv::Point point(GET_X_LPARAM(lp), GET_Y_LPARAM(lp));
    auto &overlay = upstream::CaptureOverlay::instance();
    auto &state = overlay.winoneState();
    if (message == WM_LBUTTONDOWN) {
        for (int i = static_cast<int>(collection_.items().size()) - 1; i >= 0; --i) {
            const auto &item = collection_.items()[i];
            if (item.screen == collectionScreen_ && item.rect.contains(point)) {
                SetCapture(hwnd);
                collectionDragging_ = i;
                collectionOriginalRect_ = collectionDragRect_ = item.rect;
                collectionDragStart_ = {point.x, point.y};
                return true;
            }
        }
    }
    if (collectionDragging_ >= 0) {
        if (message == WM_MOUSEMOVE) {
            collectionDragRect_.x =
                std::clamp(collectionOriginalRect_.x + point.x - static_cast<int>(collectionDragStart_.x), 0,
                           std::max(0, state.frozenScreen.cols - collectionOriginalRect_.width));
            collectionDragRect_.y =
                std::clamp(collectionOriginalRect_.y + point.y - static_cast<int>(collectionDragStart_.y), 0,
                           std::max(0, state.frozenScreen.rows - collectionOriginalRect_.height));
            overlay.winoneInvalidate();
            return true;
        }
        if (message == WM_LBUTTONUP) {
            if (collectionDragRect_ != collectionOriginalRect_)
                collection_.replace(collectionDragging_, state.frozenScreen(collectionDragRect_), collectionDragRect_);
            collectionDragging_ = -1;
            ReleaseCapture();
            refreshCollection();
            return true;
        }
        if (message == WM_CAPTURECHANGED && reinterpret_cast<HWND>(lp) != hwnd) {
            collectionDragging_ = -1;
            overlay.winoneInvalidate();
        }
    }
    return false;
}

void CaptureApp::drawCollection(ID2D1RenderTarget *target, IDWriteTextFormat *format, ID2D1Brush *text,
                                ID2D1Brush *background) {
    const auto &state = upstream::CaptureOverlay::instance().winoneState();
    const bool showCodes = !codes_.empty() && !state.isMarkupToolActive && !state.winoneMoveTool && scannedJob_ == active_ && scannedArea_ == scanArea(state);
    if ((!collecting_ && !showCodes) || collectionSuspended_ || !target || !format || !text || !background) return;
    // Reuse the canvas's fonts and theme brushes instead of allocating DWrite
    // factories and GDI resources on each animation/selection frame.
    const auto alignment = format->GetTextAlignment();
    const auto paragraph = format->GetParagraphAlignment();
    const auto scale = upstream::CaptureOverlay::instance().winoneState().dpiScale;
    format->SetTextAlignment(DWRITE_TEXT_ALIGNMENT_CENTER);
    format->SetParagraphAlignment(DWRITE_PARAGRAPH_ALIGNMENT_CENTER);
    if (showCodes) for (size_t index = 0; index < codes_.size(); ++index) {
        const auto box = codeButton(scannedArea_, codes_[index], scale);
        const auto badge = D2D1::RoundedRect(D2D1::RectF(static_cast<float>(box.x), static_cast<float>(box.y),
            static_cast<float>(box.br().x), static_cast<float>(box.br().y)), 5 * scale, 5 * scale);
        target->FillRoundedRectangle(badge, background);
        const auto number = std::to_wstring(index + 1);
        target->DrawTextW(number.c_str(), static_cast<UINT32>(number.size()), format, badge.rect, text);
    }
    for (size_t i = 0; i < collection_.items().size(); ++i) {
        const auto &fragment = collection_.items()[i];
        if (fragment.screen != collectionScreen_) continue;
        auto box = collectionDragging_ == static_cast<int>(i) ? collectionDragRect_ : fragment.rect;
        const auto rect = D2D1::RectF(static_cast<float>(box.x), static_cast<float>(box.y),
                                      static_cast<float>(box.br().x), static_cast<float>(box.br().y));
        target->DrawRectangle(rect, text, 2);
        const float y = std::max(0.f, rect.top - 26 * scale);
        auto badge =
            D2D1::RoundedRect(D2D1::RectF(rect.left, y, rect.left + 34 * scale, y + 24 * scale), 5 * scale, 5 * scale);
        target->FillRoundedRectangle(badge, background);
        auto label = std::to_wstring(i + 1);
        target->DrawTextW(label.c_str(), static_cast<UINT32>(label.size()), format, badge.rect, text);
    }
    format->SetTextAlignment(alignment);
    format->SetParagraphAlignment(paragraph);
}
} // namespace winone::capture
