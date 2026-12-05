package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"slices"
)

// The build checks this registry and every plugin file against the pinned
// community revision. Listing accounts never loads code or contacts a vendor.
//
//go:embed plugin-catalog.json
var pluginCatalogJSON []byte

type accountPlugin struct {
	Installed bool              `json:"-"`
	Spec      string            `json:"-"`
	Legacy    bool              `json:"legacy,omitempty"`
	Kind      string            `json:"kind,omitempty"`
	Icon      string            `json:"icon,omitempty"`
	Summary   map[string]string `json:"summary,omitempty"`
	Package   string            `json:"package"`
	Name      string            `json:"name"`
	Version   string            `json:"version"`
	Directory string            `json:"directory"`
	Entry     string            `json:"entry"`
	Providers []string          `json:"providers"`
	Files     []pluginResource  `json:"files"`
}

type pluginResource struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type pluginResourceCatalog struct {
	Bun struct {
		Version string `json:"version"`
		SHA256  string `json:"executableSHA256"`
	} `json:"bun"`
	Plugins []accountPlugin `json:"plugins"`
}

var bundledPluginResources = func() pluginResourceCatalog {
	var resources pluginResourceCatalog
	if err := json.Unmarshal(pluginCatalogJSON, &resources); err != nil {
		panic(err)
	}
	return resources
}()

func accountPlugins() []accountPlugin {
	return bundledPluginResources.Plugins
}

func accountCatalog() []agentOption {
	options := append([]agentOption(nil), agentOptions...)
	// Withdrawn bundles are kept for existing private profiles only. Hiding
	// their built-in alias too prevents a new account taking the same path.
	for _, p := range accountPlugins() {
		if p.Legacy {
			options = slices.DeleteFunc(options, func(a agentOption) bool { return slices.Contains(p.Providers, a.ID) })
		}
	}
	positions := map[string]int{}
	for index, option := range options {
		positions[option.ID] = index
	}
	for _, plugin := range accountPlugins() {
		if plugin.Legacy {
			continue
		}
		for _, id := range plugin.Providers {
			if index, found := positions[id]; found {
				// One provider stays one choice even when both implementations
				// exist. The explicit backend applies to newly selected accounts;
				// old saved accounts retain their original built-in connection.
				options[index].Backend, options[index].Plugin = "plugin", plugin.Package
				continue
			}
			name := plugin.Name
			switch id {
			case "minimax-code-global":
				name = "MiniMax Code International"
			case "trae-cn":
				name = "Trae CN"
			case "trae-global":
				name = "Trae Global"
			}
			positions[id] = len(options)
			options = append(options, agentOption{ID: id, Name: name, Backend: "plugin", Plugin: plugin.Package})
		}
	}
	// Read only the shared manager's public discovery. A catalog read never
	// starts plugin code or reads another supplier's authentication file.
	installed, _ := installedPlugins()
	for _, p := range installed {
		for _, id := range p.Providers {
			if _, exists := positions[id]; exists {
				continue
			}
			positions[id] = len(options)
			options = append(options, agentOption{ID: id, Name: p.Name, Backend: "plugin", Plugin: p.Package})
		}
	}
	return options
}

func pluginForAgent(agent string) (accountPlugin, bool) {
	installed, _ := installedPlugins()
	selected := os.Getenv("WINONE_AI_PLUGIN_PACKAGE")
	for _, p := range installed {
		if slices.Contains(p.Providers, agent) && selected != "" && p.Package == selected {
			return p, true
		}
	}
	for _, plugin := range accountPlugins() {
		if selected != "" && plugin.Package != selected {
			continue
		}
		for _, id := range plugin.Providers {
			if id == agent {
				return plugin, true
			}
		}
	}
	if selected == "" {
		for _, p := range installed {
			if slices.Contains(p.Providers, agent) {
				return p, true
			}
		}
	}
	return accountPlugin{}, false
}
