package kit

import (
	"math"
	"strconv"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// numberBox edits a number from low to high in steps of step, in one field
// that shows its unit inside it, at the right and muted. What is typed
// applies once it is a number in range on a step's precision; Up and Down
// step; leaving the field shows the value again. label names the field
// for assistive technology.
func numberBox(value *float64, low, high, step float64, unit, label string) ui.Element {
	c := ui.Current()
	t := c.Theme()
	decimals := 0
	if s := strconv.FormatFloat(step, 'f', -1, 64); strings.Contains(s, ".") {
		decimals = len(s) - strings.IndexByte(s, '.') - 1
	}
	scale := math.Pow(10, float64(decimals))
	round := func(v float64) float64 { return math.Round(v*scale) / scale }
	format := func(v float64) string { return strconv.FormatFloat(v, 'f', decimals, 64) }
	box := ui.Row().Style(style.MinHeight(ControlHeight), style.Padding(0, 12), style.Gap(8), style.Align(style.Center), style.Radius(t.Radius), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.MinWidth(0))

	text := bindui.Draft("text", func() string { return format(*value) })
	lastValue := bindui.Draft("value", func() float64 { return *value })
	// Presets and restored drafts can change the number after this field was
	// built. Sync before TextInputBase reads it; keep partial typing otherwise.
	if *value != *lastValue {
		*text = format(*value)
	}
	set := func(v float64) {
		*value = math.Max(low, math.Min(high, round(v)))
		*text = format(*value)
	}
	box.Children(func() {
		sig := ui.NewSignal(*text)
		in := ui.TextInputBase(sig)
		in.Style(style.Grow(1), style.MinWidth(24)).Label(label)
		in.OnChange(bindui.Action(func() {
			*text = sig.Peek()
			if v, err := strconv.ParseFloat(strings.TrimSpace(*text), 64); err == nil && v >= low && v <= high && round(v) == v {
				*value = v
				*lastValue = v
			}
		}))
		in.OnKey(func(k ui.KeyEvent) bool {
			if k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeyUp:
				set(*value + step)
			case ui.KeyDown:
				set(*value - step)
			default:
				return false
			}
			bindui.Refresh()
			return true
		})
		in.OnFocus(func(on bool) {
			if !on {
				*text = format(*value)
				sig.Set(*text)
			}
		})
		box.Style(style.FocusWithin(style.BorderColor(style.Palette.Accent)))
		if unit != "" {
			ui.Text(unit).Style(style.FontSize(HelpSize()), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		}
	})
	*lastValue = *value
	return box
}

// UnitNumber edits a whole number from low to high, as timed power's
// hours, minutes and seconds; it fills the width it is given.
func UnitNumber(value *float64, low, high float64, unit, label string) ui.Element {
	return numberBox(value, low, high, 1, unit, label)
}

// NumberField edits a number from low to high in steps of step, typed or
// stepped with Up and Down, with its unit inside the field, as "%".
func NumberField(value *float64, low, high, step float64, unit, label string) ui.Element {
	return numberBox(value, low, high, step, unit, label).Style(style.Width(120))
}
