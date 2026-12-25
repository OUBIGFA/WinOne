package wintray

import (
	"encoding/json"
	"testing"
	"time"
	"winone/modules/nativeui/bindui"
)

func TestBackgroundSaveKeepsEditsDuringTheSnapshotReload(t *testing.T) {
	f := setup(t, "disabled", programDocument("one", "Original", `C:\Fixture\app.exe`))
	started, release := make(chan struct{}), make(chan struct{})
	first := true
	f.h.SetHandler(func(method string, params json.RawMessage) (any, error) {
		if method == "wintray.settings.save" && first {
			first = false
			close(started)
			<-release
		}
		return f.fake.handle(method, params)
	})
	p := f.page
	tt := bindui.NewTester(func() { f.h.Env.Persistence.BeginFrame(); p.View(); f.h.Env.Persistence.Tick(false) }, float32(1300), float32(1200))
	p.draft.Value.ManagedApps[0].Value.Args = "first"
	tt.Update()
	tt.Advance(time.Second)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("save did not start")
	}
	defer func() {
		if release != nil {
			close(release)
			f.h.Settle(tt)
		}
	}()
	if p.blocked() {
		t.Fatal("saving disabled program settings")
	}
	p.draft.Value.ManagedApps[0].Value.Args = "latest"
	tt.Update()
	close(release)
	release = nil
	f.h.Settle(tt)
	tt.Advance(time.Second)
	f.h.Settle(tt)
	if p.dirty() || p.saved.Settings.Value.ManagedApps[0].Value.Args != "latest" {
		t.Fatal("post-save snapshot overwrote newer input")
	}
	if len(f.h.Called("wintray.settings.save")) != 2 {
		t.Fatal("new input was not saved exactly once")
	}
}
