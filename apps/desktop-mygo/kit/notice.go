package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
	"winone/modules/nativeui/bindui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit/icons"
)

// Tone is what a notice reports.
type Tone int

const (
	// Info is neutral information about the current state.
	Info Tone = iota
	// Failure is an error: what failed, why, and what to do next.
	Failure
	// Caution warns of a consequence before the user acts.
	Caution
)

// Notice is a message in the flow of a page, above what it concerns.
// Actions follow the message on their own line, so long translations
// never overlap them. The message can be selected and copied.
type noticeDismissal struct{ until time.Time }

type noticeContent struct {
	kind           string
	tone           Tone
	title, message string
}

// Dismissal is temporary, scoped to this window. Keeping a warning hidden is
// never evidence that its cause has been resolved. Content identity keeps a
// disappearing sibling from immediately reopening another row's warning.
func noticeState(content noticeContent) *noticeDismissal {

	states := bindui.Field("notice-dismissals", func() map[noticeContent]*noticeDismissal { return map[noticeContent]*noticeDismissal{} })
	state := (*states)[content]
	if state == nil {
		state = &noticeDismissal{}
		(*states)[content] = state
	}
	return state
}

func (state *noticeDismissal) hidden() bool {
	c := ui.Current()
	if delay := state.until.Sub(c.Now()); delay > 0 {

		bindui.After(delay)
		return true
	}
	return false
}

// ReopenNotices reveals current problems when the user retries or navigates.
// It changes presentation only; owners still decide whether a problem exists.
func ReopenNotices() {

	states := bindui.Field("notice-dismissals", func() map[noticeContent]*noticeDismissal { return map[noticeContent]*noticeDismissal{} })
	for _, state := range *states {
		state.until = time.Time{}
	}
}
func closeNotice(state *noticeDismissal) {
	c := ui.Current()

	IconButton(icons.X, i18n.T("notices.dismiss")).Style(s.Width(24), s.Height(24), s.Radius(ItemRadius)).OnClick(bindui.Action(func() {
		state.until = c.Now().Add(5 * time.Second)

		bindui.After(5 * time.Second)
	}))
}

func Notice(tone Tone, title, message string, actions func()) ui.Element {

	n := ui.Row()
	state := noticeState(noticeContent{kind: "notice", tone: tone, title: title, message: message})
	if state.hidden() {
		return n.Hidden(true)
	}
	p := Colors()
	background, border, icon, iconColor := p.InfoSoft, p.Hairline, icons.Info, s.Palette.TextMuted
	switch tone {
	case Failure:
		background, border, icon, iconColor = p.DangerSoft, p.DangerLine, icons.CircleAlert, s.Palette.Danger
	case Caution:
		background, border, icon, iconColor = p.WarningSoft, s.Palette.Warning.Alpha(0.35), icons.TriangleAlert, s.Palette.Warning
	}

	n.Style(s.Width(s.Fill)).Style(s.Padding(16, 20)).Style(s.Gap(12)).Style(s.Align(s.Start), s.Background(background)).
		Style(s.BorderWidth(1), s.BorderColor(border)).Style(s.Radius(PanelRadius))
	n.Role(ui.RoleStatus)
	if tone == Failure {
		n.Role(ui.RoleAlert)
	}
	return n.Children(func() {
		// The box is one line of the message tall, so the icon centers on it.
		ui.Row().Style(s.Height(20), s.NoShrink(true), s.Align(s.Center)).Children(func() { ui.Icon(icon).Style(s.FontSize(16), s.TextColor(iconColor)) })
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Selectable().Children(func() {
			if title != "" {
				Strong(title)
			}
			if message != "" {
				ui.Text(message).Style(s.FontSize(HelpSize()), s.LineHeight(1.5))
			}

			if actions != nil {
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Margin(8, 0, 0, 0)).Unselectable().Children(actions)
			}
		})
		closeNotice(state)
	})
}

// InlineError reports a failure next to the control or action it
// concerns; empty message shows nothing.
func InlineError(message string) ui.Element {
	if message == "" {
		return ui.Element{}
	}
	n := ui.Row()
	state := noticeState(noticeContent{kind: "error", message: message})
	if state.hidden() {
		return n.Hidden(true)
	}

	return n.Style(s.Gap(8), s.Align(s.Start)).Role(ui.RoleAlert).Children(func() {
		ui.Row().Style(s.Height(20), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			ui.Icon(icons.CircleAlert).Style(s.FontSize(HelpSize()), s.TextColor(s.Palette.Danger))
		})
		ui.Text(message).Style(s.FontSize(HelpSize()), s.LineHeight(1.45), s.TextColor(s.Palette.Danger), s.Shrink(1), s.MinWidth(0)).Selectable()
		closeNotice(state)
	})
}

// Status is a short state in the flow, as "已保存" beside an action.
func Status(message string) ui.Element {
	if message == "" {
		return ui.Element{}
	}
	n := ui.Row()
	state := noticeState(noticeContent{kind: "status", message: message})
	if state.hidden() {
		return n.Hidden(true)
	}

	return n.Style(s.Gap(8)).Style(s.MinWidth(0), s.Align(s.Center)).Role(ui.RoleStatus).Children(func() {
		Help(message).Style(s.Shrink(1), s.MinWidth(0))
		closeNotice(state)
	})
}

// Empty is the state of a view with nothing to show yet: an icon, what
// is missing, how to add it, and the action that does.
func Empty(icon *ui.SVG, title, hint string, action func()) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Padding(48, 32), s.Gap(8), s.Align(s.Center)).Children(func() {

		if icon != nil {
			ui.Icon(icon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted), s.Margin(0, 0, 4, 0))
		}
		Strong(title).Style(s.TextAlign(s.Center))
		if hint != "" {
			Help(hint).Style(s.TextAlign(s.Center), s.MaxWidth(420))
		}

		if action != nil {
			ui.Row().Style(s.Gap(8), s.Margin(8, 0, 0, 0)).Children(action)
		}
	})
}

// Skeleton stands in for rows while their content loads.
func Skeleton(rows int) ui.Element {
	p := Colors()
	return ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Role(ui.RoleStatus).Label("Loading").Children(func() {
		for i := range rows {
			width := []float32{100, 72, 86, 64}[i%4]

			ui.Box().Key(i).Style(s.Height(14), s.Width(s.Percent(width)), s.Radius(MicroRadius), s.Background(p.Skeleton))
		}
	})
}

// Badge is a short state in a pill: neutral, or colored by its meaning.
func Badge(text string, tone Tone) ui.Element {

	p := Colors()
	background, color := s.Palette.Surface, s.Palette.TextMuted
	switch tone {
	case Failure:
		background, color = p.DangerSoft, s.Palette.Danger
	case Caution:
		background, color = p.WarningSoft, s.Palette.Warning
	}
	return ui.Text(text).Style(s.FontSize(CaptionSize()), s.Padding(4, 12), s.Radius(PillRadius), s.Background(background), s.TextColor(color), s.SingleLine(true))
}

// SuccessBadge is a Badge for something that is on or went well.
func SuccessBadge(text string) ui.Element {

	p := Colors()

	return ui.Text(text).Style(s.FontSize(CaptionSize()), s.Padding(4, 12), s.Radius(PillRadius), s.Background(p.SuccessSoft), s.TextColor(s.Palette.Success), s.SingleLine(true))
}
