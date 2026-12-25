package shell

import (
	"encoding/json"
	"testing"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/testhost"
	internalhost "winone/internal/host"
	"winone/internal/timedpower"
)

type countdownWindow struct {
	feedbackWindow
	closes int
}

func (w *countdownWindow) Close() { w.closes++ }

func TestCountdownKeepsTitleBarAndTaskButtonClickable(t *testing.T) {
	task := timedpower.Defaults()
	task.DryRun = true
	active := timedpower.Snapshot{Active: true, State: "running", Task: &task, Deadline: time.Now().Add(time.Hour).UTC()}
	h := testhost.New(t, func(method string, _ json.RawMessage) (any, error) {
		if method == "timed-power.snapshot" {
			return active, nil
		}
		t.Errorf("unexpected host call: %s", method)
		return nil, nil
	})
	w := &countdownWindow{}
	s := New(h.Env, w, Options{Directory: h.Env.Directory})
	t.Cleanup(s.Discarded)
	s.loaded = true
	s.instance = core.PageFunc(func() { ui.Text("Page") })
	// Deliver the pipe reply before releasing the button, including on slow CI.
	h.Env.Spawn = func(fn func()) { fn() }
	h.Env.Power.Update(active)
	opened := 0
	h.Env.Open = func(page string, intent core.Intent) {
		if page == "convenience" && intent.Tab == "timed-power" {
			opened++
		}
	}
	tt := bindui.NewTester(s.View, 1000, 800)
	defer tt.Close()
	h.Settle(tt)
	r, ok := tt.Find(i18n.T("window.close"))
	if !ok {
		t.Fatal("missing close button")
	}
	pt := r.Center()
	tt.Advance(920 * time.Millisecond)
	tt.Press(pt, 0)
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if n := len(h.Called("timed-power.snapshot")); n != 1 {
		t.Fatalf("polls during press = %d", n)
	}
	tt.Release(pt)
	if w.closes != 1 || !s.RequestClose() || !h.Env.Power.Status.Active {
		t.Fatalf("close across countdown tick: closes=%d pending=%v", w.closes, s.pending)
	}
	s.toasts = []string{"Saved"}
	tt.Update()
	toast, ok := tt.Find("Saved")
	if !ok || toast.Y < titleBarHeight+8 {
		t.Fatalf("toast overlaps caption: %+v", toast)
	}
	for _, key := range []string{"window.minimize", "window.maximize", "window.close", "notices.closeToast"} {
		if err := tt.Click(i18n.T(key)); err != nil {
			t.Fatal(err)
		}
	}
	if w.closes != 2 || tt.HasText("Saved") {
		t.Fatalf("caption or toast action lost: closes=%d", w.closes)
	}
	if err := tt.Click(i18n.T("timedPower.openTask")); err != nil || opened != 1 {
		t.Errorf("task clicked: opens=%d err=%v", opened, err)
	}
	h.SetHandler(func(method string, _ json.RawMessage) (any, error) {
		if method != "timed-power.snapshot" {
			t.Errorf("unexpected host call: %s", method)
		}
		return timedpower.Snapshot{State: "cancelled"}, nil
	})
	tt.Advance(3 * time.Second)
	tt.Frame()
	if _, ok := tt.Find(i18n.T("timedPower.remaining")); ok || len(h.Called("timed-power.snapshot")) != 2 {
		t.Fatal("ended task still visible or polling")
	}
	if err := tt.Click(i18n.T("window.close")); err != nil || w.closes != 3 {
		t.Fatalf("idle caption close: %v, closes=%d", err, w.closes)
	}
}

// The running task must remain visible outside Convenience, including the
// default collapsed sidebar. The Host is reached over the real pipe client.
func TestTimedPowerVisibleAcrossPagesAndSidebarWidths(t *testing.T) {
	defer i18n.SetLocale(i18n.Chinese)
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		for _, width := range []float32{64, 240} {
			for _, mode := range []string{"countdown", "time", "weekly"} {
				i18n.SetLocale(locale)
				p := timedpower.Defaults()
				p.Mode = mode
				p.DryRun = true
				h := testhost.New(t, func(method string, _ json.RawMessage) (any, error) {
					if method == "timed-power.snapshot" {
						return timedpower.Snapshot{Active: true, State: "running", Task: &p, Deadline: time.Now().Add(time.Hour)}, nil
					}
					return map[string]any{}, nil
				})
				s := New(h.Env, &feedbackWindow{}, Options{Directory: h.Env.Directory})
				t.Cleanup(s.Discarded)
				s.sidebarWidth = width
				s.apply(internalhost.Snapshot{Modules: []internalhost.Module{{ID: "timed-power", State: "running"}}})
				i18n.SetLocale(locale)
				for _, page := range []string{"overview", "settings"} {
					s.page = page
					s.instance = core.PageFunc(func() { ui.Text("Page content") })
					tt := bindui.NewTester(s.View, float32(1000), float32(800))
					h.Settle(tt)
					if _, ok := tt.AccessNamed(i18n.T("timedPower.remaining")); !ok {
						t.Fatalf("no global remaining time: locale=%s width=%v mode=%s page=%s", locale, width, mode, page)
					}
				}
			}
		}
	}
}
