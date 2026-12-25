package settings

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"time"
	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	internalsettings "winone/internal/settings"
	"winone/modules/nativeui/bindui"
)

// Keep the desktop wire model independent from download/installer code.
type onlineSnapshot struct {
	State         string `json:"state"`
	LatestVersion string `json:"latestVersion"`
	ReleaseURL    string `json:"releaseUrl"`
	CanDownload   bool   `json:"canDownload"`
	Downloaded    int64  `json:"downloaded"`
	Total         int64  `json:"total"`
	ErrorCode     string `json:"errorCode"`
}

func (u *updater) refreshOnline() {
	if u.polling || u.action {
		return
	}
	u.polling = true
	u.polled = time.Now()
	generation := u.onlineGeneration
	core.Go(u.env, func() (onlineSnapshot, error) {
		var s onlineSnapshot
		err := u.env.Host.CallInto("updates.online.status", nil, &s)
		return s, err
	}, func(s onlineSnapshot, err error) {
		u.polling = false
		if generation != u.onlineGeneration {
			return
		}
		if err != nil {
			u.err = "unavailable"
			return
		}
		u.online = &s
	})
}
func (u *updater) onlineAction(action string) {
	if u.action {
		return
	}
	u.action = true
	u.onlineGeneration++
	u.err = ""
	core.Go(u.env, func() (onlineSnapshot, error) {
		var s onlineSnapshot
		err := u.env.Host.CallInto("updates.online."+action, nil, &s)
		return s, err
	}, func(s onlineSnapshot, err error) {
		u.action = false
		if err != nil {
			u.err = "unavailable"
			return
		}
		u.online = &s
		u.polled = time.Time{}
	})
}
func (u *updater) viewOnline() {
	// Only the visible about page polls local status. Background network work is
	// owned by the Host and never depends on keeping a settings window open.

	if time.Since(u.polled) >= time.Second {
		u.refreshOnline()
	}

	bindui.After(time.Second)
	s := u.online
	busy := u.checking || u.action || slices.Contains([]string{"checking", "downloading", "installing"}, s.State)
	kit.Section(icons.RefreshCw, i18n.T("updates.title"), "", func() {
		kit.Panel(func() {
			kit.Row(i18n.T("updates.version", "version", u.info.Version), "", func() {
				kit.Button(i18n.T("updates.check"), icons.RefreshCw, u.checking || s.State == "checking").Disabled(busy || !u.info.Configured).OnClick(bindui.Action(func() {
					u.check()
				}))

				if u.checking {
					kit.Button(i18n.T("updates.cancel"), icons.X, false).OnClick(bindui.Action(func() {
						u.cancel()
					}))
				}
			})
			enabled := u.page.settings.AutoUpdate

			kit.Toggle(&enabled, i18n.T("updates.automatic"), i18n.T("updates.automaticHint")).Disabled(!u.info.Configured || !u.page.loaded).OnChange(bindui.Action(func() {
				u.page.change(func(s *internalsettings.Settings) { s.AutoUpdate = enabled })
			}))
			if !u.info.Configured {
				kit.Row(i18n.T("updates.notConfigured"), "", nil)
				return
			}
			if s.LatestVersion != "" && s.CanDownload {
				kit.Row(i18n.T("updates.available", "version", s.LatestVersion), "", func() {
					if s.State == "ready" {
						kit.PrimaryButton(i18n.T("updates.install"), icons.Download, u.action).Disabled(busy).OnClick(bindui.Action(func() {
							u.env.RequestChange(func() { u.onlineAction("install") })
						}))
					} else if s.State != "downloading" && s.State != "installing" {
						kit.PrimaryButton(i18n.T("updates.download"), icons.Download, u.action).Disabled(busy).OnClick(bindui.Action(func() {
							u.onlineAction("download")
						}))
					}
					kit.Button(i18n.T("updates.release"), icons.ExternalLink, u.opening).Disabled(u.opening || s.State == "installing").OnClick(bindui.Action(func() {
						u.open()
					}))
				})
			}
			switch s.State {
			case "downloading":
				progress := fmt.Sprintf("%.1f / %.1f MB", float64(s.Downloaded)/1e6, float64(s.Total)/1e6)
				kit.Row(i18n.T("updates.downloading"), kit.Visible(progress), func() {
					kit.Button(i18n.T("updates.cancelDownload"), icons.X, false).OnClick(bindui.Action(func() {
						u.onlineAction("cancel")
					}))
				}).Role(ui.RoleStatus)
			case "ready":
				kit.Row(i18n.T("updates.ready"), kit.Visible(i18n.T("updates.installHint")), nil).Role(ui.RoleStatus)
			case "installing":
				kit.Row(i18n.T("updates.installing"), "", nil).Role(ui.RoleStatus)
			case "up_to_date":
				kit.Row(i18n.T("updates.current"), "", nil).Role(ui.RoleStatus)
			case "available":
				if !s.CanDownload {
					kit.Row(i18n.T("updates.installer_unavailable"), "", func() {
						kit.Button(i18n.T("updates.release"), icons.ExternalLink, u.opening).OnClick(bindui.Action(func() {
							u.open()
						}))
					})
				}
			}
		})
		code := s.ErrorCode
		if u.err != "" {
			code = u.err
		}
		if code != "" {
			if !slices.Contains(updateErrors, code) {
				code = "unavailable"
			}
			kit.Notice(kit.Failure, "", i18n.T("updates."+code), nil)
		}
	})
}
