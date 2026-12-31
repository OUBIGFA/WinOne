package resultui

import (
	"fmt"
	"math"
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// blockSpacing is the one control point of the reading rhythm: the room
// above a block of kind next placed after one of kind prev. A reply sits
// close to the message it answers; the next question starts a new turn
// with more room, so a conversation reads in pairs.
func blockSpacing(prev, next string) float32 {
	switch {
	case prev == "":
		return 0
	case prev == "user" && next == "assistant":
		return 16
	case prev == "assistant" && next == "user":
		return 28
	case next == "status":
		return 12
	}
	return 24
}

// quickEmpty tells the Quick assistant's state before the first message.
func (p *Panel) quickEmpty() bool {
	return p.Source == "quick-assistant" && len(p.Messages) == 0 && p.Pending == nil && p.Study == nil
}

func (p *Panel) reading(t *ui.Theme, height float32) {
	c := ui.Current()
	const top, bottom float32 = 16, 24
	ui.ScrollView().Key("results").Style(s.Grow(1), s.Padding(top, gutter, bottom, gutter)).TrackScroll(p.scroll).Children(func() {
		// Center the reading column, not the text. Narrow windows use all
		// available space; wide windows keep a comfortable line length.
		column := ui.Column().Style(s.Width(s.Fill), s.MaxWidth(readingMaxWidth), s.AlignSelf(s.Center))
		if p.quickEmpty() {
			// The empty state stands in the middle of the reading area.

			column.Style(s.MinHeight(max(0, height-top-bottom)), s.Justify(s.Center))
		}
		column.Children(func() {
			previous := ""
			place := func(kind string, e ui.Element) {

				e.Style(s.Margin(blockSpacing(previous, kind), 0, 0, 0))
				previous = kind
			}

			switch {
			case p.Source != "quick-assistant":
				// The initial result shares one region: it bleeds into the
				// gutter so its text keeps the reading column's edges.
				tn := toneFor(t, c.Preferences().HighContrast)

				region := ui.Column().Key("result-surface").Style(s.Margin(0, -bleed), s.Padding(12, bleed, 16, bleed), s.Gap(12), s.Radius(radiusLG), s.Background(tn.region))
				region.Children(func() {
					if p.Source != "selection" && p.Mode == "translate" && p.Original != "" {
						p.original(t)
						// Space, not a rule, separates the source from its result:
						// an empty box adds one more region gap.
						ui.Box().Style(s.Height(0))
					}
					p.result(t)
				})
				previous = "result"
			case p.quickEmpty():
				place("empty", ui.Column().Key("empty").Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(p.T("有什么可以帮你", "How can I help")).Style(s.FontSize(em(t, sizeEmpty)), s.FontWeight(600), s.TextAlign(s.Center))
				}))
			}
			p.conversation(t, place)

			if p.Source == "quick-assistant" && p.Study != nil {
				place("assistant", ui.Column().Style(s.Width(s.Fill)).Children(func() { p.studyView(t, p.Study) }))
			}

			if p.Busy && p.Pending == nil && p.ResultPending == nil && !p.replacingReply && !p.generatingResult {
				place("status", ui.Spinner().Style(s.Width(16), s.Height(16), s.AlignSelf(s.Start)).Label(p.T("正在处理", "Working")))
			}
			if e := p.errorFeedback(t, "general"); e.Valid() {
				place("status", e)
			}
		})
	})
}

func (p *Panel) original(t *ui.Theme) {
	ui.Column().Key("original-preview").Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinHeight(iconButtonSize), s.Align(s.Center), s.Gap(4)).Children(func() {

			ui.Text(p.T("原文", "Original")).Style(s.FontSize(em(t, sizeMeta)), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0))
			p.editOriginalButton()
			p.speechButton("original", p.Original, p.T("朗读原文", "Read original aloud"), false, false)

			iconButton("copy", p.T("复制原文", "Copy original"), false).OnClick(bindui.Action(func() {
				if p.Actions.Copy != nil {
					p.Actions.Copy(p.Original)
				}
			}))
		})
		// OCR hard wraps belong to the copied source, not to this two-line
		// preview. The source stays muted: the translation is the task.
		if p.originalEditor(t) {
			return
		}
		preview := strings.Join(strings.Fields(p.Original), " ")
		p.selectable(ui.Column().Key("original-body").Style(s.Width(s.Fill)), func() {

			ui.Text(preview).Style(s.Width(s.Fill), s.FontSize(em(t, sizeLabel)), s.TextColor(t.TextMuted), s.LineHeight(1.5), s.MaxLines(2), s.Ellipsis("…"))
		})
		p.speechFeedback(t, "original")
	})
}

func (p *Panel) result(t *ui.Theme) {
	ui.Column().Key("initial-result").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		if p.Study != nil {
			p.studyView(t, p.Study)
		}
		label, copyLabel, text := p.T("识别结果", "OCR result"), p.T("复制原文", "Copy original"), p.Original
		if p.Mode == "translate" {
			label, copyLabel, text = p.T("译文", "Translation"), p.T("复制译文", "Copy translation"), p.Result
			if p.Recognizing {
				label, copyLabel = p.T("识别原文", "Recognizing source"), p.T("复制原文", "Copy original")
			}
		}
		details := &p.ResultDetails
		if p.Source == "selection" {
			copyLabel, text = p.T("复制结果", "Copy result"), p.Result
		}
		draft := p.ResultPending
		if draft != nil && (p.Busy || p.Result == "") {
			details, text = draft, draft.Text
		} else if p.generatingResult {
			text = ""
		}
		// The result's own actions share the right edge of every copy button.
		text = p.Study.displayAnalysis(text)
		generated := !p.Recognizing && (p.Mode == "translate" || p.Source == "selection")
		if generated {
			text = details.spacing.display(text, details == draft && p.Busy)
		}
		ui.Row().Key("result-actions").Style(s.Width(s.Fill), s.MinHeight(iconButtonSize), s.Align(s.Center), s.Gap(4)).Children(func() {

			switch {
			case p.Source == "selection" && p.Mode == "translate":
				p.translationModelPicker(t)
				ui.Spacer()
			case p.Source == "selection":
				p.messageIdentity(t, details).Style(s.Grow(1))
			default:

				ui.Text(label).Style(s.FontSize(em(t, sizeMeta)), s.TextColor(t.TextMuted), s.Grow(1), s.MinWidth(0))
			}
			if !p.generatingResult {
				p.saveWordButton(details.Translation)
			}
			if p.Mode == "ocr" {
				p.editOriginalButton()
			}

			if p.Source != "capture-collection" {
				iconButton("retry", p.T("重试", "Retry"), p.Busy).OnClick(bindui.Action(func() {
					if p.Actions.RetryResult != nil {
						p.Actions.RetryResult()
					}
				}))
			}
			speechLabel := p.T("朗读原文", "Read original aloud")
			if p.Mode == "translate" {
				speechLabel = p.T("朗读译文", "Read translation aloud")
			}
			if p.Source == "selection" {
				speechLabel = p.T("朗读结果", "Read result aloud")
			}
			p.speechButton("result", text, speechLabel, p.Mode == "translate" || p.Source == "selection", p.Busy && p.ResultPending != nil || p.Recognizing)

			iconButton("copy", copyLabel, text == "").OnClick(bindui.Action(func() {
				if p.Actions.Copy != nil {
					p.Actions.Copy(text)
				}
			}))
		})
		// How a capture is translated, its language and its model, sits
		// together below the label, quieter than the translation itself.

		if p.Source != "selection" && p.Mode == "translate" {
			ui.Row().Key("translation-options").Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4), s.Margin(-4, 0, 0, -8)).Children(func() {
				p.targetLanguage()
				p.translationModelPicker(t)
			})
		}
		if p.Mode == "ocr" && p.originalEditor(t) {
			return
		}

		switch {
		case p.generatingResult && draft == nil:
			ui.Spinner().Style(s.Width(16), s.Height(16), s.AlignSelf(s.Start)).Label(p.T("正在处理", "Working"))
		case draft != nil && (p.Busy || p.Result == ""):
			if draft.Text != "" {
				if p.Recognizing && p.Mode == "translate" {
					p.selectable(ui.Column().Key("recognizing").Style(s.Width(s.Fill)), func() {

						ui.Text(strings.Join(strings.Fields(draft.Text), " ")).Style(s.Width(s.Fill), s.FontSize(em(t, sizeLabel)), s.TextColor(t.TextMuted), s.LineHeight(1.5), s.MaxLines(2), s.Ellipsis("…"))
					})
				} else {
					p.markdownView("result-body", text, markdownResult, p.Busy)
				}
			}
			p.draftStatus(t, draft)
		case p.Result != "":
			// OCR actions use the original, but the reading pane owns the result.
			body := text
			if !generated {
				body = p.Study.displayAnalysis(p.Result)
			}
			p.markdownView("result-body", body, markdownResult, false)
		}
		p.errorFeedback(t, "result")
		p.speechFeedback(t, "result")
	})
}

// errorFeedback keeps a request failure next to its draft or initial
// result. Errors without either context use the general area below the
// content. It returns the message, or no element in other areas.
func (p *Panel) errorFeedback(t *ui.Theme, area string) ui.Element {
	if p.Error == "" {
		return ui.Element{}
	}
	location := "general"
	if p.ResultPending != nil || len(p.Messages) == 0 && p.Pending == nil && p.Source != "quick-assistant" {
		location = "result"
	} else if p.Pending != nil {
		location = "reply"
	}
	if location != area || p.errorVisibility.dismissed {
		return ui.Element{}
	}
	return ui.Row().Key("error-"+area).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Role(ui.RoleStatus).Children(func() {
		p.selectable(ui.Column().Style(s.Grow(1), s.MinWidth(0)), func() {

			ui.Text(p.Error).Style(s.Width(s.Fill), s.FontSize(em(t, sizeLabel)), s.LineHeight(1.5), s.TextColor(t.Danger))
		})
	})
}

func (p *Panel) reasoning(t *ui.Theme, message *Message) {
	c := ui.Current()
	if message.Reasoning == "" || !p.reasoningVisible() {
		return
	}
	label := p.T("思考完成", "Thought")
	if message.ReasoningActive {
		label = p.T("正在思考", "Thinking") + " · " + thinkingDuration(time.Now().UnixMilli()-message.ReasoningStartedAt)

		bindui.After(500 * time.Millisecond)
	} else if message.State == "stopped" {
		label = p.T("思考已停止", "Thinking stopped")
	}
	if !message.ReasoningActive && message.ReasoningStartedAt > 0 {
		label = p.T("已思考 ", "Thought for ") + thinkingDuration(message.ReasoningDurationMs)
		if message.State == "stopped" {
			label = p.T("思考已停止 · ", "Thinking stopped · ") + thinkingDuration(message.ReasoningDurationMs)
		}
	}
	tn := toneFor(t, c.Preferences().HighContrast)
	ui.Column().Key("reasoning").Children(func() {

		parts := ui.CollapsibleBase(bindui.Value(&message.ReasoningOpen))
		parts.Trigger.Key("reasoning-toggle")
		// The trigger's face bleeds into the gutter so its text keeps the
		// answer's left edge; the column stretches it across both margins.

		trigger := parts.Trigger.Label(p.T("思考过程", "Reasoning")).Style(s.MinHeight(28)).Style(s.Align(s.Center)).Style(s.Gap(8)).Style(s.Padding(4, 8)).Style(s.Margin(0, -8)).Style(s.Radius(radiusSM)).Style(s.TextColor(t.TextMuted), s.Cursor(s.CursorPointer))
		trigger.Style(s.Hover(s.Background(tn.hover)))
		trigger.Children(func() {
			icon := "thinking-complete"
			if message.ReasoningActive || message.State == "stopped" {
				icon = "thinking"
			}
			ui.Icon(svg(icon)).Style(s.Width(14), s.Height(14), s.NoShrink(true))
			ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(em(t, sizeLabel)))

			angle := -90
			if message.ReasoningOpen {
				angle = 0
			}
			ui.Icon(svg("chevron")).Style(s.Width(14), s.Height(14), s.NoShrink(true)).Style(s.Rotate(angle))
		})
		parts.Panel(func(_ ui.Element) {
			if message.thinkingScroll == nil {
				message.thinkingScroll = ui.NewScrollState()
			}
			if message.thinkingInline == nil || message.thinkingInline.raw != message.Reasoning {
				message.thinkingInline = &thinkingDocument{message.Reasoning, thinkingTokens(spaceOutput(message.Reasoning, false))}
			}

			width, height := bindui.Size()
			if message.ReasoningActive && message.thinkingScroll.Y() >= message.thinkingScroll.MaxY()-120 {
				message.thinkingScroll.ScrollTo(0, math.MaxFloat32)
			}

			ui.ScrollView().Key("thinking").Label(p.T("思考内容", "Thinking content")).Style(s.Width(s.Fill), s.MaxHeight(min(float32(320), height*0.4))).TrackScroll(message.thinkingScroll).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Margin(4, 0, 0, 0), s.Padding(8, 0, 0, 0)).Children(func() {

					ui.Box().Style(s.Width(2), s.AlignSelf(s.Stretch), s.Background(t.Border))
					p.selectable(ui.Column().Style(s.Grow(1), s.MinWidth(0)), func() {
						// Cindy's narrow presentation: only strong text and
						// inline code are formatted; the rest stays text.
						spans := make([]ui.Span, 0, len(message.thinkingInline.tokens))
						for _, token := range message.thinkingInline.tokens {
							span := ui.Span{Text: token.Value}
							if token.Kind == "code" {
								span.Style = s.Font(monoFont)
							} else {
								span.Style = s.Italic(true)
								if token.Kind == "strong" {
									span.Style = s.FontWeight(500)
								}
							}
							spans = append(spans, span)
						}

						ui.Spans(spans).Style(s.Width(s.Fill), s.FontSize(em(t, sizeLabel)), s.TextColor(t.TextMuted), s.LineHeight(1.6))
					})
				})
			})
			// One bounded follow-up sees the measured scroll range, including
			// systems with reduced motion where no animation supplies frames.
			if !message.thinkingMeasuredOpen || message.thinkingMeasuredText != message.Reasoning || message.thinkingMeasuredWidth != width || message.thinkingMeasuredHeight != height || message.thinkingMeasuredScale != c.Preferences().TextScale {
				message.thinkingMeasuredText = message.Reasoning
				message.thinkingMeasuredWidth = width
				message.thinkingMeasuredHeight = height
				message.thinkingMeasuredScale = c.Preferences().TextScale
				message.thinkingMeasuredOpen = true

				bindui.After(time.Millisecond)
			}
		})
		if !message.ReasoningOpen {
			message.thinkingMeasuredOpen = false
		}
	})
}

// This content stack owns the complete thinking-to-answer gap. Neither the
// thinking body nor the surrounding identity/action layout adds to it.
func (p *Panel) replyContent(t *ui.Theme, message *Message, key string, working bool) {
	ui.Column().Key("content").Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		if message.Study != nil {
			p.studyView(t, message.Study)
		}
		p.reasoning(t, message)
		if message.Text != "" {
			p.markdownView(key, message.spacing.display(message.Study.displayAnalysis(message.Text), working), markdownReply, working)
		}
	})
}

func (p *Panel) draftStatus(t *ui.Theme, message *Message) {

	if message.State == "running" || message.State == "" {
		ui.Spinner().Style(s.Width(16), s.Height(16), s.AlignSelf(s.Start)).Label(p.T("正在生成", "Generating"))
		return
	}
	label := p.T("正在生成", "Generating")
	if message.State == "stopped" {
		label = p.T("已停止 · 内容未完成", "Stopped · Incomplete")
	}
	if message.State == "failed" {
		label = p.T("生成中断 · 内容未完成", "Interrupted · Incomplete")
	}

	ui.Text(label).Style(s.FontSize(em(t, sizeMeta)), s.TextColor(t.TextMuted))
}

func (p *Panel) replyActions(t *ui.Theme, message *Message, key string, retry bool) {
	// Copy and speech must use the same learning content the reader sees.
	text := message.spacing.display(message.Study.displayAnalysis(message.Text), message == p.Pending && p.Busy)
	// Keep actions after their answer and on a shared right edge. They remain
	// visible for keyboard users and each callback owns this exact message.
	ui.Row().Key("actions").Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Spacer()
		p.saveWordButton(message.Translation)
		if retry {

			iconButton("retry", p.T("重试回复", "Retry reply"), false).OnClick(bindui.Action(func() {
				if p.Actions.Retry != nil {
					p.Actions.Retry()
				}
			}))
		}
		p.speechButton(key, text, p.T("朗读回复", "Read reply aloud"), true, message.State == "running" || key == "pending-reply" && p.Busy)

		iconButton("copy", p.T("复制回复", "Copy reply"), text == "").OnClick(bindui.Action(func() {
			if p.Actions.Copy != nil {
				p.Actions.Copy(text)
			}
		}))
	})
	p.speechFeedback(t, key)
}

func (p *Panel) messageIdentity(t *ui.Theme, message *Message) ui.Element {
	// Callers choose horizontal growth. Grow on a direct Column child would
	// consume vertical space and could overlap the following answer.
	return ui.Row().Key("identity").Style(s.MinWidth(0), s.MinHeight(24), s.Align(s.Center), s.Gap(8)).Children(func() {
		if message.Model != "" || message.ProviderName != "" {
			p.providerImage(t, p.messageProviderIcon(message), 16)
		}

		if message.ProviderName != "" {

			ui.Text(message.ProviderName).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.MaxWidth(s.Percent(40)), s.FontSize(em(t, sizeMeta)), s.TextColor(t.TextMuted)).Description(message.ProviderName)
			if message.Model != "" {

				ui.Text("·").Style(s.FontSize(em(t, sizeMeta)), s.TextColor(t.TextMuted), s.NoShrink(true))
			}
		}

		ui.Text(message.Model).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.FontSize(em(t, sizeMeta)), s.TextColor(t.Text), s.Grow(1)).Description(message.Model)
	})
}

func (p *Panel) conversation(t *ui.Theme, place func(string, ui.Element)) {
	c := ui.Current()
	tn := toneFor(t, c.Preferences().HighContrast)
	messages := p.Messages
	replacing := p.replacingReply && len(messages) > 0
	if replacing && p.Busy {
		messages = messages[:len(messages)-1]
	}

	for index := range messages {
		message := &messages[index]
		if message.Role == "user" {
			place("user", ui.Column().Key(index).Label(p.T("用户", "User")).Style(s.AlignSelf(s.End), s.MaxWidth(s.Percent(85)), s.Gap(4)).Children(func() {
				// The action belongs to this bubble; its marker follows the bubble's
				// left edge even when a short message is aligned to the right.
				if message.ActionIcon != "" {
					color := t.TextMuted
					if !c.Preferences().HighContrast {
						color = color.Alpha(0.65)
					}

					ui.Icon(svg(message.ActionIcon)).Style(s.AlignSelf(s.Start), s.Width(14), s.Height(14), s.TextColor(color)).Label(p.T("快捷操作：", "Quick action: ") + message.ActionLabel).Description(message.ActionLabel)
				}

				p.selectable(ui.Column().Label(p.T("用户消息气泡", "User message bubble")).Style(s.Padding(12, 16), s.Background(tn.bubble), s.Radius(radiusLG)), func() {
					ui.Text(message.Text).Style(s.FontSize(em(t, sizeBody)), s.LineHeight(1.5))
				})
			}))
			continue
		}
		place("assistant", ui.Column().Key(index).Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			p.messageIdentity(t, message).Style(s.Width(s.Fill), s.Margin(0, 0, 4, 0))
			p.replyContent(t, message, fmt.Sprintf("reply-%d", index), false)
			p.replyActions(t, message, fmt.Sprintf("reply-%d", index), index == len(p.Messages)-1 && !p.Busy && (p.Pending == nil || replacing))
		}))
	}

	if replacing && !p.Busy {
		p.errorFeedback(t, "reply")
	} else if replacing && p.Pending == nil {
		if p.Study == nil {
			place("assistant", ui.Spinner().Style(s.Width(16), s.Height(16), s.AlignSelf(s.Start)).Label(p.T("正在处理", "Working")))
		}
	} else if p.Pending != nil {
		place("assistant", ui.Column().Key("pending-reply").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			p.messageIdentity(t, p.Pending).Style(s.Width(s.Fill), s.Margin(0, 0, 4, 0))
			p.replyContent(t, p.Pending, "pending-reply", p.Busy)
			p.replyActions(t, p.Pending, "pending-reply", !p.Busy)
			p.draftStatus(t, p.Pending)
			p.errorFeedback(t, "reply")
		}))
	}
	if len(p.Messages) > 0 && p.Messages[len(p.Messages)-1].Role == "user" && !p.Busy && p.Pending == nil {
		retry := iconButton("retry", p.T("重试回复", "Retry reply"), false).Style(s.AlignSelf(s.Start))
		place("status", retry)

		retry.OnClick(bindui.Action(func() {
			if p.Actions.Retry != nil {
				p.Actions.Retry()
			}
		}))
	}
}

func (p *Panel) expandedReasoning() bool {
	if !p.reasoningVisible() {
		return false
	}
	if p.Pending != nil && p.Pending.ReasoningOpen && p.Pending.thinkingScroll != nil && p.Pending.thinkingScroll.MaxY() > 1 {
		return true
	}
	for _, message := range p.Messages {
		if message.ReasoningOpen && message.thinkingScroll != nil && message.thinkingScroll.MaxY() > 1 {
			return true
		}
	}
	return false
}
func (p *Panel) collapseReasoning() {
	if p.Pending != nil {
		p.Pending.ReasoningOpen = false
	}
	for i := range p.Messages {
		p.Messages[i].ReasoningOpen = false
	}
}
