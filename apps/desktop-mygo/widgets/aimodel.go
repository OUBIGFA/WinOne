package widgets

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
)

// AIProvider is what the model pickers show of a configured AI service:
// the public part of capture.ai.configuration.get, never credentials.
// Pages read it for display only; they save configurations they received
// as they were (core.Preserved), so fields not declared here are kept.
type AIProvider struct {
	Off    bool   `json:"off,omitempty"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Icon   string `json:"icon,omitempty"`
	Avatar string `json:"avatar,omitempty"`
	// Models are the enabled models, the only ones a task can use.
	Models []string `json:"models"`
	// AvailableModels and ModelNames also name models that are not
	// enabled; labels tell apart models that share a name among them all.
	AvailableModels []string                   `json:"availableModels,omitempty"`
	ModelNames      map[string]string          `json:"modelNames,omitempty"`
	ModelFree       map[string]bool            `json:"modelFree,omitempty"`
	ModelMetadata   map[string]AIModelMetadata `json:"modelMetadata,omitempty"`
	CatalogMetadata map[string]AIModelMetadata `json:"catalogMetadata,omitempty"`

	// aiPickLabels caches the labels of every model, computed once per
	// decoded provider as React kept them per provider object.
	aiPickLabels map[string]string
}

// AIModelMetadata is what a model's badges show: its credit rate, the rate
// before a discount, and the context window the vendor lists.
type AIModelMetadata struct {
	// Preserve provider-reported effort names for native task forms.
	Efforts             []string `json:"efforts,omitempty"`
	Levels              []string `json:"levels,omitempty"`
	Rate                float64  `json:"rate,omitempty"`
	RateWas             float64  `json:"rateWas,omitempty"`
	ContextWindow       *float64 `json:"contextWindow,omitempty"`
	ListedContextWindow *float64 `json:"listedContextWindow,omitempty"`
}

// AISelection refers to a provider and one of its models.
type AISelection struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// AIModelSelectOptions configure AIModelSelect.
type AIModelSelectOptions struct {
	// Env reads users' own provider pictures through the Host.
	Env       *core.Env
	Providers []AIProvider
	// Value is the task's selection; nil follows the default service.
	Value *AISelection
	// Label names the task; the pickers are named "<Label> · 供应商" and
	// "<Label> · 模型名称".
	Label string
	// InheritLabel offers following the default service under this name;
	// empty offers "选择供应商" instead.
	InheritLabel string
	// FieldLabel names the field; empty is "模型".
	FieldLabel string
	Disabled   bool
}

// aiPickInherit is the provider picker's value for following the default.
const aiPickInherit = "__inherit"

// AIModelSelect chooses the provider and model of one task in a form,
// with the shared model menu (ModelField): settings store a reference only,
// and a choice that is no longer enabled stays shown with a warning instead
// of silently switching to another provider.
//
// The menu offers following the default service (InheritLabel), "未配置"
// while the value names no provider (or, without InheritLabel, to clear
// the choice), then every provider's enabled models. Following the
// default returns nil; "未配置" returns an empty provider with
// InheritLabel and nil without.
//
// It returns the new selection and whether the user changed it.
func AIModelSelect(o AIModelSelectOptions) (*AISelection, bool) {
	value := o.Value
	var provider *AIProvider
	if value != nil {
		provider = aiPickFind(o.Providers, value.Provider)
	}
	invalid := value != nil && value.Provider != "" && (provider == nil || provider.Off || !slices.Contains(provider.Models, value.Model))

	var choices []ModelChoice
	switch {
	case o.InheritLabel != "":
		choices = append(choices, ModelChoice{Value: aiPickInherit, Label: o.InheritLabel, Icon: icons.Sparkles})
		if value != nil && value.Provider == "" {
			choices = append(choices, ModelChoice{Value: "", Label: i18n.T("ai.unconfigured"), Icon: icons.Ban})
		}
	case value != nil:
		// Choosing "未配置" clears the selection, as the provider list's
		// first entry did.
		choices = append(choices, ModelChoice{Value: "", Label: i18n.T("ai.unconfigured"), Icon: icons.Ban})
	}
	selected := ""
	switch {
	case value == nil && o.InheritLabel != "":
		selected = aiPickInherit
	case value != nil && value.Provider != "":
		selected = SelectionValue(*value)
	}

	next, changed := value, false
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		field := o.FieldLabel
		if field == "" {
			field = i18n.T("aiShared.model")
		}
		ui.Field(field, func() {
			chosen, picked := ModelField(ModelFieldOptions{
				ModelMenuOptions: ModelMenuOptions{Env: o.Env, Choices: choices, Groups: ProviderGroups(o.Providers), Selected: selected,
					Label: o.Label + " · " + i18n.T("aiShared.model"), Empty: i18n.T("aiShared.modelUnavailable")},
				Placeholder: i18n.T("aiShared.chooseModel"), Disabled: o.Disabled,
			})
			if !picked || chosen == selected {
				return
			}
			changed = true
			switch s, ok := ParseSelectionValue(chosen); {
			case ok:
				next = &s
			case chosen == "" && o.InheritLabel != "":
				next = &AISelection{}
			default:
				next = nil
			}
		}).Style(style.Width(style.Fill))
		if invalid {
			model := value.Model
			if model == "" {
				model = i18n.T("ai.unconfigured")
			}
			kit.Status(i18n.T("ai.selectionUnavailable", "model", model))
		}
	})
	return next, changed
}

const aiPickIconSize = 16

// aiPickFind returns the first provider with id, as Array.find did.
func aiPickFind(providers []AIProvider, id string) *AIProvider {
	for i := range providers {
		if providers[i].ID == id {
			return &providers[i]
		}
	}
	return nil
}

// aiPickColumn is one picker under its name, which a click on the name
// focuses; the two pickers share a row and wrap below each other when
// narrow.
func aiPickColumn(label string, fn func()) {
	ui.Field(label, fn).Style(style.Basis(200), style.Grow(1), style.Shrink(1), style.MinWidth(0))
}

// aiPickItem is one option of aiPickSelect: its value and label, and what
// shows beside the label.
type aiPickItem struct {
	value, label string
	icon         func()
	badge        func()
}

// PictureOption is one option of PictureSelect: its value and label, a
// picture before the label (a provider's or model's mark) and badges
// after it.
type PictureOption struct {
	Value, Label string
	Picture      func()
	Badge        func()
}

// PictureSelect is kit.Select for options marked by pictures rather than
// icons, as the provider pickers are. name labels it for assistive
// technology; placeholder shows while nothing is chosen. It returns
// whether the user chose another option.
func PictureSelect(selected *string, options []PictureOption, placeholder, name string, disabled bool) bool {
	items := make([]aiPickItem, len(options))
	for i, o := range options {
		items[i] = aiPickItem{value: o.Value, label: o.Label, icon: o.Picture, badge: o.Badge}
	}
	return aiPickSelect(selected, items, placeholder, name, disabled)
}

// ModelBadges returns the badges of a model of p (free, credit rate,
// context window), nil when it has none.
func ModelBadges(p *AIProvider, id string) func() { return aiPickBadges(p, id) }

// aiPickSelect is kit.Select for options whose marks are pictures, not
// icons: a provider's logo, a model family's, with badges after the label.
// The trigger shows the chosen option, the value itself when no option
// has it (a model since removed), or placeholder when empty.
func aiPickSelect(selected *string, items []aiPickItem, placeholder, name string, disabled bool) bool {
	c := ui.Current()
	t, p := c.Theme(), kit.Colors()
	before := *selected
	sel := ui.SelectBase(bindui.Value(selected))
	var current *aiPickItem
	for i := range items {
		if items[i].value == *selected {
			current = &items[i]
		}
	}

	b := sel.Trigger.Style(style.Width(style.Fill)).Style(style.MinHeight(kit.ControlHeight)).Style(style.Padding(4, 12)).Style(style.Gap(8)).Style(style.Radius(t.Radius), style.Background(style.Palette.Surface)).
		Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Style(style.Justify(style.SpaceBetween)).Style(style.Align(style.Center), style.MinWidth(0)).Label(name).Disabled(disabled)
	b.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
	if current != nil {
		b.Description(current.label)
	} else if *selected != "" {
		b.Description(*selected)
	}
	b.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {

			switch {
			case current != nil:
				if current.icon != nil {
					current.icon()
				}
				ui.Text(current.label).Style(style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				if current.badge != nil {
					current.badge()
				}
			case *selected != "":
				ui.Text(*selected).Style(style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			default:
				ui.Text(placeholder).Style(style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.TextColor(style.Palette.TextMuted))
			}
		})
		ui.Icon(icons.ChevronDown).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
	})
	alpha := float32(0.16)
	if t.Dark {
		alpha = 0.7
	}
	sel.Popup(func(panel ui.Element) {

		panel.Style(style.Margin(4, 0, 0, 0)).Style(style.Padding(4)).Style(style.Radius(kit.PanelRadius)).Style(style.Background(p.Panel), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
			Style(style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: style.RGBA(0, 0, 0, alpha)})).Style(style.MinWidth(220), style.MaxWidth(520))
		for _, item := range items {

			row := sel.Item(item.value).Style(style.Padding(8, 12)).Style(style.Gap(8)).Style(style.Radius(kit.ItemRadius), style.Align(style.Center))
			row.Style(style.Focused(style.Background(style.Palette.SurfaceHover)), style.Hover(style.Background(style.Palette.SurfaceHover)))
			chosen := item.value == *selected
			row.Children(func() {
				if item.icon != nil {
					item.icon()
				}
				label := ui.Text(item.label).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0))
				if item.badge != nil {
					item.badge()
				}

				if chosen {

					label.Style(style.FontWeight(500))
					ui.Icon(icons.Check).Style(style.FontSize(14), style.NoShrink(true))
				}
			})
		}
	})
	return *selected != before
}

// aiPickBadges returns the badges of a model, nil when it has none: free,
// its credit rate (with the rate before a discount struck through) and a
// context window of a million tokens or more that its name does not
// already state (Magpie's freeBadge, rateTag and contextTag).
func aiPickBadges(p *AIProvider, id string) func() {
	free := IsFreeModel(p, id)
	metadata := p.ModelMetadata[id]
	if report, exists := p.CatalogMetadata[id]; exists {
		metadata.Rate, metadata.RateWas = report.Rate, report.RateWas
		metadata.ListedContextWindow = report.ListedContextWindow
		if metadata.ContextWindow == nil || *metadata.ContextWindow == 0 {
			metadata.ContextWindow = report.ContextWindow
		}
	}
	rate, was := metadata.Rate, metadata.RateWas
	context := 0.0
	switch {
	case metadata.ListedContextWindow != nil:
		context = *metadata.ListedContextWindow
	case metadata.ContextWindow != nil:
		context = *metadata.ContextWindow
	}
	name := id
	if text, ok := p.ModelNames[id]; ok {
		name = text
	}
	showRate := rate > 0 || was > rate
	showContext := context >= 1e6 && !aiPickMillions.MatchString(name)
	if !free && !showRate && !showContext {
		return nil
	}
	return func() {

		if free {
			aiPickBadge("", func() { ui.Text(i18n.T("ai.free")).Style(style.SingleLine(true)) })
		}

		if showRate {
			key := "ai.modelRate"
			switch {
			case rate <= 0 && was > rate:
				key = "ai.modelFreeAfterDiscount"
			case was > rate:
				key = "ai.modelDiscountRate"
			}
			aiPickBadge(i18n.T(key, "rate", aiPickTimes(rate), "was", aiPickTimes(was)), func() {
				if was > rate {
					ui.Text(aiPickTimes(was)).Style(style.SingleLine(true), style.Strikethrough(true))
				}
				if rate > 0 {
					ui.Text(aiPickTimes(rate)).Style(style.SingleLine(true))
				}
			})
		}

		if showContext {
			millions := context / 1e6
			text := strconv.FormatFloat(millions, 'f', 1, 64)
			if millions == math.Trunc(millions) {
				text = strconv.FormatFloat(millions, 'f', 0, 64)
			}
			aiPickBadge(i18n.T("ai.modelContextTokens", "count", strconv.FormatFloat(context, 'f', -1, 64)), func() {
				ui.Text(text + "M").Style(style.SingleLine(true))
			})
		}
	}
}

var aiPickMillions = regexp.MustCompile(`\b\d+M\b`)

// aiPickBadge is kit.Badge holding several texts and an accessible description.
func aiPickBadge(tip string, fn func()) {
	b := ui.Row().Style(style.Gap(4), style.Padding(4, 8), style.Radius(kit.MicroRadius), style.Background(style.Palette.Surface), style.TextColor(style.Palette.TextMuted), style.FontSize(kit.CaptionSize()), style.NoShrink(true), style.Align(style.Center))
	if tip != "" {
		b.Description(tip)
	}
	b.Children(fn)
}

// aiPickTimes writes a rate as Magpie does: two decimals at most, "<0.01"
// below them, then "×".
func aiPickTimes(value float64) string {
	if value < 0.01 {
		return "<0.01×"
	}
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(value, 'f', 2, 64), 64)
	return strconv.FormatFloat(rounded, 'f', -1, 64) + "×"
}

var (
	aiPickFreeSuffix = regexp.MustCompile(`(?i)\s*[(（](?:free|免费)[)）]\s*$`)
	aiPickFreeWord   = regexp.MustCompile(`(?i)(^|[^a-z])free($|[^a-z])|[(（]免费[)）]`)
)

// aiPickBaseLabel is a model's display name without a "(free)" suffix,
// which the free badge shows instead.
func aiPickBaseLabel(p *AIProvider, id string) string {
	name := p.ModelNames[id]
	if name == "" {
		name = id
	}
	if trimmed := aiPickFreeSuffix.ReplaceAllString(name, ""); trimmed != "" {
		return trimmed
	}
	return name
}

// IsFreeModel reports Magpie's two positive signals that a model is free:
// the vendor's metadata, or "free" as a whole word in its ID or name.
// Unknown pricing and names such as Freedom stay unmarked.
func IsFreeModel(p *AIProvider, id string) bool {
	if p.ModelFree[id] {
		return true
	}
	return aiPickFreeWord.MatchString(id) || aiPickFreeWord.MatchString(p.ModelNames[id])
}

// ModelLabel returns how pickers name a model of p: its display name, and
// when another model of p has the same name, the part of its ID that
// tells them apart, as "GPT-5 · openai" (Magpie's modelTells).
func ModelLabel(p *AIProvider, id string) string {
	if p.aiPickLabels == nil {
		seen := map[string]bool{}
		var ids []string
		add := func(id string) {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		for _, id := range p.AvailableModels {
			add(id)
		}
		for _, id := range p.Models {
			add(id)
		}
		for id := range p.ModelNames {
			add(id)
		}
		tells := aiPickTells(ids, func(id string) string { return aiPickBaseLabel(p, id) })
		p.aiPickLabels = make(map[string]string, len(ids))
		for _, id := range ids {
			label := aiPickBaseLabel(p, id)
			if tell, ok := tells[id]; ok {
				label += " · " + tell
			}
			p.aiPickLabels[id] = label
		}
	}
	if label, ok := p.aiPickLabels[id]; ok {
		return label
	}
	return aiPickBaseLabel(p, id)
}

// aiPickTells is Magpie's modelTells (MIT, see
// apps/desktop/frontend/src/features/magpie-model-tells.js): for IDs that
// share a label, the "/" segments of each ID left after the segments all
// of them share at the start and at the end; the whole IDs when those do
// not tell them apart.
func aiPickTells(ids []string, label func(string) string) map[string]string {
	groups := map[string][]string{}
	var order []string
	for _, id := range ids {
		name := label(id)
		if id == "" || name == "" {
			continue
		}
		if _, ok := groups[name]; !ok {
			order = append(order, name)
		}
		if !slices.Contains(groups[name], id) {
			groups[name] = append(groups[name], id)
		}
	}
	out := map[string]string{}
	for _, name := range order {
		set := groups[name]
		if len(set) < 2 {
			continue
		}
		segments := make([][]string, len(set))
		for i, id := range set {
			segments[i] = strings.Split(id, "/")
		}
		first := segments[0]
		every := func(ok func(s []string) bool) bool {
			for _, s := range segments {
				if !ok(s) {
					return false
				}
			}
			return true
		}
		prefix := 0
		for every(func(s []string) bool { return len(s) > prefix && s[prefix] == first[prefix] }) {
			prefix++
		}
		suffix := 0
		for every(func(s []string) bool {
			return len(s)-suffix > prefix && s[len(s)-1-suffix] == first[len(first)-1-suffix]
		}) {
			suffix++
		}
		tells := make([]string, len(set))
		unique := map[string]bool{}
		for i, s := range segments {
			tells[i] = strings.Join(s[prefix:len(s)-suffix], "/")
			if tells[i] == "" {
				tells[i] = set[i]
			}
			unique[tells[i]] = true
		}
		if len(unique) < len(tells) {
			tells = set
		}
		for i, id := range set {
			out[id] = tells[i]
		}
	}
	return out
}
