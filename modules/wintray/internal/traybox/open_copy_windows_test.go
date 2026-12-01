//go:build windows

package traybox

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/lxn/win"
)

// Run the actual menu-open path inside a renamed process. Collection already
// maps that process to its source; opening must keep the same identity rules.
func TestOpenRecordedCopy(t *testing.T) {
	if source := os.Getenv("WINTRAY_OPEN_COPY_SOURCE"); source != "" {
		fixture := startFakeShell(t)
		fixture.mu.Lock()
		fixture.onEvent = func(hwnd win.HWND, _, event uintptr) {
			if uint32(event) == win.WM_LBUTTONUP {
				win.ShowWindow(hwnd, win.SW_SHOWNOACTIVATE)
			}
		}
		fixture.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		err := OpenAutomatically(ctx, Icon{owner: uint32(fixture.program), ExePath: canonicalIconPath(source), callback: testCallback, uid: 7})
		if os.Getenv("WINTRAY_OPEN_COPY_ACCEPT") == "1" {
			if err != nil {
				t.Fatalf("recorded copy could not open: %v", err)
			}
			waitFor(t, "recorded copy window", func() bool { return win.IsWindowVisible(fixture.program) })
		} else {
			if err == nil {
				t.Fatal("unverified copy accepted")
			}
			_, events, _ := fixture.snapshot()
			if len(events) != 0 || win.IsWindowVisible(fixture.program) {
				t.Fatal("unverified copy received an open action")
			}
		}
		return
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, record string
		accept       bool
	}{
		{"administrator copy", "grant.json", true},
		{"ordinary copy", "launch.json", true},
		{"no record", "", false},
		{"wrong image", "grant.json", false},
		{"other source", "grant.json", false},
		{"changed source", "grant.json", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "Example.exe")
			actual := filepath.Join(dir, "runtime", "Example-copy.exe")
			if err := os.Mkdir(filepath.Dir(actual), 0700); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{source, actual} {
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.record != "" {
				recordSource, recordImage := source, filepath.Base(actual)
				if tc.name == "wrong image" {
					recordImage = "Other.exe"
				}
				if tc.name == "other source" {
					recordSource = filepath.Join(dir, "Other.exe")
					if err := os.WriteFile(recordSource, data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				record, err := json.Marshal(map[string]string{"image": recordImage, "source": recordSource})
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(filepath.Dir(actual), tc.record), record, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "changed source" {
				changed := append([]byte(nil), data...)
				changed[len(changed)-1] ^= 1
				if err := os.WriteFile(source, changed, 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, actual, "-test.run=^TestOpenRecordedCopy$", "-test.v")
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			cmd.Env = append(os.Environ(), "WINTRAY_OPEN_COPY_SOURCE="+source, "WINTRAY_OPEN_COPY_ACCEPT=0")
			if tc.accept {
				cmd.Env = append(cmd.Env, "WINTRAY_OPEN_COPY_ACCEPT=1")
			}
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("copy open check: %v\n%s", err, output)
			}
		})
	}
}
