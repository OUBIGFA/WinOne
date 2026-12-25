package aiservices

import (
	"math"
	"slices"
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/internal/ai"
)

// Include saved identities even when an account is offline. Merely opening
// this page must not drop policies for accounts absent from today's catalog.
func (e *editor) preferenceAccounts(pr *provider) []string {
	var ids []string
	if e.account != nil {
		for _, account := range e.account.accounts {
			ids = append(ids, strings.ToLower(account.User))
		}
	}
	if pr.AuthMode == "api-key" {
		for _, key := range pr.slots() {
			ids = append(ids, key.ID)
		}
	}
	s := &pr.ProviderPreferences
	for _, id := range s.AgentAccounts {
		if id != "" {
			ids = append(ids, id)
		}
	}
	ids = append(ids, sortedKeys(s.KeyBalanceAuth)...)
	for _, keys := range [][]string{sortedKeys(s.AccountNames), sortedKeys(s.AccountWeights), sortedKeys(s.AccountConcurrency), sortedKeys(s.AccountModels), sortedKeys(s.AccountModelsAll), sortedKeys(s.AccountProxies), sortedKeys(s.AccountCaps), sortedKeys(s.AccountWindowCaps), sortedKeys(s.AccountWindowAmounts), sortedKeys(s.KeySpendCaps), sortedKeys(s.KeyOwnBalances), sortedKeys(s.KeyPriceRates), sortedKeys(s.KeyRateFactors)} {
		ids = append(ids, keys...)
	}
	if e.preferenceAccount != "" {
		ids = append(ids, e.preferenceAccount)
	}
	return unique(ids)
}

func (e *editor) accountPreferences(pr *provider, locked bool) {
	s := &pr.ProviderPreferences
	kit.Panel(func() {
		kit.Stack("", "", func() {
			nativeSelect(i18n.T("ai.keyStrategy"), &s.Routing, options(
				"", i18n.T("ai.routingSmart"), "order", i18n.T("ai.orderedKeys"),
				"rotate", i18n.T("ai.roundRobinKeys"), "usage", i18n.T("ai.routingUsage"),
				"pace", i18n.T("ai.routingPace"), "weight", i18n.T("ai.routingWeight"),
				"free", i18n.T("ai.routingFree"), "fast", i18n.T("ai.routingFast"),
				"drain", i18n.T("ai.routingDrain"), "pace-drain", upstreamT("Before expiry, one by one")), locked)
			nativeSelect(i18n.T("ai.affinity"), &s.Affinity, options(
				"", i18n.T("ai.automatic"), "session", i18n.T("ai.affinitySession"),
				"turn", i18n.T("ai.affinityTurn"), "off", i18n.T("ai.affinityOff"),
				"strict", i18n.T("ai.affinityStrict")), locked)
		})
		kit.Toggle(&s.Sink, i18n.T("ai.routingSink"), "").Disabled(locked)
	})
	ids := e.preferenceAccounts(pr)
	if !slices.Contains(ids, e.preferenceAccount) && len(ids) > 0 {
		e.preferenceAccount = ids[0]
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		kit.Help(i18n.T("ai.accountMapHint"))
		if len(ids) > 0 {
			nativeSelect(i18n.T("aiOptions.account"), &e.preferenceAccount, stringChoices(ids), locked)
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
			kit.TextInput(&e.newPreferenceAccount).Style(style.Grow(1), style.MinWidth(160)).Placeholder(i18n.T("aiOptions.accountID")).Label(i18n.T("aiOptions.accountID")).Disabled(locked)

			kit.Button(i18n.T("aiOptions.addAccount"), icons.Plus, false).Disabled(locked || strings.TrimSpace(e.newPreferenceAccount) == "").OnClick(bindui.Action(func() {
				e.preferenceAccount = strings.TrimSpace(e.newPreferenceAccount)
				if pr.AuthMode == "account" {
					e.preferenceAccount = strings.ToLower(e.preferenceAccount)
				}
				e.newPreferenceAccount = ""
			}))
		})
	})
	e.callerAccountPreferences(pr, locked)
	id := e.preferenceAccount
	if id == "" {
		kit.Empty(icons.Users, i18n.T("aiOptions.noAccounts"), i18n.T("aiOptions.noAccountsHint"), nil)
		return
	}
	// Key the form by identity so a control's text cannot leak to another account.
	ui.Column().Key(id).Style(style.Width(style.Fill), style.Gap(kit.GroupGap)).Children(func() {
		if pr.AuthMode == "api-key" {
			e.keyOptions(pr, id, locked)
			e.keySpending(pr, id, locked)
			return
		}
		kit.Group(nil, id, "", func() {
			if pr.Agent == "codex" {
				global := e.p.draft.Value.settings()
				enabled := slices.Contains(global.CodexAutoReset, id)
				kit.Toggle(&enabled, i18n.T("aiUpdate.autoReset"), i18n.T("aiUpdate.autoResetHint")).Disabled(locked)
				if enabled && !slices.Contains(global.CodexAutoReset, id) {
					global.CodexAutoReset = append(global.CodexAutoReset, id)
				}
				if !enabled {
					global.CodexAutoReset = slices.DeleteFunc(global.CodexAutoReset, func(v string) bool { return v == id })
				}
			}
			kit.Stack(i18n.T("ai.accountNames"), "", func() {
				f := e.fields.get(id + ":name")
				if text, changed := f.sync(s.AccountNames[id]); changed {
					if s.AccountNames == nil {
						s.AccountNames = map[string]string{}
					}
					if text == "" {
						delete(s.AccountNames, id)
					} else {
						s.AccountNames[id] = text
					}
				}
				kit.TextInput(&f.text).Style(style.Width(style.Fill)).Label(i18n.T("ai.accountNames")).Disabled(locked)
			})
			accountNumber(i18n.T("ai.accountWeights"), &s.AccountWeights, id, 1, 1000, locked)
			accountNumber(i18n.T("ai.accountConcurrency"), &s.AccountConcurrency, id, 0, 1024, locked)
			accountNumber(i18n.T("ai.accountCaps"), &s.AccountCaps, id, 1, 99, locked)
			kit.Stack("", "", func() {
				proxy := s.AccountProxies[id]
				e.proxyPreference(id, &proxy, locked)
				if proxy != s.AccountProxies[id] {
					if s.AccountProxies == nil {
						s.AccountProxies = map[string]string{}
					}
					if proxy == "" {
						delete(s.AccountProxies, id)
					} else {
						s.AccountProxies[id] = proxy
					}
				}
			})
		})
		kit.Group(nil, i18n.T("ai.accountModels"), i18n.T("aiOptions.modelsHint"), func() {
			all := s.AccountModelsAll[id]

			kit.Toggle(&all, nativeT("accountModelsAll"), nativeT("accountModelsAllHint")).Disabled(locked).OnChange(bindui.Action(func() {
				if s.AccountModelsAll == nil {
					s.AccountModelsAll = map[string]bool{}
				}
				if all {
					s.AccountModelsAll[id] = true
				} else {
					delete(s.AccountModelsAll, id)
				}
			}))
			kit.Stack("", "", func() {
				models := s.AccountModels[id]
				e.preferenceList(id+":models", i18n.T("ai.accountModels"), &models, locked)
				if !slices.Equal(models, s.AccountModels[id]) {
					if s.AccountModels == nil {
						s.AccountModels = map[string][]string{}
					}
					if len(models) == 0 {
						delete(s.AccountModels, id)
					} else {
						s.AccountModels[id] = models
					}
				}
			})
		})
		e.accountWindowCaps(pr, id, locked)
		if pr.AuthMode == "api-key" {
			e.keySpending(pr, id, locked)
		}
		kit.GhostButton(i18n.T("aiOptions.removeAccount"), icons.RotateCcw, false).Disabled(locked).OnClick(bindui.Action(func() {
			delete(s.AccountNames, id)
			delete(s.AccountWeights, id)
			delete(s.AccountConcurrency, id)
			delete(s.AccountCaps, id)
			delete(s.AccountProxies, id)
			delete(s.AccountModels, id)
			delete(s.AccountModelsAll, id)
			delete(s.AccountWindowCaps, id)
			delete(s.AccountWindowAmounts, id)
			delete(s.KeySpendCaps, id)
			delete(s.KeyOwnBalances, id)
			delete(s.KeyPriceRates, id)
			delete(s.KeyRateFactors, id)
			delete(s.KeyBalanceAuth, id)
			for key := range e.fields {
				if strings.Contains(key, id) {
					delete(e.fields, key)
				}
			}
		}))
	})
}

func accountNumber(label string, values *map[string]int, id string, low, high float64, locked bool) {
	var current *float64
	if v, ok := (*values)[id]; ok {
		n := float64(v)
		current = &n
	}
	numberRow(label, current, low, high, true, i18n.T("aiOptions.default"), locked, func(v *float64) {
		if *values == nil {
			*values = map[string]int{}
		}
		if v == nil {
			delete(*values, id)
		} else {
			(*values)[id] = int(*v)
		}
	})
}

func (e *editor) accountWindowCaps(pr *provider, id string, locked bool) {
	s := &pr.ProviderPreferences
	kit.Group(nil, i18n.T("ai.accountWindowCaps"), i18n.T("ai.windowCapsHint"), func() {
		caps := s.AccountWindowCaps[id]
		amounts := s.AccountWindowAmounts[id]
		if len(caps)+len(amounts) == 0 {
			kit.Stack("", i18n.T("aiOptions.noWindowCaps"), func() {})
		}
		for _, name := range unique(append(sortedKeys(caps), sortedKeys(amounts)...)) {
			kit.Stack(name, nativeT("windowAmountHint"), func() {
				mode := "share"
				if _, fixed := amounts[name]; fixed {
					mode = "amount"
				}
				if nativeSelect(nativeT("windowCapMode"), &mode, options("share", nativeT("windowShare"), "amount", nativeT("windowAmount")), locked) {
					if mode == "amount" {
						if amounts == nil {
							amounts = map[string]float64{}
						}
						amounts[name] = 1
						delete(caps, name)
					} else {
						if caps == nil {
							caps = map[string]int{}
						}
						caps[name] = 100
						delete(amounts, name)
					}
				}
				if mode == "share" {

					accountNumber(nativeT("windowShare"), &caps, name, 1, 100, locked)
				} else {
					current := amounts[name]

					numberRow(nativeT("windowAmount"), &current, .001, math.MaxFloat64, false, "", locked, func(v *float64) {
						if v == nil {
							delete(amounts, name)
						} else {
							amounts[name] = *v
						}
					})
				}
			}).Key(name)

		}
		kit.Stack("", "", func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
				kit.TextInput(&e.newCapWindow).Style(style.Grow(1), style.MinWidth(140)).Label(i18n.T("aiOptions.windowName")).Placeholder(i18n.T("aiOptions.windowName")).Disabled(locked)

				kit.Button(i18n.T("aiOptions.addCap"), icons.Plus, false).Disabled(locked || strings.TrimSpace(e.newCapWindow) == "").OnClick(bindui.Action(func() {
					if caps == nil {
						caps = map[string]int{}
					}
					caps[strings.TrimSpace(e.newCapWindow)] = 100
					e.newCapWindow = ""
				}))
			})
		})
		if len(caps) > 0 {
			if s.AccountWindowCaps == nil {
				s.AccountWindowCaps = map[string]map[string]int{}
			}
			s.AccountWindowCaps[id] = caps
		} else {
			delete(s.AccountWindowCaps, id)
		}
		if len(amounts) > 0 {
			if s.AccountWindowAmounts == nil {
				s.AccountWindowAmounts = map[string]map[string]float64{}
			}
			s.AccountWindowAmounts[id] = amounts
		} else {
			delete(s.AccountWindowAmounts, id)
		}
	})
}

func (e *editor) keySpending(pr *provider, id string, locked bool) {
	s := &pr.ProviderPreferences
	kit.Group(nil, nativeT("ownBalance"), nativeT("ownBalanceHint"), func() {
		balance, has := s.KeyOwnBalances[id]
		currency := "usd"
		if balance.CNY != nil {
			currency = "cny"
		}
		changed := choiceRow(i18n.T("aiComplete.balanceCurrency"), i18n.T("aiComplete.balanceCurrencyHint"), &currency, options("usd", "USD", "cny", "CNY"), locked)
		if changed {
			amount := balance.USD
			if balance.CNY != nil {
				amount = *balance.CNY
			}
			balance.USD, balance.CNY = amount, nil
			if currency == "cny" {
				balance.USD, balance.CNY = 0, &amount
			}
			if !has {
				balance.At = time.Now().UTC()
				has = true
			}
		}
		var amount *float64
		if has {
			amount = &balance.USD
			if balance.CNY != nil {
				amount = balance.CNY
			}
		}
		numberRow(i18n.T("aiComplete.balanceAmount"), amount, 0, 1000000, false, i18n.T("aiOptions.default"), locked, func(v *float64) {
			changed = true
			if v == nil {
				has = false
				return
			}
			balance.USD, balance.CNY = *v, nil
			if currency == "cny" {
				balance.USD, balance.CNY = 0, new(*v)
			}
			balance.At, has = time.Now().UTC(), true
		})
		if has {
			every := ""
			if balance.Refill != nil {
				every = balance.Refill.Every
			}
			if choiceRow(i18n.T("aiComplete.balanceRefill"), "", &every, options("", i18n.T("aiComplete.noRefill"), "week", i18n.T("aiComplete.weekly"), "month", i18n.T("aiComplete.monthly")), locked) {
				changed = true
				balance.Refill = nil
				if every != "" {
					balance.Refill = &ai.BalanceRefill{Every: every, Day: 1}
				}
			}
			if balance.Refill != nil {
				day, max := float64(balance.Refill.Day), 31.0
				label := i18n.T("aiComplete.monthDay")
				if every == "week" {
					max, label = 7, i18n.T("aiComplete.weekDay")
				}
				numberRow(label, &day, 1, max, true, "1", locked, func(v *float64) {
					if v != nil {
						balance.Refill.Day = int(*v)
						changed = true
					}
				})
			}
		}

		if has {
			kit.Button(nativeT("resetBalanceTime"), icons.RefreshCw, false).Disabled(locked).OnClick(bindui.Action(func() {
				balance.At = time.Now().UTC()
				changed = true
			}))
		}
		if changed {
			if has {
				if s.KeyOwnBalances == nil {
					s.KeyOwnBalances = map[string]ai.OwnBalance{}
				}
				s.KeyOwnBalances[id] = balance
			} else {
				delete(s.KeyOwnBalances, id)
			}
		}
	})
	kit.Group(nil, i18n.T("ai.keySpendCaps"), i18n.T("ai.keySpendCapsHint"), func() {
		cap := s.KeySpendCaps[id]
		var amount *float64
		if cap.USD > 0 {
			amount = &cap.USD
		}
		numberRow(i18n.T("ai.keySpendCaps"), amount, .001, 1000000, false, i18n.T("aiOptions.default"), locked, func(v *float64) { cap.USD = value(v) })
		if cap.Period == "" {
			cap.Period = "month"
		}
		choiceRow(i18n.T("aiOptions.period"), "", &cap.Period, options("day", i18n.T("aiOptions.day"), "month", i18n.T("aiOptions.month"), "total", i18n.T("aiOptions.total")), locked)
		if cap.USD > 0 {
			if s.KeySpendCaps == nil {
				s.KeySpendCaps = map[string]ai.SpendCap{}
			}
			s.KeySpendCaps[id] = cap
		} else {
			delete(s.KeySpendCaps, id)
		}
	})
}
