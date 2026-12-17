//go:build windows

package worker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"winone/internal/host"
	"winone/modules/wintray/internal/config"
	"winone/modules/wintray/internal/logging"
	"winone/modules/wintray/internal/orchestrator"
	"winone/modules/wintray/internal/tray"
	"winone/modules/wintray/internal/traybox"
)

func waitErrorJob(t *testing.T, r *Runtime, id string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.jobsMu.Lock()
		state := r.jobs[id].State
		r.jobsMu.Unlock()
		if state != "running" {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("job did not finish")
}

func TestOlderJobFailureDoesNotReplaceNewerSuccess(t *testing.T) {
	r := &Runtime{ctx: context.Background(), jobs: map[string]job{}, logger: logging.NewOutput(io.Discard)}
	release := make(chan struct{})
	old := r.startJob(func() (any, error) { <-release; return nil, errors.New("old QQ failure") })
	latest := r.startJob(func() (any, error) { return nil, nil })
	waitErrorJob(t, r, latest.ID)
	close(release)
	waitErrorJob(t, r, old.ID)
	if r.lastError != "" {
		t.Fatalf("old task replaced recovery: %s", r.lastError)
	}
	if r.jobs[old.ID].Error != "old QQ failure" {
		t.Fatal("historical task lost its failure")
	}
}

func TestSuccessfulProgramRetryClearsOnlyItsStartupFailure(t *testing.T) {
	r := &Runtime{}
	r.recordStartupResult("zh-CN", "qq", orchestrator.Result{AppName: "QQ", Message: "program exited before login and tray startup completed"})
	r.recordStartupResult("zh-CN", "other", orchestrator.Result{AppName: "Other", Message: "invalid exe path"})
	r.clearStartupFailure("zh-CN", "qq")
	if strings.Contains(r.startupError, "QQ") || !strings.Contains(r.startupError, "Other") {
		t.Fatalf("wrong failure cleared: %s", r.startupError)
	}
	r.clearStartupFailure("zh-CN", "other")
	if r.startupError != "" {
		t.Fatalf("recovery retained warning: %s", r.startupError)
	}
}

func TestStartupJobDoesNotPolluteBackgroundError(t *testing.T) {
	r := &Runtime{ctx: context.Background(), jobs: map[string]job{}, logger: logging.NewOutput(io.Discard)}
	j := r.startStartupJob(func() (any, error) {
		r.recordStartupResult("zh-CN", "fd", orchestrator.Result{AppName: "FreeDrive", Code: orchestrator.ResultNoWindowManaged, Message: "no window managed"})
		return nil, errors.New(r.startupError)
	})
	waitErrorJob(t, r, j.ID)
	if r.jobs[j.ID].State != "failed" {
		t.Fatalf("startup job state = %s, want failed", r.jobs[j.ID].State)
	}
	if r.lastError != "" {
		t.Fatalf("startup job polluted BackgroundError: %q", r.lastError)
	}
	if !strings.Contains(r.startupError, "FreeDrive") {
		t.Fatalf("startupError = %q, want FreeDrive warning", r.startupError)
	}
}

func TestReconcileStartupFailuresClearsStaleWindowWarningAndRetainsInvalidPath(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	logger := logging.NewOutput(io.Discard)
	svc := orchestrator.NewService(orchestrator.NewWin32WindowEnumerator(), orchestrator.NewWin32WindowManager(), logger)
	r := &Runtime{orchestrator: svc}

	r.recordStartupResult("zh-CN", "running-bg", orchestrator.Result{
		AppName: "FreeDrive",
		Code:    orchestrator.ResultNoWindowManaged,
		Message: "no window managed",
	})
	r.recordStartupResult("zh-CN", "mode-changed", orchestrator.Result{
		AppName: "ModeChanged",
		Code:    orchestrator.ResultNoWindowManaged,
		Message: "no window managed",
	})
	r.recordStartupResult("zh-CN", "broken-path", orchestrator.Result{
		AppName: "BrokenApp",
		Code:    orchestrator.ResultInvalidExePath,
		Message: "invalid exe path",
	})

	settings := config.DefaultSettings()
	settings.Language = "zh-CN"
	settings.ManagedApps = []config.ManagedAppEntry{
		{
			ID:           "running-bg",
			Name:         "FreeDrive",
			ExePath:      self,
			RunOnStartup: true,
			TrayBehavior: config.TrayBehavior{AutoMinimizeAndHideOnLaunch: true},
			Schedule:     config.Schedule{Enabled: true, AutoExitMinutes: 5},
		},
		{
			ID:           "mode-changed",
			Name:         "ModeChanged",
			ExePath:      self,
			RunOnStartup: true,
			TrayBehavior: config.TrayBehavior{AutoMinimizeAndHideOnLaunch: false},
		},
		{
			ID:           "broken-path",
			Name:         "BrokenApp",
			ExePath:      `C:\WinOne-test-missing\missing.exe`,
			RunOnStartup: true,
		},
	}
	r.reconcileStartupFailures(settings)

	if strings.Contains(r.startupError, "FreeDrive") {
		t.Fatalf("stale window warning for already-running background app remained: %q", r.startupError)
	}
	if strings.Contains(r.startupError, "ModeChanged") {
		t.Fatalf("stale window warning after disabling window close remained: %q", r.startupError)
	}
	if !strings.Contains(r.startupError, "BrokenApp") {
		t.Fatalf("unresolved invalid path warning was erroneously dropped: %q", r.startupError)
	}
}

func TestIconsRevisionShortCircuitsUnchangedPollWithoutUIDispatch(t *testing.T) {
	logger := logging.NewOutput(io.Discard)
	box := traybox.NewBox(`C:\WinOne\WinOne.WinTray.exe`, logger)
	hosted := tray.NewHost("zh-CN", logger, nil)
	// r.window is intentionally nil: an unchanged incremental poll must return
	// before attempting to synchronize onto the Walk UI thread.
	r := &Runtime{ctx: context.Background(), box: box, hosted: hosted}
	rev := r.iconsRevision()
	if rev == 0 {
		t.Fatal("expected non-zero initial icons revision")
	}
	params, _ := json.Marshal(map[string]any{"since": rev, "withRevision": true})
	resp := r.Handle(host.Request{Version: 1, ID: "poll-1", Method: "icons", Params: params})
	if resp.Error != nil {
		t.Fatalf("unexpected RPC error: %+v", resp.Error)
	}
	var out struct {
		Revision  uint64 `json:"revision"`
		Unchanged bool   `json:"unchanged"`
	}
	if err := json.Unmarshal(resp.Result, &out); err != nil {
		t.Fatal(err)
	}
	if !out.Unchanged || out.Revision != rev {
		t.Fatalf("got %+v, want Unchanged=true Revision=%d", out, rev)
	}
}
