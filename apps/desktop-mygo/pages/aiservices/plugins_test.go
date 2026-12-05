package aiservices

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"testing"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/testhost"
)

func TestPluginsSearchInstallAndAddAccount(t *testing.T) {
	f := newFakeAI(t)
	installed := false
	h := testhost.New(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "capture.ai.plugins.list":
			return map[string]any{"plugins": []any{}}, nil
		case "capture.ai.plugins.search":
			var p struct {
				Query string `json:"query"`
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatal(err)
			}
			if p.Query != "opencode-fixture-auth" {
				t.Errorf("query %q", p.Query)
			}
			return map[string]any{"plugins": []any{map[string]any{"spec": "github:fixture/translation", "package": "opencode-fixture-auth", "name": "Fixture", "installed": false}}}, nil
		case "capture.ai.plugins.install":
			var input struct {
				Spec string `json:"spec"`
			}
			if err := json.Unmarshal(raw, &input); err != nil || input.Spec != "github:fixture/translation" {
				t.Fatal("repository install spec was replaced by an unpublished npm name", err)
			}
			installed = true
			return map[string]any{"plugins": []any{map[string]any{"spec": "opencode-fixture-auth@1.0.0", "package": "opencode-fixture-auth", "name": "Fixture", "installed": true, "providers": []any{map[string]any{"id": "fixture", "name": "Fixture", "backend": "plugin", "plugin": "opencode-fixture-auth"}}}}}, nil
		}
		return f.handle(method, raw)
	})
	p := newPage(h.Env)
	t.Cleanup(p.Close)
	p.tab = tabPlugins
	tt := ui.NewTester(p.View, 1000, 900)
	settle(h, tt)
	p.plugins.query = "opencode-fixture-auth"
	p.plugins.search(p)
	settle(h, tt)
	if len(p.plugins.results) != 1 {
		t.Fatal("search results absent")
	}
	p.plugins.install(p, p.plugins.results[0].Spec)
	settle(h, tt)
	if !installed || len(p.plugins.installed) != 1 || len(p.plugins.installed[0].Providers) != 1 {
		t.Fatal("installed provider absent")
	}
	p.usePlugin(p.plugins.installed[0].Providers[0])
	pr := p.current()
	if pr == nil || pr.Agent != "fixture" || pr.AgentBackend != "plugin" || pr.AgentPlugin != "opencode-fixture-auth" || p.tab != tabAccounts || !p.focusAccount {
		t.Fatalf("plugin did not enter existing sign-in: %+v", pr)
	}
}

func TestPluginNavigationPrecedesGateway(t *testing.T) {
	f := newFakeAI(t)
	h := testhost.New(t, f.handle)
	p := newPage(h.Env)
	t.Cleanup(p.Close)
	tt := ui.NewTester(p.upstreamNavigation, 1000, 400)
	settle(h, tt)
	if !tt.HasText(i18n.T("aiPlugins.title")) {
		t.Fatal("plugin tab absent")
	}
	plugins, _ := tt.Find(i18n.T("aiPlugins.title"))
	gateway, ok := tt.Find(i18n.T("gateway.title"))
	if !ok || plugins.X >= gateway.X {
		t.Fatal("plugin navigation must precede the gateway")
	}
}
