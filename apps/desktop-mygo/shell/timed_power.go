package shell

import (
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/hint"
)

// The task stays at the bottom of every page. The narrow rail keeps all time
// digits readable by placing hours above minutes/seconds, not shrinking text.
// The countdown and progress stay outside the button: a button is a leaf to
// assistive technology, which reads nothing inside it.
func (s *Shell) timedPower(compact bool) {
	c := ui.Current()
	power := s.env.Power
	power.Frame()
	state := power.Status
	if state == nil || !state.Active || state.Task == nil {
		return
	}
	theme := c.Theme()
	label := i18n.T("timedPower." + state.Task.Action)
	if state.Task.DryRun {
		label = i18n.T("timedPower.dryRunTag")
	}

	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Margin(8, 0), style.Background(kit.Colors().Hairline))
	panel := ui.Column().Style(style.Width(style.Fill), style.Padding(8, 4), style.Radius(theme.Radius), style.Gap(8), style.Align(style.Center))

	panel.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
	open := false
	panel.Children(func() {
		button := ui.ButtonBase().Style(style.Width(style.Fill), style.Align(style.Center)).Label(i18n.T("timedPower.openTask"))
		if compact {
			hint.AttachSide(button, label)
		}
		button.Children(func() {
			if !compact {
				ui.Text(label).Style(style.SingleLine(true))
			} else {
				ui.Icon(icons.Timer).Style(style.FontSize(18))
			}
		})
		button.OnClick(bindui.Action(func() {
			open = true
		}))

		if power.Err != "" {
			ui.Text(i18n.T("timedPower.unavailable")).Style(style.TextColor(style.Palette.TextMuted))
		} else if state.State == "executing" {
			ui.Text(i18n.T("timedPower.executing")).Style(style.TextColor(style.Palette.TextMuted))
		} else {
			value := core.PowerRemaining(state.Deadline, time.Now())
			if compact {
				parts := strings.SplitN(value, ":", 2)
				value = parts[0] + "\n" + parts[1]
			}
			ui.Text(value).Style(style.Font(kit.MonoFont), style.TextAlign(style.Center)).Role(ui.RoleTimer).Label(i18n.T("timedPower.remaining"))
			// Countdowns have an exact duration; calendar tasks show their remaining
			// time without inventing a starting time for a percentage.
			if state.Task.Mode == "countdown" && state.Task.DelaySeconds > 0 {
				value := 1 - max(0, time.Until(state.Deadline).Seconds())/float64(state.Task.DelaySeconds)
				ui.ProgressBar(min(1, max(0, value))).Style(style.Width(style.Fill)).Label(i18n.T("timedPower.progress"))
			}
		}
	})

	panel.OnClick(bindui.Action(func() {
		open = true
	}))
	if open {
		s.env.Open("convenience", core.Intent{Tab: "timed-power"})
	}
}
