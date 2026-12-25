package widgets

import (
	"encoding/json"
	"testing"
	"time"
	"winone/desktopmygo/testhost"
	"winone/modules/nativeui/bindui"
)

func TestShortcutSavePreservesNewerPreferencesAndUnknownFields(t *testing.T) {
	settings := map[string]any{"schemaVersion": 4, "revision": 1, "theme": "light", "captureShortcut": "Shift+A", "future": "kept"}
	h := testhost.New(t, func(method string, params json.RawMessage) (any, error) {
		switch method {
		case "snapshot":
			return map[string]any{"settings": settings}, nil
		case "shortcuts.snapshot":
			return map[string]any{}, nil
		case "settings.save":
			var next map[string]any
			if err := json.Unmarshal(params, &next); err != nil {
				return nil, err
			}
			settings = next
			return next, nil
		}
		t.Errorf("unexpected method %s", method)
		return nil, nil
	})
	s := NewShortcuts(h.Env, "capture")
	t.Cleanup(s.Close)
	tt := bindui.NewTester(func() { h.Env.Persistence.BeginFrame(); s.View(); h.Env.Persistence.Tick(false) }, float32(900), float32(800))
	h.Settle(tt)
	settings["revision"], settings["theme"] = 2, "dark"
	s.draft.CaptureShortcut = "Ctrl+Alt+K"
	tt.Update()
	tt.Advance(time.Second)
	h.Settle(tt)
	if settings["theme"] != "dark" || settings["revision"] != float64(2) || settings["future"] != "kept" || settings["captureShortcut"] != "Ctrl+Alt+K" {
		t.Fatalf("shortcut write replaced newer preferences: %+v", settings)
	}
}
