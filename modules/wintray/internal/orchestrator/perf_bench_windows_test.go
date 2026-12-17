//go:build windows

package orchestrator

import (
	"os"
	"testing"

	"winone/modules/wintray/internal/config"
)

func BenchmarkRunningProcessStartsByPath(b *testing.B) {
	self, err := os.Executable()
	if err != nil {
		b.Fatal(err)
	}
	paths := []string{
		self,
		`C:\WinTray-bench-only\absent-one.exe`,
		`C:\WinTray-bench-only\absent-two.exe`,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		starts := runningProcessStartsByPath(paths)
		if len(starts) == 0 {
			b.Fatal("expected current process start time")
		}
	}
}

func BenchmarkProgramStateStopped(b *testing.B) {
	svc := NewService(NewWin32WindowEnumerator(), NewWin32WindowManager(), &testLogger{})
	entry := config.ManagedAppEntry{Name: "Absent", ExePath: `C:\WinTray-bench-only\absent.exe`}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		state := svc.ProgramState(entry)
		if state.Running {
			b.Fatal("unexpected running state")
		}
	}
}

func BenchmarkProgramStateRunning(b *testing.B) {
	self, err := os.Executable()
	if err != nil {
		b.Fatal(err)
	}
	svc := NewService(NewWin32WindowEnumerator(), NewWin32WindowManager(), &testLogger{})
	entry := config.ManagedAppEntry{Name: "Self", ExePath: self}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		state := svc.ProgramState(entry)
		if !state.Running {
			b.Fatal("expected running state")
		}
	}
}
