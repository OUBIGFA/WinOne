package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/bindui"
	// DialogOptions describe a dialog asking about one decision.
)

type DialogOptions struct {
	Title   string
	Message string
	// Error reports why the last attempt failed, inside the dialog.
	Error string
	// Confirm labels the action; empty shows only Cancel.
	Confirm string
	// Cancel labels the way back.
	Cancel string
	// Danger colors Confirm as an action that discards or removes.
	Danger bool
	// Busy shows Confirm working and keeps the dialog open.
	Busy bool
	// ConfirmDisabled keeps Confirm unavailable, as before a check ends.
	ConfirmDisabled bool
	// Header adds content under the title that does not scroll, as tabs.
	Header func()
	// Body adds content between the message and the buttons.
	Body func()
	// Note is a short muted status left of the buttons, as unsaved changes.
	Note string
	// Actions adds buttons before Cancel, as "check again".
	Actions func()
	// Width is the panel's width; zero is 420.
	Width float32
}

// Dialog shows a modal dialog while *open is true. It returns true in the
// frame the user confirms; Cancel, Escape and a click on the backdrop set
// *open to false (unless Busy).
func Dialog(open *bool, o DialogOptions) bool {
	c := ui.Current()
	confirmed := bindui.Draft("dialog-"+o.Title, func() bool { return false })
	dismissed := bindui.Draft("dismiss-"+o.Title, func() bool { return false })
	if *dismissed {
		*open = false
		*dismissed = false
		bindui.Refresh()
		return false
	}
	if !*open {
		return false
	}
	t, p := c.Theme(), Colors()
	width := o.Width
	if width == 0 {
		width = 420
	}
	// Text scaling needs more reading width as well as taller glyphs. The
	// viewport cap still leaves a visible backdrop at every window size.
	width *= max(float32(1), t.FontSize/14)
	stay := ui.NewSignal(*open)
	ui.Watch(stay.Get, func(next, prev bool) {
		if !next {
			if !o.Busy {
				*dismissed = true
			}
			bindui.Refresh()
		}
	})

	ui.DialogBase(stay, func(backdrop, panel ui.Element) {

		backdrop.Style(s.Background(s.RGBA(0, 0, 0, backdropAlpha(t))))
		// A long form scrolls between the title and the buttons, which
		// stay in view, as the panel never outgrows the window.

		panel.Style(s.Width(width)).Style(s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(88))).Style(s.Padding(32)).Style(s.Gap(20)).Style(s.Radius(DialogRadius), s.Background(p.Panel)).
			Style(s.BorderWidth(1), s.BorderColor(p.Hairline)).Style(s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: s.RGBA(0, 0, 0, 2*shadowAlpha(t))})).
			Role(ui.RoleDialog).Label(o.Title).Children(func() {

			Title(o.Title).Style(s.FontSize(t.Rem(headingSize)+2), s.NoShrink(true))
			if o.Header != nil {
				ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(12)).Children(o.Header)
			}
			ui.ScrollView().Style(s.Width(s.Fill), s.Shrink(1), s.MinHeight(0), s.Gap(12)).Children(func() {
				if o.Message != "" {
					ui.Text(o.Message).Style(s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted)).Selectable()
				}
				if o.Body != nil {
					o.Body()
				}
				InlineError(o.Error)
			})
			if o.Note != "" {
				ui.Text(o.Note).Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(HelpSize()), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleStatus)
			}
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8), s.Justify(s.End), s.Align(s.Center), s.Wrap(true), s.Margin(4, 0, 0, 0)).Children(func() {
				if o.Actions != nil {
					o.Actions()
				}

				if o.Cancel != "" {
					Button(o.Cancel, nil, false).Disabled(o.Busy).AutoFocus().OnClick(bindui.Action(func() {
						*dismissed = true
					}))
				}
				if o.Confirm == "" {
					return
				}
				var b ui.Element
				if o.Danger {
					b = DangerButton(o.Confirm, nil, o.Busy)
				} else {
					b = PrimaryButton(o.Confirm, nil, o.Busy)
				}
				b.Disabled(o.ConfirmDisabled || o.Busy)

				b.OnClick(bindui.Action(func() {
					*confirmed = true
				}))
			})
		})
	})
	yes := *confirmed
	*confirmed = false
	if yes {
		bindui.Refresh()
	}
	return yes
}

func backdropAlpha(t *ui.Theme) float32 {
	if t.Dark {
		return 0.5
	}
	return 0.28
}
