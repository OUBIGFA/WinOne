package selection

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
)

// maxActions is the Host's limit of toolbar actions.
const maxActions = 24

// Widths of the position and visibility columns, so the column headings
// stand over their controls in every row.
const (
	positionWidth = 76
	showWidth     = 52
)

// actionIcons are the icons an action can take, in the picker's order,
// by the names the Host stores (resultwindow.ValidateActions).
var actionIcons = []struct {
	name string
	icon *ui.SVG
}{
	{"copy", icons.Copy}, {"translate", icons.Languages}, {"explain", icons.MessageCircleQuestion},
	{"summarize", icons.ListCheck}, {"polish", icons.PenLine}, {"code", icons.CodeXml},
	{"conversation", icons.MessageCircleMore}, {"service", icons.PlugZap}, {"book", icons.BookOpen},
	{"idea", icons.Lightbulb}, {"search", icons.Search}, {"document", icons.FileText},
	{"check", icons.CheckCheck}, {"write", icons.NotebookPen}, {"mail", icons.Mail},
	{"globe", icons.Globe}, {"learn", icons.GraduationCap}, {"calculate", icons.Calculator},
	{"terminal", icons.Terminal}, {"braces", icons.Braces}, {"tasks", icons.ListChecks},
	{"text", icons.TextCursorInput}, {"case", icons.CaseSensitive}, {"wand", icons.WandSparkles},
	{"astroid", icons.Astroid},
}

// actionIcon returns the icon of an action, Sparkles for one it does not
// know.
func actionIcon(name string) *ui.SVG {
	for _, entry := range actionIcons {
		if entry.name == name {
			return entry.icon
		}
	}
	return icons.Sparkles
}

// draggedAction is what a row carries while it is dragged to a new place.
type draggedAction struct{ id string }

// displayName is an action's name in the window's language: English names
// are optional, so the English window falls back to the Chinese one.
func displayName(a *action) string {
	if i18n.Locale() == i18n.English && a.EnglishName != "" {
		return a.EnglishName
	}
	return a.Name
}

func (p *page) actions() []core.Preserved[action] { return p.draft.Value.Actions }

// move puts the action at from at position to, as the position list and
// dragging do.
func (p *page) move(from, to int) {
	actions := p.draft.Value.Actions
	if from == to || from < 0 || to < 0 || from >= len(actions) || to >= len(actions) {
		return
	}
	moved := actions[from]
	actions = append(actions[:from], actions[from+1:]...)
	actions = append(actions[:to], append([]core.Preserved[action]{moved}, actions[to:]...)...)
	p.draft.Value.Actions = actions
}

func (p *page) index(id string) int {
	for i := range p.draft.Value.Actions {
		if p.draft.Value.Actions[i].Value.ID == id {
			return i
		}
	}
	return -1
}

// add appends a custom AI action and opens it with its name selected, as
// React did, up to the Host's limit.
func (p *page) add() {
	if len(p.actions()) >= maxActions {
		return
	}
	id := "custom-" + uuid()
	p.draft.Value.Actions = append(p.draft.Value.Actions, core.Preserved[action]{Value: action{
		ID: id, Name: i18n.T("selection.newAction"), Icon: "polish", Kind: "ai", Enabled: true,
	}})
	p.expanded, p.focus = id, id
}

// uuid returns a random version 4 UUID in lower case, as
// crypto.randomUUID did: the Host takes action IDs of lower-case letters,
// digits and hyphens.
func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	s := hex.EncodeToString(b[:])
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32]
}

func (p *page) remove(id string) {
	if i := p.index(id); i >= 0 {
		actions := p.draft.Value.Actions
		p.draft.Value.Actions = append(actions[:i:i], actions[i+1:]...)
	}
	p.expanded = ""
}

func (p *page) toolbar() {
	ui.Column().Style(style.Width(style.Fill), style.Gap(kit.HeadingGap)).Children(func() {
		kit.SectionHeading(nil, i18n.T("settingsDesign.toolbarActions"), i18n.T("selection.toolbarHint"))
		if p.aiErr != "" {
			kit.Notice(kit.Failure, "", p.aiErr, func() {
				kit.Button(i18n.T("common.retry"), icons.RefreshCw, false).OnClick(bindui.Action(func() {
					p.loadAI()
				}))
			})
		}
		kit.Panel(func() {
			p.columnHeadings()
			actions := p.actions()
			for i := range actions {
				p.actionRow(i, len(actions))
			}
			// Rows change the list only once all are built, so no row is
			// built twice or skipped in this frame.
			if change := p.change; change != nil {
				p.change = nil
				change()
			}
		}).Role(ui.RoleList)
		ui.Row().Children(func() {
			kit.Button(i18n.T("selection.add"), icons.Plus, false).Disabled(len(p.actions()) >= maxActions).OnClick(bindui.Action(func() {
				p.add()
			}))
		})
	})

	if p.quick {
		title := i18n.T("settingsDesign.quickToolbarHelp")
		// A heading of the page's own role, so this group reads as a peer
		// of the toolbar above rather than as smaller bold text.
		kit.Section(nil, title, "", func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Role(ui.RoleGroup).Label(title).Children(func() {
				for _, key := range []string{"settingsDesign.quickToolbarUse", "settingsDesign.quickToolbarDetails"} {
					ui.Row().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
						kit.Help("•").Style(style.NoShrink(true))
						kit.Help(i18n.T(key)).Style(style.Shrink(1), style.MinWidth(0))
					})
				}
			})
		})
	}
}

// columnHeadings names the columns of the action rows; the controls in
// each row carry their own names for assistive technology.
func (p *page) columnHeadings() {

	ui.Row().Style(style.Width(style.Fill), style.Padding(8, kit.RowPadX, 8, 8), style.Gap(12), style.Align(style.Center), style.Background(style.Palette.Background.Alpha(0.45))).Children(func() {
		ui.Box().Style(style.Width(16), style.NoShrink(true))
		kit.Caption(i18n.T("settingsDesign.action")).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Padding(0, 8)).Role(ui.RoleNone)
		kit.Caption(i18n.T("selection.position")).Style(style.Width(positionWidth), style.NoShrink(true), style.SingleLine(true), style.TextAlign(style.Center)).Role(ui.RoleNone)
		kit.Caption(i18n.T("selection.show")).Style(style.Width(showWidth), style.NoShrink(true), style.SingleLine(true), style.TextAlign(style.Center)).Role(ui.RoleNone)
	})
}

// actionRow is one action: a handle to drag it, its name that opens its
// editor, its position and whether it shows, and the editor while open.
func (p *page) actionRow(index, count int) {
	a := &p.draft.Value.Actions[index].Value
	id := a.ID
	name := displayName(a)
	shown := name
	if shown == "" {
		shown = i18n.T("selection.newAction")
	}
	item := ui.Column().Key(id).Style(style.Width(style.Fill)).Role(ui.RoleListItem)

	from := ui.NewSignal(-1)
	item.OnDragOver(func(d draggedAction, in bool) {
		if in && d.id != id {
			from.Set(p.index(d.id))
		} else {
			from.Set(-1)
		}
	})
	item.OnDrop(func(d draggedAction, _ ui.Point) {
		if d.id != id {
			p.move(p.index(d.id), index)
			bindui.Refresh()
		}
	})
	if p.focus == id {

		item.ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
	item.Children(func() {
		ui.Dynamic(func() {
			if i := from.Get(); i >= 0 {
				line := ui.Box().Style(style.Position(style.Absolute), style.Left(8), style.Right(8), style.Height(2), style.Radius(1), style.Background(style.Palette.Accent))
				if i > index {
					line.Style(style.Top(-1))
				} else {
					line.Style(style.Bottom(-1))
				}
			}
		})
		open := p.expanded == id
		header := ui.Row().Style(style.Width(style.Fill), style.Padding(8, kit.RowPadX, 8, 8), style.Gap(12), style.Align(style.Center)).Drag(draggedAction{id})

		dragging := ui.NewSignal(false)
		header.OnDragging(dragging.Set).Style(style.When(dragging, style.Opacity(.4)))
		var parts *ui.CollapsibleParts
		header.Children(func() {
			ui.Icon(icons.GripVertical).Style(style.FontSize(16), style.TextColor(style.Palette.TextMuted), style.NoShrink(true), style.Cursor(style.CursorGrab)).
				Description(i18n.T("selection.dragToReorder"))

			sig := ui.NewSignal(open)
			parts = ui.CollapsibleBase(sig)
			parts.Trigger.OnChange(bindui.Action(func() {
				if sig.Peek() {
					p.expanded = id
				} else {
					p.expanded = ""
				}
			}))

			trigger := parts.Trigger.Style(style.Grow(1)).Style(style.Shrink(1)).Style(style.MinWidth(0)).Style(style.MinHeight(36)).Style(style.Padding(8, 8)).Style(style.Gap(12), style.Radius(kit.ItemRadius)).
				Style(style.Align(style.Center)).Label(i18n.T("selection.editAction", "name", shown))
			trigger.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
			trigger.Children(func() {
				ui.Icon(actionIcon(a.Icon)).Style(style.FontSize(16), style.NoShrink(true))
				label := ui.Text(shown).Style(style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Description(shown)
				if open {

					label.Style(style.FontWeight(600))
				}

				angle := 0
				if open {
					angle = 180
				}
				ui.Icon(icons.ChevronDown).Style(style.FontSize(16), style.TextColor(style.Palette.TextMuted), style.NoShrink(true), style.Rotate(angle))
			})
			position := strconv.Itoa(index)
			options := make([]kit.SelectOption, count)
			for i := range options {
				options[i] = kit.SelectOption{Value: strconv.Itoa(i), Label: strconv.Itoa(i + 1)}
			}
			ui.Row().Style(style.Width(positionWidth), style.NoShrink(true)).Children(func() {
				changed, trigger := kit.Select(&position, options)
				trigger.Style(style.MinWidth(0), style.Width(style.Fill)).Label(shown + " · " + i18n.T("selection.position"))
				if changed {
					if to, err := strconv.Atoi(position); err == nil {
						p.change = func() { p.move(index, to) }
					}
				}
			})
			ui.Row().Style(style.Width(showWidth), style.NoShrink(true), style.Justify(style.Center)).Children(func() {
				kit.Switch(&a.Enabled).Label(i18n.T("selection.showAction", "name", name))
			})
		})
		parts.Panel(func(panel ui.Element) {
			panel.Style(style.Padding(4, kit.RowPadX, 20, 44), style.Gap(16))
			p.editor(a, name)
		})
	})
	if p.focus == id {
		p.focus = ""
	}
}

// editor edits an action: its name in the window's language, its icon,
// and for AI actions the model and the instruction; custom actions can
// be deleted.
func (p *page) editor(a *action, name string) {
	english := i18n.Locale() == i18n.English
	ui.Row().Style(style.Width(style.Fill), style.GapX(16), style.GapY(12), style.Wrap(true), style.Align(style.Start)).Children(func() {
		field(i18n.T("selection.actionName"), func() {
			value := name
			in := kit.TextInput(&value)
			if p.focus == a.ID {
				in.AutoFocus()
				in.SetTextSelection(0, len([]rune(value)))
			}

			in.OnChange(bindui.Action(func() {
				if english {
					a.EnglishName = value
				} else {
					a.Name = value
				}
			}))
		})
		field(i18n.T("selection.icon"), func() {
			var options []kit.SelectOption
			for _, entry := range actionIcons {
				if p.quick && entry.name == "copy" {
					continue
				}
				options = append(options, kit.SelectOption{Value: entry.name, Label: i18n.T("selection.icons." + entry.name), Icon: entry.icon})
			}
			_, trigger := kit.Select(&a.Icon, options)
			trigger.Style(style.MinWidth(0), style.Width(style.Fill))
		})
	})
	if a.Kind != "copy" && p.aiLoaded {
		var value *widgets.AISelection
		if a.Selection != nil && a.Selection.Provider != "" {
			value = a.Selection
		}
		if next, changed := widgets.AIModelSelect(widgets.AIModelSelectOptions{
			Env: p.env, Providers: p.providers, Value: value, Label: name,
			InheritLabel: i18n.T("ai.followDefaultService"), Disabled: p.loading,
		}); changed {
			a.Selection = next
		}
	}

	if a.Kind != "copy" {
		ui.Field(i18n.T("selection.prompt"), func() {

			bindui.Area(&a.Prompt).Lines(3, 12)
		}).Style(style.Width(style.Fill))
	}

	if strings.HasPrefix(a.ID, "custom-") {
		ui.Row().Children(func() {

			kit.Button(i18n.T("selection.remove"), icons.Trash2, false).OnClick(bindui.Action(func() {
				id := a.ID
				p.change = func() { p.remove(id) }
			}))
		})
	}
}

// field is a control with its name above it, which a click on the name
// focuses, in a column that shares a row with another and wraps below it
// when narrow.
func field(label string, control func()) {
	ui.Field(label, control).Style(style.Basis(220), style.Grow(1), style.Shrink(1), style.MinWidth(0))
}
