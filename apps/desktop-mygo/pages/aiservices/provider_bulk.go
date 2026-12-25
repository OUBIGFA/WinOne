package aiservices

import (
	"strings"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
)

// Selection is local to each provider tab. The dialog's final action changes
// only the shared draft; the existing save still commits the whole edit once.
func (p *page) providerBulkDialog() {
	c := ui.Current()
	if !p.bulkProvidersOpen || p.draft == nil || p.tab != tabCustom && p.tab != tabAccounts {
		return
	}
	if p.bulkProviderSelection == nil {
		p.bulkProviderSelection = map[int]map[string]bool{}
		p.bulkProviderSearch = map[int]string{}
	}
	selected := p.bulkProviderSelection[p.tab]
	if selected == nil {
		selected = map[string]bool{}
		p.bulkProviderSelection[p.tab] = selected
	}
	providers := p.sectionProviders()
	count := 0
	for _, pr := range providers {
		if selected[pr.ID] {
			count++
		}
	}
	query := p.bulkProviderSearch[p.tab]
	title := "aiBulkProviders.titleCustom"
	if p.tab == tabAccounts {
		title = "aiBulkProviders.titleAccounts"
	}
	locked := p.locked()
	confirmed := kit.Dialog(&p.bulkProvidersOpen, kit.DialogOptions{
		Title:   i18n.T(title),
		Confirm: i18n.T("aiBulkProviders.remove"), Cancel: i18n.T("common.cancel"), Danger: true,
		ConfirmDisabled: locked || count == 0, Busy: locked, Width: 560,
		Note: i18n.T("aiBulkProviders.selected", "count", count, "total", len(providers)),
		Header: func() {
			kit.Help(i18n.T("aiExperience.selectionHint"))
			kit.TextInput(&query).Style(s.Width(s.Fill)).Label(i18n.T("aiBulkProviders.search")).Placeholder(i18n.T("aiBulkProviders.search")).AutoFocus().Disabled(locked).OnChange(func() { p.bulkProviderSearch[p.tab] = query })
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {

				kit.GhostButton(i18n.T("aiBulkProviders.all"), icons.Check, false).Disabled(locked || count == len(providers)).OnClick(bindui.Action(func() {
					for _, pr := range providers {
						selected[pr.ID] = true
					}
				}))
				kit.GhostButton(i18n.T("aiBulkProviders.none"), icons.X, false).Disabled(locked || count == 0).OnClick(bindui.Action(func() {
					clear(selected)
				}))
			})
		},
		Body: func() {
			query := strings.ToLower(strings.TrimSpace(query))
			shown := 0
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for index, pr := range providers {
					name := pr.Name
					if strings.TrimSpace(name) == "" {
						name = i18n.T("aiBulkProviders.unnamed", "number", index+1)
					}
					if !strings.Contains(strings.ToLower(name), query) {
						continue
					}
					shown++
					on := selected[pr.ID]

					row := bindui.CheckBase(&on).Key(pr.ID).Style(s.Width(s.Fill), s.MinHeight(52), s.Gap(12), s.Padding(12), s.Radius(c.Theme().Radius), s.Align(s.Center)).Label(i18n.T("aiBulkProviders.pick", "name", name)).Disabled(locked)

					row.OnChange(bindui.Action(func() {
						if on {
							selected[pr.ID] = true
						} else {
							delete(selected, pr.ID)
						}
					}))

					row.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
					row.Children(func() {

						kit.CheckMark(on, row)
						widgets.ProviderIcon(p.env, pr.mark(), 20)
						kit.Label(name).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
						kit.Caption(i18n.T("aiBulkProviders.models", "count", len(pr.Models))).Style(s.NoShrink(true), s.SingleLine(true))
					})
				}
			})
			if shown == 0 {
				kit.Help(i18n.T("aiBulkProviders.noMatch"))
			}
		},
	})
	if !confirmed {
		return
	}
	// Snapshot the selected IDs before remove compacts the provider slice.
	var ids []string
	keep := ""
	if current := p.current(); current != nil {
		keep = current.ID
	}
	for _, pr := range providers {
		if selected[pr.ID] {
			ids = append(ids, pr.ID)
		}
	}
	for _, id := range ids {
		p.remove(id)
		delete(selected, id)
	}
	if p.draft.Value.find(keep) != nil {
		p.selected = keep
	}
	p.bulkProvidersOpen = false
}
