package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func onlineChecker(calls *atomic.Int32) Checker {
	payload := "MZinstaller"
	sum := sha256.Sum256([]byte(payload))
	return Checker{Repository: "example/WinOne", CurrentVersion: "1.1.0", Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		body := payload
		if r.URL.Host == "api.github.com" {
			body = strings.TrimSuffix(release, "}") + fmt.Sprintf(`,"assets":[{"name":"WinOne-setup.exe","size":%d,"digest":"sha256:%s","browser_download_url":"https://github.com/example/WinOne/releases/download/v1.2.0/WinOne-setup.exe"}]}`, len(payload), hex.EncodeToString(sum[:]))
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
}

func waitState(t *testing.T, m *Manager, state string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if m.Snapshot().State == state {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("wanted %s, got %+v", state, m.Snapshot())
}
func TestAutomaticDownloadRequiresOptInAndNeverInstalls(t *testing.T) {
	var calls atomic.Int32
	m := NewManager(context.Background(), onlineChecker(&calls), t.TempDir())
	defer m.Close()
	now := time.Now()
	m.Automatic(now, false)
	if calls.Load() != 0 {
		t.Fatal("disabled updater accessed network")
	}
	m.Automatic(now, true)
	waitState(t, m, "ready")
	if calls.Load() != 2 {
		t.Fatalf("calls %d", calls.Load())
	}
	m.Automatic(now.Add(time.Hour), true)
	if calls.Load() != 2 {
		t.Fatal("checked before interval")
	}
	if m.Snapshot().State != "ready" {
		t.Fatal("background download started installation")
	}
}

func TestAutomaticRefreshesDownloadedReleaseAfterInterval(t *testing.T) {
	var calls atomic.Int32
	m := NewManager(context.Background(), onlineChecker(&calls), t.TempDir())
	defer m.Close()
	now := time.Now()
	m.Automatic(now, true)
	waitState(t, m, "ready")
	m.work.Wait()
	m.Automatic(now.Add(AutomaticInterval), true)
	deadline := time.Now().Add(time.Second)
	for calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if calls.Load() != 3 {
		t.Fatalf("a downloaded update prevented the next release check: %d requests", calls.Load())
	}
	waitState(t, m, "ready")
}

func TestAutomaticKeepsReleaseLinkWhenInstallerIsUnavailable(t *testing.T) {
	m := NewManager(context.Background(), checker(200, release), t.TempDir())
	defer m.Close()
	m.Automatic(time.Now(), true)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		s := m.Snapshot()
		if s.State == "available" || s.State == "failed" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// Wait for the operation to finish so a transient available state cannot pass.
	m.work.Wait()
	if s := m.Snapshot(); s.State != "available" || s.CanDownload || s.ReleaseURL == "" || s.ErrorCode != "" {
		t.Fatalf("release without an installer lost its manual download link: %+v", s)
	}
}
func TestManualDownloadRequiresExplicitInstall(t *testing.T) {
	var calls atomic.Int32
	m := NewManager(context.Background(), onlineChecker(&calls), t.TempDir())
	defer m.Close()
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatal("manual check downloaded automatically")
	}
	if err := m.StartDownload(); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, "ready")
	ran := make(chan struct{}, 1)
	if err := m.StartInstall(func(path string) error { ran <- struct{}{}; return nil }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ran:
	case <-time.After(time.Second):
		t.Fatal("installation never handed off")
	}
}

func TestInstallRejectsCacheChangedAfterDownload(t *testing.T) {
	var calls atomic.Int32
	m := NewManager(context.Background(), onlineChecker(&calls), t.TempDir())
	defer m.Close()
	m.Automatic(time.Now(), true)
	waitState(t, m, "ready")
	if err := os.WriteFile(m.path, []byte("MZtampered!"), 0600); err != nil {
		t.Fatal(err)
	}
	var installed atomic.Bool
	if err := m.StartInstall(func(string) error { installed.Store(true); return nil }); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, "failed")
	if installed.Load() || m.Snapshot().ErrorCode != "integrity_failed" {
		t.Fatal(m.Snapshot())
	}
}

func TestDisablingAutomaticCancelsItsRequest(t *testing.T) {
	entered := make(chan struct{})
	c := Checker{Repository: "example/WinOne", CurrentVersion: "1.1.0", Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		close(entered)
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	m := NewManager(context.Background(), c, t.TempDir())
	defer m.Close()
	m.Automatic(time.Now(), true)
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("check did not start")
	}
	m.DisableAutomatic()
	waitState(t, m, "failed")
	if m.Snapshot().ErrorCode != "cancelled" {
		t.Fatal(m.Snapshot())
	}
}

func TestDisabledSchedulerDoesNoWorkAndStops(t *testing.T) {
	var calls atomic.Int32
	m := NewManager(context.Background(), onlineChecker(&calls), t.TempDir())
	changed := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() { defer close(done); m.RunAutomatic(func() bool { return false }, changed) }()
	changed <- struct{}{}
	m.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler leaked")
	}
	if calls.Load() != 0 {
		t.Fatal("disabled updater performed work")
	}
}
