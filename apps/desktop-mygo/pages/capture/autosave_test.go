package capture

import (
	"encoding/json"
	"testing"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/shell"
	"winone/desktopmygo/testhost"
	internalhost "winone/internal/host"
)

// Use the production settings view, transaction and pipe client without
// invoking Save: automatic submission must keep unknown fields and revisions.
func TestAutoSaveCaptureEditsPreserveFieldsAndRevision(t *testing.T) {
	fake, h, p, _ := setup(t, true)
	tt := bindui.NewTester(func() {
		h.Env.Persistence.BeginFrame()
		p.View()
		h.Env.Persistence.Tick(false)
	}, float32(1000), float32(1200))
	click(t, tt, "复制到剪贴板")
	tt.Advance(time.Second)
	h.Settle(tt)
	if len(h.Called("capture.settings.save")) != 1 || p.dirty() || !p.saved.Value.CopyToClipboard {
		t.Fatal("checkbox was not saved automatically")
	}
	fake.mu.Lock()
	if fake.saved[0]["toolbarVersion"] != float64(2) {
		t.Error("unknown settings were lost")
	}
	fake.mu.Unlock()
	click(t, tt, "复制到剪贴板")
	tt.Advance(time.Second)
	h.Settle(tt)
	if len(h.Called("capture.settings.save")) != 2 || p.dirty() || p.saved.Value.CopyToClipboard {
		t.Fatal("second edit did not use the latest revision")
	}
}

func TestAutoSaveCanvasShortcutWaitsForRecording(t *testing.T) {
	fake, h, p, _ := setup(t, true)
	h.SetHandler(func(method string, params json.RawMessage) (any, error) {
		switch method {
		case "shortcuts.record.start":
			return map[string]string{"token": "autosave-test"}, nil
		case "shortcuts.record.stop":
			return map[string]any{}, nil
		default:
			return fake.handle(method, params)
		}
	})
	tt := bindui.NewTester(func() {
		h.Env.Persistence.BeginFrame()
		p.View()
		h.Env.Persistence.Tick(false)
	}, float32(1000), float32(1600))
	click(t, tt, "快捷键")
	h.Settle(tt)
	click(t, tt, "R")
	h.Settle(tt)
	tt.Advance(time.Second)
	if len(h.Called("capture.settings.save")) != 0 {
		t.Fatal("saved while shortcut recording was active")
	}
	tt.Key(0, ui.KeyF8)
	h.Settle(tt)
	tt.Advance(time.Second)
	h.Settle(tt)
	if p.dirty() || p.saved.Value.CanvasShortcuts["rectangle"] != "F8" || len(h.Called("capture.settings.save")) != 1 {
		t.Fatal("completed shortcut was not automatically saved")
	}
}

func TestAutoSaveKeepsTextFocusAfterSave(t *testing.T) {
	_, h, p, _ := setup(t, true)
	p.tab = tabFileName
	tt := bindui.NewTester(func() {
		h.Env.Persistence.BeginFrame()
		p.View()
		h.Env.Persistence.Tick(false)
	}, float32(1000), float32(1200))
	h.Settle(tt)
	field, ok := tt.AccessByRole(ui.RoleTextField, i18n.T("capture.fileNameTemplate"))
	if !ok {
		t.Fatal("filename input missing")
	}
	tt.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2})
	tt.Type("first")
	tt.Advance(time.Second)
	h.Settle(tt)
	if p.saved.Value.FileNameTemplate != "first" {
		t.Fatal("text was not saved")
	}
	// Resume typing after the response, without refocusing or reselecting.
	tt.Type("-second")
	tt.Advance(time.Second)
	h.Settle(tt)
	if p.saved.Value.FileNameTemplate != "first-second" {
		t.Fatalf("saving interrupted text entry: %q", p.saved.Value.FileNameTemplate)
	}
}

func TestAutoSaveAllowsEditingWhileAReplyIsPending(t *testing.T) {
	fake, h, p, _ := setup(t, true)
	started, release := make(chan struct{}), make(chan struct{})
	first := true
	h.SetHandler(func(method string, params json.RawMessage) (any, error) {
		if method == "capture.settings.save" && first {
			first = false
			close(started)
			<-release
		}
		return fake.handle(method, params)
	})
	tt := bindui.NewTester(func() {
		h.Env.Persistence.BeginFrame()
		p.View()
		h.Env.Persistence.Tick(false)
	}, float32(1000), float32(1200))
	click(t, tt, "复制到剪贴板")
	tt.Advance(time.Second)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("save did not start")
	}
	// Release the pipe even on assertion failure.
	defer func() {
		if release != nil {
			close(release)
			h.Settle(tt)
		}
	}()
	field, ok := tt.AccessNamed("截图置顶")
	if !ok || field.Disabled {
		t.Fatal("background saving disabled an unrelated setting")
	}
	click(t, tt, "截图置顶")
	close(release)
	release = nil
	h.Settle(tt)
	if !p.draft.Value.PinAfterCapture {
		t.Fatal("older save response erased the newer edit")
	}
	tt.Advance(time.Second)
	h.Settle(tt)
	if p.dirty() || !p.saved.Value.PinAfterCapture || len(h.Called("capture.settings.save")) != 2 {
		t.Fatal("latest edit did not save after the first reply")
	}
}

type autoSaveWindow struct{}

func (autoSaveWindow) Minimize()            {}
func (autoSaveWindow) ToggleMaximize()      {}
func (autoSaveWindow) IsMaximized() bool    { return false }
func (autoSaveWindow) Close()               {}
func (autoSaveWindow) ApproveClose()        {}
func (autoSaveWindow) CancelClose()         {}
func (autoSaveWindow) ApplySettings(string) {}

// Render the real shell and capture page together, including its scroll rail.
func TestAutoSaveInProductionShell(t *testing.T) {
	fake := newFakeHost(t)
	h := testhost.New(t, func(method string, params json.RawMessage) (any, error) {
		if method == "interconnect.pending" || method == "directory-links.pending" {
			return map[string]any{}, nil
		}
		return fake.handle(method, params)
	})
	s := shell.New(h.Env, autoSaveWindow{}, shell.Options{Directory: h.Env.Directory, EnsureHost: func() (internalhost.Snapshot, error) {
		return internalhost.Snapshot{Modules: []internalhost.Module{{ID: "capture", State: "disabled"}}}, nil
	}})
	t.Cleanup(s.Discarded)
	tt := bindui.NewTester(s.View, float32(1000), float32(900))
	s.Start()
	h.Settle(tt)
	h.Env.Navigate("capture", nil)
	tt.Update()
	h.Settle(tt)
	click(t, tt, "复制到剪贴板")
	tt.Advance(time.Second)
	h.Settle(tt)
	if len(h.Called("capture.settings.save")) != 1 {
		t.Fatal("production shell did not submit the edited page")
	}
	if _, ok := tt.AccessNamed("保存截图设置"); ok {
		t.Fatal("production shell still exposes manual save")
	}
	if dirty, busy := s.Activity(); dirty || busy {
		t.Fatal("saved page still blocks navigation")
	}
	h.Shots(t, "settings-autosave", s.View, 900, nil)
}
