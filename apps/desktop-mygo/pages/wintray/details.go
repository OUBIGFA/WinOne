package wintray

import (
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/desktop"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
	"winone/modules/nativeui/hint"
	"winone/modules/wintray/applications"
)

var openProgramLocation = func(path string) error {
	directory, err := applications.InstallationDirectory(path)
	if err != nil {
		return err
	}
	return desktop.ShellOpen(directory)
}

// programState is whether the selected program runs and shows a window,
// read every 1.5 seconds while its actions can be used. It is separate
// from the settings: reading it never replaces the draft.
type programState struct {
	id      string
	value   *struct{ Running, HasWindow, Visible bool }
	err     string
	pending bool
	// next is when to read again, on the window's clock (c.Now); zero
	// reads at the next frame. requested is when the read started.
	next, requested time.Time
	// generation discards an answer about a program no longer selected.
	generation int
}

// refresh reads the state at the next frame, as after an action.
func (s *programState) refresh() { s.next = time.Time{} }

const statePeriod = 1500 * time.Millisecond

// poll keeps the selected program's state current while the actions are
// usable (the module runs, nothing is unsaved or running, no recovery is
// pending). The window builds no frames while hidden, so neither does it
// read then.
func (p *page) poll(app program, usable bool) {
	c := ui.Current()
	s := &p.state
	if s.id != app.ID {
		s.generation++
		*s = programState{id: app.ID, generation: s.generation}
	}
	if !usable {
		s.next = time.Time{}
		return
	}
	now := c.Now()
	if s.pending {
		return
	}
	if now.Before(s.next) {

		bindui.After(s.next.Sub(now))
		return
	}
	s.pending, s.requested = true, now
	owner, id := s.generation, app.ID
	type state = struct{ Running, HasWindow, Visible bool }
	core.Go(p.env, func() (*state, error) {
		var value struct {
			Running   *bool `json:"running"`
			HasWindow bool  `json:"hasWindow"`
			Visible   bool  `json:"visible"`
		}
		if err := p.env.Host.CallCompletingInto("wintray.program.state", map[string]string{"id": id}, &value); err != nil {
			return nil, err
		}
		if value.Running == nil {
			return nil, core.Errorf(i18n.T("wintray.unknownResult"))
		}
		return &state{*value.Running, value.HasWindow, value.Visible}, nil
	}, func(value *state, err error) {
		if owner != s.generation {
			return
		}
		s.pending, s.next = false, s.requested.Add(statePeriod)
		if err != nil {
			s.value, s.err = nil, err.Error()
			return
		}
		s.value, s.err = value, ""
	})
}

// details shows the selected program: its name and file, the actions on
// the running program, and its settings.
func (p *page) details() {
	app := p.active()

	if app == nil {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(24)).Children(func() {
			kit.Help(i18n.T("wintray.select")).Style(style.TextAlign(style.Center), style.Width(style.Fill))
		})
		return
	}
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16, 4, 20, 20)).Children(func() {
		if p.detailFor != app.ID {
			// Each program opens on its common settings, or on its
			// information when its name is empty.
			p.detailFor, p.detailTab = app.ID, 0
			if strings.TrimSpace(app.Name) == "" {
				p.detailTab = 1
			}
		}
		name := p.displayName(*app)
		ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				kit.Heading(name).Role(ui.RoleHeading).Level(2).Selectable()
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
					button := hint.Attach(kit.IconButton(icons.FolderOpen, i18n.T("wintray.openLocation")),
						i18n.T("wintray.locationHint")).Style(style.Width(24), style.Height(24), style.NoShrink(true)).Disabled(p.blocked())
					button.OnClick(bindui.Action(func() {
						path := app.ExePath
						core.Do(p.env, func() error { return openProgramLocation(path) }, func(err error) {
							if err != nil {
								p.err = err.Error()
							}
						})
					}))
					id := app.ID
					widgets.DropArea(p.env, button, widgets.DropFiles, false, p.blocked(), func(paths []string, err error) {
						if err != nil {
							p.err = err.Error()
							return
						}
						p.replace(id, paths[0])
					})
					kit.Mono(app.ExePath).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…")).Description(app.ExePath).Selectable()
				})
			})
			p.actions(*app, name)
			kit.SubTabs(&p.detailTab, []string{i18n.T("wintray.commonSettings"), i18n.T("wintray.moreSettings")}, p.env.RequestChange)
			ui.Column().Style(style.Width(style.Fill), style.Gap(kit.GroupGap)).Disabled(p.blocked()).Children(func() {
				if p.detailTab == 0 {
					p.timing(app)
				} else {
					p.information(app)
				}
			})
		})
	})
}

// actions starts or closes the program, shows or hides its window and
// removes it from the list.
func (p *page) actions(app program, name string) {
	dirty := p.dirty()
	usable := !p.disabled && !dirty && !p.recovering()
	p.poll(app, usable && !p.busy)
	blocked := !usable || p.busy
	state := p.state.value
	ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Role(ui.RoleGroup).Label(i18n.T("wintray.programActions")).Children(func() {

		if state != nil && state.Running {

			kit.Button(i18n.T("wintray.stop"), icons.Square, p.job == "program.stop").Disabled(blocked).OnClick(bindui.Action(func() {
				p.stopConfirm = true
			}))
		} else {
			kit.Button(i18n.T("wintray.launch"), icons.Play, p.job == "launch").Disabled(blocked).OnClick(bindui.Action(func() {
				p.runJob("launch", map[string]string{"id": app.ID})
			}))
		}
		visible := state != nil && state.Visible
		label, icon := "wintray.showWindow", icons.PanelTop
		if visible {
			label, icon = "wintray.hideWindow", icons.PanelTopClose
		}
		window := kit.Button(i18n.T(label), icon, p.job == "program.window").Disabled(blocked || state == nil || !state.HasWindow)
		if state == nil || !state.HasWindow {
			window.Description(i18n.T("wintray.noWindow"))
		}
		window.OnClick(bindui.Action(func() {
			p.runJob("program.window", map[string]any{"id": app.ID, "visible": !visible})
		}))

		if p.state.err != "" {
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Role(ui.RoleStatus).Children(func() {
				kit.Help(i18n.T("wintray.stateUnavailable")).Description(p.state.err)
				kit.IconButton(icons.RefreshCw, i18n.T("common.retry")).Disabled(blocked).OnClick(bindui.Action(func() {
					p.state.refresh()
				}))
			})
		}
		kit.Button(i18n.T("wintray.remove"), icons.Trash2, false).Disabled(p.blocked()).OnClick(bindui.Action(func() {
			p.removeSelected()
		}))
	})
}

func (p *page) removeSelected() {
	if p.blocked() || p.draft == nil {
		return
	}
	apps := p.draft.Value.ManagedApps
	var kept []core.Preserved[program]
	for _, app := range apps {
		if app.Value.ID == p.selected {
			for key := range p.texts {
				if len(key) > len(app.Value.ID) && key[:len(app.Value.ID)+1] == app.Value.ID+"/" {
					delete(p.texts, key)
				}
			}
			continue
		}
		kept = append(kept, app)
	}
	if kept == nil {
		kept = []core.Preserved[program]{}
	}
	p.draft.Value.ManagedApps = kept
	p.selected = ""
	if len(kept) > 0 {
		p.selected = kept[0].Value.ID
	}
}

func (p *page) stopDialog() {
	app := p.active()
	if !p.stopConfirm || app == nil {
		p.stopConfirm = false
		return
	}
	open := true
	confirmed := kit.Dialog(&open, kit.DialogOptions{
		Title: i18n.T("wintray.stopTitle", "name", p.displayName(*app)), Message: i18n.T("wintray.stopDescription"),
		Confirm: i18n.T("wintray.confirmStop"), Cancel: i18n.T("wintray.cancelReset"), Danger: true,
		ConfirmDisabled: p.busy || p.disabled || p.dirty() || p.recovering(),
	})
	if confirmed {
		p.stopConfirm = false
		p.runJob("program.stop", map[string]any{"id": app.ID, "confirmed": true})
		return
	}
	if !open && !p.busy {
		p.stopConfirm = false
	}
}

// timing is how and when the program starts.
func (p *page) timing(app *program) {
	id := app.ID
	kit.Group(icons.Rocket, i18n.T("settingsDesign.launchBehavior"), "", func() {
		current := mode(*app)
		values := []string{"normal", "tray", "hidden", "task"}
		if !executable(app.ExePath) {
			values = []string{"normal", "hidden"}
		}
		options := make([]kit.SelectOption, len(values))
		for i, value := range values {
			options[i] = kit.SelectOption{Value: value, Label: i18n.T("wintray." + value)}
		}
		kit.Stack(i18n.T("wintray.mode"), "", func() {
			// The choices keep their own width, as React's fit-content
			// track did; the box shrinks with the row, and they wrap,
			// only when they do not fit.
			ui.Row().Style(style.Width(style.Fill)).Children(func() {
				ui.Box().Style(style.Shrink(1), style.MinWidth(0)).Children(func() {
					if kit.Segmented(&current, options, i18n.T("wintray.mode")) {
						p.update(id, func(a *program) { setMode(a, current) })
					}
				})
			})
		})
		if current == "normal" {
			kit.Row(i18n.T("wintray.normalHint"), "", nil)
		}
		// Login observation replaces the delay without clearing its saved value.
		loginWait := (weChatProgram(app.ExePath) && app.WeChatAutoLogin) || (strings.EqualFold(baseName(app.ExePath), "QQ.exe") && app.QQWaitForLogin)
		if current == "tray" && !loginWait {
			kit.Indented(func() {
				p.numberRow(programKey(id, "closeDelay"), i18n.T("wintray.closeDelay"), &app.TrayBehavior.Value.CloseDelaySeconds, 0, 600, p.blocked())
			})
		}
		if weChatProgram(app.ExePath) {
			// Match WinTray: login is independent of window dismissal and also
			// applies to normal/task launches. Hidden mode keeps the saved choice
			// but cannot expose the login UI needed to act on it.
			auto := app.WeChatAutoLogin

			kit.Toggle(&auto, i18n.T("wintray.wechatAutoLogin"), i18n.T("wintray.wechatAutoLoginHint")).Disabled(p.blocked() || current == "hidden").OnChange(bindui.Action(func() {
				p.update(id, func(a *program) { a.WeChatAutoLogin = auto })
			}))
		}
		if strings.EqualFold(baseName(app.ExePath), "QQ.exe") {
			wait := app.QQWaitForLogin

			kit.Toggle(&wait, i18n.T("wintray.qqWaitForLogin"), i18n.T("wintray.qqWaitForLoginHint")).Disabled(p.blocked() || current != "tray").OnChange(bindui.Action(func() {
				p.update(id, func(a *program) { a.QQWaitForLogin = wait })
			}))
		}
	})
	plan := &app.Schedule.Value
	kit.Group(icons.CalendarClock, i18n.T("settingsDesign.schedule"), "", func() {
		enabled := plan.Enabled

		kit.Toggle(&enabled, i18n.T("wintray.schedule"), "").OnChange(bindui.Action(func() {
			p.update(id, func(a *program) { a.Schedule.Value.Enabled = enabled })
		}))
		if plan.Enabled {
			kit.Indented(func() {
				p.numberRow(programKey(id, "startDelay"), i18n.T("wintray.startDelay"), &plan.StartDelayMinutes, 0, 1440, p.blocked())
				p.numberRow(programKey(id, "autoExit"), i18n.T("wintray.autoExit"), &plan.AutoExitMinutes, 0, 1440, p.blocked())
			})
		}
		// Run limits belong to the same plan: available once it is on.
		limit := plan.FrequencyEnabled
		help := ""
		if !plan.Enabled {
			help = kit.Visible(i18n.T("settingsDesign.scheduleRequired"))
		}

		kit.Toggle(&limit, i18n.T("wintray.limitRuns"), help).Disabled(!plan.Enabled).OnChange(bindui.Action(func() {
			p.update(id, func(a *program) { a.Schedule.Value.FrequencyEnabled = limit })
		}))
		if plan.Enabled && plan.FrequencyEnabled {
			kit.Indented(func() {
				p.numberRow(programKey(id, "days"), i18n.T("wintray.days"), &plan.FrequencyDays, 1, 365, p.blocked())
				p.numberRow(programKey(id, "runs"), i18n.T("wintray.runs"), &plan.FrequencyRuns, 1, 1000, p.blocked())
			})
		}
	})
}

// information is the program's name and its startup arguments.
func (p *page) information(app *program) {
	id := app.ID
	kit.Panel(func() {
		kit.Stack("", "", func() {
			kit.Button(i18n.T("wintray.replaceProgram"), icons.FolderOpen, false).OnClick(bindui.Action(func() {
				p.replace(id, "")
			}))
		})
		nameInput := p.handle(programKey(id, "name"))
		field("name:"+id, i18n.T("wintray.name"), nameInput, true, func() {
			name := app.Name
			message := ""
			if strings.TrimSpace(name) == "" {
				message = i18n.T("wintray.nameRequired", "programs", p.displayName(*app))
			}

			kit.TextInput(&name).Style(style.Width(style.Fill)).Label(i18n.T("wintray.name")).Error(message).Ref(nameInput).OnChange(func() { p.update(id, func(a *program) { a.Name = name }) })
		})
		argsInput := p.handle(programKey(id, "args"))
		field("args:"+id, i18n.T("wintray.args"), argsInput, true, func() {
			args := app.Args
			kit.TextInput(&args).Style(style.Width(style.Fill)).Label(i18n.T("wintray.args")).Ref(argsInput).OnChange(func() { p.update(id, func(a *program) { a.Args = args }) })
			kit.HelpHint(i18n.T("wintray.argsHint"))
			if applications.IsPath(app.ExePath) {
				kit.Help(i18n.T("wintray.packagedArgs"))
			}
		})
		if applications.IsPath(app.ExePath) {
			kit.Row(i18n.T("wintray.workingDirectory"), kit.Visible(i18n.T("wintray.packagedDirectory")), nil)
			return
		}
		directoryInput := p.handle(programKey(id, "workingDirectory"))
		field("workingDirectory:"+id, i18n.T("wintray.workingDirectory"), directoryInput, true, func() {
			row := ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				directory := app.WorkingDirectory
				kit.TextInput(&directory).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Label(i18n.T("wintray.workingDirectory")).Ref(directoryInput).OnChange(func() { p.update(id, func(a *program) { a.WorkingDirectory = directory }) })

				kit.Button(i18n.T("wintray.browseDirectory"), icons.FolderOpen, false).Style(style.NoShrink(true)).OnClick(bindui.Action(func() {
					p.busy = true
					core.Go(p.env, func() (string, error) { return p.env.Dialogs.PickFolder(i18n.T("wintray.workingDirectory")) }, func(path string, err error) {
						p.busy = false
						if err != nil {
							p.err = err.Error()
						} else if path != "" {
							p.update(id, func(a *program) { a.WorkingDirectory = path })
						}
					})
				}))
			})
			widgets.DropArea(p.env, row, widgets.DropFolders, false, p.blocked(), func(paths []string, err error) {
				if err != nil {
					p.err = err.Error()
					return
				}
				p.update(id, func(a *program) { a.WorkingDirectory = paths[0] })
			})
			kit.HelpHint(i18n.T("wintray.workingDirectoryHint"))
			if mode(*app) == "task" {
				kit.HelpHint(i18n.T("wintray.taskDirectoryHint"))
			}
		})
	})
}
