package kit

import (
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/design"
	"winone/modules/nativeui/hint"
)

// Spacing and corner radii of settings pages, in DIPs. Rows inside a group
// sit tight; groups stand apart, so a page reads as a few named tasks.
const (
	// PageWidth bounds a settings page's column for comfortable scanning.
	PageWidth = 880
	// WidePageWidth bounds work areas such as lists beside details.
	WidePageWidth = 1200
	// GroupGap separates groups on a page.
	GroupGap = 40
	// HeadingGap separates a group's heading from its rows.
	HeadingGap = 12
	// RowMinHeight is the height of a one-line setting row.
	RowMinHeight = 64
	// RowPadX and RowPadY are a panel row's inner padding; rows built by
	// hand inside a panel use them so every line keeps one inset.
	RowPadX = 24
	RowPadY = 16
	// IndentWidth moves dependent options under the row they depend on.
	IndentWidth = 32
	// ControlHeight is the height of buttons, inputs and selects.
	ControlHeight = 36
	// MarkRadius rounds only a check box glyph.
	MarkRadius = design.RadiusMark
	// MicroRadius rounds micro badges, compact tags and placeholders.
	MicroRadius = design.RadiusXS
	// ItemRadius rounds items nested inside panels, popovers and segmented tracks.
	ItemRadius = design.RadiusSM
	// ControlRadius rounds standard buttons, inputs, selects and nav rows.
	ControlRadius = design.RadiusMD
	// PanelRadius rounds groups, popovers and notices.
	PanelRadius = design.RadiusLG
	// DialogRadius rounds dialogs.
	DialogRadius = design.RadiusXL
	// PillRadius rounds full pills and circular icon buttons.
	PillRadius = design.RadiusFull
)

// Page lays out the column of a settings page; the shell supplies the
// scrolling and the margins.
func Page(fn func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.MaxWidth(PageWidth), s.Margin(0, s.AutoMargin), s.Gap(GroupGap)).Children(fn)
}

// WidePage is Page for work areas that use more width.
func WidePage(fn func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.MaxWidth(WidePageWidth), s.Margin(0, s.AutoMargin), s.Gap(GroupGap)).Children(fn)
}

// visibleMark starts a help text that stays on screen; see Visible.
const visibleMark = "\x1f"

// Visible keeps help on screen instead of behind a hover hint. Use it only
// for a risk, a limit, an irreversible consequence, an error's cause or
// the state of an empty group: other help moves into a hint by the name it
// explains, so a page reads by its names, not its sentences.
func Visible(help string) string {
	if help == "" {
		return ""
	}
	return visibleMark + help
}

// splitHelp returns help without its mark and whether it stays visible.
func splitHelp(help string) (string, bool) { return strings.CutPrefix(help, visibleMark) }

// HelpText returns help without Visible's mark, for elements that show or
// describe it themselves.
func HelpText(help string) string {
	text, _ := splitHelp(help)
	return text
}

// InfoMark is the small "i" beside a name whose help waits in a hover
// hint. It shows while shown is true (its row is hovered or focused) or
// while it has the pointer or the keyboard focus itself; focusable makes
// it a tab stop of its own, for rows whose control does not carry the
// help.
func showHelp(row ui.Element) func() bool {
	hovered := ui.NewSignal(false)
	row.OnHover(hovered.Set)
	return func() bool { return hovered.Get() || row.FocusWithin() }
}
func InfoMark(help string, shown func() bool, focusable bool) ui.Element {
	m := ui.Row().Style(s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(PillRadius), s.Justify(s.Center), s.Align(s.Center), s.TextColor(s.Palette.TextMuted))
	if focusable {
		m = hint.Attach(m.Focusable().Label(i18n.T("notices.details")), help)
	}
	return m.Style(s.Opacity(func() float32 {
		if shown() {
			return 1
		}
		return 0
	}), s.Hover(s.Opacity(1)), s.Focused(s.Opacity(1)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond}})).
		Children(func() { ui.Icon(icons.Info).Style(s.FontSize(16)) })
}

// Section is a group heading over any content: the title, with an
// optional sentence of purpose in a hover hint beside it. Without a title
// the sentence shows as the group's only text, as the state of an empty
// list. The icon argument remains compatible with callers.
func Section(icon *ui.SVG, title, description string, fn func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Gap(HeadingGap)).Children(func() {
		if title != "" || description != "" {
			SectionHeading(icon, title, description)
		}
		fn()
	})
}

// SectionHeading is a Section's heading alone, for groups laid out by hand.
func SectionHeading(icon *ui.SVG, title, description string) ui.Element {
	text, visible := splitHelp(description)
	heading := ui.Column().Style(s.Gap(4))

	shown := showHelp(heading)
	return heading.Children(func() {
		if title == "" {
			// An empty title leaves the sentence alone, for a group whose
			// tab already names it.
			if text != "" {
				Help(text)
			}
			return
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// Task names carry the hierarchy; repeated heading icons
			// compete with the actual actions and navigation.
			Heading(title).Role(ui.RoleHeading).Level(2).Style(s.Shrink(1), s.MinWidth(0))
			if text != "" && !visible {
				InfoMark(text, shown, true)
			}
		})
		if text != "" && visible {
			Help(text)
		}
	})
}

// Group keeps the current heading and spacing, with a panel behind its
// related settings so each section remains distinct from the page canvas.
func Group(icon *ui.SVG, title, description string, rows func()) ui.Element {
	return Section(icon, title, description, func() { Panel(rows) })
}

// Panel restores the grouped surface while using the current shared palette
// and radius. Row padding keeps labels and controls clear of its boundary.
func Panel(rows func()) ui.Element {
	p := Colors()

	return ui.Column().Style(s.Width(s.Fill), s.Background(p.Panel), s.BorderWidth(1), s.BorderColor(p.Hairline), s.Radius(PanelRadius), s.Gap(1)).Dividers(s.Rule{Width: 1, Color: p.Hairline}).Children(rows)
}

// rowName is a row's name with its help, the left side of Row, Toggle and
// Stack.
func rowName(label, help string, shown func() bool, markFocus bool) ui.Element {
	text, visible := splitHelp(help)

	if text == "" || visible {
		return ui.Column().Style(s.Shrink(1), s.Gap(4)).Children(func() {
			Label(label)
			if text != "" {
				Help(text)
			}
		})
	}
	return ui.Row().Style(s.Shrink(1), s.Gap(8), s.Align(s.Center)).Children(func() {
		Label(label).Style(s.Shrink(1), s.MinWidth(0))
		InfoMark(text, shown, markFocus)
	})
}

// Row is a setting: its label on the left, its control on the right. In a
// narrow window the control moves below the text.
func Row(label, help string, control func()) ui.Element {
	// AlignContent centers the wrapped line: without it a row shorter than
	// RowMinHeight keeps its label against the top padding.
	row := ui.Row().Style(s.Width(s.Fill), s.MinHeight(RowMinHeight), s.Padding(RowPadY, RowPadX), s.GapX(24), s.GapY(8), s.Align(s.Center), s.AlignContent(s.Center), s.Wrap(true))

	shown := showHelp(row)
	return row.Children(func() {
		rowName(label, help, shown, true).Style(s.Basis(220), s.Grow(1))

		if control != nil {
			ui.Row().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(control)
		}
	})
}

// Stack is a setting whose control needs the row's width: a path, a long
// text, a list. The label sits above it. Without a label the control names
// itself, as a field does, and a hint's mark sits at the row's top end.
func Stack(label, help string, control func()) ui.Element {
	stack := ui.Column().Style(s.Width(s.Fill), s.Padding(RowPadY, RowPadX), s.Gap(12))

	shown := showHelp(stack)
	text, visible := splitHelp(help)
	return stack.Children(func() {
		switch {
		case label != "":
			rowName(label, help, shown, true)
		case text != "" && visible:
			Help(text)
		case text != "":
			// Over the field's own name line, clear of the control.
			InfoMark(text, shown, true).Style(s.Position(s.Absolute), s.Top(RowPadY), s.Right(RowPadX))
		}
		control()
	})
}

// Indented holds the settings that depend on the row above them, as the
// options of a switch that is on.
func Indented(fn func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.PaddingStart(IndentWidth)).Children(fn)
}

// Toggle is a Row that is a switch as a whole: clicking its label toggles
// it as clicking the switch does, as an HTML label did for its control.
// Its help shows as the switch's hint. It returns the switch, whose
// Changed reports a toggle and which Disabled dims with its label.
func Toggle(value *bool, label, help string) ui.Element {
	text, visible := splitHelp(help)
	sw := bindui.Switch(value).Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(RowMinHeight), s.Padding(RowPadY, RowPadX), s.GapX(24), s.GapY(8), s.Align(s.Center), s.AlignContent(s.Center), s.Wrap(true), s.Cursor(s.CursorPointer)).Label(label)
	if text != "" {
		sw.Description(text)
		if !visible {
			hint.Attach(sw, text)
		}
	}
	on := float32(0)
	if *value {
		on = 1
	}

	pos := on

	hovered := showHelp(sw)
	sw.Children(func() {
		rowName(label, help, hovered, false).Style(s.Basis(220), s.Grow(1))
		switchTrack(pos, hovered)
	})
	return sw
}

// Switch is a standalone on/off switch matching Toggle's track and knob in
// both light and dark themes, without decorative shadow.
func Switch(value *bool) ui.Element {
	sw := bindui.Switch(value).Style(s.NoShrink(true), s.Cursor(s.CursorPointer))
	on := float32(0)
	if *value {
		on = 1
	}

	pos := on

	hovered := showHelp(sw)
	return sw.Children(func() {
		switchTrack(pos, hovered)
	})
}

func switchTrack(pos float32, hovered func() bool) {
	c := ui.Current()
	t := c.Theme()
	off := t.Border.Mix(t.Text, 0.15)

	offKnob := s.RGB(255, 255, 255)
	if t.Dark {
		offKnob = t.Text
	}
	knobColor := offKnob.Mix(t.AccentText, pos)

	ui.Box().Style(s.Width(t.Space(9)), s.Height(t.Space(5)), s.Radius(t.Space(2.5)), s.NoShrink(true), s.Background(func() s.Color {
		if hovered() {
			return t.Border.Mix(t.Text, .25).Mix(t.Accent, pos)
		}
		return off.Mix(t.Accent, pos)
	})).
		Draw(func(p *ui.Painter, r ui.Rect) {
			in := t.Space(0.5)
			d := r.H - 2*in
			knob := ui.Rect{X: r.X + in + pos*(r.W-r.H), Y: r.Y + in, W: d, H: d}
			p.Fill(knob, knobColor, d/2)
		})
}

// CheckMark draws a check box as MyGo's Checkbox does, for a
// ui.CheckboxBase whose row holds more than a label: a picture and badges
// beside the name, all of which toggle it. hovered is the row's.
func CheckMark(on bool, anchor ui.Element) ui.Element {
	c := ui.Current()
	t := c.Theme()

	box := ui.Box().Style(s.Width(t.Space(4)), s.Height(t.Space(4)), s.Radius(MarkRadius), s.NoShrink(true))
	switch {
	case on:

		box.Style(s.Background(s.Palette.Accent))

	default:

		box.Style(s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(t.Border.Mix(t.Text, 0.25)))
	}
	if on {
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			path.MoveTo(r.X+r.W*0.22, r.Y+r.H*0.52).LineTo(r.X+r.W*0.42, r.Y+r.H*0.71).LineTo(r.X+r.W*0.78, r.Y+r.H*0.31)
			p.StrokePath(&path, t.Space(0.5), s.Palette.AccentText)
		})
	}
	return box
}

// PartialMark is CheckMark for a check box over several, some of them
// checked: a dash in the accent box.
func PartialMark() ui.Element {
	c := ui.Current()
	t := c.Theme()

	return ui.Box().Style(s.Width(t.Space(4)), s.Height(t.Space(4)), s.Radius(MarkRadius), s.NoShrink(true), s.Background(s.Palette.Accent)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Line(r.X+r.W*0.25, r.Y+r.H/2, r.X+r.W*0.75, r.Y+r.H/2, t.Space(0.5), s.Palette.AccentText)
		})
}

// Option is one choice of Choices. Help follows the rules of a Row help:
// in a hint unless it is Visible.
type Option struct {
	Label, Help string
	Disabled    bool
}

// Choices is a radio list on a panel, one row per option, for choices
// whose consequences need a sentence. It returns whether the user chose
// another option.
func Choices(selected *int, options []Option) bool {
	c := ui.Current()
	before := *selected
	sig, _ := bindui.Choice("choices", selected)
	t, p := c.Theme(), Colors()

	ui.Column().Style(s.Width(s.Fill), s.Background(p.Panel), s.BorderWidth(1), s.BorderColor(p.Hairline), s.Radius(PanelRadius)).Children(func() {
		ui.RadioGroup(func() {
			for i, option := range options {
				text, visible := splitHelp(option.Help)
				radio := ui.RadioBase(sig, i).Key(i).Style(s.Width(s.Fill), s.MinHeight(RowMinHeight-8), s.Padding(RowPadY, RowPadX), s.Align(s.Center)).Disabled(option.Disabled).Label(option.Label)
				if text != "" {
					radio.Description(text)
					if !visible {
						hint.Attach(radio, text)
					}
				}
				on := *selected == i

				shown := showHelp(radio)
				radio.Children(func() {
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
							dot := ui.Box().Style(s.Width(16), s.Height(16), s.Radius(PillRadius), s.NoShrink(true))
							if on {

								dot.Style(s.Background(s.Palette.Accent))
							} else {

								dot.Style(s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(t.Border.Mix(t.Text, 0.25)))
							}
							dot.Children(func() {

								if on {
									ui.Box().Style(s.Width(8), s.Height(8), s.Radius(PillRadius), s.Background(s.Palette.AccentText), s.Margin(s.AutoMargin))
								}
							})
							Label(option.Label).Style(s.Shrink(1), s.MinWidth(0))
							if text != "" && !visible {
								InfoMark(text, shown, false)
							}
						})
						if text != "" && visible {
							Help(text).Style(s.PaddingStart(32))
						}
					})
				})
			}
		}).Style(s.Width(s.Fill), s.Gap(1)).Dividers(s.Rule{Width: 1, Color: p.Hairline})
	})
	return *selected != before
}

// Fact is one label and value of Facts.
type Fact struct{ Label, Value string }

// Facts lists labeled values in two aligned columns, as a package version,
// publisher and file; values can be selected and copied.
func Facts(facts []Fact) ui.Element {
	return ui.Box().Style(s.Width(s.Fill), s.Columns(s.Tracks(s.FitContent(), s.Fr(1))), s.GapX(16), s.GapY(8)).Children(func() {
		for i, fact := range facts {
			ui.Text(fact.Label).Key(i).Style(s.FontSize(HelpSize()), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
			ui.Text(fact.Value).Key(-1-i).Style(s.FontSize(HelpSize()), s.MinWidth(0)).Selectable()
		}
	})
}

// Disclosure is a Panel whose rows fold away behind a header row, for an
// optional group on a page: the header chevron and title line up with the
// labels of rows inside panels, so a folded group reads as one more panel
// instead of a loose arrow beside the page headings. summary is an
// optional caption at the header end, such as a count. Rows follow Panel
// rules: build them with Row, Toggle or Stack, never bare text, so every
// line keeps the same RowPadX inset. Nested options inside a row keep
// ui.Collapsible.
func Disclosure(title, summary string, open *bool, rows func()) ui.Element {

	p := Colors()

	return ui.Column().Style(s.Width(s.Fill), s.Background(p.Panel), s.BorderWidth(1), s.BorderColor(p.Hairline), s.Radius(PanelRadius)).Children(func() {
		parts := ui.CollapsibleBase(bindui.Value(open))

		tr := parts.Trigger.Style(s.Width(s.Fill)).Style(s.MinHeight(RowMinHeight)).Style(s.Padding(RowPadY, RowPadX)).Style(s.Gap(12), s.Align(s.Center)).
			Style(s.Radius(PanelRadius)).Label(title).Style(s.Cursor(s.CursorPointer))
		tr.Style(s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.6))))

		progress := float32(0)
		if *open {
			progress = 1
		}
		tr.Children(func() {

			ui.Icon(icons.ChevronRight).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)).Style(s.Rotate(90 * progress))
			Label(title).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0))
			if summary != "" {
				Caption(summary).Style(s.SingleLine(true), s.NoShrink(true))
			}
		})
		parts.Panel(func(_ ui.Element) {

			ui.Column().Style(s.Width(s.Fill), s.Gap(1), s.BorderColor(p.Hairline), s.BorderWidth(1, 0, 0, 0)).Dividers(s.Rule{Width: 1, Color: p.Hairline}).Children(rows)
		})
	})
}

// HelpHint is help that has no name beside it, as the format of a field
// below the field: only its InfoMark shows, and the text waits in the hint.
func HelpHint(help string) ui.Element {
	return ui.Row().Children(func() { InfoMark(help, func() bool { return true }, true) })
}
