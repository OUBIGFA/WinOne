package resultui

import (
	"math"
	"strings"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/hint"
)

// promptHeight measures wrapped text with the same native font as the editor,
// including blank/trailing lines. Count native line boxes, then apply the
// editor's 1.5 line height; character-count estimates break for CJK and paths.
func (p *Panel) promptHeight(t *ui.Theme) float32 {
	c := ui.Current()

	width, _ := bindui.Size()
	width = max(1, min(width, readingMaxWidth+2*gutter)-2*composerInset-2*bleed-2)
	fontSize := em(t, sizeBody)

	line := c.ShapeText("Ag国", s.FontSize(fontSize), 0).Height
	var lines float32
	for _, paragraph := range strings.Split(strings.ReplaceAll(p.Prompt, "\r\n", "\n"), "\n") {
		if paragraph == "" {
			lines++
			continue
		}
		height := c.ShapeText(paragraph, s.FontSize(fontSize), width).Height
		lines += max(1, float32(math.Ceil(float64(height/line)-0.01)))
	}
	return lines * max(line, fontSize*1.5)
}

func (p *Panel) composer(t *ui.Theme) {
	c := ui.Current()
	tn := toneFor(t, c.Preferences().HighContrast)
	// The region's width follows the reading column, so the input box's
	// face lines up with the result region's and its text with the replies'.
	// The top area owns all room between the divider and the box; never add
	// outer top padding, which would move the quick actions off center.
	ui.Column().Key("composer-region").Style(s.Width(s.Fill), s.Height(s.Fill), s.MaxWidth(readingMaxWidth+2*gutter), s.AlignSelf(s.Center), s.Padding(0, composerInset, composerInset, composerInset)).Children(func() {
		top := ui.Column().Key("composer-top").Style(s.Width(s.Fill), s.MinHeight(composerInset), s.NoShrink(true), s.Justify(s.Center))
		if p.Source == "quick-assistant" {

			top.Style(s.Height(quickToolbarHeight)).Children(func() { p.quickToolbar(t) })
		}

		box := ui.Column().Key("composer").Style(s.Grow(1), s.MinHeight(0), s.Padding(12, bleed, 8, bleed), s.Gap(8), s.Background(tn.composer), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(radiusLG)).Label(p.T("消息输入框", "Message input box"))
		box.Children(func() {

			input := bindui.Area(&p.Prompt).Placeholder(p.T("围绕结果继续提问", "Ask about this result"))
			input.Key("prompt").Label(p.T("继续提问", "Ask a follow-up")).
				Style(s.FontSize(em(t, sizeBody)), s.LineHeight(1.5), s.Grow(1), s.MinHeight(24), s.Padding(0), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent))
			if p.ContextReset {
				input.Placeholder(p.T("输入新一轮消息", "Start a new conversation"))
			}
			if p.Source == "quick-assistant" {
				input.Placeholder(p.T("输入消息", "Message")).Label(p.T("输入消息", "Message"))
			}
			if p.FocusComposer {

				input.Focus()
				p.FocusComposer = false
			}

			input.OnChange(func() {
				p.ShowComposerHint = false
				p.composerEdited = true
			})
			// Enter sends and Shift+Enter breaks the line. Keys an input
			// method composes with never reach this, so choosing a candidate
			// with Enter sends nothing. The draft stays until the request
			// starts; the controller clears it then.
			input.OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || k.Mods&ui.Shift != 0 {
					return false
				}
				// Also guard synthetic/accessibility key delivery, which can
				// bypass the platform IME's own key filtering.
				if input.Composing() {
					return true
				}
				if !p.Busy && strings.TrimSpace(k.Text()) != "" && p.Actions.Send != nil {
					p.Actions.Send(k.Text())
					bindui.Refresh()
				}
				return true
			})
			ui.AfterFrame(func() {
				if input.Focused() {
					if start, end := input.TextSelection(); start < end {
						runes := []rune(p.Prompt)
						p.selected = string(runes[min(start, len(runes)):min(end, len(runes))])
					}
				}
			})
			if p.ShowComposerHint {
				p.composerHintVisibility.observe("composer")
				p.composerHintVisibility.update()
				p.ShowComposerHint = !p.composerHintVisibility.dismissed
			} else {
				p.composerHintVisibility.observe("")
			}

			if p.ShowComposerHint {
				ui.Row().Key("composer-hint").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {

					ui.Text(p.T("Enter 发送，Shift+Enter 换行", "Enter to send, Shift+Enter for a new line")).Style(s.Grow(1), s.MinWidth(0), s.FontSize(em(t, sizeMeta)), s.TextColor(t.TextMuted))
				})
			}
			ui.Row().Key("composer-actions").Style(s.Width(s.Fill), s.Height(iconButtonSize), s.Align(s.Center), s.Gap(4)).Children(func() {
				p.modelPicker(t)
				ui.Box().Style(s.Grow(1), s.MinWidth(0))
				ui.Show(p.expandedReasoning, func() {
					iconButton("collapse", p.T("收起思考过程", "Collapse reasoning"), false).OnClick(bindui.Action(func() {
						p.collapseReasoning()
					}))
				})
				p.conversationControls(t)
				if p.Busy {

					iconButton("stop", p.T("停止", "Stop"), false).OnClick(bindui.Action(func() {
						if p.Actions.Cancel != nil {
							p.Actions.Cancel()
						}
					}))
					return
				}
				disabled := strings.TrimSpace(p.Prompt) == "" || input.Composing()
				send := hint.Attach(ui.PrimaryButton("").Label(p.T("发送", "Send")), p.T("发送", "Send")).Disabled(disabled).
					Style(s.Width(iconButtonSize), s.Height(iconButtonSize)).Style(s.NoShrink(true)).Style(s.Padding(0)).Style(s.Radius(radiusFull)).Style(s.Justify(s.Center)).Style(s.Align(s.Center), s.Cursor(s.CursorPointer)).
					Children(func() { ui.Icon(svg("send")).Style(s.Width(16), s.Height(16)) })
				send.OnClick(bindui.Action(func() {
					if !disabled && p.Actions.Send != nil {
						p.Actions.Send(p.Prompt)
					}
				}))
			})
		})
		if box.FocusWithin() {

			box.Style(s.BorderWidth(1), s.BorderColor(t.Focus))
		}
	})
}

// conversationControls are the two ways to start over. Both stay usable
// while a reply is being written: each cancels it.
func (p *Panel) conversationControls(t *ui.Theme) {
	restart := hint.Attach(iconButton("restart", p.T("重新开始", "Restart"), false), p.T("重新开始：清理上下文，保留旧结果供参考", "Restart with a fresh context; keep earlier results for reference"))
	restart.OnClick(bindui.Action(func() {
		if p.Actions.Restart != nil {
			p.Actions.Restart()
		}
	}))
	clear := hint.Attach(iconButton("clear", p.T("清空全部", "Clear all"), false), p.T("清空全部：结果、输入及对话上下文", "Clear all results, input and conversation context"))
	clear.OnClick(bindui.Action(func() {
		if p.Actions.ClearAll != nil {
			p.Actions.ClearAll()
		}
	}))
}

func (p *Panel) targetLanguage() {
	c := ui.Current()
	codes := []string{"auto", "zh-CN", "zh-TW", "en", "ja", "ko"}
	labels := []string{p.T("智能互译", "Smart translate"), p.T("简体中文", "Chinese"), p.T("繁体中文", "Traditional Chinese"), "English", "日本語", "한국어"}
	selected := labels[0]
	for index, code := range codes {
		if code == p.Target {
			selected = labels[index]
		}
	}
	t := c.Theme()

	ui.Select(bindui.Value(&selected), labels).Key("target-language").Label(p.T("目标语言", "Target language")).Disabled(p.Busy).Style(s.MinWidth(0), s.MaxWidth(160), s.FontSize(em(t, sizeMeta)), s.TextColor(s.Palette.TextMuted), s.BorderWidth(0), s.BorderColor(s.Transparent), s.Background(s.Transparent)).OnChange(bindui.Action(func() {
		for index, label := range labels {
			if selected == label {
				p.Target = codes[index]
				if p.Actions.Target != nil {
					p.Actions.Target(p.Target)
				}
				break
			}
		}
	}))
}
