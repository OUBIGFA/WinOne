package kit

import (
	"strconv"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/kit/icons"
)

// SelectOption is one choice of Select or Segmented: the stored value and
// what the user reads.
type SelectOption struct {
	Value string
	Label string
	Icon  *ui.SVG
}

// Select is a drop-down choosing a value by its label: MyGo's select base
// with WinOne's field look. It returns whether the choice changed.
func Select(selected *string, options []SelectOption) (changed bool, trigger ui.Element) {
	c := ui.Current()
	t, p := c.Theme(), Colors()
	sig, changed := bindui.Choice("select", selected)
	sel := ui.SelectBase(sig)
	current := SelectOption{Value: *selected, Label: *selected}
	for _, option := range options {
		if option.Value == *selected {
			current = option
		}
	}

	b := sel.Trigger.Style(s.MinHeight(ControlHeight)).Style(s.Padding(8, 12)).Style(s.Gap(8)).Style(s.Radius(t.Radius), s.Background(s.Palette.Surface)).
		Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Style(s.Justify(s.SpaceBetween)).Style(s.Align(s.Center), s.MinWidth(160))
	b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Shrink(1), s.MinWidth(0)).Children(func() {

			if current.Icon != nil {
				ui.Icon(current.Icon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			}
			ui.Text(current.Label).Style(s.SingleLine(true), s.MinWidth(0))
		})
		ui.Icon(icons.ChevronDown).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	})
	sel.Popup(func(panel ui.Element) {

		panel.Style(s.Margin(4, 0, 0, 0)).Style(s.Padding(4)).Style(s.Radius(ControlRadius)).Style(s.Background(p.Panel), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
			Style(s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: s.RGBA(0, 0, 0, 2*shadowAlpha(t))})).Style(s.MinWidth(80))
		for _, option := range options {

			item := sel.Item(option.Value).Style(s.Padding(8, 12)).Style(s.Gap(8)).Style(s.Radius(ItemRadius), s.Align(s.Center))
			chosen := option.Value == *selected
			item.Style(s.Focused(s.Background(s.Palette.SurfaceHover)), s.Hover(s.Background(s.Palette.SurfaceHover)))
			item.Children(func() {
				if option.Icon != nil {
					ui.Icon(option.Icon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				}
				label := ui.Text(option.Label).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0))

				if chosen {

					label.Style(s.FontWeight(500))
					ui.Icon(icons.Check).Style(s.FontSize(14), s.NoShrink(true))
				}
			})
		}
	})
	return changed, b
}

// Segmented chooses one of a few short options shown at once, as a theme
// or a language. It returns whether the choice changed.
func Segmented(selected *string, options []SelectOption, label string) bool {
	c := ui.Current()
	t, p := c.Theme(), Colors()
	index := 0
	for i, option := range options {
		if option.Value == *selected {
			index = i
		}
	}
	before := index
	sig, _ := bindui.Choice("segmented", &index)

	seg := ui.SegmentedBase(sig)

	seg.Group.Style(s.AlignSelf(s.Start)).Style(s.Padding(4)).Style(s.Gap(4)).Style(s.Radius(ControlRadius)).Style(s.Background(s.Palette.Surface)).Style(s.BorderWidth(1), s.BorderColor(p.Hairline)).Label(label).Style(s.Wrap(true)).
		Children(func() {
			for i, option := range options {

				item := seg.Segment().Style(s.Padding(4, 12)).Style(s.MinHeight(28)).Style(s.Gap(8)).Style(s.Radius(ItemRadius), s.Align(s.Center)).Label(option.Label)
				if i == index {
					item.Style(s.Background(p.Panel))
					if t.Dark {
						item.Style(s.Background(s.Palette.SurfacePressed))
					}
				} else {
					item.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
				}
				item.Children(func() {
					if option.Icon != nil {
						ui.Icon(option.Icon).Style(s.FontSize(15), s.NoShrink(true))
					}
					text := ui.Text(option.Label).Style(s.SingleLine(true))
					if i == index {

						text.Style(s.FontWeight(500))
					} else {

						text.Style(s.TextColor(s.Palette.TextMuted))
					}
				})
			}
		})
	if index != before && index < len(options) {
		*selected = options[index].Value
		return true
	}
	return false
}

// PathField shows a chosen path, shortened in the middle when it does not
// fit, with the action that chooses another; its accessible description
// retains the full path without a hover tooltip.
func PathField(path, empty, action string, disabled bool) (choose ui.Element) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		shown := path
		if shown == "" {
			shown = empty
		}
		text := ui.Text(shown).Style(s.Font(MonoFont), s.FontSize(HelpSize()), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1), s.Basis(200), s.Grow(1)).Selectable()
		if path == "" {

			text.Style(s.TextColor(s.Palette.TextMuted))
		} else {
			text.Description(path)
		}
		choose = Button(action, icons.FolderOpen, false).Disabled(disabled)
	})
	return choose
}

// TextInput is MyGo's single-line input at ControlHeight, so a field lines
// up with the button or select beside it. A caller's own Height or Padding
// still applies after it.
func TextInput(value *string) *ui.TextInputElement {
	c := ui.Current()
	t := c.Theme()

	input := bindui.Input(value)
	input.Style(s.MinHeight(ControlHeight), s.Padding(t.Space(2), t.Space(3)))
	return input
}

// Itoa formats a count for text.
func Itoa(n int) string { return strconv.Itoa(n) }
