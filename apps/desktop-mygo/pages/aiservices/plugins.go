package aiservices

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
)

type pluginItem struct {
	Spec        string            `json:"spec"`
	Package     string            `json:"package"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Description string            `json:"description"`
	Summary     map[string]string `json:"summary"`
	Source      string            `json:"source"`
	Installed   bool              `json:"installed"`
	Providers   []agent           `json:"providers"`
	Error       string            `json:"error"`
}

type pluginPanel struct {
	query                  string
	installed, results     []pluginItem
	loaded, searched, busy bool
	err, action            string
	warnings               []string
	generation             uint64
}

func pluginT(key string) string { return i18n.T("aiPlugins." + key) }

func (s *pluginPanel) call(p *page, operation string, params map[string]string, done func([]pluginItem)) {
	if s.busy {
		return
	}
	s.busy, s.err, s.action = true, "", operation
	s.generation++
	owner := s.generation
	type reply struct {
		Plugins  []pluginItem `json:"plugins"`
		Warnings []string     `json:"warnings"`
	}
	core.Go(p.env, func() (reply, error) {
		var r reply
		err := p.env.Host.CallCompletingInto("capture.ai.plugins."+operation, params, &r)
		return r, err
	}, func(r reply, err error) {
		if owner != s.generation {
			return
		}
		s.busy = false
		if err != nil {
			s.err = err.Error()
			return
		}
		s.warnings = r.Warnings
		done(r.Plugins)
	})
}
func (s *pluginPanel) load(p *page) {
	s.call(p, "list", map[string]string{}, func(items []pluginItem) { s.installed, s.loaded = items, true })
}
func (s *pluginPanel) search(p *page) {
	s.call(p, "search", map[string]string{"query": strings.TrimSpace(s.query)}, func(items []pluginItem) { s.results, s.searched = items, true })
}
func (s *pluginPanel) install(p *page, spec string) {
	s.call(p, "install", map[string]string{"spec": spec}, func(items []pluginItem) {
		s.installed, s.loaded = items, true
		for i := range s.results {
			for _, item := range items {
				if s.results[i].Package == item.Package {
					s.results[i] = item
				}
			}
		}
		p.reader.InvalidateCatalog()
		p.catalog.loaded = false
		p.env.Toast(pluginT("installed"))
	})
}

// Reuse the ordinary account draft and sign-in editor, including the shared
// save transaction and its protection against losing an incomplete login.
func (p *page) usePlugin(a agent) {
	if p.draft == nil || len(p.draft.Value.Providers) >= maxProviders {
		return
	}
	for _, item := range p.draft.Value.Providers {
		if item.Value.Agent == a.ID && item.Value.AgentBackend == "plugin" && item.Value.AgentPlugin == a.Plugin {
			p.switchTab(tabAccounts)
			p.selected = item.Value.ID
			p.focusAccount = true
			return
		}
	}
	p.switchTab(tabAccounts)
	p.add(&a)
	p.focusAccount = true
}

func (s *pluginPanel) View(c *ui.Context, p *page) {
	if !s.loaded && !s.busy && s.err == "" {
		s.load(p)
	}
	ui.Column(c).FillWidth().Gap(kit.GroupGap).Children(func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
				kit.TextInput(c, &s.query).Grow(1).MinWidth(220).Placeholder(pluginT("query")).Label(pluginT("query")).Disabled(s.busy)
				if kit.Button(c, pluginT("search"), icons.Search, s.busy && s.action == "search").Disabled(s.busy).Clicked() {
					s.search(p)
				}
				if kit.Button(c, pluginT("installByName"), icons.Download, s.busy && s.action == "install").Disabled(s.busy || strings.TrimSpace(s.query) == "").Clicked() {
					s.install(p, strings.TrimSpace(s.query))
				}
			})
			if s.err != "" {
				kit.Notice(c, kit.Failure, "", s.err, nil)
			}
			for _, warning := range s.warnings {
				kit.Notice(c, kit.Caution, "", warning, nil)
			}
			if s.busy {
				label := "loading"
				if s.action == "install" {
					label = "installing"
				}
				kit.Status(c, pluginT(label))
			}
			if s.searched {
				if len(s.results) == 0 {
					kit.Help(c, pluginT("noResults"))
				}
				s.items(c, p, s.results)
			}
		})
		ui.Column(c).FillWidth().Gap(kit.HeadingGap).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				kit.Heading(c, pluginT("installedTitle")).Grow(1)
				if kit.Button(c, i18n.T("common.refresh"), icons.RefreshCw, false).Disabled(s.busy).Clicked() {
					s.load(p)
				}
			})
			if s.loaded && len(s.installed) == 0 {
				kit.Help(c, pluginT("empty"))
			}
			s.items(c, p, s.installed)
		})
	})
}

func (s *pluginPanel) items(c *ui.Context, p *page, items []pluginItem) {
	if len(items) == 0 {
		return
	}
	kit.Panel(c, func() {
		for _, item := range items {
			item := item
			ui.Column(c.Key(item.Spec)).FillWidth().Gap(8).Padding(kit.RowPadY, kit.RowPadX).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Column(c).Grow(1).MinWidth(180).Gap(4).Children(func() {
						kit.Strong(c, item.Name)
						kit.Caption(c, strings.TrimSpace(item.Package+" "+item.Version)).Selectable()
					})
					if !item.Installed {
						if kit.PrimaryButton(c, pluginT("install"), icons.Download, false).Disabled(s.busy).Clicked() {
							s.install(p, item.Spec)
						}
					} else if len(item.Providers) == 0 {
						kit.Caption(c, pluginT("noProviders"))
					}
					for _, a := range item.Providers {
						a := a
						label := pluginT("addAccount")
						if len(item.Providers) > 1 {
							label = a.Name
						}
						if kit.Button(c, label, icons.UserRound, false).Disabled(s.busy || p.draft == nil || len(p.draft.Value.Providers) >= maxProviders).Clicked() {
							p.usePlugin(a)
						}
					}
				})
				description := item.Summary[language()]
				if description == "" {
					description = item.Description
				}
				if description != "" {
					kit.Help(c, description)
				}
				if item.Error != "" {
					kit.Notice(c, kit.Failure, "", item.Error, nil)
				}
			})
		}
	})
}
