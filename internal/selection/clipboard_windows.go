//go:build windows

package selection

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Only verified copyable requests enter this path. Keep the
// transaction in the Host: cancellation can kill the UIA worker, but must not
// kill the owner responsible for restoring the user's clipboard.
const copyInputMarker = uintptr(0x574F5345)

var clipboardSlot = make(chan struct{}, 1)
var physicalCopyRevision atomic.Uint64
var kernel32 = windows.NewLazySystemDLL("kernel32.dll")
var gdi32 = windows.NewLazySystemDLL("gdi32.dll")

type clipboardFormat struct {
	format uint32
	data   []byte
	bitmap uintptr
}

func cloneClipboardBitmap(handle uintptr) uintptr {
	copy, _, _ := user32.NewProc("CopyImage").Call(handle, 0, 0, 0, 0)
	return copy
}

func freeClipboardHandle(format uint32, handle uintptr) {
	if handle == 0 {
		return
	}
	if format == 2 {
		gdi32.NewProc("DeleteObject").Call(handle)
	} else {
		kernel32.NewProc("GlobalFree").Call(handle)
	}
}

func clipboardSequence() uintptr {
	n, _, _ := user32.NewProc("GetClipboardSequenceNumber").Call()
	return n
}

func openClipboard(deadline time.Time) error {
	return openClipboardFor(0, deadline)
}

func openClipboardFor(owner uintptr, deadline time.Time) error {
	// Dense yield attempts catch brief hand-offs before sleeping, and jittered
	// 1-3ms waits drift out of phase with clipboard managers polling on fixed
	// timers (following mioclip's clipboard lock strategy).
	for attempt := 0; ; attempt++ {
		if ok, _, _ := user32.NewProc("OpenClipboard").Call(owner); ok != 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("剪贴板正被其他程序占用")
		}
		if attempt < 25 {
			runtime.Gosched()
		} else {
			time.Sleep(time.Duration(1+attempt%3) * time.Millisecond)
		}
	}
}

func clipboardBytes(format uint32, limit uintptr) ([]byte, error) {
	handle, _, _ := user32.NewProc("GetClipboardData").Call(uintptr(format))
	if handle == 0 {
		return nil, errors.New("无法读取剪贴板格式")
	}
	size, _, _ := kernel32.NewProc("GlobalSize").Call(handle)
	if size == 0 || size > limit {
		return nil, errors.New("剪贴板格式无法安全保存")
	}
	ptr, _, _ := kernel32.NewProc("GlobalLock").Call(handle)
	if ptr == 0 {
		return nil, errors.New("无法锁定剪贴板格式")
	}
	defer kernel32.NewProc("GlobalUnlock").Call(handle)
	data := make([]byte, int(size))
	kernel32.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&data[0])), ptr, size)
	return data, nil
}

// GDI/metafile/owner-display formats are handles rather than global-memory
// bytes. Refuse the compatibility copy instead of losing any of those formats.
func memoryClipboardFormat(format uint32) bool {
	return (format >= 1 && format <= 17 && format != 2 && format != 3 && format != 9 && format != 14) || format >= 0xC000
}

// OLE's transport descriptors refer to the previous owner/data object. They
// are not user payloads and cannot be replayed after replacing that owner.
func clipboardTransportFormat(name string) bool {
	switch name {
	case "DataObject", "Ole Private Data",
		"ExcludeClipboardContentFromMonitorProcessing",
		"CanIncludeInClipboardHistory",
		"CanUploadToCloudClipboard":
		return true
	default:
		return false
	}
}

var (
	clipExcludeFormatsOnce sync.Once
	fmtExcludeMonitor      uint32
	fmtCanIncludeHistory   uint32
	fmtCanUploadCloud      uint32
)

func registerClipboardExcludeFormats() {
	clipExcludeFormatsOnce.Do(func() {
		reg := user32.NewProc("RegisterClipboardFormatW")
		register := func(name string) uint32 {
			ptr, err := windows.UTF16PtrFromString(name)
			if err != nil {
				return 0
			}
			id, _, _ := reg.Call(uintptr(unsafe.Pointer(ptr)))
			return uint32(id)
		}
		fmtExcludeMonitor = register("ExcludeClipboardContentFromMonitorProcessing")
		fmtCanIncludeHistory = register("CanIncludeInClipboardHistory")
		fmtCanUploadCloud = register("CanUploadToCloudClipboard")
	})
}

func setClipboardExcludeMarkersLocked() {
	registerClipboardExcludeFormats()
	writeZeroDWORD := func(format uint32) {
		if format == 0 {
			return
		}
		h, _, _ := kernel32.NewProc("GlobalAlloc").Call(0x0042, 4) // GHND (GMEM_MOVEABLE|GMEM_ZEROINIT)
		if h == 0 {
			return
		}
		if ok, _, _ := user32.NewProc("SetClipboardData").Call(uintptr(format), h); ok == 0 {
			kernel32.NewProc("GlobalFree").Call(h)
		}
	}
	writeZeroDWORD(fmtExcludeMonitor)
	writeZeroDWORD(fmtCanIncludeHistory)
	writeZeroDWORD(fmtCanUploadCloud)
}

// Windows regenerates CF_TEXT/CF_OEMTEXT/CF_LOCALE from CF_UNICODETEXT.
// Skipping them avoids redundant copies and potential restore corruption.
func synthesizedTextFormat(format uint32) bool {
	return format == 1 || format == 7 || format == 16
}

// coaxDelayedRender asks a delayed-rendering clipboard owner to materialize
// CF_UNICODETEXT before we acquire the Win32 clipboard lock. Some apps call
// OpenClipboard inside WM_RENDERFORMAT and otherwise stall ~1s against our lock.
func coaxDelayedRender(expectedPID uint32) {
	owner, _, _ := user32.NewProc("GetClipboardOwner").Call()
	if owner == 0 {
		return
	}
	var ownerPID uint32
	procGetWindowThreadID.Call(owner, uintptr(unsafe.Pointer(&ownerPID)))
	if ownerPID != expectedPID {
		return
	}
	var ignored uintptr
	// WM_RENDERFORMAT = 0x0305, CF_UNICODETEXT = 13, SMTO_ABORTIFHUNG = 0x0002.
	user32.NewProc("SendMessageTimeoutW").Call(owner, 0x0305, 13, 0, 0x0002, 120, uintptr(unsafe.Pointer(&ignored)))
}

// waitClipboardChange polls GetClipboardSequenceNumber densely for the first
// 25ms (winning races against clipboard managers) and then with 2ms sleeps
// until deadline or context cancellation.
func waitClipboardChange(ctx context.Context, before uintptr, budget time.Duration) (uintptr, bool) {
	started := time.Now()
	deadline := started.Add(budget)
	spinUntil := started.Add(25 * time.Millisecond)
	for {
		if seq := clipboardSequence(); seq != before {
			return seq, true
		}
		if ctx.Err() != nil {
			return before, false
		}
		now := time.Now()
		if !now.Before(deadline) {
			return before, false
		}
		if now.Before(spinUntil) {
			runtime.Gosched()
		} else {
			time.Sleep(2 * time.Millisecond)
		}
	}
}

func snapshotClipboard() ([]clipboardFormat, uintptr, error) {
	if err := openClipboard(time.Now().Add(150 * time.Millisecond)); err != nil {
		return nil, 0, err
	}
	defer user32.NewProc("CloseClipboard").Call()
	var saved []clipboardFormat
	complete := false
	defer func() {
		if !complete {
			for _, item := range saved {
				freeClipboardHandle(2, item.bitmap)
			}
		}
	}()
	budget := uintptr(64 << 20)
	var imageFormat uintptr
	for format := uintptr(0); ; {
		format, _, _ = user32.NewProc("EnumClipboardFormats").Call(format)
		if format == 0 {
			break
		}
		if synthesizedTextFormat(uint32(format)) {
			continue
		}
		var name [128]uint16
		user32.NewProc("GetClipboardFormatNameW").Call(format, uintptr(unsafe.Pointer(&name[0])), 128)
		if clipboardTransportFormat(windows.UTF16ToString(name[:])) {
			continue
		}
		// EnumClipboardFormats lists originals before Windows-generated
		// conversions. Preserve the original image representation only; setting
		// a synthesized DIB later can replace a perfectly valid bitmap.
		if format == 2 || format == 8 || format == 17 {
			if imageFormat != 0 {
				continue
			}
			imageFormat = format
		}
		if format == 2 {
			// CF_BITMAP is a GDI handle, not bytes. Preserve an independent
			// bitmap: recreating it from synthesized DIBs can change pixels.
			handle, _, _ := user32.NewProc("GetClipboardData").Call(format)
			bitmap := cloneClipboardBitmap(handle)
			if bitmap == 0 {
				return nil, 0, errors.New("无法保存剪贴板图片")
			}
			saved = append(saved, clipboardFormat{format: 2, bitmap: bitmap})
			continue
		}
		if !memoryClipboardFormat(uint32(format)) {
			return nil, 0, errors.New("剪贴板含不支持保留的格式，已跳过兼容复制")
		}
		data, err := clipboardBytes(uint32(format), budget)
		if err != nil {
			return nil, 0, err
		}
		budget -= uintptr(len(data))
		if os.Getenv("WINONE_SELECTION_DIAGNOSTICS") == "1" {
			fmt.Fprintf(os.Stderr, "selection clipboard format: id=%d name=%s bytes=%d\n", format, windows.UTF16ToString(name[:]), len(data))
		}
		saved = append(saved, clipboardFormat{format: uint32(format), data: data})
	}
	complete = true
	return saved, clipboardSequence(), nil
}

// The caller holds the same clipboard lock used to read the fresh text.
// Releasing it between read and restore allows viewers and delayed formats to
// change the sequence and made restoration spuriously skip valid snapshots.
func restoreClipboardLocked(saved []clipboardFormat) error {
	handles := make([]uintptr, len(saved))
	defer func() {
		for i, h := range handles {
			freeClipboardHandle(saved[i].format, h)
		}
	}()
	for i, item := range saved {
		if item.bitmap != 0 {
			handles[i] = cloneClipboardBitmap(item.bitmap)
			if handles[i] == 0 {
				return errors.New("无法准备剪贴板图片恢复")
			}
			continue
		}
		h, _, _ := kernel32.NewProc("GlobalAlloc").Call(2, uintptr(len(item.data)))
		if h == 0 {
			return errors.New("无法准备剪贴板恢复")
		}
		handles[i] = h
		ptr, _, _ := kernel32.NewProc("GlobalLock").Call(h)
		if ptr == 0 {
			return errors.New("无法准备剪贴板恢复数据")
		}
		kernel32.NewProc("RtlMoveMemory").Call(ptr, uintptr(unsafe.Pointer(&item.data[0])), uintptr(len(item.data)))
		kernel32.NewProc("GlobalUnlock").Call(h)
	}
	if ok, _, _ := user32.NewProc("EmptyClipboard").Call(); ok == 0 {
		return errors.New("无法恢复剪贴板")
	}
	for i, item := range saved {
		if ok, _, _ := user32.NewProc("SetClipboardData").Call(uintptr(item.format), handles[i]); ok == 0 {
			return errors.New("剪贴板格式恢复失败")
		}
		handles[i] = 0 // ownership transferred to Windows
	}
	if len(saved) > 0 {
		setClipboardExcludeMarkersLocked()
	}
	return nil
}

type copyKeyInput struct {
	Type        uint32
	Padding     uint32
	Key, Scan   uint16
	Flags, Time uint32
	Extra       uintptr
	Unused      [8]byte
}

func compatibilityCopyInputs() []copyKeyInput {
	// Ctrl+Insert is the Windows/Qt copy chord without Ctrl+C's terminal
	// interrupt meaning. No process or control class needs a special rule.
	return []copyKeyInput{{Type: 1, Key: 0x11, Extra: copyInputMarker}, {Type: 1, Key: 0x2d, Flags: 1, Extra: copyInputMarker}, {Type: 1, Key: 0x2d, Flags: 3, Extra: copyInputMarker}, {Type: 1, Key: 0x11, Flags: 2, Extra: copyInputMarker}}
}

func compatibilityCtrlCInputs() []copyKeyInput {
	// Secondary fallback for standard GUI applications (e.g. Electron/WebView/PDF
	// viewers) that implement Ctrl+C but ignore Ctrl+Insert. Terminals are excluded
	// explicitly so Ctrl+C can never send SIGINT.
	return []copyKeyInput{{Type: 1, Key: 0x11, Extra: copyInputMarker}, {Type: 1, Key: 0x43, Extra: copyInputMarker}, {Type: 1, Key: 0x43, Flags: 2, Extra: copyInputMarker}, {Type: 1, Key: 0x11, Flags: 2, Extra: copyInputMarker}}
}

func isTerminalProcess(executable string) bool {
	if executable == "" {
		return false
	}
	base := executable
	if idx := strings.LastIndexAny(base, `\/`); idx >= 0 {
		base = base[idx+1:]
	}
	switch strings.ToLower(base) {
	case "cmd.exe", "powershell.exe", "pwsh.exe", "conhost.exe", "openconsole.exe",
		"windowsterminal.exe", "wt.exe", "mintty.exe", "putty.exe", "kitty.exe",
		"xshell.exe", "mobaxterm.exe", "securecrt.exe", "alacritty.exe",
		"wezterm-gui.exe", "hyper.exe", "tabby.exe", "terminus.exe", "conemu.exe",
		"conemu64.exe", "cmder.exe", "herdr-app.exe", "bash.exe", "wsl.exe",
		"ubuntu.exe", "git-bash.exe":
		return true
	default:
		return strings.HasPrefix(strings.ToLower(base), "mobaxterm_")
	}
}

func processImagePath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(process, 0, &buf[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

// isTerminalWindowClass avoids sending Ctrl+C to console hosts or embedded
// terminal window classes even when launched under a custom executable name.
func isTerminalWindowClass(window uintptr) bool {
	if window == 0 {
		return false
	}
	var buf [128]uint16
	n, _, _ := user32.NewProc("GetClassNameW").Call(window, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	class := strings.ToLower(windows.UTF16ToString(buf[:n]))
	return class == "consolewindowclass" || class == "cascadia_hosting_window_class" || class == "mintty" || class == "putty"
}

func allowCtrlCFallback(window uintptr, pid uint32, executable string) bool {
	if isTerminalProcess(executable) || isTerminalWindowClass(window) {
		return false
	}
	return true
}

func sendCopyChord(keys []copyKeyInput) error {
	count, _, _ := user32.NewProc("SendInput").Call(uintptr(len(keys)), uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0]))
	if count != uintptr(len(keys)) {
		// Release only keys this transaction actually pressed; a partial
		// SendInput must not leave Ctrl or Insert/C held in the user's application.
		if count > 0 {
			releases := keys[2:]
			user32.NewProc("SendInput").Call(uintptr(len(releases)), uintptr(unsafe.Pointer(&releases[0])), unsafe.Sizeof(releases[0]))
		}
		return errors.New("目标程序未接受兼容复制按键")
	}
	return nil
}

// The native state read stays at this boundary; the wait must also observe
// cancellation and source changes while the selection chord is released.
func waitForCopyReady(ctx context.Context, check func() (current, released bool)) error {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		current, released := check()
		if !current {
			return context.Canceled
		}
		if released {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func copySelection(ctx context.Context, event Event) (result Selection, failure error) {
	stage := "admission"
	defer func() {
		if os.Getenv("WINONE_SELECTION_DIAGNOSTICS") == "1" {
			fmt.Fprintf(os.Stderr, "selection copy: stage=%s status=%s\n", stage, result.Status)
		}
	}()
	select {
	case clipboardSlot <- struct{}{}:
		defer func() { <-clipboardSlot }()
	case <-ctx.Done():
		return Selection{}, ctx.Err()
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	current := func() bool { window, pid := Foreground(); return window == event.Window && pid == event.ProcessID }
	// Copy must never turn Ctrl+C into an interrupt or alter a held shortcut.
	if !current() || ctx.Err() != nil {
		return Selection{Status: "stale"}, nil
	}
	ready := func() (bool, bool) {
		for _, key := range []uintptr{0x10, 0x11, 0x12, 0x5b, 0x5c, 0x2d, 0x43} {
			if modifier(key) {
				return current(), false
			}
		}
		return current(), true
	}
	if err := waitForCopyReady(ctx, ready); err != nil {
		return Selection{}, err
	}
	// Prepare restoration before sending input; a window creation failure must
	// not leave the application's copied text in place of the original data.
	class, _ := windows.UTF16PtrFromString("STATIC")
	restoreOwner, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if restoreOwner == 0 {
		return Selection{}, errors.New("无法创建剪贴板恢复窗口")
	}
	defer user32.NewProc("DestroyWindow").Call(restoreOwner)
	saved, before, err := snapshotClipboard()
	defer func() {
		for _, item := range saved {
			freeClipboardHandle(2, item.bitmap)
		}
	}()
	stage = "snapshot"
	if err != nil {
		return Selection{}, err
	}
	if sameSource, released := ready(); !sameSource || !released || ctx.Err() != nil || clipboardSequence() != before {
		return Selection{Status: "stale"}, nil
	}
	copyRevision := physicalCopyRevision.Load()
	stage = "copy"
	if err := sendCopyChord(compatibilityCopyInputs()); err != nil {
		return Selection{}, err
	}
	ctrlInsertBudget := 110 * time.Millisecond
	canTryCtrlC := allowCtrlCFallback(event.Window, event.ProcessID, processImagePath(event.ProcessID))
	if !canTryCtrlC {
		ctrlInsertBudget = 300 * time.Millisecond
	}
	_, changed := waitClipboardChange(ctx, before, ctrlInsertBudget)
	if !changed && canTryCtrlC && ctx.Err() == nil && current() && physicalCopyRevision.Load() == copyRevision {
		if sameSource, released := ready(); sameSource && released {
			stage = "copy-ctrl-c"
			if err := sendCopyChord(compatibilityCtrlCInputs()); err != nil {
				return Selection{}, err
			}
			_, changed = waitClipboardChange(ctx, before, 200*time.Millisecond)
		}
	}
	if !changed {
		if ctx.Err() != nil {
			return Selection{}, ctx.Err()
		}
		return Selection{Status: "empty"}, nil
	}
	coaxDelayedRender(event.ProcessID)
	if err := openClipboardFor(restoreOwner, time.Now().Add(450*time.Millisecond)); err != nil {
		return Selection{}, err
	}
	defer user32.NewProc("CloseClipboard").Call()
	owner, _, _ := user32.NewProc("GetClipboardOwner").Call()
	var pid uint32
	if owner != 0 {
		procGetWindowThreadID.Call(owner, uintptr(unsafe.Pointer(&pid)))
	}
	// A different owner may be the user's concurrent copy. Leave it intact.
	// Note: some apps (e.g. OpenClipboard(NULL) writers or UWP/brokered apps)
	// leave owner == 0; allow owner == 0 only when no physical copy chord ran.
	if (owner != 0 && pid != event.ProcessID) || physicalCopyRevision.Load() != copyRevision {
		if os.Getenv("WINONE_SELECTION_DIAGNOSTICS") == "1" {
			fmt.Fprintf(os.Stderr, "selection copy owner: expected=%d actual=%d\n", event.ProcessID, pid)
		}
		return Selection{Status: "stale"}, nil
	}
	defer func() {
		if err := restoreClipboardLocked(saved); err != nil {
			failure = err
			result = Selection{}
		}
	}()
	stage = "read"
	if !current() || ctx.Err() != nil {
		return Selection{Status: "stale"}, nil
	}
	// A file selection may also publish display names as Unicode text. Its
	// actual payload identifies it as files, without a list of source apps.
	if files, _, _ := user32.NewProc("IsClipboardFormatAvailable").Call(15); files != 0 {
		return Selection{Status: "unsupported"}, nil
	}
	text, readStatus := readClipboardTextLocked()
	if readStatus != "" {
		return Selection{Status: readStatus}, nil
	}
	if len(text) > 65536 {
		return Selection{Status: "too_large"}, nil
	}
	if strings.TrimSpace(text) == "" {
		return Selection{Status: "empty"}, nil
	}
	return Selection{Status: "selected", Text: text}, nil
}

// readClipboardTextLocked reads CF_UNICODETEXT first and falls back to CF_TEXT
// converted via MultiByteToWideChar(CP_ACP) for legacy non-Unicode controls.
func readClipboardTextLocked() (string, string) {
	if data, err := clipboardBytes(13, 131074); err == nil {
		units := make([]uint16, 0, len(data)/2)
		for i := 0; i+1 < len(data); i += 2 {
			unit := uint16(data[i]) | uint16(data[i+1])<<8
			if unit == 0 {
				break
			}
			units = append(units, unit)
		}
		return string(utf16.Decode(units)), ""
	}
	ansi, err := clipboardBytes(1, 65537)
	if err != nil {
		return "", "unavailable"
	}
	for i, b := range ansi {
		if b == 0 {
			ansi = ansi[:i]
			break
		}
	}
	if len(ansi) == 0 {
		return "", "empty"
	}
	needed, _, _ := kernel32.NewProc("MultiByteToWideChar").Call(0, 0, uintptr(unsafe.Pointer(&ansi[0])), uintptr(len(ansi)), 0, 0)
	if needed == 0 {
		return "", "unavailable"
	}
	buf := make([]uint16, needed)
	converted, _, _ := kernel32.NewProc("MultiByteToWideChar").Call(0, 0, uintptr(unsafe.Pointer(&ansi[0])), uintptr(len(ansi)), uintptr(unsafe.Pointer(&buf[0])), needed)
	if converted == 0 {
		return "", "unavailable"
	}
	return string(utf16.Decode(buf[:converted])), ""
}
