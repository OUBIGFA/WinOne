package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/yetone/magpie/internal/plugin"
)

// Only the manager's registry and public provider metadata are shared. The
// provider worker uses its own settings.Dir for auth, browser data and caches.
func installedPlugins() ([]accountPlugin, error) {
	home := os.Getenv("WINONE_AI_PLUGINS_HOME")
	if !filepath.IsAbs(home) {
		return nil, nil
	}
	var registry plugin.List
	data, err := os.ReadFile(filepath.Join(filepath.Dir(home), "plugins.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(data, &registry); err != nil {
		return nil, fmt.Errorf("installed plugin registry: %w", err)
	}
	var providers []plugin.Provider
	data, err = os.ReadFile(filepath.Join(filepath.Dir(home), "plugin-providers.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(data, &providers); err != nil {
		return nil, fmt.Errorf("installed plugin discovery: %w", err)
	}
	var result []accountPlugin
	for _, entry := range registry.Plugins {
		if entry.Off {
			continue
		}
		for _, provider := range providers {
			if provider.Spec != entry.Spec {
				continue
			}
			result = append(result, accountPlugin{Installed: true, Spec: entry.Spec, Package: plugin.Name(entry.Spec), Name: provider.Name, Providers: []string{provider.ID}})
		}
	}
	return result, nil
}

type managedPlugin struct {
	Spec        string            `json:"spec"`
	Package     string            `json:"package"`
	Name        string            `json:"name"`
	Version     string            `json:"version,omitempty"`
	Description string            `json:"description,omitempty"`
	Summary     map[string]string `json:"summary,omitempty"`
	Source      string            `json:"source,omitempty"`
	Kind        string            `json:"kind,omitempty"`
	Installed   bool              `json:"installed"`
	Providers   []agentOption     `json:"providers,omitempty"`
	Error       string            `json:"error,omitempty"`
}

func managedPlugins() ([]managedPlugin, error) {
	list, err := plugin.LoadNow()
	if err != nil {
		return nil, err
	}
	providers, _ := plugin.Listed()
	// Upstream binds this passive status record to the current registry hash.
	// Listing an installed plugin must retain its failure without running it.
	loaded, _ := plugin.LastLoaded()
	result := []managedPlugin{}
	for _, entry := range list.Plugins {
		name := plugin.InstalledName(entry.Spec)
		if name == "" {
			name = plugin.Name(entry.Spec)
		}
		item := managedPlugin{Spec: entry.Spec, Package: plugin.Name(entry.Spec), Name: name, Version: plugin.Installed(entry.Spec), Installed: true}
		for _, state := range loaded {
			if state.Spec == entry.Spec {
				item.Error = state.Error
				break
			}
		}
		for _, p := range providers {
			if p.Spec == entry.Spec && !entry.Off && item.Error == "" {
				item.Providers = append(item.Providers, agentOption{ID: p.ID, Name: p.Name, Backend: "plugin", Plugin: item.Package})
			}
		}
		result = append(result, item)
	}
	return result, nil
}

// Match Magpie's unified Discover directory: every market entry and every
// GitHub-tagged package, retaining its original install spec and plugin kind.
func pluginCatalogEntries(market []plugin.Listing, npm []plugin.Hit, tagged []plugin.Tagged, query string) []managedPlugin {
	query = strings.ToLower(strings.TrimSpace(query))
	items := []managedPlugin{}
	seen := map[string]bool{}
	add := func(item managedPlugin) {
		if !seen[item.Package] {
			seen[item.Package] = true
			items = append(items, item)
		}
	}
	for _, p := range market {
		if !strings.Contains(strings.ToLower(p.Package+" "+p.Name+" "+p.Summary["zh"]+" "+p.Summary["en"]), query) {
			continue
		}
		source := "npm"
		if p.Community {
			source = "community"
		}
		add(managedPlugin{Spec: p.Package, Package: p.Package, Name: p.Name, Kind: p.Kind, Summary: p.Summary, Source: source})
	}
	for _, p := range npm {
		add(managedPlugin{Spec: p.Package, Package: p.Package, Name: p.Package, Version: p.Version, Description: p.Description, Source: "npm"})
	}
	for _, p := range tagged {
		if !strings.Contains(strings.ToLower(p.Package+" "+p.Name+" "+p.Repo+" "+p.Description), query) {
			continue
		}
		name := p.Name
		if name == "" {
			name = p.Package
		}
		add(managedPlugin{Spec: p.Spec, Package: p.Package, Name: name, Kind: p.Kind, Version: p.Version, Description: p.Description, Summary: p.Summary, Source: p.URL})
	}
	return items
}

func pluginOperation(ctx context.Context, in request, out io.Writer) error {
	plugin.WinOneManagePlugins()
	encode := json.NewEncoder(out).Encode
	switch in.Operation {
	case "plugins.list":
		items, err := managedPlugins()
		if err != nil {
			return err
		}
		return encode(map[string]any{"plugins": items})
	case "plugins.search", "plugins.discover":
		query := strings.ToLower(strings.TrimSpace(in.PluginQuery))
		if in.Operation == "plugins.discover" {
			query = ""
			// Discover is requested once on entry and by its Refresh action.
			// Let upstream retain its last good lists if a source cannot answer.
			plugin.RefreshMarket()
			plugin.TaggedAskAgain()
		}
		var npm []plugin.Hit
		var tagged []plugin.Tagged
		var npmErr, taggedErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if in.Operation == "plugins.search" {
				npm, npmErr = plugin.Search(ctx, in.PluginQuery)
			}
		}()
		go func() { defer wg.Done(); tagged, taggedErr = plugin.TaggedRepos(ctx) }()
		market := plugin.MarketWait(ctx)
		wg.Wait()
		items := pluginCatalogEntries(market, npm, tagged, query)
		if len(items) == 0 && npmErr != nil && taggedErr != nil {
			return fmt.Errorf("plugin search: %w", errors.Join(npmErr, taggedErr))
		}
		installed, err := managedPlugins()
		if err != nil {
			return err
		}
		for i := range items {
			for _, p := range installed {
				if items[i].Package == p.Package {
					items[i].Installed = true
					items[i].Providers = p.Providers
					items[i].Error = p.Error
				}
			}
		}
		warnings := []string{}
		if npmErr != nil {
			warnings = append(warnings, "npm: "+npmErr.Error())
		}
		if taggedErr != nil {
			warnings = append(warnings, "GitHub: "+taggedErr.Error())
		}
		return encode(map[string]any{"plugins": items, "warnings": warnings})
	case "plugins.install":
		bun, err := os.Executable()
		if err != nil {
			return err
		}
		bun = filepath.Join(filepath.Dir(bun), "runtime", "bun.exe")
		if err = checkPluginResource(ctx, bun, bundledPluginResources.Bun.SHA256, -1); err != nil {
			return err
		}
		if err = os.Setenv("MAGPIE_BUN", bun); err != nil {
			return err
		}
		entry, err := plugin.Add(ctx, in.PluginSpec)
		if err != nil {
			return err
		}
		// Force discovery before reporting usable accounts. The upstream owns
		// provider metadata and writes it for subsequent account/catalog reads.
		providers, err := plugin.Providers(ctx)
		if err != nil {
			return err
		}
		loaded, err := plugin.Plugins(ctx)
		if err != nil {
			return err
		}
		for _, p := range loaded {
			if p.Spec == entry.Spec && p.Error != "" {
				return errors.New(p.Error)
			}
		}
		if !slices.ContainsFunc(providers, func(p plugin.Provider) bool { return p.Spec == entry.Spec }) {
			return errors.New("installed plugin does not expose an AI provider")
		}
		items, err := managedPlugins()
		if err != nil {
			return err
		}
		return encode(map[string]any{"plugins": items})
	default:
		return errors.New("unsupported plugin operation")
	}
}
