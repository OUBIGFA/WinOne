#include "capture_app.h"
#include <windowsx.h>
#include <cmath>

namespace winone::capture {
namespace up = tools3000::capture;

static bool containsPoint(const D2D1_RECT_F &rect, POINT point) {
    return point.x >= rect.left && point.x < rect.right && point.y >= rect.top && point.y < rect.bottom;
}

static void transformMark(up::MarkupElement &mark, cv::Point pivot, float factor, bool rotate) {
    auto transform = [&](cv::Point point) {
        auto delta = point - pivot;
        return pivot + (rotate ? cv::Point(-delta.y, delta.x) : cv::Point(cvRound(delta.x * factor), cvRound(delta.y * factor)));
    };
    mark.startPt = transform(mark.startPt);
    mark.endPt = transform(mark.endPt);
    for (auto &point : mark.penPoints) point = transform(point);
    for (auto &span : mark.textSpans) span = cv::Rect(transform(span.tl()), transform(span.br()));
    if (rotate && mark.tool == up::MarkupTool::Watermark) mark.watermarkAngle += 90;
    mark.thickness = std::clamp(mark.thickness * factor, 1.f, 256.f);
    mark.fontSize = std::clamp(mark.fontSize * factor, 1.f, 256.f);
    mark.textMaxWidth *= factor;
    mark.textRenderSize = {};
}

bool CaptureApp::groupInput(HWND canvas, UINT message, WPARAM key, LPARAM coordinates) {
    auto &view = up::CaptureOverlay::instance();
    auto &state = view.winoneState();
    if (collecting_ || textBusy_ || numberEdit_ || active_.empty() || state.winoneScrollReady ||
        state.mode != up::OverlayMode::Screenshot || state.dropdownMenu.type != up::DropdownType::None ||
        (state.activeElement && state.activeElement->isEditing)) return false;
    if (!state.winoneMoveTool) {
        groupIds_.clear();
        groupBefore_.reset();
        selectingGroup_ = false;
        return false;
    }
    auto &engine = state.markup;
    const auto selected = [&](uint32_t id) { return std::find(groupIds_.begin(), groupIds_.end(), id) != groupIds_.end(); };
    std::erase_if(groupIds_, [&](uint32_t id) { return !engine.getElementById(id); });
    const POINT screen{GET_X_LPARAM(coordinates), GET_Y_LPARAM(coordinates)};
    const auto doc = state.screenToDocPoint(screen);
    const auto origin = state.markupBaseRect.tl();
    const cv::Point local(doc.x - origin.x, doc.y - origin.y);
    if (message == WM_LBUTTONDOWN) {
        if (!state.markupBaseRect.contains(cv::Point(doc.x, doc.y)) || containsPoint(state.primaryToolbarRect, screen) ||
            containsPoint(state.secondaryToolbarRect, screen)) return false;
        auto *hit = engine.getElementAt(local);
        if (state.activeElement) state.activeElement->isActive = false;
        state.activeElement = nullptr;
        if (hit && (key & (MK_CONTROL | MK_SHIFT))) {
            if (selected(hit->id)) std::erase(groupIds_, hit->id);
            else groupIds_.push_back(hit->id);
            view.winoneInvalidate();
            return true;
        }
        if (hit && !selected(hit->id)) groupIds_ = {hit->id};
        if (!hit) groupIds_.clear();
        selectingGroup_ = !hit;
        groupStart_ = groupEnd_ = local;
        groupBefore_ = engine.captureSnapshot();
        SetCapture(canvas);
        view.winoneInvalidate();
        return true;
    }
    if (groupBefore_) {
        if ((message == WM_KEYDOWN && key == VK_ESCAPE) || message == WM_CAPTURECHANGED || message == WM_CANCELMODE) {
            for (const auto &mark : groupBefore_->elements) if (auto *item = engine.getElementById(mark.id)) *item = mark;
            groupBefore_.reset();
            if (GetCapture() == canvas) ReleaseCapture();
            selectingGroup_ = false;
            view.winoneInvalidate();
            return true;
        }
        if (message != WM_MOUSEMOVE && message != WM_LBUTTONUP) return message == WM_KEYDOWN;
        if (!selectingGroup_) {
            auto delta = local - groupEnd_;
            for (auto id : groupIds_) if (auto *mark = engine.getElementById(id)) mark->moveBy(delta.x, delta.y);
        }
        groupEnd_ = local;
        if (message == WM_LBUTTONUP) {
            if (selectingGroup_) {
                const cv::Rect box(groupStart_, groupEnd_);
                for (const auto &mark : engine.elements()) if (!(mark->getBoundingBox() & box).empty()) groupIds_.push_back(mark->id);
            } else if (groupEnd_ != groupStart_) engine.commitUndoSnapshot(std::move(*groupBefore_));
            selectingGroup_ = false;
            groupBefore_.reset();
            if (GetCapture() == canvas) ReleaseCapture();
        }
        view.winoneInvalidate();
        return true;
    }
    if (message != WM_KEYDOWN) return false;
    const bool ctrl = (GetKeyState(VK_CONTROL) & 0x8000) != 0;
    if (ctrl && key == 'A') {
        groupIds_.clear();
        for (const auto &mark : engine.elements()) groupIds_.push_back(mark->id);
        view.winoneInvalidate();
        return true;
    }
    if (ctrl && key == 'C' && !groupIds_.empty()) {
        copiedMarks_.clear();
        for (const auto &mark : engine.elements()) if (selected(mark->id)) copiedMarks_.push_back(*mark);
        notice(language_ == "en-US" ? "Annotations copied" : "标注已复制");
        return true;
    }
    const bool paste = ctrl && key == 'V' && !copiedMarks_.empty();
    if (groupIds_.empty() && !paste) return false;
    if (key == VK_ESCAPE) {
        groupIds_.clear();
        view.winoneInvalidate();
        return true;
    }
    const bool grow = key == VK_OEM_PLUS || key == VK_ADD;
    const bool shrink = key == VK_OEM_MINUS || key == VK_SUBTRACT;
    const bool rotate = ctrl && key == '9';
    const bool color = ctrl && key >= '1' && key <= '4';
    if (!paste && !grow && !shrink && !rotate && !color && key != VK_DELETE) return false;
    auto next = engine.captureSnapshot();
    const auto previousSize = next.elements.size();
    if (paste) {
        if (previousSize + copiedMarks_.size() > 512) throw std::length_error("Too many annotations");
        for (auto &source : copiedMarks_) {
            auto mark = source;
            mark.id = 0;
            mark.moveBy(12, 12);
            source = mark;
            next.elements.push_back(std::move(mark));
        }
    } else if (key == VK_DELETE) {
        std::erase_if(next.elements, [&](const auto &mark) { return selected(mark.id); });
    } else {
        cv::Rect bounds;
        for (const auto &mark : next.elements) if (selected(mark.id)) bounds |= mark.getBoundingBox();
        const cv::Point pivot(bounds.x + bounds.width / 2, bounds.y + bounds.height / 2);
        const up::MarkupColor colors[] = {{232, 54, 54, 255}, {40, 119, 228, 255}, {22, 165, 85, 255}, {239, 176, 30, 255}};
        for (auto &mark : next.elements) if (selected(mark.id)) {
            if (color) mark.color = colors[key - '1'];
            else transformMark(mark, pivot, grow ? 1.1f : shrink ? 1.f / 1.1f : 1.f, rotate);
        }
    }
    state.activeElement = nullptr;
    engine.winoneApplyGroup(next);
    if (paste || key == VK_DELETE) groupIds_.clear();
    if (paste) for (size_t index = previousSize; index < engine.elementCount(); ++index) groupIds_.push_back(engine.elements()[index]->id);
    view.winoneInvalidate();
    return true;
}

void CaptureApp::drawGroup(ID2D1RenderTarget *target, ID2D1Brush *brush) {
    auto &state = up::CaptureOverlay::instance().winoneState();
    if (!target || !brush || !state.winoneMoveTool || collecting_) return;
    const auto origin = state.markupBaseRect.tl();
    auto outline = [&](cv::Rect rect) {
        const auto first = state.docToScreen(static_cast<float>(rect.x + origin.x), static_cast<float>(rect.y + origin.y));
        const auto last = state.docToScreen(static_cast<float>(rect.br().x + origin.x), static_cast<float>(rect.br().y + origin.y));
        target->DrawRectangle(D2D1::RectF(first.x, first.y, last.x, last.y), brush, state.dpiScale);
    };
    if (selectingGroup_) outline({groupStart_, groupEnd_});
    for (auto id : groupIds_) if (auto *mark = state.markup.getElementById(id)) outline(mark->getBoundingBox());
}
}
