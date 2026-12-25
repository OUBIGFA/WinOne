package resultui

import (
	"fmt"
	"strings"
	"unicode/utf8"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/internal/learning"
	"winone/internal/learning/dictionary"
)

func (p *Panel) studyView(t *ui.Theme, s *study) {
	ui.Column().Key("learning").Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		// Source and its speech action share one quiet strip. The visual preview
		// is collapsed; speech always receives the complete original selection.
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
				preview := strings.Join(strings.Fields(s.Text), " ")
				if s.SourceOpen {
					preview = p.T("原文", "Source")
				}

				ui.Text(preview).Style(style.Grow(1), style.MinWidth(0), style.FontSize(em(t, sizeLabel)), style.TextColor(t.TextMuted), style.MaxLines(1), style.Ellipsis("…"))
				label := p.T("展开原文", "Expand source")
				angle := float32(0)
				if s.SourceOpen {
					label = p.T("收起原文", "Collapse source")
					angle = 180
				}

				rotatedIconButton("chevron", label, angle).OnClick(bindui.Action(func() {
					s.SourceOpen = !s.SourceOpen
				}))

				iconButton("speak", p.T("朗读原文", "Read source"), strings.TrimSpace(s.Text) == "").OnClick(bindui.Action(func() {
					if p.Actions.StudySpeak != nil {
						p.Actions.StudySpeak(s, s.Text, s.Options.Accent)
					}
				}))
			})

			if s.SourceOpen {
				p.selectable(ui.Column().Style(style.Width(style.Fill)), func() {
					ui.Text(s.Text).Style(style.Width(style.Fill), style.FontSize(em(t, sizeBody)), style.LineHeight(1.6))
				})
			}
			p.speechFeedback(t, "learning-"+s.Text+"-"+s.Options.Accent)
		})
		ui.Box().Style(style.Height(0))

		if s.Loading {
			ui.Spinner().Style(style.Width(16), style.Height(16)).Label(p.T("查询离线词典", "Looking up local dictionary"))
		}
		// Only one compact page is laid out at a time; every row remains available
		// to navigation, including rows added by the AI vocabulary table.
		compact := s.Kind == learning.Passage || s.Kind == learning.Sentence
		start, end := 0, len(s.Rows)

		if compact && len(s.Rows) > 12 {
			pages := (len(s.Rows) + 11) / 12
			if s.Page >= pages {
				s.Page = pages - 1
			}
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {

				ui.Button(p.T("上一页", "Previous")).Disabled(s.Page == 0).OnClick(bindui.Action(func() {
					s.Page--
				}))
				ui.Textf(p.T("第 %d/%d 页 · 共 %d 词条", "Page %d/%d · %d entries"), s.Page+1, pages, len(s.Rows))
				ui.Button(p.T("下一页", "Next")).Disabled(s.Page+1 >= pages).OnClick(bindui.Action(func() {
					s.Page++
				}))
			})
			start = s.Page * 12
			end = min(start+12, len(s.Rows))
		}

		for index := start; index < end; index++ {
			row := &s.Rows[index]
			detail := s.Expanded == index
			ui.Column().Key(fmt.Sprintf("word-%d", index)).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
					ui.Text(row.Note.Word).Style(style.FontSize(em(t, 22)), style.FontWeight(600), style.Grow(1), style.MinWidth(0))
					if s.States.State(row.Note.Word) == learning.Focused {

						ui.Text(p.T("重点", "Focus")).Style(style.FontSize(em(t, sizeMeta)), style.TextColor(t.TextMuted))
					}
				})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
					if row.Note.Phonetic != "" {

						ui.Text("/" + strings.Trim(row.Note.Phonetic, "/") + "/").Style(style.TextColor(t.TextMuted))
					}
					for _, accent := range []string{"uk", "us"} {
						label := p.T("英音", "UK")
						if accent == "us" {
							label = p.T("美音", "US")
						}

						studyTextAction(label, p.T("获取发音：有道，失败时使用微软语音", "Get pronunciation from Youdao, with Microsoft speech fallback"), false).OnClick(bindui.Action(func() {
							if p.Actions.StudySpeak != nil {
								p.Actions.StudySpeak(s, row.Note.Word, accent)
							}
						}))
					}
				})
				if row.Note.Meaning != "" {
					meaning := row.Note.Meaning
					if !detail {
						meaning = strings.SplitN(meaning, "\n", 2)[0]
						if utf8.RuneCountInString(meaning) > 100 {
							meaning = string([]rune(meaning)[:100]) + "…"
						}
					}
					p.selectable(ui.Column().Style(style.Width(style.Fill)), func() {
						ui.Text(meaning).Style(style.Width(style.Fill), style.FontSize(em(t, sizeBody)), style.LineHeight(1.6))
					})
				}
				if detail {
					source := p.T("ECDICT 离线词典", "ECDICT · Offline")
					if row.Entry.Word == "" {
						source = p.T("AI 讲解", "AI explanation")
					}

					ui.Text(source).Style(style.FontSize(em(t, sizeMeta)), style.TextColor(t.TextMuted))
					if row.Entry.Definition != "" {

						ui.Text(row.Entry.Definition).Style(style.Width(style.Fill), style.TextColor(t.TextMuted), style.LineHeight(1.5))
					}
					if len(row.Entry.Tags) > 0 || row.Entry.Oxford || row.Entry.Collins > 0 {
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
							labels := append([]string(nil), row.Entry.Tags...)
							if p.Language == "en-US" {
								for i, label := range labels {
									if english := map[string]string{"中考": "Middle school", "高考": "High school", "四级": "CET-4", "六级": "CET-6", "考研": "Postgraduate", "托福": "TOEFL", "雅思": "IELTS", "GRE": "GRE"}[label]; english != "" {
										labels[i] = english
									}
								}
							}
							if row.Entry.Oxford {
								labels = append(labels, p.T("牛津核心词", "Oxford core"))
							}
							if row.Entry.Collins > 0 {
								labels = append(labels, fmt.Sprintf(p.T("柯林斯 %d 星", "Collins %d stars"), row.Entry.Collins))
							}
							for _, label := range labels {

								ui.Text(label).Style(style.FontSize(em(t, sizeMeta)), style.Padding(4, 8), style.Radius(radiusXS), style.Background(t.SurfaceHover))
							}
						})
					}
					if row.Entry.Word != "" {

						ui.Text("BNC "+dictionary.RankLabel(row.Entry.BNC)+" · COCA "+dictionary.RankLabel(row.Entry.COCA)).Style(style.FontSize(em(t, sizeMeta)), style.TextColor(t.TextMuted))
					}
					if len(row.Entry.Lemmas) > 0 {
						ui.Text(p.T("原型：", "Lemma: ") + strings.Join(row.Entry.Lemmas, ", ")).Style(style.Width(style.Fill))
					}
					forms := []struct{ key, zh, en string }{{"p", "过去式", "Past"}, {"d", "过去分词", "Past participle"}, {"i", "现在分词", "Present participle"}, {"3", "第三人称单数", "Third person"}, {"s", "复数", "Plural"}, {"r", "比较级", "Comparative"}, {"t", "最高级", "Superlative"}}
					var parts []string
					for _, form := range forms {
						if value := row.Entry.Forms[form.key]; value != "" {
							parts = append(parts, p.T(form.zh, form.en)+": "+value)
						}
					}
					if len(parts) > 0 {

						ui.Text(strings.Join(parts, " · ")).Style(style.Width(style.Fill), style.TextColor(t.TextMuted), style.LineHeight(1.5))
					}
				}
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12)).Children(func() {
					{
						label := p.T("展开详情", "Show details")
						if detail {
							label = p.T("收起详情", "Hide details")
						}

						studyTextAction(label, label, false).OnClick(bindui.Action(func() {
							if detail {
								s.Expanded = -1
							} else {
								s.Expanded = index
							}
						}))
					}
					focusLabel := p.T("加强学习", "Focus")
					focusState := learning.Focused
					if s.States.State(row.Note.Word) == learning.Focused {
						focusLabel = p.T("取消加强", "Unfocus")
						focusState = ""
					}

					studyTextAction(focusLabel, p.T("以后在原文中出现时优先学习", "Prioritize this term in future reading"), s.StateWorking).OnClick(bindui.Action(func() {
						if p.Actions.StudyState != nil {
							p.Actions.StudyState(s, row.Note.Word, focusState)
						}
					}))
					ignoreLabel := p.T("忽略", "Ignore")
					ignoreState := learning.Ignored
					if s.States.State(row.Note.Word) == learning.Ignored {
						ignoreLabel = p.T("恢复学习", "Restore")
						ignoreState = ""
					}

					studyTextAction(ignoreLabel, p.T("以后不在句子词条中展示，可随时恢复", "Hide from future sentence vocabulary; you can restore it"), s.StateWorking).OnClick(bindui.Action(func() {
						if p.Actions.StudyState != nil {
							p.Actions.StudyState(s, row.Note.Word, ignoreState)
						}
					}))
				})
				p.speechFeedback(t, "learning-"+row.Note.Word+"-uk")
				p.speechFeedback(t, "learning-"+row.Note.Word+"-us")
				if index < len(s.Rows)-1 {
					ui.Divider().Style(style.Margin(8, 0))
				}
			})
		}

		for _, entry := range s.Online {
			ui.Column().Key("online-"+entry.Word).Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				ui.Text(p.T("英英补充 · ", "English dictionary · ") + entry.Word).Style(style.FontWeight(600))
				for _, meaning := range entry.Meanings {
					for _, definition := range meaning.Definitions {
						ui.Text(meaning.PartOfSpeech + " · " + definition.Definition).Style(style.Width(style.Fill))
						if definition.Example != "" {

							ui.Text(definition.Example).Style(style.Width(style.Fill), style.TextColor(t.TextMuted))
						}
					}
				}
				// Attribution is returned by the dictionary service; retain it with data.

				ui.Text(entry.License.Name+" "+entry.License.URL).Style(style.Width(style.Fill), style.FontSize(em(t, sizeMeta)), style.TextColor(t.TextMuted))
			})
		}

		ui.Collapsible(p.T("管理学习词条", "Manage learning terms"), bindui.Value(&s.StatesOpen), func() { p.studyStatesView(t, s) })
		feedback := strings.TrimSpace(strings.Join([]string{s.Error, s.Notice}, "\n"))
		s.visibility.observe(feedback)
		s.visibility.update()

		if feedback != "" && !s.visibility.dismissed {
			ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {

				ui.Text(feedback).Style(style.Grow(1), style.MinWidth(0), style.LineHeight(1.5), style.TextColor(t.TextMuted))
			})
		}
		ui.Box().Style(style.Height(0))
	})
}

// Secondary commands stay readable and keyboard accessible, but have no
// permanent filled face competing with vocabulary and definitions.
func studyTextAction(label, hint string, disabled bool) ui.Element {
	c := ui.Current()
	t := c.Theme()
	b := ui.ButtonBase().Label(label).Description(hint).Style(style.Padding(4, 0), style.MinHeight(28), style.TextColor(style.Palette.TextMuted), style.Cursor(style.CursorPointer), style.Radius(radiusXS)).Disabled(disabled)

	b.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() { ui.Text(label).Style(style.FontSize(em(t, sizeMeta))) })
	return b
}
