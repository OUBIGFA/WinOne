package aiservices

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"testing"
	"time"
	"winone/desktopmygo/i18n"
	"winone/internal/ai"
	"winone/modules/nativeui/bindui"
)

func TestAddAndNamePersistBeforeAddressIsComplete(t *testing.T) {
	fake, h, p, _ := setup(t)
	path := filepath.Join(t.TempDir(), "ai.json")
	store, err := ai.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc document
	raw, _ := json.Marshal(store.Configuration())
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	p.accept(doc)
	h.SetHandler(func(method string, params json.RawMessage) (any, error) {
		if method == "capture.ai.configuration.save" {
			var request struct {
				Configuration ai.Configuration     `json:"configuration"`
				Base          *ai.Configuration    `json:"base"`
				KeyUpdates    ai.CredentialUpdates `json:"keyUpdates"`
			}
			if err := json.Unmarshal(params, &request); err != nil {
				return nil, err
			}
			return store.SaveConfigurationEdit(request.Configuration, request.Base, nil, request.KeyUpdates)
		}
		return fake.handle(method, params)
	})
	tt := bindui.NewTester(func() { h.Env.Persistence.BeginFrame(); p.View(); h.Env.Persistence.Tick(false) }, float32(1100), float32(1800))
	if err := tt.Click(homeT("addManually")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	settle(h, tt)
	if p.err != "" || p.dirty() || len(store.Configuration().Providers) != 1 {
		t.Fatalf("add caused save failure: %s", p.err)
	}
	if !p.editor.renaming {
		if err := tt.Click(i18n.T("ai.renameService")); err != nil {
			t.Fatal(err)
		}
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, i18n.T("ai.serviceName"))
	if !ok {
		t.Fatal("name field missing")
	}
	tt.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2})
	tt.Type("My service")
	tt.Update()
	tt.Advance(time.Second)
	settle(h, tt)
	if p.err != "" || p.dirty() {
		t.Fatalf("typing name caused save failure: %s", p.err)
	}
	reopened, err := ai.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	provider := reopened.Configuration().Providers[0]
	if provider.Name != "My service" || provider.BaseURL != "" {
		t.Fatalf("incomplete setup lost input: %+v", provider)
	}
}
