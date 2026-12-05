package updates

import (
	"context"
	"errors"
	"sync"
	"time"
)

const AutomaticInterval = 6 * time.Hour

// Snapshot survives settings-window closure because downloads belong to the Host.
type Snapshot struct {
	State         string `json:"state"`
	LatestVersion string `json:"latestVersion,omitempty"`
	ReleaseURL    string `json:"releaseUrl,omitempty"`
	CanDownload   bool   `json:"canDownload"`
	Downloaded    int64  `json:"downloaded"`
	Total         int64  `json:"total"`
	ErrorCode     string `json:"errorCode,omitempty"`
}

type Manager struct {
	ctx       context.Context
	stop      context.CancelFunc
	checker   Checker
	directory string
	mu        sync.Mutex
	state     Snapshot
	release   Result
	path      string
	cancel    context.CancelFunc
	automatic bool
	nextCheck time.Time
	closed    bool
	work      sync.WaitGroup
}

func NewManager(ctx context.Context, checker Checker, directory string) *Manager {
	ctx, stop := context.WithCancel(ctx)
	return &Manager{ctx: ctx, stop: stop, checker: checker, directory: directory, state: Snapshot{State: "idle"}}
}
func (m *Manager) Snapshot() Snapshot { m.mu.Lock(); defer m.mu.Unlock(); return m.state }
func (m *Manager) begin(parent context.Context, automatic bool) (context.Context, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx.Err() != nil || m.cancel != nil || m.state.State == "installing" {
		return nil, &CheckError{Code: "busy"}
	}
	ctx, cancel := context.WithCancel(parent)
	m.cancel = cancel
	m.automatic = automatic
	m.work.Add(1)
	return ctx, nil
}
func errorCode(err error) string {
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var checked *CheckError
	if errors.As(err, &checked) {
		return checked.Code
	}
	return "unavailable"
}
func (m *Manager) finish(err error) {
	m.mu.Lock()
	if err != nil {
		m.state.State = "failed"
		m.state.ErrorCode = errorCode(err)
	} else if m.state.State == "downloading" {
		m.state.State = "ready"
	}
	m.cancel()
	m.cancel = nil
	m.automatic = false
	m.mu.Unlock()
	m.work.Done()
}

func (m *Manager) Check(ctx context.Context) (Result, error) {
	ctx, err := m.begin(ctx, false)
	if err != nil {
		return Result{}, err
	}
	result, err := m.check(ctx)
	m.finish(err)
	return result, err
}
func (m *Manager) check(ctx context.Context) (Result, error) {
	m.mu.Lock()
	m.state = Snapshot{State: "checking"}
	m.release = Result{}
	m.path = ""
	m.mu.Unlock()
	result, err := m.checker.Check(ctx)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return Result{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.release = result
	m.state = Snapshot{State: result.State, LatestVersion: result.LatestVersion, ReleaseURL: result.ReleaseURL, CanDownload: result.State == "available" && result.Installer != nil}
	if result.Installer != nil {
		m.state.Total = result.Installer.Size
	}
	return result, nil
}
func (m *Manager) download(ctx context.Context) error {
	m.mu.Lock()
	if m.release.State != "available" || m.release.Installer == nil {
		m.mu.Unlock()
		return &CheckError{Code: "installer_unavailable"}
	}
	asset := *m.release.Installer
	m.state.State = "downloading"
	m.state.ErrorCode = ""
	m.state.Downloaded = 0
	m.mu.Unlock()
	path, err := m.checker.Download(ctx, asset, m.directory, func(done, total int64) { m.mu.Lock(); m.state.Downloaded = done; m.state.Total = total; m.mu.Unlock() })
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.path = path
	m.mu.Unlock()
	return nil
}
func (m *Manager) StartDownload() error {
	ctx, err := m.begin(m.ctx, false)
	if err != nil {
		return err
	}
	m.mu.Lock()
	if m.release.State != "available" || m.release.Installer == nil {
		m.mu.Unlock()
		err := &CheckError{Code: "installer_unavailable"}
		m.finish(err)
		return err
	}
	m.state.State = "downloading"
	m.state.ErrorCode = ""
	m.mu.Unlock()
	go func() { m.finish(m.download(ctx)) }()
	return nil
}

// Cancel is explicit and leaves completed downloads available. Disabling
// automatic updates cancels only automatic work, never a user's manual action.
func (m *Manager) Cancel() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil && m.state.State != "installing" {
		m.cancel()
	}
}
func (m *Manager) DisableAutomatic() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextCheck = time.Time{}
	if m.automatic && m.cancel != nil {
		m.cancel()
	}
}

// Automatic is scheduled only after opt-in. It never invokes StartInstall.
func (m *Manager) Automatic(now time.Time, enabled bool) {
	if !enabled {
		m.DisableAutomatic()
		return
	}
	m.mu.Lock()
	available := m.state.State == "available" && m.state.CanDownload
	// A cached installer must not hide releases published after its download.
	due := available || !now.Before(m.nextCheck)
	m.mu.Unlock()
	if !due {
		return
	}
	ctx, err := m.begin(m.ctx, true)
	if err != nil {
		return
	}
	m.mu.Lock()
	m.nextCheck = now.Add(AutomaticInterval)
	m.mu.Unlock()
	go func() {
		var err error
		if !available {
			_, err = m.check(ctx)
		}
		// Releases without a verified asset keep their manual release-page path.
		if err == nil && m.Snapshot().CanDownload {
			err = m.download(ctx)
		}
		m.finish(err)
	}()
}

// RunAutomatic has no polling timer while disabled. The preference observer
// wakes it after a committed settings change; startup waits one minute.
func (m *Manager) RunAutomatic(enabled func() bool, changed <-chan struct{}) {
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	active := enabled()
	if !active {
		timer.Stop()
	}
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-changed:
			next := enabled()
			if next == active {
				continue
			}
			active = next
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			if active {
				m.Automatic(time.Now(), true)
				timer.Reset(time.Minute)
			} else {
				m.DisableAutomatic()
			}
		case <-timer.C:
			if active {
				m.Automatic(time.Now(), true)
				timer.Reset(time.Minute)
			}
		}
	}
}

// StartInstall keeps the operation busy through verification and handoff.
// Only the native Host supplies launch; callers cannot supply a path or command.
func (m *Manager) StartInstall(launch func(string) error) error {
	m.mu.Lock()
	ready := m.state.State == "ready" && m.release.Installer != nil && launch != nil
	m.mu.Unlock()
	if !ready {
		return &CheckError{Code: "installer_unavailable"}
	}
	ctx, err := m.begin(m.ctx, false)
	if err != nil {
		return err
	}
	m.mu.Lock()
	// A check can finish between the initial readiness read and admission.
	if m.state.State != "ready" || m.release.Installer == nil {
		m.mu.Unlock()
		err := &CheckError{Code: "installer_unavailable"}
		m.finish(err)
		return err
	}
	path := m.path
	asset := *m.release.Installer
	m.state.State = "installing"
	m.state.ErrorCode = ""
	m.mu.Unlock()
	go func() {
		err := VerifyInstaller(path, asset)
		if err != nil {
			err = &CheckError{Code: "integrity_failed", cause: err}
		} else if err = ctx.Err(); err == nil {
			if err = launch(path); err != nil {
				var known *CheckError
				if !errors.As(err, &known) {
					err = &CheckError{Code: "install_failed", cause: err}
				}
			}
		}
		m.finish(err)
	}()
	return nil
}
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	m.stop()
	if m.cancel != nil {
		m.cancel()
	}
	m.mu.Unlock()
	m.work.Wait()
}
