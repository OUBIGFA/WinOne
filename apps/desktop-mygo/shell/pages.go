package shell

import (
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/bindui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
)

// pageSpec is one page of the sidebar.
type pageSpec struct {
	id     string
	title  string // i18n key
	icon   *ui.SVG
	layout core.Layout
	// footer pages sit at the bottom of the sidebar; separated marks the
	// first page after the divider there.
	footer, separated bool
	make              func(env *core.Env) core.Page
}

// registry lists every page in the sidebar's order: Home and the features
// above (Home lists the same features in the same order, which its test
// checks), then Interconnect, AI services and Settings at the bottom.
var registry []pageSpec

// Register adds or replaces the constructor of a page; page packages call
// it from init through the window's page list.
func Register(id string, layout core.Layout, make func(env *core.Env) core.Page) {
	for i := range registry {
		if registry[i].id == id {
			registry[i].make, registry[i].layout = make, layout
			return
		}
	}
	panic("shell: unknown page " + id)
}

func init() {
	registry = []pageSpec{
		{id: "overview", title: "nav.overview", icon: icons.House},
		{id: "capture", title: "nav.capture", icon: icons.ScanLine},
		{id: "selection", title: "nav.selection", icon: icons.MousePointer2},
		{id: "quick-assistant", title: "nav.quick-assistant", icon: icons.Zap},
		{id: "wintray", title: "nav.wintray", icon: icons.LaptopMinimal},
		{id: "convenience", title: "nav.convenience", icon: icons.Widget2},
		{id: "interconnect", title: "interconnect.title", icon: icons.FolderUp, footer: true},
		{id: "ai-services", title: "ai.serviceTitle", icon: icons.Astroid, footer: true, separated: true},
		{id: "settings", title: "nav.settings", icon: icons.Settings, footer: true},
	}
}

func pages() []pageSpec { return registry }

func spec(id string) pageSpec {
	for _, p := range registry {
		if p.id == id {
			return p
		}
	}
	return registry[0]
}

// unavailable is the state of a page that has no view yet.
func unavailable(env *core.Env, s pageSpec) core.Page {
	return core.PageFunc(func() {
		kit.Empty(s.icon, i18n.T("shell.unavailable"), i18n.T("shell.unavailableHint"), func() {
			kit.Button(i18n.T("common.back"), nil, false).OnClick(bindui.Action(func() {
				env.Navigate("overview", nil)
			}))
		})
	})
}

// PageInfo describes a page of the sidebar for other pages, as the
// default page setting lists them.
type PageInfo struct {
	ID string
	// Title is the page's i18n key.
	Title string
	Icon  *ui.SVG
	// Footer pages sit at the bottom of the sidebar; the others, after
	// Home, are the features Home lists.
	Footer bool
}

// Catalog lists the sidebar's pages in its order.
func Catalog() []PageInfo {
	catalog := make([]PageInfo, len(registry))
	for i, p := range registry {
		catalog[i] = PageInfo{ID: p.id, Title: p.title, Icon: p.icon, Footer: p.footer}
	}
	return catalog
}

// Features lists the features at the top of the sidebar after Home, in
// its order: what Home lists.
func Features() []PageInfo {
	var features []PageInfo
	for _, page := range Catalog() {
		if !page.Footer && page.ID != "overview" {
			features = append(features, page)
		}
	}
	return features
}
