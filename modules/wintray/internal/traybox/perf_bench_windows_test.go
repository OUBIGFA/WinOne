//go:build windows

package traybox

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"testing"

	"github.com/lxn/win"
)

func BenchmarkExpandSelectionPaths(b *testing.B) {
	self, err := os.Executable()
	if err != nil {
		b.Fatal(err)
	}
	paths := make([]string, 0, 12)
	paths = append(paths, canonicalIconPath(self))
	for i := 1; i < 12; i++ {
		paths = append(paths, fmt.Sprintf(`c:\wintray-bench-only\app-%02d\app-%02d.exe`, i, i))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got := expandSelectionPaths(paths)
		if len(got) < len(paths) {
			b.Fatalf("got %d paths, want at least %d", len(got), len(paths))
		}
	}
}

func BenchmarkSyncRecoveryUnchanged(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	owner := win.CreateWindowEx(win.WS_EX_TOOLWINDOW, syscall.StringToUTF16Ptr("STATIC"), nil, win.WS_POPUP, 0, 0, 0, 0, 0, 0, 0, nil)
	if owner == 0 {
		b.Fatal("create owner window")
	}
	defer win.DestroyWindow(owner)
	// Use a fake external PID slot (explorer/system or non-self window) so syncRecovery builds requests.
	shellWindow, _, _ := procGetShellWindow.Call()
	targetOwner := uint32(owner)
	if shellWindow != 0 {
		targetOwner = uint32(shellWindow)
	}
	l := &listener{
		paths:    map[string]bool{`c:\apps\demo.exe`: true},
		icons:    map[iconID]*trackedIcon{},
		recovery: &recoveryClient{done: make(chan struct{})},
	}
	for i := uint32(1); i <= 12; i++ {
		raw := (trayRequest{message: nimAdd, hwnd: targetOwner, uid: i, flags: nifIcon | nifTip, tip: "Collected"}).bytes()
		id := iconID{hwnd: targetOwner, uid: i}
		req := stateRequest(raw, false)
		put(req, offHWnd, targetOwner)
		put(req, offUID, i)
		var pid uint32
		win.GetWindowThreadProcessId(win.HWND(uintptr(targetOwner)), &pid)
		created, _ := processCreation(pid)
		l.icons[id] = &trackedIcon{
			Icon:            Icon{ExePath: `c:\apps\demo.exe`, owner: targetOwner, uid: i},
			template:        raw,
			seq:             uint64(i),
			revision:        uint64(i),
			recoveryPID:     pid,
			recoveryCreated: created,
		}
		l.recovery.last = append(l.recovery.last, recoveryIcon{Request: req, PID: pid, Created: created})
	}
	// Prime initial sort order once so we measure steady-state unchanged heal ticks.
	_ = l.syncRecovery()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := l.syncRecovery(); err != nil {
			b.Fatal(err)
		}
	}
}
