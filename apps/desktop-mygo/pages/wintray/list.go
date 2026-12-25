package wintray

import (
	"strconv"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
)

// draggedProgram is a list row being dragged to another place.
type draggedProgram struct{ id string }

// Widths of the list's control columns and the gap between them, shared by
// the headings and the rows (settings.css: 2.25rem 3.5rem 5rem, gap 1rem).
// The tray switch shows no text of its own: the column heading names it,
// and it keeps its name as label and tooltip, as React's settings surface
// hid the repeated label.
const (
	collectWidth = 36
	orderWidth   = 80
	controlGap   = 16
)

// programList shows the programs in starting order: each with its icon,
// name, tray collection and position, chosen by a click,
// Enter or Space, and moved by dragging or by choosing its position.
func (p *page) programList() {
	apps := p.apps()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(4)).Children(func() {
		// Column headings, which assistive technology skips: each row
		// names its own controls.
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(0, 12, 8, 12), s.Gap(8)).Role(ui.RoleNone).Children(func() {
			ui.Box().Style(s.Width(32), s.NoShrink(true))
			kit.Caption(i18n.T("settingsDesign.programColumn")).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			ui.Row().Style(s.Gap(controlGap), s.NoShrink(true)).Children(func() {
				for _, column := range []struct {
					key   string
					width float32
				}{{"settingsDesign.trayColumn", collectWidth}, {"settingsDesign.orderColumn", orderWidth}} {

					kit.Caption(i18n.T(column.key)).Style(s.Width(column.width), s.SingleLine(true), s.TextAlign(s.Center))
				}
			})
		})

		if len(apps) == 0 {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(80), s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
				kit.Help(i18n.T("wintray.empty")).Style(s.TextAlign(s.Center), s.Width(s.Fill))
			})
			return
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(4)).Role(ui.RoleList).Label(i18n.T("wintray.list")).FocusGroup(ui.Vertical).Children(func() {
			for i, app := range apps {
				p.programRow(i, app.Value)
			}
		})
	})
}

func (p *page) programRow(index int, app program) {
	c := ui.Current()
	t, palette := c.Theme(), kit.Colors()
	name := p.displayName(app)
	selected := app.ID == p.selected
	blocked := p.blocked()
	row := ui.Row().Key(app.ID).Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Align(s.Center), s.Radius(t.Radius)).
		Focusable().Role(ui.RoleListItem).Label(name).Selected(selected)
	// Selected marks the row for assistive technology; the list shows it
	// with the window's own selection fill rather than the accent.

	switch {
	case selected:

		row.Style(s.Background(palette.Selected), s.TextColor(s.Palette.Text))
	default:
		row.Style(s.TextColor(s.Palette.TextMuted))
		if !blocked {
			row.Style(s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
		}
	}
	row.Children(func() {

		if m := p.meta[app.ExePath]; m.icon != nil {
			ui.Image(m.icon).Style(s.Width(32), s.Height(32), s.NoShrink(true))
		} else {
			ui.Icon(icons.AppWindow).Style(s.FontSize(32), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
		ui.Text(name).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Shrink(1), s.MinWidth(48)).Description(name)
		ui.Row().Style(s.Gap(controlGap), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Width(collectWidth), s.Justify(s.Center)).Children(func() {
				on := app.CollectTrayIcon
				sw := kit.Switch(&on).Label(i18n.T("wintray.collect")).Description(i18n.T("wintray.collect")).
					Disabled(blocked || !executable(app.ExePath))

				sw.OnChange(bindui.Action(func() {
					p.update(app.ID, func(a *program) { a.CollectTrayIcon = on })
				}))
			})
			p.orderSelect(index, app, name, blocked)
		})
	})
	// A container takes its input with its children, once built.

	over := ui.NewSignal(false)
	row.OnDragOver(func(d *draggedProgram, in bool) { over.Set(in && !blocked) }).Style(s.When(over, s.BorderWidth(1), s.BorderColor(s.Palette.Accent)))
	row.OnDrop(func(d *draggedProgram, _ ui.Point) {
		if !blocked {
			p.reorder(d.id, app.ID)
			bindui.Refresh()
		}
	})
	if !blocked {
		row.Drag(&draggedProgram{app.ID}).OnClick(bindui.Action(func() { p.selected = app.ID }))
	}
}

// orderSelect moves a program to a position chosen from 1 to the number
// of programs, for the keyboard as dragging is for the pointer.
func (p *page) orderSelect(index int, app program, name string, disabled bool) {
	apps := p.apps()
	options := make([]kit.SelectOption, len(apps))
	for i := range apps {
		options[i] = kit.SelectOption{Value: strconv.Itoa(i + 1), Label: strconv.Itoa(i + 1)}
	}
	position := strconv.Itoa(index + 1)
	ui.Box().Style(s.Width(orderWidth), s.NoShrink(true)).Children(func() {
		changed, trigger := kit.Select(&position, options)
		trigger.Style(s.MinWidth(0), s.Width(s.Fill)).Label(i18n.T("wintray.sortPosition", "name", name)).Disabled(disabled)
		if target, err := strconv.Atoi(position); changed && err == nil && target >= 1 && target <= len(apps) {
			p.reorder(app.ID, apps[target-1].Value.ID)
		}
	})
}

// programs is the list beside the selected program's settings: side by
// side with a divider the user moves, or one above the other in a narrow
// window. Both fill the window's height and scroll on their own.
func (p *page) programs() {

	palette := kit.Colors()

	_, height := bindui.Size()
	// Use the actual page position: the shell's title and wrapped tabs vary
	// with language and width. A fixed subtraction would push the list below
	// the viewport after either changed.
	bounds := p.workspace
	available := max(height-bounds.Y-40, 360)
	width := bounds.W
	area := ui.Column().Style(s.Width(s.Fill), s.Height(available), s.BorderColor(palette.Hairline), s.BorderWidth(1, 0, 0, 0))
	ui.AfterFrame(func() {
		b := area.Bounds()
		if b.W > 0 && (p.workspace.W != b.W || p.workspace.Y != b.Y) {
			p.workspace = b
			bindui.Refresh()
		}
	})

	if width < 860 {
		// A list as high as a third of the area, at least 140, at most half.
		listHeight := min(available/2, max(140, available*0.34))
		area.Children(func() {

			ui.Column().Style(s.Width(s.Fill), s.Height(listHeight), s.NoShrink(true)).Children(func() { p.programList() })

			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.BorderColor(palette.Hairline), s.BorderWidth(1, 0, 0, 0)).Children(func() { p.details() })
		})
		return
	}
	area.Children(func() {
		kit.Split(&p.split, kit.SplitOptions{Label: i18n.T("wintray.resizePanels"), MinFirst: 28, MinSecond: 30},
			func() { p.programList() }, func() { p.details() }).Style(s.Grow(1), s.MinHeight(0))
	})
}
