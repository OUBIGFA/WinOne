package capture

import (
	"math"
	"strconv"
	"strings"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
)

// The scroll interval's range, in milliseconds.
const (
	minScrollDelay = 100
	maxScrollDelay = 2000
)

// scrollDelay reads the scroll interval as typed: a whole number of
// milliseconds from 100 to 2000, as React's validNumber accepted it.
func scrollDelay(text string) (int, bool) {
	value, ok := parseNumber(text)
	if !ok || value != math.Trunc(value) || value < minScrollDelay || value > maxScrollDelay {
		return 0, false
	}
	return int(value), true
}

func parseNumber(text string) (float64, bool) {
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}

// stepScrollDelay steps the typed interval by one millisecond as a number
// field's arrows do: to the next whole number, within the range; an empty
// or unreadable field steps from zero, so to the minimum.
func stepScrollDelay(text string, up bool) string {
	value, _ := parseNumber(text)
	next := math.Ceil(value) - 1
	if up {
		next = math.Floor(value) + 1
	}
	next = math.Max(minScrollDelay, math.Min(maxScrollDelay, next))
	return strconv.Itoa(int(next))
}

// scrollDelayRow edits the scroll interval. What is typed stays as typed;
// an interval that is not a whole number from 100 to 2000 is marked, and
// the page cannot be saved until it is corrected. Up and Down, and the
// buttons beside the field, step it by one millisecond.
func (p *page) scrollDelayRow() {
	label := i18n.T("capture.delay")
	value, valid := scrollDelay(p.scrollText)
	if valid {
		p.draft.Value.ScrollDelay = value
	}
	message := ""
	if !valid {
		message = i18n.T("common.numberRange", "min", minScrollDelay, "max", maxScrollDelay)
	}
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(kit.RowMinHeight), s.Padding(kit.RowPadY, kit.RowPadX), s.GapX(16), s.GapY(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.Column().Style(s.Basis(220), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			kit.Label(label)
			kit.InlineError(message)
		})
		ui.Row().Style(s.NoShrink(true), s.Gap(4), s.Align(s.Center)).Children(func() {

			in := kit.TextInput(&p.scrollText)

			in.Style(s.Width(96)).Label(label).Ref(&p.scrollField)
			if p.focusScroll {
				in.AutoFocus()
				p.focusScroll = false
			}
			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Mods != 0 || k.Key != ui.KeyUp && k.Key != ui.KeyDown {
					return false
				}
				p.scrollText = stepScrollDelay(k.Text(), k.Key == ui.KeyUp)
				bindui.Refresh()
				return true
			})
			in.Error(message)
			current, _ := parseNumber(p.scrollText)

			kit.IconButton(icons.Minus, i18n.T("capture.scrollDelayDown")).Disabled(valid && current <= minScrollDelay).OnClick(bindui.Action(func() {
				p.scrollText = stepScrollDelay(p.scrollText, false)
			}))
			kit.IconButton(icons.Plus, i18n.T("capture.scrollDelayUp")).Disabled(valid && current >= maxScrollDelay).OnClick(bindui.Action(func() {
				p.scrollText = stepScrollDelay(p.scrollText, true)
			}))
		})
	})
}
