#pragma once
#include "capture_prompt.h"
#include <windowsx.h>
#include <algorithm>
#include <cmath>
#include <deque>
#include <vector>

namespace winone::capture {
class RecordingOverlay {
    struct Mark {
        int tool;
        POINT from, to;
        std::wstring text;
    };
    HWND visual_ = nullptr, input_ = nullptr;
    RECT region_{};
    bool english_ = false, paused_ = false, dragging_ = false, leftDown_ = false;
    int tool_ = 4;
    unsigned effects_ = 0;
    std::vector<Mark> marks_;
    std::deque<POINT> trail_;
    POINT pointer_{}, pulse_{};
    ULONGLONG pulseTick_ = 0, keyTick_ = 0;
    std::wstring keyLabel_;
    unsigned repeats_ = 0;
    int previousKey_ = 0;
    static constexpr COLORREF clear = RGB(1, 2, 3);

    static LRESULT CALLBACK procedure(HWND window, UINT message, WPARAM key, LPARAM param) {
        auto *self = reinterpret_cast<RecordingOverlay *>(GetWindowLongPtrW(window, GWLP_USERDATA));
        if (message == WM_NCCREATE) {
            self = static_cast<RecordingOverlay *>(reinterpret_cast<CREATESTRUCTW *>(param)->lpCreateParams);
            SetWindowLongPtrW(window, GWLP_USERDATA, reinterpret_cast<LONG_PTR>(self));
        }
        if (self) try {
            if (message == WM_TIMER) { self->tick(); return 0; }
            if (message == WM_ERASEBKGND) return 1;
            if (message == WM_PAINT) {
                PAINTSTRUCT paint{};
                auto dc = BeginPaint(window, &paint);
                if (window == self->visual_) self->draw(dc);
                else FillRect(dc, &paint.rcPaint, static_cast<HBRUSH>(GetStockObject(BLACK_BRUSH)));
                EndPaint(window, &paint);
                return 0;
            }
            if (window == self->input_) {
                if (message == WM_RBUTTONUP) { self->action(4); return 0; }
                POINT point{GET_X_LPARAM(param), GET_Y_LPARAM(param)};
                if (message == WM_LBUTTONDOWN) {
                    if (self->tool_ == 7) {
                        auto text = CapturePrompt{self->english_ ? L"Recording annotation" : L"录屏文字", {}, self->english_}.show(window);
                        if (text && !text->empty()) self->marks_.push_back({7, point, point, *text});
                    } else {
                        self->marks_.push_back({self->tool_, point, point, {}});
                        self->dragging_ = true;
                        SetCapture(window);
                    }
                } else if (self->dragging_ && (message == WM_MOUSEMOVE || message == WM_LBUTTONUP)) {
                    self->marks_.back().to = point;
                    if (message == WM_LBUTTONUP) { self->dragging_ = false; ReleaseCapture(); }
                } else if (message == WM_CAPTURECHANGED) self->dragging_ = false;
                else return DefWindowProcW(window, message, key, param);
                InvalidateRect(self->visual_, nullptr, FALSE);
                return 0;
            }
        } catch (...) { return 0; }
        return DefWindowProcW(window, message, key, param);
    }
    void tick() {
        if (paused_) return;
        POINT position{};
        GetCursorPos(&position);
        const bool inside = PtInRect(&region_, position);
        ScreenToClient(visual_, &position);
        const bool moved = position.x != pointer_.x || position.y != pointer_.y;
        pointer_ = position;
        const auto now = GetTickCount64();
        const bool down = (GetAsyncKeyState(VK_LBUTTON) & 0x8000) != 0;
        if ((effects_ & 2) && inside && down && !leftDown_) { pulse_ = position; pulseTick_ = now; }
        leftDown_ = down;
        bool refresh = moved || pulseTick_ || !trail_.empty() || keyTick_ || ((effects_ & 8) && inside);
        if (pulseTick_ && now - pulseTick_ > 400) pulseTick_ = 0;
        if (keyTick_ && now - keyTick_ > 1200) { keyTick_ = 0; repeats_ = 0; }
        if ((effects_ & 4) && moved && inside) trail_.push_back(position);
        if (!trail_.empty() && (!moved || !inside || trail_.size() > 12)) trail_.pop_front();
        if (effects_ & 16) {
            int current = 0;
            const auto foreground = GetForegroundWindow();
            RECT bounds{};
            if (foreground && GetWindowRect(foreground, &bounds) && IntersectRect(&bounds, &bounds, &region_)) {
                for (int code : {VK_LEFT, VK_UP, VK_RIGHT, VK_DOWN, VK_ESCAPE, VK_PRIOR, VK_NEXT, VK_HOME, VK_END, VK_F5, VK_F11})
                    if (GetAsyncKeyState(code) & 0x8000) { current = code; break; }
            }
            if (current && current != previousKey_) {
                wchar_t name[48]{};
                GetKeyNameTextW((MapVirtualKeyW(current, MAPVK_VK_TO_VSC) << 16) | (current >= VK_PRIOR && current <= VK_DOWN ? 1 << 24 : 0), name, 48);
                std::wstring label;
                if (GetAsyncKeyState(VK_CONTROL) & 0x8000) label += L"Ctrl + ";
                if (GetAsyncKeyState(VK_SHIFT) & 0x8000) label += L"Shift + ";
                if (GetAsyncKeyState(VK_MENU) & 0x8000) label += L"Alt + ";
                label += name;
                repeats_ = label == keyLabel_ ? repeats_ + 1 : 1;
                keyLabel_ = std::move(label);
                keyTick_ = now;
                refresh = true;
            }
            previousKey_ = current;
        }
        if (refresh) InvalidateRect(visual_, nullptr, FALSE);
    }
    void draw(HDC dc) const {
        RECT area{};
        GetClientRect(visual_, &area);
        auto buffer = CreateCompatibleDC(dc);
        auto surface = CreateCompatibleBitmap(dc, area.right, area.bottom);
        auto previous = SelectObject(buffer, surface);
        auto background = CreateSolidBrush(clear);
        FillRect(buffer, &area, background);
        DeleteObject(background);
        SelectObject(buffer, GetStockObject(HOLLOW_BRUSH));
        auto pen = CreatePen(PS_SOLID, 4, RGB(248, 62, 52));
        auto oldPen = SelectObject(buffer, pen);
        auto font = CreateFontW(-24, 0, 0, 0, FW_SEMIBOLD, 0, 0, 0, DEFAULT_CHARSET, 0, 0, ANTIALIASED_QUALITY, 0, L"Segoe UI");
        auto oldFont = SelectObject(buffer, font);
        SetBkColor(buffer, RGB(31, 31, 31));
        SetTextColor(buffer, RGB(255, 255, 255));
        for (const auto &mark : marks_) {
            if (mark.tool == 7) TextOutW(buffer, mark.from.x, mark.from.y, mark.text.c_str(), static_cast<int>(mark.text.size()));
            else if (mark.tool == 6) Rectangle(buffer, std::min(mark.from.x, mark.to.x), std::min(mark.from.y, mark.to.y),
                std::max(mark.from.x, mark.to.x), std::max(mark.from.y, mark.to.y));
            else {
                MoveToEx(buffer, mark.from.x, mark.from.y, nullptr);
                LineTo(buffer, mark.to.x, mark.to.y);
                const auto angle = std::atan2(mark.from.y - mark.to.y, mark.from.x - mark.to.x);
                for (auto offset : {-.5, .5}) {
                    MoveToEx(buffer, mark.to.x, mark.to.y, nullptr);
                    LineTo(buffer, mark.to.x + static_cast<int>(20 * std::cos(angle + offset)), mark.to.y + static_cast<int>(20 * std::sin(angle + offset)));
                }
            }
        }
        if (trail_.size() > 1) {
            MoveToEx(buffer, trail_.front().x, trail_.front().y, nullptr);
            for (auto point : trail_) LineTo(buffer, point.x, point.y);
        }
        if ((effects_ & 1) && PtInRect(&area, pointer_)) Ellipse(buffer, pointer_.x-18, pointer_.y-18, pointer_.x+18, pointer_.y+18);
        if (pulseTick_) {
            const int radius = 6 + static_cast<int>((GetTickCount64() - pulseTick_) / 10);
            Ellipse(buffer, pulse_.x-radius, pulse_.y-radius, pulse_.x+radius, pulse_.y+radius);
        }
        if ((effects_ & 8) && PtInRect(&area, pointer_) && area.right >= 160 && area.bottom >= 120) {
            auto screen = GetDC(nullptr);
            const int left = pointer_.x + 186 < area.right ? pointer_.x + 24 : std::max(0L, pointer_.x - 184);
            const int top = std::clamp(pointer_.y - 60, 0L, area.bottom - 120);
            StretchBlt(buffer, left, top, 160, 120, screen, region_.left + std::clamp(pointer_.x - 40, 0L, area.right - 80),
                region_.top + std::clamp(pointer_.y - 30, 0L, area.bottom - 60), 80, 60, SRCCOPY);
            ReleaseDC(nullptr, screen);
            Rectangle(buffer, left, top, left + 160, top + 120);
        }
        if (keyTick_) {
            const auto label = L"  " + keyLabel_ + (repeats_ > 1 ? L" × " + std::to_wstring(repeats_) : L"") + L"  ";
            TextOutW(buffer, 12, area.bottom - 48, label.c_str(), static_cast<int>(label.size()));
        }
        BitBlt(dc, 0, 0, area.right, area.bottom, buffer, 0, 0, SRCCOPY);
        SelectObject(buffer, oldFont);
        SelectObject(buffer, oldPen);
        SelectObject(buffer, previous);
        DeleteObject(font);
        DeleteObject(pen);
        DeleteObject(surface);
        DeleteDC(buffer);
    }
public:
    ~RecordingOverlay() { close(); }
    void close() {
        if (input_) DestroyWindow(input_);
        if (visual_) DestroyWindow(visual_);
        input_ = visual_ = nullptr;
        marks_.clear(); trail_.clear(); keyLabel_.clear();
        effects_ = repeats_ = 0;
        tool_ = 4; previousKey_ = 0;
        pulseTick_ = keyTick_ = 0;
        paused_ = dragging_ = leftDown_ = false;
    }
    void prepare(RECT region, bool english) { close(); region_ = region; english_ = english; }
    void pause(bool paused) { paused_ = paused; keyTick_ = pulseTick_ = 0; trail_.clear(); if (visual_) InvalidateRect(visual_, nullptr, FALSE); }
    unsigned flags() const { return (1u << tool_) | (effects_ << 10); }
#ifdef WINONE_CAPTURE_PRIVATE_PROBE
    HWND inputForTest() const { return input_; }
    size_t marksForTest() const { return marks_.size(); }
#endif
    void action(int command) {
        if (!visual_) {
            WNDCLASSW type{};
            type.lpfnWndProc = procedure;
            type.hInstance = GetModuleHandleW(nullptr);
            type.hCursor = LoadCursorW(nullptr, IDC_CROSS);
            type.lpszClassName = L"WinOne.Recording.Markup";
            RegisterClassW(&type);
            const DWORD style = WS_EX_LAYERED | WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE;
            auto create = [&](DWORD flags) { return CreateWindowExW(flags, type.lpszClassName, nullptr, WS_POPUP,
                region_.left, region_.top, region_.right - region_.left, region_.bottom - region_.top, nullptr, nullptr, type.hInstance, this); };
            visual_ = create(style | WS_EX_TRANSPARENT);
            input_ = create(style);
            if (!visual_ || !input_) { close(); throw std::runtime_error("Cannot create recording layer"); }
            SetLayeredWindowAttributes(visual_, clear, 255, LWA_COLORKEY);
            SetLayeredWindowAttributes(input_, 0, 1, LWA_ALPHA);
            ShowWindow(visual_, SW_SHOWNOACTIVATE);
        }
        dragging_ = false;
        if (GetCapture() == input_) ReleaseCapture();
        if (command >= 4 && command <= 7) tool_ = command;
        if (command == 8 && !marks_.empty()) marks_.pop_back();
        if (command == 9) marks_.clear();
        if (command >= 10 && command <= 14) effects_ ^= 1u << (command - 10);
        if (!(effects_ & 16)) { keyTick_ = 0; repeats_ = 0; keyLabel_.clear(); }
        if (!(effects_ & 4)) trail_.clear();
        if (!(effects_ & 2)) pulseTick_ = 0;
        if (effects_) SetTimer(visual_, 1, 32, nullptr);
        else KillTimer(visual_, 1);
        ShowWindow(input_, tool_ == 4 ? SW_HIDE : SW_SHOWNOACTIVATE);
        InvalidateRect(visual_, nullptr, FALSE);
    }
};
}
