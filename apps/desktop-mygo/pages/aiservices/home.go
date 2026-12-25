package aiservices

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/bindui"
)

func homeT(key string) string { return i18n.T("aiHome." + key) }

func (p *page) homeView() {
	if p.draft == nil {
		return
	}
	// Home holds the everyday model and result behavior. Connections remain
	// directly reachable through the provider tabs and the compact preview.
	ui.Column().Style(style.Width(style.Fill), style.Gap(kit.GroupGap)).Children(func() {
		p.quickStart()
		p.defaultModelView()
		p.responseBehaviorView()
		kit.Group(nil, i18n.T("aiUpdate.runtime"), "", func() {
			s := p.draft.Value.settings()
			kit.Toggle(&s.HideRequestText, i18n.T("aiUpdate.hideText"), i18n.T("aiUpdate.hideTextHint")).Disabled(p.locked())
			kit.Stack(i18n.T("aiUpdate.timeZone"), i18n.T("aiUpdate.timeZoneHint"), func() {
				kit.TextInput(&s.TimeZone).Style(style.Width(style.Fill)).Placeholder("Asia/Shanghai").Label(i18n.T("aiUpdate.timeZone")).Disabled(p.locked())
			})
		})
	})
}

// quickStart guides a first setup through the three things every AI
// feature needs: a provider, its enabled models and the everyday model.
// It reads the draft, so a step turns done as the user makes it, and it
// leaves the page once all three are done. Each step's action opens the
// existing tab or picker; the guide adds no settings of its own.
func (p *page) quickStart() {
	d := &p.draft.Value
	var first, withModels *provider
	for i := range d.Providers {
		pr := &d.Providers[i].Value
		if first == nil {
			first = pr
		}
		if withModels == nil && len(pr.Models) > 0 && !pr.Off {
			withModels = pr
		}
	}
	// A saved identifier is not a usable default when its model was
	// removed or the provider was disabled. Keep the recovery step visible.
	selection := d.Tasks["default"]
	selectedProvider := d.find(selection.Provider)
	chosen := selectedProvider != nil && !selectedProvider.Off && slices.Contains(selectedProvider.Models, selection.Model)
	steps := []bool{first != nil, withModels != nil, chosen}
	current := len(steps)
	for i, done := range steps {
		if !done {
			current = i
			break
		}
	}
	if current == len(steps) {
		return
	}
	locked := p.locked()
	full := len(d.Providers) >= maxProviders
	// The current step's first action is the page's primary action.
	action := func(step int, label string, icon *ui.SVG, disabled bool) ui.Element {
		if step == current {

			return kit.PrimaryButton(label, icon, false).Disabled(locked || disabled)
		}

		return kit.Button(label, icon, false).Disabled(locked || disabled)
	}
	kit.Group(nil, homeT("startTitle"), "", func() {
		setupStep(1, steps[0], homeT("stepProvider"), homeT("stepProviderHint"), func() {
			action(0, i18n.T("ai.addPreset"), icons.PlugZap, full).OnClick(bindui.Action(func() {
				p.switchTab(tabCustom)
				p.presetSearch, p.choosingPreset = "", true
				p.loadCatalog()
			}))

			kit.Button(homeT("signIn"), icons.UserRound, false).Disabled(locked || full).OnClick(bindui.Action(func() {
				p.switchTab(tabAccounts)
				p.agentSearch, p.choosingAgent = "", true
				p.loadCatalog()
			}))
		})
		setupStep(2, steps[1], homeT("stepModels"), homeT("stepModelsHint"), func() {
			if first == nil {
				return
			}
			action(1, homeT("openModels"), icons.ListChecks, false).OnClick(bindui.Action(func() {
				p.openProvider(first.ID)
			}))
		})
		setupStep(3, steps[2], homeT("stepDefault"), homeT("stepDefaultHint"), nil)
	})
}

// setupStep is a row of the quick start: its number, or a check once
// done, its task and the action that does it.
func setupStep(n int, done bool, title, help string, actions func()) {
	palette := kit.Colors()
	ui.Row().Key(n).Style(style.Width(style.Fill), style.MinHeight(kit.RowMinHeight), style.Padding(kit.RowPadY, kit.RowPadX), style.GapX(24), style.GapY(8), style.Align(style.Center), style.AlignContent(style.Center), style.Wrap(true)).Children(func() {
		ui.Row().Style(style.Basis(260), style.Grow(1), style.Shrink(1), style.Gap(12), style.Align(style.Start)).Children(func() {
			mark := ui.Row().Style(style.Width(24), style.Height(24), style.Radius(kit.PillRadius), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center))
			if done {

				mark.Style(style.Background(palette.SuccessSoft)).Children(func() {
					ui.Icon(icons.Check).Style(style.FontSize(14), style.TextColor(style.Palette.Success))
				})
			} else {

				mark.Style(style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(palette.Hairline)).Children(func() {
					ui.Text(kit.Itoa(n)).Style(style.FontSize(kit.CaptionSize()), style.TextColor(style.Palette.TextMuted))
				})
			}
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				label := kit.Label(title)
				if done {

					label.Style(style.TextColor(style.Palette.TextMuted))
				}
				kit.Help(help)
			})
		})

		if actions != nil && !done {
			ui.Row().Style(style.NoShrink(true), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(actions)
		}
	})
}
