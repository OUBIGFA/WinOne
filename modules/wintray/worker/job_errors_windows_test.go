//go:build windows

package worker

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"winone/modules/wintray/internal/logging"
	"winone/modules/wintray/internal/orchestrator"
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
