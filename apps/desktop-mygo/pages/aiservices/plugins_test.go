package aiservices

import (
	"encoding/json"
	"fmt"
	"testing"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/testhost"
	"winone/modules/nativeui/bindui"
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
	p.plugins.tab = pluginSearchTab
	tt := bindui.NewTester(p.View, float32(1000), float32(900))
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

func TestPluginDiscoveryLoadsWithoutQueryAndInstallsOriginalSpec(t *testing.T) {
	f := newFakeAI(t)
	discoveries, searches := 0, 0
	h := testhost.New(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "capture.ai.plugins.discover":
			discoveries++
			return map[string]any{"plugins": []any{
				map[string]any{"spec": "github:fixture/translation", "package": "opencode-fixture-auth", "name": "Translation", "kind": ""},
				map[string]any{"spec": "fixture-tools", "package": "fixture-tools", "name": "Agent tools", "kind": "tools"},
			}}, nil
		case "capture.ai.plugins.search":
			searches++
			return map[string]any{"plugins": []any{}}, nil
		case "capture.ai.plugins.install":
			var input struct {
				Spec string `json:"spec"`
			}
			if err := json.Unmarshal(raw, &input); err != nil || input.Spec != "github:fixture/translation" {
				t.Fatal("discovery lost the installation spec", err)
			}
			return map[string]any{"plugins": []any{map[string]any{"spec": input.Spec, "package": "opencode-fixture-auth", "name": "Translation", "installed": true, "providers": []any{map[string]any{"id": "fixture", "name": "Translation", "backend": "plugin", "plugin": "opencode-fixture-auth"}}}}}, nil
		}
		return f.handle(method, raw)
	})
	p := newPage(h.Env)
	t.Cleanup(p.Close)
	p.tab = tabPlugins
	tt := bindui.NewTester(p.View, float32(1000), float32(1100))
	settle(h, tt)
	if discoveries != 1 || searches != 0 || len(p.plugins.discovered) != 2 {
		t.Fatalf("opening Discover must browse directly: discover=%d search=%d rows=%d", discoveries, searches, len(p.plugins.discovered))
	}
	if !tt.HasText(pluginT("discover")) || !tt.HasText("Translation") || !tt.HasText("Agent tools") {
		t.Fatal("discovery rows or tabs missing")
	}
	if !tt.HasText(pluginT("unavailable")) {
		t.Fatal("unavailable plugin has no status badge")
	}
	if err := tt.Click(pluginT("install")); err != nil {
		t.Fatal(err)
	}
	settle(h, tt)
	if !p.plugins.discovered[0].Installed || len(p.plugins.discovered[0].Providers) != 1 {
		t.Fatal("install result did not update the discovery row")
	}
	if err := tt.Click(pluginT("addAccount")); err != nil {
		t.Fatal(err)
	}
	settle(h, tt)
	if p.tab != tabAccounts || p.current() == nil || p.current().Agent != "fixture" {
		t.Fatal("discovery did not enter the account chain")
	}
}

func TestPluginDiscoveryPaginationRetainsEveryKindAndLastItem(t *testing.T) {
	s := pluginPanel{kind: "all", page: 1}
	for i := 0; i < 47; i++ {
		s.discovered = append(s.discovered, pluginItem{Name: fmt.Sprintf("Plugin %02d", i), Package: fmt.Sprintf("plugin-%02d", i)})
	}
	s.discovered[46].Kind = "page"
	rows, total := s.discoveryPage()
	if len(rows) != pluginPageSize || rows[0].Name != "Plugin 20" || total != 47 {
		t.Fatalf("middle page: %d %d %+v", len(rows), total, rows)
	}
	s.page = 2
	rows, total = s.discoveryPage()
	if len(rows) != 7 || rows[6].Kind != "page" || total != 47 {
		t.Fatal("last plugin was truncated")
	}
	s.kind = "page"
	s.page = 0
	rows, total = s.discoveryPage()
	if len(rows) != 1 || total != 1 || rows[0].Package != "plugin-46" {
		t.Fatal("non-account plugin disappeared from Discover")
	}
}

func TestPluginNavigationPrecedesGateway(t *testing.T) {
	f := newFakeAI(t)
	h := testhost.New(t, f.handle)
	p := newPage(h.Env)
	t.Cleanup(p.Close)
	tt := bindui.NewTester(p.upstreamNavigation, float32(1000), float32(400))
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

// Discovery must execute the selected adapter even before autosave completes,
// including two plugins exposing the same provider ID.
func TestPluginModelDiscoveryKeepsUnsavedAdapterSelection(t *testing.T) {
	for _, saved := range []bool{false, true} {
		t.Run(fmt.Sprintf("saved=%t", saved), func(t *testing.T) {
			f, h, p, tt := setup(t)
			pr := p.draft.Value.find("one")
			pr.AuthMode, pr.Agent, pr.AgentBackend, pr.AgentPlugin = "account", "cline", "plugin", "selected-cline-auth"
			if saved {
				p.saved = ptr(clone(*p.draft))
				p.saved.Value.find("one").AgentPlugin = "previous-cline-auth"
			}
			panel := newModelsPanel(p, pr)
			defer panel.Close()
			panel.fetch(pr)
			settle(h, tt)
			if len(f.fetched) != 1 {
				t.Fatalf("model discovery requests: %v", f.fetched)
			}
			draft, _ := f.fetched[0]["draft"].(map[string]any)
			if draft == nil || draft["agentPlugin"] != "selected-cline-auth" {
				t.Fatalf("model discovery lost the chosen adapter: %v", f.fetched[0])
			}
		})
	}
}
