package aiservices

import (
	"encoding/json"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"time"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/bindui"
)

// Recent calls belong to the gateway. Route-group editing, replay and global
// usage analysis have no lifecycle or controls in this retained page.
type gatewayCall struct {
	ID                        int64 `json:"id"`
	Time, Agent, Model, Error string
	Done, Canceled            bool
	Status                    int
	Millis                    int64   `json:"ms"`
	Tokens                    int64   `json:"tokens"`
	Output                    int64   `json:"out"`
	Cost                      float64 `json:"cost"`
	raw                       json.RawMessage
}

func (r *gatewayCall) UnmarshalJSON(raw []byte) error {
	type plain gatewayCall
	if err := json.Unmarshal(raw, (*plain)(r)); err != nil {
		return err
	}
	r.raw = append(json.RawMessage(nil), raw...)
	return nil
}

type gatewayCalls struct {
	api, detailAPI nativeAPI
	routes         []gatewayCall
	loaded         bool
	next           time.Time
	selected       int64
	detail         json.RawMessage
}

func (t *gatewayCalls) close() {
	t.api.close()
	t.detailAPI.close()
	t.loaded = false
	t.routes = nil
	t.selected = 0
	t.detail = nil
}
func (t *gatewayCalls) load(p *page) {
	t.api.request(p, "GET", "/api/gateway/trace", nil, func(raw json.RawMessage) {
		var out struct {
			Routes []gatewayCall `json:"routes"`
		}
		if nativeDecode(&t.api, raw, &out) {
			t.routes = out.Routes
			t.loaded = true
			t.next = time.Now().Add(2 * time.Second)
		}
	})
}
func (g *gatewayPanel) recentCallsView(p *page) {
	c := ui.Current()
	t := &g.calls
	now := c.Now()
	if p.gateway.runtimeURL != "" && !t.api.busy && t.api.err == "" && (!t.loaded || now.After(t.next)) {
		t.next = now.Add(2 * time.Second)
		t.load(p)
	}
	if !t.api.busy && t.api.err == "" && p.gateway.runtimeURL != "" {

		bindui.After(max(time.Millisecond, t.next.Sub(now)))
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		kit.Heading(upstreamT("Recent calls"))
		ui.Spacer().Style(s.Grow(1))
		kit.IconButton(icons.RefreshCw, i18n.T("common.refresh")).Disabled(t.api.busy).OnClick(bindui.Action(func() {
			t.load(p)
		}))
	})
	t.api.notice(func() { t.load(p) })
	if g.callsShown == 0 {
		g.callsShown = 20
	}

	for i := len(t.routes) - 1; i >= max(0, len(t.routes)-g.callsShown); i-- {
		r := t.routes[i]
		// The row owns both its state and content. Two sibling elements
		// previously reused this ID and failed as soon as calls were present.
		row := ui.Column().Key(r.ID).Style(s.Width(s.Fill))

		open := bindui.Draft("gateway-call", func() bool { return false })
		status := "running"
		if r.Canceled {
			status = "canceled"
		} else if r.Error != "" || r.Status >= 400 {
			status = "failed"
		} else if r.Done {
			status = "succeeded"
		}
		label := fmt.Sprintf("%s · %s · %s · %s", r.Time, r.Agent, r.Model, nativeT(status))
		row.Children(func() {
			kit.Disclosure(label, "", open, func() {
				kit.Stack("", "", func() {
					kit.Help(fmt.Sprintf("%d ms · %d → %d tokens · $%.6f", r.Millis, r.Tokens, r.Output, r.Cost))
					if r.Error != "" {
						kit.InlineError(r.Error)
					}

					kit.GhostButton(upstreamT("Details"), icons.FileText, false).OnClick(bindui.Action(func() {
						t.selected = r.ID
						t.detail = r.raw
					}))
					if t.selected == r.ID {
						kit.Button(upstreamT("Request"), icons.FileText, false).Disabled(t.detailAPI.busy).OnClick(bindui.Action(func() {
							t.detailAPI.request(p, "GET", "/api/gateway/call?route="+strconv.FormatInt(r.ID, 10), nil, func(raw json.RawMessage) { t.detail = raw })
						}))
						t.detailAPI.notice(nil)
						if t.detail != nil {
							nativeJSON(t.detail)
						}
					}
				})
			})
		})
	}
	if t.loaded && len(t.routes) == 0 {
		kit.Help(upstreamT("No calls yet"))
	}

	if len(t.routes) > g.callsShown {
		kit.Button(nativeT("loadMore"), icons.ChevronDown, false).OnClick(bindui.Action(func() {
			g.callsShown += 20
		}))
	}
}
