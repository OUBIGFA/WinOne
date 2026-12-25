package aiservices

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"winone/internal/ai"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
)

// modelTest is the result of testing one model with the editor's
// connection.
type modelTest struct {
	Account  string `json:"account,omitempty"`
	Model    string `json:"model,omitempty"`
	OK       *bool  `json:"ok"`
	MS       int    `json:"ms"`
	Protocol string `json:"protocol,omitempty"`
	Status   int    `json:"status,omitempty"`
	Error    string `json:"error,omitempty"`
	Queued   string `json:"queued,omitempty"`
}

// discovered is a model a catalog lists.
type discovered struct {
	ID       string          `json:"id"`
	Name     string          `json:"name,omitempty"`
	Icon     string          `json:"icon,omitempty"`
	Free     bool            `json:"free,omitempty"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
}

// modelsPanel is a provider's models: discovery, manual entry, which ones
// features may use, connectivity tests and each model's settings.
// Discovery replaces the catalog; checking a model enables it.
type modelsPanel struct {
	p        *page
	id       string
	query    string
	fetching bool
	testing  bool
	err      string
	tested   map[string]modelTest
	notice   string
	// clients are the agent clients a model can be tested as, with why
	// one cannot; nil until a test reported them.
	clients      map[string]string
	editing      string
	settingsTab  int
	modelHeaders []*headerRow
	headersFor   string
	rows         *ui.ScrollState
	height       float32
	// fields are the model settings' typed texts; tierOpen shows the
	// long-context price of the model tierFor.
	fields   fields
	tierOpen bool
	tierFor  string
	closed   bool
}

func newModelsPanel(p *page, pr *provider) *modelsPanel {
	return &modelsPanel{p: p, id: pr.ID, tested: map[string]modelTest{}, fields: fields{}, height: modelListHeight(p.env.Directory, pr.ID)}
}

func (m *modelsPanel) Close() { m.closed = true }

func (m *modelsPanel) working() bool { return m.fetching || m.testing }

// connectionSaved reports whether the provider's connection is the saved
// one: then the Host reads it, else the editor sends its unsaved form.
func (p *page) connectionSaved(pr *provider) bool {
	if p.saved == nil {
		return false
	}
	old := p.saved.Value.find(pr.ID)
	return old != nil && pr.AuthMode == old.AuthMode && pr.Agent == old.Agent && pr.AgentBackend == old.AgentBackend && pr.AgentPlugin == old.AgentPlugin &&
		pr.Preset == old.Preset && pr.PresetRegion == old.PresetRegion && pr.BaseURL == old.BaseURL && pr.Protocol == old.Protocol &&
		p.keys[pr.ID] == nil && equal(pr.Keys, old.Keys) && equal(pr.KeyPolicy, old.KeyPolicy) && equal(pr.Headers, old.Headers) && equal(pr.ProviderPreferences, old.ProviderPreferences)
}

// connectionPayload names the provider for discovery and tests: a saved
// connection by its ID, an unsaved one with its form and new keys, which
// the Host uses without saving.
func (p *page) connectionPayload(pr *provider) map[string]any {
	payload := map[string]any{"provider": pr.ID}
	if p.connectionSaved(pr) {
		return payload
	}
	if pr.AuthMode == "account" {
		payload["draft"] = draftAgent{Agent: pr.Agent, AgentBackend: pr.AgentBackend, AgentPlugin: pr.AgentPlugin, Preferences: &pr.ProviderPreferences, Models: pr.Models, Headers: pr.Headers, LimitRestOff: pr.LimitRestOff, AdditionalTools: pr.AdditionalTools}
		return payload
	}
	protocol := pr.Protocol
	if protocol == "" {
		protocol = "chat"
	}
	// Embed every typed provider option in the draft, as the saved Host DTO
	// does. A discovery/test must execute what the user currently sees.
	encoded, _ := json.Marshal(pr.ProviderPreferences)
	connection := map[string]any{}
	_ = json.Unmarshal(encoded, &connection)
	connection["protocol"], connection["baseUrl"], connection["keys"] = protocol, pr.BaseURL, pr.slots()
	connection["models"] = pr.Models
	if pr.Headers != nil {
		connection["headers"] = pr.Headers
	}
	if pr.LimitRestOff {
		connection["limitRestOff"] = true
	}
	if pr.AdditionalTools {
		connection["additionalTools"] = true
	}
	if pr.Preset != "" {
		connection["preset"] = pr.Preset
	}
	if pr.PresetRegion != "" {
		connection["presetRegion"] = pr.PresetRegion
	}
	if pr.KeyPolicy != nil {
		connection["keyPolicy"] = pr.KeyPolicy
	}
	payload["connection"] = connection
	if edits := p.keys[pr.ID]; edits != nil {
		payload["keyUpdates"] = edits
	}
	return payload
}

// canFetch reports whether the provider can list models: an account, or a
// connection with an address.
func canFetch(pr *provider) bool {
	return !pr.ListOff && canTest(pr)
}

// Turning off discovery does not turn off requests to manually entered models.
func canTest(pr *provider) bool {
	return pr.AuthMode == "account" || strings.TrimSpace(pr.BaseURL) != ""
}

// test tests models with the editor's connection, as Magpie's
// provider/test does: nothing is saved, and every model must have a
// result for the test to count.
func (m *modelsPanel) test(pr *provider, models []string, as string) {
	p := m.p
	if m.working() || len(models) == 0 {
		return
	}
	payload := p.connectionPayload(pr)
	payload["models"] = models
	if as != "" {
		payload["as"] = as
	}
	if pr.ModelMetadata != nil {
		payload["metadata"] = pr.ModelMetadata
	}
	m.testing, m.err, m.notice = true, "", ""
	p.modelBusy = true
	type reply struct {
		Results []modelTest       `json:"results"`
		Clients map[string]string `json:"clients"`
	}
	core.Go(p.env, func() (reply, error) {
		var r reply
		if err := p.env.Host.CallCompletingInto("capture.ai.models.test", payload, &r); err != nil {
			return r, err
		}
		if len(r.Results) != len(models) {
			return r, errors.New(i18n.T("ai.modelTestIncomplete"))
		}
		for _, result := range r.Results {
			if result.OK == nil {
				return r, errors.New(i18n.T("ai.modelTestIncomplete"))
			}
		}
		return r, nil
	}, func(r reply, err error) {
		m.testing, p.modelBusy = false, false
		if m.closed {
			return
		}
		if err != nil {
			m.err = err.Error()
			return
		}
		m.clients = r.Clients
		if m.clients == nil {
			m.clients = map[string]string{}
		}
		failed, queued := 0, 0
		for i, model := range models {
			m.tested[model] = r.Results[i]
			if !*r.Results[i].OK {
				failed++
			}
			if r.Results[i].Queued != "" {
				queued++
			}
		}
		key := "ai.modelTestsPassed"
		if failed > 0 {
			key = "ai.modelTestsFailed"
		}
		m.notice = i18n.T(key, "count", len(models), "failed", failed)
		if queued > 0 {
			m.notice = i18n.T("aiSync.modelTestsQueued", "count", len(models), "queued", queued, "failed", failed)
		}
	})
}

// fetch replaces the catalog with the vendor's current list. A list is a
// snapshot: names, prices and metadata of retired models go with them.
// An account's plugin may list nothing for a while, so its enabled models
// that left the list are paused, not forgotten; Select none forgets them.
func (m *modelsPanel) fetch(pr *provider) {
	p := m.p
	payload := p.connectionPayload(pr)
	m.fetching, m.err = true, ""
	p.modelBusy = true
	core.Go(p.env, func() ([]discovered, error) {
		var r struct {
			Models []discovered `json:"models"`
		}
		err := p.env.Host.CallCompletingInto("capture.ai.models.fetch", payload, &r)
		return r.Models, err
	}, func(found []discovered, err error) {
		m.fetching, p.modelBusy = false, false
		if m.closed {
			return
		}
		if err != nil {
			m.err = err.Error()
			return
		}
		if len(found) == 0 {
			return
		}
		p.change(m.id, func(t *provider) {
			// Share the catalog merge with background discovery so manual IDs
			// and edited fields have the same lifetime in both paths.
			raw, _ := json.Marshal(t)
			var snapshot ai.Provider
			if err := json.Unmarshal(raw, &snapshot); err != nil {
				m.err = err.Error()
				return
			}
			models := make([]ai.ModelOption, 0, len(found))
			for _, model := range found {
				var metadata ai.ModelMetadata
				if len(model.Metadata) > 0 && string(model.Metadata) != "null" {
					if err := json.Unmarshal(model.Metadata, &metadata); err != nil {
						m.err = err.Error()
						return
					}
				}
				models = append(models, ai.ModelOption{ID: model.ID, Name: model.Name, Free: model.Free, Metadata: metadata})
			}
			snapshot.RefreshModels(models)
			t.ModelDefaultsSeparated = snapshot.ModelDefaultsSeparated
			t.ModelRefreshAt, t.ModelRefreshError = time.Now(), ""
			t.AvailableModels, t.Models, t.Delisted = &snapshot.AvailableModels, snapshot.Models, &snapshot.Delisted
			t.ModelNames, t.ModelFree = snapshot.ModelNames, snapshot.ModelFree
			t.CatalogModels, t.ManualModels, t.CatalogMetadata = snapshot.CatalogModels, snapshot.ManualModels, snapshot.CatalogMetadata
			t.CatalogNames = snapshot.CatalogNames
			raw, _ = json.Marshal(snapshot.ModelMetadata)
			// JSON decoding merges into a non-nil map. Decode a fresh snapshot
			// so a retired model cannot survive as an unknown metadata key.
			var refreshed map[string]metadata
			if err := json.Unmarshal(raw, &refreshed); err != nil {
				m.err = err.Error()
				return
			}
			t.ModelMetadata = refreshed
		})
		// Tests describe the previous list: test again after discovery.
		m.tested, m.notice, m.clients, m.editing = map[string]modelTest{}, "", nil, ""
	})
}

// View shows the models of pr.
func (m *modelsPanel) View(pr *provider) {
	p := m.p
	disabled := p.saving || p.loading || p.accountBusy || (pr.AuthMode == "account" && p.accountLoading)
	working := m.working()
	fetchable := canFetch(pr)
	all := pr.available()
	id := pr.ID
	ui.Column().Style(style.Width(style.Fill), style.Gap(kit.HeadingGap)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.GapX(16), style.GapY(12), style.Wrap(true), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Basis(220), style.Grow(1), style.MinWidth(0)).Children(func() {
				kit.SectionHeading(nil, i18n.T("ai.models"), "")
			})
			ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
				// Fetching comes first, as a list is filled before it is tested;
				// it is the primary action while the list is still empty.
				fetch := kit.Button
				if len(all) == 0 && fetchable {
					fetch = kit.PrimaryButton
				}
				fetch(i18n.T("ai.fetchModels"), icons.RefreshCw, m.fetching).Disabled(disabled || working || !fetchable).OnClick(bindui.Action(func() {
					m.fetch(pr)
				}))
				kit.Button(i18n.T("ai.testModels"), icons.PlugZap, m.testing).Disabled(disabled || working || !canTest(pr) || len(pr.Models) == 0).OnClick(bindui.Action(func() {
					m.test(pr, append([]string{}, pr.Models...), "")
				}))
			})
		})
		if !canTest(pr) && len(all) > 0 {
			kit.Help(i18n.T("ai.connectionForModels"))
		}
		if m.err != "" {
			kit.Notice(kit.Failure, "", m.err, nil)
		}
		if m.notice != "" {
			kit.Help(m.notice).Role(ui.RoleStatus)
		}
		for _, client := range sortedKeys(m.clients) {
			reason := m.clients[client]
			if reason == "" {
				reason = i18n.T("ai.clientTestAvailable")
			}
			label := "ai.testAsClaude"
			if client == "codex" {
				label = "ai.testAsCodex"
			}
			kit.Help(i18n.T(label) + " · " + reason)
		}
		if n := len(value(pr.Delisted)); n > 0 {
			kit.Help(i18n.T("ai.delistedPicks", "count", n)).Role(ui.RoleStatus)
		}
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			kit.Panel(func() {
				ui.Row().Style(style.Width(style.Fill), style.Padding(12, kit.RowPadX), style.Gap(8), style.Align(style.Center)).Children(func() {
					kit.TextInput(&m.query).Style(style.Grow(1), style.MinWidth(144)).Placeholder(i18n.T("ai.findOrAddModel")).Label(i18n.T("ai.findOrAddModel")).
						Disabled(disabled || working)
					kit.Button(i18n.T("ai.addModel"), icons.Plus, false).Disabled(disabled || working || strings.TrimSpace(m.query) == "").OnClick(bindui.Action(func() {
						m.add(all)
					}))
				})

				ui.Row().Style(style.Width(style.Fill), style.Padding(8, kit.RowPadX), style.Gap(8), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Background(style.Palette.Background.Alpha(0.45))).Children(func() {
					kit.Caption(i18n.T("ai.enabledModels", "count", len(pr.Models)))
					ui.Row().Style(style.Gap(4)).Role(ui.RoleGroup).Label(i18n.T("ai.modelBulkActions")).Children(func() {
						kit.GhostButton(i18n.T("ai.selectAll"), nil, false).Style(style.MinHeight(28), style.Padding(4, 8), style.Radius(kit.ItemRadius)).
							Description(i18n.T("ai.modelBulkScope")).
							Disabled(disabled || working || len(all) == 0 || len(pr.Models) == len(all)).OnClick(bindui.Action(func() {
							p.change(id, func(t *provider) {
								everything := append([]string{}, all...)
								t.AvailableModels, t.Models = &everything, append([]string{}, all...)
							})
						}))
						paused := len(value(pr.Delisted)) > 0
						kit.GhostButton(i18n.T("ai.selectNone"), nil, false).Style(style.MinHeight(28), style.Padding(4, 8), style.Radius(kit.ItemRadius)).
							Description(i18n.T("ai.modelBulkScope")).
							Disabled(disabled || working || (len(pr.Models) == 0 && !paused)).OnClick(bindui.Action(func() {
							p.change(id, func(t *provider) {
								everything := append([]string{}, all...)
								t.AvailableModels, t.Models, t.Delisted = &everything, []string{}, &[]string{}
							})
						}))
					})
				})
				m.list(pr, all, disabled, working, fetchable)
			})
		})
		// Provider limits have one owner in Settings / Limits and billing.
		// The daily model list stays focused on choosing and testing models.
	})
	if m.editing != "" {
		m.settings(pr, disabled || working)
	}
}

// add enables a model typed into the search field.
func (m *modelsPanel) add(all []string) {
	model := strings.TrimSpace(m.query)
	if model == "" {
		return
	}
	if len(model) > 256 {
		m.err = i18n.T("ai.modelNameTooLong")
		return
	}
	m.p.change(m.id, func(t *provider) {
		available := unique(append(append([]string{}, all...), model))
		t.AvailableModels, t.Models = &available, unique(append(append([]string{}, t.Models...), model))
		t.ManualModels = unique(append(t.ManualModels, model))
	})
	m.query, m.err = "", ""
}

// list is the models matching the search, in a list the user can make
// taller or shorter; its height is kept per provider.
func (m *modelsPanel) list(pr *provider, all []string, disabled, working, fetchable bool) {
	c := ui.Current()
	p := m.p

	query := strings.ToLower(strings.TrimSpace(m.query))
	var visible []string
	for _, model := range all {
		if strings.Contains(strings.ToLower(model+" "+pr.ModelNames[model]), query) {
			visible = append(visible, model)
		}
	}
	enabled := make(map[string]bool, len(pr.Models))
	for _, model := range pr.Models {
		enabled[model] = true
	}
	picker := pr.picker()
	id := pr.ID
	if m.rows == nil {
		m.rows = ui.NewScrollState()
	}
	ui.Column().Style(style.Width(style.Fill)).Children(func() {

		list := ui.List(visible, func(v string) string { return v }, func(model string, _ ui.ListRow) {
			on := enabled[model]
			name := widgets.ModelLabel(&picker, model)
			result, tested := m.tested[model]
			row := ui.Column().Style(style.Width(style.Fill), style.Padding(4, 12), style.Radius(kit.ItemRadius)).Description(model)

			row.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))

			services := c
			menu := func(menu *ui.Menu) { m.menu(menu, services, pr, model, name, fetchable) }
			if !disabled && !working {
				row.ContextMenu(menu)
			}
			row.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
					check := on

					box := bindui.CheckBase(&check).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center), style.Padding(4, 0)).
						Label(name).Disabled(disabled || working)

					box.OnChange(bindui.Action(func() {
						p.change(id, func(t *provider) {
							everything := append([]string{}, all...)
							t.AvailableModels = &everything
							if check {
								t.Models = append(append([]string{}, t.Models...), model)
							} else {
								t.Models = slices.DeleteFunc(append([]string{}, t.Models...), func(v string) bool { return v == model })
							}
						})
					}))
					box.Children(func() {

						kit.CheckMark(check, box)
						icon := widgets.ModelIcon(p.env, model, pr.ModelNames[model], 16)
						if !on {

							icon.Style(ui.LiveOpacity(0.55))
						}
						label := ui.Text(name).Style(style.Shrink(1), style.MinWidth(0))
						if !on {

							label.Style(style.TextColor(style.Palette.TextMuted))
						}
						if badges := widgets.ModelBadges(&picker, model); badges != nil {
							badges()
						}
						// Use the vendor's reported API kind. Keep these models in the
						// normal selection list so gateway exposure remains explicit.
						switch pr.CatalogMetadata[model].Serves {
						case "embedding":
							kit.Caption(upstreamT("Embedding models"))
						case "rerank":
							kit.Caption(upstreamT("Rerank models"))
						}
						if metadata, ok := pr.CatalogMetadata[model]; ok && len(metadata.Keys) > 0 {
							var names []string
							for _, id := range metadata.Keys {
								for index, key := range pr.slots() {
									if key.ID == id {
										label := key.Name
										if label == "" {
											label = i18n.T("ai.keyNumber", "index", index+1)
										}
										names = append(names, label)
										break
									}
								}
							}
							label := strings.Join(names, " · ")
							if metadata.KeyCount > 2 {
								label = i18n.T("aiSync.modelKeyCount", "count", metadata.KeyCount)
							}
							if label != "" {
								kit.Caption(label).Description(i18n.T("aiSync.listedByKeys", "keys", strings.Join(names, ", ")))
							}
						}
					})

					kit.CompactIconButton(icons.SlidersHorizontal, i18n.T("ai.editModelSettings", "name", name)).
						Disabled(disabled || working).OnClick(bindui.Action(func() {
						m.editing = model
					}))
					kit.CompactIconButton(icons.Ellipsis, i18n.T("ai.modelActions", "name", name)).Disabled(disabled || working).Menu(menu)
				})

				if tested {
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start), style.Padding(0, 0, 0, 24)).Children(func() {
						color, mark := style.Palette.TextMuted, icons.Check
						if !*result.OK {
							color, mark = style.Palette.Danger, icons.X
						}
						if result.Queued != "" {
							color, mark = style.Palette.TextMuted, icons.Clock
						}
						ui.Icon(mark).Style(style.FontSize(14), style.TextColor(color), style.NoShrink(true), style.Margin(4, 0, 0, 0))
						ui.Text(testLine(result, model)).Style(style.FontSize(kit.HelpSize()), style.TextColor(color), style.Shrink(1), style.MinWidth(0)).Selectable()
						// Keep the full vendor failure available even in a narrow list row.
						if !*result.OK && result.Queued == "" {
							kit.CompactIconButton(icons.Copy, nativeT("copy")).OnClick(bindui.Action(func() {
								c.WriteClipboard(testLine(result, model))
							}))
						}
					})
				}
			})
		}).TrackScroll(m.rows).Style(style.Width(style.Fill), style.Height(m.height), style.Padding(8), style.Gap(4)).Label(i18n.T("ai.models"))
		list.Children(func() {
			if len(visible) == 0 {
				key := "ai.connectionForModels"
				switch {
				case len(all) > 0:
					key = "ai.noMatchingModels"
				case fetchable:
					key = "ai.fetchOrAddModels"
				}
				kit.Help(i18n.T(key)).Style(style.Padding(12))
			}
		})
		m.height = resizeGrip(m.height, 240, 1200, func(height float32) {
			m.height = height
			saveModelListHeight(p.env.Directory, id, height)
		})
	})
}

// testLine describes a test: the account, the model actually used, the
// API and the time, or the failure.
func testLine(r modelTest, model string) string {
	var parts []string
	if r.Account != "" {
		parts = append(parts, r.Account)
	}
	if r.Model != "" && r.Model != model {
		parts = append(parts, r.Model)
	}
	if r.Protocol != "" {
		parts = append(parts, r.Protocol)
	}
	if r.Queued != "" {
		return strings.Join(append(parts, i18n.T("aiSync.modelQueued")+": "+r.Queued), " · ")
	}
	if *r.OK {
		parts = append(parts, i18n.T("ai.modelTestTime", "ms", r.MS))
		return strings.Join(parts, " · ")
	}
	failure := r.Error
	if failure == "" {
		failure = i18n.T("ai.modelTestFailed")
	}
	if r.Status != 0 {
		failure = strconv.Itoa(r.Status) + " " + failure
	}
	return strings.Join(append(parts, failure), " · ")
}

// menu is a model's actions: tests, copying its ID, its settings.
func (m *modelsPanel) menu(menu *ui.Menu, services *ui.Context, pr *provider, model, name string, fetchable bool) {
	menu.Item(i18n.T("ai.testThisModel")).Disabled(!fetchable).OnClick(bindui.Action(func() {
		m.test(pr, []string{model}, "")
	}))
	for _, client := range []struct{ id, label string }{{"codex", "ai.testAsCodex"}, {"claude-code", "ai.testAsClaude"}} {
		reason, known := m.clients[client.id]
		unavailable := m.clients != nil && (!known || reason != "")
		menu.Item(i18n.T(client.label)).Disabled(!fetchable || unavailable).OnClick(bindui.Action(func() {
			m.test(pr, []string{model}, client.id)
		}))
	}
	menu.Item(i18n.T("ai.copyModelID")).OnClick(bindui.Action(func() {
		services.WriteClipboard(model)
	}))

	menu.Item(i18n.T("ai.modelSettings")).OnClick(bindui.Action(func() {
		m.editing = model
	}))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// resizeGrip is a list's bottom edge, which drags its height between low
// and high; done keeps the height the user chose.
func resizeGrip(height, low, high float32, done func(float32)) float32 {
	grip := ui.Box().Style(style.Width(style.Fill), style.Height(8), style.Cursor(style.CursorResizeNS)).Focusable().Label(i18n.T("ai.resizeModelList")).
		Role(ui.RoleSplitter)
	base := kit.Colors().Hairline
	grip.Draw(func(painter *ui.Painter, r ui.Rect) {
		line := base
		if painter.Hovered() || painter.Pressed() {
			line = painter.Theme().Border
		}
		painter.Fill(ui.Rect{X: r.X + r.W/2 - 16, Y: r.Y + 3, W: 32, H: 2}, line, 1)
	})
	bindui.Drag(grip, func(_, dy float32) { height = max(low, min(high, height+dy)) })
	grip.OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerRelease {
			done(height)
		}
	})
	grip.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyUp:
			height = max(low, height-24)
		case ui.KeyDown:
			height = min(high, height+24)
		default:
			return false
		}
		done(height)
		bindui.Refresh()
		return true
	})
	return height
}

// The model lists' heights are kept in the profile, as React kept them in
// its storage.
const uiStateFile = "ai-services-ui.json"

type uiState struct {
	ModelHeights  map[string]float32 `json:"modelHeights,omitempty"`
	GatewayHeight float32            `json:"gatewayHeight,omitempty"`
}

var uiStateMu sync.Mutex

func readUIState(directory string) uiState {
	var s uiState
	data, err := os.ReadFile(filepath.Join(directory, uiStateFile))
	if err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

func writeUIState(directory string, edit func(*uiState)) {
	uiStateMu.Lock()
	defer uiStateMu.Unlock()
	s := readUIState(directory)
	edit(&s)
	data, _ := json.Marshal(s)
	_ = os.WriteFile(filepath.Join(directory, uiStateFile), data, 0o600)
}

func modelListHeight(directory, id string) float32 {
	if h := readUIState(directory).ModelHeights[id]; h >= 240 && h <= 1200 {
		return h
	}
	return 400
}

func saveModelListHeight(directory, id string, height float32) {
	writeUIState(directory, func(s *uiState) {
		if s.ModelHeights == nil {
			s.ModelHeights = map[string]float32{}
		}
		s.ModelHeights[id] = height
	})
}
