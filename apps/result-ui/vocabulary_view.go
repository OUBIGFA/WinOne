package resultui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/internal/learning"
	"winone/modules/nativeui/bindui"
)

const (
	savedTab = iota
	reviewTab
	historyTab
)

func wordAction(label string, fn func()) ui.Element {
	return studyTextAction(label, "", false).Style(s.Padding(4, 8)).OnClick(bindui.Action(fn))
}

func wordRow(content func()) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Align(s.Center)).Children(content)
}

func (v *vocabularyView) view(t *ui.Theme) {
	p := v.controller.Panel
	b := &v.book.data
	ui.Shortcut(0, ui.KeyEscape, bindui.Action(v.back))
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(8, 12, 12, 12), s.Gap(8)).Children(func() {
		if v.failure != "" {
			ui.Text(v.failure).Style(s.TextColor(t.Danger), s.MaxLines(3))
			if v.book.path == "" {
				wordAction(p.T("重试", "Retry"), func() { v.load() })
				return
			}
		}
		if v.detail != nil {
			e := v.detail
			ui.ScrollView().Key("word-detail").Style(s.Grow(1), s.Gap(12), s.Padding(8)).Children(func() {
				wordRow(func() {
					ui.Text(e.Word).Style(s.FontSize(em(t, 20)), s.Grow(1), s.MinWidth(0))
					p.saveWordButton(e)
					p.speechButton("vocabulary", e.Word, p.T("朗读生词", "Read word aloud"), false, false)
					iconButton("copy", p.T("复制生词", "Copy word"), false).OnClick(bindui.Action(func() { p.Actions.Copy(e.Word) }))
				})
				if e.Phonetic != "" {
					ui.Text(e.Phonetic).Style(s.TextColor(t.TextMuted))
				}
				p.speechFeedback(t, "vocabulary")
				p.markdownView("word-meaning", e.Meaning, markdownResult, false)
			})
			return
		}
		wordRow(func() {
			for i, label := range []string{fmt.Sprintf("%s %d", p.T("收藏", "Saved"), len(b.Saved)), p.T("复习", "Review"), fmt.Sprintf("%s %d", p.T("历史", "History"), len(b.History))} {
				btn := wordAction(label, func() {
					v.stop()
					v.tab = i
					v.page = 0
					if i == reviewTab && v.round.Total == 0 {
						v.start(false)
					}
				})
				if v.tab == i {
					btn.Style(s.Background(s.Palette.SurfaceHover), s.TextColor(t.Text))
				}
			}
		})
		if v.tab == reviewTab {
			v.review(t)
			return
		}
		history := v.tab == historyTab
		query := &v.queries[v.tab]
		search := p.T("搜索生词或释义", "Search words or meanings")
		if history {
			search = p.T("搜索翻译历史", "Search translations")
		}
		bindui.Input(query).Placeholder(search).Style(s.Width(s.Fill)).Label(search).OnChange(bindui.Action(func() { v.page = 0 }))
		entries := b.Saved
		if history {
			entries = b.History
			if v.undoHistory != nil {
				wordAction(p.T("撤销清空", "Undo clear"), func() {
					if v.change(func(next *learning.Vocabulary) {
						recent := next.History
						next.History = v.undoHistory
						for i := len(recent) - 1; i >= 0; i-- {
							next.Record(recent[i])
						}
					}) {
						v.undoHistory = nil
					}
				})
			} else if len(entries) > 0 {
				wordAction(p.T("清空历史", "Clear history"), func() {
					old := b.History
					if v.change(func(next *learning.Vocabulary) { next.History = nil }) {
						v.undoHistory = old
					}
				})
			}
		} else if len(entries) > 0 {
			wordRow(func() {
				ui.Text(p.T("导出", "Export")).Style(s.FontSize(em(t, sizeMeta)), s.TextColor(t.TextMuted))
				for _, format := range []struct{ title, ext string }{{"Anki", "tsv"}, {"CSV", "csv"}, {"Markdown", "md"}} {
					wordAction(format.title, func() { v.export(format.ext) }).Disabled(v.exporting)
				}
			})
		}
		filter := strings.ToLower(strings.TrimSpace(*query))
		var matches []learning.VocabularyEntry
		for _, e := range entries {
			if filter == "" || strings.Contains(strings.ToLower(e.Word), filter) || strings.Contains(strings.ToLower(e.Meaning), filter) {
				matches = append(matches, e)
			}
		}
		const perPage = 20
		pages := max(1, (len(matches)+perPage-1)/perPage)
		v.page = min(v.page, pages-1)
		ui.ScrollView().Key(fmt.Sprintf("words-%d-%d", v.tab, v.page)).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(4), s.Gap(12)).Children(func() {
			if len(matches) == 0 {
				label := p.T("没有匹配的记录", "No matches")
				if len(entries) == 0 {
					label = p.T("点译文旁的加号，收藏要复习的词", "Use the plus beside a translation to save words for review")
					if history {
						label = p.T("暂无翻译历史", "No translations yet")
					}
				}
				ui.Text(label).Style(s.TextColor(t.TextMuted))
			}
			for _, e := range matches[v.page*perPage : min(len(matches), (v.page+1)*perPage)] {
				ui.Column().Key(e.Word).Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					wordRow(func() {
						ui.ButtonBase().Label(e.Word).Style(s.Grow(1), s.MinWidth(0), s.Padding(4, 8), s.Radius(radiusSM), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(bindui.Action(func() { v.detail = &e })).Children(func() {
							ui.Text(e.Word).Style(s.FontSize(em(t, sizeBody)), s.FontWeight(600), s.MaxLines(2), s.Ellipsis("…"))
						})
						if !history {
							wordAction(fmt.Sprintf(p.T("复习 %d 次  +1", "Reviews %d  +1"), e.Reviews), func() {
								v.change(func(next *learning.Vocabulary) { next.Remember(e.Word) })
							})
						}
						p.saveWordButton(&e)
					})
					ui.Text(e.Meaning).Style(s.Padding(0, 8), s.TextColor(t.TextMuted), s.MaxLines(2), s.Ellipsis("…"))
				})
			}
		})
		if pages > 1 {
			wordRow(func() {
				wordAction(p.T("上一页", "Previous"), func() { v.page-- }).Disabled(v.page == 0)
				ui.Text(fmt.Sprintf("%d / %d", v.page+1, pages))
				wordAction(p.T("下一页", "Next"), func() { v.page++ }).Disabled(v.page+1 == pages)
			})
		}
	})
}

func (v *vocabularyView) review(t *ui.Theme) {
	p := v.controller.Panel
	r := &v.round
	b := &v.book.data
	ui.ScrollView().Key("review").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(4), s.Gap(12)).Children(func() {
		wordRow(func() {
			scope := p.T("全部生词", "All words")
			if v.unmastered {
				scope = p.T("未掌握（少于 3 次）", "Under 3 reviews")
			}
			wordAction(scope, func() { v.unmastered = !v.unmastered; v.start(false) })
			order := p.T("薄弱优先", "Weakest first")
			if v.shuffle {
				order = p.T("随机顺序", "Random order")
			}
			wordAction(order, func() { v.shuffle = !v.shuffle; v.start(false) })
			side := p.T("看词想义", "Word first")
			if v.reverse {
				side = p.T("看义想词", "Meaning first")
			}
			wordAction(side, func() { v.reverse = !v.reverse })
		})
		wordRow(func() {
			label := p.T("揭晓时用微软在线朗读", "Read words via Microsoft on reveal")
			enabled := ui.NewSignal(b.AutoSpeak)
			ui.Switch(enabled, label).Style(s.Width(s.Fill), s.FontSize(em(t, sizeMeta))).OnChange(bindui.Action(func() {
				v.change(func(next *learning.Vocabulary) { next.AutoSpeak = enabled.Peek() })
			}))
		})
		if r.Total == 0 {
			if v.unmastered && len(b.Saved) > 0 {
				ui.Text(p.T("每个词都已复习至少 3 次", "Every word has at least 3 reviews"))
				wordAction(p.T("复习全部生词", "Review all words"), func() { v.unmastered = false; v.start(false) })
			} else {
				ui.Text(p.T("先收藏要复习的词", "Save words to start a review"))
			}
			return
		}
		if len(r.Cards) == 0 {
			ui.Text(fmt.Sprintf(p.T("已完成 %d 个词，重来 %d 次，不熟 %d 个", "Completed %d words · %d retries · %d weak words"), r.Total, r.Again, len(r.Weak)))
			wordRow(func() {
				if len(r.Weak) > 0 {
					wordAction(p.T("重刷不熟词", "Review weak words"), func() { v.start(true) })
				}
				wordAction(p.T("再来一轮", "Another round"), func() { v.start(false) })
			})
			return
		}
		ui.ProgressBar(float32(r.Total-len(r.Cards)) / float32(r.Total)).Style(s.Width(s.Fill))
		e := r.Cards[0]
		skip := func() { v.stop(); r.Skip() }
		ui.Shortcut(0, ui.KeyR, bindui.Action(v.speak))
		if len(r.Cards) > 1 {
			ui.Shortcut(0, ui.KeyS, bindui.Action(skip))
		}
		wordRow(func() {
			ui.Text(fmt.Sprintf(p.T("%d / %d · 剩余 %d · 已复习 %d 次", "%d / %d · %d left · %d reviews"), r.Total-len(r.Cards)+1, r.Total, len(r.Cards), e.Reviews)).Style(s.FontSize(em(t, sizeMeta)), s.TextColor(t.TextMuted))
			p.speechButton("vocabulary", e.Word, p.T("朗读生词 (R)", "Read word (R)"), false, false)
			iconButton("document", p.T("查看词条", "Open entry"), false).OnClick(bindui.Action(func() { v.detail = &e }))
			if len(r.Cards) > 1 {
				wordAction(p.T("跳过 (S)", "Skip (S)"), skip)
			}
			wordAction(p.T("重来", "Restart"), func() { v.start(false) })
		})
		p.speechFeedback(t, "vocabulary")
		front, back := strings.TrimSpace(e.Word+"  "+e.Phonetic), e.Meaning
		if v.reverse {
			front, back = back, front
		}
		card := ui.Column().Focusable().AutoFocus(ui.FocusOptions{PreventScroll: true}).Style(s.Width(s.Fill), s.Padding(12), s.Gap(12), s.Radius(radiusLG), s.Background(toneFor(t, ui.Current().Preferences().HighContrast).region))
		if !r.Revealed {
			card.Style(s.Cursor(s.CursorPointer)).OnClick(bindui.Action(v.reveal))
		}
		card.OnKey(func(k ui.KeyEvent) bool {
			if k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeySpace:
				if r.Revealed {
					v.speak()
				} else {
					v.reveal()
				}
			case ui.KeyEnter:
				if !r.Revealed {
					return false
				}
				v.grade(true)
			default:
				return false
			}
			bindui.Refresh()
			return true
		})
		card.Children(func() {
			ui.Text(front).Style(s.Width(s.Fill), s.TextAlign(s.Center), s.FontWeight(600), s.FontSize(em(t, 18)))
			if r.Revealed {
				ui.Text(back).Style(s.Width(s.Fill), s.LineHeight(1.5))
			}
		})
		if !r.Revealed {
			ui.Shortcut(0, ui.KeySpace, bindui.Action(v.reveal))
			wordAction(p.T("显示答案 (Space)", "Show answer (Space)"), v.reveal)
			return
		}
		ui.Shortcut(0, ui.KeySpace, bindui.Action(v.speak))
		again, know := func() { v.grade(false) }, func() { v.grade(true) }
		for _, key := range []ui.Key{ui.Key1, ui.KeyLeft} {
			ui.Shortcut(0, key, bindui.Action(again))
		}
		for _, key := range []ui.Key{ui.Key2, ui.KeyRight, ui.KeyEnter} {
			ui.Shortcut(0, key, bindui.Action(know))
		}
		wordRow(func() {
			wordAction(p.T("不熟，稍后重来 (1 / ←)", "Again (1 / ←)"), again)
			wordAction(p.T("记住了 (2 / → / Enter)", "Known (2 / → / Enter)"), know)
		})
	})
}
