package shell

import (
	"encoding/json"
	"testing"
	"time"
	"winone/desktopmygo/core"
	"winone/desktopmygo/testhost"
	"winone/modules/nativeui/bindui"
)

func TestSaveCompletionDoesNotLoseEditsBetweenFrames(t *testing.T) {
	h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
	s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
	s.loaded = true
	draft, saved, writes := "initial", "initial", 0
	s.instance = core.PageFunc(func() {
		h.Env.Activity.Report("test", draft != saved, false, nil)
		h.Env.Persistence.Bind(core.Action{State: func() core.SaveState { return core.SaveState{Key: core.EditKey(draft), Dirty: draft != saved} }, Run: func() {
			saved = draft
			writes++
			if writes == 1 {
				draft = "typed before next frame"
			}
		}}, core.Action{})
	})
	tt := bindui.NewTester(s.View, float32(1000), float32(900))
	draft = "first edit"
	tt.Update()
	tt.Advance(time.Second)
	tt.Update()
	tt.Advance(time.Second)
	if writes != 2 || saved != draft {
		t.Fatalf("latest input was left unsaved: writes=%d saved=%q draft=%q", writes, saved, draft)
	}
}

func TestIndependentSettingsFormsBothSave(t *testing.T) {
	h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
	s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
	s.loaded = true
	first, second := false, false
	writes := []string{}
	s.instance = core.PageFunc(func() {
		h.Env.Persistence.Bind(core.Action{ID: "first", State: func() core.SaveState { return core.SaveState{Key: "first", Dirty: !first} }, Run: func() { first = true; writes = append(writes, "first") }}, core.Action{})
		h.Env.Persistence.Bind(core.Action{ID: "second", State: func() core.SaveState { return core.SaveState{Key: "second", Dirty: !second} }, Run: func() { second = true; writes = append(writes, "second") }}, core.Action{})
	})
	tt := bindui.NewTester(s.View, float32(1000), float32(900))
	tt.Advance(time.Second)
	tt.Update()
	tt.Advance(time.Second)
	if !first || !second || len(writes) != 2 {
		t.Fatalf("one settings section replaced another: %v", writes)
	}
}

func TestFailureOfOlderInputDoesNotSuppressNewerInput(t *testing.T) {
	h := testhost.New(t, func(string, json.RawMessage) (any, error) { return nil, nil })
	s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
	s.loaded = true
	draft, saved, failure, writes := "original", "original", "", 0
	s.instance = core.PageFunc(func() {
		h.Env.Persistence.Bind(core.Action{ID: "form", State: func() core.SaveState { return core.SaveState{Key: draft, Dirty: draft != saved, Error: failure} }, Run: func() {
			writes++
			if writes == 1 {
				failure = "first write failed"
				draft = "new input"
			} else {
				failure = ""
				saved = draft
			}
		}}, core.Action{})
	})
	tt := bindui.NewTester(s.View, float32(1000), float32(900))
	draft = "first edit"
	tt.Update()
	tt.Advance(time.Second)
	tt.Update()
	tt.Advance(time.Second)
	if writes != 2 || saved != "new input" {
		t.Fatalf("older failure suppressed new input: writes=%d saved=%q", writes, saved)
	}
}
