package aiservices

import (
	"encoding/json"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
)

// Keep unfinished structured options with the provider's draft, including
// across provider and tab changes. Invalid JSON blocks Save, never discards
// the last valid value or silently saves it in place of the user's text.
type preferenceField struct {
	text, shown string
	invalid     bool
}

func (p *page) preferencesInvalid() bool {
	for _, f := range p.preferenceFields {
		if f.invalid {
			return true
		}
	}
	return false
}

func preferenceJSON[T any](p *page, key, label, hint string, value *T, locked bool) {
	if p.preferenceFields == nil {
		p.preferenceFields = map[string]*preferenceField{}
	}
	f := p.preferenceFields[key]
	if f == nil {
		b, _ := json.MarshalIndent(value, "", "  ")
		f = &preferenceField{text: string(b), shown: string(b)}
		p.preferenceFields[key] = f
	}
	if f.text != f.shown {
		f.shown = f.text
		var next T
		err := json.Unmarshal([]byte(f.text), &next)
		f.invalid = err != nil
		if err == nil {
			*value = next
		}
	}
	kit.Stack(label, hint, func() {

		bindui.Area(&f.text).Lines(2, 8).Style(style.Width(style.Fill), style.Font(kit.MonoFont)).Label(label).Disabled(locked)
		if f.invalid {
			kit.Notice(kit.Caution, "", i18n.T("ai.optionsJSONInvalid"), nil)
		}
	}).Key(key)

}

// These are views of one provider draft. Every option keeps its original
// Magpie field; ordinary structured values use controls rather than JSON.
func (e *editor) preferences(pr *provider, locked bool) {
	// These categories are views of one provider draft, not another
	// navigation layer. Switching never discards the in-progress form.
	ui.Column().Style(style.Width(style.Fill)).Disabled(e.p.locked()).Children(func() {
		kit.SubTabs(&e.preferenceTab, []string{i18n.T("aiOptions.requests"), i18n.T("aiOptions.accounts"), i18n.T("aiOptions.billing"), i18n.T("aiOptions.compatibility"), i18n.T("aiComplete.discovery"), i18n.T("aiComplete.service")}, nil)
	})
	ui.Column().Style(style.Width(style.Fill), style.Gap(kit.GroupGap)).Children(func() {
		switch e.preferenceTab {
		case 0:
			if pr.AuthMode == "api-key" {
				kit.Section(nil, i18n.T("aiExperience.connection"), "", func() { e.connection(pr, locked) })
			}
			e.headersView(pr, locked)
			e.requestPreferences(pr, locked)
		case 1:
			if pr.AuthMode == "account" {
				kit.Panel(func() { e.limitRest(pr, locked) })
				if pr.Agent == "claude" {
					e.claudeModeView(locked)
				}
				if pr.Agent == "codex" {
					e.codexClientView(locked)
				}
				if e.account != nil {
					e.account.maintenanceView(pr, locked)
				}
			}
			e.accountPreferences(pr, locked)
		case 2:
			e.planView(pr, locked)
			e.billingPreferences(pr, locked)
		case 3:
			e.compatibilityPreferences(pr, locked)
		case 4:
			e.modelDiscoveryPreferences(pr, locked)
		case 5:
			e.avatarView(pr, locked)
			e.servicePreferences(pr, locked)
			e.providerKeysView(pr, locked)
		}
	})
}

func (e *editor) requestPreferences(pr *provider, locked bool) {
	s := &pr.ProviderPreferences
	kit.Group(nil, i18n.T("aiOptions.transport"), "", func() {
		kit.Stack("", "", func() { e.proxyPreference("provider", &s.Proxy, locked) })
		choiceRow(i18n.T("ai.authHeader"), "", &s.AuthHeader, options("", i18n.T("ai.automatic"), "x-api-key", "x-api-key", "bearer", "Authorization: Bearer"), locked)
		kit.Toggle(&s.InsecureTLS, i18n.T("ai.insecureTLS"), kit.Visible(i18n.T("ai.insecureTLSHint"))).Disabled(locked)
		if pr.AuthMode == "api-key" && (pr.Protocol == "responses" || s.Endpoints != nil && s.Endpoints.Responses != "") {
			choiceRow(nativeT("socket"), i18n.T("aiSync.socketHint"), &s.Socket, options("", i18n.T("aiOptions.default"), "off", nativeT("socketOff"), "auto", i18n.T("ai.automatic"), "on", nativeT("socketOn")), locked)
		}
		wait := float64(s.Patience)
		numberRow(i18n.T("ai.providerPatience"), &wait, -1, 240, true, "", locked, func(v *float64) { s.Patience = int(value(v)) })
	})
	kit.Group(nil, i18n.T("aiSync.maxImages"), i18n.T("aiSync.maxImagesHint"), func() {

		for _, id := range sortedKeys(s.MaxImages) {
			ui.Row().Key(id).Style(style.Width(style.Fill), style.Padding(8, kit.RowPadX), style.Gap(8), style.Align(style.Center)).Children(func() {
				n := s.MaxImages[id]
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					if nativeInt(id, &n, 0, 1000, locked) {
						s.MaxImages[id] = n
					}
				})
				kit.IconButton(icons.Trash2, i18n.T("common.delete")+" "+id).Disabled(locked).OnClick(bindui.Action(func() {
					delete(s.MaxImages, id)
				}))
			})
		}
		kit.Stack("", "", func() {
			id := e.fields.get("newImageLimit")
			ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				kit.TextInput(&id.text).Style(style.Grow(1), style.MinWidth(0)).Placeholder("*").Label(i18n.T("aiSync.imageLimitModel")).Disabled(locked)

				kit.Button(i18n.T("aiSync.addImageLimit"), icons.Plus, false).Disabled(locked || strings.TrimSpace(id.text) == "").OnClick(bindui.Action(func() {
					if s.MaxImages == nil {
						s.MaxImages = map[string]int{}
					}
					name := strings.TrimSpace(id.text)
					if _, exists := s.MaxImages[name]; !exists {
						s.MaxImages[name] = 0
					}
					id.text = ""
				}))
			})
		})
	})
	kit.Group(nil, i18n.T("aiOptions.response"), "", func() {
		kit.Stack(i18n.T("ai.passHeaders"), i18n.T("ai.passHeadersHint"), func() { e.preferenceList("passHeaders", i18n.T("ai.passHeaders"), &s.PassHeaders, locked) })
		kit.Stack(i18n.T("ai.replyHeaders"), i18n.T("ai.passHeadersHint"), func() { e.preferenceList("replyHeaders", i18n.T("ai.replyHeaders"), &s.ReplyHeaders, locked) })
	})
	kit.Group(nil, i18n.T("aiComplete.fallback"), i18n.T("aiComplete.fallbackHint"), func() {
		kit.Stack("", "", func() { e.preferenceList("fallback", i18n.T("aiComplete.fallback"), &s.Fallback, locked) })
	})
	if pr.AuthMode == "api-key" {
		e.connectionOptions(pr, locked)
	}
}

func (e *editor) preferenceList(key, label string, values *[]string, locked bool) {
	f := e.fields.get("preferences:" + key)
	if text, changed := f.sync(strings.Join(*values, "\n")); changed {
		var next []string
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				next = append(next, line)
			}
		}
		*values = unique(next)
	}

	bindui.Area(&f.text).Lines(2, 5).Style(style.Width(style.Fill)).Label(label).Disabled(locked)
}

func (e *editor) proxyPreference(key string, value *string, locked bool) {
	mode := ""
	if *value == "direct" {
		mode = "direct"
	} else if *value != "" {
		mode = "custom"
	}
	// Custom with an empty address is an editing state. Keep it until the
	// stored value changes externally (Save/Undo); otherwise Direct would
	// replace the user's new selection on the next frame.
	type proxyDraft struct{ mode, shown string }

	state := bindui.Draft("proxy-mode", func() proxyDraft { return proxyDraft{mode, *value} })
	if state.shown != *value {
		state.mode = mode
	}
	label := i18n.T("ai.providerProxy")
	if key != "provider" {
		label = i18n.T("ai.accountProxies")
	}
	if nativeSelect(label, &state.mode, options("", i18n.T("aiOptions.default"), "direct", i18n.T("aiOptions.direct"), "custom", i18n.T("aiOptions.customProxy")), locked) {
		if state.mode != "custom" {
			*value = state.mode
		} else if *value == "direct" {
			*value = ""
		}
	}
	if state.mode == "custom" {
		f := e.fields.get("proxy:" + key)
		current := *value
		if current == "direct" {
			current = ""
		}
		if text, changed := f.sync(current); changed {
			*value = text
		}
		kit.TextInput(&f.text).Style(style.Width(style.Fill)).Placeholder("http://127.0.0.1:7890").Label(i18n.T("aiOptions.proxyAddress")).Disabled(locked)
	}
	state.shown = *value
	e.proxyProbeView(key, *value, locked)
}

func (e *editor) compatibilityPreferences(pr *provider, locked bool) {
	s := &pr.ProviderPreferences
	kit.Panel(func() {
		kit.Toggle(&pr.AdditionalTools, i18n.T("ai.additionalTools"), i18n.T("ai.additionalToolsHint")).Disabled(locked)
		kit.Toggle(&s.AdditionalToolsOff, i18n.T("ai.additionalToolsOff"), "").Disabled(locked)
		kit.Toggle(&s.NativeCompaction, i18n.T("aiComplete.nativeCompaction"), i18n.T("aiComplete.nativeCompactionHint")).Disabled(locked)
		kit.Toggle(&s.PinUpstream, i18n.T("aiComplete.pinUpstream"), i18n.T("aiComplete.pinUpstreamHint")).Disabled(locked)
		if pr.Agent == "antigravity" {
			kit.Toggle(&s.PromptAsWritten, i18n.T("ai.promptAsWritten"), "").Disabled(locked)
		}
		kit.Toggle(&s.CodexAsSent, i18n.T("ai.codexAsSent"), "").Disabled(locked)
		if pr.AuthMode == "api-key" {
			kit.Toggle(&s.HTTP1, nativeT("http1"), nativeT("http1Hint")).Disabled(locked)
			kit.Toggle(&s.ImageFilesOff, nativeT("inlineImages"), nativeT("inlineImagesHint")).Disabled(locked)
			kit.Toggle(&s.PassErrors, nativeT("passErrors"), nativeT("passErrorsHint")).Disabled(locked)
			ownAgent := !s.MagpieUserAgent

			kit.Toggle(&ownAgent, nativeT("passUserAgent"), nativeT("passUserAgentHint")).Disabled(locked).OnChange(bindui.Action(func() {
				s.MagpieUserAgent = !ownAgent
			}))
			kit.Toggle(&s.KeepSelf, nativeT("keepSelf"), nativeT("keepSelfHint")).Disabled(locked)
		}
		kit.Toggle(&s.UseFirst, nativeT("useFirst"), nativeT("useFirstHint")).Disabled(locked)
		kit.Toggle(&s.NoStandIn, nativeT("noStandIn"), nativeT("noStandInHint")).Disabled(locked)
	})
	kit.Group(nil, i18n.T("ai.extraBody"), i18n.T("ai.extraBodyHint"), func() { preferenceJSON(e.p, pr.ID+":extraBody", "", "", &s.ExtraBody, locked) })
}
