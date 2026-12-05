package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/settings"
	"os"
	"path/filepath"
	"testing"
)

func TestManagedPluginsRetainsLastLoadFailureWithoutExecutingCode(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := applyRuntimeSettings(request{}); err != nil {
		t.Fatal(err)
	}
	dir := settings.Dir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	registry := []byte(`{"plugins":[{"spec":"broken-fixture-auth@1.0.0"}]}`)
	if err := os.WriteFile(filepath.Join(dir, "plugins.json"), registry, 0600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(registry)
	note, err := json.Marshal(map[string]any{"list": hex.EncodeToString(digest[:]), "plugins": []plugin.Loaded{{Spec: "broken-fixture-auth@1.0.0", Error: "fixture requires a missing client"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin-loaded.json"), note, 0600); err != nil {
		t.Fatal(err)
	}
	items, err := managedPlugins()
	if err != nil || len(items) != 1 || items[0].Error != "fixture requires a missing client" || len(items[0].Providers) != 0 {
		t.Fatalf("installed plugin failure was lost: %+v, %v", items, err)
	}
}

// Installed code is shared, but discovery must come from the manager's own
// registry and never from another provider's authentication profile.
func TestInstalledPluginCatalogRequiresRegisteredProvider(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WINONE_AI_PLUGINS_HOME", filepath.Join(root, "plugins"))
	if err := os.WriteFile(filepath.Join(root, "plugins.json"), []byte(`{"plugins":[{"spec":"opencode-fixture-auth@1.0.0"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plugin-providers.json"), []byte(`[{"id":"fixture","name":"Fixture","spec":"opencode-fixture-auth@1.0.0"},{"id":"unregistered","spec":"other-auth"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	plugins, err := installedPlugins()
	if err != nil || len(plugins) != 1 || len(plugins[0].Providers) != 1 || plugins[0].Providers[0] != "fixture" {
		t.Fatalf("installed catalog: %+v, %v", plugins, err)
	}
	if _, found := pluginForAgent("unregistered"); found {
		t.Fatal("unregistered provider became executable")
	}
	p, found := pluginForAgent("fixture")
	if !found || !p.Installed || p.Spec != "opencode-fixture-auth@1.0.0" {
		t.Fatalf("installed provider unavailable: %+v", p)
	}
	if err := os.WriteFile(filepath.Join(root, "plugins.json"), []byte(`{"plugins":[{"spec":"opencode-fixture-auth@1.0.0","off":true}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, found := pluginForAgent("fixture"); found {
		t.Fatal("disabled plugin became executable")
	}
}

func TestPluginDiscoveryKeepsAllKindsAndRepositoryInstallSpecs(t *testing.T) {
	market := []plugin.Listing{{Package: "community-account", Name: "Account", Community: true}, {Package: "author-tools", Name: "Tools", Kind: "tools"}, {Package: "community-hook", Name: "Hook", Kind: "hooks", Community: true}}
	tagged := []plugin.Tagged{{Package: "opencode-txhy-translate-auth", Spec: "github:cdredfox/magpie-hy-translate", Description: "Translation"}, {Package: "page-plugin", Spec: "github:author/page", Kind: "page"}, {Package: "agent-plugin", Spec: "github:author/agent", Kind: "agent"}, {Package: "author-tools", Spec: "github:author/tools", Kind: "tools"}}
	rows := pluginCatalogEntries(market, nil, tagged, "")
	if len(rows) != 6 {
		t.Fatalf("discovery truncated kinds or duplicated a package: %+v", rows)
	}
	want := map[string]string{"community-account": "", "author-tools": "tools", "community-hook": "hooks", "opencode-txhy-translate-auth": "", "page-plugin": "page", "agent-plugin": "agent"}
	for _, p := range rows {
		kind, found := want[p.Package]
		if !found || p.Kind != kind {
			t.Fatalf("kind lost: %+v", p)
		}
		delete(want, p.Package)
	}
	if len(want) != 0 {
		t.Fatal("plugins missing", want)
	}
	matched := pluginCatalogEntries(market, nil, tagged, "TXHY")
	if len(matched) != 1 || matched[0].Spec != "github:cdredfox/magpie-hy-translate" {
		t.Fatalf("repository-only package lost: %+v", matched)
	}
}

func TestInstalledPluginCatalogReportsUnreadableRegistry(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WINONE_AI_PLUGINS_HOME", filepath.Join(root, "plugins"))
	if err := os.WriteFile(filepath.Join(root, "plugins.json"), []byte(`{broken`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := installedPlugins(); err == nil {
		t.Fatal("damaged registry became an empty successful list")
	}
}

func TestInstalledPluginCannotReplaceExistingBundleWithoutSelection(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WINONE_AI_PLUGINS_HOME", filepath.Join(root, "plugins"))
	t.Setenv("WINONE_AI_PLUGIN_PACKAGE", "")
	if err := os.WriteFile(filepath.Join(root, "plugins.json"), []byte(`{"plugins":[{"spec":"another-cline-auth@1.0.0"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plugin-providers.json"), []byte(`[{"id":"cline","name":"Other Cline","spec":"another-cline-auth@1.0.0"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if p, found := pluginForAgent("cline"); !found || p.Installed {
		t.Fatal("existing Cline account changed plugin")
	}
	t.Setenv("WINONE_AI_PLUGIN_PACKAGE", "another-cline-auth")
	if p, found := pluginForAgent("cline"); !found || !p.Installed {
		t.Fatal("explicit installed plugin was ignored")
	}
}
