package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/bindui"
	// Tab is one tab of Tabs.
)

type Tab struct {
	Label string
	Icon  *ui.SVG
}

// Tabs is the first level of a page's tasks: icon and title on one line,
// the chosen one on a neutral surface above a hairline. Each title keeps
// one line; the group wraps when the window cannot fit all tasks in one row.
// Visible titles identify tabs without a redundant hover tooltip.
//
// A new choice goes through request, which applies it at once or after
// the user decides about unsaved changes; request nil applies it directly.
// It reports whether the choice changed in this frame.
func Tabs(selected *int, tabs []Tab, request func(apply func())) bool {
	c := ui.Current()
	t, p := c.Theme(), Colors()
	next := *selected

	sig, changed := bindui.Choice("tabs", &next)
	parts := ui.TabsBase(sig)

	parts.List.Style(s.Width(s.Fill)).Style(s.Wrap(true)).Style(s.Gap(4)).Style(s.Padding(0, 0, 16, 0)).Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Hairline)).Children(func() {
		for i, tab := range tabs {
			chosen := i == *selected

			item := parts.Tab().Style(s.Padding(8, 12)).Style(s.Radius(t.Radius)).Style(s.Gap(8)).Style(s.Align(s.Center)).Style(s.NoShrink(true), s.MinWidth(0)).
				Label(tab.Label).Description(tab.Label)
			color := s.Palette.TextMuted
			item.Style(s.Hover(s.TextColor(s.Palette.Text)))
			if chosen {
				color = s.Palette.Text
			}
			if chosen {
				item.Style(s.Background(p.Selected))
			} else {
				item.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
			}
			item.Style(s.TextColor(color)).Children(func() {
				if tab.Icon != nil {
					ui.Icon(tab.Icon).Style(s.FontSize(16), s.NoShrink(true))
				}
				label := ui.Text(tab.Label).Style(s.SingleLine(true), s.MinWidth(0))
				if chosen {

					label.Style(s.FontWeight(500))
				}

			})
		}
	})
	if !changed || next == *selected {
		return false
	}
	apply := func() { *selected = next }
	if request == nil {
		apply()
	} else {
		request(apply)
	}
	return true
}

// SubTabs is the second level: text only, an underline, no hairline of its
// own, so it reads as part of the panel it switches.
func SubTabs(selected *int, labels []string, request func(apply func())) bool {

	p := Colors()
	next := *selected

	sig, changed := bindui.Choice("tabs", &next)
	parts := ui.TabsBase(sig)

	parts.List.Style(s.Width(s.Fill)).Style(s.Gap(4)).Style(s.Wrap(true)).Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.Hairline)).Children(func() {
		for i, label := range labels {
			chosen := i == *selected

			item := parts.Tab().Style(s.Padding(8, 12)).Style(s.Shrink(1), s.MinWidth(0)).Label(label)
			color := s.Palette.TextMuted
			item.Style(s.Hover(s.TextColor(s.Palette.Text)))
			if chosen {
				color = s.Palette.Text
			}
			indicator := s.Transparent
			if chosen {
				indicator = s.Palette.Accent
			}
			item.Style(s.TextColor(color)).Children(func() {
				ui.Text(label).Style(s.SingleLine(true), s.MinWidth(0), s.FontSize(HelpSize()))
				ui.Box().Style(s.Position(s.Absolute), s.Left(12), s.Right(12), s.Bottom(0), s.Height(2), s.Radius(1), s.Background(indicator))
			})
		}
	})
	if !changed || next == *selected {
		return false
	}
	apply := func() { *selected = next }
	if request == nil {
		apply()
	} else {
		request(apply)
	}
	return true
}
