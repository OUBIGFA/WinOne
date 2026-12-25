package resultui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"winone/internal/learning"
	"winone/modules/nativeui/bindui"
)

// Management remains available after ignored terms disappear from new results.
func (p *Panel) studyStatesView(t *ui.Theme, s *study) {

	bindui.Input(&s.StateQuery).Style(style.Width(style.Fill)).Label(p.T("搜索词条", "Search terms")).OnChange(bindui.Action(func() {
		s.StatePage = 0
	}))
	var terms []string
	for term := range s.States {
		if strings.Contains(term, learning.TermKey(s.StateQuery)) {
			terms = append(terms, term)
		}
	}
	slices.Sort(terms)
	pages := max(1, (len(terms)+19)/20)
	s.StatePage = min(s.StatePage, pages-1)

	for _, term := range terms[min(s.StatePage*20, len(terms)):min((s.StatePage+1)*20, len(terms))] {
		ui.Row().Key(term).Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(term).Style(style.Grow(1), style.MinWidth(0))
			state := p.T("重点", "Focus")
			if s.States[term] == learning.Ignored {
				state = p.T("已忽略", "Ignored")
			}

			ui.Text(state).Style(style.TextColor(t.TextMuted), style.FontSize(em(t, sizeMeta)))

			iconButton("retry", p.T("恢复普通学习", "Restore normal learning"), s.StateWorking).OnClick(bindui.Action(func() {
				if p.Actions.StudyState != nil {
					p.Actions.StudyState(s, term, "")
				}
			}))
		})
	}
	if len(terms) == 0 {

		ui.Text(p.T("没有匹配的词条", "No matching terms")).Style(style.TextColor(t.TextMuted))
	}
	if pages > 1 {
		ui.Row().Style(style.Gap(8)).Children(func() {

			studyTextAction(p.T("上一页", "Previous"), "", s.StatePage == 0).OnClick(bindui.Action(func() {
				s.StatePage--
			}))
			ui.Textf("%d / %d", s.StatePage+1, pages)
			studyTextAction(p.T("下一页", "Next"), "", s.StatePage+1 >= pages).OnClick(bindui.Action(func() {
				s.StatePage++
			}))
		})
	}
}
