package aiservices

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/internal/ai"
	"winone/modules/nativeui/bindui"
)

// Keep the primary address compatible with existing saved configurations.
// Additional endpoints become an explicit set only after the user's edit.
func (e *editor) endpointPreferences(pr *provider, locked bool) {
	// Padding keeps the disclosure clear of the panel's edge, as its rows are.
	ui.Column().Style(style.Width(style.Fill), style.Padding(8, 8)).Children(func() {

		ui.Collapsible(i18n.T("aiComplete.endpoints"), bindui.Value(&e.endpointsOpen), func() {
			kit.Help(i18n.T("aiComplete.endpointsHint"))
			current := ai.ProviderEndpoints{}
			if pr.Endpoints != nil {
				current = *pr.Endpoints
			} else if preset := e.p.catalog.preset(pr.Preset); preset != nil {
				v := preset.endpoints
				for _, region := range preset.Regions {
					if region.ID == pr.PresetRegion {
						v = region.endpoints
					}
				}
				current = ai.ProviderEndpoints{Chat: v.Chat, Responses: v.Responses, Anthropic: v.Anthropic, Gemini: v.Gemini, Decide: v.Decide}
				// An edited primary URL intentionally stops inheriting preset URLs.
				if v.of(pr.Protocol) != pr.BaseURL {
					current = ai.ProviderEndpoints{}
				}
			}
			for _, row := range []struct {
				key, label string
				value      *string
			}{
				{"chat", "OpenAI Chat Completions", &current.Chat}, {"responses", "OpenAI Responses", &current.Responses},
				{"anthropic", "Anthropic Messages", &current.Anthropic}, {"gemini", "Google Gemini", &current.Gemini}, {"decide", "System One Decide", &current.Decide},
			} {
				if row.key == pr.Protocol {
					*row.value = pr.BaseURL
					continue
				}
				f := e.fields.get("endpoint:" + row.key)
				if text, changed := f.sync(*row.value); changed {
					*row.value = text
					copy := current
					pr.Endpoints = &copy
				}
				kit.Stack(row.label, "", func() {
					kit.TextInput(&f.text).Style(style.Width(style.Fill)).Label(row.label + " URL").Disabled(locked)
				})
			}
		})
	})
}

func (e *editor) modelDiscoveryPreferences(pr *provider, locked bool) {
	s := &pr.ProviderPreferences
	kit.Group(nil, i18n.T("aiComplete.discovery"), "", func() {
		if pr.ModelRefreshError != "" {
			kit.Notice(kit.Caution, "", completeT("modelRefreshFailure"), nil)
		}
		if !pr.ModelRefreshAt.IsZero() {
			kit.Help(i18n.T("aiComplete.modelRefreshTime", "time", pr.ModelRefreshAt.Local().Format("2006-01-02 15:04")))
		}
		fetch := !s.ListOff

		kit.Toggle(&fetch, i18n.T("aiComplete.fetchList"), i18n.T("aiComplete.fetchListHint")).Disabled(locked).OnChange(bindui.Action(func() {
			s.ListOff = !fetch
		}))
		if pr.AuthMode == "account" {
			kit.Help(completeT("accountRefreshHint"))
		} else {
			kit.Stack("", "", func() { nativeText(i18n.T("aiComplete.modelsURL"), &s.ModelsURL, locked || s.ListOff) })
			kit.Stack("", i18n.T("aiComplete.refreshEveryHint"), func() { nativeText(i18n.T("aiComplete.refreshEvery"), &s.RefreshEvery, locked || s.ListOff) })
		}
		kit.Stack(i18n.T("aiComplete.autoInclude"), i18n.T("aiComplete.autoIncludeHint"), func() {
			before := append([]string{}, s.AutoInclude...)
			e.preferenceList("autoInclude", i18n.T("aiComplete.autoInclude"), &s.AutoInclude, locked || s.ListOff)
			if !slices.Equal(before, s.AutoInclude) {
				pr.Models = ai.IncludeDiscovered(pr.Models, nil, pr.available(), s.AutoInclude)
			}
		})
		kit.Toggle(&s.Unlisted, i18n.T("aiComplete.unlisted"), i18n.T("aiComplete.unlistedHint")).Disabled(locked)
		kit.Toggle(&s.UpstreamProviders, nativeT("upstreamProviders"), nativeT("upstreamProvidersHint")).Disabled(locked || pr.AuthMode != "api-key")
	})
	kit.Group(nil, i18n.T("aiComplete.modelCatalog"), "", func() {
		kit.Stack("", "", func() {
			nativeText(i18n.T("aiComplete.family"), &s.Family, locked)
			nativeText(i18n.T("aiComplete.catalog"), &s.Catalog, locked)
		})
		kit.Stack("", completeT("contextRulesHint"), func() {

			for _, id := range sortedKeys(s.Contexts) {
				ui.Row().Key(id).Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
					v := s.Contexts[id]
					ui.Column().Style(style.Grow(1)).Children(func() {
						if nativeInt(id, &v, 0, 100000000, locked) {
							s.Contexts[id] = v
						}
					})
					kit.IconButton(icons.Trash2, i18n.T("common.delete")+" "+id).Disabled(locked).OnClick(bindui.Action(func() {
						delete(s.Contexts, id)
					}))
				})
			}
			newRule := e.fields.get("newContextRule")
			ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				kit.TextInput(&newRule.text).Style(style.Grow(1), style.MinWidth(0)).Label(completeT("contextRule")).Placeholder("*").Disabled(locked)

				kit.Button(completeT("addContextRule"), icons.Plus, false).Disabled(locked || newRule.text == "").OnClick(bindui.Action(func() {
					if s.Contexts == nil {
						s.Contexts = map[string]int{}
					}
					s.Contexts[newRule.text] = 128000
					newRule.text = ""
				}))
			})
		})
		kit.Stack(i18n.T("aiComplete.hiddenDrawers"), "", func() {
			e.preferenceList("hiddenDrawers", i18n.T("aiComplete.hiddenDrawers"), &s.HiddenDrawers, locked)
		})
		kit.Stack(i18n.T("aiComplete.hiddenVideomakers"), "", func() {
			e.preferenceList("hiddenVideomakers", i18n.T("aiComplete.hiddenVideomakers"), &s.HiddenVideomakers, locked)
		})
	})
}

func (e *editor) servicePreferences(pr *provider, locked bool) {
	s := &pr.ProviderPreferences
	if pr.Preset == "remote-magpie" {
		kit.Group(nil, i18n.T("aiUpdate.addresses"), i18n.T("aiUpdate.addressesHint"), func() {
			kit.Stack("", "", func() { e.preferenceList("addresses", i18n.T("aiUpdate.addresses"), &s.Addresses, locked) })
		})
	}
	kit.Group(nil, completeT("serviceLinks"), "", func() {
		kit.Stack("", "", func() {
			nativeText(completeT("website"), &s.Website, locked)
			nativeText(completeT("keysURL"), &s.KeysURL, locked)
		})
	})

	if pr.AuthMode == "api-key" {
		kit.Group(nil, i18n.T("aiComplete.serviceCredentials"), i18n.T("aiComplete.serviceCredentialsHint"), func() {
			for _, field := range []struct {
				key   string
				value **string
				has   bool
			}{
				{"balanceToken", &s.BalanceToken, s.HasBalanceToken}, {"accessKeyID", &s.AccessKeyID, s.HasAccessKeyID}, {"secretAccessKey", &s.SecretAccessKey, s.HasSecretAccessKey}, {"sessionToken", &s.SessionToken, s.HasSessionToken},
			} {
				label := i18n.T("aiComplete." + field.key)
				kit.Stack(label, "", func() {
					f := e.fields.get("serviceCredential:" + field.key)
					current := ""
					if *field.value != nil {
						current = **field.value
					}
					if text, changed := f.sync(current); changed {
						*field.value = new(text)
					}
					placeholder := "ai.keyPlaceholder"
					if field.has {
						placeholder = "ai.keySaved"
					}
					ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
						kit.TextInput(&f.text).Password(true).Style(style.Grow(1), style.MinWidth(0)).Label(label).Placeholder(i18n.T(placeholder)).Disabled(locked)

						kit.IconButton(icons.Trash2, i18n.T("aiComplete.clearCredential", "name", label)).Disabled(locked).OnClick(bindui.Action(func() {
							*field.value = new("")
							f.text, f.shown = "", ""
						}))
					})
				}).Key(field.key)

			}
		})
	}
	kit.Group(nil, i18n.T("aiComplete.balanceService"), i18n.T("aiComplete.balanceServiceHint"), func() {
		kit.Stack("", "", func() {
			nativeText(i18n.T("aiComplete.balanceURL"), &s.BalanceURL, locked)
			nativeText(i18n.T("aiComplete.balancePath"), &s.BalancePath, locked)
		})
		choiceRow(i18n.T("aiComplete.balanceMethod"), "", &s.BalanceMethod, options("", "GET", "POST", "POST"), locked)
		kit.Toggle(&s.NoBalanceProbe, nativeT("noBalanceProbe"), nativeT("noBalanceProbeHint")).Disabled(locked)
	})
	if pr.Preset == "google-vertex" {
		kit.Group(nil, "Google Vertex AI", "", func() {
			v := ai.Vertex{}
			if s.Vertex != nil {
				v = *s.Vertex
			}
			before := v
			kit.Stack("", "", func() {
				nativeText(i18n.T("aiComplete.cloudProject"), &v.Project, locked)
				nativeText(i18n.T("aiComplete.location"), &v.Location, locked)
				nativeText(i18n.T("aiComplete.credentialsFile"), &v.Credentials, locked)
				nativeText(i18n.T("aiComplete.impersonate"), &v.Impersonate, locked)
			})
			if v != before {
				s.Vertex = &v
			}
		})
	}
	kit.Group(nil, i18n.T("aiComplete.zhipuTeam"), "", func() {
		v := ai.ZhipuTeam{}
		if s.ZhipuTeam != nil {
			v = *s.ZhipuTeam
		}
		before := v
		kit.Stack("", "", func() {
			nativeText(i18n.T("aiComplete.organization"), &v.Org, locked)
			nativeText(i18n.T("aiComplete.cloudProject"), &v.Project, locked)
		})
		if v != before {
			s.ZhipuTeam = &v
		}
	})
}
