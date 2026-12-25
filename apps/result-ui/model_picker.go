package resultui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/internal/ai"
	"winone/modules/nativeui/modelmenu"
)

func (p *Panel) modelLabel(provider ai.Provider, id string) string {
	name := provider.ModelName(id)
	for _, suffix := range []string{" (free)", " (Free)", " (免费)", "（免费）"} {
		name = strings.TrimSuffix(name, suffix)
	}
	return name
}

// Match Magpie's separate green Free badge rather than changing model names.
// Its green is a data color, kept in the neutral interface.
func (p *Panel) freeModelBadge(t *ui.Theme, provider ai.Provider, id string) {
	c := ui.Current()
	if !provider.IsFreeModel(id) {
		return
	}
	tn := toneFor(t, c.Preferences().HighContrast)

	ui.Text(p.T("免费", "Free")).Label(p.T("免费模型", "Free model")).Style(style.FontSize(em(t, sizeBadge)), style.Padding(0, 4), style.Radius(radiusXS), style.NoShrink(true), style.TextColor(tn.free), style.Background(tn.freeBackground))
}

var contextInModelName = regexp.MustCompile(`\b\d+M\b`)

// Preserve Magpie ede1e32's rateTag/contextTag semantics in native pickers too.
// Routing IDs remain unchanged; labels are separate, non-shrinking controls.
func (p *Panel) modelBadges(t *ui.Theme, provider ai.Provider, id string) {
	c := ui.Current()
	p.freeModelBadge(t, provider, id)
	tn := toneFor(t, c.Preferences().HighContrast)
	metadata := provider.ModelDescriptionFor(id)
	rate, was := metadata.Rate, metadata.RateWas
	times := func(n float64) string {
		if n < 0.01 {
			return "<0.01×"
		}
		return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(n, 'f', 2, 64), "0"), ".") + "×"
	}
	if rate > 0 || was > rate {
		title := fmt.Sprintf(p.T("每次请求消耗 %s 倍额度", "Costs %s credits per request"), times(rate))
		if was > rate {
			title = fmt.Sprintf(p.T("当前 %s，原为 %s", "Currently %s, previously %s"), times(rate), times(was))
			if rate <= 0 {
				title = fmt.Sprintf(p.T("当前免费，原为 %s", "Free now, previously %s"), times(was))
			}
		}

		ui.Row().Label(p.T("额度倍率", "Model rate")).Description(title).Style(style.Gap(4), style.Padding(0, 4), style.Radius(radiusXS), style.NoShrink(true), style.Background(tn.hover)).Children(func() {
			if was > rate {

				ui.Text(times(was)).Style(style.FontSize(em(t, sizeBadge)), style.TextColor(t.TextMuted), style.Strikethrough(true), style.NoShrink(true))
			}
			if rate > 0 {

				ui.Text(times(rate)).Style(style.FontSize(em(t, sizeBadge)), style.TextColor(t.TextMuted), style.NoShrink(true))
			}
		})
	}
	context := metadata.ListedContextWindow
	if context == 0 {
		context = metadata.ContextWindow
	}

	if context >= 1000000 && !contextInModelName.MatchString(provider.ModelName(id)) {
		value := strconv.FormatFloat(float64(context)/1000000, 'f', 1, 64)
		if context%1000000 == 0 {
			value = strconv.Itoa(context / 1000000)
		}

		ui.Box().Label(p.T("百万级上下文", "Large context")).Description(fmt.Sprintf(p.T("可容纳 %d Token", "Holds %d tokens"), context)).Style(style.Padding(0, 4), style.Radius(radiusXS), style.NoShrink(true), style.Background(tn.hover)).Children(func() {

			ui.Text(value+"M").Style(style.FontSize(em(t, sizeBadge)), style.TextColor(t.TextMuted))
		})
	}
}

func (p *Panel) chooseModel(selection *ai.Selection) {
	p.Selection = selection
	p.ModelPickerOpen = false
	if p.Actions.Selection != nil {
		p.Actions.Selection(selection)
	}
}

func (p *Panel) modelPicker(t *ui.Theme) { p.modelPickerFor(t, false) }
func (p *Panel) modelPickerFor(t *ui.Theme, translation bool) {
	c := ui.Current()
	tn := toneFor(t, c.Preferences().HighContrast)
	open := &p.ModelPickerOpen
	choose := p.chooseModel
	triggerLabel := p.T("切换供应商和模型", "Change provider and model")
	key := "model-picker"
	if translation {
		open = &p.TranslationPickerOpen
		choose = p.chooseTranslationModel
		triggerLabel = p.T("切换翻译模型", "Change translation model")
		key = "translation-picker"
	}
	selected := p.defaultSelection()
	if p.Selection != nil {
		selected = *p.Selection
	}
	if translation {
		selected = p.translationModel()
	}
	// Preview the same fallback the Host resolves at request admission. Keep
	// invalid choices visible when neither route is usable; the Host reports
	// that error without rewriting the action or the window's saved choice.
	if resolved, err := p.Configuration.ResolveSelection(selected); err == nil {
		selected = resolved
	}
	label := selected.Model
	if label == "" {
		label = p.T("选择模型", "Choose model")
		if translation && p.Source != "selection" && p.Configuration.Engine == "google" {
			label = "Google Translate"
		}
	}
	provider, _ := p.Configuration.Provider(selected.Provider)
	if selected.Model != "" {
		label = p.modelLabel(provider, selected.Model)
	}
	// The displayed identity comes from the actual request until the user
	// chooses another model, including streamed provider identities.
	if translation && !p.TranslationModelChanged {
		details := &p.ResultDetails
		if p.ResultPending != nil {
			details = p.ResultPending
		}
		if details.Model != "" {
			label = details.Model
		}
		if details.ProviderName != "" {
			provider.Name = details.ProviderName
			provider.Icon = p.messageProviderIcon(details)
			provider.Avatar = nil // Icon already resolves the actual response provider.
		}
	}
	// The trigger hugs its label. A separate flex spacer in the composer keeps
	// send at the right edge without stretching either this button or its popup.
	button := ui.ButtonBase().Key(key).Label(triggerLabel).Description(provider.Name+" · "+label).
		Style(style.MinWidth(0), style.MaxWidth(style.Percent(78)), style.Padding(4, 8), style.Gap(4), style.Radius(radiusSM), style.Align(style.Center), style.Cursor(style.CursorPointer)).Disabled(p.Busy).
		Children(func() {
			p.providerImage(t, provider.DisplayIcon(), 16)
			// Show the account as well as the model: identical model IDs can be
			// served by different providers. The full route remains accessible.

			if provider.Name != "" {
				name := p.T("当前供应商：", "Current provider: ") + provider.Name
				if translation {
					name = provider.Name
				}

				ui.Text(provider.Name).Label(name).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.MaxWidth(88), style.FontSize(em(t, sizeMeta)), style.TextColor(t.TextMuted))

				ui.Text("·").Style(style.FontSize(em(t, sizeMeta)), style.TextColor(t.TextMuted), style.NoShrink(true))
			}
			name := p.T("当前模型：", "Current model: ") + label
			if translation {
				name = label
			}

			ui.Text(label).Label(name).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.FontSize(em(t, sizeMeta)), style.TextColor(t.Text))
			p.modelBadges(t, provider, selected.Model)

			ui.Icon(svg("chevron")).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.TextColor(t.TextMuted))
		})
	metadata := provider.ModelDescriptionFor(selected.Model)
	context := metadata.ListedContextWindow
	if context == 0 {
		context = metadata.ContextWindow
	}
	if metadata.Rate > 0 || metadata.RateWas > metadata.Rate || context >= 1000000 && !contextInModelName.MatchString(provider.ModelName(selected.Model)) {

		button.Style(style.Wrap(true))
	}
	if translation {

		button.Style(style.AlignSelf(style.Start))
	} else {

		width, _ := bindui.Size()
		// Reserve the bottom row's other controls: restart, clear, send or
		// stop, and the optional reasoning control.
		reserved := 3*iconButtonSize + 4*4
		if p.expandedReasoning() {
			reserved += iconButtonSize + 4
		}

		button.Style(style.MaxWidth(max(24, min(width, readingMaxWidth+2*gutter)-2*composerInset-2*bleed-reserved)))
	}
	if !p.Busy {

		button.Style(style.Hover(style.Background(tn.hover)), style.Pressed(style.Background(tn.pressed)))
		if *open {
			button.Style(style.Background(tn.hover))
		}
	}
	menu := &p.modelMenu
	if translation {
		menu = &p.translationMenu
	}

	button.OnClick(bindui.Action(func() {
		menu.Open = *open
		modelmenu.Toggle(menu, selected.Provider)
		*open = menu.Open
	}))
	if p.Busy {
		menu.Open = false
	}
	*open = menu.Open
	// The window shares the settings window's model list: the Chat
	// composer's, drawn by modelmenu. "使用任务默认" comes first, as the
	// list's other choices do.
	chosen, picked := modelmenu.Menu(button, menu, modelmenu.Options{
		Choices:  []modelmenu.Choice{{Value: "", Label: p.T("使用任务默认", "Use task defaults"), Icon: svg("retry")}},
		Groups:   p.modelMenuGroups(),
		Selected: modelValue(selected),
		Strings: modelmenu.Strings{Search: p.T("搜索供应商或模型", "Search providers or models"), List: p.T("可用模型", "Available models"),
			Empty: p.T("请先在 AI 服务中启用模型", "Enable a model in AI services first"), NoMatch: p.T("没有匹配的模型", "No matching models"),
			Group: p.T("供应商：", "Provider: ")},
	})
	*open = menu.Open
	if !picked {
		return
	}
	if provider, model, ok := strings.Cut(chosen, "\x00"); ok {
		choose(&ai.Selection{Provider: provider, Model: model})
	} else {
		choose(nil)
	}
}

// modelValue names a route in the model list.
func modelValue(s ai.Selection) string {
	if s.Provider == "" && s.Model == "" {
		return "\x01"
	}
	return s.Provider + "\x00" + s.Model
}

// modelMenuGroups are the enabled models by provider. IDs, rather than
// display names, identify a route, so two accounts with the same name
// remain independent; the free badge's word is searched too.
func (p *Panel) modelMenuGroups() []modelmenu.Group {
	groups := make([]modelmenu.Group, 0, len(p.Configuration.Providers))
	for _, provider := range p.Configuration.Providers {
		provider := provider
		group := modelmenu.Group{ID: provider.ID, Name: provider.Name, Icon: func(size float32) ui.Element {
			c := ui.Current()
			return p.providerImage(c.Theme(), provider.DisplayIcon(), size)
		}}
		for _, model := range provider.Models {
			model := model
			keywords := model
			if provider.IsFreeModel(model) {
				keywords += " " + p.T("免费", "Free")
			}
			group.Models = append(group.Models, modelmenu.Entry{Value: provider.ID + "\x00" + model, Label: p.modelLabel(provider, model), Keywords: keywords,
				Icon: func(size float32) ui.Element {
					c := ui.Current()
					return providerImage(c.Theme(), provider.ModelIcon(model), size)
				},
				Badge: func() { c := ui.Current(); p.modelBadges(c.Theme(), provider, model) }})
		}
		groups = append(groups, group)
	}
	return groups
}
