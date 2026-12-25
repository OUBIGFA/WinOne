package shell

import (
	"encoding/json"
	"testing"
	"time"
	"winone/modules/nativeui/bindui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/testhost"
)

func TestSettingsSaveWithoutClickingSave(t *testing.T) {
	h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
	s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
	s.loaded = true
	draft, saved, writes := false, false, 0
	s.instance = core.PageFunc(func() {

		bindui.Checkbox(&draft, "Preference")
		h.Env.Activity.Report("test", draft != saved, false, nil)
		h.Env.Persistence.Bind(core.Action{Label: "Save preference", State: func() core.SaveState { return core.SaveState{Key: core.EditKey(draft), Dirty: draft != saved} }, Run: func() {
			saved = draft
			writes++
		}}, core.Action{})
	})
	tt := bindui.NewTester(s.View, float32(1000), float32(900))
	if err := tt.Click("Preference"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if writes != 1 || !saved {
		t.Fatalf("edit was not automatically saved: writes=%d saved=%v", writes, saved)
	}
	if _, ok := tt.AccessNamed("Save preference"); ok {
		t.Fatal("manual save icon is still visible")
	}
	if _, ok := tt.AccessNamed(i18n.T("navigation.undoChanges")); ok {
		t.Fatal("manual undo icon is still visible")
	}
}

func TestAutoSaveCoalescesInputAndDoesNotRetryFailedEdits(t *testing.T) {
	h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
	s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
	s.loaded = true
	draft, saved, writes := "original", "original", 0
	busy, fail := false, true
	s.instance = core.PageFunc(func() {
		h.Env.Activity.Report("test", draft != saved, busy, nil)
		h.Env.Persistence.Bind(core.Action{State: func() core.SaveState {
			failure := ""
			if fail && writes > 0 && !busy {
				failure = "write failed"
			}
			return core.SaveState{Key: core.EditKey(draft), Dirty: draft != saved, Saving: busy, Error: failure}
		}, Run: func() {
			busy = true
			writes++
			h.Env.Post(func() {
				busy = false
				if !fail {
					saved = draft
				}
			})
		}}, core.Action{})
	})
	tt := bindui.NewTester(s.View, float32(1000), float32(900))
	draft = "first"
	tt.Update()
	tt.Advance(200 * time.Millisecond)
	draft = "latest"
	tt.Update()
	tt.Advance(200 * time.Millisecond)
	if writes != 0 {
		t.Fatal("saving interrupted continuous typing")
	}
	if _, ok := tt.AccessNamed(i18n.T("settingsDesign.saving")); ok {
		t.Fatal("ordinary background saving shows a saving indicator")
	}
	tt.Advance(200 * time.Millisecond)
	h.Settle(tt)
	tt.Advance(2 * time.Second)
	if writes != 1 || draft != "latest" || saved != "original" {
		t.Fatal("failed edit was lost or repeatedly submitted")
	}
	if _, ok := tt.AccessNamed(i18n.T("common.retry")); !ok {
		t.Fatal("failed save has no retry action")
	}
	fail = false
	if err := tt.Click(i18n.T("common.retry")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	h.Settle(tt)
	if writes != 2 || saved != "latest" {
		t.Fatal("retry did not save the preserved edit")
	}
	draft = "subsequent"
	tt.Update()
	tt.Advance(time.Second)
	h.Settle(tt)
	if writes != 3 || saved != draft {
		t.Fatal("a subsequent edit was not saved")
	}
}

func TestAutoSaveFlushesBeforeTabPageAndClose(t *testing.T) {
	for _, target := range []string{"tab", "page", "close"} {
		t.Run(target, func(t *testing.T) {
			h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
			window := &feedbackWindow{}
			s := New(h.Env, window, Options{Directory: h.Env.Directory})
			s.loaded = true
			dirty, busy, changed := false, false, false
			writes := 0
			s.instance = core.PageFunc(func() {
				h.Env.Activity.Report("test", dirty, busy, nil)
				h.Env.Persistence.Bind(core.Action{State: func() core.SaveState { return core.SaveState{Key: core.EditKey(dirty), Dirty: dirty, Saving: busy} }, Run: func() { busy = true; writes++ }}, core.Action{})
			})
			tt := bindui.NewTester(s.View, float32(1000), float32(900))
			dirty = true
			tt.Update()
			switch target {
			case "tab":
				s.requestChange(func() { changed = true })
			case "page":
				s.requestPage("settings", func() { changed = true })
			case "close":
				if s.RequestClose() {
					t.Fatal("closed before saving")
				}
			}
			tt.Update()
			if writes != 1 || !busy || changed || window.approved != 0 {
				t.Fatal("navigation did not wait for the flushed save")
			}
			if tt.HasText(i18n.T("navigation.dirtyTitle")) || tt.HasText(i18n.T("navigation.waitTitle")) {
				t.Fatal("ordinary autosave showed a discard dialog")
			}
			dirty, busy = false, false
			tt.Update()
			if s.pending != nil || target == "close" && window.approved != 1 || target != "close" && !changed {
				t.Fatal("navigation did not resume after saving")
			}
		})
	}
}

func TestAutoSaveInvalidEditDoesNotWriteOrSilentlyClose(t *testing.T) {
	h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
	s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
	s.loaded = true
	writes := 0
	s.instance = core.PageFunc(func() {
		h.Env.Activity.Report("invalid", true, false, nil)
		h.Env.Persistence.Bind(core.Action{State: func() core.SaveState { return core.SaveState{Key: "invalid", Dirty: true, Blocked: true} }, Run: func() { writes++ }}, core.Action{})
	})
	tt := bindui.NewTester(s.View, float32(1000), float32(900))
	tt.Advance(time.Second)
	if writes != 0 || s.RequestClose() {
		t.Fatal("invalid input was written or silently discarded")
	}
	tt.Update()
	if !tt.HasText(i18n.T("navigation.dirtyTitle")) {
		t.Fatal("invalid input lost its leave protection")
	}
}

func TestAutoSaveSlowCloseRetainsTheExistingLeaveChoice(t *testing.T) {
	h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
	s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
	s.loaded = true
	busy := false
	s.instance = core.PageFunc(func() {
		h.Env.Activity.Report("slow", true, busy, nil)
		h.Env.Persistence.Bind(core.Action{State: func() core.SaveState { return core.SaveState{Key: "slow", Dirty: true, Saving: busy} }, Run: func() { busy = true }}, core.Action{})
	})
	tt := bindui.NewTester(s.View, float32(1000), float32(900))
	if s.RequestClose() {
		t.Fatal("closed before saving")
	}
	tt.Update()
	tt.Advance(2 * time.Second)
	if !tt.HasText(i18n.T("navigation.waitTitle")) || !tt.HasText(i18n.T("navigation.closeNow")) {
		t.Fatal("slow saving trapped the user without the existing leave choice")
	}
}
