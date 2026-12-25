package wintray

import (
	"strconv"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
)

// handle returns the persistent identity of the input named key, which a
// click on its label focuses.
func (p *page) handle(key string) *ui.Element {
	if h := p.handles[key]; h != nil {
		return h
	}
	h := new(ui.Element)
	p.handles[key] = h
	return h
}

// field lays out an input with its label, which focuses the input when
// clicked, as an HTML label did for its field: the label left and the
// input right, or, stacked, the input below for one that needs the row's
// width. Match kit.Row/Stack's inset inside the shared settings panel.
func field(key, label string, input *ui.Element, stacked bool, control func()) {
	var container ui.Element
	if stacked {
		container = ui.Column().Key(key).Style(s.Width(s.Fill), s.Padding(12, kit.RowPadX), s.Gap(8))
	} else {
		container = ui.Row().Key(key).Style(s.Width(s.Fill), s.MinHeight(kit.RowMinHeight), s.Padding(12, kit.RowPadX), s.GapX(24), s.GapY(8), s.Align(s.Center), s.Wrap(true))
	}
	container.Children(func() {
		text := kit.Label(label)
		if !stacked {

			text.Style(s.Basis(220)).Style(s.Grow(1), s.Shrink(1))
		}
		text.OnClick(bindui.Action(func() {
			input.Focus()
		}))
		control()
	})
}

// numberRow is a setting row editing a whole number within bounds. What is
// typed stays as typed: an unfinished or out-of-range entry marks the field,
// says which numbers it takes and blocks saving (even once the field is
// hidden), rather than being clamped or replaced, as React's NumberField
// kept such input. Up and Down step the number. key names the field in
// p.texts.
func (p *page) numberRow(key, label string, value *int, minimum, maximum int, disabled bool) {
	text, editing := p.texts[key]
	if !editing {
		text = strconv.Itoa(*value)
	}
	_, valid := parseWhole(text, minimum, maximum)
	message := ""
	if !valid {
		message = i18n.T("common.numberRange", "min", minimum, "max", maximum)
	}
	handle := p.handle(key)
	field(key, label, handle, false, func() {
		ui.Column().Style(s.Gap(4), s.Align(s.End)).Children(func() {

			in := kit.TextInput(&text).Style(s.Width(120)).Label(label).Error(message).Disabled(disabled).Ref(handle)
			in.OnChange(bindui.Action(func() {
				p.texts[key] = text
				if n, ok := parseWhole(text, minimum, maximum); ok {
					*value = n
				}
			}))
			step := func(delta int) {
				n, ok := parseWhole(text, minimum, maximum)
				if !ok {
					n = *value
				}
				n = min(max(n+delta, minimum), maximum)
				*value = n
				p.texts[key] = strconv.Itoa(n)
			}

			in.OnKey(func(k ui.KeyEvent) bool {
				if k.Mods != 0 {
					return false
				}
				switch k.Key {
				case ui.KeyUp:
					step(1)
				case ui.KeyDown:
					step(-1)
				default:
					return false
				}
				bindui.Refresh()
				return true
			})
			in.OnFocus(func(focused bool) {
				if !focused {
					if _, ok := parseWhole(p.texts[key], minimum, maximum); ok {
						delete(p.texts, key)
					}
				}
			})
			kit.InlineError(message)
		})
	})
}
