package settings

import (
	"encoding/json"
	"testing"
	"time"
	"winone/desktopmygo/i18n"
)

func TestOnlineUpdateToggleAndInstall(t *testing.T) {
	f := setup(t)
	state := onlineSnapshot{State: "available", LatestVersion: "1.3.0", CanDownload: true, Total: 100}
	f.fake.on("updates.info", func(json.RawMessage) (any, error) {
		return map[string]any{"version": "1.2.3", "configured": true, "online": state}, nil
	})
	f.fake.on("updates.online.status", func(json.RawMessage) (any, error) { return state, nil })
	f.fake.on("updates.online.download", func(json.RawMessage) (any, error) { state.State = "ready"; state.Downloaded = 100; return state, nil })
	installed := false
	f.fake.on("updates.online.install", func(json.RawMessage) (any, error) { installed = true; state.State = "installing"; return state, nil })
	f.tab(t, "关于与诊断")
	if f.page.settings.AutoUpdate {
		t.Fatal("automatic updates default on")
	}
	f.click(t, "自动更新")
	if saved := f.fake.lastSaved(); saved == nil || saved["autoUpdate"] != true {
		t.Fatalf("preference not saved: %v", saved)
	}
	f.click(t, "下载更新")
	if installed {
		t.Fatal("download installed without a click")
	}
	blocked := false
	f.h.Env.RequestChange = func(func()) { blocked = true }
	f.click(t, "立即更新")
	if !blocked || installed {
		t.Fatal("installation bypassed the unsaved-change guard")
	}
	f.h.Env.RequestChange = func(run func()) { run() }
	f.click(t, "立即更新")
	if !installed {
		t.Fatal("install action not connected")
	}
}

func TestOnlineUpdateShots(t *testing.T) {
	f := setup(t)
	u := &f.page.updates
	u.info = &updateInfo{Version: "0.1.1", Configured: true}
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		i18n.SetLocale(locale)
		for _, state := range []string{"available", "downloading", "ready", "failed"} {
			u.online = &onlineSnapshot{State: state, LatestVersion: "0.1.2", CanDownload: true, Total: 118000000, Downloaded: 52000000}
			if state == "failed" {
				u.online.ErrorCode = "integrity_failed"
			}
			u.polled = time.Now().Add(time.Hour)
			f.h.Shots(t, "updates-"+locale+"-"+state, u.view, 800, nil)
		}
	}
	i18n.SetLocale(i18n.Chinese)
}
