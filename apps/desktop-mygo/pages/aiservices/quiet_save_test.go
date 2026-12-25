package aiservices

import (
	"encoding/json"
	"testing"
	"time"
	"winone/modules/nativeui/bindui"
)

func TestBackgroundSaveKeepsLaterProviderAndKeyEdits(t *testing.T) {
	fake, h, p, _ := setup(t)
	started, release := make(chan struct{}), make(chan struct{})
	first := true
	h.SetHandler(func(method string, params json.RawMessage) (any, error) {
		if method == "capture.ai.configuration.save" && first {
			first = false
			close(started)
			<-release
		}
		return fake.handle(method, params)
	})
	tt := bindui.NewTester(func() { h.Env.Persistence.BeginFrame(); p.View(); h.Env.Persistence.Tick(false) }, float32(1100), float32(1600))
	p.draft.Value.find("one").Name = "first"
	p.changeKey("one", "primary", new("first-secret"))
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
			h.Settle(tt)
		}
	}()
	if p.locked() {
		t.Fatal("saving locked the provider form")
	}
	p.draft.Value.find("one").Name = "latest"
	p.changeKey("one", "primary", new("latest-secret"))
	tt.Update()
	close(release)
	release = nil
	h.Settle(tt)
	tt.Advance(time.Second)
	h.Settle(tt)
	if p.dirty() || p.saved.Value.find("one").Name != "latest" {
		t.Fatal("newer provider edit was lost")
	}
	saves := h.Called("capture.ai.configuration.save")
	if len(saves) != 2 {
		t.Fatalf("wanted two serialized requests, got %d", len(saves))
	}
	var body struct {
		KeyUpdates map[string]map[string]string `json:"keyUpdates"`
	}
	if err := json.Unmarshal(saves[1].Params, &body); err != nil {
		t.Fatal(err)
	}
	if body.KeyUpdates["one"]["primary"] != "latest-secret" {
		t.Fatal("newer secret was lost")
	}
}
