package aiservices

import (
	"github.com/egoist/mygo/style"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
)

// The upstream setting is shared by ChatGPT account signing, including model
// lists and quota reads. It is not a provider header preset that signing replaces.
func (e *editor) codexClientView(locked bool) {
	kit.Group(nil, i18n.T("aiSync.codexClient"), i18n.T("aiSync.codexClientHint"), func() {
		kit.Stack("", "", func() {
			_, trigger := kit.Select(&e.p.draft.Value.settings().CodexClient,
				options("", "Codex CLI", "desktop", i18n.T("aiSync.codexDesktop")))
			trigger.Style(style.Width(style.Fill)).Label(i18n.T("aiSync.codexClient")).Disabled(locked)
		})
		s := e.p.draft.Value.settings()
		kit.Stack("", i18n.T("aiUpdate.resetDaysHint"), func() {
			nativeInt(i18n.T("aiUpdate.resetLeast"), &s.CodexResetDaysLeast, 0, 365, locked)
			nativeInt(i18n.T("aiUpdate.resetMost"), &s.CodexResetDaysMost, 0, 365, locked)
		})
	})
}
