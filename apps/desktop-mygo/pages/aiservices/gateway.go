package aiservices

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
	"winone/internal/ai"
)

// gatewayStatus is the local gateway's settings and state. models nil
// offers every enabled model; a list offers those, and none when empty.
type gatewayStatus struct {
	ai.GatewayNetwork
	Revision         float64                `json:"revision"`
	Enabled          bool                   `json:"enabled"`
	Native           bool                   `json:"native"`
	BareModelIDs     bool                   `json:"bareModelIDs"`
	BareModelIDsOnly bool                   `json:"bareModelIDsOnly"`
	Port             float64                `json:"port"`
	Running          bool                   `json:"running"`
	HasKey           bool                   `json:"hasKey"`
	BaseURL          string                 `json:"baseUrl"`
	LANURLs          []string               `json:"lanUrls,omitempty"`
	Error            string                 `json:"error,omitempty"`
	Models           *[]widgets.AISelection `json:"models"`
}

// gatewayPanel is the local gateway: its own settings, saved apart from
// the AI configuration. It stays while the page shows other tabs, so its
// draft does too.
type gatewayPanel struct {
	connectOpen, networkOpen, historyOpen            bool
	calls                                            gatewayCalls
	callsShown                                       int
	flavor, snippetLanguage, snippetOS, exampleModel string
	tab                                              int
	history                                          gatewayHistoryPanel
	access                                           gatewayAccessPanel
	network                                          ai.GatewayNetwork
	fields                                           fields
	env                                              *core.Env
	saved                                            *gatewayStatus
	enabled                                          bool
	native                                           bool
	bareMode                                         string
	port                                             string
	models                                           *[]widgets.AISelection
	working                                          bool
	saving                                           bool
	loading                                          bool
	err                                              string
	key                                              string
	query                                            string
	list                                             *ui.ScrollState
	height                                           float32
	read                                             int
	viewer, runtimeURL, runtimeError                 string
	runtimeLoading                                   bool
	// interfaces shows the supported interfaces.
	interfaces bool
}

func newGatewayPanel(env *core.Env) *gatewayPanel {
	g := &gatewayPanel{env: env, height: 400, fields: fields{}}
	if h := readUIState(env.Directory).GatewayHeight; h >= 160 && h <= 1200 {
		g.height = h
	}
	return g
}

func (g *gatewayPanel) dirty() bool {
	on, only := g.bareMode != "off", g.bareMode == "only"
	return g.saved != nil && (g.saved.Enabled != g.enabled || g.saved.Native != g.native || strconv.FormatFloat(g.saved.Port, 'f', -1, 64) != g.port ||
		g.saved.BareModelIDs != on || g.saved.BareModelIDsOnly != only ||
		!equal(g.models, g.saved.Models) || !equal(g.network, g.saved.GatewayNetwork))
}

func (g *gatewayPanel) Report() {
	g.env.Activity.Report("ai-gateway", g.dirty(), g.working, func() {
		if g.saved != nil {
			g.accept(*g.saved)
		}
	})
}

func (g *gatewayPanel) Close() {
	g.releaseRuntime()
	g.env.Activity.Report("ai-gateway-access", false, false, nil)
	g.read++
	g.env.Activity.Report("ai-gateway", false, false, nil)
}

func (g *gatewayPanel) accept(status gatewayStatus) {
	g.saved = &status
	g.enabled, g.port, g.key = status.Enabled, strconv.FormatFloat(status.Port, 'f', -1, 64), ""
	g.native = status.Native
	g.bareMode = "off"
	if status.BareModelIDs {
		g.bareMode = "on"
		if status.BareModelIDsOnly {
			g.bareMode = "only"
		}
	}
	g.network = status.GatewayNetwork
	g.network.AllowIPs = append([]string(nil), status.AllowIPs...)
	g.network.CORSOrigins = append([]string(nil), status.CORSOrigins...)
	g.fields = fields{}
	g.models = nil
	if status.Models != nil {
		copied := append([]widgets.AISelection{}, *status.Models...)
		g.models = &copied
	}
}

// load reads the gateway's status; it holds the form, never navigation.
func (g *gatewayPanel) load() {
	g.read++
	owner := g.read
	g.loading, g.err = true, ""
	core.Go(g.env, func() (gatewayStatus, error) {
		var status gatewayStatus
		err := g.env.Host.CallCompletingInto("capture.ai.gateway.get", nil, &status)
		return status, err
	}, func(status gatewayStatus, err error) {
		if owner != g.read {
			return
		}
		g.loading = false
		if err != nil {
			g.err = err.Error()
			return
		}
		g.accept(status)
	})
}

var gatewayPort = regexp.MustCompile(`^[0-9]+$`)

func (g *gatewayPanel) save(resetKey bool) {
	if g.saved == nil || g.working {
		return
	}
	port, err := strconv.Atoi(g.port)
	if !gatewayPort.MatchString(g.port) || err != nil || port < 1024 || port > 65535 {
		g.err = i18n.T("gateway.portError")
		return
	}
	g.working, g.saving, g.err = true, true, ""
	submitted := core.CopyEdit(g.edit())
	params := core.CopyEdit(map[string]any{"settings": map[string]any{"revision": g.saved.Revision, "enabled": g.enabled, "native": g.native, "port": port, "models": g.models, "lan": g.network.LAN, "allowIPs": g.network.AllowIPs, "corsOrigins": g.network.CORSOrigins,
		"bareModelIDs": g.bareMode != "off", "bareModelIDsOnly": g.bareMode == "only"},
		"resetKey": resetKey})
	modeChanged := g.saved.BareModelIDs != (g.bareMode != "off") || g.saved.BareModelIDsOnly != (g.bareMode == "only")
	core.Go(g.env, func() (gatewayStatus, error) {
		var status gatewayStatus
		err := g.env.Host.CallCompletingInto("capture.ai.gateway.save", params, &status)
		return status, err
	}, func(status gatewayStatus, err error) {
		g.working, g.saving = false, false
		if err != nil {
			// The form stays, so a port that could not be bound can be
			// changed and saved again.
			g.err = err.Error()
			return
		}
		mode := "off"
		if status.BareModelIDs {
			mode = "on"
			if status.BareModelIDsOnly {
				mode = "only"
			}
		}
		next := core.SavedEdit(submitted, g.edit(), gatewayEdit{status.Enabled, status.Native, strconv.FormatFloat(status.Port, 'f', -1, 64), mode, status.Models, status.GatewayNetwork})
		g.saved = &status
		g.enabled, g.native, g.port, g.bareMode, g.models, g.network = next.Enabled, next.Native, next.Port, next.Mode, next.Models, next.Network
		if modeChanged {
			g.releaseRuntime()
		}
		g.env.Toast(i18n.T("common.saved"))
	})
}

// gatewayEdit keeps raw input (including an unfinished port) independent of
// the status returned by an older background save.
type gatewayEdit struct {
	Enabled, Native bool
	Port, Mode      string
	Models          *[]widgets.AISelection
	Network         ai.GatewayNetwork
}

func (g *gatewayPanel) edit() gatewayEdit {
	return gatewayEdit{g.enabled, g.native, g.port, g.bareMode, g.models, g.network}
}

// accessKey shows the access key, or copies it.
func (g *gatewayPanel) accessKey(services *ui.Context, copy bool) {
	g.working, g.err = true, ""
	core.Go(g.env, func() (string, error) {
		var result struct {
			Key string `json:"key"`
		}
		err := g.env.Host.CallCompletingInto("capture.ai.gateway.key", nil, &result)
		if err == nil && result.Key == "" {
			err = errors.New(i18n.T("gateway.copyFailed"))
		}
		return result.Key, err
	}, func(key string, err error) {
		g.working = false
		if err != nil {
			g.err = err.Error()
			return
		}
		if copy {
			services.WriteClipboard(key)
			g.env.Toast(i18n.T("gateway.copied"))
			return
		}
		g.key = key
	})
}

// View is the gateway's settings, connection and models. providers are
// the saved ones: the gateway offers only saved models.
func (g *gatewayPanel) View(providers []widgets.AIProvider, owners ...*page) {
	g.Report()
	g.ensureRuntime()
	if g.runtimeError != "" {
		kit.Notice(kit.Failure, "", g.runtimeError, func() {
			kit.Button(i18n.T("common.retry"), icons.RefreshCw, false).OnClick(bindui.Action(func() {
				g.releaseRuntime()
				g.ensureRuntime()
			}))
		})
	}
	busy := g.working || g.loading
	if g.saved == nil && !busy && g.err == "" {
		g.load()
	}
	if g.err != "" {
		kit.Notice(kit.Failure, "", g.err, func() {

			if g.saved == nil {
				kit.Button(i18n.T("common.retry"), icons.RefreshCw, false).Disabled(busy).OnClick(bindui.Action(func() {
					g.load()
				}))
			}
		})
	}
	if g.saved == nil {
		if g.err == "" {
			kit.Status(i18n.T("gateway.loading"))
		}
		return
	}
	s := g.saved
	dirty := g.dirty()
	g.env.Persistence.Bind(
		core.Action{Label: i18n.T("gateway.save"), ID: "ai-gateway", State: func() core.SaveState {
			port, err := strconv.Atoi(g.port)
			return core.SaveState{Key: core.EditKey(g.edit()), Dirty: g.dirty(), Saving: g.saving, Blocked: g.working && !g.saving || err != nil || !gatewayPort.MatchString(g.port) || port < 1024 || port > 65535, Error: g.err}
		},
			Run: func() { g.save(false) }},
		core.Action{Disabled: busy || !dirty, Run: func() { g.accept(*s) }},
	)
	if s.Error != "" {
		kit.Notice(kit.Failure, "", s.Error, func() {
			kit.Button(i18n.T("common.retry"), icons.RefreshCw, g.working).Disabled(busy || dirty).OnClick(bindui.Action(func() {
				g.save(false)
			}))
		})
	}

	// The order follows a first setup: turn the gateway on, choose what it
	// offers, then connect a client. Keys, network rules and records are
	// for later and stay folded or below.
	ui.Column().Style(style.Width(style.Fill), style.Gap(kit.GroupGap)).Disabled(g.loading || g.working && !g.saving).Children(func() {
		kit.Group(icons.Server, i18n.T("settingsDesign.gatewayRun"), i18n.T("gateway.hint"), func() {
			kit.Toggle(&g.enabled, i18n.T("gateway.enable"), "")
			kit.Row(i18n.T("gateway.port"), kit.Visible(completeT("gatewayListenHint")), func() {
				kit.TextInput(&g.port).Style(style.Width(160)).Label(i18n.T("gateway.port"))
			})
			kit.Row(i18n.T("gateway.status"), "", func() {
				if s.Running {
					kit.SuccessBadge(i18n.T("gateway.running"))
				} else {
					kit.Badge(i18n.T("gateway.stopped"), kit.Info)
				}
				kit.Button(i18n.T("common.refresh"), icons.RefreshCw, g.loading).Disabled(dirty).OnClick(bindui.Action(func() {
					g.load()
				}))
				// A stopped worker may have no error text. Keep an explicit
				// restart/stop retry without silently reapplying saved settings.
				if s.Running != s.Enabled && s.Error == "" {
					kit.Button(i18n.T("common.retry"), icons.RefreshCw, g.working).Disabled(busy || dirty).OnClick(bindui.Action(func() {
						g.save(false)
					}))
				}
			})
		})
		g.modelsView(providers, g.loading || g.working && !g.saving)
		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			g.connectView(providers, busy)
			kit.Disclosure(accessT("networkTab"), "", &g.networkOpen, func() {
				kit.Stack(i18n.T("aiSync.bareModelIDs"), i18n.T("aiSync.bareModelIDsHint"), func() {
					kit.Segmented(&g.bareMode, options("off", i18n.T("aiSync.bareOff"), "on", i18n.T("aiSync.bareAlongside"), "only", i18n.T("aiSync.bareOnly")), i18n.T("aiSync.bareModelIDs"))
				})
				kit.Toggle(&g.network.LAN, completeT("gatewayLAN"), kit.Visible(completeT("gatewayLANHint"))).Disabled(g.loading || g.working && !g.saving)
				if g.network.LAN {
					kit.Stack("", "", func() {
						nativeList(g.fields, "gatewayIPs", completeT("gatewayIPs"), &g.network.AllowIPs, g.loading || g.working && !g.saving)
						kit.HelpHint(completeT("gatewayIPsHint"))
					})
				}
				kit.Stack("", "", func() {
					nativeList(g.fields, "gatewayOrigins", completeT("gatewayOrigins"), &g.network.CORSOrigins, g.loading || g.working && !g.saving)
					kit.Help(completeT("gatewayOriginsHint"))
				})
				kit.Toggle(&g.native, accessT("native"), kit.Visible(accessT("nativeHint"))).Disabled(g.loading || g.working && !g.saving)
			})
		})
		if len(owners) > 0 {
			g.access.View(owners[0])
			g.recentCallsView(owners[0])
			kit.Disclosure(accessT("historyTab"), "", &g.historyOpen, func() {
				g.history.View(owners[0])
			})
		}
	})
}

// gatewayEntry is a row of the gateway's model list: a provider's heading
// with its models below, indented.
type gatewayEntry struct {
	provider *widgets.AIProvider
	model    string // "" for the heading
	models   []string
}

func route(s widgets.AISelection) string { return s.Provider + "/" + s.Model }

// modelsView chooses the models the gateway offers, apart from the models
// features use: grouped by provider, with names and marks, never route
// IDs. Saving none offers none.
func (g *gatewayPanel) modelsView(providers []widgets.AIProvider, disabled bool) {
	var all []widgets.AISelection
	for _, pr := range providers {
		if pr.Off {
			continue
		}
		for _, model := range pr.Models {
			all = append(all, widgets.AISelection{Provider: pr.ID, Model: model})
		}
	}
	enabled := map[string]bool{}
	source := all
	if g.models != nil {
		source = *g.models
	}
	for _, s := range source {
		enabled[route(s)] = true
	}
	count := 0
	for _, s := range all {
		if enabled[route(s)] {
			count++
		}
	}
	set := func(next map[string]bool) {
		chosen := []widgets.AISelection{}
		for _, s := range all {
			if next[route(s)] {
				chosen = append(chosen, s)
			}
		}
		g.models = &chosen
	}
	toggle := func(items []widgets.AISelection, on bool) {
		next := map[string]bool{}
		for k, v := range enabled {
			next[k] = v
		}
		for _, s := range items {
			next[route(s)] = on
		}
		set(next)
	}
	terms := strings.Fields(strings.ToLower(g.query))
	var entries []gatewayEntry
	for i := range providers {
		pr := &providers[i]
		if pr.Off {
			continue
		}
		var matched []string
		for _, model := range pr.Models {
			text := pr.Name + " " + widgets.ModelLabel(pr, model)
			if widgets.IsFreeModel(pr, model) {
				text += " " + i18n.T("ai.free")
			}
			text = strings.ToLower(text)
			match := true
			for _, term := range terms {
				match = match && strings.Contains(text, term)
			}
			if match {
				matched = append(matched, model)
			}
		}
		if len(matched) == 0 {
			continue
		}
		entries = append(entries, gatewayEntry{provider: pr, models: matched})
		for _, model := range matched {
			entries = append(entries, gatewayEntry{provider: pr, model: model})
		}
	}
	kit.Section(icons.ListChecks, i18n.T("gateway.models"), "", func() {
		if len(all) == 0 {
			kit.Help(i18n.T("gateway.empty"))
			return
		}
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			kit.Panel(func() {
				// Search, then the count with the bulk actions, as a provider's
				// model list lays them out.
				ui.Row().Style(style.Width(style.Fill), style.Padding(12, kit.RowPadX), style.Align(style.Center)).Children(func() {
					kit.TextInput(&g.query).Style(style.Width(style.Fill), style.MinWidth(0)).Placeholder(i18n.T("gateway.searchModels")).Label(i18n.T("gateway.searchModels"))
				})

				ui.Row().Style(style.Width(style.Fill), style.Padding(8, kit.RowPadX), style.Gap(8), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Background(style.Palette.Background.Alpha(0.45))).Children(func() {
					kit.Caption(i18n.T("gateway.enabledModels", "count", count, "total", len(all)))
					ui.Row().Style(style.Gap(4)).Role(ui.RoleGroup).Label(i18n.T("ai.modelBulkActions")).Children(func() {

						kit.GhostButton(i18n.T("ai.selectAll"), nil, false).Style(style.MinHeight(28), style.Padding(4, 8), style.Radius(kit.ItemRadius)).
							Description(i18n.T("ai.modelBulkScope")).
							Disabled(disabled || count == len(all)).OnClick(bindui.Action(func() {
							everything := append([]widgets.AISelection{}, all...)
							g.models = &everything
						}))
						kit.GhostButton(i18n.T("ai.selectNone"), nil, false).Style(style.MinHeight(28), style.Padding(4, 8), style.Radius(kit.ItemRadius)).
							Description(i18n.T("ai.modelBulkScope")).
							Disabled(disabled || count == 0).OnClick(bindui.Action(func() {
							g.models = &[]widgets.AISelection{}
						}))
					})
				})
				if g.list == nil {
					g.list = ui.NewScrollState()
				}

				list := ui.List(entries, func(v gatewayEntry) string { return v.provider.ID + "\x00" + v.model }, func(entry gatewayEntry, _ ui.ListRow) {
					pr := entry.provider
					if entry.model == "" {
						chosen := 0
						var refs []widgets.AISelection
						for _, model := range pr.Models {
							ref := widgets.AISelection{Provider: pr.ID, Model: model}
							refs = append(refs, ref)
							if enabled[route(ref)] {
								chosen++
							}
						}
						on := chosen == len(pr.Models)

						box := bindui.CheckBase(&on).Style(style.Width(style.Fill), style.Padding(8, 12), style.Gap(12), style.Align(style.Center), style.Radius(kit.ItemRadius), style.Background(style.Palette.Surface)).Label(i18n.T("gateway.enableProvider", "provider", pr.Name)).Disabled(disabled)

						box.OnChange(bindui.Action(func() {
							toggle(refs, on)
						}))
						box.Children(func() {
							if chosen > 0 && chosen < len(pr.Models) {
								kit.PartialMark()
							} else {

								kit.CheckMark(on, box)
							}
							widgets.ProviderIcon(g.env, providerMark(pr), 16)
							ui.Text(pr.Name).Style(style.FontWeight(500), style.Grow(1), style.Shrink(1), style.MinWidth(0))
							kit.Caption(kit.Itoa(chosen) + " / " + kit.Itoa(len(pr.Models))).Style(style.NoShrink(true))
						})
						return
					}
					ref := widgets.AISelection{Provider: pr.ID, Model: entry.model}
					on := enabled[route(ref)]
					name := widgets.ModelLabel(pr, entry.model)

					box := bindui.CheckBase(&on).Style(style.Width(style.Fill), style.Padding(8, 12, 8, 36), style.Gap(8), style.Align(style.Center), style.Radius(kit.ItemRadius)).
						Label(pr.Name + " · " + name).Disabled(disabled)

					box.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))

					box.OnChange(bindui.Action(func() {
						toggle([]widgets.AISelection{ref}, on)
					}))
					box.Children(func() {

						kit.CheckMark(on, box)
						widgets.ModelIcon(g.env, entry.model, pr.ModelNames[entry.model], 16)
						ui.Text(name).Style(style.Shrink(1), style.MinWidth(0))
						if badges := widgets.ModelBadges(pr, entry.model); badges != nil {
							badges()
						}
					})
				}).TrackScroll(g.list).Style(style.Width(style.Fill), style.Height(g.height), style.Padding(8), style.Gap(4)).
					Label(i18n.T("gateway.models")).Description(i18n.T("ai.resizeModelList"))
				list.Children(func() {
					if len(entries) == 0 {
						kit.Help(i18n.T("gateway.noMatchingModels")).Style(style.Padding(12))
					}
				})
			})
			g.height = resizeGrip(g.height, 160, 1200, func(height float32) {
				g.height = height
				writeUIState(g.env.Directory, func(s *uiState) { s.GatewayHeight = height })
			})
		})
	})
}

func providerMark(p *widgets.AIProvider) string {
	if p.Avatar != "" {
		return p.Avatar
	}
	return p.Icon
}

// Credentials stay inside Connect and use the original native key actions.
func (g *gatewayPanel) credentialsView(busy bool) {
	c := ui.Current()
	s := g.saved
	dirty := g.dirty()

	services := c
	kit.Stack(i18n.T("gateway.address"), "", func() {
		address := s.BaseURL
		kit.TextInput(&address).Style(style.Width(style.Fill)).ReadOnly(true).Label(i18n.T("gateway.address"))
	})
	for _, address := range s.LANURLs {
		kit.Stack(completeT("gatewayLANAddress"), "", func() {
			kit.TextInput(&address).Style(style.Width(style.Fill)).ReadOnly(true).Label(completeT("gatewayLANAddress"))
		})
	}
	kit.Stack(i18n.T("gateway.key"), kit.Visible(i18n.T("gateway.keyHint")), func() {
		placeholder := ""
		if s.HasKey {
			placeholder = "••••••••"
		}
		key := g.key
		kit.TextInput(&key).Style(style.Width(style.Fill)).ReadOnly(true).Placeholder(placeholder).Label(i18n.T("gateway.key"))
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
			label, icon := "gateway.showKey", icons.Eye
			if g.key != "" {
				label, icon = "gateway.hideKey", icons.EyeOff
			}

			kit.Button(i18n.T(label), icon, false).Disabled(!s.HasKey).OnClick(bindui.Action(func() {
				if g.key != "" {
					g.key = ""
				} else {
					g.accessKey(services, false)
				}
			}))
			kit.Button(i18n.T("gateway.copyKey"), icons.Copy, false).Disabled(!s.HasKey).OnClick(bindui.Action(func() {
				g.accessKey(services, true)
			}))
			kit.Button(i18n.T("gateway.resetKey"), icons.RotateCcw, false).Disabled(dirty).OnClick(bindui.Action(func() {
				g.save(true)
			}))
		})
	})
}
