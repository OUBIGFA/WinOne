package wintray

import (
	"context"
	"strings"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/modules/wintray/applications"
)

// Adapted from WinTray 89c246a's installed-app picker. Selection, filters,
// original icons and cancellation stay upstream; additions enter WinOne's
// existing save/undo draft instead of saving the standalone product's file.
type installedAppPicker struct {
	open, loaded, loading bool
	query, kind, failure  string
	apps                  []applications.Application
	icons                 map[string]*ui.Bitmap
	selected              map[string]bool
	list                  *ui.ScrollState
	cancel                context.CancelFunc
	generation            int
}

var enumerateInstalledApps = applications.Enumerate

func (p *page) openInstalledApps() {
	if p.installed == nil {
		p.installed = &installedAppPicker{kind: "all", selected: map[string]bool{}}
	}
	p.installed.open = true
	if !p.installed.loaded && !p.installed.loading {
		p.loadInstalledApps()
	}
}

func (p *page) loadInstalledApps() {
	picker := p.installed
	if picker.cancel != nil {
		picker.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	picker.cancel = cancel
	picker.generation++
	generation := picker.generation
	picker.loading, picker.failure = true, ""
	picker.selected = map[string]bool{}
	core.Go(p.env, func() ([]applications.Application, error) {
		defer cancel()
		return enumerateInstalledApps(ctx)
	}, func(apps []applications.Application, err error) {
		if generation != picker.generation || !picker.open {
			return
		}
		picker.loading, picker.cancel = false, nil
		if err != nil {
			picker.failure = err.Error()
			return
		}
		picker.apps, picker.loaded = apps, true
		picker.icons = make(map[string]*ui.Bitmap, len(apps))
		for _, app := range apps {
			if app.Icon != nil {
				picker.icons[app.Key()] = ui.NewBitmap(app.Icon)
			}
		}

		picker.list = ui.NewScrollState()
	})
}

// Close cancels only this page's catalog read; it never changes applications.
func (p *page) Close() {
	if p.installed != nil {
		p.installed.generation++
		if p.installed.cancel != nil {
			p.installed.cancel()
			p.installed.cancel = nil
		}
	}
}

func (p *page) addInstalledApplications(apps []applications.Application) {
	if p.blocked() || p.draft == nil {
		return
	}
	for _, app := range apps {
		value := newProgram(app.Path, app.Name)
		value.Value.Args, value.Value.WorkingDirectory = app.Args, app.WorkingDirectory
		p.draft.Value.ManagedApps = append(p.draft.Value.ManagedApps, value)
		p.selected = value.Value.ID
		if app.Icon != nil {
			p.meta[app.Path] = meta{name: app.Name, icon: ui.NewBitmap(app.Icon)}
			p.reading[app.Path] = true
		}
	}
}

func (p *page) installedApps() {
	picker := p.installed
	if picker == nil || !picker.open {
		return
	}

	width, height := bindui.Size()

	ui.Dialog(bindui.Value(&picker.open), func(_ ui.Element) {

		ui.Column().Style(s.Width(min(720, width-48)), s.Height(min(580, height-64)), s.MinHeight(0), s.Gap(16)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
				kit.Heading(i18n.T("wintray.installedTitle")).Style(s.Grow(1))
				kit.Button(i18n.T("wintray.installedRefresh"), nil, false).Disabled(picker.loading).OnClick(bindui.Action(func() {
					p.loadInstalledApps()
				}))
			})

			kit.TextInput(&picker.query).Style(s.Width(s.Fill)).Label(i18n.T("wintray.installedSearch")).Placeholder(i18n.T("wintray.installedSearch")).OnChange(bindui.Action(func() {

				picker.list = ui.NewScrollState()
			}))
			if kit.Segmented(&picker.kind, []kit.SelectOption{
				{Value: "all", Label: i18n.T("wintray.installedAll")},
				{Value: "desktop", Label: i18n.T("wintray.installedDesktop")},
				{Value: "store", Label: i18n.T("wintray.installedStore")},
			}, i18n.T("wintray.installedTitle")) {
				picker.list = ui.NewScrollState()
			}
			var filtered []applications.Application
			query := strings.ToLower(strings.TrimSpace(picker.query))
			for _, app := range picker.apps {
				packaged := applications.IsPath(app.Path)
				if picker.kind == "store" && !packaged || picker.kind == "desktop" && packaged {
					continue
				}
				if query == "" || strings.Contains(strings.ToLower(app.Name+" "+app.Path+" "+app.Args), query) {
					filtered = append(filtered, app)
				}
			}
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {

				switch {
				case picker.loading:
					kit.Help(i18n.T("wintray.installedLoading"))
				case picker.failure != "":
					kit.Notice(kit.Failure, i18n.T("wintray.installedFailed"), picker.failure, nil)
				case len(filtered) == 0:
					kit.Help(i18n.T("wintray.installedEmpty"))
				default:

					if picker.list == nil {
						picker.list = ui.NewScrollState()
					}
					ui.List(filtered, func(app applications.Application) string { return app.Key() }, func(app applications.Application, _ ui.ListRow) {
						key := app.Key()
						palette := kit.Colors()
						selected := picker.selected[key]
						row := ui.Row().Key(key).Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(12), s.Radius(kit.ItemRadius), s.Align(s.Center))

						switch {
						case selected:

							row.Style(s.Background(palette.Selected))
						default:
							row.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
						}
						row.Children(func() {

							choice := bindui.Checkbox(&selected, "").Label(app.Name).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Description(strings.TrimSpace(app.Path + " " + app.Args))
							choice.Children(func() {
								if icon := picker.icons[key]; icon != nil {
									ui.Image(icon).Style(s.Width(32), s.Height(32), s.NoShrink(true))
								} else {
									ui.Icon(icons.AppWindow).Style(s.Width(32), s.Height(32), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
								}
								ui.Text(app.Name).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Shrink(1), s.MinWidth(0))
							})

							choice.OnChange(bindui.Action(func() {
								if selected {
									picker.selected[key] = true
								} else {
									delete(picker.selected, key)
								}
							}))
							kind := "wintray.installedDesktop"
							if applications.IsPath(app.Path) {
								kind = "wintray.installedStore"
							}
							kit.Caption(i18n.T(kind)).Style(s.NoShrink(true))
						})
					}).TrackScroll(picker.list).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Label(i18n.T("wintray.installedTitle"))
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
				kit.Caption(i18n.T("wintray.installedSelected", "count", len(picker.selected))).Style(s.Grow(1))

				kit.Button(i18n.T("common.cancel"), nil, false).OnClick(bindui.Action(func() {
					picker.open = false
				}))

				kit.PrimaryButton(i18n.T("wintray.installedAdd"), icons.Plus, false).Disabled(picker.loading || picker.failure != "" || len(picker.selected) == 0 || p.blocked()).OnClick(bindui.Action(func() {
					var selected []applications.Application
					for _, app := range picker.apps {
						if picker.selected[app.Key()] {
							selected = append(selected, app)
						}
					}
					p.addInstalledApplications(selected)
					picker.selected, picker.open = map[string]bool{}, false
				}))
			})
		})
	})
	if !picker.open && picker.cancel != nil {
		picker.generation++
		picker.cancel()
		picker.cancel, picker.loading = nil, false
	}
}
