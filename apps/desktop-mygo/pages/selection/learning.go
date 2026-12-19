package selection

import (
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/internal/learning"
)

func (p *page) learningAction() *action {
	for i := range p.draft.Value.Actions {
		if p.draft.Value.Actions[i].Value.Kind == "learn" {
			return &p.draft.Value.Actions[i].Value
		}
	}
	return nil
}
func (p *page) learningPage(c *ui.Context) {
	kit.SubTabs(c, &p.learningSection, []string{i18n.T("learning.explanation"), i18n.T("learning.templates")}, p.env.RequestChange)
	a := p.learningAction()
	if a == nil {
		kit.Help(c, i18n.T("learning.missing"))
		if kit.Button(c, i18n.T("learning.restore"), icons.BookOpen, false).Disabled(len(p.actions()) >= maxActions).Clicked() {
			options := learning.Defaults()
			id := "learn"
			if p.index(id) >= 0 {
				id = "custom-learn-" + uuid()
			}
			p.draft.Value.Actions = append(p.draft.Value.Actions, core.Preserved[action]{Value: action{ID: id, Name: "学习", EnglishName: "Learn", Icon: "book", Kind: "learn", Enabled: true, Learning: &options}})
		}
		return
	}
	o := a.Learning
	if p.learningSection == 0 {
		kit.Panel(c, func() {
			kit.Row(c, i18n.T("learning.level"), "", func() {
				_, trigger := kit.Select(c, &o.Level, []kit.SelectOption{{Value: "beginner", Label: i18n.T("learning.beginner")}, {Value: "intermediate", Label: i18n.T("learning.intermediate")}, {Value: "advanced", Label: i18n.T("learning.advanced")}})
				trigger.Label(i18n.T("learning.level"))
			})
			kit.Row(c, i18n.T("learning.accent"), "", func() {
				_, trigger := kit.Select(c, &o.Accent, []kit.SelectOption{{Value: "us", Label: i18n.T("learning.us")}, {Value: "uk", Label: i18n.T("learning.uk")}})
				trigger.Label(i18n.T("learning.accent"))
			})
			kit.Toggle(c, &o.HumanVoice, i18n.T("learning.humanVoice"), "")
			kit.Toggle(c, &o.OnlineDictionary, i18n.T("learning.online"), kit.Visible(i18n.T("learning.privacy")))
		})
	}
	if p.learningSection == 1 {
		kit.Group(c, icons.FileText, "", kit.Visible(i18n.T("learning.templatesHint")), func() {
			kit.Stack(c, "", "", func() {
				kit.SubTabs(c, &p.learningTemplate, []string{i18n.T("learning.word"), i18n.T("learning.phrase"), i18n.T("learning.sentence"), i18n.T("learning.passage")}, nil)
				for _, kind := range []learning.Kind{[]learning.Kind{learning.Word, learning.Phrase, learning.Sentence, learning.Passage}[p.learningTemplate]} {
					value := o.Templates[kind]
					if value == "" {
						value = learning.DefaultTemplate(kind)
					}
					if ui.TextArea(c.Key(string(kind)), &value).FillWidth().Label(i18n.T("learning."+string(kind))).Lines(3, 12).Changed() {
						if o.Templates == nil {
							o.Templates = map[learning.Kind]string{}
						}
						o.Templates[kind] = value
					}
					ui.Row(c).Children(func() {
						if kit.Button(c, i18n.T("learning.resetTemplate"), icons.RotateCcw, false).Clicked() {
							delete(o.Templates, kind)
						}
					})
				}
			})
		})
	}
}
