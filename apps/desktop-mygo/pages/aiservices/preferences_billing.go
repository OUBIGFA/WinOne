package aiservices

import (
	"slices"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/internal/ai"
)

func (e *editor) billingPreferences(pr *provider, locked bool) {
	s := &pr.ProviderPreferences
	kit.Group(nil, i18n.T("ai.requestLimits"), i18n.T("ai.requestLimitsHint"), func() {
		numberRow(i18n.T("ai.maxConcurrency"), pr.MaxConcurrency, 0, 1000, true, i18n.T("aiOptions.default"), locked, func(v *float64) { pr.MaxConcurrency = v })
		for _, field := range []struct {
			key string
			v   *float64
			max float64
		}{{"maxRPM", &pr.MaxRPM, 10000}, {"queueLimit", &pr.QueueLimit, 10000}, {"queueWait", &pr.QueueWait, 3600}} {
			numberRow(i18n.T("ai."+field.key), field.v, 0, field.max, true, i18n.T("ai.noRequestLimit"), locked, func(v *float64) { *field.v = value(v) })
		}
		var max *float64
		if s.MaxAccounts != nil {
			n := float64(*s.MaxAccounts)
			max = &n
		}
		numberRow(i18n.T("ai.maxAccounts"), max, 0, 1024, true, i18n.T("aiOptions.default"), locked, func(v *float64) {
			s.MaxAccounts = nil
			if v != nil {
				n := int(*v)
				s.MaxAccounts = &n
			}
		})
		kit.Toggle(&s.CapStop, i18n.T("ai.capStop"), "").Disabled(locked)
		kit.Toggle(&s.CapCareful, i18n.T("ai.capCareful"), "").Disabled(locked)
		kit.Toggle(&s.CountFree, i18n.T("ai.countFree"), i18n.T("ai.countFreeHint")).Disabled(locked)
	})
	kit.Group(nil, i18n.T("aiComplete.rest"), i18n.T("aiComplete.restHint"), func() {
		quota, cap := float64(s.QuotaRest), float64(s.RestCap)
		numberRow(i18n.T("aiComplete.quotaRest"), &quota, 0, 525600, true, "0", locked, func(v *float64) { s.QuotaRest = int(value(v)) })
		numberRow(i18n.T("aiComplete.restCap"), &cap, -1, 525600, true, "0", locked, func(v *float64) { s.RestCap = int(value(v)) })
		kit.Stack("", i18n.T("aiComplete.quotaResetAtHint"), func() { nativeText(i18n.T("aiComplete.quotaResetAt"), &s.QuotaResetAt, locked) })
	})
	kit.Group(nil, i18n.T("aiOptions.price"), "", func() {
		kit.Stack("", "", func() {
			nativeSelect(i18n.T("ai.billingKind"), &s.Billing, options("", i18n.T("ai.automatic"), "plan", i18n.T("ai.billingPlan"), "payg", i18n.T("ai.billingPAYG")), locked)
		})
		var rate *float64
		if s.PriceRate != 0 {
			rate = &s.PriceRate
		}
		// Zero means the regular price, not free requests.
		numberRow(i18n.T("ai.priceRate"), rate, 0, 1000, false, "1", locked, func(v *float64) { s.PriceRate = value(v) })
		if pr.AuthMode == "api-key" {
			var topUp *float64
			if s.TopUpRate > 0 {
				topUp = &s.TopUpRate
			}
			numberRowHelp(upstreamT("Top-up rate"), upstreamT("What one dollar of the relay cost you, in US dollars, like 0.01 for ¥7 per $100. Each key's group rate is read from the relay, and its calls cost the two multiplied"), topUp, .0001, 1000, false, "0.01", locked, func(v *float64) { s.TopUpRate = value(v) })
			if s.TopUpRate > 0 {
				// Upstream shows the read interval only while a top-up rate is set.
				var hours *float64
				if s.RateReadHours > 0 {
					h := float64(s.RateReadHours)
					hours = &h
				}
				numberRow(upstreamT("Read rates every (hours)"), hours, 1, 168, true, "6", locked, func(v *float64) { s.RateReadHours = int(value(v)) })
			}
			kit.Stack(i18n.T("ai.keyPlan"), "", func() {
				kit.TextInput(&s.KeyPlan).Style(style.Width(style.Fill)).Label(i18n.T("ai.keyPlan")).Disabled(locked)
			})
		}
	})
	kit.Section(nil, i18n.T("ai.rateWindows"), i18n.T("ai.rateWindowsHint"), func() {
		if len(s.RateWindows) == 0 {
			kit.Help(i18n.T("aiOptions.noWindows"))
		}
		remove := -1

		for i := range s.RateWindows {
			w := &s.RateWindows[i]
			kit.Panel(func() {
				kit.Row(kit.Itoa(i+1), "", func() {

					kit.IconButton(icons.Trash2, i18n.T("aiOptions.removeWindow")).Disabled(locked).OnClick(bindui.Action(func() {
						remove = i
					}))
				})
				kit.Stack("", "", func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.Wrap(true)).Children(func() {
						ui.Column().Style(style.Basis(180), style.Grow(1)).Children(func() { nativeText(i18n.T("aiOptions.start"), &w.Start, locked) })
						ui.Column().Style(style.Basis(180), style.Grow(1)).Children(func() { nativeText(i18n.T("aiOptions.end"), &w.End, locked) })
					})
				})
				numberRow(i18n.T("ai.priceRate"), &w.Rate, .001, 1000, false, "1", locked, func(v *float64) { w.Rate = value(v) })
				kit.Stack(i18n.T("aiOptions.days"), i18n.T("aiOptions.allDays"), func() {
					ui.Row().Style(style.Gap(12), style.Wrap(true)).Children(func() {
						for day, name := range []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"} {
							on := slices.Contains(w.Days, day)

							bindui.Checkbox(&on, i18n.T("aiNative.day."+name)).Key(day).Disabled(locked).OnChange(bindui.Action(func() {
								if on {
									w.Days = append(w.Days, day)
								} else {
									w.Days = slices.DeleteFunc(w.Days, func(v int) bool { return v == day })
								}
							}))
						}
					})
				})
			}).Key(i)

		}
		if remove >= 0 {
			s.RateWindows = slices.Delete(s.RateWindows, remove, remove+1)
		}

		kit.Button(i18n.T("aiOptions.addWindow"), icons.Plus, false).Disabled(locked || len(s.RateWindows) >= 8).OnClick(bindui.Action(func() {
			s.RateWindows = append(s.RateWindows, ai.RateWindow{Start: "09:00", End: "18:00", Rate: 1})
		}))
	})
}
