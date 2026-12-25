package interconnect

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/web"
	"winone/desktopmygo/widgets"
)

// React source: features/interconnect-peer.tsx and CodeTransferStatus in
// interconnect-transfer.tsx.

// peerForm is a port mapping's draft.
type peerForm struct {
	Paths       []string `json:"paths"`
	Code        string   `json:"code"`
	Target      string   `json:"target"`
	Listen      string   `json:"listen"`
	RemotePort  float64  `json:"remotePort"`
	DerpMapURL  string   `json:"derpMapURL"`
	AllowWrites bool     `json:"allowWrites"`
}

func initialPeerForm() peerForm {
	return peerForm{Paths: []string{}, Target: "127.0.0.1:8080", Listen: "127.0.0.1:0", RemotePort: 1}
}

func (f peerForm) key() string {
	data, _ := json.Marshal(f)
	return string(data)
}

// peerPanel maps ports across networks: exposing a local port, or mapping
// one exposed elsewhere here. Leaving the tab never stops a service.
type peerPanel struct {
	env       *core.Env
	kind      string
	form      peerForm
	saved     string
	direction string
	records   []taskRecord
	busy      bool
	err       string
	message   string
	polling   bool
	polled    time.Time
	sequence  int
	closed    bool
	networkOn bool
	tasks     map[string]*peerTask
}

func newPeerPanel(env *core.Env, kind string) *peerPanel {
	form := initialPeerForm()
	return &peerPanel{env: env, kind: kind, form: form, saved: form.key(), direction: "server", tasks: map[string]*peerTask{}}
}

func (p *peerPanel) Report() {
	p.env.Activity.Report("interconnect-"+p.kind, p.form.key() != p.saved, p.busy, func() {
		var form peerForm
		_ = json.Unmarshal([]byte(p.saved), &form)
		p.form = form
	})
}

func (p *peerPanel) refresh() {
	p.sequence++
	version := p.sequence
	p.polling = true
	core.Go(p.env, func() ([]taskRecord, error) {
		var items []taskRecord
		err := p.env.Host.CallCompletingInto("interconnect.transfer_list", nil, &items)
		return items, err
	}, func(items []taskRecord, err error) {
		p.polling, p.polled = false, time.Now()
		if p.closed || version != p.sequence {
			return
		}
		if err != nil {
			p.err = err.Error()
			return
		}
		p.records = items
	})
}

func (p *peerPanel) action(work func() error, done func()) {
	p.busy, p.err = true, ""
	core.Do(p.env, work, func(err error) {
		p.busy = false
		if p.closed {
			return
		}
		if err != nil {
			p.err = err.Error()
		} else if done != nil {
			done()
		}
		p.refresh()
	})
}

func (p *peerPanel) Close() {
	p.closed = true
	for _, task := range p.tasks {
		task.Close()
	}
	p.env.Activity.Report("interconnect-"+p.kind, false, false, nil)
}

func (p *peerPanel) View(active bool) {
	c := ui.Current()
	if active && !p.polling && time.Since(p.polled) >= time.Second {
		p.refresh()
	}
	if active {

		bindui.After(time.Second)
	}
	f := &p.form
	// The form and the services list are two headed groups.
	ui.Column().Style(style.Width(style.Fill), style.Gap(kit.GroupGap)).Children(func() {
		if p.err != "" {
			kit.Notice(kit.Failure, "", p.err, nil)
		}
		if p.message != "" {
			kit.Status(p.message)
		}
		title, hint, icon := "tunnel", "tunnelHint", icons.Network
		server, client := "exposePort", "mapPort"
		if p.kind == "share" {
			title, hint, icon = "persistent", "persistentHint", icons.FolderOpen
			server, client = "publishShare", "receiveShare"
		}
		heading := tr(title)
		if p.kind != "share" {
			// The port forwarding tab is named for this group already.
			heading = ""
		}
		kit.Group(icon, heading, tr(hint), func() {
			kit.Row(tr("direction"), "", func() {
				kit.Segmented(&p.direction, []kit.SelectOption{{Value: "server", Label: tr(server)}, {Value: "client", Label: tr(client)}}, tr("direction"))
			})
			kit.Stack("", "", func() {
				if p.direction == "server" {
					kit.Label(tr("targetPort"))
					kit.TextInput(&f.Target).Style(style.Width(style.Fill)).Label(tr("targetPort")).Disabled(p.busy)
				} else {
					kit.Label(tr("tailcatCode"))
					kit.TextInput(&f.Code).Style(style.Width(style.Fill)).Label(tr("tailcatCode")).Disabled(p.busy)
				}

				ui.Collapsible(tr("networkOptions"), bindui.Value(&p.networkOn), func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Padding(8, 0)).Children(func() {
						kit.Label(tr("derpMap"))
						kit.TextInput(&f.DerpMapURL).Style(style.Width(style.Fill)).Label(tr("derpMap")).Disabled(p.busy)
						if p.direction == "client" {
							kit.Label(tr("listenPort"))
							kit.TextInput(&f.Listen).Style(style.Width(style.Fill)).Label(tr("listenPort")).Disabled(p.busy)
						}
						if p.kind == "tunnel" {
							kit.Label(tr("remotePort"))
							kit.NumberField(&f.RemotePort, 1, 65535, 1, "", tr("remotePort"))
						}
						if p.kind == "share" && p.direction == "server" {
							kit.Toggle(&f.AllowWrites, tr("allowWrites"), "")
						}
					})
				}).Style(style.FontSize(kit.HelpSize()))
				label := "startService"
				if p.direction == "client" {
					label = "connectService"
				}
				empty := p.direction == "client" && strings.TrimSpace(f.Code) == "" || p.kind == "share" && p.direction == "server" && len(f.Paths) == 0
				ui.Row().Children(func() {
					kit.PrimaryButton(tr(label), icons.Play, p.busy).Disabled(empty).OnClick(bindui.Action(func() {
						form := *f
						params := map[string]any{"mode": p.kind + "_" + p.direction, "paths": form.Paths, "code": form.Code, "target": form.Target,
							"listen": form.Listen, "remotePort": form.RemotePort, "derpMapURL": form.DerpMapURL, "allowWrites": form.AllowWrites}
						p.action(func() error {
							return p.env.Host.CallCompletingInto("interconnect.transfer_start", params, nil)
						}, func() { p.saved = form.key() })
					}))
				})
			})
		})
		var records []taskRecord
		for _, r := range p.records {
			if strings.HasPrefix(r.Spec.Mode, p.kind+"_") {
				records = append(records, r)
			}
		}
		// With no services, the empty sentence is the section's description.
		empty := ""
		if len(records) == 0 {
			empty = tr("noServices")
		}
		kit.Section(icons.Network, tr("services"), kit.Visible(empty), func() {
			if len(records) == 0 {
				return
			}
			kit.Panel(func() {
				for _, item := range records {
					task := p.tasks[item.ID]
					if task == nil {
						task = &peerTask{env: p.env}
						p.tasks[item.ID] = task
					}
					task.View(item, p.kind, p.busy, p.action, func(v string) {

						c.WriteClipboard(v)
						p.message = tr("copied")
					}, false, nil)
				}
			})
		})
	})
}

// peerTask is one share or mapping: how to reach it, its state and
// content, and its controls. Route and dialog choices stay with the task,
// so polling never resets them.
type peerTask struct {
	env                *core.Env
	route              string
	address            string
	qrOn               bool
	phoneLink, phoneQR string
	text               string
	save               *shareSave
	saveOpen           bool
	nativeOn           bool
	manageOn           bool
	detailsOn          bool
	answer             string
	// browse shows the share's page below its actions, as React's iframe
	// did; browseURL is the address it was made for.
	browse    *web.Surface
	browseURL string
	browsing  bool
}

// Close destroys the share's page, if it was shown.
func (t *peerTask) Close() {
	if t.browse != nil {
		t.browse.Close()
		t.browse = nil
	}
}

type shareSave struct {
	itemID  string
	path    string
	replace bool
}

func (t *peerTask) View(item taskRecord, kind string, busy bool, action func(func() error, func()), copy func(string), reveal bool, revealed func()) {
	s := item.State
	server := strings.HasSuffix(item.Spec.Mode, "server")
	published := kind == "share" && server
	var addresses []shareAddress
	phoneURL := ""
	if s.Share != nil && s.Share.Info != nil {
		addresses = s.Share.Info.Addresses
		phoneURL = s.Share.Info.URL
	}
	var selected *shareAddress
	for i := range addresses {
		if addresses[i].IP == t.address {
			selected = &addresses[i]
		}
	}
	if selected == nil && len(addresses) > 0 {
		selected = &addresses[0]
	}
	if selected != nil {
		if selected.URL != "" {
			phoneURL = selected.URL
		}
	}
	call := func(method string, params map[string]any) {
		action(func() error { return t.env.Host.CallCompletingInto("interconnect."+method, params, nil) }, nil)
	}
	id := item.ID
	article := ui.Column().Key(item.ID).Style(style.Width(style.Fill), style.Padding(kit.RowPadY, kit.RowPadX), style.Gap(12))
	if reveal && (s.Ready || s.Status != "running") {

		article.ScrollIntoView(ui.ScrollIntoViewOptions{})
		revealed()
	}
	article.Children(func() {
		var names []string
		if s.Share != nil {
			for _, file := range s.Share.Items {
				names = append(names, file.Title)
			}
		}
		title := strings.Join(names, " · ")
		if title == "" {
			fallback := "receiveShare"
			if server {
				fallback = "publishShare"
			}
			if item.Spec.Target != "" {
				fallback = ""
				title = item.Spec.Target
			}
			if title == "" {
				title = item.title(tr(fallback))
			}
		}
		state := "serviceStopped"
		switch {
		case s.Status == "running" && s.Ready:
			state = "serviceReady"
		case s.Status == "running":
			state = "servicePreparing"
		case s.Status == "failed":
			state = "failedTask"
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Justify(style.SpaceBetween)).Children(func() {
			kit.Strong(title).Style(style.Grow(1), style.MinWidth(0))
			kit.Caption(tr(state))
		})
		if published && s.Ready {
			t.routes(id, s, addresses, selected, phoneURL, busy, action, copy)
		}
		if published {

			ui.Collapsible(tr("winoneLiveShare"), bindui.Value(&t.nativeOn), func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Padding(8, 0)).Children(func() {
					kit.Help(tr("nativeShareSteps"))
					relay := "crossNetworkConnecting"
					switch {
					case s.Status != "running":
						relay = "serviceStopped"
					case s.RelayReady:
						relay = "serviceReady"
					case s.RelayError != "":
						relay = "crossNetworkFailed"
					}
					kit.Help(tr(relay))
					if s.Code != "" {
						ui.Text(s.Code).Style(style.FontSize(kit.HelpSize()), style.MinWidth(0)).Selectable()
						ui.Row().Children(func() {
							kit.Button(tr("copyNativeAddress"), icons.Copy, false).OnClick(bindui.Action(func() {
								copy(s.Code)
							}))
						})
					}
					if s.RelayError != "" && s.Status == "running" {
						kit.Notice(kit.Failure, "", tr("relayFailureHint")+"\n"+tr("errorDetails")+"："+s.RelayError, nil)
					}
				})
			}).Style(style.FontSize(kit.HelpSize()))
		}
		if !published && s.Code != "" {
			ui.Text(s.Code).Style(style.FontSize(kit.HelpSize()), style.MinWidth(0)).Selectable()
		}
		if s.Address != "" {
			ui.Text(tr("localAddress") + " " + s.Address).Selectable().Style(style.MinWidth(0))
		}
		for _, warning := range []string{s.Error, s.PersistenceError, s.CleanupError} {
			if warning != "" {
				kit.Notice(kit.Failure, "", warning, nil)
			}
		}
		if s.Detail != "" {
			kit.Help(s.Detail)
		}
		if kind == "tunnel" && s.Ready {
			kit.Help(tr("activeConnections") + " " + kit.Itoa(s.Active) + " · ↑ " + formatBytes(s.Sent) + " B · ↓ " + formatBytes(s.Received) + " B")
		}
		for _, peer := range s.Peers {
			path := "relayPath"
			if peer.Direct {
				path = "directPath"
			}
			kit.Help(tr(path) + " · ↑ " + formatBytes(peer.Sent) + " B · ↓ " + formatBytes(peer.Received) + " B")
		}
		if s.Share != nil {
			t.manage(id, s, published, phoneURL, busy, action, copy)
		}
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {

			if !published && s.Code != "" {
				kit.Button(tr("copyAddress"), icons.Copy, false).OnClick(bindui.Action(func() {
					copy(s.Code)
				}))
			}
			if !published && s.Code != "" && s.QR != "" {
				label := "qr"
				if t.qrOn {
					label = "hideQR"
				}

				kit.Button(tr(label), icons.QrCode, false).OnClick(bindui.Action(func() {
					t.qrOn = !t.qrOn
				}))
			}
			if s.Ready && kind == "share" && !server {

				kit.Button(tr("browseShare"), icons.FolderOpen, false).Checked(t.browsing).OnClick(bindui.Action(func() {
					t.browsing = !t.browsing
				}))
				kit.Button(tr("link"), icons.Copy, false).OnClick(bindui.Action(func() {
					copy("http://" + s.Address)
				}))
			}
			if s.Status == "running" {
				kit.Button(tr("stopService"), icons.Square, false).Disabled(busy).OnClick(bindui.Action(func() {
					call("transfer_stop", map[string]any{"id": id})
				}))
				return
			}
			kit.Button(tr("resumeService"), icons.Play, false).Disabled(busy).OnClick(bindui.Action(func() {
				call("transfer_restart", map[string]any{"id": id})
			}))
			kit.GhostButton(tr("forget"), icons.Trash2, false).Disabled(busy).OnClick(bindui.Action(func() {
				call("transfer_remove", map[string]any{"id": id})
			}))
		})

		if !published && t.qrOn && s.QR != "" {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() { qrImage(s.QR, tr("qr")) })
		}
		if t.browsing && s.Ready && s.Address != "" && kind == "share" && !server {
			address := "http://" + s.Address
			if t.browse != nil && t.browseURL != address {
				t.Close()
			}
			if t.browse == nil {
				// Its files download to the Downloads folder, as the
				// iframe's did.
				t.browse = web.New(t.env, web.Options{URL: address, Label: tr("browseShare"), Height: 480, Downloads: true})
				t.browseURL = address
			}
			t.browse.View(false).Style(style.Radius(kit.PanelRadius), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
		}
	})
	t.saveDialog(id, busy, action)
}

// routes are the ways to receive a published share: across networks by
// its code sender, or directly on the LAN.
func (t *peerTask) routes(id string, s taskState, addresses []shareAddress, selected *shareAddress, phoneURL string, busy bool, action func(func() error, func()), copy func(string)) {
	if t.route == "" {
		t.route = "lan"
		if s.Transfer != nil {
			t.route = "internet"
		}
	}
	var options []kit.SelectOption
	if s.Transfer != nil {
		options = append(options, kit.SelectOption{Value: "internet", Label: tr("scanToReceive")})
	}
	options = append(options, kit.SelectOption{Value: "lan", Label: tr("lanDirect")})
	if len(options) > 1 {
		kit.Segmented(&t.route, options, tr("receiveMethod"))
	}
	if t.route == "internet" && s.Transfer != nil {
		t.codeTransfer(id, *s.Transfer, busy, action, copy)
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Role(ui.RoleGroup).Label(tr("lanReceive")).Children(func() {
		kit.Strong(tr("lanReceive"))
		kit.HelpHint(tr("lanReceiveHint"))
		if phoneURL != "" {
			if t.phoneLink != phoneURL {
				t.phoneLink, t.phoneQR = phoneURL, linkQRCode(phoneURL)
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				qrImage(t.phoneQR, tr("lanQR"))

				if phoneURL != "" {
					kit.Button(tr("copyPhoneLink"), icons.Copy, false).OnClick(bindui.Action(func() {
						copy(phoneURL)
					}))
				}
			})
		}
		if len(addresses) > 1 {
			options := make([]kit.SelectOption, len(addresses))
			for i, address := range addresses {
				options[i] = kit.SelectOption{Value: address.IP, Label: strings.TrimSpace(address.Name + " " + address.IP)}
			}
			value := ""
			if selected != nil {
				value = selected.IP
			}
			changed, trigger := kit.Select(&value, options)
			trigger.Label(tr("chooseAddress")).Style(style.Width(style.Fill))
			if changed {
				t.address = value
			}
		}
		kit.Help(tr("accessHint"))
	})
}

// codeTransfer is a share's croc code sender: browser and native routes,
// progress, questions and controls.
func (t *peerTask) codeTransfer(id string, state codeTransfer, busy bool, action func(func() error, func()), copy func(string)) {
	c := ui.Current()
	theme := c.Theme()
	call := func(method string, params map[string]any) {
		action(func() error { return t.env.Host.CallCompletingInto("interconnect."+method, params, nil) }, nil)
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Role(ui.RoleGroup).Label(tr("internetReceive")).Children(func() {
		kit.Strong(tr("internetReceive"))
		hint := "cancelledTask"
		switch state.Status {
		case "completed":
			hint = "codeDelivered"
		case "failed":
			hint = "failedTask"
		case "running":
			hint = "internetReceiveHint"
		}
		kit.Help(tr(hint))
		if state.Status == "running" && state.BrowserURL != "" {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				if state.QR != "" {
					qrImage(state.QR, tr("internetQR"))
				}
				kit.Button(tr("copyInternetLink"), icons.Copy, false).OnClick(bindui.Action(func() {
					copy(state.BrowserURL)
				}))
				kit.Help(tr("browserReceiveSteps")).Style(style.TextAlign(style.Center))
			})
		}
		if state.Status == "running" && state.Code != "" && state.BrowserURL == "" {
			kit.Help(tr("nativeCodeOnly"))
		}
		if state.Code != "" {

			ui.Text(state.Code).Style(style.Font(kit.MonoFont), style.FontSize(theme.Rem(1.25)), style.MinWidth(0)).Selectable()
		}
		if state.Progress != nil && state.Progress.Progress != nil && state.Progress.Progress.Max > 0 {
			bar := state.Progress.Progress
			kit.Help(bar.Description + " · " + size(bar.CurrentNum) + " / " + size(bar.Max) + " · " + size(bar.KBsPerSecond*1024) + "/s")
			ui.ProgressBar(min(1, bar.CurrentNum/bar.Max)).Style(style.Width(style.Fill)).Label(tr("fileProgress"))
		}
		if state.Error != "" {
			kit.Notice(kit.Failure, "", state.Error, nil)
		}
		if state.Prompt != nil {
			output := state.Output
			if len(output) > 4096 {
				output = output[len(output)-4096:]
			}
			ui.Text(output + state.Prompt.Text).Selectable().Style(style.MinWidth(0))
			promptID := state.Prompt.ID
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
				for _, value := range []string{"yes", "no"} {
					kit.Button(tr(value), nil, false).Disabled(busy).OnClick(bindui.Action(func() {
						call("share_code_answer", map[string]any{"id": id, "promptId": promptID, "answer": value})
					}))
				}
				kit.TextInput(&t.answer).Style(style.Grow(1), style.MinWidth(120)).Label(tr("answer"))
				kit.Button(tr("reply"), nil, false).Disabled(busy || t.answer == "").OnClick(bindui.Action(func() {
					call("share_code_answer", map[string]any{"id": id, "promptId": promptID, "answer": t.answer})
				}))
			})
		}
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {

			if state.Code != "" {
				kit.Button(tr("codeCopy"), icons.Copy, false).OnClick(bindui.Action(func() {
					copy(state.Code)
				}))
			}

			if state.Status == "running" {
				kit.Button(tr("stopCodeTransfer"), icons.Square, false).Disabled(busy).OnClick(bindui.Action(func() {
					call("share_code_stop", map[string]any{"id": id})
				}))
			} else {
				kit.Button(tr("sendCodeAgain"), icons.Play, false).Disabled(busy).OnClick(bindui.Action(func() {
					call("share_code_restart", map[string]any{"id": id})
				}))
			}
		})
		if state.Output != "" || state.Detail != "" {

			ui.Collapsible(tr("details"), bindui.Value(&t.detailsOn), func() {
				ui.Text(state.Detail+state.Output).Style(style.Font(kit.MonoFont), style.FontSize(kit.HelpSize()), style.MinWidth(0)).Selectable()
			}).Style(style.FontSize(kit.HelpSize()))
		}
	})
}

// manage lists and edits a share's content.
func (t *peerTask) manage(id string, s taskState, published bool, phoneURL string, busy bool, action func(func() error, func()), copy func(string)) {
	share := s.Share

	ui.Collapsible(tr("manageShare")+" · "+kit.Itoa(len(share.Items)), bindui.Value(&t.manageOn), func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Padding(8, 0)).Children(func() {
			if published && s.Ready {

				bindui.Area(&t.text).Placeholder(tr("textPlaceholder")).Style(style.Width(style.Fill), style.MinHeight(72)).Label(tr("text")).Disabled(busy || s.Updating)
				ui.Row().Children(func() {
					kit.Button(tr("publish"), nil, false).Disabled(busy || s.Updating || strings.TrimSpace(t.text) == "").OnClick(bindui.Action(func() {
						text := t.text
						action(func() error {
							return t.env.Host.CallCompletingInto("interconnect.share_add_text", map[string]any{"id": id, "text": text}, nil)
						}, func() { t.text = "" })
					}))
				})
			}
			for _, file := range share.Items {
				file := file
				ui.Row().Key(file.ID).Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
					if file.Content != "" {
						ui.Text(file.Content).Style(style.Grow(1), style.MinWidth(0)).Selectable()
						kit.GhostButton(tr("copy"), icons.Copy, false).Disabled(busy).OnClick(bindui.Action(func() {
							copy(file.Content)
						}))
					} else {
						line := file.Title + " (" + formatBytes(file.Size) + " B"
						if !file.Exists {
							line += " " + tr("missing")
						}
						for _, download := range share.Downloads {
							if download.ItemID == file.ID && download.ActiveCount > 0 {
								line += " " + i18n.T("interconnect.receivers", "count", download.ActiveCount)
							}
						}
						ui.Text(line+")").Style(style.Grow(1), style.MinWidth(0))
						if published && s.Ready && phoneURL != "" {
							kit.GhostButton(tr("downloadLink"), icons.Copy, false).Disabled(busy || !file.Exists).OnClick(bindui.Action(func() {
								if link, err := url.Parse(phoneURL); err == nil {
									link.Path = "/api/items/" + file.ID + "/download"
									copy(link.String())
								}
							}))
						}
						kit.GhostButton(tr("save"), icons.Download, false).Disabled(busy || !file.Exists).OnClick(bindui.Action(func() {
							var general struct {
								DownloadDir string `json:"downloadDir"`
							}
							action(func() error {
								return t.env.Host.CallCompletingInto("interconnect.general.get", nil, &general)
							}, func() {
								path := file.Title
								if general.DownloadDir != "" {
									path = general.DownloadDir + `\` + file.Title
								}
								t.save, t.saveOpen = &shareSave{itemID: file.ID, path: path}, true
							})
						}))
					}
					kit.GhostButton(tr("remove"), icons.Trash2, false).Disabled(busy || s.Updating).OnClick(bindui.Action(func() {
						action(func() error {
							return t.env.Host.CallCompletingInto("interconnect.share_remove", map[string]any{"id": id, "itemId": file.ID}, nil)
						}, nil)
					}))
				})
			}
			if s.Ready && published {
				// Files and folders dragged here join the share, as chosen.
				add := ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true))
				widgets.DropArea(t.env, add, widgets.DropAny, true, busy || s.Updating, func(paths []string, err error) {
					action(func() error {
						if err != nil {
							return err
						}
						return t.env.Host.CallCompletingInto("interconnect.share_add", map[string]any{"id": id, "paths": paths}, nil)
					}, nil)
				})
				add.Children(func() {
					kit.Button(tr("files"), icons.FilePlus, false).Disabled(busy || s.Updating).OnClick(bindui.Action(func() {
						action(func() error {
							paths, err := t.env.Dialogs.PickFiles(tr("files"), core.Filter{})
							if err != nil || len(paths) == 0 {
								return err
							}
							return t.env.Host.CallCompletingInto("interconnect.share_add", map[string]any{"id": id, "paths": paths}, nil)
						}, nil)
					}))
					kit.Button(tr("chooseFolder"), icons.FolderPlus, false).Disabled(busy || s.Updating).OnClick(bindui.Action(func() {
						action(func() error {
							path, err := t.env.Dialogs.PickFolder(tr("chooseFolder"))
							if err != nil || path == "" {
								return err
							}
							return t.env.Host.CallCompletingInto("interconnect.share_add", map[string]any{"id": id, "paths": []string{path}}, nil)
						}, nil)
					}))
				})
			}
		})
	}).Style(style.FontSize(kit.HelpSize()))
}

// saveDialog saves a shared file where the user chooses.
func (t *peerTask) saveDialog(id string, busy bool, action func(func() error, func())) {
	if t.save == nil {
		return
	}
	save := t.save

	if kit.Dialog(&t.saveOpen, kit.DialogOptions{
		Title: tr("save"), Cancel: i18n.T("common.close"), Confirm: tr("save"), Busy: busy, ConfirmDisabled: save.path == "",
		Body: func() {
			kit.Label(tr("savePath"))
			field := ui.Column().Style(style.Width(style.Fill), style.Gap(8))
			dropFolder(t.env, field, busy, func(folder string) {
				name := save.path
				if i := strings.LastIndexAny(name, `\/`); i >= 0 {
					name = name[i+1:]
				}
				save.path = folder + `\` + name
			}, func(err error) { action(func() error { return err }, nil) })
			field.Children(func() {
				kit.TextInput(&save.path).Style(style.Width(style.Fill)).Label(tr("savePath")).Disabled(busy)
			})
			ui.Row().Children(func() {
				kit.Button(tr("choose"), icons.FolderOpen, false).Disabled(busy).OnClick(bindui.Action(func() {
					folder := ""
					action(func() (err error) { folder, err = t.env.Dialogs.PickFolder(tr("choose")); return err }, func() {
						if folder != "" {
							name := save.path
							if i := strings.LastIndexAny(name, `\/`); i >= 0 {
								name = name[i+1:]
							}
							save.path = folder + `\` + name
						}
					})
				}))
			})

			bindui.Checkbox(&save.replace, tr("replaceExisting")).Disabled(busy)
		},
	}) {
		params := map[string]any{"id": id, "itemId": save.itemID, "path": save.path, "replace": save.replace}
		action(func() error {
			return t.env.Host.CallCompletingInto("interconnect.share_save_as", params, nil)
		}, func() { t.save, t.saveOpen = nil, false })
	}
	if !t.saveOpen && !busy {
		t.save = nil
	}
}

// formatBytes shows a byte count as a number, as the React page did.
func formatBytes(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }
