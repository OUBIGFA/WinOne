package aiservices

import (
	"net/url"
	"strings"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
)

// language is the page's language for presets' notes: "zh" or "en".
func language() string {
	if strings.HasPrefix(i18n.Locale(), "zh") {
		return "zh"
	}
	return "en"
}

// Include decision services too: they are valid provider endpoints even
// though they use a protocol other than the usual response APIs.
func offeredPresets(presets []servicePreset, search string) []servicePreset {
	lang := language()
	query := strings.ToLower(strings.TrimSpace(search))
	var out []servicePreset
	for _, preset := range presets {
		inLanguage := len(preset.Langs) == 0
		for _, l := range preset.Langs {
			inLanguage = inLanguage || l == lang || l == i18n.Locale()
		}
		inference := preset.Chat != "" || preset.Responses != "" || preset.Anthropic != "" || preset.Gemini != "" || preset.Decide != "" || preset.Endpoint != ""
		if inLanguage && inference && strings.Contains(strings.ToLower(preset.Name+" "+preset.ID), query) {
			out = append(out, preset)
		}
	}
	return out
}

// presetPicker chooses a known service to add.
func (p *page) presetPicker() {
	if !p.choosingPreset {
		return
	}

	kit.Dialog(&p.choosingPreset, kit.DialogOptions{Title: i18n.T("ai.choosePreset"), Cancel: i18n.T("common.cancel"), Width: 560,
		Header: func() {
			kit.Help(i18n.T("aiExperience.presetsHint"))
			kit.TextInput(&p.presetSearch).Style(s.Width(s.Fill)).Placeholder(i18n.T("ai.searchProviders")).Label(i18n.T("ai.searchProviders")).AutoFocus()
		},
		Body: func() {
			if p.catalog.err != "" {
				kit.Notice(kit.Failure, "", p.catalog.err, func() {

					kit.Button(i18n.T("common.retry"), icons.RefreshCw, false).OnClick(bindui.Action(func() {
						p.catalog.err = ""
						p.loadCatalog()
					}))
				})
			}
			if p.catalog.busy {
				kit.Status(i18n.T("capture.loading"))
				return
			}
			entries := offeredPresets(p.catalog.presets, p.presetSearch)
			lang := language()
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for _, preset := range entries {
					preset := preset
					ui.Column().Key(preset.ID).Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						b := ui.ButtonBase().Style(s.Width(s.Fill), s.MinHeight(52), s.Padding(12, 12), s.Gap(12), s.Radius(kit.ItemRadius), s.Align(s.Center), s.Justify(s.Start)).Label(preset.Name)

						b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))

						b.OnClick(bindui.Action(func() {
							p.addPreset(preset)
							p.choosingPreset = false
						}))
						b.Children(func() {
							widgets.ProviderIcon(p.env, preset.Icon, 20)
							ui.Text(preset.Name).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
							if preset.Sponsored {
								kit.Caption(i18n.T("ai.magpiePartner"))
							}
							ui.Icon(icons.ChevronRight).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
						})
						if preset.Sponsored && (preset.Website != "" || preset.KeysURL != "") {
							ui.Row().Style(s.Gap(12), s.Wrap(true), s.Padding(0, 12, 4, 44)).Children(func() {
								if preset.Website != "" {
									host := preset.SiteHost
									if host == "" {
										if u, err := url.Parse(preset.Website); err == nil {
											host = u.Hostname()
										}
									}
									ui.Link(host, preset.Website).Style(s.FontSize(kit.HelpSize()))
								}
								if preset.KeysURL != "" {
									ui.Link(i18n.T("ai.openKeys"), preset.KeysURL).Style(s.FontSize(kit.HelpSize()))
								}
							})
						}
						note := preset.Note
						if preset.Sponsored {
							note = preset.Notes[lang]
							if note == "" {
								note = preset.Notes["en"]
							}
						}
						if note != "" {
							kit.Help(note).Style(s.Padding(0, 12, 12, 44))
						}
					})
				}
				if len(entries) == 0 && p.catalog.err == "" {
					kit.Help(i18n.T("ai.noMatchingServices"))
				}
			})
		}})
}

// agentPicker chooses the account type before an account connection is
// added. Closing it adds nothing, so no empty connection is left and no
// sign-in starts on its own.
func (p *page) agentPicker() {
	if !p.choosingAgent {
		return
	}

	kit.Dialog(&p.choosingAgent, kit.DialogOptions{Title: i18n.T("ai.chooseAgent"),
		Cancel: i18n.T("common.cancel"), Width: 560, Header: func() {
			kit.Help(i18n.T("ai.chooseAgentHint"))
			kit.TextInput(&p.agentSearch).Style(s.Width(s.Fill)).Placeholder(i18n.T("ai.searchAgents")).Label(i18n.T("ai.searchAgents")).AutoFocus()
		}, Body: func() {
			query := strings.ToLower(strings.TrimSpace(p.agentSearch))
			shown := 0
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for _, a := range p.catalog.agents {
					if !strings.Contains(strings.ToLower(a.Name+" "+a.ID), query) {
						continue
					}
					shown++
					a := a
					b := ui.ButtonBase().Key(a.ID).Style(s.Width(s.Fill), s.MinHeight(52), s.Padding(12, 12), s.Gap(12), s.Radius(kit.ItemRadius), s.Align(s.Center)).Label(a.Name)

					b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))

					b.OnClick(bindui.Action(func() {
						p.add(&a)
						p.choosingAgent = false
						// The next step is signing in: bring it into view.
						p.focusAccount = true
					}))
					b.Children(func() {
						widgets.ProviderIcon(p.env, a.Icon, 20)
						ui.Text(a.Name).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
						ui.Icon(icons.ChevronRight).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					})
				}
			})
			if shown == 0 {
				kit.Status(i18n.T("ai.noMatchingAgents"))
			}
		}})
}
