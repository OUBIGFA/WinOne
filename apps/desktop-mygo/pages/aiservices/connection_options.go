package aiservices

import (
	"encoding/json"
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
)

type serverCertificate struct {
	Host, SHA256, Subject, Issuer, Why string
	NotBefore, NotAfter                time.Time
	Checks                             bool
}

// These are the actual transport options of the draft connection. The
// upstream provider applies them to discovery, tests and inference alike.
func (e *editor) connectionOptions(pr *provider, locked bool) {
	s, p := &pr.ProviderPreferences, e.p
	kit.Group(icons.Network, nativeT("resolve"), nativeT("resolveHint"), func() {
		for _, host := range sortedKeys(s.Resolve) {
			kit.Stack(host, "", func() {
				values := s.Resolve[host]
				e.preferenceList("resolve:"+host, host, &values, locked)
				s.Resolve[host] = values
				kit.GhostButton(i18n.T("common.delete")+" "+host, icons.Trash2, false).Disabled(locked).OnClick(bindui.Action(func() {
					delete(s.Resolve, host)
				}))
			}).Key(host)

		}
		kit.Stack("", "", func() {
			field := e.fields.get("newResolveHost")
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
				kit.TextInput(&field.text).Style(style.Grow(1), style.MinWidth(180)).Label(nativeT("resolveHost")).Placeholder("api.example.com").Disabled(locked)
				host := strings.ToLower(strings.TrimSpace(field.text))

				kit.Button(nativeT("addResolve"), icons.Plus, false).Disabled(locked || host == "" || len(s.Resolve) >= 32).OnClick(bindui.Action(func() {
					if s.Resolve == nil {
						s.Resolve = map[string][]string{}
					}
					if _, exists := s.Resolve[host]; !exists {
						s.Resolve[host] = []string{}
					}
					field.text = ""
				}))
			})
		})
	})
	kit.Group(icons.ShieldCheck, nativeT("certificates"), nativeT("certificatesHint"), func() {

		for _, field := range []struct {
			key   string
			value *string
		}{{"clientCert", &s.ClientCert}, {"clientKey", &s.ClientKey}, {"serverCA", &s.ServerCA}} {
			kit.Stack(nativeT(field.key), "", func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					input := kit.TextInput(field.value).Style(style.Grow(1), style.MinWidth(0)).Label(nativeT(field.key)).Disabled(locked)
					accept := func(paths []string, err error) {
						if p.editor != e {
							return
						}
						if err != nil {
							p.err = err.Error()
							return
						}
						if len(paths) > 0 {
							*field.value = paths[0]
						}
					}
					widgets.DropArea(p.env, input, widgets.DropFiles, false, locked, accept)

					kit.IconButton(icons.FolderOpen, nativeT("chooseCertificate")).Disabled(locked).OnClick(bindui.Action(func() {
						p.connectionBusy = true
						core.Go(p.env, func() ([]string, error) {
							path, err := p.env.Dialogs.PickFile(nativeT(field.key), core.Filter{Name: "PEM", Extensions: []string{"pem", "crt", "cer", "key"}})
							if err != nil || path == "" {
								return nil, err
							}
							return []string{path}, nil
						}, func(paths []string, err error) { p.connectionBusy = false; accept(paths, err) })
					}))
				})
			}).Key(field.key)

		}
		kit.Stack(nativeT("serverPin"), kit.Visible(nativeT("serverPinHint")), func() {
			kit.TextInput(&s.ServerPin).Style(style.Width(style.Fill)).Label(nativeT("serverPin")).Disabled(locked)
		})
		// A certificate read belongs to these endpoints and transport options.
		// Editing the draft hides the previous read before it can be trusted.
		source, _ := json.Marshal(map[string]any{"base": pr.BaseURL, "protocol": pr.Protocol, "endpoints": s.Endpoints, "proxy": s.Proxy, "resolve": s.Resolve, "cert": s.ClientCert, "key": s.ClientKey, "ca": s.ServerCA})
		if string(source) != e.certificateSource {
			e.serverCertificate = nil
		}
		kit.Stack("", "", func() {

			kit.Button(nativeT("readCertificate"), icons.RefreshCw, p.connectionBusy).Disabled(locked || pr.BaseURL == "").OnClick(bindui.Action(func() {
				p.connectionBusy, p.err = true, ""
				payload := p.connectionPayload(pr)
				core.Go(p.env, func() (serverCertificate, error) {
					var out struct {
						Certificate serverCertificate `json:"certificate"`
					}
					err := p.env.Host.CallCompletingInto("capture.ai.models.certificate", payload, &out)
					return out.Certificate, err
				}, func(seen serverCertificate, err error) {
					p.connectionBusy = false
					if p.editor != e {
						return
					}
					if err != nil {
						p.err = err.Error()
						return
					}
					e.serverCertificate, e.certificateSource = &seen, string(source)
				})
			}))
			if seen := e.serverCertificate; seen != nil {
				kit.Help(seen.Host + " · " + seen.Subject).Selectable()
				kit.Help(seen.SHA256).Selectable()
				kit.Help(seen.NotBefore.Local().Format("2006-01-02") + " — " + seen.NotAfter.Local().Format("2006-01-02"))
				if seen.Why != "" {
					kit.Help(seen.Why).Selectable()
				}

				kit.Button(nativeT("trustCertificate"), icons.ShieldCheck, false).Disabled(locked || seen.Checks || s.ServerPin == seen.SHA256).OnClick(bindui.Action(func() {
					s.ServerPin = seen.SHA256
				}))
			}
		})
	})
}
