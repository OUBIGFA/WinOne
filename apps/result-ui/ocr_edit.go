package resultui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/bindui"
	// SnapFind's editable OCR text workflow is adapted to the shared result panel.
	// Reading and conversation remain available after copy; Enter in this editor
	// inserts a line instead of invoking a search or sending a conversation message.
)

func (p *Panel) editOriginalButton() {
	if p.Source == "selection" || p.Source == "quick-assistant" {
		return
	}

	iconButton("polish", p.T("编辑识别文字", "Edit recognized text"), p.Busy).OnClick(bindui.Action(func() {
		p.originalDraft = p.Original
		p.editingOriginal, p.focusOriginal = true, true
	}))
}

func (p *Panel) originalEditor(t *ui.Theme) bool {
	if !p.editingOriginal {
		return false
	}
	ui.Column().Key("ocr-editor").Style(s.Width(s.Fill), s.Gap(8)).Children(func() {

		input := bindui.Area(&p.originalDraft)
		input.Key("ocr-source").Label(p.T("识别文字编辑框", "Recognized text editor")).Style(s.Width(s.Fill), s.Height(180), s.FontSize(em(t, sizeBody)), s.LineHeight(1.5), s.Padding(12), s.BorderWidth(1), s.BorderColor(t.Border), s.Radius(radiusSM))
		if p.focusOriginal {

			input.Focus()
			p.focusOriginal = false
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {

			ui.Button(p.T("取消修改", "Cancel edit")).OnClick(bindui.Action(func() {
				p.editingOriginal = false
				p.originalDraft = ""
			}))

			ui.PrimaryButton(p.T("保存修改", "Save changes")).Disabled(p.Busy || input.Composing()).OnClick(bindui.Action(func() {
				value := p.originalDraft
				p.editingOriginal = false
				p.originalDraft = ""
				if value != p.Original {
					p.Original = value
					if p.Mode == "ocr" {
						p.Result = value
					}
					if p.Actions.EditOriginal != nil {
						p.Actions.EditOriginal(value)
					}
				}
			}))
		})
	})
	return true
}
