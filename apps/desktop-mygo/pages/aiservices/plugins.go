package aiservices

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/bindui"
)

type pluginItem struct {
	Spec        string            `json:"spec"`
	Package     string            `json:"package"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Description string            `json:"description"`
	Summary     map[string]string `json:"summary"`
	Source      string            `json:"source"`
	Kind        string            `json:"kind"`
	Installed   bool              `json:"installed"`
	Providers   []agent           `json:"providers"`
	Error       string            `json:"error"`
}

type pluginPanel struct {
	tab, page              int
	kind, filter           string
	discovered             []pluginItem
	discoveryLoaded        bool
	query                  string
	installed, results     []pluginItem
	loaded, searched, busy bool
	err, action            string
	warnings               []string
	generation             uint64
}

const (
	pluginDiscoverTab = iota
	pluginSearchTab
	pluginInstalledTab
	pluginPageSize = 20
)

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
	s.call(p, "list", map[string]string{}, s.acceptInstalled)
}
func (s *pluginPanel) discover(p *page) {
	s.call(p, "discover", map[string]string{}, func(items []pluginItem) { s.discovered, s.discoveryLoaded = items, true })
}
func (s *pluginPanel) search(p *page) {
	s.call(p, "search", map[string]string{"query": strings.TrimSpace(s.query)}, func(items []pluginItem) { s.results, s.searched = items, true })
}
func (s *pluginPanel) install(p *page, spec string) {
	s.call(p, "install", map[string]string{"spec": spec}, func(items []pluginItem) {
		s.acceptInstalled(items)
		p.reader.InvalidateCatalog()
		p.catalog.loaded = false
		p.env.Toast(pluginT("installed"))
	})
}

func (s *pluginPanel) acceptInstalled(items []pluginItem) {
	s.installed, s.loaded = items, true
	for _, rows := range [][]pluginItem{s.results, s.discovered} {
		for i := range rows {
			rows[i].Installed, rows[i].Providers, rows[i].Error = false, nil, ""
			for _, item := range items {
				if rows[i].Package == item.Package {
					rows[i].Installed, rows[i].Providers = true, item.Providers
					rows[i].Error = item.Error
					if item.Version != "" {
						rows[i].Version = item.Version
					}
				}
			}
		}
	}
}

func pluginKind(kind string) string {
	switch kind {
	case "":
		return "provider"
	case "hooks":
		return "middleware"
	case "middleware", "agent", "tools", "page":
		return kind
	default:
		return "other"
	}
}

// Pagination bounds rendered controls while keeping the entire directory
// reachable; filtering never drops a plugin solely because of its kind.
func (s *pluginPanel) discoveryPage() ([]pluginItem, int) {
	query := strings.ToLower(strings.TrimSpace(s.filter))
	filtered := make([]pluginItem, 0, len(s.discovered))
	for _, item := range s.discovered {
		if s.kind != "" && s.kind != "all" && pluginKind(item.Kind) != s.kind {
			continue
		}
		text := item.Name + " " + item.Package + " " + item.Description + " " + item.Summary[language()]
		if !strings.Contains(strings.ToLower(text), query) {
			continue
		}
		filtered = append(filtered, item)
	}
	total := len(filtered)
	s.page = max(0, min(s.page, max(0, (total-1)/pluginPageSize)))
	start := s.page * pluginPageSize
	return filtered[start:min(start+pluginPageSize, total)], total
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

func (s *pluginPanel) View(p *page) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(kit.HeadingGap)).Children(func() {
		if kit.SubTabs(&s.tab, []string{pluginT("discover"), pluginT("search"), pluginT("installedTitle")}, nil) && !s.busy {
			s.err, s.warnings = "", nil
		}
		if !s.busy && s.err == "" {
			if s.tab == pluginDiscoverTab && !s.discoveryLoaded {
				s.discover(p)
			}
			if s.tab == pluginInstalledTab && !s.loaded {
				s.load(p)
			}
		}
		if s.err != "" {
			kit.Notice(kit.Failure, "", s.err, nil)
		}
		for _, warning := range s.warnings {
			kit.Notice(kit.Caution, "", warning, nil)
		}
		if s.busy {
			label := "loading"
			if s.action == "install" {
				label = "installing"
			}
			kit.Status(pluginT(label))
		}

		switch s.tab {
		case pluginDiscoverTab:
			s.discoverView(p)
		case pluginSearchTab:
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
				kit.TextInput(&s.query).Style(style.Grow(1), style.MinWidth(220)).Placeholder(pluginT("query")).Label(pluginT("query")).Disabled(s.busy)
				kit.Button(pluginT("search"), icons.Search, s.busy && s.action == "search").Disabled(s.busy).OnClick(bindui.Action(func() {
					s.search(p)
				}))
				kit.Button(pluginT("installByName"), icons.Download, s.busy && s.action == "install").Disabled(s.busy || strings.TrimSpace(s.query) == "").OnClick(bindui.Action(func() {
					s.install(p, strings.TrimSpace(s.query))
				}))
			})
			if s.searched {
				if len(s.results) == 0 {
					kit.Help(pluginT("noResults"))
				}
				s.items(p, s.results)
			}
		case pluginInstalledTab:
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
				kit.Caption(i18n.T("aiPlugins.count", "count", len(s.installed))).Style(style.Grow(1))
				kit.Button(i18n.T("common.refresh"), icons.RefreshCw, false).Disabled(s.busy).OnClick(bindui.Action(func() {
					s.load(p)
				}))
			})
			if s.loaded && len(s.installed) == 0 {
				kit.Help(pluginT("empty"))
			}
			s.items(p, s.installed)
		}
	})
}

func (s *pluginPanel) discoverView(p *page) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
		before := s.filter
		kit.TextInput(&s.filter).Style(style.Grow(1), style.MinWidth(180)).Placeholder(pluginT("filter")).Label(pluginT("filter"))
		if before != s.filter {
			s.page = 0
		}
		kinds := []kit.SelectOption{}
		for _, kind := range []string{"all", "provider", "middleware", "agent", "tools", "page", "other"} {
			kinds = append(kinds, kit.SelectOption{Value: kind, Label: pluginT("kind." + kind)})
		}
		if s.kind == "" {
			s.kind = "all"
		}
		changed, trigger := kit.Select(&s.kind, kinds)
		trigger.Label(pluginT("kind"))
		if changed {
			s.page = 0
		}
		kit.Button(pluginT("refresh"), icons.RefreshCw, false).Disabled(s.busy).OnClick(bindui.Action(func() {
			s.discover(p)
		}))
	})
	rows, total := s.discoveryPage()
	if s.discoveryLoaded {
		kit.Caption(i18n.T("aiPlugins.count", "count", total))
		if total == 0 {
			kit.Help(pluginT("noResults"))
		}
	}
	s.items(p, rows)

	if total > pluginPageSize {
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {

			kit.Button(pluginT("previous"), icons.ChevronLeft, false).Disabled(s.page == 0).OnClick(bindui.Action(func() {
				s.page--
			}))
			kit.Caption(i18n.T("aiPlugins.page", "page", s.page+1, "pages", (total+pluginPageSize-1)/pluginPageSize)).Style(style.Grow(1))
			kit.Button(pluginT("next"), icons.ChevronRight, false).Disabled((s.page+1)*pluginPageSize >= total).OnClick(bindui.Action(func() {
				s.page++
			}))
		})
	}
}

func (s *pluginPanel) items(p *page, items []pluginItem) {
	if len(items) == 0 {
		return
	}
	kit.Panel(func() {
		for _, item := range items {
			item := item
			ui.Column().Key(item.Spec).Style(style.Width(style.Fill), style.Gap(8), style.Padding(kit.RowPadY, kit.RowPadX)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Wrap(true)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(180), style.Gap(4)).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
							kit.Strong(item.Name).Style(style.MinWidth(0), style.Shrink(1))
							if item.Kind != "" || item.Error != "" || item.Installed && len(item.Providers) == 0 {
								kit.Badge(pluginT("unavailable"), kit.Info)
							}
						})
						kit.Caption(strings.TrimSpace(item.Package + " " + item.Version)).Selectable()
						kit.Caption(pluginT("kind." + pluginKind(item.Kind)))
					})
					if !item.Installed {
						kit.PrimaryButton(pluginT("install"), icons.Download, false).Disabled(s.busy || item.Kind != "").OnClick(bindui.Action(func() {
							s.install(p, item.Spec)
						}))
					} else if len(item.Providers) == 0 {
						kit.Caption(pluginT("noProviders"))
					}
					for _, a := range item.Providers {
						a := a
						label := pluginT("addAccount")
						if len(item.Providers) > 1 {
							label = a.Name
						}
						kit.Button(label, icons.UserRound, false).Disabled(s.busy || p.draft == nil || len(p.draft.Value.Providers) >= maxProviders).OnClick(bindui.Action(func() {
							p.usePlugin(a)
						}))
					}
				})
				if item.Kind != "" {
					kit.Help(pluginT("requires." + pluginKind(item.Kind)))
				}
				description := item.Summary[language()]
				if description == "" {
					description = item.Description
				}
				if description != "" {
					kit.Help(description)
				}
				if item.Error != "" {
					kit.Notice(kit.Failure, "", item.Error, nil)
				}
			})
		}
	})
}
