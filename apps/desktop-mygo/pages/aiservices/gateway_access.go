package aiservices

import (
	"cmp"
	"encoding/json"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/bindui"
)

type callerLimit struct {
	Period        string   `json:"period"`
	Days          int      `json:"days,omitempty"`
	Hours         int      `json:"hours,omitempty"`
	Tokens        int      `json:"tokens,omitempty"`
	Cost          float64  `json:"cost,omitempty"`
	CacheReads    bool     `json:"cacheReads,omitempty"`
	Models        []string `json:"models,omitempty"`
	Account       string   `json:"account,omitempty"`
	AccountWindow string   `json:"accountWindow,omitempty"`
}
type callerKey struct {
	MaxConcurrency int               `json:"maxConcurrency,omitempty"`
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Masked         string            `json:"masked"`
	Off            bool              `json:"off"`
	Browser        bool              `json:"browser"`
	ReadOnly       bool              `json:"readOnly"`
	Quotas         bool              `json:"quotas"`
	Issues         bool              `json:"issues"`
	Models         []string          `json:"models,omitempty"`
	Aliases        map[string]string `json:"aliases,omitempty"`
	ServiceTier    string            `json:"serviceTier,omitempty"`
	// Retain inactive full-version policy metadata on unrelated native edits.
	Admin    string        `json:"admin,omitempty"`
	Redact   string        `json:"redact,omitempty"`
	MCP      []string      `json:"mcp,omitempty"`
	Accounts []string      `json:"accounts,omitempty"`
	Expires  string        `json:"expires,omitempty"`
	Issuer   string        `json:"issuer,omitempty"`
	Limit    *callerLimit  `json:"limit,omitempty"`
	More     []callerLimit `json:"moreLimits,omitempty"`
	UsedAll  []struct {
		Tokens       int64   `json:"tokens"`
		Cost         float64 `json:"cost"`
		Reset        string  `json:"reset"`
		Spent        bool    `json:"spent"`
		Period       string  `json:"period"`
		ResetUnknown bool    `json:"resetUnknown"`
	} `json:"usedAll"`
}
type callerKeys struct {
	Keys   []callerKey `json:"keys"`
	Secret string      `json:"secret"`
}
type accessChoice struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ProviderName string `json:"providerName"`
}
type accessCatalog struct {
	Models   []accessChoice `json:"models"`
	Accounts []accessChoice `json:"accounts"`
}
type accountWindow struct {
	Account  string `json:"account"`
	Window   string `json:"window"`
	Provider string `json:"provider"`
	User     string `json:"user"`
	Alias    string `json:"alias,omitempty"`
	Reset    string `json:"reset"`
}
type gatewayOIDCRule struct {
	ID       string            `json:"id"`
	Key      string            `json:"key"`
	Issuer   string            `json:"issuer"`
	Audience string            `json:"audience"`
	Claims   map[string]string `json:"claims"`
	TTL      int               `json:"ttl"`
}

// Gateway policies use the shared runtime's administrative API. The native
// form is a draft; one policy save is atomic, including all budget windows.
type gatewayAccessPanel struct {
	api                                  nativeAPI
	state                                *callerKeys
	source                               string
	edit, saved                          *callerKey
	fields                               fields
	tab                                  int
	creating, temporary, browser         bool
	name, secret, ttl, revealed, confirm string
	issueModels, issueAccounts           []string
	issueTokens                          int
	issueCost                            float64
	issueReadOnly                        bool
	identityOpen                         bool
	rules                                []gatewayOIDCRule
	rule                                 gatewayOIDCRule
	claimName                            string
	aliasName, aliasModel                string
	catalog                              *accessCatalog
	accountWindows                       []accountWindow
}

func accessT(key string) string { return i18n.T("aiAccess." + key) }
func (a *gatewayAccessPanel) dirty() bool {
	return a.edit != nil && !equal(a.edit, a.saved) || a.creating && (a.name != "" || a.secret != "" || a.ttl != "" || len(a.issueModels)+len(a.issueAccounts) > 0 || a.issueTokens != 0 || a.issueCost != 0 || a.issueReadOnly || a.browser) || a.rule.Key != "" || a.rule.Issuer != "" || a.rule.Audience != "" || a.rule.TTL != 0 || len(a.rule.Claims) > 0 || a.claimName != "" || a.aliasName != "" || a.aliasModel != ""
}
func (a *gatewayAccessPanel) discard() {
	a.edit, a.saved = nil, nil
	a.creating = false
	a.name, a.secret = "", ""
	a.ttl, a.claimName = "", ""
	a.aliasName, a.aliasModel = "", ""
	a.issueModels, a.issueAccounts = nil, nil
	a.issueTokens, a.issueCost = 0, 0
	a.issueReadOnly, a.browser = false, false
	a.rule = gatewayOIDCRule{}
	a.fields = fields{}
}
func (a *gatewayAccessPanel) close() { a.api.close(); a.revealed = "" }
func (a *gatewayAccessPanel) load(p *page) {
	a.api.request(p, "GET", "/api/caller-keys", nil, func(raw json.RawMessage) {
		var state callerKeys
		if nativeDecode(&a.api, raw, &state) {
			a.state = &state
		}
	})
}
func (a *gatewayAccessPanel) accept(raw json.RawMessage) bool {
	var state callerKeys
	if !nativeDecode(&a.api, raw, &state) {
		return false
	}
	a.state = &state
	if state.Secret != "" {
		a.revealed = state.Secret
		a.state.Secret = ""
	}
	return true
}
func (a *gatewayAccessPanel) begin(p *page, k callerKey) {
	apply := func() {
		raw, _ := json.Marshal(k)
		a.edit, a.saved = &callerKey{}, &callerKey{}
		_ = json.Unmarshal(raw, a.edit)
		_ = json.Unmarshal(raw, a.saved)
		a.fields = fields{}
		a.tab = 0
		a.creating = false
		a.confirm = ""
		a.aliasName, a.aliasModel = "", ""
	}
	if a.dirty() && p.env.RequestChange != nil {
		p.env.RequestChange(apply)
	} else {
		apply()
	}
}
func (a *gatewayAccessPanel) action(p *page, action string, k callerKey, extra ...map[string]any) {
	body := map[string]any{"key": k.ID}
	for _, values := range extra {
		for name, value := range values {
			body[name] = value
		}
	}
	a.api.request(p, "POST", "/api/caller-keys/"+action, body, func(raw json.RawMessage) {
		if a.accept(raw) {
			a.confirm = ""
			a.secret = ""
			a.edit, a.saved = nil, nil
		}
	})
}
func (a *gatewayAccessPanel) View(p *page) {
	c := ui.Current()
	p.env.Activity.Report("ai-gateway-access", a.dirty(), a.api.busy, a.discard)
	if a.fields == nil {
		a.fields = fields{}
	}
	if p.gateway.runtimeURL == "" {
		return
	}
	if a.source != p.gateway.runtimeURL {
		a.api.close()
		a.api.err = ""
		a.source = p.gateway.runtimeURL
		a.state = nil
		a.catalog = nil
	}
	if a.state == nil && !a.api.busy && a.api.err == "" {
		a.load(p)
	}
	if a.state != nil && a.catalog == nil && !a.api.busy && a.api.err == "" {
		a.api.request(p, "GET", "/api/caller-keys/models", nil, func(raw json.RawMessage) {
			var catalog accessCatalog
			if nativeDecode(&a.api, raw, &catalog) {
				a.catalog = &catalog
			}
		})
	}

	a.api.notice(func() { a.load(p) })
	// Exchanging a workload identity issues the same keys, so its folded
	// group stays next to them.
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		kit.Group(icons.ShieldCheck, accessT("title"), accessT("hint"), func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(12, kit.RowPadX), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {

				kit.Button(accessT("add"), icons.Plus, false).Disabled(a.api.busy || a.dirty()).OnClick(bindui.Action(func() {
					a.creating = true
					a.temporary = false
					a.browser = false
					a.name, a.secret = "", ""
					a.edit = nil
				}))

				kit.Button(accessT("issue"), icons.Clock, false).Disabled(a.api.busy || a.dirty()).OnClick(bindui.Action(func() {
					a.creating = true
					a.temporary = true
					a.ttl = "1h"
					a.name = ""
					a.issueModels, a.issueAccounts = nil, nil
					a.issueTokens, a.issueCost = 0, 0
					a.issueReadOnly = false
					a.edit = nil
				}))
				ui.Spacer().Style(s.Grow(1))
				kit.IconButton(icons.RefreshCw, i18n.T("common.refresh")).Disabled(a.api.busy || a.dirty()).OnClick(bindui.Action(func() {
					a.load(p)
				}))
			})
			if a.state != nil {
				for index, k := range a.state.Keys {

					hint := k.Masked
					if k.Off {
						hint += " · " + accessT("disabled")
					}
					if k.Expires != "" {
						hint += " · " + accessT("expires") + " " + k.Expires
					}
					kit.Row(k.Name, kit.Visible(hint), func() {
						kit.IconButton(icons.ArrowUp, accessT("moveUp")).Disabled(a.api.busy || a.dirty() || index == 0).OnClick(bindui.Action(func() {
							a.action(p, "move-key", k, map[string]any{"index": index - 1})
						}))
						kit.IconButton(icons.ArrowDown, accessT("moveDown")).Disabled(a.api.busy || a.dirty() || index+1 == len(a.state.Keys)).OnClick(bindui.Action(func() {
							a.action(p, "move-key", k, map[string]any{"index": index + 1})
						}))
						kit.Button(i18n.T("common.edit"), icons.Pencil, false).Disabled(a.api.busy).OnClick(bindui.Action(func() {
							a.begin(p, k)
						}))
						kit.IconButton(icons.Copy, accessT("copy")).Disabled(a.api.busy).OnClick(bindui.Action(func() {
							services := c
							a.api.request(p, "POST", "/api/winone/gateway/copy", map[string]string{"id": k.ID}, func(raw json.RawMessage) {
								var out struct {
									Secret string `json:"secret"`
								}
								if nativeDecode(&a.api, raw, &out) {
									services.WriteClipboard(out.Secret)
									p.env.Toast(i18n.T("gateway.copied"))
								}
							})
						}))
					})
				}
			}

			if a.revealed != "" {
				kit.Stack(accessT("newSecret"), accessT("newSecretHint"), func() {
					kit.TextInput(&a.revealed).Style(s.Width(s.Fill)).ReadOnly(true)
					ui.Row().Style(s.Gap(8)).Children(func() {
						kit.Button(accessT("copy"), icons.Copy, false).OnClick(bindui.Action(func() {

							c.WriteClipboard(a.revealed)
						}))

						kit.Button(i18n.T("gateway.hideKey"), icons.EyeOff, false).OnClick(bindui.Action(func() {
							a.revealed = ""
						}))
					})
				})
			}
			if a.creating {
				a.createView(p)
			}
			if a.edit != nil {
				a.editorView(p)
			}
		})
		a.oidcView(p)
	})
}

func (a *gatewayAccessPanel) createView(p *page) {
	// Rows own their 16 DIP inset. Mixing an outer form inset with padded
	// toggles and numbers used to create a second, visibly shifted column.
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		kit.Stack("", "", func() { nativeText(accessT("name"), &a.name, a.api.busy) })

		if a.temporary {
			kit.Stack("", "", func() {
				nativeText(accessT("ttl"), &a.ttl, a.api.busy)
				kit.HelpHint(accessT("ttlHint"))
			})
			a.scopeList("issueModels", accessT("models"), &a.issueModels, a.modelChoices(false), a.api.busy)
			a.scopeList("issueAccounts", accessT("accounts"), &a.issueAccounts, a.modelChoices(true), a.api.busy)
			nativeInt(accessT("tokens"), &a.issueTokens, 0, 1<<53-1, a.api.busy)
			numberRow(accessT("cost"), &a.issueCost, 0, 1e15, false, "0", a.api.busy, func(v *float64) { a.issueCost = value(v) })
			kit.Toggle(&a.issueReadOnly, accessT("readOnly"), accessT("readOnlyHint")).Disabled(a.api.busy)
		} else {
			kit.Stack("", "", func() {
				ui.Field(accessT("ownSecret"), func() { kit.TextInput(&a.secret).Password(true).Style(s.Width(s.Fill)).Disabled(a.api.busy) })
				kit.HelpHint(accessT("ownSecretHint"))
			})
			kit.Toggle(&a.browser, accessT("browser"), accessT("browserHint")).Disabled(a.api.busy)
		}
		ui.Row().Style(s.Padding(12, kit.RowPadX), s.Gap(8)).Children(func() {
			kit.PrimaryButton(i18n.T("common.save"), icons.Check, a.api.busy).Disabled(a.api.busy || a.name == "").OnClick(bindui.Action(func() {
				if a.temporary {
					a.api.request(p, "POST", "/api/winone/gateway/issue", map[string]any{"name": a.name, "ttl": a.ttl, "models": a.issueModels, "accounts": a.issueAccounts, "tokens": a.issueTokens, "cost": a.issueCost, "readOnly": a.issueReadOnly}, func(raw json.RawMessage) {
						var out struct {
							Key string `json:"key"`
						}
						if nativeDecode(&a.api, raw, &out) {
							a.revealed = out.Key
							a.creating = false
							a.name = ""
							a.state = nil
						}
					})
				} else {
					a.api.request(p, "POST", "/api/caller-keys/add-key", map[string]any{"name": a.name, "secret": a.secret, "browser": a.browser}, func(raw json.RawMessage) {
						if a.accept(raw) {
							a.creating = false
							a.name, a.secret = "", ""
						}
					})
				}
			}))
			kit.Button(i18n.T("common.cancel"), nil, false).Disabled(a.api.busy).OnClick(bindui.Action(func() {
				a.discard()
			}))
		})
	})
}

func (a *gatewayAccessPanel) editorView(p *page) {
	k := a.edit
	locked := a.api.busy
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, kit.RowPadX)).Children(func() {
			kit.SubTabs(&a.tab, []string{accessT("policy"), accessT("scope"), accessT("limits")}, nil)
		})

		switch a.tab {
		case 0:
			kit.Stack("", "", func() { nativeText(accessT("name"), &k.Name, locked) })
			nativeInt(i18n.T("ai.maxConcurrency"), &k.MaxConcurrency, 0, 1000, locked)
			kit.HelpHint(upstreamT("How many requests this key may have in flight at once. Beyond it they wait in order; 0 for no limit.")).Style(s.Padding(0, kit.RowPadX))
			kit.Stack("", "", func() {
				nativeSelect(nativeT("keyServiceTier"), &k.ServiceTier, options("", nativeT("followRequest"), "default", nativeT("standardTier"), "priority", "priority", "ultrafast", "ultrafast"), locked)
			})
			kit.Toggle(&k.ReadOnly, accessT("readOnly"), accessT("readOnlyHint")).Disabled(locked || k.Browser)
			kit.Toggle(&k.Quotas, accessT("quotas"), accessT("quotasHint")).Disabled(locked)
			kit.Toggle(&k.Issues, accessT("issuer"), accessT("issuerHint")).Disabled(locked || k.Browser || k.Issuer != "" || k.Expires != "")
		case 1:
			kit.HelpHint(accessT("scopeHint")).Style(s.Padding(0, kit.RowPadX))
			noModels := slices.Equal(k.Models, []string{"-"})
			kit.Toggle(&noModels, i18n.T("aiUpdate.noModels"), "").Disabled(locked)
			if noModels {
				k.Models = []string{"-"}
			} else {
				if slices.Equal(k.Models, []string{"-"}) {
					k.Models = nil
				}
				a.scopeList("models", accessT("models"), &k.Models, a.modelChoices(false), locked)
			}
			a.scopeList("accounts", accessT("accounts"), &k.Accounts, a.modelChoices(true), locked)
			kit.Stack("", nativeT("keyAliasesHint"), func() {
				for _, name := range sortedKeys(k.Aliases) {
					ui.Row().Key(name).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						model := k.Aliases[name]
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() { nativeText(name, &model, locked) })
						k.Aliases[name] = model
						kit.IconButton(icons.Trash2, i18n.T("common.delete")+" "+name).Disabled(locked).OnClick(bindui.Action(func() {
							delete(k.Aliases, name)
						}))
					})
				}
				nativeText(nativeT("aliasName"), &a.aliasName, locked)
				nativeSelect(nativeT("aliasModel"), &a.aliasModel, a.modelChoices(false), locked)
				ui.Row().Children(func() {

					kit.Button(nativeT("addAlias"), icons.Plus, false).Disabled(locked || strings.TrimSpace(a.aliasName) == "" || a.aliasModel == "").OnClick(bindui.Action(func() {
						if k.Aliases == nil {
							k.Aliases = map[string]string{}
						}
						k.Aliases[strings.TrimSpace(a.aliasName)] = a.aliasModel
						a.aliasName, a.aliasModel = "", ""
					}))
				})
			})
		case 2:
			limits := append([]callerLimit{}, k.More...)
			if k.Limit != nil {
				limits = append([]callerLimit{*k.Limit}, limits...)
			}
			remove := -1
			for n := range limits {
				w := &limits[n]

				ui.Column().Key(n).Style(s.Width(s.Fill), s.Padding(12, 0), s.Gap(12), s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
					kit.Stack("", "", func() {

						nativeSelect(accessT("period"), &w.Period, options("day", accessT("day"), "week", accessT("week"), "month", accessT("month"), "days", accessT("days"), "hours", accessT("hours"), "account", i18n.T("aiSync.accountWindow"), "total", i18n.T("aiSync.totalBudget")), locked)
						if w.Period == "account" {
							selected := w.Account + "\n" + w.AccountWindow
							choices := []kit.SelectOption{{Value: "\n", Label: i18n.T("aiSync.chooseAccountWindow")}}
							found := w.Account == ""
							for _, window := range a.accountWindows {
								id := window.Account + "\n" + window.Window
								found = found || id == selected
								choices = append(choices, kit.SelectOption{Value: id, Label: window.Provider + " / " + cmp.Or(window.Alias, window.User) + " · " + window.Window})
							}
							if !found {
								choices = append(choices, kit.SelectOption{Value: selected, Label: w.Account + " · " + w.AccountWindow})
							}

							if nativeSelect(i18n.T("aiSync.accountWindow"), &selected, choices, locked) {
								w.Account, w.AccountWindow, _ = strings.Cut(selected, "\n")
							}
							kit.Button(i18n.T("aiSync.readAccountWindows"), icons.RefreshCw, false).Disabled(locked).OnClick(bindui.Action(func() {
								a.api.request(p, "GET", "/api/caller-keys/account-windows", nil, func(raw json.RawMessage) {
									var data struct {
										Windows []accountWindow `json:"windows"`
									}
									if nativeDecode(&a.api, raw, &data) {
										a.accountWindows = data.Windows
									}
								})
							}))
							if a.accountWindows != nil && len(a.accountWindows) == 0 {
								kit.Help(i18n.T("aiSync.noAccountWindows"))
							}
						}
					})
					if w.Period == "days" {

						nativeInt(accessT("days"), &w.Days, 1, 3650, locked)
					}
					if w.Period == "hours" {

						nativeInt(accessT("hours"), &w.Hours, 1, 8760, locked)
					}

					nativeInt(accessT("tokens"), &w.Tokens, 0, 1<<53-1, locked)

					numberRow(accessT("cost"), &w.Cost, 0, 1e15, false, "0", locked, func(v *float64) { w.Cost = value(v) })
					kit.Toggle(&w.CacheReads, accessT("cacheReads"), "").Disabled(locked)

					a.scopeList(fmt.Sprintf("limitModels%d", n), accessT("limitModels"), &w.Models, a.modelChoices(false), locked)
					kit.Stack("", "", func() {
						if n < len(k.UsedAll) {
							u := k.UsedAll[n]
							kit.Help(fmt.Sprintf("%s: %d tokens · $%.4f", accessT("used"), u.Tokens, u.Cost))
							// An unread account window has no guessed reset date. Its
							// budget remains binding until the original reader knows it.
							if u.ResetUnknown {
								key := "aiSync.accountResetUnknown"
								if u.Spent {
									key = "aiSync.accountResetUnknownSpent"
								}
								kit.Help(i18n.T(key))
							} else if u.Period != "total" && w.Period != "total" {
								kit.Help(accessT("reset") + " " + u.Reset)
							}
							kit.GhostButton(accessT("resetOneLimit"), icons.RotateCcw, false).Disabled(locked || !equal(k, a.saved)).OnClick(bindui.Action(func() {
								a.action(p, "reset-limit-key", *k, map[string]any{"index": n})
							}))
						}
						if w.Period == "total" {
							kit.Help(i18n.T("aiSync.totalResetManual"))
						}
						ui.Row().Children(func() {

							kit.GhostButton(i18n.T("common.delete"), icons.Trash2, false).Disabled(locked).OnClick(bindui.Action(func() {
								remove = n
							}))
						})
					})
				})
			}
			if remove >= 0 {
				limits = slices.Delete(limits, remove, remove+1)
				a.fields = fields{}
			}
			ui.Row().Style(s.Padding(0, kit.RowPadX)).Children(func() {

				kit.Button(accessT("addLimit"), icons.Plus, false).Disabled(locked || len(limits) >= 5).OnClick(bindui.Action(func() {
					limits = append(limits, callerLimit{Period: "day"})
				}))
			})
			k.Limit = nil
			k.More = nil
			if len(limits) > 0 {
				k.Limit = &limits[0]
				k.More = limits[1:]
			}
		}
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, kit.RowPadX), s.Gap(8), s.Wrap(true)).Children(func() {
			kit.PrimaryButton(i18n.T("common.save"), icons.Check, locked).Disabled(locked || equal(k, a.saved)).OnClick(bindui.Action(func() {
				a.api.request(p, "POST", "/api/winone/gateway/configure", k, func(raw json.RawMessage) {
					if a.accept(raw) {
						for _, row := range a.state.Keys {
							if row.ID == k.ID {
								a.edit, a.saved = nil, nil
								a.begin(p, row)
								break
							}
						}
						p.env.Toast(i18n.T("common.saved"))
					}
				})
			}))
			kit.Button(i18n.T("common.cancel"), nil, false).Disabled(locked).OnClick(bindui.Action(func() {
				a.discard()
			}))
			kit.Button(accessT("resetLimits"), icons.RotateCcw, false).Disabled(locked || !equal(k, a.saved) || k.Limit == nil).OnClick(bindui.Action(func() {
				a.action(p, "reset-limit-key", *k)
			}))
			label, action := accessT("disable"), "off-key"
			if k.Off {
				label, action = accessT("enable"), "on-key"
			}
			kit.Button(label, nil, false).Disabled(locked || !equal(k, a.saved)).OnClick(bindui.Action(func() {
				a.action(p, action, *k)
			}))
			for _, v := range []struct{ label, action string }{{accessT("rotate"), "rotate-key"}, {i18n.T("common.delete"), "remove-key"}} {

				kit.GhostButton(v.label, nil, false).Disabled(locked || !equal(k, a.saved)).OnClick(bindui.Action(func() {
					a.confirm = v.action
				}))
			}
		})

		if a.confirm != "" {
			kit.Stack("", "", func() {
				if a.confirm == "rotate-key" {
					ui.Field(accessT("ownSecret"), func() { kit.TextInput(&a.secret).Password(true).Style(s.Width(s.Fill)).Disabled(locked) })
				}
				kit.Notice(kit.Caution, "", accessT("revokeHint"), func() {
					kit.Button(accessT("confirm"), icons.Check, false).Disabled(locked).OnClick(bindui.Action(func() {
						a.action(p, a.confirm, *k, map[string]any{"secret": a.secret})
					}))
				})
			})
		}
	})
}

// Offer runtime identities while retaining manual patterns and currently
// unavailable entries; opening a picker must never broaden an existing scope.
func (a *gatewayAccessPanel) modelChoices(accounts bool) []kit.SelectOption {
	if a.catalog == nil {
		return nil
	}
	rows := a.catalog.Models
	if accounts {
		rows = a.catalog.Accounts
	}
	out := make([]kit.SelectOption, 0, len(rows))
	for _, row := range rows {
		label := cmp.Or(row.Name, row.ID)
		if row.ProviderName != "" {
			label = row.ProviderName + " / " + label
		}
		out = append(out, kit.SelectOption{Value: row.ID, Label: label})
	}
	return out
}
func (a *gatewayAccessPanel) scopeList(key, label string, values *[]string, choices []kit.SelectOption, locked bool) {
	kit.Stack("", "", func() {
		nativeList(a.fields, key, label, values, locked)
		if len(choices) == 0 {
			return
		}
		selected := ""

		if nativeSelect(accessT("chooseScope"), &selected, append(options("", accessT("chooseScope")), choices...), locked) && selected != "" && !slices.Contains(*values, selected) {
			if selected == "-" {
				*values = []string{"-"}
			} else {
				*values = append(slices.DeleteFunc(*values, func(v string) bool { return v == "-" }), selected)
			}
			delete(a.fields, key)
		}
	})
}

func (a *gatewayAccessPanel) oidcView(p *page) {
	kit.Disclosure(accessT("oidc"), "", &a.identityOpen, func() {
		if a.rules == nil && !a.api.busy && a.api.err == "" {
			a.api.request(p, "GET", "/api/winone/gateway/oidc", nil, func(raw json.RawMessage) {
				var out struct {
					Rules []gatewayOIDCRule `json:"rules"`
				}
				if nativeDecode(&a.api, raw, &out) {
					a.rules = append([]gatewayOIDCRule{}, out.Rules...)
				}
			})
		}
		kit.Stack("", accessT("oidcHint"), func() {})
		for _, r := range a.rules {
			kit.Row(r.Issuer, kit.Visible(r.Audience), func() {
				kit.IconButton(icons.Trash2, i18n.T("common.delete")).Disabled(a.api.busy).OnClick(bindui.Action(func() {
					a.api.request(p, "POST", "/api/winone/gateway/oidc/remove", map[string]string{"id": r.ID}, func(json.RawMessage) { a.rules = nil })
				}))
			}).Key(r.ID)

		}
		choices := options("", accessT("chooseIssuer"))
		if a.state != nil {
			for _, k := range a.state.Keys {
				if k.Issues && !k.Off {
					choices = append(choices, kit.SelectOption{Value: k.ID, Label: k.Name})
				}
			}
		}
		kit.Stack("", "", func() {
			nativeSelect(accessT("issuerKey"), &a.rule.Key, choices, a.api.busy)
			nativeText(accessT("identityURL"), &a.rule.Issuer, a.api.busy)
			nativeText(accessT("audience"), &a.rule.Audience, a.api.busy)
		})
		nativeInt(accessT("ttlSeconds"), &a.rule.TTL, 0, 2592000, a.api.busy)
		kit.Stack("", "", func() {

			for _, name := range sortedKeys(a.rule.Claims) {
				ui.Row().Key(name).Style(s.Width(s.Fill), s.Gap(8), s.Align(s.End)).Children(func() {
					v := a.rule.Claims[name]
					ui.Column().Style(s.Grow(1)).Children(func() { nativeText(name, &v, a.api.busy) })
					a.rule.Claims[name] = v
					kit.IconButton(icons.Trash2, i18n.T("common.delete")+" "+name).Disabled(a.api.busy).OnClick(bindui.Action(func() {
						delete(a.rule.Claims, name)
					}))
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				kit.TextInput(&a.claimName).Style(s.Grow(1)).Label(accessT("claim")).Placeholder(accessT("claim"))

				kit.Button(accessT("addClaim"), icons.Plus, false).Disabled(a.api.busy || a.claimName == "").OnClick(bindui.Action(func() {
					if a.rule.Claims == nil {
						a.rule.Claims = map[string]string{}
					}
					a.rule.Claims[a.claimName] = ""
					a.claimName = ""
				}))
			})
			ui.Row().Children(func() {
				kit.Button(accessT("addRule"), icons.Plus, false).Disabled(a.api.busy || a.rule.Key == "" || len(a.rule.Claims) == 0).OnClick(bindui.Action(func() {
					a.api.request(p, "POST", "/api/winone/gateway/oidc", a.rule, func(json.RawMessage) { a.rule = gatewayOIDCRule{}; a.rules = nil })
				}))
			})
		})
	})
}
