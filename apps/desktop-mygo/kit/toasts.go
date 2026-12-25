package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/hint"
)

// Toasts keeps MyGo's existing timing, hover/focus pause, action and Escape
// lifecycle, adding only the explicit native close control required by WinOne.
func Toasts(topInset float32) {
	ui.ToastViewportBase(func(viewport ui.Element) {
		// The viewport remains present even with no toasts. Its empty space
		// must never intercept caption or content clicks.
		const gap = 16
		viewport.PassThrough(true).Style(s.Padding(topInset+gap, gap, gap), s.Align(s.End), s.Gap(8))
	}, func(parts ui.ToastParts) {

		toast := parts.Toast

		parts.Root.Style(s.Direction(s.Horizontal)).Style(s.Align(s.Center), s.Gap(12), s.Padding(12, 16), s.MaxWidth(s.Percent(92)), s.Radius(PanelRadius), s.BorderWidth(1), s.BorderColor(Colors().Hairline), s.Background(Colors().Panel))
		parts.Root.Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				if toast.Title != "" {
					ui.Text(toast.Title).Style(s.MinWidth(0))
				}
				if toast.Description != "" {
					Help(toast.Description).Style(s.MinWidth(0))
				}
			})
			if toast.Action != "" {

				parts.ActionButton().Style(s.Padding(4, 8)).Label(toast.Action).Children(func() { ui.Text(toast.Action) })
			}

			hint.Attach(parts.CloseButton().Style(s.Width(24), s.Height(24)).Label(i18n.T("notices.closeToast")), i18n.T("notices.closeToast")).Children(func() { ui.Icon(icons.X).Style(s.FontSize(14)) })
		})
	})
}
