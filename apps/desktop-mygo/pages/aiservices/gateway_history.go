package aiservices

import (
	"encoding/json"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/bindui"
)

type gatewayHistoryState struct {
	Recording bool                               `json:"recording"`
	Recorded  bool                               `json:"recorded"`
	Sessions  []struct{ ID, Agent, Last string } `json:"sessions"`
}
type gatewayHistoryPanel struct {
	api         nativeAPI
	source      string
	state       *gatewayHistoryState
	query, text string
	confirm     bool
	page        int
	cut         bool
}

func (g *gatewayHistoryPanel) accept(raw json.RawMessage) {
	var state gatewayHistoryState
	if nativeDecode(&g.api, raw, &state) {
		g.state = &state
		g.confirm = false
	}
}
func (g *gatewayHistoryPanel) load(p *page) {
	g.api.request(p, "GET", "/api/winone/gateway/conversations", nil, g.accept)
}

// This page lists only calls recorded by WinOne's gateway. Recording consent
// is an explicit local operation, independent of external-client history.
func (g *gatewayHistoryPanel) View(p *page) {
	c := ui.Current()
	if p.gateway.runtimeURL == "" {
		return
	}
	if g.source != p.gateway.runtimeURL {
		g.api.close()
		g.api.err = ""
		g.source = p.gateway.runtimeURL
		g.state = nil
		g.text = ""
	}
	if g.state == nil && !g.api.busy && g.api.err == "" {
		g.load(p)
	}
	// The view is the rows of a Disclosure: controls and notices share one
	// padded stack, and each session is a row of its own.
	ready := g.state != nil
	kit.Stack("", accessT("historyHint"), func() {
		g.api.notice(func() { g.load(p) })
		if !ready {
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
			label := accessT("startRecording")
			if g.state.Recording {
				label = accessT("stopRecording")
			}
			kit.Button(label, icons.Activity, false).Disabled(g.api.busy).OnClick(bindui.Action(func() {
				g.api.request(p, "POST", "/api/winone/gateway/conversations/recording", map[string]bool{"on": !g.state.Recording}, g.accept)
			}))
			kit.IconButton(icons.RefreshCw, i18n.T("common.refresh")).Disabled(g.api.busy).OnClick(bindui.Action(func() {
				g.load(p)
			}))

			kit.GhostButton(accessT("clearRecording"), icons.Trash2, false).Disabled(g.api.busy || !g.state.Recorded).OnClick(bindui.Action(func() {
				g.confirm = true
			}))
		})
		if g.confirm {
			kit.Notice(kit.Caution, "", accessT("clearRecordingHint"), func() {
				kit.Button(accessT("confirm"), icons.Check, false).Disabled(g.api.busy).OnClick(bindui.Action(func() {
					g.api.request(p, "POST", "/api/winone/gateway/conversations/recording", map[string]bool{"clear": true}, func(raw json.RawMessage) {
						g.accept(raw)
						if g.api.err == "" {
							g.text = ""
						}
					})
				}))
				kit.GhostButton(i18n.T("common.cancel"), nil, false).OnClick(bindui.Action(func() {
					g.confirm = false
				}))
			})
		}
		kit.TextInput(&g.query).Style(s.Width(s.Fill)).Label(accessT("findSession")).Placeholder(accessT("findSession"))
	})
	if !ready {
		return
	}
	count := 0
	for _, session := range g.state.Sessions {
		if !strings.Contains(strings.ToLower(session.Agent+" "+session.ID), strings.ToLower(g.query)) {
			continue
		}
		index := count
		count++
		if index < g.page*20 || index >= (g.page+1)*20 {
			continue
		}
		kit.Row(session.Agent+" / "+session.ID, kit.Visible(session.Last), func() {
			kit.Button(accessT("readSession"), icons.BookOpen, false).Disabled(g.api.busy).OnClick(bindui.Action(func() {
				g.api.request(p, "POST", "/api/winone/gateway/conversations/read", map[string]string{"agent": session.Agent, "id": session.ID}, func(raw json.RawMessage) {
					var out struct {
						Text string
						Cut  bool
					}
					if nativeDecode(&g.api, raw, &out) {
						g.text, g.cut = out.Text, out.Cut
					}
				})
			}))
		}).Key(session.Agent + session.ID)

	}
	if g.page > 0 && g.page*20 >= count {
		g.page = 0
	}
	kit.Stack("", "", func() {
		ui.Row().Style(s.Gap(8)).Children(func() {

			kit.IconButton(icons.ChevronLeft, accessT("previousSessions")).Disabled(g.page == 0).OnClick(bindui.Action(func() {
				g.page--
			}))
			kit.IconButton(icons.ChevronRight, accessT("nextSessions")).Disabled((g.page+1)*20 >= count).OnClick(bindui.Action(func() {
				g.page++
			}))
		})
		if count == 0 {
			kit.Help(accessT("noSessions"))
		}

		if g.text != "" {
			if g.cut {
				kit.Help(accessT("sessionCut"))
			}
			kit.Button(accessT("copySession"), icons.Copy, false).OnClick(bindui.Action(func() {

				c.WriteClipboard(g.text)
			}))
			ui.Text(g.text).Style(s.Width(s.Fill))
		}
	})
}
