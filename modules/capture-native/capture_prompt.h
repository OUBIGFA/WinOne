#pragma once
#include <windows.h>
#include <optional>
#include <string>

namespace winone::capture {
struct CapturePrompt {
    const wchar_t *title;
    std::wstring value;
    bool english;

    static INT_PTR CALLBACK handle(HWND dialog, UINT message, WPARAM command, LPARAM param) {
        if (message == WM_INITDIALOG) {
            auto &data = *reinterpret_cast<CapturePrompt *>(param);
            SetWindowLongPtrW(dialog, DWLP_USER, param);
            SetWindowTextW(dialog, data.title);
            const auto scale = GetDpiForWindow(dialog);
            auto unit = [scale](int pixels) { return MulDiv(pixels, scale, 96); };
            auto create = [&](LPCWSTR name, LPCWSTR text, DWORD style, int id, int left, int top, int width) {
                auto control = CreateWindowExW(id == 101 ? WS_EX_CLIENTEDGE : 0, name, text,
                    WS_CHILD | WS_VISIBLE | WS_TABSTOP | style, unit(left), unit(top), unit(width), unit(32),
                    dialog, reinterpret_cast<HMENU>(static_cast<INT_PTR>(id)), GetModuleHandleW(nullptr), nullptr);
                SendMessageW(control, WM_SETFONT, SendMessageW(dialog, WM_GETFONT, 0, 0), TRUE);
                return control;
            };
            auto edit = create(L"EDIT", data.value.c_str(), ES_AUTOHSCROLL, 101, 16, 16, 350);
            SendMessageW(edit, EM_SETLIMITTEXT, 128, 0);
            SendMessageW(edit, EM_SETSEL, 0, -1);
            create(L"BUTTON", data.english ? L"OK" : L"确定", BS_DEFPUSHBUTTON, IDOK, 174, 64, 92);
            create(L"BUTTON", data.english ? L"Cancel" : L"取消", BS_PUSHBUTTON, IDCANCEL, 274, 64, 92);
            RECT size{0, 0, unit(382), unit(112)};
            AdjustWindowRectExForDpi(&size, GetWindowLongW(dialog, GWL_STYLE), FALSE, 0, scale);
            MONITORINFO monitor{sizeof(monitor)};
            GetMonitorInfoW(MonitorFromWindow(dialog, MONITOR_DEFAULTTONEAREST), &monitor);
            const int width = size.right - size.left, height = size.bottom - size.top;
            SetWindowPos(dialog, HWND_TOPMOST, (monitor.rcWork.left + monitor.rcWork.right - width) / 2,
                (monitor.rcWork.top + monitor.rcWork.bottom - height) / 2, width, height, 0);
            SetFocus(edit);
            return FALSE;
        }
        if (message != WM_COMMAND || (LOWORD(command) != IDOK && LOWORD(command) != IDCANCEL)) return FALSE;
        auto &data = *reinterpret_cast<CapturePrompt *>(GetWindowLongPtrW(dialog, DWLP_USER));
        wchar_t text[129]{};
        GetDlgItemTextW(dialog, 101, text, 129);
        data.value = text;
        EndDialog(dialog, LOWORD(command));
        return TRUE;
    }

    std::optional<std::wstring> show(HWND owner) {
        struct Template {
            DLGTEMPLATE dialog;
            WORD menu, windowClass, caption, size;
            wchar_t font[16];
        };
        alignas(DWORD) Template layout{{WS_POPUP | WS_CAPTION | WS_SYSMENU | DS_SETFONT | DS_CENTER | DS_MODALFRAME, WS_EX_TOOLWINDOW, 0, 0, 0, 200, 80},
                 0, 0, 0, 10, L"Segoe UI"};
        if (DialogBoxIndirectParamW(GetModuleHandleW(nullptr), &layout.dialog, owner, handle, reinterpret_cast<LPARAM>(this)) == IDOK)
            return value;
        return std::nullopt;
    }
};
}
