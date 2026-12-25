// Package overview is the Home page: every tool with its switch, module
// packages to install, update and remove, and the shared runtimes they use.
//
// React source: features/modules.tsx, module-installation.tsx,
// module-removal.tsx and package-types.ts. Changes from that layout: the
// tools are rows of one list instead of a grid of cards, success messages
// are toasts, and loading shows placeholder rows.
package overview

import (
	"strconv"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/shell"
	"winone/desktopmygo/widgets"
)

func init() {
	shell.Register("overview", core.Settings, func(env *core.Env) core.Page { return newPage(env) })
}

type page struct {
	*widgets.Modules
	env *core.Env

	install installer
	removal removal
	details map[string]*bool
}

func newPage(env *core.Env) *page {
	p := &page{Modules: widgets.NewModules(env), env: env, details: map[string]*bool{}}
	p.install.page, p.removal.page = p, p
	return p
}

// homeModules names, for each feature of the sidebar, the module whose
// switch Home shows for it. Home lists the sidebar's features in its
// order (shell.Features); its test fails for a feature it does not know,
// so adding or removing one in the sidebar changes Home too.
var homeModules = map[string]string{"capture": "capture", "selection": "selection", "quick-assistant": "quick-assistant",
	"wintray": "wintray", "convenience": "always-on-top"}

// homeRow is one feature of Home: its sidebar page and its module.
type homeRow struct {
	page  shell.PageInfo
	entry *widgets.ModuleEntry
}

// rows lists the sidebar's features in its order, each with its module.
// A module the snapshot lacks (an optional one not installed) leaves its
// feature out, as the sidebar's page then has nothing to show.
func (p *page) rows() []homeRow {
	var rows []homeRow
	for _, feature := range shell.Features() {
		row := homeRow{page: feature}
		if id, ok := homeModules[feature.ID]; ok {
			for i := range p.Snapshot.Modules {
				if p.Snapshot.Modules[i].Manifest.ID == id {
					row.entry = &p.Snapshot.Modules[i]
				}
			}
			if row.entry == nil {
				continue
			}
		} else {
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

// others are the installed modules no feature of the sidebar holds:
// optional packages, kept here to switch and remove. Mouse gestures and
// timed power keep their lifecycle inside Convenience.
func (p *page) others() []widgets.ModuleEntry {
	held := map[string]bool{"stroke": true, "timed-power": true}
	for _, id := range homeModules {
		held[id] = true
	}
	var entries []widgets.ModuleEntry
	for _, entry := range p.Snapshot.Modules {
		if !held[entry.Manifest.ID] {
			entries = append(entries, entry)
		}
	}
	return entries
}

func (p *page) View() {
	busy := p.Busy != "" || p.install.busy || p.install.choosing || p.removal.busy
	p.env.Activity.Report("module-availability", false, busy, nil)
	kit.Page(func() {
		p.FollowFocus()
		p.Notices()
		if p.Snapshot == nil {
			if p.Loading {
				kit.Skeleton(5)
			} else {
				kit.Empty(icons.House, i18n.T("module.loading"), "", func() {

					kit.Button(i18n.T("common.retry"), icons.RefreshCw, false).OnClick(bindui.Action(func() {
						p.Err = ""
						p.Reload(nil)
					}))
				})
			}
			return
		}
		p.tools()
		p.runtimes()
	})
	p.install.dialog()
	p.removal.dialog()
}

func (p *page) tools() {
	s := p.Snapshot
	rows := p.rows()
	active := 0
	var problems []string
	for _, row := range rows {
		if row.entry.Enabled && !row.entry.PendingStop {
			active++
		}
	}
	for _, entry := range s.Modules {
		if problem := widgets.ModuleProblem(entry); problem != "" {
			problems = append(problems, entry.Manifest.Name.String()+"："+problem)
		}
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.GapX(24), style.GapY(12), style.Wrap(true), style.Align(style.Center), style.Justify(style.End)).Children(func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				kit.Caption(i18n.T("dashboard.enabledCount", "count", active, "total", len(rows))).Style(style.SingleLine(true))
				p.install.button(p.Busy != "" || s.ConfigurationError != "")
			})
		})
		if len(problems) > 0 {
			kit.Notice(kit.Info, "", strings.Join(problems, "\n"), nil)
		}
		if s.Cleanup != nil && s.Cleanup.Pending {
			message := s.Cleanup.Error
			if message == "" {
				message = i18n.T("module.cleanupPending")
			}
			kit.Notice(kit.Info, "", message, func() {
				kit.Button(i18n.T("module.retryCleanup"), icons.RefreshCw, p.Busy == "cleanup").Disabled(p.Busy != "").OnClick(bindui.Action(func() {
					p.Run("cleanup", "cleanupPackages", map[string]any{}, i18n.T("module.cleanupFailed"), i18n.T("module.cleanupDone"))
				}))
			})
		}
		kit.Panel(func() {
			for _, row := range rows {
				p.toolRow(*row.entry, row.page.Icon, i18n.T(row.page.Title))
			}
		}).Role(ui.RoleList)
		if others := p.others(); len(others) > 0 {
			kit.Section(icons.Package, i18n.T("overview.otherModules"), "", func() {
				kit.Panel(func() {
					for _, entry := range others {
						p.toolRow(entry, icons.Package, entry.Manifest.Name.String())
					}
				}).Role(ui.RoleList)
			})
		}
	})
}

// toolRow is a module's row: its feature's icon and name, its state and
// switch, and what needs the user's attention.
func (p *page) toolRow(entry widgets.ModuleEntry, icon *ui.SVG, title string) {
	s := p.Snapshot
	id := entry.Manifest.ID
	// Pinning is listed as Convenience, the page that holds it.
	grouped := id == "always-on-top"
	ui.Row().Key(id).Style(style.Width(style.Fill), style.Padding(kit.RowPadY, kit.RowPadX), style.GapX(16), style.GapY(12), style.Align(style.Start), style.Wrap(true)).Role(ui.RoleListItem).Children(func() {
		ui.Icon(icon).Style(style.FontSize(20), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Column().Style(style.Basis(260), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			kit.Strong(title).Role(ui.RoleHeading).Level(3)
			// A grouped feature names what its switch turns on in the same
			// muted line as its purpose, so the row keeps one title.
			if key := "moduleDescription." + id; grouped && i18n.Has(key) {
				kit.Help(i18n.T("overview.groupedFeature", "name", i18n.T("nav.always-on-top"), "description", i18n.T(key)))
			} else if i18n.Has(key) {
				kit.Help(i18n.T(key))
			}
			if problem := widgets.ModuleProblem(entry); problem != "" && !entry.Blocked {
				kit.Help(problem).Selectable()
			}
			p.toolExtras(entry)
		})
		ui.Row().Style(style.Gap(12), style.Align(style.Center), style.NoShrink(true), style.MinHeight(28)).Children(func() {
			text := i18n.T(widgets.ModuleStatus(entry))
			if p.Busy == id {
				text = i18n.T("module.updated")
			}
			kit.Help(text).Style(style.SingleLine(true))
			on := entry.Enabled && !entry.PendingStop
			sw := kit.Switch(&on).Label(i18n.T("module.enableTool", "name", title)).
				Disabled(p.Busy != "" || entry.PendingStop || entry.Blocked || s.ConfigurationError != "")

			sw.OnChange(bindui.Action(func() {
				p.SetEnabled(entry, on)
			}))
		})
	})
}

func (p *page) toolExtras(entry widgets.ModuleEntry) {
	s := p.Snapshot
	id := entry.Manifest.ID
	if entry.Blocked {
		kit.Help(i18n.T("module.packageBlocked"))
		open := p.detail("failure:" + id)
		ui.Collapsible(i18n.T("module.failureDetails"), bindui.Value(open), func() {
			kit.Help(entry.Runtime.Detail).Selectable()
		}).Style(style.FontSize(kit.HelpSize()))
		label := "module.retryPackage"
		if entry.RecoveryID != "" {
			label = "module.restorePackage"
		}
		ui.Row().Style(style.Margin(4, 0, 0, 0)).Children(func() {
			kit.Button(i18n.T(label), icons.RefreshCw, p.Busy == id).Disabled(p.Busy != "").OnClick(bindui.Action(func() {
				p.Run(id, "recoverPackage", map[string]any{"id": id, "revision": s.Revision, "recoveryId": entry.RecoveryID},
					i18n.T("module.recoveryFailed"), i18n.T("module.packageRecovered", "name", entry.Manifest.Name.String()))
			}))
		})
	}

	if entry.PendingStop && !entry.Blocked && s.ConfigurationError == "" {
		ui.Row().Style(style.Margin(4, 0, 0, 0)).Children(func() {
			kit.Button(i18n.T("module.retryClose"), nil, false).Disabled(p.Busy != "").OnClick(bindui.Action(func() {
				p.SetEnabled(entry, false)
			}))
		})
	}

	if s.Packages != nil {
		if dependencies := s.Packages.Dependencies[id]; len(dependencies) > 0 {
			open := p.detail("dependencies:" + id)
			ui.Collapsible(i18n.T("sharedPackages.dependencies")+" · "+itoa(len(dependencies)), bindui.Value(open), func() {
				for _, dependency := range dependencies {
					kit.Help(dependency.ID + " · " + dependency.Version).Selectable()
				}
			}).Style(style.FontSize(kit.HelpSize()))
		}
	}
	if entry.Manifest.Distribution == "optional" && !entry.Blocked {
		disabled := p.Busy != "" || entry.Enabled || entry.PendingStop || s.ConfigurationError != ""
		ui.Row().Style(style.Margin(4, 0, 0, -12)).Children(func() {
			b := kit.GhostButton(i18n.T("module.removePackage"), icons.Trash2, false).Disabled(disabled || p.removal.busy)
			if disabled {
				b.Description(i18n.T("module.closeBeforeRemove"))
			}
			b.OnClick(bindui.Action(func() {
				p.removal.show(id, "", "")
			}))
		})
	}
}

func (p *page) detail(key string) *bool {
	if open, ok := p.details[key]; ok {
		return open
	}
	open := new(bool)
	p.details[key] = open
	return open
}

// runtimes lists the shared runtime packages modules depend on.
func (p *page) runtimes() {
	s := p.Snapshot
	if s.Packages == nil || len(s.Packages.Runtimes) == 0 && s.Packages.Error == "" {
		return
	}
	kit.Section(icons.Package, i18n.T("sharedPackages.title"), kit.Visible(i18n.T("sharedPackages.description")), func() {
		if s.Packages.Error != "" {
			kit.Notice(kit.Failure, "", s.Packages.Error, nil)
		}
		if len(s.Packages.Runtimes) == 0 {
			return
		}
		kit.Panel(func() {

			for _, runtime := range s.Packages.Runtimes {
				ui.Row().Key(runtime.ManifestSHA256).Style(style.Width(style.Fill), style.Padding(kit.RowPadY, kit.RowPadX), style.GapX(24), style.GapY(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Basis(256), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
						ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Baseline)).Children(func() {
							kit.Strong(runtime.Name.String())
							kit.Caption(runtime.Version)
						})
						if runtime.Error != "" {
							kit.InlineError(runtime.Error)
						} else if len(runtime.RequiredBy) > 0 {
							names := make([]string, 0, len(runtime.RequiredBy))
							for _, reference := range runtime.RequiredBy {
								names = append(names, p.referenceName(reference))
							}
							kit.Help(i18n.T("sharedPackages.requiredBy", "names", strings.Join(names, "、")))
						} else {
							kit.Help(i18n.T("sharedPackages.unused"))
						}
					})
					disabled := p.Busy != "" || !runtime.CanRemove || s.ConfigurationError != ""
					b := kit.GhostButton(i18n.T("sharedPackages.remove"), icons.Trash2, false).Disabled(disabled || p.removal.busy)
					if !runtime.CanRemove {
						b.Description(i18n.T("sharedPackages.inUse"))
					}
					b.OnClick(bindui.Action(func() {
						p.removal.show(runtime.ID, "runtime", runtime.ManifestSHA256)
					}))
				})
			}
		})
	})
}

func (p *page) referenceName(reference widgets.PackageReference) string {
	for _, entry := range p.Snapshot.Modules {
		if entry.Manifest.ID == reference.ID {
			return entry.Manifest.Name.String()
		}
	}
	for _, runtime := range p.Snapshot.Packages.Runtimes {
		if runtime.ID == reference.ID {
			return runtime.Name.String()
		}
	}
	return reference.ID
}

func itoa(n int) string { return strconv.Itoa(n) }
