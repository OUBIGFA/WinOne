package aiservices

import (
	"math"
	"strconv"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/kit"
)

// numberText edits a number that may be left empty, as React's number
// inputs did: an empty field shows the placeholder ("default", "no
// limit") and means the setting is not set. What is typed applies once it
// is a number in range (a whole one when whole is set); until then the
// field is marked, the setting keeps its value, and leaving the field
// shows that value again. It returns the
// new value, nil for an empty field, and whether it changed this frame.
func numberText(value *float64, low, high float64, whole bool, placeholder, label string) (*float64, bool) {
	c := ui.Current()
	t := c.Theme()
	format := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatFloat(*v, 'f', -1, 64)
	}
	box := ui.Row().Style(style.MinHeight(kit.ControlHeight), style.Padding(0, 12), style.Radius(t.Radius), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Align(style.Center), style.MinWidth(0), style.Width(160))

	text := bindui.Draft("text", func() string { return format(value) })
	lastValue := bindui.Draft("value", func() string { return format(value) })
	// Match the shared number control: a restored setting replaces its text
	// before TextInputBase builds the visible field, without replacing typing.
	if current := format(value); current != *lastValue {
		*text = current
	}
	var next *float64
	changed := false
	box.Children(func() {
		sig, edited := bindui.Choice("optional-number", text)
		in := ui.TextInputBase(sig).Placeholder(placeholder)
		in.Style(style.Grow(1), style.MinWidth(24)).Label(label)
		bindui.Track(text, in.Element, in.TextSelection, func(a, b int) { in.SetTextSelection(a, b) })
		typed := strings.TrimSpace(*text)
		v, err := strconv.ParseFloat(typed, 64)
		valid := typed == "" || (err == nil && v >= low && v <= high && !math.IsNaN(v) && (!whole || v == math.Trunc(v)))
		if edited && valid {
			if typed != "" {
				next = &v
			}
			changed = true
		}
		if !valid {
			box.Style(style.BorderWidth(1), style.BorderColor(style.Palette.Danger))
		}
		box.Style(style.FocusWithin(style.BorderColor(style.Palette.Accent)))
		in.OnFocus(func(on bool) {
			if !on && !valid {
				*text = format(value)
				sig.Set(*text)
			}
		})
	})
	*lastValue = format(value)
	return next, changed
}

// syncedText is a text field's string kept between frames for a value
// that lives elsewhere: a map entry, a field of a draft that a save
// replaces. A field must edit a string that outlives the frame; this one
// takes what the user typed since the last frame as an edit, and
// otherwise shows the value.
type syncedText struct{ text, shown string }

// sync returns the typed text and true after an edit; otherwise it shows
// current.
func (s *syncedText) sync(current string) (string, bool) {
	if s.text != s.shown {
		s.shown = s.text
		return s.text, true
	}
	s.text, s.shown = current, current
	return "", false
}

// fields are the synced texts of one form, by name.
type fields map[string]*syncedText

func (f fields) get(name string) *syncedText {
	if f[name] == nil {
		f[name] = &syncedText{}
	}
	return f[name]
}
