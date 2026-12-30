//go:build windows

package selection

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	procNextHook          = user32.NewProc("CallNextHookEx")
	procGetForeground     = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadID = user32.NewProc("GetWindowThreadProcessId")
	procWindowFromPoint   = user32.NewProc("WindowFromPoint")
	procGetAncestor       = user32.NewProc("GetAncestor")
	procGetWindowRect     = user32.NewProc("GetWindowRect")
	procGetClassName      = user32.NewProc("GetClassNameW")
	procGetAsyncKeyState  = user32.NewProc("GetAsyncKeyState")
	procGetCursorPos      = user32.NewProc("GetCursorPos")
	procGetCursorInfo     = user32.NewProc("GetCursorInfo")
	procLoadCursor        = user32.NewProc("LoadCursorW")
	procGetMessage        = user32.NewProc("GetMessageW")
	procTranslateMessage  = user32.NewProc("TranslateMessage")
	procDispatchMessage   = user32.NewProc("DispatchMessageW")
	procPeekMessage       = user32.NewProc("PeekMessageW")
	procPostThreadMessage = user32.NewProc("PostThreadMessageW")
	procGetSystemMetrics  = user32.NewProc("GetSystemMetrics")
	procGetDoubleClick    = user32.NewProc("GetDoubleClickTime")
	procSetWindowsHookEx  = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHook = user32.NewProc("UnhookWindowsHookEx")
	procSetWinEventHook   = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent    = user32.NewProc("UnhookWinEvent")
	shell32               = windows.NewLazySystemDLL("shell32.dll")
	procQueryNotifState   = shell32.NewProc("SHQueryUserNotificationState")
)
var activeWatcher atomic.Pointer[Watcher]
var watcherLock sync.Mutex
var mouseCallback = windows.NewCallback(mouseHook)
var keyboardCallback = windows.NewCallback(keyboardHook)
var focusCallback = windows.NewCallback(focusHook)

type Event struct {
	Origin         [2]int32
	OriginValid    bool
	Drag           bool
	Kind           string
	Window         uintptr
	ProcessID      uint32
	Point          [2]int32
	Keyboard       bool
	SelectAll      bool
	TextCursor     bool
	StandardCursor bool
	CursorSampled  bool
	Sequence       uint64
	Timestamp      uint32
}
type cursorInfo struct {
	Size   uint32
	Flags  uint32
	Cursor uintptr
	X, Y   int32
}
type nativeMessage struct {
	Window         uintptr
	ID             uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}
type mouseInput struct {
	X, Y              int32
	Data, Flags, Time uint32
	Extra             uintptr
}
type keyInput struct {
	Key, Scan, Flags, Time uint32
	Extra                  uintptr
}

// Watcher owns only three OS hooks and their message thread. Callbacks enqueue
// metadata; no UIA, disk, clipboard or model work runs on the input thread.
type Watcher struct {
	events      chan Event
	done        chan struct{}
	thread      uint32
	sequence    atomic.Uint64
	foreground  atomic.Uintptr
	gesture     Gesture
	keys        KeyboardGesture
	downCursor  uintptr
	arrowCursor uintptr
	beamCursor  uintptr
	handCursor  uintptr
	mu          sync.Mutex
}

func StartWatcher() (*Watcher, error) {
	watcherLock.Lock()
	if activeWatcher.Load() != nil {
		watcherLock.Unlock()
		return nil, errors.New("划词监听已启动")
	}
	w := &Watcher{events: make(chan Event, 1), done: make(chan struct{})}
	activeWatcher.Store(w)
	watcherLock.Unlock()
	ready := make(chan error, 1)
	go w.run(ready)
	if err := <-ready; err != nil {
		<-w.done
		return nil, err
	}
	return w, nil
}
func (w *Watcher) Events() <-chan Event         { return w.events }
func (w *Watcher) Current(sequence uint64) bool { return w.sequence.Load() == sequence }
func (w *Watcher) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	select {
	case <-w.done:
		return nil
	default:
	}
	if ok, _, err := procPostThreadMessage.Call(uintptr(w.thread), 0x12, 0, 0); ok == 0 {
		return fmt.Errorf("无法停止划词监听: %w", err)
	}
	<-w.done
	return nil
}
func (w *Watcher) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func() { activeWatcher.CompareAndSwap(w, nil); close(w.done) }()
	var msg nativeMessage
	procPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	w.thread = windows.GetCurrentThreadId()
	dx, _, _ := procGetSystemMetrics.Call(68)
	dy, _, _ := procGetSystemMetrics.Call(69)
	double, _, _ := procGetDoubleClick.Call()
	w.gesture = Gesture{DragX: int32(dx), DragY: int32(dy), DoubleClickMilliseconds: uint32(double)}
	w.arrowCursor, _, _ = procLoadCursor.Call(0, 32512) // IDC_ARROW
	w.beamCursor, _, _ = procLoadCursor.Call(0, 32513)  // IDC_IBEAM
	w.handCursor, _, _ = procLoadCursor.Call(0, 32649)  // IDC_HAND
	mouse, _, err := procSetWindowsHookEx.Call(14, mouseCallback, 0, 0)
	if mouse == 0 {
		ready <- err
		return
	}
	defer procUnhookWindowsHook.Call(mouse)
	keyboard, _, err := procSetWindowsHookEx.Call(13, keyboardCallback, 0, 0)
	if keyboard == 0 {
		ready <- err
		return
	}
	defer procUnhookWindowsHook.Call(keyboard)
	focus, _, err := procSetWinEventHook.Call(3, 3, 0, focusCallback, 0, 0, 2)
	if focus == 0 {
		ready <- err
		return
	}
	defer procUnhookWinEvent.Call(focus)
	ready <- nil
	for {
		result, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
func Foreground() (uintptr, uint32) {
	window, _, _ := procGetForeground.Call()
	return window, windowProcessID(window)
}

func windowProcessID(window uintptr) uint32 {
	if window == 0 {
		return 0
	}
	var pid uint32
	procGetWindowThreadID.Call(window, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func windowRect(window uintptr) WindowRect {
	if window == 0 {
		return WindowRect{}
	}
	var rect WindowRect
	if ok, _, _ := procGetWindowRect.Call(window, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return WindowRect{}
	}
	return rect
}

// CursorPosition supplies a real anchor when a keyboard/manual copy has no
// selection rectangles. The toolbar must not default to screen coordinate 0,0.
func CursorPosition() ([2]int32, error) {
	var point [2]int32
	if ok, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&point))); ok == 0 {
		return point, fmt.Errorf("无法定位划词工具栏：%w", err)
	}
	return point, nil
}

func pointerSource(foreground, hit uintptr, down bool) uintptr {
	if down && hit != 0 {
		return hit
	}
	return foreground
}

// pointerReleaseSource resolves the top-level window owning a mouse-up event.
// Low-level hooks fire before the target thread processes WM_LBUTTONDOWN and
// finishes activating an inactive window, so foreground may still be the old
// window on a quick click/drag in a freshly clicked window. When hit matches
// the press-time target, preserve it and verify activation asynchronously.
func pointerReleaseSource(foreground, hit, downWindow uintptr) uintptr {
	if downWindow != 0 {
		if foreground == downWindow {
			return foreground
		}
		if hit == downWindow {
			return hit
		}
	}
	if foreground != 0 {
		return foreground
	}
	return hit
}

func pointerWindow(input *mouseInput) uintptr {
	point := uint64(uint32(input.X)) | uint64(uint32(input.Y))<<32
	hit, _, _ := procWindowFromPoint.Call(uintptr(point))
	if hit == 0 {
		return 0
	}
	root, _, _ := procGetAncestor.Call(hit, 2)
	if root == 0 {
		return hit
	}
	return root
}

func modifier(key uintptr) bool {
	value, _, _ := procGetAsyncKeyState.Call(key)
	return value&0x8000 != 0
}

func currentCursor() uintptr {
	info := cursorInfo{Size: uint32(unsafe.Sizeof(cursorInfo{}))}
	if ok, _, _ := procGetCursorInfo.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0
	}
	return info.Cursor
}

func classifyPointerCursors(down, up, arrow, beam, hand uintptr) (sampled, textCursor, standardCursor bool) {
	if beam == 0 || (down == 0 && up == 0) {
		return false, false, false
	}
	textCursor = down == beam || up == beam
	// Matches selection-hook: when neither endpoint saw IDC_IBEAM, only an
	// arrow or hand release cursor may still represent selectable web/document
	// text; resize/crosshair/custom cursors belong to non-text drags.
	standardCursor = textCursor || up == arrow || up == hand || (up == 0 && (down == arrow || down == hand))
	return true, textCursor, standardCursor
}

func isDesktopOrTaskbarClass(className string) bool {
	switch strings.ToLower(className) {
	case "progman", "workerw", "shell_traywnd", "shell_secondarytraywnd":
		return true
	default:
		return false
	}
}

func isDesktopOrTaskbarWindow(window uintptr) bool {
	if window == 0 {
		return false
	}
	var buf [64]uint16
	n, _, _ := procGetClassName.Call(window, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	return isDesktopOrTaskbarClass(windows.UTF16ToString(buf[:n]))
}

func (w *Watcher) emit(event Event) {
	if event.Kind == "selection" || event.Kind == "dismiss" && !event.Keyboard && event.Window != 0 {
		w.foreground.Store(event.Window)
	}
	event.Sequence = w.sequence.Add(1)
	// Latest input wins, including cancellation. A backlog must not reopen a
	// toolbar for text selected before the user clicked somewhere else.
	select {
	case w.events <- event:
	default:
		select {
		case <-w.events:
		default:
		}
		select {
		case w.events <- event:
		default:
		}
	}
}
func mouseHook(code int32, message uintptr, data unsafe.Pointer) uintptr {
	w := activeWatcher.Load()
	if code >= 0 && w != nil {
		input := (*mouseInput)(data)
		// Same-integrity accessibility and macro input is still a selection.
		// Our compatibility copy is tagged and ignored by both hooks.
		if input.Flags&2 == 0 && input.Extra != copyInputMarker {
			switch message {
			case 0x201:
				window, pid := Foreground()
				// The hook precedes foreground activation. Bind the gesture to
				// the clicked top-level window, then verify it again on release.
				hit := pointerWindow(input)
				source := pointerSource(window, hit, true)
				sourcePID := pid
				if source != window {
					sourcePID = windowProcessID(source)
				}
				w.downCursor = currentCursor()
				shiftOnly := modifier(0x10) && !modifier(0x11) && !modifier(0x12)
				w.gesture.PointerWithRect(true, input.X, input.Y, input.Time, source, windowRect(source), shiftOnly)
				w.emit(Event{Kind: "dismiss", Window: source, ProcessID: sourcePID, Point: [2]int32{input.X, input.Y}, Timestamp: input.Time})
			case 0x202:
				window, _ := Foreground()
				hit := pointerWindow(input)
				source := pointerReleaseSource(window, hit, w.gesture.window)
				upCursor := currentCursor()
				shiftOnly := modifier(0x10) && !modifier(0x11) && !modifier(0x12)
				if w.gesture.PointerWithRect(false, input.X, input.Y, input.Time, source, windowRect(source), shiftOnly) {
					sampled, textCursor, standardCursor := classifyPointerCursors(w.downCursor, upCursor, w.arrowCursor, w.beamCursor, w.handCursor)
					if !textCursor && (isDesktopOrTaskbarWindow(source) || isDesktopOrTaskbarWindow(hit)) {
						break
					}
					w.emit(Event{
						Kind:           "selection",
						Window:         source,
						ProcessID:      windowProcessID(source),
						Point:          [2]int32{input.X, input.Y},
						Origin:         [2]int32{w.gesture.lastOriginX, w.gesture.lastOriginY},
						OriginValid:    true,
						Drag:           w.gesture.lastDrag,
						TextCursor:     textCursor,
						StandardCursor: standardCursor,
						CursorSampled:  sampled,
						Timestamp:      input.Time,
					})
				}
			case 0x204, 0x207, 0x20A, 0x20E:
				window, pid := Foreground()
				w.emit(Event{Kind: "dismiss", Window: window, ProcessID: pid, Point: [2]int32{input.X, input.Y}, Timestamp: input.Time})
			}
		}
	}
	result, _, _ := procNextHook.Call(0, uintptr(code), message, uintptr(data))
	return result
}
func keyboardHook(code int32, message uintptr, data unsafe.Pointer) uintptr {
	w := activeWatcher.Load()
	if code >= 0 && w != nil {
		input := (*keyInput)(data)
		if input.Flags&2 == 0 && input.Extra != copyInputMarker {
			isDown := message == 0x100 || message == 0x104
			isUp := message == 0x101 || message == 0x105
			if isDown || isUp {
				shift, ctrl, alt := modifier(0x10), modifier(0x11), modifier(0x12)
				window, pid := Foreground()
				event := Event{Kind: "dismiss", Window: window, ProcessID: pid, Keyboard: true, Timestamp: input.Time}
				if isDown {
					if clipboardShortcut(input.Key, shift, ctrl, alt) {
						physicalCopyRevision.Add(1)
					}
					w.keys.KeyKind(true, input.Key, shift, ctrl, alt)
					if !isModifierOnlyKey(input.Key) {
						w.emit(event)
					}
				}
				if isUp {
					if selected, selectAll := w.keys.KeyKind(false, input.Key, shift, ctrl, alt); selected {
						event.Kind = "selection"
						event.SelectAll = selectAll
						w.emit(event)
					}
				}
			}
		}
	}
	result, _, _ := procNextHook.Call(0, uintptr(code), message, uintptr(data))
	return result
}

// Modifier keys alone (Shift/Ctrl/Alt) are pressed to start Shift+Click or
// Alt+Shift+S shortcuts; they should not cancel an in-flight read or dismiss
// an already-visible toolbar before the user completes the chord.
func isModifierOnlyKey(key uint32) bool {
	switch key {
	case 0x10, 0xA0, 0xA1, // Shift
		0x11, 0xA2, 0xA3, // Ctrl
		0x12, 0xA4, 0xA5: // Alt
		return true
	default:
		return false
	}
}

func focusHook(hook, event, window, object, child, thread, stamp uintptr) uintptr {
	if w := activeWatcher.Load(); w != nil {
		current, _ := Foreground()
		w.emitFocus(window, current)
	}
	return 0
}

func (w *Watcher) emitFocus(window, current uintptr) {
	// WinEvent delivery can lag behind mouse-up/UIA. A notification for the
	// foreground window already sampled by that selection is not a focus loss.
	if window != current || w.foreground.Swap(window) == window {
		return
	}
	w.emit(Event{Kind: "focus", Window: window})
}

var (
	notifStateMu        sync.Mutex
	notifStateCheckedAt int64
	notifStateAllowed   = true
)

// SelectionAllowed checks SHQueryUserNotificationState with a 10s cache
// (matching selection-hook and mioclip) so fullscreen D3D games and
// presentations are not disturbed, while avoiding per-event shell queries.
func SelectionAllowed() bool {
	now := monotonicMilliseconds()
	notifStateMu.Lock()
	if notifStateCheckedAt != 0 && now-notifStateCheckedAt < 10_000 {
		allowed := notifStateAllowed
		notifStateMu.Unlock()
		return allowed
	}
	notifStateMu.Unlock()

	var state uint32
	hr, _, _ := procQueryNotifState.Call(uintptr(unsafe.Pointer(&state)))
	allowed := true
	// QUNS_RUNNING_D3D_FULL_SCREEN = 3, QUNS_PRESENTATION_MODE = 4.
	if hr == 0 && (state == 3 || state == 4) {
		allowed = false
	}
	notifStateMu.Lock()
	notifStateCheckedAt = now
	notifStateAllowed = allowed
	notifStateMu.Unlock()
	return allowed
}

var procGetTickCount64 = kernel32.NewProc("GetTickCount64")

func monotonicMilliseconds() int64 {
	v, _, _ := procGetTickCount64.Call()
	return int64(v)
}
