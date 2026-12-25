package aiservices

import (
	"regexp"
	"slices"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
)

// editor is the state of the provider the custom or accounts tab shows,
// beyond the draft: the name being typed, revealed keys, header rows, the
// picture's choices, the model list and the sign-in. React kept these in
// components keyed by the provider, so another provider starts afresh;
// the editor is made again when the provider (or its account type)
// changes.
type editor struct {
	p   *page
	key string
	id  string

	renaming     bool
	renameOrigin string
	renameFocus  bool

	gen          int // the page's savedGen the rows were read at
	fields       fields
	proxyProbes  map[string]*proxyProbePanel
	keyRows      map[string]*keyRow
	keyRests     keyRestPanel
	providerKeys providerKeysPanel
	plan         planPanel
	headers      []*headerRow
	avatar       avatarState
	models       *modelsPanel
	account      *accountPanel
	// Connection setup is secondary after a provider has models. New
	// providers open it immediately; switching views keeps the same draft.
	connectionOpen       bool
	setupFirst           bool
	optionsOpen          bool
	preferenceTab        int
	preferenceAccount    string
	newPreferenceAccount string
	newCapWindow         string
	claudeMode           claudeModePanel
	claudeModeDetails    bool
	endpointsOpen        bool
	serverCertificate    *serverCertificate
	certificateSource    string
	bulkKeysOpen         bool
	bulkKeysText         string
	bulkKeysBusy         bool
	bulkKeysError        string
	closed               bool
}

func newEditor(p *page, pr *provider, key string) *editor {
	e := &editor{p: p, key: key, keyRows: map[string]*keyRow{}, fields: fields{}}
	if pr == nil {
		return e
	}
	e.id = pr.ID
	e.connectionOpen = p.saved == nil || p.saved.Value.find(pr.ID) == nil || len(pr.available()) == 0 || (pr.AuthMode == "api-key" && strings.TrimSpace(pr.BaseURL) == "")
	e.setupFirst = e.connectionOpen
	e.renaming = pr.Name == ""
	e.renameFocus = e.renaming
	e.reset(pr)
	e.models = newModelsPanel(p, pr)
	if pr.AuthMode == "account" {
		e.account = newAccountPanel(p, pr)
	}
	return e
}

// reset rereads what the saved configuration replaced: typed header rows,
// revealed keys.
func (e *editor) reset(pr *provider) {
	e.keyRests.api.close()
	e.keyRests = keyRestPanel{}
	e.providerKeys.api.close()
	e.providerKeys = providerKeysPanel{}
	e.gen = e.p.savedGen
	for _, row := range e.keyRows {
		row.read++
	}
	e.keyRows = map[string]*keyRow{}
	e.headers = nil
	for _, row := range headerRows(pr.Headers) {
		row := row
		e.headers = append(e.headers, &row)
	}
}

func (e *editor) Close() {
	e.plan.read++
	if e.plan.auth != nil {
		e.plan.auth.Close()
	}
	e.keyRests.api.close()
	e.providerKeys.api.close()
	e.closed = true
	e.claudeMode.api.close()
	for _, row := range e.keyRows {
		row.read++
	}
	if e.account != nil {
		e.account.Close()
	}
	if e.models != nil {
		e.models.Close()
	}
}

// providersView is the custom or accounts tab: the toolbar choosing,
// naming and adding providers, and the chosen provider's settings.
func (p *page) providersView() {
	if p.draft == nil {
		return
	}
	pr := p.current()
	key := ""
	if pr != nil {
		key = pr.ID + ":" + pr.Agent + ":" + pr.AgentBackend
	}
	if p.editor == nil || p.editor.key != key {
		if p.editor != nil {
			p.editor.Close()
		}
		p.editor = newEditor(p, pr, key)
	}
	e := p.editor
	if pr != nil && e.gen != p.savedGen {
		e.reset(pr)
	}
	accounts := p.tab == tabAccounts
	locked := p.locked()
	full := len(p.draft.Value.Providers) >= maxProviders
	addAccount := func() { p.agentSearch, p.choosingAgent = "", true }
	addPreset := func() {
		p.presetSearch, p.choosingPreset = "", true
		p.loadCatalog()
	}
	if len(p.sectionProviders()) == 0 {
		// An empty tab teaches its first step instead of a bare toolbar:
		// the easiest way in is the primary action.
		if accounts && p.catalog.busy {
			return
		}
		kit.Panel(func() {
			title := "emptyCustom"
			hint := "ai.noServices"
			if accounts {
				title, hint = "emptyAccounts", "ai.noAccounts"
			}
			kit.Empty(nil, homeT(title), i18n.T(hint), func() {
				if accounts {
					kit.PrimaryButton(i18n.T("ai.addAccountProvider"), icons.Plus, false).
						Disabled(locked || full || len(p.catalog.agents) == 0).OnClick(bindui.Action(func() {
						addAccount()
					}))
					return
				}
				kit.PrimaryButton(i18n.T("ai.addPreset"), icons.PlugZap, false).Disabled(locked || full).OnClick(bindui.Action(func() {
					addPreset()
				}))
				kit.Button(homeT("addManually"), icons.Plus, false).Disabled(locked || full).OnClick(bindui.Action(func() {
					p.add(nil)
				}))
			})
		})
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(20)).Children(func() {
		var old *provider
		if pr != nil && p.saved != nil {
			old = p.saved.Value.find(pr.ID)
		}
		pal := kit.Colors()
		// Keep provider selection and its actions in one wrapping toolbar panel.
		// Grouping controls inside a shared Panel aligns them to the 16 DIP page
		// grid and centers every control on a single horizontal baseline.
		kit.Panel(func() {
			ui.Row().Style(style.Width(style.Fill), style.Padding(12, kit.RowPadX), style.GapX(12), style.GapY(8), style.Wrap(true), style.Align(style.Center)).Children(func() {

				if pr != nil {
					ui.Column().Style(style.Basis(220), style.Grow(1), style.MinWidth(0)).Children(func() { e.nameField(pr, locked) })

					ui.Box().Style(style.Width(1), style.Height(20), style.Background(pal.Hairline), style.NoShrink(true))
					enabled := !pr.Off
					ui.Row().Style(style.MinHeight(kit.ControlHeight), style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
						kit.Help(i18n.T("aiExperience.enabled")).Style(style.SingleLine(true))
						kit.Switch(&enabled).Label(completeT("providerEnabled")).Description(completeT("providerEnabledHint")).Disabled(locked)
					})
					pr.Off = !enabled

					ui.Box().Style(style.Width(1), style.Height(20), style.Background(pal.Hairline), style.NoShrink(true))
				}
				if !e.optionsOpen {

					kit.GhostButton(i18n.T("aiBulkProviders.open"), icons.ListChecks, false).Disabled(locked).OnClick(bindui.Action(func() {
						p.bulkProvidersOpen = true
					}))
					kit.Button(i18n.T("aiExperience.add"), icons.Plus, false).Disabled(locked || full || (accounts && len(p.catalog.agents) == 0)).OnClick(bindui.Action(func() {
						if accounts {
							addAccount()
						} else {
							p.add(nil)
						}
					}))

					if !accounts {
						kit.Button(i18n.T("aiExperience.presets"), icons.PlugZap, false).Disabled(locked || full).OnClick(bindui.Action(func() {
							addPreset()
						}))
					}
				}
				if pr != nil {
					label, icon := "aiExperience.settings", icons.Settings2
					if e.optionsOpen {
						label, icon = "aiExperience.back", icons.ChevronLeft
					}

					kit.Button(i18n.T(label), icon, false).Disabled(locked).OnClick(bindui.Action(func() {
						e.optionsOpen = !e.optionsOpen
					}))
				}
			})
		})
		if pr != nil {
			e.View(pr, old)
		}
	})
}

// nameField chooses the provider and renames it in one place: a select
// of the tab's providers, or the name being typed. Enter and leaving the
// field finish typing; Escape puts the name back.
func (e *editor) nameField(pr *provider, locked bool) {
	p := e.p
	accountMode := pr.AuthMode == "account"
	label, nameLabel := "ai.service", "ai.serviceName"
	action := "ai.renameService"
	if accountMode {
		label, nameLabel, action = "ai.account", "ai.accountName", "ai.renameAccount"
	}
	if e.renaming {
		action = "ai.finishRename"
	}
	id := pr.ID
	ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {

		if e.renaming {
			field := e.fields.get("name")
			if name, edited := field.sync(pr.Name); edited {
				p.change(id, func(t *provider) { t.Name = name })
			}
			input := kit.TextInput(&field.text)

			input.Style(style.Grow(1), style.MinWidth(0)).Label(i18n.T(nameLabel)).Disabled(locked)
			input.OnTextKey(func(k ui.TextKey) bool {
				switch k.Key {
				case ui.KeyEnter:
					e.renaming = false
					return true
				case ui.KeyEscape:
					if target := p.draft.Value.find(id); target != nil {
						target.Name = e.renameOrigin
					}
					field.text, field.shown = e.renameOrigin, e.renameOrigin
					e.renaming = false
					return true
				}
				return false
			})
			if e.renameFocus {

				input.Focus()
				e.renameFocus = false
			} else if !input.Focused() {
				// Leaving the field finishes typing, as its blur did.
				e.renaming = false
			}
		} else {
			var options []widgets.PictureOption
			for _, other := range p.sectionProviders() {
				name := other.Name
				if name == "" {
					name = i18n.T("ai.unnamed")
				}
				mark := other.mark()
				options = append(options, widgets.PictureOption{Value: other.ID, Label: name,
					Picture: func() { widgets.ProviderIcon(p.env, mark, 16) }})
			}
			chosen := pr.ID
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				if widgets.PictureSelect(&chosen, options, "", i18n.T(label), locked) {
					p.selected = chosen
				}
			})
		}
		b := kit.IconButton(map[bool]*ui.SVG{true: icons.Check, false: icons.Pencil}[e.renaming], i18n.T(action)).Disabled(locked)

		b.OnClick(bindui.Action(func() {
			if e.renaming {
				e.renaming = false
			} else {
				e.renameOrigin, e.renaming, e.renameFocus = pr.Name, true, true
			}
		}))
	})
}

var httpAddress = regexp.MustCompile(`(?i)^http://`)

// View shows the provider's settings: its account or connection, its
// models and the panel plugins add for it.
func (e *editor) View(pr *provider, old *provider) {
	p := e.p
	if e.account != nil {
		e.account.prepare(pr)
	}
	if e.plan.auth != nil {
		e.plan.auth.report()
	}
	locked := p.locked()
	if e.optionsOpen {
		e.preferences(pr, locked)
		return
	}
	// Setup leads only while needed. Configured providers land on their
	// models; low-frequency connection fields no longer separate the two.
	// Keep the editor's order stable while typing. Re-evaluating an empty
	// address every frame moves its input when Select All/Delete is used,
	// drops focus, and prevents typing the replacement address.
	needsSetup := e.setupFirst
	if a := e.account; a != nil {
		needsSetup = needsSetup || old == nil || a.loading || len(a.accounts) == 0 || a.job.running() || a.err != "" || slices.ContainsFunc(a.accounts, func(ac account) bool { return ac.Lapsed != "" })
	}
	if needsSetup {
		e.connectionSection(pr, old, locked)
	}
	section := ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Label(i18n.T("ai.modelSettings")).Focusable()
	if p.focusModels {
		p.focusModels = false

		section.ScrollIntoView(ui.ScrollIntoViewOptions{})

		section.Focus()
	}
	section.Children(func() { e.models.View(pr) })
	if !needsSetup {
		e.connectionSection(pr, old, locked)
	}
	remove := "ai.removeService"
	if pr.AuthMode == "account" {
		remove = "ai.removeAccount"
	}
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
		kit.GhostButton(i18n.T(remove), icons.Trash2, false).Style(style.TextColor(style.Palette.TextMuted)).Disabled(locked).OnClick(bindui.Action(func() {
			p.remove(pr.ID)
		}))
	})
}

// connectionSection keeps connection details in the existing provider
// draft. Sign-in remains available in the daily account view.
func (e *editor) connectionSection(pr *provider, old *provider, locked bool) {
	if pr.AuthMode == "api-key" {
		summary := i18n.T("aiExperience.ready")
		if strings.TrimSpace(pr.BaseURL) == "" {
			summary = i18n.T("aiExperience.setup")
		}
		kit.Disclosure(i18n.T("aiExperience.connection"), summary, &e.connectionOpen, func() {
			e.connectionRows(pr, locked)
		})
		return
	}
	if e.account != nil {
		e.account.View(pr, old)
	}
}

// connection is a custom connection's API, address and keys.
func (e *editor) connection(pr *provider, locked bool) {
	kit.Panel(func() { e.connectionRows(pr, locked) })
}

func (e *editor) connectionRows(pr *provider, locked bool) {
	c := ui.Current()
	p := e.p
	preset := p.catalog.preset(pr.Preset)
	id := pr.ID
	// The sub-tab above names the connection, so its rows need no
	// heading of their own.
	// Filling the form from a vendor's example is the quickest start, so
	// it leads the panel as a row of its own, with what it reads.
	kit.Row(i18n.T("ai.importSetup"), i18n.T("ai.importSetupHint"), func() {
		kit.Button(i18n.T("ai.importSetupAction"), icons.ClipboardPaste, false).Disabled(locked).OnClick(bindui.Action(func() {

			p.importProviderSetup(c.Clipboard().Text(), pr, "")
		}))
	})
	kit.Row(i18n.T("ai.protocol"), "", func() {
		protocol := pr.Protocol
		if protocol == "" {
			protocol = "chat"
		}
		changed, trigger := kit.Select(&protocol, []kit.SelectOption{
			{Value: "chat", Label: "OpenAI Chat Completions"},
			{Value: "responses", Label: "OpenAI Responses"},
			{Value: "anthropic", Label: "Anthropic Messages"},
			{Value: "gemini", Label: "Google Gemini"},
			{Value: "decide", Label: "System One Decide"},
		})
		trigger.Label(i18n.T("ai.protocol")).Disabled(locked)
		if changed {
			p.changeProtocol(pr, protocol)
		}
	})
	if preset != nil && len(preset.Regions) > 0 {
		kit.Row(i18n.T("ai.presetRegion"), "", func() {
			region := pr.PresetRegion
			if region == "" {
				region = preset.Regions[0].ID
			}
			var options []kit.SelectOption
			for _, r := range preset.Regions {
				options = append(options, kit.SelectOption{Value: r.ID, Label: r.Name})
			}
			changed, trigger := kit.Select(&region, options)
			trigger.Label(i18n.T("ai.presetRegion")).Disabled(locked)
			if changed {
				chosen := *preset
				p.change(id, func(t *provider) {
					protocol, base := presetConnection(chosen, region, t.Protocol)
					models := chosen.modelIDs(region)
					t.PresetRegion, t.Protocol, t.BaseURL, t.Models, t.AvailableModels = region, protocol, base, []string{}, &models
				})
			}
		})
	}
	kit.Stack(i18n.T("ai.address"), "", func() {
		placeholder := "https://api.example.com/v1"
		if preset != nil && preset.Endpoint != "" {
			placeholder = preset.Endpoint
		}
		field := e.fields.get("baseUrl")
		if address, edited := field.sync(pr.BaseURL); edited {
			p.change(id, func(t *provider) { t.BaseURL = address })
		}
		urlInput := kit.TextInput(&field.text)
		urlInput.Placeholder(placeholder).Style(style.Width(style.Fill)).Label(i18n.T("ai.address")).Disabled(locked)
		urlInput.OnPaste(func(text string) bool {
			target := p.draft.Value.find(id)
			return target != nil && p.importCurl(text, target, "")
		})
		if httpAddress.MatchString(strings.TrimSpace(pr.BaseURL)) {
			kit.Help(i18n.T("ai.httpAddressHint"))
		}
	})
	e.keys(pr, locked)
	e.limitRest(pr, locked)
	e.endpointPreferences(pr, locked)
	if p.curl != nil && p.curl.provider == id {
		kit.Stack("", "", func() {
			for _, message := range p.curl.messages {
				kit.Help(message).Role(ui.RoleStatus)
			}
		})
	}
	if preset != nil && preset.Kind == "local" {
		kit.Stack("", i18n.T("ai.localServerHint"), func() {})
	}
}

// limitRest is the switch resting a provider's keys on quota and rate
// limits.
func (e *editor) limitRest(pr *provider, locked bool) {
	rest := !pr.LimitRestOff

	kit.Toggle(&rest, i18n.T("ai.limitRest"), i18n.T("ai.limitRestHint")).Disabled(locked).OnChange(bindui.Action(func() {
		e.p.change(pr.ID, func(t *provider) { t.LimitRestOff = !rest })
	}))
}

// keyRow is one key slot's state in the editor: the text the field shows,
// and a revealed saved key, which never becomes an edit.
type keyRow struct {
	text, shown string
	visible     bool
	saved       string
	reading     bool
	read        int // drops a reveal that a hide, reset or edit replaced
	err         string
}

// keys edits the provider's key slots: each key's field, reveal, switch
// and removal, and how several keys share requests.
func (e *editor) keys(pr *provider, locked bool) {
	p := e.p
	id := pr.ID
	slots := pr.slots()
	edits := p.keys[id]
	kit.Stack("", "", func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			kit.Label(i18n.T("ai.key"))
			kit.IconButton(icons.Plus, i18n.T("ai.addKey")).Disabled(locked).OnClick(bindui.Action(func() {
				slot := keySlot{ID: newID(), Enabled: true}
				p.change(id, func(t *provider) {
					next := append(append([]keySlot{}, t.slots()...), slot)
					t.Keys = &next
				})
			}))
		})
		for i, slot := range slots {

			e.keyRow(pr, slot, i, len(slots), edits, locked)
		}
		e.bulkKeys(pr, locked)
		ui.Row().Style(style.Width(style.Fill)).Children(func() { e.keyRestControls(pr, locked) })
	})
}

func (e *editor) keyRow(pr *provider, slot keySlot, index, count int, edits map[string]string, locked bool) {
	p := e.p
	id, slotID := pr.ID, slot.ID
	row := e.keyRows[slotID]
	if row == nil {
		row = &keyRow{}
		e.keyRows[slotID] = row
	}
	edit, edited := edits[slotID]
	// What the user typed since the last frame is an edit; otherwise the
	// field shows the edit, or the revealed key, or nothing.
	if row.text != row.shown {
		row.shown = row.text
		row.read++
		row.reading, row.saved, row.err = false, "", ""
		text := row.text
		p.change(id, func(t *provider) {
			materialized := append([]keySlot{}, t.slots()...)
			t.Keys = &materialized
		})
		if text == "" {
			p.changeKey(id, slotID, nil)
		} else {
			p.changeKey(id, slotID, &text)
		}
		edit, edited = text, text != ""
	} else {
		want := ""
		switch {
		case edited:
			want = edit
		case row.visible:
			want = row.saved
		}
		row.text, row.shown = want, want
	}
	label := i18n.T("ai.key")
	if count > 1 {
		label = i18n.T("ai.keyNumber", "index", index+1)
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			if count > 1 {
				ui.Text(kit.Itoa(index+1)).Style(style.Width(16), style.TextAlign(style.End), style.FontSize(kit.CaptionSize()), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			}
			placeholder := "ai.keyOptional"
			if slot.HasKey {
				placeholder = "ai.keySaved"
			}
			input := kit.TextInput(&row.text)
			input.Style(style.Grow(1), style.MinWidth(0)).Label(label).Placeholder(i18n.T(placeholder)).
				Disabled(locked || row.reading)
			input.OnPaste(func(text string) bool {
				target := p.draft.Value.find(id)
				return target != nil && p.importCurl(text, target, slotID)
			})
			if !row.visible {
				input.Password(true)
			}
			if !slot.Enabled {

				input.Style(ui.LiveOpacity(0.6))
			}
			action := "ai.showKey"
			eye := icons.Eye
			if row.visible {
				action, eye = "ai.hideKey", icons.EyeOff
			}
			kit.IconButton(eye, i18n.T(action, "name", label)).Disabled(locked || (!edited && !slot.HasKey) || row.reading).OnClick(bindui.Action(func() {
				e.toggleKey(id, slotID, row, edited)
			}))
			enabled := slot.Enabled

			kit.Switch(&enabled).Label(i18n.T("ai.enableKey", "index", index+1)).Description(i18n.T("ai.enableKey", "index", index+1)).
				Disabled(locked).OnChange(bindui.Action(func() {
				p.change(id, func(t *provider) {
					next := append([]keySlot{}, t.slots()...)
					for i := range next {
						if next[i].ID == slotID {
							next[i].Enabled = enabled
						}
					}
					t.Keys = &next
				})
			}))

			kit.IconButton(icons.Trash2, i18n.T("ai.removeKey", "index", index+1)).Disabled(locked).OnClick(bindui.Action(func() {
				row.read++
				delete(e.keyRows, slotID)
				p.change(id, func(t *provider) {
					var next []keySlot
					for _, s := range t.slots() {
						if s.ID != slotID {
							next = append(next, s)
						}
					}
					if next == nil {
						next = []keySlot{}
					}
					t.Keys = &next
				})
				p.changeKey(id, slotID, nil)
			}))
		})
		kit.InlineError(row.err)
		e.keyRestRow(pr, slotID, locked || edited || !slot.Enabled)
	})
}

// toggleKey shows or hides a key. A typed key shows without the Host; a
// saved one is read, and a reveal that a hide, reset or edit overtook is
// dropped.
func (e *editor) toggleKey(provider, slot string, row *keyRow, edited bool) {
	row.err = ""
	if row.visible {
		row.read++
		row.visible, row.saved = false, ""
		return
	}
	if edited {
		row.visible = true
		return
	}
	row.read++
	owner := row.read
	row.reading = true
	core.Go(e.p.env, func() (string, error) {
		var result struct {
			Key string `json:"key"`
		}
		err := e.p.env.Host.CallCompletingInto("capture.ai.keys.reveal", map[string]string{"provider": provider, "id": slot}, &result)
		return result.Key, err
	}, func(key string, err error) {
		if row.read != owner {
			return
		}
		row.reading = false
		if err != nil {
			row.err = err.Error()
			return
		}
		row.saved, row.visible = key, true
	})
}

// headersView edits the request headers as rows, Magpie's ordered
// name/value/JSON editor; the draft keeps only their serialization.
func (e *editor) headersView(pr *provider, locked bool) {
	var hints []string
	if preset := e.p.catalog.preset(pr.Preset); preset != nil {
		hints = preset.HeaderHints
	}
	if requestHeaderRows(&e.headers, 64, locked, hints) {
		rows := make([]headerRow, len(e.headers))
		for i, row := range e.headers {
			rows[i] = *row
		}
		e.p.change(pr.ID, func(t *provider) { t.Headers = headersOf(rows) })
	}
}

// Provider and model request headers use the same name/value/JSON controls.
func requestHeaderRows(rows *[]*headerRow, limit int, locked bool, hints ...[]string) bool {
	pending := bindui.Draft("request-headers", func() bool { return false })
	changed := *pending
	*pending = false
	kit.Group(icons.Braces, i18n.T("ai.headers"), i18n.T("ai.headersHint"), func() {
		kit.Stack("", "", func() {

			for i, row := range *rows {
				row := row
				ui.Column().Key(i).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
						name := kit.TextInput(&row.Name).Placeholder("Header-Name").Label(i18n.T("ai.headerName") + " " + kit.Itoa(i+1)).Disabled(locked)
						if row.JSON {

							name.Style(style.Grow(1), style.MinWidth(0))
						} else {

							name.Style(style.Grow(1)).Style(style.Basis(0), style.MinWidth(0))
						}

						name.OnChange(func() { *pending = true })
						if !row.JSON {
							value := kit.TextInput(&row.Value).Style(style.Grow(2), style.Basis(0), style.MinWidth(0)).Placeholder(i18n.T("ai.headerValue")).
								Label(i18n.T("ai.headerValue") + " " + kit.Itoa(i+1)).Disabled(locked)

							value.OnChange(func() { *pending = true })
						}
						mode := "ai.headerJSON"
						if row.JSON {
							mode = "ai.headerSingleLine"
						}

						kit.IconButton(icons.Braces, i18n.T(mode)).Disabled(locked).OnClick(bindui.Action(func() {
							if row.JSON {
								row.Value = minifyJSON(row.Value)
							} else {
								row.Value = prettyJSON(row.Value)
							}
							row.JSON = !row.JSON
							*pending = true
						}))

						kit.IconButton(icons.X, i18n.T("ai.removeHeader")+" "+kit.Itoa(i+1)).Disabled(locked).OnClick(bindui.Action(func() {
							*rows = append((*rows)[:i], (*rows)[i+1:]...)
							*pending = true
						}))
					})
					if row.JSON {

						area := bindui.Area(&row.Value).Style(style.Width(style.Fill), style.MinHeight(96), style.Font(kit.MonoFont), style.FontSize(kit.HelpSize())).
							Label(i18n.T("ai.headerValue") + " " + kit.Itoa(i+1)).Disabled(locked)

						area.OnChange(func() { *pending = true })
					}
				})
			}

			ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {

				kit.GhostButton(i18n.T("ai.addHeader"), icons.Plus, false).Disabled(locked || len((*rows)) >= limit).OnClick(bindui.Action(func() {
					(*rows) = append((*rows), &headerRow{})
					*pending = true
				}))
				selected := ""
				choices := []kit.SelectOption{{Value: "", Label: i18n.T("aiSync.headerPresets")}}
				for _, preset := range headerPresets {
					choices = append(choices, kit.SelectOption{Value: preset.Name, Label: preset.Name})
				}
				picked, trigger := kit.Select(&selected, choices)
				trigger.Label(i18n.T("aiSync.headerPresets")).Disabled(locked)
				if picked && selected != "" {
					for _, preset := range headerPresets {
						if preset.Name == selected {
							applyHeaderPreset(rows, preset)
							*pending = true
							break
						}
					}
				}
				for _, group := range hints {
					for _, hint := range group {
						found := false
						for _, row := range *rows {
							if strings.EqualFold(strings.TrimSpace(row.Name), hint) {
								found = true
								break
							}
						}

						if !found {
							kit.GhostButton("+ "+hint, nil, false).Disabled(locked || len(*rows) >= limit).OnClick(bindui.Action(func() {
								*rows = append(*rows, &headerRow{Name: hint})
								*pending = true
							}))
						}
					}
				}
			})
		})
	})
	return changed
}

// named is a provider's or account type's public identity, all a plugin
// is told of it.
type named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
