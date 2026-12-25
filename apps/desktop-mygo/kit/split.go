package kit

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/bindui"
	// SplitState keeps a Split's divider between frames: Percent is the first
	// pane's share of the split's width, from 0 to 100. Keep it in the page's
	// state; set Percent before the first frame for the initial share.
)

type SplitState struct {
	Percent float32
	// area binds the split's row, whose laid-out width turns the
	// divider's movement in DIPs into a share.
	area ui.Element
}

// SplitOptions describe a Split.
type SplitOptions struct {
	// Label names the divider for assistive technology,
	// as "调整列表与设置宽度".
	Label string
	// MinFirst and MinSecond are the least shares, in percent, the
	// divider leaves each pane.
	MinFirst, MinSecond float32
}

// splitStep is how far an arrow key moves the divider, in DIPs.
const splitStep = 16

// Split lays out first and second side by side with a divider between
// them, which the user drags, or moves with the Left and Right keys once
// it has the keyboard focus. Unlike MyGo's ui.Split, the divider carries
// the page's own name and keeps each pane a share of the width, so both
// panes grow with the window. Give the split a height; each pane fills it
// and scrolls on its own.
func Split(s *SplitState, o SplitOptions, first, second func()) ui.Element {

	p := Colors()
	cTheme := ui.Current().Theme()
	clamp := func(v float32) float32 { return min(max(v, o.MinFirst), 100-o.MinSecond) }
	s.Percent = clamp(s.Percent)
	percent := ui.NewSignal(s.Percent)

	row := ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch)).Ref(&s.area)
	return row.Children(func() {

		ui.Column().Style(style.Basis(func() style.Length { return style.Percent(percent.Get()) }), style.NoShrink(true), style.MinWidth(0), style.Overflow(style.ClipX)).Children(first)
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Overflow(style.ClipX)).Children(second)
		// The divider is built last so that it stays above both panes:
		// a hit area of a few DIPs centered on the panes' common edge.

		handle := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(func() style.Length { return style.Percent(percent.Get()) }), style.Width(9), style.Margin(0, 0, 0, -4), style.Cursor(style.CursorResizeEW)).Focusable().Role(ui.RoleSplitter).Label(o.Label).Description(o.Label)
		handle.Draw(func(painter *ui.Painter, r ui.Rect) {
			line := p.Hairline
			if painter.Hovered() || painter.Pressed() {
				line = cTheme.Border
			}
			painter.Fill(ui.Rect{X: r.X + 4, Y: r.Y, W: 1, H: r.H}, line, 0)
			if handle.FocusVisible() {
				painter.FocusRing(r, 0)
			}
		})
		move := func(dx float32) {
			if width := row.Bounds().W; width > 0 {
				s.Percent = clamp(s.Percent + dx*100/width)
				percent.Set(s.Percent)
			}
		}
		bindui.Drag(handle, func(dx, dy float32) { move(dx) })
		handle.OnKey(func(k ui.KeyEvent) bool {
			if k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeyLeft:
				move(-splitStep)
			case ui.KeyRight:
				move(splitStep)
			default:
				return false
			}
			return true
		})
	})
}
