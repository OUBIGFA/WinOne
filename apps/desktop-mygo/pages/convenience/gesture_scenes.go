package convenience

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
	"winone/modules/stroke"
)

// React source: features/mouse-gestures-scenes.tsx.

// sceneEditor names the action the editor dialog edits.
type sceneEditor struct{ packageID, actionID string }

// sceneAssignment is the assignment dialog's form.
type sceneAssignment struct {
	source, name, gesture, code string
	codeOpen                    bool
}

// scenes is the gestures by scene: the scenes with their switches, the
// chosen scene's actions with their gestures, and dialogs for the scene's
// settings, an action and a new assignment.
type scenes struct {
	t            *gesturesTab
	settingsOpen bool
	advanced     bool
	editor       *sceneEditor
	editorOpen   bool
	assign       *sceneAssignment
	assignOpen   bool
	err          string
	pathPicker   pathPicker
	rulePicker   pathPicker
	// classes is the scene's window classes as typed; classesScope is the
	// scene it was read from.
	classes      string
	classesScope string
	editName     string
	editCode     string
}

// interacting reports an open dialog, which holds the page guard and the
// tabs, as an edit in progress.
func (s *scenes) interacting() bool { return s.settingsOpen || s.editor != nil || s.assign != nil }

var (
	browserScene  = regexp.MustCompile(`(?i)browser|chrome|firefox|msedge|catsxp|浏览器`)
	terminalScene = regexp.MustCompile(`(?i)terminal|powershell|cmd\.exe|终端`)
	editorScene   = regexp.MustCompile(`(?i)code|editor|notepad|编辑器`)
	mediaScene    = regexp.MustCompile(`(?i)music|media|player|音乐|播放器`)
)

// sceneIcon keeps the built-in scenes' symbols; a custom application rule
// shows the generic window unless its name or path names a task.
func sceneIcon(scope stroke.Scope) *ui.SVG {
	builtIn := map[string]*ui.SVG{"explorer-folders": icons.FolderOpen, "global": icons.Monitor, "media": icons.Music,
		"windows": icons.AppWindow, "tabs": icons.PanelsTopLeft, "browser": icons.Globe, "applications": icons.AppWindow, "keyboard": icons.Keyboard}
	if icon := builtIn[scope.ID]; icon != nil {
		return icon
	}
	if scope.Kind == "explorer-folders" {
		return icons.FolderOpen
	}
	identity := strings.Join([]string{scope.ID, scope.Name, scope.ProcessPath, scope.Pattern}, " ")
	switch {
	case browserScene.MatchString(identity):
		return icons.Globe
	case terminalScene.MatchString(identity):
		return icons.Terminal
	case editorScene.MatchString(identity):
		return icons.CodeXml
	case mediaScene.MatchString(identity):
		return icons.Music
	}
	return icons.AppWindow
}

// gestureOptions are the custom trails, then Stroke's seven button and
// wheel gestures.
func gestureOptions(p stroke.Preferences) []kit.SelectOption {
	var options []kit.SelectOption
	for _, g := range p.Gestures {
		options = append(options, kit.SelectOption{Value: g.ID, Label: g.Name})
	}
	for i := range 7 {
		options = append(options, kit.SelectOption{Value: "#" + strconv.Itoa(i), Label: i18n.T("stroke.special" + strconv.Itoa(i))})
	}
	return options
}

func (s *scenes) scope() (stroke.Scope, int, bool) {
	d := s.t.draft
	ordered := orderedScopes(d.Scopes)
	if len(ordered) == 0 {
		return stroke.Scope{}, -1, false
	}
	chosen := ordered[0]
	for _, scope := range ordered {
		if scope.ID == s.t.scopeID {
			chosen = scope
		}
	}
	index := slices.IndexFunc(d.Scopes, func(sc stroke.Scope) bool { return sc.ID == chosen.ID })
	return chosen, index, true
}

// apply takes a model edit, or shows why it failed.
func (s *scenes) apply(next stroke.Preferences, err error) bool {
	if err != nil {
		s.err = i18n.T("stroke." + err.Error())
		return false
	}
	*s.t.draft = next
	s.err = ""
	return true
}

func (s *scenes) updateAction(packageID, actionID string, patch func(*stroke.Action)) {
	scope, _, ok := s.scope()
	if !ok {
		return
	}
	next, id, err := updateSceneAction(*s.t.draft, scope.ID, packageID, actionID, patch)
	if s.apply(next, err) && s.editor != nil {
		s.editor.packageID = id
	}
}

func (s *scenes) addScope() {
	d := s.t.draft
	id := strokeID()
	d.Scopes = append(d.Scopes, stroke.Scope{ID: id, Name: i18n.T("stroke.newScope"), Kind: "application", Packages: []string{}})
	s.t.scopeID, s.settingsOpen, s.err = id, true, ""
}

type actionSource struct {
	value  string
	label  string
	action stroke.Action
}

func (s *scenes) sources() []actionSource {
	var sources []actionSource
	for _, pack := range s.t.draft.ActionPackages {
		for _, action := range pack.Actions {
			sources = append(sources, actionSource{value: pack.ID + "/" + action.ID, label: pack.Name + " · " + action.Name, action: action})
		}
	}
	return sources
}

func (s *scenes) openAssignment() {
	d := s.t.draft
	a := &sceneAssignment{source: "custom", name: i18n.T("stroke.newAction"), gesture: "#1"}
	if len(d.Gestures) > 0 {
		a.gesture = d.Gestures[0].ID
	}
	if sources := s.sources(); len(sources) > 0 {
		first := sources[0]
		a.source, a.name, a.gesture, a.code = first.value, first.action.Name, first.action.Gesture, first.action.Code
	}
	a.codeOpen = a.source == "custom"
	s.assign, s.assignOpen, s.err = a, true, ""
}

func (s *scenes) View(disabled bool) {
	c := ui.Current()
	t := s.t
	d := t.draft
	theme, pal := c.Theme(), kit.Colors()
	ordered := orderedScopes(d.Scopes)
	scope, scopeIndex, hasScope := s.scope()
	ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
			kit.Button(i18n.T("stroke.addScope"), icons.Plus, false).Disabled(disabled || len(d.Scopes) >= 64).OnClick(bindui.Action(func() {
				s.addScope()
			}))
		})
		if s.err != "" && !s.interacting() {
			kit.Notice(kit.Failure, "", s.err, nil)
		}
		// The scenes beside their content; one column in a narrow window.
		ui.Row().Style(style.Width(style.Fill), style.GapX(20), style.GapY(16), style.Wrap(true), style.Align(style.Start)).Children(func() {
			ui.Column().Style(style.Basis(220), style.Grow(0), style.Shrink(1), style.MinWidth(180), style.Gap(4)).Role(ui.RoleGroup).Label(i18n.T("stroke.scopes")).
				Children(func() {

					for _, item := range ordered {
						index := slices.IndexFunc(d.Scopes, func(sc stroke.Scope) bool { return sc.ID == item.ID })
						selected := hasScope && item.ID == scope.ID
						row := ui.Row().Key(item.ID).Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Padding(0, 8, 0, 0), style.Radius(kit.ItemRadius))
						if selected {

							row.Style(style.Background(style.Palette.SurfaceHover))
						}
						row.Children(func() {
							b := ui.ButtonBase().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(44), style.Padding(12, 8), style.Gap(8), style.Justify(style.Start), style.Align(style.Center), style.Radius(theme.Radius)).Label(item.Name).Description(item.Name).Checked(selected).Disabled(disabled)
							b.Children(func() {
								ui.Icon(sceneIcon(item)).Style(style.FontSize(16), style.NoShrink(true), style.TextColor(style.Palette.TextMuted))
								ui.Text(item.Name).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
							})

							b.OnClick(bindui.Action(func() {
								t.scopeID, s.err = item.ID, ""
							}))
							state := "stroke.sceneDisabled"
							if item.Enabled {
								state = "stroke.sceneEnabled"
							}
							kit.Switch(&d.Scopes[index].Enabled).Label(i18n.T("stroke.scopeEnabled", "name", item.Name)).
								Description(i18n.T(state)).Disabled(disabled)
						})
					}
				})
			ui.Column().Style(style.Basis(320), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(12)).Children(func() {
				if !hasScope {
					kit.Help(i18n.T("stroke.emptyScenes"))
					return
				}
				s.content(scope, disabled, pal.Hairline)
			})
		})
	})
	if hasScope {
		s.settingsDialog(scopeIndex, disabled)
		s.editorDialog(scope, disabled)
		s.assignDialog(scope, disabled)
	}
}

// content is the chosen scene: its actions with their gestures.
func (s *scenes) content(scope stroke.Scope, disabled bool, hairline style.Color) {
	t := s.t
	d := t.draft
	entries := sceneActions(*d, scope)
	hint := "stroke.applicationSceneHint"
	switch scope.Kind {
	case "explorer-folders":
		hint = "stroke.explorerSceneHint"
	case "global":
		hint = "stroke.globalSceneHint"
	}
	kit.SectionHeading(nil, scope.Name, i18n.T(hint))
	ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
		kit.Button(i18n.T("stroke.assignGesture"), icons.Plus, false).Disabled(disabled).OnClick(bindui.Action(func() {
			s.openAssignment()
		}))

		kit.GhostButton(i18n.T("stroke.sceneSettings"), icons.Settings, false).Disabled(disabled).OnClick(bindui.Action(func() {
			s.settingsOpen, s.classesScope = true, ""
		}))
		kit.Caption(i18n.T("stroke.sceneActionCount", "count", len(entries)))
	})
	kit.Help(i18n.T("stroke.drawInstruction", "button", i18n.T("stroke."+d.TriggerButton)))
	options := gestureOptions(*d)
	ui.Column().Style(style.Width(style.Fill), style.BorderColor(hairline), style.BorderWidth(1, 0, 0, 0)).Role(ui.RoleList).Label(i18n.T("stroke.sceneGestures")).
		Children(func() {

			for _, entry := range entries {
				pack, action := entry.pack, entry.action
				ui.Row().Key(pack.ID+"/"+action.ID).Style(style.Width(style.Fill), style.Padding(16, 0), style.GapX(16), style.GapY(12), style.Wrap(true), style.Align(style.Center), style.BorderColor(hairline), style.BorderWidth(0, 0, 1, 0)).Role(ui.RoleListItem).Label(i18n.T("stroke.sceneAction", "name", action.Name)).
					Children(func() {
						ui.Row().Style(style.Width(64), style.Height(48), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
							if g, ok := findGesture(*d, action.Gesture); ok {
								gestureThumbnail(g, d.Pen.Color)
							} else {
								ui.Icon(icons.Mouse).Style(style.FontSize(24), style.TextColor(style.Palette.TextMuted))
							}
						})
						ui.Column().Style(style.Basis(160), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
							kit.Strong(action.Name)
							kit.Help(pack.Name)
							if entry.overriddenBy != "" {
								kit.Help(i18n.T("stroke.overriddenAction", "name", entry.overriddenBy))
							}
						})
						gesture := action.Gesture
						changed, trigger := kit.Select(&gesture, options)
						trigger.Label(i18n.T("stroke.gestureFor", "name", action.Name)).Disabled(disabled)
						if changed {
							s.updateAction(pack.ID, action.ID, func(a *stroke.Action) { a.Gesture = gesture })
						}
						ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
							on := action.Enabled

							kit.Switch(&on).Label(i18n.T("stroke.enableAction", "name", action.Name)).Disabled(disabled).OnChange(bindui.Action(func() {
								s.updateAction(pack.ID, action.ID, func(a *stroke.Action) { a.Enabled = on })
							}))
							label := i18n.T("stroke.editNamedAction", "name", action.Name)

							kit.IconButton(icons.CodeXml, label).Disabled(disabled).OnClick(bindui.Action(func() {
								s.editor, s.editorOpen, s.err = &sceneEditor{pack.ID, action.ID}, true, ""
								s.editName, s.editCode = action.Name, action.Code
							}))
						})
					})
			}

			if len(entries) == 0 {
				ui.Column().Style(style.Padding(16, 0)).Children(func() { kit.Help(i18n.T("stroke.emptyScene")) })
			}
		})
	kit.Help(i18n.T("stroke.sceneEditHint"))
}

func findGesture(p stroke.Preferences, id string) (stroke.Gesture, bool) {
	for _, g := range p.Gestures {
		if g.ID == id {
			return g, true
		}
	}
	return stroke.Gesture{}, false
}

// splitLines keeps blank lines while typing; saving drops them.
func splitLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

// settingsDialog edits the chosen scene: its name, what it matches and
// the packages it uses.
func (s *scenes) settingsDialog(index int, disabled bool) {
	if !s.settingsOpen || index < 0 {
		s.settingsOpen = false
		return
	}
	t := s.t
	d := t.draft
	scope := &d.Scopes[index]
	if s.classesScope != scope.ID {
		s.classesScope, s.classes = scope.ID, strings.Join(scope.WindowClasses, "\n")
	}
	s.pathPicker.env, s.rulePicker.env = t.env, t.env
	kit.Dialog(&s.settingsOpen, kit.DialogOptions{
		Title: i18n.T("stroke.sceneSettings"), Message: i18n.T("stroke.sceneSettingsHint"), Width: 640,
		Confirm: i18n.T("stroke.doneEditing"),
		Body: func() {
			kit.Stack(i18n.T("stroke.scopeName"), "", func() {
				kit.TextInput(&scope.Name).Style(style.Width(style.Fill)).Label(i18n.T("stroke.scopeName")).Disabled(disabled)
			})
			kit.Row(i18n.T("stroke.scopeKind"), "", func() {
				kit.Segmented(&scope.Kind, []kit.SelectOption{
					{Value: "explorer-folders", Label: i18n.T("stroke.explorerFolders")},
					{Value: "application", Label: i18n.T("stroke.application")},
					{Value: "global", Label: i18n.T("stroke.global")},
				}, i18n.T("stroke.scopeKind"))
			})
			if scope.Kind == "application" {
				kit.Stack(i18n.T("stroke.scopePath"), "", func() {
					in := kit.TextInput(&scope.ProcessPath).Style(style.Width(style.Fill), style.Font(kit.MonoFont)).Label(i18n.T("stroke.scopePath")).Disabled(disabled)
					widgets.DropArea(t.env, in, widgets.DropFiles, false, disabled, func(paths []string, err error) {
						if err != nil {
							s.err = err.Error()
							return
						}
						if i := slices.IndexFunc(d.Scopes, func(sc stroke.Scope) bool { return sc.ID == s.classesScope }); i >= 0 {
							d.Scopes[i].ProcessPath = paths[0]
						}
					})
					s.pathPicker.View(disabled, func(target strokeWindow) {
						if i := slices.IndexFunc(d.Scopes, func(sc stroke.Scope) bool { return sc.ID == s.classesScope }); i >= 0 {
							d.Scopes[i].ProcessPath = target.ProcessPath
						}
					})
				})
			}

			ui.Collapsible(i18n.T("stroke.advancedScope"), bindui.Value(&s.advanced), func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Padding(8, 0, 0, 0)).Children(func() {
					if scope.Kind == "application" {
						kit.Stack(i18n.T("stroke.scopePattern"), i18n.T("stroke.pathRuleHint"), func() {

							area := bindui.Area(&scope.Pattern).Style(style.Width(style.Fill), style.MinHeight(72), style.Font(kit.MonoFont)).
								Label(i18n.T("stroke.scopePattern")).Disabled(disabled)
							widgets.DropArea(t.env, area, widgets.DropFiles, true, disabled, func(paths []string, err error) {
								if err != nil {
									s.err = err.Error()
									return
								}
								s.appendPatterns(paths, false)
							})
							s.rulePicker.View(disabled, func(target strokeWindow) { s.appendPatterns([]string{target.ProcessPath}, true) })
						})
					}
					kit.Stack(i18n.T("stroke.windowClasses"), "", func() {

						bindui.Area(&s.classes).Style(style.Width(style.Fill), style.MinHeight(72), style.Font(kit.MonoFont)).
							Label(i18n.T("stroke.windowClasses")).Disabled(disabled).OnChange(bindui.Action(func() {
							scope.WindowClasses = splitLines(s.classes)
						}))
					})
					kit.Stack(i18n.T("stroke.scopePackages"), i18n.T("stroke.packageOrder"), func() {
						for _, pack := range d.ActionPackages {
							on := slices.Contains(scope.Packages, pack.ID)

							bindui.Checkbox(&on, pack.Name).Key(pack.ID).Disabled(disabled).OnChange(bindui.Action(func() {
								if on {
									scope.Packages = append(slices.Clone(scope.Packages), pack.ID)
								} else {
									scope.Packages = slices.DeleteFunc(slices.Clone(scope.Packages), func(id string) bool { return id == pack.ID })
								}
							}))
						}
					})
				})
			}).Style(style.FontSize(kit.HelpSize()))
			if s.err != "" {
				kit.Notice(kit.Failure, "", s.err, nil)
			}
		},
		Actions: func() {

			kit.GhostButton(i18n.T("stroke.removeScope"), icons.Trash2, false).Disabled(disabled).OnClick(bindui.Action(func() {
				removed := scope.ID
				ordered := orderedScopes(d.Scopes)
				d.Scopes = slices.DeleteFunc(slices.Clone(d.Scopes), func(sc stroke.Scope) bool { return sc.ID == removed })
				t.scopeID = ""
				for _, sc := range ordered {
					if sc.ID != removed {
						t.scopeID = sc.ID
						break
					}
				}
				s.settingsOpen = false
			}))
		},
	})
}

// appendPatterns adds programs to the scene's path rules, each matched
// exactly; picking a window also clears the full path, which would match
// first.
func (s *scenes) appendPatterns(paths []string, clearPath bool) {
	d := s.t.draft
	i := slices.IndexFunc(d.Scopes, func(sc stroke.Scope) bool { return sc.ID == s.classesScope })
	if i < 0 {
		return
	}
	scope := &d.Scopes[i]
	var parts []string
	if scope.Pattern != "" {
		parts = append(parts, scope.Pattern)
	}
	for _, path := range paths {
		parts = append(parts, escapedProcessPattern(path))
	}
	scope.Pattern = strings.Join(parts, "\n")
	if clearPath {
		scope.ProcessPath = ""
	}
}

// editorDialog edits one of the scene's actions; an edit to a package
// other scenes share copies it for this scene first.
func (s *scenes) editorDialog(scope stroke.Scope, disabled bool) {
	if s.editor == nil {
		return
	}
	t := s.t
	d := t.draft
	var action stroke.Action
	found := false
	for _, pack := range d.ActionPackages {
		if pack.ID == s.editor.packageID {
			for _, a := range pack.Actions {
				if a.ID == s.editor.actionID {
					action, found = a, true
				}
			}
		}
	}
	if !found || !s.editorOpen {
		s.editor, s.editorOpen = nil, false
		return
	}
	editor := *s.editor
	kit.Dialog(&s.editorOpen, kit.DialogOptions{
		Title: i18n.T("stroke.editAction"), Message: i18n.T("stroke.sceneEditHint"), Width: 720,
		Confirm: i18n.T("stroke.doneEditing"),
		Body: func() {
			kit.Stack(i18n.T("stroke.actionName"), "", func() {

				kit.TextInput(&s.editName).Style(style.Width(style.Fill)).Label(i18n.T("stroke.actionName")).Disabled(disabled).OnChange(bindui.Action(func() {
					name := s.editName
					s.updateAction(editor.packageID, editor.actionID, func(a *stroke.Action) { a.Name = name })
				}))
			})
			kit.Stack(i18n.T("stroke.actionGesture"), "", func() {
				gesture := action.Gesture
				changed, trigger := kit.Select(&gesture, gestureOptions(*d))
				trigger.Label(i18n.T("stroke.actionGesture")).Disabled(disabled)
				if changed {
					s.updateAction(editor.packageID, editor.actionID, func(a *stroke.Action) { a.Gesture = gesture })
				}
				if _, custom := findGesture(*d, action.Gesture); custom {
					ui.Row().Children(func() {

						kit.GhostButton(i18n.T("stroke.manageTrail"), nil, false).Disabled(disabled).OnClick(bindui.Action(func() {
							t.gestureID, t.tab = action.Gesture, gesturesTrails
							s.editor, s.editorOpen = nil, false
						}))
					})
				}
			})
			kit.Stack(i18n.T("stroke.actionCode"), "", func() {

				bindui.Area(&s.editCode).Style(style.Width(style.Fill), style.MinHeight(256), style.Font(kit.MonoFont)).Label(i18n.T("stroke.actionCode")).
					Disabled(disabled).OnChange(bindui.Action(func() {
					code := s.editCode
					s.updateAction(editor.packageID, editor.actionID, func(a *stroke.Action) { a.Code = code })
				}))
				kit.HelpHint(i18n.T("stroke.markHint"))
				kit.Help(i18n.T("stroke.scriptHint"))
			})
			if s.err != "" {
				kit.Notice(kit.Failure, "", s.err, nil)
			}
		},
		Actions: func() {
			kit.GhostButton(i18n.T("stroke.removeSceneAction"), icons.Trash2, false).Disabled(disabled).OnClick(bindui.Action(func() {
				next, err := removeSceneAction(*d, scope.ID, editor.packageID, editor.actionID)
				if s.apply(next, err) {
					s.editor, s.editorOpen = nil, false
				}
			}))
		},
	})
	if !s.editorOpen {
		s.editor = nil
	}
}

// assignDialog adds an action to the scene: a copy of an existing one,
// or a script of the user's, with its gesture.
func (s *scenes) assignDialog(scope stroke.Scope, disabled bool) {
	if s.assign == nil {
		return
	}
	if !s.assignOpen {
		s.assign = nil
		return
	}
	t := s.t
	d := t.draft
	a := s.assign
	sources := s.sources()
	options := make([]kit.SelectOption, 0, len(sources)+1)
	for _, source := range sources {
		options = append(options, kit.SelectOption{Value: source.value, Label: source.label})
	}
	options = append(options, kit.SelectOption{Value: "custom", Label: i18n.T("stroke.customAction")})
	add := kit.Dialog(&s.assignOpen, kit.DialogOptions{
		Title: i18n.T("stroke.assignGesture"), Message: i18n.T("stroke.assignGestureHint"), Width: 640,
		Cancel: i18n.T("stroke.cancelAssignment"), Confirm: i18n.T("stroke.addToScene"),
		ConfirmDisabled: disabled || strings.TrimSpace(a.name) == "",
		Body: func() {
			kit.Stack(i18n.T("stroke.chooseAction"), "", func() {
				changed, trigger := kit.Select(&a.source, options)
				trigger.Label(i18n.T("stroke.chooseAction")).Disabled(disabled)
				if changed {
					a.name, a.code = i18n.T("stroke.newAction"), ""
					for _, source := range sources {
						if source.value == a.source {
							a.name, a.gesture, a.code = source.action.Name, source.action.Gesture, source.action.Code
						}
					}
					a.codeOpen = a.source == "custom"
				}
			})
			kit.Stack(i18n.T("stroke.actionName"), "", func() {
				kit.TextInput(&a.name).Style(style.Width(style.Fill)).Label(i18n.T("stroke.actionName")).Disabled(disabled)
			})
			kit.Stack(i18n.T("stroke.actionGesture"), "", func() {
				_, trigger := kit.Select(&a.gesture, gestureOptions(*d))
				trigger.Label(i18n.T("stroke.actionGesture")).Disabled(disabled)
				if g, ok := findGesture(*d, a.gesture); ok {
					ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
						gestureThumbnail(g, d.Pen.Color)
						kit.Help(i18n.T("stroke.assignmentPreview", "button", i18n.T("stroke."+d.TriggerButton), "gesture", g.Name, "action", a.name)).Style(style.Shrink(1))
					})
				}
			})

			ui.Collapsible(i18n.T("stroke.actionCode"), bindui.Value(&a.codeOpen), func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Padding(8, 0, 0, 0)).Children(func() {

					bindui.Area(&a.code).Style(style.Width(style.Fill), style.MinHeight(192), style.Font(kit.MonoFont)).Label(i18n.T("stroke.actionCode")).Disabled(disabled)
					kit.Help(i18n.T("stroke.scriptHint"))
				})
			}).Style(style.FontSize(kit.HelpSize()))
			if s.err != "" {
				kit.Notice(kit.Failure, "", s.err, nil)
			}
		},
	})
	if add {
		next, err := addSceneAction(*d, scope.ID, stroke.Action{Name: a.name, Gesture: a.gesture, Code: a.code, Enabled: true})
		if s.apply(next, err) {
			s.assign, s.assignOpen = nil, false
		}
	}
}
